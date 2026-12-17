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

func TestAggregateDaemonSetStatus(t *testing.T) {
	tests := []struct {
		name     string
		statuses []map[string]any
		want     map[string]any
	}{
		{"empty list", nil, map[string]any{
			"currentNumberScheduled": int64(0),
			"numberMisscheduled":     int64(0),
			"desiredNumberScheduled": int64(0),
			"numberReady":            int64(0),
			"observedGeneration":     int64(0),
			"updatedNumberScheduled": int64(0),
			"numberAvailable":        int64(0),
		}},
		{"single status", []map[string]any{
			{"currentNumberScheduled": int64(3), "numberMisscheduled": int64(0),
				"desiredNumberScheduled": int64(3), "numberReady": int64(3),
				"observedGeneration": int64(1), "updatedNumberScheduled": int64(3),
				"numberAvailable": int64(3), "collisionCount": int64(0)},
		}, map[string]any{
			"currentNumberScheduled": int64(3),
			"numberMisscheduled":     int64(0),
			"desiredNumberScheduled": int64(3),
			"numberReady":            int64(3),
			"observedGeneration":     int64(1),
			"updatedNumberScheduled": int64(3),
			"numberAvailable":        int64(3),
		}},
		{"multiple statuses min/max", []map[string]any{
			{"currentNumberScheduled": int64(10), "numberMisscheduled": int64(1),
				"desiredNumberScheduled": int64(10), "numberReady": int64(9),
				"observedGeneration": int64(1), "updatedNumberScheduled": int64(10),
				"numberAvailable": int64(9), "collisionCount": int64(0)},
			{"currentNumberScheduled": int64(2), "numberMisscheduled": int64(5),
				"desiredNumberScheduled": int64(2), "numberReady": int64(1),
				"observedGeneration": int64(3), "updatedNumberScheduled": int64(2),
				"numberAvailable": int64(1), "collisionCount": int64(2)},
		}, map[string]any{
			"currentNumberScheduled": int64(2),
			"numberMisscheduled":     int64(5),
			"desiredNumberScheduled": int64(2),
			"numberReady":            int64(1),
			"observedGeneration":     int64(1),
			"updatedNumberScheduled": int64(2),
			"numberAvailable":        int64(1),
		}},
		{"invalid types ignored", []map[string]any{
			{"currentNumberScheduled": "three", "numberMisscheduled": int64(0),
				"desiredNumberScheduled": int64(3), "numberReady": int64(3),
				"observedGeneration": int64(1), "updatedNumberScheduled": int64(3),
				"numberAvailable": int64(3), "collisionCount": int64(0)},
		}, map[string]any{
			"currentNumberScheduled": int64(0),
			"numberMisscheduled":     int64(0),
			"desiredNumberScheduled": int64(3),
			"numberReady":            int64(3),
			"observedGeneration":     int64(1),
			"updatedNumberScheduled": int64(3),
			"numberAvailable":        int64(3),
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := AggregateDaemonSetStatus(tt.statuses)
			if err != nil {
				t.Fatalf("AggregateDaemonSetStatus() returned error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("AggregateDaemonSetStatus() = %v, want %v", got, tt.want)
			}
		})
	}
}
