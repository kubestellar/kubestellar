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

import (
	"encoding/json"
	"testing"

	k8sreflect "k8s.io/apimachinery/third_party/forked/golang/reflect"
)

func TestEval(t *testing.T) {
	var root1 RootNode
	err := json.Unmarshal([]byte(`{"abc": 1, "def":{"x":"yz", "abc":true}, "ghi":null}`), &root1.Value)
	if err != nil {
		t.Fatalf("Failed to parse doc1, err=%s", err.Error())
	}
	expected := []JSONValue{float64(1)}
	actual := GetQuery(&root1, "$.abc")
	if !jsonEqualities.DeepEqual(expected, actual) {
		t.Errorf("Expected %#v, got %#v", expected, actual)
	}
	expected = []JSONValue{true}
	actual = GetQuery(&root1, `$["def"].abc`)
	if !jsonEqualities.DeepEqual(expected, actual) {
		t.Errorf("Expected %#v, got %#v", expected, actual)
	}
	expected = []JSONValue{map[string]any{"x": "yz", "abc": true}}
	actual = GetQuery(&root1, `$.def`)
	if !jsonEqualities.DeepEqual(expected, actual) {
		t.Errorf("Expected %#v, got %#v", expected, actual)
	}
}

func parseDoc(t *testing.T, docS string) *RootNode {
	t.Helper()
	var root RootNode
	if err := json.Unmarshal([]byte(docS), &root.Value); err != nil {
		t.Fatalf("Failed to parse doc %q, err=%s", docS, err.Error())
	}
	return &root
}

func collectNodes(root Node, pathS string) []Node {
	query, err := ParseQuery(pathS)
	if err != nil {
		panic(err)
	}
	ans := []Node{}
	QueryValue(query, root, func(node Node) { ans = append(ans, node) })
	return ans
}

func docValue(t *testing.T, root *RootNode) any {
	t.Helper()
	val, ok := root.Get()
	if !ok {
		t.Fatalf("Root has no value")
	}
	return val
}

func TestEvalWildcard(t *testing.T) {
	root := parseDoc(t, `{"arr":[{"x":1},{"x":2},{"x":3}], "obj":{"a":10,"b":20}}`)
	expected := []JSONValue{float64(1), float64(2), float64(3)}
	actual := GetQuery(root, `$.arr[*].x`)
	if !jsonEqualities.DeepEqual(expected, actual) {
		t.Errorf("Wildcard array traversal: expected %#v, got %#v", expected, actual)
	}
	// Object wildcard order is not defined; compare as a set.
	actual = GetQuery(root, `$.obj.*`)
	if len(actual) != 2 {
		t.Errorf("Wildcard object traversal: expected 2 values, got %#v", actual)
	}
	seen := map[any]bool{}
	for _, val := range actual {
		seen[val] = true
	}
	if !seen[float64(10)] || !seen[float64(20)] {
		t.Errorf("Wildcard object traversal: expected {10, 20}, got %#v", actual)
	}
}

func TestEvalWildcardRemoveField(t *testing.T) {
	root := parseDoc(t, `{"spec":{"metrics":[{"type":"Resource","resource":{"name":"cpu"}},{"type":"Pods","resource":{"name":"mem"}}]}}`)
	nodes := collectNodes(root, `$.spec.metrics[*].resource`)
	if len(nodes) != 2 {
		t.Fatalf("Expected 2 metric resource nodes, got %d", len(nodes))
	}
	for _, node := range nodes {
		node.Remove()
	}
	expected := map[string]any{"spec": map[string]any{"metrics": []any{
		map[string]any{"type": "Resource"},
		map[string]any{"type": "Pods"},
	}}}
	if !jsonEqualities.DeepEqual(expected, docValue(t, root)) {
		t.Errorf("After removing metric resources: expected %#v, got %#v", expected, docValue(t, root))
	}
}

func TestEvalWildcardRemoveElements(t *testing.T) {
	// Remove every element in forward order; parent array must end up empty.
	root := parseDoc(t, `{"arr":[1,2,3]}`)
	for _, node := range collectNodes(root, `$.arr[*]`) {
		node.Remove()
	}
	expected := map[string]any{"arr": []any{}}
	if !jsonEqualities.DeepEqual(expected, docValue(t, root)) {
		t.Errorf("After removing all elements: expected %#v, got %#v", expected, docValue(t, root))
	}

	// Remove a subset in reverse order; remaining element must be the middle one.
	root = parseDoc(t, `{"arr":[1,2,3]}`)
	nodes := collectNodes(root, `$.arr[*]`)
	nodes[2].Remove()
	nodes[0].Remove()
	expected = map[string]any{"arr": []any{float64(2)}}
	if !jsonEqualities.DeepEqual(expected, docValue(t, root)) {
		t.Errorf("After removing subset: expected %#v, got %#v", expected, docValue(t, root))
	}

	// Nested wildcard: removing inner elements writes back into the outer array slots.
	root = parseDoc(t, `{"arr":[[1,2],[3]]}`)
	for _, node := range collectNodes(root, `$.arr[*][*]`) {
		node.Remove()
	}
	expected = map[string]any{"arr": []any{[]any{}, []any{}}}
	if !jsonEqualities.DeepEqual(expected, docValue(t, root)) {
		t.Errorf("After removing nested elements: expected %#v, got %#v", expected, docValue(t, root))
	}

	// Removal from a root-level array writes back to the root value.
	rootAny := any([]any{float64(1), float64(2), float64(3)})
	rootNode := &RootNode{Value: &rootAny}
	for _, node := range collectNodes(rootNode, `$[*]`) {
		node.Remove()
	}
	if !jsonEqualities.DeepEqual([]any{}, rootAny) {
		t.Errorf("After removing root elements: expected empty array, got %#v", rootAny)
	}
}

var jsonEqualities = k8sreflect.Equalities{}

func GetQuery(root Node, pathS string) []JSONValue {
	query, err := ParseQuery(pathS)
	if err != nil {
		panic(err)
	}
	ans := []JSONValue{}
	QueryValue(query, root, func(node Node) {
		val, ok := node.Get()
		if ok {
			ans = append(ans, val)
		}
	})
	return ans
}
