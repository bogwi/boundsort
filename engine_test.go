package boundsort

import (
	"errors"
	"math"
	"testing"
)

func TestEngineInterface_SmokeCompleted(t *testing.T) {
	configs := []EngineConfig{
		{
			Kind: EngineAdjacentSwap,
			AdjacentSwap: AdjacentSwapConfig{
				ReceiptMode: ReceiptModeFull,
				SwapCost:    0,
			},
		},
		{Kind: EngineBoundedQuickSort},
		{
			Kind:     EngineBoundedHeapSort,
			HeapSort: HeapSortConfig{K: 0},
		},
	}

	before := func(a, b int) (bool, float64, error) {
		return a < b, 1, nil
	}

	for _, cfg := range configs {
		b := NewSimpleBudget(1e9)
		out, receipt, completed, err := Boundsort(cfg, []int{3, 1, 2}, before, b)
		if err != nil {
			t.Fatalf("%s: unexpected err: %v", EngineName(cfg.Kind), err)
		}
		if !completed {
			t.Fatalf("%s: expected completed=true, got false (stop=%q)", EngineName(cfg.Kind), receipt.Stop)
		}
		if receipt.Stop != "completed" {
			t.Fatalf("%s: expected receipt.Stop=completed, got %q", EngineName(cfg.Kind), receipt.Stop)
		}
		if len(out) != 3 {
			t.Fatalf("%s: expected len(out)=3, got %d", EngineName(cfg.Kind), len(out))
		}
		if !(out[0] == 1 && out[1] == 2 && out[2] == 3) {
			t.Fatalf("%s: expected sorted output [1 2 3], got %v", EngineName(cfg.Kind), out)
		}
	}
}

func TestEngineInterface_SafePartialResultOnBudgetExhaustion(t *testing.T) {
	configs := []EngineConfig{
		{
			Kind: EngineAdjacentSwap,
			AdjacentSwap: AdjacentSwapConfig{
				ReceiptMode: ReceiptModeFull,
				SwapCost:    0,
			},
		},
		{Kind: EngineBoundedQuickSort},
		{
			Kind:     EngineBoundedHeapSort,
			HeapSort: HeapSortConfig{K: 0},
		},
	}

	before := func(a, b int) (bool, float64, error) {
		return a < b, 1, nil
	}

	in := []int{4, 3, 2, 1, 2, 3}
	for _, cfg := range configs {
		// Tiny budget to force exhaustion quickly; the Engine API must still return a
		// safe partial result (permutation: no loss/duplication).
		b := NewSimpleBudget(1)
		out, _, _, err := Boundsort(cfg, in, before, b)
		if err != nil {
			t.Fatalf("%s: unexpected err: %v", EngineName(cfg.Kind), err)
		}
		if !sameMultiset(in, out) {
			t.Fatalf("%s: output is not a permutation of input: in=%v out=%v", EngineName(cfg.Kind), in, out)
		}
	}
}

func TestBoundsort_UnknownEngine_PreservesPermutationAndErrors(t *testing.T) {
	in := []int{2, 1, 2}
	cfg := EngineConfig{Kind: EngineKind(200)}

	out, receipt, completed, err := Boundsort(cfg, in, nil, NewSimpleBudget(1e9))
	if !errors.Is(err, ErrUnknownEngine) {
		t.Fatalf("expected ErrUnknownEngine, got %v", err)
	}
	if completed {
		t.Fatalf("expected completed=false, got true")
	}
	if receipt.Stop != "error" {
		t.Fatalf("expected receipt.Stop=error, got %q", receipt.Stop)
	}
	if !receipt.Sealed {
		t.Fatalf("expected receipt.Sealed=true for error receipt")
	}
	if !sameMultiset(in, out) {
		t.Fatalf("output is not a permutation of input: in=%v out=%v", in, out)
	}
	// Unknown engine should be a pure configuration error: out should equal in.
	for i := range in {
		if in[i] != out[i] {
			t.Fatalf("expected out to equal in for unknown engine; in=%v out=%v", in, out)
		}
	}
}

func TestBoundsort_DoesNotMutateInput(t *testing.T) {
	configs := []EngineConfig{
		{
			Kind: EngineAdjacentSwap,
			AdjacentSwap: AdjacentSwapConfig{
				ReceiptMode: ReceiptModeFull,
				SwapCost:    0,
			},
		},
		{Kind: EngineBoundedQuickSort},
		{
			Kind:     EngineBoundedHeapSort,
			HeapSort: HeapSortConfig{K: 0},
		},
	}
	before := func(a, b int) (bool, float64, error) { return a < b, 1, nil }

	orig := []int{3, 1, 2}
	for _, cfg := range configs {
		in := append([]int(nil), orig...)
		_, _, _, err := Boundsort(cfg, in, before, NewSimpleBudget(1e9))
		if err != nil {
			t.Fatalf("%s: unexpected err: %v", EngineName(cfg.Kind), err)
		}
		for i := range orig {
			if in[i] != orig[i] {
				t.Fatalf("%s: input mutated: orig=%v in=%v", EngineName(cfg.Kind), orig, in)
			}
		}
	}
}

func TestBoundsort_ComparatorError_PropagatesAndStopsWithError(t *testing.T) {
	configs := []EngineConfig{
		{
			Kind: EngineAdjacentSwap,
			AdjacentSwap: AdjacentSwapConfig{
				ReceiptMode: ReceiptModeFull,
				SwapCost:    0,
			},
		},
		{Kind: EngineBoundedQuickSort},
		{
			Kind:     EngineBoundedHeapSort,
			HeapSort: HeapSortConfig{K: 0},
		},
	}
	beforeErr := func(a, b int) (bool, float64, error) { return false, 1, errBoom{} }

	in := []int{3, 1, 2}
	for _, cfg := range configs {
		out, receipt, completed, err := Boundsort(cfg, in, beforeErr, NewSimpleBudget(1e9))
		if err == nil {
			t.Fatalf("%s: expected err, got nil", EngineName(cfg.Kind))
		}
		if completed {
			t.Fatalf("%s: expected completed=false, got true", EngineName(cfg.Kind))
		}
		if receipt.Stop != "error" {
			t.Fatalf("%s: expected receipt.Stop=error, got %q", EngineName(cfg.Kind), receipt.Stop)
		}
		if !sameMultiset(in, out) {
			t.Fatalf("%s: output is not a permutation of input: in=%v out=%v", EngineName(cfg.Kind), in, out)
		}
	}
}

func TestBoundsort_BudgetExhaustion_StopReasonAndNoError(t *testing.T) {
	configs := []EngineConfig{
		{
			Kind: EngineAdjacentSwap,
			AdjacentSwap: AdjacentSwapConfig{
				ReceiptMode: ReceiptModeFull,
				SwapCost:    0,
			},
		},
		{Kind: EngineBoundedQuickSort},
		{
			Kind:     EngineBoundedHeapSort,
			HeapSort: HeapSortConfig{K: 0},
		},
	}
	before := func(a, b int) (bool, float64, error) { return a < b, 1, nil }

	in := []int{3, 2, 1}
	for _, cfg := range configs {
		out, receipt, completed, err := Boundsort(cfg, in, before, NewSimpleBudget(0))
		if err != nil {
			t.Fatalf("%s: expected err=nil, got %v", EngineName(cfg.Kind), err)
		}
		if completed {
			t.Fatalf("%s: expected completed=false, got true", EngineName(cfg.Kind))
		}
		if receipt.Stop != "budget_exhausted" {
			t.Fatalf("%s: expected receipt.Stop=budget_exhausted, got %q", EngineName(cfg.Kind), receipt.Stop)
		}
		if !sameMultiset(in, out) {
			t.Fatalf("%s: output is not a permutation of input: in=%v out=%v", EngineName(cfg.Kind), in, out)
		}
	}
}

func TestBoundsort_AdjacentSwap_ReceiptModeNone_ProducesNoEvents(t *testing.T) {
	cfg := EngineConfig{
		Kind: EngineAdjacentSwap,
		AdjacentSwap: AdjacentSwapConfig{
			ReceiptMode: ReceiptModeNone,
			SwapCost:    0,
		},
	}
	before := func(a, b int) (bool, float64, error) { return a < b, 1, nil }

	out, receipt, completed, err := Boundsort(cfg, []int{3, 2, 1}, before, NewSimpleBudget(1e9))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !completed || receipt.Stop != "completed" {
		t.Fatalf("expected completed, got completed=%v stop=%q", completed, receipt.Stop)
	}
	if len(receipt.Events) != 0 {
		t.Fatalf("expected no receipt events in ReceiptModeNone, got %d", len(receipt.Events))
	}
	if len(out) != 3 {
		t.Fatalf("expected len(out)=3, got %d", len(out))
	}
}

func TestBoundsort_HeapSort_TopKConfigIsWired(t *testing.T) {
	cfg := EngineConfig{
		Kind:     EngineBoundedHeapSort,
		HeapSort: HeapSortConfig{K: 1},
	}
	before := func(a, b int) (bool, float64, error) { return a < b, 1, nil }

	out, receipt, completed, err := Boundsort(cfg, []int{3, 1, 2}, before, NewSimpleBudget(1e9))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !completed || receipt.Stop != "completed" {
		t.Fatalf("expected completed, got completed=%v stop=%q", completed, receipt.Stop)
	}
	if out[len(out)-1] != 3 {
		t.Fatalf("expected max element at end for k=1, got out=%v", out)
	}
}

func TestBoundsort_Adaptive_SelectsHeapForTopK(t *testing.T) {
	cfg := EngineConfig{
		Kind:     EngineAdaptive,
		HeapSort: HeapSortConfig{K: 1},
		Adaptive: AdaptiveConfig{Objective: AdaptiveObjectiveTopK},
	}
	before := func(a, b int) (bool, float64, error) { return a < b, 1, nil }

	out, receipt, completed, err := Boundsort(cfg, []int{3, 1, 2}, before, NewSimpleBudget(1e9))
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if !completed || receipt.Stop != "completed" {
		t.Fatalf("expected completed, got completed=%v stop=%q", completed, receipt.Stop)
	}
	if out[len(out)-1] != 3 {
		t.Fatalf("expected max element at end for adaptive top-k, got out=%v", out)
	}
}

func TestBoundsort_Adaptive_SelectsAdjacentSwapUnderTightBudget(t *testing.T) {
	cfg := EngineConfig{
		Kind: EngineAdaptive,
		AdjacentSwap: AdjacentSwapConfig{
			ReceiptMode: ReceiptModeFull,
			SwapCost:    0,
		},
		Adaptive: AdaptiveConfig{
			Objective:          AdaptiveObjectiveFullOrder,
			AssumedCompareCost: 1,
		},
	}
	before := func(a, b int) (bool, float64, error) { return a < b, 1, nil }

	// remainingBudget=0 makes maxCmp=0 => should go adjacent swap => Stop=budget_exhausted (no err)
	_, receipt, completed, err := Boundsort(cfg, []int{3, 2, 1}, before, NewSimpleBudget(0))
	if err != nil {
		t.Fatalf("expected err=nil, got %v", err)
	}
	if completed {
		t.Fatalf("expected completed=false, got true")
	}
	if receipt.Stop != "budget_exhausted" {
		t.Fatalf("expected receipt.Stop=budget_exhausted, got %q", receipt.Stop)
	}
}

func TestChooseAdaptiveEngine_SelectsQuickSortWhenBudgetSufficient(t *testing.T) {
	cfg := EngineConfig{
		Kind: EngineAdaptive,
		Adaptive: AdaptiveConfig{
			Objective:          AdaptiveObjectiveFullOrder,
			AssumedCompareCost: 1,
		},
	}

	// Pick n and remainingBudget so maxCmp >= 2 n ln(n).
	n := 1000
	remainingBudget := 2.0 * float64(n) * math.Log(float64(n)) * 2.0
	kind, heapK := chooseAdaptiveEngine(n, remainingBudget, cfg)
	if kind != EngineBoundedQuickSort {
		t.Fatalf("expected EngineBoundedQuickSort, got %s", EngineName(kind))
	}
	if heapK != 0 {
		t.Fatalf("expected heapK=0, got %d", heapK)
	}
}

func sameMultiset(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	m := make(map[int]int, len(a))
	for _, x := range a {
		m[x]++
	}
	for _, x := range b {
		m[x]--
		if m[x] < 0 {
			return false
		}
	}
	for _, v := range m {
		if v != 0 {
			return false
		}
	}
	return true
}

type errBoom struct{}

func (errBoom) Error() string { return "boom" }
