// Package xmlqname resolves a QName lexical against the namespace bindings in
// scope at an element, once for every library package that resolves an
// xsi:type: validate's walk (cvc-resolve-instance, §3.17.6.3) and
// validate/jsonsrc's "$type" member, which must name the type the walk will
// find, so that the members it classifies under that type are the ones the walk
// assesses, and codec, whose branch for an element of an abstract {type
// definition} is the member that element's xsi:type names; and for codec,
// which decodes an xs:QName or xs:NOTATION value into the expanded name it
// resolves to (Datatypes §3.3.18, §3.3.19) and holds the spelling Append
// writes for one to resolving back to it; for codegen, which resolves each
// member of an enumeration over xs:QName or xs:NOTATION to its expanded name
// at generation time, under the bindings in scope at its <enumeration>
// element; and for validate/jsonsrc, which resolves a prefixed member key to
// the expanded name of the element or attribute it names. It also holds
// Namespaces in XML §3's reserved prefixes and namespace names, "# Reserved
// prefixes" below, which parser/xmltree, internal/xmltok, value, xpath, codec
// and validate/jsonsrc read.
//
// # Contract
//
//	func Resolve(lexical string, lookup func(prefix string) (string, bool)) (space, local string, ok bool)
//
// Resolve collapses lexical (whiteSpace = collapse, which xs:QName fixes:
// Datatypes §3.3.18 and §4.3.6, over XML 1.0 [3] S only), splits it per the
// QName production of Namespaces in XML (docs/specs/md/xml-names.md [7]-[11])
// and resolves its prefix through lookup, the caller's bindings in scope at
// the element. It is false for an empty lexical, a colon structure no QName
// has — an empty prefix or local part, or a second colon — and a prefix lookup
// does not bind, each of which leaves the QName with no ·actual value·. An
// unprefixed lexical takes the namespace lookup gives the empty prefix, and an
// empty prefix lookup does not bind is the ·absent· namespace name, not a
// failure.
//
// The two halves are checked for emptiness and not against the NCName
// production: true does not make the lexical a QName, which is cvc-attribute
// clause 3's question for validate, decided through its backend. A name that is
// no NCName is the {name} of no component, so the component lookup a caller
// makes with the result turns it away as it turns away a well-formed name
// nothing declares.
//
// # Reserved prefixes
//
//	const XMLNamespace = "http://www.w3.org/XML/1998/namespace"
//	const XMLNSNamespace = "http://www.w3.org/2000/xmlns/"
//	func Predeclared(prefix string) (space string, ok bool)
//	func Reserved(prefix, space string) Verdict
//
// Namespaces in XML §3 xmlReserved binds the prefix xml to XMLNamespace by
// definition, declared or not, and the prefix xmlns to XMLNSNamespace, which
// no declaration may name. Predeclared answers the first: it is XMLNamespace
// and true for the prefix xml, and false for every other prefix, xmlns
// included, which binds nothing a lookup can answer. A caller asks it before
// its own bindings.
//
// Reserved is the xmlReserved verdict on one namespace declaration binding
// prefix to the namespace name space, prefix "" denoting the default
// declaration, as Resolve's lookup("") does. It is total over strings, checks
// neither half against the NCName production, and compares prefixes case
// sensitively: a prefix only beginning with x, m, l, in any case combination,
// is one processors "MUST NOT treat … as fatal errors", and Reserved admits it
// as it admits any other. In order: the prefix xmlns is DeclaresXMLNS whatever
// space is; the prefix xml is Admitted bound to XMLNamespace and RebindsXML
// bound to any other name, "" included; any other prefix, and the default, is
// BindsXMLNamespace or BindsXMLNSNamespace bound to that name, and Admitted
// otherwise. A prefix bound to "" is not a case of xmlReserved, so Reserved
// admits it; Namespaces in XML 1.0 forbids it by nsc-NoPrefixUndecl, which is
// the caller's to charge. Each caller formats its own charge or decline from
// the verdict.
//
// It depends on the standard library and internal/xmlchar (XML 1.0 [3] S)
// only.
package xmlqname
