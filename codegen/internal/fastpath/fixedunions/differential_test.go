package fixedunions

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

// parseSchema parses this package's fixedunions.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("fixedunions.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// row is one document TestDecode compares an entry and codec.Decode on: the
// attribute specifications its document element's start tag carries, that
// element's content, and codec.Decode's outcome, as codecOutcome names it.
type row struct {
	attrs, content, codec string
}

// document is the document whose element, local in urn:fixedunions, holds r,
// its start tag binding the prefixes f, to urn:fixedunions, and xsi.
func document(local string, r row) []byte {
	return []byte(`<` + local + ` xmlns="urn:fixedunions" xmlns:f="urn:fixedunions" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ` + r.attrs + `>` + r.content + `</` + local + `>`)
}

// partial is codec's outcome on content outside a type's content model.
const partial = "cvc-complex-content"

// The roots.
var (
	// ibRows are ib's, xs:int | xs:boolean fixed 1.
	ibRows = []row{
		{``, ``, ""},
		{``, `<!--c-->`, ""},
		{``, `1`, ""},
		// Undecided where the constraint is compared as a lexical.
		{``, `01`, ""},
		{``, ` 1 `, ""},
		// Decided where a value of another primitive is not failed, or where the
		// constraint is read under the member the instance selects.
		{``, `true`, "cvc-elt"},
		{``, `2`, "cvc-elt"},
		{``, `x`, "cvc-type"},
		{``, ` `, "cvc-type"},
	}
	// btRows are bt's, the same union fixed true, and bfRows bf's, fixed false.
	btRows = []row{
		{``, ``, ""},
		{``, `true`, ""},
		{``, `false`, "cvc-elt"},
		{``, `1`, "cvc-elt"},
	}
	bfRows = []row{
		{``, ``, ""},
		{``, `false`, ""},
		{``, `true`, "cvc-elt"},
		{``, `0`, "cvc-elt"},
	}
	// idRows are id's, xs:int | xs:decimal fixed 1.0, which xs:decimal reads.
	idRows = []row{
		{``, ``, ""},
		// Undecided where the instance's member must be the constraint's.
		{``, `1`, ""},
		{``, `1.0`, ""},
		{``, `1.5`, "cvc-elt"},
		{``, `2`, "cvc-elt"},
	}
	// siRows are si's, xs:string | xs:int fixed 1.
	siRows = []row{
		{``, ``, ""},
		{``, `1`, ""},
		// Decided where a later member's reading is tried.
		{``, `01`, "cvc-elt"},
		{``, ` 1`, "cvc-elt"},
	}
	// ptRows are pt's, ib's union with the pattern [0-9]+ fixed 1.
	ptRows = []row{
		{``, ``, ""},
		{``, `01`, ""},
		{``, `true`, "cvc-type"},
		{``, `2`, "cvc-elt"},
	}
	// enRows are en's, xs:int | xs:date | xs:string enumerating 1 and a, fixed 1.
	enRows = []row{
		{``, ``, ""},
		{``, `1`, ""},
		{``, `01`, ""},
		{``, `a`, "cvc-elt"},
		{``, `2`, "cvc-type"},
		{``, `b`, "cvc-type"},
		{``, `2001-01-01`, "cvc-type"},
	}
	// dayRows are day's, xs:date | xs:byte | xs:string fixed 2001-01-01Z, and
	// textRows text's, fixed " a  b", which xs:string preserves.
	dayRows = []row{
		{``, ``, ""},
		{``, ` 2001-01-01+00:00 `, ""},
		{``, `2001-01-02Z`, "cvc-elt"},
		{``, `2001-01-01`, "cvc-elt"},
		{``, `5`, "cvc-elt"},
		{``, `x`, "cvc-elt"},
	}
	textRows = []row{
		{``, ``, ""},
		{``, ` a  b`, ""},
		{``, `a b`, "cvc-elt"},
		{``, `5`, "cvc-elt"},
	}
	// pdRows are pd's, xs:int | xs:precisionDecimal fixed 1.5.
	pdRows = []row{
		{``, ``, ""},
		{``, `1.50`, ""},
		{``, `1.51`, "cvc-elt"},
		{``, `1`, "cvc-elt"},
		{``, `NaN`, "cvc-elt"},
	}
	// dtiRows are dti's, xs:int | xs:dayTimeDuration fixed 1, dtdRows dtd's, the
	// same union fixed P1D, and ymdRows ymd's, xs:int | xs:yearMonthDuration fixed
	// P1Y.
	dtiRows = []row{
		{``, ``, ""},
		{``, `01`, ""},
		{``, `P1D`, "cvc-elt"},
	}
	dtdRows = []row{
		{``, ``, ""},
		{``, `PT24H`, ""},
		{``, `P2D`, "cvc-elt"},
		{``, `1`, "cvc-elt"},
	}
	ymdRows = []row{
		{``, ``, ""},
		{``, `P12M`, ""},
		{``, `P13M`, "cvc-elt"},
		{``, `1`, "cvc-elt"},
	}
	// asRows are as's, xs:boolean | xs:string | an xs:int with an assertion, fixed
	// x.
	asRows = []row{
		{``, ``, ""},
		{``, `x`, ""},
		{``, `true`, "cvc-elt"},
		{``, `5`, "cvc-elt"},
		{``, `4`, "cvc-elt"},
	}
	// nrRows are nr's, ib's nillable, and nrHeld the document codec.Decode decodes
	// and DecodeNr leaves undecided, as its declaration is emitted as not nillable.
	nrRows = []row{
		{``, ``, ""},
		{``, `01`, ""},
		{``, `true`, "cvc-elt"},
		{`xsi:nil="true"`, ``, "cvc-elt"},
	}
	nrHeld = []row{
		{`xsi:nil="false"`, `01`, ""},
	}
)

// The uses. An attribute of no character holds the empty string, unlike an
// absent one, which is supplied the constraint's {lexical form}.
var (
	// uibRows are uib's, a? of xs:int | xs:boolean fixed 1.
	uibRows = []row{
		{``, ``, ""},
		{`a="1"`, ``, ""},
		{`a="01"`, ``, ""},
		{`a="true"`, ``, "cvc-au"},
		{`a="2"`, ``, "cvc-au"},
		{`a=""`, ``, "cvc-attribute"},
	}
	// uidRows are uid's, a? of xs:int | xs:decimal fixed 1.0.
	uidRows = []row{
		{``, ``, ""},
		{`a="1"`, ``, ""},
		{`a="1.0"`, ``, ""},
		{`a="1.5"`, ``, "cvc-au"},
	}
	// usiRows are usi's, a? of xs:string | xs:int fixed 1.
	usiRows = []row{
		{``, ``, ""},
		{`a="1"`, ``, ""},
		{`a="01"`, ``, "cvc-au"},
	}
	// uenRows are uen's, a? of en's type fixed a.
	uenRows = []row{
		{``, ``, ""},
		{`a="a"`, ``, ""},
		{`a="1"`, ``, "cvc-au"},
		{`a="b"`, ``, "cvc-attribute"},
	}
	// ugRows are ug's, a ref to the declaration g, fixed 1, and uggRows ugg's, one
	// the use fixes to 1 too, whose own constraint is asked first.
	ugRows = []row{
		{``, ``, ""},
		{`f:g="01"`, ``, ""},
		{`f:g="true"`, ``, "cvc-attribute"},
		{`f:g="2"`, ``, "cvc-attribute"},
	}
	uggRows = []row{
		{``, ``, ""},
		{`f:g="01"`, ``, ""},
		{`f:g="2"`, ``, "cvc-attribute"},
	}
)

// The particles.
var (
	// rRows are r's, e* of xs:int | xs:boolean fixed 1.
	rRows = []row{
		{``, ``, ""},
		{``, `<e/><e>01</e>`, ""},
		{``, `<e>true</e>`, "cvc-elt"},
		{``, `<e/><e> </e>`, "cvc-type"},
	}
	// refRows are ref's, an <element ref> to ib.
	refRows = []row{
		{``, `<ib/>`, ""},
		{``, `<ib>01</ib>`, ""},
		{``, `<ib>true</ib>`, "cvc-elt"},
	}
	// pRows are p's, c fixed 1, d? fixed true, e? unconstrained and a? fixed 1, each
	// of one union type. Its rows fail where one function maps the type's values
	// whatever their constraint.
	pRows = []row{
		{``, `<c/><d/><e>0</e>`, ""},
		{``, `<c>01</c><d>true</d><e>false</e>`, ""},
		{`a="1"`, `<c>1</c><e>2</e>`, ""},
		{``, `<c>true</c>`, "cvc-elt"},
		{``, `<c>1</c><d>1</d>`, "cvc-elt"},
		{``, `<c/><e/>`, "cvc-type"},
		{`a="true"`, `<c/>`, "cvc-au"},
	}
	// ncRows are nc's, n{1,2}, nillable, fixed 1, and ncHeld one it leaves
	// undecided as nrHeld's.
	ncRows = []row{
		{``, `<n/>`, ""},
		{``, `<n>01</n><n>1</n>`, ""},
		{``, `<n>true</n>`, "cvc-elt"},
		{``, `<n/><n xsi:nil="true"/>`, "cvc-elt"},
	}
	ncHeld = []row{
		{``, `<n xsi:nil="false">01</n>`, ""},
	}
	// altRows are alt's, q | (s, e), e fixed 1, and flatRows flat's, (e{1,2} |
	// s){1,2}.
	altRows = []row{
		{``, `<s/><e/>`, ""},
		{``, `<s/><e>01</e>`, ""},
		{``, `<q>2</q>`, ""},
		{``, `<s/><e>true</e>`, "cvc-elt"},
		{``, `<s/>`, partial},
	}
	flatRows = []row{
		{``, `<e/><e>01</e><s/>`, ""},
		{``, `<s/><e/>`, ""},
		{``, `<s/><e>true</e>`, "cvc-elt"},
	}
	// membersRows are members', one or more children of k's group: kl of xs:string
	// and ku fixed 1.
	membersRows = []row{
		{``, `<kl/><ku/><kl>true</kl><ku>01</ku>`, ""},
		{``, `<kl/><ku>true</ku>`, "cvc-elt"},
	}
	// mixedRows are mixed's, e+ fixed 1, with text.
	mixedRows = []row{
		{``, `p<e/>q<e>01</e>r`, ""},
		{``, `p<e>2</e>`, "cvc-elt"},
	}
	// nestRows are nest's, n+ of a nested type of e? and a?, each fixed 1.
	nestRows = []row{
		{``, `<n/><n a="01"><e/></n>`, ""},
		{``, `<n><e>true</e></n>`, "cvc-elt"},
		{``, `<n a="true"/>`, "cvc-au"},
	}
)

// krRows are kr's, ib's under a key over itself, and kaRows ka's, a? fixed 1
// under a key over it, each node there whether or not the document holds it
// (cvc-identity-constraint clause 3's Note).
var (
	krRows = []row{
		{``, ``, ""},
		{``, `01`, ""},
		{``, `true`, "cvc-elt"},
	}
	kaRows = []row{
		{``, ``, ""},
		{`a="01"`, ``, ""},
		{`a="true"`, ``, "cvc-au"},
	}
)

// wildRows are wild's, an {attribute wildcard} alone, and wildHeld those of an
// attribute a top-level declaration of union type names, of g's fixed
// constraint or h's none, which codec.Decode decodes and DecodeWild leaves
// undecided.
var (
	wildRows = []row{
		{``, ``, ""},
		{`f:none="1"`, ``, ""},
		{`f:g="true"`, ``, "cvc-attribute"},
	}
	wildHeld = []row{
		{`f:g="1"`, ``, ""},
		{`f:g="01"`, ``, ""},
		{`f:h="1"`, ``, ""},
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

// options are the codec.WithBranches of each sealed interface the entries
// reach, one value of each variant in basic-member order, and the arms of
// PrecisionDecimal.
var options = []codec.Option{
	codec.WithBranches[IB](IBInt(0), IBBoolean(false)),
	codec.WithBranches[Ib](IBInt(0), IBBoolean(false)),
	codec.WithBranches[Bt](IBInt(0), IBBoolean(false)),
	codec.WithBranches[Bf](IBInt(0), IBBoolean(false)),
	codec.WithBranches[Nr](IBInt(0), IBBoolean(false)),
	codec.WithBranches[Kr](IBInt(0), IBBoolean(false)),
	codec.WithBranches[Ku](IBInt(0), IBBoolean(false)),
	codec.WithBranches[ID](IDInt(0), IDDecimal{}),
	codec.WithBranches[Id](IDInt(0), IDDecimal{}),
	codec.WithBranches[SI](SIString(""), SIInt(0)),
	codec.WithBranches[Si](SIString(""), SIInt(0)),
	codec.WithBranches[IF](IFInt(0), IFDouble(0)),
	codec.WithBranches[Pt](PTInt(0), PTBoolean(false)),
	codec.WithBranches[EN](ENInt(0), ENDate{}, ENString("")),
	codec.WithBranches[En](ENInt(0), ENDate{}, ENString("")),
	codec.WithBranches[Day](DSDate{}, DSByte(0), DSString("")),
	codec.WithBranches[Text](DSDate{}, DSByte(0), DSString("")),
	codec.WithBranches[Pd](PDInt(0), PDPrecisionDecimal{}),
	codec.WithBranches[Dti](DTInt(0), DTDayTimeDuration{}),
	codec.WithBranches[Dtd](DTInt(0), DTDayTimeDuration{}),
	codec.WithBranches[Ymd](YMInt(0), YMYearMonthDuration{}),
	codec.WithBranches[As](ASBoolean(false), ASString(""), ASInt(0)),
	codec.WithBranches[KSubstitutionGroup](KSubstitutionGroupKl{}, KSubstitutionGroupKu{}),
	codec.WithBranches[Alt](AltQ{}, AltSequence{}),
	codec.WithBranches[FlatChoice](FlatChoiceE{}, FlatChoiceS{}),
	codec.WithPrecisionDecimalArms[PrecisionDecimalValue](PrecisionDecimalValueNumerical{}, PrecisionDecimalValuePositiveInfinity{}, PrecisionDecimalValueNegativeInfinity{}, PrecisionDecimalValueNotANumber{}),
}

// entry is one declaration's entry under test: the local name of its document
// element; its rows; held, the documents codec.Decode decodes and the entry
// leaves undecided; and check, which holds the entry's answer on doc to
// codec.Decode's, both arms of the entry contract package codegen's doc states
// under "The Emitter seam", and returns whether it decides doc and
// codec.Decode's outcome.
type entry struct {
	local      string
	rows, held []row
	check      func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []row, held ...row) entry {
	return entry{local, rows, held, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		t.Helper()
		got, err := decode(doc)
		want, cerr := codec.Decode[T](schema, strict.New(), doc, options...)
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
	}}
}

// entries are the entries of fixedunions.xsd's declarations, in its order, but
// kl's, ku's and unan's, the last of which TestDecodeNaN holds to codec.Decode.
var entries = []entry{
	entryOf("ib", DecodeIb, ibRows),
	entryOf("bt", DecodeBt, btRows),
	entryOf("bf", DecodeBf, bfRows),
	entryOf("id", DecodeId, idRows),
	entryOf("si", DecodeSi, siRows),
	entryOf("pt", DecodePt, ptRows),
	entryOf("en", DecodeEn, enRows),
	entryOf("day", DecodeDay, dayRows),
	entryOf("text", DecodeText, textRows),
	entryOf("pd", DecodePd, pdRows),
	entryOf("dti", DecodeDti, dtiRows),
	entryOf("dtd", DecodeDtd, dtdRows),
	entryOf("ymd", DecodeYmd, ymdRows),
	entryOf("as", DecodeAs, asRows),
	entryOf("nr", DecodeNr, nrRows, nrHeld...),
	entryOf("uib", DecodeUib, uibRows),
	entryOf("uid", DecodeUid, uidRows),
	entryOf("usi", DecodeUsi, usiRows),
	entryOf("uen", DecodeUen, uenRows),
	entryOf("ug", DecodeUg, ugRows),
	entryOf("ugg", DecodeUgg, uggRows),
	entryOf("r", DecodeR, rRows),
	entryOf("ref", DecodeRef, refRows),
	entryOf("p", DecodeP, pRows),
	entryOf("nc", DecodeNc, ncRows, ncHeld...),
	entryOf("alt", DecodeAlt, altRows),
	entryOf("flat", DecodeFlat, flatRows),
	entryOf("members", DecodeMembers, membersRows),
	entryOf("mixed", DecodeMixed, mixedRows),
	entryOf("nest", DecodeNest, nestRows),
	entryOf("kr", DecodeKr, krRows),
	entryOf("ka", DecodeKa, kaRows),
	entryOf("wild", DecodeWild, wildRows, wildHeld...),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows: each row's codec outcome is codec.Decode's, each valid document but a
// held one is decided to codec.Decode's value, and each other one is undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for i, row := range slices.Concat(e.rows, e.held) {
			doc := document(e.local, row)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if want := row.codec == "" && i < len(e.rows); decided != want {
				t.Errorf("%q: %s's entry decides it: %t, want %t", doc, e.local, decided, want)
			}
		}
	}
}

// TestDecodeLexicals holds each entry ahead of nr's, a simple root's, to
// codec.Decode over the character content of every such entry's rows and of a
// few lexicals more: none decides a document codec.Decode charges, or to
// another value, or leaves undecided one codec.Decode decodes.
func TestDecodeLexicals(t *testing.T) {
	schema := parseSchema(t)
	simple := entries[:slices.IndexFunc(entries, func(e entry) bool { return e.local == "nr" })]
	lexicals := []string{`0`, `-1`, `+1`, `1e0`, `INF`, `false`, `b a`, `2001-01-01Z`, `2000-12-31T24:00:00Z`}
	for _, e := range simple {
		for _, row := range e.rows {
			lexicals = append(lexicals, row.content)
		}
	}
	for _, e := range simple {
		for _, lexical := range lexicals {
			doc := document(e.local, row{content: lexical})
			if decided, outcome := e.check(t, schema, doc); decided != (outcome == "") {
				t.Errorf("%q: %s's entry decides it: %t; codec.Decode's outcome is %q", doc, e.local, decided, outcome)
			}
		}
	}
}

// TestDecodeNaN holds DecodeUnan, whose required use a of xs:int | xs:double is
// fixed NaN, to codec.Decode by the bits of a's double, which equate a NaN with
// itself as reflect.DeepEqual does not. Its first two rows fail where the
// fixed stage compares by Go's ==, under which no value is the constraint's.
func TestDecodeNaN(t *testing.T) {
	schema := parseSchema(t)
	for _, tc := range []row{
		{`a="NaN"`, ``, ""},
		{`a=" NaN "`, ``, ""},
		{`a="INF"`, ``, "cvc-au"},
		{`a="1"`, ``, "cvc-au"},
		{``, ``, "cvc-complex-type"},
	} {
		doc := document("unan", tc)
		got, err := DecodeUnan(doc)
		want, cerr := codec.Decode[Unan](schema, strict.New(), doc, options...)
		if outcome := codecOutcome(cerr); outcome != tc.codec || (err == nil) != (tc.codec == "") {
			t.Errorf("%q: DecodeUnan errs %v, codec.Decode's outcome is %q, the row says %q", doc, err, outcome, tc.codec)
			continue
		}
		if err != nil {
			continue
		}
		g, isDouble := got.A.(IFDouble)
		w, wantDouble := want.A.(IFDouble)
		if !isDouble || !wantDouble || math.Float64bits(float64(g)) != math.Float64bits(float64(w)) {
			t.Errorf("%q: DecodeUnan decides %#v, codec.Decode gives %#v", doc, got.A, want.A)
		}
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which check
// accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range slices.Concat(e.rows, e.held) {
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
