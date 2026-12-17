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
	"time"

	"github.com/kubestellar/kubestellar/api/control/v1alpha1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
)

func TestShouldQueueBindingOnUpdate(t *testing.T) {
	testCases := []struct {
		name     string
		old      *v1alpha1.Binding
		new      *v1alpha1.Binding
		expected bool
	}{
		{
			name:     "same generation no conditions",
			old:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}},
			new:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}},
			expected: false,
		},
		{
			name:     "generation changed",
			old:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}},
			new:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 2}},
			expected: true,
		},
		{
			name:     "conditions count differs",
			old:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}, Status: v1alpha1.BindingStatus{Conditions: []v1alpha1.BindingPolicyCondition{{Type: v1alpha1.ConditionType("Ready"), Status: corev1.ConditionTrue}}}},
			new:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}},
			expected: true,
		},
		{
			name:     "same conditions",
			old:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}, Status: v1alpha1.BindingStatus{Conditions: []v1alpha1.BindingPolicyCondition{{Type: v1alpha1.ConditionType("Ready"), Status: corev1.ConditionTrue}}}},
			new:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}, Status: v1alpha1.BindingStatus{Conditions: []v1alpha1.BindingPolicyCondition{{Type: v1alpha1.ConditionType("Ready"), Status: corev1.ConditionTrue}}}},
			expected: false,
		},
		{
			name:     "condition status differs",
			old:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}, Status: v1alpha1.BindingStatus{Conditions: []v1alpha1.BindingPolicyCondition{{Type: v1alpha1.ConditionType("Ready"), Status: corev1.ConditionTrue}}}},
			new:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}, Status: v1alpha1.BindingStatus{Conditions: []v1alpha1.BindingPolicyCondition{{Type: v1alpha1.ConditionType("Ready"), Status: corev1.ConditionFalse}}}},
			expected: true,
		},
		{
			name:     "errors differ",
			old:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}, Status: v1alpha1.BindingStatus{Errors: []string{"a"}}},
			new:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}, Status: v1alpha1.BindingStatus{Errors: []string{"b"}}},
			expected: true,
		},
		{
			name:     "errors same",
			old:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}, Status: v1alpha1.BindingStatus{Errors: []string{"a"}}},
			new:      &v1alpha1.Binding{ObjectMeta: metav1.ObjectMeta{Generation: 1}, Status: v1alpha1.BindingStatus{Errors: []string{"a"}}},
			expected: false,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := shouldQueueBindingOnUpdate(tc.old, tc.new)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestShouldSkipUpdate(t *testing.T) {
	testCases := []struct {
		name     string
		old      metav1.Object
		new      metav1.Object
		expected bool
	}{
		{name: "same resourceVersion", old: &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{ResourceVersion: "1"}}, new: &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{ResourceVersion: "1"}}, expected: true},
		{name: "different resourceVersion", old: &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{ResourceVersion: "1"}}, new: &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{ResourceVersion: "2"}}, expected: false},
		{name: "both empty", old: &corev1.ConfigMap{}, new: &corev1.ConfigMap{}, expected: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := shouldSkipUpdate(tc.old, tc.new)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestVerbsSupportInformers(t *testing.T) {
	testCases := []struct {
		name     string
		verbs    []string
		expected bool
	}{
		{name: "list and watch", verbs: []string{"get", "list", "watch"}, expected: true},
		{name: "only list", verbs: []string{"get", "list"}, expected: false},
		{name: "only watch", verbs: []string{"watch"}, expected: false},
		{name: "empty", verbs: nil, expected: false},
		{name: "star does not count", verbs: []string{"*"}, expected: false},
		{name: "list watch reversed", verbs: []string{"watch", "list"}, expected: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := verbsSupportInformers(tc.verbs)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestIsBeingDeleted(t *testing.T) {
	now := metav1.NewTime(time.Now())
	testCases := []struct {
		name     string
		obj      runtime.Object
		expected bool
	}{
		{
			name:     "no deletion timestamp",
			obj:      &corev1.ConfigMap{},
			expected: false,
		},
		{
			name: "with deletion timestamp",
			obj: &corev1.ConfigMap{
				ObjectMeta: metav1.ObjectMeta{
					DeletionTimestamp: &now,
				},
			},
			expected: true,
		},
		{
			name:     "uid only",
			obj:      &corev1.Pod{ObjectMeta: metav1.ObjectMeta{UID: "123"}},
			expected: false,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := isBeingDeleted(tc.obj)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}
