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

// parseSchema parses this package's empties.xsd on strict's backend.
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
)

// The prefix bindings the wildcard rows' attributes are qualified by: e for
// urn:empties, the target namespace, and a, b and c for three others.
const (
	eBinding = ` xmlns:e="urn:empties"`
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

// strictRows are strict's documents, whose {attribute wildcard} is
// ##targetNamespace with {process contents} strict. e:h, which no top-level
// declaration names, is decided and held raw, as codec.Decode decodes it
// uncharged; e:g, which one of xs:int names, is left undecided, so its value
// breaking xs:int is too (cvc-attribute), and sending a declared match to the
// namespace test fails that row. A valid e:g is undecided as well, so it is
// no row: every valid row here is decided.
var strictRows = []documentRow{
	{strTag + eBinding + ` e:h="1"/>`, ""},
	{strTag + eBinding + ` e:g="x"/>`, "cvc-attribute"},
	{strTag + ` h="1"/>`, "cvc-complex-type"},
}

// strictValid and strictInvalid are strictRows' valid and invalid documents.
const strictValid, strictInvalid = 1, 2

// laxRows are lax's documents, whose {attribute wildcard} is any with
// {process contents} lax, decided as strictRows' are.
var laxRows = []documentRow{
	{laxTag + ` h="1"/>`, ""},
	{laxTag + eBinding + ` e:g="x"/>`, "cvc-attribute"},
}

// laxValid and laxInvalid are laxRows' valid and invalid documents.
const laxValid, laxInvalid = 1, 1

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
// valid and invalid documents, and check, which runs checkEntry on doc and
// names codec.Decode's outcome on it.
type entry struct {
	name           string
	rows           []documentRow
	valid, invalid int
	check          func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T.
func entryOf[T any](name string, decode func([]byte) (T, error), rows []documentRow, valid, invalid int) entry {
	return entry{name, rows, valid, invalid, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc)
		return checkEntry(t, schema, decode, doc), codecOutcome(err)
	}}
}

// entries are the ten entries, in empties.xsd's order.
var entries = []entry{
	entryOf("none", DecodeNone, noneRows, noneValid, noneInvalid),
	entryOf("attrs", DecodeAttrs, attrsRows, attrsValid, attrsInvalid),
	entryOf("ref", DecodeRef, refRows, refValid, refInvalid),
	entryOf("skipped", DecodeSkipped, skippedRows, skippedValid, skippedInvalid),
	entryOf("other", DecodeOther, otherRows, otherValid, otherInvalid),
	entryOf("listed", DecodeListed, listedRows, listedValid, listedInvalid),
	entryOf("notq", DecodeNotq, notqRows, notqValid, notqInvalid),
	entryOf("defined", DecodeDefined, definedRows, definedValid, definedInvalid),
	entryOf("strict", DecodeStrict, strictRows, strictValid, strictInvalid),
	entryOf("lax", DecodeLax, laxRows, laxValid, laxInvalid),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows, every row among them a distinct document: each row's codec
// outcome is codec.Decode's, each of its valid documents is decided and
// each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	var docs []string
	for _, e := range entries {
		for _, row := range e.rows {
			docs = append(docs, row.doc)
		}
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
		t.Logf("%s: %d valid rows decided of %d; %d invalid rows undecided of %d", e.name, decided, e.valid, undecided, e.invalid)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which
// checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add([]byte(row.doc))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
