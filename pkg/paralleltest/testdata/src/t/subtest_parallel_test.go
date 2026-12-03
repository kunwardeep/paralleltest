package t

import "testing"

func TestSerialParentParallelSubtest(t *testing.T) { // want "Function TestSerialParentParallelSubtest missing the call to method parallel"
	t.Run("leaf", func(t *testing.T) {
		t.Parallel()
	})
}

func TestSerialParentNestedParallelSubtest(t *testing.T) { // want "Function TestSerialParentNestedParallelSubtest missing the call to method parallel"
	t.Run("group", func(t *testing.T) { // want "Function TestSerialParentNestedParallelSubtest missing the call to method parallel in the test run"
		t.Run("leaf", func(t *testing.T) {
			t.Parallel()
		})
	})
}
