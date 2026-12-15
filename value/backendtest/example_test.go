package backendtest_test

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/value/backendtest"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// oneType is a value.Backend that maps exactly one QName — enough to stand in
// for a real backend while demonstrating composition.
type oneType struct {
	typ     xsd.QName
	mapping value.Mapping
}

func (b oneType) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if typ == b.typ {
		return b.mapping, true
	}
	return value.Mapping{}, false
}

// ExampleRun composes a base backend with a custom one via value.Override and
// hands the result to backendtest.Run. Composition is the headline consumer
// story: back only the types you specialize, inherit the rest, and one Run
// verifies the whole composed backend.
//
// Run needs a *testing.T, so the runnable body below shows the round-trip Run
// checks for one vector; inside a test the call is simply:
//
//	backendtest.Run(t, backend)
func ExampleRun() {
	boolean := xsd.QName{Space: xsd.XMLSchemaNS, Local: "boolean"}
	str := xsd.QName{Space: xsd.XMLSchemaNS, Local: "string"}

	// base covers xs:string; a custom backend covers xs:boolean.
	base := oneType{typ: str, mapping: value.Mapping{
		Parse: func(lexical string, _ value.Context) (value.Value, error) { return lexical, nil },
	}}
	booleans := oneType{typ: boolean, mapping: value.Mapping{
		Parse: func(lexical string, _ value.Context) (value.Value, error) {
			switch lexical {
			case "true", "1":
				return true, nil
			case "false", "0":
				return false, nil
			}
			return nil, xsderr.New("cvc-datatype-valid", xsderr.Loc{}, "boolean: %q not in lexical space", lexical)
		},
		Canonical: func(v value.Value) (string, error) {
			if v.(bool) {
				return "true", nil
			}
			return "false", nil
		},
	}}

	// Override yields booleans' mapping for xs:boolean and base's for the rest.
	backend := value.Override(base, booleans)

	// In a test, one call — backendtest.Run(t, backend) — drives every vector;
	// here we show the lexical→value→canonical round-trip it verifies for one
	// boolean lexical. Run itself needs a *testing.T, which a runnable Example
	// cannot construct, so this reference just pins the call Run's godoc shows.
	_ = backendtest.Run
	m, _ := backend.Mapping(boolean)
	v, _ := m.Parse("1", nil)
	c, _ := m.Canonical(v)
	fmt.Printf("boolean %q -> %s\n", "1", c)
	// Output:
	// boolean "1" -> true
}

// ExampleRun_capabilities defines a caller's partial backend, exactPartial,
// which maps xs:decimal alone, and reads its value, exact, through the
// value.Ordered and value.DigitCounted interfaces from the composed backend
// value.Override(strict.New(), exactPartial()), which passes backendtest.Run:
// the output is what the caller's own Cmp, Eq, TotalDigits and FractionDigits answer, and
// builtin/strict's decimal value, not an exact, is Incomparable to one.
func ExampleRun_capabilities() {
	decimal := xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"}
	m, ok := value.Override(strict.New(), exactPartial()).Mapping(decimal)
	if !ok {
		fmt.Println("xs:decimal is not mapped")
		return
	}
	strictMapping, ok := strict.New().Mapping(decimal)
	if !ok {
		fmt.Println("builtin/strict does not map xs:decimal")
		return
	}
	orderings := map[value.Ordering]string{value.Less: "Less", value.Equal: "Equal", value.Greater: "Greater", value.Incomparable: "Incomparable"}
	parse := func(mapping value.Mapping, lexical string) value.Value {
		v, err := mapping.Parse(lexical, nil)
		if err != nil {
			fmt.Println(err)
		}
		return v
	}
	compare := func(lexical, otherName string, other value.Value) {
		o, ok := parse(m, lexical).(value.Ordered)
		if !ok {
			fmt.Printf("%s is not value.Ordered\n", lexical)
			return
		}
		fmt.Printf("%s cmp %s: %s, eq: %t\n", lexical, otherName, orderings[o.Cmp(other)], o.Eq(other))
	}

	compare("2.5", "10", parse(m, "10"))
	compare("10", "10.00", parse(m, "10.00"))
	compare("10", "2.5", parse(m, "2.5"))
	compare("10", "strict's 10", parse(strictMapping, "10"))
	for _, lexical := range []string{"0.050", "-120", "0"} {
		d, ok := parse(m, lexical).(value.DigitCounted)
		if !ok {
			fmt.Printf("%s is not value.DigitCounted\n", lexical)
			continue
		}
		fmt.Printf("%s totalDigits: %d, fractionDigits: %d\n", lexical, d.TotalDigits(), d.FractionDigits())
	}
	// Output:
	// 2.5 cmp 10: Less, eq: false
	// 10 cmp 10.00: Equal, eq: true
	// 10 cmp 2.5: Greater, eq: false
	// 10 cmp strict's 10: Incomparable, eq: false
	// 0.050 totalDigits: 2, fractionDigits: 2
	// -120 totalDigits: 3, fractionDigits: 0
	// 0 totalDigits: 1, fractionDigits: 0
}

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
