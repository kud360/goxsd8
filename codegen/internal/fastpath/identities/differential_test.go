package identities

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's identities.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("identities.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// The mutations of codegen's fast.go the rows below name, each by its word:
// "early" tests a reference as it is read, against the ID values read so far;
// "member" has the idTable's bind accept a value it already holds, whichever
// element binds it; "valued" has it refuse one, whichever element binds it;
// "refless" has identityTest record no xs:IDREF; "selfish" records the content of an
// element of simple content on that element and not on its parent; "minted" has
// a nillableChild pass its content's function a new element in place of its own
// parent; "occurring" has each occurrence of a held sequence mint an element of
// its own; "nested" runs finish's test of the idTable on a document element that
// is not nilled alone; "shallow" has takesParent ask a nested type's own values
// alone, never its children's functions; "rootless" records the document
// element's own xs:ID values nowhere; and "first" has tabled and holdsRole ask
// the first child of each choiceBranch alone. A comment names some of the
// mutations the one row after it, or the rows it counts, fail under, not every
// one.

// documentRow is one document TestDecode compares an entry and codec.Decode
// on, by the attributes its document element carries and the content it holds,
// and codec.Decode's outcome on it, as codecOutcome names it: "" for a valid
// one, and otherwise the rule of codec's first violation.
type documentRow struct {
	attributes, content, codec string
}

// document is the document whose element, local in urn:identities, carries
// row's attributes and holds its content, xsi bound to the XML Schema Instance
// namespace.
func document(local string, row documentRow) []byte {
	return []byte(`<` + local + ` xmlns="urn:identities" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"` + row.attributes + `>` + row.content + `</` + local + `>`)
}

// crossRows are cross's documents, an xs:ID i? and any number of m of M beside
// an xs:IDREF to.
var crossRows = []documentRow{
	{``, `<m id="a"/><m to="a"/>`, ""},
	// Fails under refless.
	{``, `<m id="a"/><m to="b"/>`, "cvc-id"},
	// These four fail under early.
	{``, `<m to="a"/><m id="a"/>`, ""},
	{` to="a"`, `<m id="a"/>`, ""},
	{` to="a"`, `<m><i>a</i></m>`, ""},
	{``, `<m><r> a</r></m><m id=" a "/>`, ""},
	{``, `<m id="a"/><m id="b"/>`, ""},
	// Fails under member.
	{``, `<m id="a"/><m id="a"/>`, "cvc-id"},
	// These two fail under valued: one element is bound, by two attributes, and
	// by an attribute and a child.
	{``, `<m id="a" id2="a"/>`, ""},
	{``, `<m id="a"><i>a</i></m>`, ""},
	// An ID of the document element's own beside a nested one: the first fails
	// under rootless, and so does the second.
	{``, `<i>a</i><m id="a"/>`, "cvc-id"},
	{``, `<i>a</i><m to="a"/>`, ""},
	{``, `<m><i>a</i></m><m><r>a</r></m>`, ""},
	{``, `<m><r>a</r></m>`, "cvc-id"},
	{``, `<m><i>a</i></m><m><i>a</i></m>`, "cvc-id"},
	{``, `<m id="1"/>`, "cvc-attribute"},
}

// deepRows are deep's documents, one or more mid, of no value of either role,
// each of one m of M, beside an xs:IDREF to: under shallow no DecodeDeep
// compiles.
var deepRows = []documentRow{
	{` to="a"`, `<mid><m id="a"/></mid>`, ""},
	{` to="b"`, `<mid><m id="a"/></mid>`, "cvc-id"},
	{``, `<mid><m id="a"/></mid><mid><m to="a"/></mid>`, ""},
	{``, `<mid><m id="a"/></mid><mid><m id="a"/></mid>`, "cvc-id"},
}

// valuesRows are values' documents, v of V and then p of P, which holds v and
// w: the content of each v binds the element holding it (§3.17.5.2 iib-binding
// clause 2).
var valuesRows = []documentRow{
	// The first two fail under selfish.
	{``, `<v>a</v><v>a</v>`, ""},
	{``, `<p><v>a</v><v> a </v></p>`, ""},
	{``, `<p><v>a</v></p><p><v>a</v></p>`, "cvc-id"},
	{``, `<v>a</v><p><v>a</v></p>`, "cvc-id"},
	// The content binds p and the attribute v: the second fails under selfish.
	{``, `<p><v id="b">a</v></p>`, ""},
	{``, `<p><v id="a">a</v></p>`, "cvc-id"},
	{``, `<p><w>a</w></p><p><v>a</v></p>`, ""},
	{``, `<p><v>a</v><w>b</w></p>`, "cvc-id"},
	{``, `<p><v id="a">b</v><w>a</w><w>b</w></p>`, ""},
}

// picksRows are the documents of picks, whose q is of Q, and, its q an f, of
// flat: i of xs:ID, r of xs:IDREF and q, a choice of i and r, in any order.
func picksRows(q string) []documentRow {
	nest := func(content string) string { return `<` + q + `>` + content + `</` + q + `>` }
	return []documentRow{
		// These two fail under valued.
		{``, `<i>a</i><i>a</i>`, ""},
		{``, nest(`<i>a</i><r>a</r><i>a</i>`), ""},
		{``, nest(`<i>a</i><i>a</i>`) + nest(`<i>a</i>`), "cvc-id"},
		{``, `<i>a</i>` + nest(`<i>a</i>`), "cvc-id"},
		{``, `<r>a</r>` + nest(`<i>a</i>`), ""},
		{``, nest(`<r>a</r>`) + `<i>a</i>`, ""},
		{``, `<r>a</r>`, "cvc-id"},
		{``, nest(`<r>a</r>`), "cvc-id"},
		{``, nest(`<i>a</i>`) + nest(`<r>b</r>`), "cvc-id"},
	}
}

// slotRows are slot's documents, a choice of i, of xs:ID, and r, of xs:IDREF,
// ahead of an optional z, beside an xs:ID id.
var slotRows = []documentRow{
	{``, `<i>a</i><z>1</z>`, ""},
	{` id="a"`, `<i>a</i>`, ""},
	{` id="a"`, `<r>a</r>`, ""},
	{` id="a"`, `<r>b</r>`, "cvc-id"},
	{``, `<r>a</r>`, "cvc-id"},
}

// slotsRows are slots' documents, an optional z ahead of a choice of k, of M,
// and y.
var slotsRows = []documentRow{
	{``, `<k id="a" to="a"/>`, ""},
	{``, `<z>1</z><y>2</y>`, ""},
	{``, `<k id="a" to="b"/>`, "cvc-id"},
}

// heldRows are held's documents, a sequence of i, of xs:ID, and r?, of
// xs:IDREF, occurring one or more times.
var heldRows = []documentRow{
	{``, `<i>a</i><r>a</r><i>b</i>`, ""},
	{``, `<i>a</i><r>b</r><i>b</i>`, ""},
	{``, `<i>a</i><r>b</r>`, "cvc-id"},
	// Two occurrences and one element: fails under occurring.
	{``, `<i>a</i><i>a</i>`, ""},
}

// heldNestRows are heldNest's documents, one or more h of held's content.
var heldNestRows = []documentRow{
	{``, `<h><i>a</i><r>b</r></h><h><i>b</i></h>`, ""},
	// Fails under occurring.
	{``, `<h><i>a</i><i>a</i></h>`, ""},
	{``, `<h><i>a</i></h><h><i>a</i></h>`, "cvc-id"},
	{``, `<h><i>a</i><r>b</r></h>`, "cvc-id"},
}

// heldAllRows are heldAll's documents, an optional all of i, of xs:ID, and r?,
// of xs:IDREF.
var heldAllRows = []documentRow{
	{``, `<r>a</r><i>a</i>`, ""},
	{``, ``, ""},
	{``, `<r>b</r><i>a</i>`, "cvc-id"},
}

// soleRows are sole's documents, a choice of z and of a sequence of y, i?, of
// xs:ID, and r?, of xs:IDREF, and only's, a sequence of that choice alone.
var soleRows = []documentRow{
	{``, `<z>1</z>`, ""},
	{``, `<y>1</y><i>a</i><r>a</r>`, ""},
	// These two fail under first, of sole and of only alike.
	{``, `<y>1</y><i>a</i><r>b</r>`, "cvc-id"},
	{``, `<y>1</y><r>a</r>`, "cvc-id"},
}

// groupsRows are groups' documents, a choice of g, of J, and of sole's
// sequence, one or more times, J one of z and of that sequence, one or more
// times.
var groupsRows = []documentRow{
	// One element, bound by an i in each of two occurrences: these two fail
	// under valued.
	{``, `<y>1</y><i>a</i><y>1</y><i>a</i>`, ""},
	{``, `<g><y>1</y><i>a</i><z>2</z><y>1</y><i>a</i></g>`, ""},
	// Fails under early.
	{``, `<y>1</y><r>b</r><y>1</y><i>b</i>`, ""},
	{``, `<g><y>1</y><r>b</r></g><y>1</y><i>b</i>`, ""},
	{``, `<y>1</y><r>b</r><g><y>1</y><i>b</i></g>`, ""},
	// These two fail under member.
	{``, `<g><y>1</y><i>a</i></g><g><y>1</y><i>a</i></g>`, "cvc-id"},
	{``, `<y>1</y><i>a</i><g><z>1</z><y>1</y><i>a</i></g>`, "cvc-id"},
	// These two fail under refless.
	{``, `<y>1</y><i>a</i><r>b</r>`, "cvc-id"},
	{``, `<g><y>1</y><i>a</i></g><g><y>1</y><r>b</r></g>`, "cvc-id"},
}

// loneRows are lone's documents, sole's choice ahead of any number of n, of N,
// a choice of z and of a sequence of y and a choice of i, of xs:ID, r, of
// xs:IDREF, and v, of V.
var loneRows = []documentRow{
	{``, `<y>1</y><i>a</i><r>a</r>`, ""},
	{``, `<y>1</y><r>a</r><n><y>1</y><i>a</i></n>`, ""},
	{``, `<z>1</z><n><y>1</y><r>a</r></n><n><z>1</z></n><n><y>1</y><v>a</v></n>`, ""},
	{``, `<z>1</z><n><y>1</y><v id="b">a</v></n><n><y>1</y><r>b</r></n>`, ""},
	{``, `<y>1</y><r>a</r>`, "cvc-id"},
	{``, `<z>1</z><n><y>1</y><r>a</r></n>`, "cvc-id"},
	// These three fail under member.
	{``, `<y>1</y><i>a</i><n><y>1</y><i>a</i></n>`, "cvc-id"},
	{``, `<z>1</z><n><y>1</y><i>a</i></n><n><y>1</y><v>a</v></n>`, "cvc-id"},
	{``, `<z>1</z><n><y>1</y><v id="a">a</v></n>`, "cvc-id"},
}

// nilsRows are nils' documents, any number of i, of xs:ID, r, of xs:IDREF, v,
// of V, and m, of M, each nillable.
var nilsRows = []documentRow{
	{``, `<i>a</i><r>a</r>`, ""},
	{``, `<i xsi:nil="false">a</i><i>a</i>`, ""},
	{``, `<r>a</r>`, "cvc-id"},
	// A nilled one binds and refers to nothing.
	{``, `<i xsi:nil="true"/><r>a</r>`, "cvc-id"},
	{``, `<i xsi:nil="true"/><r xsi:nil="true"/>`, ""},
	// Fails under minted.
	{``, `<v>a</v><v>a</v>`, ""},
	{``, `<v id="a">a</v>`, "cvc-id"},
	{``, `<i>a</i><m id="a"/>`, "cvc-id"},
	{``, `<r>a</r><m><i>a</i></m>`, ""},
	// The attributes of a nilled one bind it and refer.
	{``, `<r>a</r><m xsi:nil="true" id="a"/>`, ""},
	{``, `<r>a</r><v xsi:nil="true" id="a"/>`, ""},
	{``, `<m xsi:nil="true" id="a"/><m xsi:nil="true" id="a"/>`, "cvc-id"},
	{``, `<i>a</i><m xsi:nil="true" id="a"/>`, "cvc-id"},
	{``, `<m xsi:nil="true" to="a"/>`, "cvc-id"},
}

// nilRootRows are nilRoot's documents, one or more m of M in a nillable
// document element of an xs:ID id and an xs:IDREF to.
var nilRootRows = []documentRow{
	{` xsi:nil="true" id="a" to="a"`, ``, ""},
	// Fails under nested.
	{` xsi:nil="true" id="a" to="b"`, ``, "cvc-id"},
	{` to="a"`, `<m id="a"/>`, ""},
	{` id="a" to="a"`, `<m id="a"/>`, "cvc-id"},
	{` to="b"`, `<m id="a"/>`, "cvc-id"},
}

// defsRows are defs' documents, d, whose xs:ID id has the default a, e, whose
// xs:IDREF to does, and r, of xs:IDREF.
var defsRows = []documentRow{
	{``, `<d/><r>a</r>`, ""},
	{``, `<d/><d/>`, "cvc-id"},
	{``, `<d/><d id="a"/>`, "cvc-id"},
	{``, `<d/><d id="b"/><e/><r>b</r>`, ""},
	{``, `<d id="b"/><r>a</r>`, "cvc-id"},
	{``, `<e/>`, "cvc-id"},
	{``, `<d id="b"/><e to="b"/>`, ""},
}

// openRows are open's documents, one or more t beside an xs:IDREF to, the lax
// {open content} of each admitting nid, of xs:ID, and nids, a list of it.
var openRows = []documentRow{
	{` to="a"`, `<t><nid>a</nid><a>1</a><nid> a </nid></t>`, ""},
	{``, `<t><nid>a</nid></t><t><nid>b</nid></t>`, ""},
	{``, `<t><nid>a</nid></t><t><nid>a</nid></t>`, "cvc-id"},
	{` to="b"`, `<t><nids>a b</nids></t><t/>`, ""},
	{``, `<t><nids>a b</nids></t><t><nid>b</nid></t>`, "cvc-id"},
	{` to="b"`, `<t><nid>a</nid></t>`, "cvc-id"},
}

// subsRows are subs' documents, one or more of the head g and its member gm,
// each of M.
var subsRows = []documentRow{
	{``, `<gm to="a"/><g id="a"/>`, ""},
	{``, `<g id="a"/><gm id="a"/>`, "cvc-id"},
	{``, `<gm to="a"/>`, "cvc-id"},
}

// gRows are g's and gm's documents, each a document element of M.
var gRows = []documentRow{
	{` id="a" id2="a" to="a"`, ``, ""},
	{` id="a" to="b"`, `<i>c</i>`, "cvc-id"},
	{` id="a"`, `<i>b</i><r>b</r>`, ""},
}

// uniqRows are uniq's documents, one or more m of M and any number of r, of
// xs:IDREF and nillable, a unique over the r child of each m and one over each
// r's value.
var uniqRows = []documentRow{
	{``, `<m id="a"><r>a</r></m><m id="b"><r>b</r></m><r>a</r><r>b</r>`, ""},
	{``, `<m id="a"><r>a</r></m><m><r>a</r></m>`, "cvc-identity-constraint"},
	{``, `<m id="a"/><r>a</r><r>a</r>`, "cvc-identity-constraint"},
	{``, `<m id="a"/><r xsi:nil="true"/><r>a</r><r xsi:nil="true"/>`, ""},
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
// seam", codec.Decode called with options, the WithBranches option of each
// sealed interface T holds, and reports whether decode decided doc.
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
		t.Errorf("%q: the entry of %T decides %#v, codec.Decode gives (%#v, %v)", doc, got, got, want, cerr)
	}
	return true
}

// entry is one declaration's entry under test: the local name of its
// document element, its rows, and check, which runs checkEntry on doc and
// names codec.Decode's outcome on it.
type entry struct {
	local string
	rows  []documentRow
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, whose sealed
// interfaces' branches the options give.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []documentRow, options ...codec.Option) entry {
	return entry{local, rows, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// nillableOf is the option of the sealed Nillable[T, A].
func nillableOf[T, A any]() codec.Option {
	return codec.WithBranches[Nillable[T, A]](Nilled[T, A]{}, Content[T, A]{})
}

// entries are the entries, in identities.xsd's order.
var entries = []entry{
	entryOf("cross", DecodeCross, crossRows),
	entryOf("deep", DecodeDeep, deepRows),
	entryOf("values", DecodeValues, valuesRows),
	entryOf("picks", DecodePicks, picksRows("q"), codec.WithBranches[PicksChoice](PicksChoiceI{}, PicksChoiceR{}, PicksChoiceQ{}), codec.WithBranches[QChoice](QChoiceI{}, QChoiceR{})),
	entryOf("flat", DecodeFlat, picksRows("f"), codec.WithBranches[FlatChoice](FlatChoiceI{}, FlatChoiceR{}, FlatChoiceF{}), codec.WithBranches[FChoice](FChoiceI{}, FChoiceR{})),
	entryOf("slot", DecodeSlot, slotRows, codec.WithBranches[SlotChoice](SlotChoiceI{}, SlotChoiceR{})),
	entryOf("slots", DecodeSlots, slotsRows, codec.WithBranches[SlotsChoice](SlotsChoiceK{}, SlotsChoiceY{})),
	entryOf("held", DecodeHeld, heldRows),
	entryOf("heldNest", DecodeHeldNest, heldNestRows),
	entryOf("heldAll", DecodeHeldAll, heldAllRows),
	entryOf("sole", DecodeSole, soleRows, codec.WithBranches[Sole](SoleZ{}, SoleSequence{})),
	entryOf("only", DecodeOnly, soleRows, codec.WithBranches[OnlyChoice](OnlyChoiceZ{}, OnlyChoiceSequence{})),
	entryOf("groups", DecodeGroups, groupsRows, codec.WithBranches[GroupsChoice](GroupsChoiceG{}, GroupsChoiceSequence{}), codec.WithBranches[JChoice](JChoiceZ{}, JChoiceSequence{})),
	entryOf("lone", DecodeLone, loneRows, codec.WithBranches[LoneChoice](LoneChoiceZ{}, LoneChoiceSequence{}), codec.WithBranches[N](NZ{}, NSequence{}), codec.WithBranches[NChoice](NChoiceI{}, NChoiceR{}, NChoiceV{})),
	entryOf("nils", DecodeNils, nilsRows, nillableOf[string, struct{}](), nillableOf[V, VAttributes](), nillableOf[M, MAttributes]()),
	entryOf("nilRoot", DecodeNilRoot, nilRootRows, nillableOf[NilRoot, NilRootAttributes]()),
	entryOf("defs", DecodeDefs, defsRows),
	entryOf("open", DecodeOpen, openRows),
	entryOf("g", DecodeG, gRows),
	entryOf("gm", DecodeGm, gRows),
	entryOf("subs", DecodeSubs, subsRows, codec.WithBranches[GSubstitutionGroup](GSubstitutionGroupG{}, GSubstitutionGroupGm{})),
	entryOf("uniq", DecodeUniq, uniqRows, nillableOf[string, struct{}]()),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows, no document repeated among them: each row's codec outcome is
// codec.Decode's, each valid document is decided to codec.Decode's value and
// each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		var docs []string
		for _, row := range e.rows {
			doc := document(e.local, row)
			docs = append(docs, string(doc))
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if decided != (row.codec == "") {
				t.Errorf("%q: %s's entry decides it %t, codec.Decode's outcome is %q", doc, e.local, decided, outcome)
			}
		}
		if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(docs) {
			t.Errorf("%s: %d distinct documents among %d rows", e.local, distinct, len(docs))
		}
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which
// checkEntry accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, row))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
