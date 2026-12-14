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

import (
	"errors"
	"sync"
	"testing"
)

// Tests for ConcurrentMap (#3950): the binding/status controllers hold their
// informer/lister/stopper registries in these maps, so Set/Get/Remove/Len and
// Iterator semantics (including error propagation) are pinned here.

func TestConcurrentMapSetGetRemoveLen(t *testing.T) {
	m := NewConcurrentMap[string, int]()
	if m.Len() != 0 {
		t.Fatalf("empty map Len = %d, want 0", m.Len())
	}
	if _, ok := m.Get("missing"); ok {
		t.Fatal("Get on missing key reported hit")
	}
	m.Set("a", 1)
	m.Set("b", 2)
	if m.Len() != 2 {
		t.Fatalf("Len after 2 Sets = %d, want 2", m.Len())
	}
	if v, ok := m.Get("a"); !ok || v != 1 {
		t.Fatalf("Get(a) = %d,%v, want 1,true", v, ok)
	}
	m.Set("a", 11)
	if v, _ := m.Get("a"); v != 11 || m.Len() != 2 {
		t.Fatalf("overwrite broken: Get(a)=%d Len=%d", v, m.Len())
	}
	m.Remove("a")
	if _, ok := m.Get("a"); ok || m.Len() != 1 {
		t.Fatalf("Remove broken: ok=%v Len=%d", ok, m.Len())
	}
	m.Remove("never-present")
	if m.Len() != 1 {
		t.Fatalf("Remove of missing key changed Len to %d", m.Len())
	}
}

func TestConcurrentMapIteratorVisitsAllAndStopsOnError(t *testing.T) {
	m := NewConcurrentMap[string, int]()
	for i := 0; i < 5; i++ {
		m.Set(string(rune('a'+i)), i)
	}
	seen := map[string]int{}
	err := m.Iterator(func(k string, v int) error {
		seen[k] = v
		return nil
	})
	if err != nil || len(seen) != 5 {
		t.Fatalf("Iterator err=%v seen=%d entries, want nil/5", err, len(seen))
	}
	stop := errors.New("stop")
	calls := 0
	err = m.Iterator(func(k string, v int) error {
		calls++
		return stop
	})
	if !errors.Is(err, stop) || calls != 1 {
		t.Fatalf("Iterator error propagation: err=%v calls=%d, want stop/1", err, calls)
	}
	empty := NewConcurrentMap[string, int]()
	calls = 0
	if err := empty.Iterator(func(k string, v int) error { calls++; return nil }); err != nil || calls != 0 {
		t.Fatalf("empty Iterator: err=%v calls=%d", err, calls)
	}
}

func TestConcurrentMapConcurrentAccess(t *testing.T) {
	m := NewConcurrentMap[int, int]()
	const goroutines = 8
	const perGoroutine = 250
	var wg sync.WaitGroup
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			base := g * perGoroutine
			for i := 0; i < perGoroutine; i++ {
				m.Set(base+i, i)
				_ = m.Len()
			}
			for i := 0; i < perGoroutine; i += 2 {
				m.Remove(base + i)
			}
		}(g)
	}
	wg.Wait()
	want := goroutines * (perGoroutine / 2)
	if got := m.Len(); got != want {
		t.Fatalf("Len = %d, want %d", got, want)
	}
	for g := 0; g < goroutines; g++ {
		base := g * perGoroutine
		for i := 1; i < perGoroutine; i += 2 {
			if v, ok := m.Get(base + i); !ok || v != i {
				t.Fatalf("Get(%d) = %d,%v, want %d,true", base+i, v, ok, i)
			}
		}
	}
}
