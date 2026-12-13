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

// agreeBackends are the two backends the rows below must decide alike under:
// native.New()'s own mapping governs xs:long, xs:unsignedInt and the types
// derived from them, xs:int among them, with an int64 value no strict value is
// equal to, where strict.New() reads every xs:decimal-derived type in
// xs:decimal's own value space.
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
