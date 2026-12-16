package strict

import (
	"slices"
	"testing"
	"unicode/utf8"
)

// TestNCNameClassesMatchNCNameRE holds ncNameClasses, the ranges
// qnameEmitter's function tests, to ncNameRE over every code point: a rune
// is in the start class exactly where ncNameRE matches it alone, and in the
// name class exactly where ncNameRE matches it after the start character
// "a". A surrogate, which no string holds, is skipped.
func TestNCNameClassesMatchNCNameRE(t *testing.T) {
	in := func(class []rune, r rune) bool {
		for i := 0; i+1 < len(class); i += 2 {
			if r >= class[i] && r <= class[i+1] {
				return true
			}
		}
		return false
	}
	var mismatched []rune
	for r := rune(0); r <= utf8.MaxRune; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		if in(ncNameClasses[0], r) != ncNameRE.MatchString(string(r)) || in(ncNameClasses[1], r) != ncNameRE.MatchString("a"+string(r)) {
			mismatched = append(mismatched, r)
		}
	}
	if len(mismatched) > 0 {
		t.Errorf("ncNameClasses and ncNameRE disagree on %d code points, the first %U", len(mismatched), slices.Min(mismatched))
	}
}
