package boundsort

import "math"

// BoundedQuickSort is a quicksort-based ordering engine with budget tracking.
// It provides average case O(n log n) performance vs O(n²) for adjacent-swap algorithms.
// Can stop early at partition boundaries when budget is exhausted.
// Preserves Guarantee A (safe partial result - no loss/duplication even when budget exhausted).
func BoundedQuickSort[T any](
	items []T,
	before func(a, b T) (aBeforeB bool, cost float64, err error),
	b Budget,
) (out []T, receipt Receipt, completed bool, err error) {
	// Clone the input to avoid mutating the original
	out = make([]T, len(items))
	copy(out, items)

	n := len(items)
	if n <= 1 {
		receipt.Stop = "completed"
		receipt.Seal()
		return out, receipt, true, nil
	}

	// NOTE (receipt integrity):
	// Stop is cryptographically bound at Seal() time. This engine currently buffers events in a
	// local trace and builds the receipt at the end, but it is no longer required for Verify()
	// correctness (AppendEvent is incremental under the redesigned hashing scheme).

	// Pre-allocate buffered events slice with estimated capacity.
	// For quicksort, comparisons are ~O(n log n) on average; we use a conservative estimate.
	estimatedCapacity := max(n*4, 16)
	trace := quicksortTrace{
		events: make([]ReceiptEvent, 0, estimatedCapacity),
	}

	// Recursive quicksort with budget tracking (writes to trace, not directly to receipt).
	done, qerr := quicksortRecursive(out, 0, n-1, before, b, &trace)

	// Determine final stop reason and output semantics.
	switch {
	case qerr != nil:
		receipt.Stop = "error"
		completed = false
		err = qerr
	case done:
		receipt.Stop = "completed"
		completed = true
		err = nil
	default:
		receipt.Stop = "budget_exhausted"
		completed = false
		err = nil
	}

	// Populate TotalCost (only charged cost is accumulated in trace).
	receipt.TotalCost = trace.totalCost

	// Build the receipt event log + hash chain in a way that preserves incremental semantics.
	// (Stop is now final and stable, so Verify() will succeed.)
	if len(trace.events) > 0 {
		receipt.Events = make([]ReceiptEvent, 0, len(trace.events))
		for _, e := range trace.events {
			_ = receipt.AppendEvent(e)
		}
	}
	receipt.Seal()

	return out, receipt, completed, err
}

type quicksortTrace struct {
	totalCost float64
	events    []ReceiptEvent
}

func (t *quicksortTrace) appendEvent(e ReceiptEvent) {
	t.events = append(t.events, e)
}

// quicksortRecursive performs recursive quicksort with budget tracking.
// Returns true if sorting completed, false if budget was exhausted.
func quicksortRecursive[T any](
	items []T,
	low, high int,
	before func(a, b T) (aBeforeB bool, cost float64, err error),
	b Budget,
	trace *quicksortTrace,
) (bool, error) {
	if low >= high {
		return true, nil
	}

	// Partition and get pivot index
	pivotIdx, ok, err := partition(items, low, high, before, b, trace)
	if err != nil {
		return false, err
	}
	if !ok {
		// Budget exhausted during partition (no error)
		return false, nil
	}

	// Recursively sort left partition
	if pivotIdx > low {
		done, err := quicksortRecursive(items, low, pivotIdx-1, before, b, trace)
		if err != nil {
			return false, err
		}
		if !done {
			return false, nil
		}
	}

	// Recursively sort right partition
	if pivotIdx < high {
		done, err := quicksortRecursive(items, pivotIdx+1, high, before, b, trace)
		if err != nil {
			return false, err
		}
		if !done {
			return false, nil
		}
	}

	return true, nil
}

// partition partitions the array around a pivot element.
// Returns the pivot index and true if successful, false if budget was exhausted.
func partition[T any](
	items []T,
	low, high int,
	before func(a, b T) (aBeforeB bool, cost float64, err error),
	b Budget,
	trace *quicksortTrace,
) (int, bool, error) {
	// Use last element as pivot
	pivot := items[high]
	pivotIdx := low

	for i := low; i < high; i++ {
		// Compare items[i] with pivot
		ok, cost, err := before(items[i], pivot)
		if err != nil {
			// Comparator errors are framework-level errors: return err != nil and Stop="error".
			// (Do not record a compare event here; AdjacentSwapBounded does not on comparator error.)
			return 0, false, err
		}

		// Handle NaN/Inf costs explicitly
		actualCost := cost
		if math.IsNaN(cost) {
			actualCost = 0 // NaN treated as 0
		} else if math.IsInf(cost, 0) {
			// Inf cost causes immediate budget exhaustion
			trace.appendEvent(ReceiptEvent{
				Kind: "compare",
				Cost: cost,
				Note: "budget exhausted during comparison (Inf cost not charged)",
			})
			return 0, false, nil
		} else if cost < 0 {
			actualCost = 0 // Clamp negative costs to 0
		}

		// Charge for comparison
		if !b.Charge(actualCost) {
			// Record the attempted cost in the event for audit/debug, but don't add to TotalCost
			// since it wasn't actually charged (budget exhausted)
			trace.appendEvent(ReceiptEvent{
				Kind: "compare",
				Cost: cost, // Record original cost for audit
				Note: "budget exhausted during comparison (cost not charged)",
			})
			return 0, false, nil
		}

		trace.totalCost += actualCost
		trace.appendEvent(ReceiptEvent{
			Kind: "compare",
			Cost: cost, // Record original cost for audit (may be negative, NaN, or Inf)
		})

		// If items[i] should come before pivot, swap it to the left side
		if ok {
			// Swap items[i] with items[pivotIdx]
			items[i], items[pivotIdx] = items[pivotIdx], items[i]
			trace.appendEvent(ReceiptEvent{
				Kind: "swap",
				Cost: 0.0, // Swaps don't have explicit cost in quicksort
			})
			pivotIdx++
		}
	}

	// Place pivot in its final position
	items[pivotIdx], items[high] = items[high], items[pivotIdx]
	trace.appendEvent(ReceiptEvent{
		Kind: "swap",
		Cost: 0.0, // Swaps don't have explicit cost in quicksort
	})

	return pivotIdx, true, nil
}
