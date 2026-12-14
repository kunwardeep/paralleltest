package paralleltest

import (
	"errors"
	"flag"
	"go/ast"
	"go/token"
	"go/types"
	"go/version"
	"math"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ast/inspector"
)

const Doc = `check that tests use t.Parallel() method
It also checks that the t.Parallel is used if multiple tests cases are run as part of single test.
As part of ensuring parallel tests works as expected it checks for reinitializing of the range value
over the test cases.(https://tinyurl.com/y6555cy6)
With the -checkcleanup flag, it also checks that defer is not used with t.Parallel (use t.Cleanup instead).`

func NewAnalyzer() *analysis.Analyzer {
	return newParallelAnalyzer().analyzer
}

// parallelAnalyzer is an internal analyzer that makes options available to a
// run pass. It wraps an `analysis.Analyzer` that should be returned for
// linters.
type parallelAnalyzer struct {
	analyzer              *analysis.Analyzer
	ignoreMissing         bool
	ignoreMissingSubtests bool
	ignoreLoopVar         bool
	checkCleanup          bool
}

func newParallelAnalyzer() *parallelAnalyzer {
	a := &parallelAnalyzer{}

	var flags flag.FlagSet
	flags.BoolVar(&a.ignoreMissing, "i", false, "ignore missing calls to t.Parallel")
	flags.BoolVar(&a.ignoreMissingSubtests, "ignoremissingsubtests", false, "ignore missing calls to t.Parallel in subtests")
	flags.BoolVar(&a.ignoreLoopVar, "ignoreloopVar", false, "ignore loop variable detection")
	flags.BoolVar(&a.checkCleanup, "checkcleanup", false, "check that defer is not used with t.Parallel (use t.Cleanup instead)")

	a.analyzer = &analysis.Analyzer{
		Name:  "paralleltest",
		Doc:   Doc,
		Run:   a.run,
		Flags: flags,
	}
	return a
}

type testFunctionAnalysis struct {
	funcHasParallelMethod,
	funcCantParallelMethod,
	rangeStatementOverTestCasesExists,
	rangeStatementHasParallelMethod,
	rangeStatementCantParallelMethod,
	funcHasDeferStatement bool
	loopVariableUsedInRun *string
	numberOfTestRun       int
	positionOfTestRunNode []ast.Node
	rangeNode             ast.Node
	deferStatements       []ast.Node
}

type testRunAnalysis struct {
	hasParallel           bool
	cantParallel          bool
	numberOfTestRun       int
	positionOfTestRunNode []ast.Node
}

func (a *parallelAnalyzer) analyzeTestRun(pass *checker, n ast.Node) testRunAnalysis {
	var analysis testRunAnalysis

	if testingRunCall(pass, n) {
		analysis.numberOfTestRun++

		if callExpr, ok := n.(*ast.CallExpr); ok {
			analysis.hasParallel, analysis.cantParallel = a.runParallelAndBlocking(pass, callExpr)
		}

		if !analysis.hasParallel && !analysis.cantParallel {
			analysis.positionOfTestRunNode = append(analysis.positionOfTestRunNode, n)
		}
	}

	return analysis
}

// runParallelAndBlocking reports whether the callback of a Run call calls
// Parallel on its own parameter, and whether it can't run in parallel. A
// callback that can't be resolved counts as unable to run in parallel.
func (a *parallelAnalyzer) runParallelAndBlocking(pass *checker, run *ast.CallExpr) (bool, bool) {
	if len(run.Args) < 2 {
		return false, true
	}
	cb := unconvert(pass.TypesInfo, run.Args[1])
	if builderCall, ok := ast.Unparen(cb).(*ast.CallExpr); ok {
		return a.checkBuilderFunctionForParallel(pass, builderCall)
	}
	if fn, params := runCallback(pass, cb); fn != nil {
		return parallelAndBlocking(pass, fn, callbackParam(pass, params))
	}
	if funcs, complete := localInterfaceCallback(pass, cb); funcs != nil {
		hasParallel, cantParallel := false, !complete
		for _, fn := range funcs {
			p, b := parallelAndBlocking(pass, fn, callbackParam(pass, funcParams(fn)))
			hasParallel = hasParallel || p
			cantParallel = cantParallel || b
		}
		return hasParallel && complete, cantParallel
	}
	return false, true
}

// runCallbackLit returns the literal a Run callback runs, written in place or
// named by a local variable.
func runCallbackLit(pass *checker, expr ast.Expr) (*ast.FuncLit, bool) {
	fn, _ := runCallback(pass, expr)
	lit, ok := fn.(*ast.FuncLit)
	return lit, ok
}

// localInterfaceCallback returns the implementations of a Run callback that
// is a local interface method value, such as cb := r.RunCase.
func localInterfaceCallback(pass *checker, expr ast.Expr) ([]ast.Node, bool) {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return nil, false
	}
	return localInterfaceMethod(pass, pass.TypesInfo.Uses[id])
}

func (a *parallelAnalyzer) analyzeTestFunction(pass *checker, funcDecl *ast.FuncDecl) {
	var analysis testFunctionAnalysis

	// Check runs for test functions only
	isTest, _ := isTestFunction(funcDecl)
	if !isTest {
		return
	}
	testVarObj := pass.TypesInfo.Defs[funcDecl.Type.Params.List[0].Names[0]]

	// Runs inside a local callback declared before its Run, as in
	// t.Run(name, cb), are counted once, where cb is run.
	countedLits := map[*ast.FuncLit]bool{}
	var countRuns func(root ast.Node)
	countRuns = func(root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			if lit, ok := n.(*ast.FuncLit); ok {
				if countedLits[lit] {
					return false
				}
				countedLits[lit] = true
			}
			runAnalysis := a.analyzeTestRun(pass, n)
			analysis.numberOfTestRun += runAnalysis.numberOfTestRun
			analysis.positionOfTestRunNode = append(analysis.positionOfTestRunNode, runAnalysis.positionOfTestRunNode...)
			if call, ok := n.(*ast.CallExpr); ok && runAnalysis.numberOfTestRun > 0 && len(call.Args) > 1 {
				if lit, ok := runCallbackLit(pass, call.Args[1]); ok && lit != ast.Unparen(call.Args[1]) && !countedLits[lit] {
					countRuns(lit)
				}
			}
			return true
		})
	}

	for _, l := range funcDecl.Body.List {
		switch v := l.(type) {
		case *ast.DeferStmt:
			if a.checkCleanup {
				analysis.funcHasDeferStatement = true
				analysis.deferStatements = append(analysis.deferStatements, v)
			}

		case *ast.ExprStmt:
			if !analysis.funcHasParallelMethod {
				analysis.funcHasParallelMethod = parallelCalledOn(pass, v, funcDecl, testVarObj)
			}
			countRuns(v)

		case *ast.RangeStmt:
			analysis.rangeNode = v

			var loopVars []types.Object
			for _, expr := range []ast.Expr{v.Key, v.Value} {
				if id, ok := expr.(*ast.Ident); ok {
					if obj := pass.TypesInfo.ObjectOf(id); obj != nil {
						loopVars = append(loopVars, obj)
					}
				}
			}

			// A Parallel inside a nested Run belongs to that Run, so every Run
			// callback in the loop is found first, including a local literal
			// declared before the Run that uses it.
			var runCallbacks []*ast.FuncLit
			ast.Inspect(v, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				// Every Run counts as a boundary, including a method expression
				// such as (*testing.T).Run(t, "group", ...).
				if cb, ok := runCallbackIndex(pass, call); ok && cb < len(call.Args) {
					if lit, ok := runCallbackLit(pass, call.Args[cb]); ok {
						runCallbacks = append(runCallbacks, lit)
					}
				}
				return true
			})
			ast.Inspect(v, func(n ast.Node) bool {
				r, ok := n.(*ast.ExprStmt)
				if !ok || !testingRunCall(pass, r.X) {
					return true
				}
				if run, ok := r.X.(*ast.CallExpr); ok && !runNestedInCallback(r.X, runCallbacks) {
					analysis.rangeStatementOverTestCasesExists = true
					hasParallel, cantParallel := a.runParallelAndBlocking(pass, run)
					analysis.rangeStatementHasParallelMethod = analysis.rangeStatementHasParallelMethod || hasParallel
					analysis.rangeStatementCantParallelMethod = analysis.rangeStatementCantParallelMethod || cantParallel
				}
				if !a.ignoreLoopVar && analysis.loopVariableUsedInRun == nil && !runNestedInCallback(r.X, runCallbacks) {
					if run, ok := r.X.(*ast.CallExpr); ok {
						analysis.loopVariableUsedInRun = loopVarReferencedInRun(pass, run, loopVars, perIterationLoop(pass, v))
					}
				}

				// Count the runs nested in each table callback once.
				if callExpr, ok := r.X.(*ast.CallExpr); ok && len(callExpr.Args) > 1 && !runNestedInCallback(r.X, runCallbacks) {
					if funcLit, ok := runCallbackLit(pass, callExpr.Args[1]); ok && !countedLits[funcLit] {
						countRuns(funcLit)
					}
				}
				return true
			})
		}
	}

	if analysis.rangeStatementCantParallelMethod {
		analysis.funcCantParallelMethod = true
	}
	if !analysis.funcHasParallelMethod && !analysis.funcCantParallelMethod {
		analysis.funcCantParallelMethod = blocksParallel(pass, funcDecl.Body, map[ast.Node]bool{})
	}

	if !a.ignoreMissing && !analysis.funcHasParallelMethod && !analysis.funcCantParallelMethod {
		pass.Reportf(funcDecl.Pos(), "Function %s missing the call to method parallel\n", funcDecl.Name.Name)
	}

	if analysis.rangeStatementOverTestCasesExists && analysis.rangeNode != nil {
		if !analysis.rangeStatementHasParallelMethod && !analysis.rangeStatementCantParallelMethod {
			if !a.ignoreMissing && !a.ignoreMissingSubtests {
				pass.Reportf(analysis.rangeNode.Pos(), "Range statement for test %s missing the call to method parallel in test Run\n", funcDecl.Name.Name)
			}
		} else if analysis.rangeStatementHasParallelMethod && analysis.loopVariableUsedInRun != nil && !a.ignoreLoopVar {
			pass.Reportf(analysis.rangeNode.Pos(), "Range statement for test %s does not reinitialise the variable %s\n", funcDecl.Name.Name, *analysis.loopVariableUsedInRun)
		}
	}

	if !a.ignoreMissing && !a.ignoreMissingSubtests {
		if analysis.numberOfTestRun > 1 && len(analysis.positionOfTestRunNode) > 0 {
			for _, n := range analysis.positionOfTestRunNode {
				pass.Reportf(n.Pos(), "Function %s missing the call to method parallel in the test run\n", funcDecl.Name.Name)
			}
		}
	}

	if a.checkCleanup && analysis.funcHasParallelMethod && analysis.funcHasDeferStatement {
		for _, deferStmt := range analysis.deferStatements {
			pass.Reportf(deferStmt.Pos(), "Function %s uses defer with t.Parallel, use t.Cleanup instead to ensure cleanup runs after parallel subtests complete", funcDecl.Name.Name)
		}
	}
}

// checkBuilderFunctionForParallel reports whether a callback that builderCall
// may return calls Parallel on its own parameter, and whether one calls Setenv
// or Chdir. A builder whose callbacks can't all be resolved counts as blocking.
func (a *parallelAnalyzer) checkBuilderFunctionForParallel(pass *checker, builderCall *ast.CallExpr) (bool, bool) {
	callbacks, resolved := builderCallbacks(pass, builderCall)
	hasParallel, cantParallel := false, !resolved
	for _, cb := range callbacks {
		p, b := parallelAndBlocking(pass, cb.fn, callbackParam(pass, cb.params))
		hasParallel = hasParallel || p && cb.use.credits()
		cantParallel = cantParallel || b
	}
	return hasParallel && resolved, cantParallel
}

// boundParams returns the unchanged parameters of decl in the order of the
// call's arguments, with nil for one that changes or has no name, or nil when
// they don't line up one to one.
func boundParams(pass *checker, decl ast.Node, call *ast.CallExpr) []*types.Var {
	if call.Ellipsis.IsValid() {
		return nil
	}
	if sel, ok := callee(pass.TypesInfo, call).(*ast.SelectorExpr); ok {
		if s := pass.TypesInfo.Selections[sel]; s != nil && s.Kind() == types.MethodExpr {
			return nil
		}
	}
	params := funcParams(decl)
	if params == nil || params.NumFields() != len(call.Args) {
		return nil
	}
	vars := make([]*types.Var, 0, len(call.Args))
	for _, field := range params.List {
		if _, variadic := field.Type.(*ast.Ellipsis); variadic {
			return nil
		}
		if len(field.Names) == 0 {
			vars = append(vars, nil)
			continue
		}
		for _, name := range field.Names {
			vars = append(vars, unchangedParam(pass, name))
		}
	}
	return vars
}

func unchangedParam(pass *checker, name *ast.Ident) *types.Var {
	v, _ := pass.TypesInfo.Defs[name].(*types.Var)
	if local := pass.locals[v]; v == nil || local != nil && local.mutated {
		return nil
	}
	return v
}

// argParam returns the unchanged parameter of decl that arg is bound to in
// call: one of its parameters, or its receiver when arg is the operand of a
// method value, as in step(f).Build().
func argParam(pass *checker, decl ast.Node, call *ast.CallExpr, arg ast.Expr) *types.Var {
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok && sel.X == arg {
		fn, ok := decl.(*ast.FuncDecl)
		s := pass.TypesInfo.Selections[sel]
		if !ok || s == nil || s.Kind() != types.MethodVal || fn.Recv == nil || len(fn.Recv.List) != 1 || len(fn.Recv.List[0].Names) != 1 {
			return nil
		}
		return unchangedParam(pass, fn.Recv.List[0].Names[0])
	}
	i := slices.Index(call.Args, arg)
	if vars := boundParams(pass, decl, call); i >= 0 && vars != nil {
		return vars[i]
	}
	return nil
}

// argUse describes when a builder runs a callback passed to it.
type argUse int

const (
	// argUnknown may run at any time, so it credits the Run it builds but
	// isn't kept from the test around it.
	argUnknown argUse = iota
	// argUnused never runs.
	argUnused
	// argEager only runs while the builder runs, as in hook(t).
	argEager
	// argRetained runs in a returned callback, as in wrapCase returning
	// func(t *testing.T) { f(t) }, or is returned itself.
	argRetained
	// argNested only runs in a Run inside a returned callback, as in
	// func(t *testing.T) { t.Run("leaf", f) }.
	argNested
)

// credits reports whether the callback's Parallel() counts for the Run the
// builder's result is passed to.
func (u argUse) credits() bool { return u == argUnknown || u == argRetained }

// owned reports whether the callback is kept from the test around that Run.
func (u argUse) owned() bool { return u != argUnknown && u != argEager }

// classifyArg reports when every decl that call may run uses arg.
func classifyArg(pass *checker, decls []ast.Node, call *ast.CallExpr, arg ast.Expr) argUse {
	use := argUnknown
	for i, decl := range decls {
		v := argParam(pass, decl, call, arg)
		if v == nil {
			return argUnknown
		}
		u := classifyParam(pass, decl, v)
		if i > 0 && u != use {
			return argUnknown
		}
		use = u
	}
	return use
}

func classifyParam(pass *checker, decl ast.Node, v *types.Var) argUse {
	key := forwardKey{fn: decl, v: v}
	if use, ok := pass.uses[key]; ok {
		return use
	}
	// A builder that returns through itself is unknown while it is classified.
	pass.uses[key] = argUnknown
	use := classifyParamUse(pass, decl, v)
	pass.uses[key] = use
	return use
}

func classifyParamUse(pass *checker, decl ast.Node, v *types.Var) argUse {
	info := pass.TypesInfo
	returned := map[ast.Node]bool{}
	direct := map[ast.Node]bool{}
	// builders holds returned builder calls, as in return groupOf(f), whose
	// arguments are used as the builder uses them.
	builders := map[ast.Node]bool{}
	for _, result := range returnedValues(decl) {
		if lit, ok := runCallbackLit(pass, result); ok {
			returned[lit] = true
		}
		switch r := ast.Unparen(unconvert(info, result)).(type) {
		case *ast.Ident:
			direct[r] = true
		case *ast.CallExpr:
			if fn, _ := runCallback(pass, r); fn == nil {
				builders[r] = true
			}
		}
	}
	var body *ast.BlockStmt
	switch fn := decl.(type) {
	case *ast.FuncDecl:
		body = fn.Body
	case *ast.FuncLit:
		body = fn.Body
	}
	if body == nil {
		return argUnknown
	}
	// A local literal that a returned callback only passes to Run, as in
	// leaf := func(st *testing.T) { f(st) }; t.Run("leaf", leaf), runs in
	// that Run.
	localRun := map[*ast.FuncLit]bool{}
	if len(returned) > 0 {
		args, inRunArg := runCallbackArgs(pass, body)
		for _, arg := range args {
			if id, ok := ast.Unparen(unconvert(info, arg)).(*ast.Ident); ok {
				if lit, ok := runCallbackLit(pass, id); ok && onlyRunCallback(pass, body, lit, inRunArg) {
					localRun[lit] = true
				}
			}
		}
	}
	type place struct{ inReturned, inNestedRun, deferred bool }
	var eager, retained, nested, other bool
	record := func(use argUse) {
		switch use {
		case argEager:
			eager = true
		case argRetained:
			retained = true
		case argNested:
			nested = true
		case argUnknown:
			other = true
		}
	}
	calls := map[*ast.Ident]bool{}
	var walk func(root ast.Node, at place)
	// built records the use of v passed to builder call, whose result is
	// used as outer, directly or through another builder's result, as in
	// passCase(groupOf(f)). frame gives that use for decl, and the rest of
	// the call is walked at rest.
	var built func(call *ast.CallExpr, outer argUse, rest place, frame func(argUse) argUse)
	built = func(call *ast.CallExpr, outer argUse, rest place, frame func(argUse) argUse) {
		walk(call.Fun, rest)
		for _, a := range call.Args {
			switch x := ast.Unparen(unconvert(info, a)).(type) {
			case *ast.Ident:
				if info.Uses[x] == v {
					record(frame(composeUse(outer, classifyArg(pass, builderDecls(pass, call), call, a))))
					continue
				}
			case *ast.CallExpr:
				if fn, _ := runCallback(pass, x); fn == nil {
					built(x, composeUse(outer, classifyArg(pass, builderDecls(pass, call), call, a)), rest, frame)
					continue
				}
			}
			walk(a, rest)
		}
	}
	// inNestedRunArg gives the use for decl of a callback that a builder in
	// a nested Run's argument uses as use: run while the argument is
	// evaluated, it runs in the returned callback, as in
	// t.Run("leaf", eagerTestHook(t, f)).
	inNestedRunArg := func(use argUse) argUse {
		switch use {
		case argEager:
			return argRetained
		case argRetained:
			return argNested
		}
		return use
	}
	walk = func(root ast.Node, at place) {
		ast.Inspect(root, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				inner := at
				switch {
				case returned[n] && !at.deferred && !at.inReturned:
					inner.inReturned = true
				case !at.inReturned:
					inner.deferred = true
				case localRun[n]:
					inner.inNestedRun = true
				}
				walk(n.Body, inner)
				return false
			case *ast.GoStmt:
				inner := at
				inner.deferred = true
				walk(n.Call, inner)
				return false
			case *ast.CallExpr:
				if lit, ok := ast.Unparen(n.Fun).(*ast.FuncLit); ok {
					// An immediately called literal, as in func() { f() }(),
					// runs where it is called.
					walk(lit.Body, at)
					for _, a := range n.Args {
						walk(a, at)
					}
					return false
				}
				if builders[n] && !at.inReturned && !at.deferred {
					built(n, argRetained, at, func(use argUse) argUse { return use })
					return false
				}
				if at.inReturned {
					if cb, ok := runCallbackIndex(pass, n); ok && cb < len(n.Args) {
						walk(n.Fun, at)
						for i, a := range n.Args {
							inner := at
							inner.inNestedRun = inner.inNestedRun || i == cb
							if arg, isCall := ast.Unparen(unconvert(info, a)).(*ast.CallExpr); i == cb && !at.inNestedRun && isCall {
								if fn, _ := runCallback(pass, arg); fn == nil {
									built(arg, argRetained, inner, inNestedRunArg)
									continue
								}
							}
							walk(a, inner)
						}
						return false
					}
				} else if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok && !at.deferred && info.Uses[id] == v {
					calls[id] = true
				}
			case *ast.Ident:
				if info.Uses[n] != v {
					return true
				}
				switch {
				case at.inReturned && at.inNestedRun:
					nested = true
				case at.inReturned || direct[n] && !at.deferred:
					retained = true
				case calls[n]:
					eager = true
				default:
					other = true
				}
			}
			return true
		})
	}
	walk(body, place{inReturned: false, inNestedRun: false, deferred: false})
	switch {
	case other || eager && (retained || nested):
		return argUnknown
	case eager:
		return argEager
	case retained:
		return argRetained
	case nested:
		return argNested
	}
	return argUnused
}

type callback struct {
	fn     ast.Node
	params *ast.FieldList
	use    argUse
}

type builtResult struct {
	callbacks []callback
	resolved  bool
}

// binding is the argument a builder parameter holds while the builder's
// results are resolved.
type binding struct {
	arg   ast.Expr
	decl  ast.Node
	depth int
}

// maxBuilderDepth bounds how many builders are resolved inside each other.
const maxBuilderDepth = 64

// builderCallbacks returns the callbacks that builderCall may return, and
// whether every returned value could be resolved, along with the callbacks
// passed to it, which it may run. A result found without meeting a builder
// already being resolved, or a parameter bound outside it, doesn't depend on
// where it was asked, so it is kept.
func builderCallbacks(pass *checker, builderCall *ast.CallExpr) ([]callback, bool) {
	if built, ok := pass.built[builderCall]; ok {
		return built.callbacks, built.resolved
	}
	cycles, outerBound := pass.cycles, pass.minBound
	pass.minBound = math.MaxInt
	depth := pass.depth + 1
	callbacks, resolved := resolveBuilder(pass, builderCall)
	if pass.cycles == cycles && pass.minBound >= depth {
		pass.built[builderCall] = builtResult{callbacks: callbacks, resolved: resolved}
	}
	pass.minBound = min(outerBound, pass.minBound)
	return callbacks, resolved
}

func resolveBuilder(pass *checker, builderCall *ast.CallExpr) ([]callback, bool) {
	pass.depth++
	defer func() { pass.depth-- }()
	if pass.depth > maxBuilderDepth {
		pass.cycles++
		return nil, false
	}
	if sel, ok := callee(pass.TypesInfo, builderCall).(*ast.SelectorExpr); ok && hiddenFuncRecv(pass.TypesInfo, sel) {
		return nil, false
	}
	decls := builderDecls(pass, builderCall)
	resolved := len(decls) > 0
	var callbacks []callback
	seen := map[ast.Node]int{}
	// returnedUse keeps the use of a callback the builder returns, which an
	// argument's use, as in fixedCase(parallelLeaf), merges with rather than
	// replaces.
	returnedUse := map[ast.Node]argUse{}
	add := func(cb callback, override bool) {
		prev, isReturned := returnedUse[cb.fn]
		if isReturned {
			cb.use = mergeUse(prev, cb.use)
		}
		if !override {
			returnedUse[cb.fn] = cb.use
		}
		if i, ok := seen[cb.fn]; ok {
			callbacks[i].use = cb.use
			return
		}
		seen[cb.fn] = len(callbacks)
		callbacks = append(callbacks, cb)
	}
	// follow adds the callbacks a returned value may be.
	var follow func(expr ast.Expr)
	follow = func(expr ast.Expr) {
		if id, ok := ast.Unparen(unconvert(pass.TypesInfo, expr)).(*ast.Ident); ok {
			if v, ok := pass.TypesInfo.Uses[id].(*types.Var); ok {
				if b, ok := pass.bindings[v]; ok {
					// The caller evaluates the argument, outside the builder.
					pass.minBound = min(pass.minBound, b.depth)
					delete(pass.bindings, v)
					guarded := pass.building[b.decl]
					delete(pass.building, b.decl)
					follow(b.arg)
					pass.building[b.decl] = guarded
					pass.bindings[v] = b
					return
				}
			}
		}
		if fn, params := runCallback(pass, expr); fn != nil {
			add(callback{fn: fn, params: params, use: argRetained}, false)
			return
		}
		if call, ok := ast.Unparen(unconvert(pass.TypesInfo, expr)).(*ast.CallExpr); ok {
			inner, ok := builderCallbacks(pass, call)
			resolved = resolved && ok && len(inner) > 0
			for _, cb := range inner {
				add(cb, false)
			}
			return
		}
		funcs, ok := callbackArgFuncs(pass, expr)
		resolved = resolved && ok && len(funcs) > 0
		for _, fn := range funcs {
			add(callback{fn: fn, params: funcParams(fn), use: argRetained}, false)
		}
	}
	args := callbackArgs(pass.TypesInfo, builderCall)
	argUses := map[ast.Node]argUse{}
	for _, decl := range decls {
		// A builder that returns through itself, directly or not, is
		// unresolved rather than followed forever.
		if pass.building[decl] {
			pass.cycles++
			resolved = false
			continue
		}
		pass.building[decl] = true
		outer := map[*types.Var]*binding{}
		for _, arg := range args {
			v := argParam(pass, decl, builderCall, arg)
			if v == nil {
				continue
			}
			if b, ok := pass.bindings[v]; ok {
				outer[v] = &b
			} else {
				outer[v] = nil
			}
			pass.bindings[v] = binding{arg: arg, decl: decl, depth: pass.depth}
		}
		for _, result := range returnedValues(decl) {
			// A returned method value, as in return env{t}.setup, the
			// result of another builder, as in return inner(), or a
			// parameter, as in passCase(f) returning f.
			switch ast.Unparen(result).(type) {
			case *ast.FuncLit, *ast.Ident, *ast.SelectorExpr, *ast.CallExpr, *ast.IndexExpr, *ast.IndexListExpr:
				follow(result)
			default:
				resolved = false
			}
		}
		for v, b := range outer {
			if b == nil {
				delete(pass.bindings, v)
			} else {
				pass.bindings[v] = *b
			}
		}
		delete(pass.building, decl)
	}
	// A wrapper such as wrap(func(t *testing.T) {...}) may run its argument.
	// A callback without a test parameter may still hold one, as in
	// wrap(env{t}.setup), so it is inspected for blockers too.
	for _, arg := range args {
		// A parameter of an enclosing builder, as in outer(f) returning
		// passCase(f), is checked where that builder is called, and so is
		// an unchanged parameter of a declared function.
		if id, ok := ast.Unparen(unconvert(pass.TypesInfo, arg)).(*ast.Ident); ok {
			if v, ok := pass.TypesInfo.Uses[id].(*types.Var); ok {
				if b, ok := pass.bindings[v]; ok {
					pass.minBound = min(pass.minBound, b.depth)
					continue
				}
				if pass.params[v] && !pass.litParams[v] && boundParam(pass, id) {
					continue
				}
			}
		}
		typ := pass.TypesInfo.TypeOf(arg)
		if tupleTakesTestingT(pass, typ) {
			resolved = false
		}
		if !isFunc(typ) {
			continue
		}
		use := classifyArg(pass, decls, builderCall, arg)
		var argCallbacks []callback
		var ok bool
		call, isCall := ast.Unparen(unconvert(pass.TypesInfo, arg)).(*ast.CallExpr)
		if fn, _ := runCallback(pass, arg); isCall && fn == nil {
			// The callbacks of a builder passed as an argument, as in
			// passCase(eagerTestHook(t, hook)), keep the inner builder's use.
			var inner []callback
			inner, ok = builderCallbacks(pass, call)
			argCallbacks = slices.Clone(inner)
			for i := range argCallbacks {
				argCallbacks[i].use = composeUse(use, argCallbacks[i].use)
			}
		} else {
			var funcs []ast.Node
			funcs, ok = callbackArgFuncs(pass, arg)
			for _, fn := range funcs {
				argCallbacks = append(argCallbacks, callback{fn: fn, params: funcParams(fn), use: use})
			}
		}
		for _, cb := range argCallbacks {
			if prev, seen := argUses[cb.fn]; seen {
				cb.use = mergeUse(prev, cb.use)
			}
			argUses[cb.fn] = cb.use
			add(cb, true)
		}
		if takesTestingT(pass, typ) && (!ok || len(argCallbacks) == 0) {
			resolved = false
		}
	}
	return callbacks, resolved
}

// mergeUse combines the uses of a callback passed to several parameters.
func mergeUse(a, b argUse) argUse {
	switch {
	case a == b || b == argUnused:
		return a
	case a == argUnused:
		return b
	case a == argUnknown || b == argUnknown || a == argEager || b == argEager:
		return argUnknown
	}
	return argRetained
}

// composeUse gives the use of a callback that an inner builder uses as
// inner, when its result is passed to a parameter used as outer.
func composeUse(outer, inner argUse) argUse {
	switch inner {
	case argRetained:
		return outer
	case argNested:
		// However the wrapper runs, the callback only runs in its Run.
		if outer == argUnused {
			return argUnused
		}
		return argNested
	}
	return inner
}

// callbackArgs returns the arguments of call that may be run as callbacks,
// with a method's receiver first: a function-typed receiver, as in
// step(f).Run(t), runs inside the method like an argument.
func callbackArgs(info *types.Info, call *ast.CallExpr) []ast.Expr {
	if sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr); ok {
		if s := info.Selections[sel]; s != nil && s.Kind() == types.MethodVal {
			return append([]ast.Expr{sel.X}, call.Args...)
		}
	}
	return call.Args
}

// tupleTakesTestingT reports whether typ is a multi-result value, as in
// invoke(args(t)), with a function result that takes a test. Such a result
// can't be resolved to a declaration.
func tupleTakesTestingT(pass *checker, typ types.Type) bool {
	tuple, ok := typ.(*types.Tuple)
	if !ok {
		return false
	}
	for i := range tuple.Len() {
		if takesTestingT(pass, tuple.At(i).Type()) {
			return true
		}
	}
	return false
}

func isFunc(typ types.Type) bool {
	if typ == nil {
		return false
	}
	_, ok := typ.Underlying().(*types.Signature)
	return ok
}

func funcParams(fn ast.Node) *ast.FieldList {
	switch fn := fn.(type) {
	case *ast.FuncDecl:
		return fn.Type.Params
	case *ast.FuncLit:
		return fn.Type.Params
	}
	return nil
}

// callbackParam returns the callback's *testing.T parameter, or nil. A type
// parameter that *testing.T satisfies counts, as in a generic builder's
// func(t T).
func callbackParam(pass *checker, params *ast.FieldList) types.Object {
	obj := declaredParamObject(pass.TypesInfo, params)
	if obj == nil || isTestingTPointer(obj.Type()) {
		return obj
	}
	if _, ok := obj.Type().(*types.TypeParam); ok && mayHoldTestingT(pass, obj.Type()) {
		return obj
	}
	return nil
}

// builderDecls returns the functions that builderCall may run: declarations,
// or the literal that declares a local variable.
func builderDecls(pass *checker, builderCall *ast.CallExpr) []ast.Node {
	var decls []*ast.FuncDecl
	switch fun := callee(pass.TypesInfo, builderCall).(type) {
	case *ast.Ident:
		obj := pass.TypesInfo.Uses[fun]
		decls, _ = funcDeclsForObject(pass, obj, nil)
		if len(decls) == 0 {
			if fn, _ := localFunc(pass, obj); fn != nil {
				return []ast.Node{fn}
			}
			// A local interface method value, as in build := b.Build.
			if funcs, complete := localInterfaceMethod(pass, obj); complete {
				return funcs
			}
		}
	case *ast.SelectorExpr:
		// Method calls like obj.Builder() use the selector's object.
		var complete bool
		recv := pass.TypesInfo.TypeOf(fun.X)
		if selection := pass.TypesInfo.Selections[fun]; selection != nil {
			recv = selectionRecv(selection)
		}
		decls, complete = funcDeclsForObject(pass, pass.TypesInfo.Uses[fun.Sel], recv)
		if !complete {
			return nil
		}
	}
	nodes := make([]ast.Node, len(decls))
	for i, decl := range decls {
		nodes[i] = decl
	}
	return nodes
}

// returnedValues returns the values that fn itself returns.
// Returns inside nested function literals belong to those literals.
func returnedValues(fn ast.Node) []ast.Expr {
	var results *ast.FieldList
	switch fn := fn.(type) {
	case *ast.FuncDecl:
		results = fn.Type.Results
	case *ast.FuncLit:
		results = fn.Type.Results
	}
	var values []ast.Expr
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return n == fn
		case *ast.ReturnStmt:
			values = append(values, n.Results...)
			// A bare return yields the named results. Their defining
			// identifiers never resolve, so the builder stays unresolved.
			if len(n.Results) == 0 && results != nil {
				for _, field := range results.List {
					for _, name := range field.Names {
						values = append(values, name)
					}
				}
			}
			return false
		}
		return true
	})
	return values
}

// funcDeclsForObject returns the declaration of obj. An interface method has
// no body, so the result is the method that each type declared in this
// package runs when it implements the interface, including promoted methods.
// The interface is recvType, the receiver's type at the call site, or the
// interface that declares obj when recvType is a struct embedding it.
// complete is false when an implementation's method has no declaration here.
func funcDeclsForObject(pass *checker, obj types.Object, recvType types.Type) (decls []*ast.FuncDecl, complete bool) {
	if decl := funcDeclForObject(pass, obj); decl != nil {
		return []*ast.FuncDecl{decl}, true
	}
	fn, ok := obj.(*types.Func)
	if !ok {
		return nil, false
	}
	iface := interfaceOf(recvType)
	if iface == nil {
		if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
			iface = interfaceOf(sig.Recv().Type())
		}
	}
	if iface == nil {
		return nil, false
	}

	key := implKey{method: fn, iface: iface}
	if impl, ok := pass.impls[key]; ok {
		return impl.decls, impl.complete
	}
	decls, complete = implementations(pass, fn, iface)
	// Inside a generic function an interface such as Setupper[A] doesn't
	// show which implementations a call instantiated with A=int may reach.
	if mentionsTypeParam(iface, map[types.Type]bool{}) {
		complete = false
	}
	pass.impls[key] = implResult{decls: decls, complete: complete}
	return decls, complete
}

// implementations returns the declarations of fn on this package's concrete
// types that implement iface, and whether every implementation was found.
func implementations(pass *checker, fn *types.Func, iface *types.Interface) (decls []*ast.FuncDecl, complete bool) {
	complete = true
	for _, named := range pass.named {
		var recv types.Type = named
		if named.TypeParams().Len() > 0 {
			recv = types.NewPointer(named)
			ok, certain := genericMayImplement(named, iface)
			if !ok {
				continue
			}
			if !certain {
				complete = false
			}
		} else if !types.Implements(recv, iface) {
			recv = types.NewPointer(named)
			if !types.Implements(recv, iface) {
				// A type declared in a generic function may get the method
				// from an outer type parameter that Implements can't bind.
				if !mentionsTypeParam(named.Underlying(), map[types.Type]bool{}) {
					continue
				}
				if ok, _ := genericMayImplement(named, iface); !ok {
					continue
				}
				complete = false
			}
		}
		method, _, _ := types.LookupFieldOrMethod(recv, true, fn.Pkg(), fn.Name())
		methodFunc, ok := method.(*types.Func)
		if !ok {
			continue
		}
		if decl := funcDeclForObject(pass, methodFunc); decl != nil {
			decls = append(decls, decl)
		} else {
			complete = false
		}
		// A function type's method may run the function it holds, which
		// its declaration doesn't show, including when it is promoted.
		if isFunc(named) {
			complete = false
		} else if sig, ok := methodFunc.Type().(*types.Signature); ok && sig.Recv() != nil {
			if recv := receiverNamed(sig.Recv().Type()); recv != nil && isFunc(recv) {
				complete = false
			}
		}
	}
	return decls, complete && len(decls) > 0
}

// genericMayImplement reports whether some instantiation of the generic named
// type may implement iface: each interface method exists with the same shape,
// each of named's type parameters stands for one type across all methods, and
// those types instantiate named validly. certain is false when a match can't
// be ruled in or out, such as a constraint on a parameter left unbound.
func genericMayImplement(named *types.Named, iface *types.Interface) (ok, certain bool) {
	m := &typeMatcher{own: nil, subst: map[int]types.Type{}, comparing: nil, uncertain: false}
	tparams := named.TypeParams()
	for i := range iface.NumMethods() {
		want := iface.Method(i)
		obj, _, _ := types.LookupFieldOrMethod(types.NewPointer(named), true, want.Pkg(), want.Name())
		got, isFunc := obj.(*types.Func)
		if !isFunc {
			return false, true
		}
		sig := got.Type().(*types.Signature)
		// A promoted method's types use named's own type parameters; a method
		// declared on named uses its receiver's copies of them.
		m.own = map[*types.TypeParam]int{}
		for k := range tparams.Len() {
			m.own[tparams.At(k)] = k
		}
		if recv := sig.Recv(); recv != nil && receiverNamed(recv.Type()) == named.Origin() {
			for k := range sig.RecvTypeParams().Len() {
				m.own[sig.RecvTypeParams().At(k)] = k
			}
		}
		if !m.match(sig, want.Type()) {
			return false, true
		}
	}
	if tparams.Len() == 0 {
		return true, !m.uncertain
	}
	// A parameter left unbound with an empty constraint is tried as any;
	// others can't be chosen, so the instantiation can't be validated.
	args := make([]types.Type, tparams.Len())
	guessed := map[*types.TypeParam]bool{}
	for k := range args {
		if typ, bound := m.subst[k]; bound {
			args[k] = typ
		} else if constraint, isIface := tparams.At(k).Constraint().Underlying().(*types.Interface); isIface && constraint.Empty() {
			args[k] = types.Universe.Lookup("any").Type()
			guessed[tparams.At(k)] = true
		} else {
			return independentConstraintsHold(tparams, m.subst), false
		}
	}
	// A failure that depends on a guess, as T=any for G[T any, S ~[]T]
	// with S=[]int, doesn't rule out another choice such as T=int.
	inst, err := types.Instantiate(nil, named.Origin(), args, true)
	if err != nil {
		var argErr *types.ArgumentError
		if errors.As(err, &argErr) && argErr.Index < tparams.Len() {
			failed := tparams.At(argErr.Index)
			if !guessed[failed] && !mentionsGuess(failed.Constraint(), guessed) {
				return false, true
			}
		}
		if len(guessed) == 0 {
			return false, true
		}
		return independentConstraintsHold(tparams, m.subst), false
	}
	// A constraint with type terms, as in interface{ ~int; Build() }, isn't
	// met by the methods alone. Another choice than a guess in the
	// underlying type may meet it.
	if !iface.IsMethodSet() && !types.Implements(inst, iface) && !types.Implements(types.NewPointer(inst), iface) {
		return mentionsGuess(named.Underlying(), guessed), false
	}
	return true, !m.uncertain
}

// independentConstraintsHold checks each bound type against a constraint that
// doesn't refer to other type parameters.
func independentConstraintsHold(tparams *types.TypeParamList, subst map[int]types.Type) bool {
	for index, typ := range subst {
		constraint, ok := tparams.At(index).Constraint().Underlying().(*types.Interface)
		if ok && !mentionsTypeParam(constraint, map[types.Type]bool{}) && !types.Satisfies(typ, constraint) {
			return false
		}
	}
	return true
}

func receiverNamed(typ types.Type) *types.Named {
	if ptr, ok := types.Unalias(typ).(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	named, _ := types.Unalias(typ).(*types.Named)
	if named == nil {
		return nil
	}
	return named.Origin()
}

// mentionsGuess reports whether typ refers to one of the guessed type
// parameters.
func mentionsGuess(typ types.Type, guessed map[*types.TypeParam]bool) bool {
	for param := range guessed {
		if mentionsParam(typ, param, map[types.Type]bool{}) {
			return true
		}
	}
	return false
}

func mentionsTypeParam(typ types.Type, seen map[types.Type]bool) bool {
	return mentionsParam(typ, nil, seen)
}

// mentionsParam reports whether typ refers to param, or to any type
// parameter when param is nil.
func mentionsParam(typ types.Type, param *types.TypeParam, seen map[types.Type]bool) bool {
	if typ == nil || seen[typ] {
		return false
	}
	seen[typ] = true
	switch t := types.Unalias(typ).(type) {
	case *types.TypeParam:
		return param == nil || t == param
	case *types.Pointer:
		return mentionsParam(t.Elem(), param, seen)
	case *types.Slice:
		return mentionsParam(t.Elem(), param, seen)
	case *types.Array:
		return mentionsParam(t.Elem(), param, seen)
	case *types.Chan:
		return mentionsParam(t.Elem(), param, seen)
	case *types.Map:
		return mentionsParam(t.Key(), param, seen) || mentionsParam(t.Elem(), param, seen)
	case *types.Signature:
		for _, tuple := range []*types.Tuple{t.Params(), t.Results()} {
			for i := range tuple.Len() {
				if mentionsParam(tuple.At(i).Type(), param, seen) {
					return true
				}
			}
		}
	case *types.Struct:
		for i := range t.NumFields() {
			if mentionsParam(t.Field(i).Type(), param, seen) {
				return true
			}
		}
	case *types.Named:
		for i := range t.TypeArgs().Len() {
			if mentionsParam(t.TypeArgs().At(i), param, seen) {
				return true
			}
		}
		// A type declared in a generic function may use its type parameters.
		if obj := t.Obj(); obj.Pkg() != nil && obj.Parent() != nil && obj.Parent() != obj.Pkg().Scope() {
			return mentionsParam(t.Underlying(), param, seen)
		}
	case *types.Union:
		for i := range t.Len() {
			if mentionsParam(t.Term(i).Type(), param, seen) {
				return true
			}
		}
	case *types.Interface:
		for i := range t.NumMethods() {
			if mentionsParam(t.Method(i).Type(), param, seen) {
				return true
			}
		}
		for i := range t.NumEmbeddeds() {
			if mentionsParam(t.EmbeddedType(i), param, seen) {
				return true
			}
		}
	}
	return false
}

// typeMatcher reports whether a candidate's types, which may mention its own
// type parameters, can instantiate to an interface's. own maps the current
// method's receiver type parameters to the candidate's indexes, and subst
// records the type each index stands for. comparing holds the named and
// interface pairs being compared, so a recursive type such as
// interface{ Next() interface{ Link[T] } } is assumed to match when it comes
// back to a pair. uncertain is set when a type parameter from another scope
// is matched, since it may stand for anything, or the comparison is cut off.
type typeMatcher struct {
	own       map[*types.TypeParam]int
	subst     map[int]types.Type
	comparing [][2]types.Type
	uncertain bool
}

const maxMatchDepth = 32

func (m *typeMatcher) tuples(got, want *types.Tuple) bool {
	if got.Len() != want.Len() {
		return false
	}
	for i := range got.Len() {
		if !m.match(got.At(i).Type(), want.At(i).Type()) {
			return false
		}
	}
	return true
}

func (m *typeMatcher) match(got, want types.Type) bool {
	got, want = types.Unalias(got), types.Unalias(want)
	switch got.(type) {
	case *types.Named, *types.Interface:
		for _, pair := range m.comparing {
			if types.Identical(pair[0], got) && types.Identical(pair[1], want) {
				return true
			}
		}
		if len(m.comparing) >= maxMatchDepth {
			m.uncertain = true
			return true
		}
		m.comparing = append(m.comparing, [2]types.Type{got, want})
		defer func() { m.comparing = m.comparing[:len(m.comparing)-1] }()
	}
	switch g := got.(type) {
	case *types.TypeParam:
		index, ok := m.own[g]
		if !ok {
			// A parameter of an enclosing function, as in a type declared
			// inside it, stands for any type its constraint allows.
			constraint, isIface := g.Constraint().Underlying().(*types.Interface)
			if isIface && !mentionsTypeParam(constraint, map[types.Type]bool{}) && !types.Satisfies(want, constraint) {
				return false
			}
			m.uncertain = true
			return true
		}
		if bound, ok := m.subst[index]; ok {
			return types.Identical(bound, want)
		}
		m.subst[index] = want
		return true
	case *types.Pointer:
		w, ok := want.(*types.Pointer)
		return ok && m.match(g.Elem(), w.Elem())
	case *types.Slice:
		w, ok := want.(*types.Slice)
		return ok && m.match(g.Elem(), w.Elem())
	case *types.Array:
		w, ok := want.(*types.Array)
		return ok && g.Len() == w.Len() && m.match(g.Elem(), w.Elem())
	case *types.Chan:
		w, ok := want.(*types.Chan)
		return ok && g.Dir() == w.Dir() && m.match(g.Elem(), w.Elem())
	case *types.Map:
		w, ok := want.(*types.Map)
		return ok && m.match(g.Key(), w.Key()) && m.match(g.Elem(), w.Elem())
	case *types.Signature:
		w, ok := want.(*types.Signature)
		return ok && g.Variadic() == w.Variadic() && m.tuples(g.Params(), w.Params()) && m.tuples(g.Results(), w.Results())
	case *types.Struct:
		w, ok := want.(*types.Struct)
		if !ok || g.NumFields() != w.NumFields() {
			return false
		}
		for i := range g.NumFields() {
			gf, wf := g.Field(i), w.Field(i)
			if gf.Id() != wf.Id() || gf.Embedded() != wf.Embedded() || g.Tag(i) != w.Tag(i) || !m.match(gf.Type(), wf.Type()) {
				return false
			}
		}
		return true
	case *types.Interface:
		// Method sets are compared after embedding is flattened.
		w, ok := want.(*types.Interface)
		if !ok || !g.IsMethodSet() || !w.IsMethodSet() || g.NumMethods() != w.NumMethods() {
			return ok && types.Identical(g, w)
		}
		for i := range g.NumMethods() {
			gm, wm := g.Method(i), w.Method(i)
			if gm.Id() != wm.Id() || !m.match(gm.Type(), wm.Type()) {
				return false
			}
		}
		return true
	case *types.Named:
		w, ok := want.(*types.Named)
		if !ok || g.Origin() != w.Origin() || g.TypeArgs().Len() != w.TypeArgs().Len() {
			return false
		}
		for i := range g.TypeArgs().Len() {
			if !m.match(g.TypeArgs().At(i), w.TypeArgs().At(i)) {
				return false
			}
		}
		return true
	}
	return types.Identical(got, want)
}

func interfaceOf(typ types.Type) *types.Interface {
	if typ == nil {
		return nil
	}
	iface, _ := typ.Underlying().(*types.Interface)
	return iface
}

// funcDeclForObject returns the function declaration in pass that defines obj.
// Info.Defs records the origin function, including for an instantiated method.
// Callers treat a missing declaration as no call to Parallel.
func funcDeclForObject(pass *checker, obj types.Object) *ast.FuncDecl {
	if obj == nil {
		return nil
	}
	if fn, ok := obj.(*types.Func); ok {
		obj = fn.Origin()
	}
	for _, file := range pass.Files {
		if obj.Pos() < file.FileStart || obj.Pos() >= file.FileEnd {
			continue
		}
		i := sort.Search(len(file.Decls), func(i int) bool { return file.Decls[i].End() > obj.Pos() })
		if i == len(file.Decls) {
			return nil
		}
		if funcDecl, ok := file.Decls[i].(*ast.FuncDecl); ok && pass.TypesInfo.Defs[funcDecl.Name] == obj {
			return funcDecl
		}
		return nil
	}
	return nil
}

// parallelAndBlocking reports whether parallelCalledOn holds for root, and
// whether blocksParallel holds for root.
func parallelAndBlocking(pass *checker, root ast.Node, paramObj types.Object) (hasParallel, cantParallel bool) {
	return parallelCalledOn(pass, root, root, paramObj), blocksParallel(pass, root, map[ast.Node]bool{})
}

// parallelCalledOn reports whether root calls Parallel on paramObj, or on a
// *testing.T declared inside scope, such as t := t or a wrapper callback's
// parameter. A Parallel inside a nested Run callback belongs to that Run.
func parallelCalledOn(pass *checker, root, scope ast.Node, paramObj types.Object) bool {
	info := pass.TypesInfo
	callbacks := testingRunCallbackLits(pass, root)
	found := false
	ast.Inspect(root, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
		if fun, isIdent := ast.Unparen(call.Fun).(*ast.Ident); isIdent {
			// A saved method value, as in p := st.Parallel; p().
			sel = localMethodValue(pass, fun)
			ok = sel != nil
		}
		if !ok || sel.Sel.Name != "Parallel" {
			return true
		}
		id := receiverRoot(info, sel.X)
		if id == nil {
			return true
		}
		obj := copiedTest(pass, info.Uses[id])
		// A Parallel inside a nested Run callback belongs to that Run unless
		// it is called on a test from outside it, as base counts
		// t.Run("leaf", func(st *testing.T) { t.Parallel() }).
		for lit := range callbacks {
			if lit != root && obj != nil && lit.Pos() <= call.Pos() && call.End() <= lit.End() && lit.Pos() <= obj.Pos() && obj.Pos() < lit.End() {
				return true
			}
		}
		declaredInside := obj != nil && obj.Pos() >= scope.Pos() && obj.Pos() < scope.End() && isTestingMethod(info, sel)
		found = obj != nil && (obj == paramObj || declaredInside)
		return !found
	})
	return found
}

// copiedTest returns the variable that obj copies through unchanged locals,
// as in parent := st, or obj itself.
func copiedTest(pass *checker, obj types.Object) types.Object {
	for range len(pass.locals) + 1 {
		v, ok := obj.(*types.Var)
		if !ok {
			return obj
		}
		local := pass.locals[v]
		if local == nil || local.mutated || local.initial == nil {
			return obj
		}
		id, ok := ast.Unparen(local.initial).(*ast.Ident)
		if !ok || pass.TypesInfo.Uses[id] == nil {
			return obj
		}
		obj = pass.TypesInfo.Uses[id]
	}
	return obj
}

// receiverRoot returns the variable a receiver such as t, (*t) or w.T is
// read from, or nil for any other expression.
func receiverRoot(info *types.Info, x ast.Expr) *ast.Ident {
	for {
		switch e := ast.Unparen(x).(type) {
		case *ast.Ident:
			return e
		case *ast.StarExpr:
			x = e.X
		case *ast.SelectorExpr:
			if s := info.Selections[e]; s == nil || s.Kind() != types.FieldVal {
				return nil
			}
			x = e.X
		default:
			return nil
		}
	}
}

// testingRunCallbackLits records the function literals that a *testing.T Run
// under root runs as its callback: written in place, passed through a wrapper
// as in t.Run(name, wrap(func(t *testing.T) {...})), a local callback such as
// leaf in t.Run(name, leaf), or returned by a builder.
func testingRunCallbackLits(pass *checker, root ast.Node) map[*ast.FuncLit]bool {
	info := pass.TypesInfo
	callbacks := map[*ast.FuncLit]bool{}
	args, inRunArg := runCallbackArgs(pass, root)
	for _, arg := range args {
		arg = unconvert(info, arg)
		if lit, ok := runCallbackLit(pass, arg); ok && onlyRunCallback(pass, root, lit, inRunArg) {
			callbacks[lit] = true
		}
		if builderCall, ok := ast.Unparen(arg).(*ast.CallExpr); ok {
			built, _ := builderCallbacks(pass, builderCall)
			for _, cb := range built {
				if lit, ok := cb.fn.(*ast.FuncLit); ok && cb.use.owned() && takesTestingT(pass, info.TypeOf(lit)) && onlyRunCallback(pass, root, lit, inRunArg) {
					callbacks[lit] = true
				}
			}
		}
	}
	return callbacks
}

// runCallbackArgs returns the callback arguments of the Runs under root, and
// the identifiers in them that only run inside a Run: the callback itself, one
// in a literal there, or one that a builder there only runs in its result, but
// not one it runs eagerly, as in st.Run("other", eagerTestHook(st, f)).
func runCallbackArgs(pass *checker, root ast.Node) ([]ast.Expr, map[*ast.Ident]bool) {
	info := pass.TypesInfo
	var args []ast.Expr
	inRunArg := map[*ast.Ident]bool{}
	var mark func(expr ast.Expr)
	mark = func(expr ast.Expr) {
		switch e := ast.Unparen(unconvert(info, expr)).(type) {
		case *ast.Ident:
			inRunArg[e] = true
		case *ast.FuncLit:
			ast.Inspect(e, func(m ast.Node) bool {
				if id, ok := m.(*ast.Ident); ok {
					inRunArg[id] = true
				}
				return true
			})
		case *ast.CallExpr:
			decls := builderDecls(pass, e)
			if len(decls) == 0 {
				return
			}
			for _, a := range callbackArgs(info, e) {
				if classifyArg(pass, decls, e, a).owned() {
					mark(a)
				}
			}
		}
	}
	ast.Inspect(root, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if cb, ok := runCallbackIndex(pass, call); ok && cb < len(call.Args) {
			args = append(args, call.Args[cb])
			mark(call.Args[cb])
		}
		return true
	})
	return args, inRunArg
}

// onlyRunCallback reports whether lit is written in place, or held by a local
// that root uses only inside Run callback arguments, so it can't run outside
// a Run, as it can with f(st); st.Run("leaf", f) or alias := f.
func onlyRunCallback(pass *checker, root ast.Node, lit *ast.FuncLit, inRunArg map[*ast.Ident]bool) bool {
	if pass.litVars == nil {
		pass.litVars = map[*ast.FuncLit]*types.Var{}
		pass.aliases = map[*types.Var][]*types.Var{}
		for v, local := range pass.locals {
			switch e := ast.Unparen(unconvert(pass.TypesInfo, local.initial)).(type) {
			case *ast.FuncLit:
				pass.litVars[e] = v
			case *ast.Ident:
				if of, ok := pass.TypesInfo.Uses[e].(*types.Var); ok && !local.mutated {
					pass.aliases[of] = append(pass.aliases[of], v)
				}
			}
		}
	}
	v := pass.litVars[lit]
	if v == nil {
		return true
	}
	// An unchanged alias, as in alias := f, is held to the same rule, and
	// its initializer is not a use outside Run.
	held := map[types.Object]bool{v: true}
	initializers := map[ast.Node]bool{}
	for queue := []*types.Var{v}; len(queue) > 0; queue = queue[1:] {
		for _, alias := range pass.aliases[queue[0]] {
			if !held[alias] {
				held[alias] = true
				initializers[ast.Unparen(unconvert(pass.TypesInfo, pass.locals[alias].initial))] = true
				queue = append(queue, alias)
			}
		}
	}
	only := true
	ast.Inspect(root, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && held[pass.TypesInfo.Uses[id]] && !inRunArg[id] && !initializers[id] {
			only = false
		}
		return only
	})
	return only
}

// testingRunCall reports whether node calls a testing Run method, directly or
// through an unchanged local such as run := t.Run. Method expressions such as
// (*testing.T).Run(t, name, f) are not counted, as on base.
func testingRunCall(pass *checker, node ast.Node) bool {
	call, ok := node.(*ast.CallExpr)
	if !ok {
		return false
	}
	cb, ok := runCallbackIndex(pass, call)
	return ok && cb == 1
}

// runCallbackIndex returns the index of the callback argument of a testing
// Run call: a method call, a method expression such as
// (*testing.T).Run(t, name, f), or a call through an unchanged local holding
// either, as in run := t.Run; run(name, f).
func runCallbackIndex(pass *checker, call *ast.CallExpr) (int, bool) {
	info := pass.TypesInfo
	if methodExprRunOnTestingT(info, call) {
		return 2, true
	}
	if methodRunIsCalledOnTestingT(info, call) {
		return 1, true
	}
	id, ok := ast.Unparen(unconvert(info, call.Fun)).(*ast.Ident)
	if !ok {
		return 0, false
	}
	sel := localMethodValue(pass, id)
	if sel == nil || sel.Sel.Name != runMethod || !isTestingMethod(info, sel) {
		return 0, false
	}
	if sig, ok := info.Selections[sel].Obj().Type().(*types.Signature); !ok || sig.Recv() == nil || !isTestingTPointer(sig.Recv().Type()) {
		return 0, false
	}
	switch s := info.Selections[sel]; {
	case s == nil:
		return 0, false
	case s.Kind() == types.MethodVal:
		return 1, true
	case s.Kind() == types.MethodExpr:
		return 2, true
	}
	return 0, false
}

// unconvert returns expr without conversions to a function type, as in
// step(func(t *testing.T) {...}).
func unconvert(info *types.Info, expr ast.Expr) ast.Expr {
	for {
		call, ok := ast.Unparen(expr).(*ast.CallExpr)
		if !ok || len(call.Args) != 1 {
			return expr
		}
		tv, ok := info.Types[call.Fun]
		if !ok || !tv.IsType() || !isFunc(tv.Type) {
			return expr
		}
		expr = call.Args[0]
	}
}

// methodExprRunOnTestingT reports a call such as (*testing.T).Run(t, name, f),
// which is not counted as a Run but still owns its callback.
func methodExprRunOnTestingT(info *types.Info, call *ast.CallExpr) bool {
	sel, ok := ast.Unparen(unconvert(info, call.Fun)).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != runMethod {
		return false
	}
	s := info.Selections[sel]
	if s == nil || s.Kind() != types.MethodExpr {
		return false
	}
	sig, ok := s.Obj().Type().(*types.Signature)
	return ok && sig.Recv() != nil && isTestingTPointer(sig.Recv().Type())
}

// blocksParallel reports whether root refers to a testing Setenv or Chdir,
// directly, through a function in this package, or through a callback or
// builder passed to a *testing.T Run. A Run callback that can't be resolved
// counts as blocking, and so does a call that can't be resolved and is passed
// a test value. Calls inside nested function literals count even when the
// literal may never run: missing a Parallel recommendation is safe,
// recommending one that panics is not.
func blocksParallel(pass *checker, root ast.Node, visited map[ast.Node]bool) bool {
	if visited[root] {
		return false
	}
	visited[root] = true
	pass.checking = append(pass.checking, root)
	defer func() { pass.checking = pass.checking[:len(pass.checking)-1] }()

	info := pass.TypesInfo
	blocked := false
	ast.Inspect(root, func(n ast.Node) bool {
		if blocked {
			return false
		}
		if lit, ok := n.(*ast.FuncLit); ok && n != root && visited[lit] {
			return false
		}
		if parallelBlockingMethodOnTestingT(pass, n) {
			blocked = true
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		funcs, resolved := calledFuncs(pass, call)
		if !resolved && passesTestValue(pass, call) {
			blocked = true
			return false
		}
		// A function's callback parameters are checked here, at the call site.
		// A callback without a test parameter may still hold one, as in
		// invoke(env{t}.setup), so any callback that resolves is inspected.
		callees := funcs
		if lit, ok := ast.Unparen(call.Fun).(*ast.FuncLit); ok {
			callees = append(slices.Clip(funcs), lit)
		}
		for _, arg := range callbackArgs(info, call) {
			if tupleTakesTestingT(pass, info.TypeOf(arg)) {
				blocked = true
				return false
			}
			// A callback that a helper may pass to Run, as in driver(t, c.run),
			// must resolve like one passed to Run here. One whose parameter
			// can't be bound, such as a variadic one, may be passed on too.
			for _, callee := range callees {
				if !takesTestingT(pass, info.TypeOf(arg)) || funcParams(callee) == nil {
					continue
				}
				v := argParam(pass, callee, call, arg)
				if (v == nil || mayForward(pass, callee, v)) && !runCallbackResolves(pass, arg) {
					blocked = true
					return false
				}
			}
			if _, isLit := ast.Unparen(arg).(*ast.FuncLit); isLit || !isFunc(info.TypeOf(arg)) {
				continue
			}
			argFuncs, ok := callbackArgFuncs(pass, arg)
			if !ok && takesTestingT(pass, info.TypeOf(arg)) {
				blocked = true
				return false
			}
			funcs = append(funcs, argFuncs...)
		}
		for _, fn := range funcs {
			if blocksParallel(pass, fn, visited) {
				blocked = true
				return false
			}
		}
		cbIndex, isRun := runCallbackIndex(pass, call)
		if !isRun {
			return true
		}
		if len(call.Args) <= cbIndex {
			blocked = true
			return false
		}
		cb := unconvert(info, call.Args[cbIndex])
		if builderCall, ok := ast.Unparen(cb).(*ast.CallExpr); ok {
			callbacks, resolved := builderCallbacks(pass, builderCall)
			blocked = !resolved
			for _, cb := range callbacks {
				blocked = blocked || blocksParallel(pass, cb.fn, visited)
			}
		} else if target, _ := runCallback(pass, cb); target != nil {
			blocked = blocksParallel(pass, target, visited)
		} else if funcs, complete := localInterfaceCallback(pass, cb); funcs != nil {
			blocked = !complete
			for _, fn := range funcs {
				blocked = blocked || blocksParallel(pass, fn, visited)
			}
		} else {
			// A callback parameter, as in forEachDriver(t, f), is checked
			// where its argument is passed.
			blocked = !boundParam(pass, cb)
		}
		return !blocked
	})
	return blocked
}

// calledFuncs returns the functions in this package that call may run, and
// whether its target is known. Like base, a struct field, a package-level
// variable, a function from another package, and a method of another
// package's interface called without a test value are trusted to run nothing.
// A local variable that can't be resolved, such as one that is reassigned or
// set from a call, is unknown.
func calledFuncs(pass *checker, call *ast.CallExpr) ([]ast.Node, bool) {
	info := pass.TypesInfo
	switch fun := callee(info, call).(type) {
	case *ast.Ident:
		switch obj := info.Uses[fun].(type) {
		case *types.Func:
			if decl := funcDeclForObject(pass, obj); decl != nil {
				return []ast.Node{decl}, true
			}
		case *types.Var:
			// A saved method value bound to a function, as in cb := f.Do,
			// runs the method and may run f. A saved testing method, as in
			// run := t.Run, is trusted like a direct call.
			if sel := localMethodValue(pass, fun); sel != nil {
				if isTestingMethod(info, sel) {
					return nil, true
				}
				if isFunc(info.TypeOf(sel.X)) {
					return callbackArgFuncs(pass, sel)
				}
			}
			if fn, _ := localFunc(pass, obj); fn != nil {
				return []ast.Node{fn}, true
			}
			if funcs, complete := localInterfaceMethod(pass, obj); funcs != nil {
				return funcs, complete
			}
			return nil, !unresolvedLocal(pass, fun)
		}
	case *ast.SelectorExpr:
		selection := info.Selections[fun]
		if selection == nil || selection.Kind() == types.FieldVal {
			return nil, true
		}
		method, ok := selection.Obj().(*types.Func)
		if !ok || (method.Pkg() != nil && method.Pkg().Path() == testingPackage) {
			return nil, true
		}
		if method.Pkg() == pass.Pkg && hiddenFuncRecv(info, fun) {
			return nil, false
		}
		if decl := funcDeclForObject(pass, method); decl != nil {
			return []ast.Node{decl}, true
		}
		// An implementation may hold the test in its receiver, as in
		// envHelper{t}.Setup(), so this package's interfaces are always followed.
		local := localInterface(pass, selection)
		if !local && !passesTestValue(pass, call) {
			return nil, true
		}
		// Another package's interface, like its functions, is trusted when its
		// implementations here are incomplete.
		decls, complete := funcDeclsForObject(pass, method, selectionRecv(selection))
		nodes := make([]ast.Node, len(decls))
		for i, decl := range decls {
			nodes[i] = decl
		}
		return nodes, complete || !local
	case *ast.CallExpr:
		callbacks, resolved := builderCallbacks(pass, fun)
		nodes := make([]ast.Node, len(callbacks))
		for i, cb := range callbacks {
			nodes[i] = cb.fn
		}
		return nodes, resolved
	case *ast.IndexExpr, *ast.TypeAssertExpr, *ast.StarExpr:
		return nil, false
	}
	return nil, true
}

// callbackArgFuncs returns the functions that a callback argument may run,
// and whether they are known: a literal or named function, the callbacks a
// builder call returns, or the methods a method value may run. Like calls,
// fields, package-level variables and methods from other packages are
// trusted.
func callbackArgFuncs(pass *checker, arg ast.Expr) ([]ast.Node, bool) {
	arg = unconvert(pass.TypesInfo, arg)
	if fn, _ := runCallback(pass, arg); fn != nil {
		return []ast.Node{fn}, true
	}
	switch e := ast.Unparen(arg).(type) {
	case *ast.CallExpr:
		callbacks, resolved := builderCallbacks(pass, e)
		funcs := make([]ast.Node, len(callbacks))
		for i, cb := range callbacks {
			funcs[i] = cb.fn
		}
		return funcs, resolved
	case *ast.SelectorExpr:
		selection := pass.TypesInfo.Selections[e]
		if selection == nil || selection.Kind() == types.FieldVal {
			return nil, true
		}
		method, ok := selection.Obj().(*types.Func)
		if !ok || (method.Pkg() != pass.Pkg && !localInterface(pass, selection)) {
			return nil, true
		}
		decls, complete := funcDeclsForObject(pass, method, selectionRecv(selection))
		funcs := make([]ast.Node, len(decls))
		for i, decl := range decls {
			funcs[i] = decl
		}
		if method.Pkg() == pass.Pkg && hiddenFuncRecv(pass.TypesInfo, e) {
			complete = false
		}
		// A method value bound to a function, as in f.Run, may run it.
		if isFunc(pass.TypesInfo.TypeOf(e.X)) {
			recvFuncs, ok := callbackArgFuncs(pass, e.X)
			funcs = append(funcs, recvFuncs...)
			complete = complete && ok
		}
		return funcs, complete
	case *ast.IndexExpr, *ast.TypeAssertExpr, *ast.StarExpr:
		return nil, false
	case *ast.Ident:
		if sel := localMethodValue(pass, e); sel != nil && isFunc(pass.TypesInfo.TypeOf(sel.X)) {
			return callbackArgFuncs(pass, sel)
		}
		if funcs, complete := localInterfaceMethod(pass, pass.TypesInfo.Uses[e]); funcs != nil {
			return funcs, complete
		}
	}
	return nil, !unresolvedLocal(pass, arg)
}

// hiddenFuncRecv reports whether sel selects a method of a function type
// through a struct that embeds it, as in w.RunStep, so the function it runs
// can't be followed.
func hiddenFuncRecv(info *types.Info, sel *ast.SelectorExpr) bool {
	s := info.Selections[sel]
	if s == nil || s.Kind() == types.FieldVal || isFunc(info.TypeOf(sel.X)) {
		return false
	}
	sig, ok := s.Obj().Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	recv := receiverNamed(sig.Recv().Type())
	return recv != nil && isFunc(recv)
}

// localInterface reports whether selection calls a method through an
// interface declared in this package, including one that embeds another
// package's interface, as in interface{ io.Closer }. Such an interface may be
// implemented here, so its implementations are followed.
func localInterface(pass *checker, selection *types.Selection) bool {
	recv := selectionRecv(selection)
	if !types.IsInterface(recv) {
		sig, ok := selection.Obj().Type().(*types.Signature)
		if !ok || sig.Recv() == nil || !types.IsInterface(sig.Recv().Type()) {
			return false
		}
		recv = sig.Recv().Type()
	}
	named, ok := types.Unalias(recv).(*types.Named)
	return !ok || named.Obj().Pkg() == pass.Pkg
}

// selectionRecv returns the type a method selection is looked up on: the
// interface it is promoted from through embedded fields, as in a struct
// embedding interface{ Base; Extra() }, or else the receiver.
func selectionRecv(selection *types.Selection) types.Type {
	if embedded := embeddedInterface(selection.Recv(), selection.Index()); embedded != nil {
		return embedded
	}
	return selection.Recv()
}

// embeddedInterface returns the interface that the field path, as from
// LookupFieldOrMethod, reaches a method through, or nil when the method is
// declared on a concrete type.
func embeddedInterface(recv types.Type, path []int) types.Type {
	if len(path) == 0 {
		return nil
	}
	for _, index := range path[:len(path)-1] {
		if types.IsInterface(recv) {
			return recv
		}
		if ptr, ok := recv.Underlying().(*types.Pointer); ok {
			recv = ptr.Elem()
		}
		st, ok := recv.Underlying().(*types.Struct)
		if !ok {
			return nil
		}
		recv = st.Field(index).Type()
	}
	if types.IsInterface(recv) {
		return recv
	}
	return nil
}

// localInterfaceMethod returns the implementations that a local variable set
// once from an interface method value, such as setup := h.Setup, or from a
// local that copies one, may run, and whether they are all known. funcs is nil
// for any other variable.
func localInterfaceMethod(pass *checker, obj types.Object) (funcs []ast.Node, complete bool) {
	v, ok := obj.(*types.Var)
	if !ok {
		return nil, false
	}
	local := pass.locals[v]
	if local == nil || local.mutated {
		return nil, false
	}
	initial := ast.Unparen(unconvert(pass.TypesInfo, local.initial))
	if id, isIdent := initial.(*ast.Ident); isIdent {
		return localInterfaceMethod(pass, pass.TypesInfo.Uses[id])
	}
	sel, ok := initial.(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}
	selection := pass.TypesInfo.Selections[sel]
	if selection == nil || selection.Kind() != types.MethodVal {
		return nil, false
	}
	// A method promoted from an embedded interface has the struct as its
	// receiver; funcDeclsForObject then uses the declaring interface.
	if sig, ok := selection.Obj().Type().(*types.Signature); !ok || sig.Recv() == nil || !types.IsInterface(sig.Recv().Type()) {
		return nil, false
	}
	decls, complete := funcDeclsForObject(pass, selection.Obj(), selectionRecv(selection))
	for _, decl := range decls {
		funcs = append(funcs, decl)
	}
	if funcs == nil {
		funcs = []ast.Node{}
	}
	return funcs, complete
}

// unresolvedLocal reports whether expr is a local function variable whose
// function can't be resolved, such as one that is reassigned or set from a
// call. An unchanged parameter is resolved at each call site instead.
func unresolvedLocal(pass *checker, expr ast.Expr) bool {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := pass.TypesInfo.Uses[id].(*types.Var)
	if !ok || v.IsField() || v.Parent() == nil || v.Parent() == v.Pkg().Scope() {
		return false
	}
	fn, reassigned := localFunc(pass, v)
	if fn != nil || trustedAlias(pass, v) {
		return false
	}
	// A parameter of a function literal around the code being checked, as
	// when a Run inside the literal is analyzed on its own, isn't bound.
	return reassigned || !pass.params[v] || pass.litParams[v] && !checking(pass, v.Pos())
}

type forwardKey struct {
	fn ast.Node
	v  *types.Var
}

// mayForward reports whether fn does anything with its parameter v other than
// call it, such as pass it to Run or another function, convert it, or call a
// method on it, so the argument may become a Run callback.
func mayForward(pass *checker, fn ast.Node, v *types.Var) bool {
	key := forwardKey{fn: fn, v: v}
	if forwards, ok := pass.forwards[key]; ok {
		return forwards
	}
	called := map[*ast.Ident]bool{}
	forwards := false
	ast.Inspect(fn, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			if id, ok := ast.Unparen(n.Fun).(*ast.Ident); ok {
				called[id] = true
			}
		case *ast.Ident:
			forwards = forwards || pass.TypesInfo.Uses[n] == v && !called[n]
		}
		return !forwards
	})
	pass.forwards[key] = forwards
	return forwards
}

// runCallbackResolves reports whether a Run callback is one that is checked:
// a function, a bound parameter, a complete local interface method value, or
// a resolved builder's result.
func runCallbackResolves(pass *checker, expr ast.Expr) bool {
	cb := unconvert(pass.TypesInfo, expr)
	if fn, _ := runCallback(pass, cb); fn != nil || boundParam(pass, cb) {
		return true
	}
	if funcs, complete := localInterfaceCallback(pass, cb); funcs != nil {
		return complete
	}
	if call, ok := ast.Unparen(cb).(*ast.CallExpr); ok {
		_, resolved := builderCallbacks(pass, call)
		return resolved
	}
	return false
}

// boundParam reports whether expr is an unchanged parameter whose argument is
// checked at each call site.
func boundParam(pass *checker, expr ast.Expr) bool {
	id, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := pass.TypesInfo.Uses[id].(*types.Var)
	if !ok || !pass.params[v] {
		return false
	}
	if local := pass.locals[v]; local != nil && local.mutated {
		return false
	}
	return !pass.litParams[v] || checking(pass, v.Pos())
}

// checking reports whether pos is inside a function that blocksParallel is
// inspecting, whose parameters were bound where it was reached.
func checking(pass *checker, pos token.Pos) bool {
	for _, n := range pass.checking {
		if n.Pos() <= pos && pos < n.End() {
			return true
		}
	}
	return false
}

// trustedAlias reports whether an unchanged local holds, directly or through
// other locals, a function that a direct call would trust: a package-level
// variable, or a function or variable from another package, as in
// check := require.NoError.
func trustedAlias(pass *checker, v *types.Var) bool {
	for range len(pass.locals) + 1 {
		local := pass.locals[v]
		if local == nil || local.mutated {
			return false
		}
		var obj types.Object
		switch e := uninstantiated(pass.TypesInfo, unconvert(pass.TypesInfo, local.initial)).(type) {
		case *ast.Ident:
			obj = pass.TypesInfo.Uses[e]
		case *ast.SelectorExpr:
			if s := pass.TypesInfo.Selections[e]; s != nil {
				if s.Kind() == types.FieldVal {
					return true
				}
				return s.Obj().Pkg() != pass.Pkg && !localInterface(pass, s)
			}
			obj = pass.TypesInfo.Uses[e.Sel]
		default:
			return false
		}
		switch o := obj.(type) {
		case *types.Func:
			return o.Pkg() != pass.Pkg
		case *types.Var:
			if o.Pkg() != nil && o.Parent() == o.Pkg().Scope() {
				return true
			}
			v = o
		default:
			return false
		}
	}
	return false
}

// callee returns the function that call invokes, without parentheses or
// explicit instantiation.
func callee(info *types.Info, call *ast.CallExpr) ast.Expr {
	return uninstantiated(info, call.Fun)
}

// uninstantiated returns expr without parentheses or explicit instantiation.
// An index into a collection, such as cbs[0], is returned as is.
func uninstantiated(info *types.Info, expr ast.Expr) ast.Expr {
	expr = ast.Unparen(expr)
	var x ast.Expr
	switch index := expr.(type) {
	case *ast.IndexExpr:
		x = ast.Unparen(index.X)
	case *ast.IndexListExpr:
		x = ast.Unparen(index.X)
	default:
		return expr
	}
	id, _ := x.(*ast.Ident)
	if sel, ok := x.(*ast.SelectorExpr); ok {
		id = sel.Sel
	}
	if _, ok := info.Instances[id]; id != nil && ok {
		return x
	}
	return expr
}

// passesTestValue reports whether call passes an argument that may be a
// *testing.T. An empty interface such as any is not counted: nearly every
// call passing one would count, and a test is rarely passed that way.
func passesTestValue(pass *checker, call *ast.CallExpr) bool {
	for i, arg := range call.Args {
		typ := pass.TypesInfo.TypeOf(arg)
		// cb(ts...) passes the slice's elements.
		if typ == nil {
			continue
		}
		if slice, ok := typ.Underlying().(*types.Slice); ok && call.Ellipsis.IsValid() && i == len(call.Args)-1 {
			typ = slice.Elem()
		}
		// A call such as cb(testArgs(t)) passes each of its results.
		if tuple, ok := typ.(*types.Tuple); ok {
			for i := range tuple.Len() {
				if isTestValue(pass, tuple.At(i).Type()) {
					return true
				}
			}
		} else if isTestValue(pass, typ) {
			return true
		}
	}
	return false
}

func isTestValue(pass *checker, typ types.Type) bool {
	if iface := interfaceOf(typ); iface != nil && iface.Empty() {
		return false
	}
	return mayHoldTestingT(pass, typ)
}

// mayHoldTestingT reports whether a value of typ may be a *testing.T, an
// interface it implements, or a struct embedding one.
func mayHoldTestingT(pass *checker, typ types.Type) bool {
	return holdsTestingT(pass, typ, map[types.Type]bool{})
}

func holdsTestingT(pass *checker, typ types.Type, seen map[types.Type]bool) bool {
	if typ == nil {
		return false
	}
	if isTestingTPointer(typ) {
		return true
	}
	if iface := interfaceOf(typ); iface != nil {
		testingT := testingTPointer(pass)
		return testingT != nil && types.Implements(testingT, iface)
	}
	// A struct may embed *testing.T, or an interface declaring Setenv or Chdir
	// that a *testing.T satisfies.
	for _, name := range []string{"Setenv", "Chdir"} {
		method, _, _ := types.LookupFieldOrMethod(typ, true, pass.Pkg, name)
		fn, ok := method.(*types.Func)
		if !ok {
			continue
		}
		if fn.Pkg() != nil && fn.Pkg().Path() == testingPackage {
			return true
		}
		sig, ok := fn.Type().(*types.Signature)
		if !ok || sig.Recv() == nil {
			continue
		}
		iface := interfaceOf(sig.Recv().Type())
		testingT := testingTPointer(pass)
		if iface != nil && testingT != nil && types.Implements(testingT, iface) {
			return true
		}
	}
	// A wrapper that overrides Setenv and Chdir still holds the test or
	// interface it embeds, as in w.T.Setenv.
	if ptr, ok := typ.Underlying().(*types.Pointer); ok {
		typ = ptr.Elem()
	}
	st, ok := typ.Underlying().(*types.Struct)
	if !ok || seen[typ] {
		return false
	}
	seen[typ] = true
	for i := range st.NumFields() {
		field := st.Field(i)
		if !field.Embedded() {
			continue
		}
		if iface := interfaceOf(field.Type()); iface != nil && iface.Empty() {
			continue
		}
		if holdsTestingT(pass, field.Type(), seen) {
			return true
		}
	}
	return false
}

// testingTPointer returns *testing.T from the package's imports, or nil.
func testingTPointer(pass *checker) types.Type {
	for _, imp := range pass.Pkg.Imports() {
		if imp.Path() != testingPackage {
			continue
		}
		if obj, ok := imp.Scope().Lookup("T").(*types.TypeName); ok {
			return types.NewPointer(obj.Type())
		}
	}
	return nil
}

// runCallback resolves a Run callback to the function it runs: a literal, a
// function declaration, or the literal that declares a local variable.
func runCallback(pass *checker, expr ast.Expr) (ast.Node, *ast.FieldList) {
	switch e := uninstantiated(pass.TypesInfo, unconvert(pass.TypesInfo, expr)).(type) {
	case *ast.FuncLit:
		return e, e.Type.Params
	case *ast.Ident:
		obj := pass.TypesInfo.Uses[e]
		if decl := funcDeclForObject(pass, obj); decl != nil {
			return decl, decl.Type.Params
		}
		local, _ := localFunc(pass, obj)
		switch fn := local.(type) {
		case *ast.FuncLit:
			return fn, fn.Type.Params
		case *ast.FuncDecl:
			return fn, fn.Type.Params
		}
	}
	return nil, nil
}

// localFunc returns the function that a local variable is declared with: a
// literal, the declaration of a named function or method value, or the
// function of the local it copies. reassigned is true, and fn nil, when the variable, or the local
// it copies, is reassigned or has its address taken. Fields, package-level
// variables and other initial values give nil.
func localFunc(pass *checker, obj types.Object) (fn ast.Node, reassigned bool) {
	v, ok := obj.(*types.Var)
	if !ok || v.IsField() || v.Parent() == nil || v.Parent() == v.Pkg().Scope() {
		return nil, false
	}
	local := pass.locals[v]
	if local == nil {
		return nil, false
	}
	if local.mutated {
		return nil, true
	}
	switch e := uninstantiated(pass.TypesInfo, unconvert(pass.TypesInfo, local.initial)).(type) {
	case *ast.FuncLit:
		return e, false
	case *ast.SelectorExpr:
		// A method value bound to a function, as in f.Run with f a func
		// type, also runs f, which one declaration doesn't show.
		if isFunc(pass.TypesInfo.TypeOf(e.X)) || hiddenFuncRecv(pass.TypesInfo, e) {
			return nil, true
		}
		if selection := pass.TypesInfo.Selections[e]; selection != nil && selection.Kind() != types.FieldVal {
			if decl := funcDeclForObject(pass, selection.Obj()); decl != nil {
				return decl, false
			}
		}
	case *ast.Ident:
		if decl := funcDeclForObject(pass, pass.TypesInfo.Uses[e]); decl != nil {
			return decl, false
		}
		return localFunc(pass, pass.TypesInfo.Uses[e])
	}
	return nil, false
}

// checker is an analysis pass with the parameters, receivers, and the initial
// value and writes of each variable, indexed once so each callback lookup
// doesn't rescan its function.
type checker struct {
	*analysis.Pass
	locals map[*types.Var]*localVar
	params map[*types.Var]bool
	// litParams holds the parameters of function literals.
	litParams map[*types.Var]bool
	// checking holds the functions blocksParallel is inspecting.
	checking []ast.Node
	// named holds the package's concrete named types in source order.
	named []*types.Named
	impls map[implKey]implResult
	// building holds the builders whose results are being resolved.
	building map[ast.Node]bool
	// built holds builder results that don't depend on building or on
	// bindings made outside them.
	built map[*ast.CallExpr]builtResult
	// cycles counts the builders found already being resolved.
	cycles int
	// bindings holds the arguments of the builders being resolved.
	bindings map[*types.Var]binding
	// depth is the number of builders being resolved, and minBound the
	// shallowest depth of a binding used since the current one started.
	depth    int
	minBound int
	// forwards holds whether a function passes a parameter to Run.
	forwards map[forwardKey]bool
	uses     map[forwardKey]argUse
	litVars  map[*ast.FuncLit]*types.Var
	aliases  map[*types.Var][]*types.Var
}

type implKey struct {
	method *types.Func
	iface  *types.Interface
}

type implResult struct {
	decls    []*ast.FuncDecl
	complete bool
}

type localVar struct {
	initial ast.Expr
	mutated bool
}

func newChecker(pass *analysis.Pass) *checker {
	c := &checker{
		Pass:      pass,
		locals:    map[*types.Var]*localVar{},
		params:    map[*types.Var]bool{},
		litParams: map[*types.Var]bool{},
		checking:  nil,
		named:     nil,
		impls:     map[implKey]implResult{},
		building:  map[ast.Node]bool{},
		built:     map[*ast.CallExpr]builtResult{},
		cycles:    0,
		bindings:  map[*types.Var]binding{},
		depth:     0,
		minBound:  math.MaxInt,
		forwards:  map[forwardKey]bool{},
		uses:      map[forwardKey]argUse{},
		litVars:   nil,
		aliases:   nil,
	}
	for _, def := range pass.TypesInfo.Defs {
		typeName, ok := def.(*types.TypeName)
		if !ok || typeName.IsAlias() {
			continue
		}
		if named, ok := typeName.Type().(*types.Named); ok && !types.IsInterface(named) {
			c.named = append(c.named, named)
		}
	}
	sort.Slice(c.named, func(i, j int) bool { return c.named[i].Obj().Pos() < c.named[j].Obj().Pos() })
	addParams := func(fields *ast.FieldList) {
		if fields == nil {
			return
		}
		for _, field := range fields.List {
			for _, name := range field.Names {
				if v, ok := pass.TypesInfo.Defs[name].(*types.Var); ok {
					c.params[v] = true
				}
			}
		}
	}
	local := func(id *ast.Ident, defs bool) *localVar {
		var obj types.Object
		if defs {
			obj = pass.TypesInfo.Defs[id]
		} else {
			obj = pass.TypesInfo.Uses[id]
		}
		v, ok := obj.(*types.Var)
		if !ok {
			return nil
		}
		if c.locals[v] == nil {
			c.locals[v] = &localVar{}
		}
		return c.locals[v]
	}
	write := func(target ast.Expr) {
		if id, ok := ast.Unparen(target).(*ast.Ident); ok {
			if l := local(id, false); l != nil {
				l.mutated = true
			}
		}
	}
	for _, file := range pass.Files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				addParams(n.Recv)
			case *ast.FuncLit:
				for _, field := range n.Type.Params.List {
					for _, name := range field.Names {
						if v, ok := pass.TypesInfo.Defs[name].(*types.Var); ok {
							c.litParams[v] = true
						}
					}
				}
			case *ast.FuncType:
				addParams(n.Params)
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					id, ok := ast.Unparen(lhs).(*ast.Ident)
					if !ok || pass.TypesInfo.Defs[id] == nil {
						write(lhs)
					} else if l := local(id, true); l != nil && len(n.Lhs) == len(n.Rhs) {
						l.initial = ast.Unparen(n.Rhs[i])
					}
				}
			case *ast.ValueSpec:
				for i, name := range n.Names {
					if l := local(name, true); l != nil && len(n.Names) == len(n.Values) {
						l.initial = ast.Unparen(n.Values[i])
					}
				}
			case *ast.UnaryExpr:
				if n.Op == token.AND {
					write(n.X)
				}
			case *ast.SelectorExpr:
				// A pointer method such as cb.Set(f) may change cb.
				if addressesReceiver(pass.TypesInfo, n) {
					write(n.X)
				}
			case *ast.RangeStmt:
				if n.Tok == token.ASSIGN {
					write(n.Key)
					write(n.Value)
				}
			}
			return true
		})
	}
	return c
}

func (a *parallelAnalyzer) run(p *analysis.Pass) (interface{}, error) {
	if !slices.ContainsFunc(p.Files, func(f *ast.File) bool { return isTestFile(p.Fset, f) }) {
		return nil, nil
	}
	pass := newChecker(p)
	inspector := inspector.New(pass.Files)

	nodeFilter := []ast.Node{
		(*ast.FuncDecl)(nil),
	}

	inspector.Preorder(nodeFilter, func(node ast.Node) {
		funcDecl := node.(*ast.FuncDecl)
		// Only process _test.go files
		if !isTestFile(pass.Fset, funcDecl) {
			return
		}
		a.analyzeTestFunction(pass, funcDecl)
	})

	return nil, nil
}

func isTestFile(fset *token.FileSet, n ast.Node) bool {
	return strings.HasSuffix(fset.File(n.Pos()).Name(), "_test.go")
}

const testingPackage = "testing"

const runMethod = "Run"

// methodRunIsCalledOnTestingT counts x.Run when x has type *testing.T.
// The receiver name is not used, so a renamed intermediate is counted.
func methodRunIsCalledOnTestingT(info *types.Info, node ast.Node) bool {
	call, ok := node.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := ast.Unparen(unconvert(info, call.Fun)).(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != runMethod {
		return false
	}
	// A method expression like (*testing.T).Run(t, name, f) moves the callback to Args[2].
	s := info.Selections[sel]
	if s == nil || s.Kind() != types.MethodVal {
		return false
	}
	// Matching the method rather than the receiver covers a struct that
	// embeds *testing.T.
	sig, ok := s.Obj().Type().(*types.Signature)
	return ok && sig.Recv() != nil && isTestingTPointer(sig.Recv().Type())
}

func isTestingTPointer(typ types.Type) bool {
	ptr, ok := types.Unalias(typ).(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := types.Unalias(ptr.Elem()).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == testingPackage && obj.Name() == "T"
}

// parallelBlockingMethodOnTestingT reports a reference to Setenv or Chdir on a
// *testing.T, called or not, so setenv := t.Setenv is caught too. The
// receiver name is not used, so a renamed parameter still blocks Parallel.
func parallelBlockingMethodOnTestingT(pass *checker, node ast.Node) bool {
	// A saved method value, as in setenv := t.Setenv, used anywhere.
	if id, ok := node.(*ast.Ident); ok {
		if sel := localMethodValue(pass, id); sel != nil {
			return parallelBlockingMethodOnTestingT(pass, sel)
		}
		return false
	}
	sel, ok := node.(*ast.SelectorExpr)
	if !ok || (sel.Sel.Name != "Setenv" && sel.Sel.Name != "Chdir") {
		return false
	}
	if isTestingMethod(pass.TypesInfo, sel) {
		return true
	}
	// A package interface declaring Setenv may hold a *testing.T, including
	// one embedded in a struct.
	typ := pass.TypesInfo.TypeOf(sel.X)
	if selection, ok := pass.TypesInfo.Selections[sel]; ok {
		if sig, ok := selection.Obj().Type().(*types.Signature); ok && sig.Recv() != nil {
			typ = sig.Recv().Type()
		}
	}
	return typ != nil && types.IsInterface(typ) && mayHoldTestingT(pass, typ)
}

// isTestingMethod reports whether sel selects a method declared in package
// testing, including one promoted from an embedded *testing.T.
func isTestingMethod(info *types.Info, sel *ast.SelectorExpr) bool {
	selection, ok := info.Selections[sel]
	if !ok {
		return false
	}
	fn, ok := selection.Obj().(*types.Func)
	return ok && fn.Pkg() != nil && fn.Pkg().Path() == testingPackage
}

func declaredParamObject(info *types.Info, params *ast.FieldList) types.Object {
	if params == nil || len(params.List) == 0 || len(params.List[0].Names) == 0 {
		return nil
	}
	return info.Defs[params.List[0].Names[0]]
}

func runNestedInCallback(node ast.Node, callbacks []*ast.FuncLit) bool {
	for _, lit := range callbacks {
		if node.Pos() > lit.Pos() && node.End() <= lit.End() {
			return true
		}
	}
	return false
}

// isTestFunction checks if a function declaration is a test function
// A test function must:
// 1. Start with "Test"
// 2. Have exactly one parameter
// 3. Have that parameter be of type *testing.T
// Returns (true, paramName) if it is a test function, (false, "") if it isn't
func isTestFunction(funcDecl *ast.FuncDecl) (bool, string) {
	testMethodPackageType := testingPackage
	testMethodStruct := "T"
	testPrefix := "Test"

	if !strings.HasPrefix(funcDecl.Name.Name, testPrefix) {
		return false, ""
	}

	if funcDecl.Type.Params != nil && len(funcDecl.Type.Params.List) != 1 {
		return false, ""
	}

	param := funcDecl.Type.Params.List[0]
	if starExp, ok := param.Type.(*ast.StarExpr); ok {
		if selectExpr, ok := starExp.X.(*ast.SelectorExpr); ok {
			if selectExpr.Sel.Name == testMethodStruct {
				if s, ok := selectExpr.X.(*ast.Ident); ok {
					if len(param.Names) > 0 {
						return s.Name == testMethodPackageType, param.Names[0].Name
					}
				}
			}
		}
	}

	return false, ""
}

// loopVarReferencedInRun returns the name of a loop variable that the Run
// callback captures: a reference inside a function literal in the argument or
// in a local literal it names, or an address, explicit as in makeCase(&tc) or
// implicit as in makeCase(tc[:]) on an array or a pointer method value. A value
// passed to a builder, as in makeCase(tc), is copied before Run starts, so it
// is not a capture.
// A loop that declares its variables per iteration, as with := from Go 1.22,
// is checked inside the argument only, as on base.
func loopVarReferencedInRun(pass *checker, call *ast.CallExpr, vars []types.Object, perIteration bool) *string {
	if len(call.Args) != 2 {
		return nil
	}
	info := pass.TypesInfo
	var found *string
	var roots []ast.Node
	addressed := func(x ast.Expr) {
		if base := addressedVar(info, x); base != nil {
			roots = append(roots, base)
		}
	}
	// A callback that a builder only runs before it returns, as in
	// build(func() { _ = tc }), doesn't outlive the loop iteration.
	finished := map[ast.Node]bool{}
	followed := map[*types.Var]bool{}
	var visit func(n ast.Node) bool
	// followRef visits what an unchanged pointer or slice, as in p := &tc,
	// was set to.
	followRef := func(id *ast.Ident) {
		v, ok := info.Uses[id].(*types.Var)
		if !ok || followed[v] || perIteration {
			return
		}
		followed[v] = true
		if local := pass.locals[v]; local != nil && !local.mutated && local.initial != nil && holdsReference(v.Type()) {
			ast.Inspect(local.initial, visit)
		}
	}
	visit = func(n ast.Node) bool {
		if finished[n] {
			return false
		}
		switch n := n.(type) {
		case *ast.FuncLit:
			roots = append(roots, n)
			return false
		case *ast.CallExpr:
			// A call whose results can't hold a reference, as in
			// makeIntCase(read()), tc.Value() or len(tc[:]), finishes
			// before Run with everything it was passed.
			if !mayRetain(info.TypeOf(n)) {
				return false
			}
			if decls := builderDecls(pass, n); len(decls) > 0 {
				for _, arg := range callbackArgs(info, n) {
					if use := classifyArg(pass, decls, n, arg); use == argEager || use == argUnused {
						finished[arg] = true
					}
				}
			}
			// A local builder, as in build(), runs its body before Run; only
			// the callbacks it returns can capture.
			if fun, ok := ast.Unparen(n.Fun).(*ast.Ident); ok {
				if _, isLit := runCallbackLit(pass, fun); isLit {
					callbacks, _ := builderCallbacks(pass, n)
					for _, cb := range callbacks {
						if lit, ok := cb.fn.(*ast.FuncLit); ok && !perIteration && cb.use != argEager && cb.use != argUnused {
							roots = append(roots, lit)
						}
					}
					for _, arg := range n.Args {
						ast.Inspect(arg, visit)
					}
					return false
				}
			}
		case *ast.StarExpr, *ast.IndexExpr:
			// A read that can't hold a reference, as in makeIntCase(*p) or
			// makeIntCase(p[0]), is copied before Run.
			if !mayRetain(info.TypeOf(n.(ast.Expr))) {
				return false
			}
		case *ast.UnaryExpr:
			if n.Op == token.AND {
				addressed(n.X)
				// The storage behind &p.N or &p[0] is kept, though reading
				// it alone would be copied.
				if id := storageRoot(n.X); id != nil {
					followRef(id)
				}
			}
		case *ast.SliceExpr:
			if typ := info.TypeOf(n.X); typ != nil && isArray(typ) {
				addressed(n.X)
			}
		case *ast.SelectorExpr:
			if addressesReceiver(info, n) {
				addressed(n.X)
			}
			if s := info.Selections[n]; s != nil && s.Kind() == types.FieldVal && !mayRetain(info.TypeOf(n)) {
				return false
			}
		case *ast.Ident:
			if lit, ok := runCallbackLit(pass, n); ok {
				if !perIteration {
					roots = append(roots, lit)
				}
			} else if sel := localMethodValue(pass, n); sel != nil && addressesReceiver(info, sel) {
				addressed(sel.X)
			} else if sel != nil && pointerMethod(info, sel) {
				// A saved pointer method keeps its receiver, as in
				// p := &tc; cb := p.check.
				if id := receiverRoot(info, sel.X); id != nil {
					followRef(id)
				}
			} else {
				followRef(n)
			}
		}
		return true
	}
	ast.Inspect(call.Args[1], visit)
	for i := 0; i < len(roots) && found == nil; i++ {
		ast.Inspect(roots[i], func(n ast.Node) bool {
			ident, ok := n.(*ast.Ident)
			if !ok {
				return true
			}
			followRef(ident)
			for _, o := range vars {
				if pass.TypesInfo.ObjectOf(ident) == o {
					found = &ident.Name
				}
			}
			return true
		})
	}
	return found
}

// perIterationLoop reports whether each iteration of rng has its own
// variables, as with := in a file for Go 1.22 or later.
func perIterationLoop(pass *checker, rng *ast.RangeStmt) bool {
	if rng.Tok != token.DEFINE {
		return false
	}
	for _, file := range pass.Files {
		if file.FileStart <= rng.Pos() && rng.Pos() < file.FileEnd {
			v := pass.TypesInfo.FileVersions[file]
			return v != "" && version.Compare(v, "go1.22") >= 0
		}
	}
	return false
}

// storageRoot returns the variable that x is read from through fields,
// indexes and dereferences, as p in p.N, p[0] or (*p).N.
func storageRoot(x ast.Expr) *ast.Ident {
	for {
		switch e := ast.Unparen(x).(type) {
		case *ast.Ident:
			return e
		case *ast.SelectorExpr:
			x = e.X
		case *ast.IndexExpr:
			x = e.X
		case *ast.StarExpr:
			x = e.X
		default:
			return nil
		}
	}
}

// addressedVar returns the variable whose storage &x refers to, through
// fields and array elements, or nil when x is elsewhere, as in &tests[i] on a
// slice or &Config{...}.
func addressedVar(info *types.Info, x ast.Expr) *ast.Ident {
	for {
		switch e := ast.Unparen(x).(type) {
		case *ast.Ident:
			return e
		case *ast.SelectorExpr:
			s := info.Selections[e]
			if s == nil || s.Kind() != types.FieldVal || s.Indirect() {
				return nil
			}
			x = e.X
		case *ast.IndexExpr:
			typ := info.TypeOf(e.X)
			if typ == nil || !isArray(typ) {
				return nil
			}
			x = e.X
		default:
			return nil
		}
	}
}

// mayRetain reports whether a value of typ may refer to other storage. Only
// basic types are known not to.
func holdsReference(typ types.Type) bool {
	switch t := typ.Underlying().(type) {
	case *types.Pointer, *types.Slice:
		return true
	case *types.Basic:
		return t.Kind() == types.UnsafePointer
	}
	return false
}

func mayRetain(typ types.Type) bool {
	if tuple, ok := typ.(*types.Tuple); ok {
		for i := range tuple.Len() {
			if mayRetain(tuple.At(i).Type()) {
				return true
			}
		}
		return false
	}
	if typ == nil {
		return true
	}
	basic, ok := typ.Underlying().(*types.Basic)
	return !ok || basic.Kind() == types.UnsafePointer
}

// localMethodValue returns the method value that an unchanged local, or a
// chain of locals copying one, is declared with, as in cb := tc.check.
func localMethodValue(pass *checker, id *ast.Ident) *ast.SelectorExpr {
	for range len(pass.locals) + 1 {
		v, ok := pass.TypesInfo.Uses[id].(*types.Var)
		if !ok {
			return nil
		}
		local := pass.locals[v]
		if local == nil || local.mutated {
			return nil
		}
		switch e := ast.Unparen(unconvert(pass.TypesInfo, local.initial)).(type) {
		case *ast.SelectorExpr:
			return e
		case *ast.Ident:
			id = e
		default:
			return nil
		}
	}
	return nil
}

func isArray(typ types.Type) bool {
	_, ok := typ.Underlying().(*types.Array)
	return ok
}

// addressesReceiver reports whether sel takes its receiver's address, as a
// pointer method selected on a value does.
// pointerMethod reports whether sel is a method value with a pointer
// receiver, which keeps the pointer it is called on.
func pointerMethod(info *types.Info, sel *ast.SelectorExpr) bool {
	s := info.Selections[sel]
	if s == nil || s.Kind() != types.MethodVal {
		return false
	}
	sig, ok := s.Obj().Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	_, ptrRecv := sig.Recv().Type().(*types.Pointer)
	return ptrRecv
}

func addressesReceiver(info *types.Info, sel *ast.SelectorExpr) bool {
	s := info.Selections[sel]
	if s == nil || s.Kind() != types.MethodVal || s.Indirect() {
		return false
	}
	sig, ok := s.Obj().Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	_, ptrRecv := sig.Recv().Type().(*types.Pointer)
	_, ptrX := info.TypeOf(sel.X).Underlying().(*types.Pointer)
	return ptrRecv && !ptrX
}

// takesTestingT reports whether typ is a function with a parameter that can
// receive a *testing.T.
func takesTestingT(pass *checker, typ types.Type) bool {
	if typ == nil {
		return false
	}
	sig, ok := typ.Underlying().(*types.Signature)
	if !ok {
		return false
	}
	for i := 0; i < sig.Params().Len(); i++ {
		typ := sig.Params().At(i).Type()
		if slice, ok := typ.(*types.Slice); ok && sig.Variadic() && i == sig.Params().Len()-1 {
			typ = slice.Elem()
		}
		if isTestValue(pass, typ) {
			return true
		}
	}
	return false
}
