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

package filtering

import (
	"reflect"
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestCleanJobSelector(t *testing.T) {
	const controllerUID = "batch.kubernetes.io/controller-uid"

	tests := []struct {
		name             string
		spec             map[string]any
		wantSelector     map[string]any
		wantHasSelector  bool
		wantTemplateKeep map[string]any
	}{
		{
			name: "generated selector is removed when manualSelector is unset",
			spec: map[string]any{
				"selector": map[string]any{"matchLabels": map[string]any{controllerUID: "abc"}},
			},
			wantHasSelector: false,
		},
		{
			name: "generated selector is removed when manualSelector is false",
			spec: map[string]any{
				"manualSelector": false,
				"selector":       map[string]any{"matchLabels": map[string]any{controllerUID: "abc"}},
			},
			wantHasSelector: false,
		},
		{
			name: "user selector is kept when manualSelector is true",
			spec: map[string]any{
				"manualSelector": true,
				"selector":       map[string]any{"matchLabels": map[string]any{"job": "job-manual-selector"}},
				"template": map[string]any{
					"metadata": map[string]any{"labels": map[string]any{"job": "job-manual-selector"}},
				},
			},
			wantHasSelector:  true,
			wantSelector:     map[string]any{"matchLabels": map[string]any{"job": "job-manual-selector"}},
			wantTemplateKeep: map[string]any{"job": "job-manual-selector"},
		},
		{
			name: "only generated keys are stripped from a manual selector",
			spec: map[string]any{
				"manualSelector": true,
				"selector": map[string]any{"matchLabels": map[string]any{
					"job":            "job-manual-selector",
					controllerUID:    "abc",
					"controller-uid": "abc",
				}},
			},
			wantHasSelector: true,
			wantSelector:    map[string]any{"matchLabels": map[string]any{"job": "job-manual-selector"}},
		},
		{
			name: "generated matchExpressions requirements are stripped from a manual selector",
			spec: map[string]any{
				"manualSelector": true,
				"selector": map[string]any{
					"matchLabels": map[string]any{"job": "job-manual-selector"},
					"matchExpressions": []any{
						map[string]any{"key": controllerUID, "operator": "Exists"},
						map[string]any{"key": "tier", "operator": "In", "values": []any{"batch"}},
					},
				},
			},
			wantHasSelector: true,
			wantSelector: map[string]any{
				"matchLabels": map[string]any{"job": "job-manual-selector"},
				"matchExpressions": []any{
					map[string]any{"key": "tier", "operator": "In", "values": []any{"batch"}},
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			job := &unstructured.Unstructured{Object: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata":   map[string]any{"name": "j", "namespace": "ns"},
				"spec":       tc.spec,
			}}

			cleanJob(job)

			gotSelector, found, err := unstructured.NestedMap(job.Object, "spec", "selector")
			if err != nil {
				t.Fatalf("reading spec.selector: %v", err)
			}
			if found != tc.wantHasSelector {
				t.Fatalf("spec.selector present = %v, want %v (selector %v)", found, tc.wantHasSelector, gotSelector)
			}
			if tc.wantHasSelector && !reflect.DeepEqual(gotSelector, tc.wantSelector) {
				t.Errorf("spec.selector = %v, want %v", gotSelector, tc.wantSelector)
			}
			if tc.wantTemplateKeep != nil {
				gotLabels, _, _ := unstructured.NestedMap(job.Object, "spec", "template", "metadata", "labels")
				if !reflect.DeepEqual(gotLabels, tc.wantTemplateKeep) {
					t.Errorf("pod template labels = %v, want %v", gotLabels, tc.wantTemplateKeep)
				}
			}
		})
	}
}
