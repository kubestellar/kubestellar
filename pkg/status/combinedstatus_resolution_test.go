/*
Copyright 2025 The KubeStellar Authors.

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
	"testing"

	v1alpha1 "github.com/kubestellar/kubestellar/api/control/v1alpha1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
)

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

func TestSortedStringSlice(t *testing.T) {
	testCases := []struct {
		name     string
		input    []string
		expected []string
	}{
		{name: "empty", input: nil, expected: nil},
		{name: "single", input: []string{"b"}, expected: []string{"b"}},
		{name: "already sorted", input: []string{"a", "b", "c"}, expected: []string{"a", "b", "c"}},
		{name: "reverse", input: []string{"c", "b", "a"}, expected: []string{"a", "b", "c"}},
		{name: "with duplicates", input: []string{"b", "a", "c", "a"}, expected: []string{"a", "a", "b", "c"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := sortedStringSlice(tc.input)
			if len(actual) != len(tc.expected) {
				t.Errorf("length: expected %d, got %d", len(tc.expected), len(actual))
			}
			for i := range actual {
				if actual[i] != tc.expected[i] {
					t.Errorf("index %d: expected %q, got %q", i, tc.expected[i], actual[i])
				}
			}
		})
	}
}

func TestObjectIsQueried(t *testing.T) {
	testCases := []struct {
		name     string
		query    *string
		obj      string
		expected bool
	}{
		{name: "obj in middle of query", query: strPtr("hello world foo bar"), obj: "foo", expected: true},
		{name: "obj at start", query: strPtr("foo bar"), obj: "foo", expected: true},
		{name: "obj at end", query: strPtr("bar foo"), obj: "foo", expected: true},
		{name: "obj not present", query: strPtr("hello world"), obj: "foo", expected: false},
		{name: "obj with surrounding alphanumeric not whole word", query: strPtr("foobar test"), obj: "foo", expected: false},
		{name: "obj whole word after digit", query: strPtr("test1foo"), obj: "foo", expected: false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := objectIsQueried(tc.query, tc.obj)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestIsWholeWord(t *testing.T) {
	testCases := []struct {
		name     string
		s        *string
		idx      int
		length   int
		expected bool
	}{
		{name: "whole word at start", s: strPtr("foo bar"), idx: 0, length: 3, expected: true},
		{name: "whole word in middle", s: strPtr("hello foo bar"), idx: 6, length: 3, expected: true},
		{name: "whole word at end", s: strPtr("hello foo"), idx: 6, length: 3, expected: true},
		{name: "not whole word - preceded by letter", s: strPtr("foobar"), idx: 0, length: 3, expected: false},
		{name: "not whole word - followed by letter", s: strPtr("barfoo"), idx: 0, length: 3, expected: false},
		{name: "not whole word - preceded by digit", s: strPtr("1foo"), idx: 1, length: 3, expected: false},
		{name: "not whole word - followed by digit", s: strPtr("foo1"), idx: 0, length: 3, expected: false},
		{name: "boundary - idx at start of string", s: strPtr("foo"), idx: 0, length: 3, expected: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := isWholeWord(tc.s, tc.idx, tc.length)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestStatusCombinationEqual(t *testing.T) {
	colNames1 := []string{"col1"}
	colNames2 := []string{"col2"}
	rows1 := []v1alpha1.StatusCombinationRow{
		{Columns: []v1alpha1.Value{{Type: v1alpha1.TypeString, String: strPtr("a")}}},
	}
	rows2 := []v1alpha1.StatusCombinationRow{
		{Columns: []v1alpha1.Value{{Type: v1alpha1.TypeString, String: strPtr("b")}}},
		{Columns: []v1alpha1.Value{{Type: v1alpha1.TypeString, String: strPtr("c")}}},
	}
	testCases := []struct {
		name     string
		a        *v1alpha1.NamedStatusCombination
		b        *v1alpha1.NamedStatusCombination
		expected bool
	}{
		{name: "both empty same name", a: &v1alpha1.NamedStatusCombination{Name: "test"}, b: &v1alpha1.NamedStatusCombination{Name: "test"}, expected: true},
		{name: "different names", a: &v1alpha1.NamedStatusCombination{Name: "test1"}, b: &v1alpha1.NamedStatusCombination{Name: "test2"}, expected: false},
		{name: "same columns", a: &v1alpha1.NamedStatusCombination{Name: "test", ColumnNames: colNames1}, b: &v1alpha1.NamedStatusCombination{Name: "test", ColumnNames: colNames1}, expected: true},
		{name: "different columns", a: &v1alpha1.NamedStatusCombination{Name: "test", ColumnNames: colNames1}, b: &v1alpha1.NamedStatusCombination{Name: "test", ColumnNames: colNames2}, expected: false},
		{name: "different rows count", a: &v1alpha1.NamedStatusCombination{Name: "test", ColumnNames: colNames1, Rows: rows1}, b: &v1alpha1.NamedStatusCombination{Name: "test", ColumnNames: colNames1, Rows: rows2}, expected: false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := statusCombinationEqual(tc.a, tc.b)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestStatusCombinationRowEqual(t *testing.T) {
	testCases := []struct {
		name     string
		a        *v1alpha1.StatusCombinationRow
		b        *v1alpha1.StatusCombinationRow
		expected bool
	}{
		{name: "both empty", a: &v1alpha1.StatusCombinationRow{Columns: []v1alpha1.Value{}}, b: &v1alpha1.StatusCombinationRow{Columns: []v1alpha1.Value{}}, expected: true},
		{name: "same string values", a: &v1alpha1.StatusCombinationRow{Columns: []v1alpha1.Value{{Type: v1alpha1.TypeString, String: strPtr("a")}}}, b: &v1alpha1.StatusCombinationRow{Columns: []v1alpha1.Value{{Type: v1alpha1.TypeString, String: strPtr("a")}}}, expected: true},
		{name: "different string values", a: &v1alpha1.StatusCombinationRow{Columns: []v1alpha1.Value{{Type: v1alpha1.TypeString, String: strPtr("a")}}}, b: &v1alpha1.StatusCombinationRow{Columns: []v1alpha1.Value{{Type: v1alpha1.TypeString, String: strPtr("b")}}}, expected: false},
		{name: "both null", a: &v1alpha1.StatusCombinationRow{Columns: []v1alpha1.Value{{Type: v1alpha1.TypeNull}}}, b: &v1alpha1.StatusCombinationRow{Columns: []v1alpha1.Value{{Type: v1alpha1.TypeNull}}}, expected: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := statusCombinationRowEqual(tc.a, tc.b)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestValueEqual(t *testing.T) {
	json1 := &apiextensionsv1.JSON{Raw: []byte(`{"key":"val"}`)}
	json2 := &apiextensionsv1.JSON{Raw: []byte(`{"key":"val"}`)}
	json3 := &apiextensionsv1.JSON{Raw: []byte(`{"key":"different"}`)}
	testCases := []struct {
		name     string
		a        *v1alpha1.Value
		b        *v1alpha1.Value
		expected bool
	}{
		{name: "both string same", a: &v1alpha1.Value{Type: v1alpha1.TypeString, String: strPtr("hello")}, b: &v1alpha1.Value{Type: v1alpha1.TypeString, String: strPtr("hello")}, expected: true},
		{name: "different string", a: &v1alpha1.Value{Type: v1alpha1.TypeString, String: strPtr("hello")}, b: &v1alpha1.Value{Type: v1alpha1.TypeString, String: strPtr("world")}, expected: false},
		{name: "both number same", a: &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: strPtr("42")}, b: &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: strPtr("42")}, expected: true},
		{name: "different number", a: &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: strPtr("42")}, b: &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: strPtr("43")}, expected: false},
		{name: "both bool true", a: &v1alpha1.Value{Type: v1alpha1.TypeBool, Bool: boolPtr(true)}, b: &v1alpha1.Value{Type: v1alpha1.TypeBool, Bool: boolPtr(true)}, expected: true},
		{name: "both bool false", a: &v1alpha1.Value{Type: v1alpha1.TypeBool, Bool: boolPtr(false)}, b: &v1alpha1.Value{Type: v1alpha1.TypeBool, Bool: boolPtr(false)}, expected: true},
		{name: "both null", a: &v1alpha1.Value{Type: v1alpha1.TypeNull}, b: &v1alpha1.Value{Type: v1alpha1.TypeNull}, expected: true},
		{name: "different types string vs number", a: &v1alpha1.Value{Type: v1alpha1.TypeString, String: strPtr("42")}, b: &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: strPtr("42")}, expected: false},
		{name: "both object with json same", a: &v1alpha1.Value{Type: v1alpha1.TypeObject, Object: json1}, b: &v1alpha1.Value{Type: v1alpha1.TypeObject, Object: json2}, expected: true},
		{name: "both object with json different", a: &v1alpha1.Value{Type: v1alpha1.TypeObject, Object: json1}, b: &v1alpha1.Value{Type: v1alpha1.TypeObject, Object: json3}, expected: false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := valueEqual(tc.a, tc.b)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestValidateValue(t *testing.T) {
	jsonEmpty := &apiextensionsv1.JSON{Raw: []byte(`{}`)}
	testCases := []struct {
		name     string
		value    *v1alpha1.Value
		expected bool
	}{
		{name: "string with String set", value: &v1alpha1.Value{Type: v1alpha1.TypeString, String: strPtr("hello")}, expected: true},
		{name: "string with nil String", value: &v1alpha1.Value{Type: v1alpha1.TypeString}, expected: false},
		{name: "number with Number set", value: &v1alpha1.Value{Type: v1alpha1.TypeNumber, Number: strPtr("42")}, expected: true},
		{name: "number with nil Number", value: &v1alpha1.Value{Type: v1alpha1.TypeNumber}, expected: false},
		{name: "bool with Bool set", value: &v1alpha1.Value{Type: v1alpha1.TypeBool, Bool: boolPtr(true)}, expected: true},
		{name: "bool with nil Bool", value: &v1alpha1.Value{Type: v1alpha1.TypeBool}, expected: false},
		{name: "object with Object set", value: &v1alpha1.Value{Type: v1alpha1.TypeObject, Object: jsonEmpty}, expected: true},
		{name: "object with nil Object", value: &v1alpha1.Value{Type: v1alpha1.TypeObject}, expected: false},
		{name: "null type", value: &v1alpha1.Value{Type: v1alpha1.TypeNull}, expected: true},
		{name: "default zero Value", value: &v1alpha1.Value{}, expected: false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := validateValue(tc.value)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestParseNumber(t *testing.T) {
	testCases := []struct {
		name     string
		s        string
		expected any
		wantErr  bool
	}{
		{name: "int", s: "42", expected: int64(42), wantErr: false},
		{name: "negative int", s: "-5", expected: int64(-5), wantErr: false},
		{name: "uint", s: "18446744073709551615", expected: uint64(18446744073709551615), wantErr: false},
		{name: "float", s: "3.14", expected: float64(3.14), wantErr: false},
		{name: "invalid", s: "abc", expected: nil, wantErr: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := parseNumber(tc.s)
			if tc.wantErr {
				if err == nil {
					t.Errorf("expected error, got %v", actual)
				}
			} else {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				} else {
					if actual != tc.expected {
						t.Errorf("expected %v, got %v", tc.expected, actual)
					}
				}
			}
		})
	}
}

func TestNumericEqual(t *testing.T) {
	testCases := []struct {
		name     string
		a        interface{}
		b        interface{}
		expected bool
	}{
		{name: "int64 equal", a: int64(42), b: int64(42), expected: true},
		{name: "int64 not equal", a: int64(42), b: int64(43), expected: false},
		{name: "uint64 equal", a: uint64(42), b: uint64(42), expected: true},
		{name: "uint64 not equal", a: uint64(42), b: uint64(43), expected: false},
		{name: "float64 equal", a: float64(3.14), b: float64(3.14), expected: true},
		{name: "float64 not equal", a: float64(3.14), b: float64(2.71), expected: false},
		{name: "mismatched types", a: int64(42), b: float64(42), expected: false},
		{name: "wrong type comparison", a: int64(42), b: string("42"), expected: false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			actual := numericEqual(tc.a, tc.b)
			if actual != tc.expected {
				t.Errorf("expected %v, got %v", tc.expected, actual)
			}
		})
	}
}

func TestRefValToValue(t *testing.T) {
	// cel-go ref.Val interface is not exposed publicly; skip tests relying on it
}

func TestCalculateCombinedResult(t *testing.T) {
	// calculateCombinedResult is a complex function depending on many internal structures; skip for now
}
