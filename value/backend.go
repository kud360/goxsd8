package value

import (
	"reflect"

	"github.com/kud360/goxsd8/xsd"
)

// Context supplies the dynamic information a lexical mapping needs beyond the
// literal itself. QName and NOTATION mapping is context-dependent: it resolves
// a prefix against the in-scope namespace bindings at the point of the literal
// (Datatypes §3.3.18/§3.3.19, xmlschema11-2.md — prose-only, with no Appendix E
// hfn), which is why [Mapping.Parse] receives one (PRINCIPLES 19).
//
// A nil Context binds nothing, the empty prefix included. Parse must accept
// nil without calling it, and rejects every QName and NOTATION lexical under
// cvc-datatype-valid clause 2.1; value/backendtest's Run passes nil to every
// Parse. A host with no XML namespace context of its own supplies the bindings
// it means.
type Context interface {
	// LookupNamespace resolves prefix against the namespace bindings in scope.
	// The empty prefix yields the default namespace with ok true: namespace is
	// "" where none is in scope or `xmlns=""` undeclares it. Any other prefix
	// yields its namespace name with ok true where it is bound, and ("",
	// false) where it is unbound; "xml" is always bound. Whether "xmlns" is
	// bound is the implementer's; a QName or NOTATION Parse looks it up like
	// any other prefix, so a lexical with that prefix maps or is rejected as
	// the Context answers.
	//
	// The QName and NOTATION mappings reject a lexical whose prefix answers ok
	// false (cvc-datatype-valid clause 2.1), so a Context that answers ("",
	// false) for the empty prefix rejects every unprefixed one.
	LookupNamespace(prefix string) (namespace string, ok bool)
}

// Mapping is a type's lexical↔value mapping.
//
// Parse turns a lexical form into a [Value], using ctx for the
// context-dependent types; its field doc states which lexical it receives. A
// lexical that the wider-space facet checks accept but a narrow derived
// representation cannot hold is a mapping error on the derived type — Parse
// returns it as an *xsderr.Error (the concrete rule ID is chosen by the
// concrete backend that produces the value, and that backend's package doc
// names it), never a false validity verdict.
//
// Canonical renders a value back to its canonical lexical form. It MAY be nil:
// some types have no canonical mapping at all (QName's is context-dependent and
// the spec defines none per dt-canonical-representation). Callers must treat a
// nil Canonical as "this whole type has no canonical form", not as an error.
//
// Distinct from that whole-type case: even when Canonical is non-nil, it may
// return a plain (non-*xsderr.Error) error for one specific VALID value that has
// no canonical lexical form of its own. A canonical mapping's domain is only
// "(where possible)" the entire value space (dt-canonical-mapping, §2.3.1), so a
// type that inherits a base's canonical mapping under a narrowing pattern facet
// can hold a value whose would-be canonical form falls outside its own lexical
// space (e.g. yearMonthDuration's ·months·=0∧·seconds·=0, whose duration
// canonical "PT0S" is outside the [^DT]* lexical space, §3.4.26.1 Note; any type
// restricting a base's canonical mapping by a pattern facet can hit the same
// trap). Unlike the Parse-side mapping error above, this is NEVER a validity
// verdict — no cvc-* rule reads canonical form (§2.3.1 Note) — so it is a plain
// fmt.Errorf, not an *xsderr.Error. This per-value "valid, no canonical form"
// case stays textually separate from the whole-type "no Canonical func" case.
//
// The same plain error also reports a VALID value whose canonical form exists
// but lies beyond the backend's capacity (Datatypes §5.4: indicated, never
// quietly changed, never treated as invalid) — e.g. the strict backend's
// precisionDecimal zero of a huge ·scale·, whose canonical form pads ·scale· − 1
// zeros.
type Mapping struct {
	// Parse maps a lexical form to a value, or returns an *xsderr.Error
	// describing why the lexical is not in the type's space. Parse MUST be
	// non-nil: a Mapping is meaningless without it.
	//
	// [ValidateLexical] hands Parse the lexical after the whiteSpace facet in
	// force on the type being validated has been applied, and that type may
	// derive from the one this Mapping maps. Other callers, value/backendtest's
	// Run among them, may hand it a lexical no whiteSpace facet has normalized,
	// so Parse applies none itself and rejects a lexical outside the lexical
	// space it maps, surrounding whitespace included.
	Parse func(lexical string, ctx Context) (Value, error)
	// Canonical maps a value back to its canonical lexical form. It is nil for
	// types that have no canonical mapping (whole-type case); when non-nil it may
	// still return a plain non-*xsderr.Error for one valid value that has no
	// canonical form of its own (partial-domain case, §2.3.1's "(where possible)")
	// or whose canonical form is beyond the backend's capacity (§5.4). Such an
	// error is not a validity verdict — see the [Mapping] doc.
	Canonical func(v Value) (string, error)
	// Emitter, when non-nil, is the source of generated fast functions
	// equivalent to Parse and to Canonical (see [Emitter] and
	// [ScopedEmitter]); nil means codegen emits neither for this mapping. It
	// is bound to this Parse and this Canonical: a Mapping built by copying
	// another and replacing either must drop or replace Emitter.
	Emitter Emitter
}

// Emitter writes, at code-generation time, the Go source of functions in place
// of a [Mapping]'s Parse and Canonical: Emit's maps a whiteSpace-normalized
// lexical straight to a Go value, and EmitAppend's appends a Go value's
// canonical lexical. Package codegen owns where that source is emitted, and
// whether codegen.Generate reaches it; its doc's "The Emitter seam
// (value.Emitter)" states how an Emitter's imports narrow what it emits.
// Package value/backendtest's Run builds and checks an Emitter's functions as
// its package doc's Contract states, and Run's doc states what building them
// needs.
type Emitter interface {
	// Emit returns the source of a Go function literal of type
	// func(lexical []byte) (T, error), T being target, and the import paths
	// that source uses; ok is false where it emits none for target. target
	// is never a type the generated package declares: codegen passes the
	// type package codegen's doc names under "The Emitter seam", bool for
	// xs:boolean. On a lexical Parse rejects, the function returns an
	// *xsderr.Error of the same Rule; on any other it returns the value
	// package codec's conversion of Parse's value to target gives, and a
	// conversion fault is a plain error. For target string, ok true also
	// states that Canonical renders the value Parse maps any lexical it
	// accepts as that lexical. The function receives no [Context], so the
	// Emitter of a context-dependent type's Mapping (QName, NOTATION)
	// answers ok false for every target, and emits only by [ScopedEmitter].
	Emit(target reflect.Type) (fn string, imports []string, ok bool)
	// EmitAppend is Emit for a function literal of type func(dst []byte, v T)
	// []byte. The function appends to dst the lexical Canonical renders for
	// the value whose conversion to target by package codec is v, and nothing
	// else. ok true states that every v of target is such a conversion and
	// that Canonical renders that value with a nil error, so the function
	// checks no facet and cannot fail: a value a type's facets exclude is its
	// caller's to decline before calling it.
	EmitAppend(target reflect.Type) (fn string, imports []string, ok bool)
}

// ScopedEmitter is the capability of an [Emitter] whose Mapping's Parse reads
// its [Context]: a context-dependent type's (QName, NOTATION). Package codegen
// asks for it by a type assertion on [Mapping.Emitter].
type ScopedEmitter interface {
	// EmitScoped is Emit for a function literal of type func(lexical []byte,
	// lookup func(prefix string) (space string, ok bool)) (T, error), T being
	// target, which maps lexical as Parse does under a Context whose
	// LookupNamespace answers as lookup does: lookup answers as [Context]'s
	// LookupNamespace states. On a lexical Parse rejects under that Context,
	// the function returns an *xsderr.Error of the same Rule; on any other it
	// returns the value package codec's conversion of Parse's value to target
	// gives, and a conversion fault is a plain error. The function takes a
	// func and not a [Context], since package codegen's doc, under "The
	// Emitter seam", admits no function that imports this package.
	EmitScoped(target reflect.Type) (fn string, imports []string, ok bool)
}

// Backend supplies the lexical↔value mappings for builtin types. A backend
// MUST cover the primitives (directly or via composition); it MAY also map
// derived builtins to give them their own, typically narrower, representation.
//
// A derived type's own mapping governs only the VALUE the application receives,
// never the space in which inherited facet checks run, which the package doc's
// "The widest-space rule" states. Using a narrow derived representation for
// base-chain semantics would corrupt them (overflow, collapsed precision,
// different ordering). Comparison and facet capabilities are not backend
// methods; they live on the values a Mapping produces (see [Ordered],
// [DigitCounted], …).
type Backend interface {
	// Mapping returns the mapping for typ; ok is false when this backend does
	// not map typ. That is the expected answer for a type the backend does not
	// map directly, not a fault: package builtin/strict maps only the types its
	// "Current coverage" section names, so it answers false for xs:integer. The
	// zero Mapping returned beside ok == false has a nil Parse.
	//
	// [ValidateLexical] reaches the value of such a type that is not ·special·
	// (§4.1): an atomic type's through the governing mapping the package doc's
	// "The widest-space rule" names, a list's through its {item type
	// definition}, and a union's through its {member type definitions}.
	Mapping(typ xsd.QName) (Mapping, bool)
}

// Override composes two backends per type: it returns a [Backend] that yields
// partial's mapping for every type partial defines, and base's mapping
// otherwise. This is how a program backs only xs:decimal with a money type and
// keeps the rest of base unchanged.
//
// The package doc's "The widest-space rule" still governs: an override changes
// only the value an application receives for the overridden type, not the space
// in which any type's inherited facet checks run.
//
// Both base and partial MUST be non-nil.
func Override(base, partial Backend) Backend {
	return overrideBackend{base: base, partial: partial}
}

// overrideBackend layers partial over base for [Override].
type overrideBackend struct {
	base    Backend
	partial Backend
}

func (o overrideBackend) Mapping(typ xsd.QName) (Mapping, bool) {
	if m, ok := o.partial.Mapping(typ); ok {
		return m, true
	}
	return o.base.Mapping(typ)
}

// lexicalFacet is a facet checked on the normalized lexical form, before the
// lexical mapping runs (the whiteSpace and pattern stages of the pipeline;
// ARCHITECTURE.md). A failure is an *xsderr.Error carrying the facet's rule ID.
type lexicalFacet interface {
	// checkLexical validates the normalized lexical form, returning an
	// *xsderr.Error on rejection.
	checkLexical(normalized string) error
}

// valueFacet is a facet checked on the parsed value, after the lexical mapping
// runs (the value-facet stage of the pipeline; ARCHITECTURE.md). A failure is
// an *xsderr.Error carrying the facet's rule ID.
type valueFacet interface {
	// checkValue validates the parsed candidate c.v, returning an
	// *xsderr.Error on rejection.
	checkValue(c checked) error
}

// checked is the candidate a valueFacet checks.
type checked struct {
	// v is the parsed value.
	v Value
	// normalized is the whiteSpace-normalized literal v was parsed from, used
	// only to quote the candidate in a rejection (STYLE E5): the verdict is a
	// function of v, or of read, and no implementation branches on normalized.
	// The cos-applicable-facets precondition faults ignore it.
	normalized string
	// read reads the candidate in the value spaces of its ·primitive·s
	// (readPrimitive) under the type that parsed v and the context it was
	// parsed in, which the enumeration facet of a union or list type compares
	// (primitiveEnumFacet). It is called only there, so no other candidate is
	// read twice, and it holds the pipeline's resolver only for the call that
	// built it.
	read func() (primitiveRead, error)
}
