package rawmatches

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's rawmatches.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("rawmatches.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// prolog declares the unparsed entity e, which a row's ke may name.
const prolog = `<!DOCTYPE r [<!NOTATION g SYSTEM "g"><!ENTITY e SYSTEM "e.g" NDATA g>]>`

// place is where TestDecode puts an element of xs:anyType: the entry whose
// document it is in, and that document, a format of the element's attributes
// and then its content.
type place struct {
	entry  entry
	format string
}

// places are a document element of xs:anyType and a child of one; the element a
// particle declares, at the root and in a match, where rawContent reads a
// replay; and the child of a strict, of a lax and of an {open content}'s
// wildcard, and of an all's, strict, lax and lax in a nested type, that of each
// strict one alone naming a top-level declaration.
var places = []place{
	{rEntry, `<r xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"%s>%s</r>`},
	{rEntry, `<r xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><u%s>%s</u></r>`},
	{cEntry, `<c xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><d%s>%s</d></c>`},
	{wEntry, `<w xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><c><d%s>%s</d></c></w>`},
	{wEntry, `<w xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><r%s>%s</r></w>`},
	{lwEntry, `<lw xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><u%s>%s</u></lw>`},
	{ocEntry, `<oc xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><u%s>%s</u></oc>`},
	{saEntry, `<sa xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><r%s>%s</r></sa>`},
	{laEntry, `<la xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><u%s>%s</u></la>`},
	{laEntry, `<la xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><m><u%s>%s</u></m></la>`},
}

// document is the document holding, at p, an element of row's attributes and
// content.
func (p place) document(row rawRow) []byte {
	return []byte(prolog + fmt.Sprintf(p.format, row.attributes, row.content))
}

// rawRow is one element of xs:anyType, its attributes and its content, which
// TestDecode compares an entry and codec.Decode on at each of places; codec, the
// outcome of codec.Decode on it, as codecOutcome names it, "" for a valid
// document and otherwise the rule of codec's first violation; and decided,
// whether each entry decides it.
type rawRow struct {
	attributes, content string
	codec               string
	decided             bool
}

var rows = []rawRow{
	// A match of a simple type, its Text the character content as read.
	{"", `<n>1</n>`, "", true},
	{"", `<n> 1 </n>`, "", true},
	{"", `<il>1  2</il>`, "", true},
	{"", `<nn>1</nn>`, "", true},
	{"", `x<n>1</n>y<u/>z<n>2</n>`, "", true},
	// One of a complex type.
	{"", `<elementWithAttr a="1"/>`, "", true},
	{"", `<sk q="1" k="x" zz="2"/><sk/>`, "", true},
	{"", `<sq><p>1</p></sq>`, "", true},
	{"", `<u><sq><p>1</p></sq></u>`, "", true},
	{"", `x<sq> <p> 1 </p> </sq>y`, "", true},
	{"", `<al><q/><p/></al>`, "", true},
	{"", `<al><p><n>1</n></p><q k="1"/></al>`, "", true},
	{"", `<w><n>1</n><r><sq><p>1</p></sq></r></w>`, "", true},
	{"", `<c><d><c><d><zz/></d></c></d></c>`, "", true},
	{"", `<sa><r k="1"><n>1</n></r></sa>`, "", true},
	// One whose child is under a unique, each g a scope of its own.
	{"", `<hu><g><p>1</p><p>2</p></g><g><p>1</p></g></hu>`, "", true},
	{"", `<u><hu><g><p>1</p></g></hu></u>`, "", true},
	{"", `<hd><g><p>2000-01-01</p><p>2000-01-01Z</p></g><g><p>2000-01-01Z</p></g></hd>`, "", true},
	// An attribute.
	{` k="1"`, ``, "", true},
	{` k=" 1 " zz="2"`, `<u k="2"/>`, "", true},
	{` kf="07"`, ``, "", true},
	{` ke="e"`, ``, "", true},

	// A value no match's mapping accepts.
	{"", `<n>x</n>`, "cvc-type", false},
	{"", `<n><u/></n>`, "cvc-type", false},
	{"", `<n q="1">1</n>`, "cvc-type", false},
	{` k="x"`, ``, "cvc-attribute", false},
	{` kf="8"`, ``, "cvc-attribute", false},
	{` ke="f"`, ``, "cvc-attribute", false},
	// A complex type's requirements, and its content's.
	{"", `<elementWithAttr/>`, "cvc-complex-type", false},
	{"", `<elementWithAttr a="x"/>`, "cvc-attribute", false},
	{"", `<sq/>`, "cvc-complex-content", false},
	{"", `<sq><p>x</p></sq>`, "cvc-type", false},
	{"", `<u><sq/></u>`, "cvc-complex-content", false},
	{"", `<al><q/></al>`, "cvc-complex-content", false},
	{"", `<item k="x"/>`, "cvc-attribute", false},
	// A match's child its unique charges (cvc-identity-constraint clause 4.1).
	{"", `<hu><g><p>1</p></g><g><p>1</p><p>1</p></g></hu>`, "cvc-identity-constraint", false},
	{"", `<u><hu><g><p>1</p><p>1</p></g></hu></u>`, "cvc-identity-constraint", false},
	{"", `<hd><g><p>2000-01-01+13:00</p><p>1999-12-31-11:00</p></g></hd>`, "cvc-identity-constraint", false},
	// A declaration that is no match, whatever its child holds.
	{"", `<as><p>1</p></as>`, "cvc-assertion", false},
	{"", `<as><p>4</p></as>`, "", false},
	{"", `<fx>8</fx>`, "cvc-elt", false},
	{"", `<fx>7</fx>`, "", false},
	{"", `<uq><p>1</p><p>1</p></uq>`, "cvc-identity-constraint", false},
	{"", `<uq><p>1</p></uq>`, "", false},
	{"", `<tt t="i">x</tt>`, "cvc-type", false},
	{"", `<tt/>`, "", false},
	{"", `<ab>1</ab>`, "cvc-elt", false},
	{"", `<un>1</un>`, "", false},
	{"", `<qn>u</qn>`, "", false},
	{` qk="u"`, ``, "", false},
	{"", `<nn xsi:nil="true"/>`, "", false},
	{"", `<n xsi:nil="false">1</n>`, "cvc-elt", false},

	// cvc-id: an xs:ID child binds the element holding it, and an xs:ID
	// attribute its own (sic-id).
	{"", `<id>a</id><id>a</id>`, "", true},
	{"", `<id>a</id><id>b</id>`, "", true},
	{` ki="a"`, `<id>a</id>`, "", true},
	{"", `<item ki="a"/>`, "", true},
	{"", `<ida i="a"/><ida i="b"/>`, "", true},
	{"", `<c><d ki="a"><id>a</id></d></c>`, "", true},
	{"", `<u><id>a</id></u><id>a</id>`, "cvc-id", false},
	{"", `<ida i="a"/><ida i="a"/>`, "cvc-id", false},
	{` ki="a"`, `<u ki="a"/>`, "cvc-id", false},
	{"", `<u ki="a"/><id>a</id>`, "cvc-id", false},
	{"", `<c><d ki="a"/></c><u ki="a"/>`, "cvc-id", false},
	{"", `<item ki="a"/><u ki="a"/>`, "cvc-id", false},
	// The child of an all's wildcard binds as any other's, one in the all of a
	// nested type included.
	{"", `<la><id>a</id><m><u><id>b</id></u></m><u ki="c"/></la>`, "", true},
	{"", `<la><id>a</id><m><u><id>a</id></u></m></la>`, "cvc-id", false},
	{"", `<la><m><id>a</id><u ki="a"/></m></la>`, "cvc-id", false},
	// An xs:IDREF attribute refers to one, and an xs:IDREF child is no match.
	{` kr="a" ki="a"`, ``, "", true},
	{` kr="a"`, `<u><id>a</id></u>`, "", true},
	{` kr="a"`, ``, "cvc-id", false},
	{"", `<ref>a</ref>`, "cvc-id", false},
	{"", `<ref>a</ref><id>a</id>`, "", false},
}

// codecOutcome names err, codec.Decode's error: "" for none, "decline" for a
// *codec.DeclineError, the Rule of its first violation for a charged
// instance, the Rule of an *xsderr.Error for a source fault, and the text of
// any other error.
func codecOutcome(err error) string {
	var decline *codec.DeclineError
	var source *xsderr.Error
	switch violations := codec.ViolationsOf(err); {
	case err == nil:
		return ""
	case errors.As(err, &decline):
		return "decline"
	case len(violations) > 0:
		return string(violations[0].Rule)
	case errors.As(err, &source):
		return string(source.Rule)
	}
	return err.Error()
}

// checkEntry fails unless decode, the entry DecodeT, keeps on doc both arms
// of the entry contract package codegen's doc states under "The Emitter
// seam", codec.Decode called with options, and reports whether decode decided
// doc and codec.Decode's outcome on it.
func checkEntry[T any](t testing.TB, schema *xsd.Schema, decode func([]byte) (T, error), options []codec.Option, doc []byte) (decided bool, outcome string) {
	t.Helper()
	want, cerr := codec.Decode[T](schema, strict.New(), doc, options...)
	got, err := decode(doc)
	if err != nil {
		var zero T
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
			t.Errorf("%q: the entry of %T answers (%+v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, got, err)
		}
		return false, codecOutcome(cerr)
	}
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: the entry of %T decides %+v, codec.Decode gives (%+v, %v)", doc, got, got, want, cerr)
	}
	return true, codecOutcome(cerr)
}

// entry is checkEntry of one entry.
type entry func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with options.
func entryOf[T any](decode func([]byte) (T, error), options ...codec.Option) entry {
	return func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		t.Helper()
		return checkEntry(t, schema, decode, options, doc)
	}
}

var (
	rEntry  = entryOf(DecodeR)
	cEntry  = entryOf(DecodeC)
	wEntry  = entryOf(DecodeW, codec.WithBranches[WChoice](WChoiceAny{}))
	lwEntry = entryOf(DecodeLw, codec.WithBranches[LwChoice](LwChoiceAny{}))
	ocEntry = entryOf(DecodeOc)
	saEntry = entryOf(DecodeSa)
	laEntry = entryOf(DecodeLa)
)

// TestDecode holds each entry to codec.Decode on strict's backend over rows at
// each of places: codec.Decode's outcome is the row's, and the entry decides the
// document, to codec.Decode's value, exactly where the row says so.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, p := range places {
		for _, row := range rows {
			doc := p.document(row)
			decided, outcome := p.entry(t, schema, doc)
			if outcome != row.codec || decided != row.decided {
				t.Errorf("%q: codec.Decode's outcome is %q and the entry decides it %t, the row says %q and %t", doc, outcome, decided, row.codec, row.decided)
			}
		}
	}
}

// nestedPairs is a document whose document element, of xs:anyType, holds depth
// c elements, each holding a d and each but the first held by the d of the one
// before.
func nestedPairs(depth int) []byte {
	return []byte(`<r>` + strings.Repeat(`<c><d>`, depth) + `<zz/>` + strings.Repeat(`</d></c>`, depth) + `</r>`)
}

// TestDecodeNesting pins that DecodeR records and holds a match's nodes once,
// however deep raw content and matches nest in it: its allocations at twice the
// depth are at most three times as many. Dropping holdMatch's test that its
// reader is a replay already makes them about four times.
func TestDecodeNesting(t *testing.T) {
	const depth = 200
	allocations := func(depth int) float64 {
		doc := nestedPairs(depth)
		return testing.AllocsPerRun(5, func() {
			if _, err := DecodeR(doc); err != nil {
				t.Fatalf("DecodeR at depth %d: %v", depth, err)
			}
		})
	}
	if once, twice := allocations(depth), allocations(2*depth); twice > 3*once {
		t.Errorf("DecodeR allocates %.0f times at depth %d and %.0f at %d, want at most three times as many", once, depth, twice, 2*depth)
	}
	if decided, _ := rEntry(t, parseSchema(t), nestedPairs(depth)); !decided {
		t.Errorf("DecodeR leaves %d nested c elements undecided", depth)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from rows at each of
// places; an entry leaves a document of another root undecided, which
// checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, p := range places {
		for _, row := range rows {
			f.Add(p.document(row))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range []entry{rEntry, cEntry, wEntry, lwEntry, ocEntry, saEntry, laEntry} {
			e(t, schema, doc)
		}
	})
}
