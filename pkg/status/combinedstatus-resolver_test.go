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
	"context"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/apimachinery/pkg/util/wait"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/tools/cache"
	"k8s.io/client-go/util/workqueue"

	"github.com/kubestellar/kubestellar/api/control/v1alpha1"
	"github.com/kubestellar/kubestellar/pkg/abstract"
	"github.com/kubestellar/kubestellar/pkg/binding"
	"github.com/kubestellar/kubestellar/pkg/util"
)

const (
	testWECName             = "wec1"
	testStatusCollectorName = "test-status-collector"
	testBindingName         = "test-binding"
	testWorkloadGroup       = "apps"
	testWorkloadVersion     = "v1"
	testWorkloadResource    = "deployments"
	testWorkloadKind        = "Deployment"
	testWorkloadName        = "app"
	testBindingPolicyUID    = "policy-uid"
)

type testBindingResolution struct {
	workloads    map[util.ObjectIdentifier]binding.ObjectData
	destinations sets.Set[string]
	policyUID    string
}

var _ binding.Resolution = &testBindingResolution{}

func (r *testBindingResolution) GetPolicyUID() string {
	return r.policyUID
}

func (r *testBindingResolution) GetDestinations() sets.Set[string] {
	return r.destinations
}

func (r *testBindingResolution) GetWorkload() abstract.Map[util.ObjectIdentifier, binding.ObjectData] {
	return abstract.AsPrimitiveMap(r.workloads)
}

func newTestDeploymentIdentifier(namespace, name string) util.ObjectIdentifier {
	return util.ObjectIdentifier{
		GVK: schema.GroupVersionKind{
			Group:   testWorkloadGroup,
			Version: testWorkloadVersion,
			Kind:    testWorkloadKind,
		},
		Resource:   testWorkloadResource,
		ObjectName: cache.NewObjectName(namespace, name),
	}
}

func newTestWorkStatus(wecName, name, sourceNamespace, statusValue string) *unstructured.Unstructured {
	return &unstructured.Unstructured{Object: map[string]interface{}{
		"apiVersion": util.WorkStatusGroup + "/" + util.WorkStatusVersion,
		"kind":       "WorkStatus",
		"metadata": map[string]interface{}{
			"namespace": wecName,
			"name":      name,
		},
		"spec": map[string]interface{}{
			"sourceRef": map[string]interface{}{
				"group":     testWorkloadGroup,
				"version":   testWorkloadVersion,
				"resource":  testWorkloadResource,
				"kind":      testWorkloadKind,
				"namespace": sourceNamespace,
				"name":      testWorkloadName,
			},
		},
		"status": map[string]interface{}{
			"value": statusValue,
		},
	}}
}

func newTestStatusCollector(name string) *v1alpha1.StatusCollector {
	return &v1alpha1.StatusCollector{
		TypeMeta: metav1.TypeMeta{
			APIVersion: v1alpha1.GroupVersion.String(),
			Kind:       "StatusCollector",
		},
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: v1alpha1.StatusCollectorSpec{
			Select: []v1alpha1.NamedExpression{
				{Name: "wec", Def: v1alpha1.Expression("inventory.name")},
				{Name: "value", Def: v1alpha1.Expression("returned.status.value")},
			},
			Limit: 20,
		},
	}
}

func newTestWorkStatusIndexer(t *testing.T, objects ...*unstructured.Unstructured) cache.Indexer {
	t.Helper()

	ctx, cancel := context.WithCancel(context.Background())

	workStatusGVR := schema.GroupVersionResource{
		Group:    util.WorkStatusGroup,
		Version:  util.WorkStatusVersion,
		Resource: util.WorkStatusResource,
	}
	workStatusGVK := workStatusGVR.GroupVersion().WithKind("WorkStatus")

	scheme := runtime.NewScheme()
	scheme.AddKnownTypeWithName(workStatusGVK, &unstructured.Unstructured{})
	scheme.AddKnownTypeWithName(workStatusGVK.GroupVersion().WithKind("WorkStatusList"), &unstructured.UnstructuredList{})

	runtimeObjects := make([]runtime.Object, 0, len(objects))
	for _, obj := range objects {
		runtimeObjects = append(runtimeObjects, obj)
	}
	dynClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(scheme,
		map[schema.GroupVersionResource]string{workStatusGVR: "WorkStatusList"},
		runtimeObjects...)

	workQueue := workqueue.NewTypedRateLimitingQueueWithConfig(
		workqueue.DefaultTypedControllerRateLimiter[any](),
		workqueue.TypedRateLimitingQueueConfig[any]{Name: "test-workstatus-informer"})

	controller := &Controller{itsDynClient: dynClient, workqueue: workQueue}
	done := make(chan struct{})
	t.Cleanup(func() {
		cancel()
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		select {
		case <-done:
		case <-timer.C:
			t.Error("timed out waiting for WorkStatus informer to exit")
		}
		workQueue.ShutDown()
	})
	go func() {
		defer close(done)
		controller.runWorkStatusInformer(ctx)
	}()

	// Wait for the informer to perform its initial list. Observing the list
	// action through the fake client's locked action log synchronizes this test
	// with the assignments to workStatusInformer and workStatusIndexer.
	if err := wait.PollUntilContextTimeout(ctx, 10*time.Millisecond, 5*time.Second, true,
		func(context.Context) (bool, error) {
			for _, action := range dynClient.Actions() {
				if action.GetVerb() == "list" {
					return true, nil
				}
			}
			return false, nil
		}); err != nil {
		t.Fatalf("WorkStatus informer did not list objects: %v", err)
	}

	indexer := controller.workStatusIndexer
	if indexer == nil {
		t.Fatal("WorkStatus informer did not set its indexer")
	}
	if err := wait.PollUntilContextTimeout(ctx, 10*time.Millisecond, 5*time.Second, true,
		func(context.Context) (bool, error) {
			return len(indexer.List()) == len(objects), nil
		}); err != nil {
		t.Fatalf("WorkStatus indexer did not sync %d objects: %v", len(objects), err)
	}

	return indexer
}

func newTestCombinedStatusResolver(t *testing.T) CombinedStatusResolver {
	t.Helper()

	evaluator, err := newCELEvaluator()
	if err != nil {
		t.Fatalf("failed to create CEL evaluator: %v", err)
	}
	return NewCombinedStatusResolver(evaluator,
		util.NewConcurrentMap[schema.GroupVersionResource, cache.GenericLister]())
}

func assertWorkStatusIndexed(t *testing.T, indexer cache.Indexer, workloadID util.ObjectIdentifier,
	wecName, wantWorkStatusName, wantSourceNamespace string) {
	t.Helper()

	indexKey := util.KeyFromSourceRefAndWecName(util.SourceRefFromObjectIdentifier(workloadID), wecName)
	objs, err := indexer.ByIndex(workStatusIdentificationIndexKey, indexKey)
	if err != nil {
		t.Fatalf("failed to look up index key %q: %v", indexKey, err)
	}
	if len(objs) != 1 {
		t.Fatalf("expected exactly 1 WorkStatus for index key %q, got %d", indexKey, len(objs))
	}

	metaObj, ok := objs[0].(metav1.Object)
	if !ok {
		t.Fatalf("indexed object does not implement metav1.Object: %T", objs[0])
	}
	if metaObj.GetNamespace() != wecName || metaObj.GetName() != wantWorkStatusName {
		t.Errorf("expected WorkStatus %s/%s, got %s/%s", wecName, wantWorkStatusName,
			metaObj.GetNamespace(), metaObj.GetName())
	}

	runtimeObj, ok := objs[0].(runtime.Object)
	if !ok {
		t.Fatalf("indexed object does not implement runtime.Object: %T", objs[0])
	}
	sourceRef, err := util.GetWorkStatusSourceRef(runtimeObj)
	if err != nil {
		t.Fatalf("failed to read sourceRef from indexed WorkStatus: %v", err)
	}
	if sourceRef.Namespace != wantSourceNamespace {
		t.Errorf("expected indexed WorkStatus source namespace %q, got %q",
			wantSourceNamespace, sourceRef.Namespace)
	}
	if sourceRef.Name != workloadID.ObjectName.Name {
		t.Errorf("expected indexed WorkStatus source name %q, got %q",
			workloadID.ObjectName.Name, sourceRef.Name)
	}
}

func assertCombinedStatusValue(t *testing.T, resolver CombinedStatusResolver, bindingName string,
	workloadID util.ObjectIdentifier, wantValue string) {
	t.Helper()

	combinedStatus := resolver.CompareCombinedStatus(bindingName, workloadID, &v1alpha1.CombinedStatus{})
	if combinedStatus == nil {
		t.Fatalf("expected a CombinedStatus for %s, got nil", workloadID)
	}
	if combinedStatus.Namespace != workloadID.ObjectName.Namespace {
		t.Errorf("expected CombinedStatus namespace %q, got %q",
			workloadID.ObjectName.Namespace, combinedStatus.Namespace)
	}
	if len(combinedStatus.Results) != 1 {
		t.Fatalf("expected 1 status combination for %s, got %d", workloadID, len(combinedStatus.Results))
	}

	result := combinedStatus.Results[0]
	if result.Name != testStatusCollectorName {
		t.Errorf("expected status combination name %q, got %q", testStatusCollectorName, result.Name)
	}
	if len(result.Rows) != 1 {
		t.Fatalf("expected 1 row for %s, got %d", workloadID, len(result.Rows))
	}
	columns := result.Rows[0].Columns
	if len(columns) != 2 {
		t.Fatalf("expected 2 columns for %s, got %d", workloadID, len(columns))
	}

	if columns[0].Type != v1alpha1.TypeString || columns[0].String == nil ||
		*columns[0].String != testWECName {
		t.Errorf("expected WEC column %q, got %#v", testWECName, columns[0])
	}
	if columns[1].Type != v1alpha1.TypeString || columns[1].String == nil ||
		*columns[1].String != wantValue {
		t.Errorf("expected value column %q for %s, got %#v", wantValue, workloadID, columns[1])
	}
}

func TestCombinedStatusResolverIsolatesWorkStatusesBySourceNamespace(t *testing.T) {
	ctx := context.Background()

	workloadA := newTestDeploymentIdentifier("ns-a", testWorkloadName)
	workloadB := newTestDeploymentIdentifier("ns-b", testWorkloadName)
	workStatusA := newTestWorkStatus(testWECName, "ws-a", "ns-a", "from-ns-a")
	workStatusB := newTestWorkStatus(testWECName, "ws-b", "ns-b", "from-ns-b")

	indexer := newTestWorkStatusIndexer(t, workStatusA, workStatusB)

	assertWorkStatusIndexed(t, indexer, workloadA, testWECName, "ws-a", "ns-a")
	assertWorkStatusIndexed(t, indexer, workloadB, testWECName, "ws-b", "ns-b")

	for iteration := 0; iteration < 10; iteration++ {
		resolver := newTestCombinedStatusResolver(t)
		statusCollector := newTestStatusCollector(testStatusCollectorName)
		resolver.NoteStatusCollector(ctx, statusCollector, false, indexer)

		resolution := &testBindingResolution{
			policyUID:    testBindingPolicyUID,
			destinations: sets.New(testWECName),
			workloads: map[util.ObjectIdentifier]binding.ObjectData{
				workloadA: {
					UID: "uid-a",
					Modulation: binding.DownsyncModulation{
						StatusCollectors: sets.New(testStatusCollectorName),
					},
				},
				workloadB: {
					UID: "uid-b",
					Modulation: binding.DownsyncModulation{
						StatusCollectors: sets.New(testStatusCollectorName),
					},
				},
			},
		}
		resolver.NoteBindingResolution(ctx, testBindingName, resolution, false, indexer, nil)

		assertCombinedStatusValue(t, resolver, testBindingName, workloadA, "from-ns-a")
		assertCombinedStatusValue(t, resolver, testBindingName, workloadB, "from-ns-b")
	}
}

func TestCombinedStatusResolverSingleBindingResolutionDoesNotSelectOtherNamespace(t *testing.T) {
	ctx := context.Background()

	workloadA := newTestDeploymentIdentifier("ns-a", testWorkloadName)
	workloadB := newTestDeploymentIdentifier("ns-b", testWorkloadName)
	workStatusA := newTestWorkStatus(testWECName, "ws-a", "ns-a", "from-ns-a")
	workStatusB := newTestWorkStatus(testWECName, "ws-b", "ns-b", "from-ns-b")

	indexer := newTestWorkStatusIndexer(t, workStatusA, workStatusB)

	assertWorkStatusIndexed(t, indexer, workloadB, testWECName, "ws-b", "ns-b")

	for iteration := 0; iteration < 10; iteration++ {
		resolver := newTestCombinedStatusResolver(t)
		statusCollector := newTestStatusCollector(testStatusCollectorName)
		resolver.NoteStatusCollector(ctx, statusCollector, false, indexer)

		// Both WorkStatuses exist in wec1, but only workloadB has a binding
		// resolution requiring status collection.
		resolution := &testBindingResolution{
			policyUID:    testBindingPolicyUID,
			destinations: sets.New(testWECName),
			workloads: map[util.ObjectIdentifier]binding.ObjectData{
				workloadB: {
					UID: "uid-b",
					Modulation: binding.DownsyncModulation{
						StatusCollectors: sets.New(testStatusCollectorName),
					},
				},
			},
		}
		resolver.NoteBindingResolution(ctx, testBindingName, resolution, false, indexer, nil)

		assertCombinedStatusValue(t, resolver, testBindingName, workloadB, "from-ns-b")
		if combinedStatus := resolver.CompareCombinedStatus(testBindingName, workloadA,
			&v1alpha1.CombinedStatus{}); combinedStatus != nil {
			t.Errorf("unexpected CombinedStatus resolution for workload without a binding resolution: %#v",
				combinedStatus)
		}
	}
}
