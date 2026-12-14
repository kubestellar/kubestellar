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
	"context"
	"sync"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/watch"
	"k8s.io/client-go/dynamic"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/tools/cache"

	"github.com/kubestellar/kubestellar/pkg/util"
)

// Regression test for #3922: the dynamic informer's List/Watch must run
// under the controller-propagated context (not context.TODO()), and that
// context must be cancelled when the informer's stopper closes.

type ctxCaptureClient struct {
	dynamic.Interface
	mu       sync.Mutex
	listCtx  context.Context
	watchCtx context.Context
}

func (c *ctxCaptureClient) Resource(gvr schema.GroupVersionResource) dynamic.NamespaceableResourceInterface {
	return &captureNamespaceable{NamespaceableResourceInterface: c.Interface.Resource(gvr), client: c}
}

type captureNamespaceable struct {
	dynamic.NamespaceableResourceInterface
	client *ctxCaptureClient
}

func (r *captureNamespaceable) List(ctx context.Context, opts metav1.ListOptions) (*unstructured.UnstructuredList, error) {
	r.client.mu.Lock()
	r.client.listCtx = ctx
	r.client.mu.Unlock()
	return r.NamespaceableResourceInterface.List(ctx, opts)
}

func (r *captureNamespaceable) Watch(ctx context.Context, opts metav1.ListOptions) (watch.Interface, error) {
	r.client.mu.Lock()
	r.client.watchCtx = ctx
	r.client.mu.Unlock()
	return r.NamespaceableResourceInterface.Watch(ctx, opts)
}

func (r *captureNamespaceable) Namespace(ns string) dynamic.ResourceInterface {
	return &captureResource{ResourceInterface: r.NamespaceableResourceInterface.Namespace(ns), client: r.client}
}

type captureResource struct {
	dynamic.ResourceInterface
	client *ctxCaptureClient
}

func (r *captureResource) List(ctx context.Context, opts metav1.ListOptions) (*unstructured.UnstructuredList, error) {
	r.client.mu.Lock()
	r.client.listCtx = ctx
	r.client.mu.Unlock()
	return r.ResourceInterface.List(ctx, opts)
}

func (r *captureResource) Watch(ctx context.Context, opts metav1.ListOptions) (watch.Interface, error) {
	r.client.mu.Lock()
	r.client.watchCtx = ctx
	r.client.mu.Unlock()
	return r.ResourceInterface.Watch(ctx, opts)
}

func (c *ctxCaptureClient) captured() (context.Context, context.Context) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.listCtx, c.watchCtx
}

type ctxMarkerKey struct{}

func TestInformerListWatchUsePropagatedContext(t *testing.T) {
	gvr := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	fakeClient := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{gvr: "DeploymentList"})
	capturing := &ctxCaptureClient{Interface: fakeClient}
	controller := &Controller{
		dynamicClient: capturing,
		informers:     util.NewConcurrentMap[schema.GroupVersionResource, cache.SharedIndexInformer](),
		listers:       util.NewConcurrentMap[schema.GroupVersionResource, cache.GenericLister](),
		stoppers:      util.NewConcurrentMap[schema.GroupVersionResource, chan struct{}](),
	}

	ctx := context.WithValue(context.Background(), ctxMarkerKey{}, "marker-value")
	controller.startInformersForNewAPIResources(ctx, []APIResource{
		{
			groupVersion: schema.GroupVersion{Group: "apps", Version: "v1"},
			resource:     metav1.APIResource{Name: "deployments", Kind: "Deployment", Namespaced: true},
		},
	})

	deadline := time.Now().Add(10 * time.Second)
	var listCtx context.Context
	for {
		listCtx, _ = capturing.captured()
		if listCtx != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("informer never called List")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := listCtx.Value(ctxMarkerKey{}); got != "marker-value" {
		t.Fatalf("List ctx marker = %v, want the propagated ctx value", got)
	}
	if err := listCtx.Err(); err != nil {
		t.Fatalf("List ctx already done before stopper close: %v", err)
	}

	stopper, ok := controller.stoppers.Get(gvr)
	if !ok {
		t.Fatal("no stopper registered for the informer")
	}
	close(stopper)
	deadline = time.Now().Add(10 * time.Second)
	for listCtx.Err() == nil {
		if time.Now().After(deadline) {
			t.Fatal("List ctx not cancelled after stopper close")
		}
		time.Sleep(20 * time.Millisecond)
		listCtx, _ = capturing.captured()
	}
}
