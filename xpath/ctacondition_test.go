package xpath

import (
	"errors"
	"math/big"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
)

// ccReading decides a [CTACondition] by the contract of its accessors, lookup
// answering the [normalized value] of the attribute of a name. raise is the
// answer of an arm that raises, ctaError but in the control that reads a raise
// otherwise, and empties is true in the control that reads a cast without `?` as
// one with it.
type ccReading struct {
	t       *testing.T
	lookup  func(xsd.QName) (string, bool)
	raise   ctaAnswer
	empties bool
}

// cast maps the attribute's value to the builtin local, by its canonical form,
// present false where there is no attribute and ok false where that raises.
func (r ccReading) cast(c AttributeCast, local string) (canonical string, present, ok bool) {
	lexical, present := r.lookup(c.Name())
	if !present {
		return "", false, c.AllowsEmpty() || r.empties
	}
	st, _ := seededTypes.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: local})
	v, err := value.ValidateLexical(backend(), seededTypes, st.(*xsd.SimpleType), lexical, nil, ctaAssertionsDeclined{})
	if err != nil {
		return "", true, false
	}
	return v.(value.Canonical).Canonical(), true, true
}

// integer is the integer an xs:int's canonical form is.
func (r ccReading) integer(canonical string) *big.Int {
	n, isInteger := new(big.Int).SetString(canonical, 10)
	if !isInteger {
		r.t.Fatalf("the canonical form %q of an xs:int is no integer", canonical)
	}
	return n
}

// float is the xs:double value lexical, a canonical form or a numeral, is of.
func (r ccReading) float(lexical string) float64 {
	f, err := strconv.ParseFloat(lexical, 64)
	if err != nil && !errors.Is(err, strconv.ErrRange) {
		r.t.Fatalf("the lexical %q of an xs:double: %v", lexical, err)
	}
	return f
}

// ccCompares applies the Go operator op spells to l and r.
func ccCompares[T int | float64](op Comparator, l, r T) ctaAnswer {
	return ctaAnswerOf(map[string]bool{"==": l == r, "!=": l != r, "<": l < r, "<=": l <= r, ">": l > r, ">=": l >= r}[op.String()])
}

func (r ccReading) holds(c CTACondition) ctaAnswer {
	r.t.Helper()
	switch c := c.(type) {
	case AttributePresence:
		_, present := r.lookup(c.Name())
		return ctaAnswerOf(present)
	case AttributeText:
		v, present := r.lookup(c.Name())
		return ctaAnswerOf(present && v == c.Operand())
	case AttributeNumber:
		v, present, ok := r.cast(AttributeCast{name: c.Name(), allowsEmpty: true}, "double")
		if !ok {
			return r.raise
		}
		if !present {
			return ctaFalse
		}
		return ccCompares(c.Comparator(), r.float(v), r.float(c.Operand()))
	case BooleanCast:
		v, _, ok := r.cast(c.Cast(), "boolean")
		if !ok {
			return r.raise
		}
		return ctaAnswerOf(v == "true")
	case IntCast:
		v, present, ok := r.cast(c.Cast(), "int")
		if !ok {
			return r.raise
		}
		if _, computes := c.Of().Modulus(); computes {
			r.t.Fatalf("an IntCast's condition has a modulus")
		}
		if !present {
			return ctaFalse
		}
		return ccCompares(c.Of().Comparator(), r.integer(v).Cmp(c.Of().Operand()), 0)
	case IntCastPair:
		left, hasLeft, leftOK := r.cast(c.Left(), "int")
		right, hasRight, rightOK := r.cast(c.Right(), "int")
		if !leftOK || !rightOK {
			return r.raise
		}
		if !hasLeft || !hasRight {
			return ctaFalse
		}
		return ccCompares(c.Comparator(), r.integer(left).Cmp(r.integer(right)), 0)
	case CTANegation:
		return r.holds(c.Of()).negated()
	case CTAConjunction:
		return r.junction(c.Members(), ctaTrue)
	case CTADisjunction:
		return r.junction(c.Members(), ctaFalse)
	}
	r.t.Fatalf("CTACondition %T is none of its arms", c)
	return ctaFalse
}

// junction is unit where every member answers it, and otherwise what a member
// that answers neither it nor ctaError does, or ctaError where none does.
func (r ccReading) junction(members []CTACondition, unit ctaAnswer) ctaAnswer {
	answer := unit
	for _, m := range members {
		got := r.holds(m)
		if got == unit.negated() {
			return got
		}
		if got == ctaError {
			answer = ctaError
		}
	}
	return answer
}

// ccForm is one of the forms [CTATest.Condition] reads, by its place in
// ccForms.
type ccForm int

// ccForms spells a {test} of each form over the attributes a and b, op a
// general comparison operator.
var ccForms = []func(rng *rand.Rand, a, b, op string) string{
	func(_ *rand.Rand, a, _, _ string) string { return a },
	func(rng *rand.Rand, a, _, _ string) string { return a + fcPick(rng, " = ", " != ") + ccString(rng) },
	func(rng *rand.Rand, a, _, op string) string { return a + op + ccNumber(rng) },
	func(rng *rand.Rand, a, _, op string) string { return ccNumber(rng) + op + a },
	func(rng *rand.Rand, a, _, _ string) string { return ccCast(rng, a, "boolean") },
	func(rng *rand.Rand, a, _, _ string) string { return ccCast(rng, a, "int") },
	func(rng *rand.Rand, a, _, op string) string { return ccCast(rng, a, "int") + op + ccInteger(rng) },
	func(rng *rand.Rand, a, _, op string) string { return ccInteger(rng) + op + ccCast(rng, a, "int") },
	func(rng *rand.Rand, a, b, op string) string {
		return ccCast(rng, a, "int") + op + ccCast(rng, b, "int")
	},
}

func ccString(rng *rand.Rand) string {
	return "'" + fcPick(rng, "", "x", " x ", "it''s", "true", "1") + "'"
}

func ccInteger(rng *rand.Rand) string {
	return fcPick(rng, "0", "1", "01", "2", "10", "2147483648", "123456789012345678901234567890123")
}

func ccNumber(rng *rand.Rand) string {
	return fcPick(rng, ccInteger(rng), "1.0", "5.", ".5", "1e0", "1e400", "1E-400", "9007199254740992", "9007199254740993")
}

// ccCast spells a cast of a to the builtin local, in each of the three
// spellings.
func ccCast(rng *rand.Rand, a, local string) string {
	return fcPick(rng, "xs:"+local+"("+a+")", a+" cast as xs:"+local, a+" cast as xs:"+local+"?")
}

// ccMember is a {test} of one form, or, one time in twelve, one no
// [CTACondition] reads, form then -1.
func ccMember(rng *rand.Rand) (test string, form ccForm) {
	a, b := fcPick(rng, "@a", "@b", "attribute::c", "@p:a"), fcPick(rng, "@a", "@b", "attribute::c", "@p:a")
	op := fcPick(rng, " = ", " != ", " < ", " <= ", " > ", " >= ")
	if rng.IntN(12) == 0 {
		return fcPick(rng, "'x' = "+a, a+" < 'x'", a+op+b, "@*", "@* = 'x'", "xs:long("+a+") = 1", "xs:int("+a+")"+op+b), -1
	}
	form = ccForm(rng.IntN(len(ccForms)))
	return ccForms[form](rng, a, b, op), form
}

// ccTest is a random {test}: a member, whose form it hands to of, or an fn:not
// of a smaller one, or an and or an or of two or three, parenthesized or not.
func ccTest(rng *rand.Rand, depth int, of func(ccForm)) string {
	if depth == 0 || rng.IntN(4) == 0 {
		test, form := ccMember(rng)
		of(form)
		return test
	}
	if rng.IntN(3) == 0 {
		return "not(" + ccTest(rng, depth-1, of) + ")"
	}
	operands := make([]string, 2+rng.IntN(2))
	for i := range operands {
		operands[i] = ccTest(rng, depth-1, of)
		if rng.IntN(3) > 0 {
			operands[i] = "(" + operands[i] + ")"
		}
	}
	return strings.Join(operands, fcPick(rng, " and ", " or "))
}

// Condition decides as [CTATest.Evaluate]: over 5000 random {test}s, each one
// read holds exactly where Evaluate answers true over the attributes
// key-cta-ta-select clause 1.1 gives its instance, E's own and each inherited
// one no own one has the name of. The condition is asked of the two lists one
// behind the other, the first of a name taken, as codegen's rendering asks it.
// Each {test} is read exactly where every member of it is of one of ccForms,
// and each form is of a floor of the {test}s read. Four controls count the
// evaluations they decide otherwise: one reads an absent attribute as the empty
// string, one takes the inherited one of a name ahead of E's own, one reads what
// raises as false, so as true under an fn:not, and one reads a cast without `?`
// as one with it, over an absent attribute as the empty sequence.
func TestConditionAgreesWithEvaluate(t *testing.T) {
	rng := rand.New(rand.NewPCG(5026, 1))
	names := []xsd.QName{uq("a"), uq("b"), uq("c"), {Space: "urn:p", Local: "a"}}
	attributes := func() []ctaAttribute {
		var attrs []ctaAttribute
		for _, n := range names {
			if rng.IntN(5) < 2 {
				attrs = append(attrs, ctaAttribute{n, fcPick(rng, "", "x", " x ", "it's", "true", " false ", "0", "1", " 1.0 ", "1e0", "01", "2", "9", "10", "+5", "-0", "NaN", "INF", "-INF", "0x1p0", "1_0", "infinity", "2147483647", "2147483648", "9007199254740993", "9007199254740994", "1e400")})
			}
		}
		return attrs
	}
	find := func(attrs []ctaAttribute, name xsd.QName) (string, bool) {
		i := slices.IndexFunc(attrs, func(a ctaAttribute) bool { return a.name == name })
		if i < 0 {
			return "", false
		}
		return attrs[i].lexical, true
	}
	var read, unread, held, failed, emptied, outranked, unraised, allowed int
	forms := make([]int, len(ccForms))
	for range 5000 {
		var of []ccForm
		expr := ccTest(rng, 3, func(f ccForm) { of = append(of, f) })
		test, declined := CompileCTATest(ctaExprRecord(expr, "", "p", "urn:p", "xs", xsd.XMLSchemaNS), seededTypes)
		if declined != nil {
			t.Fatalf("CompileCTATest(%q) declined: %s", expr, declined)
		}
		condition, why := test.Condition()
		if (why == 0) != (condition != nil) || (why != 0) != slices.Contains(of, -1) {
			t.Fatalf("%s: condition %v, CTAUnread %d, forms %v", expr, condition, why, of)
		}
		if why != 0 {
			unread++
			continue
		}
		read++
		for _, f := range of {
			forms[f]++
		}
		for range 5 {
			own, inherited := attributes(), attributes()
			instance := slices.Clone(own)
			for _, a := range inherited {
				if _, shadowed := find(own, a.name); !shadowed {
					instance = append(instance, a)
				}
			}
			want := test.Evaluate(backend(), seededTypes, ctaAttrs(instance...))
			reading := ccReading{t: t, lookup: func(n xsd.QName) (string, bool) { return find(slices.Concat(own, inherited), n) }, raise: ctaError}
			if got := reading.holds(condition); (got == ctaTrue) != want {
				t.Fatalf("%s over own %v, inherited %v: the condition answers %d, Evaluate %t", expr, own, inherited, got, want)
			}
			differs := func(count *int, edit func(*ccReading)) {
				control := reading
				edit(&control)
				if want != (control.holds(condition) == ctaTrue) {
					*count++
				}
			}
			differs(&emptied, func(r *ccReading) {
				r.lookup = func(n xsd.QName) (string, bool) { v, _ := find(instance, n); return v, true }
			})
			differs(&outranked, func(r *ccReading) {
				r.lookup = func(n xsd.QName) (string, bool) { return find(slices.Concat(inherited, own), n) }
			})
			differs(&unraised, func(r *ccReading) { r.raise = ctaFalse })
			differs(&allowed, func(r *ccReading) { r.empties = true })
			if want {
				held++
				continue
			}
			failed++
		}
	}
	t.Logf("%d {test}s read, by form %v, %d unread; %d evaluations held, %d failed; the empty-string control differs on %d, the inherited-first one on %d, that of a raise as false on %d, that of a cast without ? as with it on %d", read, forms, unread, held, failed, emptied, outranked, unraised, allowed)
	if read < 2000 || slices.Min(forms) < 500 || unread < 500 || held < 2000 || failed < 5000 || emptied < 1000 || outranked < 300 || unraised < 1000 || allowed < 200 {
		t.Errorf("%d {test}s read, by form %v, %d unread, %d evaluations held, %d failed, %d, %d, %d and %d differences of the controls: a part of the differential is all but empty", read, forms, unread, held, failed, emptied, outranked, unraised, allowed)
	}
}

// ccRender spells c through every accessor of the exported types.
func ccRender(t *testing.T, c CTACondition) string {
	t.Helper()
	join := func(members []CTACondition, op string) string {
		spelled := make([]string, len(members))
		for i, m := range members {
			spelled[i] = ccRender(t, m)
		}
		return "(" + strings.Join(spelled, op) + ")"
	}
	cast := func(c AttributeCast) string {
		if c.AllowsEmpty() {
			return c.Name().String() + "?"
		}
		return c.Name().String()
	}
	switch c := c.(type) {
	case AttributePresence:
		return c.Name().String()
	case AttributeText:
		return c.Name().String() + "=" + c.Operand()
	case AttributeNumber:
		return c.Name().String() + c.Comparator().String() + c.Operand()
	case BooleanCast:
		return "boolean(" + cast(c.Cast()) + ")"
	case IntCast:
		return "int(" + cast(c.Cast()) + ")" + c.Of().Comparator().String() + c.Of().Operand().String()
	case IntCastPair:
		return "int(" + cast(c.Left()) + ")" + c.Comparator().String() + "int(" + cast(c.Right()) + ")"
	case CTANegation:
		return "not " + ccRender(t, c.Of())
	case CTAConjunction:
		return join(c.Members(), " and ")
	case CTADisjunction:
		return join(c.Members(), " or ")
	}
	t.Fatalf("CTACondition %T is none of its arms", c)
	return ""
}

// The members are read in written order, each junction nested as written, and
// the slice Members answers is a copy.
func TestConditionReadsInOrder(t *testing.T) {
	compiled := func(expr string) CTATest {
		test, declined := CompileCTATest(ctaExprRecord(expr, "", "xsi", xsd.XMLSchemaInstanceNS, "xs", xsd.XMLSchemaNS), seededTypes)
		if declined != nil {
			t.Fatalf("CompileCTATest(%q) declined: %s", expr, declined)
		}
		return test
	}
	for _, tc := range []struct{ test, want string }{
		{"@a = 'x'", "a=x"},
		{"(@a = 'it''s')", "a=it's"},
		{"@a = ''", "a="},
		{"@b = '2' or @a = '1' and @c = '3' or @a = '4'", "(b=2 or (a=1 and c=3) or a=4)"},
		{"(@b = '2' or @a = '1') and @c = '3'", "((b=2 or a=1) and c=3)"},
		{"@a", "a"},
		{"@a != 'x'", "(a and not a=x)"},
		{"not(@a != 'x')", "not (a and not a=x)"},
		{"@a = 1", "a==1"},
		{"@a != 01.50", "a!=01.50"},
		{"@a < 5.", "a<5."},
		{"1e400 < @a", "a>1e400"},
		{"1 >= @a", "a<=1"},
		{"not(@a = 1)", "not a==1"},
		{"xs:boolean(@a)", "boolean(a?)"},
		{"@a cast as xs:boolean?", "boolean(a?)"},
		{"@a cast as xs:boolean", "boolean(a)"},
		{"xs:int(@a)", "int(a?)!=0"},
		{"@a cast as xs:int", "int(a)!=0"},
		{"xs:int(@a) <= 012", "int(a?)<=12"},
		{"2 < @a cast as xs:int", "int(a)>2"},
		{"xs:int(@a) >= @b cast as xs:int", "int(a?)>=int(b)"},
		{"@a = 1 and not(@b or @c = 'x')", "(a==1 and not (b or c=x))"},
		{"@xsi:noNamespaceSchemaLocation = 'x'", xsd.QName{Space: xsd.XMLSchemaInstanceNS, Local: "noNamespaceSchemaLocation"}.String() + "=x"},
	} {
		c, unread := compiled(tc.test).Condition()
		if unread != 0 {
			t.Errorf("%s: CTAUnread %d", tc.test, unread)
			continue
		}
		if got := ccRender(t, c); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.test, got, tc.want)
		}
	}
	for _, expr := range []string{"@a = '1' and @b = '2'", "@a = '1' or @b = '2'", "@a != '1'"} {
		c, _ := compiled(expr).Condition()
		junction, isJunction := c.(interface{ Members() []CTACondition })
		if !isJunction {
			t.Fatalf("%s: a %T", expr, c)
		}
		junction.Members()[0] = nil
		if junction.Members()[0] == nil {
			t.Errorf("%s: Members answers the junction's own slice", expr)
		}
	}
}

// Each unread {test} answers the first [CTAUnread] that describes it, in the
// constants' order, which the rows of two reasons pin, and one unread member
// leaves the whole {test} unread.
func TestCTAUnread(t *testing.T) {
	for _, tc := range []struct {
		test string
		want CTAUnread
	}{
		{"@a = 'x' and (@b = 'y' or @a = 'z')", 0},

		{"xs:long(@a) = 1", CTACast},
		{"xs:long(@a) = xs:long(@b)", CTACast},
		{"@a cast as xs:double", CTACast},
		{"xs:string(@a) = 'x'", CTACast},
		{"xs:boolean(@a) = xs:boolean(@b)", CTACast},
		{"xs:int(@a) = @b", CTACast},
		{"@b = xs:int(@a)", CTACast},
		{"xs:int(@a) = 1.5", CTACast},
		{"xs:int(@a) = 1e0", CTACast},
		{"1.5 = xs:int(@a)", CTACast},
		{"xs:int(@a) = xs:long(@b)", CTACast},
		{"xs:int('1') = 1", CTACast},
		{"xs:int(@*) = 1", CTACast},
		{"@* cast as xs:boolean", CTACast},
		{"@a = @b and xs:int(@a) = 1", CTACast},

		{"@*", CTAOther},
		{"@* = 1", CTAOther},
		{"1 = @*", CTAOther},
		{"@p:* = 1", CTAOther},
		{"1", CTAOther},
		{"1 = 1", CTAOther},
		{"1 < 'x'", CTAOther},
		{"not('x' = @a)", CTAOther},
		{"@a and @a = @b", CTAOther},
		{"'x' = @a and @b != 'y'", CTAOther},
		{"'x' != @a", CTAOther},
		{"'x' = @a", CTAOther},
		{"@a = @b", CTAOther},
		{"@* = 'x'", CTAOther},
		{"@a < 'x'", CTAOther},
		{"'x' = 'x'", CTAOther},
		{"'x'", CTAOther},
		{"1 = 'x'", CTAOther},
		{"1 != 'x'", CTAOther},
		{"xs:boolean(@a) = 'x'", CTAOther},
		{"xs:boolean(@a) = 1", CTAOther},
		{"xs:int(@a) = 'x'", CTAOther},
		{"xs:duration(@a) < xs:duration(@b)", CTAOther},
		{"@a = 'x' and 'x'", CTAOther},
		{"@a = 'x' or 'x' = @a", CTAOther},
	} {
		test, declined := CompileCTATest(ctaExprRecord(tc.test, "", "xs", xsd.XMLSchemaNS, "p", "urn:p"), seededTypes)
		if declined != nil {
			t.Errorf("CompileCTATest(%q) declined: %s", tc.test, declined)
			continue
		}
		condition, got := test.Condition()
		if got != tc.want || (got == 0) != (condition != nil) {
			t.Errorf("%s: condition %v, CTAUnread %d, want %d", tc.test, condition, got, tc.want)
		}
	}
	if condition, got := (CTATest{}).Condition(); condition != nil || got != CTAOther {
		t.Errorf("the zero CTATest: %v, CTAUnread %d, want none, %d", condition, got, CTAOther)
	}
}
