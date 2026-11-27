package collector

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/thomaschaplin/kmortem/api/v1alpha1"
	"github.com/thomaschaplin/kmortem/internal/testutil"
)

func TestPipelineFinalisesAfterConflict(t *testing.T) {
	ctx := context.Background()
	node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "n1", UID: "uid-1"}}
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "web-0", Namespace: "default"},
		Spec:       corev1.PodSpec{NodeName: "n1", Containers: []corev1.Container{{Name: "web", Image: "nginx"}}},
	}
	report := &v1alpha1.NodeReport{
		ObjectMeta: metav1.ObjectMeta{Name: "n1-uid-1"},
		Spec:       v1alpha1.NodeReportSpec{NodeName: "n1", NodeUID: "uid-1"},
	}
	c := testutil.NewFakeClient(node, pod, report)

	// The pipeline works on its own copy, as the NodeReconciler hands it one.
	var stale v1alpha1.NodeReport
	if err := c.Get(ctx, client.ObjectKeyFromObject(report), &stale); err != nil {
		t.Fatal(err)
	}

	// Something else changes the report meanwhile, so the pipeline's copy is
	// out of date and its first Update conflicts.
	var other v1alpha1.NodeReport
	if err := c.Get(ctx, client.ObjectKeyFromObject(report), &other); err != nil {
		t.Fatal(err)
	}
	other.Annotations = map[string]string{"touched": "true"}
	if err := c.Update(ctx, &other); err != nil {
		t.Fatal(err)
	}

	NewPipeline(c, nil).Run(ctx, node, &stale)

	var got v1alpha1.NodeReport
	if err := c.Get(ctx, client.ObjectKeyFromObject(report), &got); err != nil {
		t.Fatal(err)
	}
	if got.Status.Phase != v1alpha1.StatusPhaseComplete {
		t.Fatalf("phase = %q, want Complete", got.Status.Phase)
	}
	if got.Status.CollectionCompletedAt == nil {
		t.Fatal("collectionCompletedAt not set")
	}
	if len(got.Spec.Pods) != 1 || got.Spec.Pods[0].Name != "web-0" {
		t.Fatalf("pods = %+v, want web-0", got.Spec.Pods)
	}
	if got.Annotations["touched"] != "true" {
		t.Fatal("concurrent change to the report was overwritten")
	}
}
