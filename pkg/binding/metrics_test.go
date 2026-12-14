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
	"testing"

	"github.com/go-logr/logr"
	dto "github.com/prometheus/client_model/go"
	apiextensionsfake "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset/fake"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	k8sfake "k8s.io/client-go/kubernetes/fake"
	k8smetrics "k8s.io/component-base/metrics"
	clusterclientfake "open-cluster-management.io/api/client/cluster/clientset/versioned/fake"
	clusterinformers "open-cluster-management.io/api/client/cluster/informers/externalversions"

	ksclientfake "github.com/kubestellar/kubestellar/pkg/generated/clientset/versioned/fake"
	ksinformers "github.com/kubestellar/kubestellar/pkg/generated/informers/externalversions"
	ksmetrics "github.com/kubestellar/kubestellar/pkg/metrics"
)

// newControllerForMetricsTest builds a controller through the same
// makeController path NewController uses, backed by fake clients.
func newControllerForMetricsTest(t *testing.T) *Controller {
	t.Helper()
	msc := ksmetrics.NewMultiSpaceClientMetrics()
	ksmetrics.MustRegister(k8smetrics.NewKubeRegistry().Register, msc)
	clientMetrics := msc.MetricsForSpace("test")

	ksFake := ksclientfake.NewSimpleClientset()
	ksFactory := ksinformers.NewSharedInformerFactory(ksFake, 0)
	clusterFake := clusterclientfake.NewSimpleClientset()
	clusterFactory := clusterinformers.NewSharedInformerFactory(clusterFake, 0)

	controller, err := makeController(logr.Discard(), clientMetrics, clientMetrics,
		ksFake.ControlV1alpha1(), ksFactory.Start, ksFactory.Control().V1alpha1(),
		dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()),
		k8sfake.NewSimpleClientset(),
		apiextensionsfake.NewSimpleClientset(),
		clusterFake,
		clusterFactory.Start, clusterFactory.Cluster().V1().ManagedClusters(),
		nil, "test-wds", nil, nil)
	if err != nil {
		t.Fatalf("makeController: %v", err)
	}
	return controller
}

func metricLabels(m *dto.Metric) map[string]string {
	labels := map[string]string{}
	for _, lp := range m.GetLabel() {
		labels[lp.GetName()] = lp.GetValue()
	}
	return labels
}

func findCounterSample(t *testing.T, families map[string]*dto.MetricFamily, name string, wantLabels map[string]string) *dto.Metric {
	t.Helper()
	mf, ok := families[name]
	if !ok {
		t.Fatalf("registered metrics missing family %q", name)
	}
	for _, m := range mf.GetMetric() {
		labels := metricLabels(m)
		match := true
		for k, v := range wantLabels {
			if labels[k] != v {
				match = false
				break
			}
		}
		if match {
			return m
		}
	}
	t.Fatalf("no counter sample in %q matching labels %v", name, wantLabels)
	return nil
}

// The controller built through makeController must have every metrics field
// initialized, and RegisterMetrics must expose each series in a fresh
// registry. bindingpolicy_objects_matched_total is a plain counter: it must
// carry no labels (in particular no {bindingpolicy} label, whose cardinality
// grows with the number of BindingPolicies).
func TestBindingControllerMetricsRegistered(t *testing.T) {
	controller := newControllerForMetricsTest(t)

	fields := map[string]bool{
		"bindingPolicyReconcilesTotal":     controller.bindingPolicyReconcilesTotal != nil,
		"bindingsTotal":                    controller.bindingsTotal != nil,
		"bindingPolicyObjectsMatchedTotal": controller.bindingPolicyObjectsMatchedTotal != nil,
		"reconciliationDuration":           controller.reconciliationDuration != nil,
		"bindingResolutionLatency":         controller.bindingResolutionLatency != nil,
	}
	for name, initialized := range fields {
		if !initialized {
			t.Errorf("makeController left metrics field %s nil", name)
		}
	}
	if t.Failed() {
		return
	}

	reg := k8smetrics.NewKubeRegistry()
	controller.RegisterMetrics(reg.Register)

	controller.bindingPolicyReconcilesTotal.WithLabelValues("success").Inc()
	controller.bindingsTotal.WithLabelValues("create").Inc()
	controller.bindingPolicyObjectsMatchedTotal.Inc()
	controller.reconciliationDuration.Observe(0.01)
	controller.bindingResolutionLatency.Observe(0.02)

	gathered, err := reg.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	families := map[string]*dto.MetricFamily{}
	for _, mf := range gathered {
		families[mf.GetName()] = mf
	}

	for _, name := range []string{
		"kubestellar_binding_controller_bindingpolicy_reconciles_total",
		"kubestellar_binding_controller_bindings_total",
		"kubestellar_binding_controller_bindingpolicy_objects_matched_total",
		"kubestellar_binding_controller_reconciliation_duration_seconds",
		"kubestellar_binding_controller_binding_resolution_latency_seconds",
	} {
		if _, ok := families[name]; !ok {
			t.Errorf("registered metrics missing family %q", name)
		}
	}
	if t.Failed() {
		return
	}

	matchedName := "kubestellar_binding_controller_bindingpolicy_objects_matched_total"
	matched := findCounterSample(t, families, matchedName, nil)
	if labels := metricLabels(matched); len(labels) != 0 {
		t.Errorf("%s sample has labels %v, want none", matchedName, labels)
	}
	if samples := families[matchedName].GetMetric(); len(samples) != 1 {
		t.Errorf("%s has %d samples, want 1", matchedName, len(samples))
	}
	if got := matched.GetCounter().GetValue(); got != 1 {
		t.Errorf("%s value = %v, want 1", matchedName, got)
	}

	reconciles := findCounterSample(t, families, "kubestellar_binding_controller_bindingpolicy_reconciles_total", map[string]string{"result": "success"})
	if got := reconciles.GetCounter().GetValue(); got != 1 {
		t.Errorf("bindingpolicy_reconciles_total{result=\"success\"} = %v, want 1", got)
	}

	bindings := findCounterSample(t, families, "kubestellar_binding_controller_bindings_total", map[string]string{"operation": "create"})
	if got := bindings.GetCounter().GetValue(); got != 1 {
		t.Errorf("bindings_total{operation=\"create\"} = %v, want 1", got)
	}

	for _, name := range []string{
		"kubestellar_binding_controller_reconciliation_duration_seconds",
		"kubestellar_binding_controller_binding_resolution_latency_seconds",
	} {
		samples := families[name].GetMetric()
		if len(samples) != 1 {
			t.Errorf("%s has %d samples, want 1", name, len(samples))
			continue
		}
		if got := samples[0].GetHistogram().GetSampleCount(); got != 1 {
			t.Errorf("%s sample count = %d, want 1", name, got)
		}
	}
}
