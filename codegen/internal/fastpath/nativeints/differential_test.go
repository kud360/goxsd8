package nativeints

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/native"
	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// seeds are the lexicals the differentials compare each decodeN, codec.Decode
// under native and codec.Decode under strict on: each element's bounds and
// each bound ±1, int64's among them, whiteSpace variants, "", signs, leading
// zeros, the zero-padded bounds and signed zeros native's vectors hold,
// magnitudes past every bound, decimal lexicals xs:integer's pattern rejects,
// and U+00A0, which whiteSpace does not normalise. TestDifferential holds them
// distinct.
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
	// zero-padded bounds and signed zeros
	"-09223372036854775808", "09223372036854775807", "04294967295", "+0", "-0", "00", "-00", "+0042",
	// whiteSpace, signs and leading zeros
	" 42 ", "\t42\n", "\r\n-7\t", "  +8  ", "4 ", "1 2", " ", "", "\u00a042",
	"+", "-", "+-1", "--1", "007", "-0010", "0000000000000000000000000000000127",
	// magnitudes past every bound
	"99999999999999999999999", "-99999999999999999999999", "+-99999999999999999999999",
	// decimal lexicals the pattern rejects
	"1.0", "1.", ".5", "-.0", "1e3", "0x10", "x",
}

// seedCount is len(seeds), the figure TestDifferential quotes.
const seedCount = 79

// typeRule is cvc-type (Structures §3.3.4.4), the rule codec.Decode charges a
// rejected lexical to, its cause the rule the lexical failed (clause 3.1.3).
const typeRule xsderr.Rule = "cvc-type"

// parseSchema parses this package's nativeints.xsd on b.
func parseSchema(t testing.TB, b value.Backend) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("nativeints.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(b))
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
	fmt.Fprintf(&b, `<%s xmlns="urn:nativeints">`, local)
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
	rule, _ := xsderr.RuleOf(err)
	return outcome{rule: rule}
}

// element is one top-level element of nativeints.xsd, its fast functions and
// its runtime path.
type element struct {
	local string
	// fast is decodeN's outcome for lexical.
	fast func(lexical string) outcome
	// runtime is codec.Decode[N]'s outcome on lexical's document under b: its
	// rejection's rule is the inner rule of its one violation's cvc-type
	// chain.
	runtime func(t testing.TB, schema *xsd.Schema, b value.Backend, lexical string) outcome
	// allocs is testing.AllocsPerRun of decodeN on lexical.
	allocs func(lexical string) float64
	// entry is DecodeN's outcome on lexical's document, undecided false
	// where it decides none.
	entry func(t testing.TB, lexical string) (o outcome, decided bool)
	// write is, for the value N's integerOf reads lexical as, held false
	// where it reads none, AppendN's bytes and error on it and codec.Append's
	// under native.
	write func(t testing.TB, schema *xsd.Schema, lexical string) (held bool, fast []byte, ferr error, runtime []byte, rerr error)
}

// elementOf is the element local, whose type is N, and whose fast function
// and entries are decode, entry and appendEntry.
func elementOf[N comparable](local string, decode, entry func([]byte) (N, error), appendEntry func([]byte, N) ([]byte, error)) element {
	name := xsd.QName{Space: "urn:nativeints", Local: local}
	return element{
		local: local,
		fast:  func(lexical string) outcome { return outcomeOf(decode([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, b value.Backend, lexical string) outcome {
			v, err := codec.Decode[N](schema, b, document(t, local, lexical))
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
		entry: func(t testing.TB, lexical string) (outcome, bool) {
			v, err := entry(document(t, local, lexical))
			if err != nil {
				if !errors.Is(err, errors.ErrUnsupported) || v != *new(N) {
					t.Errorf("%s %q: Decode = (%v, %v), want the zero value and an error wrapping errors.ErrUnsupported", local, lexical, v, err)
				}
				return outcome{}, false
			}
			return outcome{accepted: true, value: fmt.Sprint(v)}, true
		},
		write: func(t testing.TB, schema *xsd.Schema, lexical string) (bool, []byte, error, []byte, error) {
			v, held := integerOf[N](lexical)
			if !held {
				return false, nil, nil, nil, nil
			}
			fast, ferr := appendEntry(nil, v)
			runtime, rerr := codec.Append(nil, schema, native.New(), name, v)
			return true, fast, ferr, runtime, rerr
		},
	}
}

// elements are nativeints.xsd's top-level elements, in document order.
var elements = []element{
	elementOf("long", decodeLong, DecodeLong, AppendLong),
	elementOf("int", decodeInt, DecodeInt, AppendInt),
	elementOf("short", decodeShort, DecodeShort, AppendShort),
	elementOf("byte", decodeByte, DecodeByte, AppendByte),
	elementOf("unsignedLong", decodeUnsignedLong, DecodeUnsignedLong, AppendUnsignedLong),
	elementOf("unsignedInt", decodeUnsignedInt, DecodeUnsignedInt, AppendUnsignedInt),
	elementOf("unsignedShort", decodeUnsignedShort, DecodeUnsignedShort, AppendUnsignedShort),
	elementOf("unsignedByte", decodeUnsignedByte, DecodeUnsignedByte, AppendUnsignedByte),
	elementOf("percent", decodePercent, DecodePercent, AppendPercent),
	elementOf("tenth", decodeTenth, DecodeTenth, AppendTenth),
}

// TestDifferential holds each decodeN to codec.Decode[N] on native's backend
// over the seedCount seeds: both accept with one value, or both reject under
// one rule.
func TestDifferential(t *testing.T) {
	if len(seeds) != seedCount {
		t.Fatalf("%d seeds, want %d", len(seeds), seedCount)
	}
	if distinct := len(slices.Compact(slices.Sorted(slices.Values(seeds)))); distinct != seedCount {
		t.Fatalf("%d distinct seeds, want %d", distinct, seedCount)
	}
	schema := parseSchema(t, native.New())
	b := native.New()
	for _, el := range elements {
		for _, lexical := range seeds {
			f, r := el.fast(lexical), el.runtime(t, schema, b, lexical)
			if f != r || (!f.accepted && f.rule == "") {
				t.Errorf("%s %q: decode answers %+v, codec.Decode %+v", el.local, lexical, f, r)
			}
		}
	}
}

// beyondInt64 reports whether lexical is an xs:integer lexical whose value
// int64 does not hold.
func beyondInt64(lexical string) bool {
	n, ok := new(big.Int).SetString(strings.TrimPrefix(lexical, "+"), 10)
	return ok && !n.IsInt64()
}

// deviations is the count of (element, seed) pairs on which codec.Decode
// charges a different rule under native than under strict, each one an
// instance of the first deviation builtin/native's package doc states.
const deviations = 63

// TestDecodeAgreement holds codec.Decode[N] under native to codec.Decode[N]
// under strict on every seed and element: both accept with one value, or both
// reject, under one rule but where the lexical lies beyond int64, which
// native charges cvc-datatype-valid and strict a bound facet; deviations
// pairs do.
func TestDecodeAgreement(t *testing.T) {
	nb, sb := native.New(), strict.New()
	ns, ss := parseSchema(t, nb), parseSchema(t, sb)
	count := 0
	for _, el := range elements {
		for _, lexical := range seeds {
			n, s := el.runtime(t, ns, nb, lexical), el.runtime(t, ss, sb, lexical)
			if n.accepted != s.accepted || n.value != s.value {
				t.Errorf("%s %q: native decodes %+v, strict %+v", el.local, lexical, n, s)
				continue
			}
			if n.rule == s.rule {
				continue
			}
			count++
			bound := s.rule == "cvc-maxInclusive-valid" || s.rule == "cvc-minInclusive-valid"
			if n.rule != "cvc-datatype-valid" || !bound || !beyondInt64(strings.TrimSpace(lexical)) {
				t.Errorf("%s %q: native charges %s, strict %s, beyond the first deviation", el.local, lexical, n.rule, s.rule)
			}
		}
	}
	if count != deviations {
		t.Errorf("%d pairs charge different rules, want %d", count, deviations)
	}
}

// TestDecodeEntries holds each DecodeN to codec.Decode[N] on native's backend
// over each seed's document: every document DecodeN decides, codec.Decode
// decodes to the same value, and every one codec.Decode decodes, DecodeN
// decides.
func TestDecodeEntries(t *testing.T) {
	schema := parseSchema(t, native.New())
	b := native.New()
	for _, el := range elements {
		for _, lexical := range seeds {
			got, decided := el.entry(t, lexical)
			want := el.runtime(t, schema, b, lexical)
			if decided != want.accepted || (decided && got != want) {
				t.Errorf("%s %q: Decode gives %+v (decided %v), codec.Decode %+v", el.local, lexical, got, decided, want)
			}
		}
	}
}

// parseFunction is one function an Emitter wrote into the fast file, of
// target T, and the Mapping whose Emitter wrote it.
type parseFunction struct {
	target reflect.Type
	// governing is the builtin whose Mapping under native.New wrote parse.
	governing string
	// parse is the function's outcome for lexical.
	parse func(lexical string) outcome
}

// parseFunctionOf is the parseFunction parse, written by governing's Mapping.
func parseFunctionOf[T any](governing string, parse func([]byte) (T, error)) parseFunction {
	return parseFunction{
		target:    reflect.TypeFor[T](),
		governing: governing,
		parse:     func(lexical string) outcome { return outcomeOf(parse([]byte(lexical))) },
	}
}

// parseFunctions are the functions the Emitters of native.New's xs:long and
// xs:decimal Mappings wrote into the fast file, one per target.
var parseFunctions = []parseFunction{
	parseFunctionOf("long", parseLong), parseFunctionOf("long", parseInt), parseFunctionOf("long", parseShort), parseFunctionOf("long", parseByte),
	parseFunctionOf("decimal", parseUnsignedLong), parseFunctionOf("long", parseUnsignedInt), parseFunctionOf("long", parseUnsignedShort), parseFunctionOf("long", parseUnsignedByte),
}

// parseSeeds are the lexicals xs:integer's pattern blocks before a decodeN
// reaches its parse function, which only TestParseFunctions holds, and
// lexicals beyond int64 in each sign.
var parseSeeds = []string{"1.0", "1.5", ".5", "1.", "x", "1e3", "", "99999999999999999999", "-.0", "0.000", "+5", "-5.00", " 1", "+", ".", "-", "+-1", "1x", "99999999999999999999x"}

// governingOutcome is the outcome the governing path gives lexical for p:
// the Parse of native.New's Mapping of p.governing, then codec's conversion
// of its value's canonical form to p.target (strconv.ParseInt or ParseUint at
// its width), a fault of which is an error that is no rejection.
func governingOutcome(t testing.TB, p parseFunction, lexical string) outcome {
	m, ok := native.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: p.governing})
	if !ok {
		t.Fatalf("native maps no xs:%s", p.governing)
	}
	v, err := m.Parse(lexical, nil)
	if err != nil {
		return outcomeOf(v, err)
	}
	form, err := m.Canonical(v)
	if err != nil {
		t.Fatal(err)
	}
	if p.target.Kind() >= reflect.Uint {
		n, err := strconv.ParseUint(form, 10, p.target.Bits())
		return outcomeOf(n, err)
	}
	n, err := strconv.ParseInt(form, 10, p.target.Bits())
	return outcomeOf(n, err)
}

// checkParse fails unless p gives for lexical what governingOutcome gives:
// the same Rule where Parse rejects it, the same value where the conversion
// succeeds, and an error that is no rejection where it faults.
func checkParse(t testing.TB, p parseFunction, lexical string) {
	t.Helper()
	if got, want := p.parse(lexical), governingOutcome(t, p, lexical); got != want {
		t.Errorf("parse %v %q = %+v, xs:%s's Parse and codec's conversion give %+v", p.target, lexical, got, p.governing, want)
	}
}

// TestParseFunctions holds each parse function alone to its governing
// Mapping's Parse and codec's conversion over parseSeeds and seeds.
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
	schema := parseSchema(f, native.New())
	b := native.New()
	f.Fuzz(func(t *testing.T, lexical string) {
		for _, p := range parseFunctions {
			checkParse(t, p, lexical)
		}
		if _, err := codec.Decode[Long](schema, b, document(t, "long", lexical)); err != nil && codec.ViolationsOf(err) == nil {
			t.Skip("codec.Decode does not assess the document")
		}
		for _, el := range elements {
			if f, r := el.fast(lexical), el.runtime(t, schema, b, lexical); f != r || (!f.accepted && f.rule == "") {
				t.Errorf("%s %q: decode answers %+v, codec.Decode %+v", el.local, lexical, f, r)
			}
		}
	})
}

// fastAllocs is the testing.AllocsPerRun figure of a decodeN alone on each
// seed codec.Decode[N] accepts on native's backend.
const fastAllocs = 0

// TestFastAllocs pins each decodeN's allocations at fastAllocs on each seed
// codec.Decode[N] accepts.
func TestFastAllocs(t *testing.T) {
	schema := parseSchema(t, native.New())
	b := native.New()
	measured := 0
	for _, el := range elements {
		for _, lexical := range seeds {
			if !el.runtime(t, schema, b, lexical).accepted {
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

// integerOf returns the value of N that strconv's ParseUint, for an unsigned
// N, or ParseInt reads lexical as in base 10 at N's width, ok false where it
// reads none.
func integerOf[N any](lexical string) (N, bool) {
	var v N
	rv := reflect.ValueOf(&v).Elem()
	if rv.CanUint() {
		n, err := strconv.ParseUint(lexical, 10, rv.Type().Bits())
		if err != nil {
			return v, false
		}
		rv.SetUint(n)
		return v, true
	}
	n, err := strconv.ParseInt(lexical, 10, rv.Type().Bits())
	if err != nil {
		return v, false
	}
	rv.SetInt(n)
	return v, true
}

// The (element, seed) pairs TestAppend compares on: appendWritten values
// codec.Append writes and appendUnwritten ones it does not.
const appendWritten, appendUnwritten = 266, 56

// TestAppend holds each element's AppendN to codec.Append on native's backend
// over the value of each seed integerOf reads: AppendN writes exactly where
// codec.Append does, the same bytes, and otherwise an error wrapping
// errors.ErrUnsupported; appendWritten and appendUnwritten are the counts of
// each.
func TestAppend(t *testing.T) {
	schema := parseSchema(t, native.New())
	var written, unwritten int
	for _, el := range elements {
		for _, lexical := range seeds {
			held, fast, ferr, runtime, rerr := el.write(t, schema, lexical)
			switch {
			case !held:
			case rerr == nil && ferr == nil && bytes.Equal(fast, runtime):
				written++
			case rerr != nil && errors.Is(ferr, errors.ErrUnsupported):
				unwritten++
			default:
				t.Errorf("%s %q: AppendN gives (%q, %v), codec.Append (%q, %v)", el.local, lexical, fast, ferr, runtime, rerr)
			}
		}
	}
	if written != appendWritten || unwritten != appendUnwritten {
		t.Errorf("%d values written and %d unwritten, want %d and %d", written, unwritten, appendWritten, appendUnwritten)
	}
	t.Logf("%d elements: %d values written, %d unwritten, each as codec.Append", len(elements), written, unwritten)
}
