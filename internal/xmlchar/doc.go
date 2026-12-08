// Package xmlchar holds the XML 1.0 [2] Char production (docs/specs/md/xml.md
// §2.2) and the [3] S production (§2.3) once for every library package that
// reads them.
//
// [2] Char is read by parser/xmltree's character-reference check in entity
// replacement text and its check of the source of comments, processing
// instructions and directives, and internal/xmltok's check of character data,
// CDATA sections and attribute values, codec's check of each string value,
// each xs:QName or xs:NOTATION namespace name and each name and string a
// wildcard's match holds that Append writes, builtin/strict's check of each
// xs:string and xs:anyURI lexical its Parse maps, and validate/jsonsrc's check
// of each string token its walk reads.
//
// [3] S is read by parser/xmltree's markup-declaration, XML-declaration and
// attribute-value readers and its processing-instruction target and
// outside-the-document-element checks, internal/xmltok's tokenizer, internal/xmldecl's
// version rewrite, internal/xmlqname's collapse, parser's ·actual value· trim
// and list splits, validate's collapse, replace, list splits and element-only
// content check, validate/jsonsrc's element-only content check, xpath's
// lexer, xs:QName literal trim and fn:normalize-space, regex's x flag and
// block-name normalization, codec's list-item check and captured-prefix split,
// and cmd/goxsd8's schemaLocation hint split. A list-typed value's items are
// the maximal runs of characters outside S, strings.FieldsFunc(s, IsS):
// whiteSpace is collapse for every list (Datatypes §4.3.6), and strings.Fields
// would also cut at U+1680, an NCName character.
//
// # Contract
//
//	func IsChar(r rune) bool
//	func IndexNonChar(s string) int
//	func IsS(r rune) bool
//
// IsChar reports whether r is a [2] Char: #x9, #xA, #xD, or a code point in
// [#x20-#xD7FF], [#xE000-#xFFFD] or [#x10000-#x10FFFF]. A negative rune or one
// above #x10FFFF is not a Char.
//
// IndexNonChar decodes s rune by rune and returns the byte offset where the
// first fault begins, or -1 when s is UTF-8 holding only Chars. A fault is a
// byte that is not valid UTF-8 or a rune that is not a Char. A literal U+FFFD
// is a Char and is not reported. A caller telling the two faults apart decodes
// at the offset: utf8.RuneError of size 1 is a bad byte.
//
// IsS reports whether r is one of the characters of [3] S: #x20, #x9, #xD or
// #xA, and nothing else — not U+000B, U+0085, U+00A0, U+2028 or the other
// characters unicode.IsSpace admits, which strings.Fields and
// strings.TrimSpace split and cut on. A byte b is S exactly when IsS(rune(b))
// is, since every S character is ASCII. Datatypes §4.3.6's whiteSpace =
// collapse, Structures §3.11.6.2 [6] whitespace and XPath 2.0 §A.2.4.1 white
// space are this set; callers split, trim and search on it through the strings
// package's Func variants.
//
// It depends on nothing but the standard library.
package xmlchar
