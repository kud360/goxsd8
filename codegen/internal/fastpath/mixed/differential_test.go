package mixed

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's mixed.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("mixed.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:mixed, carries
// attributes, their source led by a space, "" for none, and holds content,
// binding the prefix q to a namespace no schema names and the prefix xsi.
func document(local, attributes, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:mixed" xmlns:q="urn:q" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"` + attributes + `>` + content + `</` + local + `>`)
}

// mRows are the contents of m, a, b?.
var mRows = []contentRow{
	{`x<a>1</a>y<b>t</b>z`, ""},
	// A regression row: it names no misreading.
	{`<a>1</a>`, ""},
	{`x`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
	{`x<b>t</b><a>1</a>`, "cvc-complex-content"},
	{`x<a>v</a>y`, "cvc-type"},
	{`x<a>1</a>y<a>2</a>`, "cvc-complex-content"},
	{`<a>1</a>p<!--c-->q<?p i?>r<![CDATA[<s>]]>t`, ""},
	{`p<!--c-->q<?p i?>r<![CDATA[<s>]]>t<a>1</a>`, ""},
	{`&lt;&amp;<a>1</a>&lt;&amp;`, ""},
	{"p\r\nq<a>1</a>p\r\nq", ""},
	{` <a>1</a> <b>t</b>&#10;`, ""},
	{`x<a>1</a>y<b></b>z`, ""},
}

// repsRows are reps' contents, a+, b?, whose Tails are each a's own.
var repsRows = []contentRow{
	{`x<a>1</a>y<a>2</a>z<a>3</a>w<b>t</b>v`, ""},
	{`x<b>t</b>`, "cvc-complex-content"},
}

// bothRows are both's contents, an all of a and b, whose Tails follow the
// document and not the fields.
var bothRows = []contentRow{
	{`x<b>t</b>y<a>1</a>z`, ""},
	{`x<a>1</a>y<b>t</b>z`, ""},
	{`x<a>1</a>y`, "cvc-complex-content"},
	{`x<a>1</a>y<a>2</a>z<b>t</b>w`, "cvc-complex-content"},
}

// bothOnceRows are bothOnce's contents, an optional all of a and b{1,2}, which
// text alone does not open.
var bothOnceRows = []contentRow{
	{`x`, ""},
	{``, ""},
	{`x<b>t</b>y<a>1</a>z<b>u</b>w`, ""},
	{`x<a>1</a>y`, "cvc-complex-content"},
}

// pickRows are pick's contents, a | c{1,2}.
var pickRows = []contentRow{
	{`x<c>1</c>y<c>2</c>z`, ""},
	{`x<a>1</a>y`, ""},
	{`x`, "cvc-complex-content"},
	{`x<a>1</a>y<c>1</c>`, "cvc-complex-content"},
}

// groupRows are group's contents, a | (b, c).
var groupRows = []contentRow{
	{`x<b>1</b>y<c>2</c>z`, ""},
	{`x<b>1</b>y`, "cvc-complex-content"},
}

// slottedRows are slotted's contents, (a, (b | c)) | d: the first fails where a
// Tail is written into a slot's branch once its interface holds the copy.
var slottedRows = []contentRow{
	{`x<a>1</a>y<c>2</c>z`, ""},
	{`x<a>1</a>y<b>t</b>z`, ""},
	{`x<d>1</d>y`, ""},
	{`x<a>1</a>y`, "cvc-complex-content"},
}

// wildRows are wild's contents, a | ##other, skip.
var wildRows = []contentRow{
	{`x<q:w k="v">i<q:v/>j</q:w>y`, ""},
	{`x<a>1</a>y`, ""},
	{`x<z/>y`, "cvc-complex-content"},
}

// strictRows are strict's contents, (a | any)+, strict.
var strictRows = []contentRow{
	{`x<a>1</a>y<n> 2 </n>z<g>3</g>w`, ""},
	{`x<n>v</n>y`, "cvc-type"},
	{`x<q:w/>y`, "cvc-assess-elt"},
}

// slotRows are slot's contents, a, (b | c{1,2}).
var slotRows = []contentRow{
	{`x<a>1</a>y<b>t</b>z`, ""},
	{`x<a>1</a>y<c>2</c>z<c>3</c>w`, ""},
	{`x<a>1</a>y`, "cvc-complex-content"},
}

// heldRows are held's contents, (a, b){1,2}, and heldOnceRows heldOnce's,
// (a, b)?.
var heldRows = []contentRow{
	{`x<a>1</a>y<b>1</b>z<a>2</a>u<b>2</b>v`, ""},
	{`x<a>1</a>y<b>1</b>z`, ""},
	{`x<a>1</a>y<b>1</b>z<a>2</a>u`, "cvc-complex-content"},
	{`x`, "cvc-complex-content"},
}
var heldOnceRows = []contentRow{
	{`x<a>1</a>y<b>1</b>z`, ""},
	{`x`, ""},
	{`x<a>1</a>y`, "cvc-complex-content"},
}

// heldChoiceRows are heldChoice's contents, (a | (b, c?))*.
var heldChoiceRows = []contentRow{
	{`x<a>1</a>y<b>t</b>z<c>2</c>w<b>u</b>v`, ""},
	{`x`, ""},
	{`x<c>1</c>y`, "cvc-complex-content"},
}

// flatRows are flat's contents, (a{1,2})*, and flatChoiceRows flatChoice's,
// (a{1,2} | b){1,3}.
var flatRows = []contentRow{
	{`x<a>1</a>y<a>2</a>z<a>3</a>w`, ""},
	{`x`, ""},
	{`x<b>t</b>y`, "cvc-complex-content"},
}
var flatChoiceRows = []contentRow{
	{`x<b>t</b>y<a>1</a>z<a>2</a>w`, ""},
	{`x<b>t</b>y<b>u</b>z<b>v</b>w<b>t</b>`, "cvc-complex-content"},
	{`x`, "cvc-complex-content"},
}

// nsRows are ns' contents, n of the mixed M in element-only content, and
// nsmRows nsm's, n{1,2} in mixed content.
var nsRows = []contentRow{
	{`<n>x<a>1</a>y<b>t</b>z</n>`, ""},
	{` <n>x<a>1</a></n> `, ""},
	{`x<n><a>1</a></n>`, "cvc-complex-type"},
	{`<n><a>1</a></n>x`, "cvc-complex-type"},
	{`<n>x</n>`, "cvc-complex-content"},
}
var nsmRows = []contentRow{
	{`p<n>x<a>1</a>y</n>q<n><a>2</a></n>r`, ""},
	{`p<n>x</n>q`, "cvc-complex-content"},
}

// nestsRows are nests' contents, a child of each content model but M's.
var nestsRows = []contentRow{
	{`<p>x<c>1</c>y<c>2</c>z</p><h>x<a>1</a>y<b>t</b>z<a>2</a>u<b>v</b>w</h><c>x<b>t</b>y<c>1</c>z<a>2</a>w</c><f>x<a>1</a>y<a>2</a>z</f>`, ""},
	{`<c>x</c><f>x</f>`, ""},
	{`<p>x</p>`, "cvc-complex-content"},
	{`<h>x<a>1</a>y</h>`, "cvc-complex-content"},
	{`x<f/>`, "cvc-complex-type"},
}

// deepRows are deep's contents, an element-only v in mixed content holding n.
var deepRows = []contentRow{
	{`x<v> <n>y<a>1</a>z</n> </v>w`, ""},
	{`x<v>u<n>y<a>1</a>z</n></v>w`, "cvc-complex-type"},
}

// nilRows are nil's contents on a document element not nilled, and nilledRows
// those of a nilled one.
var nilRows = []contentRow{
	{`x<a>1</a>y<b>t</b>z`, ""},
	{`x`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
}
var nilledRows = []contentRow{
	{``, ""},
	{`<!--c-->`, ""},
	{`x`, "cvc-elt"},
	{` `, "cvc-elt"},
	{`<a>1</a>`, "cvc-elt"},
}

// nilHoldsRows are nilHolds' contents, a nillable i of xs:int and n of M.
var nilHoldsRows = []contentRow{
	{`x<i>1</i>y<n>u<a>1</a>v</n>z<n xsi:nil="true"/>w`, ""},
	{`x<i xsi:nil="true"/>y<n xsi:nil="false"><a>1</a></n>z`, ""},
	{`x<n xsi:nil="true">y</n>`, "cvc-elt"},
	{`x<i/>`, "cvc-type"},
}

// idsRows are ids' contents, i of xs:ID and r of xs:IDREF.
var idsRows = []contentRow{
	{`x<i>k</i>y<r>k</r>z`, ""},
	{`x<r>j</r>y`, "cvc-id"},
}

// freeRows are free's contents, a among children of ##other, skip, and endRows
// end's, a{1,2} ahead of children of any name, skip.
var freeRows = []contentRow{
	{`x<w xmlns="urn:o">i</w>y<a>1</a>z<w xmlns="urn:o"/>v`, ""},
	{`x<w xmlns="urn:o"/>y`, "cvc-complex-content"},
}
var endRows = []contentRow{
	{`x<a>1</a>y<a>2</a>z<q:w/>u<a>v</a>w`, ""},
	{`x<q:w/>y<a>1</a>`, "cvc-complex-content"},
}

// openNestRows are openNest's contents, f of free's type and e of end's.
var openNestRows = []contentRow{
	{`<f>x<q:w/>y<a>1</a>z<q:w>u</q:w>v</f><e>x<a>1</a>y<q:w/>z</e>`, ""},
	{`<f>x<q:w/>y</f>`, "cvc-complex-content"},
}

// uniqRows are uniq's contents, a+ under a unique; uniqNilRows uniqNil's, a's
// of a nillable n?; and uniqHeldRows uniqHeld's, (a, b){1,2}.
var uniqRows = []contentRow{
	{`x<a>1</a>y<a>2</a>z`, ""},
	{`x<a>1</a>y<a>01</a>z`, "cvc-identity-constraint"},
}
var uniqNilRows = []contentRow{
	{`x`, ""},
	{`x<n xsi:nil="true"/>y`, ""},
	{`x<n>u<a>1</a>v<a>2</a>w</n>y`, ""},
	{`x<n>u<a>1</a>v<a>01</a>w</n>y`, "cvc-identity-constraint"},
}
var uniqHeldRows = []contentRow{
	{`x<a>1</a>y<b>t</b>z<a>2</a>u<b>t</b>v`, ""},
	{`x<a>1</a>y<b>t</b>z<a>01</a>u<b>t</b>v`, "cvc-identity-constraint"},
}

// keyedRows are keyed's contents, n+ of M keyed by a and nillable references r*.
var keyedRows = []contentRow{
	{`x<n>u<a>1</a></n>y<n><a>2</a></n>z<r>2</r>w<r xsi:nil="true"/>v`, ""},
	{`x<n><a>1</a></n>y<n><a>1</a></n>`, "cvc-identity-constraint"},
	{`x<n><a>1</a></n>y<r>3</r>z`, "cvc-identity-constraint"},
}

// kindsRows are kinds' contents, an optional child of each kind of type.
var kindsRows = []contentRow{
	{`x<text>1</text>y`, ""},
	{`x<h>i<a>1</a>j</h>y`, ""},
	{`x<gm>i<a>1</a>j</gm>y`, ""},
	{`x<n>1</n>y<d>2001-01-01</d>z<day>2001-01-02Z</day>w`, ""},
	{`x<u>true</u>y<r k="v">i<q:w/>j</r>z<any>i<q:w/>j</any>w`, ""},
	{`x<s><b>t</b></s>y<z/>z<q>q:v</q>w<v k="1">2</v>v`, ""},
	{`x<s>i<b>t</b></s>y`, "cvc-complex-type"},
}

// attrsRows are attrs' contents, a?, on a document element of k and others.
var attrsRows = []contentRow{
	{`x<a>1</a>y`, ""},
	{`x`, ""},
}

// kRows are k's contents, a?, whose default "ab" Text does not take, and
// kNestRows kNest's, k of it and a nillable l.
var kRows = []contentRow{
	{``, ""},
	{`q`, ""},
	{`q<a>1</a>r`, ""},
	{`<a>1</a>`, ""},
}
var kNestRows = []contentRow{
	{`<k/><l/>`, ""},
	{`<k>q<a>1</a></k><l>q</l>`, ""},
	{`<l xsi:nil="true"/>`, ""},
	{`<l xsi:nil="true">ab</l>`, "cvc-elt"},
}

// voidRows are void's contents, which hold no child, and noneRows none's, v of
// its type, whose decode function binds no name nothing in it would read: the
// package compiles only so.
var voidRows = []contentRow{
	{`x<!--c-->y`, ""},
	{`x<gone>1</gone>`, "cvc-elt"},
}
var noneRows = []contentRow{
	{`<v>x</v>`, ""},
	{`<v>x<gone>1</gone></v>`, "cvc-elt"},
}

// listsRows are lists' contents, a, b?, c*, nums?, feasts?, days{0,2}, l?, s?,
// each a list, on a document element of a use that is one.
var listsRows = []contentRow{
	{`x<a>1 2</a>y<b>2001-01-01 2001-01-02Z</b>z`, ""},
	{`x<a/>y<b> </b>z<c/>w`, ""},
	{`x<a>1</a>y<c>2001-01-01</c>z<c>2001-01-02 2001-01-03</c>w`, ""},
	{`x<a>1</a>y<nums>3 4</nums>z<feasts>2001-01-01 2001-01-02</feasts>w`, ""},
	{`x<a>1</a>y<days>2001-01-01</days>z<moreDays>2001-01-02 2001-01-03</moreDays>w`, ""},
	{`x<a>1</a>y<l>2001-01-01</l>z`, ""},
	{`x<a>1</a>y<l xsi:nil="true"/>z<s/>w`, ""},
	{`x<a>1</a>y<s>2001-01-03</s>z`, ""},
	{`x<a>1 v</a>y`, "cvc-type"},
	{`x<a>1</a>y<b>2001-01-01 v</b>z`, "cvc-type"},
	{`x`, "cvc-complex-content"},
}

// listPicksRows are listPicks' contents, (a | (b, (c | d{1,2})))+, each a list,
// and listHeldRows listHeld's, n of the mixed (a, b?){1,2}.
var listPicksRows = []contentRow{
	{`x<a>2001-01-01 2001-01-02</a>y<b>1 2</b>z<c>2001-01-03</c>w`, ""},
	{`x<b>1</b>y<d>2001-01-01</d>z<d>2001-01-02 2001-01-03</d>w<a/>v`, ""},
	{`x<b>1</b>y`, "cvc-complex-content"},
}
var listHeldRows = []contentRow{
	{`p<n>x<a>2001-01-01</a>y<b>1 2</b>z<a>2001-01-02 2001-01-03</a>w</n>q`, ""},
	{`p<n>x</n>q`, "cvc-complex-content"},
}

// listIdsRows are listIds' contents, i of a list of xs:ID and r of xs:IDREFS.
var listIdsRows = []contentRow{
	{`x<i>k l</i>y<r>l k</r>z`, ""},
	{`x<i>k</i>y<r>k j</r>z`, "cvc-id"},
	{`x<i>k k</i>y`, ""},
	{`x<r>j</r>y`, "cvc-id"},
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
// seam", codec.Decode called with options, and reports whether decode decided
// doc.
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
		t.Errorf("%q: the entry of %T decides %+v, codec.Decode gives (%+v, %v)", doc, got, got, want, cerr)
	}
	return true
}

// entry is one declaration's entry under test: the local name of its document
// element; attributes, those that element carries, as document takes them; its
// rows; and check, which runs checkEntry on doc and names codec.Decode's
// outcome on it.
type entry struct {
	local      string
	attributes string
	rows       []contentRow
	check      func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with options.
func entryOf[T any](local, attributes string, decode func([]byte) (T, error), rows []contentRow, options ...codec.Option) entry {
	return entry{local, attributes, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// arms are the codec.WithBranches of the instantiation of Nillable over T and A.
func arms[T, A any]() codec.Option {
	return codec.WithBranches[Nillable[T, A]](Nilled[T, A]{}, Content[T, A]{})
}

// xsiNil is the attribute of a nilled document element, as document takes it.
const xsiNil = ` xsi:nil="true"`

// The codec.WithBranches of the choices more than one entry reaches.
var (
	pickBranches  = codec.WithBranches[PickChoice](PickChoiceA{}, PickChoiceC{})
	heldBranches  = codec.WithBranches[HeldChoiceChoice](HeldChoiceChoiceA{}, HeldChoiceChoiceSequence{})
	flatBranches  = codec.WithBranches[FlatSequence](FlatSequenceA{})
	groupBranches = codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupGm{})
)

// entries are the entries of each type of mixed content, or holding one, in
// mixed.xsd's order.
var entries = []entry{
	entryOf("m", "", DecodeM, mRows),
	entryOf("reps", "", DecodeReps, repsRows),
	entryOf("both", "", DecodeBoth, bothRows),
	entryOf("bothOnce", "", DecodeBothOnce, bothOnceRows),
	entryOf("pick", "", DecodePick, pickRows, pickBranches),
	entryOf("group", "", DecodeGroup, groupRows, codec.WithBranches[GroupChoice](GroupChoiceA{}, GroupChoiceSequence{})),
	entryOf("slotted", "", DecodeSlotted, slottedRows, codec.WithBranches[SlottedChoice](SlottedChoiceSequence{}, SlottedChoiceD{}), codec.WithBranches[SlottedChoiceChoice](SlottedChoiceChoiceB{}, SlottedChoiceChoiceC{})),
	entryOf("wild", "", DecodeWild, wildRows, codec.WithBranches[WildChoice](WildChoiceA{}, WildChoiceAny{})),
	entryOf("strict", "", DecodeStrict, strictRows, codec.WithBranches[StrictChoice](StrictChoiceA{}, StrictChoiceAny{})),
	entryOf("slot", "", DecodeSlot, slotRows, codec.WithBranches[SlotChoice](SlotChoiceB{}, SlotChoiceC{})),
	entryOf("held", "", DecodeHeld, heldRows),
	entryOf("heldOnce", "", DecodeHeldOnce, heldOnceRows),
	entryOf("heldChoice", "", DecodeHeldChoice, heldChoiceRows, heldBranches),
	entryOf("flat", "", DecodeFlat, flatRows, flatBranches),
	entryOf("flatChoice", "", DecodeFlatChoice, flatChoiceRows, codec.WithBranches[FlatChoiceChoice](FlatChoiceChoiceA{}, FlatChoiceChoiceB{})),
	entryOf("ns", "", DecodeNs, nsRows),
	entryOf("nsm", "", DecodeNsm, nsmRows),
	entryOf("nests", "", DecodeNests, nestsRows, pickBranches, heldBranches, flatBranches),
	entryOf("deep", "", DecodeDeep, deepRows),
	entryOf("nil", ` k="1"`, DecodeNil, nilRows, arms[Nil, NilAttributes]()),
	entryOf("nil", xsiNil+` k="1"`, DecodeNil, nilledRows, arms[Nil, NilAttributes]()),
	entryOf("nilHolds", "", DecodeNilHolds, nilHoldsRows, arms[int32, struct{}](), arms[M2, struct{}]()),
	entryOf("ids", "", DecodeIds, idsRows),
	entryOf("free", "", DecodeFree, freeRows),
	entryOf("end", "", DecodeEnd, endRows),
	entryOf("openNest", "", DecodeOpenNest, openNestRows),
	entryOf("uniq", "", DecodeUniq, uniqRows),
	entryOf("uniqNil", "", DecodeUniqNil, uniqNilRows, arms[UniqNilN, struct{}]()),
	entryOf("uniqHeld", "", DecodeUniqHeld, uniqHeldRows),
	entryOf("keyed", "", DecodeKeyed, keyedRows, arms[int32, struct{}]()),
	entryOf("kinds", "", DecodeKinds, kindsRows, groupBranches, codec.WithBranches[UUnion](UUnionInt(0), UUnionBoolean(false)), codec.WithBranches[S](SA{}, SB{})),
	entryOf("attrs", ` k="1" q:l="v"`, DecodeAttrs, attrsRows),
	entryOf("void", "", DecodeVoid, voidRows),
	entryOf("none", "", DecodeNone, noneRows),
	entryOf("k", "", DecodeK, kRows),
	entryOf("nilK", "", DecodeNilK, kRows, arms[NilK, struct{}]()),
	entryOf("nilK", xsiNil, DecodeNilK, nilledRows, arms[NilK, struct{}]()),
	entryOf("kNest", "", DecodeKNest, kNestRows, arms[K2, struct{}]()),
	entryOf("lists", ` k="2001-01-01 2001-01-02"`, DecodeLists, listsRows, codec.WithBranches[DaysSubstitutionGroup](DaysSubstitutionGroupDays{}, DaysSubstitutionGroupMoreDays{}), arms[[]Date, struct{}]()),
	entryOf("listPicks", "", DecodeListPicks, listPicksRows, codec.WithBranches[ListPicksChoice](ListPicksChoiceA{}, ListPicksChoiceSequence{}), codec.WithBranches[ListPicksChoiceChoice](ListPicksChoiceChoiceC{}, ListPicksChoiceChoiceD{})),
	entryOf("listHeld", "", DecodeListHeld, listHeldRows),
	entryOf("listIds", "", DecodeListIds, listIdsRows),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows: each row's codec outcome is codec.Decode's, each valid document is
// decided to codec.Decode's value and each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for _, row := range e.rows {
			doc := document(e.local, e.attributes, row.content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if decided != (row.codec == "") {
				t.Errorf("%q: %s's entry decides it: %t; the row's outcome is %q", doc, e.local, decided, row.codec)
			}
		}
	}
}

// letters are the children TestDecodeWords strings together, each name a
// particle of some entry's content and one of no declaration.
var letters = []string{`<a>1</a>`, `<b>1</b>`, `<c>2</c>`, `<d>3</d>`, `<n>4</n>`, `<q:x>i</q:x>`}

// words returns every string of at most n of letters, each behind character
// data no other gap of it holds, and the last ahead of such too.
func words(n int) []string {
	all, last := []string{"0"}, []string{"0"}
	for i := range n {
		var next []string
		for _, w := range last {
			for _, l := range letters {
				next = append(next, w+l+strconv.Itoa(i+1))
			}
		}
		all, last = append(all, next...), next
	}
	return all
}

// TestDecodeWords holds each entry to codec.Decode over every word of at most
// three letters: none decides a document codec.Decode charges, or to another
// value, or leaves undecided one codec.Decode decodes.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		decodes := 0
		for _, word := range words(3) {
			doc := document(e.local, e.attributes, word)
			decided, outcome := e.check(t, schema, doc)
			if outcome != "" {
				continue
			}
			decodes++
			if !decided {
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			}
		}
		t.Logf("%s: codec.Decode decodes %d words", e.local, decodes)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which checkEntry
// accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, e.attributes, row.content))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
