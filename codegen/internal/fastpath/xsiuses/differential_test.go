package xsiuses

import (
	"bytes"
	"errors"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's xsiuses.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("xsiuses.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// row is one document TestDecode compares an entry and codec.Decode on: the
// attribute specifications its document element's start tag carries, that
// element's content, and codec.Decode's outcome, as codecOutcome names it.
type row struct {
	attrs, content, codec string
}

// document is the document whose element, local in urn:xsiuses, holds r, its start
// tag binding the prefixes x, to urn:xsiuses, and xsi, and not xs.
func document(local string, r row) []byte {
	return []byte(`<` + local + ` xmlns="urn:xsiuses" xmlns:x="urn:xsiuses" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ` + r.attrs + `>` + r.content + `</` + local + `>`)
}

// xs is the declaration of the prefix xs.
const xs = `xmlns:xs="http://www.w3.org/2001/XMLSchema" `

// The rows over saxon's declarations, each of a document of saxonData/Complex but
// where a comment says otherwise.
var (
	complex003Rows = []row{
		{xs, "\n    123.456    \n", ""},
		{xs, "\n    2010-11-04    \n", "cvc-complex-type"},
		// Not saxon's.
		{xs + `xsi:type="xs:date"`, `2010-11-04`, "cvc-elt"},
	}
	complex004Rows = []row{
		{xs, "\n    123.456    \n", ""},
		{``, "\n    123.456    \n", ""},
		{xs, "\n    abcd   \n", "cvc-complex-type"},
	}
	// complex005Rows' three charged rows are complex005.n1's, n2's and v1's, the
	// last of which the catalog names as the invalid case n3.
	complex005Rows = []row{
		{xs, "\n    1234.56   \n", ""},
		{xs + `xsi:type="xs:short"`, "\n    1234   \n", "cvc-elt"},
		{xs + `xsi:type="xs:integer"`, "\n    1234.56   \n", "cvc-elt"},
		{xs + `xsi:type="xs:integer"`, "\n    1234   \n", "cvc-elt"},
	}
	// complex006Rows are complex006's and complex007's, whose cases name one set of
	// documents. Where the constraint supplies xsi:nil's value, the first is undecided
	// and the one of no xsi:nil and no content decided as a Nilled.
	complex006Rows = []row{
		{``, "\n    1234.56   \n", ""},
		{`xsi:nil="true"`, ``, ""},
		{`xsi:nil="true"`, `1234.56`, "cvc-elt"},
		{`xsi:nil="false"`, ``, "cvc-complex-type"},
		{``, ``, "cvc-complex-type"},
		// Not saxon's: undecided where a fixed true is held to a present xsi:nil.
		{`xsi:nil="false"`, `1234.56`, ""},
	}
	complex010Rows = []row{
		{xs + `xsi:noNamespaceSchemaLocation="complex010.xsd"`, "\n    1234  \n", ""},
		{xs, "\n    1234  \n", "cvc-complex-type"},
	}
)

// typed are the rows of an optional use of xsi:type on xs:decimal content of the
// type named typ: the two holding one are decided where startAdmits passes admitted
// the use's name or, of a type with an {attribute wildcard}, where the use has a case
// of its own.
func typed(typ string) []row {
	return []row{
		{``, `1.5`, ""},
		{`xsi:schemaLocation="urn:x x.xsd"`, `1.5`, ""},
		{``, `x`, "cvc-complex-type"},
		{`xsi:type="x:` + typ + `"`, `1.5`, "decline"},
		{`xsi:type="x:None"`, `1.5`, "cvc-attribute"},
	}
}

// requiredRows are those of a required use, no one of which is decided.
func requiredRows(typ string) []row {
	return []row{
		{``, `1.5`, "cvc-complex-type"},
		{`xsi:type="x:` + typ + `"`, `1.5`, "decline"},
	}
}

// tUnRows are tUn's, over a union of xs:int and xs:QName.
var tUnRows = []row{
	{``, `1`, ""},
	{``, `x:a`, ""},
	{``, `xs:a`, "cvc-complex-type"},
	{xs + `xsi:type="xs:date"`, `1`, "cvc-elt"},
}

// The rows of the two location uses.
var (
	// locRows are locDef's and locFix's.
	locRows = []row{
		// Decided to another value where the constraint supplies one.
		{``, ``, ""},
		{`xsi:schemaLocation="urn:o o.xsd"`, ``, ""},
		{`xsi:noNamespaceSchemaLocation="o.xsd"`, ``, ""},
		{`xsi:schemaLocation=" urn:f  f.xsd " xsi:noNamespaceSchemaLocation="f.xsd"`, ``, ""},
		{`xsi:schemaLocation=""`, ``, ""},
		{`xsi:type="x:LocDef"`, ``, "cvc-attribute"},
		{`k="1"`, ``, "cvc-complex-type"},
	}
	// slReqRows and nnReqRows are decided, the first of each, where the absence of a
	// required use gives a nil field.
	slReqRows = []row{
		{``, ``, "cvc-complex-type"},
		{`xsi:noNamespaceSchemaLocation="o.xsd"`, ``, "cvc-complex-type"},
		{`xsi:schemaLocation="urn:o o.xsd"`, ``, ""},
		{`xsi:schemaLocation="urn:o o.xsd" xsi:noNamespaceSchemaLocation="o.xsd"`, ``, ""},
	}
	nnReqRows = []row{
		{``, ``, "cvc-complex-type"},
		{`xsi:noNamespaceSchemaLocation="o.xsd"`, ``, ""},
	}
	// locAnyRows are decided to another value where the {attribute wildcard} passes
	// over a location ahead of its use.
	locAnyRows = []row{
		{`o="1"`, ``, ""},
		{`o="1" xsi:schemaLocation="urn:o o.xsd" xsi:noNamespaceSchemaLocation="o.xsd"`, ``, ""},
		{`xsi:type="x:LocAny" o="1"`, ``, "cvc-attribute"},
		{`xsi:nil="false"`, ``, "cvc-elt"},
	}
)

// The rows of the uses of xsi:nil.
var (
	nDefRows = []row{
		{``, `<v>1</v>`, ""},
		{`k="2"`, `<v>1</v>`, ""},
		{`k="2" xsi:nil="false"`, `<v>1</v>`, ""},
		{`k="2" xsi:nil="true"`, ``, ""},
		{``, ``, "cvc-complex-content"},
		{`xsi:nil="true"`, `<v>1</v>`, "cvc-elt"},
	}
	// nNotRows' row with xsi:nil is decided where its use admits it.
	nNotRows = []row{
		{`k="2"`, `<v>1</v>`, ""},
		{`k="2" xsi:nil="false"`, `<v>1</v>`, "cvc-elt"},
	}
	nAnyRows = []row{
		{`k="2" o="3"`, `<v>1</v>`, ""},
		{`k="2" o="3" xsi:nil="0"`, `<v>1</v>`, ""},
		{`k="2" o="3" xsi:nil="1"`, ``, ""},
		{`o="3"`, `<v>1</v>`, "cvc-complex-type"},
		{`xsi:nil="1"`, ``, "cvc-complex-type"},
	}
	nAnyNotRows = []row{
		{`k="2" o="3"`, `<v>1</v>`, ""},
		{`k="2" o="3" xsi:nil="0"`, `<v>1</v>`, "cvc-elt"},
	}
	pickRows = []row{
		{``, `<a>1</a>`, ""},
		{``, `<b>x</b>`, ""},
		{`xsi:nil="false"`, `<a>1</a>`, "cvc-elt"},
		{``, ``, "cvc-complex-content"},
	}
	// wrapRows are those of the nillable wrappers and, but for the one carrying
	// xsi:nil, of wrapFix, their wildcard's matches complex types with a use of one
	// of the four.
	wrapRows = []row{
		{``, `<complex003>1.5</complex003>`, ""},
		{``, `<locFix xsi:schemaLocation="urn:o o.xsd"/>`, ""},
		{``, `<nNot k="2"><v>1</v></nNot>`, ""},
		{``, `<complex003>x</complex003>`, "cvc-complex-type"},
		{``, `<slReq/>`, "cvc-complex-type"},
		// Undecided, though codec.Decode holds it raw.
		{``, `<tOpt xsi:type="x:TOpt">1.5</tOpt>`, ""},
		{``, ``, "cvc-complex-content"},
	}
	nilRows = []row{
		{`xsi:nil="true"`, ``, ""},
		{`xsi:nil="true"`, `<complex003>1.5</complex003>`, "cvc-elt"},
	}
	wrapFixRows = []row{
		{`xsi:nil="false"`, `<complex003>1.5</complex003>`, "cvc-elt"},
	}
)

// The rows of the child positions, each child of All.
var (
	// nestRows hold, as altRows do, a p carrying xsi:nil, which is not nillable,
	// beside an n that is, of one type.
	nestRows = []row{
		{``, `<n/>`, ""},
		{``, `<n k="1" xsi:noNamespaceSchemaLocation="o.xsd"><v>1</v></n><p xsi:schemaLocation="urn:o o.xsd"/>`, ""},
		{``, `<n k="1" xsi:nil="true" xsi:schemaLocation="urn:o o.xsd"/>`, ""},
		{``, `<n xsi:nil="true"><v>1</v></n>`, "cvc-elt"},
		{``, `<n/><p xsi:nil="false"/>`, "cvc-elt"},
		{``, `<n xsi:type="x:All"/>`, "decline"},
		{``, `<n/><p xsi:type="x:All"/>`, "decline"},
	}
	altRows = []row{
		{``, `<n k="1"/>`, ""},
		{``, `<n xsi:nil="true"/>`, ""},
		{`xsi:schemaLocation="urn:o o.xsd"`, `<p><v>1</v></p>`, ""},
		{``, `<p xsi:nil="true"/>`, "cvc-elt"},
		{``, `<p xsi:type="x:All"/>`, "decline"},
	}
	flatRows = []row{
		{``, `<n/><p/><n xsi:nil="true"/><n k="1"><v>1</v></n>`, ""},
		{``, `<n/><p xsi:nil="true"/>`, "cvc-elt"},
		{``, `<n/><n xsi:type="x:All"/>`, "decline"},
		{`xsi:type="x:Flat"`, `<n/>`, "cvc-attribute"},
	}
	openRows = []row{
		{``, `<n/>`, ""},
		{``, `<o xmlns="urn:o"/><n xsi:nil="true"/>`, ""},
		{``, `<n xsi:type="x:All"/>`, "decline"},
		{`xsi:nil="false"`, `<n/>`, "cvc-elt"},
	}
)

// The rows of the {type table}, the {assertions}, the unique and the AppendN's.
var (
	tabRows = []row{
		// Decided to CCT, and the next undecided, where the default is handed down.
		{``, `<c><t>1</t></c>`, "cvc-complex-type"},
		{``, `<c/>`, ""},
		{`xsi:noNamespaceSchemaLocation="o.xsd"`, `<c><t>1</t></c>`, ""},
		{`xsi:noNamespaceSchemaLocation="o.xsd"`, `<c/>`, "cvc-complex-content"},
	}
	// asNilRows' first two are told apart by k, the use behind j and xsi:nil's.
	asNilRows = []row{
		{`k="1"`, ``, ""},
		{`j="1"`, ``, "cvc-assertion"},
		{`k="1" xsi:nil="true"`, ``, ""},
		{`k="2" xsi:nil="true"`, ``, "cvc-assertion"},
	}
	asTypeRows = []row{
		{`k="1"`, ``, ""},
		{`k="2"`, ``, "cvc-assertion"},
		{``, ``, "cvc-assertion"},
	}
	uqRows = []row{
		// Undecided where an absent xsi:type has the default's value.
		{``, `<r/><r/>`, ""},
		{``, `<r k="x:a"/><r k="x:b"/>`, ""},
		{``, `<r k="x:a"/><r k="x:a"/>`, "cvc-identity-constraint"},
		{``, `<r k="x:a" xsi:type="x:R"/>`, "cvc-attribute"},
	}
	appRows = []row{
		{`k="a"`, `<i>b</i>`, ""},
		{`k="a" xsi:nil="false"`, `<i>b</i>`, "cvc-elt"},
	}
)

// codecOutcome names err, codec.Decode's error: "" for none, "decline" for a
// *codec.DeclineError, the Rule of its first violation for a charged
// instance, the Rule of an *xsderr.Error for a source fault, and the text of
// any other error.
func codecOutcome(err error) string {
	var decline *codec.DeclineError
	var source *xsderr.Error
	switch violations := codec.ViolationsOf(err); {
	case err == nil:
		return ""
	case errors.As(err, &decline):
		return "decline"
	case len(violations) > 0:
		return string(violations[0].Rule)
	case errors.As(err, &source):
		return string(source.Rule)
	}
	return err.Error()
}

// entry is one declaration's entry under test: the local name of its document
// element; its rows; and check, which holds the entry's answer on doc to
// codec.Decode's, both arms of the entry contract package codegen's doc states
// under "The Emitter seam", and returns whether it decides doc and codec.Decode's
// outcome.
type entry struct {
	local string
	rows  []row
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, which returns a T, codec.Decode called with
// options.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []row, options ...codec.Option) entry {
	return entry{local, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		t.Helper()
		got, err := decode(doc)
		want, cerr := codec.Decode[T](schema, strict.New(), doc, options...)
		if err != nil {
			var zero T
			if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
				t.Errorf("%q: the entry of %T answers (%+v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, got, err)
			}
			return false, codecOutcome(cerr)
		}
		if cerr != nil || !reflect.DeepEqual(got, *want) {
			t.Errorf("%q: the entry of %T decides %+v, codec.Decode gives (%+v, %v)", doc, got, got, want, cerr)
		}
		return true, codecOutcome(cerr)
	}}
}

// arms are the codec.WithBranches of the instantiation of Nillable over T and A.
func arms[T, A any]() codec.Option {
	return codec.WithBranches[Nillable[T, A]](Nilled[T, A]{}, Content[T, A]{})
}

// alls are the arms of All's instantiation.
var alls = arms[All, AllAttributes]()

// entries are the entries, in xsiuses.xsd's order.
var entries = []entry{
	entryOf("complex003", DecodeComplex003, complex003Rows),
	entryOf("complex004", DecodeComplex004, complex004Rows),
	entryOf("complex005", DecodeComplex005, complex005Rows),
	entryOf("complex006", DecodeComplex006, complex006Rows, arms[Complex006, struct{}]()),
	entryOf("complex007", DecodeComplex007, complex006Rows, arms[Complex007, struct{}]()),
	entryOf("complex010", DecodeComplex010, complex010Rows),
	entryOf("tOpt", DecodeTOpt, typed("TOpt")),
	entryOf("tDef", DecodeTDef, typed("TDef")),
	entryOf("tFix", DecodeTFix, typed("TFix")),
	entryOf("tReq", DecodeTReq, requiredRows("TReq")),
	entryOf("wOpt", DecodeWOpt, typed("WOpt")),
	entryOf("wDef", DecodeWDef, typed("WDef")),
	entryOf("wFix", DecodeWFix, typed("WFix")),
	entryOf("wReq", DecodeWReq, requiredRows("WReq")),
	entryOf("tUn", DecodeTUn, tUnRows, codec.WithBranches[IQ](IQInt(0), IQQName{})),
	entryOf("locDef", DecodeLocDef, locRows),
	entryOf("locFix", DecodeLocFix, locRows),
	entryOf("slReq", DecodeSlReq, slReqRows),
	entryOf("nnReq", DecodeNnReq, nnReqRows),
	entryOf("locAny", DecodeLocAny, locAnyRows),
	entryOf("nDef", DecodeNDef, nDefRows, arms[NDef, NDefAttributes]()),
	entryOf("nNot", DecodeNNot, nNotRows),
	entryOf("nAny", DecodeNAny, nAnyRows, arms[NAny, NAnyAttributes]()),
	entryOf("nAnyNot", DecodeNAnyNot, nAnyNotRows),
	entryOf("pick", DecodePick, pickRows, codec.WithBranches[Pick](PickA{}, PickB{})),
	entryOf("wrapOpt", DecodeWrapOpt, slices.Concat(nilRows, wrapRows), arms[WrapOpt, struct{}]()),
	entryOf("wrapDef", DecodeWrapDef, slices.Concat(nilRows, wrapRows), arms[WrapDef, struct{}]()),
	entryOf("wrapFix", DecodeWrapFix, slices.Concat(wrapFixRows, wrapRows)),
	entryOf("nest", DecodeNest, nestRows, alls),
	entryOf("alt", DecodeAlt, altRows, alls, codec.WithBranches[AltChoice](AltChoiceN{}, AltChoiceP{})),
	entryOf("flat", DecodeFlat, flatRows, alls),
	entryOf("open", DecodeOpen, openRows, alls),
	entryOf("tab", DecodeTab, tabRows, codec.WithBranches[C](CCT{}, CCB{})),
	entryOf("asNil", DecodeAsNil, asNilRows, arms[AsNil, AsNilAttributes]()),
	entryOf("asType", DecodeAsType, asTypeRows),
	entryOf("uq", DecodeUq, uqRows),
	entryOf("app", DecodeApp, appRows),
}

// decides is whether an entry decides a document holding r that codec.Decode
// answers with outcome: each one it decodes, but where an element carries xsi:type,
// as the child of a wildcard wrapper, which it holds raw, may.
func decides(r row, outcome string) bool {
	return outcome == "" && !strings.Contains(r.attrs+r.content, "xsi:type=")
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows: each row's codec outcome is codec.Decode's, and each document is decided,
// to codec.Decode's value, where decides answers true and left undecided elsewhere.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for _, r := range e.rows {
			doc := document(e.local, r)
			decided, outcome := e.check(t, schema, doc)
			if outcome != r.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, r.codec)
			}
			if want := decides(r, r.codec); decided != want {
				t.Errorf("%q: %s's entry decides it: %t, want %t", doc, e.local, decided, want)
			}
		}
	}
}

// TestDecodeCrossed runs every entry on each other's rows under its own document
// element, each document decided or not as TestDecode's are.
func TestDecodeCrossed(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for _, other := range entries {
			for _, r := range other.rows {
				doc := document(e.local, r)
				if decided, outcome := e.check(t, schema, doc); decided != decides(r, outcome) {
					t.Errorf("%q: %s's entry decides it: %t; codec.Decode's outcome is %q", doc, e.local, decided, outcome)
				}
			}
		}
	}
}

// of is a pointer to v.
func of[T any](v T) *T { return &v }

// valueOf is decode's value of doc, which it must decide.
func valueOf[T any](t *testing.T, decode func([]byte) (T, error), doc []byte) any {
	t.Helper()
	v, err := decode(doc)
	if err != nil {
		t.Errorf("%q: %v", doc, err)
	}
	return v
}

// TestDecodeValues pins the values TestDecode compares with codec.Decode's: the
// field of an absent use nil and an element of no xsi:nil a Content, whichever
// constraint the use has, and a present location held, whatever it is fixed to.
func TestDecodeValues(t *testing.T) {
	decimal := func(s string) big.Rat {
		v, _ := new(big.Rat).SetString(s)
		return *v
	}
	for _, tc := range []struct{ got, want any }{
		{valueOf(t, DecodeComplex003, document("complex003", complex003Rows[0])), Complex003{Value: decimal("123.456")}},
		{valueOf(t, DecodeComplex004, document("complex004", complex004Rows[1])), Complex004{Value: decimal("123.456")}},
		{valueOf(t, DecodeComplex005, document("complex005", complex005Rows[0])), Complex005{Value: decimal("1234.56")}},
		{valueOf(t, DecodeComplex006, document("complex006", complex006Rows[0])), Content[Complex006, struct{}]{Content: Complex006{decimal("1234.56")}}},
		{valueOf(t, DecodeComplex006, document("complex006", complex006Rows[1])), Nilled[Complex006, struct{}]{}},
		{valueOf(t, DecodeComplex007, document("complex007", complex006Rows[0])), Content[Complex007, struct{}]{Content: Complex007{decimal("1234.56")}}},
		{valueOf(t, DecodeComplex007, document("complex007", row{`xsi:nil="false"`, `1234.56`, ""})), Content[Complex007, struct{}]{Content: Complex007{decimal("1234.56")}}},
		{valueOf(t, DecodeComplex010, document("complex010", complex010Rows[0])), Complex010{decimal("1234"), "complex010.xsd"}},
		{valueOf(t, DecodeLocDef, document("locDef", locRows[0])), LocDef{}},
		{valueOf(t, DecodeLocFix, document("locFix", locRows[0])), LocFix{}},
		{valueOf(t, DecodeLocFix, document("locFix", locRows[1])), LocFix{SchemaLocation: of([]string{"urn:o", "o.xsd"})}},
		{valueOf(t, DecodeLocFix, document("locFix", locRows[2])), LocFix{NoNamespaceSchemaLocation: of("o.xsd")}},
	} {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("the entry decides %+v, want %+v", tc.got, tc.want)
		}
	}
}

// TestAppendApp holds AppendApp to codec.Append on values of App, whose type's use
// of xsi:nil neither writes.
func TestAppendApp(t *testing.T) {
	schema := parseSchema(t)
	for _, v := range []App{{I: []string{"a"}}, {K: of("v"), I: []string{"", "a&b", "a"}}, {K: of(""), I: []string{"a"}}} {
		got, err := AppendApp(nil, v)
		if err != nil {
			t.Fatalf("AppendApp(%+v): %v", v, err)
		}
		want, err := codec.Append(nil, schema, strict.New(), xsd.QName{Space: "urn:xsiuses", Local: "app"}, v)
		if err != nil {
			t.Fatalf("codec.Append(%+v): %v", v, err)
		}
		if !bytes.Equal(got, want) || strings.Contains(string(got), "nil") {
			t.Errorf("AppendApp(%+v) = %q, codec.Append gives %q", v, got, want)
		}
	}
}
