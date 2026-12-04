package integers

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// seeds are the lexicals the differential compares each decodeN and
// codec.Decode on: each element's bounds and each bound ±1, the warden's probe
// P1 lexicals ("42", "+0", "1.5", "x", "2147483648"), whiteSpace variants, "",
// signs, leading zeros, magnitudes past every bound, decimal lexicals
// xs:integer's pattern rejects, and U+00A0, which whiteSpace does not
// normalise. TestDifferential holds them distinct.
var seeds = []string{
	// xs:long
	"-9223372036854775809", "-9223372036854775808", "-9223372036854775807",
	"9223372036854775806", "9223372036854775807", "9223372036854775808",
	// xs:int
	"-2147483649", "-2147483648", "-2147483647", "2147483646", "2147483647", "2147483648",
	// xs:short
	"-32769", "-32768", "-32767", "32766", "32767", "32768",
	// xs:byte
	"-129", "-128", "-127", "126", "127", "128",
	// xs:unsignedLong
	"18446744073709551614", "18446744073709551615", "18446744073709551616",
	// xs:unsignedInt
	"4294967294", "4294967295", "4294967296",
	// xs:unsignedShort
	"65534", "65535", "65536",
	// xs:unsignedByte, and every unsigned type's least bound
	"-1", "0", "1", "254", "255", "256",
	// percent and tenth
	"99", "100", "101", "9", "10", "11",
	// P1 beyond the bounds above
	"42", "+0", "1.5", "x",
	// whiteSpace, signs and leading zeros
	" 42 ", "\t42\n", "\r\n-7\t", "  +8  ", "4 ", "1 2", " ", "", "\u00a042",
	"-0", "+", "-", "+-1", "--1", "007", "+050", "-00", "-0010", "0000000000000000000000000000000127",
	// magnitudes past every bound
	"99999999999999999999999", "-99999999999999999999999",
	// decimal lexicals the pattern rejects
	"1.0", "1.", ".5", "-.0", "1e3", "0x10",
}

// seedCount is len(seeds), the figure TestDifferential quotes.
const seedCount = 76

// typeRule is cvc-type (Structures §3.3.4.4), the rule codec.Decode charges a
// rejected lexical to, its cause the rule the lexical failed (clause 3.1.3).
const typeRule xsderr.Rule = "cvc-type"

// parseSchema parses this package's integers.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("integers.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// document is the one-element document holding lexical as the content of the
// element local, each character escaped so that the element's value is
// lexical itself.
func document(t testing.TB, local, lexical string) []byte {
	t.Helper()
	var b bytes.Buffer
	fmt.Fprintf(&b, `<%s xmlns="urn:integers">`, local)
	if err := xml.EscapeText(&b, []byte(lexical)); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(&b, `</%s>`, local)
	return b.Bytes()
}

// outcome is one path's answer for a lexical: accepted with its value, or
// rejected under rule, which is empty for an error that is no rejection.
type outcome struct {
	accepted bool
	value    string
	rule     xsderr.Rule
}

// outcomeOf is the outcome of a value v and error err: its rejection's rule
// is the *xsderr.Error's Rule.
func outcomeOf[T any](v T, err error) outcome {
	if err == nil {
		return outcome{accepted: true, value: fmt.Sprint(v)}
	}
	var xe *xsderr.Error
	if !errors.As(err, &xe) {
		return outcome{}
	}
	return outcome{rule: xe.Rule}
}

// element is one top-level element of integers.xsd, its fast function and its
// runtime path.
type element struct {
	local string
	// fast is decodeN's outcome for lexical.
	fast func(lexical string) outcome
	// runtime is codec.Decode[N]'s outcome on lexical's document: its
	// rejection's rule is the inner rule of its one violation's cvc-type
	// chain.
	runtime func(t testing.TB, schema *xsd.Schema, lexical string) outcome
	// allocs is testing.AllocsPerRun of decodeN on lexical.
	allocs func(lexical string) float64
}

// elementOf is the element local, whose type is N and fast function decode.
func elementOf[N any](local string, decode func([]byte) (N, error)) element {
	return element{
		local: local,
		fast:  func(lexical string) outcome { return outcomeOf(decode([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			v, err := codec.Decode[N](schema, strict.New(), document(t, local, lexical))
			if err == nil {
				return outcome{accepted: true, value: fmt.Sprint(*v)}
			}
			violations := codec.ViolationsOf(err)
			var inner *xsderr.Error
			if len(violations) != 1 || violations[0].Rule != typeRule || !errors.As(violations[0].Err, &inner) {
				return outcome{}
			}
			return outcome{rule: inner.Rule}
		},
		allocs: func(lexical string) float64 {
			b := []byte(lexical)
			return testing.AllocsPerRun(1000, func() { _, _ = decode(b) })
		},
	}
}

// elements are integers.xsd's top-level elements, in document order.
var elements = []element{
	elementOf("long", decodeLong),
	elementOf("int", decodeInt),
	elementOf("short", decodeShort),
	elementOf("byte", decodeByte),
	elementOf("unsignedLong", decodeUnsignedLong),
	elementOf("unsignedInt", decodeUnsignedInt),
	elementOf("unsignedShort", decodeUnsignedShort),
	elementOf("unsignedByte", decodeUnsignedByte),
	elementOf("percent", decodePercent),
	elementOf("tenth", decodeTenth),
}

// disagreements counts, for lexical on el, a value disagreement where one
// path accepts it and the other does not, or both do with different values,
// and a rule disagreement where both reject it under different rules or
// either returns an error that is no rejection.
func disagreements(t testing.TB, schema *xsd.Schema, el element, lexical string) (values, rules int) {
	f, r := el.fast(lexical), el.runtime(t, schema, lexical)
	switch {
	case f.accepted != r.accepted:
		t.Errorf("%s %q: decode answers %+v, codec.Decode %+v", el.local, lexical, f, r)
		return 1, 0
	case f.accepted && f.value != r.value:
		t.Errorf("%s %q: decode gives %v, codec.Decode %v", el.local, lexical, f.value, r.value)
		return 1, 0
	case !f.accepted && (f.rule == "" || f.rule != r.rule):
		t.Errorf("%s %q: decode rejects under %+v, codec.Decode under %+v", el.local, lexical, f, r)
		return 0, 1
	}
	return 0, 0
}

// TestDifferential holds each decodeN to codec.Decode[N] on strict's backend
// over the seedCount seeds: 0 value disagreements and 0 rule disagreements.
func TestDifferential(t *testing.T) {
	if len(seeds) != seedCount {
		t.Fatalf("%d seeds, want %d", len(seeds), seedCount)
	}
	if distinct := len(slices.Compact(slices.Sorted(slices.Values(seeds)))); distinct != seedCount {
		t.Fatalf("%d distinct seeds, want %d", distinct, seedCount)
	}
	schema := parseSchema(t)
	var values, rules int
	for _, el := range elements {
		for _, lexical := range seeds {
			v, r := disagreements(t, schema, el, lexical)
			values += v
			rules += r
		}
	}
	t.Logf("%d seeds on %d elements: %d value disagreements, %d rule disagreements", len(seeds), len(elements), values, rules)
}

// parseFunction is one function an Emitter wrote into the fast file, of
// target T.
type parseFunction struct {
	target reflect.Type
	// parse is the function's outcome for lexical.
	parse func(lexical string) outcome
}

// parseFunctionOf is the parseFunction parse.
func parseFunctionOf[T any](parse func([]byte) (T, error)) parseFunction {
	return parseFunction{
		target: reflect.TypeFor[T](),
		parse:  func(lexical string) outcome { return outcomeOf(parse([]byte(lexical))) },
	}
}

// parseFunctions are the functions strict's xs:decimal Emitter wrote into the
// fast file, one per target.
var parseFunctions = []parseFunction{
	parseFunctionOf(parseLong), parseFunctionOf(parseInt), parseFunctionOf(parseShort), parseFunctionOf(parseByte),
	parseFunctionOf(parseUnsignedLong), parseFunctionOf(parseUnsignedInt), parseFunctionOf(parseUnsignedShort), parseFunctionOf(parseUnsignedByte),
}

// parseSeeds are the decimal lexicals xs:integer's pattern blocks before a
// decodeN reaches its parse function, which only TestParseFunctions holds:
// those strict's xs:decimal Parse rejects, integral ones, fractional ones,
// and ones outside every target's range.
var parseSeeds = []string{"1.0", "1.5", ".5", "1.", "x", "1e3", "", "99999999999999999999", "-.0", "0.000", "+5", "-5.00", " 1", "+", "."}

// decimalOutcome is the outcome the governing path gives lexical for target:
// strict's xs:decimal Parse, then codec's conversion of its value's canonical
// form to target (codec/atomic.go: strconv.ParseInt or ParseUint at target's
// width), a fault of which is an error that is no rejection.
func decimalOutcome(t testing.TB, target reflect.Type, lexical string) outcome {
	m, ok := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"})
	if !ok {
		t.Fatal("strict maps no xs:decimal")
	}
	v, err := m.Parse(lexical, nil)
	if err != nil {
		return outcomeOf(v, err)
	}
	form, err := m.Canonical(v)
	if err != nil {
		t.Fatal(err)
	}
	if target.Kind() >= reflect.Uint {
		n, err := strconv.ParseUint(form, 10, target.Bits())
		return outcomeOf(n, err)
	}
	n, err := strconv.ParseInt(form, 10, target.Bits())
	return outcomeOf(n, err)
}

// checkParse fails unless p gives for lexical what decimalOutcome gives: the
// same Rule where Parse rejects it, the same value where the conversion
// succeeds, and an error that is no rejection where it faults.
func checkParse(t testing.TB, p parseFunction, lexical string) {
	t.Helper()
	if got, want := p.parse(lexical), decimalOutcome(t, p.target, lexical); got != want {
		t.Errorf("parse %v %q = %+v, xs:decimal Parse and codec's conversion give %+v", p.target, lexical, got, want)
	}
}

// TestParseFunctions holds each parse function alone to strict's xs:decimal
// Parse and codec's conversion over parseSeeds and seeds.
func TestParseFunctions(t *testing.T) {
	for _, p := range parseFunctions {
		for _, lexical := range slices.Concat(parseSeeds, seeds) {
			checkParse(t, p, lexical)
		}
	}
}

// FuzzDifferential runs TestDifferential's comparison and TestParseFunctions'
// on fuzzed lexicals from seeds and parseSeeds, skipping the comparison for
// one whose document codec.Decode does not assess (no XML character, or not
// UTF-8).
func FuzzDifferential(f *testing.F) {
	for _, lexical := range slices.Concat(seeds, parseSeeds) {
		f.Add(lexical)
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, lexical string) {
		for _, p := range parseFunctions {
			checkParse(t, p, lexical)
		}
		if _, err := codec.Decode[Long](schema, strict.New(), document(t, "long", lexical)); err != nil && codec.ViolationsOf(err) == nil {
			t.Skip("codec.Decode does not assess the document")
		}
		for _, el := range elements {
			disagreements(t, schema, el, lexical)
		}
	})
}

// fastAllocs is the testing.AllocsPerRun figure of a decodeN alone, not a
// document decode, on each seed codec.Decode[N] accepts on strict's backend.
const fastAllocs = 0

// TestFastAllocs pins each decodeN's allocations at fastAllocs on each seed
// codec.Decode[N] accepts.
func TestFastAllocs(t *testing.T) {
	schema := parseSchema(t)
	measured := 0
	for _, el := range elements {
		for _, lexical := range seeds {
			if !el.runtime(t, schema, lexical).accepted {
				continue
			}
			measured++
			if got := el.allocs(lexical); got != fastAllocs {
				t.Errorf("decode %s %q: %v allocs/run, want %d", el.local, lexical, got, fastAllocs)
			}
		}
	}
	if measured == 0 {
		t.Fatal("no seed decodes")
	}
	t.Logf("%d (element, seed) pairs decode: each %d allocs/run", measured, fastAllocs)
}
