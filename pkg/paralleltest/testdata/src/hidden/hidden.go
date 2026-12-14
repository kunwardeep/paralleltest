package hidden

import "testing"

type Value = struct{ hidden int }

type Runner struct{}

func (Runner) Check(*testing.T) {}
