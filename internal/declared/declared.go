package declared

import (
	"fmt"

	"github.com/kud360/goxsd8/xsd"
)

// Clause is the clause the package doc's Contract states.
func Clause(name xsd.QName, decls []xsd.ElementDeclaration) string {
	if len(decls) == 0 {
		return "(and the schema declares none)"
	}
	names := make([]string, 0, len(decls))
	for _, d := range decls {
		if d.Name().Local == name.Local {
			names = append(names, d.Name().Display())
		}
	}
	for _, d := range decls {
		if d.Name().Local != name.Local {
			names = append(names, d.Name().Display())
		}
	}
	const shown = 3
	if len(names) > shown {
		return fmt.Sprintf("(the schema declares %s, %s, %s and %d more)", names[0], names[1], names[2], len(names)-shown)
	}
	switch len(names) {
	case 1:
		return "(the schema declares " + names[0] + ")"
	case 2:
		return "(the schema declares " + names[0] + " and " + names[1] + ")"
	}
	return "(the schema declares " + names[0] + ", " + names[1] + " and " + names[2] + ")"
}
