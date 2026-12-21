package uniques

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's uniques.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("uniques.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:uniques, holds
// content: local is its name, followed, where its start tag carries
// attributes, by a space and their specifications.
func document(local, content string) []byte {
	name, _, _ := strings.Cut(local, " ")
	return []byte(`<` + local + ` xmlns="urn:uniques">` + content + `</` + name + `>`)
}

// uRows are u's contents, item+, each of itemT with the optional use id of
// xs:string, under the unique ids over u:item and @id. Each guard row's
// comment names the mutation of the committed xsd_fast_gen.go it fails
// under.
var uRows = []contentRow{
	// Distinct ids: returning errUndecided from DecodeU's unique0 stage for
	// every item that holds an id leaves this row, the next and the fourth
	// undecided.
	{`<item id="a"/><item id="b"/>`, ""},
	{`<item id="a"/>`, ""},
	// Items with no id, which codegen's doc "The Emitter seam" skips for a
	// unique as its paragraph on uniques, keys and keyrefs states: keying unique0 by
	// the pointer t1.Id, nil included, in place of skipping a nil one, leaves
	// the first undecided and decides the two rows of a shared id below.
	{`<item/><item/>`, ""},
	{`<item id="a"/><item/>`, ""},
	// Two members sharing a key-sequence (clause 4.1): deleting DecodeU's
	// unique0 stage decides both.
	{`<item id="a"/><item id="a"/>`, "cvc-identity-constraint"},
	{`<item id="a"/><item id="b"/><item id="a"/>`, "cvc-identity-constraint"},
}

// uValid and uInvalid are uRows' valid and invalid contents.
const uValid, uInvalid = 4, 2

// intsRows are ints' contents, item+, each of intT with the optional use n
// of xs:int, under the unique ns over u:item and @n, compared in xs:int's
// value space.
var intsRows = []contentRow{
	{`<item n="1"/><item n="2"/>`, ""},
	// Lexically distinct, equal in value (clause 4.1): keying unique0 by each
	// n as the Reader reports it, in place of its int32, decides each.
	{`<item n="1"/><item n="01"/>`, "cvc-identity-constraint"},
	{`<item n="+1"/><item n=" 1 "/>`, "cvc-identity-constraint"},
	{`<item n="-0"/><item n="0"/>`, "cvc-identity-constraint"},
}

// intsValid and intsInvalid are intsRows' valid and invalid contents.
const intsValid, intsInvalid = 1, 3

// tokensRows are tokens' contents, item+, each of tokenT with the optional
// use t of xs:token, under the unique ts over u:item and @t, compared after
// t's whiteSpace collapse.
var tokensRows = []contentRow{
	{`<item t="a"/><item t="b"/>`, ""},
	{`<item t="a b"/><item t="ab"/>`, ""},
	// Equal once collapsed (rf-whiteSpace, clause 4.1): keying unique0 by
	// the attribute's value as the Reader reports it decides each.
	{`<item t="a"/><item t=" a "/>`, "cvc-identity-constraint"},
	{`<item t="a b"/><item t="a  b"/>`, "cvc-identity-constraint"},
}

// tokensValid and tokensInvalid are tokensRows' valid and invalid contents.
const tokensValid, tokensInvalid = 2, 2

// pairsRows are pairs' contents, p+, each of pairT, a of xs:int then an
// optional b of xs:string, under the unique ab over u:p and the two fields
// u:a and u:b.
var pairsRows = []contentRow{
	// Equal in one field alone: keying unique0 by the first member alone
	// leaves it undecided.
	{`<p><a>1</a><b>x</b></p><p><a>1</a><b>y</b></p>`, ""},
	{`<p><a>1</a><b>x</b></p><p><a>2</a><b>x</b></p>`, ""},
	// A p with no b, skipped as an item with no id is in uRows: testing t1.B
	// for nil no more, the stage reading *t1.B, panics on it.
	{`<p><a>1</a></p><p><a>1</a></p>`, ""},
	{`<p><a>1</a><b>x</b></p><p><a>1</a></p>`, ""},
	// Both fields equal (clause 4.1): deleting DecodePairs' unique0 stage
	// decides it.
	{`<p><a>1</a><b>x</b></p><p><a>01</a><b>x</b></p>`, "cvc-identity-constraint"},
}

// pairsValid and pairsInvalid are pairsRows' valid and invalid contents.
const pairsValid, pairsInvalid = 4, 1

// deepRows are deep's contents, g+, each of groupT, e* of xs:int, under the
// unique es over u:g/u:e, two levels down, and its own value.
var deepRows = []contentRow{
	{`<g><e>1</e><e>2</e></g><g><e>3</e></g>`, ""},
	{`<g/><g/>`, ""},
	// Two e in one g, and in two (clause 4.1): ranging over the first g
	// alone, in place of each, decides the second, and deleting
	// DecodeDeep's unique0 stage both.
	{`<g><e>1</e><e>1</e></g>`, "cvc-identity-constraint"},
	{`<g><e>1</e></g><g><e>2</e><e>1</e></g>`, "cvc-identity-constraint"},
}

// deepValid and deepInvalid are deepRows' valid and invalid contents.
const deepValid, deepInvalid = 2, 2

// optRows are opt's contents, a? then num?, a local xs:int and an <element
// ref> to num, of xs:int, under the unique either over u:a|u:num and its own
// value: two particles, so two elements, the selector selects.
var optRows = []contentRow{
	{`<a>1</a><num>2</num>`, ""},
	{`<a>1</a>`, ""},
	{`<num>1</num>`, ""},
	{``, ""},
	// a and num equal (clause 4.1): deleting DecodeOpt's num test decides
	// it.
	{`<a>1</a><num>01</num>`, "cvc-identity-constraint"},
}

// optValid and optInvalid are optRows' valid and invalid contents.
const optValid, optInvalid = 4, 1

// partRows are part's contents, x+ then y*, x of itemT and y of intT, under
// the unique xs over u:x|u:y and @id, which no y has: a y is skipped, as
// codegen's doc "The Emitter seam" states in its paragraph on uniques, keys
// and keyrefs.
var partRows = []contentRow{
	{`<x id="a"/><y n="1"/><y n="1"/>`, ""},
	{`<x id="a"/><x id="b"/><y/>`, ""},
	// Two x of one id (clause 4.1): deleting DecodePart's unique0 stage
	// decides it.
	{`<x id="a"/><x id="a"/><y n="1"/>`, "cvc-identity-constraint"},
}

// partValid and partInvalid are partRows' valid and invalid contents.
const partValid, partInvalid = 2, 1

// noneRows are none's contents, item+ of itemT, under the unique nothing
// over u:item and @n, which itemT does not declare: every item is skipped,
// as partRows' y is, so equal ids break nothing.
var noneRows = []contentRow{
	{`<item id="a"/><item id="a"/>`, ""},
	{`<item/>`, ""},
}

// noneValid and noneInvalid are noneRows' valid and invalid contents.
const noneValid, noneInvalid = 2, 0

// innerRows are inner's contents, an xs:string under the unique self over
// itself: one target, which no other can share a key-sequence with.
var innerRows = []contentRow{
	{`x`, ""},
	{``, ""},
}

// innerValid and innerInvalid are innerRows' valid and invalid contents.
const innerValid, innerInvalid = 2, 0

// keyedRows are keyed's contents, u's under the key k in place of the
// unique ids: an item with no id is in the target node set and not the
// qualified node set (cvc-identity-constraint clause 4.2.1).
var keyedRows = []contentRow{
	{`<item id="a"/><item id="b"/>`, ""},
	{`<item id="a"/>`, ""},
	// An item with no id beside one with an id, site (iii): skipping the
	// item, as DecodeU does, in place of returning errUndecided decides it.
	{`<item id="a"/><item/>`, "cvc-identity-constraint"},
	{`<item/>`, "cvc-identity-constraint"},
	// Two members sharing a key-sequence (clause 4.2.2): deleting
	// DecodeKeyed's unique0 test decides it.
	{`<item id="a"/><item id="a"/>`, "cvc-identity-constraint"},
}

// keyedValid and keyedInvalid are keyedRows' valid and invalid contents.
const keyedValid, keyedInvalid = 2, 3

// oneRows are one's contents, one item of itemT, under the key oneKey over
// u:item and @id: one target, which no document holds two of.
var oneRows = []contentRow{
	{`<item id="a"/>`, ""},
	// The item with no id, site (i): giving a key no stage where a
	// document holds at most one target, as a unique has none, decides it.
	{`<item/>`, "cvc-identity-constraint"},
}

// oneValid and oneInvalid are oneRows' valid and invalid contents.
const oneValid, oneInvalid = 1, 1

// uoneRows are uone's contents, one's under the unique oneUnique: an item
// with no id is no member of the qualified node set, which a unique allows.
var uoneRows = []contentRow{
	{`<item id="a"/>`, ""},
	// Giving a unique the stage oneRows' item with no id meets leaves it
	// undecided.
	{`<item/>`, ""},
}

// uoneValid and uoneInvalid are uoneRows' valid and invalid contents.
const uoneValid, uoneInvalid = 2, 0

// kpartRows are kpart's contents, part's under the key xsKey: a y, which has
// no @id, is in the target node set and never in the qualified node set.
var kpartRows = []contentRow{
	{`<x id="a"/><x id="b"/>`, ""},
	// A y, site (ii): dropping the target y at generation time, as a unique
	// does, decides it.
	{`<x id="a"/><y n="1"/>`, "cvc-identity-constraint"},
	{`<x id="a"/><x id="a"/>`, "cvc-identity-constraint"},
}

// kpartValid and kpartInvalid are kpartRows' valid and invalid contents.
const kpartValid, kpartInvalid = 1, 2

// kdeepRows are kdeep's contents, g* of heldT, each holding one e of xs:int,
// under the key esKey over u:g/u:e and @id, which no e has.
var kdeepRows = []contentRow{
	{``, ""},
	{`<g><e>1</e></g>`, "cvc-identity-constraint"},
}

// kdeepValid and kdeepInvalid are kdeepRows' valid and invalid contents.
const kdeepValid, kdeepInvalid = 1, 1

// keRows are the contents of a ke with no @a, an empty element under the key
// aKey over itself and its optional @a, and keaRows those of one whose @a is
// x.
var keRows = []contentRow{
	// The ke with no @a, site (iv): DecodeKe rendering no stage, as
	// emptyContentEntry did for a unique, decides it.
	{``, "cvc-identity-constraint"},
}
var keaRows = []contentRow{
	{``, ""},
}

// keValid, keInvalid, keaValid and keaInvalid are keRows' and keaRows'
// valid and invalid contents.
const keValid, keInvalid, keaValid, keaInvalid = 0, 1, 1, 0

// kintRows are kint's contents, an xs:int under the key selfKey over itself:
// one target, whose field every document fills.
var kintRows = []contentRow{
	{`5`, ""},
	{` -7 `, ""},
}

// kintValid and kintInvalid are kintRows' valid and invalid contents.
const kintValid, kintInvalid = 2, 0

// kabRows are kab's contents, one a then one b, each of itemT, under the
// key abKey over u:a|u:b and @id: two targets every document holds.
var kabRows = []contentRow{
	{`<a id="1"/><b id="2"/>`, ""},
	{`<a id="1"/><b/>`, "cvc-identity-constraint"},
	{`<a id="1"/><b id="1"/>`, "cvc-identity-constraint"},
}

// kabValid and kabInvalid are kabRows' valid and invalid contents.
const kabValid, kabInvalid = 1, 2

// inwardRows are inward's contents, g+, each of hostT, h* of itemT, under the
// unique hs over u:g/u:h, a second level of nested type, and its @id.
var inwardRows = []contentRow{
	{`<g><h id="a"/><h id="b"/></g><g><h id="c"/></g>`, ""},
	{`<g><h/><h/></g><g/>`, ""},
	// Two h of one id in one g, and in two (clause 4.1): ranging over the
	// first g alone, in place of each, decides the second, and deleting
	// DecodeInward's unique0 stage both.
	{`<g><h id="a"/><h id="a"/></g>`, "cvc-identity-constraint"},
	{`<g><h id="a"/></g><g><h id="b"/><h id="a"/></g>`, "cvc-identity-constraint"},
}

// inwardValid and inwardInvalid are inwardRows' valid and invalid contents.
const inwardValid, inwardInvalid = 2, 2

// acrossRows are across's contents, g+, each of farT, h? of pairT, a of xs:int
// then an optional b of xs:string, under the unique gs over u:g and u:h/u:b,
// whose path steps through two optional particles.
var acrossRows = []contentRow{
	{`<g><h><a>1</a><b>x</b></h></g><g><h><a>1</a><b>y</b></h></g>`, ""},
	// A g with no h, and one whose h has no b, both skipped: testing t1.H for
	// nil no more in DecodeAcross's unique0 stage panics on it.
	{`<g/><g/>`, ""},
	{`<g><h><a>1</a></h></g><g><h><a>1</a></h></g>`, ""},
	// Two g of one u:h/u:b (clause 4.1): deleting DecodeAcross's unique0
	// stage decides it.
	{`<g><h><a>1</a><b>x</b></h></g><g/><g><h><a>2</a><b>x</b></h></g>`, "cvc-identity-constraint"},
}

// acrossValid and acrossInvalid are acrossRows' valid and invalid contents.
const acrossValid, acrossInvalid = 3, 1

// kinwardRows are kinward's contents, inward's under the key hsKey in place of
// the unique hs.
var kinwardRows = []contentRow{
	{`<g><h id="a"/><h id="b"/></g>`, ""},
	{`<g/>`, ""},
	// An h with no id (clause 4.2.1): skipping it, as DecodeInward does,
	// decides it.
	{`<g><h id="a"/><h/></g>`, "cvc-identity-constraint"},
	{`<g><h id="a"/></g><g><h id="a"/></g>`, "cvc-identity-constraint"},
}

// kinwardValid and kinwardInvalid are kinwardRows' valid and invalid
// contents.
const kinwardValid, kinwardInvalid = 2, 2

// kacrossRows are kacross's contents, g? of nearT, h? of itemT, under the key
// farKey over the document element itself and u:g/u:h/@id, a node absent
// where any of the three is (clause 4.2.1): dropping the nil test of v.G.H
// from DecodeKacross's stage panics on the third row, and deleting the stage
// decides the last three.
var kacrossRows = []contentRow{
	{`<g><h id="a"/></g>`, ""},
	{``, "cvc-identity-constraint"},
	{`<g/>`, "cvc-identity-constraint"},
	{`<g><h/></g>`, "cvc-identity-constraint"},
}

// kacrossValid and kacrossInvalid are kacrossRows' valid and invalid
// contents.
const kacrossValid, kacrossInvalid = 1, 3

// krefRows are kref's contents, item+ of itemT under the key kk over u:item
// and @id, then ref* of refT, whose optional @to of xs:string the keyref kkr
// over u:ref refers to kk by.
var krefRows = []contentRow{
	{`<item id="a"/><item id="b"/><ref to="b"/><ref to="a"/>`, ""},
	{`<item id="a"/>`, ""},
	// A ref with no @to, no member of kkr's qualified node set: skipping it
	// no more, as DecodeKref's key stage does an item with no @id, leaves it
	// undecided.
	{`<item id="a"/><ref/>`, ""},
	// A ref whose @to no item's @id equals (clause 4.3): rendering no keyrefStage
	// for kkr decides both.
	{`<item id="a"/><ref to="b"/>`, "cvc-identity-constraint"},
	{`<item id="a"/><ref to="a"/><ref to="c"/>`, "cvc-identity-constraint"},
}

// krefValid and krefInvalid are krefRows' valid and invalid contents.
const krefValid, krefInvalid = 3, 2

// urefRows are uref's contents, one item of itemT under the unique uk over
// u:item and @id, then ref+ of refT under the keyref ukr to uk: uk's one
// target has no stage of its own, and the keyref's needs its table.
var urefRows = []contentRow{
	{`<item id="a"/><ref to="a"/><ref to="a"/>`, ""},
	{`<item/><ref/>`, ""},
	// A ref whose @to the item's @id is not, and one where the item has no
	// @id, which leaves uk's node table empty (clause 4.3): giving uk no stage
	// where no second item can share its key-sequence decides both.
	{`<item id="a"/><ref to="b"/>`, "cvc-identity-constraint"},
	{`<item/><ref to="a"/>`, "cvc-identity-constraint"},
}

// urefValid and urefInvalid are urefRows' valid and invalid contents.
const urefValid, urefInvalid = 2, 2

// kfirstRows are kfirst's contents, item+ then ref*, each of twoT, @id of
// xs:string and @n of xs:int, under the key fk over u:item, @id and @n, and
// the keyref fkr to it over u:ref, listed before fk.
var kfirstRows = []contentRow{
	// Equal in xs:int's value space, not lexically.
	{`<item id="a" n="1"/><ref id="a" n="01"/>`, ""},
	// A ref with no @n, no member of fkr's qualified node set.
	{`<item id="a" n="1"/><ref id="b"/>`, ""},
	// Equal in one member alone (clause 4.3): keying fkr's lookup by its
	// first member alone decides the first, and by its second alone the
	// second.
	{`<item id="a" n="1"/><ref id="a" n="2"/>`, "cvc-identity-constraint"},
	{`<item id="a" n="1"/><ref id="b" n="1"/>`, "cvc-identity-constraint"},
}

// kfirstValid and kfirstInvalid are kfirstRows' valid and invalid contents.
const kfirstValid, kfirstInvalid = 2, 2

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
// document element, its rows, the counts of their valid and invalid
// contents, and check, which runs checkEntry on doc and names codec.Decode's
// outcome on it.
type entry struct {
	local          string
	rows           []contentRow
	valid, invalid int
	check          func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, valid, invalid int) entry {
	return entry{local, rows, valid, invalid, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc)
		return checkEntry(t, schema, decode, doc), codecOutcome(err)
	}}
}

// entries are the entries uniques.xsd's declarations get, in its order.
var entries = []entry{
	entryOf("u", DecodeU, uRows, uValid, uInvalid),
	entryOf("ints", DecodeInts, intsRows, intsValid, intsInvalid),
	entryOf("tokens", DecodeTokens, tokensRows, tokensValid, tokensInvalid),
	entryOf("pairs", DecodePairs, pairsRows, pairsValid, pairsInvalid),
	entryOf("deep", DecodeDeep, deepRows, deepValid, deepInvalid),
	entryOf("opt", DecodeOpt, optRows, optValid, optInvalid),
	entryOf("part", DecodePart, partRows, partValid, partInvalid),
	entryOf("none", DecodeNone, noneRows, noneValid, noneInvalid),
	entryOf("inner", DecodeInner, innerRows, innerValid, innerInvalid),
	entryOf("keyed", DecodeKeyed, keyedRows, keyedValid, keyedInvalid),
	entryOf("one", DecodeOne, oneRows, oneValid, oneInvalid),
	entryOf("uone", DecodeUone, uoneRows, uoneValid, uoneInvalid),
	entryOf("kpart", DecodeKpart, kpartRows, kpartValid, kpartInvalid),
	entryOf("kdeep", DecodeKdeep, kdeepRows, kdeepValid, kdeepInvalid),
	entryOf("ke", DecodeKe, keRows, keValid, keInvalid),
	entryOf(`ke a="x"`, DecodeKe, keaRows, keaValid, keaInvalid),
	entryOf("kint", DecodeKint, kintRows, kintValid, kintInvalid),
	entryOf("kab", DecodeKab, kabRows, kabValid, kabInvalid),
	entryOf("inward", DecodeInward, inwardRows, inwardValid, inwardInvalid),
	entryOf("across", DecodeAcross, acrossRows, acrossValid, acrossInvalid),
	entryOf("kinward", DecodeKinward, kinwardRows, kinwardValid, kinwardInvalid),
	entryOf("kacross", DecodeKacross, kacrossRows, kacrossValid, kacrossInvalid),
	entryOf("kref", DecodeKref, krefRows, krefValid, krefInvalid),
	entryOf("uref", DecodeUref, urefRows, urefValid, urefInvalid),
	entryOf("kfirst", DecodeKfirst, kfirstRows, kfirstValid, kfirstInvalid),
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
			doc := document(e.local, row.content)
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
		t.Logf("%s: %d valid rows decided of %d; %d invalid rows undecided of %d", e.local, decided, e.valid, undecided, e.invalid)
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

// TestAppendKint holds AppendKint, which kint's key over itself, a stage the
// DecodeN of no simple root renders, leaves its declaration, to codec: each
// document it appends codec.Decode decodes to the value appended.
func TestAppendKint(t *testing.T) {
	schema := parseSchema(t)
	for _, v := range []Kint{0, 5, -2147483648, 2147483647} {
		out, err := AppendKint(nil, v)
		if err != nil {
			t.Errorf("AppendKint(%d): %v", v, err)
			continue
		}
		got, err := codec.Decode[Kint](schema, strict.New(), out)
		if err != nil || *got != v {
			t.Errorf("%q: codec.Decode gives (%v, %v), want %d", out, got, err, v)
		}
	}
}
