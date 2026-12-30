package alls

import (
	"slices"
	"strings"

	"github.com/kud360/goxsd8/codec"
)

// The rows below are those of the declarations whose alls hold a wildcard, a of
// xs:int. A comment that names a mutation, of a function of codegen's fast.go,
// says which rows fail under it once the golden is regenerated.

// wildOneRows are wildOne's contents, all(a, any skip).
var wildOneRows = []contentRow{
	{`<a>1</a><b/>`, ""},
	{`<b/><a>1</a>`, ""},
	// The second a is the wildcard's.
	{`<a>1</a><a>x</a>`, ""},
	{`<a>x</a><a>1</a>`, "cvc-type"},
	{`<a>1</a>`, "cvc-complex-content"},
	{`<a>1</a><b/><c/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{`<b/><b/>`, "cvc-complex-content"},
	{`<a k="1">1</a><a>1</a>`, "cvc-type"},
	{``, "cvc-complex-content"},
}

// wildTwoRows are wildTwo's contents, all(a, any{2,2} skip).
var wildTwoRows = []contentRow{
	{`<b/><a>1</a><c/>`, ""},
	{`<a>1</a><b/>`, "cvc-complex-content"},
	{`<b/><c/><d/><a>1</a>`, "cvc-complex-content"},
}

// wildBoundedRows are wildBounded's contents, all(a{0,2}, any* skip).
var wildBoundedRows = []contentRow{
	{`<a>1</a><z/><a>2</a><a>x</a>`, ""},
	{``, ""},
	{`<z/><a>1</a><a>x</a>`, "cvc-type"},
}

// wildAloneRows are wildAlone's contents, all(any{1,2} skip).
var wildAloneRows = []contentRow{
	{`<a/><b/>`, ""},
	{`<a/>`, ""},
	{``, "cvc-complex-content"},
	{`<a/><b/><c/>`, "cvc-complex-content"},
}

// wildPairRows are wildPair's contents, all(any urn:o skip, a, any urn:p skip).
var wildPairRows = []contentRow{
	{`<o:x/><a>1</a><p:x/>`, ""},
	{`<p:x/><a>1</a><o:x/>`, ""},
	{`<a>1</a><o:x/>`, "cvc-complex-content"},
	{`<p:x/><a>1</a><p:y/>`, "cvc-complex-content"},
	{`<o:x/><a>1</a><p:x/><b/>`, "cvc-complex-content"},
}

// wildSiblingRows are wildSibling's contents, all(ref h ?, any* skip not
// ##definedSibling), h's group holding m.
var wildSiblingRows = []contentRow{
	{`<x/><h/><y/>`, ""},
	{`<m/><x/>`, ""},
	{``, ""},
	{`<h/><h/>`, "cvc-complex-content"},
	{`<h/><m/>`, "cvc-complex-content"},
}

// wildHeadRows are wildHead's contents, all(ref h ?, any? skip), and wildHeadHeld
// one whose abstract mb, h's particle holding a child, is the wildcard's.
var (
	wildHeadRows = []contentRow{
		{`<h/><m/>`, ""},
		{`<m/><h/>`, ""},
		{`<b/>`, ""},
		// h's particle takes it (cvc-elt clause 2): namesAbstract answering false
		// decides it.
		{`<mb/>`, "cvc-elt"},
		{`<h k="1"/>`, "cvc-type"},
	}
	wildHeadHeld = []string{`<h/><mb/>`}
)

// wildMaybeRows are wildMaybe's contents, all(any? skip, a).
var wildMaybeRows = []contentRow{
	{`<a>1</a>`, ""},
	{`<a>1</a><b/>`, ""},
	// The wildcard, ahead of a in {particles}, takes the second a alone.
	{`<a>1</a><a>x</a>`, ""},
	{`<a k="1">1</a><a>1</a>`, "cvc-type"},
	{`<b/>`, "cvc-complex-content"},
}

// wildMaybeHeldRows are wildMaybeHeld's contents, all{0,1}(a, any? skip), held as
// *WildMaybeHeldAll.
var wildMaybeHeldRows = []contentRow{
	{``, ""},
	{`<b/><a>1</a>`, ""},
	{`<a>1</a>`, ""},
	{`<b/>`, "cvc-complex-content"},
	{`<a k="1">1</a><a>1</a>`, "cvc-type"},
}

// wildAHeldRows are wildAHeld's contents, all{0,1}(a?, any skip), held as
// *WildAHeldAll.
var wildAHeldRows = []contentRow{
	{``, ""},
	{`<b/>`, ""},
	{`<a>1</a><a>1</a>`, ""},
	{`<a k="1">1</a>`, "cvc-type"},
	{`<a>1</a>`, "cvc-complex-content"},
}

// wildMergedRows are wildMerged's contents, all(a, any urn:o skip) extended by
// all(any urn:p skip, b).
var wildMergedRows = []contentRow{
	{`<p:x/><b>2</b><o:x/><a>1</a>`, ""},
	{`<a>1</a><b>2</b><o:x/>`, "cvc-complex-content"},
	{`<a>1</a><b>2</b><o:x/><o:y/>`, "cvc-complex-content"},
}

// wildSplicedRows are wildSpliced's contents, all(WG, any urn:p skip), WG the
// group all(a, any urn:o skip).
var wildSplicedRows = []contentRow{
	{`<p:x/><o:x/><a>1</a>`, ""},
	// o:raw names a top-level declaration, so a Matcher is asked of it.
	{`<a>1</a><o:raw/><p:x/>`, ""},
	{`<a>1</a><p:x/>`, "cvc-complex-content"},
}

// wildStrictPairRows are wildStrictPair's contents, all(WS, any urn:p strict), WS
// the group all(a, any urn:o strict). attributesTo comparing no position, or its
// last index alone, fails the first, the third and the fourth.
var wildStrictPairRows = []contentRow{
	{`<p:raw/><o:raw/><a>1</a>`, ""},
	{`<o:id>y</o:id><a>1</a><p:raw/>`, ""},
	{`<a>1</a><o:raw/><o:raw/>`, "cvc-complex-content"},
	{`<a>1</a><p:raw/><p:raw/>`, "cvc-complex-content"},
}

// wildFullRows are wildFull's contents, all(a{0,16}, any* skip): attributesTo
// giving an interleaved seat's Matcher matcherRun children leaves the first two
// undecided.
var wildFullRows = []contentRow{
	{strings.Repeat(`<a>1</a>`, 17), ""},
	{strings.Repeat(`<a>1</a>`, 16) + `<a>x</a>`, ""},
	{strings.Repeat(`<a>1</a>`, 15) + `<a>x</a><a>1</a>`, "cvc-type"},
}

// wildOverRows are wildOver's contents, all(a{0,17}, any* skip), and
// wildOverHeld the one its wildcard, never asked of a, takes an a of.
var (
	wildOverRows = []contentRow{{strings.Repeat(`<a>1</a>`, 17) + `<b/>`, ""}}
	wildOverHeld = []string{strings.Repeat(`<a>1</a>`, 18)}
)

// wildLocalRows are wildLocal's contents, all(t: xs:int, any lax), beside a
// top-level t of xs:string.
var wildLocalRows = []contentRow{
	{`<t>1</t><b/>`, ""},
	{`<b/><t>1</t>`, ""},
	// The match's type is not validly substitutable for the locally declared
	// type (cvc-complex-type clause 5): locallyAdmits answering true decides it.
	{`<t>1</t><t>x</t>`, "cvc-complex-type"},
}

// wildLaxRows are wildLax's contents, all(a, any lax), no top-level declaration
// having the name b, and wildLaxHeld one whose second a has a locally declared
// type and no top-level declaration.
var (
	wildLaxRows = []contentRow{
		{`<b k="1"><c/></b><a>1</a>`, ""},
		{`<a>1</a><t>x</t>`, ""},
		{`<b><t>x</t><o:su>1</o:su></b><a>1</a>`, ""},
		{`<b><o:su>x</o:su></b><a>1</a>`, "cvc-complex-type"},
		{`<a>1</a><o:id>1</o:id>`, "cvc-type"},
		{`<b/>`, "cvc-complex-content"},
	}
	wildLaxHeld = []string{`<a>1</a><a>1</a>`}
)

// wildStrictRows are wildStrict's contents, all(a, any urn:o strict), and
// wildStrictHeld one that names lr, whose items may be xs:IDREF values.
var wildStrictRows = []contentRow{
	{`<o:raw><b/>t</o:raw><a>1</a>`, ""},
	{`<a>1</a><o:id>y</o:id>`, ""},
	{`<o:tn><b/><a xmlns="">1</a></o:tn><a>1</a>`, ""},
	{`<a>1</a><o:none/>`, "cvc-assess-elt"},
	{`<o:tn><b/></o:tn><a>1</a>`, "cvc-complex-content"},
	// A list of a union and simple content of one are matches.
	{`<o:lu>1 true</o:lu><a>1</a>`, ""},
	{`<a>1</a><o:su>true</o:su>`, ""},
	{`<a>1</a><o:lu>1 x</o:lu>`, "cvc-type"},
	{`<a>1</a><o:su>x</o:su>`, "cvc-complex-type"},
	// unionMapping answering noIdentity, where listLeafOf does not ask unionRole,
	// decides it and wildStrictHeld's.
	{`<a>1</a><o:lr>b</o:lr>`, "cvc-id"},
}

var wildStrictHeld = []string{`<a>1</a><o:lr>a</o:lr>`}

// wildUnionRows are wildUnion's contents, all(l, s?, any? skip), l a list of a
// union and s simple content of it: the second l and the second s are the
// wildcard's.
var wildUnionRows = []contentRow{
	{`<s>true</s><b/><l>1 true</l>`, ""},
	{`<l>1</l><l>x</l>`, ""},
	{`<s>1</s><s>x</s><l/>`, ""},
	{`<l>1 x</l><l>1</l>`, "cvc-type"},
	{`<l>1</l><s>x</s><b/>`, "cvc-complex-type"},
	{`<s>1</s><b/>`, "cvc-complex-content"},
}

// wildIDRows are the contents of wildID, all(q, any urn:o strict), its attribute
// r, an xs:IDREF, being y: the match o:id binds wildID itself, or the o:raw
// holding it, and the attribute i of q binds q.
var wildIDRows = []contentRow{
	{`<q/><o:id>y</o:id>`, ""},
	{`<q i="y"/><o:id>z</o:id>`, ""},
	{`<o:raw><o:id>y</o:id></o:raw><q/>`, ""},
	{`<q i="y"/><o:id>y</o:id>`, "cvc-id"},
	{`<q i="y"/><o:raw><o:id>y</o:id></o:raw>`, "cvc-id"},
	{`<o:id>z</o:id><q/>`, "cvc-id"},
}

// wildCountRows are wildCount's contents, all(a, any? skip) of two a.
var wildCountRows = []contentRow{
	{`<a>1</a><a>x</a>`, ""},
	{`<a>1</a>`, "cvc-assertion"},
	{`<a>1</a><b/>`, "cvc-assertion"},
}

// wildNilRows are the contents of wildNil, not nilled, all(a, any skip), a
// nillable, and wildNilledRows those of it nilled.
var (
	wildNilRows = []contentRow{
		{`<a xsi:nil="true"/><b/>`, ""},
		{`<b/><a>1</a>`, ""},
		{`<a xsi:nil="true"/><a xsi:nil="true">x</a>`, ""},
		{`<a xsi:nil="true">1</a><b/>`, "cvc-elt"},
	}
	wildNilledRows = []contentRow{
		{``, ""},
		{`<a>1</a><b/>`, "cvc-elt"},
	}
)

// wildMixedRows are the contents of wildMixed, not nilled, mixed all(any{2,5}
// urn:o skip, any* urn:p skip).
var wildMixedRows = []contentRow{
	{`t<o:x/>u<p:x/>v<o:y>w</o:y>x`, ""},
	{`<o:x/><o:y/>`, ""},
	{`t<o:x/>u`, "cvc-complex-content"},
	{`<o:x/><o:x/><o:x/>t<o:x/><o:x/><o:x/>`, "cvc-complex-content"},
}

// wildTabledRows are the contents of wildTabled, of the attribute k not a, all(a,
// any? skip), and wildTabledARows those of it of the attribute k being a, all(a).
var (
	wildTabledRows = []contentRow{
		{`<b/><a>1</a>`, ""},
		{`<b/>`, "cvc-complex-content"},
	}
	wildTabledARows = []contentRow{
		{`<a>1</a>`, ""},
		{`<b/><a>1</a>`, "cvc-complex-content"},
	}
)

// wildNestRows are wildNest's contents, sequence(n{1,2}), n of all(a, any skip).
var wildNestRows = []contentRow{
	{`<n><b/><a>1</a></n><n><a>1</a><a>x</a></n>`, ""},
	{`<n><a>x</a><a>1</a></n>`, "cvc-type"},
	{`<n><b/></n>`, "cvc-complex-content"},
	{`<n><a>1</a><b/><c/></n>`, "cvc-complex-content"},
	// The first n's wildcard's child counts for no other n's.
	{`<n><a>1</a><b/></n><n><a>1</a></n>`, "cvc-complex-content"},
}

// wildNestHeldRows are wildNestHeld's contents, sequence(n{1,2}), n of
// all{0,1}(a, any? skip), held.
var wildNestHeldRows = []contentRow{
	{`<n/>`, ""},
	{`<n><b/><a>1</a></n>`, ""},
	{`<n/><n><a>1</a></n>`, ""},
	{`<n><b/></n>`, "cvc-complex-content"},
}

// wildNestMixedRows are wildNestMixed's contents, sequence(n), n mixed, of all(a,
// any skip).
var wildNestMixedRows = []contentRow{
	{`<n>t<b/>u<a>1</a>v</n>`, ""},
	{`<n>t<b/>u</n>`, "cvc-complex-content"},
}

// wildMatchedRows are wildMatched's contents, sequence(any{1,2} urn:o strict), o:tn
// being of all(a, any skip).
var wildMatchedRows = []contentRow{
	{`<o:tn><b/><a xmlns="">1</a></o:tn>`, ""},
	{`<o:tn><a xmlns="">1</a><a xmlns="">x</a></o:tn><o:raw/>`, ""},
	{`<o:tn><b/></o:tn>`, "cvc-complex-content"},
}

// wildDeepRows are wildDeep's contents, WD, all(a, d: WD ?, any skip).
var wildDeepRows = []contentRow{
	{`<b/><d><c/><d><a>2</a><e/></d><a>3</a></d><a>1</a>`, ""},
	{`<b/><d><a>3</a></d><a>1</a>`, "cvc-complex-content"},
}

// wildSkipOpenRows are the contents of wildSkipFree and wildSkipEnd, all(a, any
// skip) beside a skip {open content} of either {mode}, the particle taking a
// child first (cvc-complex-content clauses 2.3 and 3.3).
var wildSkipOpenRows = []contentRow{
	{`<a>1</a><b/><c/>`, ""},
	{`<a>1</a><a>x</a><a>y</a>`, ""},
	{`<a>1</a>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{`<a>x</a><b/>`, "cvc-type"},
	{`<b/><a k="1">1</a>`, "cvc-type"},
}

// wildLaxOpenRows are the contents of wildLaxFree and wildLaxEnd, all(a, any
// lax) beside a skip {open content} of either {mode}, and wildLaxOpenHeld those
// whose second a, the particle's, its wildcard leaves undecided.
var (
	wildLaxOpenRows = []contentRow{
		{`<a>1</a><b/><c/>`, ""},
		{`<b><t>x</t></b><a>1</a><c><o:su>x</o:su></c>`, ""},
		// The wildcard's child, which it does not pass on.
		{`<a>1</a><b><o:su>x</o:su></b><c/>`, "cvc-complex-type"},
		{`<a>1</a><b/><a>x</a>`, ""},
		{`<a>1</a>`, "cvc-complex-content"},
	}
	wildLaxOpenHeld = []string{`<a>1</a><a>1</a><b/>`, `<a>1</a><a>1</a>`}
)

// wildLaxMaybeRows are wildLaxMaybeEnd's contents, all(a, any? lax) beside a skip
// {open content} of {mode} suffix, and wildLaxMaybeHeld that whose second a is the
// particle's.
var (
	wildLaxMaybeRows = []contentRow{
		{`<a>1</a><b/><c/>`, ""},
		{`<a>1</a>`, ""},
	}
	wildLaxMaybeHeld = []string{`<a>1</a><a>1</a>`}
)

// wildStrictOpenRows are the contents of wildStrictFree and wildStrictEnd, all(a,
// any? urn:o not o:not strict) beside a skip {open content} of either {mode}: a
// child of no name of urn:o is the {open content}'s. wildStrictOpenHeld is that of
// one of a {disallowed names} member, the {open content}'s too, which claimCase,
// reading the namespace alone, leaves undecided.
var (
	wildStrictOpenRows = []contentRow{
		{`<a>1</a><o:raw/>`, ""},
		{`<a>1</a><b/>`, ""},
		{`<a>1</a><o:raw/><o:x/>`, ""},
		// The particle's, which it charges.
		{`<a>1</a><o:x/>`, "cvc-assess-elt"},
	}
	wildStrictOpenHeld = []string{`<a>1</a><o:not/>`}
)

// wildFullOpenRows are wildFullFree's contents, all(a, any{0,16} skip) beside a skip
// {open content} of {mode} interleave, and wildFullOpenHeld those whose last child,
// the {open content}'s behind the wildcard's 16, has the name of a top-level
// declaration or of one the type contains: openAttributes giving a Matcher
// matcherRun+1 children decides them.
var (
	wildFullOpenRows = []contentRow{
		{`<a>1</a>` + strings.Repeat(`<b/>`, 17), ""},
		{`<a>1</a>` + strings.Repeat(`<o:raw/>`, 16), ""},
	}
	wildFullOpenHeld = []string{
		`<a>1</a>` + strings.Repeat(`<b/>`, 16) + `<o:raw/>`,
		`<a>1</a>` + strings.Repeat(`<b/>`, 16) + `<a>1</a>`,
	}
)

// axb, oap and nxb are letters of the entries below: a, valid, of no xs:int and
// with an attribute its type has no use for, and b; a beside a child of each of
// urn:o and urn:p; and a nested n, its all whole, twice, short and empty.
var (
	axb = []string{`<a>1</a>`, `<a>x</a>`, `<a k="1">1</a>`, `<b/>`}
	oap = []string{`<a>1</a>`, `<o:raw/>`, `<p:x/>`}
	nxb = []string{`<n><a>1</a><b/></n>`, `<n><b/><a>1</a></n>`, `<n><a>1</a></n>`, `<n/>`}
)

// hBranches are the branches of h's substitution group, and tabledBranches those
// of wildTabled's {type table}.
var (
	hBranches      = codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupM{})
	tabledBranches = codec.WithBranches[WildTabled](WildTabledWT{}, WildTabledWA{})
)

// wildNilBranches and wildMixedBranches are the branches of the Nillables
// DecodeWildNil's and DecodeWildMixed's results hold.
var (
	wildNilBranches = []codec.Option{
		codec.WithBranches[Nillable[WildNil, struct{}]](Nilled[WildNil, struct{}]{}, Content[WildNil, struct{}]{}),
		codec.WithBranches[Nillable[int32, struct{}]](Nilled[int32, struct{}]{}, Content[int32, struct{}]{}),
	}
	wildMixedBranches = codec.WithBranches[Nillable[WildMixed, struct{}]](Nilled[WildMixed, struct{}]{}, Content[WildMixed, struct{}]{})
)

// leaving returns e with held, documents its entry leaves undecided.
func leaving(e entry, held []string) entry {
	e.held = held
	return e
}

// wildcardEntries are the entries of the declarations whose alls hold a
// wildcard, in alls.xsd's order.
var wildcardEntries = []entry{
	entryOf("wildOne", DecodeWildOne, wildOneRows, axb),
	entryOf("wildTwo", DecodeWildTwo, wildTwoRows, axb),
	entryOf("wildBounded", DecodeWildBounded, wildBoundedRows, axb),
	entryOf("wildAlone", DecodeWildAlone, wildAloneRows, axb),
	entryOf("wildPair", DecodeWildPair, wildPairRows, oap),
	entryOf("wildSibling", DecodeWildSibling, wildSiblingRows, []string{`<h/>`, `<m/>`, `<b/>`}, hBranches),
	leaving(entryOf("wildHead", DecodeWildHead, wildHeadRows, []string{`<h/>`, `<m/>`, `<mb/>`, `<b/>`}, hBranches), wildHeadHeld),
	entryOf("wildMaybe", DecodeWildMaybe, wildMaybeRows, axb),
	entryOf("wildMaybeHeld", DecodeWildMaybeHeld, wildMaybeHeldRows, axb),
	entryOf("wildAHeld", DecodeWildAHeld, wildAHeldRows, axb),
	entryOf("wildMerged", DecodeWildMerged, wildMergedRows, append(slices.Clone(oap), `<b>1</b>`)),
	entryOf("wildSpliced", DecodeWildSpliced, wildSplicedRows, oap),
	entryOf("wildStrictPair", DecodeWildStrictPair, wildStrictPairRows, []string{`<a>1</a>`, `<o:raw/>`, `<p:raw/>`}),
	entryOf("wildFull", DecodeWildFull, wildFullRows, axb),
	leaving(entryOf("wildOver", DecodeWildOver, wildOverRows, axb), wildOverHeld),
	entryOf("wildLocal", DecodeWildLocal, wildLocalRows, []string{`<t>1</t>`, `<t>x</t>`, `<b/>`}),
	leaving(entryOf("wildLax", DecodeWildLax, wildLaxRows, axb), wildLaxHeld),
	leaving(entryOf("wildStrict", DecodeWildStrict, wildStrictRows, oap), wildStrictHeld),
	entryOf("wildUnion", DecodeWildUnion, wildUnionRows, []string{`<l>1 true</l>`, `<l>x</l>`, `<s>true</s>`, `<s>x</s>`, `<b/>`}, codec.WithBranches[WU](WUInt(0), WUBoolean(false))),
	entryOf(`wildID r="y"`, DecodeWildID, wildIDRows, []string{`<q/>`, `<q i="y"/>`, `<o:id>y</o:id>`, `<o:id>z</o:id>`}),
	entryOf("wildCount", DecodeWildCount, wildCountRows, axb),
	entryOf("wildNil", DecodeWildNil, wildNilRows, append(slices.Clone(axb), `<a xsi:nil="true"/>`), wildNilBranches...),
	entryOf(`wildNil xsi:nil="true"`, DecodeWildNil, wildNilledRows, axb, wildNilBranches...),
	entryOf("wildMixed", DecodeWildMixed, wildMixedRows, []string{`t<o:x/>`, `<p:x/>u`}, wildMixedBranches),
	entryOf(`wildMixed xsi:nil="true"`, DecodeWildMixed, wildNilledRows, axb, wildMixedBranches),
	entryOf(`wildTabled k="b"`, DecodeWildTabled, wildTabledRows, axb, tabledBranches),
	entryOf(`wildTabled k="a"`, DecodeWildTabled, wildTabledARows, axb, tabledBranches),
	entryOf("wildNest", DecodeWildNest, wildNestRows, nxb),
	entryOf("wildNestHeld", DecodeWildNestHeld, wildNestHeldRows, nxb),
	entryOf("wildNestMixed", DecodeWildNestMixed, wildNestMixedRows, nxb),
	entryOf("wildMatched", DecodeWildMatched, wildMatchedRows, []string{`<o:tn><b/><a xmlns="">1</a></o:tn>`, `<o:tn/>`, `<o:raw/>`}),
	entryOf("wildDeep", DecodeWildDeep, wildDeepRows, []string{`<a>1</a>`, `<b/>`, `<d><b/><a>1</a></d>`, `<d><a>1</a></d>`}),
	entryOf("wildSkipFree", DecodeWildSkipFree, wildSkipOpenRows, axb),
	entryOf("wildSkipEnd", DecodeWildSkipEnd, wildSkipOpenRows, axb),
	leaving(entryOf("wildLaxFree", DecodeWildLaxFree, wildLaxOpenRows, axb), wildLaxOpenHeld),
	leaving(entryOf("wildLaxEnd", DecodeWildLaxEnd, wildLaxOpenRows, axb), wildLaxOpenHeld),
	leaving(entryOf("wildLaxMaybeEnd", DecodeWildLaxMaybeEnd, wildLaxMaybeRows, axb), wildLaxMaybeHeld),
	leaving(entryOf("wildStrictFree", DecodeWildStrictFree, wildStrictOpenRows, oap), wildStrictOpenHeld),
	leaving(entryOf("wildStrictEnd", DecodeWildStrictEnd, wildStrictOpenRows, oap), wildStrictOpenHeld),
	leaving(entryOf("wildFullFree", DecodeWildFullFree, wildFullOpenRows, axb), wildFullOpenHeld),
}
