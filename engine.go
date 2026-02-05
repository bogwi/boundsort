// Package boundsort provides budget-governed ordering algorithms with safe partial results and auditable receipts.
//
// Boundsort is designed for systems where comparisons are expensive (risk engines,
// compliance checks, remote calls) and strict SLAs require graceful degradation
// instead of timeouts. It provides deterministic, explicit budgets, early stopping
// when the budget is exhausted, and returns safe partial results plus auditable receipts.
//
// See the README for usage examples and guarantees.
package boundsort

import (
	"errors"
	"math"
)

// BeforeFunc is the comparator shape consumed by Boundsort engine implementations.
// It returns:
// - aBeforeB: whether a should come before b
// - cost: the cost to charge to the budget
// - err: comparator failure
type BeforeFunc[T any] func(a, b T) (aBeforeB bool, cost float64, err error)

// EngineKind identifies an ordering engine (algorithm family).
//
// This is used for selection and uniform benchmarking without turning engines
// into allocated objects or requiring interface-based dispatch.
type EngineKind uint8

const (
	// EngineAdjacentSwap selects the adjacent-swap anytime ordering engine.
	EngineAdjacentSwap EngineKind = iota
	// EngineBoundedQuickSort selects the quicksort-based bounded ordering engine.
	EngineBoundedQuickSort
	// EngineBoundedHeapSort selects the heap-based bounded ordering engine.
	EngineBoundedHeapSort
	// EngineAdaptive selects an adaptive, deterministic engine chooser.
	// It dispatches to one of the concrete engines based on a cost model.
	EngineAdaptive
)

// GuaranteeSet is a compact, allocation-free representation of guarantees.
//
// Engines can publish which guarantees they provide without allocating slices.
type GuaranteeSet uint8

const (
	// GuaranteeA: Safe partial result (permutation safety under early stop).
	GuaranteeA GuaranteeSet = 1 << iota
	// GuaranteeB: Adjacent-swap monotonic inversion improvement (engine-specific).
	GuaranteeB
	// GuaranteeC: Sorted suffix after a completed pass (engine-specific).
	GuaranteeC
	// GuaranteeD: Stability under strict swap condition (engine-specific).
	GuaranteeD
)

// EngineName returns a stable, human-readable identifier for an EngineKind.
func EngineName(kind EngineKind) string {
	switch kind {
	case EngineAdjacentSwap:
		return "adjacent_swap"
	case EngineBoundedQuickSort:
		return "bounded_quicksort"
	case EngineBoundedHeapSort:
		return "bounded_heapsort"
	case EngineAdaptive:
		return "adaptive"
	default:
		return "unknown"
	}
}

// EngineGuarantees reports the guarantees provided by an EngineKind.
//
// Note: Guarantees B/C/D are specific to the adjacent-swap engine family.
func EngineGuarantees(kind EngineKind) GuaranteeSet {
	switch kind {
	case EngineAdjacentSwap:
		return GuaranteeA | GuaranteeB | GuaranteeC | GuaranteeD
	case EngineBoundedQuickSort:
		return GuaranteeA
	case EngineBoundedHeapSort:
		return GuaranteeA
	case EngineAdaptive:
		// The adaptive engine always preserves Guarantee A by delegating to an engine
		// that preserves A. Other guarantees are not unconditional (engine-dependent).
		return GuaranteeA
	default:
		return 0
	}
}

// AdjacentSwapConfig configures the adjacent-swap engine family.
type AdjacentSwapConfig struct {
	// ReceiptMode controls the receipt detail level (Full/Summary/None).
	ReceiptMode ReceiptMode
	// SwapCost is the cost to charge for each swap operation.
	SwapCost float64
}

// HeapSortConfig configures the heap-based engine family.
//
// Heap-based bounded ordering supports top-k as a first-class objective; the
// parameter lives here (instead of being a generic option) to keep configuration
// explicit and algorithm-specific.
type HeapSortConfig struct {
	K int // top-k (0 = full sort, <=0 treated as full sort by engine)
}

// AdaptiveObjective describes the ordering objective for the adaptive engine.
type AdaptiveObjective uint8

const (
	// AdaptiveObjectiveUnspecified means "use EngineConfig fields as hints"
	// (e.g., HeapSort.K > 0 implies top-k).
	AdaptiveObjectiveUnspecified AdaptiveObjective = iota
	// AdaptiveObjectiveFullOrder aims to maximize global ordering quality.
	AdaptiveObjectiveFullOrder
	// AdaptiveObjectiveTopK aims to place the top-k elements correctly (when k is provided).
	AdaptiveObjectiveTopK
)

// AdaptiveConfig configures the adaptive engine selection policy.
//
// The selector is deterministic and performs no hidden "probing" comparisons
// (i.e., no unaccounted budget spend). It selects an engine using a simple cost
// model based on input size, remaining budget, and objective hints.
type AdaptiveConfig struct {
	// Objective specifies whether the caller wants a full ordering or top-k behavior.
	Objective AdaptiveObjective

	// TopK is the desired k when Objective is AdaptiveObjectiveTopK.
	// If TopK <= 0, HeapSort.K is used as a hint instead.
	TopK int

	// AssumedCompareCost is a caller-supplied estimate of the typical cost of a
	// comparison. It converts "remaining budget" into an approximate upper bound
	// on the number of comparisons affordable.
	//
	// If AssumedCompareCost <= 0, a default of 1.0 is used.
	AssumedCompareCost float64
}

// EngineConfig is a tagged configuration for engine selection.
//
// The intent is a single, uniform entrypoint (`Boundsort`) for
// tests/benchmarks/selection while keeping the canonical engine functions
// (`AdjacentSwapBounded...`, `BoundedQuickSort`, `BoundedHeapSort`) as the
// primary API.
//
// Configuration is explicit and type-checked (no generic "options bag"):
//   - `Kind` selects the engine family
//   - The corresponding sub-config struct carries only the parameters meaningful
//     to that engine (e.g., heap-sort's top-k objective).
type EngineConfig struct {
	Kind         EngineKind
	AdjacentSwap AdjacentSwapConfig
	HeapSort     HeapSortConfig
	Adaptive     AdaptiveConfig
}

// ErrUnknownEngine indicates EngineConfig.Kind is not a recognized engine.
var ErrUnknownEngine = errors.New("unknown engine")

// Boundsort runs a selected ordering engine under a budget and returns an anytime
// result plus a receipt.
//
// This is the uniform dispatch entrypoint; it calls the canonical engine
// functions in this package.
func Boundsort[T any](cfg EngineConfig, items []T, before BeforeFunc[T], b Budget) ([]T, Receipt, bool, error) {
	switch cfg.Kind {
	case EngineAdjacentSwap:
		return AdjacentSwapBoundedWithReceiptMode(items, before, b, cfg.AdjacentSwap.ReceiptMode, cfg.AdjacentSwap.SwapCost)
	case EngineBoundedQuickSort:
		return BoundedQuickSort(items, before, b)
	case EngineBoundedHeapSort:
		return BoundedHeapSort(items, cfg.HeapSort.K, before, b)
	case EngineAdaptive:
		kind, heapK := chooseAdaptiveEngine(len(items), b.Remaining(), cfg)

		// Resolve to a concrete engine by rewriting cfg, then recurse once through
		// the canonical dispatch path.
		//
		// Guard: chooseAdaptiveEngine must never return EngineAdaptive. If it ever
		// does (bug or future change), fail safely while preserving Guarantee A.
		if kind == EngineAdaptive {
			out := append([]T(nil), items...)
			var receipt Receipt
			receipt.Stop = "error"
			receipt.Seal()
			return out, receipt, false, ErrUnknownEngine
		}

		resolved := cfg
		resolved.Kind = kind
		if kind == EngineBoundedHeapSort {
			resolved.HeapSort.K = heapK
		}
		return Boundsort(resolved, items, before, b)
	default:
		// Preserve Guarantee A even on configuration error.
		out := append([]T(nil), items...)
		var receipt Receipt
		receipt.Stop = "error"
		receipt.Seal()
		return out, receipt, false, ErrUnknownEngine
	}
}

// chooseAdaptiveEngine selects a concrete engine deterministically.
//
// Mathematical motivation (comparison model):
// - Quicksort expected comparisons: ~ 2 n ln(n) (randomized / average-case model)
// - Heap top-k: build heap ~ O(n), extract k ~ O(k log2 n)
// - Adjacent-swap: anytime progress under tight budgets; guarantees B/C/D apply only there.
//
// The selector uses remainingBudget / assumedCompareCost as an approximate upper
// bound on affordable comparisons. It does not perform any comparisons itself.
func chooseAdaptiveEngine(n int, remainingBudget float64, cfg EngineConfig) (kind EngineKind, heapK int) {
	if n <= 1 {
		return EngineAdjacentSwap, 0
	}

	// Resolve objective / k.
	k := cfg.Adaptive.TopK
	if k <= 0 {
		k = cfg.HeapSort.K
	}

	// If top-k is explicitly requested (or implied), use heap-based engine.
	if (cfg.Adaptive.Objective == AdaptiveObjectiveTopK && k > 0) || (cfg.Adaptive.Objective == AdaptiveObjectiveUnspecified && k > 0) {
		return EngineBoundedHeapSort, k
	}

	// Convert budget to comparable "comparison count" via caller-supplied estimate.
	cc := cfg.Adaptive.AssumedCompareCost
	if cc <= 0 {
		cc = 1.0
	}
	maxCmp := remainingBudget / cc

	// Small n: adjacent swap is simple, stable, and has strong anytime properties.
	if n <= 32 {
		return EngineAdjacentSwap, 0
	}

	// Tight budgets: prefer adjacent swap for its incremental global progress.
	// (A few passes worth of comparisons.)
	if maxCmp <= float64(4*n) {
		return EngineAdjacentSwap, 0
	}

	// If budget likely supports completion, prefer quicksort for efficiency.
	qsExpected := 2.0 * float64(n) * math.Log(float64(n)) // natural log
	if maxCmp >= qsExpected {
		return EngineBoundedQuickSort, 0
	}

	// Otherwise, fall back to adjacent swap for anytime behavior.
	return EngineAdjacentSwap, 0
}
