# workload-scheduler

一个基于 Kubernetes Scheduler Framework 实现的自定义 scheduler，演示
**业务画像感知调度（workload-aware scheduling）**。

## 设计目标

socialai 后端有两类工作负载：

| 类型 | 代表服务 | 资源画像 |
|---|---|---|
| `api` | `socialai-backend` | 普通 HTTP 接口，CPU 敏感、内存轻量 |
| `video` | `socialai-video` | 模拟视频/图片处理，吃内存 |

默认 scheduler 不知道这种业务语义，可能把 video pod 调到内存紧的节点导致
OOM。我们通过自定义 scheduler，在 Score 阶段读 pod label `workload-type` 与
node label `workload`，给"业务匹配"的组合打高分。

## 实现方式

**不是从零写 scheduler**，而是：

1. 复用 K8s 官方 `kube-scheduler` 二进制（`k8s.io/kubernetes/cmd/kube-scheduler/app`）。
2. 通过 `app.WithPlugin(Name, New)` 把自定义的 Score plugin 注册进去。
3. 用 `KubeSchedulerConfiguration` profile 指定 `schedulerName: workload-scheduler`，
   并启用我们的 plugin。
4. 集群里默认 scheduler 继续运行，互不影响——pod 通过 `spec.schedulerName`
   选择走哪个 scheduler。

打分逻辑（`plugin.go`）：

| pod workload-type | node workload | score | 含义 |
|---|---|---:|---|
| video | high-mem | 100 | 完美匹配 |
| video | (other) | 10 | 兜底允许调度 |
| api | (other) | 80 | 普通节点 |
| api | high-mem | 20 | 把 high-mem 让给 video |
| (other) | * | 50 | 中性 |

## 端到端演示步骤

### 0. 前置

```bash
# 确认 K8s 版本（go.mod 用的是 v0.32 / v1.32，匹配 server 1.32+）
kubectl version
```

### 1. 起两节点 minikube 集群

```bash
minikube start --nodes 2 --memory 4096
kubectl get nodes
# 预期：minikube, minikube-m02
```

### 2. 给 minikube（控制节点）打高内存 label

```bash
kubectl label node minikube workload=high-mem
kubectl get nodes -L workload
```

### 3. 编译并加载 scheduler 镜像

```bash
cd k8s/scheduler

# 在宿主机 docker 里 build
docker build -t workload-scheduler:latest .

# 把镜像分发到 minikube 所有节点。
# 多节点 minikube 不能用 `eval $(minikube docker-env)`——
# 每个节点是独立的 docker daemon。
minikube image load workload-scheduler:latest

# 验证镜像在两个节点都有
minikube image ls --format table | grep workload-scheduler
```

### 4. 部署 scheduler

```bash
kubectl apply -f k8s/namespace.yaml      # 已存在则跳过
kubectl apply -f k8s/scheduler/rbac.yaml
kubectl apply -f k8s/scheduler/scheduler-deployment.yaml

# 等 scheduler ready
kubectl wait --for=condition=available --timeout=120s \
    deploy/workload-scheduler -n socialai

# 看日志，确认 plugin 注册成功
kubectl logs -n socialai -l app=workload-scheduler --tail=50 | grep -i WorkloadAware
```

### 5. 部署两类后端

```bash
kubectl apply -f k8s/secret.yaml
kubectl apply -f k8s/deployment.yaml          # api 类，replicas=2
kubectl apply -f k8s/deployment-video.yaml    # video 类，replicas=3
```

### 6. 观察调度结果

```bash
kubectl get pods -n socialai -o wide \
    -L workload-type \
    --field-selector=status.phase=Running
```

预期：
- `socialai-video-*` (workload-type=video) 全部落在 `minikube` (high-mem 节点)
- `socialai-backend-*` (workload-type=api) 全部落在 `minikube-m02` (普通节点)

打开 V(4) 日志可以看到每个 pod 的打分细节：

```bash
kubectl logs -n socialai -l app=workload-scheduler -f | grep "WorkloadAware score"
```

### 7. 对照实验：不走自定义 scheduler

把 `deployment-video.yaml` 里 `schedulerName: workload-scheduler` 注释掉
重新 apply，pod 会改由 default-scheduler 调度，分布会变得"随机"——只受
默认 plugin（NodeResourcesFit/balanced 等）影响，不再偏向 high-mem 节点。

## 文件结构

```
k8s/scheduler/
├── go.mod                       依赖 K8s v0.32 (server 1.32+)
├── main.go                      注册 plugin，启动 scheduler
├── plugin.go                    WorkloadAware Score plugin
├── Dockerfile                   多阶段构建
├── scheduler-config.yaml        KubeSchedulerConfiguration（参考用）
├── scheduler-deployment.yaml    Deployment + ConfigMap（实际挂载用）
├── rbac.yaml                    ServiceAccount + 复用内置 ClusterRole
└── README.md
```

## 已知简化

- **同镜像**：`socialai-video` 和 `socialai-backend` 跑同一个镜像，只为
  演示调度差异。生产里应是独立服务。
- **只做了 Score 阶段**：没做 Filter（强制约束）也没做 PreFilter cache。
  真要保证 video pod **绝不**落到普通节点，应在 Filter 阶段返回
  `Unschedulable`。
- **未做 NormalizeScore**：打分本身就在 [0,100]，符合 framework 要求。
  如果后续多个 plugin 互相影响，应该实现 `ScoreExtensions().NormalizeScore`。

## 与 default-scheduler 的关系

scheduler 不是"替换"，而是"并存"：

- pod 没写 `schedulerName` → 走 `default-scheduler`（kube-system 里那个）
- pod 写了 `schedulerName: workload-scheduler` → 走我们这个

两个 scheduler 在自己的 work queue 里独立工作，通过抢 Lease 各自做 leader
election。
