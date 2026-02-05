package boundsort

import (
	"testing"
	"time"
)

// TestSimplePolicy_Basic tests basic policy functionality
func TestSimplePolicy_Basic(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	ctx := SystemContext{
		QueueDepth:    0,
		CPULoad:       0.0,
		TimeRemaining: 1 * time.Second,
		MemoryUsage:   0.0,
	}

	params := policy.DetermineBudget(ctx)

	if params.Limit != 100.0 {
		t.Errorf("expected Limit=100.0, got %.2f", params.Limit)
	}
	if params.CompareMultiplier != 1.0 {
		t.Errorf("expected CompareMultiplier=1.0, got %.2f", params.CompareMultiplier)
	}
	if params.SwapMultiplier != 1.0 {
		t.Errorf("expected SwapMultiplier=1.0, got %.2f", params.SwapMultiplier)
	}
}

// TestSimplePolicy_QueueDepthAdjustment tests queue depth adjustment
func TestSimplePolicy_QueueDepthAdjustment(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	// No queue depth
	ctx1 := SystemContext{QueueDepth: 0}
	params1 := policy.DetermineBudget(ctx1)

	// With queue depth
	ctx2 := SystemContext{QueueDepth: 4}
	params2 := policy.DetermineBudget(ctx2)

	// Budget should be reduced with queue depth
	// Expected: 100.0 / (4+1) = 20.0
	if params2.Limit >= params1.Limit {
		t.Errorf("expected budget to decrease with queue depth: %.2f >= %.2f", params2.Limit, params1.Limit)
	}

	expectedLimit := 100.0 / 5.0 // QueueDepth 4 -> divide by 5
	if params2.Limit != expectedLimit {
		t.Errorf("expected Limit=%.2f, got %.2f", expectedLimit, params2.Limit)
	}
}

// TestSimplePolicy_CPULoadAdjustment tests CPU load adjustment
func TestSimplePolicy_CPULoadAdjustment(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	// Low CPU load
	ctx1 := SystemContext{CPULoad: 0.3}
	params1 := policy.DetermineBudget(ctx1)

	// High CPU load (>0.8)
	ctx2 := SystemContext{CPULoad: 0.9}
	params2 := policy.DetermineBudget(ctx2)

	// Budget should be reduced with high CPU load
	if params2.Limit >= params1.Limit {
		t.Errorf("expected budget to decrease with high CPU load: %.2f >= %.2f", params2.Limit, params1.Limit)
	}

	// High load should be 50% of base
	expectedLimit := 100.0 * 0.5
	if params2.Limit != expectedLimit {
		t.Errorf("expected Limit=%.2f, got %.2f", expectedLimit, params2.Limit)
	}
}

// TestSimplePolicy_MediumCPULoad tests medium CPU load adjustment
func TestSimplePolicy_MediumCPULoad(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	// Medium CPU load (0.5-0.8)
	ctx := SystemContext{CPULoad: 0.6}
	params := policy.DetermineBudget(ctx)

	// Should be 75% of base
	expectedLimit := 100.0 * 0.75
	if params.Limit != expectedLimit {
		t.Errorf("expected Limit=%.2f, got %.2f", expectedLimit, params.Limit)
	}
}

// TestSimplePolicy_TimeRemainingAdjustment tests time remaining adjustment
func TestSimplePolicy_TimeRemainingAdjustment(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	// Context with less time remaining than policy limit
	ctx := SystemContext{
		TimeRemaining: 500 * time.Millisecond,
	}
	params := policy.DetermineBudget(ctx)

	// Should use the smaller time limit
	if params.TimeLimit != 500*time.Millisecond {
		t.Errorf("expected TimeLimit=500ms, got %v", params.TimeLimit)
	}

	// Context with more time remaining
	ctx2 := SystemContext{
		TimeRemaining: 2 * time.Second,
	}
	params2 := policy.DetermineBudget(ctx2)

	// Should use policy time limit (smaller)
	if params2.TimeLimit != 1*time.Second {
		t.Errorf("expected TimeLimit=1s, got %v", params2.TimeLimit)
	}
}

// TestSimplePolicy_CombinedAdjustments tests combined adjustments
func TestSimplePolicy_CombinedAdjustments(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	// High queue depth and high CPU load
	ctx := SystemContext{
		QueueDepth: 4,
		CPULoad:    0.9,
	}
	params := policy.DetermineBudget(ctx)

	// Should apply both adjustments
	// Base: 100.0
	// Queue: 100.0 / 5 = 20.0
	// CPU: 20.0 * 0.5 = 10.0
	expectedLimit := 100.0 / 5.0 * 0.5
	if params.Limit != expectedLimit {
		t.Errorf("expected Limit=%.2f, got %.2f", expectedLimit, params.Limit)
	}
}

// TestSimplePolicy_Deterministic tests that policy is deterministic
func TestSimplePolicy_Deterministic(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	ctx := SystemContext{
		QueueDepth:    2,
		CPULoad:       0.7,
		TimeRemaining: 500 * time.Millisecond,
		MemoryUsage:   0.5,
	}

	// Call multiple times with same context
	params1 := policy.DetermineBudget(ctx)
	params2 := policy.DetermineBudget(ctx)
	params3 := policy.DetermineBudget(ctx)

	// All should be identical
	if params1.Limit != params2.Limit || params2.Limit != params3.Limit {
		t.Errorf("expected deterministic results, got different limits")
	}
	if params1.CompareMultiplier != params2.CompareMultiplier {
		t.Errorf("expected deterministic CompareMultiplier")
	}
	if params1.SwapMultiplier != params2.SwapMultiplier {
		t.Errorf("expected deterministic SwapMultiplier")
	}
}

// TestSimplePolicy_LogInput tests input logging
func TestSimplePolicy_LogInput(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	ctx := SystemContext{
		QueueDepth:    5,
		CPULoad:       0.8,
		TimeRemaining: 200 * time.Millisecond,
		MemoryUsage:   0.6,
	}

	log1 := policy.LogInput(ctx)
	log2 := policy.LogInput(ctx)

	// Should be deterministic
	if log1 != log2 {
		t.Errorf("expected deterministic log input, got different logs")
	}

	// Should not be empty
	if len(log1) == 0 {
		t.Errorf("expected non-empty log")
	}
}

// TestSimplePolicy_LogInputDifferentContexts tests that different contexts produce different logs
func TestSimplePolicy_LogInputDifferentContexts(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	ctx1 := SystemContext{QueueDepth: 1, CPULoad: 0.5}
	ctx2 := SystemContext{QueueDepth: 2, CPULoad: 0.5}

	log1 := policy.LogInput(ctx1)
	log2 := policy.LogInput(ctx2)

	// Should be different
	if log1 == log2 {
		t.Errorf("expected different logs for different contexts")
	}
}

// TestSimplePolicy_Multipliers tests multiplier preservation
func TestSimplePolicy_Multipliers(t *testing.T) {
	policy := NewSimplePolicy(100.0, 2.0, 3.0, 0.0, 1*time.Second)

	ctx := SystemContext{}
	params := policy.DetermineBudget(ctx)

	if params.CompareMultiplier != 2.0 {
		t.Errorf("expected CompareMultiplier=2.0, got %.2f", params.CompareMultiplier)
	}
	if params.SwapMultiplier != 3.0 {
		t.Errorf("expected SwapMultiplier=3.0, got %.2f", params.SwapMultiplier)
	}
}

// TestSimplePolicy_StopThreshold tests stop threshold preservation
func TestSimplePolicy_StopThreshold(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.5, 1*time.Second)

	ctx := SystemContext{}
	params := policy.DetermineBudget(ctx)

	if params.StopThreshold != 0.5 {
		t.Errorf("expected StopThreshold=0.5, got %.2f", params.StopThreshold)
	}
}

// TestSimplePolicy_InterfaceCompliance tests that SimplePolicy implements Policy interface
func TestSimplePolicy_InterfaceCompliance(t *testing.T) {
	var _ Policy = (*SimplePolicy)(nil)
}

// TestSimplePolicy_ZeroQueueDepth tests zero queue depth
func TestSimplePolicy_ZeroQueueDepth(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	ctx := SystemContext{QueueDepth: 0}
	params := policy.DetermineBudget(ctx)

	// Should use base limit (divide by 1)
	if params.Limit != 100.0 {
		t.Errorf("expected Limit=100.0, got %.2f", params.Limit)
	}
}

// TestSimplePolicy_LowCPULoad tests low CPU load (no adjustment)
func TestSimplePolicy_LowCPULoad(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	ctx := SystemContext{CPULoad: 0.3}
	params := policy.DetermineBudget(ctx)

	// Low CPU load should not reduce budget
	if params.Limit != 100.0 {
		t.Errorf("expected Limit=100.0 (no CPU adjustment), got %.2f", params.Limit)
	}
}

// TestSimplePolicy_CustomContext tests custom context fields
func TestSimplePolicy_CustomContext(t *testing.T) {
	ctx := SystemContext{
		Custom: map[string]any{
			"custom_field": "value",
			"number":       42,
		},
	}

	// Custom fields should be accessible
	if ctx.Custom["custom_field"] != "value" {
		t.Errorf("expected custom field to be accessible")
	}
	if ctx.Custom["number"] != 42 {
		t.Errorf("expected custom number to be accessible")
	}
}

// TestSimplePolicy_EdgeCaseHighQueueDepth tests very high queue depth
func TestSimplePolicy_EdgeCaseHighQueueDepth(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	ctx := SystemContext{QueueDepth: 100}
	params := policy.DetermineBudget(ctx)

	// Should divide by 101
	expectedLimit := 100.0 / 101.0
	if params.Limit != expectedLimit {
		t.Errorf("expected Limit=%.2f, got %.2f", expectedLimit, params.Limit)
	}
}

// TestSimplePolicy_EdgeCaseCPULoadBoundary tests CPU load boundaries
func TestSimplePolicy_EdgeCaseCPULoadBoundary(t *testing.T) {
	policy := NewSimplePolicy(100.0, 1.0, 1.0, 0.0, 1*time.Second)

	// Test at boundary (0.5) - should not apply adjustment (uses > 0.5)
	ctx1 := SystemContext{CPULoad: 0.5}
	params1 := policy.DetermineBudget(ctx1)

	// Test just above boundary (0.5001) - should apply 75% multiplier
	ctx2 := SystemContext{CPULoad: 0.5001}
	params2 := policy.DetermineBudget(ctx2)

	// At exactly 0.5, no adjustment (uses > 0.5)
	if params1.Limit != 100.0 {
		t.Errorf("expected Limit=100.0 at boundary (no adjustment), got %.2f", params1.Limit)
	}
	// Just above 0.5 should apply 75% multiplier
	if params2.Limit != 100.0*0.75 {
		t.Errorf("expected Limit=75.0 just above boundary, got %.2f", params2.Limit)
	}

	// Test at high boundary (0.8) - should apply 75% (uses > 0.8 for 50%)
	ctx3 := SystemContext{CPULoad: 0.8}
	params3 := policy.DetermineBudget(ctx3)

	// At exactly 0.8, should apply 75% multiplier (not 50%)
	if params3.Limit != 100.0*0.75 {
		t.Errorf("expected Limit=75.0 at high boundary (uses > 0.8 for 50%%), got %.2f", params3.Limit)
	}

	// Test just above 0.8 - should apply 50% multiplier
	ctx4 := SystemContext{CPULoad: 0.8001}
	params4 := policy.DetermineBudget(ctx4)
	if params4.Limit != 100.0*0.5 {
		t.Errorf("expected Limit=50.0 just above 0.8, got %.2f", params4.Limit)
	}
}
