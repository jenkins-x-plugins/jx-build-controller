package tekton

import (
	"context"
	"os"
	"testing"

	jxv1 "github.com/jenkins-x/jx-api/v4/pkg/apis/jenkins.io/v1"
	"github.com/stretchr/testify/require"
	tektonv1 "github.com/tektoncd/pipeline/pkg/apis/pipeline/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"knative.dev/pkg/apis"
	duckv1 "knative.dev/pkg/apis/duck/v1"
)

// Between two sequential tasks every TaskRun that exists has finished, so the
// PipelineActivity reads as Succeeded while the PipelineRun is still running.
// StoreResources must not archive logs from that PipelineRun snapshot: its later
// tasks never get a pod, so the log loop never ends and blocks the controller.
func TestStoreResourcesWaitsForPipelineRunToBeDone(t *testing.T) {
	dir := t.TempDir()
	o := &Options{bucketURL: "file://" + dir}

	activity := &jxv1.PipelineActivity{
		ObjectMeta: metav1.ObjectMeta{Name: "owner-repo-pr-1-1", Annotations: map[string]string{}},
		Spec: jxv1.PipelineActivitySpec{
			GitOwner:      "owner",
			GitRepository: "repo",
			GitBranch:     "PR-1",
			Build:         "1",
			Status:        jxv1.ActivityStatusTypeSucceeded,
		},
	}

	running := &tektonv1.PipelineRun{
		ObjectMeta: metav1.ObjectMeta{Name: "owner-repo-pr-1-abcde", Namespace: "jx"},
		Status: tektonv1.PipelineRunStatus{
			Status: duckv1.Status{Conditions: duckv1.Conditions{{
				Type:   apis.ConditionSucceeded,
				Status: corev1.ConditionUnknown,
				Reason: "Running",
			}}},
		},
	}

	// The Options has no clients: if StoreResources went past the guard it would
	// panic on the nil Kubernetes/Tekton clients or write to the bucket.
	err := o.StoreResources(context.Background(), running, activity, "jx")
	require.NoError(t, err)
	require.Empty(t, activity.Spec.BuildLogsURL, "logs must not be archived while the PipelineRun is running")

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, entries, "nothing may be written to the bucket while the PipelineRun is running")
}
