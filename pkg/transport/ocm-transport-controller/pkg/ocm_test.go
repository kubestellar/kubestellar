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

package ocm

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	workv1 "open-cluster-management.io/api/work/v1"

	transport "github.com/kubestellar/kubestellar/pkg/transport"
)

func mustJSONToUnstructured(t *testing.T, jsonStr string) *unstructured.Unstructured {
	t.Helper()
	obj := &unstructured.Unstructured{}
	if err := obj.UnmarshalJSON([]byte(jsonStr)); err != nil {
		t.Fatalf("unmarshal JSON: %v", err)
	}
	return obj
}

func checkStrategy(t *testing.T, config *workv1.ManifestConfigOption, expected workv1.UpdateStrategyType) {
	t.Helper()
	if config.UpdateStrategy == nil {
		t.Fatalf("UpdateStrategy is nil")
	}
	if config.UpdateStrategy.Type != expected {
		t.Fatalf("expected strategy %v, got %v", expected, config.UpdateStrategy.Type)
	}

	if expected == workv1.UpdateStrategyTypeServerSideApply {
		ssa := config.UpdateStrategy.ServerSideApply
		if ssa == nil {
			t.Fatalf("expected non-nil ServerSideApply strategy")
		}
		if len(ssa.IgnoreFields) != 1 {
			t.Fatalf("expected 1 ignore field entry, got %d", len(ssa.IgnoreFields))
		}
		ig := ssa.IgnoreFields[0]
		if ig.Condition != workv1.IgnoreFieldsConditionOnSpokePresent {
			t.Fatalf("expected ignoreFields condition %v, got %v",
				workv1.IgnoreFieldsConditionOnSpokePresent, ig.Condition)
		}
		wantPaths := map[string]bool{
			".spec.storageClassName":          true,
			".spec.volumeName":                true,
			".spec.volumeAttributesClassName": true,
		}
		if len(ig.JSONPaths) != len(wantPaths) {
			t.Fatalf("expected %d ignore paths, got %d: %v",
				len(wantPaths), len(ig.JSONPaths), ig.JSONPaths)
		}
		for _, p := range ig.JSONPaths {
			if !wantPaths[p] {
				t.Fatalf("unexpected ignore path %q", p)
			}
		}
	} else if config.UpdateStrategy.ServerSideApply != nil {
		t.Fatalf("expected nil ServerSideApply for CreateOnly strategy")
	}
}

func TestWrapObjectsDownsyncStrategy(t *testing.T) {
	ot := NewOCMTransport()

	pvcObj := mustJSONToUnstructured(t, `{"apiVersion":"v1","kind":"PersistentVolumeClaim","metadata":{"name":"mypvc","namespace":"default"},"spec":{"accessModes":["ReadWriteOnce"],"resources":{"requests":{"storage":"1Gi"}}}}`)
	cmObj := mustJSONToUnstructured(t, `{"apiVersion":"v1","kind":"ConfigMap","metadata":{"name":"mycm","namespace":"default"},"data":{"key":"value"}}`)

	kindToResource := map[schema.GroupKind]string{
		schema.GroupKind{Group: "", Kind: "PersistentVolumeClaim"}: "persistentvolumeclaims",
		schema.GroupKind{Group: "", Kind: "ConfigMap"}:             "configmaps",
	}

	testCases := []struct {
		name               string
		wrapees            []transport.Wrapee
		expectedStrategies []workv1.UpdateStrategyType
	}{
		{
			name:               "non-CreateOnly PVC uses ServerSideApply",
			wrapees:            []transport.Wrapee{{Object: pvcObj}},
			expectedStrategies: []workv1.UpdateStrategyType{workv1.UpdateStrategyTypeServerSideApply},
		},
		{
			name:               "CreateOnly PVC uses CreateOnly",
			wrapees:            []transport.Wrapee{{Object: pvcObj, CreateOnly: true}},
			expectedStrategies: []workv1.UpdateStrategyType{workv1.UpdateStrategyTypeCreateOnly},
		},
		{
			name:               "non-CreateOnly ConfigMap uses ServerSideApply",
			wrapees:            []transport.Wrapee{{Object: cmObj}},
			expectedStrategies: []workv1.UpdateStrategyType{workv1.UpdateStrategyTypeServerSideApply},
		},
		{
			name: "mixed CreateOnly and non-CreateOnly",
			wrapees: []transport.Wrapee{
				{Object: pvcObj},
				{Object: cmObj, CreateOnly: true},
			},
			expectedStrategies: []workv1.UpdateStrategyType{
				workv1.UpdateStrategyTypeServerSideApply,
				workv1.UpdateStrategyTypeCreateOnly,
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			wrappedObject := ot.WrapObjects(tc.wrapees, func(gk schema.GroupKind) string {
				return kindToResource[gk]
			})

			mw, ok := wrappedObject.(*workv1.ManifestWork)
			if !ok {
				t.Fatalf("expected ManifestWork, got %T", wrappedObject)
			}
			if len(mw.Spec.ManifestConfigs) != len(tc.expectedStrategies) {
				t.Fatalf("expected %d configs, got %d", len(tc.expectedStrategies), len(mw.Spec.ManifestConfigs))
			}

			for i, mc := range mw.Spec.ManifestConfigs {
				checkStrategy(t, &mc, tc.expectedStrategies[i])
			}
		})
	}
}
