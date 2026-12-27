package wildcards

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

// parseSchema parses this package's wildcards.xsd, which imports ids.xsd, on
// strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("wildcards.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// xsiBinding binds the prefix xsi, for the rows' start tags.
const xsiBinding = ` xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"`

// wrapTag is the start tag of wrap, binding the default namespace to
// urn:wildcards, open for attributes.
const wrapTag = `<wrap xmlns="urn:wildcards"`

// documentRow is one document TestDecode compares an entry and codec.Decode
// on, and codec.Decode's outcome on it, as codecOutcome names it.
type documentRow struct {
	doc, codec string
}

// outRows are out's documents, whose type's sequence holds one strict ##any
// wildcard, matching before, after, nums, stamp, id and ids: the valid ones
// (codec ""), then the invalid ones, each holding codec's first violation
// rule. Each guard row's comment names the mutation of the committed
// xsd_fast_gen.go it fails under.
var outRows = []documentRow{
	// No namespace binding and no attribute: rawElement starting Attributes
	// or Namespaces as an empty slice, not nil, fails it, and so does
	// rawElement keeping the binding of xml, which InScopePrefixes always
	// reports.
	{`<out><before>x</before></out>`, ""},
	// The match decodeAfter decides, which DecodeOut renders ahead of
	// after's root entry.
	{"<out>\n <after> a </after>\n</out>", ""},
	// The default namespace and two prefixed bindings, inherited, on an
	// xs:ID child: rawElement appending the default after the prefixed
	// ones fails it.
	{`<out xmlns:b="urn:b" xmlns:a="urn:a"><id xmlns="urn:wildcards">horganiz</id></out>`, ""},
	// An attribute on the child, which Attributes holds: dropping the
	// attribute loop of rawElement fails it.
	{`<out` + xsiBinding + `><before xsi:schemaLocation="urn:x x.xsd">x</before></out>`, ""},
	{`<out><before>a<!--c-->b<?pi x?></before></out>`, ""},
	{`<out><before/></out>`, ""},
	// A DOCTYPE defaulting an attribute of the child, which the Reader does
	// not apply (#2073): codec.Decode and rawElement alike hold none.
	{`<!DOCTYPE out [<!ATTLIST before k CDATA "d">]><out><before>x</before></out>`, ""},
	// A list match, which DecodeOut decides before nums' root entry, whose
	// decodeNums it shares.
	{`<out><nums> 1  -2 </nums></out>`, ""},
	// An xs:dateTimeStamp match, its endOfDayFrag carried into the next
	// day, which decodeStamp narrows from xs:dateTime's struct.
	{`<out><stamp> 1999-12-31T24:00:00Z </stamp></out>`, ""},
	// No child (cvc-accept clause 1.1, under cvc-complex-content): dropping
	// the match == -1 test after the loop decides it.
	{`<out/>`, "cvc-complex-content"},
	{`<out> </out>`, "cvc-complex-content"},
	// Two children (cvc-accept clause 1.2): dropping match == -1 from the
	// child's start case decides it.
	{`<out><before>x</before><after>y</after></out>`, "cvc-complex-content"},
	// A child naming no top-level declaration, laxly assessed and so
	// invalid under strict (cvc-assess-elt clause 3, sic-e-outcome): a
	// DecodeN never charges, so it is undecided.
	{`<out><zzz/></out>`, "cvc-assess-elt"},
	// The child's value breaking its declaration's enumeration (cvc-type
	// clause 3.1.3): ignoring decodeId's error decides it.
	{`<out><id xmlns="urn:wildcards">nope</id></out>`, "cvc-type"},
	// An xs:IDREF child naming no ID (cvc-id clause 1): ref is no match, so
	// admitting it as one, decodeRef its function, decides it.
	{`<out><ref>a</ref></out>`, "cvc-id"},
	// A list of xs:IDREF naming no ID (cvc-id clause 1): refs is no match,
	// so admitting a list whose item is xs:IDREF as one decides it.
	{`<out><refs>a</refs></out>`, "cvc-id"},
	// An item breaking the list's item type (cvc-type clause 3.1.3):
	// ignoring decodeNums' error decides it.
	{`<out><nums>1 x</nums></out>`, "cvc-type"},
	// A timezone-less xs:dateTimeStamp child (cvc-type clause 3.1.3,
	// cvc-explicitTimezone-valid clause 1).
	{`<out><stamp>2000-01-01T00:00:00</stamp></out>`, "cvc-type"},
	{`<out>x<before>x</before></out>`, "cvc-complex-type"},
	{`<out><before><b/></before></out>`, "cvc-type"},
	{`<out k="1"><before>x</before></out>`, "cvc-complex-type"},
	{`<out` + xsiBinding + `><before xsi:nil="true"/></out>`, "cvc-elt"},
}

// outHeld are out's documents codec.Decode decodes and DecodeOut leaves
// undecided: a child naming free, which a strict wildcard's DecodeN does
// not follow as a lax one's on xs:anyType does, a scope pin and no spec
// rule (cvc-assess-elt clause 1 assesses a declared child strictly under
// either).
var outHeld = []string{`<out><free>t</free></out>`}

// outValid and outInvalid are outRows' valid and invalid documents.
const outValid, outInvalid = 9, 13

// pickyRows are picky's documents, whose wildcard's {disallowed names} holds
// before, so that its matches are after, nums, stamp, id and ids.
var pickyRows = []documentRow{
	{`<picky><after>x</after></picky>`, ""},
	// before, which picky's wildcard does not admit (cvc-wildcard clause
	// 2.1): a case for every admissible top-level declaration, the Matcher
	// skipped, decides it.
	{`<picky><before>x</before></picky>`, "cvc-complex-content"},
}

// pickyValid and pickyInvalid are pickyRows' valid and invalid documents.
const pickyValid, pickyInvalid = 1, 1

// wrapRows are wrap's documents, the NIST wrapper of ids.xsd.
var wrapRows = []documentRow{
	// nistData's NISTXML-SV-IV-atomic-ID-enumeration-1-1.xml in shape: the
	// guard against #4600's document-element decline of xs:ID, which
	// applied to the match, id then no match, leaves it undecided.
	{wrapTag + xsiBinding + ` xsi:schemaLocation="urn:wildcards ids.xsd">` + "\n   <id>_manufacturers_information.world_th</id>\n</wrap>", ""},
	{wrapTag + `><id> horganiz </id></wrap>`, ""},
	// nistData/list/ID's shape: a list of xs:ID, whose items each bind
	// the document element (§3.17.5.2 key-eas clause 3), so two equal
	// ones break no cvc-id clause. Declining a list match, ids then no
	// match, leaves each undecided.
	{wrapTag + `><ids>a b</ids></wrap>`, ""},
	{wrapTag + `><ids> a  a </ids></wrap>`, ""},
	{wrapTag + `><ids/></wrap>`, ""},
	{wrapTag + `><ids>a 1b</ids></wrap>`, "cvc-type"},
	{wrapTag + `><id>nope</id></wrap>`, "cvc-type"},
	{wrapTag + `><id>horganiz</id><id>horganiz</id></wrap>`, "cvc-complex-content"},
	{wrapTag + `/>`, "cvc-complex-content"},
	{wrapTag + `><zzz/></wrap>`, "cvc-assess-elt"},
}

// wrapValid and wrapInvalid are wrapRows' valid and invalid documents.
const wrapValid, wrapInvalid = 5, 5

// laxRows are lax's documents, whose type's sequence holds one lax ##any
// wildcard, matching before, after, nums, stamp, id and ids, a child naming no
// top-level declaration, or naming free, held raw: the valid ones (codec ""),
// then the invalid ones, each holding codec's first violation rule. Each guard
// row's comment names the mutation of the committed xsd_fast_gen.go it fails
// under.
var laxRows = []documentRow{
	// A match, decided by decodeBefore as out's is.
	{`<lax><before>x</before></lax>`, ""},
	// A child naming no declaration, laxly assessed against xs:anyType
	// (cvc-assess-elt clause 3.3, key-lva), held raw with its Text.
	{`<lax><zzz>t</zzz></lax>`, ""},
	// A child naming free, of xs:anyType, its governing declaration
	// (key-governing-ed clause 3), held raw as one naming none: adding
	// free to DecodeLax's raw case's refused list, the follow removed,
	// leaves it undecided.
	{`<lax><free>t</free></lax>`, ""},
	// Its attributes and bindings held raw: k and p:k, which no top-level
	// attribute declaration names, and xsi:schemaLocation, which the raw
	// case passes over.
	{`<lax` + xsiBinding + `><p:zzz xmlns:p="urn:p" k="1" p:k="2" xsi:schemaLocation="urn:p p.xsd"/></lax>`, ""},
	// A top-level attribute declaration's name, its value invalid
	// (cvc-attribute): dropping the attribute list from DecodeLax's raw
	// case decides it.
	{`<lax><zzz n="x"/></lax>`, "cvc-attribute"},
	// An xsi:type the child is assessed against (key-governing-type-elem
	// clause 8, cvc-type): dropping the XML Schema Instance namespace test
	// from DecodeLax's raw case decides it.
	{`<lax` + xsiBinding + ` xmlns:xs="http://www.w3.org/2001/XMLSchema"><zzz xsi:type="xs:int">x</zzz></lax>`, "cvc-type"},
	// The same two attributes on free, the child a declaration governs:
	// skipping the attribute test for a child naming free decides each.
	{`<lax><free n="x"/></lax>`, "cvc-attribute"},
	{`<lax` + xsiBinding + ` xmlns:xs="http://www.w3.org/2001/XMLSchema"><free xsi:type="xs:int">x</free></lax>`, "cvc-type"},
	// A child naming abs, of {abstract} true (cvc-elt clause 2), and one
	// naming fix, its content not its fixed {value constraint} (cvc-elt
	// clause 5.2.2): dropping abs and fix from DecodeLax's raw case's
	// refused list, as rawFollowed skipping admissible's Condition does of
	// abs and its {value constraint} test of fix, decides each.
	{`<lax><abs/></lax>`, "cvc-elt"},
	{`<lax><fix>w</fix></lax>`, "cvc-elt"},
	// A child naming uq, whose unique's field selects k, an attribute no
	// declaration governs, so of no governing type, on each x child
	// (cvc-identity-constraint clause 3): a regression row, since DecodeLax
	// holds a child's content as text only and leaves the x elements
	// undecided whatever rawFollowed answers for uq.
	{`<lax><uq><x k="1"/><x k="1"/></uq></lax>`, "cvc-identity-constraint"},
	// free holding an element whose own assessment codec.Decode charges: a
	// regression row, since DecodeLax holds a child's content as text only
	// and leaves any element in it undecided whatever it names.
	{`<lax><free><before><a/></before></free></lax>`, "cvc-type"},
	// A complex-typed declaration, out, the child's governing one
	// (key-governing-ed clause 3): dropping the declared names other than
	// the matches' from the raw case's refused list decides it.
	{`<lax><out>bad</out></lax>`, "cvc-complex-type"},
	// A match's name failing admitted, so its case does not take it:
	// dropping the matches' names from the raw case's refused list decides
	// it.
	{`<lax><before k="1">x</before></lax>`, "cvc-type"},
	{`<lax><nums>x</nums></lax>`, "cvc-type"},
	{`<lax><ref>a</ref></lax>`, "cvc-id"},
	// No child, and two: dropping the match == -1 test after the loop, or
	// from the raw case, decides one.
	{`<lax/>`, "cvc-complex-content"},
	{`<lax><zzz/><zzz/></lax>`, "cvc-complex-content"},
	{`<lax>x<zzz/></lax>`, "cvc-complex-type"},
	{`<lax k="1"><zzz/></lax>`, "cvc-complex-type"},
}

// laxHeld are lax's documents codec.Decode decodes and DecodeLax leaves
// undecided: a child naming a complex-typed declaration, one holding an
// element, one carrying a top-level attribute declaration's name, one
// carrying xsi:nil, one carrying an attribute in the XML Schema Instance
// namespace no declaration names, which narrowing DecodeLax's namespace test
// to the declared xsi: names decides, and free carrying a top-level
// attribute declaration's name.
var laxHeld = []string{
	`<lax><out><before>x</before></out></lax>`,
	`<lax><zzz><a/></zzz></lax>`,
	`<lax><zzz n="1"/></lax>`,
	`<lax` + xsiBinding + `><zzz xsi:nil="true"/></lax>`,
	`<lax` + xsiBinding + `><zzz xsi:foo="1"/></lax>`,
	`<lax><free n="1"/></lax>`,
}

// skipRows are skip's documents, whose type's sequence holds one skip
// wildcard admitting every name in a namespace but w:id and w:nope, the last
// one no top-level declaration has, each child held raw unassessed
// (cvc-assess-elt clause 2, key-governing-ed clause 4.1).
var skipRows = []documentRow{
	// A child naming a declaration, ids, its content no item of xs:ID.
	{`<skip><w:ids xmlns:w="urn:wildcards">a 1b</w:ids></skip>`, ""},
	// A child naming none, its xsi:type unresolved, which skip ignores
	// (key-governing-type-elem clause 5).
	{`<skip` + xsiBinding + `><z:zzz xmlns:z="urn:z" k="1" xsi:type="nope">t</z:zzz></skip>`, ""},
	// An unqualified child, which ##other does not admit (cvc-wildcard
	// clause 1): dropping the namespace test from DecodeSkip's raw case,
	// and the refused names with it, decides it.
	{`<skip><zzz/></skip>`, "cvc-complex-content"},
	// w:id, a {disallowed names} member a declaration has (cvc-wildcard
	// clause 2.1), refused by the Matcher and by DisallowedNames alike.
	{`<skip><w:id xmlns:w="urn:wildcards">x</w:id></skip>`, "cvc-complex-content"},
	// w:nope, one no declaration has: dropping the wildcard's
	// DisallowedNames from the refused list decides it.
	{`<skip><w:nope xmlns:w="urn:wildcards"/></skip>`, "cvc-complex-content"},
	{`<skip/>`, "cvc-complex-content"},
}

// skipHeld are skip's documents codec.Decode decodes and DecodeSkip leaves
// undecided: a child holding an element.
var skipHeld = []string{`<skip><z:a xmlns:z="urn:z"><b/></z:a></skip>`}

// undeclaredRows are undeclared's documents, whose type's sequence holds one
// skip wildcard admitting every name no top-level declaration has.
var undeclaredRows = []documentRow{
	{`<undeclared><zzz` + xsiBinding + ` xsi:nil="true">t</zzz></undeclared>`, ""},
	// before, a top-level declaration's name, which ##defined does not
	// admit (cvc-wildcard clause 2.2): dropping the declared names the
	// Matcher does not attribute from the refused list decides it.
	{`<undeclared><before>x</before></undeclared>`, "cvc-complex-content"},
}

// laxdefinedRows are laxdefined's documents, whose type's sequence holds one
// lax wildcard admitting every name no top-level declaration has.
var laxdefinedRows = []documentRow{
	{`<laxdefined><zzz>t</zzz></laxdefined>`, ""},
	// free, a declaration rawFollowed reports, which ##defined does not
	// admit (cvc-wildcard clause 2.2): following a declaration the Matcher
	// does not attribute, so that DecodeLaxdefined's raw case does not
	// refuse free, decides it.
	{`<laxdefined><free>t</free></laxdefined>`, "cvc-complex-content"},
}

// wrsRows and wrlRows are the documents of wrs and wrl, whose base's particle
// before, of xs:int, is a before child's locally declared type
// (key-ldt-elem case 3), and whose wildcard, wrs's strict and wrl's lax, the
// top-level before, of xs:string, governs that child under. Admitting before
// as a match without wildcardDecisionOf's locallyAdmits test decides each
// invalid row.
var (
	wrsRows = []documentRow{
		{`<wrs><after>x</after></wrs>`, ""},
		{`<wrs><before>1</before></wrs>`, "cvc-complex-type"},
	}
	wrlRows = []documentRow{
		{`<wrl><after>x</after></wrl>`, ""},
		{`<wrl><before>1</before></wrl>`, "cvc-complex-type"},
	}
)

// wqRows are wq's documents, whose base's ref to before makes the top-level
// before's own type a before child's locally declared type: declining before
// because it has one, whatever it is, leaves the row undecided.
var wqRows = []documentRow{{`<wq><before>x</before></wq>`, ""}}

// beforeRows, afterRows, numsRows and stampRows are the documents of the
// root entries of before and after, each of xs:string, nums, a list of
// xs:int, and stamp, of xs:dateTimeStamp.
var (
	beforeRows = []documentRow{{`<before>x</before>`, ""}, {`<before><a/></before>`, "cvc-type"}}
	afterRows  = []documentRow{{`<after/>`, ""}, {`<after k="1"/>`, "cvc-type"}}
	numsRows   = []documentRow{{`<nums>1 2</nums>`, ""}, {`<nums>a</nums>`, "cvc-type"}}
	stampRows  = []documentRow{{`<stamp>2000-01-01T00:00:00+01:00</stamp>`, ""}, {`<stamp>2000-01-01T24:00:00</stamp>`, "cvc-type"}}
)

// freeRows are the documents of the root entry of free, of xs:anyType itself,
// whose content rawContent holds: a child naming the followed free, then one
// naming before, governed by its xs:string, and the document element carrying
// n, governed by its xs:int.
var freeRows = []documentRow{{`<free> <free k="1">t</free>u</free>`, ""}, {`<free><before><a/></before></free>`, "cvc-type"}, {`<free n="x"/>`, "cvc-attribute"}}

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

// entries are the fifteen entries, in the schema's declaration order.
var entries = []entry{
	entryOf("before", DecodeBefore, beforeRows, 1, 1),
	entryOf("out", DecodeOut, outRows, outValid, outInvalid, outHeld...),
	entryOf("picky", DecodePicky, pickyRows, pickyValid, pickyInvalid),
	entryOf("after", DecodeAfter, afterRows, 1, 1),
	entryOf("nums", DecodeNums, numsRows, 1, 1),
	entryOf("stamp", DecodeStamp, stampRows, 1, 1),
	entryOf("lax", DecodeLax, laxRows, 4, 16, laxHeld...),
	entryOf("skip", DecodeSkip, skipRows, 2, 4, skipHeld...),
	entryOf("undeclared", DecodeUndeclared, undeclaredRows, 1, 1),
	entryOf("laxdefined", DecodeLaxdefined, laxdefinedRows, 1, 1),
	entryOf("free", DecodeFree, freeRows, 1, 2),
	entryOf("wrs", DecodeWrs, wrsRows, 1, 1),
	entryOf("wrl", DecodeWrl, wrlRows, 1, 1),
	entryOf("wq", DecodeWq, wqRows, 1, 0),
	entryOf("wrap", DecodeWrap, wrapRows, wrapValid, wrapInvalid),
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
