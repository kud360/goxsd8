package xmltree

import (
	"strings"
	"unicode/utf8"

	"github.com/kud360/goxsd8/xsderr"
)

// XMLNamespaceURI is the namespace name permanently bound to the reserved
// prefix "xml". This binding is fixed by Namespaces in XML and needs no
// xmlns:xml declaration to resolve; it is generic-XML knowledge, not an
// XSD-layer fact, so it lives in this leaf (unlike the XMLSchema /
// XMLSchema-instance URIs, which belong to the xsd/parser packages). It is
// exported for parser, which recognizes xml:base attributes by matching
// Name{Space: XMLNamespaceURI, Local: "base"} rather than duplicating the URI,
// and for codec, whose Append spells a QName value in it under the prefix xml.
const XMLNamespaceURI = "http://www.w3.org/XML/1998/namespace"

// xmlnsPrefix and xmlPrefix are the two reserved prefixes. "xmlns" may only
// introduce namespace declarations, never qualify an element or attribute
// name; "xml" is implicitly bound to XMLNamespaceURI.
const (
	xmlnsPrefix = "xmlns"
	xmlPrefix   = "xml"
)

// xmlnsNamespaceURI is the namespace name the prefix xmlns is bound to by
// definition (Namespaces in XML §3 xmlReserved).
const xmlnsNamespaceURI = "http://www.w3.org/2000/xmlns/"

// Name is a namespace-resolved element or attribute name: the (namespace
// name, local name) pair that Datatypes §3.3.18 QName defines as the value
// of a qualified name. Space is the namespace URI the prefix resolved to in
// the scope where the name occurred, or "" for a name in no namespace.
//
// Name is a comparable value; the zero Name is a name in no namespace with
// an empty local part.
type Name struct {
	space string
	local string
}

// Space returns the namespace URI of the name, or "" when the name is in no
// namespace (an unprefixed element under no default namespace, or any
// unprefixed attribute).
func (n Name) Space() string { return n.space }

// Local returns the local part of the name — the part after the prefix.
func (n Name) Local() string { return n.local }

// colonFault returns the fault of name, a [5] Name that what describes, at
// loc, when it holds a colon, and nil when it holds none. Namespaces in XML §7
// requires every token XML 1.0 requires to match Name, other than an element
// or attribute name, a QName position, to match [4] NCName: "No entity names,
// processing instruction targets, or notation names contain any colons", and
// §8 requires a conforming processor to report its violation. The package
// doc's "Namespace-scoped" contract states where each is located.
func colonFault(loc xsderr.Loc, what, name string) error {
	if !strings.Contains(name, ":") {
		return nil
	}
	return xsderr.New(xsderr.RuleXMLWellFormed, loc, "%s %q holds a colon, but Namespaces in XML §7 requires every entity name, processing instruction target and notation name to be a [4] NCName", what, name)
}

// refusedReference returns the index in src of the '&' of the entity
// reference, '&' Name ';' (XML 1.0 [68] EntityRef), whose ';' ends src, and
// its Name, or reports false when src ends in none. src is the source a
// decoder read of one token before it failed, in character data or a start
// tag: a decoder refuses a reference to every name no recorded declaration
// names (see Reader.entities) right after its ';', and a name with a colon is
// never recorded, every declaration of one the reader reads being charged
// (colonFault), so this is where a reference to one is found. A comment,
// CDATA section, processing instruction or directive holds no reference a
// decoder resolves, and is not read; an end tag fails at its first byte that
// is no part of one, before any ';' after a '&'. A name holding an ill-formed
// UTF-8 sequence, which isName reads as U+FFFD, is no Name the decoder read.
func refusedReference(src string) (amp int, name string, ok bool) {
	if strings.HasPrefix(src, "<!") || strings.HasPrefix(src, "<?") {
		return 0, "", false
	}
	amp = strings.LastIndexByte(src, '&')
	name, closed := strings.CutSuffix(src[amp+1:], ";")
	if amp < 0 || !closed || !utf8.ValidString(name) || !isName(name) {
		return 0, "", false
	}
	return amp, name, true
}
