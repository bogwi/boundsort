package boundsort

import (
	"fmt"
	"math/rand"
	"slices"
	"sync"
	"testing"
	"time"
)

// BenchmarkTailLatencyStability is a simulation benchmark (uses time.Sleep and goroutines).
func BenchmarkTailLatencyStability(b *testing.B) {
	sizes := []int{100, 500, 1000}
	concurrencyLevels := []int{1, 10, 100}

	for _, size := range sizes {
		for _, concurrency := range concurrencyLevels {
			b.Run(fmt.Sprintf("size_%d_concurrency_%d", size, concurrency), func(b *testing.B) {
				// Generate test data
				rng := rand.New(rand.NewSource(42))
				items := make([]int, size)
				for i := range items {
					items[i] = rng.Intn(10000)
				}

				// Comparator with variable cost (simulating cache hit/miss)
				before := func(a, b int) (bool, float64, error) {
					// Simulate cache miss (10% of time) with higher cost
					if rng.Float64() < 0.1 {
						time.Sleep(100 * time.Microsecond) // Simulate remote call
						return a <= b, 10.0, nil
					}
					return a <= b, 1.0, nil
				}

				// Measure latencies
				latencies := make([]time.Duration, b.N)

				b.ResetTimer()
				var wg sync.WaitGroup
				latencyMu := sync.Mutex{}

				// NOTE: This benchmark intentionally spawns b.N goroutines.
				// It is not a microbenchmark and is meant as a workload simulation.
				for i := 0; i < b.N; i++ {
					wg.Add(1)
					go func(iter int) {
						defer wg.Done()

						start := time.Now()
						itemsCopy := make([]int, len(items))
						copy(itemsCopy, items)
						budgetCopy := NewSimpleBudget(1000.0)
						_, _, _, _ = AdjacentSwapBounded(itemsCopy, before, budgetCopy)
						duration := time.Since(start)

						latencyMu.Lock()
						latencies[iter] = duration
						latencyMu.Unlock()
					}(i)
				}

				wg.Wait()

				// Compute percentiles
				slices.Sort(latencies)

				p50 := latencies[len(latencies)/2]
				p95 := latencies[int(float64(len(latencies))*0.95)]
				p99 := latencies[int(float64(len(latencies))*0.99)]

				b.ReportMetric(float64(p50.Nanoseconds())/1e6, "p50_ms")
				b.ReportMetric(float64(p95.Nanoseconds())/1e6, "p95_ms")
				b.ReportMetric(float64(p99.Nanoseconds())/1e6, "p99_ms")
			})
		}
	}
}

// BenchmarkComparatorCostRealism is a simulation benchmark (uses time.Sleep).
func BenchmarkComparatorCostRealism(b *testing.B) {
	workloads := []struct {
		name          string
		cacheHitRate  float64
		cacheHitCost  float64
		cacheMissCost float64
		remoteLatency time.Duration
	}{
		{"all_cache_hits", 1.0, 0.1, 10.0, 0},
		{"mostly_cache_hits", 0.9, 0.1, 10.0, 100 * time.Microsecond},
		{"mixed", 0.5, 0.1, 10.0, 200 * time.Microsecond},
		{"mostly_misses", 0.1, 0.1, 10.0, 500 * time.Microsecond},
		{"all_misses", 0.0, 0.1, 10.0, 1 * time.Millisecond},
	}

	size := 200
	budget := 500.0

	for _, wl := range workloads {
		b.Run(wl.name, func(b *testing.B) {
			rng := rand.New(rand.NewSource(42))
			items := make([]int, size)
			for i := range items {
				items[i] = rng.Intn(10000)
			}

			// Comparator with realistic cost distribution
			before := func(a, b int) (bool, float64, error) {
				isCacheHit := rng.Float64() < wl.cacheHitRate
				if isCacheHit {
					return a <= b, wl.cacheHitCost, nil
				}
				// Simulate remote latency
				if wl.remoteLatency > 0 {
					time.Sleep(wl.remoteLatency)
				}
				return a <= b, wl.cacheMissCost, nil
			}

			b.ResetTimer()
			totalCost := 0.0
			totalComparisons := 0
			cacheHits := 0
			cacheMisses := 0

			for b.Loop() {
				itemsCopy := make([]int, len(items))
				copy(itemsCopy, items)
				budgetCopy := NewSimpleBudget(budget)
				_, receipt, _, _ := AdjacentSwapBounded(itemsCopy, before, budgetCopy)

				totalCost += receipt.TotalCost
				totalComparisons += len(receipt.Events)

				// Count cache hits/misses from receipt events
				for _, event := range receipt.Events {
					switch event.Cost {
					case wl.cacheHitCost:
						cacheHits++
					case wl.cacheMissCost:
						cacheMisses++
					}
				}
			}

			avgCost := totalCost / float64(b.N)
			avgComparisons := float64(totalComparisons) / float64(b.N)

			b.ReportMetric(avgCost, "avg_cost")
			b.ReportMetric(avgComparisons, "avg_comparisons")
			b.ReportMetric(float64(cacheHits)/float64(cacheHits+cacheMisses), "cache_hit_rate")
		})
	}
}
