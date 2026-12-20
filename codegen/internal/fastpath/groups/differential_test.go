package groups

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

// parseSchema parses this package's groups.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("groups.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:groups, holds
// content.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:groups">` + content + `</` + local + `>`)
}

// splicedRows are spliced's contents, sequence(sequence(a, b), c), whose
// fields are those of sequence(a, b, c).
var splicedRows = []contentRow{
	{`<a>x</a><b>1</b><c>y</c>`, ""},
	{"\n <a/>\n <b>2</b>\n <c/>\n", ""},
	{`<a/><b>1</b>`, "cvc-complex-content"},
	{`<a/><c/>`, "cvc-complex-content"},
	{`<b>1</b><a/><c/>`, "cvc-complex-content"},
	{`<a/><b>1</b><c/><c/>`, "cvc-complex-content"},
	{`<a/><b>x</b><c/>`, "cvc-type"},
	{``, "cvc-complex-content"},
}

// deepRows are deep's contents, sequence(a?, sequence(sequence(b+), c?)).
var deepRows = []contentRow{
	{`<b/>`, ""},
	{`<a>x</a><b>y</b><b>z</b><c>w</c>`, ""},
	{`<b/><c/>`, ""},
	{`<a/>`, "cvc-complex-content"},
	{`<a/><c/>`, "cvc-complex-content"},
	{`<b/><c/><b/>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
}

// optSpliceRows are optSplice's contents, sequence(a, sequence?(b?, c?)),
// the nested sequence emptiable and so spliced: its absence and its empty
// match are the one value of nil B and C.
var optSpliceRows = []contentRow{
	{`<a/>`, ""},
	{`<a>x</a><b>y</b>`, ""},
	{`<a/><c/>`, ""},
	{`<a/><b/><c/>`, ""},
	{`<a/><c/><b/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{`<a/><b/><b/>`, "cvc-complex-content"},
}

// heldRows are held's contents, sequence?(a, sequence(b)), held as
// *HeldSequence, which holds A and B.
var heldRows = []contentRow{
	{``, ""},
	{`<a>x</a><b>y</b>`, ""},
	{`<a/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{`<a/><b/><a/><b/>`, "cvc-complex-content"},
}

// outerRows are outer's contents, sequence(n), n of the named type NT,
// sequence(y, sequence(z?)).
var outerRows = []contentRow{
	{`<n><y>x</y></n>`, ""},
	{`<n><y>x</y><z>1</z></n>`, ""},
	{`<n><z>1</z></n>`, "cvc-complex-content"},
	{`<n><y/><z>1</z><z>2</z></n>`, "cvc-complex-content"},
	{`<n/>`, "cvc-complex-content"},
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
// seam", codec.Decode called with options, the WithBranches option of each
// sealed interface T holds, and reports whether decode decided doc.
func checkEntry[T any](t testing.TB, schema *xsd.Schema, decode func([]byte) (T, error), options []codec.Option, doc []byte) bool {
	t.Helper()
	got, err := decode(doc)
	if err != nil {
		var zero T
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
			t.Errorf("%q: the entry of %T answers (%+v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[T](schema, strict.New(), doc, options...)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: the entry of %T decides %#v, codec.Decode gives (%#v, %v)", doc, got, got, want, cerr)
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

// entryOf is the entry of decode, the Decode function of T, whose sealed
// interfaces' branches the options give.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, options ...codec.Option) entry {
	return entry{local, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// entries are the entries, in groups.xsd's order.
var entries = []entry{
	entryOf("spliced", DecodeSpliced, splicedRows),
	entryOf("deep", DecodeDeep, deepRows),
	entryOf("optSplice", DecodeOptSplice, optSpliceRows),
	entryOf("held", DecodeHeld, heldRows),
	entryOf("outer", DecodeOuter, outerRows),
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
		for _, row := range e.rows {
			doc := document(e.local, row.content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if row.codec == "" && !decided {
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			}
		}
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
