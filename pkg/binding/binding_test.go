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

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/tools/cache"

	v1alpha1 "github.com/kubestellar/kubestellar/api/control/v1alpha1"
)

// testGroupResource is a helper to construct a GroupResource.
func testGroupResource(group, resource string) schema.GroupResource {
	return schema.GroupResource{Group: group, Resource: resource}
}

// testGVR is a helper to construct a GroupVersionResource.
func testGVR(group, version, resource string) schema.GroupVersionResource {
	return schema.GroupVersionResource{Group: group, Version: version, Resource: resource}
}

func TestComputeBurstFromNumGVRs(t *testing.T) {
	tests := []struct {
		name     string
		nGVRs    int
		expected int
	}{
		{name: "zero gvrs clamped to default", nGVRs: 0, expected: 10},
		{name: "one gvr clamped to default", nGVRs: 1, expected: 10},
		{name: "five gvrs clamped to default", nGVRs: 5, expected: 10},
		{name: "ten gvrs at default", nGVRs: 10, expected: 10},
		{name: "twenty gvrs", nGVRs: 20, expected: 20},
		{name: "fifty gvrs", nGVRs: 50, expected: 50},
		{name: "hundred gvrs", nGVRs: 100, expected: 100},
		{name: "above upper bound clamped", nGVRs: 400, expected: 300},
		{name: "negative clamped to default", nGVRs: -1, expected: 10},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := computeBurstFromNumGVRs(tc.nGVRs)
			if got != tc.expected {
				t.Errorf("computeBurstFromNumGVRs(%d) = %d, want %d", tc.nGVRs, got, tc.expected)
			}
		})
	}
}

func TestIsExcludedGroupResource(t *testing.T) {
	tests := []struct {
		name     string
		gr       schema.GroupResource
		expected bool
	}{
		{name: "empty group resource", gr: schema.GroupResource{}, expected: false},
		{name: "events", gr: testGroupResource("", "events"), expected: true},
		{name: "events with group", gr: testGroupResource("events.k8s.io", "events"), expected: true},
		{name: "componentstatuses", gr: testGroupResource("", "componentstatuses"), expected: false},
		{name: "namespaces", gr: testGroupResource("", "namespaces"), expected: false},
		{name: "nodes", gr: testGroupResource("", "nodes"), expected: true},
		{name: "persistentvolumes", gr: testGroupResource("", "persistentvolumes"), expected: false},
		{name: "deployments", gr: testGroupResource("apps", "deployments"), expected: false},
		{name: "configmaps", gr: testGroupResource("", "configmaps"), expected: false},
		{name: "secrets", gr: testGroupResource("", "secrets"), expected: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := isExcludedGroupResource(tc.gr)
			if got != tc.expected {
				t.Errorf("isExcludedGroupResource(%v) = %v, want %v", tc.gr, got, tc.expected)
			}
		})
	}
}

func TestShouldSkipUpdate(t *testing.T) {
	tests := []struct {
		name     string
		oldRV    string
		newRV    string
		wantSkip bool
	}{
		{name: "same rv, skip", oldRV: "1", newRV: "1", wantSkip: true},
		{name: "changed rv, no skip", oldRV: "1", newRV: "2", wantSkip: false},
		{name: "both empty rv, skip", oldRV: "", newRV: "", wantSkip: true},
		{name: "empty to set rv, no skip", oldRV: "", newRV: "1", wantSkip: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			oldObj := &unstructured.Unstructured{}
			oldObj.SetResourceVersion(tc.oldRV)
			newObj := &unstructured.Unstructured{}
			newObj.SetResourceVersion(tc.newRV)
			got := shouldSkipUpdate(oldObj, newObj)
			if got != tc.wantSkip {
				t.Errorf("shouldSkipUpdate(%q, %q) = %v, want %v", tc.oldRV, tc.newRV, got, tc.wantSkip)
			}
		})
	}
}

func TestVerbsSupportInformers(t *testing.T) {
	tests := []struct {
		name     string
		verbs    []string
		expected bool
	}{
		{name: "empty verbs", verbs: []string{}, expected: false},
		{name: "only get", verbs: []string{"get"}, expected: false},
		{name: "get list", verbs: []string{"get", "list"}, expected: false},
		{name: "list watch", verbs: []string{"list", "watch"}, expected: true},
		{name: "get watch", verbs: []string{"get", "watch"}, expected: false},
		{name: "all three", verbs: []string{"get", "list", "watch"}, expected: true},
		{name: "create update", verbs: []string{"create", "update"}, expected: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := verbsSupportInformers(tc.verbs)
			if got != tc.expected {
				t.Errorf("verbsSupportInformers(%v) = %v, want %v", tc.verbs, got, tc.expected)
			}
		})
	}
}

func TestDestinationsMatch(t *testing.T) {
	tests := []struct {
		name     string
		resolved sets.Set[string]
		binding  []v1alpha1.Destination
		expected bool
	}{
		{name: "both empty", resolved: sets.New[string](), binding: []v1alpha1.Destination{}, expected: true},
		{name: "single match", resolved: sets.New("c1"), binding: []v1alpha1.Destination{{ClusterId: "c1"}}, expected: true},
		{name: "single different", resolved: sets.New("c1"), binding: []v1alpha1.Destination{{ClusterId: "c2"}}, expected: false},
		{name: "multiple same", resolved: sets.New("c1", "c2"), binding: []v1alpha1.Destination{{ClusterId: "c1"}, {ClusterId: "c2"}}, expected: true},
		{name: "multiple different order", resolved: sets.New("c1", "c2"), binding: []v1alpha1.Destination{{ClusterId: "c2"}, {ClusterId: "c1"}}, expected: true},
		{name: "different lengths", resolved: sets.New("c1"), binding: []v1alpha1.Destination{{ClusterId: "c1"}, {ClusterId: "c2"}}, expected: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := destinationsMatch(tc.resolved, tc.binding)
			if got != tc.expected {
				t.Errorf("destinationsMatch(%v, %v) = %v, want %v", tc.resolved, tc.binding, got, tc.expected)
			}
		})
	}
}

func TestSortBindingWorkloadObjects(t *testing.T) {
	tests := []struct {
		name     string
		input    *v1alpha1.DownsyncObjectClauses
		expected *v1alpha1.DownsyncObjectClauses
	}{
		{
			name:     "empty",
			input:    &v1alpha1.DownsyncObjectClauses{},
			expected: &v1alpha1.DownsyncObjectClauses{},
		},
		{
			name: "unsorted cluster scope",
			input: &v1alpha1.DownsyncObjectClauses{
				ClusterScope: []v1alpha1.ClusterScopeDownsyncClause{
					{ClusterScopeDownsyncObject: v1alpha1.ClusterScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, Name: "cm-b", ResourceVersion: "2"}},
					{ClusterScopeDownsyncObject: v1alpha1.ClusterScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, Name: "cm-a", ResourceVersion: "1"}},
					{ClusterScopeDownsyncObject: v1alpha1.ClusterScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}, Name: "dep-a", ResourceVersion: "1"}},
				},
			},
			expected: &v1alpha1.DownsyncObjectClauses{
				ClusterScope: []v1alpha1.ClusterScopeDownsyncClause{
					{ClusterScopeDownsyncObject: v1alpha1.ClusterScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, Name: "cm-a", ResourceVersion: "1"}},
					{ClusterScopeDownsyncObject: v1alpha1.ClusterScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, Name: "cm-b", ResourceVersion: "2"}},
					{ClusterScopeDownsyncObject: v1alpha1.ClusterScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}, Name: "dep-a", ResourceVersion: "1"}},
				},
			},
		},
		{
			name: "unsorted namespace scope",
			input: &v1alpha1.DownsyncObjectClauses{
				NamespaceScope: []v1alpha1.NamespaceScopeDownsyncClause{
					{NamespaceScopeDownsyncObject: v1alpha1.NamespaceScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, Namespace: "ns-b", Name: "cm-b", ResourceVersion: "2"}},
					{NamespaceScopeDownsyncObject: v1alpha1.NamespaceScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, Namespace: "ns-a", Name: "cm-a", ResourceVersion: "1"}},
					{NamespaceScopeDownsyncObject: v1alpha1.NamespaceScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "secrets"}, Namespace: "ns-a", Name: "sec-a", ResourceVersion: "1"}},
				},
			},
			expected: &v1alpha1.DownsyncObjectClauses{
				NamespaceScope: []v1alpha1.NamespaceScopeDownsyncClause{
					{NamespaceScopeDownsyncObject: v1alpha1.NamespaceScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, Namespace: "ns-a", Name: "cm-a", ResourceVersion: "1"}},
					{NamespaceScopeDownsyncObject: v1alpha1.NamespaceScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, Namespace: "ns-b", Name: "cm-b", ResourceVersion: "2"}},
					{NamespaceScopeDownsyncObject: v1alpha1.NamespaceScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "secrets"}, Namespace: "ns-a", Name: "sec-a", ResourceVersion: "1"}},
				},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.input.DeepCopy()
			sortBindingWorkloadObjects(got)
			if !bindingWorkloadEqual(got, tc.expected) {
				t.Errorf("sortBindingWorkloadObjects: got %v, want %v", got, tc.expected)
			}
		})
	}
}

func bindingWorkloadEqual(a, b *v1alpha1.DownsyncObjectClauses) bool {
	if len(a.ClusterScope) != len(b.ClusterScope) {
		return false
	}
	for i := range a.ClusterScope {
		if a.ClusterScope[i].GroupVersionResource != b.ClusterScope[i].GroupVersionResource ||
			a.ClusterScope[i].Name != b.ClusterScope[i].Name ||
			a.ClusterScope[i].ResourceVersion != b.ClusterScope[i].ResourceVersion {
			return false
		}
	}
	if len(a.NamespaceScope) != len(b.NamespaceScope) {
		return false
	}
	for i := range a.NamespaceScope {
		if a.NamespaceScope[i].GroupVersionResource != b.NamespaceScope[i].GroupVersionResource ||
			a.NamespaceScope[i].Namespace != b.NamespaceScope[i].Namespace ||
			a.NamespaceScope[i].Name != b.NamespaceScope[i].Name ||
			a.NamespaceScope[i].ResourceVersion != b.NamespaceScope[i].ResourceVersion {
			return false
		}
	}
	return true
}

func TestBindingObjectRefToDataFromWorkload(t *testing.T) {
	tests := []struct {
		name     string
		input    *v1alpha1.DownsyncObjectClauses
		expected map[objectRef]*ObjectData
	}{
		{
			name:     "empty",
			input:    &v1alpha1.DownsyncObjectClauses{},
			expected: map[objectRef]*ObjectData{},
		},
		{
			name: "cluster scope only",
			input: &v1alpha1.DownsyncObjectClauses{
				ClusterScope: []v1alpha1.ClusterScopeDownsyncClause{
					{ClusterScopeDownsyncObject: v1alpha1.ClusterScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "configmaps"}, Name: "cm1", ResourceVersion: "10"}, DownsyncModulation: v1alpha1.DownsyncModulation{CreateOnly: true}},
				},
			},
			expected: map[objectRef]*ObjectData{
				{
					GroupVersionResource: testGVR("", "v1", "configmaps"),
					ObjectName:           cache.ObjectName{Name: "cm1", Namespace: metav1.NamespaceNone},
				}: {ResourceVersion: "10", Modulation: DownsyncModulationFromExternal(v1alpha1.DownsyncModulation{CreateOnly: true})},
			},
		},
		{
			name: "namespace scope only",
			input: &v1alpha1.DownsyncObjectClauses{
				NamespaceScope: []v1alpha1.NamespaceScopeDownsyncClause{
					{NamespaceScopeDownsyncObject: v1alpha1.NamespaceScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "secrets"}, Namespace: "ns1", Name: "sec1", ResourceVersion: "20"}, DownsyncModulation: v1alpha1.DownsyncModulation{CreateOnly: false}},
				},
			},
			expected: map[objectRef]*ObjectData{
				{
					GroupVersionResource: testGVR("", "v1", "secrets"),
					ObjectName:           cache.ObjectName{Name: "sec1", Namespace: "ns1"},
				}: {ResourceVersion: "20", Modulation: DownsyncModulationFromExternal(v1alpha1.DownsyncModulation{CreateOnly: false})},
			},
		},
		{
			name: "mixed scope",
			input: &v1alpha1.DownsyncObjectClauses{
				ClusterScope: []v1alpha1.ClusterScopeDownsyncClause{
					{ClusterScopeDownsyncObject: v1alpha1.ClusterScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "nodes"}, Name: "node1", ResourceVersion: "5"}, DownsyncModulation: v1alpha1.DownsyncModulation{}},
				},
				NamespaceScope: []v1alpha1.NamespaceScopeDownsyncClause{
					{NamespaceScopeDownsyncObject: v1alpha1.NamespaceScopeDownsyncObject{GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "pods"}, Namespace: "ns2", Name: "pod1", ResourceVersion: "15"}, DownsyncModulation: v1alpha1.DownsyncModulation{StatusCollectors: []string{"sc1"}}},
				},
			},
			expected: map[objectRef]*ObjectData{
				{
					GroupVersionResource: testGVR("", "v1", "nodes"),
					ObjectName:           cache.ObjectName{Name: "node1", Namespace: metav1.NamespaceNone},
				}: {ResourceVersion: "5", Modulation: DownsyncModulationFromExternal(v1alpha1.DownsyncModulation{})},
				{
					GroupVersionResource: testGVR("", "v1", "pods"),
					ObjectName:           cache.ObjectName{Name: "pod1", Namespace: "ns2"},
				}: {ResourceVersion: "15", Modulation: DownsyncModulationFromExternal(v1alpha1.DownsyncModulation{StatusCollectors: []string{"sc1"}})},
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := bindingObjectRefToDataFromWorkload(tc.input)
			if !objectRefMapEqual(got, tc.expected) {
				t.Errorf("bindingObjectRefToDataFromWorkload: got %v, want %v", got, tc.expected)
			}
		})
	}
}

func objectRefMapEqual(a, b map[objectRef]*ObjectData) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		bv, ok := b[k]
		if !ok {
			return false
		}
		if v.ResourceVersion != bv.ResourceVersion ||
			!v.Modulation.Equal(bv.Modulation) {
			return false
		}
	}
	return true
}
