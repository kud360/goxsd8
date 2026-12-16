package validate_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/native"
	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/value"
)

// agreeKeyref is a no-namespace r holding k elements whose @v is keyType and
// f elements whose @v is refType, with a key K over k/@v and a keyref R over
// f/@v referring to it.
func agreeKeyref(keyType, refType string) string {
	return fmt.Sprintf(`<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:element name="r">
    <xs:complexType>
      <xs:sequence>
        <xs:element name="k" maxOccurs="unbounded"><xs:complexType><xs:attribute name="v" type="xs:%s"/></xs:complexType></xs:element>
        <xs:element name="f" maxOccurs="unbounded"><xs:complexType><xs:attribute name="v" type="xs:%s"/></xs:complexType></xs:element>
      </xs:sequence>
    </xs:complexType>
    <xs:key name="K"><xs:selector xpath="k"/><xs:field xpath="@v"/></xs:key>
    <xs:keyref name="R" refer="K"><xs:selector xpath="f"/><xs:field xpath="@v"/></xs:keyref>
  </xs:element>
</xs:schema>`, keyType, refType)
}

// agreeBackends are the two backends the rows below must decide alike under.
// Package native's doc states which xs:decimal-derived types native.New()
// maps apart from strict.New().
var agreeBackends = []struct {
	name    string
	backend func() value.Backend
}{
	{"strict", strict.New},
	{"native", native.New},
}

// A key member and a keyref member validated against different types derived
// from xs:decimal are one value where their numbers are one, whatever either
// backend maps each type to: xmlschema11-2.md §2.2.1 makes "+2" as decimal,
// integer and byte one value, identical and equal, so cvc-identity-constraint
// clause 4.3 finds the keyref's ·key-sequence· in the key's table, decided,
// and nothing is recorded. The rows are the native mapping's types against
// strict's (int, long, unsignedInt against integer, decimal) in both
// directions; a lexical differing from the key's (05, 5.0) shows the pair is
// compared as values, not as lexicals.
//
// Each native row charges clause 4.3 under a sameAcrossTypes that asks the two
// members' own values (sameValue(a.v, b.v)) instead of re-reading them in
// their ·primitive· value space: native's int64 value is not equal to strict's
// xs:decimal one. Every strict row passes under that mutation.
func TestKeyrefMatchAcrossDecimalTypesAgreesAcrossBackends(t *testing.T) {
	for _, tc := range []struct{ keyType, refType, key, ref string }{
		{"int", "integer", "5", "05"},
		{"int", "integer", "05", "5"},
		{"integer", "int", "5", "05"},
		{"long", "decimal", "5", "5.0"},
		{"unsignedInt", "integer", "5", "05"},
	} {
		for _, b := range agreeBackends {
			res := orderAssessWith(t, b.backend(), "agree.xml", agreeKeyref(tc.keyType, tc.refType),
				fmt.Sprintf(`<r><k v="%s"/><f v="%s"/></r>`, tc.key, tc.ref))
			if got := res.Violations(); len(got) != 0 {
				t.Errorf("%s: key xs:%s %q, keyref xs:%s %q: Violations() = %v, want none", b.name, tc.keyType, tc.key, tc.refType, tc.ref, got)
			}
			if got := res.Unevaluated(); len(got) != 0 {
				t.Errorf("%s: key xs:%s %q, keyref xs:%s %q: Unevaluated() = %d records, want none: the match is decided", b.name, tc.keyType, tc.key, tc.refType, tc.ref, len(got))
			}
		}
	}
}

// Two different numbers are two values, so a keyref member 6 matches no key
// member 5 and cvc-identity-constraint clause 4.3 charges it under both
// backends. The types differ on every row, so the pair goes through
// sameAcrossTypes and not the one-type sameValue path: each row is silent under
// a sameAcrossTypes answering every pair (true, true).
func TestKeyrefMissAcrossDecimalTypesAgreesAcrossBackends(t *testing.T) {
	for _, tc := range []struct{ keyType, refType string }{
		{"int", "integer"},
		{"integer", "int"},
	} {
		for _, b := range agreeBackends {
			res := orderAssessWith(t, b.backend(), "agree.xml", agreeKeyref(tc.keyType, tc.refType),
				`<r><k v="5"/><f v="6"/></r>`)
			got := res.Violations()
			if len(got) != 1 || got[0].Rule != "cvc-identity-constraint" || !strings.Contains(got[0].Msg, "clause 4.3 ") {
				t.Errorf("%s: key xs:%s 5, keyref xs:%s 6: Violations() = %v, want one cvc-identity-constraint clause 4.3 charge", b.name, tc.keyType, tc.refType, got)
			}
		}
	}
}

// agreeSchema is a no-namespace schema of the declarations decls.
func agreeSchema(decls string) string {
	return `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">` + decls + `</xs:schema>`
}

// agreeUnion is the <union> of memberTypes, the {variety} every row below
// declares its value under, directly or as a list's item type.
func agreeUnion(memberTypes string) string {
	return `<xs:union memberTypes="` + memberTypes + `"/>`
}

// agreeAnonymous is an anonymous simple type of the derivation derivation.
func agreeAnonymous(derivation string) string {
	return `<xs:simpleType>` + derivation + `</xs:simpleType>`
}

// agreeEnumerated is a simple type U restricting the anonymous union of
// memberTypes by one enumeration member, and an element r of type U.
func agreeEnumerated(memberTypes, member string) string {
	return agreeSchema(`<xs:simpleType name="U"><xs:restriction>` + agreeAnonymous(agreeUnion(memberTypes)) +
		`<xs:enumeration value="` + member + `"/></xs:restriction></xs:simpleType><xs:element name="r" type="U"/>`)
}

// agreeFixed is a simple type U, the union of memberTypes, and an element r of
// type U fixed to fixed.
func agreeFixed(memberTypes, fixed string) string {
	return agreeSchema(`<xs:simpleType name="U">` + agreeUnion(memberTypes) + `</xs:simpleType>` +
		`<xs:element name="r" type="U" fixed="` + fixed + `"/>`)
}

// agreeUnionDecls are U, the union of xs:long and xs:decimal, a global
// attribute g of type U fixed to "1", and a global attribute a of type U with
// no value constraint, which the attribute rows below declare or reference.
const agreeUnionDecls = `<xs:simpleType name="U"><xs:union memberTypes="xs:long xs:decimal"/></xs:simpleType>` +
	`<xs:attribute name="g" type="U" fixed="1"/><xs:attribute name="a" type="U"/>`

// agreeLongDecimalRows are the rows whose two values — one of an enumeration
// or fixed {value}, one of the instance — the union or list type dispatches to
// different members, xs:long and a member of xs:decimal's family, which
// native.New() maps to different Go values and strict.New() to one. Both are
// in xs:decimal's value space, its ·primitive·'s, where "1" and "1.0" are one
// value (Datatypes §2.2.1, §2.2.2), so cvc-enumeration-valid, cvc-elt clause
// 5.2.2.2.2, cvc-attribute clause 4 and cvc-au find them equal under both
// backends. Each want is the row's verdict for the instance value; a guard row
// names the one charge both backends make, its Rule and a substring of its
// Msg.
var agreeLongDecimalRows = []struct {
	name, schema, doc string
	wantRule, wantMsg string
}{
	{"enumeration 1, instance 1.0", agreeEnumerated("xs:long xs:decimal", "1"), `<r>1.0</r>`, "", ""},
	{"enumeration 1.0, instance 1", agreeEnumerated("xs:long xs:decimal", "1.0"), `<r>1</r>`, "", ""},
	{"enumeration 1, instance 2", agreeEnumerated("xs:long xs:decimal", "1"), `<r>2</r>`, "cvc-type", "[cvc-enumeration-valid]"},
	{"element fixed 1, instance 1.0", agreeFixed("xs:long xs:decimal", "1"), `<r>1.0</r>`, "", ""},
	{"element fixed 1, instance 2", agreeFixed("xs:long xs:decimal", "1"), `<r>2</r>`, "cvc-elt", "cvc-elt clause 5.2.2.2.2"},
	{"element fixed 1, instance 1.0 between spaces", agreeFixed("xs:long xs:decimal", "1"), `<r> 1.0 </r>`, "", ""},
	{"(a) local attribute fixed 1, instance 1.0", agreeSchema(agreeUnionDecls +
		`<xs:element name="r"><xs:complexType><xs:attribute name="v" type="U" fixed="1"/></xs:complexType></xs:element>`), `<r v="1.0"/>`, "", ""},
	{"(a) local attribute fixed 1, instance 2", agreeSchema(agreeUnionDecls +
		`<xs:element name="r"><xs:complexType><xs:attribute name="v" type="U" fixed="1"/></xs:complexType></xs:element>`), `<r v="2"/>`, "cvc-au", ""},
	{"(b) reference fixed 1, instance 1.0", agreeSchema(agreeUnionDecls +
		`<xs:element name="r"><xs:complexType><xs:attribute ref="a" fixed="1"/></xs:complexType></xs:element>`), `<r a="1.0"/>`, "", ""},
	{"(b) reference fixed 1, instance 2", agreeSchema(agreeUnionDecls +
		`<xs:element name="r"><xs:complexType><xs:attribute ref="a" fixed="1"/></xs:complexType></xs:element>`), `<r a="2"/>`, "cvc-au", ""},
	{"(c) global fixed 1, instance 1.0", agreeSchema(agreeUnionDecls +
		`<xs:element name="r"><xs:complexType><xs:attribute ref="g"/></xs:complexType></xs:element>`), `<r g="1.0"/>`, "", ""},
	{"(c) global fixed 1, instance 2", agreeSchema(agreeUnionDecls +
		`<xs:element name="r"><xs:complexType><xs:attribute ref="g"/></xs:complexType></xs:element>`), `<r g="2"/>`, "cvc-attribute", "cvc-attribute clause 4"},
	{"(d) wildcard-matched global fixed 1, instance 1.0", agreeSchema(agreeUnionDecls +
		`<xs:element name="r"><xs:complexType><xs:anyAttribute processContents="strict"/></xs:complexType></xs:element>`), `<r g="1.0"/>`, "", ""},
	{"(d) wildcard-matched global fixed 1, instance 2", agreeSchema(agreeUnionDecls +
		`<xs:element name="r"><xs:complexType><xs:anyAttribute processContents="strict"/></xs:complexType></xs:element>`), `<r g="2"/>`, "cvc-attribute", "cvc-attribute clause 4"},
	{"(e) list enumeration 1 2, instance 1.0 2", agreeSchema(`<xs:simpleType name="L"><xs:restriction><xs:simpleType><xs:list>` +
		agreeAnonymous(agreeUnion("xs:long xs:decimal")) + `</xs:list></xs:simpleType><xs:enumeration value="1 2"/></xs:restriction></xs:simpleType><xs:element name="r" type="L"/>`), `<r>1.0 2</r>`, "", ""},
	{"(e) list enumeration 1 2, instance 1.0 3", agreeSchema(`<xs:simpleType name="L"><xs:restriction><xs:simpleType><xs:list>` +
		agreeAnonymous(agreeUnion("xs:long xs:decimal")) + `</xs:list></xs:simpleType><xs:enumeration value="1 2"/></xs:restriction></xs:simpleType><xs:element name="r" type="L"/>`), `<r>1.0 3</r>`, "cvc-type", "[cvc-enumeration-valid]"},
	{"(f) list fixed 1 2, instance 1.0 2", agreeSchema(`<xs:simpleType name="L"><xs:list>` +
		agreeAnonymous(agreeUnion("xs:long xs:decimal")) + `</xs:list></xs:simpleType><xs:element name="r" type="L" fixed="1 2"/>`), `<r>1.0 2</r>`, "", ""},
	{"(f) list fixed 1 2, instance 1.0, a tab, 2", agreeSchema(`<xs:simpleType name="L"><xs:list>` +
		agreeAnonymous(agreeUnion("xs:long xs:decimal")) + `</xs:list></xs:simpleType><xs:element name="r" type="L" fixed="1 2"/>`), `<r>1.0&#9;2</r>`, "", ""},
	{"(f) list fixed 1 2, instance 1.0 3", agreeSchema(`<xs:simpleType name="L"><xs:list>` +
		agreeAnonymous(agreeUnion("xs:long xs:decimal")) + `</xs:list></xs:simpleType><xs:element name="r" type="L" fixed="1 2"/>`), `<r>1.0 3</r>`, "cvc-elt", "cvc-elt clause 5.2.2.2.2"},
	{"(g) enumeration 1 over a patterned xs:long and xs:integer, instance 01", agreeSchema(
		`<xs:simpleType name="A"><xs:restriction base="xs:long"><xs:pattern value="\d"/></xs:restriction></xs:simpleType>` +
			`<xs:simpleType name="U"><xs:restriction>` + agreeAnonymous(agreeUnion("A xs:integer")) +
			`<xs:enumeration value="1"/></xs:restriction></xs:simpleType><xs:element name="r" type="U"/>`), `<r>01</r>`, "", ""},
	{"(h) nested union enumeration 1, instance 1.0", agreeSchema(
		`<xs:simpleType name="U">` + agreeUnion("xs:long xs:decimal") + `</xs:simpleType>` +
			`<xs:simpleType name="V"><xs:restriction>` + agreeAnonymous(agreeUnion("U xs:string")) +
			`<xs:enumeration value="1"/></xs:restriction></xs:simpleType><xs:element name="r" type="V"/>`), `<r>1.0</r>`, "", ""},
	{"enumeration 1 over xs:long and xs:float, instance 1.0", agreeEnumerated("xs:long xs:float", "1"), `<r>1.0</r>`, "cvc-type", "[cvc-enumeration-valid]"},
	{"element fixed 1 over xs:long and xs:float, instance 1.0", agreeFixed("xs:long xs:float", "1"), `<r>1.0</r>`, "cvc-elt", "cvc-elt clause 5.2.2.2.2"},
}

// Each agreeLongDecimalRows row decides alike under both backends, decided.
//
// Each native row wanting no charge is charged under the comparison of the two
// values' own Eq and Identical, which native's int64 value and strict's
// xs:decimal one do not answer across. The two xs:long-and-xs:float rows are
// guards: "1" is xs:long's, in xs:decimal's value space, and "1.0" is
// xs:float's, a different ·primitive· (Datatypes §2.2.1, §2.2.2), so both
// backends charge them whether or not the two numbers are compared.
func TestUnionValueMatchAcrossMembersAgreesAcrossBackends(t *testing.T) {
	for _, tc := range agreeLongDecimalRows {
		for _, b := range agreeBackends {
			res := orderAssessWith(t, b.backend(), "agree.xml", tc.schema, tc.doc)
			if got := res.Unevaluated(); len(got) != 0 {
				t.Errorf("%s: %s: Unevaluated() = %d records, want none: the comparison is decided", tc.name, b.name, len(got))
			}
			got := res.Violations()
			if tc.wantRule == "" {
				if len(got) != 0 {
					t.Errorf("%s: %s: Violations() = %v, want none", tc.name, b.name, got)
				}
				continue
			}
			if len(got) != 1 || string(got[0].Rule) != tc.wantRule || !strings.Contains(got[0].Msg, tc.wantMsg) {
				t.Errorf("%s: %s: Violations() = %v, want one %s charge naming %q", tc.name, b.name, got, tc.wantRule, tc.wantMsg)
			}
		}
	}
}
