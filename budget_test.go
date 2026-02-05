package boundsort

import (
	"math"
	"sync"
	"testing"
	"time"
)

// TestTimeBasedBudget_Basic tests basic time-based budget functionality
func TestTimeBasedBudget_Basic(t *testing.T) {
	budget := NewTimeBasedBudget(100.0, 1*time.Second)

	if budget.Remaining() != 100.0 {
		t.Errorf("expected Remaining=100.0, got %.2f", budget.Remaining())
	}

	// Charge within budget
	if !budget.Charge(50.0) {
		t.Errorf("expected charge to succeed")
	}

	if budget.Remaining() != 50.0 {
		t.Errorf("expected Remaining=50.0, got %.2f", budget.Remaining())
	}
}

// TestTimeBasedBudget_HardLimit tests hard limit enforcement
func TestTimeBasedBudget_HardLimit(t *testing.T) {
	budget := NewTimeBasedBudget(100.0, 10*time.Second)

	// Charge up to limit
	if !budget.Charge(99.0) {
		t.Errorf("expected charge to succeed")
	}

	// Should fail when exceeding hard limit
	if budget.Charge(2.0) {
		t.Errorf("expected charge to fail (exceeds hard limit)")
	}

	// Should still have remaining budget
	if budget.Remaining() != 1.0 {
		t.Errorf("expected Remaining=1.0, got %.2f", budget.Remaining())
	}
}

// TestTimeBasedBudget_TimeLimit tests time limit enforcement
func TestTimeBasedBudget_TimeLimit(t *testing.T) {
	budget := NewTimeBasedBudget(1000.0, 100*time.Millisecond)

	// Charge should succeed initially
	if !budget.Charge(50.0) {
		t.Errorf("expected charge to succeed")
	}

	// Wait for time limit to expire
	time.Sleep(150 * time.Millisecond)

	// Should fail due to time limit
	if budget.Charge(1.0) {
		t.Errorf("expected charge to fail (time limit exceeded)")
	}
}

// TestTimeBasedBudget_TimeRemaining tests time remaining calculation
func TestTimeBasedBudget_TimeRemaining(t *testing.T) {
	budget := NewTimeBasedBudget(100.0, 1*time.Second)

	remaining := budget.TimeRemaining()
	if remaining <= 0 || remaining > 1*time.Second {
		t.Errorf("expected TimeRemaining between 0 and 1s, got %v", remaining)
	}

	// Wait a bit
	time.Sleep(100 * time.Millisecond)

	newRemaining := budget.TimeRemaining()
	if newRemaining >= remaining {
		t.Errorf("expected TimeRemaining to decrease, got %v >= %v", newRemaining, remaining)
	}
}

// TestTimeBasedBudget_NaNHandling tests NaN cost handling
func TestTimeBasedBudget_NaNHandling(t *testing.T) {
	budget := NewTimeBasedBudget(100.0, 1*time.Second)

	// NaN should be treated as 0
	if !budget.Charge(math.NaN()) {
		t.Errorf("expected NaN charge to succeed (treated as 0)")
	}

	if budget.Remaining() != 100.0 {
		t.Errorf("expected Remaining=100.0 (NaN treated as 0), got %.2f", budget.Remaining())
	}
}

// TestTimeBasedBudget_InfHandling tests Inf cost handling
func TestTimeBasedBudget_InfHandling(t *testing.T) {
	budget := NewTimeBasedBudget(100.0, 1*time.Second)

	// Inf should cause immediate failure
	if budget.Charge(math.Inf(1)) {
		t.Errorf("expected Inf charge to fail")
	}

	// Budget should remain unchanged
	if budget.Remaining() != 100.0 {
		t.Errorf("expected Remaining=100.0 (Inf not charged), got %.2f", budget.Remaining())
	}
}

// TestTimeBasedBudget_NegativeCost tests negative cost handling
func TestTimeBasedBudget_NegativeCost(t *testing.T) {
	budget := NewTimeBasedBudget(100.0, 1*time.Second)

	// Negative cost should be treated as 0
	if !budget.Charge(-10.0) {
		t.Errorf("expected negative charge to succeed (treated as 0)")
	}

	if budget.Remaining() != 100.0 {
		t.Errorf("expected Remaining=100.0 (negative treated as 0), got %.2f", budget.Remaining())
	}
}

// TestTimeBasedBudget_ConcurrentAccess tests thread-safety
func TestTimeBasedBudget_ConcurrentAccess(t *testing.T) {
	budget := NewTimeBasedBudget(1000.0, 10*time.Second)

	var wg sync.WaitGroup
	successCount := 0
	var mu sync.Mutex

	// Concurrent charges
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if budget.Charge(10.0) {
				mu.Lock()
				successCount++
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	// All should succeed (total 100.0 < 1000.0)
	if successCount != 10 {
		t.Errorf("expected 10 successful charges, got %d", successCount)
	}

	// Remaining should be correct
	if budget.Remaining() != 900.0 {
		t.Errorf("expected Remaining=900.0, got %.2f", budget.Remaining())
	}
}

// TestTimeBasedBudget_BothLimits tests that both limits are enforced
func TestTimeBasedBudget_BothLimits(t *testing.T) {
	// Small hard limit, longer time limit
	budget := NewTimeBasedBudget(10.0, 1*time.Second)

	// Should fail due to hard limit (not time)
	if budget.Charge(20.0) {
		t.Errorf("expected charge to fail (hard limit)")
	}

	// Small time limit, larger hard limit
	budget2 := NewTimeBasedBudget(1000.0, 50*time.Millisecond)
	time.Sleep(100 * time.Millisecond)

	// Should fail due to time limit (not hard limit)
	if budget2.Charge(1.0) {
		t.Errorf("expected charge to fail (time limit)")
	}
}

// TestTimeBasedBudget_RemainingAccuracy tests remaining budget accuracy
func TestTimeBasedBudget_RemainingAccuracy(t *testing.T) {
	budget := NewTimeBasedBudget(100.0, 1*time.Second)

	// Charge multiple times
	budget.Charge(10.0)
	budget.Charge(20.0)
	budget.Charge(30.0)

	remaining := budget.Remaining()
	expected := 40.0

	// Allow small floating point differences
	diff := remaining - expected
	if diff < -0.001 || diff > 0.001 {
		t.Errorf("expected Remaining=%.2f, got %.2f", expected, remaining)
	}
}

// TestTimeBasedBudget_TimeConsumed tests time consumed tracking
func TestTimeBasedBudget_TimeConsumed(t *testing.T) {
	budget := NewTimeBasedBudget(100.0, 1*time.Second)

	// Charge and wait
	budget.Charge(10.0)
	time.Sleep(50 * time.Millisecond)

	// Time remaining should reflect elapsed time
	remaining := budget.TimeRemaining()
	if remaining >= 1*time.Second {
		t.Errorf("expected TimeRemaining < 1s, got %v", remaining)
	}
}

// TestTimeBasedBudget_InterfaceCompliance tests that TimeBasedBudget implements Budget interface
func TestTimeBasedBudget_InterfaceCompliance(t *testing.T) {
	var _ Budget = (*TimeBasedBudget)(nil)
}

// TestTimeBasedBudget_ExactLimit tests charging exactly at the limit
func TestTimeBasedBudget_ExactLimit(t *testing.T) {
	budget := NewTimeBasedBudget(100.0, 1*time.Second)

	// Charge exactly at limit
	if !budget.Charge(100.0) {
		t.Errorf("expected charge to succeed at exact limit")
	}

	if budget.Remaining() != 0.0 {
		t.Errorf("expected Remaining=0.0, got %.2f", budget.Remaining())
	}

	// Should fail on next charge
	if budget.Charge(0.1) {
		t.Errorf("expected charge to fail (exceeded limit)")
	}
}

// TestTimeBasedBudget_ZeroTimeLimit tests zero time limit
func TestTimeBasedBudget_ZeroTimeLimit(t *testing.T) {
	budget := NewTimeBasedBudget(100.0, 0*time.Second)

	// Should fail immediately due to zero time limit
	if budget.Charge(1.0) {
		t.Errorf("expected charge to fail (zero time limit)")
	}
}

// TestTimeBasedBudget_ZeroHardLimit tests zero hard limit
func TestTimeBasedBudget_ZeroHardLimit(t *testing.T) {
	budget := NewTimeBasedBudget(0.0, 1*time.Second)

	// Should fail due to zero hard limit
	if budget.Charge(1.0) {
		t.Errorf("expected charge to fail (zero hard limit)")
	}

	if budget.Remaining() != 0.0 {
		t.Errorf("expected Remaining=0.0, got %.2f", budget.Remaining())
	}
}

// ============================================================================
// SimpleBudget Tests
// ============================================================================

// TestSimpleBudget_Basic tests basic SimpleBudget functionality
func TestSimpleBudget_Basic(t *testing.T) {
	budget := NewSimpleBudget(100.0)

	if budget.Remaining() != 100.0 {
		t.Errorf("expected Remaining=100.0, got %.2f", budget.Remaining())
	}

	// Charge within budget
	if !budget.Charge(50.0) {
		t.Errorf("expected charge to succeed")
	}

	if budget.Remaining() != 50.0 {
		t.Errorf("expected Remaining=50.0, got %.2f", budget.Remaining())
	}
}

// TestSimpleBudget_LimitEnforcement tests limit enforcement
func TestSimpleBudget_LimitEnforcement(t *testing.T) {
	budget := NewSimpleBudget(100.0)

	// Charge up to limit
	if !budget.Charge(99.0) {
		t.Errorf("expected charge to succeed")
	}

	// Should fail when exceeding limit
	if budget.Charge(2.0) {
		t.Errorf("expected charge to fail (exceeds limit)")
	}

	// Should still have remaining budget
	if budget.Remaining() != 1.0 {
		t.Errorf("expected Remaining=1.0, got %.2f", budget.Remaining())
	}
}

// TestSimpleBudget_NaNHandling tests NaN cost handling
func TestSimpleBudget_NaNHandling(t *testing.T) {
	budget := NewSimpleBudget(100.0)

	// NaN should be treated as 0
	if !budget.Charge(math.NaN()) {
		t.Errorf("expected NaN charge to succeed (treated as 0)")
	}

	if budget.Remaining() != 100.0 {
		t.Errorf("expected Remaining=100.0 (NaN treated as 0), got %.2f", budget.Remaining())
	}
}

// TestSimpleBudget_InfHandling tests Inf cost handling
func TestSimpleBudget_InfHandling(t *testing.T) {
	budget := NewSimpleBudget(100.0)

	// Inf should cause immediate failure
	if budget.Charge(math.Inf(1)) {
		t.Errorf("expected Inf charge to fail")
	}

	// Budget should remain unchanged
	if budget.Remaining() != 100.0 {
		t.Errorf("expected Remaining=100.0 (Inf not charged), got %.2f", budget.Remaining())
	}

	// Test negative Inf
	if budget.Charge(math.Inf(-1)) {
		t.Errorf("expected negative Inf charge to fail")
	}

	if budget.Remaining() != 100.0 {
		t.Errorf("expected Remaining=100.0 (negative Inf not charged), got %.2f", budget.Remaining())
	}
}

// TestSimpleBudget_NegativeCost tests negative cost handling
func TestSimpleBudget_NegativeCost(t *testing.T) {
	budget := NewSimpleBudget(100.0)

	// Negative cost should be treated as 0
	if !budget.Charge(-10.0) {
		t.Errorf("expected negative charge to succeed (treated as 0)")
	}

	if budget.Remaining() != 100.0 {
		t.Errorf("expected Remaining=100.0 (negative treated as 0), got %.2f", budget.Remaining())
	}

	// Charge some amount first
	budget.Charge(50.0)
	if budget.Remaining() != 50.0 {
		t.Errorf("expected Remaining=50.0, got %.2f", budget.Remaining())
	}

	// Negative cost should not increase budget
	if !budget.Charge(-20.0) {
		t.Errorf("expected negative charge to succeed (treated as 0)")
	}

	if budget.Remaining() != 50.0 {
		t.Errorf("expected Remaining=50.0 (negative should not increase budget), got %.2f", budget.Remaining())
	}
}

// TestSimpleBudget_RemainingAccuracy tests remaining budget accuracy
func TestSimpleBudget_RemainingAccuracy(t *testing.T) {
	budget := NewSimpleBudget(100.0)

	// Charge multiple times
	budget.Charge(10.0)
	budget.Charge(20.0)
	budget.Charge(30.0)

	remaining := budget.Remaining()
	expected := 40.0

	// Allow small floating point differences
	diff := remaining - expected
	if diff < -0.001 || diff > 0.001 {
		t.Errorf("expected Remaining=%.2f, got %.2f", expected, remaining)
	}
}

// TestSimpleBudget_InterfaceCompliance tests that SimpleBudget implements Budget interface
func TestSimpleBudget_InterfaceCompliance(t *testing.T) {
	var _ Budget = (*SimpleBudget)(nil)
}

// TestSimpleBudget_ExactLimit tests charging exactly at the limit
func TestSimpleBudget_ExactLimit(t *testing.T) {
	budget := NewSimpleBudget(100.0)

	// Charge exactly at limit
	if !budget.Charge(100.0) {
		t.Errorf("expected charge to succeed at exact limit")
	}

	if budget.Remaining() != 0.0 {
		t.Errorf("expected Remaining=0.0, got %.2f", budget.Remaining())
	}

	// Should fail on next charge
	if budget.Charge(0.1) {
		t.Errorf("expected charge to fail (exceeded limit)")
	}
}

// TestSimpleBudget_ZeroLimit tests zero limit
func TestSimpleBudget_ZeroLimit(t *testing.T) {
	budget := NewSimpleBudget(0.0)

	// Should fail due to zero limit
	if budget.Charge(1.0) {
		t.Errorf("expected charge to fail (zero limit)")
	}

	if budget.Remaining() != 0.0 {
		t.Errorf("expected Remaining=0.0, got %.2f", budget.Remaining())
	}

	// Even zero cost should succeed (no-op)
	if !budget.Charge(0.0) {
		t.Errorf("expected zero charge to succeed")
	}
}

// TestSimpleBudget_MultipleCharges tests multiple sequential charges
func TestSimpleBudget_MultipleCharges(t *testing.T) {
	budget := NewSimpleBudget(100.0)

	// Multiple charges
	charges := []float64{10.0, 20.0, 15.0, 5.0}
	for _, cost := range charges {
		if !budget.Charge(cost) {
			t.Errorf("expected charge %.2f to succeed", cost)
		}
	}

	expected := 100.0 - (10.0 + 20.0 + 15.0 + 5.0)
	remaining := budget.Remaining()
	diff := remaining - expected
	if diff < -0.001 || diff > 0.001 {
		t.Errorf("expected Remaining=%.2f, got %.2f", expected, remaining)
	}
}

// TestSimpleBudget_ConcurrentAccess tests concurrent access behavior
// SimpleBudget is now thread-safe and should provide deterministic accounting.
func TestSimpleBudget_ConcurrentAccess(t *testing.T) {
	budget := NewSimpleBudget(1000.0)

	var wg sync.WaitGroup
	successCount := 0
	var mu sync.Mutex

	// Concurrent charges
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if budget.Charge(10.0) {
				mu.Lock()
				successCount++
				mu.Unlock()
			}
		}()
	}

	wg.Wait()

	// All should succeed (total 100.0 < 1000.0)
	// With thread-safety, all charges should succeed deterministically
	if successCount != 10 {
		t.Errorf("expected 10 successful charges, got %d", successCount)
	}

	// Remaining should be exactly correct (deterministic accounting)
	remaining := budget.Remaining()
	expected := 900.0
	diff := remaining - expected
	if diff < -0.001 || diff > 0.001 {
		t.Errorf("expected Remaining=%.2f (deterministic), got %.2f", expected, remaining)
	}
}

// TestSimpleBudget_Deterministic tests deterministic behavior
func TestSimpleBudget_Deterministic(t *testing.T) {
	// Same inputs should produce same results
	budget1 := NewSimpleBudget(100.0)
	budget2 := NewSimpleBudget(100.0)

	charges := []float64{10.0, 20.0, 30.0, 5.0}
	for _, cost := range charges {
		budget1.Charge(cost)
		budget2.Charge(cost)
	}

	if budget1.Remaining() != budget2.Remaining() {
		t.Errorf("expected deterministic results: budget1.Remaining()=%.2f, budget2.Remaining()=%.2f",
			budget1.Remaining(), budget2.Remaining())
	}
}
