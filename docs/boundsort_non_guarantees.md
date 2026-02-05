# Engineering Non-Guarantees as Explicit Requirements

This document presents what we think of the usefulness and feasibility of converting the four current non-guarantees into explicit guarantees or requirements, and the conclusions we reached.

## Design Philosophy Context

Boundsort's core philosophy (from `boundsort_idea.md`):
- **Budget-governed ordering** with graceful degradation
- **Anytime behavior**: safe partial results at any stopping point
- **Auditability**: receipts provide transparency
- **Framework flexibility**: multiple engines for different objectives
- **Domain-agnostic**: no single universal utility function

The current guarantees (A-D) are **proven, minimal, and domain-independent**. They provide safety and progress properties without making assumptions about what "good ordering" means.

---

## 1. Top‑k Correctness Under Early Stopping

### Current State
- `BoundedHeapSort` can stop mid-heap construction or mid-extraction
- No guarantee that partial results contain correct top-k elements
- Top-k correctness only when `completed=true`

### Feasibility Analysis

**Option A: Only return results when top-k is correct**
- **Feasibility**: High
- **Implementation**: Refuse to return partial results; only return when heap construction AND extraction complete
- **Trade-off**: Conflicts with anytime behavior - defeats the purpose of graceful degradation
- **Usefulness**: Low - users lose the ability to get partial results under tight budgets

**Option B: Weaker guarantee - "Best-effort top-k"**
- **Feasibility**: Medium
- **Implementation**: Provide a guarantee like "if budget allows completion of heap construction, the result contains at least the top-k elements from the partially constructed heap"
- **Trade-off**: Complex to state precisely; may not be useful
- **Usefulness**: Medium - depends on domain needs

**Option C: New engine with incremental top-k guarantees**
- **Feasibility**: High (as a new engine)
- **Implementation**: Design a new engine (e.g., bounded selection algorithm) that provides incremental top-k correctness
- **Trade-off**: Maintains framework flexibility
- **Usefulness**: High - mentioned in `boundsort_idea.md` §7 as "Bounded top‑k: aims for top‑k correctness under budget"

### Solution

Making top-k correctness a framework-level guarantee is doubtful. It would break anytime behavior, as different use cases have different needs—some want partial results, others need correctness.

We concluded that this may be implemented as a specialized engine (Option C). This maintains framework flexibility and aligns with our design philosophy: "Boundsort should be a family of engines, not one algorithm."

**Future work**: We may implement a `BoundedTopK` engine that provides incremental top-k correctness guarantees, similar to how `AdjacentSwapBounded` provides guarantees B/C/D.

---

## 2. Approximation Ratio / Regret Bounds

### Current State
- No formal approximation guarantees
- Measurement tools exist (`computeTopKCorrectness`, `computeKendallTau`) for evaluation
- Engines provide no theoretical bounds on quality vs optimal ranking

### Feasibility Analysis

**Option A: Provide domain-agnostic approximation bounds**
- **Feasibility**: Very Low
- **Reason**: Approximation quality depends on:
  - The utility function (which is domain-specific)
  - Data distribution
  - Budget allocation strategy
  - Comparator cost structure
- **Trade-off**: Would require making assumptions about utility functions
- **Usefulness**: Low - bounds would be too weak to be meaningful

**Option B: Provide engine-specific bounds under assumptions**
- **Feasibility**: Medium (theoretical work)
- **Implementation**: 
  - For adjacent-swap: "inversion count reduction per unit cost" bounds
  - For heap: "top-k approximation under budget constraints" (if heap completes)
  - Requires formal analysis and assumptions
- **Trade-off**: Bounds would be conditional on assumptions users may not meet
- **Usefulness**: Medium - useful for some domains, misleading for others

**Option C: Document measurement tools and let users evaluate**
- **Feasibility**: Already done
- **Implementation**: Current state - provide tools, let users measure
- **Trade-off**: No false promises
- **Usefulness**: High - users can evaluate for their specific domain

### Solution

Making approximation ratio a framework-level guarantee is not viable. Approximation quality is fundamentally domain-dependent, and our framework explicitly avoids assuming a universal utility function. Providing weak or conditional bounds could mislead users.

We concluded that enhancing documentation (Option C) is the appropriate approach. Measurement tools already allow users to evaluate for their specific needs, which aligns with our design: "Boundsort does not assume a single universal utility function."

**Future work**: We may enhance documentation with:
- Guidance on using measurement tools (`computeTopKCorrectness`, `computeKendallTau`)
- Examples of how to evaluate approximation quality for specific domains
- References to theoretical work on bounded sorting (if available)

---

## 3. Deterministic Results (Policy Enforcement)

### Current State
- `Policy` interface encourages determinism via documentation
- `SimplePolicy` is deterministic
- Framework does not enforce determinism
- Nondeterministic policies produce nondeterministic results

### Feasibility Analysis

**Option A: Compile-time enforcement**
- **Feasibility**: Impossible in Go
- **Reason**: Go has no way to enforce interface contracts at compile time
- **Trade-off**: N/A

**Option B: Runtime enforcement via testing**
- **Feasibility**: Medium
- **Implementation**: 
  - Add `Policy.VerifyDeterministic(ctx1, ctx2)` method
  - Test suite checks determinism
  - Runtime checks in debug mode
- **Trade-off**: Performance cost; only catches violations, doesn't prevent them
- **Usefulness**: Medium - helps catch bugs but doesn't guarantee correctness

**Option C: Stronger documentation + optional verification**
- **Feasibility**: High
- **Implementation**:
  - Make determinism requirement explicit in interface docs
  - Provide `VerifyPolicyDeterminism` helper function
  - Add to test suite as a check
- **Trade-off**: No performance cost; maintains flexibility
- **Usefulness**: High - guides users without breaking flexibility

**Option D: Remove Policy interface, only allow deterministic implementations**
- **Feasibility**: High
- **Implementation**: Make `SimplePolicy` the only policy type
- **Trade-off**: Breaks extensibility - users can't implement custom policies
- **Usefulness**: Low - too restrictive

### Solution

Enforcing determinism at the framework level is impractical. Compile-time enforcement is impossible in Go, and runtime enforcement would be expensive. While determinism is important for auditability, some use cases might legitimately want nondeterministic policies (e.g., randomized load balancing).

We concluded that strengthening documentation and providing verification tools (Option C) is the appropriate approach. This guides users toward best practices without breaking flexibility, and the current approach (documentation + deterministic default) appears appropriate.

**Future work**: 
- Add explicit determinism requirement to `Policy` interface documentation
- Provide `VerifyPolicyDeterminism(p Policy, testCases []SystemContext) error` helper
- Add determinism checks to test suite

---

## 4. Truthfulness (Cost Verification)

### Current State
- Budgets track **reported costs** from comparators, not actual costs
- Adversarial comparators can manipulate budget accounting
- Test `TestAdversarialCostEstimates` documents this limitation

### Feasibility Analysis

**Option A: Independent cost measurement**
- **Feasibility**: Very Low
- **Reason**: Requires:
  - Instrumentation of all comparison operations
  - Domain knowledge of what "actual cost" means (time? CPU? money? energy?)
  - Ability to measure costs independently of comparator
- **Trade-off**: Fundamentally changes the architecture; comparators would need to be instrumented
- **Usefulness**: Would be useful but requires major redesign

**Option B: Cost verification callbacks**
- **Feasibility**: Medium
- **Implementation**:
  - Add `CostVerifier func(operation string, reportedCost float64) (actualCost float64, err error)` to engine config
  - Engines call verifier after each operation
  - Budget tracks verified costs
- **Trade-off**: Adds complexity; requires users to implement verification
- **Usefulness**: High - enables truthfulness when needed

**Option C: Evidence-based verification**
- **Feasibility**: Medium
- **Implementation**:
  - Comparators already return `Evidence` (cache hit, latency, etc.)
  - Add `Budget.VerifyCost(cost float64, evidence *Evidence) bool` method
  - Engines can verify costs match evidence
- **Trade-off**: Still relies on comparator honesty for evidence
- **Usefulness**: Medium - helps but doesn't solve adversarial case

**Option D: Document limitation, provide tools for trusted environments**
- **Feasibility**: Already done
- **Implementation**: Current state - document limitation, provide evidence
- **Trade-off**: No false promises
- **Usefulness**: High - honest about limitations

### Solution

Making truthfulness a universal guarantee is not viable. Truthfulness requires domain-specific knowledge (what is "actual cost"?), and the framework cannot independently verify costs without instrumentation. Making this a guarantee would require major architectural changes.

We concluded that providing optional verification mechanisms (Option B or C) could be valuable for trusted environments. This aligns with our design: provide tools, let users choose based on their threat model.

**Future work**: We may add optional cost verification:
- `EngineConfig.CostVerifier func(reportedCost float64, evidence *Evidence) (verifiedCost float64, err error)`
- Or enhance `Evidence` to include verifiable metrics (timestamps, cache status)
- Document when verification is needed vs when reported costs are sufficient

---

## Summary: Framework-Level Guarantees vs. Engine-Level Guarantees

### Key Insight

The current design correctly separates:
- **Framework-level guarantees** (A): Universal, minimal, domain-independent
- **Engine-level guarantees** (B, C, D): Specific to engine algorithms
- **Non-guarantees**: Explicitly documented limitations

### Conclusions by Category

| Non-Guarantee | Make Framework Guarantee? | Make Engine Guarantee? | Provide Tools? |
|--------------|---------------------------|------------------------|----------------|
| Top‑k correctness | Unlikely | May be implemented (new engine) | Yes |
| Approximation ratio | Not viable | Possibly (document bounds) | Yes (existing) |
| Deterministic results | Impractical | N/A | Yes (verification) |
| Truthfulness | Not viable | N/A | Yes (optional) |

### Design Principles

Our evaluation led us to these principles:

1. **Maintain anytime behavior**: Don't break graceful degradation
2. **Preserve flexibility**: Framework supports multiple engines for different needs
3. **Be honest about limitations**: Don't make promises that can't be kept
4. **Provide tools, not guarantees**: Let users evaluate for their domain
5. **Engine-specific guarantees**: Some properties are algorithm-specific, not universal

### Conclusion

We concluded that the current approach is appropriate: non-guarantees should remain non-guarantees at the framework level. However, the framework can:

1. **Provide specialized engines** that offer stronger guarantees (e.g., top-k correctness engine)
2. **Provide verification tools** that help users achieve guarantees in their specific contexts
3. **Enhance documentation** to guide users on when and how to achieve these properties

This maintains the framework's flexibility while enabling users to achieve stronger guarantees when needed through:
- Engine selection (choose engine with desired guarantees)
- Tool usage (verification, measurement)
- Domain-specific implementation (trusted comparators, deterministic policies)

