package order

import (
	"errors"
	"os"
	"path/filepath"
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

// readme is the directory holding README's order.xsd and order.xml, which
// this package's xsd_gen.go and xsd_fast_gen.go are generated from and
// measured on.
var readme = filepath.Join("..", "..", "..", "..", "testdata", "readme")

// parseSchema parses README's order.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("order.xsd", parser.WithResolver(loader.Dir(readme)), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// readmeDocument is README's order.xml as committed.
func readmeDocument(t testing.TB) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(readme, "order.xml"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// The start tags the rows open: o binds the default namespace to urn:o, and
// xsi the prefixes xsi and xs as well.
const (
	o   = `<order xmlns="urn:o"`
	xsi = `<order xmlns="urn:o" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema"`
)

// documentRow is one document TestDecodeOrder compares DecodeOrder and
// codec.Decode on, and codec.Decode[Order]'s outcome on it, as codecOutcome
// names it.
type documentRow struct {
	doc, codec string
}

// p2Rows are the warden's probe P2 (#4319), README's order.xml aside: its
// valid documents (codec ""), then one invalid document per structural
// outcome codec.Decode[Order] gives order, each row holding codec's first
// violation rule, "xml-wf" for the ill-formed one and "decline" for the
// declined one.
var p2Rows = []documentRow{
	{xsi + ` xsi:schemaLocation="urn:o order.xsd"><item>a</item></order>`, ""},
	{o + ">\n  <item>a<!-- c --><![CDATA[b]]>&amp;</item>\n  <item/>\n</order>", ""},
	// GAP(xml): the Reader applies no attribute default (package
	// parser/xmltree's doc), so this document decodes, and DecodeOrder
	// decides it, with Kind nil where a validating read supplies "d" (#2073).
	{`<!DOCTYPE order [<!ATTLIST order kind CDATA "d">]>` + o + `><item>a</item></order>`, ""},
	{`<!DOCTYPE order SYSTEM "order.dtd">` + o + `><item>a</item></order>`, ""},
	{o + `></order>`, "cvc-complex-content"},
	{o + ` foo="1"><item>a</item></order>`, "cvc-complex-type"},
	{o + `>t<item>a</item></order>`, "cvc-complex-type"},
	{`<other xmlns="urn:o"><item>a</item></other>`, "cvc-assess-elt"},
	{`<order><item>a</item></order>`, "cvc-assess-elt"},
	{o + `><other/></order>`, "cvc-complex-content"},
	{xsi + ` xsi:type="xs:anyType"><item>a</item></order>`, "cvc-elt"},
	{xsi + ` xsi:nil="true"/>`, "cvc-elt"},
	{o + `><item><b/></item></order>`, "cvc-type"},
	{o + ` foo="1"/>`, "cvc-complex-type"},
	{xsi + `><item xsi:nil="true"/></order>`, "cvc-elt"},
	{o + `><item>a</item>`, "xml-wf"},
	{xsi + `><item xsi:type="xs:string">a</item></order>`, "decline"},
}

// p2Valid and p2Invalid are P2's valid and invalid documents, README's
// order.xml among the valid ones, the figures TestDecodeOrder quotes.
const p2Valid, p2Invalid = 5, 13

// extraRows are the documents the grounding added to P2's (#4390): white
// space in item content and in kind's value, which no whiteSpace stage may
// touch, xs:string's whiteSpace being preserve; U+00A0, which is no XML 1.0
// S, between children; S spelled by references between children; and the
// gates P2 reaches no row of: a child in no namespace, kind in a namespace,
// an attribute on a child, xsi:noNamespaceSchemaLocation on a child.
var extraRows = []documentRow{
	{o + " kind=\" x  y \"><item> a  b </item><item>\t</item><item>a\r\nb</item></order>", ""},
	{o + " kind=\"a&#9;b&#10;\"><item>&#32;a</item></order>", ""},
	{o + "><item>a</item>\t&#xD;&#xA;&#x20;<item>b</item></order>", ""},
	{xsi + ` xsi:noNamespaceSchemaLocation="x"><item xsi:noNamespaceSchemaLocation="y">a</item></order>`, ""},
	{o + "><item>a</item>\u00a0<item>b</item></order>", "cvc-complex-type"},
	{o + "><item xmlns=\"\">a</item></order>", "cvc-complex-content"},
	{`<o:order xmlns:o="urn:o" o:kind="x"><o:item>a</o:item></o:order>`, "cvc-complex-type"},
	{o + `><item foo="1">a</item></order>`, "cvc-type"},
}

// extraValid and extraInvalid are extraRows' valid and invalid documents.
const extraValid, extraInvalid = 4, 4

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

// checkEntry fails unless DecodeOrder keeps on doc both arms of the entry
// contract package codegen's doc states under "The Emitter seam", and
// reports whether DecodeOrder decided doc.
func checkEntry(t testing.TB, schema *xsd.Schema, doc []byte) bool {
	t.Helper()
	got, err := DecodeOrder(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, Order{}) {
			t.Errorf("%q: DecodeOrder = (%+v, %v), want the zero Order and an error wrapping errors.ErrUnsupported", doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[Order](schema, strict.New(), doc)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: DecodeOrder decides %+v, codec.Decode[Order] gives (%+v, %v)", doc, got, want, cerr)
	}
	return true
}

// tally holds rows to codec.Decode[Order] and DecodeOrder: each row's codec
// outcome is codec.Decode[Order]'s, each valid row is decided and each
// invalid one undecided. It returns the counts of valid rows decided and of
// invalid rows undecided.
func tally(t *testing.T, schema *xsd.Schema, rows []documentRow) (decided, undecided int) {
	t.Helper()
	for _, row := range rows {
		_, err := codec.Decode[Order](schema, strict.New(), []byte(row.doc))
		if got := codecOutcome(err); got != row.codec {
			t.Errorf("%q: codec.Decode[Order]'s outcome is %q, the row says %q", row.doc, got, row.codec)
		}
		isDecided := checkEntry(t, schema, []byte(row.doc))
		switch {
		case row.codec == "" && isDecided:
			decided++
		case row.codec == "":
			t.Errorf("%q: DecodeOrder does not decide a document codec.Decode[Order] decodes", row.doc)
		case !isDecided:
			undecided++
		}
	}
	return decided, undecided
}

// documentRows are README's order.xml, then p2Rows, then extraRows.
func documentRows(t testing.TB) []documentRow {
	return slices.Concat([]documentRow{{string(readmeDocument(t)), ""}}, p2Rows, extraRows)
}

// TestDecodeOrder holds DecodeOrder to codec.Decode[Order] on strict's
// backend over documentRows, distinct documents: P2's p2Valid valid
// documents are each decided and its p2Invalid invalid ones each undecided,
// and so are extraRows' extraValid and extraInvalid.
func TestDecodeOrder(t *testing.T) {
	schema := parseSchema(t)
	rows := documentRows(t)
	docs := make([]string, len(rows))
	for i, row := range rows {
		docs[i] = row.doc
	}
	if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(rows) {
		t.Fatalf("%d distinct documents among %d rows", distinct, len(rows))
	}
	for _, set := range []struct {
		name           string
		rows           []documentRow
		valid, invalid int
	}{
		{"P2", rows[:1+len(p2Rows)], p2Valid, p2Invalid},
		{"extra", extraRows, extraValid, extraInvalid},
	} {
		decided, undecided := tally(t, schema, set.rows)
		if decided != set.valid || undecided != set.invalid || len(set.rows) != set.valid+set.invalid {
			t.Errorf("%s: %d rows, %d valid decided and %d invalid undecided, want %d and %d", set.name, len(set.rows), decided, undecided, set.valid, set.invalid)
		}
		t.Logf("%s: %d valid rows decided of %d; %d invalid rows undecided of %d", set.name, decided, set.valid, undecided, set.invalid)
	}
}

// FuzzDecodeOrder runs checkEntry on fuzzed documents from documentRows'.
func FuzzDecodeOrder(f *testing.F) {
	for _, row := range documentRows(f) {
		f.Add([]byte(row.doc))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		checkEntry(t, schema, doc)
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

// TestLeafParity holds parseOrder, the function strict's xs:string Emitter
// writes, to strict's xs:string Mapping.Parse over every Unicode scalar value
// alone, U+0000 to U+10FFFF but the surrogates, and over invalidUTF8: each
// lexical one accepts the other accepts, mapped to the same string, and each
// one rejects the other rejects with the same rule and message.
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
		fast := outcome(parseOrder([]byte(lexical)))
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
			t.Errorf("%q: parseOrder answers %+v, Mapping.Parse %+v", lexical, fast, runtime)
		}
		if fast.err == "" {
			accepted++
			continue
		}
		rejected++
	}
	t.Logf("%d lexicals: %d accepted, %d rejected under cvc-datatype-valid, each alike", len(lexicals), accepted, rejected)
}

// entryAllocs is the testing.AllocsPerRun figure of DecodeOrder on README's
// order.xml.
const entryAllocs = 64

// TestDecodeAllocs pins DecodeOrder's allocations on README's order.xml, as
// committed, at entryAllocs, below codec.Decode[Order]'s on the same
// document, the data read and the schema and backend built outside the
// measurement.
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	data := readmeDocument(t)
	fast := testing.AllocsPerRun(1000, func() { _, _ = DecodeOrder(data) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Order](schema, backend, data) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeOrder: %v allocs/run, want %d, below codec.Decode[Order]'s %v", fast, entryAllocs, runtime)
	}
	t.Logf("order.xml: DecodeOrder %v allocs/run, codec.Decode[Order] %v", fast, runtime)
}
