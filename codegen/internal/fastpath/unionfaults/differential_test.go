package unionfaults

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
)

// boolFunction is the bool function of faultingEmitter, the one Generate
// wrote this package's parseBoolOrString from: a plain error, a conversion
// fault the value.Emitter contract admits, on each lexical xs:boolean's Parse
// accepts once collapsed, and an *xsderr.Error, a rejection, on every other.
const boolFunction = "func(lexical []byte) (bool, error) {\n\tswitch string(lexical) {\n\tcase \"true\", \"false\", \"1\", \"0\":\n\t\treturn false, errors.New(\"no bool reads maybe\")\n\t}\n\t// ruleDatatypeValid is Datatype Valid (Datatypes §4.1.4).\n\tconst ruleDatatypeValid xsderr.Rule = \"cvc-datatype-valid\"\n\treturn false, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, \"%q is no boolean\", lexical)\n}"

// faultingEmitter's Emit answers bool alone, with boolFunction, and its
// EmitAppend answers ok false for every target.
type faultingEmitter struct{}

func (faultingEmitter) Emit(t reflect.Type) (string, []string, bool) {
	if t != reflect.TypeFor[bool]() {
		return "", nil, false
	}
	return boolFunction, []string{"errors", "github.com/kud360/goxsd8/xsderr"}, true
}

func (faultingEmitter) EmitAppend(reflect.Type) (string, []string, bool) {
	return "", nil, false
}

// faultingBoolean is a value.Backend mapping xs:boolean alone, with strict's
// Parse, a Canonical rendering every value "maybe", and faultingEmitter.
type faultingBoolean struct{}

func (faultingBoolean) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if typ != (xsd.QName{Space: xsd.XMLSchemaNS, Local: "boolean"}) {
		return value.Mapping{}, false
	}
	m, _ := strict.New().Mapping(typ)
	m.Canonical = func(value.Value) (string, error) { return "maybe", nil }
	m.Emitter = faultingEmitter{}
	return m, true
}

// backend is the Backend Generate wrote this package under, the one
// codegen's fast_test.go names faultingBool: strict, but for xs:boolean as
// faultingBoolean maps it. codec.Decode under it parses a boolean literal and
// then fails to convert its canonical form "maybe" to a bool, a plain error,
// as parseBoolOrString fails on the same literal.
func backend() value.Backend {
	return value.Override(strict.New(), faultingBoolean{})
}

// parseSchema parses this package's unionfaults.xsd on backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("unionfaults.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(backend()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// document is the one-element boolOrString document holding lexical as its
// content, each character escaped, so that the element's character content
// is lexical itself.
func document(t testing.TB, lexical string) []byte {
	t.Helper()
	var b bytes.Buffer
	b.WriteString(`<boolOrString xmlns="urn:unionfaults">`)
	if err := xml.EscapeText(&b, []byte(lexical)); err != nil {
		t.Fatal(err)
	}
	b.WriteString(`</boolOrString>`)
	return b.Bytes()
}

// codecOutcome names err, codec.Decode's error: "" for none, the Rule of its
// first violation for a charged instance, conversionFault for an error that
// is no verdict but codec's conversion fault, and the text of any other.
func codecOutcome(err error) string {
	violations := codec.ViolationsOf(err)
	switch {
	case err == nil:
		return ""
	case len(violations) > 0:
		return string(violations[0].Rule)
	}
	if strings.Contains(err.Error(), "the conversion to the Go type failed") {
		return conversionFault
	}
	return err.Error()
}

// conversionFault is the outcome of a codec.Decode whose conversion of an
// accepted value to its Go type failed: no verdict on the instance, but a
// fault of the backend.
const conversionFault = "conversion fault"

// branches gives BoolOrStringUnion's variants in basic-member order, as the
// package doc of codegen states codec.Decode needs.
var branches = codec.WithBranches[BoolOrStringUnion](BoolOrStringUnionBoolean(false), BoolOrStringUnionString(""))

// check holds DecodeBoolOrString to codec.Decode under backend on doc: a nil
// error of DecodeBoolOrString must come with a value reflect.DeepEqual to the
// one codec.Decode returns, with a nil error, and any other error must wrap
// errors.ErrUnsupported and come with the zero value. It returns the value
// DecodeBoolOrString decides, as %T and %v print it, "" where it decides
// nothing, and codecOutcome of codec.Decode's error.
func check(t testing.TB, schema *xsd.Schema, doc []byte) (got, outcome string) {
	t.Helper()
	v, err := DecodeBoolOrString(doc)
	want, cerr := codec.Decode[BoolOrString](schema, backend(), doc, branches)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || v != nil {
			t.Errorf("%s: DecodeBoolOrString returns (%#v, %v), want its zero value and an error wrapping errors.ErrUnsupported", doc, v, err)
		}
		return "", codecOutcome(cerr)
	}
	if cerr != nil || !reflect.DeepEqual(v, *want) {
		t.Errorf("%s: DecodeBoolOrString decides %#v, codec.Decode gives (%v, %v)", doc, v, want, cerr)
	}
	return strings.TrimPrefix(fmt.Sprintf("%T %q", v, fmt.Sprint(v)), "unionfaults."), codecOutcome(cerr)
}

// rows are the contents DecodeBoolOrString is held to: codec, codecOutcome of
// codec.Decode's error on it, and want, check's value, "" where
// DecodeBoolOrString leaves the document undecided.
var rows = []struct{ content, codec, want string }{
	// The boolean variant's chain fails on true with a plain error, a
	// conversion fault and no rejection, as codec.Decode fails to convert
	// "maybe": a decoder taking it for a rejection tries xs:string, which
	// accepts it, and decides what codec.Decode gives no verdict on.
	{"true", conversionFault, ""},
	{"0", conversionFault, ""},
	{" false ", conversionFault, ""},
	// The boolean chain rejects abc with an *xsderr.Error, so xs:string is
	// tried, as codec.Decode tries it.
	{"abc", "", `BoolOrStringUnionString "abc"`},
	{"maybe", "", `BoolOrStringUnionString "maybe"`},
}

// TestDecode holds DecodeBoolOrString to codec.Decode under backend over
// rows: each row's codec outcome is codec.Decode's, and DecodeBoolOrString
// decides the row's value, or leaves it undecided, as the row says.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, r := range rows {
		got, outcome := check(t, schema, document(t, r.content))
		if outcome != r.codec {
			t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", r.content, outcome, r.codec)
		}
		if got != r.want {
			t.Errorf("%q: DecodeBoolOrString decides %q, the row says %q", r.content, got, r.want)
		}
	}
}

// seeds are lexicals DecodeBoolOrString is held to codec.Decode on beside
// rows: xs:boolean's lexicals spaced and cased, white space and the empty
// literal.
var seeds = []string{"", " ", "1", " 1", "false", "\ttrue\n", "TRUE", "True", "2", "t r u e", "\u00a0true"}

// TestDifferential holds DecodeBoolOrString to codec.Decode under backend
// over every row's content and every seed.
func TestDifferential(t *testing.T) {
	schema := parseSchema(t)
	for _, r := range rows {
		check(t, schema, document(t, r.content))
	}
	for _, lexical := range seeds {
		check(t, schema, document(t, lexical))
	}
}
