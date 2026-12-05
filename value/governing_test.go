package value_test

import (
	"slices"
	"testing"

	"github.com/kud360/goxsd8/builtin"
	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// seededType returns the builtin named local from builtin.Seed(b).
func seededType(t *testing.T, b value.Backend, local string) *xsd.SimpleType {
	t.Helper()
	seeded, err := builtin.Seed(b)
	if err != nil {
		t.Fatalf("Seed: %v", err)
	}
	for _, st := range seeded {
		if st.Name() == (xsd.QName{Space: xsd.XMLSchemaNS, Local: local}) {
			return st
		}
	}
	t.Fatalf("Seed: no xs:%s", local)
	return nil
}

// TestGoverningMappingNearestMappedAncestor pins that an atomic type the backend
// does not map takes its nearest mapped ancestor's mapping: strict maps no
// integer-family type, so xs:int is governed by xs:decimal's.
func TestGoverningMappingNearestMappedAncestor(t *testing.T) {
	b := strict.New()
	m, ok, err := value.GoverningMapping(b, builtinsOnly{}, seededType(t, b, "int"))
	if err != nil || !ok {
		t.Fatalf("GoverningMapping(xs:int) = ok %v, err %v; want ok true, nil", ok, err)
	}
	v, err := m.Parse("01", nil)
	if err != nil {
		t.Fatalf("Parse(%q): %v", "01", err)
	}
	if m.Canonical == nil {
		t.Fatalf("Canonical is nil, want xs:decimal's")
	}
	c, err := m.Canonical(v)
	if err != nil || c != "1" {
		t.Errorf("Canonical(Parse(%q)) = %q, %v; want %q, nil", "01", c, err, "1")
	}
}

// TestGoverningMappingOwnMappingFirst pins that a backend mapping st itself
// governs it before any ancestor does.
func TestGoverningMappingOwnMappingFirst(t *testing.T) {
	intName := xsd.QName{Space: xsd.XMLSchemaNS, Local: "int"}
	b := value.Override(strict.New(), mapBackend{intName: constMapping("p-int")})
	m, ok, err := value.GoverningMapping(b, builtinsOnly{}, seededType(t, b, "int"))
	if err != nil || !ok {
		t.Fatalf("GoverningMapping(xs:int) = ok %v, err %v; want ok true, nil", ok, err)
	}
	v, err := m.Parse("1", nil)
	if err != nil || v != "p-int" {
		t.Errorf("Parse = %v, %v; want p's mapping (%q)", v, err, "p-int")
	}
}

// TestGoverningMappingRefusesList pins that a list type answers ok false with
// the zero Mapping, even under a backend that maps the list type's own name.
func TestGoverningMappingRefusesList(t *testing.T) {
	nmtokens := xsd.QName{Space: xsd.XMLSchemaNS, Local: "NMTOKENS"}
	b := value.Override(strict.New(), mapBackend{nmtokens: constMapping("p-nmtokens")})
	m, ok, err := value.GoverningMapping(b, builtinsOnly{}, seededType(t, b, "NMTOKENS"))
	if err != nil || ok || m.Parse != nil || m.Canonical != nil {
		t.Errorf("GoverningMapping(xs:NMTOKENS) = parse nil %v, ok %v, err %v; want zero Mapping, false, nil",
			m.Parse == nil, ok, err)
	}
}

// TestGoverningMappingUnreadableChainIsAFault pins that an unresolvable {base
// type definition} is an error, ok false, that is no datatype verdict.
func TestGoverningMappingUnreadableChainIsAFault(t *testing.T) {
	st, err := xsd.NewSimpleType(xsderr.Loc{}, xsd.QName{Local: "dangling"}, xsd.RestrictionDerivation{},
		xsd.SimpleTypeRef{Name: xsd.QName{Space: "urn:x", Local: "gone"}}, nil, nil)
	if err != nil {
		t.Fatalf("NewSimpleType: %v", err)
	}
	m, ok, err := value.GoverningMapping(strict.New(), builtinsOnly{}, st)
	if err == nil || ok || m.Parse != nil {
		t.Fatalf("GoverningMapping(dangling) = parse nil %v, ok %v, err %v; want zero Mapping, false, an error",
			m.Parse == nil, ok, err)
	}
	if value.IsDatatypeVerdict(err) {
		t.Errorf("IsDatatypeVerdict(%v) = true, want false", err)
	}
}

// TestBoundFacetValueDeclaringMapping pins that BoundFacetValue parses an
// inherited bound facet's {value} by the governing mapping of the type that
// declares it, never by st's own: t restricts xs:short, and a backend mapping
// t itself still answers xs:short's minInclusive in xs:decimal's space, so
// its Canonical renders "-32768". The declaring type is the reading
// BoundFacetValue's doc names. t's own maxInclusive is parsed by t's mapping,
// which declares it. A facet whose declaring type is off st's chain, an
// unmapped chain, an enumeration facet, a bound facet carrying two {value}s
// and a bound facet of a list type answer ok false.
func TestBoundFacetValueDeclaringMapping(t *testing.T) {
	tName := xsd.QName{Space: "urn:t", Local: "t"}
	b := value.Override(strict.New(), mapBackend{tName: constMapping("p-t")})
	st, err := xsd.NewSimpleType(xsderr.Loc{}, tName, xsd.RestrictionDerivation{},
		xsd.OwnedSimpleType{Definition: seededType(t, b, "short")},
		[]xsd.Facet{xsd.NewFacet(xsd.FacetMaxInclusive, []string{"100"}, false)}, nil)
	if err != nil {
		t.Fatalf("NewSimpleType: %v", err)
	}
	eff, err := st.EffectiveFacets(builtinsOnly{})
	if err != nil {
		t.Fatalf("EffectiveFacets: %v", err)
	}
	facet := func(st *xsd.SimpleType, eff []xsd.EffectiveFacet, kind xsd.FacetKind) xsd.EffectiveFacet {
		t.Helper()
		i := slices.IndexFunc(eff, func(ef xsd.EffectiveFacet) bool { return ef.Facet().Kind() == kind })
		if i < 0 {
			t.Fatalf("%s has no %s facet", st.Name(), kind)
		}
		return eff[i]
	}

	v, m, ok, err := value.BoundFacetValue(b, builtinsOnly{}, st, facet(st, eff, xsd.FacetMinInclusive))
	if err != nil || !ok || m.Canonical == nil {
		t.Fatalf("BoundFacetValue(xs:short's minInclusive) = (%v, Canonical nil %v, %v, %v), want xs:decimal's mapping, true, nil",
			v, m.Canonical == nil, ok, err)
	}
	if c, err := m.Canonical(v); c != "-32768" || err != nil {
		t.Errorf("Canonical(BoundFacetValue(xs:short's minInclusive)) = %q, %v; want %q, nil", c, err, "-32768")
	}

	v, _, ok, err = value.BoundFacetValue(b, builtinsOnly{}, st, facet(st, eff, xsd.FacetMaxInclusive))
	if v != "p-t" || !ok || err != nil {
		t.Errorf("BoundFacetValue(t's maxInclusive) = (%v, %v, %v), want (%q, true, nil)", v, ok, err, "p-t")
	}

	// Anonymous l restricts T, which restricts anonymous a, which declares
	// maxInclusive "5" over xs:short. The zero {name} ef carries matches l,
	// the nearest anonymous type, so the {value} is parsed by l's governing
	// mapping, T's, not a's. #552's match by component identity flips this
	// row to a's space.
	TName := xsd.QName{Space: "urn:t", Local: "T"}
	anonB := value.Override(strict.New(), mapBackend{TName: constMapping("p-T")})
	a, err := xsd.NewSimpleType(xsderr.Loc{}, xsd.QName{}, xsd.RestrictionDerivation{},
		xsd.OwnedSimpleType{Definition: seededType(t, anonB, "short")},
		[]xsd.Facet{xsd.NewFacet(xsd.FacetMaxInclusive, []string{"5"}, false)}, nil)
	if err != nil {
		t.Fatalf("NewSimpleType(a): %v", err)
	}
	T, err := xsd.NewSimpleType(xsderr.Loc{}, TName, xsd.RestrictionDerivation{}, xsd.OwnedSimpleType{Definition: a}, nil, nil)
	if err != nil {
		t.Fatalf("NewSimpleType(T): %v", err)
	}
	l, err := xsd.NewSimpleType(xsderr.Loc{}, xsd.QName{}, xsd.RestrictionDerivation{}, xsd.OwnedSimpleType{Definition: T}, nil, nil)
	if err != nil {
		t.Fatalf("NewSimpleType(l): %v", err)
	}
	lEff, err := l.EffectiveFacets(builtinsOnly{})
	if err != nil {
		t.Fatalf("EffectiveFacets(l): %v", err)
	}
	v, _, ok, err = value.BoundFacetValue(anonB, builtinsOnly{}, l, facet(l, lEff, xsd.FacetMaxInclusive))
	if v != "p-T" || !ok || err != nil {
		t.Errorf("BoundFacetValue(l's maxInclusive, declared by anonymous a) = (%v, %v, %v), want (%q, true, nil)", v, ok, err, "p-T")
	}

	// t's maxInclusive handed with xs:short, whose chain t is not on, and with
	// t under a backend that maps nothing.
	for _, tc := range []struct {
		name string
		b    value.Backend
		st   *xsd.SimpleType
	}{
		{"declaring type off the chain", b, seededType(t, b, "short")},
		{"unmapped chain", mapBackend{}, st},
	} {
		if v, m, ok, err := value.BoundFacetValue(tc.b, builtinsOnly{}, tc.st, facet(st, eff, xsd.FacetMaxInclusive)); v != nil || m.Parse != nil || ok || err != nil {
			t.Errorf("BoundFacetValue(%s) = (%v, parse nil %v, %v, %v), want (nil, true, false, nil)", tc.name, v, m.Parse == nil, ok, err)
		}
	}

	for _, tc := range []struct {
		base  string
		facet xsd.Facet
	}{
		{"string", xsd.NewEnumerationFacet([]xsd.EnumerationMember{xsd.NewEnumerationMember("a", nil, nil)})},
		{"short", xsd.NewFacet(xsd.FacetMaxInclusive, []string{"1", "2"}, false)},
		{"NMTOKENS", xsd.NewFacet(xsd.FacetMaxInclusive, []string{"a"}, false)},
	} {
		kind := tc.facet.Kind()
		st, err := xsd.NewSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:t", Local: "u"}, xsd.RestrictionDerivation{},
			xsd.OwnedSimpleType{Definition: seededType(t, b, tc.base)}, []xsd.Facet{tc.facet}, nil)
		if err != nil {
			t.Fatalf("NewSimpleType(xs:%s %s): %v", tc.base, kind, err)
		}
		eff, err := st.EffectiveFacets(builtinsOnly{})
		if err != nil {
			t.Fatalf("EffectiveFacets(xs:%s %s): %v", tc.base, kind, err)
		}
		if v, m, ok, err := value.BoundFacetValue(b, builtinsOnly{}, st, facet(st, eff, kind)); v != nil || m.Parse != nil || ok || err != nil {
			t.Errorf("BoundFacetValue(xs:%s %s, %d values) = (%v, parse nil %v, %v, %v), want (nil, true, false, nil)",
				tc.base, kind, len(tc.facet.Values()), v, m.Parse == nil, ok, err)
		}
	}
}

// TestBoundFacetValueNormalizes pins that BoundFacetValue normalizes the
// {value} before it parses it: u's maxInclusive " +0100 ", collapsed under
// xs:short's whiteSpace, parses as 100.
func TestBoundFacetValueNormalizes(t *testing.T) {
	b := strict.New()
	st, err := xsd.NewSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:t", Local: "u"}, xsd.RestrictionDerivation{},
		xsd.OwnedSimpleType{Definition: seededType(t, b, "short")},
		[]xsd.Facet{xsd.NewFacet(xsd.FacetMaxInclusive, []string{" +0100 "}, false)}, nil)
	if err != nil {
		t.Fatalf("NewSimpleType: %v", err)
	}
	eff, err := st.EffectiveFacets(builtinsOnly{})
	if err != nil {
		t.Fatalf("EffectiveFacets: %v", err)
	}
	i := slices.IndexFunc(eff, func(ef xsd.EffectiveFacet) bool { return ef.Facet().Kind() == xsd.FacetMaxInclusive })
	v, m, ok, err := value.BoundFacetValue(b, builtinsOnly{}, st, eff[i])
	if err != nil || !ok || m.Canonical == nil {
		t.Fatalf("BoundFacetValue(u's maxInclusive) = (%v, Canonical nil %v, %v, %v), want xs:decimal's mapping, true, nil",
			v, m.Canonical == nil, ok, err)
	}
	if c, err := m.Canonical(v); c != "100" || err != nil {
		t.Errorf("Canonical(BoundFacetValue(u's maxInclusive)) = %q, %v; want %q, nil", c, err, "100")
	}
}

// resolveOnce is an xsd.TypeResolver that resolves name to def on the first
// lookup and resolves nothing after it.
type resolveOnce struct {
	name   xsd.QName
	def    xsd.TypeDefinition
	served bool
}

func (r *resolveOnce) Type(name xsd.QName) (xsd.TypeDefinition, bool) {
	if name != r.name || r.served {
		return nil, false
	}
	r.served = true
	return r.def, true
}

// TestBoundFacetValueFaultIsNoVerdict pins BoundFacetValue's error contract: a
// {value} its mapping rejects, and an unresolvable {base type definition}, are
// errors, ok false, that are no datatype verdict.
func TestBoundFacetValueFaultIsNoVerdict(t *testing.T) {
	b := strict.New()
	unparsable, err := xsd.NewSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:t", Local: "t"}, xsd.RestrictionDerivation{},
		xsd.OwnedSimpleType{Definition: seededType(t, b, "short")},
		[]xsd.Facet{xsd.NewFacet(xsd.FacetMaxInclusive, []string{"x"}, false)}, nil)
	if err != nil {
		t.Fatalf("NewSimpleType(t): %v", err)
	}
	eff, err := unparsable.EffectiveFacets(builtinsOnly{})
	if err != nil {
		t.Fatalf("EffectiveFacets(t): %v", err)
	}
	i := slices.IndexFunc(eff, func(ef xsd.EffectiveFacet) bool { return ef.Facet().Kind() == xsd.FacetMaxInclusive })
	dangling, err := xsd.NewSimpleType(xsderr.Loc{}, xsd.QName{Space: "urn:t", Local: "t"}, xsd.RestrictionDerivation{},
		xsd.SimpleTypeRef{Name: xsd.QName{Space: "urn:x", Local: "gone"}}, nil, nil)
	if err != nil {
		t.Fatalf("NewSimpleType(dangling): %v", err)
	}
	gone := xsd.QName{Space: "urn:x", Local: "gone"}
	for _, tc := range []struct {
		name string
		r    xsd.TypeResolver
		st   *xsd.SimpleType
	}{
		{"unparsable {value}", builtinsOnly{}, unparsable},
		{"dangling base", builtinsOnly{}, dangling},
		// The base resolves for st's {variety} and is lost on the next lookup,
		// so the error is the one resolving the chain to the declaring type.
		{"base lost after {variety}", &resolveOnce{name: gone, def: seededType(t, b, "short")}, dangling},
	} {
		v, m, ok, err := value.BoundFacetValue(b, tc.r, tc.st, eff[i])
		if err == nil || ok || v != nil || m.Parse != nil {
			t.Errorf("BoundFacetValue(%s) = (%v, parse nil %v, %v, %v), want (nil, true, false, an error)", tc.name, v, m.Parse == nil, ok, err)
		}
		if value.IsDatatypeVerdict(err) {
			t.Errorf("IsDatatypeVerdict(BoundFacetValue(%s)) = true for %v, want false", tc.name, err)
		}
	}
}
