package nillables

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's nillables.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("nillables.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:nillables, holds r: its
// start tag binds the prefixes xsi, xs and t, of urn:nillables, and its DOCTYPE
// declares the unparsed entity pic.
func document(local string, r row) []byte {
	return []byte(`<!DOCTYPE ` + local + ` [<!NOTATION g SYSTEM "g"><!ENTITY pic SYSTEM "p" NDATA g>]>` +
		`<` + local + ` xmlns="urn:nillables" xmlns:t="urn:nillables" xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ` + r.attrs + `>` + r.content + `</` + local + `>`)
}

// nillableRows are nillable's, a document element of xs:int, and, their attribute
// taken as a start tag's, those each simple root shares.
var nillableRows = []row{
	{``, `5`, ""},
	{`xsi:nil="true"`, ``, ""},
	{`xsi:nil=" 1 "`, ``, ""},
	{`xsi:nil="true" xsi:schemaLocation="urn:x x.xsd"`, `<!--c--><?p i?>`, ""},
	{`xsi:nil="false"`, `5`, ""},
	{`xsi:nil="0"`, ` 5 `, ""},
	// An empty CDATA section is no character (cvc-elt clause 3.2.3.1).
	{`xsi:nil="true"`, `<![CDATA[]]>`, ""},
	// The next two are decided where a nilled element's content is skipped.
	{`xsi:nil="true"`, `5`, "cvc-elt"},
	{`xsi:nil="true"`, ` `, "cvc-elt"},
	{`xsi:nil="true"`, `<z/>`, "cvc-elt"},
	// The next two are decided where a value that is not true is read as false.
	{`xsi:nil="x"`, `5`, "cvc-elt"},
	{`xsi:nil="TRUE"`, `5`, "cvc-elt"},
	{`xsi:nil="false"`, ``, "cvc-type"},
	{`k="1" xsi:nil="true"`, ``, "cvc-type"},
	{`xsi:nil="true" xsi:type="xs:int"`, ``, "decline"},
}

// nilledRows are nilled's: a, b{2,3} with a required k and an optional d.
var nilledRows = []row{
	{`k="1"`, `<a>x</a><b>1</b><b>2</b>`, ""},
	{`k="1" xsi:nil="false" d="2000-01-01"`, `<a>x</a><b>1</b><b>2</b><b>3</b>`, ""},
	// The next two are undecided where the test of the particles, or of b's {min
	// occurs}, runs on a nilled element (cvc-complex-type clause 1).
	{`xsi:nil="true" k="1"`, ``, ""},
	{`k="1" d="2000-01-01" xsi:nil="1"`, `<!--c-->`, ""},
	// The next two are decided where a nilled element's attributes are left
	// unread (cvc-complex-type clauses 2 and 3).
	{`xsi:nil="true"`, ``, "cvc-complex-type"},
	{`xsi:nil="true" k="x"`, ``, "cvc-attribute"},
	{`xsi:nil="true" k="1" z="1"`, ``, "cvc-complex-type"},
	{`xsi:nil="true" k="1"`, ` `, "cvc-elt"},
	{`xsi:nil="true" k="1"`, `<a>x</a><b>1</b><b>2</b>`, "cvc-elt"},
	{`xsi:nil="false" k="1"`, ``, "cvc-complex-content"},
	{`xsi:nil="y" k="1"`, `<a>x</a><b>1</b><b>2</b>`, "cvc-elt"},
}

// contentRows are content's, of a choice of x and y emitted as its interface.
var contentRows = []row{
	{``, `<y>3</y>`, ""},
	{`xsi:nil="0"`, `<x/>`, ""},
	{`xsi:nil="true"`, ``, ""},
	{`xsi:nil="true"`, `<x/>`, "cvc-elt"},
	{``, ``, "cvc-complex-content"},
}

// listedRows, eitherRows, entityRows and qnameRows are those of the simple
// roots of a list, a union, xs:ENTITY and xs:QName.
var (
	listedRows = []row{
		{``, `1 2`, ""},
		{`xsi:nil="false"`, ``, ""},
		{`xsi:nil="true"`, ``, ""},
		{`xsi:nil="true"`, `1`, "cvc-elt"},
	}
	eitherRows = []row{
		{``, `1`, ""},
		{`xsi:nil="false"`, `true`, ""},
		{`xsi:nil="true"`, ``, ""},
		{`xsi:nil="true"`, `1`, "cvc-elt"},
	}
	entityRows = []row{
		{``, `pic`, ""},
		{`xsi:nil="true"`, ``, ""},
		{`xsi:nil="false"`, `other`, "cvc-type"},
	}
	qnameRows = []row{
		{``, `t:a`, ""},
		{`xsi:nil="true"`, ``, ""},
		{`xsi:nil="false"`, `u:a`, "cvc-type"},
	}
)

// everythingRows are everything's, all(a, b) of a nillable b.
var everythingRows = []row{
	{`k="v"`, `<b>1</b><a>x</a>`, ""},
	{``, `<b xsi:nil="true"/><a>x</a>`, ""},
	// Undecided where an all's end tests run on a nilled element.
	{`xsi:nil="true" k="v"`, ``, ""},
	{`xsi:nil="true"`, `<a>x</a><b>1</b>`, "cvc-elt"},
	{`xsi:nil="false"`, `<a>x</a>`, "cvc-complex-content"},
}

// emptyRows are empty's, whose attribute uses id and ref, of xs:ID and xs:IDREF, and
// whose lax wildcard's declared matches gid and gref join in cvc-id.
var emptyRows = []row{
	{`id="x" ref="x"`, ``, ""},
	{`xsi:nil="true" id="x" ref="x" o="1"`, ``, ""},
	{`xsi:nil="true" t:gid="x" t:gref="x" xsi:noNamespaceSchemaLocation="x.xsd"`, ``, ""},
	{`xsi:nil="true"`, ``, ""},
	// The next two are decided where a nilled document element's IDREF values, its
	// use's and its wildcard's match's in turn, are left untested.
	{`xsi:nil="true" id="x" ref="y"`, ``, "cvc-id"},
	{`xsi:nil="true" id="x" t:gref="y"`, ``, "cvc-id"},
	{`id="x" ref="y"`, ``, "cvc-id"},
	{`xsi:nil="true"`, ` `, "cvc-elt"},
	{`xsi:nil="x"`, ``, "cvc-elt"},
	{`xsi:nil="true" xsi:type="xs:anyType"`, ``, "cvc-elt"},
}

// heldRows are held's, (a, b?)+ of a nillable b.
var heldRows = []row{
	{``, `<a>x</a><b>1</b><a>y</a><b xsi:nil="true"/><a>z</a>`, ""},
	{`xsi:nil="true"`, ``, ""},
	{`xsi:nil="false"`, ``, "cvc-complex-content"},
	{`xsi:nil="true"`, `<a>x</a>`, "cvc-elt"},
}

// pickRows are pick's, a{1,2} | b of a nillable a.
var pickRows = []row{
	{`k="v"`, `<a xsi:nil="true"/>`, ""},
	{``, `<a>1</a><a xsi:nil="1"/>`, ""},
	{`xsi:nil="0"`, `<b>x</b>`, ""},
	{`xsi:nil="true" k="v"`, ``, ""},
	{`xsi:nil="true" k="v"`, `<b>x</b>`, "cvc-elt"},
	{``, `<a>1</a><a>2</a><a>3</a>`, "cvc-complex-content"},
	{``, `<b xsi:nil="false">x</b>`, "cvc-elt"},
}

// wrapRows are wrap's, a strict wildcard's one child: its match nillable and
// member, of xs:anyType itself, each a nillable declaration, held raw and never
// as a Nillable.
var wrapRows = []row{
	{``, `<nillable>5</nillable>`, ""},
	{``, `<member>y</member>`, ""},
	{`xsi:nil="true"`, ``, ""},
	{`xsi:nil="true"`, `<nillable>5</nillable>`, "cvc-elt"},
	{``, `<nillable>x</nillable>`, "cvc-type"},
	{``, ``, "cvc-complex-content"},
}

// fieldsRows are fields', whose particles each hold a Nillable but any, of
// xs:anyType itself.
var fieldsRows = []row{
	{``, `<req>1</req>`, ""},
	{``, `<req xsi:nil="true"/>`, ""},
	{``, `<req xsi:nil=" 1 "/><opt xsi:nil="false"/>`, ""},
	{``, `<req xsi:nil="false">2</req><opt xsi:nil="true"/>`, ""},
	{``, `<req>1</req><rep>1</rep><rep xsi:nil="true"/><rep xsi:nil="0">3</rep><rep xsi:nil="1"/>`, ""},
	{``, `<req>1</req><nillable>4</nillable><day>2000-01-01</day>`, ""},
	{``, `<req>1</req><nillable xsi:nil="true"/><day xsi:nil="true" xsi:schemaLocation="urn:x x"/>`, ""},
	{``, `<req>1</req><price cur="EUR"><v>1.5</v></price>`, ""},
	{``, `<req>1</req><price cur="EUR" xsi:nil="true"/>`, ""},
	{``, `<req>1</req><either>true</either><bare><y>1</y></bare><none/>`, ""},
	{``, `<req>1</req><either xsi:nil="true"/><bare xsi:nil="true"/><none xsi:nil="true"/>`, ""},
	{``, `<req>1</req><qname>t:q</qname><entity>pic</entity>`, ""},
	{``, `<req>1</req><qname xmlns:u="urn:u">u:q</qname><entity xsi:nil="true"/>`, ""},
	{``, `<req>1</req><qname xsi:nil="true"/><any z="1">t<q/></any>`, ""},
	{``, `<req xsi:nil="true"><![CDATA[]]></req>`, ""},
	{``, `<req xsi:nil="true">1</req>`, "cvc-elt"},
	{``, `<req xsi:nil="true"> </req>`, "cvc-elt"},
	{``, `<req>1</req><price cur="EUR" xsi:nil="true"><v>1</v></price>`, "cvc-elt"},
	{``, `<req>1</req><price xsi:nil="true"/>`, "cvc-complex-type"},
	{``, `<req xsi:nil="x">1</req>`, "cvc-elt"},
	{``, `<req xsi:nil="true" k="1"/>`, "cvc-type"},
	{``, `<req xsi:nil="true" xsi:type="xs:int"/>`, "decline"},
	{``, `<req xsi:nil="false"/>`, "cvc-type"},
	{``, `<req>1</req><none xsi:nil="false"> </none>`, "cvc-complex-type"},
	{``, `<req>1</req><entity>other</entity>`, "cvc-type"},
	{``, ``, "cvc-complex-content"},
	{`xsi:nil="false"`, `<req>1</req>`, "cvc-elt"},
}

// alternativeRows and slotRows are those of a choice's nillable alternatives, and
// of a nested one's.
var (
	alternativeRows = []row{
		{``, `<a xsi:nil="true"/>`, ""},
		{``, `<a>1</a>`, ""},
		{``, `<b xsi:nil="true" cur="EUR"/>`, ""},
		{``, `<b cur="EUR"><v>1</v></b>`, ""},
		{``, `<b xsi:nil="true"/>`, "cvc-complex-type"},
		{``, `<a xsi:nil="true"/><a xsi:nil="true"/>`, "cvc-complex-content"},
	}
	slotRows = []row{
		{``, `<z>1</z><a xsi:nil="true"/>`, ""},
		{``, `<z>1</z><a>2</a>`, ""},
		{``, `<z>1</z><b>x</b>`, ""},
		{``, `<z xsi:nil="false">1</z><b>x</b>`, "cvc-elt"},
	}
)

// sharedRows are shared's, whose n, nillable, and p, not, are of one type with an
// {attribute wildcard}.
var sharedRows = []row{
	{``, `<n xsi:nil="false" o="1"><v>1</v></n><p o="2"><v>2</v></p>`, ""},
	{``, `<n xsi:nil="true" o="1" xsi:schemaLocation="urn:x x"/><p/>`, ""},
	// Decided where the type's one decode function passes over xsi:nil for both.
	{``, `<p xsi:nil="false"><v>1</v></p>`, "cvc-elt"},
	{``, `<n xsi:nil="true"><v>1</v></n>`, "cvc-elt"},
	{``, `<n xsi:nil="x"/>`, "cvc-elt"},
}

// deepRows are deep's, nillable particles at both nested levels, one's type
// holding an element of xs:anyType and another's a wildcard alternative.
var deepRows = []row{
	{``, `<o xsi:nil="true"/>`, ""},
	{``, `<o><i xsi:nil="true"/></o><w xsi:nil="true"/>`, ""},
	{``, `<o><i><v xsi:nil="true"/></i></o><w><w>1</w></w>`, ""},
	{``, `<o xsi:nil="false"><i><v>1</v><raw a="1">t<z/></raw></i></o><w><nillable>5</nillable></w>`, ""},
	{``, `<o><i><v xsi:nil="true">1</v></i></o>`, "cvc-elt"},
	{``, `<o/>`, "cvc-complex-content"},
}

// The simple content rows: a nilled element of simple content has no value
// (cvc-complex-type clause 1), and its attributes are still assessed.
var (
	// amountRows are amount's, over xs:int, with a required cur and an optional id
	// and ref, of xs:ID and xs:IDREF.
	amountRows = []row{
		{`cur="EUR" id="x" ref="x"`, ` 5 `, ""},
		{`cur="EUR" xsi:nil="false"`, `5`, ""},
		// The next two are undecided where a nilled element's empty content is
		// mapped as xs:int's.
		{`cur="EUR" xsi:nil="true"`, ``, ""},
		{`xsi:nil=" 1 " id="x" ref="x" cur="EUR"`, `<!--c--><![CDATA[]]>`, ""},
		{`cur="EUR"`, ``, "cvc-complex-type"},
		{`cur="EUR" xsi:nil="0"`, ``, "cvc-complex-type"},
		{`cur="EUR" xsi:nil="true"`, `5`, "cvc-elt"},
		{`cur="EUR" xsi:nil="true"`, ` `, "cvc-elt"},
		{`cur="EUR" xsi:nil="x"`, `5`, "cvc-elt"},
		{`xsi:nil="true" cur="EUR" z="1"`, ``, "cvc-complex-type"},
		// The next two are decided where a nilled element's attributes are left
		// unread, the second where its IDREF alone is untested too.
		{`xsi:nil="true"`, ``, "cvc-complex-type"},
		{`xsi:nil="true" cur="EUR" id="x" ref="y"`, ``, "cvc-id"},
		{`cur="EUR" id="x" ref="y"`, `5`, "cvc-id"},
	}
	// textRows are text's, over xs:string, with no attribute use.
	textRows = []row{
		{``, ``, ""},
		{`xsi:nil="true"`, ``, ""},
		{`xsi:nil="false"`, ` x `, ""},
		{`xsi:nil="true"`, ` `, "cvc-elt"},
		{`xsi:nil="true" k="1"`, ``, "cvc-complex-type"},
	}
	// termRows are term's, over xs:QName, with an {attribute wildcard}.
	termRows = []row{
		{`o="1"`, `t:a`, ""},
		{`xsi:nil="false" t:gid="x"`, `t:a`, ""},
		{`xsi:nil="true" o="1" t:gid="x" t:gref="x"`, ``, ""},
		{`xsi:nil="false"`, `u:a`, "cvc-complex-type"},
		{`xsi:nil="true" t:gid="x" t:gref="y"`, ``, "cvc-id"},
	}
	// valuesRows are values', whose m, t, ent and in's m are nillable and of simple
	// content, and whose p, of t's type, is not nillable.
	valuesRows = []row{
		{``, `<m cur="EUR">5</m><m cur="EUR" xsi:nil="true"/><m cur="EUR" unit="2" xsi:nil="0">6</m><m cur="EUR" unit="3" xsi:nil="1"/>`, ""},
		{``, `<t o="1">t:a</t><p o="2">t:b</p>`, ""},
		{``, `<t o="1" xsi:nil="true"/><p xmlns:u="urn:u">u:b</p>`, ""},
		{``, `<t xmlns:u="urn:u" xsi:nil="false" o="1">u:a</t>`, ""},
		{``, `<ent>pic</ent><in><m cur="EUR" xsi:nil="true"/></in>`, ""},
		{``, `<ent xsi:nil="true"/><in><m cur="EUR">1</m></in>`, ""},
		{``, `<m cur="EUR"/>`, "cvc-complex-type"},
		{``, `<m xsi:nil="true"/>`, "cvc-complex-type"},
		{``, `<m xsi:nil="true" cur="EUR" unit="x"/>`, "cvc-attribute"},
		{``, `<m xsi:nil="true" cur="EUR">5</m>`, "cvc-elt"},
		{``, `<m xsi:nil="true" cur="EUR"> </m>`, "cvc-elt"},
		{``, `<m xsi:nil="x" cur="EUR">5</m>`, "cvc-elt"},
		{``, `<ent>other</ent>`, "cvc-complex-type"},
		// Decided where t's type has one decode function for t and p.
		{``, `<p xsi:nil="false">t:b</p>`, "cvc-elt"},
	}
)

// The identity rows: a nilled element is a node of a field
// (cvc-identity-constraint clause 3) with no value in a key-sequence.
var (
	// ucRows are uc's, c* under a unique over c.
	ucRows = []row{
		// Undecided where two nilled members are compared.
		{``, `<c xsi:nil="true"/><c xsi:nil="true"/>`, ""},
		// Undecided where a nilled member's value is the empty string.
		{``, `<c xsi:nil="true"/><c/>`, ""},
		{``, `<c>a</c><c>b</c>`, ""},
		{``, `<c>a</c><c xsi:nil="true"/><c>a</c>`, "cvc-identity-constraint"},
		{``, `<c/><c/>`, "cvc-identity-constraint"},
	}
	// unRows are un's, p* of (c?, d?, e?), c and d nillable, under a unique over
	// p's c|d|e, and un1Rows un1's, one p's own.
	unRows = []row{
		{``, `<p><c>1</c></p><p><d>2</d></p><p><e>3</e></p>`, ""},
		{``, `<p><c xsi:nil="true"/></p><p><d xsi:nil="true"/></p><p/>`, ""},
		// The next two are decided where a nilled node is not counted.
		{``, `<p><c xsi:nil="true"/><d>1</d></p>`, "cvc-identity-constraint"},
		{``, `<p><c xsi:nil="true"/><d xsi:nil="true"/></p>`, "cvc-identity-constraint"},
		{``, `<p><c>1</c><e>2</e></p>`, "cvc-identity-constraint"},
		{``, `<p><c>1</c></p><p><d>1</d></p>`, "cvc-identity-constraint"},
		{``, `<p><c>1</c></p><p><e>1</e></p>`, "cvc-identity-constraint"},
	}
	un1Rows = []row{
		{``, `<c xsi:nil="true"/>`, ""},
		{``, `<d>x</d>`, ""},
		{``, ``, ""},
		{``, `<c xsi:nil="true"/><d xsi:nil="true"/>`, "cvc-identity-constraint"},
		{``, `<c>1</c><d>x</d>`, "cvc-identity-constraint"},
	}
	// usRows are us's, p* under a unique over p's c, nillable, and e.
	usRows = []row{
		{``, `<p><c>1</c><e>1</e></p><p><c>1</c><e>2</e></p>`, ""},
		{``, `<p><c xsi:nil="true"/><e>1</e></p><p><c xsi:nil="true"/><e>1</e></p>`, ""},
		{``, `<p><c>1</c></p><p><c>1</c></p>`, ""},
		{``, `<p><c>1</c><e>1</e></p><p><c>1</c><e>1</e></p>`, "cvc-identity-constraint"},
	}
	// uaRows are ua's, nillable p* under a unique over p's optional @k and a key
	// over its required @r, a nilled p's attributes read off its Nilled arm.
	uaRows = []row{
		// The next two are undecided where a nilled p's @r is no node, the key's.
		{``, `<p k="1" r="1" xsi:nil="true"/><p k="2" r="2"><v>1</v></p>`, ""},
		{``, `<p r="1" xsi:nil="true"/><p r="2" xsi:nil="true"/>`, ""},
		{``, `<p k="1" r="1" xsi:nil="true"/><p k="1" r="2"><v>1</v></p>`, "cvc-identity-constraint"},
		{``, `<p r="1" xsi:nil="true"/><p r="1"><v>1</v></p>`, "cvc-identity-constraint"},
		{``, `<p r="1"><v>1</v></p><p r="1"><v>1</v></p>`, "cvc-identity-constraint"},
	}
	// ubRows are ub's, nillable p* under a unique over p's @k|@r.
	ubRows = []row{
		{``, `<p r="1" xsi:nil="true"/><p r="2"><v>1</v></p>`, ""},
		// The next two are decided where a nilled p's attributes are no nodes.
		{``, `<p k="1" r="2" xsi:nil="true"/>`, "cvc-identity-constraint"},
		{``, `<p r="1" xsi:nil="true"/><p r="1" xsi:nil="true"/>`, "cvc-identity-constraint"},
		{``, `<p k="1" r="2"><v>1</v></p>`, "cvc-identity-constraint"},
	}
	// utRows are ut's, nillable p* and q? under a unique selecting p/v|q/v.
	utRows = []row{
		{``, `<p r="1"><v>1</v></p><p r="1" xsi:nil="true"/><q r="1"><v>2</v></q>`, ""},
		{``, `<p r="1" xsi:nil="true"/><q r="1" xsi:nil="true"/>`, ""},
		{``, `<p r="1"><v>1</v></p><q r="1"><v>1</v></q>`, "cvc-identity-constraint"},
		{``, `<p r="1"><v>1</v></p><p r="2"><v>1</v></p>`, "cvc-identity-constraint"},
	}
	// ufRows are uf's, nillable p* under a unique over p's v and @r.
	ufRows = []row{
		{``, `<p r="1"><v>1</v></p><p r="2"><v>1</v></p><p r="1" xsi:nil="true"/><p r="1" xsi:nil="true"/>`, ""},
		{``, `<p r="1"><v>1</v></p><p r="1"><v>1</v></p>`, "cvc-identity-constraint"},
	}
	// krootRows and krootkRows are those of a nillable document element under a key
	// over itself by its child v, which a nilled one lacks (clause 4.2.1), and by
	// its @k, which one keeps.
	krootRows = []row{
		{``, `<v>1</v>`, ""},
		{`xsi:nil="true"`, ``, "cvc-identity-constraint"},
		{`xsi:nil="true" k="1"`, ``, "cvc-identity-constraint"},
	}
	krootkRows = []row{
		{`k="1"`, `<v>1</v>`, ""},
		{`k="1" xsi:nil="true"`, ``, ""},
		{``, `<v>1</v>`, "cvc-identity-constraint"},
		{`xsi:nil="true"`, ``, "cvc-identity-constraint"},
	}
	// urootRows are uroot's, a nillable (c, d?)+ of a nillable c under a unique over
	// c|d.
	urootRows = []row{
		{``, `<c>1</c><d>2</d><c xsi:nil="true"/><c xsi:nil="true"/>`, ""},
		{`xsi:nil="true"`, ``, ""},
		{``, `<c>1</c><c>1</c>`, "cvc-identity-constraint"},
		{``, `<c>1</c><d>1</d>`, "cvc-identity-constraint"},
	}
	// uemptyRows are uempty's, nillable, under a unique over itself by @a|@b.
	uemptyRows = []row{
		{`a="1"`, ``, ""},
		{`b="1" xsi:nil="true"`, ``, ""},
		{`xsi:nil="true"`, ``, ""},
		{`a="1" b="2"`, ``, "cvc-identity-constraint"},
		{`a="1" b="2" xsi:nil="true"`, ``, "cvc-identity-constraint"},
	}
	// krRows are kr's, nillable a* and b* under a unique over a and a keyref to it
	// over b: a nilled b refers to nothing, and a nilled a is referred to by none.
	krRows = []row{
		{``, `<a>1</a><b>1</b><b>1</b>`, ""},
		{``, `<b xsi:nil="true"/>`, ""},
		{``, `<a xsi:nil="true"/><a>1</a><b xsi:nil="true"/><b>1</b>`, ""},
		{``, `<a>1</a><b>2</b>`, "cvc-identity-constraint"},
		// Decided where a nilled a enters the node table as the empty string.
		{``, `<a xsi:nil="true"/><b/>`, "cvc-identity-constraint"},
	}
	// vuRows are vu's, nillable m* and r* of simple content under a unique over m,
	// a keyref to it over r and a unique over m's @unit.
	vuRows = []row{
		{``, `<m cur="a">1</m><m cur="a">2</m><r cur="a">1</r><r cur="b">1</r>`, ""},
		// Undecided where a nilled m has the zero value, a member of the set.
		{``, `<m cur="a" xsi:nil="true"/><m cur="a" xsi:nil="true"/><m cur="a">0</m>`, ""},
		{``, `<r cur="a" xsi:nil="true"/>`, ""},
		{``, `<m cur="a" unit="1" xsi:nil="true"/><m cur="a" unit="2">1</m>`, ""},
		{``, `<m cur="a">1</m><m cur="b">1</m>`, "cvc-identity-constraint"},
		{``, `<m cur="a" xsi:nil="true"/><r cur="a">0</r>`, "cvc-identity-constraint"},
		{``, `<m cur="a">1</m><r cur="a">2</r>`, "cvc-identity-constraint"},
		{``, `<m cur="a" unit="1" xsi:nil="true"/><m cur="a" unit="1">1</m>`, "cvc-identity-constraint"},
	}
	// vfRows are vf's, p* of optional nillable a and b of simple content under a
	// unique over p's a, and vcRows vc's, under one over p's a|b.
	vfRows = []row{
		{``, `<p><a cur="a">1</a></p><p><a cur="a">2</a></p><p/><p/>`, ""},
		{``, `<p><a cur="a" xsi:nil="true"/></p><p><a cur="a" xsi:nil="true"/></p><p><a cur="a">0</a></p>`, ""},
		{``, `<p><a cur="a">1</a></p><p><a cur="b">1</a></p>`, "cvc-identity-constraint"},
	}
	vcRows = []row{
		{``, `<p><a cur="a">1</a></p><p><b cur="a">2</b></p><p><b cur="a" xsi:nil="true"/></p>`, ""},
		{``, `<p><a cur="a" xsi:nil="true"/></p><p><b cur="a">0</b></p>`, ""},
		{``, `<p><a cur="a">1</a></p><p><b cur="a">1</b></p>`, "cvc-identity-constraint"},
		// The next two are decided where a nilled node is not counted.
		{``, `<p><a cur="a" xsi:nil="true"/><b cur="a">1</b></p>`, "cvc-identity-constraint"},
		{``, `<p><a cur="a" xsi:nil="true"/><b cur="a" xsi:nil="true"/></p>`, "cvc-identity-constraint"},
	}
	// vrootRows are vroot's, a nillable document element of simple content under a
	// unique over itself and a keyref to it over its @unit.
	vrootRows = []row{
		{`cur="a" unit="5"`, `5`, ""},
		{`cur="a"`, `5`, ""},
		{`cur="a" xsi:nil="true"`, ``, ""},
		{`cur="a" unit="6"`, `5`, "cvc-identity-constraint"},
		// Decided where a nilled document element's value is the zero one.
		{`cur="a" unit="0" xsi:nil="true"`, ``, "cvc-identity-constraint"},
	}
)

// The flattened rows: a content "# Particles" flattens holds a branch value per
// child, a nillable one's holding its Nillable, and a nilled element of one is
// nilled whatever its content's occurrences.
var (
	// runsRows are runs', (a{1,2}, p?){2,2} of a nillable a and p, with uses id and
	// ref, of xs:ID and xs:IDREF, and an {attribute wildcard}.
	runsRows = []row{
		{`id="x" ref="x"`, `<a>1</a><a xsi:nil="true"/>`, ""},
		{``, `<a xsi:nil="1"/><p cur="EUR" xsi:nil="true"/><a>1</a><a xsi:nil="false">2</a><p cur="EUR"><v>1</v></p>`, ""},
		// The next two are undecided where the test of the occurrences runs on a
		// nilled element (cvc-complex-type clause 1).
		{`xsi:nil="true"`, ``, ""},
		{`xsi:nil="true" id="x" ref="x" o="1" t:gid="y" t:gref="y"`, `<!--c-->`, ""},
		{``, ``, "cvc-complex-content"},
		{`xsi:nil="false"`, `<a xsi:nil="true"/>`, "cvc-complex-content"},
		{`xsi:nil="true"`, `<a>1</a><a>2</a>`, "cvc-elt"},
		{`xsi:nil="true"`, ` `, "cvc-elt"},
		{`xsi:nil="x"`, `<a>1</a><a>2</a>`, "cvc-elt"},
		{``, `<a>1</a><a xsi:nil="true">2</a>`, "cvc-elt"},
		{``, `<a>1</a><p xsi:nil="true"/><a>2</a>`, "cvc-complex-type"},
		// The next two are decided where a nilled document element's IDREF values
		// are left untested.
		{`xsi:nil="true" id="x" ref="y"`, ``, "cvc-id"},
		{`xsi:nil="true" id="x" t:gref="y"`, ``, "cvc-id"},
		{`id="x" ref="y"`, `<a>1</a><a>2</a>`, "cvc-id"},
	}
	// burstsRows are bursts', (a{2,3} | m{2,3}){1,2} of a nillable a and m, m of
	// simple content, with a required k.
	burstsRows = []row{
		{`k="1"`, `<a xsi:nil="true"/><a/><m cur="EUR">1</m><m cur="EUR" xsi:nil="true"/>`, ""},
		{`k="1" xsi:nil="0"`, `<m cur="EUR" xsi:nil="1"/><m cur="EUR" xsi:nil="1"/>`, ""},
		{`k="1" xsi:nil="true"`, ``, ""},
		{`k="1"`, ``, "cvc-complex-content"},
		{`k="1"`, `<a xsi:nil="true"/>`, "cvc-complex-content"},
		{`k="1" xsi:nil="true"`, `<a/><a/>`, "cvc-elt"},
		// Decided where a nilled element's attributes are left unread.
		{`xsi:nil="true"`, ``, "cvc-complex-type"},
	}
	// streamRows are stream's, not nillable, (a*, p?)+ of a nillable a and p.
	streamRows = []row{
		{``, ``, ""},
		{`o="1"`, `<p cur="EUR" xsi:nil="true"/><a xsi:nil="true"/><a>1</a>`, ""},
		{``, `<a xsi:nil="true"> </a>`, "cvc-elt"},
		{`xsi:nil="false"`, `<a>1</a>`, "cvc-elt"},
	}
	// heapRows are heap's, not nillable, (a{1,2} | b{1,2}){2,2} of a nillable a.
	heapRows = []row{
		{``, `<a xsi:nil="true"/><b>1</b>`, ""},
		{``, `<a>1</a><a xsi:nil="true"/>`, ""},
		{``, `<a xsi:nil="true"/>`, "cvc-complex-content"},
		{``, `<b xsi:nil="false">1</b><a>1</a>`, "cvc-elt"},
		{`xsi:nil="true"`, ``, "cvc-elt"},
	}
	// flatsRows are flats', whose s, h and in's h are nillable and of stream's and
	// heap's types, and whose t, of s's type, is not nillable.
	flatsRows = []row{
		{``, `<s xsi:nil="true" o="1"/><t o="2"><a xsi:nil="true"/></t><h xsi:nil="true"/>`, ""},
		{``, `<s xsi:nil="false" o="1"><a>1</a><p cur="EUR" xsi:nil="true"/></s><h><b>1</b><a xsi:nil="1"/></h>`, ""},
		{``, `<in><h xsi:nil="true"/></in>`, ""},
		{``, `<in><h><a xsi:nil="true"/><a xsi:nil="true"/></h></in>`, ""},
		{``, `<h/>`, "cvc-complex-content"},
		{``, `<h><a xsi:nil="true"/></h>`, "cvc-complex-content"},
		{``, `<h xsi:nil="true"><a>1</a><a>1</a></h>`, "cvc-elt"},
		// Decided where the type of s and t has one decode function.
		{``, `<t xsi:nil="false"><a>1</a></t>`, "cvc-elt"},
	}
)

// headRows and memberRows are head's and member's, document elements of
// xs:anyType itself, the second nillable: its entry returns a Member and no
// Nillable, since a Member's own Attributes hold an xsi:nil.
var (
	headRows = []row{
		{``, `x<member/>`, ""},
	}
	memberRows = []row{
		{``, ``, ""},
		{`k="1"`, `t<z/>u`, ""},
		{`xsi:nil="true"`, `x`, "cvc-elt"},
	}
)

// sumRows are sum's, a head and its nillable member, both of xs:anyType itself.
var sumRows = []row{
	{``, `<head>x</head><member>y</member>`, ""},
}

// undecidedValid are the documents of rows whose codec outcome is "" that an entry
// leaves undecided, as package codegen's doc states: xsi:nil on an element of
// xs:anyType itself, a particle's or a wildcard's child, and on a wildcard's
// match.
var undecidedValid = map[string][]row{
	"fields": {{``, `<req>1</req><any xsi:nil="true"/>`, ""}, {``, `<req>1</req><any xsi:nil="false"/>`, ""}},
	"wrap":   {{``, `<nillable xsi:nil="true"/>`, ""}, {``, `<nillable xsi:nil="false">5</nillable>`, ""}, {``, `<member xsi:nil="true"/>`, ""}},
	"head":   {{``, `<member xsi:nil="true"/>`, ""}},
	"member": {{`xsi:nil="true"`, ``, ""}, {`xsi:nil="false"`, ``, ""}},
	"sum":    {{``, `<member xsi:nil="true"/>`, ""}, {``, `<member xsi:nil="false"/>`, ""}},
	"deep":   {{``, `<o xsi:nil="true"/><w><nillable xsi:nil="true"/></w>`, ""}},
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

// checkEntry fails unless decode, an entry returning a T, keeps on doc both
// arms of the entry contract package codegen's doc states under "The Emitter
// seam", codec.Decode called with options, and reports whether decode decided
// doc.
func checkEntry[T any](t testing.TB, schema *xsd.Schema, decode func([]byte) (T, error), options []codec.Option, doc []byte) bool {
	t.Helper()
	got, err := decode(doc)
	if err != nil {
		var zero T
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
			t.Errorf("%q: the entry answers (%+v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[T](schema, strict.New(), doc, options...)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: the entry decides %#v, codec.Decode gives (%#v, %v)", doc, got, want, cerr)
	}
	return true
}

// entry is one declaration's entry under test: the local name of its document
// element, its rows, and check, which runs checkEntry on doc and names
// codec.Decode's outcome on it.
type entry struct {
	local string
	rows  []row
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, which returns a T, codec.Decode called with
// options.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []row, options ...codec.Option) entry {
	return entry{local, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// arms are the codec.WithBranches of the instantiation of Nillable2 over T and A.
func arms[T, A any]() codec.Option {
	return codec.WithBranches[Nillable2[T, A]](Nilled[T, A]{}, Content[T, A]{})
}

// ints, strs and keys are the arms of the instantiations several entries hold.
var (
	ints   = arms[int32, struct{}]()
	strs   = arms[string, struct{}]()
	keys   = arms[Keyed, KeyedAttributes]()
	moneys = arms[Money, MoneyAttributes]()
)

// looses and heaps are the options of the sealed interfaces the flattened
// contents of the types loose and heaped hold.
var (
	looses = codec.WithBranches[LooseSequence](LooseSequenceA{}, LooseSequenceP{})
	heaps  = codec.WithBranches[HeapedChoice](HeapedChoiceA{}, HeapedChoiceB{})
)

// entries are the entries, in nillables.xsd's order.
var entries = []entry{
	entryOf("nillable", DecodeNillable, nillableRows, arms[Nillable, struct{}]()),
	entryOf("nilled", DecodeNilled2, nilledRows, arms[Nilled2, Nilled2Attributes]()),
	entryOf("content", DecodeContent2, contentRows, arms[Content2, struct{}](), codec.WithBranches[Content2](Content2X{}, Content2Y{})),
	entryOf("listed", DecodeListed, listedRows, arms[Listed, struct{}]()),
	entryOf("either", DecodeEither, eitherRows, arms[Either, struct{}](), codec.WithBranches[Either](EitherUnionInt(0), EitherUnionBoolean(false))),
	entryOf("entity", DecodeEntity, entityRows, arms[Entity, struct{}]()),
	entryOf("qname", DecodeQname, qnameRows, arms[Qname, struct{}]()),
	entryOf("everything", DecodeEverything, everythingRows, arms[Everything, EverythingAttributes](), ints),
	entryOf("empty", DecodeEmpty, emptyRows, arms[Empty, EmptyAttributes]()),
	entryOf("held", DecodeHeld, heldRows, arms[Held, struct{}](), ints),
	entryOf("pick", DecodePick, pickRows, arms[Pick, PickAttributes](), ints, codec.WithBranches[PickChoice](PickChoiceA{}, PickChoiceB{})),
	entryOf("wrap", DecodeWrap, wrapRows, arms[Wrap, struct{}]()),
	entryOf("fields", DecodeFields, fieldsRows, ints, strs, arms[Nillable, struct{}](), arms[Date, struct{}](), arms[Priced, PricedAttributes](),
		arms[FieldsEitherUnion, struct{}](), codec.WithBranches[FieldsEitherUnion](FieldsEitherUnionInt(0), FieldsEitherUnionBoolean(false)),
		arms[Bare, struct{}](), codec.WithBranches[Bare](BareX{}, BareY{}), arms[None, struct{}](), arms[QName, struct{}]()),
	entryOf("alternative", DecodeAlternative, alternativeRows, ints, arms[Priced, PricedAttributes](), codec.WithBranches[Alternative](AlternativeA{}, AlternativeB{})),
	entryOf("slot", DecodeSlot, slotRows, ints, codec.WithBranches[SlotChoice](SlotChoiceA{}, SlotChoiceB{})),
	entryOf("shared", DecodeShared, sharedRows, arms[Open, OpenAttributes]()),
	entryOf("deep", DecodeDeep, deepRows, ints, arms[Outer, struct{}](), arms[Inner, struct{}](), arms[Wild, struct{}](), codec.WithBranches[Wild](WildW{}, WildAny{})),
	entryOf("uc", DecodeUc, ucRows, strs),
	entryOf("un", DecodeUn, unRows, ints),
	entryOf("us", DecodeUs, usRows, ints),
	entryOf("un1", DecodeUn1, un1Rows, ints, strs),
	entryOf("ua", DecodeUa, uaRows, keys),
	entryOf("ub", DecodeUb, ubRows, keys),
	entryOf("ut", DecodeUt, utRows, keys),
	entryOf("uf", DecodeUf, ufRows, keys),
	entryOf("kroot", DecodeKroot, krootRows, arms[Kroot, KrootAttributes]()),
	entryOf("krootk", DecodeKrootk, krootkRows, arms[Krootk, KrootkAttributes]()),
	entryOf("uroot", DecodeUroot, urootRows, arms[Uroot, struct{}](), ints),
	entryOf("uempty", DecodeUempty, uemptyRows, arms[Uempty, UemptyAttributes]()),
	entryOf("kr", DecodeKr, krRows, strs),
	entryOf("amount", DecodeAmount, amountRows, arms[Amount, AmountAttributes]()),
	entryOf("text", DecodeText, textRows, arms[Text, struct{}]()),
	entryOf("term", DecodeTerm, termRows, arms[Term, TermAttributes]()),
	entryOf("values", DecodeValues, valuesRows, moneys, arms[Tagged, TaggedAttributes](), arms[Ent, struct{}]()),
	entryOf("vu", DecodeVu, vuRows, moneys),
	entryOf("vf", DecodeVf, vfRows, moneys),
	entryOf("vc", DecodeVc, vcRows, moneys),
	entryOf("vroot", DecodeVroot, vrootRows, arms[Vroot, VrootAttributes]()),
	entryOf("runs", DecodeRuns, runsRows, arms[Runs, RunsAttributes](), ints, arms[Priced, PricedAttributes](), codec.WithBranches[RunsSequence](RunsSequenceA{}, RunsSequenceP{})),
	entryOf("bursts", DecodeBursts, burstsRows, arms[Bursts, BurstsAttributes](), strs, moneys, codec.WithBranches[BurstsChoice](BurstsChoiceA{}, BurstsChoiceM{})),
	entryOf("stream", DecodeStream, streamRows, ints, arms[Priced, PricedAttributes](), looses),
	entryOf("heap", DecodeHeap, heapRows, ints, heaps),
	entryOf("flats", DecodeFlats, flatsRows, ints, arms[Priced, PricedAttributes](), arms[Loose, LooseAttributes](), arms[Heaped, struct{}](), looses, heaps),
	entryOf[Head]("head", DecodeHead, headRows),
	entryOf[Member]("member", DecodeMember, memberRows),
	entryOf("sum", DecodeSum, sumRows, codec.WithBranches[HeadSubstitutionGroup](HeadSubstitutionGroupHead{}, HeadSubstitutionGroupMember{})),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows, no document repeated among them: each row's codec outcome is
// codec.Decode's, each document codec.Decode decodes is decided to its value, but
// for those of undecidedValid, which no entry decides, and every other one is
// undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		t.Run(e.local, func(t *testing.T) {
			skipped := undecidedValid[e.local]
			var docs []string
			for i, r := range slices.Concat(e.rows, skipped) {
				doc := document(e.local, r)
				docs = append(docs, string(doc))
				decided, outcome := e.check(t, schema, doc)
				if outcome != r.codec {
					t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, r.codec)
				}
				if want := r.codec == "" && i < len(e.rows); decided != want {
					t.Errorf("%q: the entry decides it: %t, want %t", doc, decided, want)
				}
			}
			slices.Sort(docs)
			if distinct := len(slices.Compact(docs)); distinct != len(e.rows)+len(skipped) {
				t.Errorf("%d distinct documents among %d rows", distinct, len(e.rows)+len(skipped))
			}
		})
	}
}

// TestDecodeEpilogue pins that an entry reads what follows a nilled document
// element, of simple and of complex type: a comment there is decided and an
// element there, no well-formed document, is not.
func TestDecodeEpilogue(t *testing.T) {
	schema := parseSchema(t)
	for _, local := range []string{"nillable", "wrap", "uempty", "text", "runs"} {
		e := entries[slices.IndexFunc(entries, func(e entry) bool { return e.local == local })]
		doc := string(document(local, row{attrs: `xsi:nil="true"`}))
		if decided, _ := e.check(t, schema, []byte(doc+"<!--c-->\n")); !decided {
			t.Errorf("%s: a nilled document element before a comment is undecided", local)
		}
		if decided, _ := e.check(t, schema, []byte(doc+"<z/>")); decided {
			t.Errorf("%s: a nilled document element before a second element is decided", local)
		}
	}
}

// TestDecodeEveryNil runs every entry on each of its rows with each start tag in
// turn given no xsi:nil and then each of true, false and x as its one, so that no
// entry decides a document codec.Decode does not decode to the same value
// (checkEntry), whichever elements carry xsi:nil.
func TestDecodeEveryNil(t *testing.T) {
	schema := parseSchema(t)
	var docs, decided int
	for _, e := range entries {
		for _, r := range slices.Concat(e.rows, undecidedValid[e.local]) {
			doc := string(document(e.local, r))
			head, body := strings.Index(doc, "]>")+2, 0
			for at := head; ; at = body {
				open := strings.IndexByte(doc[at:], '<')
				if open < 0 {
					break
				}
				start := at + open
				body = start + 1
				if c := doc[start+1]; c == '/' || c == '!' || c == '?' {
					continue
				}
				end := start + strings.IndexByte(doc[start:], '>')
				tag := doc[start:end]
				for _, value := range []string{"true", "false", "x", ""} {
					spec := ""
					if value != "" {
						spec = ` xsi:nil="` + value + `"`
					}
					bare := tag
					if i := strings.Index(tag, "xsi:nil="); i >= 0 {
						stop := strings.IndexByte(tag[i+9:], '"')
						bare = tag[:i] + tag[i+9+stop+1:]
					}
					name := strings.TrimRight(strings.FieldsFunc(bare, func(r rune) bool { return r == ' ' })[0], "/")
					varied := doc[:start] + name + spec + " " + strings.TrimPrefix(bare, name) + doc[end:]
					docs++
					if is, _ := e.check(t, schema, []byte(varied)); is {
						decided++
					}
				}
			}
		}
	}
	t.Logf("%d of %d documents decided", decided, docs)
	if decided == 0 || decided == docs {
		t.Errorf("%d of %d documents decided, want some and not all", decided, docs)
	}
}

// TestDecodeFlattenedWords holds each flattened content's entry to codec.Decode
// over every word of up to longest of its letters, each a child nilled, not
// nilled or of a declaration that is not nillable, N in it the child's position:
// each document codec.Decode decodes is decided to its value and every other one
// undecided. The longest words reach one child past the most the content admits
// where that is bounded.
func TestDecodeFlattenedWords(t *testing.T) {
	schema := parseSchema(t)
	const a, nilled, p, nilledP = `<a>N</a>`, `<a xsi:nil="true"/>`, `<p cur="N"><v>N</v></p>`, `<p cur="N" xsi:nil="true"/>`
	for _, w := range []struct {
		local, attrs, wrap string
		letters            []string
		longest            int
	}{
		{"runs", ``, "N", []string{a, nilled, nilledP}, 7},
		{"runs", `xsi:nil="true"`, "N", []string{a, nilled}, 2},
		{"bursts", `k="1"`, "N", []string{a, nilled, `<m cur="N" xsi:nil="true"/>`}, 7},
		{"stream", ``, "N", []string{a, nilled, p, nilledP, `<z/>`}, 4},
		{"heap", ``, "N", []string{a, nilled, `<b>N</b>`}, 5},
		{"flats", ``, `<s xsi:nil="false">N</s>`, []string{a, nilled, nilledP, `<z/>`}, 4},
		{"flats", ``, `<h>N</h>`, []string{a, nilled, `<b>N</b>`}, 5},
		{"flats", ``, `<in><h>N</h></in>`, []string{a, nilled, `<b>N</b>`}, 5},
	} {
		e := entries[slices.IndexFunc(entries, func(e entry) bool { return e.local == w.local })]
		var decided, undecided int
		contents := []string{""}
		for position := 0; ; position++ {
			for _, content := range contents {
				doc := document(w.local, row{attrs: w.attrs, content: strings.Replace(w.wrap, "N", content, 1)})
				isDecided, outcome := e.check(t, schema, doc)
				if isDecided != (outcome == "") {
					t.Errorf("%q: decided is %t, codec.Decode's outcome %q", doc, isDecided, outcome)
				}
				if isDecided {
					decided++
					continue
				}
				undecided++
			}
			if position == w.longest {
				break
			}
			longer := make([]string, 0, len(contents)*len(w.letters))
			for _, content := range contents {
				for _, letter := range w.letters {
					longer = append(longer, content+strings.ReplaceAll(letter, "N", strconv.Itoa(position)))
				}
			}
			contents = longer
		}
		if decided == 0 || undecided == 0 {
			t.Errorf("%s under %s: %d words decided and %d undecided, want some of each", w.local, w.wrap, decided, undecided)
		}
		t.Logf("%s under %s: %d words decided and %d undecided", w.local, w.wrap, decided, undecided)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which
// checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, r := range slices.Concat(e.rows, undecidedValid[e.local]) {
			f.Add(document(e.local, r))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
