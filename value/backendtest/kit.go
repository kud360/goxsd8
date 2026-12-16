package backendtest

import (
	"fmt"
	"testing"

	"github.com/kud360/goxsd8/builtin"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// typeVectors is one builtin type's spec-derived vectors (see gen_vectors.go,
// emitted by tools/backendtestgen). The schema is unexported: the kit's API is
// [Run]; the corpus is an internal implementation detail (STYLE T5).
type typeVectors struct {
	// typ is the builtin the vectors exercise.
	typ xsd.QName
	// valid are lexicals in the type's lexical space, each paired with the
	// canonical form its value must render to (the round-trip check) and, where
	// the vectors pin one, its value's length.
	valid []roundtrip
	// invalid are lexicals outside the type's lexical space; Parse must reject
	// each with an *xsderr.Error (cvc-datatype-valid).
	invalid []string
	// narrowReject are lexicals a wider ancestor space accepts but a derived,
	// narrow representation cannot hold; Parse must surface a mapping error,
	// never a validity verdict (the widest-space discipline, the value
	// package doc's "The widest-space rule"). It is empty for primitives,
	// whose representation is the widest, and no generated row sets it yet:
	// the package doc lists the widest-space discipline as uncertified.
	narrowReject []string
	// pairs are the type's order-and-identity rows: checkPair asserts each
	// value's Cmp, Eq and identity against the other's.
	pairs []pair
	// applicableFacets are the type's applicable constraining facets in spec
	// order (cos-applicable-facets, §4.1.5). checkCapabilities asserts the value
	// the mapping produces carries the capability each facet's check requires.
	applicableFacets []string
}

// roundtrip is a valid lexical, the canonical form its value must render and,
// where the vectors pin one, its value's length.
type roundtrip struct {
	// lexical is a member of the type's lexical space.
	lexical string
	// canonical is the canonical mapping of the value lexical parses to.
	canonical string
	// length is the Len the value must report, in the units value.Lengthed
	// defines (Datatypes §4.3.1); nil where the vectors pin none.
	length *int
}

// pair is one order-and-identity row: two lexicals of the type, the order the
// spec gives a's value against b's (Datatypes §2.2.3, Incomparable included),
// and whether the two values are identical (§2.2.1). It stores no equality
// answer: §2.2.3 defines incomparable as "neither equal, less-than, nor
// greater-than", so the values are equal exactly when order is value.Equal.
type pair struct {
	// a and b are lexicals of the type; neither need be among its valid
	// round-trips.
	a, b string
	// order is a's value against b's; b's against a's is its reverse.
	order value.Ordering
	// identical is whether the two values are identical, in either orientation.
	identical bool
}

// Option configures a [Run]. Options are constructed with the exported option
// functions (e.g. [Absent]); the zero surface is "check every vector against
// the backend as given".
type Option func(*config)

// config accumulates the options a [Run] was given.
type config struct {
	// absent names the types the caller declared intentionally unmapped, so Run
	// skips them instead of reporting a missing mapping.
	absent map[xsd.QName]bool
}

// Absent declares that the backend intentionally does not map types — typically
// primitives it expects to be supplied by composition with [value.Override].
// Run then skips those types rather than reporting a missing mapping.
//
// Declaring a type Absent that the backend actually maps is a harmless no-op:
// Run only consults the declaration when the mapping is missing, so a mapped
// type is checked regardless — Absent can never mask a broken mapping.
//
// Certify a partial backend, one that maps only some primitives and relies on
// composition for the rest, in either of two shapes:
//
//   - Run(t, value.Override(base, partial)) certifies the composed backend.
//     Use it to certify what a caller will hand in, when partial ships
//     composed over a known base. The Run (capabilities) example defines
//     such a partial, which passes Run composed over builtin/strict; run it
//     with go test -run '^ExampleRun_capabilities$' ./value/backendtest.
//   - Run(t, partial, backendtest.Absent(...)) certifies partial's own
//     mappings, listing every primitive partial leaves to composition. Use it
//     when partial is shipped on its own, to be composed over whatever base a
//     caller chooses.
//
// Listing every such primitive is safe: Run never consults the declaration
// for a type the vectors carry no row for.
//
// Certify a backend whose mapping of some type departs from the vectors by
// design, such as one holding xs:duration in a time.Duration, which has no
// year or month, by withholding that mapping: hand Run a Backend that answers
// ok false for each such type and delegates every other type to the backend,
// and declare the withheld types Absent. Run checks nothing of a withheld
// type, neither its vectors nor its Emitter's functions, and no weaker form
// of them, so the backend's own tests own each withheld mapping.
//
// [Run]'s doc states which unmapped types it reports, and so which need
// declaring; the package doc states how far coverage checking reaches.
func Absent(types ...xsd.QName) Option {
	return func(c *config) {
		for _, t := range types {
			c.absent[t] = true
		}
	}
}

// reporter is the subset of *testing.T that the vector engine uses, so the
// engine can be tested against a recording fake. *testing.T satisfies it.
type reporter interface {
	Errorf(format string, args ...any)
	Helper()
	TempDir() string
}

// Run drives b through the spec-derived vectors, reporting a test failure for
// every deviation from the value contracts (see package doc). It is the
// conformance kit's entry point: a backend that passes Run for the types it
// covers implements those types' lexical↔value↔canonical mappings correctly.
//
// A primitive with vectors that b does not map is a failure unless declared
// [Absent]. A non-primitive builtin with vectors that b does not map is skipped,
// because a backend need not map one directly ([value.Backend]). [Absent]'s
// doc states how to certify a partial backend, or one that deviates by design.
//
// Run exercises the checks the package doc's Contract lists; that section also
// names the contract areas Run does not yet exercise.
//
// Run builds and runs the functions b's Emitters return by executing the go
// command, which must be on PATH: it writes one package, holding every
// function and a driver, under t.TempDir() and nowhere else (the go command
// keeps its own build cache), and builds it with one `go build -overlay` run
// from the test's working directory, which places the package in a directory
// there that does not exist on disk. The test's working directory must
// therefore lie in a module that resolves every import path an Emitter
// returns. The driver's own package-level names other than main begin with
// backendtest, so an imported package's name must not. Run looks for go only
// where some Emitter owes a function; with go not on PATH it then fails, and
// does not skip, so a backend whose Emitters are nil or answer ok false for
// every candidate target never needs it.
func Run(t *testing.T, b value.Backend, opts ...Option) {
	t.Helper()
	run(t, b, opts)
}

// run is Run's engine over the reporter interface (see [reporter]).
func run(r reporter, b value.Backend, opts []Option) {
	r.Helper()
	cfg := config{absent: map[xsd.QName]bool{}}
	for _, opt := range opts {
		opt(&cfg)
	}
	targets := candidateTargets()
	var emissions []emission
	for _, tv := range vectors {
		m, ok := b.Mapping(tv.typ)
		if !ok {
			if cfg.absent[tv.typ] || mappingOptional(tv.typ) {
				continue
			}
			r.Errorf("backendtest: %s has vectors but the backend does not map it (declare it Absent if intended)", tv.typ.Display())
			continue
		}
		checkType(r, tv, m)
		emissions = append(emissions, emissionsOf(tv, m, targets)...)
	}
	certifyEmissions(r, emissions)
}

// mappingOptional reports whether builtin.Types holds typ as a non-primitive
// builtin, whose direct mapping a value.Backend MAY omit (value.Backend doc). A
// type builtin.Types does not hold answers false, so its vectors stay required.
func mappingOptional(typ xsd.QName) bool {
	if typ.Space != xsd.XMLSchemaNS {
		return false
	}
	for i := range builtin.Types {
		if builtin.Types[i].Name == typ.Local {
			return !builtin.Types[i].IsPrimitive()
		}
	}
	return false
}

// checkType runs one type's vectors against its mapping.
func checkType(r reporter, tv typeVectors, m value.Mapping) {
	r.Helper()
	for _, rt := range tv.valid {
		checkRoundtrip(r, tv.typ, m, rt)
	}
	for _, lex := range tv.invalid {
		checkRejected(r, tv.typ, m, lex, "an invalid lexical (cvc-datatype-valid)")
	}
	for _, lex := range tv.narrowReject {
		checkRejected(r, tv.typ, m, lex, "a wide-valid lexical the narrow representation cannot hold")
	}
	for _, p := range tv.pairs {
		checkPair(r, tv.typ, m, p)
	}
	checkCapabilities(r, tv, m)
}

// capability names the value-capability interface a facet's check requires. The
// zero value capNone means the facet needs no value capability.
type capability uint8

const (
	// capNone marks a facet whose check needs no value capability.
	capNone capability = iota
	capOrdered
	capDigitCounted
	capLengthed
	capScaled
	capEq
	capTimezoneAware
)

// requiredCapability classifies one applicable constraining facet by the value
// capability its check requires. ok is false for a facet name the kit does not
// recognize — an unclassified facet is drift the kit must catch loudly, never
// silently skip.
//
// This table is fixed and hand-written, this package's design rather than a
// spec rule, so NOT generated data (PRINCIPLES 26, warden pre-flight); only each
// type's applicableFacets list is spec-derived. The package doc prints the table.
// whiteSpace, pattern and assertions map to capNone: §4.1.4 dv_vfacets is
// value-based and excludes them — whiteSpace and pattern act on the
// normalized lexical (pre-value stages) and assertions are an XPath
// mechanism, so none constrains a produced value's capabilities.
func requiredCapability(facet string) (capability, bool) {
	switch facet {
	case "minInclusive", "maxInclusive", "minExclusive", "maxExclusive": // §4.3.7–§4.3.10
		return capOrdered, true
	case "totalDigits", "fractionDigits": // §4.3.11–§4.3.12
		return capDigitCounted, true
	case "length", "minLength", "maxLength": // §4.3.1–§4.3.3
		return capLengthed, true
	case "maxScale", "minScale": // xsd-precisionDecimal (no cohort type uses these yet)
		return capScaled, true
	case "enumeration": // §4.3.5, cvc-enumeration-valid — "equal or identical"
		return capEq, true
	case "explicitTimezone": // §4.3.14, cvc-explicitTimezone-valid — reads HasTimezone
		return capTimezoneAware, true
	case "whiteSpace", "pattern", "assertions": // pre-lexical / lexical / assertion stages
		return capNone, true
	}
	return capNone, false
}

// checkCapabilities asserts the value the mapping produces implements every
// capability its applicable facets require (value.Backend doc: "a backend's
// values must implement the capabilities its types' applicable facets require").
// It parses the first valid lexical to obtain a representative value, then for
// each applicable facet looks up the required capability and type-asserts the
// value against it — failing loudly on a missing capability or an unclassified
// facet name.
func checkCapabilities(r reporter, tv typeVectors, m value.Mapping) {
	r.Helper()
	if len(tv.valid) == 0 {
		return
	}
	v, err := m.Parse(tv.valid[0].lexical, nil)
	if err != nil {
		return // the round-trip check already reported this parse failure
	}
	for _, facet := range tv.applicableFacets {
		cap, ok := requiredCapability(facet)
		if !ok {
			r.Errorf("%s: applicable facet %q is not classified by requiredCapability; an unclassified facet is drift the kit must catch", tv.typ.Display(), facet)
			continue
		}
		if hasCapability(v, cap) {
			continue
		}
		r.Errorf("%s: value of %q lacks %s, required by applicable facet %q", tv.typ.Display(), tv.valid[0].lexical, capabilityName(cap), facet)
	}
}

// hasCapability reports whether v implements the interface capability c names.
func hasCapability(v value.Value, c capability) bool {
	switch c {
	case capNone:
		return true
	case capOrdered:
		_, ok := v.(value.Ordered)
		return ok
	case capDigitCounted:
		_, ok := v.(value.DigitCounted)
		return ok
	case capLengthed:
		_, ok := v.(value.Lengthed)
		return ok
	case capScaled:
		_, ok := v.(value.Scaled)
		return ok
	case capEq:
		_, ok := v.(value.Eq)
		return ok
	case capTimezoneAware:
		_, ok := v.(value.TimezoneAware)
		return ok
	}
	return false
}

// capabilityName is the diagnostic name of a capability for failure messages.
func capabilityName(c capability) string {
	switch c {
	case capNone:
		return "no capability"
	case capOrdered:
		return "value.Ordered"
	case capDigitCounted:
		return "value.DigitCounted"
	case capLengthed:
		return "value.Lengthed"
	case capScaled:
		return "value.Scaled"
	case capEq:
		return "value.Eq"
	case capTimezoneAware:
		return "value.TimezoneAware"
	}
	return "no capability"
}

// checkRoundtrip asserts a valid lexical parses, has the length its vector
// pins (checkLength), and canonicalizes as the spec requires.
func checkRoundtrip(r reporter, typ xsd.QName, m value.Mapping, rt roundtrip) {
	r.Helper()
	v, err := m.Parse(rt.lexical, nil)
	if err != nil {
		r.Errorf("%s: Parse(%q) = error %v; want it to map", typ.Display(), rt.lexical, err)
		return
	}
	checkLength(r, typ, rt, v)
	if m.Canonical == nil {
		return
	}
	got, err := m.Canonical(v)
	if err != nil {
		r.Errorf("%s: Canonical(value of %q) = error %v", typ.Display(), rt.lexical, err)
		return
	}
	if got != rt.canonical {
		r.Errorf("%s: %q canonicalizes to %q; want %q", typ.Display(), rt.lexical, got, rt.canonical)
	}
}

// checkLength runs the package doc's length-units check on one vector: v, the
// value rt.lexical parsed to, must be a value.Lengthed whose Len equals
// rt.length, the Len cvc-length-valid, cvc-minLength-valid and
// cvc-maxLength-valid compare with the facet's {value}. It checks nothing where
// rt.length is nil.
func checkLength(r reporter, typ xsd.QName, rt roundtrip, v value.Value) {
	r.Helper()
	if rt.length == nil {
		return
	}
	l, ok := v.(value.Lengthed)
	if !ok {
		r.Errorf("%s: value of %q lacks value.Lengthed; want Len %d (rf-length)", typ.Display(), rt.lexical, *rt.length)
		return
	}
	if got := l.Len(); got != *rt.length {
		r.Errorf("%s: value of %q has Len %d; want %d (rf-length)", typ.Display(), rt.lexical, got, *rt.length)
	}
}

// checkRejected asserts a lexical is rejected with a proper *xsderr.Error.
func checkRejected(r reporter, typ xsd.QName, m value.Mapping, lex, why string) {
	r.Helper()
	_, err := m.Parse(lex, nil)
	if err == nil {
		r.Errorf("%s: Parse(%q) accepted %s; want a mapping error", typ.Display(), lex, why)
		return
	}
	if _, ok := xsderr.RuleOf(err); !ok {
		r.Errorf("%s: Parse(%q) rejected with a non-xsderr error %T; want an *xsderr.Error", typ.Display(), lex, err)
	}
}

// checkPair runs the package doc's order-and-identity check on one pair: both
// lexicals must parse, and each value's answers against the other's must be
// the pair's, the reverse orientation's derived by reversed. A Parse error is
// reported once and skips the pair's comparisons.
func checkPair(r reporter, typ xsd.QName, m value.Mapping, p pair) {
	r.Helper()
	a, err := m.Parse(p.a, nil)
	if err != nil {
		r.Errorf("%s: Parse(%q) = error %v; want it to map (order-and-identity pair %q/%q)", typ.Display(), p.a, err, p.a, p.b)
		return
	}
	b, err := m.Parse(p.b, nil)
	if err != nil {
		r.Errorf("%s: Parse(%q) = error %v; want it to map (order-and-identity pair %q/%q)", typ.Display(), p.b, err, p.a, p.b)
		return
	}
	checkOrientation(r, typ, p.a, a, p.b, b, p.order, p.identical)
	checkOrientation(r, typ, p.b, b, p.a, a, reversed(p.order), p.identical)
}

// checkOrientation asserts x, the value of lexical xl, answers against y, the
// value of yl: Cmp yields want, Eq answers whether want is value.Equal, and
// x's identity to y is identical. The identity answer is x's value.Identical
// when x carries it, else x's Eq: a value carrying Eq alone has identity equal
// to equality (value.Identical's doc), so a missing value.Identical is charged
// only through a wrong answer, never as missing.
func checkOrientation(r reporter, typ xsd.QName, xl string, x value.Value, yl string, y value.Value, want value.Ordering, identical bool) {
	r.Helper()
	o, ok := x.(value.Ordered)
	if !ok {
		r.Errorf("%s: value of %q lacks value.Ordered; want its Cmp against %q to be %s", typ.Display(), xl, yl, orderingName(want))
		return
	}
	if got := o.Cmp(y); got != want {
		r.Errorf("%s: value of %q Cmp value of %q = %s; want %s", typ.Display(), xl, yl, orderingName(got), orderingName(want))
	}
	if got := o.Eq(y); got != (want == value.Equal) {
		r.Errorf("%s: value of %q Eq value of %q = %t; want %t", typ.Display(), xl, yl, got, want == value.Equal)
	}
	if got := identity(o, y); got != identical {
		r.Errorf("%s: value of %q identical to value of %q = %t; want %t", typ.Display(), xl, yl, got, identical)
	}
}

// identity is x's identity answer against y: x's value.Identical when x
// carries it, else its Eq (value.Identical's doc). It restates the value
// package's unexported identical for a value already known to carry Eq.
func identity(x value.Eq, y value.Value) bool {
	if id, ok := x.(value.Identical); ok {
		return id.Identical(y)
	}
	return x.Eq(y)
}

// reversed is the order of b against a when a against b is o: Less and
// Greater swap, Equal and Incomparable are symmetric.
func reversed(o value.Ordering) value.Ordering {
	switch o {
	case value.Less:
		return value.Greater
	case value.Greater:
		return value.Less
	case value.Equal, value.Incomparable:
		return o
	}
	return o
}

// orderingName is the diagnostic name of o for failure messages.
func orderingName(o value.Ordering) string {
	switch o {
	case value.Less:
		return "Less"
	case value.Equal:
		return "Equal"
	case value.Greater:
		return "Greater"
	case value.Incomparable:
		return "Incomparable"
	}
	return fmt.Sprintf("Ordering(%d)", int(o))
}
