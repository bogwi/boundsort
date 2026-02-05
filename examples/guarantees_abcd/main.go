package main

import (
	"fmt"
	"slices"

	"github.com/bogwi/boundsort"
)

// ComplianceCase is a toy "real-world" domain object:
// a compliance review queue where smaller Rank means "more urgent".
//
// In production, Rank might come from expensive checks (risk engine, sanctions lookup, etc.).
// Here we keep the example deterministic and focus on how to *use* Boundsort safely.
type ComplianceCase struct {
	ID   string
	Rank int // smaller is better (rank 1 is highest priority)
}

func beforeRankAscendingStable(a, b ComplianceCase) (bool, float64, error) {
	// Stable adjacent-swap behavior (Guarantee D) requires "swap only if a.Rank > b.Rank".
	// In the BeforeFunc shape, that corresponds to returning true when a should
	// come before b, including equality (a.Rank == b.Rank).
	//
	// Cost model: each comparison costs 1 "unit" (could be ms, tokens, dollars, etc.).
	return a.Rank <= b.Rank, 1.0, nil
}

func inversionCountByRank(items []ComplianceCase) int {
	inv := 0
	for i := range items {
		for j := i + 1; j < len(items); j++ {
			if items[i].Rank > items[j].Rank {
				inv++
			}
		}
	}
	return inv
}

func mustPermutationByID(in, out []ComplianceCase) {
	if len(in) != len(out) {
		panic("permutation check failed: length mismatch")
	}
	inCount := make(map[string]int, len(in))
	for _, it := range in {
		inCount[it.ID]++
	}
	outCount := make(map[string]int, len(out))
	for _, it := range out {
		outCount[it.ID]++
	}
	if len(inCount) != len(outCount) {
		panic("permutation check failed: ID set mismatch")
	}
	for id, n := range inCount {
		if outCount[id] != n {
			panic("permutation check failed: ID multiplicity mismatch")
		}
	}
}

func stableOrderIDs(items []ComplianceCase, rank int) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		if it.Rank == rank {
			out = append(out, it.ID)
		}
	}
	return out
}

func runAdjacentSwap(items []ComplianceCase, budgetLimit float64, swapCost float64) (out []ComplianceCase, receipt boundsort.Receipt, completed bool) {
	b := boundsort.NewSimpleBudget(budgetLimit)
	out, receipt, completed, err := boundsort.AdjacentSwapBoundedWithReceiptMode(items, beforeRankAscendingStable, b, boundsort.ReceiptModeFull, swapCost)
	if err != nil {
		panic(err)
	}
	// The example wants receipts to be tamper-evident.
	if !receipt.Sealed || !receipt.Verify() {
		panic("receipt verification failed")
	}
	return out, receipt, completed
}

func main() {
	fmt.Println("Boundsort usage example: compliance review queue triage under a strict budget")
	fmt.Println("Engine: AdjacentSwapBoundedWithReceiptMode (this engine family provides Guarantees A/B/C/D)")

	// ============================================================
	// Scenario setup
	// ============================================================
	//
	// Imagine these are compliance cases arriving in FIFO order. Rank is computed
	// by your domain (smaller Rank = more urgent). Some ranks tie, and FIFO should
	// be preserved among ties (stability).
	initial := []ComplianceCase{
		{ID: "KYC-101", Rank: 4},
		{ID: "KYC-102", Rank: 2},
		{ID: "KYC-103", Rank: 4}, // tie with KYC-101
		{ID: "KYC-104", Rank: 1},
		{ID: "KYC-105", Rank: 3},
		{ID: "KYC-106", Rank: 2}, // tie with KYC-102
		{ID: "KYC-107", Rank: 5},
	}

	fmt.Println("\nInitial queue (FIFO arrival order):")
	for _, c := range initial {
		fmt.Printf("  %s  rank=%d\n", c.ID, c.Rank)
	}

	// ============================================================
	// Tick-style usage: spend a small per-tick budget and keep the best-so-far order.
	//
	// This demonstrates a real usage pattern: graceful degradation under load.
	//
	// We set swapCost=0 to model swaps as "free" bookkeeping relative to comparisons.
	// That makes it easy to reason about "one full pass costs (n-1) comparisons".
	// ============================================================
	current := initial
	// Budgets are in "comparison cost units" (see beforeRankAscendingStable).
	// Tick 1: too small to complete a pass -> likely stops mid-pass.
	// Tick 2: exactly one full pass (n-1 comparisons) -> pass completes.
	// Tick 3: large budget -> completes.
	n := len(initial)
	tickBudgets := []float64{
		2,              // mid-pass exhaustion
		float64(n - 1), // exactly one full pass
		2000,           // completion
	}

	fmt.Println("\nTriage ticks:")
	prevInv := inversionCountByRank(current)
	tieRank := 2
	tieBefore := stableOrderIDs(current, tieRank)
	fmt.Printf("  starting inversions=%d (lower is better)\n", prevInv)

	var afterOnePass []ComplianceCase
	for tick, lim := range tickBudgets {
		out, receipt, completed := runAdjacentSwap(current, lim, 0.0)

		// Guarantee A: safe partial result at every stopping point.
		mustPermutationByID(current, out)

		// Guarantee B: each swap reduces inversion count, so more progress never makes inversions worse.
		// In this usage pattern, we feed the output back in as the next tick’s input.
		inv := inversionCountByRank(out)
		if inv > prevInv {
			panic(fmt.Sprintf("Guarantee B violated: inversions increased (prev=%d now=%d)", prevInv, inv))
		}

		// Guarantee D: stable relative order among equal ranks (FIFO within each rank bucket).
		tieAfter := stableOrderIDs(out, tieRank)
		if !slices.Equal(tieBefore, tieAfter) {
			panic("Guarantee D violated: equal-rank FIFO order changed")
		}

		fmt.Printf("  tick=%d budget=%.0f stop=%s completed=%v inversions=%d events=%d\n",
			tick+1, lim, receipt.Stop, completed, inv, len(receipt.Events))

		// Capture the state after the "exactly one pass" tick for Guarantee C checks.
		if tick == 1 {
			afterOnePass = out
		}

		prevInv = inv
		current = out
	}

	// ============================================================
	// Guarantee C: after a completed pass, there is a pass-level placement/suffix property.
	//
	// Here we show two practical consequences once you know a full pass completed:
	// - C1: the maximum Rank (worst/least urgent case) is moved to the end
	// - C2: the engine’s last-swap optimization tends to establish a suffix that won’t move again
	// ============================================================
	if afterOnePass == nil {
		panic("internal error: expected afterOnePass to be captured")
	}
	maxRank := initial[0].Rank
	for _, c := range initial[1:] {
		if c.Rank > maxRank {
			maxRank = c.Rank
		}
	}
	if afterOnePass[len(afterOnePass)-1].Rank != maxRank {
		panic("Guarantee C (C1) violated: expected worst rank at end after one completed pass")
	}
	fmt.Printf("\nC1: after one completed pass, worst rank (%d) is at the end\n", maxRank)

	// Demonstrate "fixed suffix" behavior empirically by comparing the order after one pass vs final.
	// (In the implementation, this comes from the last-swap optimization.)
	final := current
	commonSuffix := 0
	for i := range final {
		a := afterOnePass[len(final)-1-i]
		b := final[len(final)-1-i]
		if a.ID != b.ID {
			break
		}
		commonSuffix++
	}
	fmt.Printf("C2: common fixed suffix after the completed pass: %d/%d items\n", commonSuffix, len(final))

	// ============================================================
	// Final output preview (what the system would act on)
	// ============================================================
	fmt.Println("\nFinal triaged queue (rank ascending, stable within equal ranks):")
	for _, c := range final {
		fmt.Printf("  %s  rank=%d\n", c.ID, c.Rank)
	}
}
