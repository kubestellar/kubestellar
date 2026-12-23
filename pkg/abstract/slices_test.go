/*
Copyright 2024 The KubeStellar Authors.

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

package abstract

import "testing"

func TestSliceDeleteClearsUnusedSlot(t *testing.T) {
	first, last := new(int), new(int)
	for _, index := range []int{0, 1} {
		backing := []*int{first, last}
		items := backing[:]
		SliceDelete(&items, index)
		want := last
		if index == 1 {
			want = first
		}
		if len(items) != 1 || items[0] != want {
			t.Fatalf("deleting element %d left %v", index, items)
		}
		if backing[1] != nil {
			t.Errorf("deleting element %d left a reference beyond the slice length", index)
		}
	}
}
