## Boundsort architecture (codebase map)

This document is meant to be a **single-page map** of how the Boundsort framework fits together at a code level.

### Architecture diagram (Mermaid)

```mermaid
flowchart LR
  %% =========================
  %% Call site / userland
  %% =========================
  subgraph U["Call site (your application)"]
    Items[("items []T")]
    Cfg[EngineConfig]
    Before["BeforeFunc / Comparator logic"]
    UB["CompareUpperBound (optional)"]
    Pol["Policy (optional)"]
    Ctx["SystemContext (optional)"]
    B[Budget implementation]
  end

  %% =========================
  %% Composition helpers
  %% =========================
  subgraph H["Composition helpers (optional)"]
    PCUB["PolicyCompareUpperBound<br/>(scale upper bound via policy)"]
    WPF["WithPreflightBefore / WithPreflightComparator<br/>(deny unaffordable compares)"]
    CC["CachedComparator (optional memoization)"]
  end

  %% =========================
  %% Core dispatch
  %% =========================
  subgraph D["Core dispatch"]
    BS["Boundsort(cfg, items, before, budget)"]
    ASEL["chooseAdaptiveEngine<br/>(deterministic selection)"]
  end

  %% =========================
  %% Engines
  %% =========================
  subgraph E["Engines (pure functions, budget-aware)"]
    AS["AdjacentSwapBounded<br/>AdjacentSwapBoundedWithReceiptMode"]
    QS[BoundedQuickSort]
    HS["BoundedHeapSort (k=top-k or full)"]
  end

  %% =========================
  %% Budget and receipt
  %% =========================
  subgraph R["Audit layer"]
    RCPT["Receipt<br/>Events + TotalCost + Stop"]
    HC["Hash chain<br/>(incremental per event)"]
    SEAL["Seal() binds Stop"]
    VER["Verify() / tamper-evidence"]
    SIGN["Sign(privateKey)"]
    VSIG["VerifySignature(publicKey)"]
  end

  %% =========================
  %% Relationships
  %% =========================
  Pol --> PCUB
  Ctx --> PCUB
  UB --> PCUB
  PCUB --> WPF

  Before --> CC
  CC --> WPF

  B --> WPF
  WPF --> BS

  Items --> BS
  Cfg --> BS
  B --> BS

  BS -->|cfg.Kind| AS
  BS -->|cfg.Kind| QS
  BS -->|cfg.Kind| HS
  BS -->|EngineAdaptive| ASEL
  ASEL --> BS

  %% Engines consume budget + comparator and produce (out, receipt, completed, err)
  BS --> RCPT
  AS --> RCPT
  QS --> RCPT
  HS --> RCPT

  RCPT --> HC
  HC --> SEAL
  RCPT --> VER
  RCPT --> SIGN
  RCPT --> VSIG
```

### Block descriptions (what each part is responsible for)

- **Call site**
  - Provide `items`, a comparator (`BeforeFunc[T]`), a `Budget`, and an engine selection (`EngineConfig`).
  - Optionally compose a `Policy` + `CompareUpperBound` to preflight comparisons.

- **Composition helpers**
  - **`PolicyCompareUpperBound`**: uses a `Policy` + `SystemContext` to produce scaled compare bounds (via `BudgetParameters.CompareMultiplier`) and a reproducible input log.
  - **`WithPreflightBefore` / `WithPreflightComparator`**: a conservative "guard" that can refuse to execute a known-unaffordable expensive comparison by returning `cost = +Inf`, which engines interpret as immediate budget exhaustion.
  - **`CachedComparator`**: optional memoization for `Comparator[T]` style call sites.

- **Core dispatch**
  - **`Boundsort`**: a uniform entrypoint that dispatches to the selected engine without allocating engine objects.
  - **`chooseAdaptiveEngine`**: deterministic selector used by `EngineAdaptive`; it chooses a concrete engine based on input size, remaining budget, and objective hints.

- **Engines**
  - **Adjacent-swap family**: strongest anytime semantics and the extra engine-specific guarantees.
  - **BoundedQuickSort**: faster average-case completion when budget allows.
  - **BoundedHeapSort**: supports full ordering or top‑k extraction.

- **Audit layer (Receipt)**
  - **`Receipt.AppendEvent()`** maintains an **incremental hash chain**; `Verify()` recomputes integrity.
  - **`Seal()`** produces the final digest that **binds `Stop`**.
  - Optional signing/verification: `Sign()` and `VerifySignature()` support RSA/ECDSA/Ed25519.


