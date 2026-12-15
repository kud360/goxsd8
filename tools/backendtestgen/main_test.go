package main

import (
	"fmt"
	"math/big"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kud360/goxsd8/tools/hfnextract/builtins"
	"github.com/kud360/goxsd8/value"
)

const (
	testDatatypes = "../../docs/specs/md/xmlschema11-2.md"
	testPrecision = "../../docs/specs/md/xsd-precisionDecimal.md"
	testCommitted = "../../value/backendtest/gen_vectors.go"
)

func generate(t *testing.T) []byte {
	t.Helper()
	src, err := build(testDatatypes, testPrecision)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	return src
}

func readSpec(t *testing.T) string {
	t.Helper()
	content, err := os.ReadFile(testDatatypes)
	if err != nil {
		t.Fatalf("reading spec: %v", err)
	}
	return string(content)
}

// TestBooleanVectors pins the spec-derived boolean corpus: the valid
// round-trips and the near-miss invalids the generator must produce
// (§3.3.2.2, f-booleanLexmap/f-booleanCanmap, nt-booleanRep). It fails loudly
// if a spec edit or a parser change drifts the vectors.
func TestBooleanVectors(t *testing.T) {
	b, err := parseBoolean(readSpec(t))
	if err != nil {
		t.Fatalf("parseBoolean: %v", err)
	}

	wantValid := []roundtrip{
		{"true", "true", nil}, {"false", "false", nil}, {"1", "true", nil}, {"0", "false", nil},
	}
	if len(b.Valid) != len(wantValid) {
		t.Fatalf("valid: got %v, want %v", b.Valid, wantValid)
	}
	for i, w := range wantValid {
		if !sameRoundtrip(b.Valid[i], w) {
			t.Errorf("valid[%d]: got %v, want %v", i, b.Valid[i], w)
		}
	}

	wantInvalid := []string{"True", "TRUE", "False", "FALSE", "", "2"}
	if len(b.Invalid) != len(wantInvalid) {
		t.Fatalf("invalid: got %q, want %q", b.Invalid, wantInvalid)
	}
	for i, w := range wantInvalid {
		if b.Invalid[i] != w {
			t.Errorf("invalid[%d]: got %q, want %q", i, b.Invalid[i], w)
		}
	}
}

// TestDecimalVectors pins the spec-derived decimal corpus: the worked example
// lexicals of the production (decimal-lexical-representation) with the canonical
// forms f-decimalCanmap assigns (§3.3.3.2), and the regex-verified invalid
// near-misses. It fails loudly if a spec edit or a parser change drifts them.
func TestDecimalVectors(t *testing.T) {
	d, err := parseDecimal(readSpec(t))
	if err != nil {
		t.Fatalf("parseDecimal: %v", err)
	}

	wantValid := []roundtrip{
		{"-1.23", "-1.23", nil},
		{"12678967.543233", "12678967.543233", nil},
		{"+100000.00", "100000", nil}, // '+' dropped, trailing fractional zeros dropped
		{"210", "210", nil},
	}
	if len(d.Valid) != len(wantValid) {
		t.Fatalf("valid: got %v, want %v", d.Valid, wantValid)
	}
	for i, w := range wantValid {
		if !sameRoundtrip(d.Valid[i], w) {
			t.Errorf("valid[%d]: got %v, want %v", i, d.Valid[i], w)
		}
	}

	wantInvalid := []string{"-1.23E2", "+", ".", ""} // exponent, bare sign, bare point, empty
	if len(d.Invalid) != len(wantInvalid) {
		t.Fatalf("invalid: got %q, want %q", d.Invalid, wantInvalid)
	}
	for i, w := range wantInvalid {
		if d.Invalid[i] != w {
			t.Errorf("invalid[%d]: got %q, want %q", i, d.Invalid[i], w)
		}
	}
}

// TestStringVectors pins the string corpus: representative round-trips under the
// identity mapping (§3.3.1.2), each with its Length in characters (rf-length:
// "café" is 4, not its 5 UTF-8 bytes), and no invalid lexicals, which
// parseString's doc says why it does not derive.
func TestStringVectors(t *testing.T) {
	s, err := parseString(readSpec(t))
	if err != nil {
		t.Fatalf("parseString: %v", err)
	}
	wantValid := []roundtrip{
		{"", "", new(0)}, {"abc", "abc", new(3)}, {"café", "café", new(4)}, {"𝔘nicode", "𝔘nicode", new(7)},
	}
	if len(s.Valid) != len(wantValid) {
		t.Fatalf("valid: got %v, want %v", s.Valid, wantValid)
	}
	for i, w := range wantValid {
		if !sameRoundtrip(s.Valid[i], w) {
			t.Errorf("valid[%d]: got %v, want %v", i, s.Valid[i], w)
		}
	}
	if len(s.Invalid) != 0 {
		t.Errorf("invalid: got %q, want none (parseString derives no non-Char lexical)", s.Invalid)
	}
}

// TestAnyURIVectors pins the anyURI corpus: representative round-trips under the
// identity mapping (§3.3.17.2), each with its Length in characters (rf-length,
// "as for string": "http://example.org/über#𝔘" is 25, not its 29 UTF-8 bytes),
// and no invalid lexicals, which parseAnyURI's doc says why it does not derive.
func TestAnyURIVectors(t *testing.T) {
	u, err := parseAnyURI(readSpec(t))
	if err != nil {
		t.Fatalf("parseAnyURI: %v", err)
	}
	wantValid := []roundtrip{
		{"", "", new(0)}, {"abc", "abc", new(3)}, {"café", "café", new(4)}, {"𝔘nicode", "𝔘nicode", new(7)},
		{"http://example.org/über#𝔘", "http://example.org/über#𝔘", new(25)},
	}
	if len(u.Valid) != len(wantValid) {
		t.Fatalf("valid: got %v, want %v", u.Valid, wantValid)
	}
	for i, w := range wantValid {
		if !sameRoundtrip(u.Valid[i], w) {
			t.Errorf("valid[%d]: got %v, want %v", i, u.Valid[i], w)
		}
	}
	if len(u.Invalid) != 0 {
		t.Errorf("invalid: got %q, want none (parseAnyURI derives no non-Char lexical)", u.Invalid)
	}
}

// TestParseAnyURIAnchor pins that parseAnyURI fails loud unless the §3.3.17.2
// identity-mapping sentence occurs exactly once in its section: removed, and
// doubled.
func TestParseAnyURIAnchor(t *testing.T) {
	const sentence = "The [·lexical mapping·](#dt-lexical-mapping) for [anyURI](#anyURI) is the identity mapping."
	spec := readSpec(t)
	for _, tc := range []struct{ name, spec string }{
		{"removed", strings.ReplaceAll(spec, sentence, "")},
		{"doubled", strings.ReplaceAll(spec, sentence, sentence+" "+sentence)},
	} {
		if _, err := parseAnyURI(tc.spec); err == nil || !strings.Contains(err.Error(), "anyURI identity mapping anchor") {
			t.Errorf("parseAnyURI with the anchor %s: err = %v, want the anchor error", tc.name, err)
		}
	}
}

// floatingWant is the spec canonical corpus float and double must both produce
// (§3.3.4.2/§3.3.5.2): identical because the sample values are exactly
// representable at both precisions, so the shortest round-trip is the same.
var floatingWant = struct {
	valid   []roundtrip
	invalid []string
}{
	valid: []roundtrip{
		{"INF", "INF", nil}, {"-INF", "-INF", nil}, {"NaN", "NaN", nil}, {"+INF", "INF", nil},
		{"0", "0.0E0", nil}, {"-0", "-0.0E0", nil}, {"1", "1.0E0", nil}, {"-1", "-1.0E0", nil},
		{"1.5E1", "1.5E1", nil}, {"100", "1.0E2", nil}, {".5", "5.0E-1", nil},
		{"-0.001", "-1.0E-3", nil}, {"3.14", "3.14E0", nil},
	},
	invalid: []string{"+NaN", "-NaN", "Infinity", "INF ", "1.5e", "++1", "1.0.0", ""},
}

// TestFloatVectors and TestDoubleVectors pin the spec-derived float/double corpora:
// the special literals (nt-numSpecReps) and representative numerals with the
// canonical forms scientificCanonicalMap assigns (§3.3.4.2/§3.3.5.2), plus the
// regex-verified near-miss invalids (notably the +NaN/-NaN the stricter special
// grammar excludes). They fail loudly if a spec edit or a parser change drifts.
func TestFloatVectors(t *testing.T)  { checkFloatingVectors(t, "float", 32) }
func TestDoubleVectors(t *testing.T) { checkFloatingVectors(t, "double", 64) }

func checkFloatingVectors(t *testing.T, local string, bitSize int) {
	t.Helper()
	tv, err := parseFloating(readSpec(t), local, bitSize)
	if err != nil {
		t.Fatalf("parseFloating(%s): %v", local, err)
	}
	if len(tv.Valid) != len(floatingWant.valid) {
		t.Fatalf("%s valid: got %v, want %v", local, tv.Valid, floatingWant.valid)
	}
	for i, w := range floatingWant.valid {
		if !sameRoundtrip(tv.Valid[i], w) {
			t.Errorf("%s valid[%d]: got %v, want %v", local, i, tv.Valid[i], w)
		}
	}
	if len(tv.Invalid) != len(floatingWant.invalid) {
		t.Fatalf("%s invalid: got %q, want %q", local, tv.Invalid, floatingWant.invalid)
	}
	for i, w := range floatingWant.invalid {
		if tv.Invalid[i] != w {
			t.Errorf("%s invalid[%d]: got %q, want %q", local, i, tv.Invalid[i], w)
		}
	}
}

// TestHexBinaryVectors pins the spec-derived hexBinary corpus (§3.3.15.2,
// nt-hexBinary, f-hexBinaryCanonical): the representative round-trips — empty,
// lowercase and uppercase input, a multi-octet value — canonicalising to
// uppercase A–F, each with its Length in octets (rf-length: "0FB7" is 2, not its
// 4 digits), and the regex-verified invalid near-misses (odd length, a
// non-hex digit).
func TestHexBinaryVectors(t *testing.T) {
	h, err := parseHexBinary(readSpec(t))
	if err != nil {
		t.Fatalf("parseHexBinary: %v", err)
	}
	wantValid := []roundtrip{
		{"", "", new(0)}, {"0FB7", "0FB7", new(2)}, {"0fb7", "0FB7", new(2)}, {"deadBEEF", "DEADBEEF", new(4)}, {"ff", "FF", new(1)},
	}
	if len(h.Valid) != len(wantValid) {
		t.Fatalf("valid: got %v, want %v", h.Valid, wantValid)
	}
	for i, w := range wantValid {
		if !sameRoundtrip(h.Valid[i], w) {
			t.Errorf("valid[%d]: got %v, want %v", i, h.Valid[i], w)
		}
	}
	wantInvalid := []string{"F", "0FB", "0G", "gg"} // odd length, odd length, non-hex, non-hex
	if len(h.Invalid) != len(wantInvalid) {
		t.Fatalf("invalid: got %q, want %q", h.Invalid, wantInvalid)
	}
	for i, w := range wantInvalid {
		if h.Invalid[i] != w {
			t.Errorf("invalid[%d]: got %q, want %q", i, h.Invalid[i], w)
		}
	}
}

// TestBase64BinaryVectors pins the spec-derived base64Binary corpus (§3.3.16.2,
// nt-Base64Binary): representative round-trips exercising the empty sequence, an
// unpadded quad and both padding widths, each with its Length in octets
// (rf-length: "AQID" is 3, not its 4 characters), and the regex-verified invalids — a
// non-multiple-of-four count and a bad restricted final character under single
// ("AQJ=") and double ("AB==") padding.
func TestBase64BinaryVectors(t *testing.T) {
	b, err := parseBase64Binary(readSpec(t))
	if err != nil {
		t.Fatalf("parseBase64Binary: %v", err)
	}
	wantValid := []roundtrip{
		{"", "", new(0)}, {"AQID", "AQID", new(3)}, {"AQI=", "AQI=", new(2)}, {"AQ==", "AQ==", new(1)}, {"TWFu", "TWFu", new(3)},
	}
	if len(b.Valid) != len(wantValid) {
		t.Fatalf("valid: got %v, want %v", b.Valid, wantValid)
	}
	for i, w := range wantValid {
		if !sameRoundtrip(b.Valid[i], w) {
			t.Errorf("valid[%d]: got %v, want %v", i, b.Valid[i], w)
		}
	}
	wantInvalid := []string{"AQI", "AQJ=", "AB==", "A==="}
	if len(b.Invalid) != len(wantInvalid) {
		t.Fatalf("invalid: got %q, want %q", b.Invalid, wantInvalid)
	}
	for i, w := range wantInvalid {
		if b.Invalid[i] != w {
			t.Errorf("invalid[%d]: got %q, want %q", i, b.Invalid[i], w)
		}
	}
}

// TestDurationVectors pins the spec-derived duration corpus (§3.3.6.2,
// nt-durationRep; f-durationMap/f-durationCanMap, §E.2): the representative
// round-trips — a year, year+month, month, the zero duration ("PT0S"), a day, a
// minute, an hour value that normalizes into days ("PT36H" → "P1DT12H"), a
// seconds value that normalizes into minutes ("PT60S" → "PT1M"), an all-fields
// value, a fractional-seconds value and a negative — and the regex-verified
// invalids (a missing 'P', bare "P"/"PT", an out-of-place 'S', a sign inside a
// field).
func TestDurationVectors(t *testing.T) {
	d, err := parseDuration(readSpec(t))
	if err != nil {
		t.Fatalf("parseDuration: %v", err)
	}
	wantValid := []roundtrip{
		{"P1Y", "P1Y", nil}, {"P1Y2M", "P1Y2M", nil}, {"P1M", "P1M", nil}, {"P0M", "PT0S", nil},
		{"P1D", "P1D", nil}, {"PT1M", "PT1M", nil}, {"PT36H", "P1DT12H", nil}, {"PT60S", "PT1M", nil},
		{"P1DT2H3M4S", "P1DT2H3M4S", nil}, {"PT1.5S", "PT1.5S", nil},
		{"-P1Y2M3DT4H5M6S", "-P1Y2M3DT4H5M6S", nil},
	}
	if len(d.Valid) != len(wantValid) {
		t.Fatalf("valid: got %v, want %v", d.Valid, wantValid)
	}
	for i, w := range wantValid {
		if !sameRoundtrip(d.Valid[i], w) {
			t.Errorf("valid[%d]: got %v, want %v", i, d.Valid[i], w)
		}
	}
	wantInvalid := []string{"P", "PT", "P1S", "1Y", "PT1D", "PY"}
	if len(d.Invalid) != len(wantInvalid) {
		t.Fatalf("invalid: got %q, want %q", d.Invalid, wantInvalid)
	}
	for i, w := range wantInvalid {
		if d.Invalid[i] != w {
			t.Errorf("invalid[%d]: got %q, want %q", i, d.Invalid[i], w)
		}
	}
}

// TestDateTimeVectors pins the spec-derived dateTime corpus (§3.3.7.2,
// nt-dateTimeRep; vp-dateTimeLexRep/vp-dateTimeCanRep, §E.3.5/§E.3.6): the
// representative round-trips — a plain instant, a fractional-second, the three
// timezone spellings, a leap-day, an endOfDayFrag that carries into the next day
// ("…T24:00:00" → next-day "…T00:00:00"), a negative year and a four-digit-padded
// year — and the oracle-verified invalids, including the day-of-month violations
// (2023-02-30, non-leap 2023-02-29) the grammar regex alone would accept.
func TestDateTimeVectors(t *testing.T) {
	d, err := parseDateTime(readSpec(t))
	if err != nil {
		t.Fatalf("parseDateTime: %v", err)
	}
	wantValid := []roundtrip{
		{"2001-10-26T21:32:52", "2001-10-26T21:32:52", nil},
		{"2001-10-26T21:32:52.125", "2001-10-26T21:32:52.125", nil},
		{"2001-10-26T21:32:52+02:00", "2001-10-26T21:32:52+02:00", nil},
		{"2001-10-26T19:32:52Z", "2001-10-26T19:32:52Z", nil},
		{"2001-10-26T21:32:52-05:00", "2001-10-26T21:32:52-05:00", nil},
		{"2024-02-29T00:00:00", "2024-02-29T00:00:00", nil},
		{"2023-01-01T24:00:00", "2023-01-02T00:00:00", nil},
		{"-0045-03-15T00:00:00Z", "-0045-03-15T00:00:00Z", nil},
		{"0001-01-01T00:00:00", "0001-01-01T00:00:00", nil},
	}
	if len(d.Valid) != len(wantValid) {
		t.Fatalf("valid: got %v, want %v", d.Valid, wantValid)
	}
	for i, w := range wantValid {
		if !sameRoundtrip(d.Valid[i], w) {
			t.Errorf("valid[%d]: got %v, want %v", i, d.Valid[i], w)
		}
	}
	wantInvalid := []string{
		"2023-13-01T00:00:00", "2023-02-30T00:00:00", "2023-02-29T00:00:00",
		"2023-01-01T25:00:00", "2023-01-01T00:60:00", "2023-01-0100:00:00",
		"2023-01-01T00:00:00+15:00", "2023-1-01T00:00:00",
	}
	if len(d.Invalid) != len(wantInvalid) {
		t.Fatalf("invalid: got %q, want %q", d.Invalid, wantInvalid)
	}
	for i, w := range wantInvalid {
		if d.Invalid[i] != w {
			t.Errorf("invalid[%d]: got %q, want %q", i, d.Invalid[i], w)
		}
	}
}

// sameRoundtrip reports whether a and b hold the same lexical, canonical and
// Length, comparing Length by the length it points to, both nil included. Each
// type's pin test compares its Valid rows through it, so each pins Length too,
// nil for a type whose rows pin none.
func sameRoundtrip(a, b roundtrip) bool {
	if a.Lexical != b.Lexical || a.Canonical != b.Canonical || (a.Length == nil) != (b.Length == nil) {
		return false
	}
	return a.Length == nil || *a.Length == *b.Length
}

// String renders rt with its Length's value, not its address, for the
// failure messages above.
func (rt roundtrip) String() string {
	if rt.Length == nil {
		return fmt.Sprintf("{%q %q nil}", rt.Lexical, rt.Canonical)
	}
	return fmt.Sprintf("{%q %q %d}", rt.Lexical, rt.Canonical, *rt.Length)
}

// checkVectors is the shared body of the per-type vector pin tests: it asserts
// the parser produced exactly wantValid/wantInvalid in order.
func checkVectors(t *testing.T, local string, got typeVectors, wantValid []roundtrip, wantInvalid []string) {
	t.Helper()
	if len(got.Valid) != len(wantValid) {
		t.Fatalf("%s valid: got %v, want %v", local, got.Valid, wantValid)
	}
	for i, w := range wantValid {
		if !sameRoundtrip(got.Valid[i], w) {
			t.Errorf("%s valid[%d]: got %v, want %v", local, i, got.Valid[i], w)
		}
	}
	if len(got.Invalid) != len(wantInvalid) {
		t.Fatalf("%s invalid: got %q, want %q", local, got.Invalid, wantInvalid)
	}
	for i, w := range wantInvalid {
		if got.Invalid[i] != w {
			t.Errorf("%s invalid[%d]: got %q, want %q", local, i, got.Invalid[i], w)
		}
	}
}

// TestTimeVectors pins the spec-derived time corpus (§3.3.8.2, nt-timeRep;
// vp-timeLexRep/vp-timeCanRep): the timezone spellings, fractional seconds and
// the endOfDayFrag "24:00:00" that maps to midnight (no day carry).
func TestTimeVectors(t *testing.T) {
	tv, err := parseTime(readSpec(t))
	if err != nil {
		t.Fatalf("parseTime: %v", err)
	}
	checkVectors(t, "time", tv,
		[]roundtrip{
			{"13:20:00", "13:20:00", nil}, {"13:20:00.125", "13:20:00.125", nil},
			{"13:20:00Z", "13:20:00Z", nil}, {"13:20:00+02:00", "13:20:00+02:00", nil},
			{"13:20:00-05:00", "13:20:00-05:00", nil}, {"24:00:00", "00:00:00", nil},
		},
		[]string{"13:20", "25:00:00", "13:60:00", "1:20:00", "13:20:00+15:00", ""})
}

// TestDateVectors pins the date corpus (§3.3.9.2, nt-dateRep) including the
// oracle-verified year-dependent day violation (non-leap 2023-02-29).
func TestDateVectors(t *testing.T) {
	tv, err := parseDate(readSpec(t))
	if err != nil {
		t.Fatalf("parseDate: %v", err)
	}
	checkVectors(t, "date", tv,
		[]roundtrip{
			{"2002-10-10", "2002-10-10", nil}, {"2002-10-10Z", "2002-10-10Z", nil},
			{"2002-10-10+02:00", "2002-10-10+02:00", nil}, {"2002-10-10-05:00", "2002-10-10-05:00", nil},
			{"2024-02-29", "2024-02-29", nil}, {"-0045-03-15", "-0045-03-15", nil}, {"0001-01-01", "0001-01-01", nil},
		},
		[]string{"2002-13-01", "2002-10-32", "2023-02-29", "2023-02-30", "2002-10-10T00:00:00", "2002-1-01"})
}

// TestGYearMonthVectors pins the gYearMonth corpus (§3.3.10.2, nt-gYearMonthRep).
func TestGYearMonthVectors(t *testing.T) {
	tv, err := parseGYearMonth(readSpec(t))
	if err != nil {
		t.Fatalf("parseGYearMonth: %v", err)
	}
	checkVectors(t, "gYearMonth", tv,
		[]roundtrip{
			{"2002-10", "2002-10", nil}, {"2002-10Z", "2002-10Z", nil}, {"2002-10+02:00", "2002-10+02:00", nil},
			{"2002-10-05:00", "2002-10-05:00", nil}, {"-0045-03", "-0045-03", nil}, {"0001-01", "0001-01", nil},
		},
		[]string{"2002", "2002-13", "2002-10-10", "2002-1", ""})
}

// TestGYearVectors pins the gYear corpus (§3.3.11.2, nt-gYearRep): gYear permits
// a timezone (§3.3.11.1).
func TestGYearVectors(t *testing.T) {
	tv, err := parseGYear(readSpec(t))
	if err != nil {
		t.Fatalf("parseGYear: %v", err)
	}
	checkVectors(t, "gYear", tv,
		[]roundtrip{
			{"2002", "2002", nil}, {"2002Z", "2002Z", nil}, {"2002+02:00", "2002+02:00", nil},
			{"2002-05:00", "2002-05:00", nil}, {"-0045", "-0045", nil}, {"12345", "12345", nil},
		},
		[]string{"999", "2002-10", "02002", ""})
}

// TestGMonthDayVectors pins the gMonthDay corpus (§3.3.12.2, nt-gMonthDayRep):
// the unconditional leap-day --02-29 and the oracle-verified year-free day
// violations (--02-30, --04-31).
func TestGMonthDayVectors(t *testing.T) {
	tv, err := parseGMonthDay(readSpec(t))
	if err != nil {
		t.Fatalf("parseGMonthDay: %v", err)
	}
	checkVectors(t, "gMonthDay", tv,
		[]roundtrip{
			{"--10-10", "--10-10", nil}, {"--02-29", "--02-29", nil}, {"--12-31", "--12-31", nil},
			{"--01-01Z", "--01-01Z", nil}, {"--12-12+13:00", "--12-12+13:00", nil}, {"--12-12-05:00", "--12-12-05:00", nil},
		},
		[]string{"--13-01", "--02-30", "--04-31", "--10-10-", "10-10", "--1-01"})
}

// TestGDayVectors pins the gDay corpus (§3.3.13.2, nt-gDayRep): day 31 valid, no
// day-of-month representation constraint.
func TestGDayVectors(t *testing.T) {
	tv, err := parseGDay(readSpec(t))
	if err != nil {
		t.Fatalf("parseGDay: %v", err)
	}
	checkVectors(t, "gDay", tv,
		[]roundtrip{
			{"---15", "---15", nil}, {"---31", "---31", nil}, {"---15Z", "---15Z", nil},
			{"---15-13:00", "---15-13:00", nil}, {"---16+13:00", "---16+13:00", nil}, {"---01", "---01", nil},
		},
		[]string{"---00", "---32", "--15", "15", "---1", ""})
}

// TestGMonthVectors pins the gMonth corpus (§3.3.14.2, nt-gMonthRep).
func TestGMonthVectors(t *testing.T) {
	tv, err := parseGMonth(readSpec(t))
	if err != nil {
		t.Fatalf("parseGMonth: %v", err)
	}
	checkVectors(t, "gMonth", tv,
		[]roundtrip{
			{"--10", "--10", nil}, {"--01", "--01", nil}, {"--12", "--12", nil},
			{"--05Z", "--05Z", nil}, {"--11+13:00", "--11+13:00", nil}, {"--10-05:00", "--10-05:00", nil},
		},
		[]string{"--13", "--00", "10", "--10-10", "--1", ""})
}

// readRows returns builtinRows' map over the test spec files, failing t on error.
func readRows(t *testing.T) map[string]builtins.Builtin {
	t.Helper()
	rows, err := builtinRows(testDatatypes, testPrecision)
	if err != nil {
		t.Fatalf("builtinRows: %v", err)
	}
	return rows
}

// facetValue returns the spec value of row's facet name.
func facetValue(t *testing.T, row builtins.Builtin, name string) string {
	t.Helper()
	for _, f := range row.Facets {
		if f.Name == name {
			return f.Value
		}
	}
	t.Fatalf("%s: no %s facet", row.Name, name)
	return ""
}

// TestLongVectors and TestUnsignedIntVectors pin the integer-derived corpora
// (§3.4.13.1/§3.4.13.2, §3.4.16, §3.4.22): the examples inside the type's
// bounds, the bounds, the signed zeros and the zero-padded bounds, with
// f-decimalCanmap's canonical forms, and the pattern-rejected near-misses.
// unsignedInt's valid list lacks §3.4.13.1's -1 and 12678967543233, which lie
// outside its bounds. checkIntegerBars asserts the acceptance bars over the
// emitted rows themselves.
func TestLongVectors(t *testing.T) {
	rows := readRows(t)
	tv, err := parseInteger(readSpec(t), rows["long"])
	if err != nil {
		t.Fatalf("parseInteger(long): %v", err)
	}
	checkIntegerBars(t, rows["long"], tv)
	checkVectors(t, "long", tv,
		[]roundtrip{
			{"-1", "-1", nil}, {"0", "0", nil}, {"12678967543233", "12678967543233", nil}, {"+100000", "100000", nil},
			{"-9223372036854775808", "-9223372036854775808", nil}, {"9223372036854775807", "9223372036854775807", nil},
			{"+0", "0", nil}, {"-0", "0", nil},
			{"-09223372036854775808", "-9223372036854775808", nil}, {"09223372036854775807", "9223372036854775807", nil},
		},
		[]string{"1.0", "1.", "1E0", "+-1", "+", ""})
}

func TestUnsignedIntVectors(t *testing.T) {
	rows := readRows(t)
	tv, err := parseInteger(readSpec(t), rows["unsignedInt"])
	if err != nil {
		t.Fatalf("parseInteger(unsignedInt): %v", err)
	}
	checkIntegerBars(t, rows["unsignedInt"], tv)
	checkVectors(t, "unsignedInt", tv,
		[]roundtrip{
			{"0", "0", nil}, {"+100000", "100000", nil}, {"1267896754", "1267896754", nil}, {"100000", "100000", nil},
			{"4294967295", "4294967295", nil}, {"+0", "0", nil}, {"-0", "0", nil}, {"00", "0", nil}, {"04294967295", "4294967295", nil},
		},
		[]string{"1.0", "1.", "1E0", "+-1", "+", ""})
}

// TestIntegerGuards pins the checks the spec never trips: integerInvalids drops
// a candidate the pattern accepts, integerFacets fails loud on a row lacking its
// pattern facet, and parseInteger on a missing row, a row lacking a bound facet,
// an example its pattern rejects and an example that is no base-10 integer.
func TestIntegerGuards(t *testing.T) {
	if got := integerInvalids(regexp.MustCompile(`^[0-9]+\.?$`), "-1"); slices.Contains(got, "1.") {
		t.Errorf("integerInvalids kept %q, which the pattern accepts: %q", "1.", got)
	}
	spec := readSpec(t)
	long := readRows(t)["long"]
	noBound := builtins.Builtin{Name: "long"}
	for _, f := range long.Facets {
		if f.Name != "maxInclusive" {
			noBound.Facets = append(noBound.Facets, f)
		}
	}
	narrow := builtins.Builtin{Name: "long", Facets: []builtins.Facet{
		{Name: "pattern", Value: "[0-9]+"}, {Name: "minInclusive", Value: "-5"}, {Name: "maxInclusive", Value: "5"},
	}}
	noPattern := builtins.Builtin{Name: "long"}
	for _, f := range long.Facets {
		if f.Name != "pattern" {
			noPattern.Facets = append(noPattern.Facets, f)
		}
	}
	if _, _, _, err := integerFacets(noPattern); err == nil {
		t.Error("integerFacets accepted a row with no pattern facet, want an error")
	}
	cases := []struct {
		name string
		row  builtins.Builtin
	}{
		{"no row", builtins.Builtin{}},
		{"no maxInclusive", noBound},
		{"example outside the pattern", narrow},
	}
	for _, c := range cases {
		if _, err := parseInteger(spec, c.row); err == nil {
			t.Errorf("%s: parseInteger succeeded, want an error", c.name)
		}
	}
	// A spec whose example is no base-10 integer, under a pattern admitting it.
	synthetic := "id=\"decimal-lexical-representation\"\n`(\\+|-)?([0-9]+(\\.[0-9]*)?|\\.[0-9]+)`\nid=\"decimal-facets\"\n" +
		"id=\"integer-lexical-representation\" For example: 1, x. id=\"integer-canonical-repr\"\n" +
		"id=\"long-lexical-representation\" For example: 1. id=\"long-canonical-repr\"\n"
	anything := builtins.Builtin{Name: "long", Facets: []builtins.Facet{
		{Name: "pattern", Value: ".*"}, {Name: "minInclusive", Value: "-5"}, {Name: "maxInclusive", Value: "5"},
	}}
	if _, err := parseInteger(synthetic, anything); err == nil {
		t.Error("example outside base-10: parseInteger succeeded, want an error")
	}
}

// checkIntegerBars asserts over tv's rows that (a) row's minInclusive and
// maxInclusive facet values are valid vectors, (b) no valid vector lies outside
// them, and (c) every invalid vector is one row's pattern rejects, at least one
// being a lexical the decimal production accepts.
func checkIntegerBars(t *testing.T, row builtins.Builtin, tv typeVectors) {
	t.Helper()
	lo, _ := new(big.Int).SetString(facetValue(t, row, "minInclusive"), 10)
	hi, _ := new(big.Int).SetString(facetValue(t, row, "maxInclusive"), 10)
	for _, bound := range []*big.Int{lo, hi} {
		if !slices.ContainsFunc(tv.Valid, func(rt roundtrip) bool { return rt.Lexical == bound.String() }) {
			t.Errorf("%s: bound %s is not a valid vector", row.Name, bound)
		}
	}
	for _, rt := range tv.Valid {
		v, ok := new(big.Int).SetString(rt.Lexical, 10)
		if !ok || v.Cmp(lo) < 0 || v.Cmp(hi) > 0 {
			t.Errorf("%s: valid vector %q lies outside [%s, %s]", row.Name, rt.Lexical, lo, hi)
		}
	}
	pattern := regexp.MustCompile("^(?:" + facetValue(t, row, "pattern") + ")$")
	sec, err := section(readSpec(t), `id="decimal-lexical-representation"`, `id="decimal-facets"`)
	if err != nil {
		t.Fatal(err)
	}
	decimalRE, err := decimalLexicalRegex(sec)
	if err != nil {
		t.Fatal(err)
	}
	for _, lex := range tv.Invalid {
		if pattern.MatchString(lex) {
			t.Errorf("%s: invalid vector %q matches the type's pattern", row.Name, lex)
		}
	}
	if !slices.ContainsFunc(tv.Invalid, decimalRE.MatchString) {
		t.Errorf("%s: no invalid vector %q is a lexical the decimal production accepts", row.Name, tv.Invalid)
	}
}

// TestApplicableFacets pins that each cohort type carries its cos-applicable-facets
// list in spec order (§4.1.5), sourced from the shared builtin spec parser.
func TestApplicableFacets(t *testing.T) {
	rows := readRows(t)
	want := map[string][]string{
		"boolean":      {"whiteSpace", "pattern", "assertions"},
		"string":       {"whiteSpace", "length", "minLength", "maxLength", "pattern", "enumeration", "assertions"},
		"decimal":      {"whiteSpace", "totalDigits", "fractionDigits", "pattern", "enumeration", "maxInclusive", "maxExclusive", "minInclusive", "minExclusive", "assertions"},
		"float":        {"whiteSpace", "pattern", "enumeration", "maxInclusive", "maxExclusive", "minInclusive", "minExclusive", "assertions"},
		"double":       {"whiteSpace", "pattern", "enumeration", "maxInclusive", "maxExclusive", "minInclusive", "minExclusive", "assertions"},
		"hexBinary":    {"whiteSpace", "length", "minLength", "maxLength", "pattern", "enumeration", "assertions"},
		"base64Binary": {"whiteSpace", "length", "minLength", "maxLength", "pattern", "enumeration", "assertions"},
		"duration":     {"whiteSpace", "pattern", "enumeration", "maxInclusive", "maxExclusive", "minInclusive", "minExclusive", "assertions"},
		"dateTime":     {"whiteSpace", "explicitTimezone", "pattern", "enumeration", "maxInclusive", "maxExclusive", "minInclusive", "minExclusive", "assertions"},
		"time":         {"whiteSpace", "explicitTimezone", "pattern", "enumeration", "maxInclusive", "maxExclusive", "minInclusive", "minExclusive", "assertions"},
		"date":         {"whiteSpace", "explicitTimezone", "pattern", "enumeration", "maxInclusive", "maxExclusive", "minInclusive", "minExclusive", "assertions"},
		"gYearMonth":   {"whiteSpace", "explicitTimezone", "pattern", "enumeration", "maxInclusive", "maxExclusive", "minInclusive", "minExclusive", "assertions"},
		"gYear":        {"whiteSpace", "explicitTimezone", "pattern", "enumeration", "maxInclusive", "maxExclusive", "minInclusive", "minExclusive", "assertions"},
		"gMonthDay":    {"whiteSpace", "explicitTimezone", "pattern", "enumeration", "maxInclusive", "maxExclusive", "minInclusive", "minExclusive", "assertions"},
		"gDay":         {"whiteSpace", "explicitTimezone", "pattern", "enumeration", "maxInclusive", "maxExclusive", "minInclusive", "minExclusive", "assertions"},
		"gMonth":       {"whiteSpace", "explicitTimezone", "pattern", "enumeration", "maxInclusive", "maxExclusive", "minInclusive", "minExclusive", "assertions"},
		"long":         {"fractionDigits", "whiteSpace", "pattern", "maxInclusive", "minInclusive", "totalDigits", "enumeration", "maxExclusive", "minExclusive", "assertions"},
		"unsignedInt":  {"fractionDigits", "whiteSpace", "pattern", "maxInclusive", "minInclusive", "totalDigits", "enumeration", "maxExclusive", "minExclusive", "assertions"},
		"anyURI":       {"whiteSpace", "length", "minLength", "maxLength", "pattern", "enumeration", "assertions"},
	}
	for name, w := range want {
		got := facetNames(rows[name])
		if len(got) != len(w) {
			t.Fatalf("%s: got %q, want %q", name, got, w)
		}
		for i := range w {
			if got[i] != w[i] {
				t.Errorf("%s facet[%d]: got %q, want %q", name, i, got[i], w[i])
			}
		}
	}
}

// TestDeterministic pins STYLE D1: two generation runs are byte-identical.
func TestDeterministic(t *testing.T) {
	first := generate(t)
	second := generate(t)
	if string(first) != string(second) {
		t.Fatal("emit is not byte-identical across runs")
	}
}

// TestCommittedUpToDate fails if value/backendtest/gen_vectors.go has drifted
// from what the generator produces — a hand edit or a missed `go generate`.
func TestCommittedUpToDate(t *testing.T) {
	want, err := os.ReadFile(testCommitted)
	if err != nil {
		t.Fatalf("reading committed file: %v", err)
	}
	if string(generate(t)) != string(want) {
		t.Fatalf("%s is stale; run `go generate ./...`", testCommitted)
	}
}

// TestPairs pins each type's order-and-identity pairs to the answers the
// grounding of #4645 reads from the spec: float and double NaN/NaN
// Incomparable yet identical, 0/-0 Equal yet not identical, INF/-INF Greater
// (§3.3.4.1, §3.3.5.1); decimal 1.5/2 Less and 2.0/2.00 Equal and identical
// (§3.3.3); a timezone-less dateTime against a timezone-aware one Incomparable
// where the imputed ±14:00 offsets disagree and Less where they agree, and one
// instant under two offsets Equal yet not identical (vp-dt-timeOnTimeline,
// §3.3.7); long's and unsignedInt's bounds Less and a zero-padded spelling
// Equal and identical.
func TestPairs(t *testing.T) {
	spec := readSpec(t)
	rows := readRows(t)
	parsers := map[string]func() (typeVectors, error){
		"float":       func() (typeVectors, error) { return parseFloating(spec, "float", 32) },
		"double":      func() (typeVectors, error) { return parseFloating(spec, "double", 64) },
		"decimal":     func() (typeVectors, error) { return parseDecimal(spec) },
		"dateTime":    func() (typeVectors, error) { return parseDateTime(spec) },
		"long":        func() (typeVectors, error) { return parseInteger(spec, rows["long"]) },
		"unsignedInt": func() (typeVectors, error) { return parseInteger(spec, rows["unsignedInt"]) },
	}
	floating := []pair{
		{"NaN", "NaN", value.Incomparable, true},
		{"0", "-0", value.Equal, false},
		{"INF", "-INF", value.Greater, false},
	}
	cases := []struct {
		local string
		want  []pair
	}{
		{"float", floating},
		{"double", floating},
		{"decimal", []pair{{"1.5", "2", value.Less, false}, {"2.0", "2.00", value.Equal, true}}},
		{"dateTime", []pair{
			{"2000-01-01T12:00:00", "2000-01-01T12:00:00Z", value.Incomparable, false},
			{"2000-01-01T00:00:00", "2000-01-03T00:00:00Z", value.Less, false},
			{"2000-01-01T12:00:00Z", "2000-01-01T14:00:00+02:00", value.Equal, false},
		}},
		{"long", []pair{
			{"-9223372036854775808", "9223372036854775807", value.Less, false},
			{"9223372036854775807", "09223372036854775807", value.Equal, true},
		}},
		{"unsignedInt", []pair{
			{"0", "4294967295", value.Less, false},
			{"4294967295", "04294967295", value.Equal, true},
		}},
	}
	for _, c := range cases {
		tv, err := parsers[c.local]()
		if err != nil {
			t.Fatalf("%s: %v", c.local, err)
		}
		if !slices.Equal(tv.Pairs, c.want) {
			t.Errorf("%s pairs: got %v, want %v", c.local, tv.Pairs, c.want)
		}
	}
}

// TestPairGuards pins the refusals the spec never trips: newPair on an
// identical pair ordered Less or Greater, dateTimePairs on a pair the imputed
// +14:00 offset places Equal (2000-01-01T12:00:00 against
// 1999-12-31T22:00:00Z, exactly 14 hours apart under the 840-minute limit
// timezoneLimit reads), and checkPairFacets on a type carrying pairs with no
// bound facet.
func TestPairGuards(t *testing.T) {
	for _, o := range []value.Ordering{value.Less, value.Greater} {
		if _, err := newPair("1", "2", o, true); err == nil {
			t.Errorf("newPair(identical, %s) = nil error, want a refusal", orderingIdent(o))
		}
	}
	for _, o := range []value.Ordering{value.Equal, value.Incomparable} {
		if _, err := newPair("1", "2", o, true); err != nil {
			t.Errorf("newPair(identical, %s) = %v, want no error", orderingIdent(o), err)
		}
	}
	spec := readSpec(t)
	limit, err := timezoneLimit(spec)
	if err != nil || limit != 840 {
		t.Fatalf("timezoneLimit = %d, %v; want 840", limit, err)
	}
	re, err := dateTimeLexicalRegex(spec)
	if err != nil {
		t.Fatalf("dateTimeLexicalRegex: %v", err)
	}
	if _, err := dateTimePairs(re, limit, [][2]string{{"2000-01-01T12:00:00", "2000-01-01T22:00:00+10:00"}}); err != nil {
		t.Errorf("dateTimePairs 10h inside the limit = %v, want no error", err)
	}
	if _, err := dateTimePairs(re, limit, [][2]string{{"2000-01-01T12:00:00", "1999-12-31T22:00:00Z"}}); err == nil {
		t.Error("dateTimePairs on a pair exactly 14h apart = nil error, want the boundary refusal")
	}
	unbounded := typeVectors{Local: "string", Pairs: []pair{{A: "a", B: "a", Order: value.Equal, Identical: true}}, ApplicableFacets: []string{"length", "whiteSpace"}}
	if err := checkPairFacets(unbounded); err == nil {
		t.Error("checkPairFacets on pairs with no bound facet = nil error, want a refusal")
	}
	unbounded.ApplicableFacets = append(unbounded.ApplicableFacets, "maxExclusive")
	if err := checkPairFacets(unbounded); err != nil {
		t.Errorf("checkPairFacets with maxExclusive = %v, want no error", err)
	}
}

// TestTimeOnTimeline pins timeOnTimeline against Go's proleptic Gregorian
// calendar: each lexical's position minus 0001-01-01T00:00:00Z's equals the
// seconds package time counts between the same instants, across century and
// leap-year boundaries and under a nonzero offset.
func TestTimeOnTimeline(t *testing.T) {
	origin := time.Date(1, time.January, 1, 0, 0, 0, 0, time.UTC)
	zero, err := dateTimeValueOf("0001-01-01T00:00:00Z")
	if err != nil {
		t.Fatal(err)
	}
	for _, lex := range []string{
		"1899-12-31T23:59:59Z", "1900-03-01T00:00:00Z", "2000-02-29T12:00:00Z",
		"2000-12-31T23:00:00Z", "2001-01-01T01:00:00Z", "2004-03-01T00:00:00Z",
		"2000-01-01T14:00:00+02:00", "2400-03-01T00:00:00-05:30",
	} {
		v, err := dateTimeValueOf(lex)
		if err != nil {
			t.Fatalf("dateTimeValueOf(%q): %v", lex, err)
		}
		at, err := time.Parse(time.RFC3339, lex)
		if err != nil {
			t.Fatalf("time.Parse(%q): %v", lex, err)
		}
		got := new(big.Rat).Sub(timeOnTimeline(v, v.tz), timeOnTimeline(zero, zero.tz))
		want := new(big.Rat).SetInt64(at.Unix() - origin.Unix())
		if got.Cmp(want) != 0 {
			t.Errorf("%s: timeOnTimeline offset %s s, want %s s", lex, got.FloatString(0), want.FloatString(0))
		}
	}
}
