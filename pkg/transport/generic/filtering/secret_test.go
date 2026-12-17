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

func newSecret(secretType string, annotations map[string]any, data map[string]any) *unstructured.Unstructured {
	meta := map[string]any{"name": "s", "namespace": "ns"}
	if annotations != nil {
		meta["annotations"] = annotations
	}
	obj := map[string]any{
		"apiVersion": "v1",
		"kind":       "Secret",
		"metadata":   meta,
		"type":       secretType,
	}
	if data != nil {
		obj["data"] = data
	}
	return &unstructured.Unstructured{Object: obj}
}

func TestCleanSecret(t *testing.T) {
	tests := []struct {
		name string
		in   *unstructured.Unstructured
		want *unstructured.Unstructured
	}{
		{
			name: "token secret filled in by the WDS",
			in: newSecret(serviceAccountTokenSecretType,
				map[string]any{
					"kubernetes.io/service-account.name": "sa",
					"kubernetes.io/service-account.uid":  "1234",
					"example.com/keep":                   "me",
				},
				map[string]any{"token": "dA==", "ca.crt": "Y2E=", "namespace": "bnM=", "extra": "ZXh0cmE="}),
			want: newSecret(serviceAccountTokenSecretType,
				map[string]any{
					"kubernetes.io/service-account.name": "sa",
					"example.com/keep":                   "me",
				},
				map[string]any{"extra": "ZXh0cmE="}),
		},
		{
			name: "token secret with only the name annotation",
			in: newSecret(serviceAccountTokenSecretType,
				map[string]any{"kubernetes.io/service-account.name": "sa"}, nil),
			want: newSecret(serviceAccountTokenSecretType,
				map[string]any{"kubernetes.io/service-account.name": "sa"}, nil),
		},
		{
			name: "all data and annotations removed",
			in: newSecret(serviceAccountTokenSecretType,
				map[string]any{"kubernetes.io/service-account.uid": "1234"},
				map[string]any{"token": "dA=="}),
			want: newSecret(serviceAccountTokenSecretType, nil, nil),
		},
		{
			name: "opaque secret is untouched",
			in: newSecret("Opaque",
				map[string]any{"kubernetes.io/service-account.uid": "1234"},
				map[string]any{"token": "dA==", "namespace": "bnM="}),
			want: newSecret("Opaque",
				map[string]any{"kubernetes.io/service-account.uid": "1234"},
				map[string]any{"token": "dA==", "namespace": "bnM="}),
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			NewObjectFilteringMap().CleanObjectSpecifics(tc.in)
			if !reflect.DeepEqual(tc.in.Object, tc.want.Object) {
				t.Errorf("got %v, want %v", tc.in.Object, tc.want.Object)
			}
		})
	}
}
