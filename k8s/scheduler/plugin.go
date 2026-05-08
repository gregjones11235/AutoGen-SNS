package main

import (
	"context"

	v1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/klog/v2"
	"k8s.io/kubernetes/pkg/scheduler/framework"
)

// Name 是 Score plugin 的注册名，需要和 KubeSchedulerConfiguration 里
// profiles[].plugins.score.enabled[].name 对应。
const Name = "WorkloadAware"

// Pod / Node label keys
const (
	podWorkloadLabel  = "workload-type" // pod 上：api | video
	nodeWorkloadLabel = "workload"      // node 上：high-mem | (空)
)

// 打分常量。framework.MaxNodeScore = 100。
const (
	scorePerfectMatch = 100 // video pod -> high-mem node
	scoreOK           = 80  // api pod   -> 普通 node
	scoreNeutral      = 50  // 没标签的 pod，不参与偏好
	scoreLowMatch     = 20  // api pod   -> high-mem node（把高内存节点让给 video）
	scoreFallback     = 10  // video pod -> 普通 node（兜底，不阻止调度）
)

// WorkloadAware 是一个 Score plugin。它读 pod label workload-type 和
// node label workload，给"业务画像匹配"的组合打高分，让 video 类 pod
// 优先落到高内存节点，api 类 pod 走普通节点。
//
// 它只参与 Score 阶段——不阻止任何 pod 调度到任何节点（那是 Filter 的事），
// 仅影响"在多个候选节点中偏好哪一个"。
type WorkloadAware struct {
	handle framework.Handle
}

// 编译期断言：实现了 ScorePlugin 接口
var _ framework.ScorePlugin = &WorkloadAware{}

func (w *WorkloadAware) Name() string { return Name }

// Score 给单个 (pod, node) 组合打分，范围 [0, 100]。
// scheduler framework 会对所有 plugin 的 score 加权求和，选最高分节点 bind。
func (w *WorkloadAware) Score(
	ctx context.Context,
	state *framework.CycleState,
	pod *v1.Pod,
	nodeName string,
) (int64, *framework.Status) {
	nodeInfo, err := w.handle.SnapshotSharedLister().NodeInfos().Get(nodeName)
	if err != nil {
		return 0, framework.AsStatus(err)
	}
	node := nodeInfo.Node()
	if node == nil {
		return 0, framework.NewStatus(framework.Error, "node not found in snapshot")
	}

	podWorkload := pod.Labels[podWorkloadLabel]
	nodeWorkload := node.Labels[nodeWorkloadLabel]

	score := scoreNeutral
	switch {
	case podWorkload == "video" && nodeWorkload == "high-mem":
		score = scorePerfectMatch
	case podWorkload == "video":
		score = scoreFallback
	case podWorkload == "api" && nodeWorkload == "high-mem":
		score = scoreLowMatch
	case podWorkload == "api":
		score = scoreOK
	}

	klog.V(4).InfoS("WorkloadAware score",
		"pod", klog.KObj(pod),
		"node", nodeName,
		"podWorkload", podWorkload,
		"nodeWorkload", nodeWorkload,
		"score", score,
	)
	return int64(score), framework.NewStatus(framework.Success)
}

// ScoreExtensions 返回 nil 表示不需要 NormalizeScore——
// 我们的打分本身就在 [0, 100] 区间，符合 framework 的归一化要求。
func (w *WorkloadAware) ScoreExtensions() framework.ScoreExtensions {
	return nil
}

// New 是 plugin factory，KubeSchedulerConfiguration 加载到 WorkloadAware 时
// 由 scheduler framework 调用。
func New(_ context.Context, _ runtime.Object, h framework.Handle) (framework.Plugin, error) {
	return &WorkloadAware{handle: h}, nil
}
