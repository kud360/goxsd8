// Package backendtest is the conformance kit for value backends: run it
// against any value.Backend — the shipped builtin/strict or your own — to
// verify it implements the value contracts correctly.
//
// # Contract (uncertified: Emitter values, scoped Emitter functions, derived-mapping discipline)
//
//	func Run(t *testing.T, b value.Backend, opts ...Option)
//
// Run drives, per builtin type that has vectors and that the backend maps:
//
//   - lexical → value → canonical round-trips over spec-derived vectors
//     (valid lexicals map; invalid lexicals error; canonical output is
//     the spec's canonical mapping of the value). The canonical output Run
//     checks is the one value.Mapping's Canonical returns; a nil Canonical
//     skips that check, and Run does not check a value's value.Canonical
//     capability. An invalid lexical's error chain must hold an
//     *xsderr.Error; Run does not check which rule that error carries.
//   - capability coverage: the value each mapping produces implements
//     every capability interface the type's applicable facets require, per
//     the table below — a missing capability or a facet the table does not
//     classify is a loud failure.
//   - length units: for every string, anyURI, hexBinary and base64Binary vector,
//     the value's value.Lengthed Len equals the vector's spec-derived length
//     (Datatypes §4.3.1), so a Len counted in other units than
//     value.Lengthed defines fails.
//   - order and identity: for each spec-derived pair of a type's lexicals,
//     both parsed by the type's mapping, each value's Cmp against the
//     other, its Eq and its identity answer as the spec does, Incomparable
//     included. Identity is read through value.Identical, or through Eq on
//     a value that lacks it, as value.Identical's doc states. A pair
//     lexical Parse rejects is a failure.
//   - Emitter functions: for each candidate target, a Go type
//     internal/goshape's Atomic.Scalar or Atomic.Struct gives (every target
//     codegen asks an Emitter for but xs:precisionDecimal's, below), that the
//     Mapping's value.Emitter answers Emit ok for, Run builds Emit's
//     function, and EmitAppend's where that answers ok, and feeds Emit's
//     function every round-trip and invalid lexical. Where Parse rejects the
//     lexical with an *xsderr.Error, the function must return an
//     *xsderr.Error of the same Rule; where Parse accepts it, a nil or plain
//     error, the lexical itself for target string, and, on a round-trip
//     lexical it returns a nil error for, a value EmitAppend's function
//     writes as the vector's canonical. [Run]'s doc states what building them
//     needs.
//
// A type's applicable facets are its builtin.TypeSpec.Facets. Which
// capability each facet's check requires is this package's design, not a
// spec rule:
//
//	minInclusive, maxInclusive, minExclusive, maxExclusive  value.Ordered
//	totalDigits, fractionDigits                             value.DigitCounted
//	length, minLength, maxLength                            value.Lengthed
//	maxScale, minScale                                      value.Scaled
//	enumeration                                             value.Eq
//	explicitTimezone                                        value.TimezoneAware
//	whiteSpace, pattern, assertions                         none
//
// Run does not certify:
//
//   - the value Emit's function returns, beyond target string's and what
//     EmitAppend's function writes for it: for a target EmitAppend answers ok
//     false for, Run checks only the function's error. GAP(backendtest):
//     Emit's value is not compared with codec's conversion of Parse's value
//     to the target. (#4686)
//   - a value.ScopedEmitter's functions: Run asks no Emitter for EmitScoped.
//     GAP(backendtest): no EmitScoped function is built or fed a lexical, and
//     the vectors have no row to feed one (below). (#4793)
//   - the function an xs:precisionDecimal Mapping's Emitter emits for the
//     unnamed struct package codegen's doc gives that type under "The Emitter
//     seam": Run asks no Emitter for it. GAP(backendtest): that struct is no
//     candidate target, and the vectors have no precisionDecimal row to feed
//     its function (below). (#4903)
//   - the widest-space discipline for derived mappings the value package
//     doc states. GAP(backendtest): the vectors carry no lexical a wider
//     ancestor space accepts that a narrow derived mapping must reject.
//     (#4678)
//
// Run iterates the vectors, so a type the vectors carry no row for is never
// checked: of the 20 primitives, QName, NOTATION and precisionDecimal have no
// row. [Run]'s doc states which unmapped types it reports, and
// [Absent]'s how to certify a partial backend, or one that deviates by design.
//
// Vectors are spec-derived — generated from examples and function
// definitions in docs/specs/md (PRINCIPLES 26) — and identical for every
// backend: passing Run is what makes a third-party backend first-class.
package backendtest
