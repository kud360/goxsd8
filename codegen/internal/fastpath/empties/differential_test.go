package empties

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

// parseSchema parses this package's empties.xsd, which imports imported.xsd,
// on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("empties.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// xsiBindings binds the prefixes xsi and xs, for the rows' start tags.
const xsiBindings = ` xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema"`

// The start tags the rows open, each binding the default namespace to
// urn:empties.
const (
	noneTag  = `<none xmlns="urn:empties"`
	attrsTag = `<attrs xmlns="urn:empties"`
	refTag   = `<ref xmlns="urn:empties"`
	skipTag  = `<skipped xmlns="urn:empties"`
	otherTag = `<other xmlns="urn:empties"`
	listTag  = `<listed xmlns="urn:empties"`
	notqTag  = `<notq xmlns="urn:empties"`
	defTag   = `<defined xmlns="urn:empties"`
	strTag   = `<strict xmlns="urn:empties"`
	laxTag   = `<lax xmlns="urn:empties"`
	sotTag   = `<strictOther xmlns="urn:empties"`
	ltTag    = `<laxTarget xmlns="urn:empties"`
	srefTag  = `<strictRef xmlns="urn:empties"`
	lrefTag  = `<laxRef xmlns="urn:empties"`
	datedTag = `<dated xmlns="urn:empties"`
)

// The prefix bindings the wildcard rows' attributes are qualified by: e for
// urn:empties, the target namespace, i for urn:i, which imported.xsd
// declares x and id in, and a, b and c for three others.
const (
	eBinding = ` xmlns:e="urn:empties"`
	iBinding = ` xmlns:i="urn:i"`
	aBinding = ` xmlns:a="urn:goxsd8:other"`
	bBinding = ` xmlns:b="urn:b"`
	cBinding = ` xmlns:c="urn:c"`
)

// entityDTD declares the notation n and the unparsed entity a, for refRows'
// and matchRows' xs:ENTITY rows.
const entityDTD = `<!DOCTYPE ref [<!NOTATION n SYSTEM "n"><!ENTITY a SYSTEM "a.bin" NDATA n>]>`

// documentRow is one document TestDecode compares an entry and codec.Decode
// on, and codec.Decode's outcome on it, as codecOutcome names it.
type documentRow struct {
	doc, codec string
}

// noneRows are none's documents, whose type has empty content and no
// attribute use: the valid ones (codec ""), then the invalid ones, each
// holding codec's first violation rule. Each guard row's comment names the
// misreading of DecodeNone it fails under (#4456).
var noneRows = []documentRow{
	{noneTag + `/>`, ""},
	{noneTag + `></none>`, ""},
	{noneTag + `><!-- c --><?pi x?></none>`, ""},
	// An empty CDATA section, which the Reader reports as character data of
	// length zero and which is no character information item: undeciding
	// every character data inside the document element leaves it undecided.
	{noneTag + `><![CDATA[]]></none>`, ""},
	{noneTag + xsiBindings + ` xsi:schemaLocation="urn:empties empties.xsd"/>`, ""},
	// Character data (cvc-complex-type clause 1.1): dropping the character
	// data test decides these two and the four white-space rows after them.
	{noneTag + `>x</none>`, "cvc-complex-type"},
	{noneTag + `><![CDATA[x]]></none>`, "cvc-complex-type"},
	// White space alone, which clause 1.1 rejects as any character data:
	// testing it as an element-only type's S, by whiteSpaceOnly, decides
	// these four.
	{noneTag + `> </none>`, "cvc-complex-type"},
	{noneTag + ">\n\t\r\n</none>", "cvc-complex-type"},
	{noneTag + `>&#x20;</none>`, "cvc-complex-type"},
	{noneTag + `><![CDATA[ ]]></none>`, "cvc-complex-type"},
	// A child (clause 1.1): one of none's own name passes admitted, so
	// dropping the depth test of the start tag decides it.
	{noneTag + `><none/></none>`, "cvc-complex-type"},
	{noneTag + `><a/></none>`, "cvc-complex-type"},
	// An undeclared attribute (clause 2.2.1), and xsi:nil, which none's
	// declaration does not allow (cvc-elt clause 3.1).
	{noneTag + ` k="x"/>`, "cvc-complex-type"},
	{noneTag + xsiBindings + ` xsi:nil="true"/>`, "cvc-elt"},
	{`<none/>`, "cvc-assess-elt"},
	{noneTag + `>`, "xml-wf"},
}

// noneValid and noneInvalid are noneRows' valid and invalid documents.
const noneValid, noneInvalid = 5, 12

// attrsRows are attrs's documents, whose type has empty content, a required
// use r of xs:int and an optional use k of xs:string.
var attrsRows = []documentRow{
	{attrsTag + ` r="1"/>`, ""},
	{attrsTag + ` r="1" k="x"></attrs>`, ""},
	{attrsTag + " k=\" x \" r=\" -2\t\"/>", ""},
	// r absent (cvc-complex-type clause 3): reading r as optional, with no
	// presence test, decides it.
	{attrsTag + ` k="x"/>`, "cvc-complex-type"},
	{attrsTag + ` r="x"/>`, "cvc-attribute"},
	{attrsTag + ` r="1" m="z"/>`, "cvc-complex-type"},
	// White space and a child beside valid attributes (clause 1.1).
	{attrsTag + ` r="1"> </attrs>`, "cvc-complex-type"},
	{attrsTag + ` r="1"><a/></attrs>`, "cvc-complex-type"},
}

// attrsValid and attrsInvalid are attrsRows' valid and invalid documents.
const attrsValid, attrsInvalid = 3, 5

// refRows are ref's documents, whose type has empty content and optional
// uses id of xs:ID, to of xs:IDREF and file of xs:ENTITY.
var refRows = []documentRow{
	{refTag + `/>`, ""},
	{refTag + ` id="a" to="a"/>`, ""},
	{entityDTD + refTag + ` file="a"/>`, ""},
	// An IDREF no ID matches (cvc-id clause 1): useStore recording no xs:IDREF
	// decides it.
	{refTag + ` id="a" to="b"/>`, "cvc-id"},
	// A name the DTD declares no unparsed entity for (cvc-simple-type clause
	// 3, under cvc-attribute): dropping identityTest's entity test decides it.
	{entityDTD + refTag + ` file="b"/>`, "cvc-attribute"},
}

// refValid and refInvalid are refRows' valid and invalid documents.
const refValid, refInvalid = 3, 2

// skippedRows are skipped's documents, whose type has empty content, an
// optional use u of xs:int and an {attribute wildcard} of {namespace
// constraint} any, notQName u and {process contents} skip, whose field
// codec.Decode fills with each attribute it holds, in document order, nil
// where it holds none. The use claims u ahead of the wildcard (clause 2.1),
// so the notQName refuses no attribute, and attributeWildcardOf lists no
// refused name for it.
var skippedRows = []documentRow{
	// No attribute: initialising the field to an empty slice fails this row,
	// which codec.Decode leaves nil.
	{skipTag + `/>`, ""},
	{skipTag + ` x="1"/>`, ""},
	// Two attributes: appending in reverse document order fails this row.
	{skipTag + ` y="2"` + cBinding + ` c:z=" 3 "/>`, ""},
	// The guard row: u, beside a wildcard match, is attributed to the use
	// (cvc-complex-type clause 2.1), so its field holds 4 and the slice x
	// alone; dropping the uses' cases where a wildcard is rendered fails it.
	{skipTag + ` u="4" x="1"/>`, ""},
	// e:g, which a top-level declaration of xs:int names, held raw by a skip
	// wildcard that never assesses it: refusing every listed name under skip
	// fails it.
	{skipTag + eBinding + ` e:g="x"/>`, ""},
	// xsi:schemaLocation passed over, xsi:other held: dropping the
	// schemaLocation case fails it.
	{skipTag + xsiBindings + ` xsi:schemaLocation="urn:empties empties.xsd" xsi:other="o"/>`, ""},
	// u's value breaks xs:int (cvc-attribute): the use's case decides it
	// first, so its function refusing leaves it undecided.
	{skipTag + ` u="x"/>`, "cvc-attribute"},
	// xsi:type and xsi:nil, which cvc-complex-type clause 2 sets apart from
	// the wildcard: deleting their case holds each in the slice.
	{skipTag + xsiBindings + ` xsi:type="xs:anyType"/>`, "cvc-elt"},
	{skipTag + xsiBindings + ` xsi:nil="false"/>`, "cvc-elt"},
	// A document element of an expanded name no declaration has
	// (cvc-assess-elt): dropping the start tag's namespace name test decides
	// the first, its local name test the second.
	{`<skipped/>`, "cvc-assess-elt"},
	{`<skip xmlns="urn:empties"/>`, "cvc-assess-elt"},
}

// skippedValid and skippedInvalid are skippedRows' valid and invalid
// documents.
const skippedValid, skippedInvalid = 6, 5

// otherRows are other's documents, whose {attribute wildcard} is ##other, so
// {variety} not over ·absent· and urn:empties: an unqualified or
// urn:empties attribute is outside it (cvc-complex-type clause 2.2.2), a
// third namespace's in it. Inverting the namespace test's default answer
// fails the valid row; dropping either exception fails its invalid row.
var otherRows = []documentRow{
	{otherTag + cBinding + ` c:x="1"/>`, ""},
	{otherTag + ` x="1"/>`, "cvc-complex-type"},
	{otherTag + eBinding + ` e:x="1"/>`, "cvc-complex-type"},
}

// otherValid and otherInvalid are otherRows' valid and invalid documents.
const otherValid, otherInvalid = 1, 2

// listedRows are listed's documents, whose {attribute wildcard} is the list
// urn:goxsd8:other urn:b, so {variety} enumeration: a member's attribute is
// in it, a non-member's and an unqualified one outside it. Dropping either
// member from the namespace test fails that member's row. urn:goxsd8:other
// is the first namespace attributeWildcardOf tries as one in neither
// {namespaces} nor ·absent·: taking it without the membership test answers
// the enumeration's default as a member's, true, and decides the c row.
var listedRows = []documentRow{
	{listTag + aBinding + ` a:x="1"/>`, ""},
	{listTag + bBinding + ` b:x="1"/>`, ""},
	{listTag + cBinding + ` c:x="1"/>`, "cvc-complex-type"},
	{listTag + ` x="1"/>`, "cvc-complex-type"},
}

// listedValid and listedInvalid are listedRows' valid and invalid documents.
const listedValid, listedInvalid = 2, 2

// notqRows are notq's documents, whose {attribute wildcard} is any with
// notQName w e:g: w and e:g are in {disallowed names} (cvc-wildcard-name
// clause 2), v is not. Leaving DisallowedNames out of the refused names
// fails the w row; e:g, which a top-level declaration names too, is refused
// once whichever list names it.
var notqRows = []documentRow{
	{notqTag + ` v="1"/>`, ""},
	{notqTag + ` w="1"/>`, "cvc-complex-type"},
	{notqTag + eBinding + ` e:g="1"/>`, "cvc-complex-type"},
}

// notqValid and notqInvalid are notqRows' valid and invalid documents.
const notqValid, notqInvalid = 1, 2

// definedRows are defined's documents, whose {attribute wildcard} is any
// with notQName ##defined: e:g, which a top-level declaration names, is
// outside it (cvc-wildcard clause 2.2), v is not. Leaving
// Schema.Attributes() out of the refused names fails the e:g row.
var definedRows = []documentRow{
	{defTag + ` v="1"/>`, ""},
	{defTag + eBinding + ` e:g="1"/>`, "cvc-complex-type"},
}

// definedValid and definedInvalid are definedRows' valid and invalid
// documents.
const definedValid, definedInvalid = 1, 1

// The mutations of codegen's attributeWildcardOf, attributeMatchOf,
// fixedChain, withEnumeration, wildcardCases and useStore the guard rows below
// name, each by its word: "held" holds a match's mapped value, what its
// function returns, in place of the raw value; "refused" refuses every declared
// match; "unchecked" drops a match's value check, holding it unchecked; "base"
// checks it against its type's nearest builtin ancestor in place of its own
// type; "local" admits only the declarations of the schema's target namespace;
// "ungated" drops AllowsAttributeWildcardName's answer; "namespace" admits a
// declared match by AllowsNamespace alone; "constrained" refuses a declaration
// with any {value constraint}; "defaulted" holds a default declaration's
// default in place of the value; "claimed" refuses a match whose type is of a
// datatype struct the walk claimed no name for; "idless" and "refless" record
// no xs:ID match, and no xs:IDREF match, in the idTable; "raw" records the raw
// value of each in place of the mapped one; "unparsed" drops an xs:ENTITY
// match's test; "unfixed" drops the stage of a fixed {value constraint};
// "lexical" compares the raw value with the constraint's lexical in its place;
// "collapsed" collapses both sides whatever the type's whiteSpace; and "bare"
// gives the chain that stage alone, as enumerationChain does, without the
// type's own patterns, stages and identity role. Each row names those it fails
// under.

// strictRows are strict's documents, whose {attribute wildcard} is
// ##targetNamespace with {process contents} strict and notQName e:n. e:h,
// which no top-level declaration names, is decided and held raw, as
// codec.Decode decodes it uncharged. e:g, e:small, e:d, e:yr, e:def and
// e:any and those matchRows name are declared matches, each decided where its
// value is valid against its declaration (cvc-attribute) and held raw, and
// undecided where it is not; the declarations matchHeld names stay undecided
// whatever their value.
var strictRows = append([]documentRow{
	{strTag + eBinding + ` e:h="1"/>`, ""},
	// Fails under held and refused.
	{strTag + eBinding + ` e:g=" 5"/>`, ""},
	// Fails under refused.
	{strTag + eBinding + ` e:small="10"/>`, ""},
	// An xs:date match, of the datatype struct dated's use claims: fails
	// under held and refused.
	{strTag + eBinding + ` e:d=" 2020-01-02"/>`, ""},
	// An xs:gYear match, of a datatype struct no field claims, so that
	// xsd_gen.go declares none: fails under held, refused and claimed.
	{strTag + eBinding + ` e:yr=" 2020"/>`, ""},
	// e:def, whose declaration has a default {value constraint}, 3, which
	// package codegen's doc admits under "The Emitter seam": fails under
	// refused, constrained and defaulted.
	{strTag + eBinding + ` e:def="7"/>`, ""},
	// A match of a special type, xs:anySimpleType: fails under refused.
	{strTag + eBinding + ` e:any="x"/>`, ""},
	// A value its declaration's type rejects (cvc-attribute clause 3): each
	// of these four fails under unchecked.
	{strTag + eBinding + ` e:g="x"/>`, "cvc-attribute"},
	{strTag + eBinding + ` e:d="2020-13-01"/>`, "cvc-attribute"},
	{strTag + eBinding + ` e:yr="20"/>`, "cvc-attribute"},
	{strTag + eBinding + ` e:def="x"/>`, "cvc-attribute"},
	// 11 against e:small's maxInclusive 10: fails under unchecked and base.
	{strTag + eBinding + ` e:small="11"/>`, "cvc-attribute"},
	{strTag + ` h="1"/>`, "cvc-complex-type"},
	// i:x, declared in urn:i, which ##targetNamespace does not allow
	// (cvc-complex-type clause 2.2.2): fails under ungated.
	{strTag + iBinding + ` i:x="1"/>`, "cvc-complex-type"},
	// e:n, a {disallowed names} member (cvc-wildcard-name clause 2): fails
	// under ungated and namespace.
	{strTag + eBinding + ` e:n="1"/>`, "cvc-complex-type"},
}, matchRows(strTag+eBinding)...)

// strictValid and strictInvalid are strictRows' valid and invalid documents.
const strictValid, strictInvalid = 7 + matchValid, 8 + matchInvalid

// matchRows are documents of the start tag tag, which strict's and lax's open
// binding e, each carrying declared matches whose type is or derives from
// xs:ID, xs:IDREF or xs:ENTITY, or whose declaration has a fixed {value
// constraint}.
func matchRows(tag string) []documentRow {
	return []documentRow{
		// e:id, e:id2 and e:fid are of xs:ID and e:idr and e:fidr of xs:IDREF:
		// each value of the second must be one of the first (cvc-id clause 1).
		// An ID alone: fails under refused.
		{tag + ` e:id="a"/>`, ""},
		// Fails under idless.
		{tag + ` e:id="a" e:idr="a"/>`, ""},
		// The ID is the mapped value, collapsed, and the wildcard's field holds
		// the raw one: these two fail under raw, and under held.
		{tag + ` e:id=" a " e:idr="a"/>`, ""},
		{tag + ` e:id="a" e:idr=" a"/>`, ""},
		// Two xs:ID matches of one element, of equal and of distinct values,
		// bind one element each (cvc-id clause 2): testing one ID against
		// another fails the first, joining the first match alone the second.
		{tag + ` e:id="a" e:id2="a"/>`, ""},
		{tag + ` e:id="a" e:id2="b" e:idr="b"/>`, ""},
		// Fails under refless.
		{tag + ` e:idr="b"/>`, "cvc-id"},
		// e:h, which no declaration names, holds no ID: joining every held
		// value decides it.
		{tag + ` e:h="b" e:idr="b"/>`, "cvc-id"},
		// An unparsed entity's name (cvc-simple-type clause 3).
		{entityDTD + tag + ` e:ent="a"/>`, ""},
		// Fails under unparsed.
		{tag + ` e:ent="b"/>`, "cvc-attribute"},
		// Values equal to e:fix's fixed 5 in xs:int's value space
		// (cvc-attribute clause 4) but not its lexical: fails under lexical and
		// held.
		{tag + ` e:fix=" 05"/>`, ""},
		// Fails under unfixed.
		{tag + ` e:fix="6"/>`, "cvc-attribute"},
		// "a b" fixed over xs:string, whose whiteSpace is preserve: the second
		// fails under unfixed and collapsed.
		{tag + ` e:fstr="a b"/>`, ""},
		{tag + ` e:fstr="a  b"/>`, "cvc-attribute"},
		// One valid row of a value equal to the fixed one, of another lexical, for
		// each other kind of leaf with an enumeration stage, failing under
		// lexical, and where the kind's arm of withEnumeration is deleted, beside
		// an invalid one, failing under unfixed: xs:token, 1.50 over xs:decimal, 0
		// and NaN over xs:double, xs:hexBinary, xs:gYear, xs:date, xs:dateTime,
		// xs:dateTimeStamp, xs:duration and xs:precisionDecimal.
		{tag + ` e:ftok=" a  b "/>`, ""},
		{tag + ` e:ftok="ab"/>`, "cvc-attribute"},
		{tag + ` e:fdec="01.5"/>`, ""},
		{tag + ` e:fdec="1.51"/>`, "cvc-attribute"},
		{tag + ` e:fdbl="-0"/>`, ""},
		{tag + ` e:fdbl="NaN"/>`, "cvc-attribute"},
		{tag + ` e:fnan=" NaN"/>`, ""},
		{tag + ` e:fnan="0"/>`, "cvc-attribute"},
		{tag + ` e:fhex="0a"/>`, ""},
		{tag + ` e:fhex="0B"/>`, "cvc-attribute"},
		{tag + ` e:fyr=" 2020"/>`, ""},
		{tag + ` e:fyr="2021"/>`, "cvc-attribute"},
		// A timezoned value against one with none, which no order relates: one
		// day, of each side in turn. Comparing the timelines without the
		// timezones' presence decides both.
		{tag + ` e:fyr="2020Z"/>`, "cvc-attribute"},
		{tag + ` e:fday="2020-01-02"/>`, "cvc-attribute"},
		{tag + ` e:fday="2020-01-02+00:00"/>`, ""},
		{tag + ` e:fdt="2020-01-02T13:00:00+01:00"/>`, ""},
		{tag + ` e:fdt="2020-01-02T13:00:00Z"/>`, "cvc-attribute"},
		{tag + ` e:fst="2020-01-02T13:00:00+01:00"/>`, ""},
		{tag + ` e:fst="2020-01-02T13:00:00Z"/>`, "cvc-attribute"},
		{tag + ` e:fdur="PT60M"/>`, ""},
		{tag + ` e:fdur="PT61M"/>`, "cvc-attribute"},
		// xsd_gen.go declares no PrecisionDecimal, so the functions of e:fpd
		// and e:pmin convert nothing: dropping their stages there with the
		// conversion decides each invalid row of the two.
		{tag + ` e:fpd="1.0"/>`, ""},
		{tag + ` e:fpd="2"/>`, "cvc-attribute"},
		// e:pmin's minInclusive 2, a stage of the type's own.
		{tag + ` e:pmin="2.0"/>`, ""},
		{tag + ` e:pmin="1"/>`, "cvc-attribute"},
		// A fixed xs:ID and a fixed xs:IDREF keep their roles: the first and the
		// third fail under bare, and the second under idless.
		{tag + ` e:fid="a" e:idr="a"/>`, ""},
		{tag + ` e:fidr="a" e:id="a"/>`, ""},
		{tag + ` e:fidr="a"/>`, "cvc-id"},
		// e:fown's type, xs:int under the pattern [0-9]{1,2} and maxInclusive
		// 10, keeps them: 005, equal to the fixed 5, fails the pattern, and
		// fails under bare.
		{tag + ` e:fown="05"/>`, ""},
		{tag + ` e:fown="005"/>`, "cvc-attribute"},
		// e:zero's enumeration, 0 alone, and e:fdbl's fixed 0 map one form by one
		// function: naming one variable for the two leaves the comment of the
		// second to call the first's its own, which TestFastGolden fails.
		{tag + ` e:zero="-0"/>`, ""},
		// b, in e:fenum's own enumeration a, b and not its fixed a: fails under
		// unfixed.
		{tag + ` e:fenum="a"/>`, ""},
		{tag + ` e:fenum="b"/>`, "cvc-attribute"},
		// 1 fixed over xs:anySimpleType, by its own lexical; 2 fails under
		// unfixed.
		{tag + ` e:fany="1"/>`, ""},
		{tag + ` e:fany="2"/>`, "cvc-attribute"},
		// true fixed over xs:boolean: the first fails under lexical, the second
		// under unfixed.
		{tag + ` e:fbool="1"/>`, ""},
		{tag + ` e:fbool="0"/>`, "cvc-attribute"},
		// A list of xs:int: the first fails where a list is refused a match.
		{tag + ` e:ints="1 2"/>`, ""},
		{tag + ` e:ints="1 x"/>`, "cvc-attribute"},
	}
}

// matchValid and matchInvalid are matchRows' valid and invalid documents.
const matchValid, matchInvalid = 29, 24

// matchHeld are the documents of the start tag tag, matchRows' one, that
// codec.Decode decodes and the entry leaves undecided: one valid match each of
// a declaration whose type is a union (e:either), which fails where one is
// admitted, checked as xs:string; of a list of xs:int fixed 1 2 (e:fints),
// which fails where a fixed list is admitted; of xs:QName (e:qn), which
// admitting fails to compile, wildcardCases passing its function no lookup;
// and of a fixed {value constraint} over xs:anySimpleType (e:fany, which names
// no type and is fixed 1), one of 01, which xs:decimal maps to the same value,
// failing under unfixed; and over each kind of leaf with no stage for one,
// xs:dayTimeDuration (e:fdtd) and xs:yearMonthDuration (e:fymd), each a value
// equal to the fixed one of another lexical, which fail under unfixed. Every
// name among them stays undecided without declining the type, which would leave
// this package without the entry.
func matchHeld(tag string) []string {
	return []string{
		tag + ` e:fints="1 2"/>`,
		tag + ` e:either="true"/>`,
		tag + ` e:qn="e:a"/>`,
		tag + ` e:fany="01"/>`,
		tag + ` e:fdtd="PT60M"/>`,
		tag + ` e:fymd="P12M"/>`,
	}
}

// laxRows are lax's documents, whose {attribute wildcard} is any with
// {process contents} lax and notQName e:n, decided as strictRows' are, each
// row failing under the mutations its strictRows twin names, and i:x, a
// declared match in urn:i, which any allows.
var laxRows = append([]documentRow{
	{laxTag + ` h="1"/>`, ""},
	{laxTag + eBinding + ` e:g=" 5"/>`, ""},
	{laxTag + eBinding + ` e:small="10"/>`, ""},
	{laxTag + eBinding + ` e:d=" 2020-01-02"/>`, ""},
	{laxTag + eBinding + ` e:yr=" 2020"/>`, ""},
	{laxTag + eBinding + ` e:def="7"/>`, ""},
	{laxTag + eBinding + ` e:any="x"/>`, ""},
	// Fails under held, refused and local.
	{laxTag + iBinding + ` i:x=" 5"/>`, ""},
	{laxTag + eBinding + ` e:g="x"/>`, "cvc-attribute"},
	{laxTag + eBinding + ` e:d="2020-13-01"/>`, "cvc-attribute"},
	{laxTag + eBinding + ` e:yr="20"/>`, "cvc-attribute"},
	{laxTag + eBinding + ` e:def="x"/>`, "cvc-attribute"},
	{laxTag + eBinding + ` e:small="11"/>`, "cvc-attribute"},
	// Fails under unchecked.
	{laxTag + iBinding + ` i:x="x"/>`, "cvc-attribute"},
	{laxTag + eBinding + ` e:n="1"/>`, "cvc-complex-type"},
}, matchRows(laxTag+eBinding)...)

// laxValid and laxInvalid are laxRows' valid and invalid documents.
const laxValid, laxInvalid = 8 + matchValid, 7 + matchInvalid

// strictOtherRows are strictOther's documents, whose {attribute wildcard} is
// ##other with {process contents} strict: i:x, a declared match in urn:i, is
// decided where its value is valid, i:id, one of xs:ID that nothing in
// DecodeStrictOther reads, no xs:IDREF being a use's or a match's, is decided,
// and e:g, a declaration ##other does not allow (cvc-complex-type clause
// 2.2.2), is undecided.
var strictOtherRows = []documentRow{
	// Fails under held, refused and local.
	{sotTag + iBinding + ` i:x=" 5"/>`, ""},
	// Fails under held and refused.
	{sotTag + iBinding + ` i:id=" a"/>`, ""},
	// Fails under unchecked.
	{sotTag + iBinding + ` i:x="x"/>`, "cvc-attribute"},
	// Fails under ungated.
	{sotTag + eBinding + ` e:g="1"/>`, "cvc-complex-type"},
}

// strictOtherValid and strictOtherInvalid are strictOtherRows' valid and
// invalid documents.
const strictOtherValid, strictOtherInvalid = 2, 2

// laxTargetRows are laxTarget's documents, whose {attribute wildcard} is
// ##targetNamespace with {process contents} lax: e:g is a declared match, and
// i:x, a declaration ##targetNamespace does not allow, is undecided.
var laxTargetRows = []documentRow{
	// Fails under refused.
	{ltTag + eBinding + ` e:g="1"/>`, ""},
	// Fails under ungated.
	{ltTag + iBinding + ` i:x="1"/>`, "cvc-complex-type"},
}

// laxTargetValid and laxTargetInvalid are laxTargetRows' valid and invalid
// documents.
const laxTargetValid, laxTargetInvalid = 1, 1

// idUseRows are documents of the start tag tag, strictRef's or laxRef's
// binding e, whose type has the optional uses myid of xs:ID and to of
// xs:IDREF beside an {attribute wildcard} of any, strict or lax.
func idUseRows(tag string) []documentRow {
	return []documentRow{
		// A match's IDREF and a use's ID: useStore recording no xs:ID where
		// there is a wildcard fails it.
		{tag + ` myid="a" e:idr="a"/>`, ""},
		// A use's IDREF and a match's ID: fails under idless.
		{tag + ` to="a" e:id="a"/>`, ""},
		// Fails under refless.
		{tag + ` myid="a" e:idr="b"/>`, "cvc-id"},
		// useStore recording no xs:IDREF where there is a wildcard decides it.
		{tag + ` to="b" e:id="a"/>`, "cvc-id"},
	}
}

// idUseValid and idUseInvalid are idUseRows' valid and invalid documents.
const idUseValid, idUseInvalid = 2, 2

// datedRows are dated's documents, whose type has empty content and an
// optional use on of xs:date, the use by which xsd_gen.go declares xs:date's
// datatype struct, so that strictRows' and laxRows' e:d matches are of a
// declared one and their e:yr matches of none.
var datedRows = []documentRow{
	{datedTag + ` on="2020-01-02"/>`, ""},
	{datedTag + ` on="x"/>`, "cvc-attribute"},
}

// datedValid and datedInvalid are datedRows' valid and invalid documents.
const datedValid, datedInvalid = 1, 1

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

// entry is one declaration's entry under test: its rows, the counts of their
// valid and invalid documents, held, the documents codec.Decode decodes and
// the entry leaves undecided, and check, which runs checkEntry on doc and
// names codec.Decode's outcome on it.
type entry struct {
	name           string
	rows           []documentRow
	valid, invalid int
	held           []string
	check          func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T.
func entryOf[T any](name string, decode func([]byte) (T, error), rows []documentRow, valid, invalid int, held ...string) entry {
	return entry{name, rows, valid, invalid, held, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc)
		return checkEntry(t, schema, decode, doc), codecOutcome(err)
	}}
}

// entries are the fifteen entries, in empties.xsd's order.
var entries = []entry{
	entryOf("none", DecodeNone, noneRows, noneValid, noneInvalid),
	entryOf("attrs", DecodeAttrs, attrsRows, attrsValid, attrsInvalid),
	entryOf("ref", DecodeRef, refRows, refValid, refInvalid),
	entryOf("skipped", DecodeSkipped, skippedRows, skippedValid, skippedInvalid),
	entryOf("other", DecodeOther, otherRows, otherValid, otherInvalid),
	entryOf("listed", DecodeListed, listedRows, listedValid, listedInvalid),
	entryOf("notq", DecodeNotq, notqRows, notqValid, notqInvalid),
	entryOf("defined", DecodeDefined, definedRows, definedValid, definedInvalid),
	entryOf("strict", DecodeStrict, strictRows, strictValid, strictInvalid, matchHeld(strTag+eBinding)...),
	entryOf("lax", DecodeLax, laxRows, laxValid, laxInvalid, matchHeld(laxTag+eBinding)...),
	entryOf("strictOther", DecodeStrictOther, strictOtherRows, strictOtherValid, strictOtherInvalid),
	entryOf("laxTarget", DecodeLaxTarget, laxTargetRows, laxTargetValid, laxTargetInvalid),
	entryOf("strictRef", DecodeStrictRef, idUseRows(srefTag+eBinding), idUseValid, idUseInvalid),
	entryOf("laxRef", DecodeLaxRef, idUseRows(lrefTag+eBinding), idUseValid, idUseInvalid),
	entryOf("dated", DecodeDated, datedRows, datedValid, datedInvalid),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows and held documents, every one among them a distinct document:
// each row's codec outcome is codec.Decode's, each of its valid documents is
// decided and each invalid one undecided, and each held document is one
// codec.Decode decodes and the entry leaves undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	var docs []string
	for _, e := range entries {
		for _, row := range e.rows {
			docs = append(docs, row.doc)
		}
		docs = append(docs, e.held...)
	}
	if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(docs) {
		t.Fatalf("%d distinct documents among %d rows", distinct, len(docs))
	}
	for _, e := range entries {
		var decided, undecided int
		for _, row := range e.rows {
			isDecided, outcome := e.check(t, schema, []byte(row.doc))
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", row.doc, outcome, row.codec)
			}
			switch {
			case row.codec == "" && isDecided:
				decided++
			case row.codec == "":
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", row.doc, e.name)
			case !isDecided:
				undecided++
			}
		}
		if decided != e.valid || undecided != e.invalid || len(e.rows) != e.valid+e.invalid {
			t.Errorf("%s: %d rows, %d valid decided and %d invalid undecided, want %d and %d", e.name, len(e.rows), decided, undecided, e.valid, e.invalid)
		}
		for _, doc := range e.held {
			isDecided, outcome := e.check(t, schema, []byte(doc))
			if outcome != "" || isDecided {
				t.Errorf("%q: codec.Decode's outcome is %q and %s's entry decides it %t, want \"\" and false", doc, outcome, e.name, isDecided)
			}
		}
		t.Logf("%s: %d valid rows decided of %d; %d invalid rows undecided of %d; %d held", e.name, decided, e.valid, undecided, e.invalid, len(e.held))
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows and held documents; an entry leaves a document of another root
// undecided, which checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add([]byte(row.doc))
		}
		for _, doc := range e.held {
			f.Add([]byte(doc))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
