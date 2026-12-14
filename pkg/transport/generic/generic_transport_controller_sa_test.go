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
	"context"
	"errors"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	ksapi "github.com/kubestellar/kubestellar/api/control/v1alpha1"
)

func saBinding() *ksapi.Binding {
	return &ksapi.Binding{
		ObjectMeta: metav1.ObjectMeta{Name: "b1"},
		Spec: ksapi.BindingSpec{
			Workload: ksapi.DownsyncObjectClauses{
				NamespaceScope: []ksapi.NamespaceScopeDownsyncClause{
					{NamespaceScopeDownsyncObject: ksapi.NamespaceScopeDownsyncObject{
						GroupVersionResource: metav1.GroupVersionResource{Group: "", Version: "v1", Resource: "serviceaccounts"},
						Namespace:            "ns1",
						Name:                 "prod",
					}},
				},
			},
		},
	}
}

func emptyCTC() customTransformCollection {
	return newCustomTransformCollection(nil,
		func(string, string) ([]any, error) { return nil, nil },
		func(any) {})
}

func saTestController(objs ...runtime.Object) *genericTransportController {
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	return &genericTransportController{
		wdsDynamicClient:          dynamicfake.NewSimpleDynamicClient(scheme, objs...),
		customTransformCollection: emptyCTC(),
	}
}

func TestGetWrapeesFromWDSStripsGeneratedTokenSecret(t *testing.T) {
	sa := &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{Name: "prod", Namespace: "ns1", UID: types.UID("uid-prod")},
		Secrets: []corev1.ObjectReference{
			{Name: "prod-token"},     // generated for prod: stripped
			{Name: "user-secret"},    // Opaque: kept
			{Name: "other-token"},    // token secret for another SA: kept
			{Name: "missing-secret"}, // NotFound in WDS: kept
		},
		ImagePullSecrets: []corev1.LocalObjectReference{{Name: "prod-token"}}, // never touched
	}
	generated := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "prod-token", Namespace: "ns1", Annotations: map[string]string{
			"kubernetes.io/service-account.name": "prod",
			"kubernetes.io/service-account.uid":  "uid-prod",
		}},
		Type: corev1.SecretTypeServiceAccountToken,
	}
	user := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "user-secret", Namespace: "ns1"},
		Type:       corev1.SecretTypeOpaque,
	}
	other := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "other-token", Namespace: "ns1", Annotations: map[string]string{
			"kubernetes.io/service-account.name": "other-sa",
		}},
		Type: corev1.SecretTypeServiceAccountToken,
	}
	ctlr := saTestController(sa, generated, user, other)

	wrapees, _, _, err := ctlr.getWrapeesFromWDS(context.Background(), saBinding())
	if err != nil {
		t.Fatalf("getWrapeesFromWDS: %v", err)
	}
	if len(wrapees) != 1 {
		t.Fatalf("expected 1 wrapee, got %d", len(wrapees))
	}
	obj := wrapees[0].Wrapee.Object
	secrets, found, err := unstructured.NestedSlice(obj.Object, "secrets")
	if err != nil || !found {
		t.Fatalf("secrets missing after clean: found=%v err=%v obj=%v", found, err, obj.Object)
	}
	var names []string
	for _, entry := range secrets {
		if ref, ok := entry.(map[string]interface{}); ok {
			if n, ok := ref["name"].(string); ok {
				names = append(names, n)
			}
		}
	}
	want := []string{"user-secret", "other-token", "missing-secret"}
	if len(names) != len(want) {
		t.Fatalf("secrets names = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("secrets names = %v, want %v", names, want)
		}
	}
	pull, found, err := unstructured.NestedSlice(obj.Object, "imagePullSecrets")
	if err != nil || !found || len(pull) != 1 {
		t.Errorf("imagePullSecrets must be untouched, got %v found=%v err=%v", pull, found, err)
	}
}

func TestGetWrapeesFromWDSFailsOnSecretLookupError(t *testing.T) {
	sa := &corev1.ServiceAccount{
		ObjectMeta: metav1.ObjectMeta{Name: "prod", Namespace: "ns1", UID: types.UID("uid-prod")},
		Secrets:    []corev1.ObjectReference{{Name: "prod-token"}},
	}
	scheme := runtime.NewScheme()
	_ = corev1.AddToScheme(scheme)
	fake := dynamicfake.NewSimpleDynamicClient(scheme, sa)
	fake.PrependReactor("get", "secrets", func(k8stesting.Action) (bool, runtime.Object, error) {
		return true, nil, errors.New("boom")
	})
	ctlr := &genericTransportController{wdsDynamicClient: fake, customTransformCollection: emptyCTC()}

	_, _, _, err := ctlr.getWrapeesFromWDS(context.Background(), saBinding())
	if err == nil {
		t.Fatal("expected error from failing Secret lookup, got nil")
	}
}
