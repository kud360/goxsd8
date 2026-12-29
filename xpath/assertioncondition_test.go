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
	acTypes    = map[string]string{"x": "integer", "y": "integer", "i": "int", "s": "string", "b": "boolean", "u": "anySimpleType"}
	acLexicals = map[string][]string{
		"x": {"0", "2", "3", "-3", "10", "301", "+7", "36893488147419103232"},
		"y": {"0", "2", "3", "-3", "10", "301", "+7", "36893488147419103232"},
		"i": {"0", "2", "-3", "10", "301"},
		"s": {"", "v", "0"},
		"b": {"true", "false"},
		"u": {"", "301.5", "abc"},
	}
)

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

// acHolds decides form over attrs by the contract of its accessors.
func acHolds(t *testing.T, form AssertionForm, attrs []asTyped) bool {
	t.Helper()
	integers := acIntegers(attrs)
	switch form := form.(type) {
	case AttributePresence:
		return slices.ContainsFunc(attrs, func(a asTyped) bool { return a.name == form.Name() })
	case AttributeInteger:
		x, present := integers[form.Name()]
		return present && fcHolds(t, form.Of(), x)
	case AttributePair:
		left, hasLeft := integers[form.Left()]
		right, hasRight := integers[form.Right()]
		return hasLeft && hasRight && fcOrder(t, form.Comparator(), left.Cmp(right))
	}
	t.Fatalf("AssertionForm %T is none of its three", form)
	return false
}

// acMember is one member of the forms [AssertionTest.Conditions] reads or, one
// time in some, a near miss it does not.
func acMember(rng *rand.Rand) string {
	integer := func() string { return "@" + fcPick(rng, "x", "y", "i") }
	switch rng.IntN(8) {
	case 0, 1:
		a := "@" + fcPick(rng, "x", "i", "s", "b", "u")
		return fcPick(rng, a, "exists("+a+")", "empty("+a+")")
	case 2, 3:
		return integer() + " " + fcOperator(rng) + " " + integer()
	case 4:
		return fcPick(rng, "@s = '0'", "@u = '0'", "3 < @x", "string-length(@s) < 5", "exists(@x) = true()", "count(@x) = 1")
	}
	return fcInteger(rng, integer())
}

// Conditions decides as [AssertionTest.Evaluate]: over 8000 random {test}s, the
// conditions of each one read all hold exactly where Evaluate answers true,
// each attribute present two evaluations in three. A comparison over an absent
// one is false and fn:not of it true (xpath20.md §3.5.1, §3.5.2), which the
// control shows the run reaches: it takes a negated AttributeInteger over an
// absent attribute as false, as a complemented Comparator would answer, and
// counts the evaluations it then decides otherwise than Evaluate.
func TestAssertionConditionsAgreeWithEvaluate(t *testing.T) {
	rng := rand.New(rand.NewPCG(4931, 1))
	uses := asUses(t, acTypes)
	names := []string{"x", "y", "i", "s", "b", "u"}
	read, unread, held, failed, control := 0, 0, 0, 0, 0
	for range 8000 {
		expr := fcTest(rng, 3, acMember)
		test := asCompile(t, expr, uses)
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
			var attrs []asTyped
			for _, n := range names {
				if rng.IntN(3) > 0 {
					attrs = append(attrs, asTyped{uq(n), acTypes[n], fcPick(rng, acLexicals[n]...)})
				}
			}
			integers := acIntegers(attrs)
			got, complemented := true, true
			for _, c := range conditions {
				holds := acHolds(t, c.Form(), attrs) != c.Negated()
				got = got && holds
				i, isInteger := c.Form().(AttributeInteger)
				if isInteger && c.Negated() && integers[i.Name()] == nil {
					holds = false
				}
				complemented = complemented && holds
			}
			want := test.Evaluate(backend(), seededTypes, asElem, asValues(t, attrs...), asNoChildren, nil, ValueBinding{}, time.Time{})
			if got != want {
				t.Fatalf("%s over %v: the conditions answer %t, Evaluate %t", expr, attrs, got, want)
			}
			if complemented != want {
				control++
			}
			if want {
				held++
				continue
			}
			failed++
		}
	}
	t.Logf("%d {test}s read, %d unread; %d evaluations held, %d failed; the complementing control differs on %d", read, unread, held, failed, control)
	if read < 2000 || unread < 1000 || held < 2000 || failed < 2000 || control < 100 {
		t.Errorf("%d {test}s read, %d unread, %d evaluations held, %d failed, %d differences of the control: a part of the differential is all but empty", read, unread, held, failed, control)
	}
}

// acRender spells conditions through every accessor of the exported types.
func acRender(t *testing.T, cs []AssertionCondition) string {
	t.Helper()
	spelled := make([]string, len(cs))
	for i, c := range cs {
		switch f := c.Form().(type) {
		case AttributePresence:
			spelled[i] = "has " + f.Name().Local
		case AttributeInteger:
			m, _ := f.Of().Modulus()
			spelled[i] = fmt.Sprintf("%s mod %v %s %s", f.Name().Local, m, f.Of().Comparator(), f.Of().Operand())
		case AttributePair:
			spelled[i] = fmt.Sprintf("%s %s %s", f.Left().Local, f.Comparator(), f.Right().Local)
		default:
			t.Fatalf("AssertionForm %T is none of its three", f)
		}
		if c.Negated() {
			spelled[i] = "not " + spelled[i]
		}
	}
	return strings.Join(spelled, "; ")
}

// The members are read in written order, a nested conjunction flattened and
// fn:not counted, the Comparator the {test}'s own under it.
func TestAssertionConditionsReadInOrder(t *testing.T) {
	uses := asUses(t, acTypes)
	for _, tc := range []struct{ test, want string }{
		{"@s and exists(@u) and (empty(@b) and not(empty(@x)))", "has s; has u; not has b; has x"},
		{"@x > 300 and not(@x gt 300) and not(not(@i mod 2 = 0))", "x mod <nil> > 300; not x mod <nil> > 300; i mod 2 == 0"},
		{"@x le @y and not(@y != @i)", "x <= y; not y != i"},
	} {
		cs, unread := asCompile(t, tc.test, uses).Conditions(seededTypes)
		if got := acRender(t, cs); unread != 0 || got != tc.want {
			t.Errorf("%s: %s, AssertionUnread %d, want %s", tc.test, got, unread, tc.want)
		}
	}
}

// Each unread {test} answers the first [AssertionUnread] that describes it, in
// the constants' order, which the rows of two reasons pin, and one unread
// member leaves the whole {test} unread.
func TestAssertionUnread(t *testing.T) {
	typed, mixed := asChildTypes(t), asComplex(t, "Mixed", asElementContent(t, true))
	elems := func(path []xsd.QName) (xsd.TypeDefinition, bool) {
		if slices.Equal(path, []xsd.QName{uq("m")}) {
			return mixed, true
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

		{"current-date() = current-date()", element, AssertionCurrentDate},
		{"@x = 5 and (count(a) = 1 or current-date() = current-date())", element, AssertionCurrentDate},

		{"count(a) = 1", element, AssertionSubtree},
		{"count(a[. = 'oo']) lt 2", element, AssertionSubtree},
		{"count(a[@x]) = 1", element, AssertionSubtree},
		{"count(@x) = 1", element, AssertionSubtree},
		{"a", element, AssertionSubtree},
		{".//a", element, AssertionSubtree},
		{"a/b", element, AssertionSubtree},
		{"a[b]", element, AssertionSubtree},
		{"a = 'x'", element, AssertionSubtree},
		{"m = 'x'", element, AssertionSubtree},
		{"data(a[1]) instance of xs:string", element, AssertionSubtree},
		{"every $v in a satisfies $v/@x", element, AssertionSubtree},
		{"every $v in a satisfies $v = 'x'", element, AssertionSubtree},
		{"@x = count(a)", element, AssertionSubtree},
		{"count(a) = 1 and $value = 1", simple, AssertionSubtree},

		{"$value gt 5", simple, AssertionValue},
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
		{"a = 5 and count(a) = 1", element, AssertionSubtree},
		{"in-scope-prefixes(.) = 'a'", element, AssertionOther},
		{". = 'a'", element, AssertionOther},
		{"true()", element, AssertionOther},
		{"@x = 5 and true()", element, AssertionOther},
		{"@x = 5 or @x = 6", element, AssertionOther},
		{"not(@x = 5 and @y = 6)", element, AssertionOther},
		{"5 = @x", element, AssertionOther},
		{"@x < 5.0", element, AssertionOther},
		{"@x mod 0 = 1", element, AssertionOther},
		{"@x + 1 = 3", element, AssertionOther},
		{"@x mod @y = 1", element, AssertionOther},
		{"@x = @s", element, AssertionOther},
		{"@x = @d", element, AssertionOther},
		{"@d = 5", element, AssertionOther},
		{"@s = 'a'", element, AssertionOther},
		{"@u > 300", element, AssertionOther},
		{"@u > @u", element, AssertionOther},
		{"string-length(@s) < 5", element, AssertionOther},
		{"starts-with(@s, '')", element, AssertionOther},
		{"exists(@x) = true()", element, AssertionOther},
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
