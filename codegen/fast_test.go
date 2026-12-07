package codegen

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/internal/goshape"
	"github.com/kud360/goxsd8/loader"
	xsdparser "github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// fastGoldens are the committed golden packages of the fast emission, each
// under internal/fastpath, whose differential_test.go holds its functions to
// codec.Decode, and order's AppendOrder to codec.Append, each with the
// directory holding its schema document <package>.xsd: the package's own,
// but for order's, README's testdata/readme/order.xsd, read in place.
var fastGoldens = []struct{ pkg, documents string }{
	{"boolean", filepath.Join("internal", "fastpath", "boolean")},
	{"integers", filepath.Join("internal", "fastpath", "integers")},
	{"order", filepath.Join("..", "testdata", "readme")},
	{"toggles", filepath.Join("internal", "fastpath", "toggles")},
	{"readings", filepath.Join("internal", "fastpath", "readings")},
	{"pair", filepath.Join("internal", "fastpath", "pair")},
	{"uses", filepath.Join("internal", "fastpath", "uses")},
	{"occurs", filepath.Join("internal", "fastpath", "occurs")},
	{"lists", filepath.Join("internal", "fastpath", "lists")},
	{"bignums", filepath.Join("internal", "fastpath", "bignums")},
}

// TestFastGolden byte-compares the xsd_gen.go and xsd_fast_gen.go Generate
// writes for each golden package's schema document, Backend strict's, with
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
		generateOne(t, Target{Schema: schema, Dir: dir, Package: pkg, Backend: strict.New()})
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
// a gate of its doc per row: Generate writes no fast file for a schema holding
// only such declarations.
func TestEmitFastNone(t *testing.T) {
	const b = `<xs:element name="b" type="xs:boolean"/>`
	fn := boolFunction(t)
	for _, tc := range []struct {
		name, body string
		backend    value.Backend
	}{
		{"abstract", `<xs:element name="b" type="xs:boolean" abstract="true"/>`, strict.New()},
		{"nillable", `<xs:element name="b" type="xs:boolean" nillable="true"/>`, strict.New()},
		{"fixed", `<xs:element name="b" type="xs:boolean" fixed="true"/>`, strict.New()},
		{"default", `<xs:element name="b" type="xs:boolean" default="true"/>`, strict.New()},
		{"unique", `<xs:element name="b" type="xs:boolean"><xs:unique name="u"><xs:selector xpath="."/><xs:field xpath="."/></xs:unique></xs:element>`, strict.New()},
		{"key", `<xs:element name="b" type="xs:boolean"><xs:key name="k"><xs:selector xpath="."/><xs:field xpath="."/></xs:key></xs:element>`, strict.New()},
		{"keyref", `<xs:element name="b" type="xs:boolean"><xs:keyref name="r" refer="k"><xs:selector xpath="."/><xs:field xpath="."/></xs:keyref></xs:element><xs:element name="c" type="xs:token"><xs:key name="k"><xs:selector xpath="."/><xs:field xpath="."/></xs:key></xs:element>`, strict.New()},
		{"governing types", `<xs:element name="t" type="xs:boolean"><xs:alternative test="@x" type="bt"/></xs:element><xs:simpleType name="bt"><xs:restriction base="xs:boolean"/></xs:simpleType>`, strict.New()},
		{"complex", `<xs:element name="c"><xs:complexType><xs:simpleContent><xs:extension base="xs:boolean"><xs:attribute name="x"/></xs:extension></xs:simpleContent></xs:complexType></xs:element>`, strict.New()},
		{"list pattern", restrictList("xs:int", `<xs:pattern value="1"/>`), strict.New()},
		{"list enumeration", restrictList("xs:int", `<xs:enumeration value="1"/>`), strict.New()},
		{"list assertion", restrictList("xs:int", `<xs:assertion test="count($value) gt 0"/>`), strict.New()},
		{"list length overflows", restrictList("xs:int", `<xs:length value="99999999999999999999"/>`), strict.New()},
		{"list of restricted string", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType><xs:restriction base="xs:string"/></xs:simpleType></xs:list></xs:simpleType></xs:element>`, strict.New()},
		{"list of token", restrictList("xs:token", ""), strict.New()},
		{"list of union", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType><xs:union memberTypes="xs:boolean"/></xs:simpleType></xs:list></xs:simpleType></xs:element>`, strict.New()},
		{"NMTOKENS", `<xs:element name="l" type="xs:NMTOKENS"/>`, strict.New()},
		{"list nil Emitter", restrictList("xs:boolean", ""), emitterBackend{local: "boolean"}},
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
		{"string leaf nil Emitter", elementOnlyDecl("", child, attribute), value.Override(strict.New(), emitterBackend{local: "string"})},
		{"string leaf Emit declines", elementOnlyDecl("", child, attribute), value.Override(strict.New(), emitterBackend{"string", fixedEmitter{}})},
		{"string leaf foreign import", elementOnlyDecl("", child, attribute), value.Override(strict.New(), emitterBackend{"string", fixedEmitter{stringFunction(t), []string{"example.com/x"}}})},
		{"string leaf no function literal", elementOnlyDecl("", child, attribute), value.Override(strict.New(), emitterBackend{"string", fixedEmitter{"parseS", nil}})},
		{"abstract type", `<xs:element name="o" type="T"/><xs:complexType name="T" abstract="true"><xs:sequence>` + child + `</xs:sequence>` + attribute + `</xs:complexType>`, strict.New()},
		{"mixed", elementOnlyDecl(` mixed="true"`, child, attribute), strict.New()},
		{"assertion on complex", elementOnlyDecl("", child, attribute+`<xs:assert test="true()"/>`), strict.New()},
		{"attribute wildcard", elementOnlyDecl("", child, attribute+`<xs:anyAttribute/>`), strict.New()},
		{"open content", `<xs:element name="o"><xs:complexType><xs:openContent><xs:any/></xs:openContent><xs:sequence>` + child + `</xs:sequence>` + attribute + `</xs:complexType></xs:element>`, strict.New()},
		{"empty content", `<xs:element name="o"><xs:complexType>` + attribute + `</xs:complexType></xs:element>`, strict.New()},
		{"sequence occurs twice", `<xs:element name="o"><xs:complexType><xs:sequence maxOccurs="2">` + child + `</xs:sequence>` + attribute + `</xs:complexType></xs:element>`, strict.New()},
		{"choice", `<xs:element name="o"><xs:complexType><xs:choice>` + child + `</xs:choice>` + attribute + `</xs:complexType></xs:element>`, strict.New()},
		{"group ref", `<xs:group name="g"><xs:sequence>` + child + `</xs:sequence></xs:group><xs:element name="o"><xs:complexType><xs:group ref="g"/>` + attribute + `</xs:complexType></xs:element>`, strict.New()},
		{"nested sequence", elementOnlyDecl("", `<xs:sequence>`+child+`</xs:sequence>`, attribute), strict.New()},
		{"second particle max 1", elementOnlyDecl("", child+`<xs:element name="j" type="xs:string"/>`, attribute), strict.New()},
		{"second particle min 0", elementOnlyDecl("", child+`<xs:element name="j" type="xs:string" minOccurs="0" maxOccurs="unbounded"/>`, attribute), strict.New()},
		{"second particle ref", `<xs:element name="j" type="xs:string"/>` + elementOnlyDecl("", child+`<xs:element ref="j" maxOccurs="unbounded"/>`, attribute), strict.New()},
		{"second particle nillable", elementOnlyDecl("", child+`<xs:element name="j" type="xs:string" maxOccurs="unbounded" nillable="true"/>`, attribute), strict.New()},
		{"second particle default", elementOnlyDecl("", child+`<xs:element name="j" type="xs:string" maxOccurs="unbounded" default="d"/>`, attribute), strict.New()},
		{"second particle unique", elementOnlyDecl("", child+`<xs:element name="j" type="xs:string" maxOccurs="unbounded"><xs:unique name="u"><xs:selector xpath="."/><xs:field xpath="."/></xs:unique></xs:element>`, attribute), strict.New()},
		{"second particle type table", elementOnlyDecl("", child+`<xs:element name="j" type="xs:int" maxOccurs="unbounded"><xs:alternative test="@x" type="xs:short"/></xs:element>`, attribute), strict.New()},
		{"second particle token", elementOnlyDecl("", child+`<xs:element name="j" type="xs:token" maxOccurs="unbounded"/>`, attribute), strict.New()},
		{"repeated name", elementOnlyDecl("", child+second+child, attribute), strict.New()},
		{"first particle min 0", elementOnlyDecl("", `<xs:element name="i" type="xs:string" minOccurs="0" maxOccurs="unbounded"/>`+second, attribute), strict.New()},
		{"first particle max 1", elementOnlyDecl("", `<xs:element name="i" type="xs:string"/>`+second, attribute), strict.New()},
		{"first particle optional", elementOnlyDecl("", `<xs:element name="i" type="xs:string" minOccurs="0"/>`+second, attribute), strict.New()},
		{"child min 2", elementOnlyDecl("", `<xs:element name="i" type="xs:string" minOccurs="2" maxOccurs="unbounded"/>`, attribute), strict.New()},
		{"child max 2", elementOnlyDecl("", `<xs:element name="i" type="xs:string" maxOccurs="2"/>`, attribute), strict.New()},
		{"child ref", `<xs:element name="i" type="xs:string"/>` + elementOnlyDecl("", `<xs:element ref="i" maxOccurs="unbounded"/>`, attribute), strict.New()},
		{"child wildcard", elementOnlyDecl("", `<xs:any maxOccurs="unbounded"/>`, attribute), strict.New()},
		{"child token", elementOnlyDecl("", `<xs:element name="i" type="xs:token" maxOccurs="unbounded"/>`, attribute), strict.New()},
		{"child restricts string", elementOnlyDecl("", `<xs:element name="i" maxOccurs="unbounded"><xs:simpleType><xs:restriction base="xs:string"/></xs:simpleType></xs:element>`, attribute), strict.New()},
		{"child nillable", elementOnlyDecl("", `<xs:element name="i" type="xs:string" maxOccurs="unbounded" nillable="true"/>`, attribute), strict.New()},
		{"child default", elementOnlyDecl("", `<xs:element name="i" type="xs:string" maxOccurs="unbounded" default="d"/>`, attribute), strict.New()},
		{"child unique", elementOnlyDecl("", `<xs:element name="i" type="xs:string" maxOccurs="unbounded"><xs:unique name="u"><xs:selector xpath="."/><xs:field xpath="."/></xs:unique></xs:element>`, attribute), strict.New()},
		{"child type table", elementOnlyDecl("", `<xs:element name="i" type="xs:int" maxOccurs="unbounded"><xs:alternative test="@x" type="xs:short"/></xs:element>`, attribute), strict.New()},
		{"second attribute fixed", elementOnlyDecl("", child, attribute+`<xs:attribute name="l" type="xs:string" fixed="d"/>`), strict.New()},
		{"second attribute token", elementOnlyDecl("", child, attribute+`<xs:attribute name="l" type="xs:token"/>`), strict.New()},
		{"required attribute fixed", elementOnlyDecl("", child, `<xs:attribute name="k" type="xs:string" use="required" fixed="d"/>`), strict.New()},
		{"xsi:nil use", `<xs:import namespace="http://www.w3.org/2001/XMLSchema-instance"/>` + elementOnlyDecl("", child, attribute+`<xs:attribute xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ref="xsi:nil"/>`), strict.New()},
		{"attribute default", elementOnlyDecl("", child, `<xs:attribute name="k" type="xs:string" default="d"/>`), strict.New()},
		{"attribute fixed", elementOnlyDecl("", child, `<xs:attribute name="k" type="xs:string" fixed="d"/>`), strict.New()},
		{"attribute token", elementOnlyDecl("", child, `<xs:attribute name="k" type="xs:token"/>`), strict.New()},
		{"child boolean pattern", elementOnlyDecl("", childOf(`<xs:restriction base="xs:boolean"><xs:pattern value="true"/></xs:restriction>`), attribute), strict.New()},
		{"attribute boolean pattern", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:boolean"><xs:pattern value="true"/></xs:restriction>`)), strict.New()},
		{"child int enumeration", elementOnlyDecl("", childOf(`<xs:restriction base="xs:int"><xs:enumeration value="1"/></xs:restriction>`), attribute), strict.New()},
		{"attribute int enumeration", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:int"><xs:enumeration value="1"/></xs:restriction>`)), strict.New()},
		{"child int totalDigits", elementOnlyDecl("", childOf(`<xs:restriction base="xs:int"><xs:totalDigits value="3"/></xs:restriction>`), attribute), strict.New()},
		{"attribute int minExclusive", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:int"><xs:minExclusive value="0"/></xs:restriction>`)), strict.New()},
		{"attribute int maxExclusive", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:int"><xs:maxExclusive value="9"/></xs:restriction>`)), strict.New()},
		{"child int assertion", elementOnlyDecl("", childOf(`<xs:restriction base="xs:int"><xs:assertion test="$value gt 0"/></xs:restriction>`), attribute), strict.New()},
		{"attribute int pattern", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:int"><xs:pattern value="[0-9]+"/></xs:restriction>`)), strict.New()},
		{"integer enumeration", restrict("xs:integer", `<xs:enumeration value="1"/>`), strict.New()},
		{"integer totalDigits", restrict("xs:integer", `<xs:totalDigits value="3"/>`), strict.New()},
		{"integer minExclusive", restrict("xs:integer", `<xs:minExclusive value="0"/>`), strict.New()},
		{"integer maxExclusive", restrict("xs:integer", `<xs:maxExclusive value="9"/>`), strict.New()},
		{"integer assertion", restrict("xs:integer", `<xs:assertion test="$value gt 0"/>`), strict.New()},
		{"integer pattern", restrict("xs:integer", `<xs:pattern value="[0-9]+"/>`), strict.New()},
		{"positiveInteger maxExclusive", restrict("xs:positiveInteger", `<xs:maxExclusive value="9"/>`), strict.New()},
		{"decimal enumeration", restrict("xs:decimal", `<xs:enumeration value="1.5"/>`), strict.New()},
		{"decimal totalDigits", restrict("xs:decimal", `<xs:totalDigits value="3"/>`), strict.New()},
		{"decimal minExclusive", restrict("xs:decimal", `<xs:minExclusive value="0"/>`), strict.New()},
		{"decimal maxExclusive", restrict("xs:decimal", `<xs:maxExclusive value="9.5"/>`), strict.New()},
		{"decimal assertion", restrict("xs:decimal", `<xs:assertion test="$value gt 0"/>`), strict.New()},
		{"decimal pattern", restrict("xs:decimal", `<xs:pattern value="[0-9]+(\.[0-9]+)?"/>`), strict.New()},
		{"decimal fractionDigits 2", restrict("xs:decimal", `<xs:fractionDigits value="2"/>`), strict.New()},
		{"decimal fractionDigits 0", restrict("xs:decimal", `<xs:fractionDigits value="0"/>`), strict.New()},
		{"decimal fractionDigits 2 bounded", restrict("xs:decimal", `<xs:fractionDigits value="2"/><xs:maxInclusive value="9"/>`), strict.New()},
		{"child decimal fractionDigits 0", elementOnlyDecl("", childOf(`<xs:restriction base="xs:decimal"><xs:fractionDigits value="0"/></xs:restriction>`), attribute), strict.New()},
		{"attribute decimal totalDigits", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:decimal"><xs:totalDigits value="3"/></xs:restriction>`)), strict.New()},
		{"list of decimal fractionDigits 2", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType><xs:restriction base="xs:decimal"><xs:fractionDigits value="2"/></xs:restriction></xs:simpleType></xs:list></xs:simpleType></xs:element>`, strict.New()},
		{"list of integer enumeration", `<xs:element name="l"><xs:simpleType><xs:list><xs:simpleType><xs:restriction base="xs:integer"><xs:enumeration value="1"/></xs:restriction></xs:simpleType></xs:list></xs:simpleType></xs:element>`, strict.New()},
		{"child list", elementOnlyDecl("", childOf(`<xs:list itemType="xs:boolean"/>`), attribute), strict.New()},
		{"attribute list", elementOnlyDecl("", child, attributeOf(`<xs:list itemType="xs:boolean"/>`)), strict.New()},
		{"child boolean nil Emitter", elementOnlyDecl("", boolChild, attribute), value.Override(strict.New(), emitterBackend{local: "boolean"})},
		{"attribute boolean nil Emitter", elementOnlyDecl("", child, boolAttribute), value.Override(strict.New(), emitterBackend{local: "boolean"})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+tc.body+`</xs:schema>`)
			if src := fastSource(t, schema, tc.backend); src != nil {
				t.Errorf("Generate writes xsd_fast_gen.go, want none:\n%s", src)
			}
		})
	}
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

// attributeOf is an attribute use of order.xsd's shape whose declaration's
// anonymous simple type holds derivation.
func attributeOf(derivation string) string {
	return `<xs:attribute name="k"><xs:simpleType>` + derivation + `</xs:simpleType></xs:attribute>`
}

// elementOnlyDecl is an element o whose anonymous complex type, its start tag
// carrying attrs, holds a sequence of particles and then uses.
func elementOnlyDecl(attrs, particles, uses string) string {
	return `<xs:element name="o"><xs:complexType` + attrs + `><xs:sequence>` + particles + `</xs:sequence>` + uses + `</xs:complexType></xs:element>`
}

// stringFunction is the function strict's xs:string Emitter emits for string.
func stringFunction(t *testing.T) string {
	t.Helper()
	m, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "string"})
	fn, _, ok := m.Emitter.Emit(reflect.TypeFor[string]())
	if !ok {
		t.Fatal("strict's xs:string Emitter emits nothing for string")
	}
	return fn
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
// required one or a particle occurring other than 1..unbounded; the
// whitespace stage is not written, since no function calls it.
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
		{"README, child 0..1", readmeLayout, `<xs:element name="i" type="xs:string" minOccurs="0"/>`, attribute, false},
		{"README, child 1..1", readmeLayout, `<xs:element name="i" type="xs:string"/>`, attribute, false},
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

// TestEmitFastMemberLeaves pins the leaves memberLeaf admits beside
// xs:string's, each row an elementOnlyDecl in readmeLayout, under strict's
// backend: its fast file holds DecodeO and the row's lines, the staged
// functions among them, holds no line of appendLines nor the row's absent
// ones, and type-checks with xsd_gen.go. The xs:byte row's one leaf of both
// members gets one Emitter's function and one staged function, and the oI and
// oI list rows' root, of an int and of a list of int, takes decodeOI, so the
// child's staged function is decodeOI2.
func TestEmitFastMemberLeaves(t *testing.T) {
	collapse := "func collapseWhiteSpace(lexical []byte) []byte {"
	integer := []string{collapse, `var integerPattern = regexp.MustCompile("\\A(?:[+\\x{2d}]?[0-9]+)\\z")`, "func compareInteger(lexical []byte, bound string) int {"}
	for _, tc := range []struct {
		name, body      string
		present, absent []string
	}{
		{"boolean child, byte attribute", elementOnlyDecl("", boolChild, byteAttribute), slices.Concat(integer, []string{
			"func parseO(lexical []byte) (int8, error) {",
			"func decodeOK(lexical []byte) (int8, error) {",
			"func parseO2(lexical []byte) (bool, error) {",
			"func decodeOI(lexical []byte) (bool, error) {",
			"\t\t\t\t\t\ts, err := decodeOK([]byte(a.Value()))",
			"\t\t\t\ts, err := decodeOI(content)",
		}), nil},
		{"string child, boolean attribute", elementOnlyDecl("", child, boolAttribute), []string{
			collapse,
			"func parseO(lexical []byte) (bool, error) {",
			"func decodeOK(lexical []byte) (bool, error) {",
			"func parseO2(lexical []byte) (string, error) {",
			"\t\t\t\ts, err := parseO2(content)",
		}, []string{"func compareInteger(", "var integerPattern", "func decodeOI("}},
		{"boolean child, string attribute", elementOnlyDecl("", boolChild, attribute), []string{
			collapse,
			"func parseO(lexical []byte) (string, error) {",
			"func parseO2(lexical []byte) (bool, error) {",
			"func decodeOI(lexical []byte) (bool, error) {",
			"\t\t\t\t\t\ts, err := parseO([]byte(a.Value()))",
		}, []string{"func compareInteger(", "var integerPattern", "func decodeOK("}},
		{"restrictions", elementOnlyDecl("", childOf(`<xs:restriction base="xs:boolean"/>`), attributeOf(`<xs:restriction base="xs:int"><xs:minInclusive value="0"/><xs:maxInclusive value="100"/></xs:restriction>`)), slices.Concat(integer, []string{
			"func decodeOK(lexical []byte) (int32, error) {",
			`	if compareInteger(normalized, "100") > 0 {`,
			"func decodeOI(lexical []byte) (bool, error) {",
		}), nil},
		{"byte child, byte attribute", elementOnlyDecl("", `<xs:element name="i" type="xs:byte" maxOccurs="unbounded"/>`, byteAttribute), slices.Concat(integer, []string{
			"func decodeOK(lexical []byte) (int8, error) {",
			"\t\t\t\ts, err := decodeOK(content)",
		}), []string{"func parseO2(", "func decodeOI("}},
		{"oI", elementOnlyDecl("", boolChild, byteAttribute) + `<xs:element name="oI" type="xs:int"/>`, slices.Concat(integer, []string{
			"func decodeOK(lexical []byte) (int8, error) {",
			"func decodeOI(lexical []byte) (OI, error) {",
			"func decodeOI2(lexical []byte) (bool, error) {",
			"func parseOI(lexical []byte) (int32, error) {",
		}), nil},
		{"integer child, decimal attribute", elementOnlyDecl("", `<xs:element name="i" type="xs:integer" maxOccurs="unbounded"/>`, `<xs:attribute name="k" type="xs:decimal"/>`), []string{
			collapse,
			`var integerPattern = regexp.MustCompile("\\A(?:[+\\x{2d}]?[0-9]+)\\z")`,
			"func parseO(lexical []byte) (big.Rat, error) {",
			"func decodeOK(lexical []byte) (big.Rat, error) {",
			"func parseO2(lexical []byte) (big.Int, error) {",
			"func decodeOI(lexical []byte) (big.Int, error) {",
			"\t\t\t\t\t\ts, err := decodeOK([]byte(a.Value()))",
			"\t\t\t\ts, err := decodeOI(content)",
		}, []string{"func compareInteger(", "func compareDecimal(", "const ruleMinInclusiveValid"}},
		{"bounded integer child, bounded decimal attribute", elementOnlyDecl("", childOf(`<xs:restriction base="xs:nonNegativeInteger"/>`), attributeOf(`<xs:restriction base="xs:decimal"><xs:minInclusive value="0.50"/></xs:restriction>`)), slices.Concat(integer, []string{
			"func decodeOK(lexical []byte) (big.Rat, error) {",
			`	if compareDecimal(normalized, "0.5") < 0 {`,
			"func compareDecimal(lexical []byte, bound string) int {",
			"func decodeOI(lexical []byte) (big.Int, error) {",
			`	if compareInteger(normalized, "0") < 0 {`,
		}), nil},
		{"string child, bounded decimal attribute", elementOnlyDecl("", child, attributeOf(`<xs:restriction base="xs:decimal"><xs:maxInclusive value="-1.50"/></xs:restriction>`)), []string{
			collapse,
			"// decodeOK collapses the whiteSpace of a lexical, maps it to a value of",
			"// type big.Rat, then compares that value with the bounds of its type's",
			"func decodeOK(lexical []byte) (big.Rat, error) {",
			`	if compareDecimal(normalized, "-1.5") > 0 {`,
			`const ruleMaxInclusiveValid xsderr.Rule = "cvc-maxInclusive-valid"`,
			"func compareDecimal(lexical []byte, bound string) int {",
		}, []string{"func compareInteger(", "var integerPattern"}},
		{"oI list", elementOnlyDecl("", boolChild, byteAttribute) + `<xs:element name="oI"><xs:simpleType><xs:list itemType="xs:int"/></xs:simpleType></xs:element>`, slices.Concat(integer, []string{
			"func decodeOK(lexical []byte) (int8, error) {",
			"func decodeOI(lexical []byte) (OI, error) {",
			"func decodeOI2(lexical []byte) (bool, error) {",
			"func decodeOIItem(lexical []byte) (int32, error) {",
			"func nextItem(lexical []byte) (item, rest []byte) {",
		}), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := parseString(t, readmeLayout+tc.body+`</xs:schema>`)
			dir := filepath.Join(moduleTempDir(t), "p")
			src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
			fast := read(t, filepath.Join(dir, fastFileName))
			present := slices.Concat([]string{"func DecodeO(data []byte) (O, error) {"}, tc.present)
			assertLines(t, fastFileName, fast, present, slices.Concat(appendLines[:1], appendLines[2:], tc.absent))
			checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
		})
	}
}

// TestEmitFastBuiltString pins stringLeaf's facet test on a schema built
// through the xsd constructors, where xs:string is whatever type of that name
// the builder was given: elementOnlyDecl with child and attribute, its
// xs:string replaced by a primitive of the row's facets, gets a fast file only
// where those facets are a whiteSpace preserve alone.
func TestEmitFastBuiltString(t *testing.T) {
	for _, tc := range []struct {
		name   string
		facets []xsd.Facet
		fast   bool
	}{
		{"preserve", []xsd.Facet{xsd.NewFacet(xsd.FacetWhiteSpace, []string{"preserve"}, false)}, true},
		{"preserve and maxLength", []xsd.Facet{xsd.NewFacet(xsd.FacetWhiteSpace, []string{"preserve"}, false), xsd.NewFacet(xsd.FacetMaxLength, []string{"1"}, false)}, false},
		{"collapse", []xsd.Facet{xsd.NewFacet(xsd.FacetWhiteSpace, []string{"collapse"}, false)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parsed := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+elementOnlyDecl("", child, attribute)+`</xs:schema>`)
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

// TestEmitFastBuiltEmptySequence pins elementOnlyOf's decline of a sequence
// of no particle in element-only content with no {open content}, built
// through the xsd constructors: the type T of element o, its content
// replaced by such a sequence occurring exactly once, its one attribute use
// kept, gets no fast file.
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
	if src := fastSource(t, replacedSchema(t, parsed, empty), strict.New()); src != nil {
		t.Errorf("Generate writes xsd_fast_gen.go, want none:\n%s", src)
	}
}

// TestEmitFastElementOnlyCollision pins renderFast's collision rule, each
// entry gated on its own name: in readmeLayout, o's entry DecodeO would
// redeclare the type DecodeO of the element decodeO, and AppendO the type
// AppendO of appendO, neither of which gets a fast function, its one particle
// z occurring at most twice, so the fast file holds the other entry alone,
// and the package type-checks.
func TestEmitFastElementOnlyCollision(t *testing.T) {
	for _, tc := range []struct {
		element, entry, other string
	}{
		{"decodeO", "func DecodeO(", "func AppendO(dst []byte, v O) ([]byte, error) {"},
		{"appendO", "func AppendO(", "func DecodeO(data []byte) (O, error) {"},
	} {
		t.Run(tc.element, func(t *testing.T) {
			schema := parseString(t, readmeLayout+elementOnlyDecl("", child, attribute)+`<xs:element name="`+tc.element+`"><xs:complexType><xs:sequence><xs:element name="z" type="xs:boolean" maxOccurs="2"/></xs:sequence></xs:complexType></xs:element></xs:schema>`)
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
// element decodeO, which gets no fast function, its one particle z occurring
// at most twice, so Generate writes no xsd_fast_gen.go.
func TestEmitFastElementOnlyWithheld(t *testing.T) {
	schema := parseString(t, readmeLayout+elementOnlyDecl("", child, "")+`<xs:element name="decodeO"><xs:complexType><xs:sequence><xs:element name="z" type="xs:boolean" maxOccurs="2"/></xs:sequence></xs:complexType></xs:element></xs:schema>`)
	if src := fastSource(t, schema, strict.New()); src != nil {
		t.Errorf("Generate writes xsd_fast_gen.go, want none:\n%s", src)
	}
}

// restrictList is an element l whose anonymous simple type restricts by facets
// an anonymous list whose {item type definition} is item.
func restrictList(item, facets string) string {
	return `<xs:element name="l"><xs:simpleType><xs:restriction><xs:simpleType><xs:list itemType="` + item + `"/></xs:simpleType>` + facets + `</xs:restriction></xs:simpleType></xs:element>`
}

// TestEmitFastListCountImport pins the import a listRoot's count stage
// brings: a list of xs:boolean restricted by maxLength, whose Emitter's
// function imports nothing, gets a fast file charging cvc-maxLength-valid
// that type-checks with xsd_gen.go, so it imports xsderr for the count stage
// alone.
func TestEmitFastListCountImport(t *testing.T) {
	fn := "func(lexical []byte) (bool, error) {\n\treturn string(lexical) == \"true\", nil\n}"
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">`+restrictList("xs:boolean", `<xs:maxLength value="2"/>`)+`</xs:schema>`)
	dir := filepath.Join(moduleTempDir(t), "p")
	src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: value.Override(strict.New(), emitterBackend{"boolean", fixedEmitter{fn, nil}})}))
	fast := read(t, filepath.Join(dir, fastFileName))
	assertLines(t, fastFileName, fast, []string{"func DecodeL(data []byte) (L, error) {", "\tconst ruleMaxLengthValid xsderr.Rule = \"cvc-maxLength-valid\""}, nil)
	checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
}

// TestEmitFastStringList pins the helpers a listRoot of xs:string items
// alone calls: its fast file holds no collapseWhiteSpace, which no function
// it renders calls, and isWhiteSpace, which nextItem calls, and type-checks
// with xsd_gen.go.
func TestEmitFastStringList(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="l"><xs:simpleType><xs:list itemType="xs:string"/></xs:simpleType></xs:element></xs:schema>`)
	dir := filepath.Join(moduleTempDir(t), "p")
	src := string(generateOne(t, Target{Schema: schema, Dir: dir, Package: "p", Backend: strict.New()}))
	fast := read(t, filepath.Join(dir, fastFileName))
	assertLines(t, fastFileName, fast, []string{"func decodeL(lexical []byte) (L, error) {", "\t\ts, err := parseL(item)", "func isWhiteSpace(c byte) bool {"}, []string{"func collapseWhiteSpace("})
	checkPackages(t, []string{"example.com/m/p"}, [][]string{{src, fast}})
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

// TestFacetStagesSizedBounds is the regression row of the bound rule the
// package doc's "# The Emitter seam" states for a sized integer: xs:integer,
// which has no bound, gets integer stages of no bound stage under
// AtomicBigInt and none under AtomicInt64.
func TestFacetStagesSizedBounds(t *testing.T) {
	schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"/>`)
	td, _ := schema.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: "integer"})
	st, isSimple := td.(*xsd.SimpleType)
	if !isSimple {
		t.Fatal("the schema holds no xs:integer")
	}
	stage, ok, err := facetStages(schema, strict.New(), st, goshape.AtomicBigInt)
	if s, isInteger := stage.stages.(integerStages); !ok || err != nil || !isInteger || len(s.bounds) != 0 {
		t.Errorf("facetStages(xs:integer, AtomicBigInt) = (%+v, %v, %v), want integer stages of no bound, true", stage, ok, err)
	}
	if stage, ok, err := facetStages(schema, strict.New(), st, goshape.AtomicInt64); ok || err != nil {
		t.Errorf("facetStages(xs:integer, AtomicInt64) = (%+v, %v, %v), want ok false", stage, ok, err)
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
	if canonical, ok, err := foldBound(schema, b, st, eff[i], canonicalInteger); canonical != "-32768" || !ok || err != nil {
		t.Errorf("foldBound(xs:short's minInclusive) = (%q, %v, %v), want (\"-32768\", true, nil)", canonical, ok, err)
	}
	i = slices.IndexFunc(eff, func(ef xsd.EffectiveFacet) bool { return ef.Facet().Kind() == xsd.FacetMaxInclusive })
	for _, b := range []value.Backend{b, value.Override(strict.New(), plusBackend{xsd.QName{Local: "t"}, true})} {
		if canonical, ok, err := foldBound(schema, b, st, eff[i], canonicalInteger); ok || err != nil {
			t.Errorf("foldBound(t's maxInclusive) = (%q, %v, %v), want ok false and no error", canonical, ok, err)
		}
	}
}

// TestFoldBoundDecimal pins foldBound's canonicalDecimal test: d's
// maxInclusive 1.50, folded by strict's xs:decimal Mapping, is the canonical
// decimal 1.5, and folded by d's own mapping, which plusBackend renders
// "+1.5", answers ok false.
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
	if canonical, ok, err := foldBound(schema, strict.New(), st, eff[i], canonicalDecimal); canonical != "1.5" || !ok || err != nil {
		t.Errorf("foldBound(d's maxInclusive) = (%q, %v, %v), want (\"1.5\", true, nil)", canonical, ok, err)
	}
	b := value.Override(strict.New(), plusBackend{name: xsd.QName{Local: "d"}})
	if canonical, ok, err := foldBound(schema, b, st, eff[i], canonicalDecimal); canonical != "+1.5" || ok || err != nil {
		t.Errorf("foldBound(d's maxInclusive) under plusBackend = (%q, %v, %v), want (\"+1.5\", false, nil)", canonical, ok, err)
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
// document: c imports shared.xsd from a, aliasing B = a.B, and its fast file
// still declares DecodeB and decodeB over the alias, beside DecodeY of its own
// y; a's and c's files type-check together.
func TestEmitFastAliasedEntry(t *testing.T) {
	docs := []schemaDoc{
		{location: "shared.xsd", targetNamespace: "urn:s", body: `<xs:element name="b" type="xs:boolean"/>`},
		{location: "a.xsd", body: `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/><xs:element name="x" type="xs:string"/>`},
		{location: "c.xsd", body: `<xs:import namespace="urn:s" schemaLocation="shared.xsd"/><xs:element name="y" type="xs:int"/>`},
	}
	root := moduleTempDir(t)
	targets := []Target{
		{Schema: parseDocs(t, "a.xsd", docs), Dir: filepath.Join(root, "a"), Package: "a", Backend: strict.New()},
		{Schema: parseDocs(t, "c.xsd", docs), Dir: filepath.Join(root, "c"), Package: "c", Backend: strict.New()},
	}
	srcs := generateAll(t, targets)
	fast := []string{read(t, filepath.Join(targets[0].Dir, fastFileName)), read(t, filepath.Join(targets[1].Dir, fastFileName))}
	assertLines(t, "c's file", srcs[1], []string{"type B = a.B"}, nil)
	assertLines(t, "c's fast file", fast[1], []string{
		"func DecodeB(data []byte) (B, error) {",
		"func decodeB(lexical []byte) (B, error) {",
		"func DecodeY(data []byte) (Y, error) {",
	}, nil)
	checkPackages(t, []string{"example.com/m/a", "example.com/m/c"}, [][]string{{srcs[0], fast[0]}, {srcs[1], fast[1]}})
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
