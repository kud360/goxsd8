package bounds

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

// parseSchema parses this package's bounds.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("bounds.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:bounds, holds
// content.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:bounds">` + content + `</` + local + `>`)
}

// The rows of each entry to held hold a run of a at its {max occurs}, and one
// run past it (cvc-accept clause 2.2), which codec.Decode rejects and the
// entry leaves undecided; no fixture has an {open content}, under which a
// child past {max occurs} could be valid (cvc-complex-content clause 2.3).

// threeRows are three's contents, sequence(a{1,3}).
var threeRows = []contentRow{
	{`<a>x</a>`, ""},
	{`<a>x</a><a/>`, ""},
	// Three a: testing the count against {max occurs} less one leaves it
	// undecided.
	{`<a>x</a><a/><a>y</a>`, ""},
	// Four a: dropping the count test decides it, a four-item A.
	{`<a/><a/><a/><a/>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
	{`<a/><b/>`, "cvc-complex-content"},
}

// uptoRows are upto's contents, sequence(a{0,2}), the absent A nil as
// codec.Decode's is.
var uptoRows = []contentRow{
	{``, ""},
	{`<a>x</a>`, ""},
	{`<a/><a>y</a>`, ""},
	{`<a/><a/><a/>`, "cvc-complex-content"},
}

// splicedRows are spliced's contents, sequence(b, sequence(a{1,2})), whose
// fields are those of sequence(b, a{1,2}).
var splicedRows = []contentRow{
	{`<b/><a>x</a>`, ""},
	{`<b/><a>x</a><a>y</a>`, ""},
	{`<b/><a/><a/><a/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
}

// pickRows are pick's contents, choice(a{1,2}, c), the choice its sealed
// interface Pick.
var pickRows = []contentRow{
	{`<a>x</a>`, ""},
	{`<a>x</a><a>y</a>`, ""},
	{`<c>1</c>`, ""},
	{`<a/><a/><a/>`, "cvc-complex-content"},
	{`<a/><c>1</c>`, "cvc-complex-content"},
}

// slotRows are slot's contents, sequence(b, choice(a{1,2}, c)), the choice
// held in Slot's bare interface field Choice.
var slotRows = []contentRow{
	{`<b/><a>x</a>`, ""},
	{`<b/><a>x</a><a>y</a>`, ""},
	{`<b/><c>1</c>`, ""},
	{`<b/><a/><a/><a/>`, "cvc-complex-content"},
	{`<b/><c>1</c><a/>`, "cvc-complex-content"},
}

// outerRows are outer's contents, sequence(n), n of the named type NT,
// sequence(a{1,2}).
var outerRows = []contentRow{
	{`<n><a>x</a></n>`, ""},
	{`<n><a>x</a><a>y</a></n>`, ""},
	{`<n><a/><a/><a/></n>`, "cvc-complex-content"},
}

// kindsRows are kinds' contents, sequence(n{1,2}, r{0,2}), n of the named
// type NT and r of xs:anyType itself, held raw.
var kindsRows = []contentRow{
	{`<n><a>x</a></n>`, ""},
	{`<n><a/></n><n><a/><a/></n><r k="v">t<w/></r>`, ""},
	{`<n><a/></n><r/><r>u</r>`, ""},
	{`<n><a/></n><n><a/></n><n><a/></n>`, "cvc-complex-content"},
	{`<n><a/></n><r/><r/><r/>`, "cvc-complex-content"},
}

// heldRows are held's contents, sequence{1,unbounded}(a{1,2}, b), held as
// []HeldSequence: an a past {max occurs} in one occurrence cannot open the
// next, which must follow a b, so codec.Decode rejects the run and the entry
// leaves it undecided.
var heldRows = []contentRow{
	{`<a>x</a><b>y</b>`, ""},
	{`<a/><a/><b/>`, ""},
	{`<a>1</a><a>2</a><b>3</b><a>4</a><b>5</b>`, ""},
	{`<a/><b/><a/><a/><b/>`, ""},
	{`<a/><a/><a/><b/>`, "cvc-complex-content"},
	{`<a/><b/><a/><a/><a/><b/>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
}

// The rows of each entry from range on hold runs of a particle of {min occurs}
// above 1 within its bounds, and one short of it (cvc-accept clause 2.1),
// which codec.Decode rejects and the entry leaves undecided. A rejected row
// marked lower is decided under dropping particle.short's test, one marked
// upper under dropping that and particle.room's but not under the first alone,
// and an unmarked one under neither.

// rangeRows are range's contents, sequence(a{2,3}).
var rangeRows = []contentRow{
	{`<a>1</a><a>2</a>`, ""},
	{`<a>1</a><a>2</a><a>3</a>`, ""},
	{`<a>1</a>`, "cvc-complex-content"},                         // lower
	{`<a>1</a><a>2</a><a>3</a><a>4</a>`, "cvc-complex-content"}, // upper
	{``, "cvc-complex-content"},
}

// aheadRows are ahead's contents, sequence(a{2,3}, b).
var aheadRows = []contentRow{
	{`<a>1</a><a>2</a><b>3</b>`, ""},
	{`<a>1</a><a>2</a><a>3</a><b>4</b>`, ""},
	{`<a>1</a><b>2</b>`, "cvc-complex-content"},                         // lower
	{`<a>1</a><a>2</a><a>3</a><a>4</a><b>5</b>`, "cvc-complex-content"}, // upper
	{`<a>1</a><a>2</a>`, "cvc-complex-content"},
}

// exactRows are exact's contents, sequence(a{2,2}).
var exactRows = []contentRow{
	{`<a>1</a><a>2</a>`, ""},
	{`<a>1</a>`, "cvc-complex-content"},                 // lower
	{`<a>1</a><a>2</a><a>3</a>`, "cvc-complex-content"}, // upper
}

// leastRows are least's contents, sequence(a{2,unbounded}).
var leastRows = []contentRow{
	{`<a>1</a><a>2</a>`, ""},
	{`<a>1</a><a>2</a><a>3</a><a>4</a>`, ""},
	{`<a>1</a>`, "cvc-complex-content"}, // lower
}

// tripleRows are triple's contents, sequence(a{3,unbounded}). Testing the
// count against {min occurs} less one decides the two a and not the one.
var tripleRows = []contentRow{
	{`<a>1</a><a>2</a><a>3</a>`, ""},
	{`<a>1</a><a>2</a><a>3</a><a>4</a><a>5</a>`, ""},
	{`<a>1</a><a>2</a>`, "cvc-complex-content"}, // lower
	{`<a>1</a>`, "cvc-complex-content"},         // lower
}

// amidRows are amid's contents, sequence(b{0,1}, a{2,2}, c{0,1}).
var amidRows = []contentRow{
	{`<a>1</a><a>2</a>`, ""},
	{`<b>1</b><a>2</a><a>3</a><c>4</c>`, ""},
	{`<a>1</a><c>2</c>`, "cvc-complex-content"},                 // lower
	{`<b>1</b><a>2</a><c>3</c>`, "cvc-complex-content"},         // lower
	{`<b>1</b><a>2</a>`, "cvc-complex-content"},                 // lower
	{`<a>1</a><a>2</a><a>3</a><c>4</c>`, "cvc-complex-content"}, // upper
}

// duoRows are duo's contents, choice(a{2,2}, c), the choice its sealed
// interface Duo.
var duoRows = []contentRow{
	{`<a>1</a><a>2</a>`, ""},
	{`<c>1</c>`, ""},
	{`<a>1</a>`, "cvc-complex-content"},                 // lower
	{`<a>1</a><a>2</a><a>3</a>`, "cvc-complex-content"}, // upper
	{`<a>1</a><c>2</c>`, "cvc-complex-content"},
}

// maybeRows are maybe's contents, choice{0,1}(a{2,2}, c), the choice held in
// Maybe's bare interface field Choice, nil where it is absent.
var maybeRows = []contentRow{
	{``, ""},
	{`<a>1</a><a>2</a>`, ""},
	{`<c>1</c>`, ""},
	{`<a>1</a>`, "cvc-complex-content"}, // lower
	{`<a>1</a><a>2</a><a>3</a>`, "cvc-complex-content"}, // upper
}

// beforeRows are before's contents, sequence(choice(a{2,2}, c), d).
var beforeRows = []contentRow{
	{`<a>1</a><a>2</a><d>3</d>`, ""},
	{`<c>1</c><d>2</d>`, ""},
	{`<a>1</a><d>2</d>`, "cvc-complex-content"},                 // lower
	{`<a>1</a><a>2</a><a>3</a><d>4</d>`, "cvc-complex-content"}, // upper
	{`<d>1</d>`, "cvc-complex-content"},
}

// blankRows are blank's contents, sequence(choice(a{2,2}, c{0,1}), d),
// whose choice is emptiable.
var blankRows = []contentRow{
	{`<a>1</a><a>2</a><d>3</d>`, ""},
	{`<c>1</c><d>2</d>`, ""},
	{`<d>1</d>`, ""},
	{`<a>1</a><d>2</d>`, "cvc-complex-content"},                 // lower
	{`<a>1</a><a>2</a><a>3</a><d>4</d>`, "cvc-complex-content"}, // upper
}

// groupRows are group's contents, sequence{0,1}(a{2,2}), held as *GroupSequence.
var groupRows = []contentRow{
	{``, ""},
	{`<a>1</a><a>2</a>`, ""},
	{`<a>1</a>`, "cvc-complex-content"}, // lower
	{`<a>1</a><a>2</a><a>3</a>`, "cvc-complex-content"}, // upper
}

// groupsRows are groups' contents, sequence{1,unbounded}(a{2,2}), held as
// []GroupsSequence: each a past two opens the next occurrence.
var groupsRows = []contentRow{
	{`<a>1</a><a>2</a>`, ""},
	{`<a>1</a><a>2</a><a>3</a><a>4</a>`, ""},
	{`<a>1</a>`, "cvc-complex-content"},                 // lower
	{`<a>1</a><a>2</a><a>3</a>`, "cvc-complex-content"}, // lower
	{``, "cvc-complex-content"},
}

// tailsRows are tails' contents, sequence{1,unbounded}(a{2,2}, b{0,1}). The
// a b a a is decided where heldOpens tests no count of the occurrence it
// closes, since the end tag tests the last one alone.
var tailsRows = []contentRow{
	{`<a>1</a><a>2</a>`, ""},
	{`<a>1</a><a>2</a><a>3</a><a>4</a><b>5</b>`, ""},
	{`<a>1</a><a>2</a><b>3</b><a>4</a><a>5</a>`, ""},
	{`<a>1</a><a>2</a><a>3</a><b>4</b>`, "cvc-complex-content"}, // lower
	{`<a>1</a><b>2</b><a>3</a><a>4</a>`, "cvc-complex-content"}, // lower
	{`<a>1</a><a>2</a><b>3</b><a>4</a>`, "cvc-complex-content"}, // lower
}

// spansRows are spans' contents, sequence{0,unbounded}(a{2,3}, b).
var spansRows = []contentRow{
	{``, ""},
	{`<a>1</a><a>2</a><b>3</b>`, ""},
	{`<a>1</a><a>2</a><b>3</b><a>4</a><a>5</a><a>6</a><b>7</b>`, ""},
	{`<a>1</a><a>2</a><b>3</b><a>4</a><b>5</b>`, "cvc-complex-content"}, // lower
	{`<a>1</a><b>2</b><a>3</a><a>4</a><b>5</b>`, "cvc-complex-content"}, // lower
	{`<a>1</a><a>2</a><a>3</a><a>4</a><b>5</b>`, "cvc-complex-content"}, // upper
}

// runsRows are runs' contents, choice{1,unbounded}(a{2,2}, c), held as
// []RunsChoice, one item per run of two a. The a c is decided where a start
// tag stores the previous run untested; and where a stored run leaves its
// branch struct as it was, the three a are decided and the four hold a wrong
// value.
var runsRows = []contentRow{
	{`<a>1</a><a>2</a>`, ""},
	{`<a>1</a><a>2</a><a>3</a><a>4</a>`, ""},
	{`<a>1</a><a>2</a><c>3</c>`, ""},
	{`<c>1</c><a>2</a><a>3</a>`, ""},
	{`<c>1</c><c>2</c>`, ""},
	{`<a>1</a>`, "cvc-complex-content"},                 // lower
	{`<a>1</a><a>2</a><a>3</a>`, "cvc-complex-content"}, // lower
	{`<a>1</a><c>2</c>`, "cvc-complex-content"},         // lower
	{`<a>1</a><c>2</c><a>3</a>`, "cvc-complex-content"}, // lower
	{``, "cvc-complex-content"},
}

// mixesRows are mixes' contents, choice{0,unbounded}(a{2,2}, b{3,3}, c).
var mixesRows = []contentRow{
	{``, ""},
	{`<b>1</b><b>2</b><b>3</b>`, ""},
	{`<b>1</b><b>2</b><b>3</b><b>4</b><b>5</b><b>6</b>`, ""},
	{`<a>1</a><a>2</a><b>3</b><b>4</b><b>5</b><a>6</a><a>7</a><c>8</c>`, ""},
	{`<b>1</b><b>2</b>`, "cvc-complex-content"},                 // lower
	{`<b>1</b><b>2</b><a>3</a><a>4</a>`, "cvc-complex-content"}, // lower
	{`<a>1</a><b>2</b><b>3</b><b>4</b>`, "cvc-complex-content"}, // lower
}

// innerRows are inner's contents, sequence(n), n of the named type ET,
// sequence(a{2,2}).
var innerRows = []contentRow{
	{`<n><a>1</a><a>2</a></n>`, ""},
	{`<n><a>1</a></n>`, "cvc-complex-content"},                 // lower
	{`<n><a>1</a><a>2</a><a>3</a></n>`, "cvc-complex-content"}, // upper
}

// deepRows are deep's contents, sequence(n), n of the named type DT,
// sequence(m{2,2}), m of ET, sequence(a{2,2}), a nested type at the second
// level: the first rejected row is short there, the second at the first.
var deepRows = []contentRow{
	{`<n><m><a>1</a><a>2</a></m><m><a>3</a><a>4</a></m></n>`, ""},
	{`<n><m><a>1</a></m><m><a>2</a><a>3</a></m></n>`, "cvc-complex-content"}, // lower
	{`<n><m><a>1</a><a>2</a></m></n>`, "cvc-complex-content"},                // lower
}

// nestedRows are nested's contents, sequence(t{0,1}, u{0,1}, v{0,1}), t of the
// named type TT, whose content is that of tails, u of UT, whose content is
// that of runs, and v of VT, whose content is that of duo.
var nestedRows = []contentRow{
	{`<t><a>1</a><a>2</a><a>3</a><a>4</a><b>5</b></t>`, ""},
	{`<t><a>1</a><a>2</a><a>3</a><b>4</b></t>`, "cvc-complex-content"}, // lower
	{`<t><a>1</a><b>2</b><a>3</a><a>4</a></t>`, "cvc-complex-content"}, // lower
	{`<t><a>1</a><a>2</a><b>3</b><a>4</a></t>`, "cvc-complex-content"}, // lower
	{`<u><a>1</a><a>2</a></u>`, ""},
	{`<u><a>1</a><a>2</a><a>3</a><a>4</a></u>`, ""},
	{`<u><a>1</a><a>2</a><c>3</c></u>`, ""},
	{`<u><c>1</c><a>2</a><a>3</a></u>`, ""},
	{`<u><a>1</a></u>`, "cvc-complex-content"},                 // lower
	{`<u><a>1</a><a>2</a><a>3</a></u>`, "cvc-complex-content"}, // lower
	{`<u><a>1</a><c>2</c></u>`, "cvc-complex-content"},         // lower
	{`<u><a>1</a><c>2</c><a>3</a></u>`, "cvc-complex-content"}, // lower
	{`<v><a>1</a><a>2</a></v>`, ""},
	{`<v><c>1</c></v>`, ""},
	{`<v><a>1</a></v>`, "cvc-complex-content"},                 // lower
	{`<v><a>1</a><a>2</a><a>3</a></v>`, "cvc-complex-content"}, // upper
}

// formsRows are forms' contents, choice{1,unbounded}(r{2,2}, n{2,2}), r of
// xs:anyType itself, held raw, and n of the named type ET.
var formsRows = []contentRow{
	{`<r k="v">t<w/></r><r/>`, ""},
	{`<r/><r/><r/><r>u</r>`, ""},
	{`<n><a>1</a><a>2</a></n><n><a>1</a><a>2</a></n><r/><r/><n><a>1</a><a>2</a></n><n><a>1</a><a>2</a></n>`, ""},
	{`<r/>`, "cvc-complex-content"},                                                                  // lower
	{`<r/><r/><r/>`, "cvc-complex-content"},                                                          // lower
	{`<r/><n><a>1</a><a>2</a></n><n><a>1</a><a>2</a></n>`, "cvc-complex-content"},                    // lower
	{`<n><a>1</a><a>2</a></n><n><a>1</a><a>2</a></n><n><a>1</a><a>2</a></n>`, "cvc-complex-content"}, // lower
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

// entries are the entries, in bounds.xsd's order.
var entries = []entry{
	entryOf("three", DecodeThree, threeRows),
	entryOf("upto", DecodeUpto, uptoRows),
	entryOf("spliced", DecodeSpliced, splicedRows),
	entryOf("pick", DecodePick, pickRows, codec.WithBranches[Pick](PickA{}, PickC{})),
	entryOf("slot", DecodeSlot, slotRows, codec.WithBranches[SlotChoice](SlotChoiceA{}, SlotChoiceC{})),
	entryOf("outer", DecodeOuter, outerRows),
	entryOf("kinds", DecodeKinds, kindsRows),
	entryOf("held", DecodeHeld, heldRows),
	entryOf("range", DecodeRange, rangeRows),
	entryOf("ahead", DecodeAhead, aheadRows),
	entryOf("exact", DecodeExact, exactRows),
	entryOf("least", DecodeLeast, leastRows),
	entryOf("triple", DecodeTriple, tripleRows),
	entryOf("amid", DecodeAmid, amidRows),
	entryOf("inner", DecodeInner, innerRows),
	entryOf("deep", DecodeDeep, deepRows),
	entryOf("duo", DecodeDuo, duoRows, codec.WithBranches[Duo](DuoA{}, DuoC{})),
	entryOf("maybe", DecodeMaybe, maybeRows, codec.WithBranches[MaybeChoice](MaybeChoiceA{}, MaybeChoiceC{})),
	entryOf("before", DecodeBefore, beforeRows, codec.WithBranches[BeforeChoice](BeforeChoiceA{}, BeforeChoiceC{})),
	entryOf("blank", DecodeBlank, blankRows, codec.WithBranches[BlankChoice](BlankChoiceA{}, BlankChoiceC{})),
	entryOf("group", DecodeGroup, groupRows),
	entryOf("groups", DecodeGroups, groupsRows),
	entryOf("tails", DecodeTails, tailsRows),
	entryOf("spans", DecodeSpans, spansRows),
	entryOf("runs", DecodeRuns, runsRows, codec.WithBranches[RunsChoice](RunsChoiceA{}, RunsChoiceC{})),
	entryOf("mixes", DecodeMixes, mixesRows, codec.WithBranches[MixesChoice](MixesChoiceA{}, MixesChoiceB{}, MixesChoiceC{})),
	entryOf("nested", DecodeNested, nestedRows, codec.WithBranches[UTChoice](UTChoiceA{}, UTChoiceC{}), codec.WithBranches[VT](VTA{}, VTC{})),
	entryOf("forms", DecodeForms, formsRows, codec.WithBranches[FormsChoice](FormsChoiceR{}, FormsChoiceN{})),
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
			if row.codec != "" && decided {
				t.Errorf("%q: %s's entry decides a document codec.Decode rejects", doc, e.local)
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
