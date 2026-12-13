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
		{name: "zero gvrs", nGVRs: 0, expected: 0},
		{name: "one gvr", nGVRs: 1, expected: 10},
		{name: "five gvrs", nGVRs: 5, expected: 20},
		{name: "ten gvrs", nGVRs: 10, expected: 25},
		{name: "twenty gvrs", nGVRs: 20, expected: 30},
		{name: "fifty gvrs", nGVRs: 50, expected: 35},
		{name: "hundred gvrs", nGVRs: 100, expected: 40},
		{name: "negative (clamped)", nGVRs: -1, expected: 0},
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
		{name: "events with group", gr: testGroupResource("", "events"), expected: true},
		{name: "componentstatuses", gr: testGroupResource("", "componentstatuses"), expected: true},
		{name: "namespaces", gr: testGroupResource("", "namespaces"), expected: true},
		{name: "nodes", gr: testGroupResource("", "nodes"), expected: true},
		{name: "persistentvolumes", gr: testGroupResource("", "persistentvolumes"), expected: true},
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

func TestShouldQueue(t *testing.T) {
	tests := []struct {
		name          string
		obj           *workQueueItem
		wantQueue     bool
	}{
		{
			name: "nil item",
			obj:  nil,
			wantQueue: false,
		},
		{
			name: "not excluded, queue",
			obj: &workQueueItem{
				gvr: testGVR("", "v1", "configmaps"),
			},
			wantQueue: true,
		},
		{
			name: "excluded events, skip",
			obj: &workQueueItem{
				gvr: testGVR("", "v1", "events"),
			},
			wantQueue: false,
		},
		{
			name: "excluded componentstatuses, skip",
			obj: &workQueueItem{
				gvr: testGVR("", "v1", "componentstatuses"),
			},
			wantQueue: false,
		},
		{
			name: "excluded nodes, skip",
			obj: &workQueueItem{
				gvr: testGVR("", "v1", "nodes"),
			},
			wantQueue: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := shouldQueue(tc.obj)
			if got != tc.wantQueue {
				t.Errorf("shouldQueue(%v) = %v, want %v", tc.obj, got, tc.wantQueue)
			}
		})
	}
}

func TestShouldSkipUpdate(t *testing.T) {
	tests := []struct {
		name      string
		mod       DownsyncModulation
		rvChanged bool
		wantSkip  bool
	}{
		{
			name:      "createOnly false, rv changed",
			mod:       DownsyncModulation{CreateOnly: false},
			rvChanged: true,
			wantSkip:  false,
		},
		{
			name:      "createOnly false, rv not changed",
			mod:       DownsyncModulation{CreateOnly: false},
			rvChanged: false,
			wantSkip:  true,
		},
		{
			name:      "createOnly true, rv changed",
			mod:       DownsyncModulation{CreateOnly: true},
			rvChanged: true,
			wantSkip:  false,
		},
		{
			name:      "createOnly true, rv not changed",
			mod:       DownsyncModulation{CreateOnly: true},
			rvChanged: false,
			wantSkip:  true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := shouldSkipUpdate(tc.mod, tc.rvChanged)
			if got != tc.wantSkip {
				t.Errorf("shouldSkipUpdate(%v, %v) = %v, want %v", tc.mod, tc.rvChanged, got, tc.wantSkip)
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
		{name: "get list", verbs: []string{"get", "list"}, expected: true},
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
		name       string
		a          []v1alpha1.Destination
		b          []v1alpha1.Destination
		expected   bool
	}{
		{name: "both nil", a: nil, b: nil, expected: true},
		{name: "both empty", a: []v1alpha1.Destination{}, b: []v1alpha1.Destination{}, expected: true},
		{name: "a nil, b empty", a: nil, b: []v1alpha1.Destination{}, expected: true},
		{name: "a empty, b nil", a: []v1alpha1.Destination{}, b: nil, expected: true},
		{name: "single same", a: []v1alpha1.Destination{{ClusterId: "c1"}}, b: []v1alpha1.Destination{{ClusterId: "c1"}}, expected: true},
		{name: "single different", a: []v1alpha1.Destination{{ClusterId: "c1"}}, b: []v1alpha1.Destination{{ClusterId: "c2"}}, expected: false},
		{name: "multiple same order", a: []v1alpha1.Destination{{ClusterId: "c1"}, {ClusterId: "c2"}}, b: []v1alpha1.Destination{{ClusterId: "c1"}, {ClusterId: "c2"}}, expected: true},
		{name: "multiple different order", a: []v1alpha1.Destination{{ClusterId: "c1"}, {ClusterId: "c2"}}, b: []v1alpha1.Destination{{ClusterId: "c2"}, {ClusterId: "c1"}}, expected: false},
		{name: "different lengths", a: []v1alpha1.Destination{{ClusterId: "c1"}}, b: []v1alpha1.Destination{{ClusterId: "c1"}, {ClusterId: "c2"}}, expected: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := destinationsMatch(tc.a, tc.b)
			if got != tc.expected {
				t.Errorf("destinationsMatch(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.expected)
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
			name: "empty",
			input: &v1alpha1.DownsyncObjectClauses{},
			expected: &v1alpha1.DownsyncObjectClauses{},
		},
		{
			name: "unsorted cluster scope",
			input: &v1alpha1.DownsyncObjectClauses{
				ClusterScope: []v1alpha1.ClusterScopeDownsyncClause{
					{GroupVersionResource: "v1/configmaps", Name: "cm-b", ResourceVersion: "2"},
					{GroupVersionResource: "v1/configmaps", Name: "cm-a", ResourceVersion: "1"},
					{GroupVersionResource: "apps/v1/deployments", Name: "dep-a", ResourceVersion: "1"},
				},
			},
			expected: &v1alpha1.DownsyncObjectClauses{
				ClusterScope: []v1alpha1.ClusterScopeDownsyncClause{
					{GroupVersionResource: "apps/v1/deployments", Name: "dep-a", ResourceVersion: "1"},
					{GroupVersionResource: "v1/configmaps", Name: "cm-a", ResourceVersion: "1"},
					{GroupVersionResource: "v1/configmaps", Name: "cm-b", ResourceVersion: "2"},
				},
			},
		},
		{
			name: "unsorted namespace scope",
			input: &v1alpha1.DownsyncObjectClauses{
				NamespaceScope: []v1alpha1.NamespaceScopeDownsyncClause{
					{GroupVersionResource: "v1/configmaps", Namespace: "ns-b", Name: "cm-b", ResourceVersion: "2"},
					{GroupVersionResource: "v1/configmaps", Namespace: "ns-a", Name: "cm-a", ResourceVersion: "1"},
					{GroupVersionResource: "v1/secrets", Namespace: "ns-a", Name: "sec-a", ResourceVersion: "1"},
				},
			},
			expected: &v1alpha1.DownsyncObjectClauses{
				NamespaceScope: []v1alpha1.NamespaceScopeDownsyncClause{
					{GroupVersionResource: "v1/configmaps", Namespace: "ns-a", Name: "cm-a", ResourceVersion: "1"},
					{GroupVersionResource: "v1/secrets", Namespace: "ns-a", Name: "sec-a", ResourceVersion: "1"},
					{GroupVersionResource: "v1/configmaps", Namespace: "ns-b", Name: "cm-b", ResourceVersion: "2"},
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
			name: "empty",
			input: &v1alpha1.DownsyncObjectClauses{},
			expected: map[objectRef]*ObjectData{},
		},
		{
			name: "cluster scope only",
			input: &v1alpha1.DownsyncObjectClauses{
				ClusterScope: []v1alpha1.ClusterScopeDownsyncClause{
					{GroupVersionResource: "v1/configmaps", Name: "cm1", ResourceVersion: "10", DownsyncModulation: v1alpha1.DownsyncModulation{CreateOnly: true}},
				},
			},
			expected: map[objectRef]*ObjectData{
				{
					GroupVersionResource: testGVR("", "v1", "configmaps"),
					ObjectName: cache.ObjectName{Name: "cm1", Namespace: cache.NamespaceNone},
				}: {ResourceVersion: "10", Modulation: DownsyncModulationFromExternal(v1alpha1.DownsyncModulation{CreateOnly: true})},
			},
		},
		{
			name: "namespace scope only",
			input: &v1alpha1.DownsyncObjectClauses{
				NamespaceScope: []v1alpha1.NamespaceScopeDownsyncClause{
					{GroupVersionResource: "v1/secrets", Namespace: "ns1", Name: "sec1", ResourceVersion: "20", DownsyncModulation: v1alpha1.DownsyncModulation{CreateOnly: false}},
				},
			},
			expected: map[objectRef]*ObjectData{
				{
					GroupVersionResource: testGVR("", "v1", "secrets"),
					ObjectName: cache.ObjectName{Name: "sec1", Namespace: "ns1"},
				}: {ResourceVersion: "20", Modulation: DownsyncModulationFromExternal(v1alpha1.DownsyncModulation{CreateOnly: false})},
			},
		},
		{
			name: "mixed scope",
			input: &v1alpha1.DownsyncObjectClauses{
				ClusterScope: []v1alpha1.ClusterScopeDownsyncClause{
					{GroupVersionResource: "v1/nodes", Name: "node1", ResourceVersion: "5", DownsyncModulation: v1alpha1.DownsyncModulation{}},
				},
				NamespaceScope: []v1alpha1.NamespaceScopeDownsyncClause{
					{GroupVersionResource: "v1/pods", Namespace: "ns2", Name: "pod1", ResourceVersion: "15", DownsyncModulation: v1alpha1.DownsyncModulation{StatusCollectors: []string{"sc1"}}},
				},
			},
			expected: map[objectRef]*ObjectData{
				{
					GroupVersionResource: testGVR("", "v1", "nodes"),
					ObjectName: cache.ObjectName{Name: "node1", Namespace: cache.NamespaceNone},
				}: {ResourceVersion: "5", Modulation: DownsyncModulationFromExternal(v1alpha1.DownsyncModulation{})},
				{
					GroupVersionResource: testGVR("", "v1", "pods"),
					ObjectName: cache.ObjectName{Name: "pod1", Namespace: "ns2"},
				}: {ResourceVersion: "15", Modulation: DownsyncModulationFromExternal(v1alpha1.DownsyncModulation{StatusCollectors: []string{"sc1"}})}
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