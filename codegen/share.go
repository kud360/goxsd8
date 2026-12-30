package codegen

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"github.com/kud360/goxsd8/xsderr"
)

// unit is one target's package as phase 1 builds it: its name, its Dir made
// absolute, the directory of the nearest go.mod at or above that Dir
// (importPath), its import path (Target.Dir), its declarations in emission order
// with what each one's code names (refs, parallel to decls), the documents it
// imports from earlier targets (Generate's doc), its fast functions, the names
// the walk claimed for the raw-content structs, which its fast file's
// rawElement is formatted with, and for MixedChild, "" where it claimed none,
// which its fast file's decode functions of mixed content store a child in,
// those it claimed for PrecisionDecimal's group, empty where it claimed none,
// which its fast file's precisionDecimalOf is formatted with, and the source of
// its xsd_gen.go and of its fast file, nil when it holds none.
type unit struct {
	pkg, base, mod, path string
	decls                []declaration
	refs                 []analysis
	imports              []imported
	fast                 []fastFunc
	raw                  rawNames
	mixedChild           string
	precision            precisionDecimalNames
	src, fastSrc         []byte
}

// analysis is what one declaration's code names: refs, the indices, ascending,
// of the package's other declarations whose type names its code or its
// reaches name, or whose marker method relates to it — an arm's interface, or
// an interface's arms — sealed, the indices of the interfaces whose marker
// method it declares, which refs alone does not tell from a type it names, and
// usesBig, whether it names a math/big type.
type analysis struct {
	refs, sealed []int
	usesBig      bool
}

// imported is one document a unit imports: the URI of the Loc each of its
// declarations' headers renders, and the slice index of the target that
// defines it.
type imported struct {
	uri   string
	owner int
}

// newUnit returns the unit of the package pkg whose Dir made absolute is base,
// whose nearest go.mod lies in mod, whose import path is path, whose
// declarations are decls and whose fast functions are fast, raw the names the
// walk that gave them claimed for the raw-content structs, mixedChild the one
// it claimed for MixedChild and precision those it claimed for
// PrecisionDecimal's group, its sources the files Generate writes for it when
// it imports nothing.
func newUnit(pkg, base, mod, path string, decls []declaration, fast []fastFunc, raw rawNames, mixedChild string, precision precisionDecimalNames) (*unit, error) {
	refs, err := analyze(decls)
	if err != nil {
		return nil, err
	}
	u := &unit{pkg: pkg, base: base, mod: mod, path: path, decls: decls, refs: refs, fast: fast, raw: raw, mixedChild: mixedChild, precision: precision}
	u.src, u.fastSrc, err = u.render(nil)
	if err != nil {
		return nil, err
	}
	return u, nil
}

// analyze returns each declaration's analysis, in decls' order, by parsing
// its code: the identifiers in type positions, never a field's or a method's
// name, that name another declaration, the selectors qualified by big, and the
// marker methods relating an arm to its interface — an interface's method
// names and the name of the method a declaration's code declares. A
// declaration's reaches count as identifiers its code names.
func analyze(decls []declaration) ([]analysis, error) {
	shapes := make([]codeShape, len(decls))
	// index, interfaces and arms are lookup tables only and never iterated
	// (STYLE D2); arms' slices hold indices in decls' order.
	index := make(map[string]int, len(decls))
	interfaces := map[string]int{}
	arms := map[string][]int{}
	for i, d := range decls {
		s, err := parseShape(d)
		if err != nil {
			return nil, err
		}
		shapes[i] = s
		index[d.name] = i
		for _, m := range s.markers {
			if s.isInterface {
				interfaces[m] = i
				continue
			}
			arms[m] = append(arms[m], i)
		}
	}
	out := make([]analysis, len(decls))
	for i, s := range shapes {
		var refs, sealed []int
		for _, name := range slices.Concat(s.idents, decls[i].reaches) {
			if j, ok := index[name]; ok && j != i {
				refs = append(refs, j)
			}
		}
		for _, m := range s.markers {
			if s.isInterface {
				refs = append(refs, arms[m]...)
				continue
			}
			if j, ok := interfaces[m]; ok {
				sealed = append(sealed, j)
			}
		}
		refs = append(refs, sealed...)
		slices.Sort(refs)
		out[i] = analysis{refs: slices.Compact(refs), sealed: sealed, usesBig: s.usesBig}
	}
	return out, nil
}

// codeShape is what parseShape reads from one declaration's code.
type codeShape struct {
	idents      []string
	usesBig     bool
	markers     []string
	isInterface bool
}

// parseShape parses d's code as the one file of a package and reads its
// shape (analyze).
func parseShape(d declaration) (codeShape, error) {
	file, err := parser.ParseFile(token.NewFileSet(), "", "package p\n"+d.code, parser.SkipObjectResolution)
	if err != nil {
		return codeShape{}, fmt.Errorf("parsing the declaration of %s: %w", d.name, err)
	}
	var s codeShape
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok {
					continue
				}
				if ts.TypeParams != nil {
					s.collect(ts.TypeParams)
				}
				s.collect(ts.Type)
				iface, ok := ts.Type.(*ast.InterfaceType)
				if !ok {
					continue
				}
				s.isInterface = true
				for _, m := range iface.Methods.List {
					for _, name := range m.Names {
						s.markers = append(s.markers, name.Name)
					}
				}
			}
		case *ast.FuncDecl:
			s.markers = append(s.markers, decl.Name.Name)
			if decl.Recv != nil {
				s.collect(decl.Recv)
			}
			s.collect(decl.Type)
		}
	}
	return s, nil
}

// collect records in s the identifiers n names in type positions, and
// whether it names a selector qualified by big.
func (s *codeShape) collect(n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Field:
			s.collect(n.Type)
			return false
		case *ast.SelectorExpr:
			if x, ok := n.X.(*ast.Ident); ok && x.Name == "big" {
				s.usesBig = true
			}
			return false
		case *ast.Ident:
			s.idents = append(s.idents, n.Name)
		}
		return true
	})
}

// docs returns the URIs of the Locs u's headers render, each once, in the
// order u's emission first attributes a declaration to each.
func (u *unit) docs() []string {
	var uris []string
	for _, d := range u.decls {
		if d.loc != nil && !slices.Contains(uris, d.loc.URI) {
			uris = append(uris, d.loc.URI)
		}
	}
	return uris
}

// set returns the indices, ascending, of u's declarations attributed to the
// document uri.
func (u *unit) set(uri string) []int {
	var set []int
	for i, d := range u.decls {
		if d.loc != nil && d.loc.URI == uri {
			set = append(set, i)
		}
	}
	return set
}

// closure returns the indices, ascending, of the declarations from reaches
// through refs, from's own included.
func (u *unit) closure(from []int) []int {
	in := make([]bool, len(u.decls))
	reached := slices.Clone(from)
	for _, i := range from {
		in[i] = true
	}
	for next := 0; next < len(reached); next++ {
		for _, j := range u.refs[reached[next]].refs {
			if !in[j] {
				in[j] = true
				reached = append(reached, j)
			}
		}
	}
	slices.Sort(reached)
	return reached
}

// key returns the texts of the declarations at indices, each with its Loc as
// the Loc carries it, independent of any Dir, sorted and joined.
func (u *unit) key(indices []int) string {
	texts := make([]string, len(indices))
	for k, i := range indices {
		texts[k] = u.decls[i].text(xsderr.Loc.String)
	}
	slices.Sort(texts)
	return strings.Join(texts, "\x00")
}

// definer returns the slice index of the target that defines the document
// uri for the unit at index self, whose imports are imports: the owner it
// imports uri from, or self.
func definer(self int, imports []imported, uri string) int {
	if owner, ok := ownerOf(imports, uri); ok {
		return owner
	}
	return self
}

// ownerOf returns the slice index of the target imports takes the document
// uri from, false when imports holds no such document.
func ownerOf(imports []imported, uri string) (int, bool) {
	i := slices.IndexFunc(imports, func(im imported) bool { return im.uri == uri })
	if i < 0 {
		return 0, false
	}
	return imports[i].owner, true
}

// aliasOwner returns the slice index of the target whose package u aliases its
// declaration at i from, false when u aliases it from none: the owner of the
// document the declaration belongs to or, of an arm belonging to none, its
// interface's (Generate's doc).
func (u *unit) aliasOwner(i int) (int, bool) {
	if loc := u.decls[i].loc; loc != nil {
		return ownerOf(u.imports, loc.URI)
	}
	for _, j := range u.refs[i].sealed {
		if owner, ok := u.aliasOwner(j); ok {
			return owner, true
		}
	}
	return 0, false
}

// link computes the imports of units[i] against the units before it, by the
// rule Generate's doc states, and renders its source again when it imports
// any document. The units before it are already linked.
func link(units []*unit, i int) error {
	u := units[i]
	var imports []imported
	for _, uri := range u.docs() {
		if o, ok := u.agreeingOwner(units[:i], uri); ok {
			imports = append(imports, imported{uri: uri, owner: o})
		}
	}
	for {
		kept := make([]imported, 0, len(imports))
		for _, im := range imports {
			if u.closureHolds(units, i, imports, im) {
				kept = append(kept, im)
			}
		}
		if len(kept) == len(imports) {
			break
		}
		imports = kept
	}
	if len(imports) == 0 {
		return nil
	}
	u.imports = imports
	src, fastSrc, err := u.render(units)
	if err != nil {
		return err
	}
	u.src, u.fastSrc = src, fastSrc
	return nil
}

// agreeingOwner returns the index in earlier of the first unit whose nearest
// go.mod lies in the same directory as u's, that defines the document uri
// itself and that agrees with u on it (Generate's doc), false when none does.
// u's own keys are computed only once such an earlier unit defines uri.
func (u *unit) agreeingOwner(earlier []*unit, uri string) (int, bool) {
	var setKey, closureKey string
	keyed := false
	for o, owner := range earlier {
		ownerSet := owner.set(uri)
		if owner.mod != u.mod || len(ownerSet) == 0 || definer(o, owner.imports, uri) != o {
			continue
		}
		if !keyed {
			set := u.set(uri)
			setKey, closureKey, keyed = u.key(set), u.key(u.closure(set)), true
		}
		if owner.key(ownerSet) == setKey && owner.key(owner.closure(ownerSet)) == closureKey {
			return o, true
		}
	}
	return 0, false
}

// closureHolds reports whether the unit u at index self, importing imports,
// takes every document its closure of im's document reaches from the package
// that im's owner takes it from (Generate's doc).
func (u *unit) closureHolds(units []*unit, self int, imports []imported, im imported) bool {
	owner := units[im.owner]
	var reached []string
	for _, i := range u.closure(u.set(im.uri)) {
		if loc := u.decls[i].loc; loc != nil && !slices.Contains(reached, loc.URI) {
			reached = append(reached, loc.URI)
		}
	}
	for _, uri := range reached {
		if definer(self, imports, uri) != definer(im.owner, owner.imports, uri) {
			return false
		}
	}
	return true
}

// render returns u's gofmt-formatted sources, units being every target's
// unit: xsd_gen.go, every declaration as emitted when u imports nothing and
// otherwise the file Generate's import rule states, and the fast file
// renderFast gives u's fast functions, but those unwithheld drops, beside
// the declarations xsd_gen.go writes.
func (u *unit) render(units []*unit) (src, fastSrc []byte, err error) {
	aliased := make([]bool, len(u.decls))
	kept := make([]bool, len(u.decls))
	for i, d := range u.decls {
		_, aliased[i] = u.aliasOwner(i)
		kept[i] = len(u.imports) == 0 || d.loc != nil || aliased[i]
	}
	if len(u.imports) > 0 {
		var own []int
		for i, d := range u.decls {
			if d.loc != nil && !aliased[i] {
				own = append(own, i)
			}
		}
		for next := 0; next < len(own); next++ {
			for _, j := range u.refs[own[next]].refs {
				if !kept[j] {
					kept[j] = true
					own = append(own, j)
				}
			}
		}
	}
	var declared, aliases []string
	for i, d := range u.decls {
		if kept[i] {
			declared = append(declared, d.name)
		}
		if aliased[i] {
			aliases = append(aliases, d.name)
		}
	}
	fastSrc, err = renderFast(u.pkg, u.unwithheld(aliased), declared, aliases, u.raw, u.mixedChild, u.precision)
	if err != nil {
		return nil, nil, err
	}
	fastNames, err := packageNames(fastSrc)
	if err != nil {
		return nil, nil, err
	}
	names := u.importNames(units, slices.Concat(declared, fastNames))
	usesBig := false
	for i := range u.decls {
		usesBig = usesBig || kept[i] && !aliased[i] && u.refs[i].usesBig
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s\n\npackage %s\n", generatedHeader, u.pkg)
	var specs []string
	if usesBig {
		specs = append(specs, `"math/big"`)
	}
	for k, o := range u.owners() {
		specs = append(specs, names[k]+" "+strconv.Quote(units[o].path))
	}
	switch len(specs) {
	case 0:
	case 1:
		fmt.Fprintf(&b, "\nimport %s\n", specs[0])
	default:
		fmt.Fprintf(&b, "\nimport (\n\t%s\n)\n", strings.Join(specs, "\n\t"))
	}
	renderLoc := func(loc xsderr.Loc) string { return headerLoc(u.base, loc) }
	for i, d := range u.decls {
		if !kept[i] {
			continue
		}
		b.WriteString("\n")
		if owner, ok := u.aliasOwner(i); ok {
			k := slices.Index(u.owners(), owner)
			fmt.Fprintf(&b, "%stype %s = %s.%s\n", d.comment(renderLoc), d.name, names[k], d.name)
			continue
		}
		b.WriteString(d.text(renderLoc))
	}
	src, err = format.Source(b.Bytes())
	if err != nil {
		return nil, nil, fmt.Errorf("formatting the emitted source: %w", err)
	}
	return src, fastSrc, nil
}

// unwithheld returns u's fast functions but each that fills a type xsd_gen.go
// aliases, aliased holding whether each of u.decls is, with a PrecisionDecimal,
// which the package doc's "# The Emitter seam" withholds: this package's arms
// implement no other package's sealed interface. One does where the
// declaration of its type, or of a leafMatch of its calledMatches, whose decodeN
// it calls, reaches an aliased declaration that reaches PrecisionDecimal, its own
// closure included. Unlike renderFast's rendered, which withholds DecodeN
// alone, it withholds decodeN with it, which would not compile either. A
// matchedDecl whose content does so, or fills an aliased type childHolders
// names, is withheld alone, and its fast function, whose matched are then those
// closeMatches still gives, kept: no value of the match's type leaves the
// function, so only a child naming it is undecided. A leafMatch of its hold
// whose own type does so is dropped alone too, rawHold.without's, and withholds
// neither the fast function nor a matchedDecl that calls rawContent.
func (u *unit) unwithheld(aliased []bool) []fastFunc {
	if !slices.Contains(aliased, true) {
		return u.fast
	}
	index := func(name string) int {
		return slices.IndexFunc(u.decls, func(d declaration) bool { return d.name == name })
	}
	arms := index(u.precision.wrapper)
	foreign := make([]bool, len(u.decls))
	for i := range u.decls {
		foreign[i] = aliased[i] && slices.Contains(u.closure([]int{i}), arms)
	}
	fills := func(typ string, matches []wildcardMatch) bool {
		roots := []int{index(typ)}
		for _, m := range matches {
			roots = append(roots, index(m.typ))
		}
		return slices.ContainsFunc(u.closure(roots), func(i int) bool { return foreign[i] })
	}
	holdsAliased := func(d matchedDecl) bool {
		return slices.ContainsFunc(childHolders(d.below), func(h string) bool {
			i := index(h)
			return i >= 0 && aliased[i]
		})
	}
	var kept []fastFunc
	for _, f := range u.fast {
		matched := make([]matchedDecl, len(f.matched))
		for i, d := range f.matched {
			d.withheld = holdsAliased(d) || fills(d.typ, leaves(childMatches(d.below)))
			matched[i] = d
		}
		if f.hold != nil {
			f.hold = f.hold.without(func(m wildcardMatch) bool { return fills(m.typ, nil) })
		}
		var raw bool
		f.matched, raw = closeMatches(f.content, f.below, matched, f.hold)
		if !raw {
			f.hold = nil
		}
		if !fills(f.name, leaves(calledMatches(f.content, f.below))) {
			kept = append(kept, f)
		}
	}
	return kept
}

// packageNames returns the names src, a Go source file or nil, declares in
// its package block, in source order: each function without a receiver, and
// each constant, variable and type.
func packageNames(src []byte) ([]string, error) {
	if src == nil {
		return nil, nil
	}
	file, err := parser.ParseFile(token.NewFileSet(), fastFileName, src, parser.SkipObjectResolution)
	if err != nil {
		return nil, fmt.Errorf("parsing the emitted %s: %w", fastFileName, err)
	}
	var names []string
	for _, decl := range file.Decls {
		switch decl := decl.(type) {
		case *ast.FuncDecl:
			if decl.Recv == nil {
				names = append(names, decl.Name.Name)
			}
		case *ast.GenDecl:
			for _, spec := range decl.Specs {
				switch spec := spec.(type) {
				case *ast.ValueSpec:
					for _, n := range spec.Names {
						names = append(names, n.Name)
					}
				case *ast.TypeSpec:
					names = append(names, spec.Name.Name)
				}
			}
		}
	}
	return names, nil
}

// owners returns the slice indices of the targets u imports from, each once,
// ascending.
func (u *unit) owners() []int {
	var owners []int
	for _, im := range u.imports {
		if !slices.Contains(owners, im.owner) {
			owners = append(owners, im.owner)
		}
	}
	slices.Sort(owners)
	return owners
}

// importNames returns the name u's file imports each of its owners under, in
// owners' order, by the rule Generate's doc states, declared being the names
// u's package declares: the types u's file writes and the names its fast file
// declares.
func (u *unit) importNames(units []*unit, declared []string) []string {
	owners := u.owners()
	if len(owners) == 0 {
		return nil
	}
	// taken is a lookup table only and never iterated (STYLE D2).
	taken := map[string]bool{"big": true}
	for _, name := range types.Universe.Names() {
		taken[name] = true
	}
	for _, name := range declared {
		taken[name] = true
	}
	names := make([]string, len(owners))
	for k, o := range owners {
		pkg := units[o].pkg
		name := pkg
		for n := 2; taken[name]; n++ {
			name = pkg + strconv.Itoa(n)
		}
		taken[name] = true
		names[k] = name
	}
	return names
}
