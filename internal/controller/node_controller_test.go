package controller

import (
	"context"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/thomaschaplin/kmortem/api/v1alpha1"
)

func readyNode() *corev1.Node {
	return &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "n1", Labels: map[string]string{}, Annotations: map[string]string{}},
		Status: corev1.NodeStatus{Conditions: []corev1.NodeCondition{
			{Type: corev1.NodeReady, Status: corev1.ConditionTrue},
		}},
	}
}

func withTaint(n *corev1.Node, key string, effect corev1.TaintEffect) *corev1.Node {
	n.Spec.Taints = append(n.Spec.Taints, corev1.Taint{Key: key, Effect: effect})
	return n
}

func karpenterNode(capacityType string) *corev1.Node {
	n := readyNode()
	n.Labels[karpenterCapacityTypeLabel] = capacityType
	n.Labels[karpenterNodePoolLabel] = "default"
	n.Labels[karpenterInitializedLabel] = "true"
	return n
}

func TestIsTerminating(t *testing.T) {
	now := metav1.Now()
	tests := []struct {
		name string
		node func() *corev1.Node
		want bool
	}{
		{"healthy node", readyNode, false},
		{"cordoned via spec.unschedulable", func() *corev1.Node {
			n := readyNode()
			n.Spec.Unschedulable = true
			return n
		}, true},
		{"unschedulable taint", func() *corev1.Node {
			return withTaint(readyNode(), nodeUnschedulableTaint, corev1.TaintEffectNoSchedule)
		}, true},
		{"cluster-autoscaler ToBeDeleted taint", func() *corev1.Node {
			return withTaint(readyNode(), clusterAutoscalerToBeDeletedTaint, corev1.TaintEffectNoSchedule)
		}, true},
		{"cluster-autoscaler deletion candidate taint is not termination", func() *corev1.Node {
			return withTaint(readyNode(), "DeletionCandidateOfClusterAutoscaler", corev1.TaintEffectPreferNoSchedule)
		}, false},
		{"cluster-autoscaler scale-down annotation", func() *corev1.Node {
			n := readyNode()
			n.Annotations[clusterAutoscalerScaleDown] = "true"
			return n
		}, true},
		{"scale-down-disabled annotation is not termination", func() *corev1.Node {
			n := readyNode()
			n.Annotations["cluster-autoscaler.kubernetes.io/scale-down-disabled"] = "true"
			return n
		}, false},
		{"karpenter disrupted taint", func() *corev1.Node {
			return withTaint(karpenterNode("on-demand"), karpenterDisruptedTaint, corev1.TaintEffectNoSchedule)
		}, true},
		{"karpenter node still provisioning", func() *corev1.Node {
			n := karpenterNode("spot")
			delete(n.Labels, karpenterInitializedLabel)
			n.Status.Conditions[0].Status = corev1.ConditionFalse
			return n
		}, false},
		{"not ready", func() *corev1.Node {
			n := readyNode()
			n.Status.Conditions[0].Status = corev1.ConditionUnknown
			return n
		}, true},
		{"deletion timestamp", func() *corev1.Node {
			n := readyNode()
			n.DeletionTimestamp = &now
			return n
		}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isTerminating(tt.node()); got != tt.want {
				t.Fatalf("isTerminating() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestClassifyTerminationCause(t *testing.T) {
	tests := []struct {
		name string
		node func() *corev1.Node
		want v1alpha1.TerminationCause
	}{
		{"karpenter spot disruption", func() *corev1.Node {
			return withTaint(karpenterNode("spot"), karpenterDisruptedTaint, corev1.TaintEffectNoSchedule)
		}, v1alpha1.TerminationCauseSpotInterruption},
		{"cluster-autoscaler taint", func() *corev1.Node {
			return withTaint(readyNode(), clusterAutoscalerToBeDeletedTaint, corev1.TaintEffectNoSchedule)
		}, v1alpha1.TerminationCauseClusterAutoscalerScaleDown},
		{"cluster-autoscaler annotation", func() *corev1.Node {
			n := readyNode()
			n.Annotations[clusterAutoscalerScaleDown] = "true"
			return n
		}, v1alpha1.TerminationCauseClusterAutoscalerScaleDown},
		{"memory pressure", func() *corev1.Node {
			n := readyNode()
			n.Status.Conditions = append(n.Status.Conditions, corev1.NodeCondition{Type: corev1.NodeMemoryPressure, Status: corev1.ConditionTrue})
			return n
		}, v1alpha1.TerminationCauseNodeConditionFailure},
		{"cordoned via spec.unschedulable", func() *corev1.Node {
			n := readyNode()
			n.Spec.Unschedulable = true
			return n
		}, v1alpha1.TerminationCauseManualDrain},
		{"unschedulable taint", func() *corev1.Node {
			return withTaint(readyNode(), nodeUnschedulableTaint, corev1.TaintEffectNoSchedule)
		}, v1alpha1.TerminationCauseManualDrain},
		{"no signal", readyNode, v1alpha1.TerminationCauseUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := classifyTerminationCause(context.Background(), tt.node()); got != tt.want {
				t.Fatalf("classifyTerminationCause() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolveInitiatedByClusterAutoscalerTaint(t *testing.T) {
	n := withTaint(readyNode(), clusterAutoscalerToBeDeletedTaint, corev1.TaintEffectNoSchedule)
	if got := resolveInitiatedBy(n); got != "cluster-autoscaler" {
		t.Fatalf("resolveInitiatedBy() = %q, want cluster-autoscaler", got)
	}
}

func TestResolveInitiatedByTaintFieldManager(t *testing.T) {
	n := withTaint(readyNode(), karpenterDisruptedTaint, corev1.TaintEffectNoSchedule)
	n.ManagedFields = []metav1.ManagedFieldsEntry{
		{Manager: "kubelet", FieldsV1: &metav1.FieldsV1{Raw: []byte(`{"f:status":{}}`)}},
		{Manager: "karpenter", FieldsV1: &metav1.FieldsV1{Raw: []byte(`{"f:spec":{"f:taints":{}}}`)}},
	}
	if got := resolveInitiatedBy(n); got != "karpenter" {
		t.Fatalf("resolveInitiatedBy() = %q, want karpenter", got)
	}
}

func TestNodeReportName(t *testing.T) {
	uid := "a1b2c3d4-1234-5678-abcd-ef0123456789"
	if got := nodeReportName("ip-10-0-1-42", uid); got != "ip-10-0-1-42-"+uid {
		t.Fatalf("nodeReportName() = %q", got)
	}
	long := make([]byte, 300)
	for i := range long {
		long[i] = 'a'
	}
	if got := nodeReportName(string(long), uid); len(got) != 253 {
		t.Fatalf("nodeReportName() length = %d, want 253", len(got))
	}
}
