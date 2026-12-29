package supplied

import (
	"errors"
	"math"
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

// parseSchema parses this package's supplied.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("supplied.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// row is one document TestDecode compares an entry and codec.Decode on: the
// attribute specifications its document element's start tag carries, that
// element's content, and codec.Decode's outcome, as codecOutcome names it.
type row struct {
	attrs, content, codec string
}

// document is the document whose element, local in urn:supplied, holds r: its
// start tag binds the prefix xsi, and its DOCTYPE declares the unparsed entity
// pic.
func document(local string, r row) []byte {
	return []byte(`<!DOCTYPE ` + local + ` [<!NOTATION g SYSTEM "g"><!ENTITY pic SYSTEM "p" NDATA g>]>` +
		`<` + local + ` xmlns="urn:supplied" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ` + r.attrs + `>` + r.content + `</` + local + `>`)
}

// The simple roots: a comment is no character, so that the element holding one
// alone is empty (cvc-elt clause 5.1), and white space alone is, so that the
// element holding it is mapped as it stands (clause 5.2.1).
var (
	// rRows are r's, xs:int fixed 1.
	rRows = []row{
		{``, ``, ""},
		{``, `<!--c-->`, ""},
		{``, `<?p i?><![CDATA[]]>`, ""},
		{``, `1`, ""},
		// The next two are undecided where the fixed value is compared as a lexical.
		{``, `01`, ""},
		{``, ` 1 `, ""},
		{``, `2`, "cvc-elt"},
		{``, ` `, "cvc-type"},
		{``, `<x/>`, "cvc-type"},
	}
	// dRows are d's, xs:int default 7.
	dRows = []row{
		{``, ``, ""},
		// Undecided where a default is tested as a fixed value is.
		{``, `8`, ""},
		// Decided where white space alone is empty.
		{``, ` `, "cvc-type"},
		{`xsi:nil="true"`, ``, "cvc-elt"},
	}
	// sRows are s's, xs:string fixed abc.
	sRows = []row{
		{``, ``, ""},
		{``, `abc`, ""},
		// Decided where white space alone is empty.
		{``, ` `, "cvc-elt"},
		{``, ` abc`, "cvc-elt"},
	}
	// sdRows are those of the xs:string roots of a default.
	sdRows = []row{
		{``, ``, ""},
		// Held as " ", where white space alone taken as empty holds the default.
		{``, ` `, ""},
		{``, `x`, ""},
	}
	// efRows are ef's, xs:string fixed to the empty string.
	efRows = []row{
		{``, ``, ""},
		{``, ` `, "cvc-elt"},
	}
	// tkRows are tk's, xs:token fixed "a b".
	tkRows = []row{
		{``, ``, ""},
		{``, ` a  b `, ""},
		{``, `ab`, "cvc-elt"},
	}
	// bdRows are bd's, xs:boolean default true.
	bdRows = []row{
		{``, ``, ""},
		{``, `0`, ""},
		{``, ` `, "cvc-type"},
	}
	// bRows are b's, xs:boolean fixed true.
	bRows = []row{
		{``, ``, ""},
		{``, `true`, ""},
		// Undecided where the fixed value is compared as a lexical.
		{``, `1`, ""},
		{``, ` 1 `, ""},
		{``, `0`, "cvc-elt"},
		{``, `false`, "cvc-elt"},
		{``, ` `, "cvc-type"},
	}
	// decRows are dec's, xs:decimal fixed 1.50.
	decRows = []row{
		{``, ``, ""},
		{``, `01.5`, ""},
		{``, `1.51`, "cvc-elt"},
	}
	// dblRows are dbl's, xs:double fixed 0, which TestDecodeZeroSign holds to its
	// sign.
	dblRows = []row{
		{``, ``, ""},
		{``, `0E5`, ""},
		{``, `-0`, ""},
		{``, `1`, "cvc-elt"},
		{``, `NaN`, "cvc-elt"},
	}
	// hexRows are hex's, xs:hexBinary fixed 0a.
	hexRows = []row{
		{``, ``, ""},
		{``, `0A`, ""},
		{``, `0B`, "cvc-elt"},
	}
	// dayRows are day's, xs:date fixed 2000-01-01Z.
	dayRows = []row{
		{``, ``, ""},
		{``, `2000-01-01+00:00`, ""},
		{``, `2000-01-01`, "cvc-elt"},
		{``, `2000-01-02Z`, "cvc-elt"},
	}
	// stampRows are stamp's, xs:dateTimeStamp fixed 2000-01-01T00:00:00Z.
	stampRows = []row{
		{``, ``, ""},
		{``, `2000-01-01T01:00:00+01:00`, ""},
		{``, `2000-01-01T01:00:00Z`, "cvc-elt"},
	}
	// durRows are dur's, xs:duration fixed P1Y.
	durRows = []row{
		{``, ``, ""},
		{``, `P12M`, ""},
		{``, `P365D`, "cvc-elt"},
	}
	// ymdRows are ymd's, xs:yearMonthDuration default P1Y.
	ymdRows = []row{
		{``, ``, ""},
		{``, `P2M`, ""},
	}
	// ymdfRows are ymdf's, xs:yearMonthDuration fixed P1Y, dtdfRows dtdf's,
	// xs:dayTimeDuration fixed P1D, and daysRows days', i+ of dtdf's type and
	// constraint.
	ymdfRows = []row{
		{``, ``, ""},
		{``, `P1Y`, ""},
		{``, `P12M`, ""},
		{``, `P13M`, "cvc-elt"},
	}
	dtdfRows = []row{
		{``, ``, ""},
		{``, `P1D`, ""},
		{``, `PT24H`, ""},
		{``, `P2D`, "cvc-elt"},
	}
	daysRows = []row{
		{``, `<i/><i>PT24H</i>`, ""},
		{``, `<i/><i>P2D</i>`, "cvc-elt"},
	}
	// exactRows are exact's, xs:precisionDecimal default 1.0.
	exactRows = []row{
		{``, ``, ""},
		{``, `INF`, ""},
	}
	// exactfRows are exactf's, xs:precisionDecimal fixed 1.
	exactfRows = []row{
		{``, ``, ""},
		// Undecided where the fixed value is compared by identity.
		{``, `1.0`, ""},
		{``, `1.01`, "cvc-elt"},
		{``, `NaN`, "cvc-elt"},
		{``, `x`, "cvc-type"},
	}
	// anyfRows are anyf's, xs:anySimpleType fixed 1, and anyfHeld the documents
	// codec.Decode finds the same value in, which no one form stands for.
	anyfRows = []row{
		{``, ``, ""},
		{``, `1`, ""},
		{``, `2`, "cvc-elt"},
	}
	anyfHeld = []row{
		{``, `01`, ""},
		{``, `1.0`, ""},
	}
	// entRows are ent's, xs:ENTITY default pic, an unparsed entity, and enteRows
	// ente's, default none, which is not (cvc-simple-type clause 3).
	entRows = []row{
		{``, ``, ""},
		{``, `none`, "cvc-type"},
	}
	enteRows = []row{
		{``, ``, "cvc-type"},
		{``, `pic`, ""},
	}
	// rangedRows are ranged's, fixed 5 after an enumeration of 4 and 5.
	rangedRows = []row{
		{``, ``, ""},
		{``, `5`, ""},
		{``, `4`, "cvc-elt"},
		{``, `6`, "cvc-type"},
	}
	// lRows are l's, a list of xs:int default "1 2".
	lRows = []row{
		{``, ``, ""},
		// Held as no item, where white space alone taken as empty holds two.
		{``, ` `, ""},
		{``, `3`, ""},
	}
	// lentRows are lent's, xs:ENTITIES default "pic none".
	lentRows = []row{
		{``, ``, "cvc-type"},
		{``, `pic`, ""},
	}
	// uRows are u's, a union of xs:int and xs:boolean default true.
	uRows = []row{
		{``, ``, ""},
		{``, `0`, ""},
		{``, ` `, "cvc-type"},
	}
	// adRows are ad's, xs:anyType itself default abc, which supplies no Text.
	adRows = []row{
		{``, ``, ""},
		{``, `q`, ""},
		{``, `<z/>`, ""},
	}
)

// scRows are sc's, simple content over xs:int default 4, and scfRows scf's,
// fixed 4.
var (
	scRows = []row{
		{`k="1"`, ``, ""},
		{``, `<!--c-->`, ""},
		{`k="1"`, `5`, ""},
		{``, ` `, "cvc-complex-type"},
	}
	scfRows = []row{
		{`k="1"`, ``, ""},
		{``, `04`, ""},
		{``, `5`, "cvc-elt"},
	}
)

// The nillable roots: a nilled element is supplied nothing (cvc-elt clause 5.1),
// and one of a fixed {value constraint} is invalid (clause 3.2.3.2).
var (
	nvRows = []row{
		{``, ``, ""},
		{`xsi:nil="false"`, ``, ""},
		// Undecided where the value is supplied ahead of the test of nilled.
		{`xsi:nil="true"`, ``, ""},
		{``, `8`, ""},
		{`xsi:nil="true"`, `7`, "cvc-elt"},
		{`xsi:nil="false"`, ` `, "cvc-type"},
	}
	nfRows = []row{
		{``, ``, ""},
		{``, `07`, ""},
		{``, `8`, "cvc-elt"},
		{`xsi:nil="true"`, ``, "cvc-elt"},
	}
	// nfHeld are nf's documents codec.Decode decodes and DecodeNf leaves
	// undecided, as its declaration is emitted as not nillable.
	nfHeld = []row{
		{`xsi:nil="false"`, ``, ""},
	}
	nvsRows = []row{
		{`k="1"`, ``, ""},
		{`xsi:nil="0"`, ``, ""},
		{`xsi:nil="true" k="1"`, ``, ""},
		{``, `5`, ""},
	}
	// nvaRows are nva's, simple content default 4 with a use k default 2, which a
	// nilled element is supplied all the same.
	nvaRows = []row{
		{``, ``, ""},
		{`k="5"`, ``, ""},
		{``, `6`, ""},
		{`xsi:nil="true"`, ``, ""},
		{``, ` `, "cvc-complex-type"},
	}
	nlRows = []row{
		{``, ``, ""},
		{`xsi:nil="true"`, ``, ""},
		{``, `2 3`, ""},
	}
)

// The particles.
var (
	// oRows are o's, i* of xs:int fixed 1.
	oRows = []row{
		// Undecided or unequal where an absent element is supplied a value.
		{``, ``, ""},
		{``, `<i/><i>1</i><i> 01 </i><i/>`, ""},
		{``, `<i>2</i>`, "cvc-elt"},
		{``, `<i/><i> </i>`, "cvc-type"},
	}
	// o1Rows are o1's, i? of xs:int default 1 and v? of none.
	o1Rows = []row{
		{``, ``, ""},
		{``, `<i/>`, ""},
		{``, `<i>2</i><v>3</v>`, ""},
		// Decided where the value of i is supplied to v.
		{``, `<i/><v/>`, "cvc-type"},
	}
	// twoRows are two's, p, q, t and n of one type of simple content, whose {value
	// constraint} is none, default 4, fixed 5 and, of a nillable n, default 6.
	twoRows = []row{
		// Unequal where one decode function maps q's, t's and n's content.
		{``, `<p k="1">1</p><q k="2"/><t/><n/>`, ""},
		{``, `<q>9</q><t>05</t><n xsi:nil="true" k="1"/>`, ""},
		{``, `<n xsi:nil="false">7</n>`, ""},
		// Decided where p's decode function is q's or t's.
		{``, `<p/>`, "cvc-complex-type"},
		{``, `<t>4</t>`, "cvc-elt"},
		{``, `<q> </q>`, "cvc-complex-type"},
	}
	// cuRows are cu's: a union default true, xs:int nillable default 7, repeated, a
	// nillable union default true, xs:int nillable fixed 7, xs:anyType itself
	// default abc and xs:precisionDecimal default 2.0.
	cuRows = []row{
		{``, ``, ""},
		{``, `<u/><n/><n xsi:nil="true"/><n xsi:nil="false"/><n>8</n><nu/><nf/><a/><x/>`, ""},
		{``, `<u>0</u><nu xsi:nil="true"/><nf>07</nf><a>q</a><x>1</x>`, ""},
		{``, `<nu xsi:nil="false">1</nu><a><z/></a>`, ""},
		{``, `<u> </u>`, "cvc-type"},
		{``, `<n> </n>`, "cvc-type"},
		{``, `<nu> </nu>`, "cvc-type"},
		{``, `<nf>8</nf>`, "cvc-elt"},
		{``, `<nf xsi:nil="true"/>`, "cvc-elt"},
	}
	// bsRows are bs's, b* of xs:boolean fixed false and s? of xs:anyAtomicType fixed
	// a.
	bsRows = []row{
		{``, ``, ""},
		{``, `<b/><b>0</b><b>false</b><s/>`, ""},
		{``, `<s>a</s>`, ""},
		{``, `<b/><b>1</b>`, "cvc-elt"},
		{``, `<s>b</s>`, "cvc-elt"},
	}
	// mRows are m's, a sequence of i, xs:int fixed 1, and n, of a nested type of j,
	// xs:int default 3, and k?, xs:string fixed z; and mmRows mm's, whose one
	// child is of m's type.
	mRows = []row{
		{``, `<i/><n><j/></n>`, ""},
		{``, `<i>1</i><n><j>4</j><k/></n>`, ""},
		{``, `<i>2</i><n><j/></n>`, "cvc-elt"},
		{``, `<i/><n><j> </j></n>`, "cvc-type"},
		{``, `<i/><n><j/><k>y</k></n>`, "cvc-elt"},
		{``, `<i/><n/>`, "cvc-complex-content"},
	}
	mmRows = []row{
		{``, `<m><i/><n><j/></n></m>`, ""},
		{``, `<m><i/><n><j/><k>z</k></n></m>`, ""},
		{``, `<m><i/><n><j> </j></n></m>`, "cvc-type"},
		{``, `<m><i>2</i><n><j/></n></m>`, "cvc-elt"},
		{``, `<m><i/><n><j/><k> </k></n></m>`, "cvc-elt"},
	}
	// chRows are ch's, a choice of a, xs:int fixed 1, and b{1,2}, xs:string
	// default x, and flRows fl's, two occurrences of one that "# Particles"
	// flattens, a occurring at most twice.
	chRows = []row{
		{``, `<a/>`, ""},
		{``, `<b/><b>y</b>`, ""},
		{``, `<a>2</a>`, "cvc-elt"},
		{``, ``, "cvc-complex-content"},
	}
	flRows = []row{
		{``, `<a/><b/>`, ""},
		{``, `<a>01</a><a/><a/>`, ""},
		{``, `<b>y</b><b/>`, ""},
		{``, `<a/><a>2</a>`, "cvc-elt"},
		{``, `<b/><a> </a>`, "cvc-type"},
	}
	// hlRows are hl's, (a, b){1,2} of ch's a and b, and alRows al's, all(a, b?).
	hlRows = []row{
		{``, `<a/><b/><a>1</a><b>y</b>`, ""},
		{``, `<a/><b/><a>2</a><b/>`, "cvc-elt"},
		{``, `<a> </a><b/>`, "cvc-type"},
	}
	alRows = []row{
		{``, `<b/><a/>`, ""},
		{``, `<a>1</a>`, ""},
		{``, `<b/><a>2</a>`, "cvc-elt"},
	}
	// rfRows are rf's, an <element ref> to r, one to d, repeated, and one to ad.
	rfRows = []row{
		{``, `<r/>`, ""},
		{``, `<r>01</r><d/><d>8</d><ad/>`, ""},
		{``, `<r>2</r>`, "cvc-elt"},
		{``, `<r/><d> </d>`, "cvc-type"},
	}
	// sgRows are sg's, an <element ref>, repeated, to the head of a substitution
	// group of head, default 1, sm, default 2, sf, fixed 3, and sn, with no {value
	// constraint}, each of xs:int.
	sgRows = []row{
		// Unequal where a member is supplied its head's value.
		{``, `<head/><sm/><sf/><sn>4</sn><sm>9</sm>`, ""},
		{``, `<sn/>`, "cvc-type"},
		{``, `<sf>1</sf>`, "cvc-elt"},
		{``, `<sm> </sm>`, "cvc-type"},
	}
)

// The particles of a choice's model group alternative, whose {value constraint}s
// a decode function of the choice, not of a sequence, supplies and tests.
var (
	// altRows are alt's, altr's and, each inside h and pick, altn's: a choice of a,
	// xs:int default 7, and (b, c), b of xs:string default x and c of xs:int fixed 1.
	altRows = []row{
		{``, `<a/>`, ""},
		{``, `<a>8</a>`, ""},
		// Unequal where b is supplied nothing and undecided where c is.
		{``, `<b/><c/>`, ""},
		// Held as " ", where white space alone taken as empty holds the default.
		{``, `<b> </b><c>01</c>`, ""},
		{``, `<b>y</b><c><!--c--></c>`, ""},
		// Decided where white space alone is empty.
		{``, `<a> </a>`, "cvc-type"},
		{``, `<b/><c> </c>`, "cvc-type"},
		// Decided where the fixed value is not tested.
		{``, `<b/><c>2</c>`, "cvc-elt"},
		{``, `<b/>`, "cvc-complex-content"},
		{``, `<c/>`, "cvc-complex-content"},
		{``, ``, "cvc-complex-content"},
	}
	// altsRows are alts', a repeated choice of a, xs:int fixed 1, and (b?, c,
	// d{0,2}), b and c alt's and d of xs:int default 3.
	altsRows = []row{
		{``, `<a/><b/><c/><d/><d>4</d><a>01</a>`, ""},
		// The second item holds no b and no d, the first's variable's values.
		{``, `<b/><c/><d/><c/>`, ""},
		{``, `<b/><c/><a>2</a>`, "cvc-elt"},
		{``, `<c/><c>2</c>`, "cvc-elt"},
		{``, `<c/><d> </d>`, "cvc-type"},
		{``, `<b/><a/>`, "cvc-complex-content"},
	}
	// altpRows are altp's, a sequence of altr's choice and d?, xs:int fixed 3.
	altpRows = []row{
		{``, `<b/><c/><d/>`, ""},
		{``, `<a/><d>03</d>`, ""},
		{``, `<b> </b><c>1</c>`, ""},
		{``, `<b/><c>2</c>`, "cvc-elt"},
		{``, `<b/><c> </c><d/>`, "cvc-type"},
		{``, `<b/><c/><d>4</d>`, "cvc-elt"},
	}
	// altkRows are altk's, a or a sequence of an optional u, of a union default
	// true, q and t, of Sh default 4 and fixed 5, n, nk and nq, nillable, of xs:int
	// default 7, a union default true and Sh default 6, any, of xs:anyType itself
	// default abc, e, xs:ENTITY default none, and an <element ref> to sg's head,
	// and then a choice of v, xs:int default 8, and w, xs:string fixed z.
	altkRows = []row{
		{``, `<v/>`, ""},
		{``, `<w/>`, ""},
		{``, `<u/><q k="1"/><t/><n/><nk/><nq k="2"/><any/><e>pic</e><head/><w>z</w>`, ""},
		{``, `<u>0</u><q>9</q><t>05</t><n>8</n><nk>1</nk><nq>3</nq><any>q</any><sm/><v>9</v>`, ""},
		// Unequal where a child is supplied its value ahead of the test of nilled.
		{``, `<n xsi:nil="true"/><nk xsi:nil="true"/><nq xsi:nil="true" k="2"/><v/>`, ""},
		{``, `<n xsi:nil="false"/><nk xsi:nil="0"/><nq xsi:nil="false"/><sf/><v/>`, ""},
		{``, `<n xsi:nil="true"> </n><v/>`, "cvc-elt"},
		{``, `<u> </u><v/>`, "cvc-type"},
		{``, `<q> </q><v/>`, "cvc-complex-type"},
		{``, `<t>4</t><v/>`, "cvc-elt"},
		{``, `<n> </n><v/>`, "cvc-type"},
		{``, `<nk> </nk><v/>`, "cvc-type"},
		{``, `<nq> </nq><v/>`, "cvc-complex-type"},
		{``, `<e/><v/>`, "cvc-type"},
		{``, `<sf>1</sf><v/>`, "cvc-elt"},
		{``, `<v> </v>`, "cvc-type"},
		{``, `<w> </w>`, "cvc-elt"},
	}
	// altwRows are altw's, a child of any name, lax, or alt's b and c, and altwHeld's
	// first is decided where wildcardDecisionOf reads no {value constraint}, its
	// second where rawFollowed reads none, and its third where locallyContradicted
	// answers false: the wildcard's, of the locally declared type of c, which
	// codec.Decode does not assess it by (#2081).
	altwRows = []row{
		{``, `<b/><c/>`, ""},
		{``, `<plain>4</plain>`, ""},
		{``, `<b/><c>2</c>`, "cvc-elt"},
		{``, `<b/>`, "cvc-complex-content"},
		{``, `<r>2</r>`, "cvc-elt"},
	}
	altwHeld = []row{
		{``, `<r>1</r>`, ""},
		{``, `<ad>q</ad>`, ""},
		{``, `<c>2</c>`, ""},
	}
)

// within is rows, each one's content inside before and after.
func within(before string, rows []row, after string) []row {
	inside := slices.Clone(rows)
	for i, r := range inside {
		inside[i].content = before + r.content + after
	}
	return inside
}

// The rows of a supplied value in the document's other checks.
var (
	// idsRows are ids', an xs:ID default a and an xs:IDREF, and refsRows refs', an
	// xs:IDREF default a and an xs:ID.
	idsRows = []row{
		{``, `<i/><ref>a</ref>`, ""},
		{``, `<i>b</i><ref>b</ref>`, ""},
		{``, `<i/><ref>b</ref>`, "cvc-id"},
	}
	refsRows = []row{
		{``, `<ref/><i>a</i>`, ""},
		{``, `<ref>b</ref><i>b</i>`, ""},
		{``, `<ref/>`, "cvc-id"},
		{``, `<ref/><i>b</i>`, "cvc-id"},
	}
	// idnRows are idn's, i?, xs:ID fixed a, n* and m?/n+ of NI: i?, xs:ID default a,
	// r?, xs:IDREF default a, and an xs:ID attribute. A child's ID binds the element
	// holding it (§3.17.5.2 iib-binding clause 2), so one value supplied in two
	// elements binds two (cvc-id clause 2).
	idnRows = []row{
		{`to="a"`, `<i/>`, ""},
		{`to="a"`, `<n><i/></n>`, ""},
		{`to="a"`, `<m><n><i/></n></m>`, ""},
		{``, `<i/><n><r/></n><m><n><r/></n></m>`, ""},
		{``, `<i/><n><i>b</i></n><n id="c"/>`, ""},
		// The two bind one element.
		{``, `<n id="a"><i/><r/></n>`, ""},
		{`to="a"`, ``, "cvc-id"},
		{`to="a"`, `<n/>`, "cvc-id"},
		{``, `<n><r/></n>`, "cvc-id"},
		{``, `<i/><n><i/></n>`, "cvc-id"},
		{``, `<i/><n><i>a</i></n>`, "cvc-id"},
		{``, `<i>a</i><n><i/></n>`, "cvc-id"},
		{``, `<i/><n id="a"/>`, "cvc-id"},
		{``, `<n><i/></n><n><i/></n>`, "cvc-id"},
		{``, `<n id="a"/><n><i/></n>`, "cvc-id"},
		{``, `<n><i/></n><m><n><i/></n></m>`, "cvc-id"},
		{``, `<m><n><i/></n><n><i>a</i></n></m>`, "cvc-id"},
	}
	// idvRows are idv's, v* and vf? of simple content of xs:ID, default a and fixed
	// b, each with an xs:ID attribute, and w* of xs:IDREF, default a.
	idvRows = []row{
		{``, `<v/><w/>`, ""},
		{``, `<v/><v/><v>a</v><vf/><w>b</w>`, ""},
		{``, `<v id="b"/>`, ""},
		{``, `<w/>`, "cvc-id"},
		{``, `<v>b</v><w/>`, "cvc-id"},
		{``, `<v id="a"/>`, "cvc-id"},
		{``, `<v id="b"/><vf/>`, "cvc-id"},
		{``, `<vf>a</vf>`, "cvc-elt"},
	}
	// idkRows are idk's nillable k*, xs:ID default a, kv?, simple content of it
	// default b, and kr*, xs:IDREF default a, and an n of NI: a nilled element has no
	// value.
	idkRows = []row{
		{``, `<k/><kr/>`, ""},
		{``, `<k xsi:nil="false"/><kv/><kr>b</kr><kr xsi:nil="0"/>`, ""},
		// The three bind one element.
		{``, `<k/><k/><k>a</k>`, ""},
		{``, `<k xsi:nil="true"/><kr xsi:nil="true"/>`, ""},
		{``, `<k xsi:nil="true"/><n><i/></n>`, ""},
		{``, `<k xsi:nil="true"/><kr/>`, "cvc-id"},
		{``, `<kr/>`, "cvc-id"},
		{``, `<kv xsi:nil="true"/><kr>b</kr>`, "cvc-id"},
		{``, `<k/><n><i/></n>`, "cvc-id"},
		{``, `<k/><n id="a"/>`, "cvc-id"},
		{``, `<kv/><n id="b"/>`, "cvc-id"},
		{``, `<kv id="b"/>`, "cvc-id"},
	}
	// idgRows are idg's c*, h* and f*, whose types hold an xs:ID default a and an
	// xs:IDREF of value a in a model group alternative, a held sequence and a
	// flattened choice.
	idgRows = []row{
		{``, `<c><y>1</y><i/><r/></c>`, ""},
		{``, `<c><z>1</z><y>1</y><i/><y>2</y><i/></c><h><i>b</i><r/></h><f><r/></f>`, ""},
		{``, `<h><i/><r/><i/></h>`, ""},
		{``, `<c><y>1</y><r/></c><f><i/><i/><r/></f>`, ""},
		{``, `<c><y>1</y><r/></c>`, "cvc-id"},
		{``, `<c><y>1</y><i>b</i><r/></c>`, "cvc-id"},
		{``, `<h><i>b</i><r/></h>`, "cvc-id"},
		{``, `<f><r/></f>`, "cvc-id"},
		{``, `<c><y>1</y><i/></c><c><y>1</y><i/></c>`, "cvc-id"},
		{``, `<c><y>1</y><i/></c><c><y>1</y><i>a</i></c>`, "cvc-id"},
		{``, `<h><i/></h><h><i/></h>`, "cvc-id"},
		{``, `<f><i/></f><f><i/></f>`, "cvc-id"},
		{``, `<c><y>1</y><i/></c><h><i/></h>`, "cvc-id"},
		{``, `<h><i/></h><f><i>a</i></f>`, "cvc-id"},
	}
	// idcRows, idhRows, idfRows and idlRows are those of the roots whose content is a
	// choice with such an alternative, such a held sequence, such a flattened choice
	// and an all, each with an n of NI.
	idcRows = []row{
		{``, `<y>1</y><i/><r/>`, ""},
		{``, `<y>1</y><i/><y>1</y><i>a</i><n><r/></n>`, ""},
		{``, `<n><i/></n><y>1</y><r/>`, ""},
		{``, `<y>1</y><r/>`, "cvc-id"},
		{``, `<n><r/></n>`, "cvc-id"},
		{``, `<y>1</y><i/><n><i/></n>`, "cvc-id"},
		{``, `<n id="a"/><y>1</y><i/>`, "cvc-id"},
	}
	idhRows = []row{
		{``, `<i/><r/><i/><n><r/></n>`, ""},
		{``, `<i>b</i><r/><n><i/></n>`, ""},
		{``, `<i>b</i><r/>`, "cvc-id"},
		{``, `<i/><n><i/></n>`, "cvc-id"},
		{``, `<i/><n id="a"/>`, "cvc-id"},
	}
	idfRows = []row{
		{``, `<i/><i>a</i><r/><n><r/></n>`, ""},
		{``, `<r/><n><i/></n>`, ""},
		{``, `<r/>`, "cvc-id"},
		{``, `<i/><n><i/></n>`, "cvc-id"},
		{``, `<n id="a"/><i/>`, "cvc-id"},
	}
	idlRows = []row{
		{``, `<r/><n/><i/>`, ""},
		{``, `<r/><n><i/></n>`, ""},
		{``, `<r/>`, "cvc-id"},
		{``, `<n><i/></n><i/>`, "cvc-id"},
		{``, `<i/><n id="a"/>`, "cvc-id"},
	}
	// entsRows are ents', two of xs:ENTITY, default pic and none.
	entsRows = []row{
		{``, `<e/><f>pic</f>`, ""},
		{``, `<f/>`, "cvc-type"},
	}
	// unRows are un's, m+ of xs:int default 5 under a unique, and kkRows kk's, m?
	// fixed 5 under a key.
	unRows = []row{
		{``, `<m/>`, ""},
		{``, `<m/><m>6</m>`, ""},
		{``, `<m/><m/>`, "cvc-identity-constraint"},
		{``, `<m/><m>5</m>`, "cvc-identity-constraint"},
	}
	kkRows = []row{
		{``, `<m/>`, ""},
		{``, `<m>05</m>`, ""},
		{``, ``, "cvc-identity-constraint"},
		{``, `<m>6</m>`, "cvc-elt"},
	}
)

// The rows of a wildcard and of raw content over a constrained declaration's
// name, each of which its {value constraint} refuses: no match's function and no
// raw hold tests cvc-elt clause 5.
var (
	w1Rows = []row{
		{``, `<plain>4</plain>`, ""},
		{``, `<r>2</r>`, "cvc-elt"},
	}
	// w1Held's second and third are decided where wildcardDecisionOf reads no
	// {value constraint}.
	w1Held = []row{
		{``, `<r/>`, ""},
		{``, `<r>1</r>`, ""},
		{``, `<d>8</d>`, ""},
	}
	lxRows = []row{
		{``, `<plain>4</plain>`, ""},
		{``, `<z/>`, ""},
		{``, `<raw>4</raw>`, ""},
		{``, `<r>w</r>`, "cvc-type"},
	}
	// lxHeld, opHeld's second and rawHeld name ad, of xs:anyType itself and a
	// default, and are decided where rawFollowed reads no {value constraint}.
	lxHeld = []row{
		{``, `<ad>q</ad>`, ""},
	}
	// opRows are op's, i of xs:int default 1 under a suffix {open content} of a lax
	// wildcard, and opHeld's first is decided where wildcardDecisionOf reads no
	// {value constraint}.
	opRows = []row{
		{``, `<i/>`, ""},
		{``, `<i/><plain>4</plain><z/>`, ""},
		{``, `<i/><r>2</r>`, "cvc-elt"},
		{``, `<i> </i><z/>`, "cvc-type"},
	}
	opHeld = []row{
		{``, `<i/><r>1</r>`, ""},
		{``, `<i/><ad>q</ad>`, ""},
	}
	rawRows = []row{
		{``, `<raw/>`, ""},
		{``, `<r>w</r>`, "cvc-type"},
	}
	rawHeld = []row{
		{``, `<ad/>`, ""},
	}
)

// The rows of the types an AppendN's shape has.
var (
	apdRows = []row{
		{`k="v"`, `<i/><i>x</i>`, ""},
	}
	apcRows = []row{
		{``, `<i/><i>4</i>`, ""},
	}
	apfRows = []row{
		{``, `<i/><i>03</i>`, ""},
		{``, `<i>4</i>`, "cvc-elt"},
	}
	apeRows = []row{
		{``, `<i/><i>x</i>`, ""},
	}
)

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
// document element; its rows; held, the documents codec.Decode decodes and the
// entry leaves undecided; and check, which runs checkEntry on doc and names
// codec.Decode's outcome on it.
type entry struct {
	local string
	rows  []row
	held  []row
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, whose sealed
// interfaces' branches the options give.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []row, options ...codec.Option) entry {
	return entry{local, rows, nil, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// holding is e with held.
func (e entry) holding(held []row) entry {
	e.held = held
	return e
}

// arms are the arms of PrecisionDecimal.
var arms = codec.WithPrecisionDecimalArms[PrecisionDecimalValue](PrecisionDecimalValueNumerical{}, PrecisionDecimalValuePositiveInfinity{}, PrecisionDecimalValueNegativeInfinity{}, PrecisionDecimalValueNotANumber{})

// sums are the branches of the substitution group of head.
var sums = codec.WithBranches[HeadSubstitutionGroup](HeadSubstitutionGroupHead{}, HeadSubstitutionGroupSm{}, HeadSubstitutionGroupSf{}, HeadSubstitutionGroupSn{})

// armsOf is the arms of the Nillable of T and A.
func armsOf[T, A any]() codec.Option {
	return codec.WithBranches[Nillable[T, A]](Nilled[T, A]{}, Content[T, A]{})
}

// entries are the entries, in supplied.xsd's order.
var entries = []entry{
	entryOf("r", DecodeR, rRows),
	entryOf("d", DecodeD, dRows),
	entryOf("s", DecodeS, sRows),
	entryOf("sd", DecodeSd, sdRows),
	entryOf("es", DecodeEs, sdRows),
	entryOf("ef", DecodeEf, efRows),
	entryOf("quote", DecodeQuote, sdRows),
	entryOf("tk", DecodeTk, tkRows),
	entryOf("bd", DecodeBd, bdRows),
	entryOf("b", DecodeB, bRows),
	entryOf("dec", DecodeDec, decRows),
	entryOf("dbl", DecodeDbl, dblRows),
	entryOf("hex", DecodeHex, hexRows),
	entryOf("day", DecodeDay, dayRows),
	entryOf("stamp", DecodeStamp, stampRows),
	entryOf("dur", DecodeDur, durRows),
	entryOf("ymd", DecodeYmd, ymdRows),
	entryOf("ymdf", DecodeYmdf, ymdfRows),
	entryOf("dtdf", DecodeDtdf, dtdfRows),
	entryOf("dtdn", DecodeDtdn, dtdfRows),
	entryOf("exact", DecodeExact, exactRows, arms),
	entryOf("any", DecodeAny, sdRows),
	entryOf("anyf", DecodeAnyf, anyfRows).holding(anyfHeld),
	entryOf("ent", DecodeEnt, entRows),
	entryOf("ente", DecodeEnte, enteRows),
	entryOf("ranged", DecodeRanged, rangedRows),
	entryOf("l", DecodeL, lRows),
	entryOf("lent", DecodeLent, lentRows),
	entryOf("u", DecodeU, uRows, codec.WithBranches[UUnion](UUnionInt(0), UUnionBoolean(false))),
	entryOf("ad", DecodeAd, adRows),
	entryOf("sc", DecodeSc, scRows),
	entryOf("scf", DecodeScf, scfRows),
	entryOf("nv", DecodeNv, nvRows, armsOf[Nv, struct{}]()),
	entryOf("nf", DecodeNf, nfRows).holding(nfHeld),
	entryOf("nvs", DecodeNvs, nvsRows, armsOf[Nvs, NvsAttributes]()),
	entryOf("nl", DecodeNl, nlRows, armsOf[Nl, struct{}]()),
	entryOf("nva", DecodeNva, nvaRows, armsOf[Nva, NvaAttributes]()),
	entryOf("o", DecodeO, oRows),
	entryOf("o1", DecodeO1, o1Rows),
	entryOf("days", DecodeDays, daysRows),
	entryOf("two", DecodeTwo, twoRows, armsOf[Sh, ShAttributes]()),
	entryOf("cu", DecodeCu, cuRows, arms, armsOf[int32, struct{}](), armsOf[NuUnion, struct{}](), codec.WithBranches[CuUUnion](CuUUnionInt(0), CuUUnionBoolean(false)), codec.WithBranches[NuUnion](NuUnionInt(0), NuUnionBoolean(false))),
	entryOf("bs", DecodeBs, bsRows),
	entryOf("m", DecodeM, mRows),
	entryOf("mm", DecodeMm, mmRows),
	entryOf("ch", DecodeCh, chRows, codec.WithBranches[Ch](ChA{}, ChB{})),
	entryOf("fl", DecodeFl, flRows, codec.WithBranches[FlChoice](FlChoiceA{}, FlChoiceB{})),
	entryOf("hl", DecodeHl, hlRows),
	entryOf("al", DecodeAl, alRows),
	entryOf("rf", DecodeRf, rfRows),
	entryOf("alt", DecodeAlt, altRows, codec.WithBranches[Alt](AltA{}, AltSequence{})),
	entryOf("altr", DecodeAltr, altRows, codec.WithBranches[Altr](AltrA{}, AltrSequence{})),
	entryOf("alts", DecodeAlts, altsRows, codec.WithBranches[AltsChoice](AltsChoiceA{}, AltsChoiceSequence{})),
	entryOf("altp", DecodeAltp, altpRows, codec.WithBranches[AltpChoice](AltpChoiceA{}, AltpChoiceSequence{})),
	entryOf("altk", DecodeAltk, altkRows, codec.WithBranches[Altk](AltkA{}, AltkSequence{}), codec.WithBranches[AltkChoice](AltkChoiceV{}, AltkChoiceW{}), codec.WithBranches[AltkUUnion](AltkUUnionInt(0), AltkUUnionBoolean(false)), codec.WithBranches[NkUnion](NkUnionInt(0), NkUnionBoolean(false)), armsOf[int32, struct{}](), armsOf[NkUnion, struct{}](), armsOf[Sh, ShAttributes](), sums),
	entryOf("altn", DecodeAltn, within(`<h><pick>`, altRows, `</pick></h>`), codec.WithBranches[Pick](PickA{}, PickSequence{})),
	entryOf("altw", DecodeAltw, altwRows, codec.WithBranches[Altw](AltwAny{}, AltwSequence{})).holding(altwHeld),
	entryOf("head", DecodeHead, dRows),
	entryOf("sm", DecodeSm, dRows),
	entryOf("sf", DecodeSf, []row{{``, ``, ""}, {``, `03`, ""}, {``, `1`, "cvc-elt"}}),
	entryOf("sn", DecodeSn, []row{{``, `1`, ""}, {``, ``, "cvc-type"}}),
	entryOf("sg", DecodeSg, sgRows, sums),
	entryOf("ids", DecodeIds, idsRows),
	entryOf("refs", DecodeRefs, refsRows),
	entryOf("idn", DecodeIdn, idnRows),
	entryOf("idv", DecodeIdv, idvRows),
	entryOf("idk", DecodeIdk, idkRows, armsOf[string, struct{}](), armsOf[VI, VIAttributes]()),
	entryOf("idg", DecodeIdg, idgRows, codec.WithBranches[CIChoice](CIChoiceZ{}, CIChoiceSequence{}), codec.WithBranches[FIChoice](FIChoiceI{}, FIChoiceR{})),
	entryOf("idc", DecodeIdc, idcRows, codec.WithBranches[IdcChoice](IdcChoiceN{}, IdcChoiceSequence{})),
	entryOf("idh", DecodeIdh, idhRows),
	entryOf("idf", DecodeIdf, idfRows, codec.WithBranches[IdfChoice](IdfChoiceI{}, IdfChoiceR{}, IdfChoiceN{})),
	entryOf("idl", DecodeIdl, idlRows),
	entryOf("ents", DecodeEnts, entsRows),
	entryOf("un", DecodeUn, unRows),
	entryOf("kk", DecodeKk, kkRows),
	entryOf("w1", DecodeW1, w1Rows).holding(w1Held),
	entryOf("lx", DecodeLx, lxRows).holding(lxHeld),
	entryOf("op", DecodeOp, opRows).holding(opHeld),
	entryOf("raw", DecodeRaw, rawRows).holding(rawHeld),
	entryOf("apd", DecodeApd, apdRows),
	entryOf("apc", DecodeApc, apcRows),
	entryOf("apf", DecodeApf, apfRows),
	entryOf("ape", DecodeApe, apeRows),
	entryOf("exactf", DecodeExactf, exactfRows, arms),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows and held documents: each row's codec outcome is codec.Decode's, each
// valid document is decided to codec.Decode's value, unless held, and each
// invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for i, row := range slices.Concat(e.rows, e.held) {
			doc := document(e.local, row)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if want := row.codec == "" && i < len(e.rows); decided != want {
				t.Errorf("%q: %s's entry decides it %t, want %t, codec.Decode's outcome being %q", doc, e.local, decided, want, outcome)
			}
		}
	}
}

// TestSupplied pins the value an empty element of each root's, and of a few
// particles', declaration holds, which TestDecode compares with codec.Decode's
// alone.
func TestSupplied(t *testing.T) {
	number := func(n int32) *int32 { return &n }
	a := "a"
	for _, tc := range []struct {
		local, content string
		decode         func([]byte) (any, error)
		want           any
	}{
		{"r", ``, anyOf(DecodeR), R(1)},
		{"d", ``, anyOf(DecodeD), D(7)},
		{"s", ``, anyOf(DecodeS), S("abc")},
		{"sd", ` `, anyOf(DecodeSd), Sd(" ")},
		{"quote", ``, anyOf(DecodeQuote), Quote(`"\é%d`)},
		{"l", ``, anyOf(DecodeL), L{1, 2}},
		{"u", ``, anyOf(DecodeU), U(UUnionBoolean(true))},
		{"u", `0`, anyOf(DecodeU), U(UUnionInt(0))},
		{"ad", ``, func(doc []byte) (any, error) { v, err := DecodeAd(doc); return v.Text, err }, ""},
		{"b", ``, anyOf(DecodeB), B(true)},
		{"anyf", ``, anyOf(DecodeAnyf), Anyf("1")},
		{"bs", `<b/><s/>`, anyOf(DecodeBs), Bs{B: []bool{false}, S: &a}},
		{"sc", ``, anyOf(DecodeSc), Sc{Value: 4}},
		{"nv", ``, anyOf(DecodeNv), Content[Nv, struct{}]{Content: 7}},
		{"o", ``, anyOf(DecodeO), O{}},
		{"o", `<i/><i>1</i>`, anyOf(DecodeO), O{I: []int32{1, 1}}},
		{"two", `<q/><t/>`, anyOf(DecodeTwo), Two{Q: &Sh{Value: 4}, T: &Sh{Value: 5}}},
		{"m", `<i/><n><j/></n>`, anyOf(DecodeM), M{I: 1, N: In{J: 3}}},
		{"kk", `<m/>`, anyOf(DecodeKk), Kk{M: number(5)}},
		{"alt", `<b/><c/>`, anyOf(DecodeAlt), AltSequence{B: "x", C: 1}},
		{"altr", `<b> </b><c/>`, anyOf(DecodeAltr), AltrSequence{B: " ", C: 1}},
		{"altk", `<n/><v/>`, anyOf(DecodeAltk), AltkSequence{N: Content[int32, struct{}]{Content: 7}, Choice: AltkChoiceV{V: 8}}},
	} {
		got, err := tc.decode(document(tc.local, row{content: tc.content}))
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s of %q = %#v, %v, want %#v", tc.local, tc.content, got, err, tc.want)
		}
	}
}

// anyOf is decode with its value held as an any.
func anyOf[T any](decode func([]byte) (T, error)) func([]byte) (any, error) {
	return func(doc []byte) (any, error) { return decode(doc) }
}

// TestDecodeZeroSign holds DecodeDbl to the bits of codec.Decode's value over
// both zeros, which == and TestDecode do not tell apart: a -0 equals the fixed 0
// and stays -0.
func TestDecodeZeroSign(t *testing.T) {
	schema := parseSchema(t)
	for _, tc := range []struct {
		content  string
		negative bool
	}{{``, false}, {`0`, false}, {`-0`, true}} {
		doc := document("dbl", row{content: tc.content})
		got, err := DecodeDbl(doc)
		want, cerr := codec.Decode[Dbl](schema, strict.New(), doc)
		if err != nil || cerr != nil {
			t.Fatalf("%q: DecodeDbl errs %v, codec.Decode %v", doc, err, cerr)
		}
		if math.Float64bits(float64(got)) != math.Float64bits(float64(*want)) || math.Signbit(float64(got)) != tc.negative {
			t.Errorf("%q: DecodeDbl = %v, codec.Decode = %v, want negative %t", doc, got, *want, tc.negative)
		}
	}
}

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
		want, cerr := codec.Append(nil, schema, strict.New(), xsd.QName{Space: "urn:supplied", Local: local}, v)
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

// TestAppendApe runs checkAppend on AppendApe, whose child's default is the empty
// string, the value of the element it writes empty.
func TestAppendApe(t *testing.T) {
	k := "v"
	checkAppend(t, "ape", AppendApe, []Ape{
		{I: []string{""}},
		{I: []string{"x", ""}, K: &k},
		{},
	})
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows and held documents; an entry leaves a document of another root undecided,
// which checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range slices.Concat(e.rows, e.held) {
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
