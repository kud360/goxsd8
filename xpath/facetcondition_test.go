package xpath

import (
	"fmt"
	"math/big"
	"math/rand/v2"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
)

// fcHolds decides x op n or x mod m op n by the contract of c's accessors: the
// remainder is big.Int.Rem's, and Comparator the Go operator between Cmp's
// answer and 0.
func fcHolds(t *testing.T, c IntegerCondition, x *big.Int) bool {
	t.Helper()
	if m, ok := c.Modulus(); ok {
		x = new(big.Int).Rem(x, m)
	}
	return fcOrder(t, c.Comparator(), x.Cmp(c.Operand()))
}

// fcOrder decides sign op 0, op being c's String.
func fcOrder(t *testing.T, c Comparator, sign int) bool {
	t.Helper()
	switch c.String() {
	case "==":
		return sign == 0
	case "!=":
		return sign != 0
	case "<":
		return sign < 0
	case "<=":
		return sign <= 0
	case ">":
		return sign > 0
	case ">=":
		return sign >= 0
	}
	t.Fatalf("Comparator.String() = %q, no Go comparison operator", c)
	return false
}

// fcStringHolds decides c over s, a value of a type the string functions read.
func fcStringHolds(t *testing.T, c StringCondition, s string) bool {
	t.Helper()
	switch c := c.(type) {
	case LengthCondition:
		return fcHolds(t, c.Of(), big.NewInt(int64(utf8.RuneCountInString(s))))
	case MatchCondition:
		match, known := map[string]func(s, sub string) bool{"Contains": strings.Contains, "HasPrefix": strings.HasPrefix, "HasSuffix": strings.HasSuffix}[c.Function().String()]
		if !known {
			t.Fatalf("MatchFunction.String() = %q, no function of package strings", c.Function())
		}
		return match(s, c.Operand()) != c.Negated()
	case TextCondition:
		if c.Normalized() {
			s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(" \t\n\r", r) }), " ")
		}
		return (s == c.Operand()) != c.Negated()
	}
	t.Fatalf("StringCondition %T is none of its three", c)
	return false
}

// fcDate reads an xs:date lexical of a four-digit year, at Z where it has no
// timezoneFrag.
func fcDate(t *testing.T, lexical string) time.Time {
	t.Helper()
	for _, layout := range []string{"2006-01-02", "2006-01-02Z07:00"} {
		if at, err := time.Parse(layout, strings.TrimSpace(lexical)); err == nil {
			return at
		}
	}
	t.Fatalf("%q is no xs:date fcDate reads", lexical)
	return time.Time{}
}

// fcDateHolds decides c over the xs:date lexical.
func fcDateHolds(t *testing.T, c DateCondition, lexical string) bool {
	t.Helper()
	at := fcDate(t, lexical)
	switch c := c.(type) {
	case YearCondition:
		return fcHolds(t, c.Of(), big.NewInt(int64(at.Year())))
	case DayCondition:
		return fcOrder(t, c.Comparator(), at.Compare(fcDate(t, c.Operand())))
	}
	t.Fatalf("DateCondition %T is neither of its two", c)
	return false
}

// fcFamily is one of the three exported readers: the types it is asked for and
// lexicals of each, the members of its forms and near misses its {test}s are
// drawn from, and conditions, which reads a {test} and answers each lexical.
type fcFamily struct {
	types, lexicals []string
	member          func(rng *rand.Rand) string
	conditions      func(t *testing.T, test xsd.XPathExpression, st *xsd.SimpleType) (func(lexical string) bool, FacetUnread)
}

// fcPick is one of options.
func fcPick(rng *rand.Rand, options ...string) string { return options[rng.IntN(len(options))] }

// fcOperator is one of the twelve comparison operators.
func fcOperator(rng *rand.Rand) string {
	return fcPick(rng, "=", "!=", "<", "<=", ">", ">=", "eq", "ne", "lt", "le", "gt", "ge")
}

// fcInteger is x under one of the integer forms, or, one time in twelve each, a
// zero modulus, a decimal operand or another arithmetic operator.
func fcInteger(rng *rand.Rand, x string) string {
	n := fcPick(rng, "0", "1", "2", "3", "007", "500", "2008", "36893488147419103232")
	switch rng.IntN(12) {
	case 0:
		return x + " mod 0 " + fcOperator(rng) + " " + n
	case 1:
		return x + " " + fcOperator(rng) + " 1.5"
	case 2:
		return x + " + 1 " + fcOperator(rng) + " " + n
	case 3, 4, 5, 6:
		return x + " mod " + fcPick(rng, "2", "3", "4", "18446744073709551616") + " " + fcOperator(rng) + " " + n
	}
	return x + " " + fcOperator(rng) + " " + n
}

var fcFamilies = []fcFamily{
	{
		types:    []string{"integer", "int", "nonNegativeInteger"},
		lexicals: []string{"0", "1", "2", "3", "4", "+7", "500", "-0", "-1", "-3", "-4", "36893488147419103232", "36893488147419103233", "-36893488147419103233"},
		member: func(rng *rand.Rand) string {
			return fcPick(rng, fcInteger(rng, "$value"), fcInteger(rng, "$value"), fcInteger(rng, "$value"), "$value = '3'", "3 < $value")
		},
		conditions: func(t *testing.T, test xsd.XPathExpression, st *xsd.SimpleType) (func(string) bool, FacetUnread) {
			cs, unread := IntegerFacetConditions(test, seededTypes, st)
			return func(lexical string) bool {
				x, _ := new(big.Int).SetString(lexical, 10)
				for _, c := range cs {
					if !fcHolds(t, c, x) {
						return false
					}
				}
				return true
			}, unread
		},
	},
	{
		types:    []string{"string", "token", "anyURI"},
		lexicals: []string{"", "a", "ab", "axyz", "xyz", " a  b ", "a\tb", "it's", "\U0001F600", "\u00a0a\u00a0", "4", "2008"},
		member: func(rng *rand.Rand) string {
			literal := "'" + fcPick(rng, "", "a", "b", "xyz", "a b", "it''s", "\U0001F600", "a\u00a0", " ") + "'"
			return fcPick(rng,
				fcInteger(rng, "string-length($value)"),
				fcPick(rng, "starts-with", "ends-with", "contains")+"($value, "+literal+")",
				fcPick(rng, "$value", "normalize-space($value)")+" "+fcPick(rng, "=", "!=", "eq", "ne", "lt")+" "+literal,
				literal+" = $value", "string-length($value)", "$value")
		},
		conditions: func(t *testing.T, test xsd.XPathExpression, st *xsd.SimpleType) (func(string) bool, FacetUnread) {
			cs, unread := StringFacetConditions(test, seededTypes, st)
			return func(lexical string) bool {
				s, ok := fcValue(t, st, lexical).(value.Canonical)
				if !ok {
					t.Fatalf("the value of %q renders no canonical form", lexical)
				}
				for _, c := range cs {
					if !fcStringHolds(t, c, s.Canonical()) {
						return false
					}
				}
				return true
			}, unread
		},
	},
	{
		types:    []string{"date"},
		lexicals: []string{"2008-01-01", "2008-12-31-14:00", "2009-01-01+14:00", "2009-01-01Z", "2010-01-01", "2010-01-01+14:00", "2010-01-01-14:00", "2009-12-31", "2010-01-02+14:00", "0003-02-28"},
		member: func(rng *rand.Rand) string {
			day := "xs:date('" + fcPick(rng, "2010-01-01", "2010-01-01Z", "2010-01-01+14:00", "2009-12-31-10:00", " 2008-12-31-14:00 ") + "')"
			return fcPick(rng,
				fcInteger(rng, "year-from-date($value)"),
				fcPick(rng, "$value", "xs:date($value)")+" "+fcOperator(rng)+" "+day,
				day+" "+fcOperator(rng)+" $value")
		},
		conditions: func(t *testing.T, test xsd.XPathExpression, st *xsd.SimpleType) (func(string) bool, FacetUnread) {
			cs, unread := DateFacetConditions(test, seededTypes, st)
			return func(lexical string) bool {
				for _, c := range cs {
					if !fcDateHolds(t, c, lexical) {
						return false
					}
				}
				return true
			}, unread
		},
	},
}

// fcTest is a random {test}: a member, or a not, and or or over smaller ones,
// parenthesized or not.
func fcTest(rng *rand.Rand, depth int, member func(*rand.Rand) string) string {
	if depth > 0 {
		switch rng.IntN(8) {
		case 0, 1:
			return "not(" + fcTest(rng, depth-1, member) + ")"
		case 2, 3:
			return "(" + fcTest(rng, depth-1, member) + " and " + fcTest(rng, depth-1, member) + ")"
		case 4:
			return fcTest(rng, 0, member) + " and " + fcTest(rng, 0, member) + " and " + fcTest(rng, 0, member)
		case 5:
			if rng.IntN(4) == 0 {
				return "(" + fcTest(rng, depth-1, member) + " or " + fcTest(rng, depth-1, member) + ")"
			}
		}
	}
	return member(rng)
}

// The three readers decide as [FacetAssertions]: over 6000 random {test}s, a
// {test} is FacetUnevaluated exactly where that evaluator declines it, and the
// conditions of each one read all hold exactly where it answers AssertionHolds,
// over every lexical of the family its type admits. The run holds many of each
// outcome, so no half of it is vacuous.
func TestFacetConditionsAgreeWithFacetAssertions(t *testing.T) {
	rng := rand.New(rand.NewPCG(4930, 1))
	evaluator := FacetAssertions(time.Time{})
	read, unread, held, failed := 0, 0, 0, 0
	for range 6000 {
		f := fcFamilies[rng.IntN(len(fcFamilies))]
		st := asBuiltin(t, f.types[rng.IntN(len(f.types))])
		expr := fcTest(rng, 3, f.member)
		test := asRecord(expr)
		holds, why := f.conditions(t, test, st)
		if why != 0 {
			unread++
		}
		if why == 0 {
			read++
		}
		for _, lexical := range f.lexicals {
			v, err := value.ValidateLexical(backend(), seededTypes, st, lexical, nil, evaluator)
			if err != nil {
				continue
			}
			want := evaluator.Evaluate(backend(), seededTypes, st, test, v).Outcome()
			if (want == value.AssertionDeclined) != (why == FacetUnevaluated) {
				t.Fatalf("%s over xs:%s: FacetUnread %d where FacetAssertions answers %d", expr, st.Name().Local, why, want)
			}
			if why != 0 {
				continue
			}
			got := value.AssertionFails
			if holds(lexical) {
				got = value.AssertionHolds
				held++
			}
			if got == value.AssertionFails {
				failed++
			}
			if got != want {
				t.Fatalf("%s over xs:%s %q: the conditions answer %d, FacetAssertions %d", expr, st.Name().Local, lexical, got, want)
			}
		}
	}
	t.Logf("%d {test}s read, %d unread; %d evaluations held, %d failed", read, unread, held, failed)
	if read < 1000 || unread < 1000 || held < 3000 || failed < 3000 {
		t.Errorf("%d {test}s read, %d unread, %d evaluations held, %d failed: a half of the differential is all but empty", read, unread, held, failed)
	}
}

// Each unread {test} answers the first [FacetUnread] that describes it, in the
// constants' order. The rows of two reasons, `current-date()` beside a
// `castable as` and the context item beside both, pin that order, and those
// over a type a reader is not for pin that it reads none of its values.
func TestFacetUnread(t *testing.T) {
	str := func(test xsd.XPathExpression, st *xsd.SimpleType) FacetUnread {
		_, unread := StringFacetConditions(test, seededTypes, st)
		return unread
	}
	integer := func(test xsd.XPathExpression, st *xsd.SimpleType) FacetUnread {
		_, unread := IntegerFacetConditions(test, seededTypes, st)
		return unread
	}
	date := func(test xsd.XPathExpression, st *xsd.SimpleType) FacetUnread {
		_, unread := DateFacetConditions(test, seededTypes, st)
		return unread
	}
	for _, tc := range []struct {
		test   string
		reader func(xsd.XPathExpression, *xsd.SimpleType) FacetUnread
		st     string
		want   FacetUnread
	}{
		{"$value = 'x'", str, "string", 0},
		{"$value = 5", integer, "int", 0},
		{"$value = xs:date('2010-01-01')", date, "date", 0},
		// Read, whatever the constant is: DayCondition's doc leaves it to the caller.
		{"$value = xs:date('junk')", date, "date", 0},

		{"matches($value, 'a')", str, "string", FacetUnevaluated},
		{"$value mod 2 = 0", str, "string", FacetUnevaluated},
		{"$value", integer, "NMTOKENS", FacetOther},

		{". = 'a'", str, "string", FacetContextItem},
		{"position() = 1", str, "string", FacetContextItem},
		{"last() = 1", str, "string", FacetContextItem},
		{"namespace-uri() = ''", str, "string", FacetContextItem},
		{"in-scope-prefixes(.) = 'a'", str, "string", FacetContextItem},
		{"$value = 'x' and (@a or $value castable as xs:double)", str, "string", FacetContextItem},

		{"$value lt current-date()", date, "date", FacetCurrentDate},
		{"$value = xs:date('2010-01-01') or $value lt current-date()", date, "date", FacetCurrentDate},
		{"$value castable as xs:double or current-date() = current-date()", str, "string", FacetCurrentDate},

		{"$value castable as xs:double", str, "string", FacetCastable},
		{"xs:integer($value) gt 3 and $value castable as xs:double", str, "string", FacetCastable},

		{"xs:integer($value) gt 3", str, "string", FacetCast},
		{"string($value) = 'x'", str, "string", FacetCast},
		{"year-from-date(xs:date($value)) = 2008", date, "date", FacetCast},
		{"xs:date($value) = xs:date('2010-01-01')", str, "string", FacetCast},

		{"true()", str, "string", FacetOther},
		{"true()", date, "date", FacetOther},
		{"true()", date, "dateTimeStamp", FacetOther},
		{"$value = 'a' or $value = 'b'", str, "string", FacetOther},
		{"not($value = 'a' and $value = 'b')", str, "string", FacetOther},
		{"$value lt 'a'", str, "string", FacetOther},
		{"'a' = $value", str, "string", FacetOther},
		{"contains($value, 5)", str, "string", FacetOther},
		{"normalize-space($value) = 5", str, "string", FacetOther},
		{"string-length($value) = '5'", str, "string", FacetOther},
		{"string-length($value) mod 2 = '1'", str, "string", FacetOther},
		{"starts-with('abc', $value)", str, "string", FacetOther},
		{"starts-with($value, $value)", str, "string", FacetOther},
		{"starts-with(normalize-space($value), 'a')", str, "string", FacetOther},
		{"contains($value, 'a') = true()", str, "string", FacetOther},
		{"$value mod 0 = 0", integer, "integer", FacetOther},
		{"$value idiv 2 = 0", integer, "integer", FacetOther},
		{"$value lt 1.5", integer, "integer", FacetOther},
		{"$value mod 1.5 = 0", integer, "integer", FacetOther},
		{"$value lt 1e3", integer, "integer", FacetOther},
		{"$value = '5'", integer, "integer", FacetOther},
		{"5 = $value", integer, "integer", FacetOther},
		{"xs:date('2010-01-01') lt $value", date, "date", FacetOther},
		{"year-from-date($value) eq 2008", date, "dateTimeStamp", FacetOther},
		{"$value = xs:dateTime('2010-01-01T00:00:00')", date, "date", FacetOther},
		{"$value = 5", integer, "decimal", FacetOther},
		{"$value = 5", str, "integer", FacetOther},
		{"string-length($value) = 5", str, "date", FacetOther},
		{"year-from-date($value) = 2008", date, "string", FacetOther},
		{"$value = 5", date, "integer", FacetOther},
		{"$value = 'x'", integer, "string", FacetOther},
		{"$value = 'x'", str, "NMTOKENS", FacetOther},
	} {
		if got := tc.reader(asRecord(tc.test), asBuiltin(t, tc.st)); got != tc.want {
			t.Errorf("%s over xs:%s: FacetUnread %d, want %d", tc.test, tc.st, got, tc.want)
		}
	}
}

// fcRender spells conditions through every accessor of the exported types.
func fcRender(t *testing.T, cs []StringCondition) string {
	t.Helper()
	spelled := make([]string, len(cs))
	for i, c := range cs {
		switch c := c.(type) {
		case LengthCondition:
			m, ok := c.Of().Modulus()
			spelled[i] = fmt.Sprintf("length mod %v %t %s %s", m, ok, c.Of().Comparator(), c.Of().Operand())
		case MatchCondition:
			spelled[i] = fmt.Sprintf("%s %q negated %t", c.Function(), c.Operand(), c.Negated())
		case TextCondition:
			spelled[i] = fmt.Sprintf("text %q negated %t normalized %t", c.Operand(), c.Negated(), c.Normalized())
		default:
			t.Fatalf("StringCondition %T is none of its three", c)
		}
	}
	return strings.Join(spelled, "; ")
}

// The conjuncts are read in written order, a nested conjunction flattened and
// fn:not folded into each member, over a value or a general operator alike.
func TestStringFacetConditionsReadInOrder(t *testing.T) {
	for _, tc := range []struct{ test, want string }{
		{"string-length($value) gt 3 and (ends-with($value, 'z') and not($value = 'it''s'))", `length mod <nil> false > 3; HasSuffix "z" negated false; text "it's" negated true normalized false`},
		{"not(not(string-length($value) mod 2 ne 0)) and not(contains($value, 'a'))", `length mod 2 true != 0; Contains "a" negated true`},
		{"not(string-length($value) < 4) and not(normalize-space($value) != '100')", `length mod <nil> false >= 4; text "100" negated false normalized true`},
	} {
		cs, unread := StringFacetConditions(asRecord(tc.test), seededTypes, asBuiltin(t, "string"))
		if got := fcRender(t, cs); unread != 0 || got != tc.want {
			t.Errorf("%s: %s, FacetUnread %d, want %s", tc.test, got, unread, tc.want)
		}
	}
}

// An IntegerCondition hands out copies of its constants: a caller that writes
// one changes no later answer.
func TestIntegerConditionCopies(t *testing.T) {
	cs, unread := IntegerFacetConditions(asRecord("$value mod 2 = 1"), seededTypes, asBuiltin(t, "integer"))
	if unread != 0 || len(cs) != 1 {
		t.Fatalf("%d conditions, FacetUnread %d, want one read", len(cs), unread)
	}
	m, _ := cs[0].Modulus()
	m.SetInt64(9)
	cs[0].Operand().SetInt64(9)
	if m, ok := cs[0].Modulus(); !ok || m.Int64() != 2 || cs[0].Operand().Int64() != 1 {
		t.Errorf("after writing its copies the condition is mod %s = %s, want mod 2 = 1", m, cs[0].Operand())
	}
}
