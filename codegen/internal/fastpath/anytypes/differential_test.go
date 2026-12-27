package anytypes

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

// parseSchema parses this package's anytypes.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("anytypes.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// bindings are the namespace declarations of each document element: the
// default namespace and the prefix a bound to urn:anytypes, and the prefixes
// xsi and xs.
const bindings = ` xmlns="urn:anytypes" xmlns:a="urn:anytypes" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema"`

// document is the document whose element, local in urn:anytypes, holds
// content under bindings.
func document(local, content string) []byte {
	return []byte(`<` + local + bindings + `>` + content + `</` + local + `>`)
}

// numRows are num's contents, of xs:int.
var numRows = []contentRow{
	{`1`, ""},
	{`x`, "cvc-type"},
}

// seqRows are seq's contents, one untyped e.
var seqRows = []contentRow{
	{`<e/>`, ""},
	{`<e a="1"><x>t</x></e>`, ""},
	{`<e>a<x/>b<y k="2">c<z/></y>d</e>`, ""},
	{`<e><p:q xmlns:p="urn:p" xmlns:r="urn:r" r:k="1"/></e>`, ""},
	{`<e xsi:schemaLocation="urn:x x.xsd"><x xsi:noNamespaceSchemaLocation="x.xsd"/></e>`, ""},
	{`<e>a<!--c-->b<?pi x?><![CDATA[<c>]]></e>`, ""},
	{"\n <e>\n  <x/>\n </e>\n", ""},
	{`<e><x xmlns=""><y/></x></e>`, ""},
	{``, "cvc-complex-content"},
	{`<e/><e/>`, "cvc-complex-content"},
	{`x<e/>`, "cvc-complex-type"},
	{`<e><seq/></e>`, "cvc-complex-content"},
	{`<e a:n="x"/>`, "cvc-attribute"},
	{`<e><x><y a:n="x"/></x></e>`, "cvc-attribute"},
	{`<e xsi:type="xs:int">x</e>`, "cvc-type"},
	{`<e><x xsi:type="xs:int">x</x></e>`, "cvc-type"},
	{`<e xsi:type="xs:anyType"/>`, "decline"},
	// A descendant naming top, a declaration rawFollowed reports, held raw
	// as one naming none: refusing every top-level declaration's name in
	// rawContent, the follow removed, leaves each undecided.
	{`<e><top/></e>`, ""},
	{`<e><x><top>t</top></x></e>`, ""},
	// A descendant naming abs, of {abstract} true (cvc-elt clause 2), and
	// one naming fix, its content not its fixed {value constraint}
	// (cvc-elt clause 5.2.2): rawFollowed skipping admissible's Condition
	// decides the first, and skipping its {value constraint} test the second.
	{`<e><abs/></e>`, "cvc-elt"},
	{`<e><fix>w</fix></e>`, "cvc-elt"},
	// A descendant naming uq, whose unique's field selects k, an attribute
	// no declaration governs, so of no governing type, on each x child
	// (cvc-identity-constraint clause 3): rawFollowed skipping the
	// {identity-constraint definitions} test decides it.
	{`<e><uq><x k="1"/><x k="1"/></uq></e>`, "cvc-identity-constraint"},
	// A followed descendant holding an element naming seq, which is not
	// followed and whose assessment codec.Decode charges: a followed
	// element's content held without rawContent's name test decides it.
	{`<e><top><seq/></top></e>`, "cvc-complex-content"},
}

// seqHeld are seq's contents codec.Decode decodes and DecodeSeq leaves
// undecided.
var seqHeld = []string{
	`<e a:n="1"/>`,
	`<e><x a:n="1"/></e>`,
	`<e><x xsi:nil="true"/></e>`,
}

// shapesRows are shapes' contents, one opt? many* k?.
var shapesRows = []contentRow{
	{`<one/>`, ""},
	{`<one/><opt/><many/><many>m</many><k>3</k>`, ""},
	{`<one>o</one><many><x/></many>`, ""},
	{`<one/><opt a="1">p</opt>`, ""},
	{`<opt/>`, "cvc-complex-content"},
	{`<one/><opt/><opt/>`, "cvc-complex-content"},
	{`<one/><k>x</k>`, "cvc-type"},
	{`<one/><many/><opt/>`, "cvc-complex-content"},
}

// onceRows, maybeRows and topsRows are once's, maybe's and tops' contents,
// an <element ref> to top, once, optional and repeated.
var (
	onceRows = []contentRow{
		{`<top a="1">t<x/>u</top>`, ""},
		{``, "cvc-complex-content"},
		{`<top/><top/>`, "cvc-complex-content"},
	}
	maybeRows = []contentRow{
		{``, ""},
		{`<top>t</top>`, ""},
		{`<top/><top/>`, "cvc-complex-content"},
	}
	topsRows = []contentRow{
		{`<top/><top>x</top>`, ""},
		{``, "cvc-complex-content"},
	}
)

// pickRows are pick's contents, a choice of e, f+, g and a ref to top.
var pickRows = []contentRow{
	{`<e/>`, ""},
	{`<f/><f>x</f>`, ""},
	{`<g>1</g>`, ""},
	{`<top k="v"/>`, ""},
	{``, "cvc-complex-content"},
	{`<e/><e/>`, "cvc-complex-content"},
	{`<e/><f/>`, "cvc-complex-content"},
	{`<g>x</g>`, "cvc-type"},
}

// docRows are doc's contents, particlesJa001's shape: a choice of elem of R,
// an optional untyped e1.
var docRows = []contentRow{
	{`<elem/>`, ""},
	{`<elem><e1 a="1">t<x/>u</e1></elem>`, ""},
	{`<elem><e1/><e1/></elem>`, "cvc-complex-content"},
	{`<elem><zz/></elem>`, "cvc-complex-content"},
	{`<elem/><elem/>`, "cvc-complex-content"},
	{`<elem><e1><doc/></e1></elem>`, "cvc-complex-content"},
}

// nestRows are nest's contents, p of Pair, o? m* top?.
var nestRows = []contentRow{
	{`<p/>`, ""},
	{`<p><o a="1">x</o><m/><m><y/></m><top/></p>`, ""},
	{`<p><top>t</top></p>`, ""},
	{`<p><top/><o/></p>`, "cvc-complex-content"},
	{`<p><o/><o/></p>`, "cvc-complex-content"},
	{`<p k="1"/>`, "cvc-complex-type"},
	{`<p><m a:n="x"/></p>`, "cvc-attribute"},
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
	want, cerr := codec.Decode[T](schema, strict.New(), doc, codec.WithBranches[Pick](PickE{}, PickF{}, PickG{}, PickTop{}), codec.WithBranches[Doc](DocElem{}))
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: the entry of %T decides %+v, codec.Decode gives (%+v, %v)", doc, got, got, want, cerr)
	}
	return true
}

// entry is one declaration's entry under test: the local name of its
// document element, its rows, the counts of their valid and invalid
// contents, held, the contents codec.Decode decodes and the entry leaves
// undecided, and check, which runs checkEntry on doc and names codec.Decode's
// outcome on it.
type entry struct {
	local          string
	rows           []contentRow
	valid, invalid int
	held           []string
	check          func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, valid, invalid int, held ...string) entry {
	return entry{local, rows, valid, invalid, held, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, codec.WithBranches[Pick](PickE{}, PickF{}, PickG{}, PickTop{}), codec.WithBranches[Doc](DocElem{}))
		return checkEntry(t, schema, decode, doc), codecOutcome(err)
	}}
}

// entries are the entries but rootEntries', in anytypes.xsd's order.
var entries = []entry{
	entryOf("num", DecodeNum, numRows, 1, 1),
	entryOf("seq", DecodeSeq, seqRows, 10, 13, seqHeld...),
	entryOf("shapes", DecodeShapes, shapesRows, 4, 4),
	entryOf("once", DecodeOnce, onceRows, 1, 2),
	entryOf("maybe", DecodeMaybe, maybeRows, 2, 1),
	entryOf("tops", DecodeTops, topsRows, 1, 1),
	entryOf("pick", DecodePick, pickRows, 4, 4),
	entryOf("doc", DecodeDoc, docRows, 2, 4),
	entryOf("nest", DecodeNest, nestRows, 3, 4),
}

// rootEntries are the entries of the document elements of xs:anyType itself, of
// no type and of type="xs:anyType", whose documents are rootRows'.
var rootEntries = []entry{
	entryOf("top", DecodeTop, nil, 0, 0),
	entryOf("typed", DecodeTyped, nil, 0, 0),
}

// rootRow is one document TestDecodeRoot compares each of rootEntries and
// codec.Decode on, its document element written r, codec.Decode's outcome on
// it, as contentRow's, and whether the entry decides it.
type rootRow struct {
	doc, codec string
	decided    bool
}

// document is the document r's doc writes, its document element named local in
// place of r, under bindings but for x:r's.
func (r rootRow) document(local string) []byte {
	return []byte(strings.NewReplacer("<r", "<"+local+bindings, "<x:r", "<x:"+local, "</r>", "</"+local+">", "<!DOCTYPE r", "<!DOCTYPE "+local, "<!ATTLIST r", "<!ATTLIST "+local).Replace(r.doc))
}

// rootRows are the documents of a document element of xs:anyType itself. The
// rows ahead of the first comment name no mutation; the DOCTYPE of the third
// defaults an attribute, which neither side reads (#2073). Each comment names
// the mutation of codegen's anyTypeEntry, or of the rawContent it calls, under
// which each row between it and the next comment fails.
var rootRows = []rootRow{
	{`<r/>`, "", true},
	{`<r><typed><q/></typed></r>`, "", true},
	{`<!DOCTYPE r [<!ATTLIST r a:n CDATA "x">]><r/>`, "", true},
	{`<r>`, "xml-wf", false},
	// A comment, a processing instruction or white space outside the document
	// element undecided.
	{"<?p x?><!--c-->\n<r/>\n<!--d--><?p y?>\n", "", true},
	// White-space character data dropped.
	{`<r> </r>`, "", true},
	// An attribute, or a child's Tail, dropped.
	{`<r q="1">t<c/>u</r>`, "", true},
	// An attribute dropped.
	{`<r xsi:schemaLocation="urn:a a.xsd"/>`, "", true},
	{`<r xsi:noNamespaceSchemaLocation="a.xsd"/>`, "", true},
	// No test of a child's expanded name. The first is valid, its decline
	// conservative.
	{`<r><num>1</num></r>`, "", false},
	{`<r><num>x</num></r>`, "cvc-type", false},
	// No test of an attribute's expanded name, the first as above.
	{`<r a:n="1"/>`, "", false},
	{`<r a:n="x"/>`, "cvc-attribute", false},
	// No test of the document element's attributes in the XML Schema Instance
	// namespace.
	{`<r xsi:type="xs:anyType"/>`, "decline", false},
	{`<r xsi:type="xs:int">1</r>`, "decline", false},
	{`<r xsi:type="xs:int">x</r>`, "cvc-type", false},
	{`<r xsi:nil="false"/>`, "cvc-elt", false},
	{`<r xsi:nil="true"/>`, "cvc-elt", false},
	// A return as soon as rawContent answers, the rest of the document
	// unread.
	{`<r/><r/>`, "xml-wf", false},
	{`<r/>x`, "xml-wf", false},
	{`<r/><`, "xml-wf", false},
	// A fault of the Reader taken for the end of the document.
	{``, "xml-wf", false},
	// No test of the document element's expanded name; the first fails under
	// one of the namespace name alone, the second under one of the local name
	// alone.
	{`<zz xmlns="urn:anytypes"/>`, "cvc-assess-elt", false},
	{`<x:r xmlns:x="urn:x"/>`, "cvc-assess-elt", false},
}

// TestDecodeRoot holds each of rootEntries to codec.Decode on strict's backend
// over rootRows: codec.Decode's outcome is the row's, and the entry decides
// the document, to codec.Decode's value, exactly where the row says so.
func TestDecodeRoot(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range rootEntries {
		for _, row := range rootRows {
			doc := row.document(e.local)
			isDecided, outcome := e.check(t, schema, doc)
			if outcome != row.codec || isDecided != row.decided {
				t.Errorf("%q: codec.Decode's outcome is %q and %s's entry decides it %t, the row says %q and %t", doc, outcome, e.local, isDecided, row.codec, row.decided)
			}
		}
	}
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows and held contents, no content repeated within an entry: each
// row's codec outcome is codec.Decode's, each valid document is decided to
// codec.Decode's value and each invalid one undecided, and each held content
// is one codec.Decode decodes and the entry leaves undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		contents := slices.Clone(e.held)
		for _, row := range e.rows {
			contents = append(contents, row.content)
		}
		if distinct := len(slices.Compact(slices.Sorted(slices.Values(contents)))); distinct != len(contents) {
			t.Errorf("%s: %d distinct contents among %d", e.local, distinct, len(contents))
		}
		var decided, undecided int
		for _, row := range e.rows {
			doc := document(e.local, row.content)
			isDecided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			switch {
			case row.codec == "" && isDecided:
				decided++
			case row.codec == "":
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			case !isDecided:
				undecided++
			}
		}
		if decided != e.valid || undecided != e.invalid || len(e.rows) != e.valid+e.invalid {
			t.Errorf("%s: %d rows, %d valid decided and %d invalid undecided, want %d and %d", e.local, len(e.rows), decided, undecided, e.valid, e.invalid)
		}
		for _, content := range e.held {
			doc := document(e.local, content)
			isDecided, outcome := e.check(t, schema, doc)
			if outcome != "" || isDecided {
				t.Errorf("%q: codec.Decode's outcome is %q and %s's entry decides it %t, want \"\" and false", doc, outcome, e.local, isDecided)
			}
		}
		t.Logf("%s: %d valid rows decided of %d; %d invalid rows undecided of %d; %d held", e.local, decided, e.valid, undecided, e.invalid, len(e.held))
	}
}

// FuzzDecode runs every entry's check, rootEntries' among them, on fuzzed
// documents from every entry's rows and held contents and from rootRows; an
// entry leaves a document of another root undecided, which checkEntry
// accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, row.content))
		}
		for _, content := range e.held {
			f.Add(document(e.local, content))
		}
	}
	for _, e := range rootEntries {
		for _, row := range rootRows {
			f.Add(row.document(e.local))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range slices.Concat(entries, rootEntries) {
			e.check(t, schema, doc)
		}
	})
}
