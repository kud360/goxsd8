package constraints

import (
	"errors"
	"math"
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

// parseSchema parses this package's constraints.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("constraints.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// The mutations of codegen the rows below name, each by its word: "zeroed"
// drops the body of startSource's supplied statements, leaving an absent use's field its
// zero value; "supplied" makes the absence of every use with an effective value
// constraint an absentSupplied, whatever its {required}; "eager" writes the
// supplied statements ahead of the loop over the attributes; "unfixed" drops
// fixedChain's stage; "checked" gives a default constraint fixedChain's stage;
// "bare" gives a fixed chain that stage alone, without the type's own patterns
// and stages; and "literal" has fixedValue's stage compare the lexical, byte for
// byte, with the canonical form. A comment names some of the mutations the one
// row after it, or the rows it counts, fail under, not every one.

// documentRow is one document TestDecode compares an entry and codec.Decode
// on, by the attributes its document element carries, the content it holds and
// the names of the unparsed entities its DTD declares, and codec.Decode's
// outcome on it, as codecOutcome names it: "" for a valid one, and otherwise
// the rule of codec's first violation.
type documentRow struct {
	attributes, content, codec string
	entities                   []string
}

// document is the document whose element, local in urn:constraints, carries
// row's attributes and holds its content, the prefix c bound to
// urn:constraints and xsi to the XML Schema Instance namespace.
func document(local string, row documentRow) []byte {
	var dtd string
	if len(row.entities) > 0 {
		dtd = `<!DOCTYPE ` + local + ` [<!NOTATION n SYSTEM "n">`
		for _, e := range row.entities {
			dtd += `<!ENTITY ` + e + ` SYSTEM "e" NDATA n>`
		}
		dtd += `]>`
	}
	return []byte(dtd + `<` + local + ` xmlns="urn:constraints" xmlns:c="urn:constraints" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"` + row.attributes + `>` + row.content + `</` + local + `>`)
}

// strsRows are strs' documents: d of the default a "b\, f and r fixed a b.
var strsRows = []documentRow{
	// d and f absent: fails under zeroed.
	{` r="a b"`, ``, "", nil},
	{` d='a "b\' f="a b" r="a b"`, ``, "", nil},
	// d differing from its default: fails under checked.
	{` d="z" r="a b"`, ``, "", nil},
	{` d="" r="a b"`, ``, "", nil},
	// xs:string preserves white space, so neither of these two equals a b: they
	// fail under unfixed.
	{` f="a  b" r="a b"`, ``, "cvc-au", nil},
	{` r=" a b"`, ``, "cvc-au", nil},
	// r absent, which its constraint does not supply (key-dflt-att): fails
	// under supplied.
	{``, ``, "cvc-complex-type", nil},
}

// intsRows are ints' documents: d of the default 05, f and r fixed 1.
var intsRows = []documentRow{
	// Fails under zeroed.
	{` r="1"`, ``, "", nil},
	// 01 and +1 equal 1 in the value space: fails under literal.
	{` f="01" r=" +1"`, ``, "", nil},
	// Fails under checked.
	{` d="6" r="1"`, ``, "", nil},
	// Fails under unfixed.
	{` f="2" r="1"`, ``, "cvc-au", nil},
	{` r="2"`, ``, "cvc-au", nil},
	{` f="x" r="1"`, ``, "cvc-attribute", nil},
	{` d="x" r="1"`, ``, "cvc-attribute", nil},
	// Fails under supplied.
	{` d="1" f="1"`, ``, "cvc-complex-type", nil},
}

// anysRows are anys' documents, of xs:anySimpleType: d of the default " 1 ",
// f and r fixed 1.
var anysRows = []documentRow{
	// d is supplied with its white space, which key-nv preserves: fails under
	// zeroed.
	{` r="1"`, ``, "", nil},
	{` d="1" f="1" r="1"`, ``, "", nil},
	// Fails under checked.
	{` d="z" r="1"`, ``, "", nil},
	// Fails under unfixed.
	{` f="2" r="1"`, ``, "cvc-au", nil},
	{` r="z"`, ``, "cvc-au", nil},
	// Fails under supplied.
	{``, ``, "cvc-complex-type", nil},
}

// refsRows are refs' documents, whose uses c:gd and c:gf have the constraints
// of the declarations they name, default 7 and fixed 7.
var refsRows = []documentRow{
	// Fails under zeroed.
	{``, ``, "", nil},
	// Fails under checked, for c:gd, and under literal, for c:gf.
	{` c:gd="8" c:gf="07"`, ``, "", nil},
	// The declaration's fixed value, no use's: fails under unfixed.
	{` c:gf="8"`, ``, "cvc-attribute", nil},
}

// overRows are over's documents, whose use's own default 9 takes the place of
// its declaration's 7: reading the declaration's alone fails the first.
var overRows = []documentRow{
	{``, ``, "", nil},
	{` c:gd="7"`, ``, "", nil},
}

// ownRows are own's documents, whose use and declaration are each fixed 7.
var ownRows = []documentRow{
	{``, ``, "", nil},
	{` c:gf="07"`, ``, "", nil},
	{` c:gf="8"`, ``, "cvc-attribute", nil},
}

// mustRows are must's documents, whose required use has its declaration's
// default 7, which supplies nothing: the second fails under supplied.
var mustRows = []documentRow{
	{` c:gd="8"`, ``, "", nil},
	{``, ``, "cvc-complex-type", nil},
}

// outerRows are outer's documents, whose child m has a use k of the default 5,
// and whose child n has k fixed 1 and d of the default x.
var outerRows = []documentRow{
	// These three fail under zeroed.
	{``, `<m/>`, "", nil},
	{``, `<m k="6"><n/></m>`, "", nil},
	{``, `<m><n k="01" d="y"/></m><m/>`, "", nil},
	// Fails under unfixed.
	{``, `<m><n k="2"/></m>`, "cvc-au", nil},
	{``, `<m k="x"/>`, "cvc-attribute", nil},
}

// boolsRows are bools' documents: t fixed true, f fixed 0 and d of the default
// 1. Swapping a boolStages' two tests fails every row but the last three.
var boolsRows = []documentRow{
	// Fails under zeroed.
	{``, ``, "", nil},
	// Fails under literal.
	{` t="1" f="false" d="0"`, ``, "", nil},
	{` t="true" f="0" d="false"`, ``, "", nil},
	// These two fail under unfixed.
	{` t="0"`, ``, "cvc-au", nil},
	{` f="1"`, ``, "cvc-au", nil},
	{` t="yes"`, ``, "cvc-attribute", nil},
}

// kindsRows are kinds' documents: date, dtd, ymd and pd have a default over
// xs:date, xs:dayTimeDuration, xs:yearMonthDuration and xs:precisionDecimal,
// and dec, hex, dur, dtdf, ymdf and atom are fixed, 1.50 over xs:decimal, 0a
// over xs:hexBinary, PT1H over xs:duration and xs:dayTimeDuration, P1Y over
// xs:yearMonthDuration and 1 over xs:anyAtomicType.
var kindsRows = []documentRow{
	// Fails under zeroed.
	{``, ``, "", nil},
	// Fails under checked, over each of the four kinds.
	{` date="2021-01-02" dtd="PT1S" ymd="P1M" pd="INF"`, ``, "", nil},
	// Fails under literal.
	{` dec="1.5" hex="0A" dur="PT60M" dtdf="PT60M" ymdf="P12M" atom="1"`, ``, "", nil},
	// These six fail under unfixed.
	{` dec="1.51"`, ``, "cvc-au", nil},
	{` hex="0b"`, ``, "cvc-au", nil},
	{` dur="PT61M"`, ``, "cvc-au", nil},
	{` dtdf="PT2H"`, ``, "cvc-au", nil},
	{` ymdf="P13M"`, ``, "cvc-au", nil},
	{` atom="2"`, ``, "cvc-au", nil},
	{` date="x"`, ``, "cvc-attribute", nil},
}

// preciseRows are precise's documents, whose uses are fixed over
// xs:precisionDecimal: one 1, zero 0, nan NaN, s 5 under
// maxScale 1 and p 5 under the pattern [0-9.]{1,3}.
var preciseRows = []documentRow{
	{``, ``, "", nil},
	// Fails under literal, over one and zero by an equal value of another
	// ·scale· or ·sign·, and over nan where the stage is of equality alone.
	{` one="1.0" zero="-0.00" nan="NaN" s="5.0" p="5.0"`, ``, "", nil},
	// These five fail under unfixed.
	{` one="1.01"`, ``, "cvc-au", nil},
	{` zero="NaN"`, ``, "cvc-au", nil},
	{` nan="1"`, ``, "cvc-au", nil},
	{` s="6"`, ``, "cvc-au", nil},
	{` p="6"`, ``, "cvc-au", nil},
	// Equal to 5, of ·scale· 2 and matched by no pattern: each fails under
	// bare.
	{` s="5.00"`, ``, "cvc-attribute", nil},
	{` p="5.00"`, ``, "cvc-attribute", nil},
}

// facetedRows are faceted's documents, whose k is fixed 5 under the pattern
// [0-9]{1,2}: 005 equals 5 and fails the pattern, so fails under bare.
var facetedRows = []documentRow{
	{``, ``, "", nil},
	{` k="05"`, ``, "", nil},
	{` k="005"`, ``, "cvc-attribute", nil},
	{` k="6"`, ``, "cvc-au", nil},
}

// unisRows are unis' documents, whose u is of the union of xs:int and
// xs:boolean and of the default true, a value of the second.
var unisRows = []documentRow{
	// Fails under zeroed, u then nil.
	{``, ``, "", nil},
	{` u="1"`, ``, "", nil},
	{` u="false"`, ``, "", nil},
	{` u="x"`, ``, "cvc-attribute", nil},
}

// idsRows are ids' documents, whose xs:ID i has the default a, and fids',
// whose i is fixed a: a supplied ID is in the ID table (sic-id, key-eas).
var idsRows = []documentRow{
	{``, ``, "", nil},
	// The first fails under zeroed.
	{` r="a"`, ``, "", nil},
	{` i="a" r="a"`, ``, "", nil},
	{` r="b"`, ``, "cvc-id", nil},
}

// idrefsRows are idrefs' documents, whose xs:IDREF r has the default a, which
// an absent r refers by (cvc-id clause 1).
var idrefsRows = []documentRow{
	{` i="a"`, ``, "", nil},
	{` i="b" r="b"`, ``, "", nil},
	// Leaving a supplied xs:IDREF unrecorded decides these two.
	{``, ``, "cvc-id", nil},
	{` i="b"`, ``, "cvc-id", nil},
}

// entsRows are ents' documents, whose xs:ENTITY e has the default a, which an
// absent e must have name an unparsed entity (cvc-simple-type clause 3).
var entsRows = []documentRow{
	{``, ``, "", []string{"a"}},
	// The default names no entity where e is present, which leaves it unread:
	// fails under eager.
	{` e="b"`, ``, "", []string{"b"}},
	// Dropping identityTest from the supplied statements decides these two.
	{``, ``, "cvc-complex-type", nil},
	{``, ``, "cvc-complex-type", []string{"b"}},
	{` e="b"`, ``, "cvc-attribute", []string{"a"}},
}

// rowsRows are rows' documents, under a unique over the @k of its children m,
// of the default 5: the field selects a node where k is absent
// (cvc-identity-constraint clause 3, Note).
var rowsRows = []documentRow{
	{``, `<m/>`, "", nil},
	{``, `<m/><m k="6"/>`, "", nil},
	// Fails under zeroed, m's two values then equal.
	{``, `<m/><m k="0"/>`, "", nil},
	// Fails under zeroed, m's two values then 0 and 5.
	{``, `<m/><m k="5"/>`, "cvc-identity-constraint", nil},
	{``, `<m/><m/>`, "cvc-identity-constraint", nil},
}

// keysRows are keys' documents, under a key over the @k of its children m and
// a keyref to it over the @k of its child q, each of the default 5.
var keysRows = []documentRow{
	{``, `<m/>`, "", nil},
	{``, `<m/><q/>`, "", nil},
	// These two fail under zeroed.
	{``, `<m/><q k="5"/>`, "", nil},
	{``, `<m k="5"/><q/>`, "", nil},
	{``, `<m/><m/>`, "cvc-identity-constraint", nil},
	{``, `<m k="6"/><q/>`, "cvc-identity-constraint", nil},
}

// bothRows are both's documents, under a unique whose one field selects @a, of
// the default 5, and the optional @b: the two at once are two nodes
// (cvc-identity-constraint clause 3), an absent a being one.
var bothRows = []documentRow{
	{``, ``, "", nil},
	{` a="1"`, ``, "", nil},
	{` b="1"`, ``, "cvc-identity-constraint", nil},
	{` a="1" b="1"`, ``, "cvc-identity-constraint", nil},
}

// pickRows are pick's documents, a choice of a and b beside k, of the default
// 5.
var pickRows = []documentRow{
	{``, `<a>1</a>`, "", nil},
	{` k="6"`, `<b>x</b>`, "", nil},
	{` k="x"`, `<b>x</b>`, "cvc-attribute", nil},
}

// priceRows are price's documents, an xs:decimal beside cur, of the default
// " US  D ", which xs:token collapses.
var priceRows = []documentRow{
	{``, `1.5`, "", nil},
	{` cur="EUR"`, `1.5`, "", nil},
	{``, `x`, "cvc-complex-type", nil},
}

// wildRows are wild's documents, a skip {attribute wildcard} beside k, of the
// default 5.
var wildRows = []documentRow{
	{` z="1"`, ``, "", nil},
	{` k="6" z="1"`, ``, "", nil},
	{` k="x"`, ``, "cvc-attribute", nil},
}

// lineRows are line's documents, of order.xsd's shape but for k's default d.
var lineRows = []documentRow{
	{``, `<i>x</i>`, "", nil},
	{` k="x"`, `<i>x</i><i/>`, "", nil},
	{``, ``, "cvc-complex-content", nil},
}

// nilRows are nil's documents, nillable, d of the default 5, f fixed 1 and the
// xs:ID i of the default a: a nilled element's absent attributes are supplied
// as any other's are.
var nilRows = []documentRow{
	{``, `<a>1</a>`, "", nil},
	// These two fail under zeroed.
	{` xsi:nil="true"`, ``, "", nil},
	{` xsi:nil="true" r="a"`, ``, "", nil},
	{` xsi:nil="true" d="6" f="01" i="b" r="b"`, ``, "", nil},
	// Fails under unfixed.
	{` xsi:nil="true" f="2"`, ``, "cvc-au", nil},
	{` xsi:nil="true" i="b" r="a"`, ``, "cvc-id", nil},
	{` xsi:nil="true" d="x"`, ``, "cvc-attribute", nil},
}

// nilsRows are nils' documents, whose nillable children m are under a key over
// their @k, of the default 5, and whose nillable child n is under a unique
// whose one field selects its @a, of the default 5, and its optional @b: a
// nilled element's supplied attribute is a node of its field.
var nilsRows = []documentRow{
	{``, `<m xsi:nil="true"/>`, "", nil},
	{``, `<m/><m xsi:nil="true" k="6"/>`, "", nil},
	// Fails under zeroed, m's two values then equal.
	{``, `<m xsi:nil="true"/><m k="0"/>`, "", nil},
	{``, `<m/><m xsi:nil="true"/>`, "cvc-identity-constraint", nil},
	{``, `<m xsi:nil="true"/><m xsi:nil="true" k="5"/>`, "cvc-identity-constraint", nil},
	{``, `<m/><n xsi:nil="true"/>`, "", nil},
	{``, `<m/><n/>`, "", nil},
	{``, `<m/><n b="1"/>`, "cvc-identity-constraint", nil},
	{``, `<m/><n xsi:nil="true" b="1"/>`, "cvc-identity-constraint", nil},
}

// twosRows are twos' documents, whose child n is under a unique whose one
// field selects its @a and its @b, each defaulted, so always two nodes: a
// uniqueField.optional true of a supplied use writes a DecodeTwos that does not
// compile, since its test reads no value of n.
var twosRows = []documentRow{
	{``, ``, "", nil},
	{``, `<n/>`, "cvc-identity-constraint", nil},
}

// openRows are open's documents, whose {open content}, skip, takes a child of
// any name: d of the default 5, f fixed 1, the xs:ID i of the default a and the
// xs:IDREF r of the default a.
var openRows = []documentRow{
	// These two fail under zeroed.
	{``, `<a>1</a><z/>`, "", nil},
	{` i="a"`, `<z/>`, "", nil},
	{` d="6" f="01" i="b" r="b"`, `<z k="v"/>`, "", nil},
	// Fails under unfixed.
	{` f="2"`, `<z/>`, "cvc-au", nil},
	// The supplied r names no ID, and the supplied i is not the one r names.
	{` i="b"`, `<z/>`, "cvc-id", nil},
	{` r="b"`, `<z/>`, "cvc-id", nil},
}

// openEndRows are openEnd's documents, whose child t has an {open content} of
// {mode} suffix, d of the default 5 and f fixed 1.
var openEndRows = []documentRow{
	// Fails under zeroed.
	{``, `<t><a>1</a><z/></t><t/>`, "", nil},
	{``, `<t d="6" f="01"><z/></t>`, "", nil},
	// Fails under unfixed.
	{``, `<t f="2"><z/></t>`, "cvc-au", nil},
	{``, `<t d="x"><z/></t>`, "cvc-attribute", nil},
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

// arms are the arms of PrecisionDecimal.
var arms = codec.WithPrecisionDecimalArms[PrecisionDecimalValue](PrecisionDecimalValueNumerical{}, PrecisionDecimalValuePositiveInfinity{}, PrecisionDecimalValueNegativeInfinity{}, PrecisionDecimalValueNotANumber{})

// entries are the entries but flts', in constraints.xsd's order.
var entries = []entry{
	entryOf("strs", DecodeStrs, strsRows),
	entryOf("ints", DecodeInts, intsRows),
	entryOf("anys", DecodeAnys, anysRows),
	entryOf("refs", DecodeRefs, refsRows),
	entryOf("over", DecodeOver, overRows),
	entryOf("own", DecodeOwn, ownRows),
	entryOf("must", DecodeMust, mustRows),
	entryOf("outer", DecodeOuter, outerRows),
	entryOf("bools", DecodeBools, boolsRows),
	entryOf("kinds", DecodeKinds, kindsRows, arms),
	entryOf("faceted", DecodeFaceted, facetedRows),
	entryOf("unis", DecodeUnis, unisRows, codec.WithBranches[UUnion](UUnionInt(0), UUnionBoolean(false))),
	entryOf("ids", DecodeIds, idsRows),
	entryOf("fids", DecodeFids, idsRows),
	entryOf("idrefs", DecodeIdrefs, idrefsRows),
	entryOf("ents", DecodeEnts, entsRows),
	entryOf("rows", DecodeRows, rowsRows),
	entryOf("keys", DecodeKeys, keysRows),
	entryOf("both", DecodeBoth, bothRows),
	entryOf("pick", DecodePick, pickRows, codec.WithBranches[PickChoice](PickChoiceA{}, PickChoiceB{})),
	entryOf("price", DecodePrice, priceRows),
	entryOf("wild", DecodeWild, wildRows),
	entryOf("line", DecodeLine, lineRows),
	entryOf("nil", DecodeNil, nilRows, codec.WithBranches[Nillable[Nil, NilAttributes]](Nilled[Nil, NilAttributes]{}, Content[Nil, NilAttributes]{})),
	entryOf("nils", DecodeNils, nilsRows, codec.WithBranches[Nillable[K, KAttributes]](Nilled[K, KAttributes]{}, Content[K, KAttributes]{}), codec.WithBranches[Nillable[NilsN, NilsNAttributes]](Nilled[NilsN, NilsNAttributes]{}, Content[NilsN, NilsNAttributes]{})),
	entryOf("twos", DecodeTwos, twosRows),
	entryOf("open", DecodeOpen, openRows),
	entryOf("openEnd", DecodeOpenEnd, openEndRows),
	entryOf("precise", DecodePrecise, preciseRows, arms),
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

// TestDecodeUndecided pins the documents codec.Decode decodes and an entry
// leaves undecided: a value of a special type fixed 1 that is not the {lexical
// form} and that xs:decimal, or xs:boolean, maps to the same value
// (Datatypes §3.2.1.2, §3.2.2.2).
func TestDecodeUndecided(t *testing.T) {
	schema := parseSchema(t)
	for _, tc := range []struct {
		local string
		row   documentRow
	}{
		{"anys", documentRow{attributes: ` f="01" r="1"`}},
		{"anys", documentRow{attributes: ` r="1.0"`}},
		{"anys", documentRow{attributes: ` r="true"`}},
		{"kinds", documentRow{attributes: ` atom="01"`}},
	} {
		doc := document(tc.local, tc.row)
		e := entries[slices.IndexFunc(entries, func(e entry) bool { return e.local == tc.local })]
		if decided, outcome := e.check(t, schema, doc); decided || outcome != "" {
			t.Errorf("%q: decided %t, codec.Decode's outcome %q, want undecided and codec.Decode decoding it", doc, decided, outcome)
		}
	}
}

// TestDecodeFloats holds DecodeFlts, whose zero is fixed 0 over xs:double and
// nan NaN over xs:float, to codec.Decode by each field's bits, which tell -0
// from 0 and equate a NaN with itself: the field of a zero of -0, equal to the
// fixed 0 and not identical, holds the document's own value, so storing the
// constant fails its row.
func TestDecodeFloats(t *testing.T) {
	schema := parseSchema(t)
	bits := func(f Flts) [2]uint64 { return [2]uint64{math.Float64bits(f.Zero), uint64(math.Float32bits(f.Nan))} }
	for _, tc := range []struct {
		attributes, codec string
		negative          bool
	}{
		{``, "", false},
		{` zero="0.0" nan="NaN"`, "", false},
		{` zero="-0"`, "", true},
		{` zero="1"`, "cvc-au", false},
		{` nan="0"`, "cvc-au", false},
	} {
		doc := document("flts", documentRow{attributes: tc.attributes})
		got, err := DecodeFlts(doc)
		want, cerr := codec.Decode[Flts](schema, strict.New(), doc)
		if outcome := codecOutcome(cerr); outcome != tc.codec || (err == nil) != (tc.codec == "") {
			t.Errorf("%q: DecodeFlts errs %v, codec.Decode's outcome is %q, the row says %q", doc, err, outcome, tc.codec)
			continue
		}
		if err == nil && (bits(got) != bits(*want) || math.Signbit(got.Zero) != tc.negative) {
			t.Errorf("%q: DecodeFlts decides %v, codec.Decode gives %v, want a negative zero: %t", doc, got, *want, tc.negative)
		}
	}
}
