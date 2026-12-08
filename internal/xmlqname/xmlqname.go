package xmlqname

import (
	"strings"

	"github.com/kud360/goxsd8/internal/xmlchar"
)

// Resolve is the namespace name and local part lexical denotes with lookup's
// bindings in scope, and false where it denotes none (package doc).
func Resolve(lexical string, lookup func(prefix string) (string, bool)) (space, local string, ok bool) {
	collapsed := strings.Join(strings.FieldsFunc(lexical, xmlchar.IsS), " ")
	prefix, local, prefixed := strings.Cut(collapsed, ":")
	if !prefixed {
		if collapsed == "" {
			return "", "", false
		}
		space, _ := lookup("")
		return space, collapsed, true
	}
	if prefix == "" || local == "" || strings.Contains(local, ":") {
		return "", "", false
	}
	space, bound := lookup(prefix)
	if !bound {
		return "", "", false
	}
	return space, local, true
}
