package parser

import (
	"fmt"
	"slices"

	"github.com/kud360/goxsd8/builtin"
	"github.com/kud360/goxsd8/xsd"
)

// s4sSlot is ONE position in a schema-for-schema-documents content model: the
// XSD-namespace local names that fill it, whether a child outside the XSD
// namespace fills it too, and whether the position repeats.
//
// admits is a predicate rather than a name list because one position — the facet
// choice of xs:simpleRestrictionModel (xmlschema11-2.md:3929) — is the
// substitution group of xs:facet, whose membership this package already owns a
// bridge for and may not retype (s4sFacetElement, STYLE T4).
//
// other is that same position's second arm, "<xs:any processContents="lax"
// namespace="##other"/>" (:3935): a child in a namespace that is neither the XSD
// namespace nor ·absent· fills it. It is the ONLY element wildcard any walked
// model carries, so every other position admits XSD-namespace names alone.
type s4sSlot struct {
	admits   func(local string) bool
	other    bool
	repeated bool
}

// holds reports whether a child named {space}local fills s: an XSD-namespace
// name when admits answers for it, any other name when s carries the ##other
// arm and space is not ·absent·, which ##other excludes as it excludes the
// target namespace of the schema for schema documents.
func (s s4sSlot) holds(space, local string) bool {
	if space == xsd.XMLSchemaNS {
		return s.admits(local)
	}
	return s.other && space != ""
}

// s4sModel is one element's schema-for-schema-documents content model, as the
// ordered positions its children fill. grammar names the Appendix A type or group
// the model belongs to, since the element name alone does not identify it —
// <restriction> carries three different models — section names the spec section
// model is quoted from, and all three reach the diagnostic. The spec line each
// model is quoted from is the comment at its section field, for maintainers; the
// diagnostic never prints it.
type s4sModel struct {
	grammar string
	section string
	model   string
	slots   []s4sSlot
}

// The spec sections an s4s-grammar diagnostic names as the source of the
// production or content model it prints (xsderr/doc.go, "The s4s-grammar
// class"): each section's own number and heading title, never a `§` and never
// a line of docs/specs/md (STYLE E5). Appendix A is the section for a
// production read off the schema for schema documents itself; a model quoted
// from an XML Representation Summary names the section that summary sits in.
const (
	s4sStructuresAppendixA       = "XSD 1.1 Structures, Appendix A (Schema for Schema Documents)"
	s4sDatatypesAppendixA        = "XSD 1.1 Datatypes, Appendix A (Schema for Schema Documents)"
	s4sAttributeSection          = "XSD 1.1 Structures, section 3.2.2 (XML Representation of Attribute Declaration Schema Components)"
	s4sElementSection            = "XSD 1.1 Structures, section 3.3.2 (XML Representation of Element Declaration Schema Components)"
	s4sComplexTypeSection        = "XSD 1.1 Structures, section 3.4.2 (XML Representation of Complex Type Definition Schema Components)"
	s4sSimpleContentSection      = "XSD 1.1 Structures, section 3.4.2.2 (Mapping Rules for Complex Types with Simple Content)"
	s4sComplexContentSection     = "XSD 1.1 Structures, section 3.4.2.3 (Mapping Rules for Complex Types with Complex Content)"
	s4sAttributeGroupSection     = "XSD 1.1 Structures, section 3.6.2.1 (XML Mapping Rule for Named Attribute Groups)"
	s4sIdentityConstraintSection = "XSD 1.1 Structures, section 3.11.2 (XML Representation of Identity-constraint Definition Schema Components)"
	s4sTypeAlternativeSection    = "XSD 1.1 Structures, section 3.12.2 (XML Representation of Type Alternative Schema Components)"
	s4sSchemaSection             = "XSD 1.1 Structures, section 3.17.2 (XML Representations of Schemas)"
	s4sSimpleTypeSection         = "XSD 1.1 Datatypes, section 4.1.2 (XML Representation of Simple Type Definition Schema Components)"
)

// s4sNames returns a slot predicate admitting exactly the listed local names. The
// list is scanned linearly, never mapped: no position holds more than four names
// and a schema document's children are counted in tens (STYLE D3).
func s4sNames(names ...string) func(string) bool {
	return func(local string) bool { return slices.Contains(names, local) }
}

// s4sFacetElement reports whether local names a member of the xs:facet
// substitution group, the repeated position of xs:simpleRestrictionModel
// (xmlschema11-2.md:3929). It asks [builtin.FacetKindByName], the ONE name→kind
// bridge this package consults (facetKindOf records the same reuse), so a facet
// added to that table is ordered here without a second list to update.
//
// xs:assertion is the one name the bridge cannot answer for: §4.3.13 spells the
// facet "assertions" while the element contributing to it is <assertion>, the
// exception restrictionFacets makes at the same seam.
//
// The bridge also answers yes for "assertions" itself, which names no element at
// all, and for the precisionDecimal extension facets maxScale/minScale
// (xsd-precisionDecimal.md §4.2/§4.3), which the 2012 summary predates and this
// processor produces. All three are over-admissions, so the facet position holds
// them and checkS4SChildOrder charges nothing over them — neither an order fault
// nor the one for a name no position admits (#1047). The check under-rejects
// there, which is the direction it may err in.
func s4sFacetElement(local string) bool {
	if local == "assertion" {
		return true
	}
	_, ok := builtin.FacetKindByName(builtin.FacetName(local))
	return ok
}

// s4sAttributeTail is xs:attrDecls followed by xs:assertions
// (xmlschema11-1.md:4720, :4743) — "((attribute | attributeGroup)*,
// anyAttribute?), assert*" — the tail EVERY complex-type derivation alternant and
// the implicit-content form end with, held once so the five models cannot
// disagree about it (STYLE T4).
//
// The attribute block is ONE repeated position over two names, not two positions,
// because xs:attrDecls wraps them in an xs:choice with maxOccurs="unbounded": any
// interleaving of <attribute> and <attributeGroup> is legal, and only the block's
// contiguity and its precedence over <anyAttribute> are ordered facts.
var s4sAttributeTail = []s4sSlot{
	{admits: s4sNames("attribute", "attributeGroup"), repeated: true},
	{admits: s4sNames("anyAttribute")},
	{admits: s4sNames("assert"), repeated: true},
}

// s4sStructuralTail is s4sAttributeTail behind the two positions the three
// complex-content models put in front of it: "openContent?, (group | all | choice
// | sequence)?" — xs:openContent and xs:typeDefParticle (:4645).
//
// The two are held as SEPARATELY optional positions, following the XML
// Representation Summaries (:1649, :1718, :1723). Appendix A's
// xs:complexRestrictionType (:4850) is narrower — it wraps them in one optional
// sequence whose particle is required, so an <openContent> with no model group
// beside it fails there — and the summary's reading is taken because this check
// may only ever reject what BOTH readings reject.
var s4sStructuralTail = slices.Concat([]s4sSlot{
	{admits: s4sNames("openContent")},
	{admits: s4sNames("group", "all", "choice", "sequence")},
}, s4sAttributeTail)

// s4sAnnotationFirst is the "annotation?" every one of these models opens with,
// inherited from xs:annotated (:4426).
var s4sAnnotationFirst = []s4sSlot{{admits: s4sNames("annotation")}}

// s4sSimpleRestrictionGroup is the group xs:simpleRestrictionModel
// (xmlschema11-2.md:3929) — "simpleType?, (facet | {any with namespace:
// ##other})*" — held once for the two restrictions that carry it: a
// <simpleContent>'s (s4sSimpleRestriction, ahead of the attribute tail) and a
// <simpleType>'s (s4sSimpleTypeRestriction, alone) (STYLE T4). Its wildcard arm
// is the facet position's other flag, ONE repeated position with the facets
// because both arms sit in one xs:choice: a foreign child interleaves with the
// facets freely, and is out of order once the attribute tail has begun. These two
// models are the only ones a child outside the XSD namespace fills a position
// of; under every other model checkS4SChildOrder rejects it.
var s4sSimpleRestrictionGroup = []s4sSlot{
	{admits: s4sNames("simpleType")},
	{admits: s4sFacetElement, other: true, repeated: true},
}

// s4sIdentityConstraint admits the three members of Appendix A's
// xs:identityConstraint group (xmlschema11-1.md:5660) — <unique>, <key> and
// <keyref> — which only the element-declaration types reference. s4sElement
// orders them from this one list.
var s4sIdentityConstraint = s4sNames("unique", "key", "keyref")

// The twenty-one models checkS4SChildOrder is charged with. Eight are the element
// positions a complex type is written through — xs:complexTypeModel appearing
// twice, once for each of its disjuncts a <complexType> can be dispatched on. The
// next four are the declarations whose own children were ordered against no
// content model at all until #1076 and #1275: <element>, <attribute>,
// <simpleType> and <alternative>. The next three are an identity constraint's
// <unique>/<key>/<keyref> and the <selector> and <field> under it, ordered since
// #1786. The next two are the top-level <group> and <attributeGroup>
// definitions, ordered since #1876. The last four are a <simpleType>'s <list>
// and <restriction>, an <openContent> and a <defaultOpenContent>, ordered since
// #1951. Each model is quoted verbatim from its XML Representation Summary, save
// s4sNamedGroup's, and its slots are that quotation read left to right. The
// compositors, the ref= forms of <group> and <attributeGroup>, and <union> have
// no model here: rejectLateAnnotation holds them to their leading "annotation?"
// alone.
//
// These are TRANSCRIBED from the spec, not generated (PRINCIPLES 26). Generating
// them means flattening Appendix A itself — resolving xs:group refs and the
// xs:restriction/xs:extension chains through xs:annotated — for the whole schema
// for schema documents rather than these twenty-one, which is its own tool and its
// own grounding; the twenty-one here are pinned against their quoted model text and
// against the disjointness their fault classification rests on (the tests beside
// this file), and rejectProhibitedAttrs (produce.go) already transcribes s4s facts
// on the same footing.
var (
	// s4sComplexTypeWrapped is xs:complexTypeModel (:4757) on the two disjuncts
	// that delegate: a <complexType> carrying a <simpleContent> or a
	// <complexContent> child holds nothing else but a leading <annotation>.
	s4sComplexTypeWrapped = s4sModel{
		grammar: "xs:complexTypeModel",
		section: s4sComplexTypeSection, // xmlschema11-1.md:1649
		model:   "(annotation?, (simpleContent | complexContent | (openContent?, (group | all | choice | sequence)?, ((attribute | attributeGroup)*, anyAttribute?), assert*)))",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("simpleContent", "complexContent")},
		}),
	}

	// s4sComplexTypeImplicit is the SAME group's third disjunct, the
	// implicit-content form (§3.4.2.3.2, :1737-1741). §3.4.2.3.3's opening note
	// (:1744) is what makes it a site of its own: wherever a mapping rule says
	// "the [[children]]", this form means the <complexType>'s own, so the tail
	// ordered here is the one xs:complexRestrictionType orders under a
	// <complexContent>, inlined.
	s4sComplexTypeImplicit = s4sModel{
		grammar: "xs:complexTypeModel",
		section: s4sComplexTypeSection, // xmlschema11-1.md:1649
		model:   "(annotation?, (simpleContent | complexContent | (openContent?, (group | all | choice | sequence)?, ((attribute | attributeGroup)*, anyAttribute?), assert*)))",
		slots:   slices.Concat(s4sAnnotationFirst, s4sStructuralTail),
	}

	// s4sSimpleContentWrapper is the xs:simpleContent element's own model (:4995).
	s4sSimpleContentWrapper = s4sModel{
		grammar: "xs:simpleContent",
		section: s4sSimpleContentSection, // xmlschema11-1.md:1687
		model:   "(annotation?, (restriction | extension))",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("restriction", "extension")},
		}),
	}

	// s4sComplexContentWrapper is the xs:complexContent element's own model
	// (:4887), the same shape at a different line — quoted twice rather than
	// shared, because the two are separate grammar declarations and a future
	// divergence must show up as an edit here.
	s4sComplexContentWrapper = s4sModel{
		grammar: "xs:complexContent",
		section: s4sComplexContentSection, // xmlschema11-1.md:1713
		model:   "(annotation?, (restriction | extension))",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("restriction", "extension")},
		}),
	}

	// s4sSimpleRestriction is xs:simpleRestrictionType (:4960). Its facet position
	// is repeated, so a facet written twice is ADMITTED here and rejected by
	// repeatedFacetChild instead: src-ct clause 2 is the constraint that bounds
	// facet repetition, and this check may not usurp it (STYLE E2).
	//
	// Its quoted model is NARROWER than the facet slot below, and the quotation
	// reaches the diagnostic: :1692's summary omits <explicitTimezone> where the
	// slot admits every member of the xs:facet substitution group
	// (xmlschema11-2.md:3929, :4189), so a rejection printed here can quote a model
	// that does not list a name this position takes. The quotation stays verbatim
	// regardless — it is diffable against the spec line, and the slot, not the
	// string, is what the check consults.
	s4sSimpleRestriction = s4sModel{
		grammar: "xs:simpleRestrictionType",
		section: s4sSimpleContentSection, // xmlschema11-1.md:1692
		model:   "(annotation?, (simpleType?, (minExclusive | minInclusive | maxExclusive | maxInclusive | totalDigits | fractionDigits | length | minLength | maxLength | enumeration | whiteSpace | pattern | assertion | {any with namespace: ##other})*)?, ((attribute | attributeGroup)*, anyAttribute?), assert*)",
		slots:   slices.Concat(s4sAnnotationFirst, s4sSimpleRestrictionGroup, s4sAttributeTail),
	}

	// s4sSimpleExtension is xs:simpleExtensionType (:4979), the one alternant with
	// no structural position at all: no <openContent>, no model group, no facets.
	s4sSimpleExtension = s4sModel{
		grammar: "xs:simpleExtensionType",
		section: s4sSimpleContentSection, // xmlschema11-1.md:1697
		model:   "(annotation?, ((attribute | attributeGroup)*, anyAttribute?), assert*)",
		slots:   slices.Concat(s4sAnnotationFirst, s4sAttributeTail),
	}

	// s4sComplexRestriction is xs:complexRestrictionType (:4850). The type it
	// restricts, xs:restrictionType (:4831), offers xs:simpleRestrictionModel as
	// an arm (:4841); xs:complexRestrictionType's own choice drops that arm, so this
	// model carries neither the facet position nor its ##other wildcard.
	s4sComplexRestriction = s4sModel{
		grammar: "xs:complexRestrictionType",
		section: s4sComplexContentSection, // xmlschema11-1.md:1718
		model:   "(annotation?, openContent?, (group | all | choice | sequence)?, ((attribute | attributeGroup)*, anyAttribute?), assert*)",
		slots:   slices.Concat(s4sAnnotationFirst, s4sStructuralTail),
	}

	// s4sComplexExtension is xs:extensionType (:4873). Its summary brackets the
	// tail differently from xs:complexRestrictionType's, which changes no
	// admissible sequence: the bracketing groups positions that are already
	// consecutive.
	s4sComplexExtension = s4sModel{
		grammar: "xs:extensionType",
		section: s4sComplexContentSection, // xmlschema11-1.md:1723
		model:   "(annotation?, openContent?, ((group | all | choice | sequence)?, ((attribute | attributeGroup)*, anyAttribute?), assert*))",
		slots:   slices.Concat(s4sAnnotationFirst, s4sStructuralTail),
	}

	// s4sElement is ONE model for every form an <element> takes — top-level, local
	// inline and local ref=. Appendix A's xs:topLevelElement (:5086) and
	// xs:localElement (:5110) restrict xs:element (:5044) with a byte-identical
	// child sequence and differ only in which ATTRIBUTES each prohibits, which is
	// no part of a content model.
	//
	// "(simpleType | complexType)?" is ONE optional position, the way
	// s4sComplexTypeWrapped's "(simpleContent | complexContent)" is: an <element>
	// carrying both type children REPEATS that position rather than filling two
	// consecutive optionals. rejectBothInlineTypes (produce_complex.go) is charged
	// ahead of this model on that shape all the same, and #444 owns the pairing.
	//
	// "alternative*" and "(unique | key | keyref)*" are SEPARATE repeated positions
	// in that order, not one merged tail: an <alternative> written after a
	// <unique>/<key>/<keyref> is out of order though both positions repeat.
	s4sElement = s4sModel{
		grammar: "xs:element",
		section: s4sElementSection, // xmlschema11-1.md:1120
		model:   "(annotation?, ((simpleType | complexType)?, alternative*, (unique | key | keyref)*))",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("simpleType", "complexType")},
			{admits: s4sNames("alternative"), repeated: true},
			{admits: s4sIdentityConstraint, repeated: true},
		}),
	}

	// s4sAttribute is ONE model for every form an <attribute> takes. Appendix A
	// declares no local-attribute type at all: the local form's own type is
	// xs:attribute (:4677), and xs:topLevelAttribute (:4703) restates the identical
	// sequence.
	//
	// Its "simpleType?" is genuinely non-repeated, so a second <simpleType> child is
	// a maxOccurs fault this walk charges rather than a second inline base for
	// declaredType (produce_complex.go) to silently drop.
	s4sAttribute = s4sModel{
		grammar: "xs:attribute",
		section: s4sAttributeSection, // xmlschema11-1.md:828
		model:   "(annotation?, simpleType?)",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("simpleType")},
		}),
	}

	// s4sSimpleType is ONE model for a top-level and a local <simpleType> alike:
	// xs:topLevelSimpleType (xmlschema11-2.md:3876) and xs:localSimpleType (:3894)
	// carry the identical sequence, both reaching the three alternatives through
	// the group xs:simpleDerivation (:3826).
	//
	// Its one alternative position does not repeat, so a <simpleType> writing two of
	// <restriction>, <list> and <union> is charged here. simpleTypeBody (produce.go)
	// still answers that shape for the census walk, on this same footing, and the
	// note there records why its rejection no longer reaches a schema document.
	s4sSimpleType = s4sModel{
		grammar: "xs:simpleType",
		section: s4sSimpleTypeSection, // xmlschema11-2.md:2743
		model:   "(annotation?, (restriction | list | union))",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("restriction", "list", "union")},
		}),
	}

	// s4sAlternative is ONE model for every <alternative>, wherever it is written.
	// Appendix A declares xs:altType once (:5137), and all three references to the
	// element — from xs:element (:5060), xs:topLevelElement (:5095) and
	// xs:localElement (:5119) — name that one type with no restriction between
	// them. There is no local form to distinguish, so this model needs neither the
	// attribute argument s4sElement makes nor s4sSimpleType's two-declaration one.
	//
	// "(simpleType | complexType)?" is ONE optional position, as it is on
	// s4sElement: an <alternative> carrying both type children REPEATS that
	// position rather than filling two consecutive optionals. src-ta (§3.12.3)
	// reaches the same document by a different route — it counts a type attribute
	// and the two children — and checkSrcTA is charged BEHIND this walk, the run
	// order recorded below.
	s4sAlternative = s4sModel{
		grammar: "xs:altType",
		section: s4sTypeAlternativeSection, // xmlschema11-1.md:3210
		model:   "(annotation?, (simpleType | complexType)?)",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("simpleType", "complexType")},
		}),
	}

	// s4sKeybase is ONE model for <unique>, <key> and <keyref>, in both the name=
	// and the ref= form: Appendix A types <unique> and <key> xs:keybase outright
	// (:5672, :5678) and <keyref> extends it with a refer attribute and no element
	// position (:5683), and the three summaries (:2991, :2997, :3004) quote the
	// identical content.
	//
	// "(selector, field+)?" is ONE optional group whose two halves are not
	// separately optional, and s4sSlot has no required/minOccurs notion to say so:
	// the walk orders the children that are present and sees neither half missing.
	// A <field> with no <selector> is src-identity-constraint clause 2's on the name=
	// form (constructIdentityConstraint), a <selector> with no <field> is
	// c-props-correct clause 1's (xsd.NewIdentityConstraint), and either half on
	// the ref= form is clause 4's (checkIdentityConstraintRefBare).
	s4sKeybase = s4sModel{
		grammar: "xs:keybase",
		section: s4sIdentityConstraintSection, // xmlschema11-1.md:2991
		model:   "(annotation?, (selector, field+)?)",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("selector")},
			{admits: s4sNames("field"), repeated: true},
		}),
	}

	// s4sSelector is the <selector> element's own model (:5599): xs:annotated
	// extended with the xpath and xpathDefaultNamespace ATTRIBUTES and no element
	// position, leaving the "annotation?" it inherits.
	s4sSelector = s4sModel{
		grammar: "xs:selector",
		section: s4sIdentityConstraintSection, // xmlschema11-1.md:3010
		model:   "(annotation?)",
		slots:   s4sAnnotationFirst,
	}

	// s4sField is the <field> element's own model (:5624), the same shape as
	// s4sSelector's at a different line — quoted twice rather than shared, on
	// s4sComplexContentWrapper's reasoning.
	s4sField = s4sModel{
		grammar: "xs:field",
		section: s4sIdentityConstraintSection, // xmlschema11-1.md:3016
		model:   "(annotation?)",
		slots:   s4sAnnotationFirst,
	}

	// s4sNamedGroup is xs:namedGroup (:5187), the model of a top-level <group>
	// DEFINITION. Its model is read off Appendix A rather than quoted from the
	// summary (:2274): the summary's "(all | choice | sequence)?" covers the ref=
	// form too, while xs:namedGroup's inner choice is minOccurs="1". The slot
	// carries no required notion either way, so an absent body is
	// rejectNamedGroupBody's to charge.
	s4sNamedGroup = s4sModel{
		grammar: "xs:namedGroup",
		section: s4sStructuresAppendixA, // xmlschema11-1.md:5187
		model:   "(annotation?, (all | choice | sequence))",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("all", "choice", "sequence")},
		}),
	}

	// s4sNamedAttributeGroup is xs:namedAttributeGroup (:5502), the model of a
	// top-level <attributeGroup> definition: "annotation?" followed by xs:attrDecls
	// (:4720), with no xs:assertions position. Its attribute block is one repeated
	// position for s4sAttributeTail's reason.
	s4sNamedAttributeGroup = s4sModel{
		grammar: "xs:namedAttributeGroup",
		section: s4sAttributeGroupSection, // xmlschema11-1.md:2183
		model:   "(annotation?, ((attribute | attributeGroup)*, anyAttribute?))",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("attribute", "attributeGroup"), repeated: true},
			{admits: s4sNames("anyAttribute")},
		}),
	}

	// s4sList is the <list> element's own model (xmlschema11-2.md:3957):
	// xs:annotated extended with a "simpleType?" position. Which of itemType= and
	// that child is present is src-simple-type clause 3's (listItem), which the
	// model leaves alone: it admits both, and neither.
	s4sList = s4sModel{
		grammar: "xs:list",
		section: s4sSimpleTypeSection, // xmlschema11-2.md:2753
		model:   "(annotation?, simpleType?)",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("simpleType")},
		}),
	}

	// s4sSimpleTypeRestriction is the model of a <simpleType>'s <restriction>, the
	// Datatypes element xs:restriction (xmlschema11-2.md:3940): xs:annotated
	// extended with s4sSimpleRestrictionGroup and no attribute tail. Which of base=
	// and the inline <simpleType> is present is src-simple-type clause 2's
	// (resolveBase), which the model leaves alone as s4sList leaves clause 3.
	s4sSimpleTypeRestriction = s4sModel{
		grammar: "xs:restriction",
		section: s4sSimpleTypeSection, // xmlschema11-2.md:2748
		model:   "(annotation?, (simpleType?, (minExclusive | minInclusive | maxExclusive | maxInclusive | totalDigits | fractionDigits | length | minLength | maxLength | enumeration | whiteSpace | pattern | assertion | explicitTimezone | {any with namespace: ##other})*))",
		slots:   slices.Concat(s4sAnnotationFirst, s4sSimpleRestrictionGroup),
	}

	// s4sOpenContent is the <openContent> element's own model (:4909). Whether its
	// "any?" must or must not be filled turns on mode=, which is src-ct clauses 3
	// and 4 (checkOpenContentAny) and no part of the model.
	s4sOpenContent = s4sModel{
		grammar: "xs:openContent",
		section: s4sComplexContentSection, // xmlschema11-1.md:1728
		model:   "(annotation?, any?)",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("any")},
		}),
	}

	// s4sDefaultOpenContent is the <defaultOpenContent> element's own model
	// (:4934). Its <any> is required, which s4sSlot cannot say, so an absent one is
	// checkDefaultOpenContent's to charge; this model orders the children present.
	s4sDefaultOpenContent = s4sModel{
		grammar: "xs:defaultOpenContent",
		section: s4sSchemaSection, // xmlschema11-1.md:3787
		model:   "(annotation?, any)",
		slots: slices.Concat(s4sAnnotationFirst, []s4sSlot{
			{admits: s4sNames("any")},
		}),
	}
)

// s4sVowelArticles is the indefinite article each vowel-letter name the models
// above position takes before it in checkS4SChildOrder's order fault, chosen by
// the SOUND the name opens with (#1098). A letter test is wrong for this
// vocabulary: <union> and <unique> open with a vowel letter and the /juː/ sound,
// and take "a". Every name missing here takes "a", which is right for every
// consonant-letter name the models position, and TestS4SVowelNamesHaveArticles
// fails on a vowel-letter name a model admits that this table does not decide.
var s4sVowelArticles = []struct{ local, article string }{
	{"all", "an"},
	{"alternative", "an"},
	{"annotation", "an"},
	{"any", "an"},
	{"anyAttribute", "an"},
	{"assert", "an"},
	{"assertion", "an"},
	{"assertions", "an"},
	{"attribute", "an"},
	{"attributeGroup", "an"},
	{"enumeration", "an"},
	{"explicitTimezone", "an"},
	{"extension", "an"},
	{"openContent", "an"},
	{"union", "a"},
	{"unique", "a"},
}

// s4sArticle returns the indefinite article local takes, from s4sVowelArticles.
func s4sArticle(local string) string {
	for _, e := range s4sVowelArticles {
		if e.local == local {
			return e.article
		}
	}
	return "a"
}

// checkS4SChildOrder rejects a child of owner that m's content model does not
// admit where it is written: a child before a position it must follow, a second
// child in a position that does not repeat, or a child no position of m admits at
// all. It charges §5.1's FIRST bullet (:4296) — "not fully valid with respect to a
// schema corresponding to the Schema for Schema Documents" — which carries NO
// numbered rule ID: §2.3's gloss-src defines a Schema Representation Constraint as
// a condition "beyond those which are expressed in" the schema for schema
// documents, §2.4 states sd-valid and sd-supervalid as two separate conformance
// clauses, and src-ct's own preamble (§3.4.3, :1946) opens "In addition to the
// conditions imposed … by the schema for schema documents" over five clauses none
// of which concerns child order or cardinality. Charging src-ct — or any other
// src-*/cvc-*/cos-* — here would be a fabricated verdict (STYLE E2). The plain
// wrapped error is the footing rejectProhibitedAttrs (produce.go) already stands
// on for the same fault class.
//
// The match is a genuine left-to-right walk of the model's positions, not a fixed
// linear order over element names (PRINCIPLES 14). That is the whole difference on
// the two faults that look alike: <attribute> and <attributeGroup> share ONE
// repeated position, so any interleaving of them is legal, while <anyAttribute>
// holds the position after it, so an <attribute> written once <anyAttribute> has
// matched cannot re-enter the block behind it.
//
// A child whose name NO position of m admits is charged that same first bullet,
// under a verdict of its own: a <complexContent> under a <simpleContent>, an
// <attribute> beside a <complexContent> in s4sComplexTypeWrapped where
// xs:complexTypeModel's OTHER disjunct would admit it, is not fully valid against
// Appendix A under ANY branch of that choice, since the branches are the arms of
// one xs:choice (:4757) and only the one this document wrote is in play. The spec
// sub-classifies the fault no further than "not fully valid", so the separation
// from the order verdict is this check's own and reaches the message alone
// (#1047).
//
// A child outside the XSD namespace is walked like any other (#1982). Only
// xs:simpleRestrictionModel's "{any with namespace: ##other}" arm admits one —
// the facet position of s4sSimpleRestriction and s4sSimpleTypeRestriction, whose
// other flag holds it — and a child in no namespace is not admitted even there.
// Under every other model it fills no position, the same §5.1 first-bullet
// fault, naming the child by its expanded name.
//
// WHERE this walk runs relative to a src-* clause charged over the same element
// is this repo's decision and not the spec's, and every producer charging both
// takes it from HERE (#1136). The spec is silent on the order: src-element's
// preamble (§3.3.3, xmlschema11-1.md:1321) and §5.1's two bullets (:4295-:4297)
// are unordered conjunctions — "all of the following", "two additional
// conditions hold" — and §5.1 closes by imposing "no restrictions on processors
// in the presence of errors, beyond the requirement that … a conforming
// processor must report the fact" (:4298). "In addition to" scopes a Schema
// Representation Constraint BEYOND the schema for schema documents (§2.3
// gloss-src, :607); it does not sequence the two checks, and neither does the
// scope-containment reading of it.
//
// The order is this walk FIRST: a document whose children the content model does
// not admit is answered by the grammar fault, and no src-* verdict is reached
// over a shape the grammar already rejects. That rule IS the membership, and it
// takes no roster. Inside a production — the body that walks one of the
// twenty-one models above, and everything that body calls — EVERY src-* clause
// this parser charges over the walked element or over anything beneath it is
// behind that walk, save the two exceptions below, and a NEW charge takes the
// same order (#1246). The families satisfying it today are examples of the rule
// and never its extent: src-element, src-ct, src-attribute, src-ta,
// src-simple-type, src-identity-constraint, src-resolve and src-wildcard among
// others. A landing that adds a charge applies the rule to the site in hand; it
// does not come back to lengthen that list.
//
// The two exceptions are WALKS added behind charges that predate them, and there
// are no others: s4sSimpleTypeRestriction's walk runs behind src-simple-type
// clause 1 (rejectDuplicateRestrictionChildren), and s4sOpenContent's behind
// src-ct clauses 3 and 4 (checkOpenContentAny). #1951's grounding ruled that
// each clause keeps its verdict on a shape both reach — a <restriction>'s second
// <simpleType>, an <openContent> whose missing or forbidden <any> sits beside a
// child its model does not admit. src-simple-type clause 2 (resolveBase) stands
// behind the <restriction>'s walk as the rule says.
//
// Charges from OUTSIDE a production are not in the class, since no walk has run
// for them to stand behind — and some of them do land on an element a walk
// visits later. src-cip is charged by conditionalInclude (conditional.go), which
// Produce runs before any producer exists, and src-include, src-import,
// src-import-noselfimport, src-override and src-redefine clause 1 during
// assembly (parse.go, override.go) — src-override over a <simpleType>,
// <complexType>, <element> or <attribute> child of the <override> that a
// producer walks afterwards. src-expredef and src-redefine clauses 5, 6 and 7
// are charged by produceRedefinition (redefine.go), clause 5 over the redefining
// <simpleType>/<complexType> itself and over its derivation child, with the
// src-resolve that clause's self-derivation lookup can raise beside it. All of
// that decides whether the declaration is built at all, so it stands ahead of
// the build this walk heads rather than inside it.
//
// WHICH walk stands in front of a clause need not be the one in the producer
// body charging it. src-ct clause 1 constrains the <complexType>'s mixed
// attribute but is charged from produceSimpleContent, so the walk ahead of it
// is produceComplexType's over that <complexType>, and the two
// <simpleContent>-side walks run AFTER it rather than before. Clauses 3 and 4
// constrain an <openContent>'s children and stand behind the walk over the
// element holding it — the <complexType> or the derivation alternant.
//
// rejectBothInlineTypes (produce_complex.go) runs ahead of the walk on both
// element paths and is no exception to that order: it charges no rule at all,
// and it names BOTH type children of a shape this walk reports as a repeat of
// the single type position of s4sElement. #444 owns whether that pairing stays.
func checkS4SChildOrder(owner *Element, m s4sModel) error {
	// last is the position the previous matched child filled, and the search start
	// is derived from it rather than tracked beside it (STYLE D3): a repeated
	// position stays open, any other closes behind the child that filled it.
	last := -1
	for _, child := range owner.Children() {
		el, ok := child.(*Element)
		if !ok {
			continue
		}
		from := last + 1
		if last >= 0 && m.slots[last].repeated {
			from = last
		}
		space, local := el.Name().Space(), el.Name().Local()
		if at := s4sSlotAt(m.slots, from, space, local); at >= 0 {
			last = at
			continue
		}
		// The name does not match from here on, so it is one of three faults. No
		// position of m admits it at all — the disjunct fault below — or it fills the
		// position it already filled, a maxOccurs fault, or one now behind the walk,
		// an order fault. No name appears in two positions of any model above, so
		// the first position admitting it is the only one.
		filled := s4sSlotAt(m.slots, 0, space, local)
		if filled < 0 && space != xsd.XMLSchemaNS {
			return fmt.Errorf("parser: <%s> at %s fills no position of the content model the schema for schema documents gives the <%s> at %s: %s's content model, as %s gives it, is %s, which admits no element %s in any position",
				s4sChildName(el), el.Loc(), owner.Name().Local(), owner.Loc(), m.grammar, m.section, m.model, s4sNamespacePhrase(space))
		}
		if filled < 0 {
			return fmt.Errorf("parser: <%s> at %s fills no position of the content model the schema for schema documents gives the <%s> at %s: %s's content model, as %s gives it, is %s, which admits no <%s> in any position",
				local, el.Loc(), owner.Name().Local(), owner.Loc(), m.grammar, m.section, m.model, local)
		}
		name := s4sChildName(el)
		if filled == last {
			return fmt.Errorf("parser: <%s> at %s repeats a position the schema for schema documents admits at most once among the children of the <%s> at %s: %s's content model, as %s gives it, is %s",
				name, el.Loc(), owner.Name().Local(), owner.Loc(), m.grammar, m.section, m.model)
		}
		return fmt.Errorf("parser: <%s> at %s is out of the child order the schema for schema documents requires of the <%s> at %s: %s's content model, as %s gives it, is %s, and %s <%s> may not follow the children written before it here",
			name, el.Loc(), owner.Name().Local(), owner.Loc(), m.grammar, m.section, m.model, s4sArticle(name), name)
	}
	return nil
}

// s4sChildName is how this file's diagnostics name the child element el: by its
// local name in the XSD namespace, the vocabulary every quoted model spells, and
// otherwise by its expanded name as xsd.QName.Display spells it, so a child outside the
// XSD namespace is never printed as the XSD element of the same local name. An
// ·absent· namespace still prints bare, which is why checkS4SChildOrder's
// fills-no-position fault states the namespace in words beside it.
func s4sChildName(el *Element) string {
	if el.Name().Space() == xsd.XMLSchemaNS {
		return el.Name().Local()
	}
	return xsd.QName{Space: el.Name().Space(), Local: el.Name().Local()}.Display()
}

// s4sNamespacePhrase names the namespace space for a diagnostic sentence:
// "in namespace "<uri>"", or "in no namespace" when space is ·absent·.
func s4sNamespacePhrase(space string) string {
	if space == "" {
		return "in no namespace"
	}
	return fmt.Sprintf("in namespace %q", space)
}

// s4sAnnotationLedOwner admits the seven owners rejectLateAnnotation holds to
// "annotation?" as their FIRST particle, the one fact about their order that
// check enforces (rejectLateAnnotation's doc names the forms a full s4sModel
// orders as well): <all> (xs:allModel, xmlschema11-1.md:5259), <choice> and
// <sequence> (xs:explicitGroup, :5229, and xs:simpleExplicitGroup under a named
// <group>), <group> (xs:namedGroup, :5187; xs:groupRef), <attributeGroup>
// (xs:namedAttributeGroup, :5502; xs:attributeGroupRef), and <list> and <union>
// (xmlschema11-2.md:3957, :3977, each extending xs:annotated). Every form of each
// opens with "annotation?" and admits <annotation> nowhere else.
var s4sAnnotationLedOwner = s4sNames("all", "choice", "sequence", "group", "attributeGroup", "list", "union")

// rejectLateAnnotation rejects an <annotation> child of el written after another
// element child of el, when el is one of the owners s4sAnnotationLedOwner
// admits. It charges §5.1's FIRST bullet (xmlschema11-1.md:4296) and NO rule ID,
// on the footing checkS4SChildOrder's doc derives (STYLE E2).
//
// It holds these owners to that ONE position rather than to full s4sModels, which
// would also start charging every other order, cardinality and admission fault in
// them, each a verdict of its own. The top-level <group> and <attributeGroup>
// DEFINITIONS are walked against s4sNamedGroup and s4sNamedAttributeGroup as
// well (#1876), and a <list> against s4sList (#1951), in the producer bodies
// that build them; this check still runs first there, so a late <annotation> is
// charged here with this message whichever form it sits in, and <list> stays in
// s4sAnnotationLedOwner for that reason. A child outside the XSD namespace counts
// as a child written before a later <annotation> (#1982): none of these owners'
// models has an element wildcard, so "annotation?" opens before it as before any
// other child. A second <annotation> after a first is rejectRepeatedAnnotations'
// fault, which rejectS4SFaults charges first.
func rejectLateAnnotation(el *Element) error {
	if el.Name().Space() != xsd.XMLSchemaNS || !s4sAnnotationLedOwner(el.Name().Local()) {
		return nil
	}
	var first *Element
	for _, child := range el.Children() {
		c, ok := child.(*Element)
		if !ok {
			continue
		}
		if first == nil {
			first = c
			continue
		}
		if !isXSD(c, "annotation") {
			continue
		}
		return fmt.Errorf("parser: <annotation> at %s follows the <%s> at %s among the children of the <%s> at %s: xs:annotated's content model, as %s gives it, is (annotation?), which every content model the schema for schema documents gives <%s> opens with and admits an <annotation> nowhere after",
			c.Loc(), s4sChildName(first), first.Loc(), el.Name().Local(), el.Loc(), s4sStructuresAppendixA, el.Name().Local())
	}
	return nil
}

// s4sSlotAt returns the index of the first position at or after from that holds
// a child named {space}local, or -1 when none does.
func s4sSlotAt(slots []s4sSlot, from int, space, local string) int {
	for i := from; i < len(slots); i++ {
		if slots[i].holds(space, local) {
			return i
		}
	}
	return -1
}
