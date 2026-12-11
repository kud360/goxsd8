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

// gregorianQNames are the seven-property date/time siblings (issue #109), a
// separate group so othersAbsent and the all-primitives Absent list stay one
// source.
func gregorianQNames() []xsd.QName {
	locals := []string{"time", "date", "gYearMonth", "gYear", "gMonthDay", "gDay", "gMonth"}
	out := make([]xsd.QName, len(locals))
	for i, l := range locals {
		out[i] = xsd.QName{Space: xsd.XMLSchemaNS, Local: l}
	}
	return out
}

// othersAbsent declares the vectored primitives other than boolean absent, so
// the boolean-only test backends below are checked purely on boolean without
// Run reporting the (intentionally) unmapped decimal/string/float/double/
// hexBinary/base64Binary/duration/dateTime and seven-property sibling vectors;
// Run skips the unmapped non-primitives (long, unsignedInt) itself.
func othersAbsent() []Option {
	absent := append([]xsd.QName{decimalQName(), stringQName(), floatQName(), doubleQName(), hexBinaryQName(), base64BinaryQName(), durationQName(), dateTimeQName()}, gregorianQNames()...)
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
// without failing the enclosing test.
type recordT struct{ msgs []string }

func (r *recordT) Errorf(format string, args ...any) {
	r.msgs = append(r.msgs, fmt.Sprintf(format, args...))
}
func (r *recordT) Helper() {}

func TestRunCatchesBackends(t *testing.T) {
	good := mapBackend{booleanQName(): correctBoolean()}
	var rg recordT
	run(&rg, good, othersAbsent())
	if len(rg.msgs) != 0 {
		t.Fatalf("correct backend: run reported %d failures, want 0", len(rg.msgs))
	}

	bad := mapBackend{booleanQName(): buggyBoolean()}
	var rb recordT
	run(&rb, bad, othersAbsent())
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
	allPrimitives := append([]xsd.QName{booleanQName(), decimalQName(), stringQName(), floatQName(), doubleQName(), hexBinaryQName(), base64BinaryQName(), durationQName(), dateTimeQName()}, gregorianQNames()...)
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
	var r recordT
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
	var r recordT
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
	Run(t, mapBackend{booleanQName(): correctBoolean()}, othersAbsent()...)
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

// byteLenString wraps a strict xs:string value, delegating value.Eq to it (so
// capability coverage still passes) while its Len counts UTF-8 bytes, not the
// characters rf-length measures string in (Datatypes §4.3.1).
type byteLenString struct {
	inner value.Eq
	bytes int
}

func (s byteLenString) Eq(other value.Value) bool {
	o, ok := other.(byteLenString)
	return ok && s.inner.Eq(o.inner)
}

func (s byteLenString) Len() int { return s.bytes }

// byteLenStringMapping is strict's xs:string mapping with each value wrapped in
// byteLenString.
func byteLenStringMapping(t *testing.T) value.Mapping {
	t.Helper()
	str, ok := strict.New().Mapping(stringQName())
	if !ok {
		t.Fatal("strict.New() does not map xs:string")
	}
	return value.Mapping{
		Parse: func(lexical string, ctx value.Context) (value.Value, error) {
			v, err := str.Parse(lexical, ctx)
			if err != nil {
				return nil, err
			}
			eq, ok := v.(value.Eq)
			if !ok {
				return nil, fmt.Errorf("strict's xs:string value %T is not value.Eq", v)
			}
			return byteLenString{inner: eq, bytes: len(lexical)}, nil
		},
		Canonical: func(v value.Value) (string, error) {
			return str.Canonical(v.(byteLenString).inner)
		},
	}
}

// TestRunCatchesLenUnit pins that run fails a backend whose xs:string Len counts
// bytes: exactly the two vectors whose byte count differs from their character
// count are reported. It fails with checkLength's call removed from
// checkRoundtrip, and with the check run on each type's valid[0] alone (xs:string's
// is "", whose byte and character counts agree).
func TestRunCatchesLenUnit(t *testing.T) {
	b := value.Override(strict.New(), mapBackend{stringQName(): byteLenStringMapping(t)})
	var r recordT
	run(&r, b, nil)
	want := []string{
		`xs:string: value of "café" has Len 5; want 4 (rf-length)`,
		`xs:string: value of "𝔘nicode" has Len 10; want 7 (rf-length)`,
	}
	if !slices.Equal(r.msgs, want) {
		t.Errorf("run reported %q, want %q", r.msgs, want)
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
	checkLength(&r, typ, roundtrip{lexical: "under", canonical: "under", length: new(4)}, byteLenString{bytes: 3})
	checkLength(&r, typ, roundtrip{lexical: "equal", canonical: "equal", length: new(4)}, byteLenString{bytes: 4})
	checkLength(&r, typ, roundtrip{lexical: "y", canonical: "y"}, orderedVal{})
	want := []string{
		`xs:synthetic: value of "x" lacks value.Lengthed; want Len 1 (rf-length)`,
		`xs:synthetic: value of "under" has Len 3; want 4 (rf-length)`,
	}
	if !slices.Equal(r.msgs, want) {
		t.Errorf("checkLength reported %q, want %q", r.msgs, want)
	}
}
