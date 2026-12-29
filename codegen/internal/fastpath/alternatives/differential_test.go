package alternatives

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

// parseSchema parses this package's alternatives.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("alternatives.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:alts, holds content,
// binding the prefix xsi.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:alts" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + local + `>`)
}

// The children the rows string together: a to e, b2 a second value of b's, h, m
// and x valid where a declaration of alternatives.xsd holds one, z of no
// declaration, cx of no xs:int, ck and mk carrying an attribute their type does
// not admit, and cn nilled.
const (
	a  = `<a>1</a>`
	b  = `<b>y</b>`
	b2 = `<b>z</b>`
	c  = `<c>2</c>`
	cx = `<c>x</c>`
	ck = `<c k="v">2</c>`
	cn = `<c xsi:nil="true"/>`
	d  = `<d>w</d>`
	e  = `<e>3</e>`
	h  = `<h>4</h>`
	m  = `<m>5</m>`
	mk = `<m k="v">5</m>`
	x  = `<x>6</x>`
	z  = `<z/>`
)

// partial is codec's outcome on content outside a type's content model.
const partial = "cvc-complex-content"

// seqRows are seq's and ref's contents, a | (b, c), written inline and by <group
// ref>.
var seqRows = []contentRow{
	{a, ""},
	{b + c, ""},
	{b, partial},
	{b + c + a, partial},
	{c, partial},
	{c + b, partial},
	{b + c + c, partial},
	{b + cx, "cvc-type"},
	{``, partial},
}

// choRows are cho's contents, a | (b | c), and bothRows both's, (a) | (b).
var choRows = []contentRow{
	{a, ""},
	{b, ""},
	{c, ""},
	{b + c, partial},
	{a + b, partial},
}
var bothRows = []contentRow{
	{a, ""},
	{b, ""},
	{a + b, partial},
}

// toldRows are told's contents, (a | b) | (a | c), the second a in no namespace.
var toldRows = []contentRow{
	{a, ""},
	{`<a xmlns="">1</a>`, ""},
	{b, ""},
	{c, ""},
	{a + b, partial},
}

// heldRows are held's contents, a | (b, c)?.
var heldRows = []contentRow{
	{``, ""},
	{a, ""},
	{b + c, ""},
	{b, partial},
}

// manyRows are many's contents, (a | (b, c))+, and fewRows few's, ((b, c) |
// a){2,3}.
var manyRows = []contentRow{
	{b + c + b2 + c, ""},
	{b + c + a + b + c, ""},
	{b + c + b, partial},
	{b + b + c, partial},
	{b + a, partial},
	{b + c + c, partial},
}
var fewRows = []contentRow{
	{b + c + a, ""},
	{a + b + c + a, ""},
	{b + c, partial},
	{a + a + a + b + c, partial},
}

// staleRows are stale's contents, ((b?, c) | a)+: the last item of its first two
// rows holds no b, an earlier one's variable's value.
var staleRows = []contentRow{
	{b + c + c, ""},
	{b + c + a + c, ""},
	{b + a, partial},
}

// runsRows are runs' contents, (a | (b{2,3}, c, d{0,2}))+.
var runsRows = []contentRow{
	{b + b2 + c + d + b2 + b + b + c, ""},
	{b + c, partial},
	{b + c + a, partial},
	{b + b + b + b + c, partial},
	{b + b + c + d + d + d, partial},
}

// skipsRows are skips' contents, (a?, b?, c?, d) | e.
var skipsRows = []contentRow{
	{a + b + c + d, ""},
	{d, ""},
	{b + d, ""},
	{e, ""},
	{a + c, partial},
	{b + a + d, partial},
	{d + e, partial},
}

// innerRows are inner's contents, (a | (b, (c | (d{2}, e?))))+: the last item of
// its first two rows holds no e, or two d where an earlier one held two.
var innerRows = []contentRow{
	{b + d + d + e + b + d + d, ""},
	{b + d + d + b + c + b2 + d + d, ""},
	{b + c + a, ""},
	{b + d, partial},
	{b + d + b + c, partial},
	{b + c + d + d, partial},
	{b + d + d + d, partial},
	{b + a, partial},
}

// leadRows are lead's contents, (((a? | (b | c)), d) | e)+: the last item of its
// first row holds no choice.
var leadRows = []contentRow{
	{a + d + d, ""},
	{b + d + c + d + e, ""},
	{b + c + d, partial},
	{a, partial},
	{b + e, partial},
}

// slotRows are slot's contents, a?, (e | (b, c)), d?.
var slotRows = []contentRow{
	{a + b + c + d, ""},
	{b + c, ""},
	{e + d, ""},
	{b + d, partial},
	{b, partial},
	{b + c + e, partial},
	{a + d, partial},
}

// slotsRows are slots' contents, (a? | (b{1,2}, (c | d{2}))), e.
var slotsRows = []contentRow{
	{e, ""},
	{a + e, ""},
	{b + b2 + c + e, ""},
	{b + d + d + e, ""},
	{b + d + e, partial},
	{b + e, partial},
	{a + c + e, partial},
}

// freeRows are free's contents, (a | (b, c)), d? among children of any name,
// skip: c is the {open content}'s ahead of b; and freeHeld is one codec.Decode
// decodes and DecodeFree leaves undecided, d, ahead of the c its content requires,
// being the {open content}'s.
var freeRows = []contentRow{
	{c + b + z + c + d, ""},
	{b + ck + c, "cvc-type"},
	{b + d, partial},
	{b + z, partial},
}
var freeHeld = []string{b + d + c}

// nestRows are nest's contents, one or more pick of seq's shape, and deepRows
// deep's, one mid of (pick, d) | e.
var nestRows = []contentRow{
	{`<pick>` + b + c + `</pick><pick>` + a + `</pick>`, ""},
	{`<pick>` + b + `</pick>`, partial},
	{`<pick>` + b + c + a + `</pick>`, partial},
}
var deepRows = []contentRow{
	{`<mid k="1"><pick>` + b + c + `</pick>` + d + `</mid>`, ""},
	{`<mid>` + e + `</mid>`, ""},
	{`<mid><pick>` + b + c + `</pick></mid>`, partial},
	{`<mid><pick>` + b + `</pick>` + d + `</mid>`, partial},
}

// wildRows are wild's contents, (b, c) | a child of any name, skip: a c first is
// the wildcard's, whatever it holds.
var wildRows = []contentRow{
	{b + c, ""},
	{c, ""},
	{ck, ""},
	{b, partial},
	{z + c, partial},
	{b + ck, "cvc-type"},
	{b + c + z, partial},
}

// wildsRows are wilds' contents, (a child of any name, skip, | (b, c?))+: a c
// behind b is the sequence's, valid or not, and any other the wildcard's.
var wildsRows = []contentRow{
	{b + c, ""},
	{b + c + ck, ""},
	{ck + b + z + c, ""},
	{z + b + b, ""},
	{b + ck, "cvc-type"},
	{b + cx, "cvc-type"},
}

// laxesRows are laxes' contents, one or two children of any name, lax, | (b, c);
// and laxesHeld are those codec.Decode decodes and DecodeLaxes leaves undecided: a
// b behind a child of the wildcard's, which the wildcard then takes, and a c the
// wildcard takes, of xs:int by its locally declared type, which codec.Decode does
// not assess it by, so that it decodes an ill-typed one too (#2081).
var laxesRows = []contentRow{
	{b + c, ""},
	{h + z, ""},
	{b, partial},
	{b + c + z, partial},
}
var laxesHeld = []string{z + b, c, z + c}

// sumsRows are sums' contents, (a child of any name, skip, | (b, h?))+, h the
// head of a group of h, m and the {abstract} x: an x behind b is the sequence's,
// and invalid; and sumsHeld are those codec.Decode decodes and DecodeSums leaves
// undecided, an x first in an occurrence, the wildcard's.
var sumsRows = []contentRow{
	{b + h + b + m, ""},
	{m + b + m + h, ""},
	{b + x, "cvc-elt"},
	{b + mk, "cvc-type"},
	{b + `<h>x</h>`, "cvc-type"},
}
var sumsHeld = []string{x, z + x}

// voidsRows are voids' contents, (a | (b, (v | c)))+, no child matching v.
var voidsRows = []contentRow{
	{b + c + a, ""},
	{b + `<v>1</v>`, "cvc-elt"},
	{b, partial},
}

// nilsRows are nils' contents, a | (b, c), c nillable.
var nilsRows = []contentRow{
	{b + cn, ""},
	{b + c, ""},
	{cn, partial},
	{b + `<c xsi:nil="true">1</c>`, "cvc-elt"},
}

// kindsRows are kinds' contents, a | (u?, q, n?, r), u of a union, q of
// xs:QName, n of a type of empty content and r of xs:anyType itself.
var kindsRows = []contentRow{
	{a, ""},
	{`<u>true</u><q xmlns:p="urn:p">p:l</q><n k="1"/><r k="v">t<a/></r>`, ""},
	{`<q>l</q><r/>`, ""},
	{`<q>p:l</q><r/>`, "cvc-type"},
	{`<u>1</u><r/>`, partial},
	{`<q>l</q>`, partial},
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
// element; its rows; held, the contents codec.Decode decodes and the entry leaves
// undecided; letters, the children TestDecodeWords strings together; and check,
// which runs checkEntry on doc and names codec.Decode's outcome on it.
type entry struct {
	local   string
	rows    []contentRow
	held    []string
	letters []string
	check   func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with options.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, held, letters []string, options ...codec.Option) entry {
	return entry{local, rows, held, letters, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// abc and abcde are the letters of an entry that holds children of those names,
// and named those of one a wildcard of which takes a child of any name.
var (
	abc   = []string{a, b, b2, c, ck, z}
	abcde = []string{a, b, c, d, e}
	named = []string{b, c, z, ck, cx, h}
)

// entries are the entries of each declaration of alternatives.xsd that holds a
// model group alternative, itself or in a nested type.
var entries = []entry{
	entryOf("seq", DecodeSeq, seqRows, nil, abc, codec.WithBranches[Seq](SeqA{}, SeqSequence{})),
	entryOf("ref", DecodeRef, seqRows, nil, abc, codec.WithBranches[Ref](RefA{}, RefSequence{})),
	entryOf("cho", DecodeCho, choRows, nil, abc, codec.WithBranches[Cho](ChoA{}, ChoChoice{}), codec.WithBranches[ChoChoice2](ChoChoice2B{}, ChoChoice2C{})),
	entryOf("both", DecodeBoth, bothRows, nil, abc, codec.WithBranches[Both](BothChoice{}, BothChoice3{}), codec.WithBranches[BothChoice2](BothChoice2A{}), codec.WithBranches[BothChoice4](BothChoice4B{})),
	entryOf("told", DecodeTold, toldRows, nil, abc, codec.WithBranches[Told](ToldChoice{}, ToldChoice3{}), codec.WithBranches[ToldChoice2](ToldChoice2A{}, ToldChoice2B{}), codec.WithBranches[ToldChoice4](ToldChoice4A{}, ToldChoice4C{})),
	entryOf("held", DecodeHeld, heldRows, nil, abc, codec.WithBranches[HeldChoice](HeldChoiceA{}, HeldChoiceSequence{})),
	entryOf("many", DecodeMany, manyRows, nil, abc, codec.WithBranches[ManyChoice](ManyChoiceA{}, ManyChoiceSequence{})),
	entryOf("few", DecodeFew, fewRows, nil, abc, codec.WithBranches[FewChoice](FewChoiceSequence{}, FewChoiceA{})),
	entryOf("stale", DecodeStale, staleRows, nil, abc, codec.WithBranches[StaleChoice](StaleChoiceSequence{}, StaleChoiceA{})),
	entryOf("runs", DecodeRuns, runsRows, nil, []string{a, b, c, d}, codec.WithBranches[RunsChoice](RunsChoiceA{}, RunsChoiceSequence{})),
	entryOf("skips", DecodeSkips, skipsRows, nil, abcde, codec.WithBranches[Skips](SkipsSequence{}, SkipsE{})),
	entryOf("inner", DecodeInner, innerRows, nil, abcde, codec.WithBranches[InnerChoice](InnerChoiceA{}, InnerChoiceSequence{}), codec.WithBranches[InnerChoiceChoice](InnerChoiceChoiceC{}, InnerChoiceChoiceSequence{})),
	entryOf("lead", DecodeLead, leadRows, nil, abcde, codec.WithBranches[LeadChoice](LeadChoiceSequence{}, LeadChoiceE{}), codec.WithBranches[LeadChoiceChoice](LeadChoiceChoiceA{}, LeadChoiceChoiceChoice{}), codec.WithBranches[LeadChoiceChoiceChoice2](LeadChoiceChoiceChoice2B{}, LeadChoiceChoiceChoice2C{})),
	entryOf("slot", DecodeSlot, slotRows, nil, abcde, codec.WithBranches[SlotChoice](SlotChoiceE{}, SlotChoiceSequence{})),
	entryOf("slots", DecodeSlots, slotsRows, nil, abcde, codec.WithBranches[SlotsChoice](SlotsChoiceA{}, SlotsChoiceSequence{}), codec.WithBranches[SlotsChoiceChoice](SlotsChoiceChoiceC{}, SlotsChoiceChoiceD{})),
	entryOf("free", DecodeFree, freeRows, freeHeld, []string{a, b, c, d, ck, z}, codec.WithBranches[FreeChoice](FreeChoiceA{}, FreeChoiceSequence{})),
	entryOf("nest", DecodeNest, nestRows, nil, []string{`<pick>`, a, b, c, `</pick>`}, codec.WithBranches[Pick](PickA{}, PickSequence{})),
	entryOf("deep", DecodeDeep, deepRows, nil, []string{`<mid>`, `<pick>` + a + `</pick>`, `<pick>` + b + `</pick>`, d, e, `</mid>`}, codec.WithBranches[Pick](PickA{}, PickSequence{}), codec.WithBranches[MidChoice](MidChoiceSequence{}, MidChoiceE{})),
	entryOf("wild", DecodeWild, wildRows, nil, named, codec.WithBranches[Wild](WildSequence{}, WildAny{})),
	entryOf("wilds", DecodeWilds, wildsRows, nil, named, codec.WithBranches[WildsChoice](WildsChoiceAny{}, WildsChoiceSequence{})),
	entryOf("laxes", DecodeLaxes, laxesRows, laxesHeld, named, codec.WithBranches[Laxes](LaxesAny{}, LaxesSequence{})),
	entryOf("sums", DecodeSums, sumsRows, sumsHeld, []string{b, h, m, mk, z}, codec.WithBranches[SumsChoice](SumsChoiceAny{}, SumsChoiceSequence{}), codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupM{})),
	entryOf("voids", DecodeVoids, voidsRows, nil, abc, codec.WithBranches[VoidsChoice](VoidsChoiceA{}, VoidsChoiceSequence{}), codec.WithBranches[VoidsChoiceChoice](VoidsChoiceChoiceV{}, VoidsChoiceChoiceC{})),
	entryOf("nils", DecodeNils, nilsRows, nil, []string{a, b, c, cn, `<c xsi:nil="true">1</c>`}, codec.WithBranches[Nils](NilsA{}, NilsSequence{}), codec.WithBranches[Nillable[int32, struct{}]](Nilled[int32, struct{}]{}, Content[int32, struct{}]{})),
	entryOf("kinds", DecodeKinds, kindsRows, nil, []string{a, `<u>true</u>`, `<q>l</q>`, `<n/>`, `<r/>`}, codec.WithBranches[Kinds](KindsA{}, KindsSequence{}), codec.WithBranches[UUnion](UUnionInt(0), UUnionBoolean(false))),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows: each row's codec outcome is codec.Decode's, each valid document is
// decided to codec.Decode's value and each invalid one undecided, and each held
// content is one codec.Decode decodes and the entry leaves undecided.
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
		for _, content := range e.held {
			doc := document(e.local, content)
			if decided, outcome := e.check(t, schema, doc); decided || outcome != "" {
				t.Errorf("%q: %s's entry decides it: %t; codec.Decode's outcome is %q, want undecided and none", doc, e.local, decided, outcome)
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
// four of its letters: none decides a document codec.Decode charges, or to another
// value, and none leaves undecided one codec.Decode decodes but free's and
// laxes', on words that hold their held contents' order.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		var decodes int
		for _, word := range words(e.letters, 4) {
			doc := document(e.local, word)
			decided, outcome := e.check(t, schema, doc)
			if outcome != "" {
				continue
			}
			decodes++
			if !decided && e.local != "free" && e.local != "laxes" {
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
