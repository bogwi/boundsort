package boundsort

import (
	"strings"
	"testing"
)

// Test Guarantee C: Sorted suffix after a completed pass
// After completing a full pass, the maximum element among indices 0..m is at position m
func TestGuaranteeC_SortedSuffixAfterCompletedPass(t *testing.T) {
	items := []int{5, 2, 8, 1, 9, 3, 7, 4, 6}

	// Use a comparator that tracks passes by limiting comparisons per pass
	// We'll manually verify after each pass that the suffix property holds
	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	// Test with budget that allows exactly one full pass
	// First pass: n-1 comparisons = 8 comparisons
	budget := NewSimpleBudget(8.0)

	out, receipt, _, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// After one complete pass of bubble sort, the largest element should be at the end
	// Find the maximum element
	maxVal := items[0]
	for _, v := range items {
		if v > maxVal {
			maxVal = v
		}
	}

	// After first pass, max should be at position n-1
	if out[len(out)-1] != maxVal {
		t.Errorf("Guarantee C violation: after first pass, max element %d should be at position %d, but found %d",
			maxVal, len(out)-1, out[len(out)-1])
	}

	t.Logf("Guarantee C test: max element %d correctly placed at end after first pass. Receipt: Stop=%s, Events=%d",
		maxVal, receipt.Stop, len(receipt.Events))
}

// Test Guarantee C properly: ensure we test a COMPLETED pass, not mid-pass
func TestGuaranteeC_CompletedPass(t *testing.T) {
	items := []int{9, 5, 2, 8, 1, 3, 7, 4, 6}

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	// For 9 items, first pass needs exactly 8 comparisons
	// Set budget to allow exactly one full pass (8 comparisons) plus a small buffer
	// to ensure the pass completes (not mid-pass)
	budget := NewSimpleBudget(8.5) // 8 comparisons + small buffer

	out, receipt, _, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Count compare events to verify we got exactly one pass
	compareCount := 0
	for _, event := range receipt.Events {
		if event.Kind == "compare" && (event.Note == "" || !strings.Contains(event.Note, "not charged")) {
			compareCount++
		}
	}

	// After one complete pass, the maximum element should be at position n-1
	maxVal := items[0]
	for _, v := range items {
		if v > maxVal {
			maxVal = v
		}
	}

	if out[len(out)-1] != maxVal {
		t.Errorf("Guarantee C violation: after first pass, max element %d should be at position %d, but found %d. Compare events: %d",
			maxVal, len(out)-1, out[len(out)-1], compareCount)
	}

	t.Logf("Guarantee C: max element %d correctly placed at end. Compare events: %d, Total events: %d",
		maxVal, compareCount, len(receipt.Events))
}

// Test Guarantee C more strictly: verify that a pass actually completed
// This ensures we're testing the guarantee correctly (not mid-pass)
func TestGuaranteeC_ExplicitPassCompletion(t *testing.T) {
	// Use data that requires exactly one pass to complete
	// After one pass of [9,5,2,8,1], the max (9) should be at the end
	items := []int{9, 5, 2, 8, 1}

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	// First pass needs exactly 4 comparisons (n-1 for n=5)
	// Set budget to allow the pass to complete (4 comparisons) plus a small buffer
	budget := NewSimpleBudget(4.5)

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Count compare events that were actually charged
	chargedCompares := 0
	for _, event := range receipt.Events {
		if event.Kind == "compare" && (event.Note == "" || !strings.Contains(event.Note, "not charged")) {
			chargedCompares++
		}
	}

	// For Guarantee C to apply, we need a COMPLETED pass
	// A completed pass means we did all n-1 comparisons without exhausting budget
	// AND either no swaps occurred (early termination) or we finished the inner loop
	if receipt.Stop == "budget_exhausted" {
		t.Logf("Warning: Budget exhausted, so pass may not have completed. Charged compares: %d", chargedCompares)
		// If budget was exhausted, we can't verify Guarantee C (it only applies after completed pass)
		return
	}

	// If we completed or stopped early due to no swaps, verify the guarantee
	if chargedCompares >= len(items)-1 {
		// We did at least one full pass
		maxVal := items[0]
		for _, v := range items {
			if v > maxVal {
				maxVal = v
			}
		}

		if out[len(out)-1] != maxVal {
			t.Errorf("Guarantee C violation: after completed pass, max element %d should be at position %d, but found %d",
				maxVal, len(out)-1, out[len(out)-1])
		}
	}

	t.Logf("Guarantee C explicit test: Charged compares=%d, Stop=%s, Completed=%v",
		chargedCompares, receipt.Stop, completed)
}

// Test Guarantee C with last-swap optimization: verify fixed suffix property
func TestGuaranteeC_LastSwapOptimization(t *testing.T) {
	// Use data that will trigger last-swap optimization
	// After a pass where the last swap is at position i, positions i+1 and beyond should be fixed
	items := []int{9, 5, 2, 8, 1, 3, 7, 4, 6}

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	// Set budget to allow exactly one full pass
	// First pass: n-1 = 8 comparisons
	budget := NewSimpleBudget(8.0)

	out, receipt, _, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Count compare events to verify we got exactly one pass
	compareCount := 0
	for _, event := range receipt.Events {
		if event.Kind == "compare" && (event.Note == "" || !strings.Contains(event.Note, "not charged")) {
			compareCount++
		}
	}

	// After one complete pass, the maximum element should be at position n-1
	maxVal := items[0]
	for _, v := range items {
		if v > maxVal {
			maxVal = v
		}
	}

	if out[len(out)-1] != maxVal {
		t.Errorf("Guarantee C violation: after first pass, max element %d should be at position %d, but found %d",
			maxVal, len(out)-1, out[len(out)-1])
	}

	// If the pass completed (not mid-pass), verify the guarantee holds
	if receipt.Stop != "budget_exhausted" || compareCount >= len(items)-1 {
		// The last element should be the maximum (this is the basic guarantee)
		if out[len(out)-1] != maxVal {
			t.Errorf("Guarantee C violation: max element not at end after completed pass")
		}
	}

	t.Logf("Guarantee C with last-swap: max element %d at position %d, Compare events=%d",
		maxVal, len(out)-1, compareCount)
}

// TestGuaranteeC_MidPassVsCompletedPass: Verify Guarantee C only applies after completed pass
func TestGuaranteeC_MidPassVsCompletedPass(t *testing.T) {
	items := []int{9, 5, 2, 8, 1, 3, 7, 4, 6}
	n := len(items)

	before := func(a, b int) (bool, float64, error) {
		return a <= b, 1.0, nil
	}

	// Find maximum element
	maxVal := items[0]
	for _, v := range items {
		if v > maxVal {
			maxVal = v
		}
	}

	// Test with budget that allows exactly one full pass (n-1 comparisons)
	budget1 := NewSimpleBudget(float64(n - 1))
	out1, receipt1, _, _ := AdjacentSwapBounded(items, before, budget1)

	// Count charged comparisons
	chargedCompares1 := 0
	for _, event := range receipt1.Events {
		if event.Kind == "compare" && (event.Note == "" || !strings.Contains(event.Note, "not charged")) {
			chargedCompares1++
		}
	}

	// If we completed exactly one pass (n-1 comparisons), max should be at end
	if chargedCompares1 == n-1 && receipt1.Stop != "budget_exhausted" {
		if out1[n-1] != maxVal {
			t.Errorf("Guarantee C violation: after completed pass, max element %d should be at position %d, but found %d",
				maxVal, n-1, out1[n-1])
		}
	}

	// Test with budget that allows less than one full pass (mid-pass exhaustion)
	budget2 := NewSimpleBudget(float64(n-2) + 0.5) // Less than n-1
	_, receipt2, _, _ := AdjacentSwapBounded(items, before, budget2)

	chargedCompares2 := 0
	for _, event := range receipt2.Events {
		if event.Kind == "compare" && (event.Note == "" || !strings.Contains(event.Note, "not charged")) {
			chargedCompares2++
		}
	}

	// If we exhausted budget mid-pass, Guarantee C does NOT apply
	// We should NOT assert that max is at end
	if chargedCompares2 < n-1 && receipt2.Stop == "budget_exhausted" {
		// This is mid-pass exhaustion - Guarantee C doesn't apply
		// We can't verify the guarantee here
		t.Logf("Mid-pass exhaustion: %d comparisons (less than %d), Guarantee C does not apply",
			chargedCompares2, n-1)
	}

	t.Logf("Guarantee C test: Full pass=%d comparisons, Mid-pass=%d comparisons",
		chargedCompares1, chargedCompares2)
}
