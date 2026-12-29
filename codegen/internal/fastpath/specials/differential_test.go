package specials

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

// parseSchema parses this package's specials.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("specials.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// spaced is a lexical holding white space at each end and within, a TAB, LF
// and CR among it, each written by a character reference, which neither XML
// attribute-value normalization nor line-end handling touches. Each row of
// it but wrap's and tagged's, whose values are held raw, never mapped, fails
// under a specialFunction that collapses the lexical (key-nv, Structures
// §3.1.4, preserves an xs:anySimpleType item's), other's by its child z, its
// any and atom held raw too.
const spaced = "  a &#9;&#10;&#13; b  "

// documentRow is one document TestDecode compares an entry and codec.Decode
// on, by the attributes its document element carries and the content it
// holds, and codec.Decode's outcome on it, as codecOutcome names it: "" for a
// valid one, and otherwise the rule of codec's first violation.
type documentRow struct {
	attributes, content, codec string
}

// document is the document whose element, local in urn:specials, carries
// row's attributes and holds its content, the prefix s bound to urn:specials.
func document(local string, row documentRow) []byte {
	return []byte(`<` + local + ` xmlns="urn:specials" xmlns:s="urn:specials"` + row.attributes + `>` + row.content + `</` + local + `>`)
}

// simpleRows are any's and atom's documents: a special type admits every
// lexical, the empty one among them (Datatypes §4.1.4).
var simpleRows = []documentRow{
	{``, `x`, ""},
	{``, ``, ""},
	{``, spaced, ""},
	{``, "1<!-- c -->.0<![CDATA[ <]]>", ""},
	{``, `<x/>`, "cvc-type"},
	{` k="1"`, `x`, "cvc-type"},
}

// usedRows are used's documents: k, s:g and a optional, each present, empty
// and absent, and r required.
var usedRows = []documentRow{
	{` r=""`, ``, ""},
	{` r="1" k="x"`, ``, ""},
	{` r="1" k=""`, ``, ""},
	{` r="1" s:g="x" a="y"`, ``, ""},
	{` r="` + spaced + `"`, ``, ""},
	{` r="1" k="` + spaced + `"`, ``, ""},
	{` r="1" s:g="` + spaced + `"`, ``, ""},
	{` r="1" a="` + spaced + `"`, ``, ""},
	// r absent (cvc-complex-type clause 3).
	{` k="x"`, ``, "cvc-complex-type"},
	{` r="1" z="x"`, ``, "cvc-complex-type"},
}

// heldRows are held's documents, sequence(a, b?, c*).
var heldRows = []documentRow{
	{``, `<a>x</a>`, ""},
	{``, `<a/><b/><c/>`, ""},
	{``, `<a>` + spaced + `</a>`, ""},
	{``, `<a/><b>` + spaced + `</b>`, ""},
	{``, `<a/><c>` + spaced + `</c><c>y</c>`, ""},
	{``, `<b/>`, "cvc-complex-content"},
	{``, `<a><x/></a>`, "cvc-type"},
}

// outerRows are outer's documents, sequence(n), n of NT, sequence(c) with an
// untyped attribute k.
var outerRows = []documentRow{
	{``, `<n><c>x</c></n>`, ""},
	{``, `<n k=""><c/></n>`, ""},
	{``, `<n k="` + spaced + `"><c>x</c></n>`, ""},
	{``, `<n k="x"><c>` + spaced + `</c></n>`, ""},
	{``, `<n k="x"/>`, "cvc-complex-content"},
	{``, `<n z="x"><c/></n>`, "cvc-complex-type"},
}

// pickRows are pick's documents, choice(a, b).
var pickRows = []documentRow{
	{``, `<a>x</a>`, ""},
	{``, `<a/>`, ""},
	{``, `<a>` + spaced + `</a>`, ""},
	{``, `<b>` + spaced + `</b>`, ""},
	{``, `<a/><b/>`, "cvc-complex-content"},
}

// wrapRows are wrap's documents, one child a strict wildcard admits: any and
// atom are its matches of a simple type, each held raw.
var wrapRows = []documentRow{
	{``, `<any>x</any>`, ""},
	{``, `<any/>`, ""},
	{``, `<any>` + spaced + `</any>`, ""},
	{``, `<atom>` + spaced + `</atom>`, ""},
	{``, `<any><x/></any>`, "cvc-type"},
	{``, `<any/><any/>`, "cvc-complex-content"},
}

// otherRows are other's documents, choice(any, z)+ of a strict wildcard whose
// matches of a simple type are any and atom, each held raw, and a child z of
// xs:anySimpleType.
var otherRows = []documentRow{
	{``, `<any>` + spaced + `</any><z>` + spaced + `</z><atom>` + spaced + `</atom>`, ""},
	{``, `<any/>`, ""},
	{``, `<any><x/></any>`, "cvc-type"},
	{``, `<atom k="1">x</atom>`, "cvc-type"},
	{``, `<u/>`, "cvc-assess-elt"},
}

// taggedRows are tagged's documents, whose strict attribute wildcard has the
// declared matches s:g and s:h, each held raw.
var taggedRows = []documentRow{
	{``, ``, ""},
	{` s:g="x" s:h="y"`, ``, ""},
	{` s:g="` + spaced + `"`, ``, ""},
	{` s:h="` + spaced + `"`, ``, ""},
}

// lineRows are line's, plain's and mixed's documents, sequence(i+) with an
// optional attribute k.
var lineRows = []documentRow{
	{``, `<i>x</i>`, ""},
	{` k="` + spaced + `"`, `<i>` + spaced + `</i><i/>`, ""},
	{` k="x"`, ``, "cvc-complex-content"},
}

// oneRows are one's documents, whose unique selects the document element
// alone, by an untyped attribute, so compares no two key-sequences.
var oneRows = []documentRow{
	{``, ``, ""},
	{` k="1"`, ``, ""},
}

// twiceRows are twice's documents, whose unique selects the document element
// alone, by the child c, of which it holds any number: two are more than one
// node (cvc-identity-constraint clause 3).
var twiceRows = []documentRow{
	{``, ``, ""},
	{``, `<c>1</c>`, ""},
	{``, `<c>1</c><c>1.0</c>`, "cvc-identity-constraint"},
}

// shortRows are short's documents, whose unique selects each child p by its
// attribute k and by @z, which none may have, so no p is a member of the
// qualified node set, whatever their k.
var shortRows = []documentRow{
	{``, `<p/>`, ""},
	{``, `<p k="1"/><p k="1"/><p k="1.0"/>`, ""},
	{``, `<p z="1"/>`, "cvc-complex-type"},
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
	rows  []documentRow
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, whose sealed
// interfaces' branches the options give.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []documentRow, options ...codec.Option) entry {
	return entry{local, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// entries are the entries, in specials.xsd's order.
var entries = []entry{
	entryOf("any", DecodeAny, simpleRows),
	entryOf("atom", DecodeAtom, simpleRows),
	entryOf("used", DecodeUsed, usedRows),
	entryOf("held", DecodeHeld, heldRows),
	entryOf("outer", DecodeOuter, outerRows),
	entryOf("pick", DecodePick, pickRows, codec.WithBranches[Pick](PickA{}, PickB{})),
	entryOf("wrap", DecodeWrap, wrapRows),
	entryOf("other", DecodeOther, otherRows, codec.WithBranches[OtherChoice](OtherChoiceAny{}, OtherChoiceZ{})),
	entryOf("tagged", DecodeTagged, taggedRows),
	entryOf("line", DecodeLine, lineRows),
	entryOf("plain", DecodePlain, lineRows),
	entryOf("mixed", DecodeMixed, lineRows),
	entryOf("one", DecodeOne, oneRows),
	entryOf("twice", DecodeTwice, twiceRows),
	entryOf("short", DecodeShort, shortRows),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows, no document repeated among them: each row's codec outcome is
// codec.Decode's, each valid document is decided to codec.Decode's value and
// each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		var docs []string
		for _, row := range e.rows {
			doc := document(e.local, row)
			docs = append(docs, string(doc))
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if decided != (row.codec == "") {
				t.Errorf("%q: %s's entry decides it %t, codec.Decode's outcome is %q", doc, e.local, decided, outcome)
			}
		}
		if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(docs) {
			t.Errorf("%s: %d distinct documents among %d rows", e.local, distinct, len(docs))
		}
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which
// checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, row))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}

// checkAppend holds write, the entry AppendT the fast file declares for the
// element local, to codec.Append on strict's backend over values: each value
// codec.Append writes it writes to the same bytes after a dst prefix, and each
// other it leaves unwritten, dst unextended and an error wrapping
// errors.ErrUnsupported. codec.Append writes the first three per lexical of
// values, as appendValues gives them, and refuses the rest.
func checkAppend[T any](t *testing.T, local string, write func([]byte, T) ([]byte, error), values []T) {
	t.Helper()
	schema := parseSchema(t)
	const prefix = "PRE"
	for i, v := range values {
		want, cerr := codec.Append(nil, schema, strict.New(), xsd.QName{Space: "urn:specials", Local: local}, v)
		if writes := i < 3*len(lexicals); writes != (cerr == nil) {
			t.Errorf("%T%+v: codec.Append errs %v, want it to write: %t", v, v, cerr, writes)
		}
		dst := append(make([]byte, 0, 64), prefix...)
		got, err := write(dst, v)
		switch {
		case cerr == nil && (err != nil || string(got) != prefix+string(want)):
			t.Errorf("%T%+v: the entry gives (%q, %v), codec.Append gives %q", v, v, got, err, want)
		case cerr != nil && (!errors.Is(err, errors.ErrUnsupported) || string(got) != prefix):
			t.Errorf("%T%+v: the entry gives (%q, %v), want dst unextended and an error wrapping errors.ErrUnsupported, as codec.Append errs %v", v, v, got, err, cerr)
		}
	}
}

// lexicals are the strings the append tests write, in a child and in an
// attribute: the empty one, one holding every character appendEscaped
// escapes in either, one of white space alone, one of it at each end and
// within, and one past the Basic Multilingual Plane.
var lexicals = []string{"x", "", "<a>&\"'\r\n\t]]>", "\t\n", "  a \t\n\r b  ", "\U0001F600"}

// nonChars are strings codec.Append refuses in either: a character no XML
// 1.0 [2] Char is and a byte no UTF-8 holds.
var nonChars = []string{"a\x00", "\uFFFE", "\xff"}

// appendValues returns three values of build per string of lexicals and then
// of nonChars, which hold it in the child alone, in a second child and the
// attribute, and in the attribute alone, and last build(nil, nil), whose
// particle holds no value.
func appendValues[T any](build func(i []string, k *string) T) []T {
	var vs []T
	for _, s := range slices.Concat(lexicals, nonChars) {
		vs = append(vs, build([]string{s}, nil), build([]string{"x", s}, &s), build([]string{"x"}, &s))
	}
	return append(vs, build(nil, nil))
}

// TestAppendLine runs checkAppend on AppendLine, both of whose strings are
// of xs:anySimpleType.
func TestAppendLine(t *testing.T) {
	checkAppend(t, "line", AppendLine, appendValues(func(i []string, k *string) Line { return Line{I: i, K: k} }))
}

// TestAppendPlain runs checkAppend on AppendPlain, both of whose strings are
// of xs:anyAtomicType.
func TestAppendPlain(t *testing.T) {
	checkAppend(t, "plain", AppendPlain, appendValues(func(i []string, k *string) Plain { return Plain{I: i, K: k} }))
}

// TestAppendMixed runs checkAppend on AppendMixed, whose child is of
// xs:string and whose attribute is of xs:anySimpleType.
func TestAppendMixed(t *testing.T) {
	checkAppend(t, "mixed", AppendMixed, appendValues(func(i []string, k *string) Mixed { return Mixed{I: i, K: k} }))
}
