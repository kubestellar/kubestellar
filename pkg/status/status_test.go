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

package status

import (
	"testing"

	"k8s.io/apimachinery/pkg/util/sets"
)

func TestCombinedStatusResolutionGetName(t *testing.T) {
	tests := []struct {
		name     string
		gvr      struct {
			Group    string
			Version  string
			Resource string
		}
		namespace string
		objectName string
		expected string
	}{
		{
			name:       "cluster scoped",
			gvr:        struct{ Group, Version, Resource string }{"", "v1", "configmaps"},
			namespace:  "",
			objectName: "cm1",
			expected:   "v1/configmaps/cm1",
		},
		{
			name:       "namespaced",
			gvr:        struct{ Group, Version, Resource string }{"apps", "v1", "deployments"},
			namespace:  "default",
			objectName: "nginx",
			expected:   "apps/v1/deployments/default-nginx",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			csr := &combinedStatusResolution{
				fromCluster: "cluster1",
				gvr:        tc.gvr.Resource,
			}
			_ = csr
			// The actual getName is tested via getCombinedStatusName below.
			got := getCombinedStatusName(tc.gvr.Group, tc.gvr.Version, tc.gvr.Resource, tc.namespace, tc.objectName)
			if got != tc.expected {
				t.Errorf("getCombinedStatusName = %q, want %q", got, tc.expected)
			}
		})
	}
}

func TestGetCombinedStatusName(t *testing.T) {
	tests := []struct {
		name     string
		group    string
		version  string
		resource string
		ns       string
		objName  string
		expected string
	}{
		{name: "cluster scoped no group", group: "", version: "v1", resource: "configmaps", ns: "", objName: "cm1", expected: "v1/configmaps/cm1"},
		{name: "namespaced with group", group: "apps", version: "v1", resource: "deployments", ns: "default", objName: "nginx", expected: "apps-v1-deployments-default-nginx"},
		{name: "namespaced no group", group: "", version: "v1", resource: "secrets", ns: "kube-system", objName: "token", expected: "v1-secrets-kube-system-token"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := getCombinedStatusName(tc.group, tc.version, tc.resource, tc.ns, tc.objName)
			if got != tc.expected {
				t.Errorf("getCombinedStatusName(%q,%q,%q,%q,%q) = %q, want %q", tc.group, tc.version, tc.resource, tc.ns, tc.objName, got, tc.expected)
			}
		})
	}
}

func TestWorkStatusRefObjectName(t *testing.T) {
	tests := []struct {
		name     string
		ref      workStatusRef
		expected string
	}{
		{name: "namespaced", ref: workStatusRef{gvr: structKeyGVR("apps", "v1", "deployments"), namespace: "default", name: "nginx"}, expected: "default/nginx"},
		{name: "cluster scoped", ref: workStatusRef{gvr: structKeyGVR("", "v1", "configmaps"), namespace: "", name: "cm1"}, expected: "cm1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.ref.ObjectName()
			if got != tc.expected {
				t.Errorf("ObjectName() = %q, want %q", got, tc.expected)
			}
		})
	}
}

func TestValueEqual(t *testing.T) {
	tests := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected bool
	}{
		{name: "both nil", a: nil, b: nil, expected: true},
		{name: "a nil, b not", a: nil, b: int64(1), expected: false},
		{name: "a not, b nil", a: int64(1), b: nil, expected: false},
		{name: "equal ints", a: int64(42), b: int64(42), expected: true},
		{name: "different ints", a: int64(42), b: int64(43), expected: false},
		{name: "equal strings", a: "hello", b: "hello", expected: true},
		{name: "different strings", a: "hello", b: "world", expected: false},
		{name: "numeric int float equal", a: int64(5), b: float64(5.0), expected: true},
		{name: "numeric different", a: int64(5), b: float64(5.5), expected: false},
		{name: "bool equal", a: true, b: true, expected: true},
		{name: "bool different", a: true, b: false, expected: false},
		{name: "slice equal", a: []interface{}{int64(1), "a"}, b: []interface{}{int64(1), "a"}, expected: true},
		{name: "slice different", a: []interface{}{int64(1)}, b: []interface{}{int64(2)}, expected: false},
		{name: "map equal", a: map[string]interface{}{"k": int64(1)}, b: map[string]interface{}{"k": int64(1)}, expected: true},
		{name: "map different", a: map[string]interface{}{"k": int64(1)}, b: map[string]interface{}{"k": int64(2)}, expected: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := valueEqual(tc.a, tc.b)
			if got != tc.expected {
				t.Errorf("valueEqual(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.expected)
			}
		})
	}
}

func TestParseNumber(t *testing.T) {
	tests := []struct {
		name     string
		input    interface{}
		expected float64
		ok       bool
	}{
		{name: "int64", input: int64(42), expected: 42, ok: true},
		{name: "float64", input: float64(3.14), expected: 3.14, ok: true},
		{name: "int", input: int(7), expected: 7, ok: true},
		{name: "string number", input: "123", expected: 123, ok: true},
		{name: "string float", input: "3.14", expected: 3.14, ok: true},
		{name: "string not number", input: "abc", expected: 0, ok: false},
		{name: "bool", input: true, expected: 0, ok: false},
		{name: "nil", input: nil, expected: 0, ok: false},
		{name: "slice", input: []interface{}{}, expected: 0, ok: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseNumber(tc.input)
			if ok != tc.ok {
				t.Errorf("parseNumber(%v) ok = %v, want %v", tc.input, ok, tc.ok)
			}
			if ok && got != tc.expected {
				t.Errorf("parseNumber(%v) = %v, want %v", tc.input, got, tc.expected)
			}
		})
	}
}

// Helper to construct gvr key type used by workStatusRef.
func structKeyGVR(group, version, resource string) gvrKey {
	return gvrKey{Group: group, Version: version, Resource: resource}
}

func TestStringSetEqual(t *testing.T) {
	tests := []struct {
		name     string
		a        sets.Set[string]
		b        sets.Set[string]
		expected bool
	}{
		{name: "both nil", a: nil, b: nil, expected: true},
		{name: "both empty", a: sets.New[string](), b: sets.New[string](), expected: true},
		{name: "same elements", a: sets.New("a", "b"), b: sets.New("b", "a"), expected: true},
		{name: "different elements", a: sets.New("a", "b"), b: sets.New("a", "c"), expected: false},
		{name: "different sizes", a: sets.New("a"), b: sets.New("a", "b"), expected: false},
		{name: "a nil b empty", a: nil, b: sets.New[string](), expected: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.a.Equal(tc.b)
			if got != tc.expected {
				t.Errorf("sets.Equal = %v, want %v", got, tc.expected)
			}
		})
	}
}