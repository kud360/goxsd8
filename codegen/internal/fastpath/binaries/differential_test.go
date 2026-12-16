package binaries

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

// parseSchema parses this package's binaries.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("binaries.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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
	fmt.Fprintf(&b, `<%s xmlns="urn:binaries">`, local)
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

// element is one simple-type top-level element of binaries.xsd, or record,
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

// elements are binaries.xsd's simple-type top-level elements, in document
// order.
var elements = []element{
	elementOf("hex", decodeHex, DecodeHex),
	elementOf("base64", decodeBase64, DecodeBase64),
	elementOf("hexPair", decodeHexPair, DecodeHexPair),
	elementOf("hexSome", decodeHexSome, DecodeHexSome),
	elementOf("base64Three", decodeBase64Three, DecodeBase64Three),
	elementOf("base64Two", decodeBase64Two, DecodeBase64Two),
	elementOf("hexChoice", decodeHexChoice, DecodeHexChoice),
	elementOf("base64Choice", decodeBase64Choice, DecodeBase64Choice),
	elementOf("hexLower", decodeHexLower, DecodeHexLower),
	elementOf("base64Upper", decodeBase64Upper, DecodeBase64Upper),
	elementOf("hexPairChoice", decodeHexPairChoice, DecodeHexPairChoice),
	elementOf("hexes", decodeHexes, DecodeHexes),
	elementOf("base64s", decodeBase64s, DecodeBase64s),
	elementOf("hexPairs", decodeHexPairs, DecodeHexPairs),
	elementOf("lowers", decodeLowers, DecodeLowers),
}

// record is the element record, of a complex type whose leaves are of
// xs:hexBinary, xs:base64Binary and hexPairShort: a required child of each
// primitive, an optional child, a repeated child, an optional attribute and a
// required one.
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
// the misreading of the binary datatypes its outcome fails under, regression
// where it guards against none.
type contentRow struct {
	local, lexical, codec, guard string
}

// The misreadings contentRows guard against.
const (
	// padded decodes an odd-length hexBinary lexical, padding or dropping its
	// last digit.
	padded = "odd-length hex padded"
	// unstripped decodes a base64Binary lexical by encoding/base64 with its
	// #x20 kept.
	unstripped = "base64 decoded with #x20 kept"
	// strippedStd decodes a base64Binary lexical by encoding/base64's
	// StdEncoding once its #x20 are stripped, which accepts discarded bits
	// that are not zero.
	strippedStd = "#x20 stripped, then StdEncoding"
	// rawStd decodes a base64Binary lexical by encoding/base64's
	// RawStdEncoding, which reads an unpadded final quad and rejects a padded
	// one.
	rawStd = "RawStdEncoding"
	// nilEmpty maps the empty lexical, or a list of no item, to nil.
	nilEmpty = "empty as nil"
	// oneFunction maps the lexicals of both binary datatypes by one function.
	oneFunction = "one function for both datatypes"
	// unsplit maps a base64Binary list item at a #x20 inside a quad as part
	// of one item.
	unsplit = "list item unsplit at #x20"
	// lexicalLength measures a length facet in lexical characters, with or
	// without its #x20.
	lexicalLength = "length measured on the lexical"
	// lexicalEnumeration compares an enumeration member with the lexical, not
	// the octets.
	lexicalEnumeration = "enumeration compared on the lexical"
	// regression guards against no misreading.
	regression = "regression"
)

// contentRows are issue #4629's guard rows and their regression neighbours:
// an odd-length hexBinary lexical, rejected; a base64Binary lexical with
// #x20 or a line feed inside a quad, decided as codec decides it, and with a
// padded quad whose discarded bits are not zero, or a quad short of its
// padding, rejected; the empty lexical decoded to an empty, non-nil slice;
// 4142 decoded by each datatype's own mapping; a base64Binary list split at
// each #x20; a length facet measured in octets; an enumeration compared in
// octets; and a pattern matched against the collapsed lexical, #x20 kept
// and letter case visible; each decided equal or charged as codec.Decode
// charges it.
var contentRows = []contentRow{
	{"hex", "abc", datatypeValid, padded},
	{"hex", "a", datatypeValid, padded},
	{"hex", "0g", datatypeValid, regression},
	{"hex", "0F B7", datatypeValid, oneFunction},
	{"base64", "QU I=", "", unstripped},
	{"base64", "QU\nI=", "", unstripped},
	{"base64", "Q  UJD", "", unstripped},
	{"base64", "QQ= =", "", unstripped},
	{"base64", "QUJ=", datatypeValid, strippedStd},
	{"base64", "QR==", datatypeValid, strippedStd},
	{"base64", "QQ=", datatypeValid, regression},
	{"base64", "QUI", datatypeValid, rawStd},
	{"base64", "QQ", datatypeValid, rawStd},
	{"hex", "", "", nilEmpty},
	{"base64", "", "", nilEmpty},
	{"hexes", "", "", nilEmpty},
	{"base64s", " ", "", nilEmpty},
	{"hex", "4142", "", oneFunction},
	{"base64", "4142", "", oneFunction},
	{"base64s", "QU I=", datatypeValid, unsplit},
	{"base64s", "QUI= QQ==", "", rawStd},
	{"hexPair", "abcd", "", lexicalLength},
	{"hexPair", "ab", "cvc-type: cvc-length-valid", lexicalLength},
	{"base64Three", "Q U J D", "", lexicalLength},
	{"base64Two", "Q U J D", "cvc-type: cvc-maxLength-valid", unstripped},
	{"hexSome", "", "cvc-type: cvc-minLength-valid", regression},
	{"hexSome", "00", "", oneFunction},
	{"hexChoice", "0A", "", oneFunction},
	{"hexChoice", "ff00", "", lexicalEnumeration},
	{"hexChoice", "", "", nilEmpty},
	{"hexChoice", "0b", "cvc-type: cvc-enumeration-valid", oneFunction},
	{"base64Choice", "QUI=", "", rawStd},
	{"base64Choice", "AA AA", "", lexicalEnumeration},
	{"base64Choice", "QUE=", "cvc-type: cvc-enumeration-valid", rawStd},
	{"hexLower", "0a", "", oneFunction},
	{"hexLower", "0A", "cvc-type: cvc-pattern-valid", regression},
	{"base64Upper", "QU I=", "cvc-type: cvc-pattern-valid", regression},
	{"base64Upper", "QUI=", "", rawStd},
	{"hexPairChoice", "abcd", "", lexicalEnumeration},
	{"hexPairChoice", "0103", "cvc-type: cvc-enumeration-valid", lexicalLength},
	{"hexPairChoice", "01", "cvc-type: cvc-length-valid", lexicalLength},
	{"hexPairs", "0A 0b", "", lexicalEnumeration},
	{"hexPairs", " ff ", "", lexicalEnumeration},
	{"hexPairs", "0a", "cvc-type: cvc-enumeration-valid", oneFunction},
	{"lowers", "0a", "", lexicalEnumeration},
	{"lowers", "0A", "cvc-type: cvc-pattern-valid", regression},
}

// recordOpen opens record's document element in no prefix, its required
// attribute carried.
const recordOpen = `<record xmlns="urn:binaries" key="QUI="`

// recordRows are record's documents, as codecOutcome names codec.Decode's
// outcome on each: its optional attribute and child absent, present empty
// and present, and its repeated child absent and repeated, decided; and a
// leaf codec rejects and an absent required attribute, undecided.
var recordRows = []struct{ doc, codec string }{
	{recordOpen + `><hex>4142</hex><base64>4142</base64></record>`, ""},
	{recordOpen + ` tag=""><hex/><base64></base64><pair>abcd</pair><chunk>QQ==</chunk><chunk/></record>`, ""},
	{recordOpen + ` tag=" 0A "><hex>ff</hex><base64>Q U J D</base64><chunk>AAAA</chunk></record>`, ""},
	{recordOpen + `><hex>4142</hex><base64>4142</base64><pair>ab</pair></record>`, "cvc-type: cvc-length-valid"},
	{recordOpen + `><hex>4142</hex><base64>4142</base64><chunk>QUJ=</chunk></record>`, datatypeValid},
	{recordOpen + ` tag="abc"><hex>4142</hex><base64>4142</base64></record>`, "cvc-attribute"},
	{`<record xmlns="urn:binaries"><hex>4142</hex><base64>4142</base64></record>`, "cvc-complex-type"},
}

// TestDecode holds each contentRow's element's DecodeN and decodeN, and
// record's DecodeRecord on recordRows, to codec.Decode[N] on strict's
// backend: codec.Decode's outcome on each document is the row's, a document
// codec decodes is decided and one it does not is undecided, and decodeN
// answers each lexical as codec.Decode answers its document, a value
// reflect.DeepEqual to codec's or an error of the rule codec's cvc-type
// violation is caused by, cvc-datatype-valid for an odd-length hexBinary
// lexical among them.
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

// TestDecodeValues pins the values of the rows guarding against one
// function serving both datatypes and against an empty value decoded to nil,
// apart from codec.Decode: 4142 is the octets 41 42 as xs:hexBinary and e3
// 5e 36 as xs:base64Binary, in a simple-type document and in record's
// children; the empty lexical is an empty, non-nil slice, and a list of no
// item an empty, non-nil list; and record's optional attribute is nil where
// absent and an empty, non-nil slice where empty.
func TestDecodeValues(t *testing.T) {
	hexOctets, base64Octets := []byte{0x41, 0x42}, []byte{0xe3, 0x5e, 0x36}
	if h, err := DecodeHex(document(t, "hex", "4142")); err != nil || !bytes.Equal(h, hexOctets) {
		t.Errorf("DecodeHex(4142) = (%#v, %v), want %#v", h, err, hexOctets)
	}
	if b, err := DecodeBase64(document(t, "base64", "4142")); err != nil || !bytes.Equal(b, base64Octets) {
		t.Errorf("DecodeBase64(4142) = (%#v, %v), want %#v", b, err, base64Octets)
	}
	r, err := DecodeRecord([]byte(recordRows[0].doc))
	if err != nil || !bytes.Equal(r.Hex, hexOctets) || !bytes.Equal(r.Base64, base64Octets) || r.Tag != nil {
		t.Errorf("DecodeRecord(%s) = (%#v, %v), want Hex %#v, Base64 %#v and no Tag", recordRows[0].doc, r, err, hexOctets, base64Octets)
	}
	if h, err := DecodeHex(document(t, "hex", "")); err != nil || h == nil || len(h) != 0 {
		t.Errorf("DecodeHex(\"\") = (%#v, %v), want an empty, non-nil Hex", h, err)
	}
	if b, err := DecodeBase64(document(t, "base64", "")); err != nil || b == nil || len(b) != 0 {
		t.Errorf("DecodeBase64(\"\") = (%#v, %v), want an empty, non-nil Base64", b, err)
	}
	if l, err := DecodeBase64s(document(t, "base64s", "")); err != nil || l == nil || len(l) != 0 {
		t.Errorf("DecodeBase64s(\"\") = (%#v, %v), want an empty, non-nil Base64s", l, err)
	}
	r, err = DecodeRecord([]byte(recordRows[1].doc))
	if err != nil || r.Tag == nil || *r.Tag == nil || len(*r.Tag) != 0 || r.Hex == nil || len(r.Chunk) != 2 || r.Chunk[1] == nil {
		t.Errorf("DecodeRecord(%s) = (%#v, %v), want an empty, non-nil Tag and Hex, and two Chunks, the second empty and non-nil", recordRows[1].doc, r, err)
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
// codec.Decode on, and TestParseDifferential parseHex and parseBase64 to
// strict's Parse: hex digits of both cases in pairs and odd counts, stray
// bytes and interior white space; base64 quads unpadded, padded once and
// twice, with discarded bits zero and not, #x20 between any two characters,
// two of them, leading and trailing, '=' out of place and too many; and the
// enumeration members, pattern edges and length edges of the bounded
// elements, as lists of items too.
var seeds = []string{
	"QUJD ", "QUI= ",
	"", " ", "  ", "\t", "0", "00", "000", "0000", "0a", "0A", "0b", "aB", "ff", "FF", "ff00", "FF00", "FF0", "0g", "g0", "0x00",
	"abc", "a", "ab", "abcd", "ABCD", "abcdef", "0102", "0103", "4142", " 4142 ", "41 42", "0F B7", "0F\nB7", "0a 0B", "0a 0b ff",
	"AAAA", "AA AA", "A AAA", "AAA A", "AAAA ", " AAAA", "AA  AA", "QUI=", "QU I=", "QUI =", "Q UI=", "QU\nI=", "QQ==", "QQ= =",
	"Q Q==", "QQ =", "QQ ==", "QQ=", "QQ", "QUI", "Q", "QUJ=", "QR==", "QB==", "Qg==", "Qw==", "QUE=", "QUA=", "QUJD", "Q U J D",
	"Q  UJD", "QUJDQQ==", "QUJD QQ==", "QUJDQUJD", "QUJD=", "QUJD====", "====", "==", "=", "Q===", "QQ==QQ==", "QUI= QQ==",
	"+/+/", "////", "+/==", "-_-_", "QUJD\u00a0", "QUJé", "ÿþ",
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

// TestParseDifferential holds parseHex and parseBase64, the functions the
// xs:hexBinary and xs:base64Binary Emitters write, to the Parse of strict's
// Mapping for each datatype over seeds, each lexical given as it is, no
// whiteSpace collapse ahead of it: the function accepts a lexical Parse
// accepts, giving a non-nil slice of the octets Parse's value holds, and
// rejects one Parse rejects, with the same Rule and error text. 0
// disagreements.
func TestParseDifferential(t *testing.T) {
	backend := strict.New()
	n := 0
	for _, datatype := range []struct {
		local string
		parse func(lexical []byte) ([]byte, error)
	}{{"hexBinary", parseHex}, {"base64Binary", parseBase64}} {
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
			t.Errorf("xs:%s %q: the emitted function answers (%#v, %v), Parse (%#v, %v)", datatype.local, lexical, got, err, want, werr)
		}
	}
	t.Logf("%d seeds on 2 datatypes: %d disagreements", len(seeds), n)
}

// agree reports whether got and err, an emitted function's answer, are
// want and werr, its Mapping's Parse's: both errors *xsderr.Error of one Rule
// and one text, or neither an error and got a non-nil slice of the octets
// want holds.
func agree(got []byte, err error, want value.Value, werr error) bool {
	var e, we *xsderr.Error
	switch {
	case err != nil && werr != nil:
		return errors.As(err, &e) && errors.As(werr, &we) && e.Rule == we.Rule && err.Error() == werr.Error()
	case err != nil || werr != nil:
		return false
	}
	return got != nil && bytes.Equal(got, reflect.ValueOf(want).Bytes())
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
		if _, err := codec.Decode[Hex](schema, strict.New(), document(t, "hex", lexical)); err != nil && codec.ViolationsOf(err) == nil {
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
