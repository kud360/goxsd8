package xmlqname

import "testing"

// TestResolve pins each outcome the package doc names: the collapse, the
// unprefixed arm with and without a binding of the empty prefix, the three
// colon structures no QName has, and an unbound prefix.
func TestResolve(t *testing.T) {
	bound := func(p string) (string, bool) {
		switch p {
		case "":
			return "urn:d", true
		case "t":
			return "urn:t", true
		}
		return "", false
	}
	unboundDefault := func(p string) (string, bool) {
		if p == "" {
			return "", false
		}
		return bound(p)
	}
	for _, tc := range []struct {
		why, lexical string
		lookup       func(string) (string, bool)
		space, local string
		ok           bool
	}{
		{"prefixed", "t:x", bound, "urn:t", "x", true},
		{"collapsed", " \t\r\nt:x\n ", bound, "urn:t", "x", true},
		{"vertical tab is no white space", "\vt:x", bound, "", "", false},
		{"unprefixed takes the empty prefix's binding", "x", bound, "urn:d", "x", true},
		{"unprefixed with no default namespace is absent, not unresolved", "x", unboundDefault, "", "x", true},
		{"empty", " ", bound, "", "", false},
		{"empty prefix", ":x", bound, "", "", false},
		{"empty local part", "t:", bound, "", "", false},
		{"second colon", "t:x:y", bound, "", "", false},
		{"unbound prefix", "u:x", bound, "", "", false},
	} {
		space, local, ok := Resolve(tc.lexical, tc.lookup)
		if space != tc.space || local != tc.local || ok != tc.ok {
			t.Errorf("%s: Resolve(%q) = %q, %q, %v; want %q, %q, %v", tc.why, tc.lexical, space, local, ok, tc.space, tc.local, tc.ok)
		}
	}
}

// TestPredeclared pins the package doc's "# Reserved prefixes": xml alone is
// bound with no declaration; xmlns and the default are not.
func TestPredeclared(t *testing.T) {
	for _, tc := range []struct {
		prefix, space string
		ok            bool
	}{
		{"xml", XMLNamespace, true},
		{"xmlns", "", false},
		{"", "", false},
		{"XML", "", false},
	} {
		space, ok := Predeclared(tc.prefix)
		if space != tc.space || ok != tc.ok {
			t.Errorf("Predeclared(%q) = %q, %v; want %q, %v", tc.prefix, space, ok, tc.space, tc.ok)
		}
	}
}

// TestReserved pins one row per xmlReserved case Reserved charges, and the
// guards it admits: xml bound to its own name, which MAY be declared, an
// ordinary binding, the default bound to "" and a prefix bound to "", neither
// an xmlReserved case, and prefixes only beginning with x, m, l, which
// processors MUST NOT treat as fatal errors.
func TestReserved(t *testing.T) {
	for _, tc := range []struct {
		prefix, space string
		want          Verdict
	}{
		{"xmlns", "urn:x", DeclaresXMLNS},
		{"xmlns", XMLNSNamespace, DeclaresXMLNS},
		{"xmlns", XMLNamespace, DeclaresXMLNS},
		{"xml", "urn:x", RebindsXML},
		{"xml", "", RebindsXML},
		{"xml", XMLNSNamespace, RebindsXML},
		{"p", XMLNamespace, BindsXMLNamespace},
		{"p", XMLNSNamespace, BindsXMLNSNamespace},
		{"", XMLNamespace, BindsXMLNamespace},
		{"", XMLNSNamespace, BindsXMLNSNamespace},
		{"xml", XMLNamespace, Admitted},
		{"p", "urn:x", Admitted},
		{"", "", Admitted},
		{"", "urn:x", Admitted},
		{"p", "", Admitted},
		{"xmlfoo", "urn:x", Admitted},
		{"XML", "urn:x", Admitted},
		{"XMLNS", "urn:x", Admitted},
		{"XML", XMLNamespace, BindsXMLNamespace},
	} {
		if got := Reserved(tc.prefix, tc.space); got != tc.want {
			t.Errorf("Reserved(%q, %q) = %d, want %d", tc.prefix, tc.space, got, tc.want)
		}
	}
}
