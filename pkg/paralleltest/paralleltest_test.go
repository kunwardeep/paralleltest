package paralleltest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"testing"

	"golang.org/x/tools/go/analysis/analysistest"
)

func TestMissing(t *testing.T) {
	t.Parallel()

	analysistest.Run(t, analysistest.TestData(), NewAnalyzer(), "t")
}

func TestIgnoreMissingOption(t *testing.T) {
	t.Parallel()

	a := newParallelAnalyzer()
	a.ignoreMissing = true

	analysistest.Run(t, analysistest.TestData(), a.analyzer, "i")
}

func TestIgnoreMissingSubtestsOption(t *testing.T) {
	t.Parallel()

	a := newParallelAnalyzer()
	a.ignoreMissingSubtests = true

	analysistest.Run(t, analysistest.TestData(), a.analyzer, "ignoremissingsubtests")
}

func TestCheckCleanupOption(t *testing.T) {
	t.Parallel()

	a := newParallelAnalyzer()
	a.checkCleanup = true

	analysistest.Run(t, analysistest.TestData(), a.analyzer, "cleanup")
}

func TestGenericMayImplementTypeTerms(t *testing.T) {
	t.Parallel()

	const src = `package p

type builder interface {
	~int
	Build() func()
}

type fake[T any] struct{}

func (fake[T]) Build() func() { return nil }

type fakeInt[T any] int

func (fakeInt[T]) Build() func() { return nil }

type fakeSlice[T any] []T

func (fakeSlice[T]) Build() func() { return nil }
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := new(types.Config).Check("p", fset, []*ast.File{file}, nil)
	if err != nil {
		t.Fatal(err)
	}
	iface, _ := pkg.Scope().Lookup("builder").Type().Underlying().(*types.Interface)
	// A slice of a guessed parameter can't be ruled out without a choice.
	for name, want := range map[string][2]bool{"fake": {false, false}, "fakeInt": {true, true}, "fakeSlice": {true, false}} {
		named, _ := pkg.Scope().Lookup(name).Type().(*types.Named)
		if ok, certain := genericMayImplement(named, iface); ok != want[0] || ok && certain != want[1] {
			t.Errorf("genericMayImplement(%s) = %v, %v, want %v", name, ok, certain, want)
		}
	}
}
