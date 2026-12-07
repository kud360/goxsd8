package occurs

import (
	"errors"
	"reflect"
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's occurs.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("occurs.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// xsiBindings binds the prefixes xsi and xs, for the rows' start tags.
const xsiBindings = ` xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema"`

// The start tags the rows open, each binding the default namespace to
// urn:occurs.
const (
	oneTag  = `<one xmlns="urn:occurs"`
	optTag  = `<opt xmlns="urn:occurs"`
	manyTag = `<many xmlns="urn:occurs"`
)

// documentRow is one document TestDecode compares an entry and codec.Decode
// on, and codec.Decode's outcome on it, as codecOutcome names it.
type documentRow struct {
	doc, codec string
}

// oneRows are one's documents, whose one particle a occurs exactly once: the
// valid ones (codec ""), then the invalid ones, each holding codec's first
// violation rule, "xml-wf" for an ill-formed one and "decline" for a declined
// one.
var oneRows = []documentRow{
	{oneTag + `><a>x</a></one>`, ""},
	{oneTag + `><a/></one>`, ""},
	{oneTag + ">\n  <a> x  y </a>\n</one>", ""},
	{oneTag + xsiBindings + ` xsi:schemaLocation="urn:occurs occurs.xsd"><a>x</a></one>`, ""},
	// a absent (cvc-accept clause 2.1): reading 1..1 as 0..1, with no final
	// test, decides it.
	{oneTag + `/>`, "cvc-complex-content"},
	// a repeated (cvc-accept clause 2.2): admitting a max-1 particle again
	// decides it.
	{oneTag + `><a>x</a><a>y</a></one>`, "cvc-complex-content"},
	{oneTag + `><b/></one>`, "cvc-complex-content"},
	{oneTag + `><a xmlns="">x</a></one>`, "cvc-complex-content"},
	{oneTag + `>t<a>x</a></one>`, "cvc-complex-type"},
	{oneTag + "><a>x</a>\u00a0</one>", "cvc-complex-type"},
	{oneTag + ` k="x"><a>x</a></one>`, "cvc-complex-type"},
	{oneTag + `><a k="x">x</a></one>`, "cvc-type"},
	{oneTag + `><a><b/></a></one>`, "cvc-type"},
	{oneTag + xsiBindings + ` xsi:nil="true"/>`, "cvc-elt"},
	{oneTag + xsiBindings + ` xsi:type="xs:anyType"><a>x</a></one>`, "cvc-elt"},
	{oneTag + xsiBindings + `><a xsi:nil="true"/></one>`, "cvc-elt"},
	{oneTag + xsiBindings + `><a xsi:type="xs:string">x</a></one>`, "decline"},
	{`<one><a>x</a></one>`, "cvc-assess-elt"},
	{oneTag + `><a>x</a>`, "xml-wf"},
}

// oneValid and oneInvalid are oneRows' valid and invalid documents.
const oneValid, oneInvalid = 4, 15

// optRows are opt's documents, whose one particle a occurs at most once.
var optRows = []documentRow{
	// a absent: keeping the final test, as for 1..1, leaves both undecided.
	{optTag + `/>`, ""},
	{optTag + ">\n</opt>", ""},
	{optTag + `><a>x</a></opt>`, ""},
	{optTag + `><a/></opt>`, ""},
	// a repeated (cvc-accept clause 2.2): admitting a max-1 particle again
	// decides both.
	{optTag + `><a>x</a><a>y</a></opt>`, "cvc-complex-content"},
	{optTag + `><a/><a/></opt>`, "cvc-complex-content"},
	{optTag + `><b/></opt>`, "cvc-complex-content"},
	{optTag + `><a xmlns="">x</a></opt>`, "cvc-complex-content"},
	{optTag + `>t</opt>`, "cvc-complex-type"},
	{optTag + "><a>x</a>\u00a0</opt>", "cvc-complex-type"},
	{optTag + ` k="x"/>`, "cvc-complex-type"},
	{optTag + `><a k="x">x</a></opt>`, "cvc-type"},
	{optTag + `><a><b/></a></opt>`, "cvc-type"},
	{optTag + xsiBindings + ` xsi:nil="true"/>`, "cvc-elt"},
	{optTag + xsiBindings + ` xsi:type="xs:anyType"/>`, "cvc-elt"},
	{optTag + xsiBindings + `><a xsi:nil="true"/></opt>`, "cvc-elt"},
	{optTag + xsiBindings + `><a xsi:type="xs:string">x</a></opt>`, "decline"},
	{`<opt/>`, "cvc-assess-elt"},
	{optTag + `>`, "xml-wf"},
	// No document element (XML 1.0 [1]): DecodeOpt has no final test, so
	// the Reader's error alone leaves it undecided; reading that error as the
	// end of input decides it and the unclosed row above.
	{``, "xml-wf"},
}

// optValid and optInvalid are optRows' valid and invalid documents.
const optValid, optInvalid = 4, 16

// manyRows are many's documents, whose one particle a occurs any number of
// times.
var manyRows = []documentRow{
	// No a: keeping the final test, as for 1..unbounded, leaves it undecided,
	// and decoding A as an empty slice, not codec's nil, fails
	// reflect.DeepEqual.
	{manyTag + `/>`, ""},
	{manyTag + `><a>x</a></many>`, ""},
	{manyTag + `><a>x</a><a/><a>y</a></many>`, ""},
	{manyTag + ">\n  <a>x</a>\n  <a>y</a>\n</many>", ""},
	{manyTag + `><a>x</a><b/></many>`, "cvc-complex-content"},
	{manyTag + `><a xmlns="">x</a></many>`, "cvc-complex-content"},
	{manyTag + `><a>x</a>t<a>y</a></many>`, "cvc-complex-type"},
	{manyTag + "><a>x</a>\u00a0<a>y</a></many>", "cvc-complex-type"},
	{manyTag + ` k="x"/>`, "cvc-complex-type"},
	{manyTag + `><a>x</a><a k="x">y</a></many>`, "cvc-type"},
	{manyTag + `><a><b/></a></many>`, "cvc-type"},
	{manyTag + xsiBindings + ` xsi:nil="true"/>`, "cvc-elt"},
	{manyTag + xsiBindings + ` xsi:type="xs:anyType"/>`, "cvc-elt"},
	{manyTag + xsiBindings + `><a>x</a><a xsi:nil="true"/></many>`, "cvc-elt"},
	{manyTag + xsiBindings + `><a xsi:type="xs:string">x</a></many>`, "decline"},
	{manyTag + `><a>x</a>`, "xml-wf"},
	{`<many><a>x</a></many>`, "cvc-assess-elt"},
	// No document element: DecodeMany has no final test, so the Reader's
	// error alone leaves it undecided; reading that error as the end of input
	// decides it and the unclosed row above.
	{`<?xml version="1.0"?><!-- c -->`, "xml-wf"},
}

// manyValid and manyInvalid are manyRows' valid and invalid documents.
const manyValid, manyInvalid = 4, 14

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
// valid and invalid documents, and check, which runs checkEntry on doc and
// names codec.Decode's outcome on it.
type entry struct {
	name           string
	rows           []documentRow
	valid, invalid int
	check          func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T.
func entryOf[T any](name string, decode func([]byte) (T, error), rows []documentRow, valid, invalid int) entry {
	return entry{name, rows, valid, invalid, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc)
		return checkEntry(t, schema, decode, doc), codecOutcome(err)
	}}
}

// entries are the three entries, in occurs.xsd's order.
var entries = []entry{
	entryOf("one", DecodeOne, oneRows, oneValid, oneInvalid),
	entryOf("opt", DecodeOpt, optRows, optValid, optInvalid),
	entryOf("many", DecodeMany, manyRows, manyValid, manyInvalid),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows, every row among them a distinct document: each row's codec
// outcome is codec.Decode's, each of its valid documents is decided and
// each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	var docs []string
	for _, e := range entries {
		for _, row := range e.rows {
			docs = append(docs, row.doc)
		}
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
		t.Logf("%s: %d valid rows decided of %d; %d invalid rows undecided of %d", e.name, decided, e.valid, undecided, e.invalid)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which
// checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add([]byte(row.doc))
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

// TestLeafParity holds parseOne, the function strict's xs:string Emitter
// writes and every entry's leaf maps through, to strict's xs:string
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
		fast := outcome(parseOne([]byte(lexical)))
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
			t.Errorf("%q: parseOne answers %+v, Mapping.Parse %+v", lexical, fast, runtime)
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
// document.
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	for _, tc := range []struct {
		name, doc string
		allocs    func(*xsd.Schema, []byte) (float64, float64)
		want      float64
	}{
		{"one", oneTag + `><a>x</a></one>`, func(s *xsd.Schema, d []byte) (float64, float64) { return allocsOf(s, DecodeOne, d) }, 41},
		{"opt", optTag + `><a>x</a></opt>`, func(s *xsd.Schema, d []byte) (float64, float64) { return allocsOf(s, DecodeOpt, d) }, 42},
		{"many", manyTag + `><a>x</a><a>y</a></many>`, func(s *xsd.Schema, d []byte) (float64, float64) { return allocsOf(s, DecodeMany, d) }, 50},
	} {
		fast, runtime := tc.allocs(schema, []byte(tc.doc))
		if fast != tc.want || fast >= runtime {
			t.Errorf("%s: %v allocs/run, want %v, below codec.Decode's %v", tc.name, fast, tc.want, runtime)
		}
		t.Logf("%s: %s: entry %v allocs/run, codec.Decode %v", tc.name, tc.doc, fast, runtime)
	}
}
