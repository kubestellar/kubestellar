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

package status

import (
	"strings"
	"testing"

	"github.com/google/cel-go/common/types"
	"github.com/google/cel-go/common/types/ref"

	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/tools/cache"

	v1alpha1 "github.com/kubestellar/kubestellar/api/control/v1alpha1"
	"github.com/kubestellar/kubestellar/pkg/util"
)

func TestGetCombinedContentMapPropagatesListerError(t *testing.T) {
	resolution := &combinedStatusResolution{
		StatusCollectorNameToData: map[string]*statusCollectorData{
			"sc": {
				collectorSpec: &v1alpha1.StatusCollectorSpec{
					Select: []v1alpha1.NamedExpression{
						{Name: "x", Def: "obj.metadata.name"},
					},
				},
				WECToData: map[string]*workStatusData{},
			},
		},
	}
	ws := &workStatus{
		workStatusRef: workStatusRef{
			SourceObjectIdentifier: util.ObjectIdentifier{
				GVK:        schema.GroupVersionKind{Group: "apps", Version: "v1", Kind: "Deployment"},
				Resource:   "deployments",
				ObjectName: cache.ObjectName{Namespace: "ns", Name: "d"},
			},
		},
	}
	listers := util.NewConcurrentMap[schema.GroupVersionResource, cache.GenericLister]()
	content, err := getCombinedContentMap(listers, ws, resolution)
	if err == nil {
		t.Fatalf("expected error for missing lister, got content %v", content)
	}
	if !strings.Contains(err.Error(), "lister not found") {
		t.Fatalf("unexpected error: %v", err)
	}
	if content != nil {
		t.Fatalf("expected nil content on error, got %v", content)
	}
}

func TestGetCombinedFieldSubjectBadString(t *testing.T) {
	row := map[string]ref.Val{"n": types.String("not-a-float")}
	subj, errStr := getCombinedFieldSubject(v1alpha1.NamedAggregator{Name: "n"}, row)
	if subj != nil {
		t.Fatalf("expected nil subject, got %v", *subj)
	}
	if errStr == "" {
		t.Fatal("expected non-empty error string")
	}
}

func TestGetCombinedFieldSubjectUnexpectedType(t *testing.T) {
	row := map[string]ref.Val{"n": types.Bool(true)}
	subj, errStr := getCombinedFieldSubject(v1alpha1.NamedAggregator{Name: "n"}, row)
	if subj != nil {
		t.Fatalf("expected nil subject, got %v", *subj)
	}
	if !strings.Contains(errStr, "unexpected type") {
		t.Fatalf("unexpected error string: %q", errStr)
	}
}
