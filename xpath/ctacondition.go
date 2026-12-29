package xpath

import (
	"slices"

	"github.com/kud360/goxsd8/xsd"
)

// This file reads a compiled Type Alternative {test} as a tree of conditions
// on E's attributes, which package codegen renders as Go, on the terms
// facetcondition.go reads an assertions facet's: it exports the conditions and
// never the compiled tree. The attributes are untyped (ctaAttr), so what a
// condition compares is an attribute's [normalized value] itself, never a
// value of its declared type.

// Condition reads t as a condition that holds exactly where [CTATest.Evaluate]
// answers true; the second result is zero exactly when t was read, and
// otherwise says what it holds that was not. Its consumer is codegen, whose
// fast functions run no XPath.
//
// t is read where it is, parenthesized or not, `@a = 'lit'`, an
// [AttributeText], or an `and` or an `or`, nested to any depth, over these, a
// [CTAConjunction] or a [CTADisjunction]. No such {test} raises a dynamic or
// type error, so the order of a junction's members is unobservable. The zero
// CTATest answers [CTAOther].
func (t CTATest) Condition() (CTACondition, CTAUnread) {
	if t.root == nil {
		return nil, CTAOther
	}
	condition, read := ctaConditionOf(t.root)
	if !read {
		return nil, ctaAlternativeUnread(t.root)
	}
	return condition, 0
}

// CTACondition is what [CTATest.Condition] reads a {test} as: an
// [AttributeText], a [CTAConjunction] or a [CTADisjunction], sealed. Each is
// true or false over any attributes and raises nothing.
type CTACondition interface{ ctaCondition() }

// AttributeText holds where E has the attribute, among its [attributes] or,
// where none of those has the name, its [inherited attributes]
// (key-cta-ta-select clause 1.1), and its [normalized value], no whiteSpace of
// its declared type applied, is the operand, code point by code point. It is
// false of an absent attribute, whatever the operand.
type AttributeText struct {
	name    xsd.QName
	operand string
}

// Name is the attribute's ·expanded name·.
func (a AttributeText) Name() xsd.QName { return a.name }

// Operand is the string the StringLiteral denotes.
func (a AttributeText) Operand() string { return a.operand }

// CTAConjunction holds where each of its members does.
type CTAConjunction struct{ members []CTACondition }

// Members is a copy of the two or more members, in written order.
func (c CTAConjunction) Members() []CTACondition { return slices.Clone(c.members) }

// CTADisjunction holds where one or more of its members do.
type CTADisjunction struct{ members []CTACondition }

// Members is a copy of the two or more members, in written order.
func (d CTADisjunction) Members() []CTACondition { return slices.Clone(d.members) }

func (AttributeText) ctaCondition()  {}
func (CTAConjunction) ctaCondition() {}
func (CTADisjunction) ctaCondition() {}

// CTAUnread is why a [CTATest] was not read as a condition: the first of its
// constants, in their order, that describes the {test}, whatever else it
// holds. A comparison by an operator that does not compare its operands'
// types, `1 != 'x'` or `xs:boolean(@a) = 1`, raises an error whatever its
// operands hold, and the {test} is described as though it held neither that
// operator nor those operands. The zero CTAUnread is a {test} that was read.
type CTAUnread uint8

const (
	// CTACast is a {test} holding a cast or a constructor function call.
	CTACast CTAUnread = iota + 1
	// CTANumber is a {test} holding a numeric literal.
	CTANumber
	// CTAPresence is a {test} holding an attribute step that is no operand of a
	// comparison, so tested by its ·effective boolean value·.
	CTAPresence
	// CTANegation is a {test} holding fn:not or `!=`.
	CTANegation
	// CTAOther is every other {test} in no form [CTATest.Condition] reads: a
	// StringLiteral on a comparison's left or on both its sides, or in a
	// comparison by an operator but `=` and `!=`, a comparison of two
	// attributes, a wildcard NameTest in a comparison, a StringLiteral alone and
	// a comparison by an operator that does not compare its operands' types.
	CTAOther
)

// ctaConditionOf reads x as [CTATest.Condition] states, ok false where x or a
// member of it is in none of its forms.
func ctaConditionOf(x ctaExpr) (condition CTACondition, ok bool) {
	switch x := x.(type) {
	case ctaAnd:
		members, read := ctaMembersOf(x.operands)
		return CTAConjunction{members}, read
	case ctaOr:
		members, read := ctaMembersOf(x.operands)
		return CTADisjunction{members}, read
	case ctaCompare:
		// Of an untyped attribute and a StringLiteral the comparison type is
		// xs:string (xpath20.md §3.5.2).
		name, isAttribute := ctaOwnAttribute(x.left)
		operand, constant := ctaStringConstant(x.right)
		return AttributeText{name: name, operand: operand}, x.op == ctaEqual && isAttribute && constant
	}
	return nil, false
}

// ctaMembersOf reads each of operands by ctaConditionOf, in order, ok false
// where it reads one false.
func ctaMembersOf(operands []ctaExpr) (members []CTACondition, ok bool) {
	for _, x := range operands {
		m, read := ctaConditionOf(x)
		if !read {
			return nil, false
		}
		members = append(members, m)
	}
	return members, true
}

// ctaAlternativeUnread is the [CTAUnread] of the compiled {test} root, one
// [CTATest.Condition] does not read.
func ctaAlternativeUnread(root ctaNode) CTAUnread {
	switch {
	case ctaHolds(root, func(n ctaNode) bool { _, is := n.(ctaCast); return is }):
		return CTACast
	case ctaHolds(root, ctaIsNumeric):
		return CTANumber
	case ctaHolds(root, ctaTestsPresence):
		return CTAPresence
	case ctaHolds(root, ctaNegates):
		return CTANegation
	}
	return CTAOther
}

// ctaIsNumeric reports whether n is a numeric literal: one that is no
// StringLiteral, since a Type Alternative's {test} calls no constant function
// (ctaTypeAlternativeFacade.callsLibrary).
func ctaIsNumeric(n ctaNode) bool {
	literal, is := n.(ctaLiteral)
	return is && literal.st.Name() != ctaBuiltin("string")
}

// ctaTestsPresence reports whether n is the ·effective boolean value· of an
// attribute step, its NameTest a wildcard or not.
func ctaTestsPresence(n ctaNode) bool {
	effective, is := n.(ctaEffectiveBoolean)
	if !is {
		return false
	}
	_, isAttribute := effective.operand.(ctaAttr)
	return isAttribute
}

// ctaNegates reports whether n is an fn:not call or a comparison by `!=`.
func ctaNegates(n ctaNode) bool {
	switch n := n.(type) {
	case ctaNot:
		return true
	case ctaCompare:
		return n.op == ctaNotEqual
	}
	return false
}
