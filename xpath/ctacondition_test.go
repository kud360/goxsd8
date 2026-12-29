package xpath

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/xsd"
)

// ccHolds decides c by the contract of its accessors, lookup answering the
// [normalized value] of the attribute of a name.
func ccHolds(t *testing.T, c CTACondition, lookup func(xsd.QName) (string, bool)) bool {
	t.Helper()
	holds := func(m CTACondition) bool { return ccHolds(t, m, lookup) }
	switch c := c.(type) {
	case AttributeText:
		v, present := lookup(c.Name())
		return present && v == c.Operand()
	case CTAConjunction:
		return !slices.ContainsFunc(c.Members(), func(m CTACondition) bool { return !holds(m) })
	case CTADisjunction:
		return slices.ContainsFunc(c.Members(), holds)
	}
	t.Fatalf("CTACondition %T is none of its three", c)
	return false
}

// ccMember is one string equality or, one time in twelve, a form no
// [CTACondition] reads.
func ccMember(rng *rand.Rand) string {
	a := fcPick(rng, "@a", "@b", "attribute::c", "@p:a")
	if rng.IntN(12) == 0 {
		return fcPick(rng, a, "not("+a+" = 'x')", a+" != 'x'", a+" = 1", "'x' = "+a, "@a = @b", "@* = 'x'", a+" cast as xs:boolean")
	}
	return a + " = '" + fcPick(rng, "", "x", " x ", "it''s", "true") + "'"
}

// ccTest is a random {test}: a member, or an and or an or of two or three
// smaller ones, parenthesized or not.
func ccTest(rng *rand.Rand, depth int) string {
	if depth == 0 || rng.IntN(4) == 0 {
		return ccMember(rng)
	}
	operands := make([]string, 2+rng.IntN(2))
	for i := range operands {
		operands[i] = ccTest(rng, depth-1)
		if rng.IntN(3) > 0 {
			operands[i] = "(" + operands[i] + ")"
		}
	}
	return strings.Join(operands, fcPick(rng, " and ", " or "))
}

// Condition decides as [CTATest.Evaluate]: over 6000 random {test}s, each one
// read holds exactly where Evaluate answers true over the attributes
// key-cta-ta-select clause 1.1 gives its instance, E's own and each inherited
// one no own one has the name of. The condition is asked of the two lists one
// behind the other, the first of a name taken, as codegen's rendering asks it.
// Two controls count the evaluations they decide otherwise: one reads an absent
// attribute as the empty string, the other takes the inherited one of a name
// ahead of E's own.
func TestConditionAgreesWithEvaluate(t *testing.T) {
	rng := rand.New(rand.NewPCG(4957, 1))
	names := []xsd.QName{uq("a"), uq("b"), uq("c"), {Space: "urn:p", Local: "a"}}
	attributes := func() []ctaAttribute {
		var attrs []ctaAttribute
		for _, n := range names {
			if rng.IntN(5) < 2 {
				attrs = append(attrs, ctaAttribute{n, fcPick(rng, "", "x", " x ", "it's", "true", "1")})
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
	read, unread, held, failed, emptied, outranked := 0, 0, 0, 0, 0, 0
	for range 6000 {
		expr := ccTest(rng, 3)
		test, declined := CompileCTATest(ctaExprRecord(expr, "", "p", "urn:p", "xs", xsd.XMLSchemaNS), seededTypes)
		if declined != nil {
			t.Fatalf("CompileCTATest(%q) declined: %s", expr, declined)
		}
		condition, why := test.Condition()
		if (why == 0) != (condition != nil) {
			t.Fatalf("%s: condition %v, CTAUnread %d", expr, condition, why)
		}
		if why != 0 {
			unread++
			continue
		}
		read++
		for range 5 {
			own, inherited := attributes(), attributes()
			instance := slices.Clone(own)
			for _, a := range inherited {
				if _, shadowed := find(own, a.name); !shadowed {
					instance = append(instance, a)
				}
			}
			want := test.Evaluate(backend(), seededTypes, ctaAttrs(instance...))
			got := ccHolds(t, condition, func(n xsd.QName) (string, bool) { return find(slices.Concat(own, inherited), n) })
			if got != want {
				t.Fatalf("%s over own %v, inherited %v: the condition answers %t, Evaluate %t", expr, own, inherited, got, want)
			}
			if want != ccHolds(t, condition, func(n xsd.QName) (string, bool) { v, _ := find(instance, n); return v, true }) {
				emptied++
			}
			if want != ccHolds(t, condition, func(n xsd.QName) (string, bool) { return find(slices.Concat(inherited, own), n) }) {
				outranked++
			}
			if want {
				held++
				continue
			}
			failed++
		}
	}
	t.Logf("%d {test}s read, %d unread; %d evaluations held, %d failed; the empty-string control differs on %d, the inherited-first one on %d", read, unread, held, failed, emptied, outranked)
	if read < 2000 || unread < 500 || held < 1000 || failed < 1000 || emptied < 200 || outranked < 200 {
		t.Errorf("%d {test}s read, %d unread, %d evaluations held, %d failed, %d and %d differences of the controls: a part of the differential is all but empty", read, unread, held, failed, emptied, outranked)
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
	switch c := c.(type) {
	case AttributeText:
		return c.Name().String() + "=" + c.Operand()
	case CTAConjunction:
		return join(c.Members(), " and ")
	case CTADisjunction:
		return join(c.Members(), " or ")
	}
	t.Fatalf("CTACondition %T is none of its three", c)
	return ""
}

// The members are read in written order, each junction nested as written, and
// the slice Members answers is a copy.
func TestConditionReadsInOrder(t *testing.T) {
	compiled := func(expr string) CTATest {
		test, declined := CompileCTATest(ctaExprRecord(expr, "", "xsi", xsd.XMLSchemaInstanceNS), seededTypes)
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
	for _, expr := range []string{"@a = '1' and @b = '2'", "@a = '1' or @b = '2'"} {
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

		{"@a cast as xs:boolean", CTACast},
		{"xs:int(@a) = xs:int(@b)", CTACast},
		{"@a and @b = 1 and @c cast as xs:boolean", CTACast},

		{"@a = 1", CTANumber},
		{"@a < 1.5", CTANumber},
		{"@a and @b = 1", CTANumber},

		{"@a", CTAPresence},
		{"@*", CTAPresence},
		{"@a and @b", CTAPresence},
		{"not(@a)", CTAPresence},
		{"@a = 'x' or @b", CTAPresence},

		{"not(@a = 'x')", CTANegation},
		{"@a != 'x'", CTANegation},
		{"'x' = @a and @b != 'y'", CTANegation},

		{"'x' = @a", CTAOther},
		{"@a = @b", CTAOther},
		{"@* = 'x'", CTAOther},
		{"@a < 'x'", CTAOther},
		{"'x' = 'x'", CTAOther},
		{"'x'", CTAOther},
		{"1 = 'x'", CTAOther},
		{"1 != 'x'", CTAOther},
		{"xs:boolean(@a) = 'x'", CTAOther},
		{"xs:duration(@a) < xs:duration(@b)", CTAOther},
		{"@a = 'x' and 'x'", CTAOther},
		{"@a = 'x' or 'x' = @a", CTAOther},
	} {
		test, declined := CompileCTATest(ctaExprRecord(tc.test, "", "xs", xsd.XMLSchemaNS), seededTypes)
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
