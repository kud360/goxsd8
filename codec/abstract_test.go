package codec

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/internal/xmlqname"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/parser/xmltree"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// The schemas of an element declaration whose complex {type definition} has
// {abstract} true, beside those nested_test.go declares. abstractKSchema
// declares ab, of empty content, and cc, its one member, adding k, and no
// element; each schema after it but the last four adds an s:r over it.
// abstractSeqSchema's r is a sequence of a, of ab, and an optional b, of cc;
// abstractMatcherSchema's a sequence of a, b, an xs:string, and a second
// optional a, which forces a Matcher (particleShape); abstractOccursSchema's a
// sequence of a and b occurring twice, an occurrence field; abstractFlatSchema's
// a repeated choice of a and b, a flattened particle. abstractSubstSchema's ab,
// of empty content, extends hb, of empty content too, and has cc, adding k,
// its one member, and r is a sequence of an <element ref> to h, of hb, the
// head of m, of ab. abstractChoiceSchema's ab has a choice of a and b, cc its one
// member adding nothing, and r is of ab. abstractLocalSchema's ab has a sequence of
// x, cc its one member adding nothing, and r a sequence of an optional a of ab.
// abstractAltSchema's r is of b0, which ab extends adding nothing, under a {type
// table} whose alternative selects ab, which has no member, where k is present;
// abstractAltMemberSchema adds cc, ab's one member, adding m. abstractRootSchema's
// ab, of empty content, has cc, adding nothing, its one member, and r is of ab;
// abstractParticleSchema's ab, of empty content, has no member, and r is a sequence
// of an optional a of ab. abstractTableSchema's r is of ab, of empty content,
// whose members are cc, adding k, and dd, adding m, under a {type table} whose
// alternative selects cc where k is present, its default ab.
const (
	abstractTableSchema = abstractKSchema + `<xs:complexType name="dd"><xs:complexContent><xs:extension base="s:ab"><xs:attribute name="m" type="xs:string"/></xs:extension></xs:complexContent></xs:complexType>
		<xs:element name="r" type="s:ab"><xs:alternative test="@k" type="s:cc"/></xs:element>`
	abstractRootSchema     = `<xs:complexType name="ab" abstract="true"/><xs:complexType name="cc"><xs:complexContent><xs:extension base="s:ab"/></xs:complexContent></xs:complexType><xs:element name="r" type="s:ab"/>`
	abstractParticleSchema = `<xs:complexType name="ab" abstract="true"/><xs:element name="r"><xs:complexType><xs:sequence><xs:element name="a" type="s:ab" minOccurs="0"/></xs:sequence></xs:complexType></xs:element>`
	abstractKSchema        = `<xs:complexType name="ab" abstract="true"/><xs:complexType name="cc"><xs:complexContent><xs:extension base="s:ab"><xs:attribute name="k" type="xs:string"/></xs:extension></xs:complexContent></xs:complexType>`
	abstractSeqSchema      = abstractKSchema + `<xs:element name="r"><xs:complexType><xs:sequence><xs:element name="a" type="s:ab"/><xs:element name="b" type="s:cc" minOccurs="0"/></xs:sequence></xs:complexType></xs:element>`
	abstractMatcherSchema  = abstractKSchema + `<xs:element name="r"><xs:complexType><xs:sequence><xs:element name="a" type="s:ab"/><xs:element name="b" type="xs:string"/><xs:element name="a" type="s:ab" minOccurs="0"/></xs:sequence></xs:complexType></xs:element>`
	abstractOccursSchema   = abstractKSchema + `<xs:element name="r"><xs:complexType><xs:sequence maxOccurs="2"><xs:element name="a" type="s:ab"/><xs:element name="b" type="xs:string"/></xs:sequence></xs:complexType></xs:element>`
	abstractFlatSchema     = abstractKSchema + `<xs:element name="r"><xs:complexType><xs:choice maxOccurs="unbounded"><xs:element name="a" type="s:ab" maxOccurs="2"/><xs:element name="b" type="xs:string"/></xs:choice></xs:complexType></xs:element>`
	abstractSubstSchema    = `<xs:complexType name="hb"/><xs:complexType name="ab" abstract="true"><xs:complexContent><xs:extension base="s:hb"/></xs:complexContent></xs:complexType>
		<xs:complexType name="cc"><xs:complexContent><xs:extension base="s:ab"><xs:attribute name="k" type="xs:string"/></xs:extension></xs:complexContent></xs:complexType>
		<xs:element name="h" type="s:hb"/><xs:element name="m" type="s:ab" substitutionGroup="s:h"/>
		<xs:element name="r"><xs:complexType><xs:sequence><xs:element ref="s:h"/></xs:sequence></xs:complexType></xs:element>`
	abstractChoiceSchema = `<xs:complexType name="ab" abstract="true"><xs:choice><xs:element name="a" type="xs:string"/><xs:element name="b" type="xs:int"/></xs:choice></xs:complexType>
		<xs:complexType name="cc"><xs:complexContent><xs:extension base="s:ab"/></xs:complexContent></xs:complexType><xs:element name="r" type="s:ab"/>`
	abstractLocalSchema = `<xs:complexType name="ab" abstract="true"><xs:sequence><xs:element name="x" type="xs:string"/></xs:sequence></xs:complexType>
		<xs:complexType name="cc"><xs:complexContent><xs:extension base="s:ab"/></xs:complexContent></xs:complexType>
		<xs:element name="r"><xs:complexType><xs:sequence><xs:element name="a" type="s:ab" minOccurs="0"/></xs:sequence></xs:complexType></xs:element>`
	abstractAltSchema = `<xs:complexType name="b0"><xs:sequence><xs:element name="a" type="xs:string"/></xs:sequence><xs:attribute name="k" type="xs:string"/></xs:complexType>
		<xs:complexType name="ab" abstract="true"><xs:complexContent><xs:extension base="s:b0"/></xs:complexContent></xs:complexType>
		<xs:element name="r" type="s:b0"><xs:alternative test="@k" type="s:ab"/></xs:element>`
	abstractAltMemberSchema = abstractAltSchema + `<xs:complexType name="cc"><xs:complexContent><xs:extension base="s:ab"><xs:attribute name="m" type="xs:string"/></xs:extension></xs:complexContent></xs:complexType>`
)

// The types codegen emits for those schemas, each pinned by
// TestAbstractTypeShapesAreCodegens: abK is abstractKSchema's Cc; abSeqR,
// abMatchR, abOccR with abOccSeq, abFlatR with its interface and branches, and
// abSubR with its interface and branches are the R of the schema each is named
// for; abChR and its branches abstractChoiceSchema's R, RA and RB; abNoneR and
// abNone abstractParticleSchema's R and A, an interface with no branch;
// abLocalR and abLocalCc abstractLocalSchema's R and Cc; abAltR, abAltRCc,
// abAltCc, abAltRB0 and abB0 abstractAltMemberSchema's R, RCc, Cc, RB0 and B0;
// abTabR, abTabRCc and abTabRDd abstractTableSchema's R, RCc and RDd, abTabDd
// its Dd.
type (
	abK    struct{ K *string }
	abSeqR struct {
		A abK
		B *abK
	}
	abMatchR struct {
		A  abK
		B  string
		A2 *abK
	}
	abOccR   struct{ Sequence []abOccSeq }
	abOccSeq struct {
		A abK
		B string
	}
	abFlatR      struct{ Choice []abFlatChoice }
	abFlatChoice interface{ isAbFlatChoice() }
	abFlatA      struct{ A abK }
	abFlatB      struct{ B string }
	abSubR       struct{ H abSubGroup }
	abSubGroup   interface{ isAbSubGroup() }
	abSubH       struct{ H struct{} }
	abSubM       struct{ M abK }
	abChR        interface{ isAbChR() }
	abChRA       struct{ A string }
	abChRB       struct{ B int32 }
	abNoneR      struct{ A abNone }
	abNone       interface{ isAbNone() }
	abLocalR     struct{ A *abLocalCc }
	abLocalCc    struct{ X string }
	abAltR       interface{ isAbAltR() }
	abAltRCc     struct{ Cc abAltCc }
	abAltCc      struct {
		A string
		M *string
		K *string
	}
	abAltRB0 struct{ B0 abB0 }
	abTabR   interface{ isAbTabR() }
	abTabRCc struct{ Cc abK }
	abTabRDd struct{ Dd abTabDd }
	abTabDd  struct{ M *string }
	abB0     struct {
		A string
		K *string
	}
)

// abNsGroup, abNsH and abNsM are the HSubstitutionGroup interface and its
// branches codegen emits for TestAppendAbstractTypeNamespaces' q, and abNsW,
// abNsWAcc and abNsWMcc the W interface and its branches for its w.
type (
	abNsGroup interface{ isAbNsGroup() }
	abNsH     struct{ H member }
	abNsM     struct{ M abK }
	abNsW     interface{ isAbNsW() }
	abNsWAcc  struct{ Acc struct{ J *string } }
	abNsWMcc  struct{ Mcc abK }
)

func (abNsH) isAbNsGroup() {}
func (abNsM) isAbNsGroup() {}
func (abNsWAcc) isAbNsW()  {}
func (abNsWMcc) isAbNsW()  {}

func (abFlatA) isAbFlatChoice() {}
func (abFlatB) isAbFlatChoice() {}
func (abSubH) isAbSubGroup()    {}
func (abSubM) isAbSubGroup()    {}
func (abChRA) isAbChR()         {}
func (abChRB) isAbChR()         {}
func (abAltRCc) isAbAltR()      {}
func (abAltRB0) isAbAltR()      {}
func (abTabRCc) isAbTabR()      {}
func (abTabRDd) isAbTabR()      {}

// TestAbstractTypeShapesAreCodegens pins the types above to those codegen
// emits, in shape (codegen/doc.go "An element declaration's governing
// types").
func TestAbstractTypeShapesAreCodegens(t *testing.T) {
	rows := []struct {
		decls string
		want  []string
	}{
		{abstractSeqSchema, []string{"type R struct {\n\tA Cc\n\tB *Cc\n}\n", "type Cc struct {\n\tK *string\n}\n"}},
		{abstractMatcherSchema, []string{"type R struct {\n\tA  Cc\n\tB  string\n\tA2 *Cc\n}\n"}},
		{abstractOccursSchema, []string{"type R struct {\n\tSequence []RSequence\n}\n", "type RSequence struct {\n\tA Cc\n\tB string\n}\n"}},
		{abstractFlatSchema, []string{"type R struct {\n\tChoice []RChoice\n}\n", "type RChoiceA struct {\n\tA Cc\n}\n", "type RChoiceB struct {\n\tB string\n}\n"}},
		{abstractSubstSchema, []string{"type R struct {\n\tH HSubstitutionGroup\n}\n", "type H struct{}\n", "type M struct {\n\tK *string\n}\n",
			"type HSubstitutionGroupH struct {\n\tH H\n}\n", "type HSubstitutionGroupM struct {\n\tM M\n}\n"}},
		{abstractChoiceSchema, []string{"type R interface {\n\tisR()\n}\n", "type RA struct {\n\tA string\n}\n", "type RB struct {\n\tB int32\n}\n"}},
		{abstractKSchema + `<xs:element name="r" type="s:ab" nillable="true"/>`, []string{"type R struct {\n\tK *string\n}\n", "type RAttributes struct {\n\tK *string\n}\n"}},
		{abstractParticleSchema, []string{"type R struct {\n\tA A\n}\n", "type A interface {\n\tisA()\n}\n"}},
		{abstractRootSchema, []string{"type R struct{}\n"}},
		{abstractLocalSchema, []string{"type R struct {\n\tA *Cc\n}\n", "type Cc struct {\n\tX string\n}\n"}},
		{abstractAltSchema, []string{"type R struct {\n\tA string\n\tK *string\n}\n"}},
		{abstractAltMemberSchema, []string{"type R interface {\n\tisR()\n}\n", "type RCc struct {\n\tCc Cc\n}\n", "type Cc struct {\n\tA string\n\tM *string\n\tK *string\n}\n",
			"type RB0 struct {\n\tB0 B0\n}\n", "type B0 struct {\n\tA string\n\tK *string\n}\n"}},
		{abstractTableSchema, []string{"type R interface {\n\tisR()\n}\n", "type RCc struct {\n\tCc Cc\n}\n", "type RDd struct {\n\tDd Dd\n}\n",
			"type Cc struct {\n\tK *string\n}\n", "type Dd struct {\n\tM *string\n}\n"}},
		{abstractRefSchema, []string{"type R struct {\n\tE E\n}\n", "type E struct {\n\tK *string\n}\n"}},
		{abstractUnqualifiedSchema, []string{"type R struct {\n\tA Cc\n}\n", "type Cc struct {\n\tK *string\n}\n"}},
		{abstractExtensionSchema, []string{"type R struct {\n\tA string\n\tC string\n\tX string\n}\n"}},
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

// TestDecodeAbstractTypeChild pins an element of a declaration whose complex
// {type definition} has {abstract} true and no {type table} decoding, under an
// xsi:type naming a member, at each site that reads a child's xsi:type
// (checkChildXsiType): a content model attributed by name and by a Matcher
// (eachChild), an occurrence field's (boundOccurrence), a flattened particle's
// (boundFlattened), and a member of a substitution group whose head's
// particle it is attributed to, its governing declaration the member's own
// (cvc-accept clause 2.3.2). A declaration with no member gives the
// interface alone, whose one value is nil, and the {type table} alternative
// holding an abstract type with no member gives nothing, so its declaration's
// one governing type is its {default type definition}.
func TestDecodeAbstractTypeChild(t *testing.T) {
	rows := []struct {
		name    string
		decls   string
		content string
		attrs   string
		into    target
		want    any
	}{
		{"a content model attributed by name", abstractSeqSchema, `<s:a xsi:type="s:cc" k="v"/>`, "", into[abSeqR](), abSeqR{A: abK{K: strPtr("v")}}},
		{"a content model attributed by a Matcher", abstractMatcherSchema, `<s:a xsi:type="s:cc"/><s:b>x</s:b><s:a xsi:type="s:cc" k="v"/>`, "",
			into[abMatchR](), abMatchR{B: "x", A2: &abK{K: strPtr("v")}}},
		{"an occurrence field's item", abstractOccursSchema, `<s:a xsi:type="s:cc" k="v"/><s:b>x</s:b><s:a xsi:type="s:cc"/><s:b>y</s:b>`, "",
			into[abOccR](), abOccR{Sequence: []abOccSeq{{A: abK{K: strPtr("v")}, B: "x"}, {B: "y"}}}},
		{"a flattened particle", abstractFlatSchema, `<s:b>x</s:b><s:a xsi:type="s:cc" k="v"/>`, "",
			into[abFlatR](WithBranches[abFlatChoice](abFlatA{}, abFlatB{})), abFlatR{Choice: []abFlatChoice{abFlatB{B: "x"}, abFlatA{A: abK{K: strPtr("v")}}}}},
		{"a substitution group's member", abstractSubstSchema, `<s:m xsi:type="s:cc" k="v"/>`, "",
			into[abSubR](WithBranches[abSubGroup](abSubH{}, abSubM{})), abSubR{H: abSubM{M: abK{K: strPtr("v")}}}},
		{"an optional local element of an abstract type with one member, present", abstractLocalSchema, `<s:a xsi:type="s:cc"><s:x>v</s:x></s:a>`, "",
			into[abLocalR](), abLocalR{A: &abLocalCc{X: "v"}}},
		{"an optional local element of an abstract type with one member, absent", abstractLocalSchema, "", "", into[abLocalR](), abLocalR{}},
		{"an optional local element of an abstract type with no member, absent", abstractParticleSchema, "", "",
			into[abNoneR](WithBranches[abNone]()), abNoneR{}},
		{"a {type table} alternative of an abstract type with no member, the default selected", abstractAltSchema, `<s:a>x</s:a>`, "",
			into[struct {
				A string
				K *string
			}](), struct {
				A string
				K *string
			}{A: "x"}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			schema := schemaOf(t, row.decls)
			data := instanceOf(row.attrs, row.content)
			mustAccept(t, schema, data)
			got, err := row.into.decode(schema, data)
			if err != nil {
				t.Fatalf("Decode = %v", err)
			}
			if !reflect.DeepEqual(got, row.want) {
				t.Errorf("Decode = %#v, want %#v", got, row.want)
			}
			if err := row.into.check(schema); err != nil {
				t.Errorf("CheckDecode = %v, want nil", err)
			}
		})
	}
}

// TestDecodeAbstractTypeGuards pins what an abstract complex type does not
// decode. An xsi:type is admitted by the element's governing declaration
// (admitsXsiType), never by its bound unit: a {type table} alternative
// holding an abstract type whose instance names its one member declines by
// xsi:type, as every {type table} declaration's does, an abstract declared
// type's included, and so does b, of cc, the member a's unit binds, beside a,
// of ab, and h, the head, of a concrete type, whose particle m's element, of
// ab, is attributed to too. An xsi:type naming the abstract type itself or no
// member, and an element of an abstract type with no xsi:type, are charged by
// validate, which Decode runs first, and decode into nothing.
func TestDecodeAbstractTypeGuards(t *testing.T) {
	declines := []struct {
		name    string
		decls   string
		attrs   string
		content string
		into    target
		col     func(data []byte) int
	}{
		{"a {type table} alternative of an abstract type, naming its member", abstractAltMemberSchema, ` k="x" xsi:type="s:cc"`, `<s:a>x</s:a>`,
			into[abAltR](WithBranches[abAltR](abAltRCc{}, abAltRB0{})), func([]byte) int { return 1 }},
		{"an abstract {type definition} under a {type table}, its default selected, naming a member", abstractTableSchema, ` xsi:type="s:dd" m="w"`, "",
			into[abTabR](WithBranches[abTabR](abTabRCc{}, abTabRDd{})), func([]byte) int { return 1 }},
		{"a child of the member's type beside one of the abstract type", abstractSeqSchema, "", `<s:a xsi:type="s:cc"/><s:b xsi:type="s:cc"/>`,
			into[abSeqR](), func(data []byte) int { return bytes.Index(data, []byte("<s:b")) + 1 }},
		{"a substitution group's concrete head, its member's type abstract", abstractSubstSchema, "", `<s:h xsi:type="s:cc" k="v"/>`,
			into[abSubR](WithBranches[abSubGroup](abSubH{}, abSubM{})), func(data []byte) int { return bytes.Index(data, []byte("<s:h")) + 1 }},
	}
	for _, row := range declines {
		t.Run(row.name, func(t *testing.T) {
			schema := schemaOf(t, row.decls)
			data := instanceOf(row.attrs, row.content)
			mustAccept(t, schema, data)
			if err := row.into.check(schema); err != nil {
				t.Fatalf("CheckDecode = %v, want nil", err)
			}
			got, err := row.into.decode(schema, data)
			if got != nil {
				t.Fatalf("Decode = %v, want no value", got)
			}
			assertDecline(t, err, constructXsiType, 1, row.col(data))
		})
	}
	nonMember := abstractTypeOneSchema + `<xs:complexType name="o"><xs:sequence><xs:element name="a" type="xs:string"/></xs:sequence><xs:attribute name="k" type="xs:string"/></xs:complexType>`
	charged := []struct {
		name    string
		decls   string
		attrs   string
		content string
		into    target
		rule    string
	}{
		{"the document element naming the abstract type itself", abstractTypeOneSchema, ` xsi:type="s:ab"`, `<s:a>x</s:a>`, into[abOneR](), "cvc-type"},
		{"the document element naming a type that is no member", nonMember, ` xsi:type="s:o" k="v"`, `<s:a>x</s:a>`, into[abOneR](), "cvc-elt"},
		{"the document element with no xsi:type", abstractTypeOneSchema, "", `<s:a>x</s:a>`, into[abOneR](), "cvc-type"},
		{"a child of the abstract type with no xsi:type", abstractLocalSchema, "", `<s:a><s:x>v</s:x></s:a>`, into[abLocalR](), "cvc-type"},
		{"a {type table} alternative of an abstract type with no member, selected", abstractAltSchema, ` k="x"`, `<s:a>x</s:a>`, into[struct {
			A string
			K *string
		}](), "cvc-type"},
	}
	for _, row := range charged {
		t.Run(row.name, func(t *testing.T) {
			schema := schemaOf(t, row.decls)
			got, err := row.into.decode(schema, instanceOf(row.attrs, row.content))
			if got != nil {
				t.Fatalf("Decode = %v, want no value", got)
			}
			var de *DeclineError
			if rule, _ := xsderr.RuleOf(err); string(rule) != row.rule || errors.As(err, &de) {
				t.Errorf("Decode error = %v, want validate's %s", err, row.rule)
			}
		})
	}
}

// TestInstanceSelectorUnmatched pins instanceSelector.selected where no
// instance Decode validated reaches it: an element of abstractTypeTwoSchema's
// r with no xsi:type, with one that resolves to no type definition, and with
// one naming ab itself, which is none of r's governing types. Each is a plain
// error naming the element's instance Loc and pointing at key-overrides.
func TestInstanceSelectorUnmatched(t *testing.T) {
	schema := schemaOf(t, abstractTypeTwoSchema)
	decl, ok := schema.Element(rootName)
	if !ok {
		t.Fatal("the schema declares no s:r")
	}
	types, _, err := governingTypes(schema, decl, true)
	if err != nil {
		t.Fatal(err)
	}
	tr := &tableRoot{selector: instanceSelector{}, types: types}
	for _, row := range []struct {
		attrs string
		want  string
	}{
		{"", "codec: ?:1:1: element {urn:s}r carries no xsi:type, but one overriding its {type definition} (key-overrides) is required"},
		{` xsi:type="s:zz"`, `codec: ?:1:1: element {urn:s}r: its xsi:type "s:zz" names no type definition, but one overriding its {type definition} (key-overrides) is required`},
		{` xsi:type="s:ab"`, `codec: ?:1:1: element {urn:s}r: its xsi:type "s:ab" names {urn:s}ab, none of its governing types, the types that override its {type definition} (key-overrides)`},
	} {
		_, start, err := documentElement("", instanceOf(row.attrs, ""))
		if err != nil {
			t.Fatal(err)
		}
		i, err := instanceSelector{}.selected(tr, &pipeline{schema: schema}, start)
		if err == nil || err.Error() != row.want {
			t.Errorf("selected(%q) = %d, %v; want the error %q", row.attrs, i, err, row.want)
		}
	}
}

// xsiTypesOf returns, in document order, the expanded name the xsi:type of
// each element of data that carries one names, its value resolved against
// the namespace bindings in scope on that element (Datatypes §3.3.18), a
// QName with no prefix against the default namespace. A prefix bound nowhere
// fails t.
func xsiTypesOf(t *testing.T, data []byte) []xsd.QName {
	t.Helper()
	r := xmltree.NewReader("", bytes.NewReader(data))
	var names []xsd.QName
	for {
		tok, err := r.Token()
		if errors.Is(err, io.EOF) {
			return names
		}
		if err != nil {
			t.Fatalf("reading %s: %v", data, err)
		}
		start, ok := tok.(*xmltree.StartElement)
		if !ok {
			continue
		}
		a, carries := xsiType(start)
		if !carries {
			continue
		}
		space, local, ok := xmlqname.Resolve(a.Value(), start.LookupPrefix)
		if !ok {
			t.Fatalf("%s: the xsi:type %q of element %s does not resolve", data, a.Value(), start.Name().Local())
		}
		names = append(names, xsd.QName{Space: space, Local: local})
	}
}

// abRound returns a row that round-trips v, the value of the document
// element name, through Append and Decode under opts (roundTrip), the bytes
// want where want is not empty, and requires the xsi:types the written
// document carries to name types, in document order (xsiTypesOf). It is
// ttRound's, but for the name and that check.
func abRound[T any](name xsd.QName, v T, want string, types []xsd.QName, opts ...Option) func(*testing.T, *xsd.Schema) {
	return func(t *testing.T, schema *xsd.Schema) {
		t.Helper()
		data := roundTrip(t, schema, name, v, want, deepEqual[T], opts...)
		if got := xsiTypesOf(t, data); !slices.Equal(got, types) {
			t.Errorf("%s carries xsi:types naming %v, want %v", data, got, types)
		}
	}
}

// abstractRefSchema's r is a sequence of an <element ref> to e, of
// abstractKSchema's ab; abstractUnqualifiedSchema's r a sequence of a, of ab,
// declared form="unqualified", so in no namespace, though ab and cc are in
// urn:s; abstractExtensionSchema's r is of b, a sequence of a, whose one
// member d extends it adding c and a required attribute x.
const (
	abstractRefSchema         = abstractKSchema + `<xs:element name="e" type="s:ab"/><xs:element name="r"><xs:complexType><xs:sequence><xs:element ref="s:e"/></xs:sequence></xs:complexType></xs:element>`
	abstractUnqualifiedSchema = abstractKSchema + `<xs:element name="r"><xs:complexType><xs:sequence><xs:element name="a" type="s:ab" form="unqualified"/></xs:sequence></xs:complexType></xs:element>`
	abstractExtensionSchema   = `<xs:complexType name="b" abstract="true"><xs:sequence><xs:element name="a" type="xs:string"/></xs:sequence></xs:complexType>
		<xs:complexType name="d"><xs:complexContent><xs:extension base="s:b"><xs:sequence><xs:element name="c" type="xs:string"/></xs:sequence>
		<xs:attribute name="x" type="xs:string" use="required"/></xs:extension></xs:complexContent></xs:complexType><xs:element name="r" type="s:b"/>`
)

// TestAppendAbstractType pins Append's write of an element whose declaration
// has no {type table} and whose {type definition} is a complex type with
// {abstract} true: it carries xsi:type naming the governing type it is
// written as (encoder.writeXsiType), first among its attributes, so that
// validate accepts it (Structures §3.3.4.4 cvc-type clause 2, §3.3.4.3 cvc-elt
// clause 4) and Decode returns the value: as the document element, of one
// member and of two, of empty, element-only and choice content, nillable in
// either arm, its xsi:nil last; as a local particle beside one of the member's
// own type, which carries none, attributed by name and by a Matcher, in an
// occurrence field and a flattened particle; as an <element ref>'s and a
// substitution group's member; and as an unqualified local element, in no
// namespace, whose type is in urn:s, spelled under a prefix Append declares on
// that element. A declaration with no member gives the interface alone: an
// optional particle of it writes nothing, and a required one is item 6 of
// Append's doc.
func TestAppendAbstractType(t *testing.T) {
	str := func(s string) *string { return &s }
	cc := []xsd.QName{sname("cc")}
	rows := []struct {
		name  string
		decls string
		run   func(*testing.T, *xsd.Schema)
	}{
		{"document element, one member", abstractTypeOneSchema,
			abRound(rootName, abOneR{A: "x", K: str("v")}, `<r xmlns="urn:s" xmlns:p1="http://www.w3.org/2001/XMLSchema-instance" p1:type="c1" k="v"><a>x</a></r>`, []xsd.QName{sname("c1")})},
		{"document element, two members, the second", abstractTypeTwoSchema,
			abRound(rootName, abR(abRC2{C2: abC2{A: "x", M: str("w")}}), "", []xsd.QName{sname("c2")}, WithBranches[abR](abRC1{}, abRC2{}))},
		{"document element, one member of empty content adding nothing", abstractRootSchema, abRound(rootName, struct{}{}, "", cc)},
		{"document element, one member extending it by a particle and a required attribute", abstractExtensionSchema,
			abRound(rootName, struct{ A, C, X string }{A: "a", C: "c", X: "x"}, "", []xsd.QName{sname("d")})},
		{"document element, one member whose content is a choice", abstractChoiceSchema,
			abRound(rootName, abChR(abChRB{B: 3}), "", cc, WithBranches[abChR](abChRA{}, abChRB{}))},
		{"a nillable declaration, its Content arm", abstractKSchema + `<xs:element name="r" type="s:ab" nillable="true"/>`,
			abRound(rootName, nillable[abK, abK](content[abK, abK]{Content: abK{K: str("v")}}), "", cc, nilArms[abK, abK]())},
		{"a nillable declaration, its Nilled arm", abstractKSchema + `<xs:element name="r" type="s:ab" nillable="true"/>`,
			abRound(rootName, nillable[abK, abK](nilled[abK, abK]{Attributes: abK{K: str("v")}}),
				`<r xmlns="urn:s" xmlns:p1="http://www.w3.org/2001/XMLSchema-instance" p1:type="cc" k="v" p1:nil="true"/>`, cc, nilArms[abK, abK]())},
		{"a local particle beside one of the member's own type", abstractSeqSchema, abRound(rootName, abSeqR{A: abK{K: str("v")}, B: &abK{}}, "", cc)},
		{"a local particle attributed by a Matcher", abstractMatcherSchema, abRound(rootName, abMatchR{B: "x", A2: &abK{K: str("v")}}, "", []xsd.QName{sname("cc"), sname("cc")})},
		{"an occurrence field's item", abstractOccursSchema,
			abRound(rootName, abOccR{Sequence: []abOccSeq{{A: abK{K: str("v")}, B: "x"}, {B: "y"}}}, "", []xsd.QName{sname("cc"), sname("cc")})},
		{"a flattened particle", abstractFlatSchema,
			abRound(rootName, abFlatR{Choice: []abFlatChoice{abFlatB{B: "x"}, abFlatA{A: abK{K: str("v")}}}}, "", cc, WithBranches[abFlatChoice](abFlatA{}, abFlatB{}))},
		{"an <element ref>", abstractRefSchema, abRound(rootName, struct{ E abK }{E: abK{K: str("v")}}, "", cc)},
		{"a substitution group's member", abstractSubstSchema, abRound(rootName, abSubR{H: abSubM{M: abK{K: str("v")}}}, "", cc, WithBranches[abSubGroup](abSubH{}, abSubM{}))},
		{"an optional local element, present", abstractLocalSchema, abRound(rootName, abLocalR{A: &abLocalCc{X: "v"}}, "", cc)},
		{"an unqualified local element, its type in urn:s", abstractUnqualifiedSchema,
			abRound(rootName, struct{ A abK }{A: abK{K: str("v")}},
				`<r xmlns="urn:s"><a xmlns="" xmlns:p1="urn:s" xmlns:p2="http://www.w3.org/2001/XMLSchema-instance" p2:type="p1:cc" k="v"/></r>`, cc)},
		{"an optional local element of no member, absent", abstractParticleSchema, abRound(rootName, abNoneR{}, `<r xmlns="urn:s"/>`, nil, WithBranches[abNone]())},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			row.run(t, schemaOf(t, row.decls))
		})
	}
	t.Run("a required local element of no member", func(t *testing.T) {
		schema := schemaOf(t, `<xs:complexType name="ab" abstract="true"/><xs:element name="r"><xs:complexType><xs:sequence><xs:element name="a" type="s:ab"/></xs:sequence></xs:complexType></xs:element>`)
		_, err := appendChecked(t, nil, schema, strict.New(), rootName, abNoneR{}, WithBranches[abNone]())
		invalidValue(t, err, "codec: Append: abNoneR.A is nil, the sealed interface over the governing types of element {urn:s}a declared at s.xsd:1:274, which holds no element where one is written")
	})
}

// TestAppendAbstractTypeNamespaces pins the spelling of the xsi:type Append
// writes across namespaces. A document element in no namespace of foo, whose
// one member fixedType is a restriction (ctA002's shape), is written with
// fixedType unprefixed. The other rows read a.xsd, in urn:a, which imports o.xsd,
// in urn:o, and n.xsd, in no namespace, each declaring an abstract type with
// one member adding k: an element in urn:a of o:ab is written with xsi:type
// pN:cc, and a local unqualified element of nab, in no namespace, inside one
// in urn:a, with ncc unprefixed under xmlns="". An element in urn:a of nab,
// the document element's, a qualified local particle's, an <element ref>'s
// and a substitution group's member's, h's member m, is written under no
// default namespace, its name pN:Local, with ncc unprefixed (encoder.startTag).
// w, in urn:a, is of n.xsd's mab, whose members are acc, in urn:a, adding j,
// and n.xsd's mcc: each branch is written with an xsi:type naming it, acc's
// element binding urn:a as its default, mcc's none, and CheckAppend accepts
// the declaration. ch, in urn:a, of n.xsd's chab, whose content is a choice
// of a and b and whose one member is chcc, and nl, in urn:a, of nab and
// nillable, in its Nilled arm, are written so too, an xsi:type in no namespace
// read by each startTag caller that writes one (encoder.xsiType).
func TestAppendAbstractTypeNamespaces(t *testing.T) {
	const member = `<xs:complexType name="%[1]sab" abstract="true"/><xs:complexType name="%[1]scc"><xs:complexContent><xs:extension base="%[2]sab"><xs:attribute name="k" type="xs:string"/></xs:extension></xs:complexContent></xs:complexType>`
	schema, err := parser.Parse("a.xsd", parser.WithResolver(loader.Map(map[string]string{
		"a.xsd": `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:o="urn:o" xmlns:a="urn:a" targetNamespace="urn:a">
		  <xs:import namespace="urn:o" schemaLocation="o.xsd"/><xs:import schemaLocation="n.xsd"/>
		  <xs:element name="r" type="o:ab"/>
		  <xs:element name="u"><xs:complexType><xs:sequence><xs:element name="y" type="nab"/></xs:sequence></xs:complexType></xs:element>
		  <xs:element name="n" type="nab"/>
		  <xs:element name="p"><xs:complexType><xs:sequence><xs:element name="x" type="nab" form="qualified"/></xs:sequence></xs:complexType></xs:element>
		  <xs:element name="g"><xs:complexType><xs:sequence><xs:element ref="a:n"/></xs:sequence></xs:complexType></xs:element>
		  <xs:element name="h"/><xs:element name="m" type="nab" substitutionGroup="a:h"/>
		  <xs:element name="q"><xs:complexType><xs:sequence><xs:element ref="a:h"/></xs:sequence></xs:complexType></xs:element>
		  <xs:complexType name="acc"><xs:complexContent><xs:extension base="mab"><xs:attribute name="j" type="xs:string"/></xs:extension></xs:complexContent></xs:complexType>
		  <xs:element name="w" type="mab"/>
		  <xs:element name="ch" type="chab"/><xs:element name="nl" type="nab" nillable="true"/>
		</xs:schema>`,
		"o.xsd": `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:o="urn:o" targetNamespace="urn:o">` + fmt.Sprintf(member, "", "o:") + `</xs:schema>`,
		"n.xsd": `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">` + fmt.Sprintf(member, "n", "n") + fmt.Sprintf(member, "m", "m") +
			`<xs:complexType name="chab" abstract="true"><xs:choice><xs:element name="a" type="xs:string"/><xs:element name="b" type="xs:int"/></xs:choice></xs:complexType>
			<xs:complexType name="chcc"><xs:complexContent><xs:extension base="chab"/></xs:complexContent></xs:complexType></xs:schema>`,
	})))
	if err != nil {
		t.Fatal(err)
	}
	aname := func(local string) xsd.QName { return xsd.QName{Space: "urn:a", Local: local} }
	str := func(s string) *string { return &s }
	t.Run("a document element and its type in no namespace, its one member a restriction", func(t *testing.T) {
		schema := parseString(t, `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
		  <xs:complexType name="foo" abstract="true"><xs:attribute name="a" type="xs:string"/></xs:complexType>
		  <xs:complexType name="fixedType"><xs:complexContent><xs:restriction base="foo"><xs:attribute name="a" type="xs:string" use="required"/></xs:restriction></xs:complexContent></xs:complexType>
		  <xs:element name="root" type="foo"/>
		</xs:schema>`)
		abRound(xsd.QName{Local: "root"}, struct{ A string }{A: "v"}, `<root xmlns:p1="http://www.w3.org/2001/XMLSchema-instance" p1:type="fixedType" a="v"/>`,
			[]xsd.QName{{Local: "fixedType"}})(t, schema)
	})
	t.Run("a type in another namespace", func(t *testing.T) {
		abRound(aname("r"), abK{K: str("v")}, `<r xmlns="urn:a" xmlns:p1="urn:o" xmlns:p2="http://www.w3.org/2001/XMLSchema-instance" p2:type="p1:cc" k="v"/>`,
			[]xsd.QName{{Space: "urn:o", Local: "cc"}})(t, schema)
	})
	t.Run("an element and its type in no namespace, inside one in a namespace", func(t *testing.T) {
		abRound(aname("u"), struct{ Y abK }{Y: abK{K: str("v")}}, `<u xmlns="urn:a"><y xmlns="" xmlns:p1="http://www.w3.org/2001/XMLSchema-instance" p1:type="ncc" k="v"/></u>`,
			[]xsd.QName{{Local: "ncc"}})(t, schema)
	})
	ncc := []xsd.QName{{Local: "ncc"}}
	xsi := `xmlns:p2="http://www.w3.org/2001/XMLSchema-instance" p2:type="ncc" k="v"`
	for _, row := range []struct {
		name string
		run  func(*testing.T, *xsd.Schema)
	}{
		{"the document element", abRound(aname("n"), abK{K: str("v")}, `<p1:n xmlns:p1="urn:a" `+xsi+`/>`, ncc)},
		{"a qualified local particle", abRound(aname("p"), struct{ X abK }{X: abK{K: str("v")}}, `<p xmlns="urn:a"><p1:x xmlns="" xmlns:p1="urn:a" `+xsi+`/></p>`, ncc)},
		{"an <element ref>", abRound(aname("g"), struct{ N abK }{N: abK{K: str("v")}}, `<g xmlns="urn:a"><p1:n xmlns="" xmlns:p1="urn:a" `+xsi+`/></g>`, ncc)},
		{"a substitution group's member", abRound(aname("q"), struct{ H abNsGroup }{H: abNsM{M: abK{K: str("v")}}},
			`<q xmlns="urn:a"><p1:m xmlns="" xmlns:p1="urn:a" `+xsi+`/></q>`, ncc, WithBranches[abNsGroup](abNsH{}, abNsM{}))},
		{"two members, the one in the element's namespace", abRound(aname("w"), abNsW(abNsWAcc{Acc: struct{ J *string }{J: str("v")}}),
			`<w xmlns="urn:a" xmlns:p1="http://www.w3.org/2001/XMLSchema-instance" p1:type="acc" j="v"/>`, []xsd.QName{aname("acc")}, WithBranches[abNsW](abNsWAcc{}, abNsWMcc{}))},
		{"two members, the one in no namespace", abRound(aname("w"), abNsW(abNsWMcc{Mcc: abK{K: str("v")}}),
			`<p1:w xmlns:p1="urn:a" xmlns:p2="http://www.w3.org/2001/XMLSchema-instance" p2:type="mcc" k="v"/>`, []xsd.QName{{Local: "mcc"}}, WithBranches[abNsW](abNsWAcc{}, abNsWMcc{}))},
		{"a member whose content is a choice", abRound(aname("ch"), abChR(abChRB{B: 3}),
			`<p1:ch xmlns:p1="urn:a" xmlns:p2="http://www.w3.org/2001/XMLSchema-instance" p2:type="chcc"><b>3</b></p1:ch>`, []xsd.QName{{Local: "chcc"}}, WithBranches[abChR](abChRA{}, abChRB{}))},
		{"a nillable declaration, its Nilled arm", abRound(aname("nl"), nillable[abK, abK](nilled[abK, abK]{Attributes: abK{K: str("v")}}),
			`<p1:nl xmlns:p1="urn:a" `+xsi+` p2:nil="true"/>`, ncc, nilArms[abK, abK]())},
	} {
		t.Run(row.name, func(t *testing.T) {
			row.run(t, schema)
		})
	}
	if err := CheckAppend[abNsW](schema, aname("w"), WithBranches[abNsW](abNsWAcc{}, abNsWMcc{})); err != nil {
		t.Errorf("CheckAppend of w, its members in urn:a and in no namespace = %v, want nil", err)
	}
}
