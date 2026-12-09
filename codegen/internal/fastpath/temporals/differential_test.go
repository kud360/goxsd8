package temporals

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"reflect"
	"slices"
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

// datatypeValid is the outcome contentRows hold for a lexical outside its
// type's lexical space.
const datatypeValid = "cvc-type: cvc-datatype-valid"

// parseSchema parses this package's temporals.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("temporals.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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
	fmt.Fprintf(&b, `<%s xmlns="urn:temporals">`, local)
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

// element is one simple-type top-level element of temporals.xsd, or window,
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
// whose decodeN is decode, nil for window.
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

// elements are temporals.xsd's simple-type top-level elements of a date or
// time type, in document order: time, of xs:string, is the schema's only to
// claim the name Time ahead of xs:time's datatype struct, which the walk
// names Time2.
var elements = []element{
	elementOf("date", decodeDate2, DecodeDate2),
	elementOf("instant", decodeInstant, DecodeInstant),
	elementOf("clock", decodeClock, DecodeClock),
	elementOf("yearMonth", decodeYearMonth, DecodeYearMonth),
	elementOf("year", decodeYear, DecodeYear),
	elementOf("monthDay", decodeMonthDay, DecodeMonthDay),
	elementOf("day", decodeDay, DecodeDay),
	elementOf("month", decodeMonth, DecodeMonth),
	elementOf("zoned", decodeZoned, DecodeZoned),
	elementOf("dates", decodeDates, DecodeDates),
	elementOf("years", decodeYears, DecodeYears),
}

// window is the element window, of a complex type whose leaves are of the
// datatype structs DateTime, Time2, GYearMonth, Date and GDay.
var window = elementOf[Window]("window", nil, DecodeWindow)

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
// codec.Decode[N]'s outcome on that document, as codecOutcome names it.
type contentRow struct {
	local, lexical, codec string
}

// contentRows are the rows issue #4595's pre-flight owes and their
// neighbours: dates whose year lies past int64's range, which a year read by
// strconv.ParseInt does not decode, the leap day of a year past int64's
// range and of year 0000, the year -0000, a dateTime's and a time's
// endOfDayFrag, carried into the next day for a dateTime, under the offset
// -00:00, a second's trailing fractional zeros, and the day after the last of
// its month, its year's leap decided apart; each decided equal or charged
// cvc-datatype-valid as codec.Decode charges it.
var contentRows = []contentRow{
	{"date", "-99999999999999999999-01-01", ""},
	{"date", "-99999999999999999996-02-29", ""},
	{"date", "99999999999999999999-12-31Z", ""},
	{"date", "-99999999999999999999-02-29", datatypeValid},
	{"date", "0000-02-29", ""},
	{"date", "-0000-01-01", ""},
	{"date", "2001-02-29", datatypeValid},
	{"date", "1900-02-29", datatypeValid},
	{"date", "2000-02-29", ""},
	{"date", "2000-04-31", datatypeValid},
	{"date", " 2000-01-01-00:00 ", ""},
	{"date", "02000-01-01", datatypeValid},
	{"instant", "2000-01-01T24:00:00-00:00", ""},
	{"instant", "2000-01-01T00:00:05.500", ""},
	{"instant", "1999-12-31T24:00:00.000+14:00", ""},
	{"instant", "-0001-12-31T24:00:00", ""},
	{"instant", "2000-02-28T24:00:00", ""},
	{"instant", "2001-02-28T24:00:00", ""},
	{"instant", "2000-01-01T24:00:01", datatypeValid},
	{"instant", "2000-01-01T24:00:00.001", datatypeValid},
	{"instant", "2000-01-01T00:00:00+14:01", datatypeValid},
	{"instant", "2000-01-01T00:00:00.", datatypeValid},
	{"clock", "24:00:00", ""},
	{"clock", "23:59:59.9990-13:59", ""},
	{"clock", "24:00:00Z", ""},
	{"clock", "24:00", datatypeValid},
	{"yearMonth", "-0001-12", ""},
	{"yearMonth", "2000-13", datatypeValid},
	{"year", "12345+05:30", ""},
	{"year", "0", datatypeValid},
	{"monthDay", "--02-29", ""},
	{"monthDay", "--04-31", datatypeValid},
	{"day", "---31Z", ""},
	{"day", "---00", datatypeValid},
	{"month", "--12-14:00", ""},
	{"month", "--12--", datatypeValid},
	{"zoned", "2000-01-01Z", ""},
	{"zoned", "2000-01-01", ""},
	{"dates", "", ""},
	{"dates", " 0000-02-29  2001-01-01Z ", ""},
	{"dates", "2001-02-29", datatypeValid},
	{"years", "2000 -99999999999999999999 0000", ""},
	{"years", "2000 2001 2002 2003", "cvc-type: cvc-maxLength-valid"},
}

// windowOpen opens window's document element in no prefix, its required
// attribute every carried.
const windowOpen = `<window xmlns="urn:temporals" every="---01"`

// windowRows are window's documents, as codecOutcome names codec.Decode's
// outcome on each: an optional, a repeated and an attribute leaf of each
// datatype struct decided, past int64's range among them, and one leaf
// codec rejects, an absent required attribute and an absent required child,
// undecided.
var windowRows = []struct{ doc, codec string }{
	{windowOpen + `><opens>2000-01-01T00:00:00Z</opens><months>2000-01</months></window>`, ""},
	{windowOpen + ` since=" -99999999999999999999-01-01 "><opens>2000-12-31T24:00:00</opens><at>24:00:00-00:00</at><months>2000-01</months><months>-0001-12Z</months><days>0000-02-29</days><days>2000-01-01+14:00</days></window>`, ""},
	{windowOpen + `><opens>2000-01-01T00:00:00</opens><at>12:00:00.50</at><months>2000-01</months></window>`, ""},
	{windowOpen + ` since="2001-02-29"><opens>2000-01-01T00:00:00</opens><months>2000-01</months></window>`, "cvc-attribute"},
	{windowOpen + `><opens>2000-01-01T00:00:00</opens><at>25:00:00</at><months>2000-01</months></window>`, datatypeValid},
	{`<window xmlns="urn:temporals"><opens>2000-01-01T00:00:00</opens><months>2000-01</months></window>`, "cvc-complex-type"},
	{windowOpen + `><opens>2000-01-01T00:00:00</opens></window>`, "cvc-complex-content"},
}

// TestDecode holds each contentRow's element's DecodeN and decodeN, and
// window's DecodeWindow on windowRows, to codec.Decode[N] on strict's
// backend: codec.Decode's outcome on each document is the row's, a document
// codec decodes is decided and one it does not is undecided, and decodeN
// answers each lexical as codec.Decode answers its document, a value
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
	for _, row := range windowRows {
		check(window, []byte(row.doc), row.codec)
	}
}

// TestParseDateLeapDay is the leaf row of xs:date's Emitter function alone:
// parseDate2, the function strict's Emitter wrote for xs:date's unnamed
// struct, rejects 2001-02-29, whose year is no leap year
// (con-date-dayValue), with cvc-datatype-valid, and decodes 2000-02-29.
func TestParseDateLeapDay(t *testing.T) {
	_, err := parseDate2([]byte("2001-02-29"))
	if rule, ok := xsderr.RuleOf(err); !ok || rule != "cvc-datatype-valid" {
		t.Errorf("parseDate2(2001-02-29) = %v, want a rejection of cvc-datatype-valid", err)
	}
	v, err := parseDate2([]byte("2000-02-29"))
	if err != nil || v.Year.Int64() != 2000 || v.Month != 2 || v.Day != 29 || v.TimezoneOffset != nil {
		t.Errorf("parseDate2(2000-02-29) = (%+v, %v), want 2000, 2, 29 and no offset", v, err)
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
// codec.Decode on: each grammar's fragments at and past their bounds, years of
// four, five and more digits, signed and zero, a leading zero past four, each
// month's last day and the day after in leap and common years, endOfDayFrag
// in every spelling, seconds with and without fractional digits, each
// timezoneFrag bound, and white space and stray bytes.
var seeds = []string{
	"", " ", "Z", "-", "--", "---", "T", ":", ".", "+",
	"2000", "-2000", "0000", "-0000", "0999", "12345", "-12345", "01234", "200", "99999999999999999999", "-99999999999999999999",
	"2000-01", "2000-1", "2000-00", "2000-12", "2000-13", "-0001-12Z", "2000-01+14:00",
	"2000-01-01", "2000-01-31", "2000-02-29", "2001-02-29", "1900-02-29", "2400-02-29", "-0004-02-29", "-0100-02-29",
	"2000-04-30", "2000-04-31", "2000-12-31", "2000-12-32", "2000-01-00", "2000-01-1", "20000-01-01", "-99999999999999999996-02-29",
	"2000-01-01Z", "2000-01-01+00:00", "2000-01-01-00:00", "2000-01-01+14:00", "2000-01-01-14:00", "2000-01-01+14:01", "2000-01-01+13:59",
	"2000-01-01+15:00", "2000-01-01+1:00", "2000-01-01+01:60", "2000-01-01z", "2000-01-01ZZ", "2000-01-01 Z",
	"00:00:00", "23:59:59", "24:00:00", "24:00:00.0", "24:00:00.000Z", "24:00:00.1", "24:00:01", "24:01:00", "25:00:00",
	"12:60:00", "12:00:60", "12:00:00.", "12:00:00.0", "12:00:00.5", "12:00:00.50", "12:00:00.000000000000000000001", "1:00:00",
	"12:00:00-05:00", "12:00", "120000",
	"2000-01-01T00:00:00", "2000-01-01T24:00:00", "2000-12-31T24:00:00", "1999-12-31T24:00:00Z", "-0001-12-31T24:00:00",
	"2000-02-28T24:00:00", "2000-02-29T24:00:00", "2001-02-28T24:00:00", "2000-04-30T24:00:00-00:00", "2000-01-01T00:00:05.500",
	"2000-01-01T23:59:59.999+14:00", "2000-01-01t00:00:00", "2000-01-01T00:00", "2000-01-01T00:00:00.Z",
	"--01", "--12", "--13", "--00", "--1", "--01Z", "--01-01", "--02-29", "--02-30", "--04-31", "--12-31-14:00", "--12--",
	"---01", "---31", "---32", "---00", "---1", "---15+05:30",
	"\u00a02000", "2000\u00a0", "２０００",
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

// FuzzDifferential runs TestDifferential's comparison on fuzzed lexicals from
// seeds and contentRows', skipping one whose document codec.Decode does not
// assess (no XML character, or not UTF-8).
func FuzzDifferential(f *testing.F) {
	for _, lexical := range seeds {
		f.Add(lexical)
	}
	for _, row := range contentRows {
		f.Add(row.lexical)
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, lexical string) {
		if _, err := codec.Decode[Date2](schema, strict.New(), document(t, "date", lexical)); err != nil && codec.ViolationsOf(err) == nil {
			t.Skip("codec.Decode does not assess the document")
		}
		for _, el := range elements {
			disagreements(t, schema, el, lexical)
		}
	})
}

// FuzzDecode runs window's checkEntry, and each element's, on fuzzed
// documents from windowRows' and contentRows'.
func FuzzDecode(f *testing.F) {
	for _, row := range windowRows {
		f.Add([]byte(row.doc))
	}
	for _, row := range contentRows {
		f.Add(document(f, row.local, row.lexical))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, el := range append(slices.Clone(elements), window) {
			el.check(t, schema, doc)
		}
	})
}
