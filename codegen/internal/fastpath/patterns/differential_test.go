package patterns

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

// The outcomes contentRows hold for a lexical a pattern facet rejects, and for
// one outside its type's lexical space that every pattern facet accepts.
const (
	patternValid  = "cvc-type: cvc-pattern-valid"
	datatypeValid = "cvc-type: cvc-datatype-valid"
)

// parseSchema parses this package's patterns.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("patterns.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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
	fmt.Fprintf(&b, `<%s xmlns="urn:patterns">`, local)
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

// element is one simple-type top-level element of patterns.xsd, or log, whose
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
// whose decodeN is decode, nil for log.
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

// elements are patterns.xsd's simple-type top-level elements, in document
// order: two of xs:boolean, one of each of the eight date and time types, and
// two more of xs:date, one with a bound and one under an explicitTimezone.
var elements = []element{
	elementOf("flag", decodeFlag, DecodeFlag),
	elementOf("yes", decodeYes, DecodeYes),
	elementOf("day", decodeDay, DecodeDay),
	elementOf("noon", decodeNoon, DecodeNoon),
	elementOf("clock", decodeClock, DecodeClock),
	elementOf("firstHalf", decodeFirstHalf, DecodeFirstHalf),
	elementOf("modern", decodeModern, DecodeModern),
	elementOf("december", decodeDecember, DecodeDecember),
	elementOf("early", decodeEarly, DecodeEarly),
	elementOf("spring", decodeSpring, DecodeSpring),
	elementOf("newYear", decodeNewYear, DecodeNewYear),
	elementOf("utc", decodeUtc, DecodeUtc),
}

// log is the element log, of a complex type whose child leaf is of stamp, a
// dateTime under a pattern, and whose attribute leaf is of word, a boolean
// under one.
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
// the misreading of the pattern stage its outcome fails under, regression
// where it guards against none.
type contentRow struct {
	local, lexical, codec, guard string
}

// The misreadings contentRows guard against.
const (
	// canonicalForm matches a pattern against the canonical form of the
	// value the Emitter's function maps the lexical to, not against the
	// lexical: a pattern may reject a lexical whose value's canonical form it
	// accepts (Datatypes §4.3.4.4, Note).
	canonicalForm = "pattern matched against the canonical form"
	// rawLexical matches a pattern against the lexical as the document
	// holds it, not against its whiteSpace-collapsed form (cvc-simple-type
	// clauses 1 and 2).
	rawLexical = "pattern matched against the raw lexical"
	// afterFunction runs the pattern stage after the Emitter's function, so a
	// lexical both reject is charged cvc-datatype-valid, not
	// cvc-pattern-valid as codec.Decode charges it.
	afterFunction = "pattern stage after the Emitter's function"
	// regression guards against no misreading.
	regression = "regression"
)

// contentRows are issue #4632's acceptance rows and their regression
// neighbours: under each of the nine types' patterns, a lexical the pattern
// and the grammar accept, decided equal; one only the pattern rejects,
// charged cvc-pattern-valid, xs:boolean's 1 and 0 and xs:time's 24:00:00
// among them, whose values' canonical forms the pattern accepts; one both
// reject, charged cvc-pattern-valid as codec.Decode charges it; one only the
// grammar rejects, charged cvc-datatype-valid; a lexical with leading and
// trailing white space, decided; patterns of two derivation steps, ANDed, and
// of two values of one step, ORed; a pattern ahead of a bound; and a pattern
// beside an explicitTimezone optional.
var contentRows = []contentRow{
	{"flag", "true", "", regression},
	{"flag", "false", "", regression},
	{"flag", "1", patternValid, canonicalForm},
	{"flag", "0", patternValid, canonicalForm},
	{"flag", " true ", "", rawLexical},
	{"flag", "x", patternValid, afterFunction},
	{"flag", "TRUE", patternValid, afterFunction},
	{"yes", "true", "", regression},
	{"yes", "false", patternValid, regression},
	{"yes", "1", patternValid, canonicalForm},
	{"day", "2020-01-01", "", regression},
	{"day", " 2020-01-01 ", "", rawLexical},
	{"day", "1999-01-01", patternValid, regression},
	{"day", "x", patternValid, afterFunction},
	{"day", "2020-13-01", datatypeValid, regression},
	{"noon", "2000-01-01T12:00:00Z", "", regression},
	{"noon", "2000-01-01T11:00:00Z", patternValid, regression},
	{"noon", "2000-01-01T12:61:00", datatypeValid, regression},
	{"clock", "23:59:59", "", regression},
	{"clock", "24:00:00", patternValid, canonicalForm},
	{"clock", "12:00:00Z", patternValid, regression},
	{"clock", "12:60:00", datatypeValid, regression},
	{"clock", "25:00:00", patternValid, afterFunction},
	{"firstHalf", "2000-06", "", regression},
	{"firstHalf", "2000-07", patternValid, regression},
	{"firstHalf", "2000-00", patternValid, afterFunction},
	{"modern", "1999", "", regression},
	{"modern", "2000", "", regression},
	{"modern", "2100", patternValid, regression},
	{"modern", "1999Z", patternValid, regression},
	{"december", "--12-25", "", regression},
	{"december", "--12-25Z", "", regression},
	{"december", "--11-25", patternValid, regression},
	{"december", "--12-32", datatypeValid, regression},
	{"early", "---05", "", regression},
	{"early", "---15", patternValid, regression},
	{"early", "---32", patternValid, afterFunction},
	{"early", "---00", datatypeValid, regression},
	{"spring", "--04", "", regression},
	{"spring", "--06", patternValid, regression},
	{"spring", "--04Z", patternValid, regression},
	{"newYear", "2020-01-01", "", regression},
	{"newYear", "2040-01-01", "cvc-type: cvc-maxInclusive-valid", regression},
	{"newYear", "2040-02-01", patternValid, regression},
	{"utc", "2020-01-01Z", "", regression},
	{"utc", " 2020-01-01Z ", "", rawLexical},
	{"utc", "2020-01-01", patternValid, regression},
	{"utc", "1999-01-01Z", patternValid, regression},
}

// logOpen opens log's document element in no prefix.
const logOpen = `<log xmlns="urn:patterns"`

// logRows are log's documents, as codecOutcome names codec.Decode's outcome
// on each: its attribute and child leaves each matching its pattern, around
// white space among them, decided, and an attribute or a child its pattern
// rejects, charged.
var logRows = []struct{ doc, codec string }{
	{logOpen + ` done="true"><at>2000-01-01T00:00:00Z</at></log>`, ""},
	{logOpen + ` done=" false "><at> 2000-01-01T00:00:00Z </at><at>2000-01-02T00:00:00Z</at></log>`, ""},
	{logOpen + `><at>2000-01-01T00:00:00Z</at></log>`, ""},
	{logOpen + ` done="1"><at>2000-01-01T00:00:00Z</at></log>`, "cvc-attribute"},
	{logOpen + `><at>2000-01-01T00:00:00</at></log>`, patternValid},
	{logOpen + `><at>2000-01-01T00:00:00+00:00</at></log>`, patternValid},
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
// codec.Decode on: each type's lexicals inside and outside its pattern,
// inside and outside its lexical space, with and without a timezoneOffset,
// and around white space, empty and stray.
var seeds = []string{
	"", " ", "x", "true", "false", "1", "0", "TRUE", " true ", "\ttrue\n", "t", "tr ue",
	"2020-01-01", "1999-01-01", "2020-13-01", "2020-01-01Z", " 2020-01-01Z ", "2020-01-01+00:00", "2040-01-01", "2030-01-01",
	"2000-01-01T12:00:00Z", "2000-01-01T12:00:00", "2000-01-01T11:00:00Z", "2000-01-01T12:61:00", "2000-01-01T24:00:00",
	"00:00:00", "23:59:59", "24:00:00", "12:00:00Z", "12:60:00", "25:00:00", "12:00:00.5",
	"2000-06", "2000-07", "2000-00", "2000-06Z", "1999", "2000", "2100", "1999Z", "02000",
	"--12-25", "--12-25Z", "--11-25", "--12-32", "--02-29",
	"---05", "---15", "---32", "---00", "---05+14:00", "--04", "--06", "--04Z", "--13",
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
