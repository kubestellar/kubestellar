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
	"reflect"
	"testing"
)

func TestAggregateDeploymentStatus(t *testing.T) {
	tests := []struct {
		name     string
		statuses []map[string]any
		want     map[string]any
	}{
		{"empty list", nil, map[string]any{
			"replicas":            int64(0),
			"updatedReplicas":     int64(0),
			"availableReplicas":   int64(0),
			"readyReplicas":       int64(0),
			"unavailableReplicas": int64(0),
			"observedGeneration":  int64(0),
			"conditions":          []any{},
		}},
		{"single status", []map[string]any{
			{"replicas": int64(3), "updatedReplicas": int64(2), "availableReplicas": int64(2),
				"readyReplicas": int64(2), "unavailableReplicas": int64(1), "observedGeneration": int64(1),
				"conditions": []any{map[string]any{"type": "Progressing", "reason": "ProgressDeadlineExceeded"}},
			},
		}, map[string]any{
			"replicas":            int64(3),
			"updatedReplicas":     int64(2),
			"availableReplicas":   int64(2),
			"readyReplicas":       int64(2),
			"unavailableReplicas": int64(1),
			"observedGeneration":  int64(1),
			"conditions":          []any{map[string]any{"type": "Progressing", "reason": "ProgressDeadlineExceeded"}},
		}},
		{"multiple statuses min/max", []map[string]any{
			{"replicas": int64(10), "updatedReplicas": int64(9), "availableReplicas": int64(9),
				"readyReplicas": int64(9), "unavailableReplicas": int64(1), "observedGeneration": int64(1)},
			{"replicas": int64(5), "updatedReplicas": int64(4), "availableReplicas": int64(4),
				"readyReplicas": int64(4), "unavailableReplicas": int64(3), "observedGeneration": int64(2)},
		}, map[string]any{
			"replicas":            int64(5),
			"updatedReplicas":     int64(4),
			"availableReplicas":   int64(4),
			"readyReplicas":       int64(4),
			"unavailableReplicas": int64(3),
			"observedGeneration":  int64(1),
			"conditions":          []any{},
		}},
		{"invalid types ignored", []map[string]any{
			{"replicas": "ten", "updatedReplicas": int64(2), "availableReplicas": int64(2),
				"readyReplicas": int64(2), "unavailableReplicas": int64(0), "observedGeneration": int64(0)},
		}, map[string]any{
			"replicas":            int64(0),
			"updatedReplicas":     int64(2),
			"availableReplicas":   int64(2),
			"readyReplicas":       int64(2),
			"unavailableReplicas": int64(0),
			"observedGeneration":  int64(0),
			"conditions":          []any{},
		}},
		{"conditions missing yields empty", []map[string]any{
			{"replicas": int64(3), "updatedReplicas": int64(2), "availableReplicas": int64(2),
				"readyReplicas": int64(2), "unavailableReplicas": int64(0), "observedGeneration": int64(0)},
		}, map[string]any{
			"replicas":            int64(3),
			"updatedReplicas":     int64(2),
			"availableReplicas":   int64(2),
			"readyReplicas":       int64(2),
			"unavailableReplicas": int64(0),
			"observedGeneration":  int64(0),
			"conditions":          []any{},
		}},
		{"condition not progressing deadline exceeds ignored", []map[string]any{
			{"replicas": int64(3), "updatedReplicas": int64(2), "availableReplicas": int64(2),
				"readyReplicas": int64(2), "unavailableReplicas": int64(0), "observedGeneration": int64(0),
				"conditions": []any{map[string]any{"type": "Available", "reason": "MinimumReplicasAvailable"}},
			},
		}, map[string]any{
			"replicas":            int64(3),
			"updatedReplicas":     int64(2),
			"availableReplicas":   int64(2),
			"readyReplicas":       int64(2),
			"unavailableReplicas": int64(0),
			"observedGeneration":  int64(0),
			"conditions":          []any{},
		}},
		{"progress deadline condition extracted", []map[string]any{
			{"replicas": int64(3), "updatedReplicas": int64(1), "availableReplicas": int64(1),
				"readyReplicas": int64(1), "unavailableReplicas": int64(0), "observedGeneration": int64(0),
				"conditions": []any{map[string]any{"type": "Progressing", "reason": "ProgressDeadlineExceeded"}},
			},
		}, map[string]any{
			"replicas":            int64(3),
			"updatedReplicas":     int64(1),
			"availableReplicas":   int64(1),
			"readyReplicas":       int64(1),
			"unavailableReplicas": int64(0),
			"observedGeneration":  int64(0),
			"conditions":          []any{map[string]any{"type": "Progressing", "reason": "ProgressDeadlineExceeded"}},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AggregateDeploymentStatus(tt.statuses)
			if err != nil {
				t.Fatalf("AggregateDeploymentStatus() returned error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("AggregateDeploymentStatus() = %v, want %v", got, tt.want)
			}
		})
	}
}
