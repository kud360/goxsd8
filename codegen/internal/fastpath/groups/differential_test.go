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

// appendedRows are appended's contents, sequence(sequence(on+)), on of
// xs:boolean, and appendedRef's, OG, sequence(on+).
var appendedRows = []contentRow{
	{`<on>true</on>`, ""},
	{`<on>1</on><on>false</on>`, ""},
	{``, "cvc-complex-content"},
	{`<on>maybe</on>`, "cvc-type"},
}

// pickRows are pick's contents, sequence(a, choice(b, c)), the choice held
// in Pick's bare interface field Choice.
var pickRows = []contentRow{
	{`<a>x</a><c>1</c>`, ""},
	{`<a>x</a><b>y</b>`, ""},
	// No alternative of a choice none of whose alternatives is emptiable
	// (cos-choice-range): treating the slot as optional decides it, to a
	// nil Choice.
	{`<a/>`, "cvc-complex-content"},
	{`<a/><b/><c>1</c>`, "cvc-complex-content"},
	{`<a/><b/><b/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{`<a/><c>x</c>`, "cvc-type"},
}

// emptiableRows are emptiable's contents, sequence(a, choice(b?, c)), the
// choice emptiable through b: its empty match is the nil Choice.
var emptiableRows = []contentRow{
	{`<a/>`, ""},
	{`<a/><b>y</b>`, ""},
	{`<a/><c>1</c>`, ""},
	{`<a/><b/><b/>`, "cvc-complex-content"},
	{`<a/><b/><c>1</c>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
}

// extRows are ext's contents, sequence(choice(x, y), choice(z)), CB's
// choice(x, y) extended by choice(z) (§3.4.2.3.3 clause 4.2.3.3), each held
// in its own interface field, the base's first.
var extRows = []contentRow{
	{`<y>s</y><z>1</z>`, ""},
	{`<x>s</x><z>2</z>`, ""},
	{`<z>1</z>`, "cvc-complex-content"},
	{`<y/>`, "cvc-complex-content"},
	{`<x/><y/><z>1</z>`, "cvc-complex-content"},
	{`<z>1</z><x/>`, "cvc-complex-content"},
}

// aroundRows are around's contents, sequence(a?, choice(b+, c), d?).
var aroundRows = []contentRow{
	// Two children of the repeated b: admitting b's start case only on
	// entering the choice leaves it undecided.
	{`<a>x</a><b>y</b><b>z</b><d>w</d>`, ""},
	{`<b/>`, ""},
	{`<c>1</c><d/>`, ""},
	{`<c>1</c><c>2</c>`, "cvc-complex-content"},
	{`<b/><c>1</c>`, "cvc-complex-content"},
	// b after c: admitting b's repeated start case where particle is the
	// choice's, whatever alternative it holds, decides it.
	{`<c>1</c><b/>`, "cvc-complex-content"},
	{`<a/><d/>`, "cvc-complex-content"},
	{`<d/><b/>`, "cvc-complex-content"},
}

// kindsRows are kinds' contents, sequence(choice(n, r, q), e), n of the
// nested type NT, r of xs:anyType itself and q of xs:QName.
var kindsRows = []contentRow{
	{`<n><y>x</y><z>1</z></n><e/>`, ""},
	{`<r a="1">t<w/></r><e>x</e>`, ""},
	{`<q xmlns:p="urn:p">p:l</q><e/>`, ""},
	{`<q>u:l</q><e/>`, "cvc-type"},
	{`<n><z>1</z></n><e/>`, "cvc-complex-content"},
	{`<e/>`, "cvc-complex-content"},
	{`<r/><q>l</q><e/>`, "cvc-complex-content"},
}

// refSequenceRows are refSequence's contents, sequence(a, SG, d?), SG, sequence(b?,
// c), spliced in the ref's place, c of a union of xs:int and xs:boolean.
var refSequenceRows = []contentRow{
	{`<a>x</a><b>y</b><c>1</c><d>z</d>`, ""},
	{`<a/><c>true</c>`, ""},
	{`<a/><b/>`, "cvc-complex-content"},
	{`<c>1</c><a/>`, "cvc-complex-content"},
	{`<a/><c>1</c><c>1</c>`, "cvc-complex-content"},
	{`<a/><c>x</c>`, "cvc-type"},
}

// refChoiceRows are refChoice's contents, sequence(a, CG, d?), CG, choice(b, c).
var refChoiceRows = []contentRow{
	{`<a>x</a><b>y</b><d>z</d>`, ""},
	{`<a/><c>1</c>`, ""},
	{`<a/><d/>`, "cvc-complex-content"},
	{`<a/><b/><c>1</c>`, "cvc-complex-content"},
	{`<a/><c>x</c>`, "cvc-type"},
}

// contentSequenceRows are contentSequence's contents, SG's.
var contentSequenceRows = []contentRow{
	{`<b>y</b><c>false</c>`, ""},
	{`<c>1</c>`, ""},
	{``, "cvc-complex-content"},
	{`<c>1</c><c>2</c>`, "cvc-complex-content"},
}

// contentChoiceRows are contentChoice's contents, CG's.
var contentChoiceRows = []contentRow{
	{`<b>y</b>`, ""},
	{`<c>1</c>`, ""},
	{``, "cvc-complex-content"},
	{`<b/><c>1</c>`, "cvc-complex-content"},
}

// manySequenceRows are manySequence's contents, two to four occurrences of SG,
// the ref's {min occurs} and {max occurs}.
var manySequenceRows = []contentRow{
	{`<c>1</c><b/><c>true</c>`, ""},
	{`<b/><c>1</c><c>2</c><c>3</c><b>y</b><c>4</c>`, ""},
	{`<c>1</c>`, "cvc-complex-content"},
	{`<c>1</c><c>2</c><b/>`, "cvc-complex-content"},
	{`<c>1</c><c>2</c><c>3</c><c>4</c><c>5</c>`, "cvc-complex-content"},
}

// manyChoiceRows are manyChoice's contents, two to four occurrences of CG.
var manyChoiceRows = []contentRow{
	{`<c>1</c><b>y</b>`, ""},
	{`<b/><b/><c>1</c><b/>`, ""},
	{`<b/>`, "cvc-complex-content"},
	{`<b/><b/><b/><b/><c>1</c>`, "cvc-complex-content"},
}

// nestedSequenceRows are nestedSequence's contents, sequence(n), n of ST,
// whose content is SG's.
var nestedSequenceRows = []contentRow{
	{`<n><b>y</b><c>1</c></n>`, ""},
	{`<n><c>true</c></n>`, ""},
	{`<n/>`, "cvc-complex-content"},
	{`<n><c>1</c><b/></n>`, "cvc-complex-content"},
}

// nestedChoiceRows are nestedChoice's contents, sequence(n), n of CT, whose
// content is CG's.
var nestedChoiceRows = []contentRow{
	{`<n><b>y</b></n>`, ""},
	{`<n><c>1</c></n>`, ""},
	{`<n/>`, "cvc-complex-content"},
	{`<n><b/><c>1</c></n>`, "cvc-complex-content"},
}

// wrapperRows are wrapper's contents, one child a lax wildcard admits, held
// raw where no declaration names it.
var wrapperRows = []contentRow{
	{`<z k="1">t</z>`, ""},
	{`<z xmlns="urn:z"/>`, ""},
	{``, "cvc-complex-content"},
	{`<z/><z/>`, "cvc-complex-content"},
}

// anonymousRows are refAnonymous' and contentAnonymous' contents, AG's,
// sequence(c), c of the anonymous type sequence(b, e?), e of the anonymous
// type of empty content whose attribute k is required.
var anonymousRows = []contentRow{
	{`<c><b>true</b></c>`, ""},
	{`<c><b>0</b><e k="7"/></c>`, ""},
	{``, "cvc-complex-content"},
	{`<c/>`, "cvc-complex-content"},
	{`<c><b>1</b><b>1</b></c>`, "cvc-complex-content"},
	{`<c><b>x</b></c>`, "cvc-type"},
	{`<c><b>1</b><e/></c>`, "cvc-complex-type"},
	{`<c><b>1</b><e k="7">t</e></c>`, "cvc-complex-type"},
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

// unionBranches are the branches of CUnion, the union of SG's element c.
var unionBranches = codec.WithBranches[CUnion](CUnionInt(0), CUnionBoolean(false))

// entries are the entries, in groups.xsd's order.
var entries = []entry{
	entryOf("spliced", DecodeSpliced, splicedRows),
	entryOf("deep", DecodeDeep, deepRows),
	entryOf("optSplice", DecodeOptSplice, optSpliceRows),
	entryOf("held", DecodeHeld, heldRows),
	entryOf("outer", DecodeOuter, outerRows),
	entryOf("appended", DecodeAppended, appendedRows),
	entryOf("pick", DecodePick, pickRows, codec.WithBranches[PickChoice](PickChoiceB{}, PickChoiceC{})),
	entryOf("emptiable", DecodeEmptiable, emptiableRows, codec.WithBranches[EmptiableChoice](EmptiableChoiceB{}, EmptiableChoiceC{})),
	entryOf("ext", DecodeExt, extRows, codec.WithBranches[ExtChoice](ExtChoiceX{}, ExtChoiceY{}), codec.WithBranches[ExtChoice2](ExtChoice2Z{})),
	entryOf("around", DecodeAround, aroundRows, codec.WithBranches[AroundChoice](AroundChoiceB{}, AroundChoiceC{})),
	entryOf("kinds", DecodeKinds, kindsRows, codec.WithBranches[KindsChoice](KindsChoiceN{}, KindsChoiceR{}, KindsChoiceQ{})),
	entryOf("refSequence", DecodeRefSequence, refSequenceRows, unionBranches),
	entryOf("refChoice", DecodeRefChoice, refChoiceRows, codec.WithBranches[RefChoiceChoice](RefChoiceChoiceB{}, RefChoiceChoiceC{})),
	entryOf("contentSequence", DecodeContentSequence, contentSequenceRows, unionBranches),
	entryOf("contentChoice", DecodeContentChoice, contentChoiceRows, codec.WithBranches[ContentChoice](ContentChoiceB{}, ContentChoiceC{})),
	entryOf("manySequence", DecodeManySequence, manySequenceRows, unionBranches),
	entryOf("manyChoice", DecodeManyChoice, manyChoiceRows, codec.WithBranches[ManyChoiceChoice](ManyChoiceChoiceB{}, ManyChoiceChoiceC{})),
	entryOf("nestedSequence", DecodeNestedSequence, nestedSequenceRows, unionBranches),
	entryOf("nestedChoice", DecodeNestedChoice, nestedChoiceRows, codec.WithBranches[CT](CTB{}, CTC{})),
	entryOf("wrapper", DecodeWrapper, wrapperRows),
	entryOf("appendedRef", DecodeAppendedRef, appendedRows),
	entryOf("refAnonymous", DecodeRefAnonymous, anonymousRows),
	entryOf("contentAnonymous", DecodeContentAnonymous, anonymousRows),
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

// level returns a pointer to n, a Level field's value.
func level(n int8) *int8 { return &n }

// checkAppend holds write, the entry AppendT the fast file declares for the
// element local, to codec.Append on strict's backend over values: each value
// codec.Append writes it writes to the same bytes after a dst prefix, and each
// other it leaves unwritten, dst unextended and an error wrapping
// errors.ErrUnsupported.
func checkAppend[T any](t *testing.T, local string, write func([]byte, T) ([]byte, error), values []T) {
	t.Helper()
	schema := parseSchema(t)
	const prefix = "PRE"
	for _, v := range values {
		want, cerr := codec.Append(nil, schema, strict.New(), xsd.QName{Space: "urn:groups", Local: local}, v)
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

// TestAppendAppended runs checkAppend on AppendAppended, declared for a
// sequence whose one particle a spliced sequence gives.
func TestAppendAppended(t *testing.T) {
	checkAppend(t, "appended", AppendAppended, []Appended{
		{On: []bool{true}},
		{On: []bool{false, true}, Level: level(-128)},
		{},
		{Level: level(1)},
	})
}

// TestAppendAppendedRef runs checkAppend on AppendAppendedRef, declared for a
// sequence a <group ref> content particle names.
func TestAppendAppendedRef(t *testing.T) {
	checkAppend(t, "appendedRef", AppendAppendedRef, []AppendedRef{
		{On: []bool{true}},
		{On: []bool{false, true}, Level: level(-128)},
		{},
		{Level: level(1)},
	})
}
