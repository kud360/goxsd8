package sequences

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

// parseSchema parses this package's sequences.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("sequences.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// contentRow is one content TestDecode compares an entry and codec.Decode
// on, inside a document element of the entry's declaration, and
// codec.Decode's outcome on that document, as codecOutcome names it: "" for
// a valid one, and otherwise the rule of codec's first violation.
type contentRow struct {
	content, codec string
}

// document is the document whose element, local in urn:sequences, holds
// content.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:sequences">` + content + `</` + local + `>`)
}

// optFirstRows are optFirst's contents, a? b+.
var optFirstRows = []contentRow{
	// a skipped: an index rule that skips no particle leaves it undecided.
	{`<b/>`, ""},
	{`<a/><b/>`, ""},
	{`<a>x</a><b>y</b><b>z</b>`, ""},
	{"\n  <a>x</a>\n  <b>y</b>\n", ""},
	{``, "cvc-complex-content"},
	{`<a/>`, "cvc-complex-content"},
	{`<a/><a/><b/>`, "cvc-complex-content"},
	{`<b/><a/>`, "cvc-complex-content"},
	{`<a/><b/><a/>`, "cvc-complex-content"},
	{`<a/><c/><b/>`, "cvc-complex-content"},
	{`<a/>t<b/>`, "cvc-complex-type"},
}

// oneFirstRows are oneFirst's contents, a{1,1} b+.
var oneFirstRows = []contentRow{
	{`<a/><b/>`, ""},
	{`<a>x</a><b/><b>y</b>`, ""},
	// a twice: letting a particle whose {max occurs} is 1 match a second
	// child decides it.
	{`<a/><a/><b/>`, "cvc-complex-content"},
	// a absent: skipping a particle whose {min occurs} is 1 decides it.
	{`<b/>`, "cvc-complex-content"},
	{`<a/>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
	{`<b/><a/>`, "cvc-complex-content"},
}

// anyFirstRows are anyFirst's contents, a* b+.
var anyFirstRows = []contentRow{
	{`<b/>`, ""},
	{`<a/><b/>`, ""},
	{`<a>w</a><a>x</a><b>y</b><b>z</b>`, ""},
	{``, "cvc-complex-content"},
	{`<a/>`, "cvc-complex-content"},
	{`<a/><b/><a/>`, "cvc-complex-content"},
}

// optLastRows are optLast's contents, a+ b?.
var optLastRows = []contentRow{
	// b absent: deciding only where the last child matched the last particle
	// leaves it undecided.
	{`<a/>`, ""},
	{`<a/><a/>`, ""},
	{`<a/><b/>`, ""},
	{`<a>x</a><a>y</a><b>z</b>`, ""},
	{`<a/><b/><b/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
	{`<a/><b/><a/>`, "cvc-complex-content"},
}

// oneLastRows are oneLast's contents, a+ b{1,1}.
var oneLastRows = []contentRow{
	{`<a/><b/>`, ""},
	{`<a>x</a><a>y</a><b>z</b>`, ""},
	{`<a/>`, "cvc-complex-content"},
	{`<a/><b/><b/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
}

// anyLastRows are anyLast's contents, a+ b*.
var anyLastRows = []contentRow{
	{`<a/>`, ""},
	{`<a/><b/><b/>`, ""},
	{`<a>x</a><a>y</a><b>z</b>`, ""},
	{``, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{`<a/><b/><a/>`, "cvc-complex-content"},
}

// allOptRows are allOpt's contents, a? b*, every particle optional.
var allOptRows = []contentRow{
	{``, ""},
	{"\n", ""},
	{`<a/>`, ""},
	{`<b/>`, ""},
	{`<a>x</a><b>y</b><b>z</b>`, ""},
	{`<a/><a/>`, "cvc-complex-content"},
	{`<b/><a/>`, "cvc-complex-content"},
}

// twoOptRows are twoOpt's contents, a? b? c+.
var twoOptRows = []contentRow{
	// a and b skipped: bounding the particles a child may skip to one leaves
	// it undecided, as no two-particle row does.
	{`<c/>`, ""},
	{`<a/><c/>`, ""},
	{`<b/><c/>`, ""},
	{`<a>w</a><b>x</b><c>y</c><c>z</c>`, ""},
	{``, "cvc-complex-content"},
	{`<a/><b/>`, "cvc-complex-content"},
	{`<b/><a/><c/>`, "cvc-complex-content"},
	{`<a/><a/><c/>`, "cvc-complex-content"},
	{`<c/><b/>`, "cvc-complex-content"},
}

// skipMidRows are skipMid's contents, a{1,1} b? c+.
var skipMidRows = []contentRow{
	{`<a/><c/>`, ""},
	{`<a/><b/><c/>`, ""},
	{`<a>x</a><c>y</c><c>z</c>`, ""},
	{`<c/>`, "cvc-complex-content"},
	{`<b/><c/>`, "cvc-complex-content"},
	{`<a/><b/>`, "cvc-complex-content"},
	{`<a/><b/><b/><c/>`, "cvc-complex-content"},
}

// repRows are rep's contents, (v){1,unbounded}, held as []RepSequence.
var repRows = []contentRow{
	// Three occurrences, three items in document order: merging the
	// occurrences into one item decides it unequal.
	{`<v/><v/><v/>`, ""},
	{`<v>x</v>`, ""},
	{`<v>x</v><v>y</v>`, ""},
	{``, "cvc-complex-content"},
	{`<w/>`, "cvc-complex-content"},
	{`<v/>t`, "cvc-complex-type"},
}

// repAnyRows are repAny's contents, (v){0,unbounded}, held as
// []RepAnySequence.
var repAnyRows = []contentRow{
	// No occurrence: a nil slice, as codec.Decode's.
	{``, ""},
	{"\n", ""},
	{`<v>x</v><v>y</v>`, ""},
	{`<v/><w/>`, "cvc-complex-content"},
}

// opt2Rows are opt2's contents, (a b){0,1}, held as *Opt2Sequence.
var opt2Rows = []contentRow{
	{``, ""},
	{`<a>x</a><b>y</b>`, ""},
	{`<a/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{`<a/><b/><a/>`, "cvc-complex-content"},
	{`<a/><b/><a/><b/>`, "cvc-complex-content"},
}

// rep2Rows are rep2's contents, (a b){1,unbounded}, held as []Rep2Sequence.
var rep2Rows = []contentRow{
	{`<a/><b/>`, ""},
	{`<a>w</a><b>x</b><a>y</a><b>z</b>`, ""},
	{`<a/><a/>`, "cvc-complex-content"},
	// A partial last occurrence: accepting it decides it.
	{`<a/><b/><a/>`, "cvc-complex-content"},
	{`<a/><b/><b/>`, "cvc-complex-content"},
	{`<b/><a/>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
}

// rep3Rows are rep3's contents, (a? b c?){1,unbounded}, held as
// []Rep3Sequence, an occurrence opened by a or by b.
var rep3Rows = []contentRow{
	{`<b/>`, ""},
	{`<b>x</b><b>y</b>`, ""},
	{`<b/><c/><b/>`, ""},
	{`<b/><a/><b/>`, ""},
	{`<a>w</a><b>x</b><c>y</c><a>z</a><b>u</b>`, ""},
	{`<c/>`, "cvc-complex-content"},
	{`<a/>`, "cvc-complex-content"},
	{`<b/><a/>`, "cvc-complex-content"},
	{`<b/><c/><c/>`, "cvc-complex-content"},
	{`<a/><a/><b/>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
}

// rawsRows are raws' contents, (p? r){0,unbounded}, p of the nested type pt
// and r of xs:anyType itself, held as []RawsSequence, an occurrence opened by
// p or by r.
var rawsRows = []contentRow{
	{``, ""},
	{`<r/>`, ""},
	{`<p><x>1</x></p><r>t</r><r><q/></r>`, ""},
	{`<r/><p><x/></p><r/>`, ""},
	{`<p><x/></p>`, "cvc-complex-content"},
	{`<r/><p><x/></p>`, "cvc-complex-content"},
	{`<p><x/></p><p><x/></p><r/>`, "cvc-complex-content"},
}

// optEmptyRows are optEmpty's contents, (a? b?){0,1}, emptiable and so
// spliced, as a sequence occurring exactly once.
var optEmptyRows = []contentRow{
	{``, ""},
	{`<a/>`, ""},
	{`<b/>`, ""},
	{`<a>x</a><b>y</b>`, ""},
	{`<b/><a/>`, "cvc-complex-content"},
	{`<a/><b/><a/>`, "cvc-complex-content"},
}

// nestRepRows are nestRep's contents, h of hrep, whose content (v){1,unbounded}
// Hrep holds as []HrepSequence.
var nestRepRows = []contentRow{
	// Two occurrences, two items in document order: merging the occurrences
	// into one item decides it unequal.
	{`<h><v>x</v><v>y</v></h>`, ""},
	{`<h><v/></h>`, ""},
	// h present and empty: deciding a {min occurs} 1 sequence with no
	// occurrence decides it.
	{`<h/>`, "cvc-complex-content"},
	{`<h><w/></h>`, "cvc-complex-content"},
	{`<h><v/>t</h>`, "cvc-complex-type"},
	{``, "cvc-complex-content"},
}

// nestOptRows are nestOpt's contents, h of hopt, whose content (a b){0,1} Hopt
// holds as *HoptSequence.
var nestOptRows = []contentRow{
	// h present with no child: a nil pointer, as codec.Decode's.
	{`<h/>`, ""},
	{`<h><a>x</a><b>y</b></h>`, ""},
	{`<h><a/></h>`, "cvc-complex-content"},
	{`<h><a/><b/><a/><b/></h>`, "cvc-complex-content"},
}

// nestAnyRows are nestAny's contents, h of hany, whose content (v){0,unbounded}
// Hany holds as []HanySequence.
var nestAnyRows = []contentRow{
	// h present with no child: a nil slice, as codec.Decode's.
	{`<h/>`, ""},
	{`<h><v>x</v><v>y</v></h>`, ""},
	{`<h><v/><w/></h>`, "cvc-complex-content"},
}

// nestRep2Rows are nestRep2's contents, h+ of hrep2, whose content
// (a b){1,unbounded} Hrep2 holds as []Hrep2Sequence beside its attribute use.
var nestRep2Rows = []contentRow{
	{`<h><a/><b/></h>`, ""},
	// Two occurrences of two particles: merging them into one item decides
	// it unequal.
	{`<h n="k"><a>w</a><b>x</b><a>y</a><b>z</b></h>`, ""},
	// Two h, each its own occurrences: one h's occurrence carried into the
	// next decides it unequal.
	{`<h><a>w</a><b>x</b></h><h><a>y</a><b>z</b><a>u</a><b>t</b></h>`, ""},
	// A partial last occurrence: accepting it decides it.
	{`<h><a/><b/><a/></h>`, "cvc-complex-content"},
	{`<h><a/><b/><b/></h>`, "cvc-complex-content"},
	{`<h><b/><a/></h>`, "cvc-complex-content"},
	{`<h/>`, "cvc-complex-content"},
}

// nestRawRows are nestRaw's contents, h of hraw, whose content
// (r){1,unbounded}, r of xs:anyType itself, Hraw holds as []HrawSequence.
var nestRawRows = []contentRow{
	{`<h><r>t</r><r><q/></r></h>`, ""},
	{`<h><r/></h>`, ""},
	{`<h/>`, "cvc-complex-content"},
}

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

// entry is one declaration's entry under test: the local name of its
// document element, its rows, and check, which runs checkEntry on doc and
// names codec.Decode's outcome on it.
type entry struct {
	local string
	rows  []contentRow
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow) entry {
	return entry{local, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc)
		return checkEntry(t, schema, decode, doc), codecOutcome(err)
	}}
}

// entries are the twenty-one entries, in sequences.xsd's order.
var entries = []entry{
	entryOf("optFirst", DecodeOptFirst, optFirstRows),
	entryOf("oneFirst", DecodeOneFirst, oneFirstRows),
	entryOf("anyFirst", DecodeAnyFirst, anyFirstRows),
	entryOf("optLast", DecodeOptLast, optLastRows),
	entryOf("oneLast", DecodeOneLast, oneLastRows),
	entryOf("anyLast", DecodeAnyLast, anyLastRows),
	entryOf("allOpt", DecodeAllOpt, allOptRows),
	entryOf("twoOpt", DecodeTwoOpt, twoOptRows),
	entryOf("skipMid", DecodeSkipMid, skipMidRows),
	entryOf("rep", DecodeRep, repRows),
	entryOf("repAny", DecodeRepAny, repAnyRows),
	entryOf("opt2", DecodeOpt2, opt2Rows),
	entryOf("rep2", DecodeRep2, rep2Rows),
	entryOf("rep3", DecodeRep3, rep3Rows),
	entryOf("raws", DecodeRaws, rawsRows),
	entryOf("optEmpty", DecodeOptEmpty, optEmptyRows),
	entryOf("nestRep", DecodeNestRep, nestRepRows),
	entryOf("nestOpt", DecodeNestOpt, nestOptRows),
	entryOf("nestAny", DecodeNestAny, nestAnyRows),
	entryOf("nestRep2", DecodeNestRep2, nestRep2Rows),
	entryOf("nestRaw", DecodeNestRaw, nestRawRows),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows, no content repeated among them: each row's codec outcome is
// codec.Decode's, each valid document is decided to codec.Decode's value and
// each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		contents := make([]string, len(e.rows))
		for i, row := range e.rows {
			contents[i] = row.content
		}
		if distinct := len(slices.Compact(slices.Sorted(slices.Values(contents)))); distinct != len(contents) {
			t.Errorf("%s: %d distinct contents among %d rows", e.local, distinct, len(contents))
		}
		var valid, invalid int
		for _, row := range e.rows {
			doc := document(e.local, row.content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			switch {
			case row.codec == "" && !decided:
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			case row.codec == "":
				valid++
			default:
				invalid++
			}
		}
		t.Logf("%s: %d valid rows decided; %d invalid rows undecided", e.local, valid, invalid)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which
// checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, row.content))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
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

// TestDecodeAllocs pins two entries' allocations on one document of their
// declaration at the figure its row holds, below codec.Decode's on the same
// document: optFirst, whose b follows a skipped a, and twoOpt, whose c
// follows two.
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	for _, tc := range []struct {
		name   string
		doc    []byte
		allocs func(*xsd.Schema, []byte) (float64, float64)
		want   float64
	}{
		{"optFirst", document("optFirst", `<b>x</b><b>y</b>`), func(s *xsd.Schema, d []byte) (float64, float64) { return allocsOf(s, DecodeOptFirst, d) }, 50},
		{"twoOpt", document("twoOpt", `<c>x</c>`), func(s *xsd.Schema, d []byte) (float64, float64) { return allocsOf(s, DecodeTwoOpt, d) }, 42},
	} {
		fast, runtime := tc.allocs(schema, tc.doc)
		if fast != tc.want || fast >= runtime {
			t.Errorf("%s: %v allocs/run, want %v, below codec.Decode's %v", tc.name, fast, tc.want, runtime)
		}
		t.Logf("%s: %s: entry %v allocs/run, codec.Decode %v", tc.name, tc.doc, fast, runtime)
	}
}
