package uses

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's uses.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("uses.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// xsiBindings binds the prefixes xsi and xs, for the rows' start tags.
const xsiBindings = ` xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema"`

// The start tags the rows open, each binding the default namespace to
// urn:uses.
const (
	zeroTag = `<zero xmlns="urn:uses"`
	twoTag  = `<two xmlns="urn:uses"`
	reqTag  = `<req xmlns="urn:uses"`
	reqsTag = `<reqs xmlns="urn:uses"`
	wildTag = `<wild xmlns="urn:uses"`
	laxTag  = `<laxWild xmlns="urn:uses"`
	// The tags binding u to urn:uses too, for the attributes the matches of
	// their {attribute wildcard} name.
	heldTag = `<laxHeld xmlns="urn:uses" xmlns:u="urn:uses"`
)

// entityDTD declares the notation n and the unparsed entity a, for nestRows'
// xs:ENTITY rows.
const entityDTD = `<!DOCTYPE nest [<!NOTATION n SYSTEM "n"><!ENTITY a SYSTEM "a.bin" NDATA n>]>`

// documentRow is one document TestDecode compares an entry and codec.Decode
// on, and codec.Decode's outcome on it, as codecOutcome names it.
type documentRow struct {
	doc, codec string
}

// zeroRows are zero's documents, whose type has no attribute use: the valid
// ones (codec ""), then the invalid ones, each holding codec's first
// violation rule.
var zeroRows = []documentRow{
	{zeroTag + `><a>1</a></zero>`, ""},
	{zeroTag + `><a/><a/></zero>`, ""},
	{zeroTag + xsiBindings + ` xsi:schemaLocation="urn:uses uses.xsd"><a/></zero>`, ""},
	// An undeclared attribute (cvc-complex-type clause 2.2.1): admitted
	// skipping the attribute test where no use is declared decides it and
	// the xsi:nil row after it.
	{zeroTag + ` k="x"><a/></zero>`, "cvc-complex-type"},
	{zeroTag + xsiBindings + ` xsi:nil="true"><a/></zero>`, "cvc-elt"},
	{zeroTag + `></zero>`, "cvc-complex-content"},
}

// zeroValid and zeroInvalid are zeroRows' valid and invalid documents.
const zeroValid, zeroInvalid = 3, 3

// twoRows are two's documents, whose type has two optional uses, k and l.
var twoRows = []documentRow{
	{twoTag + ` k="x" l="y"><a/></two>`, ""},
	{twoTag + ` l="y" k="x"><a/></two>`, ""},
	{twoTag + ` k="x"><a/></two>`, ""},
	// l alone: admitting only the first use leaves this row undecided, and
	// every other valid row carrying l.
	{twoTag + ` l="y"><a/></two>`, ""},
	{twoTag + `><a/></two>`, ""},
	{twoTag + " k=\" x  y \" l=\"\"><a/></two>", ""},
	// k qualified by the target namespace: matching uses by local name alone
	// decides it.
	{twoTag + ` xmlns:p="urn:uses" p:k="x"><a/></two>`, "cvc-complex-type"},
	{twoTag + ` k="x" m="z"><a/></two>`, "cvc-complex-type"},
}

// twoValid and twoInvalid are twoRows' valid and invalid documents.
const twoValid, twoInvalid = 6, 2

// reqRows are req's documents, whose type has a required use r and an
// optional use k.
var reqRows = []documentRow{
	{reqTag + ` r="y"><a/></req>`, ""},
	{reqTag + ` r="y" k="x"><a/></req>`, ""},
	{reqTag + ` k="x" r="y"><a/></req>`, ""},
	{reqTag + ` r=""><a/></req>`, ""},
	// r repeated, a well-formedness fault (package parser/xmltree's
	// "Namespace-scoped" contract): codec and DecodeReq read no attribute.
	{reqTag + ` r="y" r="z"><a/></req>`, "xml-wf"},
	// r absent, alone and beside k (cvc-complex-type clause 3): reading r as
	// optional, with no presence test, decides both and the DOCTYPE row
	// below.
	{reqTag + `><a/></req>`, "cvc-complex-type"},
	{reqTag + ` k="x"><a/></req>`, "cvc-complex-type"},
	// GAP(xml): the Reader applies no attribute default (package
	// parser/xmltree's doc), so codec charges clause 3 on this document,
	// whose DOCTYPE supplies r, and DecodeReq leaves it undecided (#2073).
	{`<!DOCTYPE req [<!ATTLIST req r CDATA "d">]>` + reqTag + `><a/></req>`, "cvc-complex-type"},
	// An attribute of two's uses, not req's (clause 2.2.1): admitting another
	// declaration's uses decides it.
	{reqTag + ` l="x" r="y"><a/></req>`, "cvc-complex-type"},
}

// reqValid and reqInvalid are reqRows' valid and invalid documents.
const reqValid, reqInvalid = 4, 5

// reqsRows are reqs's documents, whose type has two required uses, r and s.
var reqsRows = []documentRow{
	{reqsTag + ` r="x" s="y"><a/></reqs>`, ""},
	{reqsTag + ` s="y" r="x"><a/></reqs>`, ""},
	{reqsTag + ` r="x"><a/></reqs>`, "cvc-complex-type"},
	{reqsTag + ` s="y"><a/></reqs>`, "cvc-complex-type"},
	// r twice and s absent, a well-formedness fault (package parser/xmltree's
	// "Namespace-scoped" contract): codec and DecodeReqs read no attribute.
	{reqsTag + ` r="x" r="z"><a/></reqs>`, "xml-wf"},
	{reqsTag + `><a/></reqs>`, "cvc-complex-type"},
}

// reqsValid and reqsInvalid are reqsRows' valid and invalid documents.
const reqsValid, reqsInvalid = 2, 4

// wildRows are wild's documents, whose type has an optional use k and an
// {attribute wildcard} of {namespace constraint} ·absent· and urn:b and
// {process contents} skip, whose field codec.Decode fills with each attribute
// it holds, in document order, nil where it holds none.
var wildRows = []documentRow{
	// No attribute: initialising the field to an empty slice fails this row,
	// which codec.Decode leaves nil.
	{wildTag + `><a/></wild>`, ""},
	{wildTag + ` x="1"><a/></wild>`, ""},
	// Two attributes: appending in reverse document order fails this row.
	{wildTag + ` x="1" xmlns:b="urn:b" b:y="2"><a/></wild>`, ""},
	// The guard row: k, which the wildcard admits too, is attributed to the
	// use (cvc-complex-type clause 2.1), so its field holds u and the slice x
	// alone; dropping the uses' cases where a wildcard is rendered fails it.
	{wildTag + ` k="u" x="1"><a/></wild>`, ""},
	{wildTag + xsiBindings + ` xsi:schemaLocation="urn:uses uses.xsd"><a/></wild>`, ""},
	// c:x, outside the {namespace constraint} (cvc-complex-type clause
	// 2.2.2): dropping the namespace test decides it.
	{wildTag + ` xmlns:c="urn:c" c:x="1"><a/></wild>`, "cvc-complex-type"},
	// xsi:type, which cvc-complex-type clause 2 sets apart from the wildcard.
	// Its namespace is outside the {namespace constraint} too, so deleting its
	// case leaves it undecided here; empties' skippedRows fail under that.
	{wildTag + xsiBindings + ` xsi:type="xs:anyType"><a/></wild>`, "cvc-elt"},
	{wildTag + ` x="1"></wild>`, "cvc-complex-content"},
}

// wildValid and wildInvalid are wildRows' valid and invalid documents.
const wildValid, wildInvalid = 5, 3

// laxWildRows are laxWild's documents, whose type has no attribute use and
// an {attribute wildcard} of {namespace constraint} any and {process
// contents} lax, so that u:g, which the top-level declaration of xs:int
// names, is a declared match its DecodeN checks against xs:int (cvc-attribute
// clause 3) and holds raw, as an emptyContent's does.
var laxWildRows = []documentRow{
	{laxTag + ` h="1"><a/></laxWild>`, ""},
	// A declared match held raw: deciding declared matches on the empty arm
	// alone, or holding the value its function maps it to, 5, fails it.
	{laxTag + ` xmlns:u="urn:uses" u:g=" 5"><a/></laxWild>`, ""},
	// A value xs:int rejects: dropping the match's value check decides it.
	{laxTag + ` xmlns:u="urn:uses" u:g="x"><a/></laxWild>`, "cvc-attribute"},
}

// laxWildValid and laxWildInvalid are laxWildRows' valid and invalid
// documents.
const laxWildValid, laxWildInvalid = 2, 1

// nestDocument is the document of laxNest or strictNest, the document element
// local, carrying attrs and holding content, u bound to urn:uses.
func nestDocument(local, attrs, content string) string {
	return `<` + local + ` xmlns="urn:uses" xmlns:u="urn:uses"` + attrs + `>` + content + `</` + local + `>`
}

// nestRows are the documents of local, laxNest or strictNest, whose type holds
// any number of children c of a nested type of empty content, LaxCell or
// StrictCell, each type under an {attribute wildcard} of any whose declared
// matches are u:g, u:id of xs:ID, u:idr of xs:IDREF, u:ent of xs:ENTITY and
// u:fix of a fixed 5 over xs:int. Each guard row names the mutation of codegen
// it fails under.
func nestRows(local string) []documentRow {
	return []documentRow{
		// The document element's matches join idrefTest, as an emptyContent's:
		// dropping matchedIDs from its closure identified leaves the first
		// undecided, and dropping the matches from elementOnlyEntry's idrefTest
		// decides the second.
		{nestDocument(local, ` u:id="a" u:idr="a"`, `<c/>`), ""},
		{nestDocument(local, ` u:idr="b"`, `<c/>`), "cvc-id"},
		// A nested type's match of a fixed declaration (cvc-attribute clause
		// 4): refusing it at a nested type fails the first, and dropping its
		// stage the second.
		{nestDocument(local, ``, `<c u:fix=" 05"/>`), ""},
		{nestDocument(local, ``, `<c u:fix="6"/>`), "cvc-attribute"},
		// A nested type's xs:ENTITY match: refusing it at a nested type fails
		// the first, and dropping its entityTest the second.
		{entityDTD + nestDocument(local, ``, `<c u:ent="a"/>`), ""},
		{entityDTD + nestDocument(local, ``, `<c u:ent="b"/>`), "cvc-attribute"},
		// A nested type's xs:ID and xs:IDREF matches, whose bindings are the
		// document's to join: two elements bound by one ID (cvc-id clause 2),
		// in two children and in the document element and a child, and an IDREF
		// no ID matches (clause 1). Holding a nested match of either unjoined
		// decides all three.
		{nestDocument(local, ``, `<c u:id="a"/><c u:id="a"/>`), "cvc-id"},
		{nestDocument(local, ` u:id="a"`, `<c u:id="a"/>`), "cvc-id"},
		{nestDocument(local, ``, `<c u:idr="a"/>`), "cvc-id"},
	}
}

// nestValid and nestInvalid are nestRows' valid and invalid documents.
const nestValid, nestInvalid = 3, 6

// nestHeld are documents of local, nestRows' one, codec.Decode decodes and the
// entry leaves undecided: a nested type's xs:ID match alone, and its xs:IDREF
// match of the document element's ID. Both fail where a nested match of either
// is held unjoined.
func nestHeld(local string) []string {
	return []string{
		nestDocument(local, ``, `<c u:id="a"/>`),
		nestDocument(local, ` u:id="a"`, `<c u:idr="a"/>`),
	}
}

// laxHeldRows are laxHeld's documents, whose content sequence occurs once or
// twice and is held as a slice, beside a lax {attribute wildcard} of any: the
// first two of nestRows, each failing where its twin does.
var laxHeldRows = []documentRow{
	{heldTag + ` u:id="a" u:idr="a"><a/><a/></laxHeld>`, ""},
	{heldTag + ` u:idr="b"><a/><a/></laxHeld>`, "cvc-id"},
}

// laxHeldValid and laxHeldInvalid are laxHeldRows' valid and invalid
// documents.
const laxHeldValid, laxHeldInvalid = 1, 1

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

// entry is one declaration's entry under test: its rows, the counts of their
// valid and invalid documents, held, the documents codec.Decode decodes and
// the entry leaves undecided, and check, which runs checkEntry on doc and
// names codec.Decode's outcome on it.
type entry struct {
	name           string
	rows           []documentRow
	valid, invalid int
	held           []string
	check          func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T.
func entryOf[T any](name string, decode func([]byte) (T, error), rows []documentRow, valid, invalid int, held ...string) entry {
	return entry{name, rows, valid, invalid, held, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc)
		return checkEntry(t, schema, decode, doc), codecOutcome(err)
	}}
}

// entries are the nine entries, in uses.xsd's order.
var entries = []entry{
	entryOf("zero", DecodeZero, zeroRows, zeroValid, zeroInvalid),
	entryOf("two", DecodeTwo, twoRows, twoValid, twoInvalid),
	entryOf("req", DecodeReq, reqRows, reqValid, reqInvalid),
	entryOf("reqs", DecodeReqs, reqsRows, reqsValid, reqsInvalid),
	entryOf("wild", DecodeWild, wildRows, wildValid, wildInvalid),
	entryOf("laxWild", DecodeLaxWild, laxWildRows, laxWildValid, laxWildInvalid),
	entryOf("laxNest", DecodeLaxNest, nestRows("laxNest"), nestValid, nestInvalid, nestHeld("laxNest")...),
	entryOf("strictNest", DecodeStrictNest, nestRows("strictNest"), nestValid, nestInvalid, nestHeld("strictNest")...),
	entryOf("laxHeld", DecodeLaxHeld, laxHeldRows, laxHeldValid, laxHeldInvalid),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows and held documents, every one among them a distinct document:
// each row's codec outcome is codec.Decode's, each of its valid documents is
// decided and each invalid one undecided, and each held document is one
// codec.Decode decodes and the entry leaves undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	var docs []string
	for _, e := range entries {
		for _, row := range e.rows {
			docs = append(docs, row.doc)
		}
		docs = append(docs, e.held...)
	}
	if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(docs) {
		t.Fatalf("%d distinct documents among %d rows", distinct, len(docs))
	}
	for _, e := range entries {
		var decided, undecided int
		for _, row := range e.rows {
			isDecided, outcome := e.check(t, schema, []byte(row.doc))
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", row.doc, outcome, row.codec)
			}
			switch {
			case row.codec == "" && isDecided:
				decided++
			case row.codec == "":
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", row.doc, e.name)
			case !isDecided:
				undecided++
			}
		}
		if decided != e.valid || undecided != e.invalid || len(e.rows) != e.valid+e.invalid {
			t.Errorf("%s: %d rows, %d valid decided and %d invalid undecided, want %d and %d", e.name, len(e.rows), decided, undecided, e.valid, e.invalid)
		}
		for _, doc := range e.held {
			isDecided, outcome := e.check(t, schema, []byte(doc))
			if outcome != "" || isDecided {
				t.Errorf("%q: codec.Decode's outcome is %q and %s's entry decides it %t, want \"\" and false", doc, outcome, e.name, isDecided)
			}
		}
		t.Logf("%s: %d valid rows decided of %d; %d invalid rows undecided of %d; %d held", e.name, decided, e.valid, undecided, e.invalid, len(e.held))
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows and held documents; an entry leaves a document of another root
// undecided, which checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add([]byte(row.doc))
		}
		for _, doc := range e.held {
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

// invalidUTF8 are byte sequences that are no UTF-8, each alone and between
// characters: a lone continuation byte, a truncated sequence, overlong
// forms, a surrogate's encoding, one above U+10FFFF, and bytes no sequence
// starts with.
var invalidUTF8 = []string{
	"\x80", "\xbf", "\xc3", "\xe2\x82", "\xf0\x9f\x98",
	"\xc0\x80", "\xc1\xbf", "\xe0\x80\x80", "\xf0\x80\x80\x80",
	"\xed\xa0\x80", "\xed\xbf\xbf", "\xf4\x90\x80\x80",
	"\xf5\x80\x80\x80", "\xfe", "\xff",
	"a\x80", "\x80a", "a\xffb", "é\xc3",
}

// leafOutcome is one function's answer for a lexical: the value it maps to,
// or the error it rejects with.
type leafOutcome struct {
	value string
	err   string
	rule  xsderr.Rule
}

// TestLeafParity holds parseZero, the function strict's xs:string Emitter
// writes and every leaf of every entry maps through, to strict's xs:string
// Mapping.Parse over every Unicode scalar value alone, U+0000 to U+10FFFF but
// the surrogates, and over invalidUTF8: each lexical one accepts the other
// accepts, mapped to the same string, and each one rejects the other rejects
// with the same rule and message.
func TestLeafParity(t *testing.T) {
	m, ok := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "string"})
	if !ok {
		t.Fatal("strict maps no xs:string")
	}
	outcome := func(v string, err error) leafOutcome {
		if err == nil {
			return leafOutcome{value: v}
		}
		rule, _ := xsderr.RuleOf(err)
		return leafOutcome{err: err.Error(), rule: rule}
	}
	var lexicals []string
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if utf8.ValidRune(r) {
			lexicals = append(lexicals, string(r))
		}
	}
	lexicals = append(lexicals, invalidUTF8...)
	var accepted, rejected int
	for _, lexical := range lexicals {
		fast := outcome(parseZero([]byte(lexical)))
		v, err := m.Parse(lexical, nil)
		var canonical string
		if err == nil {
			canonical, err = m.Canonical(v)
			if err != nil {
				t.Fatalf("%q: Canonical: %v", lexical, err)
			}
		}
		runtime := outcome(canonical, err)
		if fast != runtime || fast.err != "" && fast.rule != "cvc-datatype-valid" {
			t.Errorf("%q: parseZero answers %+v, Mapping.Parse %+v", lexical, fast, runtime)
		}
		if fast.err == "" {
			accepted++
			continue
		}
		rejected++
	}
	t.Logf("%d lexicals: %d accepted, %d rejected under cvc-datatype-valid, each alike", len(lexicals), accepted, rejected)
}

// allocsOf returns the testing.AllocsPerRun figures of decode, the Decode
// function of T, and of codec.Decode[T] on data, the schema and backend built
// and the data made outside the measurement.
func allocsOf[T any](schema *xsd.Schema, decode func([]byte) (T, error), data []byte) (fast, runtime float64) {
	backend := strict.New()
	fast = testing.AllocsPerRun(1000, func() { _, _ = decode(data) })
	runtime = testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[T](schema, backend, data) })
	return fast, runtime
}

// TestDecodeAllocs pins each entry's allocations on one document of its
// declaration at the figure its row holds, below codec.Decode's on the same
// document. Each document declares one namespace: a second declaration on a
// tag costs xmltree's bindingsOf one allocation more under go1.26.11 than
// under go1.26.0, whose compiler backs its first append on the stack (#4710).
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	for _, tc := range []struct {
		name, doc string
		allocs    func(*xsd.Schema, []byte) (float64, float64)
		want      float64
	}{
		{"zero", zeroTag + `><a>1</a><a>2</a></zero>`, func(s *xsd.Schema, d []byte) (float64, float64) { return allocsOf(s, DecodeZero, d) }, 50},
		{"two", twoTag + ` k="x" l="y"><a>1</a><a>2</a></two>`, func(s *xsd.Schema, d []byte) (float64, float64) { return allocsOf(s, DecodeTwo, d) }, 60},
		{"req", reqTag + ` r="y" k="x"><a>1</a><a>2</a></req>`, func(s *xsd.Schema, d []byte) (float64, float64) { return allocsOf(s, DecodeReq, d) }, 59},
		{"reqs", reqsTag + ` r="x" s="y"><a>1</a><a>2</a></reqs>`, func(s *xsd.Schema, d []byte) (float64, float64) { return allocsOf(s, DecodeReqs, d) }, 58},
		{"wild", wildTag + ` k="u" x="1"><a>1</a><a>2</a></wild>`, func(s *xsd.Schema, d []byte) (float64, float64) { return allocsOf(s, DecodeWild, d) }, 59},
		{"laxWild", `<u:laxWild xmlns:u="urn:uses" u:g="1"><u:a>1</u:a><u:a>2</u:a></u:laxWild>`, func(s *xsd.Schema, d []byte) (float64, float64) { return allocsOf(s, DecodeLaxWild, d) }, 61},
	} {
		if n := strings.Count(tc.doc, "xmlns"); n != 1 {
			t.Fatalf("%s: %s declares %d namespaces, want 1", tc.name, tc.doc, n)
		}
		fast, runtime := tc.allocs(schema, []byte(tc.doc))
		if fast != tc.want || fast >= runtime {
			t.Errorf("%s: %v allocs/run, want %v, below codec.Decode's %v", tc.name, fast, tc.want, runtime)
		}
		t.Logf("%s: %s: entry %v allocs/run, codec.Decode %v", tc.name, tc.doc, fast, runtime)
	}
}
