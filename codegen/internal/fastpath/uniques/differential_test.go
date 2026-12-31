package uniques

import (
	"errors"
	"math/big"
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

// outerRows are outer's contents, one inner by <element ref>, whose own unique
// is tested of each inner and so of one member alone.
var outerRows = []contentRow{
	{`<inner>x</inner>`, ""},
	{`<inner/>`, ""},
	{`<inner>x</inner><inner>x</inner>`, "cvc-complex-content"},
}

// outerValid and outerInvalid are outerRows' valid and invalid contents.
const outerValid, outerInvalid = 2, 1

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

// manyRows are many's contents, g*, each of groupT, e* of xs:int, under the
// unique manyU over u:g and u:e, a field that can select more than one node
// (cvc-identity-constraint clause 3).
var manyRows = []contentRow{
	{`<g><e>1</e></g><g><e>2</e></g>`, ""},
	// Two e of one g, distinct, so no two members share a key-sequence:
	// leaving DecodeMany's second found0 test out decides it.
	{`<g><e>1</e><e>2</e></g>`, "cvc-identity-constraint"},
	// One value in two g (clause 4.1): deleting DecodeMany's unique0 test
	// decides it.
	{`<g><e>1</e></g><g><e>01</e></g>`, "cvc-identity-constraint"},
	// Two g of no e, neither a member of the qualified node set: returning
	// errUndecided where found0 is false leaves it undecided, and so does
	// keying unique0 by m0 whatever found0 holds, which one such g does not
	// show.
	{`<g/><g/>`, ""},
}

// manyValid and manyInvalid are manyRows' valid and invalid contents.
const manyValid, manyInvalid = 2, 2

// soloRows are solo's contents, e+ of xs:int, under the unique soloU over solo
// itself and u:e: one target, which no other can share a key-sequence with, so
// its stage counts alone.
var soloRows = []contentRow{
	{`<e>1</e>`, ""},
	// Giving soloU no stage, as uone's unique of one target has none, decides
	// both.
	{`<e>1</e><e>2</e>`, "cvc-identity-constraint"},
	{`<e>1</e><e>1</e>`, "cvc-identity-constraint"},
}

// soloValid and soloInvalid are soloRows' valid and invalid contents.
const soloValid, soloInvalid = 1, 2

// altRows are alt's contents, g*, each of altT, a? then b? of xs:int, under
// the unique altU over u:g and u:a|u:b, two sites of one node each.
var altRows = []contentRow{
	{`<g><a>1</a></g><g><b>2</b></g>`, ""},
	{`<g/><g/>`, ""},
	// Both in one g (clause 3): leaving DecodeAlt's second found0 test out
	// decides it.
	{`<g><a>1</a><b>2</b></g>`, "cvc-identity-constraint"},
	// The a of one g equal to the b of another (clause 4.1): deleting
	// DecodeAlt's unique0 test decides it.
	{`<g><a>1</a></g><g><b>1</b></g>`, "cvc-identity-constraint"},
}

// altValid and altInvalid are altRows' valid and invalid contents.
const altValid, altInvalid = 2, 2

// bothRows are both's contents, g*, each of mixT, e* of xs:int then an
// optional b of xs:string, under the unique bothU over u:g and the two fields
// u:e and u:b.
var bothRows = []contentRow{
	{`<g><e>1</e><b>x</b></g><g><e>1</e><b>y</b></g>`, ""},
	{`<g><e>1</e></g><g><e>1</e></g>`, ""},
	{`<g><b>x</b></g><g><b>x</b></g>`, ""},
	// Two e and no b (clause 3): counting e only where t1.B is present in
	// DecodeBoth, the skip before the count, decides it.
	{`<g><e>1</e><e>2</e></g>`, "cvc-identity-constraint"},
	// Both fields equal (clause 4.1): deleting DecodeBoth's unique0 test
	// decides it.
	{`<g><e>1</e><b>x</b></g><g><e>1</e><b>x</b></g>`, "cvc-identity-constraint"},
}

// bothValid and bothInvalid are bothRows' valid and invalid contents.
const bothValid, bothInvalid = 3, 2

// shortRows are short's contents, many's under the unique shortU over u:g and
// the two fields u:e and @zz, which no g has: no g is a member of the
// qualified node set, and each is one of the target node set.
var shortRows = []contentRow{
	{`<g><e>1</e></g><g><e>1</e></g>`, ""},
	// Two e (clause 3): dropping the target g, at which @zz selects no node,
	// at generation time decides it.
	{`<g><e>1</e><e>2</e></g>`, "cvc-identity-constraint"},
}

// shortValid and shortInvalid are shortRows' valid and invalid contents.
const shortValid, shortInvalid = 1, 1

// unevenRows are uneven's contents, x* then y*, each holding e* of xs:int, x
// with an optional @n of xs:int, under the unique unevenU over u:x|u:y and the
// two fields u:e and @n, which no y has.
var unevenRows = []contentRow{
	// Three elements of one u:e, only the x a member of the qualified node
	// set: keying a y by its e and an @n of 0 leaves it undecided.
	{`<x n="1"><e>1</e></x><y><e>1</e></y><y><e>1</e></y>`, ""},
	// Two e of one y (clause 3): dropping the target y decides it.
	{`<y><e>1</e><e>2</e></y>`, "cvc-identity-constraint"},
	{`<x><e>1</e><e>2</e></x>`, "cvc-identity-constraint"},
	{`<x n="1"><e>1</e></x><x n="1"><e>1</e></x>`, "cvc-identity-constraint"},
}

// unevenValid and unevenInvalid are unevenRows' valid and invalid contents.
const unevenValid, unevenInvalid = 1, 3

// kmanyRows are kmany's contents, many's under the key kmanyK in place of the
// unique manyU.
var kmanyRows = []contentRow{
	{`<g><e>1</e></g><g><e>2</e></g>`, ""},
	{``, ""},
	// Two e of one g (clause 3): leaving DecodeKmany's second found0 test out
	// decides it.
	{`<g><e>1</e><e>2</e></g>`, "cvc-identity-constraint"},
	// A g of no e (clause 4.2.1): skipping it, as DecodeMany does, decides it.
	{`<g><e>1</e></g><g/>`, "cvc-identity-constraint"},
	// One value in two g (clause 4.2.2).
	{`<g><e>1</e></g><g><e>1</e></g>`, "cvc-identity-constraint"},
}

// kmanyValid and kmanyInvalid are kmanyRows' valid and invalid contents.
const kmanyValid, kmanyInvalid = 2, 3

// krmanyRows are krmany's contents, item+ of intT under the key krmanyK over
// u:item and @n, then g*, each of groupT, under the keyref krmanyR to it over
// u:g and u:e.
var krmanyRows = []contentRow{
	{`<item n="1"/><item n="2"/><g><e>1</e></g><g><e>1</e></g>`, ""},
	// A g of no e, no member of krmanyR's qualified node set: returning
	// errUndecided where found0 is false leaves it undecided.
	{`<item n="1"/><g/>`, ""},
	// Two e of one g, each the @n of an item (clause 3): leaving the second
	// found0 test out of krmanyR's stage decides it.
	{`<item n="1"/><item n="2"/><g><e>1</e><e>2</e></g>`, "cvc-identity-constraint"},
	// An e that is no item's @n (clause 4.3).
	{`<item n="1"/><g><e>2</e></g>`, "cvc-identity-constraint"},
}

// krmanyValid and krmanyInvalid are krmanyRows' valid and invalid contents.
const krmanyValid, krmanyInvalid = 2, 2

// krshortRows are krshort's contents, an optional p of fullT, a then b, each
// of xs:string, under the key krshortK over u:p and u:a and u:b, then g* of
// groupT under the keyref krshortR to it over u:g and u:e and @zz, which no g
// has: the key has nothing to test, a block for p among it, which
// DecodeKrshort leaves out, and the keyref clause 3 alone. e, of xs:int, is of
// no leaf type of a's, which declines krshort on fastdecline.KeyrefMemberTypes
// where uniqueStageOf compares the leaf types of a keyref with no full target.
var krshortRows = []contentRow{
	// No g is a member of krshortR's qualified node set, so no value of one
	// need be a key-sequence of krshortK's.
	{`<p><a>1</a><b>x</b></p><g><e>1</e></g><g><e>2</e></g>`, ""},
	{`<g><e>1</e></g>`, ""},
	// Two e of one g (clause 3): dropping the target g at generation time, as
	// one at which a member selects no node and none can select two is
	// dropped, decides it.
	{`<p><a>1</a><b>x</b></p><g><e>1</e><e>2</e></g>`, "cvc-identity-constraint"},
}

// krshortValid and krshortInvalid are krshortRows' valid and invalid contents.
const krshortValid, krshortInvalid = 2, 1

// downaRows are downa's contents, g*, each of altsT, h* of altT, under the
// unique downaU over u:g and u:h/u:a, whose first step repeats and second is
// optional.
var downaRows = []contentRow{
	{`<g><h><a>1</a></h></g><g><h><a>2</a></h></g>`, ""},
	// One a among three h: counting each h, whether or not it holds an a,
	// leaves it undecided.
	{`<g><h><b>1</b></h><h><a>1</a></h><h/></g><g/>`, ""},
	// An a in each of two h (clause 3): starting the count again at each h
	// decides it.
	{`<g><h><a>1</a></h><h><a>2</a></h></g>`, "cvc-identity-constraint"},
	{`<g><h><a>1</a></h></g><g><h/><h><a>1</a></h></g>`, "cvc-identity-constraint"},
}

// downaValid and downaInvalid are downaRows' valid and invalid contents.
const downaValid, downaInvalid = 2, 2

// downbRows are downb's contents, g*, each of groupsT, an optional h of
// groupT, e* of xs:int, under the unique downbU over u:g and u:h/u:e, whose
// first step is optional and second repeats.
var downbRows = []contentRow{
	{`<g><h><e>1</e></h></g><g><h><e>2</e></h></g>`, ""},
	{`<g/><g><h/></g><g/>`, ""},
	// Two e of one g's h (clause 3): leaving DecodeDownb's second found0 test
	// out decides it.
	{`<g><h><e>1</e><e>2</e></h></g>`, "cvc-identity-constraint"},
	{`<g><h><e>1</e></h></g><g><h><e>1</e></h></g>`, "cvc-identity-constraint"},
}

// downbValid and downbInvalid are downbRows' valid and invalid contents.
const downbValid, downbInvalid = 2, 2

// reqRows are req's contents, an optional item of reqT, whose @a and @b are
// both required, under the unique reqU over u:item and @a|@b: a count of one
// target that reads no value of the item, which its statements therefore bind
// to no variable.
var reqRows = []contentRow{
	{``, ""},
	// Every item holds both (clause 3): giving reqU no stage decides it.
	{`<item a="1" b="2"/>`, "cvc-identity-constraint"},
}

// reqValid and reqInvalid are reqRows' valid and invalid contents.
const reqValid, reqInvalid = 1, 1

// reqdeepRows are reqdeep's contents, h* of reqT, under the unique reqdeepU
// over reqdeep itself and u:h/@a, a count ranging over h and reading no value
// of one.
var reqdeepRows = []contentRow{
	{``, ""},
	{`<h a="1" b="2"/>`, ""},
	// Two h, so two @a (clause 3).
	{`<h a="1" b="2"/><h a="2" b="2"/>`, "cvc-identity-constraint"},
}

// reqdeepValid and reqdeepInvalid are reqdeepRows' valid and invalid contents.
const reqdeepValid, reqdeepInvalid = 2, 1

// altuRows are altu's contents, an optional a of a union of xs:int and
// xs:boolean, held as a bare sealed interface, then an optional b of xs:int,
// under the unique altuU over altu itself and u:a|u:b: a count of nodes of no
// one leaf type, none's value read.
var altuRows = []contentRow{
	{`<a>true</a>`, ""},
	{`<b>1</b>`, ""},
	{``, ""},
	// Both (clause 3): deleting either site from DecodeAltu's count decides
	// it.
	{`<a>1</a><b>2</b>`, "cvc-identity-constraint"},
}

// altuValid and altuInvalid are altuRows' valid and invalid contents.
const altuValid, altuInvalid = 3, 1

// hsRows are hs's contents, sequence{1,unbounded}(c), c of xs:int, held as
// []HsSequence, under the unique hsU over u:c and its own value.
var hsRows = []contentRow{
	{`<c>1</c><c>2</c>`, ""},
	// One value in two occurrences (clause 4.1): ranging over the first
	// occurrence alone, or giving hsU no stage, as a unique of one target has
	// none, decides it.
	{`<c>1</c><c>1</c>`, "cvc-identity-constraint"},
}

// hsValid and hsInvalid are hsRows' valid and invalid contents.
const hsValid, hsInvalid = 1, 1

// hsfRows are hsf's contents, hs's under the unique hsfU over hsf itself and
// u:c, one node per occurrence.
var hsfRows = []contentRow{
	{`<c>1</c>`, ""},
	// A c in each of two occurrences (clause 3): leaving DecodeHsf's second
	// found0 test out decides it.
	{`<c>1</c><c>2</c>`, "cvc-identity-constraint"},
}

// hsfValid and hsfInvalid are hsfRows' valid and invalid contents.
const hsfValid, hsfInvalid = 1, 1

// hpRows are hp's contents, sequence{0,1}(c+), c of xs:int, held as
// *HpSequence, under the unique hpU over u:c and its own value.
var hpRows = []contentRow{
	// No occurrence: testing v.Sequence for nil no more in DecodeHp's unique0
	// stage panics on it.
	{``, ""},
	{`<c>1</c><c>2</c>`, ""},
	// Two equal c of the one occurrence (clause 4.1): deleting DecodeHp's
	// unique0 test decides it.
	{`<c>1</c><c>1</c>`, "cvc-identity-constraint"},
}

// hpValid and hpInvalid are hpRows' valid and invalid contents.
const hpValid, hpInvalid = 2, 1

// hpfRows are hpf's contents, hp's under the unique hpfU over hpf itself and
// u:c.
var hpfRows = []contentRow{
	{``, ""},
	{`<c>1</c>`, ""},
	// Two c of the one occurrence (clause 3).
	{`<c>1</c><c>2</c>`, "cvc-identity-constraint"},
}

// hpfValid and hpfInvalid are hpfRows' valid and invalid contents.
const hpfValid, hpfInvalid = 2, 1

// habRows are hab's contents, sequence{1,unbounded}(x, a?, b?), each of
// xs:int, under the unique habU over hab itself and u:a|u:b, two sites across
// the occurrences.
var habRows = []contentRow{
	{`<x>1</x><x>2</x><b>1</b><x>3</x>`, ""},
	{`<x>1</x><a>1</a><b>2</b>`, "cvc-identity-constraint"},
	// The b of one occurrence and the a of the next (clause 3): starting the
	// count again at each occurrence decides it.
	{`<x>1</x><b>2</b><x>2</x><a>1</a>`, "cvc-identity-constraint"},
}

// habValid and habInvalid are habRows' valid and invalid contents.
const habValid, habInvalid = 1, 2

// nhsRows are nhs's contents, n*, each of slicedT, sequence{1,unbounded}(c), c
// of xs:int, under the unique nhsU over u:n/u:c and its own value.
var nhsRows = []contentRow{
	{`<n><c>1</c><c>2</c></n><n><c>3</c></n>`, ""},
	// One value in two occurrences of one n (clause 4.1).
	{`<n><c>1</c><c>1</c></n>`, "cvc-identity-constraint"},
	{`<n><c>1</c></n><n><c>2</c><c>1</c></n>`, "cvc-identity-constraint"},
}

// nhsValid and nhsInvalid are nhsRows' valid and invalid contents.
const nhsValid, nhsInvalid = 1, 2

// nhsfRows are nhsf's contents, nhs's under the unique nhsfU over u:n and u:c.
var nhsfRows = []contentRow{
	{`<n><c>1</c></n><n><c>2</c></n>`, ""},
	// A c in each of two occurrences of one n (clause 3).
	{`<n><c>1</c><c>2</c></n>`, "cvc-identity-constraint"},
	{`<n><c>1</c></n><n><c>1</c></n>`, "cvc-identity-constraint"},
}

// nhsfValid and nhsfInvalid are nhsfRows' valid and invalid contents.
const nhsfValid, nhsfInvalid = 1, 2

// nhpRows are nhp's contents, an optional n of pointedT, sequence{0,1}(c+), c
// of xs:int, under the unique nhpU over u:n/u:c and its own value.
var nhpRows = []contentRow{
	{``, ""},
	{`<n/>`, ""},
	{`<n><c>1</c><c>2</c></n>`, ""},
	// Two equal c of n's one occurrence (clause 4.1).
	{`<n><c>1</c><c>1</c></n>`, "cvc-identity-constraint"},
}

// nhpValid and nhpInvalid are nhpRows' valid and invalid contents.
const nhpValid, nhpInvalid = 3, 1

// nhpfRows are nhpf's contents, n*, each of pointedOneT, sequence{0,1}(c?, d),
// each of xs:int, under the unique nhpfU over u:n and u:c, one node at most,
// which no count is rendered for.
var nhpfRows = []contentRow{
	// An n of no occurrence and one whose occurrence has no c, each skipped:
	// testing the occurrence for nil no more panics on it.
	{`<n/><n/><n><d>1</d></n><n><c>1</c><d>1</d></n>`, ""},
	{`<n><c>1</c><d>1</d></n><n><c>1</c><d>2</d></n>`, "cvc-identity-constraint"},
}

// nhpfValid and nhpfInvalid are nhpfRows' valid and invalid contents.
const nhpfValid, nhpfInvalid = 1, 1

// ghsRows are ghs's contents, g*, each of slicedInT, one n of slicedT, under
// the unique ghsU over u:g and u:n/u:c, whose sequence is held two levels
// down.
var ghsRows = []contentRow{
	{`<g><n><c>1</c></n></g><g><n><c>2</c></n></g>`, ""},
	// Two occurrences of one g's n (clause 3).
	{`<g><n><c>1</c><c>2</c></n></g>`, "cvc-identity-constraint"},
}

// ghsValid and ghsInvalid are ghsRows' valid and invalid contents.
const ghsValid, ghsInvalid = 1, 1

// hhRows are hh's contents, sequence{1,unbounded}(n), n of slicedT, under the
// unique hhU over hh itself and u:n/u:c, a path crossing two held sequences.
var hhRows = []contentRow{
	{`<n><c>1</c></n>`, ""},
	// Two occurrences of n's sequence, and then of hh's own (clause 3).
	{`<n><c>1</c><c>2</c></n>`, "cvc-identity-constraint"},
	{`<n><c>1</c></n><n><c>1</c></n>`, "cvc-identity-constraint"},
}

// hhValid and hhInvalid are hhRows' valid and invalid contents.
const hhValid, hhInvalid = 1, 2

// hkrRows are hkr's contents, sequence{1,unbounded}(c, d?), each of xs:int,
// under the key hkrK over u:c and its own value and the keyref hkrR to it over
// u:d and its own.
var hkrRows = []contentRow{
	// A d that a later occurrence's c equals: looking the d of each occurrence
	// up before the c of the next is read leaves it undecided.
	{`<c>1</c><d>2</d><c>2</c><d>2</d>`, ""},
	{`<c>1</c><c>1</c>`, "cvc-identity-constraint"},
	// A d of no c's value (clause 4.3).
	{`<c>1</c><c>2</c><d>3</d>`, "cvc-identity-constraint"},
}

// hkrValid and hkrInvalid are hkrRows' valid and invalid contents.
const hkrValid, hkrInvalid = 1, 2

// hkshortRows are hkshort's contents, hs's under the key hkshortK over u:c and
// @id, which no c has: every document holds a c, and none is valid (clause
// 4.2.1).
var hkshortRows = []contentRow{
	{`<c>1</c>`, "cvc-identity-constraint"},
	{`<c>1</c><c>2</c>`, "cvc-identity-constraint"},
}

// hkshortValid and hkshortInvalid are hkshortRows' valid and invalid contents.
const hkshortValid, hkshortInvalid = 0, 2

// hbfRows are hbf's contents, sequence{2,3}(x, c?), each of xs:int, held as
// []HbfSequence, under the unique hbfU over hbf itself and u:c.
var hbfRows = []contentRow{
	{`<x>1</x><c>1</c><x>2</x>`, ""},
	{`<x>1</x><x>2</x><x>3</x><c>1</c>`, ""},
	// A c in each of two occurrences (clause 3): descend taking the step of a
	// bounded held sequence as a pointer's in place of a slice's renders no
	// count of its nodes.
	{`<x>1</x><c>1</c><x>2</x><c>2</c>`, "cvc-identity-constraint"},
}

// hbfValid and hbfInvalid are hbfRows' valid and invalid contents.
const hbfValid, hbfInvalid = 2, 1

// nhaRows are nha's contents, n*, each of an anonymous type of slicedT's
// sequence{1,unbounded}(c), c of xs:int, under the unique nhaU over u:n and u:c.
var nhaRows = []contentRow{
	{`<n><c>1</c></n><n><c>2</c></n>`, ""},
	// A c in each of two occurrences of one n (clause 3).
	{`<n><c>1</c><c>2</c></n>`, "cvc-identity-constraint"},
	{`<n><c>1</c></n><n><c>1</c></n>`, "cvc-identity-constraint"},
}

// nhaValid and nhaInvalid are nhaRows' valid and invalid contents.
const nhaValid, nhaInvalid = 1, 2

// The rows from udec's to fari's compare values of xs:QName, xs:NOTATION,
// xs:integer and xs:decimal. A pair written ==, equal in value and not in
// lexical form, fails where the key is the text as the Reader reports it, and a
// pair written !=, distinct in value, where the key is lossy: the local name of
// an xs:QName, the Int64 of an xs:integer, the FloatString(6) of an xs:decimal.

// udecRows are udec's contents, one item of decT, whose optional @d is of
// xs:decimal, under the unique dk, then ref+ of decT under the keyref dkr to it.
var udecRows = []contentRow{
	// ==: keyed by its text, a ref matches no item.
	{`<item d="1"/><ref d="1.0"/><ref d="+01"/>`, ""},
	// !=: a lossy key decides it, a false accept.
	{`<item d="1"/><ref d="1.00000000000000000000000000001"/>`, "cvc-identity-constraint"},
	{`<item/><ref d="0"/>`, "cvc-identity-constraint"},
}

// udecValid and udecInvalid are udecRows' valid and invalid contents.
const udecValid, udecInvalid = 1, 2

// qnsRows are qns's contents, item+ of qnT, whose optional @q is of xs:QName,
// under the unique qnsU over @q.
var qnsRows = []contentRow{
	{`<item xmlns:p="urn:a" q="p:x"/><item xmlns:p="urn:a" q="p:y"/>`, ""},
	// !=, and one lexical form in two values.
	{`<item xmlns:p="urn:a" q="p:x"/><item xmlns:p="urn:b" q="p:x"/>`, ""},
	// !=: x in the default namespace, urn:uniques, and in none.
	{`<item q="x"/><u:item xmlns="" xmlns:u="urn:uniques" q="x"/>`, ""},
	{`<item/><item/>`, ""},
	// ==: one value under two prefixes.
	{`<item xmlns:p="urn:a" q="p:x"/><item xmlns:s="urn:a" q="s:x"/>`, "cvc-identity-constraint"},
	// ==: one value with no prefix and with one.
	{`<item q="x"/><item xmlns:s="urn:uniques" q="s:x"/>`, "cvc-identity-constraint"},
}

// qnsValid and qnsInvalid are qnsRows' valid and invalid contents.
const qnsValid, qnsInvalid = 4, 2

// notsRows are nots's contents, item+ of imageAttT, whose optional @n is of an
// xs:NOTATION enumerating u:png and u:gif, under the unique notsU over @n.
var notsRows = []contentRow{
	{`<item n="png"/><item n="gif"/>`, ""},
	// ==.
	{`<item n="png"/><item xmlns:p="urn:uniques" n="p:png"/>`, "cvc-identity-constraint"},
}

// notsValid and notsInvalid are notsRows' valid and invalid contents.
const notsValid, notsInvalid = 1, 1

// bigsRows are bigs's contents, item+ of bigT, whose optional @i is of
// xs:integer, under the unique bigsU over @i.
var bigsRows = []contentRow{
	// !=.
	{`<item i="1"/><item i="18446744073709551617"/><item/><item/>`, ""},
	{`<item i="1"/><item i="-1"/>`, ""},
	// ==, in this and each row below.
	{`<item i="1"/><item i="01"/>`, "cvc-identity-constraint"},
	{`<item i="18446744073709551617"/><item i="+18446744073709551617"/>`, "cvc-identity-constraint"},
	{`<item i="0"/><item i="-0"/>`, "cvc-identity-constraint"},
}

// bigsValid and bigsInvalid are bigsRows' valid and invalid contents.
const bigsValid, bigsInvalid = 2, 3

// decsRows are decs's contents, item+ of decT, under the unique decsU over @d.
var decsRows = []contentRow{
	// !=.
	{`<item d="1"/><item d="1.00000000000000000000000000001"/><item/><item/>`, ""},
	{`<item d="1"/><item d="-1.0"/>`, ""},
	// ==, in this and each row below.
	{`<item d="1.0"/><item d="1"/>`, "cvc-identity-constraint"},
	{`<item d=".50"/><item d="0.5"/>`, "cvc-identity-constraint"},
	{`<item d="0"/><item d="-0.0"/>`, "cvc-identity-constraint"},
}

// decsValid and decsInvalid are decsRows' valid and invalid contents.
const decsValid, decsInvalid = 2, 3

// qrefRows are qref's contents, item+ of qnT under the key qrefK over @q, then
// ref* of qnT under the keyref qrefR to it.
var qrefRows = []contentRow{
	// ==: keyed by its text, the ref matches no item.
	{`<item xmlns:p="urn:a" q="p:x"/><ref xmlns:s="urn:a" q="s:x"/>`, ""},
	// !=: a lossy key decides it, a false accept.
	{`<item xmlns:p="urn:a" q="p:x"/><ref xmlns:p="urn:b" q="p:x"/>`, "cvc-identity-constraint"},
	{`<item xmlns:p="urn:a" q="p:x"/><item xmlns:s="urn:a" q="s:x"/>`, "cvc-identity-constraint"},
}

// qrefValid and qrefInvalid are qrefRows' valid and invalid contents.
const qrefValid, qrefInvalid = 1, 2

// irefRows are iref's contents, item+ of bigT under the key irefK over @i, then
// ref* of bigT under the keyref irefR to it.
var irefRows = []contentRow{
	// ==: keyed by its text, a ref matches no item.
	{`<item i="1"/><item i="18446744073709551617"/><ref i="01"/><ref i="+18446744073709551617"/>`, ""},
	// !=: a lossy key decides it, a false accept.
	{`<item i="1"/><ref i="18446744073709551617"/>`, "cvc-identity-constraint"},
	{`<item i="1"/><item/>`, "cvc-identity-constraint"},
}

// irefValid and irefInvalid are irefRows' valid and invalid contents.
const irefValid, irefInvalid = 1, 2

// trioRows are trio's contents, item+ of trioT, whose optional @q, @i and @d are
// of xs:QName, xs:integer and xs:decimal, under the unique trioU over the three.
var trioRows = []contentRow{
	// Equal but for one field each, != in it.
	{`<item xmlns:p="urn:a" q="p:x" i="1" d="1"/><item xmlns:p="urn:b" q="p:x" i="1" d="1"/>`, ""},
	{`<item q="x" i="1" d="1"/><item q="x" i="18446744073709551617" d="1"/>`, ""},
	{`<item q="x" i="1" d="1"/><item q="x" i="1" d="1.00000000000000000000000000001"/>`, ""},
	// ==, in each field.
	{`<item xmlns:p="urn:a" q="p:x" i="1" d="1"/><item xmlns:s="urn:a" q="s:x" i="01" d="1.0"/>`, "cvc-identity-constraint"},
}

// trioValid and trioInvalid are trioRows' valid and invalid contents.
const trioValid, trioInvalid = 3, 1

// manyqRows are manyq's contents, many's with e of xs:QName: a field that can
// select two nodes, whose value countSource reads.
var manyqRows = []contentRow{
	// !=.
	{`<g><e xmlns:p="urn:a">p:x</e></g><g><e xmlns:p="urn:b">p:x</e></g><g/><g/>`, ""},
	// ==.
	{`<g><e xmlns:p="urn:a">p:x</e></g><g><e xmlns:s="urn:a">s:x</e></g>`, "cvc-identity-constraint"},
	// Two e of one g (clause 3).
	{`<g><e xmlns:p="urn:a">p:x</e><e xmlns:p="urn:a">p:y</e></g>`, "cvc-identity-constraint"},
}

// manyqValid and manyqInvalid are manyqRows' valid and invalid contents.
const manyqValid, manyqInvalid = 1, 2

// manyiRows are manyi's contents, many's with e of xs:integer: a field that can
// select two nodes, whose value countSource reads.
var manyiRows = []contentRow{
	// !=.
	{`<g><e>1</e></g><g><e>18446744073709551617</e></g><g/><g/>`, ""},
	// ==.
	{`<g><e>1</e></g><g><e>01</e></g>`, "cvc-identity-constraint"},
	// Two e of one g (clause 3).
	{`<g><e>1</e><e>2</e></g>`, "cvc-identity-constraint"},
}

// manyiValid and manyiInvalid are manyiRows' valid and invalid contents.
const manyiValid, manyiInvalid = 1, 2

// manydRows are manyd's contents, many's with e of xs:decimal: a field that can
// select two nodes, whose value countSource reads.
var manydRows = []contentRow{
	// !=.
	{`<g><e>1</e></g><g><e>1.00000000000000000000000000001</e></g><g/><g/>`, ""},
	// ==.
	{`<g><e>1.0</e></g><g><e>1</e></g>`, "cvc-identity-constraint"},
	// Two e of one g (clause 3).
	{`<g><e>1</e><e>2</e></g>`, "cvc-identity-constraint"},
}

// manydValid and manydInvalid are manydRows' valid and invalid contents.
const manydValid, manydInvalid = 1, 2

// nilqRows are nilq's contents, c* of a nillable xs:QName, under the unique nilqU over
// u:c and its own value.
var nilqRows = []contentRow{
	// !=, two nilled c among them, which have no value and are no member.
	{`<c xmlns:p="urn:a">p:x</c><c xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"/><c xmlns:p="urn:b">p:x</c><c xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"/>`, ""},
	// ==, a nilled c between them.
	{`<c xmlns:p="urn:a">p:x</c><c xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"/><c xmlns:s="urn:a">s:x</c>`, "cvc-identity-constraint"},
}

// nilqValid and nilqInvalid are nilqRows' valid and invalid contents.
const nilqValid, nilqInvalid = 1, 1

// niliRows are nili's contents, c* of a nillable xs:integer, under the unique niliU over
// u:c and its own value.
var niliRows = []contentRow{
	// !=, two nilled c among them, which have no value and are no member.
	{`<c>1</c><c xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"/><c>18446744073709551617</c><c xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"/>`, ""},
	// A nilled c beside one of the zero value.
	{`<c xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"/><c>0</c>`, ""},
	// ==, a nilled c between them.
	{`<c>1</c><c xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"/><c>01</c>`, "cvc-identity-constraint"},
}

// niliValid and niliInvalid are niliRows' valid and invalid contents.
const niliValid, niliInvalid = 2, 1

// nildRows are nild's contents, c* of a nillable xs:decimal, under the unique nildU over
// u:c and its own value.
var nildRows = []contentRow{
	// !=, two nilled c among them, which have no value and are no member.
	{`<c>1</c><c xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"/><c>1.00000000000000000000000000001</c><c xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"/>`, ""},
	// A nilled c beside one of the zero value.
	{`<c xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"/><c>0.0</c>`, ""},
	// ==, a nilled c between them.
	{`<c>1</c><c xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"/><c>1.0</c>`, "cvc-identity-constraint"},
}

// nildValid and nildInvalid are nildRows' valid and invalid contents.
const nildValid, nildInvalid = 2, 1

// twiceRows are twice's contents, a then b, each of holdT, whose one t is of
// xs:decimal, under the unique twiceU over .//u:t and its own value: one particle
// at two places, which counted by particle and not by path gives twiceU no stage.
var twiceRows = []contentRow{
	{`<a><t>1</t></a><b><t>2</t></b>`, ""},
	{`<a><t>1</t></a><b><t>1.0</t></b>`, "cvc-identity-constraint"},
}

// twiceValid and twiceInvalid are twiceRows' valid and invalid contents.
const twiceValid, twiceInvalid = 1, 1

// altiRows are alti's contents, (t | s)+, t of xs:integer, under the unique altiU
// over u:t and its own value, held in a choice's alternative.
var altiRows = []contentRow{
	{`<t>1</t><s>1</s><t>18446744073709551617</t><s>1</s>`, ""},
	{`<t>1</t><s>1</s><t>01</t>`, "cvc-identity-constraint"},
}

// altiValid and altiInvalid are altiRows' valid and invalid contents.
const altiValid, altiInvalid = 1, 1

// flatiRows are flati's contents, (t{1,2} | s)+, a choice "# Particles" flattens,
// t of xs:integer, under the unique flatiU over u:t and its own value.
var flatiRows = []contentRow{
	{`<t>1</t><t>18446744073709551617</t><s>1</s>`, ""},
	{`<t>1</t><t>01</t>`, "cvc-identity-constraint"},
}

// flatiValid and flatiInvalid are flatiRows' valid and invalid contents.
const flatiValid, flatiInvalid = 1, 1

// subiRows are subi's contents, <element ref> to head, whose group tail is in, each
// of xs:integer and held as a type declared over big.Int, under the unique subiU
// over u:head|u:tail and its own value.
var subiRows = []contentRow{
	{`<head>1</head><tail>18446744073709551617</tail>`, ""},
	{`<head>1</head><tail>01</tail>`, "cvc-identity-constraint"},
}

// subiValid and subiInvalid are subiRows' valid and invalid contents.
const subiValid, subiInvalid = 1, 1

// supdRows are supd's contents, item+ of suppliedT, whose @d is of xs:decimal,
// default 1.0, and @i of xs:integer, fixed 7, under the unique supdU over both.
var supdRows = []contentRow{
	{`<item/><item d="2" i="07"/>`, ""},
	// ==, a supplied value and one the document spells.
	{`<item/><item d="1" i="07"/>`, "cvc-identity-constraint"},
}

// supdValid and supdInvalid are supdRows' valid and invalid contents.
const supdValid, supdInvalid = 1, 1

// valdRows are vald's contents, item+ of amountsT, simple content of xs:decimal,
// under the unique valdU over u:item and its own value.
var valdRows = []contentRow{
	{`<item>1</item><item>1.00000000000000000000000000001</item>`, ""},
	{`<item>1</item><item>1.0</item>`, "cvc-identity-constraint"},
}

// valdValid and valdInvalid are valdRows' valid and invalid contents.
const valdValid, valdInvalid = 1, 1

// fariRows are fari's contents, g+ of fariT, h* of bigT, under the unique fariU over
// u:g/u:h, a second level of nested type, and its @i.
var fariRows = []contentRow{
	{`<g><h i="1"/></g><g><h i="18446744073709551617"/></g>`, ""},
	{`<g><h i="1"/></g><g><h i="01"/></g>`, "cvc-identity-constraint"},
}

// fariValid and fariInvalid are fariRows' valid and invalid contents.
const fariValid, fariInvalid = 1, 1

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

// entryOf is the entry of decode, the Decode function of T, whose sealed
// interfaces' branches the options give.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, valid, invalid int, options ...codec.Option) entry {
	return entry{local, rows, valid, invalid, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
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
	entryOf("outer", DecodeOuter, outerRows, outerValid, outerInvalid),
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
	entryOf("udec", DecodeUdec, udecRows, udecValid, udecInvalid),
	entryOf("many", DecodeMany, manyRows, manyValid, manyInvalid),
	entryOf("solo", DecodeSolo, soloRows, soloValid, soloInvalid),
	entryOf("alt", DecodeAlt, altRows, altValid, altInvalid),
	entryOf("both", DecodeBoth, bothRows, bothValid, bothInvalid),
	entryOf("short", DecodeShort, shortRows, shortValid, shortInvalid),
	entryOf("uneven", DecodeUneven, unevenRows, unevenValid, unevenInvalid),
	entryOf("kmany", DecodeKmany, kmanyRows, kmanyValid, kmanyInvalid),
	entryOf("krmany", DecodeKrmany, krmanyRows, krmanyValid, krmanyInvalid),
	entryOf("krshort", DecodeKrshort, krshortRows, krshortValid, krshortInvalid),
	entryOf("downa", DecodeDowna, downaRows, downaValid, downaInvalid),
	entryOf("downb", DecodeDownb, downbRows, downbValid, downbInvalid),
	entryOf("req", DecodeReq, reqRows, reqValid, reqInvalid),
	entryOf("reqdeep", DecodeReqdeep, reqdeepRows, reqdeepValid, reqdeepInvalid),
	entryOf("altu", DecodeAltu, altuRows, altuValid, altuInvalid, codec.WithBranches[AUnion](AUnionInt(0), AUnionBoolean(false))),
	entryOf("hs", DecodeHs, hsRows, hsValid, hsInvalid),
	entryOf("hsf", DecodeHsf, hsfRows, hsfValid, hsfInvalid),
	entryOf("hp", DecodeHp, hpRows, hpValid, hpInvalid),
	entryOf("hpf", DecodeHpf, hpfRows, hpfValid, hpfInvalid),
	entryOf("hab", DecodeHab, habRows, habValid, habInvalid),
	entryOf("nhs", DecodeNhs, nhsRows, nhsValid, nhsInvalid),
	entryOf("nhsf", DecodeNhsf, nhsfRows, nhsfValid, nhsfInvalid),
	entryOf("nhp", DecodeNhp, nhpRows, nhpValid, nhpInvalid),
	entryOf("nhpf", DecodeNhpf, nhpfRows, nhpfValid, nhpfInvalid),
	entryOf("ghs", DecodeGhs, ghsRows, ghsValid, ghsInvalid),
	entryOf("hh", DecodeHh, hhRows, hhValid, hhInvalid),
	entryOf("hkr", DecodeHkr, hkrRows, hkrValid, hkrInvalid),
	entryOf("hkshort", DecodeHkshort, hkshortRows, hkshortValid, hkshortInvalid),
	entryOf("hbf", DecodeHbf, hbfRows, hbfValid, hbfInvalid),
	entryOf("nha", DecodeNha, nhaRows, nhaValid, nhaInvalid),
	entryOf("qns", DecodeQns, qnsRows, qnsValid, qnsInvalid),
	entryOf("nots", DecodeNots, notsRows, notsValid, notsInvalid),
	entryOf("bigs", DecodeBigs, bigsRows, bigsValid, bigsInvalid),
	entryOf("decs", DecodeDecs, decsRows, decsValid, decsInvalid),
	entryOf("qref", DecodeQref, qrefRows, qrefValid, qrefInvalid),
	entryOf("iref", DecodeIref, irefRows, irefValid, irefInvalid),
	entryOf("trio", DecodeTrio, trioRows, trioValid, trioInvalid),
	entryOf("manyq", DecodeManyq, manyqRows, manyqValid, manyqInvalid),
	entryOf("manyi", DecodeManyi, manyiRows, manyiValid, manyiInvalid),
	entryOf("manyd", DecodeManyd, manydRows, manydValid, manydInvalid),
	entryOf("nilq", DecodeNilq, nilqRows, nilqValid, nilqInvalid, codec.WithBranches[Nillable[QName, struct{}]](Nilled[QName, struct{}]{}, Content[QName, struct{}]{})),
	entryOf("nili", DecodeNili, niliRows, niliValid, niliInvalid, codec.WithBranches[Nillable[big.Int, struct{}]](Nilled[big.Int, struct{}]{}, Content[big.Int, struct{}]{})),
	entryOf("nild", DecodeNild, nildRows, nildValid, nildInvalid, codec.WithBranches[Nillable[big.Rat, struct{}]](Nilled[big.Rat, struct{}]{}, Content[big.Rat, struct{}]{})),
	entryOf("twice", DecodeTwice, twiceRows, twiceValid, twiceInvalid),
	entryOf("alti", DecodeAlti, altiRows, altiValid, altiInvalid, codec.WithBranches[AltiChoice](AltiChoiceT{}, AltiChoiceS{})),
	entryOf("flati", DecodeFlati, flatiRows, flatiValid, flatiInvalid, codec.WithBranches[FlatiChoice](FlatiChoiceT{}, FlatiChoiceS{})),
	entryOf("subi", DecodeSubi, subiRows, subiValid, subiInvalid, codec.WithBranches[HeadSubstitutionGroup](HeadSubstitutionGroupHead{}, HeadSubstitutionGroupTail{})),
	entryOf("supd", DecodeSupd, supdRows, supdValid, supdInvalid),
	entryOf("vald", DecodeVald, valdRows, valdValid, valdInvalid),
	entryOf("fari", DecodeFari, fariRows, fariValid, fariInvalid),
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
