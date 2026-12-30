package unionfaults

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsd"
)

// faultingEmitter's Emit answers for bool, float64 and int32 alone, with the
// function Emitter writes but that it returns a plain error, a conversion fault
// the value.Emitter contract admits, for each value v the Go condition on is true
// of; its EmitAppend answers ok false for every target.
type faultingEmitter struct {
	value.Emitter
	on string
}

func (e faultingEmitter) Emit(target reflect.Type) (string, []string, bool) {
	fn, imports, ok := e.Emitter.Emit(target)
	if !ok || !slices.Contains([]reflect.Type{reflect.TypeFor[bool](), reflect.TypeFor[float64](), reflect.TypeFor[int32]()}, target) {
		return "", nil, false
	}
	return fmt.Sprintf("func(lexical []byte) (%[1]s, error) {\n\tv, err := %[2]s(lexical)\n\tif err == nil && %[3]s {\n\t\treturn v, errors.New(\"no %[1]s reads maybe\")\n\t}\n\treturn v, err\n}", target, fn, e.on), append(imports, "errors"), true
}

func (faultingEmitter) EmitAppend(reflect.Type) (string, []string, bool) {
	return "", nil, false
}

// faultingMapping is a value.Backend mapping the builtin local alone, with
// strict's Parse, a Canonical rendering "maybe" each value whose canonical form
// is one of forms, and a faultingEmitter on those values.
type faultingMapping struct {
	local, on string
	forms     []string
}

func (f faultingMapping) Mapping(typ xsd.QName) (value.Mapping, bool) {
	if typ != (xsd.QName{Space: xsd.XMLSchemaNS, Local: f.local}) {
		return value.Mapping{}, false
	}
	m, _ := strict.New().Mapping(typ)
	canonical := m.Canonical
	m.Canonical = func(v value.Value) (string, error) {
		form, err := canonical(v)
		if slices.Contains(f.forms, form) {
			return "maybe", err
		}
		return form, err
	}
	m.Emitter = faultingEmitter{m.Emitter, f.on}
	return m, true
}

// backend is the Backend Generate wrote this package under, the one
// codegen's fast_test.go names faulting: strict, but for xs:boolean, whose
// every value faults, and xs:double and xs:decimal, whose 3 does, xs:decimal's
// mapping governing xs:int. codec.Decode under it parses a boolean literal and
// then fails to convert its canonical form "maybe" to a bool, a plain error,
// as parseBoolOrString fails on the same literal.
func backend() value.Backend {
	b := strict.New()
	for _, f := range []faultingMapping{
		{"boolean", "true", []string{"true", "false"}},
		{"double", "v == 3", []string{"3.0E0"}},
		{"decimal", "v == 3", []string{"3"}},
	} {
		b = value.Override(b, f)
	}
	return b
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

// branches gives BoolOrStringUnion's variants in basic-member order, and the
// branches of each other sealed interface, as the package doc of codegen states
// codec.Decode needs.
var branches = []codec.Option{
	codec.WithBranches[BoolOrStringUnion](BoolOrStringUnionBoolean(false), BoolOrStringUnionString("")),
	codec.WithBranches[Bool](BoolAlt{}, BoolBase{}),
	codec.WithBranches[Notbool](NotboolAlt{}, NotboolBase{}),
	codec.WithBranches[Strictbool](StrictboolAlt{}, StrictboolBase{}),
	codec.WithBranches[Notboth](NotbothAlt{}, NotbothBase{}),
	codec.WithBranches[Both](BothAlt{}, BothBase{}),
	codec.WithBranches[Either](EitherAlt{}, EitherBase{}),
	codec.WithBranches[Double](DoubleAlt{}, DoubleBase{}),
	codec.WithBranches[Int](IntAlt{}, IntBase{}),
	codec.WithBranches[Ints](IntsAlt{}, IntsBase{}),
	codec.WithBranches[First](FirstAlt{}, FirstOther{}, FirstBase{}),
	codec.WithBranches[Second](SecondAlt{}, SecondOther{}, SecondBase{}),
	codec.WithBranches[TestsChoice](TestsChoiceBool{}, TestsChoiceNotbool{}, TestsChoiceStrictbool{}, TestsChoiceNotboth{}, TestsChoiceBoth{}, TestsChoiceEither{}, TestsChoiceDouble{}, TestsChoiceInt{}, TestsChoiceInts{}, TestsChoiceFirst{}, TestsChoiceSecond{}),
}

// checkEntry holds decode, the entry DecodeT, to codec.Decode under backend on
// doc: a nil error of decode must come with a value reflect.DeepEqual to the
// one codec.Decode returns, with a nil error, and any other error must wrap
// errors.ErrUnsupported and come with the zero value. It returns the value
// decode returns and whether it decides doc, and codec.Decode's results.
func checkEntry[T any](t testing.TB, schema *xsd.Schema, decode func([]byte) (T, error), doc []byte) (got T, decided bool, want *T, cerr error) {
	t.Helper()
	got, err := decode(doc)
	want, cerr = codec.Decode[T](schema, backend(), doc, branches...)
	if err != nil {
		var zero T
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
			t.Errorf("%s: the entry of %T returns (%#v, %v), want its zero value and an error wrapping errors.ErrUnsupported", doc, want, got, err)
		}
		return got, false, want, cerr
	}
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%s: the entry of %T decides %#v, codec.Decode gives (%#v, %v)", doc, want, got, want, cerr)
	}
	return got, true, want, cerr
}

// check is checkEntry of DecodeBoolOrString. It returns the value
// DecodeBoolOrString decides, as %T and %v print it, "" where it decides
// nothing, and codecOutcome of codec.Decode's error.
func check(t testing.TB, schema *xsd.Schema, doc []byte) (got, outcome string) {
	t.Helper()
	v, decided, _, cerr := checkEntry(t, schema, DecodeBoolOrString, doc)
	if !decided {
		return "", codecOutcome(cerr)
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

// checkSelection is checkEntry of the entry of an element whose {test}s cast. It
// returns whether the entry decides doc, and codec.Decode's value as %#v prints
// it, which names the branch struct of the type selected.
func checkSelection[T any](decode func([]byte) (T, error)) selectionCheck {
	return func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		t.Helper()
		_, decided, want, cerr := checkEntry(t, schema, decode, doc)
		if cerr != nil {
			t.Fatalf("%s: codec.Decode: %v", doc, cerr)
		}
		return decided, fmt.Sprintf("%#v", *want)
	}
}

// selectionCheck is what checkSelection returns.
type selectionCheck func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, selected string)

// tables are the elements of unionfaults.xsd whose {test}s cast, by their local
// names, each with its checkSelection.
var tables = map[string]selectionCheck{
	"bool":       checkSelection(DecodeBool),
	"notbool":    checkSelection(DecodeNotbool),
	"strictbool": checkSelection(DecodeStrictbool),
	"notboth":    checkSelection(DecodeNotboth),
	"both":       checkSelection(DecodeBoth),
	"either":     checkSelection(DecodeEither),
	"double":     checkSelection(DecodeDouble),
	"int":        checkSelection(DecodeInt),
	"ints":       checkSelection(DecodeInts),
	"first":      checkSelection(DecodeFirst),
	"second":     checkSelection(DecodeSecond),
}

// tableDocuments are the documents of the element local carrying attrs: it as the
// document element, and as a particle of tests.
func tableDocuments(local, attrs string) (root, particle []byte) {
	const ns = ` xmlns="urn:unionfaults"`
	return []byte(`<` + local + ns + ` ` + attrs + `/>`), []byte(`<tests` + ns + `><` + local + ` ` + attrs + `/></tests>`)
}

// tableRows are attributes the elements of tables are held to codec.Decode on:
// selects, the branch struct codec.Decode's value holds, and decided, whether the
// entry decides the element. An undecided row is one where a cast of a
// {test} that is not true meets a conversion fault.
var tableRows = []struct {
	local, attrs, selects string
	decided               bool
}{
	{"bool", `b="true"`, "BoolAlt", false},
	{"bool", `b="1"`, "BoolAlt", false},
	{"bool", `b="0"`, "BoolBase", false},
	{"bool", `b=" true "`, "BoolAlt", false},
	{"notbool", `b="0"`, "NotboolAlt", false},
	{"notbool", `b="1"`, "NotboolBase", false},
	// A lexical outside the target's lexical space raises an error, and so does
	// an absent attribute where the cast has no ?, with no call of the function.
	{"bool", `b="x"`, "BoolBase", true},
	{"bool", `b=""`, "BoolBase", true},
	{"notbool", `b="x"`, "NotboolBase", true},
	{"strictbool", ``, "StrictboolBase", true},
	{"strictbool", `b="1"`, "StrictboolAlt", false},
	{"bool", ``, "BoolBase", true},
	{"notbool", ``, "NotboolAlt", true},
	// An operand that makes the {test} true decides it beside the fault of
	// another, whichever is written first; one that leaves it to the fault does
	// not.
	{"notboth", `a="true"`, "NotbothAlt", true},
	{"notboth", `b="true"`, "NotbothAlt", true},
	{"notboth", `a="true" b="true"`, "NotbothBase", false},
	{"either", `a="x" b="true"`, "EitherAlt", true},
	{"either", `b="true"`, "EitherAlt", false},
	{"both", `a="x" b="true"`, "BothAlt", false},
	// Only the lexical 3 of xs:double's mapping, and of xs:decimal's, faults.
	{"double", `b="3"`, "DoubleAlt", false},
	{"double", `b="2"`, "DoubleAlt", true},
	{"double", `b="x"`, "DoubleBase", true},
	{"int", `b="3"`, "IntAlt", false},
	{"int", `b="2"`, "IntAlt", true},
	// The xs:int chain charges the bound this value fails, so the cast raises.
	{"int", `b="99999999999"`, "IntBase", true},
	// Either cast of a pair may fault, alone or beside the other.
	{"ints", `a="3" b="3"`, "IntsAlt", false},
	{"ints", `a="3" b="4"`, "IntsBase", false},
	{"ints", `a="4" b="3"`, "IntsBase", false},
	{"ints", `a="4" b="4"`, "IntsAlt", true},
	{"ints", `a="4" b="99999999999"`, "IntsBase", true},
	// The fault of one alternative's {test} is not passed over for the next
	// alternative, and one that is true leaves those behind it unread.
	{"first", `a="x" b="true"`, "FirstAlt", false},
	{"first", `a="x" b="x"`, "FirstOther", true},
	{"second", `a="y" b="true"`, "SecondAlt", true},
	{"second", `a="x" b="true"`, "SecondOther", false},
	{"second", `a="x" b="x"`, "SecondBase", true},
}

// TestDecodeTables holds each element of tables to codec.Decode under backend
// over tableRows, at the document element and as a particle: codec.Decode selects
// the row's branch, and the entry decides the element or leaves it undecided, as
// the row says.
func TestDecodeTables(t *testing.T) {
	schema := parseSchema(t)
	particle := checkSelection(DecodeTests)
	for _, r := range tableRows {
		root, child := tableDocuments(r.local, r.attrs)
		for _, at := range []struct {
			doc   []byte
			check selectionCheck
		}{{root, tables[r.local]}, {child, particle}} {
			decided, got := at.check(t, schema, at.doc)
			if !strings.Contains(got, "unionfaults."+r.selects+"{") {
				t.Errorf("%s: codec.Decode gives %s, the row says %s", at.doc, got, r.selects)
			}
			if decided != r.decided {
				t.Errorf("%s: decided: %t, the row says %t", at.doc, decided, r.decided)
			}
		}
	}
}

// TestDecodeTablesCrossed holds each element of tables to codec.Decode under
// backend, at the document element and as a particle, over every pair of an a and
// a b, each absent or of one of the values below: none is decided otherwise than
// codec.Decode decides it.
func TestDecodeTablesCrossed(t *testing.T) {
	schema := parseSchema(t)
	particle := checkSelection(DecodeTests)
	attributes := func(name string) []string {
		of := []string{""}
		for _, v := range []string{"", " ", "x", "y", "true", " false ", "0", "1", "2", "3", " 3.0 ", "03", "-3", "NaN", "99999999999"} {
			of = append(of, name+`="`+v+`"`)
		}
		return of
	}
	documents, undecided := 0, 0
	for _, local := range slices.Sorted(maps.Keys(tables)) {
		for _, a := range attributes("a") {
			for _, b := range attributes("b") {
				root, child := tableDocuments(local, a+" "+b)
				atRoot, _ := tables[local](t, schema, root)
				asChild, _ := particle(t, schema, child)
				if atRoot != asChild {
					t.Errorf("%s: decided at the document element: %t, as a particle: %t", root, atRoot, asChild)
				}
				documents += 2
				if !atRoot {
					undecided += 2
				}
			}
		}
	}
	t.Logf("%d of %d documents undecided", undecided, documents)
}
