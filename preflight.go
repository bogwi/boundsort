package boundsort

import "math"

// CompareUpperBound returns a conservative upper bound on the cost of comparing a and b.
//
// Contract:
// - If ok == true, upperBound must be >= the cost that the wrapped comparator would return.
// - It must be cheap relative to the wrapped comparator.
// - It must be deterministic for a given (a, b) under the caller's policy model.
//
// If ok == false, no bound is available and the wrapped comparator will be invoked.
type CompareUpperBound[T any] func(a, b T) (upperBound float64, ok bool)

// WithPreflightBefore wraps an existing engine comparator with a cheap preflight guard.
//
// It avoids executing an expensive comparator when it is known (conservatively) that the
// remaining budget cannot afford it, without changing Budget, Receipt, or comparator types.
//
// How it works:
//   - Before executing `before(a,b)`, it asks `upper(a,b)` for a conservative upper bound.
//   - If the bound is known and remaining budget < bound, it returns cost=+Inf and err=nil.
//     Existing engines interpret +Inf comparison cost as immediate budget exhaustion and stop
//     without charging the budget.
//
// Notes:
// - This wrapper still incurs the cost of calling `upper` and `b.Remaining()` (both should be cheap).
// - If the bound is loose, the engine may stop earlier than necessary (conservative behavior).
func WithPreflightBefore[T any](b Budget, before BeforeFunc[T], upper CompareUpperBound[T]) BeforeFunc[T] {
	if upper == nil {
		return before
	}

	return func(a, c T) (bool, float64, error) {
		ub, ok := upper(a, c)
		if ok {
			// Normalize bound into a safe, conservative form.
			if math.IsNaN(ub) || ub <= 0 {
				ub = 0
			} else if math.IsInf(ub, 0) {
				// An infinite upper bound is always unaffordable in finite budgets.
				return false, math.Inf(1), nil
			}

			if ub > 0 && b.Remaining() < ub {
				return false, math.Inf(1), nil
			}
		}

		return before(a, c)
	}
}

// WithPreflightComparator is the Comparator[T] analogue of WithPreflightBefore.
// It returns a Comparator that can be used by callers who work with Comparator[T].
//
// Evidence is intentionally left nil in the preflight-deny case; the goal is to avoid
// the expensive work, and existing engines do not consume Evidence.
func WithPreflightComparator[T any](b Budget, cmp Comparator[T], upper CompareUpperBound[T]) Comparator[T] {
	if upper == nil {
		return cmp
	}

	return func(a, c T) ComparatorResult {
		ub, ok := upper(a, c)
		if ok {
			if math.IsNaN(ub) || ub <= 0 {
				ub = 0
			} else if math.IsInf(ub, 0) {
				return ComparatorResult{BeforeB: false, Cost: math.Inf(1), Error: nil}
			}
			if ub > 0 && b.Remaining() < ub {
				return ComparatorResult{BeforeB: false, Cost: math.Inf(1), Error: nil}
			}
		}
		return cmp(a, c)
	}
}
