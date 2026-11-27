package controller

import (
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/thomaschaplin/kmortem/api/v1alpha1"
	"github.com/thomaschaplin/kmortem/internal/config"
	"github.com/thomaschaplin/kmortem/internal/testutil"
)

func collectingReport(age time.Duration) *v1alpha1.NodeReport {
	return &v1alpha1.NodeReport{
		ObjectMeta: metav1.ObjectMeta{Name: "n1-uid-1", CreationTimestamp: metav1.NewTime(time.Now().Add(-age))},
		Spec:       v1alpha1.NodeReportSpec{NodeName: "n1", NodeUID: "uid-1"},
		Status:     v1alpha1.NodeReportStatus{Phase: v1alpha1.StatusPhaseCollecting},
	}
}

func reconcileReport(t *testing.T, c client.Client, name string) ctrl.Result {
	t.Helper()
	r := &NodeReportReconciler{Client: c, Config: config.Default()}
	res, err := r.Reconcile(context.Background(), ctrl.Request{NamespacedName: client.ObjectKey{Name: name}})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestNodeReportReconcilerRequeuesFreshCollecting(t *testing.T) {
	report := collectingReport(10 * time.Second)
	c := testutil.NewFakeClient(report)

	if res := reconcileReport(t, c, report.Name); res.RequeueAfter != collectingRequeueAfter {
		t.Fatalf("RequeueAfter = %v, want %v", res.RequeueAfter, collectingRequeueAfter)
	}
	var got v1alpha1.NodeReport
	if err := c.Get(context.Background(), client.ObjectKeyFromObject(report), &got); err != nil {
		t.Fatal(err)
	}
	if got.Status.Phase != v1alpha1.StatusPhaseCollecting {
		t.Fatalf("phase = %q, want Collecting", got.Status.Phase)
	}
}

func TestNodeReportReconcilerFinalisesAbandonedCollecting(t *testing.T) {
	for _, phase := range []v1alpha1.StatusPhase{v1alpha1.StatusPhaseCollecting, ""} {
		t.Run(string(phase), func(t *testing.T) {
			report := collectingReport(staleCollectionAfter + time.Minute)
			report.Status.Phase = phase
			c := testutil.NewFakeClient(report)

			reconcileReport(t, c, report.Name)

			var got v1alpha1.NodeReport
			if err := c.Get(context.Background(), client.ObjectKeyFromObject(report), &got); err != nil {
				t.Fatal(err)
			}
			if got.Status.Phase != v1alpha1.StatusPhaseComplete {
				t.Fatalf("phase = %q, want Complete", got.Status.Phase)
			}
			if len(got.Status.Conditions) != 1 || got.Status.Conditions[0].Reason != reasonCollectionInterrupted {
				t.Fatalf("conditions = %+v, want one with reason %s", got.Status.Conditions, reasonCollectionInterrupted)
			}

			// Once Complete, the normal TTL handling takes over.
			if res := reconcileReport(t, c, report.Name); res.RequeueAfter <= 0 {
				t.Fatalf("RequeueAfter = %v, want a TTL requeue", res.RequeueAfter)
			}
		})
	}
}
