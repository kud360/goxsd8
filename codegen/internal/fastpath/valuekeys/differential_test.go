package valuekeys

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/internal/deepequal"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's valuekeys.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("valuekeys.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// document is the document whose element, local in urn:valuekeys, holds content.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:valuekeys" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + local + `>`)
}

// values is the content of a v for each of vs, separated by spaces, and then an
// r for each of rs.
func values(vs, rs string) string {
	var b strings.Builder
	for _, v := range strings.Fields(vs) {
		b.WriteString("<v>" + v + "</v>")
	}
	for _, r := range strings.Fields(rs) {
		b.WriteString("<r>" + r + "</r>")
	}
	return b.String()
}

// valueEntry is the entry of a document element named for a datatype, and its
// contents, each the v and the r of one as values takes them: valid, those
// codec.Decode decodes, and charged, those it charges cvc-identity-constraint,
// two v equal or identical (clause 4.1) or an r that no v is (clause 4.3). A
// comment names a comparison of the Go values a row misreads the datatype under.
type valueEntry struct {
	entry
	valid, charged [][2]string
}

var valueEntries = []valueEntry{
	{entryOf("double", DecodeDouble), [][2]string{
		{"1 2", "2"}, {"NaN 0 INF -INF", ""},
		// Go's ==.
		{"NaN", "NaN"},
		// The value's bits.
		{"0", "-0"},
		{"0.1", "1E-1"},
	}, [][2]string{
		// Go's ==.
		{"NaN NaN", ""},
		// The value's bits.
		{"0 -0", ""},
		// Of no comparison, the two being one Go value.
		{"1 1.0", ""},
		{"1", "2"}, {"1", "NaN"},
	}},
	{entryOf("float", DecodeFloat), [][2]string{
		{"1 2", ""}, {"NaN 0", "-0 NaN"},
		{"16777216 16777218", ""},
	}, [][2]string{
		{"NaN NaN", ""}, {"0 -0", ""},
		// Two xs:doubles of one xs:float.
		{"16777216 16777217", ""},
		{"1", "2"},
	}},
	{entryOf("date", DecodeDate), [][2]string{
		// The instant alone, its offset left out.
		{"2000-01-01 2000-01-01Z", ""},
		{"2000-01-01 2000-01-02", ""},
		{"2000-01-01+13:00", "1999-12-31-11:00"},
		{"2000-01-01Z", "2000-01-01+00:00"},
	}, [][2]string{
		{"2000-01-01Z 2000-01-01+00:00", ""},
		// The fields one by one.
		{"2000-01-01+13:00 1999-12-31-11:00", ""},
		{"2000-01-01 2000-01-01", ""},
		{"99999999999999999999-01-01Z 99999999999999999999-01-01-00:00", ""},
		{"2000-01-01Z", "2000-01-01"}, {"2000-01-01", "2000-01-01Z"},
	}},
	{entryOf("time", DecodeTime), [][2]string{
		// The instant alone, its offset left out.
		{"12:00:00 12:00:00Z", ""},
		// The time of day modulo 24 hours.
		{"23:00:00-02:00 01:00:00Z", ""},
		{"12:00:00Z", "13:00:00+01:00"},
		{"24:00:00", "00:00:00"},
		{"12:00:00.5 12:00:00.25", "12:00:00.50"},
	}, [][2]string{
		// The fields one by one.
		{"12:00:00Z 13:00:00+01:00", ""}, {"00:00:00Z 14:00:00+14:00", ""},
		// The address of the seconds.
		{"24:00:00 00:00:00", ""},
		{"12:00:00Z", "12:00:00"},
	}},
	{entryOf("dateTime", DecodeDateTime), [][2]string{
		{"2000-01-01T00:00:00 2000-01-01T00:00:00Z", "2000-01-01T01:00:00+01:00"},
	}, [][2]string{
		{"2000-01-01T00:00:00Z 2000-01-01T01:00:00+01:00", ""}, {"1999-12-31T24:00:00 2000-01-01T00:00:00", ""},
		{"2000-01-01T00:00:00", "2000-01-01T00:00:00Z"},
	}},
	{entryOf("gYearMonth", DecodeGYearMonth), [][2]string{
		{"2000-01 2000-02 2000-01Z", "2000-01-00:00"},
	}, [][2]string{
		{"2000-01Z 2000-01+00:00", ""}, {"2000-01", "2000-01Z"},
	}},
	{entryOf("gYear", DecodeGYear), [][2]string{
		{"2000 2001 2000Z", "2000-00:00"},
	}, [][2]string{
		{"2000Z 2000+00:00", ""}, {"2000", "2000Z"},
	}},
	{entryOf("gMonthDay", DecodeGMonthDay), [][2]string{
		{"--02-29 --02-28 --02-29Z", ""}, {"--01-02+13:00", "--01-01-11:00"},
	}, [][2]string{
		{"--01-02+13:00 --01-01-11:00", ""}, {"--02-29", "--02-29Z"},
	}},
	{entryOf("gDay", DecodeGDay), [][2]string{
		{"---31 ---30 ---31Z", ""}, {"---02+13:00", "---01-11:00"},
	}, [][2]string{
		{"---02+13:00 ---01-11:00", ""}, {"---01", "---01Z"},
	}},
	{entryOf("gMonth", DecodeGMonth), [][2]string{
		{"--01 --02 --01Z", "--01-00:00"},
	}, [][2]string{
		{"--01Z --01+00:00", ""}, {"--01", "--01Z"},
	}},
	{entryOf("dateTimeStamp", DecodeDateTimeStamp), [][2]string{
		{"2000-01-01T00:00:00Z 2000-01-01T01:00:00Z", "2000-01-01T01:00:00+01:00"},
	}, [][2]string{
		{"2000-01-01T00:00:00Z 2000-01-01T01:00:00+01:00", ""},
		{"2000-01-01T00:00:00Z", "2000-01-01T00:00:00+01:00"},
	}},
	{entryOf("duration", DecodeDuration), [][2]string{
		// The seconds alone.
		{"P1M -P1M", ""},
		// The months alone.
		{"P1D PT25H", ""},
		// Of no comparison: incomparable, and so unequal (Datatypes §3.3.6.1).
		{"P1M P30D", ""},
		{"P1M P1D", "P0Y1M PT24H"},
	}, [][2]string{
		{"P1D PT24H", ""}, {"P1Y P12M", ""}, {"P0M PT0S", ""},
		{"P1M", "P30D"},
	}},
	{entryOf("dayTimeDuration", DecodeDayTimeDuration), [][2]string{
		{"P1D PT25H", ""}, {"P1D", "PT24H"},
	}, [][2]string{
		// The address of the seconds.
		{"P1D PT24H", ""},
		{"P1D", "PT25H"},
	}},
	{entryOf("yearMonthDuration", DecodeYearMonthDuration), [][2]string{
		{"P1Y P13M", ""}, {"P1Y", "P12M"},
	}, [][2]string{
		// The address of the months.
		{"P1Y P12M", ""},
		{"P1Y", "P13M"},
	}},
}

// shapeEntry is the entry of a document element that reaches its values another
// way, and its contents, valid and charged as a valueEntry's are.
type shapeEntry struct {
	entry
	valid, charged []string
}

// distinct is two t, two f and two d, those of each name distinct, and sameT,
// sameF and sameD two of one name equal and differing in lexical form.
const (
	distinct = `<t>2000-01-01T00:00:00Z</t><t>2000-01-01T01:00:00Z</t><f>0</f><f>1</f><d>P1D</d><d>PT25H</d>`
	sameT    = `<t>2000-01-01T00:00:00Z</t><t>2000-01-01T01:00:00+01:00</t>`
	sameF    = `<f>0</f><f>-0</f>`
	sameD    = `<d>P1D</d><d>PT24H</d>`
)

var shapeEntries = []shapeEntry{
	{entryOf("attrs", DecodeAttrs), []string{
		// Equal but for one of the three.
		`<item t="2000-01-01T00:00:00Z" f="0" d="P1D"/><item t="2000-01-01T01:00:00Z" f="0" d="P1D"/>`,
		`<item t="2000-01-01T00:00:00Z" f="0" d="P1D"/><item t="2000-01-01T00:00:00Z" f="1" d="P1D"/>`,
		`<item t="2000-01-01T00:00:00Z" f="0" d="P1D"/><item t="2000-01-01T00:00:00Z" f="0" d="P2D"/>`,
		`<item/><item/>`,
	}, []string{`<item t="2000-01-01T00:00:00Z" f="0" d="P1D"/><item t="2000-01-01T01:00:00+01:00" f="-0" d="PT24H"/>`}},
	{entryOf("two", DecodeTwo), []string{
		`<item s="a" b="2000-01-01"/><item s="a" b="2000-01-01Z"/><item s="b" b="2000-01-01"/><item s="a"/><item s="a"/>`,
	}, []string{`<item s="a" b="2000-01-01+13:00"/><item s="a" b="1999-12-31-11:00"/>`}},
	{entryOf("nils", DecodeNils,
		codec.WithBranches[Nillable[DateTimeStamp2, struct{}]](Nilled[DateTimeStamp2, struct{}]{}, Content[DateTimeStamp2, struct{}]{}),
		codec.WithBranches[Nillable[float64, struct{}]](Nilled[float64, struct{}]{}, Content[float64, struct{}]{}),
		codec.WithBranches[Nillable[DayTimeDuration2, struct{}]](Nilled[DayTimeDuration2, struct{}]{}, Content[DayTimeDuration2, struct{}]{})), []string{
		// A nilled element has no value and is no member, so equals no other.
		`<t>2000-01-01T00:00:00Z</t><t xsi:nil="true"/><t xsi:nil="true"/><f>0</f><f xsi:nil="true"/><f xsi:nil="true"/><d>PT0S</d><d xsi:nil="true"/><d xsi:nil="true"/>`,
		distinct,
	}, []string{sameT, sameF, sameD}},
	{entryOf("many", DecodeMany), []string{
		`<g><t>2000-01-01T00:00:00Z</t><f>0</f><d>P1D</d></g><g><t>2000-01-01T01:00:00Z</t><f>1</f><d>P2D</d></g><g/><g/>`,
	}, []string{
		`<g><t>2000-01-01T00:00:00Z</t></g><g><t>2000-01-01T01:00:00+01:00</t></g>`,
		`<g><f>0</f></g><g><f>-0</f></g>`,
		`<g><d>P1D</d></g><g><d>PT24H</d></g>`,
		// Two of one g (clause 3).
		`<g><f>0</f><f>1</f></g>`,
	}},
	{entryOf("kids", DecodeKids), []string{`<g>` + distinct + `</g><g>` + distinct + `</g>`},
		[]string{`<g>` + sameT + `</g>`, `<g>` + sameF + `</g>`, `<g/><g>` + sameD + `</g>`}},
	{entryOf("alt", DecodeAlt, codec.WithBranches[AltChoice](AltChoiceT{}, AltChoiceF{}, AltChoiceD{})),
		[]string{distinct}, []string{sameT, sameF, sameD}},
	{entryOf("simple", DecodeSimple), []string{`<item>2000-01-01T00:00:00Z</item><item>2000-01-01T01:00:00Z</item>`},
		[]string{`<item>2000-01-01T00:00:00Z</item><item>2000-01-01T01:00:00+01:00</item>`}},
	{entryOf("restr", DecodeRestr), []string{distinct}, []string{sameT, sameF, sameD}},
	{entryOf("skips", DecodeSkips), []string{`<v>2000-01-01</v><x xmlns="urn:x">2000-01-01</x><v>2000-01-01Z</v>`},
		[]string{`<v>2000-01-01Z</v><x xmlns="urn:x"/><v>2000-01-01+00:00</v>`}},
	{entryOf("beside", DecodeBeside), []string{`<x xmlns="urn:x"/><g>` + distinct + `</g>`},
		[]string{`<g>` + sameT + `</g>`, `<x xmlns="urn:x"/><g>` + sameF + `</g>`, `<g>` + sameD + `</g><x xmlns="urn:x"/>`}},
}

// codecOutcome names err, codec.Decode's error: "" for none, "decline" for a
// *codec.DeclineError, the Rule of its first violation for a charged
// instance, the Rule of an *xsderr.Error for a source fault, and the text of
// any other error.
func codecOutcome(err error) string {
	var decline *codec.DeclineError
	var source *xsderr.Error
	switch violations := codec.ViolationsOf(err); {
	case err == nil:
		return ""
	case errors.As(err, &decline):
		return "decline"
	case len(violations) > 0:
		return string(violations[0].Rule)
	case errors.As(err, &source):
		return string(source.Rule)
	}
	return err.Error()
}

// entry is one declaration's entry under test: the local name of its document
// element, and check, which fails unless the entry keeps on doc both arms of the
// entry contract package codegen's doc states under "The Emitter seam", and
// reports whether it decided doc and codec.Decode's outcome on it.
type entry struct {
	local string
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with options. Two values are compared by deepequal.Equal, under which NaN
// equals itself.
func entryOf[T any](local string, decode func([]byte) (T, error), options ...codec.Option) entry {
	return entry{local, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		t.Helper()
		want, cerr := codec.Decode[T](schema, strict.New(), doc, options...)
		got, err := decode(doc)
		if err != nil {
			var zero T
			if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
				t.Errorf("%q: the entry of %T answers (%+v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, got, err)
			}
			return false, codecOutcome(cerr)
		}
		if cerr != nil || !deepequal.Equal(got, *want) {
			t.Errorf("%q: the entry of %T decides %+v, codec.Decode gives (%+v, %v)", doc, got, got, want, cerr)
		}
		return true, codecOutcome(cerr)
	}}
}

// row is one content TestDecode runs e on, and codec.Decode's outcome on it.
type row struct {
	e              entry
	content, codec string
}

// allRows are valueEntries' and shapeEntries' contents, in order.
func allRows() []row {
	const charge = "cvc-identity-constraint"
	var rows []row
	for _, e := range valueEntries {
		for _, c := range e.valid {
			rows = append(rows, row{e.entry, values(c[0], c[1]), ""})
		}
		for _, c := range e.charged {
			rows = append(rows, row{e.entry, values(c[0], c[1]), charge})
		}
	}
	for _, e := range shapeEntries {
		for _, c := range e.valid {
			rows = append(rows, row{e.entry, c, ""})
		}
		for _, c := range e.charged {
			rows = append(rows, row{e.entry, c, charge})
		}
	}
	return rows
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// contents: codec.Decode's outcome is the row's, each valid document is decided,
// to codec.Decode's value, and each charged one is undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, r := range allRows() {
		doc := document(r.e.local, r.content)
		decided, outcome := r.e.check(t, schema, doc)
		if outcome != r.codec || decided != (r.codec == "") {
			t.Errorf("%q: codec.Decode's outcome is %q and the entry decides it %t, the row says %q", doc, outcome, decided, r.codec)
		}
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every row; an
// entry leaves a document of another root undecided, which check accepts.
func FuzzDecode(f *testing.F) {
	rows := allRows()
	for _, r := range rows {
		f.Add(document(r.e.local, r.content))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range valueEntries {
			e.check(t, schema, doc)
		}
		for _, e := range shapeEntries {
			e.check(t, schema, doc)
		}
	})
}
