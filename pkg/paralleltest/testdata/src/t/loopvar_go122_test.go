//go:build go1.22

package t

import "testing"

func TestPerIterationLocalCallback(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"a", "b"} {
		f := func(t *testing.T) {
			t.Parallel()
			_ = tc
		}
		t.Run(tc, f)
	}
}

func TestPerIterationPointerAlias(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"a", "b"} {
		p := &tc
		t.Run("x", func(t *testing.T) {
			t.Parallel()
			_ = p
		})
	}
}

func TestPerIterationInlineAsBase(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"a", "b"} { // want "Range statement for test TestPerIterationInlineAsBase does not reinitialise the variable tc"
		t.Run(tc, func(t *testing.T) {
			t.Parallel()
			_ = tc
		})
	}
}
