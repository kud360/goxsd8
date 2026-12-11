package strict

import (
	"fmt"
	"reflect"

	"github.com/kud360/goxsd8/internal/xmlchar"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsderr"
)

// stringVal is a string value (§3.3.1). It is NOT ordered (ordered=false,
// §3.3.1.3): it defines no Cmp, so it structurally lacks value.Ordered.
type stringVal string

// parseString maps a string lexical to its value: f-stringLexmap is the
// identity on the lexical space (§3.3.1.2), so Parse transforms nothing and
// rejects only a lexical outside it, as New's xs:string bullet states.
func parseString(lexical string, _ value.Context) (value.Value, error) {
	if err := checkChars("string", lexical); err != nil {
		return nil, err
	}
	return stringVal(lexical), nil
}

// charRejection is the message checkChars and charsSource's function give a
// lexical holding a byte that starts no XML 1.0 Char, formatted with that
// lexical, the byte's offset and the type's local name.
const charRejection = "%q holds a byte at offset %d that starts no XML 1.0 Char, so it is not in the lexical space of xs:%s, which cvc-datatype-valid clause 2.1 requires it to be in"

// checkChars returns the cvc-datatype-valid clause 2.1 error for a lexical of
// xs:typ that is not UTF-8 of XML 1.0 [2] Char characters only, and nil for
// one that is.
func checkChars(typ, lexical string) error {
	i := xmlchar.IndexNonChar(lexical)
	if i < 0 {
		return nil
	}
	return xsderr.New(ruleDatatypeValid, xsderr.Loc{}, charRejection, lexical, i, typ)
}

// stringEmitter is the [value.Emitter] of xs:string's Mapping: the function it
// emits is parseString over a []byte, returning the string its value holds.
type stringEmitter struct{}

// Emit answers ok only for target string, with the function charsSource
// writes for xs:string. It keeps [value.Emitter]'s promise for target string:
// canonicalString is the identity.
func (stringEmitter) Emit(target reflect.Type) (fn string, imports []string, ok bool) {
	if target != reflect.TypeFor[string]() {
		return "", nil, false
	}
	return charsSource("string"), charsImports(), true
}

// EmitAppend answers ok false for every target: not every Go string is a
// value of xs:string (see [New]), so target string cannot keep
// [value.Emitter]'s promise for ok true.
func (stringEmitter) EmitAppend(reflect.Type) (fn string, imports []string, ok bool) {
	return "", nil, false
}

// charsSource returns the source of a function over a []byte that rejects a
// lexical of xs:typ as checkChars does, under its Rule and charRejection,
// through its own copy of internal/xmlchar's IsChar, since package codegen
// emits no fast function importing an internal package, and returns every
// other lexical unchanged as a string. Its imports are charsImports'.
func charsSource(typ string) string {
	return fmt.Sprintf(`func(lexical []byte) (string, error) {
	// ruleDatatypeValid is Datatype Valid (Datatypes §4.1.4).
	const ruleDatatypeValid xsderr.Rule = %q
	for i := 0; i < len(lexical); {
		r, size := utf8.DecodeRune(lexical[i:])
		// Each character must be an XML 1.0 [2] Char.
		if r == utf8.RuneError && size == 1 || !(r == 0x9 || r == 0xA || r == 0xD || r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 && r <= 0x10FFFF) {
			return "", xsderr.New(ruleDatatypeValid, xsderr.Loc{}, %q, lexical, i, %q)
		}
		i += size
	}
	return string(lexical), nil
}`, ruleDatatypeValid, charRejection, typ)
}

// charsImports returns the import paths charsSource's function uses, a new
// slice each call, so no caller can edit another's.
func charsImports() []string {
	return []string{"github.com/kud360/goxsd8/xsderr", "unicode/utf8"}
}

// canonicalString is the Mapping.Canonical wrapper: it rejects a foreign value
// as an *xsderr.Error rather than panicking (warden guardrail). It never fails
// for a string value — the canonical mapping is the identity.
func canonicalString(v value.Value) (string, error) {
	s, ok := v.(stringVal)
	if !ok {
		return "", xsderr.New(ruleDatatypeValid, xsderr.Loc{},
			"string canonical: value of type %T is not a strict string", v)
	}
	return s.Canonical(), nil
}

// Canonical is the identity (f-stringCanmap, §3.3.1.2).
func (s stringVal) Canonical() string { return string(s) }

// Eq is codepoint identity (sec-vs-string, §2.2.2: "Equality for string is
// identity. No order is prescribed."). A non-string argument is unequal.
func (s stringVal) Eq(other value.Value) bool {
	o, ok := other.(stringVal)
	if !ok {
		return false
	}
	return s == o
}

// Len is the length the length/minLength/maxLength facets measure (§4.3.1–3):
// the number of characters, i.e. Unicode codepoints, not bytes.
func (s stringVal) Len() int { return len([]rune(string(s))) }
