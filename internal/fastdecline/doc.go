// Package fastdecline carries the condition codegen's fast admission declined
// each top-level element declaration on out of codegen, for the fast census
// under tools/ alone: codegen's exported surface has no consumer for it, and
// tools/ is no library package's import.
//
// # Contract
//
//	type Condition uint8
//	func (c Condition) String() string
//	type Decline struct{ Element xsd.QName; Condition Condition }
//	var Declines func(schema *xsd.Schema, b value.Backend) ([]Decline, error)
//
// A Condition is one decline site of codegen's fast admission, the walk
// codegen's package doc "# The Emitter seam" states the conditions of: each
// constant names one site, each disjunct of a compound test its own, and the
// zero Condition means admitted, so a decline with no Condition has no
// spelling. String is the constant's label, which names the site's function
// and the property it tests; that section, not the label, states the
// condition.
//
// Declines is the hook the census calls: nil until codegen is linked in,
// whose init is its one writer. It returns one Decline per top-level element
// declaration of schema that codegen's fast admission declines under b, in
// [xsd.Schema.Elements] order, each with the Condition the declining ask
// returned; its error is the one codegen's Generate would return for the same
// schema and backend from that admission.
//
// It imports xsd, value and the standard library only.
package fastdecline
