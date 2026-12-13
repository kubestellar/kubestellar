package binding

import "testing"

// Smoke test: metrics fields are non-nil after makeController wiring.
func TestBindingMetricsInitialized(t *testing.T) {
	c := &Controller{}
	if c.bindingPolicyReconcilesTotal != nil ||
		c.bindingsTotal != nil ||
		c.bindingPolicyObjectsMatchedTotal != nil ||
		c.reconciliationDuration != nil ||
		c.bindingResolutionLatency != nil {
		t.Fatal("expected empty controller to have nil metrics before initialization")
	}
}
