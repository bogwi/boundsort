# Boundsort: Budget-Governed Ordering with Receipts (Concept Note)
## *An idea document of how the boundsort framework was conceived initially. Kept for historical reference.*

Boundsort is a **pattern** for producing an ordering (or partial ordering) of items when the *act of ordering* has a measurable, limited cost (time, CPU, money, energy, quota, "gas", external calls, etc.).

Instead of treating sorting as a "free" primitive that either completes or times out, Boundsort treats ordering as **metered work** and makes three things first-class:

- **A budget**: operations consume cost; the algorithm may stop early by design.
- **An anytime result**: if interrupted/exhausted, return the best ordering achieved so far (not an error).
- **A receipt**: an auditable trace of what work was done and why it stopped.

This note separates what can be **proven** from what is a **hypothesis** and from what is **future architecture**.

---

## 1) Motivation: why "bounded ordering" exists as a real need

Many production systems rank or order objects where the *comparison* is not constant-time:

- comparisons call out to models / risk engines / compliance checks
- comparisons require cache lookups (hit/miss costs differ)
- swaps correspond to physical/logical side effects (queue reshaping, transactional re-plans)
- the system must obey strict p99 SLAs and degrade gracefully under load

In these regimes, "just sort fully" can be the wrong objective. The objective becomes:

> **Maximize utility of the returned order subject to a cost budget, and produce a receipt explaining the spend.**

---

## 2) Definitions (what we mean, precisely)

### Items, order, and utility
- We have a list of $n$ items $x_0,\dots,x_{n-1}$.
- There is some target ordering objective (e.g., descending score, stable ordering under a comparator, top‑$k$ correctness, etc.).
- Define a **utility function** $U(\pi)$ that measures the value of returning permutation $\pi$ of the items (domain-specific).

Boundsort does **not** assume a single universal utility function; it requires you to state what "useful partial order" means in your domain.

### Comparator
We assume a comparator that can be expensive:

- **Comparator**: `cmp(a, b) -> (aBeforeB bool, meta)`  
  The `meta` may include an estimated cost or evidence (cache hit, remote call, etc.). The comparator may be *pure* or *stateful* (discouraged unless carefully audited).
  - Optional: provide a **conservative upper bound** on comparison cost (based only on cheap, pre-comparison information). This enables preflight decisions that avoid executing an unaffordable expensive comparison while preserving the audit/cost model.

### Budget
- **Budget**: a resource cap tracked by a deterministic cost model.
- **Charge**: each operation consumes an amount; when exhausted, the algorithm must stop.

Conceptually:

```go
type Budget interface {
  Charge(cost float64) bool     // true if still within budget after charge
  Remaining() float64
}
```

### Receipt (audit trail)
The receipt is the minimum artifact that makes "bounded computation" *operationally acceptable*:

- total cost consumed
- sequence of charged events (compare, swap, cache miss, remote call, etc.)
- stop reason: exhausted budget vs completed vs comparator error
- optional: tamper-evident signing, hashes of inputs/outputs (future architecture)

Conceptually:

```go
type ReceiptEvent struct {
  Kind string  // "compare", "swap", "cache_miss", ...
  Cost float64
  Note string  // optional human/debug note; avoid sensitive payloads
}

type Receipt struct {
  TotalCost float64
  Events    []ReceiptEvent
  Stop      string // "completed", "budget_exhausted", "error"
}
```

---

## 3) Proven guarantees (true regardless of domain)

These guarantees apply to a simple and explicit baseline engine: an **adjacent-swap ordering loop** (bubble-sort-like) that charges budget per event and may stop early.

### Guarantee A: Safe partial result
At any stopping point (budget exhaustion, interrupt, error), the algorithm returns:

- a permutation of the input items (no loss/duplication)
- a receipt describing the work performed up to the stop point

This is trivial but crucial: bounded ordering is valuable only if partial results are *safe to consume*.

### Guarantee B: Monotonic improvement in inversion count for adjacent swaps
For a strict weak ordering comparator (or total order on keys) and an engine that only swaps adjacent out-of-order pairs:

- Each swap reduces the inversion count by **at least 1**.
- Therefore, the inversion count is **non-increasing** over time and strictly decreases with each swap.

This provides a minimal "progress" property: more budget never makes the result worse in the sense of inversions.

### Guarantee C: Sorted suffix after a completed pass (not mid-pass)
For the adjacent-swap engine, after completing a **full pass** over indices \(0..m-1\):

- the maximum element (under the comparator) among indices \(0..m\) is placed at position \(m\)
- equivalently: you have established at least one element in its final position

If you also maintain the classic **last-swap index** optimization, then after a completed pass:

- all positions strictly beyond `lastSwap` will never change again under this engine
- i.e., the engine establishes a **fixed suffix** once it finishes a pass and observes no swaps beyond a point

**Important caveat**: if the budget is exhausted **mid-pass**, you do *not* get a guarantee that "the tail is sorted." You only have the monotonic inversion property and whatever domain-specific evidence your receipt provides.

### Guarantee D: Stability under strict "swap only on greater-than"
If the comparator is based on a key and the engine swaps only when `key[i] > key[i+1]` (not `>=`), then the adjacent-swap engine is **stable** with respect to equal keys.

---

## 4) Non-guarantees (explicitly *not* promised)

Boundsort does **not** automatically guarantee any of the following without additional design (current codebase status is in parenthesis):

- **Top‑k correctness** under early stopping (while `BoundedHeapSort` supports top‑k extraction, it can stop mid-heap construction or mid-extraction, so correctness is not guaranteed if budget is exhausted before completion)
- **Approximation ratio** or regret bounds vs an optimal full ranking (the codebase provides measurement metrics like `computeTopKCorrectness` and `computeKendallTau` for evaluation, but no engines provide formal approximation guarantees)
- **Deterministic results** if the budget policy is nondeterministic (e.g., random adjustment) (the `Policy` interface encourages deterministic implementations and `SimplePolicy` is deterministic, but the framework does not enforce determinism; a nondeterministic policy will produce nondeterministic results)
- **Truthfulness** if cost estimates are adversarial or manipulated (budgets track reported costs from comparators, not actual costs; adversarial comparators can manipulate budget accounting by underreporting or overreporting costs, as documented in `TestAdversarialCostEstimates`)

If your use case needs any of these, they must be stated and engineered as explicit requirements.

---

## 5) Hypotheses

These are the ambitious claims worth testing; they are intentionally labeled as hypotheses.

### Hypothesis H1: Utility-per-cost can dominate "efficient" full sorts under interruption
In systems where ordering may be interrupted at arbitrary times, adjacent-swap engines may produce higher **anytime utility** \(U(\pi)\) per unit cost than divide-and-conquer sorts, because progress is global and incremental rather than "batched."

This is not universally true; it depends on:
- what "utility" means (top‑k vs global order)
- the cost profile (comparison cost dominates? swaps expensive?)
- data distribution (nearly sorted? heavy-tailed scores?)

### Hypothesis H2: Receipts reduce operational risk and improve debuggability
Providing a receipt makes bounded ordering acceptable for:
- SLA enforcement and "why didn’t we fully rank?"
- chargeback and cost attribution
- compliance/audit narratives

### Hypothesis H3: Policy-driven budgets can stabilize tail latencies
A budget policy informed by real system signals (queue depth, CPU load, time remaining in a tick) can make ranking pipelines more predictable than "run until timeout."

**Note**: a random budget adjuster is a demo tool, not an audit-friendly policy.

---

## 6) Minimal baseline engine (illustrative, technically correct)

This is not "the product"; it’s a correctness baseline used to reason about bounded ordering.

Key rules:
- charge budget for **every** compare and swap (or whatever events you model)
- stop immediately when charge fails
- emit a receipt (even if you choose to keep it minimal at first)

```go
// AdjacentSwapBounded is a baseline "anytime ordering" engine.
// It is intentionally simple: swap adjacent out-of-order pairs until budget is exhausted.
func AdjacentSwapBounded[T any](
  items []T,
  before func(a, b T) (aBeforeB bool, cost float64, err error),
  b Budget,
) (out []T, receipt Receipt, completed bool, err error) {
  out = append([]T(nil), items...)
  // Pseudocode sketch (not complete code):
  // - out := clone(items)
  // - for pass := 0; pass < n; pass++:
  //     swapped := false; lastSwap := 0
  //     for i := 0; i < n-1-pass; i++:
  //       ok, c, err := before(out[i], out[i+1])      // comparison
  //       if err != nil { receipt.Stop="error"; return }
  //       if !b.Charge(c) { receipt.Stop="budget_exhausted"; return }
  //       receipt.TotalCost += c; receipt.Events = append(receipt.Events, ...)
  //
  //       if !ok {                                     // out[i] should come after out[i+1]
  //         out[i], out[i+1] = out[i+1], out[i]        // adjacent swap
  //         swapped = true; lastSwap = i
  //         // Optionally charge an explicit swap cost (may differ from compare cost).
  //       }
  //     if !swapped { receipt.Stop="completed"; return out, receipt, true, nil }
  // - receipt.Stop="completed"; return out, receipt, true, nil
  return out, receipt, false, nil
}
```

This engine is primarily useful because it makes the guarantees in §3 concrete and testable.

---

## 7) Future architecture (*implemented*)

The serious contribution is not sorting; it’s a **budgeted execution framework for ordering**.

### Library surface (core abstractions)
- **Comparator**:
  - returns a decision + measured/estimated cost + optional evidence
  - supports caching and memoization of pairwise comparisons (where valid)
- **Budget**:
  - deterministic accounting
  - supports "remaining time in tick" style budgets and hard ceilings
- **Receipt**:
  - append-only event log of charged operations
  - optionally tamper-evident (hash chain + signature) when required
- **Policy**:
  - maps system context → budget parameters (limit, per-op multipliers, stop thresholds)
  - must be deterministic given logged inputs if auditability is a goal

### Engines (multiple, chosen per objective)
Boundsort should be a family of engines, not one algorithm:

- **Adjacent-swap bounded**: strong monotonic progress, stable, simple receipts.
- **Bounded top‑k**: aims for top‑k correctness under budget (often more useful than global order).
- **Bounded selection / partial sort**: returns a partition or a partially ordered prefix.
- **Hybrid strategies**: start with sampling / scoring, then spend remaining budget on refinement.

### Transactional semantics (when swaps mean side effects)
If "swap" corresponds to real actions (reordering jobs that imply allocations, executing trades, etc.), then the engine must support:
- idempotent operations
- compensation/rollback
- atomic audit logging (receipt is written before side effects or with a two-phase pattern)

---

## 8) Evaluation plan (how to make the idea defensible)

To publish this as more than a thought experiment, the project needs a clear, reproducible evaluation.

### Benchmarks should report
- **Utility vs budget curves**: $U(\pi)$ as a function of spent cost
- **Cost determinism**: same inputs + same policy → same receipt
- **Tail latency stability**: p95/p99 under load with bounded ordering vs unbounded sorting with timeouts
- **Comparator cost realism**: synthetic + real workloads (cache hit/miss, remote latency distributions)

### Baselines to compare against
- full `sort.Slice` on precomputed scores
- top‑k via heap (when top‑k is the objective)
- quickselect/partial sort variants
- "run-until-timeout" naive approach (common in practice)

### Failure modes to test
- budget exhaustion mid-pass (guarantee boundaries)
- comparator errors and retries (receipt semantics)
- adversarial cost estimates (if costs are estimated, not measured)

---

## 9) Positioning (what this is, and what it is not)

- **Boundsort is not** a claim that sorting is secretly good.
- **Boundsort is** a proposal that "ordering under a budget" should be a first-class, auditable primitive—especially when comparisons/swaps are expensive or have external meaning.


