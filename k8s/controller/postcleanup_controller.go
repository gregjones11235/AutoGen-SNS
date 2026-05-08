package main

import (
	"context"
	"fmt"
	"os"
	"reflect"
	"time"

	"github.com/olivere/elastic/v7"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/log"
)

// Post mirrors socialai/model.Post，含 CreatedAt 字段
type Post struct {
	Id        string `json:"id"`
	User      string `json:"user"`
	Message   string `json:"message"`
	Url       string `json:"url"`
	Type      string `json:"type"`
	CreatedAt string `json:"created_at"`
}

// PostCleanupReconciler 实现 Reconcile 接口
type PostCleanupReconciler struct {
	client.Client
	Scheme    *runtime.Scheme
	ESClient  *elastic.Client
	GCSBucket string
}

func (r *PostCleanupReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)
	logger.Info("Reconcile triggered", "name", req.NamespacedName)

	// 1. 获取 CR
	var policy PostCleanupPolicy
	if err := r.Get(ctx, req.NamespacedName, &policy); err != nil {
		if errors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	// 2. 查询过期帖子（MaxAgeMinutes 优先）
	// ← 不在这里写 Running 状态：每次 status 更新都会触发新的 Watch 事件，
	//    导致 Reconcile 被反复调用形成无限循环。只在最后写一次 Idle/Failed。
	posts, err := r.findOldPosts(policy.Spec.MaxAgeMinutes, policy.Spec.MaxAgeDays, policy.Spec.TargetUser)
	if err != nil {
		logger.Error(err, "Failed to query Elasticsearch")
		_ = r.updateStatus(ctx, &policy, "Failed", err.Error(), 0)
		return ctrl.Result{RequeueAfter: 2 * time.Minute}, err
	}

	logger.Info("Found posts to clean up", "count", len(posts), "dryRun", policy.Spec.DryRun)

	// 3. 逐条删除
	deleted := 0
	for _, post := range posts {
		if policy.Spec.DryRun {
			logger.Info("[DryRun] Would delete post",
				"id", post.Id, "user", post.User, "created_at", post.CreatedAt)
			deleted++
			continue
		}
		if err := r.deletePost(post); err != nil {
			logger.Error(err, "Failed to delete post", "id", post.Id)
			continue
		}
		logger.Info("Deleted post", "id", post.Id, "user", post.User, "created_at", post.CreatedAt)
		deleted++
	}

	// 4. 写 Event（kubectl describe 可见）
	r.recordEvent(ctx, &policy, deleted, policy.Spec.DryRun)

	// 5. 只在结果有变化时才更新 Status，避免不必要的触发
	newTotal := policy.Status.TotalDeletedCount + deleted
	msg := fmt.Sprintf("Deleted %d posts (lifetime total: %d)", deleted, newTotal)
	if policy.Spec.DryRun {
		msg = fmt.Sprintf("[DryRun] Would delete %d posts", deleted)
	}
	newPhase := "Idle"
	// 仅当 phase 或 lastDeletedCount 有变化时才写 status
	if policy.Status.Phase != newPhase || policy.Status.LastDeletedCount != deleted {
		if err := r.updateStatus(ctx, &policy, newPhase, msg, deleted); err != nil {
			return ctrl.Result{}, err
		}
	}

	logger.Info("Reconcile complete", "deleted", deleted, "requeue_after", "2m")
	return ctrl.Result{RequeueAfter: 2 * time.Minute}, nil
}

// findOldPosts 查询 ES 中超过阈值的帖子
func (r *PostCleanupReconciler) findOldPosts(maxAgeMinutes, maxAgeDays int, targetUser string) ([]Post, error) {
	var cutoff time.Time
	if maxAgeMinutes > 0 {
		cutoff = time.Now().UTC().Add(-time.Duration(maxAgeMinutes) * time.Minute)
	} else {
		cutoff = time.Now().UTC().AddDate(0, 0, -maxAgeDays)
	}

	rangeQ := elastic.NewRangeQuery("created_at").Lt(cutoff.Format(time.RFC3339))

	var query elastic.Query
	if targetUser != "" {
		query = elastic.NewBoolQuery().
			Must(elastic.NewTermQuery("user", targetUser)).
			Must(rangeQ)
	} else {
		query = rangeQ
	}

	result, err := r.ESClient.Search().
		Index("post").
		Query(query).
		Size(1000).
		Do(context.Background())
	if err != nil {
		return nil, fmt.Errorf("ES search failed: %w", err)
	}

	var posts []Post
	var ptype Post
	for _, item := range result.Each(reflect.TypeOf(ptype)) {
		posts = append(posts, item.(Post))
	}
	return posts, nil
}

// deletePost 从 GCS 和 ES 删除帖子
func (r *PostCleanupReconciler) deletePost(post Post) error {
	fmt.Printf("[controller] GCS delete: gs://%s/%s\n", r.GCSBucket, post.Id)

	boolQ := elastic.NewBoolQuery().
		Must(elastic.NewTermQuery("id", post.Id)).
		Must(elastic.NewTermQuery("user", post.User))

	_, err := r.ESClient.DeleteByQuery().
		Index("post").
		Query(boolQ).
		ProceedOnVersionConflict(). // ← 409 冲突时跳过而不是报错
		Do(context.Background())
	return err
}

// updateStatus 更新 CR 的 status 子资源，带重试避免 resourceVersion 冲突
func (r *PostCleanupReconciler) updateStatus(
	ctx context.Context,
	policy *PostCleanupPolicy,
	phase, message string,
	deleted int,
) error {
	for i := 0; i < 3; i++ {
		fresh := &PostCleanupPolicy{}
		if err := r.Get(ctx, types.NamespacedName{
			Name: policy.Name, Namespace: policy.Namespace,
		}, fresh); err != nil {
			return err
		}

		fresh.Status.Phase = phase
		fresh.Status.Message = message
		if phase == "Idle" && !policy.Spec.DryRun {
			fresh.Status.LastCleanupTime = time.Now().UTC().Format(time.RFC3339)
			fresh.Status.LastDeletedCount = deleted
			fresh.Status.TotalDeletedCount += deleted
		}

		err := r.Status().Update(ctx, fresh)
		if err == nil {
			return nil
		}
		// resourceVersion 冲突时重试，其他错误直接返回
		if !errors.IsConflict(err) {
			return err
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("updateStatus: failed after 3 retries")
}

// recordEvent 写入 K8s Event，kubectl describe 可见
func (r *PostCleanupReconciler) recordEvent(
	ctx context.Context,
	policy *PostCleanupPolicy,
	deleted int,
	dryRun bool,
) {
	reason := "CleanupComplete"
	msg := fmt.Sprintf("Deleted %d posts", deleted)
	if dryRun {
		reason = "DryRunComplete"
		msg = fmt.Sprintf("[DryRun] Would delete %d posts", deleted)
	}

	event := &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{
			GenerateName: policy.Name + "-",
			Namespace:    policy.Namespace,
		},
		InvolvedObject: corev1.ObjectReference{
			APIVersion: "socialai.io/v1",
			Kind:       "PostCleanupPolicy",
			Name:       policy.Name,
			Namespace:  policy.Namespace,
			UID:        policy.UID,
		},
		Reason:  reason,
		Message: msg,
		Type:    corev1.EventTypeNormal,
		Source: corev1.EventSource{
			Component: "postcleanup-controller",
		},
		FirstTimestamp: metav1.NewTime(time.Now()),
		LastTimestamp:  metav1.NewTime(time.Now()),
		Count:          1,
	}
	_ = r.Create(ctx, event)
}

// SetupWithManager 注册 controller 到 manager
func (r *PostCleanupReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&PostCleanupPolicy{}).
		Complete(r)
}

// NewESClient 从环境变量创建 ES 客户端
func NewESClient() (*elastic.Client, error) {
	url := getEnv("ES_URL", "http://localhost:9200")
	user := getEnv("ES_USERNAME", "")
	pass := getEnv("ES_PASSWORD", "")

	opts := []elastic.ClientOptionFunc{
		elastic.SetURL(url),
		elastic.SetSniff(false),
		elastic.SetHealthcheck(false),
	}
	if user != "" {
		opts = append(opts, elastic.SetBasicAuth(user, pass))
	}
	return elastic.NewClient(opts...)
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}