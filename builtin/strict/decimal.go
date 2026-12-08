package strict

import (
	"fmt"
	"math"
	"math/big"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsderr"
)

// decimalLexical is the decimal lexical space (Datatypes §3.3.3.1,
// decimal-lexical-representation): an optional sign then either a digit run
// with an optional fractional tail, or a bare fractional tail. There is NO
// exponent production — "1E2" is a decimal lexical-space violation (unlike
// float/double). Anchored so the whole literal must match; whiteSpace handling
// is a pre-lexical pipeline stage, so Parse rejects any stray whitespace here.
var decimalLexical = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)$`)

// decimalVal is a decimal value kept as unscaled × 10^-scale, normalized to
// MINIMAL form at parse time (no trailing fractional zeros, scale ≥ 0). big.Int
// (not big.Rat, which would reduce 1020/100 to 51/5 and destroy the scale that
// fractionDigits needs). Because the value space collapses precision — 2.0 is
// not distinct from 2.00 (dt-decimal-datatype) — the minimal form is the value:
// two decimals are equal iff their minimal (unscaled, scale) pairs agree.
type decimalVal struct {
	unscaled *big.Int
	scale    int
}

var bigTen = big.NewInt(10)

// parseDecimal maps a decimal lexical to its value (f-decimalLexmap,
// §3.3.3.2), normalizing to minimal form immediately so equality, canonical
// form and digit counts all read off one stored fact (STYLE D3).
func parseDecimal(lexical string, _ value.Context) (value.Value, error) {
	if !decimalLexical.MatchString(lexical) {
		return nil, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, decimalRejection, lexical)
	}

	neg := false
	body := lexical
	switch body[0] {
	case '+':
		body = body[1:]
	case '-':
		neg = true
		body = body[1:]
	}

	intPart, fracPart := body, ""
	if i := strings.IndexByte(body, '.'); i >= 0 {
		intPart, fracPart = body[:i], body[i+1:]
	}

	// The regex guarantees at least one digit across intPart+fracPart, so
	// SetString cannot fail; leading zeros are absorbed by base-10 parsing.
	unscaled, ok := new(big.Int).SetString(intPart+fracPart, 10)
	if !ok {
		return nil, xsderr.New(ruleDatatypeValid, xsderr.Loc{},
			"%q has no digits, so it is not in the lexical space of xs:decimal, which cvc-datatype-valid clause 2.1 requires it to be in", lexical)
	}
	if neg {
		unscaled.Neg(unscaled)
	}
	scale := len(fracPart)

	// Strip trailing fractional zeros so 1.20 → (12, 1) and 2.00 → (2, 0):
	// the value collapses precision, so the minimal pair is the identity.
	q, mod := new(big.Int), new(big.Int)
	for scale > 0 {
		q.QuoRem(unscaled, bigTen, mod)
		if mod.Sign() != 0 {
			break
		}
		unscaled.Set(q)
		scale--
	}

	return decimalVal{unscaled: unscaled, scale: scale}, nil
}

// decimalRejection is the message parseDecimal and decimalEmitter's function
// give a lexical outside xs:decimal's lexical space, formatted with that
// lexical.
const decimalRejection = "%q is not in the lexical space of xs:decimal, which cvc-datatype-valid clause 2.1 requires it to be in"

// decimalTargets are the sized Go integers decimalEmitter emits a function
// for, int8 to uint64.
var decimalTargets = []reflect.Type{
	reflect.TypeFor[int8](), reflect.TypeFor[int16](), reflect.TypeFor[int32](), reflect.TypeFor[int64](),
	reflect.TypeFor[uint8](), reflect.TypeFor[uint16](), reflect.TypeFor[uint32](), reflect.TypeFor[uint64](),
}

// decimalEmitter is the [value.Emitter] of xs:decimal's Mapping: the function
// it emits is parseDecimal over a []byte, to a sized integer of
// decimalTargets, a big.Int or a big.Rat.
type decimalEmitter struct{}

// Emit answers ok for a target in decimalTargets, for big.Int and for big.Rat,
// and false for every other target, nil among them. The function it emits
// reads the lexical as parseDecimal's decimalLexical does, rejecting any other
// with parseDecimal's Rule before it converts, so math/big never reads a
// lexical outside decimalLexical. To an integer target it answers a plain
// error where the value has a nonzero fractional digit, and to a sized one
// where it lies outside target's range, as strconv's ParseInt and ParseUint do
// on the canonical form, "-0" being zero, which an unsigned target holds. A
// big.Int is math/big's reading of the integer digits in base 10, zero where
// there are none, and a big.Rat its reading of the lexical after its sign,
// either negated for a minus sign.
func (decimalEmitter) Emit(target reflect.Type) (fn string, imports []string, ok bool) {
	zero, conversion := "0", ""
	imports = []string{"fmt", "github.com/kud360/goxsd8/xsderr"}
	switch {
	case target == reflect.TypeFor[big.Int]():
		zero = "big.Int{}"
		conversion = integral(target, zero) + `var v big.Int
	if len(digits) == 0 {
		return v, nil
	}
	if _, ok := v.SetString(string(digits), 10); !ok {
		return big.Int{}, fmt.Errorf("big.Int does not read %q in base 10", digits)
	}
	if negative {
		v.Neg(&v)
	}
	return v, nil`
		imports = append(imports, "math/big")
	case target == reflect.TypeFor[big.Rat]():
		zero = "big.Rat{}"
		conversion = `var v big.Rat
	if _, ok := v.SetString(string(lexical[start:])); !ok {
		return big.Rat{}, fmt.Errorf("big.Rat does not read %q", lexical[start:])
	}
	if negative {
		v.Neg(&v)
	}
	return v, nil`
		imports = append(imports, "math/big")
	case slices.Contains(decimalTargets, target):
		conversion = integral(target, zero) + sized(target)
	default:
		return "", nil, false
	}
	return fmt.Sprintf(`func(lexical []byte) (%[1]s, error) {
	// ruleDatatypeValid is Datatype Valid (Datatypes §4.1.4).
	const ruleDatatypeValid xsderr.Rule = %[2]q
	// The lexical space of xs:decimal (Datatypes §3.3.3.1) is
	// [+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+).
	i, negative := 0, false
	if i < len(lexical) && (lexical[i] == '+' || lexical[i] == '-') {
		negative = lexical[i] == '-'
		i++
	}
	start := i
	for i < len(lexical) && '0' <= lexical[i] && lexical[i] <= '9' {
		i++
	}
	digits, fraction := lexical[start:i], lexical[i:i]
	if i < len(lexical) && lexical[i] == '.' {
		i++
		point := i
		for i < len(lexical) && '0' <= lexical[i] && lexical[i] <= '9' {
			i++
		}
		fraction = lexical[point:i]
	}
	if i != len(lexical) || len(digits)+len(fraction) == 0 {
		return %[4]s, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, %[3]q, lexical)
	}
	%[5]s
}`, target, ruleDatatypeValid, decimalRejection, zero, conversion), imports, true
}

// EmitAppend answers ok for a target in decimalTargets and false for every
// other, big.Int and big.Rat among them. The function it emits appends v in
// base 10 as strconv's AppendInt or AppendUint does, which is
// canonicalDecimal's form of an integer (f-decimalCanmap through
// f-noDecCanMap).
func (decimalEmitter) EmitAppend(target reflect.Type) (fn string, imports []string, ok bool) {
	if !slices.Contains(decimalTargets, target) {
		return "", nil, false
	}
	call := "strconv.AppendInt(dst, int64(v), 10)"
	if target.Kind() >= reflect.Uint8 {
		call = "strconv.AppendUint(dst, uint64(v), 10)"
	}
	return fmt.Sprintf(`func(dst []byte, v %s) []byte {
	return %s
}`, target, call), []string{"strconv"}, true
}

// integral is the source of the step of decimalEmitter's function to target,
// an integer whose zero value zero spells, that answers a plain error where
// the value has a nonzero fractional digit.
func integral(target reflect.Type, zero string) string {
	return fmt.Sprintf(`for _, c := range fraction {
		if c != '0' {
			return %[2]s, fmt.Errorf("%%q has a nonzero fractional digit, so no %[1]s holds its value", lexical)
		}
	}
	`, target, zero)
}

// sized is the source of the last step of decimalEmitter's function to
// target, one of decimalTargets: a plain error where the value of the integer
// digits and sign lies outside target's range, and otherwise that value.
func sized(target reflect.Type) string {
	bits := target.Bits()
	// above and below are the magnitudes of target's greatest and least
	// values: below is 0 for an unsigned target.
	above, below := uint64(math.MaxUint64)>>(64-bits), uint64(0)
	result := fmt.Sprintf("return %s(magnitude), nil", target)
	if target.Kind() >= reflect.Int8 && target.Kind() <= reflect.Int64 {
		above, below = above>>1, above>>1+1
		result = fmt.Sprintf("if negative {\n\t\treturn %[1]s(-int64(magnitude)), nil\n\t}\n\t%[2]s", target, result)
	}
	return fmt.Sprintf(`limit := uint64(%[2]d)
	if negative {
		limit = %[3]d
	}
	var magnitude uint64
	for _, c := range digits {
		d := uint64(c - '0')
		if d > limit || magnitude > (limit-d)/10 {
			return 0, fmt.Errorf("%%q is outside the range of %[1]s", lexical)
		}
		magnitude = magnitude*10 + d
	}
	%[4]s`, target, above, below, result)
}

// canonicalDecimal is the Mapping.Canonical wrapper: it rejects a foreign value
// as an *xsderr.Error rather than panicking (warden guardrail).
func canonicalDecimal(v value.Value) (string, error) {
	d, ok := v.(decimalVal)
	if !ok {
		return "", xsderr.New(ruleDatatypeValid, xsderr.Loc{},
			"decimal canonical: value of type %T is not a strict decimal", v)
	}
	return d.Canonical(), nil
}

// Canonical renders the canonical decimal lexical (f-decimalCanmap, §3.3.3.2):
// an integer value gets NO decimal point ("+1.0" → "1"); otherwise a mandatory
// point with at least one digit on each side and no superfluous zeros
// ("010.20" → "10.2"). No leading '+'.
func (d decimalVal) Canonical() string {
	if d.scale == 0 {
		return d.unscaled.String()
	}
	abs := new(big.Int).Abs(d.unscaled).String()
	for len(abs) <= d.scale {
		abs = "0" + abs
	}
	intPart := abs[:len(abs)-d.scale]
	fracPart := abs[len(abs)-d.scale:]
	sign := ""
	if d.unscaled.Sign() < 0 {
		sign = "-"
	}
	return sign + intPart + "." + fracPart
}

// Cmp is the total order on decimal (§3.3.3.2, ordered=total). A non-decimal
// argument is Incomparable rather than a spurious order (rf-ordered).
func (d decimalVal) Cmp(other value.Value) value.Ordering {
	o, ok := other.(decimalVal)
	if !ok {
		return value.Incomparable
	}
	l, r := alignDecimals(d, o)
	switch l.Cmp(r) {
	case -1:
		return value.Less
	case 1:
		return value.Greater
	}
	return value.Equal
}

// Eq is decimal equality, which is identity in a precision-collapsed space
// (§2.2.2, no decimal carve-out): it coincides with the total order's Equal.
func (d decimalVal) Eq(other value.Value) bool { return d.Cmp(other) == value.Equal }

// FractionDigits is the count of fractional digits of the minimal value
// (rf-fractionDigits) — the normalized scale, so "010.20" reports 1, not 2.
func (d decimalVal) FractionDigits() int { return d.scale }

// TotalDigits is the count of significant decimal digits of the minimal value
// (rf-totalDigits) — the digit count of the minimal unscaled coefficient, so
// "010.20" reports 3, not 5. The zero value has no nonzero digits; XSD offers
// no explicit rule for it, so we report 1 ("0" is one digit) to keep
// totalDigits ≥ 1 for every value.
func (d decimalVal) TotalDigits() int {
	if d.unscaled.Sign() == 0 {
		return 1
	}
	return len(new(big.Int).Abs(d.unscaled).String())
}

// alignDecimals rescales a and b to a common scale and returns the two
// integers to compare. New big.Ints throughout: it never mutates a receiver.
func alignDecimals(a, b decimalVal) (*big.Int, *big.Int) {
	if a.scale == b.scale {
		return a.unscaled, b.unscaled
	}
	common := a.scale
	if b.scale > common {
		common = b.scale
	}
	return scaleTo(a.unscaled, common-a.scale), scaleTo(b.unscaled, common-b.scale)
}

// scaleTo returns x × 10^n (n ≥ 0) without mutating x.
func scaleTo(x *big.Int, n int) *big.Int {
	if n == 0 {
		return x
	}
	pow := new(big.Int).Exp(bigTen, big.NewInt(int64(n)), nil)
	return new(big.Int).Mul(x, pow)
}
