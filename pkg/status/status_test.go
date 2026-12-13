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

	extv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/client-go/tools/cache"

	"github.com/kubestellar/kubestellar/api/control/v1alpha1"
)

func strP(s string) *string { return &s }
func boolP(b bool) *bool    { return &b }
func numP(s string) *string { return &s }

func TestGetCombinedStatusName(t *testing.T) {
	tests := []struct{ name, bindingUID, sourceUID, want string }{
		{"joined by dot", "b-uid", "s-uid", "s-uid.b-uid"},
		{"empty binding", "", "s1", "s1."},
		{"empty source", "b1", "", ".b1"},
		{"both empty", "", "", "."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := getCombinedStatusName(tc.bindingUID, tc.sourceUID); got != tc.want {
				t.Errorf("getCombinedStatusName(%q,%q)=%q want %q", tc.bindingUID, tc.sourceUID, got, tc.want)
			}
		})
	}
}

func TestWorkStatusRefObjectName(t *testing.T) {
	tests := []struct {
		name string
		ref  workStatusRef
		want cache.ObjectName
	}{
		{"namespaced", workStatusRef{Name: "ws1", WECName: "wec-a"}, cache.ObjectName{Namespace: "wec-a", Name: "ws1"}},
		{"empty ns", workStatusRef{Name: "ws2"}, cache.ObjectName{Namespace: "", Name: "ws2"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.ref.ObjectName(); got != tc.want {
				t.Errorf("ObjectName()=%v want %v", got, tc.want)
			}
		})
	}
}

func TestValueEqual(t *testing.T) {
	obj := func(raw string) *extv1.JSON { return &extv1.JSON{Raw: []byte(raw)} }
	tests := []struct {
		name string
		a, b *v1alpha1.Value
		want bool
	}{
		{"string equal", &v1alpha1.Value{Type: v1alpha1.TypeString, String: strP("hi")}, &v1alpha1.Value{Type: v1alpha1.TypeString, String: strP("hi")}, true},
		{"string diff", &v1alpha1.Value{Type: v1alpha1.TypeString, String: strP("hi")}, &v1alpha1.Value{Type: v1alpha1.TypeString, String: strP("bye")}, false},
		{"number equal int", &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: numP("42")}, &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: numP("42")}, true},
		{"number diff", &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: numP("42")}, &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: numP("43")}, false},
		{"number float equal", &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: numP("3.14")}, &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: numP("3.14")}, true},
		{"number invalid", &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: numP("abc")}, &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: numP("abc")}, false},
		{"bool equal", &v1alpha1.Value{Type: v1alpha1.TypeBool, Bool: boolP(true)}, &v1alpha1.Value{Type: v1alpha1.TypeBool, Bool: boolP(true)}, true},
		{"bool diff", &v1alpha1.Value{Type: v1alpha1.TypeBool, Bool: boolP(true)}, &v1alpha1.Value{Type: v1alpha1.TypeBool, Bool: boolP(false)}, false},
		{"null equal", &v1alpha1.Value{Type: v1alpha1.TypeNull}, &v1alpha1.Value{Type: v1alpha1.TypeNull}, true},
		{"type mismatch", &v1alpha1.Value{Type: v1alpha1.TypeString, String: strP("1")}, &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: numP("1")}, false},
		{"object equal", &v1alpha1.Value{Type: v1alpha1.TypeObject, Object: obj(`{"k":1}`)}, &v1alpha1.Value{Type: v1alpha1.TypeObject, Object: obj(`{"k":1}`)}, true},
		{"object diff", &v1alpha1.Value{Type: v1alpha1.TypeObject, Object: obj(`{"k":1}`)}, &v1alpha1.Value{Type: v1alpha1.TypeObject, Object: obj(`{"k":2}`)}, false},
		{"array unsupported", &v1alpha1.Value{Type: v1alpha1.TypeArray, Array: obj(`[1]`)}, &v1alpha1.Value{Type: v1alpha1.TypeArray, Array: obj(`[1]`)}, false},
		{"invalid string nil ptr", &v1alpha1.Value{Type: v1alpha1.TypeString}, &v1alpha1.Value{Type: v1alpha1.TypeString, String: strP("x")}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := valueEqual(tc.a, tc.b); got != tc.want {
				t.Errorf("valueEqual=%v want %v", got, tc.want)
			}
		})
	}
}

func TestParseNumber(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    interface{}
		wantErr bool
	}{
		{"int", "42", int64(42), false},
		{"negative int", "-7", int64(-7), false},
		{"float", "3.14", float64(3.14), false},
		{"zero", "0", int64(0), false},
		{"not number", "abc", nil, true},
		{"empty", "", nil, true},
		{"bool word", "true", nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseNumber(tc.input)
			if tc.wantErr != (err != nil) {
				t.Fatalf("parseNumber(%q) err=%v wantErr=%v", tc.input, err, tc.wantErr)
			}
			if !tc.wantErr && got != tc.want {
				t.Errorf("parseNumber(%q)=%#v want %#v", tc.input, got, tc.want)
			}
		})
	}
}
