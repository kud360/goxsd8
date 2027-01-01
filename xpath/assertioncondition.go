package xpath

import (
	"math/big"
	"slices"

	"github.com/kud360/goxsd8/xsd"
)

// This file reads a compiled assertion {test} as a conjunction of conditions
// on E's attributes, on how many element children of a name E has and on their
// typed values, which package codegen renders as Go, on the terms
// facetcondition.go reads an assertions facet's: it exports the conditions and
// never the compiled tree. An attribute or a child may be absent, over which a
// comparison is false (xpath20.md §3.5.1, §3.5.2) and fn:not of it true, so
// fn:not is [AssertionCondition.Negated] and never the complementary
// [Comparator].

// Conditions reads t as a conjunction, every member of which must hold; the
// second result is zero exactly when t was read, and otherwise says what it
// holds that was not. r must be the resolver t was compiled under. Its consumer
// is codegen, whose fast functions run no XPath.
//
// t is read where it is one of these forms, op being a general or a value
// comparison operator, or an `and`, an `or`, an fn:not or an `if` over them, nested
// to any depth. Each member of a top-level `and` is a condition of its own; `p or
// q` is an [AssertionDisjunction]; any other `and` is the negation of the
// disjunction of its members' negations; and `if (p) then q else r` is an
// [AssertionConditional]:
//
//   - `@a`, `exists(@a)` or, as its negation, `empty(@a)`, an
//     [AttributePresence];
//   - `@x op n` or `@x mod m op n`, x being or deriving from xs:integer, m and
//     n IntegerLiterals and m not zero, an [AttributeInteger];
//   - `@s = 'lit'` or `@s eq 'lit'`, the {primitive type definition} of s being
//     xs:string or xs:anyURI, an [AttributeText];
//   - `@x op @y`, both being or deriving from xs:integer, an [AttributePair];
//   - `a`, `exists(a)` or, as its negation, `empty(a)`, `count(a) op n` or
//     `count(a) mod m op n`, a [ChildCount], a being a child element step of a
//     QName, `./a` too, and m and n as above;
//   - `a op n` or `a mod m op n`, a a child element step whose children's typed
//     value is or derives from xs:integer, m and n as above, a [ChildInteger];
//   - `a = 'lit'` or `a eq 'lit'`, a a child element step whose children's typed
//     value is of a type as s's above, a [ChildText];
//   - `a = b`, a and b each a child element step whose children's typed value is
//     or derives from xs:integer, and the two of one name or not, a [ChildPair];
//   - `@x op count(a)` or `count(a) op @x`, x and a as above, an
//     [AttributeChildCount];
//   - `true()` or, as its negation, `false()`, an [AssertionTruth].
func (t AssertionTest) Conditions(r xsd.TypeResolver) ([]AssertionCondition, AssertionUnread) {
	if t.root == nil {
		return nil, AssertionOther
	}
	is := ctaAssertionSubjects{integer: ctaIntegerSubject(r), text: ctaStringSubject(r)}
	conditions, read := ctaConditions(t.root, is.condition)
	if read {
		return conditions, 0
	}
	return nil, ctaAssertionUnread(is.unread(t.root, nil))
}

// AssertionCondition is one member of the conjunction [AssertionTest.Conditions]
// reads: a form, or its negation.
type AssertionCondition struct {
	negated bool
	form    AssertionForm
}

// Negated reports whether the condition holds exactly where its form is false,
// over an absent attribute and over no child of the name too. Where the form
// raises an error, so does the condition, negated or not, and does not hold.
func (c AssertionCondition) Negated() bool { return c.negated }

// Form is the form, without the negation.
func (c AssertionCondition) Form() AssertionForm { return c.form }

// AssertionForm is what an [AssertionCondition] tests: an [AttributePresence],
// an [AttributeInteger], an [AttributeText], an [AttributePair], a [ChildCount],
// an [AttributeChildCount], a [ChildInteger], a [ChildText], a [ChildPair], an
// [AssertionTruth], an [AssertionDisjunction] or an [AssertionConditional],
// sealed. Over E's attributes and element children a form is true, is false or
// raises an error, of which its arm's doc says when; one that says nothing of an
// error raises none. The value of an attribute or of a child is its typed value,
// and an attribute a {value constraint} supplies is no absent one
// ([TypedAttributes]).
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

// ChildInteger holds where the value of one of E's element children of one
// ·expanded name· satisfies an [IntegerCondition], a ·nilled· child having no
// value. Where it is [ChildInteger.Single], it raises over two or more values.
type ChildInteger struct {
	name   xsd.QName
	single bool
	of     IntegerCondition
}

// Name is the children's ·expanded name·, as [ChildCount.Name] is.
func (c ChildInteger) Name() xsd.QName { return c.name }

// Single reports whether the {test} takes at most one value of the children: of
// a value comparison (xpath20.md §3.5.1) and of any comparison over `mod`,
// whose operands are each at most one item (§3.4).
func (c ChildInteger) Single() bool { return c.single }

// Of is the condition, its x one child's value.
func (c ChildInteger) Of() IntegerCondition { return c.of }

// ChildText holds where the value of one of E's element children of one
// ·expanded name· is the operand, code point by code point. A ·nilled· child and
// two or more values are to it as to a [ChildInteger].
type ChildText struct {
	name    xsd.QName
	single  bool
	operand string
}

// Name is the children's ·expanded name·, as [ChildCount.Name] is.
func (c ChildText) Name() xsd.QName { return c.name }

// Single reports whether the {test} takes at most one value of the children, as
// `eq` does and `=` does not.
func (c ChildText) Single() bool { return c.single }

// Operand is the string the StringLiteral denotes.
func (c ChildText) Operand() string { return c.operand }

// ChildPair holds where the value of one of E's element children of the left
// ·expanded name· equals that of one of the right, as integers: the general
// comparison `=` (xpath20.md §3.5.2), over any number of children a side. A
// ·nilled· child has no value, and with no value on a side it is false.
type ChildPair struct{ left, right xsd.QName }

// Left is the ·expanded name· of the children on the operator's left, as
// [ChildCount.Name] is.
func (p ChildPair) Left() xsd.QName { return p.left }

// Right is the ·expanded name· of the children on the operator's right, as
// [ChildCount.Name] is.
func (p ChildPair) Right() xsd.QName { return p.right }

// AssertionTruth is true of every E: fn:true's value (xpath-functions.md §9.1.1),
// whose negation is fn:false's (§9.1.2).
type AssertionTruth struct{}

// AssertionDisjunction is true where one of its members holds, else raises where
// one of them does, else is false.
type AssertionDisjunction struct{ members []AssertionCondition }

// Members is a copy of the two or more members, in written order.
func (d AssertionDisjunction) Members() []AssertionCondition { return slices.Clone(d.members) }

// AssertionConditional is its Then where its Test holds and its Else where its
// Test is false, each whether true, false or raising an error, and raises where
// its Test does (xpath20.md §3.8). An error in the branch not selected is none of
// its own.
type AssertionConditional struct{ test, then, otherwise AssertionCondition }

// Test is the condition that selects the branch.
func (c AssertionConditional) Test() AssertionCondition { return c.test }

// Then is the branch selected where Test holds.
func (c AssertionConditional) Then() AssertionCondition { return c.then }

// Else is the branch selected where Test is false.
func (c AssertionConditional) Else() AssertionCondition { return c.otherwise }

func (AttributePresence) assertionForm()    {}
func (AttributeInteger) assertionForm()     {}
func (AttributeText) assertionForm()        {}
func (AttributePair) assertionForm()        {}
func (ChildCount) assertionForm()           {}
func (AttributeChildCount) assertionForm()  {}
func (ChildInteger) assertionForm()         {}
func (ChildText) assertionForm()            {}
func (ChildPair) assertionForm()            {}
func (AssertionTruth) assertionForm()       {}
func (AssertionDisjunction) assertionForm() {}
func (AssertionConditional) assertionForm() {}

// AssertionUnread is why an [AssertionTest] was not read as conditions: the
// first of its constants, in their order, that describes a member in no form
// [AssertionTest.Conditions] reads, a member being the {test} itself or, at any
// depth, an operand of its `and`, `or`, fn:not and `if`, the test of an `if` and
// both its branches being its operands, and none of the four itself, whatever
// else that member and the others hold. A comparison by an operator that
// does not compare its operands' types, `a = 5` over an xs:string child a, and a
// path from the document root raise an error whatever their operands hold, and
// the member is described as though it held none of those operands. The zero
// AssertionUnread is a {test} that was read.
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
	// reads: fn:in-scope-prefixes, the context item, a constant on a
	// comparison's left, a comparison of an attribute whose type is no integer
	// type, an untyped one's among them, but the equality of an [AttributeText],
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

// ctaAssertionSubjects is the types whose values [AssertionTest.Conditions]'
// forms compare: integer, ctaIntegerSubject's, and text, ctaStringSubject's.
type ctaAssertionSubjects struct{ integer, text ctaSubject }

// condition reads x, no ctaNot, as [AssertionTest.Conditions] states, under
// negated: an `or` as the disjunction of its operands, an `and` as the negation
// of the disjunction of its operands' negations, an `if` by conditional, and any
// other x by member.
func (is ctaAssertionSubjects) condition(x ctaExpr, negated bool) (AssertionCondition, bool) {
	switch x := x.(type) {
	case ctaOr:
		return is.disjunction(x.operands, false, negated)
	case ctaAnd:
		return is.disjunction(x.operands, true, !negated)
	case ctaIf:
		return is.conditional(x, negated)
	}
	return is.member(x, negated)
}

// disjunction reads operands, each negated where complemented, as an
// [AssertionDisjunction] under negated, ok false where condition reads one of
// them false.
func (is ctaAssertionSubjects) disjunction(operands []ctaExpr, complemented, negated bool) (condition AssertionCondition, ok bool) {
	members := make([]AssertionCondition, len(operands))
	for i, o := range operands {
		m, read := is.condition(ctaUnderNot(o, complemented))
		if !read {
			return AssertionCondition{}, false
		}
		members[i] = m
	}
	return AssertionCondition{negated: negated, form: AssertionDisjunction{members}}, true
}

// conditional reads x as an [AssertionConditional] under negated, ok false where
// condition reads its test or one of its branches false.
func (is ctaAssertionSubjects) conditional(x ctaIf, negated bool) (condition AssertionCondition, ok bool) {
	test, testRead := is.condition(ctaUnderNot(x.test, false))
	then, thenRead := is.condition(ctaUnderNot(x.then, false))
	otherwise, otherwiseRead := is.condition(ctaUnderNot(x.otherwise, false))
	if !testRead || !thenRead || !otherwiseRead {
		return AssertionCondition{}, false
	}
	return AssertionCondition{negated: negated, form: AssertionConditional{test: test, then: then, otherwise: otherwise}}, true
}

// unread appends to into each operand of x, at any depth of ctaAnd, ctaOr, ctaNot
// and ctaIf and in written order, that member does not read, x itself where it is
// none of the four.
func (is ctaAssertionSubjects) unread(x ctaExpr, into []ctaExpr) []ctaExpr {
	var operands []ctaExpr
	switch x := x.(type) {
	case ctaNot:
		return is.unread(x.operand, into)
	case ctaAnd:
		operands = x.operands
	case ctaOr:
		operands = x.operands
	case ctaIf:
		operands = []ctaExpr{x.test, x.then, x.otherwise}
	default:
		if _, read := is.member(x, false); read {
			return into
		}
		return append(into, x)
	}
	for _, o := range operands {
		into = is.unread(o, into)
	}
	return into
}

// member reads x, no ctaNot, ctaAnd, ctaOr or ctaIf, as one of
// [AssertionTest.Conditions]' forms under negated.
func (is ctaAssertionSubjects) member(x ctaExpr, negated bool) (AssertionCondition, bool) {
	if effective, isValue := x.(ctaEffectiveBoolean); isValue {
		if truth, constant := ctaBooleanConstant(effective.operand); constant {
			return AssertionCondition{negated: negated == truth, form: AssertionTruth{}}, true
		}
		return ctaPresenceCondition(effective.operand, negated)
	}
	op, left, right, compares := ctaComparisonOf(x)
	if !compares {
		return AssertionCondition{}, false
	}
	_, single := x.(ctaValueCompare)
	var form func(IntegerCondition) AssertionForm
	integer, read := ctaIntegerCondition(x, false, func(v ctaValue) bool {
		if name, isInteger := is.integer.attribute(v); isInteger {
			form = func(of IntegerCondition) AssertionForm { return AttributeInteger{name: name, of: of} }
			return true
		}
		if name, isInteger := is.integer.child(v); isInteger {
			// `mod` is defined over one item a side (xpath20.md §3.4), whatever
			// the comparison.
			form = func(of IntegerCondition) AssertionForm {
				return ChildInteger{name: name, single: single || of.modulus != nil, of: of}
			}
			return true
		}
		name, isCount := ctaChildCount(v)
		form = func(of IntegerCondition) AssertionForm { return ChildCount{name: name, of: of} }
		return isCount
	})
	if read {
		return AssertionCondition{negated: negated, form: form(integer)}, true
	}
	if operand, constant := ctaStringConstant(right); constant {
		text, read := is.equality(op, left, operand, single)
		return AssertionCondition{negated: negated, form: text}, read
	}
	if l, r, areChildren := is.integer.children(left, right); areChildren {
		return AssertionCondition{negated: negated, form: ChildPair{left: l, right: r}}, op == ctaEqual && !single
	}
	pair, read := is.integer.pair(Comparator{op}, left, right)
	return AssertionCondition{negated: negated, form: pair}, read
}

// equality reads the comparison by op of left with the StringLiteral denoting
// operand, a value comparison where single, as an [AttributeText] or a
// [ChildText]. An attribute step selects one item at most, so of it the two kinds
// of comparison are one.
func (is ctaAssertionSubjects) equality(op ctaComparator, left ctaValue, operand string, single bool) (AssertionForm, bool) {
	if op != ctaEqual {
		return nil, false
	}
	if name, isText := is.text.attribute(left); isText {
		return AttributeText{name: name, operand: operand}, true
	}
	name, isText := is.text.child(left)
	return ChildText{name: name, single: single, operand: operand}, isText
}

// children is the ·expanded names· of the children left and right read, ok true
// where each is what child admits.
func (is ctaSubject) children(left, right ctaValue) (l, r xsd.QName, ok bool) {
	l, leftChild := is.child(left)
	r, rightChild := is.child(right)
	return l, r, leftChild && rightChild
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

// child is the ·expanded name· of the children v reads, ok true where v is a
// child element step of a type is admits.
func (is ctaSubject) child(v ctaValue) (name xsd.QName, ok bool) {
	step, isTyped := v.(ctaTypedChild)
	if !isTyped || !is(step.st) {
		return xsd.QName{}, false
	}
	return step.name, true
}

// ctaBooleanConstant is the value of v where v is a call to fn:true or fn:false.
func ctaBooleanConstant(v ctaValue) (truth, ok bool) {
	literal, isLiteral := v.(ctaLiteral)
	return literal.text == "true", isLiteral && literal.st.Name() == ctaBuiltin("boolean")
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
