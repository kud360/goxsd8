package noparticles

import (
	"errors"
	"reflect"
	"strconv"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's noparticles.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("noparticles.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:noparticles, carries
// attributes, their source led by a space, "" for none, and holds content,
// binding the prefix q to a namespace no schema names and the prefix xsi.
func document(local, attributes, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:noparticles" xmlns:q="urn:q" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"` + attributes + `>` + content + `</` + local + `>`)
}

// closedRows are the contents of a document element of element-only content of no
// particle, no child and no character but white space valid there.
var closedRows = []contentRow{
	{``, ""},
	// The next two are undecided where the type is read as of empty content
	// (cvc-complex-type clause 1.1, not 1.3).
	{` `, ""},
	{"\n<!--c-->\t<?p i?>&#32;", ""},
	{`x`, "cvc-complex-type"},
	// The next two are decided, of a type with a child of maxOccurs 0, where
	// it is read as an optional one.
	{`<b>1</b>`, "cvc-complex-content"},
	{` <b>1</b> `, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{`<q:w/>`, "cvc-complex-content"},
}

// openTextRows are the contents of a document element of mixed content of no
// particle, all character data valid there and no child.
var openTextRows = []contentRow{
	{``, ""},
	{` `, ""},
	{`x`, ""},
	{`x<!--c-->y`, ""},
	{`x<?p i?>y<![CDATA[<s>]]>&amp;z`, ""},
	{`x<b/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{`x<b>1</b>y`, "cvc-complex-content"},
	{`<q:w/>`, "cvc-complex-content"},
}

// nestRows are nest's contents, n+ of element-only content of no particle and an
// optional k, and deepRows deep's, u of them.
var nestRows = []contentRow{
	{`<n></n>`, ""},
	{`<n> </n>`, ""},
	{` <n k="1"/> <n>&#10;</n>`, ""},
	{`<n>x</n>`, "cvc-complex-type"},
	{`<n><b>1</b></n>`, "cvc-complex-content"},
	{`<n/><n><n/></n>`, "cvc-complex-content"},
	{`<n k="v"/>`, "cvc-attribute"},
	{``, "cvc-complex-content"},
}
var deepRows = []contentRow{
	{`<u><n></n></u>`, ""},
	{`<u><n k="1"> </n><n/></u>`, ""},
	{`<u><n>x</n></u>`, "cvc-complex-type"},
	{`<u><n><b>1</b></n></u>`, "cvc-complex-content"},
	{`<u></u>`, "cvc-complex-content"},
}

// nestRunsRows are nestRuns' contents, n+ and t?, each of a content particle to
// the empty sequence that repeats.
var nestRunsRows = []contentRow{
	{`<n></n>`, ""},
	{`<n> </n><n/><t> </t>`, ""},
	{`<n>x</n>`, "cvc-complex-type"},
	{`<n><b>1</b></n>`, "cvc-complex-content"},
	{`<n/><t><b>1</b></t>`, "cvc-complex-content"},
}

// nestBareRows are nestBare's contents, n+ of mixed content of no particle, in
// element-only content, and mixedNestRows mixedNest's, the same in mixed content.
var nestBareRows = []contentRow{
	{`<n>x</n><n/>`, ""},
	{`<n k="1"> </n>`, ""},
	{`<n>x<!--c-->y</n>`, ""},
	// Decided where nestBare's own type is read as mixed.
	{`x<n/>`, "cvc-complex-type"},
	{`<n>x<b/></n>`, "cvc-complex-content"},
}
var mixedNestRows = []contentRow{
	{`p<n>x</n>q<n/>r`, ""},
	{`<n/>`, ""},
	{`p`, "cvc-complex-content"},
	{`p<n>x<b/></n>q`, "cvc-complex-content"},
}

// nilledRows are the contents of a nilled document element.
var nilledRows = []contentRow{
	{``, ""},
	{`<!--c-->`, ""},
	{` `, "cvc-elt"},
	{`x`, "cvc-elt"},
	{`<b>1</b>`, "cvc-elt"},
}

// nilNestRows are nilNest's contents, nillable n+ of element-only and m? of mixed
// content of no particle: nilled and empty, each decided, hold different arms.
var nilNestRows = []contentRow{
	{`<n xsi:nil="true"/><n/><n> </n><n k="1" xsi:nil="1"/>`, ""},
	{`<n/><m xsi:nil="true"/>`, ""},
	{`<n/><m>x</m>`, ""},
	{`<n xsi:nil="true"> </n>`, "cvc-elt"},
	{`<n/><m xsi:nil="true">x</m>`, "cvc-elt"},
	{`<n>x</n>`, "cvc-complex-type"},
}

// oFreeRows are the contents of an element-only document element whose {open
// content} takes children of ##other, of either {mode}, which no particle stands
// beside to tell apart, and oMixedRows those of a mixed one.
var oFreeRows = []contentRow{
	{``, ""},
	{` `, ""},
	{`<q:w/><q:x k="v">t</q:x>`, ""},
	// The next two are decided where the {wildcard} is read as one of every
	// name.
	{`<z/>`, "cvc-complex-content"},
	{`<q:w/><z/>`, "cvc-complex-content"},
	// The next two are decided where the type is read as mixed.
	{`x`, "cvc-complex-type"},
	{`<q:w/>x`, "cvc-complex-type"},
}
var oMixedRows = []contentRow{
	{``, ""},
	{`x`, ""},
	{`x<q:w/>y<q:x>t</q:x>z`, ""},
	{`x<w xmlns="urn:o"/>y`, ""},
	{`x<z/>y`, "cvc-complex-content"},
	{`x<q:w/>y<z/>`, "cvc-complex-content"},
}

// oNestRows are oNest's contents, f? and e? of an element-only type and g? and h?
// of a mixed one, each of an {open content} alone.
var oNestRows = []contentRow{
	{`<f/><e/><g/><h/>`, ""},
	{`<f><q:w/><q:x/></f><e> <q:w/><q:x/></e><g>x<q:w/>y<q:x/>z</g><h>x<q:w/>y<q:x/>z</h>`, ""},
	{`<f><z/></f>`, "cvc-complex-content"},
	{`<e><z/></e>`, "cvc-complex-content"},
	{`<g><z/></g>`, "cvc-complex-content"},
	{`<h><z/></h>`, "cvc-complex-content"},
	{`<f>x</f>`, "cvc-complex-type"},
	{`<e>x</e>`, "cvc-complex-type"},
}

// skipOpenRows are skipOpen's contents, children of any name, skip.
var skipOpenRows = []contentRow{
	{``, ""},
	{` <b>v</b><q:w/><z xmlns=""/>`, ""},
	{`x`, "cvc-complex-type"},
}

// uniqRows are uniq's contents, t+ of a mixed c of no particle whose @val a
// unique's {fields} member selects.
var uniqRows = []contentRow{
	{`<t><c val="1">x</c></t><t><c val="2">x</c></t>`, ""},
	{`<t><c/></t><t><c/></t>`, ""},
	{`<t><c val="1">x</c></t><t><c val="1">y</c></t>`, "cvc-identity-constraint"},
	{`<t><c val="1"><b/></c></t>`, "cvc-complex-content"},
}

// besidesRows are besides' contents, b, c? among empty groups; mixedBesidesRows
// mixedBesides', b in mixed content; allBesidesRows allBesides', an all of b;
// nestBesidesRows nestBesides', n+ of b; and pickRows pick's, b | c.
var besidesRows = []contentRow{
	{`<b>1</b><c>2</c>`, ""},
	{` <b>1</b> `, ""},
	{``, "cvc-complex-content"},
	{`<c>2</c>`, "cvc-complex-content"},
	{`<b>1</b><c>2</c><c>3</c>`, "cvc-complex-content"},
}
var mixedBesidesRows = []contentRow{
	{`x<b>1</b>y`, ""},
	{`x`, "cvc-complex-content"},
}
var allBesidesRows = []contentRow{
	{`<b>1</b>`, ""},
	{``, "cvc-complex-content"},
	{`<b>1</b><b>2</b>`, "cvc-complex-content"},
}
var nestBesidesRows = []contentRow{
	{`<n><b>1</b></n><n> <b>2</b></n>`, ""},
	{`<n></n>`, "cvc-complex-content"},
}
var pickRows = []contentRow{
	{`<c>1</c>`, ""},
	{`<b>1</b>`, ""},
	{``, "cvc-complex-content"},
	{`<b>1</b><c>1</c>`, "cvc-complex-content"},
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
// element; attributes, those that element carries, as document takes them; its
// rows; and check, which runs checkEntry on doc and names codec.Decode's
// outcome on it.
type entry struct {
	local      string
	attributes string
	rows       []contentRow
	check      func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with options.
func entryOf[T any](local, attributes string, decode func([]byte) (T, error), rows []contentRow, options ...codec.Option) entry {
	return entry{local, attributes, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// arms are the codec.WithBranches of the instantiation of Nillable over T and A.
func arms[T, A any]() codec.Option {
	return codec.WithBranches[Nillable[T, A]](Nilled[T, A]{}, Content[T, A]{})
}

// xsiNil is the attribute of a nilled document element, as document takes it.
const xsiNil = ` xsi:nil="true"`

// entries are the entries of noparticles.xsd's elements, in its order.
var entries = []entry{
	entryOf("ref", "", DecodeRef, closedRows),
	entryOf("dropped", "", DecodeDropped, closedRows),
	entryOf("dropped", ` k="1"`, DecodeDropped, closedRows),
	entryOf("allRef", "", DecodeAllRef, closedRows),
	entryOf("allDropped", "", DecodeAllDropped, closedRows),
	entryOf("nest", "", DecodeNest, nestRows),
	entryOf("deep", "", DecodeDeep, deepRows),
	entryOf("twice", "", DecodeTwice, closedRows),
	entryOf("runs", "", DecodeRuns, closedRows),
	entryOf("mixedRuns", "", DecodeMixedRuns, openTextRows),
	entryOf("nestRuns", "", DecodeNestRuns, nestRunsRows),
	entryOf("bare", ` k="1"`, DecodeBare, openTextRows),
	entryOf("mixedRef", "", DecodeMixedRef, openTextRows),
	entryOf("mixedDropped", "", DecodeMixedDropped, openTextRows),
	entryOf("mixedAll", "", DecodeMixedAll, openTextRows),
	entryOf("nestBare", "", DecodeNestBare, nestBareRows),
	entryOf("mixedNest", "", DecodeMixedNest, mixedNestRows),
	entryOf("nilDropped", "", DecodeNilDropped, closedRows, arms[NilDropped, struct{}]()),
	entryOf("nilDropped", xsiNil, DecodeNilDropped, nilledRows, arms[NilDropped, struct{}]()),
	entryOf("nilBare", "", DecodeNilBare, openTextRows, arms[NilBare, struct{}]()),
	entryOf("nilBare", xsiNil, DecodeNilBare, nilledRows, arms[NilBare, struct{}]()),
	entryOf("nilNest", "", DecodeNilNest, nilNestRows, arms[InNest, InNestAttributes](), arms[InBare, InBareAttributes]()),
	entryOf("oFree", "", DecodeOFree, oFreeRows),
	entryOf("oEnd", "", DecodeOEnd, oFreeRows),
	entryOf("oMixedFree", "", DecodeOMixedFree, oMixedRows),
	entryOf("oMixedEnd", "", DecodeOMixedEnd, oMixedRows),
	entryOf("oNest", "", DecodeONest, oNestRows),
	entryOf("skipOpen", "", DecodeSkipOpen, skipOpenRows),
	entryOf("uniq", "", DecodeUniq, uniqRows),
	entryOf("besides", "", DecodeBesides, besidesRows),
	entryOf("onlyNested", "", DecodeOnlyNested, closedRows),
	entryOf("mixedBesides", "", DecodeMixedBesides, mixedBesidesRows),
	entryOf("allBesides", "", DecodeAllBesides, allBesidesRows),
	entryOf("nestBesides", "", DecodeNestBesides, nestBesidesRows),
	entryOf("pick", "", DecodePick, pickRows, codec.WithBranches[Pick](PickB{}, PickSequence{})),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows: each row's codec outcome is codec.Decode's, each valid document is
// decided to codec.Decode's value and each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for _, row := range e.rows {
			doc := document(e.local, e.attributes, row.content)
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

// letters are the children TestDecodeWords strings together, each name a
// particle of some entry's content and two of no declaration.
var letters = []string{`<b>1</b>`, `<c>2</c>`, `<n/>`, `<z/>`, `<q:x>i</q:x>`}

// words returns every string of at most n of letters, with gap(i) behind the
// first i of them, for each i.
func words(n int, gap func(i int) string) []string {
	all, last := []string{gap(0)}, []string{gap(0)}
	for i := range n {
		var next []string
		for _, w := range last {
			for _, l := range letters {
				next = append(next, w+l+gap(i+1))
			}
		}
		all, last = append(all, next...), next
	}
	return all
}

// TestDecodeWords holds each entry to codec.Decode over every word of at most
// three letters, with white space in each gap and with character data no other gap
// of the word holds: none decides a document codec.Decode charges, or to another
// value, or leaves undecided one codec.Decode decodes.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	space := func(int) string { return " " }
	for _, e := range entries {
		decodes := 0
		for _, word := range append(words(3, space), words(3, strconv.Itoa)...) {
			doc := document(e.local, e.attributes, word)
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
			f.Add(document(e.local, e.attributes, row.content))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
