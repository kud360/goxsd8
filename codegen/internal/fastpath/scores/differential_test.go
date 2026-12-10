package scores

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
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

// parseSchema parses this package's scores.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("scores.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// o opens a start tag binding the default namespace to urn:scores.
const o = `<scores xmlns="urn:scores"`

// documentRow is one document TestDecodeScores compares DecodeScores and
// codec.Decode on, and codec.Decode[Scores]'s outcome on it, as codecOutcome
// names it.
type documentRow struct {
	doc, codec string
}

// documentRows are the valid documents (codec ""), then one invalid document
// per bound and position, then the structural outcomes the narrower leaves
// do not change. The valid ones hold each of score's inclusive bounds and,
// for cap, the values one unit inside its exclusive bounds, each a member of
// its enumeration; the invalid ones each of score's bounds ±1, charged
// cvc-minInclusive-valid or cvc-maxInclusive-valid, each of cap's bounds' own
// values, charged cvc-minExclusive-valid or cvc-maxExclusive-valid, cap's 2,
// inside its bounds and charged cvc-enumeration-valid, and a value past each
// Go type, which codec reports under cvc-type and cvc-attribute.
var documentRows = []documentRow{
	{o + ` cap="1"><score>-5</score><score>100</score></scores>`, ""},
	{o + ` cap=" 10 "><score> 0 </score></scores>`, ""},
	{o + `><score>+7</score></scores>`, ""},
	{o + `><score>-6</score></scores>`, "cvc-type"},
	{o + `><score>101</score></scores>`, "cvc-type"},
	{o + `><score>32768</score></scores>`, "cvc-type"},
	{o + ` cap="0"><score>1</score></scores>`, "cvc-attribute"},
	{o + ` cap="11"><score>1</score></scores>`, "cvc-attribute"},
	{o + ` cap="2"><score>1</score></scores>`, "cvc-attribute"},
	{o + ` cap="256"><score>1</score></scores>`, "cvc-attribute"},
	{o + `></scores>`, "cvc-complex-content"},
}

// validRows and invalidRows are documentRows' valid and invalid documents,
// the figures TestDecodeScores quotes.
const validRows, invalidRows = 3, 8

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

// checkEntry fails unless DecodeScores keeps on doc both arms of the entry
// contract package codegen's doc states under "The Emitter seam", and reports
// whether DecodeScores decided doc.
func checkEntry(t testing.TB, schema *xsd.Schema, doc []byte) bool {
	t.Helper()
	got, err := DecodeScores(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, Scores{}) {
			t.Errorf("%q: DecodeScores = (%+v, %v), want the zero Scores and an error wrapping errors.ErrUnsupported", doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[Scores](schema, strict.New(), doc)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: DecodeScores decides %+v, codec.Decode[Scores] gives (%+v, %v)", doc, got, want, cerr)
	}
	return true
}

// TestDecodeScores holds DecodeScores to codec.Decode[Scores] on strict's
// backend over documentRows, distinct documents: each of its validRows valid
// documents is decided and each of its invalidRows invalid ones undecided,
// codec.Decode[Scores]'s outcome on each being the row's.
func TestDecodeScores(t *testing.T) {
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
		_, err := codec.Decode[Scores](schema, strict.New(), []byte(row.doc))
		if got := codecOutcome(err); got != row.codec {
			t.Errorf("%q: codec.Decode[Scores]'s outcome is %q, the row says %q", row.doc, got, row.codec)
		}
		isDecided := checkEntry(t, schema, []byte(row.doc))
		switch {
		case row.codec == "" && isDecided:
			decided++
		case row.codec == "":
			t.Errorf("%q: DecodeScores does not decide a document codec.Decode[Scores] decodes", row.doc)
		case !isDecided:
			undecided++
		}
	}
	if decided != validRows || undecided != invalidRows || len(documentRows) != validRows+invalidRows {
		t.Errorf("%d rows, %d valid decided and %d invalid undecided, want %d and %d", len(documentRows), decided, undecided, validRows, invalidRows)
	}
	t.Logf("%d valid rows decided of %d; %d invalid rows undecided of %d", decided, validRows, undecided, invalidRows)
}

// FuzzDecodeScores runs checkEntry on fuzzed documents from documentRows'.
func FuzzDecodeScores(f *testing.F) {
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

// runtimeOutcome is codec.Decode[Scores]'s outcome on doc: its rejection's
// rule is the inner rule of its one violation's chain, whose own rule is
// wrapper, read from the value field holds.
func runtimeOutcome(t testing.TB, schema *xsd.Schema, doc string, wrapper xsderr.Rule, field func(Scores) any) outcome {
	t.Helper()
	v, err := codec.Decode[Scores](schema, strict.New(), []byte(doc))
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
	// runtime is codec.Decode[Scores]'s outcome on the document holding
	// lexical in the leaf's position.
	runtime func(t testing.TB, schema *xsd.Schema, lexical string) outcome
	// seeds are the lexicals TestLeafParity compares the two on.
	seeds []string
}

// seeds are each leaf's bounds and each bound ±1, the Go range's bounds and
// each ±1, signs, whiteSpace, and lexicals xs:integer's pattern rejects.
var seeds = []string{
	"-6", "-5", "-4", "99", "100", "101", "0", "1", "2", "9", "10", "11", "12",
	"-32769", "-32768", "32767", "32768", "-1", "255", "256",
	"+5", "-0", "007", " 5 ", "", "+", "1.0", "x",
}

// leaves are the fast file's staged functions: decodeScoresScore, which maps
// score's content, and decodeScoresCap, which maps cap's value.
var leaves = []leaf{
	{
		name: "decodeScoresScore",
		fast: func(lexical string) outcome { return outcomeOf(decodeScoresScore([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, o+`><score>`+escaped(t, lexical)+`</score></scores>`, "cvc-type", func(v Scores) any { return v.Score[0] })
		},
		seeds: seeds,
	},
	{
		name: "decodeScoresCap",
		fast: func(lexical string) outcome { return outcomeOf(decodeScoresCap([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, o+` cap="`+escaped(t, lexical)+`"><score>1</score></scores>`, "cvc-attribute", func(v Scores) any { return *v.Cap })
		},
		seeds: seeds,
	},
}

// TestLeafParity holds each staged function to codec.Decode[Scores] on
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

// scoresName is the expanded name of scores.xsd's element scores, the name
// codec.Append writes a Scores under.
var scoresName = xsd.QName{Space: "urn:scores", Local: "scores"}

// prefix is what each dst checkAppend passes holds, with spare capacity
// after it.
const prefix = "PRE"

// capOf returns a pointer to n, a Scores' Cap.
func capOf(n uint8) *uint8 { return &n }

// valueRow is one Scores TestAppendScores compares AppendScores and
// codec.Append on, and whether codec.Append writes it.
type valueRow struct {
	v       Scores
	written bool
}

// valueRows are, in score's position, each inclusive bound of the leaf's
// restriction, which is narrower than its Go type, each written, and each
// bound ±1 within the Go type and the Go type's bounds outside the
// restriction, each unwritten; then, in cap's position, the value one unit
// inside each exclusive bound of its restriction, each a member of its
// enumeration and written, each bound's own value, its Go type's upper bound
// and 2, inside its bounds and a member of none, each unwritten; each beside an
// in-range value in the other position; then a nil Score and an empty one,
// each unwritten.
var valueRows = []valueRow{
	{Scores{Score: []int16{-5}}, true},
	{Scores{Score: []int16{100, -5, 0}}, true},
	{Scores{Score: []int16{-6}}, false},
	{Scores{Score: []int16{101}}, false},
	{Scores{Score: []int16{0, 101}}, false},
	{Scores{Score: []int16{-32768}}, false},
	{Scores{Score: []int16{32767}}, false},
	{Scores{Score: []int16{1}, Cap: capOf(1)}, true},
	{Scores{Score: []int16{1}, Cap: capOf(10)}, true},
	// cap's minExclusive's and maxExclusive's own values: AppendScores
	// writes each where its bound test compares inclusively.
	{Scores{Score: []int16{1}, Cap: capOf(0)}, false},
	{Scores{Score: []int16{1}, Cap: capOf(11)}, false},
	{Scores{Score: []int16{1}, Cap: capOf(255)}, false},
	// cap's 2, which its bound tests admit: AppendScores writes it where
	// appendable leaves cap's enumeration untested.
	{Scores{Score: []int16{1}, Cap: capOf(2)}, false},
	{Scores{}, false},
	{Scores{Score: []int16{}, Cap: capOf(5)}, false},
}

// valueWritten and valueUnwritten are valueRows' written and unwritten
// values, the figures TestAppendScores quotes.
const valueWritten, valueUnwritten = 4, 11

// checkAppend fails unless AppendScores keeps on v both arms of the entry
// contract package codegen's doc states under "The Emitter seam", a dst
// holding prefix passed, and reports whether AppendScores wrote v.
func checkAppend(t testing.TB, schema *xsd.Schema, v Scores) bool {
	t.Helper()
	dst := append(make([]byte, 0, 64), prefix...)
	got, err := AppendScores(dst, v)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || string(got) != prefix {
			t.Errorf("%+v: AppendScores = (%q, %v), want dst unextended and an error wrapping errors.ErrUnsupported", v, got, err)
		}
		return false
	}
	want, cerr := codec.Append(nil, schema, strict.New(), scoresName, v)
	if cerr != nil || string(got) != prefix+string(want) {
		t.Errorf("%+v: AppendScores gives %q, a dst holding %q passed; codec.Append gives (%q, %v)", v, got, prefix, want, cerr)
	}
	return true
}

// TestAppendScores holds AppendScores to codec.Append on strict's backend
// over valueRows: each row's written is codec.Append's verdict, and its
// valueWritten written values are each written and its valueUnwritten others
// each unwritten.
func TestAppendScores(t *testing.T) {
	schema := parseSchema(t)
	var written, unwritten int
	for _, row := range valueRows {
		if _, err := codec.Append(nil, schema, strict.New(), scoresName, row.v); (err == nil) != row.written {
			t.Errorf("%+v: codec.Append's error is %v, the row says written %v", row.v, err, row.written)
		}
		isWritten := checkAppend(t, schema, row.v)
		switch {
		case row.written && isWritten:
			written++
		case row.written:
			t.Errorf("%+v: AppendScores does not write a value codec.Append writes", row.v)
		case !isWritten:
			unwritten++
		}
	}
	if written != valueWritten || unwritten != valueUnwritten || len(valueRows) != valueWritten+valueUnwritten {
		t.Errorf("%d rows, %d written values written and %d unwritten ones unwritten, want %d and %d", len(valueRows), written, unwritten, valueWritten, valueUnwritten)
	}
	t.Logf("%d written values written of %d; %d unwritten values unwritten of %d", written, valueWritten, unwritten, valueUnwritten)
}

// FuzzAppendScores runs checkAppend on fuzzed Scores: Score holds the first
// n of a and b, n modulo 3, nil for 0, and Cap is c where hasCap holds and
// nil otherwise.
func FuzzAppendScores(f *testing.F) {
	f.Add(uint8(1), int16(-5), int16(0), false, uint8(0))
	f.Add(uint8(2), int16(100), int16(101), true, uint8(10))
	f.Add(uint8(1), int16(0), int16(0), true, uint8(11))
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, n uint8, a, b int16, hasCap bool, c uint8) {
		var v Scores
		if n%3 > 0 {
			v.Score = []int16{a, b}[:n%3]
		}
		if hasCap {
			v.Cap = &c
		}
		checkAppend(t, schema, v)
	})
}

// appendAllocs is the testing.AllocsPerRun figure of AppendScores on the
// Scores holding the scores 12 and 0 and cap 5, into a dst of capacity 4096.
const appendAllocs = 0

// TestAppendAllocs pins AppendScores' allocations on the Scores holding the
// scores 12 and 0 and cap 5, into a dst of capacity 4096, at appendAllocs,
// below codec.Append's on the same value and dst, the value and dst made and
// the schema and backend built outside the measurement.
func TestAppendAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	v := Scores{Score: []int16{12, 0}, Cap: capOf(5)}
	dst := make([]byte, 0, 4096)
	fast := testing.AllocsPerRun(1000, func() { _, _ = AppendScores(dst, v) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Append(dst, schema, backend, scoresName, v) })
	if fast != appendAllocs || fast >= runtime {
		t.Errorf("AppendScores: %v allocs/run, want %d, below codec.Append's %v", fast, appendAllocs, runtime)
	}
	t.Logf("Scores{12, 0; 5}: AppendScores %v allocs/run, codec.Append %v", fast, runtime)
}

// entryAllocs is the testing.AllocsPerRun figure of DecodeScores on
// allocsDocument.
const entryAllocs = 60

// allocsDocument is the document TestDecodeAllocs measures DecodeScores and
// codec.Decode[Scores] on: the scores 12 and 0 and cap 5, inside cap's
// exclusive bounds.
const allocsDocument = o + ` cap="5"><score>12</score><score>0</score></scores>`

// TestDecodeAllocs pins DecodeScores' allocations on allocsDocument at
// entryAllocs, below codec.Decode[Scores]'s on the same document, the schema
// and backend built outside the measurement.
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	data := []byte(allocsDocument)
	fast := testing.AllocsPerRun(1000, func() { _, _ = DecodeScores(data) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Scores](schema, backend, data) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeScores: %v allocs/run, want %d, below codec.Decode[Scores]'s %v", fast, entryAllocs, runtime)
	}
	t.Logf("%s: DecodeScores %v allocs/run, codec.Decode[Scores] %v", allocsDocument, fast, runtime)
}
