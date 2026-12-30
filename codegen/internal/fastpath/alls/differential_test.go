package alls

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

// parseSchema parses this package's alls.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("alls.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:alls, holds content:
// local is its name, followed, where its start tag carries attributes, by a
// space and their specifications. The prefixes o, p and xsi are bound to urn:o,
// urn:p and the XML Schema Instance namespace.
func document(local, content string) []byte {
	name, _, _ := strings.Cut(local, " ")
	return []byte(`<` + local + ` xmlns="urn:alls" xmlns:o="urn:o" xmlns:p="urn:p" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + name + `>`)
}

// threeRows are three's contents, all(a, b, c?).
var threeRows = []contentRow{
	{`<a>x</a><b>1</b><c>y</c>`, ""},
	// Reading an all by a sequence's positional index leaves undecided this row,
	// the next, the last valid one, and each other entry's valid row whose
	// children are out of {particles} order.
	{`<c>y</c><b>1</b><a>x</a>`, ""},
	{`<b>1</b><c>y</c><a>x</a>`, ""},
	{`<a>x</a><b>1</b>`, ""},
	{`<b>1</b><a>x</a>`, ""},
	// Each of the next three is decided where no {max occurs} is tested
	// (cvc-accept clause 2.2).
	{`<a/><b>1</b><a/>`, "cvc-complex-content"},
	{`<a/><a/><b>1</b>`, "cvc-complex-content"},
	{`<c/><c/><a/><b>1</b>`, "cvc-complex-content"},
	// Each of the next three is decided where every particle is read as optional
	// (cvc-accept clause 2.1).
	{`<b>1</b>`, "cvc-complex-content"},
	{`<c/><a/>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
	{`<a/><b>1</b><z/>`, "cvc-complex-content"},
	{`<a/>t<b>1</b>`, "cvc-complex-type"},
}

// manyRows are many's contents, all(a{2,3}, b).
var manyRows = []contentRow{
	{`<a>x</a><b/><a>y</a>`, ""},
	{`<a>x</a><a>y</a><b/><a>z</a>`, ""},
	{`<b/><a/><a/>`, ""},
	// Four a, split by b: decided where a repeated particle's {max occurs} is not
	// tested.
	{`<a/><a/><b/><a/><a/>`, "cvc-complex-content"},
	// One a: decided where only its presence is tested, not its {min occurs}.
	{`<a/><b/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{`<a/><a/>`, "cvc-complex-content"},
}

// someRows are some's contents, all(a{1,unbounded}, b).
var someRows = []contentRow{
	{`<a>v</a><b/><a>w</a><a>x</a><a>y</a>`, ""},
	{`<b/><a/>`, ""},
	// No a: decided where presence is tested of an unrepeated particle alone,
	// since particle.short renders no test of a {min occurs} of 1.
	{`<b/>`, "cvc-complex-content"},
	{`<a/>`, "cvc-complex-content"},
	{`<b/><a/><b/>`, "cvc-complex-content"},
}

// anyRows are any's contents, all(a{0,unbounded}, b).
var anyRows = []contentRow{
	{`<b/>`, ""},
	{`<a>x</a><b/><a>y</a>`, ""},
	{`<a/><a/>`, "cvc-complex-content"},
	{``, "cvc-complex-content"},
}

// optionalRows are optional's contents, all{0,1}(a, b), held as *OptionalAll.
var optionalRows = []contentRow{
	// No child, no occurrence: running the end tests whatever seen holds leaves
	// this row and the next undecided.
	{``, ""},
	{"\n", ""},
	{`<a>x</a><b>y</b>`, ""},
	{`<b>y</b><a>x</a>`, ""},
	// Decided where the presence of an unrepeated particle's child does not bar
	// another: an all occurs at most once.
	{`<a/><b/><a/><b/>`, "cvc-complex-content"},
	// Each of the next two is decided where every particle is read as optional.
	{`<a/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
}

// optionalManyRows are optionalMany's contents, all{0,1}(a{2,3}, b?), held as
// *OptionalManyAll.
var optionalManyRows = []contentRow{
	{``, ""},
	{`<a>x</a><b/><a>y</a>`, ""},
	{`<a/><a/>`, ""},
	// One a: decided where only its presence is tested.
	{`<b/><a/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
	{`<a/><a/><a/><b/><a/>`, "cvc-complex-content"},
}

// emptiableRows are emptiable's contents, all{0,1}(a?, b?), spliced.
var emptiableRows = []contentRow{
	{``, ""},
	{`<b>y</b>`, ""},
	{`<b>y</b><a>x</a>`, ""},
	{`<a/><b/><a/>`, "cvc-complex-content"},
}

// groupedRows are grouped's contents, the all group AG, all(a, b?), by <group ref>.
var groupedRows = []contentRow{
	{`<a>x</a>`, ""},
	{`<b>y</b><a>x</a>`, ""},
	{`<b/>`, "cvc-complex-content"},
	{`<a/><a/>`, "cvc-complex-content"},
}

// regroupedRows are regrouped's contents, all(AG, c), AG's particles in its place.
var regroupedRows = []contentRow{
	{`<a>x</a><c>z</c><b>y</b>`, ""},
	{`<c>z</c><a>x</a>`, ""},
	{`<a/><b/>`, "cvc-complex-content"},
	{`<c>z</c><b/>`, "cvc-complex-content"},
}

// mergedRows are merged's contents, all(a, b?) extended by all(c).
var mergedRows = []contentRow{
	{`<c>z</c><b>y</b><a>x</a>`, ""},
	{`<a>x</a><c>z</c>`, ""},
	{`<a/><b/>`, "cvc-complex-content"},
	{`<c/>`, "cvc-complex-content"},
}

// headedRows are headed's contents, all(ref h, b), h's group holding m.
var headedRows = []contentRow{
	{`<m>x</m><b/>`, ""},
	{`<b/><h>x</h>`, ""},
	// This row and the next are decided where no test counts the members'
	// children together.
	{`<h/><b/><m/>`, "cvc-complex-content"},
	{`<m/><m/><b/>`, "cvc-complex-content"},
	{`<b/>`, "cvc-complex-content"},
}

// loneRows are lone's contents, all(ref none), none abstract and alone in its group.
var loneRows = []contentRow{
	{``, "cvc-complex-content"},
	{`<none/>`, "cvc-elt"},
}

// loneOptionalRows are loneOptional's contents, all(ref none?).
var loneOptionalRows = []contentRow{
	{``, ""},
	{`<none/>`, "cvc-elt"},
}

// wholeRows are whole's contents, all(n, r), n of the nested type NT and r of
// xs:anyType itself.
var wholeRows = []contentRow{
	{`<n><x>1</x></n><r>t<q/></r>`, ""},
	{`<r/><n><x/></n>`, ""},
	{`<n/><r/>`, "cvc-complex-content"},
	{`<r/>`, "cvc-complex-content"},
	{`<n><x/></n><r/><r/>`, "cvc-complex-content"},
}

// linkedRows are linked's contents, all(i, k), of xs:ID and of xs:IDREF.
var linkedRows = []contentRow{
	{`<k>p</k><i>p</i>`, ""},
	{`<i>p</i><k>p</k>`, ""},
	{`<k>q</k><i>p</i>`, "cvc-id"},
}

// openRows are open's contents, all(a, b), its start tag carrying the use u and an
// attribute the {attribute wildcard} admits.
var openRows = []contentRow{
	{`<b/><a>x</a>`, ""},
	{`<a/><b/>`, ""},
	{`<a/>`, "cvc-complex-content"},
}

// uniqueRows are unique's contents, all(x{1,unbounded}, y), under the unique uniqueU
// over x and its value.
var uniqueRows = []contentRow{
	{`<x>1</x><y/><x>2</x>`, ""},
	// Two x equal in value (cvc-identity-constraint clause 4.1).
	{`<x>1</x><y/><x>01</x>`, "cvc-identity-constraint"},
	{`<y/>`, "cvc-complex-content"},
}

// uniqueHeldRows are uniqueHeld's contents, all{0,1}(x{1,unbounded}, y), held as
// *UniqueHeldAll, under the unique uniqueHeldU over x and its value.
var uniqueHeldRows = []contentRow{
	{``, ""},
	{`<x>1</x><y/><x>2</x>`, ""},
	{`<x>1</x><y/><x>01</x>`, "cvc-identity-constraint"},
	{`<x>1</x>`, "cvc-complex-content"},
}

// keyHeldRows are keyHeld's contents, all{0,1}(x?, y), held as *KeyHeldAll, under the
// key keyHeldK over keyHeld itself and y.
var keyHeldRows = []contentRow{
	{`<y>v</y><x>1</x>`, ""},
	{`<y/>`, ""},
	// No occurrence, so no y for the key's field to select
	// (cvc-identity-constraint clause 4.2.1).
	{``, "cvc-identity-constraint"},
	{`<x>1</x>`, "cvc-complex-content"},
}

// runsRows are runs' contents, all(f, b), f of the nested type FL, (x{1,2}, y?){2,2},
// flattened, so held as one FLSequence value per child.
var runsRows = []contentRow{
	{`<b/><f><x>1</x><x>2</x><y>3</y></f>`, ""},
	{`<f><x>1</x><y>2</y><x>3</x></f><b/>`, ""},
	{`<f><x>1</x></f><b/>`, "cvc-complex-content"},
	{`<b/><f><x/><y/><x/><y/><x/></f>`, "cvc-complex-content"},
	{`<f><x/><x/></f><b/><f><x/><x/></f>`, "cvc-complex-content"},
	{`<f><x/><x/></f>`, "cvc-complex-content"},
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

// entry is one declaration's entry under test: the local name of its
// document element, and any attribute specifications, as document takes them;
// its rows; letters, one element per particle, or two of distinct values,
// which words strings together; held, contents of documents codec.Decode
// decodes and the entry leaves undecided, none where it decides every word of
// letters codec.Decode decodes; and check, which runs checkEntry on doc and
// names codec.Decode's outcome on it.
type entry struct {
	local   string
	rows    []contentRow
	letters []string
	held    []string
	check   func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, codec.Decode
// called with options.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, letters []string, options ...codec.Option) entry {
	return entry{local, rows, letters, nil, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// ab and abc are the letters of the entries whose particles are a and b, and
// c beside them, and xy those of the three under a unique or a key.
var (
	ab  = []string{`<a>x</a>`, `<b>1</b>`}
	abc = append(slices.Clone(ab), `<c>z</c>`)
	xy  = []string{`<x>1</x>`, `<x>2</x>`, `<y/>`}
)

// noneBranches are the branches of the interface of none's group, which holds
// no declaration a child may name.
var noneBranches = codec.WithBranches[NoneSubstitutionGroup]()

// entries are the entries, in alls.xsd's order.
var entries = slices.Concat(elementEntries, wildcardEntries)

// elementEntries are the entries of the declarations whose alls hold no
// wildcard, in alls.xsd's order.
var elementEntries = []entry{
	entryOf("three", DecodeThree, threeRows, abc),
	entryOf("many", DecodeMany, manyRows, ab),
	entryOf("some", DecodeSome, someRows, ab),
	entryOf("any", DecodeAny, anyRows, ab),
	entryOf("optional", DecodeOptional, optionalRows, ab),
	entryOf("optionalMany", DecodeOptionalMany, optionalManyRows, ab),
	entryOf("emptiable", DecodeEmptiable, emptiableRows, ab),
	entryOf("grouped", DecodeGrouped, groupedRows, ab),
	entryOf("regrouped", DecodeRegrouped, regroupedRows, abc),
	entryOf("merged", DecodeMerged, mergedRows, abc),
	entryOf("headed", DecodeHeaded, headedRows, []string{`<h>x</h>`, `<m>y</m>`, `<b/>`}, hBranches),
	entryOf("lone", DecodeLone, loneRows, []string{`<none/>`}, noneBranches),
	entryOf("loneOptional", DecodeLoneOptional, loneOptionalRows, []string{`<none/>`}, noneBranches),
	entryOf("whole", DecodeWhole, wholeRows, []string{`<n><x>1</x></n>`, `<r>t<q/></r>`}),
	entryOf("linked", DecodeLinked, linkedRows, []string{`<i>p</i>`, `<k>p</k>`, `<k>q</k>`}),
	entryOf(`open u="k" z="w"`, DecodeOpen, openRows, ab),
	entryOf("unique", DecodeUnique, uniqueRows, xy),
	entryOf("uniqueHeld", DecodeUniqueHeld, uniqueHeldRows, xy),
	entryOf("keyHeld", DecodeKeyHeld, keyHeldRows, xy),
	entryOf("runs", DecodeRuns, runsRows, []string{`<f><x>1</x><x>2</x><y>3</y></f>`, `<f><x>1</x></f>`, `<b/>`}, codec.WithBranches[FLSequence](FLSequenceX{}, FLSequenceY{})),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows, no content repeated among them: each row's codec outcome is
// codec.Decode's, each valid document is decided to codec.Decode's value and
// each invalid one, and each of its held ones, undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		contents := make([]string, len(e.rows))
		for i, row := range e.rows {
			contents[i] = row.content
		}
		if distinct := len(slices.Compact(slices.Sorted(slices.Values(contents)))); distinct != len(contents) {
			t.Errorf("%s: %d distinct contents among %d rows", e.local, distinct, len(contents))
		}
		var valid, invalid int
		for _, row := range e.rows {
			doc := document(e.local, row.content)
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			switch {
			case row.codec == "" && !decided:
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			case row.codec == "":
				valid++
			default:
				invalid++
			}
		}
		for _, content := range e.held {
			doc := document(e.local, content)
			if decided, outcome := e.check(t, schema, doc); decided || outcome != "" {
				t.Errorf("%q: %s's entry decides it: %t; codec.Decode's outcome is %q, want undecided and none", doc, e.local, decided, outcome)
			}
		}
		t.Logf("%s: %d valid rows decided; %d invalid rows undecided", e.local, valid, invalid)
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
// five of its letters, each order and each count of its particles' children
// among them: the entry decides exactly the documents codec.Decode decodes,
// to the value it gives, or, where it has held documents, no others.
func TestDecodeWords(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		var decides, leaves int
		for _, word := range words(e.letters, 5) {
			doc := document(e.local, word)
			decided, outcome := e.check(t, schema, doc)
			if decided != (outcome == "") && len(e.held) == 0 {
				t.Errorf("%q: %s's entry decides it: %t; codec.Decode's outcome is %q", doc, e.local, decided, outcome)
			}
			if decided {
				decides++
				continue
			}
			leaves++
		}
		t.Logf("%s: %d words decided, %d undecided", e.local, decides, leaves)
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which
// checkEntry accepts.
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
