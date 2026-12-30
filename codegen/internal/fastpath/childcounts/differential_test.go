package childcounts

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

// parseSchema parses this package's childcounts.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("childcounts.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// bindings bind the prefix c to childcounts.xsd's namespace, and xsi, leaving an
// unprefixed name in none.
const bindings = ` xmlns:c="urn:childcounts" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"`

// element is the start tag, its end tag and the content of the element local of
// childcounts.xsd's namespace, open holding what its start tag holds.
func element(local, open, content string) string {
	return "<c:" + local + open + ">" + content + "</c:" + local + ">"
}

// The children the rows string together, each of a value of its own but a0,
// whose value is no truth, and an, which is nilled: a, b and x in no namespace,
// and ca, k and k2 in childcounts.xsd's.
const (
	a0 = `<a>0</a>`
	a  = `<a>1</a>`
	a2 = `<a>2</a>`
	b  = `<b>3</b>`
	b2 = `<b>4</b>`
	an = `<a xsi:nil="true"/>`
	ca = `<c:a>5</c:a>`
	x  = `<x/>`
	k  = `<c:k>6</c:k>`
	k2 = `<c:k>7</c:k>`

	nilled = ` xsi:nil="true"`
)

// The misreadings row's guard names, each of which gives the row's document
// another outcome.
const (
	// dropped renders no test of the {test}, or ends no element's decode by it.
	dropped = "the {test} dropped"
	// truth reads the existence of a child as its value's truth.
	truth = "existence read as the value's truth"
	// absentZero reads an absent attribute as the integer 0.
	absentZero = "an absent attribute reads as zero"
	// swapped exchanges a comparison's operands, and unmirrored the operands of
	// one that writes the count first without exchanging its operator's sides.
	swapped    = "the operands swapped"
	unmirrored = "the operator not mirrored"
	// complemented renders fn:not over a comparison as the complementary one.
	complemented = "fn:not complements the comparator"
	// valued counts the children that have a value.
	valued = "a nilled child is no node"
	// unvoided runs no {test} of a nilled element.
	unvoided = "the nilled arm renders no condition"
	// schemaDefault takes an unprefixed name in the target namespace, and
	// testDefault ignores xpathDefaultNamespace.
	schemaDefault = "an unprefixed name takes the target namespace"
	testDefault   = "xpathDefaultNamespace ignored"
	// field counts the values of the field of the first particle of the name.
	field = "counts the declared field alone"
	// assumed takes a wildcard's child to be of the name.
	assumed = "the wildcard's child assumed"
	// sealedDrops and wrapperDrops lose the {assertions} of a type whose Go type
	// is a choice's sealed interface and of a wildcard wrapper.
	sealedDrops  = "the sealed choice drops its conditions"
	wrapperDrops = "the wildcard wrapper drops its conditions"
	// head reads a member's child, which the head's field holds, as the head's.
	head = "the head's field read as existence of h"
	// early leaves a type of no attribute use and no {attribute wildcard} its
	// {test}s undecided, or unrendered.
	early = "startSource's early return"
	// depthless counts a start tag at another depth: the document element's.
	depthless = "a start tag of any depth counted"
	// inherited drops a base type's {test}, and own the derived type's.
	inherited = "the base type's {test} dropped"
	own       = "the derived type's {test} dropped"
	// regression guards against no misreading.
	regression = "regression"
)

// row is one element of childcounts.xsd TestRows compares DecodeN and
// codec.Decode on: its local name, what its start tag holds, its content,
// whether codec.Decode decodes it, being charged cvc-assertion where it does
// not, and the misreading its outcome fails under.
type row struct {
	local, open, content string
	valid                bool
	guard                string
}

// rows are issue #5016's acceptance rows, and one of each outcome of every other
// content a decode function reads, in childcounts.xsd's order.
var rows = []row{
	{"equal", ` x="2"`, a + a2, true, regression},
	{"equal", ` x="0"`, "", true, regression},
	{"equal", ` x="2"`, a, false, dropped},
	{"equal", "", "", false, absentZero},
	{"greater", ` x="3"`, a + a2, true, swapped},
	{"greater", ` x="1"`, a + a2, false, swapped},
	{"greater", "", "", false, dropped},
	{"less", ` x="3"`, a + a2, true, unmirrored},
	{"less", ` x="1"`, a + a2, false, unmirrored},
	{"atMost", ` x="2"`, a + a2, true, regression},
	{"atMost", ` x="3"`, a, true, unmirrored},
	{"atMost", ` x="1"`, a + a2, false, unmirrored},
	{"unequal", "", a, true, complemented},
	{"unequal", ` x="2"`, a, true, regression},
	{"unequal", ` x="1"`, a, false, dropped},

	{"present", "", a0, true, truth},
	{"present", "", "", false, dropped},
	{"lone", ` x="0"`, "", true, regression},
	{"lone", ` x="0"`, a, false, dropped},
	{"lone", ` x="0"`, b, false, dropped},
	{"lone", "", "", false, dropped},
	{"nilPresent", "", an, true, valued},
	{"nilPresent", "", "", false, dropped},
	{"nilOne", "", an, true, valued},
	{"nilOne", "", a + an, false, valued},
	{"none", "", "", true, regression},
	{"none", "", a, false, dropped},

	{"local", "", ca, false, schemaDefault},
	{"target", "", ca, true, testDefault},
	{"target", "", "", false, dropped},

	{"skips", "", a + a2, true, field},
	{"skips", "", a, false, dropped},
	{"skips", "", a + x, false, assumed},
	{"skips", "", x + a + a2, true, field},
	{"laxes", "", k + k2, true, field},
	{"laxes", "", k + x, false, assumed},
	{"laxLocal", "", a + x, false, assumed},
	{"twice", "", a + b + a2, true, field},
	{"twice", "", b + a2, false, dropped},
	{"open", "", a + a2, true, field},
	{"open", "", x + a, false, assumed},
	{"headed", "", `<c:h>1</c:h>`, true, regression},
	{"headed", "", `<c:m>1</c:m>`, false, head},
	{"sole", "", a, true, regression},
	{"sole", "", b, false, wrapperDrops},

	{"pick", "", a, true, regression},
	{"pick", "", b, false, sealedDrops},
	{"heldPick", "", a, true, regression},
	{"heldPick", ` x="1"`, b, false, dropped},
	{"runPick", "", a + b + a2 + b2, true, regression},
	{"runPick", "", a + b + b2, false, dropped},

	{"held", "", a + b + a2 + b2, true, regression},
	{"held", "", a + b, false, dropped},
	{"held", "", "", false, dropped},
	{"flat", "", a + b, true, regression},
	{"flat", "", a + a2, false, dropped},
	{"flat", "", "", false, dropped},
	{"all", "", a + b + a2, true, regression},
	{"all", "", b + a, false, dropped},
	{"heldAll", "", b + a, true, regression},
	{"heldAll", "", "", false, dropped},

	{"bare", "", "", true, early},
	{"bareNever", "", "", false, early},
	{"bareEqual", ` x="0"`, "", true, regression},
	{"bareEqual", ` x="1"`, "", false, dropped},
	{"bareEqual", "", "", false, absentZero},
	{"simple", "", "1", true, early},
	{"simpleNever", "", "1", false, early},

	{"mixed", "", "p" + a + "q" + a2 + "r", true, regression},
	{"mixed", "", "p" + a + "q", false, dropped},
	{"quiet", "", "p", true, regression},
	{"deep", "", `<a>` + a + `</a><a/>`, true, depthless},
	{"deep", "", `<a>` + a + `</a>`, false, depthless},
	{"own", "", `<c:own>1</c:own>`, true, regression},
	{"own", "", "", false, depthless},
	{"extended", "", a + b + b2, true, regression},
	{"extended", "", a + b, false, own},
	{"extended", "", b + b2, false, inherited},

	{"nilNone", "", "", true, regression},
	{"nilNone", "", a, false, dropped},
	{"nilNone", nilled, "", true, regression},
	{"nilA", "", a0, true, regression},
	{"nilA", "", "", false, dropped},
	{"nilA", nilled, "", false, unvoided},
	{"nilEqual", ` x="0"` + nilled, "", true, regression},
	{"nilEqual", ` x="1"` + nilled, "", false, unvoided},
	{"nilPick", "", a, true, regression},
	{"nilPick", "", b, false, sealedDrops},
	{"nilPick", nilled, "", false, sealedDrops},
	{"nilHeldPick", ` x="1"`, a, true, regression},
	{"nilHeldPick", ` x="1"` + nilled, "", false, unvoided},
	{"nilSole", "", a, true, regression},
	{"nilSole", "", b, false, wrapperDrops},
	{"nilSole", nilled, "", false, wrapperDrops},
	{"nilBare", "", "", true, regression},
	{"nilBare", nilled, "", true, regression},
	{"nilSimple", "", "1", true, regression},
	{"nilSimple", nilled, "", true, regression},
	{"nilSimpleNever", "", "1", false, dropped},
	{"nilSimpleNever", nilled, "", false, unvoided},

	{"tabled", "", a, true, regression},
	{"tabled", ` kind="two"`, a + a2, true, regression},
	{"tabled", ` kind="two"`, a, false, dropped},
}

// outcome names err, codec.Decode's error: "" for none, the Rule of its first
// violation for a charged instance, and the text of any other error.
func outcome(err error) string {
	var source *xsderr.Error
	switch violations := codec.ViolationsOf(err); {
	case err == nil:
		return ""
	case len(violations) > 0:
		return string(violations[0].Rule)
	case errors.As(err, &source):
		return string(source.Rule)
	}
	return err.Error()
}

// entry is one top-level element of childcounts.xsd under test: its local name;
// and check, which fails unless its DecodeN keeps on doc both arms of the entry
// contract package codegen's doc states under "The Emitter seam", a decided
// document's value compared with codec.Decode's by reflect.DeepEqual, and
// reports whether DecodeN decided doc and the outcome of codec.Decode on it.
type entry struct {
	local string
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, codecs string)
}

// entryOf is the entry of the element local, whose type is N and whose DecodeN
// is decode, codec.Decode[N] being called with opts.
func entryOf[N any](local string, decode func([]byte) (N, error), opts ...codec.Option) entry {
	return entry{local, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		t.Helper()
		want, cerr := codec.Decode[N](schema, strict.New(), doc, opts...)
		got, err := decode(doc)
		switch {
		case err != nil:
			if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, *new(N)) {
				t.Errorf("%q: Decode = (%#v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, err)
			}
		case cerr != nil || !reflect.DeepEqual(got, *want):
			t.Errorf("%q: Decode decides %#v, codec.Decode gives (%#v, %v)", doc, got, want, cerr)
		}
		return err == nil, outcome(cerr)
	}}
}

// nils is the codec.WithBranches of Nillable[T, A].
func nils[T, A any]() codec.Option {
	return codec.WithBranches[Nillable[T, A]](Nilled[T, A]{}, Content[T, A]{})
}

// The codec.WithBranches of the other sealed interfaces the entries reach.
var (
	headBranches     = codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupM{})
	pickBranches     = codec.WithBranches[Pick](PickA{}, PickB{})
	heldPickBranches = codec.WithBranches[HeldPickChoice](HeldPickChoiceA{}, HeldPickChoiceB{})
	runPickBranches  = codec.WithBranches[RunPickChoice](RunPickChoiceSequence{}, RunPickChoiceB{})
	flatBranches     = codec.WithBranches[FlatSequence](FlatSequenceA{}, FlatSequenceB{})
	tabledBranches   = codec.WithBranches[Tabled](TabledTwo{}, TabledFree{})
	nilPickBranches  = codec.WithBranches[NilPick](NilPickA{}, NilPickB{})
)

// entries are the entries of childcounts.xsd's elements but h, m and k, of xs:int,
// in its order.
var entries = []entry{
	entryOf("equal", DecodeEqual),
	entryOf("greater", DecodeGreater),
	entryOf("less", DecodeLess),
	entryOf("atMost", DecodeAtMost),
	entryOf("unequal", DecodeUnequal),
	entryOf("present", DecodePresent),
	entryOf("lone", DecodeLone),
	entryOf("nilPresent", DecodeNilPresent, nils[int32, struct{}]()),
	entryOf("nilOne", DecodeNilOne, nils[int32, struct{}]()),
	entryOf("none", DecodeNone),
	entryOf("local", DecodeLocal),
	entryOf("target", DecodeTarget),
	entryOf("skips", DecodeSkips),
	entryOf("laxes", DecodeLaxes),
	entryOf("laxLocal", DecodeLaxLocal),
	entryOf("twice", DecodeTwice),
	entryOf("open", DecodeOpen),
	entryOf("headed", DecodeHeaded, headBranches),
	entryOf("sole", DecodeSole),
	entryOf("pick", DecodePick, pickBranches),
	entryOf("heldPick", DecodeHeldPick, heldPickBranches),
	entryOf("runPick", DecodeRunPick, runPickBranches),
	entryOf("held", DecodeHeld),
	entryOf("flat", DecodeFlat, flatBranches),
	entryOf("all", DecodeAll),
	entryOf("heldAll", DecodeHeldAll),
	entryOf("bare", DecodeBare),
	entryOf("bareNever", DecodeBareNever),
	entryOf("bareEqual", DecodeBareEqual),
	entryOf("simple", DecodeSimple),
	entryOf("simpleNever", DecodeSimpleNever),
	entryOf("mixed", DecodeMixed),
	entryOf("quiet", DecodeQuiet),
	entryOf("deep", DecodeDeep),
	entryOf("own", DecodeOwn),
	entryOf("extended", DecodeExtended),
	entryOf("nilNone", DecodeNilNone, nils[NilNone, struct{}]()),
	entryOf("nilA", DecodeNilA, nils[NilA, struct{}]()),
	entryOf("nilEqual", DecodeNilEqual, nils[NilEqual, NilEqualAttributes]()),
	entryOf("nilPick", DecodeNilPick, nils[NilPick, struct{}](), nilPickBranches),
	entryOf("nilHeldPick", DecodeNilHeldPick, nils[NilHeldPick, NilHeldPickAttributes](), heldPickBranches),
	entryOf("nilSole", DecodeNilSole, nils[NilSole, struct{}]()),
	entryOf("nilBare", DecodeNilBare, nils[NilBare, struct{}]()),
	entryOf("nilSimple", DecodeNilSimple, nils[NilSimple, struct{}]()),
	entryOf("nilSimpleNever", DecodeNilSimpleNever, nils[NilSimpleNever, struct{}]()),
	entryOf("tabled", DecodeTabled, tabledBranches),
	entryOf("matched", DecodeMatched),
	entryOf("nest", DecodeNest,
		nils[int32, struct{}](), headBranches, pickBranches, heldPickBranches,
		runPickBranches, flatBranches, nils[NilNone, struct{}](), nils[NilA, struct{}](),
		nils[NilEqual, NilEqualAttributes](), nils[NilPick, struct{}](), nilPickBranches, nils[NilHeldPick, NilHeldPickAttributes](),
		nils[NilSole, struct{}](), nils[NilBare, struct{}](), nils[NilSimple, struct{}](),
		nils[NilSimpleNever, struct{}](), tabledBranches),
}

// entryNamed is the entry of the element local.
func entryNamed(t testing.TB, local string) entry {
	t.Helper()
	i := slices.IndexFunc(entries, func(e entry) bool { return e.local == local })
	if i < 0 {
		t.Fatalf("no entry %s", local)
	}
	return entries[i]
}

// checkRow fails unless codec.Decode's outcome on doc, a document of e, is ""
// where valid is true and cvc-assertion otherwise, and e's DecodeN decides doc
// exactly where it is "", to the same value.
func checkRow(t *testing.T, schema *xsd.Schema, e entry, doc string, valid bool) {
	t.Helper()
	want := "cvc-assertion"
	if valid {
		want = ""
	}
	decided, codecs := e.check(t, schema, []byte(doc))
	if codecs != want {
		t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, codecs, want)
	}
	if decided != valid {
		t.Errorf("%q: %s's entry decides it: %t; the row's outcome is %q", doc, e.local, decided, want)
	}
}

// TestRows holds each row's element, as the document element and as the child of
// nest, to codec.Decode.
func TestRows(t *testing.T) {
	schema := parseSchema(t)
	for _, r := range rows {
		t.Run(r.local+": "+r.guard, func(t *testing.T) {
			checkRow(t, schema, entryNamed(t, r.local), element(r.local, bindings+r.open, r.content), r.valid)
			checkRow(t, schema, entryNamed(t, "nest"), element("nest", bindings, element(r.local, r.open, r.content)), r.valid)
		})
	}
}

// TestRowsMatched holds each row's element of a type a wildcard's match may
// have, one not nillable and of no {type table}, as the child of matched's
// strict wildcard, held raw, to codec.Decode: a decode function run on a match
// tests its type's {assertions} too.
func TestRowsMatched(t *testing.T) {
	schema := parseSchema(t)
	n := 0
	for _, r := range rows {
		if r.local == "tabled" || len(r.local) > 3 && r.local[:3] == "nil" && r.local != "nilPresent" && r.local != "nilOne" {
			continue
		}
		n++
		checkRow(t, schema, entryNamed(t, "matched"), element("matched", bindings, "<z>1</z>"+element(r.local, r.open, r.content)), r.valid)
	}
	if n == 0 {
		t.Error("no row is of a type a match may have")
	}
}

// TestLaxLocal pins the one document of rows' shapes codec.Decode decodes and the
// entry does not: laxLocal's second a is the lax wildcard's, whose locally
// declared type xs:int is no xs:anyType, which package codegen's doc leaves
// undecided of a sequence's lax wildcard whatever the type's {assertions}.
func TestLaxLocal(t *testing.T) {
	doc := element("laxLocal", bindings, a+a2)
	if decided, codecs := entryNamed(t, "laxLocal").check(t, parseSchema(t), []byte(doc)); decided || codecs != "" {
		t.Errorf("%q: laxLocal's entry decides it: %t; codec.Decode's outcome is %q; want undecided and none", doc, decided, codecs)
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

// TestWords holds each entry but nest's and matched's, as the document element
// and as the child of nest, to codec.Decode over every word of at most three
// children, under no attribute, x of 1 and xsi:nil, or the kind tabled's table
// tests: DecodeN decides exactly the documents codec.Decode decodes, to its
// values, but that the two whose wildcard is lax leave undecided a child of no
// match it does not hold raw: one TestLaxLocal's comment describes, and one
// carrying xsi:nil.
func TestWords(t *testing.T) {
	schema := parseSchema(t)
	nest := entryNamed(t, "nest")
	decodes, charged := 0, 0
	for _, e := range entries {
		opens := []string{"", ` x="1"`, nilled}
		switch e.local {
		case "nest", "matched":
			continue
		case "tabled":
			opens = []string{"", ` kind="two"`}
		}
		for _, open := range opens {
			for _, word := range words([]string{a, b, an, k}, 3) {
				for _, place := range []struct {
					entry
					doc string
				}{
					{e, element(e.local, bindings+open, word)},
					{nest, element("nest", bindings, element(e.local, open, word))},
				} {
					decided, codecs := place.check(t, schema, []byte(place.doc))
					if decided != (codecs == "") && (decided || !strings.HasPrefix(e.local, "lax")) {
						t.Errorf("%q: %s's entry decides it: %t; codec.Decode's outcome is %q", place.doc, place.local, decided, codecs)
					}
					switch codecs {
					case "":
						decodes++
					case "cvc-assertion":
						charged++
					}
				}
			}
		}
	}
	t.Logf("codec.Decode decodes %d documents and charges %d cvc-assertion", decodes, charged)
	if decodes < 150 || charged < 300 {
		t.Errorf("codec.Decode decodes %d documents and charges %d cvc-assertion: a part of the differential is all but empty", decodes, charged)
	}
}
