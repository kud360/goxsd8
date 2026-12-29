package durations

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// typeRule is cvc-type (Structures §3.3.4.4), the rule codec.Decode charges a
// rejected lexical to, its cause the rule the lexical failed (clause 3.1.3).
const typeRule xsderr.Rule = "cvc-type"

// parseSchema parses this package's durations.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("durations.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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
	fmt.Fprintf(&b, `<%s xmlns="urn:durations">`, local)
	if err := xml.EscapeText(&b, []byte(lexical)); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(&b, `</%s>`, local)
	return b.Bytes()
}

// codecOutcome names err, codec.Decode's error: "" for none, "decline" for a
// *codec.DeclineError, the Rule of its first violation for a charged
// instance, followed by ": " and the Rule of that violation's cause where
// that is an *xsderr.Error, the Rule of an *xsderr.Error for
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
		if errors.As(violations[0].Err, &inner) {
			return string(violations[0].Rule) + ": " + string(inner.Rule)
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

// element is one simple-type top-level element of durations.xsd, or span,
// whose decode is nil.
type element struct {
	local string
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

// elementOf is the element local, whose type is N, whose DecodeN is entry and
// whose decodeN is decode, nil for span.
func elementOf[N any](local string, decode, entry func([]byte) (N, error)) element {
	el := element{
		local: local,
		check: func(t testing.TB, schema *xsd.Schema, doc []byte) bool {
			t.Helper()
			return checkEntry(t, schema, local, entry, doc)
		},
		outcome: func(schema *xsd.Schema, doc []byte) string {
			_, err := codec.Decode[N](schema, strict.New(), doc)
			return codecOutcome(err)
		},
		decoded: func(schema *xsd.Schema, doc []byte) (any, string) {
			v, err := codec.Decode[N](schema, strict.New(), doc)
			if err != nil {
				return nil, codecOutcome(err)
			}
			return *v, ""
		},
	}
	if decode != nil {
		el.decode = func(lexical string) (any, string) {
			v, err := decode([]byte(lexical))
			if err != nil {
				return nil, fastOutcome(err)
			}
			return v, ""
		}
	}
	return el
}

// elements are durations.xsd's simple-type top-level elements, in document
// order.
var elements = []element{
	elementOf("period", decodePeriod, DecodePeriod),
	elementOf("collapsed", decodeCollapsed, DecodeCollapsed),
	elementOf("yearly", decodeYearly, DecodeYearly),
	elementOf("durations", decodeDurations, DecodeDurations),
	elementOf("capped", decodeCapped, DecodeCapped),
	elementOf("floored", decodeFloored, DecodeFloored),
	elementOf("atMost", decodeAtMost, DecodeAtMost),
	elementOf("under", decodeUnder, DecodeUnder),
	elementOf("over", decodeOver, DecodeOver),
	elementOf("ranged", decodeRanged, DecodeRanged),
	elementOf("chosen", decodeChosen, DecodeChosen),
	elementOf("chosenSpans", decodeChosenSpans, DecodeChosenSpans),
	elementOf("months", decodeMonths, DecodeMonths),
	elementOf("notice", decodeNotice, DecodeNotice),
	elementOf("tenure", decodeTenure, DecodeTenure),
	elementOf("notices", decodeNotices, DecodeNotices),
	elementOf("tenures", decodeTenures, DecodeTenures),
	elementOf("dayless", decodeDayless, DecodeDayless),
	elementOf("yearsOnly", decodeYearsOnly, DecodeYearsOnly),
	elementOf("daily", decodeDaily, DecodeDaily),
	elementOf("annual", decodeAnnual, DecodeAnnual),
	elementOf("shift", decodeShift, DecodeShift),
	elementOf("openShift", decodeOpenShift, DecodeOpenShift),
	elementOf("service", decodeService, DecodeService),
	elementOf("yearAtMost", decodeYearAtMost, DecodeYearAtMost),
	elementOf("clocked", decodeClocked, DecodeClocked),
	elementOf("monthsOver", decodeMonthsOver, DecodeMonthsOver),
	elementOf("dayPair", decodeDayPair, DecodeDayPair),
	elementOf("yearPair", decodeYearPair, DecodeYearPair),
}

// span is the element span, of a complex type whose leaves are of
// xs:duration: a required child, a repeated child, an optional attribute and
// a required one.
var span = elementOf[Span]("span", nil, DecodeSpan)

// window is the element window, of a complex type whose child leaf is of
// month, maxInclusive P30D, and whose required attribute leaf is of
// beyondMonth, minInclusive P30D.
var window = elementOf[Window]("window", nil, DecodeWindow)

// lease is the element lease, of a complex type whose leaves are of
// xs:dayTimeDuration and xs:yearMonthDuration: a required child of the first
// and a repeated one of the second, an optional attribute of the first and a
// required one of the second.
var lease = elementOf[Lease]("lease", nil, DecodeLease)

// rental is the element rental, of a complex type whose child and optional
// attribute leaves are of oneDay, the enumeration P1D, and of oneYear, the
// enumeration P1Y; and dayNote and yearNote the elements whose simple content
// is of each.
var (
	rental   = elementOf[Rental]("rental", nil, DecodeRental)
	dayNote  = elementOf[DayNote]("dayNote", nil, DecodeDayNote)
	yearNote = elementOf[YearNote]("yearNote", nil, DecodeYearNote)
)

// elementNamed is the element of elements whose local name is local.
func elementNamed(t testing.TB, local string) element {
	t.Helper()
	i := slices.IndexFunc(elements, func(el element) bool { return el.local == local })
	if i < 0 {
		t.Fatalf("no element %s", local)
	}
	return elements[i]
}

// checkEntry fails unless entry, the DecodeN of the element local, keeps on
// doc both arms of the entry contract package codegen's doc states under "The
// Emitter seam", a decided document's value compared with codec.Decode's by
// reflect.DeepEqual, and reports whether entry decided doc.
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

// contentRow is one lexical TestDecode compares the element local's decodeN,
// DecodeN and codec.Decode on, the lexical as its document's content, and
// codec.Decode[N]'s outcome on that document, as codecOutcome names it, and
// the misreading of xs:duration its outcome fails under, regression where it
// guards against none.
type contentRow struct {
	local, lexical, codec, guard string
}

// The misreadings contentRows guard against.
const (
	// zeroSeconds leaves Seconds the zero big.Rat where no day, hour, minute
	// or second field adds to it, which reflect.DeepEqual tells apart from
	// codec's.
	zeroSeconds = "Seconds left the zero big.Rat"
	// clockHour bounds an hour field by 23, as dateTime's hourFrag is, not
	// by duration's unbounded duHourFrag (Datatypes §3.3.6.2).
	clockHour = "hour within 0 to 23"
	// int64Fields reads a field by strconv into an int64, not by math/big.
	int64Fields = "fields read as int64"
	// oneSign negates one of ·months· and ·seconds· under a leading '-', not
	// both (f-durationMap, §E.2).
	oneSign = "sign negates one half"
	// productions reads a seconds field by §3.3.6.2's productions [11] and
	// [49], as codec's durationHalf does, not by its regular expressions.
	productions = "seconds by productions [11] and [49]"
	// noField admits a lexical of no field, PT among them.
	noField = "no field required"
	// finalT admits a 'T' with no field after it, PT's among them.
	finalT = "'T' final admitted"
	// fieldOrder admits fields out of order or in the other half.
	fieldOrder = "fields in any order or half"
	// canonicalForm matches a pattern against the canonical form of the
	// value the Emitter's function maps the lexical to, not against the
	// lexical (Datatypes §4.3.4.4, Note).
	canonicalForm = "pattern matched against the canonical form"
	// rawLexical matches a pattern against the lexical as the document
	// holds it, not against its whiteSpace-collapsed form (cvc-simple-type
	// clauses 1 and 2).
	rawLexical = "pattern matched against the raw lexical"
	// afterFunction runs the pattern stage after the Emitter's function, so a
	// lexical both reject is charged cvc-datatype-valid, not
	// cvc-pattern-valid as codec.Decode charges it.
	afterFunction = "pattern stage after the Emitter's function"
	// monthsFirst orders durations totally, by ·months· and then by
	// ·seconds·, so P1M is greater than P30D, not incomparable with it.
	monthsFirst = "total order, months first"
	// secondsOnly orders durations by ·seconds· alone, so P1M, of none, is
	// less than P30D.
	secondsOnly = "seconds alone"
	// thirtyDays counts a month as 30 days, so P1M equals P30D and P1Y is
	// less than P365D.
	thirtyDays = "a month as 30 days"
	// oneReference adds both durations to one of Datatypes §3.3.6.1's four
	// reference dateTimes alone, keeping compareDuration's identity test: at
	// 1697-02-01 P1M is less than P30D, and at 1903-03-01 and 1903-07-01
	// greater, so each of those admits P1M under one of maxInclusive P30D
	// and minInclusive P30D, and at 1696-09-01 P366D is greater than P1Y,
	// not incomparable with it.
	oneReference = "one reference dateTime"
	// tieBound takes a bound's order 0 from the four reference dateTimes
	// alone, identical or not, so P22M31D, which every reference ties with
	// P23M, satisfies maxInclusive P23M.
	tieBound = "bound's equality by the four-reference tie"
	// tieEnumeration matches an enumeration member by the four reference
	// dateTimes' order 0 alone, identical or not, so P22M31D, not identical
	// to the member P23M, matches it.
	tieEnumeration = "member equality by the four-reference tie"
	// withoutOk takes compareDuration's order 0 whatever its ok, so a value
	// incomparable with a bound's {value} satisfies an inclusive bound, and
	// one incomparable with a member matches it.
	withoutOk = "order 0 without ok"
	// lexicalForms compares a value's normalized lexical with each member's
	// canonical form, not its value with each member's.
	lexicalForms = "compare lexical forms"
	// builtinDropped runs no stage of xs:dayTimeDuration's or
	// xs:yearMonthDuration's built-in pattern facet, so a lexical of the
	// other half, which the Emitter's function rejects too, is charged
	// cvc-datatype-valid, not cvc-pattern-valid as codec.Decode charges it.
	builtinDropped = "built-in pattern stage dropped"
	// wholeSeconds compares the integer parts of a value's Seconds and of a
	// bound's {value}'s, so -PT48H0.1S is not less than -P2D.
	wholeSeconds = "seconds truncated to integers"
	// int64Months compares a value's Months and a bound's {value}'s narrowed by
	// big.Int's Int64, whose wrap changes the sign of 1000000000000000000 years
	// and keeps that of 99999999999999999999.
	int64Months = "months narrowed to int64"
	// foldedValue folds the document's value through Canonical ahead of a bound,
	// which refuses an xs:yearMonthDuration of 0 months.
	foldedValue = "document's value folded through Canonical"
	// strictDropped reads an exclusive bound as an inclusive one, and strictAdded
	// an inclusive one as exclusive.
	strictDropped, strictAdded = "exclusive bound read as inclusive", "inclusive bound read as exclusive"
	// boundDropped, enumerationDropped and patternDropped run no stage of the
	// type's bounds, of its enumeration and of its author's pattern.
	boundDropped, enumerationDropped, patternDropped = "bound stages dropped", "enumeration stage dropped", "pattern stage dropped"
	// regression guards against no misreading.
	regression = "regression"
)

// contentRows are issue #4605's acceptance rows: each of P1Y, PT1.50S,
// -P1Y13M and " P1Y " decided equal as a document element's content and as a
// list's item, and as a complex type's child and attribute in spanRows (r2);
// a day-time half of 24 hours, a year field past int64, a '-' over both halves
// (g2 to g4); lexicals of no field, of a final 'T' and of fields out of order
// or half, charged cvc-datatype-valid (g6); issue #4654's rows, absorbed by
// #4632, under yearly's pattern: a lexical it and the grammar accept, around
// white space among them, decided, P12M, which only it rejects though it
// accepts its value's canonical form P1Y, and one both reject, charged
// cvc-pattern-valid, and one only the grammar rejects, charged
// cvc-datatype-valid; and their regression neighbours.
//
// The rows charging PT.5S and PT1.S cvc-datatype-valid (g5) assert the regular
// expressions' side of an open question: GAP(datatypes): duSecondFrag —
// §3.3.6.2's productions [11] and [49] admit both, its regular expressions
// reject both, the spec says not which wins, and #3477's ruling moves these
// rows with strict's Emitter, Parse and codec's durationHalf.
var contentRows = []contentRow{
	{"period", "P1Y", "", zeroSeconds},
	{"period", "PT1.50S", "", regression},
	{"period", "-P1Y13M", "", oneSign},
	{"period", " P1Y ", "", zeroSeconds},
	{"collapsed", " P1Y ", "", zeroSeconds},
	{"period", "P1DT24H", "", clockHour},
	{"period", "PT99H", "", clockHour},
	{"period", "P99999999999999999999Y", "", int64Fields},
	{"period", "PT99999999999999999999.5S", "", int64Fields},
	{"period", "-P1DT1S", "", oneSign},
	{"period", "-PT0S", "", regression},
	{"period", "P0Y", "", zeroSeconds},
	{"period", "P0001Y00M", "", zeroSeconds},
	{"period", "P1Y1M1DT1H1M1.000S", "", fieldOrder},
	{"period", "PT.5S", "cvc-type: cvc-datatype-valid", productions},
	{"period", "PT1.S", "cvc-type: cvc-datatype-valid", productions},
	{"period", "P", "cvc-type: cvc-datatype-valid", noField},
	{"period", "-P", "cvc-type: cvc-datatype-valid", noField},
	{"period", "PT", "cvc-type: cvc-datatype-valid", finalT},
	{"period", "P1YT", "cvc-type: cvc-datatype-valid", finalT},
	{"period", "P1M1Y", "cvc-type: cvc-datatype-valid", fieldOrder},
	{"period", "PT1D", "cvc-type: cvc-datatype-valid", fieldOrder},
	{"period", "P1H", "cvc-type: cvc-datatype-valid", fieldOrder},
	{"period", "P1DT1H1H", "cvc-type: cvc-datatype-valid", fieldOrder},
	{"period", "P1.5Y", "cvc-type: cvc-datatype-valid", regression},
	{"period", "+P1Y", "cvc-type: cvc-datatype-valid", regression},
	{"period", "", "cvc-type: cvc-datatype-valid", regression},
	{"yearly", "P1Y", "", zeroSeconds},
	{"yearly", "PT1H", "", regression},
	{"yearly", " P1Y ", "", rawLexical},
	{"yearly", "P12M", "cvc-type: cvc-pattern-valid", canonicalForm},
	{"yearly", "-P1Y", "cvc-type: cvc-pattern-valid", regression},
	{"yearly", "Px", "cvc-type: cvc-pattern-valid", afterFunction},
	{"yearly", "PT", "cvc-type: cvc-datatype-valid", finalT},
	{"durations", "P1Y PT1.50S -P1Y13M", "", oneSign},
	{"durations", " P1Y ", "", zeroSeconds},
	{"durations", "P1Y PT.5S", "cvc-type: cvc-datatype-valid", productions},
}

// boundRows are issue #4653's rows, each with codec.Decode's outcome and
// the misreadings above, monthsFirst to lexicalForms, whose mutation of the
// fast file it fails under, as run; where it failed under none of them, one
// other misreading above it failed under, and regression where it failed
// under none of the misreadings above: under maxInclusive P30D, capped's,
// P1M rejected and under minInclusive P30D, floored's, P1M rejected, the
// pair the misreadings of the order split between them, all but oneReference
// at 1696-09-01, where P1M ties P30D; each bound's {value} accepted by an
// inclusive bound and rejected by an exclusive one, spelled as written and
// otherwise, P1Y as P12M and P30D as PT720H; P22M31D, which every reference
// dateTime ties with P23M but which is not identical to it, rejected by
// maxInclusive P23M (issue #4692), by maxExclusive P23M and by an
// enumeration whose member is P23M; P365D and P366D, each incomparable with
// P1Y, rejected by minExclusive P12M; an inherited bound beside the type's
// own and a pattern, and an enumeration's members matched by value, a list's
// at their positions.
var boundRows = []contentRow{
	{"capped", "P1M", "cvc-type: cvc-maxInclusive-valid", secondsOnly + "; " + thirtyDays + "; " + oneReference + "; " + withoutOk},
	{"capped", "P30D", "", regression},
	{"capped", "PT720H", "", clockHour},
	{"capped", "P29D", "", regression},
	{"capped", "P31D", "cvc-type: cvc-maxInclusive-valid", regression},
	{"capped", "-P1M", "", oneSign},
	{"floored", "P1M", "cvc-type: cvc-minInclusive-valid", monthsFirst + "; " + thirtyDays + "; " + oneReference + "; " + withoutOk},
	{"floored", "P30D", "", regression},
	{"floored", "PT720H", "", clockHour},
	{"floored", "P31D", "", regression},
	{"floored", "P2M", "", secondsOnly},
	{"floored", "P29D", "cvc-type: cvc-minInclusive-valid", regression},
	{"atMost", "P22M31D", "cvc-type: cvc-maxInclusive-valid", monthsFirst + "; " + tieBound + "; " + withoutOk},
	{"atMost", "P1Y11M", "", zeroSeconds},
	{"atMost", "P23M", "", zeroSeconds},
	{"atMost", "P23M1D", "cvc-type: cvc-maxInclusive-valid", regression},
	{"atMost", "P2Y", "cvc-type: cvc-maxInclusive-valid", secondsOnly},
	{"under", "P22M31D", "cvc-type: cvc-maxExclusive-valid", monthsFirst},
	{"under", "P22M", "", secondsOnly},
	{"under", "P23M", "cvc-type: cvc-maxExclusive-valid", regression},
	{"over", "P1Y", "cvc-type: cvc-minExclusive-valid", regression},
	{"over", "P12M", "cvc-type: cvc-minExclusive-valid", regression},
	{"over", "P365D", "cvc-type: cvc-minExclusive-valid", secondsOnly + "; " + thirtyDays},
	{"over", "P366D", "cvc-type: cvc-minExclusive-valid", secondsOnly + "; " + thirtyDays + "; " + oneReference},
	{"over", "P367D", "", monthsFirst},
	{"over", "P1Y1D", "", regression},
	{"ranged", "-PT30M", "", oneSign},
	{"ranged", "-PT1H", "cvc-type: cvc-minExclusive-valid", regression},
	{"ranged", "P1Y", "cvc-type: cvc-pattern-valid", regression},
	{"ranged", "P31D", "cvc-type: cvc-maxInclusive-valid", regression},
	{"ranged", "P1M", "cvc-type: cvc-maxInclusive-valid", secondsOnly + "; " + thirtyDays + "; " + oneReference + "; " + withoutOk},
	{"chosen", "P12M", "", lexicalForms},
	{"chosen", "P1Y", "", zeroSeconds},
	{"chosen", "PT24H", "", lexicalForms},
	{"chosen", "PT86400S", "", lexicalForms},
	{"chosen", "P1Y11M", "", zeroSeconds},
	{"chosen", "P22M31D", "cvc-type: cvc-enumeration-valid", tieEnumeration + "; " + withoutOk},
	{"chosen", "P1M", "cvc-type: cvc-enumeration-valid", withoutOk},
	{"chosen", "P2D", "cvc-type: cvc-enumeration-valid", regression},
	{"chosenSpans", "P12M PT24H", "", lexicalForms},
	{"chosenSpans", "P1Y11M", "", zeroSeconds},
	{"chosenSpans", "P1D P1Y", "cvc-type: cvc-enumeration-valid", regression},
	{"chosenSpans", "P1Y", "cvc-type: cvc-enumeration-valid", regression},
	{"chosenSpans", "P1Y P1D P1D", "cvc-type: cvc-enumeration-valid", regression},
	{"chosenSpans", "P22M31D", "cvc-type: cvc-enumeration-valid", tieEnumeration + "; " + withoutOk},
	{"months", "P30D PT1H", "", regression},
	{"months", "P1D P1M", "cvc-type: cvc-maxInclusive-valid", secondsOnly + "; " + thirtyDays + "; " + oneReference + "; " + withoutOk},
}

// halfRows are issue #4651's rows, under xs:dayTimeDuration, notice's, and
// xs:yearMonthDuration, tenure's, and their lists, notices' and tenures', and
// their restrictions by an author's pattern, dayless' [^D]* and yearsOnly's
// -?P\d+Y, each with codec.Decode's outcome and the misreadings of afterFunction,
// builtinDropped, rawLexical, canonicalForm, noField, finalT and fieldOrder whose
// mutation of the fast file it fails under, as run, regression where it failed under none
// of the misreadings above: a lexical of the type's half decided, the zero
// yearMonthDuration P0Y and -P0Y among them; P1Y as a dayTimeDuration and PT1S as a
// yearMonthDuration, and " PT1S " collapsed first, charged cvc-pattern-valid, the
// built-in pattern matched ahead of the Emitter's function, as codec.Decode charges them;
// lexicals outside xs:duration's grammar charged cvc-datatype-valid; and an author's
// pattern matched beside the built-in one.
var halfRows = []contentRow{
	{"notice", "PT1S", "", regression},
	{"notice", "P1DT1H1M1.5S", "", fieldOrder},
	{"notice", "PT1M", "", fieldOrder},
	{"notice", "-PT0S", "", regression},
	{"notice", " P1D ", "", regression},
	{"notice", "P1Y", "cvc-type: cvc-pattern-valid", afterFunction + "; " + builtinDropped},
	{"notice", "P1M", "cvc-type: cvc-pattern-valid", afterFunction + "; " + builtinDropped},
	{"notice", "P0Y", "cvc-type: cvc-pattern-valid", afterFunction + "; " + builtinDropped},
	{"notice", "P", "cvc-type: cvc-datatype-valid", noField},
	{"notice", "PT", "cvc-type: cvc-datatype-valid", noField + "; " + finalT},
	{"notice", "P1DT", "cvc-type: cvc-datatype-valid", finalT},
	{"notice", "x", "cvc-type: cvc-datatype-valid", regression},
	{"tenure", "P1Y", "", regression},
	{"tenure", "P1Y2M", "", regression},
	{"tenure", "P0Y", "", canonicalForm},
	{"tenure", "-P0Y", "", canonicalForm},
	{"tenure", "-P13M", "", regression},
	{"tenure", "PT1S", "cvc-type: cvc-pattern-valid", afterFunction + "; " + builtinDropped},
	{"tenure", " PT1S ", "cvc-type: cvc-pattern-valid", afterFunction + "; " + builtinDropped},
	{"tenure", "P1D", "cvc-type: cvc-pattern-valid", afterFunction + "; " + builtinDropped},
	{"tenure", "-PT0S", "cvc-type: cvc-pattern-valid", afterFunction + "; " + builtinDropped},
	{"tenure", "P", "cvc-type: cvc-datatype-valid", noField},
	{"tenure", "P1M1Y", "cvc-type: cvc-datatype-valid", fieldOrder},
	{"notices", "PT1S P1D", "", regression},
	{"notices", "PT1S P1Y", "cvc-type: cvc-pattern-valid", afterFunction + "; " + builtinDropped},
	{"tenures", "P1Y -P0Y", "", canonicalForm},
	{"tenures", "P1Y PT1S", "cvc-type: cvc-pattern-valid", afterFunction + "; " + builtinDropped},
	{"dayless", "PT25H", "", canonicalForm},
	{"dayless", "P1D", "cvc-type: cvc-pattern-valid", regression},
	{"dayless", "P1Y", "cvc-type: cvc-pattern-valid", afterFunction + "; " + builtinDropped},
	{"yearsOnly", "P2Y", "", regression},
	{"yearsOnly", " -P2Y ", "", rawLexical},
	{"yearsOnly", "P24M", "cvc-type: cvc-pattern-valid", canonicalForm},
	{"yearsOnly", "PT1S", "cvc-type: cvc-pattern-valid", afterFunction},
}

// fieldRows are issue #4929's rows, under bounds and enumerations of
// xs:dayTimeDuration and xs:yearMonthDuration, whose datatype structs have one
// field each, with codec.Decode's outcome and the misreadings of lexicalForms
// and of wholeSeconds to patternDropped whose mutation of those types' stages in
// the fast file it fails under, as run, regression where it failed under none of
// them: each bound's two sides, its {value} itself on one; an enumeration's and a
// list's enumeration's members matched by value, in another lexical, and a list's
// at their positions; and a pattern beside a bound.
var fieldRows = []contentRow{
	{"daily", "P1D", "", regression},
	{"daily", "PT24H", "", lexicalForms},
	{"daily", "PT24H0.0S", "", lexicalForms},
	{"daily", "P2D", "cvc-type: cvc-enumeration-valid", enumerationDropped},
	{"annual", "P1Y", "", regression},
	{"annual", "P12M", "", lexicalForms},
	{"annual", "P13M", "cvc-type: cvc-enumeration-valid", enumerationDropped},
	{"shift", "-PT48H", "", strictAdded},
	{"shift", "PT86400.5S", "", strictAdded},
	{"shift", "-PT48H0.1S", "cvc-type: cvc-minInclusive-valid", wholeSeconds + "; " + boundDropped},
	{"shift", "PT86400.51S", "cvc-type: cvc-maxInclusive-valid", wholeSeconds + "; " + boundDropped},
	{"openShift", "-PT47H59M", "", regression},
	{"openShift", "P8DT23H", "", regression},
	{"openShift", "-PT48H", "cvc-type: cvc-minExclusive-valid", strictDropped + "; " + boundDropped},
	{"openShift", "P9D", "cvc-type: cvc-maxExclusive-valid", strictDropped + "; " + boundDropped},
	{"service", "-P12M", "", strictAdded},
	{"service", "P10M", "", regression},
	{"service", "P107M", "", regression},
	{"service", "P0M", "", foldedValue},
	{"service", "-P13M", "cvc-type: cvc-minInclusive-valid", boundDropped},
	{"service", "P108M", "cvc-type: cvc-maxExclusive-valid", strictDropped + "; " + boundDropped},
	{"yearAtMost", "P1Y", "", strictAdded},
	{"yearAtMost", "-P1000000000000000000Y", "", int64Months},
	{"yearAtMost", "P1000000000000000000Y", "cvc-type: cvc-maxInclusive-valid", int64Months + "; " + boundDropped},
	{"yearAtMost", "-P99999999999999999999Y", "", regression},
	{"yearAtMost", "P99999999999999999999Y", "cvc-type: cvc-maxInclusive-valid", boundDropped},
	{"clocked", "PT24H", "", strictAdded},
	{"clocked", "P1D", "cvc-type: cvc-pattern-valid", patternDropped},
	{"clocked", "PT25H", "cvc-type: cvc-maxInclusive-valid", boundDropped},
	{"monthsOver", "P13M", "", regression},
	{"monthsOver", "P2Y", "cvc-type: cvc-pattern-valid", patternDropped},
	{"monthsOver", "P12M", "cvc-type: cvc-minExclusive-valid", strictDropped + "; " + boundDropped},
	{"dayPair", "P1D PT1S", "", regression},
	{"dayPair", "PT24H  PT1.0S", "", lexicalForms},
	{"dayPair", "PT1S P1D", "cvc-type: cvc-enumeration-valid", enumerationDropped},
	{"dayPair", "P1D", "cvc-type: cvc-enumeration-valid", enumerationDropped},
	{"yearPair", "P12M P1M", "", lexicalForms},
	{"yearPair", "P1M P1Y", "cvc-type: cvc-enumeration-valid", enumerationDropped},
	{"yearPair", "P1Y", "cvc-type: cvc-enumeration-valid", enumerationDropped},
}

// rentalRows are rental's documents and dayNoteRows and yearNoteRows
// dayNote's and yearNote's, as codecOutcome names codec.Decode's outcome on
// each: oneDay and oneYear at a child, at an attribute use and as simple
// content, a value equal to the member in another lexical decided and one
// equal to none undecided.
var (
	rentalRows = []struct{ doc, codec string }{
		{`<rental xmlns="urn:durations" days="PT24H" years="P12M"><day>PT24H</day><year>P12M</year></rental>`, ""},
		{`<rental xmlns="urn:durations"><day>P2D</day><year>P1Y</year></rental>`, "cvc-type: cvc-enumeration-valid"},
		{`<rental xmlns="urn:durations"><day>P1D</day><year>P13M</year></rental>`, "cvc-type: cvc-enumeration-valid"},
		{`<rental xmlns="urn:durations" days="P2D"><day>P1D</day><year>P1Y</year></rental>`, "cvc-attribute: cvc-enumeration-valid"},
		{`<rental xmlns="urn:durations" years="P13M"><day>P1D</day><year>P1Y</year></rental>`, "cvc-attribute: cvc-enumeration-valid"},
	}
	dayNoteRows = []struct{ doc, codec string }{
		{`<dayNote xmlns="urn:durations">PT24H</dayNote>`, ""},
		{`<dayNote xmlns="urn:durations">P2D</dayNote>`, "cvc-complex-type: cvc-enumeration-valid"},
	}
	yearNoteRows = []struct{ doc, codec string }{
		{`<yearNote xmlns="urn:durations">P12M</yearNote>`, ""},
		{`<yearNote xmlns="urn:durations">P13M</yearNote>`, "cvc-complex-type: cvc-enumeration-valid"},
	}
)

// leaseOpen opens lease's document element in no prefix, its required
// attribute carried.
const leaseOpen = `<lease xmlns="urn:durations" term=" P1Y "`

// leaseRows are lease's documents, as codecOutcome names codec.Decode's
// outcome on each: its optional attribute and repeated child absent and
// present, the zero yearMonthDuration among its leaves, decided; and a leaf
// of the other half and an absent required attribute, undecided.
var leaseRows = []struct{ doc, codec string }{
	{leaseOpen + `><notice>PT1S</notice></lease>`, ""},
	{leaseOpen + ` grace="-P1DT1H"><notice> P1D </notice><tenure>P0Y</tenure><tenure>-P13M</tenure></lease>`, ""},
	{leaseOpen + `><notice>P1Y</notice></lease>`, "cvc-type: cvc-pattern-valid"},
	{`<lease xmlns="urn:durations" term="PT1S"><notice>PT1S</notice></lease>`, "cvc-attribute: cvc-pattern-valid"},
	{`<lease xmlns="urn:durations"><notice>PT1S</notice></lease>`, "cvc-complex-type"},
}

// windowOpen opens window's document element in no prefix, its required
// attribute carried on the bound.
const windowOpen = `<window xmlns="urn:durations" after="PT720H"`

// windowRows are window's documents, as codecOutcome names codec.Decode's
// outcome on each: its leaves on and inside their bounds, decided; and P1M
// in either, undecided.
var windowRows = []struct{ doc, codec string }{
	{windowOpen + `><limit>P30D</limit></window>`, ""},
	{`<window xmlns="urn:durations" after="P1Y"><limit>-P1Y</limit></window>`, ""},
	{windowOpen + `><limit>P1M</limit></window>`, "cvc-type: cvc-maxInclusive-valid"},
	{`<window xmlns="urn:durations" after="P1M"><limit>P30D</limit></window>`, "cvc-attribute: cvc-minInclusive-valid"},
}

// spanOpen opens span's document element in no prefix, its required
// attribute carried.
const spanOpen = `<span xmlns="urn:durations" term=" P1Y "`

// spanRows are span's documents, as codecOutcome names codec.Decode's outcome
// on each: its optional attribute and repeated child absent and present, each
// leaf one of r2's four lexicals, decided; and a leaf codec rejects and an
// absent required attribute, undecided.
var spanRows = []struct{ doc, codec string }{
	{spanOpen + `><length>P1Y</length></span>`, ""},
	{spanOpen + ` grace="-P1Y13M"><length>PT1.50S</length><pause> P1Y </pause><pause>-P1Y13M</pause></span>`, ""},
	{`<span xmlns="urn:durations" term="PT1.50S"><length>-P1Y13M</length></span>`, ""},
	{spanOpen + `><length>PT1.S</length></span>`, "cvc-type: cvc-datatype-valid"},
	{`<span xmlns="urn:durations"><length>P1Y</length></span>`, "cvc-complex-type"},
}

// TestDecode holds each contentRow's, boundRow's, halfRow's and fieldRow's
// element's DecodeN and decodeN, and span's, window's, lease's, rental's,
// dayNote's and yearNote's DecodeN on the rows of each, to codec.Decode[N] on
// strict's backend: codec.Decode's outcome on each document is the row's, a
// document codec decodes is decided and one it does not is undecided, and
// decodeN answers each lexical as codec.Decode answers its document, a value
// reflect.DeepEqual to codec's or an error of the rule codec's cvc-type
// violation is caused by.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	check := func(el element, doc []byte, want string) {
		t.Helper()
		if got := el.outcome(schema, doc); got != want {
			t.Errorf("%s %q: codec.Decode's outcome is %q, the row says %q", el.local, doc, got, want)
		}
		if decided := el.check(t, schema, doc); decided != (want == "") {
			t.Errorf("%s %q: Decode decides it %v, codec's outcome is %q", el.local, doc, decided, want)
		}
	}
	for _, row := range contentRows {
		el := elementNamed(t, row.local)
		check(el, document(t, row.local, row.lexical), row.codec)
		disagreements(t, schema, el, row.lexical)
	}
	for _, row := range boundRows {
		el := elementNamed(t, row.local)
		check(el, document(t, row.local, row.lexical), row.codec)
		disagreements(t, schema, el, row.lexical)
	}
	for _, row := range halfRows {
		el := elementNamed(t, row.local)
		check(el, document(t, row.local, row.lexical), row.codec)
		disagreements(t, schema, el, row.lexical)
	}
	for _, row := range fieldRows {
		el := elementNamed(t, row.local)
		check(el, document(t, row.local, row.lexical), row.codec)
		disagreements(t, schema, el, row.lexical)
	}
	for _, row := range spanRows {
		check(span, []byte(row.doc), row.codec)
	}
	for _, row := range windowRows {
		check(window, []byte(row.doc), row.codec)
	}
	for _, row := range leaseRows {
		check(lease, []byte(row.doc), row.codec)
	}
	for _, row := range rentalRows {
		check(rental, []byte(row.doc), row.codec)
	}
	for _, row := range dayNoteRows {
		check(dayNote, []byte(row.doc), row.codec)
	}
	for _, row := range yearNoteRows {
		check(yearNote, []byte(row.doc), row.codec)
	}
}

// duration is the Duration of months months and seconds seconds, each read
// by SetString.
func duration(t *testing.T, months, seconds string) Duration {
	t.Helper()
	var d Duration
	if _, ok := d.Months.SetString(months, 10); !ok {
		t.Fatalf("big.Int does not read %q", months)
	}
	if _, ok := d.Seconds.SetString(seconds); !ok {
		t.Fatalf("big.Rat does not read %q", seconds)
	}
	return d
}

// TestDecodeValues pins the values of the rows guarding against a misreading
// both decodeN and codec.Decode could share, and of their neighbours:
// decodePeriod maps P1DT24H to 172800 seconds, P99999999999999999999Y to
// 1199999999999999999988 months, -P1Y13M to -25 months, -P1DT1S to -86401
// seconds, PT1.50S to 3/2 seconds and " P1Y " to 12 months; and DecodeSpan
// keeps each leaf's value.
func TestDecodeValues(t *testing.T) {
	for _, tc := range []struct{ lexical, months, seconds string }{
		{"P1DT24H", "0", "172800"},
		{"P99999999999999999999Y", "1199999999999999999988", "0"},
		{"-P1Y13M", "-25", "0"},
		{"-P1DT1S", "0", "-86401"},
		{"PT1.50S", "0", "3/2"},
		{" P1Y ", "12", "0"},
	} {
		got, err := decodePeriod([]byte(tc.lexical))
		if want := duration(t, tc.months, tc.seconds); err != nil || got.Months.Cmp(&want.Months) != 0 || got.Seconds.Cmp(&want.Seconds) != 0 {
			t.Errorf("decodePeriod(%q) = (%v months, %v seconds, %v), want (%v, %v, nil)", tc.lexical, &got.Months, &got.Seconds, err, &want.Months, &want.Seconds)
		}
	}
	s, err := DecodeSpan([]byte(spanRows[1].doc))
	if err != nil || s.Term.Months.Int64() != 12 || s.Grace == nil || s.Grace.Months.Int64() != -25 || s.Length.Seconds.RatString() != "3/2" || len(s.Pause) != 2 || s.Pause[0].Months.Int64() != 12 || s.Pause[1].Months.Int64() != -25 {
		t.Errorf("DecodeSpan(%s) = (%#v, %v), want Term 12 months, Grace -25, Length 3/2 seconds and Pause [12 -25] months", spanRows[1].doc, s, err)
	}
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
// codec.Decode on, and TestParseDifferential parsePeriod to strict's Parse:
// each field alone, every field, fields with leading zeros, of zero and past
// int64, seconds with fractions, trailing zeros and none, signed and
// unsigned; white space leading, trailing and between items; lexicals
// missing a field, ending in 'T', out of order, in the other half, with a
// fraction off the second or with no digit on one side of its point, as lists
// of items too; and durations on, near and incomparable with the bounds and
// members of durations.xsd's facets.
var seeds = []string{
	"P1Y", "P1M", "P1D", "PT1H", "PT1M", "PT1S", "P1Y2M3DT4H5M6.7S", "-P1Y2M3DT4H5M6.7S", "P0Y", "PT0S", "-PT0S", "-P0M",
	"P00Y", "P0001Y", "PT0.0S", "PT1.000S", "PT1.50S", "PT0.000000000000000000001S", "P99999999999999999999Y",
	"P99999999999999999999M", "PT99999999999999999999S", "P1DT24H", "PT60M", "PT3600S", "PT25H61M61S", " P1Y ", " P1Y  PT1S ",
	"P1Y PT1S", "\tP1D\n", "P", "-P", "PT", "P1YT", "P1M1Y", "PT1D", "P1H", "P1DT1H1H", "P1.5Y", "PT.5S", "PT1.S", "PT1.5.5S",
	"+P1Y", "p1Y", "P1y", "", " ", "-", "--P1Y", "P-1Y", "P1Y-", "PT1S1M", "P1DT", "P T1S", "P1Y PT", "PTT1S", "P1Y1Y",
	"P28D", "P29D", "P30D", "P31D", "PT720H", "PT2592000S", "P23M", "P22M31D", "P22M30D", "P22M32D", "P1Y11M", "P365D", "P366D",
	"-P1M", "-P30D", "-PT1H", "-PT59M59.999S", "P1M P30D", "P12M PT24H", "P1Y P1D",
	"P1Y2M", "-P0Y", "PT1.5S", "-P1DT1H", " PT1S ", "P0D", "P1DT1M", "PT1H1M",
	"P2D", "P9D", "-P2D", "-P2DT1S", "PT86400.5S", "PT86400.6S", "P2Y", "P9Y", "P108M", "-P1Y", "-P13M", "P13M", "PT1S P1D", "P1Y P1M", "P1M P1Y",
	"P1000000000000000000Y", "-P1000000000000000000Y",
}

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

// TestParseDifferential holds parsePeriod, the function the xs:duration
// Emitter writes, to the Parse of strict's xs:duration Mapping over seeds,
// each lexical given as it is, no whiteSpace collapse ahead of it: the
// function accepts a lexical Parse accepts, and rejects one Parse rejects,
// with the same Rule and error text. The value it gives is held to codec's by
// TestDifferential. 0 disagreements.
func TestParseDifferential(t *testing.T) {
	m, ok := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "duration"})
	if !ok {
		t.Fatal("strict.New() has no Mapping for xs:duration")
	}
	n := 0
	for _, lexical := range seeds {
		_, err := parsePeriod([]byte(lexical))
		_, werr := m.Parse(lexical, nil)
		var e, we *xsderr.Error
		switch {
		case err != nil && werr != nil && errors.As(err, &e) && errors.As(werr, &we) && e.Rule == we.Rule && err.Error() == werr.Error():
			continue
		case err == nil && werr == nil:
			continue
		}
		n++
		t.Errorf("xs:duration %q: the emitted function answers %v, Parse %v", lexical, err, werr)
	}
	t.Logf("%d lexicals: %d disagreements", len(seeds), n)
}

// TestParseHalfDifferential holds parseNotice and parseTenure, the functions
// the xs:dayTimeDuration and xs:yearMonthDuration Emitters write, to the
// Parse of strict's Mapping of each over seeds, as TestParseDifferential
// holds parsePeriod to xs:duration's: the same Rule and error text on every
// lexical Parse rejects, P1Y as a dayTimeDuration and PT1S, P1D and P0D as a
// yearMonthDuration among them, and P1YT and P1DT charged as Parse charges
// them, the grammar ahead of the half. 0 disagreements.
func TestParseHalfDifferential(t *testing.T) {
	for _, tc := range []struct {
		local string
		parse func([]byte) error
	}{
		{"dayTimeDuration", func(lexical []byte) error { _, err := parseNotice(lexical); return err }},
		{"yearMonthDuration", func(lexical []byte) error { _, err := parseTenure(lexical); return err }},
	} {
		m, ok := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: tc.local})
		if !ok {
			t.Fatalf("strict.New() has no Mapping for xs:%s", tc.local)
		}
		n := 0
		for _, lexical := range seeds {
			err := tc.parse([]byte(lexical))
			_, werr := m.Parse(lexical, nil)
			var e, we *xsderr.Error
			switch {
			case err != nil && werr != nil && errors.As(err, &e) && errors.As(werr, &we) && e.Rule == we.Rule && err.Error() == werr.Error():
				continue
			case err == nil && werr == nil:
				continue
			}
			n++
			t.Errorf("xs:%s %q: the emitted function answers %v, Parse %v", tc.local, lexical, err, werr)
		}
		t.Logf("xs:%s, %d lexicals: %d disagreements", tc.local, len(seeds), n)
	}
}

// TestCompareDuration holds compareDuration, the order the fast file's
// bound stages compare durations in, to the Cmp of strict's xs:duration
// values (Datatypes §3.3.6.1): on every ordered pair of the seeds
// parsePeriod accepts, and, for each count of months k from -25 to 25, on k
// months against every count of days from 27k to 32k, each way round, the
// pairs on which a reading of the order by one reference dateTime, by
// months first or by seconds alone departs from it; compareDuration's ok
// false answering Incomparable, its order then 0, and its order -1, 0 and +1
// Less, Equal and Greater. 0 disagreements.
func TestCompareDuration(t *testing.T) {
	m, ok := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "duration"})
	if !ok {
		t.Fatal("strict.New() has no Mapping for xs:duration")
	}
	var comparands []string
	for _, lexical := range seeds {
		if _, err := parsePeriod([]byte(lexical)); err == nil {
			comparands = append(comparands, lexical)
		}
	}
	var pairs [][2]string
	for _, a := range comparands {
		for _, b := range comparands {
			pairs = append(pairs, [2]string{a, b})
		}
	}
	for k := -25; k <= 25; k++ {
		sign, n := "", k
		if k < 0 {
			sign, n = "-", -k
		}
		months := fmt.Sprintf("%sP%dM", sign, n)
		for days := 27 * n; days <= 32*n; days++ {
			pairs = append(pairs, [2]string{months, fmt.Sprintf("%sP%dD", sign, days)}, [2]string{fmt.Sprintf("%sP%dD", sign, days), months})
		}
	}
	orderings := map[int]value.Ordering{-1: value.Less, 0: value.Equal, 1: value.Greater}
	n, incomparable := 0, 0
	for _, pair := range pairs {
		a, b := pair[0], pair[1]
		va, err := parsePeriod([]byte(a))
		if err != nil {
			t.Fatal(err)
		}
		vb, err := parsePeriod([]byte(b))
		if err != nil {
			t.Fatal(err)
		}
		sa, err := m.Parse(a, nil)
		if err != nil {
			t.Fatal(err)
		}
		sb, err := m.Parse(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		want := sa.(value.Ordered).Cmp(sb)
		order, ok := compareDuration(&va.Months, &va.Seconds, &vb.Months, &vb.Seconds)
		got := value.Incomparable
		if ok {
			got = orderings[order]
		}
		if !ok {
			incomparable++
		}
		if got != want || !ok && order != 0 {
			n++
			t.Errorf("%s against %s: compareDuration answers (%d, %v), strict's Cmp %v", a, b, order, ok, want)
		}
	}
	t.Logf("%d pairs, %d incomparable: %d disagreements", len(pairs), incomparable, n)
}

// FuzzDifferential runs TestDifferential's comparison on fuzzed lexicals from
// seeds and the rows', skipping one that is not UTF-8 or holds a character
// outside XML 1.0's [2] Char, which xml.EscapeText writes as U+FFFD, so that
// its document holds another lexical.
func FuzzDifferential(f *testing.F) {
	for _, lexical := range seeds {
		f.Add(lexical)
	}
	for _, row := range slices.Concat(contentRows, boundRows, halfRows, fieldRows) {
		f.Add(row.lexical)
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, lexical string) {
		if !utf8.ValidString(lexical) || strings.ContainsFunc(lexical, func(r rune) bool {
			return r < 0x20 && r != 0x9 && r != 0xA && r != 0xD || r > 0xD7FF && r < 0xE000 || r == 0xFFFE || r == 0xFFFF
		}) {
			t.Skip("the document holds another lexical")
		}
		for _, el := range elements {
			disagreements(t, schema, el, lexical)
		}
	})
}

// FuzzDecode runs span's, window's, lease's, rental's, dayNote's and
// yearNote's checkEntry, and each element's, on fuzzed documents from the rows
// of every one.
func FuzzDecode(f *testing.F) {
	for _, row := range slices.Concat(spanRows, windowRows, leaseRows, rentalRows, dayNoteRows, yearNoteRows) {
		f.Add([]byte(row.doc))
	}
	for _, row := range slices.Concat(contentRows, boundRows, halfRows, fieldRows) {
		f.Add(document(f, row.local, row.lexical))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, el := range append(slices.Clone(elements), span, window, lease, rental, dayNote, yearNote) {
			el.check(t, schema, doc)
		}
	})
}
