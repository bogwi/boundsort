package boundsort

import (
	"testing"
	"time"
)

func TestScaleCompareUpperBound_ScalesByCompareMultiplier(t *testing.T) {
	base := func(a, b int) (float64, bool) { return 3, true }
	upper := ScaleCompareUpperBound(base, 2)

	ub, ok := upper(1, 2)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if ub != 6 {
		t.Fatalf("expected ub=6, got %v", ub)
	}
}

func TestPolicyCompareUpperBound_UsesPolicyCompareMultiplier(t *testing.T) {
	p := NewSimplePolicy(100.0, 2.0, 1.0, 0.0, 1*time.Second) // CompareMultiplier=2.0
	ctx := SystemContext{QueueDepth: 0, CPULoad: 0.0}

	base := func(a, b int) (float64, bool) { return 5, true }
	params, inputLog, upper := PolicyCompareUpperBound(p, ctx, base)
	if params.CompareMultiplier != 2.0 {
		t.Fatalf("expected params.CompareMultiplier=2.0, got %v", params.CompareMultiplier)
	}
	if len(inputLog) == 0 {
		t.Fatalf("expected non-empty inputLog")
	}
	ub, ok := upper(1, 2)
	if !ok {
		t.Fatalf("expected ok=true")
	}
	if ub != 10 {
		t.Fatalf("expected ub=10, got %v", ub)
	}
}

func TestPolicyCompareUpperBound_ScalingAffectsPreflightDecision(t *testing.T) {
	// Budget remaining = 1. With compare multiplier=2, upper becomes 2, so preflight must deny.
	b := NewSimpleBudget(1)
	p := NewSimplePolicy(100.0, 2.0, 1.0, 0.0, 1*time.Second)
	ctx := SystemContext{}

	calls := 0
	expensive := func(a, b int) (bool, float64, error) {
		calls++
		return a < b, 1, nil
	}
	baseUpper := func(a, b int) (float64, bool) { return 1, true }
	_, _, upper := PolicyCompareUpperBound(p, ctx, baseUpper)

	before := WithPreflightBefore(b, expensive, upper)

	cfg := EngineConfig{
		Kind: EngineAdjacentSwap,
		AdjacentSwap: AdjacentSwapConfig{
			ReceiptMode: ReceiptModeFull,
			SwapCost:    0,
		},
	}
	_, receipt, completed, err := Boundsort(cfg, []int{2, 1}, before, b)
	if err != nil {
		t.Fatalf("expected err=nil, got %v", err)
	}
	if completed {
		t.Fatalf("expected completed=false, got true")
	}
	if receipt.Stop != "budget_exhausted" {
		t.Fatalf("expected receipt.Stop=budget_exhausted, got %q", receipt.Stop)
	}
	if calls != 0 {
		t.Fatalf("expected expensive comparator not to run, calls=%d", calls)
	}
}
