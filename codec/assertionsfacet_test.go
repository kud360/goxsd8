package codec

import (
	"errors"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/xsderr"
)

// facetSchema declares, in urn:s, simple types with an assertions facet
// (Datatypes §4.3.13.3 cvc-assertions-valid): a, an xs:int below 10; l, a
// list of xs:int of fewer than 3 items; o, a union of xs:int and xs:date
// whose own facet rejects 7 and, by a type error, every date; m, the union
// of xs:int, early, an xs:date before 2010 by its facet, and xs:date, so
// that early's {test} decides which member is ·active· (dt-active-member)
// for a date; n, a union whose member union, nested, carries the facet; and
// d, an xs:int whose {test} the XPath subset declines, a for expression, and
// du, the union of d and xs:date; declinedInt, the union of declined and
// xs:int, the type of the element di, of the list ldi's items and of adi's
// attribute g, and ndi, the union of nd, a union of declined alone, and
// xs:int; fd, an element of declined fixed 5; f, an element of sm, an xs:int
// below 10, fixed 5, and fa, whose attribute use g of sm is fixed 5.
const facetSchema = `
  <xs:element name="a"><xs:simpleType><xs:restriction base="xs:int"><xs:assertion test="$value lt 10"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="l"><xs:simpleType><xs:restriction><xs:simpleType><xs:list itemType="xs:int"/></xs:simpleType>
    <xs:assertion test="count($value) lt 3"/></xs:restriction></xs:simpleType></xs:element>
  <xs:element name="o"><xs:simpleType><xs:restriction><xs:simpleType><xs:union memberTypes="xs:int xs:date"/></xs:simpleType>
    <xs:assertion test="$value ne 7"/></xs:restriction></xs:simpleType></xs:element>
  <xs:simpleType name="early"><xs:restriction base="xs:date"><xs:assertion test="$value lt xs:date('2010-01-01')"/></xs:restriction></xs:simpleType>
  <xs:element name="m"><xs:simpleType><xs:union memberTypes="xs:int s:early xs:date"/></xs:simpleType></xs:element>
  <xs:simpleType name="nested"><xs:restriction><xs:simpleType><xs:union memberTypes="xs:int"/></xs:simpleType>
    <xs:assertion test="$value lt 10"/></xs:restriction></xs:simpleType>
  <xs:element name="n"><xs:simpleType><xs:union memberTypes="s:nested xs:date"/></xs:simpleType></xs:element>
  <xs:simpleType name="declined"><xs:restriction base="xs:int"><xs:assertion test="(for $x in $value return $x) lt 10"/></xs:restriction></xs:simpleType>
  <xs:element name="d" type="s:declined"/>
  <xs:element name="du"><xs:simpleType><xs:union memberTypes="s:declined xs:date"/></xs:simpleType></xs:element>
  <xs:simpleType name="declinedInt"><xs:union memberTypes="s:declined xs:int"/></xs:simpleType>
  <xs:element name="di" type="s:declinedInt"/>
  <xs:element name="ldi"><xs:simpleType><xs:list itemType="s:declinedInt"/></xs:simpleType></xs:element>
  <xs:element name="adi"><xs:complexType><xs:attribute name="g" type="s:declinedInt"/></xs:complexType></xs:element>
  <xs:simpleType name="nd"><xs:union memberTypes="s:declined"/></xs:simpleType>
  <xs:element name="ndi"><xs:simpleType><xs:union memberTypes="s:nd xs:int"/></xs:simpleType></xs:element>
  <xs:element name="fd" type="s:declined" fixed="5"/>
  <xs:simpleType name="sm"><xs:restriction base="xs:int"><xs:assertion test="$value lt 10"/></xs:restriction></xs:simpleType>
  <xs:element name="f" type="s:sm" fixed="5"/>
  <xs:element name="fa"><xs:complexType><xs:attribute name="g" type="s:sm" fixed="5"/></xs:complexType></xs:element>`

// facetMember is codegen's sealed interface for facetSchema's m, and
// facetMemberInt, facetMemberEarly and facetMemberDate its variants.
type (
	facetMember      interface{ isFacetMember() }
	facetMemberInt   int32
	facetMemberEarly unionDate
	facetMemberDate  unionDate
)

func (facetMemberInt) isFacetMember()   {}
func (facetMemberEarly) isFacetMember() {}
func (facetMemberDate) isFacetMember()  {}

// facetMemberVariants is the WithBranches set of facetMember.
var facetMemberVariants = WithBranches[facetMember](facetMemberInt(0), facetMemberEarly{}, facetMemberDate{})

// facetDeclinedInt has the shape of codegen's sealed interface for
// facetSchema's declinedInt and for ndi, whose basic members are the same, and
// facetDeclinedIntDeclined and facetDeclinedIntInt its variants, matched to
// the members declined and xs:int in that order; facetDeclinedIntAttr is adi's
// struct.
type (
	facetDeclinedInt         interface{ isFacetDeclinedInt() }
	facetDeclinedIntDeclined int32
	facetDeclinedIntInt      int32
	facetDeclinedIntAttr     struct{ G facetDeclinedInt }
)

func (facetDeclinedIntDeclined) isFacetDeclinedInt() {}
func (facetDeclinedIntInt) isFacetDeclinedInt()      {}

// facetDeclinedIntVariants is the WithBranches set of facetDeclinedInt.
var facetDeclinedIntVariants = WithBranches[facetDeclinedInt](facetDeclinedIntDeclined(0), facetDeclinedIntInt(0))

// TestAppendAssertionsFacet pins Append for a simple type with an
// assertions facet, its {test}s decided under the assessment's evaluator
// (redecide): an atomic, a list, a union's own and a member union's facet
// that holds for the value, which is written, accepted and decoded back
// equal; a value the facet of its type, or of its variant's member, rejects,
// item 6 of Append's doc wrapping the cvc-assertions-valid verdict, dst
// unextended; and the union m, whose member early's {test} decides the
// ·active basic member· (dt-active-member): 2010-10-10 as xs:date's variant
// encodes, early's {test} false for it, and 2000-01-01 as xs:date's variant
// is item 7, early being active, as is 15 under n, which nested's facet
// rejects, leaving no member active; and f's and fa's fixed {value
// constraint}, of sm, held by its value (heldTo) and written.
func TestAppendAssertionsFacet(t *testing.T) {
	schema := schemaOf(t, facetSchema)
	roundTrip(t, schema, sname("a"), int32(5), `<a xmlns="urn:s">5</a>`, deepEqual[int32])
	roundTrip(t, schema, sname("l"), []int32{1, 2}, `<l xmlns="urn:s">1 2</l>`, deepEqual[[]int32])
	roundTrip(t, schema, sname("o"), unionU(unionUInt(5)), `<o xmlns="urn:s">5</o>`, deepEqual[unionU], unionVariants...)
	roundTrip(t, schema, sname("n"), unionU(unionUInt(5)), `<n xmlns="urn:s">5</n>`, deepEqual[unionU], unionVariants...)
	roundTrip(t, schema, sname("m"), facetMember(facetMemberDate(unionDateOf(2010, 10, 10))), `<m xmlns="urn:s">2010-10-10</m>`, deepEqual[facetMember], facetMemberVariants)
	roundTrip(t, schema, sname("m"), facetMember(facetMemberEarly(unionDateOf(2000, 1, 1))), `<m xmlns="urn:s">2000-01-01</m>`, deepEqual[facetMember], facetMemberVariants)
	roundTrip(t, schema, sname("f"), int32(5), `<f xmlns="urn:s">5</f>`, deepEqual[int32])
	roundTrip(t, schema, sname("fa"), vcGlobal{G: 5}, `<fa xmlns="urn:s" g="5"/>`, deepEqual[vcGlobal])
	for _, row := range []struct {
		name string
		err  func() ([]byte, error)
		want string
	}{
		{"atomic", func() ([]byte, error) {
			return appendChecked(t, []byte("pre"), schema, strict.New(), sname("a"), int32(15))
		}, "codec: Append: int32 holds 15, which simple type the anonymous simple type of element {urn:s}a declared at s.xsd:"},
		{"list", func() ([]byte, error) {
			return appendChecked(t, []byte("pre"), schema, strict.New(), sname("l"), []int32{1, 2, 3})
		}, "codec: Append: []int32 holds [1 2 3], written \"1 2 3\", which simple type the anonymous simple type of element {urn:s}l declared at s.xsd:"},
		{"union's own", func() ([]byte, error) {
			return appendChecked(t, []byte("pre"), schema, strict.New(), sname("o"), unionU(unionUInt(7)), unionVariants...)
		}, "codec: Append: unionU holds a codec.unionUInt written \"7\", which simple type the anonymous simple type of element {urn:s}o declared at s.xsd:"},
		{"variant's member", func() ([]byte, error) {
			return appendChecked(t, []byte("pre"), schema, strict.New(), sname("m"), facetMember(facetMemberEarly(unionDateOf(2010, 10, 10))), facetMemberVariants)
		}, "codec: Append: facetMember.(facetMemberEarly) holds 2010-10-10, which simple type the anonymous simple type of element {urn:s}m declared at s.xsd:"},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := row.err()
			if string(got) != "pre" {
				t.Errorf("Append returned %q, want dst unextended", got)
			}
			if !errors.Is(err, ErrInvalidValue) || !strings.HasPrefix(err.Error(), row.want) {
				t.Fatalf("Append returned %v, want item 6's ErrInvalidValue opening %q", err, row.want)
			}
			if rule, _ := xsderr.RuleOf(err); rule != "cvc-assertions-valid" {
				t.Errorf("RuleOf = %q, want cvc-assertions-valid", rule)
			}
		})
	}
	t.Run("early active", func(t *testing.T) {
		_, err := appendChecked(t, nil, schema, strict.New(), sname("m"), facetMember(facetMemberDate(unionDateOf(2000, 1, 1))), facetMemberVariants)
		_ = asDecline(t, err, "codec does not encode a value with no canonical representation: ")
		holds(t, err, `the ·active basic member· of its canonical representation "2000-01-01" is {urn:s}early, not its variant's member xs:date`)
	})
	t.Run("no member active", func(t *testing.T) {
		_, err := appendChecked(t, nil, schema, strict.New(), sname("n"), unionU(unionUInt(15)), unionVariants...)
		_ = asDecline(t, err, "codec does not encode a value with no canonical representation: ")
		holds(t, err, `no member of the union accepts its canonical representation "15"`)
	})
}

// TestAppendAssertionsFacetUndecided pins item 9 of Append's doc for a
// {test} the XPath subset declines: d's value; du's variant of the declining
// member; and xs:int's variant of declinedInt, whose declining member comes
// first, as di, as ldi's item, as adi's attribute and under ndi through the
// member union nd, are refused with an *UndecidedError and dst unextended,
// never written; and fd's value, its fixed {value constraint}'s comparison
// undecided, is item 7's decline. The union member row alone fails where
// encoder.activeMember reads a declined member's {test} as a rejection and
// tries the next member, xs:date, leaving none active, an item 7 decline.
// The declining member first, list item, attribute, member union and fixed
// value rows fail where recordedAssertions answers a declined {test} as
// holding, identification failing open: declined becomes the active member,
// not xs:int, an item 7 decline, and fd's comparison matches, leaving the
// assessment's item 9. The atomic and union member rows pass there, since
// item 9 of the assessment catches both whatever the write decides.
func TestAppendAssertionsFacetUndecided(t *testing.T) {
	schema := schemaOf(t, facetSchema)
	for _, row := range []struct {
		name string
		err  func() ([]byte, error)
	}{
		{"atomic", func() ([]byte, error) {
			return appendChecked(t, []byte("pre"), schema, strict.New(), sname("d"), int32(5))
		}},
		{"union member", func() ([]byte, error) {
			return appendChecked(t, []byte("pre"), schema, strict.New(), sname("du"), unionU(unionUInt(5)), unionVariants...)
		}},
		{"declining member first", func() ([]byte, error) {
			return appendChecked(t, []byte("pre"), schema, strict.New(), sname("di"), facetDeclinedInt(facetDeclinedIntInt(5)), facetDeclinedIntVariants)
		}},
		{"list item", func() ([]byte, error) {
			return appendChecked(t, []byte("pre"), schema, strict.New(), sname("ldi"), []facetDeclinedInt{facetDeclinedIntInt(5)}, facetDeclinedIntVariants)
		}},
		{"attribute", func() ([]byte, error) {
			return appendChecked(t, []byte("pre"), schema, strict.New(), sname("adi"), facetDeclinedIntAttr{G: facetDeclinedIntInt(5)}, facetDeclinedIntVariants)
		}},
		{"member union", func() ([]byte, error) {
			return appendChecked(t, []byte("pre"), schema, strict.New(), sname("ndi"), facetDeclinedInt(facetDeclinedIntInt(5)), facetDeclinedIntVariants)
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := row.err()
			if string(got) != "pre" {
				t.Errorf("Append returned %q, want dst unextended", got)
			}
			var ue *UndecidedError
			if !errors.As(err, &ue) {
				t.Fatalf("Append returned %v, want item 9's *UndecidedError", err)
			}
		})
	}
	t.Run("fixed value", func(t *testing.T) {
		_, err := appendChecked(t, nil, schema, strict.New(), sname("fd"), int32(5))
		_ = asDecline(t, err, "codec does not encode a value whose agreement with its value constraint value.ConstraintMatches does not decide")
	})
}

// TestFacetAssertionsAssess pins elementEncodes' bool for a simple type with
// an assertions facet: true for each of facetSchema's declarations, n's
// through its member union nested, which goshape.BasicMembers flattens away;
// n's fails under an assessUnionAssertions that reads st's own facets alone.
func TestFacetAssertionsAssess(t *testing.T) {
	schema := schemaOf(t, facetSchema)
	for _, name := range []string{"a", "l", "o", "m", "n", "d", "du", "di", "ldi", "adi", "ndi", "fd", "f", "fa"} {
		decl, ok := schema.Element(sname(name))
		if !ok {
			t.Fatalf("no declaration %s", name)
		}
		assess, err := elementEncodes(schema, decl)
		if err != nil || !assess {
			t.Errorf("elementEncodes(%s) = %v, %v, want true, nil", name, assess, err)
		}
	}
}

// TestAppendAssertionsFacetFirst pins item 6's document order under the
// second write (redecide): a's value, which small's {test} rejects, is
// reported ahead of the later U+0000 in skipped content, which the first
// write, deciding no {test}, found alone, though the document assessed
// between the two is not well-formed.
func TestAppendAssertionsFacetFirst(t *testing.T) {
	schema := schemaOf(t, `<xs:simpleType name="small"><xs:restriction base="xs:string"><xs:assertion test="$value ne 'zz'"/></xs:restriction></xs:simpleType>`+
		`<xs:element name="r"><xs:complexType><xs:sequence><xs:element name="a" type="s:small"/><xs:any processContents="skip"/></xs:sequence></xs:complexType></xs:element>`)
	_, err := appendChecked(t, nil, schema, strict.New(), sname("r"), seqWild{A: "zz", Any: anyElement{Local: "w", Content: anyType{Text: "\x00"}}})
	if want := `codec: Append: seqWild.A holds "zz", which simple type {urn:s}small`; !errors.Is(err, ErrInvalidValue) || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("Append returned %v, want item 6's ErrInvalidValue opening %q", err, want)
	}
}
