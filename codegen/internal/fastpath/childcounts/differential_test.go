package childcounts

import (
	"errors"
	"math/big"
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
// whose value is no truth, an and bn, which are nilled, and ae and te, which hold no
// character: a, b, t and x in no namespace, and the others in childcounts.xsd's.
const (
	a0 = `<a>0</a>`
	a  = `<a>1</a>`
	a2 = `<a>2</a>`
	a3 = `<a>3</a>`
	a4 = `<a>4</a>`
	ae = `<a/>`
	b  = `<b>3</b>`
	b2 = `<b>4</b>`
	bn = `<b xsi:nil="true"/>`
	an = `<a xsi:nil="true"/>`
	ca = `<c:a>5</c:a>`
	x  = `<x/>`
	k  = `<c:k>6</c:k>`
	k2 = `<c:k>7</c:k>`
	h  = `<c:h>1</c:h>`
	h2 = `<c:h>2</c:h>`
	m2 = `<c:m>2</c:m>`
	tx = `<t>x</t>`
	ty = `<t>y</t>`
	te = `<t/>`
	wx = `<c:w>x</c:w>`
	wy = `<c:w>y</c:w>`

	bOne   = `<b>1</b>`
	bTwo   = `<b>2</b>`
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
	// firstOnly reads the value of the first child of the name alone.
	firstOnly = "the first child's value alone"
	// existential reads a comparison that takes one value as one that some
	// value satisfies.
	existential = "gt, eq or mod read as existential"
	// settled reads a member raising an error as false under fn:not.
	settled = "a raise read as false"
	// absorbed reads a {test} as raising wherever a member of it does.
	absorbed = "a raise read as the whole {test}'s"
	// zeroed reads a nilled child as the integer 0.
	zeroed = "a nilled child reads as zero"
	// numbered counts children where a comparison takes one value.
	numbered = "children counted in place of values"
	// ahead runs a {test} at the start tag.
	ahead = "the {test} run at the start tag"
	// unsupplied reads no {value constraint}'s value of a child.
	unsupplied = "a child's default not read"
	// narrowed reads a value through an integer type that does not hold it.
	narrowed = "the value narrowed"
	// raw compares the lexical in place of the value, and normalized a string
	// as a token.
	raw        = "the lexical compared"
	normalized = "the value normalized"
	// unmatched reads no value of a child a wildcard takes.
	unmatched = "a wildcard's match not read"
	// thenDropped and elseDropped test nothing where that branch of an `if` is
	// selected, and unconditional tests one branch whatever the condition.
	thenDropped   = "the then-branch dropped"
	elseDropped   = "the else-branch dropped"
	unconditional = "a branch tested whatever the condition"
	// eager raises the error of the branch not selected, and falling selects the
	// else-branch where the condition raises one.
	eager   = "the branch not selected raises"
	falling = "a raise in the condition selects the else-branch"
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

// rows are the acceptance rows of issues #5016, #5048 and #5053, and one of each outcome
// of every other content a decode function reads, in childcounts.xsd's order.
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

	{"anyOver", "", a2, true, ahead},
	{"anyOver", "", a + a2, true, firstOnly},
	{"anyOver", "", a, false, dropped},
	{"anyOver", "", "", false, dropped},
	{"oneOver", "", a2, true, ahead},
	{"oneOver", "", a + a2, false, existential},
	{"oneOver", "", "", false, dropped},
	{"noneOver", "", a, true, regression},
	{"noneOver", "", "", true, complemented},
	{"noneOver", "", a + a2, false, complemented},
	{"notOneOver", "", "", true, complemented},
	{"notOneOver", "", a, true, regression},
	{"notOneOver", "", a + a2, false, settled},
	{"notOneOver", "", a + a, false, settled},
	{"evenOne", "", a2, true, ahead},
	{"evenOne", "", a2 + a4, false, existential},
	{"evenOne", "", "", false, dropped},
	{"notEvenOne", "", a, true, regression},
	{"notEvenOne", "", "", true, complemented},
	{"notEvenOne", "", a + a3, false, settled},
	{"countOver", "", a + a2, true, firstOnly},
	{"countOver", "", a + a, false, dropped},
	{"countOver", "", a2, false, dropped},

	{"voidUnder", "", an, false, zeroed},
	{"voidUnder", "", an + a0, true, regression},
	{"voidNoneUnder", "", an, true, zeroed},
	{"voidNoneUnder", "", an + a0, false, dropped},
	{"voidOneOver", "", an + a2, true, numbered},
	{"voidOneOver", "", a2 + an, true, numbered},
	{"voidOneOver", "", a2 + a2, false, existential},
	{"voidOneOver", "", an, false, dropped},

	{"fallback", "", ae, true, unsupplied},
	{"fallback", "", "", false, dropped},
	{"voidFallback", "", ae, true, unsupplied},
	{"voidFallback", "", an, false, dropped},
	{"textFallback", "", te, true, unsupplied},
	{"textFallback", "", "", false, dropped},

	{"anyText", "", tx, true, ahead},
	{"anyText", "", ty + tx, true, firstOnly},
	{"anyText", "", ty, false, dropped},
	{"anyText", "", "", false, dropped},
	{"anyText", "", `<t> x </t>`, false, normalized},
	{"anyText", "", `<t>x<!--c--></t>`, true, regression},
	{"noText", "", "", true, complemented},
	{"noText", "", ty, true, regression},
	{"noText", "", ty + tx, false, complemented},
	{"oneText", "", tx, true, ahead},
	{"oneText", "", tx + tx, false, existential},
	{"oneText", "", "", false, dropped},
	{"notOneText", "", "", true, complemented},
	{"notOneText", "", ty, true, regression},
	{"notOneText", "", ty + ty, false, settled},
	{"kinds", "", `<t> x </t>`, true, raw},
	{"kinds", "", `<u>x</u>`, true, regression},
	{"kinds", "", ty, false, dropped},
	{"attrText", ` s="x"`, "", true, regression},
	{"attrText", ` s="y"`, "", false, dropped},
	{"attrText", "", "", false, dropped},
	{"notAttrText", ` s="y"`, "", true, regression},
	{"notAttrText", "", "", true, complemented},
	{"notAttrText", ` s="x"`, "", false, dropped},
	{"attrURI", "", "", true, regression},
	{"attrURI", ` s=" x "`, "", true, raw},
	{"attrURI", ` s="y"`, "", false, dropped},

	{"either", "", a, true, regression},
	{"either", "", b, true, regression},
	{"either", "", "", false, dropped},
	{"neither", "", "", true, regression},
	{"neither", "", a + a2, false, settled},
	{"neither", "", b, false, dropped},
	{"notBothLast", "", a + a2, true, absorbed},
	{"notBothLast", "", a + a2 + b, false, settled},
	{"notBothLast", "", a2 + b, false, dropped},
	{"notBothFirst", "", a + a2, true, absorbed},
	{"notBothFirst", "", a + a2 + b, false, settled},
	{"eitherLast", "", a + a2 + b, true, absorbed},
	{"eitherLast", "", a + a2, false, existential},
	{"eitherFirst", "", a + a2 + b, true, absorbed},
	{"eitherFirst", "", a2, true, ahead},
	{"grouped", ` x="4"`, a + a2, true, absorbed},
	{"grouped", ` x="4"`, "", false, dropped},
	{"grouped", ` x="1"`, a2, true, regression},
	{"grouped", "", a + a2, true, absorbed},
	{"grouped", "", a + a2 + b, false, existential},

	{"paired", "", a + a2 + bTwo, true, firstOnly},
	{"paired", "", a + bOne + bTwo, true, regression},
	{"paired", "", a2 + b + bTwo, true, firstOnly},
	{"paired", "", `<a>02</a>` + bTwo, true, raw},
	{"paired", "", a + b, false, dropped},
	{"paired", "", "", false, dropped},
	{"notPaired", "", a, true, complemented},
	{"notPaired", "", a0 + bn, true, zeroed},
	{"notPaired", "", a + bOne, false, dropped},
	{"ifThen", ` s="v"`, a + bOne, true, regression},
	{"ifThen", ` s="v"`, a + bTwo, false, thenDropped},
	{"ifThen", ` s="w"`, a + bTwo, true, unconditional},
	{"ifElse", ` s="w"`, a + bOne, true, ahead},
	{"ifElse", ` s="w"`, a + bTwo, false, elseDropped},
	{"ifElse", "", a + bTwo, false, elseDropped},
	{"ifElse", ` s="v"`, a + bTwo, true, unconditional},
	{"ifLone", ` s="v"`, a + a2, true, eager},
	{"ifLone", ` s="w"`, a + a2, false, elseDropped},
	{"ifFirst", ` s="w"`, a + a2, true, eager},
	{"ifFirst", ` s="v"`, a + a2, false, thenDropped},
	{"ifRaises", "", a + a2, false, falling},
	{"ifRaises", "", a, true, regression},
	{"notIfRaises", "", a + a2, false, settled},
	{"notIfRaises", "", a, true, regression},
	{"notIfRaises", "", a2, true, regression},
	{"ifChain", ` s="v"`, a + bTwo, false, thenDropped},
	{"ifChain", ` s="w"`, a + bTwo, true, regression},
	{"ifChain", ` s="x"`, a + bTwo, true, regression},
	{"ifChain", ` s="v"`, a + bOne, true, regression},
	{"ifChain", ` s="w"`, a + bOne, false, elseDropped},
	{"ifCount", "", a + a2 + b, true, regression},
	{"ifCount", "", a + a2, false, ahead},
	{"ifCount", "", a, true, regression},
	{"ifCount", "", a + b, false, ahead},
	{"always", "", a, true, regression},
	{"never", "", a, false, dropped},
	{"bareNot", "", "", false, dropped},

	{"bigs", "", a + `<a>18446744073709551615</a>`, true, narrowed},
	{"bigs", "", `<a>18446744073709551614</a>`, false, dropped},
	{"longs", "", `<a>18446744073709551615</a>`, true, narrowed},
	{"longs", "", a, false, dropped},
	{"tagged", "", a + `<a x="0">2</a>`, true, firstOnly},
	{"tagged", "", `<a x="2">1</a>`, false, dropped},
	{"voidTagged", "", an + `<a x="2">1</a>`, true, regression},
	{"voidTagged", "", an + `<a x="0">2</a>`, false, dropped},

	{"skipOver", "", a2, true, regression},
	{"skipOver", "", a2 + x, true, regression},
	{"skipOver", "", a, false, dropped},
	{"laxOver", "", k + k2, true, unmatched},
	{"laxOver", "", x + k2, true, unmatched},
	{"laxOver", "", k + k, false, dropped},
	{"laxText", "", wy + wx, true, unmatched},
	{"laxText", "", wy + wy, false, dropped},
	{"laxTagged", "", `<c:g>2</c:g>`, true, regression},
	{"laxTagged", "", `<c:g>1</c:g>`, false, dropped},
	{"laxLocalOver", "", a2, true, regression},
	{"laxLocalOver", "", a, false, dropped},
	{"twiceOver", "", a + b + a2, true, firstOnly},
	{"twiceOver", "", a2 + b + a, true, regression},
	{"twiceOver", "", a + b, false, dropped},
	{"openOver", "", k + k2, true, unmatched},
	{"openOver", "", x + k, false, dropped},
	{"headedOver", "", h + h2, true, firstOnly},
	{"headedOver", "", m2, false, head},

	{"pickOver", "", a2, true, regression},
	{"pickOver", "", b, true, regression},
	{"pickOver", "", a, false, sealedDrops},
	{"runPickOver", "", a + b + a2 + b, true, firstOnly},
	{"runPickOver", "", b + b2, false, dropped},
	{"heldOver", "", a + b + a2 + b, true, firstOnly},
	{"heldOver", "", a + b, false, dropped},
	{"flatOver", "", a + a2, true, firstOnly},
	{"flatOver", "", a, false, dropped},
	{"allOver", "", a + b + a2, true, firstOnly},
	{"allOver", "", b + a, false, dropped},
	{"mixedOver", "", "p" + a + "q" + a2 + "r", true, firstOnly},
	{"mixedOver", "", "2" + a, false, dropped},
	{"chain", "", a2, true, regression},
	{"chain", "", a2 + `<c:chain>` + a + a2 + `</c:chain>`, true, depthless},
	{"chain", "", a + `<c:chain>` + a2 + `</c:chain>`, false, depthless},
	{"chain", "", a2 + `<c:chain>` + a + `</c:chain>`, false, dropped},

	{"ownOver", "", `<c:ownOver>2</c:ownOver>`, true, depthless},
	{"ownOver", "", `<c:ownOver>1</c:ownOver>`, false, dropped},

	{"selectOne", "", a + a2, true, firstOnly},
	{"selectOne", "", `<a kind="2">1</a>`, false, dropped},
	{"selectTwo", "", a + `<a kind="small">2</a>`, true, firstOnly},
	{"selectTwo", "", `<a kind="small">1</a>` + a2, true, firstOnly},
	{"selectTwo", "", a + `<a kind="small">1</a>`, false, dropped},

	{"nilAnyOver", "", a2, true, regression},
	{"nilAnyOver", nilled, "", false, unvoided},
	{"nilNoneOver", "", a2, false, dropped},
	{"nilNoneOver", nilled, "", true, regression},
	{"nilOneText", nilled, "", false, unvoided},
	{"nilOneText", "", tx, true, regression},
	{"nilNotOneText", nilled, "", true, regression},
	{"nilNotOneText", "", tx, false, dropped},
	{"nilNotPaired", nilled, "", true, regression},
	{"nilNotPaired", "", a + bOne, false, dropped},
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
	headBranches        = codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupM{})
	pickBranches        = codec.WithBranches[Pick](PickA{}, PickB{})
	heldPickBranches    = codec.WithBranches[HeldPickChoice](HeldPickChoiceA{}, HeldPickChoiceB{})
	runPickBranches     = codec.WithBranches[RunPickChoice](RunPickChoiceSequence{}, RunPickChoiceB{})
	flatBranches        = codec.WithBranches[FlatSequence](FlatSequenceA{}, FlatSequenceB{})
	tabledBranches      = codec.WithBranches[Tabled](TabledTwo{}, TabledFree{})
	pickOverBranches    = codec.WithBranches[PickOver](PickOverA{}, PickOverB{})
	runPickOverBranches = codec.WithBranches[RunPickOverChoice](RunPickOverChoiceSequence{}, RunPickOverChoiceB{})
	flatOverBranches    = codec.WithBranches[FlatOverSequence](FlatOverSequenceA{}, FlatOverSequenceB{})
	selectTwoBranches   = codec.WithBranches[SelectTwoA](SelectTwoASmallKinded{}, SelectTwoAKinded{})
	nilPickBranches     = codec.WithBranches[NilPick](NilPickA{}, NilPickB{})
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
	entryOf("anyOver", DecodeAnyOver),
	entryOf("oneOver", DecodeOneOver),
	entryOf("noneOver", DecodeNoneOver),
	entryOf("notOneOver", DecodeNotOneOver),
	entryOf("evenOne", DecodeEvenOne),
	entryOf("notEvenOne", DecodeNotEvenOne),
	entryOf("countOver", DecodeCountOver),
	entryOf("voidUnder", DecodeVoidUnder, nils[int32, struct{}]()),
	entryOf("voidNoneUnder", DecodeVoidNoneUnder, nils[int32, struct{}]()),
	entryOf("voidOneOver", DecodeVoidOneOver, nils[int32, struct{}]()),
	entryOf("fallback", DecodeFallback),
	entryOf("voidFallback", DecodeVoidFallback, nils[int32, struct{}]()),
	entryOf("textFallback", DecodeTextFallback),
	entryOf("anyText", DecodeAnyText),
	entryOf("noText", DecodeNoText),
	entryOf("oneText", DecodeOneText),
	entryOf("notOneText", DecodeNotOneText),
	entryOf("kinds", DecodeKinds),
	entryOf("attrText", DecodeAttrText),
	entryOf("notAttrText", DecodeNotAttrText),
	entryOf("attrURI", DecodeAttrURI),
	entryOf("either", DecodeEither),
	entryOf("neither", DecodeNeither),
	entryOf("notBothLast", DecodeNotBothLast),
	entryOf("notBothFirst", DecodeNotBothFirst),
	entryOf("eitherLast", DecodeEitherLast),
	entryOf("eitherFirst", DecodeEitherFirst),
	entryOf("grouped", DecodeGrouped),
	entryOf("paired", DecodePaired),
	entryOf("notPaired", DecodeNotPaired, nils[big.Int, struct{}]()),
	entryOf("ifThen", DecodeIfThen),
	entryOf("ifElse", DecodeIfElse),
	entryOf("ifLone", DecodeIfLone),
	entryOf("ifFirst", DecodeIfFirst),
	entryOf("ifRaises", DecodeIfRaises),
	entryOf("notIfRaises", DecodeNotIfRaises),
	entryOf("ifChain", DecodeIfChain),
	entryOf("ifCount", DecodeIfCount),
	entryOf("always", DecodeAlways),
	entryOf("never", DecodeNever),
	entryOf("bareNot", DecodeBareNot),
	entryOf("bigs", DecodeBigs),
	entryOf("longs", DecodeLongs),
	entryOf("tagged", DecodeTagged),
	entryOf("voidTagged", DecodeVoidTagged, nils[VoidTaggedA, VoidTaggedAAttributes]()),
	entryOf("skipOver", DecodeSkipOver),
	entryOf("laxOver", DecodeLaxOver),
	entryOf("laxText", DecodeLaxText),
	entryOf("laxTagged", DecodeLaxTagged),
	entryOf("laxLocalOver", DecodeLaxLocalOver),
	entryOf("twiceOver", DecodeTwiceOver),
	entryOf("openOver", DecodeOpenOver),
	entryOf("headedOver", DecodeHeadedOver, headBranches),
	entryOf("pickOver", DecodePickOver, pickOverBranches),
	entryOf("runPickOver", DecodeRunPickOver, runPickOverBranches),
	entryOf("heldOver", DecodeHeldOver),
	entryOf("flatOver", DecodeFlatOver, flatOverBranches),
	entryOf("allOver", DecodeAllOver),
	entryOf("mixedOver", DecodeMixedOver),
	entryOf("chain", DecodeChain),
	entryOf("ownOver", DecodeOwnOver),
	entryOf("selectOne", DecodeSelectOne),
	entryOf("selectTwo", DecodeSelectTwo, selectTwoBranches),
	entryOf("nilAnyOver", DecodeNilAnyOver, nils[NilAnyOver, struct{}]()),
	entryOf("nilNoneOver", DecodeNilNoneOver, nils[NilNoneOver, struct{}]()),
	entryOf("nilOneText", DecodeNilOneText, nils[NilOneText, struct{}]()),
	entryOf("nilNotOneText", DecodeNilNotOneText, nils[NilNotOneText, struct{}]()),
	entryOf("nilNotPaired", DecodeNilNotPaired, nils[NilNotPaired, struct{}](), nils[big.Int, struct{}]()),
	entryOf("nest", DecodeNest,
		nils[int32, struct{}](), headBranches, pickBranches, heldPickBranches,
		runPickBranches, flatBranches, nils[NilNone, struct{}](), nils[NilA, struct{}](),
		nils[NilEqual, NilEqualAttributes](), nils[NilPick, struct{}](), nilPickBranches, nils[NilHeldPick, NilHeldPickAttributes](),
		nils[NilSole, struct{}](), nils[NilBare, struct{}](), nils[NilSimple, struct{}](),
		nils[NilSimpleNever, struct{}](), tabledBranches),
	entryOf("nestValues", DecodeNestValues,
		nils[int32, struct{}](), headBranches,
		nils[VoidTaggedA, VoidTaggedAAttributes](),
		pickOverBranches,
		runPickOverBranches,
		flatOverBranches,
		selectTwoBranches,
		nils[NilAnyOver, struct{}](),
		nils[NilNoneOver, struct{}](),
		nils[NilOneText, struct{}](),
		nils[NilNotOneText, struct{}](),
		nils[NilNotPaired, struct{}](),
		nils[big.Int, struct{}](),
	),
}

// nestOf is the local name of the element whose child of the local name local the
// tests decode it as: nestValues of anyOver and each entry behind it, and nest of
// any other.
func nestOf(local string) string {
	at := func(local string) int {
		return slices.IndexFunc(entries, func(e entry) bool { return e.local == local })
	}
	if at(local) >= at("anyOver") {
		return "nestValues"
	}
	return "nest"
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
// its nestOf, to codec.Decode.
func TestRows(t *testing.T) {
	schema := parseSchema(t)
	for _, r := range rows {
		t.Run(r.local+": "+r.guard, func(t *testing.T) {
			checkRow(t, schema, entryNamed(t, r.local), element(r.local, bindings+r.open, r.content), r.valid)
			checkRow(t, schema, entryNamed(t, nestOf(r.local)), element(nestOf(r.local), bindings, element(r.local, r.open, r.content)), r.valid)
		})
	}
}

// TestRowsMatched holds each row's element of a type a wildcard's match may
// have, one not nillable and of no {type table}, its own or a child's, as the
// child of matched's strict wildcard, held raw, to codec.Decode: a decode
// function run on a match tests its type's {assertions} too.
func TestRowsMatched(t *testing.T) {
	schema := parseSchema(t)
	n := 0
	for _, r := range rows {
		if r.local == "tabled" || strings.HasPrefix(r.local, "select") || len(r.local) > 3 && r.local[:3] == "nil" && r.local != "nilPresent" && r.local != "nilOne" {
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

// TestUnread pins the documents holding a child whose value a {test} reads and
// that a wildcard takes, but by no match of a simple type: no entry decides one,
// in either order of the two children, and codec.Decode decodes one exactly where
// decodes says. A skip wildcard's child, and a lax one's that no top-level
// declaration governs, is not assessed, so codec.Decode leaves cvc-complex-type
// clause 6 undecided; and g, of simple content, is a match whose function gives
// no value.
func TestUnread(t *testing.T) {
	const g, g2 = `<c:g>1</c:g>`, `<c:g>2</c:g>`
	schema := parseSchema(t)
	for _, r := range []struct {
		local, content string
		decodes        bool
	}{
		{"skipOver", a + a2, false},
		{"skipOver", a2 + a, false},
		{"laxLocalOver", a + a2, false},
		{"laxLocalOver", a2 + a, false},
		{"laxTagged", g + g2, true},
		{"laxTagged", g2 + g, true},
	} {
		for _, place := range []struct{ local, doc string }{
			{r.local, element(r.local, bindings, r.content)},
			{nestOf(r.local), element(nestOf(r.local), bindings, element(r.local, "", r.content))},
		} {
			decided, codecs := entryNamed(t, place.local).check(t, schema, []byte(place.doc))
			if decided || (codecs == "") != r.decodes || codecs == "cvc-assertion" {
				t.Errorf("%q: %s's entry decides it: %t; codec.Decode's outcome is %q", place.doc, place.local, decided, codecs)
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

// wordsOf returns the words TestWords reads as the content of the element local:
// of nest's children, at most three of a, b, an and k; and of nestValues', whose
// {test}s read values, at most two of the children whose value local's does, of
// two values each, and of others, two values of each of two names where its {test}
// compares the two or is an `if` or a constant.
func wordsOf(local string) []string {
	if nestOf(local) == "nest" {
		return words([]string{a, b, an, k}, 3)
	}
	switch local {
	case "laxOver", "openOver":
		return words([]string{k, k2, b}, 2)
	case "headedOver":
		return words([]string{h, h2, m2}, 2)
	case "anyText", "noText", "oneText", "notOneText", "kinds", "textFallback", "nilOneText", "nilNotOneText":
		return words([]string{tx, ty, te}, 2)
	case "paired", "notPaired", "nilNotPaired", "ifThen", "ifElse", "ifLone", "ifFirst", "ifRaises", "notIfRaises", "ifChain", "ifCount", "always", "never":
		return words([]string{a, a2, bOne, bTwo, bn}, 2)
	}
	return words([]string{a, a2, b, an}, 2)
}

// TestWords holds each entry but nest's, nestValues' and matched's, as the
// document element and as the child of its nestOf, to codec.Decode over every word
// wordsOf gives it, under no attribute, x of 1 and xsi:nil, or the kind tabled's
// table tests, or the values of s an `if` tests: DecodeN decides exactly the
// documents codec.Decode decodes, to its values, but that those whose wildcard is
// lax leave undecided a child of no match they do not hold raw: one TestLaxLocal's
// comment describes, and one carrying xsi:nil.
func TestWords(t *testing.T) {
	schema := parseSchema(t)
	decodes, charged := 0, 0
	for _, e := range entries {
		nest := entryNamed(t, nestOf(e.local))
		opens := []string{"", ` x="1"`, nilled}
		switch e.local {
		case "nest", "nestValues", "matched":
			continue
		case "tabled":
			opens = []string{"", ` kind="two"`}
		case "ifThen", "ifElse", "ifLone", "ifFirst", "ifChain":
			opens = []string{"", ` s="v"`, ` s="w"`}
		}
		for _, open := range opens {
			for _, word := range wordsOf(e.local) {
				for _, place := range []struct {
					entry
					doc string
				}{
					{e, element(e.local, bindings+open, word)},
					{nest, element(nest.local, bindings, element(e.local, open, word))},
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
