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

package metrics

import (
	"errors"
	"io"
	"math"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	k8serrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8smetrics "k8s.io/component-base/metrics"
)

func TestClientMetrics(t *testing.T) {
	reg := k8smetrics.NewKubeRegistry()
	msc := NewMultiSpaceClientMetrics()
	MustRegister(reg.Register, msc)
	cm := msc.MetricsForSpace("outer")
	cm.Record("widgets", "frob", nil, 42*time.Millisecond)
	gathered, err := reg.Gather()
	if err != nil {
		t.Error(err)
	}
	if len(gathered) != 1 {
		t.Fatalf("Got wrong number of MetricFamily: expected 1, got %d", len(gathered))
	}
}

// --- helpers ---

func assertPanics(t *testing.T, want any, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("expected panic, got none")
		}
		if want != nil && r != want {
			t.Fatalf("panic value = %#v, want %#v", r, want)
		}
	}()
	f()
}

type fakeError struct{}

func (fakeError) Error() string { return "fake" }

type fakeRegisterer struct {
	err   error
	calls int
}

func (f *fakeRegisterer) Register(RegisterFn) error {
	f.calls++
	return f.err
}

func gather(t *testing.T, reg k8smetrics.KubeRegistry) []*dto.MetricFamily {
	t.Helper()
	gathered, err := reg.Gather()
	if err != nil {
		t.Fatalf("Gather: %v", err)
	}
	return gathered
}

func findHistogramSample(t *testing.T, gathered []*dto.MetricFamily, want map[string]string) *dto.Metric {
	t.Helper()
	for _, mf := range gathered {
		if mf.GetType() != dto.MetricType_HISTOGRAM {
			continue
		}
		for _, m := range mf.GetMetric() {
			labels := map[string]string{}
			for _, lp := range m.GetLabel() {
				labels[lp.GetName()] = lp.GetValue()
			}
			ok := true
			for k, v := range want {
				if labels[k] != v {
					ok = false
					break
				}
			}
			if ok {
				return m
			}
		}
	}
	t.Fatalf("no histogram sample matching labels %v", want)
	return nil
}

func assertHistogram(t *testing.T, gathered []*dto.MetricFamily, labels map[string]string, wantCount uint64, wantSum float64) {
	t.Helper()
	m := findHistogramSample(t, gathered, labels)
	h := m.GetHistogram()
	if h.GetSampleCount() != wantCount {
		t.Errorf("labels %v: sample count = %d, want %d", labels, h.GetSampleCount(), wantCount)
	}
	if math.Abs(h.GetSampleSum()-wantSum) > 1e-9 {
		t.Errorf("labels %v: sample sum = %v, want %v", labels, h.GetSampleSum(), wantSum)
	}
}

// --- GVRString ---

func TestGVRString(t *testing.T) {
	tests := []struct {
		name string
		gvr  schema.GroupVersionResource
		want string
	}{
		{"grouped", schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}, "deployments.v1.apps"},
		{"core group", schema.GroupVersionResource{Version: "v1", Resource: "pods"}, "pods.v1."},
		{"empty", schema.GroupVersionResource{}, ".."},
		{"dotted group", schema.GroupVersionResource{Group: "networking.k8s.io", Version: "v1", Resource: "ingresses"}, "ingresses.v1.networking.k8s.io"},
		{"beta version", schema.GroupVersionResource{Group: "batch", Version: "v1beta1", Resource: "cronjobs"}, "cronjobs.v1beta1.batch"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := GVRString(tc.gvr); got != tc.want {
				t.Errorf("GVRString(%+v) = %q, want %q", tc.gvr, got, tc.want)
			}
		})
	}
}

// --- ErrorShort ---

func TestErrorShort(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"nil", nil, ""},
		{"errPanic", errPanic, "panic"},
		{"io.EOF", io.EOF, "io.EOF"},
		{"io.ErrClosedPipe", io.ErrClosedPipe, "io.ErrClosedPipe"},
		{"io.ErrUnexpectedEOF", io.ErrUnexpectedEOF, "io.ErrUnexpectedEOF"},
		{"apiStatus not found", k8serrors.NewNotFound(schema.GroupResource{Group: "apps", Resource: "deployments"}, "x"), "apiStatus:NotFound"},
		{"apiStatus already exists", k8serrors.NewAlreadyExists(schema.GroupResource{Resource: "pods"}, "p"), "apiStatus:AlreadyExists"},
		{"plain error", errors.New("boom"), "*errors.errorString"},
		{"custom error type", fakeError{}, "metrics.fakeError"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ErrorShort(tc.err); got != tc.want {
				t.Errorf("ErrorShort(%v) = %q, want %q", tc.err, got, tc.want)
			}
		})
	}
}

// --- Must / MustRegister / MustRegisterAbles ---

func TestMust(t *testing.T) {
	Must(nil)
	sentinel := errors.New("boom")
	assertPanics(t, sentinel, func() { Must(sentinel) })
}

func TestMustRegister(t *testing.T) {
	reg := k8smetrics.NewKubeRegistry()
	// zero registerables is a no-op
	MustRegister(reg.Register)

	ok1 := &fakeRegisterer{}
	ok2 := &fakeRegisterer{}
	MustRegister(reg.Register, ok1, ok2)
	if ok1.calls != 1 || ok2.calls != 1 {
		t.Errorf("calls = %d, %d; want 1, 1", ok1.calls, ok2.calls)
	}

	sentinel := errors.New("register failed")
	bad := &fakeRegisterer{err: sentinel}
	assertPanics(t, sentinel, func() { MustRegister(reg.Register, bad) })

	// mixed: first succeeds, second panics
	good := &fakeRegisterer{}
	assertPanics(t, sentinel, func() { MustRegister(reg.Register, good, bad) })
	if good.calls != 1 {
		t.Errorf("good registerer calls = %d, want 1", good.calls)
	}
}

func TestMustRegisterAbles(t *testing.T) {
	msc := NewMultiSpaceClientMetrics()

	// zero registerables is a no-op
	MustRegisterAbles(func(k8smetrics.Registerable) error { return nil })

	var captured []k8smetrics.Registerable
	reg := func(r k8smetrics.Registerable) error {
		captured = append(captured, r)
		return nil
	}
	MustRegisterAbles(reg, msc.CallLatency, msc.CallLatency)
	if len(captured) != 2 {
		t.Fatalf("captured %d registerables, want 2", len(captured))
	}
	if captured[0] != k8smetrics.Registerable(msc.CallLatency) {
		t.Errorf("first captured = %#v, want the call latency histogram", captured[0])
	}

	sentinel := errors.New("nope")
	errReg := func(k8smetrics.Registerable) error { return sentinel }
	assertPanics(t, sentinel, func() { MustRegisterAbles(errReg, msc.CallLatency) })
}

// --- multiSpaceClientMetrics.Register ---

func TestMultiSpaceClientMetricsRegister(t *testing.T) {
	msc := NewMultiSpaceClientMetrics()

	var captured k8smetrics.Registerable
	err := msc.Register(func(r k8smetrics.Registerable) error {
		captured = r
		return nil
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	if captured != k8smetrics.Registerable(msc.CallLatency) {
		t.Errorf("Register passed %#v, want the call latency histogram", captured)
	}

	sentinel := errors.New("dup")
	err = msc.Register(func(k8smetrics.Registerable) error { return sentinel })
	if !errors.Is(err, sentinel) {
		t.Errorf("Register error = %v, want %v", err, sentinel)
	}
}

// --- MetricsForSpace / Record ---

func TestMetricsForSpace(t *testing.T) {
	reg := k8smetrics.NewKubeRegistry()
	msc := NewMultiSpaceClientMetrics()
	MustRegister(reg.Register, msc)

	cm := msc.MetricsForSpace("alpha")
	if cm == nil {
		t.Fatal("MetricsForSpace returned nil")
	}
	cm.Record("widgets", "frob", nil, 42*time.Millisecond)

	gathered := gather(t, reg)
	if len(gathered) != 1 {
		t.Fatalf("MetricFamily count = %d, want 1", len(gathered))
	}
	assertHistogram(t, gathered, map[string]string{
		"space": "alpha", "resource": "widgets", "method": "frob", "error": "",
	}, 1, 0.042)
}

// --- SpaceRecord ---

func TestSpaceRecord(t *testing.T) {
	reg := k8smetrics.NewKubeRegistry()
	msc := NewMultiSpaceClientMetrics()
	MustRegister(reg.Register, msc)

	msc.SpaceRecord("s1", "pods.v1.", "list", io.EOF, 5*time.Millisecond)
	msc.SpaceRecord("s1", "pods.v1.", "list", io.EOF, 5*time.Millisecond)
	msc.SpaceRecord("s1", "pods.v1.", "get", errPanic, 3*time.Millisecond)
	msc.SpaceRecord("s2", "pods.v1.", "list", nil, 9*time.Millisecond)

	gathered := gather(t, reg)
	assertHistogram(t, gathered, map[string]string{
		"space": "s1", "resource": "pods.v1.", "method": "list", "error": "io.EOF",
	}, 2, 0.010)
	assertHistogram(t, gathered, map[string]string{
		"space": "s1", "resource": "pods.v1.", "method": "get", "error": "panic",
	}, 1, 0.003)
	assertHistogram(t, gathered, map[string]string{
		"space": "s2", "resource": "pods.v1.", "method": "list", "error": "",
	}, 1, 0.009)
}

// --- ResourceMetrics / ResourceRecord ---

func TestClientMetricsResourceMetrics(t *testing.T) {
	reg := k8smetrics.NewKubeRegistry()
	msc := NewMultiSpaceClientMetrics()
	MustRegister(reg.Register, msc)
	cm := msc.MetricsForSpace("alpha")

	gvr := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	crm := cm.ResourceMetrics(gvr)
	typed, ok := crm.(*clientResourceMetrics)
	if !ok {
		t.Fatalf("ResourceMetrics returned %T, want *clientResourceMetrics", crm)
	}
	if typed.Resource != "deployments.v1.apps" {
		t.Errorf("Resource = %q, want %q", typed.Resource, "deployments.v1.apps")
	}

	crm.ResourceRecord("get", nil, 7*time.Millisecond)
	crm.ResourceRecord("get", nil, 7*time.Millisecond)
	crm.ResourceRecord("list", io.ErrClosedPipe, 11*time.Millisecond)

	gathered := gather(t, reg)
	assertHistogram(t, gathered, map[string]string{
		"space": "alpha", "resource": "deployments.v1.apps", "method": "get", "error": "",
	}, 2, 0.014)
	assertHistogram(t, gathered, map[string]string{
		"space": "alpha", "resource": "deployments.v1.apps", "method": "list", "error": "io.ErrClosedPipe",
	}, 1, 0.011)
}

// --- end-to-end pipeline ---

func TestEndToEndMetricsPipeline(t *testing.T) {
	reg := k8smetrics.NewKubeRegistry()
	msc := NewMultiSpaceClientMetrics()
	MustRegister(reg.Register, msc)

	gvr := schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}
	res := GVRString(gvr)

	cm := msc.MetricsForSpace("east")
	crm := cm.ResourceMetrics(gvr)
	crm.ResourceRecord("list", nil, 10*time.Millisecond)
	crm.ResourceRecord("get", io.EOF, 20*time.Millisecond)
	msc.SpaceRecord("west", res, "watch", errPanic, 30*time.Millisecond)
	msc.SpaceRecord("east", res, "watch", k8serrors.NewNotFound(schema.GroupResource{Group: "apps", Resource: "deployments"}, "x"), 40*time.Millisecond)

	gathered := gather(t, reg)
	if len(gathered) != 1 {
		t.Fatalf("MetricFamily count = %d, want 1", len(gathered))
	}

	assertHistogram(t, gathered, map[string]string{
		"space": "east", "resource": "deployments.v1.apps", "method": "list", "error": "",
	}, 1, 0.010)
	assertHistogram(t, gathered, map[string]string{
		"space": "east", "resource": "deployments.v1.apps", "method": "get", "error": "io.EOF",
	}, 1, 0.020)
	assertHistogram(t, gathered, map[string]string{
		"space": "west", "resource": "deployments.v1.apps", "method": "watch", "error": "panic",
	}, 1, 0.030)
	assertHistogram(t, gathered, map[string]string{
		"space": "east", "resource": "deployments.v1.apps", "method": "watch", "error": "apiStatus:NotFound",
	}, 1, 0.040)
}
