/*
Copyright 2023 The KubeStellar Authors.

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
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
)

func TestSelectorsMatchLabels(t *testing.T) {
	cluster := labels.Set{"region": "west", "tier": "edge"}
	east := metav1.LabelSelector{MatchLabels: map[string]string{"region": "east"}}
	westEdge := metav1.LabelSelector{
		MatchLabels: map[string]string{"region": "west"},
		MatchExpressions: []metav1.LabelSelectorRequirement{
			{Key: "tier", Operator: metav1.LabelSelectorOpIn, Values: []string{"edge", "gateway"}},
		},
	}
	invalid := metav1.LabelSelector{MatchExpressions: []metav1.LabelSelectorRequirement{
		{Key: "tier", Operator: metav1.LabelSelectorOpIn},
	}}

	for _, tc := range []struct {
		name      string
		selectors []metav1.LabelSelector
		cluster   labels.Set
		want      bool
		wantErr   bool
	}{
		{name: "no selectors match no clusters", cluster: cluster},
		{name: "an empty selector matches an unlabeled cluster", selectors: []metav1.LabelSelector{{}}, want: true},
		{name: "a later selector matches", selectors: []metav1.LabelSelector{east, westEdge}, cluster: cluster, want: true},
		{name: "requirements within a selector must all match", selectors: []metav1.LabelSelector{westEdge}, cluster: labels.Set{"region": "west"}},
		{name: "invalid expression propagates an error", selectors: []metav1.LabelSelector{east, invalid}, cluster: cluster, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SelectorsMatchLabels(tc.selectors, tc.cluster)
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("SelectorsMatchLabels() = (%v, %v), want match=%v, error=%v", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
