package fastdecline

import (
	"strconv"

	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
)

// A Condition is one decline site of codegen's fast admission, as the package
// doc states; the zero Condition means admitted.
type Condition uint8

// The Conditions, one per decline site of codegen's fast admission, grouped by
// the function holding the site, in the order those functions appear in
// codegen's fast.go, and within one in source order. Each one's label, in
// labels, names its site.
const (
	LengthKind Condition = iota + 1
	LengthValues
	LengthUnparsed
	LengthNegative
	UniqueSubstitutionSum
	UniqueNestedChoiceType
	UniqueNestedFlattenedType
	UniqueNestedDeep
	UniqueNestedTypeSlot
	UniqueTypeTable
	UniqueNestedSlot
	UniqueChoice
	UniqueFlattened
	UniqueWildcard
	ScaleValues
	ScaleUnparsed
	DigitsValues
	DigitsUnparsed
	DigitsNegative
	AskBound
	RootListItemID
	RootListItemIDREF
	UnionMemberID
	UnionMemberIDREF
	UnionMemberENTITY
	RootID
	RootIDREF
	RootValueID
	RootValueIDREF
	AbstractDeclaration
	AbstractType
	TypeTableNillable
	TypeTableUnevaluated
	TypeTableCast
	TypeTableNumber
	TypeTablePresence
	TypeTableNegation
	TypeTableForm
	TypeTableNoType
	KeyrefElsewhere
	UniqueRawContent
	UniqueSelectorUncompiled
	UniqueFieldUncompiled
	UniqueKeyNillable
	UniqueKeyHeldShort
	UniqueMemberTypes
	KeyrefMemberTypes
	UniqueMemberGoType
	UniqueMemberSpecial
	UniqueFieldComplex
	UniqueFieldXSI
	UniqueFieldWildcard
	ConstraintScoped
	ConstraintFixedList
	ConstraintFixedAnyType
	ConstraintFixedMixed
	AtomicUnion
	AtomicUnmappedChain
	AtomicNoEmitter
	AtomicNotAtomic
	ListUnionItemID
	ListUnionItemIDREF
	ListUnionItemENTITY
	ListWhiteSpace
	ListUnionEnumeration
	ListStampEnumeration
	ListFacet
	UnionNoMember
	UnionMemberFacets
	UnionListMember
	UnionScopedMember
	UnionFacet
	UnionEnumEmpty
	UnionEnumVariant
	UnionValueUndecided
	UnionValueInvalid
	UnionValueNoMapping
	UnionValueNoCanonical
	UnionValueUnparsed
	UnionValueCanonicalRefused
	UnionValueForm
	FixedUndecided
	FixedInvalid
	FixedNoMapping
	FixedUnparsed
	EnumNoMapping
	EnumNoCanonical
	EnumItemUndecided
	EnumItemInvalid
	EnumItemUnparsed
	EnumCanonicalRefused
	NameListItemInvalid
	MemberFormNotBoolean
	MemberFormNotDecimal
	MemberFormNotInteger
	MemberFormUncovered
	MemberFormOutOfRange
	PatternUntranslated
	PatternUncompiled
	MemberComplex
	UnionContentID
	UnionContentIDREF
	UnionContentENTITY
	WildcardNotSole
	WildcardMixed
	WildcardOpenContent
	WildcardAttributeUses
	WildcardAttributeWildcard
	WildcardNoMatch
	WildcardNoMatcher
	MatchIDREF
	MatchENTITY
	MatchScoped
	HeldSequenceChoice
	TypeTableSharedBranch
	AlternativeNoMatch
	OpenContentNoMatch
	LeafChildID
	LeafChildIDREF
	UnionChildID
	UnionChildIDREF
	UnionChildENTITY
	ContentNoMatcher
	SequenceUnsplicedOpenContent
	SequenceFlattenedGroup
	SequenceNestedEmpty
	SequenceNestedFlattened
	SequenceHeldInHeld
	SequenceRepeatedInBranch
	ChoiceNotChoice
	ChoiceOpenContent
	ChoiceEmpty
	ChoiceFlattenedGroup
	ParticleIdentityConstraints
	SumMemberNillable
	ChoiceSharedBranch
	FlattenedSharedBranch
	TypeAssertionUnevaluated
	TypeAssertionCurrentDate
	TypeAssertionSubtree
	TypeAssertionValue
	TypeAssertionForm
	UseXSI
	UseConstraintScoped
	UseFixedList
	UseFixedTwice
	UnionUseID
	UnionUseIDREF
	UnionUseENTITY
	TermSequenceWildcard
	EmitUnscoped
	EmitWithheld
	EmitRefused
	EmitNotFunction
	EmitForeignImport
	PrecisionDecimalNoMapping
	PrecisionDecimalWhiteSpace
	PrecisionDecimalFacet
	PatternsAloneWhiteSpace
	PatternsAloneFacet
	QNameWhiteSpace
	QNameFacet
	QNameNOTATION
	TemporalNoMapping
	TemporalWhiteSpace
	StampTimezone
	StampTimezoneAfterStage
	TemporalTimezone
	TemporalFacet
	StampNoTimezone
	DayNoMapping
	DayUnparsed
	AssertionUnevaluated
	AssertionContextItem
	AssertionCurrentDate
	AssertionCastable
	AssertionCast
	AssertionForm
	ParsedUnparsed
	ParsedNoCanonical
	ParsedCanonicalRefused
	BinaryNoMapping
	BinaryWhiteSpace
	BinaryFacet
	BoundedNoMapping
	BoundedWhiteSpace
	BoundedFacet
	StringNoPrimitive
	StringPrimitive
	StringWhiteSpace
	StringFacet
	StringNoWhiteSpace
	IntegerNoPattern
	IntegerWhiteSpace
	IntegerFractionDigits
	IntegerFacet
	IntegerPatternAbsent
	IntegerNoMinInclusive
	IntegerNoMaxInclusive
	IntegerPatternValues
	IntegerPatternUncompiled
	DecimalWhiteSpace
	DecimalFacet
	NotCanonicalInteger
	NotCanonicalDecimal
	BoundNoValue
	BoundNoCanonical
	BoundCanonicalRefused
	MembersNoDeclaring
	MembersNoMapping
	MembersNoWhiteSpace
	MembersUnparsed
	MembersNoCanonical
	MembersCanonicalRefused
	MembersNameInvalid
	NameUnresolved
	TargetNoStruct
	TargetNoStampStruct
	TargetNoQNameStruct
	TargetNoScalar
	TargetUncovered
	// conditionEnd is one past the last Condition, so that labels' length
	// is checked against it.
	conditionEnd
)

// labels holds, indexed by Condition, each one's label, which String returns:
// the function holding its site, then what it tests there. Index 0, the zero
// Condition, holds none.
var labels = [...]string{
	LengthKind:                   "lengthLimitOf: a facet other than length, minLength or maxLength",
	LengthValues:                 "lengthLimitOf: a {value} other than one lexical",
	LengthUnparsed:               "lengthLimitOf: a {value} that does not parse as an int",
	LengthNegative:               "lengthLimitOf: a negative {value}",
	UniqueSubstitutionSum:        "site: an <element ref> to a substitution sum",
	UniqueNestedChoiceType:       "site: a nested type's choice content",
	UniqueNestedFlattenedType:    "site: a nested type's flattened content",
	UniqueNestedDeep:             "site: a nested type below the second nested level",
	UniqueNestedTypeSlot:         "site: a nested type's nested choice or held nested sequence",
	UniqueTypeTable:              "site: an element of a declaration with a {type table}",
	UniqueNestedSlot:             "site: a content sequence's nested choice or held nested sequence",
	UniqueChoice:                 "site: a choice's content",
	UniqueFlattened:              "site: a flattened content",
	UniqueWildcard:               "wildcardSite: a child a wildcard admits",
	ScaleValues:                  "scaleLimitOf: a {value} not of one member",
	ScaleUnparsed:                "scaleLimitOf: a {value} that is no decimal integer",
	DigitsValues:                 "digitsOf: a {value} other than one lexical",
	DigitsUnparsed:               "digitsOf: a {value} that does not parse as an int32",
	DigitsNegative:               "digitsOf: a negative {value}",
	AskBound:                     "admitted: the bound on asking again is met",
	RootListItemID:               "fastFunction: a list root whose item has role xs:ID",
	RootListItemIDREF:            "fastFunction: a list root whose item has role xs:IDREF",
	UnionMemberID:                "fastFunction: a union root of a basic member of role xs:ID",
	UnionMemberIDREF:             "fastFunction: a union root of a basic member of role xs:IDREF",
	UnionMemberENTITY:            "fastFunction: a union root of a basic member of role xs:ENTITY",
	RootID:                       "fastFunction: an atomic root of role xs:ID",
	RootIDREF:                    "fastFunction: an atomic root of role xs:IDREF",
	RootValueID:                  "fastFunction: simple content of role xs:ID",
	RootValueIDREF:               "fastFunction: simple content of role xs:IDREF",
	AbstractDeclaration:          "admissible: {abstract} true",
	AbstractType:                 "admissible: a complex type with {abstract} true",
	TypeTableNillable:            "selectionOf: a nillable declaration of other than one governing type or of a slot holding xs:error",
	TypeTableUnevaluated:         "selectionOf: a {test} xpath.CompileCTATest declines",
	TypeTableCast:                "selectionOf: a {test} holding a cast or a constructor function call",
	TypeTableNumber:              "selectionOf: a {test} holding a numeric literal",
	TypeTablePresence:            "selectionOf: a {test} testing an attribute's presence",
	TypeTableNegation:            "selectionOf: a {test} holding fn:not or !=",
	TypeTableForm:                "selectionOf: a {test} in no form xpath reads as a condition",
	TypeTableNoType:              "selectionOf: a {type table} each slot of which holds xs:error or a complex type with {abstract} true",
	KeyrefElsewhere:              "uniqueStageOf: a keyref whose {referenced key} is not among its declaration's {identity-constraint definitions}",
	UniqueRawContent:             "uniqueStageOf: content holding an element of xs:anyType itself",
	UniqueSelectorUncompiled:     "uniqueStageOf: a {selector} icpath does not compile",
	UniqueFieldUncompiled:        "uniqueStageOf: a {fields} member icpath does not compile",
	UniqueKeyNillable:            "uniqueStageOf: a key's {fields} member selecting an element with {nillable} true",
	UniqueKeyHeldShort:           "uniqueStageOf: an element a key's {selector} selects in every document, at which a {fields} member selects no node",
	UniqueMemberTypes:            "uniqueStageOf: a {fields} member selecting nodes not all of one leaf type",
	KeyrefMemberTypes:            "uniqueStageOf: a keyref {fields} member selecting a node whose leaf type is not its {referenced key}'s member's",
	UniqueMemberGoType:           "uniqueStageOf: a member of a Go type other than string, bool or a sized integer",
	UniqueMemberSpecial:          "uniqueStageOf: a member of a special type, xs:anySimpleType or xs:anyAtomicType",
	UniqueFieldComplex:           "fieldNode: a field that can select a node of a type neither simple nor of simple content",
	UniqueFieldXSI:               "fieldNode: a field that can select an attribute in the XML Schema Instance namespace",
	UniqueFieldWildcard:          "fieldNode: a field that can select an attribute of an element with an {attribute wildcard}",
	ConstraintScoped:             "whenEmptyOf: a {value constraint} over xs:QName or xs:NOTATION, or a list of either",
	ConstraintFixedList:          "listWhenEmpty: a fixed {value constraint} over a list",
	ConstraintFixedAnyType:       "anyTypeConstraint: a fixed {value constraint} over xs:anyType itself",
	ConstraintFixedMixed:         "mixedConstraint: a fixed {value constraint} over mixed content",
	AtomicUnion:                  "atomicLeaf: a simple type of {variety} union",
	AtomicUnmappedChain:          "atomicLeaf: an atomic chain value.GoverningMapping maps no type of",
	AtomicNoEmitter:              "atomicLeaf: a governing mapping with no Emitter",
	AtomicNotAtomic:              "atomicLeaf: goshape.AtomicType gives no atomic",
	ListUnionItemID:              "listLeafOf: an {item type definition} of {variety} union with a basic member of role xs:ID",
	ListUnionItemIDREF:           "listLeafOf: an {item type definition} of {variety} union with a basic member of role xs:IDREF",
	ListUnionItemENTITY:          "listLeafOf: an {item type definition} of {variety} union with a basic member of role xs:ENTITY",
	ListWhiteSpace:               "listLeafOf: a whiteSpace facet other than collapse",
	ListUnionEnumeration:         "listLeafOf: an enumeration facet over an {item type definition} of {variety} union",
	ListStampEnumeration:         "listLeafOf: an enumeration facet over stamp stages",
	ListFacet:                    "listLeafOf: a facet of another kind",
	UnionNoMember:                "unionLeafOf: a union of no basic member",
	UnionMemberFacets:            "unionLeafOf: a member union with a facet of its own",
	UnionListMember:              "unionLeafOf: a basic member of {variety} list",
	UnionScopedMember:            "unionLeafOf: a basic member over xs:QName or xs:NOTATION",
	UnionFacet:                   "unionLeafOf: a facet other than pattern and enumeration",
	UnionEnumEmpty:               "unionEnumerationOf: an enumeration facet of no member",
	UnionEnumVariant:             "unionEnumerationOf: a variant whose chain has no enumeration stage",
	UnionValueUndecided:          "foldUnionValue: an enumeration member or a fixed {value constraint} whose validity against a basic member is undecided",
	UnionValueInvalid:            "foldUnionValue: an enumeration member or a fixed {value constraint} no basic member accepts",
	UnionValueNoMapping:          "foldUnionValue: an enumeration member or a fixed {value constraint} whose primitive has no mapping",
	UnionValueNoCanonical:        "foldUnionValue: an enumeration member or a fixed {value constraint} whose primitive mapping has no Canonical",
	UnionValueUnparsed:           "foldUnionValue: an enumeration member or a fixed {value constraint} its primitive's mapping refuses",
	UnionValueCanonicalRefused:   "foldUnionValue: an enumeration member or a fixed {value constraint} Canonical refuses",
	UnionValueForm:               "foldUnionValue: an enumeration member or a fixed {value constraint} of a form a variant's stage does not admit",
	FixedUndecided:               "fixedChain: a fixed {value} whose validity is undecided",
	FixedInvalid:                 "fixedChain: a fixed {value} not Datatype Valid",
	FixedNoMapping:               "fixedChain: no governing mapping",
	FixedUnparsed:                "fixedChain: a fixed {value} the mapping refuses",
	EnumNoMapping:                "enumStageOf: no governing mapping of the item",
	EnumNoCanonical:              "enumStageOf: an item mapping with no Canonical",
	EnumItemUndecided:            "enumStageOf: a member's item whose validity is undecided",
	EnumItemInvalid:              "enumStageOf: a member's item not Datatype Valid",
	EnumItemUnparsed:             "enumStageOf: a member's item the mapping refuses",
	EnumCanonicalRefused:         "enumStageOf: a member's item Canonical refuses",
	NameListItemInvalid:          "nameListEnumerationOf: a member's item not decided Datatype Valid",
	MemberFormNotBoolean:         "memberForm: a boolean member of no canonical form",
	MemberFormNotDecimal:         "memberForm: a big.Rat member not a canonical decimal",
	MemberFormNotInteger:         "memberForm: an integer member not a canonical integer",
	MemberFormUncovered:          "memberForm: a target of no member form",
	MemberFormOutOfRange:         "memberForm: a sized integer member outside its width",
	PatternUntranslated:          "patternOf: a value regex.Translate refuses",
	PatternUncompiled:            "patternOf: a join regexp.Compile refuses",
	MemberComplex:                "memberLeaf: a complex type",
	UnionContentID:               "contentMappingOf: simple content of a union of a basic member of role xs:ID",
	UnionContentIDREF:            "contentMappingOf: simple content of a union of a basic member of role xs:IDREF",
	UnionContentENTITY:           "contentMappingOf: simple content of a union of a basic member of role xs:ENTITY",
	WildcardNotSole:              "wildcardContentOf: no sole wildcard particle",
	WildcardMixed:                "wildcardContentOf: mixed content",
	WildcardOpenContent:          "wildcardContentOf: an {open content}",
	WildcardAttributeUses:        "wildcardContentOf: an attribute use",
	WildcardAttributeWildcard:    "wildcardContentOf: an {attribute wildcard}",
	WildcardNoMatch:              "wildcardContentOf: a strict or lax wildcard with no match",
	WildcardNoMatcher:            "attributesTo: no content matcher",
	MatchIDREF:                   "matchContentOf: a match of role xs:IDREF",
	MatchENTITY:                  "matchContentOf: a match of role xs:ENTITY",
	MatchScoped:                  "matchContentOf: a match over xs:QName or xs:NOTATION",
	HeldSequenceChoice:           "heldSequenceOf: a held sequence's nested choice",
	TypeTableSharedBranch:        "tabledChildOf: two branch structs of one field name",
	AlternativeNoMatch:           "wildcardChildOf: a strict or lax wildcard with neither a match nor a name held raw",
	OpenContentNoMatch:           "openContentOf: a strict {open content} wildcard with no match",
	LeafChildID:                  "leafChildOf: a converted child of role xs:ID",
	LeafChildIDREF:               "leafChildOf: a converted child of role xs:IDREF",
	UnionChildID:                 "unionChildOf: a union child of a basic member of role xs:ID",
	UnionChildIDREF:              "unionChildOf: a union child of a basic member of role xs:IDREF",
	UnionChildENTITY:             "unionChildOf: a union child of a basic member of role xs:ENTITY",
	ContentNoMatcher:             "contentTracked: no content matcher",
	SequenceUnsplicedOpenContent: "sequenceOf: an {open content} beside a content sequence or all not spliced",
	SequenceFlattenedGroup:       "sequenceOf: a model group in a flattened content sequence",
	SequenceNestedEmpty:          "sequenceTerms: a required nested choice of no particle",
	SequenceNestedFlattened:      "sequenceTerms: a flattened nested model group",
	SequenceHeldInHeld:           "sequenceTerms: a nested model group held by its occurrence, inside one so held",
	SequenceRepeatedInBranch:     "sequenceTerms: a nested model group of {max occurs} above 1 in a choice's alternative",
	ChoiceNotChoice:              "choiceOf: no choice",
	ChoiceOpenContent:            "choiceOf: an {open content}",
	ChoiceEmpty:                  "choiceOf: a choice of no particle",
	ChoiceFlattenedGroup:         "choiceOf: a model group in a flattened choice",
	ParticleIdentityConstraints:  "particleTerms: a declaration with identity-constraint definitions",
	SumMemberNillable:            "particleTerms: a substitution group's member with {nillable} true",
	ChoiceSharedBranch:           "branchesOf: two branch structs of one shape, beside a model group alternative",
	FlattenedSharedBranch:        "flattenedReachOf: two branch structs of one field name",
	TypeAssertionUnevaluated:     "attributeUsesOf: a {test} xpath.CompileAssertionTest declines",
	TypeAssertionCurrentDate:     "attributeUsesOf: a {test} calling fn:current-date",
	TypeAssertionSubtree:         "attributeUsesOf: a {test} counting nodes or reading an element below",
	TypeAssertionValue:           "attributeUsesOf: a {test} reading a simple content's $value",
	TypeAssertionForm:            "attributeUsesOf: a {test} in no form xpath reads as conditions",
	UseXSI:                       "attributeUsesOf: an attribute use in the XML Schema Instance namespace",
	UseConstraintScoped:          "constrainedMapping: an attribute use with a {value constraint} over xs:QName or xs:NOTATION",
	UseFixedList:                 "constrainedMapping: an attribute use of a list with a fixed {value constraint}",
	UseFixedTwice:                "constrainedMapping: an attribute use fixed to a {lexical form} other than its fixed declaration's",
	UnionUseID:                   "useMappingOf: an attribute use of a union of a basic member of role xs:ID",
	UnionUseIDREF:                "useMappingOf: an attribute use of a union of a basic member of role xs:IDREF",
	UnionUseENTITY:               "useMappingOf: an attribute use of a union of a basic member of role xs:ENTITY",
	TermSequenceWildcard:         "particleDeclaration: a wildcard at an all's position, a flattened content sequence's or inside a nested group held by its occurrence, or in a type of an {open content}",
	EmitUnscoped:                 "emittedLeaf: an xs:QName or xs:NOTATION Emitter that is no value.ScopedEmitter",
	EmitWithheld:                 "emittedLeaf: a function withheld for an import name clash",
	EmitRefused:                  "emitted: an Emitter answering ok false",
	EmitNotFunction:              "emitted: an Emitter answering no function literal",
	EmitForeignImport:            "emitted: an Emitter function importing a foreign path",
	PrecisionDecimalNoMapping:    "precisionDecimalStagesOf: no governing mapping",
	PrecisionDecimalWhiteSpace:   "precisionDecimalStagesOf: a whiteSpace facet other than collapse",
	PrecisionDecimalFacet:        "precisionDecimalStagesOf: a facet of another kind",
	PatternsAloneWhiteSpace:      "patternsAlone: a whiteSpace facet other than collapse",
	PatternsAloneFacet:           "patternsAlone: a facet of another kind",
	QNameWhiteSpace:              "qnameFacets: a whiteSpace facet other than collapse",
	QNameFacet:                   "qnameFacets: a facet of another kind",
	QNameNOTATION:                "qnameFacets: an xs:NOTATION type of no enumeration facet",
	TemporalNoMapping:            "temporalFacets: no governing mapping",
	TemporalWhiteSpace:           "temporalFacets: a whiteSpace facet other than collapse",
	StampTimezone:                "temporalFacets: an explicitTimezone facet other than required, over xs:dateTimeStamp",
	StampTimezoneAfterStage:      "temporalFacets: an explicitTimezone facet after a bound or an enumeration, over xs:dateTimeStamp",
	TemporalTimezone:             "temporalFacets: an explicitTimezone facet other than one optional, required or prohibited",
	TemporalFacet:                "temporalFacets: a facet of another kind",
	StampNoTimezone:              "temporalFacets: no explicitTimezone facet, over xs:dateTimeStamp",
	DayNoMapping:                 "dayForm: no governing mapping of xs:date",
	DayUnparsed:                  "dayForm: an xs:date constant of a {test} its mapping refuses",
	AssertionUnevaluated:         "unreadCondition: a {test} xpath.FacetAssertions declines",
	AssertionContextItem:         "unreadCondition: a {test} reading the context item, position or size",
	AssertionCurrentDate:         "unreadCondition: a {test} calling fn:current-date",
	AssertionCastable:            "unreadCondition: a {test} holding a castable as",
	AssertionCast:                "unreadCondition: a {test} holding a cast of no Literal",
	AssertionForm:                "unreadCondition: a {test} in no form xpath reads as conditions",
	ParsedUnparsed:               "parsedBy: a form the mapping refuses",
	ParsedNoCanonical:            "parsedBy: a mapping with no Canonical",
	ParsedCanonicalRefused:       "parsedBy: a value Canonical refuses",
	BinaryNoMapping:              "binaryStagesOf: no governing mapping",
	BinaryWhiteSpace:             "binaryStagesOf: a whiteSpace facet other than collapse",
	BinaryFacet:                  "binaryStagesOf: a facet of another kind",
	BoundedNoMapping:             "boundedStagesOf: no governing mapping",
	BoundedWhiteSpace:            "boundedStagesOf: a whiteSpace facet other than collapse",
	BoundedFacet:                 "boundedStagesOf: a facet of another kind",
	StringNoPrimitive:            "stringStagesOf: no {primitive type definition}",
	StringPrimitive:              "stringStagesOf: a primitive other than xs:string and xs:anyURI",
	StringWhiteSpace:             "stringStagesOf: a whiteSpace facet of another value",
	StringFacet:                  "stringStagesOf: a facet of another kind",
	StringNoWhiteSpace:           "stringStagesOf: no whiteSpace facet",
	IntegerNoPattern:             "integerStagesOf: a builtin xs:integer of no pattern facet",
	IntegerWhiteSpace:            "integerStagesOf: a whiteSpace facet other than collapse",
	IntegerFractionDigits:        "integerStagesOf: a fractionDigits facet other than 0",
	IntegerFacet:                 "integerStagesOf: a facet of another kind",
	IntegerPatternAbsent:         "integerStagesOf: no pattern facet of xs:integer's value",
	IntegerNoMinInclusive:        "integerStagesOf: a sized integer of no minInclusive",
	IntegerNoMaxInclusive:        "integerStagesOf: a sized integer of no maxInclusive",
	IntegerPatternValues:         "integerStagesOf: an xs:integer pattern of other than one value",
	IntegerPatternUncompiled:     "integerStagesOf: an xs:integer pattern regexp.Compile refuses",
	DecimalWhiteSpace:            "decimalStagesOf: a whiteSpace facet other than collapse",
	DecimalFacet:                 "decimalStagesOf: a facet of another kind",
	NotCanonicalInteger:          "canonicalIntegerForm: a form not a canonical integer",
	NotCanonicalDecimal:          "canonicalDecimalForm: a form not a canonical decimal",
	BoundNoValue:                 "foldBound: no bound value value.BoundFacetValue parses",
	BoundNoCanonical:             "foldBound: a mapping with no Canonical",
	BoundCanonicalRefused:        "foldBound: a {value} Canonical refuses",
	MembersNoDeclaring:           "foldMembers: no declaring type on the chain",
	MembersNoMapping:             "foldMembers: no governing mapping of the declaring type",
	MembersNoWhiteSpace:          "foldMembers: a base of no whiteSpace in force",
	MembersUnparsed:              "foldMembers: a member the mapping refuses",
	MembersNoCanonical:           "canonicalMember: a mapping with no Canonical",
	MembersCanonicalRefused:      "canonicalMember: a member Canonical refuses",
	MembersNameInvalid:           "nameMember: a member not decided Datatype Valid against its declaring type's base",
	NameUnresolved:               "memberName: a name xmlqname.Resolve resolves to no expanded name",
	TargetNoStruct:               "fastTarget: a datatype of no Go struct",
	TargetNoStampStruct:          "fastTarget: an xs:dateTime of no Go struct for xs:dateTimeStamp",
	TargetNoQNameStruct:          "fastTarget: an xs:QName of no Go struct",
	TargetNoScalar:               "fastTarget: an atomic of no Go scalar",
	TargetUncovered:              "fastTarget: a Go scalar the fast file does not cover",
}

// String returns c's label, the package doc's; a value no constant names
// renders as Condition(n).
func (c Condition) String() string {
	if c == 0 || int(c) >= len(labels) {
		return "Condition(" + strconv.Itoa(int(c)) + ")"
	}
	return labels[c]
}

// A Decline is one top-level element declaration codegen's fast admission
// declined: its expanded name and the Condition it declined on.
type Decline struct {
	Element   xsd.QName
	Condition Condition
}

// Declines is the package doc's hook. codegen's init is its one writer; it is
// nil in a binary that does not link codegen.
var Declines func(schema *xsd.Schema, b value.Backend) ([]Decline, error)
