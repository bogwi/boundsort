package boundsort

import (
	"sync"
	"testing"
	"time"
)

// TestComparatorResult_Basic tests basic ComparatorResult functionality
func TestComparatorResult_Basic(t *testing.T) {
	result := ComparatorResult{
		BeforeB: true,
		Cost:    1.5,
		Error:   nil,
	}

	if !result.BeforeB {
		t.Errorf("expected BeforeB=true, got false")
	}
	if result.Cost != 1.5 {
		t.Errorf("expected Cost=1.5, got %.2f", result.Cost)
	}
	if result.Error != nil {
		t.Errorf("expected Error=nil, got %v", result.Error)
	}
}

// TestComparatorResult_WithEvidence tests ComparatorResult with evidence
func TestComparatorResult_WithEvidence(t *testing.T) {
	evidence := &Evidence{
		CacheHit: false,
		Source:   "remote",
		Latency:  100 * time.Millisecond,
		Metadata: map[string]any{
			"endpoint": "api.example.com",
			"status":   200,
		},
	}

	result := ComparatorResult{
		Evidence: evidence,
	}

	if result.Evidence == nil {
		t.Fatalf("expected Evidence to be set")
	}
	if result.Evidence.CacheHit {
		t.Errorf("expected CacheHit=false, got true")
	}
	if result.Evidence.Source != "remote" {
		t.Errorf("expected Source='remote', got '%s'", result.Evidence.Source)
	}
	if result.Evidence.Latency != 100*time.Millisecond {
		t.Errorf("expected Latency=100ms, got %v", result.Evidence.Latency)
	}
	if result.Evidence.Metadata["endpoint"] != "api.example.com" {
		t.Errorf("expected endpoint='api.example.com', got '%v'", result.Evidence.Metadata["endpoint"])
	}
}

// TestCachedComparator_Basic tests basic caching functionality
func TestCachedComparator_Basic(t *testing.T) {
	callCount := 0
	base := func(a, b int) ComparatorResult {
		callCount++
		return ComparatorResult{
			BeforeB: a <= b,
			Cost:    1.0,
			Error:   nil,
		}
	}

	cached := NewCachedComparator(base)

	// First call should hit base comparator
	result1 := cached.Compare(5, 3)
	if callCount != 1 {
		t.Errorf("expected callCount=1, got %d", callCount)
	}
	if result1.BeforeB {
		t.Errorf("expected 5 <= 3 to be false")
	}

	// Second call with same args should hit cache
	result2 := cached.Compare(5, 3)
	if callCount != 1 {
		t.Errorf("expected callCount to remain 1 (cached), got %d", callCount)
	}
	if result2.BeforeB != result1.BeforeB {
		t.Errorf("cached result should match original")
	}
	if !result2.Evidence.CacheHit {
		t.Errorf("expected CacheHit=true for cached result")
	}
	if result2.Evidence.Source != "cache" {
		t.Errorf("expected Source='cache', got '%s'", result2.Evidence.Source)
	}
}

// TestCachedComparator_DifferentArgs tests that different arguments don't hit cache
func TestCachedComparator_DifferentArgs(t *testing.T) {
	callCount := 0
	base := func(a, b int) ComparatorResult {
		callCount++
		return ComparatorResult{
			BeforeB: a <= b,
			Cost:    1.0,
		}
	}

	cached := NewCachedComparator(base)

	// Different arguments should not hit cache
	cached.Compare(5, 3)
	cached.Compare(3, 5)
	cached.Compare(1, 2)

	if callCount != 3 {
		t.Errorf("expected callCount=3, got %d", callCount)
	}
}

// TestCachedComparator_OrderMatters tests that order of arguments matters for caching
func TestCachedComparator_OrderMatters(t *testing.T) {
	callCount := 0
	base := func(a, b int) ComparatorResult {
		callCount++
		return ComparatorResult{
			BeforeB: a <= b,
			Cost:    1.0,
		}
	}

	cached := NewCachedComparator(base)

	// (5, 3) and (3, 5) should be different cache entries
	cached.Compare(5, 3)
	cached.Compare(3, 5)
	cached.Compare(5, 3) // Should hit cache

	if callCount != 2 {
		t.Errorf("expected callCount=2 (5,3 and 3,5 are different), got %d", callCount)
	}
}

// TestCachedComparator_ErrorNotCached tests that errors are not cached
func TestCachedComparator_ErrorNotCached(t *testing.T) {
	callCount := 0
	testErr := &testError{msg: "comparison error"}
	base := func(a, b int) ComparatorResult {
		callCount++
		return ComparatorResult{
			BeforeB: false,
			Cost:    1.0,
			Error:   testErr,
		}
	}

	cached := NewCachedComparator(base)

	// First call with error
	result1 := cached.Compare(5, 3)
	if result1.Error == nil {
		t.Errorf("expected error, got nil")
	}

	// Second call should not hit cache (errors not cached)
	result2 := cached.Compare(5, 3)
	if callCount != 2 {
		t.Errorf("expected callCount=2 (error not cached), got %d", callCount)
	}
	if result2.Error == nil {
		t.Errorf("expected error, got nil")
	}
}

// TestCachedComparator_Clear tests cache clearing
func TestCachedComparator_Clear(t *testing.T) {
	callCount := 0
	base := func(a, b int) ComparatorResult {
		callCount++
		return ComparatorResult{
			BeforeB: a <= b,
			Cost:    1.0,
		}
	}

	cached := NewCachedComparator(base)

	// Cache a result
	cached.Compare(5, 3)
	if callCount != 1 {
		t.Errorf("expected callCount=1, got %d", callCount)
	}

	// Should hit cache
	cached.Compare(5, 3)
	if callCount != 1 {
		t.Errorf("expected callCount=1 (cached), got %d", callCount)
	}

	// Clear cache
	cached.Clear()

	// Should call base again
	cached.Compare(5, 3)
	if callCount != 2 {
		t.Errorf("expected callCount=2 (after clear), got %d", callCount)
	}
}

// TestCachedComparator_EnableDisable tests enabling/disabling cache
func TestCachedComparator_EnableDisable(t *testing.T) {
	callCount := 0
	base := func(a, b int) ComparatorResult {
		callCount++
		return ComparatorResult{
			BeforeB: a <= b,
			Cost:    1.0,
		}
	}

	cached := NewCachedComparator(base)

	// Cache should work
	cached.Compare(5, 3)
	cached.Compare(5, 3)
	if callCount != 1 {
		t.Errorf("expected callCount=1 (cached), got %d", callCount)
	}

	// Disable cache
	cached.Disable()
	cached.Compare(5, 3)
	if callCount != 2 {
		t.Errorf("expected callCount=2 (cache disabled), got %d", callCount)
	}

	// Re-enable cache
	cached.Enable()
	cached.Compare(5, 3)
	if callCount != 3 {
		t.Errorf("expected callCount=3 (cache re-enabled, new entry), got %d", callCount)
	}

	// Should now hit cache
	cached.Compare(5, 3)
	if callCount != 3 {
		t.Errorf("expected callCount=3 (cached), got %d", callCount)
	}
}

// TestCachedComparator_ConcurrentAccess tests thread-safety
func TestCachedComparator_ConcurrentAccess(t *testing.T) {
	callCount := 0
	var mu sync.Mutex
	base := func(a, b int) ComparatorResult {
		mu.Lock()
		callCount++
		mu.Unlock()
		return ComparatorResult{
			BeforeB: a <= b,
			Cost:    1.0,
		}
	}

	cached := NewCachedComparator(base)

	// Concurrent access
	done := make(chan bool, 10)
	for i := range 10 {
		go func(val int) {
			cached.Compare(val, val+1)
			done <- true
		}(i)
	}

	// Wait for all goroutines
	for range 10 {
		<-done
	}

	// All should have been called (different args)
	mu.Lock()
	if callCount != 10 {
		t.Errorf("expected callCount=10, got %d", callCount)
	}
	mu.Unlock()
}

// TestCachedComparator_CacheHitEvidence tests that cache hits have proper evidence
func TestCachedComparator_CacheHitEvidence(t *testing.T) {
	base := func(a, b int) ComparatorResult {
		return ComparatorResult{
			BeforeB: a <= b,
			Cost:    1.0,
			Evidence: &Evidence{
				CacheHit: false,
				Source:   "local",
			},
		}
	}

	cached := NewCachedComparator(base)

	// First call - cache miss
	result1 := cached.Compare(5, 3)
	if result1.Evidence == nil {
		t.Fatalf("expected Evidence to be set")
	}
	if result1.Evidence.CacheHit {
		t.Errorf("expected CacheHit=false on first call")
	}

	// Second call - cache hit
	result2 := cached.Compare(5, 3)
	if result2.Evidence == nil {
		t.Fatalf("expected Evidence to be set")
	}
	if !result2.Evidence.CacheHit {
		t.Errorf("expected CacheHit=true on cached call")
	}
	if result2.Evidence.Source != "cache" {
		t.Errorf("expected Source='cache', got '%s'", result2.Evidence.Source)
	}
}

// TestCachedComparator_StringKeys tests caching with string keys
func TestCachedComparator_StringKeys(t *testing.T) {
	callCount := 0
	base := func(a, b string) ComparatorResult {
		callCount++
		return ComparatorResult{
			BeforeB: a <= b,
			Cost:    1.0,
		}
	}

	cached := NewCachedComparator(base)

	// Cache string comparisons
	cached.Compare("apple", "banana")
	cached.Compare("banana", "apple")
	cached.Compare("apple", "banana") // Should hit cache

	if callCount != 2 {
		t.Errorf("expected callCount=2, got %d", callCount)
	}
}
