package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	mrand "math/rand"
	"time"

	"github.com/bogwi/boundsort"
)

// Contract models a unit of economic work with value, risk, and priority.
type Contract struct {
	ID       string
	Value    float64 // total expected gain
	Risk     float64 // failure risk (0–1)
	Priority float64 // computed dynamically (higher is better)
}

// ComputePriority updates contract priority (higher is better).
func (c *Contract) ComputePriority() {
	if c.Risk <= 0 {
		c.Priority = c.Value * 10 // arbitrary large if zero/negative risk
		return
	}
	c.Priority = c.Value / c.Risk
}

func main() {
	// Deterministic synthetic workload (stable demo output).
	rng := mrand.New(mrand.NewSource(1))

	contracts := make([]Contract, 0, 50)
	for i := range 50 {
		value := 100 + rng.Float64()*1900 // [100, 2000)
		risk := 0.05 + rng.Float64()*0.45 // [0.05, 0.50)
		c := Contract{
			ID:    fmt.Sprintf("C-%03d", i+1),
			Value: value,
			Risk:  risk,
		}
		c.ComputePriority()
		contracts = append(contracts, c)
	}

	// Policy decides the per-cycle budget deterministically from system context.
	// (This is the "adaptive budget" part, but it’s explicit + auditable.)
	policy := boundsort.NewSimplePolicy(
		6000.0,              // baseLimit
		1.25,                // compareMultiplier (we apply it to both: cost + preflight bound)
		1.0,                 // swapMultiplier
		0.0,                 // stopThreshold (not used by engines currently)
		50*time.Millisecond, // timeLimit (used only if you choose a TimeBasedBudget)
	)
	ctx := boundsort.SystemContext{
		QueueDepth:    5,
		CPULoad:       0.20,
		TimeRemaining: 50 * time.Millisecond,
	}

	params := policy.DetermineBudget(ctx)
	inputLog := policy.LogInput(ctx)

	// Budget: explicit cost cap. (We use SimpleBudget for deterministic accounting.)
	b := boundsort.NewSimpleBudget(params.Limit)

	// Cheap conservative upper bound for preflight:
	// "high-risk comparisons are expensive (e.g. remote risk check)".
	baseUpper := func(a, c Contract) (float64, bool) {
		if a.Risk > 0.35 || c.Risk > 0.35 {
			return 5.0, true
		}
		return 1.0, true
	}
	upper := boundsort.ScaleCompareUpperBound(baseUpper, params.CompareMultiplier)

	// ComparatorResult-style comparator (so we can demonstrate CachedComparator + Evidence).
	baseComparator := func(a, c Contract) boundsort.ComparatorResult {
		// Order by descending Priority (higher is better), tie-break by ID for determinism.
		before := a.Priority > c.Priority || (a.Priority == c.Priority && a.ID < c.ID)

		cost := 1.0
		source := "local"
		if a.Risk > 0.35 || c.Risk > 0.35 {
			cost = 5.0
			source = "remote"
		}

		// Apply policy multiplier to the *actual cost model* as well.
		cost = cost * params.CompareMultiplier

		return boundsort.ComparatorResult{
			BeforeB: before,
			Cost:    cost,
			Evidence: &boundsort.Evidence{
				Source: source,
			},
			Error: nil,
		}
	}

	cached := boundsort.NewCachedComparator(baseComparator)

	// Adapt Comparator[T] → BeforeFunc[T] (engines consume BeforeFunc).
	before := func(a, c Contract) (bool, float64, error) {
		res := cached.Compare(a, c)
		return res.BeforeB, res.Cost, res.Error
	}

	// Add preflight guard: if remaining budget < upper bound, avoid running the comparator at all.
	before = boundsort.WithPreflightBefore(b, before, upper)

	// Run with the uniform dispatcher. EngineAdaptive deterministically chooses an engine
	// based on input size, remaining budget, and objective hints.
	cfg := boundsort.EngineConfig{
		Kind: boundsort.EngineAdaptive,
		AdjacentSwap: boundsort.AdjacentSwapConfig{
			ReceiptMode: boundsort.ReceiptModeFull,
			SwapCost:    0,
		},
		Adaptive: boundsort.AdaptiveConfig{
			Objective:          boundsort.AdaptiveObjectiveFullOrder,
			AssumedCompareCost: 1.0,
		},
	}

	out, receipt, completed, err := boundsort.Boundsort(cfg, contracts, before, b)
	if err != nil {
		panic(err)
	}

	// Framework guarantee A: safe partial result (always a permutation).
	seenIn := make(map[string]int, len(contracts))
	for _, c := range contracts {
		seenIn[c.ID]++
	}
	seenOut := make(map[string]int, len(out))
	for _, c := range out {
		seenOut[c.ID]++
	}
	if len(seenIn) != len(seenOut) {
		panic("permutation check failed (different key set size)")
	}
	for id, n := range seenIn {
		if seenOut[id] != n {
			panic("permutation check failed (mismatched counts)")
		}
	}

	// Receipt integrity checks (tamper-evidence).
	if !receipt.Sealed || !receipt.Verify() {
		panic("receipt verification failed")
	}

	// Optional: sign the receipt (Ed25519) and verify the signature.
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	if err := receipt.Sign(priv); err != nil {
		panic(err)
	}
	ok, err := receipt.VerifySignature(pub)
	if err != nil || !ok {
		panic("receipt signature verification failed")
	}

	fmt.Println("policyInputLog:", inputLog)
	fmt.Println("completed:", completed)
	fmt.Println("stop:", receipt.Stop)
	fmt.Printf("totalCost: %.2f\n", receipt.TotalCost)
	fmt.Println("events:", len(receipt.Events))
	fmt.Println("cachedComparatorCacheEnabled:", true)

	fmt.Println("\nTop 10 by priority (desc):")
	for i := 0; i < 10 && i < len(out); i++ {
		c := out[i]
		fmt.Printf("  %s  priority=%.2f  value=%.0f  risk=%.2f\n", c.ID, c.Priority, c.Value, c.Risk)
	}
}
