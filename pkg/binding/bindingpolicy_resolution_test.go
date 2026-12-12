/*
Copyright 2025 The KubeStellar Authors.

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

package binding

import (
	"testing"

	"github.com/kubestellar/kubestellar/api/control/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/sets"
)

func TestDestinationsMatch(t *testing.T) {
	testCases := []struct {
		name     string
		resolved sets.Set[string]
		binding  []v1alpha1.Destination
		expected bool
	}{
		{name: "both empty", resolved: sets.New[string](), binding: nil, expected: true},
		{name: "matching destinations", resolved: sets.New("cluster1", "cluster2"), binding: []v1alpha1.Destination{{ClusterId: "cluster1"}, {ClusterId: "cluster2"}}, expected: true},
		{name: "order independent", resolved: sets.New("cluster1", "cluster2"), binding: []v1alpha1.Destination{{ClusterId: "cluster2"}, {ClusterId: "cluster1"}}, expected: true},
		{name: "mismatching destination", resolved: sets.New("cluster1", "cluster2"), binding: []v1alpha1.Destination{{ClusterId: "cluster1"}, {ClusterId: "cluster3"}}, expected: false},
		{name: "different counts", resolved: sets.New("cluster1"), binding: []v1alpha1.Destination{{ClusterId: "cluster1"}, {ClusterId: "cluster2"}}, expected: false},
		{name: "empty resolved", resolved: sets.New[string](), binding: []v1alpha1.Destination{{ClusterId: "cluster1"}}, expected: false},
		{name: "empty binding", resolved: sets.New("cluster1", "cluster2"), binding: []v1alpha1.Destination{}, expected: false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := destinationsMatch(tc.resolved, tc.binding)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestSortBindingWorkloadObjects(t *testing.T) {
	ws := &v1alpha1.DownsyncObjectClauses{
		ClusterScope: []v1alpha1.ClusterScopeDownsyncClause{
			{ClusterScopeDownsyncObject: v1alpha1.ClusterScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "example.com", Version: "v1", Resource: "items"}, Name: "z", ResourceVersion: "5"}},
			{ClusterScopeDownsyncObject: v1alpha1.ClusterScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "example.com", Version: "v1", Resource: "items"}, Name: "a", ResourceVersion: "3"}},
			{ClusterScopeDownsyncObject: v1alpha1.ClusterScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "example.com", Version: "v1", Resource: "items"}, Name: "a", ResourceVersion: "2"}},
			{ClusterScopeDownsyncObject: v1alpha1.ClusterScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "aaa.com", Version: "v1", Resource: "things"}, Name: "m", ResourceVersion: "9"}},
		},
		NamespaceScope: []v1alpha1.NamespaceScopeDownsyncClause{
			{NamespaceScopeDownsyncObject: v1alpha1.NamespaceScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "example.com", Version: "v1", Resource: "items"}, Namespace: "ns2", Name: "b", ResourceVersion: "5"}},
			{NamespaceScopeDownsyncObject: v1alpha1.NamespaceScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "example.com", Version: "v1", Resource: "items"}, Namespace: "ns1", Name: "z", ResourceVersion: "3"}},
			{NamespaceScopeDownsyncObject: v1alpha1.NamespaceScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "example.com", Version: "v1", Resource: "items"}, Namespace: "ns1", Name: "a", ResourceVersion: "2"}},
		},
	}
	sortBindingWorkloadObjects(ws)

	wantCluster := []string{"things/m:9", "items/a:2", "items/a:3", "items/z:5"}
	for i, want := range wantCluster {
		got := ws.ClusterScope[i].Resource + "/" + ws.ClusterScope[i].Name + ":" + ws.ClusterScope[i].ResourceVersion
		if got != want {
			t.Errorf("ClusterScope[%d]: expected %q, got %q (full=%+v)", i, want, got, ws.ClusterScope)
		}
	}
	wantNS := []string{"ns1/a", "ns1/z", "ns2/b"}
	for i, want := range wantNS {
		got := ws.NamespaceScope[i].Namespace + "/" + ws.NamespaceScope[i].Name
		if got != want {
			t.Errorf("NamespaceScope[%d]: expected %q, got %q (full=%+v)", i, want, got, ws.NamespaceScope)
		}
	}
	_ = schema.GroupResource{}
}
