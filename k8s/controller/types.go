package main

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// ── Spec / Status ─────────────────────────────────────────────────────────────

type PostCleanupPolicySpec struct {
	MaxAgeDays    int    `json:"maxAgeDays,omitempty"`
	MaxAgeMinutes int    `json:"maxAgeMinutes,omitempty"`
	TargetUser    string `json:"targetUser,omitempty"`
	DryRun        bool   `json:"dryRun,omitempty"`
}

type PostCleanupPolicyStatus struct {
	Phase             string `json:"phase,omitempty"`
	Message           string `json:"message,omitempty"`
	LastCleanupTime   string `json:"lastCleanupTime,omitempty"`
	LastDeletedCount  int    `json:"lastDeletedCount,omitempty"`
	TotalDeletedCount int    `json:"totalDeletedCount,omitempty"`
}

// ── CRD Types ─────────────────────────────────────────────────────────────────

type PostCleanupPolicy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`
	Spec              PostCleanupPolicySpec   `json:"spec,omitempty"`
	Status            PostCleanupPolicyStatus `json:"status,omitempty"`
}

// DeepCopyObject 实现 runtime.Object 接口（K8s 必需）
func (p *PostCleanupPolicy) DeepCopyObject() runtime.Object {
	out := &PostCleanupPolicy{}
	out.TypeMeta = p.TypeMeta
	p.ObjectMeta.DeepCopyInto(&out.ObjectMeta)
	out.Spec = p.Spec
	out.Status = p.Status
	return out
}

type PostCleanupPolicyList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []PostCleanupPolicy `json:"items"`
}

// DeepCopyObject 实现 runtime.Object 接口（K8s 必需）
func (pl *PostCleanupPolicyList) DeepCopyObject() runtime.Object {
	out := &PostCleanupPolicyList{}
	out.TypeMeta = pl.TypeMeta
	pl.ListMeta.DeepCopyInto(&out.ListMeta)
	out.Items = make([]PostCleanupPolicy, len(pl.Items))
	for i := range pl.Items {
		pl.Items[i].DeepCopyObject() // reuse single-item copy
		out.Items[i] = *pl.Items[i].DeepCopyObject().(*PostCleanupPolicy)
	}
	return out
}

// ── Scheme Registration ───────────────────────────────────────────────────────

var (
	SchemeGroupVersion = schema.GroupVersion{Group: "socialai.io", Version: "v1"}
	SchemeBuilder      = runtime.NewSchemeBuilder(addKnownTypes)
	AddToScheme        = SchemeBuilder.AddToScheme
)

func addKnownTypes(scheme *runtime.Scheme) error {
	scheme.AddKnownTypes(SchemeGroupVersion,
		&PostCleanupPolicy{},
		&PostCleanupPolicyList{},
	)
	metav1.AddToGroupVersion(scheme, SchemeGroupVersion)
	return nil
}
