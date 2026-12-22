package value

import (
	"errors"
	"math/big"
	"testing"

	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// TestLengthExemptPrimitive checks the clause-1.3 predicate (cvc-length-valid
// §4.3.1.3, cvc-minLength-valid §4.3.2.3, cvc-maxLength-valid §4.3.3.3): only a
// QName or NOTATION {primitive type definition} is exempt, keyed off the atomic
// {variety}'s Primitive — a derivation of QName/NOTATION is still exempt, while
// string and a non-atomic type are not, and the predicate never panics.
func TestLengthExemptPrimitive(t *testing.T) {
	qnamePrim := primType(t, "QName", "collapse")
	notationPrim := primType(t, "NOTATION", "collapse")
	stringPrim := primType(t, "string", "preserve")

	derivedQName, err := newCheckedSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:test", Local: "myqname"},
		xsd.RestrictionDerivation{}, qnamePrim, nil, nil)
	if err != nil {
		t.Fatalf("NewSimpleType(myqname): %v", err)
	}

	cases := []struct {
		name string
		st   *xsd.SimpleType
		want bool
	}{
		{"QName primitive", qnamePrim, true},
		{"NOTATION primitive", notationPrim, true},
		{"QName restriction", derivedQName, true},
		{"string primitive", stringPrim, false},
	}
	for _, c := range cases {
		if got, err := lengthExemptPrimitive(noSchema{}, c.st); err != nil || got != c.want {
			t.Errorf("lengthExemptPrimitive(noSchema{}, %s) = %v, want %v", c.name, got, c.want)
		}
	}

	// A nil {variety} (xs:anySimpleType) is non-atomic: not exempt, no panic.
	if got, err := lengthExemptPrimitive(noSchema{}, xsd.AnySimpleType()); err != nil || got {
		t.Error("lengthExemptPrimitive(noSchema{}, anySimpleType) = true, want false (non-atomic variety)")
	}
}

// scaledStub is a test-only value.Scaled: a numeric value carrying an explicit
// ·scale·, or, with a nil scale, a special whose ·scale· is absent — modeling
// precisionDecimal's numeric vs NaN/±INF arms without pulling in the strict
// backend.
type scaledStub struct{ scale *big.Int }

func (s scaledStub) Scale() (*big.Int, bool) {
	if s.scale == nil {
		return nil, false
	}
	return new(big.Int).Set(s.scale), true
}

// scaled is a scaledStub whose ·scale· is n.
func scaled(n int64) scaledStub { return scaledStub{scale: big.NewInt(n)} }

// A LeastScaled is a Scaled: its doc's "its ·scale·" is the one Scale reports.
var _ Scaled = LeastScaled(nil)

// leastScaledStub is a test-only LeastScaled: a scaledStub that also reports
// least, the least ·scale· of an equal value, or, with a nil least, that none is
// least.
type leastScaledStub struct {
	scaledStub
	least *big.Int
}

func (s leastScaledStub) LeastScale() (*big.Int, bool) {
	if s.least == nil {
		return nil, false
	}
	return new(big.Int).Set(s.least), true
}

// TestScaleFacetCheckValue exercises both polarities of both scale facets
// (cvc-maxScale-valid xsd-precisionDecimal.md §4.2.3, cvc-minScale-valid §4.3.3)
// and the vacuous-pass clause: a special value whose ·scale· is absent is
// facet-valid w.r.t. both facets regardless of {value}. Facet {value}s cover a
// negative bound too — proving the integer (not nonNegativeInteger) domain.
func TestScaleFacetCheckValue(t *testing.T) {
	cases := []struct {
		name     string
		kind     xsd.FacetKind
		limit    string
		v        scaledStub
		wantRule xsderr.Rule // "" means accept
	}{
		{"maxScale within bound", xsd.FacetMaxScale, "2", scaled(2), ""},
		{"maxScale below bound", xsd.FacetMaxScale, "2", scaled(1), ""},
		{"maxScale exceeds bound", xsd.FacetMaxScale, "2", scaled(3), "cvc-maxScale-valid"},
		{"maxScale negative bound rejects", xsd.FacetMaxScale, "-1", scaled(0), "cvc-maxScale-valid"},
		{"maxScale negative bound accepts", xsd.FacetMaxScale, "-1", scaled(-2), ""},
		{"minScale within bound", xsd.FacetMinScale, "2", scaled(2), ""},
		{"minScale above bound", xsd.FacetMinScale, "2", scaled(3), ""},
		{"minScale below bound", xsd.FacetMinScale, "2", scaled(1), "cvc-minScale-valid"},
		{"minScale negative bound accepts", xsd.FacetMinScale, "-1", scaled(-1), ""},
		{"minScale negative bound rejects", xsd.FacetMinScale, "-1", scaled(-2), "cvc-minScale-valid"},
		// Vacuous pass (clause 2): a special (absent ·scale·) passes both facets
		// regardless of {value}, even a bound that would reject any numeric scale.
		{"maxScale special vacuous", xsd.FacetMaxScale, "-5", scaledStub{}, ""},
		{"minScale special vacuous", xsd.FacetMinScale, "5", scaledStub{}, ""},
	}
	for _, c := range cases {
		sf, err := newScaleFacet(xsd.NewFacet(c.kind, []string{c.limit}, false))
		if err != nil {
			t.Fatalf("%s: newScaleFacet: %v", c.name, err)
		}
		got := sf.checkValue(checked{v: c.v, normalized: "1.000"})
		if c.wantRule == "" {
			if got != nil {
				t.Errorf("%s: checkValue = %v, want accept", c.name, got)
			}
			continue
		}
		if got == nil {
			t.Errorf("%s: checkValue = nil, want reject with %s", c.name, c.wantRule)
			continue
		}
		if r, _ := xsderr.RuleOf(got); r != c.wantRule {
			t.Errorf("%s: checkValue charged %s, want %s", c.name, r, c.wantRule)
		}
	}
}

// TestLeastScaleFacetCheckValue runs the bound cross-check's maxScale stage
// over stubs under maxScale 0: it charges only a LeastScaled value whose least
// ·scale· exceeds the {value}, never the value's own ·scale· (5 in every row),
// and passes a value that is not LeastScaled or for which none is least. The
// charged row pins its whole message.
func TestLeastScaleFacetCheckValue(t *testing.T) {
	lf, err := newLeastScaleFacet(xsd.NewFacet(xsd.FacetMaxScale, []string{"0"}, false))
	if err != nil {
		t.Fatalf("newLeastScaleFacet: %v", err)
	}
	cases := []struct {
		name string
		v    Value
		want string // "" means accepted
	}{
		{"Scaled only", scaled(5), ""},
		{"least 1", leastScaledStub{scaled(5), big.NewInt(1)}, `"1.50000" equals no value whose scale is at most 0, the maxScale facet's {value}, but cvc-maxScale-valid clause 1 admits only such a value`},
		{"least 0", leastScaledStub{scaled(5), big.NewInt(0)}, ""},
		{"none least", leastScaledStub{scaled(5), nil}, ""},
	}
	for _, c := range cases {
		got := lf.checkValue(checked{v: c.v, normalized: "1.50000"})
		if c.want == "" {
			if got != nil {
				t.Errorf("%s: checkValue = %v, want accept", c.name, got)
			}
			continue
		}
		var e *xsderr.Error
		if !errors.As(got, &e) || e.Rule != ruleCvcMaxScaleValid || e.Msg != c.want {
			t.Errorf("%s: checkValue = %v, want [%s] %s", c.name, got, ruleCvcMaxScaleValid, c.want)
		}
	}
}

// TestLeastDigitsFacetCheckValue runs the bound cross-check's totalDigits stage
// over stubs under totalDigits 2. A value that is not Scaled is answered by its
// own digit count, and one that is not DigitCounted by cos-applicable-facets;
// a Scaled one is charged only where it is LeastScaled and its count less
// (·scale· - least ·scale·) exceeds the {value}. Each charged row pins its
// whole message.
func TestLeastDigitsFacetCheckValue(t *testing.T) {
	lf, err := newLeastDigitsFacet(xsd.NewFacet(xsd.FacetTotalDigits, []string{"2"}, false))
	if err != nil {
		t.Fatalf("newLeastDigitsFacet: %v", err)
	}
	type countedScaled struct {
		digitsStub
		scaledStub
	}
	type countedLeastScaled struct {
		digitsStub
		leastScaledStub
	}
	three := digitsStub{total: 3}
	cases := []struct {
		name     string
		v        Value
		wantRule xsderr.Rule // "" means accepted
		wantMsg  string
	}{
		{"not Scaled, own count 3", three, ruleCvcTotalDigitsValid,
			`"1.25" has 3 totalDigits, exceeding facet limit 2, which cvc-totalDigits-valid forbids`},
		{"not Scaled, own count 2", digitsStub{total: 2}, "", ""},
		{"Scaled only, own count 3", countedScaled{three, scaled(2)}, "", ""},
		{"own count 3, scale 2, least 1", countedLeastScaled{three, leastScaledStub{scaled(2), big.NewInt(1)}}, "", ""},
		{"own count 3, scale 2, least 2", countedLeastScaled{three, leastScaledStub{scaled(2), big.NewInt(2)}}, ruleCvcTotalDigitsValid,
			`"1.25" equals no value whose digit count is at most 2, the totalDigits facet's {value}, but cvc-totalDigits-valid clause 2 admits only such a value`},
		{"own count 3, none least", countedLeastScaled{three, leastScaledStub{scaled(2), nil}}, "", ""},
		{"own count 3, no scale beside a least", countedLeastScaled{three, leastScaledStub{scaledStub{}, big.NewInt(2)}}, "", ""},
		{"LeastScaled, not DigitCounted", leastScaledStub{scaled(2), big.NewInt(2)}, ruleCosApplicableFacets,
			`the totalDigits facet, whose {value} is "2", is not applicable to the type of a candidate that is not DigitCounted (value.leastScaledStub), but cos-applicable-facets allows in {facets} only the facets applicable to the type`},
	}
	for _, c := range cases {
		got := lf.checkValue(checked{v: c.v, normalized: "1.25"})
		if c.wantRule == "" {
			if got != nil {
				t.Errorf("%s: checkValue = %v, want accept", c.name, got)
			}
			continue
		}
		var e *xsderr.Error
		if !errors.As(got, &e) || e.Rule != c.wantRule || e.Msg != c.wantMsg {
			t.Errorf("%s: checkValue = %v, want [%s] %s", c.name, got, c.wantRule, c.wantMsg)
		}
	}
}

// plainBackend maps every name it holds to a Mapping whose Parse yields the literal
// itself — a bare Go string, a Value implementing NONE of the facet capabilities
// (no Ordered, Lengthed, DigitCounted, Scaled or TimezoneAware). It is how a test
// reaches the facet-precondition cohort through the real pipeline: pairing any value
// facet with this value space is exactly the cos-applicable-facets (§4.1.5) violation
// the xsd.SimpleTypeRestrictionChecker exists to reject.
type plainBackend map[xsd.QName]bool

func (b plainBackend) Mapping(typ xsd.QName) (Mapping, bool) {
	if !b[typ] {
		return Mapping{}, false
	}
	return Mapping{Parse: func(lexical string, _ Context) (Value, error) {
		return lexical, nil
	}}, true
}

// preconditionType builds a primitive carrying a length facet (§4.3.1) beside its
// whiteSpace entry, so a plainBackend-governed literal reaches lengthFacet.checkValue
// without the Lengthed capability and ValidateLexical reports a facet-precondition
// fault for EVERY literal.
//
// length rather than a bound facet, deliberately: a length facet's {value} is a plain
// count, so compile() succeeds and the fault arises in the VALUE-FACET stage — which
// is the stage the three discriminating callers (valueSpace.ValidDefault's gate 4,
// dispatchUnion, checkEnumerationRestriction) actually have to handle. A bound facet
// would fault inside compile() instead, where ValidDefault's gate 3 would mask gate 4.
func preconditionType(t *testing.T, local string) *xsd.SimpleType {
	t.Helper()
	st, err := xsd.NewPrimitiveType(xsderr.Loc{}, xsd.QName{Space: xsd.XMLSchemaNS, Local: local},
		[]xsd.Facet{
			xsd.NewFacet(xsd.FacetWhiteSpace, []string{"collapse"}, true),
			xsd.NewFacet(xsd.FacetLength, []string{"2"}, false),
		}, nil)
	if err != nil {
		t.Fatalf("NewPrimitiveType(%s): %v", local, err)
	}
	return st
}

// TestValueFacetCapabilityFaultsAreErrors pins five of the six cos-applicable-facets
// (§4.1.5) capability sites: a candidate lacking the capability its facet needs is a
// caught schema-construction fault, REPORTED as an *xsderr.Error charged to
// cos-applicable-facets and discriminable through IsFacetPrecondition — never a
// panic, and never a validity verdict about the candidate.
//
// The distinction is the whole point: an ordinary facet rejection carries the facet's
// own cvc-* rule and means "this value is invalid", while these mean "this type could
// not have been valid for any value", which three callers must answer differently
// (ValidateLexical's contract). A test that only asserted "some error" would not
// notice the two being conflated.
func TestValueFacetCapabilityFaultsAreErrors(t *testing.T) {
	stringPrim := primType(t, "string", "preserve")
	lf, err := newLengthFacet(noSchema{}, stringPrim, xsd.NewFacet(xsd.FacetLength, []string{"2"}, false))
	if err != nil {
		t.Fatalf("newLengthFacet: %v", err)
	}
	df, err := newDigitsFacet(xsd.NewFacet(xsd.FacetTotalDigits, []string{"2"}, false))
	if err != nil {
		t.Fatalf("newDigitsFacet: %v", err)
	}
	tf, err := newExplicitTimezoneFacet(xsd.NewFacet(xsd.FacetExplicitTimezone, []string{"required"}, false))
	if err != nil {
		t.Fatalf("newExplicitTimezoneFacet: %v", err)
	}
	sf, err := newScaleFacet(xsd.NewFacet(xsd.FacetMaxScale, []string{"2"}, false))
	if err != nil {
		t.Fatalf("newScaleFacet: %v", err)
	}

	cases := []struct {
		name    string
		facet   valueFacet
		missing string
	}{
		{"bound facet on a candidate that is not Ordered", boundFacet{limit: intValue(1), kind: xsd.FacetMaxInclusive}, "Ordered"},
		{"length facet on a candidate that is not Lengthed", lf, "Lengthed"},
		{"digit facet on a candidate that is not DigitCounted", df, "DigitCounted"},
		{"explicitTimezone facet on a candidate that is not TimezoneAware", tf, "TimezoneAware"},
		{"scale facet on a candidate that is not Scaled", sf, "Scaled"},
	}
	// A bare Go string carries no capability at all, so every facet above faults on it.
	const bare = "no capabilities"
	for _, c := range cases {
		got := c.facet.checkValue(checked{v: bare, normalized: bare})
		if got == nil {
			t.Errorf("%s: checkValue = nil, want a %s precondition fault", c.name, c.missing)
			continue
		}
		if !IsFacetPrecondition(got) {
			t.Errorf("%s: IsFacetPrecondition = false, want true — a caller cannot tell this fault from a rejection: %v", c.name, got)
		}
		if r, _ := xsderr.RuleOf(got); r != "cos-applicable-facets" {
			t.Errorf("%s: checkValue charged %s, want cos-applicable-facets (§4.1.5)", c.name, r)
		}
	}
}

// TestNewBoundFacetUnorderedLimitIsError pins the SIXTH capability site, the only one
// on the construction side: a bound facet whose own {value} parses to a value that is
// not Ordered faults at compile() rather than at check time. It is driven end to end
// through the exported ValidateLexical to prove the fault also PROPAGATES out of
// compile unchanged and stays discriminable there.
func TestNewBoundFacetUnorderedLimitIsError(t *testing.T) {
	qn := xsd.QName{Space: xsd.XMLSchemaNS, Local: "unorderedSpace"}
	st, err := xsd.NewPrimitiveType(xsderr.Loc{}, qn, []xsd.Facet{
		xsd.NewFacet(xsd.FacetWhiteSpace, []string{"collapse"}, true),
		xsd.NewFacet(xsd.FacetMaxInclusive, []string{"5"}, false),
	}, nil)
	if err != nil {
		t.Fatalf("NewPrimitiveType: %v", err)
	}
	_, verr := ValidateLexical(plainBackend{qn: true}, noSchema{}, st, "1", nil, assertionsUndecided{})
	if verr == nil {
		t.Fatal("ValidateLexical(maxInclusive facet over an unordered value space) = nil error, want a precondition fault")
	}
	if !IsFacetPrecondition(verr) {
		t.Errorf("IsFacetPrecondition = false, want true: %v", verr)
	}
	if r, _ := xsderr.RuleOf(verr); r != "cos-applicable-facets" {
		t.Errorf("charged %s, want cos-applicable-facets (§4.1.5)", r)
	}
}

// TestFacetRejectionIsNotAPrecondition is the mutation guard for every
// discrimination site: an ORDINARY facet rejection — a real cvc-* validity verdict —
// must NOT satisfy IsFacetPrecondition. Were the predicate ever widened to "any
// facet-ish error", ValidDefault would report genuine invalid defaults undecided,
// dispatchUnion would abort on a member that merely rejected, and
// checkEnumerationRestriction would skip real §4.3.5.5 violations — three
// false-ACCEPT regressions that no other test in this package would catch.
func TestFacetRejectionIsNotAPrecondition(t *testing.T) {
	sf, err := newScaleFacet(xsd.NewFacet(xsd.FacetMaxScale, []string{"2"}, false))
	if err != nil {
		t.Fatalf("newScaleFacet: %v", err)
	}
	rejection := sf.checkValue(checked{v: scaled(3), normalized: "1.000"})
	if rejection == nil {
		t.Fatal("checkValue(scale 3 under maxScale 2) = nil, want a cvc-maxScale-valid rejection")
	}
	if IsFacetPrecondition(rejection) {
		t.Errorf("IsFacetPrecondition(cvc-maxScale-valid rejection) = true, want false: %v", rejection)
	}
}

// TestUnsupportedFacetKindRejected confirms an out-of-range numeric FacetKind —
// one outside the closed 16-member enum, hence unsupported by the processor — is
// rejected by st-props-correct clause 5 (#46), so it can never reach compile()'s
// facet-kind switch. This defends the #158/#133 bug class (a facet the processor
// cannot check must not be silently dropped) one layer earlier than compile()'s
// fail-loud default, which remains in place as defense-in-depth for a future
// in-range-but-unwired enum extension.
//
// The rejection is charged by [xsd.SimpleType.CheckDerivation] rather than by
// the constructor: clause 5 reads {facets}, which is the whole overlaid base
// chain, and a deferred {base type definition} is not walkable until a resolver
// is in hand (#636). The construct-then-check pairing is what every consumer of
// a *xsd.SimpleType goes through, so "reaches compile()" still means "passed
// this".
func TestUnsupportedFacetKindRejected(t *testing.T) {
	const unsupported = xsd.FacetKind(99) // outside the FacetKind enum
	forged, err := xsd.NewPrimitiveType(xsderr.Loc{}, xsd.QName{Space: xsd.XMLSchemaNS, Local: "forged"},
		[]xsd.Facet{xsd.NewFacet(unsupported, []string{"x"}, false)}, nil)
	if err != nil {
		t.Fatalf("NewPrimitiveType(unsupported facet): %v, want a well-formed component", err)
	}
	err = forged.CheckDerivation(noSchema{})
	if err == nil {
		t.Fatal("CheckDerivation(unsupported facet): want rejection, got nil")
	}
	if r, _ := xsderr.RuleOf(err); r != "st-props-correct" {
		t.Errorf("CheckDerivation(unsupported facet) charged %s, want st-props-correct (clause 5)", r)
	}
}

// TestNewScaleFacetRejectsBadValue confirms facetInt charges the per-facet rule
// on a non-integer {value} and on a wrong value count.
func TestNewScaleFacetRejectsBadValue(t *testing.T) {
	if _, err := newScaleFacet(xsd.NewFacet(xsd.FacetMinScale, []string{"x"}, false)); err == nil {
		t.Error("newScaleFacet(non-integer): want error, got nil")
	} else if r, _ := xsderr.RuleOf(err); r != "cvc-minScale-valid" {
		t.Errorf("newScaleFacet(non-integer) charged %s, want cvc-minScale-valid", r)
	}
	if _, err := newScaleFacet(xsd.NewFacet(xsd.FacetMaxScale, []string{"1", "2"}, false)); err == nil {
		t.Error("newScaleFacet(two values): want error, got nil")
	}
}

// TestMemberContextAnswers pins MemberContext's answers, as
// ConstraintContext's doc states them, from a member's own bindings and
// {default namespace}: one row per kind of prefix that doc names.
func TestMemberContextAnswers(t *testing.T) {
	def, empty := "urn:d", ""
	bound := []xsd.NamespaceBinding{xsd.NewNamespaceBinding("p", "urn:p")}
	cases := []struct {
		name      string
		member    xsd.EnumerationMember
		prefix    string
		space     string
		wantBound bool
	}{
		{"xml undeclared", xsd.NewEnumerationMember("xml:lang", nil, nil), "xml", "http://www.w3.org/XML/1998/namespace", true},
		{"empty prefix under a default", xsd.NewEnumerationMember("a", bound, &def), "", "urn:d", true},
		{"empty prefix under xmlns=\"\"", xsd.NewEnumerationMember("a", nil, &empty), "", "", true},
		{"empty prefix with no default", xsd.NewEnumerationMember("a", bound, nil), "", "", true},
		{"declared prefix", xsd.NewEnumerationMember("p:a", bound, &def), "p", "urn:p", true},
		{"unbound prefix", xsd.NewEnumerationMember("u:a", bound, &def), "u", "", false},
		{"xmlns", xsd.NewEnumerationMember("xmlns:a", bound, &def), "xmlns", "", false},
	}
	for _, tc := range cases {
		space, ok := MemberContext(tc.member).LookupNamespace(tc.prefix)
		if space != tc.space || ok != tc.wantBound {
			t.Errorf("%s: LookupNamespace(%q) = (%q, %t), want (%q, %t)", tc.name, tc.prefix, space, ok, tc.space, tc.wantBound)
		}
	}
}
