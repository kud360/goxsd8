package recursions

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's recursions.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("recursions.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:recursions, carries
// attributes, their source led by a space, "" for none, and holds content.
func document(local, attributes, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:recursions" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"` + attributes + `>` + content + `</` + local + `>`)
}

// five is open five times, inner, and shut five times: five elements of one
// type, each but the first in the one before it, the last holding inner.
func five(open, inner, shut string) string {
	return strings.Repeat(open, 5) + inner + strings.Repeat(shut, 5)
}

// threes is a u of U3 holding three u.
const threes = `<u><u>1</u><u>2</u><u>3</u></u>`

// Each list below but defaultsRows and pairRows holds a valid document whose
// deepest element is at the third nested level or deeper, and one invalid for
// what stands there.
var (
	// chainRows are chain's contents, c of C2, of c{1,unbounded} of C3, of c? of
	// C4, of v.
	chainRows = []contentRow{
		{`<c><c><c k="1"><v>1</v></c></c><c/><c><c><v>2</v></c></c></c>`, ""},
		{`<c><c><c><v>x</v></c></c></c>`, "cvc-type"},
		{`<c><c><c/></c></c>`, "cvc-complex-content"},
		{`<c><c><c><v>1</v><v>1</v></c></c></c>`, "cvc-complex-content"},
		{`<c><c><c k="x"><v>1</v></c></c></c>`, "cvc-attribute"},
		{`<c><c><c>t<v>1</v></c></c></c>`, "cvc-complex-type"},
	}
	// permutedRows are permuted's contents, p of p of p of all(x, y, z?).
	permutedRows = []contentRow{
		{`<p><p><p><z>c</z><y>1</y><x>a</x></p></p></p>`, ""},
		{`<p><p><p><y>1</y><x>a</x></p></p></p>`, ""},
		{`<p><p><p><x>a</x><y>1</y><z>c</z></p></p></p>`, ""},
		{`<p><p><p><y>1</y><z>c</z></p></p></p>`, "cvc-complex-content"},
		{`<p><p><p><y>1</y><x>a</x><y>1</y></p></p></p>`, "cvc-complex-content"},
	}
	// innerRows are inner's contents, i of i of i, of an anonymous type, of v.
	innerRows = []contentRow{
		{`<i><i><i><v>1</v></i></i></i>`, ""},
		{`<i><i><i><v>x</v></i></i></i>`, "cvc-type"},
	}
	// selfRows are self's contents, v, t{0,unbounded}, t of the same content.
	selfRows = []contentRow{
		{`<v>0</v>`, ""},
		{`<v>0</v>` + five(`<t><v>1</v>`, ``, `</t>`), ""},
		{`<v>0</v><t><v>1</v><t><v>2</v></t><t><v>3</v><t><v>4</v></t></t></t><t><v>5</v></t>`, ""},
		{`<v>0</v>` + five(`<t><v>1</v>`, `<t><v>x</v></t>`, `</t>`), "cvc-type"},
		{`<v>0</v>` + five(`<t><v>1</v>`, `<t/>`, `</t>`), "cvc-complex-content"},
		{`<v>0</v>` + five(`<t><v>1</v>`, `<v>1</v>`, `</t>`), "cvc-complex-content"},
	}
	// mutualRows are mutual's contents, a of v, b?, b a choice of a and i.
	mutualRows = []contentRow{
		{`<a><v>s</v></a>`, ""},
		{`<a><v>s</v><b>` + five(`<a><v>t</v><b>`, `<i>1</i>`, `</b></a>`) + `</b></a>`, ""},
		{`<a><v>s</v><b>` + five(`<a><v>t</v><b>`, `<i>x</i>`, `</b></a>`) + `</b></a>`, "cvc-type"},
		{`<a><v>s</v><b>` + five(`<a><v>t</v><b>`, ``, `</b></a>`) + `</b></a>`, "cvc-complex-content"},
	}
	// lateRows are late's contents, a of b{0,unbounded} of a?, b with an xs:ID
	// and an xs:IDREF.
	lateRows = []contentRow{
		{`<a><b id="x"><a><b id="y"><a><b r="x"/></a></b></a></b><b r="y"/></a>`, ""},
		{`<a><b id="x"><a><b id="y"><a><b id="x"/></a></b></a></b></a>`, "cvc-id"},
		{`<a><b id="x"><a><b id="y"><a><b r="z"/></a></b></a></b></a>`, "cvc-id"},
	}
	// textRows are text's contents, mixed v, m{0,unbounded}, m of the same.
	textRows = []contentRow{
		{`a<v>0</v>b` + five(`<m>c<v>1</v>d`, ``, `e</m>f`), ""},
		{`a<v>0</v>b<m>c<v>1</v>d<m>e<v>2</v>f</m>g<m>h<v>3</v>i</m>j</m>k<m><v>4</v></m>l`, ""},
		{`a<v>0</v>b` + five(`<m>c<v>1</v>d`, `<m>e<v>x</v>f</m>`, `</m>g`), "cvc-type"},
		{`a<v>0</v>b` + five(`<m>c<v>1</v>d`, `<m>e</m>`, `</m>g`), "cvc-complex-content"},
	}
	// slotRows are slot's contents, v and a choice of s, of the same content,
	// and of e.
	slotRows = []contentRow{
		{`<v>0</v><e>t</e>`, ""},
		{`<v>0</v>` + five(`<s><v>1</v>`, `<e>t</e>`, `</s>`), ""},
		{`<v>0</v>` + five(`<s><v>1</v>`, ``, `</s>`), "cvc-complex-content"},
		{`<v>0</v>` + five(`<s><v>1</v>`, `<s><v>x</v><e/></s>`, `</s>`), "cvc-type"},
	}
	// heldRows are held's contents, (v, h?){0,unbounded}, h of the same.
	heldRows = []contentRow{
		{`<v>0</v><v>1</v>` + five(`<h><v>1</v>`, ``, `</h>`) + `<v>2</v><h/>`, ""},
		{`<v>0</v>` + five(`<h><v>1</v>`, `<h><h/></h>`, `</h>`), "cvc-complex-content"},
	}
	// groupRows are group's contents, v, (w, g)?, g of the same.
	groupRows = []contentRow{
		{`<v>0</v>` + five(`<w>1</w><g><v>1</v>`, ``, `</g>`), ""},
		{`<v>0</v>` + five(`<w>1</w><g><v>1</v>`, `<w>1</w>`, `</g>`), "cvc-complex-content"},
	}
	// flatRows are flat's contents, (v{1,2}, f?){0,2}, f of the same.
	flatRows = []contentRow{
		{`<v>0</v>` + five(`<f><v>1</v><v>2</v>`, ``, `</f>`) + `<v>3</v>`, ""},
		{`<v>0</v>` + five(`<f><v>1</v><v>2</v>`, `<f><f/></f>`, `</f>`), "cvc-complex-content"},
	}
	// groupedRows are grouped's contents, y? of the same by way of a group.
	groupedRows = []contentRow{
		{five(`<y k="1">`, ``, `</y>`), ""},
		{five(`<y k="1">`, `<y k="x"/>`, `</y>`), "cvc-attribute"},
	}
	// refRows are ref's contents, ref{0,2} itself.
	refRows = []contentRow{
		{five(`<ref k="1">`, `<ref k="2"/><ref k="3"/>`, `</ref>`), ""},
		{five(`<ref k="1">`, `<ref/>`, `</ref>`), "cvc-complex-type"},
		{five(`<ref k="1">`, `<ref k="1"/><ref k="1"/><ref k="1"/>`, `</ref>`), "cvc-complex-content"},
	}
	// nilRows are nil's contents, n?, nillable, of the same.
	nilRows = []contentRow{
		{five(`<n k="1">`, `<n k="2" xsi:nil="true"/>`, `</n>`), ""},
		{five(`<n k="1">`, `<n k="2"/>`, `</n>`), ""},
		{five(`<n k="1">`, `<n xsi:nil="true"/>`, `</n>`), "cvc-complex-type"},
		{five(`<n k="1">`, `<n k="1" xsi:nil="true"><n k="1"/></n>`, `</n>`), "cvc-elt"},
	}
	// headRows are head's contents, v and an optional member of head's group, of
	// the same.
	headRows = []contentRow{
		{`<v>0</v>` + five(`<member><v>1</v>`, `<head><v>2</v></head>`, `</member>`), ""},
		{`<v>0</v>` + five(`<head><v>1</v>`, `<member><v>2</v></member>`, `</head>`), ""},
		{`<v>0</v>` + five(`<member><v>1</v>`, `<head/>`, `</member>`), "cvc-complex-content"},
	}
	// namedRows are named's contents, any top-level element but named, node one
	// of v, node?.
	namedRows = []contentRow{
		{five(`<node><v>1</v>`, ``, `</node>`), ""},
		{`<self><v>0</v>` + five(`<t><v>1</v>`, ``, `</t>`) + `</self><node><v>1</v></node>`, ""},
		{`<linked><l id="x"><l><l r="y"/></l></l></linked><late><a><b id="y"/></a></late>`, ""},
		{five(`<node><v>1</v>`, `<node/>`, `</node>`), "cvc-complex-content"},
		{five(`<node><v>1</v>`, `<node><v>x</v></node>`, `</node>`), "cvc-type"},
		{`<linked><l id="x"><l><l r="z"/></l></l></linked><late><a><b id="y"/></a></late>`, "cvc-id"},
		{`<timed><d>PT24H</d>` + five(`<q><d>P1D</d><m>P12M</m>`, ``, `</q>`) + `</timed>`, ""},
		{`<timed><d>P1D</d>` + five(`<q><d>P1D</d>`, `<m>P13M</m>`, `</q>`) + `</timed>`, "cvc-elt"},
		{`<twice><v>0</v><j id="x"><v>1</v></j></twice><order>` + five(`<w>1</w><o>`, ``, `</o><o/>`) + `</order>`, ""},
		{`<order>` + five(`<w>1</w><o>`, `<w>1</w>`, `</o><o/>`) + `</order>`, "cvc-complex-content"},
		{`<opened>` + five(`<im>1</im><v>2</v><ia>3</ia><k>`, `<ia>0</ia><im>1</im><v>2</v><ia>3</ia>`, `</k>`) + `</opened>`, "cvc-elt"},
		{`<tally n="1">` + five(`<z n="1">`, `<z n="0"/>`, `</z>`) + `</tally><counts><u><u>` + threes + threes + `</u></u></counts>`, ""},
		{`<tally n="1">` + five(`<z n="1">`, ``, `</z>`) + `</tally>`, "cvc-assertion"},
		{`<tally n="0">` + five(`<z n="1">`, `<z n="0"/>`, `</z>`) + `</tally>`, "cvc-assertion"},
	}
	// besideRows are beside's contents, w?, of the same, ahead of a skip wildcard
	// of any other namespace, taken once or twice.
	besideRows = []contentRow{
		{five(`<w>`, `<q xmlns="urn:q"/>`, `<q xmlns="urn:q"/></w>`) + `<q xmlns="urn:q"/>`, ""},
		{five(`<w>`, ``, `<q xmlns="urn:q"/></w>`) + `<q xmlns="urn:q"/>`, ""},
		{five(`<w>`, `<w/>`, `<q xmlns="urn:q"/></w>`) + `<q xmlns="urn:q"/>`, "cvc-complex-content"},
	}
	// linkedRows are linked's contents, l of l{0,unbounded} of the same, each with
	// an xs:ID and an xs:IDREF.
	linkedRows = []contentRow{
		{five(`<l>`, `<l id="x"/><l r="x"/>`, `</l>`), ""},
		{`<l r="y"><l><l><l id="y"/></l></l></l>`, ""},
		{`<l id="x"><l><l><l r="y"/></l></l></l>`, "cvc-id"},
		{`<l id="x"><l><l><l id="x"/></l></l></l>`, "cvc-id"},
	}
	// suppliedRows are supplied's contents, d of i?, of xs:ID by default dflt, and
	// d? of the same, each with an xs:IDREF.
	suppliedRows = []contentRow{
		{`<d r="dflt">` + five(`<d>`, `<i/>`, `</d>`) + `</d>`, ""},
		{`<d><i>x</i>` + five(`<d>`, `<i/><d r="x"/>`, `</d>`) + `</d>`, ""},
		// Each of the next two is decided where the supplied value is not recorded.
		{`<d><i/>` + five(`<d>`, `<i/>`, `</d>`) + `</d>`, "cvc-id"},
		{`<d><i>dflt</i>` + five(`<d>`, `<i/>`, `</d>`) + `</d>`, "cvc-id"},
		{`<d r="dflt">` + five(`<d>`, `<i>x</i>`, `</d>`) + `</d>`, "cvc-id"},
	}
	// defaultsRows are defaults' contents, a and b of one type, each of its own
	// default: the first two are decided to another value where the two elements
	// share one decoding.
	defaultsRows = []contentRow{
		{`<a/><b/>`, ""},
		{`<a>5</a><b/>`, ""},
		{`<a/><b>x</b>`, "cvc-complex-type"},
	}
	// timedRows are timed's contents, d of xs:dayTimeDuration up to P1D, m? of
	// xs:yearMonthDuration fixed P1Y, n? of the enumeration P1Y with a use of d's
	// type, and q? of the same.
	timedRows = []contentRow{
		{`<d>P1D</d>` + five(`<q><d>PT24H</d><m>P12M</m><n d="-P2D">P12M</n>`, ``, `</q>`), ""},
		{`<d>P1D</d>` + five(`<q><d>PT1S</d>`, `<m/>`, `</q>`), ""},
		{`<d>P1D</d>` + five(`<q><d>P1D</d>`, `<q><d>PT24H0.1S</d></q>`, `</q>`), "cvc-type"},
		{`<d>P1D</d>` + five(`<q><d>P1D</d>`, `<m>P13M</m>`, `</q>`), "cvc-elt"},
		{`<d>P1D</d>` + five(`<q><d>P1D</d>`, `<n>P13M</n>`, `</q>`), "cvc-complex-type"},
		{`<d>P1D</d>` + five(`<q><d>P1D</d>`, `<n d="P2D">P1Y</n>`, `</q>`), "cvc-attribute"},
	}
	// spansRows are spans's contents, s of s of s of l, of the list enumeration
	// P1D PT1S, and u, of a union fixed P1Y, with a use fixed PT1H.
	spansRows = []contentRow{
		{`<s><s><s f="PT60M"><l>PT24H PT1.0S</l><u>P12M</u></s></s></s>`, ""},
		{`<s><s><s><l>P1D PT1S</l><u/></s></s></s>`, ""},
		{`<s><s><s><l>PT1S P1D</l><u/></s></s></s>`, "cvc-type"},
		{`<s><s><s><l>P1D PT1S</l><u>P13M</u></s></s></s>`, "cvc-elt"},
		{`<s><s><s><l>P1D PT1S</l><u>12</u></s></s></s>`, "cvc-elt"},
		{`<s><s><s f="PT61M"><l>P1D PT1S</l><u/></s></s></s>`, "cvc-au"},
	}
	// twiceRows are twice's contents, j?, nillable, v and j?, not nillable, j of
	// the same, with an xs:ID, an xs:IDREF and any attribute of another
	// namespace, skip.
	twiceRows = []contentRow{
		{five(`<j><v>1</v><j>`, `<j xsi:nil="true"/><v>2</v>`, `</j></j><v>4</v>`), ""},
		{five(`<j>`, `<v>5</v><j id="x"><v>6</v></j>`, `</j><v>1</v><j r="x"><v>2</v></j>`), ""},
		{five(`<j>`, `<v>5</v><j id="y"><v>6</v></j>`, `</j><v>1</v><j r="x"><v>2</v></j>`), "cvc-id"},
		{five(`<j>`, `<j id="x"><v>5</v></j><v>5</v><j id="x"><v>6</v></j>`, `</j><v>1</v>`), "cvc-id"},
		{five(`<j xml:lang="a">`, `<v>5</v><j xml:lang="b"><v>6</v></j>`, `</j><v>1</v>`), ""},
		{five(`<j>`, `<v>5</v><j xsi:nil="true"/>`, `</j><v>1</v>`), "cvc-elt"},
		// The entry decides the next where both particles' children go to one
		// decode function, passing over xsi:nil.
		{five(`<j>`, `<v>5</v><j xsi:nil="false"><v>6</v></j>`, `</j><v>1</v>`), "cvc-elt"},
		{five(`<j>`, `<j><v>5</v></j>`, `</j><v>1</v>`), "cvc-complex-content"},
		{five(`<j>`, `<j><v>5</v></j><j><v>6</v></j><v>7</v>`, `</j><v>1</v>`), "cvc-complex-content"},
	}
	// orderRows are order's contents, (w, o)?, o?, o of the same.
	orderRows = []contentRow{
		{``, ""},
		{five(`<w>1</w><o>`, `<o/>`, `</o><o/>`), ""},
		{five(`<w>1</w><o>`, ``, `</o>`), ""},
		{five(`<o>`, `<w>1</w><o/>`, `</o>`), ""},
		{five(`<w>1</w><o>`, `<w>1</w>`, `</o><o/>`), "cvc-complex-content"},
		{five(`<w>1</w><o>`, `<o/><o/>`, `</o><o/>`), "cvc-complex-content"},
	}
	// withinRows are within's contents, a choice of (x, w, x) and of w, x of the
	// same.
	withinRows = []contentRow{
		{five(`<x>`, `<w>1</w>`, `</x><w>2</w><x><w>3</w></x>`), ""},
		{`<x><w>0</w></x><w>1</w>` + five(`<x><x><w>4</w></x><w>2</w>`, `<x><w>3</w></x>`, `</x>`), ""},
		{five(`<x>`, `<w>1</w>`, `</x><w>2</w><x><w>3</w><w>4</w></x>`), "cvc-complex-content"},
		{five(`<x>`, `<x><w>1</w></x><w>2</w>`, `</x><w>2</w><x><w>3</w></x>`), "cvc-complex-content"},
	}
	// eitherRows are either's contents, either?, by an <element ref>, v and
	// either?, locally declared, each of the same.
	eitherRows = []contentRow{
		{five(`<either>`, `<v>1</v>`, `</either><v>2</v><either><v>3</v></either>`), ""},
		{`<v>0</v>` + five(`<either><v>1</v>`, ``, `</either>`), ""},
		{five(`<either>`, `<v>1</v><either><v>2</v></either><either><v>3</v></either>`, `</either><v>2</v><either><v>3</v></either>`), "cvc-complex-content"},
		{`<v>0</v>` + five(`<either><v>1</v>`, `<either><v>2</v></either><either><v>3</v></either>`, `</either>`), "cvc-complex-content"},
		{`<v>0</v>` + five(`<either><v>1</v>`, `<either><either><v>2</v></either><either><v>3</v></either><v>4</v></either>`, `</either>`), "cvc-complex-content"},
		{five(`<either>`, `<v>x</v>`, `</either><v>2</v><either><v>3</v></either>`), "cvc-type"},
	}
	// openedRows are opened's contents, a member of ih's group, v, ia and k?, of
	// the same, interleaved with any skip.
	openedRows = []contentRow{
		{five(`<im>1</im><v>2</v><ia>3</ia><k><q/>`, `<ih>4</ih><v>5</v><ia>6</ia>`, `</k>`), ""},
		// The entry decides the next where openAttributes refuses ia only where no
		// start case admits it.
		{five(`<im>1</im><v>2</v><ia>3</ia><k>`, `<ia>0</ia><im>1</im><v>2</v><ia>3</ia>`, `</k>`), "cvc-elt"},
		{five(`<im>1</im><v>2</v><ia>3</ia><k>`, `<im>1</im><v>2</v>`, `</k>`), "cvc-complex-content"},
	}
	// tabledRows are tabled's contents, k?, z and k?, each k by one {type table}
	// of the same content, with z of xs:int where its kind is i.
	tabledRows = []contentRow{
		{five(`<k kind="i">`, `<z>1</z>`, `</k><z>2</z><k><z>1.5</z></k>`), ""},
		{`<z>0.5</z>` + five(`<k><k kind="i"><z>1</z></k><z>1.5</z>`, ``, `</k>`), ""},
		{`<z>0.5</z>` + five(`<k><k kind="i"><z>1</z></k><z>1.5</z>`, `<k kind="i"><z>1.5</z></k>`, `</k>`), "cvc-type"},
		{`<z>0.5</z>` + five(`<k><k kind="i"><z>1</z></k><z>1.5</z>`, `<k><z>1.5</z></k><k><z>1.5</z></k>`, `</k>`), "cvc-complex-content"},
	}
	// pairRows are pair's contents, a and a of one type, each of its own default,
	// the first two decided to another value where the two share one decoding.
	pairRows = []contentRow{
		{`<a/><a/>`, ""},
		{`<a>5</a><a/>`, ""},
		{`<a/><a>x</a>`, "cvc-complex-type"},
	}
	// countsRows are counts's contents, u of u, once, of u, twice, of u of
	// xs:int, three times.
	countsRows = []contentRow{
		{`<u><u>` + threes + threes + `</u></u>`, ""},
		{`<u><u>` + threes + `<u><u>1</u><u>2</u></u></u></u>`, "cvc-assertion"},
		{`<u><u>` + threes + `<u><u>1</u><u>2</u><u>3</u><u>4</u></u></u></u>`, "cvc-assertion"},
		{`<u><u>` + threes + `</u></u>`, "cvc-assertion"},
		{`<u><u>` + threes + threes + threes + `</u></u>`, "cvc-assertion"},
		{`<u/>`, "cvc-assertion"},
	}
	// tallyRows are tally's contents, z{0,unbounded}, nillable, of the same, n of
	// them.
	tallyRows = []contentRow{
		{five(`<z n="1">`, `<z n="0"/>`, `</z>`), ""},
		{`<z n="2">` + five(`<z n="1">`, `<z n="3"><z n="0"/><z n="0" xsi:nil="true"/><z n="0"/></z>`, `</z>`) + `<z n="0"/></z>`, ""},
		{five(`<z n="1">`, ``, `</z>`), "cvc-assertion"},
		{five(`<z n="1">`, `<z n="1" xsi:nil="true"/>`, `</z>`), "cvc-assertion"},
		{five(`<z n="1">`, `<z n="2"><z n="1"><z n="0"/></z></z>`, `</z>`), "cvc-assertion"},
	}
	// notedRows are noted's contents, mixed nt{0,unbounded} of the same, n of
	// them.
	notedRows = []contentRow{
		{`a` + five(`<nt n="1">b`, `<nt n="2">c<nt n="0">d</nt>e<nt n="0"/>f</nt>`, `g</nt>`) + `h`, ""},
		{`a` + five(`<nt n="1">b`, ``, `g</nt>`) + `h`, "cvc-assertion"},
		{`a` + five(`<nt n="1">b`, `<nt n="2">c<nt n="1">d<nt n="0"/>e</nt>f</nt>`, `g</nt>`) + `h`, "cvc-assertion"},
	}
	// forkedRows are forked's contents, a choice of f{1,2}, of the same, and of
	// i, f never once.
	forkedRows = []contentRow{
		{`<i>1</i>`, ""},
		{five(`<f><i>1</i></f><f>`, `<i>2</i>`, `</f>`), ""},
		{five(`<f><i>1</i></f><f>`, `<f><i>2</i></f>`, `</f>`), "cvc-assertion"},
		{five(`<f><i>1</i></f><f>`, `<f><f><i>2</i></f></f><f><i>2</i></f>`, `</f>`), "cvc-assertion"},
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
// element and the attributes that carries; its rows; and check, which runs
// checkEntry on doc and names codec.Decode's outcome on it.
type entry struct {
	local, attributes string
	rows              []contentRow
	check             func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode
// called with options.
func entryOf[T any](local, attributes string, decode func([]byte) (T, error), rows []contentRow, options ...codec.Option) entry {
	return entry{local, attributes, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// entries are the entries, in recursions.xsd's order.
var entries = []entry{
	entryOf("chain", "", DecodeChain, chainRows),
	entryOf("permuted", "", DecodePermuted, permutedRows),
	entryOf("inner", "", DecodeInner, innerRows),
	entryOf("self", "", DecodeSelf, selfRows),
	entryOf("mutual", "", DecodeMutual, mutualRows, codec.WithBranches[B](BA{}, BI{})),
	entryOf("late", "", DecodeLate, lateRows),
	entryOf("text", "", DecodeText, textRows),
	entryOf("slot", "", DecodeSlot, slotRows, codec.WithBranches[SChoice](SChoiceS{}, SChoiceE{})),
	entryOf("held", "", DecodeHeld, heldRows),
	entryOf("group", "", DecodeGroup, groupRows),
	entryOf("flat", "", DecodeFlat, flatRows, codec.WithBranches[FSequence](FSequenceV{}, FSequenceF{})),
	entryOf("grouped", "", DecodeGrouped, groupedRows),
	entryOf("ref", ` k="0"`, DecodeRef, refRows),
	entryOf("nil", ` k="0"`, DecodeNil, nilRows, codec.WithBranches[Nillable[N, NAttributes]](Nilled[N, NAttributes]{}, Content[N, NAttributes]{})),
	entryOf("head", "", DecodeHead, headRows, codec.WithBranches[HeadSubstitutionGroup](HeadSubstitutionGroupHead{}, HeadSubstitutionGroupMember{})),
	entryOf("named", "", DecodeNamed, namedRows),
	entryOf("beside", "", DecodeBeside, besideRows),
	entryOf("linked", "", DecodeLinked, linkedRows),
	entryOf("supplied", "", DecodeSupplied, suppliedRows),
	entryOf("defaults", "", DecodeDefaults, defaultsRows),
	entryOf("timed", "", DecodeTimed, timedRows),
	entryOf("spans", "", DecodeSpans, spansRows, codec.WithBranches[Months](MonthsInt(0), MonthsYearMonthDuration{})),
	entryOf("twice", "", DecodeTwice, twiceRows, codec.WithBranches[Nillable[J, JAttributes]](Nilled[J, JAttributes]{}, Content[J, JAttributes]{})),
	entryOf("order", "", DecodeOrder, orderRows),
	entryOf("within", "", DecodeWithin, withinRows, codec.WithBranches[Within](WithinSequence{}, WithinW{}), codec.WithBranches[X](XSequence{}, XW{})),
	entryOf("either", "", DecodeEither, eitherRows),
	entryOf("opened", "", DecodeOpened, openedRows, codec.WithBranches[IhSubstitutionGroup](IhSubstitutionGroupIh{}, IhSubstitutionGroupIm{})),
	entryOf("tabled", "", DecodeTabled, tabledRows, codec.WithBranches[KTK](KTKKI{}, KTKKT{}), codec.WithBranches[KIK](KIKKI{}, KIKKT{})),
	entryOf("pair", "", DecodePair, pairRows),
	entryOf("counts", "", DecodeCounts, countsRows),
	entryOf("tally", ` n="1"`, DecodeTally, tallyRows, codec.WithBranches[Nillable[Z, ZAttributes]](Nilled[Z, ZAttributes]{}, Content[Z, ZAttributes]{})),
	entryOf("noted", ` n="1"`, DecodeNoted, notedRows),
	entryOf("forked", "", DecodeForked, forkedRows, codec.WithBranches[Forked](ForkedF{}, ForkedI{}), codec.WithBranches[FK](FKF{}, FKI{})),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows: each row's codec outcome is codec.Decode's, each valid document is
// decided to codec.Decode's value and each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		var valid, invalid int
		for _, row := range e.rows {
			doc := document(e.local, e.attributes, row.content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			switch {
			case row.codec == "" && !decided:
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			case row.codec == "":
				valid++
			default:
				invalid++
			}
		}
		if valid == 0 || invalid == 0 {
			t.Errorf("%s: %d valid rows and %d invalid ones, want one of each", e.local, valid, invalid)
		}
	}
}
