package boundsort

import (
	"sync"
	"time"
)

// Evidence provides optional metadata about a comparison operation.
type Evidence struct {
	CacheHit bool   // true if result came from cache
	Source   string // "cache", "remote", "local", etc.
	Latency  time.Duration
	Metadata map[string]any // additional domain-specific evidence
}

// ComparatorResult contains the decision, cost, and optional evidence from a comparison.
type ComparatorResult struct {
	BeforeB  bool      // decision: a should come before b
	Cost     float64   // measured/estimated cost
	Evidence *Evidence // optional evidence (nil if not provided)
	Error    error     // error if comparison failed
}

// Comparator is a function type that returns a decision, cost, and optional evidence.
type Comparator[T any] func(a, b T) ComparatorResult

// CachedComparator wraps a Comparator with caching/memoization support.
type CachedComparator[T comparable] struct {
	base    Comparator[T]
	cache   map[cacheKey[T]]ComparatorResult
	mu      sync.RWMutex
	enabled bool
}

type cacheKey[T comparable] struct {
	A, B T
}

// NewCachedComparator creates a new cached comparator wrapper.
// The comparator is enabled by default. Use Disable() to turn off caching.
func NewCachedComparator[T comparable](base Comparator[T]) *CachedComparator[T] {
	return &CachedComparator[T]{
		base:    base,
		cache:   make(map[cacheKey[T]]ComparatorResult),
		enabled: true,
	}
}

// Compare performs a comparison with caching support.
func (c *CachedComparator[T]) Compare(a, b T) ComparatorResult {
	if !c.enabled {
		return c.base(a, b)
	}

	key := cacheKey[T]{A: a, B: b}

	// Check cache
	c.mu.RLock()
	if result, ok := c.cache[key]; ok {
		c.mu.RUnlock()
		// Return cached result with evidence indicating cache hit
		resultCopy := result
		if resultCopy.Evidence == nil {
			resultCopy.Evidence = &Evidence{}
		}
		resultCopy.Evidence.CacheHit = true
		resultCopy.Evidence.Source = "cache"
		return resultCopy
	}
	c.mu.RUnlock()

	// Cache miss - perform actual comparison
	result := c.base(a, b)

	// Update evidence to indicate cache miss
	if result.Evidence == nil {
		result.Evidence = &Evidence{}
	}
	result.Evidence.CacheHit = false

	// Store in cache (only if no error)
	if result.Error == nil {
		c.mu.Lock()
		c.cache[key] = result
		c.mu.Unlock()
	}

	return result
}

// Clear clears the cache.
func (c *CachedComparator[T]) Clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cache = make(map[cacheKey[T]]ComparatorResult)
}

// Enable enables caching.
// Clears the cache when re-enabling to ensure fresh entries.
func (c *CachedComparator[T]) Enable() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.enabled = true
	c.cache = make(map[cacheKey[T]]ComparatorResult)
}

// Disable disables caching (comparisons still work, just not cached).
func (c *CachedComparator[T]) Disable() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.enabled = false
}
