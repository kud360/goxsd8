package precisions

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

// options are the codec.Options the entry contract package codegen's doc
// states under "The Emitter seam" names for this package's types: the arms of
// PrecisionDecimal, the branches of either's, atLeast's and among's unions and
// those of pick's and nest's choices.
var options = []codec.Option{
	codec.WithPrecisionDecimalArms[PrecisionDecimalValue](PrecisionDecimalValueNumerical{}, PrecisionDecimalValuePositiveInfinity{}, PrecisionDecimalValueNegativeInfinity{}, PrecisionDecimalValueNotANumber{}),
	codec.WithBranches[EitherUnion](EitherUnionPrecisionDecimal{}, EitherUnionBoolean(false)),
	codec.WithBranches[AtLeastUnion](AtLeastUnionPrecisionDecimal{}, AtLeastUnionBoolean(false)),
	codec.WithBranches[AmongUnion](AmongUnionDate{}, AmongUnionPrecisionDecimal{}),
	codec.WithBranches[Pick](PickD{}, PickB{}),
	codec.WithBranches[NestChoice](NestChoiceD{}, NestChoiceB{}),
}

// parseSchema parses this package's precisions.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("precisions.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// codecOutcome names err, codec.Decode's error: "" for none, "decline" for a
// *codec.DeclineError, the Rule of its first violation for a charged
// instance, followed by ": " and the Rule of that violation's cause where it
// is cvc-type and its cause an *xsderr.Error, and the text of any other error.
func codecOutcome(err error) string {
	var decline *codec.DeclineError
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

// escaped is lexical with each character XML escapes escaped.
func escaped(t testing.TB, lexical string) string {
	t.Helper()
	var b bytes.Buffer
	if err := xml.EscapeText(&b, []byte(lexical)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// element is one top-level element of precisions.xsd.
type element struct {
	local string
	// check fails unless DecodeN keeps on doc both arms of the entry
	// contract, a decided document's value compared with codec.Decode's by
	// reflect.DeepEqual, and reports whether DecodeN decided doc and
	// codecOutcome of codec.Decode's error on it.
	check func(t testing.TB, schema *xsd.Schema, doc string) (decided bool, outcome string)
	// decode is fastOutcome of decodeN's error on lexical, nil for an element
	// of no decodeN.
	decode func(lexical string) string
}

// elementOf is the element local, whose type is N, whose DecodeN is entry and
// whose decodeN is decode, nil where it has none.
func elementOf[N any](local string, decode, entry func([]byte) (N, error)) element {
	el := element{local: local, check: func(t testing.TB, schema *xsd.Schema, doc string) (bool, string) {
		t.Helper()
		want, cerr := codec.Decode[N](schema, strict.New(), []byte(doc), options...)
		got, err := entry([]byte(doc))
		if err != nil {
			if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, *new(N)) {
				t.Errorf("%s: DecodeN = (%#v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, err)
			}
			if _, charged := xsderr.RuleOf(err); charged {
				t.Errorf("%s: DecodeN's error %v carries a rule, where it is no verdict", doc, err)
			}
			return false, codecOutcome(cerr)
		}
		if cerr != nil || !reflect.DeepEqual(got, *want) {
			t.Errorf("%s: DecodeN decides %#v, codec.Decode gives (%#v, %v)", doc, got, want, cerr)
		}
		return true, codecOutcome(cerr)
	}}
	if decode != nil {
		el.decode = func(lexical string) string {
			_, err := decode([]byte(lexical))
			return fastOutcome(err)
		}
	}
	return el
}

// The elements of precisions.xsd.
var (
	amount       = elementOf("amount", decodeAmount, DecodeAmount)
	cents        = elementOf("cents", decodeCents, DecodeCents)
	amounts      = elementOf("amounts", decodeAmounts, DecodeAmounts)
	atMostTwo    = elementOf("atMostTwo", decodeAtMostTwo, DecodeAtMostTwo)
	either       = elementOf("either", decodeEither, DecodeEither)
	pick         = elementOf("pick", nil, DecodePick)
	row          = elementOf("row", nil, DecodeRow)
	refs         = elementOf("refs", nil, DecodeRefs)
	nest         = elementOf("nest", nil, DecodeNest)
	wrap         = elementOf("wrap", nil, DecodeWrap)
	open         = elementOf("open", nil, DecodeOpen)
	notNumber    = elementOf("notNumber", decodeNotNumber, DecodeNotNumber)
	nought       = elementOf("nought", decodeNought, DecodeNought)
	three        = elementOf("three", decodeThree, DecodeThree)
	several      = elementOf("several", decodeSeveral, DecodeSeveral)
	scaleTwo     = elementOf("scaleTwo", decodeScaleTwo, DecodeScaleTwo)
	whole        = elementOf("whole", decodeWhole, DecodeWhole)
	tens         = elementOf("tens", decodeTens, DecodeTens)
	wide         = elementOf("wide", decodeWide, DecodeWide)
	digitsOne    = elementOf("digitsOne", decodeDigitsOne, DecodeDigitsOne)
	digitsTwo    = elementOf("digitsTwo", decodeDigitsTwo, DecodeDigitsTwo)
	fromHundred  = elementOf("fromHundred", decodeFromHundred, DecodeFromHundred)
	overHundred  = elementOf("overHundred", decodeOverHundred, DecodeOverHundred)
	toHundred    = elementOf("toHundred", decodeToHundred, DecodeToHundred)
	underHundred = elementOf("underHundred", decodeUnderHundred, DecodeUnderHundred)
	fromLeast    = elementOf("fromLeast", decodeFromLeast, DecodeFromLeast)
	overLeast    = elementOf("overLeast", decodeOverLeast, DecodeOverLeast)
	toMost       = elementOf("toMost", decodeToMost, DecodeToMost)
	underMost    = elementOf("underMost", decodeUnderMost, DecodeUnderMost)
	fromDebt     = elementOf("fromDebt", decodeFromDebt, DecodeFromDebt)
	overNought   = elementOf("overNought", decodeOverNought, DecodeOverNought)
	price        = elementOf("price", decodePrice, DecodePrice)
	offer        = elementOf("offer", decodeOffer, DecodeOffer)
	atLeast      = elementOf("atLeast", decodeAtLeast, DecodeAtLeast)
	among        = elementOf("among", decodeAmong, DecodeAmong)
	scaled       = elementOf("scaled", decodeScaled, DecodeScaled)
)

// sites are the documents holding one lexical, L in each, at a site the
// admission of xs:precisionDecimal opens: the root, a list's item, a
// maxLength list's, a union's content, a choice's branch, a child occurring
// once, one optional and one repeated, an <element ref> of each occurrence, an
// attribute use required and one optional, a nested type's child and attribute
// use, a nested choice's alternative, and a match of a strict wildcard and of a
// strict {attribute wildcard}.
var sites = []struct {
	name, doc string
	el        element
}{
	{"root", `<amount xmlns="urn:precisions">L</amount>`, amount},
	{"list item", `<amounts xmlns="urn:precisions">1 L 2</amounts>`, amounts},
	{"maxLength list item", `<atMostTwo xmlns="urn:precisions">L 1.0</atMostTwo>`, atMostTwo},
	{"union", `<either xmlns="urn:precisions">L</either>`, either},
	{"choice branch", `<pick xmlns="urn:precisions"><d>L</d></pick>`, pick},
	{"child", `<row xmlns="urn:precisions" must="1"><one>L</one></row>`, row},
	{"optional child", `<row xmlns="urn:precisions" must="1"><one>1</one><some>L</some></row>`, row},
	{"repeated child", `<row xmlns="urn:precisions" must="1"><one>1</one><many>2</many><many>L</many></row>`, row},
	{"required attribute", `<row xmlns="urn:precisions" must="L"><one>1</one></row>`, row},
	{"optional attribute", `<row xmlns="urn:precisions" must="1" may="L"><one>1</one></row>`, row},
	{"ref", `<refs xmlns="urn:precisions"><amount>L</amount></refs>`, refs},
	{"optional ref", `<refs xmlns="urn:precisions"><amount>1</amount><total>L</total></refs>`, refs},
	{"repeated ref", `<refs xmlns="urn:precisions"><amount>1</amount><rate>2</rate><rate>L</rate></refs>`, refs},
	{"nested type's child", `<nest xmlns="urn:precisions"><in><d>L</d></in><b>1</b></nest>`, nest},
	{"nested type's attribute", `<nest xmlns="urn:precisions"><in a="L"><d>1</d></in><b>1</b></nest>`, nest},
	{"nested choice's alternative", `<nest xmlns="urn:precisions"><in><d>1</d></in><d>L</d></nest>`, nest},
	{"wildcard match", `<wrap xmlns="urn:precisions"><amount>L</amount></wrap>`, wrap},
	{"attribute wildcard match", `<open xmlns="urn:precisions" xmlns:p="urn:precisions" p:size="L"/>`, open},
}

// triple names v as its three properties (sec-vs-pD): ·numericalValue·'s
// significand, ·scale· and ·sign·, or its special value.
func triple(v PrecisionDecimalValue) string {
	switch v := v.(type) {
	case PrecisionDecimalValueNumerical:
		sign := "positive"
		if v.Negative {
			sign = "negative"
		}
		return fmt.Sprintf("%s scale %s %s", v.Coefficient.String(), v.Scale.String(), sign)
	case PrecisionDecimalValuePositiveInfinity:
		return "positiveInfinity"
	case PrecisionDecimalValueNegativeInfinity:
		return "negativeInfinity"
	case PrecisionDecimalValueNotANumber:
		return "notANumber"
	}
	return fmt.Sprintf("%#v", v)
}

// valueRows are lexicals of xs:precisionDecimal and the value each denotes
// (f-precDecLexmap), as triple names it, "" where the lexical is outside the
// lexical space (pD-lexical-mapping): a value is a triple, so rows whose
// triples differ are two values though the datatype's equality joins them.
var valueRows = []struct{ lexical, triple string }{
	{"3", "3 scale 0 positive"},
	{"3.00", "300 scale 2 positive"},
	// No numeral is retained: 03.00 and 3.00 are one value.
	{"03.00", "300 scale 2 positive"},
	{"+3", "3 scale 0 positive"},
	{"3.", "3 scale 0 positive"},
	{".3", "3 scale 1 positive"},
	{"-1.50", "150 scale 2 negative"},
	{"0", "0 scale 0 positive"},
	{"-0", "0 scale 0 negative"},
	{"0.00", "0 scale 2 positive"},
	{"3.0e2", "30 scale -1 positive"},
	{"30e1", "30 scale -1 positive"},
	{"30E+1", "30 scale -1 positive"},
	{"30E-1", "30 scale 1 positive"},
	{"1e-0", "1 scale 0 positive"},
	{" \t3\n", "3 scale 0 positive"},
	// Materialising 10^·scale· does not answer this row in a minute.
	{"1E1000000000", "1 scale -1000000000 positive"},
	// Reading the exponent into an int64 fails this row and the next.
	{"1E99999999999999999999", "1 scale -99999999999999999999 positive"},
	{"1E-99999999999999999999", "1 scale 99999999999999999999 positive"},
	{"123456789012345678901234567890.5", "1234567890123456789012345678905 scale 1 positive"},
	{"INF", "positiveInfinity"},
	{"+INF", "positiveInfinity"},
	{"-INF", "negativeInfinity"},
	{"NaN", "notANumber"},
	{"+NaN", ""},
	{"-NaN", ""},
	{"INFINITY", ""},
	{"inf", ""},
	{"nan", ""},
	{"", ""},
	{"+", ""},
	{".", ""},
	{"-.", ""},
	{"e1", ""},
	{".e1", ""},
	{"1e", ""},
	{"1e+", ""},
	{"1e1.0", ""},
	{"1e1e1", ""},
	{"1.2.3", ""},
	{"--1", ""},
	{"+-1", ""},
	{"1 2", ""},
	{"1_0", ""},
	{"0x1", ""},
	{"\u0661", ""},
	{"INFe1", ""},
}

// TestDecode compares, on each of valueRows, decodeAmount's value with the
// row's, its outcome with codec.Decode's, and, with the lexical at each of
// sites, that element's DecodeN with codec.Decode: DecodeN decides exactly the
// documents codec.Decode accepts, and codec.Decode accepts exactly those whose
// lexical has a value, but at a list, where 1 2 is two items and the empty
// lexical none.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, r := range valueRows {
		v, err := decodeAmount([]byte(r.lexical))
		if r.triple == "" && (err == nil || !reflect.DeepEqual(v, Amount{})) {
			t.Errorf("decodeAmount(%q) = (%s, %v), want the zero value and a rejection", r.lexical, triple(v.Value), err)
		}
		if r.triple != "" && (err != nil || triple(v.Value) != r.triple) {
			t.Errorf("decodeAmount(%q) = (%s, %v), want %s", r.lexical, triple(v.Value), err, r.triple)
		}
		want := ""
		if r.triple == "" {
			want = string(typeRule) + ": cvc-datatype-valid"
		}
		for _, s := range sites {
			doc := strings.Replace(s.doc, "L", escaped(t, r.lexical), 1)
			decided, outcome := s.el.check(t, schema, doc)
			if decided != (outcome == "") {
				t.Errorf("%s: DecodeN decides it: %v, where codec.Decode's outcome is %q", doc, decided, outcome)
			}
			items := s.el.local == "amounts" || s.el.local == "atMostTwo"
			if !items && decided != (r.triple != "") {
				t.Errorf("%s: DecodeN decides it: %v, want %v", doc, decided, r.triple != "")
			}
			if s.name == "root" && (outcome != want || amount.decode(r.lexical) != want) {
				t.Errorf("%s: codec.Decode's outcome is %q and decodeAmount's %q, want %q", doc, outcome, amount.decode(r.lexical), want)
			}
		}
	}
}

// stagedRow is a lexical of el and codec.Decode's outcome on it.
type stagedRow struct {
	el               element
	lexical, outcome string
}

// stagedRows are lexicals of the roots whose chain is more than the Emitter's
// function, and codec.Decode's outcome on each: cents' pattern, tested against
// the collapsed lexical and ahead of the function (cvc-pattern-valid), the two
// lists' items and atMostTwo's maxLength, and either's union, whose first basic
// member accepting a lexical is its active one.
var stagedRows = []stagedRow{
	{cents, "3.00", ""},
	{cents, " -12.50\n", ""},
	{cents, "3", "cvc-type: cvc-pattern-valid"},
	// One value with 3.00: matching the pattern against the value's canonical
	// form, not against the lexical, accepts it.
	{cents, "300E-2", "cvc-type: cvc-pattern-valid"},
	{cents, "NaN", "cvc-type: cvc-pattern-valid"},
	// Rejected by both stages: the pattern's rule is charged.
	{cents, "x", "cvc-type: cvc-pattern-valid"},
	// Accepted by the pattern, whose \d is any decimal digit, and rejected by
	// the function.
	{cents, "\u0663.00", "cvc-type: cvc-datatype-valid"},
	{amounts, "", ""},
	{amounts, " 3  3.00\tINF NaN ", ""},
	{amounts, "1 +NaN", "cvc-type: cvc-datatype-valid"},
	{atMostTwo, "1 1.0", ""},
	{atMostTwo, "1 1.0 1.00", "cvc-type: cvc-maxLength-valid"},
	{either, "1", ""},
	{either, "true", ""},
	{either, "maybe", "cvc-type: cvc-datatype-valid"},
}

// Outcomes of facetRows: the rule each facet's stage charges.
const (
	datatype     = "cvc-type: cvc-datatype-valid"
	pattern      = "cvc-type: cvc-pattern-valid"
	enumeration  = "cvc-type: cvc-enumeration-valid"
	totalDigits  = "cvc-type: cvc-totalDigits-valid"
	minScale     = "cvc-type: cvc-minScale-valid"
	maxScale     = "cvc-type: cvc-maxScale-valid"
	minInclusive = "cvc-type: cvc-minInclusive-valid"
	minExclusive = "cvc-type: cvc-minExclusive-valid"
	maxInclusive = "cvc-type: cvc-maxInclusive-valid"
	maxExclusive = "cvc-type: cvc-maxExclusive-valid"
)

// facetRows are lexicals of the roots whose types have the facets a stage tests
// after the Emitter's function, and codec.Decode's outcome on each.
var facetRows = []stagedRow{
	// NaN is identical to the member NaN and equal to no value: an enumeration
	// stage of equality alone fails this row and among's of NaN.
	{notNumber, "NaN", ""},
	{notNumber, "0", enumeration},
	{notNumber, "INF", enumeration},
	// An enumeration stage of identity alone fails each valid row whose value
	// has another ·scale· or ·sign· than the member it equals.
	{nought, "-0.00", ""},
	{nought, "0E5", ""},
	{nought, "1E-99999999999999999999", enumeration},
	{nought, "NaN", enumeration},
	{three, "3.00", ""},
	{three, "0.3E1", ""},
	{three, "3.01", enumeration},
	{three, "-3", enumeration},
	{three, "30", enumeration},
	{several, "-1.5", ""},
	{several, "1000.0", ""},
	{several, "INF", ""},
	{several, "-INF", enumeration},
	{several, "1.5", enumeration},
	{several, "NaN", enumeration},
	{scaleTwo, "3.00", ""},
	{scaleTwo, "0.00", ""},
	{scaleTwo, "INF", ""},
	{scaleTwo, "-INF", ""},
	{scaleTwo, "NaN", ""},
	{scaleTwo, "3", minScale},
	// A zero has a scale: a stage passing it as a totalDigits one does decides
	// this row and whole's 0.0.
	{scaleTwo, "0", minScale},
	// An int64 ·scale· wraps this one to 0.
	{scaleTwo, "1E-18446744073709551616", ""},
	{whole, "3.0e2", ""},
	{whole, "INF", ""},
	{whole, "NaN", ""},
	{whole, "3.0", maxScale},
	{whole, "0.0", maxScale},
	// An int64 ·scale· wraps to 0 and decides this row.
	{whole, "1E-18446744073709551616", maxScale},
	{tens, "3e1", ""},
	{tens, "INF", ""},
	{tens, "3", maxScale},
	{wide, "1E-18446744073709551616", ""},
	{wide, "1E-18446744073709551617", maxScale},
	{digitsOne, "5", ""},
	// One digit, log10(0.05) div 1 being -2: a div that truncates counts two.
	{digitsOne, "0.05", ""},
	{digitsOne, "0.50", totalDigits},
	{digitsTwo, "30", ""},
	{digitsTwo, "3.0e2", ""},
	{digitsTwo, "0.000", ""},
	{digitsTwo, "INF", ""},
	{digitsTwo, "-INF", ""},
	{digitsTwo, "NaN", ""},
	// A count that strips trailing zeros fails these two, digitsOne's 0.50 and
	// price's 100.500.
	{digitsTwo, "3.00", totalDigits},
	{digitsTwo, "300", totalDigits},
	// Each bound at 100: at it, by another scale, inside it, outside it in the
	// digits alone and in the power of ten, and at the special values. Reading
	// NaN as equal decides the NaN row of each inclusive bound, ordering it
	// above every value that of each lower bound, and below, that of each upper
	// one.
	{fromHundred, "100", ""},
	{fromHundred, "1E2", ""},
	{fromHundred, "100.01", ""},
	{fromHundred, "99.99", minInclusive},
	{fromHundred, "-1000", minInclusive},
	{fromHundred, "0", minInclusive},
	{fromHundred, "INF", ""},
	{fromHundred, "-INF", minInclusive},
	{fromHundred, "NaN", minInclusive},
	// Materialising 10^-·scale· does not finish the first row, and an int64
	// exponent wraps the second's to 0.
	{fromHundred, "1E1000000000", ""},
	{fromHundred, "1E18446744073709551616", ""},
	{fromHundred, "1E-1000000000", minInclusive},
	{overHundred, "100.00", minExclusive},
	{overHundred, "100.01", ""},
	{overHundred, "99.99", minExclusive},
	{overHundred, "INF", ""},
	{overHundred, "-INF", minExclusive},
	{overHundred, "NaN", minExclusive},
	{toHundred, "100.00", ""},
	{toHundred, "99.99", ""},
	{toHundred, "100.01", maxInclusive},
	{toHundred, "INF", maxInclusive},
	{toHundred, "-INF", ""},
	{toHundred, "NaN", maxInclusive},
	{toHundred, "1E18446744073709551616", maxInclusive},
	{toHundred, "-1E18446744073709551616", ""},
	{underHundred, "1E2", maxExclusive},
	{underHundred, "99.99", ""},
	{underHundred, "100.01", maxExclusive},
	{underHundred, "INF", maxExclusive},
	{underHundred, "-INF", ""},
	{underHundred, "NaN", maxExclusive},
	{fromLeast, "-INF", ""},
	{fromLeast, "-1E18446744073709551616", ""},
	{fromLeast, "NaN", minInclusive},
	{overLeast, "-INF", minExclusive},
	{overLeast, "-1E18446744073709551616", ""},
	{overLeast, "NaN", minExclusive},
	{toMost, "INF", ""},
	{toMost, "1E18446744073709551616", ""},
	{toMost, "NaN", maxInclusive},
	{underMost, "1", ""},
	{underMost, "INF", maxExclusive},
	{underMost, "NaN", maxExclusive},
	// Two negative values order against their magnitudes.
	{fromDebt, "-1.50", ""},
	{fromDebt, "-1.49", ""},
	{fromDebt, "-0.1", ""},
	{fromDebt, "0", ""},
	{fromDebt, "-1.51", minInclusive},
	{fromDebt, "-15", minInclusive},
	// Both zeros equal the {value} 0, whatever their ·sign· and ·scale·.
	{overNought, "-0.00", minExclusive},
	{overNought, "0E5", minExclusive},
	{overNought, "1E-99999999999999999999", ""},
	{overNought, "-1E-99999999999999999999", minExclusive},
	// price is charged the first facet of its {facets} it fails.
	{price, "12.50", ""},
	{price, "1.0", ""},
	{price, "125E-1", pattern},
	{price, "x", datatype},
	{price, "100.500", totalDigits},
	{price, "500", minScale},
	{price, "0.123", maxScale},
	{price, "0.5", minInclusive},
	{price, "100.0", maxExclusive},
	{price, "NaN", minInclusive},
	// offer has price's facets and an enumeration of its own.
	{offer, "1.5", ""},
	{offer, "20.0", ""},
	{offer, "20.01", enumeration},
	{offer, "20", minScale},
	// A value the first member's minInclusive rejects is the second's.
	{atLeast, "2.0", ""},
	{atLeast, "1", ""},
	{atLeast, "1.0", datatype},
	{among, "3.50", ""},
	{among, "NaN", ""},
	{among, "3.51", enumeration},
	{among, "3", enumeration},
	{among, "2020-01-02", enumeration},
	{scaled, "3.00 0.125 INF", ""},
	{scaled, "3.00 3", minScale},
}

// TestFacets compares, on each of facetRows, decodeN's outcome, codec.Decode's
// and the row's, and DecodeN's value with codec.Decode's; and then the first two,
// and that value, on each pair of a root of facetRows and a lexical of facetRows
// or valueRows.
func TestFacets(t *testing.T) {
	schema := parseSchema(t)
	checkRows(t, schema, facetRows)
	var elements []element
	var lexicals []string
	for _, r := range facetRows {
		if !slices.ContainsFunc(elements, func(e element) bool { return e.local == r.el.local }) {
			elements = append(elements, r.el)
		}
		lexicals = append(lexicals, r.lexical)
	}
	for _, r := range valueRows {
		lexicals = append(lexicals, r.lexical)
	}
	for _, el := range elements {
		for _, lexical := range lexicals {
			doc := document(t, el, lexical)
			decided, outcome := el.check(t, schema, doc)
			if fast := el.decode(lexical); fast != outcome || decided != (outcome == "") {
				t.Errorf("%s: codec.Decode's outcome is %q, decodeN's %q and DecodeN decides it: %v", doc, outcome, fast, decided)
			}
		}
	}
}

// TestUnionBoundMember pins the member 1 is a value of in atLeast's union,
// which TestFacets compares with codec.Decode's alone: xs:boolean's, its first
// member's minInclusive 2 rejecting it.
func TestUnionBoundMember(t *testing.T) {
	if v, err := decodeAtLeast([]byte("1")); err != nil || !reflect.DeepEqual(v, AtLeast(AtLeastUnionBoolean(true))) {
		t.Errorf("decodeAtLeast(1) = (%#v, %v), want AtLeastUnionBoolean(true)", v, err)
	}
}

// document is the document whose element, el, holds lexical.
func document(t testing.TB, el element, lexical string) string {
	t.Helper()
	return "<" + el.local + ` xmlns="urn:precisions">` + escaped(t, lexical) + "</" + el.local + ">"
}

// TestStages compares, on each of stagedRows, decodeN's outcome, codec.Decode's
// and the row's, and DecodeN's value with codec.Decode's.
func TestStages(t *testing.T) {
	checkRows(t, parseSchema(t), stagedRows)
}

// checkRows compares, on each of rows, decodeN's outcome, codec.Decode's and
// the row's, and DecodeN's value with codec.Decode's.
func checkRows(t *testing.T, schema *xsd.Schema, rows []stagedRow) {
	t.Helper()
	for _, r := range rows {
		doc := document(t, r.el, r.lexical)
		decided, outcome := r.el.check(t, schema, doc)
		if fast := r.el.decode(r.lexical); outcome != r.outcome || fast != r.outcome {
			t.Errorf("%s: codec.Decode's outcome is %q and decodeN's %q, want %q", doc, outcome, fast, r.outcome)
		}
		if decided != (r.outcome == "") {
			t.Errorf("%s: DecodeN decides it: %v, want %v", doc, decided, r.outcome == "")
		}
	}
}

// TestDifferential compares DecodeAmount and decodeAmount with codec.Decode on
// every string of up to five of the tokens the lexical space's grammar is
// written in (pD-lexical-mapping).
func TestDifferential(t *testing.T) {
	schema := parseSchema(t)
	tokens := []string{"1", "0", ".", "e", "+", "-", "INF", "NaN"}
	valid := 0
	lexicals := []string{""}
	for range 5 {
		var longer []string
		for _, l := range lexicals {
			for _, token := range tokens {
				longer = append(longer, l+token)
			}
		}
		for _, l := range longer {
			decided, outcome := amount.check(t, schema, `<amount xmlns="urn:precisions">`+l+`</amount>`)
			if fast := amount.decode(l); fast != outcome || decided != (outcome == "") {
				t.Errorf("%q: codec.Decode's outcome is %q, decodeAmount's %q and DecodeAmount decides it: %v", l, outcome, fast, decided)
			}
			if decided {
				valid++
			}
		}
		lexicals = longer
	}
	if valid == 0 {
		t.Error("no lexical was decided")
	}
}
