package assess

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
)

// fixtureSchema declares a, in the slice codec decodes, n, whose nested choice
// in an occurrence field's item codec declines, p, a choice codec decodes and
// encodes into a sealed interface, l, whose content sequence codegen
// flattens, which codec decodes and declines to encode by its particle's
// value, u, a's shape with an assertion whose for expression the
// XPath subset declines, so validate leaves it undecided (cvc-assertion), and
// e, of empty content, whose struct has the placeholder's shape; ds, whose
// optional repeated child decodes, when absent, to a nil slice; and
// bit, l's particle's type, an xs:boolean restriction whose pattern rejects
// the canonical representation of every value, so that codec declines to
// encode one by the construct of a value with no canonical representation.
const fixtureSchema = `<?xml version="1.0"?>
<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:element name="a"><xs:complexType><xs:sequence><xs:element name="b" type="xs:string"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="n"><xs:complexType><xs:sequence maxOccurs="2"><xs:element name="b" type="xs:string"/><xs:choice maxOccurs="2"><xs:element name="d" type="xs:string"/></xs:choice></xs:sequence></xs:complexType></xs:element>
  <xs:element name="p"><xs:complexType><xs:choice><xs:element name="q" type="xs:string"/><xs:element name="r" type="xs:string"/></xs:choice></xs:complexType></xs:element>
  <xs:element name="l"><xs:complexType><xs:sequence maxOccurs="unbounded"><xs:element name="m" type="bit" minOccurs="0"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="u"><xs:complexType><xs:sequence><xs:element name="b" type="xs:string"/></xs:sequence>
    <xs:assert test="(for $x in b return string-length($x)) = 1"/></xs:complexType></xs:element>
  <xs:element name="e"><xs:complexType/></xs:element>
  <xs:element name="ds"><xs:complexType><xs:sequence><xs:element name="d" type="xs:string" minOccurs="0" maxOccurs="unbounded"/></xs:sequence></xs:complexType></xs:element>
  <xs:simpleType name="bit"><xs:restriction base="xs:boolean"><xs:pattern value="1|0"/></xs:restriction></xs:simpleType>
</xs:schema>
`

// p, pq and pr are the sealed interface and branches codegen emits for
// element p.
type (
	p  interface{ isP() }
	pq struct{ Q string }
	pr struct{ R string }
)

func (pq) isP() {}
func (pr) isP() {}

// l, lItem and lm are the struct, the sealed interface of its flattened
// slice and that interface's branch codegen emits for element l.
type (
	l     struct{ Sequence []lItem }
	lItem interface{ isLItem() }
	lm    struct{ M bool }
)

func (lm) isLItem() {}

// The fixture's instances: valid.xml, nested.xml, choice.xml, flat.xml,
// empty.xml and none.xml are valid, invalid.xml lacks a's required child b,
// so validate charges it, and undecided.xml is Undecided.
var fixtureFiles = map[string]string{
	"s.xsd":         fixtureSchema,
	"valid.xml":     `<a><b>x</b></a>`,
	"invalid.xml":   `<a/>`,
	"nested.xml":    `<n><b>x</b><d>y</d></n>`,
	"choice.xml":    `<p><r>x</r></p>`,
	"flat.xml":      `<l><m>1</m></l>`,
	"undecided.xml": `<u><b>x</b></u>`,
	"empty.xml":     `<e/>`,
	"none.xml":      `<ds/>`,
}

// a is the struct codegen emits for element a: Decode compares its fields
// alone, so a struct of this shape decodes as codegen's own.
type a struct{ B string }

// mismatched is a struct whose fields are not codegen's for element a.
type mismatched struct{ X int }

// writeSuite writes fixtureFiles under a fresh directory and returns it.
func writeSuite(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, body := range fixtureFiles {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
	}
	return root
}

// driveWith runs entry, Drive, DriveEncode or DriveFast, over one group of the fixture
// schema holding cases, with codecs, and returns the summary it writes.
func driveWith[S any](t *testing.T, entry func(io.Reader, io.Writer, []Codec) error, codecs []Codec, cases ...Case) S {
	t.Helper()
	req, err := json.Marshal(Request{Root: writeSuite(t), Groups: []Group{{Schema: []string{"s.xsd"}, Cases: cases}}})
	if err != nil {
		t.Fatalf("encoding the request: %v", err)
	}
	var out bytes.Buffer
	if err := entry(bytes.NewReader(req), &out, codecs); err != nil {
		t.Fatalf("driving: %v", err)
	}
	var sum S
	if err := json.Unmarshal(out.Bytes(), &sum); err != nil {
		t.Fatalf("reading the summary %q: %v", out.String(), err)
	}
	return sum
}

// drive runs Drive as driveWith does.
func drive(t *testing.T, codecs []Codec, cases ...Case) Summary {
	t.Helper()
	return driveWith[Summary](t, Drive, codecs, cases...)
}

// accepting is a Codec whose decode returns no error whatever the instance,
// as a codec that decodes an instance validate does not accept would.
var accepting = Codec{decode: func(*xsd.Schema, value.Backend, []byte, ...codec.Option) (any, error) { return nil, nil }}

// TestDriveCountsEachBucket holds Drive, the loop the census's driver runs,
// to one count per bucket of the classifier, each row a case that lands in
// one bucket alone. The rows decoded, declined, undecided, rejected and
// placeholder mismatch each fail with their bucket's arm of classify removed,
// and failed other, classify's last return, with its arm of tallyOutcome
// removed; the row differential fails with assess's differential always false,
// and the row after it with the differential set on every decoded case. Each
// listed bucket's row names its case by the ID the Case carries.
func TestDriveCountsEachBucket(t *testing.T) {
	own := []Codec{CodecFor[a]()}
	cases := []struct {
		name   string
		codecs []Codec
		c      Case
		want   Summary
	}{
		{"decoded", own, Case{"S/g/instance/d", "valid.xml", 0}, Summary{Decoded: 1}},
		{"declined", []Codec{CodecFor[a]()}, Case{"S/g/instance/c", "nested.xml", 0},
			Summary{Declines: []Tally{{Construct: "a nested model group particle", Cases: []string{"S/g/instance/c"}}}}},
		{"undecided", own, Case{"S/g/instance/u", "undecided.xml", 0}, Summary{Undecided: 1}},
		{"rejected", []Codec{CodecFor[mismatched]()}, Case{"S/g/instance/r", "valid.xml", 0}, Summary{Rejected: []string{"S/g/instance/r"}}},
		{"failed other", own, Case{"S/g/instance/f", "invalid.xml", 0}, Summary{FailedOther: 1}},
		{"placeholder mismatch", nil, Case{"S/g/instance/m", "valid.xml", -1},
			Summary{FailedOther: 1, PlaceholderMismatch: []string{"S/g/instance/m"}}},
		{"placeholder decoded", nil, Case{"S/g/instance/e", "empty.xml", -1}, Summary{Decoded: 1}},
		{"differential", []Codec{accepting}, Case{"S/g/instance/x", "invalid.xml", 0},
			Summary{Decoded: 1, Differential: []string{"S/g/instance/x"}}},
		{"no differential where validate accepts", []Codec{accepting}, Case{"S/g/instance/v", "valid.xml", 0}, Summary{Decoded: 1}},
		{"decoded under bound branches", []Codec{CodecFor[p](codec.WithBranches[p](pq{}, pr{}))}, Case{"S/g/instance/b", "choice.xml", 0},
			Summary{Decoded: 1}},
		{"rejected without them", []Codec{CodecFor[p]()}, Case{"S/g/instance/w", "choice.xml", 0}, Summary{Rejected: []string{"S/g/instance/w"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := drive(t, tc.codecs, tc.c); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Summary = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestDriveTalliesDeclinesByConstruct pins the decline table's key: two
// cases declining one construct, over one instance document, are one Tally
// listing both IDs in the order Drive met them.
func TestDriveTalliesDeclinesByConstruct(t *testing.T) {
	got := drive(t, []Codec{CodecFor[a]()}, Case{"S/g/instance/z", "nested.xml", 0}, Case{"S/g/instance/v", "valid.xml", 0},
		Case{"S/g/instance/a", "nested.xml", 0})
	want := Summary{Decoded: 1, Declines: []Tally{{Construct: "a nested model group particle", Cases: []string{"S/g/instance/z", "S/g/instance/a"}}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Summary = %+v, want %+v", got, want)
	}
}

// TestDriveRefusesAnUnknownCodec holds a codec index outside the
// codecs, and below the placeholder's -1, to an error.
func TestDriveRefusesAnUnknownCodec(t *testing.T) {
	for _, i := range []int{1, -2} {
		req, err := json.Marshal(Request{Root: writeSuite(t), Groups: []Group{{Schema: []string{"s.xsd"}, Cases: []Case{{"S/g/instance/v", "valid.xml", i}}}}})
		if err != nil {
			t.Fatalf("encoding the request: %v", err)
		}
		var out bytes.Buffer
		if err := Drive(bytes.NewReader(req), &out, []Codec{CodecFor[a]()}); err == nil {
			t.Errorf("Drive with codec index %d: no error, summary %s", i, out.String())
		}
	}
}

// TestAssembleEntersEachUnreadFurtherDocument pins Assemble's further
// documents: r.xsd, which s.xsd redefines, is in the first document's closure
// and is not entered again, and o.xsd, which nothing names, is.
func TestAssembleEntersEachUnreadFurtherDocument(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"s.xsd": `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:redefine schemaLocation="r.xsd"><xs:simpleType name="t"><xs:restriction base="t"><xs:maxLength value="3"/></xs:restriction></xs:simpleType></xs:redefine>
</xs:schema>`,
		"r.xsd": `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:simpleType name="t"><xs:restriction base="xs:string"/></xs:simpleType>
  <xs:element name="r" type="t"/>
</xs:schema>`,
		"o.xsd": `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema"><xs:element name="o" type="xs:string"/></xs:schema>`,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o644); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
	}
	schema, err := Assemble(root, []string{"s.xsd", "r.xsd", "o.xsd"}, strict.New())
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	for _, local := range []string{"r", "o"} {
		if _, ok := schema.Element(xsd.QName{Local: local}); !ok {
			t.Errorf("the schema declares no element %s", local)
		}
	}
}
