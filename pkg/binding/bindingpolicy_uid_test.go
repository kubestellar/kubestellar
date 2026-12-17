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

package binding

import (
	"testing"

	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/tools/cache"

	"github.com/kubestellar/kubestellar/pkg/util"
)

func uidTestResolution() *bindingPolicyResolution {
	return &bindingPolicyResolution{
		objectIdentifierToData: map[util.ObjectIdentifier]*ObjectData{
			{
				GVK:        schema.GroupVersionKind{Group: "", Version: "v1", Kind: "ConfigMap"},
				Resource:   "configmaps",
				ObjectName: cache.ObjectName{Namespace: "ns1", Name: "cm1"},
			}: {UID: "uid-ns", ResourceVersion: "11", Modulation: ZeroDownsyncModulation()},
			{
				GVK:        schema.GroupVersionKind{Group: "rbac.authorization.k8s.io", Version: "v1", Kind: "ClusterRole"},
				Resource:   "clusterroles",
				ObjectName: cache.ObjectName{Name: "cr1"},
			}: {UID: "uid-cluster", ResourceVersion: "22", Modulation: ZeroDownsyncModulation()},
		},
		destinations: sets.New("wec1"),
	}
}

func TestToBindingSpecEmitsUID(t *testing.T) {
	spec := uidTestResolution().toBindingSpec()

	if len(spec.Workload.NamespaceScope) != 1 {
		t.Fatalf("NamespaceScope len=%d, want 1: %+v", len(spec.Workload.NamespaceScope), spec.Workload)
	}
	if got := spec.Workload.NamespaceScope[0].UID; got != "uid-ns" {
		t.Errorf("namespace-scope UID=%q, want %q", got, "uid-ns")
	}
	if len(spec.Workload.ClusterScope) != 1 {
		t.Fatalf("ClusterScope len=%d, want 1: %+v", len(spec.Workload.ClusterScope), spec.Workload)
	}
	if got := spec.Workload.ClusterScope[0].UID; got != "uid-cluster" {
		t.Errorf("cluster-scope UID=%q, want %q", got, "uid-cluster")
	}
}

func TestMatchesBindingSpecUID(t *testing.T) {
	resolution := uidTestResolution()
	spec := resolution.toBindingSpec()

	if !resolution.matchesBindingSpec(spec) {
		t.Errorf("matchesBindingSpec=false for spec produced by toBindingSpec, want true")
	}

	mismatchNS := spec.DeepCopy()
	mismatchNS.Workload.NamespaceScope[0].UID = "uid-other"
	if resolution.matchesBindingSpec(mismatchNS) {
		t.Errorf("matchesBindingSpec=true on namespace-scope UID mismatch, want false")
	}

	mismatchCluster := spec.DeepCopy()
	mismatchCluster.Workload.ClusterScope[0].UID = "uid-other"
	if resolution.matchesBindingSpec(mismatchCluster) {
		t.Errorf("matchesBindingSpec=true on cluster-scope UID mismatch, want false")
	}

	// Old Bindings have empty UID; they must not match a resolution with a UID,
	// so that GenerateBinding rewrites them.
	emptyUID := spec.DeepCopy()
	emptyUID.Workload.NamespaceScope[0].UID = ""
	emptyUID.Workload.ClusterScope[0].UID = ""
	if resolution.matchesBindingSpec(emptyUID) {
		t.Errorf("matchesBindingSpec=true when Binding UID is empty but resolution UID is set, want false")
	}
}
