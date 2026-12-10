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
// ten's and justTen's members spelled with a leading zero or a sign,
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
	// ten and justTen: each member, spelled with a leading zero or a sign,
	// and 8, which 010 is as an octal literal
	"-3", "-03", "010", "+010", "+0010", "8",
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
const seedCount = 85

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
	// valid is a lexical codec.Decode[N] decodes, the content of the
	// element's structuralRows and the value TestAppendAllocs writes.
	valid string
	// fast is decodeN's outcome for lexical.
	fast func(lexical string) outcome
	// runtime is codec.Decode[N]'s outcome on lexical's document under b: its
	// rejection's rule is the inner rule of its one violation's cvc-type
	// chain.
	runtime func(t testing.TB, schema *xsd.Schema, b value.Backend, lexical string) outcome
	// allocs is testing.AllocsPerRun of decodeN on lexical.
	allocs func(lexical string) float64
	// xsiType is a QName an xsi:type attribute names the element's own type
	// by, under xsiTag's bindings, empty for an anonymous type.
	xsiType string
	// check is checkEntry of DecodeN on doc.
	check func(t testing.TB, schema *xsd.Schema, doc []byte) bool
	// outcome is codecOutcome of codec.Decode[N]'s error on doc under
	// native.
	outcome func(schema *xsd.Schema, doc []byte) string
	// write is, for the value N's integerOf reads lexical as, held false
	// where it reads none, checkAppend of AppendN on it and whether
	// codec.Append writes it under native.
	write func(t testing.TB, schema *xsd.Schema, lexical string) (held, written, codecWrites bool)
	// appendAllocs is testing.AllocsPerRun of AppendN on the value N's
	// integerOf reads lexical as, into dst, and of codec.Append on it under
	// native.
	appendAllocs func(schema *xsd.Schema, dst []byte, lexical string) (fast, runtime float64)
}

// elementOf is the element local, whose type is N, named xsiType, whose
// structuralRows hold valid, and whose fast function and entries are decode,
// entry and appendEntry.
func elementOf[N comparable](local, xsiType, valid string, decode, entry func([]byte) (N, error), appendEntry func([]byte, N) ([]byte, error)) element {
	name := xsd.QName{Space: "urn:nativeints", Local: local}
	return element{
		local:   local,
		valid:   valid,
		xsiType: xsiType,
		fast:    func(lexical string) outcome { return outcomeOf(decode([]byte(lexical))) },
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
		check: func(t testing.TB, schema *xsd.Schema, doc []byte) bool {
			t.Helper()
			return checkEntry(t, schema, local, entry, doc)
		},
		outcome: func(schema *xsd.Schema, doc []byte) string {
			_, err := codec.Decode[N](schema, native.New(), doc)
			return codecOutcome(err)
		},
		write: func(t testing.TB, schema *xsd.Schema, lexical string) (held, written, codecWrites bool) {
			t.Helper()
			v, held := integerOf[N](lexical)
			if !held {
				return false, false, false
			}
			_, cerr := codec.Append(nil, schema, native.New(), name, v)
			return true, checkAppend(t, schema, name, appendEntry, v), cerr == nil
		},
		appendAllocs: func(schema *xsd.Schema, dst []byte, lexical string) (fast, runtime float64) {
			v, _ := integerOf[N](lexical)
			backend := native.New()
			fast = testing.AllocsPerRun(1000, func() { _, _ = appendEntry(dst, v) })
			runtime = testing.AllocsPerRun(1000, func() { _, _ = codec.Append(dst, schema, backend, name, v) })
			return fast, runtime
		},
	}
}

// elements are nativeints.xsd's top-level elements, in document order.
var elements = []element{
	elementOf("long", "xs:long", "10", decodeLong, DecodeLong, AppendLong),
	elementOf("int", "xs:int", "10", decodeInt, DecodeInt, AppendInt),
	elementOf("short", "xs:short", "10", decodeShort, DecodeShort, AppendShort),
	elementOf("byte", "xs:byte", "10", decodeByte, DecodeByte, AppendByte),
	elementOf("unsignedLong", "xs:unsignedLong", "10", decodeUnsignedLong, DecodeUnsignedLong, AppendUnsignedLong),
	elementOf("unsignedInt", "xs:unsignedInt", "10", decodeUnsignedInt, DecodeUnsignedInt, AppendUnsignedInt),
	elementOf("unsignedShort", "xs:unsignedShort", "10", decodeUnsignedShort, DecodeUnsignedShort, AppendUnsignedShort),
	elementOf("unsignedByte", "xs:unsignedByte", "10", decodeUnsignedByte, DecodeUnsignedByte, AppendUnsignedByte),
	elementOf("percent", "n:percent", "10", decodePercent, DecodePercent, AppendPercent),
	elementOf("tenth", "", "10", decodeTenth, DecodeTenth, AppendTenth),
	elementOf("ten", "n:ten", "-3", decodeTen, DecodeTen, AppendTen),
	elementOf("justTen", "", "10", decodeJustTen, DecodeJustTen, AppendJustTen),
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
const deviations = 77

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

// xsiTag opens a start tag of the element local binding the prefix xsi to the
// XML Schema Instance namespace, xs to the XML Schema namespace and n to
// urn:nativeints.
func xsiTag(local string) string {
	return `<` + local + ` xmlns="urn:nativeints" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:n="urn:nativeints"`
}

// documentRow is one document TestDecode compares an element's DecodeN and
// codec.Decode on, and codec.Decode[N]'s outcome on it under native, as
// codecOutcome names it.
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
	open, end := `<`+el.local+` xmlns="urn:nativeints">`, `</`+el.local+`>`
	x := xsiTag(el.local)
	v := el.valid
	rows := []documentRow{
		{x + ` xsi:schemaLocation="urn:nativeints nativeints.xsd">` + v + end, ""},
		{x + ` xsi:schemaLocation="a">` + v + end, ""},
		{x + ` xsi:noNamespaceSchemaLocation="nativeints.xsd">` + v + end, ""},
		{open + v[:1] + `<!-- x -->` + v[1:] + end, ""},
		{open + `<![CDATA[` + v + `]]>` + end, ""},
		{open + `<?pi?>` + v + end, ""},
		{`<?xml version="1.0"?><!-- c --><?pi x?> <p:` + el.local + ` xmlns:p="urn:nativeints">` + fmt.Sprintf("&#x%x;", v[0]) + v[1:] + `</p:` + el.local + `><!-- t --> `, ""},
		{`<?xml version="1.1"?>` + open + v + end, ""},
		{"\xef\xbb\xbf" + open + v + end, ""},
		{`<!DOCTYPE ` + el.local + ` [<!ENTITY t "` + v + `">]>` + open + `&t;` + end, ""},
		{`<!DOCTYPE ` + el.local + ` SYSTEM "x.dtd">` + open + v + end, ""},
		// GAP(xml): the Reader applies no attribute default (package
		// parser/xmltree's doc), so this document decodes, and the entry
		// decides it, where a validating read supplies foo and charges
		// cvc-type (#2073).
		{`<!DOCTYPE ` + el.local + ` [<!ATTLIST ` + el.local + ` foo CDATA "x">]>` + open + v + end, ""},
		{`<other xmlns="urn:nativeints">` + v + `</other>`, "cvc-assess-elt"},
		{`<` + el.local + `>` + v + end, "cvc-assess-elt"},
		{open + `<int/>` + v + end, "cvc-type"},
		{open + v + `<int/>` + end, "cvc-type"},
		{`<` + el.local + ` xmlns="urn:nativeints" schemaLocation="nativeints.xsd">` + v + end, "cvc-type"},
		{`<` + el.local + ` xmlns="urn:nativeints" foo="1">` + v + end, "cvc-type"},
		{`<` + el.local + ` xmlns="urn:nativeints" xml:lang="en">` + v + end, "cvc-type"},
		{x + ` xsi:foo="1">` + v + end, "cvc-type"},
		{x + ` xsi:nil="true"/>`, "cvc-elt"},
		{x + ` xsi:nil="false">` + v + end, "cvc-elt"},
		{x + ` xsi:type="xs:string">` + v + end, "cvc-elt"},
		{`<` + el.local + ` xmlns="urn:nativeints"/>`, "cvc-type"},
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
// element its codec.Decode decodes under native and does not, the figures
// TestDecode quotes.
const validRows, invalidRows = 526, 829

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
// Emitter seam", against codec.Decode[N] under native, and reports whether
// entry decided doc.
func checkEntry[N comparable](t testing.TB, schema *xsd.Schema, local string, entry func([]byte) (N, error), doc []byte) bool {
	t.Helper()
	got, err := entry(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || got != *new(N) {
			t.Errorf("%s %q: Decode = (%v, %v), want the zero value and an error wrapping errors.ErrUnsupported", local, doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[N](schema, native.New(), doc)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%s %q: Decode decides %v, codec.Decode gives (%v, %v)", local, doc, got, want, cerr)
	}
	return true
}

// TestDecode holds each element's DecodeN to codec.Decode[N] on native's
// backend over its documentRows, distinct documents: each valid row is
// decided, validRows of them in all, and each invalid one undecided,
// invalidRows of them in all, codec.Decode[N]'s outcome on each being the
// row's.
func TestDecode(t *testing.T) {
	schema := parseSchema(t, native.New())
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
	schema := parseSchema(f, native.New())
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, el := range elements {
			el.check(t, schema, doc)
		}
	})
}

// entryAllocs is the testing.AllocsPerRun figure of DecodeInt on
// allocsDocument.
const entryAllocs = 36

// allocsDocument is the document TestDecodeAllocs measures DecodeInt and
// codec.Decode[Int] on.
const allocsDocument = `<int xmlns="urn:nativeints">42</int>`

// TestDecodeAllocs pins DecodeInt's allocations on allocsDocument at
// entryAllocs, below codec.Decode[Int]'s on it under native, the schema and
// backend built outside the measurement.
func TestDecodeAllocs(t *testing.T) {
	backend := native.New()
	schema := parseSchema(t, backend)
	data := []byte(allocsDocument)
	fast := testing.AllocsPerRun(1000, func() { _, _ = DecodeInt(data) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Int](schema, backend, data) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeInt: %v allocs/run, want %d, below codec.Decode[Int]'s %v", fast, entryAllocs, runtime)
	}
	t.Logf("%s: DecodeInt %v allocs/run, codec.Decode[Int] %v", allocsDocument, fast, runtime)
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

// prefix is what each dst checkAppend passes holds, with spare capacity
// after it.
const prefix = "PRE"

// checkAppend fails unless entry, the AppendN of the element name, keeps on v
// both arms of the entry contract package codegen's doc states under "The
// Emitter seam", against codec.Append under native, a dst holding prefix
// passed, and reports whether entry wrote v.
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
	want, cerr := codec.Append(nil, schema, native.New(), name, v)
	if cerr != nil || string(got) != prefix+string(want) {
		t.Errorf("%s %v: Append gives %q, a dst holding %q passed; codec.Append gives (%q, %v)", name.Local, v, got, prefix, want, cerr)
	}
	return true
}

// The (element, seed) pairs TestAppend compares on: appendWritten values
// codec.Append writes and appendUnwritten ones it does not.
const appendWritten, appendUnwritten = 316, 140

// TestAppend holds each element's AppendN to codec.Append on native's backend
// over the value of each seed integerOf reads, the bounds of every element
// and each bound ±1 within its Go type among them: codec.Append writes it
// exactly where decodeN accepts the seed, AppendN writes it exactly where
// codec.Append does, and appendWritten and appendUnwritten are the counts of
// each.
func TestAppend(t *testing.T) {
	schema := parseSchema(t, native.New())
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
	schema := parseSchema(f, native.New())
	f.Fuzz(func(t *testing.T, lexical string) {
		for _, el := range elements {
			el.write(t, schema, lexical)
		}
	})
}

// appendAllocs is the testing.AllocsPerRun figure of each AppendN on its
// element's valid value, into a dst of capacity 4096.
const appendAllocs = 0

// TestAppendAllocs pins the allocations of each element's AppendN on its
// valid value, into a dst of capacity 4096, at appendAllocs, below
// codec.Append's under native on the same value and dst, the dst made and the
// schema and backend built outside the measurement.
func TestAppendAllocs(t *testing.T) {
	schema := parseSchema(t, native.New())
	dst := make([]byte, 0, 4096)
	for _, el := range elements {
		fast, runtime := el.appendAllocs(schema, dst, el.valid)
		if fast != appendAllocs || fast >= runtime {
			t.Errorf("%s: AppendN %v allocs/run, want %d, below codec.Append's %v", el.local, fast, appendAllocs, runtime)
		}
		t.Logf("%s %s: AppendN %v allocs/run, codec.Append %v", el.local, el.valid, fast, runtime)
	}
}
