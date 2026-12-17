package value

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// intValue is a test-only totally ordered value: enough to exercise the bound
// cross-checks without pulling in a real backend (package value's own tests
// cannot import builtin/strict, which imports this package).
type intValue int

func (i intValue) Eq(other Value) bool {
	o, ok := other.(intValue)
	return ok && o == i
}

func (i intValue) Cmp(other Value) Ordering {
	o, ok := other.(intValue)
	if !ok {
		return Incomparable
	}
	switch {
	case i < o:
		return Less
	case i > o:
		return Greater
	default:
		return Equal
	}
}

// intBackend maps one named type to a decimal-integer lexical mapping. A
// lexical that is not an integer is rejected as an *xsderr.Error, exactly as a
// real backend's Parse would report a value outside the type's space.
type intBackend struct{ mapped xsd.QName }

func (b intBackend) Mapping(typ xsd.QName) (Mapping, bool) {
	if typ != b.mapped {
		return Mapping{}, false
	}
	return Mapping{Parse: func(lexical string, _ Context) (Value, error) {
		n, err := strconv.Atoi(lexical)
		if err != nil {
			return nil, xsderr.New("cvc-datatype-valid", xsderr.Loc{},
				"test backend: %q is not an integer", lexical)
		}
		return intValue(n), nil
	}}, true
}

// restrictionBase builds a primitive named "int" carrying a collapse whiteSpace
// facet plus ownFacets, and returns it with a backend that maps it.
func restrictionBase(t *testing.T, ownFacets ...xsd.Facet) (*xsd.SimpleType, Backend) {
	t.Helper()
	facets := append([]xsd.Facet{xsd.NewFacet(xsd.FacetWhiteSpace, []string{"collapse"}, true)}, ownFacets...)
	qn := xsd.QName{Space: xsd.XMLSchemaNS, Local: "int"}
	base, err := xsd.NewPrimitiveType(xsderr.Loc{}, qn, facets, nil)
	if err != nil {
		t.Fatalf("build base: %v", err)
	}
	return base, intBackend{mapped: qn}
}

// restrict builds a restriction of base carrying ownFacets and runs
// CheckFacetRestriction over it.
func restrict(t *testing.T, b Backend, base *xsd.SimpleType, ownFacets ...xsd.Facet) error {
	t.Helper()
	st, err := newCheckedSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:test", Local: "derived"},
		xsd.RestrictionDerivation{}, base, ownFacets, nil)
	if err != nil {
		t.Fatalf("NewSimpleType: %v", err)
	}
	return CheckFacetRestriction(b, noSchema{}, st)
}

func bound(kind xsd.FacetKind, v string) xsd.Facet {
	return xsd.NewFacet(kind, []string{v}, false)
}

// TestBoundRestrictionFourWayCrossCheck is the heart of §4.3.7.4–§4.3.10.4: a
// derived bound is checked against EVERY bound facet the base carries, not just
// the homonymous one. Each row names the base facet kind that must catch the
// derived one, so a "same-kind only" implementation fails every cross-kind row.
func TestBoundRestrictionFourWayCrossCheck(t *testing.T) {
	cases := []struct {
		name       string
		baseKind   xsd.FacetKind
		baseVal    string
		derivedKnd xsd.FacetKind
		derivedVal string
		rejected   bool
	}{
		// minInclusive-valid-restriction (§4.3.10.4), all four clauses.
		{"minInc under base minInc", xsd.FacetMinInclusive, "10", xsd.FacetMinInclusive, "5", true},
		{"minInc at base minInc", xsd.FacetMinInclusive, "10", xsd.FacetMinInclusive, "10", false},
		{"minInc over base maxInc", xsd.FacetMaxInclusive, "10", xsd.FacetMinInclusive, "11", true},
		{"minInc at base maxInc", xsd.FacetMaxInclusive, "10", xsd.FacetMinInclusive, "10", false},
		{"minInc at base minExc", xsd.FacetMinExclusive, "10", xsd.FacetMinInclusive, "10", true},
		{"minInc over base minExc", xsd.FacetMinExclusive, "10", xsd.FacetMinInclusive, "11", false},
		{"minInc at base maxExc", xsd.FacetMaxExclusive, "10", xsd.FacetMinInclusive, "10", true},

		// maxInclusive-valid-restriction (§4.3.7.4), all four clauses.
		{"maxInc over base maxInc", xsd.FacetMaxInclusive, "10", xsd.FacetMaxInclusive, "11", true},
		{"maxInc at base maxExc", xsd.FacetMaxExclusive, "10", xsd.FacetMaxInclusive, "10", true},
		{"maxInc under base maxExc", xsd.FacetMaxExclusive, "10", xsd.FacetMaxInclusive, "9", false},
		{"maxInc under base minInc", xsd.FacetMinInclusive, "10", xsd.FacetMaxInclusive, "9", true},
		{"maxInc at base minExc", xsd.FacetMinExclusive, "10", xsd.FacetMaxInclusive, "10", true},

		// maxExclusive-valid-restriction (§4.3.8.4), all four clauses.
		{"maxExc over base maxExc", xsd.FacetMaxExclusive, "10", xsd.FacetMaxExclusive, "11", true},
		{"maxExc over base maxInc", xsd.FacetMaxInclusive, "10", xsd.FacetMaxExclusive, "11", true},
		{"maxExc at base maxInc", xsd.FacetMaxInclusive, "10", xsd.FacetMaxExclusive, "10", false},
		{"maxExc at base minInc", xsd.FacetMinInclusive, "10", xsd.FacetMaxExclusive, "10", true},
		{"maxExc at base minExc", xsd.FacetMinExclusive, "10", xsd.FacetMaxExclusive, "10", true},

		// minExclusive-valid-restriction (§4.3.9.4), all four clauses.
		{"minExc under base minExc", xsd.FacetMinExclusive, "10", xsd.FacetMinExclusive, "9", true},
		{"minExc under base minInc", xsd.FacetMinInclusive, "10", xsd.FacetMinExclusive, "9", true},
		{"minExc at base minInc", xsd.FacetMinInclusive, "10", xsd.FacetMinExclusive, "10", false},
		{"minExc at base maxInc", xsd.FacetMaxInclusive, "10", xsd.FacetMinExclusive, "10", true},
		{"minExc at base maxExc", xsd.FacetMaxExclusive, "10", xsd.FacetMinExclusive, "10", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base, b := restrictionBase(t, bound(c.baseKind, c.baseVal))
			err := restrict(t, b, base, bound(c.derivedKnd, c.derivedVal))
			if !c.rejected {
				if err != nil {
					t.Fatalf("accepted restriction rejected: %v", err)
				}
				return
			}
			rule, ok := xsderr.RuleOf(err)
			if !ok {
				t.Fatalf("want a rejection, got %v", err)
			}
			want := boundRestrictionRule(c.derivedKnd)
			if rule != want {
				t.Fatalf("rejection charges %q, want %q (the DERIVED facet's rule); err=%v", rule, want, err)
			}
		})
	}
}

// TestBoundRestrictionMessageNamesClause pins the whole Msg of every one of the
// sixteen (derived kind, base kind) rejections, so its close names the clause of
// the derived facet's valid-restriction SCC (§4.3.7.4–§4.3.10.4) that the base
// kind falls under. The clause column is read off the four SCCs in
// xmlschema11-2.md, not off the predicates' doc comments.
func TestBoundRestrictionMessageNamesClause(t *testing.T) {
	cases := []struct {
		derivedKnd xsd.FacetKind
		derivedVal string
		baseKind   xsd.FacetKind
		clause     int
	}{
		{xsd.FacetMaxInclusive, "11", xsd.FacetMaxInclusive, 1},
		{xsd.FacetMaxInclusive, "10", xsd.FacetMaxExclusive, 2},
		{xsd.FacetMaxInclusive, "9", xsd.FacetMinInclusive, 3},
		{xsd.FacetMaxInclusive, "10", xsd.FacetMinExclusive, 4},

		{xsd.FacetMaxExclusive, "11", xsd.FacetMaxExclusive, 1},
		{xsd.FacetMaxExclusive, "11", xsd.FacetMaxInclusive, 2},
		{xsd.FacetMaxExclusive, "10", xsd.FacetMinInclusive, 3},
		{xsd.FacetMaxExclusive, "10", xsd.FacetMinExclusive, 4},

		{xsd.FacetMinExclusive, "9", xsd.FacetMinExclusive, 1},
		{xsd.FacetMinExclusive, "9", xsd.FacetMinInclusive, 2},
		{xsd.FacetMinExclusive, "10", xsd.FacetMaxInclusive, 3},
		{xsd.FacetMinExclusive, "10", xsd.FacetMaxExclusive, 4},

		{xsd.FacetMinInclusive, "9", xsd.FacetMinInclusive, 1},
		{xsd.FacetMinInclusive, "11", xsd.FacetMaxInclusive, 2},
		{xsd.FacetMinInclusive, "10", xsd.FacetMinExclusive, 3},
		{xsd.FacetMinInclusive, "10", xsd.FacetMaxExclusive, 4},
	}
	for _, c := range cases {
		t.Run(c.derivedKnd.String()+" under base "+c.baseKind.String(), func(t *testing.T) {
			base, b := restrictionBase(t, bound(c.baseKind, "10"))
			err := restrict(t, b, base, bound(c.derivedKnd, c.derivedVal))
			var xe *xsderr.Error
			if !errors.As(err, &xe) {
				t.Fatalf("want an *xsderr.Error rejection, got %v", err)
			}
			want := "simple type restriction's own " + c.derivedKnd.String() + " {value} \"" + c.derivedVal +
				"\" is not a valid restriction of the {base type definition}'s " + c.baseKind.String() +
				" {value} \"10\", which " + string(boundRestrictionRule(c.derivedKnd)) +
				" clause " + strconv.Itoa(c.clause) + " requires"
			if xe.Msg != want {
				t.Errorf("Msg = %q\nwant  %q", xe.Msg, want)
			}
		})
	}
}

// TestBoundRestrictionFacetValueNormalized proves a facet's lexical {value} is
// whiteSpace-normalized through the BASE type's mode before it is parsed: the
// XML mapping interprets the value attribute through the base's lexical mapping,
// whose first stage is that normalization.
func TestBoundRestrictionFacetValueNormalized(t *testing.T) {
	base, b := restrictionBase(t, bound(xsd.FacetMaxInclusive, "10"))
	if err := restrict(t, b, base, bound(xsd.FacetMaxInclusive, " 9 ")); err != nil {
		t.Fatalf("padded facet value rejected: %v", err)
	}
}

// TestBoundRestrictionUnparsableValue pins the charge CheckFacetRestriction's
// bound bullet names for an own bound {value} the base's mapping cannot parse,
// whichever pass reaches it first: the lone maxInclusive reaches boundLimit
// from checkBoundRestrictions, and beside a parseable own minInclusive it is
// reached first from checkBoundConsistency's inner loop.
func TestBoundRestrictionUnparsableValue(t *testing.T) {
	const want = `the maxInclusive facet's {value} "abc" is not in the value space of the simple type xs:int, which cos-st-restricts clause 1.3.2 requires`
	for _, tc := range []struct {
		name string
		own  []xsd.Facet
	}{
		{"alone", []xsd.Facet{bound(xsd.FacetMaxInclusive, "abc")}},
		{"beside a parseable lower bound", []xsd.Facet{bound(xsd.FacetMinInclusive, "1"), bound(xsd.FacetMaxInclusive, "abc")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base, b := restrictionBase(t, bound(xsd.FacetMaxInclusive, "10"))
			wantBoundParseMiss(t, restrict(t, b, base, tc.own...), want)
		})
	}
}

// wantBoundParseMiss asserts err is boundLimit's parse-miss charge:
// cos-st-restricts, with a Msg opening msg.
func wantBoundParseMiss(t *testing.T, err error, msg string) {
	t.Helper()
	var xe *xsderr.Error
	if !errors.As(err, &xe) || xe.Rule != ruleCosSTRestricts {
		t.Fatalf("err = %v, want a rejection charging %s", err, ruleCosSTRestricts)
	}
	if !strings.HasPrefix(xe.Msg, msg) {
		t.Errorf("message = %q, want it to open %q", xe.Msg, msg)
	}
}

// TestEnumerationValidRestriction covers §4.3.5.5: each derived enumeration
// member must be in the value space of the {base type definition}.
func TestEnumerationValidRestriction(t *testing.T) {
	base, b := restrictionBase(t)
	good := xsd.NewEnumerationFacet([]xsd.EnumerationMember{
		xsd.NewEnumerationMember("1", nil, nil),
		xsd.NewEnumerationMember("2", nil, nil),
	})
	if err := restrict(t, b, base, good); err != nil {
		t.Fatalf("in-space enumeration rejected: %v", err)
	}

	bad := xsd.NewEnumerationFacet([]xsd.EnumerationMember{
		xsd.NewEnumerationMember("1", nil, nil),
		xsd.NewEnumerationMember("banana", nil, nil),
	})
	err := restrict(t, b, base, bad)
	rule, ok := xsderr.RuleOf(err)
	if !ok || rule != "enumeration-valid-restriction" {
		t.Fatalf("rule = %q (ok=%v), want enumeration-valid-restriction; err=%v", rule, ok, err)
	}
	if !strings.Contains(err.Error(), "banana") {
		t.Errorf("message %q does not name the offending member", err.Error())
	}
}

// TestEnumerationMemberOutsideBaseFacets is the discriminating case for
// §4.3.5.5: the member is a perfectly well-formed lexical the base's mapping
// PARSES, and it is still outside the base's ·value space· because the base's own
// facets bound that space. Membership, not parseability, is the test — checking
// only the mapping accepts "99" here.
func TestEnumerationMemberOutsideBaseFacets(t *testing.T) {
	base, b := restrictionBase(t, bound(xsd.FacetMaxInclusive, "10"))
	inSpace := xsd.NewEnumerationFacet([]xsd.EnumerationMember{
		xsd.NewEnumerationMember("9", nil, nil),
	})
	if err := restrict(t, b, base, inSpace); err != nil {
		t.Fatalf("in-space enumeration member rejected: %v", err)
	}

	outOfSpace := xsd.NewEnumerationFacet([]xsd.EnumerationMember{
		xsd.NewEnumerationMember("99", nil, nil),
	})
	err := restrict(t, b, base, outOfSpace)
	rule, ok := xsderr.RuleOf(err)
	if !ok || rule != "enumeration-valid-restriction" {
		t.Fatalf("rule = %q (ok=%v), want enumeration-valid-restriction; err=%v", rule, ok, err)
	}
}

// TestCheckFacetRestrictionNoBackendMappingFailsOpen pins the fail-open
// decision: a backend that does not map the base type is a BACKEND gap, not a
// schema invalidity, so the value-space comparisons are skipped rather than
// turned into a rejection — even for a restriction that would otherwise be
// caught.
func TestCheckFacetRestrictionNoBackendMappingFailsOpen(t *testing.T) {
	base, _ := restrictionBase(t, bound(xsd.FacetMaxInclusive, "10"))
	unmapped := intBackend{mapped: xsd.QName{Space: xsd.XMLSchemaNS, Local: "somethingElse"}}
	if err := restrict(t, unmapped, base, bound(xsd.FacetMaxInclusive, "999")); err != nil {
		t.Fatalf("unmapped base must fail open, got: %v", err)
	}
}

// TestCheckFacetRestrictionAnySimpleType proves the root of the hierarchy — the
// one simple type with an absent {base type definition} — is a no-op rather than
// a nil dereference.
func TestCheckFacetRestrictionAnySimpleType(t *testing.T) {
	b := intBackend{mapped: xsd.QName{Space: xsd.XMLSchemaNS, Local: "int"}}
	if err := CheckFacetRestriction(b, noSchema{}, xsd.AnySimpleType()); err != nil {
		t.Fatalf("CheckFacetRestriction(anySimpleType) = %v, want nil", err)
	}
}

// TestBoundRestrictionViolatesIncomparable pins the Incomparable reading: every
// numbered condition is an order test, so a pair no order relates satisfies
// none of them and is not a violation.
func TestBoundRestrictionViolatesIncomparable(t *testing.T) {
	for _, derived := range boundKinds {
		for _, base := range boundKinds {
			if _, violates := boundRestrictionViolates(derived, base, Incomparable); violates {
				t.Errorf("boundRestrictionViolates(%s, %s, Incomparable) = true, want false", derived, base)
			}
		}
	}
}

// boundKinds is the four bound Constraining Facets (§4.3.7–§4.3.10), the kinds
// the bound-pair predicate tables walk.
var boundKinds = []xsd.FacetKind{
	xsd.FacetMaxInclusive, xsd.FacetMaxExclusive, xsd.FacetMinInclusive, xsd.FacetMinExclusive,
}

// TestBoundMembershipImpliesRestriction pins the invariant that lets
// checkBoundAgainstBase charge §4.3.7.2–§4.3.10.2 membership against a base
// bound facet only for an Incomparable pair: over all 48 (derived kind,
// base kind, ordered ord) triples, a derived {value} the base bound
// excludes from its value space (boundFacet.violates, the cvc-*-valid
// predicate) is one boundRestrictionViolates already rejects, except an Equal
// pair CheckFacetRestriction's same-kind exclusive carve-out admits, which the
// SCC must accept.
func TestBoundMembershipImpliesRestriction(t *testing.T) {
	triples := 0
	for _, derived := range boundKinds {
		for _, base := range boundKinds {
			for _, o := range []struct {
				ord  Ordering
				name string
			}{{Less, "Less"}, {Equal, "Equal"}, {Greater, "Greater"}} {
				triples++
				_, violates := boundRestrictionViolates(derived, base, o.ord)
				carveOut := derived == base && o.ord == Equal &&
					(base == xsd.FacetMaxExclusive || base == xsd.FacetMinExclusive)
				if carveOut {
					if violates {
						t.Errorf("boundRestrictionViolates(%s, %s, Equal) = true, but §4.3.8/§4.3.9 admit a {value} equal to the base's", derived, base)
					}
					continue
				}
				excluded := boundFacet{kind: base}.violates(o.ord)
				if excluded && !violates {
					t.Errorf("boundRestrictionViolates(%s, %s, %s) = false, but the base %s bound excludes the {value}", derived, base, o.name, base)
				}
			}
		}
	}
	if triples != 48 {
		t.Fatalf("walked %d triples, want 48", triples)
	}
}

// TestBoundConsistencySameStep is the heart of the four opposite-bound SCCs
// (§4.3.7.4, §4.3.8.4, §4.3.9.4, §4.3.10.4): a lower bound facet and an upper
// bound facet declared at the SAME derivation step, over a base that carries no
// bound facet of its own, so the valid-restriction family has nothing to say and
// only this check can reject.
//
// The EQUAL rows are what separate the four rules from one another: two
// inclusive bounds may meet, and every pairing involving an exclusive bound may
// not. A single shared "lower <= upper" predicate fails all three exclusive
// EQUAL rows; an inverted comparison fails every accepted row.
func TestBoundConsistencySameStep(t *testing.T) {
	cases := []struct {
		name     string
		lowKind  xsd.FacetKind
		lowVal   string
		upKind   xsd.FacetKind
		upVal    string
		wantRule xsderr.Rule
	}{
		{"minInc over maxInc", xsd.FacetMinInclusive, "9", xsd.FacetMaxInclusive, "1", ruleMinInclusiveLEMaxInclusive},
		{"minInc equals maxInc", xsd.FacetMinInclusive, "5", xsd.FacetMaxInclusive, "5", ""},
		{"minInc under maxInc", xsd.FacetMinInclusive, "1", xsd.FacetMaxInclusive, "9", ""},

		{"minExc over maxExc", xsd.FacetMinExclusive, "9", xsd.FacetMaxExclusive, "1", ruleMinExclusiveLEMaxExclusive},
		{"minExc equals maxExc", xsd.FacetMinExclusive, "5", xsd.FacetMaxExclusive, "5", ""},
		{"minExc under maxExc", xsd.FacetMinExclusive, "1", xsd.FacetMaxExclusive, "9", ""},

		{"minExc over maxInc", xsd.FacetMinExclusive, "9", xsd.FacetMaxInclusive, "1", ruleMinExclusiveLTMaxInclusive},
		{"minExc equals maxInc", xsd.FacetMinExclusive, "5", xsd.FacetMaxInclusive, "5", ruleMinExclusiveLTMaxInclusive},
		{"minExc under maxInc", xsd.FacetMinExclusive, "1", xsd.FacetMaxInclusive, "9", ""},

		{"minInc over maxExc", xsd.FacetMinInclusive, "9", xsd.FacetMaxExclusive, "1", ruleMinInclusiveLTMaxExclusive},
		{"minInc equals maxExc", xsd.FacetMinInclusive, "5", xsd.FacetMaxExclusive, "5", ruleMinInclusiveLTMaxExclusive},
		{"minInc under maxExc", xsd.FacetMinInclusive, "1", xsd.FacetMaxExclusive, "9", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base, b := restrictionBase(t)
			err := restrict(t, b, base, bound(c.lowKind, c.lowVal), bound(c.upKind, c.upVal))
			if c.wantRule == "" {
				if err != nil {
					t.Fatalf("accepted bound pair rejected: %v", err)
				}
				return
			}
			rule, ok := xsderr.RuleOf(err)
			if !ok {
				t.Fatalf("want a rejection, got %v", err)
			}
			if rule != c.wantRule {
				t.Fatalf("rejection charges %q, want %q; err=%v", rule, c.wantRule, err)
			}
			want := c.lowKind.String() + " {value} \"" + c.lowVal + "\" and " + c.upKind.String() + " {value} \"" + c.upVal + "\""
			if !strings.Contains(err.Error(), want) {
				t.Errorf("message %q does not name the pair as %q", err.Error(), want)
			}
		})
	}
}

// TestBoundConsistencyDeclarationOrder proves the check is on the PAIR, not on
// the order the two facets were written in: a <maxExclusive> preceding its
// <minInclusive> is charged under the same rule.
func TestBoundConsistencyDeclarationOrder(t *testing.T) {
	base, b := restrictionBase(t)
	err := restrict(t, b, base, bound(xsd.FacetMaxExclusive, "1"), bound(xsd.FacetMinInclusive, "9"))
	rule, ok := xsderr.RuleOf(err)
	if !ok || rule != ruleMinInclusiveLTMaxExclusive {
		t.Fatalf("rule = %q (ok=%v), want %q; err=%v", rule, ok, ruleMinInclusiveLTMaxExclusive, err)
	}
}

// TestBoundConsistencyInheritedUpperBoundKeepsItsOwnRule pins the scope of
// checkBoundConsistency: it walks OWN facets only, because a pair whose upper
// bound is INHERITED is already charged by the valid-restriction family — here
// minInclusive-valid-restriction clause 2, "{value} is greater than the {value}
// of that maxInclusive". Widening this check to effective facets would silently
// re-attribute that rejection.
func TestBoundConsistencyInheritedUpperBoundKeepsItsOwnRule(t *testing.T) {
	base, b := restrictionBase(t, bound(xsd.FacetMaxInclusive, "1"))
	err := restrict(t, b, base, bound(xsd.FacetMinInclusive, "9"))
	rule, ok := xsderr.RuleOf(err)
	if !ok || rule != ruleMinInclusiveValidRestriction {
		t.Fatalf("rule = %q (ok=%v), want %q; err=%v", rule, ok, ruleMinInclusiveValidRestriction, err)
	}
}

// TestBoundConsistencyNoBackendMappingFailsOpen extends the fail-open decision
// to the new check: an inconsistent bound pair on a base no backend maps is a
// BACKEND gap, so it is skipped rather than rejected.
func TestBoundConsistencyNoBackendMappingFailsOpen(t *testing.T) {
	base, _ := restrictionBase(t)
	unmapped := intBackend{mapped: xsd.QName{Space: xsd.XMLSchemaNS, Local: "somethingElse"}}
	err := restrict(t, unmapped, base, bound(xsd.FacetMinInclusive, "9"), bound(xsd.FacetMaxInclusive, "1"))
	if err != nil {
		t.Fatalf("unmapped base must fail open, got: %v", err)
	}
}

// TestBoundConsistencyViolatesIncomparable pins the Incomparable reading for the
// opposite-bound family, as TestBoundRestrictionViolatesIncomparable does for
// the valid-restriction one: every clause is an order test, so a pair no order
// relates satisfies none of them.
func TestBoundConsistencyViolatesIncomparable(t *testing.T) {
	lowers := []xsd.FacetKind{xsd.FacetMinInclusive, xsd.FacetMinExclusive}
	uppers := []xsd.FacetKind{xsd.FacetMaxInclusive, xsd.FacetMaxExclusive}
	for _, low := range lowers {
		for _, up := range uppers {
			if _, violates := boundConsistencyViolates(low, up, Incomparable); violates {
				t.Errorf("boundConsistencyViolates(%s, %s, Incomparable) = true, want false", low, up)
			}
		}
	}
}

// TestWhiteSpaceInForceNoUsableMode covers the non-panicking mode resolution
// facet-{value} parsing needs, including the three states effectiveWhiteSpace
// turns into a panic: a nil type, no whiteSpace facet in force at all
// (xs:anyAtomicType), and a {value} outside the §4.3.6.1 domain. Each answers the
// zero mode, which facetValue reads as "parse the lexical unchanged".
func TestWhiteSpaceInForceNoUsableMode(t *testing.T) {
	if got, err := whiteSpaceInForce(noSchema{}, nil); err != nil || got != 0 {
		t.Errorf("whiteSpaceInForce(nil) = %d, want zero mode 0", got)
	}
	if got, err := whiteSpaceInForce(noSchema{}, xsd.AnyAtomicType()); err != nil || got != 0 {
		t.Errorf("whiteSpaceInForce(anyAtomicType) = %d, want zero mode 0", got)
	}

	bogus, err := xsd.NewPrimitiveType(xsderr.Loc{}, xsd.QName{Space: xsd.XMLSchemaNS, Local: "bogus"},
		[]xsd.Facet{xsd.NewFacet(xsd.FacetWhiteSpace, []string{"squash"}, false)}, nil)
	if err != nil {
		t.Fatalf("build bogus primitive: %v", err)
	}
	if got, err := whiteSpaceInForce(noSchema{}, bogus); err != nil || got != 0 {
		t.Errorf("whiteSpaceInForce(out-of-domain {value}) = %d, want zero mode 0", got)
	}

	ok, err := xsd.NewPrimitiveType(xsderr.Loc{}, xsd.QName{Space: xsd.XMLSchemaNS, Local: "fine"},
		[]xsd.Facet{xsd.NewFacet(xsd.FacetWhiteSpace, []string{"collapse"}, true)}, nil)
	if err != nil {
		t.Fatalf("build fine primitive: %v", err)
	}
	if got, err := whiteSpaceInForce(noSchema{}, ok); err != nil || got != collapseWS {
		t.Errorf("whiteSpaceInForce = %d, want collapse %d", got, collapseWS)
	}
}

// enumOf builds an enumeration facet from bare lexical members (no namespace
// context — the context-free cohort).
func enumOf(lexicals ...string) xsd.Facet {
	members := make([]xsd.EnumerationMember, 0, len(lexicals))
	for _, l := range lexicals {
		members = append(members, xsd.NewEnumerationMember(l, nil, nil))
	}
	return xsd.NewEnumerationFacet(members)
}

// wsPrimitive builds a primitive named "int" whose whiteSpace facet carries mode,
// paired with a backend that maps it to the integer lexical mapping.
func wsPrimitive(t *testing.T, mode string) (*xsd.SimpleType, Backend) {
	t.Helper()
	qn := xsd.QName{Space: xsd.XMLSchemaNS, Local: "int"}
	base, err := xsd.NewPrimitiveType(xsderr.Loc{}, qn,
		[]xsd.Facet{xsd.NewFacet(xsd.FacetWhiteSpace, []string{mode}, true)}, nil)
	if err != nil {
		t.Fatalf("build %s primitive: %v", mode, err)
	}
	return base, intBackend{mapped: qn}
}

// TestFacetValueNormalizedAtConstruction pins the seam Findings 1+2 moved: a
// facet's raw {value} attribute is whiteSpace-normalized through the BASE type's
// mode before Mapping.Parse sees it, at CONSTRUCTION time — inside
// newBoundFacet/newEnumFacet, which drive instance validation — not only inside
// the restriction check. A facet's {value} property is "a value from the value
// space of the {base type definition}" (§4.3.7.1 f-mai-value, §4.3.5.1), and
// reaching that value space runs the base's lexical mapping, whose first stage is
// its whiteSpace normalization (key-vv §3.1.3, key-nv §3.1.4, cvc-simple-type
// §3.16.4).
//
// Without the normalization the test backend's Parse rejects " 9 " / "\t7\n"
// outright, so compile() fails and ValidateLexical returns an error instead of a
// value — the shape this test would report before the fix.
func TestFacetValueNormalizedAtConstruction(t *testing.T) {
	base, b := wsPrimitive(t, "collapse")
	st, err := newCheckedSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:test", Local: "derived"},
		xsd.RestrictionDerivation{}, base,
		[]xsd.Facet{bound(xsd.FacetMaxInclusive, " 9 "), enumOf("\t7\n", "  8  ")}, nil)
	if err != nil {
		t.Fatalf("NewSimpleType: %v", err)
	}

	v, err := ValidateLexical(b, noSchema{}, st, " 7 ", nil, assertionsUndecided{})
	if err != nil {
		t.Fatalf("ValidateLexical(\" 7 \") = %v, want the enumeration member 7 to match", err)
	}
	if v != intValue(7) {
		t.Errorf("ValidateLexical(\" 7 \") = %v, want intValue(7)", v)
	}

	// The bound really is 9, not an unparsed string: 8 is enumerated and under
	// the bound, so only the enumeration can reject it, and it does not.
	if _, err := ValidateLexical(b, noSchema{}, st, "8", nil, assertionsUndecided{}); err != nil {
		t.Errorf("ValidateLexical(\"8\") = %v, want valid under maxInclusive \" 9 \"", err)
	}

	// And CheckFacetRestriction agrees with the constructed facets rather than
	// forking from them: " 9 " is a legal restriction of the base's maxInclusive 9.
	restricted, b2 := restrictionBase(t, bound(xsd.FacetMaxInclusive, "9"))
	if err := restrict(t, b2, restricted, bound(xsd.FacetMaxInclusive, " 9 ")); err != nil {
		t.Errorf("CheckFacetRestriction(maxInclusive \" 9 \" under base 9) = %v, want nil", err)
	}
}

// TestFacetValueNotNormalizedUnderPreserve is the negative half: the mode comes
// from the base's whiteSpace facet, never a blanket collapse. Under preserve
// (§4.3.6) the padding survives into Mapping.Parse, which rejects it — so a
// padded facet {value} on a preserve-normalized base is a construction error, and
// the normalization is genuinely mode-driven.
func TestFacetValueNotNormalizedUnderPreserve(t *testing.T) {
	base, b := wsPrimitive(t, "preserve")
	st, err := newCheckedSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:test", Local: "derived"},
		xsd.RestrictionDerivation{}, base, []xsd.Facet{bound(xsd.FacetMaxInclusive, " 9 ")}, nil)
	if err != nil {
		t.Fatalf("NewSimpleType: %v", err)
	}
	if _, err := ValidateLexical(b, noSchema{}, st, "7", nil, assertionsUndecided{}); err == nil {
		t.Error("ValidateLexical under a preserve base with maxInclusive \" 9 \" = nil error, want the padded facet {value} to be rejected")
	}
}

// TestBoundRestrictionBaseSideRuleAttribution pins Finding 5: when it is the
// BASE's bound facet whose {value} the mapping cannot parse, the rejection
// names THAT facet — its kind, its {value} and the type that declares it — and
// is never charged under the derived facet's valid-restriction rule. The base
// carries a malformed minExclusive while the derived facet is a maxInclusive, so
// an implementation that parses the derived facet in the base facet's place
// names maxInclusive and fails here (STYLE E2).
func TestBoundRestrictionBaseSideRuleAttribution(t *testing.T) {
	base, b := restrictionBase(t, bound(xsd.FacetMinExclusive, "not-a-number"))
	err := restrict(t, b, base, bound(xsd.FacetMaxInclusive, "5"))
	wantBoundParseMiss(t, err, `the minExclusive facet's {value} "not-a-number" is not in the value space of the {base type definition} of the simple type xs:int, the type that declares it, which cos-st-restricts clause 1.3.2 requires: `)
}

// TestEnumerationRestrictionSkipsFacetPreconditionFault pins the "skip, don't
// mis-attribute" answer §4.3.5.5 gets when the BASE type carries a facet that is not
// applicable to its value space (cos-applicable-facets §4.1.5, IsFacetPrecondition):
// the member is skipped and CheckFacetRestriction returns nil, rather than the fault
// being re-charged as enumeration-valid-restriction against the DERIVED type.
//
// It is the same answer boundLimit already gives an unordered bound {value}, for the
// same reason (STYLE E2): the applicability violation is the BASE's, charged upstream
// by the xsd.SimpleTypeRestrictionChecker under §4.1.5, and naming §4.3.5.5 instead
// would reject a schema whose enumeration may be entirely valid — under a constraint
// with nothing to say about it.
func TestEnumerationRestrictionSkipsFacetPreconditionFault(t *testing.T) {
	base := preconditionType(t, "unmeasurable")
	b := plainBackend{base.Name(): true}
	enum := xsd.NewEnumerationFacet([]xsd.EnumerationMember{
		xsd.NewEnumerationMember("ab", nil, nil),
	})
	derived, err := newCheckedSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:test", Local: "derived"},
		xsd.RestrictionDerivation{}, base, []xsd.Facet{enum}, nil)
	if err != nil {
		t.Fatalf("NewSimpleType: %v", err)
	}
	if err := CheckFacetRestriction(b, noSchema{}, derived); err != nil {
		t.Fatalf("CheckFacetRestriction over a base with an inapplicable facet = %v, want nil (skip, not re-charge)", err)
	}

	// The mutation guard: a member genuinely outside the base's value space is STILL
	// charged, so the skip cannot have been widened into "ignore every base error".
	// TestEnumerationMemberOutsideBaseFacets covers that with a bounded base; this
	// repeats the assertion against the same helper shape so the two cannot drift.
	bounded, bb := restrictionBase(t, bound(xsd.FacetMaxInclusive, "10"))
	outOfSpace := xsd.NewEnumerationFacet([]xsd.EnumerationMember{
		xsd.NewEnumerationMember("99", nil, nil),
	})
	if r, _ := xsderr.RuleOf(restrict(t, bb, bounded, outOfSpace)); r != "enumeration-valid-restriction" {
		t.Errorf("out-of-space member charged %s, want enumeration-valid-restriction (§4.3.5.5)", r)
	}
}

// TestBoundInBaseFacetsSkipsFacetPreconditionFault pins the same skip for
// checkBoundInBaseFacets: a base totalDigits facet over intBackend's values,
// which are not DigitCounted, is a precondition fault of the base, so an own
// maxInclusive is not charged cos-st-restricts against it.
func TestBoundInBaseFacetsSkipsFacetPreconditionFault(t *testing.T) {
	base, b := restrictionBase(t, xsd.NewFacet(xsd.FacetTotalDigits, []string{"1"}, false))
	if err := restrict(t, b, base, bound(xsd.FacetMaxInclusive, "50")); err != nil {
		t.Fatalf("CheckFacetRestriction over a base with an inapplicable totalDigits = %v, want nil (skip, not re-charge)", err)
	}
}

// notationBackend maps xs:NOTATION to a parse that accepts any lexical, as a
// leaf mapping holding no schema does.
type notationBackend struct{}

func (notationBackend) Mapping(typ xsd.QName) (Mapping, bool) {
	if typ != notationName {
		return Mapping{}, false
	}
	return Mapping{Parse: func(lexical string, _ Context) (Value, error) { return intValue(len(lexical)), nil }}, true
}

// notationSchema is a resolver that resolves no type and declares notations.
type notationSchema struct {
	noSchema
	notations []xsd.Notation
}

func (s notationSchema) Notations() []xsd.Notation { return s.notations }

// An enumeration member of a NOTATION restriction is in its base's value space
// only where it names a notation the resolver's schema declares (Datatypes
// §3.3.19, §4.3.5.5): foo passes against a schema declaring it and fails against
// one declaring only bar. A resolver with no Notations method leaves the value
// space unjudgeable, so foo passes against it (fail open,
// xsd.SimpleTypeRestrictionChecker).
func TestNotationMemberMustBeDeclaredByTheResolver(t *testing.T) {
	notation := func(local string) xsd.Notation {
		public := "pub" + local
		n, err := xsd.NewNotation(xsderr.Loc{}, xsd.QName{Local: local}, nil, &public)
		if err != nil {
			t.Fatalf("NewNotation(%s): %v", local, err)
		}
		return n
	}
	st, err := newCheckedSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:test", Local: "derived"},
		xsd.RestrictionDerivation{}, primType(t, "NOTATION", "collapse"),
		[]xsd.Facet{xsd.NewEnumerationFacet([]xsd.EnumerationMember{xsd.NewEnumerationMember("foo", nil, nil)})}, nil)
	if err != nil {
		t.Fatalf("NewSimpleType: %v", err)
	}
	for _, c := range []struct {
		name string
		r    xsd.TypeResolver
	}{
		{"foo declared", notationSchema{notations: []xsd.Notation{notation("foo")}}},
		{"no Notations method", noSchema{}},
	} {
		if err := CheckFacetRestriction(notationBackend{}, c.r, st); err != nil {
			t.Errorf("%s: %v, want nil", c.name, err)
		}
	}
	if rule, _ := xsderr.RuleOf(CheckFacetRestriction(notationBackend{}, notationSchema{notations: []xsd.Notation{notation("bar")}}, st)); rule != "enumeration-valid-restriction" {
		t.Errorf("bar declared: rule %q, want enumeration-valid-restriction", rule)
	}

	// p:foo with p bound nowhere names no QName (§3.3.18), so it is rejected even
	// though notationBackend's Parse accepts it and a no-namespace foo is declared:
	// read with the unbound prefix dropped it would be {}foo and admitted.
	unbound, err := newCheckedSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:test", Local: "unbound"},
		xsd.RestrictionDerivation{}, primType(t, "NOTATION", "collapse"),
		[]xsd.Facet{xsd.NewEnumerationFacet([]xsd.EnumerationMember{xsd.NewEnumerationMember("p:foo", nil, nil)})}, nil)
	if err != nil {
		t.Fatalf("NewSimpleType: %v", err)
	}
	err = CheckFacetRestriction(notationBackend{}, notationSchema{notations: []xsd.Notation{notation("foo")}}, unbound)
	if rule, _ := xsderr.RuleOf(err); rule != "enumeration-valid-restriction" {
		t.Fatalf("unbound p:foo: rule %q (%v), want enumeration-valid-restriction", rule, err)
	}
	const unboundMsg = `the xs:NOTATION value "p:foo" has a prefix no in-scope namespace binding declares, so it resolves to no QName and is outside the ·value space· of xs:NOTATION, which cvc-datatype-valid clause 2.1 requires it to be in`
	var cause *xsderr.Error
	if !errors.As(errors.Unwrap(err), &cause) || cause.Rule != "cvc-datatype-valid" ||
		cause.Msg != unboundMsg {
		t.Errorf("unbound p:foo: cause %v, want cvc-datatype-valid %q", errors.Unwrap(err), unboundMsg)
	}
}
