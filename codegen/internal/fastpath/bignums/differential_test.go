package bignums

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// typeRule is cvc-type (Structures §3.3.4.4), the rule codec.Decode charges a
// rejected lexical to, its cause the rule the lexical failed (clause 3.1.3).
const typeRule xsderr.Rule = "cvc-type"

// parseSchema parses this package's bignums.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("bignums.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// document is the one-element document holding lexical as the content of the
// element local, each character escaped, #x9, #xA and #xD among them, so that
// the element's character content is lexical itself.
func document(t testing.TB, local, lexical string) []byte {
	t.Helper()
	var b bytes.Buffer
	fmt.Fprintf(&b, `<%s xmlns="urn:bignums">`, local)
	if err := xml.EscapeText(&b, []byte(lexical)); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(&b, `</%s>`, local)
	return b.Bytes()
}

// codecOutcome names err, codec.Decode's error: "" for none, "decline" for a
// *codec.DeclineError, the Rule of its first violation for a charged
// instance, followed by ": " and the Rule of that violation's cause where it
// is cvc-type and its cause an *xsderr.Error, the Rule of an *xsderr.Error for
// a source fault, and the text of any other error.
func codecOutcome(err error) string {
	var decline *codec.DeclineError
	var source *xsderr.Error
	switch violations := codec.ViolationsOf(err); {
	case err == nil:
		return ""
	case errors.As(err, &decline):
		return "decline"
	case len(violations) > 0:
		var inner *xsderr.Error
		if violations[0].Rule == typeRule && errors.As(violations[0].Err, &inner) {
			return string(typeRule) + ": " + string(inner.Rule)
		}
		return string(violations[0].Rule)
	case errors.As(err, &source):
		return string(source.Rule)
	}
	return err.Error()
}

// fastOutcome names err, a decodeN's error, as codecOutcome names
// codec.Decode's for the lexical's document: "" for none, cvc-type followed
// by ": " and the Rule of an *xsderr.Error, and the text of any other error.
func fastOutcome(err error) string {
	var xe *xsderr.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &xe):
		return string(typeRule) + ": " + string(xe.Rule)
	}
	return err.Error()
}

// element is one simple-type top-level element of bignums.xsd.
type element struct {
	local string
	// valid is a lexical codec.Decode[N] decodes, the content of the
	// element's structuralRows.
	valid string
	// check is checkEntry of DecodeN on doc.
	check func(t testing.TB, schema *xsd.Schema, doc []byte) bool
	// outcome is codecOutcome of codec.Decode[N]'s error on doc.
	outcome func(schema *xsd.Schema, doc []byte) string
	// decode is decodeN's value, nil where it returns an error, and
	// fastOutcome of its error on lexical.
	decode func(lexical string) (any, string)
	// decoded is codec.Decode[N]'s value on doc, nil where it returns none,
	// and codecOutcome of its error.
	decoded func(schema *xsd.Schema, doc []byte) (any, string)
}

// elementOf is the element local, whose type is N, whose decodeN and DecodeN
// are decode and entry, and whose structuralRows hold valid.
func elementOf[N any](local, valid string, decode, entry func([]byte) (N, error)) element {
	return element{
		local: local,
		valid: valid,
		check: func(t testing.TB, schema *xsd.Schema, doc []byte) bool {
			t.Helper()
			return checkEntry(t, schema, local, entry, doc)
		},
		outcome: func(schema *xsd.Schema, doc []byte) string {
			_, err := codec.Decode[N](schema, strict.New(), doc)
			return codecOutcome(err)
		},
		decode: func(lexical string) (any, string) {
			v, err := decode([]byte(lexical))
			if err != nil {
				return nil, fastOutcome(err)
			}
			return v, ""
		},
		decoded: func(schema *xsd.Schema, doc []byte) (any, string) {
			v, err := codec.Decode[N](schema, strict.New(), doc)
			if err != nil {
				return nil, codecOutcome(err)
			}
			return *v, ""
		},
	}
}

// elements are bignums.xsd's simple-type top-level elements, in document
// order.
var elements = []element{
	elementOf("integer", "1", decodeInteger, DecodeInteger),
	elementOf("huge", "1", decodeHuge, DecodeHuge),
	elementOf("small", "-10", decodeSmall, DecodeSmall),
	elementOf("positive", "1", decodePositive, DecodePositive),
	elementOf("hundred", "1", decodeHundred, DecodeHundred),
	elementOf("decimal", "1.5", decodeDecimal, DecodeDecimal),
	elementOf("upTo", "1.5", decodeUpTo, DecodeUpTo),
	elementOf("nonNegative", "1.5", decodeNonNegative, DecodeNonNegative),
	elementOf("below", "-1.5", decodeBelow, DecodeBelow),
	elementOf("half", "0.5", decodeHalf, DecodeHalf),
	elementOf("two", "2.5", decodeTwo, DecodeTwo),
	elementOf("underEleven", "1", decodeUnderEleven, DecodeUnderEleven),
	elementOf("pastHuge", "100000000000000000001", decodePastHuge, DecodePastHuge),
	elementOf("lessThan", "1.5", decodeLessThan, DecodeLessThan),
	elementOf("moreThan", "1.5", decodeMoreThan, DecodeMoreThan),
	elementOf("counted", "1", decodeCounted, DecodeCounted),
	elementOf("scaled", "1.5", decodeScaled, DecodeScaled),
	elementOf("digits", "1.5", decodeDigits, DecodeDigits),
	elementOf("twoDigits", "1.5", decodeTwoDigits, DecodeTwoDigits),
	elementOf("whole", "1", decodeWhole, DecodeWhole),
	elementOf("single", "1", decodeSingle, DecodeSingle),
	elementOf("maxFirst", "1", decodeMaxFirst, DecodeMaxFirst),
	elementOf("digitsFirst", "1", decodeDigitsFirst, DecodeDigitsFirst),
	elementOf("hundreds", "1", decodeHundreds, DecodeHundreds),
	elementOf("unsigned", "12", decodeUnsigned, DecodeUnsigned),
	elementOf("cents", "1.50", decodeCents, DecodeCents),
	elementOf("triple", "123", decodeTriple, DecodeTriple),
}

// elementNamed is the element of elements whose local name is local.
func elementNamed(t testing.TB, local string) element {
	t.Helper()
	i := slices.IndexFunc(elements, func(el element) bool { return el.local == local })
	if i < 0 {
		t.Fatalf("no element %s", local)
	}
	return elements[i]
}

// contentRow is one lexical TestDecode compares the element local's decodeN,
// DecodeN and codec.Decode on, the lexical as its document's content, and
// codec.Decode[N]'s outcome on that document, as codecOutcome names it.
type contentRow struct {
	local, lexical, codec string
}

// The outcomes contentRows hold for a rejected lexical.
const (
	datatypeValid  = "cvc-type: cvc-datatype-valid"
	patternValid   = "cvc-type: cvc-pattern-valid"
	minInclusive   = "cvc-type: cvc-minInclusive-valid"
	maxInclusive   = "cvc-type: cvc-maxInclusive-valid"
	minExclusive   = "cvc-type: cvc-minExclusive-valid"
	maxExclusive   = "cvc-type: cvc-maxExclusive-valid"
	enumerated     = "cvc-type: cvc-enumeration-valid"
	totalDigits    = "cvc-type: cvc-totalDigits-valid"
	fractionDigits = "cvc-type: cvc-fractionDigits-valid"
)

// undecidable are lexicals outside xs:decimal's lexical space, some of which
// math/big's Rat.SetString reads (an exponent, a fraction, a base prefix, a
// digit separator), which every decimal element's rows hold undecided.
var undecidable = []string{"", "+", ".", "-", "1e3", "1E3", "1/2", "0x10", "0b1", "1_0", "1..2", "--1", "+-1", "1.5.", "INF", "NaN"}

// contentRows are the seed table, the rows issue #4501's grounding set and
// its pre-flight added, then #4536's exclusive-bound rows. Integers past int64's
// range decide equal, which no sized Go integer holds; positive's "0", "-0" and
// "+000" stay undecided under xs:positiveInteger's builtin minInclusive 1; the zero
// lexicals of either type and the decimal lexicals of a leading or trailing point
// decide equal by reflect.DeepEqual, decimal's "0", "-0", "0.0" and "-.0" and
// nonNegative's "-0.0", "-.0" and "0" failing under an Emitter returning big.Rat{}
// for zero; each bounded decimal decides the lexicals of its bound's value in other
// precisions and leaves the least value past its bound undecided; each exclusive
// bound leaves its {value} undecided in every spelling, a sign, leading zeros and,
// for a decimal, trailing fractional zeros, and decides the values just inside it,
// for a decimal one with a fractional part, which a ±1 fold of the bound would leave
// undecided; pastHuge's "0" is charged its minExclusive and "-1"
// xs:nonNegativeInteger's minInclusive, which precedes it in {facets}; then
// #4596's enumeration rows: counted decides each member in other spellings, its
// member -0 as 0 and +000, and leaves the values next to a member undecided,
// and scaled, the Decimal scale guard, decides its member 1.50 as 1.5 and 1.50
// and -.25 and 100 in other precisions, and leaves undecided a value past a
// member in its last digit, which a member compared as a lexical or rounded
// would admit; then #4597's digits rows, each a guard its acceptance names:
// digits decides 0012.50, of 3 total digits and 1 fraction digit, which
// lexical digits counted reject, and whole and twoDigits leave it undecided,
// which a count of the coefficient's digits as written decides; hundreds
// decides -123 and +0123, which a sign or a leading zero counted rejects;
// single decides -0.000 and +000.0, which a sign or the lexical's digits
// counted rejects, and 0, a regression row a count of 0 for zero still
// passes; maxFirst's 12 is charged maxInclusive and digitsFirst's 12
// totalDigits, each the facet ahead in {facets}; then #4598's pattern rows:
// unsigned, a decimal of no value stage, decides 007 and " 12 ", its pattern
// matched after the collapse, and leaves undecided 1.5, a decimal only its
// pattern rejects; cents charges 100.5, past its maxInclusive, ahead of its
// pattern in {facets}, to the pattern, which codec's runtime path tests
// before every value stage; and triple, over big.Int, decides " 007 " and
// leaves undecided 1.0, which its own [0-9.]{3} matches and xs:integer's
// pattern does not, which a pattern replacing xs:integer's admits; and the
// lexicals of undecidable stay undecided under every decimal element, charged
// cvc-datatype-valid, and under unsigned and cents, charged their pattern, the stage
// ahead of the Emitter's function.
func contentRows() []contentRow {
	rows := []contentRow{
		{"integer", "99999999999999999999999", ""},
		{"integer", "-99999999999999999999999", ""},
		{"integer", "-0", ""},
		{"integer", "+000", ""},
		{"integer", "007", ""},
		{"integer", " \t42\n", ""},
		{"integer", "1.0", patternValid},
		{"integer", ".5", patternValid},
		{"integer", "x", patternValid},
		{"integer", "", patternValid},
		{"huge", "99999999999999999999", ""},
		{"huge", "-099999999999999999999", ""},
		{"huge", "100000000000000000000", maxInclusive},
		{"huge", "-100000000000000000000", minInclusive},
		{"small", "-10", ""},
		{"small", "-99999999999999999999999", ""},
		{"small", "-9", maxInclusive},
		{"small", "0", maxInclusive},
		{"positive", "1", ""},
		{"positive", "99999999999999999999999", ""},
		{"positive", "0", minInclusive},
		{"positive", "-0", minInclusive},
		{"positive", "+000", minInclusive},
		{"positive", "-1", minInclusive},
		{"hundred", "+0100", ""},
		{"hundred", "101", maxInclusive},
		{"hundred", "0", minInclusive},
		{"decimal", "0", ""},
		{"decimal", "-0", ""},
		{"decimal", "0.0", ""},
		{"decimal", "-.0", ""},
		{"decimal", "2.0", ""},
		{"decimal", ".5", ""},
		{"decimal", "5.", ""},
		{"decimal", "+.5", ""},
		{"decimal", "1.50", ""},
		{"decimal", "-01.50", ""},
		{"decimal", " 123456789012345678901234567890.0123456789 ", ""},
		{"upTo", "1.50", ""},
		{"upTo", "+01.5000", ""},
		{"upTo", "1.5", ""},
		{"upTo", "-99999999999999999999999.5", ""},
		{"upTo", "1.5000001", maxInclusive},
		{"upTo", "2", maxInclusive},
		{"nonNegative", "-0.0", ""},
		{"nonNegative", "-.0", ""},
		{"nonNegative", "0", ""},
		{"nonNegative", "-0.0000001", minInclusive},
		{"below", "-1.50", ""},
		{"below", "-01.5", ""},
		{"below", "-1.4", maxInclusive},
		{"below", "0", maxInclusive},
		{"half", ".5", ""},
		{"half", ".50", ""},
		{"half", "0.5000001", maxInclusive},
		{"two", "2.0", ""},
		{"two", "2.", ""},
		{"two", "1.99", minInclusive},
		{"two", "-3", minInclusive},
		{"underEleven", "10", ""},
		{"underEleven", "-99999999999999999999999", ""},
		{"underEleven", "11", maxExclusive},
		{"underEleven", "+11", maxExclusive},
		{"underEleven", "011", maxExclusive},
		{"underEleven", "12", maxExclusive},
		{"underEleven", "11.0", patternValid},
		{"pastHuge", "100000000000000000000", ""},
		{"pastHuge", "99999999999999999999", minExclusive},
		{"pastHuge", "+099999999999999999999", minExclusive},
		{"pastHuge", "0", minExclusive},
		{"pastHuge", "-1", minInclusive},
		{"lessThan", "10", ""},
		{"lessThan", "10.99", ""},
		{"lessThan", "10.999999999999999999999", ""},
		{"lessThan", "-11", ""},
		{"lessThan", "11", maxExclusive},
		{"lessThan", "11.0", maxExclusive},
		{"lessThan", "+11", maxExclusive},
		{"lessThan", "011.000", maxExclusive},
		{"lessThan", "11.000000000000000000001", maxExclusive},
		{"moreThan", "-1.4999999", ""},
		{"moreThan", "-1", ""},
		{"moreThan", "-1.5", minExclusive},
		{"moreThan", "-1.50", minExclusive},
		{"moreThan", "-01.5", minExclusive},
		{"moreThan", "-1.5000001", minExclusive},
		{"counted", "+01", ""},
		{"counted", "0", ""},
		{"counted", "+000", ""},
		{"counted", "-099999999999999999999999", ""},
		{"counted", "2", enumerated},
		{"counted", "-1", enumerated},
		{"counted", "-99999999999999999999998", enumerated},
		{"counted", "1.0", patternValid},
		{"scaled", "1.50", ""},
		{"scaled", "+01.5000", ""},
		{"scaled", "-0.25", ""},
		{"scaled", "-.250", ""},
		{"scaled", "100.0", ""},
		{"scaled", "1.5000001", enumerated},
		{"scaled", "1.49", enumerated},
		{"scaled", "0.25", enumerated},
		{"scaled", "10", enumerated},
		{"scaled", "1", enumerated},
		{"digits", "0012.50", ""},
		{"digits", "-12.5", ""},
		{"digits", "0012.55", totalDigits},
		{"digits", "123.4", totalDigits},
		{"digits", "1.25", fractionDigits},
		{"twoDigits", "0.12", ""},
		{"twoDigits", "0012.50", totalDigits},
		// GAP(datatypes): cvc-totalDigits-valid — 0.012 = 12/10^3 needs a
		// totalDigits of 3 or more (n ≤ t), so the rule rejects it at 2;
		// codec.Decode accepts it, counting the coefficient's digits alone, and
		// decodeTwoDigits, held equal to it, accepts it too. This row pins that
		// incomplete behaviour (#4615).
		{"twoDigits", "0.012", ""},
		{"whole", "12.000", ""},
		{"whole", "-7", ""},
		{"whole", "0012.50", fractionDigits},
		{"single", "-0.000", ""},
		{"single", "+000.0", ""},
		{"single", "0", ""},
		{"single", "10", totalDigits},
		{"single", "0.5", fractionDigits},
		{"maxFirst", "5.0", ""},
		{"maxFirst", "12", maxInclusive},
		{"digitsFirst", "7", maxInclusive},
		{"digitsFirst", "12", totalDigits},
		{"hundreds", "-123", ""},
		{"hundreds", "+0123", ""},
		{"hundreds", "1000", totalDigits},
		{"hundreds", "1.0", patternValid},
		{"unsigned", "007", ""},
		{"unsigned", " 12 ", ""},
		{"unsigned", "1.5", patternValid},
		{"unsigned", "1.0", patternValid},
		{"unsigned", "-1", patternValid},
		{"cents", "9.99", ""},
		{"cents", " 10.00 ", ""},
		{"cents", "10.01", maxInclusive},
		{"cents", "100.00", maxInclusive},
		{"cents", "100.5", patternValid},
		{"cents", "1.5", patternValid},
		{"cents", "11", patternValid},
		{"triple", "123", ""},
		{"triple", " 007 ", ""},
		{"triple", "5", patternValid},
		{"triple", "-12", patternValid},
		{"triple", "1000", patternValid},
		{"triple", "1.0", patternValid},
	}
	for _, local := range []string{"decimal", "upTo", "nonNegative", "below", "half", "two", "lessThan", "moreThan", "scaled", "digits", "twoDigits", "whole", "single", "maxFirst", "digitsFirst"} {
		for _, lexical := range undecidable {
			rows = append(rows, contentRow{local, lexical, datatypeValid})
		}
	}
	for _, local := range []string{"unsigned", "cents"} {
		for _, lexical := range undecidable {
			rows = append(rows, contentRow{local, lexical, patternValid})
		}
	}
	return rows
}

// xsiTag opens a start tag of the element local binding the prefix xsi to the
// XML Schema Instance namespace and xs to the XML Schema namespace.
func xsiTag(local string) string {
	return `<` + local + ` xmlns="urn:bignums" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema"`
}

// documentRow is one document TestDecode compares an element's DecodeN and
// codec.Decode on, and codec.Decode[N]'s outcome on it, as codecOutcome
// names it.
type documentRow struct {
	doc, codec string
}

// structuralRows are TestDecode's documents of el beyond its contentRows:
// the valid ones vary the document around el's valid content, splitting it
// across a comment, a CDATA section and character references, and the
// invalid ones reach the structural outcomes codec.Decode gives el: a wrong
// root, an element child, an undeclared attribute, xsi:nil, xsi:type naming
// another type, an empty document element and an ill-formed document.
func structuralRows(el element) []documentRow {
	open, end := `<`+el.local+` xmlns="urn:bignums">`, `</`+el.local+`>`
	x := xsiTag(el.local)
	return []documentRow{
		{x + ` xsi:schemaLocation="urn:bignums bignums.xsd">` + el.valid + end, ""},
		{open + `<!-- c -->` + el.valid + `<?pi?>` + end, ""},
		{open + `<![CDATA[` + el.valid + `]]>` + end, ""},
		{open + `&#x20;` + strings.ReplaceAll(el.valid, "1", "&#x31;") + `&#9;` + end, ""},
		{`<` + el.local + `X xmlns="urn:bignums">` + el.valid + `</` + el.local + `X>`, "cvc-assess-elt"},
		{`<` + el.local + `>` + el.valid + end, "cvc-assess-elt"},
		{open + el.valid + `<integer/>` + end, "cvc-type"},
		{`<` + el.local + ` xmlns="urn:bignums" foo="1">` + el.valid + end, "cvc-type"},
		{x + ` xsi:nil="true"/>`, "cvc-elt"},
		{x + ` xsi:type="xs:string">` + el.valid + end, "cvc-elt"},
		{open + el.valid, "xml-wf"},
	}
}

// checkEntry fails unless entry, the DecodeN of the element local, keeps on
// doc both arms of the entry contract package codegen's doc states under "The
// Emitter seam", a decided document's value compared with codec.Decode's by
// reflect.DeepEqual, which tells the zero big.Rat from the one
// Rat.SetString("0") gives, and reports whether entry decided doc.
func checkEntry[N any](t testing.TB, schema *xsd.Schema, local string, entry func([]byte) (N, error), doc []byte) bool {
	t.Helper()
	got, err := entry(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, *new(N)) {
			t.Errorf("%s %q: Decode = (%#v, %v), want the zero value and an error wrapping errors.ErrUnsupported", local, doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[N](schema, strict.New(), doc)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%s %q: Decode decides %#v, codec.Decode gives (%#v, %v)", local, doc, got, want, cerr)
	}
	return true
}

// complexOf is the element local, of order.xsd's shape, whose type is N: its
// entry, held to codec.Decode[N] by checkEntry.
func complexOf[N any](local string, entry func([]byte) (N, error)) element {
	return element{
		local: local,
		check: func(t testing.TB, schema *xsd.Schema, doc []byte) bool {
			t.Helper()
			return checkEntry(t, schema, local, entry, doc)
		},
		outcome: func(schema *xsd.Schema, doc []byte) string {
			_, err := codec.Decode[N](schema, strict.New(), doc)
			return codecOutcome(err)
		},
	}
}

// line, tally and measure are the elements line, tally and measure, of
// order.xsd's shape.
var line, tally, measure = complexOf("line", DecodeLine), complexOf("tally", DecodeTally), complexOf("measure", DecodeMeasure)

// measureOpen opens measure's document element in no prefix.
const measureOpen = `<measure xmlns="urn:bignums"`

// measureRows are measure's documents, whose qty child's xs:integer has a
// totalDigits facet and whose price attribute's xs:decimal a fractionDigits
// one: values within each, of a sign, leading zeros and trailing fractional
// zeros, decided; and a value past either, in its position, undecided.
var measureRows = []documentRow{
	{measureOpen + `><qty>99</qty></measure>`, ""},
	{measureOpen + ` price="0012.50"><qty>-07</qty><qty>+0</qty></measure>`, ""},
	{measureOpen + `><qty>100</qty></measure>`, totalDigits},
	{measureOpen + `><qty>1</qty><qty>-100</qty></measure>`, totalDigits},
	{measureOpen + ` price="1.125"><qty>1</qty></measure>`, "cvc-attribute"},
}

// tallyOpen opens tally's document element in no prefix.
const tallyOpen = `<tally xmlns="urn:bignums"`

// tallyRows are tally's documents, whose qty child's xs:integer and price
// attribute's xs:decimal each have an enumeration: each member, in other
// spellings, decided; and a value equal to no member, in either position,
// undecided.
var tallyRows = []documentRow{
	{tallyOpen + `><qty>1</qty></tally>`, ""},
	{tallyOpen + ` price="1.50"><qty>+02</qty><qty> 1 </qty></tally>`, ""},
	{tallyOpen + ` price="2.250"><qty>2</qty></tally>`, ""},
	{tallyOpen + `><qty>3</qty></tally>`, enumerated},
	{tallyOpen + `><qty>1</qty><qty>0</qty></tally>`, enumerated},
	{tallyOpen + ` price="1.25"><qty>1</qty></tally>`, "cvc-attribute"},
	{tallyOpen + ` price="2.2500001"><qty>1</qty></tally>`, "cvc-attribute"},
}

// lineOpen opens line's document element in no prefix.
const lineOpen = `<line xmlns="urn:bignums"`

// lineRows are line's documents: an xs:integer child's lexicals past int64,
// of a zero and of white space, and an xs:decimal attribute's of a zero and
// of a leading point, decided; and a child or attribute lexical codec
// rejects, an absent child and the structural outcomes, undecided.
var lineRows = []documentRow{
	{lineOpen + `><qty>1</qty></line>`, ""},
	{lineOpen + ` price="1.50"><qty>1</qty><qty>2</qty></line>`, ""},
	{lineOpen + ` price=" -.0 "><qty>99999999999999999999999</qty><qty> -0 </qty><qty>+000</qty></line>`, ""},
	{lineOpen + ` price="5."><qty>-99999999999999999999999</qty></line>`, ""},
	{lineOpen + "> <qty>1</qty>\n<qty>2</qty> </line>", ""},
	{lineOpen + ` price="1e3"><qty>1</qty></line>`, "cvc-attribute"},
	{lineOpen + ` price=""><qty>1</qty></line>`, "cvc-attribute"},
	{lineOpen + `><qty>1.0</qty></line>`, patternValid},
	{lineOpen + `><qty></qty></line>`, patternValid},
	{lineOpen + `/>`, "cvc-complex-content"},
	{lineOpen + ` foo="1"><qty>1</qty></line>`, "cvc-complex-type"},
	{lineOpen + `>t<qty>1</qty></line>`, "cvc-complex-type"},
	{lineOpen + `><integer>1</integer></line>`, "cvc-complex-content"},
	{xsiTag("line") + ` xsi:nil="true"/>`, "cvc-elt"},
	{lineOpen + `><qty>1</qty>`, "xml-wf"},
}

// elementRow is one document of an element's rows, and its outcome.
type elementRow struct {
	el element
	documentRow
}

// allRows are contentRows' documents, then each element's structuralRows,
// then lineRows, then tallyRows, then measureRows.
func allRows(t testing.TB) []elementRow {
	var rows []elementRow
	for _, row := range contentRows() {
		el := elementNamed(t, row.local)
		rows = append(rows, elementRow{el, documentRow{string(document(t, row.local, row.lexical)), row.codec}})
	}
	for _, el := range elements {
		for _, row := range structuralRows(el) {
			rows = append(rows, elementRow{el, row})
		}
	}
	for _, row := range lineRows {
		rows = append(rows, elementRow{line, row})
	}
	for _, row := range tallyRows {
		rows = append(rows, elementRow{tally, row})
	}
	for _, row := range measureRows {
		rows = append(rows, elementRow{measure, row})
	}
	return rows
}

// validRows and invalidRows are allRows' documents codec.Decode decodes and
// does not, the figures TestDecode quotes.
const validRows, invalidRows = 191, 551

// TestDecode holds each element's DecodeN, line's, tally's and measure's
// among them, to codec.Decode[N] on strict's backend over allRows, distinct
// documents: each valid row is decided, validRows of them in all, and each
// invalid one undecided, invalidRows of them in all, codec.Decode[N]'s
// outcome on each being the row's. It also holds each contentRow's decodeN
// to codec.Decode[N] on the row's document: a value reflect.DeepEqual to
// codec's where codec decodes it, and, where codec rejects it, an error of
// the rule codec's cvc-type violation is caused by.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	rows := allRows(t)
	docs := make([]string, len(rows))
	for i, row := range rows {
		docs[i] = row.doc
	}
	if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(rows) {
		t.Fatalf("%d distinct documents among %d rows", distinct, len(rows))
	}
	var valid, invalid, decided, undecided int
	for _, row := range rows {
		if got := row.el.outcome(schema, []byte(row.doc)); got != row.codec {
			t.Errorf("%s %q: codec.Decode's outcome is %q, the row says %q", row.el.local, row.doc, got, row.codec)
		}
		isDecided := row.el.check(t, schema, []byte(row.doc))
		switch {
		case row.codec == "" && isDecided:
			valid++
			decided++
		case row.codec == "":
			valid++
			t.Errorf("%s %q: Decode does not decide a document codec.Decode decodes", row.el.local, row.doc)
		case !isDecided:
			invalid++
			undecided++
		default:
			invalid++
		}
	}
	for _, row := range contentRows() {
		disagreements(t, schema, elementNamed(t, row.local), row.lexical)
	}
	if valid != validRows || invalid != invalidRows {
		t.Errorf("%d valid and %d invalid rows, want %d and %d", valid, invalid, validRows, invalidRows)
	}
	t.Logf("%d elements, line, tally and measure: %d valid rows, %d decided; %d invalid rows, %d undecided", len(elements), valid, decided, invalid, undecided)
}

// FuzzDecode runs each element's checkEntry, line's, tally's and measure's
// among them, on fuzzed documents from allRows'.
func FuzzDecode(f *testing.F) {
	for _, row := range allRows(f) {
		f.Add([]byte(row.doc))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, el := range append(slices.Clone(elements), line, tally, measure) {
			el.check(t, schema, doc)
		}
	})
}

// disagreements fails, and counts one, where el's decodeN and codec.Decode
// on lexical's document disagree: a value disagreement where one accepts it
// and the other does not or both do with values reflect.DeepEqual tells
// apart, and a rule disagreement where both reject it under different rules.
func disagreements(t testing.TB, schema *xsd.Schema, el element, lexical string) int {
	t.Helper()
	got, outcome := el.decode(lexical)
	want, wantOutcome := el.decoded(schema, document(t, el.local, lexical))
	if outcome != wantOutcome || !reflect.DeepEqual(got, want) {
		t.Errorf("%s %q: decode answers (%#v, %q), codec.Decode (%#v, %q)", el.local, lexical, got, outcome, want, wantOutcome)
		return 1
	}
	return 0
}

// seeds are the lexicals TestDifferential holds every element's decodeN to
// codec.Decode on: each element's bound and its neighbours, zero in every
// spelling, magnitudes past int64's range, decimal lexicals xs:integer's
// pattern rejects, white space, the digits guards and their neighbours, the
// pattern rows' lexicals and their neighbours, and undecidable.
var seeds = slices.Concat([]string{
	"-99999999999999999999", "99999999999999999999", "100000000000000000000", "-100000000000000000000",
	"9223372036854775807", "9223372036854775808", "-9223372036854775809",
	"-11", "-10", "-9", "-1", "1", "99", "100", "101", "10", "11", "12", "10.99", "11.0", "11.01",
	"1.4", "1.5", "1.50", "1.6", "-1.4", "-1.5", "-1.6", "0.4", "0.5", "0.6", "1.99", "2", "2.01",
	"0", "-0", "+0", "000", "0.0", "-0.0", ".0", "-.0", "+.00", "0.", "-0.",
	"5.", ".5", "+.5", "-.5", "007", "+050", "-0010",
	" 1 ", "\t-2\n", "1 2", "\u00a01",
	"0.0000000000000000000000000000001", "-12345678901234567890.123456789",
	"0012.50", "0012.55", "1.25", "123.4", "0.12", "-0.000", "+000.0",
	"-123", "+0123", "1000", "5.0", "7", "12.000",
	"123", "9.99", "10.00", "10.01", "100.00", "100.5", "-12",
	// GAP(datatypes): cvc-totalDigits-valid — each of these, and
	// 0.0000000000000000000000000000001 above, has more fraction digits than
	// its coefficient has digits, so the rule rejects 0.012 and 0.0012 at
	// twoDigits' totalDigits 2, 0.05 at maxFirst's and digitsFirst's 1, and
	// 0.0000000000000000000000000000001 at all three; codec.Decode accepts
	// each, counting the coefficient's digits alone, and decodeTwoDigits,
	// decodeMaxFirst and decodeDigitsFirst agreeing with it are this table's
	// pin of that incomplete behaviour (#4615).
	"0.012", "0.05", "0.0012",
}, undecidable)

// TestDifferential holds each element's decodeN to codec.Decode[N] on
// strict's backend over seeds: 0 disagreements.
func TestDifferential(t *testing.T) {
	schema := parseSchema(t)
	n := 0
	for _, el := range elements {
		for _, lexical := range seeds {
			n += disagreements(t, schema, el, lexical)
		}
	}
	t.Logf("%d seeds on %d elements: %d disagreements", len(seeds), len(elements), n)
}

// parseFunction is one function strict's xs:decimal Emitter wrote into the
// fast file, of target T: its value, nil where it returns an error, and its
// error.
type parseFunction struct {
	target reflect.Type
	parse  func(lexical string) (any, error)
}

// parseFunctionOf is the parseFunction parse.
func parseFunctionOf[T any](parse func([]byte) (T, error)) parseFunction {
	return parseFunction{
		target: reflect.TypeFor[T](),
		parse: func(lexical string) (any, error) {
			v, err := parse([]byte(lexical))
			if err != nil {
				return nil, err
			}
			return v, nil
		},
	}
}

// parseFunctions are the functions strict's xs:decimal Emitter wrote into the
// fast file, one per target: big.Int's and big.Rat's.
var parseFunctions = []parseFunction{parseFunctionOf(parseInteger), parseFunctionOf(parseDecimal)}

// leafOutcome is one function's answer for a lexical: the value it maps to,
// or, for a rejection, its rule and message, and, for an error that is no
// rejection, plain true.
type leafOutcome struct {
	value         any
	rule, message string
	plain         bool
}

// leafOutcomeOf is the leafOutcome of v and err.
func leafOutcomeOf(v any, err error) leafOutcome {
	var xe *xsderr.Error
	switch {
	case err == nil:
		return leafOutcome{value: v}
	case errors.As(err, &xe):
		return leafOutcome{rule: string(xe.Rule), message: err.Error()}
	}
	return leafOutcome{plain: true}
}

// decimalOutcome is the leafOutcome the governing path gives lexical for
// target: strict's xs:decimal Parse, then codec's conversion of its value's
// canonical form to target (codec/atomic.go: big.Rat's and big.Int's
// SetString, the latter in base 10), a fault of which is a plain error.
func decimalOutcome(t testing.TB, target reflect.Type, lexical string) leafOutcome {
	m, ok := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"})
	if !ok {
		t.Fatal("strict maps no xs:decimal")
	}
	v, err := m.Parse(lexical, nil)
	if err != nil {
		return leafOutcomeOf(nil, err)
	}
	form, err := m.Canonical(v)
	if err != nil {
		t.Fatal(err)
	}
	if target == reflect.TypeFor[big.Rat]() {
		r, ok := new(big.Rat).SetString(form)
		if !ok {
			return leafOutcome{plain: true}
		}
		return leafOutcome{value: *r}
	}
	i, ok := new(big.Int).SetString(form, 10)
	if !ok {
		return leafOutcome{plain: true}
	}
	return leafOutcome{value: *i}
}

// checkParse fails unless p gives for lexical what decimalOutcome gives: the
// same Rule and message where Parse rejects it, a value reflect.DeepEqual to
// codec's where the conversion succeeds, and a plain error where it faults.
func checkParse(t testing.TB, p parseFunction, lexical string) leafOutcome {
	t.Helper()
	got, want := leafOutcomeOf(p.parse(lexical)), decimalOutcome(t, p.target, lexical)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parse %v %q = %#v, xs:decimal Parse and codec's conversion give %#v", p.target, lexical, got, want)
	}
	return got
}

// parseSeeds are the lexicals TestLeafParity holds the parse functions to
// beyond seeds and contentRows': integral and fractional decimals, which
// big.Int's maps to its integer and rejects with a plain error, the empty
// integer part, and lexicals whiteSpace would have collapsed.
var parseSeeds = []string{"1.0", "1.5", "-1.000", "1.0000000000000000000001", ".0", "-.0", "+.00", "-0.0", "0.", " 1", "1 ", "\t"}

// TestLeafParity holds each parse function alone to strict's xs:decimal
// Parse and codec's conversion over parseSeeds, seeds and contentRows'
// lexicals.
func TestLeafParity(t *testing.T) {
	lexicals := slices.Concat(parseSeeds, seeds)
	for _, row := range contentRows() {
		lexicals = append(lexicals, row.lexical)
	}
	var accepted, rejected, plain int
	for _, p := range parseFunctions {
		for _, lexical := range lexicals {
			switch got := checkParse(t, p, lexical); {
			case got.plain:
				plain++
			case got.rule != "":
				rejected++
			default:
				accepted++
			}
		}
	}
	t.Logf("%d parse functions on %d lexicals: %d accepted, %d rejected, %d plain errors, each as Parse and codec's conversion", len(parseFunctions), len(lexicals), accepted, rejected, plain)
}

// FuzzDifferential runs TestLeafParity's comparison and TestDifferential's
// on fuzzed lexicals from parseSeeds and seeds, skipping the differential for
// one whose document codec.Decode does not assess (no XML character, or not
// UTF-8).
func FuzzDifferential(f *testing.F) {
	for _, lexical := range slices.Concat(parseSeeds, seeds) {
		f.Add(lexical)
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, lexical string) {
		for _, p := range parseFunctions {
			checkParse(t, p, lexical)
		}
		if _, err := codec.Decode[Decimal](schema, strict.New(), document(t, "decimal", lexical)); err != nil && codec.ViolationsOf(err) == nil {
			t.Skip("codec.Decode does not assess the document")
		}
		for _, el := range elements {
			disagreements(t, schema, el, lexical)
		}
	})
}

// entryAllocs is the testing.AllocsPerRun figure of DecodeDecimal on
// allocsDocument, of DecodeLessThan on lessThanDocument and of DecodeDigits
// on digitsDocument.
const entryAllocs = 44

// allocsDocument is the document TestDecodeAllocs measures DecodeDecimal and
// codec.Decode[Decimal] on, lessThanDocument the one it measures
// DecodeLessThan, whose type's bound is exclusive, and
// codec.Decode[LessThan] on, and digitsDocument the one it measures
// DecodeDigits, whose type has totalDigits and fractionDigits facets, and
// codec.Decode[Digits] on.
const (
	allocsDocument   = `<decimal xmlns="urn:bignums">-12.50</decimal>`
	lessThanDocument = `<lessThan xmlns="urn:bignums">-12.50</lessThan>`
	digitsDocument   = `<digits xmlns="urn:bignums">-12.50</digits>`
)

// TestDecodeAllocs pins DecodeDecimal's allocations on allocsDocument,
// DecodeLessThan's on lessThanDocument and DecodeDigits' on digitsDocument at
// entryAllocs, each below codec.Decode's on the same document, the schema and
// backend built outside the measurement.
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	data, lessThan, digits := []byte(allocsDocument), []byte(lessThanDocument), []byte(digitsDocument)
	fast := testing.AllocsPerRun(1000, func() { _, _ = DecodeDecimal(data) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Decimal](schema, backend, data) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeDecimal: %v allocs/run, want %d, below codec.Decode[Decimal]'s %v", fast, entryAllocs, runtime)
	}
	t.Logf("%s: DecodeDecimal %v allocs/run, codec.Decode[Decimal] %v", allocsDocument, fast, runtime)
	fast = testing.AllocsPerRun(1000, func() { _, _ = DecodeLessThan(lessThan) })
	runtime = testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[LessThan](schema, backend, lessThan) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeLessThan: %v allocs/run, want %d, below codec.Decode[LessThan]'s %v", fast, entryAllocs, runtime)
	}
	t.Logf("%s: DecodeLessThan %v allocs/run, codec.Decode[LessThan] %v", lessThanDocument, fast, runtime)
	fast = testing.AllocsPerRun(1000, func() { _, _ = DecodeDigits(digits) })
	runtime = testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Digits](schema, backend, digits) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeDigits: %v allocs/run, want %d, below codec.Decode[Digits]'s %v", fast, entryAllocs, runtime)
	}
	t.Logf("%s: DecodeDigits %v allocs/run, codec.Decode[Digits] %v", digitsDocument, fast, runtime)
}
