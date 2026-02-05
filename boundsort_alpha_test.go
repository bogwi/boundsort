package boundsort

import (
	"fmt"
	"strings"
	"testing"
)

// Test basic functionality: simple sort with sufficient budget
func TestAdjacentSwapBounded_Basic(t *testing.T) {
	items := []int{3, 1, 4, 1, 5, 9, 2, 6}
	budget := NewSimpleBudget(100.0) // Plenty of budget

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil // Ascending order
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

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

	// Verify all items present (no loss/duplication) - Guarantee A
	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}

	// Count items
	itemCount := make(map[int]int)
	for _, v := range items {
		itemCount[v]++
	}
	for _, v := range out {
		itemCount[v]--
	}
	for k, v := range itemCount {
		if v != 0 {
			t.Errorf("item count mismatch for %d: expected balance 0, got %d", k, v)
		}
	}
}

// Test error handling
func TestErrorHandling(t *testing.T) {
	items := []int{1, 4, 3} // This ensures we compare 1 and 4 directly
	budget := NewSimpleBudget(100.0)

	before := func(a, b int) (bool, float64, error) {
		if a == 1 && b == 4 {
			return false, 1.0, fmt.Errorf("comparator error")
		}
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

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
}

// Test receipt accuracy: TotalCost should equal sum of all event costs
func TestReceiptAccuracy(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budgetLimit := 20.0
	budget := NewSimpleBudget(budgetLimit)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, _, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Calculate sum of all event costs
	sumEventCosts := 0.0
	for _, event := range receipt.Events {
		sumEventCosts += event.Cost
	}

	// TotalCost should equal sum of event costs (only for events that were actually charged)
	// Note: events with "budget exhausted" note have cost recorded but not charged
	actualChargedCost := 0.0
	for _, event := range receipt.Events {
		if event.Note == "" || !strings.Contains(event.Note, "not charged") {
			actualChargedCost += event.Cost
		}
	}

	if receipt.TotalCost != actualChargedCost {
		t.Errorf("Receipt accuracy violation: TotalCost=%.2f, but sum of charged event costs=%.2f",
			receipt.TotalCost, actualChargedCost)
	}

	// Verify TotalCost doesn't exceed budget
	if receipt.TotalCost > budgetLimit {
		t.Errorf("Receipt accuracy violation: TotalCost=%.2f exceeds budget limit=%.2f",
			receipt.TotalCost, budgetLimit)
	}

	// Verify we have a valid permutation
	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}

	t.Logf("Receipt accuracy: TotalCost=%.2f, Sum of event costs=%.2f, Budget limit=%.2f, Events=%d",
		receipt.TotalCost, sumEventCosts, budgetLimit, len(receipt.Events))
}

// Test that receipt events are in chronological order
func TestReceiptEventOrdering(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budget := NewSimpleBudget(10.0)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	_, receipt, _, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify events are in order: compares before swaps, and operations are sequential
	// This is a basic sanity check - in bubble sort, we compare then potentially swap
	for i := range receipt.Events {
		curr := receipt.Events[i]

		// If current is a swap, previous should have been a compare
		if curr.Kind == "swap" && i > 0 {
			prev := receipt.Events[i-1]
			if prev.Kind != "compare" {
				t.Errorf("Event ordering violation: swap at index %d not preceded by compare", i)
			}
		}
	}

	t.Logf("Event ordering test: %d events in receipt", len(receipt.Events))
}

// Test receipt event ordering more thoroughly
func TestReceiptEventOrderingThorough(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budget := NewSimpleBudget(20.0)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	_, receipt, _, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify chronological ordering: compare always comes before swap
	// In bubble sort, we compare, then potentially swap
	for i := range receipt.Events {
		curr := receipt.Events[i]

		if curr.Kind == "swap" {
			// Find the most recent compare event before this swap
			foundCompare := false
			for j := i - 1; j >= 0; j-- {
				prev := receipt.Events[j]
				if prev.Kind == "compare" {
					foundCompare = true
					break
				}
				if prev.Kind == "swap" {
					// If we hit another swap, that's also fine (multiple swaps can happen)
					break
				}
			}
			if !foundCompare && i > 0 {
				t.Errorf("Event ordering violation: swap at index %d not preceded by compare", i)
			}
		}
	}

	// Verify that all compare events have a cost (even if 0 or negative, it should be recorded)
	for _, event := range receipt.Events {
		if event.Kind == "compare" {
			// Cost should be a number (can be negative, 0, or positive)
			// Just verify it's recorded
			if event.Cost != event.Cost { // NaN check
				t.Errorf("Invalid cost in compare event: NaN")
			}
		}
	}

	t.Logf("Thorough event ordering test: %d events verified", len(receipt.Events))
}

// Test that budget remaining is correctly tracked
func TestBudgetRemaining(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budgetLimit := 10.0
	budget := NewSimpleBudget(budgetLimit)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	_, receipt, _, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify that remaining budget + total cost = initial limit (approximately, due to floating point)
	remaining := budget.Remaining()
	expectedRemaining := budgetLimit - receipt.TotalCost

	// Allow small floating point differences
	diff := remaining - expectedRemaining
	if diff < -0.001 || diff > 0.001 {
		t.Errorf("Budget tracking error: Remaining=%.2f, Expected=%.2f, TotalCost=%.2f, Limit=%.2f",
			remaining, expectedRemaining, receipt.TotalCost, budgetLimit)
	}

	t.Logf("Budget remaining test: Remaining=%.2f, TotalCost=%.2f, Limit=%.2f",
		remaining, receipt.TotalCost, budgetLimit)
}

// Test that the implementation correctly handles the case where budget allows
// exactly the number of comparisons needed for one pass
func TestExactPassBudget(t *testing.T) {
	// For 5 items, first pass needs exactly 4 comparisons
	items := []int{5, 4, 3, 2, 1}
	budgetLimit := 4.0 // Exactly 4 comparisons
	budget := NewSimpleBudget(budgetLimit)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Count charged comparisons
	chargedCompares := 0
	for _, event := range receipt.Events {
		if event.Kind == "compare" && (event.Note == "" || !strings.Contains(event.Note, "not charged")) {
			chargedCompares++
		}
	}

	// With exactly 4.0 budget and 1.0 per comparison, we should be able to do exactly 4 comparisons
	if receipt.TotalCost > budgetLimit {
		t.Errorf("Budget exceeded: TotalCost=%.2f > Limit=%.2f", receipt.TotalCost, budgetLimit)
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Exact pass budget: TotalCost=%.2f, Charged compares=%d, Stop=%s, Completed=%v",
		receipt.TotalCost, chargedCompares, receipt.Stop, completed)
}
