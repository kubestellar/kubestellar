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

package jsonpath

// This file implements JSONPath querying for the small subset
// of JSONPath that this package currently supports.

// The algorithms and data structures in here are designed for serialized usage,
// not concurrent usage.

// JSONValue is something that can be produced by encoding/json.Unmarshal into a pointer
// to a nil `any`.
// That is: `bool`, `float64`, `string`, `nil`, `[]any`, or `map[string]any` --- where those
// nested `any` have the same restriction.
type JSONValue = any

// Node is a JSON document node.
type Node interface {
	// Get returns (the current contents of the node, `true`) if the node is in the document,
	// (`nil`, `false`) otherwise.
	Get() (JSONValue, bool)

	// Remove deletes the node from the JSON document.
	Remove()
}

// RootNode is the Node implementation to use for the document's root node.
// Set `*Value` to the document.
// Removing this node amounts to setting `Value` to `nil`.
type RootNode struct {
	Value *JSONValue
}

var _ Node = &RootNode{}

func (vn *RootNode) Get() (JSONValue, bool) {
	if vn.Value == nil {
		return nil, false
	}
	return *vn.Value, true
}

func (vn *RootNode) Remove() {
	vn.Value = nil
}

// FieldNode is a member of a JSON object
type FieldNode struct {
	Object map[string]any
	Key    string
}

var _ Node = FieldNode{}

func (fn FieldNode) Get() (JSONValue, bool) {
	val, have := fn.Object[fn.Key]
	return val, have
}

func (fn FieldNode) Remove() {
	delete(fn.Object, fn.Key)
}

// ArrayItemNode is one element of a JSON array.
type ArrayItemNode struct {
	Array []any
	Index int

	// shared is set for nodes created by QueryValue wildcard expansion; it
	// tracks sibling removals so Index stays meaningful after splices and
	// writes the updated slice back to the parent container.
	shared *arraySiblings
}

// arraySiblings is shared by all ArrayItemNodes produced by one wildcard
// expansion over the same array.
type arraySiblings struct {
	elems   []any
	removed map[int]bool // original indices already removed
	set     func([]any)  // writes elems back to the parent container
}

func (s *arraySiblings) currentIndex(orig int) int {
	idx := orig
	for r := range s.removed {
		if r < orig {
			idx--
		}
	}
	return idx
}

var _ Node = &ArrayItemNode{}

func (n *ArrayItemNode) Get() (JSONValue, bool) {
	if n.shared != nil {
		if n.shared.removed[n.Index] {
			return nil, false
		}
		idx := n.shared.currentIndex(n.Index)
		if idx < 0 || idx >= len(n.shared.elems) {
			return nil, false
		}
		return n.shared.elems[idx], true
	}
	if n.Index < 0 || n.Index >= len(n.Array) {
		return nil, false
	}
	return n.Array[n.Index], true
}

func (n *ArrayItemNode) Remove() {
	if n.shared != nil {
		if n.shared.removed[n.Index] {
			return
		}
		idx := n.shared.currentIndex(n.Index)
		if idx < 0 || idx >= len(n.shared.elems) {
			return
		}
		n.shared.elems = append(n.shared.elems[:idx], n.shared.elems[idx+1:]...)
		n.shared.removed[n.Index] = true
		if n.shared.set != nil {
			n.shared.set(n.shared.elems)
		}
		return
	}
	if n.Index < 0 || n.Index >= len(n.Array) {
		return
	}
	n.Array = append(n.Array[:n.Index], n.Array[n.Index+1:]...)
}

// setCurrent replaces this node's element; used when this node is the parent
// of an array being spliced by child removals.
func (n *ArrayItemNode) setCurrent(val any) {
	if n.shared != nil {
		if n.shared.removed[n.Index] {
			return
		}
		idx := n.shared.currentIndex(n.Index)
		if idx >= 0 && idx < len(n.shared.elems) {
			n.shared.elems[idx] = val
		}
		return
	}
	if n.Index >= 0 && n.Index < len(n.Array) {
		n.Array[n.Index] = val
	}
}

// setChildArray writes a spliced array back into the slot parent held it in.
func setChildArray(parent Node, a []any) {
	switch p := parent.(type) {
	case FieldNode:
		p.Object[p.Key] = a
	case *RootNode:
		if p.Value != nil {
			*p.Value = a
		}
	case *ArrayItemNode:
		p.setCurrent(a)
	}
}

// QueryValue applies `query` to `node`, invoking `yield` on each
// of the nodes that the query produces, in a context where the document
// root is `root`.
func QueryValue(query Query, node Node, yield func(Node)) {
	level := []Node{node}
	for _, seg := range query {
		var next []Node
		for _, n := range level {
			obj, ok := n.Get()
			if !ok {
				continue
			}
			switch seg.Kind {
			case SegmentKindField:
				objM, ok := obj.(map[string]any)
				if !ok {
					continue
				}
				_, have := objM[seg.Key]
				if !have {
					continue
				}
				next = append(next, FieldNode{Object: objM, Key: seg.Key})
			case SegmentKindWildcard:
				switch v := obj.(type) {
				case []any:
					elems := v
					sib := &arraySiblings{
						elems:   elems,
						removed: make(map[int]bool),
						set:     func(a []any) { setChildArray(n, a) },
					}
					for i := range elems {
						next = append(next, &ArrayItemNode{Array: elems, Index: i, shared: sib})
					}
				case map[string]any:
					for key := range v {
						next = append(next, FieldNode{Object: v, Key: key})
					}
				}
			}
		}
		level = next
	}
	for _, n := range level {
		yield(n)
	}
}
