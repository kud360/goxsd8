package codec

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/validate"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// nestSchema declares s:t of type T, which reaches itself through its
// repeated child t. v is an attribute, so that the innermost T of a document
// nested n levels stands at level n and nothing below it. nestSkipSchema
// declares s:r, holding one child of any name raw.
const (
	nestSchema = `<xs:complexType name="T"><xs:sequence><xs:element name="t" type="s:T" minOccurs="0" maxOccurs="unbounded"/></xs:sequence><xs:attribute name="v" type="xs:int" use="required"/></xs:complexType>
		<xs:element name="t" type="s:T"/>`
	nestSkipSchema = `<xs:element name="r"><xs:complexType><xs:sequence><xs:any processContents="skip"/></xs:sequence></xs:complexType></xs:element>`
)

// The types codegen emits for nestSchema and nestSkipSchema, in shape.
type (
	nestT struct {
		T []nestT
		V int32
	}
	nestSkip struct{ Any anyElement }
)

// TestNestingTypesAreCodegens pins the types above to those codegen emits, in
// shape: nestT to the struct of s:t and of the complex type T, which have the
// same fields, each child's the latter.
func TestNestingTypesAreCodegens(t *testing.T) {
	rows := []struct {
		decls string
		want  []string
	}{
		{nestSchema, []string{"type T struct {\n\tT []T2\n\tV int32\n}\n", "type T2 struct {\n\tT []T2\n\tV int32\n}\n"}},
		{nestSkipSchema, []string{"type R struct {\n\tAny AnyElement\n}\n"}},
	}
	for _, row := range rows {
		gen := generated(t, schemaOf(t, row.decls))
		for _, decl := range row.want {
			if !bytes.Contains(gen, []byte(decl)) {
				t.Errorf("codegen emits\n%s\nwhich does not declare\n%s", gen, decl)
			}
		}
	}
}

// nestedElements returns levels elements s:name, each but the first the one child of
// the one before it.
func nestedElements(name string, levels int) string {
	return strings.Repeat("<s:"+name+">", levels) + strings.Repeat("</s:"+name+">", levels)
}

// nestedTs returns an instance of nestSchema of levels nested t elements, the
// start tag of level n alone on line n and its v being n, and inner inside the
// innermost.
func nestedTs(levels int, inner string) []byte {
	var b bytes.Buffer
	for n := 1; n <= levels; n++ {
		b.WriteString("<s:t")
		if n == 1 {
			b.WriteString(` xmlns:s="urn:s"`)
		}
		b.WriteString(` v="` + strconv.Itoa(n) + "\">\n")
	}
	b.WriteString(inner)
	b.WriteString(strings.Repeat("</s:t>", levels))
	return b.Bytes()
}

// nestedSkip returns an instance of nestSkipSchema holding levels nested w
// elements below its document element, the start tag of level n of the
// document alone on line n.
func nestedSkip(levels int) []byte {
	return []byte("<s:r xmlns:s=\"urn:s\">\n" + strings.Repeat("<s:w>\n", levels) + strings.Repeat("</s:w>", levels) + "</s:r>")
}

// TestDecodeNestingBound pins the bound the package doc's "# What decodes"
// states, item 2 of Decode's doc: a document holding an element at level
// 10,001 is the nesting's decline, charged to the first such element in
// document order, whatever follows its start tag and whatever a schema makes
// of the document. The rows run in order, the one with the least nesting
// first: with no bound it decodes, while the 150,000-level one overflows the
// goroutine stack in validate's walk and the 1,500,000-level one in the fill
// of raw content, each ending the process.
func TestDecodeNestingBound(t *testing.T) {
	const bound = 10_000
	uri := WithURI("deep.xml")
	typed := schemaOf(t, nestSchema)
	rows := []struct {
		name   string
		schema *xsd.Schema
		data   []byte
		target target
		el     string // the charged element's expanded name
	}{
		{"one level past", typed, nestedTs(bound+1, ""), into[nestT](uri), "{urn:s}t"},
		{"ill-formed after the document element", typed, append(nestedTs(bound+1, ""), "<bad"...), into[nestT](uri), "{urn:s}t"},
		{"invalid, v no xs:int at level 1", typed, bytes.Replace(nestedTs(bound+1, ""), []byte(`v="1"`), []byte(`v="x"`), 1), into[nestT](uri), "{urn:s}t"},
		{"T mismatched", typed, nestedTs(bound+1, ""), into[struct{}](uri), "{urn:s}t"},
		{"an undeclared element past the bound", typed, nestedTs(bound, "<x/>"), into[nestT](uri), "x"},
		{"an element an entity's replacement text holds", typed, append([]byte(`<!DOCTYPE s:t [<!ENTITY e "<s:t v='1'/>">]>`), nestedTs(bound, "&e;")...), into[nestT](uri), "{urn:s}t"},
		{"150,000 levels", typed, nestedTs(150_000, ""), into[nestT](uri), "{urn:s}t"},
		{"1,500,000 levels below a skip wildcard", schemaOf(t, nestSkipSchema), nestedSkip(1_500_000), into[nestSkip](uri), "{urn:s}w"},
	}
	for _, row := range rows {
		_, err := row.target.decode(row.schema, row.data)
		if err == nil {
			t.Fatalf("%s: Decode returned no error", row.name)
		}
		assertDecline(t, err, constructNesting, bound+1, 1)
		want := "deep.xml:10001:1: codec does not decode an element nested more than 10000 levels deep: element " + row.el + "; a decoder refusal, not a schema or instance fault"
		if err.Error() != want {
			t.Errorf("%s: error = %q, want %q", row.name, err, want)
		}
		if rule, isRule := xsderr.RuleOf(err); isRule {
			t.Errorf("%s: RuleOf = %q, want no rule", row.name, rule)
		}
	}
}

// TestDecodeNestingAdmits pins the deepest nesting the bound admits, and that
// it counts levels alone: 10,000 nested elements decode to as many nested
// values, each with its own v, beside text and a comment in the innermost
// element, and a document of more elements than that, at level 2, decodes too.
func TestDecodeNestingAdmits(t *testing.T) {
	schema := schemaOf(t, nestSchema)
	v, err := Decode[nestT](schema, strict.New(), nestedTs(10_000, " <!-- c --> "))
	if err != nil {
		t.Fatalf("10,000 levels: %v", err)
	}
	for level := 1; level <= 10_000; level++ {
		children := 1
		if level == 10_000 {
			children = 0
		}
		if v.V != int32(level) || len(v.T) != children {
			t.Fatalf("level %d holds v %d and %d children, want %d and %d", level, v.V, len(v.T), level, children)
		}
		if children == 1 {
			v = &v.T[0]
		}
	}
	flat, err := Decode[nestT](schema, strict.New(), nestedTs(1, strings.Repeat(`<s:t v="2"/>`, 10_001)))
	if err != nil {
		t.Fatalf("10,001 children: %v", err)
	}
	if len(flat.T) != 10_001 {
		t.Errorf("10,001 children decode to %d", len(flat.T))
	}
}

// TestDecodeNestingPrecedence pins what Decode returns ahead of the nesting's
// decline, for a document holding an element at level 10,001: item 1's error,
// and a source fault no later in the document than that element's start tag,
// as it is.
func TestDecodeNestingPrecedence(t *testing.T) {
	deep := nestedTs(10_001, "")
	_, err := Decode[nestT](nil, strict.New(), deep)
	if _, want := validate.New(nil, strict.New()); err == nil || err.Error() != want.Error() {
		t.Errorf("Decode(nil schema) = %v, want validate.New's %v", err, want)
	}
	schema := schemaOf(t, nestSchema)
	for _, level := range []int{1, 10_000, 10_001} {
		v := fmt.Sprintf(` v="%d"`, level)
		_, err := Decode[nestT](schema, strict.New(), bytes.Replace(deep, []byte(v), []byte(v+v), 1))
		rule, _ := xsderr.RuleOf(err)
		loc, _ := xsderr.LocOf(err)
		if rule != xsderr.RuleXMLWellFormed || loc.Line != level || errors.Is(err, errors.ErrUnsupported) {
			t.Errorf("v repeated at level %d: Decode error = %v, want the source fault at line %d", level, err, level)
		}
	}
}
