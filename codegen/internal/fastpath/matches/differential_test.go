package matches

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's matches.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("matches.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// contentRow is one content TestDecode compares an entry and codec.Decode on,
// inside a document element of the entry's declaration, and codec.Decode's
// outcome on that document, as codecOutcome names it: "" for a valid one, and
// otherwise the rule of codec's first violation.
type contentRow struct {
	content, codec string
}

// document is the document whose element is local, holding content, the prefixes
// xsi and u bound and ENTITY pic declared unparsed.
func document(local, content string) []byte {
	return []byte(`<!DOCTYPE ` + local + ` [<!NOTATION gif SYSTEM "gif"><!ENTITY pic SYSTEM "p.gif" NDATA gif>]><` + local +
		` xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:u="urn:u">` + content + `</` + local + `>`)
}

// childRows are contents of one child naming a match, or a declaration that is
// none, which every entry but wt's decides alike, whatever its wildcard, but for
// ID and IDREF values of its own.
var childRows = []contentRow{
	{`<e><p>1</p><q>true</q></e>`, ""},
	{`<s>1</s>`, ""},
	// White space, a comment, a processing instruction and a CDATA section among
	// the leaves and in one: the field holds each run of text and none of the
	// rest.
	{"<e>\n <p> 1 </p><!--c-->\n<?pi x?> <q>tr<![CDATA[ue]]></q>\n</e>", ""},
	// Namespace bindings of the child's own and of a leaf's, and an attribute
	// admitted on any element.
	{`<e xmlns:w="urn:w" xsi:schemaLocation="urn:u u.xsd"><p xmlns="">1</p><q xmlns:x="urn:x">1</q></e>`, ""},
	{`<mx>a<p>1</p>b<q>1</q>c</mx>`, ""},
	{`<at k="1"/>`, ""},
	{`<at k="1" d="2"/>`, ""},
	{`<sc k="1"> 5 </sc>`, ""},
	// A prefix the document element binds, read under the leaf's own bindings.
	{`<qn><n>u:x</n></qn>`, ""},
	{`<en><n>pic</n></en>`, ""},
	{`<nl><p>1</p><q>1</q></nl>`, ""},
	{`<lx u:k="v" k="w"><p>1</p></lx>`, ""},
	{`<i i="a"><p>1</p></i>`, ""},
	{`<twoid><z i="a"/><z i="b"/><z/></twoid>`, ""},
	{`<r/>`, ""},
	// An all's leaves in either order.
	{`<al><p>1</p><q>1</q></al>`, ""},
	{`<al><q>1</q><p>1</p></al>`, ""},
	// A match holding a match, through every shape of wildcard.
	{`<rep><s>1</s><rep><e><p>1</p><q>1</q></e></rep></rep>`, ""},
	{`<mrep>a<e><p>1</p><q>1</q></e>b<a>1</a>c</mrep>`, ""},
	{`<laxrep><zz k="1">x<yy/></zz><e><p>1</p><q>1</q></e></laxrep>`, ""},
	{`<self><self/><self><e><p>1</p><q>1</q></e></self></self>`, ""},
	{`<wrap><laxwrap><e><p>1</p><q>1</q></e></laxwrap></wrap>`, ""},
	{`<whole><v><beside><a>1</a><e><p>1</p><q>1</q></e></beside></v></whole>`, ""},
	{`<open><e><p>1</p><q>1</q></e><a>1</a><laxopen><a>1</a><s>1</s><at k="1"/></laxopen></open>`, ""},
	// A sequence's leaves out of order, one missing, one a leaf's type rejects, an attribute
	// and text no such type admits, and the same below a second match: holdMatch
	// holding a child whatever its match answers decides each.
	{`<e><q>true</q><p>1</p></e>`, "cvc-complex-content"},
	{`<e><p>1</p></e>`, "cvc-complex-content"},
	{`<al><q>1</q></al>`, "cvc-complex-content"},
	{`<e><p>x</p><q>true</q></e>`, "cvc-type"},
	{`<e k="1"><p>1</p><q>1</q></e>`, "cvc-complex-type"},
	{`<e>x<p>1</p><q>1</q></e>`, "cvc-complex-type"},
	{`<mx>a<p>x</p></mx>`, "cvc-type"},
	{`<at/>`, "cvc-complex-type"},
	{`<at k="1" d="x"/>`, "cvc-attribute"},
	{`<sc>x</sc>`, "cvc-complex-type"},
	{`<qn><n>nope:x</n></qn>`, "cvc-type"},
	{`<en><n>nope</n></en>`, "cvc-type"},
	{`<self><self><e><p>x</p><q>1</q></e></self></self>`, "cvc-type"},
	{`<rep/>`, "cvc-complex-content"},
	// Declarations that are no match: of a type with an assertion no DecodeN
	// evaluates, with a unique, a fixed value or a {type table}, or {abstract}.
	// Admitting uq as one, its unique unread, decides its row, and dropping the
	// decline of as's assertion the row of as.
	{`<as><p>1</p></as>`, "cvc-assertion"},
	{`<uq><x k="1"/><x k="1"/></uq>`, "cvc-identity-constraint"},
	{`<fs>8</fs>`, "cvc-elt"},
	{`<ab><p>1</p><q>1</q></ab>`, "cvc-elt"},
	{`<tt k="1"><p>1</p><q>1</q></tt>`, "cvc-type"},
	{`<e xsi:nil="false"><p>1</p><q>1</q></e>`, "cvc-elt"},
	{`<e xsi:type="nope"><p>1</p><q>1</q></e>`, "cvc-attribute"},
	// ID values on two elements of one child, and a reference to none: deciding a
	// match against a table of its own decides the second, and a wrapper whose
	// table is not asked at the end of the document that one alone.
	{`<twoid><z i="a"/><z i="a"/></twoid>`, "cvc-id"},
	{`<r r="a"/>`, "cvc-id"},
}

// childHeld are contents of one child codec.Decode decodes and every entry but
// wt's leaves undecided: one naming a declaration that is no match, one nilled or
// carrying xsi:nil or xsi:type, and one holding, in content laxly assessed, an
// element a declaration that is a match governs.
var childHeld = []string{
	`<as><p>4</p></as>`,
	`<uq><x k="1"/><x k="2"/></uq>`,
	`<fs>7</fs>`,
	`<tt><p>1</p><q>1</q></tt>`,
	`<nl xsi:nil="true"/>`,
	`<nl xsi:nil="false"><p>1</p><q>1</q></nl>`,
	`<e xsi:type="E"><p>1</p><q>1</q></e>`,
	`<laxrep><zz><e><p>1</p><q>1</q></e></zz></laxrep>`,
}

// repRows are rep's contents of several children, or of ID values that meet
// across them: each child is decided once against the one table of the document,
// whichever of a complexMatch's own attributes, its child's and a leafMatch's
// content holds the value.
var repRows = []contentRow{
	{`<e><p>1</p><q>true</q></e><s>1</s><e><p>2</p><q>0</q></e>`, ""},
	{`<i i="a"><p>1</p></i><i i="b"><p>2</p></i>`, ""},
	{`<i i="a"><p>1</p></i><lid>b</lid>`, ""},
	{`<lid>b</lid><i i="a"><p>1</p></i>`, ""},
	{`<r r="a"/><i i="a"><p>1</p></i>`, ""},
	{`<self><i i="a"><p>1</p></i></self><r r="a"/>`, ""},
	{`<rep><lid>a</lid><lid>a</lid></rep><r r="a"/>`, ""},
	// Two elements bound by one value (cvc-id clause 2), and a reference to none
	// of those: deciding each match against a table of its own decides each but
	// the last, of no ID value.
	{`<i i="a"><p>1</p></i><i i="a"><p>2</p></i>`, "cvc-id"},
	{`<i i="a"><p>1</p></i><lid>a</lid>`, "cvc-id"},
	{`<lid>a</lid><i i="a"><p>1</p></i>`, "cvc-id"},
	{`<self><i i="a"><p>1</p></i></self><twoid><z i="a"/></twoid>`, "cvc-id"},
	{`<rep><lid>a</lid></rep><lid>a</lid>`, "cvc-id"},
	{`<i i="a"><p>1</p></i><r r="b"/>`, "cvc-id"},
	{`<e><p>1</p><q>1</q></e><e><q>1</q><p>1</p></e>`, "cvc-complex-content"},
}

// mrepRows are mrep's contents with text in every gap, which each child's Tail
// and the document element's Text hold.
var mrepRows = []contentRow{
	{`w<e><p>1</p><q>1</q></e>x<a>1</a>y<mx>a<p>1</p>b</mx>z`, ""},
	{`w<e><p>1</p><q>x</q></e>z`, "cvc-type"},
}

// wtRows are wt's contents, one child of any name, strict: e, whose locally
// declared type is its own; mx, which has none; and t, which has the unrelated C
// (cvc-complex-type clause 5): asking locallyAdmits of no complexMatch decides
// it.
var wtRows = []contentRow{
	{`<e><p>1</p><q>1</q></e>`, ""},
	{`<mx>a<p>1</p>b</mx>`, ""},
	{`<t><p>1</p></t>`, "cvc-complex-type"},
	{`<t><c>1</c></t>`, "cvc-complex-type"},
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
// element; ahead and behind, what stands around a child in a document of
// childRows and childHeld, whose rows it runs where children is true; its own
// rows; and check, which runs checkEntry on doc and names codec.Decode's outcome
// on it.
type entry struct {
	local, ahead, behind string
	children             bool
	rows                 []contentRow
	check                func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with options.
func entryOf[T any](local, ahead, behind string, decode func([]byte) (T, error), children bool, rows []contentRow, options ...codec.Option) entry {
	return entry{local, ahead, behind, children, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// entries are the entries of the declarations that hold a wildcard, in
// matches.xsd's order.
var entries = []entry{
	entryOf("rep", "", "", DecodeRep, true, repRows, codec.WithBranches[RepChoice](RepChoiceAny{})),
	entryOf("mrep", "w", "z", DecodeMrep, true, mrepRows, codec.WithBranches[MrepChoice](MrepChoiceAny{}, MrepChoiceA{})),
	entryOf("laxrep", "", "", DecodeLaxrep, true, nil, codec.WithBranches[LaxrepChoice](LaxrepChoiceAny{})),
	entryOf("self", "", "", DecodeSelf, true, repRows),
	entryOf("wrap", " ", " ", DecodeWrap, true, nil),
	entryOf("laxwrap", "", "", DecodeLaxwrap, true, nil),
	entryOf("whole", "<v>", "</v>", DecodeWhole, true, nil),
	entryOf("beside", "<a>1</a>", "", DecodeBeside, true, nil),
	entryOf("open", "", "<a>1</a>", DecodeOpen, true, nil),
	entryOf("laxopen", "<a>1</a>", "", DecodeLaxopen, true, nil),
	entryOf("wt", "", "", DecodeWt, false, wtRows),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows and, but for wt's, childRows and childHeld: each row's codec outcome is
// codec.Decode's, each valid document is decided to codec.Decode's value and each
// invalid one undecided, and each held content is one codec.Decode decodes and
// the entry leaves undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		check := func(content, codec string, decides bool) {
			t.Helper()
			doc := document(e.local, content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, codec)
			}
			if decided != decides {
				t.Errorf("%q: %s's entry decides it: %t, want %t", doc, e.local, decided, decides)
			}
		}
		for _, row := range e.rows {
			check(row.content, row.codec, row.codec == "")
		}
		if !e.children {
			continue
		}
		for _, row := range childRows {
			check(e.ahead+row.content+e.behind, row.codec, row.codec == "")
		}
		for _, content := range childHeld {
			check(e.ahead+content+e.behind, "", false)
		}
	}
}

// letters are the children TestDecodeWords strings together, alone or in a self
// or a wrap: matches' valid and invalid ones, ID values that meet, declarations
// that are no match, and a name none has.
var letters = []string{`<a>1</a>`, `<s>1</s>`, `<e><p>1</p><q>1</q></e>`, `<e><q>1</q><p>1</p></e>`, `<mx>a<p>1</p>b</mx>`, `<i i="a"><p>1</p></i>`, `<lid>a</lid>`, `<r r="a"/>`, `<as><p>1</p></as>`, `<uq><x k="1"/><x k="1"/></uq>`, `<zz/>`}

// TestDecodeWords holds each entry to checkEntry over every word of at most two
// letters, each letter alone or in a match that holds it: none decides a
// document codec.Decode charges, or to another value.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	var nested []string
	for _, l := range letters {
		nested = append(nested, l, "<self>"+l+"</self>", "<wrap>"+l+"</wrap>")
	}
	for _, e := range entries {
		for _, first := range nested {
			e.check(t, schema, document(e.local, e.ahead+first+e.behind))
			for _, second := range nested {
				e.check(t, schema, document(e.local, e.ahead+first+second+e.behind))
			}
		}
	}
}

// nestedSelf is a document of depth self elements, each but the last holding the
// next alone.
func nestedSelf(depth int) []byte {
	return []byte(strings.Repeat("<self>", depth) + strings.Repeat("</self>", depth))
}

// TestDecodeSelfNesting pins that DecodeSelf records and holds a child once,
// however deep the matches in it nest: its allocations at twice the depth are at
// most three times as many. Dropping holdMatch's test that its reader is a replay
// already, so that each level records and holds what the level around it does,
// makes them about four times.
func TestDecodeSelfNesting(t *testing.T) {
	const depth = 200
	allocations := func(depth int) float64 {
		doc := nestedSelf(depth)
		return testing.AllocsPerRun(5, func() {
			if _, err := DecodeSelf(doc); err != nil {
				t.Fatalf("DecodeSelf at depth %d: %v", depth, err)
			}
		})
	}
	if once, twice := allocations(depth), allocations(2*depth); twice > 3*once {
		t.Errorf("DecodeSelf allocates %.0f times at depth %d and %.0f at %d, want at most three times as many", once, depth, twice, 2*depth)
	}
	schema := parseSchema(t)
	if !checkEntry(t, schema, DecodeSelf, nil, nestedSelf(depth)) {
		t.Errorf("DecodeSelf leaves %d nested self elements undecided", depth)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows and from childRows and childHeld in it; an entry leaves a document of
// another root undecided, which checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, row.content))
		}
		if !e.children {
			continue
		}
		for _, row := range childRows {
			f.Add(document(e.local, e.ahead+row.content+e.behind))
		}
		for _, content := range childHeld {
			f.Add(document(e.local, e.ahead+content+e.behind))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
