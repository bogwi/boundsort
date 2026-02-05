package boundsort

import (
	"encoding/hex"
	"fmt"
	"time"
)

// SystemContext represents the system context used by Policy to determine budget parameters.
type SystemContext struct {
	QueueDepth    int            // current queue depth
	CPULoad       float64        // CPU load (0.0-1.0)
	TimeRemaining time.Duration  // time remaining in current tick
	MemoryUsage   float64        // memory usage (0.0-1.0)
	Custom        map[string]any // custom context fields
}

// BudgetParameters contains the budget configuration determined by Policy.
type BudgetParameters struct {
	Limit             float64       // budget limit
	CompareMultiplier float64       // multiplier for compare operations
	SwapMultiplier    float64       // multiplier for swap operations
	StopThreshold     float64       // threshold at which to stop early
	TimeLimit         time.Duration // time-based limit (if applicable)
}

// Policy maps system context to budget parameters.
// Must be deterministic given logged inputs for auditability.
type Policy interface {
	// DetermineBudget computes budget parameters from system context.
	// Must be deterministic: same context → same parameters.
	DetermineBudget(ctx SystemContext) BudgetParameters

	// LogInput logs the context input for auditability.
	// Returns a log entry that can be used to verify determinism.
	LogInput(ctx SystemContext) string
}

// SimplePolicy is a basic policy implementation.
type SimplePolicy struct {
	baseLimit         float64
	compareMultiplier float64
	swapMultiplier    float64
	stopThreshold     float64
	timeLimit         time.Duration
}

// NewSimplePolicy creates a new simple policy.
func NewSimplePolicy(baseLimit float64, compareMultiplier, swapMultiplier, stopThreshold float64, timeLimit time.Duration) *SimplePolicy {
	return &SimplePolicy{
		baseLimit:         baseLimit,
		compareMultiplier: compareMultiplier,
		swapMultiplier:    swapMultiplier,
		stopThreshold:     stopThreshold,
		timeLimit:         timeLimit,
	}
}

// DetermineBudget computes budget parameters deterministically from context.
func (p *SimplePolicy) DetermineBudget(ctx SystemContext) BudgetParameters {
	// Deterministic calculation based on context
	limit := p.baseLimit

	// Adjust based on queue depth (more depth = less budget per item)
	if ctx.QueueDepth > 0 {
		limit = limit / float64(ctx.QueueDepth+1)
	}

	// Adjust based on CPU load (high load = less budget)
	if ctx.CPULoad > 0.8 {
		limit = limit * 0.5
	} else if ctx.CPULoad > 0.5 {
		limit = limit * 0.75
	}

	// Use time remaining if available
	timeLimit := p.timeLimit
	if ctx.TimeRemaining > 0 && ctx.TimeRemaining < timeLimit {
		timeLimit = ctx.TimeRemaining
	}

	return BudgetParameters{
		Limit:             limit,
		CompareMultiplier: p.compareMultiplier,
		SwapMultiplier:    p.swapMultiplier,
		StopThreshold:     p.stopThreshold,
		TimeLimit:         timeLimit,
	}
}

// LogInput logs the context for auditability.
func (p *SimplePolicy) LogInput(ctx SystemContext) string {
	return hex.EncodeToString([]byte(
		fmt.Sprintf("queue:%d,cpu:%.2f,time:%v,mem:%.2f",
			ctx.QueueDepth, ctx.CPULoad, ctx.TimeRemaining, ctx.MemoryUsage)))
}
