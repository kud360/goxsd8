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
// wildcard, matching before, after, nums, id and ids: the valid ones (codec ""), then
// the invalid ones, each holding codec's first violation rule. Each guard
// row's comment names the mutation of the committed xsd_fast_gen.go it fails
// under.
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
	{`<out>x<before>x</before></out>`, "cvc-complex-type"},
	{`<out><before><b/></before></out>`, "cvc-type"},
	{`<out k="1"><before>x</before></out>`, "cvc-complex-type"},
	{`<out` + xsiBinding + `><before xsi:nil="true"/></out>`, "cvc-elt"},
}

// outValid and outInvalid are outRows' valid and invalid documents.
const outValid, outInvalid = 8, 12

// pickyRows are picky's documents, whose wildcard's {disallowed names} holds
// before, so that its matches are after and id.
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
	// nistData/list/ID's shape: a list of xs:ID, whose items bind nothing
	// (§3.17.5.2 key-eas clause 3), so two equal ones break no cvc-id
	// clause. Declining a list match, ids then no match, leaves each
	// undecided.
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

// beforeRows, afterRows and numsRows are the documents of the root entries
// of before and after, each of xs:string, and nums, a list of xs:int.
var (
	beforeRows = []documentRow{{`<before>x</before>`, ""}, {`<before><a/></before>`, "cvc-type"}}
	afterRows  = []documentRow{{`<after/>`, ""}, {`<after k="1"/>`, "cvc-type"}}
	numsRows   = []documentRow{{`<nums>1 2</nums>`, ""}, {`<nums>a</nums>`, "cvc-type"}}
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

// entries are the six entries, in the schema's declaration order.
var entries = []entry{
	entryOf("before", DecodeBefore, beforeRows, 1, 1),
	entryOf("out", DecodeOut, outRows, outValid, outInvalid),
	entryOf("picky", DecodePicky, pickyRows, pickyValid, pickyInvalid),
	entryOf("after", DecodeAfter, afterRows, 1, 1),
	entryOf("nums", DecodeNums, numsRows, 1, 1),
	entryOf("wrap", DecodeWrap, wrapRows, wrapValid, wrapInvalid),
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
