package codegen

import (
	"fmt"
	"go/format"
	"reflect"
	"slices"
	"strings"

	"github.com/kud360/goxsd8/internal/goshape"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
)

// fastFileName is the file of fast functions emitFast writes the source of,
// beside xsd_gen.go in the target's package.
const fastFileName = "xsd_fast_gen.go"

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

// emitFast returns the source of the fast file for the package Generate emits
// from schema into the directory base, or nil when it holds no function: one
// unexported function decodeN for each top-level element declaration, in
// document order, whose type N is declared over an atomic Go type and to
// which fastFunction gives a function, the backend b supplying the governing
// mappings. Its error is named's first decline or failure, or a Go source
// fault.
func emitFast(schema *xsd.Schema, b value.Backend, pkg, base string) ([]byte, error) {
	e, declines, err := named(schema)
	if err != nil {
		return nil, err
	}
	if len(declines) > 0 {
		return nil, declines[0]
	}
	var funcs strings.Builder
	var imports []string
	for _, decl := range schema.Elements() {
		fn, uses, ok, err := e.fastFunction(decl, b, base)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		funcs.WriteString(fn)
		imports = append(imports, uses...)
	}
	if funcs.Len() == 0 {
		return nil, nil
	}
	var src strings.Builder
	fmt.Fprintf(&src, "%s\n\npackage %s\n\nimport (\n", generatedHeader, pkg)
	// format.Source sorts the block and drops each repeated path
	// (ast.SortImports).
	for _, path := range imports {
		fmt.Fprintf(&src, "\t%q\n", path)
	}
	src.WriteString(")\n")
	src.WriteString(funcs.String())
	src.WriteString(collapseSource)
	out, err := format.Source([]byte(src.String()))
	if err != nil {
		return nil, fmt.Errorf("formatting %s: %w", fastFileName, err)
	}
	return out, nil
}

// fastFunction returns the source of decodeN, the fast function of the
// top-level element declaration decl, whose type N the walk named, with the
// import paths it uses; ok is false where it emits none. It emits one where
// the package doc's "# The Emitter seam" says the fast file holds one, the
// governing mapping taken under b, the facet test being collapseAlone and the
// Go type test fastTarget. decodeN converts that function's
// value to N. Its header names decl and its Loc, rendered against base, and
// the simple type.
func (e *emitter) fastFunction(decl xsd.ElementDeclaration, b value.Backend, base string) (fn string, imports []string, ok bool, err error) {
	if decl.Abstract() {
		return "", nil, false, nil
	}
	// A {value constraint} brings in cvc-elt clause 5, a stage the lexical
	// decides (5.1 on an empty one, 5.2.2.2.2 on any other) and the fast file
	// does not emit.
	if _, constrained := decl.ValueConstraint(); constrained {
		return "", nil, false, nil
	}
	// An identity constraint brings in cvc-elt clause 6, a stage the fast file
	// does not emit: a keyref whose referenced key is declared on another
	// element rejects every value (cvc-identity-constraint 4.3), and a key
	// charges a rejected lexical a second violation (4.2.1). A unique, which
	// a scratch differential found no disagreement under, is declined with
	// them.
	if len(decl.IdentityConstraints()) > 0 {
		return "", nil, false, nil
	}
	branches, sum, err := e.governingTypes(decl)
	if err != nil || sum {
		return "", nil, false, err
	}
	st, isSimple := branches[0].Type().(*xsd.SimpleType)
	if !isSimple {
		return "", nil, false, nil
	}
	// An ungoverned st answers the zero Mapping, whose Emitter is nil.
	m, _, err := value.GoverningMapping(b, e.schema, st)
	if err != nil || m.Emitter == nil {
		return "", nil, false, err
	}
	collapsed, err := collapseAlone(e.schema, st)
	if err != nil || !collapsed {
		return "", nil, false, err
	}
	a, atomic, err := goshape.AtomicType(e.schema, st)
	if err != nil || !atomic {
		return "", nil, false, err
	}
	target, ok := fastTarget(a)
	if !ok {
		return "", nil, false, nil
	}
	literal, imports, ok := m.Emitter.Emit(target)
	if !ok || slices.ContainsFunc(imports, foreignImport) {
		return "", nil, false, nil
	}
	name := e.elements[decl.Name()].name
	return fmt.Sprintf(`
// decode%[1]s is generated from element %[2]s declared at %[3]s.
// It collapses the whiteSpace of a lexical of %[4]s, then maps it to a %[1]s.
func decode%[1]s(lexical []byte) (%[1]s, error) {
	v, err := (%[5]s)(collapseWhiteSpace(lexical))
	return %[1]s(v), err
}
`, name, decl.Name().String(), headerLoc(base, decl.Loc()), typeName(st), literal), imports, true, nil
}

// collapseAlone reports whether the effective facets of st are exactly one
// whiteSpace facet whose {value} is collapse: the one stage the fast file
// emits ahead of an Emitter's function.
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

// fastTarget returns the target emitFast asks an Emitter for when a type is
// declared over a: the bare Go type codec decodes a's values into, as codec's
// atomicTypes holds it, for the atomics the fast file covers, AtomicBool alone
// until #4318 adds the integers.
func fastTarget(a goshape.Atomic) (reflect.Type, bool) {
	if a != goshape.AtomicBool {
		return nil, false
	}
	return reflect.TypeFor[bool](), true
}

// foreignImport reports whether a fast function may not import path: one
// outside the standard library, whose first element holds no dot, other than
// xsderr.
func foreignImport(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return strings.Contains(first, ".") && path != xsderrPath
}
