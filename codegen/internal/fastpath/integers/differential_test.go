package integers

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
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
// xs:integer's pattern rejects, the lexicals of the pattern guards and their
// neighbours, and U+00A0, which whiteSpace does not normalise.
// TestDifferential holds them distinct.
var seeds = []string{
	// xs:long, and interior's exclusive bounds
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
	// xs:unsignedByte, every unsigned type's least bound and inside's
	// exclusive bounds
	"-1", "0", "1", "254", "255", "256",
	// percent, tenth and belowHundred
	"99", "100", "101", "9", "10", "11",
	// P1 beyond the bounds above
	"42", "+0", "1.5", "x",
	// oneOrFive, oneOrTwo, narrowed and ten: each member, the values one
	// facet admits and an earlier or later one rejects, a member spelled with
	// a leading zero or a sign, and 8, which 010 is as an octal literal
	"2", "3", "5", "7", "8", "-3", "01", "010", "+010", "-03",
	// whiteSpace, signs and leading zeros
	" 42 ", "\t42\n", "\r\n-7\t", "  +8  ", "4 ", "1 2", " ", "", "\u00a042",
	"-0", "+", "-", "+-1", "--1", "007", "+050", "-00", "-0010", "0000000000000000000000000000000127",
	// threeDigits, capped and cappedFirst: a signed value of 3 digits and of
	// 4, a leading zero and a sign beside 3 digits, capped's bound and its
	// neighbours, the greatest and least counts of 3 and 4 digits, and a value
	// past xs:int's range that fails both totalDigits and maxInclusive
	"-123", "-1234", "+0123", "499", "500", "501", "999", "1000", "3000000000",
	// triple, endsTwo and dotted: a lexical of 3 digits in white space and
	// without, one of 3 digits past triple's maxInclusive and one of 4, which
	// fails its pattern and that bound, and a value each step of endsTwo's
	// matches, and ones only one step matches
	"123", " 123 ", "600", "5000", "12", "21", "22",
	// magnitudes past every bound
	"99999999999999999999999", "-99999999999999999999999",
	// decimal lexicals the pattern rejects
	"1.0", "1.", ".5", "-.0", "1e3", "0x10",
}

// seedCount is len(seeds), the figure TestDifferential quotes.
const seedCount = 102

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
	// valid is a lexical codec.Decode[N] decodes, the content of the
	// element's structuralRows and the value TestAppendAllocs writes.
	valid string
	// fast is decodeN's outcome for lexical.
	fast func(lexical string) outcome
	// runtime is codec.Decode[N]'s outcome on lexical's document: its
	// rejection's rule is the inner rule of its one violation's cvc-type
	// chain.
	runtime func(t testing.TB, schema *xsd.Schema, lexical string) outcome
	// allocs is testing.AllocsPerRun of decodeN on lexical.
	allocs func(lexical string) float64
	// xsiType is a QName an xsi:type attribute names the element's own type
	// by, under xsiTag's bindings, empty for an anonymous type.
	xsiType string
	// check is checkEntry of DecodeN on doc.
	check func(t testing.TB, schema *xsd.Schema, doc []byte) bool
	// outcome is codecOutcome of codec.Decode[N]'s error on doc.
	outcome func(schema *xsd.Schema, doc []byte) string
	// write is, for the value N's integerOf reads lexical as, held false
	// where it reads none or the fast file gives no AppendN, checkAppend of
	// AppendN on it and whether codec.Append writes it.
	write func(t testing.TB, schema *xsd.Schema, lexical string) (held, written, codecWrites bool)
	// appendAllocs is testing.AllocsPerRun of AppendN on the value N's
	// integerOf reads lexical as, into dst, and of codec.Append on it; nil
	// where the fast file gives no AppendN.
	appendAllocs func(schema *xsd.Schema, dst []byte, lexical string) (fast, runtime float64)
}

// elementOf is the element local, whose type is N, named xsiType, whose
// structuralRows hold valid, and whose fast function and entries are decode,
// entry and appendEntry, nil for an element the fast file gives no AppendN,
// whose write holds no value and whose appendAllocs is nil.
func elementOf[N comparable](local, xsiType, valid string, decode, entry func([]byte) (N, error), appendEntry func([]byte, N) ([]byte, error)) element {
	name := xsd.QName{Space: "urn:integers", Local: local}
	el := element{
		local:   local,
		valid:   valid,
		xsiType: xsiType,
		write: func(t testing.TB, schema *xsd.Schema, lexical string) (held, written, codecWrites bool) {
			t.Helper()
			v, held := integerOf[N](lexical)
			if !held || appendEntry == nil {
				return false, false, false
			}
			_, cerr := codec.Append(nil, schema, strict.New(), name, v)
			return true, checkAppend(t, schema, name, appendEntry, v), cerr == nil
		},
		appendAllocs: func(schema *xsd.Schema, dst []byte, lexical string) (fast, runtime float64) {
			v, _ := integerOf[N](lexical)
			backend := strict.New()
			fast = testing.AllocsPerRun(1000, func() { _, _ = appendEntry(dst, v) })
			runtime = testing.AllocsPerRun(1000, func() { _, _ = codec.Append(dst, schema, backend, name, v) })
			return fast, runtime
		},
		check: func(t testing.TB, schema *xsd.Schema, doc []byte) bool {
			t.Helper()
			return checkEntry(t, schema, local, entry, doc)
		},
		outcome: func(schema *xsd.Schema, doc []byte) string {
			_, err := codec.Decode[N](schema, strict.New(), doc)
			return codecOutcome(err)
		},
		fast: func(lexical string) outcome { return outcomeOf(decode([]byte(lexical))) },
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
	if appendEntry == nil {
		el.appendAllocs = nil
	}
	return el
}

// elements are integers.xsd's top-level elements, in document order.
var elements = []element{
	elementOf("long", "xs:long", "10", decodeLong, DecodeLong, AppendLong),
	elementOf("int", "xs:int", "10", decodeInt, DecodeInt, AppendInt),
	elementOf("short", "xs:short", "10", decodeShort, DecodeShort, AppendShort),
	elementOf("byte", "xs:byte", "10", decodeByte, DecodeByte, AppendByte),
	elementOf("unsignedLong", "xs:unsignedLong", "10", decodeUnsignedLong, DecodeUnsignedLong, AppendUnsignedLong),
	elementOf("unsignedInt", "xs:unsignedInt", "10", decodeUnsignedInt, DecodeUnsignedInt, AppendUnsignedInt),
	elementOf("unsignedShort", "xs:unsignedShort", "10", decodeUnsignedShort, DecodeUnsignedShort, AppendUnsignedShort),
	elementOf("unsignedByte", "xs:unsignedByte", "10", decodeUnsignedByte, DecodeUnsignedByte, AppendUnsignedByte),
	elementOf("percent", "i:percent", "10", decodePercent, DecodePercent, AppendPercent),
	elementOf("tenth", "", "10", decodeTenth, DecodeTenth, AppendTenth),
	elementOf("belowHundred", "", "10", decodeBelowHundred, DecodeBelowHundred, AppendBelowHundred),
	elementOf("inside", "", "10", decodeInside, DecodeInside, AppendInside),
	elementOf("interior", "", "10", decodeInterior, DecodeInterior, AppendInterior),
	elementOf("oneOrFive", "", "1", decodeOneOrFive, DecodeOneOrFive, AppendOneOrFive),
	elementOf("oneOrTwo", "", "2", decodeOneOrTwo, DecodeOneOrTwo, AppendOneOrTwo),
	elementOf("narrowed", "", "1", decodeNarrowed, DecodeNarrowed, AppendNarrowed),
	elementOf("ten", "i:ten", "10", decodeTen, DecodeTen, AppendTen),
	elementOf[ThreeDigits]("threeDigits", "", "10", decodeThreeDigits, DecodeThreeDigits, nil),
	elementOf[Capped]("capped", "", "10", decodeCapped, DecodeCapped, nil),
	elementOf[CappedFirst]("cappedFirst", "", "10", decodeCappedFirst, DecodeCappedFirst, nil),
	elementOf[Triple]("triple", "", "123", decodeTriple, DecodeTriple, nil),
	elementOf[EndsTwo]("endsTwo", "", "12", decodeEndsTwo, DecodeEndsTwo, nil),
	elementOf[Dotted]("dotted", "", "10", decodeDotted, DecodeDotted, nil),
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

// guardRow is one lexical of an element and the outcome both its decodeN and
// codec.Decode[N] give it: accepted, or rejected under rule.
type guardRow struct {
	local, lexical string
	rule           xsderr.Rule
}

// guardRows are the enumeration guards issue #4596's acceptance names, each
// the row a misreading of the enumeration stage fails: a member compared as
// a lexical rejects oneOrFive's 01; a base's enumeration read in place of
// the derived one admits narrowed's 3; the enumeration stage run after every
// bound charges oneOrFive's 7 to maxInclusive, and run before every bound
// charges oneOrTwo's 7 to enumeration; and ten's member 010 left unfolded
// rejects 10 and +010. Then the totalDigits guards issue #4597's acceptance
// names: a sign counted rejects threeDigits' -123 and +0123, and a leading
// zero counted rejects +0123; capped's 3000000000, past xs:int's range, is
// charged totalDigits, ahead of maxInclusive in {facets}, only by a chain
// that holds the conversion fault through its digits stage and counts the
// lexical; and cappedFirst's, maxInclusive, ahead of totalDigits. Then the
// pattern guards issue #4598's acceptance names: a pattern matched before
// whiteSpace collapse rejects triple's " 123 "; triple's 5000, which fails
// its pattern and its maxInclusive, ahead of the pattern in {facets}, is
// charged the pattern, the stage codec's runtime path runs before every value
// stage; only the nearest step's pattern tested admits endsTwo's 22, which
// its base's pattern 1.* rejects; and the author's pattern replacing
// xs:integer's admits dotted's 1.0, which [0-9.]+ matches.
var guardRows = []guardRow{
	{"oneOrFive", "01", ""},
	{"oneOrFive", "1", ""},
	{"narrowed", "3", "cvc-enumeration-valid"},
	{"narrowed", "2", ""},
	{"oneOrFive", "7", "cvc-enumeration-valid"},
	{"oneOrFive", "5", "cvc-maxInclusive-valid"},
	{"oneOrTwo", "7", "cvc-maxInclusive-valid"},
	{"oneOrTwo", "3", "cvc-enumeration-valid"},
	{"ten", "10", ""},
	{"ten", "+010", ""},
	{"ten", "8", "cvc-enumeration-valid"},
	{"threeDigits", "-123", ""},
	{"threeDigits", "+0123", ""},
	{"threeDigits", "-1234", "cvc-totalDigits-valid"},
	{"capped", "3000000000", "cvc-totalDigits-valid"},
	{"capped", "501", "cvc-maxInclusive-valid"},
	{"cappedFirst", "3000000000", "cvc-maxInclusive-valid"},
	{"triple", " 123 ", ""},
	{"triple", "5", "cvc-pattern-valid"},
	{"triple", "5000", "cvc-pattern-valid"},
	{"triple", "600", "cvc-maxInclusive-valid"},
	{"endsTwo", "12", ""},
	{"endsTwo", "22", "cvc-pattern-valid"},
	{"endsTwo", "21", "cvc-pattern-valid"},
	{"dotted", "10", ""},
	{"dotted", "1.0", "cvc-pattern-valid"},
}

// TestGuards holds each guardRow's element's decodeN and codec.Decode[N] to
// the row's outcome.
func TestGuards(t *testing.T) {
	schema := parseSchema(t)
	for _, row := range guardRows {
		i := slices.IndexFunc(elements, func(el element) bool { return el.local == row.local })
		want := outcome{accepted: row.rule == "", rule: row.rule}
		if want.accepted {
			want.value = strings.TrimLeft(strings.TrimSpace(row.lexical), "+0")
		}
		if got := elements[i].fast(row.lexical); got != want {
			t.Errorf("%s %q: decode answers %+v, want %+v", row.local, row.lexical, got, want)
		}
		if got := elements[i].runtime(t, schema, row.lexical); got != want {
			t.Errorf("%s %q: codec.Decode answers %+v, want %+v", row.local, row.lexical, got, want)
		}
	}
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

// xsiTag opens a start tag of the element local binding the prefix xsi to the
// XML Schema Instance namespace, xs to the XML Schema namespace and i to
// urn:integers.
func xsiTag(local string) string {
	return `<` + local + ` xmlns="urn:integers" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:i="urn:integers"`
}

// documentRow is one document TestDecode compares an element's DecodeN and
// codec.Decode on, and codec.Decode[N]'s outcome on it, as codecOutcome
// names it.
type documentRow struct {
	doc, codec string
}

// structuralRows are TestDecode's documents of el beyond each seed's: the
// valid ones (codec "") vary the document around el's valid content, and the
// invalid ones reach each structural outcome codec.Decode gives el: a wrong
// root, an element child, an undeclared attribute, xsi:nil, xsi:type, an
// ill-formed document and, where an xsi:type can name el's own type, the
// decline.
func structuralRows(el element) []documentRow {
	open, end := `<`+el.local+` xmlns="urn:integers">`, `</`+el.local+`>`
	x := xsiTag(el.local)
	v := el.valid
	rows := []documentRow{
		{x + ` xsi:schemaLocation="urn:integers integers.xsd">` + v + end, ""},
		{x + ` xsi:schemaLocation="a">` + v + end, ""},
		{x + ` xsi:noNamespaceSchemaLocation="integers.xsd">` + v + end, ""},
		{open + v[:1] + `<!-- x -->` + v[1:] + end, ""},
		{open + `<![CDATA[` + v + `]]>` + end, ""},
		{open + `<?pi?>` + v + end, ""},
		{`<?xml version="1.0"?><!-- c --><?pi x?> <p:` + el.local + ` xmlns:p="urn:integers">` + fmt.Sprintf("&#x%x;", v[0]) + v[1:] + `</p:` + el.local + `><!-- t --> `, ""},
		{`<?xml version="1.1"?>` + open + v + end, ""},
		{"\xef\xbb\xbf" + open + v + end, ""},
		{`<!DOCTYPE ` + el.local + ` [<!ENTITY t "` + v + `">]>` + open + `&t;` + end, ""},
		{`<!DOCTYPE ` + el.local + ` SYSTEM "x.dtd">` + open + v + end, ""},
		// GAP(xml): the Reader applies no attribute default (package
		// parser/xmltree's doc), so this document decodes, and the entry
		// decides it, where a validating read supplies foo and charges
		// cvc-type (#2073).
		{`<!DOCTYPE ` + el.local + ` [<!ATTLIST ` + el.local + ` foo CDATA "x">]>` + open + v + end, ""},
		{`<other xmlns="urn:integers">` + v + `</other>`, "cvc-assess-elt"},
		{`<` + el.local + `>` + v + end, "cvc-assess-elt"},
		{open + `<int/>` + v + end, "cvc-type"},
		{open + v + `<int/>` + end, "cvc-type"},
		{`<` + el.local + ` xmlns="urn:integers" schemaLocation="integers.xsd">` + v + end, "cvc-type"},
		{`<` + el.local + ` xmlns="urn:integers" foo="1">` + v + end, "cvc-type"},
		{`<` + el.local + ` xmlns="urn:integers" xml:lang="en">` + v + end, "cvc-type"},
		{x + ` xsi:foo="1">` + v + end, "cvc-type"},
		{x + ` xsi:nil="true"/>`, "cvc-elt"},
		{x + ` xsi:nil="false">` + v + end, "cvc-elt"},
		{x + ` xsi:type="xs:string">` + v + end, "cvc-elt"},
		{`<` + el.local + ` xmlns="urn:integers"/>`, "cvc-type"},
		{open + v, "xml-wf"},
		{open + v + end + `<c/>`, "xml-wf"},
		{open + `&undefined;` + end, "xml-wf"},
	}
	if el.xsiType != "" {
		rows = append(rows, documentRow{x + ` xsi:type="` + el.xsiType + `">` + v + end, "decline"})
	}
	return rows
}

// documentRows are one row per seed for el, its document, valid where el's
// decodeN accepts the seed and otherwise charged cvc-type, the rule
// codec.Decode charges a rejected lexical to, then structuralRows. The empty
// document, charged xml-wf, is the one row all elements share, and is el's
// only where last is true.
func documentRows(t testing.TB, el element, last bool) []documentRow {
	rows := make([]documentRow, 0, len(seeds)+30)
	for _, lexical := range seeds {
		row := documentRow{doc: string(document(t, el.local, lexical))}
		if !el.fast(lexical).accepted {
			row.codec = string(typeRule)
		}
		rows = append(rows, row)
	}
	rows = append(rows, structuralRows(el)...)
	if last {
		rows = append(rows, documentRow{"", "xml-wf"})
	}
	return rows
}

// validRows and invalidRows are the counts of the documentRows of every
// element its codec.Decode decodes and does not, the figures TestDecode
// quotes.
const validRows, invalidRows = 1149, 1829

// codecOutcome names err, codec.Decode's error: "" for none, "decline" for a
// *codec.DeclineError, the Rule of its first violation for a charged
// instance, the Rule of an *xsderr.Error for a source fault, and the text of
// any other error.
func codecOutcome(err error) string {
	var decline *codec.DeclineError
	var source *xsderr.Error
	switch violations := codec.ViolationsOf(err); {
	case err == nil:
		return ""
	case errors.As(err, &decline):
		return "decline"
	case len(violations) > 0:
		return string(violations[0].Rule)
	case errors.As(err, &source):
		return string(source.Rule)
	}
	return err.Error()
}

// checkEntry fails unless entry, the DecodeN of the element local, keeps on
// doc both arms of the entry contract package codegen's doc states under "The
// Emitter seam", and reports whether entry decided doc.
func checkEntry[N comparable](t testing.TB, schema *xsd.Schema, local string, entry func([]byte) (N, error), doc []byte) bool {
	t.Helper()
	got, err := entry(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || got != *new(N) {
			t.Errorf("%s %q: Decode = (%v, %v), want the zero value and an error wrapping errors.ErrUnsupported", local, doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[N](schema, strict.New(), doc)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%s %q: Decode decides %v, codec.Decode gives (%v, %v)", local, doc, got, want, cerr)
	}
	return true
}

// TestDecode holds each element's DecodeN to codec.Decode[N] on strict's
// backend over its documentRows, distinct documents: each valid row is
// decided, validRows of them in all, and each invalid one undecided,
// invalidRows of them in all, codec.Decode[N]'s outcome on each being the
// row's.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	var valid, invalid, decided, undecided int
	for i, el := range elements {
		rows := documentRows(t, el, i == len(elements)-1)
		docs := make([]string, len(rows))
		for i, row := range rows {
			docs[i] = row.doc
		}
		if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(rows) {
			t.Fatalf("%s: %d distinct documents among %d rows", el.local, distinct, len(rows))
		}
		for _, row := range rows {
			if got := el.outcome(schema, []byte(row.doc)); got != row.codec {
				t.Errorf("%s %q: codec.Decode's outcome is %q, the row says %q", el.local, row.doc, got, row.codec)
			}
			isDecided := el.check(t, schema, []byte(row.doc))
			switch {
			case row.codec == "" && isDecided:
				valid++
				decided++
			case row.codec == "":
				valid++
				t.Errorf("%s %q: Decode does not decide a document codec.Decode decodes", el.local, row.doc)
			case !isDecided:
				invalid++
				undecided++
			default:
				invalid++
			}
		}
	}
	if valid != validRows || invalid != invalidRows {
		t.Errorf("%d valid and %d invalid rows, want %d and %d", valid, invalid, validRows, invalidRows)
	}
	t.Logf("%d elements: %d valid rows, %d decided; %d invalid rows, %d undecided", len(elements), valid, decided, invalid, undecided)
}

// FuzzDecode runs each element's checkEntry on fuzzed documents from its
// documentRows'.
func FuzzDecode(f *testing.F) {
	for i, el := range elements {
		for _, row := range documentRows(f, el, i == len(elements)-1) {
			f.Add([]byte(row.doc))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, el := range elements {
			el.check(t, schema, doc)
		}
	})
}

// entryAllocs is the testing.AllocsPerRun figure of DecodeInt on
// allocsDocument, of DecodeInside on insideDocument and of DecodeCapped on
// cappedDocument.
const entryAllocs = 36

// allocsDocument is the document TestDecodeAllocs measures DecodeInt and
// codec.Decode[Int] on, insideDocument the one it measures DecodeInside,
// whose type's bounds are exclusive, and codec.Decode[Inside] on, and
// cappedDocument the one it measures DecodeCapped, whose type has a
// totalDigits facet, and codec.Decode[Capped] on.
const (
	allocsDocument = `<int xmlns="urn:integers">42</int>`
	insideDocument = `<inside xmlns="urn:integers">42</inside>`
	cappedDocument = `<capped xmlns="urn:integers">42</capped>`
)

// TestDecodeAllocs pins DecodeInt's allocations on allocsDocument,
// DecodeInside's on insideDocument and DecodeCapped's on cappedDocument at
// entryAllocs, each below codec.Decode's on the same document, the schema and
// backend built outside the measurement.
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	data, inside, capped := []byte(allocsDocument), []byte(insideDocument), []byte(cappedDocument)
	fast := testing.AllocsPerRun(1000, func() { _, _ = DecodeInt(data) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Int](schema, backend, data) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeInt: %v allocs/run, want %d, below codec.Decode[Int]'s %v", fast, entryAllocs, runtime)
	}
	t.Logf("%s: DecodeInt %v allocs/run, codec.Decode[Int] %v", allocsDocument, fast, runtime)
	fast = testing.AllocsPerRun(1000, func() { _, _ = DecodeInside(inside) })
	runtime = testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Inside](schema, backend, inside) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeInside: %v allocs/run, want %d, below codec.Decode[Inside]'s %v", fast, entryAllocs, runtime)
	}
	t.Logf("%s: DecodeInside %v allocs/run, codec.Decode[Inside] %v", insideDocument, fast, runtime)
	fast = testing.AllocsPerRun(1000, func() { _, _ = DecodeCapped(capped) })
	runtime = testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Capped](schema, backend, capped) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeCapped: %v allocs/run, want %d, below codec.Decode[Capped]'s %v", fast, entryAllocs, runtime)
	}
	t.Logf("%s: DecodeCapped %v allocs/run, codec.Decode[Capped] %v", cappedDocument, fast, runtime)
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

// prefix is what each dst checkAppend passes holds, with spare capacity
// after it.
const prefix = "PRE"

// checkAppend fails unless entry, the AppendN of the element name, keeps on v
// both arms of the entry contract package codegen's doc states under "The
// Emitter seam", a dst holding prefix passed, and reports whether entry wrote
// v.
func checkAppend[N any](t testing.TB, schema *xsd.Schema, name xsd.QName, entry func([]byte, N) ([]byte, error), v N) bool {
	t.Helper()
	dst := append(make([]byte, 0, 64), prefix...)
	got, err := entry(dst, v)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || string(got) != prefix {
			t.Errorf("%s %v: Append = (%q, %v), want dst unextended and an error wrapping errors.ErrUnsupported", name.Local, v, got, err)
		}
		return false
	}
	want, cerr := codec.Append(nil, schema, strict.New(), name, v)
	if cerr != nil || string(got) != prefix+string(want) {
		t.Errorf("%s %v: Append gives %q, a dst holding %q passed; codec.Append gives (%q, %v)", name.Local, v, got, prefix, want, cerr)
	}
	return true
}

// The (element, seed) pairs TestAppend compares on: appendWritten values
// codec.Append writes and appendUnwritten ones it does not.
const appendWritten, appendUnwritten = 566, 369

// TestAppend holds each element's AppendN to codec.Append on strict's
// backend over the value of each seed integerOf reads, the bounds of every
// element and each bound ±1 within its Go type among them: codec.Append
// writes it exactly where decodeN accepts the seed, AppendN writes it exactly
// where codec.Append does, and appendWritten and appendUnwritten are the
// counts of each.
func TestAppend(t *testing.T) {
	schema := parseSchema(t)
	var written, unwritten int
	for _, el := range elements {
		for _, lexical := range seeds {
			held, isWritten, codecWrites := el.write(t, schema, lexical)
			if !held {
				continue
			}
			if codecWrites != el.fast(lexical).accepted {
				t.Errorf("%s %q: codec.Append writes %v, decode accepts %v", el.local, lexical, codecWrites, el.fast(lexical).accepted)
			}
			switch {
			case codecWrites && isWritten:
				written++
			case codecWrites:
				t.Errorf("%s %q: AppendN does not write a value codec.Append writes", el.local, lexical)
			case !isWritten:
				unwritten++
			}
		}
	}
	if written != appendWritten || unwritten != appendUnwritten {
		t.Errorf("%d values written and %d unwritten, want %d and %d", written, unwritten, appendWritten, appendUnwritten)
	}
	t.Logf("%d elements: %d values written, %d unwritten, each as codec.Append", len(elements), written, unwritten)
}

// FuzzAppend runs each element's checkAppend on the value of each fuzzed
// lexical integerOf reads, from seeds.
func FuzzAppend(f *testing.F) {
	for _, lexical := range seeds {
		f.Add(lexical)
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, lexical string) {
		for _, el := range elements {
			el.write(t, schema, lexical)
		}
	})
}

// appendAllocs is the testing.AllocsPerRun figure of each AppendN on its
// element's valid value, into a dst of capacity 4096.
const appendAllocs = 0

// TestAppendAllocs pins the allocations of each element's AppendN, where the
// fast file gives it one, on its valid value, into a dst of capacity 4096, at
// appendAllocs, below codec.Append's on the same value and dst, the dst made
// and the schema and backend built outside the measurement.
func TestAppendAllocs(t *testing.T) {
	schema := parseSchema(t)
	dst := make([]byte, 0, 4096)
	for _, el := range elements {
		if el.appendAllocs == nil {
			continue
		}
		fast, runtime := el.appendAllocs(schema, dst, el.valid)
		if fast != appendAllocs || fast >= runtime {
			t.Errorf("%s: AppendN %v allocs/run, want %d, below codec.Append's %v", el.local, fast, appendAllocs, runtime)
		}
		t.Logf("%s %s: AppendN %v allocs/run, codec.Append %v", el.local, el.valid, fast, runtime)
	}
}
