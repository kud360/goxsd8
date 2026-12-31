package xpath

import (
	"math/big"
	"slices"

	"github.com/kud360/goxsd8/xsd"
)

// This file reads a compiled Type Alternative {test} as a tree of conditions
// on E's attributes, which package codegen renders as Go, on the terms
// facetcondition.go reads an assertions facet's: it exports the conditions and
// never the compiled tree. The attributes are untyped (ctaAttr), so what a
// condition compares is an attribute's [normalized value] itself, or what a
// builtin datatype maps that to, never a value of its declared type.

// Condition reads t as a condition that holds exactly where [CTATest.Evaluate]
// answers true; the second result is zero exactly when t was read, and
// otherwise says what it holds that was not. Its consumer is codegen, whose
// fast functions run no XPath. Where the condition raises an error it does not
// hold, and [CTATest.Evaluate]'s doc says what the {test} is then.
//
// t is read where it is one of these forms, parenthesized or not, op being a
// general comparison operator and `cast(@a)` any of `xs:T(@a)`,
// `@a cast as xs:T?` and `@a cast as xs:T`, or an `and`, an `or` or an fn:not
// over them, nested to any depth, a [CTAConjunction], a [CTADisjunction] or a
// [CTANegation]:
//
//   - `@a`, an [AttributePresence];
//   - `@a = 'lit'`, an [AttributeText], and `@a != 'lit'`, the conjunction of
//     the presence and the negation of that;
//   - `@a op n` or `n op @a`, n a NumericLiteral, an [AttributeNumber];
//   - `cast(@a)` alone, T being boolean, a [BooleanCast];
//   - `cast(@a)` alone, `cast(@a) op n` or `n op cast(@a)`, T being int and n
//     an IntegerLiteral, an [IntCast];
//   - `cast(@a) op cast(@b)`, T being int in both, an [IntCastPair].
//
// The zero CTATest answers [CTAOther].
func (t CTATest) Condition() (CTACondition, CTAUnread) {
	if t.root == nil {
		return nil, CTAOther
	}
	condition, read := ctaConditionOf(t.root)
	if !read {
		if ctaHolds(t.root, func(n ctaNode) bool { _, is := n.(ctaCast); return is }) {
			return nil, CTACast
		}
		return nil, CTAOther
	}
	return condition, 0
}

// CTACondition is what [CTATest.Condition] reads a {test} as: an
// [AttributePresence], an [AttributeText], an [AttributeNumber], a
// [BooleanCast], an [IntCast], an [IntCastPair], a [CTAConjunction], a
// [CTADisjunction] or a [CTANegation], sealed. Over any attributes a condition
// is true, is false or raises an error, of which its arm's doc says when; one
// that says nothing of an error raises none. E's attributes are, to every arm,
// its [attributes] and, of each name none of those has, its [inherited
// attributes] (key-cta-ta-select clause 1.1), each read by its [normalized
// value], no whiteSpace of its declared type applied.
type CTACondition interface{ ctaCondition() }

// AttributeText holds where E has the attribute and its value is the operand,
// code point by code point. It is false of an absent attribute, whatever the
// operand. It is an [AssertionForm] too, and each of the two sums says what an
// attribute's value is to it.
type AttributeText struct {
	name    xsd.QName
	operand string
}

// Name is the attribute's ·expanded name·.
func (a AttributeText) Name() xsd.QName { return a.name }

// Operand is the string the StringLiteral denotes.
func (a AttributeText) Operand() string { return a.operand }

// AttributeNumber compares the attribute's value, cast to xs:double, with a
// numeral (xpath20.md §3.5.2). It is false of an absent attribute, and raises
// where the value is not in xs:double's lexical space, its whiteSpace
// collapsed.
type AttributeNumber struct {
	name    xsd.QName
	op      Comparator
	operand string
}

// Name is the attribute's ·expanded name·.
func (n AttributeNumber) Name() xsd.QName { return n.name }

// Comparator is the operator with the attribute's value on its left, exchanged
// where the {test} writes the numeral there. It holds of the two xs:double
// values themselves and not, as [Comparator.String] says of an integer's, of a
// three-way comparison of them, since NaN has none with any value.
func (n AttributeNumber) Comparator() Comparator { return n.op }

// Operand is the numeral as the {test} writes it, a lexical of xs:double,
// whose value there is the one compared, whichever kind of NumericLiteral it
// is: xs:double's lexical mapping is the reader's to apply.
func (n AttributeNumber) Operand() string { return n.operand }

// AttributeCast is a cast of an attribute's value to the builtin datatype the
// condition holding it names, on that datatype's lexical mapping, its
// whiteSpace collapsed. It raises where the value is not in that lexical space.
// It is an operand, and no condition of its own.
type AttributeCast struct {
	name        xsd.QName
	allowsEmpty bool
}

// Name is the attribute's ·expanded name·.
func (c AttributeCast) Name() xsd.QName { return c.name }

// AllowsEmpty reports whether the cast of an absent attribute is the empty
// sequence, as a constructor function call's and a `cast as xs:T?`'s is, over
// which the condition holding the cast is false. Where it is not allowed, a
// `cast as xs:T`'s, an absent attribute raises (xpath20.md §3.10.2).
func (c AttributeCast) AllowsEmpty() bool { return c.allowsEmpty }

// BooleanCast holds where the attribute's value, cast to xs:boolean, is true.
// It raises where the cast does.
type BooleanCast struct{ cast AttributeCast }

// Cast is the cast, to xs:boolean.
func (b BooleanCast) Cast() AttributeCast { return b.cast }

// IntCast holds where the attribute's value, cast to xs:int, satisfies an
// [IntegerCondition]. It raises where the cast does.
type IntCast struct {
	cast AttributeCast
	of   IntegerCondition
}

// Cast is the cast, to xs:int.
func (i IntCast) Cast() AttributeCast { return i.cast }

// Of is the condition, its x what the cast gives and its modulus none.
func (i IntCast) Of() IntegerCondition { return i.of }

// IntCastPair holds where the values of two attributes, or of one twice, each
// cast to xs:int, compare so. It raises where either cast does, whatever the
// other gives.
type IntCastPair struct {
	left, right AttributeCast
	op          Comparator
}

// Left is the cast, to xs:int, on the operator's left.
func (p IntCastPair) Left() AttributeCast { return p.left }

// Right is the cast, to xs:int, on the operator's right.
func (p IntCastPair) Right() AttributeCast { return p.right }

// Comparator is the operator, as the {test} writes it.
func (p IntCastPair) Comparator() Comparator { return p.op }

// CTAConjunction is false where one of its members is, else raises where one
// of them does, else is true.
type CTAConjunction struct{ members []CTACondition }

// Members is a copy of the two or more members, in written order, but for the
// presence ahead of the negation in what a `!=` is read as.
func (c CTAConjunction) Members() []CTACondition { return slices.Clone(c.members) }

// CTADisjunction is true where one of its members is, else raises where one of
// them does, else is false.
type CTADisjunction struct{ members []CTACondition }

// Members is a copy of the two or more members, in written order.
func (d CTADisjunction) Members() []CTACondition { return slices.Clone(d.members) }

// CTANegation holds where the condition it is of is false, and raises where
// that one does.
type CTANegation struct{ of CTACondition }

// Of is the condition negated.
func (n CTANegation) Of() CTACondition { return n.of }

func (AttributePresence) ctaCondition() {}
func (AttributeText) ctaCondition()     {}
func (AttributeNumber) ctaCondition()   {}
func (BooleanCast) ctaCondition()       {}
func (IntCast) ctaCondition()           {}
func (IntCastPair) ctaCondition()       {}
func (CTAConjunction) ctaCondition()    {}
func (CTADisjunction) ctaCondition()    {}
func (CTANegation) ctaCondition()       {}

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
	// CTAOther is every other {test} in no form [CTATest.Condition] reads: a
	// StringLiteral on a comparison's left or on both its sides, or in a
	// comparison by an operator but `=` and `!=`, a comparison of two attributes
	// or of two NumericLiterals, a wildcard NameTest, a Literal alone and a
	// comparison by an operator that does not compare its operands' types.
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
	case ctaNot:
		of, read := ctaConditionOf(x.operand)
		return CTANegation{of}, read
	case ctaCompare:
		return ctaComparisonCondition(x)
	case ctaEffectiveBoolean:
		return ctaTruthCondition(x.operand)
	}
	return nil, false
}

// ctaComparisonCondition reads x as [CTATest.Condition] states of a comparison.
func ctaComparisonCondition(x ctaCompare) (condition CTACondition, ok bool) {
	op := Comparator{x.op}
	if left, isInt := ctaAttributeCast(x.left, "int"); isInt {
		if right, isPair := ctaAttributeCast(x.right, "int"); isPair {
			return IntCastPair{left: left, right: right, op: op}, true
		}
		operand, constant := ctaIntegerConstant(x.right)
		return IntCast{cast: left, of: IntegerCondition{op: op, operand: operand}}, constant
	}
	if right, isInt := ctaAttributeCast(x.right, "int"); isInt {
		operand, constant := ctaIntegerConstant(x.left)
		return IntCast{cast: right, of: IntegerCondition{op: op.mirrored(), operand: operand}}, constant
	}
	if name, isAttribute := ctaOwnAttribute(x.right); isAttribute {
		operand, constant := ctaNumericConstant(x.left)
		return AttributeNumber{name: name, op: op.mirrored(), operand: operand}, constant
	}
	name, isAttribute := ctaOwnAttribute(x.left)
	if !isAttribute {
		return nil, false
	}
	// Of an untyped attribute the comparison type is xs:double against a
	// NumericLiteral and xs:string against a StringLiteral (xpath20.md §3.5.2).
	if operand, constant := ctaNumericConstant(x.right); constant {
		return AttributeNumber{name: name, op: op, operand: operand}, true
	}
	operand, constant := ctaStringConstant(x.right)
	text := AttributeText{name: name, operand: operand}
	switch {
	case !constant:
		return nil, false
	case x.op == ctaEqual:
		return text, true
	case x.op == ctaNotEqual:
		// `!=` is false of an absent attribute, and fn:not of `=` true.
		return CTAConjunction{[]CTACondition{AttributePresence{name}, CTANegation{text}}}, true
	}
	return nil, false
}

// ctaTruthCondition reads the ·effective boolean value· of v as
// [CTATest.Condition] states of an operand alone (xpath20.md §2.4.3).
func ctaTruthCondition(v ctaValue) (condition CTACondition, ok bool) {
	if name, isAttribute := ctaOwnAttribute(v); isAttribute {
		return AttributePresence{name}, true
	}
	if cast, isBoolean := ctaAttributeCast(v, "boolean"); isBoolean {
		return BooleanCast{cast}, true
	}
	cast, isInt := ctaAttributeCast(v, "int")
	return IntCast{cast: cast, of: IntegerCondition{op: Comparator{ctaNotEqual}, operand: new(big.Int)}}, isInt
}

// ctaAttributeCast reads v where it is a cast of an attribute step of an exact
// name to the builtin datatype of the local name target.
func ctaAttributeCast(v ctaValue, target string) (AttributeCast, bool) {
	cast, isCast := v.(ctaCast)
	if !isCast || cast.target.Name() != ctaBuiltin(target) {
		return AttributeCast{}, false
	}
	name, isAttribute := ctaOwnAttribute(cast.operand)
	return AttributeCast{name: name, allowsEmpty: cast.allowsEmpty}, isAttribute
}

// ctaNumericConstant is the numeral v writes where it is a NumericLiteral: a
// literal that is no StringLiteral, since a Type Alternative's {test} calls no
// constant function (ctaTypeAlternativeFacade.callsLibrary).
func ctaNumericConstant(v ctaValue) (string, bool) {
	literal, isLiteral := v.(ctaLiteral)
	return literal.text, isLiteral && literal.st.Name() != ctaBuiltin("string")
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
