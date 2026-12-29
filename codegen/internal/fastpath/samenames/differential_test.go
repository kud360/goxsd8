package samenames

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

// parseSchema parses this package's samenames.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("samenames.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:samenames, holds content,
// binding the prefix xsi.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:samenames" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + local + `>`)
}

// in is a child named local holding content.
func in(local, content string) string { return `<` + local + `>` + content + `</` + local + `>` }

// The children the rows string together, each of a value of its own, so that a
// child held by another particle than codec.Decode's is an unequal value: a, a2
// and a3 of a's, and x of no declaration.
const (
	a  = `<a>1</a>`
	a2 = `<a>2</a>`
	a3 = `<a>3</a>`
	b  = `<b>4</b>`
	b2 = `<b>5</b>`
	z  = `<z>6</z>`
	x  = `<x/>`

	h  = `<h>10</h>`
	hm = `<hm>11</hm>`
	ha = `<ha>12</ha>`
	v  = `<v>13</v>`
	vm = `<vm>14</vm>`

	h1 = `<h1>20</h1>`
	h2 = `<h2>21</h2>`
	hs = `<hs>22</hs>`
	k  = `<k>23</k>`
	km = `<km>24</km>`
	kn = `<kn>25</kn>`
)

// partial is codec's outcome on content outside a type's content model.
const partial = "cvc-complex-content"

// openMemberRows are openMember's contents, (ref h, z, ha) interleaved with any
// skip, and openHeadRows openHead's, (ref v, z, v): the entry decides the first
// two of each where openAttributes refuses the name of an abstract declaration,
// ha or v, only where no start case admits it.
var openMemberRows = []contentRow{
	{ha + hm + z + ha, "cvc-elt"},
	{z + ha + hm + z + ha, "cvc-elt"},
	{hm + z + ha, ""},
	{h + x + z + x + ha + x, ""},
	{hm + z, partial},
}
var openHeadRows = []contentRow{
	{v + vm + z + v, "cvc-elt"},
	{z + v + vm + z + v, "cvc-elt"},
	{vm + z + v, ""},
	{x + vm + x + z + v, ""},
	{vm + z, partial},
}

// spreadRows are spread's contents, a, a?, z, a. The entry leaves the second
// undecided where z's start case requires a child of a?, and decides the third
// where a? takes two, the fourth where the last a takes a child ahead of z, and
// the fifth where no test requires a child of the last a.
var spreadRows = []contentRow{
	{a + a2 + z + a3, ""},
	{a + z + a3, ""},
	{a + a2 + a3 + z + a, partial},
	{a + a2 + a3, partial},
	{a + a2 + z, partial},
	{a + z + z + a, partial},
}

// spreadMixedRows are spreadMixed's, spread's in mixed content.
var spreadMixedRows = []contentRow{
	{`p` + a + `q` + a2 + `r` + z + `s` + a3 + `t`, ""},
	{`p` + a + `q` + z + `r` + a3 + `s`, ""},
	{`p` + a + `q` + a2 + `r` + a3 + `s` + z + `t` + a, partial},
	{`p` + a + `q` + a2 + `r` + z + `s`, partial},
}

// splicedRows are the contents of spliced and of groupSequence, a, (a).
var splicedRows = []contentRow{
	{a + a2, ""},
	{a, partial},
	{a + a2 + a3, partial},
}

// boundedRows are bounded's contents, a{2,2}, a?: the entry leaves the first two
// undecided where startCases.file files a particle's cases ahead of those
// there, decides the third where particle.short tests nothing, and, where
// particle.room does, the fourth and, to another value, the second.
var boundedRows = []contentRow{
	{a + a2, ""},
	{a + a2 + a3, ""},
	{a, partial},
	{a + a2 + a3 + a, partial},
}

// heldAfterRows are heldAfter's contents, a, (a{1,2})?: the entry decides the
// fourth where particle.room tests nothing.
var heldAfterRows = []contentRow{
	{a, ""},
	{a + a2, ""},
	{a + a2 + a3, ""},
	{a + a2 + a3 + a, partial},
	{"", partial},
}

// heldBeforeRows are heldBefore's contents, a, (b)?, z, b.
var heldBeforeRows = []contentRow{
	{a + b + z + b2, ""},
	{a + z + b2, ""},
	{a + b + z, partial},
	{a + b + b2, partial},
}

// heldBoundedRows are heldBounded's contents, a, (a{2,2}, z?){0,2}, b?.
var heldBoundedRows = []contentRow{
	{a, ""},
	{a + a2 + a3, ""},
	{a + a2 + a3 + z + a + a2 + b, ""},
	{a + a2 + a3 + a + a2 + z + b, ""},
	{a + a2, partial},
	{a + a2 + z + a3, partial},
	{a + a2 + a3 + a + a2 + a3 + a, partial},
}

// heldRows are held's contents, (a, b?, z, a){0,3}.
var heldRows = []contentRow{
	{"", ""},
	{a + b + z + a2, ""},
	{a + z + a2 + a3 + z + a, ""},
	{a + z + a2 + a3 + b + z + a + a2 + z + a3, ""},
	{a + z, partial},
	{a + a2 + z + a3, partial},
	{a + z + a2 + a3, partial},
}

// heldRunRows are heldRun's contents, (a, z, a{2,2}){1,2}, and those of
// heldRunNest behind its b: the last particle's a continues an occurrence that
// holds one of its two, and opens the next one behind both, so the entry leaves
// the first two undecided where the case that opens comes first.
var heldRunRows = []contentRow{
	{a + z + a2 + a3, ""},
	{a + z + a2 + a3 + a + z + a2 + a3, ""},
	{a + z + a2, partial},
	{a + z + a2 + a3 + a, partial},
	{a + z + a2 + a + z + a2 + a3, partial},
}

// choiceAfterRows are the contents of choiceAfter and of groupChoice, a,
// (a | b), and choiceBeforeRows choiceBefore's, (b | z), b.
var choiceAfterRows = []contentRow{
	{a + a2, ""},
	{a + b, ""},
	{a, partial},
	{b + a, partial},
	{a + a2 + b, partial},
}
var choiceBeforeRows = []contentRow{
	{b + b2, ""},
	{z + b, ""},
	{b, partial},
	{b + z, partial},
}

// choicesRows are choices' contents, (a | b), (a | b).
var choicesRows = []contentRow{
	{a + a2, ""},
	{b + a, ""},
	{a + b, ""},
	{a, partial},
	{a + b + a2, partial},
}

// groupThenRows are groupThen's contents, (b, a)?, a, choiceThenRows
// choiceThen's, ((b, a) | z), a, and groupGroupRows groupGroup's, (b, a)?,
// (a | z). Behind b, the first group's a and the a behind that group may both
// admit an a, so the entry leaves the first of the first two undecided where
// particleSource files a group's cases behind every other particle's, and the
// first two of the third where it files them ahead of those there.
var groupThenRows = []contentRow{
	{b + a + a2, ""},
	{a, ""},
	{b + a, partial},
	{b + a + a2 + a3, partial},
}
var choiceThenRows = []contentRow{
	{b + a + a2, ""},
	{z + a, ""},
	{b + a, partial},
	{b + z + a, partial},
}
var groupGroupRows = []contentRow{
	{b + a + a2, ""},
	{b + a + z, ""},
	{a, ""},
	{b + a, partial},
	{b + z, partial},
}

// thenGroupRows are thenGroup's contents, a{2,2}, (a, b)?, groupRunRows
// groupRun's, z, (a{2,2}, a?)?, and choiceRunRows choiceRun's, ((a{2,2}, a?) |
// z): the entry leaves the first two of each undecided where the cases of the
// later a come ahead of those of the a{2,2}.
var thenGroupRows = []contentRow{
	{a + a2, ""},
	{a + a2 + a3 + b, ""},
	{a, partial},
	{a + a2 + a3, partial},
	{a + a2 + b, partial},
}
var groupRunRows = []contentRow{
	{z + a + a2, ""},
	{z + a + a2 + a3, ""},
	{z, ""},
	{z + a, partial},
	{z + a + a2 + a3 + a, partial},
}
var choiceRunRows = []contentRow{
	{a + a2, ""},
	{a + a2 + a3, ""},
	{z, ""},
	{a, partial},
	{a + a2 + z, partial},
}

// withinRows are within's contents, ((a, b, a) | b), betweenRows between's,
// ((a, b) | b), insideRows inside's, ((a, b, a) | z), and repeatedRows
// repeated's, ((a, b, a) | b)*. The entry leaves the first two of
// within's undecided where the start case of a choice's leaf tests no index.
var withinRows = []contentRow{
	{a + b + a2, ""},
	{b, ""},
	{a + b, partial},
	{b + a, partial},
}
var betweenRows = []contentRow{
	{a + b, ""},
	{b, ""},
	{a, partial},
	{b + b2, partial},
}
var insideRows = []contentRow{
	{a + b + a2, ""},
	{z, ""},
	{a + b, partial},
	{a + b + z, partial},
}
var repeatedRows = []contentRow{
	{"", ""},
	{b + a + b2 + a2 + b, ""},
	{a + b + a2 + a3 + b2 + a, ""},
	{a + b + b2, partial},
	{a + b, partial},
}

// repeatedRunRows are repeatedRun's contents, ((a, b, a{2,2}) | z){1,2}.
var repeatedRunRows = []contentRow{
	{a + b + a2 + a3, ""},
	{a + b + a2 + a3 + a + b + a2 + a3, ""},
	{z + a + b + a2 + a3, ""},
	{a + b + a2, partial},
	{a + b + a2 + z, partial},
	{a + b + a2 + a + b + a2 + a3, partial},
}

// sharedRows are shared's contents, (ref h1, ref h2).
var sharedRows = []contentRow{
	{hs + hs, ""},
	{h1 + h2, ""},
	{hs, partial},
	{h2 + hs, partial},
}

// sharedRunsRows are sharedRuns' contents, (ref h1+, z, ref h2+): the entry
// leaves the first two undecided where only h1's start case admits hs, and
// decides the third where h2's particle takes a child ahead of z.
var sharedRunsRows = []contentRow{
	{h1 + hs + z + hs + h2, ""},
	{hs + z + hs, ""},
	{hs + h2, partial},
	{hs + z + h1, partial},
	{hs + z, partial},
}

// chainRows are chain's contents, (ref k+, z, ref kn+): the entry decides the
// second where the start case of kn's particle admits km, and, where that case
// comes first and tests no required particle, decides the third and leaves the
// first undecided.
var chainRows = []contentRow{
	{km + k + kn + z + kn, ""},
	{kn + z + km, partial},
	{kn + kn, partial},
}

// headFirstRows are headFirst's contents, (ref k, ref km), and memberFirstRows
// memberFirst's, (ref km, ref k).
var headFirstRows = []contentRow{
	{k + km, ""},
	{kn + kn, ""},
	{km + k, partial},
}
var memberFirstRows = []contentRow{
	{km + k, ""},
	{kn + km, ""},
	{k + km, partial},
}

// abstractHeadRows are abstractHead's contents, (ref v, v): the second v is the
// local declaration's, and the first the abstract one's.
var abstractHeadRows = []contentRow{
	{vm + v, ""},
	{v + v, "cvc-elt"},
	{vm + vm, partial},
	{v, "cvc-elt"},
}

// abstractGroupRows are abstractGroup's contents, (b, ref v ?, z)?, v: the entry
// gives the v behind b to the last particle, which leaves the group's occurrence
// without its z.
var abstractGroupRows = []contentRow{
	{b + vm + z + v, ""},
	{b + z + v, ""},
	{v, ""},
	{b + v + z + v, "cvc-elt"},
	{b + v, "cvc-elt"},
	{b + vm + v, partial},
}

// memberLocalRows are memberLocal's contents, ((ref k | b), km).
var memberLocalRows = []contentRow{
	{km + km, ""},
	{k + km, ""},
	{b + km, ""},
	{km, partial},
	{km + k, partial},
}

// localRefRows are localRef's contents, (hm, ref hm?), the first hm a local
// declaration's.
var localRefRows = []contentRow{
	{hm, ""},
	{hm + hm, ""},
	{hm + hm + hm, partial},
	{"", partial},
}

// suppliedRows are supplied's contents, a defaulting to 1 and then to 2: the
// entry decides the first two to another value where the second takes the
// first's default.
var suppliedRows = []contentRow{
	{`<a/><a/>`, ""},
	{a3 + `<a/>`, ""},
	{`<a/>` + a3, ""},
	{`<a/>`, partial},
}

// an is an a nilled.
const an = `<a xsi:nil="true"/>`

// nilsRows are nils' contents, a{2,2}, a? nillable, b?: the entry decides the
// fourth, its nilled a the second particle's, where particle.short tests
// nothing.
var nilsRows = []contentRow{
	{a + a2, ""},
	{a + a2 + an, ""},
	{a + a2 + a3 + b, ""},
	{a + an, "cvc-elt"},
	{an + a + a2, "cvc-elt"},
	{a + a2 + an + a3, partial},
}

// The children refused's rows string together: aq valid of A, a its required q
// lacking and ar an attribute A does not admit beside it.
const (
	aq  = `<a q="1"/>`
	aq2 = `<a q="2"/>`
	aq3 = `<a q="3"/>`
	ar  = `<a q="1" r="2"/>`
)

// refusedRows are refused's contents, a, a?, any skip, a of the type A: the entry
// leaves the first and the third undecided where refusalCases tests the name
// alone, and decides the fourth where the second particle has no refusal case.
var refusedRows = []contentRow{
	{aq + aq2 + aq3, ""},
	{aq + x, ""},
	{aq + aq2 + ar, ""},
	{aq + ar, "cvc-complex-type"},
	{ar + x, "cvc-complex-type"},
	{aq + `<a/>` + x, "cvc-complex-type"},
	{aq, partial},
}

// optionalRows are optional's contents, a, any skip ?, a.
var optionalRows = []contentRow{
	{a + a2, ""},
	{a + x + a2, ""},
	{a + b + a2, ""},
	{a + a2 + a3, partial},
	{a + x, partial},
}

// optionalHeadRows are optionalHead's contents, (ref v, any skip ?, v).
var optionalHeadRows = []contentRow{
	{vm + v, ""},
	{vm + x + v, ""},
	{v + v, "cvc-elt"},
	{v + x + v, "cvc-elt"},
	{vm + v + v, partial},
}

// openRows are open's contents, (a, z, a) interleaved with any skip.
var openRows = []contentRow{
	{a + z + a2, ""},
	{a + a2 + z + a3, ""},
	{a + z + a2 + a3, ""},
	{z + a + a2 + z + a3 + x, ""},
	{a + a2 + z, partial},
	{z + a, partial},
}

// matchedRows are matched's contents, z, any of urn:samenames strict: its match
// spread is of a type of a repeated name.
var matchedRows = []contentRow{
	{z + in("spread", a+a2+z+a3), ""},
	{z + in("spread", a+z+a3), ""},
	{z + in("spread", a+a2+z), partial},
	{z + in("within", b+a), partial},
	{z + in("spread", a+a2+a3+z+a), partial},
}

// ti is a t whose {type table} selects I, holding content, and td one whose
// selects T.
func ti(content string) string { return `<t kind="i">` + content + `</t>` }
func td(content string) string { return `<t>` + content + `</t>` }

// tabledRows are tabled's contents, t, z, t?, each t by its {type table} of I,
// (a, z, a) of xs:int, or of T, of xs:decimal.
var tabledRows = []contentRow{
	{ti(a+z+a2) + z + td(`<a>1.5</a>`+z+a), ""},
	{td(a+z+`<a>1.5</a>`) + z + ti(a+z+a2), ""},
	{td(a+z+a2) + z, ""},
	{td(a+z+a2) + z + ti(a+z+`<a>1.5</a>`), "cvc-type"},
	{ti(a+z) + z, partial},
	{td(a+z+a2) + td(a+z+a2), partial},
}

// idsRows are ids' contents, a, z, a?, each a an xs:ID, which one element, their
// parent, may bind twice.
var idsRows = []contentRow{
	{`<a>i</a>` + z + `<a>j</a>`, ""},
	{`<a>i</a>` + z, ""},
	{`<a>i</a>` + z + `<a>i</a>`, ""},
	{`<a>i</a>` + `<a>j</a>` + z, partial},
}

// selectedRows are selected's contents, a, z, a under a unique over its as, and
// fieldRows field's, a?, z, a? under one whose field is its a: the entry decides
// the second and the fourth where the site of the unique holds one of its as.
var selectedRows = []contentRow{
	{a + z + a2, ""},
	{a + z + a, "cvc-identity-constraint"},
	{a + a2 + z, partial},
}
var fieldRows = []contentRow{
	{a + z, ""},
	{z + a, ""},
	{z, ""},
	{a + z + a2, "cvc-identity-constraint"},
}

// behind returns rows each of whose contents is behind first.
func behind(first string, rows []contentRow) []contentRow {
	after := make([]contentRow, len(rows))
	for i, r := range rows {
		after[i] = contentRow{first + r.content, r.codec}
	}
	return after
}

// under returns rows each of whose contents is a child named local's.
func under(local string, rows []contentRow) []contentRow {
	within := make([]contentRow, len(rows))
	for i, r := range rows {
		within[i] = contentRow{in(local, r.content), r.codec}
	}
	return within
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
// letters in, in place of its "%"; open, whether the entry leaves some document
// codec.Decode decodes undecided, its type having an {open content} beside an
// {abstract} declaration; and check, which runs checkEntry on doc and names
// codec.Decode's outcome on it.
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
	return entry{local, rows, around, letters, local == "openMember" || local == "openHead", func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// ab are the letters of an entry of children of those names, and pair and trio
// those of one of refs to h1 and h2 and of one to k or below it.
var (
	ab   = []string{a, a2, b, z}
	pair = []string{h1, h2, hs, z}
	trio = []string{k, km, kn, z}
)

// The codec.WithBranches of the interfaces more than one entry reaches.
var (
	hBranches  = codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupHm{})
	vBranches  = codec.WithBranches[VSubstitutionGroup](VSubstitutionGroupVm{})
	h1Branches = codec.WithBranches[H1SubstitutionGroup](H1SubstitutionGroupH1{}, H1SubstitutionGroupHs{})
	h2Branches = codec.WithBranches[H2SubstitutionGroup](H2SubstitutionGroupH2{}, H2SubstitutionGroupHs{})
	kBranches  = codec.WithBranches[KSubstitutionGroup](KSubstitutionGroupK{}, KSubstitutionGroupKm{}, KSubstitutionGroupKn{})
	kmBranches = codec.WithBranches[KmSubstitutionGroup](KmSubstitutionGroupKm{}, KmSubstitutionGroupKn{})
)

// entries are the entries of the declarations of samenames.xsd that give a name
// to two particles, or reach a type that does, in its order.
var entries = []entry{
	entryOf("openMember", DecodeOpenMember, openMemberRows, "%", []string{h, hm, ha, z, x}, hBranches),
	entryOf("openHead", DecodeOpenHead, openHeadRows, "%", []string{v, vm, z, x}, vBranches),
	entryOf("spread", DecodeSpread, spreadRows, "%", ab),
	entryOf("spreadMixed", DecodeSpreadMixed, spreadMixedRows, a+"%", []string{a, a2, z, `t`}),
	entryOf("spreadNest", DecodeSpreadNest, under("n", spreadRows), in("n", "%"), ab),
	entryOf("spreadAll", DecodeSpreadAll, under("n", spreadRows), b+in("n", "%"), ab),
	entryOf("spliced", DecodeSpliced, splicedRows, "%", ab),
	entryOf("bounded", DecodeBounded, boundedRows, "%", ab),
	entryOf("heldAfter", DecodeHeldAfter, heldAfterRows, "%", ab),
	entryOf("heldBefore", DecodeHeldBefore, heldBeforeRows, "%", []string{a, b, b2, z}),
	entryOf("heldBounded", DecodeHeldBounded, heldBoundedRows, a+a2+"%", ab),
	entryOf("held", DecodeHeld, heldRows, a+"%"+a, ab),
	entryOf("heldRun", DecodeHeldRun, heldRunRows, a+z+"%"+z+a+a2, ab),
	entryOf("heldRunNest", DecodeHeldRunNest, behind(b, heldRunRows), b+a+z+"%"+z+a+a2, ab),
	entryOf("heldNest", DecodeHeldNest, under("n", heldAfterRows), in("n", "%"), ab),
	entryOf("choiceAfter", DecodeChoiceAfter, choiceAfterRows, "%", ab, codec.WithBranches[ChoiceAfterChoice](ChoiceAfterChoiceA{}, ChoiceAfterChoiceB{})),
	entryOf("choiceBefore", DecodeChoiceBefore, choiceBeforeRows, "%", []string{a, b, b2, z}, codec.WithBranches[ChoiceBeforeChoice](ChoiceBeforeChoiceB{}, ChoiceBeforeChoiceZ{})),
	entryOf("choices", DecodeChoices, choicesRows, "%", ab, codec.WithBranches[ChoicesChoice](ChoicesChoiceA{}, ChoicesChoiceB{}), codec.WithBranches[ChoicesChoice2](ChoicesChoice2A{}, ChoicesChoice2B{})),
	entryOf("groupThen", DecodeGroupThen, groupThenRows, "%", ab),
	entryOf("choiceThen", DecodeChoiceThen, choiceThenRows, "%", ab, codec.WithBranches[ChoiceThenChoice](ChoiceThenChoiceSequence{}, ChoiceThenChoiceZ{})),
	entryOf("thenGroup", DecodeThenGroup, thenGroupRows, "%", ab),
	entryOf("groupGroup", DecodeGroupGroup, groupGroupRows, "%", ab, codec.WithBranches[GroupGroupChoice](GroupGroupChoiceA{}, GroupGroupChoiceZ{})),
	entryOf("groupRun", DecodeGroupRun, groupRunRows, "%", ab),
	entryOf("choiceRun", DecodeChoiceRun, choiceRunRows, "%", ab, codec.WithBranches[ChoiceRun](ChoiceRunSequence{}, ChoiceRunZ{})),
	entryOf("groupSequence", DecodeGroupSequence, splicedRows, "%", ab),
	entryOf("groupChoice", DecodeGroupChoice, choiceAfterRows, "%", ab, codec.WithBranches[GroupChoiceChoice](GroupChoiceChoiceA{}, GroupChoiceChoiceB{})),
	entryOf("within", DecodeWithin, withinRows, "%", ab, codec.WithBranches[Within](WithinSequence{}, WithinB{})),
	entryOf("between", DecodeBetween, betweenRows, "%", ab, codec.WithBranches[Between](BetweenSequence{}, BetweenB{})),
	entryOf("inside", DecodeInside, insideRows, "%", ab, codec.WithBranches[Inside](InsideSequence{}, InsideZ{})),
	entryOf("repeated", DecodeRepeated, repeatedRows, a+b+"%", ab, codec.WithBranches[RepeatedChoice](RepeatedChoiceSequence{}, RepeatedChoiceB{})),
	entryOf("repeatedRun", DecodeRepeatedRun, repeatedRunRows, a+b+"%"+b+a+a2, ab, codec.WithBranches[RepeatedRunChoice](RepeatedRunChoiceSequence{}, RepeatedRunChoiceZ{})),
	entryOf("withinNest", DecodeWithinNest, under("n", withinRows), in("n", "%"), ab, codec.WithBranches[Within2](Within2Sequence{}, Within2B{})),
	entryOf("shared", DecodeShared, sharedRows, "%", pair, h1Branches, h2Branches),
	entryOf("sharedRuns", DecodeSharedRuns, sharedRunsRows, "%", pair, h1Branches, h2Branches),
	entryOf("chain", DecodeChain, chainRows, "%", trio, kBranches),
	entryOf("headFirst", DecodeHeadFirst, headFirstRows, "%", trio, kBranches, kmBranches),
	entryOf("memberFirst", DecodeMemberFirst, memberFirstRows, "%", trio, kBranches, kmBranches),
	entryOf("abstractHead", DecodeAbstractHead, abstractHeadRows, "%", []string{v, vm, x}, vBranches),
	entryOf("abstractGroup", DecodeAbstractGroup, abstractGroupRows, "%", []string{v, vm, b, z}, vBranches),
	entryOf("memberLocal", DecodeMemberLocal, memberLocalRows, "%", []string{k, km, kn, b}, codec.WithBranches[MemberLocalChoice](MemberLocalChoiceK{}, MemberLocalChoiceB{}), kBranches),
	entryOf("localRef", DecodeLocalRef, localRefRows, "%", []string{h, hm, x}),
	entryOf("supplied", DecodeSupplied, suppliedRows, "%", []string{a3, `<a/>`, b}),
	entryOf("nils", DecodeNils, nilsRows, "%", []string{a, a2, an, b}, codec.WithBranches[Nillable[int32, struct{}]](Nilled[int32, struct{}]{}, Content[int32, struct{}]{})),
	entryOf("refused", DecodeRefused, refusedRows, "%", []string{aq, aq2, ar, `<a/>`, x}),
	entryOf("optional", DecodeOptional, optionalRows, "%", []string{a, a2, b, x}),
	entryOf("optionalHead", DecodeOptionalHead, optionalHeadRows, "%", []string{v, vm, x}, vBranches),
	entryOf("open", DecodeOpen, openRows, "%", []string{a, a2, z, x}),
	entryOf("matched", DecodeMatched, matchedRows, z+in("spread", "%"), ab),
	entryOf("tabled", DecodeTabled, tabledRows, td(a+z+a2)+z+ti("%"), append([]string{`<a>1.5</a>`}, ab...), codec.WithBranches[TabledT](TabledTI{}, TabledTT{})),
	entryOf("ids", DecodeIds, idsRows, "%", []string{`<a>i</a>`, `<a>j</a>`, z}),
	entryOf("selected", DecodeSelected, selectedRows, "%", ab),
	entryOf("field", DecodeField, fieldRows, "%", ab),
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
// four of its letters in its around: none decides a document codec.Decode
// charges, or to another value, and none but one whose open is true leaves
// undecided one codec.Decode decodes.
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
