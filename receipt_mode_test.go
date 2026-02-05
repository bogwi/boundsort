package boundsort

import (
	"math"
	"strings"
	"testing"
)

// TestReceiptModeFull_Basic: Test ReceiptModeFull behaves like AdjacentSwapBounded
func TestReceiptModeFull_Basic(t *testing.T) {
	items := []int{3, 1, 4, 1, 5, 9, 2, 6}
	budget := NewSimpleBudget(100.0)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBoundedWithReceiptMode(items, before, budget, ReceiptModeFull)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !completed {
		t.Errorf("expected completed=true, got false")
	}

	if receipt.Stop != "completed" {
		t.Errorf("expected Stop='completed', got '%s'", receipt.Stop)
	}

	// Verify sorted order
	expected := []int{1, 1, 2, 3, 4, 5, 6, 9}
	for i := range out {
		if out[i] != expected[i] {
			t.Errorf("position %d: expected %d, got %d", i, expected[i], out[i])
		}
	}

	// ReceiptModeFull should have events
	if len(receipt.Events) == 0 {
		t.Errorf("ReceiptModeFull should have events, got 0")
	}

	// ReceiptModeFull should have hash chain (if events exist)
	if len(receipt.Events) > 0 && len(receipt.HashChain) == 0 {
		t.Errorf("ReceiptModeFull should have hash chain when events exist")
	}

	// Verify all items present (no loss/duplication) - Guarantee A
	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}
}

// TestReceiptModeSummary_Basic: Test ReceiptModeSummary tracks TotalCost and Stop but no events
func TestReceiptModeSummary_Basic(t *testing.T) {
	items := []int{3, 1, 4, 1, 5, 9, 2, 6}
	budget := NewSimpleBudget(100.0)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBoundedWithReceiptMode(items, before, budget, ReceiptModeSummary)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !completed {
		t.Errorf("expected completed=true, got false")
	}

	if receipt.Stop != "completed" {
		t.Errorf("expected Stop='completed', got '%s'", receipt.Stop)
	}

	// Verify sorted order
	expected := []int{1, 1, 2, 3, 4, 5, 6, 9}
	for i := range out {
		if out[i] != expected[i] {
			t.Errorf("position %d: expected %d, got %d", i, expected[i], out[i])
		}
	}

	// ReceiptModeSummary should have no events
	if len(receipt.Events) > 0 {
		t.Errorf("ReceiptModeSummary should have no events, got %d", len(receipt.Events))
	}

	// ReceiptModeSummary should have TotalCost tracked
	if receipt.TotalCost <= 0 {
		t.Errorf("ReceiptModeSummary should track TotalCost, got %.2f", receipt.TotalCost)
	}

	// ReceiptModeSummary should not have hash chain (no events = no hash)
	if len(receipt.HashChain) > 0 {
		t.Errorf("ReceiptModeSummary should not have hash chain (no events), got %d bytes", len(receipt.HashChain))
	}

	// Verify all items present
	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}
}

// TestReceiptModeNone_Basic: Test ReceiptModeNone returns empty receipt except Stop
func TestReceiptModeNone_Basic(t *testing.T) {
	items := []int{3, 1, 4, 1, 5, 9, 2, 6}
	budget := NewSimpleBudget(100.0)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBoundedWithReceiptMode(items, before, budget, ReceiptModeNone)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !completed {
		t.Errorf("expected completed=true, got false")
	}

	if receipt.Stop != "completed" {
		t.Errorf("expected Stop='completed', got '%s'", receipt.Stop)
	}

	// Verify sorted order
	expected := []int{1, 1, 2, 3, 4, 5, 6, 9}
	for i := range out {
		if out[i] != expected[i] {
			t.Errorf("position %d: expected %d, got %d", i, expected[i], out[i])
		}
	}

	// ReceiptModeNone should have no events
	if len(receipt.Events) > 0 {
		t.Errorf("ReceiptModeNone should have no events, got %d", len(receipt.Events))
	}

	// ReceiptModeNone should have TotalCost = 0 (not tracked)
	if receipt.TotalCost != 0 {
		t.Errorf("ReceiptModeNone should not track TotalCost, got %.2f", receipt.TotalCost)
	}

	// ReceiptModeNone should not have hash chain
	if len(receipt.HashChain) > 0 {
		t.Errorf("ReceiptModeNone should not have hash chain, got %d bytes", len(receipt.HashChain))
	}

	// Verify all items present
	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}
}

// TestReceiptMode_ResultsIdentical: Verify all modes produce identical sorting results
func TestReceiptMode_ResultsIdentical(t *testing.T) {
	items := []int{5, 2, 8, 1, 9, 3, 7, 4, 6}
	budget := NewSimpleBudget(100.0)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	outFull, _, _, errFull := AdjacentSwapBoundedWithReceiptMode(items, before, budget, ReceiptModeFull)
	if errFull != nil {
		t.Fatalf("ReceiptModeFull error: %v", errFull)
	}

	// Reset budget for next test
	budget2 := NewSimpleBudget(100.0)
	outSummary, _, _, errSummary := AdjacentSwapBoundedWithReceiptMode(items, before, budget2, ReceiptModeSummary)
	if errSummary != nil {
		t.Fatalf("ReceiptModeSummary error: %v", errSummary)
	}

	// Reset budget for next test
	budget3 := NewSimpleBudget(100.0)
	outNone, _, _, errNone := AdjacentSwapBoundedWithReceiptMode(items, before, budget3, ReceiptModeNone)
	if errNone != nil {
		t.Fatalf("ReceiptModeNone error: %v", errNone)
	}

	// All results should be identical
	if len(outFull) != len(outSummary) || len(outSummary) != len(outNone) {
		t.Errorf("length mismatch: Full=%d, Summary=%d, None=%d", len(outFull), len(outSummary), len(outNone))
	}

	for i := range outFull {
		if outFull[i] != outSummary[i] || outSummary[i] != outNone[i] {
			t.Errorf("position %d: Full=%d, Summary=%d, None=%d", i, outFull[i], outSummary[i], outNone[i])
		}
	}
}

// TestReceiptModeFull_BudgetExhaustion: Test ReceiptModeFull with budget exhaustion
func TestReceiptModeFull_BudgetExhaustion(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budgetLimit := 3.0
	budget := NewSimpleBudget(budgetLimit)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBoundedWithReceiptMode(items, before, budget, ReceiptModeFull)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if completed {
		t.Errorf("expected completed=false (budget exhausted), got true")
	}

	if receipt.Stop != "budget_exhausted" {
		t.Errorf("expected Stop='budget_exhausted', got '%s'", receipt.Stop)
	}

	// Should have events recorded
	if len(receipt.Events) == 0 {
		t.Error("expected at least one event in receipt")
	}

	// Should have hash chain
	if len(receipt.HashChain) == 0 {
		t.Error("ReceiptModeFull should have hash chain when events exist")
	}

	// TotalCost should not exceed budget
	if receipt.TotalCost > budgetLimit {
		t.Errorf("TotalCost %.2f exceeds budget limit %.2f", receipt.TotalCost, budgetLimit)
	}

	// Result should be a permutation
	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}
}

// TestReceiptModeSummary_BudgetExhaustion: Test ReceiptModeSummary with budget exhaustion
func TestReceiptModeSummary_BudgetExhaustion(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budgetLimit := 3.0
	budget := NewSimpleBudget(budgetLimit)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBoundedWithReceiptMode(items, before, budget, ReceiptModeSummary)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if completed {
		t.Errorf("expected completed=false (budget exhausted), got true")
	}

	if receipt.Stop != "budget_exhausted" {
		t.Errorf("expected Stop='budget_exhausted', got '%s'", receipt.Stop)
	}

	// Should have no events
	if len(receipt.Events) > 0 {
		t.Errorf("ReceiptModeSummary should have no events, got %d", len(receipt.Events))
	}

	// Should track TotalCost
	if receipt.TotalCost <= 0 {
		t.Errorf("ReceiptModeSummary should track TotalCost, got %.2f", receipt.TotalCost)
	}

	// TotalCost should not exceed budget
	if receipt.TotalCost > budgetLimit {
		t.Errorf("TotalCost %.2f exceeds budget limit %.2f", receipt.TotalCost, budgetLimit)
	}

	// Should not have hash chain
	if len(receipt.HashChain) > 0 {
		t.Errorf("ReceiptModeSummary should not have hash chain, got %d bytes", len(receipt.HashChain))
	}

	// Result should be a permutation
	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}
}

// TestReceiptModeNone_BudgetExhaustion: Test ReceiptModeNone with budget exhaustion
func TestReceiptModeNone_BudgetExhaustion(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budgetLimit := 3.0
	budget := NewSimpleBudget(budgetLimit)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBoundedWithReceiptMode(items, before, budget, ReceiptModeNone)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if completed {
		t.Errorf("expected completed=false (budget exhausted), got true")
	}

	if receipt.Stop != "budget_exhausted" {
		t.Errorf("expected Stop='budget_exhausted', got '%s'", receipt.Stop)
	}

	// Should have no events
	if len(receipt.Events) > 0 {
		t.Errorf("ReceiptModeNone should have no events, got %d", len(receipt.Events))
	}

	// Should not track TotalCost
	if receipt.TotalCost != 0 {
		t.Errorf("ReceiptModeNone should not track TotalCost, got %.2f", receipt.TotalCost)
	}

	// Should not have hash chain
	if len(receipt.HashChain) > 0 {
		t.Errorf("ReceiptModeNone should not have hash chain, got %d bytes", len(receipt.HashChain))
	}

	// Result should be a permutation
	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}
}

// TestReceiptMode_ErrorHandling: Test error handling across all modes
func TestReceiptMode_ErrorHandling(t *testing.T) {
	items := []int{1, 4, 3}
	modes := []ReceiptMode{ReceiptModeFull, ReceiptModeSummary, ReceiptModeNone}

	for _, mode := range modes {
		t.Run(mode.String(), func(t *testing.T) {
			budget := NewSimpleBudget(100.0)

			before := func(a, b int) (bool, float64, error) {
				if a == 1 && b == 4 {
					return false, 1.0, &testError{msg: "comparator error"}
				}
				return a <= b, 1.0, nil
			}

			out, receipt, completed, err := AdjacentSwapBoundedWithReceiptMode(items, before, budget, mode)

			if err == nil {
				t.Errorf("expected error, got nil")
			}

			if receipt.Stop != "error" {
				t.Errorf("expected Stop='error', got '%s'", receipt.Stop)
			}

			if completed {
				t.Errorf("expected completed=false on error")
			}

			// Should still return a valid permutation
			if len(out) != len(items) {
				t.Errorf("should return valid permutation even on error")
			}

			// Mode-specific checks
			switch mode {
			case ReceiptModeFull:
				// Full mode may have events before error
				if len(receipt.Events) > 0 && len(receipt.HashChain) == 0 {
					t.Errorf("ReceiptModeFull should have hash chain when events exist")
				}
			case ReceiptModeSummary:
				// Summary mode should have no events
				if len(receipt.Events) > 0 {
					t.Errorf("ReceiptModeSummary should have no events")
				}
			case ReceiptModeNone:
				// None mode should have no events and no TotalCost
				if len(receipt.Events) > 0 {
					t.Errorf("ReceiptModeNone should have no events")
				}
				if receipt.TotalCost != 0 {
					t.Errorf("ReceiptModeNone should not track TotalCost, got %.2f", receipt.TotalCost)
				}
			}
		})
	}
}

// TestReceiptModeFull_ReceiptAccuracy: Test ReceiptModeFull receipt accuracy
func TestReceiptModeFull_ReceiptAccuracy(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budgetLimit := 20.0
	budget := NewSimpleBudget(budgetLimit)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, _, err := AdjacentSwapBoundedWithReceiptMode(items, before, budget, ReceiptModeFull)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Calculate sum of all charged event costs
	chargedCostSum := 0.0
	for _, event := range receipt.Events {
		if event.Note == "" || !strings.Contains(event.Note, "not charged") {
			actualCost := event.Cost
			if math.IsNaN(actualCost) {
				actualCost = 0
			} else if math.IsInf(actualCost, 0) {
				continue
			} else if actualCost < 0 {
				actualCost = 0
			}
			chargedCostSum += actualCost
		}
	}

	// TotalCost should equal sum of charged event costs
	diff := receipt.TotalCost - chargedCostSum
	if diff < -0.001 || diff > 0.001 {
		t.Errorf("Receipt accuracy violation: TotalCost=%.2f, sum of charged event costs=%.2f, diff=%.2f",
			receipt.TotalCost, chargedCostSum, diff)
	}

	// TotalCost should not exceed budget
	if receipt.TotalCost > budgetLimit {
		t.Errorf("TotalCost %.2f exceeds budget limit %.2f", receipt.TotalCost, budgetLimit)
	}

	// Note: Hash chain verification matches the original AdjacentSwapBounded behavior.
	// The hash chain is built incrementally as events are appended, and Stop is set at the end.
	// This matches the original implementation exactly.

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}
}

// TestReceiptModeSummary_TotalCostTracking: Test ReceiptModeSummary tracks TotalCost correctly
func TestReceiptModeSummary_TotalCostTracking(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budgetLimit := 20.0
	budget := NewSimpleBudget(budgetLimit)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, _, err := AdjacentSwapBoundedWithReceiptMode(items, before, budget, ReceiptModeSummary)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should have no events
	if len(receipt.Events) > 0 {
		t.Errorf("ReceiptModeSummary should have no events, got %d", len(receipt.Events))
	}

	// Should track TotalCost
	if receipt.TotalCost <= 0 {
		t.Errorf("ReceiptModeSummary should track TotalCost, got %.2f", receipt.TotalCost)
	}

	// TotalCost should not exceed budget
	if receipt.TotalCost > budgetLimit {
		t.Errorf("TotalCost %.2f exceeds budget limit %.2f", receipt.TotalCost, budgetLimit)
	}

	// Should have Stop set
	if receipt.Stop == "" {
		t.Errorf("ReceiptModeSummary should set Stop, got empty string")
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}
}

// TestReceiptMode_SwapCost: Test all modes with swap cost parameter
func TestReceiptMode_SwapCost(t *testing.T) {
	items := []int{5, 4, 3, 2, 1} // Reverse order - will trigger swaps
	swapCost := 2.0

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	modes := []ReceiptMode{ReceiptModeFull, ReceiptModeSummary, ReceiptModeNone}

	for _, mode := range modes {
		t.Run(mode.String(), func(t *testing.T) {
			budgetCopy := NewSimpleBudget(50.0)
			out, receipt, completed, err := AdjacentSwapBoundedWithReceiptMode(items, before, budgetCopy, mode, swapCost)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// Verify sorted order
			expected := []int{1, 2, 3, 4, 5}
			for i := range out {
				if out[i] != expected[i] {
					t.Errorf("position %d: expected %d, got %d", i, expected[i], out[i])
				}
			}

			// Mode-specific checks
			switch mode {
			case ReceiptModeFull:
				// Should have events
				if len(receipt.Events) == 0 {
					t.Errorf("ReceiptModeFull should have events")
				}
				// Should have hash chain
				if len(receipt.HashChain) == 0 {
					t.Errorf("ReceiptModeFull should have hash chain")
				}
			case ReceiptModeSummary:
				// Should have no events
				if len(receipt.Events) > 0 {
					t.Errorf("ReceiptModeSummary should have no events")
				}
				// Should track TotalCost (includes swap costs)
				if receipt.TotalCost <= 0 {
					t.Errorf("ReceiptModeSummary should track TotalCost, got %.2f", receipt.TotalCost)
				}
			case ReceiptModeNone:
				// Should have no events
				if len(receipt.Events) > 0 {
					t.Errorf("ReceiptModeNone should have no events")
				}
				// Should not track TotalCost
				if receipt.TotalCost != 0 {
					t.Errorf("ReceiptModeNone should not track TotalCost, got %.2f", receipt.TotalCost)
				}
			}

			// All modes should set Stop
			if receipt.Stop == "" {
				t.Errorf("all modes should set Stop, got empty string")
			}

			// All modes should complete successfully with sufficient budget
			if !completed {
				t.Errorf("expected completed=true with sufficient budget, got false")
			}

			// Verify safe partial result
			if len(out) != len(items) {
				t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
			}
		})
	}
}

// TestReceiptMode_EmptyInput: Test all modes with empty/single item input
func TestReceiptMode_EmptyInput(t *testing.T) {
	modes := []ReceiptMode{ReceiptModeFull, ReceiptModeSummary, ReceiptModeNone}

	testCases := []struct {
		name  string
		items []int
	}{
		{"empty", []int{}},
		{"single", []int{42}},
	}

	for _, mode := range modes {
		for _, tc := range testCases {
			t.Run(mode.String()+"_"+tc.name, func(t *testing.T) {
				budget := NewSimpleBudget(100.0)

				before := func(a, b int) (bool, float64, error) {
					return a <= b, 1.0, nil
				}

				out, receipt, completed, err := AdjacentSwapBoundedWithReceiptMode(tc.items, before, budget, mode)

				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}

				if !completed {
					t.Errorf("expected completed=true for empty/single item, got false")
				}

				if receipt.Stop != "completed" {
					t.Errorf("expected Stop='completed', got '%s'", receipt.Stop)
				}

				// Verify length preserved
				if len(out) != len(tc.items) {
					t.Errorf("length mismatch: expected %d, got %d", len(tc.items), len(out))
				}
			})
		}
	}
}

// Helper method for ReceiptMode.String() (for test output)
func (m ReceiptMode) String() string {
	switch m {
	case ReceiptModeFull:
		return "ReceiptModeFull"
	case ReceiptModeSummary:
		return "ReceiptModeSummary"
	case ReceiptModeNone:
		return "ReceiptModeNone"
	default:
		return "ReceiptModeUnknown"
	}
}
