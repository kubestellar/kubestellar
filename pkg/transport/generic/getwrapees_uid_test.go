/*
Copyright 2026 The KubeStellar Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package transport

import (
	"context"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	ksapi "github.com/kubestellar/kubestellar/api/control/v1alpha1"
)

func uidPinTestController(objs ...runtime.Object) *genericTransportController {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	_ = rbacv1.AddToScheme(scheme)
	return &genericTransportController{
		wdsDynamicClient: dynamicfake.NewSimpleDynamicClient(scheme, objs...),
		customTransformCollection: newCustomTransformCollection(nil,
			func(string, string) ([]any, error) { return nil, nil },
			func(any) {}),
	}
}

func uidPinBinding(nsUID, clusterUID string) *ksapi.Binding {
	return &ksapi.Binding{
		ObjectMeta: metav1.ObjectMeta{Name: "b1"},
		Spec: ksapi.BindingSpec{Workload: ksapi.DownsyncObjectClauses{
			NamespaceScope: []ksapi.NamespaceScopeDownsyncClause{
				{NamespaceScopeDownsyncObject: ksapi.NamespaceScopeDownsyncObject{
					GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"},
					Namespace:            "ns1", Name: "cm1", UID: nsUID,
				}},
			},
			ClusterScope: []ksapi.ClusterScopeDownsyncClause{
				{ClusterScopeDownsyncObject: ksapi.ClusterScopeDownsyncObject{
					GroupVersionResource: metav1.GroupVersionResource{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "clusterroles"},
					Name:                 "cr1", UID: clusterUID,
				}},
			},
		}},
	}
}

func uidPinObjects() []runtime.Object {
	return []runtime.Object{
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "cm1", Namespace: "ns1", UID: types.UID("uid-ns")}},
		&rbacv1.ClusterRole{ObjectMeta: metav1.ObjectMeta{Name: "cr1", UID: types.UID("uid-cluster")}},
	}
}

func TestGetWrapeesFromWDSUIDMatch(t *testing.T) {
	ctlr := uidPinTestController(uidPinObjects()...)
	wrapees, _, _, err := ctlr.getWrapeesFromWDS(context.Background(), uidPinBinding("uid-ns", "uid-cluster"))
	if err != nil {
		t.Fatalf("getWrapeesFromWDS: %v", err)
	}
	if len(wrapees) != 2 {
		t.Fatalf("got %d wrapees, want 2", len(wrapees))
	}
	uids := setsOfWrapeeUIDs(wrapees)
	if !uids["uid-ns"] || !uids["uid-cluster"] {
		t.Errorf("wrapee UIDs=%v, want live UIDs uid-ns and uid-cluster", uids)
	}
}

func TestGetWrapeesFromWDSUIDMismatch(t *testing.T) {
	for _, tc := range []struct {
		name       string
		nsUID      string
		clusterUID string
		wantSubstr string
	}{
		{name: "namespace scope recreated", nsUID: "uid-stale", clusterUID: "uid-cluster", wantSubstr: "uid-stale"},
		{name: "cluster scope recreated", nsUID: "uid-ns", clusterUID: "uid-stale", wantSubstr: "uid-stale"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctlr := uidPinTestController(uidPinObjects()...)
			_, _, _, err := ctlr.getWrapeesFromWDS(context.Background(), uidPinBinding(tc.nsUID, tc.clusterUID))
			if err == nil {
				t.Fatal("expected error on UID mismatch, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantSubstr) {
				t.Errorf("error %q does not mention pinned UID %q", err, tc.wantSubstr)
			}
		})
	}
}

func TestGetWrapeesFromWDSUIDEmptyClauseAllowed(t *testing.T) {
	ctlr := uidPinTestController(uidPinObjects()...)
	wrapees, _, _, err := ctlr.getWrapeesFromWDS(context.Background(), uidPinBinding("", ""))
	if err != nil {
		t.Fatalf("empty clause UID should be allowed (old Bindings): %v", err)
	}
	if len(wrapees) != 2 {
		t.Fatalf("got %d wrapees, want 2", len(wrapees))
	}
}

func setsOfWrapeeUIDs(wrapees []WrapeeWithUID) map[string]bool {
	out := map[string]bool{}
	for _, w := range wrapees {
		out[w.UID] = true
	}
	return out
}
