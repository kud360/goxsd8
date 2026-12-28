package substitutions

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

// parseSchema parses this package's substitutions.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("substitutions.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:substitutions, holds
// content, after entityDTD where local is entity.
func document(local, content string) []byte {
	prolog := ""
	if local == "entity" {
		prolog = entityDTD
	}
	return []byte(prolog + `<` + local + ` xmlns="urn:substitutions">` + content + `</` + local + `>`)
}

// entityDTD declares the unparsed entity a.
const entityDTD = `<!DOCTYPE entity [<!NOTATION n SYSTEM "n"><!ENTITY a SYSTEM "a.bin" NDATA n>]>`

// onceRows are once's contents, sequence(h), h's group h, m and n: a child of
// each member, held in its own branch, and no more than one.
var onceRows = []contentRow{
	{`<h>true</h>`, ""},
	{`<m>1</m>`, ""},
	{`<n>true</n>`, ""},
	// Valid under h's type and not n's.
	{`<n>false</n>`, "cvc-type"},
	// One child of each of two members is two of the one particle.
	{`<h>1</h><m>1</m>`, "cvc-complex-content"},
	{`<n>true</n><m>1</m>`, "cvc-complex-content"},
	{`<h>x</h>`, "cvc-type"},
	{``, "cvc-complex-content"},
	{`<i>1</i>`, "cvc-complex-content"},
	{`<m xmlns="">1</m>`, "cvc-complex-content"},
}

// optRows are opt's contents, sequence(h?, i), h's field the bare interface,
// nil where no member is.
var optRows = []contentRow{
	{`<i>1</i>`, ""},
	{`<h>0</h><i>1</i>`, ""},
	{`<m>0</m><i>1</i>`, ""},
	{`<m>0</m><h>0</h><i>1</i>`, "cvc-complex-content"},
	{`<m>0</m>`, "cvc-complex-content"},
	{`<i>1</i><m>0</m>`, "cvc-complex-content"},
}

// manyRows are many's contents, sequence(h+), of mixed members in document
// order.
var manyRows = []contentRow{
	{`<m>1</m><h>0</h><n>true</n><m>0</m>`, ""},
	{`<n>true</n><n>true</n><h>1</h>`, ""},
	{`<m>1</m>`, ""},
	{`<m>1</m><n>false</n>`, "cvc-type"},
	{``, "cvc-complex-content"},
}

// twoToThreeRows are twoToThree's contents, sequence(h{2,3}): the {min occurs}
// and the {max occurs} each count the children of every member together.
var twoToThreeRows = []contentRow{
	{`<h>1</h><m>0</m>`, ""},
	{`<n>true</n><m>0</m><h>1</h>`, ""},
	{`<m>0</m>`, "cvc-complex-content"},
	{`<h>1</h><m>0</m><n>true</n><m>1</m>`, "cvc-complex-content"},
}

// abstractHeadRows are abstractHead's contents, sequence(ah), ah abstract, its
// group ah, am, the abstract ta and tm, substitutable through ta alone.
var abstractHeadRows = []contentRow{
	{`<am>1</am>`, ""},
	{`<tm>1</tm>`, ""},
	{`<ah>1</ah>`, "cvc-elt"},
	{`<ta>1</ta>`, "cvc-elt"},
	{`<am>1</am><tm>1</tm>`, "cvc-complex-content"},
}

// abstractSiblingRows are abstractSibling's contents, sequence(ah{2,2}, ta), ta
// a local element of the name of an abstract declaration of ah's group.
var abstractSiblingRows = []contentRow{
	{`<am>1</am><tm>1</tm><ta>1</ta>`, ""},
	{`<am>1</am><ta>1</ta>`, "cvc-elt"},
	{`<am>1</am><ta>1</ta><ta>1</ta>`, "cvc-elt"},
	{`<ta>1</ta>`, "cvc-elt"},
}

// abstractGapRows are abstractGap's contents, sequence(ah?, i, ta), ta
// abstractSibling's.
var abstractGapRows = []contentRow{
	{`<i>1</i><ta>1</ta>`, ""},
	{`<tm>1</tm><i>1</i><ta>1</ta>`, ""},
	{`<ta>1</ta><i>1</i><ta>1</ta>`, "cvc-elt"},
	{`<ta>1</ta>`, "cvc-elt"},
}

// derivedRows are derived's contents, sequence(ch{1,2}), ch of CT, sequence(b),
// and cm of its extension CE, sequence(b, c) with an attribute k.
var derivedRows = []contentRow{
	{`<cm><b>1</b><c>3</c></cm>`, ""},
	{`<ch><b>1</b></ch><cm k="v"><b>1</b><c>3</c></cm>`, ""},
	{`<ch><b>1</b></ch>`, ""},
	// Valid under ch's type and not cm's, and the reverse.
	{`<cm><b>1</b></cm>`, "cvc-complex-content"},
	{`<ch><b>1</b><c>3</c></ch>`, "cvc-complex-content"},
	{`<ch k="v"><b>1</b></ch>`, "cvc-complex-type"},
	{`<ch><b>1</b></ch><ch><b>1</b></ch><cm><b>1</b><c>3</c></cm>`, "cvc-complex-content"},
}

// loneThenRows are loneThen's contents, sequence(lone?, i), lone abstract and
// alone in its group.
var loneThenRows = []contentRow{
	{`<i>1</i>`, ""},
	{`<lone>1</lone><i>1</i>`, "cvc-elt"},
	{`<i>1</i><i>1</i>`, "cvc-complex-content"},
}

// loneOnlyRows are loneOnly's contents, sequence(lone?), which no child fills,
// and loneSlot's, sequence(choice(lone?)), whose choice is emptiable.
var loneOnlyRows = []contentRow{
	{``, ""},
	{"\n ", ""},
	{`<lone>1</lone>`, "cvc-elt"},
	{`<h>1</h>`, "cvc-complex-content"},
}

// heldRows are held's contents, sequence+(h, i), held as []HeldSequence, a
// child of any member of h opening the next occurrence.
var heldRows = []contentRow{
	{`<h>1</h><i>1</i>`, ""},
	{`<m>1</m><i>1</i><n>true</n><i>2</i><h>0</h><i>3</i>`, ""},
	{`<m>1</m><i>1</i><n>true</n>`, "cvc-complex-content"},
	{`<m>1</m><h>1</h><i>1</i>`, "cvc-complex-content"},
	{`<i>1</i>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
}

// pickedRows are picked's contents, choice{1,3}(h, i), one branch value per
// occurrence, h's holding a branch value of its own.
var pickedRows = []contentRow{
	{`<m>1</m><i>3</i><h>0</h>`, ""},
	{`<m>1</m><n>true</n>`, ""},
	{`<i>3</i>`, ""},
	{`<m>1</m><h>1</h><n>true</n><i>1</i>`, "cvc-complex-content"},
	{`<n>false</n>`, "cvc-type"},
	{``, "cvc-complex-content"},
}

// runsRows are runs' contents, choice+(h{2,2}, i), each occurrence of h two
// children, of any two members.
var runsRows = []contentRow{
	{`<m>1</m><h>0</h>`, ""},
	{`<m>1</m><h>0</h><i>1</i><n>true</n><n>true</n><h>1</h><m>0</m>`, ""},
	{`<m>1</m>`, "cvc-complex-content"},
	{`<m>1</m><i>1</i>`, "cvc-complex-content"},
	{`<m>1</m><h>0</h><n>true</n>`, "cvc-complex-content"},
}

// siblingsRows are siblings' contents, choice{1,1000}(e1, foo), foo local and
// unqualified, of xs:int, where e1's member foo is qualified, of xs:boolean:
// each child goes to the particle its expanded name selects.
var siblingsRows = []contentRow{
	{`<foo>true</foo><foo xmlns="">7</foo><e1>0</e1>`, ""},
	{`<foo xmlns="">1</foo><foo>1</foo>`, ""},
	{`<foo>7</foo>`, "cvc-type"},
	{`<foo xmlns="">true</foo>`, "cvc-type"},
}

// slotRows are slot's contents, sequence(i, choice(h{1,2}, ch)), the choice
// held in Slot's bare interface field Choice.
var slotRows = []contentRow{
	{`<i>1</i><m>1</m>`, ""},
	{`<i>1</i><m>1</m><h>0</h>`, ""},
	{`<i>1</i><cm><b>1</b><c>2</c></cm>`, ""},
	{`<i>1</i>`, "cvc-complex-content"},
	{`<i>1</i><m>1</m><h>0</h><n>true</n>`, "cvc-complex-content"},
	{`<i>1</i><m>1</m><ch><b>1</b></ch>`, "cvc-complex-content"},
	{`<i>1</i><cm><b>1</b><c>2</c></cm><ch><b>1</b></ch>`, "cvc-complex-content"},
}

// innerRows are inner's contents, sequence(t), t of the named type ST,
// sequence(h{1,2}, i?).
var innerRows = []contentRow{
	{`<t><m>1</m></t>`, ""},
	{`<t><m>1</m><n>true</n><i>1</i></t>`, ""},
	{`<t><n>false</n></t>`, "cvc-type"},
	{`<t><m>1</m><n>true</n><h>1</h></t>`, "cvc-complex-content"},
	{`<t/>`, "cvc-complex-content"},
}

// innerChoiceRows are innerChoice's contents, sequence(t), t of the named type
// PT, choice(h, i).
var innerChoiceRows = []contentRow{
	{`<t><n>true</n></t>`, ""},
	{`<t><i>1</i></t>`, ""},
	{`<t><m>1</m><h>1</h></t>`, "cvc-complex-content"},
	{`<t><m>x</m></t>`, "cvc-type"},
	{`<t/>`, "cvc-complex-content"},
}

// innerLoneRows are innerLone's contents, sequence(t), t of the named type LT,
// sequence(lone?).
var innerLoneRows = []contentRow{
	{`<t/>`, ""},
	{`<t> </t>`, ""},
	{`<t><lone>1</lone></t>`, "cvc-elt"},
}

// namelessRows are nameless' contents, sequence(seq?, pick?, few?, outer?),
// each child of an anonymous type holding a ref to h: seq's sequence(h{1,2},
// i?), pick's choice(h, i), few's sequence{1,2}(h, i), held, and outer's
// sequence(in), in of the anonymous type sequence(h).
var namelessRows = []contentRow{
	{``, ""},
	{`<seq><m>1</m><n>true</n><i>1</i></seq><pick><n>true</n></pick>` +
		`<few><h>0</h><i>1</i><m>1</m><i>2</i></few><outer><in><m>0</m></in></outer>`, ""},
	{`<pick><i>1</i></pick>`, ""},
	{`<seq><n>false</n></seq>`, "cvc-type"},
	{`<seq><m>1</m><n>true</n><h>1</h></seq>`, "cvc-complex-content"},
	{`<pick><m>1</m><h>1</h></pick>`, "cvc-complex-content"},
	{`<few><h>0</h><i>1</i><m>1</m></few>`, "cvc-complex-content"},
	{`<few><h>0</h><i>1</i><m>1</m><i>2</i><n>true</n><i>3</i></few>`, "cvc-complex-content"},
	{`<outer><in><n>false</n></in></outer>`, "cvc-type"},
	{`<outer><in><h>1</h><m>1</m></in></outer>`, "cvc-complex-content"},
	{`<outer><h>1</h></outer>`, "cvc-complex-content"},
}

// groupedRows are grouped's contents, GT's, sequence(t), t of the anonymous
// type sequence(h{1,2}).
var groupedRows = []contentRow{
	{`<t><n>true</n><h>0</h></t>`, ""},
	{`<t><n>false</n></t>`, "cvc-type"},
	{`<t><m>1</m><n>true</n><h>1</h></t>`, "cvc-complex-content"},
	{`<t/>`, "cvc-complex-content"},
}

// besideRows are beside's contents, sequence(e1*, foo?), foo siblings' local.
var besideRows = []contentRow{
	{`<foo>1</foo><e1>1</e1><foo xmlns="">7</foo>`, ""},
	{`<foo xmlns="">7</foo>`, ""},
	{``, ""},
	{`<foo xmlns="">7</foo><foo>1</foo>`, "cvc-complex-content"},
	{`<foo xmlns="">7</foo><foo xmlns="">7</foo>`, "cvc-complex-content"},
}

// blendRows are blend's contents, sequence(wide+), whose members are of
// xs:anyType itself, held raw, of a leaf type and of the complex type CT.
var blendRows = []contentRow{
	{`<wl>1</wl><wide a="1">t<z/></wide><wn><b>2</b></wn><wl>3</wl>`, ""},
	{`<wide/>`, ""},
	{`<wl>x</wl>`, "cvc-type"},
	{`<wn><b>x</b></wn>`, "cvc-type"},
	{`<wl a="1">1</wl>`, "cvc-type"},
	{`<wn>t<b>2</b></wn>`, "cvc-complex-type"},
}

// topsRows are tops' contents, sequence(top+), whose members t1 and t2 are
// each of an anonymous type sequence(e), e of the anonymous type sequence(b),
// b of xs:int under t1 and of xs:boolean under t2.
var topsRows = []contentRow{
	{`<t1><e><b>7</b></e></t1><t2><e><b>true</b></e></t2><top>t</top>`, ""},
	{`<t2><e><b>0</b></e></t2><t1><e><b>0</b></e></t1>`, ""},
	{`<t1><e><b>true</b></e></t1>`, "cvc-type"},
	{`<t2><e><b>7</b></e></t2>`, "cvc-type"},
	{`<t1><e/></t1>`, "cvc-complex-content"},
	{`<t2/>`, "cvc-complex-content"},
}

// namesRows are names' contents, sequence(qh+), each value resolved under its
// own child's bindings.
var namesRows = []contentRow{
	{`<qm xmlns:p="urn:p">p:l</qm><qh xmlns:p="urn:q">p:l</qh>`, ""},
	{`<qm>l</qm>`, ""},
	{`<qm xmlns:p="urn:p">p:l</qm><qm>p:l</qm>`, "cvc-type"},
}

// entityRows are entity's contents, sequence(eh+), under entityDTD.
var entityRows = []contentRow{
	{`<em>a</em><eh>b</eh>`, ""},
	{`<em>b</em>`, "cvc-type"},
	{`<eh>b</eh><em>a</em>`, ""},
}

// sealedRows are sealed's contents, sequence(sealedHead+), sealedHead abstract,
// its members sc, choice(b, c), and su, a union of xs:int and xs:boolean, no
// member of a leaf type beside them.
var sealedRows = []contentRow{
	{`<su>1</su><sc><b>1</b></sc><su>true</su><sc><c>t</c></sc>`, ""},
	{`<sc><b>1</b></sc>`, ""},
	{`<su>false</su>`, ""},
	{`<sc><b>1</b></sc><su>x</su>`, "cvc-type"},
	{`<su>1</su><sc/>`, "cvc-complex-content"},
	{`<sealedHead/>`, "cvc-elt"},
	{``, "cvc-complex-content"},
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
// seam", codec.Decode called with options, the WithBranches option of each
// sealed interface T holds, and reports whether decode decided doc.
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
		t.Errorf("%q: the entry of %T decides %#v, codec.Decode gives (%#v, %v)", doc, got, got, want, cerr)
	}
	return true
}

// entry is one declaration's entry under test: the local name of its
// document element, its rows, and check, which runs checkEntry on doc and
// names codec.Decode's outcome on it.
type entry struct {
	local string
	rows  []contentRow
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, whose sealed
// interfaces' branches the options give.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, options ...codec.Option) entry {
	return entry{local, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// The branches of each group's interface, and of CT's member.
var (
	hBranches      = codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupM{}, HSubstitutionGroupN{})
	ahBranches     = codec.WithBranches[AhSubstitutionGroup](AhSubstitutionGroupAm{}, AhSubstitutionGroupTm{})
	chBranches     = codec.WithBranches[ChSubstitutionGroup](ChSubstitutionGroupCh{}, ChSubstitutionGroupCm{})
	loneBranches   = codec.WithBranches[LoneSubstitutionGroup]()
	wideBranches   = codec.WithBranches[WideSubstitutionGroup](WideSubstitutionGroupWide{}, WideSubstitutionGroupWl{}, WideSubstitutionGroupWn{})
	topBranches    = codec.WithBranches[TopSubstitutionGroup](TopSubstitutionGroupTop{}, TopSubstitutionGroupT1{}, TopSubstitutionGroupT2{})
	qhBranches     = codec.WithBranches[QhSubstitutionGroup](QhSubstitutionGroupQh{}, QhSubstitutionGroupQm{})
	ehBranches     = codec.WithBranches[EhSubstitutionGroup](EhSubstitutionGroupEh{}, EhSubstitutionGroupEm{})
	sealedBranches = codec.WithBranches[SealedHeadSubstitutionGroup](SealedHeadSubstitutionGroupSc{}, SealedHeadSubstitutionGroupSu{})
	e1Branches     = codec.WithBranches[E1SubstitutionGroup](E1SubstitutionGroupE1{}, E1SubstitutionGroupFoo{})
)

// entries are the entries, in substitutions.xsd's order.
var entries = []entry{
	entryOf("once", DecodeOnce, onceRows, hBranches),
	entryOf("opt", DecodeOpt, optRows, hBranches),
	entryOf("many", DecodeMany, manyRows, hBranches),
	entryOf("twoToThree", DecodeTwoToThree, twoToThreeRows, hBranches),
	entryOf("abstractHead", DecodeAbstractHead, abstractHeadRows, ahBranches),
	entryOf("abstractSibling", DecodeAbstractSibling, abstractSiblingRows, ahBranches),
	entryOf("abstractGap", DecodeAbstractGap, abstractGapRows, ahBranches),
	entryOf("derived", DecodeDerived, derivedRows, chBranches),
	entryOf("loneThen", DecodeLoneThen, loneThenRows, loneBranches),
	entryOf("loneOnly", DecodeLoneOnly, loneOnlyRows, loneBranches),
	entryOf("loneSlot", DecodeLoneSlot, loneOnlyRows, loneBranches, codec.WithBranches[LoneSlotChoice](LoneSlotChoiceLone{})),
	entryOf("held", DecodeHeld, heldRows, hBranches),
	entryOf("picked", DecodePicked, pickedRows, hBranches, codec.WithBranches[PickedChoice](PickedChoiceH{}, PickedChoiceI{})),
	entryOf("runs", DecodeRuns, runsRows, hBranches, codec.WithBranches[RunsChoice](RunsChoiceH{}, RunsChoiceI{})),
	entryOf("siblings", DecodeSiblings, siblingsRows, e1Branches, codec.WithBranches[SiblingsChoice](SiblingsChoiceE1{}, SiblingsChoiceFoo{})),
	entryOf("slot", DecodeSlot, slotRows, hBranches, chBranches, codec.WithBranches[SlotChoice](SlotChoiceH{}, SlotChoiceCh{})),
	entryOf("inner", DecodeInner, innerRows, hBranches),
	entryOf("innerChoice", DecodeInnerChoice, innerChoiceRows, hBranches, codec.WithBranches[PT](PTH{}, PTI{})),
	entryOf("innerLone", DecodeInnerLone, innerLoneRows, loneBranches),
	entryOf("nameless", DecodeNameless, namelessRows, hBranches, codec.WithBranches[Pick](PickH{}, PickI{})),
	entryOf("grouped", DecodeGrouped, groupedRows, hBranches),
	entryOf("beside", DecodeBeside, besideRows, e1Branches),
	entryOf("blend", DecodeBlend, blendRows, wideBranches),
	entryOf("tops", DecodeTops, topsRows, topBranches),
	entryOf("names", DecodeNames, namesRows, qhBranches),
	entryOf("entity", DecodeEntity, entityRows, ehBranches),
	entryOf("sealed", DecodeSealed, sealedRows, sealedBranches, codec.WithBranches[Sc](ScB{}, ScC{}), codec.WithBranches[Su](SuUnionInt(0), SuUnionBoolean(false))),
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
		for _, row := range e.rows {
			doc := document(e.local, row.content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if row.codec == "" && !decided {
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			}
		}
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
