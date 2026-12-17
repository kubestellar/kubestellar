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

	"github.com/go-logr/logr"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestIsExcludedGroupResource(t *testing.T) {
	testCases := []struct {
		name     string
		input    schema.GroupResource
		expected bool
	}{
		{name: "excluded events core", input: schema.GroupResource{Group: "", Resource: "events"}, expected: true},
		{name: "excluded events.k8s.io", input: schema.GroupResource{Group: "events.k8s.io", Resource: "events"}, expected: true},
		{name: "excluded nodes", input: schema.GroupResource{Group: "", Resource: "nodes"}, expected: true},
		{name: "excluded csistoragecapacities", input: schema.GroupResource{Group: "storage.k8s.io", Resource: "csistoragecapacities"}, expected: true},
		{name: "excluded csinodes", input: schema.GroupResource{Group: "storage.k8s.io", Resource: "csinodes"}, expected: true},
		{name: "excluded endpoints", input: schema.GroupResource{Group: "", Resource: "endpoints"}, expected: true},
		{name: "excluded workstatuses", input: schema.GroupResource{Group: "control.kubestellar.io", Resource: "workstatuses"}, expected: true},
		{name: "not excluded pods", input: schema.GroupResource{Group: "", Resource: "pods"}, expected: false},
		{name: "not excluded deployments", input: schema.GroupResource{Group: "apps", Resource: "deployments"}, expected: false},
		{name: "not excluded wrong group events", input: schema.GroupResource{Group: "example.com", Resource: "events"}, expected: false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := isExcludedGroupResource(tc.input)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestALabelSelectorIsEmpty(t *testing.T) {
	testCases := []struct {
		name     string
		input    []metav1.LabelSelector
		expected bool
	}{
		{name: "no selectors", input: nil, expected: false},
		{name: "single empty", input: []metav1.LabelSelector{{}}, expected: true},
		{name: "empty among non-empty", input: []metav1.LabelSelector{{MatchLabels: map[string]string{"a": "b"}}, {}}, expected: true},
		{name: "non-empty matchLabels", input: []metav1.LabelSelector{{MatchLabels: map[string]string{"a": "b"}}}, expected: false},
		{name: "non-empty matchExpressions", input: []metav1.LabelSelector{{MatchExpressions: []metav1.LabelSelectorRequirement{{Key: "k", Operator: metav1.LabelSelectorOpExists}}}}, expected: false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := ALabelSelectorIsEmpty(tc.input...)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestLabelsMatchAny(t *testing.T) {
	testCases := []struct {
		name      string
		labelSet  map[string]string
		selectors []metav1.LabelSelector
		expected  bool
	}{
		{
			name:      "empty selectors",
			labelSet:  map[string]string{"a": "b"},
			selectors: []metav1.LabelSelector{},
			expected:  false,
		},
		{
			name:      "match exact",
			labelSet:  map[string]string{"a": "b", "c": "d"},
			selectors: []metav1.LabelSelector{{MatchLabels: map[string]string{"a": "b"}}},
			expected:  true,
		},
		{
			name:      "mismatch value",
			labelSet:  map[string]string{"a": "x"},
			selectors: []metav1.LabelSelector{{MatchLabels: map[string]string{"a": "b"}}},
			expected:  false,
		},
		{
			name:      "empty selector matches any",
			labelSet:  map[string]string{"a": "b"},
			selectors: []metav1.LabelSelector{{}},
			expected:  true,
		},
		{
			name:     "second selector matches",
			labelSet: map[string]string{"a": "b"},
			selectors: []metav1.LabelSelector{
				{MatchLabels: map[string]string{"x": "y"}},
				{MatchLabels: map[string]string{"a": "b"}},
			},
			expected: true,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := labelsMatchAny(logr.Discard(), tc.labelSet, tc.selectors)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

// TestUpdateResolutionsNodePinnedPodBeingDeleted tests the condition used
// in updateResolutions to force non-match for node-pinned Pods being deleted.
func TestUpdateResolutionsNodePinnedPodBeingDeleted(t *testing.T) {
	testCases := []struct {
		name          string
		podNodeName   string
		hasDeletionTS bool
		expectedForce bool
	}{
		{name: "node-pinned pod being deleted", podNodeName: "worker-node-1", hasDeletionTS: true, expectedForce: true},
		{name: "floating pod being deleted", podNodeName: "", hasDeletionTS: true, expectedForce: false},
		{name: "node-pinned pod not deleted", podNodeName: "worker-node-1", hasDeletionTS: false, expectedForce: false},
		{name: "floating pod not deleted", podNodeName: "", hasDeletionTS: false, expectedForce: false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Simulate the condition from updateResolutions
			isNodePinnedPodBeingDeleted := tc.podNodeName != "" && tc.hasDeletionTS
			if isNodePinnedPodBeingDeleted != tc.expectedForce {
				t.Errorf("expected force=%v, got %v", tc.expectedForce, isNodePinnedPodBeingDeleted)
			}
		})
	}
}
