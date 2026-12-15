package backendtest

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/kud360/goxsd8/internal/goshape"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsderr"
)

// emission is one function a mapped type's value.Emitter answers ok for at
// one candidate target, with the append function EmitAppend answers there,
// and the vectors that drive it.
type emission struct {
	// tv is the type's vectors; tv.typ names the type.
	tv typeVectors
	// m is the type's Mapping, whose Parse the function must agree with.
	m value.Mapping
	// target is the Go type the function returns.
	target reflect.Type
	// emit is Emit's answer for target.
	emit source
	// appends is EmitAppend's answer for target; nil where it answers ok
	// false.
	appends *source
}

// source is one function literal an Emitter returned and the import paths
// it uses.
type source struct {
	fn      string
	imports []string
}

// emitCase is one lexical the driver feeds one emission's function: a
// round-trip lexical, canonical non-nil, or an invalid one.
type emitCase struct {
	// e indexes the emission whose function the case drives.
	e int
	// lexical is the lexical fed to the function.
	lexical string
	// canonical is the canonical form of the round-trip vector lexical comes
	// from; nil for an invalid lexical.
	canonical *string
}

// emitResult is the driver's answer for one emitCase, decoded from the JSON
// the driver prints. Its fields are exported for encoding/json only.
type emitResult struct {
	// Err is the function's error; nil where it returned a nil error.
	Err *emitErr
	// Value is the function's result where the target is string; nil for
	// any other target.
	Value *string
	// Appended is what the emission's append function wrote for the
	// function's result; nil where the emission has none or Err is non-nil.
	Appended *string
}

// emitErr is a non-nil error an Emit function returned. Its fields are
// exported for encoding/json only.
type emitErr struct {
	// Text is the error's message.
	Text string
	// Rule is the rule of the *xsderr.Error the error's chain holds; nil
	// where the chain holds none.
	Rule *string
}

// describe renders r's error answer for a failure message.
func (r emitResult) describe() string {
	if r.Err == nil {
		return "a nil error"
	}
	if r.Err.Rule != nil {
		return fmt.Sprintf("an *xsderr.Error of rule %s (%s)", *r.Err.Rule, r.Err.Text)
	}
	return fmt.Sprintf("a plain error (%s)", r.Err.Text)
}

// rule returns r's Rule, ok true, where its error's chain holds an
// *xsderr.Error.
func (r emitResult) rule() (string, bool) {
	if r.Err == nil || r.Err.Rule == nil {
		return "", false
	}
	return *r.Err.Rule, true
}

// candidateTargets returns the Emit targets Run certifies: for every Atomic
// from 1 to math.MaxUint8, its Scalar and its Struct where each answers ok,
// in that order, keeping only the first of a reflect.Type already taken.
func candidateTargets() []reflect.Type {
	var targets []reflect.Type
	for i := 1; i <= math.MaxUint8; i++ {
		a := goshape.Atomic(i)
		if t, ok := a.Scalar(); ok && !slices.Contains(targets, t) {
			targets = append(targets, t)
		}
		if t, ok := a.Struct(); ok && !slices.Contains(targets, t) {
			targets = append(targets, t)
		}
	}
	return targets
}

// emissionsOf returns the emissions m's Emitter owes for tv's type, one per
// candidate target Emit answers ok for, in targets' order; none where
// m.Emitter is nil.
func emissionsOf(tv typeVectors, m value.Mapping, targets []reflect.Type) []emission {
	if m.Emitter == nil {
		return nil
	}
	var out []emission
	for _, target := range targets {
		fn, imports, ok := m.Emitter.Emit(target)
		if !ok {
			continue
		}
		e := emission{tv: tv, m: m, target: target, emit: source{fn: fn, imports: imports}}
		if fn, imports, ok := m.Emitter.EmitAppend(target); ok {
			e.appends = &source{fn: fn, imports: imports}
		}
		out = append(out, e)
	}
	return out
}

// certifyEmissions runs the package doc's Emitter check over emissions,
// building and running their functions as [Run]'s doc states, and checks each
// answer (checkEmitted). It reports one failure and checks nothing where `go`
// is not on PATH, the build fails or the driver does.
func certifyEmissions(r reporter, emissions []emission) {
	r.Helper()
	if len(emissions) == 0 {
		return
	}
	goCmd, err := exec.LookPath("go")
	if err != nil {
		r.Errorf("backendtest: certifying %d Emitter functions needs the go command, which is not on PATH: %v", len(emissions), err)
		return
	}
	cases := emitCases(emissions)
	out, err := driverOutput(goCmd, r.TempDir(), emissions, cases)
	if err != nil {
		r.Errorf("backendtest: certifying %d Emitter functions: %v", len(emissions), err)
		return
	}
	var results []emitResult
	if err := json.Unmarshal(out, &results); err != nil {
		r.Errorf("backendtest: certifying %d Emitter functions: decoding the driver's output: %v", len(emissions), err)
		return
	}
	if len(results) != len(cases) {
		r.Errorf("backendtest: certifying %d Emitter functions: the driver answered %d cases; want %d", len(emissions), len(results), len(cases))
		return
	}
	for i, c := range cases {
		checkEmitted(r, emissions[c.e], c, results[i])
	}
}

// emitCases returns the cases the driver runs: per emission in order, each
// round-trip lexical of its vectors, then each invalid one, in slice order.
func emitCases(emissions []emission) []emitCase {
	var cases []emitCase
	for i, e := range emissions {
		for j := range e.tv.valid {
			cases = append(cases, emitCase{e: i, lexical: e.tv.valid[j].lexical, canonical: &e.tv.valid[j].canonical})
		}
		for _, lex := range e.tv.invalid {
			cases = append(cases, emitCase{e: i, lexical: lex})
		}
	}
	return cases
}

// driverOutput writes the driver package's files into a new directory under
// tmp, builds it with goCmd under an overlay that places those files in a
// directory of the same name under the working directory, which does not
// exist on disk, runs the binary and returns what it printed to stdout.
func driverOutput(goCmd, tmp string, emissions []emission, cases []emitCase) ([]byte, error) {
	src, err := os.MkdirTemp(tmp, "emissions")
	if err != nil {
		return nil, fmt.Errorf("making the driver's directory: %w", err)
	}
	wd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("reading the working directory: %w", err)
	}
	pkg := filepath.Join(wd, filepath.Base(src))
	files := driverFiles(emissions, cases)
	replace := make(map[string]string, len(files))
	for _, f := range files {
		path := filepath.Join(src, f.name)
		if err := os.WriteFile(path, []byte(f.body), 0o644); err != nil {
			return nil, fmt.Errorf("writing %s: %w", path, err)
		}
		replace[filepath.Join(pkg, f.name)] = path
	}
	overlay, err := json.Marshal(struct{ Replace map[string]string }{replace})
	if err != nil {
		return nil, fmt.Errorf("encoding the overlay: %w", err)
	}
	overlayPath := filepath.Join(src, "overlay.json")
	if err := os.WriteFile(overlayPath, overlay, 0o644); err != nil {
		return nil, fmt.Errorf("writing %s: %w", overlayPath, err)
	}
	bin := filepath.Join(src, "driver.exe")
	build := exec.Command(goCmd, "build", "-overlay", overlayPath, "-o", bin, "./"+filepath.Base(src))
	if out, err := build.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("building the functions failed, so none is certified: %w\n%s", err, out)
	}
	out, err := exec.Command(bin).Output()
	if err != nil {
		return nil, fmt.Errorf("running the driver failed, so none is certified: %w\n%s", err, stderrOf(err))
	}
	return out, nil
}

// stderrOf returns the standard error an *exec.ExitError captured, and nil
// for any other error.
func stderrOf(err error) []byte {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return nil
	}
	return exit.Stderr
}

// driverFile is one Go source file of the driver package.
type driverFile struct {
	name, body string
}

// driverFiles returns the driver package's files: per emission N, e<N>.go,
// holding its Emit function and that function's imports alone, and, where it
// has an append function, a<N>.go, holding that function and its imports
// alone, so that two paths of one package name, one in each function's
// imports, do not meet in one file's import block; then main.go, which runs
// every case in order and prints the answers as one JSON array of emitResult.
// The package-level names it declares are those [Run]'s doc reserves.
func driverFiles(emissions []emission, cases []emitCase) []driverFile {
	files := make([]driverFile, 0, 2*len(emissions)+1)
	for i, e := range emissions {
		files = append(files, driverFile{name: fmt.Sprintf("e%d.go", i), body: functionFile(fmt.Sprintf("backendtestEmit%d", i), e.emit)})
		if e.appends != nil {
			files = append(files, driverFile{name: fmt.Sprintf("a%d.go", i), body: functionFile(fmt.Sprintf("backendtestAppend%d", i), *e.appends)})
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, driverMain, reflect.TypeFor[xsderr.Error]().PkgPath())
	b.WriteString("\nvar backendtestDrives = []func(string) backendtestResult{\n")
	for i, e := range emissions {
		appends := "nil"
		if e.appends != nil {
			appends = fmt.Sprintf("backendtestAppend%d", i)
		}
		fmt.Fprintf(&b, "\tbackendtestDrive(backendtestEmit%d, %s),\n", i, appends)
	}
	b.WriteString("}\n\nvar backendtestCases = []struct {\n\tdrive   int\n\tlexical string\n}{\n")
	for _, c := range cases {
		fmt.Fprintf(&b, "\t{%d, %s},\n", c.e, strconv.Quote(c.lexical))
	}
	b.WriteString("}\n")
	return append(files, driverFile{name: "main.go", body: b.String()})
}

// driverMain is main.go up to its tables, formatted with the import path of
// package xsderr. backendtestDrive feeds a lexical to an Emit function and
// records its answer, the result itself for target string, and the append
// function's output, where there is one, for a nil error.
const driverMain = `package main

import (
	"encoding/json"
	"os"

	"%s"
)

type backendtestResult struct {
	Err      *backendtestErr
	Value    *string
	Appended *string
}

type backendtestErr struct {
	Text string
	Rule *string
}

func backendtestVerdict(err error) backendtestResult {
	if err == nil {
		return backendtestResult{}
	}
	e := &backendtestErr{Text: err.Error()}
	if rule, ok := xsderr.RuleOf(err); ok {
		s := string(rule)
		e.Rule = &s
	}
	return backendtestResult{Err: e}
}

func backendtestDrive[T any](emit func([]byte) (T, error), appends func([]byte, T) []byte) func(string) backendtestResult {
	return func(lexical string) backendtestResult {
		v, err := emit([]byte(lexical))
		r := backendtestVerdict(err)
		if s, ok := any(v).(string); ok {
			r.Value = &s
		}
		if appends != nil && err == nil {
			s := string(appends(nil, v))
			r.Appended = &s
		}
		return r
	}
}

func main() {
	out := make([]backendtestResult, len(backendtestCases))
	for i, c := range backendtestCases {
		out[i] = backendtestDrives[c.drive](c.lexical)
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(err)
	}
}
`

// functionFile returns the file declaring s's function as the variable name,
// under an import block naming each path s's imports hold once.
func functionFile(name string, s source) string {
	var b strings.Builder
	b.WriteString("package main\n\n")
	for j, path := range s.imports {
		if slices.Contains(s.imports[:j], path) {
			continue
		}
		fmt.Fprintf(&b, "import %s\n", strconv.Quote(path))
	}
	fmt.Fprintf(&b, "\nvar %s = %s\n", name, s.fn)
	return b.String()
}

// checkEmitted checks one emitCase's answer got against e's Mapping, as the
// package doc's Emitter check states. A lexical Parse rejects with no
// *xsderr.Error is the round-trip and invalid checks' to report.
func checkEmitted(r reporter, e emission, c emitCase, got emitResult) {
	r.Helper()
	typ := e.tv.typ.Display()
	_, perr := e.m.Parse(c.lexical, nil)
	if perr != nil {
		rule, ok := xsderr.RuleOf(perr)
		if gotRule, gotOK := got.rule(); !ok || (gotOK && gotRule == string(rule)) {
			return
		}
		r.Errorf("%s: Emit's function for %s returns %s on %q; want an *xsderr.Error of rule %s, the rule Parse rejects it with, which value.Emitter's Emit requires", typ, e.target, got.describe(), c.lexical, rule)
		return
	}
	if _, ok := got.rule(); ok {
		r.Errorf("%s: Emit's function for %s returns %s on %q, which Parse accepts; want a nil or plain error, which value.Emitter's Emit requires", typ, e.target, got.describe(), c.lexical)
		return
	}
	if got.Value != nil && *got.Value != c.lexical {
		r.Errorf("%s: Emit's function for string returns %q on %q; want the lexical itself, which value.Emitter's Emit requires for target string", typ, *got.Value, c.lexical)
	}
	if c.canonical == nil || got.Appended == nil || *got.Appended == *c.canonical {
		return
	}
	r.Errorf("%s: EmitAppend's function for %s writes %q for the value of %q; want %q, its canonical form, which value.Emitter's EmitAppend requires", typ, e.target, *got.Appended, c.lexical, *c.canonical)
}
