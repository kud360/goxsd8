package uris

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

// parseSchema parses this package's uris.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("uris.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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
	fmt.Fprintf(&b, `<%s xmlns="urn:uris">`, local)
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

// element is one simple-type top-level element of uris.xsd, or record, whose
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

// elements are uris.xsd's simple-type top-level elements, in document order.
var elements = []element{
	elementOf("uri", decodeUri, DecodeUri),
	elementOf("exact", decodeExact, DecodeExact),
	elementOf("atLeast", decodeAtLeast, DecodeAtLeast),
	elementOf("atMost", decodeAtMost, DecodeAtMost),
	elementOf("schemed", decodeSchemed, DecodeSchemed),
	elementOf("spaced", decodeSpaced, DecodeSpaced),
	elementOf("chosen", decodeChosen, DecodeChosen),
	elementOf("restated", decodeRestated, DecodeRestated),
	elementOf("uris", decodeUris, DecodeUris),
	elementOf("pair", decodePair, DecodePair),
	elementOf("shorts", decodeShorts, DecodeShorts),
}

// record is the element record, of a complex type whose leaves are of
// xs:anyURI, short and xs:string: a required child, a repeated child, an
// optional child of xs:string, an optional attribute and a required one.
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
// the misreading of xs:anyURI its outcome fails under, regression where it
// guards against none.
type contentRow struct {
	local, lexical, codec, guard string
}

// The misreadings contentRows guard against.
const (
	// preserved reads xs:anyURI's whiteSpace as xs:string's preserve, not
	// its fixed collapse (Datatypes §3.3.17.3).
	preserved = "whiteSpace preserve"
	// byteCount measures a length facet in UTF-8 bytes, not characters
	// (cvc-length-valid clause 1.1).
	byteCount = "length in bytes"
	// percentDecoded measures a length facet on the IRI a percent-encoded
	// lexical decodes to.
	percentDecoded = "length after percent-decoding"
	// uriSyntax rejects a lexical that is no RFC 3986 URI or RFC 3987 IRI,
	// which Datatypes §3.3.17.2 disclaims checking.
	uriSyntax = "URI syntax checked"
	// regression guards against no misreading.
	regression = "regression"
)

// contentRows are issue #4631's guard rows and their regression neighbours:
// leading, trailing and interior white space collapsed before a pattern, an
// enumeration and a length facet are tested and before the value is kept; a
// length, minLength and maxLength measured in characters, a non-ASCII and an
// astral character counting one and a percent-encoded octet three; lexicals
// no URI scheme admits decided; and a list split at each run of white space,
// its length counted in items and its items' in characters; each decided
// equal or charged as codec.Decode charges it.
var contentRows = []contentRow{
	{"uri", " http://example.com/ ", "", preserved},
	{"uri", "a\t\n b", "", preserved},
	{"uri", "", "", regression},
	{"uri", ":::", "", uriSyntax},
	{"uri", "%zz", "", uriSyntax},
	{"uri", "http://é/", "", uriSyntax},
	{"spaced", " a \t b ", "", preserved},
	{"spaced", "ab", "cvc-type: cvc-pattern-valid", regression},
	{"schemed", "urn:x", "", regression},
	{"schemed", " urn:x", "", preserved},
	{"schemed", "x", "cvc-type: cvc-pattern-valid", regression},
	{"chosen", "a b", "", regression},
	{"chosen", "  a  b ", "", preserved},
	{"chosen", "http://example.com/ ", "", preserved},
	{"chosen", "ab", "cvc-type: cvc-enumeration-valid", regression},
	{"chosen", "http://example.com", "cvc-type: cvc-enumeration-valid", regression},
	{"exact", "ééé", "", byteCount},
	{"exact", "a𝄞b", "", byteCount},
	{"exact", "éé", "cvc-type: cvc-length-valid", regression},
	{"exact", " a  b ", "", preserved},
	{"exact", "%41", "", percentDecoded},
	{"atMost", "%C3%A9", "cvc-type: cvc-maxLength-valid", percentDecoded},
	{"atLeast", "é", "cvc-type: cvc-minLength-valid", byteCount},
	{"atLeast", " a ", "cvc-type: cvc-minLength-valid", preserved},
	{"atLeast", "ab", "", regression},
	{"atMost", "ééé", "", byteCount},
	{"atMost", "%41", "", regression},
	{"atMost", "abcd", "cvc-type: cvc-maxLength-valid", regression},
	{"atMost", " ab ", "", preserved},
	{"restated", "éé", "", byteCount},
	{"restated", "", "cvc-type: cvc-minLength-valid", regression},
	{"restated", "abc", "cvc-type: cvc-maxLength-valid", regression},
	{"uris", "a  b\tc", "", regression},
	{"uris", " ", "", regression},
	{"pair", "a b", "", regression},
	{"pair", "a", "cvc-type: cvc-length-valid", regression},
	{"pair", "a b c", "cvc-type: cvc-length-valid", regression},
	{"shorts", "ab é𝄞 x", "", byteCount},
	{"shorts", "abc", "cvc-type: cvc-maxLength-valid", regression},
}

// recordOpen opens record's document element in no prefix, its required
// attribute carried.
const recordOpen = `<record xmlns="urn:uris" tag="é𝄞"`

// recordRows are record's documents, as codecOutcome names codec.Decode's
// outcome on each: its optional attribute and children absent and present,
// its repeated child absent and repeated, and each anyURI leaf's white space
// collapsed and an xs:string leaf's kept, decided; and a leaf codec rejects
// and an absent required attribute, undecided.
var recordRows = []struct{ doc, codec string }{
	{recordOpen + `><home>http://example.com/</home></record>`, ""},
	{recordOpen + ` base=" a  b "><home> x </home><link> é </link><link/><note> a  b </note></record>`, ""},
	{recordOpen + `><home>x</home><link>abc</link></record>`, "cvc-type: cvc-maxLength-valid"},
	{`<record xmlns="urn:uris" tag="abc"><home>x</home></record>`, "cvc-attribute"},
	{`<record xmlns="urn:uris"><home>x</home></record>`, "cvc-complex-type"},
}

// TestDecode holds each contentRow's element's DecodeN and decodeN, and
// record's DecodeRecord on recordRows, to codec.Decode[N] on strict's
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
	for _, row := range recordRows {
		check(record, []byte(row.doc), row.codec)
	}
}

// TestDecodeValues pins the values of the rows guarding against a whiteSpace
// preserve apart from codec.Decode: a lexical's white space is collapsed in a
// simple-type document, in a list's items and in record's anyURI leaves,
// and kept in record's xs:string child.
func TestDecodeValues(t *testing.T) {
	if u, err := DecodeUri(document(t, "uri", " a\t\n b ")); err != nil || u != "a b" {
		t.Errorf(`DecodeUri(" a\t\n b ") = (%q, %v), want "a b"`, u, err)
	}
	if l, err := DecodeUris(document(t, "uris", " a  b\tc ")); err != nil || !slices.Equal(l, Uris{"a", "b", "c"}) {
		t.Errorf(`DecodeUris(" a  b\tc ") = (%q, %v), want [a b c]`, l, err)
	}
	r, err := DecodeRecord([]byte(recordRows[1].doc))
	if err != nil || r.Base == nil || *r.Base != "a b" || r.Home != "x" || !slices.Equal(r.Link, []string{"é", ""}) || r.Note == nil || *r.Note != " a  b " || r.Tag != "é𝄞" {
		t.Errorf("DecodeRecord(%s) = (%#v, %v), want Base \"a b\", Home \"x\", Link [é \"\"], Note \" a  b \" and Tag \"é𝄞\"", recordRows[1].doc, r, err)
	}
}

// nonChars are lexicals holding a byte that starts no XML 1.0 Char: a byte
// that is no UTF-8, U+0000, U+FFFE and a surrogate's UTF-8 encoding. No
// document carries one to codec.Decode's datatype check, which rejects the
// document as xml-wf first.
var nonChars = []string{"\xff", "a\x00", "\xef\xbf\xbe", "\xed\xa0\x80"}

// TestDecodeNonChar holds decodeUri, the staged function of the xs:anyURI
// element uri, to the Parse of strict's xs:anyURI Mapping on each of
// nonChars, no whiteSpace stage changing one: each rejects it with an
// *xsderr.Error of cvc-datatype-valid and the same text, the text naming
// xs:anyURI.
func TestDecodeNonChar(t *testing.T) {
	m, ok := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "anyURI"})
	if !ok {
		t.Fatal("strict.New() has no Mapping for xs:anyURI")
	}
	for _, lexical := range nonChars {
		_, err := decodeUri([]byte(lexical))
		_, werr := m.Parse(lexical, nil)
		var e, we *xsderr.Error
		if !errors.As(err, &e) || !errors.As(werr, &we) || e.Rule != "cvc-datatype-valid" || we.Rule != e.Rule || err.Error() != werr.Error() {
			t.Errorf("%q: decodeUri answers %v, Parse %v, want one cvc-datatype-valid *xsderr.Error", lexical, err, werr)
		}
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
// codec.Decode on, and TestParseDifferential parseUri to strict's Parse:
// white space leading, trailing, interior and in runs of each kind; URIs and
// IRIs, relative, absolute and with no scheme, percent-encoded octets well
// and ill formed; non-ASCII and astral characters; and the enumeration
// members, pattern edges and length edges of the bounded elements, as lists
// of items too.
var seeds = []string{
	"", " ", "  ", "\t", "\n", "\r\n", "a", " a", "a ", " a ", "ab", "a b", "a  b", "a\tb", "a\nb", " a \t b ", "abc", "abcd",
	"é", "éé", "ééé", "éééé", "𝄞", "a𝄞b", "é𝄞", "%41", "%C3%A9", "%zz", "%", ":::", "#", "?", "//", "a:b", "urn:x", " urn:x",
	"x", "http://example.com/", "http://example.com", " http://example.com/ ", "HTTP://EXAMPLE.COM/", "http://é/", "a b c",
	"http://example.com/ a", "ab é𝄞 x", "../a/b?c#d", "mailto:a@b", "\u00a0", "a\u00a0b", "\u3000",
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

// TestParseDifferential holds parseUri, the function the xs:anyURI Emitter
// writes, to the Parse of strict's xs:anyURI Mapping over seeds and
// nonChars, each lexical given as it is, no whiteSpace collapse ahead of it:
// the function accepts a lexical Parse accepts, giving the string Parse's
// value holds, and rejects one Parse rejects, with the same Rule and error
// text. 0 disagreements.
func TestParseDifferential(t *testing.T) {
	m, ok := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: "anyURI"})
	if !ok {
		t.Fatal("strict.New() has no Mapping for xs:anyURI")
	}
	n := 0
	for _, lexical := range slices.Concat(seeds, nonChars) {
		got, err := parseUri([]byte(lexical))
		want, werr := m.Parse(lexical, nil)
		var e, we *xsderr.Error
		switch {
		case err != nil && werr != nil && errors.As(err, &e) && errors.As(werr, &we) && e.Rule == we.Rule && err.Error() == werr.Error():
			continue
		case err == nil && werr == nil && got == reflect.ValueOf(want).String():
			continue
		}
		n++
		t.Errorf("xs:anyURI %q: the emitted function answers (%q, %v), Parse (%#v, %v)", lexical, got, err, want, werr)
	}
	t.Logf("%d lexicals: %d disagreements", len(seeds)+len(nonChars), n)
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
