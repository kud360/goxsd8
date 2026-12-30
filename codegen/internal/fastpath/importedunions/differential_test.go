package importedunions

import (
	"errors"
	"math/big"
	"reflect"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/codegen/internal/fastpath/sharedunions"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
)

// parseSchema parses this package's importedunions.xsd on strict's backend.
func parseSchema(t *testing.T) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("importedunions.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// The variants of each union, in basic-member order, by the owner's names;
// importedunions' own names for them are aliases.
var (
	ibBranches = codec.WithBranches[IB](sharedunions.IBInt(0), sharedunions.IBBoolean(false))
	sbBranches = codec.WithBranches[SB](sharedunions.SBSmall(0), sharedunions.SBBoolean(false))
	diBranches = codec.WithBranches[DI](sharedunions.DIDate{}, sharedunions.DIInteger{})
)

// outcome is one decode of a document: its value and its error.
type outcome struct {
	value any
	err   error
}

// heldTo returns the outcomes, on a document, of imported, this package's
// DecodeN, of owned, the owner's, and of codec.Decode[N] against schema.
func heldTo[N any](schema *xsd.Schema, imported, owned func([]byte) (N, error)) func(doc []byte) (byImported, byOwned, byCodec outcome) {
	return func(doc []byte) (byImported, byOwned, byCodec outcome) {
		i, ierr := imported(doc)
		o, oerr := owned(doc)
		c, cerr := codec.Decode[N](schema, strict.New(), doc, ibBranches, sbBranches, diBranches)
		if cerr != nil {
			return outcome{i, ierr}, outcome{o, oerr}, outcome{nil, cerr}
		}
		return outcome{i, ierr}, outcome{o, oerr}, outcome{*c, nil}
	}
}

// date is a value of the owner's variant of xs:date.
func date(year int64, month, day uint8) sharedunions.DIDate {
	return sharedunions.DIDate{Year: *big.NewInt(year), Month: month, Day: day}
}

// TestDecodeImported holds this package's DecodeN of each element of
// sharedunions.xsd to the owner's and to codec.Decode over this package's N: on
// a valid document each gives want, whose dynamic type is the owner's variant of
// the first member accepting the lexical, and on an invalid one, of want nil,
// each gives an error, each DecodeN's wrapping errors.ErrUnsupported.
func TestDecodeImported(t *testing.T) {
	schema := parseSchema(t)
	flag := heldTo[Flag](schema, DecodeFlag, sharedunions.DecodeFlag)
	level := heldTo[Level](schema, DecodeLevel, sharedunions.DecodeLevel)
	when := heldTo[When](schema, DecodeWhen, sharedunions.DecodeWhen)
	for _, tc := range []struct {
		element, content string
		want             any
		decode           func(doc []byte) (byImported, byOwned, byCodec outcome)
	}{
		{"flag", "5", sharedunions.IBInt(5), flag},
		{"flag", " true ", sharedunions.IBBoolean(true), flag},
		{"flag", "x", nil, flag},
		{"level", "3", sharedunions.SBSmall(3), level},
		{"level", "false", sharedunions.SBBoolean(false), level},
		{"level", "4", nil, level},
		{"when", "2001-02-03", date(2001, 2, 3), when},
		{"when", "-7", sharedunions.DIInteger(*big.NewInt(-7)), when},
		{"when", "2001-02-30", nil, when},
	} {
		doc := `<` + tc.element + ` xmlns="urn:sharedunions">` + tc.content + `</` + tc.element + `>`
		byImported, byOwned, byCodec := tc.decode([]byte(doc))
		assertOutcome(t, doc, "this package's DecodeN", byImported, tc.want, true)
		assertOutcome(t, doc, "sharedunions' DecodeN", byOwned, tc.want, true)
		assertOutcome(t, doc, "codec.Decode", byCodec, tc.want, false)
	}
}

// assertOutcome fails unless got, by's outcome on doc, is want with a nil error
// or, where want is nil, an error, one wrapping errors.ErrUnsupported where fast.
func assertOutcome(t *testing.T, doc, by string, got outcome, want any, fast bool) {
	t.Helper()
	if want == nil {
		if got.err == nil || fast && !errors.Is(got.err, errors.ErrUnsupported) {
			t.Errorf("%s: %s gives (%#v, %v), want an error, wrapping errors.ErrUnsupported: %t", doc, by, got.value, got.err, fast)
		}
		return
	}
	if got.err != nil || !reflect.DeepEqual(got.value, want) {
		t.Errorf("%s: %s gives (%#v, %v), want %#v", doc, by, got.value, got.err, want)
	}
}

// TestDecodeOwn holds DecodeOwn, whose own type has a child and a use of an
// imported union beside a child of xs:date, this package's own struct, to
// codec.Decode and to a value of the owner's variants.
func TestDecodeOwn(t *testing.T) {
	const doc = `<own xmlns="urn:sharedunions" u="true"><c>2001-02-03</c><c>12</c><d>2004-05-06</d></own>`
	want := Own{
		U: sharedunions.SBBoolean(true),
		C: []DI{date(2001, 2, 3), sharedunions.DIInteger(*big.NewInt(12))},
		D: Date{Year: *big.NewInt(2004), Month: 5, Day: 6},
	}
	got, err := DecodeOwn([]byte(doc))
	assertOutcome(t, doc, "DecodeOwn", outcome{got, err}, want, true)
	byCodec, err := codec.Decode[Own](parseSchema(t), strict.New(), []byte(doc), sbBranches, diBranches)
	if err != nil {
		t.Fatal(err)
	}
	assertOutcome(t, doc, "codec.Decode", outcome{*byCodec, nil}, want, false)
}

// TestDecodeFlagged holds DecodeFlagged, whose {attribute wildcard} matches an
// imported list of an imported union, to codec.Decode: want of a valid
// document, an error of an invalid one, of want nil.
func TestDecodeFlagged(t *testing.T) {
	schema := parseSchema(t)
	flagged := func(value string) Flagged {
		return Flagged{AnyAttribute: []AnyAttribute{{Space: "urn:sharedunions", Local: "flags", Value: value}}}
	}
	for _, tc := range []struct {
		value string
		want  any
	}{
		{"1 true", flagged("1 true")},
		{"false 01", flagged("false 01")},
		{"", flagged("")},
		{"1 x", nil},
	} {
		doc := `<p:flagged xmlns:p="urn:sharedunions" p:flags="` + tc.value + `"/>`
		got, err := DecodeFlagged([]byte(doc))
		assertOutcome(t, doc, "DecodeFlagged", outcome{got, err}, tc.want, true)
		c, err := codec.Decode[Flagged](schema, strict.New(), []byte(doc))
		byCodec := outcome{err: err}
		if err == nil {
			byCodec.value = *c
		}
		assertOutcome(t, doc, "codec.Decode", byCodec, tc.want, false)
	}
}
