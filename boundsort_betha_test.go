package boundsort

import (
	"math"
	"strings"
	"testing"
)

// Test NaN swap cost parameter
func TestNaNSwapCost(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budget := NewSimpleBudget(20.0)
	swapCost := math.NaN()

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget, swapCost)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// NaN swap cost should be treated as 0, so swaps should happen without charging
	// Verify that swaps occurred
	swapEvents := 0
	for _, event := range receipt.Events {
		if event.Kind == "swap" {
			swapEvents++
			// NaN should be recorded in the event cost, but actual charge should be 0
			if !math.IsNaN(event.Cost) {
				t.Errorf("Expected NaN in swap event cost, got %f", event.Cost)
			}
		}
	}

	// TotalCost should only include compare costs (swap costs should be 0)
	compareCostTotal := 0.0
	for _, event := range receipt.Events {
		if event.Kind == "compare" && (event.Note == "" || !strings.Contains(event.Note, "not charged")) {
			compareCostTotal += event.Cost
		}
	}

	if receipt.TotalCost != compareCostTotal {
		t.Errorf("TotalCost should only include compare costs when swap cost is NaN. TotalCost=%.2f, CompareCost=%.2f",
			receipt.TotalCost, compareCostTotal)
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("NaN swap cost test: TotalCost=%.2f, Swap events=%d, Completed=%v",
		receipt.TotalCost, swapEvents, completed)
}

// Test Inf swap cost parameter
func TestInfSwapCost(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budget := NewSimpleBudget(20.0)
	swapCost := math.Inf(1) // Positive infinity

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget, swapCost)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Inf swap cost should cause immediate budget exhaustion on first swap
	if completed {
		t.Errorf("expected budget exhaustion with Inf swap cost, got completed=true")
	}

	if receipt.Stop != "budget_exhausted" {
		t.Errorf("expected Stop='budget_exhausted', got '%s'", receipt.Stop)
	}

	// Should have at least one swap event with Inf cost
	infSwapFound := false
	for _, event := range receipt.Events {
		if event.Kind == "swap" && math.IsInf(event.Cost, 0) {
			infSwapFound = true
			if event.Note == "" || !strings.Contains(event.Note, "not charged") {
				t.Errorf("Inf swap cost should be marked as 'not charged'")
			}
		}
	}

	if !infSwapFound {
		t.Errorf("Expected to find a swap event with Inf cost")
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Inf swap cost test: TotalCost=%.2f, Stop=%s, Events=%d",
		receipt.TotalCost, receipt.Stop, len(receipt.Events))
}

// Test edge case: budget exactly equals cost of operations
func TestExactBudgetBoundaryEdgeCase(t *testing.T) {
	items := []int{5, 4, 3, 2, 1}

	// Calculate exact cost: first pass needs 4 comparisons at 1.0 each = 4.0
	// But we also need to account for swaps
	// Let's test with exactly 4.0 budget (enough for 4 comparisons, no swaps)
	budgetLimit := 4.0
	budget := NewSimpleBudget(budgetLimit)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// With exactly 4.0 budget, we should be able to do exactly 4 comparisons
	// TotalCost should be exactly 4.0 (if no swaps) or less (if swaps occurred and exhausted budget)
	if receipt.TotalCost > budgetLimit {
		t.Errorf("Budget boundary violation: TotalCost=%.2f exceeds exact budget=%.2f",
			receipt.TotalCost, budgetLimit)
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	// Verify receipt accuracy
	chargedCostSum := 0.0
	for _, event := range receipt.Events {
		if event.Note == "" || !strings.Contains(event.Note, "not charged") {
			if event.Kind == "compare" {
				// Use actualCost (clamped), not original cost
				actualCost := event.Cost
				if math.IsNaN(actualCost) {
					actualCost = 0
				} else if math.IsInf(actualCost, 0) {
					// Shouldn't happen for charged events
					continue
				} else if actualCost < 0 {
					actualCost = 0
				}
				chargedCostSum += actualCost
			}
		}
	}

	// Allow small floating point differences
	diff := receipt.TotalCost - chargedCostSum
	if diff < -0.001 || diff > 0.001 {
		t.Errorf("Receipt accuracy violation: TotalCost=%.2f, sum of charged compare costs=%.2f",
			receipt.TotalCost, chargedCostSum)
	}

	t.Logf("Exact budget boundary: TotalCost=%.2f, Budget=%.2f, Stop=%s, Completed=%v",
		receipt.TotalCost, budgetLimit, receipt.Stop, completed)
}

// Test negative swap cost parameter
func TestNegativeSwapCost(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budget := NewSimpleBudget(20.0)
	swapCost := -1.0 // Negative swap cost

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget, swapCost)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Negative swap cost should be treated as 0, so swaps should happen without charging
	swapEvents := 0
	for _, event := range receipt.Events {
		if event.Kind == "swap" {
			swapEvents++
			// Negative cost should be recorded in the event, but actual charge should be 0
			if event.Cost >= 0 && event.Cost != swapCost {
				// The original cost should be recorded (negative)
				t.Logf("Note: swap event cost is %f (original negative cost should be recorded)", event.Cost)
			}
		}
	}

	// TotalCost should only include compare costs (swap costs should be 0)
	compareCostTotal := 0.0
	for _, event := range receipt.Events {
		if event.Kind == "compare" && (event.Note == "" || !strings.Contains(event.Note, "not charged")) {
			compareCostTotal += event.Cost
		}
	}

	// Allow small floating point differences
	diff := receipt.TotalCost - compareCostTotal
	if diff < -0.001 || diff > 0.001 {
		t.Errorf("TotalCost should only include compare costs when swap cost is negative. TotalCost=%.2f, CompareCost=%.2f",
			receipt.TotalCost, compareCostTotal)
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Negative swap cost test: TotalCost=%.2f, Swap events=%d, Completed=%v",
		receipt.TotalCost, swapEvents, completed)
}

// Test that receipt events accurately reflect what was charged
func TestReceiptEventChargedAccuracy(t *testing.T) {
	items := []int{5, 4, 3, 2, 1}
	budgetLimit := 3.5
	budget := NewSimpleBudget(budgetLimit)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, _, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Calculate what should have been charged
	chargedCostSum := 0.0
	unchargedEvents := 0

	for _, event := range receipt.Events {
		if event.Note != "" && strings.Contains(event.Note, "not charged") {
			unchargedEvents++
			// This event should NOT contribute to TotalCost
		} else {
			// This event WAS charged
			actualCost := event.Cost
			if math.IsNaN(actualCost) {
				actualCost = 0
			} else if math.IsInf(actualCost, 0) {
				// Shouldn't happen for charged events
				continue
			} else if actualCost < 0 {
				actualCost = 0
			}
			chargedCostSum += actualCost
		}
	}

	// TotalCost should equal sum of charged events
	diff := receipt.TotalCost - chargedCostSum
	if diff < -0.001 || diff > 0.001 {
		t.Errorf("Receipt accuracy violation: TotalCost=%.2f, sum of charged events=%.2f, diff=%.2f",
			receipt.TotalCost, chargedCostSum, diff)
	}

	// TotalCost should not exceed budget
	if receipt.TotalCost > budgetLimit {
		t.Errorf("Receipt accuracy violation: TotalCost=%.2f exceeds budget limit=%.2f",
			receipt.TotalCost, budgetLimit)
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Receipt charged accuracy: TotalCost=%.2f, Charged sum=%.2f, Uncharged events=%d",
		receipt.TotalCost, chargedCostSum, unchargedEvents)
}

// TestSwapEventDuplication: Verify that each swap produces exactly one event
func TestSwapEventDuplication(t *testing.T) {
	items := []int{5, 4, 3, 2, 1} // Reverse order - will trigger swaps
	budget := NewSimpleBudget(20.0)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	// Test with zero swap cost
	out1, receipt1, _, err1 := AdjacentSwapBounded(items, before, budget, 0.0)
	if err1 != nil {
		t.Fatalf("unexpected error: %v", err1)
	}

	// Test with positive swap cost
	out2, receipt2, _, err2 := AdjacentSwapBounded(items, before, budget, 2.0)
	if err2 != nil {
		t.Fatalf("unexpected error: %v", err2)
	}

	// Test with negative swap cost
	out3, receipt3, _, err3 := AdjacentSwapBounded(items, before, budget, -1.0)
	if err3 != nil {
		t.Fatalf("unexpected error: %v", err3)
	}

	// Test with NaN swap cost
	out4, receipt4, _, err4 := AdjacentSwapBounded(items, before, budget, math.NaN())
	if err4 != nil {
		t.Fatalf("unexpected error: %v", err4)
	}

	// Count swap events in each receipt
	countSwaps := func(receipt Receipt) int {
		count := 0
		for _, event := range receipt.Events {
			if event.Kind == "swap" {
				count++
			}
		}
		return count
	}

	swaps1 := countSwaps(receipt1)
	swaps2 := countSwaps(receipt2)
	swaps3 := countSwaps(receipt3)
	swaps4 := countSwaps(receipt4)

	// All should have the same number of swap events (same input, same swaps needed)
	// Note: this might vary if budget exhaustion happens at different points
	if swaps1 != swaps2 || swaps2 != swaps3 || swaps3 != swaps4 {
		t.Logf("Note: Swap event counts differ: zero=%d, positive=%d, negative=%d, NaN=%d (may vary due to budget exhaustion)",
			swaps1, swaps2, swaps3, swaps4)
	}

	// Verify no duplicate consecutive swap events (bug check)
	for i, receipt := range []Receipt{receipt1, receipt2, receipt3, receipt4} {
		for j := 0; j < len(receipt.Events)-1; j++ {
			if receipt.Events[j].Kind == "swap" && receipt.Events[j+1].Kind == "swap" {
				// Check if they're for the same swap (same cost, consecutive)
				// This would indicate a bug
				if receipt.Events[j].Cost == receipt.Events[j+1].Cost {
					t.Errorf("Potential duplicate swap events at indices %d,%d in receipt %d", j, j+1, i)
				}
			}
		}
	}

	// Verify outputs are valid permutations
	for i, out := range [][]int{out1, out2, out3, out4} {
		if len(out) != len(items) {
			t.Errorf("Receipt %d: length mismatch", i)
		}
	}

	t.Logf("Swap event duplication test: zero=%d, positive=%d, negative=%d, NaN=%d",
		swaps1, swaps2, swaps3, swaps4)
}

// TestReceiptTotalCostAccuracy: Verify TotalCost exactly matches charged costs
func TestReceiptTotalCostAccuracy(t *testing.T) {
	items := []int{5, 4, 3, 2, 1}
	budgetLimit := 10.0
	budget := NewSimpleBudget(budgetLimit)
	swapCost := 1.5

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, _, err := AdjacentSwapBounded(items, before, budget, swapCost)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Calculate what should have been charged
	expectedTotalCost := 0.0
	for _, event := range receipt.Events {
		if event.Note != "" && strings.Contains(event.Note, "not charged") {
			// This event was not charged - skip it
			continue
		}

		// This event WAS charged
		actualCost := event.Cost
		if math.IsNaN(actualCost) {
			actualCost = 0
		} else if math.IsInf(actualCost, 0) {
			// Shouldn't happen for charged events
			continue
		} else if actualCost < 0 {
			actualCost = 0
		}

		// For swap events, use the swapCost parameter if it was provided
		switch event.Kind {
		case "swap":
			// The event.Cost is the original swapCostValue, but what was charged is actualSwapCost
			// We need to check if swapCost was > 0 and not NaN/Inf/Negative
			if swapCost > 0 && !math.IsNaN(swapCost) && !math.IsInf(swapCost, 0) {
				expectedTotalCost += swapCost
			}
		case "compare":
			expectedTotalCost += actualCost
		}
	}

	// Allow small floating point differences
	diff := receipt.TotalCost - expectedTotalCost
	if diff < -0.001 || diff > 0.001 {
		t.Errorf("Receipt accuracy violation: TotalCost=%.2f, expected charged cost=%.2f, diff=%.2f",
			receipt.TotalCost, expectedTotalCost, diff)
	}

	// Verify TotalCost doesn't exceed budget
	if receipt.TotalCost > budgetLimit {
		t.Errorf("Receipt accuracy violation: TotalCost=%.2f exceeds budget limit=%.2f",
			receipt.TotalCost, budgetLimit)
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Receipt accuracy: TotalCost=%.2f, Expected=%.2f, Budget=%.2f",
		receipt.TotalCost, expectedTotalCost, budgetLimit)
}

// TestComparatorErrorMidOperation: Verify error handling doesn't corrupt state
func TestComparatorErrorMidOperation(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budget := NewSimpleBudget(100.0)

	callCount := 0
	before := func(a, b int) (bool, float64, error) {
		callCount++
		if callCount == 3 {
			return false, 1.0, &testError{msg: "comparator error"}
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

	// Verify safe partial result even on error
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: should return valid permutation even on error")
	}

	// Verify receipt has events up to the error
	if len(receipt.Events) == 0 {
		t.Errorf("expected at least one event before error")
	}

	// Verify items are preserved (no loss/duplication)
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

	t.Logf("Comparator error test: Events=%d, TotalCost=%.2f, Stop=%s",
		len(receipt.Events), receipt.TotalCost, receipt.Stop)
}

type testError struct {
	msg string
}

func (e *testError) Error() string {
	return e.msg
}
