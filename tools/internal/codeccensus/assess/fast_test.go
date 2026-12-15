package assess

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
)

// driveFast runs DriveFast as driveWith does.
func driveFast(t *testing.T, codecs []Codec, cases ...Case) FastSummary {
	t.Helper()
	return driveWith[FastSummary](t, DriveFast, codecs, cases...)
}

// ds is the struct codegen emits for element ds, and e the one for e.
type (
	ds struct{ D []string }
	e  struct{}
)

// entry returns a's Codec by FastCodecFor of an entry returning v and err.
func entry(v a, err error) Codec {
	return FastCodecFor(func([]byte) (a, error) { return v, err })
}

// aShape is element a's Shape.
const aShape = "complex type, element-only content, sequence of 1 particle, no attribute use"

// TestDriveFastCountsEachRow holds DriveFast, the loop the census's fast
// driver runs, to one row per class of fastOutcomeOf, each row a case that
// lands in one class alone, and to no row for a case outside its population.
// Every Decode<N> is injected: the census's own test runs a generated one.
// Each row of a class fails with that class's arm of DriveFast's switch
// removed. The row of a nil slice against an empty one fails with the
// comparison made by same in place of deepequal.Equal; the punt beside a
// value fails with fastOutcomeOf's zero test removed; the panic fails, by
// panicking the test, with callFast's recover removed; and each row outside
// fails with roundTripped's test of it removed.
func TestDriveFastCountsEachRow(t *testing.T) {
	unequal := entry(a{B: "y"}, nil)
	cases := []struct {
		name   string
		codecs []Codec
		c      Case
		want   FastSummary
	}{
		{"equal", []Codec{entry(a{B: "x"}, nil)}, Case{"S/g/instance/e", "valid.xml", 0}, FastSummary{Equal: 1}},
		{"no entry", []Codec{DeclinedCodecFor[a]("c")}, Case{"S/g/instance/n", "valid.xml", 0},
			FastSummary{NoEntry: []Tally{{Construct: aShape, Cases: []string{"S/g/instance/n"}}},
				NoEntryConditions: []Tally{{Construct: "c", Cases: []string{"S/g/instance/n"}}},
				NoEntryLeaves:     []Tally{{Construct: "xs:string", Cases: []string{"S/g/instance/n"}}}}},
		{"punted", []Codec{entry(a{}, fmt.Errorf("undecided: %w", errors.ErrUnsupported))}, Case{"S/g/instance/p", "valid.xml", 0},
			FastSummary{Punted: []Tally{{Construct: aShape, Cases: []string{"S/g/instance/p"}}}}},
		{"unequal", []Codec{unequal}, Case{"S/g/instance/u", "valid.xml", 0}, FastSummary{Unequal: []string{"S/g/instance/u"}}},
		{"an empty slice where codec's is nil is unequal",
			[]Codec{FastCodecFor(func([]byte) (ds, error) { return ds{D: []string{}}, nil })}, Case{"S/g/instance/s", "none.xml", 0},
			FastSummary{Unequal: []string{"S/g/instance/s"}}},
		{"a nil slice where codec's is nil is equal",
			[]Codec{FastCodecFor(func([]byte) (ds, error) { return ds{}, nil })}, Case{"S/g/instance/t", "none.xml", 0}, FastSummary{Equal: 1}},
		{"an error that is no punt", []Codec{entry(a{}, errors.New("a fault"))}, Case{"S/g/instance/f", "valid.xml", 0},
			FastSummary{Failed: []string{"S/g/instance/f"}}},
		{"a punt beside a value", []Codec{entry(a{B: "x"}, errors.ErrUnsupported)}, Case{"S/g/instance/v", "valid.xml", 0},
			FastSummary{Failed: []string{"S/g/instance/v"}}},
		{"a panic", []Codec{FastCodecFor(func([]byte) (a, error) { panic("a fault") })}, Case{"S/g/instance/k", "valid.xml", 0},
			FastSummary{Failed: []string{"S/g/instance/k"}}},
		{"the placeholder is outside", nil, Case{"S/g/instance/m", "empty.xml", -1}, FastSummary{}},
		{"an undecoded case is outside", []Codec{unequal}, Case{"S/g/instance/i", "invalid.xml", 0}, FastSummary{}},
		{"decode's differential is outside", []Codec{{decode: decodingX, fast: unequal.fast}}, Case{"S/g/instance/x", "invalid.xml", 0}, FastSummary{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := driveFast(t, tc.codecs, tc.c); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("FastSummary = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// decodingX is a decode returning a{B: "x"} whatever the instance, as a
// codec that decodes an instance validate does not accept would.
func decodingX(*xsd.Schema, value.Backend, []byte, ...codec.Option) (any, error) {
	return &a{B: "x"}, nil
}

// TestDriveFastTalliesByShape pins the three tables' keys: two cases of one
// declaration, without an entry, are one Tally listing both IDs in the order
// DriveFast met them, in the shape table, in its decline's and in its leaf's,
// and a case of another declaration, which reaches no leaf, is a Tally of its
// own shape, its own decline and one keyed NoLeaf. The condition table fails
// with the case keyed by its shape in place of its Codec's decline.
func TestDriveFastTalliesByShape(t *testing.T) {
	got := driveFast(t, []Codec{DeclinedCodecFor[a]("first"), DeclinedCodecFor[e]("second")}, Case{"S/g/instance/z", "valid.xml", 0}, Case{"S/g/instance/d", "empty.xml", 1},
		Case{"S/g/instance/a", "valid.xml", 0})
	want := FastSummary{NoEntry: []Tally{
		{Construct: aShape, Cases: []string{"S/g/instance/z", "S/g/instance/a"}},
		{Construct: "complex type, empty content, no attribute use", Cases: []string{"S/g/instance/d"}},
	}, NoEntryConditions: []Tally{
		{Construct: "first", Cases: []string{"S/g/instance/z", "S/g/instance/a"}},
		{Construct: "second", Cases: []string{"S/g/instance/d"}},
	}, NoEntryLeaves: []Tally{
		{Construct: "xs:string", Cases: []string{"S/g/instance/z", "S/g/instance/a"}},
		{Construct: NoLeaf, Cases: []string{"S/g/instance/d"}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("FastSummary = %+v, want %+v", got, want)
	}
}

// shapeSchema declares one element per part of a Shape key: atomic simple
// types from a builtin and through a user restriction, a list and a union;
// complex types of empty, simple, element-only and mixed content, by a
// sequence, a choice, an all and a group reference, with 0, 1 and 2
// particles and attribute uses; an element with no type, so xs:anyType's;
// and each declaration property a key appends.
const shapeSchema = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:simpleType name="small"><xs:restriction base="xs:int"><xs:maxInclusive value="9"/></xs:restriction></xs:simpleType>
  <xs:simpleType name="smaller"><xs:restriction base="small"><xs:maxInclusive value="3"/></xs:restriction></xs:simpleType>
  <xs:group name="g"><xs:choice><xs:element name="x" type="xs:string"/><xs:element name="y" type="xs:string"/></xs:choice></xs:group>
  <xs:element name="boolean" type="xs:boolean"/>
  <xs:element name="smaller" type="smaller"/>
  <xs:element name="list"><xs:simpleType><xs:list itemType="xs:int"/></xs:simpleType></xs:element>
  <xs:element name="union"><xs:simpleType><xs:union memberTypes="xs:int xs:string"/></xs:simpleType></xs:element>
  <xs:element name="empty"><xs:complexType/></xs:element>
  <xs:element name="simple"><xs:complexType><xs:simpleContent><xs:extension base="xs:string"><xs:attribute name="k" type="xs:string"/></xs:extension></xs:simpleContent></xs:complexType></xs:element>
  <xs:element name="two"><xs:complexType><xs:sequence><xs:element name="x" type="xs:string"/><xs:element name="y" type="xs:string"/></xs:sequence>
    <xs:attribute name="k" type="xs:string"/><xs:attribute name="l" type="xs:string"/></xs:complexType></xs:element>
  <xs:element name="none"><xs:complexType><xs:sequence/><xs:attribute name="k" type="xs:string"/></xs:complexType></xs:element>
  <xs:element name="mixed"><xs:complexType mixed="true"><xs:choice><xs:element name="x" type="xs:string"/></xs:choice></xs:complexType></xs:element>
  <xs:element name="all"><xs:complexType><xs:all><xs:element name="x" type="xs:string"/><xs:element name="y" type="xs:string"/><xs:element name="z" type="xs:string"/></xs:all></xs:complexType></xs:element>
  <xs:element name="ref"><xs:complexType><xs:group ref="g"/></xs:complexType></xs:element>
  <xs:element name="untyped"/>
  <xs:element name="tabled" type="xs:anyType"><xs:alternative test="@k" type="xs:string"/></xs:element>
  <xs:element name="nillable" type="xs:boolean" nillable="true"/>
  <xs:element name="fixed" type="xs:boolean" fixed="true"/>
  <xs:element name="keyed" type="xs:boolean"><xs:unique name="u"><xs:selector xpath="."/><xs:field xpath="."/></xs:unique></xs:element>
  <xs:element name="every" type="xs:boolean" nillable="true" default="true"><xs:alternative type="xs:boolean"/><xs:key name="k"><xs:selector xpath="."/><xs:field xpath="."/></xs:key></xs:element>
</xs:schema>`

// TestShapeKeysEachPart pins Shape over shapeSchema, one row per part of
// its key. The smaller row fails with simpleShape's walk stopped after the
// type itself, the ref row with particleShape's group-reference arm
// removed, and the every row with Shape's type-table part removed.
func TestShapeKeysEachPart(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "s.xsd"), []byte(shapeSchema), 0o644); err != nil {
		t.Fatal(err)
	}
	schema, err := parser.Parse("s.xsd", parser.WithResolver(loader.Dir(root)))
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	cases := []struct{ local, want string }{
		{"boolean", "simple type, atomic, from xs:boolean"},
		{"smaller", "simple type, atomic, from xs:int"},
		{"list", "simple type, list"},
		{"union", "simple type, union"},
		{"empty", "complex type, empty content, no attribute use"},
		{"simple", "complex type, simple content, 1 attribute use"},
		{"two", "complex type, element-only content, sequence of 2 or more particles, 2 or more attribute uses"},
		{"none", "complex type, empty content, 1 attribute use"},
		{"mixed", "complex type, mixed content, choice of 1 particle, no attribute use"},
		{"all", "complex type, element-only content, all of 2 or more particles, no attribute use"},
		{"ref", "complex type, element-only content, choice of 2 or more particles, no attribute use"},
		{"untyped", "complex type, mixed content, sequence of 1 particle, no attribute use"},
		{"tabled", "complex type, mixed content, sequence of 1 particle, no attribute use; a type table"},
		{"nillable", "simple type, atomic, from xs:boolean; nillable"},
		{"fixed", "simple type, atomic, from xs:boolean; a value constraint"},
		{"keyed", "simple type, atomic, from xs:boolean; identity constraints"},
		{"every", "simple type, atomic, from xs:boolean; a type table; nillable; a value constraint; identity constraints"},
	}
	for _, tc := range cases {
		decl, ok := schema.Element(xsd.QName{Local: tc.local})
		if !ok {
			t.Fatalf("no element %s", tc.local)
		}
		got, err := Shape(schema, decl)
		if err != nil || got != tc.want {
			t.Errorf("Shape(%s) = %q, %v, want %q", tc.local, got, err, tc.want)
		}
	}
}

// TestFastOutcomeOfFloats pins fastOutcomeOf's equality and isZero on
// floats, where deepequal.Equal and reflect.DeepEqual part: a NaN equals
// codec's NaN of another payload, -0 is unequal to codec's 0, and a punt
// beside -0, which is no zero N, fails, as does a punt beside a NaN. The NaN
// row and the -0 row each fail with the comparison made by
// reflect.DeepEqual, and the -0 punt with isZero reading
// reflect.Value.IsZero.
func TestFastOutcomeOfFloats(t *testing.T) {
	negZero := float32(math.Copysign(0, -1))
	returning := func(v float32, err error) Codec {
		return Codec{fast: func([]byte) (any, error) { return v, err }}
	}
	codecs := func(v float32) *float32 { return &v }
	for _, tc := range []struct {
		name  string
		k     Codec
		codec float32
		want  fastOutcome
	}{
		{"NaN of two payloads", returning(float32(math.NaN()), nil), math.Float32frombits(0x7f800001), fastEqual},
		{"-0 and 0", returning(negZero, nil), 0, fastUnequal},
		{"0 and 0", returning(0, nil), 0, fastEqual},
		{"a punt beside -0", returning(negZero, errors.ErrUnsupported), 0, fastFailed},
		{"a punt beside 0", returning(0, errors.ErrUnsupported), 0, fastPunted},
		{"a punt beside NaN", returning(float32(math.NaN()), errors.ErrUnsupported), 0, fastFailed},
	} {
		if got := fastOutcomeOf(tc.k, nil, codecs(tc.codec)); got != tc.want {
			t.Errorf("%s: fastOutcomeOf = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestFastOutcomeOfAnInterfaceN pins isZero's nil arm: an N of interface
// type punting with its zero value, a nil interface, is a punt, and fails,
// by panicking the test, with that arm removed.
func TestFastOutcomeOfAnInterfaceN(t *testing.T) {
	k := Codec{fast: func([]byte) (any, error) {
		var zero p
		return zero, errors.ErrUnsupported
	}}
	var v p = pq{}
	if got := fastOutcomeOf(k, nil, &v); got != fastPunted {
		t.Errorf("fastOutcomeOf = %v, want fastPunted", got)
	}
}

// leafSchema declares one element per part of what Leaves reads: an atomic
// type restricting xs:yearMonthDuration, a restriction of a named list of
// xs:duration, a union, simple content with an attribute reference, a
// complex type whose attribute use, children, <group ref>, <element ref> to
// an xs:anySimpleType head and that head's substitution-group member are
// each read, with a child of a named complex type read one level further and
// no deeper, a recursive content model, and empty content and a type table,
// which reach no leaf.
const leafSchema = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:simpleType name="ymd"><xs:restriction base="xs:yearMonthDuration"><xs:minInclusive value="P1M"/></xs:restriction></xs:simpleType>
  <xs:simpleType name="durs"><xs:list itemType="xs:duration"/></xs:simpleType>
  <xs:simpleType name="fewDurs"><xs:restriction base="durs"><xs:maxLength value="2"/></xs:restriction></xs:simpleType>
  <xs:simpleType name="dateOrDay"><xs:union memberTypes="xs:date xs:gDay"/></xs:simpleType>
  <xs:complexType name="inner"><xs:sequence><xs:element name="i" type="xs:int"/><xs:element name="deep" type="deep"/></xs:sequence>
    <xs:attribute name="ia" type="xs:anyURI"/></xs:complexType>
  <xs:complexType name="deep"><xs:sequence><xs:element name="d" type="xs:hexBinary"/></xs:sequence></xs:complexType>
  <xs:complexType name="self"><xs:sequence><xs:element name="s" type="xs:token"/><xs:element name="again" type="self" minOccurs="0"/></xs:sequence></xs:complexType>
  <xs:group name="g"><xs:sequence><xs:element name="gq" type="xs:QName"/></xs:sequence></xs:group>
  <xs:attribute name="ga" type="xs:language"/>
  <xs:element name="head" type="xs:anySimpleType"/>
  <xs:element name="member" type="xs:double" substitutionGroup="head"/>
  <xs:element name="atomic" type="ymd"/>
  <xs:element name="list" type="fewDurs"/>
  <xs:element name="union" type="dateOrDay"/>
  <xs:element name="simple"><xs:complexType><xs:simpleContent><xs:extension base="xs:float"><xs:attribute ref="ga"/></xs:extension></xs:simpleContent></xs:complexType></xs:element>
  <xs:element name="complex"><xs:complexType><xs:sequence><xs:element name="c1" type="xs:boolean"/><xs:element name="c2" type="xs:QName"/>
    <xs:element name="c3" type="xs:boolean"/><xs:group ref="g"/><xs:element ref="head"/><xs:element name="nest" type="inner"/></xs:sequence>
    <xs:attribute name="ca" type="xs:decimal"/></xs:complexType></xs:element>
  <xs:element name="recursive" type="self"/>
  <xs:element name="empty"><xs:complexType/></xs:element>
  <xs:element name="tabled" type="xs:anyType"><xs:alternative test="@k" type="xs:string"/></xs:element>
</xs:schema>`

// TestLeavesReadsEachPart pins Leaves over leafSchema, one row per part of
// what it reads. Keyed by the {primitive type definition}, the atomic,
// simple, complex and recursive rows fail; with the list arm removed, the
// list row; with all but the first member read, the union row; with simple
// content unread, the simple row; with attribute uses unread, the simple and
// complex rows; with no contained declaration of complex type read, the
// complex row; with every one read at any depth, the recursive row
// overflows the stack; and with a key added once per leaf, the complex and
// recursive rows.
func TestLeavesReadsEachPart(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "s.xsd"), []byte(leafSchema), 0o644); err != nil {
		t.Fatal(err)
	}
	schema, err := parser.Parse("s.xsd", parser.WithResolver(loader.Dir(root)))
	if err != nil {
		t.Fatalf("parsing: %v", err)
	}
	cases := []struct {
		local string
		want  []string
	}{
		{"atomic", []string{"xs:yearMonthDuration"}},
		{"list", []string{"xs:duration"}},
		{"union", []string{"xs:date", "xs:gDay"}},
		{"simple", []string{"xs:float", "xs:language"}},
		{"complex", []string{"xs:decimal", "xs:boolean", "xs:QName", "xs:anySimpleType", "xs:anyURI", "xs:int", "xs:double"}},
		{"recursive", []string{"xs:token"}},
		{"empty", nil},
		{"tabled", nil},
	}
	for _, tc := range cases {
		decl, ok := schema.Element(xsd.QName{Local: tc.local})
		if !ok {
			t.Fatalf("no element %s", tc.local)
		}
		got, err := Leaves(schema, decl)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("Leaves(%s) = %q, %v, want %q", tc.local, got, err, tc.want)
		}
	}
}

// TestDriveFastRefusesAnUndeclinedNoEntry holds DriveFast to the census's
// invariant: a case without a Decode<N> whose Codec CodecFor made, carrying no
// decline, is an error naming the case, never a row keyed "". It fails with
// DriveFast's decline test removed.
func TestDriveFastRefusesAnUndeclinedNoEntry(t *testing.T) {
	req, err := json.Marshal(Request{Root: writeSuite(t), Groups: []Group{{Schema: []string{"s.xsd"}, Cases: []Case{{"S/g/instance/n", "valid.xml", 0}}}}})
	if err != nil {
		t.Fatalf("encoding the request: %v", err)
	}
	var out bytes.Buffer
	err = DriveFast(bytes.NewReader(req), &out, []Codec{CodecFor[a]()})
	if err == nil || err.Error() != "assess: case S/g/instance/n: its Codec carries neither a Decode<N> nor a declining condition" {
		t.Errorf("DriveFast = %v, want the case's undeclined no-entry error", err)
	}
}
