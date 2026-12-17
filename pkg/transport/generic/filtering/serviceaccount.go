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
	"k8s.io/apimachinery/pkg/util/sets"
)

// cleanServiceAccount removes .secrets[] entries that name a Secret the API
// server generated for this ServiceAccount (the generated
// service-account-token Secret). Such entries are destination-specific: the
// Secret itself is not propagated, and the entry would be invalid on the WEC.
// The caller determines generatedTokenSecretNames authoritatively; entries
// whose names are not in the set -- including user-added Secrets and entries
// that could not be verified -- are kept. .imagePullSecrets is never touched.
func cleanServiceAccount(object *unstructured.Unstructured, generatedTokenSecretNames sets.Set[string]) {
	if len(generatedTokenSecretNames) == 0 {
		return
	}
	secrets, found, err := unstructured.NestedSlice(object.Object, "secrets")
	if err != nil || !found {
		return
	}
	kept := make([]interface{}, 0, len(secrets))
	changed := false
	for _, entry := range secrets {
		if ref, ok := entry.(map[string]interface{}); ok {
			if name, ok := ref["name"].(string); ok && generatedTokenSecretNames.Has(name) {
				changed = true
				continue
			}
		}
		kept = append(kept, entry)
	}
	if !changed {
		return
	}
	if len(kept) == 0 {
		unstructured.RemoveNestedField(object.Object, "secrets")
		return
	}
	_ = unstructured.SetNestedSlice(object.Object, kept, "secrets")
}
