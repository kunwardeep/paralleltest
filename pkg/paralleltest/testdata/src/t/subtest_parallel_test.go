package t

import (
	"hidden"
	"io"
	"testing"
	tt "testing"
	"unsafe"
)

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

func TestSerialRangeCaseParallelNestedSubtest(t *testing.T) {
	t.Parallel()
	testCases := []struct {
		name string
	}{{name: "foo"}}
	for _, tc := range testCases { // want "Range statement for test TestSerialRangeCaseParallelNestedSubtest missing the call to method parallel in test Run"
		t.Run(tc.name, func(t *testing.T) {
			t.Run("leaf", func(t *testing.T) {
				t.Parallel()
			})
		})
	}
}

func TestRangeParallelCase(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"a"} {
		tc := tc
		t.Run(tc, func(t *testing.T) {
			t.Parallel()
			t.Run("leaf", func(t *testing.T) {
				t.Parallel()
			})
		})
	}
}

func TestSerialRenamedParentNestedParallelSubtest(t *testing.T) { // want "Function TestSerialRenamedParentNestedParallelSubtest missing the call to method parallel"
	t.Run("group", func(st *testing.T) { // want "Function TestSerialRenamedParentNestedParallelSubtest missing the call to method parallel in the test run"
		st.Run("leaf", func(t *testing.T) {
			t.Parallel()
		})
	})
}

func TestSerialHelperParallelNestedSubtest(t *testing.T) {
	t.Parallel()
	t.Run("1", serialHelperWithParallelSubtest) // want "Function TestSerialHelperParallelNestedSubtest missing the call to method parallel in the test run"
	t.Run("2", parallelHelper)
}

func serialHelperWithParallelSubtest(t *testing.T) {
	t.Run("leaf", func(t *testing.T) {
		t.Parallel()
	})
}

func parallelHelper(t *testing.T) {
	t.Parallel()
}

func TestSerialBuilderParallelNestedSubtest(t *testing.T) {
	t.Parallel()
	t.Run("1", serialBuilderWithParallelSubtest()) // want "Function TestSerialBuilderParallelNestedSubtest missing the call to method parallel in the test run"
	t.Run("2", parallelBuilder())
}

func serialBuilderWithParallelSubtest() func(t *testing.T) {
	return func(t *testing.T) {
		t.Run("leaf", func(t *testing.T) {
			t.Parallel()
		})
	}
}

func parallelBuilder() func(t *testing.T) {
	return func(t *testing.T) {
		t.Parallel()
	}
}

func TestRenamedGroupNestedSetenv(t *testing.T) {
	t.Run("group", func(st *testing.T) {
		st.Run("leaf", func(t *testing.T) {
			t.Setenv("key", "value")
		})
		st.Run("other", func(u *testing.T) {}) // want "Function TestRenamedGroupNestedSetenv missing the call to method parallel in the test run"
	})
}

func TestRenamedLeafSetenvExemptsAncestors(t *testing.T) {
	t.Run("group", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			lt.Setenv("key", "value")
		})
	})
}

func TestHelperSetenvShadowedParallelLeaf(t *testing.T) {
	t.Parallel()
	t.Run("1", helperSetenvShadowedParallelLeaf)
	t.Run("2", helperSetenvShadowedParallelLeaf)
}

func helperSetenvShadowedParallelLeaf(t *testing.T) {
	t.Setenv("key", "value")
	t.Run("leaf", func(t *testing.T) {
		t.Parallel()
	})
}

func TestBuilderSetenvShadowedParallelLeaf(t *testing.T) {
	t.Parallel()
	t.Run("1", builderSetenvShadowedParallelLeaf())
	t.Run("2", builderSetenvShadowedParallelLeaf())
}

func builderSetenvShadowedParallelLeaf() func(t *testing.T) {
	return func(t *testing.T) {
		t.Setenv("key", "value")
		t.Run("leaf", func(t *testing.T) {
			t.Parallel()
		})
	}
}

type methodNamedHelper struct{}

func (methodNamedHelper) packageHelperNotMethod(t *testing.T) {
	t.Setenv("key", "value")
}

func TestPackageHelperNotMethod(t *testing.T) {
	t.Parallel()
	t.Run("1", packageHelperNotMethod) // want "Function TestPackageHelperNotMethod missing the call to method parallel in the test run"
	t.Run("2", packageHelperNotMethod) // want "Function TestPackageHelperNotMethod missing the call to method parallel in the test run"
}

func packageHelperNotMethod(t *testing.T) {
	t.Run("leaf", func(t *testing.T) {
		t.Parallel()
	})
}

type methodNamedBuilder struct{}

func (methodNamedBuilder) packageBuilderNotMethod() func(t *testing.T) {
	return func(t *testing.T) {
		t.Setenv("key", "value")
	}
}

func TestPackageBuilderNotMethod(t *testing.T) {
	t.Parallel()
	t.Run("1", packageBuilderNotMethod()) // want "Function TestPackageBuilderNotMethod missing the call to method parallel in the test run"
	t.Run("2", packageBuilderNotMethod()) // want "Function TestPackageBuilderNotMethod missing the call to method parallel in the test run"
}

func packageBuilderNotMethod() func(t *testing.T) {
	return func(t *testing.T) {}
}

type genericBuilder[T any] struct{}

func (genericBuilder[T]) Build() func(t *testing.T) {
	return func(t *testing.T) {
		t.Parallel()
	}
}

func TestGenericBuilderParallel(t *testing.T) {
	t.Parallel()
	b := genericBuilder[int]{}
	t.Run("1", b.Build())
	t.Run("2", b.Build())
}

type wrapperDB struct{}

func withDB(t *testing.T, fn func(t *testing.T, db *wrapperDB)) { fn(t, &wrapperDB{}) }

func TestWrapperSubtests(t *testing.T) {
	t.Parallel()
	withDB(t, func(t *testing.T, db *wrapperDB) {
		t.Run("insert", func(t *testing.T) {}) // want "Function TestWrapperSubtests missing the call to method parallel in the test run"
		t.Run("delete", func(t *testing.T) {}) // want "Function TestWrapperSubtests missing the call to method parallel in the test run"
	})
}

func TestWrapperInRange(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a", "b"} { // want "Range statement for test TestWrapperInRange missing the call to method parallel in test Run"
		withDB(t, func(t *testing.T, db *wrapperDB) {
			t.Run(name, func(t *testing.T) {})
		})
	}
}

// t := t is the same *testing.T value. The Run still belongs to this test.
func TestShadowTInRange(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"a", "b"} { // want "Range statement for test TestShadowTInRange missing the call to method parallel in test Run"
		t := t
		t.Run(tc, func(t *testing.T) {})
	}
}

type Builder interface {
	Build() func(t *testing.T)
}

type box struct{}

func (box) Build() func(t *testing.T) {
	return func(t *testing.T) { t.Parallel() }
}

func factory() Builder { return box{} }

func TestInterfaceBuilder(t *testing.T) {
	t.Parallel()
	t.Run("a", factory().Build())
	t.Run("b", factory().Build())
}

// Correct table inside withDB: reinitialised loop var, subtest calls Parallel.
func TestWrapReinitParallel(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a", "b"} {
		name := name
		withDB(t, func(t *testing.T, db *wrapperDB) {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				_ = name
				_ = db
			})
		})
	}
}

// Parent Setenv via the wrapper; the table subtest itself never calls Setenv and omits Parallel.
func TestWrapSetenvSiblingRun(t *testing.T) {
	for _, name := range []string{"a", "b"} { // want "Range statement for test TestWrapSetenvSiblingRun missing the call to method parallel in test Run"
		name := name
		t.Run(name, func(t *testing.T) {
			_ = name
		})
		withDB(t, func(t *testing.T, db *wrapperDB) {
			t.Setenv("K", "V")
			_ = db
		})
	}
}

func envLeafHelper(t *testing.T) { t.Setenv("K", "V") }

func TestRenamedGroupSetenvHelperLeaf(t *testing.T) {
	t.Run("group", func(st *testing.T) {
		st.Run("leaf", envLeafHelper)
	})
}

type aliasT = testing.T

func TestAliasRuns(t *testing.T) {
	t.Parallel()
	func(a *aliasT) {
		a.Run("1", func(t *testing.T) {}) // want "Function TestAliasRuns missing the call to method parallel in the test run"
		a.Run("2", func(t *testing.T) {}) // want "Function TestAliasRuns missing the call to method parallel in the test run"
	}(t)
}

// Setenv in a closure that may never run still exempts the Run.
func TestUnusedSetenvClosure(t *testing.T) {
	t.Parallel()
	t.Run("a", func(t *testing.T) {
		_ = func(u *testing.T) { u.Setenv("K", "V") }
	})
	t.Run("b", func(t *testing.T) {}) // want "Function TestUnusedSetenvClosure missing the call to method parallel in the test run"
}

func TestRangeRenamedGroupSerialLeaf(t *testing.T) {
	t.Parallel()
	for _, n := range []string{"x"} {
		n := n
		t.Run(n, func(t *testing.T) {
			t.Parallel()
			t.Run("group", func(st *testing.T) {
				st.Parallel()
				st.Run("leaf", func(t *testing.T) {}) // want "Function TestRangeRenamedGroupSerialLeaf missing the call to method parallel in the test run"
			})
		})
	}
}

type ptrBuilder interface {
	Build() func(*testing.T)
	Other()
}

type ptrBox struct{}

func (ptrBox) Build() func(*testing.T) { return func(t *testing.T) { t.Parallel() } }
func (*ptrBox) Other()                 {}

func newPtrBuilder() ptrBuilder { return &ptrBox{} }

func TestPointerReceiverInterfaceBuilder(t *testing.T) {
	t.Parallel()
	t.Run("1", newPtrBuilder().Build())
	t.Run("2", newPtrBuilder().Build())
}

func TestMethodExpressionRuns(t *testing.T) {
	t.Parallel()
	(*testing.T).Run(t, "1", func(t *testing.T) { t.Parallel() })
	(*testing.T).Run(t, "2", func(t *testing.T) { t.Parallel() })
}

func renamedImportHelper(x *tt.T) { x.Parallel() }

func TestRenamedImportHelper(t *testing.T) {
	t.Parallel()
	t.Run("1", renamedImportHelper)
	t.Run("2", renamedImportHelper)
}

func aliasSetenvHelper(x *aliasT) { x.Setenv("K", "V") }

func TestAliasSetenvHelper(t *testing.T) {
	t.Parallel()
	t.Run("1", aliasSetenvHelper)
	t.Run("2", aliasSetenvHelper)
}

func TestStoredSetenvClosure(t *testing.T) {
	t.Parallel()
	t.Run("a", func(t *testing.T) {
		f := func() { t.Setenv("K", "V") }
		f()
	})
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

func TestParenSetenvClosure(t *testing.T) {
	t.Parallel()
	t.Run("a", func(t *testing.T) {
		(func() { t.Setenv("K", "V") })()
	})
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

type genericIfaceBuilder[T any] interface{ Build(T) func(*testing.T) }

type genericIfaceImpl struct{}

func (genericIfaceImpl) Build(int) func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

func TestGenericInterfaceBuilder(t *testing.T) {
	t.Parallel()
	var b genericIfaceBuilder[int] = genericIfaceImpl{}
	t.Run("1", b.Build(1))
	t.Run("2", b.Build(2))
}

type baseMaker interface{ Make() func(*testing.T) }

type fullMaker interface {
	baseMaker
	Extra()
}

type fullMakerImpl struct{}

func (fullMakerImpl) Make() func(*testing.T) { return func(t *testing.T) { t.Parallel() } }
func (fullMakerImpl) Extra()                 {}

type baseOnlyMaker struct{}

func (baseOnlyMaker) Make() func(*testing.T) { return func(t *testing.T) {} }

func TestEmbeddedInterfaceBuilder(t *testing.T) {
	t.Parallel()
	var m fullMaker = fullMakerImpl{}
	t.Run("1", m.Make())
	t.Run("2", m.Make())
}

func TestParenRunCallbackSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", (func(lt *testing.T) { lt.Setenv("K", "V") }))
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestLocalVarRunCallbackSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		cb := func(lt *testing.T) { lt.Setenv("K", "V") }
		st.Run("leaf", cb)
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func parenLiteralBuilder() func(*testing.T) {
	return (func(t *testing.T) { t.Setenv("K", "V") })
}

func TestBuilderParenLiteralSetenv(t *testing.T) {
	t.Parallel()
	t.Run("1", parenLiteralBuilder())
	t.Run("2", func(t *testing.T) { t.Parallel() })
}

type genericRecvBuilder[T any] interface{ BuildGeneric(T) func(*testing.T) }

type genericRecvBox[T any] struct{}

func (genericRecvBox[T]) BuildGeneric(T) func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

func TestGenericReceiverInterfaceBuilder(t *testing.T) {
	t.Parallel()
	var b genericRecvBuilder[int] = genericRecvBox[int]{}
	t.Run("1", b.BuildGeneric(1))
	t.Run("2", b.BuildGeneric(2))
}

type setupHarness struct{ setup func() }

func TestStructFieldSetenvClosure(t *testing.T) {
	t.Parallel()
	t.Run("a", func(t *testing.T) {
		var h setupHarness
		h.setup = func() { t.Setenv("K", "V") }
		h.setup()
	})
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

func TestCopiedSetenvClosure(t *testing.T) {
	t.Parallel()
	t.Run("a", func(t *testing.T) {
		f := func() { t.Setenv("K", "V") }
		g := f
		g()
	})
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

func setupEnvHelper(t *testing.T) {
	t.Helper()
	t.Setenv("K", "V")
}

func TestDirectHelperCallSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { setupEnvHelper(lt) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func withTB(t *testing.T, f func(testing.TB)) { f(t) }

func TestTBSetenv(t *testing.T) {
	t.Parallel()
	t.Run("a", func(t *testing.T) { withTB(t, func(tb testing.TB) { tb.Setenv("K", "V") }) })
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

type embeddedT struct{ *testing.T }

func TestEmbeddedTSetenv(t *testing.T) {
	t.Parallel()
	t.Run("a", func(t *testing.T) {
		w := embeddedT{t}
		w.Setenv("K", "V")
	})
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

func TestEmbeddedTRunSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		w := embeddedT{st}
		w.Run("leaf", envLeafHelper)
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type envCases struct{}

func (envCases) setenv(t *testing.T) { t.Setenv("K", "V") }

func TestMethodValueCallbackSetenv(t *testing.T) {
	t.Parallel()
	var e envCases
	t.Run("g", func(st *testing.T) {
		st.Run("a", e.setenv)
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestTableFieldCallbackSetenv(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		run  func(*testing.T)
	}{{"env", func(t *testing.T) { t.Setenv("K", "V") }}}
	t.Run("g", func(st *testing.T) {
		for _, tc := range cases {
			st.Run(tc.name, tc.run)
		}
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestReassignedCallbackSetenv(t *testing.T) {
	cb := func(lt *testing.T) { lt.Parallel() }
	cb = func(lt *testing.T) { lt.Setenv("K", "V") }
	t.Run("g", func(st *testing.T) {
		st.Run("1", cb)
		st.Run("2", func(lt *testing.T) { lt.Parallel() })
	})
}

func namedSetenvCase() (string, func(*testing.T)) {
	return "leaf", func(t *testing.T) { t.Setenv("K", "V") }
}

func TestMultiReturnRunSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run(namedSetenvCase())
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func wrapCase(f func(*testing.T)) func(*testing.T) {
	return func(t *testing.T) { f(t) }
}

func TestWrapperBuilderArgSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", wrapCase(func(lt *testing.T) { lt.Setenv("K", "V") }))
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestRangeCaseHelperSetenv(t *testing.T) {
	for _, name := range []string{"a", "b"} {
		name := name
		t.Run(name, envLeafHelper)
	}
}

func TestRangeCaseRenamedNestedSetenv(t *testing.T) {
	for _, name := range []string{"a", "b"} {
		name := name
		t.Run(name, func(st *testing.T) {
			st.Run("leaf", func(lt *testing.T) { lt.Setenv("K", "V") })
		})
	}
}

func TestRangeWrapperParallel(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a", "b"} {
		name := name
		t.Run(name, func(t *testing.T) {
			withDB(t, func(t *testing.T, _ *wrapperDB) { t.Parallel() })
		})
	}
}

func wrapperParallelHelper(t *testing.T) {
	withDB(t, func(t *testing.T, _ *wrapperDB) { t.Parallel() })
}

func TestHelperWrapperParallel(t *testing.T) {
	t.Parallel()
	t.Run("a", wrapperParallelHelper)
	t.Run("b", wrapperParallelHelper)
}

func TestRangeCopiedTParallel(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a", "b"} {
		name := name
		t.Run(name, func(t *testing.T) {
			{
				t := t
				t.Parallel()
			}
		})
	}
}

type namedCase interface {
	Name() string
	Case() func(*testing.T)
}

type baseCase struct{}

func (baseCase) Case() func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

type promotedCase struct{ baseCase }

func (promotedCase) Name() string { return "promoted" }

func TestPromotedInterfaceBuilder(t *testing.T) {
	t.Parallel()
	var c namedCase = promotedCase{}
	t.Run("1", c.Case())
	t.Run("2", c.Case())
}

type caseHolder struct{ namedCase }

func TestStructEmbeddingInterfaceBuilder(t *testing.T) {
	t.Parallel()
	h := caseHolder{promotedCase{}}
	t.Run("1", h.Case())
	t.Run("2", h.Case())
}

type taggedCaser interface {
	Tagged() func(*testing.T)
	Tag() string
}

type taggedCase struct{}

func (taggedCase) Tagged() func(*testing.T) { return func(t *testing.T) { t.Parallel() } }
func (taggedCase) Tag() string              { return "tag" }

type unrelatedTagged[T any] struct{ v T }

func (u unrelatedTagged[T]) Tagged() T { return u.v }

type serialTaggedCase struct{}

func (serialTaggedCase) Tagged() func(*testing.T) { return func(t *testing.T) {} }
func (serialTaggedCase) Tag() string              { return "serial" }

func TestInterfaceBuilderOtherImplementers(t *testing.T) {
	t.Parallel()
	var c taggedCaser = taggedCase{}
	t.Run("1", c.Tagged())
	t.Run("2", c.Tagged())
}

func nestedClosureBuilder() func(*testing.T) {
	inner := func() func(*testing.T) { return func(t *testing.T) { t.Parallel() } }
	return inner()
}

func TestNestedClosureBuilder(t *testing.T) {
	t.Parallel()
	t.Run("1", nestedClosureBuilder())
	t.Run("2", nestedClosureBuilder())
}

func TestRangeWrapperRenamedRun(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a", "b"} { // want "Range statement for test TestRangeWrapperRenamedRun missing the call to method parallel in test Run"
		withDB(t, func(st *testing.T, _ *wrapperDB) {
			st.Run(name, func(t *testing.T) {})
		})
	}
}

func TestRangeFieldCallbackSerial(t *testing.T) {
	cases := []struct {
		name string
		run  func(*testing.T)
	}{{"env", func(t *testing.T) { t.Setenv("K", "V") }}}
	for _, tc := range cases {
		t.Run(tc.name, tc.run)
	}
}

func namedResultSetenvBuilder() (cb func(*testing.T)) {
	cb = func(t *testing.T) { t.Setenv("K", "V") }
	return
}

func TestNamedResultBuilderSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", namedResultSetenvBuilder())
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type envCaser interface {
	EnvCase() func(*testing.T)
	Label() string
}

type envBase struct{}

func (envBase) EnvCase() func(*testing.T) { return func(t *testing.T) { t.Setenv("K", "V") } }

type envDerived struct{ envBase }

func (envDerived) Label() string { return "derived" }

type serialEnvCase struct{}

func (serialEnvCase) EnvCase() func(*testing.T) { return func(t *testing.T) {} }
func (serialEnvCase) Label() string             { return "serial" }

func TestInheritedInterfaceBuilderSetenv(t *testing.T) {
	t.Parallel()
	var c envCaser = envDerived{}
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", c.EnvCase())
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type envSetup interface{ Setup(*testing.T) }

type envSetupImpl struct{}

func (envSetupImpl) Setup(t *testing.T) { t.Setenv("K", "V") }

func TestInterfaceHelperSetenv(t *testing.T) {
	t.Parallel()
	var s envSetup = envSetupImpl{}
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { s.Setup(lt) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestLocalFuncVarSetenv(t *testing.T) {
	t.Parallel()
	setup := func(x *testing.T) { x.Setenv("K", "V") }
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { setup(lt) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestLocalHelperVarSetenv(t *testing.T) {
	t.Parallel()
	setup := envLeafHelper
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { setup(lt) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func genericEnvSetup[T any](t *testing.T) { t.Setenv("K", "V") }

func TestGenericHelperCallSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { genericEnvSetup[int](lt) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestRangeAssignedCallbackSetenv(t *testing.T) {
	t.Parallel()
	cb := func(lt *testing.T) {}
	for _, cb = range []func(*testing.T){envLeafHelper} {
	}
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", cb)
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestParenRunMethod(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) { // want "Function TestParenRunMethod missing the call to method parallel in the test run"
		(st.Run)("leaf", func(t *testing.T) { t.Parallel() })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestSetenvMethodValue(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			setenv := lt.Setenv
			setenv("K", "V")
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type labeler interface{ Label() string }

var describe func(labeler)

func labeledCase(func(labeler)) func(*testing.T) { return func(t *testing.T) {} }

func TestNonTestCallbackArgBuilder(t *testing.T) {
	t.Parallel()
	t.Run("1", labeledCase(describe)) // want "Function TestNonTestCallbackArgBuilder missing the call to method parallel in the test run"
	t.Run("2", labeledCase(describe)) // want "Function TestNonTestCallbackArgBuilder missing the call to method parallel in the test run"
}

func TestTopLevelHelperSetenv(t *testing.T) {
	envLeafHelper(t)
}

func TestTopLevelRenamedLeafSetenv(t *testing.T) {
	t.Run("g", func(lt *testing.T) { lt.Setenv("K", "V") })
}

func useCallback(t *testing.T, f func(*testing.T)) { f(t) }

func makeEnv() func(*testing.T) { return envLeafHelper }

type envHolder struct{}

func (envHolder) setupEnv(t *testing.T) { t.Setenv("K", "V") }

func TestCallbackArgBuilderSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { useCallback(lt, makeEnv()) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestCallbackArgMethodValueSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { useCallback(lt, envHolder{}.setupEnv) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestBuilderLocalSetenv(t *testing.T) {
	t.Parallel()
	setup := makeEnv()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { setup(lt) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestAliasLocalSetenv(t *testing.T) {
	t.Parallel()
	setup := func(lt *testing.T) { lt.Setenv("K", "V") }
	alias := setup
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { alias(lt) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func runWith(t *testing.T, f func(*testing.T)) {
	f = envLeafHelper
	f(t)
}

func TestMutatedParamSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { runWith(lt, func(*testing.T) {}) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestEmbeddedWrapperParallelLeaf(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) { // want "Function TestEmbeddedWrapperParallelLeaf missing the call to method parallel in the test run"
		st.Run("leaf", func(lt *testing.T) {
			w := struct{ *testing.T }{lt}
			w.Parallel()
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type intEnv interface{ Setenv(int) }

func TestUnrelatedSetenvInterface(t *testing.T) {
	t.Parallel()
	var e intEnv
	t.Run("1", func(t *testing.T) { // want "Function TestUnrelatedSetenvInterface missing the call to method parallel in the test run"
		if e != nil {
			e.Setenv(1)
		}
	})
	t.Run("2", func(t *testing.T) {}) // want "Function TestUnrelatedSetenvInterface missing the call to method parallel in the test run"
}

type serialOnlyCaser interface{ SerialCase() func(*testing.T) }

type serialOnlyImpl struct{}

func (serialOnlyImpl) SerialCase() func(*testing.T) { return func(t *testing.T) {} }

type unrelatedCase[T any] struct{ v T }

func (u unrelatedCase[T]) SerialCase() string { return "" }

func TestInterfaceBuilderUnrelatedGeneric(t *testing.T) {
	t.Parallel()
	var c serialOnlyCaser = serialOnlyImpl{}
	t.Run("1", c.SerialCase()) // want "Function TestInterfaceBuilderUnrelatedGeneric missing the call to method parallel in the test run"
	t.Run("2", c.SerialCase()) // want "Function TestInterfaceBuilderUnrelatedGeneric missing the call to method parallel in the test run"
}

func TestMethodExprLeafParallel(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) { // want "Function TestMethodExprLeafParallel missing the call to method parallel in the test run"
		(*testing.T).Run(st, "leaf", func(lt *testing.T) { lt.Parallel() })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type envT struct{ t *testing.T }

func (e envT) setup() { e.t.Setenv("K", "V") }

func invoke(f func()) { f() }

func TestNoParamCallbackSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { invoke(envT{lt}.setup) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func runner(f func()) func(*testing.T) { return func(t *testing.T) { f() } }

func TestNoParamBuilderArgSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", runner(envT{st}.setup))
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type setupper interface{ Setup() }

type envSetupT struct{ t *testing.T }

func (e envSetupT) Setup() { e.t.Setenv("K", "V") }

func TestInterfaceReceiverSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			var h setupper = envSetupT{lt}
			h.Setup()
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func serialCase[T any](t *testing.T) {}

func TestGenericLocalCallback(t *testing.T) {
	t.Parallel()
	cb := serialCase[int]
	t.Run("a", cb) // want "Function TestGenericLocalCallback missing the call to method parallel in the test run"
	t.Run("b", cb) // want "Function TestGenericLocalCallback missing the call to method parallel in the test run"
}

type setter interface{ Setenv(string, string) }

func TestEmbeddedLocalInterfaceSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			w := struct{ setter }{lt}
			w.Setenv("K", "V")
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type triggerFunc func(v any)

func (f triggerFunc) trigger(v any) { f(v) }

func TestFuncReceiverForwarding(t *testing.T) { // want "Function TestFuncReceiverForwarding missing the call to method parallel"
	triggerFunc(func(any) {}).trigger(1)
}

func genericParallelBuilder[T interface{ Parallel() }]() func(T) {
	return func(t T) { t.Parallel() }
}

func TestGenericParallelBuilder(t *testing.T) {
	t.Parallel()
	t.Run("1", genericParallelBuilder[*testing.T]())
	t.Run("2", genericParallelBuilder[*testing.T]())
}

type wrongArgCaser interface{ WrongArg(int) func(*testing.T) }

type wrongArgImpl struct{}

func (wrongArgImpl) WrongArg(int) func(*testing.T) { return func(t *testing.T) {} }

type wrongArgGeneric[T any] struct{}

func (wrongArgGeneric[T]) WrongArg([]T) func(*testing.T) {
	return func(t *testing.T) { t.Parallel() }
}

func TestInterfaceBuilderWrongArgGeneric(t *testing.T) {
	t.Parallel()
	var c wrongArgCaser = wrongArgImpl{}
	t.Run("1", c.WrongArg(1)) // want "Function TestInterfaceBuilderWrongArgGeneric missing the call to method parallel in the test run"
	t.Run("2", c.WrongArg(2)) // want "Function TestInterfaceBuilderWrongArgGeneric missing the call to method parallel in the test run"
}

func TestLocalMethodValueSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			setup := (&envT{lt}).setup
			setup()
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type fieldRunCase struct{ run func(*testing.T) }

func TestMethodExprRunFieldCallback(t *testing.T) {
	t.Parallel()
	c := fieldRunCase{run: envLeafHelper}
	t.Run("g", func(st *testing.T) {
		(*testing.T).Run(st, "leaf", c.run)
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestIndexedCallbackArgSetenv(t *testing.T) {
	t.Parallel()
	cbs := []func(*testing.T){envLeafHelper}
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { useCallback(lt, cbs[0]) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func useEnv(e envT, f func(envT)) { f(e) }

func TestMethodExprCallbackArgSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { useEnv(envT{lt}, envT.setup) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type lookalikeEnv struct{}

func (lookalikeEnv) Setenv(string, string) {}

func TestRangeLookalikeSetenvClosure(t *testing.T) {
	t.Parallel()
	for _, tc := range []string{"a"} { // want "Range statement for test TestRangeLookalikeSetenvClosure missing the call to method parallel in test Run"
		t.Run(tc, func(t *testing.T) {
			func(t lookalikeEnv) { t.Setenv("K", "V") }(lookalikeEnv{})
		})
	}
}

func TestRangeLocalCallbackCapturesLoopVar(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} { // want "Range statement for test TestRangeLocalCallbackCapturesLoopVar does not reinitialise the variable tc"
		f := func(t *testing.T) {
			t.Parallel()
			_ = tc
		}
		t.Run("x", f)
	}
}

type fwdBuilder interface{ FwdCase() func(*testing.T) }

type fwdSerial struct{}

func (fwdSerial) FwdCase() func(*testing.T) { return func(t *testing.T) {} }

type Forward[T any] struct{ fwdBuilder }

func TestGenericForwardBuilder(t *testing.T) {
	t.Parallel()
	var b fwdBuilder = fwdSerial{}
	t.Run("1", b.FwdCase())
	t.Run("2", b.FwdCase())
}

type structSetup interface {
	StructSetup(struct{ Value int }, *testing.T)
}

type structSetupNoop struct{}

func (structSetupNoop) StructSetup(struct{ Value int }, *testing.T) {}

type structSetupEnv[T any] struct{}

func (structSetupEnv[T]) StructSetup(_ struct{ Value T }, t *testing.T) { t.Setenv("K", "V") }

func TestGenericStructParamSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			var s structSetup = structSetupNoop{}
			s.StructSetup(struct{ Value int }{}, lt)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type fwdSetup interface{ FwdSetup(*testing.T) }

type fwdSetupNoop struct{}

func (fwdSetupNoop) FwdSetup(*testing.T) {}

type ForwardSetup[T any] struct{ fwdSetup }

func TestIncompleteInterfaceHelper(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			var s fwdSetup = fwdSetupNoop{}
			s.FwdSetup(lt)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func testArgs(t *testing.T) (*testing.T, string) { return t, "" }

func envTupleHelper(t *testing.T, _ string) { t.Setenv("K", "V") }

func TestTupleArgReassignedCallback(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			cb := func(*testing.T, string) {}
			cb = envTupleHelper
			cb(testArgs(lt))
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestInterfaceMethodValueLocalSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			var h setupper = envSetupT{lt}
			setup := h.Setup
			setup()
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type intBuilder interface{ IntBuild(int) func(*testing.T) }

type intBuilderImpl struct{}

func (intBuilderImpl) IntBuild(int) func(*testing.T) { return func(t *testing.T) {} }

type stringBuilder[T ~string] struct{}

func (stringBuilder[T]) IntBuild(T) func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

func TestGenericConstraintMismatch(t *testing.T) {
	t.Parallel()
	var b intBuilder = intBuilderImpl{}
	t.Run("1", b.IntBuild(1)) // want "Function TestGenericConstraintMismatch missing the call to method parallel in the test run"
	t.Run("2", b.IntBuild(2)) // want "Function TestGenericConstraintMismatch missing the call to method parallel in the test run"
}

type pairBuilder interface {
	Pair(int, string) func(*testing.T)
}

type pairImpl struct{}

func (pairImpl) Pair(int, string) func(*testing.T) { return func(t *testing.T) {} }

type samePair[T any] struct{}

func (samePair[T]) Pair(T, T) func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

func TestGenericInconsistentSubstitution(t *testing.T) {
	t.Parallel()
	var b pairBuilder = pairImpl{}
	t.Run("1", b.Pair(1, "")) // want "Function TestGenericInconsistentSubstitution missing the call to method parallel in the test run"
	t.Run("2", b.Pair(2, "")) // want "Function TestGenericInconsistentSubstitution missing the call to method parallel in the test run"
}

func TestRangeLocalCallbackNestedParallel(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a"} { // want "Range statement for test TestRangeLocalCallbackNestedParallel missing the call to method parallel in test Run"
		cb := func(st *testing.T) {
			st.Run("leaf", func(t *testing.T) { t.Parallel() })
		}
		t.Run(name, cb)
	}
}

type strBuilder interface{ StrBuild(int) func(*testing.T) }

type strBuilderImpl struct{}

func (strBuilderImpl) StrBuild(int) func(*testing.T) { return func(t *testing.T) {} }

type stringerBuilder[S interface{ String() string }] struct{}

func (stringerBuilder[S]) StrBuild(S) func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

func TestGenericConstraintTypeParamSpelling(t *testing.T) {
	t.Parallel()
	var b strBuilder = strBuilderImpl{}
	t.Run("1", b.StrBuild(1)) // want "Function TestGenericConstraintTypeParamSpelling missing the call to method parallel in the test run"
	t.Run("2", b.StrBuild(2)) // want "Function TestGenericConstraintTypeParamSpelling missing the call to method parallel in the test run"
}

type ifaceParamSetup interface {
	IfaceSetup(interface{ Value() int }, *testing.T)
}

type ifaceNoop struct{}

func (ifaceNoop) IfaceSetup(interface{ Value() int }, *testing.T) {}

type ifaceEnv[T any] struct{}

func (ifaceEnv[T]) IfaceSetup(_ interface{ Value() T }, t *testing.T) { t.Setenv("K", "V") }

func TestGenericInterfaceParamSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			var s ifaceParamSetup = ifaceNoop{}
			s.IfaceSetup(nil, lt)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestInterfaceMethodValueAliasSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			var h setupper = envSetupT{lt}
			setup := h.Setup
			alias := setup
			alias()
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestPromotedInterfaceMethodValueSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			h := struct{ setupper }{envSetupT{lt}}
			setup := h.Setup
			setup()
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type wrappedSetter struct{ setter }

func TestWrappedLocalInterfaceArg(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			cb := func(wrappedSetter) {}
			cb = envWrappedHelper
			cb(wrappedSetter{lt})
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func envWrappedHelper(w wrappedSetter) { w.Setenv("K", "V") }

type caseRunner interface{ RunCase(*testing.T) }

type serialCaseRunner struct{}

func (serialCaseRunner) RunCase(*testing.T) {}

func TestInterfaceMethodValueRunCallback(t *testing.T) {
	t.Parallel()
	var r caseRunner = serialCaseRunner{}
	cb := r.RunCase
	t.Run("a", cb) // want "Function TestInterfaceMethodValueRunCallback missing the call to method parallel in the test run"
	t.Run("b", cb) // want "Function TestInterfaceMethodValueRunCallback missing the call to method parallel in the test run"
}

func makeIntCase(int) func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

func TestRangeBuilderValueArgNoCapture(t *testing.T) {
	t.Parallel()
	for _, tc := range []int{1, 2} {
		t.Run("x", makeIntCase(tc))
	}
}

type baseSetup[T any] struct{}

func (baseSetup[T]) BaseSetup(T) {}

type baseSetupper interface{ BaseSetup(int) }

func localGenericPromotion[A, B any]() {
	type local[X any] struct{ baseSetup[B] }
	_ = local[A]{}
}

func TestLocalGenericPromotionNoCrash(t *testing.T) {
	t.Parallel()
	var s baseSetupper = baseSetup[int]{}
	t.Run("1", func(t *testing.T) { s.BaseSetup(1) }) // want "Function TestLocalGenericPromotionNoCrash missing the call to method parallel in the test run"
	t.Run("2", func(t *testing.T) { s.BaseSetup(2) }) // want "Function TestLocalGenericPromotionNoCrash missing the call to method parallel in the test run"
}

type depBuilder interface {
	DepBuild(int, []string) func(*testing.T)
}

type depImpl struct{}

func (depImpl) DepBuild(int, []string) func(*testing.T) { return func(t *testing.T) {} }

type depGeneric[T any, S ~[]T] struct{}

func (depGeneric[T, S]) DepBuild(T, S) func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

func TestGenericDependentConstraint(t *testing.T) {
	t.Parallel()
	var b depBuilder = depImpl{}
	t.Run("1", b.DepBuild(1, nil)) // want "Function TestGenericDependentConstraint missing the call to method parallel in the test run"
	t.Run("2", b.DepBuild(2, nil)) // want "Function TestGenericDependentConstraint missing the call to method parallel in the test run"
}

type valueOf[T any] interface{ Value() T }

type embedParamSetup interface {
	EmbedSetup(interface{ Value() int }, *testing.T)
}

type embedNoop struct{}

func (embedNoop) EmbedSetup(interface{ Value() int }, *testing.T) {}

type embedEnv[T any] struct{}

func (embedEnv[T]) EmbedSetup(_ interface{ valueOf[T] }, t *testing.T) { t.Setenv("K", "V") }

func TestGenericEmbeddedInterfaceParamSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			var s embedParamSetup = embedNoop{}
			s.EmbedSetup(nil, lt)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type closerSetup interface{ io.Closer }

type envCloser struct{ t *testing.T }

func (c envCloser) Close() error {
	c.t.Setenv("K", "V")
	return nil
}

func TestLocalInterfaceImportedMethodSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			var s closerSetup = envCloser{lt}
			_ = s.Close()
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func makePtrCase(p *string) func(*testing.T) {
	return func(t *testing.T) {
		t.Parallel()
		_ = *p
	}
}

func TestRangeBuilderAddressArg(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} { // want "Range statement for test TestRangeBuilderAddressArg does not reinitialise the variable tc"
		t.Run("x", makePtrCase(&tc))
	}
}

func passCase(f func(*testing.T)) func(*testing.T) { return f }

func TestRangeBuilderLocalClosureArg(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} { // want "Range statement for test TestRangeBuilderLocalClosureArg does not reinitialise the variable tc"
		f := func(t *testing.T) {
			t.Parallel()
			_ = tc
		}
		t.Run("x", passCase(f))
	}
}

func makeHandler() func(any) { return func(any) {} }

func dispatch(v any, h func(any)) { h(v) }

func TestAnyCallbackNotTest(t *testing.T) {
	t.Parallel()
	t.Run("1", func(t *testing.T) { // want "Function TestAnyCallbackNotTest missing the call to method parallel in the test run"
		h := makeHandler()
		dispatch(42, h)
	})
	t.Run("2", func(t *testing.T) {}) // want "Function TestAnyCallbackNotTest missing the call to method parallel in the test run"
}

type baseBuild[T any] struct{}

func (baseBuild[T]) OuterBuild(T) func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

type outerBuild[T ~string] struct{ baseBuild[T] }

func (outerBuild[T]) OuterTag() {}

type outerBuilder interface {
	OuterBuild(int) func(*testing.T)
	OuterTag()
}

type outerSerial struct{}

func (outerSerial) OuterBuild(int) func(*testing.T) { return func(t *testing.T) {} }
func (outerSerial) OuterTag()                       {}

func TestGenericPromotedConstraintMismatch(t *testing.T) {
	t.Parallel()
	var b outerBuilder = outerSerial{}
	t.Run("1", b.OuterBuild(1)) // want "Function TestGenericPromotedConstraintMismatch missing the call to method parallel in the test run"
	t.Run("2", b.OuterBuild(2)) // want "Function TestGenericPromotedConstraintMismatch missing the call to method parallel in the test run"
}

type unusedDepBuilder interface {
	UnusedDep(int, []string) func(*testing.T)
}

type unusedDepImpl struct{}

func (unusedDepImpl) UnusedDep(int, []string) func(*testing.T) { return func(t *testing.T) {} }

type unusedDepGeneric[T any, S ~[]T, U any] struct{}

func (unusedDepGeneric[T, S, U]) UnusedDep(T, S) func(*testing.T) {
	return func(t *testing.T) { t.Parallel() }
}

func TestGenericPartialDependentConstraint(t *testing.T) {
	t.Parallel()
	var b unusedDepBuilder = unusedDepImpl{}
	t.Run("1", b.UnusedDep(1, nil)) // want "Function TestGenericPartialDependentConstraint missing the call to method parallel in the test run"
	t.Run("2", b.UnusedDep(2, nil)) // want "Function TestGenericPartialDependentConstraint missing the call to method parallel in the test run"
}

func TestDerefAndFieldParallel(t *testing.T) {
	t.Parallel()
	t.Run("1", func(lt *testing.T) { (*lt).Parallel() })
	t.Run("2", func(lt *testing.T) {
		w := struct{ T *testing.T }{lt}
		w.T.Parallel()
	})
}

type localCloser interface{ io.Closer }

type closerHolder struct{ localCloser }

func TestEmbeddedLocalCloserSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			w := closerHolder{envCloser{lt}}
			_ = w.Close()
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type step func(*testing.T)

func (s step) Run(t *testing.T) { s(t) }

func TestFuncReceiverValueSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			var f step = envLeafHelper
			f.Run(lt)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func makeSliceCase(s []string) func(*testing.T) {
	return func(t *testing.T) {
		t.Parallel()
		_ = s
	}
}

func TestRangeBuilderArraySlice(t *testing.T) {
	t.Parallel()
	var tc [1]string
	for _, tc = range [][1]string{{"a"}, {"b"}} { // want "Range statement for test TestRangeBuilderArraySlice does not reinitialise the variable tc"
		t.Run("x", makeSliceCase(tc[:]))
	}
}

type ptrChecker struct{ name string }

func (c *ptrChecker) check(t *testing.T) {
	t.Parallel()
	_ = c.name
}

func TestRangePointerMethodValue(t *testing.T) {
	t.Parallel()
	var tc ptrChecker
	for _, tc = range []ptrChecker{{"a"}, {"b"}} { // want "Range statement for test TestRangePointerMethodValue does not reinitialise the variable tc"
		t.Run("x", passCase(tc.check))
	}
}

type tbSetupper interface {
	testing.TB
	SetupEnv(int)
}

type tbGenSetup[T any] struct{ testing.TB }

func (g tbGenSetup[T]) SetupEnv(T) { g.Setenv("A", "1") }

type tbPlainSetup struct{ testing.TB }

func (tbPlainSetup) SetupEnv(int) {}

func TestGenericTBImplementationSetenv(t *testing.T) {
	var s tbSetupper = tbPlainSetup{t}
	s.SetupEnv(1)
}

type linkR[T any] interface {
	Next() interface{ linkR[T] }
	Value() T
}

type linkNode[T any] struct{}

func (linkNode[T]) Next() interface{ linkR[T] } { return nil }
func (linkNode[T]) Value() T {
	var v T
	return v
}
func (linkNode[T]) MakeLink() func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

type linkMaker interface {
	Next() interface{ linkR[int] }
	Value() int
	MakeLink() func(*testing.T)
}

func TestRecursiveGenericInterface(t *testing.T) {
	t.Parallel()
	var m linkMaker = linkNode[int]{}
	t.Run("1", m.MakeLink())
	t.Run("2", m.MakeLink())
}

func cbArgs(t *testing.T) (*testing.T, func(*testing.T)) { return t, envLeafHelper }

func runWithCb(t *testing.T, f func(*testing.T)) { f(t) }

func wrapWith(_ *testing.T, f func(*testing.T)) func(*testing.T) {
	return func(lt *testing.T) { f(lt) }
}

func TestTupleCallbackArgSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { runWithCb(cbArgs(lt)) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestTupleBuilderArgSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", wrapWith(cbArgs(st)))
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func envVariadic(ts ...*testing.T) { ts[0].Setenv("K", "V") }

func pickVariadic() func(...*testing.T) { return envVariadic }

func runVariadic(f func(...*testing.T), t *testing.T) { f(t) }

func TestVariadicSpreadSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			cb := pickVariadic()
			cb([]*testing.T{lt}...)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestVariadicCallbackArgSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			cb := pickVariadic()
			runVariadic(cb, lt)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestFuncReceiverMethodValueSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			var f step = envLeafHelper
			cb := f.Run
			cb(lt)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestFuncReceiverMethodValueArgSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			var f step = envLeafHelper
			runWithCb(lt, f.Run)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func (s step) Build() func(*testing.T) { return func(t *testing.T) { s(t) } }

func TestFuncReceiverBuilderSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		var f step = envLeafHelper
		st.Run("leaf", f.Build())
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type setupperG[A any] interface{ SetupG(A, *testing.T) }

type envIntSetup struct{}

func (envIntSetup) SetupG(_ int, t *testing.T) { t.Setenv("K", "V") }

type noopSetup[A any] struct{}

func (noopSetup[A]) SetupG(A, *testing.T) {}

func runSetupG[A any](s setupperG[A], a A, t *testing.T) { s.SetupG(a, t) }

func TestGenericInterfaceHelperSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { runSetupG[int](envIntSetup{}, 1, lt) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type baseMakerB interface{ MakeB() func(*testing.T) }

type fullMakerB interface {
	baseMakerB
	ExtraB()
}

type baseOnlyParallel struct{}

func (baseOnlyParallel) MakeB() func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

type fullSerial struct{}

func (fullSerial) MakeB() func(*testing.T) { return func(t *testing.T) {} }
func (fullSerial) ExtraB()                 {}

func TestPromotedFullInterfaceBuilder(t *testing.T) {
	t.Parallel()
	h := struct{ fullMakerB }{fullSerial{}}
	t.Run("1", h.MakeB()) // want "Function TestPromotedFullInterfaceBuilder missing the call to method parallel in the test run"
	t.Run("2", h.MakeB()) // want "Function TestPromotedFullInterfaceBuilder missing the call to method parallel in the test run"
}

type hiddenBuilder interface {
	BuildH(hidden.Value) func(*testing.T)
}

type hiddenGeneric[T any] struct{}

func (hiddenGeneric[T]) BuildH(struct{ hidden T }) func(*testing.T) {
	return func(t *testing.T) { t.Parallel() }
}

type hiddenSerial struct{}

func (hiddenSerial) BuildH(hidden.Value) func(*testing.T) { return func(t *testing.T) {} }

func TestForeignUnexportedFieldBuilder(t *testing.T) {
	t.Parallel()
	var b hiddenBuilder = hiddenSerial{}
	t.Run("1", b.BuildH(hidden.Value{})) // want "Function TestForeignUnexportedFieldBuilder missing the call to method parallel in the test run"
	t.Run("2", b.BuildH(hidden.Value{})) // want "Function TestForeignUnexportedFieldBuilder missing the call to method parallel in the test run"
}

type baseF[T any] struct{}

func (baseF[T]) BuildF(T) func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

type extraF struct{}

func (extraF) ExtraF() {}

type buildFer interface {
	BuildF(int) func(*testing.T)
	ExtraF()
}

type serialF struct{}

func (serialF) BuildF(int) func(*testing.T) { return func(t *testing.T) {} }
func (serialF) ExtraF()                     {}

func defineF[B ~string]() {
	type localF struct {
		baseF[B]
		extraF
	}
	_ = localF{}
}

func TestForeignTypeParamBuilder(t *testing.T) {
	t.Parallel()
	var b buildFer = serialF{}
	t.Run("1", b.BuildF(1)) // want "Function TestForeignTypeParamBuilder missing the call to method parallel in the test run"
	t.Run("2", b.BuildF(2)) // want "Function TestForeignTypeParamBuilder missing the call to method parallel in the test run"
}

func TestRangeEagerReadNoCapture(t *testing.T) {
	t.Parallel()
	var tc int
	for _, tc = range []int{1, 2} {
		read := func() int { return tc }
		t.Run("x", makeIntCase(read()))
	}
}

type valCase struct{ n int }

func (c *valCase) Value() int { return c.n }

func (c *valCase) check(t *testing.T) {
	t.Parallel()
	_ = c.n
}

func TestRangeEagerPointerCallNoCapture(t *testing.T) {
	t.Parallel()
	var tc valCase
	for _, tc = range []valCase{{1}, {2}} {
		t.Run("x", makeIntCase(tc.Value()))
	}
}

func TestRangeLocalPointerMethodValue(t *testing.T) {
	t.Parallel()
	var tc valCase
	for _, tc = range []valCase{{1}, {2}} { // want "Range statement for test TestRangeLocalPointerMethodValue does not reinitialise the variable tc"
		cb := tc.check
		t.Run("x", cb)
	}
}

type cfgCase struct{ name string }

func makeCfgCase(c *cfgCase) func(*testing.T) {
	return func(t *testing.T) {
		t.Parallel()
		_ = c
	}
}

func TestRangeAddressedElementNoCapture(t *testing.T) {
	t.Parallel()
	tests := []cfgCase{{"a"}, {"b"}}
	var i int
	for i = range tests {
		t.Run("x", makeCfgCase(&tests[i]))
	}
}

func TestRangeAddressedLiteralNoCapture(t *testing.T) {
	t.Parallel()
	var tc cfgCase
	for _, tc = range []cfgCase{{"a"}, {"b"}} {
		t.Run("y", makeCfgCase(&cfgCase{name: tc.name}))
	}
}

func TestWrappedSubtestParallelOnly(t *testing.T) { // want "Function TestWrappedSubtestParallelOnly missing the call to method parallel"
	t.Run("sub", wrapCase(func(t *testing.T) { t.Parallel() }))
}

func TestLocalGroupCallbackNestedRuns(t *testing.T) {
	t.Parallel()
	cb := func(st *testing.T) {
		st.Run("leaf", func(t *testing.T) { t.Parallel() })
	}
	t.Run("group", cb) // want "Function TestLocalGroupCallbackNestedRuns missing the call to method parallel in the test run"
}

func TestRangeNestedLocalCallbackRuns(t *testing.T) {
	t.Parallel()
	group := func(st *testing.T) {
		st.Run("leaf", func(t *testing.T) { t.Parallel() })
	}
	for _, name := range []string{"a", "b"} {
		t.Run(name, func(st *testing.T) {
			st.Parallel()
			st.Run("group", group) // want "Function TestRangeNestedLocalCallbackRuns missing the call to method parallel in the test run"
		})
	}
}

type envSetupR struct{ t *testing.T }

func (e envSetupR) setup() { e.t.Setenv("K", "V") }

func setupFor(t *testing.T) func() { return envSetupR{t}.setup }

func TestReturnedMethodValueSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) { invoke(setupFor(lt)) })
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestLocalLeafCallbackNotCreditedToGroup(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) { // want "Function TestLocalLeafCallbackNotCreditedToGroup missing the call to method parallel in the test run"
		leaf := func(t *testing.T) { t.Parallel() }
		st.Run("leaf", leaf)
	})
}

func pickTest() func(*testing.T) { return envLeafHelper }

func TestAssertedCallbackSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			cbs := []any{pickTest()}
			cbs[0].(func(*testing.T))(lt)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestDereferencedCallbackSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			p := new(func(*testing.T))
			*p = pickTest()
			(*p)(lt)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestRangeArrayLenNoCapture(t *testing.T) {
	t.Parallel()
	var tc [2]int
	for _, tc = range [][2]int{{1, 2}, {3, 4}} {
		t.Run("x", makeIntCase(len(tc[:])))
	}
}

func TestRangeBlankKeyPreCopied(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} {
		name := tc
		f := func(t *testing.T) {
			t.Parallel()
			_ = name
		}
		t.Run("x", f)
	}
}

func recurseCase(n int, f func(*testing.T)) func(*testing.T) {
	if n == 0 {
		return f
	}
	return recurseCase(n-1, f)
}

func recurseStep(s step) step { return recurseStep(s) }

func buildRecurseStep(s step) func(*testing.T) { return recurseStep(s).Run }

func TestRecursiveBuilder(t *testing.T) {
	t.Parallel()
	t.Run("1", recurseCase(2, func(t *testing.T) { t.Parallel() }))
	t.Run("2", recurseCase(2, func(t *testing.T) { t.Parallel() }))
	t.Run("3", buildRecurseStep(func(t *testing.T) { t.Parallel() }))
}

func innerSerial() func(*testing.T) { return func(t *testing.T) {} }

func outerDelegate() func(*testing.T) { return innerSerial() }

func TestDelegatingBuilderSerial(t *testing.T) {
	t.Parallel()
	t.Run("1", outerDelegate()) // want "Function TestDelegatingBuilderSerial missing the call to method parallel in the test run"
	t.Run("2", outerDelegate()) // want "Function TestDelegatingBuilderSerial missing the call to method parallel in the test run"
}

type serialBuilderI interface{ BuildI() func(*testing.T) }

type serialBuilderImpl struct{}

func (serialBuilderImpl) BuildI() func(*testing.T) { return func(t *testing.T) {} }

func TestInterfaceMethodValueBuilder(t *testing.T) {
	t.Parallel()
	var b serialBuilderI = serialBuilderImpl{}
	build := b.BuildI
	t.Run("1", build()) // want "Function TestInterfaceMethodValueBuilder missing the call to method parallel in the test run"
	t.Run("2", build()) // want "Function TestInterfaceMethodValueBuilder missing the call to method parallel in the test run"
}

type stepRunner interface{ RunStep(*testing.T) }

func (s step) RunStep(t *testing.T) { s(t) }

func TestFuncTypeInterfaceImplSetenv(t *testing.T) {
	t.Parallel()
	var r stepRunner = step(envLeafHelper)
	cb := r.RunStep
	t.Run("leaf", cb)
	t.Run("other", func(t *testing.T) { t.Parallel() })
}

type depSetup interface{ DepSetup([]int, *testing.T) }

type depGen[T any, S ~[]T] struct{}

func (depGen[T, S]) DepSetup(_ S, t *testing.T) { t.Setenv("K", "V") }

type depNoop struct{}

func (depNoop) DepSetup([]int, *testing.T) {}

func TestGenericGuessedParamSetenv(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			var s depSetup = depNoop{}
			s.DepSetup(nil, lt)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestRunAliasLeafNotCredited(t *testing.T) { // want "Function TestRunAliasLeafNotCredited missing the call to method parallel"
	run := t.Run
	run("leaf", func(st *testing.T) { st.Parallel() })
}

type callbackS func(*testing.T)

func (f *callbackS) Set(next callbackS) { *f = next }

func serialCb(*testing.T) {}

func TestPointerMethodMutatesCallback(t *testing.T) {
	t.Parallel()
	var cb callbackS = serialCb
	cb.Set(envLeafHelper)
	t.Run("a", cb)
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

func TestConvertedSerialCallback(t *testing.T) {
	t.Parallel()
	t.Run("1", step(func(t *testing.T) {})) // want "Function TestConvertedSerialCallback missing the call to method parallel in the test run"
	t.Run("2", step(func(t *testing.T) {})) // want "Function TestConvertedSerialCallback missing the call to method parallel in the test run"
}

type extraRunner interface {
	RunStep(*testing.T)
	ExtraStep()
}

type wrappedStep struct{ step }

func (wrappedStep) ExtraStep() {}

func TestPromotedFuncTypeMethodSetenv(t *testing.T) {
	t.Parallel()
	var r extraRunner = wrappedStep{envLeafHelper}
	cb := r.RunStep
	t.Run("leaf", cb)
	t.Run("other", func(t *testing.T) { t.Parallel() })
}

func TestMethodExprRunAliasNotCredited(t *testing.T) { // want "Function TestMethodExprRunAliasNotCredited missing the call to method parallel"
	run := (*testing.T).Run
	run(t, "leaf", func(st *testing.T) { st.Parallel() })
}

func TestLocalBuilderLeafNotCreditedToGroup(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) { // want "Function TestLocalBuilderLeafNotCreditedToGroup missing the call to method parallel in the test run"
		build := func() func(*testing.T) { return func(lt *testing.T) { lt.Parallel() } }
		st.Run("leaf", build())
	})
}

func eagerHook(before func()) func(*testing.T) {
	before()
	return func(*testing.T) {}
}

func TestEagerBuilderHookParallel(t *testing.T) {
	t.Run("child", eagerHook(func() { t.Parallel() }))
}

type fieldCase struct{ run func(*testing.T) }

func TestRunAliasFieldCallbackBlocks(t *testing.T) {
	c := fieldCase{run: envLeafHelper}
	run := t.Run
	run("leaf", c.run)
}

type action func()

func (a action) Do() { a() }

func TestSavedFuncReceiverMethodValueSetenv(t *testing.T) {
	t.Parallel()
	var current *testing.T
	var f action = func() { current.Setenv("K", "V") }
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			current = lt
			cb := f.Do
			cb()
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestLiteralParamInNestedRun(t *testing.T) {
	t.Parallel()
	func(cb func(*testing.T)) {
		t.Run("env", func(st *testing.T) { cb(st) })
		t.Run("other", func(st *testing.T) { st.Parallel() })
	}(envLeafHelper)
}

var trustedCheck = func(*testing.T, error) {}

func TestTrustedLocalAlias(t *testing.T) { // want "Function TestTrustedLocalAlias missing the call to method parallel"
	check := trustedCheck
	check(t, nil)
}

func readInt(p *int) int { return *p }

func evalInt(f func() int) int { return f() }

func TestRangeEagerArgsNoCapture(t *testing.T) {
	t.Parallel()
	var tc int
	for _, tc = range []int{1, 2} {
		read := func() int { return tc }
		t.Run("x", makeIntCase(readInt(&tc)))
		t.Run("y", makeIntCase(evalInt(read)))
	}
}

func allPairs[K comparable, V any](m map[K]V) func(func(K, V) bool) {
	return func(yield func(K, V) bool) {
		for k, v := range m {
			if !yield(k, v) {
				return
			}
		}
	}
}

func TestGenericIteratorYield(t *testing.T) { // want "Function TestGenericIteratorYield missing the call to method parallel"
	for k, v := range allPairs(map[string]int{"a": 1}) {
		if v == 0 {
			t.Errorf("%s", k)
		}
	}
}

func cleanRunner(t *testing.T) func(string, func(*testing.T)) {
	return func(name string, fn func(*testing.T)) {
		t.Run(name, func(t *testing.T) {
			fn(t)
		})
	}
}

func TestReturnedRunnerParam(t *testing.T) { // want "Function TestReturnedRunnerParam missing the call to method parallel"
	run := cleanRunner(t)
	run("a", func(t *testing.T) { t.Log() })
}

func TestRunAliasSerialSubtests(t *testing.T) {
	t.Parallel()
	run := t.Run
	run("a", func(t *testing.T) {}) // want "Function TestRunAliasSerialSubtests missing the call to method parallel in the test run"
	run("b", func(t *testing.T) {}) // want "Function TestRunAliasSerialSubtests missing the call to method parallel in the test run"
}

func TestRunAliasRangeCapture(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} { // want "Range statement for test TestRunAliasRangeCapture does not reinitialise the variable tc"
		run := t.Run
		run("x", func(t *testing.T) {
			t.Parallel()
			_ = tc
		})
	}
}

type envStep interface {
	Step(*testing.T)
	ExtraPart()
}

type plainStep struct{}

func (plainStep) Step(*testing.T) {}
func (plainStep) ExtraPart()      {}

type setenvPart[T interface{ Setenv(string, string) }] struct{}

func (setenvPart[T]) Step(t T) { t.Setenv("K", "V") }

type extraPart struct{}

func (extraPart) ExtraPart() {}

func defineStep[T interface{ Setenv(string, string) }]() any {
	type localStep struct {
		setenvPart[T]
		extraPart
	}
	return localStep{}
}

func TestLocalGenericStepSetenv(t *testing.T) {
	s := defineStep[*testing.T]().(envStep)
	s.Step(t)
}

func TestNestedLocalBuilderLeafNotCredited(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) { // want "Function TestNestedLocalBuilderLeafNotCredited missing the call to method parallel in the test run"
		inner := func() func(*testing.T) { return func(lt *testing.T) { lt.Parallel() } }
		outer := func() func(*testing.T) { return inner() }
		st.Run("leaf", outer())
	})
}

func TestSavedFuncReceiverMethodValuePassed(t *testing.T) {
	t.Parallel()
	var current *testing.T
	var f action = func() { current.Setenv("K", "V") }
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			current = lt
			cb := f.Do
			invoke(cb)
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

type quietT struct{ *testing.T }

func (quietT) Setenv(string, string) {}
func (quietT) Chdir(string)          {}

func quietNoop(quietT) {}

func quietRealEnv(w quietT) { w.T.Setenv("K", "V") }

func TestOverridingWrapperReassignedCallback(t *testing.T) {
	cb := quietNoop
	cb = quietRealEnv
	cb(quietT{t})
}

func makeUnsafeCase(p unsafe.Pointer) func(*testing.T) {
	return func(t *testing.T) {
		t.Parallel()
		_ = *(*string)(p)
	}
}

func TestRangeUnsafePointerCapture(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} { // want "Range statement for test TestRangeUnsafePointerCapture does not reinitialise the variable tc"
		t.Run("x", makeUnsafeCase(unsafe.Pointer(&tc)))
	}
}

func TestNestedConvertedCallbackOnce(t *testing.T) {
	t.Parallel()
	t.Run("group", step(func(st *testing.T) {
		st.Parallel()
		st.Run("a", func(*testing.T) {}) // want "Function TestNestedConvertedCallbackOnce missing the call to method parallel in the test run"
		st.Run("b", func(*testing.T) {}) // want "Function TestNestedConvertedCallbackOnce missing the call to method parallel in the test run"
	}))
}

func ignoreCase(func(*testing.T)) (cb func(*testing.T)) {
	cb = func(t *testing.T) { t.Parallel() }
	return
}

func TestRangeUnresolvedBuilderNoCapture(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} {
		t.Run("x", ignoreCase(func(t *testing.T) {
			t.Parallel()
			_ = tc
		}))
	}
}

type checkHolder struct{ check func(*testing.T) }

func TestFieldAliasTrusted(t *testing.T) { // want "Function TestFieldAliasTrusted missing the call to method parallel"
	h := checkHolder{check: func(*testing.T) {}}
	check := h.check
	check(t)
}

func TestForeignMethodAliasTrusted(t *testing.T) { // want "Function TestForeignMethodAliasTrusted missing the call to method parallel"
	var r hidden.Runner
	check := r.Check
	check(t)
}

func TestConvertedLocalCallback(t *testing.T) {
	t.Parallel()
	cb := step(func(*testing.T) {})
	t.Run("a", cb) // want "Function TestConvertedLocalCallback missing the call to method parallel in the test run"
	t.Run("b", cb) // want "Function TestConvertedLocalCallback missing the call to method parallel in the test run"
}

func serialDeepLeaf(*testing.T) {}

func TestDeepIdentityBuilders(t *testing.T) {
	t.Parallel()
	t.Run("a", passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(serialDeepLeaf))))))))))))))))))))))))) // want "Function TestDeepIdentityBuilders missing the call to method parallel in the test run"
	t.Run("b", passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(passCase(serialDeepLeaf))))))))))))))))))))))))) // want "Function TestDeepIdentityBuilders missing the call to method parallel in the test run"
}

type incompleteRunner interface{ RunIncomplete(*testing.T) }

type parallelIncomplete struct{}

func (parallelIncomplete) RunIncomplete(t *testing.T) { t.Parallel() }

type funcIncomplete func(*testing.T)

func (f funcIncomplete) RunIncomplete(t *testing.T) { f(t) }

func TestRangeIncompleteInterfaceNoCredit(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} {
		var r incompleteRunner = parallelIncomplete{}
		cb := r.RunIncomplete
		t.Run("x", cb)
		t.Run("y", func(t *testing.T) { _ = tc })
	}
}

func TestNestedPassCaseSerial(t *testing.T) {
	t.Parallel()
	t.Run("a", passCase(passCase(serialDeepLeaf))) // want "Function TestNestedPassCaseSerial missing the call to method parallel in the test run"
	t.Run("b", passCase(passCase(serialDeepLeaf))) // want "Function TestNestedPassCaseSerial missing the call to method parallel in the test run"
}

func eagerTestHook(t *testing.T, hook func(*testing.T)) func(*testing.T) {
	hook(t)
	return func(*testing.T) {}
}

func TestEagerTestHookParallel(t *testing.T) {
	t.Run("child", eagerTestHook(t, func(x *testing.T) { x.Parallel() }))
}

type envStepB interface {
	StepB(*testing.T)
	ExtraB()
}

type plainStepB struct{}

func (plainStepB) StepB(*testing.T) {}
func (plainStepB) ExtraB()          {}

type setenvPartB[T interface{ Setenv(string, string) }] struct{}

func (setenvPartB[T]) StepB(t T) { t.Setenv("K", "V") }

type extraPartB struct{}

func (extraPartB) ExtraB() {}

func defineMiddleStep[T interface{ Setenv(string, string) }]() any {
	type middle struct{ setenvPartB[T] }
	type localMiddleStep struct {
		middle
		extraPartB
	}
	return localMiddleStep{}
}

func TestLocalGenericMiddleStepSetenv(t *testing.T) {
	s := defineMiddleStep[*testing.T]().(envStepB)
	s.StepB(t)
}

type runMethod func(string, func(*testing.T)) bool

func TestConvertedRunMethodValue(t *testing.T) { // want "Function TestConvertedRunMethodValue missing the call to method parallel"
	runMethod(t.Run)("leaf", func(st *testing.T) { st.Parallel() })
}

func TestConvertedRunAlias(t *testing.T) { // want "Function TestConvertedRunAlias missing the call to method parallel"
	run := runMethod(t.Run)
	run("leaf", func(st *testing.T) { st.Parallel() })
}

func forEachDriver(t *testing.T, f func(*testing.T)) {
	for _, d := range []string{"a", "b"} {
		t.Run(d, f)
	}
}

func TestForwardedCallbackParam(t *testing.T) { // want "Function TestForwardedCallbackParam missing the call to method parallel"
	forEachDriver(t, func(t *testing.T) {})
}

func TestForwardedCallbackParamSetenv(t *testing.T) {
	forEachDriver(t, envLeafHelper)
}

func TestPromotedFuncRecvCallSetenv(t *testing.T) {
	w := wrappedStep{envLeafHelper}
	w.RunStep(t)
}

func TestPromotedFuncRecvValueSetenv(t *testing.T) {
	t.Parallel()
	w := wrappedStep{envLeafHelper}
	cb := w.RunStep
	t.Run("leaf", cb)
	t.Run("other", func(t *testing.T) { t.Parallel() })
}

type setterIface interface{ Setenv(string, string) }

type quietSetter struct{ setterIface }

func (quietSetter) Setenv(string, string) {}

func quietSetterEnv(w quietSetter) { w.setterIface.Setenv("K", "V") }

func quietSetterNoop(quietSetter) {}

func TestQuietEmbeddedInterfaceReassigned(t *testing.T) {
	cb := quietSetterNoop
	cb = quietSetterEnv
	cb(quietSetter{t})
}

type buildStep func(*testing.T)

func (s buildStep) Build() func(*testing.T) { return func(t *testing.T) { s(t) } }

func TestReceiverBuilderRetained(t *testing.T) { // want "Function TestReceiverBuilderRetained missing the call to method parallel"
	t.Run("child", buildStep(func(st *testing.T) { st.Parallel() }).Build())
	t.Run("other", func(t *testing.T) { t.Parallel() })
}

func wrapLocal(f func(*testing.T)) func(*testing.T) {
	cb := func(t *testing.T) { f(t) }
	return cb
}

func wrapConverted(f func(*testing.T)) func(*testing.T) {
	return step(func(t *testing.T) { f(t) })
}

func TestWrapLocalRetained(t *testing.T) { // want "Function TestWrapLocalRetained missing the call to method parallel"
	t.Run("a", wrapLocal(func(st *testing.T) { st.Parallel() }))
	t.Run("b", wrapConverted(func(st *testing.T) { st.Parallel() }))
}

func ignoreNamedArg(f func(*testing.T)) func(*testing.T) { return func(*testing.T) {} }

func TestIgnoredBuilderArg(t *testing.T) {
	t.Parallel()
	t.Run("a", ignoreNamedArg(func(st *testing.T) { st.Parallel() })) // want "Function TestIgnoredBuilderArg missing the call to method parallel in the test run"
	t.Run("b", ignoreNamedArg(func(st *testing.T) { st.Parallel() })) // want "Function TestIgnoredBuilderArg missing the call to method parallel in the test run"
}

func runThenReturn(t *testing.T, f func(*testing.T)) func(*testing.T) {
	f(t)
	return f
}

func TestEagerThenReturned(t *testing.T) {
	t.Run("a", runThenReturn(t, func(x *testing.T) { x.Parallel() }))
}

func outerPass(f func(*testing.T)) func(*testing.T) { return passCase(f) }

func TestOuterPassSerial(t *testing.T) {
	t.Parallel()
	t.Run("a", outerPass(serialDeepLeaf)) // want "Function TestOuterPassSerial missing the call to method parallel in the test run"
	t.Run("b", outerPass(serialDeepLeaf)) // want "Function TestOuterPassSerial missing the call to method parallel in the test run"
}

func serialGen[T any](*testing.T) {}

func buildGen() func(*testing.T) { return serialGen[int] }

func TestBuilderReturnsInstantiation(t *testing.T) {
	t.Parallel()
	t.Run("a", buildGen()) // want "Function TestBuilderReturnsInstantiation missing the call to method parallel in the test run"
	t.Run("b", buildGen()) // want "Function TestBuilderReturnsInstantiation missing the call to method parallel in the test run"
}

func groupOf(f func(*testing.T)) func(*testing.T) {
	return func(t *testing.T) { t.Run("leaf", f) }
}

func TestNestedRunArgNotCredited(t *testing.T) {
	t.Parallel()
	t.Run("g", groupOf(func(lt *testing.T) { lt.Parallel() })) // want "Function TestNestedRunArgNotCredited missing the call to method parallel in the test run"
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestBenchmarkRunAlias(t *testing.T) {
	t.Parallel()
	testing.Benchmark(func(b *testing.B) {
		run := b.Run
		run("x", func(*testing.B) {})
		run("y", func(*testing.B) {})
	})
}

type caseRunnerC interface{ RunC(*testing.T) }

type serialC struct{}

func (serialC) RunC(*testing.T) {}

func TestConvertedInterfaceMethodValue(t *testing.T) {
	t.Parallel()
	var r caseRunnerC = serialC{}
	cb := step(r.RunC)
	t.Run("a", cb) // want "Function TestConvertedInterfaceMethodValue missing the call to method parallel in the test run"
	t.Run("b", cb) // want "Function TestConvertedInterfaceMethodValue missing the call to method parallel in the test run"
}

func eagerBuild(f func()) func(*testing.T) {
	f()
	return func(t *testing.T) { t.Parallel() }
}

func TestRangeEagerClosureNoCapture(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} {
		t.Run("x", eagerBuild(func() { _ = tc }))
	}
}

func TestRangePointerAliasCapture(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} { // want "Range statement for test TestRangePointerAliasCapture does not reinitialise the variable tc"
		p := &tc
		t.Run("x", makePtrCase(p))
	}
}

func choose(a, b func(*testing.T)) func(*testing.T) { return a }

func TestDuplicateBuilderArg(t *testing.T) {
	t.Parallel()
	cb := func(st *testing.T) { st.Parallel() }
	t.Run("a", choose(cb, cb))
	t.Run("b", choose(cb, cb))
}

func TestNestedEagerHookNotCredited(t *testing.T) {
	t.Run("a", passCase(eagerTestHook(t, func(x *testing.T) { x.Parallel() })))
}

type wrappedBuild struct{ buildStep }

func TestPromotedFuncRecvBuilderSetenv(t *testing.T) {
	t.Parallel()
	w := wrappedBuild{envLeafHelper}
	t.Run("leaf", w.Build())
	t.Run("other", func(t *testing.T) { t.Parallel() })
}

type benchCase struct{ run func(*testing.B) }

func TestBenchmarkMethodExprField(t *testing.T) { // want "Function TestBenchmarkMethodExprField missing the call to method parallel"
	c := benchCase{run: func(*testing.B) {}}
	testing.Benchmark(func(b *testing.B) {
		(*testing.B).Run(b, "x", c.run)
	})
}

func driverRun(t *testing.T, f func(*testing.T)) { t.Run("x", f) }

func driverOuter(t *testing.T, f func(*testing.T)) { driverRun(t, f) }

func TestDriverFieldCallbackBlocks(t *testing.T) {
	c := fieldCase{run: envLeafHelper}
	driverRun(t, c.run)
}

func TestDriverTransitiveFieldCallbackBlocks(t *testing.T) {
	c := fieldCase{run: envLeafHelper}
	driverOuter(t, c.run)
}

func TestRangeEagerLocalClosureNoCapture(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} {
		f := func() { _ = tc }
		t.Run("x", eagerBuild(f))
	}
}

func TestRangePointerAliasInCallback(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} { // want "Range statement for test TestRangePointerAliasInCallback does not reinitialise the variable tc"
		p := &tc
		t.Run("x", func(t *testing.T) {
			t.Parallel()
			t.Log(*p)
		})
	}
}

func TestRangeUnsafeAliasCapture(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} { // want "Range statement for test TestRangeUnsafeAliasCapture does not reinitialise the variable tc"
		p := unsafe.Pointer(&tc)
		t.Run("x", makeUnsafeCase(p))
	}
}

func driverVariadic(t *testing.T, f func(*testing.T), _ ...int) { t.Run("x", f) }

func TestVariadicDriverFieldBlocks(t *testing.T) {
	c := fieldCase{run: envLeafHelper}
	driverVariadic(t, c.run)
}

type driver struct{}

func (driver) run(t *testing.T, f func(*testing.T)) { t.Run("x", f) }

func TestMethodExprDriverFieldBlocks(t *testing.T) {
	c := fieldCase{run: envLeafHelper}
	driver.run(driver{}, t, c.run)
}

func pairDriver(t *testing.T, ignored, used func(*testing.T)) { t.Run("x", used) }

func pairForward(t *testing.T, f func(*testing.T)) { pairDriver(t, f, f) }

func TestPairForwardFieldBlocks(t *testing.T) {
	c := fieldCase{run: envLeafHelper}
	pairForward(t, c.run)
}

func driverStep(t *testing.T, s step) { t.Run("x", s) }

func convertForward(t *testing.T, f func(*testing.T)) { driverStep(t, step(f)) }

func TestConvertForwardFieldBlocks(t *testing.T) {
	c := fieldCase{run: envLeafHelper}
	convertForward(t, c.run)
}

func (s step) Drive(t *testing.T) { t.Run("x", s) }

func receiverForward(t *testing.T, f step) { f.Drive(t) }

func TestReceiverForwardFieldBlocks(t *testing.T) {
	c := fieldCase{run: envLeafHelper}
	receiverForward(t, c.run)
}

func passStep(f func(*testing.T)) step { return step(f) }

func TestPassStepParentNotCredited(t *testing.T) { // want "Function TestPassStepParentNotCredited missing the call to method parallel"
	t.Run("a", passStep(func(x *testing.T) { x.Parallel() }))
}

func outerGroup(f func(*testing.T)) func(*testing.T) { return groupOf(f) }

func TestOuterGroupParentNotCredited(t *testing.T) { // want "Function TestOuterGroupParentNotCredited missing the call to method parallel"
	t.Run("g", outerGroup(func(lt *testing.T) { lt.Parallel() }))
}

func TestEagerGroupNotCredited(t *testing.T) {
	t.Parallel()
	t.Run("a", eagerTestHook(t, groupOf(func(x *testing.T) { x.Parallel() }))) // want "Function TestEagerGroupNotCredited missing the call to method parallel in the test run"
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

func passGroup(f func(*testing.T)) func(*testing.T) { return passCase(groupOf(f)) }

func TestPassGroupParentNotCredited(t *testing.T) { // want "Function TestPassGroupParentNotCredited missing the call to method parallel"
	t.Run("g", passGroup(func(lt *testing.T) { lt.Parallel() }))
}

func parallelLeaf(t *testing.T) { t.Parallel() }

func eitherLeaf(group bool) func(*testing.T) {
	if group {
		return groupOf(parallelLeaf)
	}
	return passCase(parallelLeaf)
}

func TestEitherLeafCredited(t *testing.T) {
	t.Parallel()
	t.Run("a", eitherLeaf(true))
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

func TestSavedParallelMethodValue(t *testing.T) {
	p := t.Parallel
	p()
	t.Run("a", func(st *testing.T) {
		sp := st.Parallel
		sp()
	})
	t.Run("b", func(st *testing.T) { st.Parallel() })
}

func TestLocalCallbackAlsoEager(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		f := func(x *testing.T) { x.Parallel() }
		f(st)
		st.Run("leaf", f)
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestConvertedForeignAlias(t *testing.T) { // want "Function TestConvertedForeignAlias missing the call to method parallel"
	check := step(hidden.Runner{}.Check)
	check(t)
}

func eagerInNestedRun(f func(*testing.T)) func(*testing.T) {
	return func(t *testing.T) { t.Run("leaf", eagerTestHook(t, f)) }
}

func TestEagerInNestedRunCredited(t *testing.T) {
	t.Parallel()
	t.Run("a", eagerInNestedRun(func(x *testing.T) { x.Parallel() }))
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

func TestLocalCallbackEagerThroughBuilder(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		f := func(x *testing.T) { x.Parallel() }
		f(st)
		st.Run("leaf", passCase(f))
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestLocalCallbackAliasEager(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		f := func(x *testing.T) { x.Parallel() }
		alias := f
		f(st)
		st.Run("leaf", alias)
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestImmediateLiteralForwardsField(t *testing.T) {
	c := fieldCase{run: envLeafHelper}
	func(cb func(*testing.T)) { t.Run("leaf", cb) }(c.run)
}

type ptrCase struct{ name string }

func (c *ptrCase) check(t *testing.T) {
	t.Parallel()
	_ = c.name
}

func TestRangeSavedPointerMethod(t *testing.T) {
	t.Parallel()
	var tc ptrCase
	for _, tc = range []ptrCase{{"a"}, {"b"}} { // want "Range statement for test TestRangeSavedPointerMethod does not reinitialise the variable tc"
		p := &tc
		cb := p.check
		t.Run("x", cb)
	}
}

func immediateBuild(f func()) func(*testing.T) {
	func() { f() }()
	return func(t *testing.T) { t.Parallel() }
}

func TestRangeImmediateLiteralNoCapture(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} {
		t.Run("x", immediateBuild(func() { _ = tc }))
	}
}

func serialLeafBuilder() func(*testing.T) { return func(*testing.T) {} }

func stepSerial() step { return step(serialLeafBuilder()) }

func TestConvertedBuilderResultSerial(t *testing.T) {
	t.Parallel()
	t.Run("a", stepSerial()) // want "Function TestConvertedBuilderResultSerial missing the call to method parallel in the test run"
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

type stepCase struct{}

func (stepCase) check(*testing.T) {}

func TestWrapConvertedMethodValueSerial(t *testing.T) {
	t.Parallel()
	var c stepCase
	t.Run("a", wrapCase(step(c.check))) // want "Function TestWrapConvertedMethodValueSerial missing the call to method parallel in the test run"
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

func TestParentParallelInsideSubtest(t *testing.T) {
	t.Run("leaf", func(st *testing.T) { t.Parallel() })
}

func TestAliasOnlyRunCallbackOwned(t *testing.T) { // want "Function TestAliasOnlyRunCallbackOwned missing the call to method parallel"
	f := func(x *testing.T) { x.Parallel() }
	alias := f
	t.Run("leaf", alias)
}

func localLeafGroup(f func(*testing.T)) func(*testing.T) {
	return func(t *testing.T) {
		leaf := func(st *testing.T) { f(st) }
		t.Run("leaf", leaf)
	}
}

func TestLocalLeafGroupNotCredited(t *testing.T) {
	t.Parallel()
	t.Run("g", localLeafGroup(func(x *testing.T) { x.Parallel() })) // want "Function TestLocalLeafGroupNotCredited missing the call to method parallel in the test run"
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func fixedCase(unused func(*testing.T)) func(*testing.T) { return parallelLeaf }

func TestFixedCaseArgKeepsReturnedUse(t *testing.T) {
	t.Parallel()
	t.Run("a", fixedCase(parallelLeaf))
	t.Run("b", func(t *testing.T) { t.Parallel() })
}

func TestCopiedParentParallelInLeaf(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		st.Run("leaf", func(lt *testing.T) {
			lt.Parallel()
			parent := st
			parent.Parallel()
		})
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestLocalCallbackEagerInOtherRun(t *testing.T) {
	t.Parallel()
	t.Run("g", func(st *testing.T) {
		f := func(x *testing.T) { x.Parallel() }
		st.Run("leaf", f)
		st.Run("other", eagerTestHook(st, f)) // want "Function TestLocalCallbackEagerInOtherRun missing the call to method parallel in the test run"
	})
	t.Run("h", func(t *testing.T) { t.Parallel() })
}

func TestSavedSetenvInSubtest(t *testing.T) {
	t.Run("a", func(st *testing.T) {
		setenv := st.Setenv
		st.Run("x", func(*testing.T) { setenv("A", "b") })
		st.Run("y", func(yt *testing.T) { yt.Parallel() })
	})
}

func TestRangeDerefScalarNoCapture(t *testing.T) {
	t.Parallel()
	var tc int
	for _, tc = range []int{1, 2} {
		p := &tc
		t.Run("x", makeIntCase(*p))
	}
}

func TestRangeLocalBuilderCopyNoCapture(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} {
		build := func() func(*testing.T) {
			copied := tc
			return func(st *testing.T) {
				st.Parallel()
				_ = copied
			}
		}
		t.Run("x", build())
	}
}

func TestRangeLocalBuilderPointerCapture(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} { // want "Range statement for test TestRangeLocalBuilderPointerCapture does not reinitialise the variable tc"
		build := func() func(*testing.T) {
			p := &tc
			return func(st *testing.T) {
				st.Parallel()
				_ = *p
			}
		}
		t.Run("x", build())
	}
}

func TestRangeMethodExprGroupNoCapture(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} {
		(*testing.T).Run(t, "group", func(st *testing.T) {
			st.Run("leaf", func(lt *testing.T) {
				lt.Parallel()
				_ = tc
			})
		})
	}
}

func TestRangeLocalBuilderEagerArgNoCapture(t *testing.T) {
	t.Parallel()
	var tc string
	for _, tc = range []string{"a", "b"} {
		build := func(f func()) func(*testing.T) {
			f()
			return func(st *testing.T) { st.Parallel() }
		}
		t.Run("x", build(func() { _ = tc }))
	}
}

type numCase struct{ N int }

func TestRangeScalarFieldReadNoCapture(t *testing.T) {
	t.Parallel()
	var tc numCase
	for _, tc = range []numCase{{1}, {2}} {
		p := &tc
		t.Run("x", makeIntCase(p.N))
	}
}

func TestRangeScalarIndexReadNoCapture(t *testing.T) {
	t.Parallel()
	var tc [1]int
	for _, tc = range [][1]int{{1}, {2}} {
		p := tc[:]
		t.Run("x", makeIntCase(p[0]))
	}
}

func makeIntPtrCase(*int) func(*testing.T) { return func(t *testing.T) { t.Parallel() } }

func TestRangeFieldAddressCapture(t *testing.T) {
	t.Parallel()
	var tc numCase
	for _, tc = range []numCase{{1}, {2}} { // want "Range statement for test TestRangeFieldAddressCapture does not reinitialise the variable tc"
		p := &tc
		t.Run("x", makeIntPtrCase(&p.N))
	}
}
