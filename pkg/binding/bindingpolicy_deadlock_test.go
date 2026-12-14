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
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/sets"
	"k8s.io/client-go/tools/cache"

	"github.com/kubestellar/kubestellar/pkg/util"
)

// Regression test for #3864: reportedStateRequestChangeConsumer must not be
// invoked while the resolution lock is held, because the consumer re-enters
// the resolution and acquires the same lock, deadlocking.
func TestReportedStateChangeConsumerReentryDoesNotDeadlock(t *testing.T) {
	objID := util.ObjectIdentifier{
		GVK:        schema.GroupVersionKind{Group: "", Version: "v1", Kind: "ConfigMap"},
		Resource:   "configmaps",
		ObjectName: cache.ObjectName{Namespace: "default", Name: "cm1"},
	}
	modulation := DownsyncModulation{
		StatusCollectors:           sets.New[string](),
		WantSingletonReportedState: true,
	}

	cases := []struct {
		name string
		run  func(resolution *bindingPolicyResolution) bool
	}{
		{
			name: "ensureObjectData",
			run: func(resolution *bindingPolicyResolution) bool {
				return resolution.ensureObjectData(objID, "uid1", "rv1", modulation)
			},
		},
		{
			name: "removeObjectIdentifier",
			run: func(resolution *bindingPolicyResolution) bool {
				resolution.objectIdentifierToData[objID] = &ObjectData{
					UID:             "uid1",
					ResourceVersion: "rv1",
					Modulation:      modulation,
				}
				return resolution.removeObjectIdentifier(objID)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var resolution *bindingPolicyResolution
			var notified atomic.Bool
			resolution = &bindingPolicyResolution{
				objectIdentifierToData: make(map[util.ObjectIdentifier]*ObjectData),
				// The consumer re-enters the resolution, acquiring its lock,
				// as the real reported-state consumer does.
				reportedStateRequestChangeConsumer: func(id util.ObjectIdentifier) {
					resolution.RLock()
					_ = resolution.objectIdentifierToData[id]
					resolution.RUnlock()
					notified.Store(true)
				},
			}

			var done atomic.Bool
			var changed atomic.Bool
			go func() {
				changed.Store(tc.run(resolution))
				done.Store(true)
			}()

			deadline := time.Now().Add(5 * time.Second)
			for !done.Load() {
				if time.Now().After(deadline) {
					t.Fatalf("deadlock: %s did not return within 5s; consumer re-entering the resolution lock blocked", tc.name)
				}
				time.Sleep(10 * time.Millisecond)
			}
			if !changed.Load() {
				t.Fatalf("expected resolution change to be reported")
			}
			if !notified.Load() {
				t.Fatalf("expected reportedStateRequestChangeConsumer to be called")
			}
		})
	}
}
