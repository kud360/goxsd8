// Package regex implements XML Schema regular expressions by translating
// them to Go's RE2 — one engine, two flavors.
//
// The F&O (XPath/XQuery Functions and Operators) regex grammar is a
// superset of the XSD pattern-facet grammar, so a single recursive-
// descent parser/translator core serves both; a flavor flag selects the
// semantics (PRINCIPLES 10). The package sits just above the leaves: it
// imports only xsderr (so its FORX0001/FORX0002/src-pattern-value failures
// are rule-tagged per STYLE T2), internal/xmlname (the NameStartChar and
// NameChar productions behind \i and \c) and internal/xmlchar (the S
// production the x flag strips and block-name normalization drops), otherwise
// stdlib.
//
// # Flavors
//
//	XSD (pattern facets; Datatypes Appendix G):
//	  - the whole pattern is implicitly anchored (\A…\z);
//	  - ^ and $ are LITERAL characters;
//	  - groups are non-capturing;
//	  - no flags;
//	  - . excludes both \n and \r.
//
//	FO (fn:matches / fn:replace / fn:tokenize; F&O §7.6.1):
//	  - unanchored — the pattern matches a substring unless it anchors
//	    itself;
//	  - ^ and $ are real anchors;
//	  - groups CAPTURE in opening-parenthesis order (so fn:replace can
//	    reference $1, $2; the longest-valid-group-number resolution of a
//	    multi-digit $N is the replacement caller's concern, not Translate's);
//	  - flags: i (case-insensitive), s (dot-all), and m (multi-line) map to
//	    the RE2 inline flags (?i)/(?s)/(?m); x (extended) strips insignificant
//	    whitespace before parsing. Any other flag character — including q,
//	    which this local F&O edition does not define — is an err:FORX0001
//	    error;
//	  - back-references (\N) are legal F&O grammar but have no RE2 form, so
//	    they are an err:FORX0002 error — surfaced, never silently accepted (a
//	    wrong answer is worse than a refusal);
//	  - . excludes only \n by default (it matches \r); the s flag lifts that.
//
// Character-class handling — \d \w \s, the XML name-character escapes
// \i \c (NameStartChar/NameChar, §G.4.2.5) and their complements \I \C,
// \p{…}/\P{…} including Unicode blocks (\p{IsBasicLatin}), and class
// subtraction ([a-z-[m]], including name-escape bases like [\i-[:]]) — is
// shared between flavors, except that under FlavorFO with flag i a negated
// group's subtraction [^P-[C]] still matches the complement of (P minus C),
// under parseClassBody's GAP(regex) marker (#2148). Go RE2's counted-repeat
// limit (1000) is a documented deviation surfaced as a translation error, not
// a silent truncation; that refusal is no verdict on the pattern, and it is
// the one failure CheckSyntax below reports as no failure at all, under
// regex.go's GAP(regex) marker on maxRepeat (#1474). Block names resolve
// against a table tools/blockgen generates from a pinned Unicode 15.0.0
// Blocks.txt plus §G.4.2.3's superseded Unicode 3.1 names; a name production
// [96] admits that names none of those blocks denotes the set of all
// characters under both \p and \P (§G.4.2.4), and no warning is issued.
//
// # Contract (implemented from M3)
//
//	func Translate(pattern string, flavor Flavor, flags string) (goRE string, err error)
//	    Deterministic; errors carry the offending construct and offset.
//	    Compilation of the result is the caller's concern. A caller whose
//	    pattern is fixed translates and compiles it once at package init —
//	    every caller of the NCName pattern does. value's pattern facet
//	    instead re-translates per validateLexical call and caches nothing:
//	    its profiled cost was inside Translate and was fixed there rather
//	    than amortized behind a cache (#913).
//
//	func CheckSyntax(pattern string, flavor Flavor, flags string) error
//	    Translate's verdict without its output, for a caller deciding
//	    whether a pattern is WELL-FORMED rather than one that needs the
//	    regex: a schema-construction pass charging src-pattern-value on
//	    every <pattern> facet a schema declares. It differs from Translate
//	    in exactly one way, and that difference is its reason to exist —
//	    an unimplemented-but-recognized construct (a repeat count above the
//	    RE2 ceiling) is nil, not an error, so such a schema is not rejected
//	    for a gap on this side of the line.
//
// Callers: the pattern facet uses flavor XSD; xpath's fn:matches/
// fn:replace/fn:tokenize use flavor FO. Never cross them. The one pattern
// translated both ways is the module's own fixed NCName pattern, which no
// source wrote: parser and builtin/strict take it from builtin.NCNamePattern
// with flavor XSD for a whole-string test, xpath and icpath hold a
// test-pinned copy behind '^' with flavor FO for the PREFIX scan that
// whole-string anchoring cannot express, and the pattern carries no construct
// the two flavors read differently.
package regex
