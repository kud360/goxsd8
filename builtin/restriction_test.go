package builtin_test

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin"
	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// seededIndex seeds the builtin datatypes from the strict backend and indexes
// them by local name, so a test can restrict a real builtin.
func seededIndex(t *testing.T) (map[string]*xsd.SimpleType, value.Backend) {
	t.Helper()
	backend := strict.New()
	types, err := builtin.Seed(backend)
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
	idx := make(map[string]*xsd.SimpleType, len(types))
	for _, st := range types {
		idx[st.Name().Local] = st
	}
	return idx, backend
}

// restrictBuiltin builds a restriction of the named builtin carrying ownFacets
// and runs the whole cos-st-restricts capability over it.
func restrictBuiltin(t *testing.T, local string, ownFacets ...xsd.Facet) error {
	t.Helper()
	idx, backend := seededIndex(t)
	base, ok := idx[local]
	if !ok {
		t.Fatalf("builtin xs:%s not seeded", local)
	}
	st, err := newCheckedSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:test", Local: "derived"},
		xsd.RestrictionDerivation{}, base, ownFacets, nil)
	if err != nil {
		t.Fatalf("NewSimpleType: %v", err)
	}
	return builtin.NewRestrictionChecker(backend).CheckRestriction(noSchema{}, st)
}

// TestRestrictionCheckerApplicability covers cos-st-restricts clause
// 1.3.1 against the GENERATED per-primitive table: a facet the primitive's row
// lists is accepted, one it does not is rejected under cos-st-restricts.
func TestRestrictionCheckerApplicability(t *testing.T) {
	cases := []struct {
		name     string
		base     string
		facet    xsd.Facet
		rejected bool
	}{
		{"maxLength on string", "string", xsd.NewFacet(xsd.FacetMaxLength, []string{"4"}, false), false},
		{"maxInclusive on string", "string", xsd.NewFacet(xsd.FacetMaxInclusive, []string{"4"}, false), true},
		{"totalDigits on decimal", "decimal", xsd.NewFacet(xsd.FacetTotalDigits, []string{"4"}, false), false},
		{"length on decimal", "decimal", xsd.NewFacet(xsd.FacetLength, []string{"4"}, false), true},
		{"fractionDigits on precisionDecimal", "precisionDecimal", xsd.NewFacet(xsd.FacetFractionDigits, []string{"1"}, false), true},
		{"maxScale on precisionDecimal", "precisionDecimal", xsd.NewFacet(xsd.FacetMaxScale, []string{"3"}, true), false},
		{"explicitTimezone on dateTime", "dateTime", xsd.NewFacet(xsd.FacetExplicitTimezone, []string{"required"}, false), false},
		{"explicitTimezone on string", "string", xsd.NewFacet(xsd.FacetExplicitTimezone, []string{"required"}, false), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := restrictBuiltin(t, c.base, c.facet)
			if !c.rejected {
				if err != nil {
					t.Fatalf("applicable facet rejected: %v", err)
				}
				return
			}
			rule, ok := xsderr.RuleOf(err)
			if !ok || rule != "cos-st-restricts" {
				t.Fatalf("rule = %q (ok=%v), want cos-st-restricts; err=%v", rule, ok, err)
			}
			if !strings.Contains(err.Error(), "1.3.1") {
				t.Errorf("message %q does not name clause 1.3.1", err.Error())
			}
		})
	}
}

// TestRestrictionCheckerInheritedFacetsApplicable guards against a
// false-reject: a restriction's {facets} include everything inherited from the
// builtin base, and every one of those must still be applicable. xs:integer
// carries an inherited fractionDigits and pattern from the decimal chain.
func TestRestrictionCheckerInheritedFacetsApplicable(t *testing.T) {
	if err := restrictBuiltin(t, "integer", xsd.NewFacet(xsd.FacetTotalDigits, []string{"3"}, false)); err != nil {
		t.Fatalf("restriction of xs:integer rejected: %v", err)
	}
}

// TestRestrictionCheckerDelegatesToValue proves the entry point does not
// stop at applicability: a facet that IS applicable but widens the base's value
// space is still rejected, under the bound facet's own rule from package value.
func TestRestrictionCheckerDelegatesToValue(t *testing.T) {
	// xs:byte's value space is bounded [-128, 127] by inherited minInclusive /
	// maxInclusive facets, so a maxInclusive of 200 widens it.
	err := restrictBuiltin(t, "byte", xsd.NewFacet(xsd.FacetMaxInclusive, []string{"200"}, false))
	rule, ok := xsderr.RuleOf(err)
	if !ok || rule != "maxInclusive-valid-restriction" {
		t.Fatalf("rule = %q (ok=%v), want maxInclusive-valid-restriction; err=%v", rule, ok, err)
	}
	if err := restrictBuiltin(t, "byte", xsd.NewFacet(xsd.FacetMaxInclusive, []string{"100"}, false)); err != nil {
		t.Fatalf("narrowing maxInclusive on xs:byte rejected: %v", err)
	}
}

// TestEnumerationMemberValueSpaceMembership pins enumeration-valid-restriction
// (§4.3.5.5) as a VALUE-SPACE MEMBERSHIP test against the {base type
// definition}, not a lexical-parseability test against the base's primitive
// mapping. Both rejected members here are well-formed integer lexicals their
// base's primitive (xs:decimal via xs:integer) parses happily; what puts them
// outside the base's value space is the base's OWN inherited facet stack —
// xs:byte's [-128,127] bounds, xs:positiveInteger's minInclusive 1.
func TestEnumerationMemberValueSpaceMembership(t *testing.T) {
	cases := []struct {
		base     string
		member   string
		rejected bool
	}{
		{"byte", "200", true},
		{"byte", "100", false},
		{"byte", "-128", false},
		{"positiveInteger", "-5", true},
		{"positiveInteger", "0", true},
		{"positiveInteger", "5", false},
	}
	for _, c := range cases {
		t.Run(c.base+"/"+c.member, func(t *testing.T) {
			enum := xsd.NewEnumerationFacet([]xsd.EnumerationMember{
				xsd.NewEnumerationMember(c.member, nil, nil),
			})
			err := restrictBuiltin(t, c.base, enum)
			if !c.rejected {
				if err != nil {
					t.Fatalf("in-space enumeration member rejected: %v", err)
				}
				return
			}
			rule, ok := xsderr.RuleOf(err)
			if !ok || rule != "enumeration-valid-restriction" {
				t.Fatalf("rule = %q (ok=%v), want enumeration-valid-restriction; err=%v", rule, ok, err)
			}
		})
	}
}

// TestRestrictionCheckerSeededBuiltins is the regression guard for the
// whole seam: every builtin datatype Seed produces must itself pass the check it
// gates other types with, or the entry point is mis-specified rather than the
// schemas it rejects being invalid.
func TestRestrictionCheckerSeededBuiltins(t *testing.T) {
	idx, backend := seededIndex(t)
	checker := builtin.NewRestrictionChecker(backend)
	for _, name := range builtinNames(idx) {
		if err := checker.CheckRestriction(noSchema{}, idx[name]); err != nil {
			t.Errorf("seeded builtin xs:%s fails the restriction checker: %v", name, err)
		}
	}
}

// builtinNames returns the seeded local names in Types order (plus
// anySimpleType), so the loop above reports deterministically.
func builtinNames(idx map[string]*xsd.SimpleType) []string {
	names := make([]string, 0, len(idx))
	if _, ok := idx["anySimpleType"]; ok {
		names = append(names, "anySimpleType")
	}
	for i := range builtin.Types {
		if _, ok := idx[builtin.Types[i].Name]; ok {
			names = append(names, builtin.Types[i].Name)
		}
	}
	return names
}

// TestStringAcceptsEveryApplicableFacet walks the generated xs:string row and
// restricts xs:string with each facet that row declares applicable. It is the
// mutation guard on the FacetKind→FacetName bridge: a bridge case dropped for
// any of these kinds would read as "not applicable" and false-reject the very
// facet the spec table says applies.
func TestStringAcceptsEveryApplicableFacet(t *testing.T) {
	spec, ok := typeSpecByName("string")
	if !ok {
		t.Fatal("no generated row for xs:string")
	}
	for _, f := range spec.Facets {
		if f.Name == "assertions" {
			continue // {value} is a sequence of Assertion components, not lexical
		}
		if err := restrictBuiltin(t, "string", stringApplicableFacet(t, f.Name)); err != nil {
			t.Errorf("xs:string restriction with its own applicable facet %s rejected: %v", f.Name, err)
		}
	}
}

// stringApplicableFacet builds the facet component the table-driven walk
// restricts xs:string with for one generated facet row. enumeration is the one
// kind whose {value} is a sequence of EnumerationMember components rather than
// lexical strings, so it takes its own constructor and returns early.
func stringApplicableFacet(t *testing.T, name builtin.FacetName) xsd.Facet {
	t.Helper()
	if name == "enumeration" {
		return xsd.NewEnumerationFacet([]xsd.EnumerationMember{xsd.NewEnumerationMember("a", nil, nil)})
	}
	return xsd.NewFacet(kindOf(t, name), []string{stringFacetValue(name)}, false)
}

// typeSpecByName finds a generated row by name through the exported table.
func typeSpecByName(name string) (builtin.TypeSpec, bool) {
	for i := range builtin.Types {
		if builtin.Types[i].Name == name {
			return builtin.Types[i], true
		}
	}
	return builtin.TypeSpec{}, false
}

// kindOf maps a spec facet name to its xsd.FacetKind for the table-driven test.
func kindOf(t *testing.T, name builtin.FacetName) xsd.FacetKind {
	t.Helper()
	for k := xsd.FacetLength; k <= xsd.FacetMinScale; k++ {
		if k.String() == string(name) {
			return k
		}
	}
	t.Fatalf("no xsd.FacetKind for facet %q", name)
	return 0
}

// stringFacetValue returns a legal {value} for a facet applicable to xs:string.
func stringFacetValue(name builtin.FacetName) string {
	switch name {
	case "whiteSpace":
		return "collapse"
	case "pattern":
		return "a*"
	default:
		return "1"
	}
}

// TestRestrictionCheckerPatternSyntax pins the eager half of src-pattern-value
// (§4.3.4.3): the restriction-checking capability charges a malformed <pattern>
// value when the TYPE is built, with no literal ever validated against it. The
// three rejected patterns are the ones the W3C suite's simple041, simple042 and
// elemE007/8/9 fixtures carry.
func TestRestrictionCheckerPatternSyntax(t *testing.T) {
	cases := []struct {
		name     string
		pattern  string
		rejected bool
	}{
		{"hyphen opens a range", `[--z]*`, true},
		{"hyphen ends a range", `[!--]*`, true},
		{"omitted lower bound", `[0-9]{,5}`, true},
		{"well-formed", `[0-9]{1,5}`, false},
		// A block name production [96] admits but no block carries is allowed
		// by §G.4.2.4, not a defect in the schema: rejecting it would
		// false-reject a pattern Appendix G defines. §G.4.2.4 gives it the set of
		// all characters, which the lazy facet-compile path matches when a literal
		// is validated.
		{"unrecognized Unicode block", `\p{IsaA0-a9}*`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := restrictBuiltin(t, "string", xsd.NewFacet(xsd.FacetPattern, []string{c.pattern}, false))
			if !c.rejected {
				if err != nil {
					t.Fatalf("pattern %q rejected: %v", c.pattern, err)
				}
				return
			}
			rule, ok := xsderr.RuleOf(err)
			if !ok || rule != "src-pattern-value" {
				t.Fatalf("rule = %q (ok=%v), want src-pattern-value; err=%v", rule, ok, err)
			}
			if !strings.Contains(err.Error(), c.pattern) {
				t.Errorf("message %q does not quote the offending value %q", err.Error(), c.pattern)
			}
		})
	}
}

// TestRestrictionCheckerPatternSyntaxOwnFacetsOnly pins the operand choice:
// CheckPatternSyntax reads the type's OWN facets, never the accumulated
// {facets}. A malformed pattern belongs to the ONE type that declares it, and
// the same finalize walk visits that type itself; charging it again on every
// descendant would report one author's mistake N times, each at the wrong
// position.
func TestRestrictionCheckerPatternSyntaxOwnFacetsOnly(t *testing.T) {
	idx, backend := seededIndex(t)
	// A base carrying the bad pattern. NewSimpleType does not check pattern
	// syntax — the finalize walk does — so this base is constructible, and in a
	// real schema the SAME walk would reject it in its own right.
	bad, err := newCheckedSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:test", Local: "bad"},
		xsd.RestrictionDerivation{}, idx["string"],
		[]xsd.Facet{xsd.NewFacet(xsd.FacetPattern, []string{`[--z]*`}, false)}, nil)
	if err != nil {
		t.Fatalf("NewSimpleType(base): %v", err)
	}
	derived, err := newCheckedSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:test", Local: "derived"},
		xsd.RestrictionDerivation{}, bad,
		[]xsd.Facet{xsd.NewFacet(xsd.FacetMaxLength, []string{"4"}, false)}, nil)
	if err != nil {
		t.Fatalf("NewSimpleType(derived): %v", err)
	}
	checker := builtin.NewRestrictionChecker(backend)
	if err := checker.CheckRestriction(noSchema{}, derived); err != nil {
		t.Fatalf("the DERIVED type was charged for a pattern it inherits: %v", err)
	}
	if err := checker.CheckRestriction(noSchema{}, bad); err == nil {
		t.Fatal("the DECLARING type was not charged — the check reaches nothing at all")
	}
}

// TestSameStepBoundPairsFullCheck runs maxInclusive-maxExclusive (§4.3.8.4) and
// minInclusive-minExclusive (§4.3.9.4) over xs:decimal through both halves a
// finalized schema gets: CheckDerivation, then the restriction checker, at every
// step. Each same-step pair's {value}s satisfy every value-space SCC, so its
// rejection comes from the pair's own rule or from nothing. Each split pair's
// {value}s satisfy the valid-restriction and opposite-bound SCCs, so its
// acceptance is the pair check declining a pair it inherited half of.
func TestSameStepBoundPairsFullCheck(t *testing.T) {
	idx, backend := seededIndex(t)
	checker := builtin.NewRestrictionChecker(backend)
	f := func(kind xsd.FacetKind, v string) xsd.Facet { return xsd.NewFacet(kind, []string{v}, false) }
	cases := []struct {
		name     string
		steps    [][]xsd.Facet // own facets per derivation step over xs:decimal
		wantRule xsderr.Rule
	}{
		{"maxInclusive and maxExclusive at one step",
			[][]xsd.Facet{{f(xsd.FacetMaxInclusive, "5"), f(xsd.FacetMaxExclusive, "10")}}, "maxInclusive-maxExclusive"},
		{"minInclusive and minExclusive at one step",
			[][]xsd.Facet{{f(xsd.FacetMinInclusive, "5"), f(xsd.FacetMinExclusive, "1")}}, "minInclusive-minExclusive"},
		{"inherited maxInclusive, own maxExclusive",
			[][]xsd.Facet{{f(xsd.FacetMaxInclusive, "10")}, {f(xsd.FacetMaxExclusive, "5")}}, ""},
		{"inherited maxExclusive, own maxInclusive",
			[][]xsd.Facet{{f(xsd.FacetMaxExclusive, "10")}, {f(xsd.FacetMaxInclusive, "5")}}, ""},
		{"inherited minInclusive, own minExclusive",
			[][]xsd.Facet{{f(xsd.FacetMinInclusive, "1")}, {f(xsd.FacetMinExclusive, "5")}}, ""},
		{"inherited minExclusive, own minInclusive",
			[][]xsd.Facet{{f(xsd.FacetMinExclusive, "1")}, {f(xsd.FacetMinInclusive, "5")}}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := restrictSteps(t, checker, idx["decimal"], c.steps)
			if c.wantRule == "" {
				if err != nil {
					t.Fatalf("pair split across derivation steps rejected: %v", err)
				}
				return
			}
			rule, ok := xsderr.RuleOf(err)
			if !ok || rule != c.wantRule {
				t.Fatalf("rule = %q (ok=%v), want %q; err=%v", rule, ok, c.wantRule, err)
			}
		})
	}
}

// restrictSteps derives a restriction of base per element of steps, each
// carrying that element's own facets, and runs CheckDerivation and then
// checker on each, as a finalized schema does. It fails t where a step
// before the last is rejected, and returns the last step's error.
func restrictSteps(t *testing.T, checker xsd.SimpleTypeRestrictionChecker, base *xsd.SimpleType, steps [][]xsd.Facet) error {
	t.Helper()
	st := base
	var err error
	for i, own := range steps {
		st, err = newCheckedSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:test", Local: "step" + strconv.Itoa(i)},
			xsd.RestrictionDerivation{}, st, own, nil)
		if err == nil {
			err = checker.CheckRestriction(noSchema{}, st)
		}
		if err != nil && i < len(steps)-1 {
			t.Fatalf("ancestor step %d rejected: %v", i, err)
		}
	}
	return err
}

// TestDurationTieBounds runs the bound SCCs over xs:duration through
// restrictSteps on the pair §3.3.6.1's four reference dateTimes order equal
// but which is not identical, P22M31D and P23M: strict's Cmp answers it
// Incomparable, never Less nor Equal, so neither a same-step opposite-bound
// SCC nor a valid-restriction SCC is violated. The same-step rows are
// rightly accepted. The three inherited-bound P22M31D rows are rejected under
// cos-st-restricts: each P23M base bound excludes P22M31D from the base's
// value space, which §4.3.7.2 (own maxInclusive) and §4.3.10.2 (own
// minInclusive) require the own {value} to be in. The identical pair P1Y and
// P12M, which Cmp answers Equal, is rejected under the same-step and
// valid-restriction SCCs.
func TestDurationTieBounds(t *testing.T) {
	idx, backend := seededIndex(t)
	checker := builtin.NewRestrictionChecker(backend)
	f := func(kind xsd.FacetKind, v string) xsd.Facet { return xsd.NewFacet(kind, []string{v}, false) }
	cases := []struct {
		name     string
		steps    [][]xsd.Facet // own facets per derivation step over xs:duration
		wantRule xsderr.Rule
	}{
		{"minExclusive P22M31D and maxInclusive P23M at one step",
			[][]xsd.Facet{{f(xsd.FacetMinExclusive, "P22M31D"), f(xsd.FacetMaxInclusive, "P23M")}}, ""},
		{"minInclusive P22M31D and maxExclusive P23M at one step",
			[][]xsd.Facet{{f(xsd.FacetMinInclusive, "P22M31D"), f(xsd.FacetMaxExclusive, "P23M")}}, ""},
		{"inherited maxExclusive P23M, own maxInclusive P22M31D",
			[][]xsd.Facet{{f(xsd.FacetMaxExclusive, "P23M")}, {f(xsd.FacetMaxInclusive, "P22M31D")}}, "cos-st-restricts"},
		{"inherited maxExclusive P23M, own minInclusive P22M31D",
			[][]xsd.Facet{{f(xsd.FacetMaxExclusive, "P23M")}, {f(xsd.FacetMinInclusive, "P22M31D")}}, "cos-st-restricts"},
		{"inherited minExclusive P23M, own maxInclusive P22M31D",
			[][]xsd.Facet{{f(xsd.FacetMinExclusive, "P23M")}, {f(xsd.FacetMaxInclusive, "P22M31D")}}, "cos-st-restricts"},
		{"minExclusive P1Y and maxInclusive P12M at one step",
			[][]xsd.Facet{{f(xsd.FacetMinExclusive, "P1Y"), f(xsd.FacetMaxInclusive, "P12M")}}, "minExclusive-less-than-maxInclusive"},
		{"minInclusive P1Y and maxExclusive P12M at one step",
			[][]xsd.Facet{{f(xsd.FacetMinInclusive, "P1Y"), f(xsd.FacetMaxExclusive, "P12M")}}, "minInclusive-less-than-maxExclusive"},
		{"inherited maxExclusive P1Y, own maxInclusive P12M",
			[][]xsd.Facet{{f(xsd.FacetMaxExclusive, "P1Y")}, {f(xsd.FacetMaxInclusive, "P12M")}}, "maxInclusive-valid-restriction"},
		{"inherited maxExclusive P1Y, own minInclusive P12M",
			[][]xsd.Facet{{f(xsd.FacetMaxExclusive, "P1Y")}, {f(xsd.FacetMinInclusive, "P12M")}}, "minInclusive-valid-restriction"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := restrictSteps(t, checker, idx["duration"], c.steps)
			if c.wantRule == "" {
				if err != nil {
					t.Fatalf("a same-step pair Cmp answers Incomparable rejected: %v", err)
				}
				return
			}
			rule, ok := xsderr.RuleOf(err)
			if !ok || rule != c.wantRule {
				t.Fatalf("rule = %q (ok=%v), want %q; err=%v", rule, ok, c.wantRule, err)
			}
		})
	}
}

// TestBoundOutsideBaseValueSpace runs cos-st-restricts clause 1.3.2 for an own
// bound {value} that an inherited bound excludes from the {base type
// definition}'s value space (§4.3.7.2–§4.3.10.2) by being Incomparable with
// it, through restrictSteps over a base column. The accepted rows guard against
// over-charging: comparable members of a duration base, the same-kind
// equal-exclusive {value} §4.3.8/§4.3.9 admit, and a tighter decimal bound.
// The doubly failing dateTime row is charged at its first failing base facet in
// EffectiveFacets order, the incomparable minInclusive, ahead of the
// minExclusive whose maxInclusive-valid-restriction clause 4 it also violates.
func TestBoundOutsideBaseValueSpace(t *testing.T) {
	idx, backend := seededIndex(t)
	checker := builtin.NewRestrictionChecker(backend)
	f := func(kind xsd.FacetKind, v string) xsd.Facet { return xsd.NewFacet(kind, []string{v}, false) }
	cases := []struct {
		name     string
		base     string
		steps    [][]xsd.Facet // own facets per derivation step over base
		wantRule xsderr.Rule
	}{
		{"P1M as maxInclusive under inherited maxExclusive P30D", "duration",
			[][]xsd.Facet{{f(xsd.FacetMaxExclusive, "P30D")}, {f(xsd.FacetMaxInclusive, "P1M")}}, "cos-st-restricts"},
		{"P1M as minInclusive under inherited maxExclusive P30D", "duration",
			[][]xsd.Facet{{f(xsd.FacetMaxExclusive, "P30D")}, {f(xsd.FacetMinInclusive, "P1M")}}, "cos-st-restricts"},
		{"P1M as maxInclusive under inherited minExclusive P30D", "duration",
			[][]xsd.Facet{{f(xsd.FacetMinExclusive, "P30D")}, {f(xsd.FacetMaxInclusive, "P1M")}}, "cos-st-restricts"},
		{"P1M as maxInclusive under inherited maxInclusive P30D", "duration",
			[][]xsd.Facet{{f(xsd.FacetMaxInclusive, "P30D")}, {f(xsd.FacetMaxInclusive, "P1M")}}, "cos-st-restricts"},
		{"untimezoned dateTime as maxInclusive under inherited timezoned maxInclusive", "dateTime",
			[][]xsd.Facet{{f(xsd.FacetMaxInclusive, "2000-01-01T00:00:00Z")}, {f(xsd.FacetMaxInclusive, "2000-01-01T05:00:00")}}, "cos-st-restricts"},
		{"untimezoned dateTime incomparable with the first inherited bound and below the second", "dateTime",
			[][]xsd.Facet{{f(xsd.FacetMinInclusive, "1999-12-31T20:00:00Z")}, {f(xsd.FacetMinExclusive, "2000-01-02T00:00:00Z")},
				{f(xsd.FacetMaxInclusive, "2000-01-01T05:00:00")}}, "cos-st-restricts"},
		{"NaN as maxInclusive under inherited maxInclusive 10", "float",
			[][]xsd.Facet{{f(xsd.FacetMaxInclusive, "10")}, {f(xsd.FacetMaxInclusive, "NaN")}}, "cos-st-restricts"},
		{"P29D as maxInclusive under inherited maxInclusive P30D", "duration",
			[][]xsd.Facet{{f(xsd.FacetMaxInclusive, "P30D")}, {f(xsd.FacetMaxInclusive, "P29D")}}, ""},
		{"P30D as maxInclusive under inherited maxInclusive P30D", "duration",
			[][]xsd.Facet{{f(xsd.FacetMaxInclusive, "P30D")}, {f(xsd.FacetMaxInclusive, "P30D")}}, ""},
		{"maxExclusive 10 under inherited maxExclusive 10", "decimal",
			[][]xsd.Facet{{f(xsd.FacetMaxExclusive, "10")}, {f(xsd.FacetMaxExclusive, "10")}}, ""},
		{"minExclusive 10 under inherited minExclusive 10", "decimal",
			[][]xsd.Facet{{f(xsd.FacetMinExclusive, "10")}, {f(xsd.FacetMinExclusive, "10")}}, ""},
		{"maxInclusive 5 under inherited maxInclusive 10", "decimal",
			[][]xsd.Facet{{f(xsd.FacetMaxInclusive, "10")}, {f(xsd.FacetMaxInclusive, "5")}}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := restrictSteps(t, checker, idx[c.base], c.steps)
			if c.wantRule == "" {
				if err != nil {
					t.Fatalf("an own bound in the base's value space rejected: %v", err)
				}
				return
			}
			rule, ok := xsderr.RuleOf(err)
			if !ok || rule != c.wantRule {
				t.Fatalf("rule = %q (ok=%v), want %q; err=%v", rule, ok, c.wantRule, err)
			}
		})
	}
}

// TestBoundOutsideBaseValueSpaceMessage pins the whole Msg of the
// cos-st-restricts charge, so its subject (the own facet and {value}) and its
// object (the base facet and {value}) cannot trade places.
func TestBoundOutsideBaseValueSpaceMessage(t *testing.T) {
	idx, backend := seededIndex(t)
	checker := builtin.NewRestrictionChecker(backend)
	err := restrictSteps(t, checker, idx["duration"], [][]xsd.Facet{
		{xsd.NewFacet(xsd.FacetMinExclusive, []string{"P30D"}, false)},
		{xsd.NewFacet(xsd.FacetMaxInclusive, []string{"P1M"}, false)},
	})
	var e *xsderr.Error
	if !errors.As(err, &e) {
		t.Fatalf("want an *xsderr.Error, got %v", err)
	}
	const want = `simple type restriction's own maxInclusive {value} "P1M" is incomparable with the {base type definition}'s minExclusive {value} "P30D", so it is not in the value space of the {base type definition}, which cos-st-restricts clause 1.3.2 requires`
	if e.Msg != want {
		t.Fatalf("Msg =\n%s\nwant\n%s", e.Msg, want)
	}
}

// TestBoundOutsideBaseNonBoundFacets runs value's checkBoundInBaseFacets
// through restrictSteps: the base facets at the first step or built in, the own
// bound at the last.
//
// The decimal pattern rows run CheckFacetRestriction's by-value pattern test. `100`
// under pattern `[0-9]{1,2}` is rejected, with or without an enumeration at
// that step, whose EffectiveFacets order puts the pattern ahead of the
// enumeration, so the pattern is charged. `10` under `[0-9]+\.[0-9]` and the
// integer `1.0` row are accepted because the forms `10.0` and `1` match, though
// neither spelling does. `0` under `\+?|1` is rejected: `+` and the empty string
// are no forms of 0. The maxExclusive `100` under pattern `[0-9]{1,2}` and an
// equal maxExclusive is §4.3.8's carve-out, never asked of the pattern. The
// row past the search budget stays accepted though no form of 0 matches both
// `0{0,30}0{0,30}` and `0{61,70}`: its steps' product needs more program
// counter tuples than the search generates (the GAP(value) at
// checkBoundInBaseFacets, #4828). The eight digitSumStep steps reach 10^8 tuples
// on the first digit of a form of 0, so the search stops at its budget there;
// the row pins that construction completes, and its accept is the spec's answer
// too, since `00` matches every step. The row whose step adds `0{1001}`, past
// regex.Translate's repeat ceiling, to `[0-9]{1,2}` stays accepted though no form
// of 100 matches either member: the step is not decided (the GAP(value) at
// checkBoundInBaseFacets, #1474). The float row stays accepted: a float base's
// pattern is not decided (the GAP(value) at checkBoundInBaseFacets, #4827), and no
// form of 100 matches `[0-9]`. The equal maxExclusive and minExclusive rows are
// §4.3.8/§4.3.9's carve-out; the maxExclusive row over an equal base maxInclusive,
// and the maxInclusive row over an equal base maxInclusive, are not carved.
//
// The precisionDecimal rows run a base maxScale, minScale or totalDigits facet. A bound
// {value} must be equal to some value in the base's value space, and "equal" is
// the equality relation, not identity (xmlschema11-2.md:243), which for
// precisionDecimal compares ·numericalValue· alone (xsd-precisionDecimal.md:91):
// 1.50 = 1.5 = 1.500. So maxScale m excludes a {value} only when every equal
// value's ·scale· exceeds m: 1.5 under maxScale 0, -1.25 under maxScale 1 and
// 150 (= 1.5E2, ·scale· -1) under maxScale -2 are rejected; 1.0, 0.0, 0E-9 and
// -1.50 have an equal value within the limit and are accepted, as 100 (= 1E2,
// ·scale· -2) is under maxScale -1. INF, whose ·scale· is absent, passes
// clause 2 of cvc-maxScale-valid. minScale alone excludes no {value}: a finite
// one equals values of every larger ·scale·, so 1.5 and 1.50 are accepted under
// minScale 2 and 1.5 under minScale 0, and INF passes clause 2. The maxExclusive
// 1.5 under maxScale 0 and an equal maxExclusive is §4.3.8's carve-out, never
// asked of maxScale, though the same bound without the base maxExclusive is
// rejected.
//
// totalDigits t excludes a finite nonzero {value} only when every equal value's
// digit count exceeds t (cvc-totalDigits-valid clause 2,
// xsd-precisionDecimal.md:150): under totalDigits 2, 1.50 and -1.50 are accepted
// by their equals 1.5 and -1.5, 150 by 1.5E2, and 1500E99999999999999999999999 by
// 15 at a ·scale· past int64's range, while 1.25 and 1.250, whose equals have at
// least 3 digits, are rejected. 0.00 and INF pass clause 1. The maxExclusive 1.25
// under an equal maxExclusive is §4.3.8's carve-out. xs:decimal's equality is
// identity, so its 1.5 and 1.25 rows are answered by the {value}'s own digits.
//
// GAP(value): 1.5 and 1.50 under minScale 2 and totalDigits 2 are accepted
// though no value equal to either passes both facets, since
// checkBoundInBaseFacets asks each alone (#4843).
func TestBoundOutsideBaseNonBoundFacets(t *testing.T) {
	idx, backend := seededIndex(t)
	checker := builtin.NewRestrictionChecker(backend)
	f := func(kind xsd.FacetKind, v string) xsd.Facet { return xsd.NewFacet(kind, []string{v}, false) }
	enum := func(vs ...string) xsd.Facet {
		members := make([]xsd.EnumerationMember, 0, len(vs))
		for _, v := range vs {
			members = append(members, xsd.NewEnumerationMember(v, nil, nil))
		}
		return xsd.NewEnumerationFacet(members)
	}
	// digitSumStep's program holds ten program counters after one digit, one
	// per member.
	const digitSumStep = `[0-9]0|[0-8]1|[0-7]2|[0-6]3|[0-5]4|[0-4]5|[0-3]6|[0-2]7|[0-1]8|09`
	cases := []struct {
		name     string
		base     string
		steps    [][]xsd.Facet // own facets per derivation step over base
		wantRule xsderr.Rule
	}{
		{"maxInclusive 3 under enumeration 1 and 5", "decimal",
			[][]xsd.Facet{{enum("1", "5")}, {f(xsd.FacetMaxInclusive, "3")}}, "cos-st-restricts"},
		{"maxInclusive 100 under totalDigits 2", "decimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, "100")}}, "cos-st-restricts"},
		{"minInclusive 1.5 under fractionDigits 0", "decimal",
			[][]xsd.Facet{{f(xsd.FacetFractionDigits, "0")}, {f(xsd.FacetMinInclusive, "1.5")}}, "cos-st-restricts"},
		{"untimezoned maxInclusive under explicitTimezone required", "dateTime",
			[][]xsd.Facet{{f(xsd.FacetExplicitTimezone, "required")}, {f(xsd.FacetMaxInclusive, "2000-01-01T00:00:00")}}, "cos-st-restricts"},
		{"maxInclusive 1.5 under xs:integer", "integer",
			[][]xsd.Facet{{f(xsd.FacetMaxInclusive, "1.5")}}, "cos-st-restricts"},
		{"untimezoned maxInclusive under xs:dateTimeStamp", "dateTimeStamp",
			[][]xsd.Facet{{f(xsd.FacetMaxInclusive, "2000-01-01T00:00:00")}}, "cos-st-restricts"},
		{"maxInclusive 100 under pattern", "decimal",
			[][]xsd.Facet{{f(xsd.FacetPattern, "[0-9]{1,2}")}, {f(xsd.FacetMaxInclusive, "100")}}, "cos-st-restricts"},
		{"maxInclusive 0 under pattern admitting a sign alone", "decimal",
			[][]xsd.Facet{{f(xsd.FacetPattern, `\+?|1`)}, {f(xsd.FacetMaxInclusive, "0")}}, "cos-st-restricts"},
		{"maxInclusive 100 under pattern and enumeration 1 and 5", "decimal",
			[][]xsd.Facet{{f(xsd.FacetPattern, "[0-9]{1,2}"), enum("1", "5")}, {f(xsd.FacetMaxInclusive, "100")}}, "cos-st-restricts"},
		{"maxExclusive 100 under totalDigits 2 and maxInclusive 100", "decimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2"), f(xsd.FacetMaxInclusive, "100")}, {f(xsd.FacetMaxExclusive, "100")}}, "cos-st-restricts"},
		{"maxInclusive 100 under totalDigits 2 and maxInclusive 100", "decimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2"), f(xsd.FacetMaxInclusive, "100")}, {f(xsd.FacetMaxInclusive, "100")}}, "cos-st-restricts"},
		{"maxInclusive 5 under enumeration 1 and 5", "decimal",
			[][]xsd.Facet{{enum("1", "5")}, {f(xsd.FacetMaxInclusive, "5")}}, ""},
		{"maxInclusive 99 under totalDigits 2", "decimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, "99")}}, ""},
		{"timezoned maxInclusive under explicitTimezone required", "dateTime",
			[][]xsd.Facet{{f(xsd.FacetExplicitTimezone, "required")}, {f(xsd.FacetMaxInclusive, "2000-01-01T00:00:00Z")}}, ""},
		{"maxInclusive 50 under pattern", "decimal",
			[][]xsd.Facet{{f(xsd.FacetPattern, "[0-9]{1,2}")}, {f(xsd.FacetMaxInclusive, "50")}}, ""},
		{"maxInclusive 10 under pattern requiring a fraction digit", "decimal",
			[][]xsd.Facet{{f(xsd.FacetPattern, `[0-9]+\.[0-9]`)}, {f(xsd.FacetMaxInclusive, "10")}}, ""},
		{"maxExclusive 100 under pattern and maxExclusive 100", "decimal",
			[][]xsd.Facet{{f(xsd.FacetPattern, "[0-9]{1,2}"), f(xsd.FacetMaxExclusive, "100")}, {f(xsd.FacetMaxExclusive, "100")}}, ""},
		{"maxInclusive 100 under pattern over xs:float", "float",
			[][]xsd.Facet{{f(xsd.FacetPattern, "[0-9]")}, {f(xsd.FacetMaxInclusive, "100")}}, ""},
		{"maxInclusive 1.0 under xs:integer", "integer",
			[][]xsd.Facet{{f(xsd.FacetMaxInclusive, "1.0")}}, ""},
		{"maxInclusive 0 under pattern steps past the search budget", "decimal",
			[][]xsd.Facet{{f(xsd.FacetPattern, "0{0,30}0{0,30}")}, {f(xsd.FacetPattern, "0{0,30}0{0,30}")},
				{f(xsd.FacetPattern, "0{0,30}0{0,30}")}, {f(xsd.FacetPattern, "0{61,70}")}, {f(xsd.FacetMaxInclusive, "0")}}, ""},
		{"maxInclusive 100 under a pattern step regex.Translate refuses a member of", "decimal",
			[][]xsd.Facet{{xsd.NewFacet(xsd.FacetPattern, []string{"[0-9]{1,2}", "0{1001}"}, false)}, {f(xsd.FacetMaxInclusive, "100")}}, ""},
		{"maxInclusive 0 under eight pattern steps with ten counters per digit", "decimal",
			append(slices.Repeat([][]xsd.Facet{{f(xsd.FacetPattern, digitSumStep)}}, 8), []xsd.Facet{f(xsd.FacetMaxInclusive, "0")}), ""},
		{"maxExclusive 100 under totalDigits 2 and maxExclusive 100", "decimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2"), f(xsd.FacetMaxExclusive, "100")}, {f(xsd.FacetMaxExclusive, "100")}}, ""},
		{"minExclusive -100 under totalDigits 2 and minExclusive -100", "decimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2"), f(xsd.FacetMinExclusive, "-100")}, {f(xsd.FacetMinExclusive, "-100")}}, ""},
		{"maxInclusive 1.5 under maxScale 0", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "0")}, {f(xsd.FacetMaxInclusive, "1.5")}}, "cos-st-restricts"},
		{"maxInclusive 1 under maxScale 0", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "0")}, {f(xsd.FacetMaxInclusive, "1")}}, ""},
		{"maxInclusive 1.0 under maxScale 0", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "0")}, {f(xsd.FacetMaxInclusive, "1.0")}}, ""},
		{"maxInclusive 0.0 under maxScale 0", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "0")}, {f(xsd.FacetMaxInclusive, "0.0")}}, ""},
		{"maxInclusive INF under maxScale 0", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "0")}, {f(xsd.FacetMaxInclusive, "INF")}}, ""},
		{"maxInclusive INF under minScale 2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMinScale, "2")}, {f(xsd.FacetMaxInclusive, "INF")}}, ""},
		{"minInclusive 1.5 under minScale 2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMinScale, "2")}, {f(xsd.FacetMinInclusive, "1.5")}}, ""},
		{"minInclusive 1.5 under minScale 0", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMinScale, "0")}, {f(xsd.FacetMinInclusive, "1.5")}}, ""},
		{"minInclusive 1.50 under minScale 2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMinScale, "2")}, {f(xsd.FacetMinInclusive, "1.50")}}, ""},
		{"maxExclusive 1.5 under maxScale 0 and maxExclusive 1.5", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "0"), f(xsd.FacetMaxExclusive, "1.5")}, {f(xsd.FacetMaxExclusive, "1.5")}}, ""},
		{"maxExclusive 1.5 under maxScale 0", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "0")}, {f(xsd.FacetMaxExclusive, "1.5")}}, "cos-st-restricts"},
		{"maxInclusive 100 under maxScale -1", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "-1")}, {f(xsd.FacetMaxInclusive, "100")}}, ""},
		{"maxInclusive 1E2 under maxScale -1", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "-1")}, {f(xsd.FacetMaxInclusive, "1E2")}}, ""},
		{"maxInclusive 150 under maxScale -2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "-2")}, {f(xsd.FacetMaxInclusive, "150")}}, "cos-st-restricts"},
		{"maxInclusive 0E-9 under maxScale -3", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "-3")}, {f(xsd.FacetMaxInclusive, "0E-9")}}, ""},
		{"maxInclusive -1.50 under maxScale 1", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "1")}, {f(xsd.FacetMaxInclusive, "-1.50")}}, ""},
		{"maxInclusive -1.25 under maxScale 1", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMaxScale, "1")}, {f(xsd.FacetMaxInclusive, "-1.25")}}, "cos-st-restricts"},
		{"maxInclusive 1.5 under minScale 2 and totalDigits 2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMinScale, "2"), f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, "1.5")}}, ""},
		{"maxInclusive 1.5 under totalDigits 2", "decimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, "1.5")}}, ""},
		{"maxInclusive 1.25 under totalDigits 2", "decimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, "1.25")}}, "cos-st-restricts"},
		{"maxInclusive 1.50 under totalDigits 2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, "1.50")}}, ""},
		{"maxInclusive 150 under totalDigits 2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, "150")}}, ""},
		{"maxInclusive 1.5E2 under totalDigits 2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, "1.5E2")}}, ""},
		{"maxInclusive 1500E99999999999999999999999 under totalDigits 2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, "1500E99999999999999999999999")}}, ""},
		{"minInclusive -1.50 under totalDigits 2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMinInclusive, "-1.50")}}, ""},
		{"maxInclusive 1.25 under totalDigits 2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, "1.25")}}, "cos-st-restricts"},
		{"maxInclusive 1.250 under totalDigits 2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, "1.250")}}, "cos-st-restricts"},
		{"maxInclusive 0.00 under totalDigits 1", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "1")}, {f(xsd.FacetMaxInclusive, "0.00")}}, ""},
		{"maxInclusive INF under totalDigits 1", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "1")}, {f(xsd.FacetMaxInclusive, "INF")}}, ""},
		{"maxExclusive 1.25 under totalDigits 2 and maxExclusive 1.25", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetTotalDigits, "2"), f(xsd.FacetMaxExclusive, "1.25")}, {f(xsd.FacetMaxExclusive, "1.25")}}, ""},
		{"maxInclusive 1.50 under minScale 2 and totalDigits 2", "precisionDecimal",
			[][]xsd.Facet{{f(xsd.FacetMinScale, "2"), f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, "1.50")}}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := restrictSteps(t, checker, idx[c.base], c.steps)
			if c.wantRule == "" {
				if err != nil {
					t.Fatalf("an own bound in the base's value space rejected: %v", err)
				}
				return
			}
			rule, ok := xsderr.RuleOf(err)
			if !ok || rule != c.wantRule {
				t.Fatalf("rule = %q (ok=%v), want %q; err=%v", rule, ok, c.wantRule, err)
			}
		})
	}
}

// TestBoundOutsideBaseNonBoundFacetsMessage pins the whole rejection text of
// the cos-st-restricts charge, so its subject (the own facet and {value}) leads
// and the excluding facet's verdict follows as its wrapped cause. The
// totalDigits row's {value} is written with surrounding spaces: the subject
// quotes it as written, the cause the whiteSpace-collapsed literal the base's
// facet was asked of. The pattern-and-enumeration row's cause is the pattern
// step's, which EffectiveFacets puts ahead of the enumeration; the two-step
// pattern row's cause names the later step, the first whose conjunction with
// the earlier one no form of the value matches.
func TestBoundOutsideBaseNonBoundFacetsMessage(t *testing.T) {
	idx, backend := seededIndex(t)
	checker := builtin.NewRestrictionChecker(backend)
	f := func(kind xsd.FacetKind, v string) xsd.Facet { return xsd.NewFacet(kind, []string{v}, false) }
	cases := []struct {
		name  string
		steps [][]xsd.Facet // own facets per derivation step over xs:decimal
		want  string
	}{
		{"totalDigits", [][]xsd.Facet{{f(xsd.FacetTotalDigits, "2")}, {f(xsd.FacetMaxInclusive, " 100 ")}},
			`simple type restriction's own maxInclusive {value} " 100 " is not in the value space of the simple type {urn:test}step0, which cos-st-restricts clause 1.3.2 requires: [cvc-totalDigits-valid] "100" has 3 totalDigits, exceeding facet limit 2, which cvc-totalDigits-valid forbids`},
		{"pattern and enumeration",
			[][]xsd.Facet{{f(xsd.FacetPattern, "[0-9]{1,2}"), xsd.NewEnumerationFacet([]xsd.EnumerationMember{xsd.NewEnumerationMember("1", nil, nil)})},
				{f(xsd.FacetMaxInclusive, "100")}},
			`simple type restriction's own maxInclusive {value} "100" is not in the value space of the simple type {urn:test}step0, which cos-st-restricts clause 1.3.2 requires: [cvc-pattern-valid] the value "100" denotes has no lexical form that matches a member of the pattern facet of the simple type {urn:test}step0, whose {value} holds "[0-9]{1,2}", but cvc-pattern-valid requires one form to match`},
		{"two pattern steps",
			[][]xsd.Facet{{f(xsd.FacetPattern, "[0-9]+")}, {f(xsd.FacetPattern, `[0-9]\.[0-9]`)}, {f(xsd.FacetMaxInclusive, "1")}},
			`simple type restriction's own maxInclusive {value} "1" is not in the value space of the simple type {urn:test}step1, which cos-st-restricts clause 1.3.2 requires: [cvc-pattern-valid] the value "1" denotes has no lexical form that matches every earlier pattern facet and a member of the pattern facet of the simple type {urn:test}step1, whose {value} holds "[0-9]\.[0-9]", but cvc-pattern-valid requires one form to match every pattern facet`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := restrictSteps(t, checker, idx["decimal"], c.steps)
			var e *xsderr.Error
			if !errors.As(err, &e) {
				t.Fatalf("want an *xsderr.Error, got %v", err)
			}
			if e.Msg != c.want {
				t.Fatalf("Msg =\n%s\nwant\n%s", e.Msg, c.want)
			}
		})
	}
}
