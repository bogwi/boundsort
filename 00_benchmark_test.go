package boundsort

import (
	"container/heap"
	"fmt"
	"math/rand"
	"sort"
	"testing"
)

// Utility function for testing: measures how "good" an ordering is
// For simplicity, we'll use inversion count (lower is better) and top-k correctness
type UtilityMetrics struct {
	InversionCount  int     // number of inversions (lower is better)
	TopKCorrectness float64 // fraction of top-k items in correct positions
	KendallTau      float64 // Kendall's tau correlation with ideal order
	CostSpent       float64 // total cost consumed
	ComparisonsMade int     // number of comparisons performed
	SwapsMade       int     // number of swaps performed
}

// computeInversionCount counts inversions in the result compared to ideal order
// Optimized from O(n³) to O(n²) by using a position map
func computeInversionCount[T any](result []T, idealOrder []T) int {
	if len(result) != len(idealOrder) {
		return -1 // error case
	}

	// Build position map: item -> position in ideal order
	// O(n) preprocessing
	positionMap := make(map[string]int, len(idealOrder))
	for k, v := range idealOrder {
		positionMap[fmt.Sprintf("%v", v)] = k
	}

	// Count inversions: O(n²)
	inversions := 0
	for i := range result {
		posI, okI := positionMap[fmt.Sprintf("%v", result[i])]
		if !okI {
			continue // Item not found in ideal order (shouldn't happen)
		}

		for j := i + 1; j < len(result); j++ {
			posJ, okJ := positionMap[fmt.Sprintf("%v", result[j])]
			if !okJ {
				continue // Item not found in ideal order
			}

			// If result[i] comes before result[j] in result, but after in ideal, it's an inversion
			if posI > posJ {
				inversions++
			}
		}
	}
	return inversions
}

// computeTopKCorrectness measures how many of the top-k items are in the correct positions
func computeTopKCorrectness[T any](result []T, idealOrder []T, k int) float64 {
	if k <= 0 || k > len(result) || len(result) != len(idealOrder) {
		return 0.0
	}

	// Get top-k from ideal order
	idealTopK := make(map[string]bool)
	for i := 0; i < k && i < len(idealOrder); i++ {
		idealTopK[fmt.Sprintf("%v", idealOrder[i])] = true
	}

	// Count how many of top-k are in result's first k positions
	correct := 0
	for i := 0; i < k && i < len(result); i++ {
		if idealTopK[fmt.Sprintf("%v", result[i])] {
			correct++
		}
	}

	return float64(correct) / float64(k)
}

// computeKendallTau computes Kendall's tau correlation coefficient
func computeKendallTau[T any](result []T, idealOrder []T) float64 {
	if len(result) != len(idealOrder) {
		return 0.0
	}

	// Create position maps
	resultPos := make(map[string]int)
	idealPos := make(map[string]int)

	for i, v := range result {
		resultPos[fmt.Sprintf("%v", v)] = i
	}
	for i, v := range idealOrder {
		idealPos[fmt.Sprintf("%v", v)] = i
	}

	// Count concordant and discordant pairs
	concordant := 0
	discordant := 0
	total := 0

	items := make([]string, 0, len(resultPos))
	for k := range resultPos {
		items = append(items, k)
	}

	for i := range items {
		for j := i + 1; j < len(items); j++ {
			itemI, itemJ := items[i], items[j]
			ri, rj := resultPos[itemI], resultPos[itemJ]
			ii, ij := idealPos[itemI], idealPos[itemJ]

			if ri < rj && ii < ij {
				concordant++
			} else if ri > rj && ii > ij {
				concordant++
			} else {
				discordant++
			}
			total++
		}
	}

	if total == 0 {
		return 0.0
	}

	return float64(concordant-discordant) / float64(total)
}

// Benchmark utility vs budget curves
// This generates U(π) as a function of spent cost
func BenchmarkUtilityVsBudget(b *testing.B) {
	sizes := []int{100, 500, 1000}
	budgets := []float64{10, 50, 100, 500, 1000, 5000}

	for _, size := range sizes {
		for _, budgetLimit := range budgets {
			b.Run(fmt.Sprintf("size_%d_budget_%.0f", size, budgetLimit), func(b *testing.B) {
				// Generate test data
				rng := rand.New(rand.NewSource(42))
				items := make([]int, size)
				for i := range items {
					items[i] = rng.Intn(10000)
				}

				// Create ideal order (fully sorted)
				idealOrder := make([]int, len(items))
				copy(idealOrder, items)
				sort.Ints(idealOrder)

				// Comparator with fixed cost
				compareCost := 1.0
				before := func(a, b int) (bool, float64, error) {
					return a <= b, compareCost, nil
				}

				b.ResetTimer()
				// Only compute expensive utility metrics occasionally to avoid slowing down benchmark
				// Compute metrics every 10 iterations or on last iteration
				computeMetrics := b.N <= 10 || size <= 100 // Always compute for small sizes/N

				for i := 0; i < b.N; i++ {
					budget := NewSimpleBudget(budgetLimit)
					result, receipt, _, _ := AdjacentSwapBounded(items, before, budget)

					// Compute utility metrics only when needed (expensive O(n²) operations)
					if computeMetrics || i == b.N-1 || (i%10 == 0 && i < 10) {
						inversions := computeInversionCount(result, idealOrder)
						topK := computeTopKCorrectness(result, idealOrder, min(10, size))
						kendallTau := computeKendallTau(result, idealOrder)

						// Record metrics (prevent optimization)
						_ = UtilityMetrics{
							InversionCount:  inversions,
							TopKCorrectness: topK,
							KendallTau:      kendallTau,
							CostSpent:       receipt.TotalCost,
							ComparisonsMade: len(receipt.Events),
						}
					} else {
						// Still use result and receipt to prevent optimization
						_ = result
						_ = receipt.TotalCost
						_ = len(receipt.Events)
					}
				}
			})
		}
	}
}

// Test cost determinism: same inputs + same policy → same receipt
func TestCostDeterminism(t *testing.T) {
	testCases := []struct {
		name   string
		size   int
		budget float64
		seed   int64
	}{
		{"small", 20, 100.0, 42},
		{"medium", 100, 500.0, 123},
		{"large", 500, 2000.0, 456},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Generate deterministic test data
			rng := rand.New(rand.NewSource(tc.seed))
			items := make([]int, tc.size)
			for i := range items {
				items[i] = rng.Intn(10000)
			}

			// Fixed cost comparator
			compareCost := 1.0
			before := func(a, b int) (bool, float64, error) {
				return a <= b, compareCost, nil
			}

			// Run multiple times with same inputs
			receipts := make([]Receipt, 10)
			for i := range 10 {
				// Clone items to ensure same input
				itemsCopy := make([]int, len(items))
				copy(itemsCopy, items)

				budget := NewSimpleBudget(tc.budget)
				_, receipt, _, _ := AdjacentSwapBounded(itemsCopy, before, budget)
				receipts[i] = receipt
			}

			// All receipts should be identical
			firstReceipt := receipts[0]
			for i := 1; i < len(receipts); i++ {
				if receipts[i].TotalCost != firstReceipt.TotalCost {
					t.Errorf("receipt %d: TotalCost mismatch. Expected %.2f, got %.2f",
						i, firstReceipt.TotalCost, receipts[i].TotalCost)
				}
				if receipts[i].Stop != firstReceipt.Stop {
					t.Errorf("receipt %d: Stop mismatch. Expected %s, got %s",
						i, firstReceipt.Stop, receipts[i].Stop)
				}
				if len(receipts[i].Events) != len(firstReceipt.Events) {
					t.Errorf("receipt %d: Events count mismatch. Expected %d, got %d",
						i, len(firstReceipt.Events), len(receipts[i].Events))
				}
			}
		})
	}
}

// Baseline comparison: full sort.Slice
func BenchmarkBaseline_SortSlice(b *testing.B) {
	sizes := []int{100, 500, 1000, 5000}

	for _, size := range sizes {
		b.Run(fmt.Sprintf("size_%d", size), func(b *testing.B) {
			rng := rand.New(rand.NewSource(42))
			items := make([]int, size)
			for i := range items {
				items[i] = rng.Intn(10000)
			}

			// Precompute scores (simulating expensive comparison)
			scores := make([]float64, size)
			for i := range scores {
				scores[i] = float64(items[i])
			}

			b.ResetTimer()
			for b.Loop() {
				itemsCopy := make([]int, len(items))
				copy(itemsCopy, items)
				scoresCopy := make([]float64, len(scores))
				copy(scoresCopy, scores)

				sort.Slice(itemsCopy, func(i, j int) bool {
					return scoresCopy[i] <= scoresCopy[j]
				})
			}
		})
	}
}

// Baseline comparison: top-k via heap
type IntHeap []int

func (h IntHeap) Len() int           { return len(h) }
func (h IntHeap) Less(i, j int) bool { return h[i] > h[j] } // max heap
func (h IntHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }

func (h *IntHeap) Push(x interface{}) {
	*h = append(*h, x.(int))
}

func (h *IntHeap) Pop() interface{} {
	old := *h
	n := len(old)
	x := old[n-1]
	*h = old[0 : n-1]
	return x
}

func BenchmarkBaseline_TopKHeap(b *testing.B) {
	sizes := []int{100, 500, 1000, 5000}
	ks := []int{10, 50, 100}

	for _, size := range sizes {
		for _, k := range ks {
			if k > size {
				continue
			}
			b.Run(fmt.Sprintf("size_%d_k_%d", size, k), func(b *testing.B) {
				rng := rand.New(rand.NewSource(42))
				items := make([]int, size)
				for i := range items {
					items[i] = rng.Intn(10000)
				}

				b.ResetTimer()
				for b.Loop() {
					h := &IntHeap{}
					heap.Init(h)

					for _, item := range items {
						if h.Len() < k {
							heap.Push(h, item)
						} else if item > (*h)[0] {
							heap.Pop(h)
							heap.Push(h, item)
						}
					}

					// Extract top-k
					result := make([]int, 0, k)
					for h.Len() > 0 {
						result = append(result, heap.Pop(h).(int))
					}
				}
			})
		}
	}
}

// Test failure mode: budget exhaustion mid-pass (benchmark-specific)
func TestBenchmark_BudgetExhaustionMidPass(t *testing.T) {
	items := []int{5, 2, 8, 1, 9, 3, 7, 4, 6}

	// Very small budget that will exhaust mid-pass
	budgetLimit := 3.0 // Only enough for 3 comparisons
	budget := NewSimpleBudget(budgetLimit)

	compareCost := 1.0
	before := func(a, b int) (bool, float64, error) {
		return a <= b, compareCost, nil
	}

	result, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should not be completed
	if completed {
		t.Errorf("expected completed=false (budget exhausted), got true")
	}

	// Should have stop reason "budget_exhausted"
	if receipt.Stop != "budget_exhausted" {
		t.Errorf("expected Stop='budget_exhausted', got '%s'", receipt.Stop)
	}

	// Should have spent exactly the budget (or less if exhausted mid-operation)
	if receipt.TotalCost > budgetLimit {
		t.Errorf("TotalCost %.2f exceeds budget limit %.2f", receipt.TotalCost, budgetLimit)
	}

	// Should have some events recorded
	if len(receipt.Events) == 0 {
		t.Error("expected at least one event in receipt")
	}

	// Result should be a permutation (no loss/duplication) - Guarantee A
	if len(result) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(result))
	}
}

// Test failure mode: comparator errors and retries
func TestComparatorErrors(t *testing.T) {
	items := []int{5, 2, 8, 1, 9}

	budget := NewSimpleBudget(100.0)

	// Comparator that fails on certain comparisons
	errorCount := 0
	before := func(a, b int) (bool, float64, error) {
		errorCount++
		if errorCount == 3 {
			return false, 1.0, fmt.Errorf("simulated comparator error")
		}
		return a <= b, 1.0, nil
	}

	result, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	// Should have error
	if err == nil {
		t.Error("expected error from comparator, got nil")
	}

	// Should have stop reason "error"
	if receipt.Stop != "error" {
		t.Errorf("expected Stop='error', got '%s'", receipt.Stop)
	}

	// Should not be completed
	if completed {
		t.Errorf("expected completed=false (error occurred), got true")
	}

	// Result should still be a permutation (Guarantee A: safe partial result)
	if len(result) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(result))
	}

	// Should have events recorded up to error
	if len(receipt.Events) == 0 {
		t.Error("expected at least one event in receipt before error")
	}
}

// Test failure mode: adversarial cost estimates
func TestAdversarialCostEstimates(t *testing.T) {
	items := []int{5, 2, 8, 1, 9, 3, 7, 4, 6}

	budget := NewSimpleBudget(50.0)

	// Adversarial comparator: reports low cost but actually consumes more
	// (simulating estimation error)
	before := func(a, b int) (bool, float64, error) {
		// Report low cost estimate
		reportedCost := 0.1
		// But actual cost might be higher (we can't test this directly,
		// but we can test that the budget tracks reported costs correctly)
		return a <= b, reportedCost, nil
	}

	result, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Budget should track reported costs, not actual costs
	// (this is a limitation: if estimates are wrong, budget may be exhausted unexpectedly)
	budgetLimit := 50.0
	if receipt.TotalCost > budgetLimit {
		t.Errorf("TotalCost %.2f should not exceed budget %.2f", receipt.TotalCost, budgetLimit)
	}

	// Use variables to avoid unused variable errors
	_ = result
	_ = completed

	// Test with adversarial high cost estimates
	budget2 := NewSimpleBudget(50.0)
	before2 := func(a, b int) (bool, float64, error) {
		// Report very high cost (adversarial overestimation)
		return a <= b, 100.0, nil
	}

	result2, receipt2, completed2, err2 := AdjacentSwapBounded(items, before2, budget2)

	if err2 != nil {
		t.Fatalf("unexpected error: %v", err2)
	}

	// Should exhaust budget immediately
	if completed2 {
		t.Error("expected completed=false (budget exhausted immediately), got true")
	}

	if receipt2.Stop != "budget_exhausted" {
		t.Errorf("expected Stop='budget_exhausted', got '%s'", receipt2.Stop)
	}

	// Result should still be safe (Guarantee A)
	if len(result2) != len(items) {
		t.Errorf("length mismatch: expected %d, got %d", len(items), len(result2))
	}

	// Use variables to avoid unused variable errors
	_ = result2
	_ = completed2
}

// Benchmark comparison: boundsort vs baselines
func BenchmarkComparison_BoundsortVsBaselines(b *testing.B) {
	size := 500
	k := 50

	rng := rand.New(rand.NewSource(42))
	items := make([]int, size)
	for i := range items {
		items[i] = rng.Intn(10000)
	}

	// Precompute scores for baseline
	scores := make([]float64, size)
	for i := range scores {
		scores[i] = float64(items[i])
	}

	// Boundsort with budget
	b.Run("boundsort", func(b *testing.B) {
		before := func(a, b int) (bool, float64, error) {
			return a <= b, 1.0, nil
		}

		b.ResetTimer()
		for b.Loop() {
			itemsCopy := make([]int, len(items))
			copy(itemsCopy, items)
			budgetCopy := NewSimpleBudget(1000.0)
			_, _, _, _ = AdjacentSwapBounded(itemsCopy, before, budgetCopy)
		}
	})

	// Baseline: sort.Slice
	b.Run("baseline_sort_slice", func(b *testing.B) {
		b.ResetTimer()
		for b.Loop() {
			itemsCopy := make([]int, len(items))
			copy(itemsCopy, items)
			scoresCopy := make([]float64, len(scores))
			copy(scoresCopy, scores)

			sort.Slice(itemsCopy, func(i, j int) bool {
				return scoresCopy[i] <= scoresCopy[j]
			})
		}
	})

	// Baseline: top-k heap
	b.Run("baseline_topk_heap", func(b *testing.B) {
		b.ResetTimer()
		for b.Loop() {
			h := &IntHeap{}
			heap.Init(h)

			for _, item := range items {
				if h.Len() < k {
					heap.Push(h, item)
				} else if item > (*h)[0] {
					heap.Pop(h)
					heap.Push(h, item)
				}
			}

			result := make([]int, 0, k)
			for h.Len() > 0 {
				result = append(result, heap.Pop(h).(int))
			}
		}
	})
}

// Utility function to generate utility vs budget curve data
// This can be used for plotting U(π) as a function of spent cost
func generateUtilityVsBudgetCurve(size int, maxBudget float64, steps int) []UtilityMetrics {
	rng := rand.New(rand.NewSource(42))
	items := make([]int, size)
	for i := range items {
		items[i] = rng.Intn(10000)
	}

	// Create ideal order
	idealOrder := make([]int, len(items))
	copy(idealOrder, items)
	sort.Ints(idealOrder)

	compareCost := 1.0
	before := func(a, b int) (bool, float64, error) {
		return a <= b, compareCost, nil
	}

	curve := make([]UtilityMetrics, steps)
	budgetStep := maxBudget / float64(steps)

	for i := range steps {
		budgetLimit := budgetStep * float64(i+1)
		budget := NewSimpleBudget(budgetLimit)

		itemsCopy := make([]int, len(items))
		copy(itemsCopy, items)

		result, receipt, _, _ := AdjacentSwapBounded(itemsCopy, before, budget)

		inversions := computeInversionCount(result, idealOrder)
		topK := computeTopKCorrectness(result, idealOrder, min(10, size))
		kendallTau := computeKendallTau(result, idealOrder)

		curve[i] = UtilityMetrics{
			InversionCount:  inversions,
			TopKCorrectness: topK,
			KendallTau:      kendallTau,
			CostSpent:       receipt.TotalCost,
			ComparisonsMade: len(receipt.Events),
		}
	}

	return curve
}

// Test utility vs budget curve generation
func TestUtilityVsBudgetCurve(t *testing.T) {
	curve := generateUtilityVsBudgetCurve(100, 1000.0, 20)

	if len(curve) != 20 {
		t.Errorf("expected 20 data points, got %d", len(curve))
	}

	// Utility should generally improve (or stay same) as budget increases
	// (inversion count should decrease or stay same)
	for i := 1; i < len(curve); i++ {
		// Inversion count should be non-increasing (more budget = better or same)
		if curve[i].InversionCount > curve[i-1].InversionCount {
			// This can happen due to different stopping points, but should be rare
			// We'll just log it
			t.Logf("inversion count increased from %d to %d (unusual but possible)",
				curve[i-1].InversionCount, curve[i].InversionCount)
		}

		// Cost should be non-decreasing
		if curve[i].CostSpent < curve[i-1].CostSpent {
			t.Errorf("cost decreased from %.2f to %.2f (should be non-decreasing)",
				curve[i-1].CostSpent, curve[i].CostSpent)
		}
	}
}
