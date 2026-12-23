package strict

import (
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// ruleDatatypeValid is Datatype Valid (Datatypes §4.1.4,
// id="cvc-datatype-valid"), the ONLY rule this package charges: every mapping
// here decides one question — is this literal in its type's ·lexical space·, and
// does the ·lexical mapping· take it to a value in the ·value space·. Facet
// violations belong to the per-facet cvc-* rules charged one layer up (package
// value); a backend never sees a facet. It is a live entry in xsderr's generated
// catalog.
const ruleDatatypeValid xsderr.Rule = "cvc-datatype-valid"

// New returns the spec-exact value.Backend for the primitive cohort so far:
// xs:decimal, xs:precisionDecimal, xs:boolean, xs:string, xs:anyURI, xs:float,
// xs:double, xs:hexBinary, xs:base64Binary, xs:duration, xs:dateTime, the six
// remaining seven-property date/time siblings xs:time, xs:date, xs:gYearMonth,
// xs:gYear, xs:gMonthDay, xs:gDay and xs:gMonth, and xs:QName and xs:NOTATION.
// Each type's value space is represented with full fidelity to the Datatypes
// spec (§3.3.3, §3.3.2, §3.3.1, §3.3.17, §3.3.4, §3.3.5, §3.3.15, §3.3.16,
// §3.3.6, §3.3.7, §3.3.8–§3.3.14, §3.3.18, §3.3.19); a [value.Mapping.Parse]
// rejects any lexical outside the type's lexical space as an *xsderr.Error with
// rule "cvc-datatype-valid" (§4.1.4), never a false validity verdict.
//
// The value each mapping's Parse produces satisfies exactly the capability
// interfaces its applicable facets require (cos-applicable-facets), so a
// consumer discovers what a value can do by capability assertion, never a type
// switch (STYLE T2). The concrete value types are unexported:
//
//   - xs:decimal — [value.Ordered] (total order, §3.3.3.2), [value.Eq],
//     [value.DigitCounted] (totalDigits/fractionDigits) and [value.Canonical].
//     It is deliberately NOT [value.Scaled]: decimal collapses precision, so
//     1.0 and 1.00 are the same value. Its Mapping carries a [value.Emitter]
//     for big.Rat, big.Int and the sized Go integers int8 to uint64.
//   - xs:precisionDecimal — the (·numericalValue·, ·scale·, ·sign·) triple
//     (xsd-precisionDecimal §3.1). [value.Ordered] (PARTIAL order, §3.1: −INF <
//     numeric < +INF, NaN incomparable with everything including itself),
//     [value.Eq] (scale-blind: 1.0 = 1.00), [value.Identical] (scale-SENSITIVE:
//     3, 3.0, 3.00 are distinct and +0 ≠ −0, yet NaN ≡ NaN — PRINCIPLES 18),
//     [value.Scaled] (·scale· kept verbatim), [value.LeastScaled],
//     [value.DigitCounted] (totalDigits counts the coefficient's digits, trailing
//     zeros included; fractionDigits is inert — not an applicable facet, §3.3).
//     Deliberately NOT [value.Lengthed]/[value.TimezoneAware], and NOT
//     [value.Canonical]: a zero whose ·scale· exceeds 2^20 has a canonical form
//     beyond this processor's capacity (xmlschema11-2 §5.4), which only its
//     [value.Mapping.Canonical] error can report. The maxScale/minScale facets
//     are enforced by value/facets.go's scaleFacet through [value.Scaled].
//     Its Mapping carries a [value.Emitter] for the one unnamed struct package
//     github.com/kud360/goxsd8/codegen's doc gives xs:precisionDecimal under
//     "The Emitter seam", and for no other target.
//   - xs:boolean — [value.Eq], [value.Identical] and [value.Canonical]. It is
//     deliberately NOT [value.Ordered] (ordered=false, §3.3.2.3). Its
//     Mapping carries a [value.Emitter] for bool.
//   - xs:string — [value.Eq], [value.Lengthed] (character count) and
//     [value.Canonical]. It is deliberately NOT [value.Ordered]
//     (ordered=false, §3.3.1.3). Its lexical space is Char* (§3.3.1.2), and
//     which XML version's Char is implementation-defined: this backend reads
//     XML 1.0's [2] Char, so Parse rejects a lexical that is not UTF-8, or
//     that holds a character outside Char (U+0000, a surrogate, U+FFFE or
//     U+FFFF among them), with "cvc-datatype-valid", and maps every other
//     lexical to itself. Its Mapping carries a [value.Emitter] for string.
//   - xs:anyURI — [value.Eq], [value.Lengthed] (character count) and
//     [value.Canonical]. It is deliberately NOT [value.Ordered]
//     (ordered=false, §3.3.17.3). Its lexical space is Char* too (§3.3.17.2),
//     read and enforced as xs:string's is; no URI syntax is checked. Its
//     Mapping carries a [value.Emitter] for string.
//   - xs:float, xs:double — [value.Ordered] (PARTIAL order, §3.3.4.3/§3.3.5.3:
//     NaN is incomparable with every value, itself included), [value.Eq],
//     [value.Identical] and [value.Canonical]. Equality and identity genuinely
//     disagree here (NaN ≠ NaN but is identical to itself; +0 = −0 but is not
//     identical to −0), so both capabilities are implemented independently.
//     Deliberately NOT [value.Lengthed]/[value.DigitCounted]/[value.Scaled].
//     xs:float's Mapping carries a [value.Emitter] for float32, and
//     xs:double's one of its own for float64.
//   - xs:hexBinary, xs:base64Binary — [value.Eq], [value.Lengthed] (octet count,
//     §4.3.1.3 clause 1.2 — measured in octets of binary data, never lexical
//     characters) and [value.Canonical]. They are deliberately NOT [value.Ordered]
//     (ordered=false, §3.3.15/§3.3.16), so no bound facet applies to them.
//     Each one's Mapping carries a [value.Emitter] of its own for []byte.
//   - xs:duration — [value.Ordered] (PARTIAL order, §3.3.6.1: the
//     four-reference-dateTime algorithm, Equal only between identical values, so
//     e.g. P1M and P30D, and P22M31D and P23M, are incomparable), [value.Eq] and
//     [value.Identical] (both structural over the (·months·, ·seconds·) tuple)
//     and [value.Canonical]. Deliberately NOT [value.Lengthed]/
//     [value.DigitCounted]/[value.Scaled]/[value.TimezoneAware]: no
//     duration-applicable facet needs them (cos-applicable-facets §4.1.5). Its
//     Mapping carries a [value.Emitter] for the unnamed struct of the fields of
//     its datatype struct, as package github.com/kud360/goxsd8/codegen's doc
//     gives them under "Simple types", and for no other target.
//     xs:dayTimeDuration's and xs:yearMonthDuration's Mappings each carry one of
//     their own, for the unnamed struct of their own datatype struct's fields
//     alone.
//   - xs:dateTime — the seven-property temporal model (§3.3.7.1/§D.2.1).
//     [value.Ordered] (PARTIAL order, §D.2.1: instants compare over
//     ·timeOnTimeline·, but a timezone-less value is Incomparable to a
//     timezone-aware one whose ±14h-imputed instants straddle it),
//     [value.Eq] and [value.Identical] (which genuinely diverge: a
//     timezone-shifted pair denoting the same instant is Eq but not Identical,
//     since Identical compares the stored ·timezoneOffset· exactly),
//     [value.Canonical] and [value.TimezoneAware] (the explicitTimezone facet,
//     §4.3.14, reads HasTimezone). Deliberately NOT [value.Lengthed]/
//     [value.DigitCounted]/[value.Scaled]. Its Mapping carries a
//     [value.Emitter] for the unnamed struct of the fields of its datatype
//     struct, as package github.com/kud360/goxsd8/codegen's doc gives them
//     under "Simple types", and for no other target.
//   - xs:time, xs:date, xs:gYearMonth, xs:gYear, xs:gMonthDay, xs:gDay, xs:gMonth
//     — the same seven-property model as xs:dateTime (§3.3.8–§3.3.14/§D.2.1),
//     each a lexical "projection" that forces a per-type subset of the seven
//     properties ·absent· (e.g. time drops year/month/day, gYear keeps only
//     year). Same capability set and rationale as xs:dateTime: [value.Ordered]
//     (PARTIAL order over ·timeOnTimeline·, ordered=partial for all seven),
//     [value.Eq] and [value.Identical] (Eq/Identical diverge on a
//     timezone-shifted pair as for dateTime), [value.Canonical] and
//     [value.TimezoneAware]. Deliberately NOT [value.Lengthed]/
//     [value.DigitCounted]/[value.Scaled] — no applicable facet needs them
//     (cos-applicable-facets §4.1.5: no length family). Each one's Mapping
//     carries a [value.Emitter] as xs:dateTime's does, for the unnamed struct
//     of its own datatype struct's fields.
//   - xs:dateTimeStamp — a restriction of xs:dateTime (§3.4.28) fixing
//     explicitTimezone=required; its value representation, order, and canonical
//     mapping are dateTime's UNCHANGED (the spec defines no separate canonical
//     mapping for it, §3.4.28.1), so it aliases dateTime's Mapping verbatim,
//     its Emitter included, which answers for no struct whose TimezoneOffset
//     is an int16, as dateTimeStamp's datatype struct's is; the mandatory
//     timezone is enforced by the generic explicitTimezone facet pipeline
//     (#108), not by this backend.
//   - xs:QName, xs:NOTATION — the {namespace name, local part} tuple
//     (§3.3.18/§3.3.19). Their lexical mapping is CONTEXT-DEPENDENT: Parse
//     resolves the prefix (empty prefix = default namespace) against the
//     [value.Context]'s in-scope namespace bindings, rejecting an unresolvable
//     prefix or malformed grammar as cvc-datatype-valid (§4.1.4). [value.Eq]
//     (value-space tuple equality; a QName never equals a same-tuple NOTATION,
//     they are distinct value types) and [value.Lengthed] (rune count of the
//     local part — length is applicable but deprecated, and §4.3.1.3 clause 1.3
//     makes any value length-facet-valid, so the count never gates validity).
//     Deliberately NOT [value.Ordered] (ordered=false, §3.3.18/§3.3.19) and,
//     uniquely in this cohort, their [value.Mapping.Canonical] is nil: the spec
//     defines NO canonical representation for either (their lexical forms vary
//     with context). Each one's Mapping carries a [value.Emitter] that is a
//     [value.ScopedEmitter], for the unnamed struct of a Space and a Local
//     string, and answers Emit and EmitAppend ok false for every target.
func New() value.Backend { return backend{} }

// backend is the spec-exact primitive-cohort mapping. It carries no state: the
// mappings are pure functions, so a value receiver with an empty struct keeps
// New a plain constructor (STYLE T1) with nothing to misconfigure.
type backend struct{}

// Mapping dispatches on the builtin QName. It is a switch, not a map ranged
// into output (STYLE D2/D3), and covers only the cohort types; ok is false for
// every other name, including non-XML-Schema-namespace names.
func (backend) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if typ.Space != xsd.XMLSchemaNS {
		return value.Mapping{}, false
	}
	switch typ.Local {
	case "decimal":
		return value.Mapping{Parse: parseDecimal, Canonical: canonicalDecimal, Emitter: decimalEmitter{}}, true
	case "precisionDecimal":
		return value.Mapping{Parse: parsePrecisionDecimal, Canonical: canonicalPrecisionDecimal, Emitter: precisionDecimalEmitter{}}, true
	case "boolean":
		return value.Mapping{Parse: parseBoolean, Canonical: canonicalBoolean, Emitter: boolEmitter{}}, true
	case "string":
		return value.Mapping{Parse: parseString, Canonical: canonicalString, Emitter: stringEmitter{}}, true
	case "anyURI":
		return value.Mapping{Parse: parseAnyURI, Canonical: canonicalAnyURI, Emitter: anyURIEmitter{}}, true
	case "float":
		return value.Mapping{Parse: parseFloat, Canonical: canonicalFloat, Emitter: floatEmitter{}}, true
	case "double":
		return value.Mapping{Parse: parseDouble, Canonical: canonicalDouble, Emitter: doubleEmitter{}}, true
	case "hexBinary":
		return value.Mapping{Parse: parseHexBinary, Canonical: canonicalHexBinary, Emitter: hexBinaryEmitter{}}, true
	case "base64Binary":
		return value.Mapping{Parse: parseBase64Binary, Canonical: canonicalBase64Binary, Emitter: base64BinaryEmitter{}}, true
	case "duration":
		return value.Mapping{Parse: parseDuration, Canonical: canonicalDuration, Emitter: durationFull}, true
	// yearMonthDuration (§3.4.26) and dayTimeDuration (§3.4.27) are restrictions
	// of duration to its year-month / day-time half. They do NOT alias
	// parseDuration/canonicalDuration: per value.Mapping's contract Parse must gate
	// each type's OWN narrower lexical space (value/backend.go), which
	// parseDuration's wide §3.3.6.2 grammar would not; and the canonical forms
	// genuinely differ — yearMonthDuration's zero value has NO canonical
	// representation ("PT0S" is outside its [^DT]* space, §3.4.26.1 Note), which
	// durationVal.Canonical cannot express. Each carries its own Parse/Canonical.
	case "yearMonthDuration":
		return value.Mapping{Parse: parseYearMonthDuration, Canonical: canonicalYearMonthDuration, Emitter: durationYearMonth}, true
	case "dayTimeDuration":
		return value.Mapping{Parse: parseDayTimeDuration, Canonical: canonicalDayTimeDuration, Emitter: durationDayTime}, true
	case "dateTime":
		return value.Mapping{Parse: parseDateTime, Canonical: canonicalDateTime, Emitter: temporalDateTime}, true
	case "dateTimeStamp":
		// dateTimeStamp (§3.4.28) is a restriction of dateTime whose lexical/canonical
		// mapping IS dateTime's, restricted to the tz-present value subset (§3.4.28.1);
		// no independent representation exists, so this aliases dateTime's Mapping
		// verbatim. The tz-required constraint is enforced generically by the
		// explicitTimezone facet pipeline (§4.3.14, cvc-explicitTimezone-valid),
		// reading dateTimeVal's value.TimezoneAware — NOT re-checked here, to avoid
		// encoding the same constraint twice (PRINCIPLES 5). Do NOT copy this alias
		// reflexively for the next derived type (e.g. yearMonthDuration/
		// dayTimeDuration): their canonical forms genuinely differ from duration's,
		// so they will need their own Canonical — re-ground each case against the
		// spec, don't assume aliasing is always correct.
		return value.Mapping{Parse: parseDateTime, Canonical: canonicalDateTime, Emitter: temporalDateTime}, true
	case "time":
		return value.Mapping{Parse: parseTime, Canonical: canonicalTime, Emitter: temporalTime}, true
	case "date":
		return value.Mapping{Parse: parseDate, Canonical: canonicalDate, Emitter: temporalDate}, true
	case "gYearMonth":
		return value.Mapping{Parse: parseGYearMonth, Canonical: canonicalGYearMonth, Emitter: temporalGYearMonth}, true
	case "gYear":
		return value.Mapping{Parse: parseGYear, Canonical: canonicalGYear, Emitter: temporalGYear}, true
	case "gMonthDay":
		return value.Mapping{Parse: parseGMonthDay, Canonical: canonicalGMonthDay, Emitter: temporalGMonthDay}, true
	case "gDay":
		return value.Mapping{Parse: parseGDay, Canonical: canonicalGDay, Emitter: temporalGDay}, true
	case "gMonth":
		return value.Mapping{Parse: parseGMonth, Canonical: canonicalGMonth, Emitter: temporalGMonth}, true
	case "QName":
		// No canonical mapping: the spec defines none for QName (§3.3.18), so
		// Canonical is nil (value.Mapping documents nil Canonical as legitimate).
		return value.Mapping{Parse: parseQName, Canonical: nil, Emitter: qnameEmitter{typ: "xs:QName"}}, true
	case "NOTATION":
		// No canonical mapping either (§3.3.19), so Canonical is nil.
		return value.Mapping{Parse: parseNOTATION, Canonical: nil, Emitter: qnameEmitter{typ: "xs:NOTATION"}}, true
	}
	return value.Mapping{}, false
}
