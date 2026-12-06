package pair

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

// parseSchema parses this package's pair.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("pair.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// The start tags the rows open: o binds the default namespace to urn:pair,
// and xsi the prefixes xsi and xs as well.
const (
	o   = `<pair xmlns="urn:pair"`
	xsi = `<pair xmlns="urn:pair" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema"`
)

// documentRow is one document TestDecodePair compares DecodePair and
// codec.Decode on, and codec.Decode[Pair]'s outcome on it, as codecOutcome
// names it.
type documentRow struct {
	doc, codec string
}

// orderRows are the documents that hold pair.xsd's sequence of a, one or
// more times, then b, one or more times (Structures §3.8.4.1.1), to its
// order: the valid ones (codec ""), then the invalid ones, each holding
// codec's first violation rule. Each guard row's comment names the
// misreading of DecodePair it fails under (#4456).
var orderRows = []documentRow{
	{o + ` k="x"><a>1</a><b>2</b></pair>`, ""},
	{o + `><a/><b/></pair>`, ""},
	{o + `><a>1</a><a>2</a><b>3</b></pair>`, ""},
	{o + `><a>1</a><b>2</b><b>3</b></pair>`, ""},
	// Out of order, and interleaved: matching each child by name in any order,
	// deciding where each particle matched one, decides these two and the next
	// row.
	{o + `><b/><a/></pair>`, "cvc-complex-content"},
	{o + `><a/><b/><a/></pair>`, "cvc-complex-content"},
	// Interleaved, ending on the last particle: admitting a child of the first
	// particle after one of the second decides this one alone.
	{o + `><a/><b/><a/><b/></pair>`, "cvc-complex-content"},
	// The second particle's name where the first is owed: treating the first
	// particle as optional decides these two.
	{o + `><b/></pair>`, "cvc-complex-content"},
	{o + `><b/><b/></pair>`, "cvc-complex-content"},
	// The first particle's name, then an undeclared one: checking the first
	// child's name alone decides this one, the two interleaved rows above, and
	// gateRows' four whose b is in no namespace, is nilled, carries an
	// attribute or carries xsi:type.
	{o + `><a/><c/></pair>`, "cvc-complex-content"},
	// The first particle's children alone: accepting them as the whole content
	// decides these two.
	{o + `><a/></pair>`, "cvc-complex-content"},
	{o + `><a/><a/></pair>`, "cvc-complex-content"},
	// No child: deciding at the end whatever particle the last child matched
	// decides this one and the two above.
	{o + `></pair>`, "cvc-complex-content"},
}

// orderValid and orderInvalid are orderRows' valid and invalid documents.
const orderValid, orderInvalid = 4, 9

// gateRows are the documents that reach each other gate of DecodePair: white
// space, comments, CDATA and references in a and b's content and in k's
// value, which no whiteSpace stage may touch, xs:string's whiteSpace being
// preserve, and S between children; then one invalid document per structural
// outcome codec.Decode[Pair] gives pair, each holding codec's first violation
// rule, "xml-wf" for the ill-formed one and "decline" for the declined one,
// and one per gate of each particle's children, a's and b's, which DecodePair
// tests by particle.
var gateRows = []documentRow{
	{o + " k=\" x  y \">\n  <a> a  b </a>\n  <b>a<!-- c --><![CDATA[b]]>&amp;</b>\n</pair>", ""},
	{o + " k=\"a&#9;b&#10;\"><a>&#32;a</a>\t&#xD;&#xA;&#x20;<b>\t</b></pair>", ""},
	{xsi + ` xsi:schemaLocation="urn:pair pair.xsd"><a xsi:noNamespaceSchemaLocation="x">1</a><b xsi:noNamespaceSchemaLocation="y">2</b></pair>`, ""},
	{o + `><a xmlns=""/><b/></pair>`, "cvc-complex-content"},
	{xsi + `><a xsi:nil="true"/><b/></pair>`, "cvc-elt"},
	{o + `><a><x/></a><b/></pair>`, "cvc-type"},
	{o + `><a foo="1"/><b/></pair>`, "cvc-type"},
	{xsi + `><a xsi:type="xs:string">1</a><b/></pair>`, "decline"},
	{o + ` foo="1"><a/><b/></pair>`, "cvc-complex-type"},
	{o + `>t<a/><b/></pair>`, "cvc-complex-type"},
	{o + "><a/>\u00a0<b/></pair>", "cvc-complex-type"},
	{`<other xmlns="urn:pair"><a/><b/></other>`, "cvc-assess-elt"},
	{`<pair><a/><b/></pair>`, "cvc-assess-elt"},
	{o + `><a/><b xmlns=""/></pair>`, "cvc-complex-content"},
	{`<p:pair xmlns:p="urn:pair" p:k="x"><p:a/><p:b/></p:pair>`, "cvc-complex-type"},
	{xsi + ` xsi:type="xs:anyType"><a/><b/></pair>`, "cvc-elt"},
	{xsi + ` xsi:nil="true"/>`, "cvc-elt"},
	{xsi + `><a/><b xsi:nil="true"/></pair>`, "cvc-elt"},
	{o + `><a/><b><x/></b></pair>`, "cvc-type"},
	{o + `><a/><b foo="1"/></pair>`, "cvc-type"},
	{o + `><a/><b/>`, "xml-wf"},
	{xsi + `><a/><b xsi:type="xs:string">1</b></pair>`, "decline"},
}

// gateValid and gateInvalid are gateRows' valid and invalid documents.
const gateValid, gateInvalid = 3, 19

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

// checkEntry fails unless DecodePair keeps on doc both arms of the entry
// contract package codegen's doc states under "The Emitter seam", and
// reports whether DecodePair decided doc.
func checkEntry(t testing.TB, schema *xsd.Schema, doc []byte) bool {
	t.Helper()
	got, err := DecodePair(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, Pair{}) {
			t.Errorf("%q: DecodePair = (%+v, %v), want the zero Pair and an error wrapping errors.ErrUnsupported", doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[Pair](schema, strict.New(), doc)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: DecodePair decides %+v, codec.Decode[Pair] gives (%+v, %v)", doc, got, want, cerr)
	}
	return true
}

// tally holds rows to codec.Decode[Pair] and DecodePair: each row's codec
// outcome is codec.Decode[Pair]'s, each valid row is decided and each
// invalid one undecided. It returns the counts of valid rows decided and of
// invalid rows undecided.
func tally(t *testing.T, schema *xsd.Schema, rows []documentRow) (decided, undecided int) {
	t.Helper()
	for _, row := range rows {
		_, err := codec.Decode[Pair](schema, strict.New(), []byte(row.doc))
		if got := codecOutcome(err); got != row.codec {
			t.Errorf("%q: codec.Decode[Pair]'s outcome is %q, the row says %q", row.doc, got, row.codec)
		}
		isDecided := checkEntry(t, schema, []byte(row.doc))
		switch {
		case row.codec == "" && isDecided:
			decided++
		case row.codec == "":
			t.Errorf("%q: DecodePair does not decide a document codec.Decode[Pair] decodes", row.doc)
		case !isDecided:
			undecided++
		}
	}
	return decided, undecided
}

// TestDecodePair holds DecodePair to codec.Decode[Pair] on strict's backend
// over orderRows and gateRows, distinct documents: orderRows' orderValid
// valid documents are each decided and its orderInvalid invalid ones each
// undecided, and so are gateRows' gateValid and gateInvalid.
func TestDecodePair(t *testing.T) {
	schema := parseSchema(t)
	rows := slices.Concat(orderRows, gateRows)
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
		{"order", orderRows, orderValid, orderInvalid},
		{"gates", gateRows, gateValid, gateInvalid},
	} {
		decided, undecided := tally(t, schema, set.rows)
		if decided != set.valid || undecided != set.invalid || len(set.rows) != set.valid+set.invalid {
			t.Errorf("%s: %d rows, %d valid decided and %d invalid undecided, want %d and %d", set.name, len(set.rows), decided, undecided, set.valid, set.invalid)
		}
		t.Logf("%s: %d valid rows decided of %d; %d invalid rows undecided of %d", set.name, decided, set.valid, undecided, set.invalid)
	}
}

// FuzzDecodePair runs checkEntry on fuzzed documents from orderRows' and
// gateRows'.
func FuzzDecodePair(f *testing.F) {
	for _, row := range slices.Concat(orderRows, gateRows) {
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

// TestLeafParity holds parsePair, the function strict's xs:string Emitter
// writes and every leaf of pair maps through, to strict's xs:string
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
		fast := outcome(parsePair([]byte(lexical)))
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
			t.Errorf("%q: parsePair answers %+v, Mapping.Parse %+v", lexical, fast, runtime)
		}
		if fast.err == "" {
			accepted++
			continue
		}
		rejected++
	}
	t.Logf("%d lexicals: %d accepted, %d rejected under cvc-datatype-valid, each alike", len(lexicals), accepted, rejected)
}

// allocsDocument is the document TestDecodeAllocs measures DecodePair and
// codec.Decode[Pair] on: k's value, two a children and two b children.
const allocsDocument = o + ` k="x"><a>1</a><a>2</a><b>3</b><b>4</b></pair>`

// entryAllocs is the testing.AllocsPerRun figure of DecodePair on
// allocsDocument.
const entryAllocs = 71

// TestDecodeAllocs pins DecodePair's allocations on allocsDocument at
// entryAllocs, below codec.Decode[Pair]'s on the same document, the schema
// and backend built and the data made outside the measurement.
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	data := []byte(allocsDocument)
	fast := testing.AllocsPerRun(1000, func() { _, _ = DecodePair(data) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Pair](schema, backend, data) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodePair: %v allocs/run, want %d, below codec.Decode[Pair]'s %v", fast, entryAllocs, runtime)
	}
	t.Logf("%s: DecodePair %v allocs/run, codec.Decode[Pair] %v", allocsDocument, fast, runtime)
}
