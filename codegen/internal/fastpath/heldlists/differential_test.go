package heldlists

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

// parseSchema parses this package's heldlists.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("heldlists.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// The mutations of codegen the rows below name, each by its word: "spaced"
// has nextItem separate items at #x20 alone, one at a time, so that two make an
// empty item; "nilled" has a list's function, and listLike, return nil for no
// item; "unchecked" drops the checks of a list's function; "unmatched" its
// patterns; "first" has identityTest read a list's first item alone; and
// "itemless" has it read none. A comment names some of the mutations the one
// row after it, or the rows it counts, fail under, not every one.

// documentRow is one document TestDecode compares an entry and codec.Decode
// on, by the attributes its document element carries, the content it holds and
// the names of the unparsed entities its DTD declares, and codec.Decode's
// outcome on it, as codecOutcome names it: "" for a valid one, and otherwise
// the rule of codec's first violation.
type documentRow struct {
	attributes, content, codec string
	entities                   []string
}

// document is the document whose element, local in urn:heldlists, carries
// row's attributes and holds its content, the prefix h bound to urn:heldlists
// and xsi to the XML Schema Instance namespace.
func document(local string, row documentRow) []byte {
	var dtd string
	if len(row.entities) > 0 {
		dtd = `<!DOCTYPE ` + local + ` [<!NOTATION n SYSTEM "n">`
		for _, e := range row.entities {
			dtd += `<!ENTITY ` + e + ` SYSTEM "e" NDATA n>`
		}
		dtd += `]>`
	}
	return []byte(dtd + `<` + local + ` xmlns="urn:heldlists" xmlns:h="urn:heldlists" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"` + row.attributes + `>` + row.content + `</` + local + `>`)
}

// kidsRows are kids' documents: a required, b optional and c repeated lists of
// xs:int.
var kidsRows = []documentRow{
	{``, `<a>1 2</a>`, "", nil},
	// The empty list of each shape: fails under nilled.
	{``, `<a/><b/><c/><c/>`, "", nil},
	{``, `<a/><b> </b><c>1</c><c>2 3</c><c/>`, "", nil},
	// These three fail under spaced.
	{``, `<a>1  2</a>`, "", nil},
	{``, "<a>1\n2</a>", "", nil},
	{``, "<a> 1\t2 </a><b>\r\n1</b>", "", nil},
	{``, `<a>1 x</a>`, "cvc-type", nil},
	{``, `<a>1</a><b>1 x</b>`, "cvc-type", nil},
	{``, `<a>1</a><c>1</c><c>1 x</c>`, "cvc-type", nil},
	{``, `<a>1 2147483648</a>`, "cvc-type", nil},
	{``, `<b>1</b>`, "cvc-complex-content", nil},
	{``, ``, "cvc-complex-content", nil},
	{``, `<a k="1">1</a>`, "cvc-type", nil},
	{``, `<a>1<z/></a>`, "cvc-type", nil},
}

// usesRows are uses' documents: r required and o optional.
var usesRows = []documentRow{
	{` r="1 2"`, ``, "", nil},
	{` r="1" o="2 3"`, ``, "", nil},
	// Fails under nilled.
	{` r="" o=""`, ``, "", nil},
	// These two fail under spaced.
	{` r="1  2"`, ``, "", nil},
	{` r="1&#10;2" o="1&#9;&#13;2"`, ``, "", nil},
	{` r="1 x"`, ``, "cvc-attribute", nil},
	{` r="1" o="x"`, ``, "cvc-attribute", nil},
	{` o="1"`, ``, "cvc-complex-type", nil},
}

// refsRows are refs' documents: nums, of xs:int, required, and days, of
// xs:date, optional, each held as the type of its declaration.
var refsRows = []documentRow{
	{``, `<nums>1 2</nums>`, "", nil},
	{``, `<nums/><days/>`, "", nil},
	{``, `<nums>1</nums><days>2020-01-01 2020-01-02Z</days>`, "", nil},
	{``, `<nums>x</nums>`, "cvc-type", nil},
	{``, `<nums/><days>2020-13-01</days>`, "cvc-type", nil},
}

// repsRows are reps' documents: nums optional and days repeated.
var repsRows = []documentRow{
	{``, ``, "", nil},
	{``, `<nums/><days/><days>2020-01-01Z</days>`, "", nil},
	{``, `<days>2020-01-01 2020-01-02</days><days/>`, "", nil},
	{``, `<days/><days>x</days>`, "cvc-type", nil},
}

// datesRows are dates' documents: lists of xs:date: a required, b optional and
// c repeated, simple content and uses of n, and days.
var datesRows = []documentRow{
	{``, `<a>2020-01-01 2020-01-02+01:00</a>`, "", nil},
	// Fails under nilled.
	{``, `<a/><b/><c/><c/><n r=""/><days/>`, "", nil},
	{``, `<a>2020-01-01</a><b>2020-01-02 2020-01-03</b><c>2020-01-04</c><c>2020-01-05Z 2020-01-06</c><n r="2020-01-07" o="2020-01-08 2020-01-09">2020-01-10 2020-01-11</n><days>2020-01-12</days>`, "", nil},
	{``, `<a>x</a>`, "cvc-type", nil},
	{``, `<a/><b>2020-01-01 x</b>`, "cvc-type", nil},
	{``, `<a/><n r="2020-01-01" o="x"/>`, "cvc-attribute", nil},
	{``, `<a/><n/>`, "cvc-complex-type", nil},
}

// outerRows are outer's documents: n of the nested type N, of a repeated child
// c and a use k.
var outerRows = []documentRow{
	{``, `<n><c>1 2</c></n>`, "", nil},
	{``, `<n k="3 4"><c/><c>5</c></n>`, "", nil},
	{``, `<n k=""><c>1</c></n>`, "", nil},
	{``, `<n k="x"><c/></n>`, "cvc-attribute", nil},
	{``, `<n><c>1 x</c></n>`, "cvc-type", nil},
	{``, `<n/>`, "cvc-complex-content", nil},
}

// pickRows are pick's documents: a list of xs:int, a list of xs:date or an
// xs:int.
var pickRows = []documentRow{
	{``, `<a>1 2</a>`, "", nil},
	{``, `<a/>`, "", nil},
	{``, `<b>2020-01-01 2020-01-02</b>`, "", nil},
	{``, `<b/>`, "", nil},
	{``, `<c>1</c>`, "", nil},
	{``, `<c>1 2</c>`, "cvc-type", nil},
	{``, `<a>x</a>`, "cvc-type", nil},
}

// picksRows are picks' documents: n, a choice whose alternative b repeats.
var picksRows = []documentRow{
	{``, `<n><a>1 2</a></n>`, "", nil},
	{``, `<n><b/><b>2020-01-01</b></n>`, "", nil},
	{``, `<n><b/><b>x</b></n>`, "cvc-type", nil},
}

// mixRows are mix's documents: a repeated choice of a and b.
var mixRows = []documentRow{
	{``, ``, "", nil},
	{``, `<a>1 2</a><b>2020-01-01 2020-01-02</b><a/><b/>`, "", nil},
	{``, `<a/><b>x</b>`, "cvc-type", nil},
}

// blocksRows are blocks' documents: a repeated choice of a and a sequence of b,
// c, repeated, and d, optional, of xs:date, and a choice of e and f, twice.
var blocksRows = []documentRow{
	{``, `<a>1 2</a><b>2020-01-01 2020-01-02</b><e>3 4</e><a/>`, "", nil},
	// Fails under nilled.
	{``, `<b/><c/><d/><e/>`, "", nil},
	{``, `<b/><c>2020-01-01</c><c/><c>2020-01-02 2020-01-03</c><d>2020-01-04</d><f>2020-01-05 2020-01-06</f><f/>`, "", nil},
	// The second occurrence holds none of the first one's values.
	{``, `<b>2020-01-01</b><c>2020-01-02</c><c/><d>2020-01-03</d><f>2020-01-04</f><f>2020-01-05</f><b/><c>2020-01-06</c><f/><f>2020-01-07</f><b/><e/>`, "", nil},
	{``, `<b/><f/>`, "cvc-complex-content", nil},
	{``, `<b/>`, "cvc-complex-content", nil},
	{``, `<b/><c>x</c><e/>`, "cvc-type", nil},
	{``, `<b/><e>1 x</e>`, "cvc-type", nil},
}

// textRows are text's documents: simple content and a use k.
var textRows = []documentRow{
	{``, `1 2`, "", nil},
	// Fails under nilled.
	{` k=""`, ``, "", nil},
	// Fails under spaced.
	{` k="3"`, "1  2\n3", "", nil},
	{``, `1<!-- -->2`, "", nil},
	{``, `1 x`, "cvc-complex-type", nil},
	{` k="x"`, `1`, "cvc-attribute", nil},
	{``, `1<z/>`, "cvc-complex-type", nil},
}

// textualRows are textual's documents: n, repeated, of simple content and a use
// k.
var textualRows = []documentRow{
	{``, `<n>1 2</n><n k="3 4"/>`, "", nil},
	{``, `<n/>`, "", nil},
	{``, `<n>1</n><n>x</n>`, "cvc-complex-type", nil},
	{``, `<n k="x"/>`, "cvc-attribute", nil},
}

// facetsRows are facets' documents: p under a pattern, l and the use l under
// maxLength 2, e under the enumeration of "1 2" and the empty list, s under
// minLength 2, a pattern and an enumeration, i of items to 9, and t of
// xs:NMTOKENS, minLength 1.
var facetsRows = []documentRow{
	{``, ``, "", nil},
	{` l="1 2" t="a b"`, `<p> 1  2 </p><l>1 2</l><e>01 2</e><s>1  2</s><i>9 1</i>`, "", nil},
	{``, `<e/>`, "", nil},
	// These two fail under unmatched, each item being an xs:int.
	{``, `<p>1 22</p>`, "cvc-type", nil},
	{``, `<p/>`, "cvc-type", nil},
	// These eight fail under unchecked, each item being valid.
	{``, `<l>1 2 3</l>`, "cvc-type", nil},
	{` l="1 2 3"`, ``, "cvc-attribute", nil},
	{``, `<e>1</e>`, "cvc-type", nil},
	{``, `<e>2 1</e>`, "cvc-type", nil},
	{``, `<s>3</s>`, "cvc-type", nil},
	{``, `<s>1 3</s>`, "cvc-type", nil},
	{` t=""`, ``, "cvc-attribute", nil},
	{` t=" "`, ``, "cvc-attribute", nil},
	// Fails where an item type of a facet of its own is read as its builtin.
	{``, `<i>9 10</i>`, "cvc-type", nil},
	{` t="a ,"`, ``, "cvc-attribute", nil},
}

// sameRows are same's documents: a, b and the use a of one list type, and c of
// one whose enumeration alone differs.
var sameRows = []documentRow{
	{``, `<a>1 2</a><b>1 2</b>`, "", nil},
	// These two fail where c is given the function of a.
	{` a="1 2"`, `<a>01 2</a><b>1 2</b><c>3 4</c>`, "", nil},
	{``, `<a>1 2</a><b>1 2</b><c>1 2</c>`, "cvc-type", nil},
	{``, `<a>3 4</a><b>1 2</b>`, "cvc-type", nil},
	{` a="3 4"`, `<a>1 2</a><b>1 2</b>`, "cvc-attribute", nil},
}

// membersRows are members' documents: one use per Go type of item an
// enumeration compares by a stage of its own.
var membersRows = []documentRow{
	{``, ``, "", nil},
	{` string="a  b" hex="0A FF" double="1.0 25e-1" integer="01 +2" decimal="1.50 2.0" duration="P12M PT60M" date="2020-01-01+00:00 2020-01-02" name="h:a xs:b" xmlns:xs="http://www.w3.org/2001/XMLSchema"`, ``, "", nil},
	// Each of these fails under unchecked.
	{` string="b a"`, ``, "cvc-attribute", nil},
	{` hex="0a"`, ``, "cvc-attribute", nil},
	{` double="1 2"`, ``, "cvc-attribute", nil},
	{` integer="1 3"`, ``, "cvc-attribute", nil},
	{` decimal="1.5 2 2"`, ``, "cvc-attribute", nil},
	{` duration="P1Y PT2H"`, ``, "cvc-attribute", nil},
	{` date="2020-01-01 2020-01-02"`, ``, "cvc-attribute", nil},
	{` name="h:a h:b"`, ``, "cvc-attribute", nil},
}

// structsRows are structs' documents: lists of xs:duration, xs:dateTimeStamp
// and xs:precisionDecimal.
var structsRows = []documentRow{
	{``, ``, "", nil},
	{``, `<duration/><stamp/><number/>`, "", nil},
	{``, `<duration>P1Y PT1.5S</duration><stamp>2020-01-01T00:00:00Z</stamp><stamp>2020-01-01T00:00:00+01:00 2020-01-01T24:00:00Z</stamp><number>1.50 INF -INF NaN</number>`, "", nil},
	{``, `<duration>P1Y x</duration>`, "cvc-type", nil},
	{``, `<stamp>2020-01-01T00:00:00</stamp>`, "cvc-type", nil},
	{``, `<number>1 x</number>`, "cvc-type", nil},
}

// nilRows are nil's documents: c of xs:int, d of xs:date, repeated, q of
// xs:QName and e of xs:ENTITY, each nillable: codec holds a nilled one as
// Nilled, and an empty one as the Content of an empty list.
var nilRows = []documentRow{
	{``, `<c xsi:nil="true"/>`, "", nil},
	// Fails under nilled.
	{``, `<c/><d/><q/>`, "", nil},
	{``, `<c>1 2</c><d xsi:nil="true"/><d>2020-01-01 2020-01-02</d><d xsi:nil="false"/><q xmlns:q="urn:q">q:a h:b c</q>`, "", nil},
	{``, `<c xsi:nil="1"/><d/><q xsi:nil="true"/><e>a b</e>`, "", []string{"a", "b"}},
	// Fails under first.
	{``, `<c/><e>a c</e>`, "cvc-type", []string{"a", "b"}},
	{``, `<c xsi:nil="true">1</c>`, "cvc-elt", nil},
	{``, `<c>1 x</c>`, "cvc-type", nil},
	{``, `<c/><q>z:a</q>`, "cvc-type", nil},
	{``, `<c/><e/>`, "cvc-type", nil},
}

// nilledRows are nilled's documents: simple content and a use k, itself
// nillable.
var nilledRows = []documentRow{
	{` xsi:nil="true" k="1 2"`, ``, "", nil},
	{` xsi:nil="true"`, ``, "", nil},
	{``, ``, "", nil},
	{` xsi:nil="false" k=""`, `1 2`, "", nil},
	{` xsi:nil="true"`, `1`, "cvc-elt", nil},
	{` xsi:nil="true" k="x"`, ``, "cvc-attribute", nil},
}

// defaultsRows are defaults' documents: d of the default "1  2", e of the
// empty one, t one of xs:date and n one of the entities a and b.
var defaultsRows = []documentRow{
	// d is supplied as two items and e as none: fails under spaced and under
	// nilled.
	{``, ``, "", []string{"a", "b"}},
	// A present empty list is no absent one: fails where it is supplied the
	// default.
	{` d="" t=""`, ``, "", []string{"a", "b"}},
	{` d="3" e="4 5" t="2020-01-02 2020-01-03" n="c"`, ``, "", []string{"c"}},
	// Fails under first.
	{``, ``, "cvc-complex-type", []string{"a"}},
	{``, ``, "cvc-complex-type", []string{"b"}},
	{` d="x"`, ``, "cvc-attribute", []string{"a", "b"}},
}

// namesRows are names' documents: children a, twice, simple content and a use
// of n, and a use k, of xs:QName.
var namesRows = []documentRow{
	{``, `<a>h:a b</a>`, "", nil},
	{` k="h:a xsi:b"`, `<a/><a xmlns:p="urn:p">p:a p:b</a><n xmlns:p="urn:n" k="p:a">p:b c</n>`, "", nil},
	// An unbound prefix.
	{` k="h:a p:b"`, `<a/>`, "cvc-attribute", nil},
	{``, `<a>h:a p:b</a>`, "cvc-type", nil},
	{``, `<a/><n k="p:b"/>`, "cvc-attribute", nil},
	{``, `<a/><n>p:b</n>`, "cvc-complex-type", nil},
}

// namedRows are named's documents: simple content and a use of xs:QName, at the
// document element.
var namedRows = []documentRow{
	{` k="h:a"`, `h:b c`, "", nil},
	{``, ``, "", nil},
	{``, `p:a`, "cvc-complex-type", nil},
	{` k="p:a"`, `h:b`, "cvc-attribute", nil},
}

// entsRows are ents' documents: children a, simple content and a use of n, and
// a use k, of xs:ENTITIES.
var entsRows = []documentRow{
	{``, ``, "", nil},
	{` k="a b"`, `<a>b a</a><a>a</a><n k="b">a b</n>`, "", []string{"a", "b"}},
	// These four fail under first and under itemless.
	{` k="a c"`, ``, "cvc-attribute", []string{"a", "b"}},
	{``, `<a>a c</a>`, "cvc-type", []string{"a", "b"}},
	{``, `<n k="a c">a</n>`, "cvc-attribute", []string{"a", "b"}},
	{``, `<n>a c</n>`, "cvc-complex-type", []string{"a", "b"}},
	{` k=""`, ``, "cvc-attribute", []string{"a"}},
}

// entRows are ent's documents: simple content and a use of xs:ENTITIES, at the
// document element.
var entRows = []documentRow{
	{` k="b"`, `a b`, "", []string{"a", "b"}},
	{``, `a c`, "cvc-complex-type", []string{"a", "b"}},
	{` k="a c"`, `a`, "cvc-attribute", []string{"a", "b"}},
}

// idAllRows are idAll's documents: i of xs:ID and r of xs:IDREFS, each
// required.
var idAllRows = []documentRow{
	{` i="a b" r="a"`, ``, "", nil},
	// These two fail where the first item alone binds.
	{` i="a b" r="b"`, ``, "", nil},
	{` i="a b" r="b a"`, ``, "", nil},
	// Each ID binds the one document element, so twice is once.
	{` i="a a" r="a"`, ``, "", nil},
	// These three fail under itemless, and the second where the first item
	// alone refers.
	{` i="a b" r="c"`, ``, "cvc-id", nil},
	{` i="a b" r="a c"`, ``, "cvc-id", nil},
	{` i="" r="a"`, ``, "cvc-id", nil},
	{` i="a 1" r="a"`, ``, "cvc-attribute", nil},
	{` i="a" r=""`, ``, "cvc-attribute", nil},
}

// idSomeRows are idSome's documents: children j of xs:ID and s of xs:IDREFS,
// repeated, uses i and r of them, and a use one of xs:ID.
var idSomeRows = []documentRow{
	{``, ``, "", nil},
	{``, `<j>a b</j><j>c</j><s>c b</s><s>a</s>`, "", nil},
	{` i="a b"`, `<s>b</s>`, "", nil},
	{` r="b a" one="a"`, `<j>b</j>`, "", nil},
	{` i="a"`, `<j>a</j><j/><s>a</s>`, "", nil},
	// These four fail under itemless, and the first and the third under first.
	{` i="b a"`, `<s>b c</s>`, "cvc-id", nil},
	{``, `<j>a b</j><s>a</s><s>c</s>`, "cvc-id", nil},
	{` r="a c"`, `<j>a b</j>`, "cvc-id", nil},
	{` r="a"`, ``, "cvc-id", nil},
	{``, `<j/><s>a</s>`, "cvc-id", nil},
}

// idDefaultRows are idDefault's documents: i of the default "a b" and r of the
// default "b a".
var idDefaultRows = []documentRow{
	{``, ``, "", nil},
	{` i="b a"`, ``, "", nil},
	{` r="b"`, ``, "", nil},
	// A supplied r refers by each item.
	{` i="a"`, ``, "cvc-id", nil},
	{` i="b"`, ``, "cvc-id", nil},
	{` r="b c"`, ``, "cvc-id", nil},
}

// idNilRows are idNil's documents: a child s of xs:IDREFS and uses i of xs:ID
// and r of xs:IDREFS, itself nillable.
var idNilRows = []documentRow{
	{` xsi:nil="true" i="a b" r="b"`, ``, "", nil},
	{` i="a b" r="b"`, `<s>b a</s>`, "", nil},
	// These two fail under itemless.
	{` xsi:nil="true" i="a b" r="a c"`, ``, "cvc-id", nil},
	{` i="a b"`, `<s>a c</s>`, "cvc-id", nil},
}

// idNestRows are idNest's documents: u, of children j of xs:ID and s of
// xs:IDREFS and uses i and r of them; v, of simple content of xs:ID and a use i
// of it; w, of simple content of xs:IDREFS; d, whose i of xs:ID has the default
// "a b"; and ni of xs:ID and nr of xs:IDREFS, nillable.
var idNestRows = []documentRow{
	{``, ``, "", nil},
	{``, `<u i="a b"/><u i="c" r="b c"/>`, "", nil},
	{``, `<u r="b a"/><u><j>a b</j></u>`, "", nil},
	{``, `<u i="a a"><j>b a</j><s>b</s></u>`, "", nil},
	{``, `<u i="a b"/><v>c d</v><w>d b</w>`, "", nil},
	{``, `<v>a b</v><v>b a</v>`, "", nil},
	{``, `<v i="c d">a b</v><w>d b</w>`, "", nil},
	{``, `<w>b a</w><d/>`, "", nil},
	{``, `<ni>a b</ni><ni>b</ni><ni xsi:nil="true"/><nr>b a</nr>`, "", nil},
	{``, `<ni/><nr xsi:nil="true"/>`, "", nil},
	// The last item of one list binds a second element: these six fail under
	// itemless and under first.
	{``, `<u i="a b"/><u i="c b"/>`, "cvc-id", nil},
	{``, `<u i="a b"/><u><j>c b</j></u>`, "cvc-id", nil},
	{``, `<u i="a b"/><v>c b</v>`, "cvc-id", nil},
	{``, `<v i="a b">c b</v>`, "cvc-id", nil},
	{``, `<u i="c b"/><d/>`, "cvc-id", nil},
	{``, `<u i="a b"/><ni>c b</ni>`, "cvc-id", nil},
	// The last item of one list refers to no ID: these four fail under itemless
	// and under first.
	{``, `<u i="a b" r="a c"/>`, "cvc-id", nil},
	{``, `<u i="a b"><s>a c</s></u>`, "cvc-id", nil},
	{``, `<u i="a b"/><w>a c</w>`, "cvc-id", nil},
	{``, `<u i="a b"/><nr>a c</nr>`, "cvc-id", nil},
	{``, `<ni xsi:nil="true"/><nr>a</nr>`, "cvc-id", nil},
}

// idPicksRows are idPicks' documents: i of xs:ID, r of xs:IDREFS and p, a
// choice of i and r, in any order.
var idPicksRows = []documentRow{
	{``, `<r>b a</r><i>a b</i><i>b</i>`, "", nil},
	{``, `<p><r>b c</r><i>a b</i><i>b</i></p><i>c</i>`, "", nil},
	// These four fail under itemless and under first.
	{``, `<i>a b</i><p><i>c b</i></p>`, "cvc-id", nil},
	{``, `<p><i>a b</i></p><p><i>c b</i></p>`, "cvc-id", nil},
	{``, `<i>a b</i><r>a c</r>`, "cvc-id", nil},
	{``, `<p><i>a b</i><r>a c</r></p>`, "cvc-id", nil},
}

// idHeldRows are idHeld's documents, a sequence of i, of xs:ID, and r?, of
// xs:IDREFS, occurring one or more times.
var idHeldRows = []documentRow{
	{``, `<i>a b</i><r>c b</r><i>b c</i>`, "", nil},
	{``, `<i/>`, "", nil},
	// Fails under itemless and under first.
	{``, `<i>a b</i><r>a c</r>`, "cvc-id", nil},
}

// wildRows are wild's documents: declared matches of an {attribute wildcard}
// beside i of xs:ID and r of xs:IDREFS.
var wildRows = []documentRow{
	{` h:ints="1 2" h:years="2020 2021Z"`, ``, "", nil},
	{` h:ints="" h:years=""`, ``, "", nil},
	{` h:ids="a b" r="b"`, ``, "", nil},
	{` i="a" h:refs="a a"`, ``, "", nil},
	{` h:ids="a b" h:refs="b a"`, ``, "", nil},
	{` h:ents="a b"`, ``, "", []string{"a", "b"}},
	{` h:ints="1 x"`, ``, "cvc-attribute", nil},
	{` h:years="2020 x"`, ``, "cvc-attribute", nil},
	// These four fail under itemless, and the first three under first.
	{` h:ids="b a" r="b c"`, ``, "cvc-id", nil},
	{` i="a" h:refs="a b"`, ``, "cvc-id", nil},
	{` h:ents="a c"`, ``, "cvc-attribute", []string{"a", "b"}},
	{` h:refs="a"`, ``, "cvc-id", nil},
}

// nestedWildRows are nestedWild's documents: declared matches of an {attribute
// wildcard} of the nested type of n.
var nestedWildRows = []documentRow{
	{``, `<n h:ints="1 2" h:ents="b a"/>`, "", []string{"a", "b"}},
	{``, `<n h:ints="1 x"/>`, "cvc-attribute", nil},
	// Fails under first.
	{``, `<n h:ents="a c"/>`, "cvc-attribute", []string{"a", "b"}},
	{``, `<n h:ids="a b" h:refs="b a"/>`, "", nil},
	// These two fail under itemless, and the second under first.
	{``, `<n h:refs="a"/>`, "cvc-id", nil},
	{``, `<n h:ids="a b" h:refs="a c"/>`, "cvc-id", nil},
}

// keyedRows are keyed's documents: c, optional, the one {fields} member of a
// key.
var keyedRows = []documentRow{
	{``, `<c>1 2</c>`, "", nil},
	{``, `<c/>`, "", nil},
	{``, ``, "cvc-identity-constraint", nil},
	{``, `<c>x</c>`, "cvc-type", nil},
}

// allRows are all's documents: an all of a, optional, and b, repeated.
var allRows = []documentRow{
	{``, `<b/><a>1 2</a><b>2020-01-01 2020-01-02</b>`, "", nil},
	{``, `<b/>`, "", nil},
	{``, `<b>x</b>`, "cvc-type", nil},
	{``, `<a/>`, "cvc-complex-content", nil},
}

// groupRows are group's documents: day or oneDay, of the substitution group of
// day, repeated.
var groupRows = []documentRow{
	{``, `<day>2020-01-01 2020-01-02</day><oneDay>2020-01-03</oneDay><day/>`, "", nil},
	// Fails under unchecked.
	{``, `<oneDay/>`, "cvc-type", nil},
	{``, `<day>x</day>`, "cvc-type", nil},
}

// heldRows are held's documents: occurrences of the sequence of a and b.
var heldRows = []documentRow{
	{``, `<a>1 2</a><b>2020-01-01</b><a/><a/><b/>`, "", nil},
	{``, `<a/><b>x</b>`, "cvc-type", nil},
	{``, `<b/>`, "cvc-complex-content", nil},
}

// flatRows are flat's documents: occurrences of the flattened sequence of a and
// b.
var flatRows = []documentRow{
	{``, ``, "", nil},
	{``, `<b>2020-01-01 2020-01-02</b><a>1 2</a><b/><a/>`, "", nil},
	{``, `<a/><b>x</b>`, "cvc-type", nil},
}

// openRows are open's documents: a beside an {open content}, and uses r of
// xs:IDREFS and i of xs:ID.
var openRows = []documentRow{
	{` i="a b" r="b"`, `<z/><a>1 2</a>`, "", nil},
	{``, `<a/><z k="v"/>`, "", nil},
	// Fails under itemless and under first.
	{` i="a b" r="a c"`, `<a/>`, "cvc-id", nil},
	{``, `<a>x</a>`, "cvc-type", nil},
}

// supplyRows are supply's documents: lists whose declaration has a default
// {value constraint}, an optional, a repeated and a nillable child, one of
// simple content, one under maxLength 2 and an <element ref>, beside u, whose
// declaration has none. An empty one, not nilled, holds its default's items
// (cvc-elt clause 5.1); white space alone is no empty content (clause 5.2.1).
var supplyRows = []documentRow{
	{``, ``, "", nil},
	{``, `<a/><b/><b>2020-01-03</b><b/><n/><t/><s/><supplyNums/>`, "", nil},
	{``, `<a><!--c--></a><t k="1"/><u/>`, "", nil},
	// Held as no item, where white space alone taken as empty holds the default's.
	{``, `<a> </a><b> </b><n> </n><t> </t><s> </s><supplyNums> </supplyNums>`, "", nil},
	{``, `<a>3</a><n>5</n><t>9</t><s>3</s><supplyNums>1</supplyNums>`, "", nil},
	{``, `<n xsi:nil="true"/>`, "", nil},
	{``, `<n xsi:nil="false"/>`, "", nil},
	{``, `<a>x</a>`, "cvc-type", nil},
	{``, `<s>1 2 3</s>`, "cvc-type", nil},
}

// suppliedTextRows are suppliedText's documents: a nillable root of simple
// content default "1 2", and a use k.
var suppliedTextRows = []documentRow{
	{``, ``, "", nil},
	{` k="3"`, `<!--c-->`, "", nil},
	{``, ` `, "", nil},
	{``, `4`, "", nil},
	{` xsi:nil="true"`, ``, "", nil},
	{``, `x`, "cvc-complex-type", nil},
}

// suppliedPickRows are suppliedPick's documents: a repeated choice of a and a
// sequence of b, default "1 2", and c, optional, default 2020-01-01.
var suppliedPickRows = []documentRow{
	{``, `<b/>`, "", nil},
	{``, `<a>1</a><b/><c/><b>3</b><b/><c>2020-01-02 2020-01-03</c>`, "", nil},
	{``, `<b> </b><c> </c>`, "", nil},
	{``, `<b>x</b>`, "cvc-type", nil},
}

// suppliedIdsRows are suppliedIds' documents: i, of xs:ID, default "a b", and
// r, of xs:IDREFS, default "b a", of the document element and of n, repeated.
var suppliedIdsRows = []documentRow{
	{``, `<i/><r/>`, "", nil},
	{``, `<i>b a</i><r/>`, "", nil},
	{``, `<n><i/></n><n><r/></n>`, "", nil},
	{``, `<r/><n><i/><r>a</r></n>`, "", nil},
	{``, `<i> </i>`, "", nil},
	{``, `<r/>`, "cvc-id", nil},
	{``, `<n><r/></n>`, "cvc-id", nil},
	// Fails under itemless and under first.
	{``, `<i>b</i><r/>`, "cvc-id", nil},
	// These two bind one ID to two elements.
	{``, `<i/><n><i/></n>`, "cvc-id", nil},
	{``, `<n><i/></n><n><i>c b</i></n>`, "cvc-id", nil},
}

// suppliedEntsRows are suppliedEnts' documents: e, of xs:ENTITIES, default "a
// c".
var suppliedEntsRows = []documentRow{
	{``, ``, "", nil},
	{``, `<e/>`, "", []string{"a", "c"}},
	{``, `<e>a</e>`, "", []string{"a"}},
	// Fails under first.
	{``, `<e/>`, "cvc-type", []string{"a"}},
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
	rows  []documentRow
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, whose sealed
// interfaces' branches the options give.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []documentRow, options ...codec.Option) entry {
	return entry{local, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// entries are the entries, in heldlists.xsd's order but for nums, days, day,
// oneDay and supplyNums, roots of a list type themselves.
var entries = []entry{
	entryOf("kids", DecodeKids, kidsRows),
	entryOf("uses", DecodeUses, usesRows),
	entryOf("refs", DecodeRefs, refsRows),
	entryOf("reps", DecodeReps, repsRows),
	entryOf("dates", DecodeDates, datesRows),
	entryOf("outer", DecodeOuter, outerRows),
	entryOf("pick", DecodePick, pickRows, codec.WithBranches[Pick](PickA{}, PickB{}, PickC{})),
	entryOf("picks", DecodePicks, picksRows, codec.WithBranches[Picked](PickedA{}, PickedB{})),
	entryOf("mix", DecodeMix, mixRows, codec.WithBranches[MixChoice](MixChoiceA{}, MixChoiceB{})),
	entryOf("blocks", DecodeBlocks, blocksRows, codec.WithBranches[BlocksChoice](BlocksChoiceA{}, BlocksChoiceSequence{}), codec.WithBranches[BlocksChoiceChoice](BlocksChoiceChoiceE{}, BlocksChoiceChoiceF{})),
	entryOf("text", DecodeText, textRows),
	entryOf("textual", DecodeTextual, textualRows),
	entryOf("facets", DecodeFacets, facetsRows),
	entryOf("same", DecodeSame, sameRows),
	entryOf("members", DecodeMembers, membersRows),
	entryOf("structs", DecodeStructs, structsRows, codec.WithPrecisionDecimalArms[PrecisionDecimalValue](PrecisionDecimalValueNumerical{}, PrecisionDecimalValuePositiveInfinity{}, PrecisionDecimalValueNegativeInfinity{}, PrecisionDecimalValueNotANumber{})),
	entryOf("nil", DecodeNil, nilRows, codec.WithBranches[Nillable[[]int32, struct{}]](Nilled[[]int32, struct{}]{}, Content[[]int32, struct{}]{}), codec.WithBranches[Nillable[[]Date, struct{}]](Nilled[[]Date, struct{}]{}, Content[[]Date, struct{}]{}), codec.WithBranches[Nillable[[]QName, struct{}]](Nilled[[]QName, struct{}]{}, Content[[]QName, struct{}]{}), codec.WithBranches[Nillable[[]string, struct{}]](Nilled[[]string, struct{}]{}, Content[[]string, struct{}]{})),
	entryOf("nilled", DecodeNilled2, nilledRows, codec.WithBranches[Nillable[Nilled2, Nilled2Attributes]](Nilled[Nilled2, Nilled2Attributes]{}, Content[Nilled2, Nilled2Attributes]{})),
	entryOf("defaults", DecodeDefaults, defaultsRows),
	entryOf("names", DecodeNames, namesRows),
	entryOf("named", DecodeNamed2, namedRows),
	entryOf("ents", DecodeEnts, entsRows),
	entryOf("ent", DecodeEnt2, entRows),
	entryOf("idAll", DecodeIdAll, idAllRows),
	entryOf("idSome", DecodeIdSome, idSomeRows),
	entryOf("idDefault", DecodeIdDefault, idDefaultRows),
	entryOf("idNil", DecodeIdNil, idNilRows, codec.WithBranches[Nillable[IdNil, IdNilAttributes]](Nilled[IdNil, IdNilAttributes]{}, Content[IdNil, IdNilAttributes]{})),
	entryOf("idNest", DecodeIdNest, idNestRows, codec.WithBranches[Nillable[[]string, struct{}]](Nilled[[]string, struct{}]{}, Content[[]string, struct{}]{})),
	entryOf("idPicks", DecodeIdPicks, idPicksRows, codec.WithBranches[IdPicksChoice](IdPicksChoiceI{}, IdPicksChoiceR{}, IdPicksChoiceP{}), codec.WithBranches[PChoice](PChoiceI{}, PChoiceR{})),
	entryOf("idHeld", DecodeIdHeld, idHeldRows),
	entryOf("wild", DecodeWild, wildRows),
	entryOf("nestedWild", DecodeNestedWild, nestedWildRows),
	entryOf("keyed", DecodeKeyed, keyedRows),
	entryOf("all", DecodeAll, allRows),
	entryOf("group", DecodeGroup, groupRows, codec.WithBranches[DaySubstitutionGroup](DaySubstitutionGroupDay{}, DaySubstitutionGroupOneDay{})),
	entryOf("held", DecodeHeld, heldRows),
	entryOf("flat", DecodeFlat, flatRows, codec.WithBranches[FlatSequence](FlatSequenceA{}, FlatSequenceB{})),
	entryOf("open", DecodeOpen, openRows),
	entryOf("supply", DecodeSupply, supplyRows, codec.WithBranches[Nillable[[]int32, struct{}]](Nilled[[]int32, struct{}]{}, Content[[]int32, struct{}]{})),
	entryOf("suppliedText", DecodeSuppliedText, suppliedTextRows, codec.WithBranches[Nillable[SuppliedText, SuppliedTextAttributes]](Nilled[SuppliedText, SuppliedTextAttributes]{}, Content[SuppliedText, SuppliedTextAttributes]{})),
	entryOf("suppliedPick", DecodeSuppliedPick, suppliedPickRows, codec.WithBranches[SuppliedPickChoice](SuppliedPickChoiceA{}, SuppliedPickChoiceSequence{})),
	entryOf("suppliedIds", DecodeSuppliedIds, suppliedIdsRows),
	entryOf("suppliedEnts", DecodeSuppliedEnts, suppliedEntsRows),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows, no document repeated among them: each row's codec outcome is
// codec.Decode's, each valid document is decided to codec.Decode's value and
// each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		var docs []string
		for _, row := range e.rows {
			doc := document(e.local, row)
			docs = append(docs, string(doc))
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if decided != (row.codec == "") {
				t.Errorf("%q: %s's entry decides it %t, codec.Decode's outcome is %q", doc, e.local, decided, outcome)
			}
		}
		if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(docs) {
			t.Errorf("%s: %d distinct documents among %d rows", e.local, distinct, len(docs))
		}
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which
// checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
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

// TestDecodeUndecided pins the documents codec.Decode decodes and an entry
// leaves undecided: a declared match of an {attribute wildcard} whose type is a
// list fixed 1 2, or one of xs:QName.
func TestDecodeUndecided(t *testing.T) {
	schema := parseSchema(t)
	for _, tc := range []struct {
		local string
		row   documentRow
	}{
		{"wild", documentRow{attributes: ` h:fixed="1 2"`}},
		{"wild", documentRow{attributes: ` h:names="h:a"`}},
	} {
		doc := document(tc.local, tc.row)
		e := entries[slices.IndexFunc(entries, func(e entry) bool { return e.local == tc.local })]
		if decided, outcome := e.check(t, schema, doc); decided || outcome != "" {
			t.Errorf("%q: decided %t, codec.Decode's outcome %q, want undecided and codec.Decode decoding it", doc, decided, outcome)
		}
	}
}
