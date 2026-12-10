package lists

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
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

// parseSchema parses this package's lists.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("lists.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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
	fmt.Fprintf(&b, `<%s xmlns="urn:lists">`, local)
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

// fastOutcome names err, a decodeN's or an item function's error, as
// codecOutcome names codec.Decode's for the lexical's document: "" for none,
// cvc-type followed by ": " and the Rule of an *xsderr.Error, and the text of
// any other error.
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

// element is one top-level element of lists.xsd given a fast function.
type element struct {
	local string
	// check is checkEntry of DecodeN on doc.
	check func(t testing.TB, schema *xsd.Schema, doc []byte) bool
	// outcome is codecOutcome of codec.Decode[N]'s error on doc.
	outcome func(schema *xsd.Schema, doc []byte) string
	// decode is decodeN's value, formatted, and fastOutcome of its error on
	// lexical.
	decode func(lexical string) (string, string)
	// decoded is codec.Decode[N]'s value on doc, formatted, "" where it
	// returns none.
	decoded func(schema *xsd.Schema, doc []byte) string
	// valid is a lexical codec.Decode[N] decodes, the content of the
	// element's structuralRows.
	valid string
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
		decode: func(lexical string) (string, string) {
			v, err := decode([]byte(lexical))
			if err != nil {
				return "", fastOutcome(err)
			}
			return fmt.Sprintf("%#v", v), ""
		},
		decoded: func(schema *xsd.Schema, doc []byte) string {
			v, err := codec.Decode[N](schema, strict.New(), doc)
			if err != nil {
				return ""
			}
			return fmt.Sprintf("%#v", *v)
		},
	}
}

// elements are lists.xsd's top-level elements, each given a fast function, in
// document order.
var elements = []element{
	elementOf("bools", "true", decodeBools, DecodeBools),
	elementOf("ints", "1", decodeInts, DecodeInts),
	elementOf("strings", "a", decodeStrings, DecodeStrings),
	elementOf("five", "1 2 3 4 5", decodeFive, DecodeFive),
	elementOf("atLeast", "1 2", decodeAtLeast, DecodeAtLeast),
	elementOf("atMost", "a", decodeAtMost, DecodeAtMost),
	elementOf("percents", "1", decodePercents, DecodePercents),
	elementOf("smalls", "1", decodeSmalls, DecodeSmalls),
	elementOf("collapsed", "1", decodeCollapsed, DecodeCollapsed),
	elementOf("integers", "1", decodeIntegers, DecodeIntegers),
	elementOf("decimals", "1.5", decodeDecimals, DecodeDecimals),
	elementOf("pat", "1", decodePat, DecodePat),
	elementOf("steps", "1", decodeSteps, DecodeSteps),
	elementOf("either", "3", decodeEither, DecodeEither),
	elementOf("letters", "a", decodeLetters, DecodeLetters),
	elementOf("marks", "1", decodeMarks, DecodeMarks),
	elementOf("enum", "1 2", decodeEnum, DecodeEnum),
	elementOf("three", "1 2 3", decodeThree, DecodeThree),
	elementOf("choices", "3 4 5", decodeChoices, DecodeChoices),
	elementOf("words", "a b", decodeWords, DecodeWords),
	elementOf("amounts", "0 1.5", decodeAmounts, DecodeAmounts),
	elementOf("bigs", "0", decodeBigs, DecodeBigs),
	elementOf("flags", "true false", decodeFlags, DecodeFlags),
	elementOf("blank", "", decodeBlank, DecodeBlank),
	elementOf("enumLength", "1 2", decodeEnumLength, DecodeEnumLength),
	elementOf("lengthEnum", "1 2", decodeLengthEnum, DecodeLengthEnum),
	elementOf("baseLength", "1 2", decodeBaseLength, DecodeBaseLength),
	elementOf("baseEnum", "1 2", decodeBaseEnum, DecodeBaseEnum),
	elementOf("patEnum", "1 2", decodePatEnum, DecodePatEnum),
	elementOf("picks", "1 5", decodePicks, DecodePicks),
	elementOf("cents", "1.25", decodeCents, DecodeCents),
	elementOf("triples", "123", decodeTriples, DecodeTriples),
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

// contentRow is one lexical TestDecodeLists compares the element local's
// decodeN, DecodeN and codec.Decode on, the lexical as its document's
// content, and codec.Decode[N]'s outcome on that document, as codecOutcome
// names it.
type contentRow struct {
	local, lexical, codec string
}

// contentRows are the seed table: per element, lists of zero, one and
// several items, runs of XML S leading, trailing and between items, and the
// lexicals whose items or item count codec.Decode rejects, each row's codec
// outcome its first rule. The guard rows are these:
//   - " 1 \t2\n 3 ", "1\r2" and "true \t\n\r  false" separate items by a run
//     of S or by #x9, #xA or #xD alone, which a split at #x20 alone misses;
//   - "a\u00a0b c\u0085d", "x\u2028y" and "a\u3000b" hold within one
//     xs:string item characters unicode.IsSpace reports, which are no XML S;
//   - "12345" under five, "10" under atLeast and "abcdef" under atMost each
//     hold a number of characters the length facet admits and a number of
//     items it does not, or the reverse, and "1 2 3 4 5" under five the
//     reverse of "12345";
//   - "" and "   " under bools, ints and strings are the list of no item,
//     which codec.Decode gives as an empty slice that is not nil;
//   - under integers and decimals, items past int64's range and the zero
//     and leading- or trailing-point lexicals decode reflect.DeepEqual to
//     codec's big.Int and big.Rat items;
//   - "1\t 2" and " 1  2\n" under pat match \d( \d)* only once collapsed;
//   - "12 3" under pat holds "2 3", which matches \d( \d)* unanchored;
//   - "9999999999" and "1 2147483648" under pat fail both the pattern and an
//     item's maxInclusive, which codec charges to the pattern;
//   - "2 3" under steps matches digits' pattern and not the restriction's,
//     which a match of either step's alone accepts;
//   - "1 2" under either matches one of its step's two values and not the
//     other, which a match of both rejects;
//   - "50 101" under marks matches its pattern and holds an item failing its
//     maxInclusive, and "-0" the reverse;
//   - "1" under three fails both its base's minLength 2, ahead in {facets},
//     and its own length 3, which a fixed length, minLength, maxLength order
//     charges instead;
//   - "+1 02" under enum, "-0.0 1.50" under amounts and
//     "+099999999999999999999 -01" under bigs each equal a member in value and
//     not in lexical, which a comparison of the collapsed lexical with the
//     member's rejects;
//   - "2 1" under enum holds its member's items in another order, which an
//     order-free comparison accepts;
//   - "1 2 2" and "1" under enum hold its member's items and one more, or
//     one fewer, which a prefix or set comparison accepts;
//   - "3 4 5" under choices equals its second member, which a comparison with
//     the first alone rejects;
//   - "1 -1" under bigs and "0 1.25" under amounts hold items of a member's
//     signs and other values, which a comparison of big.Int or big.Rat items
//     by sign accepts;
//   - "a B" under words differs from its member "a b" in one codepoint alone,
//     which a comparison folding case accepts;
//   - "c\u00a0d" under words equals its member of one item holding U+00A0,
//     and "c d" does not, which a member split at unicode.IsSpace reverses;
//   - "1" under enumLength and lengthEnum, and "1 2 3" under baseLength and
//     baseEnum, fail both an enumeration and a length facet, which codec
//     charges to the one ahead in {facets};
//   - "1 x" under enum fails an item's pattern and the enumeration, which
//     codec charges to the item, and "12" under patEnum fails the list's
//     pattern and the enumeration, which codec charges to the pattern;
//   - under picks, whose xs:byte item has an enumeration, "+01 5 -05" equals
//     its members 1, 05 and -5 in value and not in lexical, which a
//     comparison of the item's lexical with a member's rejects, "1 2" holds an
//     item equal to no member, and "1 128" an item failing both xs:byte's
//     maxInclusive and the enumeration, which codec charges to the bound,
//     ahead in {facets};
//   - under cents, whose xs:decimal item has a fractionDigits facet and whose
//     list a maxLength, "0012.500 -1.20" holds the item 0012.500, whose
//     lexical has more fractional digits than the facet's {value} and whose
//     value does not, which a count of the lexical's digits rejects, and
//     "1.234 5 6" an item failing the item's fractionDigits and more items
//     than the maxLength admits, which codec charges to the item, mapped
//     before the list's facets are tested;
//   - under triples, whose xs:int item has the pattern [0-9.]{3}, " 123\t007 "
//     holds two items it matches, "123 5" an item it does not, which an item
//     stage missing the item's pattern accepts, and "123 1.0" an item it
//     matches and xs:integer's pattern does not, which an item pattern
//     replacing xs:integer's accepts.
var contentRows = []contentRow{
	{"bools", "", ""},
	{"bools", "   ", ""},
	{"bools", "true", ""},
	{"bools", "true false 1 0", ""},
	{"bools", " \t true\n", ""},
	{"bools", "true \t\n\r  false", ""},
	{"bools", "true yes", "cvc-type: cvc-datatype-valid"},
	{"bools", "TRUE", "cvc-type: cvc-datatype-valid"},
	{"ints", "", ""},
	{"ints", "\t\n", ""},
	{"ints", "42", ""},
	{"ints", " 1 \t2\n 3 ", ""},
	{"ints", "1\r2", ""},
	{"ints", "-2147483648 2147483647 +05 007", ""},
	{"ints", "1 x 3", "cvc-type: cvc-pattern-valid"},
	{"ints", "1 2147483648", "cvc-type: cvc-maxInclusive-valid"},
	{"strings", "", ""},
	{"strings", " ", ""},
	{"strings", "a", ""},
	{"strings", "a b c", ""},
	{"strings", "  a\t\tb\n", ""},
	{"strings", "a\u00a0b c\u0085d", ""},
	{"strings", "x\u2028y", ""},
	{"strings", "a\u3000b", ""},
	{"strings", "é <&> \U0001F600", ""},
	{"five", "1 2 3 4 5", ""},
	{"five", " 1\t2\n3\r4  5 ", ""},
	{"five", "12345", "cvc-type: cvc-length-valid"},
	{"five", "1 2 3 4", "cvc-type: cvc-length-valid"},
	{"five", "1 2 3 4 5 6", "cvc-type: cvc-length-valid"},
	{"five", "", "cvc-type: cvc-length-valid"},
	{"five", "1 2 x", "cvc-type: cvc-pattern-valid"},
	{"atLeast", "1 2", ""},
	{"atLeast", "0 255 7", ""},
	{"atLeast", "10", "cvc-type: cvc-minLength-valid"},
	{"atLeast", "1", "cvc-type: cvc-minLength-valid"},
	{"atLeast", " ", "cvc-type: cvc-minLength-valid"},
	{"atLeast", "256 1", "cvc-type: cvc-maxInclusive-valid"},
	{"atLeast", "-1 1", "cvc-type: cvc-minInclusive-valid"},
	{"atMost", "", ""},
	{"atMost", "abcdef", ""},
	{"atMost", " a  b ", ""},
	{"atMost", "a b c", "cvc-type: cvc-maxLength-valid"},
	{"percents", "0 50 100", ""},
	{"percents", "50 101", "cvc-type: cvc-maxInclusive-valid"},
	{"percents", "-1", "cvc-type: cvc-minInclusive-valid"},
	{"smalls", "-5 0 5", ""},
	{"smalls", "6", "cvc-type: cvc-maxInclusive-valid"},
	{"smalls", "-6", "cvc-type: cvc-minInclusive-valid"},
	{"smalls", "128", "cvc-type: cvc-maxInclusive-valid"},
	{"collapsed", " 1  2 ", ""},
	{"collapsed", "1 y", "cvc-type: cvc-pattern-valid"},
	{"integers", "", ""},
	{"integers", "1 -0 +000 007 99999999999999999999999 -99999999999999999999999", ""},
	{"integers", "1 x", "cvc-type: cvc-pattern-valid"},
	{"integers", "1 1.0", "cvc-type: cvc-pattern-valid"},
	{"decimals", "", ""},
	{"decimals", "1.50 -.0 5. 0 +.5 -0.0 123456789012345678901234567890.5", ""},
	{"decimals", "1 1e3", "cvc-type: cvc-datatype-valid"},
	{"decimals", "1/2", "cvc-type: cvc-datatype-valid"},
	{"pat", "1", ""},
	{"pat", "1 2 3", ""},
	{"pat", "1\t 2", ""},
	{"pat", " 1  2\n", ""},
	{"pat", "12 3", "cvc-type: cvc-pattern-valid"},
	{"pat", "1 2x", "cvc-type: cvc-pattern-valid"},
	{"pat", "9999999999", "cvc-type: cvc-pattern-valid"},
	{"pat", "1 2147483648", "cvc-type: cvc-pattern-valid"},
	{"steps", "1 2", ""},
	{"steps", " 1\n2 ", ""},
	{"steps", "2 3", "cvc-type: cvc-pattern-valid"},
	{"steps", "12", "cvc-type: cvc-pattern-valid"},
	{"either", "1 2", ""},
	{"either", " 1\r\n2", ""},
	{"either", "1 2 3", "cvc-type: cvc-pattern-valid"},
	{"either", "31 2", "cvc-type: cvc-pattern-valid"},
	{"either", "4", "cvc-type: cvc-pattern-valid"},
	{"letters", " ab\tc ", ""},
	{"letters", "a b c", ""},
	{"letters", "a d", "cvc-type: cvc-pattern-valid"},
	{"letters", "ab\u00a0c", "cvc-type: cvc-pattern-valid"},
	{"marks", "0 50 100", ""},
	{"marks", " 7\t\t8 ", ""},
	{"marks", "50 101", "cvc-type: cvc-maxInclusive-valid"},
	{"marks", "-0", "cvc-type: cvc-pattern-valid"},
	{"enum", "1 2", ""},
	{"enum", " 1\t2 ", ""},
	{"enum", "+1 02", ""},
	{"enum", "2 1", "cvc-type: cvc-enumeration-valid"},
	{"enum", "1 2 2", "cvc-type: cvc-enumeration-valid"},
	{"enum", "1", "cvc-type: cvc-enumeration-valid"},
	{"enum", "1 x", "cvc-type: cvc-pattern-valid"},
	{"enum", "99999999999 2", "cvc-type: cvc-maxInclusive-valid"},
	{"three", "1 2 3", ""},
	{"three", "1", "cvc-type: cvc-minLength-valid"},
	{"three", "1 2", "cvc-type: cvc-length-valid"},
	{"three", "1 2 3 4", "cvc-type: cvc-length-valid"},
	{"choices", "1 2", ""},
	{"choices", "3 4 5", ""},
	{"choices", " 3\n4  5", ""},
	{"choices", "3 4", "cvc-type: cvc-enumeration-valid"},
	{"choices", "1 2 3 4 5", "cvc-type: cvc-enumeration-valid"},
	{"choices", "4 5 3", "cvc-type: cvc-enumeration-valid"},
	{"words", " a  b ", ""},
	{"words", "a\tb", ""},
	{"words", "a B", "cvc-type: cvc-enumeration-valid"},
	{"words", "a", "cvc-type: cvc-enumeration-valid"},
	{"words", "a\u00a0b", "cvc-type: cvc-enumeration-valid"},
	{"words", "c\u00a0d", ""},
	{"words", "c d", "cvc-type: cvc-enumeration-valid"},
	{"amounts", "0 1.5", ""},
	{"amounts", "-0.0 1.50", ""},
	{"amounts", ".0 +1.500", ""},
	{"amounts", "0 1.25", "cvc-type: cvc-enumeration-valid"},
	{"amounts", "1.5 0", "cvc-type: cvc-enumeration-valid"},
	{"amounts", "0 1e0", "cvc-type: cvc-datatype-valid"},
	{"bigs", "99999999999999999999 -1", ""},
	{"bigs", "+099999999999999999999 -01", ""},
	{"bigs", "-0", ""},
	{"bigs", "99999999999999999999", "cvc-type: cvc-enumeration-valid"},
	{"bigs", "-1 99999999999999999999", "cvc-type: cvc-enumeration-valid"},
	{"bigs", "1", "cvc-type: cvc-enumeration-valid"},
	{"bigs", "1 -1", "cvc-type: cvc-enumeration-valid"},
	{"flags", "true false", ""},
	{"flags", "1 0", ""},
	{"flags", "false true", "cvc-type: cvc-enumeration-valid"},
	{"flags", "true", "cvc-type: cvc-enumeration-valid"},
	{"blank", "   ", ""},
	{"blank", "1", "cvc-type: cvc-enumeration-valid"},
	{"enumLength", " 1 2", ""},
	{"enumLength", "1", "cvc-type: cvc-enumeration-valid"},
	{"enumLength", "1 2 3", "cvc-type: cvc-enumeration-valid"},
	{"lengthEnum", " 1 2", ""},
	{"lengthEnum", "1", "cvc-type: cvc-length-valid"},
	{"lengthEnum", "2 1", "cvc-type: cvc-enumeration-valid"},
	{"baseLength", " 1 2", ""},
	{"baseLength", "1 2 3", "cvc-type: cvc-length-valid"},
	{"baseLength", "2 1", "cvc-type: cvc-enumeration-valid"},
	{"baseEnum", " 1 2", ""},
	{"baseEnum", "1 2 3", "cvc-type: cvc-enumeration-valid"},
	{"baseEnum", "2 1", "cvc-type: cvc-enumeration-valid"},
	{"patEnum", "3", ""},
	{"patEnum", " 1  2 ", ""},
	{"patEnum", "12", "cvc-type: cvc-pattern-valid"},
	{"patEnum", "1 3", "cvc-type: cvc-enumeration-valid"},
	{"patEnum", "1 x", "cvc-type: cvc-pattern-valid"},
	{"picks", "", ""},
	{"picks", "+01 5 -05", ""},
	{"picks", "1 2", "cvc-type: cvc-enumeration-valid"},
	{"picks", "1 128", "cvc-type: cvc-maxInclusive-valid"},
	{"cents", "", ""},
	{"cents", "0012.500 -1.20", ""},
	{"cents", "1.234 5 6", "cvc-type: cvc-fractionDigits-valid"},
	{"cents", "1.234", "cvc-type: cvc-fractionDigits-valid"},
	{"cents", "1 2 3", "cvc-type: cvc-maxLength-valid"},
	{"triples", "", ""},
	{"triples", " 123\t007 ", ""},
	{"triples", "123 5", "cvc-type: cvc-pattern-valid"},
	{"triples", "123 1.0", "cvc-type: cvc-pattern-valid"},
}

// xsiTag opens a start tag of the element local binding the prefix xsi to the
// XML Schema Instance namespace, xs to the XML Schema namespace and l to
// urn:lists.
func xsiTag(local string) string {
	return `<` + local + ` xmlns="urn:lists" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:l="urn:lists"`
}

// documentRow is one document TestDecodeLists compares an element's DecodeN
// and codec.Decode on, and codec.Decode[N]'s outcome on it, as codecOutcome
// names it.
type documentRow struct {
	doc, codec string
}

// structuralRows are TestDecodeLists' documents of el beyond its
// contentRows: the valid ones vary the document around el's valid content,
// splitting it across a comment, a CDATA section and character references,
// and the invalid ones reach the structural outcomes codec.Decode gives el: a
// wrong root, an element child, an undeclared attribute, xsi:nil, xsi:type
// naming another type, and an ill-formed document.
func structuralRows(el element) []documentRow {
	open, end := `<`+el.local+` xmlns="urn:lists">`, `</`+el.local+`>`
	x := xsiTag(el.local)
	return []documentRow{
		{x + ` xsi:schemaLocation="urn:lists lists.xsd">` + el.valid + end, ""},
		{open + `<!-- c -->` + el.valid + `<?pi?>` + end, ""},
		{open + `<![CDATA[` + el.valid + `]]>` + end, ""},
		{open + strings.ReplaceAll(el.valid, " ", "&#x20;&#xD;") + `&#9;` + end, ""},
		{`<` + el.local + `X xmlns="urn:lists">` + el.valid + `</` + el.local + `X>`, "cvc-assess-elt"},
		{`<` + el.local + `>` + el.valid + end, "cvc-assess-elt"},
		{open + el.valid + `<ints/>` + end, "cvc-type"},
		{`<` + el.local + ` xmlns="urn:lists" foo="1">` + el.valid + end, "cvc-type"},
		{x + ` xsi:nil="true"/>`, "cvc-elt"},
		{x + ` xsi:type="xs:string">` + el.valid + end, "cvc-elt"},
		{open + el.valid, "xml-wf"},
	}
}

// emptyRows are the documents whose document element is empty, one per
// element, and codec.Decode[N]'s outcome on each: the list of no item, which
// five's length, atLeast's minLength, three's base's minLength, the length of
// lengthEnum and baseLength and the enumeration of enum, choices, words,
// amounts, bigs, flags, enumLength and baseEnum reject, and the pattern of
// each of pat, steps, either, letters, marks and patEnum; blank's enumeration
// holds it.
var emptyRows = []documentRow{
	{`<bools xmlns="urn:lists"/>`, ""},
	{`<ints xmlns="urn:lists"/>`, ""},
	{`<strings xmlns="urn:lists"/>`, ""},
	{`<five xmlns="urn:lists"/>`, "cvc-type: cvc-length-valid"},
	{`<atLeast xmlns="urn:lists"/>`, "cvc-type: cvc-minLength-valid"},
	{`<atMost xmlns="urn:lists"/>`, ""},
	{`<percents xmlns="urn:lists"/>`, ""},
	{`<smalls xmlns="urn:lists"/>`, ""},
	{`<collapsed xmlns="urn:lists"/>`, ""},
	{`<integers xmlns="urn:lists"/>`, ""},
	{`<decimals xmlns="urn:lists"/>`, ""},
	{`<pat xmlns="urn:lists"/>`, "cvc-type: cvc-pattern-valid"},
	{`<steps xmlns="urn:lists"/>`, "cvc-type: cvc-pattern-valid"},
	{`<either xmlns="urn:lists"/>`, "cvc-type: cvc-pattern-valid"},
	{`<letters xmlns="urn:lists"/>`, "cvc-type: cvc-pattern-valid"},
	{`<marks xmlns="urn:lists"/>`, "cvc-type: cvc-pattern-valid"},
	{`<enum xmlns="urn:lists"/>`, "cvc-type: cvc-enumeration-valid"},
	{`<three xmlns="urn:lists"/>`, "cvc-type: cvc-minLength-valid"},
	{`<choices xmlns="urn:lists"/>`, "cvc-type: cvc-enumeration-valid"},
	{`<words xmlns="urn:lists"/>`, "cvc-type: cvc-enumeration-valid"},
	{`<amounts xmlns="urn:lists"/>`, "cvc-type: cvc-enumeration-valid"},
	{`<bigs xmlns="urn:lists"/>`, "cvc-type: cvc-enumeration-valid"},
	{`<flags xmlns="urn:lists"/>`, "cvc-type: cvc-enumeration-valid"},
	{`<blank xmlns="urn:lists"/>`, ""},
	{`<enumLength xmlns="urn:lists"/>`, "cvc-type: cvc-enumeration-valid"},
	{`<lengthEnum xmlns="urn:lists"/>`, "cvc-type: cvc-length-valid"},
	{`<baseLength xmlns="urn:lists"/>`, "cvc-type: cvc-length-valid"},
	{`<baseEnum xmlns="urn:lists"/>`, "cvc-type: cvc-enumeration-valid"},
	{`<patEnum xmlns="urn:lists"/>`, "cvc-type: cvc-pattern-valid"},
}

// checkEntry fails unless entry, the DecodeN of the element local, keeps on
// doc both arms of the entry contract package codegen's doc states under "The
// Emitter seam", a decided document's value compared with codec.Decode's by
// reflect.DeepEqual, which tells an empty slice from nil, and reports whether
// entry decided doc.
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

// elementRow is one document of an element's rows, and its outcome.
type elementRow struct {
	el element
	documentRow
}

// allRows are contentRows' documents, then emptyRows, then each element's
// structuralRows.
func allRows(t testing.TB) []elementRow {
	var rows []elementRow
	for _, row := range contentRows {
		el := elementNamed(t, row.local)
		rows = append(rows, elementRow{el, documentRow{string(document(t, row.local, row.lexical)), row.codec}})
	}
	for i, row := range emptyRows {
		rows = append(rows, elementRow{elements[i], row})
	}
	for _, el := range elements {
		for _, row := range structuralRows(el) {
			rows = append(rows, elementRow{el, row})
		}
	}
	return rows
}

// validRows and invalidRows are allRows' documents codec.Decode decodes and
// does not, the figures TestDecodeLists quotes.
const validRows, invalidRows = 216, 324

// TestDecodeLists holds each element's DecodeN to codec.Decode[N] on strict's
// backend over allRows, distinct documents: each valid row is decided,
// validRows of them in all, and each invalid one undecided, invalidRows of
// them in all, codec.Decode[N]'s outcome on each being the row's. It also
// holds each contentRow's decodeN to codec.Decode[N] on the row's document:
// the same value where codec decodes it, and, where codec rejects it, an
// error of the rule codec's cvc-type violation is caused by.
func TestDecodeLists(t *testing.T) {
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
	for _, row := range contentRows {
		el := elementNamed(t, row.local)
		doc := document(t, row.local, row.lexical)
		v, outcome := el.decode(row.lexical)
		if want := el.decoded(schema, doc); outcome != row.codec || v != want {
			t.Errorf("%s %q: decode answers (%s, %q), codec.Decode (%s, %q)", row.local, row.lexical, v, outcome, want, row.codec)
		}
	}
	if valid != validRows || invalid != invalidRows {
		t.Errorf("%d valid and %d invalid rows, want %d and %d", valid, invalid, validRows, invalidRows)
	}
	t.Logf("%d elements: %d valid rows, %d decided; %d invalid rows, %d undecided", len(elements), valid, decided, invalid, undecided)
}

// FuzzDecodeLists runs each element's checkEntry on fuzzed documents from
// allRows'.
func FuzzDecodeLists(f *testing.F) {
	for _, row := range allRows(f) {
		f.Add([]byte(row.doc))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, el := range elements {
			el.check(t, schema, doc)
		}
	})
}

// tokens are the lexicals TestLeafParity holds each item function to codec
// on, none holding XML S, each a list of one item: xs:boolean's lexicals and
// others, integers at and past each item type's bounds, with signs and
// leading zeros, decimal lexicals xs:integer's pattern rejects, lexicals
// outside xs:decimal's lexical space that math/big's Rat.SetString reads, and
// characters beyond ASCII, those unicode.IsSpace reports among them.
var tokens = []string{
	"true", "false", "1", "0", "TRUE", "yes",
	"-1", "+0", "-0", "007", "+050", "5", "6", "-5", "-6", "100", "101",
	"127", "128", "-128", "-129", "255", "256",
	"2147483647", "2147483648", "-2147483648", "-2147483649", "99999999999999999999",
	"1.0", "1.5", ".5", "1e3", "x", "+", "-",
	"5.", "-.0", "+.5", "1.50", "-01.50", ".", "1/2", "0x10", "99999999999999999999999",
	"é", "\u00a0", "\u0085", "\u2028", "\u3000", "a&b", "<", "\U0001F600",
}

// itemFunction is one function decodeN maps an item through, and the element
// of a list whose document of copies copies of a token codec decodes, its
// value's first element, or rejects, its rule, as the function answers that
// token.
type itemFunction struct {
	name, local string
	copies      int
	// item is the function's value, formatted, and fastOutcome of its error.
	item func(lexical string) (string, string)
	// first is codec.Decode[N]'s value's first element on doc, formatted, ""
	// where it returns none, and codecOutcome of its error.
	first func(schema *xsd.Schema, doc []byte) (string, string)
}

// itemFunctionOf is the itemFunction item, named name, of the element local
// of type N, copies copies of a token in its document.
func itemFunctionOf[N ~[]E, E any](name, local string, copies int, item func([]byte) (E, error)) itemFunction {
	return itemFunction{
		name: name, local: local, copies: copies,
		item: func(lexical string) (string, string) {
			v, err := item([]byte(lexical))
			if err != nil {
				return "", fastOutcome(err)
			}
			return fmt.Sprintf("%#v", v), ""
		},
		first: func(schema *xsd.Schema, doc []byte) (string, string) {
			v, err := codec.Decode[N](schema, strict.New(), doc)
			if err != nil {
				return "", codecOutcome(err)
			}
			return fmt.Sprintf("%#v", (*v)[0]), ""
		},
	}
}

// itemFunctions are the item functions of the fast file, each once.
var itemFunctions = []itemFunction{
	itemFunctionOf[Bools]("decodeBoolsItem", "bools", 1, decodeBoolsItem),
	itemFunctionOf[Ints]("decodeIntsItem", "ints", 1, decodeIntsItem),
	itemFunctionOf[Strings]("parseStrings", "strings", 1, parseStrings),
	itemFunctionOf[AtLeast]("decodeAtLeastItem", "atLeast", 2, decodeAtLeastItem),
	itemFunctionOf[Percents]("decodePercentsItem", "percents", 1, decodePercentsItem),
	itemFunctionOf[Smalls]("decodeSmallsItem", "smalls", 1, decodeSmallsItem),
	itemFunctionOf[Integers]("decodeIntegersItem", "integers", 1, decodeIntegersItem),
	itemFunctionOf[Decimals]("decodeDecimalsItem", "decimals", 1, decodeDecimalsItem),
	itemFunctionOf[Picks]("decodePicksItem", "picks", 1, decodePicksItem),
	itemFunctionOf[Cents]("decodeCentsItem", "cents", 1, decodeCentsItem),
	itemFunctionOf[Triples]("decodeTriplesItem", "triples", 1, decodeTriplesItem),
}

// TestLeafParity holds each item function to codec.Decode[N] on strict's
// backend over tokens: for each token, the function accepts it exactly where
// codec decodes the document of the function's element holding copies of it,
// mapping it to that list's first element, and otherwise rejects it under the
// rule codec's cvc-type violation is caused by.
func TestLeafParity(t *testing.T) {
	schema := parseSchema(t)
	var accepted, rejected int
	for _, f := range itemFunctions {
		for _, token := range tokens {
			lexical := strings.TrimSuffix(strings.Repeat(token+" ", f.copies), " ")
			doc := document(t, f.local, lexical)
			want, wantOutcome := f.first(schema, doc)
			got, outcome := f.item(token)
			if got != want || outcome != wantOutcome {
				t.Errorf("%s %q: answers (%s, %q), codec.Decode on %q (%s, %q)", f.name, token, got, outcome, doc, want, wantOutcome)
			}
			if outcome == "" {
				accepted++
				continue
			}
			rejected++
		}
	}
	t.Logf("%d item functions on %d tokens: %d accepted, %d rejected, each as codec.Decode", len(itemFunctions), len(tokens), accepted, rejected)
}

// entryAllocs is the testing.AllocsPerRun figure of DecodeInts on
// allocsDocument.
const entryAllocs = 37

// allocsDocument is the document TestDecodeAllocs measures DecodeInts and
// codec.Decode[Ints] on.
const allocsDocument = `<ints xmlns="urn:lists">1 2 3</ints>`

// TestDecodeAllocs pins DecodeInts' allocations on allocsDocument at
// entryAllocs, below codec.Decode[Ints]'s on the same document, the schema
// and backend built outside the measurement.
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	data := []byte(allocsDocument)
	fast := testing.AllocsPerRun(1000, func() { _, _ = DecodeInts(data) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Ints](schema, backend, data) })
	if fast != entryAllocs || fast >= runtime {
		t.Errorf("DecodeInts: %v allocs/run, want %d, below codec.Decode[Ints]'s %v", fast, entryAllocs, runtime)
	}
	t.Logf("%s: DecodeInts %v allocs/run, codec.Decode[Ints] %v", allocsDocument, fast, runtime)
}
