package strict

import (
	"fmt"
	"reflect"

	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsderr"
)

// booleanRejection is the message parseBoolean and boolEmitter's function
// give a lexical outside xs:boolean's lexical space, formatted with that
// lexical.
const booleanRejection = "%q is not in the lexical space of xs:boolean, which cvc-datatype-valid clause 2.1 requires it to be in"

// boolVal is a boolean value (§3.3.2). It is NOT ordered (ordered=false,
// §3.3.2.3): it defines no Cmp, so it structurally lacks value.Ordered.
type boolVal bool

// parseBoolean maps a boolean lexical to its value (f-booleanLexmap, §3.3.2.2).
// The lexical space is EXACTLY the four literals true/false/1/0
// (boolean-lexical-mapping) — no case or whitespace variants (whiteSpace is a
// fixed pre-lexical stage; " true" is simply not one of the four literals).
func parseBoolean(lexical string, _ value.Context) (value.Value, error) {
	switch lexical {
	case "true", "1":
		return boolVal(true), nil
	case "false", "0":
		return boolVal(false), nil
	}
	return nil, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, booleanRejection, lexical)
}

// boolEmitter is the [value.Emitter] of xs:boolean's Mapping: the function it
// emits is parseBoolean over a []byte, returning the bool its value holds.
type boolEmitter struct{}

// Emit answers ok only for target bool.
func (boolEmitter) Emit(target reflect.Type) (fn string, imports []string, ok bool) {
	if target != reflect.TypeFor[bool]() {
		return "", nil, false
	}
	return fmt.Sprintf(`func(lexical []byte) (bool, error) {
	// ruleDatatypeValid is Datatype Valid (Datatypes §4.1.4).
	const ruleDatatypeValid xsderr.Rule = %q
	switch string(lexical) {
	case "true", "1":
		return true, nil
	case "false", "0":
		return false, nil
	}
	return false, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, %q, lexical)
}`, ruleDatatypeValid, booleanRejection), []string{"github.com/kud360/goxsd8/xsderr"}, true
}

// EmitAppend answers ok only for target bool. The function it emits appends
// true or false, canonicalBoolean's form (f-booleanCanmap).
func (boolEmitter) EmitAppend(target reflect.Type) (fn string, imports []string, ok bool) {
	if target != reflect.TypeFor[bool]() {
		return "", nil, false
	}
	return `func(dst []byte, v bool) []byte {
	return strconv.AppendBool(dst, v)
}`, []string{"strconv"}, true
}

// canonicalBoolean is the Mapping.Canonical wrapper: it rejects a foreign value
// as an *xsderr.Error rather than panicking (warden guardrail).
func canonicalBoolean(v value.Value) (string, error) {
	b, ok := v.(boolVal)
	if !ok {
		return "", xsderr.New(ruleDatatypeValid, xsderr.Loc{},
			"boolean canonical: value of type %T is not a strict boolean", v)
	}
	return b.Canonical(), nil
}

// Canonical is always the word form true/false (f-booleanCanmap, §3.3.2.2),
// never 1/0.
func (b boolVal) Canonical() string {
	if bool(b) {
		return "true"
	}
	return "false"
}

// Eq is boolean equality (§2.2.2). A non-boolean argument is unequal.
func (b boolVal) Eq(other value.Value) bool {
	o, ok := other.(boolVal)
	if !ok {
		return false
	}
	return b == o
}

// Identical coincides with Eq for boolean: §2.2.2 gives boolean no special
// identity carve-out (unlike NaN or signed zero), so identity is exactly
// equality here (one encoding of that fact, STYLE D3).
func (b boolVal) Identical(other value.Value) bool { return b.Eq(other) }
