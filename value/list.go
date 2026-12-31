package value

import (
	"iter"
	"slices"
	"strings"

	"github.com/kud360/goxsd8/xsd"
)

// This file adds the list {variety} to the backend-generic pipeline: the
// lexical mapping a list-variety *xsd.SimpleType resolves to (listMapping) and
// the value it produces (listValue). Before this, governingMapping walked only
// the atomic base chain, so ValidateLexical on any list-variety type returned
// "no backend mapping governs type" unconditionally (a cvc-datatype-valid
// error) regardless of instance validity. The single governingMapping list
// branch (facets.go) now wraps the item TYPE in a listMapping, so the candidate
// mapping in ValidateLexical resolves for a list-variety type.
//
// The list item type is always atomic or a union-of-atomics — never itself a
// list (Structures §3.16.1, std-item_type_definition: the {item type
// definition} "must not itself be a list type ... or have any basic members
// which are list types") — so listMapping's recursion structurally bottoms out
// at one level.

// Compile-time assertions that listValue satisfies the capability interfaces
// the list pipeline relies on: Lengthed realizes cvc-length-valid's "measured
// in number of list items" unit (§4.3.1.3), and Identical/Eq realize
// cvc-enumeration-valid's "equal or identical" over a list value space
// (§4.3.5.4 + §2.2.1/§2.2.2). equalOrIdentical (valuespace.go) and
// lengthFacet.checkValue discover them via these interfaces, never a concrete
// type, so the assertions have real call sites. Listed hands the items
// themselves to xpath, whose XDM representation of a list value (Datatypes
// dt-xdmrep) is their sequence.
var (
	_ Lengthed  = listValue{}
	_ Identical = listValue{}
	_ Eq        = listValue{}
	_ Listed    = listValue{}
)

// listMapping builds the lexical mapping for a list-variety type from its item
// TYPE, implementing cvc-datatype-valid clause dv_list (§4.1.4 cl.2.2): "each
// space-delimited substring of L is Datatype Valid with respect to the {item
// type definition}", and V is the ordered sequence of the values so identified.
// Parse splits the ALREADY whiteSpace-normalized lexical (list's whiteSpace is
// fixed collapse, §4.3.6.1 f-w-fixed, applied upstream by ValidateLexical's
// whiteSpace stage before Parse runs) on #x20 alone — dv_list's
// "space-delimited", and after collapse the only delimiter left — then decides
// each token against the item type. A character Unicode calls a space and XML
// does not (S, XML 1.0 [3]), such as U+0085, U+2028 or U+000C, is therefore
// part of a token, for the item type to judge.
//
// Each token recurses through validateLexical — the FULL cvc-datatype-valid
// rule against the item type — not through the item type's governing Mapping
// alone. dv_list says "Datatype Valid with respect to the {item type
// definition}", which is the whole rule: clause 1 (dv_pattern, the item type's
// own ·lexical· facets), clause 2.1 (dv_atomic, the lexical mapping of the item
// type's {primitive type definition}) AND clause 3 (dv_vfacets, the item type's
// OWN ·value-based· facets, its assertions facet through the evaluator a among
// them). For an item type that IS its own {primitive type
// definition} (boolean, float, anyURI, …) those coincide, so the item mapping
// alone sufficed; for a DERIVED item type they do not. xs:byte's {primitive
// type definition} is xs:decimal, so the mapping accepts every decimal literal
// while byte's own effective facets — pattern [\-+]?[0-9]+, fractionDigits=0,
// minInclusive=-128 (byte.minInclusive), maxInclusive=127 (byte.maxInclusive) —
// are what reject "128", "-129" and "1.5". Parsing a token through the item
// mapping only would FALSE-ACCEPT all three (issue #224); recursing runs the
// same facet pipeline a standalone xs:byte value takes, so the two paths cannot
// disagree. The same holds one sub-clause over for a UNION item type (cl.2.3,
// dv_union): the recursion layers the union's OWN pattern (clause 1) and
// enumeration (clause 3) — with assertions the only facets §4.1.5
// cos-applicable-facets admits on a union — around the member dispatch, where
// parsing a token through the item's mapping alone (unionMapping, which is that
// dispatch and nothing else) would apply neither (issue #326). The recursion
// terminates structurally: neither the item type nor any
// basic member of it is itself a list (§3.16.1, std-item_type_definition), so
// validateLexical never re-enters this Parse.
//
// A token's rejection — whether from its Parse or from one of the item type's
// facets — is already the right cvc-datatype-valid-family error (cvc-pattern-valid,
// cvc-minInclusive-valid, cvc-maxInclusive-valid, cvc-fractionDigits-valid, …),
// so it propagates unchanged with no rewrap. That unchanged propagation is also
// what carries a facet-pipeline PRECONDITION fault in the ITEM type out to the
// caller still discriminable (IsFacetPrecondition, ValidateLexical): no rewrap means
// no rule re-attribution, and the caller deciding validity — which is not this
// mapping — is the one that must tell the fault from a rejection.
//
// Canonical is deliberately nil: no current cohort needs a canonical list form,
// and per the Mapping doc a nil Canonical means "this whole type has no
// canonical form", which callers must treat as such rather than an error.
func listMapping(b Backend, r xsd.TypeResolver, item *xsd.SimpleType, a AssertionEvaluator) Mapping {
	return Mapping{
		Parse: func(lexical string, ctx Context) (Value, error) {
			// This split is the only point at which the ITEM type's whiteSpace mode
			// could have mattered, and no mode can change a token's verdict — for
			// either item-type shape, and for different reasons.
			//
			// For an ATOMIC item type the recursion below does re-enter
			// validateLexical's whiteSpace stage with that type's own mode, but
			// whiteSpace is a ·pre-lexical· facet and the dv_vfacets note (§4.1.4)
			// says outright that "whiteSpace facets and other ·pre-lexical· facets do
			// not take part in checking Datatype Valid": pre-lexical facets normalize
			// the infoset value BEFORE datatype validity is checked, and the one doing
			// so here is the LIST's own whiteSpace — fixed to collapse (§4.3.6.1
			// f-w-fixed, §3.16.2.1 case 3) and already applied upstream by
			// validateLexical before this Parse.
			//
			// For a UNION item type there is no whiteSpace stage to re-enter at all:
			// cos-applicable-facets (§4.1.5) admits no whiteSpace facet on a union, so
			// validateLexical dispatches on {variety} BEFORE its whiteSpace stage and
			// validateUnion runs none, handing each member the raw token to normalize
			// with the MEMBER's own mode. A union item type has no mode of its own for
			// the question to be about.
			//
			// So the union test below declares its members collapse and preserve
			// (issue #326) without asserting either mode is observable at the item
			// level, and no test pins an item type's own mode: in both shapes the
			// exclusion is structural, not merely an artifact of the split happening
			// to leave a token with no #x20 for a mode to act on.
			tokens := strings.FieldsFunc(lexical, func(r rune) bool { return r == ' ' })
			items := make([]Value, 0, len(tokens))
			for _, tok := range tokens {
				v, _, err := validateLexical(b, r, item, tok, ctx, a)
				if err != nil {
					return nil, err
				}
				items = append(items, v)
			}
			return listValue{items: items}, nil
		},
	}
}

// listGoverned reports whether b governs item, a list's {item type definition}
// — the list's analogue of unionGoverned, the same question ("does the backend
// govern what this constructed variety is built from?") asked in the same
// shape, so governingMapping's two constructed-variety branches read alike
// (STYLE T4).
//
// An ungoverned item type leaves the WHOLE list ungoverned. dv_list (§4.1.4
// cl.2.2) decides a list literal by deciding each space-delimited substring
// against the item type, so with no mapping for that type there is no token the
// list could decide and no value it could build. Reporting the list ungoverned
// keeps an unmapped type a BACKEND gap rather than a validity verdict about
// instance data: it surfaces as ValidateLexical's "has no governing backend mapping"
// cvc-datatype-valid error, the same way an ungoverned atomic type does.
//
// This is ONE delegation, not a walk or a recursion: the {item type definition}
// "must not itself be a list type ... or have any basic members which are list
// types" (§3.16.1 std-item_type_definition), so the question bottoms out one level
// down structurally. Note the asymmetry with unionGoverned, which needs a real
// per-member loop: §3.16.1 std-member_type_definitions puts no such flatness
// constraint on {member type definitions}, so a union nests arbitrarily deep. This
// predicate RELIES ON the list invariant rather than enforcing it — nothing here
// re-checks the item type's {variety}.
func listGoverned(b Backend, r xsd.TypeResolver, item *xsd.SimpleType, a AssertionEvaluator) (bool, error) {
	_, ok, err := governingMapping(b, r, item, a)
	return ok, err
}

// listValue is a list-variety value: the ordered sequence of item values
// produced by listMapping.Parse (§4.1.4 cl.2.2). Its capabilities realize the
// list-applicable facets — length in items (§4.3.1.3) and enumeration by
// value-space "equal or identical" (§4.3.5.4) — over that sequence, and
// [Listed] exposes the sequence itself.
type listValue struct {
	items []Value
}

// Len returns the number of list items, the unit cvc-length-valid (§4.3.1.3),
// cvc-minLength-valid (§4.3.2.3) and cvc-maxLength-valid (§4.3.3.3) measure for
// a datatype ·constructed· by ·list· (dt-length: "length is measured in number
// of list items"). lengthFacet.checkValue reads it through the Lengthed
// capability, so the list case needs no length-facet code of its own.
func (l listValue) Len() int { return len(l.items) }

// Items yields the list items in order, which is the [Listed] capability: the
// sequence dv_list (§4.1.4 cl.2.2) identified, each item the value its token
// mapped to against the {item type definition}.
func (l listValue) Items() iter.Seq[Value] { return slices.Values(l.items) }

// Identical reports the §2.2.1 identity relation over list values: two lists are
// identical iff they have equal length and every item is pairwise Identical to
// its counterpart, using each item's OWN identity relation: its Identical, or,
// of an item that carries only Eq, its Eq, as [Identical]'s doc takes such a value
// to have one relation, so that a decimal beside a NaN does not keep two lists of
// one value apart. cvc-enumeration-valid (§4.3.5.4) accepts a candidate "equal or
// identical" to a member, and equalOrIdentical (valuespace.go) prefers this
// identity relation. An item of neither capability yields false for that
// comparison — a normal "no match" outcome, mirroring enumMatch's "a candidate
// with neither capability matches nothing" convention, never a panic (that would
// be a schema-construction claim, which this is not).
//
// SCOPE: the §2.2.2 wrinkle that a length-1 list is equal to its bare atomic
// member is deliberately NOT implemented — no current fixture needs it, and
// PRINCIPLES 26 forbids speculative code. A cross-type argument (not a
// listValue) is not identical.
func (l listValue) Identical(other Value) bool {
	o, ok := other.(listValue)
	if !ok || len(l.items) != len(o.items) {
		return false
	}
	for i, item := range l.items {
		if !identicalItems(item, o.items[i]) {
			return false
		}
	}
	return true
}

// identicalItems reports whether a is identical to b by a's Identical, or, where
// it has none, by its Eq, and false where it has neither.
func identicalItems(a, b Value) bool {
	if id, ok := a.(Identical); ok {
		return id.Identical(b)
	}
	eq, ok := a.(Eq)
	return ok && eq.Eq(b)
}

// Eq reports the §2.2.2 equality relation over list values: two lists are equal
// iff they have equal length and every item is pairwise Eq to its counterpart,
// using each item's OWN equality relation. It unions with Identical in
// equalOrIdentical so an equal-but-not-identical member still matches
// (§4.3.5.4). An item lacking the Eq capability yields false for that comparison
// (the Identical convention), never a panic. The §2.2.2 length-1/bare-atomic
// wrinkle is out of scope here too (see Identical). A cross-type argument is not
// equal.
func (l listValue) Eq(other Value) bool {
	o, ok := other.(listValue)
	if !ok || len(l.items) != len(o.items) {
		return false
	}
	for i, item := range l.items {
		eq, ok := item.(Eq)
		if !ok || !eq.Eq(o.items[i]) {
			return false
		}
	}
	return true
}
