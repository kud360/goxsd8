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
	datedTag = `<dated xmlns="urn:empties"`
)

// The prefix bindings the wildcard rows' attributes are qualified by: e for
// urn:empties, the target namespace, i for urn:i, which imported.xsd
// declares x in, and a, b and c for three others.
const (
	eBinding = ` xmlns:e="urn:empties"`
	iBinding = ` xmlns:i="urn:i"`
	aBinding = ` xmlns:a="urn:goxsd8:other"`
	bBinding = ` xmlns:b="urn:b"`
	cBinding = ` xmlns:c="urn:c"`
)

// entityDTD declares the notation n and the unparsed entity a, for refRows'
// xs:ENTITY rows.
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
	// An IDREF no ID matches (cvc-id clause 1): dropping idrefTest decides
	// it.
	{refTag + ` id="a" to="b"/>`, "cvc-id"},
	// A name the DTD declares no unparsed entity for (cvc-simple-type clause
	// 3, under cvc-attribute): dropping entityTest decides it.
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

// The mutations of codegen's attributeWildcardOf, attributeMatchOf and
// wildcardCases the guard rows below name, each by its word: "held" holds
// a match's mapped value, what its function returns, in place of the raw
// value; "refused" refuses every declared match; "unchecked" drops a match's
// value check, holding it unchecked; "base" checks it against its type's
// nearest builtin ancestor in place of its own type; "local" admits only the
// declarations of the schema's target namespace; "ungated" drops
// AllowsAttributeWildcardName's answer; "namespace" admits a declared match
// by AllowsNamespace alone; "constrained" refuses a declaration with any
// {value constraint}; "defaulted" holds a default declaration's default in
// place of the value; and "claimed" refuses a match whose type is of a
// datatype struct the walk claimed no name for. Each row names those it
// fails under.

// strictRows are strict's documents, whose {attribute wildcard} is
// ##targetNamespace with {process contents} strict and notQName e:n. e:h,
// which no top-level declaration names, is decided and held raw, as
// codec.Decode decodes it uncharged. e:g, e:small, e:d, e:yr, e:def and
// e:any are declared matches, each decided where its value is valid
// against its declaration's type (cvc-attribute clause 3) and held raw,
// and undecided where it is not; the declarations strictHeld names stay
// undecided whatever their value.
var strictRows = []documentRow{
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
	// An xs:IDREF match no ID matches (cvc-id clause 1): fails where xs:IDREF
	// is admitted, so that the DecodeN does not test it.
	{strTag + eBinding + ` e:idr="b"/>`, "cvc-id"},
	// An xs:ENTITY match no unparsed entity names (cvc-simple-type clause 3,
	// under cvc-attribute): fails where xs:ENTITY is admitted.
	{strTag + eBinding + ` e:ent="b"/>`, "cvc-attribute"},
}

// strictValid and strictInvalid are strictRows' valid and invalid documents.
const strictValid, strictInvalid = 7, 10

// strictHeld are strict's documents codec.Decode decodes and DecodeStrict
// leaves undecided, as laxHeld are lax's: one valid match each of a
// declaration whose type is a list (e:ints) or a union (e:either), each no
// leaf type, which fail where a declaration of no leaf type is admitted,
// checked as xs:string; of xs:QName (e:qn), which admitting fails to compile,
// wildcardCases passing its function no lookup; of xs:ID (e:id), which fails
// where xs:ID is admitted; and of a fixed {value constraint} (e:fix, " 05"
// equal to 5 in value space, cvc-attribute clause 4), which fails where a
// fixed declaration is admitted. Every name among them stays undecided
// without declining the type, which would leave this package without
// DecodeStrict.
var strictHeld = []string{
	strTag + eBinding + ` e:ints="1 2"/>`,
	strTag + eBinding + ` e:either="true"/>`,
	strTag + eBinding + ` e:qn="e:a"/>`,
	strTag + eBinding + ` e:id="a"/>`,
	strTag + eBinding + ` e:fix=" 05"/>`,
}

// laxRows are lax's documents, whose {attribute wildcard} is any with
// {process contents} lax and notQName e:n, decided as strictRows' are, each
// row failing under the mutations its strictRows twin names, and i:x, a
// declared match in urn:i, which any allows.
var laxRows = []documentRow{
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
	{laxTag + eBinding + ` e:idr="b"/>`, "cvc-id"},
	{laxTag + eBinding + ` e:ent="b"/>`, "cvc-attribute"},
}

// laxValid and laxInvalid are laxRows' valid and invalid documents.
const laxValid, laxInvalid = 8, 9

// laxHeld are lax's documents codec.Decode decodes and DecodeLax leaves
// undecided, as strictHeld are strict's.
var laxHeld = []string{
	laxTag + eBinding + ` e:ints="1 2"/>`,
	laxTag + eBinding + ` e:either="true"/>`,
	laxTag + eBinding + ` e:qn="e:a"/>`,
	laxTag + eBinding + ` e:id="a"/>`,
	laxTag + eBinding + ` e:fix=" 05"/>`,
}

// strictOtherRows are strictOther's documents, whose {attribute wildcard} is
// ##other with {process contents} strict: i:x, a declared match in urn:i, is
// decided where its value is valid, and e:g, a declaration ##other does not
// allow (cvc-complex-type clause 2.2.2), is undecided.
var strictOtherRows = []documentRow{
	// Fails under held, refused and local.
	{sotTag + iBinding + ` i:x=" 5"/>`, ""},
	// Fails under unchecked.
	{sotTag + iBinding + ` i:x="x"/>`, "cvc-attribute"},
	// Fails under ungated.
	{sotTag + eBinding + ` e:g="1"/>`, "cvc-complex-type"},
}

// strictOtherValid and strictOtherInvalid are strictOtherRows' valid and
// invalid documents.
const strictOtherValid, strictOtherInvalid = 1, 2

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

// entries are the thirteen entries, in empties.xsd's order.
var entries = []entry{
	entryOf("none", DecodeNone, noneRows, noneValid, noneInvalid),
	entryOf("attrs", DecodeAttrs, attrsRows, attrsValid, attrsInvalid),
	entryOf("ref", DecodeRef, refRows, refValid, refInvalid),
	entryOf("skipped", DecodeSkipped, skippedRows, skippedValid, skippedInvalid),
	entryOf("other", DecodeOther, otherRows, otherValid, otherInvalid),
	entryOf("listed", DecodeListed, listedRows, listedValid, listedInvalid),
	entryOf("notq", DecodeNotq, notqRows, notqValid, notqInvalid),
	entryOf("defined", DecodeDefined, definedRows, definedValid, definedInvalid),
	entryOf("strict", DecodeStrict, strictRows, strictValid, strictInvalid, strictHeld...),
	entryOf("lax", DecodeLax, laxRows, laxValid, laxInvalid, laxHeld...),
	entryOf("strictOther", DecodeStrictOther, strictOtherRows, strictOtherValid, strictOtherInvalid),
	entryOf("laxTarget", DecodeLaxTarget, laxTargetRows, laxTargetValid, laxTargetInvalid),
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
