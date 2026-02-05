package boundsort

import "testing"

// Test Guarantee D: Stability
// If the comparator is based on a key and the engine swaps only when key[i] > key[i+1] (not >=),
// then the adjacent-swap engine is stable with respect to equal keys.
func TestGuaranteeD_Stability(t *testing.T) {
	// Use a struct with key and value to test stability
	type item struct {
		key   int
		value int // This distinguishes items with same key
	}

	items := []item{
		{key: 2, value: 1},
		{key: 1, value: 2},
		{key: 2, value: 3},
		{key: 1, value: 4},
		{key: 3, value: 5},
	}

	budget := NewSimpleBudget(100.0)

	// Comparator: only swap when key[i] > key[i+1] (strict greater-than for stability)
	before := func(a, b item) (bool, float64, error) {
		return a.key <= b.key, 1.0, nil // Use <= to maintain stability
	}

	out, receipt, completed, err := AdjacentSwapBounded(items, before, budget)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !completed {
		t.Errorf("expected completed=true")
	}

	// Verify stability: items with same key should maintain relative order
	// Items with key=1: should be in order (value 2, then 4)
	// Items with key=2: should be in order (value 1, then 3)

	key1Positions := []int{}
	key2Positions := []int{}

	for i, item := range out {
		if item.key == 1 {
			key1Positions = append(key1Positions, i)
		}
		if item.key == 2 {
			key2Positions = append(key2Positions, i)
		}
	}

	// Check key=1 items maintain order
	if len(key1Positions) == 2 {
		if out[key1Positions[0]].value != 2 || out[key1Positions[1]].value != 4 {
			t.Errorf("Guarantee D violation: key=1 items not stable. Got values: %d, %d",
				out[key1Positions[0]].value, out[key1Positions[1]].value)
		}
	}

	// Check key=2 items maintain order
	if len(key2Positions) == 2 {
		if out[key2Positions[0]].value != 1 || out[key2Positions[1]].value != 3 {
			t.Errorf("Guarantee D violation: key=2 items not stable. Got values: %d, %d",
				out[key2Positions[0]].value, out[key2Positions[1]].value)
		}
	}

	t.Logf("Stability test passed. Receipt: Stop=%s, Events=%d", receipt.Stop, len(receipt.Events))
}
