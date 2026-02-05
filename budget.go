package boundsort

import (
	"math"
	"sync"
	"time"
)

// Budget tracks resource consumption and determines when to stop.
type Budget interface {
	Charge(cost float64) bool // true if still within budget after charge
	Remaining() float64
}

// SimpleBudget is a basic budget implementation.
// It is thread-safe and provides deterministic accounting.
type SimpleBudget struct {
	limit    float64
	consumed float64
	mu       sync.Mutex
}

// NewSimpleBudget creates a new budget with the given limit.
func NewSimpleBudget(limit float64) *SimpleBudget {
	return &SimpleBudget{limit: limit, consumed: 0}
}

// Charge attempts to charge the budget. Returns true if successful.
// Negative costs are treated as 0 (no-op) to prevent budget manipulation.
// NaN and Inf costs are handled explicitly: NaN is treated as 0, Inf causes immediate exhaustion.
// Thread-safe: uses mutex to ensure deterministic accounting in concurrent scenarios.
func (b *SimpleBudget) Charge(cost float64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	// Handle NaN: treat as 0 (no-op)
	if math.IsNaN(cost) {
		cost = 0
	}
	// Handle Inf: treat as exceeding budget
	if math.IsInf(cost, 0) {
		return false
	}
	if cost < 0 {
		cost = 0 // Prevent negative costs from increasing budget
	}
	if b.consumed+cost > b.limit {
		return false
	}
	b.consumed += cost
	return true
}

// Remaining returns the remaining budget.
// Thread-safe: uses mutex to ensure consistent reads in concurrent scenarios.
func (b *SimpleBudget) Remaining() float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.limit - b.consumed
}

// TimeBasedBudget is a budget that tracks remaining time in a tick.
// It supports both hard ceilings and time-based budgets.
type TimeBasedBudget struct {
	hardLimit    float64       // hard ceiling (absolute maximum)
	timeLimit    time.Duration // time remaining in tick
	startTime    time.Time
	consumed     float64
	timeConsumed time.Duration
	mu           sync.Mutex
}

// NewTimeBasedBudget creates a new time-based budget.
// hardLimit is the absolute maximum cost allowed.
// timeLimit is the maximum time allowed for operations.
func NewTimeBasedBudget(hardLimit float64, timeLimit time.Duration) *TimeBasedBudget {
	return &TimeBasedBudget{
		hardLimit: hardLimit,
		timeLimit: timeLimit,
		startTime: time.Now(),
		consumed:  0,
	}
}

// Charge attempts to charge the budget. Returns true if successful.
// Checks both hard limit and time limit.
func (b *TimeBasedBudget) Charge(cost float64) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	// Handle NaN/Inf same as SimpleBudget
	if math.IsNaN(cost) {
		cost = 0
	}
	if math.IsInf(cost, 0) {
		return false
	}
	if cost < 0 {
		cost = 0
	}

	// Check hard limit
	if b.consumed+cost > b.hardLimit {
		return false
	}

	// Check time limit
	elapsed := time.Since(b.startTime)
	if elapsed >= b.timeLimit {
		return false
	}

	// Charge successful
	b.consumed += cost
	b.timeConsumed = elapsed
	return true
}

// Remaining returns the remaining budget (minimum of hard limit and time-based budget).
func (b *TimeBasedBudget) Remaining() float64 {
	b.mu.Lock()
	defer b.mu.Unlock()

	// Calculate remaining based on hard limit
	hardRemaining := b.hardLimit - b.consumed
	if hardRemaining < 0 {
		hardRemaining = 0
	}

	// Calculate remaining time
	elapsed := time.Since(b.startTime)
	timeRemaining := b.timeLimit - elapsed
	if timeRemaining <= 0 {
		// Time limit exhausted, return 0 (most restrictive)
		return 0
	}

	// Convert time remaining to cost estimate based on observed cost rate
	// If we have consumed cost and time, estimate cost per unit time
	var timeBasedEstimate float64
	if b.timeConsumed > 0 && b.consumed > 0 {
		// Estimate cost per second based on observed consumption
		costPerSecond := b.consumed / b.timeConsumed.Seconds()
		timeBasedEstimate = timeRemaining.Seconds() * costPerSecond
	} else {
		// No consumption yet, can't estimate time-based cost
		// Return hard limit remaining (time constraint not yet restrictive)
		return hardRemaining
	}

	// Return minimum (most restrictive constraint)
	if timeBasedEstimate < hardRemaining {
		return timeBasedEstimate
	}
	return hardRemaining
}

// TimeRemaining returns the remaining time in the tick.
func (b *TimeBasedBudget) TimeRemaining() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()

	elapsed := time.Since(b.startTime)
	remaining := b.timeLimit - elapsed
	if remaining < 0 {
		return 0
	}
	return remaining
}
