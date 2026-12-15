// Command backendtestgen emits value/backendtest/gen_vectors.go: the
// spec-derived conformance vectors that value/backendtest.Run drives every
// value.Backend through (PRINCIPLES 26/27). It parses the lexical/canonical
// mapping definitions out of the local Datatypes spec — nothing is
// hand-transcribed — and emits gofmt'd, deterministic Go, so running it twice
// is byte-identical (STYLE D1).
//
// M3 cohort: boolean (§3.3.2.2, f-booleanLexmap/f-booleanCanmap, nt-booleanRep),
// decimal (§3.3.3, decimal-lexical-representation, f-decimalLexmap/
// f-decimalCanmap) and string (§3.3.1.2, f-stringLexmap/f-stringCanmap, the
// identity). Each type also carries its applicable constraining facets in spec
// order (cos-applicable-facets, §4.1.5), read from the shared builtin spec
// parser (tools/hfnextract/builtins). Later types append rows to the same table
// as their mapping definitions are wired in; the integer-derived long and
// unsignedInt also read their pattern and bound facet values from that parser
// (parseInteger).
//
// float, double, decimal, dateTime, long and unsignedInt also carry
// order-and-identity pairs: sampled lexical pairs whose order and identity the
// generator's own per-type oracle answers from the spec (pairs.go), never a
// backend.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/kud360/goxsd8/tools/hfnextract/builtins"
)

func main() {
	datatypesPath := flag.String("datatypes", "docs/specs/md/xmlschema11-2.md", "Datatypes spec Markdown")
	precisionPath := flag.String("precision", "docs/specs/md/xsd-precisionDecimal.md", "precisionDecimal Note Markdown (for the shared builtin parser)")
	outPath := flag.String("out", "value/backendtest/gen_vectors.go", "output Go file")
	flag.Parse()

	if err := run(*datatypesPath, *precisionPath, *outPath); err != nil {
		fmt.Fprintf(os.Stderr, "backendtestgen: %v\n", err)
		os.Exit(1)
	}
}

func run(datatypesPath, precisionPath, outPath string) error {
	src, err := build(datatypesPath, precisionPath)
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, src, 0o644)
}

// build reads the spec, derives every cohort type's vectors and applicable
// facets, and returns the gofmt'd source. It is the pure core both run and the
// tests share, so a determinism test needs no filesystem write.
func build(datatypesPath, precisionPath string) ([]byte, error) {
	content, err := os.ReadFile(datatypesPath)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", datatypesPath, err)
	}
	spec := string(content)

	boolean, err := parseBoolean(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: boolean: %w", datatypesPath, err)
	}
	decimal, err := parseDecimal(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: decimal: %w", datatypesPath, err)
	}
	str, err := parseString(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: string: %w", datatypesPath, err)
	}
	flt, err := parseFloating(spec, "float", 32)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: float: %w", datatypesPath, err)
	}
	dbl, err := parseFloating(spec, "double", 64)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: double: %w", datatypesPath, err)
	}
	hexBin, err := parseHexBinary(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: hexBinary: %w", datatypesPath, err)
	}
	b64Bin, err := parseBase64Binary(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: base64Binary: %w", datatypesPath, err)
	}
	dur, err := parseDuration(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: duration: %w", datatypesPath, err)
	}
	dt, err := parseDateTime(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: dateTime: %w", datatypesPath, err)
	}
	tm, err := parseTime(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: time: %w", datatypesPath, err)
	}
	da, err := parseDate(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: date: %w", datatypesPath, err)
	}
	gym, err := parseGYearMonth(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: gYearMonth: %w", datatypesPath, err)
	}
	gy, err := parseGYear(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: gYear: %w", datatypesPath, err)
	}
	gmd, err := parseGMonthDay(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: gMonthDay: %w", datatypesPath, err)
	}
	gd, err := parseGDay(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: gDay: %w", datatypesPath, err)
	}
	gm, err := parseGMonth(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: gMonth: %w", datatypesPath, err)
	}

	rows, err := builtinRows(datatypesPath, precisionPath)
	if err != nil {
		return nil, err
	}
	lng, err := parseInteger(spec, rows["long"])
	if err != nil {
		return nil, fmt.Errorf("parsing %s: long: %w", datatypesPath, err)
	}
	unsignedInt, err := parseInteger(spec, rows["unsignedInt"])
	if err != nil {
		return nil, fmt.Errorf("parsing %s: unsignedInt: %w", datatypesPath, err)
	}

	uri, err := parseAnyURI(spec)
	if err != nil {
		return nil, fmt.Errorf("parsing %s: anyURI: %w", datatypesPath, err)
	}

	types := []typeVectors{boolean, decimal, str, flt, dbl, hexBin, b64Bin, dur, dt, tm, da, gym, gy, gmd, gd, gm, lng, unsignedInt, uri}
	for i := range types {
		row, ok := rows[types[i].Local]
		if !ok {
			return nil, fmt.Errorf("applicable facets: builtin %q not found in the spec parser output", types[i].Local)
		}
		types[i].ApplicableFacets = facetNames(row)
		if err := checkPairFacets(types[i]); err != nil {
			return nil, err
		}
	}
	return emit(types)
}

// builtinRows indexes builtins.Parse's rows by type name: the source
// tools/typespecgen also consumes, never a second hand-rolled parser (STYLE
// D1). Parse needs both spec files; precisionDecimal has no vectors, but its
// signature requires the path.
func builtinRows(datatypesPath, precisionPath string) (map[string]builtins.Builtin, error) {
	types, err := builtins.Parse(datatypesPath, precisionPath)
	if err != nil {
		return nil, fmt.Errorf("builtin rows: %w", err)
	}
	out := make(map[string]builtins.Builtin, len(types))
	for _, b := range types {
		out[b.Name] = b
	}
	return out, nil
}

// facetNames returns the Name of each of b.Facets, in order.
func facetNames(b builtins.Builtin) []string {
	names := make([]string, 0, len(b.Facets))
	for _, f := range b.Facets {
		names = append(names, f.Name)
	}
	return names
}
