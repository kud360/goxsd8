package parser_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/xsderr"
)

// TestS4SGrammarFaultsNameTheirProduction pins the ONE thing every s4s-grammar
// rejection owes its reader beyond the offending item and its location: the
// Appendix A production the schema document violates (xsderr/doc.go, "The
// s4s-grammar class"). The class carries no Rule — §2.4 clause 1 (sd-valid,
// xmlschema11-1.md:615) is anchored but uncataloged — so the production name is
// the only citation these messages can carry, and a message without one leaves
// the author nothing to look up (#975).
//
// Every row asserts BOTH the production and a fragment identifying the fault, so
// a row cannot pass on some other document-level rejection that happens to name
// a production of its own, and every row asserts a PLAIN error: charging any
// src-*/cvc-*/cos-* over this class would be a fabricated verdict (STYLE E2).
//
// The six-kind top-level table lives in TestProduceNamelessTopLevelRejected
// (produce_groups_test.go), which pins topLevelGrammar's whole mapping row by
// row, and produceComplexType's nameless backstop — the one message of the class
// no schema document can draw — in produce_s4sgrammar_internal_test.go.
func TestS4SGrammarFaultsNameTheirProduction(t *testing.T) {
	// A slice, not a map: subtest order is output (STYLE D2).
	for _, tc := range []struct {
		name        string
		docs        map[string]string
		wantGrammar string // the Appendix A production the message must name
		wantFault   string // a fragment of the fault itself, so no row passes on another
	}{
		{
			name:        "<include> with no schemaLocation",
			docs:        map[string]string{"main.xsd": wrap("urn:a", `<xs:include/>`)},
			wantGrammar: "xs:include",
			wantFault:   "has no schemaLocation attribute",
		},
		{
			name:        "<redefine> with no schemaLocation",
			docs:        map[string]string{"main.xsd": wrap("urn:a", `<xs:redefine/>`)},
			wantGrammar: "xs:redefine",
			wantFault:   "has no schemaLocation attribute",
		},
		{
			name: "<override> with no schemaLocation",
			docs: map[string]string{"main.xsd": wrap("urn:a",
				`<xs:override><xs:element name="e" type="xs:string"/></xs:override>`)},
			wantGrammar: "xs:override",
			wantFault:   "has no schemaLocation attribute",
		},
		{
			// The four redefinable kinds take the TOP LEVEL's own productions:
			// §4.2.4's content model reaches the same global element declarations
			// through xs:redefinable (xmlschema11-1.md:4465).
			name:        "redefining <simpleType> with no name",
			docs:        redefining(`<xs:simpleType><xs:restriction base="xs:string"/></xs:simpleType>`),
			wantGrammar: "xs:topLevelSimpleType",
			wantFault:   "has no name attribute",
		},
		{
			name:        "redefining <complexType> with no name",
			docs:        redefining(`<xs:complexType><xs:sequence/></xs:complexType>`),
			wantGrammar: "xs:topLevelComplexType",
			wantFault:   "has no name attribute",
		},
		{
			name: "redefining <group> with no name",
			docs: redefining(`<xs:group><xs:sequence>` +
				`<xs:element name="b" type="xs:string"/></xs:sequence></xs:group>`),
			wantGrammar: "xs:namedGroup",
			wantFault:   "has no name attribute",
		},
		{
			name: "redefining <attributeGroup> with no name",
			docs: redefining(`<xs:attributeGroup>` +
				`<xs:attribute name="b" type="xs:string"/></xs:attributeGroup>`),
			wantGrammar: "xs:namedAttributeGroup",
			wantFault:   "has no name attribute",
		},
		{
			// <schema>'s own model is anonymous, so the productions its two groups
			// are named by are the citation this row demands (#1380).
			name:        "unmapped name at the top level",
			docs:        map[string]string{"main.xsd": wrap("urn:a", `<xs:field xpath="."/>`)},
			wantGrammar: "xs:schemaTop",
			wantFault:   "fills no position of the content model",
		},
		{
			name: "<annotation> nested in <annotation>",
			docs: map[string]string{"main.xsd": wrap("urn:a",
				`<xs:annotation><xs:annotation><xs:appinfo>a</xs:appinfo></xs:annotation></xs:annotation>`)},
			wantGrammar: "xs:annotation's content model",
			wantFault:   "<annotation> child of <annotation>",
		},
		{
			name: "<openContent> beside <simpleContent>",
			docs: map[string]string{"main.xsd": wrap("urn:a",
				`<xs:complexType name="T"><xs:openContent><xs:any/></xs:openContent>`+
					`<xs:simpleContent><xs:extension base="xs:string"/></xs:simpleContent></xs:complexType>`)},
			wantGrammar: "xs:openContent",
			wantFault:   "is in a position the schema for schema documents does not allow",
		},
		{
			name:        "<defaultOpenContent> with no <any>",
			docs:        map[string]string{"main.xsd": wrap("urn:a", `<xs:defaultOpenContent/>`)},
			wantGrammar: "xs:defaultOpenContent",
			wantFault:   "has no <any> child",
		},
		{
			name: "<defaultOpenContent mode=none>",
			docs: map[string]string{"main.xsd": wrap("urn:a",
				`<xs:defaultOpenContent mode="none"><xs:any/></xs:defaultOpenContent>`)},
			wantGrammar: "xs:defaultOpenContent",
			wantFault:   `mode="none"`,
		},
		{
			// The facet position's own model, whose ##other wildcard excludes the
			// XSD namespace — so a misspelled facet has no position to fall through
			// to (#972).
			name: "misspelled facet under a <simpleType>'s <restriction>",
			docs: map[string]string{"main.xsd": wrap("urn:a",
				`<xs:simpleType name="T"><xs:restriction base="xs:string">`+
					`<xs:whitespace value="collapse"/></xs:restriction></xs:simpleType>`)},
			wantGrammar: "xs:simpleRestrictionModel",
			wantFault:   "does not admit under the <restriction>",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseMap(t, "main.xsd", tc.docs)
			if err == nil {
				t.Fatalf("Parse succeeded, want the s4s-grammar fault %q", tc.wantFault)
			}
			var xe *xsderr.Error
			if errors.As(err, &xe) {
				t.Fatalf("error = %v (rule %s), want a plain Go error rather than a rule verdict", err, xe.Rule)
			}
			if !strings.Contains(err.Error(), tc.wantFault) {
				t.Fatalf("error = %v, want it to report %q", err, tc.wantFault)
			}
			if !strings.Contains(err.Error(), tc.wantGrammar) {
				t.Fatalf("error = %v, want it to name the Appendix A production %s it violates", err, tc.wantGrammar)
			}
		})
	}
}

// TestS4SGrammarFaultsCiteTheSpecSection pins, whole, the text of every
// s4s-grammar message that cites where its production or content model is
// read: each names the production and then the spec section the printed model is
// quoted from, by title, with no `§` and no line of this repository's
// docs/specs/md (STYLE E5, #4348). A row per fmt.Errorf site, and one more for
// each further grammar or section a site prints; the whole-message pin is what
// fails if a citation drifts back to a repository line or an argument moves.
func TestS4SGrammarFaultsCiteTheSpecSection(t *testing.T) {
	// A slice, not a map: subtest order is output (STYLE D2).
	for _, tc := range []struct {
		name string
		body string // the <schema>'s children, from line 2
		want string
	}{
		{
			name: "undeclared attribute, Structures roster",
			body: `<xs:element name="e" typo="x"/>`,
			want: `parser: <element> at mem://produce.xsd:2:1 carries a typo attribute, which the schema for schema documents declares nowhere on <element>: xs:element, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, declares name, ref, type, substitutionGroup, minOccurs, maxOccurs, default, fixed, nillable, abstract, final, block, form, targetNamespace, id, and beyond those the ##other wildcard of xs:openAttrs admits attributes from other namespaces alone`,
		},
		{
			name: "undeclared attribute, Datatypes roster",
			body: `<xs:simpleType name="T" typo="x"><xs:restriction base="xs:string"/></xs:simpleType>`,
			want: `parser: <simpleType> at mem://produce.xsd:2:1 carries a typo attribute, which the schema for schema documents declares nowhere on <simpleType>: xs:simpleType, as XSD 1.1 Datatypes, Appendix A (Schema for Schema Documents) gives it, declares final, name, id, and beyond those the ##other wildcard of xs:openAttrs admits attributes from other namespaces alone`,
		},
		{
			name: "undeclared attribute, <appinfo>'s own wildcard",
			body: `<xs:annotation><xs:appinfo typo="x"/></xs:annotation>`,
			want: `parser: <appinfo> at mem://produce.xsd:2:16 carries a typo attribute, which the schema for schema documents declares nowhere on <appinfo>: xs:appinfo, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, declares source, and beyond those the ##other wildcard of xs:appinfo admits attributes from other namespaces alone`,
		},
		{
			name: "undeclared attribute, <documentation>'s own wildcard",
			body: `<xs:annotation><xs:documentation typo="x"/></xs:annotation>`,
			want: `parser: <documentation> at mem://produce.xsd:2:16 carries a typo attribute, which the schema for schema documents declares nowhere on <documentation>: xs:documentation, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, declares source, xml:lang, and beyond those the ##other wildcard of xs:documentation admits attributes from other namespaces alone`,
		},
		{
			name: "child in another namespace fills no position",
			body: `<xs:element name="e"><f:x xmlns:f="urn:f"/></xs:element>`,
			want: `parser: <{urn:f}x> at mem://produce.xsd:2:22 fills no position of the content model the schema for schema documents gives the <element> at mem://produce.xsd:2:1: xs:element's content model, as XSD 1.1 Structures, section 3.3.2 (XML Representation of Element Declaration Schema Components) gives it, is (annotation?, ((simpleType | complexType)?, alternative*, (unique | key | keyref)*)), which admits no element in namespace "urn:f" in any position`,
		},
		{
			name: "XSD child fills no position",
			body: `<xs:attribute name="a"><xs:element name="b"/></xs:attribute>`,
			want: `parser: <element> at mem://produce.xsd:2:24 fills no position of the content model the schema for schema documents gives the <attribute> at mem://produce.xsd:2:1: xs:attribute's content model, as XSD 1.1 Structures, section 3.2.2 (XML Representation of Attribute Declaration Schema Components) gives it, is (annotation?, simpleType?), which admits no <element> in any position`,
		},
		{
			name: "position repeated",
			body: `<xs:attribute name="a"><xs:simpleType><xs:restriction base="xs:string"/></xs:simpleType><xs:simpleType><xs:restriction base="xs:string"/></xs:simpleType></xs:attribute>`,
			want: `parser: <simpleType> at mem://produce.xsd:2:89 repeats a position the schema for schema documents admits at most once among the children of the <attribute> at mem://produce.xsd:2:1: xs:attribute's content model, as XSD 1.1 Structures, section 3.2.2 (XML Representation of Attribute Declaration Schema Components) gives it, is (annotation?, simpleType?)`,
		},
		{
			name: "position repeated, Datatypes summary",
			body: `<xs:simpleType name="T"><xs:restriction base="xs:string"/><xs:list itemType="xs:string"/></xs:simpleType>`,
			want: `parser: <list> at mem://produce.xsd:2:59 repeats a position the schema for schema documents admits at most once among the children of the <simpleType> at mem://produce.xsd:2:1: xs:simpleType's content model, as XSD 1.1 Datatypes, section 4.1.2 (XML Representation of Simple Type Definition Schema Components) gives it, is (annotation?, (restriction | list | union))`,
		},
		{
			name: "child out of order",
			body: `<xs:complexType name="T"><xs:attribute name="a"/><xs:sequence/></xs:complexType>`,
			want: `parser: <sequence> at mem://produce.xsd:2:50 is out of the child order the schema for schema documents requires of the <complexType> at mem://produce.xsd:2:1: xs:complexTypeModel's content model, as XSD 1.1 Structures, section 3.4.2 (XML Representation of Complex Type Definition Schema Components) gives it, is (annotation?, (simpleContent | complexContent | (openContent?, (group | all | choice | sequence)?, ((attribute | attributeGroup)*, anyAttribute?), assert*))), and a <sequence> may not follow the children written before it here`,
		},
		{
			name: "XSD child fills no position, Appendix A model",
			body: `<xs:group name="g"><xs:sequence/><xs:element name="e"/></xs:group>`,
			want: `parser: <element> at mem://produce.xsd:2:34 fills no position of the content model the schema for schema documents gives the <group> at mem://produce.xsd:2:1: xs:namedGroup's content model, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, is (annotation?, (all | choice | sequence)), which admits no <element> in any position`,
		},
		{
			name: "late annotation",
			body: `<xs:group name="g"><xs:sequence/><xs:annotation/></xs:group>`,
			want: `parser: <annotation> at mem://produce.xsd:2:34 follows the <sequence> at mem://produce.xsd:2:20 among the children of the <group> at mem://produce.xsd:2:1: xs:annotated's content model, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, is (annotation?), which every content model the schema for schema documents gives <group> opens with and admits an <annotation> nowhere after`,
		},
		{
			name: "unmapped name at the top level",
			body: `<xs:field xpath="."/>`,
			want: `parser: <field> at mem://produce.xsd:2:1 fills no position of the content model the schema for schema documents gives the <schema> at mem://produce.xsd:1:1: the content model of the anonymous type of xs:schema, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, is (xs:composition*, (defaultOpenContent, annotation*)?, (xs:schemaTop, annotation*)*), where xs:composition is include|import|redefine|override|annotation and xs:schemaTop is simpleType|complexType|group|attributeGroup|element|attribute|notation, so it admits no <field> in any position`,
		},
		{
			name: "misspelled facet under a <simpleType>'s <restriction>",
			body: `<xs:simpleType name="T"><xs:restriction base="xs:string"><xs:whitespace value="collapse"/></xs:restriction></xs:simpleType>`,
			want: `parser: <whitespace> at mem://produce.xsd:2:58 is a child the schema for schema documents does not admit under the <restriction> at mem://produce.xsd:2:25: a <simpleType>'s <restriction> extends xs:annotated with the group xs:simpleRestrictionModel, and its content model, as XSD 1.1 Datatypes, section 4.1.2 (XML Representation of Simple Type Definition Schema Components) gives it, is (annotation?, (simpleType?, (minExclusive | minInclusive | maxExclusive | maxInclusive | totalDigits | fractionDigits | length | minLength | maxLength | enumeration | whiteSpace | pattern | assertion | explicitTimezone | {any with namespace: ##other})*)), whose wildcard position excludes the XSD namespace`,
		},
		{
			name: "second compositor in a named group",
			body: `<xs:group name="g"><xs:sequence/><xs:choice/></xs:group>`,
			want: `parser: <choice> at mem://produce.xsd:2:34 is a second <all>, <choice> or <sequence> in the body of the named <group> at mem://produce.xsd:2:1, which already carries the <sequence> at mem://produce.xsd:2:20: xs:namedGroup's content model, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, is (annotation?, (all | choice | sequence)), whose inner choice is minOccurs="1" maxOccurs="1" and so admits exactly one`,
		},
		{
			name: "named group body not a compositor",
			body: `<xs:group name="g"><xs:element name="e"/></xs:group>`,
			want: `parser: <element> at mem://produce.xsd:2:20 is not admitted in the body of the named <group> at mem://produce.xsd:2:1: xs:namedGroup's content model, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, is (annotation?, (all | choice | sequence)), which admits exactly one <all>, <choice> or <sequence> and no other element`,
		},
		{
			name: "named group with no body",
			body: `<xs:group name="g"/>`,
			want: `parser: the named <group> at mem://produce.xsd:2:1 has no <all>, <choice> or <sequence> child: xs:namedGroup's content model, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, is (annotation?, (all | choice | sequence)), whose inner choice is minOccurs="1" maxOccurs="1" and so requires exactly one`,
		},
		{
			name: "occurrence on a named group's <sequence>",
			body: `<xs:group name="g"><xs:sequence minOccurs="1"/></xs:group>`,
			want: `parser: <sequence> at mem://produce.xsd:2:20 carries a minOccurs attribute, which the schema for schema documents prohibits on the body of the named <group> at mem://produce.xsd:2:1: xs:simpleExplicitGroup, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, restricts minOccurs to use="prohibited", and it is legal on a local compositor alone`,
		},
		{
			name: "occurrence on a named group's <all>",
			body: `<xs:group name="g"><xs:all maxOccurs="1"/></xs:group>`,
			want: `parser: <all> at mem://produce.xsd:2:20 carries a maxOccurs attribute, which the schema for schema documents prohibits on the body of the named <group> at mem://produce.xsd:2:1: xs:namedGroup's own <all> arm, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, restricts maxOccurs to use="prohibited", and it is legal on a local compositor alone`,
		},
		{
			name: "unexpected child of a <sequence>",
			body: `<xs:complexType name="T"><xs:sequence><xs:attribute name="a"/></xs:sequence></xs:complexType>`,
			want: `parser: unexpected model group child <attribute> at mem://produce.xsd:2:39 under the <sequence> at mem://produce.xsd:2:26: its content after the optional <annotation> is xs:nestedParticle, which, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, admits <element>, <group>, <choice>, <sequence> and <any>`,
		},
		{
			name: "unexpected child of an <all>",
			body: `<xs:complexType name="T"><xs:all><xs:attribute name="a"/></xs:all></xs:complexType>`,
			want: `parser: unexpected model group child <attribute> at mem://produce.xsd:2:34 under the <all> at mem://produce.xsd:2:26: its content after the optional <annotation> is xs:allModel, which, as XSD 1.1 Structures, Appendix A (Schema for Schema Documents) gives it, admits <element>, <any> and <group>`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := produce(t, wrap("urn:x", "\n"+tc.body))
			if err == nil {
				t.Fatalf("Produce succeeded, want %q", tc.want)
			}
			var xe *xsderr.Error
			if errors.As(err, &xe) {
				t.Fatalf("error = %v (rule %s), want a plain Go error rather than a rule verdict", err, xe.Rule)
			}
			if got := err.Error(); got != tc.want {
				t.Errorf("error =\n%s\nwant\n%s", got, tc.want)
			}
		})
	}
}
