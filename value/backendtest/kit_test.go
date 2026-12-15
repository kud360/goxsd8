package backendtest

import (
	"fmt"
	"go/doc/comment"
	"go/parser"
	"go/token"
	"slices"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin"
	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

func booleanQName() xsd.QName { return xsd.QName{Space: xsd.XMLSchemaNS, Local: "boolean"} }
func decimalQName() xsd.QName { return xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"} }
func stringQName() xsd.QName  { return xsd.QName{Space: xsd.XMLSchemaNS, Local: "string"} }
func floatQName() xsd.QName   { return xsd.QName{Space: xsd.XMLSchemaNS, Local: "float"} }
func doubleQName() xsd.QName  { return xsd.QName{Space: xsd.XMLSchemaNS, Local: "double"} }
func hexBinaryQName() xsd.QName {
	return xsd.QName{Space: xsd.XMLSchemaNS, Local: "hexBinary"}
}
func base64BinaryQName() xsd.QName {
	return xsd.QName{Space: xsd.XMLSchemaNS, Local: "base64Binary"}
}
func durationQName() xsd.QName {
	return xsd.QName{Space: xsd.XMLSchemaNS, Local: "duration"}
}
func dateTimeQName() xsd.QName {
	return xsd.QName{Space: xsd.XMLSchemaNS, Local: "dateTime"}
}
func anyURIQName() xsd.QName {
	return xsd.QName{Space: xsd.XMLSchemaNS, Local: "anyURI"}
}

// gregorianQNames are the seven-property date/time siblings (issue #109), a
// separate group of the all-primitives Absent list.
func gregorianQNames() []xsd.QName {
	locals := []string{"time", "date", "gYearMonth", "gYear", "gMonthDay", "gDay", "gMonth"}
	out := make([]xsd.QName, len(locals))
	for i, l := range locals {
		out[i] = xsd.QName{Space: xsd.XMLSchemaNS, Local: l}
	}
	return out
}

// othersAbsent declares every type the vectors carry but keep absent, so a
// test backend mapping keep alone is checked purely on keep without Run
// reporting the (intentionally) unmapped primitives; declaring a
// non-primitive is a no-op, since Run skips an unmapped one itself.
func othersAbsent(keep xsd.QName) []Option {
	var absent []xsd.QName
	for _, tv := range vectors {
		if tv.typ != keep {
			absent = append(absent, tv.typ)
		}
	}
	return []Option{Absent(absent...)}
}

// mapBackend is a test value.Backend over an explicit table.
type mapBackend map[xsd.QName]value.Mapping

func (b mapBackend) Mapping(typ xsd.QName) (value.Mapping, bool) {
	m, ok := b[typ]
	return m, ok
}

// correctBoolean maps boolean per §3.3.2.2: the four literals parse, anything
// else is a cvc-datatype-valid error, and the value canonicalizes to true/false.
func correctBoolean() value.Mapping {
	return value.Mapping{
		Parse: func(lexical string, _ value.Context) (value.Value, error) {
			switch lexical {
			case "true", "1":
				return true, nil
			case "false", "0":
				return false, nil
			}
			return nil, xsderr.New("cvc-datatype-valid", xsderr.Loc{}, "boolean: %q not in lexical space", lexical)
		},
		Canonical: func(v value.Value) (string, error) {
			if v.(bool) {
				return "true", nil
			}
			return "false", nil
		},
	}
}

// buggyBoolean accepts every lexical (never rejecting the invalids) and always
// canonicalizes to "true" — two contract violations Run must catch.
func buggyBoolean() value.Mapping {
	return value.Mapping{
		Parse: func(_ string, _ value.Context) (value.Value, error) {
			return true, nil
		},
		Canonical: func(value.Value) (string, error) {
			return "true", nil
		},
	}
}

// recordT is a recording reporter: it keeps each failure's formatted text, so
// tests can assert on what run reported, or how many failures (len(msgs)),
// without failing the enclosing test. dir is the directory TempDir answers;
// a recordT run builds emissions with must set it (TempDir panics without
// one, so no run writes outside a test's temp dir).
type recordT struct {
	msgs []string
	dir  string
}

func (r *recordT) Errorf(format string, args ...any) {
	r.msgs = append(r.msgs, fmt.Sprintf(format, args...))
}
func (r *recordT) Helper() {}
func (r *recordT) TempDir() string {
	if r.dir == "" {
		panic("recordT: TempDir called on a recordT with no dir; construct it as recordT{dir: t.TempDir()}")
	}
	return r.dir
}

func TestRunCatchesBackends(t *testing.T) {
	good := mapBackend{booleanQName(): correctBoolean()}
	var rg recordT
	run(&rg, good, othersAbsent(booleanQName()))
	if len(rg.msgs) != 0 {
		t.Fatalf("correct backend: run reported %d failures, want 0", len(rg.msgs))
	}

	bad := mapBackend{booleanQName(): buggyBoolean()}
	var rb recordT
	run(&rb, bad, othersAbsent(booleanQName()))
	if len(rb.msgs) == 0 {
		t.Fatal("buggy backend: run reported 0 failures, want > 0")
	}
}

// TestRunNamesTypesByDisplay pins that a failure names its type as
// [xsd.QName.Display] renders it.
func TestRunNamesTypesByDisplay(t *testing.T) {
	var r recordT
	run(&r, mapBackend{}, nil)
	want := "backendtest: xs:boolean has vectors but the backend does not map it (declare it Absent if intended)"
	if !slices.Contains(r.msgs, want) {
		t.Errorf("run over an empty backend reported %q, want it to include %q", r.msgs, want)
	}
}

func TestRunAbsentSkipsUnmapped(t *testing.T) {
	empty := mapBackend{}

	var r1 recordT
	run(&r1, empty, nil)
	if len(r1.msgs) == 0 {
		t.Fatal("unmapped boolean without Absent: run reported 0 failures, want > 0")
	}

	var r2 recordT
	allPrimitives := append([]xsd.QName{booleanQName(), decimalQName(), stringQName(), floatQName(), doubleQName(), hexBinaryQName(), base64BinaryQName(), durationQName(), dateTimeQName(), anyURIQName()}, gregorianQNames()...)
	run(&r2, empty, []Option{Absent(allPrimitives...)})
	if len(r2.msgs) != 0 {
		t.Fatalf("Absent(every vectored primitive): run reported %d failures, want 0", len(r2.msgs))
	}
}

func longQName() xsd.QName { return xsd.QName{Space: xsd.XMLSchemaNS, Local: "long"} }

// TestRunSkipsUnmappedDerived pins that run passes strict.New(), which leaves
// xs:long unmapped (the row checks that premise). It fails with the
// mappingOptional skip removed from run.
func TestRunSkipsUnmappedDerived(t *testing.T) {
	if _, ok := strict.New().Mapping(longQName()); ok {
		t.Fatal("strict.New() maps xs:long; the row needs a backend that does not")
	}
	r := recordT{dir: t.TempDir()}
	run(&r, strict.New(), nil)
	if len(r.msgs) != 0 {
		t.Fatalf("run over strict.New() reported %q, want nothing", r.msgs)
	}
}

// TestRunChecksMappedDerived pins that a mapped xs:long meets its vectors: a
// backend whose xs:long is strict's xs:decimal mapping accepts "1.0", and run
// reports it. It fails if the long vectors are absent or skipped when mapped.
func TestRunChecksMappedDerived(t *testing.T) {
	dec, ok := strict.New().Mapping(decimalQName())
	if !ok {
		t.Fatal("strict.New() does not map xs:decimal")
	}
	var long *typeVectors
	for i := range vectors {
		if vectors[i].typ == longQName() {
			long = &vectors[i]
		}
	}
	if long == nil || !slices.Contains(long.invalid, "1.0") {
		t.Fatal(`xs:long's vectors do not hold the invalid lexical "1.0"`)
	}
	b := value.Override(strict.New(), mapBackend{longQName(): dec})
	r := recordT{dir: t.TempDir()}
	run(&r, b, nil)
	want := `xs:long: Parse("1.0") accepted an invalid lexical (cvc-datatype-valid); want a mapping error`
	if !slices.Contains(r.msgs, want) {
		t.Errorf("run reported %q, want it to include %q", r.msgs, want)
	}
	for _, msg := range r.msgs {
		if !strings.HasPrefix(msg, "xs:long: ") {
			t.Errorf("run reported %q, want only xs:long failures", msg)
		}
	}
}

// TestMappingOptional pins that the skip is read off builtin.Types: a
// non-primitive builtin is optional, a primitive, a type outside the XSD
// namespace and a name builtin.Types does not hold are not.
func TestMappingOptional(t *testing.T) {
	xs := func(local string) xsd.QName { return xsd.QName{Space: xsd.XMLSchemaNS, Local: local} }
	cases := []struct {
		typ  xsd.QName
		want bool
	}{
		{xs("short"), true},
		{xs("integer"), true},
		{xs("NMTOKENS"), true},
		{xs("decimal"), false},
		{xs("precisionDecimal"), false},
		{xs("string"), false},
		{xsd.QName{Space: "urn:x", Local: "long"}, false},
		{xs("noSuchType"), false},
	}
	for _, c := range cases {
		if got := mappingOptional(c.typ); got != c.want {
			t.Errorf("mappingOptional(%s) = %v, want %v", c.typ.Display(), got, c.want)
		}
	}
}

// TestVectorTypesAreBuiltins pins that every vectors row names a type
// builtin.Types holds, so mappingOptional classifies each from the table rather
// than defaulting a misspelt name to required.
func TestVectorTypesAreBuiltins(t *testing.T) {
	for _, tv := range vectors {
		found := slices.ContainsFunc(builtin.Types, func(s builtin.TypeSpec) bool {
			return tv.typ.Space == xsd.XMLSchemaNS && s.Name == tv.typ.Local
		})
		if !found {
			t.Errorf("vectors row %s names no builtin.Types row", tv.typ.Display())
		}
	}
}

// TestRunPublic exercises the exported Run against a *testing.T with a correct
// backend: the public entry point must run the generated vectors and pass.
func TestRunPublic(t *testing.T) {
	Run(t, mapBackend{booleanQName(): correctBoolean()}, othersAbsent(booleanQName())...)
}

// orderedVal implements value.Ordered (hence value.Eq) so a synthetic mapping
// can produce a capability-carrying value.
type orderedVal struct{}

func (orderedVal) Eq(value.Value) bool            { return true }
func (orderedVal) Cmp(value.Value) value.Ordering { return value.Equal }

// TestRequiredCapabilityClassification pins the fixed facet→capability table,
// including that an unrecognized facet name is reported (ok=false).
func TestRequiredCapabilityClassification(t *testing.T) {
	cases := map[string]struct {
		cap capability
		ok  bool
	}{
		"minInclusive":     {capOrdered, true},
		"maxExclusive":     {capOrdered, true},
		"totalDigits":      {capDigitCounted, true},
		"fractionDigits":   {capDigitCounted, true},
		"length":           {capLengthed, true},
		"maxLength":        {capLengthed, true},
		"maxScale":         {capScaled, true},
		"enumeration":      {capEq, true},
		"explicitTimezone": {capTimezoneAware, true},
		"whiteSpace":       {capNone, true},
		"pattern":          {capNone, true},
		"assertions":       {capNone, true},
		"bogusFacet":       {capNone, false},
	}
	for facet, want := range cases {
		gotCap, gotOK := requiredCapability(facet)
		if gotCap != want.cap || gotOK != want.ok {
			t.Errorf("requiredCapability(%q) = (%v,%v), want (%v,%v)", facet, gotCap, gotOK, want.cap, want.ok)
		}
	}
}

// TestPackageDocCapabilityTable pins the package doc's facet-to-capability
// table to requiredCapability (STYLE D3): each row's facets classify as the
// row's capability, no facet sits in two rows, and every facet a builtin.Types
// row lists sits in one.
func TestPackageDocCapabilityTable(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "doc.go", nil, parser.ParseComments|parser.PackageClauseOnly)
	if err != nil {
		t.Fatalf("parse doc.go: %v", err)
	}
	content := new(comment.Parser).Parse(f.Doc.Text()).Content
	var table *comment.Code
	for i := 1; i < len(content) && table == nil; i++ {
		lead := string(new(comment.Printer).Text(&comment.Doc{Content: content[i-1 : i]}))
		code, ok := content[i].(*comment.Code)
		if ok && strings.Contains(lead, "not a spec rule") {
			table = code
		}
	}
	if table == nil {
		t.Fatal(`the package doc has no code block after a paragraph saying "not a spec rule"`)
	}
	rows := map[string]string{}
	for _, line := range strings.Split(strings.TrimSuffix(table.Text, "\n"), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			t.Fatalf("table row %q names no facet and capability", line)
		}
		want := fields[len(fields)-1]
		for _, facet := range fields[:len(fields)-1] {
			facet = strings.TrimSuffix(facet, ",")
			if prev, dup := rows[facet]; dup {
				t.Errorf("facet %s sits in two rows, %s and %s", facet, prev, want)
			}
			rows[facet] = want
			got, ok := requiredCapability(facet)
			if !ok {
				t.Errorf("table row facet %s is not classified by requiredCapability", facet)
				continue
			}
			name := capabilityName(got)
			if got == capNone {
				name = "none" // the table's spelling of capNone
			}
			if name != want {
				t.Errorf("table row says facet %s requires %s; requiredCapability says %s", facet, want, name)
			}
		}
	}
	for i := range builtin.Types {
		for _, facet := range builtin.Types[i].Facets {
			if _, ok := rows[string(facet.Name)]; !ok {
				t.Errorf("builtin.Types row %s lists facet %s, which the table has no row for", builtin.Types[i].Name, facet.Name)
			}
		}
	}
}

// TestCheckCapabilitiesCatchesMissing proves checkCapabilities fails loudly when
// a produced value misses a required capability and passes when it carries it.
func TestCheckCapabilitiesCatchesMissing(t *testing.T) {
	// A mapping whose value carries no capabilities at all.
	bare := value.Mapping{Parse: func(string, value.Context) (value.Value, error) { return struct{}{}, nil }}
	ordered := value.Mapping{Parse: func(string, value.Context) (value.Value, error) { return orderedVal{}, nil }}

	tv := typeVectors{
		typ:              xsd.QName{Space: xsd.XMLSchemaNS, Local: "synthetic"},
		valid:            []roundtrip{{lexical: "x", canonical: "x"}},
		applicableFacets: []string{"minInclusive"}, // requires value.Ordered
	}

	var miss recordT
	checkCapabilities(&miss, tv, bare)
	if len(miss.msgs) == 0 {
		t.Fatal("bare value missing value.Ordered: checkCapabilities reported 0 failures, want > 0")
	}

	var ok recordT
	checkCapabilities(&ok, tv, ordered)
	if len(ok.msgs) != 0 {
		t.Fatalf("ordered value: checkCapabilities reported %d failures, want 0", len(ok.msgs))
	}
}

// TestCheckCapabilitiesUnclassifiedFacet proves an applicable facet the table
// does not recognize is reported, never silently skipped.
func TestCheckCapabilitiesUnclassifiedFacet(t *testing.T) {
	tv := typeVectors{
		typ:              xsd.QName{Space: xsd.XMLSchemaNS, Local: "synthetic"},
		valid:            []roundtrip{{lexical: "x", canonical: "x"}},
		applicableFacets: []string{"bogusFacet"},
	}
	pass := value.Mapping{Parse: func(string, value.Context) (value.Value, error) { return orderedVal{}, nil }}
	var r recordT
	checkCapabilities(&r, tv, pass)
	if len(r.msgs) == 0 {
		t.Fatal("unclassified facet: checkCapabilities reported 0 failures, want > 0")
	}
}

// byteLenValue wraps a strict xs:string or xs:anyURI value, delegating value.Eq
// to it (so capability coverage still passes) while its Len counts UTF-8 bytes,
// not the characters rf-length measures string and anyURI in (Datatypes §4.3.1).
type byteLenValue struct {
	inner value.Eq
	bytes int
}

func (s byteLenValue) Eq(other value.Value) bool {
	o, ok := other.(byteLenValue)
	return ok && s.inner.Eq(o.inner)
}

func (s byteLenValue) Len() int { return s.bytes }

// byteLenMapping is strict's mapping for typ with each value wrapped in
// byteLenValue.
func byteLenMapping(t *testing.T, typ xsd.QName) value.Mapping {
	t.Helper()
	m, ok := strict.New().Mapping(typ)
	if !ok {
		t.Fatalf("strict.New() does not map %s", typ)
	}
	return value.Mapping{
		Parse: func(lexical string, ctx value.Context) (value.Value, error) {
			v, err := m.Parse(lexical, ctx)
			if err != nil {
				return nil, err
			}
			eq, ok := v.(value.Eq)
			if !ok {
				return nil, fmt.Errorf("strict's %s value %T is not value.Eq", typ, v)
			}
			return byteLenValue{inner: eq, bytes: len(lexical)}, nil
		},
		Canonical: func(v value.Value) (string, error) {
			return m.Canonical(v.(byteLenValue).inner)
		},
	}
}

// TestRunCatchesLenUnit pins that run fails a backend whose xs:string or
// xs:anyURI Len counts bytes: exactly the vectors whose byte count differs from
// their character count are reported. It fails with checkLength's call removed
// from checkRoundtrip, with the check run on each type's valid[0] alone (each
// type's is "", whose byte and character counts agree), and, on its anyURI row,
// with the anyURI row removed from tools/backendtestgen's build.
func TestRunCatchesLenUnit(t *testing.T) {
	tests := []struct {
		typ  xsd.QName
		want []string
	}{
		{stringQName(), []string{
			`xs:string: value of "café" has Len 5; want 4 (rf-length)`,
			`xs:string: value of "𝔘nicode" has Len 10; want 7 (rf-length)`,
		}},
		{anyURIQName(), []string{
			`xs:anyURI: value of "café" has Len 5; want 4 (rf-length)`,
			`xs:anyURI: value of "𝔘nicode" has Len 10; want 7 (rf-length)`,
			`xs:anyURI: value of "http://example.org/über#𝔘" has Len 29; want 25 (rf-length)`,
		}},
	}
	for _, tc := range tests {
		b := value.Override(strict.New(), mapBackend{tc.typ: byteLenMapping(t, tc.typ)})
		r := recordT{dir: t.TempDir()}
		run(&r, b, nil)
		if !slices.Equal(r.msgs, tc.want) {
			t.Errorf("%s: run reported %q, want %q", tc.typ.Local, r.msgs, tc.want)
		}
	}
}

// TestCheckLength pins checkLength per vector: a value that is not a
// value.Lengthed is reported, a Len below the vector's length is reported as
// one above it is (TestRunCatchesLenUnit), an equal Len is not, and a vector
// carrying no length is not checked.
func TestCheckLength(t *testing.T) {
	typ := xsd.QName{Space: xsd.XMLSchemaNS, Local: "synthetic"}
	var r recordT
	checkLength(&r, typ, roundtrip{lexical: "x", canonical: "x", length: new(1)}, orderedVal{})
	checkLength(&r, typ, roundtrip{lexical: "under", canonical: "under", length: new(4)}, byteLenValue{bytes: 3})
	checkLength(&r, typ, roundtrip{lexical: "equal", canonical: "equal", length: new(4)}, byteLenValue{bytes: 4})
	checkLength(&r, typ, roundtrip{lexical: "y", canonical: "y"}, orderedVal{})
	want := []string{
		`xs:synthetic: value of "x" lacks value.Lengthed; want Len 1 (rf-length)`,
		`xs:synthetic: value of "under" has Len 3; want 4 (rf-length)`,
	}
	if !slices.Equal(r.msgs, want) {
		t.Errorf("checkLength reported %q, want %q", r.msgs, want)
	}
}

// unwrapper is a mutant value below: unwrap returns the base value it wraps.
type unwrapper interface{ unwrap() value.Value }

// unwrap returns the base value v wraps when v is a mutant, else v.
func unwrap(v value.Value) value.Value {
	if w, ok := v.(unwrapper); ok {
		return w.unwrap()
	}
	return v
}

// floatingInner is the capability set strict's float and double values
// carry, all of which floatingMutant forwards.
type floatingInner interface {
	value.Ordered
	value.Identical
	value.Canonical
}

// floatingMutation names the one method a floatingMutant answers wrongly.
type floatingMutation int

const (
	// identicalAnswersEq makes Identical answer what Eq answers.
	identicalAnswersEq floatingMutation = iota
	// eqAnswersIdentical makes Eq answer what Identical answers.
	eqAnswersIdentical
)

// floatingMutant wraps a strict float or double value, forwarding every
// capability to it, its arguments unwrapped, except the method mut names.
type floatingMutant struct {
	inner floatingInner
	mut   floatingMutation
}

func (f floatingMutant) unwrap() value.Value                  { return f.inner }
func (f floatingMutant) Canonical() string                    { return f.inner.Canonical() }
func (f floatingMutant) Cmp(other value.Value) value.Ordering { return f.inner.Cmp(unwrap(other)) }

func (f floatingMutant) Eq(other value.Value) bool {
	if f.mut == eqAnswersIdentical {
		return f.inner.Identical(unwrap(other))
	}
	return f.inner.Eq(unwrap(other))
}

func (f floatingMutant) Identical(other value.Value) bool {
	if f.mut == identicalAnswersEq {
		return f.inner.Eq(unwrap(other))
	}
	return f.inner.Identical(unwrap(other))
}

// dateTimeInner is the capability set strict's dateTime value carries, all of
// which dateTimeMutant forwards.
type dateTimeInner interface {
	value.Ordered
	value.Identical
	value.TimezoneAware
	value.Canonical
}

// dateTimeMutant wraps a strict dateTime value, forwarding every capability to
// it except Cmp, which imputes Z to a timezone-less value: it re-parses lex,
// the lexical the value came from, with "Z" appended through base.
type dateTimeMutant struct {
	inner dateTimeInner
	lex   string
	base  value.Mapping
}

func (d dateTimeMutant) unwrap() value.Value              { return d.inner }
func (d dateTimeMutant) Canonical() string                { return d.inner.Canonical() }
func (d dateTimeMutant) HasTimezone() bool                { return d.inner.HasTimezone() }
func (d dateTimeMutant) Eq(other value.Value) bool        { return d.inner.Eq(unwrap(other)) }
func (d dateTimeMutant) Identical(other value.Value) bool { return d.inner.Identical(unwrap(other)) }

func (d dateTimeMutant) Cmp(other value.Value) value.Ordering {
	y := unwrap(other)
	if o, ok := other.(dateTimeMutant); ok {
		y = o.zoned()
	}
	return d.zoned().Cmp(y)
}

// zoned is d's value with Z imputed where it has no timezone.
func (d dateTimeMutant) zoned() value.Ordered {
	if d.inner.HasTimezone() {
		return d.inner
	}
	v, err := d.base.Parse(d.lex+"Z", nil)
	if err != nil {
		panic(fmt.Sprintf("dateTime %q parsed without a timezone, but not with Z appended: %v", d.lex, err))
	}
	return v.(value.Ordered)
}

// decimalInner is the capability set strict's decimal value carries, all of
// which decimalMutant forwards.
type decimalInner interface {
	value.Ordered
	value.DigitCounted
	value.Canonical
}

// decimalMutant wraps a strict decimal value, forwarding every capability to
// it except Cmp, which answers Incomparable for every pair.
type decimalMutant struct{ inner decimalInner }

func (d decimalMutant) unwrap() value.Value            { return d.inner }
func (d decimalMutant) Canonical() string              { return d.inner.Canonical() }
func (d decimalMutant) Cmp(value.Value) value.Ordering { return value.Incomparable }
func (d decimalMutant) Eq(other value.Value) bool      { return d.inner.Eq(unwrap(other)) }
func (d decimalMutant) TotalDigits() int               { return d.inner.TotalDigits() }
func (d decimalMutant) FractionDigits() int            { return d.inner.FractionDigits() }

// mutantMapping is strict's mapping of typ with each value wrap returns in
// place of the strict value lex parsed to, and Canonical unwrapping it.
func mutantMapping(t *testing.T, typ xsd.QName, wrap func(base value.Mapping, lex string, v value.Value) (value.Value, error)) value.Mapping {
	t.Helper()
	base, ok := strict.New().Mapping(typ)
	if !ok {
		t.Fatalf("strict.New() does not map %s", typ.Display())
	}
	return value.Mapping{
		Parse: func(lex string, ctx value.Context) (value.Value, error) {
			v, err := base.Parse(lex, ctx)
			if err != nil {
				return nil, err
			}
			return wrap(base, lex, v)
		},
		Canonical: func(v value.Value) (string, error) { return base.Canonical(unwrap(v)) },
	}
}

// floatingWrap wraps a strict float or double value in a floatingMutant.
func floatingWrap(mut floatingMutation) func(value.Mapping, string, value.Value) (value.Value, error) {
	return func(_ value.Mapping, _ string, v value.Value) (value.Value, error) {
		inner, ok := v.(floatingInner)
		if !ok {
			return nil, fmt.Errorf("strict value %T lacks a capability floatingMutant forwards", v)
		}
		return floatingMutant{inner: inner, mut: mut}, nil
	}
}

// dateTimeWrap wraps a strict dateTime value in a dateTimeMutant.
func dateTimeWrap(base value.Mapping, lex string, v value.Value) (value.Value, error) {
	inner, ok := v.(dateTimeInner)
	if !ok {
		return nil, fmt.Errorf("strict value %T lacks a capability dateTimeMutant forwards", v)
	}
	return dateTimeMutant{inner: inner, lex: lex, base: base}, nil
}

// decimalWrap wraps a strict decimal value in a decimalMutant.
func decimalWrap(_ value.Mapping, _ string, v value.Value) (value.Value, error) {
	inner, ok := v.(decimalInner)
	if !ok {
		return nil, fmt.Errorf("strict value %T lacks a capability decimalMutant forwards", v)
	}
	return decimalMutant{inner: inner}, nil
}

// rowOf returns the vectors row of typ.
func rowOf(t *testing.T, typ xsd.QName) typeVectors {
	t.Helper()
	for _, tv := range vectors {
		if tv.typ == typ {
			return tv
		}
	}
	t.Fatalf("vectors carry no row for %s", typ.Display())
	return typeVectors{}
}

// TestRunCatchesOrderAndIdentity pins that each mutant, strict's mapping of
// one type with one method answering wrongly, passes every check but the
// order-and-identity one (its row run through checkType with pairs nil reports
// nothing) and that run over strict with the mutant composed in reports exactly
// the pair failures listed: float and double Identical answering Eq and Eq
// answering Identical fail NaN/NaN and 0/-0, a dateTime Cmp imputing Z fails
// the timezone-less pair the ±14:00 imputations leave Incomparable, and a
// decimal Cmp answering Incomparable fails both decimal pairs, each in both
// orientations.
func TestRunCatchesOrderAndIdentity(t *testing.T) {
	cases := []struct {
		name string
		typ  xsd.QName
		wrap func(value.Mapping, string, value.Value) (value.Value, error)
		want []string
	}{
		{"float Identical answers Eq", floatQName(), floatingWrap(identicalAnswersEq), []string{
			`xs:float: value of "NaN" identical to value of "NaN" = false; want true`,
			`xs:float: value of "NaN" identical to value of "NaN" = false; want true`,
			`xs:float: value of "0" identical to value of "-0" = true; want false`,
			`xs:float: value of "-0" identical to value of "0" = true; want false`,
		}},
		{"float Eq answers Identical", floatQName(), floatingWrap(eqAnswersIdentical), []string{
			`xs:float: value of "NaN" Eq value of "NaN" = true; want false`,
			`xs:float: value of "NaN" Eq value of "NaN" = true; want false`,
			`xs:float: value of "0" Eq value of "-0" = false; want true`,
			`xs:float: value of "-0" Eq value of "0" = false; want true`,
		}},
		{"double Identical answers Eq", doubleQName(), floatingWrap(identicalAnswersEq), []string{
			`xs:double: value of "NaN" identical to value of "NaN" = false; want true`,
			`xs:double: value of "NaN" identical to value of "NaN" = false; want true`,
			`xs:double: value of "0" identical to value of "-0" = true; want false`,
			`xs:double: value of "-0" identical to value of "0" = true; want false`,
		}},
		{"double Eq answers Identical", doubleQName(), floatingWrap(eqAnswersIdentical), []string{
			`xs:double: value of "NaN" Eq value of "NaN" = true; want false`,
			`xs:double: value of "NaN" Eq value of "NaN" = true; want false`,
			`xs:double: value of "0" Eq value of "-0" = false; want true`,
			`xs:double: value of "-0" Eq value of "0" = false; want true`,
		}},
		{"dateTime Cmp imputes Z", dateTimeQName(), dateTimeWrap, []string{
			`xs:dateTime: value of "2000-01-01T12:00:00" Cmp value of "2000-01-01T12:00:00Z" = Equal; want Incomparable`,
			`xs:dateTime: value of "2000-01-01T12:00:00Z" Cmp value of "2000-01-01T12:00:00" = Equal; want Incomparable`,
		}},
		{"decimal Cmp always Incomparable", decimalQName(), decimalWrap, []string{
			`xs:decimal: value of "1.5" Cmp value of "2" = Incomparable; want Less`,
			`xs:decimal: value of "2" Cmp value of "1.5" = Incomparable; want Greater`,
			`xs:decimal: value of "2.0" Cmp value of "2.00" = Incomparable; want Equal`,
			`xs:decimal: value of "2.00" Cmp value of "2.0" = Incomparable; want Equal`,
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := mutantMapping(t, c.typ, c.wrap)
			row := rowOf(t, c.typ)
			if len(row.pairs) == 0 {
				t.Fatalf("%s's row carries no pairs", c.typ.Display())
			}
			row.pairs = nil
			var green recordT
			checkType(&green, row, m)
			if len(green.msgs) != 0 {
				t.Errorf("checkType without pairs reported %q, want nothing", green.msgs)
			}
			red := recordT{dir: t.TempDir()}
			run(&red, value.Override(strict.New(), mapBackend{c.typ: m}), nil)
			if !slices.Equal(red.msgs, c.want) {
				t.Errorf("run reported %q, want %q", red.msgs, c.want)
			}
		})
	}
}

// TestCheckPairParseAndCapability pins checkPair's other failures over the
// generated float pairs: a mapping rejecting every lexical is reported once
// per pair, naming its first lexical; one rejecting each lexical with a
// leading '-' is reported naming the second; and one whose values lack
// value.Ordered is reported once per orientation.
func TestCheckPairParseAndCapability(t *testing.T) {
	row := rowOf(t, floatQName())
	base, ok := strict.New().Mapping(floatQName())
	if !ok {
		t.Fatal("strict.New() does not map xs:float")
	}
	reject := func(lex string) error {
		return fmt.Errorf("%q rejected", lex)
	}
	cases := []struct {
		name  string
		parse func(string, value.Context) (value.Value, error)
		want  []string
	}{
		{"rejects all", func(lex string, _ value.Context) (value.Value, error) { return nil, reject(lex) }, []string{
			`xs:float: Parse("NaN") = error "NaN" rejected; want it to map (order-and-identity pair "NaN"/"NaN")`,
			`xs:float: Parse("0") = error "0" rejected; want it to map (order-and-identity pair "0"/"-0")`,
			`xs:float: Parse("INF") = error "INF" rejected; want it to map (order-and-identity pair "INF"/"-INF")`,
		}},
		{"rejects negatives", func(lex string, ctx value.Context) (value.Value, error) {
			if strings.HasPrefix(lex, "-") {
				return nil, reject(lex)
			}
			return base.Parse(lex, ctx)
		}, []string{
			`xs:float: Parse("-0") = error "-0" rejected; want it to map (order-and-identity pair "0"/"-0")`,
			`xs:float: Parse("-INF") = error "-INF" rejected; want it to map (order-and-identity pair "INF"/"-INF")`,
		}},
		{"unordered values", func(string, value.Context) (value.Value, error) { return struct{}{}, nil }, []string{
			`xs:float: value of "NaN" lacks value.Ordered; want its Cmp against "NaN" to be Incomparable`,
			`xs:float: value of "NaN" lacks value.Ordered; want its Cmp against "NaN" to be Incomparable`,
			`xs:float: value of "0" lacks value.Ordered; want its Cmp against "-0" to be Equal`,
			`xs:float: value of "-0" lacks value.Ordered; want its Cmp against "0" to be Equal`,
			`xs:float: value of "INF" lacks value.Ordered; want its Cmp against "-INF" to be Greater`,
			`xs:float: value of "-INF" lacks value.Ordered; want its Cmp against "INF" to be Less`,
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var r recordT
			for _, p := range row.pairs {
				checkPair(&r, row.typ, value.Mapping{Parse: c.parse}, p)
			}
			if !slices.Equal(r.msgs, c.want) {
				t.Errorf("checkPair reported %q, want %q", r.msgs, c.want)
			}
		})
	}
}

// withhold is a test value.Backend answering ok false for the types in hidden
// and delegating every other type to b: the withholding view Absent's doc
// tells a deviating backend to hand Run.
type withhold struct {
	b      value.Backend
	hidden []xsd.QName
}

func (w withhold) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if slices.Contains(w.hidden, typ) {
		return value.Mapping{}, false
	}
	return w.b.Mapping(typ)
}

// yearlessDuration is strict.New() with xs:duration's mapping rejecting any
// year or month component, as a time.Duration-backed mapping would: a
// deviation the duration vectors catch.
func yearlessDuration(t *testing.T) value.Backend {
	t.Helper()
	m := mutantMapping(t, durationQName(), func(_ value.Mapping, lex string, v value.Value) (value.Value, error) {
		date, _, _ := strings.Cut(lex, "T")
		if strings.ContainsAny(date, "YM") {
			return nil, xsderr.New("cvc-datatype-valid", xsderr.Loc{}, "duration %q has a year or month component", lex)
		}
		return v, nil
	})
	return value.Override(strict.New(), mapBackend{durationQName(): m})
}

// TestRunDeviatingBackend pins the deviating-backend shape Absent's doc
// states: the yearless duration fails run as given and with xs:duration
// declared Absent alone, and passes withheld and declared Absent. The second
// run fails if Absent skips a mapped type; the third if run reports a withheld
// type declared Absent, or if withhold leaks the mapping it withholds.
func TestRunDeviatingBackend(t *testing.T) {
	dev := yearlessDuration(t)
	for _, tc := range []struct {
		name  string
		b     value.Backend
		opts  []Option
		fails bool
	}{
		{"as given", dev, nil, true},
		{"Absent alone", dev, []Option{Absent(durationQName())}, true},
		{"withheld and Absent", withhold{dev, []xsd.QName{durationQName()}}, []Option{Absent(durationQName())}, false},
	} {
		r := recordT{dir: t.TempDir()}
		run(&r, tc.b, tc.opts)
		if got := len(r.msgs) > 0; got != tc.fails {
			t.Errorf("%s: run reported %q, want failures: %t", tc.name, r.msgs, tc.fails)
		}
	}
}
