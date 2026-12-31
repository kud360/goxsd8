package childkeys

import (
	"bytes"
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

// parseSchema parses this package's childkeys.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("childkeys.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:childkeys, holds
// content, binding the prefix xsi.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:childkeys" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + local + `>`)
}

// partial is codec's outcome on content outside a type's content model.
const partial = "cvc-complex-content"

// charged is codec's outcome on a document a unique, a key or a keyref charges.
const charged = "cvc-identity-constraint"

// twoRows are two's contents, g+, each keyed apart: the first fails where the
// two g share one set of key-sequences, and the second where only the first g is
// tested.
var twoRows = []contentRow{
	{`<g><t>1</t><t>2</t></g><g><t>1</t></g>`, ""},
	{`<g><t>1</t></g><g><t>1</t><t>1</t></g>`, charged},
	{`<g/>`, ""},
	{``, partial},
}

// attrsRows are attrs' contents, a key over t and its optional @a, one absent
// charged by cvc-identity-constraint clause 4.2.1.
var attrsRows = []contentRow{
	{`<g><t a="1"/></g><g><t a="1"/></g>`, ""},
	{`<g><t a="1"/></g><g><t/></g>`, charged},
	{`<g><t a="1">x</t><t a="1">y</t></g>`, ""},
	{`<g><t a="1">x</t><t a="1">x</t></g>`, charged},
}

// pairsRows are pairs' contents, a unique over @a and @b, a t with one absent no
// member.
var pairsRows = []contentRow{
	{`<g><t a="1" b="2"/><t a="1" b="3"/></g><g><t a="1" b="2"/></g>`, ""},
	{`<g><t a="1" b="2"/><t a="1" b="2"/></g>`, charged},
	{`<g><t a="1"/><t a="1"/></g>`, ""},
}

// nestRows are nest's contents, g keyed over its own t and each h in it over
// that h's.
var nestRows = []contentRow{
	{`<g><t>1</t><h><t>1</t></h><h><t>1</t></h></g><g><t>1</t></g>`, ""},
	{`<g><t>1</t><h><t>1</t><t>1</t></h></g>`, charged},
	{`<g><t>1</t><t>1</t><h><t>1</t></h></g>`, charged},
}

// sharedRows are shared's and sharedkey's contents, g, h and p of one type of
// which p is under no constraint: the first fails where that type's own decode
// function makes the test, and the second where h's reference to g's makes none.
var sharedRows = []contentRow{
	{`<g><t>1</t></g><h><t>1</t></h><p><t>1</t><t>1</t></p>`, ""},
	{`<g><t>1</t></g><h><t>1</t><t>1</t></h>`, charged},
	{`<g><t>1</t><t>1</t></g>`, charged},
}

// mRows are m's contents, one constrained g.
var mRows = []contentRow{
	{`<g><t>1</t></g>`, ""},
	{`<g><t>1</t><t>1</t></g>`, charged},
}

// matchRows are match's contents, one child a strict wildcard admits, m its one
// match, whose g is constrained.
var matchRows = []contentRow{
	{`<m><g><t>1</t></g></m>`, ""},
	{`<m><g><t>1</t><t>1</t></g></m>`, charged},
}

// amongRows are among's contents, t and then what match holds.
var amongRows = []contentRow{
	{`<t>1</t><m><g><t>1</t></g></m>`, ""},
	{`<t>1</t><m><g><t>1</t><t>1</t></g></m>`, charged},
}

// substRows are subst's contents, h+, whose group's member gem is constrained
// where h is not (cvc-elt clause 6 reads the declaration a child names).
var substRows = []contentRow{
	{`<gem><t>1</t></gem>`, ""},
	{`<h><t>1</t><t>1</t></h>`, ""},
	{`<gem><t>1</t></gem><gem><t>1</t></gem>`, ""},
	{`<gem><t>1</t><t>1</t></gem>`, charged},
}

// nilsRows are nils' contents, a nillable g keyed over itself by @a, nilled or
// not.
var nilsRows = []contentRow{
	{`<g xsi:nil="true" a="1"/><g a="1"><t>1</t></g>`, ""},
	{`<g xsi:nil="true"/>`, charged},
	{`<g><t>1</t></g>`, charged},
}

// deepRows are deep's contents, a unique over a t two nested types below g's
// own.
var deepRows = []contentRow{
	{`<g><a><b><t>1</t></b></a><a><b><t>2</t></b><b/></a></g><g><a><b><t>1</t></b></a></g>`, ""},
	{`<g><a><b><t>1</t></b></a><a><b/><b><t>1</t></b></a></g>`, charged},
}

// recRows are rec's contents, g? then an s of rec's own type, each g apart.
var recRows = []contentRow{
	{`<g><t>1</t></g><s><g><t>1</t></g><s><g><t>1</t><t>2</t></g></s></s>`, ""},
	{`<s><s><g><t>1</t><t>1</t></g></s></s>`, charged},
	{`<g><t>1</t><t>1</t></g><s/>`, charged},
}

// tabledRows are tabled's contents, a w its {type table} gives the type holding
// a constrained g where its k is g.
var tabledRows = []contentRow{
	{`<w><t>1</t></w>`, ""},
	{`<w k="g"><t>1</t><g><t>1</t></g></w>`, ""},
	{`<w k="g"><t>1</t><g><t>1</t><t>1</t></g></w>`, charged},
}

// everyRows are every's contents, an all of g+ and t?, in any order.
var everyRows = []contentRow{
	{`<g><t>1</t></g><t>1</t><g><t>1</t></g>`, ""},
	{`<g><t>1</t></g><t>1</t><g><t>1</t><t>1</t></g>`, charged},
}

// aloneRows are alone's contents, g | t.
var aloneRows = []contentRow{
	{`<g><t>1</t></g>`, ""},
	{`<t>1</t>`, ""},
	{`<g><t>1</t><t>1</t></g>`, charged},
}

// heldRows are held's contents, (t, g?)+.
var heldRows = []contentRow{
	{`<t>1</t><g><t>1</t></g><t>1</t><g><t>1</t></g>`, ""},
	{`<t>1</t><t>1</t><g><t>1</t><t>1</t></g>`, charged},
}

// flatRows are flat's contents, (g{1,2} | u)+.
var flatRows = []contentRow{
	{`<u>1</u><g><t>1</t></g><g><t>1</t></g>`, ""},
	{`<g><t>1</t></g><u>1</u><g><t>1</t><t>1</t></g>`, charged},
}

// slotRows are slot's contents, u, (t, g?)+.
var slotRows = []contentRow{
	{`<u>1</u><t>1</t><g><t>1</t></g><t>1</t><g><t>1</t></g>`, ""},
	{`<u>1</u><t>1</t><g><t>1</t></g><t>1</t><g><t>1</t><t>1</t></g>`, charged},
	{`<u>1</u><t>1</t><t>1</t><g><t>1</t><t>1</t></g>`, charged},
}

// mixedRows are mixed's contents, g+ among character data.
var mixedRows = []contentRow{
	{`p<g><t>1</t></g>q<g><t>1</t></g>r`, ""},
	{`p<g><t>1</t></g>q<g><t>1</t><t>1</t></g>r`, charged},
}

// refRows are ref's contents, leafref{1,2} by <element ref>.
var refRows = []contentRow{
	{`<leafref><t>1</t></leafref><leafref><t>1</t></leafref>`, ""},
	{`<leafref><t>1</t></leafref><leafref><t>1</t><t>1</t></leafref>`, charged},
}

// innerRows are inner's contents, g+ of h*, i* and j*, whose constraints g's own
// decode function tests: h's keyref to h's key (clause 4.3), i's key, a member
// of which no t has a node of (clause 4.2.1), and j's unique, a member of which
// two t give two (clause 3).
var innerRows = []contentRow{
	{`<g><h><t>1</t><f>1</f></h><h><t>2</t><f>2</f><f>2</f></h><i/><j><t>1</t></j><j/></g>`, ""},
	{`<g><h><t>1</t></h><h><t>2</t><f>1</f></h></g>`, charged},
	{`<g><h><f>1</f></h></g>`, charged},
	{`<g><h><t>1</t><t>1</t></h></g>`, charged},
	{`<g><i><t>1</t></i></g>`, charged},
	{`<g><j><t>1</t><t>2</t></j></g>`, charged},
}

// ownRows are own's contents, t* keyed and f* referring to them beside g*, each
// g under another key, whose key-sequences no f refers to.
var ownRows = []contentRow{
	{`<t>1</t><g><t>1</t></g><g><t>1</t></g><f>1</f>`, ""},
	{`<t>1</t><g><t>2</t></g><f>2</f>`, charged},
	{`<t>1</t><g><t>2</t><t>2</t></g><f>1</f>`, charged},
}

// byrefRows are byref's contents, t* and g*, whose t the one key is over in each
// element apart, the ancestor's own qualified node set none of the g's
// (cvc-identity-constraint clause 4.2.2).
var byrefRows = []contentRow{
	{`<t>1</t><g><t>1</t></g><g><t>1</t></g>`, ""},
	{`<t>1</t><t>1</t><g><t>1</t></g>`, charged},
	{`<t>1</t><g><t>1</t><t>1</t></g>`, charged},
}

// leavesRows are leaves' contents, s* then v*, every s charged (clause 4.3) and
// each v without @a (clause 4.2.1).
var leavesRows = []contentRow{
	{`<v a="1">x</v><v a="1">x</v>`, ""},
	{``, ""},
	{`<s>1</s>`, charged},
	{`<v a="1"/><v/>`, charged},
}

// appRows are app's contents, i+, each under a unique over itself.
var appRows = []contentRow{
	{`<i>1</i><i>1</i>`, ""},
	{``, partial},
}

// besideRows are beside's contents, an all of g+ and a wildcard whose match is
// m, in any order, the g of the all and that of m each under a unique.
var besideRows = []contentRow{
	{`<g><t>1</t></g><m><g><t>1</t></g></m><g><t>1</t></g>`, ""},
	{`<m><g><t>1</t></g></m><g><t>1</t></g><g><t>1</t><t>1</t></g>`, charged},
	{`<g><t>1</t></g><m><g><t>1</t><t>1</t></g></m>`, charged},
}

// numbersRows are numbers' contents, two's with a t of xs:decimal: the first
// fails where the two g share one set of key-sequences, and where a key is
// rounded; the second where only the first g is tested, and where a key is the t
// as the Reader reports it.
var numbersRows = []contentRow{
	{`<g><t>1</t><t>1.00000000000000000000000000001</t></g><g><t>1.0</t></g>`, ""},
	{`<g><t>1</t></g><g><t>1.0</t><t>1</t></g>`, charged},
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
	codec.WithBranches[SharedChoice](SharedChoiceG{}, SharedChoiceH{}, SharedChoiceP{}),
	codec.WithBranches[SharedkeyChoice](SharedkeyChoiceG{}, SharedkeyChoiceH{}, SharedkeyChoiceP{}),
	codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupGem{}),
	codec.WithBranches[W](WTabGT{}, WTabT{}),
	codec.WithBranches[Alone](AloneG{}, AloneT{}),
	codec.WithBranches[FlatChoice](FlatChoiceG{}, FlatChoiceU{}),
	codec.WithBranches[Nillable[NilsG, NilsGAttributes]](Nilled[NilsG, NilsGAttributes]{}, Content[NilsG, NilsGAttributes]{}),
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with branches.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, letters ...string) entry {
	return entry{local, rows, letters, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, branches...)
		return checkEntry(t, schema, decode, branches, doc), codecOutcome(err)
	}}
}

// entries are the entries of the declarations of childkeys.xsd that hold a
// constrained child, in its order.
var entries = []entry{
	entryOf("two", DecodeTwo, twoRows, `<g><t>1</t></g>`, `<g><t>1</t><t>2</t></g>`, `<g><t>2</t><t>2</t></g>`, `<g/>`),
	entryOf("attrs", DecodeAttrs, attrsRows, `<g><t a="1"/></g>`, `<g><t a="1"/><t a="2"/></g>`, `<g><t a="1"/><t a="1"/></g>`, `<g><t/></g>`),
	entryOf("pairs", DecodePairs, pairsRows, `<g><t a="1" b="2"/></g>`, `<g><t a="1" b="2"/><t a="1" b="2"/></g>`, `<g><t b="1"/><t b="1"/></g>`),
	entryOf("nest", DecodeNest, nestRows, `<g><t>1</t><h><t>1</t></h></g>`, `<g><h><t>1</t></h><h><t>1</t></h></g>`, `<g><h><t>1</t><t>1</t></h></g>`, `<g><t>2</t><t>2</t></g>`),
	entryOf("shared", DecodeShared, sharedRows, sharedLetters...),
	entryOf("sharedkey", DecodeSharedkey, sharedRows, sharedLetters...),
	entryOf("m", DecodeM, mRows),
	entryOf("match", DecodeMatch, matchRows, `<m><g><t>1</t></g></m>`, `<m><g><t>1</t><t>1</t></g></m>`),
	entryOf("among", DecodeAmong, amongRows, `<t>1</t>`, `<m><g><t>1</t></g></m>`, `<m><g><t>1</t><t>1</t></g></m>`),
	entryOf("subst", DecodeSubst, substRows, `<h><t>1</t><t>1</t></h>`, `<gem><t>1</t></gem>`, `<gem><t>1</t><t>1</t></gem>`),
	entryOf("nils", DecodeNils, nilsRows, `<g xsi:nil="true" a="1"/>`, `<g xsi:nil="true"/>`, `<g a="1"><t>1</t></g>`, `<g><t>1</t></g>`),
	entryOf("deep", DecodeDeep, deepRows, `<g><a><b><t>1</t></b></a></g>`, `<g><a><b><t>1</t></b><b><t>1</t></b></a></g>`, `<g><a/><a><b/></a></g>`),
	entryOf("rec", DecodeRec, recRows, `<g><t>1</t></g>`, `<s><g><t>1</t></g></s>`, `<s><g><t>1</t><t>1</t></g></s>`),
	entryOf("tabled", DecodeTabled, tabledRows, `<w><t>1</t></w>`, `<w k="g"><t>1</t><g><t>1</t></g></w>`, `<w k="g"><t>1</t><g><t>1</t><t>1</t></g></w>`),
	entryOf("every", DecodeEvery, everyRows, `<t>1</t>`, `<g><t>1</t></g>`, `<g><t>1</t><t>1</t></g>`),
	entryOf("alone", DecodeAlone, aloneRows, `<t>1</t>`, `<g><t>1</t></g>`, `<g><t>1</t><t>1</t></g>`),
	entryOf("held", DecodeHeld, heldRows, `<t>1</t>`, `<g><t>1</t></g>`, `<g><t>1</t><t>1</t></g>`),
	entryOf("flat", DecodeFlat, flatRows, `<g><t>1</t></g>`, `<g><t>1</t><t>1</t></g>`, `<u>1</u>`),
	entryOf("slot", DecodeSlot, slotRows, `<u>1</u>`, `<t>1</t>`, `<g><t>1</t></g>`, `<g><t>1</t><t>1</t></g>`),
	entryOf("mixed", DecodeMixed, mixedRows, `p`, `<g><t>1</t></g>`, `<g><t>1</t><t>1</t></g>`),
	entryOf("ref", DecodeRef, refRows, `<leafref><t>1</t></leafref>`, `<leafref><t>1</t><t>1</t></leafref>`),
	entryOf("inner", DecodeInner, innerRows, `<g><h><t>1</t><f>1</f></h></g>`, `<g><h><t>1</t></h><h><f>1</f></h></g>`, `<g><i/><j><t>1</t></j></g>`, `<g><j><t>1</t><t>2</t></j></g>`),
	entryOf("own", DecodeOwn, ownRows, `<t>1</t>`, `<g><t>1</t></g>`, `<g><t>2</t></g>`, `<f>1</f>`),
	entryOf("byref", DecodeByref, byrefRows, `<t>1</t>`, `<g><t>1</t></g>`, `<g><t>1</t><t>1</t></g>`),
	entryOf("leaves", DecodeLeaves, leavesRows, `<s>1</s>`, `<v a="1">x</v>`, `<v>x</v>`),
	entryOf("app", DecodeApp, appRows, `<i>1</i>`, `<i/>`),
	entryOf("beside", DecodeBeside, besideRows, `<g><t>1</t></g>`, `<g><t>1</t><t>1</t></g>`, `<m><g><t>1</t></g></m>`, `<m><g><t>1</t><t>1</t></g></m>`),
	entryOf("numbers", DecodeNumbers, numbersRows, `<g><t>1</t><t>1.0</t></g>`, `<g><t>1.0</t></g>`, `<g><t>01</t><t>2</t></g>`, `<g/>`),
}

// sharedLetters are the letters of shared's and sharedkey's words.
var sharedLetters = []string{`<g><t>1</t></g>`, `<h><t>1</t></h>`, `<h><t>1</t><t>1</t></h>`, `<p><t>1</t><t>1</t></p>`}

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

// TestAppendApp holds AppendApp to codec.Append on values of App, two children
// of one value among them, which app.i, over each i itself, does not charge.
func TestAppendApp(t *testing.T) {
	schema := parseSchema(t)
	k := "v"
	for _, v := range []App{{I: []string{"a"}}, {I: []string{"a", "a"}}, {K: &k, I: []string{"", "a&b", "a"}}} {
		got, err := AppendApp(nil, v)
		if err != nil {
			t.Fatalf("AppendApp(%+v): %v", v, err)
		}
		want, err := codec.Append(nil, schema, strict.New(), xsd.QName{Space: "urn:childkeys", Local: "app"}, v)
		if err != nil {
			t.Fatalf("codec.Append(%+v): %v", v, err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("AppendApp(%+v) = %q, codec.Append gives %q", v, got, want)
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
// another value, or leaves undecided one codec.Decode decodes. It passes over
// m, whose documents are match's children.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		if e.letters == nil {
			continue
		}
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
		if decodes == 0 {
			t.Errorf("%s: codec.Decode decodes none of its words", e.local)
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
