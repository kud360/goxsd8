package parser

import (
	"fmt"
	"slices"
	"strings"
)

// s4sAttrRoster is every attribute name the schema for schema documents
// declares on one s4s element name, together with the Appendix A production the
// names are transcribed from, the Appendix A that production sits in,
// Structures' or Datatypes', and the type whose <xs:anyAttribute
// namespace="##other"> admits the element's attributes from other namespaces.
// All four reach the diagnostic, exactly as s4sModel's grammar, section and
// model do (produce_s4sorder.go); the line the production begins at is the
// comment above its row, and the diagnostic never prints it.
//
// wildcard is s4sOpenAttrs for every production that reaches xs:openAttrs
// (:4412), directly or through xs:annotated (:4426), and the production itself
// for the two that reach no named base and write the wildcard inline.
//
// declares holds xml:lang, the one PREFIXED name Appendix A declares on an s4s
// element, as that QName, on the two elements that declare it, <schema> and
// <documentation> (:4581, :5743). rejectUndeclaredAttrs matches only NO-NAMESPACE
// attributes against declares, and an attribute written xml:lang is always in the
// XML namespace, so that entry is never matched: it is there for the diagnostic
// to print.
//
// declares is the UNION over every production the element name is written
// through, which is what makes it the right roster for the one question
// rejectUndeclaredAttrs asks — is this name admitted ANYWHERE on this element?
// Where an element name has more than one production the productions are
// restrictions of one base type, so the base's own declarations ARE that union
// and one citation is exact: xs:topLevelElement and xs:localElement both restrict
// xs:element (:5086, :5110), xs:topLevelAttribute restricts xs:attribute (:4703),
// xs:topLevelComplexType and xs:localComplexType restrict xs:complexType (:4804,
// :4816), xs:topLevelSimpleType and xs:localSimpleType restrict xs:simpleType
// (xmlschema11-2.md:3876, :3894), xs:namedGroup and xs:groupRef restrict xs:group
// through xs:realGroup (:5187, :5217, :5171), and xs:namedAttributeGroup and
// xs:attributeGroupRef restrict xs:attributeGroup (:5502, :5516).
//
// A restriction NARROWING the base to use="prohibited" is not a narrowing of this
// roster: the name is still declared by the base, so it is a name the grammar
// admits somewhere on the element and rejectUndeclaredAttrs may not claim it.
// rejectProhibitedAttrs (produce.go) and rejectProhibitedRefAttrs are the checks
// that own it, and the roster below is the invariant that keeps the two apart —
// every name either of them prohibits appears here (the tests beside this file
// pin it).
//
// The one place that reading does NOT hold is where NO production of the element
// name declares the attribute, only some base type shared with other element
// names. <choice> and <sequence> are written through xs:explicitGroup (:5229) and
// xs:simpleExplicitGroup (:5246) alone, both of which set name and ref to
// use="prohibited"; the xs:group they descend from (:5155) declares the pair for
// <group>'s sake, and <choice name="x"> is admitted by nothing. So those two, and
// <all> (:5286, and the further-restricted inline declaration at :5192), take
// xs:explicitGroup and xs:all as their citation rather than xs:group.
//
// declares is in the production's own declaration order, read top to bottom, with
// the id xs:annotated contributes (:4426, :4438) last — so the leading run is
// diffable line by line against the cited production, and the trailing id is
// visibly absent from the two productions not built on xs:annotated.
type s4sAttrRoster struct {
	grammar  string
	section  string
	wildcard string
	declares []string
}

// s4sOpenAttrs is the wildcard of every s4sAttrRoster whose production reaches
// xs:openAttrs.
const s4sOpenAttrs = "xs:openAttrs"

// s4sAttrRosters is the roster for every element name Appendix A declares a
// production for, keyed by local name. The map is READ by key alone and never
// ranged into output (STYLE D2); the tests beside this file sort its keys.
//
// These are TRANSCRIBED from Appendix A, not generated, on the footing
// produce_s4sorder.go's s4sModel tables and rejectProhibitedAttrs' own roster
// already stand on: generating them means flattening Appendix A itself —
// resolving xs:attributeGroup refs and the xs:restriction/xs:extension chains
// through xs:annotated — which is its own tool and its own grounding (PRINCIPLES
// 26 targets spec DATA tables: builtin properties, hfn definitions, regex and
// facet tables). Each entry names the production, and the comment above it the
// line the production is transcribed from, so an entry is diffable against the
// spec text one lookup away.
//
// A name absent from this table has NO roster and is never charged, and for an
// element in the XSD namespace whose local name Appendix A declares nothing for
// that is correct: the element is itself the fault, and the charge for it is on
// the element side rather than here — at the top level of <schema> by
// rejectUnmappedTopLevel (produce.go, #1380), and under an owner carrying an
// s4sModel by checkS4SChildOrder's fills-no-position fault (produce_s4sorder.go).
// #1036 owns the remaining top-level arm, a child OUTSIDE the XSD namespace.
//
// What this table is itself silent on is the precisionDecimal extension facets
// <maxScale> and <minScale> (xsd-precisionDecimal.md §4.2, §4.3): they have an XML
// Representation Summary and no Appendix A production at all, so they are
// transcribed nowhere here and their attributes go unchecked. That is the
// direction this check may err in, and it is the same one s4sFacetElement's own
// over-admission of the pair takes (#1389).
var s4sAttrRosters = map[string]s4sAttrRoster{
	// xs:schema extends xs:openAttrs DIRECTLY rather than through xs:annotated —
	// the carve-out xs:annotated's own documentation states, "extended by all types
	// which allow annotation other than <schema> itself" (:4429) — so its id is its
	// own declaration, not an inherited one, and xml:lang (:4581) follows it.
	//
	// Transcribed from xmlschema11-1.md:4546.
	"schema": {"xs:schema", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"targetNamespace", "version", "finalDefault", "blockDefault",
		"attributeFormDefault", "elementFormDefault", "defaultAttributes",
		"xpathDefaultNamespace", "id", "xml:lang",
	}},

	// xs:element pulls in xs:defRef (:4636, name and ref) and xs:occurs (:4627,
	// minOccurs and maxOccurs); every one of the five xs:topLevelElement prohibits
	// is among them.
	//
	// Transcribed from xmlschema11-1.md:5044.
	"element": {"xs:element", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"name", "ref", "type", "substitutionGroup", "minOccurs", "maxOccurs",
		"default", "fixed", "nillable", "abstract", "final", "block", "form",
		"targetNamespace", "id",
	}},

	// xs:attribute pulls in xs:defRef (:4636) and declares no occurrence pair at
	// any level, the asymmetry rejectProhibitedAttrs' doc records.
	//
	// Transcribed from xmlschema11-1.md:4677.
	"attribute": {"xs:attribute", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"name", "ref", "type", "use", "default", "fixed", "form",
		"targetNamespace", "inheritable", "id",
	}},

	// Transcribed from xmlschema11-1.md:4778.
	"complexType": {"xs:complexType", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"name", "mixed", "abstract", "final", "block", "defaultAttributesApply",
		"id",
	}},

	// Transcribed from xmlschema11-2.md:3861.
	"simpleType": {"xs:simpleType", s4sDatatypesAppendixA, s4sOpenAttrs, []string{
		"final", "name", "id",
	}},

	// <restriction> is written through FOUR productions and base is the only
	// attribute any of them declares: xs:restrictionType (:4831, base required),
	// its two restrictions xs:complexRestrictionType (:4850) and
	// xs:simpleRestrictionType (:4960), and the datatypes-side <restriction>
	// element (xmlschema11-2.md:3940, base optional).
	//
	// Transcribed from xmlschema11-1.md:4831.
	"restriction": {"xs:restrictionType", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"base", "id",
	}},

	// xs:simpleExtensionType (:4979) restricts xs:extensionType and declares no
	// attribute of its own.
	//
	// Transcribed from xmlschema11-1.md:4873.
	"extension": {"xs:extensionType", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"base", "id",
	}},

	// Transcribed from xmlschema11-1.md:4887.
	"complexContent": {"xs:complexContent", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"mixed", "id",
	}},

	// Transcribed from xmlschema11-1.md:4995.
	"simpleContent": {"xs:simpleContent", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"id",
	}},

	// Transcribed from xmlschema11-1.md:4909.
	"openContent": {"xs:openContent", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"mode", "id",
	}},

	// Transcribed from xmlschema11-1.md:4934.
	"defaultOpenContent": {"xs:defaultOpenContent", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"appliesToEmpty", "mode", "id",
	}},

	// xs:group is the base of every group form, and its xs:defRef pair is what
	// xs:namedGroup requires and xs:groupRef prohibits, and the reverse; xs:occurs
	// is what xs:namedGroup prohibits and xs:groupRef keeps.
	//
	// Transcribed from xmlschema11-1.md:5155.
	"group": {"xs:group", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"name", "ref", "minOccurs", "maxOccurs", "id",
	}},

	// xs:explicitGroup sets name and ref to use="prohibited" and xs:simpleExplicitGroup
	// (:5246) goes on to prohibit the occurrence pair, so the union is xs:occurs alone.
	//
	// Transcribed from xmlschema11-1.md:5229.
	"choice": {"xs:explicitGroup", s4sStructuresAppendixA, s4sOpenAttrs, []string{"minOccurs", "maxOccurs", "id"}},
	// Transcribed from xmlschema11-1.md:5229.
	"sequence": {"xs:explicitGroup", s4sStructuresAppendixA, s4sOpenAttrs, []string{"minOccurs", "maxOccurs", "id"}},

	// xs:all restricts xs:explicitGroup and re-declares the occurrence pair over
	// the 0|1 enumerations; the inline declaration xs:namedGroup writes at :5192
	// prohibits both.
	//
	// Transcribed from xmlschema11-1.md:5286.
	"all": {"xs:all", s4sStructuresAppendixA, s4sOpenAttrs, []string{"minOccurs", "maxOccurs", "id"}},

	// Transcribed from xmlschema11-1.md:5492.
	"attributeGroup": {"xs:attributeGroup", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"name", "ref", "id",
	}},

	// The <any> ELEMENT (:5364) extends xs:wildcard with notQName and xs:occurs;
	// the <any> inside an <openContent> or a <defaultOpenContent> has type
	// xs:wildcard bare (:4918, :4942), so the union is the element's. xs:wildcard
	// (:5356) is xs:annotated plus xs:anyAttrGroup (:5336).
	//
	// Transcribed from xmlschema11-1.md:5364.
	"any": {"xs:any", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"namespace", "notNamespace", "processContents", "notQName",
		"minOccurs", "maxOccurs", "id",
	}},

	// <anyAttribute> is xs:wildcard plus notQName and NO occurrence pair — an
	// attribute wildcard is not a particle.
	//
	// Transcribed from xmlschema11-1.md:4729.
	"anyAttribute": {"xs:anyAttribute", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"namespace", "notNamespace", "processContents", "notQName", "id",
	}},

	// Transcribed from xmlschema11-1.md:4749.
	"assert": {"xs:assertion", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"test", "xpathDefaultNamespace", "id",
	}},

	// The <assertion> FACET (xmlschema11-2.md:4182) has the same xs:assertion type
	// as an <assert>, quoted at its own line because the two are separate element
	// declarations.
	//
	// Transcribed from xmlschema11-2.md:4182.
	"assertion": {"xs:assertion", s4sDatatypesAppendixA, s4sOpenAttrs, []string{
		"test", "xpathDefaultNamespace", "id",
	}},

	// Transcribed from xmlschema11-1.md:5137.
	"alternative": {"xs:altType", s4sStructuresAppendixA, s4sOpenAttrs, []string{
		"test", "type", "xpathDefaultNamespace", "id",
	}},

	// Transcribed from xmlschema11-1.md:5535.
	"include": {"xs:include", s4sStructuresAppendixA, s4sOpenAttrs, []string{"schemaLocation", "id"}},
	// Transcribed from xmlschema11-1.md:5585.
	"import": {"xs:import", s4sStructuresAppendixA, s4sOpenAttrs, []string{"namespace", "schemaLocation", "id"}},
	// Transcribed from xmlschema11-1.md:5548.
	"redefine": {"xs:redefine", s4sStructuresAppendixA, s4sOpenAttrs, []string{"schemaLocation", "id"}},
	// Transcribed from xmlschema11-1.md:5567.
	"override": {"xs:override", s4sStructuresAppendixA, s4sOpenAttrs, []string{"schemaLocation", "id"}},

	// Transcribed from xmlschema11-1.md:5599.
	"selector": {"xs:selector", s4sStructuresAppendixA, s4sOpenAttrs, []string{"xpath", "xpathDefaultNamespace", "id"}},
	// Transcribed from xmlschema11-1.md:5624.
	"field": {"xs:field", s4sStructuresAppendixA, s4sOpenAttrs, []string{"xpath", "xpathDefaultNamespace", "id"}},

	// <unique> and <key> have type xs:keybase outright (:5672, :5678); <keyref>
	// extends it with refer.
	//
	// Transcribed from xmlschema11-1.md:5648.
	"unique": {"xs:keybase", s4sStructuresAppendixA, s4sOpenAttrs, []string{"name", "ref", "id"}},
	// Transcribed from xmlschema11-1.md:5648.
	"key": {"xs:keybase", s4sStructuresAppendixA, s4sOpenAttrs, []string{"name", "ref", "id"}},
	// Transcribed from xmlschema11-1.md:5683.
	"keyref": {"xs:keyref", s4sStructuresAppendixA, s4sOpenAttrs, []string{"name", "ref", "refer", "id"}},

	// Transcribed from xmlschema11-1.md:5696.
	"notation": {"xs:notation", s4sStructuresAppendixA, s4sOpenAttrs, []string{"name", "public", "system", "id"}},

	// <annotation> extends xs:openAttrs and declares its own id (:5760), the same
	// carve-out <schema> takes.
	//
	// Transcribed from xmlschema11-1.md:5747.
	"annotation": {"xs:annotation", s4sStructuresAppendixA, s4sOpenAttrs, []string{"id"}},

	// <appinfo> and <documentation> are the TWO productions built on no named base
	// at all — a bare mixed complex type over <xs:any processContents="lax">
	// content — so neither carries an id and neither inherits xs:openAttrs' own
	// wildcard; each declares its own <xs:anyAttribute namespace="##other"> instead
	// (:5730, :5744), and is its own wildcard. <documentation> also declares
	// xml:lang (:5743).
	//
	// Transcribed from xmlschema11-1.md:5720.
	"appinfo": {"xs:appinfo", s4sStructuresAppendixA, "xs:appinfo", []string{"source"}},
	// Transcribed from xmlschema11-1.md:5733.
	"documentation": {"xs:documentation", s4sStructuresAppendixA, "xs:documentation", []string{"source", "xml:lang"}},

	// Transcribed from xmlschema11-2.md:3957.
	"list": {"xs:list", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"itemType", "id"}},
	// Transcribed from xmlschema11-2.md:3977.
	"union": {"xs:union", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"memberTypes", "id"}},

	// The facet elements. xs:facet (xmlschema11-2.md:4001) is xs:annotated plus a
	// required value and an optional fixed, and every facet below is that type or a
	// restriction of it. Only xs:noFixedFacet (:4010) sets fixed to
	// use="prohibited"; xs:numFacet (:4053), xs:intFacet (:4066) and the four
	// elements with inline restrictions narrow value's TYPE and leave fixed
	// declared, so fixed stays in their rosters.
	//
	// Transcribed from xmlschema11-2.md:4001.
	"minExclusive": {"xs:facet", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "fixed", "id"}},
	// Transcribed from xmlschema11-2.md:4001.
	"minInclusive": {"xs:facet", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "fixed", "id"}},
	// Transcribed from xmlschema11-2.md:4001.
	"maxExclusive": {"xs:facet", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "fixed", "id"}},
	// Transcribed from xmlschema11-2.md:4001.
	"maxInclusive": {"xs:facet", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "fixed", "id"}},
	// Transcribed from xmlschema11-2.md:4078.
	"totalDigits": {"xs:totalDigits", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "fixed", "id"}},
	// Transcribed from xmlschema11-2.md:4053.
	"fractionDigits": {"xs:numFacet", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "fixed", "id"}},
	// Transcribed from xmlschema11-2.md:4053.
	"length": {"xs:numFacet", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "fixed", "id"}},
	// Transcribed from xmlschema11-2.md:4053.
	"minLength": {"xs:numFacet", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "fixed", "id"}},
	// Transcribed from xmlschema11-2.md:4053.
	"maxLength": {"xs:numFacet", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "fixed", "id"}},
	// Transcribed from xmlschema11-2.md:4136.
	"whiteSpace": {"xs:whiteSpace", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "fixed", "id"}},
	// Transcribed from xmlschema11-2.md:4189.
	"explicitTimezone": {"xs:explicitTimezone", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "fixed", "id"}},

	// <enumeration> has type xs:noFixedFacet and <pattern> restricts it further
	// (xmlschema11-2.md:4162), so fixed is prohibited on both and value is the
	// whole roster.
	//
	// Transcribed from xmlschema11-2.md:4010.
	"enumeration": {"xs:noFixedFacet", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "id"}},
	// Transcribed from xmlschema11-2.md:4162.
	"pattern": {"xs:pattern", s4sDatatypesAppendixA, s4sOpenAttrs, []string{"value", "id"}},
}

// rejectUndeclaredAttrs rejects el for carrying a NO-NAMESPACE attribute that no
// Appendix A production of el's element name declares — a typo for a real
// attribute name, or an invented one. el is an element in the XSD namespace; the
// walk that reaches it (rejectS4SFaults, produce.go) is what establishes that.
//
// The rule is xs:openAttrs (:4412-:4425): its whole content is <xs:anyAttribute
// namespace="##other" processContents="lax"/>, so an element admits the attributes
// its own type declares plus attributes from OTHER namespaces, and nothing else.
// Every s4s production either reaches that type or writes the same ##other
// wildcard inline, and the roster's wildcard names which, for the diagnostic to
// print. An unprefixed name the type does not declare is admitted by neither half,
// and the document is not ·valid· with respect to the schema for schema documents:
// §2.4 clause 1 (sd-valid, :615), restated as an error condition at §5.1 (:4289,
// :4296).
//
// processContents="lax" on that wildcard governs how DEEPLY an admitted
// other-namespace attribute is then validated. It is not an admission rule and
// says nothing about a no-namespace attribute, which the wildcard's ##other never
// reaches in the first place.
//
// The fault carries NO numbered rule ID, on the footing rejectProhibitedAttrs and
// checkS4SChildOrder already derive in full and xsderr/doc.go's s4s-grammar
// section states: sd-valid is anchored but absent from Appendix B's three tables,
// and no src-* covers the grammar by construction (§2.3's gloss-src, :607).
// Charging src-element, src-attribute or any other cataloged ID here would be a
// fabricated verdict, and so would putting "sd-valid" itself in the Rule position
// (STYLE E2). The plain wrapped error is the whole class's shape.
//
// This is NOT a widening of rejectProhibitedAttrs and does not subsume it. That
// check asks whether a name the grammar admits SOMEWHERE on this element is
// forbidden on the FORM in hand — ref on a top-level <element>, use on a top-level
// <attribute> — and this one asks whether the name is admitted on the element at
// all. Every name that check prohibits is in this one's roster, so the two never
// answer the same attribute, and neither is a partial implementation of the other.
//
// A PREFIXED attribute is left alone whatever its local name, which is the
// ##other half of the wildcard doing its work: xml:lang on a <schema>, xml:base
// anywhere, a vc:* attribute conditional-inclusion pre-processing did not strip,
// an application's own annotation attribute. Element.Attr (tree.go) is the
// primitive that draws the line and this check reads the same attrs list it does
// (STYLE T4).
//
// The attributes are checked in the DOCUMENT's own order, so an element writing
// more than one undeclared attribute is always reported at the first of them
// (STYLE D2).
func rejectUndeclaredAttrs(el *Element) error {
	local := el.Name().Local()
	roster, ok := s4sAttrRosters[local]
	if !ok {
		return nil
	}
	for _, a := range el.attrs {
		if a.Name().Space() != "" {
			continue
		}
		name := a.Name().Local()
		if slices.Contains(roster.declares, name) {
			continue
		}
		return fmt.Errorf("parser: <%s> at %s carries a %s attribute, which the schema for schema documents declares nowhere on <%s>: %s, as %s gives it, declares %s, and beyond those the ##other wildcard of %s admits attributes from other namespaces alone",
			local, el.Loc(), name, local, roster.grammar, roster.section, strings.Join(roster.declares, ", "), roster.wildcard)
	}
	return nil
}
