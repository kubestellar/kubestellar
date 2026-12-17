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

package aggregation

import (
	"testing"
)

func TestGetMin(t *testing.T) {
	tests := []struct {
		name     string
		statuses []map[string]interface{}
		field    string
		want     int64
	}{
		{"empty list returns 0", nil, "replicas", 0},
		{"field missing returns 0", []map[string]interface{}{{}}, "replicas", 0},
		{"non-int64 ignored", []map[string]interface{}{{"replicas": "two"}}, "replicas", 0},
		{"single value", []map[string]interface{}{{"replicas": int64(5)}}, "replicas", 5},
		{"minimum selected", []map[string]interface{}{{"replicas": int64(10)}, {"replicas": int64(3)}, {"replicas": int64(7)}}, "replicas", 3},
		{"mixed entries skip invalid", []map[string]interface{}{{"replicas": int64(10)}, {"replicas": "bad"}, {"replicas": int64(3)}}, "replicas", 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GetMin(tt.statuses, tt.field); got != tt.want {
				t.Errorf("GetMin() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestGetMax(t *testing.T) {
	tests := []struct {
		name     string
		statuses []map[string]interface{}
		field    string
		want     int64
	}{
		{"empty list returns 0", nil, "unavailableReplicas", 0},
		{"field missing returns 0", []map[string]interface{}{{}}, "unavailableReplicas", 0},
		{"non-int64 ignored", []map[string]interface{}{{"unavailableReplicas": "two"}}, "unavailableReplicas", 0},
		{"single value", []map[string]interface{}{{"unavailableReplicas": int64(5)}}, "unavailableReplicas", 5},
		{"maximum selected", []map[string]interface{}{{"unavailableReplicas": int64(10)}, {"unavailableReplicas": int64(3)}, {"unavailableReplicas": int64(7)}}, "unavailableReplicas", 10},
		{"mixed entries skip invalid", []map[string]interface{}{{"unavailableReplicas": int64(10)}, {"unavailableReplicas": "bad"}, {"unavailableReplicas": int64(3)}}, "unavailableReplicas", 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GetMax(tt.statuses, tt.field); got != tt.want {
				t.Errorf("GetMax() = %d, want %d", got, tt.want)
			}
		})
	}
}
