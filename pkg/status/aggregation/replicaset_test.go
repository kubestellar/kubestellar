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

func TestAggregateReplicaSetStatus(t *testing.T) {
	tests := []struct {
		name     string
		statuses []map[string]any
		want     map[string]any
	}{
		{"empty list", nil, map[string]any{
			"replicas":             int64(0),
			"fullyLabeledReplicas": int64(0),
			"readyReplicas":        int64(0),
			"availableReplicas":    int64(0),
			"observedGeneration":   int64(0),
			"conditions":           []any{},
		}},
		{"single status", []map[string]any{
			{"replicas": int64(4), "fullyLabeledReplicas": int64(4), "readyReplicas": int64(3),
				"availableReplicas": int64(3),
				"conditions":        []any{map[string]any{"type": "ReplicaFailure", "reason": "FailedCreate"}},
			},
		}, map[string]any{
			"replicas":             int64(4),
			"fullyLabeledReplicas": int64(4),
			"readyReplicas":        int64(3),
			"availableReplicas":    int64(3),
			"observedGeneration":   int64(0),
			"conditions":           []any{map[string]any{"type": "ReplicaFailure", "reason": "FailedCreate"}},
		}},
		{"multiple statuses min", []map[string]any{
			{"replicas": int64(10), "fullyLabeledReplicas": int64(10), "readyReplicas": int64(9),
				"availableReplicas": int64(9)},
			{"replicas": int64(3), "fullyLabeledReplicas": int64(3), "readyReplicas": int64(2),
				"availableReplicas": int64(2)},
		}, map[string]any{
			"replicas":             int64(3),
			"fullyLabeledReplicas": int64(3),
			"readyReplicas":        int64(2),
			"availableReplicas":    int64(2),
			"observedGeneration":   int64(0),
			"conditions":           []any{},
		}},
		{"invalid types ignored", []map[string]any{
			{"replicas": "four", "fullyLabeledReplicas": int64(4), "readyReplicas": int64(3),
				"availableReplicas": int64(3)},
		}, map[string]any{
			"replicas":             int64(0),
			"fullyLabeledReplicas": int64(4),
			"readyReplicas":        int64(3),
			"availableReplicas":    int64(3),
			"observedGeneration":   int64(0),
			"conditions":           []any{},
		}},
		{"conditions non-replicafailure ignored", []map[string]any{
			{"replicas": int64(3), "fullyLabeledReplicas": int64(3), "readyReplicas": int64(2),
				"availableReplicas": int64(2),
				"conditions":        []any{map[string]any{"type": "Available", "reason": "MinimumReplicasAvailable"}},
			},
		}, map[string]any{
			"replicas":             int64(3),
			"fullyLabeledReplicas": int64(3),
			"readyReplicas":        int64(2),
			"availableReplicas":    int64(2),
			"observedGeneration":   int64(0),
			"conditions":           []any{},
		}},
		{"replica failure condition extracted", []map[string]any{
			{"replicas": int64(3), "fullyLabeledReplicas": int64(3), "readyReplicas": int64(1),
				"availableReplicas": int64(1),
				"conditions":        []any{map[string]any{"type": "ReplicaFailure", "reason": "FailedCreate"}},
			},
		}, map[string]any{
			"replicas":             int64(3),
			"fullyLabeledReplicas": int64(3),
			"readyReplicas":        int64(1),
			"availableReplicas":    int64(1),
			"observedGeneration":   int64(0),
			"conditions":           []any{map[string]any{"type": "ReplicaFailure", "reason": "FailedCreate"}},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AggregateReplicaSetStatus(tt.statuses)
			if err != nil {
				t.Fatalf("AggregateReplicaSetStatus() returned error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("AggregateReplicaSetStatus() = %v, want %v", got, tt.want)
			}
		})
	}
}
