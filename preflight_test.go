package boundsort

import "testing"

func TestWithPreflightBefore_PreventsExpensiveComparatorExecution_AdjacentSwap(t *testing.T) {
	// Budget cannot afford even one compare.
	b := NewSimpleBudget(0)

	calls := 0
	expensive := func(a, b int) (bool, float64, error) {
		calls++
		return a < b, 1, nil
	}
	upper := func(a, b int) (float64, bool) { return 1, true }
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

func TestWithPreflightBefore_AllowsComparatorWhenAffordable(t *testing.T) {
	b := NewSimpleBudget(10)

	calls := 0
	expensive := func(a, b int) (bool, float64, error) {
		calls++
		return a < b, 1, nil
	}
	upper := func(a, b int) (float64, bool) { return 1, true }
	before := WithPreflightBefore(b, expensive, upper)

	cfg := EngineConfig{Kind: EngineBoundedQuickSort}
	_, receipt, completed, err := Boundsort(cfg, []int{3, 2, 1}, before, b)
	if err != nil {
		t.Fatalf("expected err=nil, got %v", err)
	}
	if !completed || receipt.Stop != "completed" {
		t.Fatalf("expected completed, got completed=%v stop=%q", completed, receipt.Stop)
	}
	if calls == 0 {
		t.Fatalf("expected expensive comparator to run at least once")
	}
}

func TestWithPreflightBefore_PreventsExpensiveComparatorExecution_QuickSort(t *testing.T) {
	b := NewSimpleBudget(0)

	calls := 0
	expensive := func(a, b int) (bool, float64, error) {
		calls++
		return a < b, 1, nil
	}
	upper := func(a, b int) (float64, bool) { return 1, true }
	before := WithPreflightBefore(b, expensive, upper)

	cfg := EngineConfig{Kind: EngineBoundedQuickSort}
	_, receipt, completed, err := Boundsort(cfg, []int{3, 2, 1}, before, b)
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

func TestWithPreflightBefore_PreventsExpensiveComparatorExecution_HeapSort(t *testing.T) {
	b := NewSimpleBudget(0)

	calls := 0
	expensive := func(a, b int) (bool, float64, error) {
		calls++
		return a < b, 1, nil
	}
	upper := func(a, b int) (float64, bool) { return 1, true }
	before := WithPreflightBefore(b, expensive, upper)

	cfg := EngineConfig{
		Kind:     EngineBoundedHeapSort,
		HeapSort: HeapSortConfig{K: 0},
	}
	_, receipt, completed, err := Boundsort(cfg, []int{3, 2, 1}, before, b)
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
