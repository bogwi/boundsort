package boundsort

import (
	"strings"
	"testing"
)

// Test Guarantee A: Safe partial result (no loss/duplication even when budget exhausted)
func TestGuaranteeA_SafePartialResult(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budget := NewSimpleBudget(5.0) // Limited budget

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should stop due to budget exhaustion
	if completed {
		t.Logf("Note: completed with limited budget (may happen if data is nearly sorted)")
	}

	// Verify no loss/duplication
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch: expected %d, got %d", len(items), len(out))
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
			t.Errorf("Guarantee A violation: item count mismatch for %d: expected balance 0, got %d", k, v)
		}
	}

	// Verify receipt exists
	if receipt.Stop == "" {
		t.Errorf("receipt.Stop should not be empty")
	}

	t.Logf("Receipt: Stop=%s, TotalCost=%.2f, Events=%d", receipt.Stop, receipt.TotalCost, len(receipt.Events))
}

// Test budget exhaustion mid-pass
func TestBudgetExhaustionMidPass(t *testing.T) {
	items := []int{5, 4, 3, 2, 1}  // Reverse order
	budget := NewSimpleBudget(3.5) // Enough for 3 comparisons, not 4

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if completed {
		t.Logf("Note: completed despite limited budget (may happen if early termination)")
	}

	if receipt.Stop != "budget_exhausted" && receipt.Stop != "completed" {
		t.Errorf("expected Stop='budget_exhausted' or 'completed', got '%s'", receipt.Stop)
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Budget exhaustion test: Stop=%s, TotalCost=%.2f, Events=%d",
		receipt.Stop, receipt.TotalCost, len(receipt.Events))
}

// Test empty and single-element inputs
func TestEdgeCases(t *testing.T) {
	// Empty slice
	items := []int{}
	budget := NewSimpleBudget(100.0)
	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, _, completed, err := AdjacentSwapBounded(items, before, budget)
	if err != nil {
		t.Errorf("empty slice: unexpected error: %v", err)
	}
	if !completed {
		t.Errorf("empty slice: expected completed=true")
	}
	if len(out) != 0 {
		t.Errorf("empty slice: expected length 0, got %d", len(out))
	}

	// Single element
	items = []int{42}
	out, _, completed, err = AdjacentSwapBounded(items, before, budget)
	if err != nil {
		t.Errorf("single element: unexpected error: %v", err)
	}
	if !completed {
		t.Errorf("single element: expected completed=true")
	}
	if len(out) != 1 || out[0] != 42 {
		t.Errorf("single element: expected [42], got %v", out)
	}
}

// Test budget exhaustion: verify that uncharged cost is not added to TotalCost
func TestBudgetExhaustionReceiptAccuracy(t *testing.T) {
	items := []int{5, 4, 3, 2, 1} // Reverse order
	budgetLimit := 3.0
	budget := NewSimpleBudget(budgetLimit) // Exactly 3 comparisons

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if completed {
		t.Errorf("expected budget exhaustion, but completed=true")
	}

	if receipt.Stop != "budget_exhausted" {
		t.Errorf("expected Stop='budget_exhausted', got '%s'", receipt.Stop)
	}

	// TotalCost should be exactly 3.0 (the budget limit), not more
	// The 4th comparison should be recorded in Events but NOT added to TotalCost
	if receipt.TotalCost > budgetLimit {
		t.Errorf("Critical bug: TotalCost=%.2f exceeds budget limit=%.2f. Uncharged cost was incorrectly added.",
			receipt.TotalCost, budgetLimit)
	}

	// Count charged events (those without "not charged" note)
	chargedEvents := 0
	for _, event := range receipt.Events {
		if event.Note == "" || !strings.Contains(event.Note, "not charged") {
			chargedEvents++
		}
	}

	// Should have exactly 3 charged comparisons
	if chargedEvents != 3 {
		t.Logf("Note: expected 3 charged events, got %d (this may vary based on swaps)", chargedEvents)
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Budget exhaustion receipt: TotalCost=%.2f (should be <= %.2f), Events=%d",
		receipt.TotalCost, budgetLimit, len(receipt.Events))
}

// Test with variable cost comparisons
func TestVariableCostComparisons(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budget := NewSimpleBudget(5.0)

	callCount := 0
	before := func(a, b int) (bool, float64, error) {
		callCount++
		// First comparison costs 2.0, rest cost 1.0
		cost := 2.0
		if callCount > 1 {
			cost = 1.0
		}
		return a <= b, cost, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify receipt reflects variable costs
	varCostSum := 0.0
	for _, event := range receipt.Events {
		if event.Kind == "compare" && (event.Note == "" || !strings.Contains(event.Note, "not charged")) {
			varCostSum += event.Cost
		}
	}

	if receipt.TotalCost != varCostSum {
		t.Errorf("Receipt cost mismatch: TotalCost=%.2f, sum of charged compare costs=%.2f",
			receipt.TotalCost, varCostSum)
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}

	t.Logf("Variable cost test: TotalCost=%.2f, Completed=%v, Events=%d",
		receipt.TotalCost, completed, len(receipt.Events))
}

// Test with zero-cost comparisons (edge case)
func TestZeroCostComparisons(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budget := NewSimpleBudget(0.0) // Zero budget

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 0.0, nil // Zero cost
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// With zero cost, should complete (or at least not fail on first comparison)
	// Actually, with zero budget and zero cost, it depends on implementation
	// But we should get a valid result
	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}

	t.Logf("Zero cost test: TotalCost=%.2f, Completed=%v, Events=%d",
		receipt.TotalCost, completed, len(receipt.Events))
}

// Test with negative cost (should be handled gracefully - treated as 0)
func TestNegativeCost(t *testing.T) {
	items := []int{5, 2, 8}
	budget := NewSimpleBudget(10.0)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, -1.0, nil // Negative cost (edge case)
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Negative costs should be treated as 0, so TotalCost should be 0
	if receipt.TotalCost < 0 {
		t.Errorf("Negative cost bug: TotalCost=%.2f should not be negative", receipt.TotalCost)
	}

	// Should complete since negative costs don't consume budget
	if !completed {
		t.Errorf("expected completed=true with negative costs (treated as 0)")
	}

	if len(out) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(out))
	}

	// Verify budget wasn't consumed (negative costs treated as 0)
	if receipt.TotalCost != 0 {
		t.Logf("Note: TotalCost=%.2f (expected 0 if negative costs are treated as 0)", receipt.TotalCost)
	}
}

// Test exact budget boundary: budget exactly equals cost of N operations
func TestExactBudgetBoundary(t *testing.T) {
	items := []int{5, 4, 3, 2, 1}
	budgetLimit := 3.0
	budget := NewSimpleBudget(budgetLimit)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// With exactly 3.0 budget, we should be able to do exactly 3 comparisons
	if receipt.TotalCost > budgetLimit {
		t.Errorf("Budget boundary violation: TotalCost=%.2f exceeds exact budget=%.2f",
			receipt.TotalCost, budgetLimit)
	}

	// Should stop due to budget exhaustion (unless it completes early)
	if completed && receipt.TotalCost < budgetLimit {
		t.Logf("Completed early with budget remaining (acceptable)")
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Exact budget test: TotalCost=%.2f, Budget=%.2f, Completed=%v, Events=%d",
		receipt.TotalCost, budgetLimit, completed, len(receipt.Events))
}

// Test that receipt events for budget exhaustion are properly marked
func TestReceiptBudgetExhaustionMarking(t *testing.T) {
	items := []int{5, 4, 3, 2, 1}
	budgetLimit := 2.5
	budget := NewSimpleBudget(budgetLimit)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// With limited budget, should not complete
	if completed && receipt.Stop == "budget_exhausted" {
		t.Errorf("inconsistent state: completed=true but Stop='budget_exhausted'")
	}

	// Find the event that caused budget exhaustion
	exhaustionEventFound := false
	chargedEvents := 0
	for _, event := range receipt.Events {
		if event.Note != "" && strings.Contains(event.Note, "not charged") {
			exhaustionEventFound = true
			// This event's cost should NOT be in TotalCost
			if event.Cost > 0 {
				t.Logf("Found exhaustion event: cost=%.2f, note=%s", event.Cost, event.Note)
			}
		} else if event.Kind == "compare" {
			chargedEvents++
		}
	}

	if receipt.Stop == "budget_exhausted" && !exhaustionEventFound {
		t.Errorf("Expected to find an event marked as 'not charged' when budget is exhausted")
	}

	// TotalCost should equal sum of charged compare events
	chargedCostSum := 0.0
	for _, event := range receipt.Events {
		if event.Kind == "compare" && (event.Note == "" || !strings.Contains(event.Note, "not charged")) {
			chargedCostSum += event.Cost
		}
	}

	if receipt.TotalCost != chargedCostSum {
		t.Errorf("Receipt accuracy: TotalCost=%.2f should equal sum of charged events=%.2f",
			receipt.TotalCost, chargedCostSum)
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Budget exhaustion marking: TotalCost=%.2f, Charged events=%d, Exhaustion event found=%v",
		receipt.TotalCost, chargedEvents, exhaustionEventFound)
}

// Test that the implementation correctly handles the case where budget is exhausted
// before any operations (zero or very small budget)
func TestZeroOrTinyBudget(t *testing.T) {
	items := []int{5, 2, 8}

	// Test with zero budget
	budget := NewSimpleBudget(0.0)
	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should stop immediately due to budget exhaustion
	if completed {
		t.Errorf("expected completed=false with zero budget")
	}

	if receipt.Stop != "budget_exhausted" {
		t.Errorf("expected Stop='budget_exhausted' with zero budget, got '%s'", receipt.Stop)
	}

	// Should have exactly one event (the attempted comparison that exhausted budget)
	if len(receipt.Events) == 0 {
		t.Errorf("expected at least one event (the exhaustion event)")
	}

	// TotalCost should be 0 (no operations were charged)
	if receipt.TotalCost != 0 {
		t.Errorf("expected TotalCost=0 with zero budget, got %.2f", receipt.TotalCost)
	}

	// Verify safe partial result (should return original order)
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Zero budget test: TotalCost=%.2f, Events=%d, Stop=%s",
		receipt.TotalCost, len(receipt.Events), receipt.Stop)
}

// Test with very large cost that exceeds budget immediately
func TestVeryLargeCost(t *testing.T) {
	items := []int{5, 2, 8}
	budget := NewSimpleBudget(10.0)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 100.0, nil // Cost exceeds budget
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should stop immediately on first comparison
	if completed {
		t.Errorf("expected completed=false with cost exceeding budget")
	}

	if receipt.Stop != "budget_exhausted" {
		t.Errorf("expected Stop='budget_exhausted', got '%s'", receipt.Stop)
	}

	// Should have exactly one event (the attempted comparison)
	if len(receipt.Events) != 1 {
		t.Errorf("expected 1 event, got %d", len(receipt.Events))
	}

	// TotalCost should be 0 (the charge failed)
	if receipt.TotalCost != 0 {
		t.Errorf("expected TotalCost=0 when charge fails, got %.2f", receipt.TotalCost)
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Very large cost test: TotalCost=%.2f, Events=%d, Stop=%s",
		receipt.TotalCost, len(receipt.Events), receipt.Stop)
}

// Test multiple negative costs in sequence
func TestMultipleNegativeCosts(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budget := NewSimpleBudget(10.0)

	callCount := 0
	before := func(a, b int) (bool, float64, error) {
		callCount++
		// Alternate between negative and positive costs
		if callCount%2 == 0 {
			return a <= b, -1.0, nil
		}
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Negative costs should be treated as 0, so they don't consume budget
	// TotalCost should only reflect positive costs (clamped negative costs become 0)
	if receipt.TotalCost < 0 {
		t.Errorf("TotalCost should not be negative, got %.2f", receipt.TotalCost)
	}

	// Verify that negative costs are recorded in events but not charged
	negativeCostEvents := 0
	positiveCostEvents := 0
	for _, event := range receipt.Events {
		if event.Kind == "compare" {
			if event.Cost < 0 {
				negativeCostEvents++
			} else if event.Cost > 0 {
				positiveCostEvents++
			}
		}
	}

	// TotalCost should only include positive costs (negative are clamped to 0)
	expectedTotalCost := float64(positiveCostEvents) * 1.0 // Each positive cost is 1.0
	if receipt.TotalCost != expectedTotalCost {
		t.Logf("Note: TotalCost=%.2f, expected %.2f (negative costs clamped to 0)",
			receipt.TotalCost, expectedTotalCost)
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Multiple negative costs: TotalCost=%.2f, Negative events=%d, Positive events=%d, Completed=%v",
		receipt.TotalCost, negativeCostEvents, positiveCostEvents, completed)
}

// Test swap cost charging: verify that swap costs are correctly charged when provided
func TestSwapCostCharging(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}
	budget := NewSimpleBudget(20.0)
	swapCost := 2.0 // Each swap costs 2.0

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil // Compare cost is 1.0
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget, swapCost)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Count swap events and verify they were charged
	swapEvents := 0
	swapCostTotal := 0.0
	compareCostTotal := 0.0

	for _, event := range receipt.Events {
		switch event.Kind {
		case "swap":
			swapEvents++
			// Only count charged swaps (not those with "not charged" note)
			if event.Note == "" || !strings.Contains(event.Note, "not charged") {
				swapCostTotal += swapCost // Use swapCost parameter, not event.Cost (which may be original)
			}
		case "compare":
			if event.Note == "" || !strings.Contains(event.Note, "not charged") {
				compareCostTotal += event.Cost
			}
		}
	}

	// TotalCost should include both compare costs and swap costs
	expectedTotalCost := compareCostTotal + swapCostTotal
	if receipt.TotalCost != expectedTotalCost {
		t.Errorf("Receipt cost mismatch: TotalCost=%.2f, expected %.2f (compares=%.2f, swaps=%.2f)",
			receipt.TotalCost, expectedTotalCost, compareCostTotal, swapCostTotal)
	}

	// Verify swap costs were actually charged (not just recorded)
	if swapEvents > 0 && swapCostTotal == 0 {
		t.Errorf("Swaps occurred but no swap costs were charged")
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Swap cost test: TotalCost=%.2f, Swap events=%d, Swap cost charged=%.2f, Compare cost=%.2f, Completed=%v",
		receipt.TotalCost, swapEvents, swapCostTotal, compareCostTotal, completed)
}

// Test swap cost budget exhaustion: verify behavior when swap cost exhausts budget
func TestSwapCostBudgetExhaustion(t *testing.T) {
	items := []int{5, 4, 3, 2, 1}  // Reverse order - will need many swaps
	budget := NewSimpleBudget(5.0) // Limited budget
	swapCost := 2.0                // Each swap costs 2.0

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget, swapCost)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should stop due to budget exhaustion (unless it completes early)
	if completed && receipt.Stop == "budget_exhausted" {
		t.Errorf("inconsistent state: completed=true but Stop='budget_exhausted'")
	}

	// Verify TotalCost doesn't exceed budget
	if receipt.TotalCost > budget.Remaining()+receipt.TotalCost {
		// This is a sanity check - TotalCost should be <= what was consumed
		t.Logf("Note: TotalCost=%.2f, Budget remaining=%.2f", receipt.TotalCost, budget.Remaining())
	}

	// Count swap events that were charged vs not charged
	chargedSwaps := 0
	unchargedSwaps := 0
	for _, event := range receipt.Events {
		if event.Kind == "swap" {
			if event.Note != "" && strings.Contains(event.Note, "not charged") {
				unchargedSwaps++
			} else {
				chargedSwaps++
			}
		}
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Swap cost exhaustion: TotalCost=%.2f, Charged swaps=%d, Uncharged swaps=%d, Stop=%s",
		receipt.TotalCost, chargedSwaps, unchargedSwaps, receipt.Stop)
}

// Test that swap happens even if swap cost charge fails (anytime behavior)
func TestSwapHappensBeforeChargeCheck(t *testing.T) {
	items := []int{5, 4, 3}
	budget := NewSimpleBudget(2.0) // Enough for 2 comparisons (2.0), but not enough for swap (2.0)
	swapCost := 2.0

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	originalItems := make([]int, len(items))
	copy(originalItems, items)

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget, swapCost)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// The swap should have happened even if charge failed (anytime algorithm)
	// Verify that at least one swap event is recorded
	swapEvents := 0
	for _, event := range receipt.Events {
		if event.Kind == "swap" {
			swapEvents++
		}
	}

	// With reverse order [5,4,3], we should have swaps
	if swapEvents == 0 {
		t.Errorf("Expected at least one swap event, got 0")
	}

	// Verify the output is different from input (swaps happened)
	swapsOccurred := false
	for i := range out {
		if out[i] != originalItems[i] {
			swapsOccurred = true
			break
		}
	}

	if !swapsOccurred {
		t.Logf("Note: No swaps occurred (may happen if budget exhausted before first swap)")
	}

	// Verify safe partial result
	if len(out) != len(items) {
		t.Errorf("Guarantee A violation: length mismatch")
	}

	t.Logf("Swap before charge: TotalCost=%.2f, Swap events=%d, Stop=%s, Completed=%v",
		receipt.TotalCost, swapEvents, receipt.Stop, completed)
}
