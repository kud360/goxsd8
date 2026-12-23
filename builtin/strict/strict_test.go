package strict_test

import (
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin"
	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/value/backendtest"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// TestBackendtestCertification is the headline acceptance of #14: the strict
// backend passes the shared conformance kit for the #27 cohort, every check
// backendtest's package doc's Contract lists. strict maps every primitive
// the kit has vectors for and Run skips the non-primitives it does not map,
// so no Absent option is needed.
func TestBackendtestCertification(t *testing.T) {
	backendtest.Run(t, strict.New())
}

func TestBackendCoverage(t *testing.T) {
	backend := strict.New()
	for _, local := range []string{"decimal", "precisionDecimal", "boolean", "string", "anyURI", "float", "double", "hexBinary", "base64Binary", "duration", "dateTime", "time", "date", "gYearMonth", "gYear", "gMonthDay", "gDay", "gMonth"} {
		m, ok := backend.Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: local})
		if !ok {
			t.Errorf("Mapping(xs:%s): ok=false, want true", local)
			continue
		}
		if m.Parse == nil {
			t.Errorf("Mapping(xs:%s): Parse is nil", local)
		}
		if m.Canonical == nil {
			t.Errorf("Mapping(xs:%s): Canonical is nil (this cohort defines a canonical map)", local)
		}
	}
	// QName and NOTATION are mapped too, but legitimately have a nil Canonical:
	// the spec defines no canonical representation for either (§3.3.18/§3.3.19).
	for _, local := range []string{"QName", "NOTATION"} {
		m, ok := backend.Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: local})
		if !ok {
			t.Errorf("Mapping(xs:%s): ok=false, want true", local)
			continue
		}
		if m.Parse == nil {
			t.Errorf("Mapping(xs:%s): Parse is nil", local)
		}
		if m.Canonical != nil {
			t.Errorf("Mapping(xs:%s): Canonical is non-nil; the spec defines no canonical form (§3.3.18/§3.3.19)", local)
		}
	}
}

func TestBackendUnmapped(t *testing.T) {
	backend := strict.New()
	// A type outside the cohort, and a same-local name in the wrong namespace,
	// are both unmapped.
	for _, q := range []xsd.QName{
		{Space: xsd.XMLSchemaNS, Local: "integer"},
		{Space: "urn:other", Local: "decimal"},
		{Local: "decimal"},
	} {
		if _, ok := backend.Mapping(q); ok {
			t.Errorf("Mapping(%s): ok=true, want false", q)
		}
	}
}

// TestSeedCoversAllPrimitives proves precisionDecimal was the last unmapped
// primitive: with it mapped, builtin.Seed(strict.New()) reports NO
// MissingPrimitivesError — strict now supplies a spec-exact mapping for every one
// of the 20 builtin primitives, so Seed succeeds and returns the full component set.
func TestSeedCoversAllPrimitives(t *testing.T) {
	components, err := builtin.Seed(strict.New())
	var missing *builtin.MissingPrimitivesError
	if errors.As(err, &missing) {
		t.Fatalf("Seed(strict.New()) still reports missing primitives %v; strict must map all 20", missing.Missing)
	}
	if err != nil {
		t.Fatalf("Seed(strict.New()) error = %v, want nil", err)
	}
	if len(components) != len(builtin.Types)+2 {
		t.Errorf("Seed returned %d components, want %d (len(Types)+2 for anySimpleType and error)", len(components), len(builtin.Types)+2)
	}
}

func mappingFor(t *testing.T, local string) value.Mapping {
	t.Helper()
	m, ok := strict.New().Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: local})
	if !ok {
		t.Fatalf("strict backend does not map xs:%s", local)
	}
	return m
}

func TestBooleanParseAndCanonical(t *testing.T) {
	m := mappingFor(t, "boolean")
	// f-booleanLexmap / f-booleanCanmap (§3.3.2.2): 1→true, 0→false, canonical
	// is always the word form.
	cases := map[string]string{
		"true":  "true",
		"false": "false",
		"1":     "true",
		"0":     "false",
	}
	for lex, wantCanon := range cases {
		v, err := m.Parse(lex, nil)
		if err != nil {
			t.Errorf("Parse(%q): unexpected error %v", lex, err)
			continue
		}
		got, err := m.Canonical(v)
		if err != nil {
			t.Errorf("Canonical(%q): unexpected error %v", lex, err)
			continue
		}
		if got != wantCanon {
			t.Errorf("Canonical(Parse(%q)) = %q, want %q", lex, got, wantCanon)
		}
	}
}

func TestBooleanReject(t *testing.T) {
	m := mappingFor(t, "boolean")
	// Exactly the four literals — no case or whitespace variants
	// (boolean-lexical-mapping, §3.3.2.1).
	for _, lex := range []string{"True", "FALSE", "TRUE", "yes", "no", " true", "true ", "2", "", "01"} {
		_, err := m.Parse(lex, nil)
		if err == nil {
			t.Errorf("Parse(%q): want lexical-space error, got nil", lex)
			continue
		}
		if rule, ok := xsderr.RuleOf(err); !ok || rule != "cvc-datatype-valid" {
			t.Errorf("Parse(%q): rule = %q (ok=%v), want cvc-datatype-valid", lex, rule, ok)
		}
	}
}

// TestEmitterCarriers pins New's doc: of every builtin type strict maps,
// xs:boolean's, xs:decimal's, xs:precisionDecimal's, xs:string's,
// xs:anyURI's, xs:float's, xs:double's, xs:hexBinary's, xs:base64Binary's,
// xs:duration's, xs:dayTimeDuration's and xs:yearMonthDuration's Mappings,
// the eight date and time datatypes' of temporalTargets,
// xs:dateTimeStamp's, dateTime's aliased, and xs:QName's and xs:NOTATION's
// alone carry a value.Emitter.
func TestEmitterCarriers(t *testing.T) {
	backend := strict.New()
	carriers := []string{"boolean", "decimal", "precisionDecimal", "string", "anyURI", "float", "double", "hexBinary", "base64Binary", "duration", "dayTimeDuration", "yearMonthDuration", "dateTimeStamp", "QName", "NOTATION"}
	for _, tc := range temporalTargets {
		carriers = append(carriers, tc.local)
	}
	for _, spec := range builtin.Types {
		m, ok := backend.Mapping(xsd.QName{Space: xsd.XMLSchemaNS, Local: spec.Name})
		if !ok {
			continue
		}
		if got, want := m.Emitter != nil, slices.Contains(carriers, spec.Name); got != want {
			t.Errorf("Mapping(xs:%s).Emitter != nil = %v, want %v", spec.Name, got, want)
		}
	}
}

// TestBooleanEmitTargets pins boolEmitter's doc: Emit answers ok only for
// target bool, with the one import its source uses, and answers false,
// without panicking, for a defined bool type, other types and nil.
func TestBooleanEmitTargets(t *testing.T) {
	type definedBool bool
	e := mappingFor(t, "boolean").Emitter
	fn, imports, ok := e.Emit(reflect.TypeFor[bool]())
	if !ok || fn == "" || !slices.Equal(imports, []string{"github.com/kud360/goxsd8/xsderr"}) {
		t.Errorf("Emit(bool) = (%q, %q, %v), want a function, [github.com/kud360/goxsd8/xsderr], true", fn, imports, ok)
	}
	for _, target := range []reflect.Type{reflect.TypeFor[definedBool](), reflect.TypeFor[string](), reflect.TypeFor[int](), nil} {
		if fn, imports, ok := e.Emit(target); ok || fn != "" || imports != nil {
			t.Errorf("Emit(%v) = (%q, %q, %v), want (\"\", nil, false)", target, fn, imports, ok)
		}
	}
}

// TestStringEmitTargets pins stringEmitter's and anyURIEmitter's docs: each
// Emit answers ok only for target string, a function to it with the imports
// its source uses, naming its own type in its rejection, and answers false,
// without panicking, for a defined string type, []byte, bool and nil.
func TestStringEmitTargets(t *testing.T) {
	type definedString string
	for _, local := range []string{"string", "anyURI"} {
		e := mappingFor(t, local).Emitter
		fn, imports, ok := e.Emit(reflect.TypeFor[string]())
		if !ok || !strings.HasPrefix(fn, "func(lexical []byte) (string, error) {") || !strings.Contains(fn, "lexical, i, \""+local+"\")") || !slices.Equal(imports, []string{"github.com/kud360/goxsd8/xsderr", "unicode/utf8"}) {
			t.Errorf("xs:%s Emit(string) = (%q, %q, %v), want a function to string naming %q, [github.com/kud360/goxsd8/xsderr unicode/utf8], true", local, fn, imports, ok, local)
		}
		for _, target := range []reflect.Type{reflect.TypeFor[definedString](), reflect.TypeFor[[]byte](), reflect.TypeFor[bool](), nil} {
			if fn, imports, ok := e.Emit(target); ok || fn != "" || imports != nil {
				t.Errorf("xs:%s Emit(%v) = (%q, %q, %v), want (\"\", nil, false)", local, target, fn, imports, ok)
			}
		}
	}
}

// TestBinaryEmitTargets pins hexBinaryEmitter's and base64BinaryEmitter's
// docs: each Emit answers ok only for target []byte, a function to it with
// the imports its source uses, the two functions distinct, and answers
// false, without panicking, for a defined []byte type, string and nil.
// TestEmitAppendTargets pins their EmitAppend.
func TestBinaryEmitTargets(t *testing.T) {
	type definedBytes []byte
	var functions []string
	for _, tc := range []struct {
		local   string
		imports []string
	}{
		{"hexBinary", []string{"encoding/hex", "github.com/kud360/goxsd8/xsderr"}},
		{"base64Binary", []string{"github.com/kud360/goxsd8/xsderr"}},
	} {
		e := mappingFor(t, tc.local).Emitter
		fn, imports, ok := e.Emit(reflect.TypeFor[[]byte]())
		if !ok || !strings.HasPrefix(fn, "func(lexical []byte) ([]byte, error) {") || !slices.Equal(imports, tc.imports) {
			t.Errorf("xs:%s Emit([]byte) = (%q, %q, %v), want a function to []byte, %q, true", tc.local, fn, imports, ok, tc.imports)
		}
		functions = append(functions, fn)
		for _, target := range []reflect.Type{reflect.TypeFor[definedBytes](), reflect.TypeFor[string](), nil} {
			if fn, imports, ok := e.Emit(target); ok || fn != "" || imports != nil {
				t.Errorf("xs:%s Emit(%v) = (%q, %q, %v), want (\"\", nil, false)", tc.local, target, fn, imports, ok)
			}
		}
	}
	if functions[0] == functions[1] {
		t.Errorf("xs:hexBinary's and xs:base64Binary's Emit([]byte) write the same function")
	}
}

// TestFloatEmitTargets pins floatEmitter's and doubleEmitter's docs: each
// Emit answers ok only for its own target, float32 for xs:float and float64
// for xs:double, a function to it with the imports its source uses, and
// answers false, without panicking, for the other's target, a defined type
// over its own, float's and double's being ParseFloat at 32 and 64 bits
// apart, and nil. TestEmitAppendTargets pins their EmitAppend.
func TestFloatEmitTargets(t *testing.T) {
	type definedFloat32 float32
	type definedFloat64 float64
	imports := []string{"github.com/kud360/goxsd8/xsderr", "math", "strconv"}
	for _, tc := range []struct {
		local  string
		target reflect.Type
		bits   string
		not    []reflect.Type
	}{
		{"float", reflect.TypeFor[float32](), "32)", []reflect.Type{reflect.TypeFor[float64](), reflect.TypeFor[definedFloat32](), reflect.TypeFor[int32](), nil}},
		{"double", reflect.TypeFor[float64](), "64)", []reflect.Type{reflect.TypeFor[float32](), reflect.TypeFor[definedFloat64](), reflect.TypeFor[int64](), nil}},
	} {
		e := mappingFor(t, tc.local).Emitter
		fn, got, ok := e.Emit(tc.target)
		if !ok || !strings.HasPrefix(fn, "func(lexical []byte) ("+tc.target.String()+", error) {") || !strings.Contains(fn, "strconv.ParseFloat(string(lexical), "+tc.bits) || !slices.Equal(got, imports) {
			t.Errorf("xs:%s Emit(%v) = (%q, %q, %v), want a function to %v reading ParseFloat at %s bits, %q, true", tc.local, tc.target, fn, got, ok, tc.target, strings.TrimSuffix(tc.bits, ")"), imports)
		}
		for _, target := range tc.not {
			if fn, imports, ok := e.Emit(target); ok || fn != "" || imports != nil {
				t.Errorf("xs:%s Emit(%v) = (%q, %q, %v), want (\"\", nil, false)", tc.local, target, fn, imports, ok)
			}
		}
	}
}

// TestDecimalEmitTargets pins decimalEmitter's doc: Emit answers ok for each
// sized Go integer, big.Int and big.Rat, with the imports its source uses,
// and false, without panicking, for a defined integer type, a defined type
// over big.Int, unsized integers, pointers to big.Int and big.Rat, bool and
// nil.
func TestDecimalEmitTargets(t *testing.T) {
	type definedInt32 int32
	type definedBigInt big.Int
	sized := []string{"fmt", "github.com/kud360/goxsd8/xsderr"}
	bigs := []string{"fmt", "github.com/kud360/goxsd8/xsderr", "math/big"}
	e := mappingFor(t, "decimal").Emitter
	for _, tc := range []struct {
		target  reflect.Type
		imports []string
	}{
		{reflect.TypeFor[int8](), sized}, {reflect.TypeFor[int16](), sized}, {reflect.TypeFor[int32](), sized}, {reflect.TypeFor[int64](), sized},
		{reflect.TypeFor[uint8](), sized}, {reflect.TypeFor[uint16](), sized}, {reflect.TypeFor[uint32](), sized}, {reflect.TypeFor[uint64](), sized},
		{reflect.TypeFor[big.Int](), bigs}, {reflect.TypeFor[big.Rat](), bigs},
	} {
		fn, imports, ok := e.Emit(tc.target)
		if !ok || !strings.HasPrefix(fn, "func(lexical []byte) ("+tc.target.String()+", error) {") || !slices.Equal(imports, tc.imports) {
			t.Errorf("Emit(%v) = (%q, %q, %v), want a function to %v, %q, true", tc.target, fn, imports, ok, tc.target, tc.imports)
		}
	}
	for _, target := range []reflect.Type{reflect.TypeFor[definedInt32](), reflect.TypeFor[definedBigInt](), reflect.TypeFor[int](), reflect.TypeFor[uint](), reflect.TypeFor[*big.Int](), reflect.TypeFor[*big.Rat](), reflect.TypeFor[bool](), nil} {
		if fn, imports, ok := e.Emit(target); ok || fn != "" || imports != nil {
			t.Errorf("Emit(%v) = (%q, %q, %v), want (\"\", nil, false)", target, fn, imports, ok)
		}
	}
}

// TestEmitAppendTargets pins each EmitAppend's doc: boolEmitter's answers ok
// only for target bool and decimalEmitter's for each sized Go integer, each
// with a function literal over target importing strconv alone, and every
// other target, big.Int and big.Rat among them, and every target of
// stringEmitter's, anyURIEmitter's, hexBinaryEmitter's,
// base64BinaryEmitter's, floatEmitter's and doubleEmitter's, []byte, float32
// and float64 among them, answers ("", nil, false) without panicking.
func TestEmitAppendTargets(t *testing.T) {
	type definedBool bool
	type definedInt32 int32
	sized := []reflect.Type{
		reflect.TypeFor[int8](), reflect.TypeFor[int16](), reflect.TypeFor[int32](), reflect.TypeFor[int64](),
		reflect.TypeFor[uint8](), reflect.TypeFor[uint16](), reflect.TypeFor[uint32](), reflect.TypeFor[uint64](),
	}
	others := []reflect.Type{
		reflect.TypeFor[definedBool](), reflect.TypeFor[definedInt32](), reflect.TypeFor[int](), reflect.TypeFor[uint](),
		reflect.TypeFor[big.Int](), reflect.TypeFor[big.Rat](), reflect.TypeFor[*big.Int](), reflect.TypeFor[string](), nil,
	}
	for _, tc := range []struct {
		local      string
		emits, not []reflect.Type
	}{
		{"boolean", []reflect.Type{reflect.TypeFor[bool]()}, slices.Concat(sized, others)},
		{"decimal", sized, append([]reflect.Type{reflect.TypeFor[bool]()}, others...)},
		{"string", nil, slices.Concat([]reflect.Type{reflect.TypeFor[bool]()}, sized, others)},
		{"anyURI", nil, slices.Concat([]reflect.Type{reflect.TypeFor[bool]()}, sized, others)},
		{"hexBinary", nil, slices.Concat([]reflect.Type{reflect.TypeFor[bool](), reflect.TypeFor[[]byte]()}, sized, others)},
		{"base64Binary", nil, slices.Concat([]reflect.Type{reflect.TypeFor[bool](), reflect.TypeFor[[]byte]()}, sized, others)},
		{"float", nil, slices.Concat([]reflect.Type{reflect.TypeFor[bool](), reflect.TypeFor[float32](), reflect.TypeFor[float64]()}, sized, others)},
		{"double", nil, slices.Concat([]reflect.Type{reflect.TypeFor[bool](), reflect.TypeFor[float32](), reflect.TypeFor[float64]()}, sized, others)},
	} {
		e := mappingFor(t, tc.local).Emitter
		for _, target := range tc.emits {
			fn, imports, ok := e.EmitAppend(target)
			if !ok || !strings.HasPrefix(fn, "func(dst []byte, v "+target.String()+") []byte {") || !slices.Equal(imports, []string{"strconv"}) {
				t.Errorf("xs:%s EmitAppend(%v) = (%q, %q, %v), want a function over %v, [strconv], true", tc.local, target, fn, imports, ok, target)
			}
		}
		for _, target := range tc.not {
			if fn, imports, ok := e.EmitAppend(target); ok || fn != "" || imports != nil {
				t.Errorf("xs:%s EmitAppend(%v) = (%q, %q, %v), want (\"\", nil, false)", tc.local, target, fn, imports, ok)
			}
		}
	}
}

// TestEmitAppendCanonical holds the premise of the EmitAppend docs, that
// strconv's base-10 form of a bool and of an integer is the form Canonical
// renders: for each bool, and for each sized Go integer's least and greatest
// values, each of those ±1 within the range, and every integer from -1000 to
// 1000, Parse accepts strconv's form and Canonical renders it unchanged.
func TestEmitAppendCanonical(t *testing.T) {
	var forms []string
	for bits := 8; bits <= 64; bits *= 2 {
		least, greatest := int64(-1)<<(bits-1), int64(1)<<(bits-1)-1
		unsigned := uint64(1)<<(bits-1)<<1 - 1
		forms = append(forms, fmt.Sprint(least), fmt.Sprint(least+1), fmt.Sprint(greatest-1), fmt.Sprint(greatest), fmt.Sprint(unsigned-1), fmt.Sprint(unsigned))
	}
	for i := -1000; i <= 1000; i++ {
		forms = append(forms, fmt.Sprint(i))
	}
	decimal := mappingFor(t, "decimal")
	for _, form := range forms {
		v, err := decimal.Parse(form, nil)
		if err != nil {
			t.Fatalf("xs:decimal Parse(%q): %v", form, err)
		}
		if got, err := decimal.Canonical(v); got != form || err != nil {
			t.Errorf("xs:decimal Canonical(Parse(%q)) = (%q, %v), want (%[1]q, nil)", form, got, err)
		}
	}
	boolean := mappingFor(t, "boolean")
	for _, form := range []string{"true", "false"} {
		v, err := boolean.Parse(form, nil)
		if err != nil {
			t.Fatalf("xs:boolean Parse(%q): %v", form, err)
		}
		if got, err := boolean.Canonical(v); got != form || err != nil {
			t.Errorf("xs:boolean Canonical(Parse(%q)) = (%q, %v), want (%[1]q, nil)", form, got, err)
		}
	}
	t.Logf("%d integer forms and 2 bool forms: each Canonical's own", len(forms))
}

func TestBooleanEqIdenticalNotOrdered(t *testing.T) {
	m := mappingFor(t, "boolean")
	tru, _ := m.Parse("1", nil)
	tru2, _ := m.Parse("true", nil)
	fls, _ := m.Parse("0", nil)

	eq, ok := tru.(value.Eq)
	if !ok {
		t.Fatal("boolean value does not implement value.Eq")
	}
	if !eq.Eq(tru2) {
		t.Error("Eq(true, true) = false, want true")
	}
	if eq.Eq(fls) {
		t.Error("Eq(true, false) = true, want false")
	}
	if eq.Eq("true") {
		t.Error("Eq(boolean, string) = true, want false")
	}

	id, ok := tru.(value.Identical)
	if !ok {
		t.Fatal("boolean value does not implement value.Identical")
	}
	if !id.Identical(tru2) || id.Identical(fls) {
		t.Error("Identical must coincide with Eq for boolean")
	}

	// ordered=false (§3.3.2.3): boolean must NOT be value.Ordered.
	if _, ok := tru.(value.Ordered); ok {
		t.Error("boolean value implements value.Ordered; it must not")
	}
}

func TestBooleanCanonicalForeign(t *testing.T) {
	m := mappingFor(t, "boolean")
	_, err := m.Canonical(42)
	if err == nil {
		t.Fatal("Canonical(foreign): want error, got nil")
	}
	if rule, ok := xsderr.RuleOf(err); !ok || rule != "cvc-datatype-valid" {
		t.Errorf("Canonical(foreign): rule = %q (ok=%v), want cvc-datatype-valid", rule, ok)
	}
}

func TestStringIdentityAndLength(t *testing.T) {
	m := mappingFor(t, "string")
	// f-stringLexmap / f-stringCanmap are the identity (§3.3.1.2): every Char*
	// lexical is accepted verbatim, including whitespace (whiteSpace=preserve).
	for _, s := range []string{"", "hello", " padded ", "a\tb\nc", "café", "𝔘nicode"} {
		v, err := m.Parse(s, nil)
		if err != nil {
			t.Errorf("Parse(%q): unexpected error %v", s, err)
			continue
		}
		got, err := m.Canonical(v)
		if err != nil {
			t.Errorf("Canonical(%q): unexpected error %v", s, err)
			continue
		}
		if got != s {
			t.Errorf("Canonical(Parse(%q)) = %q, want identity", s, got)
		}
	}

	// Len is character (codepoint) count, not bytes (§4.3.1–3).
	cases := map[string]int{
		"":        0,
		"hello":   5,
		"café":    4, // é is one codepoint but two UTF-8 bytes
		"𝔘nicode": 7, // 𝔘 is one codepoint but four UTF-8 bytes
	}
	for s, want := range cases {
		v, _ := m.Parse(s, nil)
		l, ok := v.(value.Lengthed)
		if !ok {
			t.Fatalf("string value %q does not implement value.Lengthed", s)
		}
		if got := l.Len(); got != want {
			t.Errorf("Len(%q) = %d, want %d", s, got, want)
		}
	}
}

// TestStringAnyURIChar pins the lexical space of xs:string and xs:anyURI to
// XML 1.0 [2] Char* (§3.3.1.2, §3.3.17.2): Parse rejects a lexical that is not
// UTF-8 or holds a non-Char with cvc-datatype-valid clause 2.1, naming the
// offending byte offset, and admits the guards, each a Char* lexical a
// narrower reading of Char would reject.
func TestStringAnyURIChar(t *testing.T) {
	for _, typ := range []string{"string", "anyURI"} {
		m := mappingFor(t, typ)
		for _, tc := range []struct {
			name, lexical string
			offset        int // -1: admitted
		}{
			{"U+0000", "a\x00b", 1},
			{"invalid UTF-8", "a\xffb", 1},
			{"U+FFFE", "ab￾", 2},
			{"empty", "", -1},
			{"TAB LF CR", "a\t\n\rb", -1},
			{"supplementary plane", "x\U0001D11Ey", -1},
			{"literal U+FFFD", "a�b", -1},
		} {
			v, err := m.Parse(tc.lexical, nil)
			if tc.offset < 0 {
				if err != nil {
					t.Errorf("xs:%s %s: Parse(%q): unexpected error %v", typ, tc.name, tc.lexical, err)
					continue
				}
				if got, cerr := m.Canonical(v); cerr != nil || got != tc.lexical {
					t.Errorf("xs:%s %s: Canonical(Parse(%q)) = %q, %v, want identity", typ, tc.name, tc.lexical, got, cerr)
				}
				continue
			}
			var xe *xsderr.Error
			if !errors.As(err, &xe) {
				t.Errorf("xs:%s %s: Parse(%q) = %#v, %v, want an *xsderr.Error", typ, tc.name, tc.lexical, v, err)
				continue
			}
			if xe.Rule != "cvc-datatype-valid" {
				t.Errorf("xs:%s %s: rule = %q, want cvc-datatype-valid", typ, tc.name, xe.Rule)
			}
			want := fmt.Sprintf("%q holds a byte at offset %d that starts no XML 1.0 Char, so it is not in the lexical space of xs:%s, which cvc-datatype-valid clause 2.1 requires it to be in", tc.lexical, tc.offset, typ)
			if xe.Msg != want {
				t.Errorf("xs:%s %s: message = %q, want %q", typ, tc.name, xe.Msg, want)
			}
		}
	}
}

func TestStringEqNotOrdered(t *testing.T) {
	m := mappingFor(t, "string")
	a, _ := m.Parse("abc", nil)
	a2, _ := m.Parse("abc", nil)
	b, _ := m.Parse("abd", nil)

	eq := a.(value.Eq)
	if !eq.Eq(a2) {
		t.Error(`Eq("abc", "abc") = false, want true`)
	}
	if eq.Eq(b) {
		t.Error(`Eq("abc", "abd") = true, want false`)
	}
	if eq.Eq(42) {
		t.Error("Eq(string, int) = true, want false")
	}
	// ordered=false (§3.3.1.3): string must NOT be value.Ordered.
	if _, ok := a.(value.Ordered); ok {
		t.Error("string value implements value.Ordered; it must not")
	}
}
