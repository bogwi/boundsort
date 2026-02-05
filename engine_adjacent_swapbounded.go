package boundsort

import "math"

// AdjacentSwapBounded is a baseline "anytime ordering" engine.
// It is intentionally simple: swap adjacent out-of-order pairs until budget is exhausted.
// swapCost is the cost to charge for each swap operation (defaults to 0.0 if not provided).
// This function always generates full receipts (ReceiptModeFull) for backward compatibility.
func AdjacentSwapBounded[T any](
	items []T,
	before func(a, b T) (aBeforeB bool, cost float64, err error),
	b Budget,
	swapCost ...float64,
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

	// Get swap cost from optional parameter (defaults to 0.0)
	swapCostValue := 0.0
	if len(swapCost) > 0 {
		swapCostValue = swapCost[0]
	}

	// Pre-allocate Events slice with estimated capacity to reduce allocations.
	// For bubble sort, worst case is roughly n*(n-1) events, but we use a more
	// conservative estimate of n*2 to balance memory usage and allocation overhead.
	estimatedCapacity := max(n*2, 16) // Minimum capacity for small inputs
	receipt.Events = make([]ReceiptEvent, 0, estimatedCapacity)

	// Track last swap position for optimization (last-swap optimization)
	lastSwap := n - 1

	// Bubble sort with budget tracking and last-swap optimization
	for pass := range n {
		swapped := false
		currentLastSwap := 0

		// Inner loop: compare adjacent pairs, but only up to lastSwap position
		// (last-swap optimization: positions beyond lastSwap are already in final position)
		loopEnd := min(n-1-pass, lastSwap)

		for i := range loopEnd {
			// Compare
			ok, cost, err := before(out[i], out[i+1])
			if err != nil {
				receipt.Stop = "error"
				receipt.Seal()
				return out, receipt, false, err
			}

			// Handle NaN/Inf costs explicitly
			actualCost := cost
			if math.IsNaN(cost) {
				actualCost = 0 // NaN treated as 0
			} else if math.IsInf(cost, 0) {
				// Inf cost causes immediate budget exhaustion
				receipt.Stop = "budget_exhausted"
				_ = receipt.AppendEvent(ReceiptEvent{
					Kind: "compare",
					Cost: cost,
					Note: "budget exhausted during comparison (Inf cost not charged)",
				})
				receipt.Seal()
				return out, receipt, false, nil
			} else if cost < 0 {
				actualCost = 0 // Clamp negative costs to 0
			}

			// Charge for comparison
			if !b.Charge(actualCost) {
				receipt.Stop = "budget_exhausted"
				// Record the attempted cost in the event for audit/debug, but don't add to TotalCost
				// since it wasn't actually charged (budget exhausted)
				_ = receipt.AppendEvent(ReceiptEvent{
					Kind: "compare",
					Cost: cost, // Record original cost for audit
					Note: "budget exhausted during comparison (cost not charged)",
				})
				receipt.Seal()
				return out, receipt, false, nil
			}

			receipt.TotalCost += actualCost
			_ = receipt.AppendEvent(ReceiptEvent{
				Kind: "compare",
				Cost: cost, // Record original cost for audit (may be negative, NaN, or Inf)
			})

			// If out[i] should come after out[i+1], swap them
			if !ok {
				// Swap adjacent elements
				out[i], out[i+1] = out[i+1], out[i]
				swapped = true
				currentLastSwap = i

				// Handle swap cost (NaN/Inf handling)
				actualSwapCost := swapCostValue
				if math.IsNaN(swapCostValue) {
					actualSwapCost = 0
				} else if math.IsInf(swapCostValue, 0) {
					// Inf swap cost causes immediate budget exhaustion
					receipt.Stop = "budget_exhausted"
					_ = receipt.AppendEvent(ReceiptEvent{
						Kind: "swap",
						Cost: swapCostValue,
						Note: "budget exhausted during swap (Inf swap cost not charged)",
					})
					receipt.Seal()
					return out, receipt, false, nil
				} else if swapCostValue < 0 {
					actualSwapCost = 0
				}

				// Charge for swap if swap cost is non-zero
				if actualSwapCost > 0 {
					if !b.Charge(actualSwapCost) {
						receipt.Stop = "budget_exhausted"
						_ = receipt.AppendEvent(ReceiptEvent{
							Kind: "swap",
							Cost: swapCostValue,
							Note: "budget exhausted during swap (swap cost not charged)",
						})
						receipt.Seal()
						return out, receipt, false, nil
					}
					receipt.TotalCost += actualSwapCost
				}

				_ = receipt.AppendEvent(ReceiptEvent{
					Kind: "swap",
					Cost: swapCostValue, // Record original swap cost for audit
				})
			}
		}

		// Update lastSwap for next pass (last-swap optimization)
		if swapped {
			lastSwap = currentLastSwap
		}

		// If no swaps occurred in this pass, we're done
		if !swapped {
			receipt.Stop = "completed"
			receipt.Seal()
			return out, receipt, true, nil
		}
	}

	// Completed all passes
	receipt.Stop = "completed"
	receipt.Seal()
	return out, receipt, true, nil
}
