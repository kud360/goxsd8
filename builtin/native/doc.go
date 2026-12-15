// Package native is the Go-friendly value backend: familiar Go types
// with documented, deliberate deviations from the spec value spaces.
//
// Use native for ergonomic data binding (codegen fields people want to
// touch); use strict when verdict-grade fidelity matters. Mix per type
// with value.Override.
//
// # Current coverage
//
// [New] returns package github.com/kud360/goxsd8/builtin/strict's backend
// with xs:long and xs:unsignedInt mapped to one int64-backed value instead.
// That one mapping, shared by the two types, also governs xs:int, xs:short
// and xs:byte, which derive from xs:long, and xs:unsignedShort and
// xs:unsignedByte, which derive from xs:unsignedInt; every other type,
// xs:integer, xs:nonNegativeInteger and xs:unsignedLong among them, keeps
// strict's mapping. Its Parse accepts xs:integer's lexical space (Datatypes
// §3.4.13.1), leading zeros and a sign on a form denoting zero included
// (§3.4.22.1), and its value carries [value.Ordered], [value.Eq],
// [value.DigitCounted] and [value.Canonical], rendering the canonical
// representation of §3.4.13.2. Its Mapping carries a [value.Emitter] for the
// Go types int8 to int64 and uint8 to uint32. The backend passes
// value/backendtest's Run with no option.
//
// Two deviations from strict follow, both within these seven types:
//
//   - A lexical whose value int64 does not hold is rejected by the mapping's
//     Parse under cvc-datatype-valid (clause 3), in place of the facet rule
//     strict charges it: cvc-maxInclusive-valid or cvc-minInclusive-valid on
//     the seven themselves. The verdict, invalid, is the same, since each of
//     the seven is bounded within int64, and the capacity is this backend's
//     (Datatypes §5.4). The spec fixes that verdict, not the rule reported:
//     cvc-datatype-valid delegates the bounds to cvc-facet-valid (§4.1.4),
//     and the backend chooses the rule ID a Parse rejection carries
//     ([value.Mapping]). The cvc-datatype-valid umbrella stands, since a
//     Parse charging the bound facet would still differ from strict: on some
//     types derived from the seven, strict charges such a lexical
//     cvc-enumeration-valid or cvc-totalDigits-valid. GAP(datatypes): which
//     rule such a lexical is charged, RULED permanent by #4568.
//   - GAP(value): a value-constraint pair whose two types now resolve to
//     different governing mappings, xs:int against xs:integer, xs:long
//     against xs:unsignedInt and xs:unsignedInt against xs:unsignedLong, is
//     not compared (#2087).
//
// # Planned representations (M12 — not yet implemented)
//
//   - the rest of the integer family — none planned: the unbounded
//     xs:integer, xs:nonPositiveInteger, xs:negativeInteger,
//     xs:nonNegativeInteger and xs:positiveInteger (Datatypes §3.4.13,
//     §3.4.14, §3.4.15, §3.4.20, §3.4.25), and xs:unsignedLong, bounded but
//     beyond int64 (§3.4.21), keep strict's mapping (see "Current
//     coverage"), which holds every integer, so no lexical of theirs exceeds
//     a capacity of this backend (§5.4).
//   - decimal, float, double — float64 (a deviation: decimal loses
//     precision beyond float64).
//   - precisionDecimal — float64 with scale facets admitted but inert
//     (documented deviation; use strict where scale semantics matter).
//   - date/time family — time.Time with documented timezone folding;
//     duration — time.Duration (a deviation: no month/year components).
//   - string family — string; binaries — []byte; QName — a small
//     namespace/local struct.
//
// Each planned representation that deviates will be documented on its
// mapping and checked by this package's own tests; value/backendtest's Absent
// states how Run certifies the rest of the backend.
package native
