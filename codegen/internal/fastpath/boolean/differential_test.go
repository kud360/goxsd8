package boolean

import (
	"bytes"
	"encoding/xml"
	"errors"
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
