package parser_test

import (
	"strings"
	"testing"
)

// TestMessagesCiteTheirRuleInline pins, whole through Error(), one message per
// parser site that once closed on a § number or a trailing parenthetical
// citation (#2372): each opens with the offending item and value and, where a
// rule governs, cites it by rule ID and clause as a clause of its own sentence,
// as STYLE E5 shapes it. A grammar fault with no rule ID behind it names its
// production or content model after the fact. Every row's want is checked to
// carry no "§" and to end on no ")", so a row added in the old shape fails
// before Parse runs. The src-resolve clause 1.1 base= and clause 1.7 <key ref=>
// sites are pinned whole in TestSrcResolveNamesTheNearDeclaration, and
// simpleTypeBody's two in TestSimpleTypeBodyRejectionsCarryNoRule.
func TestMessagesCiteTheirRuleInline(t *testing.T) {
	const head = `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:vc="http://www.w3.org/2007/XMLSchema-versioning">`
	const tail = `</xs:schema>`
	for _, tc := range []struct {
		name string
		docs map[string]string
		want string
	}{
		{"src-cip vc:typeAvailable item outside xs:QName",
			map[string]string{"main.xsd": head + `<xs:element name="e" vc:typeAvailable="a:b:c"/>` + tail},
			`main.xsd:1:132: [src-cip] vc:typeAvailable item "a:b:c" on <element> is not in the ·lexical space· of xs:QName, since a QName's prefix and local part are both NCNames, and an NCName carries no colon, so a QName holds at most one, but src-cip requires this attribute's value to be a list of xs:QName`},
		{"src-cip vc:minVersion outside xs:decimal",
			map[string]string{"main.xsd": head + `<xs:element name="e" vc:minVersion="abc"/>` + tail},
			`main.xsd:1:132: [src-cip] vc:minVersion value "abc" on <element> is not in the ·lexical space· of xs:decimal, which src-cip requires it to be valid against`},
		{"src-override duplicate target",
			map[string]string{
				"main.xsd": head + `<xs:override schemaLocation="o.xsd"><xs:simpleType name="T"><xs:restriction base="xs:string"/></xs:simpleType><xs:simpleType name="T"><xs:restriction base="xs:int"/></xs:simpleType></xs:override>` + tail,
				"o.xsd":    head + `<xs:simpleType name="T"><xs:restriction base="xs:string"/></xs:simpleType>` + tail},
			`main.xsd:1:221: [src-override] <override> has two <simpleType> children named "T" (the first at main.xsd:1:147), a duplicate override target: the Transformation for xs:override stylesheet would resolve it to the first, but the XML Schema WG resolved in W3C Bugzilla 17617 that an erratum is needed to make it an error, so this processor reports it under src-override`},
		{"cvc-datatype-valid id outside xs:ID",
			map[string]string{"main.xsd": head + `<xs:element name="e" id="1a"/>` + tail},
			`main.xsd:1:132: [cvc-datatype-valid] <element> id "1a" is not in the ·lexical space· of xs:ID, the type the schema for schema documents declares for it, since an xs:ID is an NCName, which carries no colon and begins with a letter or '_', and cvc-datatype-valid clause 1 requires it to match the pattern xs:ID inherits from xs:NCName`},
		{"cvc-id duplicate id",
			map[string]string{"main.xsd": head + `<xs:element name="e" id="a"/><xs:element name="f" id="a"/>` + tail},
			`main.xsd:1:161: [cvc-id] <element> id "a" duplicates the id of the <element> at main.xsd:1:111: an xs:ID value identifies one element of its schema document, and cvc-id clause 2 forbids an ID bound to more than one element`},
		{"cvc-datatype-valid block outside xs:blockSet",
			map[string]string{"main.xsd": head + `<xs:element name="e" block="foo"/>` + tail},
			`main.xsd:1:132: [cvc-datatype-valid] <element> block "foo" is not in the ·lexical space· of xs:blockSet, the type xs:topLevelElement declares block with, since it is neither #all alone nor a whitespace-separated list of extension, restriction, substitution, but cvc-datatype-valid clause 2.3 requires it to be valid against one of that union's members`},
		{"cvc-datatype-valid name outside xs:NCName",
			map[string]string{"main.xsd": head + `<xs:element name="a:b"/>` + tail},
			`main.xsd:1:123: [cvc-datatype-valid] <element> name "a:b" is not in the ·lexical space· of xs:NCName, the type the schema for schema documents declares for it, since an NCName carries no colon and begins with a letter or '_', and cvc-datatype-valid clause 1 requires it to match xs:NCName's pattern`},
		{"no-xmlns",
			map[string]string{"main.xsd": head + `<xs:attribute name="xmlns"/>` + tail},
			`main.xsd:1:125: [no-xmlns] attribute declaration has "xmlns" as its {name}, the name [XML Infoset] identifies as a namespace attribute rather than an ordinary one, which a schema neither need nor may declare and no-xmlns forbids whether the declaration is local or top-level`},
		{"no-xsi",
			map[string]string{"main.xsd": `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" targetNamespace="http://www.w3.org/2001/XMLSchema-instance"><xs:attribute name="a"/>` + tail},
			`main.xsd:1:116: [no-xsi] attribute declaration xsi:a has the XML Schema Instance namespace as its {target namespace}, whose only attribute declarations are the four Built-in Attribute Declarations — xsi:type, xsi:nil, xsi:schemaLocation, xsi:noNamespaceSchemaLocation — that every schema holds by definition, and no-xsi forbids a schema document to declare one there whether the declaration is local or top-level`},
		{"cvc-datatype-valid type= outside xs:QName",
			map[string]string{"main.xsd": head + `<xs:element name="e" type=":a"/>` + tail},
			`main.xsd:1:132: [cvc-datatype-valid] <element> type value ":a" is not in the ·lexical space· of xs:QName, the type the schema for schema documents declares for it, since a QName's prefix is an NCName and is never empty, but cvc-datatype-valid clause 2.1 requires it to be`},
		{"src-resolve unbound prefix",
			map[string]string{"main.xsd": head + `<xs:element name="e" type="p:a"/>` + tail},
			`main.xsd:1:132: [src-resolve] the QName prefix "p" of "p:a" does not resolve to an in-scope namespace, which src-resolve requires it to`},
		{"e-props-correct local substitutionGroup",
			map[string]string{"main.xsd": head + `<xs:element name="h"/><xs:complexType name="c"><xs:sequence><xs:element name="x" substitutionGroup="h"/></xs:sequence></xs:complexType>` + tail},
			`main.xsd:1:171: [e-props-correct] a local <element> carries a substitutionGroup attribute, which the schema for schema documents declares use="prohibited" on xs:localElement, since e-props-correct clause 3 confines a non-empty {substitution group affiliations} to a global {scope}.{variety}`},
		{"ct-props-correct open content mode",
			map[string]string{"main.xsd": head + `<xs:complexType name="c"><xs:openContent mode="bogus"><xs:any/></xs:openContent><xs:sequence/></xs:complexType>` + tail},
			`main.xsd:1:136: [ct-props-correct] open content mode "bogus" is not one of none, interleave or suffix, which ct-props-correct clause 1 requires it to be`},
		{"second content alternative on <complexType>",
			map[string]string{"main.xsd": head + `<xs:complexType name="c"><xs:simpleContent><xs:extension base="xs:string"/></xs:simpleContent><xs:complexContent><xs:extension base="xs:anyType"/></xs:complexContent></xs:complexType>` + tail},
			`parser: <complexContent> at main.xsd:1:205 is a second content alternative on the <complexType> at main.xsd:1:111, which the schema for schema documents prohibits: xs:complexTypeModel is a plain xs:choice, so a <complexType> carries exactly one of <simpleContent>, <complexContent>, or the implicit-content form`},
		{"second derivation alternant on <simpleContent>",
			map[string]string{"main.xsd": head + `<xs:complexType name="c"><xs:simpleContent><xs:extension base="xs:string"/><xs:restriction base="xs:string"/></xs:simpleContent></xs:complexType>` + tail},
			`parser: <restriction> at main.xsd:1:186 is a second derivation alternant on the <simpleContent> at main.xsd:1:136, which the schema for schema documents prohibits: xs:simpleContent holds a plain xs:choice, so a <simpleContent> carries exactly one of <restriction>, <extension>`},
		{"<simpleContent> with no derivation",
			map[string]string{"main.xsd": head + `<xs:complexType name="c"><xs:simpleContent/></xs:complexType>` + tail},
			`parser: <simpleContent> at main.xsd:1:136 has neither a <restriction> nor an <extension> child, one of which the <simpleContent> content model (annotation?, (restriction | extension)) requires`},
		{"second derivation alternant on <complexContent>",
			map[string]string{"main.xsd": head + `<xs:complexType name="c"><xs:complexContent><xs:extension base="xs:anyType"/><xs:restriction base="xs:anyType"/></xs:complexContent></xs:complexType>` + tail},
			`parser: <restriction> at main.xsd:1:188 is a second derivation alternant on the <complexContent> at main.xsd:1:136, which the schema for schema documents prohibits: xs:complexContent holds a plain xs:choice, so a <complexContent> carries exactly one of <restriction>, <extension>`},
		{"<complexContent> with no derivation",
			map[string]string{"main.xsd": head + `<xs:complexType name="c"><xs:complexContent/></xs:complexType>` + tail},
			`parser: <complexContent> at main.xsd:1:136 has neither a <restriction> nor an <extension> child, one of which the <complexContent> content model (annotation?, (restriction | extension)) requires`},
		{"<redefine> child outside its content model",
			map[string]string{"main.xsd": head + `<xs:redefine schemaLocation="r.xsd"><xs:element name="x"/></xs:redefine>` + tail, "r.xsd": head + tail},
			`parser: <redefine> at main.xsd:1:111 has a <element> child at main.xsd:1:147, but the <redefine> content model (annotation | (simpleType | complexType | group | attributeGroup))* admits no other — <element>, <attribute> and <notation> are <override>'s, not <redefine>'s`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if strings.Contains(tc.want, "§") || strings.HasSuffix(tc.want, ")") {
				t.Fatalf("want %q cites a § number or closes on a parenthetical", tc.want)
			}
			_, err := parseMap(t, "main.xsd", tc.docs)
			if err == nil {
				t.Fatal("Parse accepted the document")
			}
			if got := err.Error(); got != tc.want {
				t.Errorf("Error() =\n  %s\nwant\n  %s", got, tc.want)
			}
		})
	}
}
