package floats

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/internal/deepequal"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// typeRule is cvc-type (Structures §3.3.4.4), the rule codec.Decode charges a
// rejected lexical to, its cause the rule the lexical failed (clause 3.1.3).
const typeRule xsderr.Rule = "cvc-type"

// datatypeValid is the outcome contentRows hold for a lexical outside its
// type's lexical space.
const datatypeValid = "cvc-type: cvc-datatype-valid"

// parseSchema parses this package's floats.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("floats.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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
	fmt.Fprintf(&b, `<%s xmlns="urn:floats">`, local)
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

// element is one simple-type top-level element of floats.xsd, or record,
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
// whose decodeN is decode, nil for record.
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

// elements are floats.xsd's simple-type top-level elements, in document
// order.
var elements = []element{
	elementOf("float", decodeFloat, DecodeFloat),
	elementOf("double", decodeDouble, DecodeDouble),
	elementOf("floatAtLeast", decodeFloatAtLeast, DecodeFloatAtLeast),
	elementOf("doubleAbove", decodeDoubleAbove, DecodeDoubleAbove),
	elementOf("floatAtMostNaN", decodeFloatAtMostNaN, DecodeFloatAtMostNaN),
	elementOf("floatAtMostHuge", decodeFloatAtMostHuge, DecodeFloatAtMostHuge),
	elementOf("doubleBelow", decodeDoubleBelow, DecodeDoubleBelow),
	elementOf("floatChoice", decodeFloatChoice, DecodeFloatChoice),
	elementOf("doubleChoice", decodeDoubleChoice, DecodeDoubleChoice),
	elementOf("floatDigits", decodeFloatDigits, DecodeFloatDigits),
	elementOf("doubleNarrow", decodeDoubleNarrow, DecodeDoubleNarrow),
	elementOf("floats", decodeFloats, DecodeFloats),
	elementOf("doubles", decodeDoubles, DecodeDoubles),
	elementOf("floatPairs", decodeFloatPairs, DecodeFloatPairs),
	elementOf("narrows", decodeNarrows, DecodeNarrows),
}

// record is the element record, of a complex type whose leaves are of
// xs:float, xs:double and doubleNarrow: a required child of each primitive,
// an optional child, a repeated child, an optional attribute and a required
// one.
var record = elementOf[Record]("record", nil, DecodeRecord)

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
// Emitter seam", a decided document's value compared with codec.Decode's,
// and an undecided one's with the zero N, by deepequal.Equal, and reports
// whether entry decided doc.
func checkEntry[N any](t testing.TB, schema *xsd.Schema, local string, entry func([]byte) (N, error), doc []byte) bool {
	t.Helper()
	got, err := entry(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || !deepequal.Equal(got, *new(N)) {
			t.Errorf("%s %q: Decode = (%#v, %v), want the zero value and an error wrapping errors.ErrUnsupported", local, doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[N](schema, strict.New(), doc)
	if cerr != nil || !deepequal.Equal(got, *want) {
		t.Errorf("%s %q: Decode decides %#v, codec.Decode gives (%#v, %v)", local, doc, got, want, cerr)
	}
	return true
}

// contentRow is one lexical TestDecode compares the element local's decodeN,
// DecodeN and codec.Decode on, the lexical as its document's content, and
// codec.Decode[N]'s outcome on that document, as codecOutcome names it, and
// the misreading of the float datatypes its outcome fails under, regression
// where it guards against none.
type contentRow struct {
	local, lexical, codec, guard string
}

// The misreadings contentRows guard against.
const (
	// overflowRejected rejects a numeral whose magnitude rounds beyond the
	// largest finite value, which floatingPointRound maps to ±INF.
	overflowRejected = "overflow rejected"
	// unguarded hands the lexical to strconv.ParseFloat with no grammar of
	// its own, which reads Inf, inf, Infinity, nan, hexadecimal and
	// underscored numerals.
	unguarded = "lexical handed to strconv.ParseFloat unguarded"
	// signedNaN admits a NaN with a sign, which floatRep has none of.
	signedNaN = "signed NaN admitted"
	// plusINFRejected admits INF and -INF alone, rejecting +INF.
	plusINFRejected = "+INF rejected"
	// doubleRounded rounds a float lexical to binary64 and then binary32.
	doubleRounded = "rounded twice"
	// zeroUnsigned maps a negative zero, or a negative numeral that
	// underflows, to +0.
	zeroUnsigned = "-0 as +0"
	// failingBound tests a bound by its failing comparison, which a NaN on
	// either side passes.
	failingBound = "bound tested by its failing comparison"
	// equalOnly matches an enumeration member by == alone, which no NaN
	// passes.
	equalOnly = "enumeration by == alone"
	// identicalOnly matches an enumeration member by identity alone, which
	// -0 against 0 fails.
	identicalOnly = "enumeration by identity alone"
	// mixedItems matches a list enumeration member item by item, each equal
	// or identical, admitting a list equal at one item and identical at
	// another.
	mixedItems = "list enumeration mixing equal and identical items"
	// patternAfter runs a pattern after the Emitter's function, charging
	// cvc-datatype-valid where cvc-pattern-valid is owed.
	patternAfter = "pattern after the function"
	// integerPattern runs xs:integer's pattern on a float, as a chain that
	// falls through to integer stages would.
	integerPattern = "xs:integer's pattern on a float"
	// regression guards against no misreading.
	regression = "regression"
)

// contentRows are issue #4630's guard rows and their regression neighbours:
// an overflow rounded to ±INF, the spellings of the special values outside
// floatRep rejected and +INF accepted, a lexical between two binary32
// values rounded once, signed zeros kept, bounds failed by a NaN on either
// side and passed by -0 where 0 passes, enumerations matching a member equal
// or identical, a list enumeration's items all equal or all identical, and a
// pattern charged before the function; each decided equal or charged as
// codec.Decode charges it.
var contentRows = []contentRow{
	{"float", "1e39", "", overflowRejected},
	{"float", "-1e39", "", overflowRejected},
	{"float", "3.4028236e38", "", overflowRejected},
	{"float", "3.4028235e38", "", integerPattern},
	{"double", "1e309", "", overflowRejected},
	{"float", "1e99999999999", "", overflowRejected},
	{"float", "+INF", "", plusINFRejected},
	{"double", "+INF", "", plusINFRejected},
	{"float", "INF", "", integerPattern},
	{"float", "-INF", "", integerPattern},
	{"float", "NaN", "", integerPattern},
	{"float", "+Inf", datatypeValid, unguarded},
	{"float", "inf", datatypeValid, unguarded},
	{"float", "Infinity", datatypeValid, unguarded},
	{"float", "nan", datatypeValid, unguarded},
	{"float", "0x1p0", datatypeValid, unguarded},
	{"float", "1_0", datatypeValid, unguarded},
	{"double", "Inf", datatypeValid, unguarded},
	{"float", "+NaN", datatypeValid, signedNaN},
	{"float", "-NaN", datatypeValid, signedNaN},
	{"double", "-NaN", datatypeValid, signedNaN},
	{"float", "", datatypeValid, integerPattern},
	{"float", ".", datatypeValid, integerPattern},
	{"float", "e5", datatypeValid, integerPattern},
	{"float", "1e", datatypeValid, integerPattern},
	{"float", "1e+", datatypeValid, integerPattern},
	{"float", "-", datatypeValid, integerPattern},
	{"float", "1.", "", integerPattern},
	{"float", ".5", "", integerPattern},
	{"float", "1.e3", "", integerPattern},
	{"float", "+.5e-3", "", integerPattern},
	{"float", "1.000000059604644775390626", "", doubleRounded},
	{"double", "1.000000000000000111022302462515654042363166809082031251", "", integerPattern},
	{"float", "-0", "", zeroUnsigned},
	{"float", "-1e-50", "", zeroUnsigned},
	{"double", "-1e-400", "", zeroUnsigned},
	{"float", "1e-50", "", integerPattern},
	{"floatAtLeast", "1.10000001", "", integerPattern},
	{"floatAtLeast", "1.0999999", "cvc-type: cvc-minInclusive-valid", integerPattern},
	{"floatAtLeast", "NaN", "cvc-type: cvc-minInclusive-valid", failingBound},
	{"doubleAbove", "0", "cvc-type: cvc-minExclusive-valid", regression},
	{"doubleAbove", "-0", "cvc-type: cvc-minExclusive-valid", regression},
	{"doubleAbove", "NaN", "cvc-type: cvc-minExclusive-valid", failingBound},
	{"doubleAbove", "1e-320", "", integerPattern},
	{"doubleAbove", "INF", "", integerPattern},
	{"floatAtMostNaN", "NaN", "cvc-type: cvc-maxInclusive-valid", failingBound},
	{"floatAtMostNaN", "1", "cvc-type: cvc-maxInclusive-valid", failingBound},
	{"floatAtMostHuge", "INF", "", integerPattern},
	{"floatAtMostHuge", "1e39", "", overflowRejected},
	{"floatAtMostHuge", "NaN", "cvc-type: cvc-maxInclusive-valid", failingBound},
	{"doubleBelow", "0", "cvc-type: cvc-maxExclusive-valid", regression},
	{"doubleBelow", "-0", "cvc-type: cvc-maxExclusive-valid", regression},
	{"doubleBelow", "-1e-320", "", integerPattern},
	{"doubleBelow", "NaN", "cvc-type: cvc-maxExclusive-valid", failingBound},
	{"floatChoice", "NaN", "", equalOnly},
	{"floatChoice", "-0", "", identicalOnly},
	{"floatChoice", "0", "", regression},
	{"floatChoice", "1", "cvc-type: cvc-enumeration-valid", regression},
	{"doubleChoice", "0", "", identicalOnly},
	{"doubleChoice", "+INF", "", plusINFRejected},
	{"doubleChoice", "1.50", "", integerPattern},
	{"doubleChoice", "NaN", "cvc-type: cvc-enumeration-valid", integerPattern},
	{"floatDigits", "12", "", regression},
	{"floatDigits", "1.5", "cvc-type: cvc-pattern-valid", regression},
	{"floatDigits", "INF", "cvc-type: cvc-pattern-valid", regression},
	{"floatDigits", "x", "cvc-type: cvc-pattern-valid", patternAfter},
	{"doubleNarrow", "1", "", regression},
	{"doubleNarrow", "2", "", regression},
	{"doubleNarrow", "1E0", "", integerPattern},
	{"doubleNarrow", "1e0", "cvc-type: cvc-pattern-valid", regression},
	{"doubleNarrow", "0", "cvc-type: cvc-minExclusive-valid", regression},
	{"doubleNarrow", "500", "cvc-type: cvc-maxInclusive-valid", regression},
	{"doubleNarrow", "3", "cvc-type: cvc-enumeration-valid", regression},
	{"floats", "1 NaN -0 +INF", "", plusINFRejected},
	{"floats", "", "", regression},
	{"floats", " 1.5\t2 ", "", integerPattern},
	{"floats", "1 inf", datatypeValid, unguarded},
	{"doubles", "-0 1e309 -1e-400", "", zeroUnsigned},
	{"floatPairs", "NaN 0", "", equalOnly},
	{"floatPairs", "NaN  0", "", equalOnly},
	{"floatPairs", "1 -0", "", identicalOnly},
	{"floatPairs", "NaN -0", "cvc-type: cvc-enumeration-valid", mixedItems},
	{"floatPairs", "0 NaN", "cvc-type: cvc-enumeration-valid", integerPattern},
	{"narrows", "1 2.0", "", integerPattern},
	{"narrows", "5", "", regression},
	{"narrows", "2 1", "cvc-type: cvc-enumeration-valid", regression},
	{"narrows", "1 1e0", "cvc-type: cvc-pattern-valid", regression},
}

// recordOpen opens record's document element in no prefix, its required
// attribute carried.
const recordOpen = `<record xmlns="urn:floats" scale="-0"`

// recordRows are record's documents, as codecOutcome names codec.Decode's
// outcome on each: its optional attribute and child absent and present, and
// its repeated child absent and repeated, decided; and a leaf codec rejects,
// a leaf failing a facet and an absent required attribute, undecided.
var recordRows = []struct{ doc, codec string }{
	{recordOpen + `><float>1e39</float><double>NaN</double></record>`, ""},
	{recordOpen + ` weight=" +INF "><float>-0</float><double>-1e-400</double><narrow>2</narrow><sample>NaN</sample><sample> 1 </sample></record>`, ""},
	{recordOpen + `><float>1</float><double>1</double><narrow>3</narrow></record>`, "cvc-type: cvc-enumeration-valid"},
	{recordOpen + `><float>inf</float><double>1</double></record>`, datatypeValid},
	{recordOpen + ` weight="nan"><float>1</float><double>1</double></record>`, "cvc-attribute"},
	{`<record xmlns="urn:floats"><float>1</float><double>1</double></record>`, "cvc-complex-type"},
}

// TestDecode holds each contentRow's element's DecodeN and decodeN, and
// record's DecodeRecord on recordRows, to codec.Decode[N] on strict's
// backend: codec.Decode's outcome on each document is the row's, a document
// codec decodes is decided and one it does not is undecided, and decodeN
// answers each lexical as codec.Decode answers its document, a value
// deepequal.Equal to codec's or an error of the rule codec's cvc-type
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
	for _, row := range recordRows {
		check(record, []byte(row.doc), row.codec)
	}
}

// TestDecodeValues pins, apart from codec.Decode, the values of the rows
// guarding against an overflow rejected, +INF rejected, a lexical rounded
// twice and a zero's sign dropped, and of their neighbours, by their bits:
// 1e39 and 3.4028236e38 as xs:float are +Inf, 7f800000, and 3.4028235e38
// the greatest finite binary32, 7f7fffff; +INF is +Inf;
// 1.000000059604644775390626 is 3f800001, where
// float32(strconv.ParseFloat(lexical, 64)) gives 3f800000, and its binary64
// counterpart, 1 + 2^-53 and a little, is 3ff0000000000001; -0 and -1e-50
// are 80000000 and 1e-50 is 0; and a list of no item is an empty, non-nil
// list.
func TestDecodeValues(t *testing.T) {
	for _, tc := range []struct {
		lexical string
		bits    uint32
	}{
		{"1e39", 0x7f800000}, {"3.4028236e38", 0x7f800000}, {"3.4028235e38", 0x7f7fffff}, {"+INF", 0x7f800000},
		{"1.000000059604644775390626", 0x3f800001}, {"-0", 0x80000000}, {"-1e-50", 0x80000000}, {"1e-50", 0},
	} {
		f, err := DecodeFloat(document(t, "float", tc.lexical))
		if got := math.Float32bits(float32(f)); err != nil || got != tc.bits {
			t.Errorf("DecodeFloat(%s) = (%#x, %v), want %#x", tc.lexical, got, err, tc.bits)
		}
	}
	const halfwayAndALittle = "1.000000000000000111022302462515654042363166809082031251"
	d, err := DecodeDouble(document(t, "double", halfwayAndALittle))
	if got := math.Float64bits(float64(d)); err != nil || got != 0x3ff0000000000001 {
		t.Errorf("DecodeDouble(%s) = (%#x, %v), want 0x3ff0000000000001", halfwayAndALittle, got, err)
	}
	if l, err := DecodeFloats(document(t, "floats", "")); err != nil || l == nil || len(l) != 0 {
		t.Errorf("DecodeFloats(\"\") = (%#v, %v), want an empty, non-nil Floats", l, err)
	}
}

// disagreements fails, and counts one, where el's decodeN and codec.Decode
// on lexical's document disagree: a value disagreement where one accepts it
// and the other does not or both do with values deepequal.Equal tells
// apart, and a rule disagreement where both reject it under different rules.
func disagreements(t testing.TB, schema *xsd.Schema, el element, lexical string) int {
	t.Helper()
	got, outcome := el.decode(lexical)
	want, wantOutcome := el.decoded(schema, document(t, el.local, lexical))
	if outcome != wantOutcome || !deepequal.Equal(got, want) {
		t.Errorf("%s %q: decode answers (%#v, %q), codec.Decode (%#v, %q)", el.local, lexical, got, outcome, want, wantOutcome)
		return 1
	}
	return 0
}

// seeds are the lexicals TestDifferential holds every element's decodeN to
// codec.Decode on, and TestParseDifferential parseFloat and parseDouble to
// strict's Parse: the special values in and out of floatRep, signed and of
// every letter case; numerals with and without each part, a point, digits
// either side of it and an exponent of either letter and sign; magnitudes
// beyond the range and below the smallest subnormal, of either sign;
// lexicals between two binary32 or two binary64 values, at, above and below
// the halfway point; strconv.ParseFloat's own extensions; stray bytes and
// white space; and the bounds and members of floats.xsd, as lists of items
// too.
var seeds = []string{
	"", " ", "\t", "INF", "+INF", "-INF", "NaN", "+NaN", "-NaN", "nan", "NAN", "inf", "Inf", "+Inf", "-inf", "INFINITY",
	"Infinity", "infinity", "-Infinity", "INF ", " NaN", "IN", "NaNa", "0", "-0", "+0", "00", "0.0", "-0.0", "0.0E0", "-0.0E0",
	"1", "+1", "-1", "1.", ".5", "-.5", "+.5e-3", ".", "-.", "+", "-", "e", "E5", "e5", "1e", "1E", "1e+", "1e-", "1e+5", "1E-5",
	"1.e3", "1.5e", "1.5.5", "1..5", "1e5.5", "1e5e5", "--1", "+-1", "1+", "1 2", "1e 2", " 1", "1 ", "0x1p0", "0x10", "0X1P-2",
	"1_0", "1_000.5", "0b1", "0o7", "1.1", "1.10000001", "1.0999999", "1.5", "1.50", "2", "2.0", "3", "5", "12", "100", "100.0",
	"100.00000000000001", "500", "1e39", "-1e39", "3.4028235e38", "3.4028236e38", "3.40282356779733661637539395458142568448e38",
	"3.40282356779733661637539395458142568449e38", "1e309", "-1e309", "1.7976931348623157e308", "1.7976931348623158e308",
	"1.7976931348623159e308", "1e99999999999", "-1e99999999999", "1e-99999999999", "1e-50", "-1e-50", "1e-400", "-1e-400",
	"1e-320", "-1e-320", "1.4e-45", "7e-46", "7.1e-46", "1e-45", "4.9e-324", "2.4e-324", "2.5e-324",
	"1.000000059604644775390625", "1.000000059604644775390626", "1.000000059604644775390624", "1.00000017881393432617187499",
	"1.0000001788139343261718750", "1.000000000000000111022302462515654042363166809082031250",
	"1.000000000000000111022302462515654042363166809082031251", "1.000000000000000111022302462515654042363166809082031249",
	"0.1", "0.2", "0.3", "123456789012345678901234567890", "x", "1x", "\uff11", "1\u00a0", "NaN 0", "NaN  0", "NaN -0", "0 NaN",
	"1 -0", "1 0", "1 2.0", "2 1", "1 1e0", "1 NaN -0 +INF", "-0 1e309 -1e-400", "1 inf",
}

// TestDifferential holds each element's decodeN to codec.Decode[N] on
// strict's backend over seeds and contentRows' lexicals: 0 disagreements.
func TestDifferential(t *testing.T) {
	schema := parseSchema(t)
	lexicals := slices.Clone(seeds)
	for _, row := range contentRows {
		lexicals = append(lexicals, row.lexical)
	}
	n := 0
	for _, el := range elements {
		for _, lexical := range lexicals {
			n += disagreements(t, schema, el, lexical)
		}
	}
	t.Logf("%d lexicals on %d elements: %d disagreements", len(lexicals), len(elements), n)
}

// TestParseDifferential holds parseFloat and parseDouble, the functions the
// xs:float and xs:double Emitters write, to the Parse of strict's Mapping
// for each datatype over seeds, each lexical given as it is, no whiteSpace
// collapse ahead of it: the function accepts a lexical Parse accepts, giving
// a float of the bits Parse's value holds, every NaN one, and rejects one
// Parse rejects, with the same Rule and error text. 0 disagreements.
func TestParseDifferential(t *testing.T) {
	backend := strict.New()
	n := 0
	for _, datatype := range []struct {
		local string
		parse func(lexical []byte) (float64, error)
	}{
		{"float", func(lexical []byte) (float64, error) {
			v, err := parseFloat(lexical)
			return float64(v), err
		}},
		{"double", parseDouble},
	} {
		m, ok := backend.Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: datatype.local})
		if !ok {
			t.Fatalf("strict.New() has no Mapping for xs:%s", datatype.local)
		}
		for _, lexical := range seeds {
			got, err := datatype.parse([]byte(lexical))
			want, werr := m.Parse(lexical, nil)
			if agree(got, err, want, werr) {
				continue
			}
			n++
			t.Errorf("xs:%s %q: the emitted function answers (%v, %v), Parse (%#v, %v)", datatype.local, lexical, got, err, want, werr)
		}
	}
	t.Logf("%d seeds on 2 datatypes: %d disagreements", len(seeds), n)
}

// agree reports whether got and err, an emitted function's answer widened
// to float64, are want and werr, its Mapping's Parse's: both errors
// *xsderr.Error of one Rule and one text, or neither an error and got the
// float want holds, by deepequal.Floats.
func agree(got float64, err error, want value.Value, werr error) bool {
	var e, we *xsderr.Error
	switch {
	case err != nil && werr != nil:
		return errors.As(err, &e) && errors.As(werr, &we) && e.Rule == we.Rule && err.Error() == werr.Error()
	case err != nil || werr != nil:
		return false
	}
	return deepequal.Floats(got, reflect.ValueOf(want).Float())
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
		if _, err := codec.Decode[Float](schema, strict.New(), document(t, "float", lexical)); err != nil && codec.ViolationsOf(err) == nil {
			t.Skip("codec.Decode does not assess the document")
		}
		for _, el := range elements {
			disagreements(t, schema, el, lexical)
		}
	})
}

// FuzzDecode runs record's checkEntry, and each element's, on fuzzed
// documents from recordRows' and contentRows'.
func FuzzDecode(f *testing.F) {
	for _, row := range recordRows {
		f.Add([]byte(row.doc))
	}
	for _, row := range contentRows {
		f.Add(document(f, row.local, row.lexical))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, el := range append(slices.Clone(elements), record) {
			el.check(t, schema, doc)
		}
	})
}
