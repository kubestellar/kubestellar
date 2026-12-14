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

package status

import (
	"testing"

	"k8s.io/apimachinery/pkg/util/sets"
)

// Tests for the singleton conflict classification (#1791). The status
// controller logs these at error level instead of silently clearing status
// when BindingPolicies conflict over an object's singleton reported state.

func TestSingletonConflict(t *testing.T) {
	one := sets.New("wec1")
	two := sets.New("wec1", "wec2")
	none := sets.New[string]()
	cases := []struct {
		name         string
		numWS        int
		qualified    sets.Set[string]
		wantConflict bool
	}{
		{"exactly one WEC and one WorkStatus is fine", 1, one, false},
		{"no WorkStatus yet is not a conflict", 0, one, false},
		{"two WorkStatuses for the singleton object conflict", 2, one, true},
		{"three WorkStatuses conflict", 3, one, true},
		{"two qualified WECs conflict", 1, two, true},
		{"zero qualified WECs conflict", 0, none, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := singletonConflict(tc.numWS, tc.qualified)
			if tc.wantConflict && got == "" {
				t.Fatalf("singletonConflict(%d, %v) = %q, want a conflict message", tc.numWS, tc.qualified, got)
			}
			if !tc.wantConflict && got != "" {
				t.Fatalf("singletonConflict(%d, %v) = %q, want no conflict", tc.numWS, tc.qualified, got)
			}
		})
	}
}
