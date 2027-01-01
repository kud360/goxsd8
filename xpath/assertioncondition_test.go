package xpath

import (
	"fmt"
	"math/big"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kud360/goxsd8/xsd"
)

// acTypes are the attributes acMember's {test}s name, each of the builtin type
// it is declared with, and acLexicals the lexicals of each.
var (
	acTypes    = map[string]string{"x": "integer", "y": "integer", "i": "int", "s": "string", "b": "boolean", "u": "anySimpleType", "l": "anyURI"}
	acLexicals = map[string][]string{
		"x": {"0", "2", "3", "-3", "10", "301", "+7", "36893488147419103232"},
		"y": {"0", "2", "3", "-3", "10", "301", "+7", "36893488147419103232"},
		"i": {"0", "2", "-3", "10", "301"},
		"s": {"", "v", "0"},
		"b": {"true", "false"},
		"u": {"", "301.5", "abc"},
		"l": {"", "v", "0"},
	}
)

// acChildTypes are the element children acMember's {test}s name, each of the
// builtin type it is declared with, and acChildLexicals the lexicals of each.
var (
	acChildTypes    = map[string]string{"a": "token", "n": "integer", "o": "int", "r": "anyURI"}
	acChildLexicals = map[string][]string{
		"a": {"", "v", "0"},
		"n": {"0", "1", "2", "3", "-3", "7", "500", "36893488147419103232"},
		"o": {"0", "1", "02"},
		"r": {"", "v", "0"},
	}
)

// acTest compiles expr for an element whose attributes are acTypes' and whose
// element children are acChildTypes'.
func acTest(t *testing.T, expr string) AssertionTest {
	t.Helper()
	elems := map[xsd.QName]xsd.TypeDefinition{}
	for local, typ := range acChildTypes {
		elems[uq(local)] = asBuiltin(t, typ)
	}
	test, ok := compiledAssertionTest(CompileAssertionTest(asRecord(expr), seededTypes, asElementContent(t, false), asUses(t, acTypes), asElems(elems)))
	if !ok {
		t.Fatalf("CompileAssertionTest(%q): declined, want compiled", expr)
	}
	return test
}

// acIntegers is the values of attrs whose type is or derives from xs:integer,
// by name.
func acIntegers(attrs []asTyped) map[xsd.QName]*big.Int {
	values := make(map[xsd.QName]*big.Int, len(attrs))
	for _, a := range attrs {
		if a.typ == "integer" || a.typ == "int" {
			values[a.name], _ = new(big.Int).SetString(a.lexical, 10)
		}
	}
	return values
}

// acMisreading is a contract of the exported types a control of
// TestAssertionConditionsAgreeWithEvaluate breaks, acNone none.
type acMisreading uint8

const (
	acNone acMisreading = iota
	// acComplements takes a negated AttributeInteger over an absent attribute as
	// false, as a complemented Comparator would answer.
	acComplements
	// acSkipsNilled counts a ·nilled· child as none.
	acSkipsNilled
	// acAbsorbs takes a form that raises as false.
	acAbsorbs
	// acIgnoresSingle takes no form as Single.
	acIgnoresSingle
	// acLowers reads an AssertionConditional as `(Test and Then) or (not(Test) and
	// Else)`, which is false and raises nothing where Test raises and both branches
	// are false.
	acLowers
	// acFalls selects Else where Test raises.
	acFalls
	// acPairsFirst compares the first value alone of a ChildPair's left side.
	acPairsFirst
	acMisreadings
)

// acElement is an element E as the conditions read it: attrs, its attributes,
// and children, its element children in order, by the contract of the accessors
// but for misread.
type acElement struct {
	attrs    []asTyped
	children []asChild
	misread  acMisreading
}

// count is how many children of E of the name are counted.
func (e acElement) count(name xsd.QName) *big.Int {
	n := int64(0)
	for _, c := range e.children {
		if c.name == name && (!c.nilled || e.misread != acSkipsNilled) {
			n++
		}
	}
	return big.NewInt(n)
}

// some decides, by the contract of [ChildInteger] and [ChildText], whether is
// holds of the lexical of a child of the name that has a value.
func (e acElement) some(name xsd.QName, single bool, is func(lexical string) bool) (holds, raises bool) {
	values := 0
	for _, c := range e.children {
		if c.name == name && !c.nilled {
			values++
			holds = holds || is(c.lexical)
		}
	}
	if single && values > 1 && e.misread != acIgnoresSingle {
		return false, true
	}
	return holds, false
}

// form decides form over e: whether it holds and whether it raises, never both.
func (e acElement) form(t *testing.T, form AssertionForm) (holds, raises bool) {
	t.Helper()
	integers := acIntegers(e.attrs)
	switch form := form.(type) {
	case AttributePresence:
		return slices.ContainsFunc(e.attrs, func(a asTyped) bool { return a.name == form.Name() }), false
	case AttributeInteger:
		x, present := integers[form.Name()]
		return present && fcHolds(t, form.Of(), x), false
	case AttributeText:
		return slices.ContainsFunc(e.attrs, func(a asTyped) bool { return a.name == form.Name() && a.lexical == form.Operand() }), false
	case AttributePair:
		left, hasLeft := integers[form.Left()]
		right, hasRight := integers[form.Right()]
		return hasLeft && hasRight && fcOrder(t, form.Comparator(), left.Cmp(right)), false
	case ChildCount:
		return fcHolds(t, form.Of(), e.count(form.Name())), false
	case AttributeChildCount:
		x, present := integers[form.Attribute()]
		return present && fcOrder(t, form.Comparator(), x.Cmp(e.count(form.Child()))), false
	case ChildInteger:
		return e.some(form.Name(), form.Single(), func(lexical string) bool {
			x, _ := new(big.Int).SetString(lexical, 10)
			return fcHolds(t, form.Of(), x)
		})
	case ChildText:
		return e.some(form.Name(), form.Single(), func(lexical string) bool { return lexical == form.Operand() })
	case ChildPair:
		return e.pair(form), false
	case AssertionTruth:
		return true, false
	case AssertionConditional:
		if e.misread == acLowers {
			return e.form(t, AssertionDisjunction{[]AssertionCondition{acBoth(form.Test(), form.Then()), acBoth(acNot(form.Test()), form.Else())}})
		}
		selects, raised := e.condition(t, form.Test())
		if raised && e.misread != acFalls {
			return false, true
		}
		if selects {
			return e.condition(t, form.Then())
		}
		return e.condition(t, form.Else())
	case AssertionDisjunction:
		for _, m := range form.Members() {
			h, r := e.condition(t, m)
			holds, raises = holds || h, raises || r
		}
		return holds, raises && !holds
	}
	t.Fatalf("AssertionForm %T is none of its arms", form)
	return false, false
}

// pair decides, by the contract of [ChildPair], whether pair holds over e.
func (e acElement) pair(pair ChildPair) bool {
	compared := 0
	holds, _ := e.some(pair.Left(), false, func(left string) bool {
		compared++
		if compared > 1 && e.misread == acPairsFirst {
			return false
		}
		l, _ := new(big.Int).SetString(left, 10)
		equal, _ := e.some(pair.Right(), false, func(right string) bool {
			r, _ := new(big.Int).SetString(right, 10)
			return l.Cmp(r) == 0
		})
		return equal
	})
	return holds
}

// acNot is fn:not of c, and acBoth `p and q`, as [AssertionTest.Conditions]' doc
// states each.
func acNot(c AssertionCondition) AssertionCondition {
	return AssertionCondition{negated: !c.negated, form: c.form}
}
func acBoth(p, q AssertionCondition) AssertionCondition {
	return AssertionCondition{negated: true, form: AssertionDisjunction{[]AssertionCondition{acNot(p), acNot(q)}}}
}

// condition decides c over e, as form does its form.
func (e acElement) condition(t *testing.T, c AssertionCondition) (holds, raises bool) {
	t.Helper()
	holds, raises = e.form(t, c.Form())
	if raises && e.misread != acAbsorbs {
		return false, true
	}
	i, isInteger := c.Form().(AttributeInteger)
	if isInteger && e.misread == acComplements && acIntegers(e.attrs)[i.Name()] == nil {
		return false, false
	}
	return holds != c.Negated(), false
}

// all reports whether every one of conditions holds over e.
func (e acElement) all(t *testing.T, conditions []AssertionCondition) bool {
	t.Helper()
	return !slices.ContainsFunc(conditions, func(c AssertionCondition) bool { holds, _ := e.condition(t, c); return !holds })
}

// acMember is one member of the forms [AssertionTest.Conditions] reads or, one
// time in some, a near miss it does not.
func acMember(rng *rand.Rand) string {
	integer := func() string { return "@" + fcPick(rng, "x", "y", "i") }
	child := func() string { return fcPick(rng, "a", "./a", "n") }
	switch rng.IntN(28) {
	case 0, 1:
		a := "@" + fcPick(rng, "x", "i", "s", "b", "u")
		return fcPick(rng, a, "exists("+a+")", "empty("+a+")")
	case 2, 3:
		return integer() + " " + fcOperator(rng) + " " + integer()
	case 4:
		return fcPick(rng, "@s != '0'", "@u = '0'", "3 < @x", "a != 'v'", "a < 'v'", "'v' = a", "n > 1.5", "@x = n", "string-length(@s) < 5", "exists(@x) = true()", "count(@x) = 1", ".//a", "count(.//a) = 1", "count(a) = count(n)", "@s = count(a)", "count(a | n) = 1", "3 > count(a)", "n eq o", "n != o", "n mod 2 = o", "a = a")
	case 5, 6:
		c := child()
		return fcPick(rng, c, "exists("+c+")", "empty("+c+")")
	case 7:
		return fcInteger(rng, "count("+child()+")")
	case 8:
		return integer() + " " + fcOperator(rng) + " count(" + child() + ")"
	case 9:
		return "count(" + child() + ") " + fcOperator(rng) + " " + integer()
	case 10:
		return fcPick(rng, "@s", "@l") + " " + fcPick(rng, "=", "eq") + " " + fcPick(rng, "'v'", "'0'", "''")
	case 11, 12:
		return fcPick(rng, "a", "r") + " " + fcPick(rng, "=", "eq") + " " + fcPick(rng, "'v'", "'0'", "''")
	case 13, 14:
		return fcInteger(rng, "n")
	case 15:
		return "(" + acMember(rng) + " or " + acMember(rng) + ")"
	case 16:
		return fcPick(rng, "", "not") + "(if (" + acMember(rng) + ") then " + acMember(rng) + " else " + acMember(rng) + ")"
	case 17, 18, 19:
		return fcPick(rng, "", "not") + "(if (" + fcPick(rng, "a eq 'v'", "n gt 1", "n mod 2 = 0") + ") then " + acMember(rng) + " else " + acMember(rng) + ")"
	case 20:
		return fcPick(rng, "true()", "false()")
	case 21, 22, 23, 24, 25:
		return fcPick(rng, "n = o", "n = o", "o = n", "o = n", "n = n")
	}
	return fcInteger(rng, integer())
}

// Conditions decides as [AssertionTest.Evaluate]: over 16000 random {test}s, the
// conditions of each one read all hold exactly where Evaluate answers true,
// each attribute present two evaluations in three and E of none to seven
// children, each a, n, o or r of a value of its own, one in four ·nilled·. Each
// control reads the conditions under one acMisreading, and the evaluations it
// decides otherwise than Evaluate are counted, so that the run reaches what each
// of them breaks: fn:not of a comparison over an absent attribute (xpath20.md
// §3.5.1, §3.5.2), a ·nilled· child counted, an error raised under fn:not and
// beside `or` and `and` (§3.6), one raised at all by two values, one raised by an
// `if`'s test (§3.8), and a second value of a side compared.
func TestAssertionConditionsAgreeWithEvaluate(t *testing.T) {
	rng := rand.New(rand.NewPCG(4931, 1))
	names := []string{"x", "y", "i", "s", "b", "u", "l"}
	read, unread, held, failed := 0, 0, 0, 0
	var controls [acMisreadings]int
	for range 16000 {
		expr := fcTest(rng, 3, acMember)
		test := acTest(t, expr)
		conditions, why := test.Conditions(seededTypes)
		if (why == 0) != (len(conditions) > 0) {
			t.Fatalf("%s: %d conditions, AssertionUnread %d", expr, len(conditions), why)
		}
		if why != 0 {
			unread++
			continue
		}
		read++
		for range 5 {
			var e acElement
			for _, n := range names {
				if rng.IntN(3) > 0 {
					e.attrs = append(e.attrs, asTyped{uq(n), acTypes[n], fcPick(rng, acLexicals[n]...)})
				}
			}
			var nodes []acNode
			for range rng.IntN(8) {
				n := fcPick(rng, "a", "a", "n", "n", "o", "o", "r")
				c := asChild{name: uq(n), typ: acChildTypes[n], lexical: fcPick(rng, acChildLexicals[n]...), nilled: rng.IntN(4) == 0}
				e.children, nodes = append(e.children, c), append(nodes, acNode{path: []xsd.QName{c.name}})
			}
			want := test.Evaluate(backend(), seededTypes, asElem, asValues(t, e.attrs...), asChildren(t, e.children...), acTally(test, nodes...), ValueBinding{}, time.Time{})
			if got := e.all(t, conditions); got != want {
				t.Fatalf("%s over %v and %v: the conditions answer %t, Evaluate %t", expr, e.attrs, e.children, got, want)
			}
			for m := acNone + 1; m < acMisreadings; m++ {
				e.misread = m
				if e.all(t, conditions) != want {
					controls[m]++
				}
			}
			if want {
				held++
				continue
			}
			failed++
		}
	}
	t.Logf("%d {test}s read, %d unread; %d evaluations held, %d failed; the controls, by acMisreading, differ on %v", read, unread, held, failed, controls)
	if read < 2000 || unread < 1000 || held < 2000 || failed < 2000 || slices.Min(controls[acNone+1:]) < 100 {
		t.Errorf("%d {test}s read, %d unread, %d evaluations held, %d failed, %v differences of the controls: a part of the differential is all but empty", read, unread, held, failed, controls)
	}
}

// acRender spells conditions through every accessor of the exported types.
func acRender(t *testing.T, cs []AssertionCondition) string {
	t.Helper()
	of := func(c IntegerCondition) string {
		m, _ := c.Modulus()
		return fmt.Sprintf("mod %v %s %s", m, c.Comparator(), c.Operand())
	}
	quantified := map[bool]string{true: "the", false: "some"}
	spelled := make([]string, len(cs))
	for i, c := range cs {
		switch f := c.Form().(type) {
		case AttributePresence:
			spelled[i] = "has " + f.Name().Local
		case AttributeInteger:
			spelled[i] = f.Name().Local + " " + of(f.Of())
		case AttributeText:
			spelled[i] = fmt.Sprintf("%s is %q", f.Name().Local, f.Operand())
		case AttributePair:
			spelled[i] = fmt.Sprintf("%s %s %s", f.Left().Local, f.Comparator(), f.Right().Local)
		case ChildCount:
			spelled[i] = "count " + f.Name().Local + " " + of(f.Of())
		case AttributeChildCount:
			spelled[i] = fmt.Sprintf("%s %s count %s", f.Attribute().Local, f.Comparator(), f.Child().Local)
		case ChildInteger:
			spelled[i] = quantified[f.Single()] + " " + f.Name().Local + " " + of(f.Of())
		case ChildText:
			spelled[i] = fmt.Sprintf("%s %s is %q", quantified[f.Single()], f.Name().Local, f.Operand())
		case ChildPair:
			spelled[i] = fmt.Sprintf("some %s is some %s", f.Left().Local, f.Right().Local)
		case AssertionTruth:
			spelled[i] = "truth"
		case AssertionConditional:
			spelled[i] = "if[" + acRender(t, []AssertionCondition{f.Test(), f.Then(), f.Else()}) + "]"
		case AssertionDisjunction:
			spelled[i] = "any[" + acRender(t, f.Members()) + "]"
		default:
			t.Fatalf("AssertionForm %T is none of its arms", f)
		}
		if c.Negated() {
			spelled[i] = "not " + spelled[i]
		}
	}
	return strings.Join(spelled, "; ")
}

// The members are read in written order, a nested conjunction flattened and
// fn:not counted, the Comparator the {test}'s own under it, and an `or` and any
// other `and` as [AssertionTest.Conditions]' doc states.
func TestAssertionConditionsReadInOrder(t *testing.T) {
	for _, tc := range []struct{ test, want string }{
		{"@s and exists(@u) and (empty(@b) and not(empty(@x)))", "has s; has u; not has b; has x"},
		{"@x > 300 and not(@x gt 300) and not(not(@i mod 2 = 0))", "x mod <nil> > 300; not x mod <nil> > 300; i mod 2 == 0"},
		{"@x le @y and not(@y != @i)", "x <= y; not y != i"},
		{"a and exists(./a) and empty(a)", "count a mod <nil> > 0; count a mod <nil> > 0; not count a mod <nil> > 0"},
		{"count(a) mod 2 = 1 and not(count(./b) lt 3)", "count a mod 2 == 1; not count b mod <nil> < 3"},
		{"@x le count(a) and @x gt count(a) and not(@x = count(a))", "x <= count a; x > count a; not x == count a"},
		{"count(a) lt @x and count(a) le @x and count(a) gt @x", "x > count a; x >= count a; x < count a"},
		{"count(a) ge @x and count(a) = @x and not(count(a) != @x)", "x <= count a; x == count a; not x != count a"},
		{"@s = 'v' and not(@l eq '0')", `s is "v"; not l is "0"`},
		{"n > 1 and n gt 1 and not(n mod 2 = 0) and n mod 2 ne 0", "some n mod <nil> > 1; the n mod <nil> > 1; not the n mod 2 == 0; the n mod 2 != 0"},
		{"a = 'v' and not(r eq '')", `some a is "v"; not the r is ""`},
		{"(@x or a) and not(@y or (a or n > 1))", "any[has x; count a mod <nil> > 0]; not any[has y; any[count a mod <nil> > 0; some n mod <nil> > 1]]"},
		{"not(@x and not(a))", "any[not has x; count a mod <nil> > 0]"},
		{"(@x and @y) or @i", "any[not any[not has x; not has y]; has i]"},
		{"not(not(@x and @y))", "not any[not has x; not has y]"},
		{"n = o and not(o = n) and n = n", "some n is some o; not some o is some n; some n is some n"},
		{"true() and not(true()) and false() and not(false())", "truth; not truth; not truth; truth"},
		{"if (@x) then a else n = o", "if[has x; count a mod <nil> > 0; some n is some o]"},
		{"not(if (not(@x)) then @x and @y else if (a) then false() else not(@i))", "not if[not has x; not any[not has x; not has y]; if[count a mod <nil> > 0; not truth; not has i]]"},
	} {
		cs, unread := acTest(t, tc.test).Conditions(seededTypes)
		if got := acRender(t, cs); unread != 0 || got != tc.want {
			t.Errorf("%s: %s, AssertionUnread %d, want %s", tc.test, got, unread, tc.want)
		}
	}
}

// Each unread {test} answers the first [AssertionUnread] that describes it, in
// the constants' order, which the rows of two reasons pin, and one unread
// member leaves the whole {test} unread, described by its unread members alone,
// under `or`, fn:not and each operand of an `if` as under `and`, which the rows of
// a child read beside another member pin.
func TestAssertionUnread(t *testing.T) {
	typed, mixed, decimal := asChildTypes(t), asComplex(t, "Mixed", asElementContent(t, true)), asBuiltin(t, "decimal")
	elems := func(path []xsd.QName) (xsd.TypeDefinition, bool) {
		if slices.Equal(path, []xsd.QName{uq("m")}) {
			return mixed, true
		}
		if slices.Equal(path, []xsd.QName{uq("dec")}) {
			return decimal, true
		}
		return typed(path)
	}
	element, simple := asElementContent(t, false), xsd.SimpleContent{SimpleType: asBuiltin(t, "integer")}
	for _, tc := range []struct {
		test    string
		content xsd.ContentType
		want    AssertionUnread
	}{
		{"@x = 5", element, 0},
		{"count(a) = 1", element, 0},
		{"a", element, 0},
		{"@x = count(a)", element, 0},
		{"count(a) = 1 or a", element, 0},
		{"not(count(a) = 1 and a)", element, 0},
		{"a = 'x'", element, 0},
		{"n gt 1", element, 0},
		{"c > 1", element, 0},
		{"count(a) = 1 and @s = 'v'", element, 0},
		{"@x = 5 or @x = 6", element, 0},
		{"not(@x = 5 and @y = 6)", element, 0},
		{"@s = 'a'", element, 0},
		{"a or true()", element, 0},
		{"true()", element, 0},
		{"@x = 5 and true()", element, 0},
		{"n = c", element, 0},
		{"n = n", element, 0},
		{"if (@s eq 'v') then n = c else true()", element, 0},
		{"if (a) then (if (@x) then a else @y) else not(false())", element, 0},

		{"current-date() = current-date()", element, AssertionCurrentDate},
		{"@x = 5 and (count(a) = 1 or current-date() = current-date())", element, AssertionCurrentDate},
		{"if (a) then current-date() = current-date() else count(.//a) = 1", element, AssertionCurrentDate},

		{"count(.//a) = 1", element, AssertionSubtree},
		{"count(a | b) = 1", element, AssertionSubtree},
		{"count(a) = count(b)", element, AssertionSubtree},
		{"1 = count(a)", element, AssertionSubtree},
		{"count(a) + 1 = 2", element, AssertionSubtree},
		{"count(a) mod 0 = 1", element, AssertionSubtree},
		{"count(a)", element, AssertionSubtree},
		{"@x eq count(.//a)", element, AssertionSubtree},
		{"@s = 'v' and count(.//a) = 1", element, AssertionSubtree},
		{"@s = count(a)", element, AssertionOther},
		{"count(a[. = 'oo']) lt 2", element, AssertionSubtree},
		{"count(a[@x]) = 1", element, AssertionSubtree},
		{"count(@x) = 1", element, AssertionSubtree},
		{".//a", element, AssertionSubtree},
		{"a/b", element, AssertionSubtree},
		{"a[b]", element, AssertionSubtree},
		{"a != 'x'", element, AssertionSubtree},
		{"a < 'x'", element, AssertionSubtree},
		{"'x' = a", element, AssertionSubtree},
		{"n > 1.5", element, AssertionSubtree},
		{"dec > 1", element, AssertionSubtree},
		{"n mod 0 = 1", element, AssertionSubtree},
		{"@x = n", element, AssertionSubtree},
		{"n = @x", element, AssertionSubtree},
		{"n eq c", element, AssertionSubtree},
		{"n != c", element, AssertionSubtree},
		{"n < c", element, AssertionSubtree},
		{"n mod 2 = c", element, AssertionSubtree},
		{"n = c mod 2", element, AssertionSubtree},
		{"n = dec", element, AssertionSubtree},
		{"a = a", element, AssertionSubtree},
		{"if (count(.//a) = 1) then true() else false()", element, AssertionSubtree},
		{"if (. = 'a') then n != c else a", element, AssertionSubtree},
		{"if (a) then a else count(.//a) = 1", element, AssertionSubtree},
		{"string-length(a) < 5", element, AssertionSubtree},
		{"(a or @s = 'q') and not(count(.//a) = 1)", element, AssertionSubtree},
		{"m = 'x'", element, AssertionSubtree},
		{"data(a[1]) instance of xs:string", element, AssertionSubtree},
		{"every $v in a satisfies $v/@x", element, AssertionSubtree},
		{"every $v in a satisfies $v = 'x'", element, AssertionSubtree},

		{"$value gt 5", simple, AssertionValue},
		{"count(a) = 1 and $value = 1", simple, AssertionValue},
		{"count($value) = 1", simple, AssertionValue},
		{"@x = 5 and $value", simple, AssertionValue},
		{"$value = 1", xsd.SimpleContent{SimpleType: asBuiltin(t, "anySimpleType")}, AssertionValue},

		{"$value = 5", element, AssertionOther},
		{"empty(.//comment())", element, AssertionOther},
		{"/a", element, AssertionOther},
		{"a = 5", element, AssertionOther},
		{"xs:duration(a) lt xs:duration(a)", element, AssertionOther},
		{"current-date() = 5", element, AssertionOther},
		{"count(a) = 'x'", element, AssertionOther},
		{"count(/a) = 1", element, AssertionOther},
		{"$value = 'x'", simple, AssertionOther},
		{"a = 5 and count(a) = 1", element, AssertionOther},
		{"count(a) = 1 or @u > 3", element, AssertionOther},
		{"a or . = 'a'", element, AssertionOther},
		{"if (a) then . = 'a' else n = c", element, AssertionOther},
		{"if (. = 'a') then true() else n = c", element, AssertionOther},
		{"if (a) then true() else 5", element, AssertionOther},
		{"in-scope-prefixes(.) = 'a'", element, AssertionOther},
		{". = 'a'", element, AssertionOther},
		{"5 = @x", element, AssertionOther},
		{"@x < 5.0", element, AssertionOther},
		{"@x mod 0 = 1", element, AssertionOther},
		{"@x + 1 = 3", element, AssertionOther},
		{"@x mod @y = 1", element, AssertionOther},
		{"@x = @s", element, AssertionOther},
		{"@x = @d", element, AssertionOther},
		{"@d = 5", element, AssertionOther},
		{"@s != 'a'", element, AssertionOther},
		{"@u = 'a'", element, AssertionOther},
		{"@u > 300", element, AssertionOther},
		{"@u > @u", element, AssertionOther},
		{"string-length(@s) < 5", element, AssertionOther},
		{"starts-with(@s, '')", element, AssertionOther},
		{"exists(@x) = true()", element, AssertionOther},
		{"true() = true()", element, AssertionOther},
		{"xs:boolean('true')", element, AssertionOther},
	} {
		uses := asUses(t, map[string]string{"x": "integer", "y": "int", "s": "string", "u": "anySimpleType", "d": "decimal"})
		test, ok := compiledAssertionTest(CompileAssertionTest(asRecord(tc.test), seededTypes, tc.content, uses, elems))
		if !ok {
			t.Errorf("CompileAssertionTest(%q): declined, want compiled", tc.test)
			continue
		}
		conditions, got := test.Conditions(seededTypes)
		if got != tc.want || (got == 0) != (len(conditions) > 0) {
			t.Errorf("%s: %d conditions, AssertionUnread %d, want %d", tc.test, len(conditions), got, tc.want)
		}
	}
	if conditions, got := (AssertionTest{}).Conditions(seededTypes); conditions != nil || got != AssertionOther {
		t.Errorf("the zero AssertionTest: %v, AssertionUnread %d, want none, %d", conditions, got, AssertionOther)
	}
}
