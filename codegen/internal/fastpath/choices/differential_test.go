package choices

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

// parseSchema parses this package's choices.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("choices.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:choices, carries
// attrs and holds content, binding the prefix xsi.
func document(local, attrs, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:choices" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"` + attrs + `>` + content + `</` + local + `>`)
}

// pickRows are pick's contents, a | b | n+, a and b of xs:string and n of
// xs:int, a choice the walk emits as the interface Pick itself, its a branch
// PickA2. Each guard row's comment names the mutation of the committed
// xsd_fast_gen.go it fails under.
var pickRows = []contentRow{
	// The wrong branch: setting particle to 1 in a's start case, so b1, a
	// PickB, takes a's value, decides it to PickB{B: "x"}.
	{`<a>x</a>`, ""},
	{`<b>y</b>`, ""},
	{`<n>1</n>`, ""},
	// Two children of the repeated n: testing n's start case as a once
	// alternative's, particle == -1 alone, leaves it undecided.
	{"\n <n> 1 </n>\n <n>2</n>\n", ""},
	// No child of a choice no alternative of which is emptiable
	// (cos-choice-range): dropping DecodePick's particle == -1 test after the
	// loop decides it, to the nil Pick.
	{``, "cvc-complex-content"},
	// Two alternatives' children (cvc-accept clause 3, n 1): testing b's
	// start case true in place of particle == -1 decides it.
	{`<a>x</a><b>y</b>`, "cvc-complex-content"},
	{`<n>1</n><a>x</a>`, "cvc-complex-content"},
	// Two children of the alternative a, which occurs once: testing a's start
	// case as a repeated alternative's, particle == -1 || particle == 0,
	// decides it.
	{`<a>x</a><a>y</a>`, "cvc-complex-content"},
	{`<n>x</n>`, "cvc-type"},
	{`<a><z/></a>`, "cvc-type"},
	// Character data beside the child (cvc-complex-type clause 1.3): dropping
	// DecodePick's whiteSpaceOnly test decides it.
	{`x<a>x</a>`, "cvc-complex-type"},
	{`<c/>`, "cvc-complex-content"},
	{`<pickA>true</pickA>`, "cvc-complex-content"},
}

// pickValid and pickInvalid are pickRows' valid and invalid contents.
const pickValid, pickInvalid = 4, 9

// optRows are opt's contents, a? | b, a of xs:string and b of xs:int, an
// emptiable choice the walk holds in Opt's field Choice.
var optRows = []contentRow{
	// The empty match, the nil interface: testing particle == -1 after the
	// loop, as DecodePick does, leaves it undecided.
	{``, ""},
	// One a, empty: OptChoiceA{A: ""}, never the empty match's nil, which
	// dropping DecodeOpt's case 0 store gives to it and to the next row.
	{`<a/>`, ""},
	{`<a>x</a>`, ""},
	{`<b> 3 </b>`, ""},
	{`<a/><b>1</b>`, "cvc-complex-content"},
	{`<a/><a/>`, "cvc-complex-content"},
	{`<b>x</b>`, "cvc-type"},
}

// optValid and optInvalid are optRows' valid and invalid contents.
const optValid, optInvalid = 4, 3

// taggedRows are tagged's contents, i+ of xs:string, under the optional
// attribute use k of xs:string, absent.
var taggedRows = []contentRow{
	{`<i>x</i>`, ""},
	{`<i>x</i><i/>`, ""},
	{``, "cvc-complex-content"},
	{`<j/>`, "cvc-complex-content"},
}

// taggedValid and taggedInvalid are taggedRows' valid and invalid contents.
const taggedValid, taggedInvalid = 2, 2

// taggedKRows are tagged's contents under k="v".
var taggedKRows = []contentRow{
	// k present: dropping DecodeTagged's v.K assignment decides it to a
	// value codec.Decode's differs from.
	{`<i>x</i>`, ""},
	{``, "cvc-complex-content"},
}

// taggedKValid and taggedKInvalid are taggedKRows' valid and invalid
// contents.
const taggedKValid, taggedKInvalid = 1, 1

// linkedRows are linked's contents, a of xs:string, under its attribute uses
// id of xs:ID and to of xs:IDREF, both present.
var linkedRows = []contentRow{
	{`<a/>`, ""},
}

// linkedValid and linkedInvalid are linkedRows' valid and invalid contents.
const linkedValid, linkedInvalid = 1, 0

// linkedUnboundRows are linked's contents under a to that no ID binds.
var linkedUnboundRows = []contentRow{
	// cvc-id clause 1: testing v.Id in place of v.To in DecodeLinked's IDREF
	// test decides it.
	{`<a/>`, "cvc-id"},
}

// linkedUnboundValid and linkedUnboundInvalid are linkedUnboundRows' valid
// and invalid contents.
const linkedUnboundValid, linkedUnboundInvalid = 0, 1

// nestRows are nest's contents, elem+ | pair, elem of msData/regex/p11.xsd's
// Regex, of empty content, its optional use att an xs:string enumeration {1,
// 2, 3} restricted by the pattern [13], and pair of Pair, x of xs:int then y?
// of xs:string.
var nestRows = []contentRow{
	{`<elem att="1"/>`, ""},
	// Two children of the repeated elem: testing elem's start case as a once
	// alternative's leaves it undecided.
	{`<elem/><elem att="3"></elem>`, ""},
	{`<pair><x>1</x></pair>`, ""},
	{`<pair><x>1</x><y>s</y></pair>`, ""},
	// att breaking its pattern: mapping att in decodeRegex by the Emitter's
	// function alone, in place of its staged function, decides it.
	{`<elem att="2"/>`, "cvc-attribute"},
	// Two alternatives' children, and below two of the once alternative pair:
	// testing pair's start case true in place of particle == -1 decides both.
	{`<elem/><pair><x>1</x></pair>`, "cvc-complex-content"},
	{`<pair><x>1</x></pair><pair><x>2</x></pair>`, "cvc-complex-content"},
	{`<pair/>`, "cvc-complex-content"},
	{`<elem>x</elem>`, "cvc-complex-type"},
	{``, "cvc-complex-content"},
}

// nestValid and nestInvalid are nestRows' valid and invalid contents.
const nestValid, nestInvalid = 4, 6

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
// seam", codec.Decode called with branches, the WithBranches option of the
// sealed interface T is or holds, and reports whether decode decided doc.
func checkEntry[T any](t testing.TB, schema *xsd.Schema, decode func([]byte) (T, error), branches codec.Option, doc []byte) bool {
	t.Helper()
	got, err := decode(doc)
	if err != nil {
		var zero T
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
			t.Errorf("%q: the entry of %T answers (%+v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[T](schema, strict.New(), doc, branches)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: the entry of %T decides %#v, codec.Decode gives (%#v, %v)", doc, got, got, want, cerr)
	}
	return true
}

// entry is one declaration's entry under test: the local name of its
// document element, the attributes it carries, its rows, the counts of their
// valid and invalid contents, and check, which runs checkEntry on doc and
// names codec.Decode's outcome on it.
type entry struct {
	local, attrs   string
	rows           []contentRow
	valid, invalid int
	check          func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, whose sealed
// interface's branches the option branches gives.
func entryOf[T any](local, attrs string, decode func([]byte) (T, error), branches codec.Option, rows []contentRow, valid, invalid int) entry {
	return entry{local, attrs, rows, valid, invalid, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, branches)
		return checkEntry(t, schema, decode, branches, doc), codecOutcome(err)
	}}
}

// entries are the entries of choice content, in choices.xsd's order.
var entries = []entry{
	entryOf("pick", "", DecodePick, codec.WithBranches[Pick](PickA2{}, PickB{}, PickN{}), pickRows, pickValid, pickInvalid),
	entryOf("opt", "", DecodeOpt, codec.WithBranches[OptChoice](OptChoiceA{}, OptChoiceB{}), optRows, optValid, optInvalid),
	entryOf("tagged", "", DecodeTagged, codec.WithBranches[TaggedChoice](TaggedChoiceI{}), taggedRows, taggedValid, taggedInvalid),
	entryOf("tagged", ` k="v"`, DecodeTagged, codec.WithBranches[TaggedChoice](TaggedChoiceI{}), taggedKRows, taggedKValid, taggedKInvalid),
	entryOf("linked", ` id="x" to="x"`, DecodeLinked, codec.WithBranches[LinkedChoice](LinkedChoiceA{}), linkedRows, linkedValid, linkedInvalid),
	entryOf("linked", ` id="x" to="y"`, DecodeLinked, codec.WithBranches[LinkedChoice](LinkedChoiceA{}), linkedUnboundRows, linkedUnboundValid, linkedUnboundInvalid),
	entryOf("nest", "", DecodeNest, codec.WithBranches[Nest](NestElem{}, NestPair{}), nestRows, nestValid, nestInvalid),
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
		var decided, undecided int
		for _, row := range e.rows {
			doc := document(e.local, e.attrs, row.content)
			isDecided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			switch {
			case row.codec == "" && isDecided:
				decided++
			case row.codec == "":
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			case !isDecided:
				undecided++
			}
		}
		if decided != e.valid || undecided != e.invalid || len(e.rows) != e.valid+e.invalid {
			t.Errorf("%s: %d rows, %d valid decided and %d invalid undecided, want %d and %d", e.local, len(e.rows), decided, undecided, e.valid, e.invalid)
		}
		t.Logf("%s%s: %d valid rows decided of %d; %d invalid rows undecided of %d", e.local, e.attrs, decided, e.valid, undecided, e.invalid)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which
// checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, e.attrs, row.content))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
