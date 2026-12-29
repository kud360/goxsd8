package qnames

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's qnames.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("qnames.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// row is one whole document TestDecode compares an entry and codec.Decode
// on, and codec.Decode's outcome on it, as codecOutcome names it: "" for a
// valid one, and otherwise the rule of codec's first violation, followed,
// for cvc-type and cvc-attribute, by ": " and the rule of its cause.
type row struct {
	doc, codec string
}

// tns binds the prefix t to the target namespace, urn:qnames, on a document
// element that declares no default namespace.
const tns = ` xmlns:t="urn:qnames"`

// qRows are q's documents, of xs:QName. Each guard row's comment names the
// mutation of the committed xsd_fast_gen.go it fails under.
var qRows = []row{
	{`<t:q` + tns + ` xmlns:p="urn:a">p:x</t:q>`, ""},
	{`<t:q` + tns + ` xmlns="urn:d">x</t:q>`, ""},
	// No default namespace in scope, the schema having a target namespace:
	// the guard row against resolving an unprefixed name against the target
	// namespace (Datatypes §3.3.18). Calling decodeQ in DecodeQ with a lookup
	// answering "urn:qnames" for the empty prefix fails it, the row above
	// and the two rows of unprefixed names after the next three.
	{`<t:q` + tns + `>x</t:q>`, ""},
	// Giving an unprefixed name no namespace in parseQ, the default
	// namespace unread, fails this row, the second, pair's third and fourth
	// and outer's third.
	{`<q xmlns="urn:qnames">x</q>`, ""},
	{`<t:q` + tns + `> t:x </t:q>`, ""},
	{`<t:q` + tns + `>xml:lang</t:q>`, ""},
	{`<t:q` + tns + `>x&#xB7;&#x300;-.1</t:q>`, ""},
	{`<t:q` + tns + `>&#xFFFD;&#xE9;</t:q>`, ""},
	// An unbound prefix, which codec.Decode charges: calling parseQ in
	// decodeQ with a lookup answering ok true for every prefix fails it and
	// the next row.
	{`<t:q` + tns + `>u:x</t:q>`, "cvc-type: cvc-datatype-valid"},
	{`<t:q` + tns + `>xmlns:x</t:q>`, "cvc-type: cvc-datatype-valid"},
	// Dropping parseQ's NCName test of the prefix fails this row.
	{`<t:q` + tns + `>:x</t:q>`, "cvc-type: cvc-datatype-valid"},
	{`<t:q` + tns + `>t:</t:q>`, "cvc-type: cvc-datatype-valid"},
	// Dropping parseQ's NameChar test of each character after the first
	// fails this row and the x y row.
	{`<t:q` + tns + `>t:b:c</t:q>`, "cvc-type: cvc-datatype-valid"},
	// Dropping parseQ's NameStartChar test of the first character fails
	// this row and the next two.
	{`<t:q` + tns + `>1x</t:q>`, "cvc-type: cvc-datatype-valid"},
	{`<t:q` + tns + `>&#xB7;x</t:q>`, "cvc-type: cvc-datatype-valid"},
	{`<t:q` + tns + `>t:-x</t:q>`, "cvc-type: cvc-datatype-valid"},
	{`<t:q` + tns + `>x y</t:q>`, "cvc-type: cvc-datatype-valid"},
	{`<t:q` + tns + `></t:q>`, "cvc-type: cvc-datatype-valid"},
	{`<t:q` + tns + ` k="1">x</t:q>`, "cvc-type"},
	// GAP(xml): the DOCTYPE's attribute default binds p, which the Reader
	// does not apply, so codec.Decode's charge is the wrong verdict and the
	// entry's undecided answer agrees with it (#2073).
	{`<!DOCTYPE t:q [<!ATTLIST t:q xmlns:p CDATA "urn:a">]><t:q` + tns + `>p:x</t:q>`, "cvc-type: cvc-datatype-valid"},
}

// listRows are list's documents, a list of xs:QName.
var listRows = []row{
	{`<t:list` + tns + ` xmlns:p="urn:a" xmlns:q="urn:b">p:x q:y</t:list>`, ""},
	{`<t:list` + tns + `> x t:y </t:list>`, ""},
	{`<t:list` + tns + `/>`, ""},
	{`<t:list` + tns + ` xmlns:p="urn:a">p:x u:y</t:list>`, "cvc-type: cvc-datatype-valid"},
}

// patternedRows are patterned's documents, of xs:QName restricted by the
// pattern p:.* and the length 2, which no value fails (cvc-length-valid
// clause 1.3).
var patternedRows = []row{
	{`<t:patterned` + tns + ` xmlns:p="urn:a">p:x</t:patterned>`, ""},
	{`<t:patterned` + tns + ` xmlns:p="urn:a">p:xyz</t:patterned>`, ""},
	// The pattern tests the lexical, never the expanded name: r binds p's
	// namespace name.
	{`<t:patterned` + tns + ` xmlns:p="urn:a" xmlns:r="urn:a">r:x</t:patterned>`, "cvc-type: cvc-pattern-valid"},
	{`<t:patterned` + tns + `>p:x</t:patterned>`, "cvc-type: cvc-datatype-valid"},
}

// pairRows are pair's documents: a child c and a required attribute a and
// an optional one o, each of xs:QName. Each guard row's comment names the
// mutation of the committed xsd_fast_gen.go it fails under.
var pairRows = []row{
	// c redeclares p: setting child in DecodePair once alone, to the
	// document element's start tag, fails this row, the next and the fourth
	// and fifth.
	{`<t:pair` + tns + ` xmlns:p="urn:a" a="p:y"><t:c xmlns:p="urn:b">p:x</t:c></t:pair>`, ""},
	{`<t:pair` + tns + ` a="y" o="t:z"><t:c xmlns:p="urn:b">p:x</t:c></t:pair>`, ""},
	{`<pair xmlns="urn:qnames" a="y"><c>x</c></pair>`, ""},
	{`<t:pair` + tns + ` xmlns="urn:d" a="y"><t:c xmlns="">x</t:c></t:pair>`, ""},
	{`<t:pair` + tns + ` a="t:y"><t:c xmlns:p="urn:b">p:x</t:c></t:pair>`, ""},
	{`<t:pair` + tns + ` a="p:y"><t:c xmlns:p="urn:b">p:x</t:c></t:pair>`, "cvc-attribute: cvc-datatype-valid"},
	{`<t:pair` + tns + ` a="y" o="u:z"><t:c>x</t:c></t:pair>`, "cvc-attribute: cvc-datatype-valid"},
	{`<t:pair` + tns + ` a="y"><t:c>u:x</t:c></t:pair>`, "cvc-type: cvc-datatype-valid"},
	{`<t:pair` + tns + `><t:c>x</t:c></t:pair>`, "cvc-complex-type"},
}

// outerRows are outer's documents: a child i of the named type Inner, its
// children c and optional attribute a of xs:QName, then an optional child c
// of xs:QName.
var outerRows = []row{
	{`<t:outer` + tns + ` xmlns:p="urn:a"><t:i a="p:y"><t:c>p:x</t:c><t:c xmlns:p="urn:b">p:x</t:c></t:i><t:c>p:z</t:c></t:outer>`, ""},
	{`<t:outer` + tns + `><t:i xmlns:p="urn:b" a="p:y"><t:c>p:x</t:c></t:i></t:outer>`, ""},
	{`<t:outer` + tns + `><t:i><t:c>x</t:c></t:i><t:c xmlns="urn:d">x</t:c></t:outer>`, ""},
	{`<t:outer` + tns + `><t:i xmlns:p="urn:b"><t:c>p:x</t:c></t:i><t:c>p:z</t:c></t:outer>`, "cvc-type: cvc-datatype-valid"},
	{`<t:outer` + tns + `><t:i a="u:y"><t:c>x</t:c></t:i></t:outer>`, "cvc-attribute: cvc-datatype-valid"},
}

// pickRows are pick's documents, a choice of a child c of xs:QName and a
// child b of xs:boolean.
var pickRows = []row{
	{`<t:pick` + tns + `><t:c xmlns:p="urn:b">p:x</t:c></t:pick>`, ""},
	{`<t:pick` + tns + `><t:b>true</t:b></t:pick>`, ""},
	{`<t:pick` + tns + `><t:c>u:x</t:c></t:pick>`, "cvc-type: cvc-datatype-valid"},
}

// enumRows are enum's documents, of xs:QName restricted by an enumeration
// whose one member t:a its <enumeration> element writes with t bound to urn:t,
// so the member is {urn:t, a} (Datatypes §3.3.18). Each guard row's comment
// names the mutations of the committed xsd_fast_gen.go it fails under.
var enumRows = []row{
	// Value equality on the expanded name. Comparing the lexical with the
	// member's, t:a, in decodeEnum fails this row and the third; so does
	// resolving t:a with the document's lookup, parseQ's.
	{`<t:enum` + tns + ` xmlns:z="urn:t">z:a</t:enum>`, ""},
	{`<enum xmlns="urn:qnames" xmlns:t="urn:t">t:a</enum>`, ""},
	// The member's own lexical, its prefix bound to another namespace in the
	// document: either mutation above fails this row.
	{`<enum xmlns="urn:qnames" xmlns:t="urn:other">t:a</enum>`, "cvc-type: cvc-enumeration-valid"},
	{`<t:enum` + tns + ` xmlns:z="urn:t">z:b</t:enum>`, "cvc-type: cvc-enumeration-valid"},
	{`<t:enum` + tns + `>u:a</t:enum>`, "cvc-type: cvc-datatype-valid"},
}

// defaultedRows are defaulted's documents, of xs:QName restricted by an
// enumeration whose one member a its <enumeration> element writes under the
// default namespace urn:s, so the member is {urn:s, a}. Each guard row's
// comment names the mutations of the committed xsd_fast_gen.go it fails
// under.
var defaultedRows = []row{
	{`<t:defaulted` + tns + ` xmlns="urn:s">a</t:defaulted>`, ""},
	// An unprefixed name under another default namespace, then under none:
	// resolving the member a with the document's lookup, parseQ's, in
	// decodeDefaulted fails this row and the next, and no other; so does
	// comparing the lexical with the member's.
	{`<t:defaulted` + tns + ` xmlns="urn:other">a</t:defaulted>`, "cvc-type: cvc-enumeration-valid"},
	{`<t:defaulted` + tns + `>a</t:defaulted>`, "cvc-type: cvc-enumeration-valid"},
}

// notaRows are nota's documents, of xs:NOTATION restricted by an enumeration
// whose one member t:gif names the notation gif the schema declares.
var notaRows = []row{
	{`<t:nota` + tns + `>t:gif</t:nota>`, ""},
	{`<t:nota` + tns + ` xmlns:y="urn:qnames">y:gif</t:nota>`, ""},
	{`<t:nota` + tns + `>t:png</t:nota>`, "cvc-type: cvc-enumeration-valid"},
}

// namesRows are names' documents, of a list of xs:QName restricted by an
// enumeration whose one member p:x q:y its <enumeration> element writes with
// p bound to urn:a and q to urn:b, so the member is the list {urn:a, x}
// {urn:b, y}. Each guard row's comment names the mutations of the committed
// xsd_fast_gen.go it fails under.
var namesRows = []row{
	{`<t:names` + tns + ` xmlns:p="urn:a" xmlns:q="urn:b">p:x q:y</t:names>`, ""},
	// Other prefixes for the member's namespaces. Comparing the collapsed
	// lexical with the member's, p:x q:y, in decodeNames fails this row and
	// the next, and no other; so does mapping each item of p:x q:y with the
	// document's lookup.
	{`<t:names` + tns + ` xmlns:a="urn:a" xmlns:b="urn:b">a:x b:y</t:names>`, ""},
	// The member's lexicals under swapped bindings: either mutation above
	// fails this row.
	{`<t:names` + tns + ` xmlns:p="urn:b" xmlns:q="urn:a">p:x q:y</t:names>`, "cvc-type: cvc-enumeration-valid"},
	{`<t:names` + tns + ` xmlns:p="urn:a">p:x</t:names>`, "cvc-type: cvc-enumeration-valid"},
	{`<t:names` + tns + ` xmlns:p="urn:a" xmlns:q="urn:b">q:y p:x</t:names>`, "cvc-type: cvc-enumeration-valid"},
}

// itemNamesRows are itemNames' documents, a list of Name, xs:QName restricted
// by the members p:x, with p bound to urn:a, and q:y, with q bound to urn:b,
// each by its own <enumeration> element. Comparing the lexical with p:x and
// q:y in decodeItemNamesItem fails the second and third rows and held's
// first, and no other; so does resolving p:x and q:y with the document's
// lookup, parseQ's.
var itemNamesRows = []row{
	{`<t:itemNames` + tns + ` xmlns:p="urn:a" xmlns:q="urn:b">p:x q:y</t:itemNames>`, ""},
	{`<t:itemNames` + tns + ` xmlns:b="urn:b">b:y b:y</t:itemNames>`, ""},
	{`<t:itemNames` + tns + ` xmlns:p="urn:a" xmlns:q="urn:a">p:x q:y</t:itemNames>`, "cvc-type: cvc-enumeration-valid"},
}

// heldRows are held's documents: a child c and an optional attribute a, each
// of Name, which resolve against their own element's bindings.
var heldRows = []row{
	{`<t:held` + tns + ` xmlns:p="urn:a" a="p:x"><t:c xmlns:p="urn:b">p:y</t:c></t:held>`, ""},
	{`<t:held` + tns + ` xmlns:p="urn:a" a="p:y"><t:c xmlns:p="urn:b">p:y</t:c></t:held>`, "cvc-attribute: cvc-enumeration-valid"},
	{`<t:held` + tns + ` xmlns:p="urn:a"><t:c>p:y</t:c></t:held>`, "cvc-type: cvc-enumeration-valid"},
}

// wildRows are wild's documents: a child c of xs:QName and a lax
// {attribute wildcard} of the target namespace, which the top-level attribute
// declaration qa of xs:QName names. wildUnmatched are those codec.Decode
// decodes and DecodeWild leaves undecided: qa is no match of the wildcard,
// its type's leaf being scoped, since wildcardCases passes no lookup to a
// match's function. Making attributeMatchOf admit a scoped leaf renders, in
// DecodeWild, a call of qa's function with no lookup, which TestFastGolden in
// package codegen fails on.
var (
	wildRows = []row{
		{`<t:wild` + tns + ` t:other="1"><t:c>x</t:c></t:wild>`, ""},
		{`<t:wild` + tns + ` t:qa="u:x"><t:c>x</t:c></t:wild>`, "cvc-attribute: cvc-datatype-valid"},
	}
	wildUnmatched = []string{
		`<t:wild` + tns + ` t:qa="t:x"><t:c>x</t:c></t:wild>`,
	}
)

// anyRows are any's documents, a strict wildcard of the target namespace,
// whose one match of a simple type is flag, of xs:boolean; q, list and
// patterned are no match, their leaves being scoped. anyUnmatched are those
// codec.Decode decodes and DecodeAny leaves undecided. Making matchContentOf
// admit a scoped leaf renders, in DecodeAny, calls of decodeQ, decodeList and
// decodePatterned with no lookup, which TestFastGolden in package codegen
// fails on.
var (
	anyRows = []row{
		{`<t:any` + tns + `><t:flag>true</t:flag></t:any>`, ""},
	}
	anyUnmatched = []string{
		`<t:any` + tns + `><t:q>x</t:q></t:any>`,
		`<t:any` + tns + `><t:list>x y</t:list></t:any>`,
	}
)

// codecOutcome names err, codec.Decode's error: "" for none, the Rule of its
// first violation for a charged instance, followed by ": " and the Rule of
// that violation's cause where it is cvc-type or cvc-attribute and its cause
// an *xsderr.Error, and the text of any other error.
func codecOutcome(err error) string {
	violations := codec.ViolationsOf(err)
	switch {
	case err == nil:
		return ""
	case len(violations) > 0:
		var inner *xsderr.Error
		rule := violations[0].Rule
		if (rule == "cvc-type" || rule == "cvc-attribute") && errors.As(violations[0].Err, &inner) {
			return string(rule) + ": " + string(inner.Rule)
		}
		return string(rule)
	}
	return err.Error()
}

// checkEntry fails unless decode, the entry DecodeT, keeps on doc both arms
// of the entry contract package codegen's doc states under "The Emitter
// seam", and reports whether decode decided doc.
func checkEntry[T any](t testing.TB, schema *xsd.Schema, decode func([]byte) (T, error), doc []byte) bool {
	t.Helper()
	got, err := decode(doc)
	if err != nil {
		var zero T
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
			t.Errorf("%q: the entry of %T answers (%+v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[T](schema, strict.New(), doc)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: the entry of %T decides %+v, codec.Decode gives (%+v, %v)", doc, got, got, want, cerr)
	}
	return true
}

// entry is one declaration's entry under test: its name, its rows, the
// documents codec.Decode decodes and the entry leaves undecided, and check,
// which runs checkEntry on doc and names codec.Decode's outcome on it.
type entry struct {
	name      string
	rows      []row
	undecided []string
	check     func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T.
func entryOf[T any](name string, decode func([]byte) (T, error), rows []row, undecided []string) entry {
	return entry{name, rows, undecided, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc)
		return checkEntry(t, schema, decode, doc), codecOutcome(err)
	}}
}

// entries are the entries of qnames.xsd's declarations, in its order, but
// Flag's, which the any rows reach, and Pick's, whose sealed interface
// codec.Decode reads with the branches pickBranches gives, which
// TestDecodePick passes.
var entries = []entry{
	entryOf("q", DecodeQ, qRows, nil),
	entryOf("list", DecodeList, listRows, nil),
	entryOf("patterned", DecodePatterned, patternedRows, nil),
	entryOf("pair", DecodePair, pairRows, nil),
	entryOf("outer", DecodeOuter, outerRows, nil),
	entryOf("wild", DecodeWild, wildRows, wildUnmatched),
	entryOf("enum", DecodeEnum, enumRows, nil),
	entryOf("defaulted", DecodeDefaulted, defaultedRows, nil),
	entryOf("nota", DecodeNota, notaRows, nil),
	entryOf("names", DecodeNames, namesRows, nil),
	entryOf("itemNames", DecodeItemNames, itemNamesRows, nil),
	entryOf("held", DecodeHeld, heldRows, nil),
	entryOf("any", DecodeAny, anyRows, anyUnmatched),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows, no document repeated among them: each row's codec outcome is
// codec.Decode's, each valid document is decided to codec.Decode's value and
// each invalid one undecided; and each of its undecided documents is one
// codec.Decode decodes and the entry leaves undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		docs := make([]string, len(e.rows))
		for i, r := range e.rows {
			docs[i] = r.doc
		}
		if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(docs) {
			t.Errorf("%s: %d distinct documents among %d rows", e.name, distinct, len(docs))
		}
		for _, r := range e.rows {
			decided, outcome := e.check(t, schema, []byte(r.doc))
			if outcome != r.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", r.doc, outcome, r.codec)
			}
			if decided != (r.codec == "") {
				t.Errorf("%q: %s's entry decides it %v, want %v", r.doc, e.name, decided, r.codec == "")
			}
		}
		for _, doc := range e.undecided {
			decided, outcome := e.check(t, schema, []byte(doc))
			if decided || outcome != "" {
				t.Errorf("%q: %s's entry decides it %v and codec.Decode's outcome is %q, want undecided and \"\"", doc, e.name, decided, outcome)
			}
		}
	}
}

// pickBranches is the codec.WithBranches option for Pick's sealed interface,
// one value of each branch struct in {particles} order.
var pickBranches = codec.WithBranches[Pick](PickC{}, PickB{})

// TestDecodePick holds DecodePick to codec.Decode, called with pickBranches,
// over pickRows, as TestDecode holds the other entries.
func TestDecodePick(t *testing.T) {
	schema := parseSchema(t)
	for _, r := range pickRows {
		got, err := DecodePick([]byte(r.doc))
		want, cerr := codec.Decode[Pick](schema, strict.New(), []byte(r.doc), pickBranches)
		if outcome := codecOutcome(cerr); outcome != r.codec {
			t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", r.doc, outcome, r.codec)
		}
		if err != nil {
			if r.codec == "" || !errors.Is(err, errors.ErrUnsupported) || got != nil {
				t.Errorf("%q: DecodePick answers (%+v, %v), codec.Decode (%+v, %v)", r.doc, got, err, want, cerr)
			}
			continue
		}
		if cerr != nil || !reflect.DeepEqual(got, *want) {
			t.Errorf("%q: DecodePick decides %+v, codec.Decode gives (%+v, %v)", r.doc, got, want, cerr)
		}
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every
// entry's rows; an entry leaves a document of another root undecided, which
// checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, r := range e.rows {
			f.Add([]byte(r.doc))
		}
		for _, doc := range e.undecided {
			f.Add([]byte(doc))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
