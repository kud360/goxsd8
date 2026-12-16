package unions

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"math/big"
	"reflect"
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
// that violation's cause where it is cvc-type and its cause an *xsderr.Error,
// and the text of any other error.
func codecOutcome(err error) string {
	violations := codec.ViolationsOf(err)
	switch {
	case err == nil:
		return ""
	case len(violations) > 0:
		var inner *xsderr.Error
		if violations[0].Rule == typeRule && errors.As(violations[0].Err, &inner) {
			return string(typeRule) + ": " + string(inner.Rule)
		}
		return string(violations[0].Rule)
	}
	return err.Error()
}

// shown names v, a variant DecodeN returned, by its Go type and its value:
// a big.Int's or a big.Rat's as its String method prints it, a datatype
// struct's not at all, since its pointer fields print as addresses, and any
// other's quoted as fmt prints it.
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
	case MixedUnionDate, MixedUnionDateTimeStamp, MixedUnionDuration, YearOrDecimalUnionGYear:
		return name
	}
	return fmt.Sprintf("%s %q", name, fmt.Sprint(v))
}

// row is one document content an entry is held to: codec, codecOutcome of
// codec.Decode's error on it, and want, shown of the value DecodeN returns,
// "" where it leaves the document undecided.
type row struct {
	content, codec, want string
}

// entry is one element's DecodeN under test: the local name of its document
// element, its rows, and check, which holds DecodeN to codec.Decode on doc,
// called with branches, and returns shown of DecodeN's value, "" where it
// decides nothing, and codecOutcome of codec.Decode's error.
type entry struct {
	local string
	rows  []row
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (got, outcome string)
}

// entryOf is the entry of decode, the DecodeN of N, whose union's variants
// branches gives in basic-member order, as the package doc of codegen states
// codec.Decode needs: a nil error of decode must come with a value
// reflect.DeepEqual to the one codec.Decode returns, with a nil error, and any
// other error must wrap errors.ErrUnsupported and come with N's zero value.
func entryOf[N any](local string, decode func([]byte) (N, error), branches codec.Option, rows []row) entry {
	return entry{local, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (string, string) {
		t.Helper()
		got, err := decode(doc)
		want, cerr := codec.Decode[N](schema, strict.New(), doc, branches)
		if err != nil {
			if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, *new(N)) {
				t.Errorf("%s: DecodeN returns (%#v, %v), want its zero value and an error wrapping errors.ErrUnsupported", doc, got, err)
			}
			return "", codecOutcome(cerr)
		}
		if cerr != nil || !reflect.DeepEqual(got, *want) {
			t.Errorf("%s: DecodeN decides %#v, codec.Decode gives (%v, %v)", doc, got, want, cerr)
		}
		return shown(got), codecOutcome(cerr)
	}}
}

// The outcomes rows hold for a lexical codec.Decode charges.
const (
	datatypeValid    = "cvc-type: cvc-datatype-valid"
	patternValid     = "cvc-type: cvc-pattern-valid"
	enumerationValid = "cvc-type: cvc-enumeration-valid"
)

// entries are the entries of unions.xsd, in its order. Each row's comment
// says what it guards.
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
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// rows: each row's codec outcome is codec.Decode's, and DecodeN decides the
// row's value, or leaves it undecided, as the row says.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for _, r := range e.rows {
			got, outcome := e.check(t, schema, document(t, e.local, r.content))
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
