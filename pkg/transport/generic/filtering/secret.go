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
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const (
	serviceAccountTokenSecretType = "kubernetes.io/service-account-token"
	serviceAccountUIDAnnotation   = "kubernetes.io/service-account.uid"
)

// serviceAccountTokenDataKeys are the data keys that the token controller of a cluster
// fills in for a Secret of type kubernetes.io/service-account-token.
var serviceAccountTokenDataKeys = []string{"token", "ca.crt", "namespace"}

// cleanSecret removes from a service-account-token Secret what the token controller of
// the WDS put there: the UID of the WDS's ServiceAccount and the credentials issued for it.
// Those values are meaningless on a WEC, where the ServiceAccount has a different UID, so
// the WEC's token controller would delete the Secret. Without them, the WEC's own token
// controller fills in the Secret for the ServiceAccount of that cluster. This also keeps
// the WDS's token from being copied out of the WDS.
// Secrets of other types are left alone.
func cleanSecret(object *unstructured.Unstructured) {
	if secretType, _, _ := unstructured.NestedString(object.Object, "type"); secretType != serviceAccountTokenSecretType {
		return
	}
	if annotations := object.GetAnnotations(); annotations != nil {
		if _, found := annotations[serviceAccountUIDAnnotation]; found {
			delete(annotations, serviceAccountUIDAnnotation)
			if len(annotations) == 0 {
				annotations = nil
			}
			object.SetAnnotations(annotations)
		}
	}
	for _, key := range serviceAccountTokenDataKeys {
		unstructured.RemoveNestedField(object.Object, "data", key)
	}
	if data, found, _ := unstructured.NestedMap(object.Object, "data"); found && len(data) == 0 {
		unstructured.RemoveNestedField(object.Object, "data")
	}
}
