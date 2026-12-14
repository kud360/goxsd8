// Package backendtest is the conformance kit for value backends: run it
// against any value.Backend — the shipped builtin/strict or your own — to
// verify it implements the value contracts correctly.
//
// # Contract (uncertified: Emitter emissions, derived-mapping discipline)
//
//	func Run(t *testing.T, b value.Backend, opts ...Option)
//
// Run drives, per builtin type that has vectors and that the backend maps:
//
//   - lexical → value → canonical round-trips over spec-derived vectors
//     (valid lexicals map; invalid lexicals error; canonical output is
//     the spec's canonical mapping of the value). An invalid lexical's
//     error chain must hold an *xsderr.Error; Run does not check which rule
//     that error carries.
//   - capability coverage: the value each mapping produces implements
//     every capability interface the type's applicable facets require, per
//     the table below — a missing capability or a facet the table does not
//     classify is a loud failure.
//   - length units: for every string, hexBinary and base64Binary vector,
//     the value's value.Lengthed Len equals the vector's spec-derived length
//     (Datatypes §4.3.1), so a Len counted in other units than
//     value.Lengthed defines fails.
//   - order and identity: for each spec-derived pair of a type's lexicals,
//     both parsed by the type's mapping, each value's Cmp against the
//     other, its Eq and its identity answer as the spec does, Incomparable
//     included. Identity is read through value.Identical, or through Eq on
//     a value that lacks it, as value.Identical's doc states. A pair
//     lexical Parse rejects is a failure.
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
//   - a value.Emitter's emissions: Run never calls Emit or EmitAppend.
//     GAP(backendtest): a backend's generated functions are not checked
//     against its Parse and Canonical. (#4545)
//   - the widest-space discipline for derived mappings the value package
//     doc states. GAP(backendtest): the vectors carry no lexical a wider
//     ancestor space accepts that a narrow derived mapping must reject.
//     (#4678)
//
// Run iterates the vectors, so a type the vectors carry no row for is never
// checked: of the 20 primitives, anyURI, QName, NOTATION and precisionDecimal
// have no row. [Run]'s doc states which unmapped types it reports, and
// [Absent]'s how to certify a partial backend.
//
// Vectors are spec-derived — generated from examples and function
// definitions in docs/specs/md (PRINCIPLES 26) — and identical for every
// backend: passing Run is what makes a third-party backend first-class.
package backendtest
