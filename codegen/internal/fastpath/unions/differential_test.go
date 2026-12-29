package unions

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

// typeRule is cvc-type (Structures §3.3.4.4), the rule codec.Decode charges an
// element's rejected lexical to, its cause the rule the lexical failed (clause
// 3.1.3), and attributeRule cvc-attribute (§3.2.4.1), the one it charges an
// attribute's to (clause 3).
const (
	typeRule      xsderr.Rule = "cvc-type"
	attributeRule xsderr.Rule = "cvc-attribute"
)

// parseSchema parses this package's unions.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("unions.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// document is the one-element document holding lexical as the content of the
// element local, each character escaped, so that the element's character
// content is lexical itself.
func document(t testing.TB, local, lexical string) []byte {
	t.Helper()
	var b bytes.Buffer
	fmt.Fprintf(&b, `<%s xmlns="urn:unions">`, local)
	if err := xml.EscapeText(&b, []byte(lexical)); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(&b, `</%s>`, local)
	return b.Bytes()
}

// codecOutcome names err, codec.Decode's error: "" for none, the Rule of its
// first violation for a charged instance, followed by ": " and the Rule of
// that violation's cause where it is typeRule or attributeRule and its cause an
// *xsderr.Error, and the text of any other error.
func codecOutcome(err error) string {
	violations := codec.ViolationsOf(err)
	switch {
	case err == nil:
		return ""
	case len(violations) > 0:
		var inner *xsderr.Error
		rule := violations[0].Rule
		if (rule == typeRule || rule == attributeRule) && errors.As(violations[0].Err, &inner) {
			return string(rule) + ": " + string(inner.Rule)
		}
		return string(rule)
	}
	return err.Error()
}

// shown names v, a variant DecodeN returned, by its Go type and its value:
// a big.Int's or a big.Rat's as its String method prints it, that of a datatype
// struct of one such field as the field's, any other datatype struct's not at
// all, since its pointer fields print as addresses, and any other's quoted as
// fmt prints it.
func shown(v any) string {
	name := strings.TrimPrefix(fmt.Sprintf("%T", v), "unions.")
	switch v := v.(type) {
	case IntOrDecimalUnionDecimal:
		r := big.Rat(v)
		return name + " " + r.RatString()
	case IntegerOrStringUnionInteger:
		i := big.Int(v)
		return name + " " + i.String()
	case YearOrDecimalUnionDecimal:
		r := big.Rat(v)
		return name + " " + r.RatString()
	case DecimalYearUnionDecimal:
		r := big.Rat(v)
		return name + " " + r.RatString()
	case SpanFacetsUnionDayTimeDuration:
		return name + " " + v.Seconds.RatString()
	case SpanFacetsUnionYearMonthDuration:
		return name + " " + v.Months.String()
	case IntOrDayUnionDayTimeDuration:
		return name + " " + v.Seconds.RatString()
	case IntOrYearUnionYearMonthDuration:
		return name + " " + v.Months.String()
	case MixedUnionDate, MixedUnionDateTimeStamp, MixedUnionDuration, YearOrDecimalUnionGYear:
		return name
	}
	return fmt.Sprintf("%s %q", name, fmt.Sprint(v))
}

// row is one document content an entry is held to: codec, codecOutcome of
// codec.Decode's error on it, and want, the value DecodeN returns as its
// entry's check names it, "" where it leaves the document undecided.
type row struct {
	content, codec, want string
}

// entry is one element's DecodeN under test: the local name of its document
// element, its rows, and check, which holds DecodeN to codec.Decode on doc,
// as heldTo states, and returns its name for DecodeN's value, "" where it
// decides nothing, and codecOutcome of codec.Decode's error.
type entry struct {
	local string
	rows  []row
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (got, outcome string)
}

// entryOf is the entry of decode, the DecodeN of N, whose union's variants
// branches gives in basic-member order, its values named by shown.
func entryOf[N any](local string, decode func([]byte) (N, error), branches codec.Option, rows []row) entry {
	return heldTo(local, decode, []codec.Option{branches}, shown, rows)
}

// heldTo is the entry of decode, the DecodeN of N, whose values name names,
// held to codec.Decode called with opts, the codec.WithBranches of each
// sealed interface N is or holds, as the package doc of codegen states
// codec.Decode needs: a nil error of decode must come with a value
// reflect.DeepEqual to the one codec.Decode returns, with a nil error, and any
// other error must wrap errors.ErrUnsupported and come with N's zero value.
func heldTo[N any](local string, decode func([]byte) (N, error), opts []codec.Option, name func(any) string, rows []row) entry {
	return entry{local, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (string, string) {
		t.Helper()
		got, err := decode(doc)
		want, cerr := codec.Decode[N](schema, strict.New(), doc, opts...)
		if err != nil {
			if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, *new(N)) {
				t.Errorf("%s: DecodeN returns (%#v, %v), want its zero value and an error wrapping errors.ErrUnsupported", doc, got, err)
			}
			return "", codecOutcome(cerr)
		}
		if cerr != nil || !reflect.DeepEqual(got, *want) {
			t.Errorf("%s: DecodeN decides %#v, codec.Decode gives (%v, %v)", doc, got, want, cerr)
		}
		return name(got), codecOutcome(cerr)
	}}
}

// The outcomes rows hold for a lexical codec.Decode charges.
const (
	datatypeValid    = "cvc-type: cvc-datatype-valid"
	patternValid     = "cvc-type: cvc-pattern-valid"
	enumerationValid = "cvc-type: cvc-enumeration-valid"
)

// entries are the entries of unions.xsd whose document element is of a
// union type, in its order; childEntries and useEntries hold the
// others. Each row's comment says what it guards.
var entries = []entry{
	entryOf("intOrBool", DecodeIntOrBool, codec.WithBranches[IntOrBoolUnion](IntOrBoolUnionInt(0), IntOrBoolUnionBoolean(false)), []row{
		{"5", "", `IntOrBoolUnionInt "5"`},
		{"true", "", `IntOrBoolUnionBoolean "true"`},
		{"x", datatypeValid, ""},
		// Both members accept 1: the first, xs:int, is the ·active basic
		// member·, which a last-member or most-specific choice misses.
		{"1", "", `IntOrBoolUnionInt "1"`},
		{" 5 ", "", `IntOrBoolUnionInt "5"`},
	}),
	entryOf("stringOrInt", DecodeStringOrInt, codec.WithBranches[StringOrIntUnion](StringOrIntUnionString(""), StringOrIntUnionInt(0)), []row{
		// xs:string, first, accepts 5: a most-specific choice takes xs:int.
		{"5", "", `StringOrIntUnionString "5"`},
		{" 5 ", "", `StringOrIntUnionString " 5 "`},
	}),
	entryOf("tokenOrString", DecodeTokenOrString, codec.WithBranches[TokenOrStringUnion](TokenOrStringUnionToken(""), TokenOrStringUnionString("")), []row{
		// The token variant, its whiteSpace collapsed: a wrong member or an
		// ignored whiteSpace gives " a ".
		{" a ", "", `TokenOrStringUnionToken "a"`},
	}),
	entryOf("smallOrString", DecodeSmallOrString, codec.WithBranches[SmallOrStringUnion](SmallOrStringUnionSmall(0), SmallOrStringUnionString("")), []row{
		// small's maxInclusive rejects 5, an *xsderr.Error, so the next
		// member is tried: a decoder taking a member's facet rejection as
		// undecided leaves it.
		{"5", "", `SmallOrStringUnionString "5"`},
		{"2", "", `SmallOrStringUnionSmall "2"`},
	}),
	entryOf("secondOnly", DecodeSecondOnly, codec.WithBranches[SecondOnlyUnion](SecondOnlyUnionInt(0), SecondOnlyUnionString("")), []row{
		// The enumeration names a string only: xs:int, first, accepts 5,
		// whose value no member equals, and the string member is never
		// tried (cvc-datatype-valid clause 3 tests the active member's value).
		{"5", enumerationValid, ""},
		{"abc", "", `SecondOnlyUnionString "abc"`},
		{"abd", enumerationValid, ""},
	}),
	entryOf("digits", DecodeDigits, codec.WithBranches[DigitsUnion](DigitsUnionInt(0), DigitsUnionBoolean(false)), []row{
		// The union's pattern rejects true, which its boolean member accepts.
		{"true", patternValid, ""},
		{"5", "", `DigitsUnionInt "5"`},
		{"1", "", `DigitsUnionInt "1"`},
	}),
	entryOf("intOrDecimal", DecodeIntOrDecimal, codec.WithBranches[IntOrDecimalUnion](IntOrDecimalUnionInt(0), IntOrDecimalUnionDecimal{}), []row{
		// The member 1.0 is a decimal, xs:int refusing its lexical, and xs:int's
		// 1 equals it in xs:decimal's ·primitive· value space: a decoder
		// comparing within the active member's variant leaves it.
		{"1", "", `IntOrDecimalUnionInt "1"`},
		{"1.0", "", "IntOrDecimalUnionDecimal 1"},
		{"1.00", "", "IntOrDecimalUnionDecimal 1"},
		{"2", enumerationValid, ""},
		{"2.5", enumerationValid, ""},
	}),
	entryOf("stringFive", DecodeStringFive, codec.WithBranches[StringFiveUnion](StringFiveUnionString(""), StringFiveUnionInt(0)), []row{
		// xs:string accepts " 5 ", which the union's pattern then rejects: a
		// decoder that retries the next member, xs:int, after a union facet
		// fails accepts it.
		{" 5 ", patternValid, ""},
		{"5", "", `StringFiveUnionString "5"`},
	}),
	entryOf("intFive", DecodeIntFive, codec.WithBranches[IntFiveUnion](IntFiveUnionInt(0), IntFiveUnionString("")), []row{
		// The pattern tests " 5 " as xs:int's whiteSpace collapses it: a
		// pattern matched on the raw literal rejects it.
		{" 5 ", "", `IntFiveUnionInt "5"`},
		{"6", patternValid, ""},
	}),
	entryOf("integerOrString", DecodeIntegerOrString, codec.WithBranches[IntegerOrStringUnion](IntegerOrStringUnionInteger{}, IntegerOrStringUnionString("")), []row{
		{"7", "", "IntegerOrStringUnionInteger 7"},
		{"+007", "", "IntegerOrStringUnionInteger 7"},
		{"8", enumerationValid, ""},
		// " abc " is a member read under xs:integer first, which refuses it,
		// and then xs:string, which keeps its spaces.
		{" abc ", "", `IntegerOrStringUnionString " abc "`},
		{"abc", enumerationValid, ""},
	}),
	entryOf("mixed", DecodeMixed, codec.WithBranches[MixedUnion](MixedUnionDate{}, MixedUnionDateTimeStamp{}, MixedUnionDuration{}, MixedUnionHexBinary(nil), MixedUnionFloat(0), MixedUnionNormalizedString("")), []row{
		{"2000-01-01", "", "MixedUnionDate"},
		{"2000-01-02", enumerationValid, ""},
		{"2000-01-01T01:00:00+01:00", "", "MixedUnionDateTimeStamp"},
		{"2000-01-01T00:00:01Z", enumerationValid, ""},
		{"P12M", "", "MixedUnionDuration"},
		{"P365D", enumerationValid, ""},
		{"0A", "", `MixedUnionHexBinary "[10]"`},
		{"0B", enumerationValid, ""},
		{"1.50", "", `MixedUnionFloat "1.5"`},
		{"NaN", enumerationValid, ""},
		{"z z", "", `MixedUnionNormalizedString "z z"`},
		{"zz", enumerationValid, ""},
	}),
	// Every member names a string: a value of each other variant fails the
	// enumeration, the first variant's among them.
	entryOf("textOnly", DecodeTextOnly, codec.WithBranches[TextOnlyUnion](TextOnlyUnionDate{}, TextOnlyUnionDateTimeStamp{}, TextOnlyUnionDuration{}, TextOnlyUnionHexBinary(nil), TextOnlyUnionFloat(0), TextOnlyUnionString("")), []row{
		{"2000-01-01", enumerationValid, ""},
		{"2000-01-01T00:00:00Z", enumerationValid, ""},
		{"P1Y", enumerationValid, ""},
		{"0A", enumerationValid, ""},
		{"1.5", enumerationValid, ""},
		{"abc", "", `TextOnlyUnionString "abc"`},
		{"abd", enumerationValid, ""},
	}),
	// xs:gYear, first, accepts 2000, whose gYear value no member equals,
	// the member 2000.0 being a decimal xs:gYear refuses: a decoder that
	// moves on to xs:decimal after the enumeration fails accepts it.
	entryOf("yearOrDecimal", DecodeYearOrDecimal, codec.WithBranches[YearOrDecimalUnion](YearOrDecimalUnionGYear{}, YearOrDecimalUnionDecimal{}), []row{
		{"2000", enumerationValid, ""},
		{"1999", "", "YearOrDecimalUnionGYear"},
		{"2000.0", "", "YearOrDecimalUnionDecimal 2000"},
		{"1999.0", enumerationValid, ""},
	}),
	// No member is a gYear, so xs:gYear's 2000 fails the enumeration with
	// no enumeration function of its own: a decoder that moves on to
	// xs:decimal then accepts it.
	entryOf("decimalYear", DecodeDecimalYear, codec.WithBranches[DecimalYearUnion](DecimalYearUnionGYear{}, DecimalYearUnionDecimal{}), []row{
		{"2000", enumerationValid, ""},
		{"2000.0", "", "DecimalYearUnionDecimal 2000"},
	}),
	// The facets are the duration members' own: each charge of one moves on to
	// the next member, and every member rejects P2D and P13M.
	entryOf("spanFacets", DecodeSpanFacets, codec.WithBranches[SpanFacetsUnion](SpanFacetsUnionInt(0), SpanFacetsUnionDayTimeDuration{}, SpanFacetsUnionYearMonthDuration{}), []row{
		{"1", "", `SpanFacetsUnionInt "1"`},
		{"PT24H", "", "SpanFacetsUnionDayTimeDuration 86400"},
		{"P12M", "", "SpanFacetsUnionYearMonthDuration 12"},
		{"P2D", datatypeValid, ""},
		{"P13M", datatypeValid, ""},
	}),
	entryOf("intOrDay", DecodeIntOrDay, codec.WithBranches[IntOrDayUnion](IntOrDayUnionInt(0), IntOrDayUnionDayTimeDuration{}), []row{
		{"01", "", `IntOrDayUnionInt "1"`},
		{"PT24H", "", "IntOrDayUnionDayTimeDuration 86400"},
		{"2", enumerationValid, ""},
		{"P2D", enumerationValid, ""},
	}),
	entryOf("intOrYear", DecodeIntOrYear, codec.WithBranches[IntOrYearUnion](IntOrYearUnionInt(0), IntOrYearUnionYearMonthDuration{}), []row{
		{"01", "", `IntOrYearUnionInt "1"`},
		{"P12M", "", "IntOrYearUnionYearMonthDuration 12"},
		{"2", enumerationValid, ""},
		{"P13M", enumerationValid, ""},
	}),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// rows, as holdRows states.
func TestDecode(t *testing.T) {
	holdRows(t, entries, func(local, content string) []byte { return document(t, local, content) })
}

// holdRows holds each of entries to codec.Decode over its rows, documentOf
// giving a row's document from its entry's local name and its content: each
// row's codec outcome is codec.Decode's, and DecodeN decides the row's value,
// or leaves it undecided, as the row says.
func holdRows(t *testing.T, entries []entry, documentOf func(local, content string) []byte) {
	t.Helper()
	schema := parseSchema(t)
	for _, e := range entries {
		for _, r := range e.rows {
			got, outcome := e.check(t, schema, documentOf(e.local, r.content))
			if outcome != r.codec {
				t.Errorf("%s %q: codec.Decode's outcome is %q, the row says %q", e.local, r.content, outcome, r.codec)
			}
			if got != r.want {
				t.Errorf("%s %q: DecodeN decides %q, the row says %q", e.local, r.content, got, r.want)
			}
		}
	}
}

// seeds are lexicals every entry is held to codec.Decode on beside its rows:
// each row's content, and literals of each member's lexical space, white
// space and the empty literal among them.
var seeds = []string{
	"", " ", "0", "-0", "+3", "3", "4", "2147483648", "-1", "1e0", "1.5E0", "INF", "-INF", "NaN",
	"false", "0 1", "a b", " abc", "abc ", "\tz\tz", "z\tz", "P1Y", "PT1S", "-P1Y",
	"2000-01-01Z", "2000-01-01T00:00:00", "2000-01-01T00:00:00Z", "1999-12-31T23:00:00-01:00",
	"0a", "0", "ff", "f", "07", "0007.0",
}

// TestDifferential holds every entry to codec.Decode on strict's backend over
// every row's content and every seed: a decided document's value is
// codec.Decode's.
func TestDifferential(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		var lexicals []string
		for _, other := range entries {
			for _, r := range other.rows {
				lexicals = append(lexicals, r.content)
			}
		}
		for _, lexical := range append(lexicals, seeds...) {
			e.check(t, schema, document(t, e.local, lexical))
		}
	}
}

// childDocument is the document whose element, local in urn:unions, holds
// content, as the document element of kids, held, alt, slot or nest.
func childDocument(local, content string) []byte {
	return useDocument(local, `>`+content+`</`+local+`>`)
}

// useDocument is the document whose element, local in urn:unions, to which the
// prefix u is bound too, has the attributes, the rest of its tag and the
// content rest states.
func useDocument(local, rest string) []byte {
	return []byte(`<` + local + ` xmlns="urn:unions" xmlns:u="urn:unions" ` + rest)
}

// childEntryOf is the entry of decode, the DecodeN of N, a complex type
// holding a union-typed child or attribute, held to codec.Decode called with opts, its
// values named as %#v prints them.
func childEntryOf[N any](local string, decode func([]byte) (N, error), opts []codec.Option, rows []row) entry {
	return heldTo(local, decode, opts, func(v any) string { return fmt.Sprintf("%#v", v) }, rows)
}

// The branches of each union's sealed interface a child or a use entry's N
// holds, in basic-member order.
var (
	ibBranches     = codec.WithBranches[IB](IBInt(0), IBBoolean(false))
	siBranches     = codec.WithBranches[SI](SIString(""), SIInt(0))
	fiveBranches   = codec.WithBranches[StringFiveChild](StringFiveChildString(""), StringFiveChildInt(0))
	secondBranches = codec.WithBranches[SecondOnlyChild](SecondOnlyChildInt(0), SecondOnlyChildString(""))
	anonBranches   = codec.WithBranches[AnonUnion](AnonUnionBoolean(false), AnonUnionInt(0))
	digitsBranches = codec.WithBranches[DigitsUse](DigitsUseInt(0), DigitsUseBoolean(false))
	yearBranches   = codec.WithBranches[YearUse](YearUseGYear{}, YearUseDecimal{})
	topBranches    = codec.WithBranches[TopUnion](TopUnionBoolean(false), TopUnionInt(0))
)

// kidsContent is a content of kids every child of which is valid, but for
// the ones each row replaces: a, r, s, f, e and anon, o left out.
func kidsContent(a, o, r, s, f, e, anon string) string {
	return a + o + r + s + f + e + anon
}

// childEntries are the entries of unions.xsd whose document element holds a
// union-typed child, in its order: a spliced sequence's required, optional
// and repeated children (kids), a held sequence's (held), a root choice's
// alternative (alt), a nested choice's (slot) and a nested type's particles
// (nest). Each row's comment says what it guards.
var childEntries = []entry{
	childEntryOf("kids", DecodeKids, []codec.Option{ibBranches, siBranches, fiveBranches, secondBranches, anonBranches}, []row{
		// Both of IB's members accept a's 1: the first, xs:int, is the
		// ·active basic member·, which a last-member choice misses. xs:string,
		// SI's first member, accepts s's 5, which a last-member or a
		// most-specific choice gives to xs:int. AnonUnion's first member is
		// xs:boolean, which accepts 1: a choice by IB's order, not the anonymous
		// union's own, gives AnonUnionInt. SecondOnlyChild's enumeration names
		// only abc, of its second member, xs:string: a decoder comparing e's abc
		// against the first member's members, xs:int's, none, leaves it.
		{kidsContent(`<a>1</a>`, ``, `<r>2</r>`, `<s>5</s>`, `<f>5</f>`, `<e>abc</e>`, `<anon>1</anon>`), "", `unions.Kids{A:1, O:unions.IB(nil), R:[]unions.IB{2}, S:"5", F:"5", E:"abc", Anon:true}`},
		// The optional o is held bare, its absence the nil IB above.
		{kidsContent(`<a> 5 </a>`, `<o>true</o>`, `<r>1</r><r>false</r><r>3</r>`, `<s> 5 </s>`, `<f>5</f>`, `<e>abc</e>`, `<anon>2</anon>`), "", `unions.Kids{A:5, O:true, R:[]unions.IB{1, false, 3}, S:" 5 ", F:"5", E:"abc", Anon:2}`},
		// xs:string accepts f's " 5 ", which the union's pattern then
		// rejects: a decoder that retries xs:int, whose whiteSpace collapses
		// it to 5, after the pattern fails accepts it.
		{kidsContent(`<a>1</a>`, ``, `<r>2</r>`, `<s>5</s>`, `<f> 5 </f>`, `<e>abc</e>`, `<anon>1</anon>`), patternValid, ""},
		// The enumeration names a string only: xs:int, first, accepts e's 5,
		// whose value no member equals; a decoder that tests the enumeration
		// only of a variant some member is of decides it.
		{kidsContent(`<a>1</a>`, ``, `<r>2</r>`, `<s>5</s>`, `<f>5</f>`, `<e>5</e>`, `<anon>1</anon>`), enumerationValid, ""},
		{kidsContent(`<a>1</a>`, ``, `<r>2</r>`, `<s>5</s>`, `<f>5</f>`, `<e>abd</e>`, `<anon>1</anon>`), enumerationValid, ""},
		{kidsContent(`<a>x</a>`, ``, `<r>2</r>`, `<s>5</s>`, `<f>5</f>`, `<e>abc</e>`, `<anon>1</anon>`), datatypeValid, ""},
		// A fourth r passes r's {max occurs} of 3.
		{kidsContent(`<a>1</a>`, ``, `<r>1</r><r>2</r><r>3</r><r>4</r>`, `<s>5</s>`, `<f>5</f>`, `<e>abc</e>`, `<anon>1</anon>`), "cvc-complex-content", ""},
	}),
	childEntryOf("held", DecodeHeld, []codec.Option{ibBranches}, []row{
		{`<c>1</c><c>true</c>`, "", `unions.Held{Sequence:[]unions.HeldSequence{unions.HeldSequence{C:1}, unions.HeldSequence{C:true}}}`},
		{`<c>maybe</c>`, datatypeValid, ""},
	}),
	childEntryOf("alt", DecodeAlt, []codec.Option{ibBranches, codec.WithBranches[Alt](AltX{}, AltY{})}, []row{
		{`<x>1</x>`, "", `unions.AltX{X:1}`},
		{`<x>false</x>`, "", `unions.AltX{X:false}`},
		{`<y>1</y>`, "", `unions.AltY{Y:"1"}`},
		{`<x>maybe</x>`, datatypeValid, ""},
	}),
	childEntryOf("slot", DecodeSlot, []codec.Option{ibBranches, codec.WithBranches[SlotChoice](SlotChoiceX{}, SlotChoiceY{})}, []row{
		{`<c>7</c><x>1</x>`, "", `unions.Slot{C:7, Choice:unions.SlotChoiceX{X:1}}`},
		{`<c>7</c><x>0 </x>`, "", `unions.Slot{C:7, Choice:unions.SlotChoiceX{X:0}}`},
		{`<c>7</c><y>z</y>`, "", `unions.Slot{C:7, Choice:unions.SlotChoiceY{Y:"z"}}`},
		{`<c>7</c><x>maybe</x>`, datatypeValid, ""},
	}),
	childEntryOf("nest", DecodeNest, []codec.Option{ibBranches, siBranches}, []row{
		{`<n><u>5</u><w>1</w><w>false</w></n>`, "", `unions.Nest{N:unions.Pair{U:"5", W:[]unions.IB{1, false}}}`},
		{`<n><u>5</u></n>`, "", `unions.Nest{N:unions.Pair{U:"5", W:[]unions.IB(nil)}}`},
		{`<n><u>5</u><w>maybe</w></n>`, datatypeValid, ""},
	}),
}

// TestDecodeChildren holds each child entry to codec.Decode on strict's
// backend over its rows, as holdRows states.
func TestDecodeChildren(t *testing.T) {
	holdRows(t, childEntries, childDocument)
}

// template is a content of the entry whose local name is local, each of whose
// %s holdTemplates replaces by a lexical.
type template struct {
	local, content string
}

// childTemplates are contents of the child entries, a lexical in one
// union-typed child of each, but nest's two, every other child valid.
var childTemplates = []template{
	{"kids", kidsContent(`<a>%s</a>`, ``, `<r>2</r>`, `<s>5</s>`, `<f>5</f>`, `<e>abc</e>`, `<anon>1</anon>`)},
	{"kids", kidsContent(`<a>1</a>`, `<o>%s</o>`, `<r>2</r>`, `<s>5</s>`, `<f>5</f>`, `<e>abc</e>`, `<anon>1</anon>`)},
	{"kids", kidsContent(`<a>1</a>`, ``, `<r>2</r><r>%s</r>`, `<s>5</s>`, `<f>5</f>`, `<e>abc</e>`, `<anon>1</anon>`)},
	{"kids", kidsContent(`<a>1</a>`, ``, `<r>2</r>`, `<s>%s</s>`, `<f>5</f>`, `<e>abc</e>`, `<anon>1</anon>`)},
	{"kids", kidsContent(`<a>1</a>`, ``, `<r>2</r>`, `<s>5</s>`, `<f>%s</f>`, `<e>abc</e>`, `<anon>1</anon>`)},
	{"kids", kidsContent(`<a>1</a>`, ``, `<r>2</r>`, `<s>5</s>`, `<f>5</f>`, `<e>%s</e>`, `<anon>1</anon>`)},
	{"kids", kidsContent(`<a>1</a>`, ``, `<r>2</r>`, `<s>5</s>`, `<f>5</f>`, `<e>abc</e>`, `<anon>%s</anon>`)},
	{"held", `<c>1</c><c>%s</c>`},
	{"alt", `<x>%s</x>`},
	{"slot", `<c>7</c><x>%s</x>`},
	{"nest", `<n><u>%s</u><w>%[1]s</w></n>`},
}

// TestChildDifferential holds every child entry to codec.Decode on strict's
// backend over every template, as holdTemplates states.
func TestChildDifferential(t *testing.T) {
	holdTemplates(t, childEntries, childTemplates, childDocument)
}

// holdTemplates holds each of templates' entry among entries to codec.Decode,
// documentOf giving its document from the entry's local name and its content,
// each %s of which is, in turn, each lexical of the package's entries' rows
// and each seed, escaped: a decided document's value is codec.Decode's.
func holdTemplates(t *testing.T, held []entry, templates []template, documentOf func(local, content string) []byte) {
	t.Helper()
	schema := parseSchema(t)
	var lexicals []string
	for _, e := range entries {
		for _, r := range e.rows {
			lexicals = append(lexicals, r.content)
		}
	}
	for _, tmpl := range templates {
		i := slices.IndexFunc(held, func(e entry) bool { return e.local == tmpl.local })
		for _, lexical := range append(lexicals, seeds...) {
			var b strings.Builder
			if err := xml.EscapeText(&b, []byte(lexical)); err != nil {
				t.Fatal(err)
			}
			held[i].check(t, schema, documentOf(tmpl.local, fmt.Sprintf(tmpl.content, b.String())))
		}
	}
}

// The outcomes use rows hold for an attribute codec.Decode charges.
const (
	useDatatypeValid    = "cvc-attribute: cvc-datatype-valid"
	usePatternValid     = "cvc-attribute: cvc-pattern-valid"
	useEnumerationValid = "cvc-attribute: cvc-enumeration-valid"
)

// useEntries are the entries of unions.xsd whose document element, or a child
// of it, has a union-typed attribute, in its order: empty content's required
// and optional uses (uses), a sequence's beside a child of the same union
// (both), a choice's (altUse), a nested type's (nestUse) and one a key's field
// selects (keyed). A row's content is useDocument's rest, and the comment
// above a row says what it guards.
var useEntries = []entry{
	childEntryOf("uses", DecodeUses, []codec.Option{ibBranches, siBranches, digitsBranches, fiveBranches, secondBranches, yearBranches, topBranches}, []row{
		// Each optional use absent, its field the nil interface. Both of IB's
		// members accept a's 1: the first, xs:int, is the ·active basic
		// member·, which a last-member choice misses.
		{`a="1"/>`, "", `unions.Uses{A:1, O:unions.IB(nil), S:unions.SI(nil), D:unions.DigitsUse(nil), F:unions.StringFiveChild(nil), E:unions.SecondOnlyChild(nil), Y:unions.YearUse(nil), Top:unions.TopUnion(nil)}`},
		// xs:string, SI's first member, accepts s's 5, which a last-member or
		// a most-specific choice gives to xs:int; SecondOnlyChild's enumeration
		// names only abc, of its second member; and the first member of u:top's
		// anonymous union is xs:boolean, which accepts 1.
		{`a=" true " o="false" s="5" d="1" f="5" e="abc" u:top="1"/>`, "", `unions.Uses{A:true, O:false, S:"5", D:1, F:"5", E:"abc", Y:unions.YearUse(nil), Top:true}`},
		{`a="1" s=" 5 " u:top="2"/>`, "", `unions.Uses{A:1, O:unions.IB(nil), S:" 5 ", D:unions.DigitsUse(nil), F:unions.StringFiveChild(nil), E:unions.SecondOnlyChild(nil), Y:unions.YearUse(nil), Top:2}`},
		// The required a is absent.
		{`o="1"/>`, "cvc-complex-type", ""},
		{`a="x"/>`, useDatatypeValid, ""},
		{`a="1" o="x"/>`, useDatatypeValid, ""},
		// The union's pattern rejects true, which its boolean member accepts.
		{`a="1" d="true"/>`, usePatternValid, ""},
		// xs:string accepts " 5 ", which the union's pattern then rejects: a
		// decoder that retries xs:int, whose whiteSpace collapses it to 5,
		// after the pattern fails accepts it.
		{`a="1" f=" 5 "/>`, usePatternValid, ""},
		// The enumeration names a string only: xs:int, first, accepts 5, whose
		// value no member equals; a decoder that tests the enumeration only of a
		// variant some member is of decides it.
		{`a="1" e="5"/>`, useEnumerationValid, ""},
		{`a="1" e="abd"/>`, useEnumerationValid, ""},
		// xs:gYear, first, accepts 2000, whose value no member equals, the
		// member 2000.0 being a decimal: a decoder that moves on to xs:decimal
		// after the enumeration fails accepts it.
		{`a="1" y="2000"/>`, useEnumerationValid, ""},
		{`a="1" y="2000.0"/>`, "", `unions.Uses{A:1, O:unions.IB(nil), S:unions.SI(nil), D:unions.DigitsUse(nil), F:unions.StringFiveChild(nil), E:unions.SecondOnlyChild(nil), Y:unions.YearUseDecimal{a:big.Int{neg:false, abs:big.nat{0x7d0}}, b:big.Int{neg:false, abs:big.nat{0x1}}}, Top:unions.TopUnion(nil)}`},
	}),
	childEntryOf("both", DecodeBoth, []codec.Option{ibBranches}, []row{
		{`a="1"><c>1</c><c>true</c></both>`, "", `unions.Both{C:[]unions.IB{1, true}, A:1}`},
		{`><c>1</c></both>`, "", `unions.Both{C:[]unions.IB{1}, A:unions.IB(nil)}`},
		{`a="x"><c>1</c></both>`, useDatatypeValid, ""},
	}),
	childEntryOf("altUse", DecodeAltUse, []codec.Option{ibBranches, codec.WithBranches[AltUseChoice](AltUseChoiceX{}, AltUseChoiceY{})}, []row{
		{`a="false"><x>1</x></altUse>`, "", `unions.AltUse{Choice:unions.AltUseChoiceX{X:1}, A:false}`},
		{`><y>1</y></altUse>`, "", `unions.AltUse{Choice:unions.AltUseChoiceY{Y:"1"}, A:unions.IB(nil)}`},
		{`a="x"><x>1</x></altUse>`, useDatatypeValid, ""},
	}),
	childEntryOf("nestUse", DecodeNestUse, []codec.Option{ibBranches, siBranches}, []row{
		{`><n r="5" o="1"/><n r=" 5 "/></nestUse>`, "", `unions.NestUse{N:[]unions.Tagged{unions.Tagged{R:"5", O:1}, unions.Tagged{R:" 5 ", O:unions.IB(nil)}}}`},
		{`><n o="1"/></nestUse>`, "cvc-complex-type", ""},
		{`><n r="5" o="x"/></nestUse>`, useDatatypeValid, ""},
	}),
	childEntryOf("keyed", DecodeKeyed, []codec.Option{ibBranches}, []row{
		{`a="1"/>`, "", `unions.Keyed{A:1}`},
		// The key's field selects no node: undecided, and charged.
		{`/>`, "cvc-identity-constraint", ""},
	}),
}

// TestDecodeUses holds each use entry to codec.Decode on strict's backend over
// its rows, as holdRows states.
func TestDecodeUses(t *testing.T) {
	holdRows(t, useEntries, useDocument)
}

// useTemplates are contents of the use entries, a lexical in one union-typed
// attribute of each, but nestUse's two, every other attribute valid.
var useTemplates = []template{
	{"uses", `a="%s"/>`},
	{"uses", `a="1" o="%s"/>`},
	{"uses", `a="1" s="%s"/>`},
	{"uses", `a="1" d="%s"/>`},
	{"uses", `a="1" f="%s"/>`},
	{"uses", `a="1" e="%s"/>`},
	{"uses", `a="1" y="%s"/>`},
	{"uses", `a="1" u:top="%s"/>`},
	{"both", `a="%s"><c>1</c></both>`},
	{"altUse", `a="%s"><x>1</x></altUse>`},
	{"nestUse", `><n r="%s"/><n r="1" o="%[1]s"/></nestUse>`},
	{"keyed", `a="%s"/>`},
}

// TestUseDifferential holds every use entry to codec.Decode on strict's
// backend over every template, as holdTemplates states.
func TestUseDifferential(t *testing.T) {
	holdTemplates(t, useEntries, useTemplates, useDocument)
}
