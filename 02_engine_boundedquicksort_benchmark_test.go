package boundsort

import (
	"fmt"
	"math/rand"
	"sort"
	"testing"
)

var (
	benchSinkInts    []int
	benchSinkReceipt Receipt
	benchSinkBool    bool
	benchSinkFloat   float64
	benchSinkInt     int
)

func countCompareEvents(events []ReceiptEvent) int {
	n := 0
	for _, e := range events {
		if e.Kind == "compare" {
			n++
		}
	}
	return n
}

// BenchmarkBoundedQuickSortVsAdjacentSwap compares BoundedQuickSort against AdjacentSwapBounded
// to measure the performance gain from O(n log n) vs O(n²) algorithm.
//
// Expected results (from optimization plan section 2.1):
// - 5-10x speedup for large datasets
// - Speedup increases with input size (quicksort's O(n log n) vs bubble sort's O(n²))
// - Both engines preserve Guarantee A (safe partial result)
func BenchmarkBoundedQuickSortVsAdjacentSwap(b *testing.B) {
	sizes := []int{50, 100, 200, 500}
	budgets := []float64{100, 500, 1000}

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

			// Benchmark AdjacentSwapBounded (baseline - O(n²) algorithm)
			b.Run(fmt.Sprintf("AdjacentSwapBounded_size_%d_budget_%.0f", size, budgetLimit), func(b *testing.B) {
				b.ResetTimer()
				for b.Loop() {
					budgetCopy := NewSimpleBudget(budgetLimit)
					out, receipt, completed, err := AdjacentSwapBounded(items, before, budgetCopy)
					benchSinkInts = out
					benchSinkReceipt = receipt
					benchSinkBool = completed
					if err != nil {
						b.Fatal(err)
					}
				}
			})

			// Benchmark BoundedQuickSort (new engine - O(n log n) algorithm)
			b.Run(fmt.Sprintf("BoundedQuickSort_size_%d_budget_%.0f", size, budgetLimit), func(b *testing.B) {
				b.ResetTimer()
				for b.Loop() {
					budgetCopy := NewSimpleBudget(budgetLimit)
					out, receipt, completed, err := BoundedQuickSort(items, before, budgetCopy)
					benchSinkInts = out
					benchSinkReceipt = receipt
					benchSinkBool = completed
					if err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// BenchmarkBoundedQuickSortVsBaseline compares BoundedQuickSort against standard sort.Slice
// to measure the overhead cost of budget tracking and receipt generation.
//
// This shows the "cost of boundedness" - how much slower bounded algorithms are
// compared to unbounded sorting when budget is sufficient.
func BenchmarkBoundedQuickSortVsBaseline(b *testing.B) {
	sizes := []int{50, 100, 200, 500}

	for _, size := range sizes {
		// Generate test data
		rng := rand.New(rand.NewSource(42))
		items := make([]int, size)
		for i := range items {
			items[i] = rng.Intn(10000)
		}

		// Precompute scores for baseline (simulating expensive comparison)
		scores := make([]float64, size)
		for i := range scores {
			scores[i] = float64(items[i])
		}

		// Comparator with fixed cost
		compareCost := 1.0
		before := func(a, b int) (bool, float64, error) {
			return a <= b, compareCost, nil
		}

		// Benchmark BoundedQuickSort (with budget tracking and receipt generation)
		b.Run(fmt.Sprintf("BoundedQuickSort_size_%d", size), func(b *testing.B) {
			// Use large budget to ensure completion (n*log(n) is sufficient for quicksort)
			budgetLimit := float64(size * 20) // Enough to complete quicksort
			b.ResetTimer()
			for b.Loop() {
				budgetCopy := NewSimpleBudget(budgetLimit)
				out, receipt, completed, err := BoundedQuickSort(items, before, budgetCopy)
				benchSinkInts = out
				benchSinkReceipt = receipt
				benchSinkBool = completed
				if err != nil {
					b.Fatal(err)
				}
			}
		})

		// Benchmark standard sort.Slice (absolute baseline - no budget tracking)
		b.Run(fmt.Sprintf("Baseline_SortSlice_size_%d", size), func(b *testing.B) {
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

// BenchmarkBoundedQuickSort_UtilityVsBudget measures utility vs budget curves for BoundedQuickSort.
// This shows how the quality of the partial result improves as budget increases.
//
// Utility metrics:
// - Inversion count (lower is better)
// - Top-k correctness (higher is better)
// - Kendall's tau correlation (higher is better)
func BenchmarkBoundedQuickSort_UtilityVsBudget(b *testing.B) {
	sizes := []int{50, 100, 200}
	budgets := []float64{10, 50, 100, 500, 1000}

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
				computeMetrics := b.N <= 10 || size <= 100

				for i := 0; i < b.N; i++ {
					budget := NewSimpleBudget(budgetLimit)
					result, receipt, _, _ := BoundedQuickSort(items, before, budget)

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
							ComparisonsMade: countCompareEvents(receipt.Events),
						}
					} else {
						// Still use result and receipt to prevent optimization
						benchSinkInts = result
						benchSinkFloat = receipt.TotalCost
						benchSinkInt = countCompareEvents(receipt.Events)
					}
				}
			})
		}
	}
}

// BenchmarkBoundedQuickSort_BudgetExhaustion measures performance when budget is exhausted
// at different stages of the algorithm (early vs late).
//
// This shows the anytime behavior - how well the algorithm performs with limited budget.
func BenchmarkBoundedQuickSort_BudgetExhaustion(b *testing.B) {
	size := 200
	budgetRatios := []float64{0.1, 0.25, 0.5, 0.75, 1.0, 2.0} // Budget as multiple of size

	// Generate test data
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

	for _, ratio := range budgetRatios {
		budgetLimit := float64(size) * ratio
		b.Run(fmt.Sprintf("budget_ratio_%.2f", ratio), func(b *testing.B) {
			b.ResetTimer()
			for b.Loop() {
				budgetCopy := NewSimpleBudget(budgetLimit)
				out, receipt, completed, err := BoundedQuickSort(items, before, budgetCopy)

				// Record metrics
				benchSinkInts = out
				benchSinkReceipt = receipt
				benchSinkBool = completed
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkBoundedQuickSort_ComparisonCount measures the number of comparisons
// made by BoundedQuickSort vs AdjacentSwapBounded for the same input.
//
// This validates that quicksort makes fewer comparisons (O(n log n) vs O(n²)).
// Split into separate benchmarks to avoid running both algorithms in same iteration.
func BenchmarkBoundedQuickSort_ComparisonCount_AdjacentSwap(b *testing.B) {
	sizes := []int{50, 100, 200}
	budgetLimit := 10000.0 // Reduced budget to ensure faster completion

	for _, size := range sizes {
		// Generate test data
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

		b.Run(fmt.Sprintf("size_%d", size), func(b *testing.B) {
			b.ResetTimer()
			for b.Loop() {
				budgetCopy := NewSimpleBudget(budgetLimit)
				out, receipt, completed, err := AdjacentSwapBounded(items, before, budgetCopy)
				benchSinkInts = out
				benchSinkReceipt = receipt
				benchSinkBool = completed
				benchSinkInt = countCompareEvents(receipt.Events)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkBoundedQuickSort_ComparisonCount_QuickSort(b *testing.B) {
	sizes := []int{50, 100, 200}
	budgetLimit := 10000.0 // Reduced budget to ensure faster completion

	for _, size := range sizes {
		// Generate test data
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

		b.Run(fmt.Sprintf("size_%d", size), func(b *testing.B) {
			b.ResetTimer()
			for b.Loop() {
				budgetCopy := NewSimpleBudget(budgetLimit)
				out, receipt, completed, err := BoundedQuickSort(items, before, budgetCopy)
				benchSinkInts = out
				benchSinkReceipt = receipt
				benchSinkBool = completed
				benchSinkInt = countCompareEvents(receipt.Events)
				if err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
