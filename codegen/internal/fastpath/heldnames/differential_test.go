package heldnames

import (
	"errors"
	"reflect"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's heldnames.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("heldnames.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// The mutations of codegen the rows below name, each by its word, this package
// regenerated under it: "refusing" has a strict wildcard, and a lax one on any
// type, hold raw every child but one of a list of refused names, as a lax one
// on a base of xs:anyType does; "any" has a namedWildcard hold a child of every
// declaration that is no match; "typed" one of every declaration of xs:anyType
// itself, whatever else rawFollowed reads of it; "skipping" holds a
// namedWildcard's child by rawSkipped for rawContent; "local" drops
// locallyAdmits' test of a held name; and "unattributed" drops laxAttributeTest
// from a namedWildcard's raw case. A comment names some of the mutations the
// rows it stands over fail under, not every one, and "each row" is every row up
// to the next comment.

// contentRow is one content TestDecode compares an entry and codec.Decode on,
// inside a document element of the entry's declaration, and codec.Decode's
// outcome on that document, as codecOutcome names it: "" for a valid one, and
// otherwise the rule of codec's first violation.
type contentRow struct {
	content, codec string
}

// document is the document whose element is local, holding content, the prefix
// xsi bound.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + local + `>`)
}

// twoRows are two's contents, two to four children of any name but i, strict,
// and runRows run's, of any name.
var (
	twoRows = []contentRow{
		{`<f/><f/>`, ""},
		{`<f/><t>x</t><f/><f k="1"/>`, ""},
		// One child and five (cvc-accept clauses 1.1 and 1.2).
		{`<f/>`, "cvc-complex-content"},
		{`<f/><f/><f/><f/><f/>`, "cvc-complex-content"},
	}
	runRows = []contentRow{
		{`<f/><i>1</i>`, ""},
		{`<i>1</i><f>x</f><i>2</i>`, ""},
		{`<f/><i>x</i>`, "cvc-type"},
	}
)

// altRows are alt's contents, a | a child of any name, strict. The first and the
// two naming i are regression rows, which a DecodeAlt whose wildcard holds no
// declaration's child raw meets too.
var altRows = []contentRow{
	{`<a>1</a>`, ""},
	// Text, an attribute no top-level declaration names and a child none does,
	// then one naming f itself, governed by it at any depth.
	{`<f k="1">x<zz/>y</f>`, ""},
	{`<f><f>x</f><zz><t/></zz></f>`, ""},
	// A match, of a child and of an attribute, below the one held raw.
	{`<f><i>1</i></f>`, ""},
	{`<f n="1"/>`, ""},
	{`<nf>x</nf>`, ""},
	{`<i>1</i>`, ""},
	{`<i>x</i>`, "cvc-type"},
	// No top-level declaration, so invalid under strict by the [validity]
	// property's clause 1.1.3 (sic-e-outcome): "refusing" decides it.
	{`<zz/>`, "cvc-assess-elt"},
	// A match of a complex type, which its own function decides, and a
	// declaration of one that is no match: "any" decides the last.
	{`<cpx><q>1</q></cpx>`, ""},
	{`<cpx/>`, "cvc-complex-content"},
	{`<cas/>`, "cvc-complex-content"},
	// A fixed {value constraint} (cvc-elt clause 5.2.2), a unique and an
	// {abstract} declaration (clause 2): "typed" decides each.
	{`<fx>w</fx>`, "cvc-elt"},
	{`<uq><x k="1"/><x k="1"/></uq>`, "cvc-identity-constraint"},
	{`<fa/>`, "cvc-elt"},
	// A descendant and an attribute a top-level declaration governs
	// (key-governing-ed clause 3, key-governing-ad clause 3), and an xsi:type
	// and an xsi:nil on the child: "skipping" decides each.
	{`<f><i>x</i></f>`, "cvc-type"},
	{`<f n="x"/>`, "cvc-attribute"},
	{`<f xsi:type="nope"/>`, "cvc-attribute"},
	{`<f xsi:nil="true"/>`, "cvc-elt"},
	{`<nf xsi:nil="true">x</nf>`, "cvc-elt"},
}

// altHeld are alt's contents codec.Decode decodes and DecodeAlt leaves
// undecided: a child of a complex type that is no match, and one nilled.
var altHeld = []string{`<cas><q>1</q></cas>`, `<nf xsi:nil="true"/>`}

// nstRows are nst's contents, one v of alt's choice, occurring once or twice.
var nstRows = []contentRow{
	{`<v><f/><a>1</a></v>`, ""},
	{`<v><i>1</i><f k="1">x<zz/>y</f></v>`, ""},
	// "refusing", "any" and "skipping" decide one each, in that order.
	{`<v><zz/></v>`, "cvc-assess-elt"},
	{`<v><cas/></v>`, "cvc-complex-content"},
	{`<v><f><i>x</i></f></v>`, "cvc-type"},
}

// mixRows are mix's contents, alt's choice in mixed content, occurring any
// number of times but none, text in every gap.
var mixRows = []contentRow{
	{`p<f>x</f>q<a>1</a>r<i>2</i>s<f k="1">x<zz/>y</f>t`, ""},
	{`p<zz/>q`, "cvc-assess-elt"},
	{`p<f><i>x</i></f>q`, "cvc-type"},
}

// loneRows are lone's contents, one child of any name but i, strict, in a
// wildcard wrapper, and wrapRows wrap's, one of any name.
var (
	loneRows = []contentRow{
		{`<f/>`, ""},
		{` <f k="1">x</f> `, ""},
		{``, "cvc-complex-content"},
		{`<f/><f/>`, "cvc-complex-content"},
	}
	wrapRows = []contentRow{
		{`<f/>`, ""},
		{`<t>x</t>`, ""},
		{`<i>1</i>`, ""},
		{`<cpx><q>1</q></cpx>`, ""},
		{`<cpx/>`, "cvc-complex-content"},
		// As alt's: "refusing" decides the first, "any" the second, whose type
		// requires a child, "typed" the third and "unattributed" the fourth to
		// the sixth.
		{`<zz/>`, "cvc-assess-elt"},
		{`<cas/>`, "cvc-complex-content"},
		{`<fx>w</fx>`, "cvc-elt"},
		{`<f n="x"/>`, "cvc-attribute"},
		{`<f xsi:type="nope"/>`, "cvc-attribute"},
		{`<f xsi:nil="true"/>`, "cvc-elt"},
		{`<i>x</i>`, "cvc-type"},
	}
)

// wrapHeld are wrap's contents codec.Decode decodes and DecodeWrap leaves
// undecided: a child holding an element that names no match, which no wrapper's
// hold may, and one of a complex type that is no match.
var wrapHeld = []string{`<f>x<zz/></f>`, `<cas><q>1</q></cas>`}

// laxwrapRows are laxwrap's contents, one child of any name, lax, on a type
// restricting another, and laxaltRows laxalt's, such a child | a.
var (
	laxwrapRows = []contentRow{
		{`<f/>`, ""},
		{`<i>1</i>`, ""},
		// "any" decides the first, "unattributed" the second.
		{`<cas/>`, "cvc-complex-content"},
		{`<f n="x"/>`, "cvc-attribute"},
	}
	laxaltRows = []contentRow{
		{`<f/>`, ""},
		{`<f k="1">x<zz/>y</f>`, ""},
		{`<a>1</a>`, ""},
		// "any" decides the first, "skipping" the second.
		{`<cas/>`, "cvc-complex-content"},
		{`<f><i>x</i></f>`, "cvc-type"},
	}
)

// laxHeld is a content of laxwrap's and of laxalt's codec.Decode decodes and
// each entry leaves undecided: one naming no declaration, whose locally declared
// type a base other than xs:anyType may give, and gives neither. "refusing"
// decides it.
var laxHeld = []string{`<zz/>`}

// wtRows are wt's contents, one child of any name, strict, t's locally declared
// type being its base's xs:int (key-ldt-elem case 3), laxwtRows laxwt's, the
// same, lax, and wtcRows wtc's, t's being its base's C. f has none.
var (
	wtRows = []contentRow{
		{`<f/>`, ""},
		// cvc-complex-type clause 5, xs:anyType being validly substitutable for
		// neither xs:int nor C: "local" decides each row whose rule it is.
		{`<t/>`, "cvc-complex-type"},
	}
	laxwtRows = []contentRow{
		{`<f/>`, ""},
		{`<t/>`, "cvc-complex-type"},
	}
	wtcRows = []contentRow{
		{`<f/>`, ""},
		{`<t/>`, "cvc-complex-type"},
	}
)

// wrRows are wr's contents, wt's but for t's locally declared type, xs:anyType
// itself: declining a held name because it has one, whatever it is, leaves it
// undecided.
var wrRows = []contentRow{{`<t/>`, ""}}

// grpRows are grp's contents, (a child of any name, strict, | (c, t))+, t of
// xs:int.
var grpRows = []contentRow{
	{`<f/><c>1</c><t>1</t><f>x</f>`, ""},
	// "local" decides each: t's locally declared type is xs:int.
	{`<t/>`, "cvc-complex-type"},
	{`<f/><t/>`, "cvc-complex-type"},
}

// openRows are open's contents, a? among children of any name, strict, and
// openEndRows openEnd's, the same of {mode} suffix.
var (
	openRows = []contentRow{
		{`<f/>`, ""},
		{`<a>1</a><f k="1">x<zz/>y</f><i>1</i>`, ""},
		{`<nf/><a>1</a><t/>`, ""},
		// "any", "typed" and "skipping" decide one each, in that order.
		{`<cas/>`, "cvc-complex-content"},
		{`<fx>w</fx>`, "cvc-elt"},
		{`<f><i>x</i></f>`, "cvc-type"},
	}
	openEndRows = []contentRow{
		{`<a>1</a><f/><i>1</i><f>x</f>`, ""},
		{`<a>1</a><f/><i>x</i>`, "cvc-type"},
	}
)

// openHeld and openEndHeld are the contents of open's and openEnd's codec.Decode
// decodes and the entry leaves undecided: a child naming no declaration, and one
// naming a, no top-level declaration, that the {open content} takes.
var (
	openHeld    = []string{`<zz/>`}
	openEndHeld = []string{`<f/><a>1</a>`}
)

// openMixRows are openMix's contents, open's in mixed content.
var openMixRows = []contentRow{
	{`p<f>x</f>q<a>1</a>r<f k="1">x<zz/>y</f>s`, ""},
	{`p<f><i>x</i></f>q`, "cvc-type"},
}

// openTRows are openT's contents, t?, of xs:int, among children of any name,
// strict, and openRRows openR's, a? among such children, t's locally declared
// type being its base's xs:int: it governs a t the {open content} takes
// (key-governing-ed clause 4.3), which "local" decides.
var (
	openTRows = []contentRow{
		{`<t>1</t><f/>`, ""},
		{`<t>1</t><t/>`, "cvc-type"},
	}
	openRRows = []contentRow{
		{`<a>1</a><f/>`, ""},
		{`<a>1</a><t/>`, "cvc-type"},
	}
)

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
// doc.
func checkEntry[T any](t testing.TB, schema *xsd.Schema, decode func([]byte) (T, error), options []codec.Option, doc []byte) bool {
	t.Helper()
	got, err := decode(doc)
	if err != nil {
		var zero T
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
			t.Errorf("%q: the entry of %T answers (%+v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[T](schema, strict.New(), doc, options...)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: the entry of %T decides %+v, codec.Decode gives (%+v, %v)", doc, got, got, want, cerr)
	}
	return true
}

// entry is one declaration's entry under test: the local name of its document
// element; its rows; held, the contents codec.Decode decodes and the entry
// leaves undecided; and check, which runs checkEntry on doc and names
// codec.Decode's outcome on it.
type entry struct {
	local string
	rows  []contentRow
	held  []string
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with options.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, held []string, options ...codec.Option) entry {
	return entry{local, rows, held, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// entries are the entries of the declarations that hold a wildcard, in
// heldnames.xsd's order.
var entries = []entry{
	entryOf("two", DecodeTwo, twoRows, nil, codec.WithBranches[Two](TwoAny{})),
	entryOf("run", DecodeRun, runRows, nil, codec.WithBranches[Run](RunAny{})),
	entryOf("alt", DecodeAlt, altRows, altHeld, codec.WithBranches[Alt](AltA{}, AltAny{})),
	entryOf("nst", DecodeNst, nstRows, nil, codec.WithBranches[VChoice](VChoiceAny{}, VChoiceA{})),
	entryOf("mix", DecodeMix, mixRows, nil, codec.WithBranches[MixChoice](MixChoiceA{}, MixChoiceAny{})),
	entryOf("lone", DecodeLone, loneRows, nil),
	entryOf("wrap", DecodeWrap, wrapRows, wrapHeld),
	entryOf("laxwrap", DecodeLaxwrap, laxwrapRows, laxHeld),
	entryOf("laxalt", DecodeLaxalt, laxaltRows, laxHeld, codec.WithBranches[Laxalt](LaxaltAny{}, LaxaltA{})),
	entryOf("wt", DecodeWt, wtRows, nil),
	entryOf("laxwt", DecodeLaxwt, laxwtRows, nil),
	entryOf("wtc", DecodeWtc, wtcRows, nil),
	entryOf("wr", DecodeWr, wrRows, nil),
	entryOf("grp", DecodeGrp, grpRows, nil, codec.WithBranches[GrpChoice](GrpChoiceAny{}, GrpChoiceSequence{})),
	entryOf("open", DecodeOpen, openRows, openHeld),
	entryOf("openEnd", DecodeOpenEnd, openEndRows, openEndHeld),
	entryOf("openMix", DecodeOpenMix, openMixRows, nil),
	entryOf("openT", DecodeOpenT, openTRows, nil),
	entryOf("openR", DecodeOpenR, openRRows, nil),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows: each row's codec outcome is codec.Decode's, each valid document is
// decided to codec.Decode's value and each invalid one undecided, and each held
// content is one codec.Decode decodes and the entry leaves undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for _, row := range e.rows {
			doc := document(e.local, row.content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if decided != (row.codec == "") {
				t.Errorf("%q: %s's entry decides it: %t; the row's outcome is %q", doc, e.local, decided, row.codec)
			}
		}
		for _, content := range e.held {
			doc := document(e.local, content)
			if decided, outcome := e.check(t, schema, doc); decided || outcome != "" {
				t.Errorf("%q: %s's entry decides it: %t; codec.Decode's outcome is %q, want undecided and none", doc, e.local, decided, outcome)
			}
		}
	}
}

// letters are the children TestDecodeWords strings together: a, c, t and i of
// xs:int's value, t and i of none, f and nf of none, of an element and of a
// declared one's, fx, fa, cpx, cas and a name no declaration has.
var letters = []string{`<a>1</a>`, `<c>1</c>`, `<t>1</t>`, `<t/>`, `<i>1</i>`, `<i>x</i>`, `<f/>`, `<f><zz/></f>`, `<f><i>x</i></f>`, `<nf xsi:nil="true"/>`, `<fx/>`, `<fa/>`, `<cpx/>`, `<cas/>`, `<zz/>`}

// TestDecodeWords holds each entry to checkEntry over every word of at most
// three letters: none decides a document codec.Decode charges, or to another
// value.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	last := []string{""}
	for range 3 {
		var next []string
		for _, w := range last {
			for _, l := range letters {
				next = append(next, w+l)
			}
		}
		last = next
		for _, e := range entries {
			for _, word := range next {
				e.check(t, schema, document(e.local, word))
			}
		}
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows and held contents; an entry leaves a document of another root undecided,
// which checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, row.content))
		}
		for _, content := range e.held {
			f.Add(document(e.local, content))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
