#!/bin/bash
# deploy.sh - SocialAI K8s 部署脚本
# 用法：
#   本地测试：./deploy.sh local
#   GKE生产：./deploy.sh gke YOUR_PROJECT_ID

set -e  # 任何命令失败立即退出

MODE=${1:-local}
PROJECT_ID=${2:-your-project-id}
IMAGE_NAME="socialai-backend"
TAG="latest"

echo "======================================"
echo " SocialAI 部署模式: $MODE"
echo "======================================"

# ── 本地 minikube 模式 ─────────────────────────────────
if [ "$MODE" = "local" ]; then

  echo "[1/5] 确认 minikube 运行中..."
  minikube status || minikube start --driver=docker --cpus=2 --memory=4096

  echo "[2/5] 切换到 minikube 的 Docker 环境（镜像直接存入 minikube）"
  eval $(minikube docker-env)

  echo "[3/5] 构建 Docker 镜像..."
  docker build -t $IMAGE_NAME:$TAG .

  echo "[4/5] 应用 K8s 配置..."
  kubectl apply -f k8s/namespace.yaml
  kubectl apply -f k8s/secret.yaml
  # deployment.yaml 中 image 改为本地镜像名，imagePullPolicy: Never
  sed 's|gcr.io/YOUR_PROJECT_ID/socialai-backend:latest|socialai-backend:latest|g' \
    k8s/deployment.yaml | \
    sed 's|# imagePullPolicy|imagePullPolicy: Never  #|g' | \
    kubectl apply -f -
  kubectl apply -f k8s/service.yaml
  # HPA 需要 metrics-server，minikube 默认没有
  minikube addons enable metrics-server
  kubectl apply -f k8s/hpa.yaml

  echo "[5/5] 等待 Pod 就绪..."
  kubectl rollout status deployment/socialai-backend -n socialai

  echo ""
  echo "✅ 部署完成！访问方式："
  echo "   minikube tunnel  （另开终端运行）"
  kubectl get svc -n socialai
  echo ""
  echo "查看 Pod 状态：kubectl get pods -n socialai"
  echo "查看日志：kubectl logs -f deployment/socialai-backend -n socialai"

# ── GKE 生产模式 ───────────────────────────────────────
elif [ "$MODE" = "gke" ]; then

  FULL_IMAGE="gcr.io/$PROJECT_ID/$IMAGE_NAME:$TAG"

  echo "[1/5] 构建并推送镜像到 GCR..."
  docker build -t $FULL_IMAGE .
  docker push $FULL_IMAGE

  echo "[2/5] 应用 K8s 配置..."
  kubectl apply -f k8s/namespace.yaml
  kubectl apply -f k8s/secret.yaml
  sed "s|gcr.io/YOUR_PROJECT_ID|gcr.io/$PROJECT_ID|g" \
    k8s/deployment.yaml | kubectl apply -f -
  kubectl apply -f k8s/service.yaml
  kubectl apply -f k8s/hpa.yaml

  echo "[3/5] 等待 Pod 就绪..."
  kubectl rollout status deployment/socialai-backend -n socialai

  echo ""
  echo "✅ GKE 部署完成！"
  kubectl get svc -n socialai
fi
