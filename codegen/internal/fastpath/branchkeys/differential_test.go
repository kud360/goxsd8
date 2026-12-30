package branchkeys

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

// parseSchema parses this package's branchkeys.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("branchkeys.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:branchkeys, holds
// content, binding the prefix xsi.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:branchkeys" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + local + `>`)
}

// partial is codec's outcome on content outside a type's content model.
const partial = "cvc-complex-content"

// charged is codec's outcome on a document a unique, a key or a keyref charges.
const charged = "cvc-identity-constraint"

// runsRows are runs' contents, (t+ | u+)+, keyed over t and u.
var runsRows = []contentRow{
	{`<t>1</t><u>2</u><t>3</t>`, ""},
	{`<t>1</t><t>2</t><u>3</u><u>4</u>`, ""},
	{`<t>1</t><u>1</u>`, charged},
	{`<t>1</t><u>2</u><t>1</t>`, charged},
	{`<t>1</t><t>1</t>`, charged},
	{`<t>1</t> <v/>`, partial},
}

// onceRows are once's contents, t{1,2} | u, unique over t.
var onceRows = []contentRow{
	{`<t>1</t><t>2</t>`, ""},
	{`<u>1</u>`, ""},
	{`<t>1</t><t>1</t>`, charged},
	{`<t>1</t><t>2</t><t>3</t>`, partial},
	{`<t>1</t><u>2</u>`, partial},
}

// loneRows are lone's contents, c, keyed by an attribute c has not, so that
// no document is valid (cvc-identity-constraint clause 4.2.1).
var loneRows = []contentRow{
	{`<c/>`, charged},
	{`<c i="1"/>`, charged},
	{``, partial},
}

// crossRows are cross's contents, (t1 | t2)+, each of an optional Id, unique
// over t1 by Id, a keyref to it over t2 by Id.
var crossRows = []contentRow{
	{`<t1><Id>a</Id></t1><t2><Id>a</Id></t2>`, ""},
	{`<t2><Id>a</Id></t2><t1><Id>a</Id></t1>`, ""},
	{`<t1/><t2/>`, ""},
	{`<t2/><t1/><t1/>`, ""},
	{`<t1><Id>a</Id></t1><t2><Id>b</Id></t2>`, charged},
	{`<t2><Id>a</Id></t2><t1/>`, charged},
	{`<t1><Id>a</Id></t1><t2><Id>a</Id></t2><t1><Id>a</Id></t1>`, charged},
}

// belowRows are below's contents, (t+ | u+)+ of a row each, keyed by row.
var belowRows = []contentRow{
	{`<t><row>1</row></t><u><row>2</row></u><t><row>11</row></t>`, ""},
	{`<t><row>1</row></t><u><row>1</row></u>`, charged},
	{`<t><row>1</row></t><u><row>2</row></u><u><row>2</row></u>`, charged},
	{`<t><row>1</row></t><u/>`, partial},
}

// mixRows are mix's contents, (c | (d, e*) | (f | g))+, keyed over all five.
var mixRows = []contentRow{
	{`<c>1</c><d>2</d><e>3</e><e>4</e><f>5</f><g>6</g>`, ""},
	{`<d>1</d><d>2</d><e>3</e>`, ""},
	{`<c>1</c><d>2</d><e>1</e>`, charged},
	{`<d>1</d><e>2</e><e>2</e>`, charged},
	{`<d>1</d><f>1</f>`, charged},
	{`<f>1</f><g>1</g>`, charged},
	{`<d>1</d><c>1</c>`, charged},
	{`<e>1</e>`, partial},
}

// nilsRows are nils' contents, (t+ | u+)+, nillable, keyed by @i, which a
// nilled one has as any other.
var nilsRows = []contentRow{
	{`<t i="1" xsi:nil="true"/><u i="2"/><t i="3"/>`, ""},
	{`<t i="1" xsi:nil="true"/><u i="1"/>`, charged},
	{`<t i="1"></t><u i="1" xsi:nil="true"/>`, charged},
	{`<t i="1"></t><u/>`, charged},
	{`<t xsi:nil="true"/>`, charged},
}

// pairsRows are pairs' contents, (c{1,2}, d?)+, itself unique by c, of which
// a second one is charged (clause 3).
var pairsRows = []contentRow{
	{`<c>1</c>`, ""},
	{`<c>1</c><d>2</d>`, ""},
	{`<c>1</c><c>2</c>`, charged},
	{`<c>1</c><d>1</d><c>2</c>`, charged},
	{`<d>1</d>`, partial},
}

// refsRows are refs' contents, hd+ or its member m, unique over hd.
var refsRows = []contentRow{
	{`<hd>1</hd><m>1</m>`, ""},
	{`<m>1</m><m>1</m>`, ""},
	{`<hd>1</hd><hd>2</hd>`, ""},
	{`<hd>1</hd><m>2</m><hd>1</hd>`, charged},
	{``, partial},
}

// throughRows are through's contents, w+ of hd or m, keyed over w by hd.
var throughRows = []contentRow{
	{`<w><hd>1</hd></w><w><hd>2</hd></w>`, ""},
	{`<w><hd>1</hd></w><w><m>2</m></w>`, charged},
	{`<w><m>2</m></w>`, charged},
	{`<w><hd>1</hd></w><w><hd>1</hd></w>`, charged},
	{`<w/>`, partial},
}

// eitherRows are either's contents, (hd or m)?, v, itself keyed by hd|m.
var eitherRows = []contentRow{
	{`<hd>1</hd><v>2</v>`, ""},
	{`<m>1</m><v>2</v>`, ""},
	{`<v>2</v>`, charged},
	{`<hd>1</hd><m>1</m><v>2</v>`, partial},
}

// besideRows are beside's contents, (hd or m | t)+, keyed over every child.
var besideRows = []contentRow{
	{`<hd>1</hd><m>2</m><t>3</t>`, ""},
	{`<hd>1</hd><m>1</m>`, charged},
	{`<m>1</m><t>1</t>`, charged},
	{`<t>1</t><t>1</t>`, charged},
}

// memsRows are mems' contents, one or more of kl, of a string, kr, of a row,
// and kc, of a choice of t and u, keyed over kr and kc by row|t|u.
var memsRows = []contentRow{
	{`<kr><row>1</row></kr><kc><t>2</t></kc><kc><u>3</u></kc><kl>1</kl><kl>1</kl>`, ""},
	{`<kl>1</kl>`, ""},
	{`<kr><row>1</row></kr><kc><u>1</u></kc>`, charged},
	{`<kr><row>1</row></kr><kl>1</kl><kr><row>1</row></kr>`, charged},
	{`<kc><t>1</t></kc><kc><u>1</u></kc>`, charged},
	{`<kc/>`, partial},
}

// slotRows are slot's contents, a sequence of (t | u)+, keyed over both.
var slotRows = []contentRow{
	{`<t>1</t><u>2</u>`, ""},
	{`<t>1</t><u>1</u>`, charged},
	{`<t>1</t><u>2</u><t>1</t>`, charged},
	{``, partial},
}

// optRows are opt's contents, v, (t | u)?, itself keyed by t|u.
var optRows = []contentRow{
	{`<v>1</v><t>1</t>`, ""},
	{`<v>1</v><u>1</u>`, ""},
	{`<v>1</v>`, charged},
	{`<v>1</v><t>1</t><u>1</u>`, partial},
}

// heldRows are held's contents, v, (t, u?)+, unique over every child.
var heldRows = []contentRow{
	{`<v>1</v><t>2</t><u>3</u><t>4</t>`, ""},
	{`<v>1</v><t>1</t>`, charged},
	{`<v>1</v><t>2</t><u>1</u>`, charged},
	{`<v>1</v><t>2</t><t>2</t>`, charged},
	{`<v>1</v><t>2</t><u>3</u><t>4</t><u>3</u>`, charged},
	{`<v>1</v>`, partial},
}

// heldoptRows are heldopt's contents, v, (t, u?)?, itself keyed by t.
var heldoptRows = []contentRow{
	{`<v>1</v><t>1</t><u>1</u>`, ""},
	{`<v>1</v><t>1</t>`, ""},
	{`<v>1</v>`, charged},
	{`<v>1</v><u>1</u>`, partial},
}

// picksRows are picks' contents, w+ of t | u, keyed over w by t|u.
var picksRows = []contentRow{
	{`<w><t>1</t></w><w><u>2</u></w><w><t>3</t></w>`, ""},
	{`<w><t>1</t></w><w><u>1</u></w>`, charged},
	{`<w><u>1</u></w><w><u>1</u></w>`, charged},
	{`<w><t>1</t><u>1</u></w>`, partial},
	{`<w/>`, partial},
}

// innerRows are inner's contents, w+ of t | u, v?, unique over w/*|v.
var innerRows = []contentRow{
	{`<w><t>1</t></w><w><u>2</u></w><v>3</v>`, ""},
	{`<w><t>1</t></w>`, ""},
	{`<w><t>1</t></w><w><u>1</u></w>`, charged},
	{`<w><t>1</t></w><v>1</v>`, charged},
	{`<w><t>1</t></w><w><t>1</t></w>`, charged},
}

// optpickRows are optpick's contents, w? of t | u, itself keyed by either.
var optpickRows = []contentRow{
	{`<w><t>1</t></w>`, ""},
	{`<w><u>1</u></w>`, ""},
	{``, charged},
	{`<w/>`, partial},
}

// allpickRows are allpick's contents, an all of w? of t | u and v, itself
// keyed by w/t|w/u.
var allpickRows = []contentRow{
	{`<v>1</v><w><t>1</t></w>`, ""},
	{`<w><u>1</u></w><v>1</v>`, ""},
	{`<v>1</v>`, charged},
	{`<w><t>1</t></w>`, partial},
}

// usesRows are uses' contents, w+ of (t | u)? and @i, unique over w by t and
// @i.
var usesRows = []contentRow{
	{`<w i="1"><t>1</t></w><w i="2"><t>1</t></w><w i="1"><t>2</t></w>`, ""},
	{`<w i="1"></w><w i="1"></w><w i="1"><u>1</u></w><w i="1"><u>1</u></w>`, ""},
	{`<w><t>1</t></w><w><t>1</t></w>`, ""},
	{`<w i="1"><t>1</t></w><w i="1"><t>1</t></w>`, charged},
}

// flatRows are flat's contents, w+ of (t{1,2} | u)+, unique over every t.
var flatRows = []contentRow{
	{`<w><t>1</t><u>1</u><t>2</t></w><w><u>1</u></w><w><t>3</t></w>`, ""},
	{`<w><t>1</t><u>2</u><t>1</t></w>`, charged},
	{`<w><t>1</t></w><w><u>1</u><t>1</t></w>`, charged},
	{`<w/>`, partial},
}

// slotsRows are slots' contents, w+ of (t | u)?, v?, keyed over w by t.
var slotsRows = []contentRow{
	{`<w><t>1</t></w><w><t>2</t><v>1</v></w>`, ""},
	{`<w><t>1</t></w><w><u>2</u></w>`, charged},
	{`<w/>`, charged},
	{`<w><v>1</v></w>`, charged},
	{`<w><t>1</t></w><w><t>1</t><v>2</v></w>`, charged},
	{`<w><t>1</t><u>1</u></w>`, partial},
}

// heldsRows are helds' contents, w+ of (t, u)?, v?, unique over w by u.
var heldsRows = []contentRow{
	{`<w><t>1</t><u>1</u></w><w><t>1</t><u>2</u><v>1</v></w>`, ""},
	{`<w><v>1</v></w><w><v>1</v></w><w/><w/>`, ""},
	{`<w><t>1</t><u>1</u></w><w><t>2</t><u>1</u></w>`, charged},
	{`<w><t>1</t></w>`, partial},
}

// nestedRows are nested's contents, n+ of an all of w? of t | u and v, keyed
// over n by w/t|w/u.
var nestedRows = []contentRow{
	{`<n><w><t>1</t></w><v>1</v></n><n><v>1</v><w><u>2</u></w></n>`, ""},
	{`<n><w><t>1</t></w><v>1</v></n><n><v>1</v><w><u>1</u></w></n>`, charged},
	{`<n><v>1</v></n>`, charged},
	{`<n><w><t>1</t></w></n>`, partial},
}

// twosRows are twos' contents, h+ of q | v, q of t | u, unique over h by
// q/t|q/u|v.
var twosRows = []contentRow{
	{`<h><q><t>1</t></q></h><h><q><u>2</u></q></h><h><v>3</v></h>`, ""},
	{`<h><q><t>1</t></q></h><h><q><u>1</u></q></h>`, charged},
	{`<h><q><u>1</u></q></h><h><v>1</v></h>`, charged},
	{`<h><v>1</v></h><h><v>1</v></h>`, charged},
	{`<h><q></q></h>`, partial},
}

// nilpickRows are nilpick's contents, w+ of t | u, nillable, unique over
// every t.
var nilpickRows = []contentRow{
	{`<w><t>1</t></w><w xsi:nil="true"/><w><u>1</u></w><w><t>2</t></w><w xsi:nil="true"/>`, ""},
	{`<w><t>1</t></w><w xsi:nil="true"/><w><t>1</t></w>`, charged},
	{`<w/>`, partial},
}

// nilrootRows are nilroot's contents, t | u, itself nillable and keyed by
// t|u; TestDecodeRoots holds its nilled document.
var nilrootRows = []contentRow{
	{`<t>1</t>`, ""},
	{`<u>1</u>`, ""},
	{``, partial},
	{`<t>1</t><u>1</u>`, partial},
}

// rootRows are root's contents, t | u, itself keyed by t|u, and keyed over
// every child.
var rootRows = []contentRow{
	{`<t>1</t>`, ""},
	{`<u>1</u>`, ""},
	{``, partial},
}

// soleRows are sole's contents, t | u, itself keyed by t.
var soleRows = []contentRow{
	{`<t>1</t>`, ""},
	{`<u>1</u>`, charged},
}

// Each from mrunsRows on are the contents, with text in every gap, of a mixed
// type at each level, that of the entry above whose name follows the m but for
// mmix's, whose choice occurs once, itself keyed by c|e|f|g, and for mslot's
// and mnests'.
var mrunsRows = []contentRow{
	{`p <t>1</t> q <u>2</u> r <t>3</t> s`, ""},
	{`<t>1</t><u>2</u>`, ""},
	{`p <t>1</t> q <u>1</u> r`, charged},
	{`p <t>1</t> q <u>2</u> r <t>1</t> s`, charged},
}

var mmixRows = []contentRow{
	{`p <c>1</c> q`, ""},
	{`p <d>1</d> q <e>2</e> r`, ""},
	{`p <f>1</f> q`, ""},
	{`<g>1</g> q`, ""},
	{`p <d>1</d> q`, charged},
	{`p <d>1</d> q <e>2</e> r <e>3</e> s`, partial},
}

var mrefsRows = []contentRow{
	{`p <hd>1</hd> q <m>1</m> r <hd>2</hd> s`, ""},
	{`p <hd>1</hd> q <m>2</m> r <hd>1</hd> s`, charged},
	{`p`, partial},
}

var mthroughRows = []contentRow{
	{`p<w>q <hd>1</hd> r</w>s<w><hd>2</hd></w>t`, ""},
	{`p<w>q <hd>1</hd> r</w>s<w>q <m>2</m> r</w>t`, charged},
	{`p<w>q <hd>1</hd> r</w>s<w>q <hd>1</hd> r</w>t`, charged},
}

var meitherRows = []contentRow{
	{`p <hd>1</hd> q <v>2</v> r`, ""},
	{`p <m>1</m> q <v>2</v> r`, ""},
	{`p <v>2</v> q`, charged},
}

// mslotRows are mslot's contents, (t | u)?, (v, x?)*, unique over every
// child.
var mslotRows = []contentRow{
	{`p <t>1</t> q <v>2</v> r <x>3</x> s <v>4</v> t`, ""},
	{`p`, ""},
	{`p <u>1</u> q <v>2</v> r <x>1</x> s`, charged},
	{`p <u>1</u> q <v>2</v> r <v>2</v> s`, charged},
	{`p <u>1</u> q <v>1</v> r`, charged},
}

// mnestsRows are mnests' contents, w* of t | u, f? of (t{1,2} | u)+, s? of (t
// | u)?, v?, and n?, nillable, of t | u, unique over every t and itself by
// n/u|s/u.
var mnestsRows = []contentRow{
	{`p<w>q <t>1</t> r</w>s<w><u>1</u></w>t<f>u <t>2</t> v <u>1</u> w <t>3</t> x</f>y<s>z <t>4</t> a <v>1</v> b</s>c<n>d <u>1</u> e</n>f`, ""},
	{`<w><t>1</t></w><n xsi:nil="true"/>`, ""},
	{`<w>q <t>1</t> r</w>s<f>u <u>1</u> v <t>1</t> w</f>`, charged},
	{`p<f><t>1</t></f>q<s>r <t>1</t> s</s>`, charged},
	{`<w><t>1</t></w><s><v>1</v></s><n>p <t>1</t> q</n>`, charged},
	{`p<s><u>1</u></s>q<n><u>2</u></n>r`, charged},
	{`<s><u>1</u></s><n xsi:nil="true"/>`, ""},
	{`<w><t>1</t></w><n xsi:nil="true"/><w><t>1</t></w>`, partial},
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
	codec.WithBranches[Kc](KcT{}, KcU{}),
	codec.WithBranches[RunsChoice](RunsChoiceT{}, RunsChoiceU{}),
	codec.WithBranches[Once](OnceT{}, OnceU{}),
	codec.WithBranches[Lone](LoneC{}),
	codec.WithBranches[CrossChoice](CrossChoiceT1{}, CrossChoiceT2{}),
	codec.WithBranches[BelowChoice](BelowChoiceT{}, BelowChoiceU{}),
	codec.WithBranches[MixChoice](MixChoiceC{}, MixChoiceSequence{}, MixChoiceChoice{}),
	codec.WithBranches[MixChoiceChoice2](MixChoiceChoice2F{}, MixChoiceChoice2G{}),
	codec.WithBranches[NilsChoice](NilsChoiceT{}, NilsChoiceU{}),
	codec.WithBranches[PairsSequence](PairsSequenceC{}, PairsSequenceD{}),
	codec.WithBranches[HdSubstitutionGroup](HdSubstitutionGroupHd{}, HdSubstitutionGroupM{}),
	codec.WithBranches[BesideChoice](BesideChoiceHd{}, BesideChoiceT{}),
	codec.WithBranches[KSubstitutionGroup](KSubstitutionGroupKl{}, KSubstitutionGroupKr{}, KSubstitutionGroupKc{}),
	codec.WithBranches[SlotChoice](SlotChoiceT{}, SlotChoiceU{}),
	codec.WithBranches[OptChoice](OptChoiceT{}, OptChoiceU{}),
	codec.WithBranches[Pick](PickT{}, PickU{}),
	codec.WithBranches[PickUseChoice](PickUseChoiceT{}, PickUseChoiceU{}),
	codec.WithBranches[FlatTChoice](FlatTChoiceT{}, FlatTChoiceU{}),
	codec.WithBranches[SlotsTChoice](SlotsTChoiceT{}, SlotsTChoiceU{}),
	codec.WithBranches[TwoT](TwoTQ{}, TwoTV{}),
	codec.WithBranches[Nilroot](NilrootT{}, NilrootU{}),
	codec.WithBranches[Root](RootT{}, RootU{}),
	codec.WithBranches[Sole](SoleT{}, SoleU{}),
	codec.WithBranches[StrungChoice](StrungChoiceT{}, StrungChoiceU{}),
	codec.WithBranches[MrunsChoice](MrunsChoiceT{}, MrunsChoiceU{}),
	codec.WithBranches[MmixChoice](MmixChoiceC{}, MmixChoiceSequence{}, MmixChoiceChoice{}),
	codec.WithBranches[MmixChoiceChoice2](MmixChoiceChoice2F{}, MmixChoiceChoice2G{}),
	codec.WithBranches[MslotChoice](MslotChoiceT{}, MslotChoiceU{}),
	codec.WithBranches[MPickChoice](MPickChoiceT{}, MPickChoiceU{}),
	codec.WithBranches[MFlatChoice](MFlatChoiceT{}, MFlatChoiceU{}),
	codec.WithBranches[MSlotsChoice](MSlotsChoiceT{}, MSlotsChoiceU{}),
	codec.WithBranches[Nillable[AttT, AttTAttributes]](Nilled[AttT, AttTAttributes]{}, Content[AttT, AttTAttributes]{}),
	codec.WithBranches[Nillable[Pick, struct{}]](Nilled[Pick, struct{}]{}, Content[Pick, struct{}]{}),
	codec.WithBranches[Nillable[Nilroot, struct{}]](Nilled[Nilroot, struct{}]{}, Content[Nilroot, struct{}]{}),
	codec.WithBranches[Nillable[MPick, struct{}]](Nilled[MPick, struct{}]{}, Content[MPick, struct{}]{}),
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with branches.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, letters ...string) entry {
	return entry{local, rows, letters, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, branches...)
		return checkEntry(t, schema, decode, branches, doc), codecOutcome(err)
	}}
}

// entries are the entries of branchkeys.xsd's declarations that carry an identity
// constraint, in its order, but for the two TestDecodeRoots alone reads.
var entries = []entry{
	entryOf("runs", DecodeRuns, runsRows, `<t>1</t>`, `<u>1</u>`, `<u>2</u>`),
	entryOf("once", DecodeOnce, onceRows, `<t>1</t>`, `<t>2</t>`, `<u>1</u>`),
	entryOf("lone", DecodeLone, loneRows),
	entryOf("cross", DecodeCross, crossRows, `<t1><Id>a</Id></t1>`, `<t2><Id>a</Id></t2>`, `<t2><Id>b</Id></t2>`, `<t1/>`, `<t2/>`),
	entryOf("below", DecodeBelow, belowRows, `<t><row>1</row></t>`, `<u><row>1</row></u>`, `<u><row>2</row></u>`),
	entryOf("mix", DecodeMix, mixRows, `<c>1</c>`, `<d>2</d>`, `<e>1</e>`, `<e>3</e>`, `<f>1</f>`, `<g>4</g>`),
	entryOf("nils", DecodeNils, nilsRows, `<t i="1"></t>`, `<u i="1"></u>`, `<u i="2"></u>`, `<t/>`, `<u i="1" xsi:nil="true"/>`, `<t i="2" xsi:nil="true"/>`),
	entryOf("pairs", DecodePairs, pairsRows, `<c>1</c>`, `<c>2</c>`, `<d>1</d>`),
	entryOf("refs", DecodeRefs, refsRows, `<hd>1</hd>`, `<m>1</m>`, `<m>2</m>`),
	entryOf("through", DecodeThrough, throughRows, `<w><hd>1</hd></w>`, `<w><hd>2</hd></w>`, `<w><m>2</m></w>`),
	entryOf("either", DecodeEither, eitherRows, `<hd>1</hd>`, `<m>1</m>`, `<v>1</v>`),
	entryOf("beside", DecodeBeside, besideRows, `<hd>1</hd>`, `<m>1</m>`, `<t>1</t>`, `<m>2</m>`),
	entryOf("mems", DecodeMems, memsRows, `<kl>1</kl>`, `<kr><row>1</row></kr>`, `<kc><t>1</t></kc>`, `<kc><u>2</u></kc>`),
	entryOf("slot", DecodeSlot, slotRows, `<t>1</t>`, `<u>1</u>`, `<u>2</u>`),
	entryOf("opt", DecodeOpt, optRows, `<v>1</v>`, `<t>1</t>`, `<u>1</u>`),
	entryOf("held", DecodeHeld, heldRows, `<v>1</v>`, `<t>2</t>`, `<t>3</t>`, `<u>1</u>`, `<u>4</u>`),
	entryOf("heldopt", DecodeHeldopt, heldoptRows, `<v>1</v>`, `<t>1</t>`, `<u>1</u>`),
	entryOf("picks", DecodePicks, picksRows, `<w><t>1</t></w>`, `<w><u>1</u></w>`, `<w><u>2</u></w>`, `<w/>`),
	entryOf("inner", DecodeInner, innerRows, `<w><t>1</t></w>`, `<w><u>1</u></w>`, `<w><u>2</u></w>`, `<v>1</v>`, `<v>2</v>`),
	entryOf("optpick", DecodeOptpick, optpickRows, `<w><t>1</t></w>`, `<w><u>1</u></w>`, `<w/>`),
	entryOf("allpick", DecodeAllpick, allpickRows, `<w><t>1</t></w>`, `<w><u>1</u></w>`, `<v>1</v>`),
	entryOf("uses", DecodeUses, usesRows, `<w i="1"><t>1</t></w>`, `<w i="1"></w>`, `<w i="1"><u>1</u></w>`, `<w><t>1</t></w>`, `<w i="2"><t>1</t></w>`),
	entryOf("flat", DecodeFlat, flatRows, `<w><t>1</t><t>2</t></w>`, `<w><t>1</t><u>1</u></w>`, `<w><u>1</u></w>`, `<w><t>3</t></w>`),
	entryOf("slots", DecodeSlots, slotsRows, `<w><t>1</t></w>`, `<w><t>1</t><v>1</v></w>`, `<w><t>2</t></w>`, `<w><u>2</u></w>`, `<w/>`),
	entryOf("helds", DecodeHelds, heldsRows, `<w><t>1</t><u>1</u></w>`, `<w><t>2</t><u>1</u></w>`, `<w><v>1</v></w>`, `<w/>`, `<w><t>1</t><u>2</u></w>`),
	entryOf("nested", DecodeNested, nestedRows, `<n><w><t>1</t></w><v>1</v></n>`, `<n><v>1</v><w><u>1</u></w></n>`, `<n><v>1</v><w><u>2</u></w></n>`, `<n><v>1</v></n>`),
	entryOf("twos", DecodeTwos, twosRows, `<h><q><t>1</t></q></h>`, `<h><q><u>1</u></q></h>`, `<h><v>1</v></h>`, `<h><q><u>2</u></q></h>`, `<h><v>3</v></h>`),
	entryOf("nilpick", DecodeNilpick, nilpickRows, `<w><t>1</t></w>`, `<w><u>1</u></w>`, `<w><t>2</t></w>`, `<w xsi:nil="true"/>`, `<w/>`),
	entryOf("nilroot", DecodeNilroot, nilrootRows, `<t>1</t>`, `<u>1</u>`),
	entryOf("root", DecodeRoot, rootRows, `<t>1</t>`, `<u>1</u>`),
	entryOf("sole", DecodeSole, soleRows, `<t>1</t>`, `<u>1</u>`),
	entryOf("mruns", DecodeMruns, mrunsRows, `<t>1</t>`, `<u>1</u>`, `<t>2</t>`, `p`),
	entryOf("mmix", DecodeMmix, mmixRows, `<c>1</c>`, `<d>1</d>`, `<e>1</e>`, `<f>1</f>`, `<g>1</g>`, `p`),
	entryOf("mrefs", DecodeMrefs, mrefsRows, `<hd>1</hd>`, `<m>1</m>`, `p`),
	entryOf("mthrough", DecodeMthrough, mthroughRows, `<w><hd>1</hd></w>`, `<w>p <hd>2</hd> q</w>`, `<w><m>2</m></w>`, `p`),
	entryOf("meither", DecodeMeither, meitherRows, `<hd>1</hd>`, `<m>1</m>`, `<v>1</v>`, `p`),
	entryOf("mslot", DecodeMslot, mslotRows, `<t>1</t>`, `<u>2</u>`, `<v>1</v>`, `<x>1</x>`, `<x>3</x>`, `p`),
	entryOf("mnests", DecodeMnests, mnestsRows, `<w><t>1</t></w>`, `<w>p <t>2</t> q</w>`, `<f><t>1</t><u>1</u></f>`, `<s><u>1</u></s>`, `<n><t>1</t></n>`, `<n><u>1</u></n>`, `<n xsi:nil="true"/>`),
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

// TestDecodeRoots holds to codec.Decode the entries of a declaration keyed at
// the document element by what its start tag gives: nilroot's document nilled,
// which holds neither t nor u, and chosen's and strung's with i and without it,
// each of the three without its node charged (cvc-identity-constraint clause
// 4.2.1).
func TestDecodeRoots(t *testing.T) {
	schema := parseSchema(t)
	for _, row := range []struct {
		entry      entry
		attributes string
		contentRow
	}{
		{entryOf("nilroot", DecodeNilroot, nil), ` xsi:nil="true"`, contentRow{``, charged}},
		{entryOf("chosen", DecodeChosen, nil), ` i="1"`, contentRow{`<t>1</t>`, ""}},
		{entryOf("chosen", DecodeChosen, nil), ``, contentRow{`<t>1</t>`, charged}},
		{entryOf("strung", DecodeStrung, nil), ` i="1"`, contentRow{`<t>1</t><u>1</u>`, ""}},
		{entryOf("strung", DecodeStrung, nil), ``, contentRow{`<t>1</t><u>1</u>`, charged}},
	} {
		doc := bytes.Replace(document(row.entry.local, row.content), []byte(`>`), []byte(row.attributes+`>`), 1)
		decided, outcome := row.entry.check(t, schema, doc)
		if decided != (row.codec == "") || outcome != row.codec {
			t.Errorf("%q: the entry decides it: %t, codec.Decode's outcome is %q, the row says %q", doc, decided, outcome, row.codec)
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
// lone, codec.Decode decoding none of its documents.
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
