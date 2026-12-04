package codegen

import (
	"fmt"
	"go/format"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/kud360/goxsd8/internal/goshape"
	"github.com/kud360/goxsd8/regex"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
)

// fastFileName is the file of fast functions Generate writes beside xsd_gen.go
// in the target's package, as its doc states.
const fastFileName = "xsd_fast_gen.go"

// xmltreePath is the package each Decode function's source reads its document
// through: the Reader codec decodes through, so a document it decides is one
// codec reads alike. No Emitter's function may import it (foreignImport).
const xmltreePath = "github.com/kud360/goxsd8/parser/xmltree"

// xsderrPath is the one module package a fast function's source may import.
const xsderrPath = "github.com/kud360/goxsd8/xsderr"

// collapseSource is the fast file's whiteSpace stage: rf-whiteSpace's collapse
// (Datatypes §4.3.6) over a []byte, which writes no byte of its argument and
// allocates only for an interior run to collapse.
const collapseSource = `
// collapseWhiteSpace is the whiteSpace facet's collapse (rf-whiteSpace,
// Datatypes §4.3.6): each #x9, #xA and #xD is #x20, each run of #x20 is one,
// and none leads or trails. It returns a subslice of lexical when no interior
// run needs collapsing, and otherwise a new slice; it never writes lexical.
func collapseWhiteSpace(lexical []byte) []byte {
	start, end := 0, len(lexical)
	for start < end && isWhiteSpace(lexical[start]) {
		start++
	}
	for end > start && isWhiteSpace(lexical[end-1]) {
		end--
	}
	trimmed := lexical[start:end]
	for i, c := range trimmed {
		if isWhiteSpace(c) && (c != ' ' || isWhiteSpace(trimmed[i+1])) {
			return collapseRuns(trimmed)
		}
	}
	return trimmed
}

// collapseRuns returns trimmed, which neither starts nor ends with white
// space, with each run of #x20, #x9, #xA and #xD replaced by one #x20.
func collapseRuns(trimmed []byte) []byte {
	out := make([]byte, 0, len(trimmed))
	for i, c := range trimmed {
		if !isWhiteSpace(c) {
			out = append(out, c)
			continue
		}
		if !isWhiteSpace(trimmed[i-1]) {
			out = append(out, ' ')
		}
	}
	return out
}

// isWhiteSpace reports whether c is #x20, #x9, #xA or #xD.
func isWhiteSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}
`

// patternSource is the fast file's pattern stage, formatted with the RE2
// source regex.Translate gives for xs:integer's pattern: the one pattern
// integerStages admits.
const patternSource = `
// rulePatternValid is pattern Valid (Datatypes §4.3.4.4).
const rulePatternValid xsderr.Rule = "cvc-pattern-valid"

// integerPattern is xs:integer's pattern facet, translated to RE2 at code
// generation time.
var integerPattern = regexp.MustCompile(%q)
`

// boundSource is the fast file's minInclusive and maxInclusive stages: their
// rules and the comparison of a lexical with a bound's canonical integer.
const boundSource = `
// ruleMinInclusiveValid is minInclusive Valid (Datatypes §4.3.10.4).
const ruleMinInclusiveValid xsderr.Rule = "cvc-minInclusive-valid"

// ruleMaxInclusiveValid is maxInclusive Valid (Datatypes §4.3.7.4).
const ruleMaxInclusiveValid xsderr.Rule = "cvc-maxInclusive-valid"

// compareInteger answers -1, 0 or +1 as the value of lexical, which matches
// integerPattern, is less than, equal to or greater than bound, a canonical
// integer. It reads sign and digits and converts neither, so no magnitude
// overflows: a longer magnitude, leading zeros stripped, is the greater one,
// and zero has no sign.
func compareInteger(lexical []byte, bound string) int {
	negative := lexical[0] == '-'
	if negative || lexical[0] == '+' {
		lexical = lexical[1:]
	}
	for len(lexical) > 1 && lexical[0] == '0' {
		lexical = lexical[1:]
	}
	if len(lexical) == 1 && lexical[0] == '0' {
		negative = false
	}
	boundNegative := bound[0] == '-'
	if boundNegative {
		bound = bound[1:]
	}
	sign := 1
	if negative {
		sign = -1
	}
	if negative != boundNegative {
		return sign
	}
	if len(lexical) != len(bound) {
		return sign * cmp.Compare(len(lexical), len(bound))
	}
	for i := range len(lexical) {
		if lexical[i] != bound[i] {
			return sign * cmp.Compare(lexical[i], bound[i])
		}
	}
	return 0
}
`

// entrySource is the fast file's document stage, which each Decode function
// runs ahead of its decodeN, formatted with the XML Schema Instance namespace
// name. Each test it makes is a gate of the package doc's "# The Emitter
// seam": a document failing one is undecided, never charged.
const entrySource = `
// errUndecided is the error of each Decode function on a document it does
// not decide. It wraps errors.ErrUnsupported alone and is no verdict on the
// document: codec.Decode gives that.
var errUndecided = fmt.Errorf("the generated fast path does not decide this document, codec.Decode does: %%w", errors.ErrUnsupported)

// xsiNamespace is the XML Schema Instance namespace name.
const xsiNamespace = %q

// rootContent returns the character content of data's document element, ok
// true, when data is a well-formed document whose document element has the
// expanded name {space}local (cvc-elt clause 1), carries no attribute but
// xsi:schemaLocation and xsi:noNamespaceSchemaLocation, so neither xsi:nil nor
// xsi:type (cvc-elt clauses 3 and 4, cvc-type clause 3.1.1), and holds no
// element (cvc-type clause 3.1.2); ok is false for any other data.
func rootContent(data []byte, space, local string) (content []byte, ok bool) {
	r := xmltree.NewReader("", bytes.NewReader(data))
	inRoot := false
	for {
		n, err := r.Token()
		if errors.Is(err, io.EOF) {
			return content, true
		}
		if err != nil {
			return nil, false
		}
		switch n := n.(type) {
		case *xmltree.StartElement:
			if inRoot || !admitted(n, space, local) {
				return nil, false
			}
			inRoot = true
		case *xmltree.CharData:
			if inRoot {
				content = append(content, n.Data()...)
			}
		case *xmltree.EndElement:
			inRoot = false
		}
	}
}

// admitted reports whether the start tag e has the expanded name {space}local
// and carries no attribute but xsi:schemaLocation and
// xsi:noNamespaceSchemaLocation.
func admitted(e *xmltree.StartElement, space, local string) bool {
	if e.Name().Space() != space || e.Name().Local() != local {
		return false
	}
	for _, a := range e.Attributes() {
		name := a.Name()
		if name.Space() != xsiNamespace || name.Local() != "schemaLocation" && name.Local() != "noNamespaceSchemaLocation" {
			return false
		}
	}
	return true
}
`

// fastFunc is the fast function fastFunction gives one declaration: the
// pieces renderFast renders decodeN and DecodeN from once it has named the
// Emitter's function.
type fastFunc struct {
	// name is N, the type the walk named for the declaration.
	name string
	// element is the declaration's expanded name, which DecodeN's document
	// element must have.
	element xsd.QName
	// header is decodeN's doc comment, and entryHeader DecodeN's.
	header, entryHeader string
	// literal is the source of the Emitter's function literal, and imports
	// the paths it uses.
	literal string
	imports []string
	// target is the Go type literal returns, which N converts from.
	target reflect.Type
	// stages are the integer stages between the whiteSpace stage and literal,
	// nil for a type with none.
	stages *integerStages
}

// integerStages is the pattern and bound stages integerStagesOf admits.
type integerStages struct {
	// pattern is the RE2 source of xs:integer's pattern.
	pattern string
	// bounds are the minInclusive and maxInclusive facets, in {facets} order.
	bounds []bound
}

// bound is one minInclusive or maxInclusive facet, its {value} folded to a
// canonical integer.
type bound struct {
	// upper is true for a maxInclusive facet and false for a minInclusive one.
	upper     bool
	canonical string
}

// fastFunctions returns the fast function fastFunction gives each top-level
// element declaration of schema, in document order, the backend b supplying
// the governing mappings and base the directory each header renders its Loc
// against. Its error is named's first decline or failure.
func fastFunctions(schema *xsd.Schema, b value.Backend, base string) ([]fastFunc, error) {
	e, declines, err := named(schema)
	if err != nil {
		return nil, err
	}
	if len(declines) > 0 {
		return nil, declines[0]
	}
	var funcs []fastFunc
	for _, decl := range schema.Elements() {
		f, ok, err := e.fastFunction(decl, b, base)
		if err != nil {
			return nil, err
		}
		if ok {
			funcs = append(funcs, f)
		}
	}
	return funcs, nil
}

// renderFast returns the source of the fast file of the package pkg holding
// funcs, or nil when funcs is empty: for each, in order, the exported entry
// DecodeN, unless declared, the names of the package's declarations in
// xsd_gen.go, holds DecodeN, then the unexported decodeN; and each distinct
// function an Emitter writes, once, as its own function parseN, N the type of
// the first decodeN that calls it. Its error is a Go source fault.
func renderFast(pkg string, funcs []fastFunc, declared []string) ([]byte, error) {
	if len(funcs) == 0 {
		return nil, nil
	}
	var decodes, parses, helpers, entries strings.Builder
	var imports []string
	// parsed holds each distinct function an Emitter wrote, in the order
	// decodeN functions first call it.
	var parsed []fastFunc
	for _, f := range funcs {
		i := slices.IndexFunc(parsed, func(p fastFunc) bool { return p.literal == f.literal })
		if i < 0 {
			i = len(parsed)
			parsed = append(parsed, f)
			body, _ := strings.CutPrefix(f.literal, "func")
			fmt.Fprintf(&parses, "\n// parse%s is the function an Emitter writes for %s.\nfunc parse%[1]s%[3]s\n", f.name, f.target, body)
			imports = append(imports, f.imports...)
		}
		if !slices.Contains(declared, "Decode"+f.name) {
			decodes.WriteString(f.entry())
			if entries.Len() == 0 {
				imports = append(imports, "bytes", "errors", "fmt", "io", xmltreePath)
				fmt.Fprintf(&entries, entrySource, xsd.XMLSchemaInstanceNS)
			}
		}
		decodes.WriteString(f.source("parse" + parsed[i].name))
		if f.stages == nil || helpers.Len() > 0 {
			continue
		}
		// Every integer function's stages hold the one pattern, xs:integer's.
		imports = append(imports, "cmp", "regexp", xsderrPath)
		fmt.Fprintf(&helpers, patternSource, f.stages.pattern)
		helpers.WriteString(boundSource)
	}
	var src strings.Builder
	fmt.Fprintf(&src, "%s\n\npackage %s\n\nimport (\n", generatedHeader, pkg)
	// format.Source sorts the block and drops each repeated path
	// (ast.SortImports).
	for _, path := range imports {
		fmt.Fprintf(&src, "\t%q\n", path)
	}
	src.WriteString(")\n")
	src.WriteString(decodes.String())
	src.WriteString(parses.String())
	src.WriteString(entries.String())
	src.WriteString(helpers.String())
	src.WriteString(collapseSource)
	out, err := format.Source([]byte(src.String()))
	if err != nil {
		return nil, fmt.Errorf("formatting %s: %w", fastFileName, err)
	}
	return out, nil
}

// entry renders DecodeN: rootContent's document stage, then decodeN,
// either failing being errUndecided with N's zero value.
func (f fastFunc) entry() string {
	return fmt.Sprintf(`
%sfunc Decode%[2]s(data []byte) (%[2]s, error) {
	var zero %[2]s
	lexical, ok := rootContent(data, %[3]q, %[4]q)
	if !ok {
		return zero, errUndecided
	}
	v, err := decode%[2]s(lexical)
	if err != nil {
		return zero, errUndecided
	}
	return v, nil
}
`, f.entryHeader, f.name, f.element.Space, f.element.Local)
}

// source renders decodeN, calling parse, the function the Emitter wrote:
// the whiteSpace stage, then f's integer stages, if any, then parse.
func (f fastFunc) source(parse string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "\n%sfunc decode%s(lexical []byte) (%[2]s, error) {\n\tnormalized := collapseWhiteSpace(lexical)\n", f.header, f.name)
	if f.stages != nil {
		b.WriteString(`	if !integerPattern.Match(normalized) {
		return 0, xsderr.New(rulePatternValid, xsderr.Loc{}, "%q does not match xs:integer's pattern, but cvc-pattern-valid requires it to", normalized)
	}
`)
		for _, bd := range f.stages.bounds {
			kind, rule, id, relation, order := xsd.FacetMinInclusive, "ruleMinInclusiveValid", "cvc-minInclusive-valid", "greater than or equal to", "< 0"
			if bd.upper {
				kind, rule, id, relation, order = xsd.FacetMaxInclusive, "ruleMaxInclusiveValid", "cvc-maxInclusive-valid", "less than or equal to", "> 0"
			}
			message := fmt.Sprintf("%%q violates the %s facet, whose {value} is %s, but %s requires a value %s it", kind, bd.canonical, id, relation)
			fmt.Fprintf(&b, "\tif compareInteger(normalized, %q) %s {\n\t\treturn 0, xsderr.New(%s, xsderr.Loc{}, %q, normalized)\n\t}\n", bd.canonical, order, rule, message)
		}
	}
	fmt.Fprintf(&b, "\tv, err := %s(normalized)\n\treturn %s(v), err\n}\n", parse, f.name)
	return b.String()
}

// fastFunction returns the fast function of the top-level element declaration
// decl, whose type N the walk named; ok is false where it emits none. It
// emits one where the package doc's "# The Emitter seam" says the fast file
// holds one, the governing mapping taken under b, the Go type test
// fastTarget and the facet test collapseAlone for bool and integerStagesOf
// for an integer. Its header names decl and its Loc, rendered against base,
// and the simple type, and its entryHeader decl and its Loc.
func (e *emitter) fastFunction(decl xsd.ElementDeclaration, b value.Backend, base string) (f fastFunc, ok bool, err error) {
	if decl.Abstract() {
		return fastFunc{}, false, nil
	}
	// A nillable declaration brings in cvc-elt clause 3.2, under which
	// xsi:nil="true" nills an element whose value no lexical gives.
	if decl.Nillable() {
		return fastFunc{}, false, nil
	}
	// A {value constraint} brings in cvc-elt clause 5, a stage the lexical
	// decides (5.1 on an empty one, 5.2.2.2.2 on any other) and the fast file
	// does not emit.
	if _, constrained := decl.ValueConstraint(); constrained {
		return fastFunc{}, false, nil
	}
	// An identity constraint brings in cvc-elt clause 6, a stage the fast file
	// does not emit: a keyref whose referenced key is declared on another
	// element rejects every value (cvc-identity-constraint 4.3), and a key
	// charges a rejected lexical a second violation (4.2.1). A unique, which
	// a scratch differential found no disagreement under, is declined with
	// them.
	if len(decl.IdentityConstraints()) > 0 {
		return fastFunc{}, false, nil
	}
	branches, sum, err := e.governingTypes(decl)
	if err != nil || sum {
		return fastFunc{}, false, err
	}
	st, isSimple := branches[0].Type().(*xsd.SimpleType)
	if !isSimple {
		return fastFunc{}, false, nil
	}
	// An ungoverned st answers the zero Mapping, whose Emitter is nil.
	m, _, err := value.GoverningMapping(b, e.schema, st)
	if err != nil || m.Emitter == nil {
		return fastFunc{}, false, err
	}
	a, atomic, err := goshape.AtomicType(e.schema, st)
	if err != nil || !atomic {
		return fastFunc{}, false, err
	}
	target, ok := fastTarget(a)
	if !ok {
		return fastFunc{}, false, nil
	}
	stages, ok, err := facetStages(e.schema, b, st, a)
	if err != nil || !ok {
		return fastFunc{}, false, err
	}
	literal, imports, ok := m.Emitter.Emit(target)
	if !ok || !strings.HasPrefix(literal, "func(") || slices.ContainsFunc(imports, foreignImport) {
		return fastFunc{}, false, nil
	}
	name := e.elements[decl.Name()].name
	steps := "collapses the whiteSpace of a lexical of %[3]s, then maps it to a %[4]s"
	if stages != nil {
		steps = "collapses the whiteSpace of a lexical of %[3]s, matches it against\n// xs:integer's pattern, compares it with the bounds of its {facets}, then maps\n// it to a %[4]s"
	}
	header := fmt.Sprintf("// decode%[4]s is generated from element %[1]s declared at %[2]s.\n// It "+steps+".\n", decl.Name().String(), headerLoc(base, decl.Loc()), typeName(st), name)
	entryHeader := fmt.Sprintf("// Decode%[3]s is generated from element %[1]s declared at %[2]s.\n// It decodes a document whose document element that declaration governs,\n// as package github.com/kud360/goxsd8/codegen's doc states under \"The\n// Emitter seam\".\n", decl.Name().String(), headerLoc(base, decl.Loc()), name)
	return fastFunc{name: name, element: decl.Name(), header: header, entryHeader: entryHeader, literal: literal, imports: imports, target: target, stages: stages}, true, nil
}

// facetStages dispatches the facet test on a, the atomic st is declared over:
// collapseAlone for AtomicBool, which emits no stage of its own, and
// integerStagesOf for an integer.
func facetStages(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType, a goshape.Atomic) (*integerStages, bool, error) {
	if a == goshape.AtomicBool {
		ok, err := collapseAlone(schema, st)
		return nil, ok, err
	}
	return integerStagesOf(schema, b, st)
}

// collapseAlone reports whether the effective facets of st are exactly one
// whiteSpace facet whose {value} is collapse: the one stage the fast file
// emits ahead of an Emitter's function for bool.
func collapseAlone(schema *xsd.Schema, st *xsd.SimpleType) (bool, error) {
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		return false, err
	}
	if len(eff) != 1 || eff[0].Facet().Kind() != xsd.FacetWhiteSpace {
		return false, nil
	}
	return slices.Equal(eff[0].Facet().Values(), []string{"collapse"}), nil
}

// integerStagesOf classifies the effective facets of st, whose Go type is an
// integer, by kind, answering the stages the fast file emits ahead of an
// Emitter's function, or ok false where the package doc's "# The Emitter
// seam" says st gets no fast function. Its whiteSpace facet is
// collapseWhiteSpace; its pattern facets are the one integerPattern, since
// pattern facets accumulate and are ANDed and each holds xs:integer's
// {value}, read from the schema's builtin; its fractionDigits facet emits
// nothing, since no lexical integerPattern matches has a fractional digit;
// and each minInclusive and maxInclusive facet is a bound stage whose {value}
// foldBound folds.
func integerStagesOf(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType) (*integerStages, bool, error) {
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		return nil, false, err
	}
	integer, err := integerPatternValues(schema)
	if err != nil || integer == nil {
		return nil, false, err
	}
	patterns, mins, maxes := 0, 0, 0
	var bounds []bound
	for _, ef := range eff {
		values := ef.Facet().Values()
		switch kind := ef.Facet().Kind(); kind {
		case xsd.FacetWhiteSpace:
			if !slices.Equal(values, []string{"collapse"}) {
				return nil, false, nil
			}
		case xsd.FacetPattern:
			if !slices.Equal(values, integer) {
				return nil, false, nil
			}
			patterns++
		case xsd.FacetFractionDigits:
			if !slices.Equal(values, []string{"0"}) {
				return nil, false, nil
			}
		case xsd.FacetMinInclusive, xsd.FacetMaxInclusive:
			canonical, ok, err := foldBound(schema, b, st, ef)
			if err != nil || !ok {
				return nil, false, err
			}
			bounds = append(bounds, bound{upper: kind == xsd.FacetMaxInclusive, canonical: canonical})
			if kind == xsd.FacetMinInclusive {
				mins++
				continue
			}
			maxes++
		default:
			return nil, false, nil
		}
	}
	if patterns == 0 || mins == 0 || maxes == 0 || len(integer) != 1 {
		return nil, false, nil
	}
	pattern, err := regex.Translate(integer[0], regex.FlavorXSD, "")
	if err != nil {
		return nil, false, err
	}
	// The emitted regexp.MustCompile cannot panic once this compiles.
	if _, err := regexp.Compile(pattern); err != nil {
		//nolint:nilerr // a pattern RE2 does not compile declines the fast function: the runtime path still decides the type.
		return nil, false, nil
	}
	return &integerStages{pattern: pattern, bounds: bounds}, true, nil
}

// integerPatternValues returns the {value} of the pattern facet the schema's
// builtin xs:integer declares, nil where it declares none.
func integerPatternValues(schema *xsd.Schema) ([]string, error) {
	td, ok := schema.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: "integer"})
	integer, isSimple := td.(*xsd.SimpleType)
	if !ok || !isSimple {
		return nil, nil
	}
	for _, f := range integer.OwnFacets() {
		if f.Kind() == xsd.FacetPattern {
			return f.Values(), nil
		}
	}
	return nil, nil
}

// canonicalInteger matches a canonical integer lexical (Datatypes §3.4.13.2):
// no leading zero and no sign but a minus, zero alone being "0".
var canonicalInteger = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)

// foldBound folds the {value} of ef, a bound facet in st's {facets}, to the
// canonical integer compareInteger compares with, as value's bound stage
// parses it: by the governing mapping of the type on st's base chain that
// declares ef, matched by its {name} nearest st, after the whiteSpace of that
// type's base, the widest-space rule (value/doc.go). ok is false where that
// type has no governing mapping or Canonical, or the canonical form is no
// integer.
func foldBound(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType, ef xsd.EffectiveFacet) (string, bool, error) {
	values := ef.Facet().Values()
	if len(values) != 1 {
		return "", false, nil
	}
	for s := st; s != nil; {
		base, err := s.Base(schema)
		if err != nil {
			return "", false, err
		}
		if s.Name() != ef.Declaring() {
			s = base
			continue
		}
		m, ok, err := value.GoverningMapping(b, schema, s)
		if err != nil || !ok || m.Canonical == nil || base == nil {
			return "", false, err
		}
		normalized, err := value.ApplyWhiteSpace(schema, base, values[0])
		if err != nil {
			return "", false, err
		}
		v, err := m.Parse(normalized, nil)
		if err != nil {
			return "", false, err
		}
		canonical, err := m.Canonical(v)
		if err != nil {
			return "", false, err
		}
		return canonical, canonicalInteger.MatchString(canonical), nil
	}
	return "", false, nil
}

// fastTarget returns the target fastFunction asks an Emitter for when a type is
// declared over a: the bare Go type codec decodes a's values into, as codec's
// atomicTypes holds it, for the atomics the package doc's "# The Emitter
// seam" says the fast file covers.
func fastTarget(a goshape.Atomic) (reflect.Type, bool) {
	switch a {
	case goshape.AtomicBool:
		return reflect.TypeFor[bool](), true
	case goshape.AtomicInt8:
		return reflect.TypeFor[int8](), true
	case goshape.AtomicInt16:
		return reflect.TypeFor[int16](), true
	case goshape.AtomicInt32:
		return reflect.TypeFor[int32](), true
	case goshape.AtomicInt64:
		return reflect.TypeFor[int64](), true
	case goshape.AtomicUint8:
		return reflect.TypeFor[uint8](), true
	case goshape.AtomicUint16:
		return reflect.TypeFor[uint16](), true
	case goshape.AtomicUint32:
		return reflect.TypeFor[uint32](), true
	case goshape.AtomicUint64:
		return reflect.TypeFor[uint64](), true
	default:
		return nil, false
	}
}

// foreignImport reports whether a fast function may not import path: one
// outside the standard library, whose first element holds no dot, other than
// xsderr.
func foreignImport(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return strings.Contains(first, ".") && path != xsderrPath
}
