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
	"testing"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/klog/v2"
)

// Tests for the Wrapee helpers (#3950). GetID/GetObject dereference the
// wrapped object unguarded, so the nil-object case is deliberately not
// pinned here.

func testDeployment() *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetAPIVersion("apps/v1")
	obj.SetKind("Deployment")
	obj.SetNamespace("ns1")
	obj.SetName("web")
	return obj
}

func TestNewWrapeeRoundTrip(t *testing.T) {
	obj := testDeployment()
	wr := NewWrapee(obj, true)
	if wr.GetObject() != obj {
		t.Fatal("GetObject did not return the wrapped object")
	}
	if !wr.CreateOnly {
		t.Fatal("NewWrapee lost the createOnly bit")
	}
	if got := NewWrapee(obj, false); got.CreateOnly {
		t.Fatal("NewWrapee(createOnly=false) reported true")
	}
}

func TestGetID(t *testing.T) {
	obj := testDeployment()
	got := NewWrapee(obj, false).GetID()
	wantGK := schema.GroupKind{Group: "apps", Kind: "Deployment"}
	if got.GK != wantGK {
		t.Fatalf("GetID().GK = %v, want %v", got.GK, wantGK)
	}
	if wantOR := klog.KObj(obj); got.OR != wantOR {
		t.Fatalf("GetID().OR = %v, want %v", got.OR, wantOR)
	}
}
