package slots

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

// parseSchema parses this package's slots.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("slots.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:slots, holds content,
// binding the prefix xsi.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:slots" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + local + `>`)
}

// n is a child n holding content.
func n(content string) string { return `<n>` + content + `</n>` }

// The children the rows string together: a to e, b2 a second value of b's, h, m
// and x valid where a declaration of slots.xsd holds one, z of no declaration,
// cx of no xs:int, ck carrying an attribute its type does not admit, cn nilled,
// and next, which ends one n and begins another.
const (
	a    = `<a>1</a>`
	b    = `<b>y</b>`
	b2   = `<b>z</b>`
	c    = `<c>2</c>`
	cx   = `<c>x</c>`
	ck   = `<c k="v">2</c>`
	cn   = `<c xsi:nil="true"/>`
	d    = `<d>w</d>`
	e    = `<e>3</e>`
	h    = `<h>4</h>`
	m    = `<m>5</m>`
	x    = `<x>6</x>`
	z    = `<z/>`
	next = `</n><n>`
)

// partial is codec's outcome on content outside a type's content model.
const partial = "cvc-complex-content"

// onceRows are once's contents, an n of a, (b | c), d. The entry decides the
// third where a slot admits, behind one alternative, a child of another, and the
// fourth where the slot is read as optional.
var onceRows = []contentRow{
	{n(a + b + d), ""},
	{n(a + c + d), ""},
	{n(a + b + c + d), partial},
	{n(a + d), partial},
	{n(a + b), partial},
	{n(b + d), partial},
	{n(a + cx + d), "cvc-type"},
	{n(a + ck + d), "cvc-type"},
	{n(a + b + `x` + d), "cvc-complex-type"},
}

// lastRows are last's contents, an n of a, (b | c), with an attribute k: the
// entry decides the third where the slot is read as optional.
var lastRows = []contentRow{
	{`<n k="1">` + a + b + `</n>`, ""},
	{n(a + c), ""},
	{n(a), partial},
	{n(a + c + b), partial},
}

// midRows are mid's contents, an m of (n | b), c?, n of a, (b | c), d: the entry
// decides the last where n's slot is read as optional.
var midRows = []contentRow{
	{`<m>` + n(a+b+d) + c + `</m>`, ""},
	{`<m>` + n(a+c+d) + `</m>`, ""},
	{`<m>` + b + c + `</m>`, ""},
	{`<m>` + c + `</m>`, partial},
	{`<m>` + n(a+d) + `</m>`, partial},
}

// emptRows are empt's contents, an n of a, (b? | c), d: the choice of the first
// matches empty.
var emptRows = []contentRow{
	{n(a + d), ""},
	{n(a + b + d), ""},
	{n(a + c + d), ""},
	{n(a + b + b + d), partial},
	{n(d), partial},
}

// itemsRows are items' contents, one or more n of (b* | c). Decoded alone, the
// first and the third are answered by a value other than codec.Decode's where the
// variables of a slot's branches outlive the n they are of, and the second where
// choice0 does too; the fourth is a regression row, equal under both.
var itemsRows = []contentRow{
	{n(b) + n(b2), ""},
	{n(b) + n(``), ""},
	{n(b) + n(``) + n(b2), ""},
	{n(b) + n(c), ""},
	{n(b+b2) + n(c) + n(b2), ""},
	{n(b + c), partial},
	{n(c + c), partial},
}

// runsRows are runs' contents, an n of a?, (b{2,3} | c): the entry decides the
// third where the slot's field is not held to b's {min occurs}.
var runsRows = []contentRow{
	{n(a + b + b2), ""},
	{n(b + b2 + b), ""},
	{n(a + b), partial},
	{n(b + b + b + b), partial},
	{n(c), ""},
	{n(a), partial},
}

// twoRows are two's contents, an n of (a | b), (c? | d).
var twoRows = []contentRow{
	{n(a + c), ""},
	{n(b + d), ""},
	{n(b), ""},
	{n(c), partial},
	{n(a + b + c), partial},
	{n(a + c + d), partial},
}

// refRows are ref's contents, an n of a, (b | (c, (d | e))), the choice named by a
// <group ref>.
var refRows = []contentRow{
	{n(a + b), ""},
	{n(a + c + d), ""},
	{n(a + c + e), ""},
	{n(a + c), partial},
	{n(a + b + d), partial},
	{n(a), partial},
}

// mixRows are mix's contents, an n of the mixed a, (b{1,2} | c), d.
var mixRows = []contentRow{
	{n(`p` + a + `q` + b + `r` + b2 + `s` + d + `t`), ""},
	{n(`p` + a + `q` + c + `r` + d + `s`), ""},
	{n(a + b + d), ""},
	{n(`p` + a + `q` + d + `r`), partial},
	{`p` + n(a+b+d), "cvc-complex-type"},
}

// nilsRows are nils' contents, an n of a, (b | c), c nillable, then p? of once's
// n's type and v?, nillable, of the same.
var nilsRows = []contentRow{
	{n(a + cn), ""},
	{n(a + c), ""},
	{n(a + b), ""},
	{n(a + `<c xsi:nil="true">1</c>`), "cvc-elt"},
	{n(a+b) + `<p>` + a + c + d + `</p><v>` + a + b + d + `</v>`, ""},
	{n(a+b) + `<p>` + a + b + d + `</p><v xsi:nil="true"/>`, ""},
	{n(a+b) + `<v>` + a + d + `</v>`, partial},
}

// idsRows are ids' contents, one or more n of (i | r), d?, i of xs:ID and r of
// xs:IDREF.
var idsRows = []contentRow{
	{n(`<i>k</i>`), ""},
	{n(`<r>k</r>`) + n(`<i>k</i>`+d), ""},
	{n(`<r>j</r>`) + n(`<i>k</i>`), "cvc-id"},
	{n(`<i>k</i>`) + n(`<i>k</i>`), "cvc-id"},
}

// freeRows are free's contents, an n of a, (b | c) among children of any name,
// skip, and endsRows ends', an n of a, (b? | c) ahead of such children.
var freeRows = []contentRow{
	{n(z + a + z + b + z), ""},
	{n(a + c + b), ""},
	{n(a + z), partial},
	{n(z + b), partial},
	{n(a + ck), "cvc-type"},
}
var endsRows = []contentRow{
	{n(a + b + z), ""},
	{n(a + z), ""},
	{n(a + c + b), ""},
	{n(a + ck), "cvc-type"},
	{n(z + a), partial},
}

// kindsRows are kinds' contents, an n of (h | u | r | q), a: h the head of a group
// of h, m and the {abstract} x, u of a union, r of xs:anyType itself and q of
// xs:QName.
var kindsRows = []contentRow{
	{n(h + a), ""},
	{n(m + a), ""},
	{n(x + a), "cvc-elt"},
	{n(`<u>true</u>` + a), ""},
	{n(`<u>7</u>` + a), ""},
	{n(`<u>v</u>` + a), "cvc-type"},
	{n(`<r k="v">t<a/></r>` + a), ""},
	{n(`<q xmlns:p="urn:p">p:l</q>` + a), ""},
	{n(`<q>p:l</q>` + a), "cvc-type"},
	{n(h + m + a), partial},
	{n(a), partial},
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
// element; its rows; around, the content TestDecodeWords puts each word of
// letters in, in place of its "%"; and check, which runs checkEntry on doc and
// names codec.Decode's outcome on it.
type entry struct {
	local   string
	rows    []contentRow
	around  string
	letters []string
	check   func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with options.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, around string, letters []string, options ...codec.Option) entry {
	return entry{local, rows, around, letters, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// inN is the around of an entry whose words are its n's content, abcd the letters
// of one that holds children of those names, and text those of a mixed one.
const inN = `<n>%</n>`

var (
	abcd = []string{a, b, b2, c, d, cx}
	text = []string{a, b, c, d, `p`}
)

// plainBranches is the codec.WithBranches of the choice more than one entry
// reaches.
var plainBranches = codec.WithBranches[PlainChoice](PlainChoiceB{}, PlainChoiceC{})

// entries are the entries of each declaration of slots.xsd that holds a nested
// type.
var entries = []entry{
	entryOf("once", DecodeOnce, onceRows, inN, abcd, plainBranches),
	entryOf("last", DecodeLast, lastRows, inN, abcd, codec.WithBranches[LastNChoice](LastNChoiceB{}, LastNChoiceC{})),
	entryOf("mid", DecodeMid, midRows, `<m>%</m>`, []string{n(a + b + d), n(a + d), b, c, d}, codec.WithBranches[MChoice](MChoiceN{}, MChoiceB{}), plainBranches),
	entryOf("empt", DecodeEmpt, emptRows, inN, abcd, codec.WithBranches[EmptNChoice](EmptNChoiceB{}, EmptNChoiceC{})),
	entryOf("items", DecodeItems, itemsRows, inN, []string{b, b2, c, next}, codec.WithBranches[ItemsNChoice](ItemsNChoiceB{}, ItemsNChoiceC{})),
	entryOf("runs", DecodeRuns, runsRows, inN, abcd, codec.WithBranches[RunsNChoice](RunsNChoiceB{}, RunsNChoiceC{})),
	entryOf("two", DecodeTwo, twoRows, inN, abcd, codec.WithBranches[TwoNChoice](TwoNChoiceA{}, TwoNChoiceB{}), codec.WithBranches[TwoNChoice2](TwoNChoice2C{}, TwoNChoice2D{})),
	entryOf("ref", DecodeRef, refRows, inN, []string{a, b, c, d, e}, codec.WithBranches[RefNChoice](RefNChoiceB{}, RefNChoiceSequence{}), codec.WithBranches[NChoiceChoice](NChoiceChoiceD{}, NChoiceChoiceE{})),
	entryOf("mix", DecodeMix, mixRows, inN, text, codec.WithBranches[MixNChoice](MixNChoiceB{}, MixNChoiceC{})),
	entryOf("nils", DecodeNils, nilsRows, inN, []string{a, b, c, cn, `<c xsi:nil="true">1</c>`}, plainBranches, codec.WithBranches[NilsNChoice](NilsNChoiceB{}, NilsNChoiceC{}), codec.WithBranches[Nillable[int32, struct{}]](Nilled[int32, struct{}]{}, Content[int32, struct{}]{}), codec.WithBranches[Nillable[Plain, struct{}]](Nilled[Plain, struct{}]{}, Content[Plain, struct{}]{})),
	entryOf("ids", DecodeIds, idsRows, inN, []string{`<i>k</i>`, `<i>j</i>`, `<r>k</r>`, `<r>j</r>`, next, d}, codec.WithBranches[IdsNChoice](IdsNChoiceI{}, IdsNChoiceR{})),
	entryOf("free", DecodeFree, freeRows, inN, []string{a, b, c, ck, z}, codec.WithBranches[FreeNChoice](FreeNChoiceB{}, FreeNChoiceC{})),
	entryOf("ends", DecodeEnds, endsRows, inN, []string{a, b, c, ck, z}, codec.WithBranches[EndsNChoice](EndsNChoiceB{}, EndsNChoiceC{})),
	entryOf("kinds", DecodeKinds, kindsRows, inN, []string{a, h, m, `<u>true</u>`, `<r/>`, `<q>l</q>`}, codec.WithBranches[KindsNChoice](KindsNChoiceH{}, KindsNChoiceU{}, KindsNChoiceR{}, KindsNChoiceQ{}), codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupM{}), codec.WithBranches[UUnion](UUnionInt(0), UUnionBoolean(false))),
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
// four of its letters in its around: none decides a document codec.Decode charges,
// or to another value, and none leaves undecided one codec.Decode decodes.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		var decodes int
		for _, word := range words(e.letters, 4) {
			doc := document(e.local, strings.Replace(e.around, "%", word, 1))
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
			t.Errorf("%s: codec.Decode decodes no word", e.local)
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
