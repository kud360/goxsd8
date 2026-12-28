package sealedrefs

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

// parseSchema parses this package's sealedrefs.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("sealedrefs.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:sealedrefs, holds
// content, binding the prefix q to a namespace no schema names and the prefix
// xsi.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:sealedrefs" xmlns:q="urn:q" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + local + `>`)
}

// The children the rows string together, one or more valid ones of each
// declaration sealedrefs.xsd's refs name, by the alternative or the member that
// takes its content.
const (
	acA  = `<ac><a>1</a></ac>`
	acB  = `<ac><b>t</b></ac>`
	ncX  = `<nc><x>t</x></nc>`
	ncY  = `<nc><y>2</y></nc>`
	nuI  = `<nu>3</nu>`
	nuB  = `<nu>true</nu>`
	auD  = `<au>2001-01-02</au>`
	auI  = `<au>4</au>`
	vcX  = `<vc><x>t</x></vc>`
	vcN  = `<vc xsi:nil="true"/>`
	vuB  = `<vu>false</vu>`
	vuN  = `<vu xsi:nil="true"/>`
	du   = `<du>5</du>`
	kl   = `<kl>6</kl>`
	kuI  = `<ku>7</ku>`
	kuB  = `<ku>true</ku>`
	kcX  = `<kc><x>t</x></kc>`
	kcY  = `<kc><y>8</y></kc>`
	c    = `<c>9</c>`
	bad  = `<nu>zz</nu>`
	kBad = `<ku>zz</ku>`
)

// partial is codec's outcome on content outside a type's content model.
const partial = "cvc-complex-content"

// singleRows are single's contents, ac, nc, nu, au: the first two hold one child
// of each alternative of each choice and of each basic member of each union.
// The third and the fourth fail, the entry deciding them, where a choice's
// function drops its test that an alternative matched; the fifth and the sixth
// where it drops the refusal of a start tag no case admits; and the seventh and
// the eighth where a union's function maps what no basic member does to a value
// in place of an error.
var singleRows = []contentRow{
	{acA + ncX + nuI + auD, ""},
	{acB + ncY + nuB + auI, ""},
	{`<ac/>` + ncX + nuI + auD, partial},
	{acA + `<nc/>` + nuI + auD, partial},
	{`<ac><a>1</a><b>1</b></ac>` + ncX + nuI + auD, partial},
	{acA + `<nc><y>1</y><x>2</x></nc>` + nuI + auD, partial},
	{acA + ncX + bad + auD, "cvc-type"},
	{acA + ncX + `<nu/>` + auD, "cvc-type"},
	// A regression row: a child of no alternative fails under neither of those
	// mutations of a choice's function.
	{`<ac><z/></ac>` + ncX + nuI + auD, partial},
	{acA + ncX + nuI, partial},
	{acA + nuI + ncX + auD, partial},
}

// optionalRows are optional's contents, nc?, nu?, du?, k?, du defaulted to 7.
var optionalRows = []contentRow{
	{``, ""},
	{ncY + nuB + du + kuI, ""},
	{nuI, ""},
	{`<du/>` + kcX, ""},
	{`<nu/>`, "cvc-type"},
	{ncX + ncX, partial},
	{du + nuI, partial},
}

// repeatedRows are repeated's contents, ac+, nc{0,2}, nu+, au*.
var repeatedRows = []contentRow{
	{acA + nuI, ""},
	{acB + acA + acB + ncY + ncX + nuB + nuI + nuB + auI + auD + auI, ""},
	{acA + ncX + ncY + ncX + nuI, partial},
	{acA + `<ac/>` + nuI, partial},
	{acA + nuI + bad, "cvc-type"},
	{acA, partial},
}

// membersRows are members' contents, one or more children of k's group: kl of
// xs:string, ku of the union U and kc of the choice type C, k itself abstract.
// Each row holding a ku fails, the entry mapping it as a kl, where unionChild's
// gathered answers false or sumChild.cases reads a leafChild alone, the charged
// one of them the entry then deciding.
var membersRows = []contentRow{
	{kl + kuI, ""},
	{kl + kuB + kl + kcX + kuI + kcY, ""},
	{kuB, ""},
	{kcY, ""},
	{kl + kBad, "cvc-type"},
	{kl + `<kl><a>1</a></kl>`, "cvc-type"},
	{kl + `<kc/>`, partial},
	{`<k>1</k>`, "cvc-elt"},
	{``, partial},
}

// nilRows are nil's contents, vc{1,2}, vu?, each nillable.
var nilRows = []contentRow{
	{vcX + vuB, ""},
	{vcN + vuN, ""},
	{`<vc xsi:nil="false"><y>1</y></vc>` + vcN + `<vu>1</vu>`, ""},
	{vcN, ""},
	{`<vc/>`, partial},
	{vcX + `<vu/>`, "cvc-type"},
	{`<vc xsi:nil="true"><x>t</x></vc>`, "cvc-elt"},
	{vcX + `<vu xsi:nil="true">1</vu>`, "cvc-elt"},
}

// mixedRows are mixed's contents, ac, nu, nc*, au*, k?, vu?, vc?, with text.
var mixedRows = []contentRow{
	{`p` + acA + `q` + nuB + `r` + ncX + `s` + ncY + `t` + auD + `u` + auI + `v` + kuI + `w` + vuB + `x` + vcX + `y`, ""},
	{`p` + acB + `q` + nuI + `r` + kcX + `s` + vuN + `t` + vcN + `u`, ""},
	{`p` + acB + `q` + nuI + `r` + kl + `s`, ""},
	{acA + nuI, ""},
	{`p` + acA + `q` + bad + `r`, "cvc-type"},
	{`p<ac>q<a>1</a></ac>r` + nuI, "cvc-complex-type"},
	{`p`, partial},
}

// idsRows are ids' contents, ic+, a choice of i, an xs:ID, and r, an xs:IDREF.
var idsRows = []contentRow{
	{`<ic><i>k</i></ic>`, ""},
	{`<ic><i>k</i></ic><ic><r>k</r></ic>`, ""},
	{`<ic><r>k</r></ic><ic><i>j</i></ic><ic><i>k</i></ic>`, ""},
	// Dangling, and bound twice.
	{`<ic><i>k</i></ic><ic><r>j</r></ic>`, "cvc-id"},
	{`<ic><i>k</i></ic><ic><i>k</i></ic>`, "cvc-id"},
}

// pickedRows are picked's contents, ac | nu | (c, nc, k), and picksRows picks',
// (nc | au | (c, nu?)){1,3}.
var pickedRows = []contentRow{
	{acB, ""},
	{nuB, ""},
	{c + ncX + kl, ""},
	{c + ncY + kuB, ""},
	{c + ncY + kBad, "cvc-type"},
	{c + kl, partial},
	{acA + nuI, partial},
	{``, partial},
}
var picksRows = []contentRow{
	{ncX + auI + c, ""},
	{c + nuB + c + ncY, ""},
	{auD, ""},
	{ncX + auI + c + auI, partial},
	{nuI, partial},
}

// everyRows are every's contents, an all of ac, nu? and k.
var everyRows = []contentRow{
	{kuI + acB, ""},
	{nuI + kcX + acA, ""},
	{nuI + acA, partial},
	{acA + kl + acA, partial},
}

// heldRows are held's contents, (nc?, nu)+; slottedRows slotted's, (ac, nu)*,
// (nc | k); and flatRows flat's, (nc{0,2}, nu?)+.
var heldRows = []contentRow{
	{nuI, ""},
	{ncX + nuB + nuI + ncY + nuI, ""},
	{ncX + nuB + ncY, partial},
	{ncX + bad, "cvc-type"},
}
var slottedRows = []contentRow{
	{acA + nuI + acB + nuB + ncX, ""},
	{kuB, ""},
	{acA + nuI, partial},
	{acA + kuB, partial},
}
var flatRows = []contentRow{
	{ncX + ncY + ncX + nuI + nuB, ""},
	{``, ""},
	{ncX + bad, "cvc-type"},
	{acA, partial},
}

// nestsRows are nests' contents, n+ of a nested type of o?, nc?, au, o of a
// choice nu | vu at the second level.
var nestsRows = []contentRow{
	{`<n>` + auI + `</n><n><o>` + nuB + `</o>` + auD + `</n>`, ""},
	{`<n><o>` + vuN + `</o>` + ncY + auD + `</n>`, ""},
	{`<n><nc/>` + auD + `</n>`, partial},
	{`<n><o>` + vuB + `</o>` + auD + `</n>`, ""},
	{`<n><o>` + bad + `</o>` + auD + `</n>`, "cvc-type"},
	{`<n><o/>` + auD + `</n>`, partial},
	{`<n><o>` + nuB + `</o></n>`, partial},
}

// openRows are open's contents, nc, nu among children of ##other, skip.
var openRows = []contentRow{
	{`<q:w/>` + ncX + `<q:w>i</q:w>` + nuI + `<q:w/>`, ""},
	{ncY + nuB, ""},
	{`<q:w/>` + nuI, partial},
	{ncY + bad, "cvc-type"},
}

// uniqRows are uniq's contents, c+, nu, each c unique.
var uniqRows = []contentRow{
	{c + `<c>1</c>` + nuI, ""},
	{c + `<c>09</c>` + nuI, "cvc-identity-constraint"},
	{c + bad, "cvc-type"},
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
// element; its rows; letters, the children TestDecodeWords strings together; and
// check, which runs checkEntry on doc and names codec.Decode's outcome on it.
type entry struct {
	local   string
	rows    []contentRow
	letters []string
	check   func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// branches are the codec.WithBranches of each sealed interface, and each
// instantiation of Nillable, the entries reach.
var branches = []codec.Option{
	codec.WithBranches[Ac](AcA{}, AcB{}),
	codec.WithBranches[Nc](NcX{}, NcY{}),
	codec.WithBranches[Vc](VcX{}, VcY{}),
	codec.WithBranches[Ic](IcI{}, IcR{}),
	codec.WithBranches[Kc](KcX{}, KcY{}),
	codec.WithBranches[Nu](UInt(0), UBoolean(false)),
	codec.WithBranches[Vu](UInt(0), UBoolean(false)),
	codec.WithBranches[Du](UInt(0), UBoolean(false)),
	codec.WithBranches[Ku](UInt(0), UBoolean(false)),
	codec.WithBranches[Au](AuUnionDate{}, AuUnionInt(0)),
	codec.WithBranches[KSubstitutionGroup](KSubstitutionGroupKl{}, KSubstitutionGroupKu{}, KSubstitutionGroupKc{}),
	codec.WithBranches[Picked](PickedAc{}, PickedNu{}, PickedSequence{}),
	codec.WithBranches[PicksChoice](PicksChoiceNc{}, PicksChoiceAu{}, PicksChoiceSequence{}),
	codec.WithBranches[SlottedChoice](SlottedChoiceNc{}, SlottedChoiceK{}),
	codec.WithBranches[FlatSequence](FlatSequenceNc{}, FlatSequenceNu{}),
	codec.WithBranches[O](ONu{}, OVu{}),
	codec.WithBranches[Nillable[Vc, struct{}]](Nilled[Vc, struct{}]{}, Content[Vc, struct{}]{}),
	codec.WithBranches[Nillable[Vu, struct{}]](Nilled[Vu, struct{}]{}, Content[Vu, struct{}]{}),
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode called
// with branches.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, letters ...string) entry {
	return entry{local, rows, letters, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, branches...)
		return checkEntry(t, schema, decode, branches, doc), codecOutcome(err)
	}}
}

// entries are the entries of sealedrefs.xsd's declarations whose content holds a
// ref, in its order.
var entries = []entry{
	entryOf("single", DecodeSingle, singleRows, acA, acB, `<ac/>`, ncX, ncY, `<nc/>`, nuI+auD, nuB+auI, bad+auI),
	entryOf("optional", DecodeOptional, optionalRows, ncX, ncY, nuI, nuB, bad, du, `<du/>`, kl, kuI, kcX),
	entryOf("repeated", DecodeRepeated, repeatedRows, acA, acB, ncX, ncY, nuI, nuB, bad, auD, auI),
	entryOf("members", DecodeMembers, membersRows, kl, kuI, kuB, kBad, kcX, kcY, nuI),
	entryOf("nil", DecodeNil, nilRows, vcX, vcN, `<vc/>`, vuB, vuN, `<vu/>`),
	entryOf("mixed", DecodeMixed, mixedRows, acA, `u`, nuI, nuB, bad, ncX, auD, kuI, vuN, vcN),
	entryOf("ids", DecodeIds, idsRows, `<ic><i>k</i></ic>`, `<ic><i>j</i></ic>`, `<ic><r>k</r></ic>`, `<ic><r>j</r></ic>`, `<ic/>`),
	entryOf("picked", DecodePicked, pickedRows, acA, nuI, nuB, bad, c, ncX, kl, kuB, kcX),
	entryOf("picks", DecodePicks, picksRows, ncX, ncY, auD, auI, c, nuI, nuB, bad),
	entryOf("every", DecodeEvery, everyRows, acA, `<ac/>`, nuI, nuB, bad, kl, kuB, kcX),
	entryOf("held", DecodeHeld, heldRows, ncX, ncY, `<nc/>`, nuI, nuB, bad),
	entryOf("slotted", DecodeSlotted, slottedRows, acA, acB, nuI, bad, ncX, kl, kuB, kBad),
	entryOf("flat", DecodeFlat, flatRows, ncX, ncY, `<nc/>`, nuI, nuB, bad),
	entryOf("nests", DecodeNests, nestsRows, `<n>`+auD+`</n>`, `<n>`, `<o>`+nuI+`</o>`, `<o>`+vuN+`</o>`, auI, `</n>`),
	entryOf("open", DecodeOpen, openRows, ncX, `<nc/>`, nuI, bad, `<q:w/>`),
	entryOf("uniq", DecodeUniq, uniqRows, c, `<c>09</c>`, `<c>1</c>`, nuI, bad),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows: each row's codec outcome is codec.Decode's, each valid document is
// decided to codec.Decode's value and each invalid one undecided.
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

// TestDecodeWords holds each entry to codec.Decode over every word of at most
// three of its letters: none decides a document codec.Decode charges, or to
// another value, or leaves undecided one codec.Decode decodes.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		decodes := 0
		for _, word := range words(e.letters, 3) {
			doc := document(e.local, word)
			decided, outcome := e.check(t, schema, doc)
			if outcome != "" {
				continue
			}
			decodes++
			if !decided {
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			}
		}
		if decodes == 0 {
			t.Errorf("%s: codec.Decode decodes none of its words", e.local)
		}
		t.Logf("%s: codec.Decode decodes %d words", e.local, decodes)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which checkEntry
// accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range e.rows {
			f.Add(document(e.local, row.content))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
