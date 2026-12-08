package boolean

import (
	"bytes"
	"encoding/xml"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// seeds are the lexicals the differential compares decodeB and codec.Decode
// on: strict's xs:boolean vectors (builtin/strict's TestBooleanParseAndCanonical
// and TestBooleanReject), whiteSpace and case variants, U+00A0, which
// whiteSpace does not normalise, among them, and the warden's probe P1
// lexicals ("true", " 1 ", "yes", "TRUE", ""). TestDifferential holds them
// distinct.
var seeds = []string{
	"true", "false", "1", "0",
	"True", "FALSE", "TRUE", "yes", "no", " true", "true ", "2", "", "01",
	" 1 ", "\t0\n", "\r\ntrue\t", "  false  ", " ", "1 0", "1  0", "tr\tue", "\t1\r\n0", "+1", "\u00a0true",
}

// seedCount is len(seeds), the figure TestDifferential quotes.
const seedCount = 25

// typeRule is cvc-type (Structures §3.3.4.4), the rule codec.Decode charges a
// rejected lexical to, its cause the rule the lexical failed (clause 3.1.3).
const typeRule xsderr.Rule = "cvc-type"

// parseSchema parses this package's boolean.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("boolean.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// document is the one-element document holding lexical as b's content, each
// character escaped so that the element's value is lexical itself.
func document(t testing.TB, lexical string) []byte {
	t.Helper()
	var b bytes.Buffer
	b.WriteString(`<b xmlns="urn:boolean">`)
	if err := xml.EscapeText(&b, []byte(lexical)); err != nil {
		t.Fatal(err)
	}
	b.WriteString(`</b>`)
	return b.Bytes()
}

// outcome is one path's answer for a lexical: accepted with its value, or
// rejected under rule, which is empty for an error that is no rejection.
type outcome struct {
	accepted bool
	value    B
	rule     xsderr.Rule
}

// fast is decodeB's outcome for lexical: its rejection's rule is the
// *xsderr.Error's Rule.
func fast(lexical string) outcome {
	v, err := decodeB([]byte(lexical))
	if err == nil {
		return outcome{accepted: true, value: v}
	}
	var xe *xsderr.Error
	if !errors.As(err, &xe) {
		return outcome{}
	}
	return outcome{rule: xe.Rule}
}

// runtime is codec.Decode[B]'s outcome on lexical's document: its rejection's
// rule is the inner rule of its one violation's cvc-type chain.
func runtime(t testing.TB, schema *xsd.Schema, lexical string) outcome {
	v, err := codec.Decode[B](schema, strict.New(), document(t, lexical))
	if err == nil {
		return outcome{accepted: true, value: *v}
	}
	violations := codec.ViolationsOf(err)
	var inner *xsderr.Error
	if len(violations) != 1 || violations[0].Rule != typeRule || !errors.As(violations[0].Err, &inner) {
		return outcome{}
	}
	return outcome{rule: inner.Rule}
}

// disagreements counts, for lexical, a value disagreement where one path
// accepts it and the other does not, or both do with different values, and a
// rule disagreement where both reject it under different rules or either
// returns an error that is no rejection.
func disagreements(t testing.TB, schema *xsd.Schema, lexical string) (values, rules int) {
	f, r := fast(lexical), runtime(t, schema, lexical)
	switch {
	case f.accepted != r.accepted:
		t.Errorf("%q: decodeB answers %+v, codec.Decode %+v", lexical, f, r)
		return 1, 0
	case f.accepted && f.value != r.value:
		t.Errorf("%q: decodeB gives %v, codec.Decode %v", lexical, f.value, r.value)
		return 1, 0
	case !f.accepted && (f.rule == "" || f.rule != r.rule):
		t.Errorf("%q: decodeB rejects under %+v, codec.Decode under %+v", lexical, f, r)
		return 0, 1
	}
	return 0, 0
}

// checkCollapse fails unless collapseWhiteSpace gives for lexical what
// value.ApplyWhiteSpace gives for xs:boolean, leaving its argument unwritten.
// It holds the interior runs the differential cannot see: no xs:boolean
// lexical holds one, so decodeB rejects a lexical holding one however it
// collapses it.
func checkCollapse(t testing.TB, schema *xsd.Schema, lexical string) {
	t.Helper()
	td, ok := schema.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: "boolean"})
	st, isSimple := td.(*xsd.SimpleType)
	if !ok || !isSimple {
		t.Fatal("the schema holds no simple type xs:boolean")
	}
	want, err := value.ApplyWhiteSpace(schema, st, lexical)
	if err != nil {
		t.Fatal(err)
	}
	arg := []byte(lexical)
	if got := string(collapseWhiteSpace(arg)); got != want || string(arg) != lexical {
		t.Errorf("collapseWhiteSpace(%q) = %q, leaving %q; value.ApplyWhiteSpace gives %q", lexical, got, arg, want)
	}
}

// TestCollapseWhiteSpace runs checkCollapse over the seeds.
func TestCollapseWhiteSpace(t *testing.T) {
	schema := parseSchema(t)
	for _, lexical := range seeds {
		checkCollapse(t, schema, lexical)
	}
}

// TestDifferential holds decodeB to codec.Decode[B] on strict's backend over
// the seedCount seeds: 0 value disagreements and 0 rule disagreements.
func TestDifferential(t *testing.T) {
	if len(seeds) != seedCount {
		t.Fatalf("%d seeds, want %d", len(seeds), seedCount)
	}
	if distinct := len(slices.Compact(slices.Sorted(slices.Values(seeds)))); distinct != seedCount {
		t.Fatalf("%d distinct seeds, want %d", distinct, seedCount)
	}
	schema := parseSchema(t)
	var values, rules int
	for _, lexical := range seeds {
		v, r := disagreements(t, schema, lexical)
		values += v
		rules += r
	}
	t.Logf("%d seeds: %d value disagreements, %d rule disagreements", len(seeds), values, rules)
}

// FuzzDifferential runs checkCollapse and TestDifferential's comparison on
// fuzzed lexicals from the same seeds, skipping the comparison for one whose
// document codec.Decode does not assess (no XML character, or not UTF-8).
func FuzzDifferential(f *testing.F) {
	for _, lexical := range seeds {
		f.Add(lexical)
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, lexical string) {
		checkCollapse(t, schema, lexical)
		if _, err := codec.Decode[B](schema, strict.New(), document(t, lexical)); err != nil && codec.ViolationsOf(err) == nil {
			t.Skip("codec.Decode does not assess the document")
		}
		disagreements(t, schema, lexical)
	})
}

// fastAllocs is the testing.AllocsPerRun figure of decodeB alone, not a
// document decode, on each seed codec.Decode[B] accepts on strict's backend.
const fastAllocs = 0

// TestFastAllocs pins decodeB's allocations at fastAllocs on each seed
// codec.Decode[B] accepts.
func TestFastAllocs(t *testing.T) {
	schema := parseSchema(t)
	measured := 0
	for _, lexical := range seeds {
		if _, err := codec.Decode[B](schema, strict.New(), document(t, lexical)); err != nil {
			continue
		}
		measured++
		b := []byte(lexical)
		if got := testing.AllocsPerRun(1000, func() { _, _ = decodeB(b) }); got != fastAllocs {
			t.Errorf("decodeB(%q): %v allocs/run, want %d", lexical, got, fastAllocs)
		}
	}
	if measured == 0 {
		t.Fatal("no seed decodes")
	}
	t.Logf("%d seeds decode: each %d allocs/run", measured, fastAllocs)
}

// xsi opens a start tag of b binding the prefix xsi to the XML Schema
// Instance namespace and xs to the XML Schema namespace.
const xsi = `<b xmlns="urn:boolean" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema"`

// documentRow is one document TestDecodeB compares DecodeB and codec.Decode
// on, and codec.Decode[B]'s outcome on it, as codecOutcome names it.
type documentRow struct {
	doc, codec string
}

// structuralRows are TestDecodeB's documents beyond each seed's: the valid
// ones (codec "") vary the document around the content "true", and the
// invalid ones reach each structural outcome codec.Decode[B] gives b: a wrong
// root, an element child, an undeclared attribute, xsi:nil, xsi:type, an
// ill-formed document and the decline.
var structuralRows = []documentRow{
	{xsi + ` xsi:schemaLocation="urn:boolean boolean.xsd">true</b>`, ""},
	{xsi + ` xsi:schemaLocation="a">true</b>`, ""},
	{xsi + ` xsi:noNamespaceSchemaLocation="boolean.xsd">true</b>`, ""},
	{`<b xmlns="urn:boolean">tr<!-- x -->ue</b>`, ""},
	{`<b xmlns="urn:boolean"><![CDATA[true]]></b>`, ""},
	{`<b xmlns="urn:boolean"><?pi?>true</b>`, ""},
	{`<?xml version="1.0"?><!-- c --><?pi x?> <p:b xmlns:p="urn:boolean">&#x74;rue</p:b><!-- t --> `, ""},
	{`<?xml version="1.1"?><b xmlns="urn:boolean">true</b>`, ""},
	{"\xef\xbb\xbf<b xmlns=\"urn:boolean\">true</b>", ""},
	{`<!DOCTYPE b [<!ENTITY t "true">]><b xmlns="urn:boolean">&t;</b>`, ""},
	{`<!DOCTYPE b SYSTEM "x.dtd"><b xmlns="urn:boolean">true</b>`, ""},
	// GAP(xml): the Reader applies no attribute default (package
	// parser/xmltree's doc), so this document decodes, and DecodeB decides
	// it, where a validating read supplies foo and charges cvc-type (#2073).
	{`<!DOCTYPE b [<!ATTLIST b foo CDATA "x">]><b xmlns="urn:boolean">true</b>`, ""},
	{`<c xmlns="urn:boolean">true</c>`, "cvc-assess-elt"},
	{`<b>true</b>`, "cvc-assess-elt"},
	{`<b xmlns="urn:boolean"><c/>true</b>`, "cvc-type"},
	{`<b xmlns="urn:boolean">true<c/></b>`, "cvc-type"},
	{`<b xmlns="urn:boolean" schemaLocation="boolean.xsd">true</b>`, "cvc-type"},
	{`<b xmlns="urn:boolean" foo="1">true</b>`, "cvc-type"},
	{`<b xmlns="urn:boolean" xml:lang="en">true</b>`, "cvc-type"},
	{xsi + ` xsi:foo="1">true</b>`, "cvc-type"},
	{xsi + ` xsi:nil="true"/>`, "cvc-elt"},
	{xsi + ` xsi:nil="false">true</b>`, "cvc-elt"},
	{xsi + ` xsi:type="xs:string">true</b>`, "cvc-elt"},
	{xsi + ` xsi:type="xs:boolean">true</b>`, "decline"},
	{`<b xmlns="urn:boolean"/>`, "cvc-type"},
	{`<b xmlns="urn:boolean">true`, "xml-wf"},
	{`<b xmlns="urn:boolean">true</b><c/>`, "xml-wf"},
	{`<b xmlns="urn:boolean">&undefined;</b>`, "xml-wf"},
	{``, "xml-wf"},
}

// documentRows are one row per seed, its document, valid where decodeB
// accepts the seed and otherwise charged cvc-type, the rule codec.Decode
// charges a rejected lexical to, then structuralRows.
func documentRows(t testing.TB) []documentRow {
	rows := make([]documentRow, 0, len(seeds)+len(structuralRows))
	for _, lexical := range seeds {
		row := documentRow{doc: string(document(t, lexical))}
		if _, err := decodeB([]byte(lexical)); err != nil {
			row.codec = string(typeRule)
		}
		rows = append(rows, row)
	}
	return append(rows, structuralRows...)
}

// validRows and invalidRows are the counts of documentRows codec.Decode[B]
// decodes and does not, the figures TestDecodeB quotes.
const validRows, invalidRows = 22, 32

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

// checkEntry fails unless DecodeB keeps on doc both arms of the entry
// contract package codegen's doc states under "The Emitter seam", and reports
// whether DecodeB decided doc.
func checkEntry(t testing.TB, schema *xsd.Schema, doc []byte) bool {
	t.Helper()
	got, err := DecodeB(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || got != *new(B) {
			t.Errorf("%q: DecodeB = (%v, %v), want the zero B and an error wrapping errors.ErrUnsupported", doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[B](schema, strict.New(), doc)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: DecodeB decides %v, codec.Decode[B] gives (%v, %v)", doc, got, want, cerr)
	}
	return true
}

// TestDecodeB holds DecodeB to codec.Decode[B] on strict's backend over
// documentRows, distinct documents: each valid row is decided, validRows of
// them, and each invalid one undecided, invalidRows of them, codec.Decode[B]'s
// outcome on each being the row's.
func TestDecodeB(t *testing.T) {
	schema := parseSchema(t)
	rows := documentRows(t)
	docs := make([]string, len(rows))
	for i, row := range rows {
		docs[i] = row.doc
	}
	if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(rows) {
		t.Fatalf("%d distinct documents among %d rows", distinct, len(rows))
	}
	var valid, invalid, decided, undecided int
	for _, row := range rows {
		_, err := codec.Decode[B](schema, strict.New(), []byte(row.doc))
		if got := codecOutcome(err); got != row.codec {
			t.Errorf("%q: codec.Decode[B]'s outcome is %q, the row says %q", row.doc, got, row.codec)
		}
		isDecided := checkEntry(t, schema, []byte(row.doc))
		switch {
		case row.codec == "" && isDecided:
			valid++
			decided++
		case row.codec == "":
			valid++
			t.Errorf("%q: DecodeB does not decide a document codec.Decode[B] decodes", row.doc)
		case !isDecided:
			invalid++
			undecided++
		default:
			invalid++
		}
	}
	if valid != validRows || invalid != invalidRows {
		t.Errorf("%d valid and %d invalid rows, want %d and %d", valid, invalid, validRows, invalidRows)
	}
	t.Logf("%d valid rows: %d decided; %d invalid rows: %d undecided", valid, decided, invalid, undecided)
}

// FuzzDecodeB runs checkEntry on fuzzed documents from documentRows'.
func FuzzDecodeB(f *testing.F) {
	for _, row := range documentRows(f) {
		f.Add([]byte(row.doc))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		checkEntry(t, schema, doc)
	})
}

// entryAllocs is the testing.AllocsPerRun figure of DecodeB on allocsDocument.
const entryAllocs = 34

// allocsDocument is the document TestDecodeAllocs measures DecodeB and
// codec.Decode[B] on.
const allocsDocument = `<b xmlns="urn:boolean">true</b>`

// TestDecodeAllocs pins DecodeB's allocations on allocsDocument at
// entryAllocs, below codec.Decode[B]'s on the same document, the schema and
// backend built outside the measurement.
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	data := []byte(allocsDocument)
	fast := testing.AllocsPerRun(1000, func() { _, _ = DecodeB(data) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[B](schema, backend, data) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeB: %v allocs/run, want %d, below codec.Decode[B]'s %v", fast, entryAllocs, runtime)
	}
	t.Logf("%s: DecodeB %v allocs/run, codec.Decode[B] %v", allocsDocument, fast, runtime)
}

// bName is the expanded name of boolean.xsd's element b, the name codec.Append
// writes a B under.
var bName = xsd.QName{Space: "urn:boolean", Local: "b"}

// prefix is what each dst TestAppendB passes holds, with spare capacity after
// it.
const prefix = "PRE"

// TestAppendB holds AppendB to codec.Append on strict's backend over true and
// false: each is written, a dst holding prefix passed, as the bytes
// codec.Append writes after prefix.
func TestAppendB(t *testing.T) {
	schema := parseSchema(t)
	for _, v := range []B{true, false} {
		dst := append(make([]byte, 0, 64), prefix...)
		got, err := AppendB(dst, v)
		want, cerr := codec.Append(nil, schema, strict.New(), bName, v)
		if err != nil || cerr != nil || string(got) != prefix+string(want) {
			t.Errorf("%v: AppendB = (%q, %v), a dst holding %q passed; codec.Append gives (%q, %v)", v, got, err, prefix, want, cerr)
		}
	}
}

// appendAllocs is the testing.AllocsPerRun figure of AppendB on true, into a
// dst of capacity 4096.
const appendAllocs = 0

// TestAppendAllocs pins AppendB's allocations on true, into a dst of capacity
// 4096, at appendAllocs, below codec.Append's on the same value and dst, the
// dst made and the schema and backend built outside the measurement.
func TestAppendAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	dst := make([]byte, 0, 4096)
	fast := testing.AllocsPerRun(1000, func() { _, _ = AppendB(dst, true) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Append(dst, schema, backend, bName, B(true)) })
	if fast != appendAllocs || fast >= runtime {
		t.Errorf("AppendB: %v allocs/run, want %d, below codec.Append's %v", fast, appendAllocs, runtime)
	}
	t.Logf("true: AppendB %v allocs/run, codec.Append %v", fast, runtime)
}
