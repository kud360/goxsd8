package xpath

import (
	"math/big"

	"github.com/kud360/goxsd8/xsd"
)

// This file reads an assertions facet's {test}, compiled as [FacetAssertions]
// compiles it, as a conjunction of comparisons of `$value` with constants,
// which package codegen renders as Go. It exports those comparisons and never
// the compiled tree. Every condition here is TOTAL: it raises no dynamic or
// type error over any value of the type it was read for, so fn:not is the
// complementary comparison, the order of the conjuncts is unobservable and
// Go's && is xpath20.md §3.6's `and`. A form that can raise is left unread.

// StringFacetConditions reads test, a {test} of an assertions facet of st, a
// type whose {primitive type definition} is xs:string or xs:anyURI, as a
// conjunction, every member of which must hold; the second result is zero
// exactly when the {test} was read, and otherwise says what it holds that was
// not. It compiles test under r as [FacetAssertions] does, so no {test} that
// evaluator declines is read. Its consumer is codegen, whose fast functions
// run no XPath.
//
// A {test} is read where it is a conjunction by `and`, nested or
// parenthesized, of members each of which is one of these forms, m and n being
// IntegerLiterals, m not zero, and op a general or a value comparison
// operator, or fn:not over one, at any depth:
//
//   - `string-length($value) op n` or `string-length($value) mod m op n`, a
//     [LengthCondition];
//   - `starts-with`, `ends-with` or `contains` of `($value, 'lit')`, a
//     [MatchCondition];
//   - `$value` or `normalize-space($value)` under `=`, `!=`, `eq` or `ne`
//     against `'lit'`, a [TextCondition].
func StringFacetConditions(test xsd.XPathExpression, r xsd.TypeResolver, st *xsd.SimpleType) ([]StringCondition, FacetUnread) {
	return ctaFacetConditions(test, r, st, ctaStringSubject(r).stringCondition)
}

// IntegerFacetConditions reads test, a {test} of an assertions facet of st, a
// type that is or derives from xs:integer, on [StringFacetConditions]' terms,
// its forms being `$value op n` and `$value mod m op n`.
func IntegerFacetConditions(test xsd.XPathExpression, r xsd.TypeResolver, st *xsd.SimpleType) ([]IntegerCondition, FacetUnread) {
	is := ctaIntegerSubject(r)
	return ctaFacetConditions(test, r, st, func(x ctaExpr, negated bool) (IntegerCondition, bool) {
		return ctaIntegerCondition(x, negated, is.value)
	})
}

// DateFacetConditions reads test, a {test} of an assertions facet of st, a type
// whose {primitive type definition} is xs:date, on [StringFacetConditions]'
// terms, its forms being:
//
//   - `year-from-date($value) op n` or `year-from-date($value) mod m op n`, a
//     [YearCondition];
//   - `$value op xs:date('lit')` or `xs:date($value) op xs:date('lit')`, a
//     [DayCondition], whatever 'lit' is.
func DateFacetConditions(test xsd.XPathExpression, r xsd.TypeResolver, st *xsd.SimpleType) ([]DateCondition, FacetUnread) {
	is := ctaSubject(func(atom *xsd.SimpleType) bool {
		p, resolved := ctaTypes{resolver: r}.primitive(atom)
		return resolved && p.Name() == ctaBuiltin("date")
	})
	return ctaFacetConditions(test, r, st, is.dateCondition)
}

// StringCondition is one member of the conjunction [StringFacetConditions]
// reads: a [LengthCondition], a [MatchCondition] or a [TextCondition], sealed.
type StringCondition interface{ stringCondition() }

// DateCondition is one member of the conjunction [DateFacetConditions] reads: a
// [YearCondition] or a [DayCondition], sealed.
type DateCondition interface{ dateCondition() }

// IntegerCondition is `x op n` or `x mod m op n`, x being an integer the
// function or the type that answers it names, and m and n integer constants.
// It holds where the [Comparator] does of x, or of x mod m, and n.
type IntegerCondition struct {
	// modulus is nil where x itself is compared, and never zero.
	modulus *big.Int
	op      Comparator
	operand *big.Int
}

// Modulus is m, a new copy, never zero, ok true, and ok is false where x itself is
// compared. The remainder takes the sign of x (xpath-functions.md §6.2.6), as
// [big.Int.Rem]'s does and [big.Int.Mod]'s does not.
func (c IntegerCondition) Modulus() (m *big.Int, ok bool) {
	if c.modulus == nil {
		return nil, false
	}
	return new(big.Int).Set(c.modulus), true
}

// Comparator is op: with any fn:not over the comparison applied in a condition
// an assertions facet's reader answers, and as the {test} writes it in one
// [AttributeInteger.Of], [ChildCount.Of], [ChildInteger.Of] or [IntCast.Of]
// does, exchanged where the {test} of the last writes n on its left, `>` where
// the {test} asks whether there is a child and `!=` where it asks whether a cast
// is of no zero, and so writes none.
func (c IntegerCondition) Comparator() Comparator { return c.op }

// Operand is n, a new copy.
func (c IntegerCondition) Operand() *big.Int { return new(big.Int).Set(c.operand) }

// LengthCondition is an [IntegerCondition] of `string-length($value)`, the
// count of the value's Unicode code points (xpath-functions.md §7.4.4).
type LengthCondition struct{ of IntegerCondition }

// Of is the condition, its x the count.
func (c LengthCondition) Of() IntegerCondition { return c.of }

// YearCondition is an [IntegerCondition] of `year-from-date($value)`, the
// value's ·year· property, never normalized to UTC (xpath-functions.md
// §10.5.14).
type YearCondition struct{ of IntegerCondition }

// Of is the condition, its x the year.
func (c YearCondition) Of() IntegerCondition { return c.of }

// MatchCondition is a call to fn:contains, fn:starts-with or fn:ends-with over
// `$value` and a StringLiteral, matched code point by code point, which over
// two UTF-8 strings is byte by byte.
type MatchCondition struct {
	function MatchFunction
	negated  bool
	operand  string
}

// Function is the function called.
func (c MatchCondition) Function() MatchFunction { return c.function }

// Negated reports whether the condition holds where the call is false.
func (c MatchCondition) Negated() bool { return c.negated }

// Operand is the string the StringLiteral denotes.
func (c MatchCondition) Operand() string { return c.operand }

// TextCondition is the equality of `$value`, or of `normalize-space($value)`,
// with a StringLiteral, code point by code point.
type TextCondition struct {
	normalized bool
	negated    bool
	operand    string
}

// Normalized reports whether the value is compared under fn:normalize-space:
// its runs of XML 1.0 [3] S dropped at either end and folded to one #x20
// between (xpath-functions.md §7.4.5).
func (c TextCondition) Normalized() bool { return c.normalized }

// Negated reports whether the condition holds where the two differ.
func (c TextCondition) Negated() bool { return c.negated }

// Operand is the string the StringLiteral denotes.
func (c TextCondition) Operand() string { return c.operand }

// DayCondition is a comparison of `$value` with `xs:date('lit')`: of the
// starting instants of the two on the timeline, one without a timezoneOffset
// standing at Z, the implicit timezone the package doc's Dynamic context fixes
// (xpath-functions.md §10.4). Datatypes §D.2.1's order, under which two dates
// may be incomparable, is not it. It is total only where xs:date's lexical
// mapping accepts [DayCondition.Operand], which this package does not ask and
// its caller must: where it does not, the {test} raises err:FORG0001 over every
// value and the condition never holds, negated or not.
type DayCondition struct {
	op      Comparator
	operand string
}

// Comparator is the operator, `$value`'s instant on its left, with any fn:not
// over the comparison applied.
func (c DayCondition) Comparator() Comparator { return c.op }

// Operand is the string the constant's StringLiteral denotes, before any
// whiteSpace processing.
func (c DayCondition) Operand() string { return c.operand }

func (LengthCondition) stringCondition() {}
func (MatchCondition) stringCondition()  {}
func (TextCondition) stringCondition()   {}
func (YearCondition) dateCondition()     {}
func (DayCondition) dateCondition()      {}

// Comparator is one of the six comparison operators, whether a {test} spelled
// it as a general or as a value comparison.
type Comparator struct{ op ctaComparator }

// String is the Go operator, one of ==, !=, <, <=, > and >=, that applied to
// x.Cmp(n) and 0 answers the comparison of x with n.
func (c Comparator) String() string {
	return [...]string{ctaEqual: "==", ctaNotEqual: "!=", ctaLess: "<", ctaLessEqual: "<=", ctaGreater: ">", ctaGreaterEqual: ">="}[c.op]
}

// negated is the comparator that holds exactly where c does not, over a total
// order.
func (c Comparator) negated() Comparator {
	return Comparator{[...]ctaComparator{ctaEqual: ctaNotEqual, ctaNotEqual: ctaEqual, ctaLess: ctaGreaterEqual, ctaLessEqual: ctaGreater, ctaGreater: ctaLessEqual, ctaGreaterEqual: ctaLess}[c.op]}
}

// mirrored is the comparator that holds of y and x exactly where c does of x
// and y, which is not negated's.
func (c Comparator) mirrored() Comparator {
	return Comparator{[...]ctaComparator{ctaEqual: ctaEqual, ctaNotEqual: ctaNotEqual, ctaLess: ctaGreater, ctaLessEqual: ctaGreaterEqual, ctaGreater: ctaLess, ctaGreaterEqual: ctaLessEqual}[c.op]}
}

// MatchFunction is fn:contains, fn:starts-with or fn:ends-with.
type MatchFunction struct{ op ctaMatchOp }

// String is the name of the function of Go's package strings that answers the
// call over the same two arguments: Contains, HasPrefix or HasSuffix.
func (f MatchFunction) String() string {
	return [...]string{ctaContains: "Contains", ctaStartsWith: "HasPrefix", ctaEndsWith: "HasSuffix"}[f.op]
}

// FacetUnread is why a {test} was not read as conditions: the first of its
// constants, in their order, that describes the {test}, whatever else it
// holds. The zero FacetUnread is a {test} that was read.
type FacetUnread uint8

const (
	// FacetUnevaluated is a {test} [FacetAssertions] declines.
	FacetUnevaluated FacetUnread = iota + 1
	// FacetContextItem is a {test} reading the context item, position or size,
	// all absent (cvc-assertions-valid clauses 1.2 and 1.3).
	FacetContextItem
	// FacetCurrentDate is a {test} calling fn:current-date.
	FacetCurrentDate
	// FacetCastable is a {test} holding a `castable as` expression.
	FacetCastable
	// FacetCast is a {test} holding a cast, a constructor function call or an
	// fn:string call over an operand that is no Literal.
	FacetCast
	// FacetOther is every other {test} in no form the functions here read:
	// `or`, fn:not over a conjunction, arithmetic but `mod`, a constant on a
	// comparison's left among them.
	FacetOther
)

// ctaFacetConditions compiles test and reads it as the conjunction
// [StringFacetConditions] states, each member, under the fn:not calls over it,
// by member, which reports false for one in none of its forms.
func ctaFacetConditions[C any](test xsd.XPathExpression, r xsd.TypeResolver, st *xsd.SimpleType, member func(x ctaExpr, negated bool) (C, bool)) ([]C, FacetUnread) {
	root, defect := compileCTATest(test, r, ctaFacetFacade{st: st})
	if defect.kind != ctaNoDefect {
		return nil, FacetUnevaluated
	}
	conditions, read := ctaConditions(root, member)
	if !read {
		return nil, ctaUnread(root)
	}
	return conditions, 0
}

// ctaConditions reads root as the conjunction ctaFacetConditions states, ok
// false where member reports false for one of its members.
func ctaConditions[C any](root ctaExpr, member func(x ctaExpr, negated bool) (C, bool)) (conditions []C, ok bool) {
	for _, x := range ctaConjuncts(root, nil) {
		c, read := member(ctaUnderNot(x, false))
		if !read {
			return nil, false
		}
		conditions = append(conditions, c)
	}
	return conditions, true
}

// ctaUnderNot is x with the fn:not calls over it taken off, and whether x is the
// negation of what they leave: negated, complemented once a call.
func ctaUnderNot(x ctaExpr, negated bool) (ctaExpr, bool) {
	for not, isNot := x.(ctaNot); isNot; not, isNot = x.(ctaNot) {
		x, negated = not.operand, !negated
	}
	return x, negated
}

// ctaConjuncts appends to into the members of the conjunction x is, in written
// order, a nested ctaAnd flattened, x itself where it is no ctaAnd.
func ctaConjuncts(x ctaExpr, into []ctaExpr) []ctaExpr {
	and, isAnd := x.(ctaAnd)
	if !isAnd {
		return append(into, x)
	}
	for _, o := range and.operands {
		into = ctaConjuncts(o, into)
	}
	return into
}

// ctaUnread is the [FacetUnread] of the compiled {test} root, one no reader
// here reads.
func ctaUnread(root ctaNode) FacetUnread {
	for _, form := range []struct {
		unread FacetUnread
		is     func(ctaNode) bool
	}{
		{FacetContextItem, ctaReadsAbsentFocus},
		{FacetCurrentDate, func(n ctaNode) bool { _, is := n.(ctaCurrentDate); return is }},
		{FacetCastable, func(n ctaNode) bool { _, is := n.(ctaCastable); return is }},
		{FacetCast, func(n ctaNode) bool {
			cast, is := n.(ctaCast)
			if !is {
				return false
			}
			_, constant := cast.operand.(ctaLiteral)
			return !constant
		}},
	} {
		if ctaHolds(root, form.is) {
			return form.unread
		}
	}
	return FacetOther
}

// ctaHolds reports whether is answers true for n or, at any depth, for one of
// its operands ([ctaNode].eachOperand).
func ctaHolds(n ctaNode, is func(ctaNode) bool) bool {
	if is(n) {
		return true
	}
	for o := range n.eachOperand {
		if ctaHolds(o, is) {
			return true
		}
	}
	return false
}

// ctaReadsAbsentFocus reports whether n itself, and no operand of it, raises
// err:XPDY0002: the nodes ctaFacetFacade builds for a read of the absent
// context item, position or size, and the two calls that hold ctaAbsentNode,
// which is no ctaNode, as their argument.
func ctaReadsAbsentFocus(n ctaNode) bool {
	switch n := n.(type) {
	case ctaNoContextItem, ctaNoFocus:
		return true
	case ctaNamespaceURI:
		return n.context == ctaAbsentNode{}
	case ctaPrefixMember:
		return n.context == ctaAbsentNode{}
	}
	return false
}

// ctaSubject reports whether a type is one whose values the conditions of an
// exported function here are over.
type ctaSubject func(atom *xsd.SimpleType) bool

// ctaIntegerSubject is the ctaSubject of the types that are or derive from
// xs:integer, their base chains resolved by r.
func ctaIntegerSubject(r xsd.TypeResolver) ctaSubject {
	return func(atom *xsd.SimpleType) bool {
		at, err := ctaTypes{resolver: r}.ancestor(atom, ctaBuiltin("integer"))
		return err == nil && at != nil
	}
}

// ctaStringSubject is the ctaSubject of the types whose {primitive type
// definition} is xs:string or xs:anyURI, resolved by r.
func ctaStringSubject(r xsd.TypeResolver) ctaSubject {
	return func(atom *xsd.SimpleType) bool {
		p, resolved := ctaTypes{resolver: r}.primitive(atom)
		return resolved && ctaStringLike(p)
	}
}

// value reports whether v is `$value`, one atomic value of a type is admits: a
// type each function called on it here takes, so that no such call is mistyped.
func (is ctaSubject) value(v ctaValue) bool {
	bound, isValue := v.(ctaValueVar)
	return isValue && !bound.listed && is(bound.atom)
}

// stringCondition reads x, no ctaNot, as one of [StringFacetConditions]'
// forms, under negated.
func (is ctaSubject) stringCondition(x ctaExpr, negated bool) (StringCondition, bool) {
	if effective, isValue := x.(ctaEffectiveBoolean); isValue {
		match, isMatch := effective.operand.(ctaMatch)
		if !isMatch || !is.value(match.left.operand) {
			return nil, false
		}
		operand, constant := ctaStringConstant(match.right.operand)
		if !constant {
			return nil, false
		}
		return MatchCondition{function: MatchFunction{match.op}, negated: negated, operand: operand}, true
	}
	length, read := ctaIntegerCondition(x, negated, func(v ctaValue) bool {
		call, isCall := v.(ctaUnaryString)
		return isCall && call.op == ctaStringLength && is.value(call.arg.operand)
	})
	if read {
		return LengthCondition{length}, true
	}
	op, left, right, compares := ctaComparisonOf(x)
	if !compares || op != ctaEqual && op != ctaNotEqual {
		return nil, false
	}
	operand, constant := ctaStringConstant(right)
	if !constant {
		return nil, false
	}
	call, isCall := left.(ctaUnaryString)
	normalized := isCall && call.op == ctaNormalizeSpace && is.value(call.arg.operand)
	if !normalized && !is.value(left) {
		return nil, false
	}
	return TextCondition{normalized: normalized, negated: negated != (op == ctaNotEqual), operand: operand}, true
}

// dateCondition reads x, no ctaNot, as one of [DateFacetConditions]' forms,
// under negated.
func (is ctaSubject) dateCondition(x ctaExpr, negated bool) (DateCondition, bool) {
	year, read := ctaIntegerCondition(x, negated, func(v ctaValue) bool {
		call, isCall := v.(ctaYearFromDate)
		return isCall && is.value(call.arg.operand)
	})
	if read {
		return YearCondition{year}, true
	}
	op, left, right, compares := ctaComparisonOf(x)
	if !compares {
		return nil, false
	}
	if operand, isDate := ctaDateCast(left); isDate {
		left = operand
	}
	constant, isDate := ctaDateCast(right)
	if !is.value(left) || !isDate {
		return nil, false
	}
	operand, isLiteral := ctaStringConstant(constant)
	if !isLiteral {
		return nil, false
	}
	return DayCondition{op: ctaComparatorOf(op, negated), operand: operand}, true
}

// ctaDateCast is the operand of v where v is a cast of it to xs:date.
func ctaDateCast(v ctaValue) (operand ctaValue, ok bool) {
	cast, isCast := v.(ctaCast)
	if !isCast || cast.target.Name() != ctaBuiltin("date") {
		return nil, false
	}
	return cast.operand, true
}

// ctaIntegerCondition reads x, no ctaNot, under negated, as a comparison of
// what subject admits, or of its remainder by a non-zero IntegerLiteral, with
// an IntegerLiteral.
func ctaIntegerCondition(x ctaExpr, negated bool, subject func(ctaValue) bool) (IntegerCondition, bool) {
	op, left, right, compares := ctaComparisonOf(x)
	if !compares {
		return IntegerCondition{}, false
	}
	operand, constant := ctaIntegerConstant(right)
	if !constant {
		return IntegerCondition{}, false
	}
	c := IntegerCondition{op: ctaComparatorOf(op, negated), operand: operand}
	if arith, computes := left.(ctaArith); computes {
		modulus, constant := ctaIntegerConstant(arith.right)
		if arith.op != ctaModulus || !constant || modulus.Sign() == 0 {
			return IntegerCondition{}, false
		}
		c.modulus, left = modulus, arith.left
	}
	return c, subject(left)
}

// ctaComparisonOf is the operator and the operands of x where it is a general
// or a value comparison: over two operands of exactly one item each the two
// decide alike.
func ctaComparisonOf(x ctaExpr) (op ctaComparator, left, right ctaValue, ok bool) {
	switch x := x.(type) {
	case ctaCompare:
		return x.op, x.left, x.right, true
	case ctaValueCompare:
		return x.op, x.left, x.right, true
	}
	return 0, nil, nil, false
}

// ctaComparatorOf is the [Comparator] of op, complemented where negated.
func ctaComparatorOf(op ctaComparator, negated bool) Comparator {
	c := Comparator{op}
	if negated {
		return c.negated()
	}
	return c
}

// ctaStringConstant is the string v denotes where it is a StringLiteral.
func ctaStringConstant(v ctaValue) (string, bool) {
	literal, isLiteral := v.(ctaLiteral)
	return literal.text, isLiteral && literal.st.Name() == ctaBuiltin("string")
}

// ctaIntegerConstant is the integer v denotes where it is an IntegerLiteral,
// xpath20.md [71], digits alone: a DecimalLiteral, typed xs:decimal too, holds
// a point, which SetString refuses.
func ctaIntegerConstant(v ctaValue) (*big.Int, bool) {
	literal, isLiteral := v.(ctaLiteral)
	if !isLiteral || literal.st.Name() != ctaBuiltin("decimal") {
		return nil, false
	}
	return new(big.Int).SetString(literal.text, 10)
}
