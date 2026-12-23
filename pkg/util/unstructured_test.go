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

package util

import "testing"

func TestKeyFromSourceRefAndWecName(t *testing.T) {
	namespacedA := &SourceRef{
		Group:     "apps",
		Version:   "v1",
		Resource:  "deployments",
		Kind:      "Deployment",
		Namespace: "ns-a",
		Name:      "app",
	}
	namespacedB := *namespacedA
	namespacedB.Namespace = "ns-b"
	clusterScoped := *namespacedA
	clusterScoped.Namespace = ""

	const wecName = "wec1"

	t.Run("identical inputs produce identical keys", func(t *testing.T) {
		first := KeyFromSourceRefAndWecName(namespacedA, wecName)
		second := KeyFromSourceRefAndWecName(namespacedA, wecName)
		if first != second {
			t.Fatalf("expected identical keys, got %q and %q", first, second)
		}
		const expected = "apps/v1/deployments/Deployment/ns-a/app/wec1"
		if first != expected {
			t.Errorf("expected %q, got %q", expected, first)
		}
	})

	t.Run("different source namespaces produce different keys", func(t *testing.T) {
		keyA := KeyFromSourceRefAndWecName(namespacedA, wecName)
		keyB := KeyFromSourceRefAndWecName(&namespacedB, wecName)
		if keyA == keyB {
			t.Fatalf("expected different keys for different source namespaces, both were %q", keyA)
		}
		const expectedA = "apps/v1/deployments/Deployment/ns-a/app/wec1"
		const expectedB = "apps/v1/deployments/Deployment/ns-b/app/wec1"
		if keyA != expectedA {
			t.Errorf("expected %q, got %q", expectedA, keyA)
		}
		if keyB != expectedB {
			t.Errorf("expected %q, got %q", expectedB, keyB)
		}
	})

	t.Run("empty namespace for cluster-scoped object is stable and distinct", func(t *testing.T) {
		first := KeyFromSourceRefAndWecName(&clusterScoped, wecName)
		second := KeyFromSourceRefAndWecName(&clusterScoped, wecName)
		if first != second {
			t.Fatalf("expected identical keys, got %q and %q", first, second)
		}
		const expected = "apps/v1/deployments/Deployment//app/wec1"
		if first != expected {
			t.Errorf("expected %q, got %q", expected, first)
		}
		if namespacedKey := KeyFromSourceRefAndWecName(namespacedA, wecName); first == namespacedKey {
			t.Fatalf("expected cluster-scoped key to differ from namespaced key, both were %q", first)
		}
	})
}
