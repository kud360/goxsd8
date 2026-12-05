// Package loader is the IO seam: every schema document the parser reads
// arrives through a Resolver, so multi-schema composition, catalogs, and
// instance schemaLocation hints all have one home.
//
// # Contract (implemented in M2)
//
//	type Resolver interface {
//	    Resolve(namespace, location string) (io.ReadCloser, string, error)
//	}
//	    Answers "give me the schema document for (target namespace,
//	    location hint)". The returned string is the RESOLVED location —
//	    the dedup key: the loader loads each resolved location once, so
//	    a document named by several imports/hints composes instead of
//	    duplicating. That identity is capability-gated, as §4.2.3
//	    gates it: a resolver able to determine that two spellings name
//	    one resource must return one string for both (Dir does); one
//	    that cannot returns the location as given (FS, HTTP, Map) and the
//	    document composes more than once, which the spec permits.
//
//	type ResolverFunc func(namespace, location string) (io.ReadCloser, string, error)
//	    Adapter, in the http.HandlerFunc idiom.
//
//	var ErrNotFound error
//	    Sentinel a Resolver returns when it has no answer; Chain uses
//	    errors.Is on it to fall through.
//
//	func Dir(path string) Resolver     // relative locations under a root
//	func FS(fsys fs.FS) Resolver       // any fs.FS (embed, testing)
//	func HTTP(client *http.Client) Resolver
//	func Map(docs map[string]string) Resolver  // in-memory, for tests/tools
//	func Chain(rs ...Resolver) Resolver
//	    First resolver that doesn't return ErrNotFound wins; attempts
//	    are aggregated with errors.Join when all fail.
//
// Multiple root schemas load into one set through parser.ParseSet, every
// root through the one Resolver its options name; xsi:schemaLocation /
// xsi:noNamespaceSchemaLocation hints found in instances route through
// the SAME Resolver, resolved relative to the instance document's
// location — hint loading and root loading must never diverge.
//
// # Design notes
//
// Resolve takes no context.Context: this seam runs no concurrency of its
// own (STYLE D5), and callers bound blocking through the injected
// dependency — the HTTP resolver's *http.Client carries its own Transport
// timeouts, and a caller needing cancellation wraps Resolve itself. Path-
// traversal defense (Dir), on-disk-case canonicalization of Dir's resolved
// location (which §4.2.3 and §4.2.6.2 encourage but never require, so FS, HTTP
// and Map leave it to the caller), request construction (HTTP), and this omission
// are engineering decisions, not spec rules — no XSD text governs them.
package loader
