package boundsort

// ScaleCompareUpperBound applies a multiplicative factor to a base upper-bound oracle.
//
// Callers supply a domain-specific base bound, and policy-derived parameters scale it:
//
//	upper(a,b) = baseUpper(a,b) * params.CompareMultiplier
//
// If base is nil, nil is returned.
func ScaleCompareUpperBound[T any](base CompareUpperBound[T], multiplier float64) CompareUpperBound[T] {
	if base == nil {
		return nil
	}

	return func(a, b T) (float64, bool) {
		ub, ok := base(a, b)
		if !ok {
			return 0, false
		}
		return ub * multiplier, true
	}
}

// PolicyCompareUpperBound is a convenience helper that computes budget parameters
// via Policy, logs the input for auditability, and returns a scaled upper-bound oracle.
//
// The returned oracle uses:
//
//	upper(a,b) = baseUpper(a,b) * params.CompareMultiplier
//
// This helper does not modify Policy, Budget, Receipt, or comparator types; it is
// purely composition at the call site.
func PolicyCompareUpperBound[T any](p Policy, ctx SystemContext, base CompareUpperBound[T]) (params BudgetParameters, inputLog string, upper CompareUpperBound[T]) {
	params = p.DetermineBudget(ctx)
	inputLog = p.LogInput(ctx)
	upper = ScaleCompareUpperBound(base, params.CompareMultiplier)
	return params, inputLog, upper
}
