package seqwildcards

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

// parseSchema parses this package's seqwildcards.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("seqwildcards.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// contentRow is one document TestDecode compares an entry and codec.Decode on,
// by the attributes its document element carries and the content it holds, and
// codec.Decode's outcome on it, as codecOutcome names it: "" for a valid one,
// which the entry decides, and otherwise the rule of codec's first violation,
// which it does not. A row whose comment names a mutation, of a function of
// codegen's fast.go, fails under it once the golden is regenerated.
type contentRow struct {
	attributes, content, codec string
}

// document is the document whose element, local in no namespace, carries row's
// attributes and holds its content, the prefix o bound to urn:o.
func document(local string, row contentRow) []byte {
	return []byte(`<` + local + ` xmlns:o="urn:o" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"` + row.attributes + `>` + row.content + `</` + local + `>`)
}

// tailRows are tail's documents, sequence(a, b?, any skip ?), a and b of xs:int.
var tailRows = []contentRow{
	{``, `<a>1</a>`, ""},
	{``, `<a>1</a><c/>`, ""},
	// Precedence (key-vpath): startCases.source rendering wildcards ahead of
	// elements decides it unequal, its b in the wildcard's field.
	{``, `<a>1</a><b>2</b>`, ""},
	// The second b is the wildcard's.
	{``, `<a>1</a><b>2</b><b>x</b>`, ""},
	{``, `<a>1</a><b>2</b><b k="1">2</b>`, ""},
	{``, `<a>1</a><c k="1"><b>x</b>t</c>`, ""},
	// Order: particleSource passing childCases no test for a wildcardChild
	// decides it.
	{``, `<a>1</a><c/><b>1</b>`, "cvc-complex-content"},
	{``, `<c/><a>1</a>`, "cvc-complex-content"},
	{``, `<a>1</a><c/><c/>`, "cvc-complex-content"},
	// The element particle's child, whatever refuses it: refusalCases
	// answering "" decides these two, the b held raw.
	{``, `<a>1</a><b k="1">2</b>`, "cvc-type"},
	{``, `<a>1</a><b xsi:nil="true"/>`, "cvc-elt"},
	{``, `<a>1</a><b>x</b>`, "cvc-type"},
}

// headRows are head's documents, sequence(any skip {2,2}, a).
var headRows = []contentRow{
	{``, `<b/><c/><a>1</a>`, ""},
	// {min occurs}: particle.short answering "" decides it.
	{``, `<b/><a>1</a>`, "cvc-complex-content"},
	{``, `<b/><c/>`, "cvc-complex-content"},
	{``, `<b/><c/><c/><a>1</a>`, "cvc-complex-content"},
}

// headHeld are head's documents codec.Decode decodes and DecodeHead leaves
// undecided: their second child, a, is the wildcard's, which holds one child,
// and the start case of the particle a, behind it, takes it.
var headHeld = []contentRow{{``, `<b/><a>q</a><a>1</a>`, ""}, {``, `<b/><a>1</a><a>1</a>`, ""}}

// siblingRows are sibling's documents, sequence(ref h, any skip not
// ##definedSibling).
var siblingRows = []contentRow{
	{``, `<h/><x/>`, ""},
	{``, `<hm/><x/>`, ""},
	{``, `<h/><u>q</u>`, ""},
	// cvc-wildcard clause 3 over h, its member and its abstract member:
	// attributesTo answering true for the name of each contained declaration
	// decides all three, for each but the head's the last two, and for the
	// abstract member's alone, which sumTerm.names leaves out, the last.
	{``, `<h/><h/>`, "cvc-complex-content"},
	{``, `<h/><hm/>`, "cvc-complex-content"},
	{``, `<h/><hb/>`, "cvc-complex-content"},
}

// groupRows are group's documents, sequence(ref h ?, any skip).
var groupRows = []contentRow{
	{``, `<x/>`, ""},
	{``, `<h>s</h><h><x/></h>`, ""},
	{``, `<hm/><u k="1"/>`, ""},
	// The abstract member is h's particle's child: attributesTo reading no
	// {abstract} decides it.
	{``, `<hb/>`, "cvc-elt"},
	// refusalCases of a sumChild answering "" decides these two.
	{``, `<h k="1"/>`, "cvc-type"},
	{``, `<hm k="1"/>`, "cvc-type"},
}

// groupHeld is group's documents codec.Decode decodes and DecodeGroup leaves
// undecided, the wildcard refusing the abstract member's name wherever it is.
var groupHeld = []contentRow{{``, `<h>s</h><hb/>`, ""}}

// behindRows are behind's documents, sequence(any skip {1,2}, a, any skip ?).
var behindRows = []contentRow{
	{``, `<x/><a>1</a>`, ""},
	{``, `<x/><y/><a>1</a><z/>`, ""},
	{``, `<a>1</a>`, "cvc-complex-content"},
	{``, `<x/><a>1</a><y/><z/>`, "cvc-complex-content"},
}

// behindHeld are behind's documents codec.Decode decodes and DecodeBehind
// leaves undecided: a child of the wildcard feedAhead cannot reach that has the
// name of a top-level declaration, or of a contained one. attributesTo answering
// true where feedAhead answers false decides both.
var behindHeld = []contentRow{{``, `<x/><a>1</a><u/>`, ""}, {``, `<x/><a>1</a><a>1</a>`, ""}}

// beyondRows are beyond's documents, sequence(any skip, b ?, any skip ?).
var beyondRows = []contentRow{
	{``, `<b>x</b>`, ""},
	{``, `<u/><b>1</b><x/>`, ""},
	{``, `<x/><b>x</b>`, "cvc-type"},
	{``, `<x/><y/><z/>`, "cvc-complex-content"},
}

// beyondHeld is beyond's document codec.Decode decodes and DecodeBeyond leaves
// undecided, as behindHeld's: feedRun answering ok true for a wildcardTerm of
// any {min occurs} decides it, b, fed for the second particle, then being the
// first wildcard's.
var beyondHeld = []contentRow{{``, `<x/><u>1</u>`, ""}}

// pastRows are past's documents, sequence(b {0,17}, any skip ?).
var pastRows = []contentRow{
	{``, strings.Repeat(`<b>1</b>`, 17) + `<x/>`, ""},
	{``, `<b>1</b><u/>`, ""},
	{``, strings.Repeat(`<b>1</b>`, 17) + `<x/><b>1</b>`, "cvc-complex-content"},
}

// pastHeld is past's document codec.Decode decodes and DecodePast leaves
// undecided, its last b the wildcard's behind more b than matcherRun:
// matcherRun 17 decides it.
var pastHeld = []contentRow{{``, strings.Repeat(`<b>1</b>`, 18), ""}}

// longRows are long's documents, sequence(b {17,17}, any skip ?).
var longRows = []contentRow{
	{``, strings.Repeat(`<b>1</b>`, 17) + `<x/>`, ""},
	{``, strings.Repeat(`<b>1</b>`, 17), ""},
	{``, strings.Repeat(`<b>1</b>`, 16) + `<x/>`, "cvc-complex-content"},
}

// longHeld is long's document codec.Decode decodes and DecodeLong leaves
// undecided: feedRun answering ok true for any {min occurs} decides it.
var longHeld = []contentRow{{``, strings.Repeat(`<b>1</b>`, 17) + `<u/>`, ""}}

// noneRows are none's documents, sequence(ref ah ?, any skip), ah abstract and
// alone in its substitution group.
var noneRows = []contentRow{
	{``, `<x/>`, ""},
	// feedRun answering ok false for a sumTerm of no member leaves it undecided.
	{``, `<u/>`, ""},
	{``, `<ah/>`, "cvc-elt"},
	{``, `<ah/><x/>`, "cvc-elt"},
}

// nilRows are nil's documents, sequence(b ?, any skip ?), b nillable.
var nilRows = []contentRow{
	{``, `<b xsi:nil="true"/><b xsi:nil="q">x</b>`, ""},
	{``, `<b>1</b>`, ""},
	// refusalCases of a nillableChild answering "" decides it.
	{``, `<b k="1">1</b>`, "cvc-type"},
	{``, `<b xsi:nil="true">1</b>`, "cvc-elt"},
}

// spacesRows are spaces' documents, sequence(any ##other ?, sequence(a, any
// ##local lax {0,2}), group(any ##other)).
var spacesRows = []contentRow{
	{``, `<a>1</a><o:x/>`, ""},
	{``, `<o:x/><a>1</a><x/><w/><o:y/>`, ""},
	// The match u of the second wildcard, at the position [1 1]: wildcardSeat.at
	// keeping the last index alone leaves it undecided.
	{``, `<a>1</a><u> 2 </u><o:y/>`, ""},
	{``, `<a>1</a><u>x</u><o:y/>`, "cvc-type"},
	{``, `<a>1</a><x/>`, "cvc-complex-content"},
	{``, `<o:x/><o:x/><a>1</a><o:y/>`, "cvc-complex-content"},
	{``, `<a>1</a><o:x/><x/><o:x/>`, "cvc-complex-content"},
}

// eitherRows are either's documents, sequence(a, choice(b, any skip)).
var eitherRows = []contentRow{
	{``, `<a>1</a><b>2</b>`, ""},
	{``, `<a>1</a><c/>`, ""},
	{``, `<a>1</a><a>x</a>`, ""},
	{``, `<a>1</a><b k="1">2</b>`, "cvc-type"},
	{``, `<a>1</a>`, "cvc-complex-content"},
	{``, `<a>1</a><b>2</b><c/>`, "cvc-complex-content"},
	{``, `<a>1</a><c/><c/>`, "cvc-complex-content"},
}

// firstRows are first's documents, sequence(a ?, choice(b, any skip)).
var firstRows = []contentRow{
	{``, `<b>1</b>`, ""},
	{``, `<a>1</a><a k="1">x</a>`, ""},
	// holdsWildcard reading no choiceSlot's alternatives decides it, held by
	// the choice's wildcard.
	{``, `<a k="1">1</a>`, "cvc-type"},
	{``, `<a>1</a>`, "cvc-complex-content"},
}

// runRows are run's documents, sequence(choice(any skip {1,2}, b), a).
var runRows = []contentRow{
	{``, `<b>1</b><a>1</a>`, ""},
	{``, `<x/><a>1</a>`, ""},
	{``, `<x/><y/><a>1</a>`, ""},
	// The repeated wildcard alternative's case ahead of a's:
	// startCases.source rendering wildcards ahead of elements decides it.
	{``, `<x/><a>1</a><a>1</a>`, "cvc-complex-content"},
	{``, `<b>1</b><x/><a>1</a>`, "cvc-complex-content"},
	{``, `<x/><b>1</b><a k="1">1</a>`, "cvc-type"},
}

// runHeld is run's document codec.Decode decodes and DecodeRun leaves
// undecided: b, which the choice's own element alternative takes at its start,
// is the wildcard's behind x.
var runHeld = []contentRow{{``, `<x/><b>1</b><a>1</a>`, ""}}

// maybebRows are maybeb's documents, sequence(choice(b ?, c), any skip ?).
var maybebRows = []contentRow{
	{``, ``, ""},
	{``, `<b>1</b><b>x</b>`, ""},
	{``, `<x/>`, ""},
	{``, `<c>1</c><c>x</c>`, ""},
	{``, `<b>1</b><c>1</c>`, ""},
	// choiceMatch.slotCases filing its cases with refuses false decides it.
	{``, `<b k="1">1</b>`, "cvc-type"},
	{``, `<b>1</b><c>1</c><x/>`, "cvc-complex-content"},
}

// afterRows are after's documents, sequence(choice(any ##other skip, b), any
// skip ?).
var afterRows = []contentRow{
	{``, `<b>1</b>`, ""},
	{``, `<o:x/><o:x/>`, ""},
	// The second b is the wildcard's, behind the choice's: feedRun of a
	// choiceTerm answering ok false leaves the first undecided, and the second
	// too.
	{``, `<b>1</b><b>x</b>`, ""},
	{``, `<o:x/><u>x</u>`, ""},
	{``, `<x/>`, "cvc-complex-content"},
}

// fillRows are fill's documents, sequence(choice(b {17,17}, c), any skip ?).
var fillRows = []contentRow{
	// feedRun answering for a choiceTerm by its first alternative of a child or
	// more, whatever that one's ok, leaves these two undecided.
	{``, `<c>1</c><u>1</u>`, ""},
	{``, `<c>1</c><b>1</b>`, ""},
	{``, `<u/>`, "cvc-complex-content"},
}

// acrossRows are across's documents, sequence(choice(any ##other skip, any
// ##local skip), b ?, any skip ?).
var acrossRows = []contentRow{
	{``, `<o:x/><b>1</b><x/>`, ""},
	{``, `<x/><y/>`, ""},
	{``, `<b>1</b>`, ""},
	{``, `<x/><b>x</b>`, "cvc-type"},
}

// acrossHeld is across's document codec.Decode decodes and DecodeAcross leaves
// undecided, as beyondHeld's: feedRun answering ok true for a choiceTerm of
// wildcards alone decides it.
var acrossHeld = []contentRow{{``, `<x/><u>1</u>`, ""}}

// overRows are over's documents, sequence(choice(any urn:o skip ?, any urn:p
// skip), any ##local skip ?).
var overRows = []contentRow{
	{``, ``, ""},
	// feedRun answering ok false for an emptiable choiceTerm of wildcards alone
	// leaves these two undecided.
	{``, `<u/>`, ""},
	{``, `<o:x/><u/>`, ""},
	{``, `<u/><o:x/>`, "cvc-complex-content"},
}

// heldRows are held's documents, sequence(a, any skip ?)+.
var heldRows = []contentRow{
	{``, `<a>1</a><a>2</a>`, ""},
	{``, `<a>1</a><b/><a>2</a><c/>`, ""},
	// {max occurs}: particleSource admitting a child of an unrepeated particle
	// behind another of it, last made i, decides it.
	{``, `<a>1</a><b/><c/>`, "cvc-complex-content"},
	{``, `<a>1</a><a k="1">2</a>`, "cvc-type"},
	{``, `<b/>`, "cvc-complex-content"},
}

// shortRows are short's documents, sequence(a, any skip {2,3}){1,2}.
var shortRows = []contentRow{
	{``, `<a>1</a><b/><c/>`, ""},
	{``, `<a>1</a><b/><c/><d/><a>2</a><b/><b/>`, ""},
	// The second a opens the next occurrence, though the wildcard, behind one a
	// alone, takes the name: heldSource rendering its own startCases'
	// wildcards ahead of heldOpens' elements leaves the first undecided, and
	// decides the second, the a in the wildcard's field.
	{``, `<a>1</a><b/><c/><a>2</a><b/><b/>`, ""},
	{``, `<a>1</a><b/><c/><a>2</a>`, "cvc-complex-content"},
	// An occurrence short of {min occurs}, the last and an earlier one:
	// heldShort answering "" decides both.
	{``, `<a>1</a><b/>`, "cvc-complex-content"},
	{``, `<a>1</a><b/><a>2</a><b/><b/>`, "cvc-complex-content"},
	{``, `<a>1</a><b/><c/><d/><e/>`, "cvc-complex-content"},
	// The a opens the next occurrence, whatever refuses it: heldOpens filing its
	// cases with refuses false decides it.
	{``, `<a>1</a><b/><c/><a k="1">2</a>`, "cvc-type"},
	{``, `<a>1</a><b/><c/><a>1</a><b/><c/><a>1</a><b/><c/>`, "cvc-complex-content"},
}

// fewRows are few's documents, sequence(any skip {0,2}).
var fewRows = []contentRow{
	{``, ``, ""},
	{``, `<x/><u>q</u>`, ""},
	// particle.room answering "" decides it.
	{``, `<x/><x/><x/>`, "cvc-complex-content"},
}

// manyRows are many's documents, sequence(any skip)+.
var manyRows = []contentRow{
	{``, `<x/>`, ""},
	{``, `<x/><hb/><a/>`, ""},
	{``, ``, "cvc-complex-content"},
}

// maybeRows are maybe's documents, sequence(any lax)?.
var maybeRows = []contentRow{
	{``, ``, ""},
	{``, `<x/>`, ""},
	{``, `<u>1</u>`, ""},
	{``, `<id>i</id>`, ""},
	{``, `<u>q</u>`, "cvc-type"},
	{``, `<x/><x/>`, "cvc-complex-content"},
}

// pairsRows are pairs' documents, sequence(any skip {2,2}){1,2}.
var pairsRows = []contentRow{
	{``, `<x/><x/>`, ""},
	{``, `<x/><x/><x/><x/>`, ""},
	// heldShort answering "" decides the first two, and particle.opens'
	// answering "" the last.
	{``, `<x/>`, "cvc-complex-content"},
	{``, `<x/><x/><x/>`, "cvc-complex-content"},
	{``, strings.Repeat(`<x/>`, 6), "cvc-complex-content"},
}

// localRows are local's documents, sequence(t, any lax), t of xs:int here and
// of xs:string at top level: a second t meets no locally declared type
// (cvc-complex-type clause 5). locallyAdmits answering true decides both.
var localRows = []contentRow{
	{``, `<t>1</t><u>2</u>`, ""},
	{``, `<t>1</t><x/>`, ""},
	{``, `<t>1</t><t>x</t>`, "cvc-complex-type"},
	{``, `<t>1</t><t>2</t>`, "cvc-complex-type"},
}

// aloneRows are alone's documents, sequence(z, any lax), which no top-level
// declaration names.
var aloneRows = []contentRow{{``, `<z>1</z><x/>`, ""}}

// aloneHeld is alone's document codec.Decode decodes and DecodeAlone leaves
// undecided, its second z of xs:int by its locally declared type, which
// codec.Decode does not assess it by, so that it decodes an ill-typed one too
// (#2081). locallyContradicted answering false decides it.
var aloneHeld = []contentRow{{``, `<z>1</z><z>2</z>`, ""}}

// rawRows are raw's documents, sequence(z, any lax ?), z, which no top-level
// declaration names, of xs:anyType itself.
var rawRows = []contentRow{
	{``, `<z><x/>t</z><x/>`, ""},
	{``, `<z/><x/><x/>`, "cvc-complex-content"},
}

// rawHeld is raw's document codec.Decode decodes and DecodeRaw leaves
// undecided, as aloneHeld's: locallyContradicted reading a name no top-level
// declaration has as one of xs:anyType's decides it.
var rawHeld = []contentRow{{``, `<z/><z/>`, ""}}

// wideRows are wide's documents, sequence(w, any lax {0,2}), w of xs:int here
// and of xs:anyType itself at top level: locallyContradicted answering false
// decides the last two.
var wideRows = []contentRow{
	{``, `<w>1</w><x/>`, ""},
	{``, `<w>1</w><w/>`, "cvc-complex-type"},
	{``, `<w>1</w><x/><w>1</w>`, "cvc-complex-type"},
}

// sameRows are same's documents, sequence(ref w, any lax {0,2}), w's locally
// declared type its top-level one: locallyContradicted answering true for each
// locally declared name leaves the first two undecided.
var sameRows = []contentRow{
	{``, `<w/><w/>`, ""},
	{``, `<w k="1"/><x/><w><x/>t</w>`, ""},
	{``, `<w/><w/><w/><w/>`, "cvc-complex-content"},
}

// strictRows are strict's documents, sequence(a, any strict *), whose matches
// of a simple type are t, u, h, hm and id, and which holds a child w raw.
var strictRows = []contentRow{
	{``, `<a>1</a>`, ""},
	{``, `<a>1</a><u> 1 </u><t/><hm>s</hm>`, ""},
	{``, `<a>1</a><w/>`, ""},
	{``, `<a>1</a><id>i</id>`, ""},
	{``, `<a>1</a><u>x</u>`, "cvc-type"},
	{``, `<a>1</a><x/>`, "cvc-assess-elt"},
	{``, `<a>1</a><hb/>`, "cvc-elt"},
	// An IDREF no ID binds: matchContentOf refuses a match of role xs:IDREF.
	{``, `<a>1</a><idr>i</idr>`, "cvc-id"},
}

// laxbothRows are laxboth's documents, sequence(a ?, any lax) under a lax
// {attribute wildcard} whose declared matches are fix, of a fixed 5, aid, of
// xs:ID, and aidr, of xs:IDREF.
var laxbothRows = []contentRow{
	{` aid="a" aidr="a" fix=" 05"`, `<u>1</u>`, ""},
	{` aid="a"`, `<a>1</a><x k="1">t</x>`, ""},
	// The IDREF bound by the match id's value.
	{` aidr="a"`, `<id>a</id>`, ""},
	{` aidr="b"`, `<x/>`, "cvc-id"},
	{` fix="6"`, `<x/>`, "cvc-attribute"},
	// An ID on the raw child too (cvc-id clause 2): rawContentOf rendering no
	// laxAttributeTest decides it.
	{` aid="a"`, `<x aid="a"/>`, "cvc-id"},
}

// laxbothHeld is laxboth's document codec.Decode decodes and DecodeLaxboth
// leaves undecided: an IDREF bound by the raw child's ID.
var laxbothHeld = []contentRow{{` aidr="a"`, `<x aid="a"/>`, ""}}

// skipbothRows are skipboth's documents, laxboth's but for a skip wildcard
// child, whose own attributes are unassessed (cvc-assess-elt clause 2), and a
// strict {attribute wildcard}.
var skipbothRows = []contentRow{
	{` aid="a" aidr="a" fix=" 05"`, `<x/>`, ""},
	{` aid="a"`, `<x aid="a"/>`, ""},
	{` aidr="a"`, `<x aid="a"/>`, "cvc-id"},
	{` fix="6"`, `<x/>`, "cvc-attribute"},
}

// nestbothRows are nestboth's documents, one or more m of laxboth's type.
var nestbothRows = []contentRow{
	{``, `<m fix=" 05"><u>1</u></m><m><a>1</a><x/></m>`, ""},
	{``, `<m aid="a"><x/></m>`, ""},
	{``, `<m><id>a</id></m>`, ""},
	{``, `<m fix="6"><x/></m>`, "cvc-attribute"},
	{``, `<m aid="a"><x/></m><m aid="a"><u>1</u></m>`, "cvc-id"},
	{``, `<m><id>a</id></m><m><id>a</id></m>`, "cvc-id"},
	{``, `<m aidr="a"><x/></m>`, "cvc-id"},
}

// kidRows are kid's documents, sequence(n ?, any skip ?), n of deep's inner
// type.
var kidRows = []contentRow{
	{``, `<n k="1"><a>1</a><x/></n><n j="1"/>`, ""},
	{``, `<n><a>1</a><a k="1">1</a></n>`, ""},
	// refusalCases of a nestedChild answering "" decides it.
	{``, `<n j="1"><a>1</a></n>`, "cvc-complex-type"},
	{``, `<n k="1"><a>x</a></n>`, "cvc-type"},
}

// deepRows are deep's documents, sequence(m, any skip ?), m a held sequence(n,
// any lax ?)+ and n a sequence(a, any skip ?) under an attribute use k.
var deepRows = []contentRow{
	{``, `<m><n><a>1</a></n></m>`, ""},
	{``, `<m><n k="1"><a>1</a><a>x</a></n><x/><n><a>2</a><x/></n><u>1</u></m><m/>`, ""},
	{``, `<m><n><a>1</a></n><n><a>2</a></n></m>`, ""},
	{``, `<m><n><a>1</a></n><n j="1"><a>2</a></n></m>`, "cvc-complex-type"},
	{``, `<m><n><a>1</a></n><x/><n j="1"><a>2</a></n></m>`, "cvc-complex-type"},
	{``, `<m><n><a>1</a><x/><x/></n></m>`, "cvc-complex-content"},
	{``, `<m><n><a>1</a><x/><a>1</a></n></m>`, "cvc-complex-content"},
	{``, `<m><n><a>1</a></n><x/><x/></m>`, "cvc-complex-content"},
	{``, `<m><n><a k="1">1</a></n></m>`, "cvc-type"},
	{``, `<m><x/></m>`, "cvc-complex-content"},
}

// usesRows are uses' documents, sequence(a, any skip ?) under two attribute
// uses of xs:int, d of a default 7 and f of a fixed 5.
var usesRows = []contentRow{
	// Both uses absent: startSource writing no supplied value decides it
	// unequal, D and F zero.
	{``, `<a>1</a><x/>`, ""},
	// fixedChain adding no stage decides it.
	{` f="6"`, `<a>1</a><x/>`, "cvc-au"},
}

// nestusesRows are nestuses' documents, sequence(n ?, any skip ?), n of uses'
// type: usesRows' two mutations decide them the same way.
var nestusesRows = []contentRow{
	{``, `<n><a>1</a><x/></n><x/>`, ""},
	{``, `<n f="6"><a>1</a><x/></n><x/>`, "cvc-au"},
}

// altRows are alt's documents, c | sequence(a, any skip ?).
var altRows = []contentRow{
	{``, `<c>1</c>`, ""},
	{``, `<a>1</a>`, ""},
	{``, `<a>1</a><x/>`, ""},
	// Behind a, the wildcard alone may take a child of c's name, or of a's.
	{``, `<a>1</a><c k="1">x</c>`, ""},
	{``, `<a>1</a><a>x</a>`, ""},
	{``, `<x/>`, "cvc-complex-content"},
	{``, `<c>1</c><x/>`, "cvc-complex-content"},
	{``, `<a>1</a><x/><x/>`, "cvc-complex-content"},
	{``, `<a k="1">1</a>`, "cvc-type"},
}

// altsRows are alts' documents, (c | sequence(a, b ?, any skip ?))+.
var altsRows = []contentRow{
	{``, `<a>1</a><b>1</b><x/><c>1</c><a>1</a><x/>`, ""},
	{``, `<a>1</a><c>1</c>`, ""},
	// Precedence (key-vpath): startCases.source rendering wildcards ahead of
	// elements decides it unequal, its b in the wildcard's field.
	{``, `<a>1</a><b>2</b>`, ""},
	// The second b is the wildcard's.
	{``, `<a>1</a><b>2</b><b k="1">x</b>`, ""},
	// The element particle's child, whatever refuses it: choiceSource filing no
	// refusal under the continuing test decides it.
	{``, `<a>1</a><b k="1">2</b>`, "cvc-type"},
	{``, `<a>1</a><c k="1">2</c>`, "cvc-type"},
	{``, `<a>1</a><x/><x/>`, "cvc-complex-content"},
	{``, `<a>1</a><x/><b>1</b>`, "cvc-complex-content"},
}

// moreRows are more's documents, (c | sequence(a, any skip {1,2}))+: behind the
// wildcard's first child, a c or an a opens the next occurrence and the wildcard
// may take one more child.
var moreRows = []contentRow{
	{``, `<a>1</a><x/><x/><c>1</c>`, ""},
	// startCases.source rendering wildcards ahead of elements decides it unequal,
	// its c in the wildcard's field, and leaves the next undecided.
	{``, `<a>1</a><x/><c>1</c>`, ""},
	{``, `<a>1</a><x/><a>1</a><x/>`, ""},
	// choiceSource filing no refusal under the opening test decides both.
	{``, `<a>1</a><x/><c k="1">2</c>`, "cvc-type"},
	{``, `<a>1</a><x/><a xsi:nil="true"/>`, "cvc-elt"},
	{``, `<a>1</a>`, "cvc-complex-content"},
	{``, `<a>1</a><x/><x/><x/>`, "cvc-complex-content"},
}

// moreHeld are more's documents codec.Decode decodes and DecodeMore leaves
// undecided: their second child, the wildcard's, has the name of a particle that
// opens the next occurrence, whose start or refusal case takes it.
var moreHeld = []contentRow{{``, `<a>1</a><c>1</c>`, ""}, {``, `<a>1</a><a k="1">1</a>`, ""}}

// nestaltsRows are nestalts' documents, sequence(n), n of alts' type.
var nestaltsRows = []contentRow{
	{``, `<n><a>1</a><x/><c>1</c></n>`, ""},
	{``, `<n><a>1</a><c k="1">1</c></n>`, "cvc-type"},
	{``, `<n><a>1</a><x/><x/></n>`, "cvc-complex-content"},
}

// wholeRows are whole's documents, (c | sequence(a, any skip, b))+.
var wholeRows = []contentRow{
	{``, `<a>1</a><x/><b>1</b><c>1</c>`, ""},
	{``, `<a>1</a><b>x</b><b>1</b>`, ""},
	{``, `<a>1</a><x/>`, "cvc-complex-content"},
	{``, `<a>1</a><c>1</c>`, "cvc-complex-content"},
	{``, `<a>1</a><b>1</b><c>1</c>`, "cvc-complex-content"},
}

// wholeHeld are whole's documents codec.Decode decodes and DecodeWhole leaves
// undecided: their second child is the wildcard's, and the start case of a
// particle that opens the next occurrence takes it.
var wholeHeld = []contentRow{{``, `<a>1</a><c/><b>1</b>`, ""}, {``, `<a>1</a><a>1</a><b>1</b>`, ""}}

// altwRows are altw's documents, (any lax | sequence(b, w)){1,2}, w of xs:int
// here and of xs:anyType itself at top level, so that no w is the wildcard's
// (cvc-complex-type clause 5): locallyContradicted answering false decides the
// last three.
var altwRows = []contentRow{
	{``, `<b>1</b><w>1</w><x/>`, ""},
	{``, `<b>1</b><w>x</w>`, "cvc-type"},
	{``, `<w>1</w>`, "cvc-complex-type"},
	{``, `<x/><w/>`, "cvc-complex-type"},
	{``, `<b>1</b><w>1</w><w>1</w>`, "cvc-complex-type"},
}

// underRows are under's documents, c | sequence(a, (b | sequence(z ?, any skip
// {1,2}))).
var underRows = []contentRow{
	{``, `<c>1</c>`, ""},
	{``, `<a>1</a><b>1</b>`, ""},
	{``, `<a>1</a><x/><x/>`, ""},
	{``, `<a>1</a><z>1</z><x/>`, ""},
	// Behind z, the wildcard alone may take a child of b's name, of z's or of
	// c's: alternativeTerms giving sequenceTerms the index 0 for each group
	// alternative, or wildcardSeat.behind dropping the terms its receiver has
	// ahead already, leaves both undecided.
	{``, `<a>1</a><z>1</z><b k="1">x</b>`, ""},
	{``, `<a>1</a><z>1</z><z>x</z><c/>`, ""},
	{``, `<a>1</a><z>1</z>`, "cvc-complex-content"},
	{``, `<a>1</a>`, "cvc-complex-content"},
	{``, `<a>1</a><z k="1">1</z>`, "cvc-type"},
	{``, `<a>1</a><b k="1">1</b>`, "cvc-type"},
	{``, `<a>1</a><b>1</b><x/>`, "cvc-complex-content"},
	{``, `<a>1</a><x/><x/><x/>`, "cvc-complex-content"},
}

// ownRows are own's documents, c | (a | any skip).
var ownRows = []contentRow{
	{``, `<a>1</a>`, ""},
	{``, `<x/>`, ""},
	// sequenceTerms giving a choice in its place the index k, not first+k,
	// leaves it undecided.
	{``, `<u>q</u>`, ""},
	{``, `<c>x</c>`, "cvc-type"},
	{``, `<x/><x/>`, "cvc-complex-content"},
}

// slotRows are slot's documents, sequence(a, (c | sequence(b, any skip {1,2})),
// z ?).
var slotRows = []contentRow{
	{``, `<a>1</a><c>1</c><z>1</z>`, ""},
	{``, `<a>1</a><b>1</b><x/><x/><z>1</z>`, ""},
	{``, `<a>1</a><b>1</b><c k="1">x</c>`, ""},
	// Precedence of the particle behind the choice: startCases.join filing the
	// choice's wildcard cases as elements' decides it unequal.
	{``, `<a>1</a><b>1</b><x/><z>1</z>`, ""},
	// particleSource reading no wildcard below a choiceSlot (holdsWildcard)
	// decides it.
	{``, `<a>1</a><b>1</b><x/><z k="1">1</z>`, "cvc-type"},
	{``, `<a>1</a><c>1</c><x/>`, "cvc-complex-content"},
	{``, `<a>1</a><b>1</b>`, "cvc-complex-content"},
	{``, `<a>1</a><b>1</b><x/><x/><x/>`, "cvc-complex-content"},
}

// slotHeld is slot's document codec.Decode decodes and DecodeSlot leaves
// undecided: its z is the wildcard's, which holds one child, and the start case
// of the particle z, behind it, takes it.
var slotHeld = []contentRow{{``, `<a>1</a><b>1</b><z>1</z>`, ""}}

// aheadRows are ahead's documents, sequence((sequence(a, b) | c), any skip ?).
var aheadRows = []contentRow{
	{``, `<c>1</c><x/>`, ""},
	{``, `<a>1</a><b>1</b><x/>`, ""},
	// feedRun giving a choice's group alternative the children of its first
	// particle alone leaves these two undecided.
	{``, `<a>1</a><b>1</b><b>x</b>`, ""},
	{``, `<c>1</c><c k="1"/>`, ""},
	{``, `<a>1</a><x/>`, "cvc-complex-content"},
	{``, `<a>1</a><b k="1">1</b>`, "cvc-type"},
	{``, `<a>1</a><b>1</b><x/><x/>`, "cvc-complex-content"},
}

// beginRows are the documents of begin, (sequence(any skip {1,2}, a) | b), and
// nestbegin's k.
var beginRows = []contentRow{
	// startCases.file adding a child's refusal ahead of its start case leaves
	// these three undecided.
	{``, `<b>1</b>`, ""},
	{``, `<x/><a>1</a>`, ""},
	{``, `<x/><y/><a>1</a>`, ""},
	// The wildcard may take one child more, but the first a is the particle a's,
	// whatever refuses it (key-vpath): choiceSource's behind reading no leaf that
	// follows a wildcard one decides it, that a held raw.
	{``, `<x/><a k="1">1</a><a>1</a>`, "cvc-type"},
	{``, `<x/><a>1</a><a>1</a>`, "cvc-complex-content"},
	{``, `<x/><y/><z/><a>1</a>`, "cvc-complex-content"},
	{``, `<x/><y/>`, "cvc-complex-content"},
}

// beginHeld is begin's document codec.Decode decodes and its entry leaves
// undecided, as runHeld's: b, which the choice's other alternative takes at its
// start, is the wildcard's behind x.
var beginHeld = []contentRow{{``, `<x/><b>1</b><a>1</a>`, ""}}

// beginxRows are beginx's and its nested k's, beginRows' in mixed content: the
// same mutations fail the first two and the third.
var beginxRows = []contentRow{
	{``, `g<x/>g<a>1</a>g`, ""},
	{``, `g<x/>g<y/>g<a>1</a>g`, ""},
	{``, `g<x/>g<a k="1">1</a>g<a>1</a>g`, "cvc-type"},
}

// optionRows are the documents of option, (sequence(any skip {2,3} not b, n ?) |
// b), and nestoption's k, n of empty content: beginRows' two mutations fail the
// first and the second.
var optionRows = []contentRow{
	{``, `<x/><x/><n/>`, ""},
	{``, `<x/><x/><n j="1"/>`, "cvc-complex-type"},
	{``, `<x/><x/><x/>`, ""},
}

// optionHeld is option's document codec.Decode decodes and its entry leaves
// undecided, as headHeld's: its n is the wildcard's, which still needs one child.
var optionHeld = []contentRow{{``, `<x/><n/>`, ""}}

// boundRows are the documents of boundtail, sequence(m ?, any lax {0,2}),
// boundturn, sequence(m, any lax ?)+, boundslot, sequence(m ?, (b | any lax), c
// ?), and boundpick, c | sequence(m, any lax ?), and of their nested k's, m's i
// of xs:ID and its r of xs:IDREF.
var boundRows = []contentRow{
	{``, `<m/><u>1</u>`, ""},
	{``, `<m/><w/>`, ""},
	// The match id binds a to its parent, and m's i to m (§3.17.5.2 sic-id):
	// bindSource rendering nothing decides the second and leaves the first
	// undecided.
	{``, `<m r="a"/><id>a</id>`, ""},
	{``, `<m i="a"/><id>a</id>`, "cvc-id"},
	// The raw child's own aid binds it: laxAttributeTest listing no attribute
	// decides it.
	{``, `<m i="a"/><x aid="a"/>`, "cvc-id"},
	// The child is the particle m's, which refuses its k.
	{``, `<m k="1"/><x/>`, "cvc-complex-type"},
}

// boundHeld is the document of each that codec.Decode decodes and the entry
// leaves undecided, x held raw but for its declared attribute.
var boundHeld = []contentRow{{``, `<m/><x aid="a"/>`, ""}}

// mixRows are the documents of mixtail, mixturn, mixslot and mixpick, and of
// their nested k's: bound's types in mixed content, their wildcards strict,
// and mixpick's choice repeated, with text in every gap.
var mixRows = []contentRow{
	{``, `g<m/>g<u>1</u>g`, ""},
	// wildcardChild.admits reading no name of namedWildcard's held leaves it
	// undecided.
	{``, `g<m/>g<w>t<x/></w>g`, ""},
	{``, `g<m r="a"/>g<id>a</id>g`, ""},
	{``, `g<m i="a"/>g<id>a</id>g`, "cvc-id"},
	{``, `g<m/>g<x/>g`, "cvc-assess-elt"},
}

// soleRows are sole's documents, sequence(k {1,2}), k of mixed content that is a
// sequence(any skip {0,2}).
var soleRows = []contentRow{
	{``, `<k>g<x/>g<u>q</u>g</k><k/>`, ""},
	{``, `<k>g</k>`, ""},
	{``, `<k>g<x/><x/><x/></k>`, "cvc-complex-content"},
}

// twiceRows are twice's documents, sequence(sequence(a, b ?){2,2}, any lax ?).
var twiceRows = []contentRow{
	// feedRun giving a heldTerm no children leaves it undecided.
	{``, `<a>1</a><a>1</a><t>1</t>`, ""},
	{``, `<a>1</a><b>1</b><a>1</a><x/>`, ""},
	{``, `<a>1</a><t>1</t>`, "cvc-complex-content"},
	{``, `<a>1</a><a>1</a><b k="1">1</b>`, "cvc-type"},
}

// picksRows are picks' documents, sequence((a | b){2,3}, any lax {0,2}).
var picksRows = []contentRow{
	// feedRun giving a choiceTerm's alternative's children once leaves it
	// undecided.
	{``, `<a>1</a><b>1</b><t>1</t><t>1</t>`, ""},
	{``, `<b>1</b><a>1</a><b>1</b><x/>`, ""},
	{``, `<a>1</a><t>1</t>`, "cvc-complex-content"},
}

// onceRows are once's documents, sequence(sequence(a, b ?){1,2}, any skip ?).
var onceRows = []contentRow{
	{``, `<a>1</a><x/>`, ""},
	{``, `<a>1</a><a>1</a><u/>`, ""},
	{``, `<a>1</a><a k="1">1</a>`, "cvc-type"},
	// choiceMatch.slotCases filing no refusal for a leaf that continues an
	// occurrence decides it.
	{``, `<a>1</a><b k="1">1</b>`, "cvc-type"},
}

// onceHeld is once's document codec.Decode decodes and DecodeOnce leaves
// undecided, its third a the wildcard's behind {max occurs} occurrences of the
// group: feedRun giving a group its children {max occurs} times decides it.
var onceHeld = []contentRow{{``, `<a>1</a><a>1</a><a/>`, ""}}

// seventeenRows are seventeen's documents, sequence(sequence(a, b ?){17,17}, any
// skip ?).
var seventeenRows = []contentRow{{``, strings.Repeat(`<a>1</a>`, 17) + `<x/>`, ""}}

// seventeenHeld is seventeen's document codec.Decode decodes and
// DecodeSeventeen leaves undecided: feedRun answering ok true for a group of any
// {min occurs} decides it.
var seventeenHeld = []contentRow{{``, strings.Repeat(`<a>1</a>`, 17) + `<u/>`, ""}}

// nested is rows, the content of each that of a child k.
func nested(rows []contentRow) []contentRow {
	inside := slices.Clone(rows)
	for i, r := range inside {
		inside[i].content = `<k>` + r.content + `</k>`
	}
	return inside
}

// codecOutcome names err, codec.Decode's error: "" for none, the Rule of its
// first violation for a charged instance, and the text of any other error.
func codecOutcome(err error) string {
	if err == nil {
		return ""
	}
	var fault *xsderr.Error
	if violations := codec.ViolationsOf(err); len(violations) > 0 {
		return string(violations[0].Rule)
	}
	if errors.As(err, &fault) {
		return string(fault.Rule)
	}
	return err.Error()
}

// entry is one declaration's entry under test: the local name of its document
// element; its rows; held, the documents codec.Decode decodes and the entry
// leaves undecided; and check, which holds the entry to both arms of the
// contract package codegen's doc states under "The Emitter seam" on doc, and
// reports whether it decided doc and codec.Decode's outcome on it.
type entry struct {
	local      string
	rows, held []contentRow
	check      func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, whose sealed
// interfaces' branches the options give.
func entryOf[T any](local string, decode func([]byte) (T, error), rows, held []contentRow, options ...codec.Option) entry {
	return entry{local, rows, held, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		t.Helper()
		want, cerr := codec.Decode[T](schema, strict.New(), doc, options...)
		got, err := decode(doc)
		if err != nil {
			var zero T
			if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
				t.Errorf("%q: the entry of %T answers (%+v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, got, err)
			}
			return false, codecOutcome(cerr)
		}
		if cerr != nil || !reflect.DeepEqual(got, *want) {
			t.Errorf("%q: the entry of %T decides %#v, codec.Decode gives (%#v, %v)", doc, got, got, want, cerr)
		}
		return true, codecOutcome(cerr)
	}}
}

// hBranches are the branches of h's substitution group.
var hBranches = codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupHm{})

// entries are the entries, in seqwildcards.xsd's order.
var entries = []entry{
	entryOf("tail", DecodeTail, tailRows, nil),
	entryOf("head", DecodeHead, headRows, headHeld),
	entryOf("sibling", DecodeSibling, siblingRows, nil, hBranches),
	entryOf("group", DecodeGroup, groupRows, groupHeld, hBranches),
	entryOf("behind", DecodeBehind, behindRows, behindHeld),
	entryOf("beyond", DecodeBeyond, beyondRows, beyondHeld),
	entryOf("past", DecodePast, pastRows, pastHeld),
	entryOf("long", DecodeLong, longRows, longHeld),
	entryOf("none", DecodeNone, noneRows, nil, codec.WithBranches[AhSubstitutionGroup]()),
	entryOf("nil", DecodeNil, nilRows, nil, codec.WithBranches[Nillable[int32, struct{}]](Nilled[int32, struct{}]{}, Content[int32, struct{}]{})),
	entryOf("spaces", DecodeSpaces, spacesRows, nil),
	entryOf("either", DecodeEither, eitherRows, nil, codec.WithBranches[EitherChoice](EitherChoiceB{}, EitherChoiceAny{})),
	entryOf("first", DecodeFirst, firstRows, nil, codec.WithBranches[FirstChoice](FirstChoiceB{}, FirstChoiceAny{})),
	entryOf("run", DecodeRun, runRows, runHeld, codec.WithBranches[RunChoice](RunChoiceAny{}, RunChoiceB{})),
	entryOf("maybeb", DecodeMaybeb, maybebRows, nil, codec.WithBranches[MaybebChoice](MaybebChoiceB{}, MaybebChoiceC{})),
	entryOf("after", DecodeAfter, afterRows, nil, codec.WithBranches[AfterChoice](AfterChoiceAny{}, AfterChoiceB{})),
	entryOf("fill", DecodeFill, fillRows, nil, codec.WithBranches[FillChoice](FillChoiceB{}, FillChoiceC{})),
	entryOf("across", DecodeAcross, acrossRows, acrossHeld, codec.WithBranches[AcrossChoice](AcrossChoiceAny{}, AcrossChoiceAny2{})),
	entryOf("over", DecodeOver, overRows, nil, codec.WithBranches[OverChoice](OverChoiceAny{}, OverChoiceAny2{})),
	entryOf("held", DecodeHeld, heldRows, nil),
	entryOf("short", DecodeShort, shortRows, nil),
	entryOf("few", DecodeFew, fewRows, nil),
	entryOf("many", DecodeMany, manyRows, nil),
	entryOf("maybe", DecodeMaybe, maybeRows, nil),
	entryOf("pairs", DecodePairs, pairsRows, nil),
	entryOf("local", DecodeLocal, localRows, nil),
	entryOf("alone", DecodeAlone, aloneRows, aloneHeld),
	entryOf("raw", DecodeRaw, rawRows, rawHeld),
	entryOf("wide", DecodeWide, wideRows, nil),
	entryOf("same", DecodeSame, sameRows, nil),
	entryOf("strict", DecodeStrict, strictRows, nil),
	entryOf("laxboth", DecodeLaxboth, laxbothRows, laxbothHeld),
	entryOf("skipboth", DecodeSkipboth, skipbothRows, nil),
	entryOf("nestboth", DecodeNestboth, nestbothRows, nil),
	entryOf("kid", DecodeKid, kidRows, nil),
	entryOf("deep", DecodeDeep, deepRows, nil),
	entryOf("uses", DecodeUses, usesRows, nil),
	entryOf("nestuses", DecodeNestuses, nestusesRows, nil),
	entryOf("alt", DecodeAlt, altRows, nil, codec.WithBranches[Alt](AltC{}, AltSequence{})),
	entryOf("alts", DecodeAlts, altsRows, nil, codec.WithBranches[AltsChoice](AltsChoiceC{}, AltsChoiceSequence{})),
	entryOf("nestalts", DecodeNestalts, nestaltsRows, nil, codec.WithBranches[AltsChoice](AltsChoiceC{}, AltsChoiceSequence{})),
	entryOf("more", DecodeMore, moreRows, moreHeld, codec.WithBranches[MoreChoice](MoreChoiceC{}, MoreChoiceSequence{})),
	entryOf("whole", DecodeWhole, wholeRows, wholeHeld, codec.WithBranches[WholeChoice](WholeChoiceC{}, WholeChoiceSequence{})),
	entryOf("altw", DecodeAltw, altwRows, nil, codec.WithBranches[AltwChoice](AltwChoiceAny{}, AltwChoiceSequence{})),
	entryOf("under", DecodeUnder, underRows, nil, codec.WithBranches[Under](UnderC{}, UnderSequence{}), codec.WithBranches[UnderChoice](UnderChoiceB{}, UnderChoiceSequence{})),
	entryOf("own", DecodeOwn, ownRows, nil, codec.WithBranches[Own](OwnC{}, OwnChoice{}), codec.WithBranches[OwnChoice2](OwnChoice2A{}, OwnChoice2Any{})),
	entryOf("slot", DecodeSlot, slotRows, slotHeld, codec.WithBranches[SlotChoice](SlotChoiceC{}, SlotChoiceSequence{})),
	entryOf("ahead", DecodeAhead, aheadRows, nil, codec.WithBranches[AheadChoice](AheadChoiceSequence{}, AheadChoiceC{})),
	entryOf("begin", DecodeBegin, beginRows, beginHeld, codec.WithBranches[Begin](BeginSequence{}, BeginB{})),
	entryOf("nestbegin", DecodeNestbegin, nested(beginRows), nested(beginHeld), codec.WithBranches[Start](StartSequence{}, StartB{})),
	entryOf("beginx", DecodeBeginx, beginxRows, nil, codec.WithBranches[StartMixedChoice](StartMixedChoiceSequence{}, StartMixedChoiceB{})),
	entryOf("nestbeginx", DecodeNestbeginx, nested(beginxRows), nil, codec.WithBranches[StartMixedChoice](StartMixedChoiceSequence{}, StartMixedChoiceB{})),
	entryOf("option", DecodeOption, optionRows, optionHeld, codec.WithBranches[Option](OptionSequence{}, OptionB{})),
	entryOf("nestoption", DecodeNestoption, nested(optionRows), nested(optionHeld), codec.WithBranches[Trailing](TrailingSequence{}, TrailingB{})),
	entryOf("boundtail", DecodeBoundtail, boundRows, boundHeld),
	entryOf("nestboundtail", DecodeNestboundtail, nested(boundRows), nested(boundHeld)),
	entryOf("boundturn", DecodeBoundturn, boundRows, boundHeld),
	entryOf("nestboundturn", DecodeNestboundturn, nested(boundRows), nested(boundHeld)),
	entryOf("boundslot", DecodeBoundslot, boundRows, boundHeld, codec.WithBranches[LaxSlotChoice](LaxSlotChoiceB{}, LaxSlotChoiceAny{})),
	entryOf("nestboundslot", DecodeNestboundslot, nested(boundRows), nested(boundHeld), codec.WithBranches[LaxSlotChoice](LaxSlotChoiceB{}, LaxSlotChoiceAny{})),
	entryOf("boundpick", DecodeBoundpick, boundRows, boundHeld, codec.WithBranches[Boundpick](BoundpickC{}, BoundpickSequence{})),
	entryOf("nestboundpick", DecodeNestboundpick, nested(boundRows), nested(boundHeld), codec.WithBranches[LaxPick](LaxPickC{}, LaxPickSequence{})),
	entryOf("mixtail", DecodeMixtail, mixRows, nil),
	entryOf("nestmixtail", DecodeNestmixtail, nested(mixRows), nil),
	entryOf("mixturn", DecodeMixturn, mixRows, nil),
	entryOf("nestmixturn", DecodeNestmixturn, nested(mixRows), nil),
	entryOf("mixslot", DecodeMixslot, mixRows, nil, codec.WithBranches[StrictSlotChoice](StrictSlotChoiceB{}, StrictSlotChoiceAny{})),
	entryOf("nestmixslot", DecodeNestmixslot, nested(mixRows), nil, codec.WithBranches[StrictSlotChoice](StrictSlotChoiceB{}, StrictSlotChoiceAny{})),
	entryOf("mixpick", DecodeMixpick, mixRows, nil, codec.WithBranches[StrictPickChoice](StrictPickChoiceC{}, StrictPickChoiceSequence{})),
	entryOf("nestmixpick", DecodeNestmixpick, nested(mixRows), nil, codec.WithBranches[StrictPickChoice](StrictPickChoiceC{}, StrictPickChoiceSequence{})),
	entryOf("sole", DecodeSole, soleRows, nil),
	entryOf("twice", DecodeTwice, twiceRows, nil),
	entryOf("picks", DecodePicks, picksRows, nil, codec.WithBranches[PicksChoice](PicksChoiceA{}, PicksChoiceB{})),
	entryOf("once", DecodeOnce, onceRows, onceHeld),
	entryOf("seventeen", DecodeSeventeen, seventeenRows, seventeenHeld),
}

// TestDecode holds each entry to codec.Decode on each of its rows, which it
// decides exactly where codec.Decode decodes it, and on its held documents,
// which it leaves undecided and codec.Decode decodes, and codec.Decode to the
// outcome each names.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		t.Run(e.local, func(t *testing.T) {
			for _, row := range e.rows {
				decided, outcome := e.check(t, schema, document(e.local, row))
				if outcome != row.codec {
					t.Errorf("%s%s: codec.Decode's outcome is %q, want %q", row.attributes, row.content, outcome, row.codec)
				}
				if decided != (row.codec == "") {
					t.Errorf("%s%s: the entry decided it: %v, where codec's outcome is %q", row.attributes, row.content, decided, row.codec)
				}
			}
			for _, row := range e.held {
				if decided, outcome := e.check(t, schema, document(e.local, row)); decided || outcome != "" {
					t.Errorf("held %s%s: the entry decided it: %v, and codec.Decode's outcome is %q", row.attributes, row.content, decided, outcome)
				}
			}
		})
	}
}
