// Package builtin defines the 49 builtin XSD datatypes — including
// precisionDecimal — as a generated, backend-neutral data table, and
// composes that table with a value.Backend into ready-to-use type
// definitions.
//
// # The generated table (M1)
//
//	type TypeSpec struct {
//	    Name        string       // spec name, verbatim (e.g. "nonNegativeInteger")
//	    Base        string       // base type name (see below)
//	    Variety     Variety      // Atomic{} | List{Item: ...}
//	    Fundamental *Fundamental // ordered/bounded/cardinality/numeric; nil for anyAtomicType
//	    Facets      []Facet      // applicable constraining facets, spec order, with defaults
//	}
//
//	var Types []TypeSpec   // all 49 builtins, spec order
//
// Variety is a sealed sum: Atomic{} or List{Item: ...}, so a list's item
// type cannot exist without list-ness (STYLE T1/T2). Fundamental is a
// pointer: every datatype has all four fundamental facets, except
// anyAtomicType, whose empty {fundamental facets} (§4.1.6) is the nil case —
// no partial mix is representable. The applicable-facet set is exactly the
// names in Facets, so it is read off Facets via TypeSpec.Applies rather than
// stored twice (STYLE D3). Base follows the spec hierarchy (§4.1.6): the 19
// primitives and precisionDecimal derive from anyAtomicType, anyAtomicType
// from anySimpleType, and each list restricts an anonymous list rooted at
// anySimpleType — a two-step derivation (§3.4.5/§3.4.10/§3.4.12) whose
// intermediate node Seed materializes from the row's Variety, so on a list row
// Base names that ANONYMOUS list's base, not the named type's (TypeSpec.Base).
// The closed value types (Variety, Fundamental, Facet) are hand-written in
// typespec.go; the type IsPrimitive helper reports Base == "anyAtomicType".
//
// gen_typespec.go is emitted by tools/typespecgen from the per-type
// property subsections in docs/specs/md/xmlschema11-2.md (§3.3/§3.4,
// cross-checked against Appendix F.1) and xsd-precisionDecimal.md §3,
// parsed by tools/hfnextract/builtins. It contains DATA ONLY — no function
// values — and is byte-identical on regeneration. No row is ever
// hand-typed (PRINCIPLES 26).
//
// # Mapping resolution: nearest mapped ancestor
//
// Derived builtins are DATA BY DEFAULT — restrictions of a primitive
// plus facets from the table, inheriting operations — so a minimal
// backend implements only the 20 primitives, the 19 of Datatypes §3.3
// plus precisionDecimal (several share a value space — the Gregorian
// types ride one temporal model), and every list builtin (NMTOKENS,
// IDREFS, ENTITIES) is handled generically by the engine via its item
// type.
//
// A backend MAY additionally map derived builtins to give them their
// own, typically narrower, representation. Each builtin's governing
// mapping is resolved by walking UP the base chain to the nearest type
// the backend maps; the primitives are the mandatory floor of that
// walk. A derived mapping governs only the value the application
// receives — inherited facet checks (enumeration, bounds) and
// restriction-validity checks still run in the declaring/base type's
// wider space per the widest-space rule in package value. A lexical
// that passes those checks but cannot be represented by the narrow
// derived mapping is a mapping error on that type, never a false
// validity verdict.
//
// # Seeding
//
//	func Seed(b value.Backend) ([]*xsd.SimpleType, error)
//
// Seed builds one Simple Type Definition per row of Types and returns them
// with xs:anySimpleType and xs:error prepended — len(Types)+2 components in a
// fixed, deterministic order. It errors with a typed *MissingPrimitivesError if
// b lacks a mapping for any primitive (compose with value.Override to fill gaps
// from another backend). A consumer seeds its symbol table from the result and
// resolves each type's governing mapping (its nearest mapped ancestor, per the
// resolution above) from b at parse time; the mapping is not stored in the
// component. xs:anySimpleType is present because Seed prepends the canonical
// xsd.AnySimpleType anchor to the returned slice, and xs:error because
// Structures §3.16.7.3 makes it present in every schema by definition; only
// xs:anyType, a Complex Type Definition outside xsd.SimpleType's scope, is a
// separate parser-level structural concern (M4) and never appears in Seed's
// result. See Seed's own godoc for the full contract.
//
// precisionDecimal is registered always-on: its applicable facet set
// (totalDigits, maxScale, minScale — NOT fractionDigits or the length
// facets) comes from the precisionDecimal spec's applicability list.
// Applicability is answered by the generated table via TypeSpec.Applies,
// not by the seeded xsd.SimpleType's {facets}: maxScale/minScale carry no
// spec default, so ownFacets never materializes them as an xsd.Facet on the
// seeded component. cos-applicable-facets therefore fires on misuse by querying
// TypeSpec.Applies, not the component's {facets}/EffectiveFacets. When a user
// schema DOES declare a maxScale/minScale restriction, those facets ARE
// enforced at instance validation (cvc-maxScale-valid, cvc-minScale-valid) by
// value/facets.go's scaleFacet, over the FacetMaxScale/FacetMinScale kinds
// xsd.FacetKind now carries (#133).
//
// # Restriction checking
//
//	func NewRestrictionChecker(b value.Backend) xsd.SimpleTypeRestrictionChecker
//
// NewRestrictionChecker returns the sole implementation of the facet-VALUE half
// of cos-st-restricts (§3.16.6.2): it charges clause 1.3.1 — facet applicability
// for an ATOMIC type, answered against Types/TypeSpec.Applies rather than a
// second hand-typed table — and then delegates the bound and enumeration
// value-space constraints to value.CheckFacetRestriction. Ahead of both it
// delegates src-pattern-value (§4.3.4.3) to value.CheckPatternSyntax, the one
// construction-time charge that a <pattern> facet's value is a regular
// expression at all: not a cos-st-restricts clause, but a check that needs the
// same edge to package value and would otherwise run only when an instance
// literal is validated. It lives here because this is the only package holding
// both the generated applicability table and an edge to package value; package
// xsd, a pure leaf, can depend on neither, so it charges only the count- and
// token-valued facet constraints, the same-step bound-pair SCCs (which read no
// {value}), and the list/union applicable-facet sets itself, and takes the rest
// as a capability.
//
// A caller installs one at xsd.SchemaBuilder.FinalizeWith, which is what the
// parser does; xsd's finalize pass then charges every simple type the assembled
// schema reaches, the anonymous inline ones no index holds included. A schema
// finalized with no checker installed gets the weaker guarantee documented on
// value.ValidateLexical.
//
// # Facet names
//
//	func FacetKindByName(name FacetName) (xsd.FacetKind, bool)
//
// The FacetName strings the generated table is keyed by and the xsd.FacetKind
// enum the component model carries are two spellings of one closed set (§4.3),
// bridged by a single ordered table this package owns. FacetKindByName is that
// bridge's one public direction, so a producer mapping a constraining-facet
// element name to a FacetKind consults it instead of hand-typing an inverse
// copy that can drift (STYLE D3/T4) — the drift that silently dropped
// maxScale/minScale twice. It answers the name→kind question only;
// whether a facet may be applied to a given datatype remains TypeSpec.Applies.
//
// # The NCName pattern
//
//	func NCNamePattern() string
//
// NCNamePattern reads xs:NCName's pattern-facet value off the generated row
// (Datatypes §3.4.7.1), unanchored and in XSD regex syntax, for the consumers
// that compile the NCName production through regex.Translate: the parser's
// declaration-name check and builtin/strict's QName lexical check. The
// '^'-anchored FO copies in xpath and icpath are pinned to it by test.
package builtin
