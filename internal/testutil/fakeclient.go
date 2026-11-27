// Package testutil provides helpers shared by kmortem's tests.
package testutil

import (
	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/thomaschaplin/kmortem/api/v1alpha1"
)

// NewFakeClient returns a fake client with the same scheme, status
// subresource and field indexes the operator sets up in cmd/main.go.
func NewFakeClient(objs ...client.Object) client.Client {
	scheme := runtime.NewScheme()
	for _, add := range []func(*runtime.Scheme) error{clientgoscheme.AddToScheme, v1alpha1.AddToScheme, corev1.AddToScheme, policyv1.AddToScheme} {
		if err := add(scheme); err != nil {
			panic(err)
		}
	}
	return fake.NewClientBuilder().
		WithScheme(scheme).
		WithStatusSubresource(&v1alpha1.NodeReport{}).
		WithIndex(&corev1.Pod{}, "spec.nodeName", func(obj client.Object) []string {
			return []string{obj.(*corev1.Pod).Spec.NodeName}
		}).
		WithIndex(&v1alpha1.NodeReport{}, "spec.nodeUID", func(obj client.Object) []string {
			return []string{obj.(*v1alpha1.NodeReport).Spec.NodeUID}
		}).
		WithObjects(objs...).
		Build()
}
