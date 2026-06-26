package dispatcher

import (
	"context"
	"fmt"
	"strconv"

	"github.com/biostream/biostream/pkg/bio"
	"github.com/biostream/biostream/pkg/domain"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

// K8sRunner schedules alignment as a Kubernetes Indexed Job: completions equals
// the shard count, each pod receives its shard via JOB_COMPLETION_INDEX, and
// the Job controller handles parallelism and per-pod retries (backoffLimit).
type K8sRunner struct {
	clientset      kubernetes.Interface
	namespace      string
	image          string
	parallelism    int32
	backoffLimit   int32
	serviceAccount string
	resultsURL     string
	alignK         int
	minIdentity    float64
	envConfigMap   string
	envSecret      string
}

// NewK8sRunner builds a Kubernetes runner using the in-cluster service account.
func NewK8sRunner(cfg Config) (*K8sRunner, error) {
	rc, err := rest.InClusterConfig()
	if err != nil {
		return nil, fmt.Errorf("in-cluster config: %w", err)
	}
	cs, err := kubernetes.NewForConfig(rc)
	if err != nil {
		return nil, fmt.Errorf("k8s clientset: %w", err)
	}
	return &K8sRunner{
		clientset:      cs,
		namespace:      cfg.K8sNamespace,
		image:          cfg.WorkerImage,
		parallelism:    cfg.WorkerParallelism,
		backoffLimit:   cfg.WorkerBackoffLimit,
		serviceAccount: cfg.ServiceAccount,
		resultsURL:     cfg.ResultsURL,
		alignK:         cfg.AlignK,
		minIdentity:    cfg.MinIdentity,
		envConfigMap:   cfg.EnvConfigMap,
		envSecret:      cfg.EnvSecret,
	}, nil
}

// Name implements Runner.
func (r *K8sRunner) Name() string { return "kubernetes" }

// Run creates (idempotently) the Indexed Job that aligns all shards.
func (r *K8sRunner) Run(ctx context.Context, sample domain.Sample, plan bio.ShardPlan) error {
	completions := int32(len(plan.Shards))
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "align-" + sample.ID,
			Namespace: r.namespace,
			Labels:    map[string]string{"app.kubernetes.io/name": "biostream-worker", "biostream.io/sample": sample.ID},
		},
		Spec: batchv1.JobSpec{
			Completions:             &completions,
			Parallelism:             &r.parallelism,
			CompletionMode:          ptr(batchv1.IndexedCompletion),
			BackoffLimit:            &r.backoffLimit,
			TTLSecondsAfterFinished: ptr(int32(3600)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{
					Labels: map[string]string{"app.kubernetes.io/name": "biostream-worker", "biostream.io/sample": sample.ID},
				},
				Spec: corev1.PodSpec{
					RestartPolicy:      corev1.RestartPolicyNever,
					ServiceAccountName: r.serviceAccount,
					SecurityContext: &corev1.PodSecurityContext{
						RunAsNonRoot:   ptr(true),
						RunAsUser:      ptr(int64(65532)),
						SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
					},
					Containers: []corev1.Container{{
						Name:  "worker",
						Image: r.image,
						Env: []corev1.EnvVar{
							{Name: "SAMPLE_ID", Value: sample.ID},
							{Name: "REF_KEY", Value: sample.RefKey},
							{Name: "RESULTS_URL", Value: r.resultsURL},
							{Name: "ALIGN_K", Value: strconv.Itoa(r.alignK)},
							{Name: "ALIGN_MIN_IDENTITY", Value: strconv.FormatFloat(r.minIdentity, 'g', -1, 64)},
						},
						EnvFrom: []corev1.EnvFromSource{
							{ConfigMapRef: &corev1.ConfigMapEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: r.envConfigMap}}},
							{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: r.envSecret}}},
						},
						Resources: corev1.ResourceRequirements{
							Requests: corev1.ResourceList{
								corev1.ResourceCPU:    resource.MustParse("250m"),
								corev1.ResourceMemory: resource.MustParse("128Mi"),
							},
							Limits: corev1.ResourceList{
								corev1.ResourceCPU:    resource.MustParse("1"),
								corev1.ResourceMemory: resource.MustParse("512Mi"),
							},
						},
						SecurityContext: &corev1.SecurityContext{
							AllowPrivilegeEscalation: ptr(false),
							ReadOnlyRootFilesystem:   ptr(true),
							RunAsNonRoot:             ptr(true),
							Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
						},
					}},
				},
			},
		},
	}

	if _, err := r.clientset.BatchV1().Jobs(r.namespace).Create(ctx, job, metav1.CreateOptions{}); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return nil // already dispatched: idempotent
		}
		return fmt.Errorf("create job: %w", err)
	}
	return nil
}

func ptr[T any](v T) *T { return &v }
