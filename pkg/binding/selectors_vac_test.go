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
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	"k8s.io/client-go/tools/cache"

	"github.com/kubestellar/kubestellar/pkg/util"
)

var vacGVR = schema.GroupVersionResource{Group: "storage.k8s.io", Version: "v1beta1", Resource: "volumeattributesclasses"}

func vacObject(name string, terminating bool, finalizers []string) *unstructured.Unstructured {
	obj := &unstructured.Unstructured{}
	obj.SetAPIVersion("storage.k8s.io/v1beta1")
	obj.SetKind("VolumeAttributesClass")
	obj.SetName(name)
	obj.SetFinalizers(finalizers)
	if terminating {
		ts := metav1.NewTime(time.Now())
		obj.SetDeletionTimestamp(&ts)
	}
	return obj
}

func vacIdentifier(obj *unstructured.Unstructured) util.ObjectIdentifier {
	return util.ObjectIdentifier{
		GVK:      obj.GroupVersionKind(),
		Resource: "volumeattributesclasses",
		ObjectName: cache.ObjectName{
			Name: obj.GetName(),
		},
	}
}

func newVACController(objects ...runtime.Object) *Controller {
	client := dynamicfake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{
			vacGVR: "VolumeAttributesClassList",
			{Group: "storage.k8s.io", Version: "v1beta1", Resource: "csidrivers"}: "CSIDriverList",
			{Group: "", Version: "v1", Resource: "configmaps"}:                    "ConfigMapList",
		}, objects...)
	return &Controller{dynamicClient: client}
}

// Issue #4077: the WDS apiserver adds kubernetes.io/vac-protection to a
// VolumeAttributesClass, but the KubeFlex KCM has no
// volumeattributesclass-protection-controller to remove it, so a deleted
// VAC stays Terminating forever. The binding controller must strip just
// that finalizer from a terminating VAC.
func TestRemoveVACProtectionFinalizer(t *testing.T) {
	ctx := context.Background()

	t.Run("terminating VAC loses only vac-protection", func(t *testing.T) {
		obj := vacObject("vac1", true, []string{vacProtectionFinalizer, "example.com/other"})
		c := newVACController(obj)
		id := vacIdentifier(obj)

		if err := c.removeVACProtectionFinalizer(ctx, id, obj); err != nil {
			t.Fatalf("helper returned error: %v", err)
		}
		got, err := c.dynamicClient.Resource(vacGVR).Get(ctx, "vac1", metav1.GetOptions{})
		if err != nil {
			t.Fatalf("getting VAC back: %v", err)
		}
		want := []string{"example.com/other"}
		if !slices.Equal(got.GetFinalizers(), want) {
			t.Errorf("finalizers = %v, want %v", got.GetFinalizers(), want)
		}
	})

	t.Run("terminating VAC with only vac-protection ends with none", func(t *testing.T) {
		obj := vacObject("vac1", true, []string{vacProtectionFinalizer})
		c := newVACController(obj)

		if err := c.removeVACProtectionFinalizer(ctx, vacIdentifier(obj), obj); err != nil {
			t.Fatalf("helper returned error: %v", err)
		}
		got, err := c.dynamicClient.Resource(vacGVR).Get(ctx, "vac1", metav1.GetOptions{})
		if err != nil {
			t.Fatalf("getting VAC back: %v", err)
		}
		if len(got.GetFinalizers()) != 0 {
			t.Errorf("finalizers = %v, want none", got.GetFinalizers())
		}
	})

	t.Run("non-VAC kind is untouched", func(t *testing.T) {
		obj := &unstructured.Unstructured{}
		obj.SetAPIVersion("storage.k8s.io/v1beta1")
		obj.SetKind("CSIDriver")
		obj.SetName("driver1")
		obj.SetFinalizers([]string{vacProtectionFinalizer})
		ts := metav1.NewTime(time.Now())
		obj.SetDeletionTimestamp(&ts)
		c := newVACController(obj)
		id := util.ObjectIdentifier{
			GVK:        obj.GroupVersionKind(),
			Resource:   "csidrivers",
			ObjectName: cache.ObjectName{Name: "driver1"},
		}

		if err := c.removeVACProtectionFinalizer(ctx, id, obj); err != nil {
			t.Fatalf("helper returned error: %v", err)
		}
		gvr := schema.GroupVersionResource{Group: "storage.k8s.io", Version: "v1beta1", Resource: "csidrivers"}
		got, err := c.dynamicClient.Resource(gvr).Get(ctx, "driver1", metav1.GetOptions{})
		if err != nil {
			t.Fatalf("getting CSIDriver back: %v", err)
		}
		if !slices.Equal(got.GetFinalizers(), []string{vacProtectionFinalizer}) {
			t.Errorf("finalizers = %v, want untouched %v", got.GetFinalizers(), []string{vacProtectionFinalizer})
		}
	})

	t.Run("non-terminating VAC is untouched", func(t *testing.T) {
		obj := vacObject("vac1", false, []string{vacProtectionFinalizer})
		c := newVACController(obj)

		if err := c.removeVACProtectionFinalizer(ctx, vacIdentifier(obj), obj); err != nil {
			t.Fatalf("helper returned error: %v", err)
		}
		got, err := c.dynamicClient.Resource(vacGVR).Get(ctx, "vac1", metav1.GetOptions{})
		if err != nil {
			t.Fatalf("getting VAC back: %v", err)
		}
		if !slices.Equal(got.GetFinalizers(), []string{vacProtectionFinalizer}) {
			t.Errorf("finalizers = %v, want untouched", got.GetFinalizers())
		}
	})

	t.Run("terminating VAC without vac-protection is untouched", func(t *testing.T) {
		obj := vacObject("vac1", true, []string{"example.com/other"})
		c := newVACController(obj)

		if err := c.removeVACProtectionFinalizer(ctx, vacIdentifier(obj), obj); err != nil {
			t.Fatalf("helper returned error: %v", err)
		}
		got, err := c.dynamicClient.Resource(vacGVR).Get(ctx, "vac1", metav1.GetOptions{})
		if err != nil {
			t.Fatalf("getting VAC back: %v", err)
		}
		if !slices.Equal(got.GetFinalizers(), []string{"example.com/other"}) {
			t.Errorf("finalizers = %v, want untouched", got.GetFinalizers())
		}
	})

	t.Run("missing object is not an error", func(t *testing.T) {
		obj := vacObject("gone", true, []string{vacProtectionFinalizer})
		c := newVACController() // nothing seeded

		if err := c.removeVACProtectionFinalizer(ctx, vacIdentifier(obj), obj); err != nil {
			t.Errorf("helper returned error for missing object: %v", err)
		}
	})
}
