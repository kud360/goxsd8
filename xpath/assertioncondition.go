package xpath

import "github.com/kud360/goxsd8/xsd"

// This file reads a compiled assertion {test} as a conjunction of conditions
// on E's attributes, which package codegen renders as Go, on the terms
// facetcondition.go reads an assertions facet's: it exports the conditions and
// never the compiled tree. An attribute may be absent, over which a comparison
// is false (xpath20.md §3.5.1, §3.5.2) and fn:not of it true, so fn:not is
// [AssertionCondition.Negated] and never the complementary [Comparator].

// Conditions reads t as a conjunction, every member of which must hold; the
// second result is zero exactly when t was read, and otherwise says what it
// holds that was not. r must be the resolver t was compiled under. Its consumer
// is codegen, whose fast functions run no XPath.
//
// t is read where it is a conjunction by `and`, nested or parenthesized, of
// members each of which is one of these forms, op being a general or a value
// comparison operator, or fn:not over one, at any depth:
//
//   - `@a`, `exists(@a)` or, as its negation, `empty(@a)`, an
//     [AttributePresence];
//   - `@x op n` or `@x mod m op n`, x being or deriving from xs:integer, m and
//     n IntegerLiterals and m not zero, an [AttributeInteger];
//   - `@x op @y`, both being or deriving from xs:integer, an [AttributePair].
func (t AssertionTest) Conditions(r xsd.TypeResolver) ([]AssertionCondition, AssertionUnread) {
	if t.root == nil {
		return nil, AssertionOther
	}
	conditions, read := ctaConditions(t.root, ctaIntegerSubject(r).assertionCondition)
	if !read {
		return nil, ctaAssertionUnread(t.root)
	}
	return conditions, 0
}

// AssertionCondition is one member of the conjunction [AssertionTest.Conditions]
// reads: a form, or its negation.
type AssertionCondition struct {
	negated bool
	form    AssertionForm
}

// Negated reports whether the condition holds exactly where its form does not,
// over an absent attribute too.
func (c AssertionCondition) Negated() bool { return c.negated }

// Form is the form, without the negation.
func (c AssertionCondition) Form() AssertionForm { return c.form }

// AssertionForm is what an [AssertionCondition] tests: an [AttributePresence],
// an [AttributeInteger] or an [AttributePair], sealed. Each is TOTAL over E's
// attributes: it is true or false, raises nothing, and is false over an absent
// attribute it reads. An attribute a {value constraint} supplies is no absent
// one ([TypedAttributes]).
type AssertionForm interface{ assertionForm() }

// AttributePresence holds where E has the attribute, whatever its value: the
// ·effective boolean value· of a sequence whose first item is a node
// (xpath20.md §2.4.3 rule 2), and fn:exists (xpath-functions.md §15.1.5).
type AttributePresence struct{ name xsd.QName }

// Name is the attribute's ·expanded name·.
func (p AttributePresence) Name() xsd.QName { return p.name }

// AttributeInteger holds where E has the attribute and its value satisfies an
// [IntegerCondition].
type AttributeInteger struct {
	name xsd.QName
	of   IntegerCondition
}

// Name is the attribute's ·expanded name·.
func (i AttributeInteger) Name() xsd.QName { return i.name }

// Of is the condition, its x the attribute's value.
func (i AttributeInteger) Of() IntegerCondition { return i.of }

// AttributePair holds where E has both attributes and the value of the left
// one compares so with that of the right, as integers.
type AttributePair struct {
	left, right xsd.QName
	op          Comparator
}

// Left is the ·expanded name· of the attribute on the operator's left.
func (p AttributePair) Left() xsd.QName { return p.left }

// Right is the ·expanded name· of the attribute on the operator's right.
func (p AttributePair) Right() xsd.QName { return p.right }

// Comparator is the operator, as the {test} writes it.
func (p AttributePair) Comparator() Comparator { return p.op }

func (AttributePresence) assertionForm() {}
func (AttributeInteger) assertionForm()  {}
func (AttributePair) assertionForm()     {}

// AssertionUnread is why an [AssertionTest] was not read as conditions: the
// first of its constants, in their order, that describes the {test}, whatever
// else it holds. A comparison by an operator that does not compare its
// operands' types, `a = 5` over an xs:string child a, and a path from the
// document root raise an error whatever their operands hold, and the {test} is
// described as though it held none of those operands. The zero AssertionUnread
// is a {test} that was read.
type AssertionUnread uint8

const (
	// AssertionCurrentDate is a {test} calling fn:current-date.
	AssertionCurrentDate AssertionUnread = iota + 1
	// AssertionSubtree is a {test} counting nodes, E's attributes among them, or
	// reading an element below E: its value, an attribute of it, or whether
	// there is one.
	AssertionSubtree
	// AssertionValue is a {test} reading a `$value` of simple content.
	AssertionValue
	// AssertionOther is every other {test} in no form [AssertionTest.Conditions]
	// reads: fn:in-scope-prefixes, the context item, `or`, fn:not over a
	// conjunction, a constant on a comparison's left, a comparison of an
	// attribute whose type is no integer type, an untyped one's among them,
	// `$value` of any other content, a path from the document root, and a
	// comparison by an operator that does not compare its operands' types.
	AssertionOther
)

// ctaAssertionUnread is the [AssertionUnread] of the compiled {test} root, one
// [AssertionTest.Conditions] does not read.
func ctaAssertionUnread(root ctaNode) AssertionUnread {
	switch {
	case ctaHolds(root, func(n ctaNode) bool { _, is := n.(ctaCurrentDate); return is }):
		return AssertionCurrentDate
	case ctaHolds(root, ctaReadsSubtree):
		return AssertionSubtree
	case ctaHolds(root, ctaReadsBoundValue):
		return AssertionValue
	}
	return AssertionOther
}

// ctaReadsSubtree reports whether n itself, and no operand of it, counts nodes
// or reads an element below E: every key a [Tally] counts or collects under,
// ctaQuantified, whose keys are no operands, and the nodes read off
// [ChildElements]. An arm whose operand is one of these answers by it:
// ctaSelectedElements by its path, ctaChildAt and ctaQuantifiedChildren by
// their typed step.
func ctaReadsSubtree(n ctaNode) bool {
	switch n.(type) {
	case ctaKey, ctaQuantified, ctaTypedChild, ctaUntypedChild, ctaMatchingChildren:
		return true
	}
	return false
}

// ctaReadsBoundValue reports whether n itself is a `$value` whose value the
// evaluation's [ValueBinding] carries. ctaEmptyValue is none: it stands for an
// `()` and a comment step too.
func ctaReadsBoundValue(n ctaNode) bool {
	switch n.(type) {
	case ctaValueVar, ctaUntypedValue:
		return true
	}
	return false
}

// assertionCondition reads x, no ctaNot, as one of [AssertionTest.Conditions]'
// forms under negated, is being ctaIntegerSubject's.
func (is ctaSubject) assertionCondition(x ctaExpr, negated bool) (AssertionCondition, bool) {
	if effective, isValue := x.(ctaEffectiveBoolean); isValue {
		return ctaPresenceCondition(effective.operand, negated)
	}
	var name xsd.QName
	integer, read := ctaIntegerCondition(x, false, func(v ctaValue) bool {
		attribute, isInteger := is.attribute(v)
		name = attribute
		return isInteger
	})
	if read {
		return AssertionCondition{negated: negated, form: AttributeInteger{name: name, of: integer}}, true
	}
	op, l, r, compares := ctaComparisonOf(x)
	if !compares {
		return AssertionCondition{}, false
	}
	left, leftInteger := is.attribute(l)
	right, rightInteger := is.attribute(r)
	if !leftInteger || !rightInteger {
		return AssertionCondition{}, false
	}
	return AssertionCondition{negated: negated, form: AttributePair{left: left, right: right, op: Comparator{op}}}, true
}

// attribute is the ·expanded name· of the attribute v reads, ok true where v is
// an attribute step of a type is admits.
func (is ctaSubject) attribute(v ctaValue) (name xsd.QName, ok bool) {
	step, isTyped := v.(ctaTypedAttr)
	if !isTyped || !is(step.st) {
		return xsd.QName{}, false
	}
	return step.name, true
}

// ctaPresenceCondition reads the operand v of an ·effective boolean value·, an
// attribute step or fn:exists or fn:empty over one, as an [AttributePresence]
// under negated.
func ctaPresenceCondition(v ctaValue, negated bool) (AssertionCondition, bool) {
	if call, isCall := v.(ctaPresence); isCall {
		v, negated = call.operand, negated != (call.op == ctaEmptyTest)
	}
	name, isAttribute := ctaOwnAttribute(v)
	if !isAttribute {
		return AssertionCondition{}, false
	}
	return AssertionCondition{negated: negated, form: AttributePresence{name: name}}, true
}

// ctaOwnAttribute is the ·expanded name· of the attribute v reads where v is an
// attribute step of an exact name, typed or not.
func ctaOwnAttribute(v ctaValue) (name xsd.QName, ok bool) {
	switch step := v.(type) {
	case ctaTypedAttr:
		return step.name, true
	case ctaAttr:
		exact, isExact := step.test.(ctaExactName)
		return exact.name, isExact
	}
	return xsd.QName{}, false
}
