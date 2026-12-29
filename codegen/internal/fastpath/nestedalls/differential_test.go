package nestedalls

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

// parseSchema parses this package's nestedalls.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("nestedalls.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:nestedalls, holds content.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:nestedalls">` + content + `</` + local + `>`)
}

// xsiNil is the declaration of the prefix xsi and a true xsi:nil, as one start
// tag's specifications.
const xsiNil = `xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"`

// repeatedRows are repeated's contents, n{1,unbounded} of all(x, y, z?).
var repeatedRows = []contentRow{
	{`<n u="k"><x>a</x><y>1</y><z>b</z></n><n><z>c</z><y>2</y><x>d</x></n>`, ""},
	{`<n><x/><y>1</y></n><n u="k"><y>2</y><x/></n>`, ""},
	// Each of the next three is decided where a missing particle is not tested
	// (cvc-accept clause 2.1).
	{`<n><x/></n>`, "cvc-complex-content"},
	{`<n><y>1</y></n>`, "cvc-complex-content"},
	{`<n/>`, "cvc-complex-content"},
	// Each of the next two is decided where no {max occurs} is tested (cvc-accept
	// clause 2.2).
	{`<n><x/><y>1</y><x/></n>`, "cvc-complex-content"},
	{`<n><z/><x/><z/><y>1</y></n>`, "cvc-complex-content"},
	{`<n><x/><w/><y>1</y></n>`, "cvc-complex-content"},
	{`<n><x/>t<y>1</y></n>`, "cvc-complex-type"},
}

// heldRows are held's contents, n{1,unbounded} of all{0,1}(x, y), held as *HAll.
var heldRows = []contentRow{
	// No child, no occurrence: running the end tests whatever seen holds leaves
	// this row, the next and the last valid one undecided.
	{`<n/>`, ""},
	{`<n> </n>`, ""},
	{`<n><y/><x/></n>`, ""},
	{`<n><x>a</x><y>b</y></n><n/><n><y>c</y><x>d</x></n>`, ""},
	// Decided where a missing particle is not tested.
	{`<n><x/></n>`, "cvc-complex-content"},
	{`<n><y/></n>`, "cvc-complex-content"},
	{`<n><x/><y/><x/><y/></n>`, "cvc-complex-content"},
	{`<n>t</n>`, "cvc-complex-type"},
}

// chosenRows are chosen's contents, a choice of b and of n, whose content is
// all(x{2,3}, y).
var chosenRows = []contentRow{
	{`<n><x>a</x><y/><x>b</x></n>`, ""},
	{`<n><x>a</x><y/><x>b</x><x>c</x></n>`, ""},
	{`<n><y/><x>a</x><x>b</x></n>`, ""},
	{`<b/>`, ""},
	// One x beside y: decided where a repeated particle's {min occurs} is not
	// tested.
	{`<n><x/><y/></n>`, "cvc-complex-content"},
	// Four x beside y: decided where a repeated particle's {max occurs} is not
	// tested.
	{`<n><x/><x/><y/><x/><x/></n>`, "cvc-complex-content"},
	{`<n><x/><x/></n>`, "cvc-complex-content"},
}

// rootedRows are rooted's contents, all(n, b), n's all(x, y, z?).
var rootedRows = []contentRow{
	{`<n><y>1</y><x>a</x></n><b/>`, ""},
	{`<b/><n><z/><x>a</x><y>1</y></n>`, ""},
	{`<b/><n><x/></n>`, "cvc-complex-content"},
	{`<n><x/><y>1</y></n>`, "cvc-complex-content"},
	{`<n><x/><y>1</y></n><b/><n><x/><y>1</y></n>`, "cvc-complex-content"},
}

// innerRows are inner's contents, p of all(n, b), n's all(x, y, z?).
var innerRows = []contentRow{
	{`<p><b/><n><y>1</y><x>a</x></n></p>`, ""},
	{`<p><n><z/><y>1</y><x>a</x></n><b/></p>`, ""},
	{`<p><b/><n><y>1</y></n></p>`, "cvc-complex-content"},
	{`<p><n><x/><y>1</y></n></p>`, "cvc-complex-content"},
}

// byZRows are byZ's contents, n{1,unbounded} of all(x, y, z?), under the unique
// byZU over n and its z.
var byZRows = []contentRow{
	{`<n><z>a</z><y>1</y><x/></n><n><y>1</y><z>b</z><x/></n>`, ""},
	// No z: no member of the qualified node set, however many (cvc-identity-constraint
	// clause 4.1).
	{`<n><y>1</y><x/></n><n><x/><y>1</y></n>`, ""},
	// Decided where the emitted duplicate test is dropped (clause 4.1).
	{`<n><z>a</z><y>1</y><x/></n><n><x/><y>2</y><z>a</z></n>`, "cvc-identity-constraint"},
}

// byXRows are byX's contents, n{0,unbounded} of all{0,1}(x, y), held, under the
// key byXK over n and its x.
var byXRows = []contentRow{
	{``, ""},
	{`<n><y/><x>a</x></n><n><x>b</x><y/></n>`, ""},
	// Decided where the emitted duplicate test is dropped (clause 4.2.2).
	{`<n><y/><x>a</x></n><n><x>a</x><y/></n>`, "cvc-identity-constraint"},
	// No occurrence, so no x for the key's field to select: decided where a key
	// skips such an element as a unique does (clause 4.2.1).
	{`<n/>`, "cvc-identity-constraint"},
}

// linkedRows are linked's contents, n{1,unbounded} of all(i, k?), of xs:ID and
// of xs:IDREF, under the uses id and r of those types.
var linkedRows = []contentRow{
	{`<n id="a"><i>b</i></n>`, ""},
	// One value bound twice to one element, n, by its use id and its child i.
	{`<n id="b"><i>b</i></n>`, ""},
	{`<n r="b"><i>b</i></n>`, ""},
	// A forward reference.
	{`<n><k>c</k><i>b</i></n><n><i>c</i></n>`, ""},
	// Each of the next two is decided where the emitted bind never refuses
	// (cvc-id clause 2).
	{`<n><i>b</i></n><n><i>b</i></n>`, "cvc-id"},
	{`<n id="b"><i>c</i></n><n id="b"><i>d</i></n>`, "cvc-id"},
	// Each of the next two is decided where the emitted resolved always answers
	// true (cvc-id clause 1).
	{`<n r="zz"><i>b</i></n>`, "cvc-id"},
	{`<n><i>b</i><k>zz</k></n>`, "cvc-id"},
}

// freeRows are free's contents, n of all(x, y) beside a lax ##other {open
// content} of {mode} interleave, and endRows end's, of {mode} suffix.
var (
	freeRows = []contentRow{
		{`<n><y/><x/><o xmlns="urn:o"/></n>`, ""},
		{`<n><x/><o xmlns="urn:o"/><y/></n>`, ""},
		{`<n><x/><o xmlns="urn:o"/></n>`, "cvc-complex-content"},
	}
	endRows = []contentRow{
		{`<n><y/><x/><o xmlns="urn:o"/></n>`, ""},
		// Decided where {mode} is not read (cvc-complex-content clause 2.1).
		{`<n><x/><o xmlns="urn:o"/><y/></n>`, "cvc-complex-content"},
		{`<n><x/><o xmlns="urn:o"/></n>`, "cvc-complex-content"},
	}
)

// emptiedRows are emptied's contents, n of all(x, y, z?), nillable.
var emptiedRows = []contentRow{
	// Nilled, so no particle is owed (cvc-complex-type clause 1).
	{`<n ` + xsiNil + `/>`, ""},
	{`<n ` + xsiNil + ` u="k"/>`, ""},
	{`<n u="k"><y>1</y><x/></n>`, ""},
	{`<n/>`, "cvc-complex-content"},
	{`<n ` + xsiNil + `><y>1</y><x/></n>`, "cvc-elt"},
}

// textRows are text's contents, n of a mixed all(x, y).
var textRows = []contentRow{
	{`<n>p<y>1</y>q<x>a</x>r</n>`, ""},
	{`<n>p<x>a</x>q<y>1</y>r</n>`, ""},
	{`<n><y>1</y></n>`, "cvc-complex-content"},
	{`<n>p</n>`, "cvc-complex-content"},
}

// groupedRows are grouped's contents, n of a <group ref> to all(x), and noneRows
// none's, n of one to an all of no particle, element-only and not empty (§3.4.2.3.3
// clause 2.1.2).
var (
	groupedRows = []contentRow{
		{`<n><x>true</x></n>`, ""},
		{`<n/>`, "cvc-complex-content"},
		{`<n><x>true</x><x>true</x></n>`, "cvc-complex-content"},
	}
	noneRows = []contentRow{
		{`<n/>`, ""},
		// Undecided where the content is read as empty.
		{`<n> </n>`, ""},
		{`<n>x</n>`, "cvc-complex-type"},
		{`<n><x/></n>`, "cvc-complex-content"},
	}
)

// wildRows are wild's contents, n of all(x, y) under a skip ##other {attribute
// wildcard}.
var wildRows = []contentRow{
	{`<n xmlns:a="urn:a" a:k="v"><y/><x/></n>`, ""},
	{`<n k="v"><y/><x/></n>`, "cvc-complex-type"},
	{`<n xmlns:a="urn:a" a:k="v"><y/></n>`, "cvc-complex-content"},
}

// headedRows are headed's contents, n of all(ref hd, r, f), hd the head of hm's
// group, r of xs:anyType itself and f of x{1,2} occurring exactly twice, flattened.
var headedRows = []contentRow{
	{`<n><f><x>a</x><x>b</x></f><r>t<q/></r><hm>c</hm></n>`, ""},
	{`<n><hd>c</hd><f><x/><x/><x/></f><r/></n>`, ""},
	// One child of each member: decided where each is counted alone.
	{`<n><hd/><f><x/><x/></f><r/><hm/></n>`, "cvc-complex-content"},
	{`<n><f><x/><x/></f><r/></n>`, "cvc-complex-content"},
	{`<n><f><x/></f><r/><hd/></n>`, "cvc-complex-content"},
}

// namedRows are named's contents, children a strict wildcard takes, each naming a
// top-level declaration of a type whose content is an all, m of N, h of H, l of I
// and rooted, or repeated, whose n is of one.
var namedRows = []contentRow{
	// Each valid row is undecided where such a declaration is no match.
	{`<m u="k"><x>a</x><y>1</y><z>b</z></m>`, ""},
	{`<m><z>b</z><y>1</y><x>a</x></m><m><y>2</y><x/></m>`, ""},
	{`<h/><h> </h><h><y/><x/></h>`, ""},
	// ID values meeting across two matches, and across a match's use and its child.
	{`<l><k>c</k><i>b</i></l><l r="b"><i>c</i></l>`, ""},
	{`<l id="b"><i>b</i></l>`, ""},
	// An n of N in a match's own all, and in a match's sequence.
	{`<rooted><b/><n><y>1</y><x/></n></rooted><repeated><n><y>1</y><x/></n></repeated>`, ""},
	// Each of the next eight is decided where the child is held whatever its match
	// answers, and each of the last two, of ID values meeting across two matches,
	// where each match has an ID table of its own.
	{`<m><x/></m>`, "cvc-complex-content"},
	{`<m><x/><y>1</y><x/></m>`, "cvc-complex-content"},
	{`<m><y>x</y><x/></m>`, "cvc-type"},
	{`<h><x/></h>`, "cvc-complex-content"},
	{`<h><y/></h>`, "cvc-complex-content"},
	{`<h>t</h>`, "cvc-complex-type"},
	{`<rooted><b/><n><x/></n></rooted>`, "cvc-complex-content"},
	{`<l><i>b</i></l><l><i>b</i></l>`, "cvc-id"},
	{`<l><i>b</i></l><l r="zz"><i>c</i></l>`, "cvc-id"},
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

// entry is one declaration's entry under test: the local name of its
// document element; its rows; letters, strings words strings together, and
// open and close, what TestDecodeWords puts ahead of a word and behind it, so
// that a word is the content of the document element, or, where open leaves an n
// or an m open, of that; and check, which runs checkEntry on doc and names
// codec.Decode's outcome on it.
type entry struct {
	local       string
	rows        []contentRow
	open, close string
	letters     []string
	check       func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode
// called with options.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, open, close string, letters []string, options ...codec.Option) entry {
	return entry{local, rows, open, close, letters, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// xy, xyz and xyo are the letters of an n of x and y, of those and z, and of
// those and a child only an {open content} takes, y's value one of xs:int.
var (
	xy  = []string{`<x>a</x>`, `<y>1</y>`}
	xyz = append(slices.Clone(xy), `<z>b</z>`)
	xyo = append(slices.Clone(xy), `<o xmlns="urn:o"/>`)
)

// entries are the entries, in nestedalls.xsd's order.
var entries = []entry{
	entryOf("repeated", DecodeRepeated, repeatedRows, `<n u="k">`, `</n>`, append(slices.Clone(xyz), " ")),
	entryOf("held", DecodeHeld, heldRows, `<n>`, `</n>`, append(slices.Clone(xy), " ")),
	entryOf("chosen", DecodeChosen, chosenRows, `<n>`, `</n>`, xy, codec.WithBranches[Chosen](ChosenN{}, ChosenB{})),
	entryOf("rooted", DecodeRooted, rootedRows, `<b/><n>`, `</n>`, xyz),
	entryOf("inner", DecodeInner, innerRows, `<p><n>`, `</n><b/></p>`, xyz),
	entryOf("byZ", DecodeByZ, byZRows, "", "", []string{`<n><x/><y>1</y><z>a</z></n>`, `<n><z>a</z><y>1</y><x/></n>`, `<n><y>1</y><z>b</z><x/></n>`, `<n><y>1</y><x/></n>`}),
	entryOf("byX", DecodeByX, byXRows, "", "", []string{`<n><x>a</x><y/></n>`, `<n><y/><x>a</x></n>`, `<n><y/><x>b</x></n>`, `<n/>`}),
	entryOf("linked", DecodeLinked, linkedRows, "", "", []string{`<n id="a"><i>b</i></n>`, `<n r="b"><i>c</i></n>`, `<n><k>c</k><i>d</i></n>`, `<n id="d"><k>d</k><i>d</i></n>`}),
	entryOf("free", DecodeFree, freeRows, `<n>`, `</n>`, xyo),
	entryOf("end", DecodeEnd, endRows, `<n>`, `</n>`, xyo),
	entryOf("emptied", DecodeEmptied, emptiedRows, `<n>`, `</n>`, xyz, codec.WithBranches[Nillable[N, NAttributes]](Nilled[N, NAttributes]{}, Content[N, NAttributes]{})),
	entryOf("text", DecodeText, textRows, `<n>`, `</n>`, append(slices.Clone(xy), "t")),
	entryOf("grouped", DecodeGrouped, groupedRows, `<n>`, `</n>`, []string{`<x>true</x>`, " "}),
	entryOf("none", DecodeNone, noneRows, `<n>`, `</n>`, []string{`<x/>`, " ", "x"}),
	entryOf("wild", DecodeWild, wildRows, `<n xmlns:a="urn:a" a:k="v">`, `</n>`, xy),
	entryOf("headed", DecodeHeaded, headedRows, `<n>`, `</n>`, []string{`<hd>c</hd>`, `<hm>d</hm>`, `<r>t<q/></r>`, `<f><x>a</x><x>b</x></f>`},
		codec.WithBranches[HdSubstitutionGroup](HdSubstitutionGroupHd{}, HdSubstitutionGroupHm{}), codec.WithBranches[FSequence](FSequenceX{})),
	entryOf("named", DecodeNamed, namedRows, `<m>`, `</m>`, append(slices.Clone(xyz), " ")),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows, no content repeated among them: each row's codec outcome is
// codec.Decode's, each valid document is decided to codec.Decode's value and
// each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		contents := make([]string, len(e.rows))
		for i, row := range e.rows {
			contents[i] = row.content
		}
		if distinct := len(slices.Compact(slices.Sorted(slices.Values(contents)))); distinct != len(contents) {
			t.Errorf("%s: %d distinct contents among %d rows", e.local, distinct, len(contents))
		}
		var valid, invalid int
		for _, row := range e.rows {
			doc := document(e.local, row.content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			switch {
			case row.codec == "" && !decided:
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			case row.codec == "":
				valid++
			default:
				invalid++
			}
		}
		t.Logf("%s: %d valid rows decided; %d invalid rows undecided", e.local, valid, invalid)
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
// five of its letters between its open and its close, each order and each count
// of the letters among them: the entry decides exactly the documents
// codec.Decode decodes, to the value it gives.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		var valid, invalid int
		for _, word := range words(e.letters, 5) {
			doc := document(e.local, e.open+word+e.close)
			decided, outcome := e.check(t, schema, doc)
			if decided != (outcome == "") {
				t.Errorf("%q: %s's entry decides it: %t; codec.Decode's outcome is %q", doc, e.local, decided, outcome)
			}
			if outcome == "" {
				valid++
				continue
			}
			invalid++
		}
		t.Logf("%s: %d words decided, %d undecided", e.local, valid, invalid)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which
// checkEntry accepts.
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
