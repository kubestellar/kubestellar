/*
Copyright 2023 The KubeStellar Authors.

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

package status

import (
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/tools/cache"
)

func TestWorkStatusTombstones(t *testing.T) {
	obj := &unstructured.Unstructured{}
	obj.SetLabels(map[string]string{originWdsLabelKey: "local"})
	tombstone := cache.DeletedFinalStateUnknown{Obj: obj}
	for _, input := range []any{obj, tombstone, &tombstone} {
		if unwrapWorkStatus(input) != obj || objNotInThisWDS(input, "local") || !objNotInThisWDS(input, "remote") {
			t.Errorf("incorrect WorkStatus handling for %T", input)
		}
	}
	var missing *cache.DeletedFinalStateUnknown
	if unwrapWorkStatus(missing) != nil {
		t.Fatal("expected a nil object for a nil tombstone")
	}
}
