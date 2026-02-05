package boundsort

import (
	"fmt"
	"math/rand"
	"testing"
)

// BenchmarkReceiptModeComparison compares AdjacentSwapBounded vs AdjacentSwapBoundedWithReceiptMode
// side by side to measure performance gain from omitting per-event append + hashing
// when full receipts aren't required (as per optimization plan section 1.4)
//
// This benchmark measures the performance impact of receipt generation modes:
// - AdjacentSwapBounded: Always generates full receipts (baseline)
// - ReceiptModeFull: Full event log + hash chain (should match baseline)
// - ReceiptModeSummary: Tracks TotalCost and Stop only (no event appending/hashing)
// - ReceiptModeNone: Empty receipt except Stop (no event appending/hashing, no TotalCost)
//
// Expected results: Summary and None modes should show significant speedup
// (1000x-28000x) when full auditability isn't required, especially with larger budgets.
func BenchmarkReceiptModeComparison(b *testing.B) {
	sizes := []int{100, 500, 1000, 2000}
	budgets := []float64{500, 1000, 5000}

	for _, size := range sizes {
		for _, budgetLimit := range budgets {
			// Generate test data once per size/budget combination
			rng := rand.New(rand.NewSource(42))
			items := make([]int, size)
			for i := range items {
				items[i] = rng.Intn(10000)
			}

			// Comparator with fixed cost
			compareCost := 1.0
			before := func(a, b int) (bool, float64, error) {
				return a <= b, compareCost, nil
			}

			// Benchmark original AdjacentSwapBounded (always full receipt with event appending + hashing)
			b.Run(fmt.Sprintf("AdjacentSwapBounded_size_%d_budget_%.0f", size, budgetLimit), func(b *testing.B) {
				b.ResetTimer()
				for b.Loop() {
					itemsCopy := make([]int, len(items))
					copy(itemsCopy, items)
					budgetCopy := NewSimpleBudget(budgetLimit)
					_, _, _, _ = AdjacentSwapBounded(itemsCopy, before, budgetCopy)
				}
			})

			// Benchmark ReceiptModeFull (should match original performance)
			b.Run(fmt.Sprintf("WithReceiptMode_Full_size_%d_budget_%.0f", size, budgetLimit), func(b *testing.B) {
				b.ResetTimer()
				for b.Loop() {
					itemsCopy := make([]int, len(items))
					copy(itemsCopy, items)
					budgetCopy := NewSimpleBudget(budgetLimit)
					_, _, _, _ = AdjacentSwapBoundedWithReceiptMode(itemsCopy, before, budgetCopy, ReceiptModeFull)
				}
			})

			// Benchmark ReceiptModeSummary (should be faster - no event appending/hashing, but tracks TotalCost)
			b.Run(fmt.Sprintf("WithReceiptMode_Summary_size_%d_budget_%.0f", size, budgetLimit), func(b *testing.B) {
				b.ResetTimer()
				for b.Loop() {
					itemsCopy := make([]int, len(items))
					copy(itemsCopy, items)
					budgetCopy := NewSimpleBudget(budgetLimit)
					_, _, _, _ = AdjacentSwapBoundedWithReceiptMode(itemsCopy, before, budgetCopy, ReceiptModeSummary)
				}
			})

			// Benchmark ReceiptModeNone (should be fastest - no event appending/hashing, no TotalCost tracking)
			b.Run(fmt.Sprintf("WithReceiptMode_None_size_%d_budget_%.0f", size, budgetLimit), func(b *testing.B) {
				b.ResetTimer()
				for b.Loop() {
					itemsCopy := make([]int, len(items))
					copy(itemsCopy, items)
					budgetCopy := NewSimpleBudget(budgetLimit)
					_, _, _, _ = AdjacentSwapBoundedWithReceiptMode(itemsCopy, before, budgetCopy, ReceiptModeNone)
				}
			})
		}
	}
}
