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
	UniqueNestedChoice
	UniqueChoice
	UniqueFlattened
	UniqueWildcard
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
	TypeTable
	AbstractType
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
	ConstraintFixedUnion
	ConstraintFixedAnyType
	AtomicUnion
	AtomicList
	AtomicUnmappedChain
	AtomicNoEmitter
	AtomicNotAtomic
	ListWhiteSpace
	ListStampEnumeration
	ListFacet
	ConstraintFixedList
	UnionNoMember
	UnionMemberFacets
	UnionListMember
	UnionScopedMember
	UnionFacet
	UnionEnumEmpty
	UnionEnumVariant
	UnionEnumUndecided
	UnionEnumInvalid
	UnionEnumNoMapping
	UnionEnumNoCanonical
	UnionEnumUnparsed
	UnionEnumCanonicalRefused
	UnionEnumForm
	FixedNoStage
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
	WildcardNotSole
	WildcardMixed
	WildcardOpenContent
	WildcardContentOccurs
	WildcardParticleOccurs
	WildcardAttributeUses
	WildcardAttributeWildcard
	WildcardNoMatch
	WildcardNoMatcher
	MatchID
	MatchIDREF
	MatchENTITY
	MatchScoped
	ElementOnlyHeldChoice
	ElementOnlyHeldID
	ElementOnlyHeldIDREF
	NillableChildID
	NillableChildIDREF
	AlternativeNoMatch
	OpenContentNoMatch
	NestedValueID
	NestedValueIDREF
	NestedContentAll
	NestedContentChoice
	NestedChildID
	NestedChildIDREF
	NestedUseID
	NestedUseIDREF
	NestedParticleComplex
	LeafChildID
	LeafChildIDREF
	UnionChildID
	UnionChildIDREF
	UnionChildENTITY
	ContentNoMatcher
	SequenceMixed
	SequenceEmpty
	SequenceUnsplicedOpenContent
	SequenceFlattenedGroup
	SequenceNestedEmpty
	SequenceNestedFlattened
	SequenceNestedHeld
	ChoiceNotChoice
	ChoiceMixed
	ChoiceOpenContent
	ChoiceEmpty
	ChoiceFlattenedGroup
	ParticleDuplicateName
	ParticleIdentityConstraints
	SumMemberNillable
	ChoiceBranchID
	ChoiceBranchIDREF
	ChoiceSharedBranch
	FlattenedSharedBranch
	Assertions
	UseXSI
	UseConstraintScoped
	UseFixedUnion
	UseFixedTwice
	UnionUseID
	UnionUseIDREF
	UnionUseENTITY
	TermSequenceWildcard
	RefSealed
	EmitUnscoped
	EmitWithheld
	EmitRefused
	EmitNotFunction
	EmitForeignImport
	PrecisionDecimalBound
	PrecisionDecimalEnumeration
	PrecisionDecimalTotalDigits
	PrecisionDecimalScale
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
	UniqueNestedChoice:           "site: a content sequence's nested choice",
	UniqueChoice:                 "site: a choice's content",
	UniqueFlattened:              "site: a flattened content",
	UniqueWildcard:               "wildcardSite: a child a wildcard admits",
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
	TypeTable:                    "admissible: a {type table}",
	AbstractType:                 "admissible: a complex type with {abstract} true",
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
	ConstraintFixedUnion:         "unionWhenEmpty: a fixed {value constraint} over a union",
	ConstraintFixedAnyType:       "anyTypeConstraint: a fixed {value constraint} over xs:anyType itself",
	AtomicUnion:                  "atomicLeaf: a simple type of {variety} union",
	AtomicList:                   "atomicLeaf: a simple type of {variety} list",
	AtomicUnmappedChain:          "atomicLeaf: an atomic chain value.GoverningMapping maps no type of",
	AtomicNoEmitter:              "atomicLeaf: a governing mapping with no Emitter",
	AtomicNotAtomic:              "atomicLeaf: goshape.AtomicType gives no atomic",
	ListWhiteSpace:               "listRootOf: a whiteSpace facet other than collapse",
	ListStampEnumeration:         "listRootOf: an enumeration facet over stamp stages",
	ListFacet:                    "listRootOf: a facet of another kind",
	ConstraintFixedList:          "listRootOf: a fixed {value constraint} over a list",
	UnionNoMember:                "unionLeafOf: a union of no basic member",
	UnionMemberFacets:            "unionLeafOf: a member union with a facet of its own",
	UnionListMember:              "unionLeafOf: a basic member of {variety} list",
	UnionScopedMember:            "unionLeafOf: a basic member over xs:QName or xs:NOTATION",
	UnionFacet:                   "unionLeafOf: a facet other than pattern and enumeration",
	UnionEnumEmpty:               "unionEnumerationOf: an enumeration facet of no member",
	UnionEnumVariant:             "unionEnumerationOf: a variant whose chain has no enumeration stage",
	UnionEnumUndecided:           "unionEnumerationOf: a member whose validity against a basic member is undecided",
	UnionEnumInvalid:             "unionEnumerationOf: a member no basic member accepts",
	UnionEnumNoMapping:           "unionEnumerationOf: a member's primitive of no mapping",
	UnionEnumNoCanonical:         "unionEnumerationOf: a member's primitive mapping with no Canonical",
	UnionEnumUnparsed:            "unionEnumerationOf: a member its primitive's mapping refuses",
	UnionEnumCanonicalRefused:    "unionEnumerationOf: a member Canonical refuses",
	UnionEnumForm:                "unionEnumerationOf: a form a variant's enumeration stage does not admit",
	FixedNoStage:                 "fixedChain: a fixed {value constraint} over xs:dayTimeDuration, xs:yearMonthDuration or xs:precisionDecimal",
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
	WildcardNotSole:              "wildcardContentOf: no sole wildcard particle",
	WildcardMixed:                "wildcardContentOf: mixed content",
	WildcardOpenContent:          "wildcardContentOf: an {open content}",
	WildcardContentOccurs:        "wildcardContentOf: a content particle not occurring exactly once",
	WildcardParticleOccurs:       "wildcardContentOf: a wildcard particle not occurring exactly once",
	WildcardAttributeUses:        "wildcardContentOf: an attribute use",
	WildcardAttributeWildcard:    "wildcardContentOf: an {attribute wildcard}",
	WildcardNoMatch:              "wildcardContentOf: a strict or lax wildcard with no match",
	WildcardNoMatcher:            "attributesTo: no content matcher",
	MatchID:                      "matchContentOf: a choice alternative's match of role xs:ID",
	MatchIDREF:                   "matchContentOf: a match of role xs:IDREF",
	MatchENTITY:                  "matchContentOf: a match of role xs:ENTITY",
	MatchScoped:                  "matchContentOf: a match over xs:QName or xs:NOTATION",
	ElementOnlyHeldChoice:        "elementOnlyOf: a held sequence's nested choice",
	ElementOnlyHeldID:            "elementOnlyOf: a held sequence's or all's child of role xs:ID",
	ElementOnlyHeldIDREF:         "elementOnlyOf: a held sequence's or all's child of role xs:IDREF",
	NillableChildID:              "nillableChildOf: a nillable child of role xs:ID",
	NillableChildIDREF:           "nillableChildOf: a nillable child of role xs:IDREF",
	AlternativeNoMatch:           "wildcardChildOf: a choice alternative's strict or lax wildcard with no match",
	OpenContentNoMatch:           "openContentOf: a strict {open content} wildcard with no match",
	NestedValueID:                "nestedChildOf: simple content of role xs:ID",
	NestedValueIDREF:             "nestedChildOf: simple content of role xs:IDREF",
	NestedContentAll:             "nestedChildOf: a content particle whose term is an all",
	NestedContentChoice:          "nestedChildOf: a content sequence's nested choice",
	NestedChildID:                "nestedChildOf: a child of role xs:ID",
	NestedChildIDREF:             "nestedChildOf: a child of role xs:IDREF",
	NestedUseID:                  "nestedChildOf: an attribute use of role xs:ID",
	NestedUseIDREF:               "nestedChildOf: an attribute use of role xs:IDREF",
	NestedParticleComplex:        "innerParticleOf: a complex type other than xs:anyType itself",
	LeafChildID:                  "leafChildOf: a converted child of role xs:ID",
	LeafChildIDREF:               "leafChildOf: a converted child of role xs:IDREF",
	UnionChildID:                 "unionChildOf: a union child of a basic member of role xs:ID",
	UnionChildIDREF:              "unionChildOf: a union child of a basic member of role xs:IDREF",
	UnionChildENTITY:             "unionChildOf: a union child of a basic member of role xs:ENTITY",
	ContentNoMatcher:             "contentTracked: no content matcher",
	SequenceMixed:                "sequenceOf: mixed content",
	SequenceEmpty:                "sequenceOf: a sequence or an all of no particle",
	SequenceUnsplicedOpenContent: "sequenceOf: an {open content} beside a content sequence or all not spliced",
	SequenceFlattenedGroup:       "sequenceOf: a model group in a flattened content sequence",
	SequenceNestedEmpty:          "sequenceTerms: a nested model group of no particle",
	SequenceNestedFlattened:      "sequenceTerms: a flattened nested model group",
	SequenceNestedHeld:           "sequenceTerms: a nested model group held by its occurrence",
	ChoiceNotChoice:              "choiceOf: no choice",
	ChoiceMixed:                  "choiceOf: mixed content",
	ChoiceOpenContent:            "choiceOf: an {open content}",
	ChoiceEmpty:                  "choiceOf: a choice of no particle",
	ChoiceFlattenedGroup:         "choiceOf: a model group in a flattened choice",
	ParticleDuplicateName:        "particleTerms: two particles of one expanded name",
	ParticleIdentityConstraints:  "particleTerms: a declaration with identity-constraint definitions",
	SumMemberNillable:            "particleTerms: a substitution group's member with {nillable} true",
	ChoiceBranchID:               "branchChildOf: a child of role xs:ID in an alternative",
	ChoiceBranchIDREF:            "branchChildOf: a child of role xs:IDREF in an alternative",
	ChoiceSharedBranch:           "branchesOf: two branch structs of one shape, beside a model group alternative",
	FlattenedSharedBranch:        "flattenedReachOf: two branch structs of one field name",
	Assertions:                   "attributeUsesOf: {assertions}",
	UseXSI:                       "attributeUsesOf: an attribute use in the XML Schema Instance namespace",
	UseConstraintScoped:          "constrainedMapping: an attribute use with a {value constraint} over xs:QName or xs:NOTATION",
	UseFixedUnion:                "constrainedMapping: an attribute use of a union with a fixed {value constraint}",
	UseFixedTwice:                "constrainedMapping: an attribute use fixed to a {lexical form} other than its fixed declaration's",
	UnionUseID:                   "useMappingOf: an attribute use of a union of a basic member of role xs:ID",
	UnionUseIDREF:                "useMappingOf: an attribute use of a union of a basic member of role xs:IDREF",
	UnionUseENTITY:               "useMappingOf: an attribute use of a union of a basic member of role xs:ENTITY",
	TermSequenceWildcard:         "particleDeclaration: a wildcard other than an alternative of a content choice",
	RefSealed:                    "particleDeclaration: an <element ref> whose type is a sealed interface",
	EmitUnscoped:                 "emittedLeaf: an xs:QName or xs:NOTATION Emitter that is no value.ScopedEmitter",
	EmitWithheld:                 "emittedLeaf: a function withheld for an import name clash",
	EmitRefused:                  "emitted: an Emitter answering ok false",
	EmitNotFunction:              "emitted: an Emitter answering no function literal",
	EmitForeignImport:            "emitted: an Emitter function importing a foreign path",
	PrecisionDecimalBound:        "precisionDecimalPatterns: a minInclusive, minExclusive, maxInclusive or maxExclusive facet over xs:precisionDecimal",
	PrecisionDecimalEnumeration:  "precisionDecimalPatterns: an enumeration facet over xs:precisionDecimal",
	PrecisionDecimalTotalDigits:  "precisionDecimalPatterns: a totalDigits facet over xs:precisionDecimal",
	PrecisionDecimalScale:        "precisionDecimalPatterns: a minScale or maxScale facet over xs:precisionDecimal",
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
