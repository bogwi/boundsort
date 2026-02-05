package boundsort

import "math"

// BoundedHeapSort is a heapsort-based ordering engine with budget tracking.
// It provides O(n log n) worst case performance and is optimized for top-k scenarios.
// Can stop early after extracting k elements when k > 0, or complete full sort when k == 0.
// Preserves Guarantee A (safe partial result - no loss/duplication even when budget exhausted).
func BoundedHeapSort[T any](
	items []T,
	k int, // top-k (0 = full sort)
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

	// Handle k parameter: if k <= 0, do full sort; if k > n, limit to n
	extractK := k
	if k <= 0 {
		extractK = n // Full sort
	} else if k > n {
		extractK = n
	}

	// NOTE (receipt integrity):
	// Stop is cryptographically bound at Seal() time. This engine currently buffers events in a
	// local trace and builds the receipt at the end, but it is no longer required for Verify()
	// correctness (AppendEvent is incremental under the redesigned hashing scheme).

	// Pre-allocate buffered events slice with estimated capacity.
	// For heapsort, comparisons are O(n log n) worst case; we use a conservative estimate.
	estimatedCapacity := max(n*4, 16)
	trace := heapsortTrace{
		events: make([]ReceiptEvent, 0, estimatedCapacity),
	}

	// Build max-heap
	done, herr := buildMaxHeap(out, before, b, &trace)
	if herr != nil {
		receipt.Stop = "error"
		receipt.TotalCost = trace.totalCost
		if len(trace.events) > 0 {
			receipt.Events = make([]ReceiptEvent, 0, len(trace.events))
			for _, e := range trace.events {
				_ = receipt.AppendEvent(e)
			}
		}
		receipt.Seal()
		return out, receipt, false, herr
	}
	if !done {
		// Budget exhausted during heap construction
		receipt.Stop = "budget_exhausted"
		receipt.TotalCost = trace.totalCost
		if len(trace.events) > 0 {
			receipt.Events = make([]ReceiptEvent, 0, len(trace.events))
			for _, e := range trace.events {
				_ = receipt.AppendEvent(e)
			}
		}
		receipt.Seal()
		return out, receipt, false, nil
	}

	// Extract top-k elements (or all if k == 0)
	// For top-k, we extract the k largest elements and place them at the end
	// For full sort, we extract all elements
	done, herr = extractTopK(out, extractK, before, b, &trace)
	if herr != nil {
		receipt.Stop = "error"
		receipt.TotalCost = trace.totalCost
		if len(trace.events) > 0 {
			receipt.Events = make([]ReceiptEvent, 0, len(trace.events))
			for _, e := range trace.events {
				_ = receipt.AppendEvent(e)
			}
		}
		receipt.Seal()
		return out, receipt, false, herr
	}
	if !done {
		// Budget exhausted during extraction
		receipt.Stop = "budget_exhausted"
		receipt.TotalCost = trace.totalCost
		if len(trace.events) > 0 {
			receipt.Events = make([]ReceiptEvent, 0, len(trace.events))
			for _, e := range trace.events {
				_ = receipt.AppendEvent(e)
			}
		}
		receipt.Seal()
		return out, receipt, false, nil
	}

	// If k > 0 and k < n, we only sorted the top-k elements
	// The result should have the top-k largest elements at positions [n-k:n] in sorted order
	// For full sort (k == 0), all elements are sorted

	receipt.Stop = "completed"
	receipt.TotalCost = trace.totalCost
	if len(trace.events) > 0 {
		receipt.Events = make([]ReceiptEvent, 0, len(trace.events))
		for _, e := range trace.events {
			_ = receipt.AppendEvent(e)
		}
	}
	receipt.Seal()

	return out, receipt, true, nil
}

type heapsortTrace struct {
	totalCost float64
	events    []ReceiptEvent
}

func (t *heapsortTrace) appendEvent(e ReceiptEvent) {
	t.events = append(t.events, e)
}

// buildMaxHeap builds a max-heap from the array.
// In a max-heap, the parent is "larger" than its children according to the comparator.
// Returns true if successful, false if budget was exhausted.
func buildMaxHeap[T any](
	items []T,
	before func(a, b T) (aBeforeB bool, cost float64, err error),
	b Budget,
	trace *heapsortTrace,
) (bool, error) {
	n := len(items)
	// Start from the last non-leaf node and heapify each node
	// Last non-leaf node is at index (n-2)/2
	for i := (n - 2) / 2; i >= 0; i-- {
		done, err := heapifyDown(items, i, n, before, b, trace)
		if err != nil {
			return false, err
		}
		if !done {
			return false, nil
		}
	}
	return true, nil
}

// heapifyDown maintains the max-heap property by moving the element at index i down the heap.
// The heap property: for any node i, parent(i) should come before i (parent is "larger").
// Returns true if successful, false if budget was exhausted.
func heapifyDown[T any](
	items []T,
	i, heapSize int,
	before func(a, b T) (aBeforeB bool, cost float64, err error),
	b Budget,
	trace *heapsortTrace,
) (bool, error) {
	for {
		largest := i
		left := 2*i + 1
		right := 2*i + 2

		// Compare with left child
		if left < heapSize {
			ok, cost, err := before(items[largest], items[left])
			if err != nil {
				return false, err
			}

			// Handle NaN/Inf costs explicitly
			actualCost := cost
			if math.IsNaN(cost) {
				actualCost = 0
			} else if math.IsInf(cost, 0) {
				trace.appendEvent(ReceiptEvent{
					Kind: "compare",
					Cost: cost,
					Note: "budget exhausted during comparison (Inf cost not charged)",
				})
				return false, nil
			} else if cost < 0 {
				actualCost = 0
			}

			if !b.Charge(actualCost) {
				trace.appendEvent(ReceiptEvent{
					Kind: "compare",
					Cost: cost,
					Note: "budget exhausted during comparison (cost not charged)",
				})
				return false, nil
			}

			trace.totalCost += actualCost
			trace.appendEvent(ReceiptEvent{
				Kind: "compare",
				Cost: cost,
			})

			// In a max-heap, we want the "largest" element at the parent.
			// We call before(items[largest], items[left]) which returns true if items[largest] should come before items[left].
			// For ascending order (a <= b), if before(items[largest], items[left]) is true, then items[largest] <= items[left],
			// which means items[left] is larger, so we should make left the largest.
			// If ok is false, then items[left] should come before items[largest], so items[largest] is larger - no change needed.
			if ok {
				// items[largest] should come before items[left], so items[left] is larger
				largest = left
			}
		}

		// Compare with right child
		if right < heapSize {
			ok, cost, err := before(items[largest], items[right])
			if err != nil {
				return false, err
			}

			// Handle NaN/Inf costs explicitly
			actualCost := cost
			if math.IsNaN(cost) {
				actualCost = 0
			} else if math.IsInf(cost, 0) {
				trace.appendEvent(ReceiptEvent{
					Kind: "compare",
					Cost: cost,
					Note: "budget exhausted during comparison (Inf cost not charged)",
				})
				return false, nil
			} else if cost < 0 {
				actualCost = 0
			}

			if !b.Charge(actualCost) {
				trace.appendEvent(ReceiptEvent{
					Kind: "compare",
					Cost: cost,
					Note: "budget exhausted during comparison (cost not charged)",
				})
				return false, nil
			}

			trace.totalCost += actualCost
			trace.appendEvent(ReceiptEvent{
				Kind: "compare",
				Cost: cost,
			})

			// In a max-heap, we want the "largest" element at the parent.
			// We call before(items[largest], items[right]) which returns true if items[largest] should come before items[right].
			// For ascending order (a <= b), if before(items[largest], items[right]) is true, then items[largest] <= items[right],
			// which means items[right] is larger, so we should make right the largest.
			if ok {
				// items[largest] should come before items[right], so items[right] is larger
				largest = right
			}
		}

		// If largest is still i, the heap property is satisfied
		if largest == i {
			break
		}

		// Swap items[i] and items[largest]
		items[i], items[largest] = items[largest], items[i]
		trace.appendEvent(ReceiptEvent{
			Kind: "swap",
			Cost: 0.0, // Swaps don't have explicit cost in heapsort
		})

		// Continue heapifying down from the new position
		i = largest
	}

	return true, nil
}

// extractTopK extracts the top-k largest elements from the heap.
// For full sort (k == n), extracts all elements.
// The extracted elements are placed at the end of the array in sorted order.
// Returns true if successful, false if budget was exhausted.
func extractTopK[T any](
	items []T,
	k int,
	before func(a, b T) (aBeforeB bool, cost float64, err error),
	b Budget,
	trace *heapsortTrace,
) (bool, error) {
	n := len(items)
	heapSize := n

	// Extract k elements (or all if k == n)
	for range k {
		// Swap root (largest) with last element
		items[0], items[heapSize-1] = items[heapSize-1], items[0]
		trace.appendEvent(ReceiptEvent{
			Kind: "swap",
			Cost: 0.0,
		})

		// Reduce heap size
		heapSize--

		// If heap is empty, we're done
		if heapSize <= 1 {
			break
		}

		// Restore heap property
		done, err := heapifyDown(items, 0, heapSize, before, b, trace)
		if err != nil {
			return false, err
		}
		if !done {
			return false, nil
		}
	}

	return true, nil
}
