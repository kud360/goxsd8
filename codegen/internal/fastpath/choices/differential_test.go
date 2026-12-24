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
// on, inside a document element of the entry's declaration, or, of an entry
// carriedOf gives, the attributes that element carries, and codec.Decode's
// outcome on that document, as codecOutcome names it: "" for a valid one, and
// otherwise the rule of codec's first violation.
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
	// cvc-id clause 1: useStore recording no xs:IDREF decides it.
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

// optcRows are optc's contents, (a | b)?, a of xs:string and b of xs:int, a
// choice occurring at most once, which the walk holds in Optc's field Choice
// as the interface itself.
var optcRows = []contentRow{
	// No occurrence (cvc-accept clause 3.1, n 0): the nil interface.
	{``, ""},
	{`<a>x</a>`, ""},
	{`<b>1</b>`, ""},
	// Two occurrences (cvc-accept clause 3.2) and two children of the once
	// alternative a.
	{`<a>x</a><b>1</b>`, "cvc-complex-content"},
	{`<a/><a/>`, "cvc-complex-content"},
}

// optcValid and optcInvalid are optcRows' valid and invalid contents.
const optcValid, optcInvalid = 3, 2

// manyRows are many's contents, (a | b)*, a of xs:string and b of xs:int, a
// repeated choice the walk holds in Many's field Choice as a slice of the
// interface, one item per child in document order.
var manyRows = []contentRow{
	// No child: a nil slice, which DeepEqual tells from an empty one.
	{``, ""},
	{`<a>x</a>`, ""},
	// The guard row: a's children around b's. Dropping the store from a's
	// start case in DecodeMany decides it to [A{x} A{y}], losing b, and
	// grouping the items by alternative before the return to [A{x} A{y}
	// B{1}].
	{`<a>x</a><b>1</b><a>y</a>`, ""},
	{`<b>1</b><b> 2 </b>`, ""},
	{`<c/>`, "cvc-complex-content"},
	{`<a>x</a><b>x</b>`, "cvc-type"},
	{`x<a>x</a>`, "cvc-complex-type"},
}

// manyValid and manyInvalid are manyRows' valid and invalid contents.
const manyValid, manyInvalid = 4, 3

// someRows are some's contents, (a | b)+, a of xs:string and b of xs:int,
// neither alternative emptiable.
var someRows = []contentRow{
	// No child (cvc-accept clause 3.1, n at least 1, and no alternative
	// accepts the empty sequence): dropping DecodeSome's particle == -1 test
	// after the loop decides it, to a nil slice.
	{``, "cvc-complex-content"},
	{`<b>1</b><a>x</a>`, ""},
}

// someValid and someInvalid are someRows' valid and invalid contents.
const someValid, someInvalid = 1, 1

// emptRows are empt's contents, (a? | b)+, a of xs:string and b of xs:int, a
// repeated choice emptiable through a (§3.9.6.3 cos-group-emptiable clause
// 2), so the empty sequence is n empty occurrences, each in a's language.
var emptRows = []contentRow{
	// No child: the nil slice. Rendering DecodeEmpt's particle == -1 test
	// after the loop, as DecodeSome's, leaves it undecided, and setting
	// Choice to an empty slice there decides it to a value codec.Decode's
	// differs from.
	{``, ""},
	{`<a>x</a>`, ""},
	{`<a/><b>2</b>`, ""},
}

// emptValid and emptInvalid are emptRows' valid and invalid contents.
const emptValid, emptInvalid = 3, 0

// optrRows are optr's contents, (a+ | b)?, a of xs:string and b of xs:int: a
// choice occurring at most once over the repeated alternative a, whose
// branch holds A []string.
var optrRows = []contentRow{
	{``, ""},
	// One occurrence of a's two children: testing a's start case
	// particle == -1 alone leaves it undecided.
	{`<a>x</a><a>y</a>`, ""},
	{`<b>1</b>`, ""},
	{`<a>x</a><b>1</b>`, "cvc-complex-content"},
}

// optrValid and optrInvalid are optrRows' valid and invalid contents.
const optrValid, optrInvalid = 3, 1

// mixedRows are mixed's contents, (pair | a | r)+, pair of Pair, x of xs:int
// then y? of xs:string, a of xs:string and r of xs:anyType itself.
var mixedRows = []contentRow{
	// The nested pair between two leaf children: dropping the store from
	// a's start case in DecodeMixed decides it, and the row after next,
	// each without the item of the child before an a.
	{`<a>x</a><pair><x>1</x></pair><a>y</a>`, ""},
	// pair before the raw r: dropping the store from r's start case decides
	// it without pair's item.
	{`<pair><x>1</x></pair><r><z/></r>`, ""},
	{`<r>t</r><a>x</a>`, ""},
	{``, "cvc-complex-content"},
	{`<a>x</a><pair/>`, "cvc-complex-content"},
}

// mixedValid and mixedInvalid are mixedRows' valid and invalid contents.
const mixedValid, mixedInvalid = 3, 2

// skippedRows are the attributes of skipped's documents, whose optional use k
// is of xs:int and whose {attribute wildcard} is a skip one of the namespace
// names absent and urn:other, over an a of xs:string.
var skippedRows = []contentRow{
	{``, ""},
	// Attributes the wildcard admits, held raw in document order: dropping
	// the append of DecodeSkipped's default case decides this row and the
	// next to values codec.Decode's differ from.
	{` x="1" o:y=" 2 " xmlns:o="urn:other"`, ""},
	// k, which the wildcard admits too, is its use's (cvc-complex-type clause
	// 2.1): dropping DecodeSkipped's case of k decides this row to a value
	// codec.Decode's differs from, and the next.
	{` k="5" x="1"`, ""},
	{` k="x"`, "cvc-attribute"},
	// A namespace name outside the {namespace constraint} (clause 2.2.2,
	// cvc-wildcard-namespace): dropping the namespace test of DecodeSkipped's
	// default case decides it.
	{` n:x="1" xmlns:n="urn:nope"`, "cvc-complex-type"},
	// mark, declared in the target namespace, which the constraint does not
	// allow.
	{` c:mark="1" xmlns:c="urn:choices"`, "cvc-complex-type"},
}

// skippedValid and skippedInvalid are skippedRows' valid and invalid rows.
const skippedValid, skippedInvalid = 3, 3

// matchedRows are the attributes of the documents of matched, optw and manyw,
// whose optional use k is of xs:int and whose {attribute wildcard} is any,
// strict of matched and lax of the others, and names the declared matches
// mark, of xs:int, when, of xs:date, whose datatype struct xsd_gen.go
// declares none of, id, of xs:ID, idr, of xs:IDREF, and fix, of a fixed 5,
// which eitherwRows and laxbothRows test. Each guard row's mutations are of
// each of DecodeMatched, DecodeOptw and DecodeManyw.
var matchedRows = []contentRow{
	{``, ""},
	// The declared match, held raw, never as the value it maps to: dropping
	// the append of its case decides this row to a value codec.Decode's
	// differs from.
	{` c:mark=" 5 " xmlns:c="urn:choices"`, ""},
	// A value the match's type rejects (cvc-attribute clause 3): dropping the
	// match's case, so that the default case holds it, decides it.
	{` c:mark="x" xmlns:c="urn:choices"`, "cvc-attribute"},
	// The match of the undeclared datatype struct: refusing it for want of a
	// declared struct leaves the first undecided, and dropping its value
	// check, holding it unchecked, decides the second.
	{` c:when=" 2020-01-02" xmlns:c="urn:choices"`, ""},
	{` c:when="2020-13-01" xmlns:c="urn:choices"`, "cvc-attribute"},
	// k is its use's (cvc-complex-type clause 2.1), and x, which no top-level
	// declaration names, is held raw: dropping the case of k decides this row
	// to a value codec.Decode's differs from, and the next, and dropping the
	// default case's append decides this row to one.
	{` k="5" x="1"`, ""},
	{` k="x"`, "cvc-attribute"},
	// An xs:IDREF match of an xs:ID one, and of none (cvc-id clause 1):
	// wildcardCases recording no xs:ID match leaves the first undecided, and
	// recording no xs:IDREF one decides the second.
	{` c:id="a" c:idr="a" xmlns:c="urn:choices"`, ""},
	{` c:idr="b" xmlns:c="urn:choices"`, "cvc-id"},
}

// matchedValid and matchedInvalid are matchedRows' valid and invalid rows.
const matchedValid, matchedInvalid = 5, 4

// bagwRows are bagw's contents, open? opens? mid?, open of the nested type
// Open, a choice of a, an xs:string, and b, an xs:int, under matchedRows' use
// k and strict {attribute wildcard}; opens of OpenMany, that choice occurring
// one or more times under a lax one; and mid of Mid, whose one child is an
// Open.
var bagwRows = []contentRow{
	{``, ""},
	// The use guard on the nested type, at each level: dropping decodeOpen's
	// case of k decides this row, the next two and eitherwRows' first to
	// values codec.Decode does not give; admitting open in DecodeBagw by
	// admitted with its use's name, in place of its expanded name alone,
	// leaves this row and the fifth undecided, and in decodeMid the next.
	{`<open k="5" x="1"><a>s</a></open>`, ""},
	{`<mid><open k="5" x="1"><b>1</b></open></mid>`, ""},
	{`<open k="x"><a>s</a></open>`, "cvc-attribute"},
	// The declared match, held raw: dropping the append of decodeOpen's
	// case of mark decides it to a value codec.Decode's differs from.
	{`<open c:mark=" 5 " xmlns:c="urn:choices"><a>s</a></open>`, ""},
	// A value the match's type rejects, at each level: dropping decodeOpen's
	// case of mark, so that its default case holds it, decides both, and
	// eitherwRows' third.
	{`<open c:mark="x" xmlns:c="urn:choices"><a>s</a></open>`, "cvc-attribute"},
	{`<mid><open c:mark="x" xmlns:c="urn:choices"><a>s</a></open></mid>`, "cvc-attribute"},
	// The repeated nested choice: dropping decodeOpenMany's case of k decides
	// the first to a value codec.Decode's differs from, and dropping its case
	// of mark decides the second.
	{`<opens k="5" x="1"><a>s</a><b>1</b></opens>`, ""},
	{`<opens c:mark="x" xmlns:c="urn:choices"><a>s</a></opens>`, "cvc-attribute"},
	{`<open x="1"/>`, "cvc-complex-content"},
	// The nested matches of xs:ID, whose DecodeN joins none: two elements
	// bound by one ID (cvc-id clause 2). Deleting decodeOpen's refusal of
	// c:id, so that its default case holds it, decides it.
	{`<open c:id="a" xmlns:c="urn:choices"><a>s</a></open><mid><open c:id="a" xmlns:c="urn:choices"><a>s</a></open></mid>`, "cvc-id"},
}

// bagwValid and bagwInvalid are bagwRows' valid and invalid contents.
const bagwValid, bagwInvalid = 5, 6

// eitherwRows are eitherw's contents, open | opens, bagwRows' nested types
// each the alternative of a choice.
var eitherwRows = []contentRow{
	// Admitting open in DecodeEitherw by admitted with its use's name leaves
	// it undecided.
	{`<open k="5" x="1"><a>s</a></open>`, ""},
	// Dropping the append of decodeOpenMany's case of mark decides it to a
	// value codec.Decode's differs from.
	{`<opens c:mark="5" xmlns:c="urn:choices"><b>1</b><a>s</a></opens>`, ""},
	{`<open c:mark="x" xmlns:c="urn:choices"><a>s</a></open>`, "cvc-attribute"},
	// The match of a fixed 5 (cvc-attribute clause 4), on each nested type:
	// refusing its name leaves the first and the third undecided, and dropping
	// its comparison from the function each calls decides the second and the
	// fourth.
	{`<open c:fix=" 05" xmlns:c="urn:choices"><a>s</a></open>`, ""},
	{`<open c:fix="6" xmlns:c="urn:choices"><a>s</a></open>`, "cvc-attribute"},
	{`<opens c:fix=" 05" xmlns:c="urn:choices"><a>s</a></opens>`, ""},
	{`<opens c:fix="6" xmlns:c="urn:choices"><a>s</a></opens>`, "cvc-attribute"},
}

// eitherwValid and eitherwInvalid are eitherwRows' valid and invalid contents.
const eitherwValid, eitherwInvalid = 4, 3

// anyfirstRows are anyfirst's contents, one lax wildcard | a, a of xs:int. Each
// row below of a wildcard alternative names the mutation of codegen's fast.go,
// the file regenerated, it fails under.
var anyfirstRows = []contentRow{
	// a's own alternative takes it though the wildcard comes first: dropping
	// from wildcardDecisionOf's refused names those of ContainedElementDeclarations
	// holds it raw.
	{`<a>1</a>`, ""},
	// A child naming no declaration, held raw with the elements in it.
	{`<b k="1">t<z><y/>u</z>v</b>`, ""},
	// A match, num, its content held as read.
	{`<num> 1 </num>`, ""},
	// A match of xs:ID, and a list of it, its two equal items binding the one
	// element holding the child: matchContentOf declining the role leaves both
	// undecided.
	{`<nid>x</nid>`, ""},
	{`<nids>x x</nids>`, ""},
	// loose, of xs:anyType itself, which a raw hold follows.
	{`<loose>t</loose>`, ""},
	// A value the match's type rejects: ignoring decodeNum's error, or holding
	// a match raw, decides it.
	{`<num>x</num>`, "cvc-type"},
	{`<num k="1">1</num>`, "cvc-type"},
	{`<num>1<z/></num>`, "cvc-type"},
	// A complex declaration that is no match: dropping from the refused names
	// those rawFollowed does not report decides it.
	{`<cpx/>`, "cvc-complex-content"},
	{`<b><num>x</num></b>`, "cvc-type"},
	{`<b xsi:type="nope"/>`, "cvc-attribute"},
	{`<a>x</a>`, "cvc-type"},
	{`<b/><b/>`, "cvc-complex-content"},
	{`<b/><a>1</a>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
}

// anyfirstHeld are anyfirst's contents codec.Decode decodes and DecodeAnyfirst
// leaves undecided: one naming the complex cpx.
var anyfirstHeld = []string{`<cpx><x>1</x><y>s</y></cpx>`}

// nestanyRows are nestany's contents, one or more m, each of anyfirst's type.
var nestanyRows = []contentRow{
	{`<m><a>1</a></m><m><b>t</b></m><m><num>2</num></m>`, ""},
	// One xs:ID value, or list item, under two parents, each bound by it
	// (cvc-id clause 2), the third by an item behind the first: bindSource
	// rendering nothing decides each, and binding a list's first item alone the
	// third.
	{`<m><nid>x</nid></m><m><nid>x</nid></m>`, "cvc-id"},
	{`<m><nids>x</nids></m><m><nids>x</nids></m>`, "cvc-id"},
	{`<m><nids>x y</nids></m><m><nid>y</nid></m>`, "cvc-id"},
	{`<m><nids>x y</nids></m><m><nid>z</nid></m>`, ""},
	{`<m><num>x</num></m>`, "cvc-type"},
	{`<m/>`, "cvc-complex-content"},
}

// deepanyRows are deepany's contents, one mid of one m, of anyfirst's type.
var deepanyRows = []contentRow{
	{`<mid><m><a>1</a></m></mid>`, ""},
	{`<mid><m><b>t</b></m></mid>`, ""},
	{`<mid><m><num>1</num></m></mid>`, ""},
	{`<mid><m><num>x</num></m></mid>`, "cvc-type"},
}

// anylastRows are anylast's contents, a | one skip wildcard, a of xs:int.
var anylastRows = []contentRow{
	{`<a>1</a>`, ""},
	// Unassessed (cvc-assess-elt clause 2), a declared element's invalid
	// content included.
	{`<num>x</num>`, ""},
	// An unresolved xsi:type and a malformed xsi:nil too, on the child and on
	// an element in it: calling rawContent for rawSkipped leaves it undecided.
	{`<b xsi:type="nope" xsi:nil="maybe"><num xsi:type="nope">x</num></b>`, ""},
	{`<nid>1</nid>`, ""},
	// Children a's own test refuses, which the wildcard's case follows: with
	// the refused names' test dropped it holds each raw.
	{`<a k="1">1</a>`, "cvc-type"},
	{`<a xsi:nil="false">1</a>`, "cvc-elt"},
}

// anymanyRows are anymany's contents, (a | one lax ##other wildcard){1,3}.
var anymanyRows = []contentRow{
	{`<a>1</a><b xmlns="urn:o">t</b><a>2</a>`, ""},
	{`<b xmlns="urn:o"/><c xmlns="urn:o"/><b xmlns="urn:o"/>`, ""},
	// A fourth occurrence (cvc-accept clause 3.2): dropping the slot's
	// particle.opens decides it.
	{`<b xmlns="urn:o"/><b xmlns="urn:o"/><b xmlns="urn:o"/><b xmlns="urn:o"/>`, "cvc-complex-content"},
	// A child in urn:choices, which ##other does not admit (cvc-wildcard
	// clause 1), and one in no namespace: dropping the namespace test decides
	// each.
	{`<b/>`, "cvc-complex-content"},
	{`<b xmlns=""/>`, "cvc-complex-content"},
}

// anyrunRows are anyrun's contents, a | a skip wildcard of two or three
// children.
var anyrunRows = []contentRow{
	{`<a>1</a>`, ""},
	{`<b/><num>x</num>`, ""},
	{`<b/><c/><b/>`, ""},
	// One child, below {min occurs} (cvc-accept clause 1.1): dropping
	// particle.short decides it.
	{`<b/>`, "cvc-complex-content"},
	// Four, above {max occurs} (clause 1.2): dropping particle.room decides it.
	{`<b/><b/><b/><b/>`, "cvc-complex-content"},
}

// anyrunHeld are anyrun's contents codec.Decode decodes and DecodeAnyrun leaves
// undecided: a behind a child of the wildcard's, which the wildcard takes, a's
// own alternative no longer live.
var anyrunHeld = []string{`<b/><a>1</a>`}

// strictanyRows are strictany's contents, a | one strict wildcard.
var strictanyRows = []contentRow{
	{`<a>1</a>`, ""},
	{`<num>1</num>`, ""},
	{`<txt/>`, ""},
	{`<nid>x</nid>`, ""},
	// A child naming no declaration, invalid under strict (sic-e-outcome,
	// §3.3.5.1 clause 1.1.3): holding a strict wildcard's child raw as a lax
	// one's decides it.
	{`<b/>`, "cvc-assess-elt"},
	{`<num>x</num>`, "cvc-type"},
	{`<cpx/>`, "cvc-complex-content"},
}

// strictanyHeld are strictany's contents codec.Decode decodes and
// DecodeStrictany leaves undecided: loose, which a lax wildcard's hold follows.
var strictanyHeld = []string{`<loose>t</loose>`}

// shadowRows are shadow's contents, txt, of xs:int | a, of xs:int | any number
// of lax wildcard children, beside the top-level txt, of xs:string.
var shadowRows = []contentRow{
	{`<txt>1</txt>`, ""},
	{`<b/><num>1</num><c/>`, ""},
	// txt under the wildcard, its locally declared type xs:int
	// (cvc-complex-type clause 5): reading txt as the wildcard's in
	// attributesTo and dropping locallyAdmits' test, together, decides it,
	// and either alone does not.
	{`<b/><txt>x</txt>`, "cvc-complex-type"},
}

// shadowHeld are shadow's contents codec.Decode decodes and DecodeShadow leaves
// undecided: a, which no top-level declaration names, under the wildcard,
// whose locally declared type codec does not read there (#2081). Dropping
// ContainedElementDeclarations' names from the refused ones holds it raw.
var shadowHeld = []string{`<b/><a>1</a>`}

// unshadowRows are unshadow's contents, shadow's type restricted to its
// wildcard.
var unshadowRows = []contentRow{
	{`<num>1</num><num>2</num>`, ""},
	// txt's locally declared type is shadow's xs:int (key-ldt-elem case 3):
	// dropping locallyAdmits' test decides it.
	{`<txt>x</txt>`, "cvc-complex-type"},
	{`<num>1</num><txt>1</txt>`, "cvc-complex-type"},
}

// unshadowHeld are unshadow's contents codec.Decode decodes and DecodeUnshadow
// leaves undecided: one naming no declaration, whose locally declared type a
// base other than xs:anyType may give, and does a's. Reading anyTypeBased as
// true holds each raw.
var unshadowHeld = []string{`<b/>`, `<a>1</a>`}

// sibanyRows are sibany's contents, a | any number of skip wildcard children
// but one naming a (##definedSibling).
var sibanyRows = []contentRow{
	{`<a>1</a>`, ""},
	{`<b/><num>x</num>`, ""},
	{`<b/><a>1</a>`, "cvc-complex-content"},
}

// defanyRows are defany's contents, a | one skip wildcard child naming no
// top-level declaration (##defined).
var defanyRows = []contentRow{
	{`<b/>`, ""},
	// Dropping the declared names attributesTo does not report from the
	// refused ones decides it.
	{`<num>1</num>`, "cvc-complex-content"},
}

// notanyRows are notany's contents, a | one skip wildcard child naming neither
// num nor gone, which no declaration has.
var notanyRows = []contentRow{
	{`<txt/>`, ""},
	{`<num>1</num>`, "cvc-complex-content"},
	// Dropping DisallowedNames from the refused ones decides it.
	{`<gone/>`, "cvc-complex-content"},
}

// twoanyRows are twoany's contents, one lax ##other wildcard | one skip
// ##targetNamespace one.
var twoanyRows = []contentRow{
	{`<b xmlns="urn:o"/>`, ""},
	{`<b/>`, ""},
	// num, the second wildcard's, unassessed whatever its content.
	{`<num>1</num>`, ""},
	{`<num>x</num>`, ""},
	{`<b xmlns=""/>`, "cvc-complex-content"},
}

// pairanyRows are pairany's contents, (a | two skip ##other wildcard children)*.
var pairanyRows = []contentRow{
	{`<b xmlns="urn:o"/><c xmlns="urn:o"/><a>1</a><b xmlns="urn:o"/><b xmlns="urn:o"/><b xmlns="urn:o"/><b xmlns="urn:o"/>`, ""},
	// Three children of the run of two (cvc-accept clause 1.1): dropping
	// branchStore's particle.short decides it.
	{`<b xmlns="urn:o"/><b xmlns="urn:o"/><b xmlns="urn:o"/>`, "cvc-complex-content"},
	{`<b xmlns="urn:o"/><a>1</a>`, "cvc-complex-content"},
}

// refanyRows are refany's contents, a ref to sh, the head of a substitution
// group of sm, of xs:int, and the abstract sb | one skip wildcard.
var refanyRows = []contentRow{
	{`<sh>1</sh>`, ""},
	{`<sm>1</sm>`, ""},
	{`<num>x</num>`, ""},
	{`<sm>x</sm>`, "cvc-type"},
	// sb, a member the ref takes (cvc-accept clause 2.3.2) and no element may
	// name (cvc-elt clause 2), a name attributesTo does not report: dropping
	// such declared names from the refused ones decides it.
	{`<sb>1</sb>`, "cvc-elt"},
}

// optanyRows are optany's contents, a | none to two skip wildcard children, an
// emptiable choice.
var optanyRows = []contentRow{
	{``, ""},
	{`<b/>`, ""},
	{`<b/><c/>`, ""},
	{`<a>1</a>`, ""},
	{`<b/><b/><b/>`, "cvc-complex-content"},
}

// grpanyRows are grpany's contents, one lax ##other wildcard | a, of the group
// a <group ref> names.
var grpanyRows = []contentRow{
	{`<a>1</a>`, ""},
	{`<b xmlns="urn:o">t</b>`, ""},
	{`<num>1</num>`, "cvc-complex-content"},
}

// laxbothRows are laxboth's documents, as bothOf reads a row: a | one lax
// wildcard child, a of xs:int, under a lax {attribute wildcard} whose declared
// matches are matchedRows'.
var laxbothRows = []contentRow{
	// The attributes' matches beside a child the wildcard alternative takes, a
	// match of it and one held raw: refusing the name of a match of role xs:ID
	// leaves these three undecided, and of a fixed one the second.
	{` c:id="a" c:idr="a"><num>1</num>`, ""},
	{` c:id="a" c:idr=" a" c:fix=" 05"><b k="1">t</b>`, ""},
	{` c:id="a"><a>1</a>`, ""},
	// cvc-id clause 1 and cvc-attribute clause 4 under such a child:
	// wildcardCases recording no xs:IDREF match decides the first, and dropping
	// the comparison from fixedChain the second.
	{` c:idr="b"><num>1</num>`, "cvc-id"},
	{` c:fix="6"><b/>`, "cvc-attribute"},
	// An IDREF of the document element's, bound by the child nid behind it.
	{` c:idr="a"><nid>a</nid>`, ""},
	// An ID on the raw child too, two elements bound by one (cvc-id clause 2),
	// which joins no idTable: laxAttributeTest dropping its listed names decides
	// it.
	{` c:id="a"><b c:id="a"/>`, "cvc-id"},
}

// laxbothHeld are laxboth's documents codec.Decode decodes and DecodeLaxboth
// leaves undecided: an IDREF bound by the raw child's ID.
var laxbothHeld = []string{` c:idr="a"><b c:id="a"/>`}

// skipbothRows are skipboth's documents, laxboth's but for a skip wildcard
// child and a strict {attribute wildcard}.
var skipbothRows = []contentRow{
	{` c:id="a" c:idr="a" c:fix=" 05"><b/>`, ""},
	// The child's c:id is unassessed (cvc-assess-elt clause 2), so it repeats no
	// ID, and in the next binds none.
	{` c:id="a"><b c:id="a"/>`, ""},
	{` c:idr="a"><b c:id="a"/>`, "cvc-id"},
	{` c:fix="6"><b/>`, "cvc-attribute"},
}

// nestbothRows are nestboth's documents, one or more m, each of laxboth's type.
var nestbothRows = []contentRow{
	{`><m c:fix=" 05"><num>1</num></m><m><b/></m>`, ""},
	{`><m c:id="a"><b/></m>`, ""},
	{`><m c:fix="6"><b/></m>`, "cvc-attribute"},
	{`><m c:id="a"><b/></m><m c:id="a"><num>1</num></m>`, "cvc-id"},
	{`><m c:idr="a"><b/></m>`, "cvc-id"},
}

// chainedRows are the attributes of the documents of chained: its uses id, of
// xs:ID, and to, of xs:IDREF, and c:id and c:idr, declared matches of its
// {attribute wildcard} of the same types. fastFunc.finish rendering no test of
// the idTable decides each rejected row.
var chainedRows = []contentRow{
	{` id="x" to="x"`, ""},
	{` to="x" c:id="x" xmlns:c="urn:choices"`, ""},
	{` id="x" c:idr="x" xmlns:c="urn:choices"`, ""},
	{` id="x" to="y"`, "cvc-id"},
	{` id="x" c:idr="y" xmlns:c="urn:choices"`, "cvc-id"},
}

// chainedValid and chainedInvalid are chainedRows' valid and invalid rows.
const chainedValid, chainedInvalid = 3, 2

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
// seam", codec.Decode called with branches, the WithBranches option of each
// sealed interface T is or holds, and reports whether decode decided doc.
func checkEntry[T any](t testing.TB, schema *xsd.Schema, decode func([]byte) (T, error), branches []codec.Option, doc []byte) bool {
	t.Helper()
	got, err := decode(doc)
	if err != nil {
		var zero T
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
			t.Errorf("%q: the entry of %T answers (%+v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[T](schema, strict.New(), doc, branches...)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: the entry of %T decides %#v, codec.Decode gives (%#v, %v)", doc, got, got, want, cerr)
	}
	return true
}

// entry is one declaration's entry under test: name, the local name of its
// document element and the attributes each of its documents carries; its
// rows, the counts of the valid and the invalid ones, and document, which
// gives a row's document; and check, which runs checkEntry on doc and names
// codec.Decode's outcome on it.
type entry struct {
	name           string
	rows           []contentRow
	valid, invalid int
	document       func(row string) []byte
	held           []string
	check          func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, whose sealed
// interface's branches the option branches gives, each row a content.
func entryOf[T any](local, attrs string, decode func([]byte) (T, error), branches codec.Option, rows []contentRow, valid, invalid int) entry {
	return checkedOf(local+attrs, decode, []codec.Option{branches}, rows, valid, invalid, func(row string) []byte { return document(local, attrs, row) })
}

// carriedOf is entryOf's entry but for its rows, each the attributes the
// document element carries, holding content.
func carriedOf[T any](local, content string, decode func([]byte) (T, error), branches codec.Option, rows []contentRow, valid, invalid int) entry {
	return checkedOf(local, decode, []codec.Option{branches}, rows, valid, invalid, func(row string) []byte { return document(local, row, content) })
}

// checkedOf is the entry of decode, the Decode function of T, the branches of
// whose sealed interfaces the options branches give.
func checkedOf[T any](name string, decode func([]byte) (T, error), branches []codec.Option, rows []contentRow, valid, invalid int, document func(row string) []byte) entry {
	return entry{name, rows, valid, invalid, document, nil, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, branches...)
		return checkEntry(t, schema, decode, branches, doc), codecOutcome(err)
	}}
}

// wildOf is checkedOf's entry of a declaration with a wildcard alternative, its
// rows contents of an element carrying no attribute, and held the contents
// codec.Decode decodes and the entry leaves undecided.
func wildOf[T any](local string, decode func([]byte) (T, error), branches []codec.Option, rows []contentRow, valid, invalid int, held ...string) entry {
	e := checkedOf(local, decode, branches, rows, valid, invalid, func(row string) []byte { return document(local, "", row) })
	e.held = held
	return e
}

// bothOf is wildOf's entry but for its rows and held, each the rest of the
// document element's start tag, which binds the prefix c too, and its content.
func bothOf[T any](local string, decode func([]byte) (T, error), branches codec.Option, rows []contentRow, valid, invalid int, held ...string) entry {
	e := checkedOf(local, decode, []codec.Option{branches}, rows, valid, invalid, func(row string) []byte {
		return []byte(`<` + local + ` xmlns="urn:choices" xmlns:c="urn:choices"` + row + `</` + local + `>`)
	})
	e.held = held
	return e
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
	entryOf("optc", "", DecodeOptc, codec.WithBranches[OptcChoice](OptcChoiceA{}, OptcChoiceB{}), optcRows, optcValid, optcInvalid),
	entryOf("many", "", DecodeMany, codec.WithBranches[ManyChoice](ManyChoiceA{}, ManyChoiceB{}), manyRows, manyValid, manyInvalid),
	entryOf("some", "", DecodeSome, codec.WithBranches[SomeChoice](SomeChoiceA{}, SomeChoiceB{}), someRows, someValid, someInvalid),
	entryOf("empt", "", DecodeEmpt, codec.WithBranches[EmptChoice](EmptChoiceA{}, EmptChoiceB{}), emptRows, emptValid, emptInvalid),
	entryOf("optr", "", DecodeOptr, codec.WithBranches[OptrChoice](OptrChoiceA{}, OptrChoiceB{}), optrRows, optrValid, optrInvalid),
	entryOf("mixed", "", DecodeMixed, codec.WithBranches[MixedChoice](MixedChoicePair{}, MixedChoiceA{}, MixedChoiceR{}), mixedRows, mixedValid, mixedInvalid),
	carriedOf("skipped", `<a>s</a>`, DecodeSkipped, codec.WithBranches[SkippedChoice](SkippedChoiceA{}), skippedRows, skippedValid, skippedInvalid),
	carriedOf("matched", `<b>1</b>`, DecodeMatched, codec.WithBranches[MatchedChoice](MatchedChoiceA{}, MatchedChoiceB{}), matchedRows, matchedValid, matchedInvalid),
	carriedOf("optw", ``, DecodeOptw, codec.WithBranches[OptwChoice](OptwChoiceA{}, OptwChoiceB{}), matchedRows, matchedValid, matchedInvalid),
	carriedOf("manyw", `<a>s</a><b>1</b>`, DecodeManyw, codec.WithBranches[ManywChoice](ManywChoiceA{}, ManywChoiceB{}), matchedRows, matchedValid, matchedInvalid),
	checkedOf("bagw", DecodeBagw, openBranches, bagwRows, bagwValid, bagwInvalid, func(row string) []byte { return document("bagw", "", row) }),
	checkedOf("eitherw", DecodeEitherw, append(openBranches, codec.WithBranches[Eitherw](EitherwOpen{}, EitherwOpens{})), eitherwRows, eitherwValid, eitherwInvalid, func(row string) []byte { return document("eitherw", "", row) }),
	wildOf("anyfirst", DecodeAnyfirst, []codec.Option{codec.WithBranches[Anyfirst](AnyfirstAny{}, AnyfirstA{})}, anyfirstRows, 6, 10, anyfirstHeld...),
	wildOf("nestany", DecodeNestany, []codec.Option{wildFirst}, nestanyRows, 2, 5),
	wildOf("deepany", DecodeDeepany, []codec.Option{wildFirst}, deepanyRows, 3, 1),
	wildOf("anylast", DecodeAnylast, []codec.Option{codec.WithBranches[Anylast](AnylastA{}, AnylastAny{})}, anylastRows, 4, 2),
	wildOf("anymany", DecodeAnymany, []codec.Option{codec.WithBranches[AnymanyChoice](AnymanyChoiceA{}, AnymanyChoiceAny{})}, anymanyRows, 2, 3),
	wildOf("anyrun", DecodeAnyrun, []codec.Option{codec.WithBranches[Anyrun](AnyrunA{}, AnyrunAny{})}, anyrunRows, 3, 2, anyrunHeld...),
	wildOf("strictany", DecodeStrictany, []codec.Option{codec.WithBranches[Strictany](StrictanyA{}, StrictanyAny{})}, strictanyRows, 4, 3, strictanyHeld...),
	wildOf("shadow", DecodeShadow, []codec.Option{codec.WithBranches[Shadow](ShadowTxt{}, ShadowA{}, ShadowAny{})}, shadowRows, 2, 1, shadowHeld...),
	wildOf("unshadow", DecodeUnshadow, []codec.Option{codec.WithBranches[Unshadow](UnshadowAny{})}, unshadowRows, 1, 2, unshadowHeld...),
	wildOf("sibany", DecodeSibany, []codec.Option{codec.WithBranches[Sibany](SibanyA{}, SibanyAny{})}, sibanyRows, 2, 1),
	wildOf("defany", DecodeDefany, []codec.Option{codec.WithBranches[Defany](DefanyA{}, DefanyAny{})}, defanyRows, 1, 1),
	wildOf("notany", DecodeNotany, []codec.Option{codec.WithBranches[Notany](NotanyA{}, NotanyAny{})}, notanyRows, 1, 2),
	wildOf("twoany", DecodeTwoany, []codec.Option{codec.WithBranches[Twoany](TwoanyAny{}, TwoanyAny2{})}, twoanyRows, 4, 1),
	wildOf("pairany", DecodePairany, []codec.Option{codec.WithBranches[PairanyChoice](PairanyChoiceA{}, PairanyChoiceAny{})}, pairanyRows, 1, 2),
	wildOf("refany", DecodeRefany, []codec.Option{codec.WithBranches[Refany](RefanySh{}, RefanyAny{}), codec.WithBranches[ShSubstitutionGroup](ShSubstitutionGroupSh{}, ShSubstitutionGroupSm{})}, refanyRows, 3, 2),
	wildOf("optany", DecodeOptany, []codec.Option{codec.WithBranches[OptanyChoice](OptanyChoiceA{}, OptanyChoiceAny{})}, optanyRows, 4, 1),
	wildOf("grpany", DecodeGrpany, []codec.Option{codec.WithBranches[Grpany](GrpanyAny{}, GrpanyA{})}, grpanyRows, 2, 1),
	bothOf("laxboth", DecodeLaxboth, codec.WithBranches[WildOpenChoice](WildOpenChoiceA{}, WildOpenChoiceAny{}), laxbothRows, 4, 3, laxbothHeld...),
	bothOf("skipboth", DecodeSkipboth, codec.WithBranches[SkipbothChoice](SkipbothChoiceA{}, SkipbothChoiceAny{}), skipbothRows, 2, 2),
	bothOf("nestboth", DecodeNestboth, codec.WithBranches[WildOpenChoice](WildOpenChoiceA{}, WildOpenChoiceAny{}), nestbothRows, 2, 3),
	carriedOf("chained", `<a/><a/>`, DecodeChained, codec.WithBranches[ChainedChoice](ChainedChoiceA{}), chainedRows, chainedValid, chainedInvalid),
}

// wildFirst is the option of the sealed interface the type WildFirst is.
var wildFirst = codec.WithBranches[WildFirst](WildFirstAny{}, WildFirstA{})

// openBranches are the options of the sealed interfaces Open and OpenMany
// hold.
var openBranches = []codec.Option{
	codec.WithBranches[OpenChoice](OpenChoiceA{}, OpenChoiceB{}),
	codec.WithBranches[OpenManyChoice](OpenManyChoiceA{}, OpenManyChoiceB{}),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows, no content repeated among them: each row's codec outcome is
// codec.Decode's, each valid document is decided to codec.Decode's value and
// each invalid one undecided, and each held content is one codec.Decode decodes
// and the entry leaves undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		contents := slices.Clone(e.held)
		for _, row := range e.rows {
			contents = append(contents, row.content)
		}
		if distinct := len(slices.Compact(slices.Sorted(slices.Values(contents)))); distinct != len(contents) {
			t.Errorf("%s: %d distinct contents among %d rows", e.name, distinct, len(contents))
		}
		var decided, undecided int
		for _, row := range e.rows {
			doc := e.document(row.content)
			isDecided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			switch {
			case row.codec == "" && isDecided:
				decided++
			case row.codec == "":
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.name)
			case !isDecided:
				undecided++
			}
		}
		if decided != e.valid || undecided != e.invalid || len(e.rows) != e.valid+e.invalid {
			t.Errorf("%s: %d rows, %d valid decided and %d invalid undecided, want %d and %d", e.name, len(e.rows), decided, undecided, e.valid, e.invalid)
		}
		for _, content := range e.held {
			doc := e.document(content)
			isDecided, outcome := e.check(t, schema, doc)
			if outcome != "" || isDecided {
				t.Errorf("%q: codec.Decode's outcome is %q and %s's entry decides it %t, want \"\" and false", doc, outcome, e.name, isDecided)
			}
		}
		t.Logf("%s: %d valid rows decided of %d; %d invalid rows undecided of %d", e.name, decided, e.valid, undecided, e.invalid)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which
// checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(e.document(row.content))
		}
		for _, content := range e.held {
			f.Add(e.document(content))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
