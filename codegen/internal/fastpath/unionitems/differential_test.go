package unionitems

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

// parseSchema parses this package's unionitems.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("unionitems.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:unionitems, holds r,
// its start tag binding the prefixes t, to urn:unionitems, and xsi.
func document(local string, r row) []byte {
	return []byte(`<` + local + ` xmlns="urn:unionitems" xmlns:t="urn:unionitems" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ` + r.attrs + `>` + r.content + `</` + local + `>`)
}

// The rows of the roots. Each valid document of a list whose items select
// different members is undecided where one member is tried for the whole list,
// and each charged one decided where an item no member accepts is passed over.
var (
	// lRows are l's, a list of xs:int | xs:boolean, and of each root and content
	// of that list with no {value constraint} and no facet; content is codec's
	// outcome on an item no member accepts.
	lRows = []row{
		{``, `1 true`, ""},
		{``, `true 1`, ""},
		{``, `01 0`, ""},
		{``, "\n 1\t<!--c-->false ", ""},
		{``, ``, ""},
		{``, ` `, ""},
		{``, `1 x`, "cvc-type"},
		{``, `x`, "cvc-type"},
	}
	// ldRows are ld's, l's type with the default 1 true.
	ldRows = []row{
		{``, ``, ""},
		{``, `<!--c-->`, ""},
		{``, ` `, ""},
		{``, `0`, ""},
		{``, `x`, "cvc-type"},
	}
	// lnRows are ln's, l's type, nillable.
	lnRows = []row{
		{``, `1 true`, ""},
		{`xsi:nil="true"`, ``, ""},
		{`xsi:nil="true"`, `1`, "cvc-elt"},
		{``, `1 x`, "cvc-type"},
	}
	// lmRows are lm's, of maxLength 2. TestCause holds the last two to the rule
	// the cvc-type violation wraps, as it does lpRows'.
	lmRows = []row{
		{``, `1 2`, ""},
		{``, `true 1`, ""},
		{``, `1 2 3`, "cvc-type"},
		{``, `1 true false`, "cvc-type"},
	}
	// lpRows are lp's, of the pattern 1.* over the whole list.
	lpRows = []row{
		{``, ` 1  true`, ""},
		{``, `true 1`, "cvc-type"},
		{``, `01`, "cvc-type"},
	}
	// leRows are le's, whose item, xs:int | xs:string, enumerates 1 and a. The
	// charged ones are decided where an item's own facet is dropped.
	leRows = []row{
		{``, `01 a`, ""},
		{``, `a a 1`, ""},
		{``, `1 b`, "cvc-type"},
		{``, `2`, "cvc-type"},
	}
	// liRows are li's, whose item has the pattern [0-9]+.
	liRows = []row{
		{``, `1 02`, ""},
		{``, `1 true`, "cvc-type"},
	}
	// ltRows are lt's, whose item is xs:date | xs:precisionDecimal | xs:string.
	ltRows = []row{
		{``, `2001-01-01 1.50 a 2001-01-01Z INF`, ""},
		{``, ``, ""},
	}
	// laRows are la's, whose item is xs:boolean | xs:int, so 1 is a boolean.
	laRows = []row{
		{``, `1 5 true`, ""},
		{``, `1 x`, "cvc-type"},
	}
)

// The rows of the types with a child or an attribute of a list of a union.
var (
	rRows = []row{
		{``, `<c>1 true</c><c>0</c>`, ""},
		{``, `<c/>`, ""},
		{``, ``, ""},
		{``, `<c>1</c><c>x</c>`, "cvc-type"},
		{``, `<c>1 <d/></c>`, "cvc-type"},
	}
	refRows = []row{
		{``, `<l>1 true</l>`, ""},
		{``, `<l>1 x</l>`, "cvc-type"},
	}
	pRows = []row{
		{``, `<o>1 true</o><q>true</q><d>2001-01-01 a</d>`, ""},
		{``, `<o/><q>1</q>`, ""},
		{``, `<q>1</q>`, ""},
		{``, `<o>x</o><q>1</q>`, "cvc-type"},
		{``, `<q>1 true</q>`, "cvc-type"},
	}
	membersRows = []row{
		{``, `<kl>1 true</kl><ks>x</ks><kl/>`, ""},
		{``, `<ks>x</ks><kl>x</kl>`, "cvc-type"},
	}
	altRows = []row{
		{``, `<c>1 true</c>`, ""},
		{``, `<s>x</s>`, ""},
		{``, `<c>x</c>`, "cvc-type"},
	}
	uaRows = []row{
		{`a="1 true"`, ``, ""},
		{`a=""`, ``, ""},
		{``, ``, ""},
		{`a="1 x"`, ``, "cvc-attribute"},
	}
	urRows = []row{
		{`a="1 true"`, ``, ""},
		{``, ``, "cvc-complex-type"},
		{`a="x"`, ``, "cvc-attribute"},
	}
	udRows = []row{
		{``, ``, ""},
		{`a=" 0 "`, ``, ""},
		{`a="x"`, ``, "cvc-attribute"},
	}
)

// The rows of the types with simple content of a list of a union, or of one.
var (
	slRows = []row{
		{``, `1 true`, ""},
		{`a="1"`, ``, ""},
		{``, `x`, "cvc-complex-type"},
		{``, `1 x`, "cvc-complex-type"},
	}
	suRows = []row{
		{``, `true`, ""},
		{``, ` 0<!--c-->1 `, ""},
		{``, `x`, "cvc-complex-type"},
		{``, `1 true`, "cvc-complex-type"},
		{``, ``, "cvc-complex-type"},
	}
	sdRows = []row{
		{``, ``, ""},
		{``, `1`, ""},
		{``, `x`, "cvc-complex-type"},
	}
	// sfRows are sf's, fixed 1. The last but one is decided where simple content
	// maps the union without its fixed stage.
	sfRows = []row{
		{``, `01`, ""},
		{``, ``, ""},
		{``, `true`, "cvc-elt"},
		{``, `x`, "cvc-complex-type"},
	}
	snRows = []row{
		{``, `true`, ""},
		{`xsi:nil="true"`, ``, ""},
		{``, `x`, "cvc-complex-type"},
	}
	nestRows = []row{
		{``, `<u>true</u><u>1</u><f>01</f><l a="1">1 true</l>`, ""},
		{``, `<f/>`, ""},
		{``, `<u>true</u><u>x</u>`, "cvc-complex-type"},
		{``, `<f>true</f>`, "cvc-elt"},
		{``, `<l>x</l>`, "cvc-complex-type"},
	}
	tabRows = []row{
		{`k="a"`, `true`, ""},
		{`k="b"`, `1`, ""},
		{`k="b"`, `true`, "cvc-complex-type"},
		{`k="a"`, `x`, "cvc-complex-type"},
	}
)

// The rows of the wildcards.
var (
	// anyRows are any's, whose strict wildcard's matches hold each of l, la,
	// lx, su, sn and nest, and anyHeld those of the documents codec.Decode
	// decodes that name lr and lb, whose items may be xs:IDREF values, and u, of
	// union type, no match of which is. The last two of anyRows are decided
	// where an item's union is read as of no role, or, for lb, as of its first
	// variant's alone.
	anyRows = []row{
		{``, `<l>1 true</l>`, ""},
		{``, `<l/>`, ""},
		{``, `<la>1 5</la>`, ""},
		{``, `<lx>1 a</lx>`, ""},
		{``, `<su>true</su>`, ""},
		{``, `<nest><u>1</u></nest>`, ""},
		{``, `<l>1 x</l>`, "cvc-type"},
		{``, `<su>x</su>`, "cvc-complex-type"},
		{``, `<nest><f>true</f></nest>`, "cvc-elt"},
		{``, `<lr>1 q</lr>`, "cvc-id"},
		{``, `<lb>b1</lb>`, "cvc-id"},
	}
	anyHeld = []row{
		{``, `<lr>1 2</lr>`, ""},
		{``, `<lb>a1</lb>`, ""},
		{``, `<u>true</u>`, ""},
	}
	// pairsRows are pairs', each of whose n holds one child of a strict wildcard.
	// An xs:ID item binds n: the last is decided where a match's item is read as
	// of no role.
	pairsRows = []row{
		{``, `<n><lx>1 a</lx></n><n><lx>1 b</lx></n>`, ""},
		{``, `<n><lx>a a</lx></n>`, ""},
		{``, `<n><lx>1 a</lx></n><n><lx>1 a</lx></n>`, "cvc-id"},
	}
	oneRows = []row{
		{``, `<l>1 true</l>`, ""},
		{``, `<c>1</c>`, ""},
		{``, `<l>x</l>`, "cvc-type"},
	}
	// rawRows are raw's, of xs:anyType itself, an element x of which no
	// declaration names. The last two are decided where a match's item is read as
	// of no role.
	rawRows = []row{
		{``, `<x><lx>1 a</lx></x><x><lx>1 b</lx></x>`, ""},
		{``, `<x t:hr="1 a"><lx>1 a</lx></x>`, ""},
		{``, `<x><lx>1 a</lx></x><x><lx>1 a</lx></x>`, "cvc-id"},
		{``, `<x t:hr="1 q"/>`, "cvc-id"},
	}
	// wRows are w's, whose lax {attribute wildcard} has the matches h, hf, fixed
	// 1 true, and hr, a list whose items may be xs:IDREF values, and wHeld those
	// of the documents codec.Decode decodes that name g, whose union xsd_gen.go
	// declares no interface for, and hu, of union type. The last of wRows is
	// decided where an item of hr is read as of no role.
	wRows = []row{
		{`t:h="1 true"`, ``, ""},
		{`t:h=""`, ``, ""},
		{`t:h="1 x"`, ``, "cvc-attribute"},
		{`t:g="1 x"`, ``, "cvc-attribute"},
		{`t:hf="01 true"`, ``, ""},
		{`t:hf="1 1"`, ``, "cvc-attribute"},
		{`t:hf="1"`, ``, "cvc-attribute"},
		{`t:hr="1 2"`, ``, ""},
		{`t:hr="1 q"`, ``, "cvc-id"},
	}
	wHeld = []row{
		{`t:g="1 true"`, ``, ""},
		{`t:hu="true"`, ``, ""},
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
	codec.WithBranches[U](UInt(0), UBoolean(false)),
	codec.WithBranches[U2](UInt(0), UBoolean(false)),
	codec.WithBranches[E](EInt(0), EString("")),
	codec.WithBranches[P](PInt(0), PBoolean(false)),
	codec.WithBranches[D](DDate{}, DPrecisionDecimal{}, DString("")),
	codec.WithBranches[LxUnion](LxUnionInt(0), LxUnionID("")),
	codec.WithBranches[LaUnion](LaUnionBoolean(false), LaUnionInt(0)),
	codec.WithBranches[CBValueUnion](CBValueUnionInt(0), CBValueUnionBoolean(false)),
	codec.WithBranches[KSubstitutionGroup](KSubstitutionGroupKl{}, KSubstitutionGroupKs{}),
	codec.WithBranches[Alt](AltC{}, AltS{}),
	codec.WithBranches[Tab](TabCB{}, TabCA{}),
	codec.WithBranches[One](OneC{}, OneAny{}),
	codec.WithBranches[Nillable[Ln, struct{}]](Nilled[Ln, struct{}]{}, Content[Ln, struct{}]{}),
	codec.WithBranches[Nillable[Sn, struct{}]](Nilled[Sn, struct{}]{}, Content[Sn, struct{}]{}),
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

// entries are the entries of unionitems.xsd's declarations, in its order, but
// kl's, ks's and u's. lr, lb and lx, lists whose items may be of role xs:ID or
// xs:IDREF, have none.
var entries = []entry{
	entryOf("l", DecodeL, lRows),
	entryOf("ld", DecodeLd, ldRows),
	entryOf("lm", DecodeLm, lmRows),
	entryOf("lp", DecodeLp, lpRows),
	entryOf("le", DecodeLe, leRows),
	entryOf("li", DecodeLi, liRows),
	entryOf("lt", DecodeLt, ltRows),
	entryOf("la", DecodeLa, laRows),
	entryOf("ln", DecodeLn, lnRows),
	entryOf("r", DecodeR2, rRows),
	entryOf("ref", DecodeRef, refRows),
	entryOf("p", DecodeP2, pRows),
	entryOf("members", DecodeMembers, membersRows),
	entryOf("alt", DecodeAlt, altRows),
	entryOf("ua", DecodeUa, uaRows),
	entryOf("ur", DecodeUr, urRows),
	entryOf("ud", DecodeUd, udRows),
	entryOf("sl", DecodeSl, slRows),
	entryOf("su", DecodeSu, suRows),
	entryOf("sd", DecodeSd, sdRows),
	entryOf("sf", DecodeSf, sfRows),
	entryOf("sn", DecodeSn, snRows),
	entryOf("nest", DecodeNest, nestRows),
	entryOf("tab", DecodeTab, tabRows),
	entryOf("any", DecodeAny, anyRows, anyHeld...),
	entryOf("pairs", DecodePairs, pairsRows),
	entryOf("one", DecodeOne, oneRows),
	entryOf("raw", DecodeRaw, rawRows),
	entryOf("w", DecodeW, wRows, wHeld...),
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

// TestDecodeLexicals holds each entry of a list root ahead of ln's to
// codec.Decode over the character content of every such entry's rows and of a few
// lexicals more: none decides a document codec.Decode charges, or to another
// value, or leaves undecided one codec.Decode decodes.
func TestDecodeLexicals(t *testing.T) {
	schema := parseSchema(t)
	simple := entries[:slices.IndexFunc(entries, func(e entry) bool { return e.local == "ln" })]
	lexicals := []string{`2147483648`, `true true`, `1.0 1`, `+1 -0`, `1 a`, `2001-02-30`, `NaN`, `1&#160;2`, `1&#13;2`}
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

// TestCause pins the rule each charged row of lm and lp fails: the list's own
// facet, whose violation codec.Decode's cvc-type one wraps.
func TestCause(t *testing.T) {
	schema := parseSchema(t)
	for _, tc := range []struct {
		local, rule string
		rows        []row
		decode      func(doc []byte) error
	}{
		{"lm", "[cvc-maxLength-valid]", lmRows, func(doc []byte) error {
			_, err := codec.Decode[Lm](schema, strict.New(), doc, options...)
			return err
		}},
		{"lp", "[cvc-pattern-valid]", lpRows, func(doc []byte) error {
			_, err := codec.Decode[Lp](schema, strict.New(), doc, options...)
			return err
		}},
	} {
		for _, row := range tc.rows {
			doc := document(tc.local, row)
			err := tc.decode(doc)
			if charged := err != nil && strings.Contains(err.Error(), tc.rule); charged != (row.codec != "") {
				t.Errorf("%q: codec.Decode errs %v, want %s where it charges the document", doc, err, tc.rule)
			}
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
