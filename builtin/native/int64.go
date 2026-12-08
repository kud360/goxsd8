package native

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// lexicalRejection is the message parseInt64 and int64Emitter's function give
// a lexical outside xs:integer's lexical space (Datatypes §3.4.13.1), the
// space of every type the int64 Mapping governs, formatted with that lexical.
const lexicalRejection = "%q is not an optional sign followed by one or more digits 0 to 9, which cvc-datatype-valid clause 1 requires through xs:integer's pattern"

// capacityRejection is the message parseInt64 and int64Emitter's function
// give an xs:integer lexical whose value int64 does not hold, formatted with
// that lexical. Every type the int64 Mapping governs is bounded within int64,
// so such a value lies outside its type's bounds (clause 3).
const capacityRejection = "%q denotes an integer outside int64's range, so outside its type's bounds, which cvc-datatype-valid clause 3 requires it to lie within"

// int64Val is a value of xs:long's value space, or of xs:unsignedInt's
// (§3.4.16, §3.4.22): every int64 is one, and no other integer is.
type int64Val int64

// parseInt64 maps an xs:integer lexical (§3.4.13.1): an optional sign, then
// one or more of the digits #x30-#x39, any number of them leading zeros, each
// sign allowed on a form denoting zero (§3.4.22.1) as on any other. It rejects
// any other lexical with lexicalRejection, and one whose value int64 does not
// hold with capacityRejection, both under cvc-datatype-valid.
//
// GAP(datatypes): a lexical beyond int64 is charged cvc-datatype-valid here,
// where strict's xs:decimal Parse accepts it and value's bound facets charge
// cvc-maxInclusive-valid or cvc-minInclusive-valid; the package doc states the
// deviation, and #4568 owns charging the facet rule or ruling the umbrella
// permanent.
func parseInt64(lexical string, _ value.Context) (value.Value, error) {
	digits := lexical
	if digits != "" && (digits[0] == '+' || digits[0] == '-') {
		digits = digits[1:]
	}
	if digits == "" || strings.IndexFunc(digits, func(c rune) bool { return c < '0' || c > '9' }) >= 0 {
		return nil, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, lexicalRejection, lexical)
	}
	// The lexical is strconv's syntax for base 10 now, so its only error left
	// is ErrRange.
	n, err := strconv.ParseInt(lexical, 10, 64)
	if err != nil {
		return nil, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, capacityRejection, lexical)
	}
	return int64Val(n), nil
}

// canonicalInt64 is the Mapping.Canonical wrapper: it rejects a foreign value
// as an *xsderr.Error, as strict's canonical wrappers do.
func canonicalInt64(v value.Value) (string, error) {
	n, ok := v.(int64Val)
	if !ok {
		return "", xsderr.New(ruleDatatypeValid, xsderr.Loc{},
			"int64 canonical: value of type %T is not a native int64", v)
	}
	return n.Canonical(), nil
}

// Canonical renders the canonical representation of §3.4.13.2 and §3.4.22.2:
// no "+" sign and no leading zero, so "-0", "+0" and "00" render "0".
func (n int64Val) Canonical() string { return strconv.FormatInt(int64(n), 10) }

// Cmp is the total order on the integers (§3.4.13, ordered=total). An
// argument not of this type is Incomparable, as strict's decimal Cmp answers
// an argument not of its own.
func (n int64Val) Cmp(other value.Value) value.Ordering {
	o, ok := other.(int64Val)
	if !ok {
		return value.Incomparable
	}
	switch cmp.Compare(n, o) {
	case -1:
		return value.Less
	case 1:
		return value.Greater
	}
	return value.Equal
}

// Eq is integer equality, which is identity (§2.2.2), so int64Val carries no
// Identical: it coincides with the total order's Equal.
func (n int64Val) Eq(other value.Value) bool { return n.Cmp(other) == value.Equal }

// TotalDigits is the count of decimal digits of n's magnitude
// (rf-totalDigits), the sign not among them: 19 for math.MinInt64. Zero
// reports 1, as strict's decimal TotalDigits does.
func (n int64Val) TotalDigits() int {
	// The uint64 negation of a negative n is its magnitude, 1<<63 for
	// math.MinInt64 included.
	magnitude := uint64(n)
	if n < 0 {
		magnitude = -magnitude
	}
	count := 1
	for ; magnitude >= 10; magnitude /= 10 {
		count++
	}
	return count
}

// FractionDigits is 0: an integer has no fractional digit (§3.4.13, whose
// fractionDigits is fixed at 0).
func (int64Val) FractionDigits() int { return 0 }

// int64Targets are the Go types int64Emitter emits a function for: those
// every value of which an int64 holds, int8 to int64 and uint8 to uint32.
var int64Targets = []reflect.Type{
	reflect.TypeFor[int8](), reflect.TypeFor[int16](), reflect.TypeFor[int32](), reflect.TypeFor[int64](),
	reflect.TypeFor[uint8](), reflect.TypeFor[uint16](), reflect.TypeFor[uint32](),
}

// int64Emitter is the [value.Emitter] of the int64 Mapping: the function it
// emits is parseInt64 over a []byte, converted to a target of int64Targets.
type int64Emitter struct{}

// Emit answers ok for a target in int64Targets and false for every other,
// nil and uint64 among them. The function it emits rejects, under
// parseInt64's rule, exactly the lexicals parseInt64 rejects: one outside
// xs:integer's lexical space, and one whose value int64 does not hold. To a
// target narrower than int64 it answers a plain error where the value lies
// outside target's range, as strconv's ParseInt and ParseUint do on the
// canonical form, "-0" being zero, which an unsigned target holds.
func (int64Emitter) Emit(target reflect.Type) (fn string, imports []string, ok bool) {
	if !slices.Contains(int64Targets, target) {
		return "", nil, false
	}
	imports = []string{"github.com/kud360/goxsd8/xsderr"}
	conversion := "return v, nil"
	if target != reflect.TypeFor[int64]() {
		least, greatest := int64(0), int64(1)<<target.Bits()-1
		if target.Kind() <= reflect.Int64 {
			least, greatest = -1<<(target.Bits()-1), 1<<(target.Bits()-1)-1
		}
		conversion = fmt.Sprintf(`if v < %[2]d || v > %[3]d {
		return 0, fmt.Errorf("%%q is outside the range of %[1]s", lexical)
	}
	return %[1]s(v), nil`, target, least, greatest)
		imports = append(imports, "fmt")
	}
	return fmt.Sprintf(`func(lexical []byte) (%[1]s, error) {
	// ruleDatatypeValid is Datatype Valid (Datatypes §4.1.4).
	const ruleDatatypeValid xsderr.Rule = %[2]q
	// The lexical space of xs:integer (Datatypes §3.4.13.1) is [+-]?[0-9]+.
	digits, negative := lexical, false
	if len(digits) > 0 && (digits[0] == '+' || digits[0] == '-') {
		digits, negative = digits[1:], digits[0] == '-'
	}
	if len(digits) == 0 {
		return 0, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, %[3]q, lexical)
	}
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, %[3]q, lexical)
		}
	}
	// limit is the magnitude of int64's greatest value, or of its least
	// after a minus sign.
	limit := uint64(1<<63 - 1)
	if negative {
		limit++
	}
	var magnitude uint64
	for _, c := range digits {
		d := uint64(c - '0')
		if magnitude > (limit-d)/10 {
			return 0, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, %[4]q, lexical)
		}
		magnitude = magnitude*10 + d
	}
	// The int64 negation wraps 1<<63 to the least int64.
	v := int64(magnitude)
	if negative {
		v = -v
	}
	%[5]s
}`, target, ruleDatatypeValid, lexicalRejection, capacityRejection, conversion), imports, true
}

// EmitAppend answers ok for a target in int64Targets and false for every
// other, uint64 among them, not every value of which is the conversion of an
// int64. The function it emits is the one xs:decimal's Emitter in strict
// emits for target: it appends v in base 10, which is Canonical's form of the
// value whose conversion to target is v, §3.4.13.2's integer canonical form
// being xs:decimal's for an integer (§3.3.3.2).
func (int64Emitter) EmitAppend(target reflect.Type) (fn string, imports []string, ok bool) {
	if !slices.Contains(int64Targets, target) {
		return "", nil, false
	}
	decimal, _ := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"})
	return decimal.Emitter.EmitAppend(target)
}
