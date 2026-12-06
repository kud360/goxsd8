package readings

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/parser/xmltree"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's readings.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("readings.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// The start tags the rows open: o binds the default namespace to urn:readings,
// and xsi the prefixes xsi and xs as well.
const (
	o   = `<readings xmlns="urn:readings"`
	xsi = `<readings xmlns="urn:readings" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema"`
)

// documentRow is one document TestDecodeReadings compares DecodeReadings and
// codec.Decode on, and codec.Decode[Readings]'s outcome on it, as
// codecOutcome names it.
type documentRow struct {
	doc, codec string
}

// documentRows are the valid documents (codec ""), then one invalid document
// per leaf rule and position, then one per structural outcome
// codec.Decode[Readings] gives readings, each row holding codec's first
// violation rule, "xml-wf" for the ill-formed one and "decline" for the
// declined one. The valid ones hold the whiteSpace a collapse removes, in
// reading's content and in valid's value, and each of reading's bounds; the
// leaf rows charge reading's cvc-pattern-valid, cvc-maxInclusive-valid and
// cvc-minInclusive-valid and valid's cvc-datatype-valid, which codec reports
// under cvc-type and cvc-attribute.
var documentRows = []documentRow{
	{o + ` valid="true"><reading>12</reading><reading>-7</reading></readings>`, ""},
	{o + ` valid=" 1 "><reading> 12 </reading></readings>`, ""},
	{o + ` valid="&#10;false&#9;"><reading>+1</reading></readings>`, ""},
	{o + ` valid="0"><reading>&#9;-2147483648&#10;</reading><reading>2<!-- c -->1</reading></readings>`, ""},
	{o + `>` + "\n  <reading>2147483647</reading>\n  <reading><![CDATA[0]]></reading>\n</readings>", ""},
	{xsi + ` xsi:schemaLocation="urn:readings readings.xsd"><reading xsi:noNamespaceSchemaLocation="x">5</reading></readings>`, ""},
	{o + `><reading>1.0</reading></readings>`, "cvc-type"},
	{o + `><reading>2147483648</reading></readings>`, "cvc-type"},
	{o + `><reading>-2147483649</reading></readings>`, "cvc-type"},
	{o + `><reading> </reading></readings>`, "cvc-type"},
	{o + ` valid="yes"><reading>5</reading></readings>`, "cvc-attribute"},
	{o + `></readings>`, "cvc-complex-content"},
	{o + ` foo="1"><reading>5</reading></readings>`, "cvc-complex-type"},
	{o + `>t<reading>5</reading></readings>`, "cvc-complex-type"},
	{`<other xmlns="urn:readings"><reading>5</reading></other>`, "cvc-assess-elt"},
	{o + `><other/></readings>`, "cvc-complex-content"},
	{xsi + ` xsi:nil="true"/>`, "cvc-elt"},
	{xsi + `><reading xsi:nil="true"/></readings>`, "cvc-elt"},
	{o + `><reading><b/></reading></readings>`, "cvc-type"},
	{o + `><reading foo="1">5</reading></readings>`, "cvc-type"},
	{o + `><reading>5</reading>`, "xml-wf"},
	{xsi + `><reading xsi:type="xs:int">5</reading></readings>`, "decline"},
}

// validRows and invalidRows are documentRows' valid and invalid documents,
// the figures TestDecodeReadings quotes.
const validRows, invalidRows = 6, 16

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

// checkEntry fails unless DecodeReadings keeps on doc both arms of the entry
// contract package codegen's doc states under "The Emitter seam", and
// reports whether DecodeReadings decided doc.
func checkEntry(t testing.TB, schema *xsd.Schema, doc []byte) bool {
	t.Helper()
	got, err := DecodeReadings(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, Readings{}) {
			t.Errorf("%q: DecodeReadings = (%+v, %v), want the zero Readings and an error wrapping errors.ErrUnsupported", doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[Readings](schema, strict.New(), doc)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: DecodeReadings decides %+v, codec.Decode[Readings] gives (%+v, %v)", doc, got, want, cerr)
	}
	return true
}

// TestDecodeReadings holds DecodeReadings to codec.Decode[Readings] on strict's
// backend over documentRows, distinct documents: each of its validRows valid
// documents is decided and each of its invalidRows invalid ones undecided,
// codec.Decode[Readings]'s outcome on each being the row's.
func TestDecodeReadings(t *testing.T) {
	schema := parseSchema(t)
	docs := make([]string, len(documentRows))
	for i, row := range documentRows {
		docs[i] = row.doc
	}
	if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(documentRows) {
		t.Fatalf("%d distinct documents among %d rows", distinct, len(documentRows))
	}
	var decided, undecided int
	for _, row := range documentRows {
		_, err := codec.Decode[Readings](schema, strict.New(), []byte(row.doc))
		if got := codecOutcome(err); got != row.codec {
			t.Errorf("%q: codec.Decode[Readings]'s outcome is %q, the row says %q", row.doc, got, row.codec)
		}
		isDecided := checkEntry(t, schema, []byte(row.doc))
		switch {
		case row.codec == "" && isDecided:
			decided++
		case row.codec == "":
			t.Errorf("%q: DecodeReadings does not decide a document codec.Decode[Readings] decodes", row.doc)
		case !isDecided:
			undecided++
		}
	}
	if decided != validRows || undecided != invalidRows || len(documentRows) != validRows+invalidRows {
		t.Errorf("%d rows, %d valid decided and %d invalid undecided, want %d and %d", len(documentRows), decided, undecided, validRows, invalidRows)
	}
	t.Logf("%d valid rows decided of %d; %d invalid rows undecided of %d", decided, validRows, undecided, invalidRows)
}

// FuzzDecodeReadings runs checkEntry on fuzzed documents from documentRows'.
func FuzzDecodeReadings(f *testing.F) {
	for _, row := range documentRows {
		f.Add([]byte(row.doc))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		checkEntry(t, schema, doc)
	})
}

// outcome is one path's answer for a lexical: accepted with its value, or
// rejected under rule, which is empty for an error that is no rejection.
type outcome struct {
	accepted bool
	value    string
	rule     xsderr.Rule
}

// outcomeOf is the outcome of a value v and error err: its rejection's rule
// is the *xsderr.Error's Rule.
func outcomeOf[T any](v T, err error) outcome {
	if err == nil {
		return outcome{accepted: true, value: fmt.Sprint(v)}
	}
	var xe *xsderr.Error
	if !errors.As(err, &xe) {
		return outcome{}
	}
	return outcome{rule: xe.Rule}
}

// escaped is lexical with each character escaped, so that it is the
// character content, or the attribute value, of the element holding it.
func escaped(t testing.TB, lexical string) string {
	t.Helper()
	var b bytes.Buffer
	if err := xml.EscapeText(&b, []byte(lexical)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// runtimeOutcome is codec.Decode[Readings]'s outcome on doc: its rejection's
// rule is the inner rule of its one violation's chain, whose own rule is
// wrapper, read from the value field holds.
func runtimeOutcome(t testing.TB, schema *xsd.Schema, doc string, wrapper xsderr.Rule, field func(Readings) any) outcome {
	t.Helper()
	v, err := codec.Decode[Readings](schema, strict.New(), []byte(doc))
	if err == nil {
		return outcome{accepted: true, value: fmt.Sprint(field(*v))}
	}
	violations := codec.ViolationsOf(err)
	var inner *xsderr.Error
	if len(violations) != 1 || violations[0].Rule != wrapper || !errors.As(violations[0].Err, &inner) {
		return outcome{}
	}
	return outcome{rule: inner.Rule}
}

// leaf is one staged function of the fast file and the position codec reads
// its lexicals in.
type leaf struct {
	name string
	// fast is the staged function's outcome for lexical.
	fast func(lexical string) outcome
	// runtime is codec.Decode[Readings]'s outcome on the document holding
	// lexical in the leaf's position.
	runtime func(t testing.TB, schema *xsd.Schema, lexical string) outcome
	// seeds are the lexicals TestLeafParity compares the two on.
	seeds []string
}

// booleanSeeds are xs:boolean's lexicals, whiteSpace and case variants, and
// U+00A0, which whiteSpace does not normalise.
var booleanSeeds = []string{
	"true", "false", "1", "0", " true ", "\ttrue\n", "\r\nfalse\t", " 1 ",
	"TRUE", "True", "yes", "", " ", "t rue", "1 0", "2", "+1", "01", "\u00a0true",
}

// intSeeds are xs:int's bounds and each bound ±1, signs, whiteSpace, and
// lexicals xs:integer's pattern rejects.
var intSeeds = []string{
	"-2147483649", "-2147483648", "-2147483647", "2147483646", "2147483647", "2147483648",
	"0", "+5", "-0", "007", " 5 ", "\t-7\n",
	"", " ", "+", "-", "1.0", "1e2", "1 2", "x", "99999999999999999999", "\u00a05",
}

// leaves are the fast file's staged functions: decodeReadingsValid, which
// maps valid's value, and decodeReadingsReading, which maps reading's
// content.
var leaves = []leaf{
	{
		name: "decodeReadingsValid",
		fast: func(lexical string) outcome { return outcomeOf(decodeReadingsValid([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, o+` valid="`+escaped(t, lexical)+`"><reading>5</reading></readings>`, "cvc-attribute", func(v Readings) any { return *v.Valid })
		},
		seeds: booleanSeeds,
	},
	{
		name: "decodeReadingsReading",
		fast: func(lexical string) outcome { return outcomeOf(decodeReadingsReading([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, o+`><reading>`+escaped(t, lexical)+`</reading></readings>`, "cvc-type", func(v Readings) any { return v.Reading[0] })
		},
		seeds: intSeeds,
	},
}

// TestLeafParity holds each staged function to codec.Decode[Readings] on
// strict's backend over its seeds: each lexical one accepts the other
// accepts, mapped to the same value, and each one rejects the other rejects
// under the same rule, the staged function's own and the inner rule of
// codec's one violation.
func TestLeafParity(t *testing.T) {
	schema := parseSchema(t)
	for _, l := range leaves {
		var accepted, rejected int
		for _, lexical := range l.seeds {
			f, r := l.fast(lexical), l.runtime(t, schema, lexical)
			if f != r || !f.accepted && f.rule == "" {
				t.Errorf("%s %q: the staged function answers %+v, codec.Decode %+v", l.name, lexical, f, r)
			}
			if f.accepted {
				accepted++
				continue
			}
			rejected++
		}
		t.Logf("%s: %d seeds, %d accepted and %d rejected, each alike", l.name, len(l.seeds), accepted, rejected)
	}
}

// allocsDocument is the document TestDecodeAllocs measures DecodeReadings and
// codec.Decode[Readings] on: two reading children and valid's value.
const allocsDocument = o + ` valid="true"><reading>12</reading><reading>0</reading></readings>`

// The testing.AllocsPerRun figures TestDecodeAllocs pins on allocsDocument:
// entryAllocs is DecodeReadings'; readerAllocs is the Reader's alone, NewReader
// and Token to io.EOF; dataAllocs is the Data read of every CharData Token
// gave; contentAllocs is the content buffer DecodeReadings appends
// reading's character data into and decodeReadingsReading maps; and
// conversionAllocs is decodeReadingsValid given []byte(valid's value) beyond it
// given that slice made outside the measurement.
const entryAllocs, readerAllocs, dataAllocs, contentAllocs, conversionAllocs = 61, 57, 0, 1, 1

// TestDecodeAllocs pins DecodeReadings' allocations on allocsDocument at
// entryAllocs, below codec.Decode[Readings]'s on the same document, the
// schema and backend built and the data made outside the measurement, and the
// shares of that figure readerAllocs, dataAllocs, contentAllocs and
// conversionAllocs state.
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	data := []byte(allocsDocument)
	fast := testing.AllocsPerRun(1000, func() { _, _ = DecodeReadings(data) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Readings](schema, backend, data) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeReadings: %v allocs/run, want %d, below codec.Decode[Readings]'s %v", fast, entryAllocs, runtime)
	}
	var chars []*xmltree.CharData
	var valid string
	reader := testing.AllocsPerRun(1000, func() {
		chars = chars[:0]
		r := xmltree.NewReader("", bytes.NewReader(data))
		for {
			n, err := r.Token()
			if err != nil {
				if !errors.Is(err, io.EOF) {
					t.Fatal(err)
				}
				return
			}
			switch n := n.(type) {
			case *xmltree.CharData:
				chars = append(chars, n)
			case *xmltree.StartElement:
				for _, a := range n.Attributes() {
					valid = a.Value()
				}
			}
		}
	})
	reads := testing.AllocsPerRun(1000, func() {
		for _, c := range chars {
			_ = c.Data()
		}
	})
	content := testing.AllocsPerRun(1000, func() {
		var content []byte
		for _, c := range chars {
			content = append(content[:0], c.Data()...)
			_, _ = decodeReadingsReading(content)
		}
	})
	value := []byte(valid)
	converted := testing.AllocsPerRun(1000, func() { _, _ = decodeReadingsValid([]byte(valid)) })
	unconverted := testing.AllocsPerRun(1000, func() { _, _ = decodeReadingsValid(value) })
	for _, s := range []struct {
		name      string
		got, want float64
	}{
		{"reader", reader, readerAllocs},
		{"Data", reads, dataAllocs},
		{"content", content, contentAllocs},
		{"conversion", converted - unconverted, conversionAllocs},
	} {
		if s.got != s.want {
			t.Errorf("%s: %v allocs/run, want %v", s.name, s.got, s.want)
		}
	}
	t.Logf("%s: DecodeReadings %v allocs/run, codec.Decode[Readings] %v; of DecodeReadings', the Reader %v, Data %v, content %v, []byte(valid's value) %v", allocsDocument, fast, runtime, reader, reads, content, converted-unconverted)
}
