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

package transport

import (
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/klog/v2/ktesting"

	ksapi "github.com/kubestellar/kubestellar/api/control/v1alpha1"
	ksclientfake "github.com/kubestellar/kubestellar/pkg/generated/clientset/versioned/fake"
)

func TestParseRemovesRejectsIdentityFields(t *testing.T) {
	cases := []struct {
		query   string
		wantErr bool
	}{
		{query: `$`, wantErr: true},
		{query: `$.apiVersion`, wantErr: true},
		{query: `$.kind`, wantErr: true},
		{query: `$.metadata`, wantErr: true},
		{query: `$.metadata.name`, wantErr: true},
		{query: `$["metadata"]["name"]`, wantErr: true},
		{query: `$.metadata.namespace`, wantErr: true},
		{query: `$.metadata.labels`, wantErr: false},
		{query: `$.metadata.annotations["foo"]`, wantErr: false},
		{query: `$.metadata.name.extra`, wantErr: false},
		{query: `$.spec.suspend`, wantErr: false},
		{query: `$.spec`, wantErr: false},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			_, ctx := ktesting.NewTestContext(t)
			ct := &ksapi.CustomTransform{
				ObjectMeta: metav1.ObjectMeta{Name: "test-ct", Generation: 1},
				Spec: ksapi.CustomTransformSpec{
					APIGroup: "apps",
					Resource: "deployments",
					Remove:   []string{tc.query},
				},
			}
			client := ksclientfake.NewSimpleClientset(ct).ControlV1alpha1().CustomTransforms()
			ctc := newCustomTransformCollection(client, nil, func(any) {}).(*customTransformCollectionImpl)

			removes := ctc.parseRemovesAndUpdateStatus(ctx, ct, nil)

			got, err := client.Get(ctx, ct.Name, metav1.GetOptions{})
			if err != nil {
				t.Fatalf("failed to read back CustomTransform: %v", err)
			}
			if tc.wantErr {
				if len(removes) != 0 {
					t.Errorf("expected query to be dropped, got removes %v", removes)
				}
				if len(got.Status.Errors) != 1 || !strings.Contains(got.Status.Errors[0], "spec.remove[0]") {
					t.Errorf("expected one status error about spec.remove[0], got %q", got.Status.Errors)
				}
			} else {
				if len(removes) != 1 {
					t.Errorf("expected query to be kept, got removes %v", removes)
				}
				if len(got.Status.Errors) != 0 {
					t.Errorf("expected no status errors, got %q", got.Status.Errors)
				}
			}
		})
	}
}
