package codegen

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/loader"
	xsdparser "github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
)

// fastGoldens are the committed golden packages of the fast emission, each
// under internal/fastpath, holding the schema document <package>.xsd, whose
// differential_test.go holds its functions to codec.Decode.
var fastGoldens = []string{"boolean", "integers"}

// TestFastGolden byte-compares what Generate and emitFast write for each
// golden package's schema document, on strict's backend, with the xsd_gen.go
// and xsd_fast_gen.go committed there (the codec.TestDecodeReadmeOrder
// pattern), and with -update rewrites them first.
func TestFastGolden(t *testing.T) {
	for _, pkg := range fastGoldens {
		golden := filepath.Join("internal", "fastpath", pkg)
		document := pkg + ".xsd"
		schema, err := xsdparser.Parse(document, xsdparser.WithResolver(loader.Dir(golden)))
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(moduleTempDir(t), pkg)
		fast, err := emitFast(schema, strict.New(), pkg, dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range []struct {
			name string
			got  []byte
		}{
			{fileName, generateOne(t, Target{Schema: schema, Dir: dir, Package: pkg})},
			{fastFileName, fast},
		} {
			path := filepath.Join(golden, file.name)
			if *update {
				if err := os.WriteFile(path, file.got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(file.got, want) {
				t.Errorf("codegen writes for %s, which %s must hold byte for byte:\n%s", document, path, file.got)
			}
		}
	}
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

// fixedEmitter answers every target with fn and imports, ok exactly when fn is
// not empty.
type fixedEmitter struct {
	fn      string
	imports []string
}

func (e fixedEmitter) Emit(reflect.Type) (string, []string, bool) {
	return e.fn, e.imports, e.fn != ""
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
// a gate of its doc per row: emitFast returns nil source for a schema holding
// only such declarations.
func TestEmitFastNone(t *testing.T) {
	const b = `<xs:element name="b" type="xs:boolean"/>`
	fn := boolFunction(t)
	for _, tc := range []struct {
		name, body string
		backend    value.Backend
	}{
		{"abstract", `<xs:element name="b" type="xs:boolean" abstract="true"/>`, strict.New()},
		{"fixed", `<xs:element name="b" type="xs:boolean" fixed="true"/>`, strict.New()},
		{"default", `<xs:element name="b" type="xs:boolean" default="true"/>`, strict.New()},
		{"unique", `<xs:element name="b" type="xs:boolean"><xs:unique name="u"><xs:selector xpath="."/><xs:field xpath="."/></xs:unique></xs:element>`, strict.New()},
		{"key", `<xs:element name="b" type="xs:boolean"><xs:key name="k"><xs:selector xpath="."/><xs:field xpath="."/></xs:key></xs:element>`, strict.New()},
		{"keyref", `<xs:element name="b" type="xs:boolean"><xs:keyref name="r" refer="k"><xs:selector xpath="."/><xs:field xpath="."/></xs:keyref></xs:element><xs:element name="c" type="xs:token"><xs:key name="k"><xs:selector xpath="."/><xs:field xpath="."/></xs:key></xs:element>`, strict.New()},
		{"governing types", `<xs:element name="t" type="xs:boolean"><xs:alternative test="@x" type="bt"/></xs:element><xs:simpleType name="bt"><xs:restriction base="xs:boolean"/></xs:simpleType>`, strict.New()},
		{"complex", `<xs:element name="c"><xs:complexType><xs:simpleContent><xs:extension base="xs:boolean"><xs:attribute name="x"/></xs:extension></xs:simpleContent></xs:complexType></xs:element>`, strict.New()},
		{"list", `<xs:element name="l"><xs:simpleType><xs:list itemType="xs:boolean"/></xs:simpleType></xs:element>`, strict.New()},
		{"union", `<xs:element name="u"><xs:simpleType><xs:union memberTypes="xs:boolean"/></xs:simpleType></xs:element>`, strict.New()},
		{"nil Emitter", b, emitterBackend{local: "boolean"}},
		{"string", `<xs:element name="s" type="xs:string"/>`, strict.New()},
		{"pattern", `<xs:element name="p"><xs:simpleType><xs:restriction base="xs:boolean"><xs:pattern value="true"/></xs:restriction></xs:simpleType></xs:element>`, strict.New()},
		{"assertion", `<xs:element name="a"><xs:simpleType><xs:restriction base="xs:boolean"><xs:assertion test="$value"/></xs:restriction></xs:simpleType></xs:element>`, strict.New()},
		{"target", `<xs:element name="k" type="xs:token"/>`, value.Override(strict.New(), emitterBackend{"string", fixedEmitter{fn, nil}})},
		{"Emit declines", b, value.Override(strict.New(), emitterBackend{"boolean", fixedEmitter{}})},
		{"foreign import", b, value.Override(strict.New(), emitterBackend{"boolean", fixedEmitter{fn, []string{"example.com/x"}}})},
		{"no function literal", b, value.Override(strict.New(), emitterBackend{"boolean", fixedEmitter{"parseB", nil}})},
		{"int enumeration", restrictInt(`<xs:enumeration value="1"/>`), strict.New()},
		{"int totalDigits", restrictInt(`<xs:totalDigits value="3"/>`), strict.New()},
		{"int minExclusive", restrictInt(`<xs:minExclusive value="0"/>`), strict.New()},
		{"int maxExclusive", restrictInt(`<xs:maxExclusive value="9"/>`), strict.New()},
		{"int assertion", restrictInt(`<xs:assertion test="$value gt 0"/>`), strict.New()},
		{"int pattern", restrictInt(`<xs:pattern value="[0-9]+"/>`), strict.New()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			src, err := emitFast(schema, tc.backend, "p", t.TempDir())
			if err != nil || src != nil {
				t.Errorf("emitFast = (%q, %v), want (nil, nil)", src, err)
			}
		})
	}
}

// restrictInt is an element i whose anonymous simple type restricts xs:int by
// facets.
func restrictInt(facets string) string {
	return `<xs:element name="i"><xs:simpleType><xs:restriction base="xs:int">` + facets + `</xs:restriction></xs:simpleType></xs:element>`
}

// TestEmitFastIntegerRestatements pins integerStagesOf's admissions beyond
// the builtins: a restriction of xs:int restating xs:integer's pattern or
// fractionDigits 0 still gets a fast function.
func TestEmitFastIntegerRestatements(t *testing.T) {
	for _, facets := range []string{`<xs:pattern value="[\-+]?[0-9]+"/>`, `<xs:fractionDigits value="0"/>`} {
		schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+restrictInt(facets)+`</xs:schema>`)
		src, err := emitFast(schema, strict.New(), "p", t.TempDir())
		if err != nil || !bytes.Contains(src, []byte("func decodeI(")) {
			t.Errorf("%s: emitFast = (%q, %v), want a source holding decodeI", facets, src, err)
		}
	}
}

// TestEmitFastFoldsBounds pins foldBound's folding: a bound's {value} reaches
// the fast file as its canonical integer, its whiteSpace collapsed and parsed
// by xs:decimal's Mapping.
func TestEmitFastFoldsBounds(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+restrictInt(`<xs:minInclusive value="-0"/><xs:maxInclusive value=" +0100 "/>`)+`</xs:schema>`)
	src, err := emitFast(schema, strict.New(), "p", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`compareInteger(normalized, "0") < 0`, `compareInteger(normalized, "100") > 0`} {
		if !bytes.Contains(src, []byte(want)) {
			t.Errorf("emitFast source holds no %s:\n%s", want, src)
		}
	}
}

// plusBackend is a value.Backend mapping name alone, with strict's xs:decimal
// Mapping but for a Canonical writing a + before strict's canonical form,
// which canonicalInteger does not match, or, where nilCanonical, a nil
// Canonical.
type plusBackend struct {
	name         xsd.QName
	nilCanonical bool
}

func (b plusBackend) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if typ != b.name {
		return value.Mapping{}, false
	}
	m, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"})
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
// which t's mapping folds to no canonical integer, answers ok false.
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
	if canonical, ok, err := foldBound(schema, b, st, eff[i]); canonical != "-32768" || !ok || err != nil {
		t.Errorf("foldBound(xs:short's minInclusive) = (%q, %v, %v), want (\"-32768\", true, nil)", canonical, ok, err)
	}
	i = slices.IndexFunc(eff, func(ef xsd.EffectiveFacet) bool { return ef.Facet().Kind() == xsd.FacetMaxInclusive })
	for _, b := range []value.Backend{b, value.Override(strict.New(), plusBackend{xsd.QName{Local: "t"}, true})} {
		if canonical, ok, err := foldBound(schema, b, st, eff[i]); ok || err != nil {
			t.Errorf("foldBound(t's maxInclusive) = (%q, %v, %v), want ok false and no error", canonical, ok, err)
		}
	}
}

// TestEmitFastImports pins the import gate's other side: a function importing
// the standard library and xsderr is emitted, each path once and sorted.
func TestEmitFastImports(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="b" type="xs:boolean"/><xs:element name="c" type="xs:boolean"/></xs:schema>`)
	emitter := fixedEmitter{boolFunction(t), []string{"unicode/utf8", "github.com/kud360/goxsd8/xsderr"}}
	src, err := emitFast(schema, value.Override(strict.New(), emitterBackend{"boolean", emitter}), "p", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if want := []byte("import (\n\t\"github.com/kud360/goxsd8/xsderr\"\n\t\"unicode/utf8\"\n)\n"); !bytes.Contains(src, want) {
		t.Errorf("emitFast source holds no import block\n%s\nin:\n%s", want, src)
	}
}
