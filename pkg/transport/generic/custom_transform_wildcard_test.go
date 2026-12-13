/*
Copyright 2024 The KubeStellar Authors.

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

package transport

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/sets"

	"github.com/kubestellar/kubestellar/api/control/v1alpha1"
	"github.com/kubestellar/kubestellar/pkg/jsonpath"
)

type fakeCTC struct {
	changes customTransformChanges
}

func (f fakeCTC) getCustomTransformChanges(ctx context.Context, groupResource metav1.GroupResource, bindingName string) customTransformChanges {
	return f.changes
}

func (f fakeCTC) noteCustomTransform(ctx context.Context, name string, ct *v1alpha1.CustomTransform) {
}

func (f fakeCTC) setBindingGroupResources(bindingName string, newGroupResources sets.Set[metav1.GroupResource]) {
}

func TestTransformObjectWildcardRemove(t *testing.T) {
	// HPA object with spec.metrics containing resource fields
	obj := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "autoscaling/v2",
			"kind":       "HorizontalPodAutoscaler",
			"metadata": map[string]any{
				"name":      "test-hpa",
				"namespace": "default",
			},
			"spec": map[string]any{
				"scaleTargetRef": map[string]any{
					"apiVersion": "apps/v1",
					"kind":       "Deployment",
					"name":       "test-deployment",
				},
				"minReplicas": int64(1),
				"maxReplicas": int64(10),
				"metrics": []any{
					map[string]any{
						"type": "Resource",
						"resource": map[string]any{
							"name": "cpu",
							"target": map[string]any{
								"type":               "Utilization",
								"averageUtilization": int64(80),
							},
						},
					},
					map[string]any{
						"type": "Pods",
						"pods": map[string]any{
							"metric": map[string]any{
								"name": "packets-per-second",
							},
							"target": map[string]any{
								"type":         "AverageValue",
								"averageValue": "100",
							},
						},
					},
				},
			},
		},
	}

	// Parse wildcard removal query: remove resource field from each metric
	query, err := jsonpath.ParseQuery("$.spec.metrics[*].resource")
	if err != nil {
		t.Fatalf("Failed to parse query: %v", err)
	}

	ctc := fakeCTC{
		changes: customTransformChanges{
			removes: []jsonpath.Query{query},
		},
	}

	groupResource := metav1.GroupResource{Group: "autoscaling", Resource: "horizontalpodautoscalers"}
	result := TransformObject(context.Background(), ctc, groupResource, obj, "test-binding")

	// Verify metrics[0] no longer has "resource" field
	metrics, found, err := unstructured.NestedSlice(result.Object, "spec", "metrics")
	if err != nil || !found {
		t.Fatalf("Failed to get metrics: found=%v, err=%v", found, err)
	}
	if len(metrics) != 2 {
		t.Fatalf("Expected 2 metrics, got %d", len(metrics))
	}

	metric0, ok := metrics[0].(map[string]any)
	if !ok {
		t.Fatalf("Metric 0 is not a map: %T", metrics[0])
	}
	if _, exists := metric0["resource"]; exists {
		t.Errorf("Expected resource field to be removed from metric 0, but it exists: %v", metric0)
	}
	if metric0["type"] != "Resource" {
		t.Errorf("Expected metric 0 type to be 'Resource', got %v", metric0["type"])
	}

	// Verify metrics[1] unchanged (has no resource field originally)
	metric1, ok := metrics[1].(map[string]any)
	if !ok {
		t.Fatalf("Metric 1 is not a map: %T", metrics[1])
	}
	if _, exists := metric1["resource"]; exists {
		t.Errorf("Metric 1 should not have resource field: %v", metric1)
	}
	if metric1["type"] != "Pods" {
		t.Errorf("Expected metric 1 type to be 'Pods', got %v", metric1["type"])
	}
	if _, exists := metric1["pods"]; !exists {
		t.Errorf("Expected metric 1 to have 'pods' field: %v", metric1)
	}
}
