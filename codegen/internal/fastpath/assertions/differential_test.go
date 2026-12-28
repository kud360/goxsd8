package assertions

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
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// typeRule is cvc-type (Structures §3.3.4.4), the rule codec.Decode charges a
// rejected lexical to, its cause the rule the lexical failed (clause 3.1.3).
const typeRule xsderr.Rule = "cvc-type"

// The outcomes contentRows hold for a lexical an assertion rejects, one an
// earlier facet of its type rejects, and one outside its type's lexical space.
const (
	assertionsValid   = "cvc-type: cvc-assertions-valid"
	patternValid      = "cvc-type: cvc-pattern-valid"
	enumerationValid  = "cvc-type: cvc-enumeration-valid"
	minInclusiveValid = "cvc-type: cvc-minInclusive-valid"
	maxInclusiveValid = "cvc-type: cvc-maxInclusive-valid"
	timezoneValid     = "cvc-type: cvc-explicitTimezone-valid"
	datatypeValid     = "cvc-type: cvc-datatype-valid"
)

// parseSchema parses this package's assertions.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("assertions.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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
	fmt.Fprintf(&b, `<%s xmlns="urn:assertions">`, local)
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

// element is one simple-type top-level element of assertions.xsd, or log, whose
// decode is nil.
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
// whose decodeN is decode, nil for log, codec.Decode[N] being called with opts.
func elementOf[N any](local string, decode, entry func([]byte) (N, error), opts ...codec.Option) element {
	el := element{
		local: local,
		check: func(t testing.TB, schema *xsd.Schema, doc []byte) bool {
			t.Helper()
			return checkEntry(t, schema, local, entry, doc, opts)
		},
		outcome: func(schema *xsd.Schema, doc []byte) string {
			_, err := codec.Decode[N](schema, strict.New(), doc, opts...)
			return codecOutcome(err)
		},
		decoded: func(schema *xsd.Schema, doc []byte) (any, string) {
			v, err := codec.Decode[N](schema, strict.New(), doc, opts...)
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

// elements are assertions.xsd's simple-type top-level elements, in document
// order: five over xs:integer, seven over xs:string, five over xs:date, a union
// and a list.
var elements = []element{
	elementOf("even", decodeEven, DecodeEven),
	elementOf("low", decodeLow, DecodeLow),
	elementOf("odd", decodeOdd, DecodeOdd),
	elementOf("evenTen", decodeEvenTen, DecodeEvenTen),
	elementOf("evenInt", decodeEvenInt, DecodeEvenInt),
	elementOf("tail", decodeTail, DecodeTail),
	elementOf("single", decodeSingle, DecodeSingle),
	elementOf("chain", decodeChain, DecodeChain),
	elementOf("step", decodeStep, DecodeStep),
	elementOf("word", decodeWord, DecodeWord),
	elementOf("hundred", decodeHundred, DecodeHundred),
	elementOf("other", decodeOther, DecodeOther),
	elementOf("y2008", decodeY2008, DecodeY2008),
	elementOf("third", decodeThird, DecodeThird),
	elementOf("before", decodeBefore, DecodeBefore),
	elementOf("window", decodeWindow, DecodeWindow),
	elementOf("late", decodeLate, DecodeLate),
	elementOf("pick", decodePick, DecodePick, codec.WithBranches[PickUnion](PickUnionBefore{}, PickUnionEven{}, PickUnionStartsA(""))),
	elementOf("evens", decodeEvens, DecodeEvens),
}

// log is the element log, of a complex type whose child leaf is of Before, an
// xs:date under an assertion, and whose attribute leaves are of Even, d by
// default 6.
var log = elementOf[Log]("log", nil, DecodeLog)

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
func checkEntry[N any](t testing.TB, schema *xsd.Schema, local string, entry func([]byte) (N, error), doc []byte, opts []codec.Option) bool {
	t.Helper()
	got, err := entry(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, *new(N)) {
			t.Errorf("%s %q: Decode = (%#v, %v), want the zero value and an error wrapping errors.ErrUnsupported", local, doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[N](schema, strict.New(), doc, opts...)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%s %q: Decode decides %#v, codec.Decode gives (%#v, %v)", local, doc, got, want, cerr)
	}
	return true
}

// contentRow is one lexical TestDecode compares the element local's decodeN,
// DecodeN and codec.Decode on, the lexical as its document's content, and
// codec.Decode[N]'s outcome on that document, as codecOutcome names it, and
// the misreading of an assertion stage its outcome fails under, regression
// where it guards against none.
type contentRow struct {
	local, lexical, codec, guard string
}

// The misreadings contentRows guard against.
const (
	// dropped renders no stage for the {test}, or for one of two.
	dropped = "assertion stage dropped"
	// firstDropped and secondDropped render a conjunction without one of its
	// members.
	firstDropped  = "first conjunct dropped"
	secondDropped = "second conjunct dropped"
	// refusing converts the lexical to int64 and refuses one it does not
	// hold, and wrapping keeps its low 64 bits.
	refusing = "a conversion to int64 that refuses"
	wrapping = "a conversion to int64 that wraps"
	// euclidean computes `mod` by big.Int's Mod, whose result is never
	// negative (xpath-functions.md §6.2.6).
	euclidean = "Euclidean mod"
	// codeUnits counts a string's bytes or UTF-16 units, not its characters.
	codeUnits = "code units counted"
	// ahead runs the assertion stage at its {facets} position, ahead of a
	// facet a derived type adds, or ahead of its own type's enumeration.
	ahead = "assertion stage ahead of another facet's"
	// negation renders fn:not or != without it.
	negation = "negation dropped"
	// spaces drops fn:normalize-space.
	spaces = "fn:normalize-space dropped"
	// utcYear reads the year of the value normalized to UTC.
	utcYear = "year normalized to UTC"
	// partialOrder compares two dates by the order of Datatypes §D.2.1, a
	// bound facet's, under which these two are incomparable.
	partialOrder = "compared as a bound facet compares"
	// offsetIgnored compares two dates by their local days.
	offsetIgnored = "timezoneOffset ignored"
	// regression guards against no misreading.
	regression = "regression"
)

// contentRows are issue #4930's acceptance rows and their neighbours, in
// elements' order.
var contentRows = []contentRow{
	{"even", "4", "", regression},
	{"even", "-4", "", regression},
	{"even", "+4", "", regression},
	{"even", " 4 ", "", regression},
	{"even", "36893488147419103232", "", refusing},
	{"even", "3", assertionsValid, dropped},
	{"even", "x", patternValid, regression},
	{"low", "499", "", regression},
	{"low", "500", assertionsValid, dropped},
	{"low", "36893488147419103232", assertionsValid, wrapping},
	{"odd", "3", "", regression},
	{"odd", "-3", assertionsValid, euclidean},
	{"evenTen", "10", "", regression},
	{"evenTen", "7", minInclusiveValid, ahead},
	{"evenTen", "11", assertionsValid, dropped},
	{"evenInt", "2147483646", "", regression},
	{"evenInt", "3", assertionsValid, dropped},
	{"evenInt", "2147483649", maxInclusiveValid, ahead},
	{"tail", "axyz", "", regression},
	{"tail", "xyz", assertionsValid, firstDropped},
	{"tail", "abcd", assertionsValid, secondDropped},
	{"single", "\U0001F600", "", codeUnits},
	{"single", "ab", assertionsValid, dropped},
	{"single", "", assertionsValid, dropped},
	{"chain", "az", "", regression},
	{"chain", "ab", assertionsValid, dropped},
	{"chain", "bz", assertionsValid, dropped},
	{"step", "az", "", regression},
	{"step", "ab", assertionsValid, dropped},
	{"step", "bz", assertionsValid, dropped},
	{"word", "ab", "", regression},
	{"word", "AB", patternValid, regression},
	{"word", "abcd", enumerationValid, ahead},
	{"word", "abc", assertionsValid, dropped},
	{"hundred", "\t 1  00\n", "", spaces},
	{"hundred", "1\u00a000", assertionsValid, regression},
	{"hundred", "100", assertionsValid, dropped},
	{"other", "x", "", negation},
	{"other", "a%db", assertionsValid, firstDropped},
	{"other", "it's", assertionsValid, secondDropped},
	{"y2008", "2008-01-01", "", regression},
	{"y2008", "2008-12-31-14:00", "", regression},
	{"y2008", "2008-01-01+14:00", "", utcYear},
	{"y2008", "2009-01-01+14:00", assertionsValid, utcYear},
	{"y2008", "2009-01-01", assertionsValid, dropped},
	{"third", "36893488147419103235-01-01", "", refusing},
	{"third", "-2005-01-01", assertionsValid, euclidean},
	{"before", "2009-12-31", "", regression},
	{"before", "2010-01-01", assertionsValid, dropped},
	{"before", "2010-01-01+14:00", "", partialOrder},
	{"before", "2010-01-01-14:00", assertionsValid, dropped},
	{"window", "2010-01-01", "", partialOrder},
	{"window", "2009-06-01", assertionsValid, firstDropped},
	{"window", "2010-01-01+01:00", assertionsValid, offsetIgnored},
	{"window", "2011-06-01", assertionsValid, secondDropped},
	{"window", "2012-12-31-14:00", "", regression},
	{"window", "2013-01-01+10:00", "", offsetIgnored},
	{"window", "2013-01-01", assertionsValid, negation},
	{"late", "2009-01-01", "", regression},
	{"late", "2007-01-01", minInclusiveValid, regression},
	{"late", "2010-06-01Z", timezoneValid, ahead},
	{"late", "2010-06-01", assertionsValid, dropped},
	{"late", "2008-06-01", assertionsValid, dropped},
	{"pick", "2009-01-01", "", regression},
	{"pick", "2010-06-01", datatypeValid, dropped},
	{"pick", "4", "", regression},
	{"pick", "3", datatypeValid, dropped},
	{"pick", "a3", "", regression},
	{"evens", "2 4", "", regression},
	{"evens", "", "", regression},
	{"evens", "2 3", assertionsValid, dropped},
}

// logOpen opens log's document element in no prefix.
const logOpen = `<log xmlns="urn:assertions"`

// logRows are log's documents, as codecOutcome names codec.Decode's outcome
// on each: its attribute and child leaves each meeting its assertion, decided,
// and an attribute or a child its assertion rejects, charged.
var logRows = []struct{ doc, codec string }{
	{logOpen + ` n="2"><at>2009-01-01</at><at>2010-01-01+14:00</at></log>`, ""},
	{logOpen + ` n="2" d="8"><at>2009-01-01</at></log>`, ""},
	{logOpen + ` n="3"><at>2009-01-01</at></log>`, "cvc-attribute"},
	{logOpen + `><at>2009-01-01</at><at>2010-01-01</at></log>`, assertionsValid},
}

// TestDecode holds each contentRow's element's DecodeN and decodeN, and log's
// DecodeLog on logRows, to codec.Decode[N] on strict's backend: codec.Decode's
// outcome on each document is the row's, a document codec decodes is decided
// and one it does not is undecided, and decodeN answers each lexical as
// codec.Decode answers its document, a value reflect.DeepEqual to codec's or
// an error of the rule codec's cvc-type violation is caused by.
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
	for _, row := range logRows {
		check(log, []byte(row.doc), row.codec)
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
// codec.Decode on: lexicals of each element's type its assertions accept and
// reject, some around white space, outside a sized integer or an int64, and
// outside each type's lexical space.
var seeds = []string{
	"", " ", "x", "0", "-0", "+0", "1", "2", " 3 ", "-1", "-2", "-3", "007", "008", "499", "500", "501", "10", "11", "2147483646", "2147483647", "2147483648", "-2147483648", "-2147483649",
	"9223372036854775808", "18446744073709551616", "18446744073709551617", "-36893488147419103232", "1.0", "1e3",
	"a", "az", "abz", "zz", "ab", "abc", "xyz", "wxyz", "wxy", "\u00e9xyz", "\u00e9", "e\u0301", "\U0001F600", "1 00", "1\t00", "1 0 0", "%d", "%", "it's", "it''s",
	"2008-01-01", "2008-02-30", "2008-12-31", "2009-01-01", "2009-12-31", "2010-01-01", "2010-01-01Z", "2010-01-01+00:01", "2010-01-01-00:01", "2009-12-31-14:00", "2010-01-02+14:00", "2011-01-01", "2012-12-31", "2013-01-01", "2013-01-02+14:00", " 2008-06-01 ",
	"-0001-01-01", "-2008-01-01", "0003-01-01", "99999999999999999999-01-01", "-99999999999999999999-01-01", "2 4 6", "2 3 4", "a b",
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
// seeds and contentRows', skipping one that is not UTF-8 or holds a character
// outside XML 1.0's [2] Char, which xml.EscapeText writes as U+FFFD, so that
// its document holds another lexical.
func FuzzDifferential(f *testing.F) {
	for _, lexical := range seeds {
		f.Add(lexical)
	}
	for _, row := range contentRows {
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

// FuzzDecode runs log's checkEntry, and each element's, on fuzzed documents
// from logRows' and contentRows'.
func FuzzDecode(f *testing.F) {
	for _, row := range logRows {
		f.Add([]byte(row.doc))
	}
	for _, row := range contentRows {
		f.Add(document(f, row.local, row.lexical))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, el := range append(slices.Clone(elements), log) {
			el.check(t, schema, doc)
		}
	})
}
