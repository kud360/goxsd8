package codec

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// A DeclineError is a construct [Decode] does not decode or [Append] does not
// encode; it wraps errors.ErrUnsupported, and the docs of Decode,
// [CheckDecode], Append and [CheckAppend] state when each returns one.
type DeclineError struct {
	construct construct
	// path is the path that declined, Decode's or Append's.
	path path
	// loc is the instance Loc the decline is charged to, nil for none.
	loc *xsderr.Loc
	// detail is the text Error's doc states after the construct.
	detail string
}

// Construct returns the construct the decline declines.
func (e *DeclineError) Construct() Construct { return Construct{e.construct} }

// Loc returns the instance Loc of the element the decline is charged to: the
// document element for a construct [Decode]'s item 5 finds, of its declaration or type
// or of a declaration or type its particles reach at any depth, and the element carrying
// it for xsi:type, and true. For a decline [CheckDecode], [Append] or [CheckAppend]
// returns, which reads no instance, it returns the zero Loc and false.
func (e *DeclineError) Loc() (xsderr.Loc, bool) {
	if e.loc == nil {
		return xsderr.Loc{}, false
	}
	return *e.loc, true
}

// Error opens with "codec does not decode" for a decline of [Decode] or
// [CheckDecode] and "codec does not encode" for one of [Append] or [CheckAppend]. For
// the first it names the instance Loc, where Loc reports one, and the construct, then
// the declining declaration, the document element's, a particle's element
// declaration's, local or a top-level one an <element ref> names, or a member of that
// one's substitution group, at any depth, or an attribute's, and, for a construct of a
// complex type, the document element's or one a particle's element declaration has at
// any depth, or of the document element's simple type, that type labelled as its
// declaration's {type definition}, with no path from the document element, and, for a
// construct of a complex type's simple content, its {content type}'s {simple type
// definition}, and of a list type's {item type definition} or a union's basic member,
// that item or member, by its QName where it has one, each with its schema Loc; for a
// wildcard particle, it names the particle as [Decode]'s item 5 states; for xsi:type,
// it names the element and the type the xsi:type names. For the second it names the
// construct, then the declining element declaration, attribute use or simple type, by
// its QName where it has one, with its schema Loc, and, for a construct of a complex
// type's simple content, that type labelled as its declaration's {type definition},
// then its {content type}'s {simple type definition}, by its QName where it has one,
// with its schema Loc, and, for a construct of a list type's {item type definition}, a
// union's basic member or a union among a union's {member type definitions} at any
// depth, that item, member or member union, by its QName where it has one, with its
// schema Loc, and, for an identity constraint whose paths icpath does not compile,
// that constraint and the part, for a keyref's {referenced key} that key and its part,
// and, for a value with no canonical representation or no spelling Append writes, or
// one item 7 of [Append]'s doc declines at its {value constraint}, the Go path of its
// field from T and its value, for the last the text it is written as, quoted, then
// that constraint's {lexical form}, its variety, default or fixed, and the element
// declaration, attribute use or attribute declaration it is on, each named by its
// declaration's QName with that declaration's schema Loc, and, for an element item 7
// of [Append]'s doc declines at its declaration's {type table}, that declaration, by
// its QName with its schema Loc, the Go path of the element's value from T, the slot
// of the type it is written as, and the slot of the type the table selects, or that
// the selection is undecided, and, for an attribute in the XSI namespace item 7 of
// [Append]'s doc declines that an element held in a wildcard's match or an {open
// content}'s field carries, the content of an element of type xs:anyType itself holds,
// or an {attribute wildcard}'s field holds, that attribute, its Go path from T and the
// wildcard particle, as [Decode]'s item 5 names it, the {open content} and its complex
// type, that element's declaration, or the field's complex type, labelled as its
// declaration's {type definition}, with its schema Loc, and, for an attribute a strict
// or lax {attribute wildcard}'s field holds whose governing top-level attribute
// declaration's {type definition} is xs:QName- or xs:NOTATION-dependent, that
// attribute, its Go path from T, that complex type, so labelled, and the top-level
// declaration, with its schema Loc, and, for a strict or lax wildcard's match with a
// ·locally declared type·, that element, its Go path from T, the wildcard particle and
// the complex type, labelled as its declaration's {type definition}, with its schema
// Loc, and, for an {open content}'s child with a ·locally declared type·, that
// element, its Go path from T, the {open content} and its complex type, so labelled,
// and the complex type again, and, for an interleave {open content}'s child the
// {particle} takes, that element, its Go path from T and the complex type, so
// labelled, and, for text or an attribute value held raw with a token whose prefix
// only a binding Append declares binds, the Go path of that text or Value from T, the
// token, its prefix and the namespace name that binding gives it, and, for an ·ENTITY
// value· held raw, the violation the written document's assessment charges it with, and,
// for an element declaration on whose element no xsi:type Append writes names one of its
// governing types, that declaration and that governing type, in no namespace, by its
// QName with its schema Loc. A type definition named in the XML Schema namespace whose
// schema Loc is the zero Loc is named by its QName alone, in place of the schema Loc the
// sentences above give it.
func (e *DeclineError) Error() string {
	text := "codec does not decode " + e.construct.name() + ": " + e.detail +
		"; a decoder refusal, not a schema or instance fault"
	if e.path == pathEncode {
		text = "codec does not encode " + e.construct.name() + ": " + e.detail +
			"; an encoder refusal, not a schema or value fault"
	}
	if e.loc == nil {
		return text
	}
	return e.loc.String() + ": " + text
}

// Unwrap returns errors.ErrUnsupported.
func (e *DeclineError) Unwrap() error { return errors.ErrUnsupported }

// A Construct is a construct Decode or [Append] declines: two declines of the same
// construct have equal Constructs; the zero Construct names none. A Construct
// is comparable: == reports whether two name the same construct, and it may be
// used as a map key. The package exports no Construct value, because a
// release that lifts a construct stops returning its Construct; compare a
// Construct only with another obtained from [DeclineError.Construct]. The
// package doc's "What decodes" and "What encodes" sections state what declines.
type Construct struct{ c construct }

// String returns the construct's name for display, distinct for each
// Construct; it is not the decline's message. The names are not stable across
// releases: a release may rename a construct, split one into several, or stop
// returning a name once Decode or Append covers its construct, and no name is reserved.
// To tell constructs apart, use the Constructs themselves, as [Construct]
// states, never a name.
func (c Construct) String() string { return c.c.name() }

// path is the closed set of the paths a DeclineError declines on: Decode's,
// [CheckDecode]'s among it, and Append's, [CheckAppend]'s among it. A
// construct does not imply its path, since both paths decline
// constructNillable and constructNestedGroup. The zero value is invalid
// (STYLE T1).
type path uint8

// The paths.
const (
	pathDecode path = iota + 1
	pathEncode
)

// construct is the closed set of constructs Decode or Append declines, one per
// declining site; one may be declined by both. The zero value is invalid
// (STYLE T1).
type construct uint8

// The construct values, in the order Decode finds them: the document element's
// declaration, its type's content, each particle in order, its attribute uses in order,
// and the instance. A particle's complex type, examined at the particle, declines by the
// same constructs from constructNestedGroup on. The one of a simple type,
// constructOtherPrimitive, sits with the particle's, though a document element of simple
// type, a complex type's simple content, by its {simple type definition}, an attribute
// use, a list type, by its {item type definition}, and a union, by a basic member,
// decline by it too. constructUntrackedModel follows every particle of a flattened
// content model or an occurrence field's, ahead of the type's attribute uses, and every
// basic particle a nested flattened particle reaches and every particle of a nested
// occurrence field's item, ahead of the particles after it. The constructs after
// constructXsiType are Append's alone, in the order Append finds them: the document
// element's declaration, after constructNillable, then, with a {type table}, each {type
// table} slot in slot order, by its type's {abstract}, or, with none, an abstract complex
// {type definition}'s governing types, by the namespace each is in beside the element's,
// then each of its governing types in slot order, each by its content, its content
// {particle}, each particle in order, its attribute uses in order and its {assertions}
// by constructInScopeAssertion, and each value, the {attribute wildcard} field's
// attributes by constructXsiAttribute and constructQNameGovernedAttribute among the
// value's, then an element of a declaration with a {type table} by constructTypeTable
// once all its attributes are written, ahead of its content (an xs:anyType arm's attribute
// values are held to constructCapturedPrefix first), and an open-content field's
// child by constructInterleaveParticleChild, where its content model attributes it,
// before constructLocallyTypedOpenChild, where what governs it is read. Append also
// declines constructEntityType after every other construct, for an ·ENTITY value· held
// raw that the written document's assessment finds (assessWritten). Append declines by
// constructUntrackedModel too, once every particle of a content model holding a wildcard
// particle, a nested flattened particle or a nested occurrence field, at any depth, or
// every basic particle a flattened content {particle} reaches, is examined. A particle
// declines by constructVacuousParticle first, as the content {particle} does; where its
// term is a model group, then by constructNestedGroup where codegen flattens it or holds
// it in an occurrence field inside an occurrence field's item, and otherwise by its own
// particles' constructs, in its place; its element declaration, local or the top-level
// one an <element ref> names, or, for an <element ref> whose field codegen gives a sealed
// interface (goshape.SubstitutionSum), each declaration that interface has a branch for,
// in group order, declines by the document element's declaration's constructs,
// constructNillable first and constructAbstractElement last, then by its type's as the
// document element's type does, from constructAbstractTableSlot on, a complex type's content
// and attribute uses examined at the particle. The ones of a simple type,
// constructEncodePrimitive and constructEntityType, sit after the {assertions}'s, though
// the document element's, a particle's and an attribute use's simple type declines by
// them where that declaration or use is examined, and a complex type's simple content, by
// its {simple type definition}, where its type's content is, ahead of its attribute uses.
const (
	constructNillable construct = iota + 1
	constructNestedGroup
	constructSharedBranch
	constructOtherPrimitive
	constructUntrackedModel
	constructXsiType
	constructIdentityConstraint
	constructAbsentAffiliation
	constructAbstractElement
	constructAbstractTableSlot
	constructUnspellableXsiType
	constructVacuousParticle
	constructReservedAttributeUse
	constructInScopeAssertion
	constructEncodePrimitive
	constructEntityType
	constructNoCanonical
	constructQNameSpelling
	constructValueConstraint
	constructXsiAttribute
	constructQNameGovernedAttribute
	constructTypeTable
	constructLocallyTypedMatch
	constructInterleaveParticleChild
	constructLocallyTypedOpenChild
	constructCapturedPrefix
)

// constructNames holds, indexed by construct, each construct's name.
var constructNames = [...]string{
	constructNillable:                "an element declaration with {nillable} true",
	constructNestedGroup:             "a nested model group particle",
	constructSharedBranch:            "two branches of a sealed interface whose structs have one shape",
	constructOtherPrimitive:          "an atomic simple type whose primitive is ·implementation-defined·, other than xs:precisionDecimal",
	constructUntrackedModel:          "a content model the content matcher does not track",
	constructXsiType:                 "an element carrying xsi:type",
	constructIdentityConstraint:      "an identity constraint whose {selector} or {fields}, or whose {referenced key}'s, lie outside the path subset icpath compiles (Structures §3.11.6.2 ·selector subset·, §3.11.6.3 ·field subset·)",
	constructAbsentAffiliation:       "an element declaration with an ·absent· member of its {substitution group affiliations}",
	constructAbstractElement:         "an element declaration with {abstract} true",
	constructAbstractTableSlot:       "an element declaration with a {type table} one of whose slots holds a complex type with {abstract} true",
	constructUnspellableXsiType:      "an element declaration in a namespace, with no {type table}, whose {type definition} is a complex type with {abstract} true and has a governing type in no namespace, which no xsi:type Append writes on its element spells",
	constructVacuousParticle:         "a particle with {max occurs} 0",
	constructReservedAttributeUse:    "an attribute use whose declaration's {target namespace} is the XSI namespace, other than xsi:schemaLocation's and xsi:noNamespaceSchemaLocation's, or the one the prefix xmlns is bound to",
	constructInScopeAssertion:        "a complex type with {assertions}, its own or inherited, one of whose {test}s names fn:in-scope-prefixes, fn:namespace-uri-for-prefix or fn:resolve-QName, or the namespace axis",
	constructEncodePrimitive:         "an atomic simple type whose primitive is other than " + displayList(encodedPrimitives),
	constructEntityType:              "a simple type derived from xs:ENTITY",
	constructNoCanonical:             "a value with no canonical representation",
	constructQNameSpelling:           "an xs:QName or xs:NOTATION value with no spelling Append writes where it is written",
	constructValueConstraint:         "a value whose agreement with its value constraint value.ConstraintMatches does not decide, or an empty element's value its default replaces",
	constructXsiAttribute:            "xsi:type, xsi:nil, xsi:schemaLocation or xsi:noNamespaceSchemaLocation held in an {attribute wildcard} field, xsi:type in the Attributes of an element of type xs:anyType itself, or xsi:nil in a strict or lax wildcard's match, a strict or lax {open content}'s child or an xs:anyType element's content",
	constructQNameGovernedAttribute:  "an attribute a strict or lax {attribute wildcard} field holds whose governing top-level attribute declaration's {type definition} is xs:QName- or xs:NOTATION-dependent: an atomic type of either primitive, a list whose {item type definition} is one, or a union with one among its basic members",
	constructTypeTable:               "an element whose declaration's {type table}, over the attributes Append writes and its [inherited attributes], does not select the governing type Append writes it as, or leaves the selection undecided",
	constructLocallyTypedMatch:       "a strict or lax wildcard's match whose expanded name no top-level element declaration names and has a ·locally declared type· in the complex type it is written into",
	constructInterleaveParticleChild: "a child of an interleave {open content} that the {particle} takes where Append writes it",
	constructLocallyTypedOpenChild:   "a child of a strict or lax {open content} that has a ·locally declared type· in the complex type it is written into",
	constructCapturedPrefix:          "text or an attribute value held raw holding a token spelled prefix:local whose prefix no binding in its AnyType's Namespaces declares, though one Append declares is in scope where it is written",
}

// displayList spells names, at least two, each by its Display, separated by
// ", " but for " or " before the last.
func displayList(names []xsd.QName) string {
	s := names[0].Display()
	for _, n := range names[1 : len(names)-1] {
		s += ", " + n.Display()
	}
	return s + " or " + names[len(names)-1].Display()
}

// name returns the construct's name.
func (c construct) name() string {
	if c == 0 || int(c) >= len(constructNames) {
		return "construct(" + strconv.Itoa(int(c)) + ")"
	}
	return constructNames[c]
}

// decline returns the *DeclineError of Decode for construct c, charged to no
// instance Loc, detail the text Error's doc states after the construct. No
// schema or instance rule is violated, so it carries no xsderr rule (STYLE
// E2).
func decline(c construct, detail string) *DeclineError {
	return &DeclineError{construct: c, path: pathDecode, detail: detail}
}

// encodeDecline returns the *DeclineError of Append for construct c, detail
// the text Error's doc states after the construct. Append never charges one
// to an instance Loc (at), and it carries no xsderr rule, as decline's does
// not.
func encodeDecline(c construct, detail string) *DeclineError {
	return &DeclineError{construct: c, path: pathEncode, detail: detail}
}

// at returns a copy of e charged to the instance Loc loc.
func (e *DeclineError) at(loc xsderr.Loc) *DeclineError {
	charged := *e
	charged.loc = &loc
	return &charged
}

// located reports whether a message names td with its schema Loc, which
// [DeclineError.Error]'s doc states: every type definition except one named in
// the XML Schema namespace whose Loc is the zero Loc, whose location such a
// message would print as "?".
func located(td xsd.TypeDefinition) bool {
	return td.Name().Space != xsd.XMLSchemaNS || td.Loc() != (xsderr.Loc{})
}

// definedAt returns lead, then "defined at" and td's schema Loc, where
// located(td) holds, and otherwise "": every subject that renders a type's Loc
// renders it here, and one naming td by its Loc alone names it by its QName
// where located(td) does not hold (typeSubject, complexSubject).
func definedAt(lead string, td xsd.TypeDefinition) string {
	if !located(td) {
		return ""
	}
	return fmt.Sprintf("%sdefined at %s", lead, td.Loc())
}
