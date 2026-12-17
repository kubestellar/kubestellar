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
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/sets"
)

func secretRef(name string) map[string]interface{} {
	return map[string]interface{}{"name": name}
}

func TestCleanServiceAccountSecrets(t *testing.T) {
	tests := []struct {
		name          string
		generated     sets.Set[string]
		secrets       []interface{}
		imagePull     []interface{}
		wantSecrets   []interface{}
		wantFieldGone bool
	}{
		{
			name:        "generated dropped, user kept",
			generated:   sets.New("prod-token"),
			secrets:     []interface{}{secretRef("prod-token"), secretRef("user-secret")},
			wantSecrets: []interface{}{secretRef("user-secret")},
		},
		{
			name:        "user entries kept with empty set",
			generated:   sets.New[string](),
			secrets:     []interface{}{secretRef("user-secret")},
			wantSecrets: []interface{}{secretRef("user-secret")},
		},
		{
			name:        "nil set keeps everything",
			generated:   nil,
			secrets:     []interface{}{secretRef("prod-token")},
			wantSecrets: []interface{}{secretRef("prod-token")},
		},
		{
			name:      "imagePullSecrets untouched even when name in set",
			generated: sets.New("prod-token"),
			secrets:   []interface{}{secretRef("prod-token")},
			imagePull: []interface{}{secretRef("prod-token"), secretRef("pull-secret")},

			wantFieldGone: true,
		},
		{
			name:        "lookalike name not in set kept",
			generated:   sets.New("prod-token"),
			secrets:     []interface{}{secretRef("prod-token-token-abc12")},
			wantSecrets: []interface{}{secretRef("prod-token-token-abc12")},
		},
		{
			name:          "all generated removes secrets field",
			generated:     sets.New("prod-token", "other-generated"),
			secrets:       []interface{}{secretRef("prod-token"), secretRef("other-generated")},
			wantFieldGone: true,
		},
		{
			name:        "entry for other SA not in this SA set kept",
			generated:   sets.New("prod-token"),
			secrets:     []interface{}{secretRef("other-sa-token-xyz99")},
			wantSecrets: []interface{}{secretRef("other-sa-token-xyz99")},
		},
		{
			name:        "no secrets field is a no-op",
			generated:   sets.New("prod-token"),
			wantSecrets: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			obj := &unstructured.Unstructured{Object: map[string]interface{}{
				"apiVersion": "v1",
				"kind":       "ServiceAccount",
				"metadata": map[string]interface{}{
					"name":      "prod",
					"namespace": "ns1",
				},
			}}
			if tt.secrets != nil {
				if err := unstructured.SetNestedSlice(obj.Object, tt.secrets, "secrets"); err != nil {
					t.Fatalf("set secrets: %v", err)
				}
			}
			if tt.imagePull != nil {
				if err := unstructured.SetNestedSlice(obj.Object, tt.imagePull, "imagePullSecrets"); err != nil {
					t.Fatalf("set imagePullSecrets: %v", err)
				}
			}

			NewObjectFilteringMap().CleanObjectSpecifics(obj, tt.generated)

			got, found, err := unstructured.NestedSlice(obj.Object, "secrets")
			if err != nil {
				t.Fatalf("get secrets: %v", err)
			}
			if tt.wantFieldGone {
				if found {
					t.Errorf("expected secrets field removed, still present: %v", got)
				}
			} else if tt.wantSecrets == nil {
				if found {
					t.Errorf("expected no secrets field, got %v", got)
				}
			} else if !found {
				t.Errorf("expected secrets %v, field missing", tt.wantSecrets)
			} else if len(got) != len(tt.wantSecrets) {
				t.Errorf("secrets = %v, want %v", got, tt.wantSecrets)
			} else {
				for i := range got {
					gotMap, _ := got[i].(map[string]interface{})
					wantMap := tt.wantSecrets[i].(map[string]interface{})
					if gotMap["name"] != wantMap["name"] {
						t.Errorf("secrets[%d].name = %v, want %v (all: %v)", i, gotMap["name"], wantMap["name"], got)
					}
				}
			}

			if tt.imagePull != nil {
				gotPull, foundPull, err := unstructured.NestedSlice(obj.Object, "imagePullSecrets")
				if err != nil || !foundPull {
					t.Fatalf("imagePullSecrets missing after clean: found=%v err=%v", foundPull, err)
				}
				if len(gotPull) != len(tt.imagePull) {
					t.Errorf("imagePullSecrets = %v, want %v (must be untouched)", gotPull, tt.imagePull)
				}
			}
		})
	}
}
