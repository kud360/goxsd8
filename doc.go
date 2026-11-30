// Package goxsd8 is an XSD 1.1 processor for Go: a schema parser, an
// instance validator, an XPath 2.0 engine, and a code generator emitting Go
// type declarations.
//
// The module is organized as a strict dependency DAG (see
// docs/ARCHITECTURE.md). Start here; each package's own doc states what
// it implements today:
//
//   - xsderr — structured errors that carry a spec rule ID and a source
//     location
//   - loader — the resolver seam (Resolver, Dir, Map, Chain) that hands the
//     parser its schema documents
//   - parser — compile schema documents into the component model
//   - xsd — the immutable component model, with query and walk APIs
//   - validate — assess instance documents
//   - validate/xmlsrc — validate an XML instance document
//   - validate/jsonsrc — validate a JSON instance document
//   - value, builtin — the value-space contracts and the builtin
//     datatypes composed with a backend; bring your own backend via
//     value.Backend and prove it with value/backendtest
//   - codegen, codec — schema-directed Go code generation and dataset
//     serialization
//   - cmd/goxsd8 — the command-line interface
//
// The parser's default value backend is builtin/strict (strict.New), the
// one README's "### Library" section passes in its runnable walk-through.
// The list is not every importable package; of those it leaves out, the
// packages under tools/ are development tooling — the commands run with go
// tool and the packages they import — and conformance is test-only.
//
// This root package holds no code; it exists to document the module and
// to host repo-wide go:generate directives.
package goxsd8
