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

func TestCleanJob(t *testing.T) {
	tests := []struct {
		name  string
		input map[string]any
		want  map[string]any
	}{
		{
			name: "manualSelector true preserves custom selector and matching template labels",
			input: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name":      "job-manual-selector",
					"namespace": "job-msel",
				},
				"spec": map[string]any{
					"manualSelector": true,
					"selector": map[string]any{
						"matchLabels": map[string]any{
							"job": "job-manual-selector",
						},
					},
					"template": map[string]any{
						"metadata": map[string]any{
							"labels": map[string]any{
								"job": "job-manual-selector",
							},
						},
					},
				},
			},
			want: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name":      "job-manual-selector",
					"namespace": "job-msel",
				},
				"spec": map[string]any{
					"manualSelector": true,
					"selector": map[string]any{
						"matchLabels": map[string]any{
							"job": "job-manual-selector",
						},
					},
					"template": map[string]any{
						"metadata": map[string]any{
							"labels": map[string]any{
								"job": "job-manual-selector",
							},
						},
					},
				},
			},
		},
		{
			name: "manualSelector true preserves matchExpressions selector",
			input: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name": "job-manual-expressions",
				},
				"spec": map[string]any{
					"manualSelector": true,
					"selector": map[string]any{
						"matchLabels": map[string]any{
							"app": "worker",
						},
						"matchExpressions": []any{
							map[string]any{
								"key":      "tier",
								"operator": "In",
								"values":   []any{"batch"},
							},
						},
					},
					"template": map[string]any{
						"metadata": map[string]any{
							"labels": map[string]any{
								"app":  "worker",
								"tier": "batch",
							},
						},
					},
				},
			},
			want: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name": "job-manual-expressions",
				},
				"spec": map[string]any{
					"manualSelector": true,
					"selector": map[string]any{
						"matchLabels": map[string]any{
							"app": "worker",
						},
						"matchExpressions": []any{
							map[string]any{
								"key":      "tier",
								"operator": "In",
								"values":   []any{"batch"},
							},
						},
					},
					"template": map[string]any{
						"metadata": map[string]any{
							"labels": map[string]any{
								"app":  "worker",
								"tier": "batch",
							},
						},
					},
				},
			},
		},
		{
			name: "manualSelector true strips generated UID labels, job-tracking, suspend, and status while preserving selector and job-name",
			input: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name": "job-manual-dirty",
					"annotations": map[string]any{
						"batch.kubernetes.io/job-tracking": "",
						"example.com/keep":                 "yes",
					},
					"labels": map[string]any{
						"controller-uid":                     "wds-uid-123",
						"batch.kubernetes.io/controller-uid": "wds-uid-123",
						"job-name":                           "job-manual-dirty",
						"batch.kubernetes.io/job-name":       "job-manual-dirty",
						"job":                                "job-manual-dirty",
					},
				},
				"spec": map[string]any{
					"manualSelector": true,
					"suspend":        true,
					"selector": map[string]any{
						"matchLabels": map[string]any{
							"job": "job-manual-dirty",
						},
					},
					"template": map[string]any{
						"metadata": map[string]any{
							"labels": map[string]any{
								"controller-uid":                     "wds-uid-123",
								"batch.kubernetes.io/controller-uid": "wds-uid-123",
								"job-name":                           "job-manual-dirty",
								"batch.kubernetes.io/job-name":       "job-manual-dirty",
								"job":                                "job-manual-dirty",
							},
						},
					},
				},
				"status": map[string]any{
					"succeeded": int64(1),
				},
			},
			want: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name": "job-manual-dirty",
					"annotations": map[string]any{
						"example.com/keep": "yes",
					},
					"labels": map[string]any{
						"job-name":                     "job-manual-dirty",
						"batch.kubernetes.io/job-name": "job-manual-dirty",
						"job":                          "job-manual-dirty",
					},
				},
				"spec": map[string]any{
					"manualSelector": true,
					"selector": map[string]any{
						"matchLabels": map[string]any{
							"job": "job-manual-dirty",
						},
					},
					"template": map[string]any{
						"metadata": map[string]any{
							"labels": map[string]any{
								"job-name":                     "job-manual-dirty",
								"batch.kubernetes.io/job-name": "job-manual-dirty",
								"job":                          "job-manual-dirty",
							},
						},
					},
				},
			},
		},
		{
			name: "manualSelector false still strips spec.selector and generated UID labels",
			input: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name": "job-default-false",
					"labels": map[string]any{
						"batch.kubernetes.io/controller-uid": "wds-uid-456",
						"batch.kubernetes.io/job-name":       "job-default-false",
					},
				},
				"spec": map[string]any{
					"manualSelector": false,
					"selector": map[string]any{
						"matchLabels": map[string]any{
							"batch.kubernetes.io/controller-uid": "wds-uid-456",
						},
					},
					"template": map[string]any{
						"metadata": map[string]any{
							"labels": map[string]any{
								"controller-uid":                     "wds-uid-456",
								"batch.kubernetes.io/controller-uid": "wds-uid-456",
								"batch.kubernetes.io/job-name":       "job-default-false",
							},
						},
					},
				},
			},
			want: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name": "job-default-false",
					"labels": map[string]any{
						"batch.kubernetes.io/job-name": "job-default-false",
					},
				},
				"spec": map[string]any{
					"manualSelector": false,
					"template": map[string]any{
						"metadata": map[string]any{
							"labels": map[string]any{
								"batch.kubernetes.io/job-name": "job-default-false",
							},
						},
					},
				},
			},
		},
		{
			name: "manualSelector omitted still strips spec.selector, suspend, status, and generated UID labels",
			input: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name": "job-default-omitted",
					"labels": map[string]any{
						"controller-uid":                     "wds-uid-789",
						"batch.kubernetes.io/controller-uid": "wds-uid-789",
						"app":                                "pi",
					},
				},
				"spec": map[string]any{
					"suspend": true,
					"selector": map[string]any{
						"matchLabels": map[string]any{
							"batch.kubernetes.io/controller-uid": "wds-uid-789",
						},
					},
					"template": map[string]any{
						"metadata": map[string]any{
							"labels": map[string]any{
								"controller-uid":                     "wds-uid-789",
								"batch.kubernetes.io/controller-uid": "wds-uid-789",
								"app":                                "pi",
							},
						},
					},
				},
				"status": map[string]any{
					"active": int64(1),
				},
			},
			want: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name": "job-default-omitted",
					"labels": map[string]any{
						"app": "pi",
					},
				},
				"spec": map[string]any{
					"template": map[string]any{
						"metadata": map[string]any{
							"labels": map[string]any{
								"app": "pi",
							},
						},
					},
				},
			},
		},
		{
			name: "manualSelector nil still strips spec.selector",
			input: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name": "job-default-nil",
				},
				"spec": map[string]any{
					"manualSelector": nil,
					"selector": map[string]any{
						"matchLabels": map[string]any{
							"batch.kubernetes.io/controller-uid": "wds-uid-nil",
						},
					},
				},
			},
			want: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name": "job-default-nil",
				},
				"spec": map[string]any{
					"manualSelector": nil,
				},
			},
		},
		{
			name: "manualSelector true without selector does not fail",
			input: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name": "job-manual-no-selector",
				},
				"spec": map[string]any{
					"manualSelector": true,
				},
			},
			want: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
				"metadata": map[string]any{
					"name": "job-manual-no-selector",
				},
				"spec": map[string]any{
					"manualSelector": true,
				},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			obj := &unstructured.Unstructured{Object: tc.input}
			cleanJob(obj)
			if !reflect.DeepEqual(obj.Object, tc.want) {
				t.Errorf("cleanJob() result mismatch\ngot:  %#v\nwant: %#v", obj.Object, tc.want)
			}
		})
	}
}

func TestObjectFilteringMapCleanJob(t *testing.T) {
	filteringMap := NewObjectFilteringMap()

	manualJob := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "batch/v1",
			"kind":       "Job",
			"metadata": map[string]any{
				"name": "job-manual-selector",
			},
			"spec": map[string]any{
				"manualSelector": true,
				"selector": map[string]any{
					"matchLabels": map[string]any{
						"job": "job-manual-selector",
					},
				},
				"template": map[string]any{
					"metadata": map[string]any{
						"labels": map[string]any{
							"job": "job-manual-selector",
						},
					},
				},
			},
		},
	}
	filteringMap.CleanObjectSpecifics(manualJob)

	selector, found, err := unstructured.NestedMap(manualJob.Object, "spec", "selector")
	if err != nil {
		t.Fatalf("unexpected error reading spec.selector: %v", err)
	}
	if !found {
		t.Fatalf("expected spec.selector to be preserved for manualSelector=true Job")
	}
	wantSelector := map[string]any{
		"matchLabels": map[string]any{
			"job": "job-manual-selector",
		},
	}
	if !reflect.DeepEqual(selector, wantSelector) {
		t.Errorf("spec.selector mismatch: got %#v, want %#v", selector, wantSelector)
	}

	defaultJob := &unstructured.Unstructured{
		Object: map[string]any{
			"apiVersion": "batch/v1",
			"kind":       "Job",
			"metadata": map[string]any{
				"name": "job-default",
			},
			"spec": map[string]any{
				"selector": map[string]any{
					"matchLabels": map[string]any{
						"batch.kubernetes.io/controller-uid": "wds-uid",
					},
				},
			},
		},
	}
	filteringMap.CleanObjectSpecifics(defaultJob)

	if _, found, err := unstructured.NestedFieldNoCopy(defaultJob.Object, "spec", "selector"); err != nil {
		t.Fatalf("unexpected error reading spec.selector: %v", err)
	} else if found {
		t.Errorf("expected spec.selector to be stripped for default Job")
	}
}

func TestCleanJobLabelsAndAnnotationsChanged(t *testing.T) {
	t.Run("cleanJobLabels returns false when no bad keys exist", func(t *testing.T) {
		labels := map[string]any{
			"job":                          "job-manual-selector",
			"job-name":                     "job-manual-selector",
			"batch.kubernetes.io/job-name": "job-manual-selector",
		}
		if changed := cleanJobLabels(labels); changed {
			t.Errorf("cleanJobLabels() = true, want false")
		}
		if len(labels) != 3 {
			t.Errorf("expected all 3 labels to remain, got %#v", labels)
		}
	})

	t.Run("cleanJobLabels returns true and removes only controller-uid keys", func(t *testing.T) {
		labels := map[string]any{
			"controller-uid":                     "uid-1",
			"batch.kubernetes.io/controller-uid": "uid-1",
			"job-name":                           "my-job",
			"job":                                "my-job",
		}
		if changed := cleanJobLabels(labels); !changed {
			t.Errorf("cleanJobLabels() = false, want true")
		}
		want := map[string]any{
			"job-name": "my-job",
			"job":      "my-job",
		}
		if !reflect.DeepEqual(labels, want) {
			t.Errorf("labels mismatch: got %#v, want %#v", labels, want)
		}
	})

	t.Run("cleanJobAnnotations returns false when job-tracking is absent", func(t *testing.T) {
		annotations := map[string]any{"example.com/key": "val"}
		if changed := cleanJobAnnotations(annotations); changed {
			t.Errorf("cleanJobAnnotations() = true, want false")
		}
	})

	t.Run("cleanJobAnnotations returns true and removes job-tracking", func(t *testing.T) {
		annotations := map[string]any{
			"batch.kubernetes.io/job-tracking": "",
			"example.com/key":                  "val",
		}
		if changed := cleanJobAnnotations(annotations); !changed {
			t.Errorf("cleanJobAnnotations() = false, want true")
		}
		want := map[string]any{"example.com/key": "val"}
		if !reflect.DeepEqual(annotations, want) {
			t.Errorf("annotations mismatch: got %#v, want %#v", annotations, want)
		}
	})
}
