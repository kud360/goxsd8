package backendtest

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/internal/goshape"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// literalEmitter is a doctored value.Emitter: it answers Emit for target
// alone with emit, and EmitAppend for target alone with appends where
// appends.fn is non-empty, and ok false everywhere else.
type literalEmitter struct {
	target  reflect.Type
	emit    source
	appends source
}

func (l literalEmitter) Emit(target reflect.Type) (string, []string, bool) {
	if target != l.target {
		return "", nil, false
	}
	return l.emit.fn, l.emit.imports, true
}

func (l literalEmitter) EmitAppend(target reflect.Type) (string, []string, bool) {
	if target != l.target || l.appends.fn == "" {
		return "", nil, false
	}
	return l.appends.fn, l.appends.imports, true
}

// doctored is strict.New() narrowed to typ, whose Mapping carries em in place
// of strict's Emitter.
func doctored(t *testing.T, typ xsd.QName, em value.Emitter) value.Backend {
	t.Helper()
	m, ok := strict.New().Mapping(typ)
	if !ok {
		t.Fatalf("strict.New() does not map %s", typ.Display())
	}
	m.Emitter = em
	return mapBackend{typ: m}
}

// strictSource returns strict's Emit answer for typ at target, or its
// EmitAppend answer where appends is true.
func strictSource(t *testing.T, typ xsd.QName, target reflect.Type, appends bool) source {
	t.Helper()
	m, ok := strict.New().Mapping(typ)
	if !ok || m.Emitter == nil {
		t.Fatalf("strict.New() carries no Emitter for %s", typ.Display())
	}
	answer := m.Emitter.Emit
	if appends {
		answer = m.Emitter.EmitAppend
	}
	fn, imports, ok := answer(target)
	if !ok {
		t.Fatalf("strict's Emitter for %s answers no function for %s", typ.Display(), target)
	}
	return source{fn: fn, imports: imports}
}

// booleanInvalids are xs:boolean's invalid vector lexicals.
func booleanInvalids(t *testing.T) []string {
	t.Helper()
	return rowOf(t, booleanQName()).invalid
}

// TestCertifyEmissions drives run over doctored Emitters and pins every
// failure each reports, message for message. Every row but the last two fails
// with certifyEmissions' call removed from run, which then never calls Emit
// or EmitAppend; the second to last fails with functionFile's import
// de-duplication removed, and the last with an emission's two functions
// written to one file. The row importing package cases also fails with the
// driver's backendtestCases named cases, which that import then collides
// with.
func TestCertifyEmissions(t *testing.T) {
	boolT := reflect.TypeFor[bool]()
	xsderrPath := reflect.TypeFor[xsderr.Error]().PkgPath()
	casesPath := reflect.TypeFor[recordT]().PkgPath() + "/testdata/cases"
	strictBoolEmit := strictSource(t, booleanQName(), boolT, false)
	const parityTail = "; want an *xsderr.Error of rule cvc-datatype-valid, the rule Parse rejects it with, which value.Emitter's Emit requires"
	// rejectEach is one parity message per invalid boolean lexical, the
	// function's answer to each rendered by answer.
	rejectEach := func(answer func(lex string) string) []string {
		var want []string
		for _, lex := range booleanInvalids(t) {
			want = append(want, fmt.Sprintf("xs:boolean: Emit's function for bool returns %s on %q%s", answer(lex), lex, parityTail))
		}
		return want
	}
	cases := []struct {
		name string
		typ  xsd.QName
		em   literalEmitter
		want []string
	}{
		{
			name: "emitted parse accepts what Parse rejects",
			typ:  booleanQName(),
			em: literalEmitter{target: boolT, emit: source{fn: `func(lexical []byte) (bool, error) {
	return string(lexical) == "true" || string(lexical) == "1", nil
}`}},
			want: rejectEach(func(string) string { return "a nil error" }),
		},
		{
			name: "an imported package named cases",
			typ:  booleanQName(),
			em: literalEmitter{target: boolT, emit: source{fn: `func(lexical []byte) (bool, error) {
	return cases.True(lexical), nil
}`, imports: []string{casesPath}}},
			want: rejectEach(func(string) string { return "a nil error" }),
		},
		{
			name: "emitted append writes a non-canonical form",
			typ:  booleanQName(),
			em: literalEmitter{target: boolT, emit: strictBoolEmit, appends: source{fn: `func(dst []byte, v bool) []byte {
	if v {
		return append(dst, '1')
	}
	return append(dst, '0')
}`}},
			want: []string{
				`xs:boolean: EmitAppend's function for bool writes "1" for the value of "true"; want "true", its canonical form, which value.Emitter's EmitAppend requires`,
				`xs:boolean: EmitAppend's function for bool writes "0" for the value of "false"; want "false", its canonical form, which value.Emitter's EmitAppend requires`,
				`xs:boolean: EmitAppend's function for bool writes "1" for the value of "1"; want "true", its canonical form, which value.Emitter's EmitAppend requires`,
				`xs:boolean: EmitAppend's function for bool writes "0" for the value of "0"; want "false", its canonical form, which value.Emitter's EmitAppend requires`,
			},
		},
		{
			name: "(a) an *xsderr.Error on a lexical Parse accepts",
			typ:  booleanQName(),
			em: literalEmitter{target: boolT, emit: source{fn: `func(lexical []byte) (bool, error) {
	switch string(lexical) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, xsderr.New("cvc-datatype-valid", xsderr.Loc{}, "doctored %q", lexical)
}`, imports: []string{xsderrPath}}},
			want: []string{
				fmt.Sprintf(`xs:boolean: Emit's function for bool returns an *xsderr.Error of rule cvc-datatype-valid (%s) on "1", which Parse accepts; want a nil or plain error, which value.Emitter's Emit requires`, xsderr.New("cvc-datatype-valid", xsderr.Loc{}, "doctored %q", []byte("1"))),
				fmt.Sprintf(`xs:boolean: Emit's function for bool returns an *xsderr.Error of rule cvc-datatype-valid (%s) on "0", which Parse accepts; want a nil or plain error, which value.Emitter's Emit requires`, xsderr.New("cvc-datatype-valid", xsderr.Loc{}, "doctored %q", []byte("0"))),
			},
		},
		{
			name: "(b) an *xsderr.Error of another Rule on a rejected lexical",
			typ:  booleanQName(),
			em: literalEmitter{target: boolT, emit: source{fn: `func(lexical []byte) (bool, error) {
	switch string(lexical) {
	case "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	}
	return false, xsderr.New("cvc-pattern-valid", xsderr.Loc{}, "doctored %q", lexical)
}`, imports: []string{xsderrPath}}},
			want: rejectEach(func(lex string) string {
				return fmt.Sprintf("an *xsderr.Error of rule cvc-pattern-valid (%s)", xsderr.New("cvc-pattern-valid", xsderr.Loc{}, "doctored %q", []byte(lex)))
			}),
		},
		{
			name: "(c) a plain error where Parse rejects",
			typ:  booleanQName(),
			em: literalEmitter{target: boolT, emit: source{fn: `func(lexical []byte) (bool, error) {
	switch string(lexical) {
	case "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	}
	return false, errors.New("doctored")
}`, imports: []string{"errors"}}},
			want: rejectEach(func(string) string { return "a plain error (doctored)" }),
		},
		{
			name: "(d) a string-target result that is not the lexical",
			typ:  stringQName(),
			em: literalEmitter{target: reflect.TypeFor[string](), emit: source{fn: `func(lexical []byte) (string, error) {
	return string(lexical) + "!", nil
}`}},
			want: []string{
				`xs:string: Emit's function for string returns "!" on ""; want the lexical itself, which value.Emitter's Emit requires for target string`,
				`xs:string: Emit's function for string returns "abc!" on "abc"; want the lexical itself, which value.Emitter's Emit requires for target string`,
				`xs:string: Emit's function for string returns "café!" on "café"; want the lexical itself, which value.Emitter's Emit requires for target string`,
				`xs:string: Emit's function for string returns "𝔘nicode!" on "𝔘nicode"; want the lexical itself, which value.Emitter's Emit requires for target string`,
			},
		},
		{
			name: "one import named twice is written once",
			typ:  booleanQName(),
			em: literalEmitter{target: boolT, emit: source{fn: `func(lexical []byte) (bool, error) {
	switch string(lexical) {
	case "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	}
	return false, xsderr.New("cvc-datatype-valid", xsderr.Loc{}, "%s", strconv.Quote(string(lexical)))
}`, imports: []string{"strconv", "strconv", xsderrPath}}, appends: source{fn: `func(dst []byte, v bool) []byte {
	return strconv.AppendBool(dst, v)
}`, imports: []string{"strconv"}}},
			want: nil,
		},
		{
			name: "two paths of package name rand, one per function",
			typ:  booleanQName(),
			em: literalEmitter{target: boolT, emit: source{fn: `func(lexical []byte) (bool, error) {
	switch string(lexical) {
	case "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	}
	_ = rand.Int
	return false, xsderr.New("cvc-datatype-valid", xsderr.Loc{}, "%q", lexical)
}`, imports: []string{"math/rand", xsderrPath}}, appends: source{fn: `func(dst []byte, v bool) []byte {
	_ = rand.Reader
	if v {
		return append(dst, "true"...)
	}
	return append(dst, "false"...)
}`, imports: []string{"crypto/rand"}}},
			want: nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := recordT{dir: t.TempDir()}
			run(&r, doctored(t, c.typ, c.em), othersAbsent(c.typ))
			if !slices.Equal(r.msgs, c.want) {
				t.Errorf("run reported\n%q\nwant\n%q", r.msgs, c.want)
			}
		})
	}
}

// TestCertifyEmissionsStageFailures pins the failures that end the emission
// stage: each reports exactly one, with the toolchain's or the driver's
// output.
func TestCertifyEmissionsStageFailures(t *testing.T) {
	boolT := reflect.TypeFor[bool]()
	cases := []struct {
		name string
		fn   string
		// prefix and contains pin the one failure.
		prefix, contains string
		imports          []string
	}{
		{
			name:     "(e) a literal that does not compile",
			fn:       "func(lexical []byte) (bool, error) {\n\treturn undefinedName, nil\n}",
			prefix:   "backendtest: certifying 1 Emitter functions: building the functions failed, so none is certified: exit status 1\n",
			contains: "undefined: undefinedName",
		},
		{
			name:     "a function that panics",
			fn:       "func(lexical []byte) (bool, error) {\n\tpanic(\"doctored panic\")\n}",
			prefix:   "backendtest: certifying 1 Emitter functions: running the driver failed, so none is certified: exit status 2\n",
			contains: "doctored panic",
		},
		{
			name:     "a function that writes to stdout and exits",
			fn:       "func(lexical []byte) (bool, error) {\n\tos.Stdout.WriteString(\"not JSON\")\n\tos.Exit(0)\n\treturn false, nil\n}",
			imports:  []string{"os"},
			prefix:   "backendtest: certifying 1 Emitter functions: decoding the driver's output: ",
			contains: "invalid character",
		},
		{
			name:     "a function that writes an empty answer and exits",
			fn:       "func(lexical []byte) (bool, error) {\n\tos.Stdout.WriteString(\"[]\")\n\tos.Exit(0)\n\treturn false, nil\n}",
			imports:  []string{"os"},
			prefix:   "backendtest: certifying 1 Emitter functions: the driver answered 0 cases; want 10",
			contains: "",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			em := literalEmitter{target: boolT, emit: source{fn: c.fn, imports: c.imports}}
			r := recordT{dir: t.TempDir()}
			run(&r, doctored(t, booleanQName(), em), othersAbsent(booleanQName()))
			if len(r.msgs) != 1 || !strings.HasPrefix(r.msgs[0], c.prefix) || !strings.Contains(r.msgs[0], c.contains) {
				t.Errorf("run reported %q; want one failure with prefix %q containing %q", r.msgs, c.prefix, c.contains)
			}
		})
	}
}

// TestCertifyEmissionsWithoutGo pins row (f): with PATH empty, a backend
// owing an emission reports the missing toolchain once, and a backend whose
// Emitter is nil, or answers ok false for every target, reports nothing. The
// second half fails with certifyEmissions looking for go before it checks
// that an emission is owed.
func TestCertifyEmissionsWithoutGo(t *testing.T) {
	t.Setenv("PATH", "")
	r := recordT{dir: t.TempDir()}
	run(&r, doctored(t, booleanQName(), literalEmitter{target: reflect.TypeFor[bool](), emit: strictSource(t, booleanQName(), reflect.TypeFor[bool](), false)}), othersAbsent(booleanQName()))
	want := "backendtest: certifying 1 Emitter functions needs the go command, which is not on PATH: "
	if len(r.msgs) != 1 || !strings.HasPrefix(r.msgs[0], want) {
		t.Errorf("run with an Emitter reported %q; want one failure with prefix %q", r.msgs, want)
	}
	for name, b := range []value.Backend{
		mapBackend{booleanQName(): correctBoolean()},
		doctored(t, booleanQName(), literalEmitter{target: reflect.TypeFor[uintptr]()}),
	} {
		var quiet recordT
		run(&quiet, b, othersAbsent(booleanQName()))
		if len(quiet.msgs) != 0 {
			t.Errorf("backend %d owing no emission: run reported %q; want nothing", name, quiet.msgs)
		}
	}
}

// TestCertifyEmissionsPlainParseRejection pins that a lexical Parse rejects
// with no *xsderr.Error is left to the invalid-lexical check: a boolean
// mapping whose Parse rejects with plain errors, beside strict's Emitter,
// reports that check's failures and no parity failure.
func TestCertifyEmissionsPlainParseRejection(t *testing.T) {
	m, ok := strict.New().Mapping(booleanQName())
	if !ok {
		t.Fatal("strict.New() does not map xs:boolean")
	}
	parse := m.Parse
	m.Parse = func(lexical string, ctx value.Context) (value.Value, error) {
		v, err := parse(lexical, ctx)
		if err != nil {
			return nil, errors.New("plain")
		}
		return v, nil
	}
	r := recordT{dir: t.TempDir()}
	run(&r, mapBackend{booleanQName(): m}, othersAbsent(booleanQName()))
	var want []string
	for _, lex := range booleanInvalids(t) {
		want = append(want, fmt.Sprintf("xs:boolean: Parse(%q) rejected with a non-xsderr error *errors.errorString; want an *xsderr.Error", lex))
	}
	if !slices.Equal(r.msgs, want) {
		t.Errorf("run reported\n%q\nwant\n%q", r.msgs, want)
	}
}

// TestCandidateTargets pins candidateTargets against goshape: every Scalar
// and Struct an Atomic answers is in it once, in the order of the first
// Atomic answering it, and nothing else is.
func TestCandidateTargets(t *testing.T) {
	var want []reflect.Type
	for i := 1; i <= math.MaxUint8; i++ {
		for _, answer := range []func() (reflect.Type, bool){goshape.Atomic(i).Scalar, goshape.Atomic(i).Struct} {
			if typ, ok := answer(); ok && !slices.Contains(want, typ) {
				want = append(want, typ)
			}
		}
	}
	got := candidateTargets()
	if !slices.Equal(got, want) {
		t.Errorf("candidateTargets() = %v; want %v", got, want)
	}
	if len(got) != 28 {
		t.Errorf("candidateTargets() holds %d targets; want 28", len(got))
	}
}

// TestDriverNamesReserved pins Run's doc's sentence on the driver's
// package-level names: it parses every file driverFiles writes for
// strict.New()'s emissions, one with an append function among them, and
// checks each top-level name against it.
func TestDriverNamesReserved(t *testing.T) {
	b := strict.New()
	targets := candidateTargets()
	var emissions []emission
	for _, tv := range vectors {
		if m, ok := b.Mapping(tv.typ); ok {
			emissions = append(emissions, emissionsOf(tv, m, targets)...)
		}
	}
	if !slices.ContainsFunc(emissions, func(e emission) bool { return e.appends != nil }) {
		t.Fatal("strict.New() owes no emission with an append function")
	}
	for _, f := range driverFiles(emissions, emitCases(emissions)) {
		file, err := parser.ParseFile(token.NewFileSet(), f.name, f.body, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parsing %s: %v", f.name, err)
		}
		for _, name := range topLevelNames(file) {
			if name != "main" && !strings.HasPrefix(name, "backendtest") {
				t.Errorf("%s declares %s at package level; want a name beginning with backendtest", f.name, name)
			}
		}
	}
}

// topLevelNames returns the names file declares at package level, in
// document order.
func topLevelNames(file *ast.File) []string {
	var names []string
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok {
			names = append(names, fn.Name.Name)
			continue
		}
		for _, spec := range decl.(*ast.GenDecl).Specs {
			switch s := spec.(type) {
			case *ast.ValueSpec:
				for _, n := range s.Names {
					names = append(names, n.Name)
				}
			case *ast.TypeSpec:
				names = append(names, s.Name.Name)
			}
		}
	}
	return names
}
