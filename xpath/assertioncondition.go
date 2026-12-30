package xpath

import (
	"math/big"
	"slices"

	"github.com/kud360/goxsd8/xsd"
)

// This file reads a compiled assertion {test} as a conjunction of conditions
// on E's attributes and on how many element children of a name E has, which
// package codegen renders as Go, on the terms facetcondition.go reads an
// assertions facet's: it exports the conditions and never the compiled tree. An
// attribute may be absent, over which a comparison is false (xpath20.md §3.5.1,
// §3.5.2) and fn:not of it true, so fn:not is [AssertionCondition.Negated] and
// never the complementary [Comparator].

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
//   - `@x op @y`, both being or deriving from xs:integer, an [AttributePair];
//   - `a`, `exists(a)` or, as its negation, `empty(a)`, `count(a) op n` or
//     `count(a) mod m op n`, a [ChildCount], a being a child element step of a
//     QName, `./a` too, and m and n as above;
//   - `@x op count(a)` or `count(a) op @x`, x and a as above, an
//     [AttributeChildCount].
func (t AssertionTest) Conditions(r xsd.TypeResolver) ([]AssertionCondition, AssertionUnread) {
	if t.root == nil {
		return nil, AssertionOther
	}
	member := ctaIntegerSubject(r).assertionCondition
	conditions, read := ctaConditions(t.root, member)
	if read {
		return conditions, 0
	}
	var unread []ctaExpr
	for _, x := range ctaConjuncts(t.root, nil) {
		if _, read := ctaConditions(x, member); !read {
			unread = append(unread, x)
		}
	}
	return nil, ctaAssertionUnread(unread)
}

// AssertionCondition is one member of the conjunction [AssertionTest.Conditions]
// reads: a form, or its negation.
type AssertionCondition struct {
	negated bool
	form    AssertionForm
}

// Negated reports whether the condition holds exactly where its form does not,
// over an absent attribute and over no child of the name too.
func (c AssertionCondition) Negated() bool { return c.negated }

// Form is the form, without the negation.
func (c AssertionCondition) Form() AssertionForm { return c.form }

// AssertionForm is what an [AssertionCondition] tests: an [AttributePresence],
// an [AttributeInteger], an [AttributePair], a [ChildCount] or an
// [AttributeChildCount], sealed. Each is TOTAL over E's attributes and element
// children: it is true or false, raises nothing, and is false over an absent
// attribute it reads. An attribute a {value constraint} supplies is no absent
// one ([TypedAttributes]).
type AssertionForm interface{ assertionForm() }

// AttributePresence holds where E has the attribute, whatever its value, the
// empty string too: the ·effective boolean value· of a sequence whose first
// item is a node (xpath20.md §2.4.3 rule 2), and fn:exists (xpath-functions.md
// §15.1.5). It is a [CTACondition] too.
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

// ChildCount holds where the number of E's element children of one ·expanded
// name· satisfies an [IntegerCondition], a ·nilled· child counted and no child's
// value read (xpath-functions.md §15.4.1). That E has such a child at all is the
// condition that the number is above 0.
type ChildCount struct {
	name xsd.QName
	of   IntegerCondition
}

// Name is the children's ·expanded name·, an unprefixed one in the {test}'s own
// {default namespace}.
func (c ChildCount) Name() xsd.QName { return c.name }

// Of is the condition, its x the number.
func (c ChildCount) Of() IntegerCondition { return c.of }

// AttributeChildCount holds where E has the attribute and its value compares so
// with the number of E's element children of one ·expanded name·, counted as a
// [ChildCount] counts them.
type AttributeChildCount struct {
	attribute, child xsd.QName
	op               Comparator
}

// Attribute is the attribute's ·expanded name·.
func (c AttributeChildCount) Attribute() xsd.QName { return c.attribute }

// Child is the children's ·expanded name·, as [ChildCount.Name] is.
func (c AttributeChildCount) Child() xsd.QName { return c.child }

// Comparator is the operator with the attribute's value on its left: the
// {test}'s own of `@x op count(a)`, and of `count(a) op @x` the one that holds
// of the two operands exchanged.
func (c AttributeChildCount) Comparator() Comparator { return c.op }

func (AttributePresence) assertionForm()   {}
func (AttributeInteger) assertionForm()    {}
func (AttributePair) assertionForm()       {}
func (ChildCount) assertionForm()          {}
func (AttributeChildCount) assertionForm() {}

// AssertionUnread is why an [AssertionTest] was not read as conditions: the
// first of its constants, in their order, that describes a member of the
// conjunction in no form [AssertionTest.Conditions] reads, whatever else that
// member and the others hold. A comparison by an operator that does not compare
// its operands' types, `a = 5` over an xs:string child a, and a path from the
// document root raise an error whatever their operands hold, and the member is
// described as though it held none of those operands. The zero AssertionUnread
// is a {test} that was read.
type AssertionUnread uint8

const (
	// AssertionCurrentDate is a member calling fn:current-date.
	AssertionCurrentDate AssertionUnread = iota + 1
	// AssertionSubtree is a member counting nodes, E's attributes among them, or
	// reading an element below E: its value, an attribute of it, or whether
	// there is one.
	AssertionSubtree
	// AssertionValue is a member reading a `$value` of simple content.
	AssertionValue
	// AssertionOther is every other member in no form [AssertionTest.Conditions]
	// reads: fn:in-scope-prefixes, the context item, `or`, fn:not over a
	// conjunction, a constant on a comparison's left, a comparison of an
	// attribute whose type is no integer type, an untyped one's among them,
	// `$value` of any other content, a path from the document root, and a
	// comparison by an operator that does not compare its operands' types.
	AssertionOther
)

// ctaAssertionUnread is the [AssertionUnread] of a compiled {test} whose members
// [AssertionTest.Conditions] does not read are unread.
func ctaAssertionUnread(unread []ctaExpr) AssertionUnread {
	holds := func(is func(ctaNode) bool) bool {
		return slices.ContainsFunc(unread, func(x ctaExpr) bool { return ctaHolds(x, is) })
	}
	switch {
	case holds(func(n ctaNode) bool { _, is := n.(ctaCurrentDate); return is }):
		return AssertionCurrentDate
	case holds(ctaReadsSubtree):
		return AssertionSubtree
	case holds(ctaReadsBoundValue):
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
	var form func(IntegerCondition) AssertionForm
	integer, read := ctaIntegerCondition(x, false, func(v ctaValue) bool {
		if name, isInteger := is.attribute(v); isInteger {
			form = func(of IntegerCondition) AssertionForm { return AttributeInteger{name: name, of: of} }
			return true
		}
		name, isCount := ctaChildCount(v)
		form = func(of IntegerCondition) AssertionForm { return ChildCount{name: name, of: of} }
		return isCount
	})
	if read {
		return AssertionCondition{negated: negated, form: form(integer)}, true
	}
	op, left, right, compares := ctaComparisonOf(x)
	if !compares {
		return AssertionCondition{}, false
	}
	pair, read := is.pair(Comparator{op}, left, right)
	return AssertionCondition{negated: negated, form: pair}, read
}

// pair reads the comparison by op of two operands neither of which is a
// constant, as an [AttributePair] or an [AttributeChildCount].
func (is ctaSubject) pair(op Comparator, left, right ctaValue) (AssertionForm, bool) {
	l, leftInteger := is.attribute(left)
	r, rightInteger := is.attribute(right)
	if leftInteger && rightInteger {
		return AttributePair{left: l, right: r, op: op}, true
	}
	if leftInteger {
		child, isCount := ctaChildCount(right)
		return AttributeChildCount{attribute: l, child: child, op: op}, isCount
	}
	child, isCount := ctaChildCount(left)
	return AttributeChildCount{attribute: r, child: child, op: op.mirrored()}, rightInteger && isCount
}

// ctaChildCount is the ·expanded name· of the children v counts, ok true where v
// is fn:count over a child element step.
func ctaChildCount(v ctaValue) (name xsd.QName, ok bool) {
	count, isCount := v.(ctaCount)
	if !isCount {
		return xsd.QName{}, false
	}
	path, isPath := count.arg.(ctaCountPath)
	return path.name, isPath && path.axis == ctaCountChildren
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
// attribute step or a child element step or fn:exists or fn:empty over one, as
// an [AttributePresence] or a [ChildCount] above 0, under negated.
func ctaPresenceCondition(v ctaValue, negated bool) (AssertionCondition, bool) {
	if call, isCall := v.(ctaPresence); isCall {
		v, negated = call.operand, negated != (call.op == ctaEmptyTest)
	}
	if step, isStep := v.(ctaSelectedElements); isStep && step.path.axis == ctaCountChildren {
		some := IntegerCondition{op: Comparator{ctaGreater}, operand: new(big.Int)}
		return AssertionCondition{negated: negated, form: ChildCount{name: step.path.name, of: some}}, true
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
