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

func TestAggregateStatefulSetStatus(t *testing.T) {
	tests := []struct {
		name     string
		statuses []map[string]any
		want     map[string]any
	}{
		{"empty list", nil, map[string]any{
			"replicas":           int64(0),
			"readyReplicas":      int64(0),
			"currentReplicas":    int64(0),
			"updatedReplicas":    int64(0),
			"availableReplicas":  int64(0),
			"observedGeneration": int64(0),
		}},
		{"single status", []map[string]any{
			{"replicas": int64(3), "readyReplicas": int64(3),
				"currentReplicas": int64(3), "updatedReplicas": int64(3),
				"availableReplicas": int64(3), "observedGeneration": int64(1),
				"collisionCount": int64(0), "currentRevision": "rev-1",
				"updateRevision": "rev-2"},
		}, map[string]any{
			"replicas":           int64(3),
			"readyReplicas":      int64(3),
			"currentReplicas":    int64(3),
			"updatedReplicas":    int64(3),
			"availableReplicas":  int64(3),
			"observedGeneration": int64(1),
		}},
		{"multiple statuses min", []map[string]any{
			{"replicas": int64(10), "readyReplicas": int64(9),
				"currentReplicas": int64(10), "updatedReplicas": int64(10),
				"availableReplicas": int64(9), "observedGeneration": int64(1),
				"collisionCount": int64(0), "currentRevision": "rev-1",
				"updateRevision": "rev-2"},
			{"replicas": int64(2), "readyReplicas": int64(1),
				"currentReplicas": int64(2), "updatedReplicas": int64(2),
				"availableReplicas": int64(1), "observedGeneration": int64(3),
				"collisionCount": int64(2), "currentRevision": "rev-3",
				"updateRevision": "rev-4"},
		}, map[string]any{
			"replicas":           int64(2),
			"readyReplicas":      int64(1),
			"currentReplicas":    int64(2),
			"updatedReplicas":    int64(2),
			"availableReplicas":  int64(1),
			"observedGeneration": int64(1),
		}},
		{"invalid types ignored", []map[string]any{
			{"replicas": "three", "readyReplicas": int64(3),
				"currentReplicas": int64(3), "updatedReplicas": int64(3),
				"availableReplicas": int64(3), "observedGeneration": int64(1)},
		}, map[string]any{
			"replicas":           int64(0),
			"readyReplicas":      int64(3),
			"currentReplicas":    int64(3),
			"updatedReplicas":    int64(3),
			"availableReplicas":  int64(3),
			"observedGeneration": int64(1),
		}},
		{"missing fields", []map[string]any{
			{"replicas": int64(3), "readyReplicas": int64(3),
				"observedGeneration": int64(1)},
			{"replicas": int64(2), "currentReplicas": int64(2)},
		}, map[string]any{
			"replicas":           int64(2),
			"readyReplicas":      int64(3),
			"currentReplicas":    int64(2),
			"updatedReplicas":    int64(0),
			"availableReplicas":  int64(0),
			"observedGeneration": int64(1),
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AggregateStatefulSetStatus(tt.statuses)
			if err != nil {
				t.Fatalf("AggregateStatefulSetStatus() returned error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("AggregateStatefulSetStatus() = %v, want %v", got, tt.want)
			}
		})
	}
}
