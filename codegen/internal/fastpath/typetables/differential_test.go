package typetables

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

// parseSchema parses this package's typetables.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("typetables.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// docRow is one document TestDecode compares an entry and codec.Decode on: attrs,
// what its document element's start tag holds behind the namespace bindings;
// content, what that element holds; and codec, codec.Decode's outcome, as
// codecOutcome names it, "" for a valid document. undecided marks a valid one
// the entry leaves to codec.Decode.
type docRow struct {
	attrs, content, codec string
	undecided             bool
}

// document is the document whose element, local in urn:typetables, carries
// attrs and holds content, binding the prefix s to that namespace too and xsi.
func document(local, attrs, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:typetables" xmlns:s="urn:typetables" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ` + attrs + `>` + content + `</` + local + `>`)
}

// The contents v holds, valid of xs:decimal alone, of every type of v, and of
// xs:int and not xs:positiveInteger.
const (
	half = `<v>1.5</v>`
	one  = `<v>1</v>`
	zero = `<v>0</v>`
)

// The outcomes of a value, of a content and of an attribute, or of a value of
// simple content, the selected type does not admit; of xs:error or an abstract
// type selected at the document element, and of xs:error at a child, below which
// cvc-complex-type clause 5 charges it first; of a broken ID constraint; and of an
// xsi:type overriding the selection, which codec.Decode does not decode.
const (
	value    = "cvc-type"
	model    = "cvc-complex-content"
	attr     = "cvc-complex-type"
	noType   = "cvc-type"
	noChild  = "cvc-complex-type"
	identID  = "cvc-id"
	declined = "decline"
)

// eRows are e's, T, or I where kind is i: at 788a86a4 e had no entry. The second
// fails where the declared type decides, the fourth where an absent kind reads
// as a match or stops the decode, the fifth where kind's value is collapsed
// ahead of the {test}, and the last three where a selection stands beside an
// xsi:type, which overrides it (cvc-elt clause 4).
var eRows = []docRow{
	{`kind="i"`, one, "", false},
	{`kind="i"`, half, value, false},
	{`kind="z"`, half, "", false},
	{``, half, "", false},
	{`kind=" i "`, half, "", false},
	{`kind="&#105;"`, half, value, false},
	{`kind="&#105;"`, one, "", false},
	{`kind=""`, half, "", false},
	{`s:kind="i"`, half, attr, false},
	{`kind="i" xsi:noNamespaceSchemaLocation="x"`, one, "", false},
	{`kind="i"`, ``, model, false},
	{`kind="z" xsi:type="I"`, one, declined, false},
	{`kind="z" xsi:type="I"`, half, value, false},
	{`kind="i" xsi:type="I"`, one, declined, false},
}

// twoRows are two's: I where kind is i, then P where it is i or p. The first
// fails where the last true alternative wins, the third and the fourth where the
// first disjunct alone is read.
var twoRows = []docRow{
	{`kind="i"`, zero, "", false},
	{`kind="i"`, half, value, false},
	{`kind="p"`, zero, value, false},
	{`kind="p"`, one, "", false},
	{`kind="q"`, half, "", false},
}

// errRows are err's, of the one governing type T, kind x selecting xs:error;
// absRows abs', kind a selecting the abstract A, which M, a governing type no
// {test} selects, may stand for by an xsi:type; onlyRows only's, I whatever kind
// is; and tokenRows token's, whose kind is an xs:NMTOKEN, i selecting xs:error.
var errRows = []docRow{
	{`kind="x"`, one, noType, false},
	{`kind="y"`, half, "", false},
	{``, half, "", false},
}
var absRows = []docRow{
	{`kind="a"`, one, noType, false},
	{`kind="a" xsi:type="M"`, one, declined, false},
	{`kind="b"`, half, "", false},
}
var onlyRows = []docRow{
	{``, one, "", false},
	{`kind="z"`, one, "", false},
	{``, half, value, false},
}
var tokenRows = []docRow{
	{`kind="i"`, one, noType, false},
	{`kind=" i "`, half, "", false},
	{`kind="y"`, half, "", false},
}

// ownRows are own's, whose {test} reads m, which each type defaults to i: the
// first fails where the {test} reads the default.
var ownRows = []docRow{
	{``, half, "", false},
	{`m="i"`, half, value, false},
	{`m="i"`, one, "", false},
}

// bothRows are both's: a v of one character under `@a='1' and (@b='2' or
// @c='3')`, of two under an `@a='1' and @b='4'` or an empty c, and of any
// number else.
var bothRows = []docRow{
	{`a="1" b="2"`, `<v>x</v>`, "", false},
	{`a="1" b="2"`, `<v>xy</v>`, value, false},
	{`a="1" c="3"`, `<v>x</v>`, "", false},
	{`a="1" c="3"`, `<v>xyz</v>`, value, false},
	{`b="2" c="3"`, `<v>xyz</v>`, "", false},
	{`a="1"`, `<v>xyz</v>`, "", false},
	{`a="1" b="4"`, `<v>xy</v>`, "", false},
	{`a="1" b="4"`, `<v>x</v>`, value, false},
	{`c=""`, `<v>xy</v>`, "", false},
	{`c=""`, `<v>xyz</v>`, value, false},
	{`b="4"`, `<v>xyz</v>`, "", false},
}

// xiRows are xi's, whose {test} names xsi:noNamespaceSchemaLocation, which each
// start test passes over: the first two fail where the {test} reads claimed uses
// alone. The rows of the declarations of one governing type that is no complex
// type of attribute uses follow, that attribute, or raw's kind, selecting
// xs:error.
const xsiX, xsiY = `xsi:noNamespaceSchemaLocation="x"`, `xsi:noNamespaceSchemaLocation="y"`

var xiRows = []docRow{
	{xsiX, half, value, false},
	{xsiX, one, "", false},
	{xsiY, half, "", false},
	{``, half, "", false},
}
var listRows = []docRow{
	{``, `2001-01-02 2001-01-03Z`, "", false},
	{xsiY, ``, "", false},
	{xsiX, `2001-01-02`, noType, false},
	{``, `x`, value, false},
}
var dayRows = []docRow{
	{``, `2001-01-02`, "", false},
	{xsiX, `2001-01-02`, noType, false},
	{``, `x`, value, false},
	{`kind="i"`, `2001-01-02`, value, false},
}
var unionRows = []docRow{
	{``, `1`, "", false},
	{xsiY, `true`, "", false},
	{xsiX, `1`, noType, false},
	{``, `x`, value, false},
}
var choiceRows = []docRow{
	{``, `<a>1</a>`, "", false},
	{xsiY, `<b>t</b>`, "", false},
	{xsiX, `<a>1</a>`, noType, false},
	{``, ``, model, false},
}
var rawRows = []docRow{
	{`kind="y"`, `t<q xmlns="urn:q">u</q>`, "", false},
	{``, ``, "", false},
	{`kind="x"`, ``, noType, false},
}

// anyRows are any's as the document element, where a kind selecting a simple
// type or C, neither of which admits one, leaves no document valid; anysRows
// anys', which hands kind down to each.
var anyRows = []docRow{
	{`kind="i"`, one, "", false},
	{`kind="i"`, half, value, false},
	{`kind="z"`, half, "", false},
	{`kind="d"`, `2001-01-02`, value, false},
	{`kind="c"`, `<a>1</a>`, attr, false},
}
var anysRows = []docRow{
	{`kind="d"`, `<any>2001-01-02</any><any kind="z">t</any>`, "", false},
	{`kind="d"`, `<any>x</any>`, value, false},
	{`kind="l"`, `<any>2001-01-02 2001-01-03</any><any/>`, "", false},
	{`kind="u"`, `<any>true</any><any>1</any><any kind="i">` + one + `</any>`, "", false},
	{`kind="u"`, `<any>x</any>`, value, false},
	{`kind="c"`, `<any><a>1</a></any><any><b>t</b></any>`, "", false},
	{`kind="c"`, `<any>t</any>`, attr, false},
	{``, `<any>t</any>`, "", false},
}

// openRows are open's, each of whose types has an {attribute wildcard}; defRows
// def's, defaulted to 7, and fixRows fix's, fixed to 7, over a decimal, or an
// integer where kind is i.
var openRows = []docRow{
	{`kind="i" z="1"`, one, "", false},
	{`kind="i" z="1"`, half, value, false},
	{`kind="z"`, half, "", false},
	{`kind="i" xsi:type="OI"`, one, declined, false},
}
var defRows = []docRow{
	{``, ``, "", false},
	{`kind="i"`, ``, "", false},
	{`kind="i"`, `8`, "", false},
	{`kind="i"`, `7.0`, attr, false},
	{``, `7.0`, "", false},
}
var fixRows = []docRow{
	{``, ``, "", false},
	{`kind="i"`, ``, "", false},
	{`kind="i"`, `07`, "", false},
	{`kind="i"`, `7.0`, attr, false},
	{``, `7.0`, "", false},
	{``, `8`, "cvc-elt", false},
	{`kind="i"`, `8`, "cvc-elt", false},
}

// nilsRows are nils', nillable.
var nilsRows = []docRow{
	{``, half, "", false},
	{`xsi:nil="true" kind="x"`, ``, "", false},
	{`xsi:nil="false" kind="y"`, half, "", false},
	{`xsi:nil="true"`, half, "cvc-elt", false},
	{`xsi:nil="true" xsi:type="T"`, ``, declined, false},
	{``, ``, model, false},
}

// refsRows are refs', e, two?, err?, head{0,2}, abs*, head's group holding
// member, whose own table a child naming it reads.
var refsRows = []docRow{
	{``, `<e>` + half + `</e>`, "", false},
	{``, `<e kind="i">` + one + `</e><two kind="i">` + zero + `</two><err>` + half + `</err><head kind="i">` + one + `</head><member kind="p">` + one + `</member><abs>` + half + `</abs><abs kind="b">` + half + `</abs>`, "", false},
	{``, `<e kind="i">` + half + `</e>`, value, false},
	{``, `<e>` + half + `</e><two kind="p">` + zero + `</two>`, value, false},
	{``, `<e>` + half + `</e><err kind="x">` + one + `</err>`, noChild, false},
	{``, `<e>` + half + `</e><head kind="i">` + half + `</head>`, value, false},
	{``, `<e>` + half + `</e><member kind="i">` + half + `</member>`, "", false},
	{``, `<e>` + half + `</e><member kind="p">` + zero + `</member>`, value, false},
	{``, `<e>` + half + `</e><head/><head/><member/>`, model, false},
	{``, `<e>` + half + `</e><abs kind="a">` + one + `</abs>`, noType, false},
	{``, `<e>` + half + `</e><abs kind="a" xsi:type="M">` + one + `</abs>`, declined, false},
	{``, `<e kind="z" xsi:type="I">` + one + `</e>`, declined, false},
	{``, `<two>` + half + `</two>`, model, false},
}

// solesRows are soles', a particle for each declaration of one governing type, by
// ref and inline.
var solesRows = []docRow{
	{``, ``, "", false},
	{``, `<list>2001-01-02</list><day>2001-01-02</day><union>1</union><choice><b>t</b></choice><raw>t</raw><nils>` + half + `</nils>`, "", false},
	{``, `<dl>2001-01-02</dl><dl>2001-01-02 2001-01-03</dl><dd>2001-01-02</dd><dr>t</dr><dc kind="y">` + one + `</dc>`, "", false},
	{``, `<nils xsi:nil="true"/><dl/>`, "", false},
	{``, `<list ` + xsiX + `>2001-01-02</list>`, noChild, false},
	{``, `<day>x</day>`, value, false},
	{``, `<union ` + xsiX + `>1</union>`, noChild, false},
	{``, `<choice/>`, model, false},
	{``, `<raw kind="x"/>`, noType, false},
	{``, `<dl ` + xsiX + `/>`, noChild, false},
	{``, `<dd ` + xsiX + `>2001-01-02</dd>`, noChild, false},
	{``, `<dr kind="x"/>`, noType, false},
	{``, `<dc kind="x">` + one + `</dc>`, noChild, false},
	{``, `<dc>` + half + `</dc>`, value, false},
}

// localsRows are locals', mixed, a repeated choice of x, y and (err, e{1,2}), y of
// two anonymous types; everyRows every's, an all of e and two?.
var localsRows = []docRow{
	{``, `p<x>` + half + `</x>q<x kind="i">` + one + `</x>r<y kind="i">` + one + `</y><y><w>1</w></y>s<err>` + half + `</err>t<e kind="i">` + one + `</e><e>` + half + `</e>`, "", false},
	{``, `<x kind="i">` + half + `</x>`, value, false},
	{``, `<y><v>1</v></y>`, model, false},
	{``, `<y kind="i"><w>1</w></y>`, model, false},
	{``, `<err kind="x">` + one + `</err><e>` + half + `</e>`, noChild, false},
	{``, `<err>` + one + `</err>`, model, false},
}
var everyRows = []docRow{
	{``, `<two kind="p">` + one + `</two><e kind="i">` + one + `</e>`, "", false},
	{``, `<e kind="i">` + half + `</e>`, value, false},
	{``, `<two/>`, model, false},
}

// The [inherited attributes] rows, over e children without a kind of their own
// but where one is written. parentRows' second fails where nothing is handed
// down, its third where the inherited value wins over e's own, its fifth where a
// decoded value is, its sixth and seventh where a nested type or a nilled one's
// passes none on, its eighth and ninth where g's default is not handed down or
// is behind parent's, its tenth where g's own is, and its eleventh where err's
// selection reads e's alone.
var parentRows = []docRow{
	{`kind="i"`, `<e>` + one + `</e>`, "", false},
	{`kind="i"`, `<e>` + half + `</e>`, value, false},
	{`kind="i"`, `<e kind="z">` + half + `</e>`, "", false},
	{``, `<e>` + half + `</e>`, "", false},
	{`kind=" i "`, `<e>` + half + `</e>`, "", false},
	{`kind="i"`, `<h><e>` + half + `</e></h>`, value, false},
	{`kind="i"`, `<h><e>` + one + `</e></h>`, "", false},
	{``, `<g><e>` + half + `</e></g>`, value, false},
	{`kind="z"`, `<g><e>` + half + `</e></g>`, value, false},
	{`kind="i"`, `<g kind="z"><e>` + half + `</e></g>`, "", false},
	{`kind="x"`, `<h><e>` + one + `</e><err>` + one + `</err></h>`, noChild, false},
	{`kind="x"`, `<h><e>` + one + `</e><err kind="y">` + half + `</err></h>`, "", false},
	{`kind="i"`, `<h xsi:nil="true"/>`, "", false},
}

// childlessRows are childless', which reaches parent's nested types and hands
// nothing down, keptRows kept's, whose kind is not inheritable, and defaultedRows
// defaulted's, whose kind is supplied and handed down.
var childlessRows = []docRow{
	{``, `<e>` + half + `</e><g><e>` + one + `</e></g><h><e>` + half + `</e></h>`, "", false},
	{``, `<g><e>` + half + `</e></g>`, value, false},
	{``, `<g kind="z"><e>` + half + `</e></g>`, "", false},
}
var keptRows = []docRow{
	{`kind="i"`, `<e>` + half + `</e><h><e>` + half + `</e></h>`, "", false},
	{`kind="i"`, `<e kind="i">` + half + `</e>`, value, false},
}
var defaultedRows = []docRow{
	{``, `<e>` + half + `</e>`, value, false},
	{``, `<e>` + one + `</e>`, "", false},
	{``, `<h><e>` + half + `</e></h>`, value, false},
	{`kind="z"`, `<e>` + half + `</e>`, "", false},
}

// nestsRows are nests', which hands kind to an e below each other shape of
// content a nested type has: each charged for a v fails, decided, where the
// function of that shape passes nothing on, gt's where it passes its own tag
// alone. Those of ga, gb and gx, each of an all, hold e behind its sibling too,
// and the second of ga's an e its {open content} holds raw, whatever its v.
var nestsRows = []docRow{
	{`kind="i"`, `<gc><e>` + one + `</e></gc><gf><e>` + one + `</e><w>1</w></gf><gs><e>` + one + `</e></gs><gm><head>` + one + `</head></gm><gh><e>` + one + `</e><w>1</w></gh><gh/>`, "", false},
	{`kind="i"`, `<gc><e>` + half + `</e></gc>`, value, false},
	{`kind="i"`, `<gf><e>` + one + `</e><e>` + half + `</e></gf>`, value, false},
	{`kind="i"`, `<gm><head>` + half + `</head></gm>`, value, false},
	{`kind="i"`, `<gs><e>` + half + `</e></gs>`, value, false},
	{`kind="p"`, `<gm><member>` + zero + `</member></gm>`, value, false},
	{`kind="i"`, `<gt tag="t"><e>` + half + `</e></gt>`, value, false},
	{`kind="i"`, `<gt tag="t"><e>` + one + `</e></gt><gt><e kind="z">` + half + `</e></gt>`, "", false},
	{`kind="i"`, `<gh><e>` + half + `</e><w>1</w></gh>`, value, false},
	{`kind="i"`, `<ga><w>1</w><e>` + one + `</e><e kind="z">` + half + `</e><q xmlns="urn:q"/></ga><gb><w>1</w><e>` + one + `</e></gb><gb/><gx>t<head>` + one + `</head>u<e>` + one + `</e>v</gx>`, "", false},
	{`kind="i"`, `<ga><e>` + one + `</e><q xmlns="urn:q"/><e>` + half + `</e></ga>`, "", false},
	{`kind="i"`, `<ga><w>1</w><e>` + half + `</e></ga>`, value, false},
	{`kind="i"`, `<ga><e>` + one + `</e><e>` + half + `</e></ga>`, value, false},
	{`kind="i"`, `<ga><e z="1">` + one + `</e></ga>`, attr, false},
	{`kind="i"`, `<ga><e/><e/><e/></ga>`, model, false},
	{`kind="i"`, `<ga><w>1</w></ga>`, model, false},
	{`kind="i"`, `<gb><w>1</w><e>` + half + `</e></gb>`, value, false},
	{`kind="i"`, `<gb><e>` + one + `</e></gb>`, model, false},
	{`kind="i"`, `<gx><head>` + half + `</head><e>` + one + `</e></gx>`, value, false},
	{`kind="i"`, `<gx><head>` + one + `</head><e>` + half + `</e></gx>`, value, false},
	{`kind="p"`, `<gx><member>` + zero + `</member><e>` + half + `</e></gx>`, value, false},
	{``, `<ga><w>1</w><e>` + half + `</e></ga><gb><w>1</w><e>` + half + `</e></gb><gx><head>` + half + `</head><e>` + half + `</e></gx>`, "", false},
	{``, `<gc><e>` + half + `</e></gc><gf><e>` + half + `</e></gf><gm><head>` + half + `</head></gm><gs/><gh><e>` + half + `</e><w>1</w></gh>`, "", false},
}

// besideRows are beside's, e? ahead of a skip wildcard: an e its particle
// refuses is undecided and never held raw.
var besideRows = []docRow{
	{``, `<e kind="i">` + one + `</e><q xmlns="urn:q"/>`, "", false},
	{``, `<q xmlns="urn:q"/>`, "", false},
	{``, `<e kind="i">` + half + `</e>`, value, false},
	{``, `<e z="1">` + half + `</e>`, attr, false},
	{``, `<e/><e/>`, model, false},
}

// flatRows are flat's, whose own content is flattened.
var flatRows = []docRow{
	{`kind="i"`, `<e>` + one + `</e><e>` + one + `</e><w>1</w>`, "", false},
	{`kind="i"`, `<w>1</w><e>` + half + `</e>`, value, false},
	{`kind="i"`, `<e kind="z">` + half + `</e>`, "", false},
}

// tallRows are tall's, of K, whose content is an all, or of xs:anyType itself,
// which holds no e raw.
var tallRows = []docRow{
	{`kind="z"`, `<w>1</w><e>` + half + `</e>`, "", false},
	{`kind="i"`, `<w>1</w><e>` + one + `</e>`, "", false},
	{`kind="i"`, `<w>1</w><e>` + half + `</e>`, value, false},
	{`kind="i"`, `<e>` + one + `</e>`, model, false},
	{``, `t`, "", false},
	{``, `<w>1</w><e>` + half + `</e>`, "", true},
}

// laxRows are lax's, whose {attribute wildcard} attributes s:kind to the
// inheritable top-level declaration, and skipRows skip's, whose does not.
var laxRows = []docRow{
	{`s:kind="i"`, `<qe>` + half + `</qe>`, value, false},
	{`s:kind="i"`, `<qe>` + one + `</qe>`, "", false},
	{`s:kind="z" kind="i"`, `<qe>` + half + `</qe>`, "", false},
}
var skipRows = []docRow{
	{`s:kind="i"`, `<qe>` + half + `</qe>`, "", false},
}

// itRows are it's, the document element's own ID one of the document's, and
// idsRows ids', x's content an xs:ID, bound by the element holding x, ids or
// its ia, where kind is i.
var itRows = []docRow{
	{`id="a"`, ``, "", false},
	{`id="a" kind="i"`, `<r>a</r>`, "", false},
	{`id="a"`, `<r>b</r>`, identID, false},
	{`kind="i"`, ``, model, false},
}
var idsRows = []docRow{
	{``, `<x>a</x><x>a</x>`, "", false},
	{`kind="i"`, `<x>a</x><it kind="z"><r>a</r></it>`, "", false},
	{``, `<x>a</x><it><r>a</r></it>`, identID, false},
	{`kind="i"`, `<x>a</x><it kind="z" id="a"/>`, identID, false},
	{``, `<it id="a"/><it id="a"/>`, identID, false},
	{``, `<it id="a"/><it id="b"><r>a</r></it>`, "", false},
	{`kind="i"`, `<x>1</x>`, value, false},
	{`kind="i"`, `<ia><it kind="z"><r>a</r></it><x>a</x><x>a</x></ia>`, "", false},
	{`kind="i"`, `<x>a</x><ia><x>a</x></ia>`, identID, false},
	{`kind="i"`, `<ia><x>a</x></ia><ia><x>a</x></ia>`, identID, false},
	{``, `<ia><it id="a"/></ia><ia><it id="a"/></ia>`, identID, false},
	{``, `<ia><it id="a"/></ia><ia><it id="b"><r>a</r></it></ia>`, "", false},
}

// The wildcard guard's rows. A child of a wildcard, or an element below one or
// below an element of xs:anyType itself, that names a declaration with a {type
// table}, or whose content does, is undecided whatever codec.Decode makes of it,
// the valid ones too. Of guardRows, day's and list's fail, decided, where
// wildcardDecisionOf alone reads such a declaration's own {type definition}, a
// simple type's match needing no more, and err's, of a complex type, where
// admissionOf reads err's too. No row fails for e, on which Generate then
// errors, nor for box and crate, whose content holds an e, crate's in an all,
// and den, whose content reaches one through a type that reaches itself: where
// admissionOf keeps them the file does not compile. plain's and untabled's pin
// that the entry decides another child.
var guardRows = []docRow{
	{``, `<e kind="i">` + half + `</e>`, value, false},
	{``, `<e kind="i">` + one + `</e>`, "", true},
	{``, `<err kind="x">` + one + `</err>`, noType, false},
	{``, `<day ` + xsiX + `>2001-01-02</day>`, noType, false},
	{``, `<list ` + xsiX + `>2001-01-02</list>`, noType, false},
	{``, `<box><e kind="i">` + half + `</e></box>`, value, false},
	{``, `<box><e kind="i">` + one + `</e></box>`, "", true},
	{``, `<crate><w>1</w><e kind="i">` + half + `</e></crate>`, value, false},
	{``, `<crate><w>1</w><e kind="i">` + one + `</e></crate>`, "", true},
	{``, `<den><d><r kind="i"><r><e>` + half + `</e></r></r></d></den>`, value, false},
	{``, `<den><d><r kind="i"><r><e>` + one + `</e></r></r></d></den>`, "", true},
	{``, `<raw kind="x"/>`, noType, false},
	{``, `<raw kind="y"/>`, "", true},
	{``, `<plain>1</plain>`, "", false},
	{``, `<plain>x</plain>`, value, false},
	{``, `<untabled kind="i">` + half + `</untabled>`, "", false},
}

// wildRows are wild's, one of whose types holds a strict wildcard: a child it
// admits is decided by its own declaration, or left undecided, as strict's is.
var wildRows = []docRow{
	{`kind="i"`, `<plain>1</plain>`, "", false},
	{`kind="i"`, `<plain>x</plain>`, value, false},
	{`kind="i"`, `<untabled>` + half + `</untabled>`, "", false},
	{`kind="i"`, `<untabled>x</untabled>`, attr, false},
	{`kind="i"`, `<e kind="i">` + half + `</e>`, value, false},
	{`kind="i"`, `<e kind="i">` + one + `</e>`, "", true},
	{``, `t`, "", false},
}

// laxlyRows are the rows of laxly, whose lax wildcard holds an undeclared child
// raw, and heldRows held's, whose c is of xs:anyType itself: each second and
// third one fails, decided, where a raw hold follows raw's declaration, of the
// one governing type xs:anyType itself.
var laxlyRows = []docRow{
	{``, `<q xmlns="urn:q"/>`, "", false},
	{``, `<raw kind="x"/>`, noType, false},
	{``, `<raw/>`, "", true},
	{``, `<e kind="i">` + half + `</e>`, value, false},
}
var heldRows = []docRow{
	{``, `<c>t<q xmlns="urn:q"/></c>`, "", false},
	{``, `<c><raw kind="x"/></c>`, noType, false},
	{``, `<c><raw/></c>`, "", true},
	{``, `<c><e kind="i">` + half + `</e></c>`, value, false},
}

// fiveDeep is content below five r elements, each of R.
func fiveDeep(content string) string {
	return strings.Repeat(`<r>`, 5) + content + strings.Repeat(`</r>`, 5)
}

// deepRows are deep's, of R, which reaches itself, an e and an it five levels
// below it; and denRows den's, whose type RD, walked ahead of R, holds no e of its
// own.
var deepRows = []docRow{
	{`kind="i"`, fiveDeep(`<e>` + one + `</e>`), "", false},
	{`kind="i"`, fiveDeep(`<e>` + half + `</e>`), value, false},
	{``, fiveDeep(`<e>` + half + `</e>`), "", false},
	{`kind="i"`, `<r kind="z">` + fiveDeep(`<e>`+half+`</e>`) + `</r>`, "", false},
	{`kind="z"`, `<r kind="i">` + fiveDeep(`<e>`+half+`</e>`) + `</r>`, value, false},
	{``, `<it id="a"/>` + fiveDeep(`<it><r>a</r></it>`), "", false},
	{``, `<it id="a"/>` + fiveDeep(`<it><r>b</r></it>`), identID, false},
	{``, `<it id="a"/>` + fiveDeep(`<it id="a"/>`), identID, false},
	{`kind="i"`, fiveDeep(`<it/>`), model, false},
}
var denRows = []docRow{
	{``, `<d><r kind="i">` + fiveDeep(`<e>`+one+`</e>`) + `</r></d>`, "", false},
	{``, `<d><r kind="i">` + fiveDeep(`<e>`+half+`</e>`) + `</r></d>`, value, false},
}

// linkRows are link's, whose table selects, at each level, by the kind of the
// nearest link that has one.
var linkRows = []docRow{
	{`kind="i"`, one + `<link>` + one + `<link>` + one + `<link>` + one + `</link></link></link>`, "", false},
	{`kind="i"`, one + `<link>` + one + `<link>` + one + `<link>` + half + `</link></link></link>`, value, false},
	{`kind="i"`, one + `<link kind="z">` + half + `<link>` + half + `</link></link>`, "", false},
	{``, half + `<link kind="i">` + one + `<link>` + half + `</link></link>`, value, false},
	{`id="a"`, half + `<link id="b">` + half + `<link r="a">` + half + `</link></link>`, "", false},
	{`id="a"`, half + `<link id="b">` + half + `<link r="c">` + half + `</link></link>`, identID, false},
	{`id="a"`, half + `<link id="b">` + half + `<link id="a">` + half + `</link></link>`, identID, false},
}

// testRows are the rows of an element of FI where its {test} is true, over each
// attrs of holds, and of F, over each of fails: v is 1.5, which FI does not admit,
// and then 1, whose value tells the two types apart.
func testRows(holds, fails []string) []docRow {
	var rows []docRow
	for _, attrs := range holds {
		rows = append(rows, docRow{attrs, half, value, false}, docRow{attrs, one, "", false})
	}
	for _, attrs := range fails {
		rows = append(rows, docRow{attrs, half, "", false}, docRow{attrs, one, "", false})
	}
	return rows
}

// The rows of each element from has to notcast, by the {test} of its one
// alternative, which typetables.xsd states: each fails where a DecodeN declines
// the form its {test} is of.
//
// An empty a of hasRows fails where a presence reads as a value that is not
// empty; ` 1.0 ` and `1e0` of numRows under a string or an integer reading, and
// `0x1p0` of it and `infinity` of nonumRows where the lexical space is
// strconv.ParseFloat's; `x` of notnumRows, of untruthRows, of notcallRows and of
// notcastRows, and a refused operand of neitherRows and ungreaterRows, where a
// cast that raises reads as false under fn:not; 9007199254740993 of largeRows
// where the value and the numeral are compared exactly, not as xs:doubles; NaN of
// nonumRows where no comparison holds of it; `10` and `9` of greaterRows under a
// string comparison; and no a of notcastRows and of nottruthRows, and no a of
// notgreaterRows and no b of ungreaterRows, beside the other, where a cast without
// `?` treats an absent attribute as a constructor call does.
var (
	hasRows        = testRows([]string{`a=""`, `a="0"`}, []string{``, `b="1"`})
	hasnoRows      = testRows([]string{``, `b="1"`}, []string{`a=""`})
	hasbothRows    = testRows([]string{`a="" b=""`}, []string{`a="1"`, `b="1"`, ``})
	hasnotbothRows = testRows([]string{``, `a="1"`, `a="1" b="2"`, `b="x"`}, []string{`a="1" b="1"`, `a="1" b="x"`})
	textRows       = testRows([]string{`a="y"`, `a=""`, `a=" x"`}, []string{`a="x"`, ``})
	nottextRows    = testRows([]string{`a="y"`, `a=""`, ``}, []string{`a="x"`})
	numRows        = testRows([]string{`a="1"`, `a=" 1.0 "`, `a="1e0"`}, []string{`a="2"`, `a="x"`, `a=""`, ``, `a="0x1p0"`})
	notnumRows     = testRows([]string{`a="2"`, ``, `a="NaN"`}, []string{`a="1"`, `a="x"`, `a=""`})
	nonumRows      = testRows([]string{`a="2"`, `a="NaN"`, `a="INF"`}, []string{`a="1.0"`, `a="x"`, `a="infinity"`, `a=""`, ``})
	bandRows       = testRows([]string{`a="4.5"`}, []string{`a="5"`, `a="0"`, `a="NaN"`, `a="x"`, ``})
	largeRows      = testRows([]string{`a="9007199254740994"`}, []string{`a="9007199254740993"`})
	infiniteRows   = testRows([]string{`a="1"`, `a="-INF"`}, []string{`a="INF"`, `a="1e400"`, `a="NaN"`, `a="infinity"`, ``})
	neitherRows    = testRows([]string{`a="2" b="1"`, ``}, []string{`a="1" b="1"`, `a="2" b="2"`, `a="x" b="1"`, `a="2" b="x"`, `a="x"`})
	truthRows      = testRows([]string{`a="1"`, `a=" true "`}, []string{`a="0"`, `a="x"`, `a="TRUE"`, ``})
	untruthRows    = testRows([]string{`a="0"`, `a="false"`, ``}, []string{`a="1"`, `a="x"`, `a=""`})
	nottruthRows   = testRows([]string{`a="0"`}, []string{`a="1"`, `a="x"`, ``})
	intsRows       = testRows([]string{`a="1" b="01"`, `a="-0" b="0"`}, []string{`a="1" b="2"`, `a="1" b="1.0"`, `a="1"`, `b="1"`, ``, `a="2147483648" b="2147483648"`})
	greaterRows    = testRows([]string{`a="10" b="9"`}, []string{`a="9" b="10"`, `a="9" b="9"`, `a="10"`, `b="9"`})
	ungreaterRows  = testRows([]string{`a="9" b="10"`, `b="9"`}, []string{`a="10" b="9"`, `a="9"`, `a="x" b="10"`, `b="x"`, ``})
	notgreaterRows = testRows([]string{`a="9" b="10"`, `a="9"`}, []string{`a="10" b="9"`, `b="9"`, `a="x"`, ``})
	nonzeroRows    = testRows([]string{`a="1"`, `a=" -1 "`}, []string{`a="0"`, `a="-0"`, `a="x"`, ``})
	intRows        = testRows([]string{`a="2"`, `a="+10"`}, []string{`a="1"`, `a="2.0"`, `a="2147483648"`, ``})
	smallRows      = testRows([]string{`a="2147483647"`, `a="-2147483648"`}, []string{`a="2147483648"`, `a="x"`, ``})
	notcallRows    = testRows([]string{`a="2"`, ``}, []string{`a="1"`, `a="x"`, `a="1.0"`})
	notcastRows    = testRows([]string{`a="2"`}, []string{`a="1"`, `a="x"`, ``})
)

// walkedRows are walked's, whose first {test} casts a to xs:boolean and whose
// second selects FP. Each valid row of no a and of `a="x"` fails where an error
// ends the walk, and each of `a="0"` and `a="x"` where the cast reads as a
// presence.
var walkedRows = append(testRows([]string{`a="1"`, `a=" true "`, `a="1" kind="p"`}, []string{`a="0"`, `a="x"`, ``}),
	docRow{`a="1" kind="p"`, zero, "", false},
	docRow{`a="x" kind="p"`, zero, value, false},
	docRow{`a="x" kind="p"`, one, "", false},
	docRow{`a="0" kind="p"`, zero, value, false},
	docRow{`kind="p"`, zero, value, false},
	docRow{`kind="p"`, one, "", false},
)

// particleRows are the rows of tests: each of those of a document element of the
// names below, with the same outcome, and an a tests hands down, which a presence,
// a comparison and a cast each read as an own one.
var particleRows = func() []docRow {
	var rows []docRow
	for _, of := range []struct {
		local string
		rows  []docRow
	}{
		{"has", hasRows}, {"hasno", hasnoRows}, {"hasboth", hasbothRows}, {"hasnotboth", hasnotbothRows}, {"text", textRows}, {"nottext", nottextRows}, {"num", numRows}, {"notnum", notnumRows}, {"nonum", nonumRows}, {"band", bandRows}, {"large", largeRows}, {"infinite", infiniteRows}, {"neither", neitherRows}, {"truth", truthRows}, {"untruth", untruthRows}, {"nottruth", nottruthRows}, {"ints", intsRows}, {"greater", greaterRows}, {"ungreater", ungreaterRows}, {"notgreater", notgreaterRows}, {"nonzero", nonzeroRows}, {"int", intRows}, {"small", smallRows}, {"notcall", notcallRows}, {"notcast", notcastRows}, {"walked", walkedRows},
	} {
		for _, r := range of.rows {
			rows = append(rows, docRow{``, `<` + of.local + ` ` + r.attrs + `>` + r.content + `</` + of.local + `>`, r.codec, false})
		}
	}
	return append(rows,
		docRow{`a="1"`, `<has>` + half + `</has>`, value, false},
		docRow{`a="1"`, `<num>` + half + `</num><num a="2">` + half + `</num>`, value, false},
		docRow{`a="1"`, `<num a="2">` + half + `</num>`, "", false},
		docRow{`a="1"`, `<truth>` + half + `</truth>`, value, false},
		docRow{`a="1"`, `<ints b="1">` + half + `</ints>`, value, false},
		docRow{`a="1"`, `<has>` + one + `</has><notcast>` + half + `</notcast>`, "", false},
	)
}()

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
// element; its rows; and check, which runs checkEntry on doc and names
// codec.Decode's outcome on it.
type entry struct {
	local string
	rows  []docRow
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// branches are the codec.WithBranches of each sealed interface, and each
// instantiation of Nillable, the entries reach.
var branches = []codec.Option{
	codec.WithBranches[E](EI{}, ET{}),
	codec.WithBranches[Two](TwoI{}, TwoP{}, TwoT{}),
	codec.WithBranches[Abs](AbsM{}, AbsT{}),
	codec.WithBranches[Own](OwnDI{}, OwnD{}),
	codec.WithBranches[Both](BothAlternative1{}, BothAlternative2{}, BothJ{}),
	codec.WithBranches[Xi](XiI{}, XiT{}),
	codec.WithBranches[Union](UInt(0), UBoolean(false)),
	codec.WithBranches[U](UInt(0), UBoolean(false)),
	codec.WithBranches[Choice](ChoiceA{}, ChoiceB{}),
	codec.WithBranches[C](CA{}, CB{}),
	codec.WithBranches[Any](AnyI{}, AnyDate{}, AnyDates{}, AnyU{}, AnyC{}, AnyAnyType{}),
	codec.WithBranches[Open](OpenOI{}, OpenO{}),
	codec.WithBranches[Def](DefSI{}, DefS{}),
	codec.WithBranches[Fix](FixSI{}, FixS{}),
	codec.WithBranches[Nillable[Nils, NilsAttributes]](Nilled[Nils, NilsAttributes]{}, Content[Nils, NilsAttributes]{}),
	codec.WithBranches[Nillable[H, struct{}]](Nilled[H, struct{}]{}, Content[H, struct{}]{}),
	codec.WithBranches[Head](HeadI{}, HeadT{}),
	codec.WithBranches[Member](MemberP{}, MemberT{}),
	codec.WithBranches[HeadSubstitutionGroup](HeadSubstitutionGroupHead{}, HeadSubstitutionGroupMember{}),
	codec.WithBranches[LocalsChoice](LocalsChoiceX{}, LocalsChoiceY{}, LocalsChoiceSequence{}),
	codec.WithBranches[LocalsX](LocalsXI{}, LocalsXT{}),
	codec.WithBranches[LocalsY](LocalsYAlternative1{}, LocalsYDefault{}),
	codec.WithBranches[DefaultedChoice](DefaultedChoiceE{}, DefaultedChoiceH{}),
	codec.WithBranches[NestsChoice](NestsChoiceGc{}, NestsChoiceGf{}, NestsChoiceGs{}, NestsChoiceGm{}, NestsChoiceGt{}, NestsChoiceGh{}, NestsChoiceGa{}, NestsChoiceGb{}, NestsChoiceGx{}),
	codec.WithBranches[GC](GCE{}, GCW{}),
	codec.WithBranches[GFChoice](GFChoiceE{}, GFChoiceW{}),
	codec.WithBranches[GSChoice](GSChoiceE{}, GSChoiceW{}),
	codec.WithBranches[FlatChoice](FlatChoiceE{}, FlatChoiceW{}),
	codec.WithBranches[Tall](TallK{}, TallAnyType{}),
	codec.WithBranches[Qe](QeI{}, QeT{}),
	codec.WithBranches[It](ItIR{}, ItIT{}),
	codec.WithBranches[IdsX](IdsXID{}, IdsXString{}),
	codec.WithBranches[IAX](IAXID{}, IAXString{}),
	codec.WithBranches[Wild](WildW{}, WildAnyType{}),
	codec.WithBranches[Link](LinkNI{}, LinkN{}),
	codec.WithBranches[Has](HasFI{}, HasF{}),
	codec.WithBranches[Hasno](HasnoFI{}, HasnoF{}),
	codec.WithBranches[Hasboth](HasbothFI{}, HasbothF{}),
	codec.WithBranches[Hasnotboth](HasnotbothFI{}, HasnotbothF{}),
	codec.WithBranches[Text](TextFI{}, TextF{}),
	codec.WithBranches[Nottext](NottextFI{}, NottextF{}),
	codec.WithBranches[Num](NumFI{}, NumF{}),
	codec.WithBranches[Notnum](NotnumFI{}, NotnumF{}),
	codec.WithBranches[Nonum](NonumFI{}, NonumF{}),
	codec.WithBranches[Band](BandFI{}, BandF{}),
	codec.WithBranches[Large](LargeFI{}, LargeF{}),
	codec.WithBranches[Infinite](InfiniteFI{}, InfiniteF{}),
	codec.WithBranches[Neither](NeitherFI{}, NeitherF{}),
	codec.WithBranches[Truth](TruthFI{}, TruthF{}),
	codec.WithBranches[Untruth](UntruthFI{}, UntruthF{}),
	codec.WithBranches[Nottruth](NottruthFI{}, NottruthF{}),
	codec.WithBranches[Ints](IntsFI{}, IntsF{}),
	codec.WithBranches[Greater](GreaterFI{}, GreaterF{}),
	codec.WithBranches[Ungreater](UngreaterFI{}, UngreaterF{}),
	codec.WithBranches[Notgreater](NotgreaterFI{}, NotgreaterF{}),
	codec.WithBranches[Nonzero](NonzeroFI{}, NonzeroF{}),
	codec.WithBranches[Int](IntFI{}, IntF{}),
	codec.WithBranches[Small](SmallFI{}, SmallF{}),
	codec.WithBranches[Notcall](NotcallFI{}, NotcallF{}),
	codec.WithBranches[Notcast](NotcastFI{}, NotcastF{}),
	codec.WithBranches[Walked](WalkedFI{}, WalkedFP{}, WalkedF{}),
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with branches.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []docRow) entry {
	return entry{local, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, branches...)
		return checkEntry(t, schema, decode, branches, doc), codecOutcome(err)
	}}
}

// entries are the entries of typetables.xsd's declarations but plain, untabled,
// box, crate, qe, head and member, which its others reach, in its order.
var entries = []entry{
	entryOf("e", DecodeE, eRows),
	entryOf("two", DecodeTwo, twoRows),
	entryOf("err", DecodeErr, errRows),
	entryOf("abs", DecodeAbs, absRows),
	entryOf("only", DecodeOnly, onlyRows),
	entryOf("token", DecodeToken, tokenRows),
	entryOf("own", DecodeOwn, ownRows),
	entryOf("both", DecodeBoth, bothRows),
	entryOf("xi", DecodeXi, xiRows),
	entryOf("list", DecodeList, listRows),
	entryOf("day", DecodeDay, dayRows),
	entryOf("union", DecodeUnion, unionRows),
	entryOf("choice", DecodeChoice, choiceRows),
	entryOf("raw", DecodeRaw, rawRows),
	entryOf("any", DecodeAny, anyRows),
	entryOf("anys", DecodeAnys, anysRows),
	entryOf("open", DecodeOpen, openRows),
	entryOf("def", DecodeDef, defRows),
	entryOf("fix", DecodeFix, fixRows),
	entryOf("nils", DecodeNils, nilsRows),
	entryOf("refs", DecodeRefs, refsRows),
	entryOf("soles", DecodeSoles, solesRows),
	entryOf("locals", DecodeLocals, localsRows),
	entryOf("every", DecodeEvery, everyRows),
	entryOf("parent", DecodeParent, parentRows),
	entryOf("childless", DecodeChildless, childlessRows),
	entryOf("kept", DecodeKept, keptRows),
	entryOf("defaulted", DecodeDefaulted, defaultedRows),
	entryOf("nests", DecodeNests, nestsRows),
	entryOf("flat", DecodeFlat, flatRows),
	entryOf("tall", DecodeTall, tallRows),
	entryOf("beside", DecodeBeside, besideRows),
	entryOf("lax", DecodeLax, laxRows),
	entryOf("skip", DecodeSkip, skipRows),
	entryOf("it", DecodeIt, itRows),
	entryOf("ids", DecodeIds, idsRows),
	entryOf("wild", DecodeWild, wildRows),
	entryOf("strict", DecodeStrict, guardRows),
	entryOf("laxly", DecodeLaxly, laxlyRows),
	entryOf("held", DecodeHeld, heldRows),
	entryOf("den", DecodeDen, denRows),
	entryOf("deep", DecodeDeep, deepRows),
	entryOf("link", DecodeLink, linkRows),
	entryOf("has", DecodeHas, hasRows),
	entryOf("hasno", DecodeHasno, hasnoRows),
	entryOf("hasboth", DecodeHasboth, hasbothRows),
	entryOf("hasnotboth", DecodeHasnotboth, hasnotbothRows),
	entryOf("text", DecodeText, textRows),
	entryOf("nottext", DecodeNottext, nottextRows),
	entryOf("num", DecodeNum, numRows),
	entryOf("notnum", DecodeNotnum, notnumRows),
	entryOf("nonum", DecodeNonum, nonumRows),
	entryOf("band", DecodeBand, bandRows),
	entryOf("large", DecodeLarge, largeRows),
	entryOf("infinite", DecodeInfinite, infiniteRows),
	entryOf("neither", DecodeNeither, neitherRows),
	entryOf("truth", DecodeTruth, truthRows),
	entryOf("untruth", DecodeUntruth, untruthRows),
	entryOf("nottruth", DecodeNottruth, nottruthRows),
	entryOf("ints", DecodeInts, intsRows),
	entryOf("greater", DecodeGreater, greaterRows),
	entryOf("ungreater", DecodeUngreater, ungreaterRows),
	entryOf("notgreater", DecodeNotgreater, notgreaterRows),
	entryOf("nonzero", DecodeNonzero, nonzeroRows),
	entryOf("int", DecodeInt, intRows),
	entryOf("small", DecodeSmall, smallRows),
	entryOf("notcall", DecodeNotcall, notcallRows),
	entryOf("notcast", DecodeNotcast, notcastRows),
	entryOf("walked", DecodeWalked, walkedRows),
	entryOf("tests", DecodeTests, particleRows),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows: each row's codec outcome is codec.Decode's, and each valid document but
// one marked undecided is decided to codec.Decode's value, and no other is.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for _, row := range e.rows {
			doc := document(e.local, row.attrs, row.content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if want := row.codec == "" && !row.undecided; decided != want {
				t.Errorf("%q: %s's entry decides it: %t, want %t; the row's outcome is %q", doc, e.local, decided, want, row.codec)
			}
		}
	}
}

// TestDecodeCrossed holds each entry to codec.Decode over every pair of an attrs
// and a content of its rows, its own row or not, each distinct pair once: none
// decides a document codec.Decode does not decode, or to another value, and none
// but one with a row marked undecided leaves undecided one codec.Decode decodes.
func TestDecodeCrossed(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		partial := false
		for _, row := range e.rows {
			partial = partial || row.undecided
		}
		var tags, contents []string
		for _, row := range e.rows {
			if !slices.Contains(tags, row.attrs) {
				tags = append(tags, row.attrs)
			}
			if !slices.Contains(contents, row.content) {
				contents = append(contents, row.content)
			}
		}
		documents, decodes := 0, 0
		for _, attrs := range tags {
			for _, content := range contents {
				doc := document(e.local, attrs, content)
				decided, outcome := e.check(t, schema, doc)
				documents++
				if outcome != "" {
					continue
				}
				decodes++
				if !decided && !partial {
					t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
				}
			}
		}
		t.Logf("%s: codec.Decode decodes %d of %d documents", e.local, decodes, documents)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which checkEntry
// accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, row.attrs, row.content))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
