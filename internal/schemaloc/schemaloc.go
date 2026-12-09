package schemaloc

import (
	"net/url"
	"path"
	"strings"
)

// Resolve resolves a schemaLocation URI reference against the base URI in scope
// at the element carrying it (§4.3.2 clause 4). The result is what the resolver
// is asked for, and — for a document that has its own <include>s — the base those
// are in turn resolved against, so it must stay in the same space as the location
// the caller handed the parser.
//
// Clause 4 fixes only WHICH base URI to resolve against; it mandates no
// resolution algorithm, so the split below is goxsd8's own strategy for honoring
// it. An absolute reference wins outright. Otherwise, when the base is itself an
// absolute URI, standard RFC 3986 reference resolution applies. When it is not —
// a bare relative path such as "schemas/main.xsd", which is what a resolver keyed
// by a path is handed — [net/url.URL.ResolveReference] would root the result at
// "/", turning a resolver-relative location into an absolute one; path-wise
// resolution against the base's directory is used instead.
//
// When base and location both parse, two shapes leave that path-wise join, as
// loader.Resolver's doc states what each arrives as: a network-path ("//"-led)
// base or location, whose "//" the join would fold, losing the authority, and
// a result whose first segment holds a ":", which the join leaves reading as a
// scheme once it drops the "./" or ".." before it. loader.FS refuses the "./"
// that second shape is given, so through FS it does not resolve. When either
// does not parse, the path-wise join stands as it is (#466).
//
// Which resolvers that rooting breaks is not uniform, and the strategy is chosen
// for the ones it does break: the EXACT-KEY resolvers. loader.Map looks the
// location up as a map key, and loader.FS refuses a rooted path before fsys sees
// it, as its doc states — so neither serves the document it holds under
// "schemas/sub/c.xsd" when asked for "/schemas/sub/c.xsd". loader.Dir is NOT
// among them: it joins the location onto its root, where [path/filepath.Join]
// reads a leading "/" as no different from none, so it opens the same file and
// reports the same identity string either way. Resolve still may not lean on
// that, because Resolver is an interface any consumer implements and exact-key
// lookup is the easiest shape to implement.
func Resolve(base, location string) string {
	if location == "" {
		return base
	}
	ref, refErr := url.Parse(location)
	if refErr == nil && ref.IsAbs() {
		return location
	}
	b, baseErr := url.Parse(base)
	parsed := refErr == nil && baseErr == nil
	if parsed && (b.IsAbs() || strings.HasPrefix(base, "//") || strings.HasPrefix(location, "//")) {
		return b.ResolveReference(ref).String()
	}
	joined := path.Join(path.Dir(base), location)
	if strings.HasPrefix(location, "/") {
		joined = path.Clean(location)
	}
	first := joined
	if i := strings.IndexAny(joined, "/?#"); i >= 0 {
		first = joined[:i]
	}
	if parsed && strings.Contains(first, ":") {
		return "./" + joined
	}
	return joined
}
