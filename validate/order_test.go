package validate_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/validate"
	"github.com/kud360/goxsd8/validate/xmlsrc"
	"github.com/kud360/goxsd8/value"
)

// orderSmall is the namespace urn:t with small, xs:int at most 5, and the
// elements the rows below assess.
const orderSmall = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:t="urn:t" targetNamespace="urn:t" elementFormDefault="qualified">
  <xs:simpleType name="small"><xs:restriction base="xs:int"><xs:maxInclusive value="5"/></xs:restriction></xs:simpleType>
  <xs:element name="r">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="e" type="t:small"/>
        <xs:element name="f" type="t:small"/>
      </xs:sequence>
    </xs:complexType>
  </xs:element>
  <xs:element name="q">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="e" type="t:small"/>
      </xs:sequence>
      <xs:attribute name="a" type="t:small"/>
    </xs:complexType>
  </xs:element>
  <xs:element name="k">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="e" type="t:small" maxOccurs="unbounded"/>
      </xs:sequence>
    </xs:complexType>
    <xs:unique name="u"><xs:selector xpath="t:e"/><xs:field xpath="."/></xs:unique>
  </xs:element>
  <xs:element name="x" fixed="">
    <xs:complexType mixed="true">
      <xs:sequence>
        <xs:element name="e" type="t:small" minOccurs="0"/>
      </xs:sequence>
    </xs:complexType>
  </xs:element>
</xs:schema>`

// orderAsserting declares r in urn:t, asserting fewer than three small e
// children.
const orderAsserting = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:t="urn:t" targetNamespace="urn:t" elementFormDefault="qualified">
  <xs:element name="r">
    <xs:complexType>
      <xs:sequence><xs:element name="e" maxOccurs="unbounded"><xs:simpleType><xs:restriction base="xs:int"><xs:maxInclusive value="5"/></xs:restriction></xs:simpleType></xs:element></xs:sequence>
      <xs:assert test="count(t:e) lt 3"/>
    </xs:complexType>
  </xs:element>
</xs:schema>`

// orderAttributes declares q with an optional int a, a required int b, and a
// QName d whose default "p:x" binds no prefix p, i of the simple type xs:int,
// and s, an xs:int simple-content extension carrying an int a.
const orderAttributes = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:element name="q">
    <xs:complexType>
      <xs:attribute name="a" type="xs:int"/>
      <xs:attribute name="b" type="xs:int" use="required"/>
    </xs:complexType>
  </xs:element>
  <xs:element name="d">
    <xs:complexType>
      <xs:attribute name="a" type="xs:int"/>
      <xs:attribute name="d" type="xs:QName" default="p:x"/>
    </xs:complexType>
  </xs:element>
  <xs:element name="i" type="xs:int"/>
  <xs:element name="s">
    <xs:complexType><xs:simpleContent><xs:extension base="xs:int">
      <xs:attribute name="a" type="xs:int"/>
    </xs:extension></xs:simpleContent></xs:complexType>
  </xs:element>
</xs:schema>`

// orderIDs declares r in urn:t over e children carrying an ID, an IDREF and a
// small n.
const orderIDs = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:t="urn:t" targetNamespace="urn:t" elementFormDefault="qualified">
  <xs:element name="r">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="e" maxOccurs="unbounded">
          <xs:complexType>
            <xs:attribute name="id" type="xs:ID"/>
            <xs:attribute name="ref" type="xs:IDREF"/>
            <xs:attribute name="n"><xs:simpleType><xs:restriction base="xs:int"><xs:maxInclusive value="5"/></xs:restriction></xs:simpleType></xs:attribute>
          </xs:complexType>
        </xs:element>
      </xs:sequence>
    </xs:complexType>
  </xs:element>
</xs:schema>`

// orderScoped declares k in urn:t over e children, each with an optional int v
// and a required int w, and k's xs:unique over the e children's v.
const orderScoped = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:t="urn:t" targetNamespace="urn:t" elementFormDefault="qualified">
  <xs:element name="k">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="e" maxOccurs="unbounded">
          <xs:complexType>
            <xs:attribute name="v" type="xs:int"/>
            <xs:attribute name="w" type="xs:int" use="required"/>
          </xs:complexType>
        </xs:element>
      </xs:sequence>
    </xs:complexType>
    <xs:unique name="u"><xs:selector xpath="t:e"/><xs:field xpath="@v"/></xs:unique>
  </xs:element>
</xs:schema>`

// orderDeclined declares r over c children, each type carrying an assertion
// whose {test} calls fn:unparsed-text, which the engine declines.
const orderDeclined = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:element name="r">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="c">
          <xs:complexType><xs:assert test="unparsed-text('x') eq ''"/></xs:complexType>
        </xs:element>
      </xs:sequence>
      <xs:assert test="unparsed-text('x') eq ''"/>
    </xs:complexType>
  </xs:element>
</xs:schema>`

// orderDeclinedValues declares r over an e whose attribute id is of aid, and k
// over e children whose attribute v is of ai and k's xs:unique over that v,
// each followed by c, whose type carries a declined assertion. aid and ai are
// restrictions of xs:ID and xs:int carrying an assertions facet whose {test}
// the engine declines.
const orderDeclinedValues = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:simpleType name="aid"><xs:restriction base="xs:ID"><xs:assertion test="unparsed-text('x') eq ''"/></xs:restriction></xs:simpleType>
  <xs:simpleType name="ai"><xs:restriction base="xs:int"><xs:assertion test="unparsed-text('x') eq ''"/></xs:restriction></xs:simpleType>
  <xs:complexType name="ct"><xs:assert test="unparsed-text('x') eq ''"/></xs:complexType>
  <xs:element name="r">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="e"><xs:complexType><xs:attribute name="id" type="aid"/></xs:complexType></xs:element>
        <xs:element name="c" type="ct"/>
      </xs:sequence>
    </xs:complexType>
  </xs:element>
  <xs:element name="k">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="e" maxOccurs="unbounded"><xs:complexType><xs:attribute name="v" type="ai"/></xs:complexType></xs:element>
        <xs:element name="c" type="ct"/>
      </xs:sequence>
    </xs:complexType>
    <xs:unique name="u"><xs:selector xpath="e"/><xs:field xpath="@v"/></xs:unique>
  </xs:element>
</xs:schema>`

// orderGoverned declares r over one strictly assessed wildcard child and a
// top-level kid whose {substitution group affiliations} name an absent nosuch,
// and g over e, an xs:int whose one type alternative selects xs:error.
const orderGoverned = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:element name="r">
    <xs:complexType><xs:sequence><xs:any processContents="strict"/></xs:sequence></xs:complexType>
  </xs:element>
  <xs:element name="kid" substitutionGroup="nosuch"/>
  <xs:element name="g">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="e" type="xs:int"><xs:alternative type="xs:error"/></xs:element>
      </xs:sequence>
    </xs:complexType>
  </xs:element>
</xs:schema>`

// The lists [validate.Result.Violations] and [validate.Result.Unevaluated]
// return are in the order each method's doc states, which is not document
// order: each row pins one whole list as "line:col rule" entries, and clause,
// where set, is a substring of the last entry's Msg naming which check of its
// rule it is. Rows 1, 3 to 9 and 11 to 13 each carry a check settled once an
// element's attributes, [[children]] or whole walk are exhausted, after a
// charge at a later location; row 2 is the guard that siblings stay in document
// order, row 10 that the parent's cvc-complex-content charge at a child its
// {content type} does not admit precedes that child's own cvc-type charge
// there, row 14 that a cvc-identity-constraint charge at an element's location
// follows that element's own charge there, and rows 17 and 18 pin that the
// parent's cvc-assess-elt and cvc-complex-type clause 5 charges at a child's
// location follow that child's cvc-elt charge there, an order the Violations
// doc does not promise. Rows 15 and 16 are the records Unevaluated does not
// order as Violations does: a cvc-id record at an attribute, and a
// cvc-identity-constraint record at an attribute field node, each ahead of that
// attribute's own record and of a later sibling's.
func TestViolationsAreListedInWalkOrder(t *testing.T) {
	for _, tc := range []struct {
		name, schema, doc string
		unevaluated       bool
		want              []string
		clause            string
	}{
		{"R1 assertion after its element's children", orderAsserting,
			"<r xmlns=\"urn:t\">\n  <e>9</e>\n  <e>1</e>\n  <e>1</e>\n  <e>9</e>\n</r>", false,
			[]string{"2:3 cvc-type", "5:3 cvc-type", "1:1 cvc-assertion"}, ""},
		{"R2 siblings in document order", orderSmall,
			"<k xmlns=\"urn:t\">\n  <e>9</e>\n  <e>8</e>\n</k>", false,
			[]string{"2:3 cvc-type", "3:3 cvc-type"}, ""},
		{"R3 content ending short after a child's charge", orderSmall,
			"<r xmlns=\"urn:t\">\n  <e>9</e>\n</r>", false,
			[]string{"2:3 cvc-type", "1:1 cvc-complex-content"}, ""},
		{"R4 content ending short after an attribute's charge", orderSmall,
			"<q xmlns=\"urn:t\" a=\"9\"/>", false,
			[]string{"1:18 cvc-attribute", "1:1 cvc-complex-content"}, ""},
		{"R5 required attribute absent after an attribute's charge", orderAttributes,
			"<q a=\"x\"/>", false,
			[]string{"1:4 cvc-attribute", "1:1 cvc-complex-type"}, "clause 3"},
		{"R6 simple-content value after an attribute's charge", orderAttributes,
			"<s a=\"x\">notint</s>", false,
			[]string{"1:4 cvc-attribute", "1:1 cvc-complex-type"}, "clause 1.2"},
		{"R13 simple-typed value after an attribute's charge", orderAttributes,
			"<i a=\"x\">notint</i>", false,
			[]string{"1:4 cvc-type", "1:1 cvc-type"}, "clause 3.1.3"},
		{"R7 fixed value after a child's charge", orderSmall,
			"<x xmlns=\"urn:t\">\n  <e>9</e>\n</x>", false,
			[]string{"2:3 cvc-type", "1:1 cvc-elt"}, ""},
		{"R8 identity constraint after the scoping element's subtree", orderSmall,
			"<k xmlns=\"urn:t\">\n  <e>1</e>\n  <e>1</e>\n  <e>9</e>\n</k>", false,
			[]string{"4:3 cvc-type", "3:3 cvc-identity-constraint"}, ""},
		{"R9 cvc-id after the whole walk", orderIDs,
			"<r xmlns=\"urn:t\">\n  <e id=\"a\"/>\n  <e id=\"a\" ref=\"zz\"/>\n  <e n=\"9\"/>\n</r>", false,
			[]string{"4:6 cvc-attribute", "3:6 cvc-id", "3:13 cvc-id"}, ""},
		{"R10 parent's content-model charge at a child before the child's value charge", orderSmall,
			"<r xmlns=\"urn:t\">\n  <f>9</f>\n  <e>1</e>\n</r>", false,
			[]string{"2:3 cvc-complex-content", "2:3 cvc-type"}, ""},
		{"R11 defaulted attribute after an attribute's charge", orderAttributes,
			"<d a=\"x\"/>", false,
			[]string{"1:4 cvc-attribute", "1:1 cvc-complex-type"}, "clause 4"},
		{"R14 element's own charge before its scoping element's identity constraint there", orderScoped,
			"<k xmlns=\"urn:t\">\n  <e v=\"1\" w=\"1\"/>\n  <e v=\"1\"/>\n</k>", false,
			[]string{"3:3 cvc-complex-type", "3:3 cvc-identity-constraint"}, ""},
		{"R12 declined assertion after its element's children", orderDeclined,
			"<r>\n  <c/>\n</r>", true,
			[]string{"2:3 cvc-assertion", "1:1 cvc-assertion"}, ""},
		{"R15 cvc-id record at the attribute it could not read", orderDeclinedValues,
			"<r>\n  <e id=\"a\"/>\n  <c/>\n</r>", true,
			[]string{"2:6 cvc-id", "2:6 cvc-assertions-valid", "3:3 cvc-assertion"}, ""},
		{"R16 cvc-identity-constraint record at the field node it could not read", orderDeclinedValues,
			"<k>\n  <e v=\"1\"/>\n  <c/>\n</k>", true,
			[]string{"2:6 cvc-identity-constraint", "2:6 cvc-assertions-valid", "3:3 cvc-assertion"}, ""},
		{"R17 strict wildcard's charge at a child after the child's cvc-elt charge", orderGoverned,
			"<r>\n  <kid/>\n</r>", false,
			[]string{"2:3 cvc-elt", "2:3 cvc-assess-elt"}, ""},
		{"R18 local declaration's charge at a child between the child's cvc-elt and value charges", orderGoverned,
			"<g xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\" xmlns:xs=\"http://www.w3.org/2001/XMLSchema\">\n  <e xsi:type=\"xs:string\">1</e>\n</g>", false,
			[]string{"2:3 cvc-elt", "2:3 cvc-complex-type", "2:3 cvc-type"}, ""},
	} {
		res := orderAssess(t, "order.xml", tc.schema, tc.doc)
		var got, msgs []string
		if tc.unevaluated {
			for _, u := range res.Unevaluated() {
				got = append(got, fmt.Sprintf("%d:%d %s", u.Loc().Line, u.Loc().Col, u.Rule()))
				msgs = append(msgs, u.Msg())
			}
		}
		if !tc.unevaluated {
			for _, e := range res.Violations() {
				got = append(got, fmt.Sprintf("%d:%d %s", e.Loc.Line, e.Loc.Col, e.Rule))
				msgs = append(msgs, e.Msg)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: listed %q, want %q", tc.name, got, tc.want)
			continue
		}
		if tc.clause != "" && !strings.Contains(msgs[len(msgs)-1], tc.clause) {
			t.Errorf("%s: last Msg = %q, want %s", tc.name, msgs[len(msgs)-1], tc.clause)
		}
	}
}

// orderAssess assesses doc, read as uri, against schemaText under strict.New(),
// failing t unless both read and the walk reached the document's end.
func orderAssess(t *testing.T, uri, schemaText, doc string) *validate.Result {
	t.Helper()
	return orderAssessWith(t, strict.New(), uri, schemaText, doc)
}

// orderAssessWith is orderAssess under backend, which both the parse and the
// validator are built with.
func orderAssessWith(t *testing.T, backend value.Backend, uri, schemaText, doc string) *validate.Result {
	t.Helper()
	schema, err := parser.Parse("order.xsd",
		parser.WithBackend(backend),
		parser.WithResolver(loader.Map(map[string]string{"order.xsd": schemaText})))
	if err != nil {
		t.Fatalf("parser.Parse: %v", err)
	}
	v, err := validate.New(schema, backend)
	if err != nil {
		t.Fatalf("validate.New: %v", err)
	}
	res, err := xmlsrc.Validate(v, strings.NewReader(doc), xmlsrc.WithURI(uri))
	if err != nil {
		t.Fatalf("xmlsrc.Validate: %v", err)
	}
	if res.Err() != nil {
		t.Fatalf("Err() = %v, want the walk to reach the end", res.Err())
	}
	return res
}
