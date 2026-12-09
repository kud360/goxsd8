package native_test

import (
	"math"
	"math/big"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin"
	"github.com/kud360/goxsd8/builtin/native"
	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/value/backendtest"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// xs is the builtin named local.
func xs(local string) xsd.QName { return xsd.QName{Space: xsd.XMLSchemaNS, Local: local} }

// TestBackendtestCertification runs the conformance kit on native.New with no
// option: its xs:long and xs:unsignedInt vectors, the signed zeros and
// zero-padded bounds among them, run on the int64 mapping, and every other
// type's on strict's.
func TestBackendtestCertification(t *testing.T) {
	backendtest.Run(t, native.New())
}

// TestMappingOverStrict holds native.New's Mapping to strict.New's ok over
// every builtin.Types row but xs:long and xs:unsignedInt, which native maps
// and strict does not.
func TestMappingOverStrict(t *testing.T) {
	nb, sb := native.New(), strict.New()
	var differ []string
	for _, row := range builtin.Types {
		_, nok := nb.Mapping(xs(row.Name))
		_, sok := sb.Mapping(xs(row.Name))
		if nok != sok {
			differ = append(differ, row.Name)
		}
	}
	if !reflect.DeepEqual(differ, []string{"long", "unsignedInt"}) {
		t.Errorf("native and strict map differently %v, want [long unsignedInt]", differ)
	}
	for _, local := range []string{"long", "unsignedInt"} {
		if _, ok := nb.Mapping(xs(local)); !ok {
			t.Errorf("native maps no xs:%s", local)
		}
	}
}

// parsed is the value m's Parse maps lexical to, failing t on an error.
func parsed(t *testing.T, m value.Mapping, lexical string) value.Value {
	t.Helper()
	v, err := m.Parse(lexical, nil)
	if err != nil {
		t.Fatalf("Parse(%q): %v", lexical, err)
	}
	return v
}

// mapping is b's Mapping of the builtin local, failing t where b maps none.
func mapping(t *testing.T, b value.Backend, local string) value.Mapping {
	t.Helper()
	m, ok := b.Mapping(xs(local))
	if !ok {
		t.Fatalf("no mapping of xs:%s", local)
	}
	return m
}

// TestDigitParity holds the int64 value's TotalDigits and FractionDigits to
// strict's xs:decimal value's on 0, 1, -1 and int64's bounds, math.MinInt64
// among them, the one a sign-counting TotalDigits miscounts.
func TestDigitParity(t *testing.T) {
	long, decimal := mapping(t, native.New(), "long"), mapping(t, strict.New(), "decimal")
	for _, n := range []int64{0, 1, -1, math.MaxInt64, math.MinInt64} {
		lexical := strconv.FormatInt(n, 10)
		got := parsed(t, long, lexical).(value.DigitCounted)
		want := parsed(t, decimal, lexical).(value.DigitCounted)
		if got.TotalDigits() != want.TotalDigits() || got.FractionDigits() != want.FractionDigits() {
			t.Errorf("%s: native counts (%d, %d) digits, strict (%d, %d)", lexical, got.TotalDigits(), got.FractionDigits(), want.TotalDigits(), want.FractionDigits())
		}
	}
}

// TestForeignValue holds the int64 value's Cmp to Incomparable and Eq to
// false against strict's xs:decimal value of the same number, and the
// Mapping's Canonical to an *xsderr.Error on it.
func TestForeignValue(t *testing.T) {
	long := mapping(t, native.New(), "long")
	v := parsed(t, long, "5").(value.Ordered)
	foreign := parsed(t, mapping(t, strict.New(), "decimal"), "5")
	if got := v.Cmp(foreign); got != value.Incomparable {
		t.Errorf("Cmp(strict 5) = %v, want Incomparable", got)
	}
	if v.Eq(foreign) {
		t.Error("Eq(strict 5) = true, want false")
	}
	if _, err := long.Canonical(foreign); !isRule(err, "cvc-datatype-valid") {
		t.Errorf("Canonical(strict 5) = %v, want a cvc-datatype-valid *xsderr.Error", err)
	}
}

// isRule reports whether err is an *xsderr.Error of rule.
func isRule(err error, rule xsderr.Rule) bool {
	got, ok := xsderr.RuleOf(err)
	return ok && got == rule
}

// noSchema is the xsd.TypeResolver of builtin.Seed's graph, which names no
// base by reference, so it resolves nothing.
type noSchema struct{}

func (noSchema) Type(xsd.QName) (xsd.TypeDefinition, bool) { return nil, false }

// seeded is the builtin local of builtin.Seed(b).
func seeded(t *testing.T, b value.Backend, local string) *xsd.SimpleType {
	t.Helper()
	types, err := builtin.Seed(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range types {
		if st.Name() == xs(local) {
			return st
		}
	}
	t.Fatalf("Seed: no xs:%s", local)
	return nil
}

// TestBeyondInt64 pins the package doc's first deviation through
// value.ValidateLexical on each of the seven types the int64 mapping governs,
// at the lexical just beyond int64 in each sign.
func TestBeyondInt64(t *testing.T) {
	nb, sb := native.New(), strict.New()
	for _, local := range []string{"long", "int", "short", "byte", "unsignedInt", "unsignedShort", "unsignedByte"} {
		for _, row := range []struct {
			lexical string
			strict  xsderr.Rule
		}{
			{"9223372036854775808", "cvc-maxInclusive-valid"},
			{"-9223372036854775809", "cvc-minInclusive-valid"},
		} {
			_, nerr := value.ValidateLexical(nb, noSchema{}, seeded(t, nb, local), row.lexical, nil, nil)
			_, serr := value.ValidateLexical(sb, noSchema{}, seeded(t, sb, local), row.lexical, nil, nil)
			if !isRule(nerr, "cvc-datatype-valid") || !isRule(serr, row.strict) {
				t.Errorf("xs:%s %q: native charges %v, strict %v; want cvc-datatype-valid and %s", local, row.lexical, nerr, serr, row.strict)
			}
		}
	}
}

// TestIntegerBeyondInt64 pins the package doc's integer bullet: under
// native.New, value.ValidateLexical of xs:integer 9223372036854775808, valid
// (Datatypes §3.4.13; cvc-datatype-valid) and beyond int64, returns no
// datatype verdict, since a capacity-limited mapping must not charge it
// invalid (§5.4).
func TestIntegerBeyondInt64(t *testing.T) {
	nb := native.New()
	_, err := value.ValidateLexical(nb, noSchema{}, seeded(t, nb, "integer"), "9223372036854775808", nil, nil)
	if value.IsDatatypeVerdict(err) {
		t.Errorf("xs:integer %q: native charges %v, want no datatype verdict", "9223372036854775808", err)
	}
}

// TestEmitterTargets holds the int64 Mapping's Emitter to int8 through int64
// and uint8 through uint32, Emit and EmitAppend alike.
func TestEmitterTargets(t *testing.T) {
	em := mapping(t, native.New(), "unsignedInt").Emitter
	if em == nil {
		t.Fatal("the int64 Mapping carries no Emitter")
	}
	for _, row := range []struct {
		target reflect.Type
		ok     bool
	}{
		{reflect.TypeFor[int8](), true}, {reflect.TypeFor[int16](), true},
		{reflect.TypeFor[int32](), true}, {reflect.TypeFor[int64](), true},
		{reflect.TypeFor[uint8](), true}, {reflect.TypeFor[uint16](), true},
		{reflect.TypeFor[uint32](), true}, {reflect.TypeFor[uint64](), false},
		{reflect.TypeFor[int](), false}, {reflect.TypeFor[uint](), false},
		{reflect.TypeFor[string](), false}, {reflect.TypeFor[bool](), false},
		{reflect.TypeFor[big.Int](), false}, {nil, false},
	} {
		_, _, emits := em.Emit(row.target)
		_, _, appends := em.EmitAppend(row.target)
		if emits != row.ok || appends != row.ok {
			t.Errorf("%v: Emit ok %v, EmitAppend ok %v; want %v", row.target, emits, appends, row.ok)
		}
	}
}

// TestRejectionMessages pins the opening of each of Parse's two rejections,
// the lexical first: one outside xs:integer's lexical space, and one beyond
// int64. The fast file's functions format the same two constants.
func TestRejectionMessages(t *testing.T) {
	long := mapping(t, native.New(), "long")
	for _, row := range []struct{ lexical, opening string }{
		{"1.0", `"1.0" is not an optional sign followed by one or more digits 0 to 9, which cvc-datatype-valid clause 1`},
		{"-9223372036854775809", `"-9223372036854775809" denotes an integer outside int64's range, so outside its type's bounds, which cvc-datatype-valid clause 3`},
	} {
		_, err := long.Parse(row.lexical, nil)
		if !isRule(err, "cvc-datatype-valid") || !strings.HasPrefix(err.Error(), "?: [cvc-datatype-valid] "+row.opening) {
			t.Errorf("Parse(%q) = %v, want a cvc-datatype-valid error opening %q", row.lexical, err, row.opening)
		}
	}
}
