package heldgroups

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

// parseSchema parses this package's heldgroups.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("heldgroups.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:heldgroups, holds content,
// binding the prefix xsi.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:heldgroups" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + local + `>`)
}

// in is a child named local holding content.
func in(local, content string) string { return `<` + local + `>` + content + `</` + local + `>` }

// The children the rows string together: a to e, b2 a second value of b's, c2 of
// c's, h, m and u valid where a declaration of heldgroups.xsd holds one, z of no
// declaration, cx of no xs:int, ck and bk carrying an attribute their types do
// not admit, and cn nilled.
const (
	a  = `<a>1</a>`
	b  = `<b>y</b>`
	b2 = `<b>z</b>`
	bk = `<b k="v">y</b>`
	c  = `<c>2</c>`
	c2 = `<c>9</c>`
	cx = `<c>x</c>`
	ck = `<c k="v">2</c>`
	cn = `<c xsi:nil="true"/>`
	d  = `<d>w</d>`
	e  = `<e>3</e>`
	h  = `<h>4</h>`
	m  = `<m>5</m>`
	u  = `<u>true</u>`
	z  = `<z/>`
)

// partial is codec's outcome on content outside a type's content model.
const partial = "cvc-complex-content"

// optionalChoiceRows are optionalChoice's contents, a, (b | c)?, d: the entry
// decides the fourth where the choice is read as an optional b then an optional
// c.
var optionalChoiceRows = []contentRow{
	{a + d, ""},
	{a + b + d, ""},
	{a + c + d, ""},
	{a + b + c + d, partial},
	{a + b + b + d, partial},
	{a + b, partial},
	{a + cx + d, "cvc-type"},
	{a + ck + d, "cvc-type"},
	{a + b + `x` + d, "cvc-complex-type"},
}

// optionalSequenceRows are optionalSequence's contents, a, (b, c)?, d: the entry
// decides the third where a held sequence's last occurrence is not held to its
// particles.
var optionalSequenceRows = []contentRow{
	{a + d, ""},
	{a + b + c + d, ""},
	{a + b + d, partial},
	{a + c + d, partial},
	{a + b + c + b + c + d, partial},
}

// repeatedChoiceRows are repeatedChoice's contents, a, (b | c)+, d.
var repeatedChoiceRows = []contentRow{
	{a + b + d, ""},
	{a + b + c + b2 + b + d, ""},
	{a + d, partial},
	{a + b + d + c, partial},
}

// repeatedSequenceRows are repeatedSequence's contents, a, (b, c)+, d: the entry
// decides the fourth where the next occurrence opens without the test that the
// one before it is whole.
var repeatedSequenceRows = []contentRow{
	{a + b + c + d, ""},
	{a + b + c + b2 + c2 + d, ""},
	{a + d, partial},
	{a + b + b + c + d, partial},
	{a + b + c + b + d, partial},
}

// boundedChoiceRows are boundedChoice's contents, a, (b | c){2,3}, d: the entry
// decides the third where particle.room is read for particle.opens, and the
// fourth where the slot's field is not held to its {min occurs}.
var boundedChoiceRows = []contentRow{
	{a + b + c + d, ""},
	{a + b + b2 + c + d, ""},
	{a + b + c + c + b + d, partial},
	{a + c + d, partial},
	{a + d, partial},
}

// boundedSequenceRows are boundedSequence's contents, a, (b, c){2,2}, d: the
// entry decides the second and the third as boundedChoice's does its third and
// fourth.
var boundedSequenceRows = []contentRow{
	{a + b + c + b2 + c2 + d, ""},
	{a + b + c + b + c + b + c + d, partial},
	{a + b + c + d, partial},
	{a + d, partial},
}

// emptiableRows are emptiable's contents, a, (b? | c){2,3}, d: the entry leaves
// the first two undecided where the {min occurs} of an emptiable repeated choice
// is not lowered to 0.
var emptiableRows = []contentRow{
	{a + d, ""},
	{a + c + d, ""},
	{a + b + c + b2 + d, ""},
	{a + b + c + b + c + d, partial},
}

// runsRows are runs' contents, a?, (b{2,2}, d?, (c{2,3} | e))*. The entry leaves
// the third and the fourth undecided where an occurrence keeps what the one
// before it held, and decides the fifth and the sixth where an occurrence's c is
// not held to its {min occurs}.
var runsRows = []contentRow{
	{"", ""},
	{a + b + b2 + e, ""},
	{b + b2 + d + c + c2 + b2 + b + e, ""},
	{b + b + c + c + c + b + b + d + c2 + c2, ""},
	{b + b + c + b + b + e, partial},
	{b + b + c, partial},
	{b + e, partial},
	{b + b + c + c + c + c, partial},
}

// twoRows are two's contents, an m of (a | n){0,2}, (b, c)?, n of a, (b, c)+.
var twoRows = []contentRow{
	{in("m", ``), ""},
	{in("m", a+in("n", a+b+c+b2+c2)+b+c), ""},
	{in("m", in("n", a+b+c)+in("n", a+b2+c)), ""},
	{in("m", a+a+a), partial},
	{in("m", a+b), partial},
	{in("m", in("n", a)), partial},
	{in("m", in("n", a+b+b+c)), partial},
}

// sharedRows are shared's contents, p of a, (b, c)?, then (b | c)+, then q of
// (b, c)+, d.
var sharedRows = []contentRow{
	{in("p", a) + b + in("q", b+c+d), ""},
	{in("p", a+b+c) + c + b2 + in("q", b+c+b2+c2+d), ""},
	{in("p", a+b) + b + in("q", b+c+d), partial},
	{in("p", a) + in("q", b+c+d), partial},
	{in("p", a) + b + in("q", d), partial},
}

// ownRows are own's contents, a, (b, n)*, n of c, (d | e){0,2}.
var ownRows = []contentRow{
	{a, ""},
	{a + b + in("n", c), ""},
	{a + b + in("n", c+d+e) + b2 + in("n", c2+e), ""},
	{a + b, partial},
	{a + b + in("n", c+d+d+d), partial},
	{a + in("n", c), partial},
}

// nilsRows are nils' contents, (b, c)+, c nillable, then v?, nillable, of a,
// (b, d)?.
var nilsRows = []contentRow{
	{b + cn, ""},
	{b + cn + b2 + c + b + cn, ""},
	{b + c + in("v", a), ""},
	{b + c + in("v", a+b+d), ""},
	{b + cn + `<v xsi:nil="true"/>`, ""},
	{b + `<c xsi:nil="true">1</c>`, "cvc-elt"},
	{b + c + in("v", a+b), partial},
}

// idsRows are ids' contents, (i, r)*, a?, i of xs:ID and r of xs:IDREF; refersRows
// refers', i?, (b, r)?; and withinRows within's, one or more n of i?, (b | r)?. The
// entries decide ids' fourth and refers' third and fourth where holdsRole reads
// no groupSlot.
var idsRows = []contentRow{
	{`<i>k</i><r>k</r>`, ""},
	{`<i>k</i><r>j</r><i>j</i><r>k</r>` + a, ""},
	{`<i>k</i><r>k</r><i>k</i><r>k</r>`, ""},
	{`<i>k</i><r>j</r>`, "cvc-id"},
	{a, ""},
}
var refersRows = []contentRow{
	{`<i>k</i>` + b + `<r>k</r>`, ""},
	{`<i>k</i>`, ""},
	{b + `<r>k</r>`, "cvc-id"},
	{`<i>k</i>` + b + `<r>j</r>`, "cvc-id"},
}
var withinRows = []contentRow{
	{in("n", `<i>k</i>`) + in("n", `<r>k</r>`), ""},
	{in("n", `<i>k</i>`+b) + in("n", ``), ""},
	{in("n", `<r>k</r>`), "cvc-id"},
	{in("n", `<i>k</i>`) + in("n", `<i>k</i>`), "cvc-id"},
}

// mixRows are mix's contents, the mixed a, (b, c)+, (d | n)?, n of the mixed
// (b, c)?, (d | e){2,2}.
var mixRows = []contentRow{
	{`p` + a + `q` + b + `r` + c + `s` + b2 + `t` + c2 + `u` + d + `v`, ""},
	{`p` + a + `q` + b + `r` + c + `s` + `<n>t` + b + `u` + c + `v` + d + `w` + e + `x</n>y`, ""},
	{a + b + c + in("n", e+`t`+e), ""},
	{`p` + a + `q` + b + `r` + c, ""},
	{a + `p` + b + `q` + b + c, partial},
	{a + b + c + in("n", `p`+d), partial},
}

// branchRows are branch's contents, a | (b, (c | e)?); usedRows used's, a | (b,
// (c{2,3}, d)?, e); and deepRows deep's, a, (b | (c, (d, e)?)).
var branchRows = []contentRow{
	{a, ""},
	{b, ""},
	{b + c, ""},
	{b + e, ""},
	{b + c + e, partial},
	{b + c + c, partial},
	{a + c, partial},
}
var usedRows = []contentRow{
	{a, ""},
	{b + e, ""},
	{b + c + c2 + d + e, ""},
	{b + c + c + c2 + d + e, ""},
	{b + c + d + e, partial},
	{b + c + c + e, partial},
	{b + d + e, partial},
	{b + c + c + d + c + c + d + e, partial},
}
var deepRows = []contentRow{
	{a + b, ""},
	{a + c, ""},
	{a + c + d + e, ""},
	{a + c + d, partial},
	{a + b + d + e, partial},
}

// freeRows are free's contents, a, (b, c){0,2} among children of any name, skip,
// and endsRows ends', a, (b | c)+ ahead of such children. free's entry decides the
// fifth where no refusalCases follow an occurrence's opening case.
var freeRows = []contentRow{
	{z + a + b + z + c + z + b2 + c2 + z, ""},
	{a + b + c + b + c + b, ""},
	{a + z, ""},
	{a + bk + c, "cvc-type"},
	{a + b + c + bk + c, "cvc-type"},
	{a + b + ck, "cvc-type"},
	{z + b, partial},
}
var endsRows = []contentRow{
	{a + b + c + z, ""},
	{a + b + z + c, ""},
	{a + z, partial},
	{a + b + ck, "cvc-type"},
}

// noneRows are none's contents, a, b, d, a choice of no particle, optional or of
// any number of occurrences, between any two.
var noneRows = []contentRow{
	{a + b + d, ""},
	{a + z + b + d, partial},
	{a + d, partial},
}

// kindsRows are kinds' contents, (h | u | (r, q))+, a: h the head of a group of h
// and m, u of a union, r of xs:anyType itself and q of xs:QName.
var kindsRows = []contentRow{
	{h + m + u + `<u>7</u>` + h + a, ""},
	{`<r k="v">t<a/></r><q xmlns:p="urn:p">p:l</q>` + m + `<r/><q>l</q>` + a, ""},
	{h + `<r/>` + a, partial},
	{h + `<r/><q>p:l</q>` + a, "cvc-type"},
	{h + `<u>v</u>` + a, "cvc-type"},
	{a, partial},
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
// letters in, in place of its "%"; open, whether its type has an {open content},
// under which the entry leaves some document codec.Decode decodes undecided; and
// check, which runs checkEntry on doc and names codec.Decode's outcome on it.
type entry struct {
	local   string
	rows    []contentRow
	around  string
	letters []string
	open    bool
	check   func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with options.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, around string, letters []string, options ...codec.Option) entry {
	return entry{local, rows, around, letters, local == "free" || local == "ends", func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// abcd are the letters of an entry of children of those names, and ident those of
// one of xs:ID and xs:IDREF children.
var (
	abcd  = []string{a, b, b2, c, d}
	ident = []string{`<i>k</i>`, `<i>j</i>`, `<r>k</r>`, `<r>j</r>`, b}
)

// entries are the entries of heldgroups.xsd's declarations whose content holds a
// group, in its order.
var entries = []entry{
	entryOf("optionalChoice", DecodeOptionalChoice, optionalChoiceRows, "%", abcd, codec.WithBranches[OptionalChoiceChoice](OptionalChoiceChoiceB{}, OptionalChoiceChoiceC{})),
	entryOf("optionalSequence", DecodeOptionalSequence, optionalSequenceRows, "%", abcd),
	entryOf("repeatedChoice", DecodeRepeatedChoice, repeatedChoiceRows, a+"%"+d, abcd, codec.WithBranches[RepeatedChoiceChoice](RepeatedChoiceChoiceB{}, RepeatedChoiceChoiceC{})),
	entryOf("repeatedSequence", DecodeRepeatedSequence, repeatedSequenceRows, a+"%"+d, abcd),
	entryOf("boundedChoice", DecodeBoundedChoice, boundedChoiceRows, a+"%"+d, abcd, codec.WithBranches[BoundedChoiceChoice](BoundedChoiceChoiceB{}, BoundedChoiceChoiceC{})),
	entryOf("boundedSequence", DecodeBoundedSequence, boundedSequenceRows, a+b+"%"+d, abcd),
	entryOf("emptiable", DecodeEmptiable, emptiableRows, a+"%"+d, abcd, codec.WithBranches[EmptiableChoice](EmptiableChoiceB{}, EmptiableChoiceC{})),
	entryOf("runs", DecodeRuns, runsRows, b+"%", []string{b, b2, c, d, e}, codec.WithBranches[RunsSequenceChoice](RunsSequenceChoiceC{}, RunsSequenceChoiceE{})),
	entryOf("two", DecodeTwo, twoRows, in("m", "%"), []string{a, b, c, in("n", a+b+c), in("n", a+b+b)}, codec.WithBranches[MChoice](MChoiceA{}, MChoiceN{})),
	entryOf("shared", DecodeShared, sharedRows, in("p", a+"%")+b+in("q", "%"+d), abcd, codec.WithBranches[SharedChoice](SharedChoiceB{}, SharedChoiceC{})),
	entryOf("own", DecodeOwn, ownRows, a+b+"%", []string{b, d, in("n", c), in("n", c+d+e)}, codec.WithBranches[OwnNChoice](OwnNChoiceD{}, OwnNChoiceE{})),
	entryOf("nils", DecodeNils, nilsRows, "%", []string{b, c, cn, in("v", a+b+d), `<v xsi:nil="true"/>`}, codec.WithBranches[Nillable[int32, struct{}]](Nilled[int32, struct{}]{}, Content[int32, struct{}]{}), codec.WithBranches[Nillable[V, struct{}]](Nilled[V, struct{}]{}, Content[V, struct{}]{})),
	entryOf("ids", DecodeIds, idsRows, "%", ident),
	entryOf("refers", DecodeRefers, refersRows, "%", ident),
	entryOf("within", DecodeWithin, withinRows, in("n", "%"), append([]string{`</n><n>`}, ident...), codec.WithBranches[WithinNChoice](WithinNChoiceB{}, WithinNChoiceR{})),
	entryOf("mix", DecodeMix, mixRows, `p`+a+"%", []string{b, c, d, `q`, in("n", d+`r`+e)}, codec.WithBranches[MixChoice](MixChoiceD{}, MixChoiceN{}), codec.WithBranches[MixNChoice](MixNChoiceD{}, MixNChoiceE{})),
	entryOf("branch", DecodeBranch, branchRows, "%", []string{a, b, c, d, e}, codec.WithBranches[Branch](BranchA{}, BranchSequence{}), codec.WithBranches[BranchChoice](BranchChoiceC{}, BranchChoiceE{})),
	entryOf("used", DecodeUsed, usedRows, b+"%", []string{b, c, c2, d, e}, codec.WithBranches[UsedChoice](UsedChoiceA{}, UsedChoiceSequence{})),
	entryOf("deep", DecodeDeep, deepRows, a+"%", []string{a, b, c, d, e}, codec.WithBranches[DeepChoice](DeepChoiceB{}, DeepChoiceSequence{})),
	entryOf("free", DecodeFree, freeRows, "%", []string{a, b, bk, c, z}),
	entryOf("ends", DecodeEnds, endsRows, a+"%", []string{b, bk, c, z}, codec.WithBranches[EndsChoice](EndsChoiceB{}, EndsChoiceC{})),
	entryOf("none", DecodeNone, noneRows, "%", abcd),
	entryOf("kinds", DecodeKinds, kindsRows, "%"+a, []string{h, m, u, `<r/>`, `<q>l</q>`}, codec.WithBranches[KindsChoice](KindsChoiceH{}, KindsChoiceU{}, KindsChoiceSequence{}), codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupM{}), codec.WithBranches[UUnion](UUnionInt(0), UUnionBoolean(false))),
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

// TestDecodeUnfinished pins contents of free that codec.Decode decodes, its {open
// content} taking a child of the group's names, and free's entry leaves
// undecided: a b behind a b, which opens an occurrence while the last one has no
// c, a child z between the two or not.
func TestDecodeUnfinished(t *testing.T) {
	schema := parseSchema(t)
	for _, content := range []string{a + b + b + c, a + b + z + b + c} {
		doc := document("free", content)
		if decided, outcome := entries[slices.IndexFunc(entries, func(e entry) bool { return e.local == "free" })].check(t, schema, doc); decided || outcome != "" {
			t.Errorf("%q: free's entry decides it: %t; codec.Decode's outcome is %q, want undecided and none", doc, decided, outcome)
		}
	}
}

// TestDecodeAttribute holds used's entry to codec.Decode over its k.
func TestDecodeAttribute(t *testing.T) {
	doc := []byte(`<used xmlns="urn:heldgroups" k="7">` + b + c + c2 + d + e + `</used>`)
	options := []codec.Option{codec.WithBranches[UsedChoice](UsedChoiceA{}, UsedChoiceSequence{})}
	if !checkEntry(t, parseSchema(t), DecodeUsed, options, doc) {
		t.Errorf("%q: used's entry does not decide it", doc)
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
// four of its letters in its around: none decides a document codec.Decode
// charges, or to another value, and none but one whose type has an {open
// content} leaves undecided one codec.Decode decodes.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		var decodes, undecided int
		for _, word := range words(e.letters, 4) {
			doc := document(e.local, strings.ReplaceAll(e.around, "%", word))
			decided, outcome := e.check(t, schema, doc)
			if outcome != "" {
				continue
			}
			decodes++
			if decided {
				continue
			}
			undecided++
			if !e.open {
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			}
		}
		if decodes == undecided {
			t.Errorf("%s: its entry decides none of the %d words codec.Decode decodes", e.local, decodes)
		}
		t.Logf("%s: codec.Decode decodes %d words, of which the entry leaves %d undecided", e.local, decodes, undecided)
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
