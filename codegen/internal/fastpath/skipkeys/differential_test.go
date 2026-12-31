package skipkeys

import (
	"errors"
	"reflect"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's skipkeys.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("skipkeys.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:skipkeys, holds
// content, binding the prefixes o, to another namespace, and xsi.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:skipkeys" xmlns:o="urn:other" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + local + `>`)
}

// charged is codec's outcome on a document a unique, a key or a keyref charges.
const charged = "cvc-identity-constraint"

// belowRows are below's contents, t+ and w.
var belowRows = []contentRow{
	{`<t>a</t><w><t>a</t></w>`, ""},
	{`<t>a</t><w><o:o><t>a</t></o:o></w>`, ""},
	{`<t>a</t><t>b</t><w><t>c</t><t>c</t></w>`, ""},
	// q's own unique charges its t only where q is not skipped.
	{`<t>a</t><w><q><t>b</t><t>b</t></q></w>`, ""},
	{`<t>a</t><t>a</t><w/>`, charged},
	{`<t>a</t><t>a</t><w><t>b</t></w>`, charged},
}

// needRows are need's contents, n+, no n of which has a value of t
// (cvc-identity-constraint clause 4.2.1).
var needRows = []contentRow{
	{`<n><t>a</t></n>`, charged},
	{`<n><o:o/></n>`, charged},
}

// mayRows are may's contents, n+, no n of which is in the qualified node set.
var mayRows = []contentRow{
	{`<n><t>a</t></n>`, ""},
	{`<n><t>a</t></n><n><t>a</t></n>`, ""},
}

// firstRows are first's contents, n+, the first t of an n being the particle's
// and each later one the wildcard's.
var firstRows = []contentRow{
	{`<n><t>a</t><t>b</t></n>`, ""},
	{`<n><t>a</t><t>b</t></n><n><t>b</t><t>b</t></n>`, ""},
	{`<n><t>a</t><t>b</t></n><n><t>a</t><t>c</t></n>`, charged},
	{`<n><o:o><t>a</t></o:o></n>`, charged},
	// The one t is the wildcard's, behind another of its children.
	{`<n><o:o/><t>a</t></n>`, charged},
}

// loneRows are lone's contents, n+, each a t and an optional child the wildcard
// takes.
var loneRows = []contentRow{
	{`<n><t>a</t><t>a</t></n>`, ""},
	{`<n><t>a</t><t>c</t></n><n><t>b</t><t>c</t></n>`, ""},
	{`<n><t>a</t></n><n><t>a</t><t>b</t></n>`, charged},
}

// openRows are open's contents, a t and any children the {open content} takes.
var openRows = []contentRow{
	{`<t>a</t><t>a</t>`, ""},
	{`<t>a</t><t>b</t><t>b</t>`, ""},
}

// lastRows are last's contents, one or two t and any children the {open
// content} takes behind them.
var lastRows = []contentRow{
	{`<t>a</t><t>b</t><t>b</t>`, ""},
	{`<t>a</t><t>a</t><o:o/>`, charged},
}

// wrapRows are wrap's contents, one child: no node of the unique's selector,
// whose field would select an element of no simple type.
var wrapRows = []contentRow{
	{`<z/>`, ""},
	{`<t>a</t>`, ""},
}

// everyRows are every's contents, t and one child the wildcard takes.
var everyRows = []contentRow{
	{`<t>a</t><t>a</t>`, ""},
	{`<t>a</t><o:o/>`, ""},
}

// aloneRows are alone's contents, t or one child of another namespace.
var aloneRows = []contentRow{
	{`<t>a</t>`, ""},
	{`<o:o/>`, ""},
}

// eitherRows are either's contents, one or more t and children of another
// namespace, in any order.
var eitherRows = []contentRow{
	{`<t>a</t><o:o><t>a</t></o:o>`, ""},
	{`<t>a</t><o:o/><t>a</t>`, charged},
}

// mixedRows are mixed's contents, below's with w of mixed content.
var mixedRows = []contentRow{
	{`<t>a</t><w>x<t>a</t>y</w>`, ""},
	{`<t>a</t><t>a</t><w>x</w>`, charged},
}

// branchRows are branch's contents, t+ and a child of another namespace, or u.
var branchRows = []contentRow{
	{`<t>a</t><o:o><t>a</t></o:o>`, ""},
	{`<u>a</u>`, ""},
	{`<t>a</t><t>a</t><o:o/>`, charged},
}

// flatRows are flat's contents, one or more t and children of another
// namespace, in any order.
var flatRows = []contentRow{
	{`<t>a</t><o:o><t>a</t></o:o>`, ""},
	{`<t>a</t><o:o/><t>a</t>`, charged},
}

// slotRows are slot's contents, t, then u or a child of another namespace, then
// an optional t.
var slotRows = []contentRow{
	{`<t>a</t><o:o><t>a</t></o:o><t>b</t>`, ""},
	{`<t>a</t><o:o/><t>a</t>`, charged},
}

// referRows are refer's contents, t+, f* and w, whose f and t are neither
// references nor members of the referenced key's node table.
var referRows = []contentRow{
	{`<t>a</t><f>a</f><w><f>b</f></w>`, ""},
	{`<t>a</t><f>a</f><w><t>a</t></w>`, ""},
	{`<t>a</t><f>b</f><w><t>b</t></w>`, charged},
	{`<t>a</t><t>a</t><w/>`, charged},
}

// childRows are child's contents, g+, each of below's under below's unique.
var childRows = []contentRow{
	{`<g><t>a</t><w><t>a</t></w></g>`, ""},
	{`<g><t>a</t><w/></g><g><t>b</t><t>b</t><w/></g>`, charged},
}

// otherRows are other's contents, g+, each of t* and a child of another
// namespace.
var otherRows = []contentRow{
	{`<g><t>a</t><o:o><t>a</t></o:o></g>`, ""},
	{`<g><t>a</t><t>a</t><o:o/></g>`, charged},
}

// idsRows are ids' contents, n+, each keyed by its @id.
var idsRows = []contentRow{
	{`<n id="1"><n id="1"/></n>`, ""},
	{`<n id="1"><n/></n>`, ""},
	{`<n id="1"/><n id="1"/>`, charged},
	{`<n><n id="1"/></n>`, charged},
}

// nilsRows are nils' contents, n+, each nilled or an optional t and any
// children the wildcard takes.
var nilsRows = []contentRow{
	{`<n><t>a</t><t>b</t></n><n><t>b</t></n><n xsi:nil="true"/>`, ""},
	{`<n><t>a</t></n><n><t>a</t><t>b</t></n>`, charged},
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
// element; its rows; letters, the children TestDecodeWords strings together; and
// check, which runs checkEntry on doc and names codec.Decode's outcome on it.
type entry struct {
	local   string
	rows    []contentRow
	letters []string
	check   func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// branches are the codec.WithBranches of each sealed interface, and each
// instantiation of Nillable, the entries reach.
var branches = []codec.Option{
	codec.WithBranches[Alone](AloneT{}, AloneAny{}),
	codec.WithBranches[EitherChoice](EitherChoiceT{}, EitherChoiceAny{}),
	codec.WithBranches[Branch](BranchSequence{}, BranchU{}),
	codec.WithBranches[FlatChoice](FlatChoiceT{}, FlatChoiceAny{}),
	codec.WithBranches[SlotChoice](SlotChoiceU{}, SlotChoiceAny{}),
	codec.WithBranches[Nillable[NilsN, struct{}]](Nilled[NilsN, struct{}]{}, Content[NilsN, struct{}]{}),
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with branches.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, letters ...string) entry {
	return entry{local, rows, letters, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, branches...)
		return checkEntry(t, schema, decode, branches, doc), codecOutcome(err)
	}}
}

// entries are the entries of the constrained declarations of skipkeys.xsd but q,
// in its order.
var entries = []entry{
	entryOf("below", DecodeBelow, belowRows, `<t>a</t>`, `<t>b</t>`, `<w/>`, `<w><t>a</t></w>`, `<w><o:o><t>a</t></o:o></w>`, `<w><t>a</t><t>a</t></w>`),
	entryOf("need", DecodeNeed, needRows, `<n/>`, `<n><t>a</t></n>`, `<n><o:o/></n>`),
	entryOf("may", DecodeMay, mayRows, `<n><t>a</t></n>`, `<n><t>b</t></n>`, `<n><o:o><t>a</t></o:o></n>`),
	entryOf("first", DecodeFirst, firstRows, `<n><t>a</t></n>`, `<n><t>a</t><t>b</t></n>`, `<n><t>b</t><t>a</t></n>`, `<n><o:o/></n>`, `<n><t>c</t><o:o><t>a</t></o:o></n>`),
	entryOf("lone", DecodeLone, loneRows, `<n><t>a</t></n>`, `<n><t>a</t><t>b</t></n>`, `<n><t>b</t><t>a</t></n>`, `<n><o:o/></n>`),
	entryOf("open", DecodeOpen, openRows, `<t>a</t>`, `<t>b</t>`, `<z><t>a</t></z>`),
	entryOf("last", DecodeLast, lastRows, `<t>a</t>`, `<t>b</t>`, `<z><t>a</t></z>`),
	entryOf("wrap", DecodeWrap, wrapRows, `<t>a</t>`, `<z a="1"/>`),
	entryOf("every", DecodeEvery, everyRows, `<t>a</t>`, `<t>b</t>`, `<z><t>a</t></z>`),
	entryOf("alone", DecodeAlone, aloneRows, `<t>a</t>`, `<o:o><t>a</t></o:o>`),
	entryOf("either", DecodeEither, eitherRows, `<t>a</t>`, `<t>b</t>`, `<o:o><t>a</t></o:o>`),
	entryOf("mixed", DecodeMixed, mixedRows, `<t>a</t>`, `<t>b</t>`, `<w>x<t>a</t></w>`, `<w><o:o><t>b</t></o:o>y</w>`),
	entryOf("branch", DecodeBranch, branchRows, `<t>a</t>`, `<t>b</t>`, `<o:o><t>a</t></o:o>`, `<u>a</u>`),
	entryOf("flat", DecodeFlat, flatRows, `<t>a</t>`, `<t>b</t>`, `<o:o><t>a</t></o:o>`),
	entryOf("slot", DecodeSlot, slotRows, `<t>a</t>`, `<t>b</t>`, `<o:o><t>a</t></o:o>`, `<u>a</u>`),
	entryOf("refer", DecodeRefer, referRows, `<t>a</t>`, `<f>a</f>`, `<f>b</f>`, `<w/>`, `<w><t>a</t><t>b</t></w>`, `<w><f>b</f></w>`),
	entryOf("child", DecodeChild, childRows, `<g><t>a</t><w/></g>`, `<g><t>a</t><w><t>a</t></w></g>`, `<g><t>a</t><t>a</t><w/></g>`),
	entryOf("other", DecodeOther, otherRows, `<g><t>a</t><o:o><t>a</t></o:o></g>`, `<g><t>a</t><t>a</t><o:o/></g>`, `<g><o:o/></g>`),
	entryOf("ids", DecodeIds, idsRows, `<n id="1"/>`, `<n id="2"><n id="1"/></n>`, `<n/>`, `<n id="1"><n/></n>`),
	entryOf("nils", DecodeNils, nilsRows, `<n xsi:nil="true"/>`, `<n><t>a</t></n>`, `<n><t>b</t><t>a</t></n>`, `<n><o:o/></n>`),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows: each row's codec outcome is codec.Decode's, each valid document is
// decided to codec.Decode's value and each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for _, row := range e.rows {
			doc := document(e.local, row.content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if decided != (row.codec == "") {
				t.Errorf("%q: %s's entry decides it: %t; the row's outcome is %q", doc, e.local, decided, row.codec)
			}
		}
	}
}

// words returns every string of at most n of letters, "" first.
func words(letters []string, n int) []string {
	all, last := []string{""}, []string{""}
	for range n {
		var next []string
		for _, w := range last {
			for _, l := range letters {
				next = append(next, w+l)
			}
		}
		all, last = append(all, next...), next
	}
	return all
}

// TestDecodeWords holds each entry to codec.Decode over every word of at most
// three of its letters: none decides a document codec.Decode charges, or to
// another value, or leaves undecided one codec.Decode decodes.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		decodes := 0
		for _, word := range words(e.letters, 3) {
			doc := document(e.local, word)
			decided, outcome := e.check(t, schema, doc)
			if outcome != "" {
				continue
			}
			decodes++
			if !decided {
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			}
		}
		t.Logf("%s: codec.Decode decodes %d words", e.local, decodes)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which checkEntry
// accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, row.content))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
