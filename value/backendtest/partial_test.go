package backendtest_test

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/value/backendtest"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// decimalLexical is xs:decimal's lexical space (Datatypes §3.3.3.1,
// decimal-lexical-representation): an optional sign, then digits with an
// optional fractional tail or a bare fractional tail, and no exponent.
var decimalLexical = regexp.MustCompile(`^[+-]?([0-9]+(\.[0-9]*)?|\.[0-9]+)$`)

// exact is a caller-owned xs:decimal value, an exact rational. It implements
// value.Ordered, and with it value.Eq, and value.DigitCounted: the
// capabilities the package doc's table makes Run require of an xs:decimal
// value.
type exact struct{ r *big.Rat }

// Cmp is decimal's total order (§3.3.3.2); a value that is not an exact is
// Incomparable (rf-ordered).
func (d exact) Cmp(other value.Value) value.Ordering {
	o, ok := other.(exact)
	if !ok {
		return value.Incomparable
	}
	switch d.r.Cmp(o.r) {
	case -1:
		return value.Less
	case 1:
		return value.Greater
	}
	return value.Equal
}

// Eq is decimal equality, the total order's Equal.
func (d exact) Eq(other value.Value) bool { return d.Cmp(other) == value.Equal }

// FractionDigits is the count of fractional digits the value needs
// (rf-fractionDigits): the least n with value × 10^n an integer.
func (d exact) FractionDigits() int {
	n := 0
	for x := new(big.Rat).Set(d.r); !x.IsInt(); n++ {
		x.Mul(x, big.NewRat(10, 1))
	}
	return n
}

// TotalDigits is the least t with value = i / 10^n, |i| < 10^t and n ≤ t
// (cvc-totalDigits-valid): the greater of i's digit count and n, and 1 for
// zero.
func (d exact) TotalDigits() int {
	n := d.FractionDigits()
	plain := new(big.Rat).Abs(d.r).FloatString(n)
	digits := strings.TrimLeft(strings.Replace(plain, ".", "", 1), "0")
	return max(len(digits), n, 1)
}

// exactPartial is a caller's partial backend: it maps xs:decimal alone, to
// exact, with the caller's own Parse and Canonical.
func exactPartial() oneType {
	return oneType{
		typ: xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"},
		mapping: value.Mapping{
			Parse: func(lexical string, _ value.Context) (value.Value, error) {
				if !decimalLexical.MatchString(lexical) {
					return nil, xsderr.New("cvc-datatype-valid", xsderr.Loc{}, "%q is not in the lexical space of xs:decimal", lexical)
				}
				r, ok := new(big.Rat).SetString(lexical)
				if !ok {
					return nil, xsderr.New("cvc-datatype-valid", xsderr.Loc{}, "%q is not a decimal this mapping reads", lexical)
				}
				return exact{r: r}, nil
			},
			Canonical: func(v value.Value) (string, error) {
				d, ok := v.(exact)
				if !ok {
					return "", fmt.Errorf("decimal canonical: value of type %T is not an exact", v)
				}
				return d.r.FloatString(d.FractionDigits()), nil
			},
		},
	}
}

// TestRunCallerOwnedPartial certifies a backend whose xs:decimal mapping this
// package's caller owns, composed over builtin/strict for every other type:
// the first of the two partial-backend shapes backendtest.Absent's doc states.
// Run fails it if the caller's Parse accepts a lexical the decimal vectors
// hold invalid, or if exact drops a capability a decimal facet requires.
func TestRunCallerOwnedPartial(t *testing.T) {
	backendtest.Run(t, value.Override(strict.New(), exactPartial()))
}

// TestExactCanonicalForeignValue holds exactPartial's Canonical to an error,
// not a panic, on a value its Parse did not produce.
func TestExactCanonicalForeignValue(t *testing.T) {
	if c, err := exactPartial().mapping.Canonical("10"); err == nil {
		t.Errorf("Canonical(%q) = %q, nil; want an error for a value that is not an exact", "10", c)
	}
}
