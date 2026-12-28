package opencontents

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's opencontents.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("opencontents.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// contentRow is one content TestDecode compares an entry and codec.Decode
// on, inside a document element of the entry's declaration, and
// codec.Decode's outcome on that document, as codecOutcome names it: "" for
// a valid one, and otherwise the rule of codec's first violation.
type contentRow struct {
	content, codec string
}

// document is the document whose element, local in urn:opens, carries
// attributes, their source led by a space, "" for none, and holds content,
// binding the prefix q to a namespace no schema names and the prefix xsi.
func document(local, attributes, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:opens" xmlns:q="urn:q" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"` + attributes + `>` + content + `</` + local + `>`)
}

// otherFreeRows are otherFree's contents, a, b? among children of ##other, lax.
var otherFreeRows = []contentRow{
	{`<a>1</a>`, ""},
	{`<a>1</a><q:x/>`, ""},
	{`<a>1</a><q:x k="v">t<q:y>u</q:y></q:x><b>2</b>`, ""},
	{`<q:x/><a>1</a>`, ""},
	{`<q:x/>`, "cvc-complex-content"},
	{`<a>1</a><x xmlns=""/>`, "cvc-complex-content"},
	{`<a>1</a><x/>`, "cvc-complex-content"},
}

// otherEndRows are otherEnd's contents, otherFree's of {mode} suffix.
var otherEndRows = []contentRow{
	{`<a>1</a><q:x/>`, ""},
	{`<a>1</a><b>2</b><q:x><q:y>t</q:y></q:x><q:x/>`, ""},
	{`<a>1</a><q:x/><b>2</b>`, "cvc-complex-content"},
	{`<q:x/><a>1</a>`, "cvc-complex-content"},
	{`<q:x/>`, "cvc-complex-content"},
	{`<a>1</a><x xmlns=""/>`, "cvc-complex-content"},
}

// skipFreeRows are skipFree's contents, a? among children of any name, skip.
var skipFreeRows = []contentRow{
	{`<a>x</a>`, "cvc-type"},
	{`<a>1</a><a>x</a>`, ""},
	{`<z/><a>x</a>`, "cvc-type"},
	{`<z/><a>1</a><a k="v"><a/></a>`, ""},
	{`<a k="v">1</a>`, "cvc-type"},
	{`<a>1</a><a k="v">1</a>`, ""},
	{`<n>x</n><w xsi:nil="x"/><x xmlns=""/>`, ""},
	{`t<z/>`, "cvc-complex-type"},
}

// skipEndRows are skipEnd's contents, skipFree's of {mode} suffix.
var skipEndRows = []contentRow{
	{`<z/><a>x</a>`, ""},
	{`<a>x</a>`, "cvc-type"},
	{`<a>1</a><a>x</a>`, ""},
	{`<z/><a k="v">1</a>`, ""},
	{`<a k="v">1</a><z/>`, "cvc-type"},
}

// laxFreeRows are laxFree's contents, a? among children of any name, lax, and
// laxEndRows laxEnd's, the same of {mode} suffix.
var laxFreeRows = []contentRow{
	{`<a>1</a><zz>x</zz>`, ""},
	{`<a>1</a><a>x</a>`, "cvc-type"},
	{`<zz/><a>x</a>`, "cvc-type"},
	{`<n>1</n><n> 2 </n>`, ""},
	{`<n>x</n>`, "cvc-type"},
	{`<w>x</w><a>1</a>`, ""},
	{`<zz/><nid>i</nid>`, ""},
	{`<w><n>x</n></w>`, "cvc-type"},
	{`<nn>1</nn>`, ""},
	{`<nn/>`, "cvc-type"},
	{`<nn xsi:nil="true">1</nn>`, "cvc-elt"},
	{`<zz xsi:type="q:t"/>`, "cvc-attribute"},
}
var laxEndRows = []contentRow{
	{`<a>1</a><zz>x</zz>`, ""},
	{`<a>1</a><w k="v">t<w/>u</w>`, ""},
	{`<zz/><nid>i</nid>`, ""},
	{`<a>1</a><a>x</a>`, "cvc-type"},
	{`<zz/><a>x</a>`, "cvc-type"},
	{`<n>1</n>`, ""},
	{`<n>x</n>`, "cvc-type"},
}

// laxHeld are laxFree's and laxEnd's contents codec.Decode decodes and their
// entries leave undecided.
var laxHeld = []string{`<a>1</a><a>2</a>`, `<zz><n>1</n></zz>`, `<nn xsi:nil="true"/>`}

// wRows are the contents of w, of xs:anyType itself, and wHeld those
// codec.Decode decodes and DecodeW leaves undecided: a child naming w is held
// raw, and one naming n, skipFree or laxFree, which no raw hold follows, is
// undecided, valid or not.
var wRows = []contentRow{
	{`t<w k="v"/>u<q:x/>`, ""},
	{`<laxFree/><n>x</n>`, "cvc-type"},
	{`<skipFree><a>x</a></skipFree>`, "cvc-type"},
}
var wHeld = []string{`<n>1</n>`, `<laxFree><zz/></laxFree>`}

// strictFreeRows are strictFree's contents, a? among children of any name, strict.
var strictFreeRows = []contentRow{
	{`<a>1</a><n>1</n>`, ""},
	{`<w>x</w>`, ""},
	{`<n>x</n>`, "cvc-type"},
	{`<a>1</a><a>x</a>`, "cvc-type"},
}

// shadowedRows are shadowed's contents, w?, of xs:int, among children of any
// name, lax, the top-level w being of xs:anyType itself.
var shadowedRows = []contentRow{
	{`<w>1</w>`, ""},
	{`<w>1</w><w>x</w>`, "cvc-type"},
	{`<w>1</w><zz>x</zz>`, ""},
}

// narrowedRows are narrowed's contents, b? among children of any name, lax, on
// a restriction of a type whose content holds a too.
var narrowedRows = []contentRow{
	{`<zz>x</zz><b>1</b>`, ""},
	{`<a>x</a>`, "cvc-type"},
}

// keptEndRows are keptEnd's contents, a, b and then children of ##other, by the
// {open content} its base has.
var keptEndRows = []contentRow{
	{`<a>1</a><b>2</b><q:x/>`, ""},
	{`<a>1</a><q:x/><b>2</b>`, "cvc-complex-content"},
	{`<a>1</a><q:x/>`, "cvc-complex-content"},
}

// kindsRows are kinds' contents, u?, of a union, e?, of empty content, r?, of
// xs:anyType itself, and f?, of empty content with an {attribute wildcard},
// among children of any name, skip.
var kindsRows = []contentRow{
	{`<u>1</u><e/><r k="v">t</r><f k="v"/>`, ""},
	{`<u k="v">1</u>`, "cvc-type"},
	{`<u>1</u><u k="v">1</u>`, ""},
	{`<e k="v"/>`, "cvc-complex-type"},
	{`<f/><e k="v"/>`, ""},
	{`<f>t</f>`, "cvc-complex-type"},
	{`<f/><f>t</f>`, ""},
}

// summedRows are summed's contents, a ref to g? among children of any name, skip.
var summedRows = []contentRow{
	{`<gm>1</gm><g>x</g>`, ""},
	{`<gm k="v">1</gm>`, "cvc-type"},
	{`<g k="v">1</g>`, "cvc-type"},
	{`<gm>1</gm><gm k="v">1</gm>`, ""},
	{`<ga>1</ga>`, "cvc-elt"},
}

// chosenRows are chosen's contents, a?, (c | d{1,2}) among children of any name,
// skip.
var chosenRows = []contentRow{
	{`<z/><a>1</a><z/><c>1</c><z/>`, ""},
	{`<c>1</c><d>x</d><c>x</c>`, ""},
	{`<d>1</d><d>x</d>`, "cvc-type"},
	{`<d>1</d><z/><d>2</d><d>x</d>`, ""},
	{`<c k="v">1</c><d>1</d>`, "cvc-type"},
	{`<d>1</d><d k="v">1</d>`, "cvc-type"},
	{`<c>1</c><a k="v">1</a>`, ""},
	{`<z/>`, "cvc-complex-content"},
}

// runsRows are runs' contents, a{2,3}, b+ among children of any name, skip.
var runsRows = []contentRow{
	{`<a>1</a><z/><a>2</a><b>1</b><z/><b>2</b>`, ""},
	{`<a>1</a><a>2</a><a>3</a><a>x</a><b>1</b>`, ""},
	{`<a>1</a><z/><b>1</b>`, "cvc-complex-content"},
	{`<a>1</a><a k="v">2</a><a>3</a><b>1</b>`, "cvc-type"},
	{`<a>1</a><a>2</a><b>1</b><b k="v">1</b>`, "cvc-type"},
}

// runsHeld are runs' contents codec.Decode decodes and DecodeRuns leaves
// undecided: b, ahead of the second a its content requires, is the {open
// content}'s.
var runsHeld = []string{`<a>1</a><b>x</b><a>2</a><b>1</b>`}

// trailRows are trail's contents, a+, b? among children of any name, skip: a is
// the {open content}'s behind b alone.
var trailRows = []contentRow{
	{`<a>1</a><b>1</b><a>x</a><b>x</b>`, ""},
	{`<a>1</a><z/><a>2</a>`, ""},
	{`<a>1</a><a>x</a>`, "cvc-type"},
}

// lateRows are late's contents, a, b+ among children of any name, skip: b is the
// {open content}'s ahead of a alone.
var lateRows = []contentRow{
	{`<b>x</b><a>1</a><b>1</b>`, ""},
	{`<a>1</a><b>x</b>`, "cvc-type"},
}

// misfitRows are misfit's contents, n?, of xs:boolean, among children of any
// name, lax, the top-level n being of xs:int, no substitute for the type that
// governs an n (key-governing-ed clause 4.3).
var misfitRows = []contentRow{
	{`<n>true</n>`, ""},
	{`<n>true</n><n>5</n>`, "cvc-type"},
}

// wideRows are wide's contents, a{0,16} among children of any name, skip, and
// widerRows wider's, a{0,17}, whose 18th a is one more than openAttributes asks
// of.
var wideRows = []contentRow{
	{strings.Repeat(`<a>1</a>`, 16) + `<a>x</a>`, ""},
	{strings.Repeat(`<a>1</a>`, 15) + `<a>x</a>`, "cvc-type"},
}
var widerRows = []contentRow{
	{strings.Repeat(`<a>1</a>`, 17) + `<z/>`, ""},
}
var widerHeld = []string{strings.Repeat(`<a>1</a>`, 17) + `<a>x</a>`}

// definedRows are defined's contents, a? among children no top-level
// declaration names, skip.
var definedRows = []contentRow{
	{`<a>1</a><a>x</a><zz/>`, ""},
	{`<n>1</n>`, "cvc-complex-content"},
}

// siblingRows are sibling's contents, a? among children no declaration its
// content holds names, skip.
var siblingRows = []contentRow{
	{`<a>1</a><zz/><n>x</n>`, ""},
	{`<a>1</a><a>1</a>`, "cvc-complex-content"},
}

// namedRows are named's contents, one openContent and then children of ##other.
var namedRows = []contentRow{
	{`<openContent>1</openContent><q:openContent/>`, ""},
	{`<openContent>x</openContent>`, "cvc-type"},
}

// allFreeRows are allFree's contents, a and b? in any order among children of any
// name, skip, and allEndRows allEnd's, the same of {mode} suffix.
var allFreeRows = []contentRow{
	{`<z/><b>1</b><z/><a>1</a><z/>`, ""},
	{`<a>1</a><a>x</a><b>1</b>`, ""},
	{`<b>1</b><z/>`, "cvc-complex-content"},
	{`<z/><a k="v">1</a>`, "cvc-type"},
	{`<a>1</a><b k="v">1</b>`, "cvc-type"},
}
var allEndRows = []contentRow{
	{`<b>1</b><a>1</a><z/>`, ""},
	{`<a>1</a><z/><b>x</b>`, ""},
	{`<b>1</b><z/><a>1</a>`, "cvc-complex-content"},
	{`<z/>`, "cvc-complex-content"},
}

// nestRows are nest's contents, t+, each of skipFree's shape, deepRows deep's,
// one v of one such t, and nestEndRows nestEnd's, one t of otherEnd's.
var nestRows = []contentRow{
	{`<t><z><z>t</z></z><a>1</a><a>x</a></t><t/>`, ""},
	{`<t><a>1</a></t><t><a>x</a></t>`, "cvc-type"},
	{`<t><a k="v">1</a></t>`, "cvc-type"},
	{`<z/>`, "cvc-complex-content"},
}
var deepRows = []contentRow{
	{`<v><t><z/><a>1</a><a>x</a></t></v>`, ""},
	{`<v><t><a>x</a></t></v>`, "cvc-type"},
}
var nestEndRows = []contentRow{
	{`<t><a>1</a><q:x><q:y>t</q:y></q:x></t>`, ""},
	{`<t><a>1</a><q:x/><b>2</b></t>`, "cvc-complex-content"},
	{`<t><q:x/></t>`, "cvc-complex-content"},
}

// nilFreeRows are the contents of a nilFree that is not nilled, skipFree's, and
// nilFreeNilled those of a nilled one, which holds no child, the {open
// content}'s among them (cvc-elt clause 3.2.3.1).
var nilFreeRows = []contentRow{
	{`<z/><a>1</a><a>x</a>`, ""},
	{`<a>x</a>`, "cvc-type"},
}
var nilFreeNilled = []contentRow{
	{``, ""},
	{`<!--c-->`, ""},
	{`<z/>`, "cvc-elt"},
	{`<a>1</a><z/>`, "cvc-elt"},
	{` `, "cvc-elt"},
}

// nilEndRows are the contents of a nilEnd that is not nilled, otherEnd's, and
// nilEndNilled those of a nilled one, whose a is not tested (cvc-complex-type
// clause 1).
var nilEndRows = []contentRow{
	{`<a>1</a><q:x/>`, ""},
	{`<a>1</a><q:x/><b>2</b>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
}
var nilEndNilled = []contentRow{
	{``, ""},
	{`<q:x/>`, "cvc-elt"},
}

// nilNestRows are nilNest's contents, t+, each nillable of skipFree's shape,
// and nilNestEndRows nilNestEnd's, one nillable t of otherEnd's with an
// {attribute wildcard}.
var nilNestRows = []contentRow{
	{`<t xsi:nil="true"/><t><z/><a>1</a><a>x</a></t><t xsi:nil="false"><z/></t>`, ""},
	{`<t xsi:nil="true"><z/></t>`, "cvc-elt"},
	{`<t xsi:nil="0"><a>x</a></t>`, "cvc-type"},
	{`<t xsi:nil="true" k="v"/>`, "cvc-complex-type"},
}
var nilNestEndRows = []contentRow{
	{`<t xsi:nil="true" k="v"/>`, ""},
	{`<t k="v" xsi:nil="0"><a>1</a><q:x/></t>`, ""},
	{`<t xsi:nil="true"><q:x/></t>`, "cvc-elt"},
	{`<t xsi:nil="false"><q:x/></t>`, "cvc-complex-content"},
	{`<t><a>1</a><q:x/><b>2</b></t>`, "cvc-complex-content"},
}

// nilBesideRows are nilBeside's contents, a?, of xs:int, and f?, of empty
// content with an {attribute wildcard}, each nillable, among children of any
// name, skip, and nilBesideEndRows nilBesideEnd's, the same of {mode} suffix: a
// child of either the {open content} takes is held raw, its xsi:nil unread.
var nilBesideRows = []contentRow{
	{`<z/><a xsi:nil="true"/><z/><a xsi:nil="true">x</a>`, ""},
	{`<a>1</a><f xsi:nil="1" k="v"/><f xsi:nil="x">t</f>`, ""},
	{`<z/><a xsi:nil="true">1</a>`, "cvc-elt"},
	{`<z/><a xsi:nil="true" k="v"/>`, "cvc-type"},
	{`<a xsi:nil="true"/><f xsi:nil="true">t</f>`, "cvc-elt"},
}
var nilBesideEndRows = []contentRow{
	{`<a xsi:nil="true"/><z/><f xsi:nil="x">t</f>`, ""},
	{`<z/><a xsi:nil="true">x</a>`, ""},
	{`<a xsi:nil="true">1</a><z/>`, "cvc-elt"},
	{`<a xsi:nil="true" k="v"/><z/>`, "cvc-type"},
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
// element; attributes, those that element carries, as document takes them; its
// rows; held, the contents codec.Decode decodes and the entry
// leaves undecided; and check, which runs checkEntry on doc and names
// codec.Decode's outcome on it.
type entry struct {
	local      string
	attributes string
	rows       []contentRow
	held       []string
	check      func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with options.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, held []string, options ...codec.Option) entry {
	return entry{local, "", rows, held, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// nilled is e, of a nillable declaration, on a nilled document element, whose
// rows are rows.
func nilled(e entry, rows []contentRow) entry {
	return entry{e.local, ` xsi:nil="true"`, rows, nil, e.check}
}

// arms are the codec.WithBranches of the instantiation of Nillable over T and A.
func arms[T, A any]() codec.Option {
	return codec.WithBranches[Nillable[T, A]](Nilled[T, A]{}, Content[T, A]{})
}

// nilFree and nilEnd are the entries of a nillable declaration, whose nilled
// document elements entries holds too.
var (
	nilFree = entryOf("nilFree", DecodeNilFree, nilFreeRows, nil, arms[NilFree, struct{}]())
	nilEnd  = entryOf("nilEnd", DecodeNilEnd, nilEndRows, nil, arms[NilEnd, NilEndAttributes]())
)

// entries are the entries of w and of each type with an {open content}, in
// opencontents.xsd's order.
var entries = []entry{
	entryOf("w", DecodeW, wRows, wHeld),
	entryOf("otherFree", DecodeOtherFree, otherFreeRows, nil),
	entryOf("otherEnd", DecodeOtherEnd, otherEndRows, nil),
	entryOf("skipFree", DecodeSkipFree, skipFreeRows, nil),
	entryOf("skipEnd", DecodeSkipEnd, skipEndRows, nil),
	entryOf("laxFree", DecodeLaxFree, laxFreeRows, laxHeld),
	entryOf("laxEnd", DecodeLaxEnd, laxEndRows, laxHeld),
	entryOf("strictFree", DecodeStrictFree, strictFreeRows, []string{`<zz/>`}),
	entryOf("misfit", DecodeMisfit, misfitRows, []string{`<n>true</n><n>1</n>`}),
	entryOf("shadowed", DecodeShadowed, shadowedRows, []string{`<w>1</w><w>2</w>`}),
	entryOf("narrowed", DecodeNarrowed, narrowedRows, []string{`<a>1</a>`}),
	entryOf("keptEnd", DecodeKeptEnd, keptEndRows, nil),
	entryOf("kinds", DecodeKinds, kindsRows, nil, codec.WithBranches[UUnion](UUnionInt(0), UUnionBoolean(false))),
	entryOf("summed", DecodeSummed, summedRows, []string{`<g>1</g><ga>1</ga>`}, codec.WithBranches[GSubstitutionGroup](GSubstitutionGroupG{}, GSubstitutionGroupGm{})),
	entryOf("chosen", DecodeChosen, chosenRows, nil, codec.WithBranches[ChosenChoice](ChosenChoiceC{}, ChosenChoiceD{})),
	entryOf("runs", DecodeRuns, runsRows, runsHeld),
	entryOf("trail", DecodeTrail, trailRows, nil),
	entryOf("late", DecodeLate, lateRows, nil),
	entryOf("wide", DecodeWide, wideRows, nil),
	entryOf("wider", DecodeWider, widerRows, widerHeld),
	entryOf("defined", DecodeDefined, definedRows, nil),
	entryOf("sibling", DecodeSibling, siblingRows, nil),
	entryOf("named", DecodeNamed, namedRows, nil),
	entryOf("allFree", DecodeAllFree, allFreeRows, nil),
	entryOf("allEnd", DecodeAllEnd, allEndRows, nil),
	entryOf("nest", DecodeNest, nestRows, nil),
	entryOf("deep", DecodeDeep, deepRows, nil),
	entryOf("nestEnd", DecodeNestEnd, nestEndRows, nil),
	nilFree,
	nilled(nilFree, nilFreeNilled),
	nilEnd,
	nilled(nilEnd, nilEndNilled),
	entryOf("nilNest", DecodeNilNest, nilNestRows, nil, arms[Free, struct{}]()),
	entryOf("nilNestEnd", DecodeNilNestEnd, nilNestEndRows, nil, arms[NilNestEndT, NilNestEndTAttributes]()),
	entryOf("nilBeside", DecodeNilBeside, nilBesideRows, nil, arms[int32, struct{}](), arms[NilBesideF, NilBesideFAttributes]()),
	entryOf("nilBesideEnd", DecodeNilBesideEnd, nilBesideEndRows, nil, arms[int32, struct{}](), arms[NilBesideEndF, NilBesideEndFAttributes]()),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows: each row's codec outcome is codec.Decode's, each valid document is
// decided to codec.Decode's value and each invalid one undecided, and each held
// content is one codec.Decode decodes and the entry leaves undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for _, row := range e.rows {
			doc := document(e.local, e.attributes, row.content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if decided != (row.codec == "") {
				t.Errorf("%q: %s's entry decides it: %t; the row's outcome is %q", doc, e.local, decided, row.codec)
			}
		}
		for _, content := range e.held {
			doc := document(e.local, e.attributes, content)
			if decided, outcome := e.check(t, schema, doc); decided || outcome != "" {
				t.Errorf("%q: %s's entry decides it: %t; codec.Decode's outcome is %q, want undecided and none", doc, e.local, decided, outcome)
			}
		}
	}
}

// words returns every string of at most n of letters, "" first.
func words(letters []string, n int) []string {
	all, last := []string{""}, []string{""}
	for range n {
		var next []string
		for _, w := range last {
			for _, l := range letters {
				next = append(next, w+l)
			}
		}
		all, last = append(all, next...), next
	}
	return all
}

// letters are the children TestDecodeWords strings together: a, valid, with an
// attribute, of a value that is no xs:int, nilled, and nilled of that value; b;
// a foreign element; and one in no namespace.
var letters = []string{`<a>1</a>`, `<a k="v">1</a>`, `<a>x</a>`, `<a xsi:nil="true"/>`, `<a xsi:nil="true">x</a>`, `<b>1</b>`, `<q:x/>`, `<x xmlns=""/>`}

// TestDecodeWords holds each entry to codec.Decode over every word of at most
// three letters: none decides a document codec.Decode charges, or to another
// value, and all but those of partial, w, which holds no element carrying
// xsi:nil, and those whose open contents are lax or strict and admit the name
// of a letter, leave undecided none codec.Decode decodes.
func TestDecodeWords(t *testing.T) {
	partial := []string{"w", "laxFree", "laxEnd", "strictFree", "misfit", "shadowed", "narrowed"}
	schema := parseSchema(t)
	for _, e := range entries {
		var decodes, held int
		for _, word := range words(letters, 3) {
			doc := document(e.local, e.attributes, word)
			decided, outcome := e.check(t, schema, doc)
			if outcome != "" {
				continue
			}
			decodes++
			if decided {
				continue
			}
			held++
			if !slices.Contains(partial, e.local) {
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			}
		}
		t.Logf("%s: codec.Decode decodes %d words, of which the entry leaves %d undecided", e.local, decodes, held)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which checkEntry
// accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, e.attributes, row.content))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
