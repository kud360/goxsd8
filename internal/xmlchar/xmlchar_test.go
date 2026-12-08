package xmlchar

import "testing"

// TestIsChar probes XML 1.0 [2] Char on each side of every alternative's
// bounds.
func TestIsChar(t *testing.T) {
	for _, tc := range []struct {
		r    rune
		want bool
	}{
		{-1, false},
		{0x0, false},
		{0x8, false},
		{0x9, true},
		{0xA, true},
		{0xB, false},
		{0xC, false},
		{0xD, true},
		{0xE, false},
		{0x1F, false},
		{0x20, true},
		{0xD7FF, true},
		{0xD800, false},
		{0xDFFF, false},
		{0xE000, true},
		{0xFFFD, true},
		{0xFFFE, false},
		{0xFFFF, false},
		{0x10000, true},
		{0x10FFFF, true},
		{0x110000, false},
	} {
		if got := IsChar(tc.r); got != tc.want {
			t.Errorf("IsChar(%#x) = %v, want %v", tc.r, got, tc.want)
		}
	}
}

// TestIsS pins XML 1.0 [3] S as its four characters, and as none of the
// characters unicode.IsSpace adds to them: U+000B, U+0085, U+00A0 and U+2028.
func TestIsS(t *testing.T) {
	for _, tc := range []struct {
		r    rune
		want bool
	}{
		{0x20, true},
		{0x9, true},
		{0xD, true},
		{0xA, true},
		{0xB, false},
		{0xC, false},
		{0x85, false},
		{0xA0, false},
		{0x2028, false},
		{0x1680, false},
		{0x0, false},
		{'a', false},
	} {
		if got := IsS(tc.r); got != tc.want {
			t.Errorf("IsS(%#x) = %v, want %v", tc.r, got, tc.want)
		}
	}
}

// TestIsSByte pins the package doc's byte reading: of the 256 bytes, IsS
// admits rune(b) for exactly the four S characters, so no byte at or above
// 0x80, a part of a multi-byte character, reads as S.
func TestIsSByte(t *testing.T) {
	var got []byte
	for b := range 256 {
		if IsS(rune(b)) {
			got = append(got, byte(b))
		}
	}
	if string(got) != "\t\n\r " {
		t.Errorf("bytes b with IsS(rune(b)) = %q, want %q", got, "\t\n\r ")
	}
}

// TestIndexNonChar pins IndexNonChar on each side of the invalid-byte and
// literal-U+FFFD split, and on Chars an over-narrow reading would reject.
func TestIndexNonChar(t *testing.T) {
	for _, tc := range []struct {
		name string
		s    string
		want int
	}{
		{"empty", "", -1},
		{"TAB LF CR", "a\t\n\rb", -1},
		{"supplementary plane", "x\U0001D11Ey", -1},
		{"literal U+FFFD", "a�b", -1},
		{"U+0000", "a\x00b", 1},
		{"invalid UTF-8", "a\xffb", 1},
		{"U+FFFE after a two-byte character", "é￾", 2},
		{"surrogate bytes", "ab\xed\xa0\x80", 2},
	} {
		if got := IndexNonChar(tc.s); got != tc.want {
			t.Errorf("%s: IndexNonChar(%q) = %d, want %d", tc.name, tc.s, got, tc.want)
		}
	}
}
