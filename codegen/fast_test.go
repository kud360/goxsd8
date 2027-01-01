package codegen

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin"
	"github.com/kud360/goxsd8/builtin/native"
	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/internal/fastdecline"
	"github.com/kud360/goxsd8/internal/goshape"
	"github.com/kud360/goxsd8/loader"
	xsdparser "github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xpath"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// fastGoldens are the committed golden packages of the fast emission but
// TestFastGoldenImported's two, each under internal/fastpath, whose
// differential_test.go holds its functions to codec.Decode, and its AppendN
// entries, where it has any, to codec.Append, each with the directory
// holding its schema document <package>.xsd: the package's own, but for
// order's, README's testdata/readme/order.xsd, read in place; and with the
// Backend Generate writes it under, which its differential_test.go holds it
// to codec's paths under.
var fastGoldens = []struct {
	pkg, documents string
	backend        value.Backend
}{
	{"boolean", filepath.Join("internal", "fastpath", "boolean"), strict.New()},
	{"integers", filepath.Join("internal", "fastpath", "integers"), strict.New()},
	{"order", filepath.Join("..", "testdata", "readme"), strict.New()},
	{"toggles", filepath.Join("internal", "fastpath", "toggles"), strict.New()},
	{"readings", filepath.Join("internal", "fastpath", "readings"), strict.New()},
	{"scores", filepath.Join("internal", "fastpath", "scores"), strict.New()},
	{"pair", filepath.Join("internal", "fastpath", "pair"), strict.New()},
	{"uses", filepath.Join("internal", "fastpath", "uses"), strict.New()},
	{"occurs", filepath.Join("internal", "fastpath", "occurs"), strict.New()},
	{"lists", filepath.Join("internal", "fastpath", "lists"), strict.New()},
	{"bignums", filepath.Join("internal", "fastpath", "bignums"), strict.New()},
	{"sequences", filepath.Join("internal", "fastpath", "sequences"), strict.New()},
	{"nativeints", filepath.Join("internal", "fastpath", "nativeints"), native.New()},
	{"texts", filepath.Join("internal", "fastpath", "texts"), strict.New()},
	{"temporals", filepath.Join("internal", "fastpath", "temporals"), strict.New()},
	{"binaries", filepath.Join("internal", "fastpath", "binaries"), strict.New()},
	{"floats", filepath.Join("internal", "fastpath", "floats"), strict.New()},
	{"uris", filepath.Join("internal", "fastpath", "uris"), strict.New()},
	{"durations", filepath.Join("internal", "fastpath", "durations"), strict.New()},
	{"patterns", filepath.Join("internal", "fastpath", "patterns"), strict.New()},
	{"empties", filepath.Join("internal", "fastpath", "empties"), strict.New()},
	{"nested", filepath.Join("internal", "fastpath", "nested"), strict.New()},
	{"wildcards", filepath.Join("internal", "fastpath", "wildcards"), strict.New()},
	{"choices", filepath.Join("internal", "fastpath", "choices"), strict.New()},
	{"unions", filepath.Join("internal", "fastpath", "unions"), strict.New()},
	{"qnames", filepath.Join("internal", "fastpath", "qnames"), strict.New()},
	{"anytypes", filepath.Join("internal", "fastpath", "anytypes"), strict.New()},
	{"unionfaults", filepath.Join("internal", "fastpath", "unionfaults"), faulting()},
	{"uniques", filepath.Join("internal", "fastpath", "uniques"), strict.New()},
	{"groups", filepath.Join("internal", "fastpath", "groups"), strict.New()},
	{"bounds", filepath.Join("internal", "fastpath", "bounds"), strict.New()},
	{"specials", filepath.Join("internal", "fastpath", "specials"), strict.New()},
	{"precisions", filepath.Join("internal", "fastpath", "precisions"), strict.New()},
	{"substitutions", filepath.Join("internal", "fastpath", "substitutions"), strict.New()},
	{"alls", filepath.Join("internal", "fastpath", "alls"), strict.New()},
	{"nestedalls", filepath.Join("internal", "fastpath", "nestedalls"), strict.New()},
	{"recursions", filepath.Join("internal", "fastpath", "recursions"), strict.New()},
	{"nillables", filepath.Join("internal", "fastpath", "nillables"), strict.New()},
	{"simplecontents", filepath.Join("internal", "fastpath", "simplecontents"), strict.New()},
	{"identities", filepath.Join("internal", "fastpath", "identities"), strict.New()},
	{"seqwildcards", filepath.Join("internal", "fastpath", "seqwildcards"), strict.New()},
	{"opencontents", filepath.Join("internal", "fastpath", "opencontents"), strict.New()},
	{"supplied", filepath.Join("internal", "fastpath", "supplied"), strict.New()},
	{"alternatives", filepath.Join("internal", "fastpath", "alternatives"), strict.New()},
	{"slots", filepath.Join("internal", "fastpath", "slots"), strict.New()},
	{"constraints", filepath.Join("internal", "fastpath", "constraints"), strict.New()},
	{"mixed", filepath.Join("internal", "fastpath", "mixed"), strict.New()},
	{"heldlists", filepath.Join("internal", "fastpath", "heldlists"), strict.New()},
	{"heldnames", filepath.Join("internal", "fastpath", "heldnames"), strict.New()},
	{"rawmatches", filepath.Join("internal", "fastpath", "rawmatches"), strict.New()},
	{"assertions", filepath.Join("internal", "fastpath", "assertions"), strict.New()},
	{"matches", filepath.Join("internal", "fastpath", "matches"), strict.New()},
	{"noparticles", filepath.Join("internal", "fastpath", "noparticles"), strict.New()},
	{"heldgroups", filepath.Join("internal", "fastpath", "heldgroups"), strict.New()},
	{"sealedrefs", filepath.Join("internal", "fastpath", "sealedrefs"), strict.New()},
	{"fixedunions", filepath.Join("internal", "fastpath", "fixedunions"), strict.New()},
	{"typetables", filepath.Join("internal", "fastpath", "typetables"), strict.New()},
	{"unionitems", filepath.Join("internal", "fastpath", "unionitems"), strict.New()},
	{"fixedlists", filepath.Join("internal", "fastpath", "fixedlists"), strict.New()},
	{"scopedunions", filepath.Join("internal", "fastpath", "scopedunions"), strict.New()},
	{"samenames", filepath.Join("internal", "fastpath", "samenames"), strict.New()},
	{"childcounts", filepath.Join("internal", "fastpath", "childcounts"), strict.New()},
	{"branchkeys", filepath.Join("internal", "fastpath", "branchkeys"), strict.New()},
	{"childkeys", filepath.Join("internal", "fastpath", "childkeys"), strict.New()},
	{"skipkeys", filepath.Join("internal", "fastpath", "skipkeys"), strict.New()},
	{"valuekeys", filepath.Join("internal", "fastpath", "valuekeys"), strict.New()},
	{"xsiuses", filepath.Join("internal", "fastpath", "xsiuses"), strict.New()},
}

// faultingEmitter's Emit answers for bool, float64 and int32 alone, with the
// function Emitter writes but that it returns a plain error, a conversion fault
// the value.Emitter contract admits, for each value v the Go condition on is true
// of; its EmitAppend answers ok false for every target.
type faultingEmitter struct {
	value.Emitter
	on string
}

func (e faultingEmitter) Emit(target reflect.Type) (string, []string, bool) {
	fn, imports, ok := e.Emitter.Emit(target)
	if !ok || !slices.Contains([]reflect.Type{reflect.TypeFor[bool](), reflect.TypeFor[float64](), reflect.TypeFor[int32]()}, target) {
		return "", nil, false
	}
	return fmt.Sprintf("func(lexical []byte) (%[1]s, error) {\n\tv, err := %[2]s(lexical)\n\tif err == nil && %[3]s {\n\t\treturn v, errors.New(\"no %[1]s reads maybe\")\n\t}\n\treturn v, err\n}", target, fn, e.on), append(imports, "errors"), true
}

func (faultingEmitter) EmitAppend(reflect.Type) (string, []string, bool) {
	return "", nil, false
}

// faulting is strict but for xs:boolean, xs:double and xs:decimal, whose
// Mappings keep strict's Parse, render every boolean, and the number 3, "maybe"
// by their Canonical, and have a faultingEmitter on those values: the backend
// unionfaults' differential_test.go states again, under which a union's variant
// chain and a {test}'s cast return an error that is no rejection.
func faulting() value.Backend {
	backend := strict.New()
	for _, f := range []struct {
		local, on string
		forms     []string
	}{
		{"boolean", "true", []string{"true", "false"}},
		{"double", "v == 3", []string{"3.0E0"}},
		{"decimal", "v == 3", []string{"3"}},
	} {
		backend = value.Override(backend, editedBackend{f.local, func(m value.Mapping) value.Mapping {
			canonical := m.Canonical
			m.Canonical = func(v value.Value) (string, error) {
				form, err := canonical(v)
				if slices.Contains(f.forms, form) {
					return "maybe", err
				}
				return form, err
			}
			m.Emitter = faultingEmitter{m.Emitter, f.on}
			return m
		}})
	}
	return backend
}

// TestFastGolden byte-compares the xsd_gen.go and xsd_fast_gen.go Generate
// writes for each of fastGoldens' schema documents, under its backend, with
// the files committed there (the codec.TestDecodeReadmeOrder pattern), and
// with -update rewrites them first.
func TestFastGolden(t *testing.T) {
	for _, g := range fastGoldens {
		pkg := g.pkg
		golden := filepath.Join("internal", "fastpath", pkg)
		document := pkg + ".xsd"
		schema, err := xsdparser.Parse(document, xsdparser.WithResolver(loader.Dir(g.documents)))
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(moduleTempDir(t), pkg)
		generateOne(t, Target{Schema: schema, Dir: dir, Package: pkg, Backend: g.backend})
		compareGolden(t, document, dir, golden)
	}
}

// compareGolden byte-compares the xsd_gen.go and xsd_fast_gen.go Generate wrote
// into dir for document with those committed in golden, and with -update rewrites
// the committed ones first.
func compareGolden(t *testing.T, document, dir, golden string) {
	t.Helper()
	for _, name := range []string{fileName, fastFileName} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(golden, name)
		if *update {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("Generate writes for %s, which %s must hold byte for byte:\n%s", document, path, got)
		}
	}
}

// TestFastGoldenImported byte-compares, as TestFastGolden does, the two golden
// packages of one Generate call, whose documents lie in importedunions:
// sharedunions, and importedunions, which imports it and whose
// differential_test.go holds the functions of both to codec.Decode. The
// temporary module is named as the packages' directory is in this one, so that
// the import path the second is written with is the committed first's.
func TestFastGoldenImported(t *testing.T) {
	fastpath := filepath.Join("internal", "fastpath")
	dir := t.TempDir()
	write(t, filepath.Join(dir, "go.mod"), "module github.com/kud360/goxsd8/codegen/internal/fastpath\n")
	pkgs := []string{"sharedunions", "importedunions"}
	targets := make([]Target, len(pkgs))
	for i, pkg := range pkgs {
		schema, err := xsdparser.Parse(pkg+".xsd", xsdparser.WithResolver(loader.Dir(filepath.Join(fastpath, "importedunions"))))
		if err != nil {
			t.Fatal(err)
		}
		targets[i] = Target{Schema: schema, Dir: filepath.Join(dir, pkg), Package: pkg, Backend: strict.New()}
	}
	generateAll(t, targets)
	for i, pkg := range pkgs {
		compareGolden(t, pkg+".xsd", targets[i].Dir, filepath.Join(fastpath, pkg))
	}
}

// fastSource runs Generate on schema with Backend b, into a new directory of
// a moduleTempDir, and returns the xsd_fast_gen.go it wrote, nil where it
// wrote none.
func fastSource(t *testing.T, schema *xsd.Schema, b value.Backend) []byte {
	t.Helper()
	dir := filepath.Join(moduleTempDir(t), "p")
	generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: b})
	src, err := os.ReadFile(filepath.Join(dir, fastFileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return src
}

// emitterBackend is a value.Backend mapping the builtin local alone, with
// strict's Parse and Canonical for it and emitter as its Emitter.
type emitterBackend struct {
	local   string
	emitter value.Emitter
}

func (b emitterBackend) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if typ != (xsd.QName{Space: xsd.XMLSchemaNS, Local: b.local}) {
		return value.Mapping{}, false
	}
	m, _ := strict.New().Mapping(typ)
	m.Emitter = b.emitter
	return m, true
}

// editedBackend is a value.Backend mapping the builtin local alone, where
// strict maps it, with strict's Mapping for it, Emitter included, as edit
// changes it; a type strict leaves to a primitive's mapping, xs:int among
// them, is edited through that primitive's local. It differs from
// emitterBackend, which replaces the Emitter alone, in changing Parse or
// Canonical under a kept Emitter, or under a replaced one as faulting's
// edit does, a Mapping the value.Mapping doc forbids building and the only
// one that reaches enumStageOf's declines a strict item's Emitter does not
// reach first.
type editedBackend struct {
	local string
	edit  func(value.Mapping) value.Mapping
}

func (b editedBackend) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if typ != (xsd.QName{Space: xsd.XMLSchemaNS, Local: b.local}) {
		return value.Mapping{}, false
	}
	m, ok := strict.New().Mapping(typ)
	if !ok {
		return value.Mapping{}, false
	}
	return b.edit(m), true
}

// refusing is an edit of a Mapping whose Parse refuses lexical, returning
// with its error the value it gives 0, so a caller that reads that value past
// the error folds it, and parses every other lexical as before.
func refusing(lexical string) func(value.Mapping) value.Mapping {
	return func(m value.Mapping) value.Mapping {
		parse := m.Parse
		m.Parse = func(l string, ctx value.Context) (value.Value, error) {
			if l == lexical {
				v, _ := parse("0", ctx)
				return v, errors.New("refused")
			}
			return parse(l, ctx)
		}
		return m
	}
}

// refusingSecond returns an edit of a Mapping whose Parse, counted across the
// Mappings one edit gives, refuses each second lexical and parses every other as
// before: one that breaks the value.Mapping contract, since a pure Parse answers
// one lexical alike each time.
func refusingSecond() func(value.Mapping) value.Mapping {
	second := true
	return func(m value.Mapping) value.Mapping {
		parse := m.Parse
		m.Parse = func(l string, ctx value.Context) (value.Value, error) {
			second = !second
			if second {
				return nil, errors.New("refused")
			}
			return parse(l, ctx)
		}
		return m
	}
}

// canonicalBy is an edit of a Mapping whose Canonical is canonical.
func canonicalBy(canonical func(value.Value) (string, error)) func(value.Mapping) value.Mapping {
	return func(m value.Mapping) value.Mapping {
		m.Canonical = canonical
		return m
	}
}

// canonicalOf is an edit of a Mapping whose Canonical answers form for every
// value.
func canonicalOf(form string) func(value.Mapping) value.Mapping {
	return canonicalBy(func(value.Value) (string, error) { return form, nil })
}

// opaque is a value Parse wraps by unordered: it carries no value.Ordered,
// nor any other method a facet reads a value by, so a facet that reads it
// faults, which is no verdict.
type opaque struct{ v value.Value }

// unordered is an edit of a Mapping whose Parse wraps each value it gives in
// an opaque and whose Canonical unwraps an opaque before writing it as
// before.
func unordered(m value.Mapping) value.Mapping {
	parse, canonical := m.Parse, m.Canonical
	m.Parse = func(l string, ctx value.Context) (value.Value, error) {
		v, err := parse(l, ctx)
		return opaque{v}, err
	}
	m.Canonical = func(v value.Value) (string, error) {
		if o, ok := v.(opaque); ok {
			return canonical(o.v)
		}
		return canonical(v)
	}
	return m
}

// leadingZero is an edit of strict's xs:decimal Mapping whose Canonical
// writes a 0 before the canonical forms 1 and 1.5, which neither
// canonicalInteger nor canonicalDecimal matches, and writes every other value
// as strict does.
func leadingZero(t *testing.T) func(value.Mapping) value.Mapping {
	t.Helper()
	decimal, ok := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"})
	if !ok {
		t.Fatal("strict maps no xs:decimal")
	}
	return canonicalBy(func(v value.Value) (string, error) {
		form, err := decimal.Canonical(v)
		if form == "1" || form == "1.5" {
			return "0" + form, err
		}
		return form, err
	})
}

// fixedEmitter's Emit answers every target with fn and imports, ok exactly
// when fn is not empty, and its EmitAppend answers ok false for every target.
type fixedEmitter struct {
	fn      string
	imports []string
}

func (e fixedEmitter) Emit(reflect.Type) (string, []string, bool) {
	return e.fn, e.imports, e.fn != ""
}

func (fixedEmitter) EmitAppend(reflect.Type) (string, []string, bool) {
	return "", nil, false
}

// scopedEmitter is a value.ScopedEmitter whose EmitScoped answers as scoped's
// Emit does, and whose Emit answers a function literal for every target, so
// that a leaf asking it for Emit's function in place of EmitScoped's admits
// where EmitScoped declines.
type scopedEmitter struct{ scoped fixedEmitter }

func (scopedEmitter) Emit(reflect.Type) (string, []string, bool) {
	return "func(lexical []byte) (struct { Space string; Local string }, error) { return struct { Space string; Local string }{}, nil }", nil, true
}

func (scopedEmitter) EmitAppend(reflect.Type) (string, []string, bool) {
	return "", nil, false
}

func (e scopedEmitter) EmitScoped(target reflect.Type) (string, []string, bool) {
	return e.scoped.Emit(target)
}

// namedBackend is a value.Backend mapping name alone, with mapping. It
// differs from plusBackend, which also maps a name alone, in taking the
// Mapping whole rather than building one from strict's xs:decimal.
type namedBackend struct {
	name    xsd.QName
	mapping value.Mapping
}

func (b namedBackend) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if typ != b.name {
		return value.Mapping{}, false
	}
	return b.mapping, true
}

// userDate is a value.Backend mapping the user type u alone, with strict's
// xs:date Parse, canonical as its Canonical, and an Emitter whose Emit answers
// the date struct with strict's function for it and whose EmitAppend answers
// none; every other type it maps as strict does.
func userDate(t *testing.T, canonical func(value.Value) (string, error)) value.Backend {
	t.Helper()
	m, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "date"})
	target, ok := goshape.AtomicDate.Struct()
	if !ok {
		t.Fatal("goshape gives xs:date no datatype struct")
	}
	fn, _, ok := m.Emitter.Emit(target)
	if !ok {
		t.Fatal("strict's xs:date Emitter emits nothing for its struct")
	}
	m = canonicalBy(canonical)(m)
	m.Emitter = fixedEmitter{fn, nil}
	return value.Override(strict.New(), namedBackend{xsd.QName{Local: "u"}, m})
}

// boolFunction is the function strict's xs:boolean Emitter emits for bool.
func boolFunction(t *testing.T) string {
	t.Helper()
	m, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "boolean"})
	fn, _, ok := m.Emitter.Emit(reflect.TypeFor[bool]())
	if !ok {
		t.Fatal("strict's xs:boolean Emitter emits nothing for bool")
	}
	return fn
}

// TestEmitFastNone pins the declarations fastFunction emits no function for,
// a gate of its doc per row: Generate writes no fast file for a schema holding
// only such declarations.
func TestEmitFastNone(t *testing.T) {
	const b = `<xs:element name="b" type="xs:boolean"/>`
	fn := boolFunction(t)
	unselected := tabledX(`type="P"><xs:alternative test="@k='a'" type="PC"/>`, `<xs:any notQName="rX"/>`)
	for _, tc := range []struct {
		name, body string
		backend    value.Backend
	}{
		{"abstract", `<xs:element name="b" type="xs:boolean" abstract="true"/>`, strict.New()},
		{"nillable fixed", `<xs:element name="b" type="xs:yearMonthDuration" nillable="true" fixed="P0M"/>`, strict.New()},
		// xsi:nil is read by xs:boolean's own Emitter's function.
		{"nillable, no xs:boolean Emitter", `<xs:element name="s" type="xs:string" nillable="true"/>`, value.Override(strict.New(), emitterBackend{local: "boolean"})},
		{"nillable child, no xs:boolean Emitter", elementOnlyDecl("", `<xs:element name="i" type="xs:string" nillable="true"/>`, ""), value.Override(strict.New(), emitterBackend{local: "boolean"})},
		{"fixed", `<xs:element name="b" type="xs:yearMonthDuration" fixed="P0M"/>`, strict.New()},
		{"scoped default", `<xs:element name="q" type="xs:QName" default="xs:int"/>`, strict.New()},
		{"key", `<xs:element name="b" type="xs:boolean"><xs:key name="k"><xs:selector xpath="."/><xs:field xpath="@x"/></xs:key></xs:element>`, strict.New()},
		{"keyref", `<xs:element name="b" type="xs:boolean"><xs:key name="k"><xs:selector xpath="."/><xs:field xpath="."/></xs:key><xs:keyref name="r" refer="k"><xs:selector xpath="."/><xs:field xpath="."/></xs:keyref></xs:element>`, strict.New()},
		{"governing types", `<xs:element name="t" type="xs:boolean"><xs:alternative test="'a' = @x" type="bt"/></xs:element><xs:simpleType name="bt"><xs:restriction base="xs:boolean"/></xs:simpleType>`, strict.New()},
		{"list pattern RE2 rejects", restrictList("xs:int", `<xs:pattern value="((\d{100}){100}){100}"/>`), strict.New()},
		{"list pattern Translate refuses", restrictList("xs:int", `<xs:pattern value="\d{0,2000}"/>`), strict.New()},
		{"list enumeration item refused", restrictList("xs:int", `<xs:enumeration value="1 2"/>`), value.Override(strict.New(), editedBackend{"decimal", refusing("2")})},
		{"list enumeration no Canonical", restrictList("xs:boolean", `<xs:enumeration value="true"/>`), value.Override(strict.New(), editedBackend{"boolean", canonicalBy(nil)})},
		{"list enumeration Canonical fails", restrictList("xs:boolean", `<xs:enumeration value="true"/>`), value.Override(strict.New(), editedBackend{"boolean", canonicalBy(func(value.Value) (string, error) { return "true", errors.New("no canonical form") })})},
		{"list enumeration bool form", restrictList("xs:boolean", `<xs:enumeration value="true"/>`), value.Override(strict.New(), editedBackend{"boolean", canonicalOf("1")})},
		{"list enumeration integer form", restrictList("xs:integer", `<xs:enumeration value="1"/>`), value.Override(strict.New(), editedBackend{"decimal", canonicalOf("+1")})},
		{"list enumeration decimal form", restrictList("xs:decimal", `<xs:enumeration value="1.5"/>`), value.Override(strict.New(), editedBackend{"decimal", canonicalOf("1.50")})},
		{"list enumeration int range", restrictList("xs:int", `<xs:enumeration value="1"/>`), value.Override(strict.New(), editedBackend{"decimal", canonicalOf("99999999999")})},
		{"list assertion", restrictList("xs:int", `<xs:assertion test="count($value) gt 0"/>`), strict.New()},
		{"list length overflows", restrictList("xs:int", `<xs:length value="99999999999999999999"/>`), strict.New()},
		{"list of string pattern Translate refuses", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType>` + refusedString + `</xs:simpleType></xs:list></xs:simpleType></xs:element>`, strict.New()},
		{"list of ID", restrictList("xs:ID", ""), strict.New()},
		{"list of IDREF", restrictList("xs:IDREF", ""), strict.New()},
		{"IDREFS", `<xs:element name="l" type="xs:IDREFS"/>`, strict.New()},
		{"list nil Emitter", restrictList("xs:boolean", ""), emitterBackend{local: "boolean"}},
		{"nil Emitter", b, emitterBackend{local: "boolean"}},
		{"ID", `<xs:element name="s" type="xs:ID"/>`, strict.New()},
		{"IDREF", `<xs:element name="s" type="xs:IDREF"/>`, strict.New()},
		{"IDREF restriction", restrict("xs:IDREF", `<xs:maxLength value="3"/>`), strict.New()},
		{"string pattern RE2 rejects", restrict("xs:string", `<xs:pattern value="((\d{100}){100}){100}"/>`), strict.New()},
		{"string pattern Translate refuses", `<xs:element name="i"><xs:simpleType>` + refusedString + `</xs:simpleType></xs:element>`, strict.New()},
		{"NCName pattern Translate refuses", restrict("xs:NCName", `<xs:pattern value="\d{0,2000}"/>`), strict.New()},
		{"string enumeration member refused", restrict("xs:string", `<xs:enumeration value="a"/>`), value.Override(strict.New(), editedBackend{"string", refusing("a")})},
		{"string assertion", restrict("xs:string", `<xs:assertion test="true()"/>`), strict.New()},
		{"string length overflows", restrict("xs:string", `<xs:maxLength value="99999999999999999999"/>`), strict.New()},
		{"boolean pattern Translate refuses", restrict("xs:boolean", `<xs:pattern value="\d{0,2000}"/>`), strict.New()},
		{"assertion", `<xs:element name="a"><xs:simpleType><xs:restriction base="xs:boolean"><xs:assertion test="$value"/></xs:restriction></xs:simpleType></xs:element>`, strict.New()},
		{"QName Emitter no ScopedEmitter", `<xs:element name="k" type="xs:QName"/>`, value.Override(strict.New(), emitterBackend{"QName", fixedEmitter{fn, nil}})},
		{"Emit declines", b, value.Override(strict.New(), emitterBackend{"boolean", fixedEmitter{}})},
		{"foreign import", b, value.Override(strict.New(), emitterBackend{"boolean", fixedEmitter{fn, []string{"example.com/x"}}})},
		{"no function literal", b, value.Override(strict.New(), emitterBackend{"boolean", fixedEmitter{"parseB", nil}})},
		{"int enumeration member refused", restrictInt(`<xs:enumeration value="1"/>`), value.Override(strict.New(), editedBackend{"decimal", refusing("1")})},
		{"int enumeration member form", restrictInt(`<xs:enumeration value="1"/>`), value.Override(strict.New(), editedBackend{"decimal", leadingZero(t)})},
		{"decimal enumeration member form", restrict("xs:decimal", `<xs:enumeration value="1.5"/>`), value.Override(strict.New(), editedBackend{"decimal", leadingZero(t)})},
		{"decimal enumeration no Canonical", restrict("xs:decimal", `<xs:enumeration value="1.5"/>`), value.Override(strict.New(), editedBackend{"decimal", canonicalBy(nil)})},
		{"decimal enumeration Canonical fails", restrict("xs:decimal", `<xs:enumeration value="1.5"/>`), value.Override(strict.New(), editedBackend{"decimal", canonicalBy(func(value.Value) (string, error) { return "1.5", errors.New("no canonical form") })})},
		{"int totalDigits past int32", restrictInt(`<xs:totalDigits value="2147483648"/>`), strict.New()},
		{"int assertion", restrictInt(`<xs:assertion test="$value gt 1.5"/>`), strict.New()},
		{"int pattern Translate refuses", restrictInt(`<xs:pattern value="\d{0,2000}"/>`), strict.New()},
		{"int pattern RE2 rejects", restrictInt(`<xs:pattern value="((\d{100}){100}){100}"/>`), strict.New()},
		{"string leaf nil Emitter", elementOnlyDecl("", child, attribute), value.Override(strict.New(), emitterBackend{local: "string"})},
		{"string leaf Emit declines", elementOnlyDecl("", child, attribute), value.Override(strict.New(), emitterBackend{"string", fixedEmitter{}})},
		{"string leaf foreign import", elementOnlyDecl("", child, attribute), value.Override(strict.New(), emitterBackend{"string", fixedEmitter{stringFunction(t), []string{"example.com/x"}}})},
		{"string leaf no function literal", elementOnlyDecl("", child, attribute), value.Override(strict.New(), emitterBackend{"string", fixedEmitter{"parseS", nil}})},
		{"abstract type", `<xs:element name="o" type="T"/><xs:complexType name="T" abstract="true"><xs:sequence>` + child + `</xs:sequence>` + attribute + `</xs:complexType>`, strict.New()},
		// The mixed fixed rows fail each where mixedConstraint's decline is dropped.
		{"mixed fixed", `<xs:element name="o" fixed="a"><xs:complexType mixed="true"><xs:sequence minOccurs="0">` + child + `</xs:sequence></xs:complexType></xs:element>`, strict.New()},
		{"assertion on complex", elementOnlyDecl("", child, attribute+`<xs:assert test="in-scope-prefixes(.) = 'a'"/>`), strict.New()},
		// The open content row fails where openContentOf admits a strict
		// wildcard of no match, and the two after it where sequenceOf admits
		// one beside a content sequence not spliced.
		{"open content", `<xs:element name="o"><xs:complexType><xs:openContent><xs:any notQName="o"/></xs:openContent><xs:sequence>` + child + `</xs:sequence>` + attribute + `</xs:complexType></xs:element>`, strict.New()},
		{"open content beside a held sequence", openDecl(`<xs:sequence minOccurs="0">` + child + `</xs:sequence>`), strict.New()},
		{"open content beside a flattened sequence", openDecl(`<xs:sequence maxOccurs="2">` + child + `</xs:sequence>`), strict.New()},
		{"type table error", `<xs:element name="b" type="xs:boolean"><xs:alternative test="true()" type="xs:error"/></xs:element>`, strict.New()},
		{"abstract type one member", `<xs:element name="o" type="T"/><xs:complexType name="T" abstract="true"><xs:sequence>` + child + `</xs:sequence>` + attribute + `</xs:complexType><xs:complexType name="M"><xs:complexContent><xs:restriction base="T"><xs:sequence>` + child + `</xs:sequence>` + attribute + `</xs:restriction></xs:complexContent></xs:complexType>`, strict.New()},
		{"empty content abstract type one member", `<xs:element name="o" type="T"/><xs:complexType name="T" abstract="true">` + attribute + `</xs:complexType><xs:complexType name="M"><xs:complexContent><xs:restriction base="T">` + attribute + `</xs:restriction></xs:complexContent></xs:complexType>`, strict.New()},
		{"empty content assertion", emptyDecl(attribute + `<xs:assert test="in-scope-prefixes(.) = 'a'"/>`), strict.New()},
		// A decode function of either would decide an element without xsi:nil,
		// which the use charges (cvc-complex-type clause 3).
		{"required xsi:nil use", emptyDecl(attribute + nilUse(`use="required"`)), strict.New()},
		{"nillable required xsi:nil use", strings.Replace(emptyDecl(attribute+nilUse(`use="required"`)), `name="o"`, `name="o" nillable="true"`, 1), strict.New()},
		{"empty content attribute pattern Translate refuses", emptyDecl(attributeOf(refusedString)), strict.New()},
		{"empty content attribute boolean nil Emitter", emptyDecl(boolAttribute), value.Override(strict.New(), emitterBackend{local: "boolean"})},
		// The choice rows fail each under its own mutation: empty choice under
		// dropping choiceOf's {particles} test, choice open content its {open
		// content} test; and choice assertion under ignoring a bare choice's
		// attributeUsesOf decline, and it and held choice assertion under dropping
		// attributeUsesOf's TypeAssertionForm return.
		{"empty choice", choiceDecl("", "", ""), strict.New()},
		{"choice mixed fixed", `<xs:element name="o" fixed="a"><xs:complexType mixed="true"><xs:choice minOccurs="0">` + child + `</xs:choice></xs:complexType></xs:element>`, strict.New()},
		{"choice open content", `<xs:element name="o"><xs:complexType><xs:openContent><xs:any/></xs:openContent><xs:choice>` + child + `</xs:choice></xs:complexType></xs:element>`, strict.New()},
		{"choice assertion", choiceDecl("", child, `<xs:assert test="in-scope-prefixes(.) = 'a'"/>`), strict.New()},
		{"held choice assertion", choiceDecl("", child, attribute+`<xs:assert test="in-scope-prefixes(.) = 'a'"/>`), strict.New()},
		{"second particle scoped default", elementOnlyDecl("", child+`<xs:element name="j" type="xs:QName" maxOccurs="unbounded" default="xs:int"/>`, attribute), strict.New()},
		{"second particle type table", elementOnlyDecl("", child+`<xs:element name="j" type="xs:int" maxOccurs="unbounded"><xs:alternative test="'a' = @x" type="xs:short"/></xs:element>`, attribute), strict.New()},
		{"second particle pattern Translate refuses", elementOnlyDecl("", child+`<xs:element name="j" maxOccurs="unbounded"><xs:simpleType>`+refusedString+`</xs:simpleType></xs:element>`, attribute), strict.New()},
		{"wildcard beside a particle", elementOnlyDecl("", strictOther+child, ""), strict.New()},
		{"wildcard minOccurs 0", elementOnlyDecl("", `<xs:any processContents="strict" notQName="o" minOccurs="0"/>`, ""), strict.New()},
		{"wildcard maxOccurs 2", elementOnlyDecl("", `<xs:any processContents="strict" notQName="o" maxOccurs="2"/>`, ""), strict.New()},
		{"wildcard maxOccurs unbounded", elementOnlyDecl("", `<xs:any processContents="strict" notQName="o" maxOccurs="unbounded"/>`, ""), strict.New()},
		{"wildcard lax named base", laxBase + `<xs:element name="o">` + strings.Replace(laxRestriction, laxAny, laxOther, 1) + `</xs:element>`, strict.New()},
		{"wildcard attribute use", idDecl + elementOnlyDecl("", strictAny, attribute), strict.New()},
		{"wildcard attribute wildcard", idDecl + elementOnlyDecl("", strictAny, `<xs:anyAttribute/>`), strict.New()},
		{"wildcard assertion", idDecl + elementOnlyDecl("", strictAny, `<xs:assert test="in-scope-prefixes(.) = 'a'"/>`), strict.New()},
		{"wildcard mixed", idDecl + elementOnlyDecl(` mixed="true"`, strictAny, ""), strict.New()},
		{"wildcard anyType's shape", `<xs:complexType name="U" mixed="true"><xs:sequence><xs:any processContents="lax" minOccurs="0" maxOccurs="unbounded"/></xs:sequence><xs:anyAttribute processContents="lax"/></xs:complexType><xs:element name="o" type="U"/>`, strict.New()},
		{"wildcard open content", idDecl + `<xs:element name="o"><xs:complexType><xs:openContent><xs:any/></xs:openContent><xs:sequence>` + strictAny + `</xs:sequence></xs:complexType></xs:element>`, strict.New()},
		{"wildcard sequence occurs twice", `<xs:element name="o"><xs:complexType><xs:sequence maxOccurs="2">` + strictOther + `</xs:sequence></xs:complexType></xs:element>`, strict.New()},
		{"wildcard nested", nestedDecl(`<xs:sequence>` + strictOther + `</xs:sequence>`), strict.New()},
		{"wildcard notQName defined", idDecl + elementOnlyDecl("", `<xs:any processContents="strict" notQName="##defined"/>`, ""), strict.New()},
		{"wildcard other", idDecl + elementOnlyDecl("", `<xs:any processContents="strict" namespace="##other"/>`, ""), strict.New()},
		{"wildcard match complex alone", `<xs:element name="x"><xs:complexType><xs:sequence>` + child + `</xs:sequence><xs:assert test="in-scope-prefixes(.) = 'a'"/></xs:complexType></xs:element>` + elementOnlyDecl("", strictOther, ""), strict.New()},
		// z's one match is x, x's is y and y's is as, which no DecodeN reads, so
		// none is a match and none gets a DecodeN, whichever comes first: ending
		// admissionOf after one round leaves x a match of z's.
		{"wildcard matches of matches that decline", chainDecls[0] + chainDecls[1] + chainDecls[2] + chainDecls[3], strict.New()},
		{"wildcard matches of matches that decline, reversed", chainDecls[3] + chainDecls[2] + chainDecls[1] + chainDecls[0], strict.New()},
		// b, which no wildcard here admits, is dropped in the round as is: asking
		// again only what matches the first a round drops leaves y a match of x's.
		{"wildcard matches of matches that decline, behind another", strings.Replace(chainDecls[3], `name="as"`, `name="b"`, 1) + strings.ReplaceAll(chainDecls[0]+chainDecls[1]+chainDecls[2]+chainDecls[3], `notQName="`, `notQName="b `), strict.New()},
		// Each wildcard of the chain stands at the third nested level, in the
		// second in a type that reaches itself: nestedTable.without reading the
		// wildcards a type's own particles are, and none below them, leaves z, x
		// and y, each asked again, the types of the round before.
		{"wildcard matches of matches that decline, at the third nested level", deepChain(`<xs:sequence>`, `</xs:sequence>`), strict.New()},
		{"wildcard matches of matches that decline, in a type that reaches itself", deepChain(`<xs:sequence><xs:element name="r" type="%[1]sT" minOccurs="0"/><xs:element name="s"><xs:complexType><xs:sequence>`, `</xs:sequence></xs:complexType></xs:element></xs:sequence>`), strict.New()},
		// as is dropped where rX's X, whose k has a {type table}, stands admitted
		// by it, the wildcard of PQ, which no slot of that table selects and an
		// xsi:type alone names, matching as: nestedTable.without reading the
		// wildcards of the types selected alone keeps X and gives rX a DecodeRX.
		{"wildcard match that declines, of a {type table}'s unselected type", unselected + mutualRoot("X") + chainDecls[3], strict.New()},
		{"wildcard match that declines, of a {type table}'s unselected type, reversed", chainDecls[3] + mutualRoot("X") + unselected, strict.New()},
		{"wildcard match IDREF alone", `<xs:element name="i" type="xs:IDREF"/>` + elementOnlyDecl("", strictOther, ""), strict.New()},
		{"wildcard match abstract alone", `<xs:element name="i" type="xs:ID" abstract="true"/>` + elementOnlyDecl("", strictOther, ""), strict.New()},
		{"wildcard match nillable IDREF alone", `<xs:element name="i" type="xs:IDREF" nillable="true"/>` + elementOnlyDecl("", strictOther, ""), strict.New()},
		{"wildcard match union alone", `<xs:element name="u"><xs:simpleType><xs:union memberTypes="xs:ID"/></xs:simpleType></xs:element>` + elementOnlyDecl("", strictOther, ""), strict.New()},
		{"wildcard entry withheld", idDecl + elementOnlyDecl("", strictAny, "") + `<xs:element name="decodeO"><xs:complexType><xs:sequence><xs:element name="z" type="xs:boolean"/></xs:sequence><xs:assert test="in-scope-prefixes(.) = 'a'"/></xs:complexType></xs:element>`, strict.New()},
		{"wildcard match list of IDREF alone", restrictList("xs:IDREF", "") + elementOnlyDecl("", strictOther, ""), strict.New()},
		{"wildcard match IDREFS alone", `<xs:element name="l" type="xs:IDREFS"/>` + elementOnlyDecl("", strictOther, ""), strict.New()},
		// The union's first variant is of role xs:ID, which a match may have, and
		// its second of xs:IDREF or xs:ENTITY, which none may.
		{"wildcard match list of union of ID and IDREF alone", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType><xs:union memberTypes="xs:ID xs:IDREF"/></xs:simpleType></xs:list></xs:simpleType></xs:element>` + elementOnlyDecl("", strictOther, ""), strict.New()},
		{"wildcard match list of union of ID and ENTITY alone", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType><xs:union memberTypes="xs:ID xs:ENTITY"/></xs:simpleType></xs:list></xs:simpleType></xs:element>` + elementOnlyDecl("", strictOther, ""), strict.New()},
		{"child string pattern Translate refuses", elementOnlyDecl("", childOf(refusedString), attribute), strict.New()},
		{"child fixed", elementOnlyDecl("", `<xs:element name="i" type="xs:yearMonthDuration" maxOccurs="unbounded" fixed="P0M"/>`, attribute), strict.New()},
		{"child type table", elementOnlyDecl("", `<xs:element name="i" type="xs:int" maxOccurs="unbounded"><xs:alternative test="'a' = @x" type="xs:short"/></xs:element>`, attribute), strict.New()},
		{"second attribute pattern Translate refuses", elementOnlyDecl("", child, attribute+`<xs:attribute name="l"><xs:simpleType>`+refusedString+`</xs:simpleType></xs:attribute>`), strict.New()},
		// README's order.xsd shape but for the xsi:nil use, which an AppendO
		// leaves unwritten (TestEmitFastAppendGates).
		{"required xsi:nil use beside one optional use", elementOnlyDecl("", child, attribute+nilUse(`use="required"`)), strict.New()},
		{"inheritable xsi:nil use", elementOnlyDecl("", child, attribute+nilUse(`inheritable="true"`)), strict.New()},
		{"attribute pattern Translate refuses", elementOnlyDecl("", child, attributeOf(refusedString)), strict.New()},
		{"child boolean pattern RE2 rejects", elementOnlyDecl("", childOf(`<xs:restriction base="xs:boolean"><xs:pattern value="((\d{100}){100}){100}"/></xs:restriction>`), attribute), strict.New()},
		{"attribute boolean pattern Translate refuses", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:boolean"><xs:pattern value="\d{0,2000}"/></xs:restriction>`)), strict.New()},
		{"child int assertion", elementOnlyDecl("", childOf(`<xs:restriction base="xs:int"><xs:assertion test="$value gt 1.5"/></xs:restriction>`), attribute), strict.New()},
		{"attribute int pattern Translate refuses", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:int"><xs:pattern value="\d{0,2000}"/></xs:restriction>`)), strict.New()},
		{"integer assertion", restrict("xs:integer", `<xs:assertion test="$value gt 1.5"/>`), strict.New()},
		{"integer pattern Translate refuses", restrict("xs:integer", `<xs:pattern value="\d{0,2000}"/>`), strict.New()},
		{"decimal assertion", restrict("xs:decimal", `<xs:assertion test="$value gt 0"/>`), strict.New()},
		{"decimal pattern Translate refuses", restrict("xs:decimal", `<xs:pattern value="\d{0,2000}"/>`), strict.New()},
		{"list of int pattern Translate refuses", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType><xs:restriction base="xs:int"><xs:pattern value="\d{0,2000}"/></xs:restriction></xs:simpleType></xs:list></xs:simpleType></xs:element>`, strict.New()},
		{"decimal fractionDigits past int32", restrict("xs:decimal", `<xs:fractionDigits value="2147483648"/>`), strict.New()},
		{"list of date enumeration canonical form refused", restrictList("xs:date", `<xs:enumeration value="2000-01-01-00:00"/>`), value.Override(strict.New(), editedBackend{"date", refusing("2000-01-01Z")})},
		{"date enumeration canonical form refused", restrict("xs:date", `<xs:enumeration value="2000-01-01-00:00"/>`), value.Override(strict.New(), editedBackend{"date", refusing("2000-01-01Z")})},
		{"date bound canonical form refused", restrict("xs:date", `<xs:maxInclusive value="2000-01-01-00:00"/>`), value.Override(strict.New(), editedBackend{"date", refusing("2000-01-01Z")})},
		{"date bound beyond the governing Canonical", inheritedDateBound, userDate(t, func(value.Value) (string, error) { return "", errors.New("canonical form beyond capacity") })},
		{"date bound no governing Canonical", inheritedDateBound, userDate(t, nil)},
		{"date pattern Translate refuses", restrict("xs:date", `<xs:pattern value="\d{0,2000}"/>`), strict.New()},
		{"gDay pattern RE2 rejects", restrict("xs:gDay", `<xs:pattern value="((\d{100}){100}){100}"/>`), strict.New()},
		{"date assertion", restrict("xs:date", `<xs:assertion test="true()"/>`), strict.New()},
		{"hexBinary assertion", restrict("xs:hexBinary", `<xs:assertion test="true()"/>`), strict.New()},
		{"base64Binary pattern Translate refuses", restrict("xs:base64Binary", `<xs:pattern value="\d{0,2000}"/>`), strict.New()},
		{"hexBinary pattern RE2 rejects", restrict("xs:hexBinary", `<xs:pattern value="((\d{100}){100}){100}"/>`), strict.New()},
		{"hexBinary length overflows", restrict("xs:hexBinary", `<xs:maxLength value="99999999999999999999"/>`), strict.New()},
		{"hexBinary enumeration canonical form refused", restrict("xs:hexBinary", `<xs:enumeration value="0a"/>`), value.Override(strict.New(), editedBackend{"hexBinary", refusing("0A")})},
		{"hexBinary enumeration no Canonical", restrict("xs:hexBinary", `<xs:enumeration value="0a"/>`), value.Override(strict.New(), editedBackend{"hexBinary", canonicalBy(nil)})},
		{"list of hexBinary enumeration canonical form refused", restrictList("xs:hexBinary", `<xs:enumeration value="0a"/>`), value.Override(strict.New(), editedBackend{"hexBinary", refusing("0A")})},
		{"base64Binary nil Emitter", `<xs:element name="s" type="xs:base64Binary"/>`, emitterBackend{local: "base64Binary"}},
		{"float assertion", restrict("xs:float", `<xs:assertion test="true()"/>`), strict.New()},
		{"double pattern Translate refuses", restrict("xs:double", `<xs:pattern value="\d{0,2000}"/>`), strict.New()},
		{"float bound canonical form refused", restrict("xs:float", `<xs:minInclusive value="1.5"/>`), value.Override(strict.New(), editedBackend{"float", refusing("1.5E0")})},
		{"double bound no Canonical", restrict("xs:double", `<xs:maxExclusive value="1"/>`), value.Override(strict.New(), editedBackend{"double", canonicalBy(nil)})},
		{"double enumeration canonical form refused", restrict("xs:double", `<xs:enumeration value="1.50"/>`), value.Override(strict.New(), editedBackend{"double", refusing("1.5E0")})},
		{"list of float enumeration canonical form refused", restrictList("xs:float", `<xs:enumeration value="1 +INF"/>`), value.Override(strict.New(), editedBackend{"float", refusing("INF")})},
		{"float nil Emitter", `<xs:element name="s" type="xs:float"/>`, emitterBackend{local: "float"}},
		{"dateTimeStamp assertion", restrict("xs:dateTimeStamp", `<xs:assertion test="true()"/>`), strict.New()},
		{"dateTimeStamp explicitTimezone after a bound", restrict("xs:dateTimeStamp", `<xs:minInclusive value="2000-01-01T00:00:00Z"/><xs:explicitTimezone value="required"/>`), strict.New()},
		{"list of dateTimeStamp enumeration", restrictList("xs:dateTimeStamp", `<xs:enumeration value="2000-01-01T00:00:00Z"/>`), strict.New()},
		{"duration bound canonical form refused", restrict("xs:duration", `<xs:minExclusive value="P12M"/>`), value.Override(strict.New(), editedBackend{"duration", refusing("P1Y")})},
		{"duration bound no Canonical", restrict("xs:duration", `<xs:maxInclusive value="P1Y"/>`), value.Override(strict.New(), editedBackend{"duration", canonicalBy(nil)})},
		{"duration enumeration canonical form refused", restrict("xs:duration", `<xs:enumeration value="P12M"/>`), value.Override(strict.New(), editedBackend{"duration", refusing("P1Y")})},
		{"duration pattern RE2 rejects", restrict("xs:duration", `<xs:pattern value="((\d{100}){100}){100}"/>`), strict.New()},
		{"duration assertion", restrict("xs:duration", `<xs:assertion test="true()"/>`), strict.New()},
		{"list of duration enumeration canonical form refused", restrictList("xs:duration", `<xs:enumeration value="P12M"/>`), value.Override(strict.New(), editedBackend{"duration", refusing("P1Y")})},
		{"child boolean nil Emitter", elementOnlyDecl("", boolChild, attribute), value.Override(strict.New(), emitterBackend{local: "boolean"})},
		{"attribute boolean nil Emitter", elementOnlyDecl("", child, boolAttribute), value.Override(strict.New(), emitterBackend{local: "boolean"})},
		{"ref to ID", `<xs:element name="i" type="xs:ID"/>` + elementOnlyDecl("", `<xs:element ref="i"/>`, ""), strict.New()},
		{"ref to IDREF", `<xs:element name="i" type="xs:IDREF"/>` + elementOnlyDecl("", `<xs:element ref="i" minOccurs="0"/>`, ""), strict.New()},
		{"ref to type-tabled element", `<xs:element name="t" type="xs:boolean"><xs:alternative test="'a' = @x" type="bt"/></xs:element><xs:simpleType name="bt"><xs:restriction base="xs:boolean"/></xs:simpleType>` + elementOnlyDecl("", `<xs:element ref="t"/>`, ""), strict.New()},
		{"ref to abstract-typed element", `<xs:complexType name="A" abstract="true"><xs:sequence>` + child + `</xs:sequence></xs:complexType><xs:complexType name="M"><xs:complexContent><xs:extension base="A"/></xs:complexContent></xs:complexType><xs:element name="a" type="A"/>` + elementOnlyDecl("", `<xs:element ref="a"/>`, ""), strict.New()},
		{"ref to nillable ID element", `<xs:element name="b" type="xs:ID" nillable="true"/>` + elementOnlyDecl("", `<xs:element ref="b"/>`, ""), strict.New()},
		{"nested empty assertion", nestedDecl(attribute + `<xs:assert test="in-scope-prefixes(.) = 'a'"/>`), strict.New()},
		{"nested reaches itself, beside a child that declines", `<xs:complexType name="D"><xs:sequence>` + child + `</xs:sequence><xs:assert test="in-scope-prefixes(.) = 'a'"/></xs:complexType><xs:complexType name="T"><xs:sequence><xs:element name="c" type="T" minOccurs="0"/><xs:element name="d" type="D"/></xs:sequence></xs:complexType>` + elementOnlyDecl("", `<xs:element name="r" type="T"/>`, "") + `<xs:element name="s" type="T"/>`, strict.New()},
		// The one of A and B walked first is walked while the other still is:
		// nestedTable.close declining no type that names a declined one leaves
		// the declaration after it, in the first and the last, naming a type
		// of no content.
		{"mutual, A asserts, ra first", mutualPair("A") + mutualRoot("A") + mutualRoot("B"), strict.New()},
		{"mutual, A asserts, rb first", mutualPair("A") + mutualRoot("B") + mutualRoot("A"), strict.New()},
		{"mutual, B asserts, ra first", mutualPair("B") + mutualRoot("A") + mutualRoot("B"), strict.New()},
		{"mutual, B asserts, rb first", mutualPair("B") + mutualRoot("B") + mutualRoot("A"), strict.New()},
		// Y is still walked where its own X reaches it again, by a type the {type
		// table} of X's k selects, or, in the second, by PQ, which no slot of it
		// selects and an xsi:type alone names: namedTypes naming no child of a
		// tabledChild leaves rX naming a type of no content, in the first, and
		// naming those of the types selected alone gives it a DecodeRX, in the
		// second.
		{"mutual, through a {type table}'s selected type", tabledPair(`type="xs:anyType"><xs:alternative test="@k='a'" type="Y"/>`) + mutualRoot("Y") + mutualRoot("X"), strict.New()},
		{"mutual, through a {type table}'s unselected type", tabledPair(`type="P"><xs:alternative test="@k='a'" type="PC"/>`) + mutualRoot("Y") + mutualRoot("X"), strict.New()},
		// t's walk leaves B admitted where A declines: tableFunction closing the
		// table of an admitted walk alone leaves rB naming a type of no content.
		{"mutual, below a document element's {type table}", mutualPair("A") + `<xs:element name="t" type="xs:anyType"><xs:alternative test="@k='a'" type="A"/></xs:element>` + mutualRoot("B"), strict.New()},
		// x is walked below y while A is, and admitted, y alone declining for A:
		// admissionOf dropping no declaration whose type closing declines keeps x a
		// match of o's.
		{"match admitted beside a type that declines", `<xs:complexType name="A"><xs:sequence><xs:element ref="x" minOccurs="0"/></xs:sequence><xs:assert test="in-scope-prefixes(.) = 'a'"/></xs:complexType><xs:element name="y"><xs:complexType><xs:sequence><xs:element name="a" type="A"/></xs:sequence></xs:complexType></xs:element><xs:element name="x"><xs:complexType><xs:sequence><xs:element name="a" type="A" minOccurs="0"/></xs:sequence></xs:complexType></xs:element>` + elementOnlyDecl("", strictOther, ""), strict.New()},
		{"nested assertion", nestedDecl(`<xs:sequence>` + child + `</xs:sequence>` + attribute + `<xs:assert test="in-scope-prefixes(.) = 'a'"/>`), strict.New()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			if src := fastSource(t, schema, tc.backend); src != nil {
				t.Errorf("Generate writes xsd_fast_gen.go, want none:\n%s", src)
			}
		})
	}
	// The top-level declaration each row's wildcard admits gets a fast
	// function of its own, so each of these rows, under strict's backend,
	// asserts the fast file holds no DecodeO in place of none.
	for _, tc := range []struct{ name, body string }{
		{"wildcard match ENTITY alone", `<xs:element name="i" type="xs:ENTITY"/>` + elementOnlyDecl("", strictOther, "")},
		{"wildcard match default alone", `<xs:element name="i" type="xs:string" default="d"/>` + elementOnlyDecl("", strictOther, "")},
		{"wildcard match ENTITIES alone", `<xs:element name="l" type="xs:ENTITIES"/>` + elementOnlyDecl("", strictOther, "")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			assertLines(t, fastFileName, string(fastSource(t, schema, strict.New())), nil, []string{"func DecodeO(data []byte) (O, error) {"})
		})
	}
}

// choiceDecl is an element o whose anonymous complex type's content particle,
// its occurrence attributes occurs, is a choice of alternatives, followed by
// uses.
func choiceDecl(occurs, alternatives, uses string) string {
	return `<xs:element name="o"><xs:complexType><xs:choice` + occurs + `>` + alternatives + `</xs:choice>` + uses + `</xs:complexType></xs:element>`
}

// openDecl is an element o whose anonymous complex type has an {open content}
// of any name, skip, beside content.
func openDecl(content string) string {
	return `<xs:element name="o"><xs:complexType><xs:openContent><xs:any processContents="skip"/></xs:openContent>` + content + `</xs:complexType></xs:element>`
}

// nestedDecl is an element o whose anonymous complex type holds a sequence of
// one particle, the element c of the named complex type T, which holds body.
func nestedDecl(body string) string {
	return `<xs:complexType name="T">` + body + `</xs:complexType>` + elementOnlyDecl("", `<xs:element name="c" type="T"/>`, "")
}

// simpleBody is the body of a complex type of simple content extending base,
// followed by uses.
func simpleBody(base, uses string) string {
	return `<xs:simpleContent><xs:extension base="` + base + `">` + uses + `</xs:extension></xs:simpleContent>`
}

// mutualPair is the named complex types A and B, a sequence each of one
// optional element of the other's type, the one asserting names with an
// {assertions} no DecodeN evaluates.
func mutualPair(asserting string) string {
	body := func(name, other string) string {
		assert := ""
		if name == asserting {
			assert = `<xs:assert test="in-scope-prefixes(.) = 'a'"/>`
		}
		return `<xs:complexType name="` + name + `"><xs:sequence><xs:element name="c" type="` + other + `" minOccurs="0"/></xs:sequence>` + assert + `</xs:complexType>`
	}
	return body("A", "B") + body("B", "A")
}

// tabledPair is the named complex type Y, of an optional element of X, with an
// {assertions} no DecodeN evaluates, and tabledX's types, X's element k of
// table and PQ of an optional element of Y.
func tabledPair(table string) string {
	return `<xs:complexType name="Y"><xs:sequence><xs:element name="x" type="X" minOccurs="0"/></xs:sequence><xs:attribute name="k"/><xs:assert test="in-scope-prefixes(.) = 'a'"/></xs:complexType>` +
		tabledX(table, `<xs:element name="y" type="Y" minOccurs="0"/>`)
}

// tabledX is the named complex types X, of an element k of table, its
// attributes and its {type table}; and the abstract P, with PC, which adds
// nothing to it, and PQ, which adds a sequence of particle.
func tabledX(table, particle string) string {
	extends := func(name, content string) string {
		return `<xs:complexType name="` + name + `"><xs:complexContent><xs:extension base="P">` + content + `</xs:extension></xs:complexContent></xs:complexType>`
	}
	return `<xs:complexType name="X"><xs:sequence><xs:element name="k" ` + table + `</xs:element></xs:sequence></xs:complexType>` +
		`<xs:complexType name="P" abstract="true"><xs:sequence/><xs:attribute name="k"/></xs:complexType>` + extends("PC", "") + extends("PQ", `<xs:sequence>`+particle+`</xs:sequence>`)
}

// mutualRoot is the element r followed by typ, whose anonymous type holds one
// element of the named complex type typ.
func mutualRoot(typ string) string {
	return `<xs:element name="r` + typ + `"><xs:complexType><xs:sequence><xs:element name="c" type="` + typ + `"/></xs:sequence></xs:complexType></xs:element>`
}

// refusedString is a restriction of xs:string by a pattern regex.Translate
// refuses, its repetition count past RE2's limit, which stringStagesOf's
// pattern arm declines.
const refusedString = `<xs:restriction base="xs:string"><xs:pattern value="\d{0,2000}"/></xs:restriction>`

// TestEmitFastUniqueSelf holds the admission rows TestEmitFastNone's key
// and keyref rows decline against, each a declaration o with a unique or a
// key of one target, the document element, that gets a DecodeO and no stage,
// since no second member can share its key-sequence and each field selects
// one node there, which every document holds: self, of xs:boolean, over
// itself; binary, of a sequence of one xs:hexBinary a, over a, whose Go type,
// []byte, memberKeyOf gives no memberKey for; beside, of a sequence of a
// boolean a and a repeated boolean b, over a, b unselected; key self and
// key binary, self and binary under a key; keyref no target, of a sequence of
// a boolean a, a key over a and a keyref to it over @x, which o has not, so
// that the keyref has no target and tests nothing; and keyref no target
// mixed, of a sequence of booleans a and a2 and of a repeated b, whose @x
// is an xs:int, and a repeated c, whose @x is an xs:string, a key over a
// and a2 and a keyref to it over b|c's @x and @y, which neither has, so
// that the keyref has no target though the @x nodes it selects are of two
// leaf types. Each fails where admissible declines a unique or a key, and
// where uniqueStageOf tests the leaves or the key-sequences of a unique or
// a key no document holds two selected elements of; keyref no target mixed
// also where uniqueStageOf keeps the elements b and c as the keyref's
// targets, ranging over them for nothing, and where it tests a keyref's
// leaf types as a unique's where a document can hold two of its selected
// elements; and beside also where fieldNode returns the repeated b, which
// the field does not select, as a node it can select. No stage is a
// DecodeO holding neither unique0, the set of a stage comparing
// key-sequences, nor found0, the count of one testing for a second node,
// nor a range over v's values.
func TestEmitFastUniqueSelf(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"self", `<xs:element name="o" type="xs:boolean"><xs:unique name="u"><xs:selector xpath="."/><xs:field xpath="."/></xs:unique></xs:element>`},
		{"binary", `<xs:element name="o"><xs:complexType><xs:sequence><xs:element name="a" type="xs:hexBinary"/></xs:sequence></xs:complexType><xs:unique name="u"><xs:selector xpath="."/><xs:field xpath="a"/></xs:unique></xs:element>`},
		{"beside", `<xs:element name="o"><xs:complexType><xs:sequence><xs:element name="a" type="xs:boolean"/><xs:element name="b" type="xs:boolean" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="u"><xs:selector xpath="."/><xs:field xpath="a"/></xs:unique></xs:element>`},
		{"key self", `<xs:element name="o" type="xs:boolean"><xs:key name="u"><xs:selector xpath="."/><xs:field xpath="."/></xs:key></xs:element>`},
		{"key binary", `<xs:element name="o"><xs:complexType><xs:sequence><xs:element name="a" type="xs:hexBinary"/></xs:sequence></xs:complexType><xs:key name="u"><xs:selector xpath="."/><xs:field xpath="a"/></xs:key></xs:element>`},
		{"keyref no target", `<xs:element name="o"><xs:complexType><xs:sequence><xs:element name="a" type="xs:boolean"/></xs:sequence></xs:complexType><xs:key name="u"><xs:selector xpath="."/><xs:field xpath="a"/></xs:key><xs:keyref name="r" refer="u"><xs:selector xpath="."/><xs:field xpath="@x"/></xs:keyref></xs:element>`},
		{"keyref no target mixed", `<xs:complexType name="BT"><xs:attribute name="x" type="xs:int"/></xs:complexType><xs:complexType name="CT"><xs:attribute name="x" type="xs:string"/></xs:complexType><xs:element name="o"><xs:complexType><xs:sequence><xs:element name="a" type="xs:boolean"/><xs:element name="a2" type="xs:boolean"/><xs:element name="b" type="BT" maxOccurs="unbounded"/><xs:element name="c" type="CT" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:key name="u"><xs:selector xpath="."/><xs:field xpath="a"/><xs:field xpath="a2"/></xs:key><xs:keyref name="r" refer="u"><xs:selector xpath="b|c"/><xs:field xpath="@x"/><xs:field xpath="@y"/></xs:keyref></xs:element>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			assertLines(t, fastFileName, string(fastSource(t, schema, strict.New())), []string{"func DecodeO(data []byte) (O, error) {"}, []string{"unique0", "found0", "for range"})
		})
	}
}

// TestFastDeclinesUniques pins fastdecline.Declines over the uniques golden
// package's schema, whose committed xsd_fast_gen.go holds no DecodeN for these
// four: wrap, whose strict wildcard's one candidate match is inner, which
// carries a unique; kr, which carries a keyref to keyed's key, another
// declaration's; kcross, whose keyref's member is an xs:short where its key's
// is an xs:int; and uflt, whose unique of one target, over an xs:hexBinary, a
// keyref refers to. It fails where wildcardContentOf's match loop takes one as
// a match, where uniqueStageOf admits a keyref whose {referenced key} is not
// among its own declaration's {identity-constraint definitions}, where it
// admits a keyref member of a leaf type other than its key's, where it tests
// the Go type of a member only where a document can hold two of a unique's or
// a key's targets, and where admissible declines a key or a keyref, which
// keyed and the declarations after it carry.
func TestFastDeclinesUniques(t *testing.T) {
	schema, err := xsdparser.Parse("uniques.xsd", xsdparser.WithResolver(loader.Dir(filepath.Join("internal", "fastpath", "uniques"))))
	if err != nil {
		t.Fatal(err)
	}
	got, err := fastdecline.Declines(schema, strict.New())
	if err != nil {
		t.Fatalf("fastdecline.Declines: %v", err)
	}
	name := func(local string) xsd.QName { return xsd.QName{Space: "urn:uniques", Local: local} }
	want := []fastdecline.Decline{
		{Element: name("wrap"), Condition: fastdecline.WildcardNoMatch},
		{Element: name("kr"), Condition: fastdecline.KeyrefElsewhere},
		{Element: name("kcross"), Condition: fastdecline.KeyrefMemberTypes},
		{Element: name("uflt"), Condition: fastdecline.UniqueMemberGoType},
	}
	if !slices.Equal(got, want) {
		t.Errorf("fastdecline.Declines =\n%v\nwant\n%v", got, want)
	}
}

// TestFastDeclinesChildConstraints pins the Condition of a declaration whose
// child g, or an element below that, has {identity-constraint definitions}
// uniqueStageOf declines, the childkeys golden package holding the shapes it
// admits. ks to kc have a key over their t and a keyref to it over their f, and
// an element below them has that key by <key ref>, so that its node table would
// join theirs (§3.11.5 sic-key): ks's g, of a nested type; ku's, of a union;
// kv's, of simple content; kn's, nillable; kd's child h of g; and kc's h of its
// g, where g holds the key and the keyref. Each declines on no Condition where
// the site of that arm does not hand its keys on, and kd where holdsKey stops
// at one level. ke's keyref refers to its g's key alone. rt's g, of a type RT
// that holds it, and ru's h, of a type UT whose child u is of the type RU that
// holds h, are asked while RT and RU are being walked, before either has a
// content: without nestedChild.site's test for that, Generate panics on both.
// dt's g has three nested types below its own; aw's g holds a lax wildcard,
// ar's an element of xs:anyType itself, at's is of xs:anyType itself; and fc's
// selects xs:hexBinary values.
func TestFastDeclinesChildConstraints(t *testing.T) {
	const (
		leaves = `<xs:element name="t" type="xs:string" minOccurs="0" maxOccurs="unbounded"/>`
		f      = `<xs:element name="f" type="xs:string" minOccurs="0" maxOccurs="unbounded"/>`
	)
	holds := func(content string) string {
		return `<xs:complexType><xs:sequence>` + content + `</xs:sequence></xs:complexType>`
	}
	element := func(attrs, content, constraints string) string {
		return `<xs:element name=` + attrs + `>` + content + constraints + `</xs:element>`
	}
	over := func(kind, name, selector string) string {
		return `<xs:` + kind + ` name="` + name + `"><xs:selector xpath="` + selector + `"/><xs:field xpath="."/></xs:` + kind + `>`
	}
	refer := func(name, key string) string {
		return `<xs:keyref name="` + name + `" refer="` + key + `"><xs:selector xpath="f"/><xs:field xpath="."/></xs:keyref>`
	}
	// keyed is the element name of t*, g and f*, under a key and a keyref to it.
	keyed := func(name, g string) string {
		return element(`"`+name+`"`, holds(leaves+g+f), over("key", name+"K", "t")+refer(name+"R", name+"K"))
	}
	by := func(name string) string { return `<xs:key ref="` + name + `K"/>` }
	const nested = `<xs:complexType name="GT"><xs:sequence>` + leaves + `</xs:sequence></xs:complexType>`
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+nested+
		`<xs:simpleType name="UN"><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType>
  <xs:complexType name="SC"><xs:simpleContent><xs:extension base="xs:string"/></xs:simpleContent></xs:complexType>
  <xs:complexType name="RT"><xs:sequence>`+leaves+element(`"g" type="RT" minOccurs="0"`, "", over("unique", "rtU", "t"))+`</xs:sequence></xs:complexType>
  <xs:complexType name="RU"><xs:sequence>`+element(`"h" type="UT" minOccurs="0"`, "", over("unique", "ruU", "t"))+`</xs:sequence></xs:complexType>
  <xs:complexType name="UT"><xs:sequence>`+leaves+`<xs:element name="u" type="RU" minOccurs="0"/></xs:sequence></xs:complexType>`+
		keyed("ks", element(`"g" type="GT"`, "", by("ks")))+
		keyed("ku", element(`"g" type="UN"`, "", by("ku")))+
		keyed("kv", element(`"g" type="SC"`, "", by("kv")))+
		keyed("kn", element(`"g" type="GT" nillable="true"`, "", by("kn")))+
		keyed("kd", element(`"g"`, holds(element(`"h" type="GT"`, "", by("kd"))), ""))+
		element(`"kc"`, holds(keyed("g", element(`"h" type="GT"`, "", by("g")))), "")+
		element(`"ke"`, holds(element(`"g" type="GT"`, "", over("key", "keK", "t"))+f), refer("keR", "keK"))+
		`<xs:element name="rt" type="RT"/><xs:element name="ru" type="RU"/>`+
		element(`"dt"`, holds(element(`"g"`, holds(element(`"a"`, holds(element(`"b"`, holds(`<xs:element name="c" type="GT"/>`), "")), "")), over("unique", "dtU", "t"))), "")+
		element(`"aw"`, holds(element(`"g"`, holds(leaves+`<xs:any namespace="##other" processContents="lax"/>`), over("unique", "awU", "t"))), "")+
		element(`"ar"`, holds(element(`"g"`, holds(leaves+`<xs:element name="y"/>`), over("unique", "arU", "t"))), "")+
		element(`"at"`, holds(element(`"g"`, "", over("unique", "atU", "t"))), "")+
		element(`"fc"`, holds(element(`"g"`, holds(`<xs:element name="t" type="xs:hexBinary" maxOccurs="unbounded"/>`), over("unique", "fcU", "t"))), "")+
		`</xs:schema>`)
	got, err := fastdecline.Declines(schema, strict.New())
	if err != nil {
		t.Fatal(err)
	}
	var want []fastdecline.Decline
	for _, row := range []struct {
		local string
		c     fastdecline.Condition
	}{
		{"ks", fastdecline.KeyrefBelow},
		{"ku", fastdecline.KeyrefBelow},
		{"kv", fastdecline.KeyrefBelow},
		{"kn", fastdecline.KeyrefBelow},
		{"kd", fastdecline.KeyrefBelow},
		{"kc", fastdecline.KeyrefBelow},
		{"ke", fastdecline.KeyrefElsewhere},
		{"rt", fastdecline.UniqueNestedDeep},
		{"ru", fastdecline.UniqueNestedDeep},
		{"dt", fastdecline.UniqueNestedDeep},
		{"aw", fastdecline.UniqueWildcard},
		{"ar", fastdecline.UniqueRawContent},
		{"at", fastdecline.UniqueRawContent},
		{"fc", fastdecline.UniqueMemberGoType},
	} {
		want = append(want, fastdecline.Decline{Element: xsd.QName{Local: row.local}, Condition: row.c})
	}
	if !slices.Equal(got, want) {
		t.Errorf("fastdecline.Declines =\n%v\nwant\n%v", got, want)
	}
}

// TestEmitFastUserDateBound is the admission row TestEmitFastNone's two
// inheritedDateBound rows decline against: under userDate with strict's
// xs:date Canonical, Generate writes a fast file, so those rows decline on
// u's Canonical alone.
func TestEmitFastUserDateBound(t *testing.T) {
	m, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "date"})
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+inheritedDateBound+`</xs:schema>`)
	if fastSource(t, schema, userDate(t, m.Canonical)) == nil {
		t.Error("Generate writes no xsd_fast_gen.go, want one")
	}
}

// inheritedDateBound declares the element e of the type u, which restricts d,
// which restricts xs:date by a maxInclusive: under userDate, the bound is
// folded by d's governing mapping, strict's xs:date one, and the chain's
// function is written by u's, userDate's, so only u's Canonical decides
// whether temporalFacets admits the bound.
const inheritedDateBound = `<xs:simpleType name="d"><xs:restriction base="xs:date"><xs:maxInclusive value="2000-01-01"/></xs:restriction></xs:simpleType><xs:simpleType name="u"><xs:restriction base="d"/></xs:simpleType><xs:element name="e" type="u"/>`

// laxAny is a lax wildcard admitting every name, once; laxBase the named
// complex type T holding a sequence of laxAny; and laxRestriction an
// anonymous complex type restricting T to that same sequence, whose {base
// type definition} is T, not xs:anyType.
const (
	laxAny         = `<xs:any processContents="lax"/>`
	laxBase        = `<xs:complexType name="T"><xs:sequence>` + laxAny + `</xs:sequence></xs:complexType>`
	laxRestriction = `<xs:complexType><xs:complexContent><xs:restriction base="T"><xs:sequence>` + laxAny + `</xs:sequence></xs:restriction></xs:complexContent></xs:complexType>`
)

// idDecl is a top-level element declaration of xs:ID, which gets no fast
// function of its own and which a strict wildcard admitting its name matches,
// strictAny a strict wildcard admitting every name, once, and strictOther and
// laxOther strictAny and laxAny admitting every name but o, whose declaration
// holding one is then no match of its own.
const (
	idDecl      = `<xs:element name="i" type="xs:ID"/>`
	strictAny   = `<xs:any processContents="strict"/>`
	strictOther = `<xs:any processContents="strict" notQName="o"/>`
	laxOther    = `<xs:any processContents="lax" notQName="o"/>`
)

// chainDecls are z, x and y, each holding a strict wildcard that admits the next
// alone, and as, which y's admits, of a complex type no DecodeN reads the
// {assertions} of.
var chainDecls = [4]string{
	`<xs:element name="z"><xs:complexType><xs:sequence><xs:any notQName="z y as"/></xs:sequence></xs:complexType></xs:element>`,
	`<xs:element name="x"><xs:complexType><xs:sequence><xs:any notQName="z x as"/></xs:sequence></xs:complexType></xs:element>`,
	`<xs:element name="y"><xs:complexType><xs:sequence><xs:any notQName="z x y"/></xs:sequence></xs:complexType></xs:element>`,
	`<xs:element name="as"><xs:complexType><xs:sequence><xs:element name="p" type="xs:int"/></xs:sequence><xs:assert test="3 lt p"/></xs:complexType></xs:element>`,
}

// deepChain returns chainDecls with each wildcard moved three nested types down,
// between open and end in the content of the last, a named type NT of the
// declaration N, whose name open may format.
func deepChain(open, end string) string {
	decls := chainDecls[3]
	for i, n := range []string{"z", "x", "y"} {
		_, rest, _ := strings.Cut(chainDecls[i], `<xs:sequence>`)
		wildcard, _, _ := strings.Cut(rest, `</xs:sequence>`)
		in := `<xs:complexType><xs:sequence><xs:element name="n"`
		decls += `<xs:element name="` + n + `">` + in + `>` + in + `>` + in + ` type="` + n + `T"/></xs:sequence></xs:complexType>` + strings.Repeat(`</xs:element></xs:sequence></xs:complexType>`, 2) + `</xs:element>` +
			`<xs:complexType name="` + n + `T">` + strings.ReplaceAll(open, "%[1]s", n) + wildcard + end + `</xs:complexType>`
	}
	return decls
}

// child and attribute are the particle and attribute use of order.xsd's
// shape, and second a particle that may follow child in a sequence
// elementOnlyOf admits.
const (
	child     = `<xs:element name="i" type="xs:string" maxOccurs="unbounded"/>`
	attribute = `<xs:attribute name="k" type="xs:string"/>`
	second    = `<xs:element name="j" type="xs:string" maxOccurs="unbounded"/>`
)

// boolChild, boolAttribute and byteAttribute are a particle and attribute
// uses of order.xsd's shape whose leaves are xs:boolean and xs:byte.
const (
	boolChild     = `<xs:element name="i" type="xs:boolean" maxOccurs="unbounded"/>`
	boolAttribute = `<xs:attribute name="k" type="xs:boolean"/>`
	byteAttribute = `<xs:attribute name="k" type="xs:byte"/>`
)

// childOf is a particle of order.xsd's shape whose element's anonymous
// simple type holds derivation.
func childOf(derivation string) string {
	return `<xs:element name="i" maxOccurs="unbounded"><xs:simpleType>` + derivation + `</xs:simpleType></xs:element>`
}

// constrainedChild is the particle child whose element carries constraints.
func constrainedChild(constraints string) string {
	return strings.TrimSuffix(child, "/>") + ">" + constraints + "</xs:element>"
}

// attributeOf is an attribute use of order.xsd's shape whose declaration's
// anonymous simple type holds derivation.
func attributeOf(derivation string) string {
	return `<xs:attribute name="k"><xs:simpleType>` + derivation + `</xs:simpleType></xs:attribute>`
}

// emptyDecl is an element o whose anonymous complex type holds body: empty
// content where that is attribute uses alone, and simple where it is a
// simpleBody.
func emptyDecl(body string) string {
	return `<xs:element name="o"><xs:complexType>` + body + `</xs:complexType></xs:element>`
}

// nilUse is an attribute use of xsi:nil whose element carries attrs.
func nilUse(attrs string) string {
	return `<xs:attribute xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ref="xsi:nil" ` + attrs + `/>`
}

// elementOnlyDecl is an element o whose anonymous complex type, its start tag
// carrying attrs, holds a sequence of particles and then uses.
func elementOnlyDecl(attrs, particles, uses string) string {
	return `<xs:element name="o"><xs:complexType` + attrs + `><xs:sequence>` + particles + `</xs:sequence>` + uses + `</xs:complexType></xs:element>`
}

// uniqueDecl is elementOnlyDecl's element o of order.xsd's shape, child and
// attribute, carrying a unique of the selector and fields unique holds.
func uniqueDecl(unique string) string {
	return strings.TrimSuffix(elementOnlyDecl("", child, attribute), `</xs:element>`) + `<xs:unique name="u">` + unique + `</xs:unique></xs:element>`
}

// TestEmitFastIdentity pins the declarations of xs:ID, xs:IDREF and xs:ENTITY
// leaves fastFunction admits, beside TestEmitFastNone's ID and IDREF roots
// it declines, each row under strict's backend getting its DecodeN, holding
// the row's lines and none of its absent ones, and type-checking with
// xsd_gen.go: an xs:ENTITY root, and a list of xs:ENTITY, xs:ENTITIES among
// them, tests its value, or each item, against the Reader rootContent
// returns; an element-only type tests an xs:ENTITY child's or attribute's
// value as it maps it; a type with an xs:IDREF child or attribute records
// each xs:ID and xs:IDREF value in an idTable as it maps it, tested once the
// document is read; an xs:ID leaf beside no xs:IDREF one renders none; and a
// choice of a strict wildcard whose one match is of xs:ID binds that match's
// value to the parent of the child naming it.
func TestEmitFastIdentity(t *testing.T) {
	const undecided = "return zero, errUndecided"
	entity := "\t\tif !r.HasUnparsedEntity(s) {"
	const (
		table    = "\tself := idElement{table: &idTable{}}"
		resolved = "\tif !self.table.resolved() {\n\t\t" + undecided
		// bound and referred follow a child's end tag, and an attribute's
		// the same two tabs deeper.
		bound    = "\t\t\t\tif !self.bind(s) {\n\t\t\t\t\t" + undecided + "\n\t\t\t\t}\n\t\t\t\t"
		referred = "\t\t\t\tself.refer(s)\n\t\t\t\t"
	)
	for _, tc := range []struct {
		name, body, n   string
		present, absent []string
	}{
		{"ENTITY", `<xs:element name="s" type="xs:ENTITY"/>`, "S", []string{
			"\tlexical, _, r, ok := rootContent(data, \"\", \"s\")",
			"\tif !r.HasUnparsedEntity(string(v)) {",
		}, []string{"idTable"}},
		{"ENTITIES", `<xs:element name="l" type="xs:ENTITIES"/>`, "L", []string{
			"\tlexical, _, r, ok := rootContent(data, \"\", \"l\")",
			"\tfor _, item := range v {",
			"\t\tif !r.HasUnparsedEntity(item) {",
		}, []string{"idTable"}},
		{"list of ENTITY", restrictList("xs:ENTITY", ""), "L", []string{
			"\t\tif !r.HasUnparsedEntity(item) {",
		}, []string{"idTable"}},
		{"string", `<xs:element name="s" type="xs:NCName"/>`, "S", []string{
			"\tlexical, _, _, ok := rootContent(data, \"\", \"s\")",
		}, []string{"HasUnparsedEntity", "idTable"}},
		{"child ENTITY", elementOnlyDecl("", `<xs:element name="i" type="xs:ENTITY" maxOccurs="unbounded"/>`, attribute), "O", []string{
			"\t\t\t\tif !r.HasUnparsedEntity(s) {",
		}, []string{"idTable", "\t\t\t\t\t\tif !r.HasUnparsedEntity(s) {"}},
		{"attribute ENTITY", elementOnlyDecl("", child, `<xs:attribute name="k" type="xs:ENTITY"/>`), "O", []string{
			"\t\t\t\t\t\tif !r.HasUnparsedEntity(s) {",
		}, []string{"idTable", "\n\t\t\t\tif !r.HasUnparsedEntity(s) {"}},
		{"child ID", elementOnlyDecl("", `<xs:element name="i" type="xs:ID" maxOccurs="unbounded"/>`, attribute), "O", nil, []string{"idTable", entity}},
		{"attribute ID", elementOnlyDecl("", child, `<xs:attribute name="k" type="xs:ID"/>`), "O", nil, []string{"idTable", entity}},
		{"wildcard match ID alone", idDecl + `<xs:element name="o"><xs:complexType><xs:choice>` + strictOther + `</xs:choice></xs:complexType></xs:element>`, "O", []string{
			table, resolved,
			"\t\ts, err := decodeI(content)",
			"\t\tif !parent.bind(string(s)) {\n\t\t\treturn zero, false",
		}, []string{entity}},
		{"child IDREF", elementOnlyDecl("", `<xs:element name="i" type="xs:IDREF" maxOccurs="unbounded"/>`, attribute), "O", []string{
			table, resolved,
			referred + "v.I = append(v.I, s)",
		}, []string{entity}},
		{"IDs and IDREFs", elementOnlyDecl("",
			`<xs:element name="a" type="xs:ID"/><xs:element name="b" type="xs:ID" minOccurs="0"/><xs:element name="c" type="xs:ID" maxOccurs="unbounded"/><xs:element name="d" type="xs:IDREF"/><xs:element name="e" type="xs:IDREF" minOccurs="0"/><xs:element name="f" type="xs:IDREF" minOccurs="0" maxOccurs="unbounded"/>`,
			`<xs:attribute name="g" type="xs:ID" use="required"/><xs:attribute name="h" type="xs:ID"/><xs:attribute name="k" type="xs:IDREF"/>`), "O", []string{
			table, resolved,
			bound + "v.A = s",
			bound + "v.B = &s",
			bound + "v.C = append(v.C, s)",
			referred + "v.D = s",
			referred + "v.E = &s",
			referred + "v.F = append(v.F, s)",
			"\t\t\t\t\t\tif !self.bind(s) {\n\t\t\t\t\t\t\t" + undecided + "\n\t\t\t\t\t\t}\n\t\t\t\t\t\tv.G = s",
			"\t\t\t\t\t\tif !self.bind(s) {\n\t\t\t\t\t\t\t" + undecided + "\n\t\t\t\t\t\t}\n\t\t\t\t\t\tv.H = &s",
			"\t\t\t\t\t\tself.refer(s)\n\t\t\t\t\t\tv.K = &s",
		}, []string{entity}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			present := append([]string{"func Decode" + tc.n + "(data []byte) (" + tc.n + ", error) {"}, tc.present...)
			assertLines(t, fastFileName, fast, present, tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// stringFunction is the function strict's xs:string Emitter emits for string.
func stringFunction(t *testing.T) string {
	t.Helper()
	fn, _, ok := stringEmitter(t).Emit(reflect.TypeFor[string]())
	if !ok {
		t.Fatal("strict's xs:string Emitter emits nothing for string")
	}
	return fn
}

// stringEmitter is strict's xs:string Emitter.
func stringEmitter(t *testing.T) value.Emitter {
	t.Helper()
	m, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "string"})
	if m.Emitter == nil {
		t.Fatal("strict's xs:string Mapping carries no Emitter")
	}
	return m.Emitter
}

// readmeLayout is the start tag of a schema document of README's order.xsd
// namespace layout: a target namespace, urn:t, local elements qualified and
// local attributes not.
const readmeLayout = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" targetNamespace="urn:t" elementFormDefault="qualified">`

// appendLines are the lines of the fast file of elementOnlyDecl with child
// and attribute in readmeLayout that only its AppendO and the helpers
// AppendO alone calls hold.
var appendLines = []string{
	"func AppendO(dst []byte, v O) ([]byte, error) {",
	"\tout = appendEscaped(out, \"urn:t\", true)",
	"func indexNonChar(s string) int {",
	"func appendEscaped(dst []byte, s string, attr bool) []byte {",
}

// TestEmitFastElementOnly pins the shapes TestEmitFastNone's element-only
// rows each depart from: elementOnlyDecl with the row's particles, child or
// child and then second, and the row's uses, under strict's backend, gets the
// entry DecodeO in each namespace layout, and the entry AppendO in
// readmeLayout of child and attribute alone, never of no use, two uses, a
// required one, an {attribute wildcard} beside them or a particle occurring
// other than 1..unbounded; the whitespace stage is not written, since no
// function calls it. The attribute wildcard row fails under the mutation that
// drops appends' wildcard test.
func TestEmitFastElementOnly(t *testing.T) {
	decode := []string{"func DecodeO(data []byte) (O, error) {", "func parseO(lexical []byte) (string, error) {", "func whiteSpaceOnly(data string) bool {"}
	for _, tc := range []struct {
		name, schema, particles, uses string
		appends                       bool
	}{
		{"no namespace", `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`, child, attribute, false},
		{"README", readmeLayout, child, attribute, true},
		{"README, two particles", readmeLayout, child + second, attribute, false},
		{"README, no attribute", readmeLayout, child, "", false},
		{"README, two attributes", readmeLayout, child, attribute + `<xs:attribute name="l" type="xs:string"/>`, false},
		{"README, required attribute", readmeLayout, child, `<xs:attribute name="k" type="xs:string" use="required"/>`, false},
		{"README, attribute wildcard", readmeLayout, child, attribute + `<xs:anyAttribute/>`, false},
		{"README, child 0..1", readmeLayout, `<xs:element name="i" type="xs:string" minOccurs="0"/>`, attribute, false},
		{"README, child 1..1", readmeLayout, `<xs:element name="i" type="xs:string"/>`, attribute, false},
		{"README, child 2..unbounded", readmeLayout, `<xs:element name="i" type="xs:string" minOccurs="2" maxOccurs="unbounded"/>`, attribute, false},
		{"README, child 0..unbounded", readmeLayout, `<xs:element name="i" type="xs:string" minOccurs="0" maxOccurs="unbounded"/>`, attribute, false},
		{"elements unqualified", `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" targetNamespace="urn:t">`, child, attribute, false},
		{"attributes qualified", `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" targetNamespace="urn:t" attributeFormDefault="qualified">`, child, attribute, false},
		{"both qualified", `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" targetNamespace="urn:t" elementFormDefault="qualified" attributeFormDefault="qualified">`, child, attribute, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, tc.schema+elementOnlyDecl("", tc.particles, tc.uses)+`</xs:schema>`)
			src := string(fastSource(t, schema, strict.New()))
			present, absent := decode, []string{"func collapseWhiteSpace(", "func rootContent("}
			if tc.appends {
				present = slices.Concat(present, appendLines)
			} else {
				absent = slices.Concat(absent, appendLines[:1], appendLines[2:])
			}
			assertLines(t, fastFileName, src, present, absent)
		})
	}
}

// TestEmitFastChoiceContent pins childSwitch's content buffer in a
// choiceEntry's DecodeO, each row a choiceDecl whose alternative c is of the
// element-only type T, under strict's backend: where an alternative v of
// xs:string sits beside c, DecodeO declares content, gathers it at depth 2
// and switches on particle at a child's end tag, its one case v's; where
// every alternative is nested, DecodeO holds none of those lines; and each
// fast file type-checks with xsd_gen.go. The first row fails where
// choiceEntry drops ends whenever an alternative is nested, and the second
// where childSwitch renders the buffer and the end switch whatever ends.
func TestEmitFastChoiceContent(t *testing.T) {
	nested := `<xs:complexType name="T"><xs:sequence><xs:element name="x" type="xs:int"/></xs:sequence></xs:complexType>`
	buffer := []string{"\tvar content []byte", "\t\t\tcontent = content[:0]", "\t\t\t\tcontent = append(content, n.Data()...)", "\t\t\tswitch particle {"}
	for _, tc := range []struct {
		name, alternatives string
		present, absent    []string
	}{
		{"leaf beside nested", `<xs:element name="c" type="T"/><xs:element name="v" type="xs:string"/>`, slices.Concat(buffer, []string{"\t\t\tcase 1:\n\t\t\t\ts, err := parseO(content)"}), nil},
		{"all nested", `<xs:element name="c" type="T"/><xs:element name="d" type="T"/>`, nil, buffer},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+nested+choiceDecl("", tc.alternatives, "")+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			_, decode, found := strings.Cut(fast, "\nfunc DecodeO(data []byte) (O, error) {\n")
			if !found {
				t.Fatalf("%s lacks DecodeO:\n%s", fastFileName, fast)
			}
			decode, _, _ = strings.Cut(decode, "\n}\n")
			assertLines(t, "DecodeO", "\n"+decode+"\n", tc.present, tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestEmitFastMemberLeaves pins the leaves memberLeaf admits beside
// xs:string's, each row an elementOnlyDecl in readmeLayout, under strict's
// backend: its fast file holds DecodeO and the row's lines, the staged
// functions among them, holds none of the row's absent ones, and type-checks
// with xsd_gen.go. A row of appends holds AppendO, appendEscaped and its
// appends lines, the bound tests and the calls of each member's function
// among them, and indexNonChar exactly where a member is xs:string's; any
// other row holds no line of appendLines. The xs:byte row's one leaf of both
// members gets one Emitter's function, one staged function and one append
// function, and the oI and oI list rows' root, of an int and of a list of
// int, takes decodeOI, so the child's staged function is decodeOI2; the oI
// row's root also gets AppendOI, and the oI list row's none. The bounded
// float child row, whose only float stage is a bound, holds the bound rules,
// and the enumerated double attribute row, whose only float stage is an
// enumeration, holds none: each fails where renderFast's test for a float
// chain's bound stage answers by a mappedEnumeration, and the second where it
// answers true for every float chain.
func TestEmitFastMemberLeaves(t *testing.T) {
	collapse := "func collapseWhiteSpace(lexical []byte) []byte {"
	integer := []string{collapse, `var integerPattern = regexp.MustCompile("\\A(?:[+\\x{2d}]?[0-9]+)\\z")`, "func compareInteger(lexical []byte, bound string) int {"}
	nonChar := "func indexNonChar(s string) int {"
	for _, tc := range []struct {
		name, body               string
		present, appends, absent []string
	}{
		{"boolean child, byte attribute", elementOnlyDecl("", boolChild, byteAttribute), slices.Concat(integer, []string{
			"func parseO(lexical []byte) (int8, error) {",
			"func decodeOK(lexical []byte) (int8, error) {",
			"func parseO2(lexical []byte) (bool, error) {",
			"func decodeOI(lexical []byte) (bool, error) {",
			"\t\t\t\t\t\ts, err := decodeOK([]byte(a.Value()))",
			"\t\t\t\ts, err := decodeOI(content)",
		}), []string{
			"\tif s := v.K; s != nil && (*s > 127 || *s < -128) {",
			"\t\tout = canonicalO(out, *s)",
			"\t\tout = canonicalO2(out, s)",
			"func canonicalO(dst []byte, v int8) []byte {",
			"func canonicalO2(dst []byte, v bool) []byte {",
		}, []string{nonChar, "\tfor _, s := range v.I {\n\t\tif"}},
		{"string child, boolean attribute", elementOnlyDecl("", child, boolAttribute), []string{
			collapse,
			"func parseO(lexical []byte) (bool, error) {",
			"func decodeOK(lexical []byte) (bool, error) {",
			"func parseO2(lexical []byte) (string, error) {",
			"\t\t\t\ts, err := parseO2(content)",
		}, []string{
			"\t\tout = canonicalO(out, *s)",
			"\t\tif _, err := parseO2([]byte(s)); err != nil {",
			"func canonicalO(dst []byte, v bool) []byte {",
			nonChar,
		}, []string{"func compareInteger(", "var integerPattern", "func decodeOI(", "\tif s := v.K; s != nil && ("}},
		{"boolean child, string attribute", elementOnlyDecl("", boolChild, attribute), []string{
			collapse,
			"func parseO(lexical []byte) (string, error) {",
			"func parseO2(lexical []byte) (bool, error) {",
			"func decodeOI(lexical []byte) (bool, error) {",
			"\t\t\t\t\t\ts, err := parseO([]byte(a.Value()))",
		}, []string{
			"\t\tif _, err := parseO([]byte(*s)); err != nil {",
			"\t\tout = canonicalO(out, s)",
			"func canonicalO(dst []byte, v bool) []byte {",
			nonChar,
		}, []string{"func compareInteger(", "var integerPattern", "func decodeOK("}},
		{"restrictions", elementOnlyDecl("", childOf(`<xs:restriction base="xs:boolean"/>`), attributeOf(`<xs:restriction base="xs:int"><xs:minInclusive value="0"/><xs:maxInclusive value="100"/></xs:restriction>`)), slices.Concat(integer, []string{
			"func decodeOK(lexical []byte) (int32, error) {",
			`	if compareInteger(normalized, "100") > 0 {`,
			"func decodeOI(lexical []byte) (bool, error) {",
		}), []string{
			"\tif s := v.K; s != nil && (*s < 0 || *s > 100) {",
			"func canonicalO(dst []byte, v int32) []byte {",
		}, []string{nonChar}},
		{"exclusive restrictions", elementOnlyDecl("", childOf(`<xs:restriction base="xs:byte"><xs:maxExclusive value="10"/></xs:restriction>`), attributeOf(`<xs:restriction base="xs:unsignedByte"><xs:minExclusive value="0"/></xs:restriction>`)), slices.Concat(integer, []string{
			`	if compareInteger(normalized, "10") >= 0 {`,
			`	if compareInteger(normalized, "0") <= 0 {`,
			`const ruleMaxExclusiveValid xsderr.Rule = "cvc-maxExclusive-valid"`,
		}), []string{
			"\tif s := v.K; s != nil && (*s > 255 || *s < 0 || *s <= 0) {",
			"\t\tif s > 127 || s < -128 || s >= 10 {",
		}, []string{nonChar}},
		{"byte child, byte attribute", elementOnlyDecl("", `<xs:element name="i" type="xs:byte" maxOccurs="unbounded"/>`, byteAttribute), slices.Concat(integer, []string{
			"func decodeOK(lexical []byte) (int8, error) {",
			"\t\t\t\ts, err := decodeOK(content)",
		}), []string{
			"\tif s := v.K; s != nil && (*s > 127 || *s < -128) {",
			"\tfor _, s := range v.I {",
			"\t\tif s > 127 || s < -128 {",
			"\t\tout = canonicalO(out, *s)",
			"\t\tout = canonicalO(out, s)",
		}, []string{"func parseO2(", "func decodeOI(", "func canonicalO2(", nonChar}},
		{"oI", elementOnlyDecl("", boolChild, byteAttribute) + `<xs:element name="oI" type="xs:int"/>`, slices.Concat(integer, []string{
			"func decodeOK(lexical []byte) (int8, error) {",
			"func decodeOI(lexical []byte) (OI, error) {",
			"func decodeOI2(lexical []byte) (bool, error) {",
			"func parseOI(lexical []byte) (int32, error) {",
			"func AppendOI(dst []byte, v OI) ([]byte, error) {",
			"\tif v > 2147483647 || v < -2147483648 {",
			"\tout = canonicalOI(out, int32(v))",
			"func canonicalOI(dst []byte, v int32) []byte {",
		}), []string{"\t\tout = canonicalO2(out, s)"}, []string{nonChar}},
		{"integer child, decimal attribute", elementOnlyDecl("", `<xs:element name="i" type="xs:integer" maxOccurs="unbounded"/>`, `<xs:attribute name="k" type="xs:decimal"/>`), []string{
			collapse,
			`var integerPattern = regexp.MustCompile("\\A(?:[+\\x{2d}]?[0-9]+)\\z")`,
			"func parseO(lexical []byte) (big.Rat, error) {",
			"func decodeOK(lexical []byte) (big.Rat, error) {",
			"func parseO2(lexical []byte) (big.Int, error) {",
			"func decodeOI(lexical []byte) (big.Int, error) {",
			"\t\t\t\t\t\ts, err := decodeOK([]byte(a.Value()))",
			"\t\t\t\ts, err := decodeOI(content)",
		}, nil, []string{"func compareInteger(", "func compareDecimal(", "const ruleMinInclusiveValid"}},
		{"bounded integer child, bounded decimal attribute", elementOnlyDecl("", childOf(`<xs:restriction base="xs:nonNegativeInteger"/>`), attributeOf(`<xs:restriction base="xs:decimal"><xs:minInclusive value="0.50"/></xs:restriction>`)), slices.Concat(integer, []string{
			"func decodeOK(lexical []byte) (big.Rat, error) {",
			`	if compareDecimal(normalized, "0.5") < 0 {`,
			"func compareDecimal(lexical []byte, bound string) int {",
			"func decodeOI(lexical []byte) (big.Int, error) {",
			`	if compareInteger(normalized, "0") < 0 {`,
		}), nil, nil},
		{"string child, bounded decimal attribute", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:decimal"><xs:maxInclusive value="-1.50"/></xs:restriction>`)), []string{
			collapse,
			"// decodeOK collapses the whiteSpace of a lexical, maps it to a value of type",
			"// big.Rat, then compares that value with the bounds of its type's {facets}.",
			"func decodeOK(lexical []byte) (big.Rat, error) {",
			`	if compareDecimal(normalized, "-1.5") > 0 {`,
			`const ruleMaxInclusiveValid xsderr.Rule = "cvc-maxInclusive-valid"`,
			"func compareDecimal(lexical []byte, bound string) int {",
		}, nil, []string{"func compareInteger(", "var integerPattern"}},
		{"oI list", elementOnlyDecl("", boolChild, byteAttribute) + `<xs:element name="oI"><xs:simpleType><xs:list itemType="xs:int"/></xs:simpleType></xs:element>`, slices.Concat(integer, []string{
			"func decodeOK(lexical []byte) (int8, error) {",
			"func decodeOI(lexical []byte) (OI, error) {",
			"func decodeOI2(lexical []byte) (bool, error) {",
			"func decodeOIItem(lexical []byte) (int32, error) {",
			"func nextItem(lexical []byte) (item, rest []byte) {",
		}), []string{"\t\tout = canonicalO2(out, s)"}, []string{"func AppendOI(", nonChar}},
		{"bounded float child", elementOnlyDecl("", childOf(`<xs:restriction base="xs:float"><xs:minInclusive value="0"/></xs:restriction>`), attribute), []string{
			"func decodeOI(lexical []byte) (float32, error) {",
			`const ruleMinInclusiveValid xsderr.Rule = "cvc-minInclusive-valid"`,
		}, nil, nil},
		{"enumerated double attribute", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:double"><xs:enumeration value="NaN"/></xs:restriction>`)), []string{
			"func decodeOK(lexical []byte) (float64, error) {",
			"\tconst ruleEnumerationValid xsderr.Rule = \"cvc-enumeration-valid\"",
		}, nil, []string{"const ruleMinInclusiveValid"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, readmeLayout+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			present := slices.Concat([]string{"func DecodeO(data []byte) (O, error) {"}, tc.present)
			absent := slices.Concat(appendLines[:1], appendLines[2:], tc.absent)
			if tc.appends != nil {
				present = slices.Concat(present, []string{appendLines[0], appendLines[1], appendLines[3]}, tc.appends)
				absent = tc.absent
			}
			assertLines(t, fastFileName, fast, present, absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// appendingEmitter is Emitter but for EmitAppend, which answers every target
// with fn and imports, ok exactly when fn is not empty.
type appendingEmitter struct {
	value.Emitter
	fn      string
	imports []string
}

func (e appendingEmitter) EmitAppend(reflect.Type) (string, []string, bool) {
	return e.fn, e.imports, e.fn != ""
}

// typeUse is an attribute use of xsi:type.
var typeUse = strings.Replace(nilUse(""), "xsi:nil", "xsi:type", 1)

// TestEmitFastXSIUses pins which datatypes' Emitters a use of xsi:type and one of
// xsi:nil read: the first xs:QName's, without which its type declines, though its
// function is not reached, since no decode function maps an xsi:type, so that one
// importing math/rand leaves xs:string's, which k is mapped by, crypto/rand; and the
// second, of a declaration that is not nillable, none.
func TestEmitFastXSIUses(t *testing.T) {
	without := func(local string) value.Backend {
		return value.Override(strict.New(), emitterBackend{local: local})
	}
	qname := emitterBackend{"QName", scopedEmitter{fixedEmitter{"func(lexical []byte, lookup func(string) (string, bool)) (QName, error) {\n\t_ = rand.Int\n\treturn QName{}, nil\n}", []string{"math/rand"}}}}
	str := emitterBackend{"string", importingEmitter{stringEmitter(t), "crypto/rand", "rand.Reader"}}
	for _, tc := range []struct {
		name, body string
		backend    value.Backend
		decides    bool
	}{
		{"xsi:type", emptyDecl(typeUse), strict.New(), true},
		{"xsi:type beside another rand", emptyDecl(attribute + typeUse), value.Override(value.Override(strict.New(), qname), str), true},
		{"xsi:type, QName nil Emitter", emptyDecl(typeUse), without("QName"), false},
		{"xsi:nil", emptyDecl(nilUse("")), strict.New(), true},
		{"xsi:nil, boolean nil Emitter", emptyDecl(nilUse("")), without("boolean"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			fast := fastSource(t, schema, tc.backend)
			if !tc.decides {
				if fast != nil {
					t.Errorf("Generate writes xsd_fast_gen.go, want none:\n%s", fast)
				}
				return
			}
			assertLines(t, fastFileName, string(fast), []string{"func DecodeO(data []byte) (O, error) {"}, []string{"\"math/rand\""})
		})
	}
}

// TestEmitFastNilTests pins that Generate writes no fast file, and neither fails nor
// panics, for a type with a use of xsi:nil one of whose {test}s reads it, in
// whichever place.
func TestEmitFastNilTests(t *testing.T) {
	for _, test := range []string{
		"not(@xsi:nil)",
		"@xsi:nil or true()",
		"true() or @xsi:nil",
		"@xsi:nil = true()",
		"exists(@xsi:nil)",
		"@k = 1 or not(@xsi:nil)",
		"count(a) = 1 or @xsi:nil",
		"if (@xsi:nil) then true() else true()",
	} {
		t.Run(test, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">`+
				emptyDecl(`<xs:attribute name="k" type="xs:int"/>`+nilUse("")+`<xs:assert test="`+test+`"/>`)+`</xs:schema>`)
			if src := fastSource(t, schema, strict.New()); src != nil {
				t.Errorf("Generate writes xsd_fast_gen.go, want none:\n%s", src)
			}
		})
	}
}

// TestEmitFastAppendGates pins the gates of an AppendN beside DecodeN's, a gate of renderFast's,
// appends', appendable's or emittedLeaf's doc per row: each row's schema, in readmeLayout unless
// the row says otherwise, gets DecodeN, and AppendN exactly where the row's appends holds. The
// xs:boolean rows replace strict's xs:boolean EmitAppend by appendingEmitter's, the xs:integer row
// strict's xs:decimal one, whose function for big.Int emittedLeaf never asks for, and the
// element-only rows apply the same replacement to a bool leaf. The xs:string root, which carries no
// append function, gets no AppendS, and neither does one of xs:anySimpleType, though a child or an
// attribute of it gets AppendO; of the element-only string rows under strict's backend, a
// restriction of xs:string by no facet but its whiteSpace preserve, a bare leaf, gets AppendO, and
// an xs:token child, a maxLength-restricted xs:string attribute, a pattern-restricted xs:string
// child or attribute, or an enumeration-restricted xs:string child, whose stages AppendO would not
// test, none: codec.Append rejects a value its pattern does not match, "b" against pattern "a", or
// its enumeration does not list. A sized integer root or attribute leaf carrying totalDigits, whose
// digits stage has no appendTest capability, gets no AppendI and no AppendO, and neither does one
// carrying a pattern but xs:integer's, whose canonical lexical AppendN would not test: codec.Append
// rejects 5 under [0-9]{3}. One restating xs:integer's pattern, which adds no pattern stage, gets
// AppendI. An xs:ENTITY root, and an element-only type whose child and attribute are of xs:ID,
// xs:IDREF or xs:ENTITY, each get DecodeN and no AppendN: the root carries no append function, as
// the xs:string root does not, and appendable withholds AppendO for each leaf, whose chain has
// xs:NCName's pattern stages and a whiteSpace collapse. Of order.xsd's shape carrying a unique,
// uniqueDecl, one over the children, whose DecodeO tests clause 4.1, gets no AppendO, since
// codec.Append rejects two children of one value; one over the document element itself, which no
// document holds two of, gets AppendO, and one over it by the child, of which it can hold two,
// whose DecodeO tests clause 3 alone, none, since codec.Append rejects a value of two. One over the
// document element with a keyref to it at which no {fields} member selects a node, which so has no
// target, gets AppendO. Order.xsd's shape whose child carries a unique over itself, which each
// child holds one member for, gets AppendO, and one whose child carries a keyref over itself to a
// unique whose field selects nothing there, whose DecodeO decides no document, none, since
// codec.Append charges every value (cvc-identity-constraint clause 4.3). A child of order.xsd's
// shape but for its {max occurs}, 3, gets no AppendO, whose loop writes every value its field holds
// with no test of their count. A child of xs:int beside an attribute of a union type, whose field
// holds no one leaf's value, gets no AppendO, though the union's each basic member is appendable,
// and nor does a child or an attribute of a list of xs:int. An attribute whose use is required, or
// whose default or fixed {value constraint} supplies an absent one's value, so whose field is no
// pointer, gets no AppendO; the file of the fixed one over a special type, whose stage charges no
// rule, imports no xsderr, and that of the fixed one over xs:boolean imports it for the stage
// alone, its Emitter's function using none. A root or a child of a default other than the empty
// string, which an element written empty would hold, or of a fixed {value constraint} gets no
// AppendN, the empty string fixed over xs:string or a special type by its chain's fixed stage, and
// one of a default of the empty string gets it. Order.xsd's shape with a sequence of no particle
// beside its one, which "# Particles" splices, gets AppendO. Order.xsd's shape whose type has
// {assertions} gets a DecodeO and no AppendO, which would test none of them, as codec.Append does.
// An all of order.xsd's one child gets a DecodeO and no AppendO, as does order.xsd's shape with an
// {open content}, whose field AppendO would drop, and of mixed content, whose Text and Tails it
// would. A nillable root, simple or of order.xsd's shape, whose DecodeN returns its Nillable, and
// order.xsd's shape with a nillable child get their DecodeN and no AppendN, the first where
// rootAppends, the second where appends, asks of f's nillable, and the third where appends asks for
// a leafChild.
func TestEmitFastAppendGates(t *testing.T) {
	boolean, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "boolean"})
	decimal, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"})
	const fn = "func(dst []byte, v bool) []byte {\n\treturn strconv.AppendBool(dst, v)\n}"
	const b = `<xs:element name="b" type="xs:boolean"/>`
	with := func(local string, e value.Emitter) value.Backend {
		return value.Override(strict.New(), emitterBackend{local, e})
	}
	for _, tc := range []struct {
		name, layout, body, n string
		backend               value.Backend
		appends               bool
	}{
		{"strict", readmeLayout, b, "B", strict.New(), true},
		{"admitted", readmeLayout, b, "B", with("boolean", appendingEmitter{boolean.Emitter, fn, []string{"strconv"}}), true},
		{"no namespace", `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`, b, "B", strict.New(), false},
		{"declared", readmeLayout, b + `<xs:element name="appendB" type="xs:string"/>`, "B", strict.New(), false},
		{"EmitAppend declines", readmeLayout, b, "B", with("boolean", appendingEmitter{boolean.Emitter, "", nil}), false},
		{"foreign import", readmeLayout, b, "B", with("boolean", appendingEmitter{boolean.Emitter, fn, []string{"example.com/x"}}), false},
		{"no function literal", readmeLayout, b, "B", with("boolean", appendingEmitter{boolean.Emitter, "canonicalB", nil}), false},
		{"big.Int", readmeLayout, `<xs:element name="i" type="xs:integer"/>`, "I", with("decimal", appendingEmitter{decimal.Emitter, "func(dst []byte, v big.Int) []byte {\n\treturn dst\n}", nil}), false},
		{"leaf admitted", readmeLayout, elementOnlyDecl("", boolChild, attribute), "O", with("boolean", appendingEmitter{boolean.Emitter, fn, []string{"strconv"}}), true},
		{"leaf EmitAppend declines", readmeLayout, elementOnlyDecl("", boolChild, attribute), "O", with("boolean", appendingEmitter{boolean.Emitter, "", nil}), false},
		{"attribute EmitAppend declines", readmeLayout, elementOnlyDecl("", child, boolAttribute), "O", with("boolean", appendingEmitter{boolean.Emitter, "", nil}), false},
		{"string root", readmeLayout, `<xs:element name="s" type="xs:string"/>`, "S", strict.New(), false},
		{"assertion int root", readmeLayout, restrictInt(`<xs:assertion test="$value mod 2 = 0"/>`), "I", strict.New(), false},
		{"assertion string root", readmeLayout, restrict("xs:string", `<xs:assertion test="$value = 'a'"/>`), "I", strict.New(), false},
		{"assertion on the type", readmeLayout, elementOnlyDecl("", child, `<xs:attribute name="x" type="xs:int"/><xs:assert test="@x > 3"/>`), "O", strict.New(), false},
		{"assertion on a pair of ints", readmeLayout, elementOnlyDecl("", child, `<xs:attribute name="x" type="xs:int"/><xs:attribute name="y" type="xs:int"/><xs:assert test="@x le @y"/>`), "O", strict.New(), false},
		{"assertion string child", readmeLayout, elementOnlyDecl("", childOf(`<xs:restriction base="xs:string"><xs:assertion test="$value = 'a'"/></xs:restriction>`), attribute), "O", strict.New(), false},
		{"assertion int attribute", readmeLayout, elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:int"><xs:assertion test="$value mod 2 = 0"/></xs:restriction>`)), "O", strict.New(), false},
		{"restricted string child", readmeLayout, elementOnlyDecl("", childOf(`<xs:restriction base="xs:string"/>`), attribute), "O", strict.New(), true},
		{"token child", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:token" maxOccurs="unbounded"/>`, attribute), "O", strict.New(), false},
		{"maxLength attribute", readmeLayout, elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:string"><xs:maxLength value="2"/></xs:restriction>`)), "O", strict.New(), false},
		{"pattern child", readmeLayout, elementOnlyDecl("", childOf(`<xs:restriction base="xs:string"><xs:pattern value="a"/></xs:restriction>`), attribute), "O", strict.New(), false},
		{"pattern attribute", readmeLayout, elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:string"><xs:pattern value="a"/></xs:restriction>`)), "O", strict.New(), false},
		{"enumeration child", readmeLayout, elementOnlyDecl("", childOf(`<xs:restriction base="xs:string"><xs:enumeration value="a"/></xs:restriction>`), attribute), "O", strict.New(), false},
		{"totalDigits root", readmeLayout, restrictInt(`<xs:totalDigits value="3"/>`), "I", strict.New(), false},
		{"totalDigits attribute", readmeLayout, elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:byte"><xs:totalDigits value="2"/></xs:restriction>`)), "O", strict.New(), false},
		{"pattern int root", readmeLayout, restrictInt(`<xs:pattern value="[0-9]{3}"/>`), "I", strict.New(), false},
		{"pattern byte attribute", readmeLayout, elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:byte"><xs:pattern value="[0-9]{2}"/></xs:restriction>`)), "O", strict.New(), false},
		{"integer pattern restated root", readmeLayout, restrictInt(`<xs:pattern value="[\-+]?[0-9]+"/>`), "I", strict.New(), true},
		{"ENTITY root", readmeLayout, `<xs:element name="e" type="xs:ENTITY"/>`, "E", strict.New(), false},
		{"ID child, IDREF attribute", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:ID" maxOccurs="unbounded"/>`, `<xs:attribute name="k" type="xs:IDREF"/>`), "O", strict.New(), false},
		{"IDREF child, ID attribute", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:IDREF" maxOccurs="unbounded"/>`, `<xs:attribute name="k" type="xs:ID"/>`), "O", strict.New(), false},
		{"ENTITY child, ENTITY attribute", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:ENTITY" maxOccurs="unbounded"/>`, `<xs:attribute name="k" type="xs:ENTITY"/>`), "O", strict.New(), false},
		{"unique over the children", readmeLayout, uniqueDecl(`<xs:selector xpath="*"/><xs:field xpath="."/>`), "O", strict.New(), false},
		{"unique over itself", readmeLayout, uniqueDecl(`<xs:selector xpath="."/><xs:field xpath="@k"/>`), "O", strict.New(), true},
		{"keyref of no target", readmeLayout, strings.Replace(uniqueDecl(`<xs:selector xpath="."/><xs:field xpath="@k"/>`), "</xs:unique>", `</xs:unique><xs:keyref name="r" refer="t:u" xmlns:t="urn:t"><xs:selector xpath="."/><xs:field xpath="@zz"/></xs:keyref>`, 1), "O", strict.New(), true},
		{"unique over itself by the child", readmeLayout, uniqueDecl(`<xs:selector xpath="."/><xs:field xpath="*"/>`), "O", strict.New(), false},
		{"child unique over itself", readmeLayout, elementOnlyDecl("", constrainedChild(`<xs:unique name="u"><xs:selector xpath="."/><xs:field xpath="."/></xs:unique>`), attribute), "O", strict.New(), true},
		{"child keyref", readmeLayout, elementOnlyDecl("", constrainedChild(`<xs:unique name="u"><xs:selector xpath="."/><xs:field xpath="@zz"/></xs:unique><xs:keyref name="r" refer="t:u" xmlns:t="urn:t"><xs:selector xpath="."/><xs:field xpath="."/></xs:keyref>`), attribute), "O", strict.New(), false},
		{"special root", readmeLayout, `<xs:element name="s" type="xs:anySimpleType"/>`, "S", strict.New(), false},
		{"special child", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:anySimpleType" maxOccurs="unbounded"/>`, attribute), "O", strict.New(), true},
		{"special attribute", readmeLayout, elementOnlyDecl("", child, `<xs:attribute name="k"/>`), "O", strict.New(), true},
		{"held sequence", readmeLayout, `<xs:element name="o"><xs:complexType><xs:sequence minOccurs="0">` + child + `</xs:sequence>` + attribute + `</xs:complexType></xs:element>`, "O", strict.New(), false},
		{"all", readmeLayout, `<xs:element name="o"><xs:complexType><xs:all>` + child + `</xs:all>` + attribute + `</xs:complexType></xs:element>`, "O", strict.New(), false},
		{"union attribute", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:int" maxOccurs="unbounded"/>`, attributeOf(`<xs:union memberTypes="xs:int xs:boolean"/>`)), "O", strict.New(), false},
		{"list child", readmeLayout, elementOnlyDecl("", childOf(`<xs:list itemType="xs:int"/>`), attribute), "O", strict.New(), false},
		{"list attribute", readmeLayout, elementOnlyDecl("", child, attributeOf(`<xs:list itemType="xs:int"/>`)), "O", strict.New(), false},
		{"open content", readmeLayout, openDecl(`<xs:sequence>` + child + `</xs:sequence>` + attribute), "O", strict.New(), false},
		{"nested empty sequence", readmeLayout, elementOnlyDecl("", child+`<xs:sequence/>`, attribute), "O", strict.New(), true},
		{"mixed", readmeLayout, elementOnlyDecl(` mixed="true"`, child, attribute), "O", strict.New(), false},
		{"default root", readmeLayout, `<xs:element name="i" type="xs:int" default="7"/>`, "I", strict.New(), false},
		{"fixed root", readmeLayout, `<xs:element name="i" type="xs:int" fixed="1"/>`, "I", strict.New(), false},
		{"default child", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:string" maxOccurs="unbounded" default="d"/>`, attribute), "O", strict.New(), false},
		{"fixed child", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:int" maxOccurs="unbounded" fixed="3"/>`, attribute), "O", strict.New(), false},
		{"empty fixed child", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:string" maxOccurs="unbounded" fixed=""/>`, attribute), "O", strict.New(), false},
		{"special child, empty fixed", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:anySimpleType" maxOccurs="unbounded" fixed=""/>`, attribute), "O", strict.New(), false},
		{"empty default child", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:string" maxOccurs="unbounded" default=""/>`, attribute), "O", strict.New(), true},
		{"defaulted attribute", readmeLayout, elementOnlyDecl("", child, `<xs:attribute name="k" type="xs:string" default="d"/>`), "O", strict.New(), false},
		{"required attribute", readmeLayout, elementOnlyDecl("", child, `<xs:attribute name="k" type="xs:string" use="required"/>`), "O", strict.New(), false},
		{"special attribute, fixed", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:anySimpleType" maxOccurs="unbounded"/>`, `<xs:attribute name="k" fixed="1"/>`), "O", strict.New(), false},
		{"boolean attribute, fixed", readmeLayout, elementOnlyDecl("", `<xs:element name="i" type="xs:anySimpleType" maxOccurs="unbounded"/>`, `<xs:attribute name="k" type="xs:boolean" fixed="true"/>`), "O", with("boolean", fixedEmitter{"func(lexical []byte) (bool, error) {\n\treturn string(lexical) == \"true\", nil\n}", nil}), false},
		{"xsi:nil use beside the attribute", readmeLayout, elementOnlyDecl("", child, attribute+nilUse(`fixed="true"`)), "O", strict.New(), true},
		{"xsi:nil use alone", readmeLayout, elementOnlyDecl("", child, nilUse("")), "O", strict.New(), false},
		{"xsi:type use beside the attribute", readmeLayout, elementOnlyDecl("", child, attribute+typeUse), "O", strict.New(), false},
		{"bounded child", readmeLayout, elementOnlyDecl("", strings.Replace(child, "unbounded", "3", 1), attribute), "O", strict.New(), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, tc.layout+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: tc.backend}))
			fast := read(t, filepath.Join(dir, fastFileName))
			entry := "func Append" + tc.n + "(dst []byte, v " + tc.n + ") ([]byte, error) {"
			present, absent := []string{"func Decode" + tc.n + "(data []byte) (" + tc.n + ", error) {"}, []string{entry, "func canonical", "var errUnwritten"}
			if tc.appends {
				present, absent = append(present, entry), nil
			}
			assertLines(t, fastFileName, fast, present, absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
	for _, tc := range []struct{ name, body, entry string }{
		{"nillable simple root", `<xs:element name="b" type="xs:boolean" nillable="true"/>`, "func DecodeB(data []byte) (Nillable[B, struct{}], error) {"},
		{"nillable complex root", strings.Replace(elementOnlyDecl("", child, attribute), `<xs:element name="o">`, `<xs:element name="o" nillable="true">`, 1), "func DecodeO(data []byte) (Nillable[O, OAttributes], error) {"},
		{"nillable child", elementOnlyDecl("", strings.Replace(child, "/>", ` nillable="true"/>`, 1), attribute), "func DecodeO(data []byte) (O, error) {"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, readmeLayout+tc.body+`</xs:schema>`)
			assertLines(t, fastFileName, string(fastSource(t, schema, strict.New())), []string{tc.entry}, []string{"func Append", "func canonical", "var errUnwritten"})
		})
	}
}

// importingEmitter is Emitter but for Emit, whose function, where Emitter's
// answers ok, imports path too and first evaluates use, a name of that
// package, where use is not empty.
type importingEmitter struct {
	value.Emitter
	path, use string
}

func (e importingEmitter) Emit(target reflect.Type) (string, []string, bool) {
	fn, imports, ok := e.Emitter.Emit(target)
	if !ok {
		return fn, imports, false
	}
	imports = append(slices.Clone(imports), e.path)
	if e.use == "" {
		return fn, imports, true
	}
	signature, body, _ := strings.Cut(fn, "{\n")
	return signature + "{\n\t_ = " + e.use + "\n" + body, imports, true
}

// TestEmitFastEmitterImportNames pins the seam's decline of an Emitter's function importing a
// path whose package name another path holds: each row's file holds its present lines and none
// of its absent ones and type-checks with xsd_gen.go. xs:boolean's Emit imports math/rand, or
// math/rand/v2, and its EmitAppend crypto/rand, and xs:string's Emit crypto/rand. With a
// namespace name, xs:boolean's two functions withhold AppendB at a root, and AppendO in an
// element-only type whose attribute is strict's xs:string, and keep the DecodeN; with none, no
// AppendB calls the EmitAppend function and DecodeB is written whole. An element-only type whose
// particle is xs:boolean and whose attribute is xs:string declines whole, and a later xs:boolean
// root, whose Emit function nothing admitted reaches first, keeps DecodeB. Across declarations
// the earlier keeps the name: xs:boolean's root, reached first directly, through an empty or
// element-only type's attribute use or particle, a type of simple content's value, at the root
// or nested, a choice's alternative, a nested choice's alternative, a union particle's or union
// attribute use's variant, a nested type's particle, choice alternative, each at either level,
// or attribute use, a list's item, the list a document element's, a child's, an attribute use's,
// simple content's or a declared match's, a strict wildcard wrapper's atomic or list match or a
// lax one's atomic or list match, a content choice's or a nested type's choice's wildcard
// alternative's match, a sequence's wildcard's match, a strict {open content}'s match, the
// declaration's own type's or a nested one's, a nillable root's or child's xsi:nil, a cast of a
// root's or a child's {test}, a leaf of a type a root's or a child's {type table} selects, or an
// empty, element-only, choice or nested type's {attribute wildcard}'s declared match v, keeps
// rand, and xs:string's declaration gets no DecodeS, and the wrapper no match s. Within o, an
// attribute use's Emit function is reached before a declared match's, so a use of xs:string
// keeps rand and v's match is refused, DecodeO kept; and a declared match's before a particle's,
// an alternative's or a simple content's value's, so one of xs:string, reached after v, declines
// o. An Emit function importing both math/rand and crypto/rand declines its root alone. A
// literal reached again, a restriction u of xs:boolean whose Emitter returns xs:boolean's
// literal with crypto/rand added, is not judged again, since the fast file renders it once under
// the imports it was first reached with, so DecodeE stays. An EmitAppend function no AppendN
// calls is not reached: with no namespace name, xs:boolean's, importing crypto/rand, leaves a
// later xs:string root importing math/rand its DecodeS.
func TestEmitFastEmitterImportNames(t *testing.T) {
	boolean, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "boolean"})
	const appendFn = "func(dst []byte, v bool) []byte {\n\t_ = rand.Reader\n\treturn strconv.AppendBool(dst, v)\n}"
	randBool := func(path string) value.Backend {
		return emitterBackend{"boolean", appendingEmitter{importingEmitter{boolean.Emitter, path, "rand.Int"}, appendFn, []string{"crypto/rand", "strconv"}}}
	}
	randString := emitterBackend{"string", importingEmitter{stringEmitter(t), "crypto/rand", "rand.Reader"}}
	appendOnly := value.Override(value.Override(strict.New(), emitterBackend{"boolean", appendingEmitter{boolean.Emitter, appendFn, []string{"crypto/rand", "strconv"}}}), emitterBackend{"string", importingEmitter{stringEmitter(t), "math/rand", "rand.Int"}})
	uBoolean := boolean
	uBoolean.Emitter = importingEmitter{importingEmitter{boolean.Emitter, "math/rand", "rand.Int"}, "crypto/rand", ""}
	both := func(path string) value.Backend {
		return value.Override(value.Override(strict.New(), randBool(path)), randString)
	}
	const (
		none = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`
		b    = `<xs:element name="b" type="xs:boolean"/>`
		s    = `<xs:element name="s" type="xs:string"/>`
		w    = `<xs:element name="w"><xs:complexType><xs:sequence><xs:any notQName="w"/></xs:sequence></xs:complexType></xs:element>`
		lax  = `<xs:element name="w"><xs:complexType><xs:sequence><xs:any processContents="lax" notQName="w"/></xs:sequence></xs:complexType></xs:element>`
		// wx is w whose wildcard does not admit s, and x a declaration of a complex
		// type it admits, holding a v of xs:boolean.
		wx = `<xs:element name="w"><xs:complexType><xs:sequence><xs:any notQName="w s"/></xs:sequence></xs:complexType></xs:element>`
		x  = `<xs:element name="x"><xs:complexType><xs:sequence><xs:element name="v" type="xs:boolean"/></xs:sequence></xs:complexType></xs:element>`
		// v is a top-level attribute declaration of xs:boolean, a declared
		// match of laxAnyAttribute.
		v               = `<xs:attribute name="v" type="xs:boolean"/>`
		laxAnyAttribute = `<xs:anyAttribute processContents="lax"/>`
		boolList        = `<xs:simpleType name="BL"><xs:list itemType="xs:boolean"/></xs:simpleType>`
		// unionList declares UB, a union whose second basic member is xs:boolean,
		// and UL, a list of it.
		unionList  = `<xs:simpleType name="UB"><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType><xs:simpleType name="UL"><xs:list itemType="UB"/></xs:simpleType>`
		intChild   = `<xs:element name="i" type="xs:int"/>`
		intRun     = `<xs:element name="i" type="xs:int" maxOccurs="2"/>`
		xb         = `<xs:complexType name="XB"><xs:sequence><xs:element name="v" type="xs:boolean"/></xs:sequence></xs:complexType>`
		strictOpen = `<xs:openContent>` + strictOther + `</xs:openContent><xs:sequence>` + intChild + `</xs:sequence>`
		// match is the staged function of v's match in o's DecodeO.
		match = "func decodeOAnyAttribute(lexical []byte) (bool, error) {"
	)
	decode := func(n string) string { return "func Decode" + n + "(data []byte) (" + n + ", error) {" }
	appendB := "func AppendB(dst []byte, v B) ([]byte, error) {"
	for _, tc := range []struct {
		name, layout, body string
		backend            value.Backend
		present, absent    []string
	}{
		{"root, Emit and EmitAppend", readmeLayout, b, both("math/rand"), []string{decode("B")}, []string{appendB, "func canonical"}},
		{"element-only, Emit and EmitAppend", readmeLayout, elementOnlyDecl("", boolChild, attribute), value.Override(strict.New(), randBool("math/rand")), []string{decode("O")}, []string{"func AppendO(", "func canonical"}},
		{"element-only, two Emits, then a root", none, elementOnlyDecl("", boolChild, attribute) + b, both("math/rand"), []string{decode("B")}, []string{decode("O"), "func parseO"}},
		{"no namespace, Emit and EmitAppend", none, b, both("math/rand"), []string{decode("B"), "func parseB(lexical []byte) (bool, error) {"}, nil},
		{"two roots", none, b + s, both("math/rand"), []string{decode("B")}, []string{decode("S"), "func parseS("}},
		{"two roots, math/rand/v2", none, b + s, both("math/rand/v2"), []string{decode("B")}, []string{decode("S"), "func parseS("}},
		{"choice, then a root", none, choiceDecl("", `<xs:element name="v" type="xs:boolean"/>`, "") + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		// The nested choice rows fail under the mutation of childWalk.children
		// that drops its groupSlot arm.
		{"nested choice, then a root", none, elementOnlyDecl("", `<xs:element name="i" type="xs:int"/><xs:choice><xs:element name="v" type="xs:boolean"/><xs:element name="j" type="xs:int"/></xs:choice>`, "") + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"nested type's nested choice, then a root", none, nestedDecl(`<xs:sequence><xs:element name="i" type="xs:int"/><xs:choice><xs:element name="v" type="xs:boolean"/><xs:element name="j" type="xs:int"/></xs:choice></xs:sequence>`) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		// The group alternative row fails under the mutation of branchChildren
		// that returns each branch's first child alone.
		{"group alternative, then a root", none, choiceDecl("", `<xs:element name="i" type="xs:int"/><xs:sequence><xs:element name="j" type="xs:int"/><xs:element name="v" type="xs:boolean"/></xs:sequence>`, "") + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"nested type, then a root", none, nestedDecl(`<xs:sequence><xs:element name="v" type="xs:boolean"/></xs:sequence>`) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		// The nested choice type row fails under the mutation of
		// childWalk.content that drops its nestedChoice arm.
		{"nested choice type, then a root", none, nestedDecl(`<xs:choice><xs:element name="v" type="xs:boolean"/><xs:element name="j" type="xs:int"/></xs:choice>`) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		// The second-level rows each fail under the mutation of
		// childWalk.content that skips a nestedChild among a nestedContent's
		// particles, the first, or a nestedChoice's alternatives, the second.
		{"second-level type, then a root", none, `<xs:complexType name="Q"><xs:sequence><xs:element name="v" type="xs:boolean"/></xs:sequence></xs:complexType>` + nestedDecl(`<xs:sequence><xs:element name="q" type="Q"/></xs:sequence>`) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"second-level type of a choice's alternative, then a root", none, `<xs:complexType name="Q"><xs:sequence><xs:element name="v" type="xs:boolean"/></xs:sequence></xs:complexType>` + nestedDecl(`<xs:choice><xs:element name="q" type="Q"/><xs:element name="j" type="xs:int"/></xs:choice>`) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		// The union particle row fails under the mutation of childFunctions that
		// drops its unionChild arm.
		{"union particle, then a root", none, elementOnlyDecl("", `<xs:element name="v"><xs:simpleType><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType></xs:element>`, "") + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		// The union attribute row fails with a unionMapping's functions its first
		// variant's alone.
		{"union attribute, then a root", none, emptyDecl(attributeOf(`<xs:union memberTypes="xs:int xs:boolean"/>`)) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"wildcard matches", none, w + b + s, both("math/rand"), []string{decode("W"), decode("B"), "func decodeB(lexical []byte) (B, error) {"}, []string{decode("S"), "func decodeS("}},
		{"wildcard list match", none, w + restrictList("xs:boolean", "") + s, both("math/rand"), []string{decode("W"), decode("L")}, []string{decode("S"), "func decodeS("}},
		{"lax wildcard matches", none, lax + b + s, both("math/rand"), []string{decode("W"), decode("B"), "func decodeB(lexical []byte) (B, error) {"}, []string{decode("S"), "func decodeS("}},
		{"lax wildcard list match", none, lax + restrictList("xs:boolean", "") + s, both("math/rand"), []string{decode("W"), decode("L")}, []string{decode("S"), "func decodeS("}},
		// The functions of a match of a complex type are reached by the entry whose
		// wildcard matches it: w's x keeps rand, and s, behind it, loses it. Where s
		// is reached first, by its own root or, among w's matches, as one of a
		// simple type ahead of x, x is no match and has no DecodeX, and w keeps its
		// match s or, where s is none, has none left.
		{"match of a complex type, then a root", none, wx + s + x, both("math/rand"), []string{decode("W"), decode("X"), "func matchX(r nodeReader, n *xmltree.StartElement, parent idElement) bool {"}, []string{decode("S"), "func decodeS("}},
		{"match of a simple type, then one of a complex type", none, w + x + s, both("math/rand"), []string{decode("W"), decode("S")}, []string{decode("X"), "func matchX("}},
		{"root, then a match of a complex type", none, s + w + x, both("math/rand"), []string{decode("S"), decode("W")}, []string{decode("X"), "func matchX("}},
		{"root, then the one match, of a complex type", none, s + wx + x, both("math/rand"), []string{decode("S")}, []string{decode("W"), decode("X"), "func matchX(r nodeReader, n *xmltree.StartElement, parent idElement) bool {"}},
		// The wildcard alternative and sequence rows fail under the mutation of
		// childFunctions that drops its wildcardChild arm.
		{"wildcard alternative's matches", none, choiceDecl("", strictOther, "") + b + s, both("math/rand"), []string{decode("O"), decode("B"), "func decodeB(lexical []byte) (B, error) {"}, []string{decode("S"), "func decodeS("}},
		{"nested type's wildcard alternative's matches", none, nestedDecl(`<xs:choice>`+strictOther+`</xs:choice>`) + b + s, both("math/rand"), []string{decode("O"), decode("B"), "func decodeB(lexical []byte) (B, error) {"}, []string{decode("S"), "func decodeS("}},
		{"sequence's wildcard's matches", none, elementOnlyDecl("", intChild+strictOther, "") + b + s, both("math/rand"), []string{decode("O"), decode("B"), "func decodeB(lexical []byte) (B, error) {"}, []string{decode("S"), "func decodeS("}},
		// The open content rows fail under the mutation of contentBelow, the
		// first, and of childWalk.content, the second, that reads the particles
		// alone.
		{"open content's matches", none, `<xs:element name="o"><xs:complexType>` + strictOpen + `</xs:complexType></xs:element>` + b + s, both("math/rand"), []string{decode("O"), decode("B"), "func decodeB(lexical []byte) (B, error) {"}, []string{decode("S"), "func decodeS("}},
		{"nested type's open content's matches", none, nestedDecl(strictOpen) + b + s, both("math/rand"), []string{decode("O"), decode("B"), "func decodeB(lexical []byte) (B, error) {"}, []string{decode("S"), "func decodeS("}},
		// The substitution group row fails under the mutation of
		// childWalk.children that lists no member of a sumChild.
		{"ref to substitution head, then a root", none, elementOnlyDecl("", `<xs:element ref="h"/>`, "") + s + `<xs:element name="h" type="xs:boolean"/><xs:element name="m" type="xs:boolean" substitutionGroup="h"/>`, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		// The nillable root row fails where the root does not reach xs:boolean's
		// function, which isNilled calls, the other two where the child does not,
		// and the last where the child does not reach its content's own.
		{"nillable root, then a root", none, `<xs:element name="i" type="xs:int" nillable="true"/>` + s, both("math/rand"), []string{"func DecodeI(data []byte) (Nillable[I, struct{}], error) {"}, []string{decode("S"), "func parseS("}},
		{"nillable child, then a root", none, elementOnlyDecl("", `<xs:element name="i" type="xs:int" nillable="true"/>`, "") + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"nillable child's leaf", none, elementOnlyDecl("", `<xs:element name="i" type="xs:string" nillable="true"/>`, "") + b, both("math/rand"), []string{decode("B")}, []string{decode("O"), "func parseO"}},
		// The {type table} rows, with the all's below, fail under the mutation of
		// childWalk.children that lists nothing below a tabledChild, the first and
		// the last under the one of contentBelow that drops its tableRoot arm, and the
		// first under the one that drops the functions of tableRoot.reached.
		{"type a {type table} selects, then a root", none, xb + `<xs:element name="o" type="xs:anyType"><xs:alternative test="@k='a'" type="XB"/></xs:element>` + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"child of a type a {type table} selects, then a root", none, xb + elementOnlyDecl("", `<xs:element name="i"><xs:alternative test="@k='a'" type="XB"/></xs:element>`, "") + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		// This row, of a nested type's all, fails under the one of childWalk.content
		// that skips a nestedContent of an allContent too. The {test} rows fail under
		// the mutation of childFunctions that drops its tabledChild arm.
		{"cast of a {test}, then a root", none, testedDecl("o", "xs:boolean(@k)") + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"root, then a cast of a child's {test}", none, s + elementOnlyDecl("", testedDecl("i", "not(@k cast as xs:boolean)"), ""), both("math/rand"), []string{decode("S")}, []string{decode("O")}},
		{"child of an all of a type a {type table} selects, then a root", none, xb + nestedDecl(`<xs:all><xs:element name="i"><xs:alternative test="@k='a'" type="XB"/></xs:element></xs:all>`) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"type a {type table} selects, with a match of a complex type, then a root", none, `<xs:complexType name="W"><xs:sequence><xs:any notQName="o s"/></xs:sequence></xs:complexType><xs:element name="o" type="xs:anyType"><xs:alternative test="@k='a'" type="W"/></xs:element>` + s + x, both("math/rand"), []string{decode("O"), "func matchX(r nodeReader, n *xmltree.StartElement, parent idElement) bool {"}, []string{decode("S"), "func parseS("}},
		{"list, then a root", none, restrictList("xs:boolean", "") + s, both("math/rand"), []string{decode("L")}, []string{decode("S"), "func parseS("}},
		{"empty content, then a root", none, emptyDecl(boolAttribute) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"attribute wildcard's declared match, then a root", none, v + emptyDecl(laxAnyAttribute) + s, both("math/rand"), []string{decode("O"), match}, []string{decode("S"), "func parseS("}},
		{"element-only attribute wildcard's declared match, then a root", none, v + elementOnlyDecl("", intChild, laxAnyAttribute) + s, both("math/rand"), []string{decode("O"), match}, []string{decode("S"), "func parseS("}},
		{"empty content, a use before a declared match", none, v + emptyDecl(attribute+laxAnyAttribute), both("math/rand"), []string{decode("O")}, []string{match}},
		{"element-only, a use before a declared match", none, v + elementOnlyDecl("", intChild, attribute+laxAnyAttribute), both("math/rand"), []string{decode("O")}, []string{match}},
		{"element-only, a declared match before a particle", none, v + elementOnlyDecl("", child, laxAnyAttribute) + b, both("math/rand"), []string{decode("B")}, []string{decode("O"), match}},
		// The choice rows each fail under the mutation of choiceContent.reached
		// that drops the matches' functions, the use row alone under the one
		// that puts them before the uses', and the alternative row alone under
		// the one that puts them after the alternatives'.
		{"choice attribute wildcard's declared match, then a root", none, v + choiceDecl("", intChild, laxAnyAttribute) + s, both("math/rand"), []string{decode("O"), match}, []string{decode("S"), "func parseS("}},
		{"choice, a use before a declared match", none, v + choiceDecl("", intChild, attribute+laxAnyAttribute), both("math/rand"), []string{decode("O")}, []string{match}},
		{"choice, a declared match before an alternative", none, v + choiceDecl("", child, laxAnyAttribute) + b, both("math/rand"), []string{decode("B")}, []string{decode("O"), match}},
		// The flattened content rows each fail under the mutation of
		// flattenedContent.reached that drops the branches' functions, the
		// first and the last, or the matches', all but the first, the use row
		// alone under the one that puts them before the uses', and the branch
		// row alone under the one that puts them after the branches'.
		{"flattened content, then a root", none, choiceDecl(` maxOccurs="2"`, `<xs:element name="v" type="xs:boolean" maxOccurs="2"/>`, "") + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"flattened content attribute wildcard's declared match, then a root", none, v + choiceDecl(` maxOccurs="2"`, intRun, laxAnyAttribute) + s, both("math/rand"), []string{decode("O"), match}, []string{decode("S"), "func parseS("}},
		{"flattened content, a use before a declared match", none, v + choiceDecl(` maxOccurs="2"`, intRun, attribute+laxAnyAttribute), both("math/rand"), []string{decode("O")}, []string{match}},
		{"flattened content, a declared match before a branch", none, v + choiceDecl(` maxOccurs="2"`, `<xs:element name="j" type="xs:int" maxOccurs="2"/>`+child, laxAnyAttribute) + b, both("math/rand"), []string{decode("B")}, []string{decode("O"), match}},
		// The nested flattened type row fails under the mutation of
		// childWalk.content that drops its nestedFlattened arm.
		{"nested flattened type, then a root", none, nestedDecl(`<xs:choice maxOccurs="2"><xs:element name="v" type="xs:boolean" maxOccurs="2"/></xs:choice>`) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"simple content, then a root", none, emptyDecl(simpleBody("xs:boolean", "")) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"simple content, a use before a declared match", none, v + emptyDecl(simpleBody("xs:int", attribute+laxAnyAttribute)), both("math/rand"), []string{decode("O")}, []string{match}},
		// The simple content's value row fails under the mutation of
		// simpleContentRoot.reached that puts its leaf's function first.
		{"simple content, a declared match before the value", none, v + emptyDecl(simpleBody("xs:string", laxAnyAttribute)) + b, both("math/rand"), []string{decode("B")}, []string{decode("O"), match}},
		// The nested simple content row fails under the mutation of
		// childFunctions that drops its nestedSimple arm.
		{"nested simple content, then a root", none, nestedDecl(simpleBody("xs:boolean", "")) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"nested empty type's use, then a root", none, nestedDecl(boolAttribute) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		// The nested type's {attribute wildcard} row fails under the mutation of
		// childFunctions that drops a nestedVariety's attributeWildcard's
		// matches.
		{"nested type's {attribute wildcard}'s declared match, then a root", none, v + nestedDecl(laxAnyAttribute) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		// The four rows of a list in a field each fail with a listValue's
		// functions none.
		{"list child, then a root", none, elementOnlyDecl("", childOf(`<xs:list itemType="xs:boolean"/>`), "") + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"list attribute, then a root", none, emptyDecl(attributeOf(`<xs:list itemType="xs:boolean"/>`)) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"list simple content, then a root", none, boolList + emptyDecl(simpleBody("BL", "")) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"attribute wildcard's list match, then a root", none, boolList + `<xs:attribute name="v" type="BL"/>` + emptyDecl(laxAnyAttribute) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		// The rows of a union in a list or in simple content each fail with a
		// unionMapping's functions its first variant's alone.
		{"list of a union, then a root", none, unionList + `<xs:element name="l" type="UL"/>` + s, both("math/rand"), []string{decode("L")}, []string{decode("S"), "func parseS("}},
		{"list of a union child, then a root", none, unionList + elementOnlyDecl("", `<xs:element name="v" type="UL"/>`, "") + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"simple content of a union, then a root", none, unionList + emptyDecl(simpleBody("UB", "")) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"nested simple content of a union, then a root", none, unionList + nestedDecl(simpleBody("UB", "")) + s, both("math/rand"), []string{decode("O")}, []string{decode("S"), "func parseS("}},
		{"one function, both paths", none, b + s, value.Override(strict.New(), emitterBackend{"boolean", importingEmitter{importingEmitter{boolean.Emitter, "math/rand", "rand.Int"}, "crypto/rand", ""}}), []string{decode("S")}, []string{decode("B"), "func parseB("}},
		// A nested type's declared match is reached behind its particles, so it
		// is the one refused: listed ahead of what its type takes, a nestedChild
		// has the particle refused, and DecodeO gone.
		{"nested type, a particle before a declared match", none, v + nestedDecl(`<xs:sequence>`+child+`</xs:sequence>`+laxAnyAttribute), both("math/rand"), []string{decode("O")}, []string{"func decodeTAnyAttribute(lexical []byte) (bool, error) {"}},
		// xsi:nil is read ahead of the content: a nillableChild listed behind
		// that has xs:boolean's function refused, and DecodeO gone.
		{"nillable nested type, xsi:nil before a declared match", none, `<xs:attribute name="v" type="xs:string"/>` + strings.Replace(nestedDecl(laxAnyAttribute), `type="T"/>`, `type="T" nillable="true"/>`, 1), both("math/rand"), []string{decode("O")}, []string{"func parseT("}},
		// q's admission withholds xs:boolean's function, reached after s, and
		// r's does anew, so each of the two is of a nested type T of its own,
		// whose one source calls itself under each one's name.
		{"a type that reaches itself, under two admissions", none, s + v + `<xs:complexType name="T"><xs:sequence><xs:element name="t" type="T" minOccurs="0"/></xs:sequence>` + laxAnyAttribute + `</xs:complexType>` + mutualRoot("T") + `<xs:element name="q" type="T"/>`, both("math/rand"), []string{decode("S"), decode("RT"), decode("Q"), "func decodeT(r nodeReader, n *xmltree.StartElement) (T, bool) {", "func decodeT2(r nodeReader, n *xmltree.StartElement) (T, bool) {"}, []string{"func decodeT3("}},
		// r's raw hold asks xs:boolean's function ahead of xs:string's, whichever
		// of the two a child or an attribute is mapped by, so rawContent refuses
		// the second. A hold renderFast reads from anywhere but a fast function,
		// after the last is admitted, has both, whose imports redeclare rand.
		{"raw hold, two children, then their roots", none, `<xs:element name="r"/>` + b + s + `<xs:element name="r2"/>`, both("math/rand"), []string{decode("R"), decode("B"), decode("R2"), "\treturn !(slices.Contains([][2]string{{\"\", \"s\"}}, [2]string{n.Name().Space(), n.Name().Local()}))"}, []string{decode("S"), "func parseS("}},
		{"raw hold, a child before an attribute", none, `<xs:attribute name="v" type="xs:string"/><xs:element name="r"/>` + b, both("math/rand"), []string{decode("R"), decode("B"), "\t\tif name[0] == xsiNamespace && name[1] != \"schemaLocation\" && name[1] != \"noNamespaceSchemaLocation\" || slices.Contains([][2]string{{\"\", \"v\"}}, name) {"}, []string{"func parseRaw("}},
		// o's use k, and v in the match x of r's hold, are reached ahead of the
		// hold's match s, so the hold refuses s: reached ahead of a fast
		// function's own content, it has o decline, and ahead of what a match
		// holds, it refuses x.
		{"raw hold behind a use", none, elementOnlyDecl("", `<xs:element name="e"/>`, boolAttribute) + s, both("math/rand"), []string{decode("O"), "\treturn !(slices.Contains([][2]string{{\"\", \"s\"}}, [2]string{n.Name().Space(), n.Name().Local()}))"}, []string{decode("S"), "func parseS("}},
		{"raw hold behind what its match holds", none, `<xs:element name="r"/>` + s + x, both("math/rand"), []string{decode("R"), "\t\treturn holdMatch(r, n, parent, matchX)", "\treturn !(slices.Contains([][2]string{{\"\", \"s\"}}, [2]string{n.Name().Space(), n.Name().Local()}))"}, []string{decode("S"), "func parseS("}},
		{"root without AppendB, then a root", none, b + s, appendOnly, []string{decode("B"), decode("S")}, nil},
		{"element-only without AppendO, then a root", none, elementOnlyDecl("", boolChild, boolAttribute) + s, appendOnly, []string{decode("O"), decode("S")}, nil},
		{"one literal reached twice", none, b + `<xs:simpleType name="u"><xs:restriction base="xs:boolean"/></xs:simpleType><xs:element name="e" type="u"/>`, value.Override(value.Override(strict.New(), randBool("math/rand")), namedBackend{xsd.QName{Local: "u"}, uBoolean}), []string{decode("B"), decode("E")}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, tc.layout+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: tc.backend}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, tc.present, tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// freshEmitter is Emitter but for Emit, whose function, where Emitter's
// answers ok, opens with a comment counting the calls *calls holds, so each
// call returns a new literal, and which answers ok false from the call past
// limit on. It differs from importingEmitter, whose answer is a function of
// its target alone, in holding state across calls.
type freshEmitter struct {
	value.Emitter
	calls *int
	limit int
}

func (e freshEmitter) Emit(target reflect.Type) (string, []string, bool) {
	*e.calls++
	fn, imports, ok := e.Emitter.Emit(target)
	if !ok || *e.calls > e.limit {
		return "", nil, false
	}
	signature, body, _ := strings.Cut(fn, "{\n")
	return signature + "{\n\t// call " + strconv.Itoa(*e.calls) + "\n" + body, imports, true
}

// TestEmitFastEmitterImportNamesBound pins admitted's bound on asking
// fastFunction again: xs:boolean's root b keeps rand, its Emit importing
// math/rand, and xs:string's Emit, importing crypto/rand, returns a new
// literal on each call, so each answer reaching it reaches a function admit
// has not withheld. Each row's file holds its present lines and none of its
// absent ones and type-checks with xsd_gen.go, and xs:string's Emit is called
// calls times. s's first answer reaches one function, so s gets no DecodeS
// once two answers asked again reach such a function. A strict wildcard
// wrapper w's first answer reaches three functions, the Emit functions of its
// matches b, c, xs:decimal's, importing crypto/rand, and s, so w gets no
// DecodeW once four answers asked again reach such a function, though each of
// them, c's match dropped, reaches two; c, colliding with b, gets no DecodeC,
// and s is asked three times as in the first row: 8 calls. The other 8 are of
// admissionOf, whose one candidate is w and which asks s of w's content
// once each time: ahead of the declarations, and behind each of the 4, 1 and 2
// answers of w, c and s that admitted asks again after. limit, past which the Emitter
// answers ok false, keeps the test from hanging where the bound is absent,
// the call count then failing it. fastdecline.Declines, asked after Generate,
// names each declaration without a DecodeN under the Condition of the ask that
// returned: AskBound for s and w, met by asking again, and EmitWithheld for c,
// whose last ask withholds its Emit function.
func TestEmitFastEmitterImportNamesBound(t *testing.T) {
	boolean, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "boolean"})
	decimal, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"})
	const (
		b = `<xs:element name="b" type="xs:boolean"/>`
		c = `<xs:element name="c" type="xs:decimal"/>`
		s = `<xs:element name="s" type="xs:string"/>`
		w = `<xs:element name="w"><xs:complexType><xs:sequence><xs:any notQName="w"/></xs:sequence></xs:complexType></xs:element>`
	)
	decode := func(n string) string { return "func Decode" + n + "(data []byte) (" + n + ", error) {" }
	for _, tc := range []struct {
		name            string
		body            string
		present, absent []string
		calls           int
		declines        []fastdecline.Decline
	}{
		{"two roots", b + s, []string{decode("B")}, []string{"func DecodeS(", "func parseS(", "// call"}, 3,
			[]fastdecline.Decline{{Element: xsd.QName{Local: "s"}, Condition: fastdecline.AskBound}}},
		{"wildcard matches, then a root", b + w + c + s, []string{decode("B")}, []string{"func DecodeW(", "func DecodeC(", "func DecodeS(", "// call"}, 16,
			[]fastdecline.Decline{{Element: xsd.QName{Local: "w"}, Condition: fastdecline.AskBound}, {Element: xsd.QName{Local: "c"}, Condition: fastdecline.EmitWithheld}, {Element: xsd.QName{Local: "s"}, Condition: fastdecline.AskBound}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			backend := value.Override(value.Override(value.Override(strict.New(), emitterBackend{"boolean", importingEmitter{boolean.Emitter, "math/rand", "rand.Int"}}), emitterBackend{"decimal", importingEmitter{decimal.Emitter, "crypto/rand", "rand.Reader"}}), emitterBackend{"string", freshEmitter{importingEmitter{stringEmitter(t), "crypto/rand", "rand.Reader"}, &calls, 100}})
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: backend}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, tc.present, tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
			if calls != tc.calls {
				t.Errorf("xs:string's Emit called %d times; want %d", calls, tc.calls)
			}
			declines, err := fastdecline.Declines(schema, backend)
			if err != nil || !slices.Equal(declines, tc.declines) {
				t.Errorf("fastdecline.Declines = %v, %v, want %v", declines, err, tc.declines)
			}
		})
	}
}

// TestFastSpecialBackends pins what a backend changes of a special type's fast
// function, none of it: under one that maps xs:boolean alone, with no Emitter,
// any and atom, of xs:anySimpleType and xs:anyAtomicType, each get a DecodeN,
// the two sharing one function, where b, of xs:boolean, declines on
// AtomicNoEmitter and s, of xs:string, whose chain it maps no type of, on
// AtomicUnmappedChain; and under one whose xs:string Emitter writes that same
// function's literal, s and any share it too, whichever comes first, under the
// comment that names no Emitter. The fast file of each row holds its present
// lines and none of its absent ones and type-checks with xsd_gen.go.
func TestFastSpecialBackends(t *testing.T) {
	const (
		anyDecl  = `<xs:element name="any" type="xs:anySimpleType"/>`
		atomDecl = `<xs:element name="atom" type="xs:anyAtomicType"/>`
		b        = `<xs:element name="b" type="xs:boolean"/>`
		s        = `<xs:element name="s" type="xs:string"/>`
	)
	decode := func(n string) string { return "func Decode" + n + "(data []byte) (" + n + ", error) {" }
	same := value.Override(strict.New(), emitterBackend{"string", fixedEmitter{specialFunction.literal, nil}})
	for _, tc := range []struct {
		name, body      string
		backend         value.Backend
		present, absent []string
		declines        []fastdecline.Decline
	}{
		{"no Emitter", anyDecl + b + atomDecl + s, emitterBackend{local: "boolean"},
			[]string{decode("Any"), decode("Atom"), "// parseAny returns lexical as a string, unchanged.", "func parseAny(lexical []byte) (string, error) {"},
			[]string{"func DecodeB(", "func DecodeS(", "func parseAtom(", " is the function an Emitter"},
			[]fastdecline.Decline{{Element: xsd.QName{Local: "b"}, Condition: fastdecline.AtomicNoEmitter}, {Element: xsd.QName{Local: "s"}, Condition: fastdecline.AtomicUnmappedChain}}},
		{"Emitter's first", s + anyDecl, same,
			[]string{decode("S"), decode("Any"), "// parseS returns lexical as a string, unchanged."}, []string{"func parseAny(", " is the function an Emitter"}, nil},
		{"Emitter's second", anyDecl + s, same,
			[]string{decode("Any"), decode("S"), "// parseAny returns lexical as a string, unchanged."}, []string{"func parseS(", " is the function an Emitter"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: tc.backend}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, tc.present, tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
			declines, err := fastdecline.Declines(schema, tc.backend)
			if err != nil || !slices.Equal(declines, tc.declines) {
				t.Errorf("fastdecline.Declines = %v, %v, want %v", declines, err, tc.declines)
			}
		})
	}
}

// declinesSchema declares one top-level element per row of TestFastDeclinesNameEachCondition: ok, which the fast file admits, and one declining on each
// Condition its row names. nv is nillable with a default {value constraint}, fx of xs:boolean and ecsp of xs:anySimpleType with a fixed one, and each gets a
// DecodeN; nf, which is nillable, and ecym are of xs:yearMonthDuration and fixed P0M, a value of no canonical form; and each from ecq to ecan has, itself or
// its child c, a {value constraint}, of its Condition but ecub's and ecul's: from ecq to ecqf a default and a fixed one over xs:QName, eca a fixed one over
// xs:anyType itself, ecql and ecqlf over a list of xs:QName, ecqs over simple content of it, ecqc's c over it and ecnc's over xs:NOTATION, each from ecu to
// ecul a fixed one over a union: ecu's P0M of xs:int and xs:yearMonthDuration, whose primitive's form for it, PT0S, the second's mapping refuses, ecuc's c 1.5
// of xs:int and xs:decimal, whose form the first's stage does not admit, ecub's of an enumeration over an xs:boolean variant, and ecul's of an xs:NMTOKENS
// member, ecuq's the fixed a:b of xs:gMonth, xs:QName and xs:long, ecuqs's and ecuqn's the default xs:a and nob:a, nob unbound, of xs:QName and xs:string, and
// ecac's c, and ecan's at the second nested level, over xs:anyType itself; nk carries a key over its optional nillable child and ns, a nillable simple root,
// and nsv, a nillable root of simple content, one over itself each; and nx carries a unique over a repeated nillable child's @xsi:nil, which np's over itself,
// of xs:int and not nillable, may not carry, so that np gets a DecodeN. pd, of xs:precisionDecimal, gets a DecodeN; each of pdtd, pdbz, pdez and pdas is a
// restriction of it: by a totalDigits past an int32, a minInclusive and an enumeration of a zero whose canonical form strict's Canonical refuses, and a pattern
// and an assertion, the last declining on the assertion's Condition; boa, dta and yma are restrictions of xs:boolean, xs:dayTimeDuration and xs:yearMonthDuration
// by an assertion, ymbz, ymez, ymlz and ymuz declare the P0M of a bound, of an enumeration, of a list's and of a union's, and dyu is a union of the two duration
// types, of one primitive, whose enumeration's P1D the second refuses; scu carries a unique over its repeated child's simple content, of a union; each element
// from scuid to scidr holds simple content: scuid's and scuidr's of a union of an xs:int and then a basic member of role xs:ID and xs:IDREF, scue's of UEI, a
// union of an xs:ENTITY and an xs:ID, scid's of xs:ID and scidr's of xs:IDREF; scfw's and, in its child n, nsfw's has an {attribute wildcard}, under a unique
// whose field selects an attribute of it; pdle is a list root of xs:precisionDecimal with an enumeration, and pdum a unique over a repeated child of it. Each
// element from vqd to vym has empty content and one constrained attribute use, declining on its row's Condition: vqd, vqf and vnd one of xs:QName, by default and
// required and fixed, and of an enumerated xs:NOTATION by default; vuf ecu's of a use; vutw one fixed 2 of the declaration gufix, of a union, fixed 1; vuq, vuqs
// and vuqn ecuq's, ecuqs's and ecuqn's of a use; vtw one fixed 01 of the declaration gfix, fixed 1; and vym ecym's of a use. wmx's sequence of one wildcard
// alone, mixed, and wox's, under an {open content}, each occur at most once, itself or its wildcard, and decline as one occurring exactly once does. tzl restates
// xs:dateTimeStamp's explicitTimezone after its own enumeration, which its {facets} then hold ahead of it. Each element from uid to uq is a union root declining
// on its row's Condition: uid, uidr and uent a basic member of role xs:ID, xs:IDREF and xs:ENTITY, each after an xs:int one but uid; ul an xs:NMTOKENS member; ua
// an assertion; um a member union Pos restricts with a pattern; ub an enumeration over an xs:boolean variant; uf the member 1.5 of xs:int's ·primitive·, which
// its enumeration stage does not admit; uq the enumeration xs:a over an xs:QName variant after an xs:int one. Each of ucl and ucq holds a union child c declining
// on its row's Condition: ucl an xs:NMTOKENS member and ucq uq's variants under the enumeration 1; urf's and trf's particles refer to ub and tab, a union with
// that enumeration and an element with a {type table}. Each element from ual to uakr has, itself or on its child, a use of an attribute a of a union type,
// declining on its row's Condition: ual an xs:NMTOKENS member; uamt's repeated child c, of UAT, under a unique over its @a, and uakr, of UAT itself, under a key
// over its @a and a keyref to it, a use of a union carrying no leaf for either to compare. ql, a list of xs:QName with an enumeration, qe, a restriction of
// xs:QName with an enumeration, and ne, a restriction of xs:NOTATION with an enumeration naming the declared notation png, each get a DecodeN; qa, a restriction
// of xs:QName with an assertion, declines on it, and nt, of xs:NOTATION itself, which has no enumeration, on its NOTATION test. g1's child g is of the nested
// type G, whose child c is of CC, whose own child c, at a third nested level, is of type C, under a unique over C's b. key carries a key and then a keyref to it,
// each over itself, a simple root, whose site carries no leaf for the keyref's member to share with the key's, pic a key, by reference also its child c's, and a
// keyref to it, and each other element from uwc on a unique, but urk, ukh, ukn, ukm, ukp, uxa, umk and umr a key, declining on its row's Condition: uwc over
// itself, a skip wildcard's wrapper, uwm and uwl over a strict and a lax one's child, the strict one matching ok, uws over a content sequence's, a lax one after
// its child a, ura and urn with a selector into an element of xs:anyType itself, ura's child a and the particle r of urn's child n, of the nested type RT, urh
// over the other particle of a flattened choice of one, uro and urk, itself of xs:anyType, urk under a key and a keyref to it, with a selector into it, usu and
// ufu with a selector and a field of the Wildcard *:c, which icpath does not compile, ufc, uyc and uyf with a field selecting the complex document element, of a
// sequence's, a choice's and a flattened content, ufx one selecting xsi:schemaLocation, ufw, uyw and uyg one selecting an attribute of an element with an
// {attribute wildcard}, of empty, a choice's and a flattened content, ukh one over @x of its root of xs:boolean, which every document holds and which has no @x,
// ukn one over the field e at the selector .|c of its root of type KO, which holds no e, and at its one child c, of type KW, whose e repeats, so declining on the
// root's short target, ukc one of ukn's selector and field whose child c, of type KC, holds an e of the complex type ET, so declining on c's field before the
// root's short target, ukm one over @x at the selector .|p|q of its root, which has no @x, and of its children p of PT and q of QT, whose @x differ in type, so
// declining on the root's short target before the members' types, ukp one over @y at the selector .|p of its root and of its optional child p of PT, neither of
// which has a @y, so declining on the root's short target though p's, after it, is not one every document holds, umt over a child of xs:string and one of
// xs:token, uxa over the alternatives of a choice occurring once, of xs:string and of xs:int, though no document holds both, umg over a repeated child of
// xs:hexBinary, and umw over the t of its a and of its b, one particle, of xs:hexBinary, at two places, and umq over a child p whose @x is an xs:string and which
// has no @y, so is no member of the qualified node set, and a child q whose @x is an xs:int, umu and umuf over a repeated child of a union type, umuf's fixed,
// whose site carries no leaf, and umc over a repeated child's a|b, an xs:int and an xs:string; ums and uma over a repeated child's @k, untyped, so of
// xs:anySimpleType, and of xs:anyAtomicType, and umk a key over its child p's untyped @k and a keyref to it over its child q's, each child occurring once, and
// umr a key over its optional child p's @y, which p has not, and a keyref to it over q's @k, so that the keyref's leaf alone is one of a special type. Each
// element after umr but ufm, ufo and ufd has a unique of one target, the document element or its one child, declining on a field that selects: of ufs, the root
// of xs:boolean, @*, both xsi attributes every element may carry; of ufk, its one child of a nested type of empty content, itself; of ufy, the empty root itself;
// of ufe, an attribute of the element-only root, which has an {attribute wildcard}; of ufh, the use b of its one child h, of the nested type UW of empty content,
// which has an {attribute wildcard}; of ufp, the empty root itself and @*, declining on the complex node before the xsi attributes; and of ufq, @* of the empty
// root, which has an {attribute wildcard}, declining on the xsi attributes before it. ufn, ufm, ufo and ufd each get a DecodeN, whose unique of one target, the
// document element, has a field that can select two nodes, counted at run time: a repeated child, two children, two attribute uses beside a child, and two of an
// empty root. uhs, unh and xuh each get one too, under a unique whose path crosses a held content sequence: the root's, that of its child h of NH, and that of
// h's child q of XUHQ. snhc's child h is of a nested type NHC whose content sequence is held and holds a choice. The content particle of each element from snt to
// ceu but snu and cfo occurs other than once. snt's, a sequence of c 1..2, and sht's and cht's, a sequence and a choice of c 2..2, which "# Particles" does not
// flatten, each occur at most 70000 times, too wide for an xsd.Matcher, and snu's n is of the nested type SNU of snt's content. "# Particles" flattens that of
// each from sfg to fsw, cfo's among them, whose choice occurs once and is flattened by its emptiable alternative, a sequence: sfg's and sfr's a sequence holding,
// after c 1..2, an optional sequence, inline and by <group ref>; sfw's one holding a wildcard there, and sfm's a mixed one, fixed; cfg's, cfr's and cfm's a
// choice, its second alternative a sequence, inline and by <group ref>, and its content mixed, fixed; fsb's a choice of aB and a-b, two names one field name
// renders, and fsw's one of an element any and a wildcard. cem and ceu are choices of no particle occurring at most twice and without bound, which choiceOf
// declines on {particles} before their occurrence. Each element from sne to snf holds, after an element particle c, a model group particle of its content
// sequence: sne a choice of no particle, occurring exactly once, which goshape.ParticleHold answers OnceChoice for; snn a child n of a nested type whose content
// sequence holds the required one, declining as sne does; snr the <group ref> to the empty sequence GQ, which repeats and which "# Particles" so flattens, and
// snv a choice, occurring once, one alternative of which is an empty sequence, flattened too; and snf a choice whose alternative is an emptiable sequence, which
// "# Particles" flattens. Each element from hio to hic holds a model group held by its occurrence inside another so held: hio's, an optional choice, in an
// optional sequence; hir's, an optional sequence, in a repeated one; hia's, one in the alternative of a repeated choice; hiq's, a choice, in a content sequence
// occurring at most once; and hic's, one in an alternative of a content choice doing so. snw's sequence of d 2..2, after c, occurs at most 70000 times, so that
// its type, whose content sequence is spliced, has no xsd.Matcher. hsw, hcw, hsd and hbw each hold a skip wildcard inside a nested group held by its occurrence,
// declining on TermSequenceWildcard: itself in an optional sequence and in a repeated choice, in a choice of an optional sequence, and in an optional sequence of
// a content choice's alternative. shc holds a choice occurring once that sequenceTerms admits as a choiceTerm, after c, in a content sequence occurring at most
// once, so held. Each element from ncw on holds a child n of a nested type whose content particle's term is no sequence: ncw's NW a choice beside whose
// alternative z sit a strict ##other wildcard, which no top-level declaration matches, and a skip ##local one, which every declaration's name goes to, so that
// attributesTo reading any wildcard's answer as the first one's admits ncw; ncp's and ncm's NM a mixed choice, ncm's n fixed and ncp's not, so that ncp, ahead of
// it, gets a DecodeN. Each element from xr to xuy but xrh and xrm, and xuo and xum, a head and its member, has a unique, over what stands below a child of a
// nested type: xr's XR reaches itself through its content sequence, xra's XRA through an alternative of its content choice, xrf's XRF through a flattened choice,
// xrs's XRS through each member of the group its <element ref> names, xrc's XRC and xrq's XRQ through a choice and an optional sequence its content sequence
// holds, and xrl's XRL through a nillable child; xcc's child g is of a type whose child h is of one whose child q, at a third nested level, is of a choice, and
// the v of xsv, xsc and xsf, there too, of simple content, below a content sequence, a choice and a flattened choice. The child h of each other one is of a
// nested type whose one particle q is of a second one, that of xuh, which gets a DecodeN, of a held sequence, and xuy's an element of xs:anyType itself, which
// the selector descends into. xuc, xuf and xus get a DecodeN too, each holding xuh's two nested types, which reach the second nested level: xuc in a choice, xuf
// in a flattened choice, and xus in a choice and an optional sequence its content sequence holds and in each member of the group its <element ref> names. Each
// element from grc on reaches a <group ref>. grc's, in its content choice, and grs's, in a choice of its content sequence, is an alternative, to the sequence
// group GS, that repeats, so held in a choice's branch struct. Each element from gsi on reaches an <element ref> to the head of a substitution group declared
// from ih to km, one of whose members brings its Condition: gsi's im is of xs:ID, gsr's rm of xs:IDREF, gsl's lm is nillable, which itself gets a DecodeN, and
// gsk's km carries by reference the key that gsk's own keyref refers to, where the head is none of these. Each element from ocn to oct has an {open content}, of
// its own type or of the type of its child t: ocn's and ocm's strict, each admitting no top-level declaration's name; och's beside a held sequence, oca's a held
// all and ocf's a flattened sequence; ocu's and ocv's lax, under a unique whose selector reaches its children; and ocw's, ocs's and oct's skip, of {mode}
// interleave, suffix and interleave, beside a sequence holding a wildcard, itself, in a choice and by <group ref>, each of which TermSequenceWildcard declines.
// ocb's and ocd's child t is of a type whose content particle's term is an all: ocb's held, beside a skip one, and ocd's spliced, beside a strict one admitting
// no top-level declaration's name. Each element from cah to cay has a choice one alternative of which, or two of cas's, is a model group: cah's a sequence
// occurring without bound, so held; cae's a sequence of no particle, by which "# Particles" flattens the content choice, and caf's one holding a choice "#
// Particles" flattens; cas's two choices of two elements each beside an element choice, whose three branch structs each have one field Choice; and caq's, cav's,
// by <group ref>, and cay's a sequence whose second particle has a {value constraint} of its Condition, a default one over xs:QName and a fixed one over ecu's
// union and over xs:anyType itself. Each element from ltd to lvq is of a list type or holds a list in a field, and declines on its row's Condition: ltd and ltdr,
// roots of a list of xs:ID and of xs:IDREFS, are what lrd's and lrdr's <element ref> name; lvd's and lvdr's simple content is one of each; the root lue, which
// the particle of lrue refers to by an <element ref>, is of a list of UEI, the union of an xs:ENTITY and then an xs:ID, and the root lurf, fixed, of a list of
// UIDR; ls's child is a list of xs:dateTimeStamp with an enumeration, lsf's use a fixed one and lsu a list of a union with such a variant and an enumeration none
// of it; lpf, fixed, and lpu's fixed child are the same of xs:precisionDecimal; lyf is fixed to a list holding ymlz's P0M, lud, a list of a union of xs:int and
// xs:decimal, to one holding 2.5, whose form the first's stage does not admit, and lfk is under a unique over its repeated child of a fixed list; luq is a list
// of a union of xs:int and xs:QName with the enumeration 1; la's child is a list with an assertion; lt2's is fixed to another value than its declaration's, and
// lq's a list of xs:QName with a default; lk is under a unique over its repeated list child, and lkr under a key over its use of xs:NMTOKENS and a keyref to it;
// and lcq's child and lvq's simple content are a list of xs:QName with a default {value constraint}. as and each element from asu to asp has an {assertions}: the
// {test} of asu calls fn:matches, of asw names an attribute its {attribute wildcard} alone admits, of asl one of a list type, of asb one of a child and of asx
// reads the value of a grandchild, none of which attributeUsesOf compiles; and asp's second of two is in no form read, its first in one. Each element from xnr to
// xnta has a use of xsi:nil: xnr's and the nillable xnn's are required, xnn's inheritable too, xni's is inheritable alone, and xnt's and xnta's are read by a
// {test}, which attributeUsesOf then does not compile, xnta's reading nothing else. vutw's and lt2's uses are not conforming, since each differs in {value} from
// its declaration, gufix and lfix (Structures §3.5.6 au-props-correct clause 3), and each is gap-accepted.
//
// GAP(xsd): clause 3 is not decided for a list or union {type definition}, since value's sharedMapping refuses both varieties and
// checkAttributeUseValueConstraint accepts an undecided answer, #2087.
const declinesSchema = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:complexType name="AT" abstract="true"><xs:sequence><xs:element name="c" type="xs:boolean"/></xs:sequence></xs:complexType>
  <xs:element name="ok" type="xs:boolean"/>
  <xs:element name="abs" type="xs:boolean" abstract="true"/>
  <xs:element name="nv" type="xs:boolean" nillable="true" default="true"/>
  <xs:element name="nf" type="xs:yearMonthDuration" nillable="true" fixed="P0M"/>
  <xs:element name="nk"><xs:complexType><xs:sequence><xs:element name="c" type="xs:int" nillable="true" minOccurs="0"/></xs:sequence></xs:complexType><xs:key name="i51"><xs:selector xpath="."/><xs:field xpath="c"/></xs:key></xs:element>
  <xs:element name="ns" type="xs:int" nillable="true"><xs:key name="i52"><xs:selector xpath="."/><xs:field xpath="."/></xs:key></xs:element>
  <xs:element name="nsv" nillable="true"><xs:complexType><xs:simpleContent><xs:extension base="xs:int"/></xs:simpleContent></xs:complexType><xs:key name="i53"><xs:selector xpath="."/><xs:field xpath="."/></xs:key></xs:element>
  <xs:element name="nx"><xs:complexType><xs:sequence><xs:element name="c" type="xs:int" nillable="true" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="i54" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><xs:selector xpath="c"/><xs:field xpath="@xsi:nil"/></xs:unique></xs:element>
  <xs:element name="np" type="xs:int"><xs:unique name="i55" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><xs:selector xpath="."/><xs:field xpath="@xsi:nil"/></xs:unique></xs:element>
  <xs:element name="fx" type="xs:boolean" fixed="true"/>
  <xs:element name="ecym" type="xs:yearMonthDuration" fixed="P0M"/>
  <xs:element name="ecsp" type="xs:anySimpleType" fixed="1"/>
  <xs:element name="ecq" type="xs:QName" default="xs:int"/>
  <xs:element name="ecqf" type="xs:QName" fixed="xs:int"/>
  <xs:element name="eca" fixed="a"/>
  <xs:element name="ecql" default="xs:int"><xs:simpleType><xs:list itemType="xs:QName"/></xs:simpleType></xs:element>
  <xs:element name="ecqlf" fixed="xs:int"><xs:simpleType><xs:list itemType="xs:QName"/></xs:simpleType></xs:element>
  <xs:element name="ecqs" default="xs:int"><xs:complexType><xs:simpleContent><xs:extension base="xs:QName"/></xs:simpleContent></xs:complexType></xs:element>
  <xs:element name="ecqc"><xs:complexType><xs:sequence><xs:element name="c" type="xs:QName" default="xs:int"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="ecnc"><xs:complexType><xs:sequence><xs:element name="c" default="png"><xs:simpleType><xs:restriction base="xs:NOTATION"><xs:enumeration value="png"/></xs:restriction></xs:simpleType></xs:element></xs:sequence></xs:complexType></xs:element>
  <xs:element name="ecu" fixed="P0M"><xs:simpleType><xs:union memberTypes="xs:int xs:yearMonthDuration"/></xs:simpleType></xs:element>
  <xs:element name="ecuc"><xs:complexType><xs:sequence><xs:element name="c" fixed="1.5"><xs:simpleType><xs:union memberTypes="xs:int xs:decimal"/></xs:simpleType></xs:element></xs:sequence></xs:complexType></xs:element>
  <xs:element name="ecub" fixed="1"><xs:simpleType><xs:restriction><xs:simpleType><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType><xs:enumeration value="1"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="ecul" fixed="1"><xs:simpleType><xs:union memberTypes="xs:int xs:NMTOKENS"/></xs:simpleType></xs:element>
  <xs:element name="ecuq" fixed="a:b"><xs:simpleType><xs:union memberTypes="xs:gMonth xs:QName xs:long"/></xs:simpleType></xs:element>
  <xs:element name="ecuqs" default="xs:a"><xs:simpleType><xs:union memberTypes="xs:QName xs:string"/></xs:simpleType></xs:element>
  <xs:element name="ecuqn" default="nob:a"><xs:simpleType><xs:union memberTypes="xs:QName xs:string"/></xs:simpleType></xs:element>
  <xs:element name="ecac"><xs:complexType><xs:sequence><xs:element name="c" fixed="a"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="ecan"><xs:complexType><xs:sequence><xs:element name="n"><xs:complexType><xs:sequence><xs:element name="h"><xs:complexType><xs:sequence><xs:element name="c" fixed="a"/></xs:sequence></xs:complexType></xs:element></xs:sequence></xs:complexType></xs:element></xs:sequence></xs:complexType></xs:element>
  <xs:element name="key" type="xs:boolean"><xs:key name="k"><xs:selector xpath="."/><xs:field xpath="."/></xs:key><xs:keyref name="kr" refer="k"><xs:selector xpath="."/><xs:field xpath="."/></xs:keyref></xs:element>
  <xs:element name="tab" type="xs:anyType"><xs:alternative test="'a' = @k" type="xs:string"/></xs:element>
  <xs:element name="at" type="AT"/>
  <xs:element name="pd" type="xs:precisionDecimal"/>
  <xs:element name="pdtd"><xs:simpleType><xs:restriction base="xs:precisionDecimal"><xs:totalDigits value="2147483648"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="pdbz"><xs:simpleType><xs:restriction base="xs:precisionDecimal"><xs:minInclusive value="0E-1048577"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="pdez"><xs:simpleType><xs:restriction base="xs:precisionDecimal"><xs:enumeration value="0E-1048577"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="pdas"><xs:simpleType><xs:restriction base="xs:precisionDecimal"><xs:pattern value="1"/><xs:assertion test="true()"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="pdle"><xs:simpleType><xs:restriction><xs:simpleType><xs:list itemType="xs:precisionDecimal"/></xs:simpleType><xs:enumeration value="1"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="pdum"><xs:complexType><xs:sequence><xs:element name="c" type="xs:precisionDecimal" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="ipd"><xs:selector xpath="c"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="boa"><xs:simpleType><xs:restriction base="xs:boolean"><xs:assertion test="true()"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="dta"><xs:simpleType><xs:restriction base="xs:dayTimeDuration"><xs:assertion test="true()"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="yma"><xs:simpleType><xs:restriction base="xs:yearMonthDuration"><xs:assertion test="true()"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="ymbz"><xs:simpleType><xs:restriction base="xs:yearMonthDuration"><xs:maxInclusive value="P0M"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="ymez"><xs:simpleType><xs:restriction base="xs:yearMonthDuration"><xs:enumeration value="P1Y"/><xs:enumeration value="P0M"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="ymlz"><xs:simpleType><xs:restriction><xs:simpleType><xs:list itemType="xs:yearMonthDuration"/></xs:simpleType><xs:enumeration value="P1Y P0M"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="ymuz"><xs:simpleType><xs:restriction><xs:simpleType><xs:union memberTypes="xs:int xs:yearMonthDuration"/></xs:simpleType><xs:enumeration value="P0M"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="dyu"><xs:simpleType><xs:restriction><xs:simpleType><xs:union memberTypes="xs:dayTimeDuration xs:yearMonthDuration"/></xs:simpleType><xs:enumeration value="P1D"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="id" type="xs:ID"/>
  <xs:simpleType name="UB"><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType>
  <xs:complexType name="SCU"><xs:simpleContent><xs:extension base="UB"/></xs:simpleContent></xs:complexType>
  <xs:element name="scu"><xs:complexType><xs:sequence><xs:element name="n" type="SCU" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="i93"><xs:selector xpath="n"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:simpleType name="UID"><xs:union memberTypes="xs:int xs:ID"/></xs:simpleType>
  <xs:simpleType name="UIDR"><xs:union memberTypes="xs:int xs:IDREF"/></xs:simpleType>
  <xs:element name="scuid"><xs:complexType><xs:simpleContent><xs:extension base="UID"/></xs:simpleContent></xs:complexType></xs:element>
  <xs:element name="scuidr"><xs:complexType><xs:simpleContent><xs:extension base="UIDR"/></xs:simpleContent></xs:complexType></xs:element>
  <xs:simpleType name="UEI"><xs:union memberTypes="xs:ENTITY xs:ID"/></xs:simpleType>
  <xs:element name="scue"><xs:complexType><xs:simpleContent><xs:extension base="UEI"/></xs:simpleContent></xs:complexType></xs:element>
  <xs:complexType name="SCI"><xs:simpleContent><xs:extension base="xs:ID"/></xs:simpleContent></xs:complexType>
  <xs:complexType name="SCR"><xs:simpleContent><xs:extension base="xs:IDREF"/></xs:simpleContent></xs:complexType>
  <xs:element name="scid" type="SCI"/>
  <xs:element name="scidr" type="SCR"/>
  <xs:complexType name="SCW"><xs:simpleContent><xs:extension base="xs:int"><xs:anyAttribute processContents="skip"/></xs:extension></xs:simpleContent></xs:complexType>
  <xs:element name="scfw" type="SCW"><xs:unique name="i47"><xs:selector xpath="."/><xs:field xpath="@k"/></xs:unique></xs:element>
  <xs:element name="nsfw"><xs:complexType><xs:sequence><xs:element name="n" type="SCW"/></xs:sequence></xs:complexType><xs:unique name="i48"><xs:selector xpath="n"/><xs:field xpath="@k"/></xs:unique></xs:element>
  <xs:element name="mx" fixed="a"><xs:complexType mixed="true"><xs:sequence><xs:element name="c" type="xs:boolean" minOccurs="0"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="as"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/></xs:sequence><xs:assert test="in-scope-prefixes(.) = 'a'"/></xs:complexType></xs:element>
  <xs:element name="wmx"><xs:complexType mixed="true"><xs:sequence><xs:any processContents="skip" minOccurs="0"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="wox"><xs:complexType><xs:openContent><xs:any processContents="skip"/></xs:openContent><xs:sequence minOccurs="0"><xs:any namespace="##other" processContents="skip"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="asu"><xs:complexType><xs:attribute name="x" type="xs:string"/><xs:assert test="matches(string(@x),'1')"/></xs:complexType></xs:element>
  <xs:element name="asw"><xs:complexType><xs:anyAttribute/><xs:assert test="@x"/></xs:complexType></xs:element>
  <xs:element name="asl"><xs:complexType><xs:attribute name="x" type="xs:NMTOKENS"/><xs:assert test="@x"/></xs:complexType></xs:element>
  <xs:element name="asb"><xs:complexType><xs:sequence><xs:element name="n"><xs:complexType><xs:attribute name="x" type="xs:int"/></xs:complexType></xs:element></xs:sequence><xs:assert test="sum(n/@x) = 1"/></xs:complexType></xs:element>
  <xs:element name="asx"><xs:complexType><xs:sequence><xs:element name="n"><xs:complexType><xs:sequence><xs:element name="m" type="xs:int"/></xs:sequence></xs:complexType></xs:element></xs:sequence><xs:assert test="data(n/m) instance of xs:int*"/></xs:complexType></xs:element>
  <xs:element name="asd"><xs:complexType><xs:attribute name="x" type="xs:date"/><xs:assert test="@x lt current-date()"/></xs:complexType></xs:element>
  <xs:element name="asc"><xs:complexType><xs:sequence><xs:element name="a" type="xs:int" minOccurs="0" maxOccurs="2"/></xs:sequence><xs:attribute name="x" type="xs:integer"/><xs:assert test="@x eq count(.//a)"/></xs:complexType></xs:element>
  <xs:element name="ast"><xs:complexType><xs:sequence><xs:element name="a" type="xs:int"/></xs:sequence><xs:assert test="1 lt a"/></xs:complexType></xs:element>
  <xs:element name="asm"><xs:complexType><xs:sequence><xs:element name="a"><xs:complexType mixed="true"><xs:sequence><xs:element name="t" type="xs:int" minOccurs="0"/></xs:sequence></xs:complexType></xs:element></xs:sequence><xs:assert test="a = 'x'"/></xs:complexType></xs:element>
  <xs:element name="asy"><xs:complexType><xs:sequence><xs:element name="a" type="xs:anyType"/></xs:sequence><xs:assert test="a = 'x'"/></xs:complexType></xs:element>
  <xs:element name="asg"><xs:complexType><xs:sequence><xs:element name="a"><xs:complexType><xs:sequence><xs:element name="b" type="xs:int"/></xs:sequence></xs:complexType></xs:element></xs:sequence><xs:assert test="a/b"/></xs:complexType></xs:element>
  <xs:element name="asn"><xs:complexType><xs:sequence><xs:element name="b" type="xs:int"/></xs:sequence><xs:assert test="count(b) = 1 and .//b"/></xs:complexType></xs:element>
  <xs:element name="asv"><xs:complexType><xs:simpleContent><xs:extension base="xs:integer"><xs:assert test="$value gt 5"/></xs:extension></xs:simpleContent></xs:complexType></xs:element>
  <xs:element name="asi"><xs:complexType><xs:assert test="in-scope-prefixes(.) = 'a'"/></xs:complexType></xs:element>
  <xs:element name="ass"><xs:complexType><xs:attribute name="x"/><xs:assert test="@x > 300"/></xs:complexType></xs:element>
  <xs:element name="asp"><xs:complexType><xs:attribute name="x" type="xs:int"/><xs:assert test="@x > 3"/><xs:assert test="@x = 4 or 5 = @x"/></xs:complexType></xs:element>
  <xs:attribute name="gfix" type="xs:int" fixed="1"/>
  <xs:attribute name="gufix" fixed="1"><xs:simpleType><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType></xs:attribute>
  <xs:element name="vqd"><xs:complexType><xs:attribute name="a" type="xs:QName" default="xs:int"/></xs:complexType></xs:element>
  <xs:element name="vqf"><xs:complexType><xs:attribute name="a" type="xs:QName" use="required" fixed="xs:int"/></xs:complexType></xs:element>
  <xs:element name="vnd"><xs:complexType><xs:attribute name="a" default="png"><xs:simpleType><xs:restriction base="xs:NOTATION"><xs:enumeration value="png"/></xs:restriction></xs:simpleType></xs:attribute></xs:complexType></xs:element>
  <xs:element name="vuf"><xs:complexType><xs:attribute name="a" fixed="P0M"><xs:simpleType><xs:union memberTypes="xs:int xs:yearMonthDuration"/></xs:simpleType></xs:attribute></xs:complexType></xs:element>
  <xs:element name="vutw"><xs:complexType><xs:attribute ref="gufix" fixed="2"/></xs:complexType></xs:element>
  <xs:element name="vuq"><xs:complexType><xs:attribute name="a" fixed="a:b"><xs:simpleType><xs:union memberTypes="xs:gMonth xs:QName xs:long"/></xs:simpleType></xs:attribute></xs:complexType></xs:element>
  <xs:element name="vuqs"><xs:complexType><xs:attribute name="a" default="xs:a"><xs:simpleType><xs:union memberTypes="xs:QName xs:string"/></xs:simpleType></xs:attribute></xs:complexType></xs:element>
  <xs:element name="vuqn"><xs:complexType><xs:attribute name="a" default="nob:a"><xs:simpleType><xs:union memberTypes="xs:QName xs:string"/></xs:simpleType></xs:attribute></xs:complexType></xs:element>
  <xs:element name="vtw"><xs:complexType><xs:attribute ref="gfix" fixed="01"/></xs:complexType></xs:element>
  <xs:element name="vym"><xs:complexType><xs:attribute name="a" type="xs:yearMonthDuration" fixed="P0M"/></xs:complexType></xs:element>
  <xs:element name="tzl"><xs:simpleType><xs:restriction base="xs:dateTimeStamp"><xs:enumeration value="2000-01-01T00:00:00Z"/><xs:explicitTimezone value="required"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="uid"><xs:simpleType><xs:union memberTypes="xs:ID xs:int"/></xs:simpleType></xs:element>
  <xs:element name="uidr"><xs:simpleType><xs:union memberTypes="xs:int xs:IDREF"/></xs:simpleType></xs:element>
  <xs:element name="uent"><xs:simpleType><xs:union memberTypes="xs:int xs:ENTITY"/></xs:simpleType></xs:element>
  <xs:element name="ul"><xs:simpleType><xs:union memberTypes="xs:int xs:NMTOKENS"/></xs:simpleType></xs:element>
  <xs:element name="ua"><xs:simpleType><xs:restriction><xs:simpleType><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType><xs:assertion test="true()"/></xs:restriction></xs:simpleType></xs:element>
  <xs:simpleType name="Pos"><xs:restriction><xs:simpleType><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType><xs:pattern value="[0-9]+"/></xs:restriction></xs:simpleType>
  <xs:element name="um"><xs:simpleType><xs:union memberTypes="xs:string Pos"/></xs:simpleType></xs:element>
  <xs:element name="ub"><xs:simpleType><xs:restriction><xs:simpleType><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType><xs:enumeration value="true"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="uf"><xs:simpleType><xs:restriction><xs:simpleType><xs:union memberTypes="xs:int xs:decimal"/></xs:simpleType><xs:enumeration value="1.5"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="uq"><xs:simpleType><xs:restriction><xs:simpleType><xs:union memberTypes="xs:int xs:QName"/></xs:simpleType><xs:enumeration value="xs:a"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="ucl"><xs:complexType><xs:sequence><xs:element name="c"><xs:simpleType><xs:union memberTypes="xs:int xs:NMTOKENS"/></xs:simpleType></xs:element></xs:sequence></xs:complexType></xs:element>
  <xs:element name="ucq"><xs:complexType><xs:sequence><xs:element name="c"><xs:simpleType><xs:restriction><xs:simpleType><xs:union memberTypes="xs:int xs:QName"/></xs:simpleType><xs:enumeration value="1"/></xs:restriction></xs:simpleType></xs:element></xs:sequence></xs:complexType></xs:element>
  <xs:element name="urf"><xs:complexType><xs:sequence><xs:element ref="ub"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="trf"><xs:complexType><xs:sequence><xs:element ref="tab"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="ual"><xs:complexType><xs:attribute name="a"><xs:simpleType><xs:union memberTypes="xs:int xs:NMTOKENS"/></xs:simpleType></xs:attribute></xs:complexType></xs:element>
  <xs:complexType name="UAT"><xs:attribute name="a"><xs:simpleType><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType></xs:attribute></xs:complexType>
  <xs:element name="uamt"><xs:complexType><xs:sequence><xs:element name="c" type="UAT" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="i41"><xs:selector xpath="c"/><xs:field xpath="@a"/></xs:unique></xs:element>
  <xs:element name="uakr" type="UAT"><xs:key name="i42"><xs:selector xpath="."/><xs:field xpath="@a"/></xs:key><xs:keyref name="i43" refer="i42"><xs:selector xpath="."/><xs:field xpath="@a"/></xs:keyref></xs:element>
  <xs:element name="ql"><xs:simpleType><xs:restriction><xs:simpleType><xs:list itemType="xs:QName"/></xs:simpleType><xs:enumeration value="xs:int"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="qe"><xs:simpleType><xs:restriction base="xs:QName"><xs:enumeration value="xs:int"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="qa"><xs:simpleType><xs:restriction base="xs:QName"><xs:assertion test="true()"/></xs:restriction></xs:simpleType></xs:element>
  <xs:notation name="png" public="image/png"/>
  <xs:element name="ne"><xs:simpleType><xs:restriction base="xs:NOTATION"><xs:enumeration value="png"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="nt" type="xs:NOTATION"/>
  <xs:complexType name="C"><xs:sequence><xs:element name="b" type="xs:boolean"/></xs:sequence></xs:complexType>
  <xs:complexType name="CC"><xs:sequence><xs:element name="c" type="C"/></xs:sequence></xs:complexType>
  <xs:complexType name="G"><xs:sequence><xs:element name="c" type="CC"/></xs:sequence></xs:complexType>
  <xs:element name="g1"><xs:complexType><xs:sequence><xs:element name="g" type="G"/></xs:sequence></xs:complexType><xs:unique name="i71"><xs:selector xpath="g/c/c"/><xs:field xpath="b"/></xs:unique></xs:element>
  <xs:element name="pic"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"><xs:key ref="i0"/></xs:element></xs:sequence></xs:complexType><xs:key name="i0"><xs:selector xpath="c"/><xs:field xpath="."/></xs:key><xs:keyref name="i96" refer="i0"><xs:selector xpath="c"/><xs:field xpath="."/></xs:keyref></xs:element>
  <xs:element name="uwc"><xs:complexType><xs:sequence><xs:any processContents="skip"/></xs:sequence></xs:complexType><xs:unique name="i2"><xs:selector xpath="."/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="uwm"><xs:complexType><xs:sequence><xs:any processContents="strict"/></xs:sequence></xs:complexType><xs:unique name="i19"><xs:selector xpath="*"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="uwl"><xs:complexType><xs:sequence><xs:any processContents="lax"/></xs:sequence></xs:complexType><xs:unique name="i20"><xs:selector xpath="*"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="uws"><xs:complexType><xs:sequence><xs:element name="a" type="xs:int"/><xs:any processContents="lax" maxOccurs="2"/></xs:sequence></xs:complexType><xs:unique name="i68"><xs:selector xpath="uwu"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="uwu" type="xs:int"/>
  <xs:element name="ura"><xs:complexType><xs:sequence><xs:element name="a" type="xs:anyType"/></xs:sequence></xs:complexType><xs:unique name="i22"><xs:selector xpath="a/b"/><xs:field xpath="@k"/></xs:unique></xs:element>
  <xs:complexType name="RT"><xs:sequence><xs:element name="r" type="xs:anyType"/></xs:sequence></xs:complexType>
  <xs:element name="urn"><xs:complexType><xs:sequence><xs:element name="n" type="RT"/></xs:sequence></xs:complexType><xs:unique name="i23"><xs:selector xpath="n/r/b"/><xs:field xpath="@k"/></xs:unique></xs:element>
  <xs:element name="urh"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="a" type="xs:int" maxOccurs="2"/><xs:element name="b" type="xs:anyType"/></xs:choice></xs:complexType><xs:unique name="i79"><xs:selector xpath="a"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="uro"><xs:unique name="i56"><xs:selector xpath="a"/><xs:field xpath="@q"/></xs:unique></xs:element>
  <xs:element name="urk" type="xs:anyType"><xs:key name="i57"><xs:selector xpath="a"/><xs:field xpath="@q"/></xs:key><xs:keyref name="i58" refer="i57"><xs:selector xpath="b"/><xs:field xpath="@q"/></xs:keyref></xs:element>
  <xs:element name="usu" type="xs:boolean"><xs:unique name="i3"><xs:selector xpath="*:c"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="ufu" type="xs:boolean"><xs:unique name="i4"><xs:selector xpath="."/><xs:field xpath="*:c"/></xs:unique></xs:element>
  <xs:element name="ufn"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="i5"><xs:selector xpath="."/><xs:field xpath="c"/></xs:unique></xs:element>
  <xs:element name="ufc"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/></xs:sequence></xs:complexType><xs:unique name="i6"><xs:selector xpath="."/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="uyc"><xs:complexType><xs:choice><xs:element name="a" type="xs:int"/><xs:element name="b" type="xs:int"/></xs:choice></xs:complexType><xs:unique name="i81"><xs:selector xpath="."/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="uyf"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="a" type="xs:int"/><xs:element name="b" type="xs:int" maxOccurs="2"/></xs:choice></xs:complexType><xs:unique name="i75"><xs:selector xpath="."/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="ufx" type="xs:boolean"><xs:unique name="i7" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><xs:selector xpath="."/><xs:field xpath="@xsi:schemaLocation"/></xs:unique></xs:element>
  <xs:element name="ufw"><xs:complexType><xs:anyAttribute processContents="skip"/></xs:complexType><xs:unique name="i8"><xs:selector xpath="."/><xs:field xpath="@a"/></xs:unique></xs:element>
  <xs:element name="uyw"><xs:complexType><xs:choice><xs:element name="a" type="xs:int"/><xs:element name="b" type="xs:int"/></xs:choice><xs:anyAttribute processContents="skip"/></xs:complexType><xs:unique name="i76"><xs:selector xpath="."/><xs:field xpath="@a"/></xs:unique></xs:element>
  <xs:element name="uyg"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="a" type="xs:int"/><xs:element name="b" type="xs:int" maxOccurs="2"/></xs:choice><xs:anyAttribute processContents="skip"/></xs:complexType><xs:unique name="i77"><xs:selector xpath="."/><xs:field xpath="@a"/></xs:unique></xs:element>
  <xs:element name="ukh" type="xs:boolean"><xs:key name="i25"><xs:selector xpath="."/><xs:field xpath="@x"/></xs:key></xs:element>
  <xs:complexType name="KW"><xs:sequence><xs:element name="e" type="xs:boolean" maxOccurs="unbounded"/></xs:sequence></xs:complexType>
  <xs:complexType name="KO"><xs:sequence><xs:element name="c" type="KW"/></xs:sequence></xs:complexType>
  <xs:element name="ukn" type="KO"><xs:key name="i26"><xs:selector xpath=".|c"/><xs:field xpath="e"/></xs:key></xs:element>
  <xs:complexType name="KC"><xs:sequence><xs:element name="e" type="ET"/></xs:sequence></xs:complexType>
  <xs:element name="ukc"><xs:complexType><xs:sequence><xs:element name="c" type="KC"/></xs:sequence></xs:complexType><xs:key name="i37"><xs:selector xpath=".|c"/><xs:field xpath="e"/></xs:key></xs:element>
  <xs:element name="ukm"><xs:complexType><xs:sequence><xs:element name="p" type="PT"/><xs:element name="q" type="QT"/></xs:sequence></xs:complexType><xs:key name="i27"><xs:selector xpath=".|p|q"/><xs:field xpath="@x"/></xs:key></xs:element>
  <xs:element name="ukp"><xs:complexType><xs:sequence><xs:element name="p" type="PT" minOccurs="0"/></xs:sequence></xs:complexType><xs:key name="i28"><xs:selector xpath=".|p"/><xs:field xpath="@y"/></xs:key></xs:element>
  <xs:element name="umt"><xs:complexType><xs:sequence><xs:element name="a" type="xs:string"/><xs:element name="b" type="xs:token"/></xs:sequence></xs:complexType><xs:unique name="i9"><xs:selector xpath="a|b"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="uxa"><xs:complexType><xs:choice><xs:element name="a" type="xs:string"/><xs:element name="b" type="xs:int"/></xs:choice></xs:complexType><xs:key name="i80"><xs:selector xpath="a|b"/><xs:field xpath="."/></xs:key></xs:element>
  <xs:element name="umg"><xs:complexType><xs:sequence><xs:element name="c" type="xs:hexBinary" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="i10"><xs:selector xpath="c"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:complexType name="HF"><xs:sequence><xs:element name="t" type="xs:hexBinary"/></xs:sequence></xs:complexType>
  <xs:element name="umw"><xs:complexType><xs:sequence><xs:element name="a" type="HF"/><xs:element name="b" type="HF"/></xs:sequence></xs:complexType><xs:unique name="i21"><xs:selector xpath=".//t"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:complexType name="PT"><xs:attribute name="x" type="xs:string"/></xs:complexType>
  <xs:complexType name="QT"><xs:attribute name="x" type="xs:int"/><xs:attribute name="y" type="xs:int"/></xs:complexType>
  <xs:element name="umq"><xs:complexType><xs:sequence><xs:element name="p" type="PT" minOccurs="0"/><xs:element name="q" type="QT" minOccurs="0"/></xs:sequence></xs:complexType><xs:unique name="i11"><xs:selector xpath="p|q"/><xs:field xpath="@x"/><xs:field xpath="@y"/></xs:unique></xs:element>
  <xs:element name="umu"><xs:complexType><xs:sequence><xs:element name="c" maxOccurs="unbounded"><xs:simpleType><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType></xs:element></xs:sequence></xs:complexType><xs:unique name="i31"><xs:selector xpath="c"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="umuf"><xs:complexType><xs:sequence><xs:element name="c" fixed="1" maxOccurs="unbounded"><xs:simpleType><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType></xs:element></xs:sequence></xs:complexType><xs:unique name="i70"><xs:selector xpath="c"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="umc"><xs:complexType><xs:sequence><xs:element name="g" type="UC" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="i38"><xs:selector xpath="g"/><xs:field xpath="a|b"/></xs:unique></xs:element>
  <xs:element name="ums"><xs:complexType><xs:sequence><xs:element name="p" type="UK" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="msu"><xs:selector xpath="p"/><xs:field xpath="@k"/></xs:unique></xs:element>
  <xs:element name="uma"><xs:complexType><xs:sequence><xs:element name="p" type="AK" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="mau"><xs:selector xpath="p"/><xs:field xpath="@k"/></xs:unique></xs:element>
  <xs:element name="umk"><xs:complexType><xs:sequence><xs:element name="p" type="UK"/><xs:element name="q" type="UK"/></xs:sequence></xs:complexType><xs:key name="mkk"><xs:selector xpath="p"/><xs:field xpath="@k"/></xs:key><xs:keyref name="mkr" refer="mkk"><xs:selector xpath="q"/><xs:field xpath="@k"/></xs:keyref></xs:element>
  <xs:element name="umr"><xs:complexType><xs:sequence><xs:element name="p" type="UK" minOccurs="0"/><xs:element name="q" type="UK"/></xs:sequence></xs:complexType><xs:key name="mrk"><xs:selector xpath="p"/><xs:field xpath="@y"/></xs:key><xs:keyref name="mrr" refer="mrk"><xs:selector xpath="q"/><xs:field xpath="@k"/></xs:keyref></xs:element>
  <xs:complexType name="UK"><xs:attribute name="k"/></xs:complexType>
  <xs:complexType name="AK"><xs:attribute name="k" type="xs:anyAtomicType"/></xs:complexType>
  <xs:complexType name="UC"><xs:sequence><xs:element name="a" type="xs:int" minOccurs="0"/><xs:element name="b" type="xs:string" minOccurs="0"/></xs:sequence></xs:complexType>
  <xs:element name="ufm"><xs:complexType><xs:sequence><xs:element name="a" type="xs:boolean"/><xs:element name="b" type="xs:boolean"/></xs:sequence></xs:complexType><xs:unique name="i12"><xs:selector xpath="."/><xs:field xpath="a|b"/></xs:unique></xs:element>
  <xs:element name="ufo"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/></xs:sequence><xs:attribute name="a" type="xs:boolean"/><xs:attribute name="b" type="xs:boolean"/></xs:complexType><xs:unique name="i13"><xs:selector xpath="."/><xs:field xpath="@a|@b"/></xs:unique></xs:element>
  <xs:element name="ufd"><xs:complexType><xs:attribute name="a" type="xs:boolean"/><xs:attribute name="b" type="xs:boolean"/></xs:complexType><xs:unique name="i14"><xs:selector xpath="."/><xs:field xpath="@a|@b"/></xs:unique></xs:element>
  <xs:element name="ufs" type="xs:boolean"><xs:unique name="i15"><xs:selector xpath="."/><xs:field xpath="@*"/></xs:unique></xs:element>
  <xs:complexType name="ET"/>
  <xs:element name="ufk"><xs:complexType><xs:sequence><xs:element name="c" type="ET"/></xs:sequence></xs:complexType><xs:unique name="i16"><xs:selector xpath="c"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="ufy"><xs:complexType/><xs:unique name="i17"><xs:selector xpath="."/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="ufe"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/></xs:sequence><xs:anyAttribute processContents="skip"/></xs:complexType><xs:unique name="i18"><xs:selector xpath="."/><xs:field xpath="@a"/></xs:unique></xs:element>
  <xs:complexType name="UW"><xs:attribute name="b" type="xs:int"/><xs:anyAttribute processContents="skip"/></xs:complexType>
  <xs:element name="ufh"><xs:complexType><xs:sequence><xs:element name="h" type="UW"/></xs:sequence></xs:complexType><xs:unique name="i32"><xs:selector xpath="."/><xs:field xpath="h/@b"/></xs:unique></xs:element>
  <xs:element name="ufp"><xs:complexType/><xs:unique name="i39"><xs:selector xpath="."/><xs:field xpath=".|@*"/></xs:unique></xs:element>
  <xs:element name="ufq"><xs:complexType><xs:anyAttribute processContents="skip"/></xs:complexType><xs:unique name="i40"><xs:selector xpath="."/><xs:field xpath="@*"/></xs:unique></xs:element>
  <xs:element name="uhs"><xs:complexType><xs:sequence maxOccurs="unbounded"><xs:element name="c" type="xs:boolean"/></xs:sequence></xs:complexType><xs:unique name="i24"><xs:selector xpath="c"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:complexType name="NHC"><xs:sequence maxOccurs="unbounded"><xs:element name="y" type="xs:boolean"/><xs:choice><xs:element name="z" type="xs:boolean"/><xs:element name="w" type="xs:boolean"/></xs:choice></xs:sequence></xs:complexType>
  <xs:element name="snhc"><xs:complexType><xs:sequence><xs:element name="h" type="NHC"/></xs:sequence></xs:complexType></xs:element>
  <xs:complexType name="NH"><xs:sequence maxOccurs="unbounded"><xs:element name="b" type="xs:boolean"/></xs:sequence></xs:complexType>
  <xs:element name="unh"><xs:complexType><xs:sequence><xs:element name="h" type="NH"/></xs:sequence></xs:complexType><xs:unique name="i30"><xs:selector xpath="h"/><xs:field xpath="b"/></xs:unique></xs:element>
  <xs:complexType name="SNU"><xs:sequence maxOccurs="70000"><xs:element name="c" type="xs:boolean" maxOccurs="2"/></xs:sequence></xs:complexType>
  <xs:group name="SFR"><xs:sequence><xs:element name="d" type="xs:boolean"/></xs:sequence></xs:group>
  <xs:element name="snt"><xs:complexType><xs:sequence maxOccurs="70000"><xs:element name="c" type="xs:boolean" maxOccurs="2"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="sht"><xs:complexType><xs:sequence maxOccurs="70000"><xs:element name="c" type="xs:boolean" minOccurs="2" maxOccurs="2"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="cht"><xs:complexType><xs:choice maxOccurs="70000"><xs:element name="c" type="xs:boolean" minOccurs="2" maxOccurs="2"/></xs:choice></xs:complexType></xs:element>
  <xs:element name="snu"><xs:complexType><xs:sequence><xs:element name="n" type="SNU"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="sfg"><xs:complexType><xs:sequence maxOccurs="unbounded"><xs:element name="c" type="xs:boolean" maxOccurs="2"/><xs:sequence minOccurs="0"><xs:element name="d" type="xs:boolean"/></xs:sequence></xs:sequence></xs:complexType></xs:element>
  <xs:element name="sfr"><xs:complexType><xs:sequence maxOccurs="unbounded"><xs:element name="c" type="xs:boolean" maxOccurs="2"/><xs:group ref="SFR" minOccurs="0"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="sfw"><xs:complexType><xs:sequence maxOccurs="unbounded"><xs:element name="c" type="xs:boolean" maxOccurs="2"/><xs:any namespace="##other" processContents="skip" minOccurs="0"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="sfm" fixed="a"><xs:complexType mixed="true"><xs:sequence minOccurs="0" maxOccurs="unbounded"><xs:element name="c" type="xs:boolean" maxOccurs="2"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="cfg"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="c" type="xs:boolean" maxOccurs="2"/><xs:sequence><xs:element name="d" type="xs:boolean"/></xs:sequence></xs:choice></xs:complexType></xs:element>
  <xs:element name="cfo"><xs:complexType><xs:choice><xs:element name="c" type="xs:boolean" maxOccurs="2"/><xs:sequence><xs:element name="d" type="xs:boolean" minOccurs="0"/></xs:sequence></xs:choice></xs:complexType></xs:element>
  <xs:element name="cfr"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="c" type="xs:boolean" maxOccurs="2"/><xs:group ref="SFR"/></xs:choice></xs:complexType></xs:element>
  <xs:element name="cfm" fixed="a"><xs:complexType mixed="true"><xs:choice minOccurs="0" maxOccurs="unbounded"><xs:element name="c" type="xs:boolean" maxOccurs="2"/></xs:choice></xs:complexType></xs:element>
  <xs:element name="fsb"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="aB" type="xs:boolean" maxOccurs="2"/><xs:element name="a-b" type="xs:boolean"/></xs:choice></xs:complexType></xs:element>
  <xs:element name="fsw"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="any" type="xs:boolean" maxOccurs="2"/><xs:any namespace="##other" processContents="skip"/></xs:choice></xs:complexType></xs:element>
  <xs:element name="cem"><xs:complexType><xs:choice maxOccurs="2"/></xs:complexType></xs:element>
  <xs:element name="ceu"><xs:complexType><xs:choice maxOccurs="unbounded"/></xs:complexType></xs:element>
  <xs:element name="sne"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:choice/></xs:sequence></xs:complexType></xs:element>
  <xs:complexType name="NE"><xs:sequence><xs:element name="y" type="xs:boolean"/><xs:choice/></xs:sequence></xs:complexType>
  <xs:element name="snn"><xs:complexType><xs:sequence><xs:element name="n" type="NE"/></xs:sequence></xs:complexType></xs:element>
  <xs:group name="GQ"><xs:sequence/></xs:group>
  <xs:element name="snr"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:group ref="GQ" maxOccurs="2"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="snv"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:choice><xs:element name="d" type="xs:boolean"/><xs:sequence/></xs:choice></xs:sequence></xs:complexType></xs:element>
  <xs:element name="snf"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:choice><xs:sequence><xs:element name="d" type="xs:boolean" minOccurs="0"/></xs:sequence><xs:element name="e" type="xs:boolean"/></xs:choice></xs:sequence></xs:complexType></xs:element>
  <xs:element name="hio"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:sequence minOccurs="0"><xs:element name="d" type="xs:boolean"/><xs:choice minOccurs="0"><xs:element name="e" type="xs:boolean"/><xs:element name="f" type="xs:boolean"/></xs:choice></xs:sequence></xs:sequence></xs:complexType></xs:element>
  <xs:element name="hir"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:sequence maxOccurs="unbounded"><xs:element name="d" type="xs:boolean"/><xs:sequence minOccurs="0"><xs:element name="e" type="xs:boolean"/><xs:element name="f" type="xs:boolean"/></xs:sequence></xs:sequence></xs:sequence></xs:complexType></xs:element>
  <xs:element name="hia"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:choice minOccurs="0" maxOccurs="2"><xs:element name="d" type="xs:boolean"/><xs:sequence><xs:element name="e" type="xs:boolean"/><xs:sequence minOccurs="0"><xs:element name="f" type="xs:boolean"/></xs:sequence></xs:sequence></xs:choice></xs:sequence></xs:complexType></xs:element>
  <xs:element name="hiq"><xs:complexType><xs:sequence minOccurs="0"><xs:element name="c" type="xs:boolean"/><xs:choice minOccurs="0"><xs:element name="d" type="xs:boolean"/><xs:element name="e" type="xs:boolean"/></xs:choice></xs:sequence></xs:complexType></xs:element>
  <xs:element name="hic"><xs:complexType><xs:choice minOccurs="0"><xs:element name="c" type="xs:boolean"/><xs:sequence><xs:element name="d" type="xs:boolean"/><xs:choice minOccurs="0"><xs:element name="e" type="xs:boolean"/><xs:element name="f" type="xs:boolean"/></xs:choice></xs:sequence></xs:choice></xs:complexType></xs:element>
  <xs:element name="snw"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:sequence minOccurs="0" maxOccurs="70000"><xs:element name="d" type="xs:boolean" minOccurs="2" maxOccurs="2"/></xs:sequence></xs:sequence></xs:complexType></xs:element>
  <xs:element name="hsw"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:sequence minOccurs="0"><xs:element name="d" type="xs:boolean"/><xs:any processContents="skip"/></xs:sequence></xs:sequence></xs:complexType></xs:element>
  <xs:element name="hcw"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:choice minOccurs="0" maxOccurs="2"><xs:element name="d" type="xs:boolean"/><xs:any processContents="skip"/></xs:choice></xs:sequence></xs:complexType></xs:element>
  <xs:element name="hsd"><xs:complexType><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:sequence minOccurs="0"><xs:element name="d" type="xs:boolean"/><xs:choice><xs:element name="e" type="xs:boolean"/><xs:any processContents="skip"/></xs:choice></xs:sequence></xs:sequence></xs:complexType></xs:element>
  <xs:element name="hbw"><xs:complexType><xs:choice><xs:element name="c" type="xs:boolean"/><xs:sequence><xs:element name="d" type="xs:boolean"/><xs:sequence minOccurs="0"><xs:element name="e" type="xs:boolean"/><xs:any processContents="skip"/></xs:sequence></xs:sequence></xs:choice></xs:complexType></xs:element>
  <xs:element name="shc"><xs:complexType><xs:sequence minOccurs="0"><xs:element name="c" type="xs:boolean"/><xs:choice><xs:element name="d" type="xs:boolean"/><xs:element name="e" type="xs:boolean"/></xs:choice></xs:sequence></xs:complexType></xs:element>
  <xs:complexType name="NW"><xs:choice><xs:element name="z" type="xs:boolean"/><xs:any namespace="##other" processContents="strict"/><xs:any namespace="##local" processContents="skip"/></xs:choice></xs:complexType>
  <xs:element name="ncw"><xs:complexType><xs:sequence><xs:element name="n" type="NW"/></xs:sequence></xs:complexType></xs:element>
  <xs:complexType name="NM" mixed="true"><xs:choice minOccurs="0"><xs:element name="z" type="xs:boolean"/><xs:element name="w" type="xs:boolean"/></xs:choice></xs:complexType>
  <xs:element name="ncp"><xs:complexType><xs:sequence><xs:element name="n" type="NM"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="ncm"><xs:complexType><xs:sequence><xs:element name="n" type="NM" fixed="a"/></xs:sequence></xs:complexType></xs:element>
  <xs:complexType name="XR"><xs:sequence><xs:element name="r" type="XR" minOccurs="0"/></xs:sequence></xs:complexType>
  <xs:element name="xr"><xs:complexType><xs:sequence><xs:element name="r" type="XR"/></xs:sequence></xs:complexType><xs:unique name="i72"><xs:selector xpath="r"/><xs:field xpath="@k"/></xs:unique></xs:element>
  <xs:element name="xra" type="XRA"><xs:unique name="i82"><xs:selector xpath="r"/><xs:field xpath="z"/></xs:unique></xs:element>
  <xs:complexType name="XRA"><xs:choice><xs:element name="r" type="XRA"/><xs:element name="z" type="xs:boolean"/></xs:choice></xs:complexType>
  <xs:element name="xrf" type="XRF"><xs:unique name="i83"><xs:selector xpath="r"/><xs:field xpath="z"/></xs:unique></xs:element>
  <xs:complexType name="XRF"><xs:choice maxOccurs="unbounded"><xs:element name="r" type="XRF" maxOccurs="2"/><xs:element name="z" type="xs:boolean"/></xs:choice></xs:complexType>
  <xs:element name="xrh" type="XRS"/>
  <xs:element name="xrm" type="XRS" substitutionGroup="xrh"/>
  <xs:element name="xrs" type="XRS"><xs:unique name="i84"><xs:selector xpath="xrh"/><xs:field xpath="z"/></xs:unique></xs:element>
  <xs:complexType name="XRS"><xs:sequence><xs:element name="z" type="xs:boolean"/><xs:element ref="xrh" minOccurs="0"/></xs:sequence></xs:complexType>
  <xs:element name="xrc" type="XRC"><xs:unique name="i85"><xs:selector xpath="r"/><xs:field xpath="z"/></xs:unique></xs:element>
  <xs:complexType name="XRC"><xs:sequence><xs:element name="y" type="xs:boolean"/><xs:choice><xs:element name="r" type="XRC"/><xs:element name="z" type="xs:boolean"/></xs:choice></xs:sequence></xs:complexType>
  <xs:element name="xrq" type="XRQ"><xs:unique name="i86"><xs:selector xpath="r"/><xs:field xpath="z"/></xs:unique></xs:element>
  <xs:complexType name="XRQ"><xs:sequence><xs:element name="z" type="xs:boolean"/><xs:sequence minOccurs="0"><xs:element name="r" type="XRQ"/></xs:sequence></xs:sequence></xs:complexType>
  <xs:element name="xrl" type="XRL"><xs:unique name="i87"><xs:selector xpath="r"/><xs:field xpath="z"/></xs:unique></xs:element>
  <xs:complexType name="XRL"><xs:sequence><xs:element name="z" type="xs:boolean"/><xs:element name="r" type="XRL" nillable="true" minOccurs="0"/></xs:sequence></xs:complexType>
  <xs:complexType name="XCCQ"><xs:choice><xs:element name="c" type="C"/><xs:element name="b" type="xs:boolean"/></xs:choice></xs:complexType>
  <xs:complexType name="XCCH"><xs:sequence><xs:element name="q" type="XCCQ"/></xs:sequence></xs:complexType>
  <xs:complexType name="XCCG"><xs:sequence><xs:element name="h" type="XCCH"/></xs:sequence></xs:complexType>
  <xs:element name="xcc"><xs:complexType><xs:sequence><xs:element name="g" type="XCCG"/></xs:sequence></xs:complexType><xs:unique name="i73"><xs:selector xpath="g/h/q"/><xs:field xpath="b"/></xs:unique></xs:element>
  <xs:complexType name="XSQ"><xs:sequence><xs:element name="v"><xs:complexType><xs:simpleContent><xs:extension base="xs:int"/></xs:simpleContent></xs:complexType></xs:element></xs:sequence></xs:complexType>
  <xs:complexType name="XSH"><xs:sequence><xs:element name="q" type="XSQ"/></xs:sequence></xs:complexType>
  <xs:element name="xsv"><xs:complexType><xs:sequence><xs:element name="h" type="XSH"/></xs:sequence></xs:complexType><xs:unique name="i74"><xs:selector xpath="h/q"/><xs:field xpath="v"/></xs:unique></xs:element>
  <xs:element name="xsc"><xs:complexType><xs:choice><xs:element name="h" type="XSH"/><xs:element name="z" type="xs:boolean"/></xs:choice></xs:complexType><xs:unique name="i88"><xs:selector xpath="h/q"/><xs:field xpath="v"/></xs:unique></xs:element>
  <xs:element name="xsf"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="h" type="XSH" maxOccurs="2"/><xs:element name="z" type="xs:boolean"/></xs:choice></xs:complexType><xs:unique name="i89"><xs:selector xpath="h/q"/><xs:field xpath="v"/></xs:unique></xs:element>
  <xs:complexType name="XUHQ"><xs:sequence maxOccurs="unbounded"><xs:element name="b" type="xs:boolean"/></xs:sequence></xs:complexType>
  <xs:complexType name="XUHH"><xs:sequence><xs:element name="q" type="XUHQ"/></xs:sequence></xs:complexType>
  <xs:element name="xuh"><xs:complexType><xs:sequence><xs:element name="h" type="XUHH"/></xs:sequence></xs:complexType><xs:unique name="i34"><xs:selector xpath="h/q"/><xs:field xpath="b"/></xs:unique></xs:element>
  <xs:element name="xuc"><xs:complexType><xs:choice><xs:element name="h" type="XUHH"/><xs:element name="z" type="xs:boolean"/></xs:choice></xs:complexType><xs:unique name="i90"><xs:selector xpath="h/q"/><xs:field xpath="b"/></xs:unique></xs:element>
  <xs:element name="xuf"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="h" type="XUHH" maxOccurs="2"/><xs:element name="z" type="xs:boolean"/></xs:choice></xs:complexType><xs:unique name="i91"><xs:selector xpath="h/q"/><xs:field xpath="b"/></xs:unique></xs:element>
  <xs:element name="xuo" type="XUHH"/>
  <xs:element name="xum" type="XUHH" substitutionGroup="xuo"/>
  <xs:element name="xus"><xs:complexType><xs:sequence><xs:choice><xs:element name="h" type="XUHH"/><xs:element name="z" type="xs:boolean"/></xs:choice><xs:sequence minOccurs="0"><xs:element name="k" type="XUHH"/></xs:sequence><xs:element ref="xuo"/></xs:sequence></xs:complexType><xs:unique name="i92"><xs:selector xpath="h/q"/><xs:field xpath="b"/></xs:unique></xs:element>
  <xs:complexType name="XUYQ"><xs:sequence><xs:element name="r" type="xs:anyType"/></xs:sequence></xs:complexType>
  <xs:complexType name="XUYH"><xs:sequence><xs:element name="q" type="XUYQ"/></xs:sequence></xs:complexType>
  <xs:element name="xuy"><xs:complexType><xs:sequence><xs:element name="h" type="XUYH"/></xs:sequence></xs:complexType><xs:unique name="i36"><xs:selector xpath="h/q/r/b"/><xs:field xpath="@k"/></xs:unique></xs:element>
  <xs:group name="GS"><xs:sequence><xs:element name="c" type="xs:boolean"/></xs:sequence></xs:group>
  <xs:element name="grc"><xs:complexType><xs:choice><xs:element name="d" type="xs:boolean"/><xs:group ref="GS" maxOccurs="unbounded"/></xs:choice></xs:complexType></xs:element>
  <xs:element name="grs"><xs:complexType><xs:sequence><xs:element name="a" type="xs:boolean"/><xs:choice><xs:element name="d" type="xs:boolean"/><xs:group ref="GS" maxOccurs="2"/></xs:choice></xs:sequence></xs:complexType></xs:element>
  <xs:element name="ih" type="xs:string"/>
  <xs:element name="im" type="xs:ID" substitutionGroup="ih"/>
  <xs:element name="rh" type="xs:string"/>
  <xs:element name="rm" type="xs:IDREF" substitutionGroup="rh"/>
  <xs:element name="lh" type="xs:boolean"/>
  <xs:element name="lm" type="xs:boolean" substitutionGroup="lh" nillable="true"/>
  <xs:element name="kh" type="xs:boolean"/>
  <xs:element name="km" type="xs:boolean" substitutionGroup="kh"><xs:key ref="i44"/></xs:element>
  <xs:element name="gsi"><xs:complexType><xs:sequence><xs:element ref="ih"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="gsr"><xs:complexType><xs:sequence><xs:element ref="rh"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="gsl"><xs:complexType><xs:sequence><xs:element ref="lh"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="gsk"><xs:complexType><xs:sequence><xs:element ref="kh"/></xs:sequence></xs:complexType><xs:key name="i44"><xs:selector xpath="*"/><xs:field xpath="."/></xs:key><xs:keyref name="i95" refer="i44"><xs:selector xpath="*"/><xs:field xpath="."/></xs:keyref></xs:element>
  <xs:complexType name="OCN"><xs:openContent><xs:any namespace="urn:none" processContents="strict"/></xs:openContent><xs:sequence><xs:element name="c" type="xs:boolean"/></xs:sequence></xs:complexType>
  <xs:complexType name="OCF"><xs:openContent><xs:any processContents="lax"/></xs:openContent><xs:sequence><xs:element name="c" type="xs:boolean"/></xs:sequence></xs:complexType>
  <xs:element name="ocn" type="OCN"/>
  <xs:element name="ocm"><xs:complexType><xs:sequence><xs:element name="t" type="OCN"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="och"><xs:complexType><xs:openContent><xs:any processContents="skip"/></xs:openContent><xs:sequence maxOccurs="2"><xs:element name="c" type="xs:boolean"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="oca"><xs:complexType><xs:openContent><xs:any processContents="skip"/></xs:openContent><xs:all minOccurs="0"><xs:element name="c" type="xs:boolean"/></xs:all></xs:complexType></xs:element>
  <xs:element name="ocf"><xs:complexType><xs:openContent><xs:any processContents="skip"/></xs:openContent><xs:sequence maxOccurs="2"><xs:element name="c" type="xs:boolean" maxOccurs="2"/></xs:sequence></xs:complexType></xs:element>
  <xs:complexType name="OCA"><xs:openContent><xs:any processContents="skip"/></xs:openContent><xs:all minOccurs="0"><xs:element name="c" type="xs:boolean"/></xs:all></xs:complexType>
  <xs:element name="ocb"><xs:complexType><xs:sequence><xs:element name="t" type="OCA"/></xs:sequence></xs:complexType></xs:element>
  <xs:complexType name="OCD"><xs:openContent><xs:any namespace="urn:none" processContents="strict"/></xs:openContent><xs:all><xs:element name="c" type="xs:boolean"/></xs:all></xs:complexType>
  <xs:element name="ocd"><xs:complexType><xs:sequence><xs:element name="t" type="OCD"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="ocu" type="OCF"><xs:unique name="i60"><xs:selector xpath="*"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="ocv"><xs:complexType><xs:sequence><xs:element name="t" type="OCF"/></xs:sequence></xs:complexType><xs:unique name="i61"><xs:selector xpath="t/*"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="ocw"><xs:complexType><xs:openContent><xs:any processContents="skip"/></xs:openContent><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:any processContents="lax" minOccurs="0"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="ocs"><xs:complexType><xs:openContent mode="suffix"><xs:any processContents="skip"/></xs:openContent><xs:sequence><xs:element name="c" type="xs:boolean"/><xs:choice><xs:element name="d" type="xs:boolean"/><xs:any processContents="skip"/></xs:choice></xs:sequence></xs:complexType></xs:element>
  <xs:group name="GOW"><xs:sequence><xs:any processContents="skip"/></xs:sequence></xs:group>
  <xs:complexType name="OCT"><xs:openContent><xs:any processContents="skip"/></xs:openContent><xs:sequence><xs:group ref="GOW"/></xs:sequence></xs:complexType>
  <xs:element name="oct"><xs:complexType><xs:sequence><xs:element name="t" type="OCT"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="cah"><xs:complexType><xs:choice><xs:element name="c" type="xs:boolean"/><xs:sequence maxOccurs="unbounded"><xs:element name="d" type="xs:boolean"/><xs:element name="e" type="xs:boolean"/></xs:sequence></xs:choice></xs:complexType></xs:element>
  <xs:element name="cae"><xs:complexType><xs:choice><xs:element name="c" type="xs:boolean"/><xs:sequence/></xs:choice></xs:complexType></xs:element>
  <xs:element name="caf"><xs:complexType><xs:choice><xs:element name="c" type="xs:boolean"/><xs:sequence><xs:element name="d" type="xs:boolean"/><xs:choice><xs:sequence><xs:element name="e" type="xs:boolean" minOccurs="0"/></xs:sequence><xs:element name="f" type="xs:boolean"/></xs:choice></xs:sequence></xs:choice></xs:complexType></xs:element>
  <xs:element name="cas"><xs:complexType><xs:choice><xs:choice><xs:element name="c" type="xs:boolean"/><xs:element name="d" type="xs:boolean"/></xs:choice><xs:choice><xs:element name="e" type="xs:boolean"/><xs:element name="f" type="xs:boolean"/></xs:choice><xs:element name="choice" type="xs:boolean"/></xs:choice></xs:complexType></xs:element>
  <xs:element name="caq"><xs:complexType><xs:choice><xs:element name="c" type="xs:boolean"/><xs:sequence><xs:element name="d" type="xs:boolean"/><xs:element name="e" type="xs:QName" default="xs:int"/></xs:sequence></xs:choice></xs:complexType></xs:element>
  <xs:group name="GV"><xs:sequence><xs:element name="d" type="xs:boolean"/><xs:element name="e" fixed="P0M"><xs:simpleType><xs:union memberTypes="xs:int xs:yearMonthDuration"/></xs:simpleType></xs:element></xs:sequence></xs:group>
  <xs:element name="cav"><xs:complexType><xs:choice><xs:element name="c" type="xs:boolean"/><xs:group ref="GV"/></xs:choice></xs:complexType></xs:element>
  <xs:element name="cay"><xs:complexType><xs:choice><xs:element name="c" type="xs:boolean"/><xs:sequence><xs:element name="d" type="xs:boolean"/><xs:element name="e" fixed="a"/></xs:sequence></xs:choice></xs:complexType></xs:element>
  <xs:simpleType name="LI"><xs:list itemType="xs:ID"/></xs:simpleType>
  <xs:simpleType name="LN"><xs:list itemType="xs:int"/></xs:simpleType>
  <xs:attribute name="lfix" type="LN" fixed="1 2"/>
  <xs:element name="ltd" type="LI"/>
  <xs:element name="ltdr" type="xs:IDREFS"/>
  <xs:element name="lrd"><xs:complexType><xs:sequence><xs:element ref="ltd"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="lrdr"><xs:complexType><xs:sequence><xs:element ref="ltdr"/></xs:sequence></xs:complexType></xs:element>
  <xs:complexType name="LVI"><xs:simpleContent><xs:extension base="LI"/></xs:simpleContent></xs:complexType>
  <xs:complexType name="LVR"><xs:simpleContent><xs:extension base="xs:IDREFS"/></xs:simpleContent></xs:complexType>
  <xs:element name="lvd" type="LVI"/>
  <xs:element name="lvdr" type="LVR"/>
  <xs:element name="lue"><xs:simpleType><xs:list itemType="UEI"/></xs:simpleType></xs:element>
  <xs:element name="lurf" fixed="1 a"><xs:simpleType><xs:list itemType="UIDR"/></xs:simpleType></xs:element>
  <xs:element name="lrue"><xs:complexType><xs:sequence><xs:element ref="lue"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="ls"><xs:complexType><xs:sequence><xs:element name="c"><xs:simpleType><xs:restriction><xs:simpleType><xs:list itemType="xs:dateTimeStamp"/></xs:simpleType><xs:enumeration value="2020-01-01T00:00:00Z"/></xs:restriction></xs:simpleType></xs:element></xs:sequence></xs:complexType></xs:element>
  <xs:element name="lsf"><xs:complexType><xs:attribute name="f" fixed="2020-01-01T00:00:00Z"><xs:simpleType><xs:list itemType="xs:dateTimeStamp"/></xs:simpleType></xs:attribute></xs:complexType></xs:element>
  <xs:element name="lsu"><xs:simpleType><xs:restriction><xs:simpleType><xs:list><xs:simpleType><xs:union memberTypes="xs:int xs:dateTimeStamp"/></xs:simpleType></xs:list></xs:simpleType><xs:enumeration value="1"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="lpf" fixed="1.0 2"><xs:simpleType><xs:list itemType="xs:precisionDecimal"/></xs:simpleType></xs:element>
  <xs:element name="lpu"><xs:complexType><xs:sequence><xs:element name="c" fixed="1"><xs:simpleType><xs:list><xs:simpleType><xs:union memberTypes="xs:int xs:precisionDecimal"/></xs:simpleType></xs:list></xs:simpleType></xs:element></xs:sequence></xs:complexType></xs:element>
  <xs:element name="lyf" fixed="P1Y P0M"><xs:simpleType><xs:list itemType="xs:yearMonthDuration"/></xs:simpleType></xs:element>
  <xs:element name="lud" fixed="1 2.5"><xs:simpleType><xs:list><xs:simpleType><xs:union memberTypes="xs:int xs:decimal"/></xs:simpleType></xs:list></xs:simpleType></xs:element>
  <xs:element name="lfk"><xs:complexType><xs:sequence><xs:element name="c" type="LN" fixed="1 2" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="i97"><xs:selector xpath="c"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="luq"><xs:simpleType><xs:restriction><xs:simpleType><xs:list><xs:simpleType><xs:union memberTypes="xs:int xs:QName"/></xs:simpleType></xs:list></xs:simpleType><xs:enumeration value="1"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="la"><xs:complexType><xs:sequence><xs:element name="c"><xs:simpleType><xs:restriction base="LN"><xs:assertion test="true()"/></xs:restriction></xs:simpleType></xs:element></xs:sequence></xs:complexType></xs:element>
  <xs:element name="lt2"><xs:complexType><xs:attribute ref="lfix" fixed="3"/></xs:complexType></xs:element>
  <xs:element name="lq"><xs:complexType><xs:attribute name="q" default="a b"><xs:simpleType><xs:list itemType="xs:QName"/></xs:simpleType></xs:attribute></xs:complexType></xs:element>
  <xs:element name="lk"><xs:complexType><xs:sequence><xs:element name="c" type="LN" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="i62"><xs:selector xpath="c"/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="lkr"><xs:complexType><xs:attribute name="k" type="xs:NMTOKENS" use="required"/></xs:complexType><xs:key name="i63"><xs:selector xpath="."/><xs:field xpath="@k"/></xs:key><xs:keyref name="i64" refer="i63"><xs:selector xpath="."/><xs:field xpath="@k"/></xs:keyref></xs:element>
  <xs:element name="lcq"><xs:complexType><xs:sequence><xs:element name="c" default="xs:int"><xs:simpleType><xs:list itemType="xs:QName"/></xs:simpleType></xs:element></xs:sequence></xs:complexType></xs:element>
  <xs:simpleType name="LQ"><xs:list itemType="xs:QName"/></xs:simpleType>
  <xs:element name="lvq" default="xs:int"><xs:complexType><xs:simpleContent><xs:extension base="LQ"/></xs:simpleContent></xs:complexType></xs:element>
  <xs:element name="xnr"><xs:complexType><xs:attribute name="k" type="xs:int"/><xs:attribute xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ref="xsi:nil" use="required"/></xs:complexType></xs:element>
  <xs:element name="xnn" nillable="true"><xs:complexType><xs:attribute name="k" type="xs:int"/><xs:attribute xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ref="xsi:nil" use="required" inheritable="true"/></xs:complexType></xs:element>
  <xs:element name="xni"><xs:complexType><xs:attribute name="k" type="xs:int"/><xs:attribute xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ref="xsi:nil" inheritable="true"/></xs:complexType></xs:element>
  <xs:element name="xnt" nillable="true" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><xs:complexType><xs:attribute name="k" type="xs:int"/><xs:attribute ref="xsi:nil"/><xs:assert test="@k = 1 or not(@xsi:nil)"/></xs:complexType></xs:element>
  <xs:element name="xnta" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><xs:complexType><xs:attribute ref="xsi:nil"/><xs:assert test="@xsi:nil"/></xs:complexType></xs:element>
</xs:schema>`

// TestFastDeclinesNameEachCondition pins fastdecline.Declines, the hook
// codegen's init assigns, over declinesSchema under strict: one Decline per
// declaration without a DecodeN, in document order, each under the Condition
// of the first test that declines it, and none for ok.
func TestFastDeclinesNameEachCondition(t *testing.T) {
	schema := parseString(t, declinesSchema)
	got, err := fastdecline.Declines(schema, strict.New())
	if err != nil {
		t.Fatalf("fastdecline.Declines: %v", err)
	}
	want := []fastdecline.Decline{
		{Element: xsd.QName{Local: "abs"}, Condition: fastdecline.AbstractDeclaration},
		{Element: xsd.QName{Local: "nf"}, Condition: fastdecline.MembersCanonicalRefused},
		{Element: xsd.QName{Local: "nk"}, Condition: fastdecline.UniqueKeyNillable},
		{Element: xsd.QName{Local: "ns"}, Condition: fastdecline.UniqueKeyNillable},
		{Element: xsd.QName{Local: "nsv"}, Condition: fastdecline.UniqueKeyNillable},
		{Element: xsd.QName{Local: "nx"}, Condition: fastdecline.UniqueFieldXSI},
		{Element: xsd.QName{Local: "ecym"}, Condition: fastdecline.MembersCanonicalRefused},
		{Element: xsd.QName{Local: "ecq"}, Condition: fastdecline.ConstraintScoped},
		{Element: xsd.QName{Local: "ecqf"}, Condition: fastdecline.ConstraintScoped},
		{Element: xsd.QName{Local: "eca"}, Condition: fastdecline.ConstraintFixedAnyType},
		{Element: xsd.QName{Local: "ecql"}, Condition: fastdecline.ConstraintScoped},
		{Element: xsd.QName{Local: "ecqlf"}, Condition: fastdecline.ConstraintScoped},
		{Element: xsd.QName{Local: "ecqs"}, Condition: fastdecline.ConstraintScoped},
		{Element: xsd.QName{Local: "ecqc"}, Condition: fastdecline.ConstraintScoped},
		{Element: xsd.QName{Local: "ecnc"}, Condition: fastdecline.ConstraintScoped},
		{Element: xsd.QName{Local: "ecu"}, Condition: fastdecline.UnionValueForm},
		{Element: xsd.QName{Local: "ecuc"}, Condition: fastdecline.UnionValueForm},
		{Element: xsd.QName{Local: "ecub"}, Condition: fastdecline.UnionEnumVariant},
		{Element: xsd.QName{Local: "ecul"}, Condition: fastdecline.UnionListMember},
		{Element: xsd.QName{Local: "ecuq"}, Condition: fastdecline.UnionValueScoped},
		{Element: xsd.QName{Local: "ecuqs"}, Condition: fastdecline.UnionValueScoped},
		{Element: xsd.QName{Local: "ecuqn"}, Condition: fastdecline.UnionValueScoped},
		{Element: xsd.QName{Local: "ecac"}, Condition: fastdecline.ConstraintFixedAnyType},
		{Element: xsd.QName{Local: "ecan"}, Condition: fastdecline.ConstraintFixedAnyType},
		{Element: xsd.QName{Local: "key"}, Condition: fastdecline.KeyrefMemberTypes},
		{Element: xsd.QName{Local: "tab"}, Condition: fastdecline.TypeTableForm},
		{Element: xsd.QName{Local: "at"}, Condition: fastdecline.AbstractType},
		{Element: xsd.QName{Local: "pdtd"}, Condition: fastdecline.DigitsUnparsed},
		{Element: xsd.QName{Local: "pdbz"}, Condition: fastdecline.BoundCanonicalRefused},
		{Element: xsd.QName{Local: "pdez"}, Condition: fastdecline.MembersCanonicalRefused},
		{Element: xsd.QName{Local: "pdas"}, Condition: fastdecline.PrecisionDecimalFacet},
		{Element: xsd.QName{Local: "pdle"}, Condition: fastdecline.ListPrecisionDecimal},
		{Element: xsd.QName{Local: "pdum"}, Condition: fastdecline.UniqueMemberGoType},
		{Element: xsd.QName{Local: "boa"}, Condition: fastdecline.PatternsAloneFacet},
		{Element: xsd.QName{Local: "dta"}, Condition: fastdecline.BoundedFacet},
		{Element: xsd.QName{Local: "yma"}, Condition: fastdecline.BoundedFacet},
		{Element: xsd.QName{Local: "ymbz"}, Condition: fastdecline.BoundCanonicalRefused},
		{Element: xsd.QName{Local: "ymez"}, Condition: fastdecline.MembersCanonicalRefused},
		{Element: xsd.QName{Local: "ymlz"}, Condition: fastdecline.ListValueCanonicalRefused},
		{Element: xsd.QName{Local: "ymuz"}, Condition: fastdecline.UnionValueForm},
		{Element: xsd.QName{Local: "dyu"}, Condition: fastdecline.UnionValueForm},
		{Element: xsd.QName{Local: "id"}, Condition: fastdecline.RootID},
		{Element: xsd.QName{Local: "scu"}, Condition: fastdecline.UniqueMemberTypes},
		{Element: xsd.QName{Local: "scuid"}, Condition: fastdecline.RootValueID},
		{Element: xsd.QName{Local: "scuidr"}, Condition: fastdecline.RootValueIDREF},
		{Element: xsd.QName{Local: "scue"}, Condition: fastdecline.RootValueID},
		{Element: xsd.QName{Local: "scid"}, Condition: fastdecline.RootValueID},
		{Element: xsd.QName{Local: "scidr"}, Condition: fastdecline.RootValueIDREF},
		{Element: xsd.QName{Local: "scfw"}, Condition: fastdecline.UniqueFieldWildcard},
		{Element: xsd.QName{Local: "nsfw"}, Condition: fastdecline.UniqueFieldWildcard},
		{Element: xsd.QName{Local: "mx"}, Condition: fastdecline.ConstraintFixedMixed},
		{Element: xsd.QName{Local: "as"}, Condition: fastdecline.TypeAssertionForm},
		{Element: xsd.QName{Local: "wmx"}, Condition: fastdecline.WildcardMixed},
		{Element: xsd.QName{Local: "wox"}, Condition: fastdecline.WildcardOpenContent},
		{Element: xsd.QName{Local: "asu"}, Condition: fastdecline.TypeAssertionUnevaluated},
		{Element: xsd.QName{Local: "asw"}, Condition: fastdecline.TypeAssertionUnevaluated},
		{Element: xsd.QName{Local: "asl"}, Condition: fastdecline.TypeAssertionUnevaluated},
		{Element: xsd.QName{Local: "asb"}, Condition: fastdecline.TypeAssertionUnevaluated},
		{Element: xsd.QName{Local: "asx"}, Condition: fastdecline.TypeAssertionUnevaluated},
		{Element: xsd.QName{Local: "asd"}, Condition: fastdecline.TypeAssertionCurrentDate},
		{Element: xsd.QName{Local: "asc"}, Condition: fastdecline.TypeAssertionSubtree},
		{Element: xsd.QName{Local: "ast"}, Condition: fastdecline.TypeAssertionSubtree},
		{Element: xsd.QName{Local: "asm"}, Condition: fastdecline.TypeAssertionSubtree},
		{Element: xsd.QName{Local: "asy"}, Condition: fastdecline.TypeAssertionSubtree},
		{Element: xsd.QName{Local: "asg"}, Condition: fastdecline.TypeAssertionSubtree},
		{Element: xsd.QName{Local: "asn"}, Condition: fastdecline.TypeAssertionSubtree},
		{Element: xsd.QName{Local: "asv"}, Condition: fastdecline.TypeAssertionValue},
		{Element: xsd.QName{Local: "asi"}, Condition: fastdecline.TypeAssertionForm},
		{Element: xsd.QName{Local: "ass"}, Condition: fastdecline.TypeAssertionForm},
		{Element: xsd.QName{Local: "asp"}, Condition: fastdecline.TypeAssertionForm},
		{Element: xsd.QName{Local: "vqd"}, Condition: fastdecline.UseConstraintScoped},
		{Element: xsd.QName{Local: "vqf"}, Condition: fastdecline.UseConstraintScoped},
		{Element: xsd.QName{Local: "vnd"}, Condition: fastdecline.UseConstraintScoped},
		{Element: xsd.QName{Local: "vuf"}, Condition: fastdecline.UnionValueForm},
		{Element: xsd.QName{Local: "vutw"}, Condition: fastdecline.UseFixedTwice},
		{Element: xsd.QName{Local: "vuq"}, Condition: fastdecline.UnionValueScoped},
		{Element: xsd.QName{Local: "vuqs"}, Condition: fastdecline.UnionValueScoped},
		{Element: xsd.QName{Local: "vuqn"}, Condition: fastdecline.UnionValueScoped},
		{Element: xsd.QName{Local: "vtw"}, Condition: fastdecline.UseFixedTwice},
		{Element: xsd.QName{Local: "vym"}, Condition: fastdecline.MembersCanonicalRefused},
		{Element: xsd.QName{Local: "tzl"}, Condition: fastdecline.StampTimezoneAfterStage},
		{Element: xsd.QName{Local: "uid"}, Condition: fastdecline.UnionMemberID},
		{Element: xsd.QName{Local: "uidr"}, Condition: fastdecline.UnionMemberIDREF},
		{Element: xsd.QName{Local: "uent"}, Condition: fastdecline.UnionMemberENTITY},
		{Element: xsd.QName{Local: "ul"}, Condition: fastdecline.UnionListMember},
		{Element: xsd.QName{Local: "ua"}, Condition: fastdecline.UnionFacet},
		{Element: xsd.QName{Local: "um"}, Condition: fastdecline.UnionMemberFacets},
		{Element: xsd.QName{Local: "ub"}, Condition: fastdecline.UnionEnumVariant},
		{Element: xsd.QName{Local: "uf"}, Condition: fastdecline.UnionValueForm},
		{Element: xsd.QName{Local: "uq"}, Condition: fastdecline.UnionEnumVariant},
		{Element: xsd.QName{Local: "ucl"}, Condition: fastdecline.UnionListMember},
		{Element: xsd.QName{Local: "ucq"}, Condition: fastdecline.UnionEnumVariant},
		{Element: xsd.QName{Local: "urf"}, Condition: fastdecline.UnionEnumVariant},
		{Element: xsd.QName{Local: "trf"}, Condition: fastdecline.TypeTableForm},
		{Element: xsd.QName{Local: "ual"}, Condition: fastdecline.UnionListMember},
		{Element: xsd.QName{Local: "uamt"}, Condition: fastdecline.UniqueMemberTypes},
		{Element: xsd.QName{Local: "uakr"}, Condition: fastdecline.KeyrefMemberTypes},
		{Element: xsd.QName{Local: "qa"}, Condition: fastdecline.QNameFacet},
		{Element: xsd.QName{Local: "nt"}, Condition: fastdecline.QNameNOTATION},
		{Element: xsd.QName{Local: "g1"}, Condition: fastdecline.UniqueNestedDeep},
		{Element: xsd.QName{Local: "pic"}, Condition: fastdecline.KeyrefBelow},
		{Element: xsd.QName{Local: "uwc"}, Condition: fastdecline.UniqueFieldComplex},
		{Element: xsd.QName{Local: "uwm"}, Condition: fastdecline.UniqueWildcard},
		{Element: xsd.QName{Local: "uwl"}, Condition: fastdecline.UniqueWildcard},
		// DecodeUws would decide <a>1</a><uwu>1</uwu><uwu>1</uwu>, which codec
		// charges cvc-identity-constraint.
		{Element: xsd.QName{Local: "uws"}, Condition: fastdecline.UniqueWildcard},
		{Element: xsd.QName{Local: "ura"}, Condition: fastdecline.UniqueRawContent},
		{Element: xsd.QName{Local: "urn"}, Condition: fastdecline.UniqueRawContent},
		{Element: xsd.QName{Local: "urh"}, Condition: fastdecline.UniqueRawContent},
		{Element: xsd.QName{Local: "uro"}, Condition: fastdecline.UniqueRawContent},
		{Element: xsd.QName{Local: "urk"}, Condition: fastdecline.UniqueRawContent},
		{Element: xsd.QName{Local: "usu"}, Condition: fastdecline.UniqueSelectorUncompiled},
		{Element: xsd.QName{Local: "ufu"}, Condition: fastdecline.UniqueFieldUncompiled},
		{Element: xsd.QName{Local: "ufc"}, Condition: fastdecline.UniqueFieldComplex},
		{Element: xsd.QName{Local: "uyc"}, Condition: fastdecline.UniqueFieldComplex},
		{Element: xsd.QName{Local: "uyf"}, Condition: fastdecline.UniqueFieldComplex},
		{Element: xsd.QName{Local: "ufx"}, Condition: fastdecline.UniqueFieldXSI},
		{Element: xsd.QName{Local: "ufw"}, Condition: fastdecline.UniqueFieldWildcard},
		{Element: xsd.QName{Local: "uyw"}, Condition: fastdecline.UniqueFieldWildcard},
		{Element: xsd.QName{Local: "uyg"}, Condition: fastdecline.UniqueFieldWildcard},
		{Element: xsd.QName{Local: "ukh"}, Condition: fastdecline.UniqueKeyHeldShort},
		{Element: xsd.QName{Local: "ukn"}, Condition: fastdecline.UniqueKeyHeldShort},
		{Element: xsd.QName{Local: "ukc"}, Condition: fastdecline.UniqueFieldComplex},
		{Element: xsd.QName{Local: "ukm"}, Condition: fastdecline.UniqueKeyHeldShort},
		{Element: xsd.QName{Local: "ukp"}, Condition: fastdecline.UniqueKeyHeldShort},
		{Element: xsd.QName{Local: "umt"}, Condition: fastdecline.UniqueMemberTypes},
		{Element: xsd.QName{Local: "uxa"}, Condition: fastdecline.UniqueMemberTypes},
		{Element: xsd.QName{Local: "umg"}, Condition: fastdecline.UniqueMemberGoType},
		{Element: xsd.QName{Local: "umw"}, Condition: fastdecline.UniqueMemberGoType},
		{Element: xsd.QName{Local: "umq"}, Condition: fastdecline.UniqueMemberTypes},
		{Element: xsd.QName{Local: "umu"}, Condition: fastdecline.UniqueMemberTypes},
		{Element: xsd.QName{Local: "umuf"}, Condition: fastdecline.UniqueMemberTypes},
		{Element: xsd.QName{Local: "umc"}, Condition: fastdecline.UniqueMemberTypes},
		{Element: xsd.QName{Local: "ums"}, Condition: fastdecline.UniqueMemberSpecial},
		{Element: xsd.QName{Local: "uma"}, Condition: fastdecline.UniqueMemberSpecial},
		{Element: xsd.QName{Local: "umk"}, Condition: fastdecline.UniqueMemberSpecial},
		{Element: xsd.QName{Local: "umr"}, Condition: fastdecline.UniqueMemberSpecial},
		{Element: xsd.QName{Local: "ufs"}, Condition: fastdecline.UniqueFieldXSI},
		{Element: xsd.QName{Local: "ufk"}, Condition: fastdecline.UniqueFieldComplex},
		{Element: xsd.QName{Local: "ufy"}, Condition: fastdecline.UniqueFieldComplex},
		{Element: xsd.QName{Local: "ufe"}, Condition: fastdecline.UniqueFieldWildcard},
		{Element: xsd.QName{Local: "ufh"}, Condition: fastdecline.UniqueFieldWildcard},
		{Element: xsd.QName{Local: "ufp"}, Condition: fastdecline.UniqueFieldComplex},
		{Element: xsd.QName{Local: "ufq"}, Condition: fastdecline.UniqueFieldXSI},
		{Element: xsd.QName{Local: "snhc"}, Condition: fastdecline.HeldSequenceChoice},
		{Element: xsd.QName{Local: "snt"}, Condition: fastdecline.ContentNoMatcher},
		{Element: xsd.QName{Local: "sht"}, Condition: fastdecline.ContentNoMatcher},
		{Element: xsd.QName{Local: "cht"}, Condition: fastdecline.ContentNoMatcher},
		{Element: xsd.QName{Local: "snu"}, Condition: fastdecline.ContentNoMatcher},
		{Element: xsd.QName{Local: "sfg"}, Condition: fastdecline.SequenceFlattenedGroup},
		{Element: xsd.QName{Local: "sfr"}, Condition: fastdecline.SequenceFlattenedGroup},
		{Element: xsd.QName{Local: "sfw"}, Condition: fastdecline.TermSequenceWildcard},
		{Element: xsd.QName{Local: "sfm"}, Condition: fastdecline.ConstraintFixedMixed},
		{Element: xsd.QName{Local: "cfg"}, Condition: fastdecline.ChoiceFlattenedGroup},
		{Element: xsd.QName{Local: "cfo"}, Condition: fastdecline.ChoiceFlattenedGroup},
		{Element: xsd.QName{Local: "cfr"}, Condition: fastdecline.ChoiceFlattenedGroup},
		{Element: xsd.QName{Local: "cfm"}, Condition: fastdecline.ConstraintFixedMixed},
		{Element: xsd.QName{Local: "fsb"}, Condition: fastdecline.FlattenedSharedBranch},
		{Element: xsd.QName{Local: "fsw"}, Condition: fastdecline.FlattenedSharedBranch},
		{Element: xsd.QName{Local: "cem"}, Condition: fastdecline.ChoiceEmpty},
		{Element: xsd.QName{Local: "ceu"}, Condition: fastdecline.ChoiceEmpty},
		{Element: xsd.QName{Local: "sne"}, Condition: fastdecline.SequenceNestedEmpty},
		{Element: xsd.QName{Local: "snn"}, Condition: fastdecline.SequenceNestedEmpty},
		{Element: xsd.QName{Local: "snr"}, Condition: fastdecline.SequenceNestedFlattened},
		{Element: xsd.QName{Local: "snv"}, Condition: fastdecline.SequenceNestedFlattened},
		{Element: xsd.QName{Local: "snf"}, Condition: fastdecline.SequenceNestedFlattened},
		{Element: xsd.QName{Local: "hio"}, Condition: fastdecline.SequenceHeldInHeld},
		{Element: xsd.QName{Local: "hir"}, Condition: fastdecline.SequenceHeldInHeld},
		{Element: xsd.QName{Local: "hia"}, Condition: fastdecline.SequenceHeldInHeld},
		{Element: xsd.QName{Local: "hiq"}, Condition: fastdecline.SequenceHeldInHeld},
		{Element: xsd.QName{Local: "hic"}, Condition: fastdecline.SequenceHeldInHeld},
		{Element: xsd.QName{Local: "snw"}, Condition: fastdecline.ContentNoMatcher},
		{Element: xsd.QName{Local: "hsw"}, Condition: fastdecline.TermSequenceWildcard},
		{Element: xsd.QName{Local: "hcw"}, Condition: fastdecline.TermSequenceWildcard},
		{Element: xsd.QName{Local: "hsd"}, Condition: fastdecline.TermSequenceWildcard},
		{Element: xsd.QName{Local: "hbw"}, Condition: fastdecline.TermSequenceWildcard},
		{Element: xsd.QName{Local: "shc"}, Condition: fastdecline.HeldSequenceChoice},
		{Element: xsd.QName{Local: "ncw"}, Condition: fastdecline.AlternativeNoMatch},
		{Element: xsd.QName{Local: "ncm"}, Condition: fastdecline.ConstraintFixedMixed},
		// Listing the elements below each of xr to xrl without the level
		// siteLevels bounds overflows the stack, as does doing so where the one
		// way that element's type reaches itself does not hand the level on.
		{Element: xsd.QName{Local: "xr"}, Condition: fastdecline.UniqueNestedDeep},
		{Element: xsd.QName{Local: "xra"}, Condition: fastdecline.UniqueNestedDeep},
		{Element: xsd.QName{Local: "xrf"}, Condition: fastdecline.UniqueNestedDeep},
		{Element: xsd.QName{Local: "xrs"}, Condition: fastdecline.UniqueNestedDeep},
		{Element: xsd.QName{Local: "xrc"}, Condition: fastdecline.UniqueNestedDeep},
		{Element: xsd.QName{Local: "xrq"}, Condition: fastdecline.UniqueNestedDeep},
		{Element: xsd.QName{Local: "xrl"}, Condition: fastdecline.UniqueNestedDeep},
		{Element: xsd.QName{Local: "xcc"}, Condition: fastdecline.UniqueNestedDeep},
		{Element: xsd.QName{Local: "xsv"}, Condition: fastdecline.UniqueNestedDeep},
		{Element: xsd.QName{Local: "xsc"}, Condition: fastdecline.UniqueNestedDeep},
		{Element: xsd.QName{Local: "xsf"}, Condition: fastdecline.UniqueNestedDeep},
		{Element: xsd.QName{Local: "xuy"}, Condition: fastdecline.UniqueRawContent},
		{Element: xsd.QName{Local: "grc"}, Condition: fastdecline.SequenceRepeatedInBranch},
		{Element: xsd.QName{Local: "grs"}, Condition: fastdecline.SequenceRepeatedInBranch},
		{Element: xsd.QName{Local: "im"}, Condition: fastdecline.RootID},
		{Element: xsd.QName{Local: "rm"}, Condition: fastdecline.RootIDREF},
		{Element: xsd.QName{Local: "gsi"}, Condition: fastdecline.LeafChildID},
		{Element: xsd.QName{Local: "gsr"}, Condition: fastdecline.LeafChildIDREF},
		{Element: xsd.QName{Local: "gsl"}, Condition: fastdecline.SumMemberNillable},
		{Element: xsd.QName{Local: "gsk"}, Condition: fastdecline.KeyrefBelow},
		{Element: xsd.QName{Local: "ocn"}, Condition: fastdecline.OpenContentNoMatch},
		{Element: xsd.QName{Local: "ocm"}, Condition: fastdecline.OpenContentNoMatch},
		{Element: xsd.QName{Local: "och"}, Condition: fastdecline.SequenceUnsplicedOpenContent},
		{Element: xsd.QName{Local: "oca"}, Condition: fastdecline.SequenceUnsplicedOpenContent},
		{Element: xsd.QName{Local: "ocf"}, Condition: fastdecline.SequenceUnsplicedOpenContent},
		{Element: xsd.QName{Local: "ocb"}, Condition: fastdecline.SequenceUnsplicedOpenContent},
		{Element: xsd.QName{Local: "ocd"}, Condition: fastdecline.OpenContentNoMatch},
		// Two children of one top-level declaration the {open content} takes
		// may share a value, which a DecodeN of either row would hold raw
		// untested (cvc-identity-constraint clause 4.1).
		{Element: xsd.QName{Local: "ocu"}, Condition: fastdecline.UniqueWildcard},
		{Element: xsd.QName{Local: "ocv"}, Condition: fastdecline.UniqueWildcard},
		// The wildcard and the {open content} may each take one child, which
		// belongs to the wildcard (cvc-complex-content clauses 2.3 and 3.3).
		{Element: xsd.QName{Local: "ocw"}, Condition: fastdecline.TermSequenceWildcard},
		{Element: xsd.QName{Local: "ocs"}, Condition: fastdecline.TermSequenceWildcard},
		{Element: xsd.QName{Local: "oct"}, Condition: fastdecline.TermSequenceWildcard},
		{Element: xsd.QName{Local: "cah"}, Condition: fastdecline.SequenceRepeatedInBranch},
		{Element: xsd.QName{Local: "cae"}, Condition: fastdecline.ChoiceFlattenedGroup},
		{Element: xsd.QName{Local: "caf"}, Condition: fastdecline.SequenceNestedFlattened},
		{Element: xsd.QName{Local: "cas"}, Condition: fastdecline.ChoiceSharedBranch},
		{Element: xsd.QName{Local: "caq"}, Condition: fastdecline.ConstraintScoped},
		{Element: xsd.QName{Local: "cav"}, Condition: fastdecline.UnionValueForm},
		{Element: xsd.QName{Local: "cay"}, Condition: fastdecline.ConstraintFixedAnyType},
		{Element: xsd.QName{Local: "ltd"}, Condition: fastdecline.RootListItemID},
		{Element: xsd.QName{Local: "ltdr"}, Condition: fastdecline.RootListItemIDREF},
		{Element: xsd.QName{Local: "lrd"}, Condition: fastdecline.LeafChildID},
		{Element: xsd.QName{Local: "lrdr"}, Condition: fastdecline.LeafChildIDREF},
		{Element: xsd.QName{Local: "lvd"}, Condition: fastdecline.RootValueID},
		{Element: xsd.QName{Local: "lvdr"}, Condition: fastdecline.RootValueIDREF},
		{Element: xsd.QName{Local: "lue"}, Condition: fastdecline.RootListItemID},
		{Element: xsd.QName{Local: "lurf"}, Condition: fastdecline.RootListItemIDREF},
		{Element: xsd.QName{Local: "lrue"}, Condition: fastdecline.LeafChildID},
		{Element: xsd.QName{Local: "ls"}, Condition: fastdecline.ListStamp},
		{Element: xsd.QName{Local: "lsf"}, Condition: fastdecline.ListStamp},
		{Element: xsd.QName{Local: "lsu"}, Condition: fastdecline.ListStamp},
		{Element: xsd.QName{Local: "lpf"}, Condition: fastdecline.ListPrecisionDecimal},
		{Element: xsd.QName{Local: "lpu"}, Condition: fastdecline.ListPrecisionDecimal},
		{Element: xsd.QName{Local: "lyf"}, Condition: fastdecline.ListValueCanonicalRefused},
		{Element: xsd.QName{Local: "lud"}, Condition: fastdecline.UnionValueForm},
		{Element: xsd.QName{Local: "lfk"}, Condition: fastdecline.UniqueMemberTypes},
		{Element: xsd.QName{Local: "luq"}, Condition: fastdecline.ListUnionScoped},
		{Element: xsd.QName{Local: "la"}, Condition: fastdecline.ListFacet},
		{Element: xsd.QName{Local: "lt2"}, Condition: fastdecline.UseFixedTwice},
		{Element: xsd.QName{Local: "lq"}, Condition: fastdecline.UseConstraintScoped},
		{Element: xsd.QName{Local: "lk"}, Condition: fastdecline.UniqueMemberTypes},
		{Element: xsd.QName{Local: "lkr"}, Condition: fastdecline.KeyrefMemberTypes},
		{Element: xsd.QName{Local: "lcq"}, Condition: fastdecline.ConstraintScoped},
		{Element: xsd.QName{Local: "lvq"}, Condition: fastdecline.ConstraintScoped},
		{Element: xsd.QName{Local: "xnr"}, Condition: fastdecline.UseNilRequired},
		{Element: xsd.QName{Local: "xnn"}, Condition: fastdecline.UseNilRequired},
		{Element: xsd.QName{Local: "xni"}, Condition: fastdecline.UseNilInheritable},
		{Element: xsd.QName{Local: "xnt"}, Condition: fastdecline.TypeAssertionUnevaluated},
		{Element: xsd.QName{Local: "xnta"}, Condition: fastdecline.TypeAssertionUnevaluated},
	}
	if !slices.Equal(got, want) {
		t.Errorf("fastdecline.Declines =\n%v\nwant\n%v", got, want)
	}
}

// TestFastDeclinesWithheldNested pins that a nested type admitted under one
// admission is walked again under the next: o's nested T holds a v of
// xs:boolean, whose Emitter's function, reached after s's, is withheld from o,
// so that o declines on EmitWithheld. It declines on AskBound, asked until the
// bound, where the next admission keeps the first's nestedTable.
func TestFastDeclinesWithheldNested(t *testing.T) {
	boolean, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "boolean"})
	b := value.Override(value.Override(strict.New(), emitterBackend{"boolean", importingEmitter{boolean.Emitter, "math/rand", "rand.Int"}}), emitterBackend{"string", importingEmitter{stringEmitter(t), "crypto/rand", "rand.Reader"}})
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="s" type="xs:string"/>`+nestedDecl(`<xs:sequence><xs:element name="v" type="xs:boolean"/></xs:sequence>`)+`</xs:schema>`)
	got, err := fastdecline.Declines(schema, b)
	if err != nil {
		t.Fatal(err)
	}
	if want := []fastdecline.Decline{{Element: xsd.QName{Local: "o"}, Condition: fastdecline.EmitWithheld}}; !slices.Equal(got, want) {
		t.Errorf("fastdecline.Declines = %v, want %v", got, want)
	}
}

// TestEmitFastMutualRefs pins that generation walks each nested type once, not
// once per path to it: twelve elements, each of one mixed type that is a
// repeated choice of an <element ref> to each of the twelve, each get a
// DecodeN, and the two files type-check. A walk bounded by the types on its
// path alone visits a number of paths factorial in the twelve.
func TestEmitFastMutualRefs(t *testing.T) {
	var refs, elements strings.Builder
	var want []string
	for i := range 12 {
		fmt.Fprintf(&refs, `<xs:element ref="e%d"/>`, i)
		fmt.Fprintf(&elements, `<xs:element name="e%d" type="I"/>`, i)
		want = append(want, fmt.Sprintf("func DecodeE%[1]d(data []byte) (E%[1]d, error) {", i))
	}
	emitChecked(t, `<xs:complexType name="I" mixed="true"><xs:choice minOccurs="0" maxOccurs="unbounded">`+refs.String()+`</xs:choice></xs:complexType>`+elements.String(), want)
}

// TestEmitFastDeepChain pins the same over a finite chain: 24 named types,
// each holding two optional elements of the next, are generated and type-check,
// where a function rendered once per path to it is rendered 2^23 times.
func TestEmitFastDeepChain(t *testing.T) {
	var types strings.Builder
	for i := range 24 {
		particles := fmt.Sprintf(`<xs:element name="a" type="T%[1]d" minOccurs="0"/><xs:element name="b" type="T%[1]d" minOccurs="0"/>`, i+1)
		if i == 23 {
			particles = `<xs:element name="v" type="xs:int"/>`
		}
		fmt.Fprintf(&types, `<xs:complexType name="T%d"><xs:sequence>%s</xs:sequence></xs:complexType>`, i, particles)
	}
	emitChecked(t, types.String()+`<xs:element name="o" type="T0"/>`, []string{"func DecodeO(data []byte) (O, error) {", "func decodeT23(r nodeReader, n *xmltree.StartElement) (T23, bool) {"})
}

// emitChecked runs Generate under strict over the schema of body, and fails
// unless its fast file holds each of want and type-checks with xsd_gen.go.
func emitChecked(t *testing.T, body string, want []string) {
	t.Helper()
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+body+`</xs:schema>`)
	dir := filepath.Join(moduleTempDir(t), "p")
	src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
	fast := read(t, filepath.Join(dir, fastFileName))
	assertLines(t, fastFileName, fast, want, nil)
	checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
}

// TestFastDeclinesUngenerated pins that fastdecline.Declines answers a schema
// Generate declines with a *DeclineError, T holding itself by a required
// element, which no Go struct can.
func TestFastDeclinesUngenerated(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:complexType name="T"><xs:sequence><xs:element name="t" type="T"/></xs:sequence></xs:complexType><xs:element name="o" type="T"/></xs:schema>`)
	_, err := fastdecline.Declines(schema, strict.New())
	var decline *DeclineError
	if !errors.As(err, &decline) {
		t.Errorf("fastdecline.Declines: %v, want a *DeclineError", err)
	}
}

// TestFastDeclinesReachable holds fastdecline.Declines, over 300 random graphs
// of 2 to 7 named types, to reachability: the root of each type, which holds
// one element of it, declines exactly where the type reaches one carrying an
// {assertions} no DecodeN evaluates, itself among them. An edge is an element
// of a sequence or of a choice, plain, optional, nillable, repeated or of
// xs:anyType with a {type table} selecting the edge's type, so many
// a type reaches itself, and is admitted while one it reaches is still walked.
func TestFastDeclinesReachable(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 1))
	occurs := []string{``, ` minOccurs="0"`, ` maxOccurs="unbounded"`, ` nillable="true"`}
	var admitted, declined int
	for range 300 {
		edges := make([][]int, 2+random.IntN(6))
		asserts := make([]bool, len(edges))
		var types, roots strings.Builder
		for i := range edges {
			group, assert := "sequence", ""
			if random.IntN(2) == 0 {
				group = "choice"
			}
			if random.IntN(8) == 0 {
				asserts[i], assert = true, `<xs:assert test="in-scope-prefixes(.) = 'a'"/>`
			}
			particles := `<xs:element name="v" type="xs:int"/>`
			for k := range random.IntN(4) {
				to := random.IntN(len(edges))
				edges[i] = append(edges[i], to)
				// A type required in itself has no finite Go struct, so a
				// plain edge leads to a later type alone.
				edge := occurs[random.IntN(len(occurs))]
				if edge == "" && to <= i {
					edge = occurs[1]
				}
				if random.IntN(5) == 0 {
					particles += fmt.Sprintf(`<xs:element name="c%d" type="xs:anyType" minOccurs="0"><xs:alternative test="@k='a'" type="T%d"/></xs:element>`, k, to)
					continue
				}
				particles += fmt.Sprintf(`<xs:element name="c%d" type="T%d"%s/>`, k, to, edge)
			}
			fmt.Fprintf(&types, `<xs:complexType name="T%d"><xs:%s>%s</xs:%s>%s</xs:complexType>`, i, group, particles, group, assert)
			roots.WriteString(mutualRoot(fmt.Sprintf("T%d", i)))
		}
		var want []xsd.QName
		for i := range edges {
			reached := []int{i}
			for k := 0; k < len(reached); k++ {
				for _, to := range edges[reached[k]] {
					if !slices.Contains(reached, to) {
						reached = append(reached, to)
					}
				}
			}
			if !slices.ContainsFunc(reached, func(k int) bool { return asserts[k] }) {
				admitted++
				continue
			}
			declined++
			want = append(want, xsd.QName{Local: fmt.Sprintf("rT%d", i)})
		}
		body := types.String() + roots.String()
		declines, err := fastdecline.Declines(parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+body+`</xs:schema>`), strict.New())
		if err != nil {
			t.Fatal(err)
		}
		var got []xsd.QName
		for _, d := range declines {
			got = append(got, d.Element)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s: fastdecline.Declines names %v, want %v", body, got, want)
		}
	}
	if admitted == 0 || declined == 0 {
		t.Errorf("%d roots admitted and %d declined, want some of each", admitted, declined)
	}
}

// TestFastDeclinesSharedBranch pins FlattenedSharedBranch and ChoiceSharedBranch
// over qualified elements and unqualified ones of their names and types, whose
// branch structs codec.Decode cannot tell apart. flat's flattened choice of two
// elements a declines on the first, and once's, occurring exactly once, which
// codec.Decode decodes, on neither. Each from lone to word holds a model
// group alternative: lone's of one a, beside an element a; pair's two sequences of
// an a and a b; and inner's two choices of one a, which fails where two choices'
// interfaces share no shape; and word's of one b, beside two elements sequence,
// which codec.Decode would tell apart by that word but for the sequence's own,
// which fails where two elements are not tested. Each from told on holds two
// choices whose branches do not each share a shape with one of the other's, one to
// one: told's of a and of b; fewer's of two a and of one A, whose field has a's
// name, two branches and one; and second's and first's of two a and of A and b, b
// the one that shares with none.
func TestFastDeclinesSharedBranch(t *testing.T) {
	const qa, ua = `<xs:element name="a" form="qualified" type="xs:int"/>`, `<xs:element name="a" type="xs:int"/>`
	const qb, ub = `<xs:element name="b" form="qualified" type="xs:int"/>`, `<xs:element name="b" type="xs:int"/>`
	const upper = `<xs:element name="A" type="xs:int"/>`
	choice := func(name, alternatives string) string {
		return `<xs:element name="` + name + `"><xs:complexType><xs:choice>` + alternatives + `</xs:choice></xs:complexType></xs:element>`
	}
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" targetNamespace="urn:s">
  <xs:element name="flat"><xs:complexType><xs:choice maxOccurs="2"><xs:element name="a" form="qualified" type="xs:int" maxOccurs="2"/>`+ua+`</xs:choice></xs:complexType></xs:element>`+
		choice("once", qa+ua)+
		choice("lone", ua+`<xs:sequence>`+qa+`</xs:sequence>`)+
		choice("pair", `<xs:sequence>`+ua+ub+`</xs:sequence><xs:sequence>`+qa+qb+`</xs:sequence>`)+
		choice("inner", `<xs:choice>`+ua+`</xs:choice><xs:choice>`+qa+`</xs:choice>`)+
		choice("word", `<xs:element name="sequence" type="xs:int"/><xs:element name="sequence" form="qualified" type="xs:int"/><xs:sequence>`+ub+`</xs:sequence>`)+
		choice("told", `<xs:choice>`+ua+`</xs:choice><xs:choice>`+ub+`</xs:choice>`)+
		choice("fewer", `<xs:choice>`+ua+qa+`</xs:choice><xs:choice>`+upper+`</xs:choice>`)+
		choice("second", `<xs:choice>`+ua+qa+`</xs:choice><xs:choice>`+upper+ub+`</xs:choice>`)+
		choice("first", `<xs:choice>`+upper+ub+`</xs:choice><xs:choice>`+ua+qa+`</xs:choice>`)+
		`</xs:schema>`)
	got, err := fastdecline.Declines(schema, strict.New())
	want := []fastdecline.Decline{
		{Element: xsd.QName{Space: "urn:s", Local: "flat"}, Condition: fastdecline.FlattenedSharedBranch},
		{Element: xsd.QName{Space: "urn:s", Local: "lone"}, Condition: fastdecline.ChoiceSharedBranch},
		{Element: xsd.QName{Space: "urn:s", Local: "pair"}, Condition: fastdecline.ChoiceSharedBranch},
		{Element: xsd.QName{Space: "urn:s", Local: "inner"}, Condition: fastdecline.ChoiceSharedBranch},
		{Element: xsd.QName{Space: "urn:s", Local: "word"}, Condition: fastdecline.ChoiceSharedBranch},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("fastdecline.Declines = %v, %v, want %v", got, err, want)
	}
}

// TestFastDeclinesTypeTables pins the Conditions of an element declaration
// with a {type table}. Each from una to frm but mix has a {test} of the form
// its Condition names, una one xpath.CompileCTATest declines and mxu one xpath
// does not read behind one it does, a table of which declines whole; mix, an
// or of two string equalities, and red, an or of each other form it reads,
// decline on none; cst casts to a type no arm holds, csb and csi to xs:boolean
// and xs:int in a shape none does, and each from num to frm is near one that
// is read: an operand exchanged, a wildcard step or no attribute at all. nl2
// and nlx are nillable, of two governing types and of one beside a slot of
// xs:error, which codec.Decode decodes neither of, and nl1, of one each slot
// holds, declines on none, as all, a root whose table selects a type of an
// all, and dep, whose particle at the third level has one, do; non's slots
// hold xs:error and the abstract A alone. The branch structs of shb's two
// types, t and T, have a field of one name. Each from mem to fxd but all
// declines as one of its governing types does as a particle's: mem as the type
// of an xsi:type alone, for the abstract default, whose content codec.Decode
// binds no branch for; and fxd as the {value constraint} is no integer's. Each
// from rid to rsi is a root that may be of xs:ID or xs:IDREF, or of simple
// content of it, and each from rui to rue one that may be of a union of an
// xs:int and then a basic member of role xs:ID, xs:IDREF and xs:ENTITY. uni
// carries a unique, as unc does over its child, unl over the child of its own
// child's all, unh over its content choice's alternative and unm over the ref
// to a head that has no table and whose member unt has, pic is a particle that
// has a table and carries one, and smn a head whose member is nillable.
func TestFastDeclinesTypeTables(t *testing.T) {
	const x = ` xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" test="@xsi:noNamespaceSchemaLocation='x'"`
	tabled := func(name, attrs, alternatives string) string {
		return `<xs:element name="` + name + `" ` + attrs + `>` + alternatives + `</xs:element>`
	}
	tabledUnion := func(name, member string) string {
		return tabled(name, `type="xs:anySimpleType"`, `<xs:alternative test="@k='a'" type="xs:int"/><xs:alternative><xs:simpleType><xs:union memberTypes="xs:int `+member+`"/></xs:simpleType></xs:alternative>`)
	}
	holds := func(name, content string) string {
		return `<xs:element name="` + name + `"><xs:complexType><xs:sequence>` + content + `</xs:sequence></xs:complexType></xs:element>`
	}
	tested := func(name, test string) string {
		return tabled(name, `type="xs:anyType"`, `<xs:alternative test="`+test+`" type="T"/>`)
	}
	extends := func(name, base, attrs, content string) string {
		return `<xs:complexType name="` + name + `"` + attrs + `><xs:complexContent><xs:extension base="` + base + `">` + content + `</xs:extension></xs:complexContent></xs:complexType>`
	}
	const kind = ` type="T" nillable="true"`
	const unique = `<xs:unique name="%s"><xs:selector xpath="."/><xs:field xpath="v"/></xs:unique>`
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:complexType name="T"><xs:sequence><xs:element name="v" type="xs:int"/></xs:sequence><xs:attribute name="k"/></xs:complexType>`+
		extends("T2", "T", "", "")+extends("t", "T", "", "")+
		`<xs:complexType name="A" abstract="true"><xs:sequence/><xs:attribute name="k"/></xs:complexType>`+
		extends("AT", "A", "", `<xs:sequence><xs:element name="v" type="xs:int"/></xs:sequence>`)+
		extends("AM", "A", "", `<xs:sequence><xs:sequence maxOccurs="2"><xs:element name="a" type="xs:int"/><xs:sequence maxOccurs="2"><xs:element name="b" type="xs:int"/><xs:element name="c" type="xs:int"/></xs:sequence></xs:sequence></xs:sequence>`)+
		`<xs:complexType name="AL"><xs:all><xs:element name="v" type="xs:int"/></xs:all><xs:attribute name="k"/></xs:complexType>
  <xs:complexType name="SD"><xs:simpleContent><xs:extension base="xs:ID"><xs:attribute name="k"/></xs:extension></xs:simpleContent></xs:complexType>`+
		tested("una", "exists(@k)")+tested("mix", "@k='a' or @k='b'")+
		tabled("mxu", `type="T"`, `<xs:alternative test="@k='a'" type="T2"/><xs:alternative test="'a' = @k" type="t"/>`)+
		tested("cst", "xs:long(@k) = 1")+tested("csb", "xs:boolean(@k) = xs:boolean(@k)")+tested("csi", "xs:int(@k) = 1.5")+
		tested("num", "1 = 1")+tested("pre", "@*")+tested("neg", "not('a' = @k)")+tested("neq", "'a' != @k")+tested("frm", "'a' = @k")+
		tested("red", "not(@k) or @k != 'a' or @k = 1 or @k cast as xs:boolean or xs:int(@k) = xs:int(@k) or xs:int(@k) = 1")+
		tabled("nl2", kind, `<xs:alternative test="@k='a'" type="T2"/>`)+
		tabled("nlx", kind, `<xs:alternative test="@k='a'" type="xs:error"/>`)+
		tabled("nl1", kind, `<xs:alternative test="@k='a'" type="T"/>`)+
		tabled("non", `type="A"`, `<xs:alternative test="@k='a'" type="xs:error"/>`)+
		tabled("shb", `type="T"`, `<xs:alternative test="@k='a'" type="t"/>`)+
		tabled("mem", `type="A"`, `<xs:alternative test="@k='a'" type="AT"/>`)+
		tabled("all", `type="xs:anyType"`, `<xs:alternative test="@k='a'" type="AL"/>`)+
		holds("dep", `<xs:element name="b"><xs:complexType><xs:sequence><xs:element name="c"><xs:complexType><xs:sequence><xs:element ref="mix"/></xs:sequence></xs:complexType></xs:element></xs:sequence></xs:complexType></xs:element>`)+
		tabled("fxd", `type="xs:decimal" fixed="1.5"`, `<xs:alternative`+x+` type="xs:int"/>`)+
		tabled("rid", `type="xs:string"`, `<xs:alternative`+x+` type="xs:ID"/>`)+
		tabled("rir", `type="xs:anySimpleType"`, `<xs:alternative`+x+` type="xs:IDREFS"/>`)+
		tabled("ris", `type="xs:ID"`, `<xs:alternative`+x+` type="xs:error"/>`)+
		tabled("rsi", `type="xs:anyType"`, `<xs:alternative test="@k='a'" type="SD"/>`)+
		tabledUnion("rui", "xs:ID")+tabledUnion("rur", "xs:IDREF")+tabledUnion("rue", "xs:ENTITY")+
		tabled("uni", `type="T"`, `<xs:alternative test="@k='a'" type="T2"/>`+fmt.Sprintf(unique, "u1"))+
		`<xs:element name="unc"><xs:complexType><xs:sequence><xs:element ref="mix"/></xs:sequence></xs:complexType>`+fmt.Sprintf(unique, "u2")+`</xs:element>`+
		`<xs:element name="unl"><xs:complexType><xs:sequence><xs:element name="c"><xs:complexType><xs:all><xs:element ref="mix"/></xs:all></xs:complexType></xs:element></xs:sequence></xs:complexType>`+fmt.Sprintf(unique, "u4")+`</xs:element>`+
		`<xs:element name="unh"><xs:complexType><xs:choice><xs:element name="a" type="xs:int"/><xs:element ref="mix"/></xs:choice></xs:complexType>`+fmt.Sprintf(unique, "u5")+`</xs:element>`+
		`<xs:element name="uh" type="T"/>`+tabled("unt", `type="T" substitutionGroup="uh"`, `<xs:alternative test="@k='a'" type="T2"/>`)+
		`<xs:element name="unm"><xs:complexType><xs:sequence><xs:element ref="uh"/></xs:sequence></xs:complexType>`+fmt.Sprintf(unique, "u6")+`</xs:element>`+
		holds("pic", `<xs:element name="c" type="T"><xs:alternative test="@k='a'" type="T2"/>`+fmt.Sprintf(unique, "u3")+`</xs:element>`)+
		`<xs:element name="hd" type="T"/>`+tabled("hdm", kind+` substitutionGroup="hd"`, `<xs:alternative test="@k='a'" type="T"/>`)+
		holds("smn", `<xs:element ref="hd"/>`)+
		`</xs:schema>`)
	got, err := fastdecline.Declines(schema, strict.New())
	if err != nil {
		t.Fatal(err)
	}
	var want []fastdecline.Decline
	for _, row := range []struct {
		local string
		c     fastdecline.Condition
	}{
		{"una", fastdecline.TypeTableUnevaluated},
		{"mxu", fastdecline.TypeTableForm},
		{"cst", fastdecline.TypeTableCast},
		{"csb", fastdecline.TypeTableCast},
		{"csi", fastdecline.TypeTableCast},
		{"num", fastdecline.TypeTableForm},
		{"pre", fastdecline.TypeTableForm},
		{"neg", fastdecline.TypeTableForm},
		{"neq", fastdecline.TypeTableForm},
		{"frm", fastdecline.TypeTableForm},
		{"nl2", fastdecline.TypeTableNillable},
		{"nlx", fastdecline.TypeTableNillable},
		{"non", fastdecline.TypeTableNoType},
		{"shb", fastdecline.TypeTableSharedBranch},
		{"mem", fastdecline.SequenceHeldInHeld},
		{"fxd", fastdecline.FixedInvalid},
		{"rid", fastdecline.RootID},
		{"rir", fastdecline.RootListItemIDREF},
		{"ris", fastdecline.LeafChildID},
		{"rsi", fastdecline.RootValueID},
		{"rui", fastdecline.UnionMemberID},
		{"rur", fastdecline.UnionMemberIDREF},
		{"rue", fastdecline.UnionMemberENTITY},
		{"uni", fastdecline.UniqueTypeTable},
		{"unc", fastdecline.UniqueTypeTable},
		{"unl", fastdecline.UniqueTypeTable},
		{"unh", fastdecline.UniqueTypeTable},
		{"unm", fastdecline.UniqueTypeTable},
		{"pic", fastdecline.UniqueTypeTable},
		{"smn", fastdecline.SumMemberNillable},
	} {
		want = append(want, fastdecline.Decline{Element: xsd.QName{Local: row.local}, Condition: row.c})
	}
	if !slices.Equal(got, want) {
		t.Errorf("fastdecline.Declines = %v, want %v", got, want)
	}
}

// TestFastDeclinesNoEmitter pins AtomicNoEmitter, which no builtin primitive
// declines on under strict: over strict with an xs:precisionDecimal Mapping
// whose Emitter is nil, as value.Mapping's doc admits, the declaration of that
// type declines on it, and the one beside it on none.
func TestFastDeclinesNoEmitter(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="pd" type="xs:precisionDecimal"/><xs:element name="d" type="xs:decimal"/></xs:schema>`)
	got, err := fastdecline.Declines(schema, value.Override(strict.New(), emitterBackend{"precisionDecimal", nil}))
	want := []fastdecline.Decline{{Element: xsd.QName{Local: "pd"}, Condition: fastdecline.AtomicNoEmitter}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("fastdecline.Declines = %v, %v, want %v", got, err, want)
	}
}

// testedDecl is the declaration of an element name of xs:anyType, or of xs:error
// where test, its one alternative's {test}, is true.
func testedDecl(name, test string) string {
	return `<xs:element name="` + name + `" type="xs:anyType"><xs:alternative test="` + test + `" type="xs:error"/></xs:element>`
}

// TestFastDeclinesTestLeaf pins that a {test} casting to a datatype whose leaf
// codegen cannot call declines its declaration on that leaf's own Condition, as
// a particle's too: over strict with a nil Emitter for each primitive, the
// {test}s mapping a value by it decline and no other does. A {test} comparing
// with a numeral xs:double's mapping refuses, or renders no canonical form of,
// declines on TypeTableNumeral, and one with a numeral it accepts does not: the
// generated package maps the numeral at its initialization.
func TestFastDeclinesTestLeaf(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+
		testedDecl("pre", "@k != 'a'")+testedDecl("num", "@k and not(@k = 1)")+testedDecl("oth", "@k = 2")+testedDecl("boo", "@k='a' or xs:boolean(@k)")+testedDecl("int", "xs:int(@k)")+testedDecl("two", "@k cast as xs:int = xs:int(@k)")+
		`<xs:element name="ref"><xs:complexType><xs:sequence><xs:element ref="num"/></xs:sequence></xs:complexType></xs:element></xs:schema>`)
	for _, tc := range []struct {
		name     string
		over     value.Backend
		c        fastdecline.Condition
		declined []string
	}{
		{"no xs:double Emitter", emitterBackend{"double", nil}, fastdecline.AtomicNoEmitter, []string{"num", "oth", "ref"}},
		{"no xs:boolean Emitter", emitterBackend{"boolean", nil}, fastdecline.AtomicNoEmitter, []string{"boo"}},
		{"no xs:decimal Emitter", emitterBackend{"decimal", nil}, fastdecline.AtomicNoEmitter, []string{"int", "two"}},
		{"xs:double refuses 1", editedBackend{"double", refusing("1")}, fastdecline.TypeTableNumeral, []string{"num", "ref"}},
		{"no xs:double Canonical", editedBackend{"double", canonicalBy(nil)}, fastdecline.TypeTableNumeral, []string{"num", "oth", "ref"}},
	} {
		got, err := fastdecline.Declines(schema, value.Override(strict.New(), tc.over))
		var want []fastdecline.Decline
		for _, local := range tc.declined {
			want = append(want, fastdecline.Decline{Element: xsd.QName{Local: local}, Condition: tc.c})
		}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: fastdecline.Declines = %v, %v, want %v", tc.name, got, err, want)
		}
	}
}

// TestFastUnresolvedGroupRef pins the error sequenceOf and choiceOf return for
// a <group ref> that names no definition of their emitter's schema, whether
// contentGroup, sequenceTerms or goshape.ParticleHold meets it first: each
// names the complex type holding the particle and its Loc. Finalize rules one
// out (src-resolve clause 1.5), so each type is read against a schema that
// lacks the definition its own schema has.
func TestFastUnresolvedGroupRef(t *testing.T) {
	const ref = `<xs:group ref="g"/>`
	sequenceOf := func(e *emitter, t xsd.ComplexType) (fastdecline.Condition, error) {
		_, _, _, c, err := e.sequenceOf(t, strict.New())
		return c, err
	}
	choiceOf := func(e *emitter, t xsd.ComplexType) (fastdecline.Condition, error) {
		_, _, c, err := e.choiceOf(t, strict.New())
		return c, err
	}
	for _, tc := range []struct {
		name, content string
		read          func(*emitter, xsd.ComplexType) (fastdecline.Condition, error)
	}{
		{"content particle of a sequence", ref, sequenceOf},
		{"content particle of a choice", ref, choiceOf},
		{"particle of a spliced sequence", `<xs:sequence><xs:sequence>` + ref + `</xs:sequence></xs:sequence>`, sequenceOf},
		{"repeating nested choice's hold", `<xs:sequence><xs:choice maxOccurs="unbounded">` + ref + `</xs:choice></xs:sequence>`, sequenceOf},
		{"repeating content sequence's hold", `<xs:sequence maxOccurs="unbounded">` + ref + `</xs:sequence>`, sequenceOf},
		{"repeating content choice's hold", `<xs:choice maxOccurs="unbounded">` + ref + `</xs:choice>`, choiceOf},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:group name="g"><xs:sequence>`+child+`</xs:sequence></xs:group><xs:complexType name="T">`+tc.content+`</xs:complexType></xs:schema>`)
			declared, _ := schema.Type(xsd.QName{Local: "T"})
			ct, isComplex := declared.(xsd.ComplexType)
			if !isComplex {
				t.Fatalf("the schema declares no complex type T: %v", declared)
			}
			e := &emitter{schema: parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"/>`)}
			c, err := tc.read(e, ct)
			want := fmt.Sprintf("complex type T at %s: its <group ref> particle to g does not resolve", ct.Loc())
			if err == nil || err.Error() != want || c != 0 {
				t.Errorf("got (%v, %v), want the error %q", c, err, want)
			}
		})
	}
}

// TestFastDeclinesScopedLeaf pins the Conditions emittedLeaf declines an
// xs:QName leaf on under a backend other than strict, beside
// TestFastDeclinesNameEachCondition, whose one schema strict reads: an
// Emitter that is no value.ScopedEmitter on EmitUnscoped, whatever its Emit
// answers, and a ScopedEmitter whose EmitScoped answers ok false, or a
// function importing a foreign path, on emitted's Condition. The first row
// fails with emittedLeaf asking that Emitter's Emit, which answers a
// function, the second and third with emittedLeaf asking Emit of a
// ScopedEmitter in place of EmitScoped.
func TestFastDeclinesScopedLeaf(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="k" type="xs:QName"/></xs:schema>`)
	fn := "func(lexical []byte, lookup func(prefix string) (space string, ok bool)) (struct { Space string; Local string }, error) { return struct { Space string; Local string }{}, nil }"
	for _, tc := range []struct {
		name    string
		emitter value.Emitter
		want    fastdecline.Condition
	}{
		{"no ScopedEmitter", fixedEmitter{fn, nil}, fastdecline.EmitUnscoped},
		{"EmitScoped declines", scopedEmitter{fixedEmitter{}}, fastdecline.EmitRefused},
		{"EmitScoped foreign import", scopedEmitter{fixedEmitter{fn, []string{"example.com/x"}}}, fastdecline.EmitForeignImport},
	} {
		got, err := fastdecline.Declines(schema, value.Override(strict.New(), emitterBackend{"QName", tc.emitter}))
		want := []fastdecline.Decline{{Element: xsd.QName{Local: "k"}, Condition: tc.want}}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: fastdecline.Declines = %v, %v, want %v", tc.name, got, err, want)
		}
	}
}

// TestFastDeclinesUnionValue pins the Conditions foldUnionValue declines a
// union on under a backend other than strict, beside
// TestFastDeclinesNameEachCondition, whose one schema strict reads: each row's
// element e, of a union of members, declines under its backend on its
// Condition where lexical is the one member of an enumeration facet of its
// type, a restriction of that union, and where it is e's fixed {value
// constraint} alone; and where it is the one item of either of a list of that
// union, but that foldItems and, of the fixed one, fixedValid find it undecided or
// invalid ahead of it. u restricts xs:date and is mapped by strict's xs:date
// mapping under its own name, so its chain and its validity leave xs:date's own
// mapping, which reads the lexical in its ·primitive·, the one each row edits
// or leaves unmapped. small restricts xs:int, which atomicLeaf admits under
// unordered's xs:decimal mapping, while the lexical's validity against small is
// undecided under it: a facet of small's chain that reads a value faults on the
// lexical's opaque.
func TestFastDeclinesUnionValue(t *testing.T) {
	date, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "date"})
	u := namedBackend{xsd.QName{Local: "u"}, date}
	const types = `<xs:simpleType name="u"><xs:restriction base="xs:date"/></xs:simpleType><xs:simpleType name="small"><xs:restriction base="xs:int"><xs:maxInclusive value="3"/></xs:restriction></xs:simpleType>`
	refused := canonicalBy(func(value.Value) (string, error) { return "2000-01-01", errors.New("no canonical form") })
	for _, tc := range []struct {
		name, members, lexical string
		backend                value.Backend
		want                   fastdecline.Condition
	}{
		{"primitive unmapped", "u", "2000-01-01", u, fastdecline.UnionValueNoMapping},
		{"primitive of no Canonical", "u", "2000-01-01", value.Override(value.Override(strict.New(), editedBackend{"date", canonicalBy(nil)}), u), fastdecline.UnionValueNoCanonical},
		{"primitive refuses", "u", "2000-01-01", value.Override(value.Override(strict.New(), editedBackend{"date", refusing("2000-01-01")}), u), fastdecline.UnionValueUnparsed},
		{"Canonical refuses", "u", "2000-01-01", value.Override(value.Override(strict.New(), editedBackend{"date", refused}), u), fastdecline.UnionValueCanonicalRefused},
		{"no member accepts", "xs:int", "1", value.Override(strict.New(), editedBackend{"decimal", refusing("1")}), fastdecline.UnionValueInvalid},
		{"validity undecided", "small xs:string", "2", value.Override(strict.New(), editedBackend{"decimal", unordered}), fastdecline.UnionValueUndecided},
	} {
		union := `<xs:simpleType><xs:union memberTypes="` + tc.members + `"/></xs:simpleType>`
		list := `<xs:simpleType><xs:list>` + union + `</xs:list></xs:simpleType>`
		for i, decl := range []string{
			`<xs:element name="e"><xs:simpleType><xs:restriction>` + union + `<xs:enumeration value="` + tc.lexical + `"/></xs:restriction></xs:simpleType></xs:element>`,
			`<xs:element name="e" fixed="` + tc.lexical + `">` + union + `</xs:element>`,
			`<xs:element name="e"><xs:simpleType><xs:restriction>` + list + `<xs:enumeration value="` + tc.lexical + `"/></xs:restriction></xs:simpleType></xs:element>`,
			`<xs:element name="e" fixed="` + tc.lexical + `">` + list + `</xs:element>`,
		} {
			wanted := tc.want
			switch {
			case i < 2:
			case tc.want == fastdecline.UnionValueUndecided:
				wanted = []fastdecline.Condition{fastdecline.ListValueUndecided, fastdecline.FixedUndecided}[i-2]
			case tc.want == fastdecline.UnionValueInvalid:
				wanted = []fastdecline.Condition{fastdecline.ListValueInvalid, fastdecline.FixedInvalid}[i-2]
			}
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+types+decl+`</xs:schema>`)
			got, err := fastdecline.Declines(schema, tc.backend)
			want := []fastdecline.Decline{{Element: xsd.QName{Local: "e"}, Condition: wanted}}
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("%s, %s: fastdecline.Declines = %v, %v, want %v", tc.name, decl, got, err, want)
			}
		}
	}
}

// TestFastDeclinesScopedUnion pins which {value constraint}s of a union with a
// basic member over xs:QName or xs:NOTATION, or of a list of one, and which
// enumerations of such a list, an element declaration, elem, and an attribute
// use, use, each decline and on which Condition, 0 being none. A union's
// constraint does but where a basic member ahead of the first such one is
// decided to accept the {lexical form}, and each ahead of that one to reject
// it; a list's always does, and so does its enumeration, whichever member
// accepts each item. asserted restricts xs:int by an assertion, which leaves
// the validity of 1 undecided: a default 1 over a union with that member
// declines where a scoped member is behind it and none ahead of it is decided
// to accept 1, and does not where the union has no scoped member.
func TestFastDeclinesScopedUnion(t *testing.T) {
	const asserted = `<xs:simpleType name="asserted"><xs:restriction base="xs:int"><xs:assertion test="$value != 3"/></xs:restriction></xs:simpleType>`
	list := func(members string) string {
		return `<xs:simpleType><xs:list><xs:simpleType><xs:union memberTypes="` + members + `"/></xs:simpleType></xs:list></xs:simpleType>`
	}
	enumerated := func(members, lexical string) string {
		return `<xs:simpleType><xs:restriction>` + list(members) + `<xs:enumeration value="` + lexical + `"/></xs:restriction></xs:simpleType>`
	}
	union := func(members string) string {
		return `<xs:simpleType><xs:union memberTypes="` + members + `"/></xs:simpleType>`
	}
	for _, tc := range []struct {
		name, typ, constraint string
		elem, use             fastdecline.Condition
	}{
		{"none", union("xs:int xs:QName"), ``, 0, 0},
		{"an earlier member accepts a default", union("xs:int xs:QName"), `default="1"`, 0, 0},
		{"an earlier member accepts a fixed", union("xs:int xs:QName"), `fixed="1"`, 0, 0},
		{"an earlier xs:string accepts a fixed name", union("xs:string xs:QName"), `fixed="xs:a"`, 0, 0},
		{"a later member of another primitive", union("xs:boolean xs:QName xs:int"), `fixed="1"`, 0, 0},
		{"an earlier member rejects a default", union("xs:int xs:QName"), `default="a"`, fastdecline.UnionValueScoped, fastdecline.UnionValueScoped},
		{"an earlier member rejects a fixed", union("xs:int xs:QName"), `fixed="a"`, fastdecline.UnionValueScoped, fastdecline.UnionValueScoped},
		{"a later member accepts a fixed", union("xs:QName xs:string"), `fixed="nob:a"`, fastdecline.UnionValueScoped, fastdecline.UnionValueScoped},
		{"a member between two scoped ones", union("xs:QName xs:int xs:QName"), `default="1"`, fastdecline.UnionValueScoped, fastdecline.UnionValueScoped},
		{"an earlier member undecided", union("asserted xs:QName"), `default="1"`, fastdecline.UnionValueScoped, fastdecline.UnionValueScoped},
		{"undecided ahead of an accepting member", union("asserted xs:string xs:QName"), `default="1"`, fastdecline.UnionValueScoped, fastdecline.UnionValueScoped},
		{"undecided behind an accepting member", union("xs:string asserted xs:QName"), `default="1"`, 0, 0},
		{"undecided over no scoped member", union("asserted xs:string"), `default="1"`, 0, 0},
		{"a list", list("xs:int xs:QName"), ``, 0, 0},
		{"a list's default", list("xs:int xs:QName"), `default="1"`, fastdecline.ConstraintScoped, fastdecline.UseConstraintScoped},
		{"a list's fixed", list("xs:int xs:QName"), `fixed="1"`, fastdecline.ConstraintScoped, fastdecline.UseConstraintScoped},
		{"a list's enumeration of an earlier member's items", enumerated("xs:int xs:QName", "1 2"), ``, fastdecline.ListUnionScoped, fastdecline.ListUnionScoped},
		{"a list's enumeration of names", enumerated("xs:int xs:QName", "a xs:a"), ``, fastdecline.ListUnionScoped, fastdecline.ListUnionScoped},
		{"a list's enumeration of no item", enumerated("xs:QName xs:string", ""), ``, fastdecline.ListUnionScoped, fastdecline.ListUnionScoped},
		{"a list's enumeration beside a member of xs:dateTimeStamp", enumerated("xs:dateTimeStamp xs:QName", "a"), ``, fastdecline.ListUnionScoped, fastdecline.ListUnionScoped},
		{"a fixed list's enumeration", enumerated("xs:int xs:QName", "1"), `fixed="1"`, fastdecline.ListUnionScoped, fastdecline.ListUnionScoped},
		{"a member of xs:NOTATION itself", union("xs:int xs:NOTATION"), ``, fastdecline.QNameNOTATION, fastdecline.QNameNOTATION},
	} {
		for _, at := range []struct {
			decl string
			want fastdecline.Condition
		}{
			{`<xs:element name="e" ` + tc.constraint + `>` + tc.typ + `</xs:element>`, tc.elem},
			{`<xs:element name="e"><xs:complexType><xs:attribute name="a" ` + tc.constraint + `>` + tc.typ + `</xs:attribute></xs:complexType></xs:element>`, tc.use},
		} {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+asserted+at.decl+`</xs:schema>`)
			got, err := fastdecline.Declines(schema, strict.New())
			var want []fastdecline.Decline
			if at.want != 0 {
				want = []fastdecline.Decline{{Element: xsd.QName{Local: "e"}, Condition: at.want}}
			}
			if err != nil || !slices.Equal(got, want) {
				t.Errorf("%s, %s: fastdecline.Declines = %v, %v, want %v", tc.name, at.decl, got, err, want)
			}
		}
	}
}

// TestFastDeclinesListValue pins the Conditions fixedValid, foldItems, enumStageOf
// and memberForm decline a list on under a backend other than strict, as
// TestFastDeclinesUnionValue pins foldUnionValue's: each row's element e, of a list
// of item, declines under its backend on enumerated where lexical is the one member
// of an enumeration facet of its type, a restriction of that list, and on fixed
// where it is e's fixed {value constraint} alone. The first row is each admitted
// under strict.
func TestFastDeclinesListValue(t *testing.T) {
	edited := func(local string, edit func(value.Mapping) value.Mapping) func() value.Backend {
		return func() value.Backend { return value.Override(strict.New(), editedBackend{local, edit}) }
	}
	for _, tc := range []struct {
		name, item, lexical string
		backend             func() value.Backend
		enumerated, fixed   fastdecline.Condition
	}{
		{"admitted", "xs:int", "1 2", strict.New, 0, 0},
		{"undecided", "xs:int", "1", edited("decimal", unordered), fastdecline.ListValueUndecided, fastdecline.FixedUndecided},
		{"decided invalid", "xs:int", "1 2", edited("decimal", refusing("2")), fastdecline.ListValueInvalid, fastdecline.FixedInvalid},
		// Of the item's three readings of a fixed value and two of a member, the
		// second is refused.
		{"refused on second reading", "xs:string", "a", func() value.Backend {
			return value.Override(strict.New(), editedBackend{"string", refusingSecond()})
		}, fastdecline.ListValueUnparsed, fastdecline.ListValueInvalid},
		{"no Canonical", "xs:string", "a", edited("string", canonicalBy(nil)), fastdecline.ListValueNoCanonical, fastdecline.ListValueNoCanonical},
		{"Canonical refuses", "xs:string", "a", edited("string", canonicalBy(func(value.Value) (string, error) { return "", errors.New("refused") })), fastdecline.ListValueCanonicalRefused, fastdecline.ListValueCanonicalRefused},
		{"no canonical boolean", "xs:boolean", "true", edited("boolean", canonicalOf("1")), fastdecline.MemberFormNotBoolean, fastdecline.MemberFormNotBoolean},
		{"no canonical integer", "xs:int", "1", edited("decimal", leadingZero(t)), fastdecline.MemberFormNotInteger, fastdecline.MemberFormNotInteger},
		{"no canonical decimal", "xs:decimal", "1.5", edited("decimal", leadingZero(t)), fastdecline.MemberFormNotDecimal, fastdecline.MemberFormNotDecimal},
		{"out of range", "xs:int", "1", edited("decimal", canonicalOf("99999999999")), fastdecline.MemberFormOutOfRange, fastdecline.MemberFormOutOfRange},
		{"form unparsed", "xs:double", "1.50", edited("double", refusing("1.5E0")), fastdecline.ParsedUnparsed, fastdecline.ParsedUnparsed},
	} {
		list := `<xs:simpleType><xs:list itemType="` + tc.item + `"/></xs:simpleType>`
		for _, d := range []struct {
			decl string
			want fastdecline.Condition
		}{
			{`<xs:element name="e"><xs:simpleType><xs:restriction>` + list + `<xs:enumeration value="` + tc.lexical + `"/></xs:restriction></xs:simpleType></xs:element>`, tc.enumerated},
			{`<xs:element name="e" fixed="` + tc.lexical + `">` + list + `</xs:element>`, tc.fixed},
		} {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+d.decl+`</xs:schema>`)
			var want []fastdecline.Decline
			if d.want != 0 {
				want = []fastdecline.Decline{{Element: xsd.QName{Local: "e"}, Condition: d.want}}
			}
			if got, err := fastdecline.Declines(schema, tc.backend()); err != nil || !slices.Equal(got, want) {
				t.Errorf("%s, %s: fastdecline.Declines = %v, %v, want %v", tc.name, d.decl, got, err, want)
			}
		}
	}
}

// TestEmitFastQNameEnumerationImports pins the import a qnameStages' stage
// needs of its own: under a backend whose xs:QName EmitScoped function
// imports nothing, the fast file of an enumerated xs:QName root imports
// xsderr for the stage's rule and type-checks with xsd_gen.go. Dropping
// qnameStages' import from renderFast's chain fails the type check.
func TestEmitFastQNameEnumerationImports(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="qe"><xs:simpleType><xs:restriction base="xs:QName"><xs:enumeration value="xs:int"/></xs:restriction></xs:simpleType></xs:element></xs:schema>`)
	fn := "func(lexical []byte, lookup func(prefix string) (space string, ok bool)) (struct { Space string; Local string }, error) { return struct { Space string; Local string }{}, nil }"
	b := value.Override(strict.New(), emitterBackend{"QName", scopedEmitter{fixedEmitter{fn, nil}}})
	dir := filepath.Join(moduleTempDir(t), "p")
	src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: b}))
	fast := read(t, filepath.Join(dir, fastFileName))
	assertLines(t, fastFileName, fast, []string{`	"github.com/kud360/goxsd8/xsderr"`, `	if v.Space != "http://www.w3.org/2001/XMLSchema" || v.Local != "int" {`}, nil)
	checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
}

// TestFastDeclinesScopedEnumeration pins the Conditions an enumeration over
// xs:QName or xs:NOTATION declines on, on schemas built through the
// constructors, since the parser charges each member below
// (src-enumeration-value, enumeration-valid-restriction): R, the type of the
// element l, restricts xs:NOTATION, xs:QName, or a list of xs:QName by an
// enumeration of one member, under strict or under strict with an xs:QName
// Parse that binds every prefix. The NOTATION member png names no notation the
// schema declares, which codec.Decode charges in the document <l>png</l>, and
// which nameMember declines on. The members holding u:x, whose prefix no
// binding declares, decline under strict on the Parse of foldMembers' walk for
// the atomic R, and on nameListEnumerationOf's validity test for the list R;
// under the Parse that binds every prefix, which breaks value.Context's doc,
// both decline on memberName.
func TestFastDeclinesScopedEnumeration(t *testing.T) {
	enumeration := func(lexical string) xsd.Facet {
		bindings := []xsd.NamespaceBinding{xsd.NewNamespaceBinding("p", "urn:a")}
		return xsd.NewEnumerationFacet([]xsd.EnumerationMember{xsd.NewEnumerationMember(lexical, bindings, nil)})
	}
	itself := func(st *xsd.SimpleType) *xsd.SimpleType { return st }
	bound := value.Override(strict.New(), editedBackend{"QName", everyPrefixBound})
	for _, tc := range []struct {
		name    string
		schema  *xsd.Schema
		backend value.Backend
		want    fastdecline.Condition
	}{
		{"undeclared notation", constructed(t, xsd.QName{Local: "l"}, "NOTATION", itself, enumeration("png")), strict.New(), fastdecline.MembersNameInvalid},
		{"unbound member", constructed(t, xsd.QName{Local: "l"}, "QName", itself, enumeration("u:x")), strict.New(), fastdecline.MembersUnparsed},
		{"unbound member, every prefix bound", constructed(t, xsd.QName{Local: "l"}, "QName", itself, enumeration("u:x")), bound, fastdecline.NameUnresolved},
		{"unbound list item", constructedList(t, "QName", enumeration("p:x u:x")), strict.New(), fastdecline.NameListItemInvalid},
		{"unbound list item, every prefix bound", constructedList(t, "QName", enumeration("p:x u:x")), bound, fastdecline.NameUnresolved},
	} {
		got, err := fastdecline.Declines(tc.schema, tc.backend)
		want := []fastdecline.Decline{{Element: xsd.QName{Local: "l"}, Condition: tc.want}}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: fastdecline.Declines = %v, %v, want %v", tc.name, got, err, want)
		}
	}
	schema := constructed(t, xsd.QName{Local: "l"}, "NOTATION", itself, enumeration("png"))
	if _, err := codec.Decode[struct{ Space, Local string }](schema, strict.New(), []byte("<l>png</l>")); err == nil || !strings.Contains(err.Error(), "[cvc-datatype-valid]") {
		t.Errorf(`codec.Decode on "<l>png</l>", whose notation png no declaration names: %v, want cvc-datatype-valid charged`, err)
	}
}

// TestFastDeclinesNameAssertionUndecided pins MembersNameInvalid on a member
// whose validity is undecided, not refused: C restricts B by an assertion, B
// restricts A by the enumeration, and A restricts xs:QName by an assertion, so
// EffectiveFacets holds C's assertion after B's enumeration, and nameMember's
// value.ValidateLexical against A meets A's assertion, which
// assertionsDeclined leaves undecided, before qnameFacets meets C's.
func TestFastDeclinesNameAssertionUndecided(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:p="urn:a"><xs:simpleType name="A"><xs:restriction base="xs:QName"><xs:assertion test="true()"/></xs:restriction></xs:simpleType><xs:simpleType name="B"><xs:restriction base="A"><xs:enumeration value="p:x"/></xs:restriction></xs:simpleType><xs:simpleType name="C"><xs:restriction base="B"><xs:assertion test="true()"/></xs:restriction></xs:simpleType><xs:element name="l" type="C"/></xs:schema>`)
	got, err := fastdecline.Declines(schema, strict.New())
	want := []fastdecline.Decline{{Element: xsd.QName{Local: "l"}, Condition: fastdecline.MembersNameInvalid}}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("fastdecline.Declines = %v, %v, want %v", got, err, want)
	}
}

// TestFastDeclinesAssertions pins the Condition a {test} of an assertions facet
// declines its element on where stringStagesOf, integerStagesOf and
// temporalFacets do not admit it, one per xpath.FacetUnread and per test
// dayForm makes of an xs:date constant, and, by declining, that no such element
// has a Decode<N>: a {test} the runtime path declines too, one reading the
// context item, which charges every value, and one reading the current date
// among them. The admitted rows are the declined ones' nearest forms.
func TestFastDeclinesAssertions(t *testing.T) {
	const onU = `<xs:simpleType name="u"><xs:restriction base="xs:date"/></xs:simpleType>`
	noDate := unmappedBackend{userDate(t, canonicalOfDate(t)), "date"}
	for _, tc := range []struct {
		base, test string
		backend    value.Backend
		want       fastdecline.Condition
	}{
		{"xs:string", "contains($value, 'a')", strict.New(), 0},
		{"xs:string", "matches($value, 'a')", strict.New(), fastdecline.AssertionUnevaluated},
		{"xs:string", ". = 'a'", strict.New(), fastdecline.AssertionContextItem},
		{"xs:string", "$value castable as xs:double", strict.New(), fastdecline.AssertionCastable},
		{"xs:string", "xs:integer($value) gt 3", strict.New(), fastdecline.AssertionCast},
		{"xs:string", "$value = 'a' or $value = 'b'", strict.New(), fastdecline.AssertionForm},
		{"xs:integer", "$value mod 2 = 0", strict.New(), 0},
		{"xs:integer", "$value mod 0 = 0", strict.New(), fastdecline.AssertionForm},
		{"xs:integer", "$value idiv 2 = 0", strict.New(), fastdecline.AssertionForm},
		{"xs:int", "count(@a) = 0", strict.New(), fastdecline.AssertionUnevaluated},
		{"xs:date", "$value lt xs:date('2010-01-01')", strict.New(), 0},
		{"xs:date", "$value lt current-date()", strict.New(), fastdecline.AssertionCurrentDate},
		{"xs:date", "$value lt xs:date('junk')", strict.New(), fastdecline.DayUnparsed},
		{"xs:date", "$value lt xs:date('2010-01-01')", value.Override(strict.New(), editedBackend{"date", canonicalBy(nil)}), fastdecline.MembersNoCanonical},
		{"xs:date", "$value lt xs:date('2010-01-01-00:00')", value.Override(strict.New(), editedBackend{"date", refusing("2010-01-01Z")}), fastdecline.ParsedUnparsed},
		{"u", "$value lt xs:date('2010-01-01')", userDate(t, canonicalOfDate(t)), 0},
		{"u", "$value lt xs:date('2010-01-01')", noDate, fastdecline.DayNoMapping},
		{"u", "year-from-date($value) = 2008", noDate, 0},
		{"xs:dateTimeStamp", "year-from-date($value) = 2008", strict.New(), fastdecline.AssertionForm},
		{"xs:dateTime", "$value lt xs:dateTime('2010-01-01T00:00:00')", strict.New(), fastdecline.AssertionForm},
	} {
		t.Run(tc.base+" "+tc.test, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+onU+restrict(tc.base, `<xs:assertion test="`+tc.test+`"/>`)+`</xs:schema>`)
			var want []fastdecline.Decline
			if tc.want != 0 {
				want = []fastdecline.Decline{{Element: xsd.QName{Local: "i"}, Condition: tc.want}}
			}
			if got, err := fastdecline.Declines(schema, tc.backend); err != nil || !slices.Equal(got, want) {
				t.Errorf("fastdecline.Declines = %v, %v, want %v", got, err, want)
			}
			if fast := string(fastSource(t, schema, tc.backend)); strings.Contains(fast, "func DecodeI(") != (tc.want == 0) {
				t.Errorf("the fast file holds DecodeI: %t, want %t", tc.want != 0, tc.want == 0)
			}
		})
	}
}

// TestFastDeclinesAssertionUndecided pins the declines of the conditions that a
// lexical be Datatype Valid against a type with an admitted assertions facet,
// which codegen, evaluating no {test}, never finds met: an item of a list's
// enumeration, a list's fixed {value} and an item of an enumeration of a list of a
// union, a member of a union's, and a fixed {value constraint}, over a union one
// no basic member ahead of the asserted one accepts. Over no union with a basic
// member over xs:QName or xs:NOTATION, whose default TestFastDeclinesScopedUnion
// holds, a default one, and one a member ahead of the asserted one accepts, asks
// no such thing, and its element gets a Decode<N>.
func TestFastDeclinesAssertionUndecided(t *testing.T) {
	const even = `<xs:simpleType name="E"><xs:restriction base="xs:integer"><xs:assertion test="$value mod 2 = 0"/></xs:restriction></xs:simpleType>`
	for _, tc := range []struct {
		name, body string
		want       fastdecline.Condition
	}{
		{"list enumeration", `<xs:element name="i"><xs:simpleType><xs:restriction><xs:simpleType><xs:list itemType="E"/></xs:simpleType><xs:enumeration value="2 4"/></xs:restriction></xs:simpleType></xs:element>`, fastdecline.ListValueUndecided},
		{"list fixed", `<xs:element name="i" fixed="2 4"><xs:simpleType><xs:list itemType="E"/></xs:simpleType></xs:element>`, fastdecline.FixedUndecided},
		{"list of union enumeration", `<xs:element name="i"><xs:simpleType><xs:restriction><xs:simpleType><xs:list><xs:simpleType><xs:union memberTypes="E xs:string"/></xs:simpleType></xs:list></xs:simpleType><xs:enumeration value="2"/></xs:restriction></xs:simpleType></xs:element>`, fastdecline.ListValueUndecided},
		{"union enumeration", `<xs:element name="i"><xs:simpleType><xs:restriction><xs:simpleType><xs:union memberTypes="E xs:string"/></xs:simpleType><xs:enumeration value="2"/></xs:restriction></xs:simpleType></xs:element>`, fastdecline.UnionValueUndecided},
		{"union fixed", `<xs:element name="i" fixed="1"><xs:simpleType><xs:union memberTypes="E xs:string"/></xs:simpleType></xs:element>`, fastdecline.UnionValueUndecided},
		{"union fixed ahead of it", `<xs:element name="i" fixed="2"><xs:simpleType><xs:union memberTypes="xs:string E"/></xs:simpleType></xs:element>`, 0},
		{"fixed", `<xs:element name="i" type="E" fixed="2"/>`, fastdecline.FixedUndecided},
		{"default", `<xs:element name="i" type="E" default="2"/>`, 0},
	} {
		schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+even+tc.body+`</xs:schema>`)
		var want []fastdecline.Decline
		if tc.want != 0 {
			want = []fastdecline.Decline{{Element: xsd.QName{Local: "i"}, Condition: tc.want}}
		}
		if got, err := fastdecline.Declines(schema, strict.New()); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: fastdecline.Declines = %v, %v, want %v", tc.name, got, err, want)
		}
	}
}

// unmappedBackend is Backend but mapping the builtin type named local by none.
type unmappedBackend struct {
	value.Backend
	local string
}

func (b unmappedBackend) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if typ == (xsd.QName{Space: xsd.XMLSchemaNS, Local: b.local}) {
		return value.Mapping{}, false
	}
	return b.Backend.Mapping(typ)
}

// canonicalOfDate is the Canonical of strict's xs:date Mapping.
func canonicalOfDate(t *testing.T) func(value.Value) (string, error) {
	t.Helper()
	m, ok := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "date"})
	if !ok {
		t.Fatal("strict maps no xs:date")
	}
	return m.Canonical
}

// TestFastDeclinesInapplicableFacet pins StringFacet, IntegerFacet and
// TemporalFacet on a facet cos-applicable-facets admits on no type over the
// row's builtin, which no parsed schema holds and a schema built through the
// xsd constructors can.
func TestFastDeclinesInapplicableFacet(t *testing.T) {
	for _, tc := range []struct {
		local string
		facet xsd.Facet
		want  fastdecline.Condition
	}{
		{"string", xsd.NewFacet(xsd.FacetTotalDigits, []string{"1"}, false), fastdecline.StringFacet},
		{"integer", xsd.NewFacet(xsd.FacetMaxLength, []string{"1"}, false), fastdecline.IntegerFacet},
		{"date", xsd.NewFacet(xsd.FacetMaxLength, []string{"1"}, false), fastdecline.TemporalFacet},
	} {
		schema := constructed(t, xsd.QName{Local: "i"}, tc.local, func(st *xsd.SimpleType) *xsd.SimpleType { return st }, tc.facet)
		want := []fastdecline.Decline{{Element: xsd.QName{Local: "i"}, Condition: tc.want}}
		if got, err := fastdecline.Declines(schema, strict.New()); err != nil || !slices.Equal(got, want) {
			t.Errorf("a %s of xs:%s: fastdecline.Declines = %v, %v, want %v", tc.facet.Kind(), tc.local, got, err, want)
		}
	}
}

// TestEmitFastAssertionHelpers pins the helpers an assertion stage brings to a
// fast file: each row's holds its present lines and none of its absent ones,
// and type-checks with xsd_gen.go, so holds each helper and import its chains
// name and no import they do not. A sized integer's bounds call compareInteger
// and its assertion integerOf, an xs:integer's assertion alone no comparison; a
// string's match calls neither helper, and its fn:normalize-space
// collapseWhiteSpace; and a day comparison reads instant with no
// compareInstant, which a bound beside it calls, and a year neither.
func TestEmitFastAssertionHelpers(t *testing.T) {
	const (
		rule     = `const ruleAssertionsValid xsderr.Rule = "cvc-assertions-valid"`
		reads    = "func integerOf(lexical string) *big.Int {"
		compares = "func compareInteger("
		collapse = "func collapseWhiteSpace(lexical []byte) []byte {"
		timeline = "func instant(year *big.Int, month, day, hour, minute *uint8, second *big.Rat, offset *int16) *big.Rat {"
		window   = "func compareInstant("
	)
	for _, tc := range []struct {
		name, body      string
		present, absent []string
	}{
		{"integer", restrict("xs:integer", `<xs:assertion test="$value lt 5"/>`), []string{rule, reads}, []string{compares, "ruleMinInclusiveValid", "func countDigits("}},
		{"integer totalDigits", restrict("xs:integer", `<xs:totalDigits value="2"/><xs:assertion test="$value lt 5"/>`), []string{rule, reads, "func countDigits(lexical []byte) (total, fraction int) {"}, []string{compares}},
		{"int", restrictInt(`<xs:assertion test="$value lt 5"/>`), []string{rule, reads, "func compareInteger(lexical []byte, bound string) int {"}, nil},
		{"string match", restrict("xs:string", `<xs:assertion test="contains($value, 'a')"/>`), []string{rule}, []string{"func integerOf(", "func collapseWhiteSpace("}},
		{"string length", restrict("xs:string", `<xs:assertion test="string-length($value) = 1"/>`), []string{rule, reads}, []string{"func collapseWhiteSpace("}},
		{"string normalized", restrict("xs:string", `<xs:assertion test="normalize-space($value) = 'a'"/>`), []string{rule, collapse}, []string{"func integerOf("}},
		{"string text", restrict("xs:string", `<xs:assertion test="$value = 'a'"/>`), []string{rule}, []string{"func integerOf(", "func collapseWhiteSpace("}},
		{"day", restrict("xs:date", `<xs:assertion test="$value lt xs:date('2010-01-01')"/>`), []string{rule, timeline}, []string{window, "type temporalValue", "func integerOf(", "ruleMinInclusiveValid"}},
		{"day and bound", restrict("xs:date", `<xs:assertion test="$value lt xs:date('2010-01-01')"/><xs:minInclusive value="2000-01-01"/>`), []string{rule, timeline, "func compareInstant(v, bound *big.Rat, vZoned, boundZoned bool) (order int, ok bool) {"}, nil},
		{"year", restrict("xs:date", `<xs:assertion test="year-from-date($value) = 2008"/>`), []string{rule, reads}, []string{"func instant(", window}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, tc.present, tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestEmitFastMemberKeyHelpers pins the helpers and the imports the key of a
// unique's compared member brings to a fast file that holds no stage and no
// Emitter's function bringing either: a float or a gDay t+, on the document
// element and on a child g of it, under a backend whose Emitter imports
// nothing. Each row's file holds its present lines and none of its absent ones,
// and type-checks with xsd_gen.go, which a float's without strconv and a gDay's
// without math/big or instantKey does not. A float's holds no timeline and a
// gDay's none of its comparisons.
func TestEmitFastMemberKeyHelpers(t *testing.T) {
	const (
		timeline = "func instant(year *big.Int, month, day, hour, minute *uint8, second *big.Rat, offset *int16) *big.Rat {"
		instants = "type instantKey struct {"
		float    = "func(lexical []byte) (float32, error) { return 0, nil }"
		gDay     = "func(lexical []byte) (struct { Day uint8; TimezoneOffset *int16 }, error) { return struct { Day uint8; TimezoneOffset *int16 }{}, nil }"
	)
	// held is the element name of t+ of xs:typ under a unique over t, and child
	// that element as the child g of o.
	held := func(name, typ string) string {
		return `<xs:element name="` + name + `"><xs:complexType><xs:sequence><xs:element name="t" type="xs:` + typ + `" maxOccurs="unbounded"/></xs:sequence></xs:complexType><xs:unique name="u"><xs:selector xpath="t"/><xs:field xpath="."/></xs:unique></xs:element>`
	}
	child := func(typ string) string {
		return `<xs:element name="o"><xs:complexType><xs:sequence>` + held("g", typ) + `</xs:sequence></xs:complexType></xs:element>`
	}
	floatLines, floatAbsent := []string{"\t\"strconv\""}, []string{"func instant(", instants}
	dayLines := []string{timeline, instants, "\t\"math/big\""}
	dayAbsent := []string{"type temporalValue", "func compareInstant(", "\t\"strconv\""}
	for _, tc := range []struct {
		name, body, typ, fn string
		present, absent     []string
	}{
		{"float root", held("o", "float"), "float", float, floatLines, floatAbsent},
		{"float child", child("float"), "float", float, floatLines, floatAbsent},
		{"gDay root", held("o", "gDay"), "gDay", gDay, dayLines, dayAbsent},
		{"gDay child", child("gDay"), "gDay", gDay, dayLines, dayAbsent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: value.Override(strict.New(), emitterBackend{tc.typ, fixedEmitter{tc.fn, nil}})}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, tc.present, tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestTypeConditionOfUnknownForm pins that a condition of no form codegen has a
// case for is an error, so that Generate fails where xpath grows a form codegen
// does not render: the zero AssertionCondition's form is nil, the one value
// outside the sealed sum a package other than xpath can build.
func TestTypeConditionOfUnknownForm(t *testing.T) {
	if c, err := typeConditionOf(xpath.AssertionCondition{}); err == nil {
		t.Errorf("typeConditionOf of a condition of no form = %+v, want an error", c)
	}
}

// TestEmitFastTestHelpers pins the helpers and the import a {test} brings to a
// fast file whose every type brings neither, by the form it is of: each row's
// file holds its present lines and none of its absent ones, and type-checks with
// xsd_gen.go. A cast to xs:int is compared with a constant by integerOf and
// math/big, and two are with each other by neither. The numeral two {test}s
// compare with is one variable.
func TestEmitFastTestHelpers(t *testing.T) {
	const (
		presence = "func hasAttribute(n *xmltree.StartElement, inherited []namedAttribute, space, local string) bool {"
		text     = "func attributeIs(n *xmltree.StartElement, inherited []namedAttribute, space, local, text string) bool {"
		castOf   = "type attributeCast struct {"
		faults   = "func castFaults[T any](n *xmltree.StartElement, inherited []namedAttribute, c attributeCast, parse func([]byte) (T, error)) bool {"
		castIs   = "func castIs[T any](n *xmltree.StartElement, inherited []namedAttribute, c attributeCast, parse func([]byte) (T, error), holds func(v T) bool, want bool) bool {"
		pair     = "func castPairIs[T any](n *xmltree.StartElement, inherited []namedAttribute, left, right attributeCast, parse func([]byte) (T, error), holds func(l, r T) bool, want bool) bool {"
		reads    = "func integerOf(lexical string) *big.Int {"
		big      = "\t\"math/big\""
		number   = "var numberETest = func() float64 {"
		second   = "var numberETest2 = func() float64 {"
	)
	for _, tc := range []struct {
		name, test      string
		present, absent []string
	}{
		{"presence", "@a", []string{presence}, []string{text, castOf, faults, castIs, pair, reads, big}},
		{"text", "@a = '1'", []string{text}, []string{presence, castOf, faults, castIs, pair, reads, big}},
		{"unequal text", "@a != '1'", []string{presence, text}, []string{castOf, faults, castIs, pair, reads, big}},
		{"number", "@a = 1 or @b = 1", []string{castOf, faults, castIs, number}, []string{presence, text, pair, reads, big, second}},
		{"numbers", "@a = 1 or @a = 1.0", []string{castOf, faults, castIs, number, second}, []string{presence, text, pair, reads, big}},
		{"boolean", "xs:boolean(@a)", []string{castOf, faults, castIs}, []string{presence, text, pair, reads, big, number}},
		{"int", "not(xs:int(@a) = 1)", []string{castOf, faults, castIs, reads, big}, []string{presence, text, pair, number}},
		{"pair", "xs:int(@a) = xs:int(@b)", []string{castOf, faults, pair}, []string{presence, text, castIs, reads, big, number}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+testedDecl("e", tc.test)+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, append(tc.present, "func attributeOf(n *xmltree.StartElement, inherited []namedAttribute, space, local string) (text string, ok bool) {"), tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestEmitFastCastFaultsImport pins that a cast in a {test} imports xsderr, which
// castFaults reads, where no function an Emitter writes for the file does.
func TestEmitFastCastFaultsImport(t *testing.T) {
	const fn = "func(lexical []byte) (bool, error) { return string(lexical) == \"true\", nil }"
	b := value.Override(strict.New(), emitterBackend{"boolean", fixedEmitter{fn, nil}})
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+testedDecl("e", "xs:boolean(@a)")+`</xs:schema>`)
	dir := filepath.Join(moduleTempDir(t), "p")
	src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: b}))
	checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, read(t, filepath.Join(dir, fastFileName))}})
}

// TestTestConditionOfUnknown pins the same of a {test}'s condition: the nil
// CTACondition is the one value outside the sealed sum, alone or in a member's
// place.
func TestTestConditionOfUnknown(t *testing.T) {
	for _, c := range []xpath.CTACondition{nil, xpath.CTANegation{}} {
		if got, declined, err := new(emitter).testConditionOf(c, strict.New()); err == nil {
			t.Errorf("testConditionOf(%#v) = %+v, %v, want an error", c, got, declined)
		}
	}
}

// TestEmitFastTypeAssertionHelpers pins the helper and the import the conditions
// of a complex type's {assertions} bring to a fast file whose every other type
// brings neither: each row's holds its present lines and none of its absent
// ones, and type-checks with xsd_gen.go. The rows of a count compared with a
// constant call integerOf, that of a wildcard wrapper the only one to, as does
// the row of a child's integer value, inside an `or` and an operand of an `if` too;
// a count or a sized integer beside an integer attribute, and two children
// compared, read math/big and call no integerOf; and a presence, a string, a
// child's or an attribute's, and a constant, neither. Nor does an empty or a
// simple content read math/big for two children compared, a {test} it inherits,
// whose values it declares no variable of.
func TestEmitFastTypeAssertionHelpers(t *testing.T) {
	const (
		reads = "func integerOf(lexical string) *big.Int {"
		big   = "\t\"math/big\""
	)
	attributeOf := func(typ, test string) string {
		return `<xs:attribute name="x" type="` + typ + `"/><xs:assert test="` + test + `"/>`
	}
	some := `<xs:element name="a" type="xs:int" minOccurs="0"/>`
	pair := some + `<xs:element name="b" type="xs:int" minOccurs="0"/>`
	skip := `<xs:any processContents="skip"/>`
	// inherited is the complex type B, its start tag carrying attrs, of the
	// children of pair and then uses, and the type R restricting it to body.
	inherited := func(attrs, uses, body string) string {
		return `<xs:complexType name="B"` + attrs + `><xs:sequence>` + pair + `</xs:sequence>` + uses + `</xs:complexType><xs:complexType name="R">` + body + `</xs:complexType>`
	}
	emptied := `<xs:complexContent><xs:restriction base="B"/></xs:complexContent>`
	simple := `<xs:simpleContent><xs:restriction base="B"><xs:simpleType><xs:restriction base="xs:string"/></xs:simpleType></xs:restriction></xs:simpleContent>`
	compared := `<xs:assert test="a = b"/>`
	repeated := `<xs:sequence maxOccurs="2">` + pair + `</xs:sequence>` + compared
	single := strings.Replace(choiceDecl("", pair, compared), `name="o"`, `name="c"`, 1)
	for _, tc := range []struct {
		name, body      string
		present, absent []string
	}{
		{"count", elementOnlyDecl("", some, `<xs:assert test="count(a) = 1"/>`), []string{reads, big}, nil},
		{"existence", elementOnlyDecl("", some, `<xs:assert test="a"/>`), []string{reads, big}, nil},
		{"wildcard wrapper count", elementOnlyDecl("", skip, `<xs:assert test="count(a) = 1"/>`), []string{reads, big}, nil},
		{"count beside an xs:integer attribute", elementOnlyDecl("", some, attributeOf("xs:integer", "@x = count(a)")), []string{big}, []string{"integerOf("}},
		{"count beside a sized attribute", elementOnlyDecl("", some, attributeOf("xs:int", "count(a) lt @x")), []string{big}, []string{"integerOf("}},
		{"empty content's count beside an attribute", emptyDecl(attributeOf("xs:integer", "@x = count(a)")), []string{big}, []string{"integerOf("}},
		{"sized attributes", emptyDecl(attributeOf("xs:int", "@x = @x")), []string{big}, []string{"integerOf("}},
		{"attribute presence", emptyDecl(attributeOf("xs:int", "@x")), nil, []string{"integerOf(", big}},
		{"attribute text", emptyDecl(attributeOf("xs:string", "@x = 'v'")), nil, []string{"integerOf(", big}},
		{"child value", elementOnlyDecl("", some, `<xs:assert test="a gt 1"/>`), []string{reads, big}, nil},
		{"child value under or", elementOnlyDecl("", some, attributeOf("xs:string", "@x = 'v' or a = 1")), []string{reads, big}, nil},
		{"attributes compared under or", emptyDecl(attributeOf("xs:int", "@x = @x or not(@x)")), []string{big}, []string{"integerOf("}},
		{"children compared", elementOnlyDecl("", pair, `<xs:assert test="a = b"/>`), []string{big}, []string{"integerOf("}},
		{"a child compared with itself", elementOnlyDecl("", pair, `<xs:assert test="not(a = a)"/>`), []string{big}, []string{"integerOf("}},
		{"child value in an if's test", elementOnlyDecl("", some, `<xs:assert test="if (a eq 1) then true() else false()"/>`), []string{reads, big}, nil},
		{"child value in a then-branch", elementOnlyDecl("", some, attributeOf("xs:string", "if (@x = 'v') then a = 1 else true()")), []string{reads, big}, nil},
		{"children compared in an else-branch", elementOnlyDecl("", pair, attributeOf("xs:string", "if (@x = 'v') then true() else a = b")), []string{big}, []string{"integerOf("}},
		{"attributes under if", emptyDecl(attributeOf("xs:string", "if (@x) then @x = 'v' else false()")), nil, []string{"integerOf(", big}},
		{"truth over empty content", emptyDecl(`<xs:assert test="true()"/><xs:assert test="false()"/>`), nil, []string{"integerOf(", big}},
		{"truth over simple content", `<xs:element name="o"><xs:complexType>` + simpleBody("xs:string", `<xs:assert test="true()"/><xs:assert test="not(true())"/>`) + `</xs:complexType></xs:element>`, nil, []string{"integerOf(", big}},
		{"truth over a choice", choiceDecl("", some, `<xs:assert test="a or false()"/>`), []string{reads, big}, nil},
		{"child text", elementOnlyDecl("", `<xs:element name="a" type="xs:string"/>`, `<xs:assert test="a eq 'v'"/>`), nil, []string{"integerOf(", big}},
		{"children compared in a choice", choiceDecl("", pair, compared), []string{big}, []string{"integerOf("}},
		{"children compared in a repeated sequence", emptyDecl(repeated), []string{big}, []string{"integerOf("}},
		{"children compared in a nested sequence", nestedDecl(`<xs:sequence>` + pair + `</xs:sequence>` + compared), []string{big}, []string{"integerOf("}},
		{"children compared in a nested choice", elementOnlyDecl("", single, ""), []string{big}, []string{"integerOf("}},
		{"children compared in a nested repeated sequence", nestedDecl(repeated), []string{big}, []string{"integerOf("}},
		{"children compared, inherited by a wildcard wrapper", inherited("", compared, emptied) + `<xs:element name="o"><xs:complexType><xs:complexContent><xs:extension base="R"><xs:sequence>` + skip + `</xs:sequence></xs:extension></xs:complexContent></xs:complexType></xs:element>`, []string{big}, []string{"integerOf("}},
		{"children compared, inherited by empty content", inherited("", compared, emptied) + `<xs:element name="o" type="R"/>`, nil, []string{"integerOf(", big}},
		{"children compared under not, inherited by empty content", inherited("", `<xs:assert test="not(a = b)"/>`, emptied) + `<xs:element name="o" type="R"/>`, nil, []string{"integerOf(", big}},
		{"children compared in a then-branch, inherited by empty content", inherited("", attributeOf("xs:string", "if (@x) then a = b else true()"), emptied) + `<xs:element name="o" type="R"/>`, nil, []string{"integerOf(", big}},
		{"children compared, inherited by a nested empty content", inherited("", compared, emptied) + elementOnlyDecl("", `<xs:element name="c" type="R"/>`, ""), nil, []string{"integerOf(", big}},
		{"children compared, inherited by a nillable child's empty content", inherited("", compared, emptied) + elementOnlyDecl("", `<xs:element name="c" type="R" nillable="true"/>`, ""), nil, []string{"integerOf(", big}},
		{"children compared, inherited by simple content", inherited(` mixed="true"`, compared, simple) + `<xs:element name="o" type="R"/>`, nil, []string{"integerOf(", big}},
		{"children compared, inherited by a nested simple content", inherited(` mixed="true"`, compared, simple) + elementOnlyDecl("", `<xs:element name="c" type="R"/>`, ""), nil, []string{"integerOf(", big}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, tc.present, tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestJoinTests pins joinTests' two duties beside joining: that no operand is
// repeated, one below an operand of the same op among them, which go vet reports,
// and that an operand of the other op keeps its parentheses and one of no operand
// its truth.
func TestJoinTests(t *testing.T) {
	of := func(op string, tests ...goTest) goTest { return joinTests(op, tests) }
	x, y, z := goTestOf("x"), goTestOf("y"), goTestOf("z")
	for _, tc := range []struct {
		got  goTest
		want string
	}{
		{of("||", x, y, x), "x || y"},
		{of("||", x, of("||", y, x)), "x || y"},
		{of("&&", goTestOf("x", "y"), y, z), "x && y && z"},
		{of("||", goTestOf("x", "y"), z), "(x && y) || z"},
		{of("&&", of("||", x, y), of("||", x, y)), "(x || y)"},
		{of("||", x, goTestOf()), "x || true"},
		{of("&&", x, goTestOf()), "x"},
		{of("&&"), "true"},
	} {
		if got := tc.got.source(); got != tc.want {
			t.Errorf("joinTests renders %s, want %s", got, tc.want)
		}
	}
}

// everyPrefixBound is an edit of an xs:QName Mapping whose Parse binds every
// prefix, to urn:any, whatever Context it is given: a Parse breaking
// value.Context's doc, which charges a lexical of an unbound prefix.
func everyPrefixBound(m value.Mapping) value.Mapping {
	parse := m.Parse
	m.Parse = func(lexical string, _ value.Context) (value.Value, error) {
		return parse(lexical, boundEverywhere{})
	}
	return m
}

// boundEverywhere is a value.Context binding every prefix to urn:any.
type boundEverywhere struct{}

func (boundEverywhere) LookupNamespace(string) (string, bool) { return "urn:any", true }

// TestImportName pins importName against the toolchain: for every
// standard-library package outside internal and vendor trees, which
// foreignImport admits beside xsderr, and for xsderr, importName of its path
// is the name its package clause declares, as go list reports it.
func TestImportName(t *testing.T) {
	out, err := exec.Command("go", "list", "-f", "{{.ImportPath}} {{.Name}}", "std", xsderrPath).Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	checked := 0
	for line := range strings.Lines(string(out)) {
		path, name, _ := strings.Cut(strings.TrimSpace(line), " ")
		if slices.Contains(strings.Split(path, "/"), "internal") || slices.Contains(strings.Split(path, "/"), "vendor") {
			continue
		}
		checked++
		if got := importName(path); got != name {
			t.Errorf("importName(%q) = %q; want %q, its package clause's", path, got, name)
		}
	}
	if !slices.Contains(strings.Fields(string(out)), "math/rand/v2") {
		t.Errorf("go list std lists no math/rand/v2, whose name is not its last element")
	}
	t.Logf("checked %d paths", checked)
}

// TestAppendableBounds pins appendable's value stage test: a bound of a sized
// integer leaf's integer stages that its target holds admits the leaf, with
// that bound, and one it does not hold declines it, past either end of a
// signed and an unsigned target, an exclusive bound alike past a signed
// target's upper end; a leaf carrying no append function is
// declined whatever its bounds. An enumeration is admitted, with that
// enumeration, where its target holds each member, none among them, and
// declined where one member lies past either end of it. A digits stage, which
// has no appendTest capability, declines the leaf, and so does a pattern
// beside a bound its target holds, and so do temporal stages, duration
// stages and precisionDecimal stages beside an append function.
func TestAppendableBounds(t *testing.T) {
	int8Leaf := leaf{target: reflect.TypeFor[int8](), appends: &function{literal: "func(dst []byte, v int8) []byte { return dst }"}}
	uint8Leaf := leaf{target: reflect.TypeFor[uint8](), appends: &function{literal: "func(dst []byte, v uint8) []byte { return dst }"}}
	for _, tc := range []struct {
		name string
		l    leaf
		s    valueStage
		ok   bool
	}{
		{"int8 127", int8Leaf, bound{upper: true, canonical: "127"}, true},
		{"int8 128", int8Leaf, bound{upper: true, canonical: "128"}, false},
		{"int8 -128", int8Leaf, bound{canonical: "-128"}, true},
		{"int8 -129", int8Leaf, bound{canonical: "-129"}, false},
		{"uint8 0", uint8Leaf, bound{canonical: "0"}, true},
		{"uint8 -1", uint8Leaf, bound{canonical: "-1"}, false},
		{"uint8 255", uint8Leaf, bound{upper: true, canonical: "255"}, true},
		{"uint8 256", uint8Leaf, bound{upper: true, canonical: "256"}, false},
		{"int8 127 exclusive", int8Leaf, bound{upper: true, strict: true, canonical: "127"}, true},
		{"int8 128 exclusive", int8Leaf, bound{upper: true, strict: true, canonical: "128"}, false},
		{"no append function", leaf{target: reflect.TypeFor[int8]()}, bound{canonical: "0"}, false},
		{"int8 enumeration", int8Leaf, enumeration{members: facetMembers{"-128", "0", "127"}}, true},
		{"int8 empty enumeration", int8Leaf, enumeration{members: facetMembers{}}, true},
		{"int8 enumeration 128", int8Leaf, enumeration{members: facetMembers{"0", "128"}}, false},
		{"uint8 enumeration -1", uint8Leaf, enumeration{members: facetMembers{"-1", "0"}}, false},
		{"int8 totalDigits", int8Leaf, digits{limit: 3}, false},
	} {
		stages, ok := appendable(leafStages{leaf: tc.l, stages: integerStages{stages: []valueStage{tc.s}}})
		if ok != tc.ok || ok && !reflect.DeepEqual(stages, []appendTest{tc.s.(appendTest)}) {
			t.Errorf("%s: appendable = (%v, %v), want ok %v", tc.name, stages, ok, tc.ok)
		}
	}
	patterned := leafStages{leaf: int8Leaf, patterns: []*regexp.Regexp{regexp.MustCompile(`\A[0-9]{3}\z`)}, stages: integerStages{stages: []valueStage{bound{upper: true, canonical: "127"}}}}
	if stages, ok := appendable(patterned); ok {
		t.Errorf("int8 127 patterned: appendable = (%v, %v), want ok false", stages, ok)
	}
	fixedBool := leafStages{leaf: int8Leaf, stages: boolStages{fixed: fixedValue{canonical: "true", owner: useOwner}}}
	if stages, ok := appendable(fixedBool); ok {
		t.Errorf("bool stages: appendable = (%v, %v), want ok false", stages, ok)
	}
	timed := leafStages{leaf: int8Leaf, stages: temporalStages{stages: []temporalStage{instantBound{bound{upper: true, canonical: "2000-01-01"}}}}}
	if stages, ok := appendable(timed); ok {
		t.Errorf("temporal stages: appendable = (%v, %v), want ok false", stages, ok)
	}
	durational := leafStages{leaf: int8Leaf, stages: durationStages{stages: []durationStage{durationBound{bound{upper: true, canonical: "P1Y"}}}}}
	if stages, ok := appendable(durational); ok {
		t.Errorf("duration stages: appendable = (%v, %v), want ok false", stages, ok)
	}
	precise := leafStages{leaf: int8Leaf, stages: precisionDecimalStages{}}
	if stages, ok := appendable(precise); ok {
		t.Errorf("precisionDecimal stages: appendable = (%v, %v), want ok false", stages, ok)
	}
}

// TestChainStepsDurations pins chainSteps' clause for duration stages that
// mix an enumeration and bounds, a shape no golden's schema holds: each clause
// once, in its first stage's order, the enumeration's identity clause first
// where an enumeration stage comes first.
func TestChainStepsDurations(t *testing.T) {
	stages := []durationStage{
		mappedEnumeration{members: facetMembers{"P1Y"}},
		durationBound{bound{upper: true, canonical: "P2Y"}},
		mappedEnumeration{members: facetMembers{"P1M"}},
		durationBound{bound{canonical: "P1D"}},
	}
	ls := leafStages{leaf: leaf{target: reflect.TypeFor[int8]()}, stages: durationStages{stages: stages}}
	got := chainSteps(ls, "the value", "a Span")
	want := "then compares that value with the members of its type's enumeration facet by identity and the bounds of its type's {facets} in the order of Datatypes §3.3.6.1"
	if !strings.HasSuffix(got, want) {
		t.Errorf("chainSteps = %q, want it to end %q", got, want)
	}
}

// TestEmitFastOneFieldBound pins what a schema whose only bound is one over
// xs:dayTimeDuration or xs:yearMonthDuration emits: the bound rules its stage
// charges, whose absence fails the type check, and neither compareDuration nor
// the instant it reads, which only a bound over xs:duration calls.
func TestEmitFastOneFieldBound(t *testing.T) {
	for _, tc := range []struct{ typ, facet, stage string }{
		{"xs:dayTimeDuration", `<xs:minExclusive value="PT1S"/>`, "\tif v.Seconds.Cmp(&boundI.Seconds) <= 0 {"},
		{"xs:yearMonthDuration", `<xs:maxInclusive value="P1Y"/>`, "\tif v.Months.Cmp(&boundI.Months) > 0 {"},
	} {
		t.Run(tc.typ, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+restrict(tc.typ, tc.facet)+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, []string{tc.stage}, []string{"func compareDuration", "func instant"})
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestEmitFastFixedUnfolded pins what fixedChain does where the {value} of a
// top-level attribute declaration's fixed {value constraint} folds to no form
// its chain's enumeration stage admits: a lax {attribute wildcard} refuses the
// declaration's name, f, and its type keeps its DecodeO, while a type of a use
// f so fixed, and an element f so fixed, each decline on the row's Condition.
// The first row is f admitted under strict, unedited; each other row's comment
// names the test of fixedChain, or of what it calls, whose deletion admits f.
func TestEmitFastFixedUnfolded(t *testing.T) {
	const match, refused = `case [2]string{"", "f"}:`, `, [2]string{"", "f"}:`
	edited := func(local string, edit func(value.Mapping) value.Mapping) value.Backend {
		return value.Override(strict.New(), editedBackend{local, edit})
	}
	for _, tc := range []struct {
		name, typ, fixed string
		b                value.Backend
		declined         fastdecline.Condition
	}{
		{"admitted", "xs:int", "5", strict.New(), 0},
		// ValidDefault's two: of xs:int's bounds, which fault on a value of no
		// order, and which reject 99999999999, what the edited Parse gives for 5.
		{"undecided", "xs:int", "5", edited("decimal", unordered), fastdecline.FixedUndecided},
		{"decided invalid", "xs:int", "5", edited("decimal", func(m value.Mapping) value.Mapping {
			parse := m.Parse
			m.Parse = func(l string, ctx value.Context) (value.Value, error) {
				if l == "5" {
					l = "99999999999"
				}
				return parse(l, ctx)
			}
			return m
		}), fastdecline.FixedInvalid},
		// The governing mapping's own refusal, of a Parse that accepted the same
		// lexical where ValidDefault called it.
		{"refused on second reading", "xs:string", "a", edited("string", refusingSecond()), fastdecline.FixedUnparsed},
		// canonicalMember's, of no Canonical and of one that errs.
		{"no Canonical", "xs:string", "a", edited("string", canonicalBy(nil)), fastdecline.MembersNoCanonical},
		{"Canonical refuses", "xs:string", "a", edited("string", canonicalBy(func(value.Value) (string, error) { return "", errors.New("refused") })), fastdecline.MembersCanonicalRefused},
		// enumerationForms', of a form no canonical integer or decimal, and of
		// one the type's own mapping does not parse back.
		{"no canonical integer", "xs:int", "1", edited("decimal", leadingZero(t)), fastdecline.NotCanonicalInteger},
		{"no canonical decimal", "xs:decimal", "1.5", edited("decimal", leadingZero(t)), fastdecline.NotCanonicalDecimal},
		{"form unparsed", "xs:double", "1.50", edited("double", refusing("1.5E0")), fastdecline.ParsedUnparsed},
		// memberForm's, of a form that is neither true nor false.
		{"no canonical boolean", "xs:boolean", "true", edited("boolean", canonicalOf("1")), fastdecline.MemberFormNotBoolean},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:attribute name="f" type="`+tc.typ+`" fixed="`+tc.fixed+`"/>`+emptyDecl(`<xs:anyAttribute processContents="lax"/>`)+`</xs:schema>`)
			src := string(fastSource(t, schema, tc.b))
			assertLines(t, fastFileName, src, []string{"func DecodeO(data []byte) (O, error) {"}, nil)
			admitted := tc.declined == 0
			if got := strings.Contains(src, match); got != admitted {
				t.Errorf("a match's case for f rendered: %t, want %t:\n%s", got, admitted, src)
			}
			if got := strings.Contains(src, refused); got == admitted {
				t.Errorf("f among the refused names: %t, want %t:\n%s", got, !admitted, src)
			}
			// want is the Decline of the declaration local, where f is refused.
			want := func(local string) []fastdecline.Decline {
				if admitted {
					return nil
				}
				return []fastdecline.Decline{{Element: xsd.QName{Local: local}, Condition: tc.declined}}
			}
			use := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+emptyDecl(`<xs:attribute name="f" type="`+tc.typ+`" fixed="`+tc.fixed+`"/>`)+`</xs:schema>`)
			if got, err := fastdecline.Declines(use, tc.b); err != nil || !slices.Equal(got, want("o")) {
				t.Errorf("fastdecline.Declines of a use f so fixed = %v, %v, want %v", got, err, want("o"))
			}
			element := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="f" type="`+tc.typ+`" fixed="`+tc.fixed+`"/></xs:schema>`)
			if got, err := fastdecline.Declines(element, tc.b); err != nil || !slices.Equal(got, want("f")) {
				t.Errorf("fastdecline.Declines of an element f so fixed = %v, %v, want %v", got, err, want("f"))
			}
		})
	}
}

// countedBackend is strict but that it answers no Mapping after its first left
// calls of it, which breaks the value.Backend contract.
type countedBackend struct{ left *int }

func (b countedBackend) Mapping(typ xsd.QName) (value.Mapping, bool) {
	*b.left--
	if *b.left < 0 {
		return value.Mapping{}, false
	}
	return strict.New().Mapping(typ)
}

// TestFixedChainNoMapping pins fixedChain's test of its governing mapping,
// which no backend answering one name alike each time fails: atomicLeaf admits
// no type without one. Over xs:boolean the last Mapping call of fixedChain is
// that read, so a backend that answers every call but it declines there.
func TestFixedChainNoMapping(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:attribute name="f" type="xs:boolean" fixed="true"/></xs:schema>`)
	e := &emitter{schema: schema}
	f, _ := schema.Attribute(xsd.QName{Local: "f"})
	vc, _ := f.ValueConstraint()
	st, ok := schema.ResolvedSimpleType(f.TypeDefinition())
	if !ok {
		t.Fatal("xs:boolean does not resolve")
	}
	ls, c, err := e.atomicLeaf(st, strict.New())
	if err != nil || c != 0 {
		t.Fatalf("atomicLeaf = %v, %v", c, err)
	}
	const calls = 100
	left := calls
	if _, c, err := e.fixedChain(ls, vc, useOwner, countedBackend{&left}); err != nil || c != 0 {
		t.Fatalf("fixedChain = %v, %v, want no Condition", c, err)
	}
	last := calls - left - 1
	if _, c, err := e.fixedChain(ls, vc, useOwner, countedBackend{&last}); err != nil || c != fastdecline.FixedNoMapping {
		t.Errorf("fixedChain without its last Mapping = %v, %v, want %v", c, err, fastdecline.FixedNoMapping)
	}
}

// TestEmitFastBuiltString pins stringStagesOf's facet test on a schema built
// through the xsd constructors, where xs:string is whatever type of that name
// the builder was given: elementOnlyDecl with child and attribute, its
// xs:string replaced by a primitive of the row's facets, gets a fast file
// exactly where those facets are one whiteSpace facet, preserve, replace or
// collapse, length facets whose {value} an int holds, pattern facets
// patternOf compiles and an enumeration of a member strict's xs:string maps:
// never for no whiteSpace facet, an unknown whiteSpace {value} or a pattern
// regex.Translate refuses. The last row's body, a restriction of xs:string by
// a whiteSpace collapse and an enumeration, its xs:string replaced by a
// primitive of no facet, pins foldMembers' decline of an enumeration whose
// declaring type's {base type definition} has no whiteSpace in force, where
// codec normalizes the member under none: no fast file, and no Generate
// error.
func TestEmitFastBuiltString(t *testing.T) {
	ws := func(value string) xsd.Facet { return xsd.NewFacet(xsd.FacetWhiteSpace, []string{value}, false) }
	for _, tc := range []struct {
		name   string
		facets []xsd.Facet
		fast   bool
		body   string
	}{
		{"preserve", []xsd.Facet{ws("preserve")}, true, ""},
		{"preserve and maxLength", []xsd.Facet{ws("preserve"), xsd.NewFacet(xsd.FacetMaxLength, []string{"1"}, false)}, true, ""},
		{"replace", []xsd.Facet{ws("replace")}, true, ""},
		{"collapse", []xsd.Facet{ws("collapse")}, true, ""},
		{"no whiteSpace", nil, false, ""},
		{"maxLength alone", []xsd.Facet{xsd.NewFacet(xsd.FacetMaxLength, []string{"1"}, false)}, false, ""},
		{"unknown whiteSpace", []xsd.Facet{ws("trim")}, false, ""},
		{"preserve and pattern", []xsd.Facet{ws("preserve"), xsd.NewFacet(xsd.FacetPattern, []string{"a"}, false)}, true, ""},
		{"preserve and refused pattern", []xsd.Facet{ws("preserve"), xsd.NewFacet(xsd.FacetPattern, []string{`\d{0,2000}`}, false)}, false, ""},
		{"preserve and enumeration", []xsd.Facet{ws("preserve"), xsd.NewEnumerationFacet([]xsd.EnumerationMember{xsd.NewEnumerationMember("a", nil, nil)})}, true, ""},
		{"enumeration over no whiteSpace", nil, false, restrict("xs:string", `<xs:whiteSpace value="collapse"/><xs:enumeration value="a"/>`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := tc.body
			if body == "" {
				body = elementOnlyDecl("", child, attribute)
			}
			parsed := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+body+`</xs:schema>`)
			str, err := xsd.NewPrimitiveType(xsderr.Loc{}, xsd.QName{Space: xsd.XMLSchemaNS, Local: "string"}, tc.facets, nil)
			if err != nil {
				t.Fatal(err)
			}
			src := fastSource(t, replacedSchema(t, parsed, str), strict.New())
			if (src != nil) != tc.fast {
				t.Errorf("Generate writes xsd_fast_gen.go: %v, want %v:\n%s", src != nil, tc.fast, src)
			}
		})
	}
}

// TestEmitFastPrimitiveTwin pins stringStagesOf's decline of a primitive that
// is not, by identity, the schema's builtin xs:string or xs:anyURI, built
// through the xsd constructors: the type T of element t, a restriction of
// the row's builtin, is first given a fast file, then, replaced by a
// restriction of an owned primitive minted with that builtin's name and
// whiteSpace, the builtin left in the schema, gets none, though goshape gives
// it string and strict's Mapping of that name carries an Emitter.
func TestEmitFastPrimitiveTwin(t *testing.T) {
	for _, tc := range []struct{ local, whiteSpace string }{
		{"string", "preserve"},
		{"anyURI", "collapse"},
	} {
		t.Run(tc.local, func(t *testing.T) {
			parsed := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="t" type="T"/><xs:simpleType name="T"><xs:restriction base="xs:`+tc.local+`"/></xs:simpleType></xs:schema>`)
			if fastSource(t, parsed, strict.New()) == nil {
				t.Fatalf("Generate writes no xsd_fast_gen.go for a restriction of the builtin xs:%s", tc.local)
			}
			twin, err := xsd.NewPrimitiveType(xsderr.Loc{}, xsd.QName{Space: xsd.XMLSchemaNS, Local: tc.local}, []xsd.Facet{xsd.NewFacet(xsd.FacetWhiteSpace, []string{tc.whiteSpace}, false)}, nil)
			if err != nil {
				t.Fatal(err)
			}
			restriction, err := xsd.NewSimpleType(xsderr.Loc{}, xsd.QName{Local: "T"}, xsd.RestrictionDerivation{}, xsd.OwnedSimpleType{Definition: twin}, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if src := fastSource(t, replacedSchema(t, parsed, restriction), strict.New()); src != nil {
				t.Errorf("Generate writes xsd_fast_gen.go for a restriction of a twin of xs:%s, want none:\n%s", tc.local, src)
			}
		})
	}
}

// TestTemporalFacetsTimezoneResidual pins temporalFacets' decline of an
// explicitTimezone facet whose {value} is none of optional, required and
// prohibited, which no parsed schema holds (the parser rejects the token), on
// a restriction of xs:date built through the xsd constructors: its Condition
// is TemporalTimezone, where the facet's required and prohibited twins each
// give one stage.
func TestTemporalFacetsTimezoneResidual(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="d" type="xs:date"/></xs:schema>`)
	date, ok := schema.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: "date"})
	base, isSimple := date.(*xsd.SimpleType)
	if !ok || !isSimple {
		t.Fatalf("the parsed schema holds no simple type xs:date: %v", date)
	}
	for _, tc := range []struct {
		value  string
		stages int
		want   fastdecline.Condition
	}{
		{"bogus", 0, fastdecline.TemporalTimezone},
		{"required", 1, 0},
		{"prohibited", 1, 0},
	} {
		st, err := xsd.NewSimpleType(xsderr.Loc{}, xsd.QName{Local: "T"}, xsd.RestrictionDerivation{}, xsd.OwnedSimpleType{Definition: base},
			[]xsd.Facet{xsd.NewFacet(xsd.FacetExplicitTimezone, []string{tc.value}, false)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		stages, _, c, err := temporalFacets(schema, strict.New(), st, goshape.AtomicDate)
		if err != nil || c != tc.want || len(stages) != tc.stages {
			t.Errorf("temporalFacets of explicitTimezone %s = %d stages, %v, %v; want %d stages and Condition %v", tc.value, len(stages), c, err, tc.stages, tc.want)
		}
	}
}

// TestEmitFastBuiltEmptySequence pins that a sequence of no particle in
// element-only content with no {open content}, built through the xsd
// constructors, is admitted as a parsed one is: the type T of element o, its
// content replaced by such a sequence occurring exactly once, its one
// attribute use kept, gets a DecodeO and, holding no child, no AppendO.
func TestEmitFastBuiltEmptySequence(t *testing.T) {
	parsed := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="o" type="T"/><xs:complexType name="T"><xs:sequence>`+child+`</xs:sequence>`+attribute+`</xs:complexType></xs:schema>`)
	declared, _ := parsed.Type(xsd.QName{Local: "T"})
	ct, isComplex := declared.(xsd.ComplexType)
	if !isComplex || len(ct.AttributeUses()) != 1 {
		t.Fatalf("the parsed schema declares no complex type T of one attribute use: %v", declared)
	}
	group, err := xsd.NewModelGroup(xsderr.Loc{}, xsd.CompositorSequence, nil)
	if err != nil {
		t.Fatal(err)
	}
	particle, err := xsd.NewParticle(xsderr.Loc{}, goshape.ExactlyOnce(), xsd.ResolvedTerm{Term: group})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := xsd.NewComplexType(ct.Loc(), ct.Name(), anyTypeName, nil, xsd.DerivationRestriction, false,
		[]xsd.AttributeUseOrGroupRef{xsd.ResolvedAttributeUse{Use: ct.AttributeUses()[0]}}, nil, nil, xsd.ElementContent{Particle: particle}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	src := string(fastSource(t, replacedSchema(t, parsed, empty), strict.New()))
	assertLines(t, fastFileName, src, []string{"func DecodeO(data []byte) (O, error) {"}, []string{"func AppendO("})
}

// TestEmitFastElementOnlyCollision pins renderFast's collision rule, each
// entry gated on its own name: in readmeLayout, o's entry DecodeO would
// redeclare the type DecodeO of the element decodeO, and AppendO the type
// AppendO of appendO, neither of which gets a fast function, its complex type
// having an assertion, so the fast file holds the other entry alone,
// and the package type-checks.
func TestEmitFastElementOnlyCollision(t *testing.T) {
	for _, tc := range []struct {
		element, entry, other string
	}{
		{"decodeO", "func DecodeO(", "func AppendO(dst []byte, v O) ([]byte, error) {"},
		{"appendO", "func AppendO(", "func DecodeO(data []byte) (O, error) {"},
	} {
		t.Run(tc.element, func(t *testing.T) {
			schema := parseString(t, readmeLayout+elementOnlyDecl("", child, attribute)+`<xs:element name="`+tc.element+`"><xs:complexType><xs:sequence><xs:element name="z" type="xs:boolean"/></xs:sequence><xs:assert test="in-scope-prefixes(.) = 'a'"/></xs:complexType></xs:element></xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			own := strings.ToUpper(tc.element[:1]) + tc.element[1:]
			assertLines(t, "xsd_gen.go", src, []string{"type " + own + " struct {"}, nil)
			assertLines(t, fastFileName, fast, []string{tc.other}, []string{tc.entry, "func Decode" + own + "(", "func Append" + own + "("})
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestEmitFastElementOnlyWithheld pins the fast file of a target whose one
// fast function contributes nothing: in readmeLayout, o, of child and no use,
// gets no AppendO, and its DecodeO would redeclare the type DecodeO of the
// element decodeO, which gets no fast function, its complex type having an
// assertion, so Generate writes no xsd_fast_gen.go.
func TestEmitFastElementOnlyWithheld(t *testing.T) {
	schema := parseString(t, readmeLayout+elementOnlyDecl("", child, "")+`<xs:element name="decodeO"><xs:complexType><xs:sequence><xs:element name="z" type="xs:boolean"/></xs:sequence><xs:assert test="in-scope-prefixes(.) = 'a'"/></xs:complexType></xs:element></xs:schema>`)
	if src := fastSource(t, schema, strict.New()); src != nil {
		t.Errorf("Generate writes xsd_fast_gen.go, want none:\n%s", src)
	}
}

// refLayout is readmeLayout binding the prefix t to its target namespace, so
// that an <element ref> names a top-level element of urn:t.
const refLayout = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:t="urn:t" targetNamespace="urn:t" elementFormDefault="qualified">`

// TestEmitFastElementRefs pins elementOnlyOf's admission of a particle whose
// term is an <element ref> to a top-level element, and of a nested child, one
// whose governing type is complex: in refLayout, elementOnlyDecl of the row's
// particles, under strict's backend, gets a fast file holding DecodeO and the
// row's lines, and type-checks with xsd_gen.go. A ref to an element of a leaf
// type converts each value the leaf's function maps to the type the walk
// emitted for that element, the field's own, a head that blocks substitution
// or whose other member is abstract among them, for which
// goshape.SubstitutionSum answers no sum. A nested child, a ref to a
// complex element or a local element of the named complex type T, which pins
// nestedChildOf's read of e.emitted, of element-only content or, in the empty
// rows, of empty content, is decoded by its type's decode function,
// called on the Reader and the admitted start tag, named from that type, but
// in the nested name taken row, where comp's entry, rendered first, names its
// staged function of foo decodeCompFoo, so the decode function of the type
// CompFoo is decodeCompFoo2. The child ref row is of order.xsd's shape but for
// its ref, and gets no AppendO, since appends declines a converted child; no
// row gets one.
func TestEmitFastElementRefs(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		lines      []string
	}{
		{"child ref", `<xs:element name="i" type="xs:string"/>` + elementOnlyDecl("", `<xs:element ref="t:i" maxOccurs="unbounded"/>`, attribute), []string{"\t\t\t\tv.I = append(v.I, I(s))"}},
		{"second particle ref, optional", `<xs:element name="j" type="xs:int"/>` + elementOnlyDecl("", child+`<xs:element ref="t:j" minOccurs="0"/>`, attribute), []string{"\t\t\t\tx := J(s)\n\t\t\t\tv.J = &x"}},
		{"datatype struct ref, once", `<xs:element name="d" type="xs:date"/>` + elementOnlyDecl("", `<xs:element ref="t:d"/>`, ""), []string{"\t\t\t\tv.D = D(s)"}},
		{"ref to head blocking substitution", `<xs:element name="h" type="xs:int" block="substitution"/><xs:element name="m" type="xs:int" substitutionGroup="t:h"/>` + elementOnlyDecl("", `<xs:element ref="t:h"/>`, ""), []string{"\t\t\t\tv.H = H(s)"}},
		{"ref to head of abstract members", `<xs:element name="h" type="xs:int"/><xs:element name="m" type="xs:int" substitutionGroup="t:h" abstract="true"/>` + elementOnlyDecl("", `<xs:element ref="t:h"/>`, ""), []string{"\t\t\t\tv.H = H(s)"}},
		{"complex ref, optional", `<xs:element name="c"><xs:complexType><xs:sequence>` + child + `</xs:sequence></xs:complexType></xs:element>` + elementOnlyDecl("", `<xs:element ref="t:c" minOccurs="0"/>`, attribute), []string{"\t\t\t\ts, ok := decodeC(r, n)\n\t\t\t\tif !ok {\n\t\t\t\t\treturn zero, errUndecided\n\t\t\t\t}\n\t\t\t\tv.C = &s\n\t\t\t\tcontinue"}},
		{"nested name taken", `<xs:element name="comp"><xs:complexType><xs:sequence><xs:element name="foo" type="xs:byte"/></xs:sequence></xs:complexType></xs:element><xs:complexType name="CompFoo"><xs:sequence>` + child + `</xs:sequence></xs:complexType>` + elementOnlyDecl("", `<xs:element name="x" type="t:CompFoo"/>`, ""), []string{"func decodeCompFoo(lexical []byte) (int8, error) {", "\t\t\t\ts, ok := decodeCompFoo2(r, n)"}},
		{"local of named empty type", `<xs:complexType name="T">` + attribute + `</xs:complexType>` + elementOnlyDecl("", `<xs:element name="c" type="t:T"/>`, ""), []string{"\t\t\t\ts, ok := decodeT(r, n)", "func decodeT(r nodeReader, n *xmltree.StartElement) (T, bool) {"}},
		{"empty ref", `<xs:element name="e"><xs:complexType>` + attribute + `</xs:complexType></xs:element>` + elementOnlyDecl("", `<xs:element ref="t:e"/>`, ""), []string{"\t\t\t\ts, ok := decodeE(r, n)", "func decodeE(r nodeReader, n *xmltree.StartElement) (E, bool) {"}},
		{"local of named type, repeated", `<xs:complexType name="T"><xs:sequence>` + child + `</xs:sequence>` + attribute + `</xs:complexType>` + elementOnlyDecl("", `<xs:element name="c" type="t:T" maxOccurs="unbounded"/>`, ""), []string{"\t\t\tcase depth == 1 && (particle == -1 || particle == 0) && admitted(n, \"urn:t\", \"c\", [2]string{\"\", \"k\"}):\n\t\t\t\tparticle = 0\n\t\t\t\ts, ok := decodeT(r, n)\n\t\t\t\tif !ok {\n\t\t\t\t\treturn zero, errUndecided\n\t\t\t\t}\n\t\t\t\tv.C = append(v.C, s)\n\t\t\t\tcontinue"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, refLayout+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, append([]string{"func DecodeO(data []byte) (O, error) {"}, tc.lines...), []string{"func AppendO(dst []byte, v O) ([]byte, error) {"})
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// restrictList is an element l whose anonymous simple type restricts by facets
// an anonymous list whose {item type definition} is item.
func restrictList(item, facets string) string {
	return `<xs:element name="l"><xs:simpleType><xs:restriction><xs:simpleType><xs:list itemType="` + item + `"/></xs:simpleType>` + facets + `</xs:restriction></xs:simpleType></xs:element>`
}

// TestEmitFastCountImport pins the imports a length, a string's enumeration
// or an explicitTimezone stage brings: each row's declaration, restricted by
// maxLength or by an enumeration, or by an explicitTimezone, under a backend
// whose Emitter's function for its leaf imports nothing, or, for
// xs:dateTimeStamp's and xs:date's, math/big alone, gets a fast file charging
// the row's rule that type-checks with xsd_gen.go, so it imports xsderr for a
// list's count stage, xsderr and unicode/utf8 for a string's character stage,
// xsderr alone, no unicode/utf8, for a string's enumeration stage, and xsderr
// for a dateTimeStamp's explicitTimezone stage and for a date's
// explicitTimezone required.
func TestEmitFastCountImport(t *testing.T) {
	const (
		maxLength = "\tconst ruleMaxLengthValid xsderr.Rule = \"cvc-maxLength-valid\""
		str       = "func(lexical []byte) (string, error) {\n\treturn string(lexical), nil\n}"
	)
	instant, _ := goshape.AtomicDateTime.Struct()
	date, _ := goshape.AtomicDate.Struct()
	for _, tc := range []struct {
		name, body, local, fn, n, rule string
		imports                        []string
	}{
		{"list of boolean", restrictList("xs:boolean", `<xs:maxLength value="2"/>`), "boolean", "func(lexical []byte) (bool, error) {\n\treturn string(lexical) == \"true\", nil\n}", "L", maxLength, nil},
		{"string", restrict("xs:string", `<xs:maxLength value="2"/>`), "string", str, "I", maxLength, nil},
		{"string enumeration", restrict("xs:string", `<xs:enumeration value="a"/>`), "string", str, "I", "\tconst ruleEnumerationValid xsderr.Rule = \"cvc-enumeration-valid\"", nil},
		{"dateTimeStamp", `<xs:element name="i" type="xs:dateTimeStamp"/>`, "dateTimeStamp", "func(lexical []byte) (v " + goSource(instant) + ", err error) {\n\treturn v, nil\n}", "I", "\tconst ruleExplicitTimezoneValid xsderr.Rule = \"cvc-explicitTimezone-valid\"", []string{"math/big"}},
		{"date explicitTimezone required", restrict("xs:date", `<xs:explicitTimezone value="required"/>`), "date", "func(lexical []byte) (v " + goSource(date) + ", err error) {\n\treturn v, nil\n}", "I", "\tconst ruleExplicitTimezoneValid xsderr.Rule = \"cvc-explicitTimezone-valid\"", []string{"math/big"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: value.Override(strict.New(), emitterBackend{tc.local, fixedEmitter{tc.fn, tc.imports}})}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, []string{"func Decode" + tc.n + "(data []byte) (" + tc.n + ", error) {", tc.rule}, nil)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestEmitFastListEnumerationImport pins the imports a listRoot's
// enumeration stage brings: a list of xs:boolean, whose Emitter's function
// imports nothing, restricted by an enumeration, whose entry DecodeL would
// redeclare the type DecodeL of the element decodeL, which gets no fast
// function, its complex type having an assertion, gets a fast file
// holding decodeL and no entry, whose entrySource would import slices, and
// type-checks with xsd_gen.go, so the stage imports slices and xsderr itself.
func TestEmitFastListEnumerationImport(t *testing.T) {
	fn := "func(lexical []byte) (bool, error) {\n\treturn string(lexical) == \"true\", nil\n}"
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+restrictList("xs:boolean", `<xs:enumeration value="true false"/>`)+`<xs:element name="decodeL"><xs:complexType><xs:sequence><xs:element name="z" type="xs:boolean"/></xs:sequence><xs:assert test="in-scope-prefixes(.) = 'a'"/></xs:complexType></xs:element></xs:schema>`)
	dir := filepath.Join(moduleTempDir(t), "p")
	src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: value.Override(strict.New(), emitterBackend{"boolean", fixedEmitter{fn, nil}})}))
	fast := read(t, filepath.Join(dir, fastFileName))
	assertLines(t, fastFileName, fast, []string{"func decodeL(lexical []byte) (L, error) {", "\tconst ruleEnumerationValid xsderr.Rule = \"cvc-enumeration-valid\""}, []string{"func DecodeL(", "func admitted("})
	checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
}

// TestEmitFastStringHelpers pins the whiteSpace helpers string chains alone
// call: each row's fast file holds its present lines and none of its absent
// ones, and type-checks with xsd_gen.go. A listRoot of xs:string items holds
// no collapseWhiteSpace, which no function it renders calls, and
// isWhiteSpace, which nextItem calls; an xs:string root, whose chain has no
// whiteSpace stage, holds none of collapseWhiteSpace, replaceWhiteSpace and
// isWhiteSpace; and beside an xs:normalizedString root it holds
// replaceWhiteSpace and isWhiteSpace, which that root's chain calls, and
// still no collapseWhiteSpace.
func TestEmitFastStringHelpers(t *testing.T) {
	const (
		collapse = "func collapseWhiteSpace("
		replace  = "func replaceWhiteSpace(lexical []byte) []byte {"
		space    = "func isWhiteSpace(c byte) bool {"
	)
	for _, tc := range []struct {
		name, body      string
		present, absent []string
	}{
		{"list of string", `<xs:element name="l"><xs:simpleType><xs:list itemType="xs:string"/></xs:simpleType></xs:element>`, []string{"func decodeL(lexical []byte) (L, error) {", "\t\ts, err := parseL(item)", space}, []string{collapse}},
		{"string root", `<xs:element name="s" type="xs:string"/>`, []string{"func decodeS(lexical []byte) (S, error) {"}, []string{collapse, replace, "func isWhiteSpace("}},
		{"string and normalizedString roots", `<xs:element name="s" type="xs:string"/><xs:element name="n" type="xs:normalizedString"/>`, []string{"\tnormalized := replaceWhiteSpace(lexical)", replace, space}, []string{collapse}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, tc.present, tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestEmitFastStringListPattern pins the helpers a listRoot's patterns bring
// to a fast file holding no integer chain: a list of xs:string items, whose
// leaf has no collapse, restricted by a pattern gets a fast file holding
// collapseWhiteSpace and rulePatternValid, which its decodeN calls, and no
// integerPattern, which nothing calls, and type-checks with xsd_gen.go.
func TestEmitFastStringListPattern(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+restrictList("xs:string", `<xs:pattern value="a+( a+)*"/>`)+`</xs:schema>`)
	dir := filepath.Join(moduleTempDir(t), "p")
	src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
	fast := read(t, filepath.Join(dir, fastFileName))
	assertLines(t, fastFileName, fast, []string{"func decodeL(lexical []byte) (L, error) {", "func collapseWhiteSpace(lexical []byte) []byte {", `const rulePatternValid xsderr.Rule = "cvc-pattern-valid"`}, []string{"var integerPattern"})
	checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
}

// TestEmitFastListEnumerationUnmapped pins foldItems' decline of a member
// one of whose items is not Datatype Valid against the item type, which the
// parser rejects (enumeration-valid-restriction), so the schema is built
// through the constructors: a list of xs:int restricted by an enumeration
// whose one member is "1 x", which xs:int's mapping refuses, and a list of a
// restriction of xs:int by maxInclusive 100 restricted by an enumeration of
// the members "101" and "50", whose "101" that mapping maps and the facet
// refuses, each get no fast function; codec.Decode does not decode either
// type's document "<l>50</l>", which the second's member "50" would decide.
func TestEmitFastListEnumerationUnmapped(t *testing.T) {
	member := func(lexical string) xsd.EnumerationMember { return xsd.NewEnumerationMember(lexical, nil, nil) }
	for _, schema := range []*xsd.Schema{
		constructedList(t, "int", xsd.NewEnumerationFacet([]xsd.EnumerationMember{member("1 x")})),
		constructedList(t, "int", xsd.NewEnumerationFacet([]xsd.EnumerationMember{member("101"), member("50")}), xsd.NewFacet(xsd.FacetMaxInclusive, []string{"100"}, false)),
	} {
		if _, err := codec.Decode[[]int32](schema, strict.New(), []byte("<l>50</l>")); err == nil {
			t.Error(`codec.Decode decodes "<l>50</l>"`)
		}
		if src := fastSource(t, schema, strict.New()); src != nil {
			t.Errorf("Generate writes xsd_fast_gen.go, want none:\n%s", src)
		}
	}
}

// TestEmitFastListEnumerationEmpty pins the enumeration stage of an
// enumeration facet of no members, which xsd.NewEnumerationFacet builds, so
// the schema is built through the constructors: a list of xs:int restricted by
// one gets a fast file holding the stage over no member, which no list equals,
// and type-checks with xsd_gen.go.
func TestEmitFastListEnumerationEmpty(t *testing.T) {
	schema := constructedList(t, "int", xsd.NewEnumerationFacet(nil))
	dir := filepath.Join(moduleTempDir(t), "p")
	src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
	fast := read(t, filepath.Join(dir, fastFileName))
	assertLines(t, fastFileName, fast, []string{"var enumerationL = []L{}", "\tif !slices.ContainsFunc(enumerationL, func(m L) bool { return slices.Equal(v, m) }) {"}, nil)
	checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
}

// constructedList builds through the xsd constructors, on strict's seeded
// builtins, a schema whose one element l has the type R restricting by facet
// an anonymous list of the builtin named local in the XML Schema namespace
// or, given itemFacets, of the anonymous restriction of that builtin by them.
func constructedList(t *testing.T, local string, facet xsd.Facet, itemFacets ...xsd.Facet) *xsd.Schema {
	t.Helper()
	return constructed(t, xsd.QName{Local: "l"}, local, func(item *xsd.SimpleType) *xsd.SimpleType {
		var err error
		if len(itemFacets) > 0 {
			item, err = xsd.NewSimpleType(xsderr.Loc{}, xsd.QName{}, xsd.RestrictionDerivation{}, xsd.OwnedSimpleType{Definition: item}, itemFacets, nil)
			if err != nil {
				t.Fatal(err)
			}
		}
		list, err := xsd.NewSimpleType(xsderr.Loc{}, xsd.QName{}, xsd.ListDerivation{Item: xsd.OwnedSimpleType{Definition: item}},
			xsd.OwnedSimpleType{Definition: xsd.AnySimpleType()}, []xsd.Facet{xsd.NewFacet(xsd.FacetWhiteSpace, []string{"collapse"}, true)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}, facet)
}

// constructed builds through the xsd constructors, on strict's seeded
// builtins, a schema whose one element, named element, has the type R
// restricting by facet the type base returns given the builtin named local
// in the XML Schema namespace. It declares no notation, and is built by
// xsd.SchemaBuilder.Finalize, whose doc states which constraints it leaves
// unchecked.
func constructed(t *testing.T, element xsd.QName, local string, base func(builtin *xsd.SimpleType) *xsd.SimpleType, facet xsd.Facet) *xsd.Schema {
	t.Helper()
	seeded, err := builtin.Seed(strict.New())
	if err != nil {
		t.Fatal(err)
	}
	b := xsd.NewSchemaBuilder()
	var named *xsd.SimpleType
	for _, st := range seeded {
		b.AddType(st)
		if st.Name() == (xsd.QName{Space: xsd.XMLSchemaNS, Local: local}) {
			named = st
		}
	}
	name := xsd.QName{Local: "R"}
	r, err := xsd.NewSimpleType(xsderr.Loc{}, name, xsd.RestrictionDerivation{}, xsd.OwnedSimpleType{Definition: base(named)},
		[]xsd.Facet{facet}, nil)
	if err != nil {
		t.Fatal(err)
	}
	e, err := xsd.NewElementDeclaration(xsderr.Loc{}, element, xsd.TypeDefinitionRef{Name: name}, nil, xsd.NewGlobalScope(), nil, false, nil, nil, nil, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	b.AddType(r)
	b.AddElement(e)
	schema, err := b.Finalize()
	if err != nil {
		t.Fatalf("Finalize: %v", err)
	}
	return schema
}

// restrictInt is an element i whose anonymous simple type restricts xs:int by
// facets.
func restrictInt(facets string) string {
	return restrict("xs:int", facets)
}

// restrict is an element i whose anonymous simple type restricts base by
// facets.
func restrict(base, facets string) string {
	return `<xs:element name="i"><xs:simpleType><xs:restriction base="` + base + `">` + facets + `</xs:restriction></xs:simpleType></xs:element>`
}

// TestEmitFastIntegerRestatements pins integerStagesOf's admissions beyond
// the builtins: a restriction of xs:int restating xs:integer's pattern or
// fractionDigits 0 still gets a fast function.
func TestEmitFastIntegerRestatements(t *testing.T) {
	for _, facets := range []string{`<xs:pattern value="[\-+]?[0-9]+"/>`, `<xs:fractionDigits value="0"/>`} {
		schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+restrictInt(facets)+`</xs:schema>`)
		if src := fastSource(t, schema, strict.New()); !bytes.Contains(src, []byte("func decodeI(")) {
			t.Errorf("%s: Generate writes xsd_fast_gen.go %q, want a source holding decodeI", facets, src)
		}
	}
}

// TestEmitFastExclusiveBounds pins integerStagesOf's and decimalStagesOf's
// exclusive bounds: each row's minExclusive or maxExclusive, on an atomic
// root or on a complex type's attribute leaf, over a sized integer, big.Int
// or big.Rat, gets a fast file holding the stage that rejects a value equal
// to the bound's canonical {value}, under the operator failing gives it, and
// charges the exclusive rule in a message naming that rule's relation.
func TestEmitFastExclusiveBounds(t *testing.T) {
	type form struct{ kind, order, rule, id, relation string }
	lower := form{"minExclusive", "<=", "ruleMinExclusiveValid", "cvc-minExclusive-valid", "greater than"}
	upper := form{"maxExclusive", ">=", "ruleMaxExclusiveValid", "cvc-maxExclusive-valid", "less than"}
	for _, tc := range []struct {
		name, body, compare, value string
		form                       form
	}{
		{"int minExclusive", restrictInt(`<xs:minExclusive value="0"/>`), "compareInteger", "0", lower},
		{"int maxExclusive", restrictInt(`<xs:maxExclusive value="9"/>`), "compareInteger", "9", upper},
		{"attribute int minExclusive", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:int"><xs:minExclusive value="0"/></xs:restriction>`)), "compareInteger", "0", lower},
		{"attribute int maxExclusive", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:int"><xs:maxExclusive value="9"/></xs:restriction>`)), "compareInteger", "9", upper},
		{"integer minExclusive", restrict("xs:integer", `<xs:minExclusive value="0"/>`), "compareInteger", "0", lower},
		{"integer maxExclusive", restrict("xs:integer", `<xs:maxExclusive value="9"/>`), "compareInteger", "9", upper},
		{"positiveInteger maxExclusive", restrict("xs:positiveInteger", `<xs:maxExclusive value="9"/>`), "compareInteger", "9", upper},
		{"decimal minExclusive", restrict("xs:decimal", `<xs:minExclusive value="0"/>`), "compareDecimal", "0", lower},
		{"decimal maxExclusive", restrict("xs:decimal", `<xs:maxExclusive value="9.50"/>`), "compareDecimal", "9.5", upper},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			src := string(fastSource(t, schema, strict.New()))
			message := fmt.Sprintf("%%q violates the %s facet, whose {value} is %s, but %s requires a value %s it", tc.form.kind, tc.value, tc.form.id, tc.form.relation)
			stage := fmt.Sprintf("\tif %s(normalized, %q) %s 0 {\n\t\treturn zero, xsderr.New(%s, xsderr.Loc{}, %q, normalized)\n\t}\n", tc.compare, tc.value, tc.form.order, tc.form.rule, message)
			if !strings.Contains(src, stage) {
				t.Errorf("xsd_fast_gen.go holds no stage\n%s\n:\n%s", stage, src)
			}
		})
	}
}

// TestEmitFastTemporalBounds pins the bound stages temporalFacets admits, the
// rows TestEmitFastNone held declined before it: each row's declaration, in
// readmeLayout under strict's backend, an atomic root over a date or time
// datatype struct, a complex type's child or attribute leaf, or a list's
// item, gets a fast file holding its function, the timeline of the value the
// Emitter's function returned, computed once, the bound variable mapping the
// {value}'s canonical form through that function, 1999-12-31T24:00:00 being
// 2000-01-01T00:00:00, and a stage per bound in {facets} order, an inherited
// one first, each charging its rule apart for an incomparable value and for
// one whose order fails the bound, each message naming the value, the facet,
// its {value} and the rule; and type-checks with xsd_gen.go. Its enumeration
// rows, the "date enumeration" row TestEmitFastNone held declined before
// them, get the members variable mapping each member's canonical form through
// that function and an enumeration stage at the facet's {facets} position,
// equal only where compareInstant answers order 0 with ok true, and an
// enumeration with no bound gets no bound rule. Its dateTimeStamp rows, the
// "dateTimeStamp bound" and "dateTimeStamp enumeration" rows TestEmitFastNone
// held declined before them, get those stages after the explicitTimezone
// stage and ahead of the narrowing to xs:dateTimeStamp's struct, and so does
// a type restating its explicitTimezone ahead of its bound. Its
// explicitTimezone rows, which TestEmitFastNone held declined before them,
// get the stage testing the timezoneOffset at the facet's {facets} position,
// a type whose only stage it is computing no timeline and holding neither
// instant nor compareInstant.
func TestEmitFastTemporalBounds(t *testing.T) {
	// untimed are the lines of the timeline a fast file whose only temporal
	// stage is an explicitTimezone stage computes and holds none of.
	untimed := []string{"\tat := instant(", "func instant(", "func compareInstant("}
	// incomparable and violated are a stage's two returns for the bound of
	// kind, rule id and relation whose canonical form is form, under the
	// rule constant rule.
	incomparable := func(rule, form, kind, id, relation string) string {
		return "\t\treturn zero, xsderr.New(" + rule + ", xsderr.Loc{}, \"%q is incomparable with " + form + ", the {value} of the " + kind + " facet, one of the two carrying a timezoneOffset and the other none, but " + id + " requires a value " + relation + " it\", normalized)"
	}
	violated := func(rule, form, kind, id, relation string) string {
		return "\t\treturn zero, xsderr.New(" + rule + ", xsderr.Loc{}, \"%q violates the " + kind + " facet, whose {value} is " + form + ", but " + id + " requires a value " + relation + " it\", normalized)"
	}
	for _, tc := range []struct {
		name, body      string
		present, absent []string
	}{
		{"date minInclusive", restrict("xs:date", `<xs:minInclusive value="2000-01-01"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {",
			"\tat := instant(&v.Year, &v.Month, &v.Day, nil, nil, nil, v.TimezoneOffset)",
			"\tswitch order, ok := compareInstant(at, boundI.at, v.TimezoneOffset != nil, boundI.zoned); {",
			"\tcase !ok:",
			incomparable("ruleMinInclusiveValid", "2000-01-01", "minInclusive", "cvc-minInclusive-valid", "greater than or equal to"),
			"\tcase order < 0:",
			violated("ruleMinInclusiveValid", "2000-01-01", "minInclusive", "cvc-minInclusive-valid", "greater than or equal to"),
			"var boundI = func() temporalValue {",
			"\tv, err := parseI([]byte(\"2000-01-01\"))",
			"\treturn temporalValue{instant(&v.Year, &v.Month, &v.Day, nil, nil, nil, v.TimezoneOffset), v.TimezoneOffset != nil}",
			"func compareInstant(v, bound *big.Rat, vZoned, boundZoned bool) (order int, ok bool) {",
		}, nil},
		{"dateTime maxExclusive", restrict("xs:dateTime", `<xs:maxExclusive value="1999-12-31T24:00:00"/>`), []string{
			"\tat := instant(&v.Year, &v.Month, &v.Day, &v.Hour, &v.Minute, &v.Second, v.TimezoneOffset)",
			incomparable("ruleMaxExclusiveValid", "2000-01-01T00:00:00", "maxExclusive", "cvc-maxExclusive-valid", "less than"),
			"\tcase order >= 0:",
			violated("ruleMaxExclusiveValid", "2000-01-01T00:00:00", "maxExclusive", "cvc-maxExclusive-valid", "less than"),
			"\tv, err := parseI([]byte(\"2000-01-01T00:00:00\"))",
		}, nil},
		{"time minExclusive and maxInclusive", restrict("xs:time", `<xs:minExclusive value="09:00:00"/><xs:maxInclusive value="17:00:00Z"/>`), []string{
			"\tat := instant(nil, nil, nil, &v.Hour, &v.Minute, &v.Second, v.TimezoneOffset)",
			"\tswitch order, ok := compareInstant(at, boundI.at, v.TimezoneOffset != nil, boundI.zoned); {",
			"\tcase order <= 0:",
			violated("ruleMinExclusiveValid", "09:00:00", "minExclusive", "cvc-minExclusive-valid", "greater than"),
			"\tswitch order, ok := compareInstant(at, boundI2.at, v.TimezoneOffset != nil, boundI2.zoned); {",
			"\tcase order > 0:",
			violated("ruleMaxInclusiveValid", "17:00:00Z", "maxInclusive", "cvc-maxInclusive-valid", "less than or equal to"),
		}, nil},
		{"child gYearMonth maxInclusive", elementOnlyDecl("", childOf(`<xs:restriction base="xs:gYearMonth"><xs:maxInclusive value="2000-02"/></xs:restriction>`), attribute), []string{
			"func decodeOI(lexical []byte) (struct {",
			"	Year           big.Int",
			"	Month          uint8",
			"	TimezoneOffset *int16",
			"}, error) {",
			"\tat := instant(&v.Year, &v.Month, nil, nil, nil, nil, v.TimezoneOffset)",
			"\tswitch order, ok := compareInstant(at, boundOI.at, v.TimezoneOffset != nil, boundOI.zoned); {",
			violated("ruleMaxInclusiveValid", "2000-02", "maxInclusive", "cvc-maxInclusive-valid", "less than or equal to"),
		}, nil},
		{"attribute gDay minInclusive", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:gDay"><xs:minInclusive value="---15"/></xs:restriction>`)), []string{
			"func decodeOK(lexical []byte) (struct {",
			"	Day            uint8",
			"	TimezoneOffset *int16",
			"}, error) {",
			"\tat := instant(nil, nil, &v.Day, nil, nil, nil, v.TimezoneOffset)",
			violated("ruleMinInclusiveValid", "---15", "minInclusive", "cvc-minInclusive-valid", "greater than or equal to"),
		}, nil},
		{"list of gYear inherited bounds", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType><xs:restriction><xs:simpleType><xs:restriction base="xs:gYear"><xs:minInclusive value="1900"/></xs:restriction></xs:simpleType><xs:maxExclusive value="2000"/></xs:restriction></xs:simpleType></xs:list></xs:simpleType></xs:element>`, []string{
			"func decodeLItem(lexical []byte) (struct {",
			"	Year           big.Int",
			"	TimezoneOffset *int16",
			"}, error) {",
			"\tat := instant(&v.Year, nil, nil, nil, nil, nil, v.TimezoneOffset)",
			"\tswitch order, ok := compareInstant(at, boundLItem.at, v.TimezoneOffset != nil, boundLItem.zoned); {",
			violated("ruleMinInclusiveValid", "1900", "minInclusive", "cvc-minInclusive-valid", "greater than or equal to"),
			"\tswitch order, ok := compareInstant(at, boundLItem2.at, v.TimezoneOffset != nil, boundLItem2.zoned); {",
			violated("ruleMaxExclusiveValid", "2000", "maxExclusive", "cvc-maxExclusive-valid", "less than"),
		}, nil},
		{"date enumeration", restrict("xs:date", `<xs:enumeration value="2000-01-01"/><xs:enumeration value="2000-01-02-00:00"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {",
			"\tat := instant(&v.Year, &v.Month, &v.Day, nil, nil, nil, v.TimezoneOffset)",
			"\tconst ruleEnumerationValid xsderr.Rule = \"cvc-enumeration-valid\"",
			"\tif !slices.ContainsFunc(membersI, func(m temporalValue) bool {",
			"\t\torder, ok := compareInstant(at, m.at, v.TimezoneOffset != nil, m.zoned)",
			"\t\treturn ok && order == 0",
			"var membersI = func() []temporalValue {",
			"\t\tv, err := parseI([]byte(form))",
			"\t\treturn temporalValue{instant(&v.Year, &v.Month, &v.Day, nil, nil, nil, v.TimezoneOffset), v.TimezoneOffset != nil}",
			"\treturn []temporalValue{member(\"2000-01-01\"), member(\"2000-01-02Z\")}",
		}, []string{"const ruleMinInclusiveValid xsderr.Rule"}},
		{"dateTimeStamp minInclusive", restrict("xs:dateTimeStamp", `<xs:minInclusive value="2000-01-01T00:00:00Z"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {",
			"\tconst ruleExplicitTimezoneValid xsderr.Rule = \"cvc-explicitTimezone-valid\"",
			"\tat := instant(&v.Year, &v.Month, &v.Day, &v.Hour, &v.Minute, &v.Second, v.TimezoneOffset)",
			"\tswitch order, ok := compareInstant(at, boundI.at, v.TimezoneOffset != nil, boundI.zoned); {",
			"\tcase order < 0:",
			violated("ruleMinInclusiveValid", "2000-01-01T00:00:00Z", "minInclusive", "cvc-minInclusive-valid", "greater than or equal to"),
			"\treturn I{Year: v.Year, Month: v.Month, Day: v.Day, Hour: v.Hour, Minute: v.Minute, Second: v.Second, TimezoneOffset: *v.TimezoneOffset}, nil",
			"var boundI = func() temporalValue {",
			"\tv, err := parseI([]byte(\"2000-01-01T00:00:00Z\"))",
		}, nil},
		{"dateTimeStamp enumeration", restrict("xs:dateTimeStamp", `<xs:enumeration value="2000-01-01T01:00:00+01:00"/>`), []string{
			"\tconst ruleExplicitTimezoneValid xsderr.Rule = \"cvc-explicitTimezone-valid\"",
			"\tat := instant(&v.Year, &v.Month, &v.Day, &v.Hour, &v.Minute, &v.Second, v.TimezoneOffset)",
			"\tif !slices.ContainsFunc(membersI, func(m temporalValue) bool {",
			"\treturn I{Year: v.Year, Month: v.Month, Day: v.Day, Hour: v.Hour, Minute: v.Minute, Second: v.Second, TimezoneOffset: *v.TimezoneOffset}, nil",
			"var membersI = func() []temporalValue {",
			"\treturn []temporalValue{member(\"2000-01-01T01:00:00+01:00\")}",
		}, []string{"const ruleMinInclusiveValid xsderr.Rule"}},
		{"dateTimeStamp explicitTimezone restated then minExclusive", restrict("xs:dateTimeStamp", `<xs:explicitTimezone value="required"/><xs:minExclusive value="2000-01-01T00:00:00Z"/>`), []string{
			"\tconst ruleExplicitTimezoneValid xsderr.Rule = \"cvc-explicitTimezone-valid\"",
			"\tat := instant(&v.Year, &v.Month, &v.Day, &v.Hour, &v.Minute, &v.Second, v.TimezoneOffset)",
			"\tcase order <= 0:",
			violated("ruleMinExclusiveValid", "2000-01-01T00:00:00Z", "minExclusive", "cvc-minExclusive-valid", "greater than"),
		}, nil},
		{"gYear minInclusive and enumeration", restrict("xs:gYear", `<xs:minInclusive value="1900"/><xs:enumeration value="1999"/>`), []string{
			"\tat := instant(&v.Year, nil, nil, nil, nil, nil, v.TimezoneOffset)",
			"\tswitch order, ok := compareInstant(at, boundI.at, v.TimezoneOffset != nil, boundI.zoned); {",
			"\tif !slices.ContainsFunc(membersI, func(m temporalValue) bool {",
			"\t\torder, ok := compareInstant(at, m.at, v.TimezoneOffset != nil, m.zoned)",
			"\t\treturn ok && order == 0",
		}, nil},
		{"date explicitTimezone required", restrict("xs:date", `<xs:explicitTimezone value="required"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {",
			"\tconst ruleExplicitTimezoneValid xsderr.Rule = \"cvc-explicitTimezone-valid\"",
			"\tif v.TimezoneOffset == nil {",
			"\t\treturn zero, xsderr.New(ruleExplicitTimezoneValid, xsderr.Loc{}, \"%q has no timezoneOffset, but cvc-explicitTimezone-valid clause 1 requires one, its type's explicitTimezone being required\", normalized)",
		}, untimed},
		{"attribute gDay explicitTimezone prohibited", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:gDay"><xs:explicitTimezone value="prohibited"/></xs:restriction>`)), []string{
			"func decodeOK(lexical []byte) (struct {",
			"\tif v.TimezoneOffset != nil {",
			"\t\treturn zero, xsderr.New(ruleExplicitTimezoneValid, xsderr.Loc{}, \"%q has a timezoneOffset, but cvc-explicitTimezone-valid clause 2 requires none, its type's explicitTimezone being prohibited\", normalized)",
		}, untimed},
		{"time minInclusive, explicitTimezone prohibited and enumeration", restrict("xs:time", `<xs:minInclusive value="09:00:00"/><xs:explicitTimezone value="prohibited"/><xs:enumeration value="10:00:00"/>`), []string{
			"\tat := instant(nil, nil, nil, &v.Hour, &v.Minute, &v.Second, v.TimezoneOffset)",
			"\tswitch order, ok := compareInstant(at, boundI.at, v.TimezoneOffset != nil, boundI.zoned); {",
			"\tif v.TimezoneOffset != nil {",
			"\tif !slices.ContainsFunc(membersI, func(m temporalValue) bool {",
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, readmeLayout+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, tc.present, tc.absent)
			rest := fast
			for _, line := range tc.present {
				i := strings.Index(rest, "\n"+line+"\n")
				if i < 0 {
					t.Errorf("%s holds no %q after the row's earlier lines", fastFileName, line)
					break
				}
				rest = rest[i+1:]
			}
			if n := strings.Count(fast, "\tat := instant("); n > 1 {
				t.Errorf("%s computes a value's timeline %d times, want once at most:\n%s", fastFileName, n, fast)
			}
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestEmitFastEnumerations pins the enumeration stage integerStagesOf,
// decimalStagesOf and stringStagesOf admit, the rows TestEmitFastNone held
// declined before it: each row's declaration, in readmeLayout under strict's
// backend, an atomic root over a sized integer, big.Int, big.Rat or string, a
// complex type's child or attribute leaf, or a list's item, gets a fast file
// holding its function and the stage comparing the normalized lexical with
// each member folded to its canonical form, 010 to 10 and 1.50 to 1.5, or, for
// a string, the string the Emitter's function returned, after that function,
// with each member as its Go string literal, " a " kept under xs:string's
// preserve; and, where the row's declaration gets an AppendN, the test that v
// equals a member beside its bound tests, and type-checks with xsd_gen.go. The
// last row's list has an enumeration of its own beside its item's, each stage
// declaring its rule constant in its own function, decodeL and decodeLItem, so
// neither name is declared twice. Its list of gYear and list of date rows, the
// rows TestEmitFastNone held declined before them, get the enumeration
// variable mapping each member's items through the item's Emitter function to
// temporalValues at package initialization, one member of no items among
// them, and the temporalValue of each of v's items computed ahead of the
// members, with instant and compareInstant rendered for a list whose item has
// no bound: the gYear row fails to type-check without them.
func TestEmitFastEnumerations(t *testing.T) {
	const rule = "\tconst ruleEnumerationValid xsderr.Rule = \"cvc-enumeration-valid\""
	for _, tc := range []struct {
		name, body string
		present    []string
	}{
		{"int enumeration", restrictInt(`<xs:enumeration value="1"/><xs:enumeration value="010"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {", rule,
			`	if compareInteger(normalized, "1") != 0 && compareInteger(normalized, "10") != 0 {`,
			"\tif v > 2147483647 || v < -2147483648 || (v != 1 && v != 10) {",
		}},
		{"child int enumeration", elementOnlyDecl("", childOf(`<xs:restriction base="xs:int"><xs:enumeration value="1"/></xs:restriction>`), attribute), []string{
			"func decodeOI(lexical []byte) (int32, error) {", rule,
			`	if compareInteger(normalized, "1") != 0 {`,
			"\t\tif s > 2147483647 || s < -2147483648 || (s != 1) {",
		}},
		{"attribute int enumeration", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:int"><xs:enumeration value="1"/></xs:restriction>`)), []string{
			"func decodeOK(lexical []byte) (int32, error) {", rule,
			`	if compareInteger(normalized, "1") != 0 {`,
			"\tif s := v.K; s != nil && (*s > 2147483647 || *s < -2147483648 || (*s != 1)) {",
		}},
		{"integer enumeration", restrict("xs:integer", `<xs:enumeration value="1"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {", rule,
			`	if compareInteger(normalized, "1") != 0 {`,
			"func compareInteger(lexical []byte, bound string) int {",
		}},
		{"decimal enumeration", restrict("xs:decimal", `<xs:enumeration value="1.50"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {", rule,
			`	if compareDecimal(normalized, "1.5") != 0 {`,
			"func compareDecimal(lexical []byte, bound string) int {",
		}},
		{"list of integer enumeration", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType><xs:restriction base="xs:integer"><xs:enumeration value="1"/></xs:restriction></xs:simpleType></xs:list></xs:simpleType></xs:element>`, []string{
			"func decodeLItem(lexical []byte) (big.Int, error) {", rule,
			`	if compareInteger(normalized, "1") != 0 {`,
		}},
		{"token enumeration", restrict("xs:token", `<xs:enumeration value="a"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {", rule,
			"\tv, err := parseI(normalized)\n\tif err != nil {\n\t\treturn zero, err\n\t}\n\t// ruleEnumerationValid is enumeration Valid (Datatypes §4.3.5.4).",
			"\tif v != \"a\" {",
		}},
		{"child string enumeration", elementOnlyDecl("", childOf(`<xs:restriction base="xs:string"><xs:enumeration value=" a "/><xs:enumeration value="b"/></xs:restriction>`), attribute), []string{
			"func decodeOI(lexical []byte) (string, error) {", rule,
			"\tif v != \" a \" && v != \"b\" {",
		}},
		{"attribute normalizedString enumeration", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:normalizedString"><xs:enumeration value="a"/></xs:restriction>`)), []string{
			"func decodeOK(lexical []byte) (string, error) {", rule,
			"\tif v != \"a\" {",
		}},
		{"list of token enumeration", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType><xs:restriction base="xs:token"><xs:enumeration value="a"/></xs:restriction></xs:simpleType></xs:list></xs:simpleType></xs:element>`, []string{
			"func decodeLItem(lexical []byte) (string, error) {", rule,
			"\tif v != \"a\" {",
		}},
		{"list of gYear enumeration", restrictList("xs:gYear", `<xs:enumeration value="2000 2001Z"/><xs:enumeration value=""/>`), []string{
			"var enumerationL = func() [][]temporalValue {",
			"\t\tv, err := parseL([]byte(form))",
			"\t\treturn temporalValue{instant(&v.Year, nil, nil, nil, nil, nil, v.TimezoneOffset), v.TimezoneOffset != nil}",
			"\t\t{item(\"2000\"), item(\"2001Z\")},",
			"\t\t{},",
			"func decodeL(lexical []byte) (L, error) {", rule,
			"\titems := make([]temporalValue, len(v))",
			"\t\titems[i] = temporalValue{instant(&v[i].Year, nil, nil, nil, nil, nil, v[i].TimezoneOffset), v[i].TimezoneOffset != nil}",
			"func compareInstant(v, bound *big.Rat, vZoned, boundZoned bool) (order int, ok bool) {",
		}},
		{"list of date enumeration", restrictList("xs:date", `<xs:enumeration value="2000-01-01-00:00"/>`), []string{
			"\t\treturn temporalValue{instant(&v.Year, &v.Month, &v.Day, nil, nil, nil, v.TimezoneOffset), v.TimezoneOffset != nil}",
			"\t\t{item(\"2000-01-01Z\")},",
			"\t\titems[i] = temporalValue{instant(&v[i].Year, &v[i].Month, &v[i].Day, nil, nil, nil, v[i].TimezoneOffset), v[i].TimezoneOffset != nil}",
		}},
		{"enumerated list of int enumeration", `<xs:element name="l"><xs:simpleType><xs:restriction><xs:simpleType><xs:list><xs:simpleType><xs:restriction base="xs:int"><xs:enumeration value="1"/><xs:enumeration value="2"/></xs:restriction></xs:simpleType></xs:list></xs:simpleType><xs:enumeration value="1 2"/></xs:restriction></xs:simpleType></xs:element>`, []string{
			"func decodeLItem(lexical []byte) (int32, error) {",
			`	if compareInteger(normalized, "1") != 0 && compareInteger(normalized, "2") != 0 {`,
			"var enumerationL = []L{",
			"\tif !slices.ContainsFunc(enumerationL, func(m L) bool { return slices.Equal(v, m) }) {",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, readmeLayout+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, tc.present, nil)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestEmitFastDigits pins the digits stages integerStagesOf and
// decimalStagesOf admit, the rows TestEmitFastNone held declined before it:
// each row's declaration, in readmeLayout under strict's backend, an atomic
// root over a sized integer, big.Int or big.Rat, a complex type's child or
// attribute leaf, or a list's item, gets a fast file holding its function,
// the stage counting the normalized lexical's total or fraction digits
// against the facet's {value}, in {facets} order beside a bound, and
// countDigits, and type-checks with xsd_gen.go. A chain of no bound and no
// enumeration renders no comparison and no bound rule.
func TestEmitFastDigits(t *testing.T) {
	total := func(limit string) string {
		return "\tif n, _ := countDigits(normalized); n > " + limit + " {\n\t\treturn zero, xsderr.New(ruleTotalDigitsValid, xsderr.Loc{}, \"%q has %d total digits, more than the totalDigits facet's {value} " + limit + ", but cvc-totalDigits-valid requires at most that many\", normalized, n)"
	}
	fraction := func(limit string) string {
		return "\tif _, n := countDigits(normalized); n > " + limit + " {\n\t\treturn zero, xsderr.New(ruleFractionDigitsValid, xsderr.Loc{}, \"%q has %d fraction digits, more than the fractionDigits facet's {value} " + limit + ", but cvc-fractionDigits-valid requires at most that many\", normalized, n)"
	}
	const count = "func countDigits(lexical []byte) (total, fraction int) {"
	uncompared := []string{"func compareDecimal(", "func compareInteger(", "const ruleMinInclusiveValid"}
	for _, tc := range []struct {
		name, body      string
		present, absent []string
	}{
		{"int totalDigits", restrictInt(`<xs:totalDigits value="3"/>`), []string{"func decodeI(lexical []byte) (I, error) {", total("3"), count}, nil},
		{"child int totalDigits", elementOnlyDecl("", childOf(`<xs:restriction base="xs:int"><xs:totalDigits value="3"/></xs:restriction>`), attribute), []string{"func decodeOI(lexical []byte) (int32, error) {", total("3"), count}, nil},
		{"integer totalDigits", restrict("xs:integer", `<xs:totalDigits value="3"/>`), []string{"func decodeI(lexical []byte) (I, error) {", total("3"), count}, uncompared},
		{"decimal totalDigits", restrict("xs:decimal", `<xs:totalDigits value="3"/>`), []string{"func decodeI(lexical []byte) (I, error) {", total("3"), count}, uncompared},
		{"decimal fractionDigits 2", restrict("xs:decimal", `<xs:fractionDigits value="2"/>`), []string{"func decodeI(lexical []byte) (I, error) {", fraction("2"), count}, uncompared},
		{"decimal fractionDigits 0", restrict("xs:decimal", `<xs:fractionDigits value="0"/>`), []string{"func decodeI(lexical []byte) (I, error) {", fraction("0"), count}, uncompared},
		{"decimal fractionDigits 2 bounded", restrict("xs:decimal", `<xs:fractionDigits value="2"/><xs:maxInclusive value="9"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {",
			fraction("2") + "\n\t}\n\tif compareDecimal(normalized, \"9\") > 0 {",
			"func compareDecimal(lexical []byte, bound string) int {", count,
		}, nil},
		{"child decimal fractionDigits 0", elementOnlyDecl("", childOf(`<xs:restriction base="xs:decimal"><xs:fractionDigits value="0"/></xs:restriction>`), attribute), []string{"func decodeOI(lexical []byte) (big.Rat, error) {", fraction("0"), count}, uncompared},
		{"attribute decimal totalDigits", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:decimal"><xs:totalDigits value="3"/></xs:restriction>`)), []string{"func decodeOK(lexical []byte) (big.Rat, error) {", total("3"), count}, uncompared},
		{"list of decimal fractionDigits 2", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType><xs:restriction base="xs:decimal"><xs:fractionDigits value="2"/></xs:restriction></xs:simpleType></xs:list></xs:simpleType></xs:element>`, []string{"func decodeLItem(lexical []byte) (big.Rat, error) {", fraction("2"), count}, uncompared},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, readmeLayout+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, tc.present, tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestEmitFastPatterns pins the pattern stages integerStagesOf and
// decimalStagesOf admit, the rows TestEmitFastNone held declined before it:
// each row's declaration, in readmeLayout under strict's backend, an atomic
// root over a sized integer, big.Int or big.Rat, a complex type's attribute
// leaf, or a list's item, gets a fast file holding its function, which
// matches the collapsed lexical against xs:integer's pattern, for an integer,
// then against the pattern variable of its own step, and only then calls the
// Emitter's function, and type-checks with xsd_gen.go. A decimal chain of no
// value stage renders no comparison and no integerPattern. An xs:string
// child and an xs:int attribute of one pattern share one pattern variable,
// named for the attribute's function, which renders first.
func TestEmitFastPatterns(t *testing.T) {
	match := func(name string) string {
		return "\tif !" + name + ".Match(normalized) {\n\t\treturn zero, xsderr.New(rulePatternValid, xsderr.Loc{}, \"%q matches no member of one of its type's pattern facets, but cvc-pattern-valid requires one to match\", normalized)\n\t}\n"
	}
	const integer = "\t\treturn zero, xsderr.New(rulePatternValid, xsderr.Loc{}, \"%q does not match xs:integer's pattern, but cvc-pattern-valid requires it to\", normalized)\n\t}\n"
	const digits = `regexp.MustCompile("(?:\\A(?:[0-9]+)\\z)")`
	for _, tc := range []struct {
		name, body      string
		present, absent []string
	}{
		{"int pattern", restrictInt(`<xs:pattern value="[0-9]+"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {",
			"// It collapses the whiteSpace of a lexical of (anonymous), matches it against\n// xs:integer's pattern and its type's other pattern facets, maps it to a I,",
			integer + match("patternI") + "\tv, err := parseI(normalized)",
			"var patternI = " + digits,
			`var integerPattern = regexp.MustCompile("\\A(?:[+\\x{2d}]?[0-9]+)\\z")`,
		}, nil},
		{"attribute int pattern", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:int"><xs:pattern value="[0-9]+"/></xs:restriction>`)), []string{
			"func decodeOK(lexical []byte) (int32, error) {",
			integer + match("patternOK") + "\tv, err := parseO(normalized)",
			"var patternOK = " + digits,
		}, nil},
		{"integer pattern", restrict("xs:integer", `<xs:pattern value="[0-9]+"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {",
			integer + match("patternI") + "\tv, err := parseI(normalized)",
			"var patternI = " + digits,
		}, nil},
		{"decimal pattern", restrict("xs:decimal", `<xs:pattern value="[0-9]+(\.[0-9]+)?"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {",
			"\tvar zero I\n" + match("patternI") + "\tv, err := parseI(normalized)\n\treturn I(v), err\n}",
		}, []string{"var integerPattern", "func compareDecimal("}},
		{"decimal pattern bounded", restrict("xs:decimal", `<xs:maxInclusive value="9"/><xs:pattern value="[0-9]+"/>`), []string{
			"func decodeI(lexical []byte) (I, error) {",
			match("patternI") + "\tv, err := parseI(normalized)\n\tif err != nil {\n\t\treturn zero, err\n\t}\n\tif compareDecimal(normalized, \"9\") > 0 {",
			"var patternI = " + digits,
		}, []string{"var integerPattern"}},
		{"list of int pattern", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType><xs:restriction base="xs:int"><xs:pattern value="[0-9]+"/></xs:restriction></xs:simpleType></xs:list></xs:simpleType></xs:element>`, []string{
			"func decodeLItem(lexical []byte) (int32, error) {",
			integer + match("patternLItem") + "\tv, err := parseL(normalized)",
			"var patternLItem = " + digits,
		}, nil},
		{"string child, int attribute", elementOnlyDecl("", childOf(`<xs:restriction base="xs:string"><xs:pattern value="[0-9]+"/></xs:restriction>`), attributeOf(`<xs:restriction base="xs:int"><xs:pattern value="[0-9]+"/></xs:restriction>`)), []string{
			integer + match("patternOK") + "\tv, err := parseO(normalized)",
			"\tvar zero string\n\tif !patternOK.Match(lexical) {",
			"var patternOK = " + digits,
		}, []string{"var patternOI"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, readmeLayout+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, tc.present, tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestDigitsOf pins digitsOf's reading of a totalDigits or fractionDigits
// facet's {value}: one decimal integer from 0 to math.MaxInt32 is the limit,
// and none, two, one past math.MaxInt32, a negative one and one that is no
// integer each decline, on the Condition of the test it fails.
func TestDigitsOf(t *testing.T) {
	for _, tc := range []struct {
		kind   xsd.FacetKind
		values []string
		want   digits
		c      fastdecline.Condition
	}{
		{xsd.FacetTotalDigits, []string{"3"}, digits{limit: 3}, 0},
		{xsd.FacetFractionDigits, []string{"0"}, digits{fraction: true}, 0},
		{xsd.FacetTotalDigits, []string{"2147483647"}, digits{limit: 2147483647}, 0},
		{xsd.FacetTotalDigits, []string{"2147483648"}, digits{}, fastdecline.DigitsUnparsed},
		{xsd.FacetFractionDigits, []string{"-1"}, digits{}, fastdecline.DigitsNegative},
		{xsd.FacetTotalDigits, []string{"0"}, digits{}, 0},
		{xsd.FacetTotalDigits, []string{"a"}, digits{}, fastdecline.DigitsUnparsed},
		{xsd.FacetTotalDigits, nil, digits{}, fastdecline.DigitsValues},
		{xsd.FacetTotalDigits, []string{"1", "2"}, digits{}, fastdecline.DigitsValues},
	} {
		got, c := digitsOf(xsd.NewFacet(tc.kind, tc.values, false))
		if got != tc.want || c != tc.c {
			t.Errorf("digitsOf(%v %q) = (%+v, %v), want (%+v, %v)", tc.kind, tc.values, got, c, tc.want, tc.c)
		}
	}
}

// TestScaleLimitOf pins scaleLimitOf's reading of a minScale or maxScale
// facet's {value}: one integer of either sign and any magnitude, a sign or
// leading zeros aside, is the limit, and none, two and one that is no integer
// each decline, on the Condition of the test it fails.
func TestScaleLimitOf(t *testing.T) {
	for _, tc := range []struct {
		kind   xsd.FacetKind
		values []string
		want   scaleLimit
		c      fastdecline.Condition
	}{
		{xsd.FacetMinScale, []string{"+02"}, scaleLimit{limit: "2"}, 0},
		{xsd.FacetMaxScale, []string{"-18446744073709551616"}, scaleLimit{upper: true, limit: "-18446744073709551616"}, 0},
		{xsd.FacetMaxScale, []string{"a"}, scaleLimit{}, fastdecline.ScaleUnparsed},
		{xsd.FacetMinScale, nil, scaleLimit{}, fastdecline.ScaleValues},
		{xsd.FacetMinScale, []string{"1", "2"}, scaleLimit{}, fastdecline.ScaleValues},
	} {
		got, c := scaleLimitOf(xsd.NewFacet(tc.kind, tc.values, false))
		if got != tc.want || c != tc.c {
			t.Errorf("scaleLimitOf(%v %q) = (%+v, %v), want (%+v, %v)", tc.kind, tc.values, got, c, tc.want, tc.c)
		}
	}
}

// TestEmitFastEnumerationEmpty pins the enumeration stage of an atomic type's
// enumeration facet of no members, which xsd.NewEnumerationFacet builds, so the
// schema is built through the constructors: a restriction of xs:int by one, under
// which codec.Decode charges cvc-enumeration-valid on every value, gets a fast
// file holding the stage no value passes, and AppendL, its element l having the
// namespace name urn:t, whose test no value passes, and type-checks with
// xsd_gen.go.
func TestEmitFastEnumerationEmpty(t *testing.T) {
	schema := constructed(t, xsd.QName{Space: "urn:t", Local: "l"}, "int", func(integer *xsd.SimpleType) *xsd.SimpleType { return integer }, xsd.NewEnumerationFacet(nil))
	for _, lexical := range []string{"0", "1", "-5"} {
		_, err := codec.Decode[int32](schema, strict.New(), []byte(`<l xmlns="urn:t">`+lexical+"</l>"))
		if err == nil || !strings.Contains(err.Error(), "[cvc-enumeration-valid]") {
			t.Errorf("codec.Decode on %s: %v, want cvc-enumeration-valid charged", lexical, err)
		}
	}
	dir := filepath.Join(moduleTempDir(t), "p")
	src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
	fast := read(t, filepath.Join(dir, fastFileName))
	assertLines(t, fastFileName, fast, []string{"func decodeL(lexical []byte) (L, error) {", "\tif true {", "\tif v > 2147483647 || v < -2147483648 || (true) {"}, nil)
	checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
}

// TestEmitFastQNameEnumerationEmpty pins qnameStages with no member: an
// xs:QName restriction whose enumeration xsd.NewEnumerationFacet built with
// none gets a fast function whose stage fails every value, as codec's runtime
// path charges cvc-enumeration-valid on each.
func TestEmitFastQNameEnumerationEmpty(t *testing.T) {
	schema := constructed(t, xsd.QName{Local: "l"}, "QName", func(st *xsd.SimpleType) *xsd.SimpleType { return st }, xsd.NewEnumerationFacet(nil))
	if _, err := codec.Decode[struct{ Space, Local string }](schema, strict.New(), []byte("<l>a</l>")); err == nil || !strings.Contains(err.Error(), "[cvc-enumeration-valid]") {
		t.Errorf(`codec.Decode on "<l>a</l>": %v, want cvc-enumeration-valid charged`, err)
	}
	dir := filepath.Join(moduleTempDir(t), "p")
	src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
	fast := read(t, filepath.Join(dir, fastFileName))
	assertLines(t, fastFileName, fast, []string{"func decodeL(lexical []byte, lookup func(prefix string) (space string, ok bool)) (L, error) {", "\tif true {"}, nil)
	checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
}

// TestFoldMembersDeclaringMapping pins foldMembers' widest-space rule: the
// enumeration t inherits from u is folded by u's governing mapping, strict's
// xs:decimal, never by t's own, which plusBackend maps, and its member 010
// folds to 10; u's own enumeration, read from u, which plusBackend maps,
// folds to no canonical integer, answering NotCanonicalInteger.
func TestFoldMembersDeclaringMapping(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:simpleType name="u"><xs:restriction base="xs:int"><xs:enumeration value="010"/><xs:enumeration value="-3"/></xs:restriction></xs:simpleType><xs:simpleType name="t"><xs:restriction base="u"><xs:maxInclusive value="10"/></xs:restriction></xs:simpleType></xs:schema>`)
	for _, tc := range []struct {
		declaring, mapped string
		want              []string
		c                 fastdecline.Condition
	}{
		{"t", "t", []string{"10", "-3"}, 0},
		{"u", "u", nil, fastdecline.NotCanonicalInteger},
	} {
		td, _ := schema.Type(xsd.QName{Local: tc.declaring})
		st, isSimple := td.(*xsd.SimpleType)
		if !isSimple {
			t.Fatalf("the schema holds no simple type %s", tc.declaring)
		}
		eff, err := st.EffectiveFacets(schema)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(eff, func(ef xsd.EffectiveFacet) bool { return ef.Facet().Kind() == xsd.FacetEnumeration })
		b := value.Override(strict.New(), plusBackend{name: xsd.QName{Local: tc.mapped}})
		if members, c, err := foldMembers(schema, b, st, eff[i], canonicalMember(canonicalIntegerForm)); c != tc.c || err != nil || !slices.Equal(members, tc.want) {
			t.Errorf("foldMembers(%s's enumeration) = (%q, %v, %v), want (%q, %v, nil)", tc.declaring, members, c, err, tc.want, tc.c)
		}
	}
}

// TestFastTarget pins fastTarget over every goshape.Atomic value, 0 to 255:
// it admits exactly the sixteen of scalars, string, bool, big.Rat, big.Int,
// the eight sized integers, hexBinary's and base64Binary's []byte and
// float's float32 and double's float64, each with the Go type Scalar gives
// it, and the fourteen of datatypes, the three duration and the date and time
// datatype structs and QName's, each with the unnamed struct Struct gives
// it, and dateTimeStamp's, with dateTime's, and precisionDecimal's, with
// goshape.PrecisionDecimalTarget's, and strict's Emitter of its datatype
// emits a function for that struct, by EmitScoped for QName's and by Emit for
// every other; and it declines every other value, each one no constant names.
// datatypeOf maps the struct Struct gives each value, and
// PrecisionDecimalTarget's, back to that value's own datatype, and answers
// false for each value's Scalar: omitting AtomicDateTimeStamp or AtomicQName
// from the Atomics it searches fails the former for that one.
func TestFastTarget(t *testing.T) {
	scalars := []goshape.Atomic{
		goshape.AtomicString, goshape.AtomicBool, goshape.AtomicBigRat, goshape.AtomicBigInt,
		goshape.AtomicInt8, goshape.AtomicInt16, goshape.AtomicInt32, goshape.AtomicInt64,
		goshape.AtomicUint8, goshape.AtomicUint16, goshape.AtomicUint32, goshape.AtomicUint64,
		goshape.AtomicHexBinary, goshape.AtomicBase64Binary, goshape.AtomicFloat32, goshape.AtomicFloat64,
	}
	datatypes := []goshape.Atomic{
		goshape.AtomicDuration, goshape.AtomicDayTimeDuration, goshape.AtomicYearMonthDuration, goshape.AtomicDateTime, goshape.AtomicTime, goshape.AtomicDate, goshape.AtomicGYearMonth,
		goshape.AtomicGYear, goshape.AtomicGMonthDay, goshape.AtomicGDay, goshape.AtomicGMonth, goshape.AtomicDateTimeStamp, goshape.AtomicQName,
		goshape.AtomicPrecisionDecimal,
	}
	count := 0
	for i := range 256 {
		a := goshape.Atomic(i)
		target, c := fastTarget(a)
		ok := c == 0
		want, wanted := a.Scalar()
		if slices.Contains(datatypes, a) {
			want, wanted = a.Struct()
		}
		if a == goshape.AtomicDateTimeStamp {
			want, wanted = goshape.AtomicDateTime.Struct()
		}
		if a == goshape.AtomicPrecisionDecimal {
			want, wanted = goshape.PrecisionDecimalTarget(), true
		}
		if !slices.Contains(scalars, a) && !slices.Contains(datatypes, a) {
			wanted = false
		}
		if ok != wanted || ok && target != want {
			t.Errorf("fastTarget(%d) = (%v, %v), want ok %v and %v", i, target, ok, wanted, want)
		}
		if ok {
			count++
		}
		name, isStruct := a.Datatype()
		s, has := a.Struct()
		if a == goshape.AtomicPrecisionDecimal {
			s, has = goshape.PrecisionDecimalTarget(), true
		}
		if has {
			if got, found := datatypeOf(s); !found || got != name {
				t.Errorf("datatypeOf(the struct of %v) = (%v, %v), want (%[1]v, true)", name, got, found)
			}
		}
		if s, has := a.Scalar(); has {
			if got, found := datatypeOf(s); found {
				t.Errorf("datatypeOf(%v) = (%v, true), want false", s, got)
			}
		}
		if !ok || !isStruct {
			continue
		}
		m, _ := strict.New().Mapping(name)
		if m.Emitter == nil {
			t.Errorf("strict's Mapping of %v carries no Emitter", name)
			continue
		}
		emit := m.Emitter.Emit
		if scoped, isScoped := m.Emitter.(value.ScopedEmitter); isScoped && a == goshape.AtomicQName {
			emit = scoped.EmitScoped
		}
		if _, _, emits := emit(target); !emits {
			t.Errorf("strict's Emitter of %v emits no function for %v", name, target)
		}
	}
	if count != len(scalars)+len(datatypes) {
		t.Errorf("fastTarget admits %d Atomic values, want %d", count, len(scalars)+len(datatypes))
	}
}

// TestFieldType pins fieldType's three answers for the leafStages of an
// atomic type, on an emitter that claimed a name for xs:date's and
// xs:dateTimeStamp's datatype structs and for PrecisionDecimal alone, the last
// outside datatypes: the claimed name, read for a stamp chain by its result,
// not by its leaf's target, xs:dateTime's struct; goSource's spelling of a
// type that is no datatype struct; and an error naming the type and the
// datatype where the walk claimed no name, for which returning "" and no error
// fails the year row, and on an emitter that claimed nothing the xs:date and
// the xs:precisionDecimal one.
func TestFieldType(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:simpleType name="year"><xs:restriction base="xs:gYear"/></xs:simpleType></xs:schema>`)
	builtin := func(local string) xsd.QName { return xsd.QName{Space: xsd.XMLSchemaNS, Local: local} }
	claiming := &emitter{schema: schema, datatypes: map[xsd.QName]string{builtin("date"): "Date2", builtin("dateTimeStamp"): "Stamp"}, precisionDecimal: precisionDecimalNames{wrapper: "PrecisionDecimal2"}}
	for _, tc := range []struct {
		name      string
		typ       xsd.QName
		e         *emitter
		want, err string
	}{
		{"claimed", builtin("date"), claiming, "Date2", ""},
		{"claimed stamp", builtin("dateTimeStamp"), claiming, "Stamp", ""},
		{"claimed precisionDecimal", builtin("precisionDecimal"), claiming, "PrecisionDecimal2", ""},
		{"no datatype struct", builtin("base64Binary"), claiming, "[]byte", ""},
		{"unclaimed", xsd.QName{Local: "year"}, claiming, "", "simple type year at s.xsd:1:56: the walk claimed no name for the datatype struct of xs:gYear"},
		{"nothing claimed", builtin("date"), &emitter{schema: schema}, "", "simple type xs:date at ?: the walk claimed no name for the datatype struct of xs:date"},
		{"precisionDecimal unclaimed", builtin("precisionDecimal"), &emitter{schema: schema}, "", "simple type xs:precisionDecimal at ?: the walk claimed no name for the datatype struct of xs:precisionDecimal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			td, _ := schema.Type(tc.typ)
			st, isSimple := td.(*xsd.SimpleType)
			if !isSimple {
				t.Fatalf("the schema holds no simple type %v", tc.typ)
			}
			ls, c, err := tc.e.atomicLeaf(st, strict.New())
			if err != nil || c != 0 {
				t.Fatalf("atomicLeaf(%v) = (_, %v, %v), want it admitted", tc.typ, c, err)
			}
			got, err := tc.e.fieldType(ls)
			message := ""
			if err != nil {
				message = err.Error()
			}
			if got != tc.want || message != tc.err {
				t.Errorf("fieldType = (%q, %q), want (%q, %q)", got, message, tc.want, tc.err)
			}
		})
	}
}

// TestFacetStagesSizedBounds is the regression row of the bound rule the
// package doc's "# The Emitter seam" states for a sized integer: xs:integer,
// which has no bound, gets integer stages of no bound stage under
// AtomicBigInt and none under AtomicInt64, and neither does its restriction
// by a minExclusive and a maxExclusive, which count toward no sized integer's
// minInclusive and maxInclusive: each declines on IntegerNoMinInclusive.
func TestFacetStagesSizedBounds(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:simpleType name="t"><xs:restriction base="xs:integer"><xs:minExclusive value="-1"/><xs:maxExclusive value="10"/></xs:restriction></xs:simpleType></xs:schema>`)
	td, _ := schema.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: "integer"})
	st, isSimple := td.(*xsd.SimpleType)
	if !isSimple {
		t.Fatal("the schema holds no xs:integer")
	}
	td, _ = schema.Type(xsd.QName{Local: "t"})
	exclusive, isSimple := td.(*xsd.SimpleType)
	if !isSimple {
		t.Fatal("the schema holds no t")
	}
	if stage, _, c, err := facetStages(schema, strict.New(), exclusive, goshape.AtomicInt64); c != fastdecline.IntegerNoMinInclusive || err != nil {
		t.Errorf("facetStages(t, AtomicInt64) = (%+v, %v, %v), want IntegerNoMinInclusive", stage, c, err)
	}
	stage, patterns, c, err := facetStages(schema, strict.New(), st, goshape.AtomicBigInt)
	if s, isInteger := stage.(integerStages); c != 0 || err != nil || !isInteger || len(s.stages) != 0 || len(patterns) != 0 {
		t.Errorf("facetStages(xs:integer, AtomicBigInt) = (%+v, %v, %v, %v), want integer stages of no bound, no patterns, the zero Condition", stage, patterns, c, err)
	}
	if stage, _, c, err := facetStages(schema, strict.New(), st, goshape.AtomicInt64); c != fastdecline.IntegerNoMinInclusive || err != nil {
		t.Errorf("facetStages(xs:integer, AtomicInt64) = (%+v, %v, %v), want IntegerNoMinInclusive", stage, c, err)
	}
}

// TestEmitFastFoldsBounds pins foldBound's folding: a bound's {value} reaches
// the fast file as its canonical integer, its whiteSpace collapsed and parsed
// by xs:decimal's Mapping.
func TestEmitFastFoldsBounds(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+restrictInt(`<xs:minInclusive value="-0"/><xs:maxInclusive value=" +0100 "/>`)+`</xs:schema>`)
	src := fastSource(t, schema, strict.New())
	for _, want := range []string{`compareInteger(normalized, "0") < 0`, `compareInteger(normalized, "100") > 0`} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("xsd_fast_gen.go holds no %s:\n%s", want, src)
		}
	}
}

// plusBackend is a value.Backend mapping name alone, with strict's xs:decimal
// Mapping but for a Canonical writing a + before strict's canonical form,
// which neither canonicalInteger nor canonicalDecimal matches, or, where
// nilCanonical, a nil Canonical, and no Emitter, which value.Mapping.Emitter
// binds to the Canonical replaced.
type plusBackend struct {
	name         xsd.QName
	nilCanonical bool
}

func (b plusBackend) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if typ != b.name {
		return value.Mapping{}, false
	}
	m, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"})
	m.Emitter = nil
	if b.nilCanonical {
		m.Canonical = nil
		return m, true
	}
	canonical := m.Canonical
	m.Canonical = func(v value.Value) (string, error) {
		s, err := canonical(v)
		return "+" + s, err
	}
	return m, true
}

// TestFoldBoundDeclaringMapping pins foldBound's widest-space rule: a bound t
// inherits from xs:short is folded by xs:short's governing mapping,
// xs:decimal's, never by t's own, which plusBackend maps; t's own bound,
// which t's mapping folds to no canonical integer, answers NotCanonicalInteger,
// and BoundNoCanonical where that mapping has no Canonical.
func TestFoldBoundDeclaringMapping(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:simpleType name="t"><xs:restriction base="xs:short"><xs:maxInclusive value="100"/></xs:restriction></xs:simpleType></xs:schema>`)
	td, _ := schema.Type(xsd.QName{Local: "t"})
	st, isSimple := td.(*xsd.SimpleType)
	if !isSimple {
		t.Fatal("the schema holds no simple type t")
	}
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		t.Fatal(err)
	}
	b := value.Override(strict.New(), plusBackend{name: xsd.QName{Local: "t"}})
	i := slices.IndexFunc(eff, func(ef xsd.EffectiveFacet) bool { return ef.Facet().Kind() == xsd.FacetMinInclusive })
	if canonical, c, err := foldBound(schema, b, st, eff[i], canonicalIntegerForm); canonical != "-32768" || c != 0 || err != nil {
		t.Errorf("foldBound(xs:short's minInclusive) = (%q, %v, %v), want (\"-32768\", the zero Condition, nil)", canonical, c, err)
	}
	i = slices.IndexFunc(eff, func(ef xsd.EffectiveFacet) bool { return ef.Facet().Kind() == xsd.FacetMaxInclusive })
	for _, tc := range []struct {
		b    value.Backend
		want fastdecline.Condition
	}{
		{b, fastdecline.NotCanonicalInteger},
		{value.Override(strict.New(), plusBackend{xsd.QName{Local: "t"}, true}), fastdecline.BoundNoCanonical},
	} {
		if canonical, c, err := foldBound(schema, tc.b, st, eff[i], canonicalIntegerForm); c != tc.want || err != nil {
			t.Errorf("foldBound(t's maxInclusive) = (%q, %v, %v), want %v and no error", canonical, c, err, tc.want)
		}
	}
}

// TestFoldBoundDecimal pins foldBound's canonicalDecimal test: d's
// maxInclusive 1.50, folded by strict's xs:decimal Mapping, is the canonical
// decimal 1.5, and folded by d's own mapping, which plusBackend renders
// "+1.5", answers NotCanonicalDecimal.
func TestFoldBoundDecimal(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:simpleType name="d"><xs:restriction base="xs:decimal"><xs:maxInclusive value="1.50"/></xs:restriction></xs:simpleType></xs:schema>`)
	td, _ := schema.Type(xsd.QName{Local: "d"})
	st, isSimple := td.(*xsd.SimpleType)
	if !isSimple {
		t.Fatal("the schema holds no simple type d")
	}
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(eff, func(ef xsd.EffectiveFacet) bool { return ef.Facet().Kind() == xsd.FacetMaxInclusive })
	if canonical, c, err := foldBound(schema, strict.New(), st, eff[i], canonicalDecimalForm); canonical != "1.5" || c != 0 || err != nil {
		t.Errorf("foldBound(d's maxInclusive) = (%q, %v, %v), want (\"1.5\", the zero Condition, nil)", canonical, c, err)
	}
	b := value.Override(strict.New(), plusBackend{name: xsd.QName{Local: "d"}})
	if canonical, c, err := foldBound(schema, b, st, eff[i], canonicalDecimalForm); canonical != "+1.5" || c != fastdecline.NotCanonicalDecimal || err != nil {
		t.Errorf("foldBound(d's maxInclusive) under plusBackend = (%q, %v, %v), want (\"+1.5\", NotCanonicalDecimal, nil)", canonical, c, err)
	}
}

// TestCanonicalDecimal holds canonicalDecimal to strict's xs:decimal
// Canonical: each canonical form Canonical renders for decimalLexicals
// matches it, and none of nonCanonical, each a lexical of a decimal value
// spelled other than canonically, does.
func TestCanonicalDecimal(t *testing.T) {
	m, ok := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"})
	if !ok {
		t.Fatal("strict maps no xs:decimal")
	}
	decimalLexicals := []string{"0", "-0", "+0", "0.0", "-.0", "007", "-10", "1.5", "1.50", "+01.5000", "-1.5", "-01.50", ".5", "5.", "0.5000001", "-0.0000001", "10.20", "100", "-99999999999999999999.000100"}
	for _, lexical := range decimalLexicals {
		v, err := m.Parse(lexical, nil)
		if err != nil {
			t.Fatal(err)
		}
		form, err := m.Canonical(v)
		if err != nil {
			t.Fatal(err)
		}
		if !canonicalDecimal.MatchString(form) {
			t.Errorf("%q: Canonical renders %q, which canonicalDecimal does not match", lexical, form)
		}
	}
	for _, lexical := range []string{"+1.5", "1.50", "01.5", ".5", "5.", "-0", "0.0", "1.0", "+0", "00", "-.5", "1e3"} {
		if canonicalDecimal.MatchString(lexical) {
			t.Errorf("canonicalDecimal matches %q", lexical)
		}
	}
}

// TestEmitFastEntryCollision pins the entry's collision rule: b's DecodeB
// would redeclare the type DecodeB, so the fast file holds decodeB and no
// DecodeB, and the package type-checks.
func TestEmitFastEntryCollision(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="b" type="xs:boolean"/><xs:element name="DecodeB" type="xs:string"/></xs:schema>`)
	dir := filepath.Join(moduleTempDir(t), "p")
	src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
	fast := read(t, filepath.Join(dir, fastFileName))
	assertLines(t, "xsd_gen.go", src, []string{"type DecodeB string"}, nil)
	assertLines(t, fastFileName, fast, []string{"func decodeB(lexical []byte) (B, error) {"}, []string{"func DecodeB("})
	checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
}

// TestEmitFastImportNames pins the import name rule over the fast file's
// names: z imports p.xsd from a target whose Package is a name z's fast file
// declares, the entry DecodeB or the helper rootContent, so it imports that
// package under the name with the suffix 2, and z's files type-check together
// with that package. z also aliases Pe, and its fast file holds the entry
// DecodeB of its own b.
func TestEmitFastImportNames(t *testing.T) {
	docs := []schemaDoc{
		{location: "p.xsd", body: `<xs:element name="pe" type="xs:string"/>`},
		{location: "z.xsd", body: `<xs:include schemaLocation="p.xsd"/><xs:element name="b" type="xs:boolean"/>`},
	}
	for _, pkg := range []string{"DecodeB", "rootContent"} {
		t.Run(pkg, func(t *testing.T) {
			root := moduleTempDir(t)
			targets := []Target{
				{Schema: parseDocs(t, "p.xsd", docs), Dir: filepath.Join(root, "one"), Package: pkg},
				{Schema: parseDocs(t, "z.xsd", docs), Dir: filepath.Join(root, "z"), Package: "z", Backend: strict.New()},
			}
			srcs := generateAll(t, targets)
			fast := read(t, filepath.Join(targets[1].Dir, fastFileName))
			assertLines(t, "z's file", srcs[1], []string{
				`import ` + pkg + `2 "example.com/m/one"`,
				"type Pe = " + pkg + "2.Pe",
			}, nil)
			assertLines(t, "z's fast file", fast, []string{"func DecodeB(data []byte) (B, error) {"}, nil)
			checkPackages(t, []string{"example.com/m/one", "example.com/m/z"}, [][]string{{srcs[0]}, {srcs[1], fast}})
		})
	}
}

// TestEmitFastAliasedEntry pins the fast file of a target importing a
// document: c imports shared.xsd from a, aliasing B = a.B and E = a.E, and its
// fast file still declares DecodeB and decodeB over the alias, and DecodeE of
// e, of empty content with no {attribute wildcard}, whose DecodeN only an
// {attribute wildcard} withholds, beside DecodeY of its own y. c's DecodeG of
// shared.xsd's g and DecodeO of its own o, each a ref to the head h of
// shared.xsd's substitution group, store the branch structs c aliases. a's and
// c's files type-check together.
func TestEmitFastAliasedEntry(t *testing.T) {
	const refH = `<xs:sequence><xs:element ref="s:h" xmlns:s="urn:s"/></xs:sequence>`
	docs := []schemaDoc{
		{location: "shared.xsd", targetNamespace: "urn:s", body: `<xs:element name="b" type="xs:boolean"/><xs:element name="e"><xs:complexType/></xs:element><xs:element name="h" type="xs:int"/><xs:element name="m" type="xs:int" substitutionGroup="s:h" xmlns:s="urn:s"/><xs:element name="g"><xs:complexType>` + refH + `</xs:complexType></xs:element>`},
		{location: "a.xsd", body: `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/><xs:element name="x" type="xs:string"/>`},
		{location: "c.xsd", body: `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/><xs:element name="y" type="xs:int"/><xs:element name="o"><xs:complexType>` + refH + `</xs:complexType></xs:element>`},
	}
	root := moduleTempDir(t)
	targets := []Target{
		{Schema: parseDocs(t, "a.xsd", docs), Dir: filepath.Join(root, "a"), Package: "a", Backend: strict.New()},
		{Schema: parseDocs(t, "c.xsd", docs), Dir: filepath.Join(root, "c"), Package: "c", Backend: strict.New()},
	}
	srcs := generateAll(t, targets)
	fast := []string{read(t, filepath.Join(targets[0].Dir, fastFileName)), read(t, filepath.Join(targets[1].Dir, fastFileName))}
	assertLines(t, "c's file", srcs[1], []string{"type B = a.B", "type E = a.E", "type HSubstitutionGroupM = a.HSubstitutionGroupM"}, nil)
	assertLines(t, "c's fast file", fast[1], []string{
		"func DecodeB(data []byte) (B, error) {",
		"func decodeB(lexical []byte) (B, error) {",
		"func DecodeE(data []byte) (E, error) {",
		"func DecodeG(data []byte) (G, error) {",
		"func DecodeY(data []byte) (Y, error) {",
		"func DecodeO(data []byte) (O, error) {",
	}, nil)
	checkPackages(t, []string{"example.com/m/a", "example.com/m/c"}, [][]string{{srcs[0], fast[0]}, {srcs[1], fast[1]}})
}

// undecidedMatch is the function of a complexMatch, N n, of a content that fills
// a type its package imports.
func undecidedMatch(n string) string {
	return "func match" + n + "(r nodeReader, n *xmltree.StartElement, parent idElement) bool {\n\treturn false\n}\n"
}

// TestEmitFastAliasedNillable pins the package doc's "# The Emitter seam"
// withholding of a DecodeN that fills an imported type with a Nillable, which
// the earlier target's package alone declares for it: b takes shared.xsd's n, a
// nillable root, T, whose child c is nillable, and w, a sequence of T, from a,
// and holds no DecodeN of n or w, or of its own o, a child of T, r, a ref to w,
// and l, a choice of a child of T. It holds DecodeM of its own nillable m, of
// type T, whose fields its own M declares again, DecodeK, whose child is
// nillable over the imported n, by its own Nillable, and DecodeAny and
// decodeN, whose strict wildcard matches n and holds it raw, and matches w by a
// function deciding no child. Both packages type-check together, which each
// DecodeN withheld fails where b holds it.
func TestEmitFastAliasedNillable(t *testing.T) {
	const include = `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/>`
	of := func(name, content string) string {
		return `<xs:element name="` + name + `" xmlns:s="urn:s"><xs:complexType>` + content + `</xs:complexType></xs:element>`
	}
	srcs, fast := generateShared(t, []schemaDoc{
		{location: "shared.xsd", targetNamespace: "urn:s", body: `<xs:element name="n" type="xs:int" nillable="true"/>` +
			`<xs:complexType name="T"><xs:sequence><xs:element name="c" type="xs:int" nillable="true"/></xs:sequence></xs:complexType>` +
			of("w", `<xs:sequence><xs:element name="t" type="s:T"/></xs:sequence>`)},
		{location: "a.xsd", body: include},
		{location: "b.xsd", body: include +
			of("o", `<xs:sequence><xs:element name="t" type="s:T"/></xs:sequence>`) +
			of("r", `<xs:sequence><xs:element ref="s:w"/></xs:sequence>`) +
			of("l", `<xs:choice><xs:element name="t" type="s:T"/><xs:element name="u" type="xs:int"/></xs:choice>`) +
			`<xs:element name="m" type="s:T" nillable="true" xmlns:s="urn:s"/>` +
			of("k", `<xs:sequence><xs:element ref="s:n"/></xs:sequence>`) +
			of("any", `<xs:sequence>`+strictAny+`</xs:sequence>`)},
	}, []string{"a.xsd", "b.xsd"})
	assertLines(t, "a's fast file", fast[0], []string{
		"func DecodeN(data []byte) (Nillable[N, struct{}], error) {",
		"func DecodeW(data []byte) (W, error) {",
	}, nil)
	assertLines(t, "b's file", srcs[1], []string{"type N = a.N", "type T = a.T", "type W = a.W", "type Nillable[T, A any] interface {"}, nil)
	assertLines(t, "b's fast file", fast[1], []string{
		"func DecodeM(data []byte) (Nillable[M, struct{}], error) {",
		"func DecodeK(data []byte) (K, error) {",
		"func DecodeAny(data []byte) (Any, error) {",
		"func decodeN(lexical []byte) (N, error) {",
		// Any's match of the imported w, whose content fills T with a Nillable.
		undecidedMatch("W"),
	}, []string{"func DecodeN(", "func DecodeW(", "func DecodeO(", "func DecodeR(", "func DecodeL("})
}

// TestEmitFastAliasedMixed pins the package doc's "# The Emitter seam" withholding
// of a DecodeN that fills an imported type with a MixedChild, which each package
// declares for itself: b takes shared.xsd's m and its types from a, each of mixed
// content, T a sequence, H a held one, C a choice and F a flattened sequence, and
// holds no DecodeN of m, nor of mc, mf and ms, whose own contents are a choice, a
// flattened sequence and a sequence holding a choice, nor of its own ot, oh, oc and
// of, a child of each, or of its own nil, whose nillable child is of T. It holds
// DecodeOwn, of its own mixed content over the imported element-only P, by its own
// MixedChild, and DecodeWild, whose strict wildcard matches each of these and
// decides no child naming one of mixed content of an imported type. Both packages
// type-check together, which each DecodeN withheld fails where b holds it.
func TestEmitFastAliasedMixed(t *testing.T) {
	const include = `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/>`
	const a = `<xs:element name="a" type="xs:int"/>`
	mixed := func(name, content string) string {
		return `<xs:complexType name="` + name + `" mixed="true">` + content + `</xs:complexType>`
	}
	of := func(name, attrs, child string) string {
		return `<xs:element name="` + name + `" xmlns:s="urn:s"><xs:complexType` + attrs + `><xs:sequence><xs:element name="x" ` + child + `/></xs:sequence></xs:complexType></xs:element>`
	}
	types := of("w", "", `type="s:T"`) + of("wh", "", `type="s:H"`) + of("wc", "", `type="s:C"`) + of("wf", "", `type="s:F"`) + of("wp", "", `type="s:P"`)
	root := func(name, content string) string {
		return `<xs:element name="` + name + `"><xs:complexType mixed="true">` + content + `</xs:complexType></xs:element>`
	}
	const b = `<xs:element name="b" type="xs:int"/>`
	const flat = `<xs:sequence maxOccurs="2"><xs:element name="a" type="xs:int" maxOccurs="2"/></xs:sequence>`
	srcs, fast := generateShared(t, []schemaDoc{
		{location: "shared.xsd", targetNamespace: "urn:s", body: root("m", `<xs:sequence>`+a+`</xs:sequence>`) +
			root("mc", `<xs:choice>`+a+b+`</xs:choice>`) + root("mf", flat) +
			root("ms", `<xs:sequence><xs:choice>`+a+b+`</xs:choice></xs:sequence>`) +
			mixed("T", `<xs:sequence>`+a+`</xs:sequence>`) +
			mixed("H", `<xs:sequence minOccurs="0">`+a+`</xs:sequence>`) +
			mixed("C", `<xs:choice>`+a+b+`</xs:choice>`) +
			mixed("F", flat) +
			`<xs:complexType name="P"><xs:sequence>` + a + `</xs:sequence></xs:complexType>` + types},
		{location: "a.xsd", body: include},
		{location: "b.xsd", body: include +
			of("ot", "", `type="s:T"`) + of("oh", "", `type="s:H"`) + of("oc", "", `type="s:C"`) + of("of", "", `type="s:F"`) +
			`<xs:element name="wild"><xs:complexType><xs:sequence>` + strictAny + `</xs:sequence></xs:complexType></xs:element>` +
			of("nil", "", `type="s:T" nillable="true"`) + of("own", ` mixed="true"`, `type="s:P"`)},
	}, []string{"a.xsd", "b.xsd"})
	assertLines(t, "a's fast file", fast[0], []string{"func DecodeM(data []byte) (M, error) {", "func DecodeWf(data []byte) (Wf, error) {"}, nil)
	assertLines(t, "b's file", srcs[1], []string{"type M = a.M", "type T = a.T", "type H = a.H", "type C = a.C", "type F = a.F", "type P = a.P", "type MixedChild[T any] struct {"}, nil)
	assertLines(t, "b's fast file", fast[1], []string{"func DecodeOwn(data []byte) (Own, error) {", "func DecodeWp(data []byte) (Wp, error) {", "func DecodeWild(data []byte) (Wild, error) {",
		undecidedMatch("M"), undecidedMatch("Mc"), undecidedMatch("Mf"), undecidedMatch("Ms"), undecidedMatch("W"), undecidedMatch("Ot"), "\t_, ok := decodeWp(r, n)", "\t_, ok := decodeOwn(r, n)"},
		[]string{"func DecodeM(", "func DecodeMc(", "func DecodeMf(", "func DecodeMs(", "func DecodeOt(", "func DecodeOh(", "func DecodeOc(", "func DecodeOf(", "func DecodeNil(", "func DecodeW(", "func decodeM(", "func decodeW("})
}

// TestEmitFastMixedHelpers pins which helpers a file holds by the content its
// decode functions read: a mixed one's reads by runReader, tests no character
// data and stores a pointer to MixedChild, so holds neither whiteSpaceOnly nor
// pointTo; an element-only one's the reverse; and each content's nested in the
// other both readers' helpers, the nested function asking of its own.
func TestEmitFastMixedHelpers(t *testing.T) {
	const day, runs, spaces, points = `<xs:element name="d" type="xs:date" minOccurs="0"/>`, "type runReader struct {", "func whiteSpaceOnly(data string) bool {", "func pointTo[T any](p **T, s T) {"
	mixed := func(is bool, content string) string {
		return fmt.Sprintf(`<xs:complexType mixed="%t"><xs:sequence>%s</xs:sequence></xs:complexType>`, is, content)
	}
	for _, tc := range []struct {
		name, body      string
		present, absent []string
	}{
		{"mixed", mixed(true, day), []string{runs}, []string{spaces, points}},
		{"element-only", mixed(false, day), []string{spaces, points}, []string{runs}},
		{"element-only in mixed", mixed(true, `<xs:element name="n">`+mixed(false, day)+`</xs:element>`), []string{runs, spaces, points}, nil},
		{"mixed in element-only", mixed(false, `<xs:element name="n">`+mixed(true, day)+`</xs:element>`), []string{runs, spaces}, []string{points}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="o">`+tc.body+`</xs:element></xs:schema>`)
			assertLines(t, fastFileName, string(fastSource(t, schema, strict.New())), tc.present, tc.absent)
		})
	}
}

// TestEmitFastNillableHolders pins that what a nillable child's Content holds
// withholds the DecodeN of its own v as a plain child's does, the package doc's
// "# The Emitter seam" sentences on an imported type filled with a raw-content
// struct and with a PrecisionDecimal: v's child c is of shared.xsd's T, which b
// imports, holding an element of xs:anyType, or of b's own V, whose wildcard
// alternative matches shared.xsd's p, of xs:precisionDecimal. Both fail where
// childWalk.children lists nothing below a nillableChild.
func TestEmitFastNillableHolders(t *testing.T) {
	const include = `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/>`
	const wild = `<xs:complexType name="V"><xs:choice><xs:any namespace="urn:s" processContents="strict"/></xs:choice></xs:complexType>`
	for _, tc := range []struct {
		name, shared, b, own, withheld string
	}{
		{"xs:anyType in an own nillable child's imported type",
			`<xs:complexType name="T"><xs:sequence><xs:element name="e"/></xs:sequence></xs:complexType><xs:element name="w"><xs:complexType><xs:sequence><xs:element name="t" type="s:T" xmlns:s="urn:s"/></xs:sequence></xs:complexType></xs:element>`,
			`<xs:element name="v" xmlns:s="urn:s"><xs:complexType><xs:sequence><xs:element name="c" type="s:T" nillable="true"/></xs:sequence></xs:complexType></xs:element>`,
			"func DecodeY(data []byte) (Y, error) {", "func DecodeV("},
		{"a match of an own nillable child's wildcard alternative",
			`<xs:element name="p" type="xs:precisionDecimal"/>`,
			wild + `<xs:element name="k" type="xs:precisionDecimal"/><xs:element name="v"><xs:complexType><xs:sequence><xs:element name="c" type="V" nillable="true"/></xs:sequence></xs:complexType></xs:element>`,
			"func DecodeK(data []byte) (K, error) {", "func DecodeV("},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, fast := generateShared(t, []schemaDoc{
				{location: "shared.xsd", targetNamespace: "urn:s", body: `<xs:element name="n" type="xs:int"/>` + tc.shared},
				{location: "a.xsd", body: include},
				{location: "b.xsd", body: include + `<xs:element name="y" type="xs:int"/>` + tc.b},
			}, []string{"a.xsd", "b.xsd"})
			assertLines(t, "b's fast file", fast[1], []string{tc.own}, []string{tc.withheld})
		})
	}
}

// TestEmitFastAliasedTypeTable pins that what a type a {type table} selects holds withholds the
// DecodeN filling it as a plain child's does, the package doc's "# The Emitter seam" sentences on
// an imported type: b takes shared.xsd's declarations and types from a, and holds no DecodeN of r
// and q, whose tables select xs:anyType beside U and X, of n, a nillable one of the one governing
// type U, of y, whose child is of r, or of z, whose child's type is of an all holding r; nor, below
// a table of its own, of ox, one of whose types is the imported X, holding an element of
// xs:anyType. It holds DecodeP of the imported p, of the two types U and V alone, filling the
// branch structs a declares, DecodeOwn of its own own, of xs:anyType beside U, and DecodeW of the
// imported w, whose table selects KC alone, KA, with an {attribute wildcard}, being an xsi:type's
// alone to name. The test fails under the mutation of childWalk.children that lists nothing
// below a tabledChild, and DecodeW is lacking under the one that lists every type's child there.
func TestEmitFastAliasedTypeTable(t *testing.T) {
	const include = `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/>`
	const v = `<xs:element name="v" type="xs:int"/>`
	of := func(name, typ, alternative string) string {
		return `<xs:element name="` + name + `" xmlns:s="urn:s" ` + typ + `><xs:alternative test="@k='a'" type="` + alternative + `"/></xs:element>`
	}
	extends := func(name, uses string) string {
		return `<xs:complexType name="` + name + `" xmlns:s="urn:s"><xs:complexContent><xs:extension base="s:K">` + uses + `</xs:extension></xs:complexContent></xs:complexType>`
	}
	srcs, fast := generateShared(t, []schemaDoc{
		{location: "shared.xsd", targetNamespace: "urn:s", body: `<xs:complexType name="U"><xs:sequence>` + v + `</xs:sequence><xs:attribute name="k"/></xs:complexType>` +
			`<xs:complexType name="V" xmlns:s="urn:s"><xs:complexContent><xs:restriction base="s:U"><xs:sequence><xs:element name="v" type="xs:short"/></xs:sequence></xs:restriction></xs:complexContent></xs:complexType>` +
			`<xs:complexType name="X"><xs:sequence><xs:element name="e"/></xs:sequence></xs:complexType>` +
			of("r", "", "s:U") + of("q", "", "s:X") + of("n", `type="s:U" nillable="true"`, "s:U") + of("p", `type="s:U"`, "s:V") + of("w", `type="s:K"`, "s:KC") +
			`<xs:complexType name="K" abstract="true"><xs:sequence>` + v + `</xs:sequence><xs:attribute name="k"/></xs:complexType>` + extends("KC", "") + extends("KA", `<xs:anyAttribute processContents="skip"/>`)},
		{location: "a.xsd", body: include},
		{location: "b.xsd", body: include + of("ox", "", "s:X") + of("own", "", "s:U") +
			`<xs:element name="y"><xs:complexType><xs:sequence><xs:element ref="s:r" xmlns:s="urn:s"/></xs:sequence></xs:complexType></xs:element>` +
			`<xs:element name="z"><xs:complexType><xs:sequence><xs:element name="c"><xs:complexType><xs:all><xs:element ref="s:r" xmlns:s="urn:s"/></xs:all></xs:complexType></xs:element></xs:sequence></xs:complexType></xs:element>`},
	}, []string{"a.xsd", "b.xsd"})
	assertLines(t, "a's fast file", fast[0], []string{"func DecodeR(data []byte) (R, error) {", "func DecodeN(data []byte) (Nillable[N, NAttributes], error) {"}, nil)
	assertLines(t, "b's file", srcs[1], []string{"type R = a.R", "type RAnyType = a.RAnyType", "type X = a.X", "type N = a.N", "type P = a.P"}, nil)
	assertLines(t, "b's fast file", fast[1], []string{"func DecodeP(data []byte) (P, error) {", "func DecodeOwn(data []byte) (Own, error) {", "func DecodeW(data []byte) (W, error) {"},
		[]string{"func DecodeR(", "func DecodeQ(", "func DecodeN(", "func DecodeOx(", "func DecodeY(", "func DecodeZ("})
}

// TestEmitFastMatchReserved pins that a match of a wildcard alternative reserves
// its decodeN though its declaration gets no fast function of its own, as oQ's,
// nillable, does not where xs:boolean has no Emitter: o's staged function for its
// child q, whose candidate is decodeOQ, is decodeOQ2, and the file type-checks,
// which the two functions of one name fail. The second row's wildcard is of a
// child of a nested group, which the mutation of childWalk.children
// that drops its groupSlot arm reserves nothing for, and the third's matches
// only o and x, whose own wildcard matches oQ, which reserving the matches of
// o's own content alone does not reserve, x having no DecodeX beside the type of
// that name; the fourth's is of a type a {type table} selects, which the
// mutation of childWalk.children that lists nothing below a tabledChild reserves
// nothing for; and the fifth's is of one in a nested type's all, which that
// mutation and the one of childWalk.content that skips a nestedContent of an
// allContent reserve nothing for.
func TestEmitFastMatchReserved(t *testing.T) {
	const w = `<xs:element name="w" type="T"/>`
	const tabled = `<xs:element name="w" type="xs:anyType"><xs:alternative test="@k='a'" type="T"/></xs:element>`
	for _, particle := range []string{w, `<xs:sequence minOccurs="0">` + w + `</xs:sequence>`, `<xs:any notQName="oQ"/>`, tabled, `<xs:element name="n"><xs:complexType><xs:all>` + tabled + `</xs:all></xs:complexType></xs:element>`} {
		schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="oQ" type="xs:string" nillable="true"/>`+
			elementOnlyDecl("", `<xs:element name="q" type="xs:token"/>`+particle, "")+`<xs:complexType name="T"><xs:choice>`+strictAny+`</xs:choice></xs:complexType><xs:element name="x" type="T"/><xs:element name="decodeX" type="xs:IDREF"/></xs:schema>`)
		dir := filepath.Join(moduleTempDir(t), "p")
		src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: value.Override(strict.New(), emitterBackend{local: "boolean"})}))
		fast := read(t, filepath.Join(dir, fastFileName))
		assertLines(t, fastFileName, fast, []string{"func DecodeO(data []byte) (O, error) {", "func decodeOQ(lexical []byte) (OQ, error) {", "func decodeOQ2(lexical []byte) (string, error) {"}, []string{"func DecodeOQ("})
		checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
	}
}

// TestEmitFastAliasedDatatypes pins the package doc's "# The Emitter seam"
// sentence on a datatype struct's chain for a child, an attribute and a list's
// item: c imports shared.xsd's e from a, aliasing E = a.E, and its fast file still
// declares DecodeE over the alias, and a's and c's files type-check together, where e
// reaches a datatype struct through a child, an attribute use or a list item, that of
// a list a child, an attribute use or simple content holds among them, c
// declaring no such struct of its own or, its own z, o or o's k reaching one, its
// own, and where c's own o reaches e by <element ref>. Each two-target row but the
// "guard" ones fails c's type check when the staged function returns the declared
// struct, with an undefined datatype struct or cannot use Date as a.Date; the "guard"
// rows type-check either way. A function of a list in a field that returns a slice of
// the declared struct fails each such row of xs:date and xs:duration, and a
// withholding of every aliased DecodeE fails each two-target row's DecodeE line. The
// single-target rows pin pointTo: an optional child or attribute use of a datatype
// struct stores through it, and one of int32 by &s, pointTo then unrendered.
func TestEmitFastAliasedDatatypes(t *testing.T) {
	child := func(d string) string {
		return `<xs:element name="e"><xs:complexType><xs:sequence>` + d + `</xs:sequence></xs:complexType></xs:element>`
	}
	of := func(typ string) string { return child(`<xs:element name="d" type="` + typ + `"/>`) }
	const z = `<xs:element name="z" type="xs:date"/>`
	const ref = `<xs:element name="o" xmlns:s="urn:s"><xs:complexType><xs:sequence><xs:element ref="s:e"/></xs:sequence></xs:complexType></xs:element>`
	const list = `<xs:element name="e"><xs:simpleType><xs:list itemType="xs:date"/></xs:simpleType></xs:element>`
	const dates = `<xs:simpleType name="D"><xs:list itemType="xs:date"/></xs:simpleType>`
	type row struct {
		name, e, c string
		lines      []string
	}
	rows := []row{
		{"child xs:date", of("xs:date"), "", nil},
		{"child xs:duration", of("xs:duration"), "", nil},
		{"child restricted date", child(`<xs:element name="d"><xs:simpleType><xs:restriction base="xs:date"><xs:minInclusive value="2000-01-01"/></xs:restriction></xs:simpleType></xs:element>`), "", nil},
		{"optional child date", child(`<xs:element name="d" type="xs:date" minOccurs="0"/>`), "", []string{"\t\t\t\tpointTo(&v.D, s)"}},
		{"repeated child date", child(`<xs:element name="d" type="xs:date" maxOccurs="unbounded"/>`), "", []string{"\t\t\t\tv.D = append(v.D, s)"}},
		{"child date, own z", of("xs:date"), z, []string{"func DecodeZ(data []byte) (Z, error) {"}},
		{"child date, own o's k", of("xs:date"), elementOnlyDecl("", `<xs:element name="k" type="xs:date"/>`, ""), []string{"func DecodeO(data []byte) (O, error) {"}},
		{"child date, own o's ref", of("xs:date"), ref, []string{"func DecodeO(data []byte) (O, error) {"}},
		{"simple date, own o's ref", `<xs:element name="e" type="xs:date"/>`, ref, []string{"func DecodeO(data []byte) (O, error) {"}},
		{"list of date", list, "", nil},
		{"list of date, own z", list, z, []string{"func DecodeZ(data []byte) (Z, error) {"}},
		{"list of duration enumeration", `<xs:element name="e"><xs:simpleType><xs:restriction><xs:simpleType><xs:list itemType="xs:duration"/></xs:simpleType><xs:enumeration value="P1D P1M"/></xs:restriction></xs:simpleType></xs:element>`, "", nil},
		{"empty content optional attribute date", `<xs:element name="e"><xs:complexType><xs:attribute name="d" type="xs:date"/></xs:complexType></xs:element>`, "", []string{"\t\t\t\t\t\tpointTo(&v.D, s)"}},
		{"empty content required attribute date", `<xs:element name="e"><xs:complexType><xs:attribute name="d" type="xs:date" use="required"/></xs:complexType></xs:element>`, "", []string{"\t\t\t\t\t\tv.D = s"}},
		{"element-only attribute date", `<xs:element name="e"><xs:complexType><xs:sequence><xs:element name="x" type="xs:int"/></xs:sequence><xs:attribute name="d" type="xs:date"/></xs:complexType></xs:element>`, "", []string{"\t\t\t\t\t\tpointTo(&v.D, s)"}},
		{"named type", `<xs:complexType name="T"><xs:sequence><xs:element name="d" type="xs:date"/></xs:sequence></xs:complexType><xs:element name="e" type="T"/>`, "", nil},
		{"child list of date, each shape", child(`<xs:element name="a" type="D"/><xs:element name="b" type="D" minOccurs="0"/><xs:element name="d" type="D" maxOccurs="unbounded"/>`) + dates, "", []string{"\t\t\t\tv.A = listLike(&v.A, len(s))", "\t\t\t\tx := listLike(v.B, len(s))", "\t\t\t\t*last = listLike(last, len(s))"}},
		{"attribute list of date", `<xs:element name="e"><xs:complexType><xs:attribute name="a" type="D" use="required"/><xs:attribute name="b" type="D"/></xs:complexType></xs:element>` + dates, "", nil},
		{"simple content list of date", `<xs:element name="e"><xs:complexType><xs:simpleContent><xs:extension base="D"/></xs:simpleContent></xs:complexType></xs:element>` + dates, "", nil},
		{"list of date, own o's ref", list, ref, []string{"func DecodeO(data []byte) (O, error) {"}},
		{"child list of duration enumeration", child(`<xs:element name="d"><xs:simpleType><xs:restriction><xs:simpleType><xs:list itemType="xs:duration"/></xs:simpleType><xs:enumeration value="P1D P1M"/></xs:restriction></xs:simpleType></xs:element>`), "", nil},
		{"guard: child list of int", child(`<xs:element name="d"><xs:simpleType><xs:list itemType="xs:int"/></xs:simpleType></xs:element>`), "", []string{"\t\t\t\tv.D = s"}},
		{"guard: child xs:integer", of("xs:integer"), "", nil},
		{"guard: simple date", `<xs:element name="e" type="xs:date"/>`, "", nil},
		{"guard: restricted simple date", `<xs:element name="e"><xs:simpleType><xs:restriction base="xs:date"><xs:minInclusive value="2000-01-01"/></xs:restriction></xs:simpleType></xs:element>`, "", nil},
		{"guard: child xs:integer, own o's ref", of("xs:integer"), ref, []string{"func DecodeO(data []byte) (O, error) {"}},
	}
	for _, d := range []struct{ typ, value string }{{"xs:dayTimeDuration", "P1D"}, {"xs:yearMonthDuration", "P1Y"}} {
		list := `<xs:simpleType><xs:restriction><xs:simpleType><xs:list itemType="` + d.typ + `"/></xs:simpleType><xs:enumeration value="` + d.value + `"/></xs:restriction></xs:simpleType>`
		bounded := `<xs:simpleType><xs:restriction base="` + d.typ + `"><xs:maxInclusive value="` + d.value + `"/></xs:restriction></xs:simpleType>`
		enumerated := `<xs:simpleType><xs:restriction base="` + d.typ + `"><xs:enumeration value="` + d.value + `"/></xs:restriction></xs:simpleType>`
		rows = append(rows,
			row{"child bounded " + d.typ, child(`<xs:element name="d">` + bounded + `</xs:element>`), "", nil},
			row{"child enumerated " + d.typ, child(`<xs:element name="d">` + enumerated + `</xs:element>`), "", nil},
			row{"list of " + d.typ + " enumeration", `<xs:element name="e">` + list + `</xs:element>`, "", nil},
			row{"child list of " + d.typ + " enumeration", child(`<xs:element name="d">` + list + `</xs:element>`), "", nil})
	}
	for _, typ := range []string{"xs:dateTime", "xs:time", "xs:gYearMonth", "xs:gYear", "xs:gMonthDay", "xs:gDay", "xs:gMonth", "xs:dayTimeDuration", "xs:yearMonthDuration", "xs:dateTimeStamp"} {
		rows = append(rows, row{"child " + typ, of(typ), "", nil})
	}
	for _, tc := range rows {
		t.Run(tc.name, func(t *testing.T) {
			docs := []schemaDoc{
				{location: "shared.xsd", targetNamespace: "urn:s", body: tc.e},
				{location: "a.xsd", body: `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/><xs:element name="x" type="xs:string"/>`},
				{location: "c.xsd", body: `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/><xs:element name="y" type="xs:int"/>` + tc.c},
			}
			root := moduleTempDir(t)
			targets := []Target{
				{Schema: parseDocs(t, "a.xsd", docs), Dir: filepath.Join(root, "a"), Package: "a", Backend: strict.New()},
				{Schema: parseDocs(t, "c.xsd", docs), Dir: filepath.Join(root, "c"), Package: "c", Backend: strict.New()},
			}
			srcs := generateAll(t, targets)
			fast := []string{read(t, filepath.Join(targets[0].Dir, fastFileName)), read(t, filepath.Join(targets[1].Dir, fastFileName))}
			assertLines(t, "c's file", srcs[1], []string{"type E = a.E"}, nil)
			assertLines(t, "a's fast file", fast[0], []string{"func DecodeE(data []byte) (E, error) {"}, nil)
			assertLines(t, "c's fast file", fast[1], append([]string{"func DecodeE(data []byte) (E, error) {", "func DecodeY(data []byte) (Y, error) {"}, tc.lines...), nil)
			checkPackages(t, []string{"example.com/m/a", "example.com/m/c"}, [][]string{{srcs[0], fast[0]}, {srcs[1], fast[1]}})
		})
	}
	for _, tc := range []struct {
		name, body    string
		lines, absent []string
	}{
		{"single target: optional child date", elementOnlyDecl("", `<xs:element name="d" type="xs:date" minOccurs="0"/>`, ""), []string{"\t\t\t\tpointTo(&v.D, s)", "func pointTo[T any](p **T, s T) {"}, []string{"v.D = &s"}},
		{"single target: optional attribute date", emptyDecl(`<xs:attribute name="d" type="xs:date"/>`), []string{"\t\t\t\t\t\tpointTo(&v.D, s)", "func pointTo[T any](p **T, s T) {"}, []string{"v.D = &s"}},
		{"single target: optional child int", elementOnlyDecl("", `<xs:element name="d" type="xs:int" minOccurs="0"/>`, ""), []string{"\t\t\t\tv.D = &s"}, []string{"pointTo"}},
		{"single target: optional attribute int", emptyDecl(`<xs:attribute name="d" type="xs:int"/>`), []string{"\t\t\t\t\t\tv.D = &s"}, []string{"pointTo"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, readmeLayout+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, append([]string{"func DecodeO(data []byte) (O, error) {"}, tc.lines...), tc.absent)
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestEmitFastAliasedWildcard pins the wildcard wrapper paragraph's import
// sentence: of a w both targets take from shared.xsd, a wrapper, a type of
// empty, simple or element-only content with an {attribute wildcard}, a
// sequence or a choice holding a child of a nested type T of any of the three
// with one, a sequence with an {open content}, its own or a nested type's, a
// choice or a sequence holding a wildcard, its own or a nested type's, or a
// sequence or a choice holding an element of xs:anyType itself, directly, in a
// nested type, its held sequence's occurrence and its choice's alternative
// among them, as a nested choice's alternative or as a member of a substitution
// group, or such a T whose own child is of a nested type Q of either kind, a's
// package holds DecodeW and c's, aliasing W, holds none, since the raw-content
// structs W's field holds are a's. Beside its own y of xs:int, c either
// declares no AnyElement and AnyAttribute or, its z of xs:anyType needing them,
// declares its own and gets a DecodeZ; rendering c a DecodeW leaves the first
// undefined and the second unassignable, and both fail the type check. c's own
// o, whose particle is an <element ref> to shared.xsd's top of xs:anyType, gets
// no DecodeO, since c aliases Top, while its own p, whose particle is a ref to
// its own declaration of xs:anyType, gets its DecodeP, nor does c get a
// DecodeTop, for the same reason; nor does an o whose ref is to the head of
// shared.xsd's substitution group of an xs:anyType member, since c aliases that
// member's branch struct. The matches of a DecodeW c does not render reserve no
// name there, so c's staged function for its own o's child q takes decodeOQ,
// though oQ, an xs:ID whose root fastFunction declines, is W's match: reserving
// it gives decodeOQ2. A strict wildcard of c's own o that matches w keeps its
// DecodeO, matchW deciding no child, w a wrapper or a holder of xs:anyType.
func TestEmitFastAliasedWildcard(t *testing.T) {
	const q = `<xs:element name="q"><xs:simpleType><xs:restriction base="xs:int"><xs:maxInclusive value="5"/></xs:restriction></xs:simpleType></xs:element>`
	const wrapper, anyAttribute = `<xs:sequence>` + strictAny + `</xs:sequence>`, `<xs:anyAttribute processContents="skip"/>`
	const raw, decodeZ = "func rawElement(", "func DecodeZ(data []byte) (Z, error) {"
	const elementOnly = `<xs:sequence><xs:element name="e" type="xs:boolean"/></xs:sequence>`
	const elementChoice = `<xs:choice><xs:element name="e" type="xs:boolean"/></xs:choice>`
	const skipChoice = `<xs:choice><xs:element name="e" type="xs:boolean"/><xs:any processContents="skip"/></xs:choice>`
	const skipSequence = `<xs:sequence><xs:element name="e" type="xs:boolean"/><xs:any processContents="skip"/></xs:sequence>`
	const heldSkip = `<xs:sequence maxOccurs="unbounded"><xs:element name="e" type="xs:boolean"/><xs:any processContents="skip" minOccurs="0"/></xs:sequence>`
	const anyChild, anyChoice = `<xs:sequence><xs:element name="e"/></xs:sequence>`, `<xs:choice><xs:element name="e"/><xs:element name="f" type="xs:int"/></xs:choice>`
	const nestedType, anyNested = `<xs:complexType name="T"><xs:sequence><xs:element name="e" minOccurs="0"/></xs:sequence></xs:complexType>`, `<xs:sequence><xs:element name="k" type="s:T" xmlns:s="urn:s"/></xs:sequence>`
	const anyRun = `<xs:sequence maxOccurs="2"><xs:element name="e" maxOccurs="2"/></xs:sequence>`
	const heldAny = `<xs:sequence maxOccurs="unbounded"><xs:element name="e"/></xs:sequence>`
	const heldAnyAll = `<xs:all minOccurs="0"><xs:element name="e"/></xs:all>`
	const skipOpen = `<xs:openContent><xs:any processContents="skip"/></xs:openContent>` + elementOnly
	const openEmpty, openContent = `<xs:complexType name="T">` + anyAttribute + `</xs:complexType>`, `<xs:complexType name="T">` + elementOnly + anyAttribute + `</xs:complexType>`
	const openChoice = `<xs:choice><xs:element name="k" type="s:T" xmlns:s="urn:s"/><xs:element name="f" type="xs:int"/></xs:choice>`
	const nestedChoice = `<xs:sequence><xs:element name="g" type="xs:int"/><xs:choice><xs:element name="e"/><xs:element name="f" type="xs:int"/></xs:choice></xs:sequence>`
	const secondLevel = `<xs:complexType name="T"><xs:sequence><xs:element name="q" type="Q"/></xs:sequence></xs:complexType>`
	const choiceType = `<xs:complexType name="T">` + anyChoice + `</xs:complexType>`
	const openChoiceType = `<xs:complexType name="T">` + elementChoice + anyAttribute + `</xs:complexType>`
	const sumContent, sumTop = `<xs:sequence><xs:element ref="s:top" xmlns:s="urn:s"/></xs:sequence>`, `<xs:element name="top"/><xs:element name="tm" type="xs:int" substitutionGroup="s:top" xmlns:s="urn:s"/>`
	const top, refTop = `<xs:element name="top"/>`, `<xs:element name="o" xmlns:s="urn:s"><xs:complexType><xs:sequence><xs:element ref="s:top"/></xs:sequence></xs:complexType></xs:element><xs:element name="own"/><xs:element name="p"><xs:complexType><xs:sequence><xs:element ref="own"/></xs:sequence></xs:complexType></xs:element>`
	for _, tc := range []struct {
		name, w, shared, c string
		lines, absent      []string
	}{
		{"no raw-content structs", wrapper, "", "", nil, []string{raw}},
		{"raw-content structs of its own", wrapper, "", `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		{"own wrapper matching the aliased one", wrapper, "", elementOnlyDecl("", `<xs:any namespace="urn:s"/>`, ""), []string{"func DecodeO(data []byte) (O, error) {", undecidedMatch("W")}, []string{"func decodeW("}},
		// The function of the match of an aliased type decides no child, so it
		// calls no rawContent: callsRawContent reading a withheld match renders
		// one.
		{"own wrapper matching an aliased holder of xs:anyType", anyChild, "", elementOnlyDecl("", `<xs:any namespace="urn:s"/>`, ""), []string{"func DecodeO(data []byte) (O, error) {", undecidedMatch("W")}, []string{"func rawContent("}},
		{"match name unreserved", wrapper, `<xs:element name="oQ" type="xs:ID"/>`, elementOnlyDecl("", q, ""), []string{"func decodeOQ(lexical []byte) (int32, error) {"}, []string{raw}},
		{"attribute wildcard, no raw-content structs", anyAttribute, "", "", nil, []string{raw}},
		{"attribute wildcard, raw-content structs of its own", anyAttribute, "", `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		// The element-only rows fail under the mutation of renderFast's
		// rendered that tests an emptyContent's attributeWildcard alone.
		{"element-only attribute wildcard, no raw-content structs", elementOnly + anyAttribute, "", "", nil, []string{raw}},
		{"element-only attribute wildcard, raw-content structs of its own", elementOnly + anyAttribute, "", `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		// The choice row fails under the mutation of choiceContent.holders
		// that ignores the attributeWildcard.
		{"choice attribute wildcard, no raw-content structs", elementChoice + anyAttribute, "", "", nil, []string{raw}},
		// The simple content rows fail under the mutation of
		// simpleContentRoot.holders that ignores the attributeWildcard.
		{"simple content attribute wildcard, no raw-content structs", simpleBody("xs:int", anyAttribute), "", "", nil, []string{raw}},
		{"simple content attribute wildcard, raw-content structs of its own", simpleBody("xs:int", anyAttribute), "", `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		// The xs:anyType rows each fail under the mutation of renderFast's
		// rendered that reads the attributeWildcard alone.
		{"xs:anyType child, no raw-content structs", anyChild, "", "", nil, []string{raw}},
		{"xs:anyType child, raw-content structs of its own", anyChild, "", `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		{"xs:anyType alternative, no raw-content structs", anyChoice, "", "", nil, []string{raw}},
		{"xs:anyType alternative, raw-content structs of its own", anyChoice, "", `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		{"xs:anyType nested child, no raw-content structs", anyNested, nestedType, "", nil, []string{raw}},
		// The nested choice rows fail under the mutation of childWalk.children
		// that drops its groupSlot arm.
		{"xs:anyType nested choice alternative, no raw-content structs", nestedChoice, "", "", nil, []string{raw}},
		{"xs:anyType nested choice alternative, raw-content structs of its own", nestedChoice, "", `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		{"xs:anyType alternative of a nested type's nested choice, no raw-content structs", anyNested, `<xs:complexType name="T">` + nestedChoice + `</xs:complexType>`, "", nil, []string{raw}},
		{"xs:anyType nested child, raw-content structs of its own", anyNested, nestedType, `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		// The nested choice type rows fail under the mutation of
		// childWalk.content that drops its nestedChoice arm.
		{"xs:anyType nested choice type alternative, no raw-content structs", anyNested, choiceType, "", nil, []string{raw}},
		{"xs:anyType nested choice type alternative, raw-content structs of its own", anyNested, choiceType, `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		// The group alternative row fails under the mutation of
		// childWalk.branches that names each branch's first child's alone.
		{"xs:anyType second particle of a group alternative, no raw-content structs", `<xs:choice><xs:element name="f" type="xs:int"/><xs:sequence><xs:element name="g" type="xs:int"/><xs:element name="e"/></xs:sequence></xs:choice>`, "", "", nil, []string{raw}},
		// The nested attribute wildcard rows each fail under the mutation of
		// childHolders that ignores a nestedVariety's attributeWildcard.
		{"nested empty attribute wildcard, no raw-content structs", anyNested, openEmpty, "", nil, []string{raw}},
		{"nested empty attribute wildcard, raw-content structs of its own", anyNested, openEmpty, `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		{"nested simple content attribute wildcard, no raw-content structs", anyNested, `<xs:complexType name="T">` + simpleBody("xs:int", anyAttribute) + `</xs:complexType>`, "", nil, []string{raw}},
		{"nested element-only attribute wildcard, no raw-content structs", anyNested, openContent, "", nil, []string{raw}},
		{"nested empty attribute wildcard alternative, no raw-content structs", openChoice, openEmpty, "", nil, []string{raw}},
		{"nested choice type attribute wildcard, no raw-content structs", anyNested, openChoiceType, "", nil, []string{raw}},
		// The flattened content rows fail under the mutation of
		// contentBelow that drops its flattenedContent arm, the first two,
		// or of flattenedContent.holders that answers nil, the third, and
		// the nested flattened type row under the one of childWalk.content
		// that drops its nestedFlattened arm.
		{"xs:anyType branch of a flattened content, no raw-content structs", anyRun, "", "", nil, []string{raw}},
		{"xs:anyType branch of a flattened content, raw-content structs of its own", anyRun, "", `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		{"flattened content attribute wildcard, no raw-content structs", `<xs:sequence maxOccurs="2"><xs:element name="e" type="xs:boolean" maxOccurs="2"/></xs:sequence>` + anyAttribute, "", "", nil, []string{raw}},
		{"xs:anyType branch of a nested flattened type, no raw-content structs", anyNested, `<xs:complexType name="T">` + anyRun + `</xs:complexType>`, "", nil, []string{raw}},
		// The wildcard alternative rows fail under the mutation of childHolders
		// that drops its wildcardChild arm.
		{"wildcard alternative, no raw-content structs", skipChoice, "", "", nil, []string{raw}},
		{"wildcard alternative, raw-content structs of its own", skipChoice, "", `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		{"nested type's wildcard alternative, no raw-content structs", anyNested, `<xs:complexType name="T">` + skipChoice + `</xs:complexType>`, "", nil, []string{raw}},
		// The sequence's wildcard rows fail under the mutation of childHolders
		// that drops its wildcardChild arm.
		{"sequence's wildcard, no raw-content structs", skipSequence, "", "", nil, []string{raw}},
		{"sequence's wildcard, raw-content structs of its own", skipSequence, "", `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		{"held sequence's wildcard, no raw-content structs", heldSkip, "", "", nil, []string{raw}},
		{"nested type's sequence's wildcard, no raw-content structs", anyNested, `<xs:complexType name="T">` + skipSequence + `</xs:complexType>`, "", nil, []string{raw}},
		// The open content rows fail under the mutation of contentBelow, the first
		// two, and of childWalk.content, the third, that reads the particles alone.
		{"open content, no raw-content structs", skipOpen, "", "", nil, []string{raw}},
		{"open content, raw-content structs of its own", skipOpen, "", `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		{"nested type's open content, no raw-content structs", anyNested, `<xs:complexType name="T">` + skipOpen + `</xs:complexType>`, "", nil, []string{raw}},
		// The second-level rows, T's particle of a nested type Q, fail under
		// the mutation of childWalk.content that skips a nestedChild among a
		// nestedContent's particles.
		{"second-level empty attribute wildcard, no raw-content structs", anyNested, secondLevel + `<xs:complexType name="Q">` + anyAttribute + `</xs:complexType>`, "", nil, []string{raw}},
		{"xs:anyType child of a second-level held sequence, no raw-content structs", anyNested, secondLevel + `<xs:complexType name="Q">` + heldAny + `</xs:complexType>`, "", nil, []string{raw}},
		// The second-level alternative row fails under the same skip among a
		// nestedChoice's branches.
		{"second-level alternative's empty attribute wildcard, no raw-content structs", anyNested, `<xs:complexType name="T"><xs:choice><xs:element name="q" type="Q"/><xs:element name="f" type="xs:int"/></xs:choice></xs:complexType><xs:complexType name="Q">` + anyAttribute + `</xs:complexType>`, "", nil, []string{raw}},
		// The substitution group rows fail under the mutation of
		// childWalk.children that lists no member of a sumChild.
		{"substitution group of an xs:anyType member, no raw-content structs", sumContent, sumTop, "", nil, []string{raw}},
		{"substitution group of an xs:anyType member, raw-content structs of its own", sumContent, sumTop, `<xs:element name="z" type="xs:anyType"/>`, []string{decodeZ}, nil},
		{"ref to an aliased substitution head of an xs:anyType member", sumContent, sumTop, `<xs:element name="o" xmlns:s="urn:s"><xs:complexType><xs:sequence><xs:element ref="s:top"/></xs:sequence></xs:complexType></xs:element>`, nil, []string{"func DecodeO("}},
		{"ref to an aliased xs:anyType declaration", wrapper, top, refTop, []string{"func DecodeP(data []byte) (P, error) {", "\t\t\t\tv.Own = Own(s)"}, []string{"func DecodeO("}},
		// The aliased declaration row fails under the mutation of
		// anyTypeRoot.holders that returns nil.
		{"aliased xs:anyType declaration", wrapper, top, "", nil, []string{"func DecodeTop(", raw}},
		{"xs:anyType child of a held sequence, no raw-content structs", heldAny, "", "", nil, []string{raw}},
		// The aliased occurrence rows, a held sequence's and a held all's, fail
		// under the mutation of contentBelow that names N in place of
		// S as the holder.
		{"xs:anyType child of an aliased held sequence's occurrence", wrapper, `<xs:complexType name="T">` + heldAny + `</xs:complexType><xs:element name="u" type="T"/>`, `<xs:element name="o" type="s:T" xmlns:s="urn:s"/>`, nil, []string{"func DecodeO("}},
		{"xs:anyType child of an aliased held all's occurrence", wrapper, `<xs:complexType name="T">` + heldAnyAll + `</xs:complexType><xs:element name="u" type="T"/>`, `<xs:element name="o" type="s:T" xmlns:s="urn:s"/>`, nil, []string{"func DecodeO("}},
		// The aliased nested occurrence row fails under the mutation of
		// childWalk.content that names a held nestedContent's own struct, v's
		// V, in place of S as the holder.
		{"xs:anyType child of an aliased nested type's held occurrence", wrapper, `<xs:complexType name="T">` + heldAny + `</xs:complexType><xs:element name="u" type="T"/>`, `<xs:element name="v" type="s:T" xmlns:s="urn:s"/><xs:element name="o"><xs:complexType><xs:sequence><xs:element ref="v"/></xs:sequence></xs:complexType></xs:element>`, nil, []string{"func DecodeO("}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			docs := []schemaDoc{
				{location: "shared.xsd", targetNamespace: "urn:s", body: `<xs:element name="id" type="xs:ID"/>` + tc.shared + `<xs:element name="w"><xs:complexType>` + tc.w + `</xs:complexType></xs:element>`},
				{location: "a.xsd", body: `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/><xs:element name="x" type="xs:string"/>`},
				{location: "c.xsd", body: `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/><xs:element name="y" type="xs:int"/>` + tc.c},
			}
			root := moduleTempDir(t)
			targets := []Target{
				{Schema: parseDocs(t, "a.xsd", docs), Dir: filepath.Join(root, "a"), Package: "a", Backend: strict.New()},
				{Schema: parseDocs(t, "c.xsd", docs), Dir: filepath.Join(root, "c"), Package: "c", Backend: strict.New()},
			}
			srcs := generateAll(t, targets)
			fast := []string{read(t, filepath.Join(targets[0].Dir, fastFileName)), read(t, filepath.Join(targets[1].Dir, fastFileName))}
			assertLines(t, "c's file", srcs[1], []string{"type W = a.W"}, nil)
			assertLines(t, "a's fast file", fast[0], []string{"func DecodeW(data []byte) (W, error) {"}, nil)
			assertLines(t, "c's fast file", fast[1], append([]string{"func DecodeY(data []byte) (Y, error) {"}, tc.lines...), append([]string{"func DecodeW("}, tc.absent...))
			checkPackages(t, []string{"example.com/m/a", "example.com/m/c"}, [][]string{{srcs[0], fast[0]}, {srcs[1], fast[1]}})
		})
	}
}

// TestEmitFastPrecisionDecimalUndeclared pins that a chain over xs:precisionDecimal
// converts only where xsd_gen.go declares PrecisionDecimal (the package doc's "# The
// Emitter seam"): each row's last package holds an o of a strict <xs:anyAttribute>,
// which matches the attributes ga, of xs:precisionDecimal, and gl, a list of it, and
// discards their values, and declares no PrecisionDecimal, and its two files
// type-check. In the first row no walk claims the name; in the second that package's
// walk claims it for shared.xsd's h, which it takes from a. A chain that always
// converts fails both, and one that converts where the walk claimed the name the second
// alone.
func TestEmitFastPrecisionDecimalUndeclared(t *testing.T) {
	const match = `<xs:attribute name="ga" type="xs:precisionDecimal"/><xs:attribute name="gl"><xs:simpleType><xs:list itemType="xs:precisionDecimal"/></xs:simpleType></xs:attribute><xs:element name="o"><xs:complexType><xs:anyAttribute processContents="strict"/></xs:complexType></xs:element>`
	const include = `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/>`
	docs := []schemaDoc{
		{location: "shared.xsd", targetNamespace: "urn:s", body: `<xs:element name="h" type="xs:precisionDecimal"/>`},
		{location: "a.xsd", body: include},
		{location: "alone.xsd", body: match},
		{location: "aliasing.xsd", body: include + match},
	}
	for _, tc := range []struct {
		name  string
		roots []string
		lines []string
	}{
		{"never claimed", []string{"alone.xsd"}, nil},
		{"claimed, every declaration aliased", []string{"a.xsd", "aliasing.xsd"}, []string{"type H = a.H"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srcs, fast := generateShared(t, docs, tc.roots)
			p := len(tc.roots) - 1
			assertLines(t, "p's file", srcs[p], append([]string{"type O struct {"}, tc.lines...), []string{"PrecisionDecimal"})
			assertLines(t, "p's fast file", fast[p], []string{
				"func DecodeO(data []byte) (O, error) {",
				"\t\t\t\t\tcase [2]string{\"\", \"ga\"}:",
				"\t\t\t\t\tcase [2]string{\"\", \"gl\"}:",
			}, []string{"PrecisionDecimal", "precisionDecimalOf"})
		})
	}
}

// TestEmitFastAliasedUnion pins what Generate's doc states of a target beside a
// union's interface it aliases: each row's last package holds want in its
// xsd_gen.go and fast in its fast file, and every row's packages type-check
// together. Each row but the guards fails to type-check where no variant of a
// builtin member is aliased, "a named member first" also where the interface's
// first variant, or any aliased one, answers for the rest.
func TestEmitFastAliasedUnion(t *testing.T) {
	const (
		include = `<xs:include schemaLocation="s.xsd"/>`
		e       = `<xs:element name="e" type="u"/>`
		decodeE = "func DecodeE(data []byte) (E, error) {"
		decodeO = "func DecodeOb(data []byte) (Ob, error) {"
	)
	union := func(name, members string) string {
		return `<xs:simpleType name="` + name + `"><xs:union memberTypes="` + members + `"/></xs:simpleType>`
	}
	ob := func(children string) string {
		return `<xs:element name="ob"><xs:complexType><xs:sequence>` + children + `</xs:sequence></xs:complexType></xs:element>`
	}
	restricted := func(name string) string {
		return `<xs:simpleType` + name + `><xs:restriction base="xs:int"/></xs:simpleType>`
	}
	const c = `<xs:element name="c" type="u"/>`
	// roles holds a child of u, one of l, a list of it, and a use of u.
	const roles = `<xs:sequence>` + c + `<xs:element name="d" type="l"/></xs:sequence><xs:attribute name="a" type="u"/>`
	for _, tc := range []struct {
		name string
		// shared is s.xsd's body, and b what b.xsd holds after its include of
		// s.xsd, which is all a.xsd holds. The targets are of a.xsd and b.xsd but
		// where roots names others, more holding those of them that are neither.
		shared, b                      string
		more                           []schemaDoc
		roots                          []string
		want, absent, fast, fastAbsent []string
	}{
		{name: "the root's own type", shared: union("u", "xs:int xs:boolean") + e,
			want: []string{"type U = a.U", "// UInt is generated from simple type {http://www.w3.org/2001/XMLSchema}int.\ntype UInt = a.UInt", "type UBoolean = a.UBoolean"},
			fast: []string{decodeE}},
		{name: "a child's type", shared: union("u", "xs:int xs:boolean") + e, b: ob(c),
			want: []string{"type UInt = a.UInt", "type UBoolean = a.UBoolean"}, fast: []string{decodeE, decodeO}},
		{name: "a use's type", shared: union("u", "xs:int xs:boolean") + e,
			b:    `<xs:element name="ob"><xs:complexType><xs:attribute name="c" type="u"/></xs:complexType></xs:element>`,
			want: []string{"type UInt = a.UInt", "type UBoolean = a.UBoolean"}, fast: []string{decodeE, decodeO}},
		{name: "a named member first", shared: restricted(` name="i"`) + union("u", "i xs:boolean") + e, b: ob(c),
			want: []string{"type UI = a.UI", "type UBoolean = a.UBoolean"}, fast: []string{decodeE, decodeO}},
		{name: "an anonymous union", shared: `<xs:element name="e"><xs:simpleType><xs:union memberTypes="xs:integer xs:boolean"/></xs:simpleType></xs:element>`,
			want: []string{"type EUnionInteger = a.EUnionInteger", "type EUnionBoolean = a.EUnionBoolean"}, absent: []string{"math/big"}, fast: []string{decodeE}},
		{name: "a union in a union", shared: union("v", "xs:int xs:boolean") + union("u", "v xs:string") + e, b: ob(c),
			want: []string{"type UInt = a.UInt", "type UBoolean = a.UBoolean", "type UString = a.UString"}, fast: []string{decodeE, decodeO}},
		{name: "a datatype struct b names too", shared: union("u", "xs:date xs:boolean") + e, b: ob(c + `<xs:element name="d" type="xs:date"/>`),
			want: []string{"type UDate = a.UDate", "type Date struct {"}, fast: []string{decodeE, decodeO}},
		{name: "a datatype struct b names not", shared: union("u", "xs:date xs:boolean") + e, b: ob(c),
			want: []string{"type UDate = a.UDate"}, absent: []string{"type Date"}, fast: []string{decodeE, decodeO}},
		{name: "a member reading bindings", shared: union("u", "xs:QName xs:boolean") + `<xs:simpleType name="l"><xs:list itemType="u"/></xs:simpleType><xs:element name="e"><xs:complexType>` + roles + `</xs:complexType></xs:element>`,
			b:    `<xs:element name="ob"><xs:complexType>` + roles + `</xs:complexType></xs:element>`,
			want: []string{"type UQName = a.UQName", "type UBoolean = a.UBoolean"},
			fast: []string{decodeE, decodeO, strings.Repeat("\t", 4) + "s, err := decodeU(content, child.LookupPrefix)", strings.Repeat("\t", 6) + "s, err := decodeU([]byte(a.Value()), n.LookupPrefix)"}},
		{name: "a union of all three roles", shared: union("u", "xs:ENTITY xs:ID xs:IDREF") + `<xs:simpleType name="l"><xs:list itemType="u"/></xs:simpleType><xs:element name="e"><xs:complexType>` + roles + `</xs:complexType></xs:element>`,
			b:    `<xs:element name="ob"><xs:complexType>` + roles + `</xs:complexType></xs:element>`,
			want: []string{"type UENTITY = a.UENTITY", "type UID = a.UID", "type UIDREF = a.UIDREF"},
			fast: []string{decodeE, decodeO, strings.Repeat("\t", 6) + "if u, is := s.(UENTITY); is {", strings.Repeat("\t", 4) + "if u, is := s.(UID); is {", strings.Repeat("\t", 5) + "if u, is := item.(UIDREF); is {"}},
		// c takes u from a and v from b.
		{name: "two owners", shared: union("u", "xs:int xs:boolean") + e,
			more: []schemaDoc{
				{location: "v.xsd", body: union("v", "xs:date xs:boolean") + `<xs:element name="f" type="v"/>`},
				{location: "c.xsd", body: include + `<xs:include schemaLocation="v.xsd"/><xs:element name="oc"><xs:complexType><xs:sequence>` + c + `<xs:element name="d" type="v"/></xs:sequence></xs:complexType></xs:element>`},
			},
			roots: []string{"a.xsd", "v.xsd", "c.xsd"},
			want:  []string{"type UInt = a.UInt", "type VDate = b.VDate", "type VBoolean = b.VBoolean"},
			fast:  []string{"func DecodeOc(data []byte) (Oc, error) {", decodeE, "func DecodeF(data []byte) (F, error) {"}},
		// The variant DecodeInt is a name of b's xsd_gen.go, which withholds the
		// entry of b's own int.
		{name: "a variant named as an entry", shared: union("decode", "xs:int xs:boolean") + `<xs:element name="e" type="decode"/>`, b: `<xs:element name="int" type="xs:int"/>`,
			want: []string{"type DecodeInt = a.DecodeInt", "type Int int32"},
			fast: []string{decodeE, "func decodeInt(lexical []byte) (Int, error) {"}, fastAbsent: []string{"func DecodeInt("}},
		{name: "a PrecisionDecimal group beside it", shared: union("u", "xs:int xs:boolean") + union("p", "xs:precisionDecimal xs:boolean") + e + `<xs:element name="f" type="p"/>`, b: `<xs:element name="k" type="xs:precisionDecimal"/>`,
			want: []string{"type UInt = a.UInt", "type PPrecisionDecimal = a.PPrecisionDecimal", "type PrecisionDecimal struct {"},
			fast: []string{decodeE, "func DecodeK(data []byte) (K, error) {"}, fastAbsent: []string{"func DecodeF("}},

		{name: "guard: two named restrictions", shared: restricted(` name="i"`) + restricted(` name="j"`) + union("u", "i j") + e, b: ob(c),
			want: []string{"type UI = a.UI", "type UJ = a.UJ"}, fast: []string{decodeE, decodeO}},
		{name: "guard: two anonymous restrictions", shared: `<xs:simpleType name="u"><xs:union>` + restricted("") + restricted("") + `</xs:union></xs:simpleType>` + e, b: ob(c),
			want: []string{"type UInt = a.UInt", "type UInt2 = a.UInt2"}, fast: []string{decodeE, decodeO}},
		// b's own uInt claims UInt first, so the two disagree on s.xsd, and agree on
		// t.xsd alone.
		{name: "guard: b's own union beside an import", shared: union("u", "xs:int xs:boolean") + e,
			more: []schemaDoc{
				{location: "t.xsd", body: `<xs:element name="t" type="xs:int"/>`},
				{location: "a2.xsd", body: include + `<xs:include schemaLocation="t.xsd"/>`},
				{location: "b2.xsd", body: include + `<xs:include schemaLocation="t.xsd"/><xs:element name="uInt" type="xs:boolean"/>` + ob(c)},
			},
			roots: []string{"a2.xsd", "b2.xsd"},
			want:  []string{"type T = a.T", "type U interface {", "type UInt2 int32", "type UBoolean bool"}, absent: []string{"a.U"},
			fast: []string{decodeE, decodeO}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			roots := tc.roots
			if roots == nil {
				roots = []string{"a.xsd", "b.xsd"}
			}
			srcs, fast := generateShared(t, append([]schemaDoc{
				{location: "s.xsd", body: tc.shared},
				{location: "a.xsd", body: include},
				{location: "b.xsd", body: include + tc.b},
			}, tc.more...), roots)
			last := len(roots) - 1
			assertLines(t, "the last package's file", srcs[last], tc.want, tc.absent)
			assertLines(t, "its fast file", fast[last], tc.fast, tc.fastAbsent)
		})
	}
}

// generateShared generates one target per root among docs, in order, each
// importing what an earlier one declares, under strict, type-checks their
// packages together, and returns each one's xsd_gen.go and fast file.
// Package and directory are a, b and so on.
func generateShared(t *testing.T, docs []schemaDoc, roots []string) (srcs, fast []string) {
	t.Helper()
	dir := moduleTempDir(t)
	var targets []Target
	var paths []string
	for i, root := range roots {
		pkg := string(rune('a' + i))
		targets = append(targets, Target{Schema: parseDocs(t, root, docs), Dir: filepath.Join(dir, pkg), Package: pkg, Backend: strict.New()})
		paths = append(paths, "example.com/m/"+pkg)
	}
	srcs = generateAll(t, targets)
	files := make([][]string, len(targets))
	for i, target := range targets {
		fast = append(fast, read(t, filepath.Join(target.Dir, fastFileName)))
		files[i] = []string{srcs[i], fast[i]}
	}
	checkPackages(t, paths, files)
	return srcs, fast
}

// TestEmitFastPrecisionDecimalAliased pins the package doc's "# The Emitter
// seam" withholding of a function that fills a type imported from an earlier
// target with a PrecisionDecimal: b takes shared.xsd's r, l, m, sv, T, S, P and
// I from a and declares its own PrecisionDecimal for k, whose arms implement no
// interface of a's. b holds neither DecodeN nor decodeN of r, a root of
// xs:precisionDecimal, and of l, a list of it; and no DecodeN of m, whose
// children are of T and S, of ref, of an <element ref> to r, of refL, of one to l,
// of kid and of deep, of a child of T and of a child of a type holding one, of
// kidP, whose child is of P, a sequence holding a choice of an
// xs:precisionDecimal, of sv, of simple content extending xs:precisionDecimal, of
// sub, whose child is of S, of the same content, and of wild, whose strict
// wildcard matches r; nor, for a sequence's strict wildcard matching r, of seq;
// nor, each for a strict wildcard alternative matching r, of alt, whose own choice
// holds it, of line and two, at the first and second nested level, of sh and,
// through its members, of sum, of flat and of the child of fold, whose choices "#
// Particles" flattens, and of slot, in a branch of a choice its sequence holds;
// nor, for a strict {open content} matching r, of open and, in its child's type,
// of openIn. It holds DecodeN and decodeN of its own k, DecodeOwn of its child and
// attribute of xs:precisionDecimal, DecodeOf of an element of type T, whose fields
// b's own Of declares again, DecodeKidI, whose child is of I, P's shape over
// xs:int, its branch structs aliased, DecodeNear, whose strict wildcard matches k
// and no declaration of shared.xsd, DecodeFar, whose strict wildcard matches those
// but r and l, each match of a complex type that reaches an imported
// PrecisionDecimal or matches r by a function deciding no child, DecodeVal of its
// own simple content extending xs:precisionDecimal, and DecodeN of shared.xsd's n,
// of xs:int, which reaches no PrecisionDecimal. Both packages type-check together,
// which each function withheld fails where b holds it.
func TestEmitFastPrecisionDecimalAliased(t *testing.T) {
	const (
		include     = `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/>`
		alternative = `<xs:choice><xs:any namespace="urn:s" processContents="strict"/><xs:element name="z" type="xs:int"/></xs:choice>`
		opened      = `<xs:openContent><xs:any namespace="urn:s" processContents="strict"/></xs:openContent><xs:sequence><xs:element name="z" type="xs:int"/></xs:sequence>`
		flattened   = `<xs:choice maxOccurs="2"><xs:any namespace="urn:s" processContents="strict"/><xs:element name="z" type="xs:int" maxOccurs="2"/></xs:choice>`
	)
	of := func(name, content string) string {
		return `<xs:element name="` + name + `" xmlns:s="urn:s"><xs:complexType>` + content + `</xs:complexType></xs:element>`
	}
	srcs, fast := generateShared(t, []schemaDoc{
		{location: "shared.xsd", targetNamespace: "urn:s", body: `<xs:element name="r" type="xs:precisionDecimal"/><xs:element name="n" type="xs:int"/>` +
			`<xs:element name="l"><xs:simpleType><xs:list itemType="xs:precisionDecimal"/></xs:simpleType></xs:element>` +
			`<xs:complexType name="T"><xs:sequence><xs:element name="c" type="xs:precisionDecimal"/></xs:sequence></xs:complexType>` +
			`<xs:element name="m"><xs:complexType><xs:sequence><xs:element name="t" type="T"/><xs:element name="s" type="S"/></xs:sequence></xs:complexType></xs:element>` +
			`<xs:complexType name="P"><xs:sequence><xs:choice><xs:element name="c" type="xs:precisionDecimal"/><xs:element name="d" type="xs:int"/></xs:choice></xs:sequence></xs:complexType>` +
			`<xs:complexType name="I"><xs:sequence><xs:choice><xs:element name="c" type="xs:int"/><xs:element name="d" type="xs:int"/></xs:choice></xs:sequence></xs:complexType>` +
			`<xs:element name="pi"><xs:complexType><xs:sequence><xs:element name="p" type="P"/><xs:element name="i" type="I"/></xs:sequence></xs:complexType></xs:element>` +
			`<xs:complexType name="S">` + simpleBody("xs:precisionDecimal", "") + `</xs:complexType><xs:element name="sv"><xs:complexType>` + simpleBody("xs:precisionDecimal", "") + `</xs:complexType></xs:element>`},
		{location: "a.xsd", body: include},
		{location: "b.xsd", body: include + `<xs:element name="k" type="xs:precisionDecimal"/>` +
			of("own", `<xs:sequence><xs:element name="c" type="xs:precisionDecimal"/></xs:sequence><xs:attribute name="d" type="xs:precisionDecimal"/>`) +
			of("near", `<xs:sequence><xs:any namespace="##local" processContents="strict"/></xs:sequence>`) +
			of("far", `<xs:sequence><xs:any namespace="urn:s" notQName="s:r s:l"/></xs:sequence>`) +
			of("ref", `<xs:sequence><xs:element ref="s:r"/></xs:sequence>`) +
			of("refL", `<xs:sequence><xs:element ref="s:l"/></xs:sequence>`) +
			of("kid", `<xs:sequence><xs:element name="c" type="s:T"/></xs:sequence>`) +
			of("kidP", `<xs:sequence><xs:element name="c" type="s:P"/></xs:sequence>`) +
			of("kidI", `<xs:sequence><xs:element name="c" type="s:I"/></xs:sequence>`) +
			`<xs:complexType name="D"><xs:sequence><xs:element name="c" type="s:T" xmlns:s="urn:s"/></xs:sequence></xs:complexType>` +
			of("deep", `<xs:sequence><xs:element name="c" type="D"/></xs:sequence>`) +
			`<xs:element name="of" type="s:T" xmlns:s="urn:s"/>` +
			of("val", simpleBody("xs:precisionDecimal", "")) +
			of("sub", `<xs:sequence><xs:element name="c" type="s:S"/></xs:sequence>`) +
			of("wild", `<xs:sequence>`+strictAny+`</xs:sequence>`) +
			of("alt", alternative) +
			of("seq", `<xs:sequence><xs:element name="c" type="xs:int"/>`+strictAny+`</xs:sequence>`) +
			of("line", `<xs:sequence><xs:element name="c"><xs:complexType>`+alternative+`</xs:complexType></xs:element></xs:sequence>`) +
			of("two", `<xs:sequence><xs:element name="c"><xs:complexType><xs:sequence><xs:element name="v" type="V"/></xs:sequence></xs:complexType></xs:element></xs:sequence>`) +
			`<xs:element name="sh" type="V"/><xs:element name="sm" type="V" substitutionGroup="sh"/>` +
			`<xs:complexType name="V">` + alternative + `<xs:attribute name="k" type="xs:int"/></xs:complexType>` +
			of("sum", `<xs:sequence><xs:element ref="sh"/></xs:sequence>`) +
			of("flat", flattened) +
			of("open", opened) +
			of("openIn", `<xs:sequence><xs:element name="c"><xs:complexType>`+opened+`</xs:complexType></xs:element></xs:sequence>`) +
			of("fold", `<xs:sequence><xs:element name="c"><xs:complexType>`+flattened+`</xs:complexType></xs:element></xs:sequence>`) +
			of("slot", `<xs:sequence><xs:choice><xs:element name="c" type="V"/><xs:element name="d" type="xs:int"/></xs:choice></xs:sequence>`)},
	}, []string{"a.xsd", "b.xsd"})
	assertLines(t, "b's file", srcs[1], []string{"type R = a.R", "type L = a.L", "type T = a.T", "type M = a.M", "type S = a.S", "type Sv = a.Sv", "type P = a.P", "type I = a.I", "type K PrecisionDecimal", "type PrecisionDecimal struct {"}, nil)
	var withheld []string
	for _, n := range []string{"R", "L", "M", "Ref", "RefL", "Kid", "KidP", "Deep", "Wild", "Sv", "Sub", "Alt", "Seq", "Line", "Two", "Sh", "Sum", "Flat", "Open", "OpenIn", "Fold", "Slot"} {
		withheld = append(withheld, "func Decode"+n+"(", "func decode"+n+"(")
	}
	assertLines(t, "b's fast file", fast[1], []string{
		"func DecodeK(data []byte) (K, error) {",
		"func decodeK(lexical []byte) (K, error) {",
		"func DecodeOwn(data []byte) (Own, error) {",
		"func DecodeOf(data []byte) (Of, error) {",
		"func DecodeKidI(data []byte) (KidI, error) {",
		"func DecodeNear(data []byte) (Near, error) {",
		"func DecodeFar(data []byte) (Far, error) {",
		undecidedMatch("M"), undecidedMatch("Pi"), undecidedMatch("Sv"), undecidedMatch("Kid"), undecidedMatch("Alt"), undecidedMatch("Wild"),
		"\t_, ok := decodeKidI(r, n)",
		"func DecodeVal(data []byte) (Val, error) {",
		"func DecodeN(data []byte) (N, error) {",
	}, withheld)
}

// TestEmitFastRawHoldAliased pins what the raw hold of a package importing
// shared.xsd's declarations from an earlier target decides, c's z being of
// xs:anyType: in each row c keeps DecodeZ, with the row's lines, and both
// packages type-check together. pd, of xs:precisionDecimal, whose decodePd would
// fill a's Pd with c's PrecisionDecimal, is refused by name, and i, of xs:int,
// decided; and y, whose content would fill a's Y so, is a match whose function
// decides no child, so that a child naming it is left to codec.Decode. The first
// two rows' type checks fail where unit.unwithheld leaves the hold as it is, or
// closes a fast function's matches without it.
func TestEmitFastRawHoldAliased(t *testing.T) {
	const z = `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/><xs:element name="z" type="xs:anyType"/>`
	const pd, i = `<xs:element name="pd" type="xs:precisionDecimal"/>`, `<xs:element name="i" type="xs:int"/>`
	refused := func(names string) string {
		return "func admitsRawChild(n *xmltree.StartElement) bool {\n\treturn !(slices.Contains([][2]string{" + names + "}, [2]string{n.Name().Space(), n.Name().Local()}))\n}"
	}
	for _, tc := range []struct {
		name, shared, c string
		lines, absent   []string
	}{
		{"a match of xs:precisionDecimal", pd + i, z, []string{refused(`{"urn:s", "pd"}`), "\t\tif _, err := decodeI(content); err != nil {"}, []string{"decodePd("}},
		{"a match of a complex type holding one", `<xs:element name="y"><xs:complexType><xs:sequence>` + pd + `</xs:sequence></xs:complexType></xs:element>` + i, z, []string{undecidedMatch("Y"), "\t\treturn holdMatch(r, n, parent, matchY)"}, nil},
		// c's own x reaches rawContent through e, and is a match still.
		{"a match that calls rawContent", pd, z + `<xs:element name="x"><xs:complexType><xs:sequence><xs:element name="e"/></xs:sequence></xs:complexType></xs:element>`, []string{refused(`{"urn:s", "pd"}`), "func DecodeX(data []byte) (X, error) {", "\t_, ok := decodeX(r, n, parent)"}, []string{"decodePd("}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, fast := generateShared(t, []schemaDoc{
				{location: "shared.xsd", targetNamespace: "urn:s", body: tc.shared},
				{location: "a.xsd", body: `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/>`},
				{location: "c.xsd", body: tc.c},
			}, []string{"a.xsd", "c.xsd"})
			assertLines(t, "c's fast file", fast[1], append([]string{"func DecodeZ(data []byte) (Z, error) {"}, tc.lines...), tc.absent)
		})
	}
}

// TestEmitFastUnionItemsAliased pins a list of a union, and simple content of
// one, whose types a package imports from an earlier target, each row's two
// packages type-checking together. In the first, b takes shared.xsd's types from
// a and declares its own PrecisionDecimal for k. Its lax {attribute wildcard}
// checks h, a list of U, whose variants b converts to, and leaves hp, a list of
// UP, whose variant over a's PrecisionDecimal b's own does not convert to,
// undecided; and b holds neither DecodeN nor decodeN of lp, a list of UP, and no
// DecodeN of sp, simple content of it. It holds that of lf, a list of U fixed to a
// {value} of each variant, whose stage names a's. The type check fails on a match of hp. In
// the second, U's members are builtin, so its variants belong to no document;
// TestDecodeFlagged of internal/fastpath/importedunions holds its shape to
// codec.Decode. The type check fails where b declares no alias of them.
func TestEmitFastUnionItemsAliased(t *testing.T) {
	const (
		imports   = `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/>`
		w         = `<xs:element name="w"><xs:complexType><xs:anyAttribute processContents="lax"/></xs:complexType></xs:element>`
		listsOfU  = `<xs:simpleType name="L"><xs:list itemType="U"/></xs:simpleType><xs:element name="l" type="L"/><xs:attribute name="h" type="L"/>`
		undecided = "\t\t\t\t\tcase [2]string{xsiNamespace, \"type\"}, [2]string{xsiNamespace, \"nil\"}"
	)
	matched := []string{"func DecodeW(data []byte) (W, error) {", "func decodeWAnyAttribute(lexical []byte) ([]U, error) {", "func DecodeL(data []byte) (L, error) {"}
	for _, tc := range []struct {
		name, shared, b       string
		aLines, lines, absent []string
	}{
		{name: "named members",
			shared: `<xs:simpleType name="N"><xs:restriction base="xs:int"/></xs:simpleType>` +
				`<xs:simpleType name="D"><xs:restriction base="xs:date"/></xs:simpleType><xs:simpleType name="P"><xs:restriction base="xs:precisionDecimal"/></xs:simpleType>` +
				`<xs:simpleType name="U"><xs:union memberTypes="D N"/></xs:simpleType><xs:simpleType name="UP"><xs:union memberTypes="N P"/></xs:simpleType>` + listsOfU +
				`<xs:simpleType name="LP"><xs:list itemType="UP"/></xs:simpleType><xs:element name="lp" type="LP"/><xs:attribute name="hp" type="LP"/>` +
				`<xs:element name="s"><xs:complexType>` + simpleBody("U", "") + `</xs:complexType></xs:element><xs:element name="sp"><xs:complexType>` + simpleBody("UP", "") + `</xs:complexType></xs:element>` +
				`<xs:element name="lf" type="L" fixed="2001-01-01Z 1"/>`,
			b:      `<xs:element name="k" type="xs:precisionDecimal"/>`,
			aLines: []string{"func DecodeLp(data []byte) (Lp, error) {", "func DecodeSp(data []byte) (Sp, error) {"},
			lines:  append([]string{"func DecodeS(data []byte) (S, error) {", "func DecodeLf(data []byte) (Lf, error) {", undecided + ", [2]string{\"urn:s\", \"hp\"}:"}, matched...),
			absent: []string{"func DecodeLp(", "func decodeLp(", "func DecodeSp(", "UP"}},
		{name: "builtin members",
			shared: `<xs:simpleType name="U"><xs:union memberTypes="xs:int xs:boolean"/></xs:simpleType>` + listsOfU,
			lines:  append([]string{undecided + ":"}, matched...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, fast := generateShared(t, []schemaDoc{
				{location: "shared.xsd", targetNamespace: "urn:s", body: tc.shared},
				{location: "a.xsd", body: imports},
				{location: "b.xsd", body: imports + tc.b + w},
			}, []string{"a.xsd", "b.xsd"})
			assertLines(t, "a's fast file", fast[0], tc.aLines, nil)
			assertLines(t, "b's fast file", fast[1], tc.lines, tc.absent)
		})
	}
}

// TestEmitFastImports pins the import gate's other side: a function importing
// the standard library and xsderr is emitted, each path once and sorted.
func TestEmitFastImports(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="b" type="xs:boolean"/><xs:element name="c" type="xs:boolean"/></xs:schema>`)
	emitter := fixedEmitter{boolFunction(t), []string{"unicode/utf8", "github.com/kud360/goxsd8/xsderr"}}
	src := fastSource(t, schema, value.Override(strict.New(), emitterBackend{"boolean", emitter}))
	if want := []byte("import (\n\t\"bytes\"\n\t\"errors\"\n\t\"fmt\"\n\t\"github.com/kud360/goxsd8/parser/xmltree\"\n\t\"github.com/kud360/goxsd8/xsderr\"\n\t\"io\"\n\t\"slices\"\n\t\"unicode/utf8\"\n)\n"); !bytes.Contains(src, want) {
		t.Errorf("xsd_fast_gen.go holds no import block\n%s\nin:\n%s", want, src)
	}
}

// TestEmitFastWildcard pins the wildcardContent fastFunction admits, the
// admission TestEmitFastNone's wildcard rows each break one condition of:
// each row's o, a sequence of one strict wildcard but in the rows whose names
// say lax, skip, alternative, a choice of one wildcard, or open content,
// under strict's backend gets its DecodeO, holding the row's lines and none
// of its absent ones, type-checking with xsd_gen.go. A lax wildcard holds a
// child no match names raw, refusing every other top-level declaration's name
// but one it attributes that rawFollowed reports, with a match or none; on a
// named base it is decided as a strict one, by its matches and the
// declarations whose child it holds raw alone; and a skip wildcard holds
// every child raw, with no match and no refused name where its Matcher
// attributes every one. A match is a top-level declaration the Matcher
// attributes to the wildcard, so the notQName row holds no case for s; two
// wrappers of the same matches decide a child by one function; a list
// of xs:ID is a match, its decodeN a listRoot's; a match's decodeN is
// reserved ahead of every staged function, so o's staged function for q,
// whose candidate is decodeOQ, is decodeOQ2; and a match's decodeN is
// rendered once however many entries reach it, so the rows whose string or
// list declaration gets a root entry as well, ahead of o and behind it, or
// which a second wrapper matches too, hold it once, the duplicate failing the
// type check.
func TestEmitFastWildcard(t *testing.T) {
	const (
		decode  = "func DecodeO(data []byte) (O, error) {"
		raw     = "func rawElement(n *xmltree.StartElement) AnyElement {"
		leaf    = "func leafContent(r nodeReader, n *xmltree.StartElement) (content []byte, ok bool) {"
		rawed   = "func rawContent(r nodeReader, n *xmltree.StartElement, parent idElement) (AnyType, bool) {"
		skipped = "func rawSkipped(r nodeReader, n *xmltree.StartElement) (AnyType, bool) {"
		match   = "\t\t\tcase depth == 1 && match == -1 && admitsOAny(n):\n\t\t\t\tmatch = 1\n\t\t\t\ts, ok := decodeOAny(r, n, self)\n\t\t\t\tif !ok {\n\t\t\t\t\treturn zero, errUndecided\n\t\t\t\t}\n\t\t\t\tv.Any = s"
		matchI  = "\tcase [2]string{\"\", \"i\"}:\n\t\tcontent, ok := leafContent(r, n)\n\t\tif !ok {\n\t\t\treturn zero, false\n\t\t}\n\t\ts, err := decodeI(content)"
		laxRaw  = "\t\t\tcase depth == 1 && match == -1:\n\t\t\t\tif slices.Contains([][2]string{{\"\", \"o\"}}, [2]string{n.Name().Space(), n.Name().Local()}) {\n\t\t\t\t\treturn zero, errUndecided\n\t\t\t\t}\n\t\t\t\tfor _, a := range n.Attributes() {\n\t\t\t\t\tname := [2]string{a.Name().Space(), a.Name().Local()}\n\t\t\t\t\tif name[0] == xsiNamespace && name[1] != \"schemaLocation\" && name[1] != \"noNamespaceSchemaLocation\" {\n\t\t\t\t\t\treturn zero, errUndecided\n\t\t\t\t\t}\n\t\t\t\t}\n\t\t\t\tmatch = 0\n\t\t\t\tv.Any = rawElement(n)"
	)
	// admits is o's wildcard's name test, a wrapper's of its matches alone.
	admits := func(test string) string {
		return "func admitsOAny(n *xmltree.StartElement) bool {\n\treturn " + test + "\n}"
	}
	const matchesIO = `slices.Contains([][2]string{{"", "i"}, {"", "o"}}, [2]string{n.Name().Space(), n.Name().Local()})`
	// heldDecl declares f, of xs:anyType itself, and a type DecodeF.
	const heldDecl = `<xs:element name="f"/><xs:element name="decodeF" type="xs:IDREF"/>`
	eachOther := [2]string{
		`<xs:element name="x"><xs:complexType><xs:sequence><xs:any minOccurs="0" notQName="x"/></xs:sequence></xs:complexType></xs:element>`,
		`<xs:element name="y"><xs:complexType><xs:sequence><xs:any minOccurs="0" notQName="y"/></xs:sequence></xs:complexType></xs:element>`,
	}
	mutual := []string{"func DecodeX(data []byte) (X, error) {", "func DecodeY(data []byte) (Y, error) {", "\t\treturn holdMatch(r, n, parent, matchX)", "\t\treturn holdMatch(r, n, parent, matchY)"}
	wrapper := func(name string) string {
		return `<xs:element name="` + name + `"><xs:complexType><xs:sequence>` + strictAny + `</xs:sequence></xs:complexType></xs:element>`
	}
	for _, tc := range []struct {
		name, body    string
		lines, absent []string
		once          []string
	}{
		{"ID match", idDecl + wrapper("o"), []string{decode, raw, match, matchI, admits(matchesIO), "func decodeI(lexical []byte) (I, error) {"}, []string{"func DecodeI(", "decodeO(content)"}, nil},
		{"notQName", `<xs:element name="s" type="xs:string"/>` + idDecl + `<xs:element name="o"><xs:complexType><xs:sequence><xs:any processContents="strict" notQName="s"/></xs:sequence></xs:complexType></xs:element>`, []string{decode, match, matchI, admits(matchesIO), "func DecodeS(data []byte) (S, error) {"}, []string{`case [2]string{"", "s"}`}, nil},
		{"root before and after", `<xs:element name="a" type="xs:string"/>` + wrapper("o") + `<xs:element name="z" type="xs:string"/>`, []string{decode, "func DecodeA(data []byte) (A, error) {", "func DecodeZ(data []byte) (Z, error) {"}, nil, []string{"func decodeA(", "func decodeZ("}},
		{"list of ID match", restrictList("xs:ID", "") + wrapper("o"), []string{decode, match, "\tcase [2]string{\"\", \"l\"}:\n\t\tcontent, ok := leafContent(r, n)\n\t\tif !ok {\n\t\t\treturn zero, false\n\t\t}\n\t\ts, err := decodeL(content)", "func decodeL(lexical []byte) (L, error) {", "func nextItem(lexical []byte) (item, rest []byte) {"}, []string{"func DecodeL("}, nil},
		{"list root after", wrapper("o") + restrictList("xs:int", ""), []string{decode, "func DecodeL(data []byte) (L, error) {"}, nil, []string{"func decodeL("}},
		{"match name reserved", elementOnlyDecl("", `<xs:element name="q"><xs:simpleType><xs:restriction base="xs:int"><xs:maxInclusive value="5"/></xs:restriction></xs:simpleType></xs:element>`, "") + `<xs:element name="oQ" type="xs:ID"/>` + wrapper("w"), []string{"func DecodeW(data []byte) (W, error) {", "func decodeOQ(lexical []byte) (OQ, error) {", "func decodeOQ2(lexical []byte) (int32, error) {"}, nil, []string{"func decodeOQ("}},
		// r's raw hold decides a child oQ by the same reserved function: a
		// fastFunc.leafMatches without the hold's gives o's staged one the name.
		{"raw hold match name reserved", elementOnlyDecl("", `<xs:element name="q"><xs:simpleType><xs:restriction base="xs:int"><xs:maxInclusive value="5"/></xs:restriction></xs:simpleType></xs:element>`, "") + `<xs:element name="oQ" type="xs:ID"/><xs:element name="r"/>`, []string{"func DecodeR(data []byte) (R, error) {", "func decodeOQ(lexical []byte) (OQ, error) {", "func decodeOQ2(lexical []byte) (int32, error) {"}, nil, []string{"func decodeOQ("}},
		// o reaches rawContent through its match x alone, DecodeX being withheld
		// by a type of that name: callsRawContent reading o's own content alone
		// renders none.
		{"match that calls rawContent", `<xs:element name="x"><xs:complexType><xs:sequence><xs:element name="e"/></xs:sequence></xs:complexType></xs:element><xs:element name="decodeX" type="xs:IDREF"/>` + `<xs:element name="o"><xs:complexType><xs:sequence><xs:any notQName="o"/></xs:sequence></xs:complexType></xs:element>`, []string{decode, rawed}, []string{"func DecodeX("}, nil},
		{"two wrappers", idDecl + wrapper("o") + wrapper("p"), []string{decode, "func DecodeP(data []byte) (P, error) {"}, nil, []string{"func decodeI(", "func rawElement(", "\tcase [2]string{\"\", \"i\"}:"}},
		// x and y are matches of each other's wildcard, whichever comes first:
		// admissionOf starting from no declaration in place of every one leaves
		// neither one.
		{"matches of each other", eachOther[0] + eachOther[1], mutual, nil, []string{"func matchX(", "func matchY(", "func holdMatch("}},
		{"matches of each other, reversed", eachOther[1] + eachOther[0], mutual, nil, []string{"func matchX(", "func matchY(", "func holdMatch("}},
		// y is a match of x's wildcard alone, x's of o's, and no DecodeX stands
		// beside the type of that name: reachedMatches listing the matches of o's
		// own content alone renders no matchY.
		{"match of a match", `<xs:element name="o"><xs:complexType><xs:sequence><xs:any notQName="o y decodeX"/></xs:sequence></xs:complexType></xs:element>` +
			`<xs:element name="x"><xs:complexType><xs:sequence><xs:any notQName="o x decodeX"/></xs:sequence></xs:complexType></xs:element><xs:element name="decodeX" type="xs:IDREF"/>` +
			`<xs:element name="y"><xs:complexType><xs:sequence><xs:element name="c" type="xs:int"/></xs:sequence></xs:complexType></xs:element>`,
			[]string{decode, "\t\treturn holdMatch(r, n, parent, matchY)"}, []string{"func DecodeX("}, []string{"func matchX(", "func matchY("}},
		// as is dropped in a first round, which admits m, a match of o's: a second
		// that forgets every type leaves m's T and rT's two, each with a decode
		// function of its own, since T reaches itself.
		{"a type that reaches itself, a match and a child", chainDecls[3] + `<xs:complexType name="T"><xs:sequence><xs:element name="t" type="T" minOccurs="0"/></xs:sequence></xs:complexType><xs:element name="m" type="T"/>` + mutualRoot("T") + wrapper("o"),
			[]string{decode, "func DecodeRT(data []byte) (RT, error) {", "\t\treturn holdMatch(r, n, parent, matchM)", "func decodeT(r nodeReader, n *xmltree.StartElement) (T, bool) {"}, []string{"func decodeT2(r nodeReader, n *xmltree.StartElement) (T, bool) {"}, nil},
		{"lax", idDecl + elementOnlyDecl("", laxOther, ""), []string{decode, match, matchI, admits(`slices.Contains([][2]string{{"", "i"}}, [2]string{n.Name().Space(), n.Name().Local()})`), laxRaw, "\t\t\tcase 0:\n\t\t\t\tv.Any.Content.Text = string(content)"}, nil, nil},
		{"lax no match", elementOnlyDecl("", laxOther, ""), []string{decode, "\t\t\tcase depth == 1 && match == -1:\n\t\t\t\tif slices.Contains([][2]string{{\"\", \"o\"}}, [2]string{n.Name().Space(), n.Name().Local()}) {"}, []string{"func decodeI("}, nil},
		{"lax named base", idDecl + laxBase + `<xs:element name="o">` + laxRestriction + `</xs:element>`, []string{decode, match, matchI, admits(matchesIO)}, []string{"case depth == 1 && match == -1:\n"}, nil},
		{"skip", idDecl + elementOnlyDecl("", `<xs:any processContents="skip"/>`, ""), []string{decode, "\t\t\tcase depth == 1 && match == -1:\n\t\t\t\tmatch = 0\n\t\t\t\tv.Any = rawElement(n)", "\t\t\tcase 0:\n\t\t\t\tv.Any.Content.Text = string(content)"}, []string{"func decodeI(", "admitsOAny("}, nil},
		// Each wildcard alternative alone in its schema, so that every helper its
		// decode function calls is one that function renders: dropping
		// decodeMatches' setting of wildcards and matched fails the first's type
		// check, holdsRaw's arm of a laxWildcard the second's, and
		// wildcardFunction's setting of skipped the third's. The second's raw
		// hold has o itself as a match, whose holdMatch calls rawSkipped.
		{"strict alternative", `<xs:element name="s" type="xs:string"/>` + choiceDecl("", strictOther, ""), []string{decode, raw, leaf, "\t\t\tcase depth == 1 && particle == -1 && admitsOAny(n):", admits(`slices.Contains([][2]string{{"", "s"}}, [2]string{n.Name().Space(), n.Name().Local()})`)}, []string{rawed, skipped}, []string{"func decodeS("}},
		{"lax alternative", choiceDecl("", laxOther, ""), []string{decode, raw, rawed, skipped, "\t\t\tcase depth == 1 && particle == -1 && admitsOAny(n):", admits(`!(slices.Contains([][2]string{{"", "o"}}, [2]string{n.Name().Space(), n.Name().Local()}))`)}, []string{leaf}, nil},
		{"skip alternative", choiceDecl("", `<xs:any processContents="skip"/>`, ""), []string{decode, raw, skipped, "\t\t\tcase depth == 1 && particle == -1:"}, []string{leaf, rawed}, nil},
		// The last three hold f's child raw, its own DecodeF, which calls
		// rawContent too, withheld by a type of that name: dropping holdsRaw's
		// arm of a namedWildcard fails the first two's type check. The wrapper
		// calls no rawContent.
		{"strict alternative holding a name", heldDecl + choiceDecl("", strictOther, ""), []string{decode, raw, rawed, skipped, "\t\t\tcase depth == 1 && particle == -1 && admitsOAny(n):", admits(`slices.Contains([][2]string{{"", "f"}}, [2]string{n.Name().Space(), n.Name().Local()})`)}, []string{"func DecodeF(", leaf}, nil},
		{"strict open content holding a name", heldDecl + `<xs:element name="o"><xs:complexType><xs:openContent>` + strictOther + `</xs:openContent><xs:sequence><xs:element name="c" type="xs:int"/></xs:sequence></xs:complexType></xs:element>`, []string{decode, raw, rawed, skipped}, []string{"func DecodeF("}, nil},
		{"strict wrapper holding a name", heldDecl + elementOnlyDecl("", strictOther, ""), []string{decode, raw, "\t\t\tcase depth == 1 && match == -1:\n\t\t\t\tif !slices.Contains([][2]string{{\"\", \"f\"}}, [2]string{n.Name().Space(), n.Name().Local()}) {\n\t\t\t\t\treturn zero, errUndecided\n\t\t\t\t}\n\t\t\t\tfor _, a := range n.Attributes() {", "\t\t\tcase 0:\n\t\t\t\tv.Any.Content.Text = string(content)"}, []string{"func DecodeF(", leaf, rawed, skipped}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			assertLines(t, fastFileName, fast, tc.lines, tc.absent)
			for _, fn := range tc.once {
				if n := strings.Count(fast, fn); n != 1 {
					t.Errorf("%s holds %q %d times, want once:\n%s", fastFileName, fn, n, fast)
				}
			}
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestGenerateWildcardGrowth pins that xsd_fast_gen.go grows with a schema of n
// top-level elements whose wildcards each match every one, and not with its
// square: at twice as many elements it is at most 2.5 times its size. A wrapper's
// DecodeN rendering a case for each match fails the two wrapper rows, and a start
// case rendering its name test in place, not calling the function every wildcard
// of one test shares, the two strict ones.
func TestGenerateWildcardGrowth(t *testing.T) {
	const leaf = `<xs:element name="a" type="xs:string"/>`
	for _, tc := range []struct{ name, particles string }{
		{"strict wrapper", `<xs:any/>`},
		{"strict sequence", leaf + `<xs:any minOccurs="0" maxOccurs="unbounded"/>`},
		{"lax sequence", leaf + `<xs:any minOccurs="0" maxOccurs="unbounded" processContents="lax"/>`},
		{"lax wrapper", `<xs:any processContents="lax"/>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			size := func(n int) int {
				var body strings.Builder
				for i := range n {
					fmt.Fprintf(&body, `<xs:element name="e%d"><xs:complexType><xs:sequence>%s</xs:sequence></xs:complexType></xs:element>`, i, tc.particles)
				}
				schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="s" type="xs:string"/>`+body.String()+`</xs:schema>`)
				dir := filepath.Join(moduleTempDir(t), "p")
				generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()})
				return len(read(t, filepath.Join(dir, fastFileName)))
			}
			if once, twice := size(100), size(200); 2*twice > 5*once {
				t.Errorf("%s holds %d bytes for 100 elements and %d for 200, want at most 2.5 times as many", fastFileName, once, twice)
			}
		})
	}
}

// TestReachedMatches holds reachedMatches to a walk that reads every name of
// every set, over seeded schemas of 1 to 30 declarations, each a match or not
// and withheld or not, and each holding up to two wildcards that match from none
// to all of them, one set of matches standing at several.
func TestReachedMatches(t *testing.T) {
	r := rand.New(rand.NewPCG(5028, 1))
	for range 3000 {
		n := 1 + r.IntN(30)
		var e emitter
		var sets []matchSet
		for range 1 + r.IntN(6) {
			var s matchSet
			density := r.Float64()
			for i := range n {
				if r.Float64() < density {
					s.complex = append(s.complex, wildcardMatch{position: i, content: complexMatch{}})
				}
			}
			s.complex = e.shared(s.complex)
			sets = append(sets, s)
		}
		branches := func() []choiceBranch {
			var children []contentParticle
			for range r.IntN(3) {
				children = append(children, wildcardChild{decision: namedWildcard{matches: sets[r.IntN(len(sets))]}})
			}
			return []choiceBranch{{children: children}}
		}
		var all []matchedDecl
		for i := range n {
			if r.IntN(8) > 0 {
				all = append(all, matchedDecl{position: i, below: contentBelow(choiceContent{branches: branches()}, ""), withheld: r.IntN(8) == 0})
			}
		}
		content := choiceContent{branches: branches()}
		called := calledMatches(content, contentBelow(content, ""))
		reached := make(map[int]bool)
		var walk func(sets []matchSet)
		walk = func(sets []matchSet) {
			for _, s := range sets {
				for _, m := range s.complex {
					for _, d := range all {
						if d.position != m.position || reached[d.position] {
							continue
						}
						reached[d.position] = true
						if !d.withheld {
							walk(childMatches(d.below))
						}
					}
				}
			}
		}
		walk(called)
		var want, got []int
		for _, d := range all {
			if reached[d.position] {
				want = append(want, d.position)
			}
		}
		for _, d := range reachedMatches(called, all) {
			got = append(got, d.position)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("reachedMatches gives the declarations at %v, want %v", got, want)
		}
	}
}

// TestSharedMatches pins that emitter.shared gives two sets of the same
// complexMatches one slice, by which reachedMatches reads them once, and two of
// others each its own: at no text between two positions of its key, 1 and 23 get
// the slice of 1, 2 and 3.
func TestSharedMatches(t *testing.T) {
	set := func(positions ...int) []wildcardMatch {
		var matches []wildcardMatch
		for _, p := range positions {
			matches = append(matches, wildcardMatch{position: p, content: complexMatch{}})
		}
		return matches
	}
	var e emitter
	first := e.shared(set(1, 2, 3))
	if again := e.shared(set(1, 2, 3)); &again[0] != &first[0] {
		t.Error("shared gives 1, 2 and 3 a second slice, want the first")
	}
	if other := e.shared(set(1, 23)); !slices.Equal(other, set(1, 23)) {
		t.Errorf("shared gives 1 and 23 the slice %v, want their own", other)
	}
}
