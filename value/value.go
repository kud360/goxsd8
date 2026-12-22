package value

import (
	"iter"
	"math/big"
)

// Value is the open representation of a typed XSD value. It is deliberately
// not a sealed interface (PRINCIPLES 2): backends bring their own value types.
// What a value can do is discovered through the small capability interfaces in
// this package (STYLE T2), never a type switch over concrete types.
type Value = any

// Ordering is the result of an [Ordered] comparison. XSD value spaces are
// PARTIALLY ordered (Datatypes §4.2.1, rf-ordered: the ordered fundamental
// facet is total, partial, or false) — float/double/duration and the
// date/time family are only partially ordered, so a comparison may yield no
// order at all. Cross-space comparisons and timezone-less vs timezone-aware
// date/times are Incomparable.
//
// A type whose ordered facet is false is not obliged to report Incomparable
// for everything: false means no order is defined for facet purposes, which
// does not preclude an [Eq]-only capability.
type Ordering int

const (
	// Less means the receiver sorts before the argument.
	Less Ordering = iota
	// Equal means the two values compare equal in their shared value space.
	Equal
	// Greater means the receiver sorts after the argument.
	Greater
	// Incomparable means no order relates the two values (different value
	// spaces, or a partial-order gap such as timezone-less vs
	// timezone-aware, or NaN in float/double).
	Incomparable
)

// Eq reports value-space equality (Datatypes §2.2.2, equality). Note that
// equality is not identity: in float/double NaN is not equal to itself, and
// +0 and -0 are equal but not identical — see [Identical].
type Eq interface {
	// Eq reports whether the receiver equals other in their value space.
	//
	// other may be any Value, one another Mapping produced included. Eq
	// answers it without panicking, and answers false where it cannot relate
	// other's representation to its own; for two values of one primitive's
	// value space that false is not the space's equality (Datatypes §2.2.1).
	Eq(other Value) bool
}

// Ordered is a value that carries a partial order in addition to equality.
// Bounded types (those to which minInclusive/maxExclusive/… apply) implement
// it so bound facets can be checked. Cmp returns [Incomparable] rather than a
// spurious order when the two values do not relate (rf-ordered).
type Ordered interface {
	Eq
	// Cmp orders the receiver against other, yielding [Incomparable] when no
	// order relates them.
	Cmp(other Value) Ordering
}

// Identical reports the "identity" relation, which is distinct from order
// equality (PRINCIPLES 18, Datatypes §2.2.2). Enumeration matching
// (cvc-enumeration-valid, §4.3.5.4) accepts a value that is "equal or
// identical" to a member, so identity must distinguish cases [Eq] cannot:
// NaN is identical to NaN even though it is never equal to itself, and +0 is
// not identical to -0 even though they are equal.
//
// A value type whose identity relation DIFFERS from its equality relation MUST
// implement this interface. A value that carries only [Eq] is therefore taken
// to have identity == equality, which §2.2.2 settles for it ("the equality
// relation for most datatypes IS the identity relation"), and [Eq] answers
// wherever identity is asked: enumeration matching above, and au-props-correct
// clause 3 (Structures §3.5.6), which tests strict identity alone.
type Identical interface {
	// Identical reports whether the receiver is the identical value to other.
	// An other this value cannot relate is answered as [Eq] states.
	Identical(other Value) bool
}

// Lengthed is a value whose length the length/minLength/maxLength facets
// measure (Datatypes §4.3.1–§4.3.3).
type Lengthed interface {
	// Len returns the value's length in its primitive's unit (Datatypes
	// §4.3.1): characters for string and anyURI, one per Unicode code point
	// (a Go rune, not a byte); octets of the binary data for hexBinary and
	// base64Binary; items for a list value, which this package's list mapping
	// produces. The length facets accept every QName and NOTATION value
	// whatever Len answers.
	Len() int
}

// Listed is a list-variety value (Datatypes §4.1.4 clause 2.2, dv_list): the
// ordered sequence of its items, each a value of the list's {item type
// definition}. It is how a consumer reads a list value's items without a type
// switch over a backend's concrete types (STYLE T2) — xpath's XDM
// representation of a list (Datatypes dt-xdmrep) is the sequence it ranges.
type Listed interface {
	// Items yields the list's items in order.
	Items() iter.Seq[Value]
}

// DigitCounted is a value the totalDigits and fractionDigits facets constrain
// (Datatypes §4.3.11–§4.3.12).
type DigitCounted interface {
	// TotalDigits returns the least positive t at which the value is
	// facet-valid against a totalDigits of t, under its datatype's
	// cvc-totalDigits-valid.
	TotalDigits() int
	// FractionDigits returns the number of fractional decimal digits.
	FractionDigits() int
}

// Scaled is a value that retains a decimal scale as part of its identity.
// precisionDecimal keeps its lexical scale in the value: 3, 3.0 and 3.00 are
// distinct, numerically equal values (xsd-precisionDecimal). ·scale· is an
// unbounded integer (xsd-precisionDecimal §3.1, vp-pd-precision), so it is
// never narrowed to a host int.
type Scaled interface {
	// Scale returns the value's ·scale·. scale is a fresh value the caller owns;
	// ok is false, and scale nil, for a value whose ·scale· is absent (the
	// specials NaN/±INF).
	Scale() (scale *big.Int, ok bool)
}

// LeastScaled is a [Scaled] value whose equal values (Datatypes §2.2.2) do
// not all share its ·scale·, as precisionDecimal's do not: 1.5 = 1.50.
// CheckFacetRestriction asks a base maxScale or totalDigits facet of a derived
// bound {value} through it. Against a bound {value} that does not implement it, a
// base maxScale facet is never charged, and a base totalDigits facet is charged
// only where the {value} is not Scaled, by its own TotalDigits.
type LeastScaled interface {
	Scaled
	// LeastScale returns the least ·scale· of any value equal to the receiver,
	// as a fresh *big.Int the caller owns. ok false answers that none is
	// least: a zero equals zeros of every ·scale·, and no value equal to NaN,
	// INF or -INF carries one.
	LeastScale() (scale *big.Int, ok bool)
}

// TimezoneAware is a date/time-family value the explicitTimezone facet
// constrains (Datatypes §4.3.14).
type TimezoneAware interface {
	// HasTimezone reports whether the value carries an explicit timezone.
	HasTimezone() bool
}

// Canonical is a value that can render its own canonical lexical form.
//
// Canonical representations are an optional convenience the spec provides
// "for the use of other applications" (Datatypes, dt-canonical-representation);
// they are NOT required for schema processing itself. So this capability is
// exercised by callers that want a normalized string, and it MAY be surfaced to
// users, but it is not mandatory infrastructure. A backend whose type has no
// canonical mapping (e.g. QName, see [Mapping]) simply does not implement it,
// and a nil [Mapping.Canonical] is legitimate.
//
// Its string-only signature carries no error channel, so neither per-value case
// [Mapping.Canonical] reports by error is expressible here: the partial-domain
// case — a VALID value of a type that DOES have a canonical mapping but whose
// own would-be canonical form falls outside its lexical space
// (dt-canonical-mapping, §2.3.1's "(where possible)"; e.g. yearMonthDuration
// ·months·=0∧·seconds·=0, §3.4.26.1 Note) — and the beyond-capacity case, a
// canonical form the backend declines to produce (Datatypes §5.4). A value
// whose type can reach the beyond-capacity case does not implement this
// capability at all, since no string answers for it. The two are therefore
// not redundant encodings of the same thing.
type Canonical interface {
	// Canonical returns the value's canonical lexical representation.
	Canonical() string
}
