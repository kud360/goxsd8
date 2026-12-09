package xmlqname

// XMLNamespace is the namespace name the prefix xml is bound to by definition
// (Namespaces in XML §3 xmlReserved).
const XMLNamespace = "http://www.w3.org/XML/1998/namespace"

// XMLNSNamespace is the namespace name the prefix xmlns is bound to by
// definition (Namespaces in XML §3 xmlReserved).
const XMLNSNamespace = "http://www.w3.org/2000/xmlns/"

// Predeclared is the namespace name prefix is bound to with no declaration in
// scope, and true, for the prefix xml alone (package doc).
func Predeclared(prefix string) (space string, ok bool) {
	if prefix != "xml" {
		return "", false
	}
	return XMLNamespace, true
}

// Verdict is Reserved's answer for one namespace declaration (package doc).
// The zero value is invalid, and Reserved never returns it.
type Verdict uint8

// The Verdicts, each named for the xmlReserved case it answers.
const (
	// Admitted is a declaration xmlReserved does not forbid.
	Admitted Verdict = iota + 1
	// DeclaresXMLNS is a declaration of the prefix xmlns, whatever its value.
	DeclaresXMLNS
	// RebindsXML is the prefix xml bound to a name other than XMLNamespace.
	RebindsXML
	// BindsXMLNamespace is another prefix, or the default, bound to
	// XMLNamespace.
	BindsXMLNamespace
	// BindsXMLNSNamespace is another prefix, or the default, bound to
	// XMLNSNamespace.
	BindsXMLNSNamespace
)

// Reserved is the xmlReserved verdict on the declaration binding prefix, ""
// for the default, to space (package doc).
func Reserved(prefix, space string) Verdict {
	if prefix == "xmlns" {
		return DeclaresXMLNS
	}
	if own, ok := Predeclared(prefix); ok {
		if space == own {
			return Admitted
		}
		return RebindsXML
	}
	switch space {
	case XMLNamespace:
		return BindsXMLNamespace
	case XMLNSNamespace:
		return BindsXMLNSNamespace
	}
	return Admitted
}
