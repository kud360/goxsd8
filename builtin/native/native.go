package native

import (
	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// ruleDatatypeValid is Datatype Valid (Datatypes §4.1.4,
// id="cvc-datatype-valid"), the only rule this package charges, as package
// builtin/strict's constant of that name is for strict.
const ruleDatatypeValid xsderr.Rule = "cvc-datatype-valid"

// New returns the native value.Backend: xs:long and xs:unsignedInt mapped to
// an int64 value, and every other type mapped as package
// github.com/kud360/goxsd8/builtin/strict's New maps it. The package doc
// states what the int64 mapping governs and where it deviates from strict.
func New() value.Backend { return value.Override(strict.New(), partial{}) }

// partial is the native mappings New lays over strict's. It carries no state,
// as strict's backend carries none.
type partial struct{}

// Mapping answers ok for xs:long and xs:unsignedInt alone, with one Mapping
// for both: the two types differ in their bound facets, which value's facet
// pipeline checks, and not in their lexical mapping (§3.4.16, §3.4.22). Its
// Parse yields a negative value under xs:unsignedInt too, so
// int64Emitter.EmitAppend's int64 target keeps value.Emitter's promise there.
// Through value's governingNode, the Mapping also governs xs:int, xs:short and
// xs:byte, which derive from xs:long, and xs:unsignedShort and xs:unsignedByte,
// which derive from xs:unsignedInt. It maps no unbounded integer type, whose
// space int64 cannot hold (Datatypes §5.4).
//
// GAP(value): with xs:long and xs:unsignedInt mapped here, xs:int against
// xs:integer, xs:long against xs:unsignedInt and xs:unsignedInt against
// xs:unsignedLong resolve to different governing mappings, so a
// value-constraint pair of them is one ValueSpace leaves undecided (#2087).
// The two GAP(xsd) markers on package xsd's fixedValueConstraintSubsumes and
// checkAttributeValueConstraintSubsumes state that case and the direction of
// each reader that meets it.
func (partial) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if typ.Space != xsd.XMLSchemaNS || (typ.Local != "long" && typ.Local != "unsignedInt") {
		return value.Mapping{}, false
	}
	return value.Mapping{Parse: parseInt64, Canonical: canonicalInt64, Emitter: int64Emitter{}}, true
}
