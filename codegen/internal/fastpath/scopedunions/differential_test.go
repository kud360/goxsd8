package scopedunions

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
)

// parseSchema parses this package's scopedunions.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("scopedunions.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// row is one document TestDecode compares an entry and codec.Decode on, and
// codec.Decode's outcome on it, as codecOutcome names it.
type row struct {
	doc, codec string
}

// Namespace declarations a row's start tags carry: tns binds t to the target
// namespace, declaring no default namespace, p binds p, and nils binds xsi and
// nils the element.
const (
	tns  = ` xmlns:t="urn:scopedunions"`
	p    = ` xmlns:p="urn:p"`
	nils = ` xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:nil="true"`
)

// GAP(xml): the Reader applies no attribute default (package
// github.com/kud360/goxsd8/parser/xmltree's doc), so the prefix p that
// dtdQ's and dtdQs' alone binds is unbound to an entry and to codec.Decode
// both: dtdQ's document, its p:a charged, is undecided, and dtdQs' gives p:a as a
// string, where a validating read gives each the expanded name {urn:p}a (#2073).
const (
	dtdQ  = `<!DOCTYPE t:q [<!ATTLIST t:q xmlns:p CDATA "urn:p">]>`
	dtdQs = `<!DOCTYPE t:qs [<!ATTLIST t:qs xmlns:p CDATA "urn:p">]>`
)

// The rows of the roots of a union, or of a list of one. An unbound prefix is
// rejected by every scoped member, so a later member, and none in q, decides it.
var (
	qRows = []row{
		{`<t:q` + tns + `>1</t:q>`, ""},
		{`<t:q` + tns + `> 01 </t:q>`, ""},
		{`<t:q` + tns + `>a</t:q>`, ""},
		{`<q xmlns="urn:scopedunions">a</q>`, ""},
		{`<t:q` + tns + p + `>p:a</t:q>`, ""},
		{`<t:q` + tns + `>p:a</t:q>`, "cvc-type"},
		{`<t:q` + tns + `>1x</t:q>`, "cvc-type"},
		{`<t:q` + tns + `></t:q>`, "cvc-type"},
		{dtdQ + `<t:q` + tns + `>p:a</t:q>`, "cvc-type"},
	}
	qsRows = []row{
		{`<t:qs` + tns + p + `>p:a</t:qs>`, ""},
		{`<t:qs` + tns + `>p:a</t:qs>`, ""},
		{`<t:qs` + tns + `>a b</t:qs>`, ""},
		{`<t:qs` + tns + `></t:qs>`, ""},
		{dtdQs + `<t:qs` + tns + `>p:a</t:qs>`, ""},
	}
	qdRows = []row{
		{`<t:qd` + tns + `/>`, ""},
		{`<t:qd` + tns + p + `><!--c--></t:qd>`, ""},
		{`<t:qd` + tns + `>a</t:qd>`, ""},
		{`<t:qd` + tns + `> </t:qd>`, "cvc-type"},
		{`<t:qd` + tns + `>p:a</t:qd>`, "cvc-type"},
	}
	qfRows = []row{
		{`<t:qf` + tns + `/>`, ""},
		{`<t:qf` + tns + `>01</t:qf>`, ""},
		{`<t:qf` + tns + `>2</t:qf>`, "cvc-elt"},
		{`<t:qf` + tns + `>a</t:qf>`, "cvc-elt"},
		{`<t:qf` + tns + p + `>p:a</t:qf>`, "cvc-elt"},
		{`<t:qf` + tns + `>p:a</t:qf>`, "cvc-type"},
	}
	sfRows = []row{
		{`<t:sf` + tns + `/>`, ""},
		{`<t:sf` + tns + `>xs:a</t:sf>`, ""},
		{`<t:sf` + tns + ` xmlns:xs="urn:other">xs:a</t:sf>`, ""},
		{`<t:sf` + tns + ` xmlns:z="http://www.w3.org/2001/XMLSchema">z:a</t:sf>`, "cvc-elt"},
	}
	bfRows = []row{
		{`<t:bf` + tns + `/>`, ""},
		{`<t:bf` + tns + `>1</t:bf>`, ""},
		{`<t:bf` + tns + `>true</t:bf>`, ""},
		{`<t:bf` + tns + `>false</t:bf>`, "cvc-elt"},
		{`<t:bf` + tns + `>a</t:bf>`, "cvc-elt"},
		{`<t:bf` + tns + `>01</t:bf>`, "cvc-elt"},
		{`<t:bf` + tns + `>p:a</t:bf>`, "cvc-type"},
	}
	// qp's pattern is tested on the lexical whichever member accepts it, the
	// scoped one's rejection of p:a alone moving on.
	qpRows = []row{
		{`<t:qp` + tns + `>a</t:qp>`, ""},
		{`<t:qp` + tns + p + `>p:a</t:qp>`, ""},
		{`<t:qp` + tns + `>p:a</t:qp>`, ""},
		{`<t:qp` + tns + p + `>p:b</t:qp>`, "cvc-type"},
		{`<t:qp` + tns + `>p:b</t:qp>`, "cvc-type"},
	}
	qnRows = []row{
		{`<t:qn` + tns + nils + `/>`, ""},
		{`<t:qn` + tns + `/>`, ""},
		{`<t:qn` + tns + p + `>p:a</t:qn>`, ""},
		{`<t:qn` + tns + `>p:a</t:qn>`, "cvc-type"},
	}
	noRows = []row{
		{`<t:no` + tns + ` xmlns:z="http://www.w3.org/2001/XMLSchema">z:a</t:no>`, ""},
		{`<no xmlns="urn:scopedunions">gif</no>`, ""},
		{`<t:no` + tns + `>t:gif</t:no>`, ""},
		{`<t:no` + tns + `>gif</t:no>`, "cvc-type"},
		{`<t:no` + tns + `>xs:a</t:no>`, "cvc-type"},
	}
	lRows = []row{
		{`<t:l` + tns + `>1 a</t:l>`, ""},
		{`<t:l` + tns + p + `>p:a 1 a</t:l>`, ""},
		{`<t:l` + tns + `/>`, ""},
		{`<t:l` + tns + `>1 p:a</t:l>`, "cvc-type"},
	}
	headRows = []row{
		{`<t:head` + tns + p + `>p:a</t:head>`, ""},
		{`<t:head` + tns + `>p:a</t:head>`, "cvc-type"},
	}
	memRows = []row{
		{`<t:mem` + tns + p + `>p:a</t:mem>`, ""},
		{`<t:mem` + tns + `>p:a</t:mem>`, "cvc-type"},
	}
)

// The rows of the particles. A prefix bound on one child is unbound on the
// child after it: an entry that keeps an earlier child's bindings decides the
// last document of rep's rows but one, and the last one of held's, pick's,
// both's, slot's and group's.
var (
	repRows = []row{
		{`<t:rep` + tns + `><t:c>1</t:c><t:c>a</t:c></t:rep>`, ""},
		{`<t:rep` + tns + p + `><t:c>p:a</t:c><t:c xmlns:p="urn:other">p:a</t:c></t:rep>`, ""},
		{`<t:rep` + tns + `><t:c` + p + `>p:a</t:c><t:c>1</t:c></t:rep>`, ""},
		{`<t:rep` + tns + `><t:c>p:a</t:c></t:rep>`, "cvc-type"},
		{`<t:rep` + tns + `><t:c` + p + `>p:a</t:c><t:c>p:a</t:c></t:rep>`, "cvc-type"},
		{`<t:rep` + tns + `><t:c>p:a</t:c><t:c` + p + `>p:a</t:c></t:rep>`, "cvc-type"},
	}
	heldRows = []row{
		{`<t:held` + tns + `/>`, ""},
		{`<t:held` + tns + `><t:n` + nils + `/><t:f/><t:d/><t:l/></t:held>`, ""},
		{`<t:held` + tns + `><t:n` + p + `>p:a</t:n><t:f>01</t:f><t:d>a</t:d><t:l` + p + `>1 p:a</t:l></t:held>`, ""},
		{`<t:held` + tns + `><t:n>p:a</t:n></t:held>`, "cvc-type"},
		{`<t:held` + tns + `><t:f>a</t:f></t:held>`, "cvc-elt"},
		{`<t:held` + tns + `><t:f` + p + `>p:a</t:f></t:held>`, "cvc-elt"},
		{`<t:held` + tns + `><t:f>p:a</t:f></t:held>`, "cvc-type"},
		{`<t:held` + tns + `><t:d` + p + `>p:a</t:d><t:l>1 p:a</t:l></t:held>`, "cvc-type"},
	}
	pickRows = []row{
		{`<t:pick` + tns + `><t:c` + p + `>p:a</t:c><t:e>1</t:e></t:pick>`, ""},
		{`<t:pick` + tns + `><t:e>a</t:e><t:c` + p + `>p:a</t:c></t:pick>`, ""},
		{`<t:pick` + tns + `><t:c` + p + `>p:a</t:c><t:e>p:a</t:e></t:pick>`, "cvc-type"},
	}
	bothRows = []row{
		{`<t:both` + tns + `>x<t:e` + p + `>p:a</t:e>y<t:c>a</t:c>z</t:both>`, ""},
		{`<t:both` + tns + `><t:e` + p + `>p:a</t:e><t:c>p:a</t:c></t:both>`, "cvc-type"},
	}
	slotRows = []row{
		{`<t:slot` + tns + `><t:b` + p + `>p:a</t:b><t:e>a</t:e></t:slot>`, ""},
		{`<t:slot` + tns + `><t:b>1</t:b><t:c` + p + `>p:a</t:c></t:slot>`, ""},
		{`<t:slot` + tns + `><t:b` + p + `>p:a</t:b><t:c>p:a</t:c></t:slot>`, "cvc-type"},
	}
	nestRows = []row{
		{`<t:nest` + tns + `><t:i a="1"><t:c>a</t:c></t:i></t:nest>`, ""},
		{`<t:nest` + tns + `><t:i` + p + ` a="p:a"><t:c>p:a</t:c></t:i><t:c>1</t:c></t:nest>`, ""},
		{`<t:nest` + tns + `><t:i a="p:a"><t:c` + p + `>1</t:c></t:i></t:nest>`, "cvc-attribute"},
		{`<t:nest` + tns + `><t:i` + p + `><t:c>p:a</t:c></t:i><t:c>p:a</t:c></t:nest>`, "cvc-type"},
	}
	groupRows = []row{
		{`<t:group` + tns + `><t:head` + p + `>p:a</t:head><t:mem>a</t:mem></t:group>`, ""},
		{`<t:group` + tns + `><t:head` + p + `>p:a</t:head><t:mem>p:a</t:mem></t:group>`, "cvc-type"},
	}
)

// The rows of cross, whose i, where it is, binds a. Each of crossRefs holds or is
// supplied a list naming an a nothing binds, and is decided where the items of a
// list of a union are read as of no role.
var (
	crossRows = []row{
		{`<t:cross` + tns + p + ` k="p:z a"><t:i>a</t:i><t:l>p:z a b</t:l><t:m>a p:b</t:m><t:f/><t:e>01 a</t:e><t:h g="a 01"/></t:cross>`, ""},
		{`<t:cross` + tns + `><t:i>a</t:i><t:f>01 a</t:f><t:h/></t:cross>`, ""},
		// Undecided where l's items, each an xs:QName's, are read as xs:IDREFs.
		{`<t:cross` + tns + `><t:l>a b</t:l><t:e>2</t:e></t:cross>`, ""},
		{`<t:cross` + tns + `><t:m` + p + `>p:a</t:m></t:cross>`, ""},
		{`<t:cross` + tns + `><t:l>p:a</t:l></t:cross>`, "cvc-type"},
		{`<t:cross` + tns + `><t:l` + p + `>p:a</t:l><t:l>p:a</t:l></t:cross>`, "cvc-type"},
		{`<t:cross` + tns + `><t:l` + p + `>p:a</t:l><t:m>p:a</t:m></t:cross>`, "cvc-type"},
		{`<t:cross` + tns + ` k="p:a"><t:l` + p + `>p:a</t:l></t:cross>`, "cvc-attribute"},
		{`<t:cross` + tns + `><t:i>a</t:i><t:f>a 1</t:f></t:cross>`, "cvc-elt"},
		{`<t:cross` + tns + `><t:i>a</t:i><t:e>a 1</t:e></t:cross>`, "cvc-type"},
		{`<t:cross` + tns + `><t:i>a</t:i><t:h g="1 a"/></t:cross>`, "cvc-au"},
	}
	crossRefs = []row{
		{`<t:cross` + tns + `><t:m>a</t:m></t:cross>`, "cvc-id"},
		{`<t:cross` + tns + `><t:f/></t:cross>`, "cvc-id"},
		{`<t:cross` + tns + `><t:e>1 a</t:e></t:cross>`, "cvc-id"},
		{`<t:cross` + tns + ` k="a"/>`, "cvc-id"},
		{`<t:cross` + tns + `><t:h/></t:cross>`, "cvc-id"},
	}
)

// The rows of the attributes, simple content, {type table} and wildcards.
var (
	atRows = []row{
		{`<t:at` + tns + ` a="a"/>`, ""},
		{`<t:at` + tns + p + ` a="p:a" o="p:a" k="1 p:a" d="p:a" f="01"/>`, ""},
		{`<t:at` + tns + ` a="1" o="p:a"/>`, ""},
		{`<t:at` + tns + ` a="p:a"/>`, "cvc-attribute"},
		{`<t:at` + tns + ` a="1" k="1 p:a"/>`, "cvc-attribute"},
		{`<t:at` + tns + ` a="1" d="p:a"/>`, "cvc-attribute"},
		{`<t:at` + tns + ` a="1" f="a"/>`, "cvc-au"},
		{`<t:at` + tns + p + ` a="1" f="p:a"/>`, "cvc-au"},
	}
	scRows = []row{
		{`<t:sc` + tns + ` a="x">a</t:sc>`, ""},
		{`<t:sc` + tns + p + `>p:a</t:sc>`, ""},
		{`<t:sc` + tns + `>p:a</t:sc>`, "cvc-complex-type"},
	}
	sdRows = []row{
		{`<t:sd` + tns + `/>`, ""},
		{`<t:sd` + tns + `>a</t:sd>`, ""},
		{`<t:sd` + tns + `>p:a</t:sd>`, "cvc-complex-type"},
	}
	scsRows = []row{
		{`<t:scs` + tns + `><t:c` + p + `>p:a</t:c><t:c>1</t:c></t:scs>`, ""},
		{`<t:scs` + tns + `><t:c` + p + `>p:a</t:c><t:c>p:a</t:c></t:scs>`, "cvc-complex-type"},
	}
	tabRows = []row{
		{`<t:tab` + tns + `>1</t:tab>`, ""},
		{`<t:tab` + tns + p + ` a="t">p:a</t:tab>`, ""},
		{`<t:tab` + tns + ` a="t">p:a</t:tab>`, "cvc-complex-type"},
		{`<t:tab` + tns + ` a="t">1</t:tab>`, "cvc-complex-type"},
	}
	wildRows = []row{
		{`<t:wild` + tns + `><t:c>1</t:c><t:rep` + p + `><t:c>p:a</t:c></t:rep></t:wild>`, ""},
		{`<t:wild` + tns + ` b="p:a"><t:c` + p + `>p:a</t:c><t:nest><t:i a="a"><t:c>1</t:c></t:i></t:nest></t:wild>`, ""},
		{`<t:wild` + tns + `><t:c` + p + `>p:a</t:c><t:rep><t:c>p:a</t:c></t:rep></t:wild>`, "cvc-type"},
		{`<t:wild` + tns + `><t:c>1</t:c><t:l>1 p:a</t:l></t:wild>`, "cvc-type"},
		{`<t:wild` + tns + ` t:wl="1 p:a"><t:c>1</t:c><t:rep><t:c>1</t:c></t:rep></t:wild>`, "cvc-attribute"},
	}
	rawRows = []row{
		{`<t:raw` + tns + `><x><t:rep` + p + `><t:c>p:a</t:c></t:rep></x></t:raw>`, ""},
		{`<t:raw` + tns + `><t:pick><t:c` + p + `>p:a</t:c><t:e>p:a</t:e></t:pick></t:raw>`, "cvc-type"},
	}
	// wildHeld and rawHeld are the documents holding a child or an attribute a
	// declaration of a list of u governs, which codec.Decode holds raw and an entry leaves
	// undecided, since it hands no match the bindings its value is read under.
	wildHeld = []row{
		{`<t:wild` + tns + `><t:c>1</t:c><t:l>1 a</t:l></t:wild>`, ""},
		{`<t:wild` + tns + ` t:wl="1 a"><t:c>1</t:c><t:rep><t:c>1</t:c></t:rep></t:wild>`, ""},
	}
	rawHeld = []row{
		{`<t:raw` + tns + `><t:l>1 a</t:l></t:raw>`, ""},
	}
)

// codecOutcome names err, codec.Decode's error: "" for none, the Rule of its
// first violation for a charged instance, and the text of any other error.
func codecOutcome(err error) string {
	if violations := codec.ViolationsOf(err); len(violations) > 0 {
		return string(violations[0].Rule)
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// options are the codec.WithBranches of each sealed interface the entries
// reach, one value of each arm in the order xsd_gen.go declares them.
var options = []codec.Option{
	codec.WithBranches[U](UInt(0), UQName{}),
	codec.WithBranches[S](SQName{}, SString("")),
	codec.WithBranches[SfUnion](SfUnionString(""), SfUnionQName{}),
	codec.WithBranches[BfUnion](BfUnionBoolean(false), BfUnionQName{}, BfUnionInt(0)),
	codec.WithBranches[QpUnion](QpUnionQName{}, QpUnionString("")),
	codec.WithBranches[NoUnion](NoUnionQName{}, NoUnionNOTATION{}),
	codec.WithBranches[LUnion](LUnionQName{}, LUnionIDREF("")),
	codec.WithBranches[RqUnion](RqUnionIDREF(""), RqUnionQName{}),
	codec.WithBranches[NrUnion](NrUnionInt(0), NrUnionIDREF("")),
	codec.WithBranches[TValueUnion](TValueUnionInt(0), TValueUnionQName{}),
	codec.WithBranches[PickChoice](PickChoiceC{}, PickChoiceE{}),
	codec.WithBranches[SlotChoice](SlotChoiceC{}, SlotChoiceE{}),
	codec.WithBranches[HeadSubstitutionGroup](HeadSubstitutionGroupHead{}, HeadSubstitutionGroupMem{}),
	codec.WithBranches[Tab](TabT{}, TabS{}),
	codec.WithBranches[Nillable[Qn, struct{}]](Nilled[Qn, struct{}]{}, Content[Qn, struct{}]{}),
	codec.WithBranches[Nillable[U, struct{}]](Nilled[U, struct{}]{}, Content[U, struct{}]{}),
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

// simple are the entries of scopedunions.xsd's roots of a union or of a list of
// one, in its order, and complexes those of the rest.
var (
	simple = []entry{
		entryOf("q", DecodeQ, qRows),
		entryOf("qs", DecodeQs, qsRows),
		entryOf("qd", DecodeQd, qdRows),
		entryOf("qf", DecodeQf, qfRows),
		entryOf("sf", DecodeSf, sfRows),
		entryOf("bf", DecodeBf, bfRows),
		entryOf("qp", DecodeQp, qpRows),
		entryOf("qn", DecodeQn, qnRows),
		entryOf("no", DecodeNo, noRows),
		entryOf("l", DecodeL, lRows),
		entryOf("head", DecodeHead, headRows),
		entryOf("mem", DecodeMem, memRows),
	}
	complexes = []entry{
		entryOf("rep", DecodeRep, repRows),
		entryOf("held", DecodeHeld, heldRows),
		entryOf("pick", DecodePick, pickRows),
		entryOf("both", DecodeBoth, bothRows),
		entryOf("slot", DecodeSlot, slotRows),
		entryOf("nest", DecodeNest, nestRows),
		entryOf("group", DecodeGroup, groupRows),
		entryOf("cross", DecodeCross, slices.Concat(crossRows, crossRefs)),
		entryOf("at", DecodeAt, atRows),
		entryOf("sc", DecodeSc, scRows),
		entryOf("sd", DecodeSd, sdRows),
		entryOf("scs", DecodeScs, scsRows),
		entryOf("tab", DecodeTab, tabRows),
		entryOf("wild", DecodeWild, wildRows, wildHeld...),
		entryOf("raw", DecodeRaw, rawRows, rawHeld...),
	}
	entries = slices.Concat(simple, complexes)
)

// TestDecode holds each entry to codec.Decode on strict's backend over its own
// rows: each row's codec outcome is codec.Decode's, each valid document but a
// held one is decided to codec.Decode's value, and each other one is undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		for i, row := range slices.Concat(e.rows, e.held) {
			decided, outcome := e.check(t, schema, []byte(row.doc))
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", row.doc, outcome, row.codec)
			}
			if want := row.codec == "" && i < len(e.rows); decided != want {
				t.Errorf("%q: %s's entry decides it: %t, want %t", row.doc, e.local, decided, want)
			}
		}
	}
}

// TestDecodeUnderBindings holds each of simple's entries to codec.Decode over
// every lexical below under every set of bindings below: each document
// codec.Decode decodes is decided, to its value, and each it charges is not.
func TestDecodeUnderBindings(t *testing.T) {
	schema := parseSchema(t)
	lexicals := []string{``, `1`, `01`, `true`, `2147483648`, `a`, `gif`, ` a `, `a b`, `p:a`, `p:gif`, `t:gif`, `xs:a`, `nob:a`, `xml:a`, `:a`, `p:`, `p:a:b`}
	bindings := []string{``, ` xmlns="urn:d"`, ` xmlns="urn:scopedunions"`, p, ` xmlns:p="urn:scopedunions"`, ` xmlns:p="http://www.w3.org/2001/XMLSchema"`, ` xmlns:xs="http://www.w3.org/2001/XMLSchema"`, ` xmlns:xs="urn:other" xmlns:nob="urn:n"`}
	for _, e := range simple {
		for _, bound := range bindings {
			for _, lexical := range lexicals {
				doc := []byte(`<t:` + e.local + tns + bound + `>` + lexical + `</t:` + e.local + `>`)
				if decided, outcome := e.check(t, schema, doc); decided != (outcome == "") {
					t.Errorf("%q: %s's entry decides it: %t; codec.Decode's outcome is %q", doc, e.local, decided, outcome)
				}
			}
		}
	}
}

// TestDecodeMembers pins the basic member of the value DecodeQs gives p:a, which
// TestDecode holds to codec.Decode's: the scoped one where p is bound, and the
// string behind it where it is not, or where a DOCTYPE's attribute default alone
// binds it.
func TestDecodeMembers(t *testing.T) {
	for _, tc := range []struct {
		doc  string
		want Qs
	}{
		{`<t:qs` + tns + p + `>p:a</t:qs>`, SQName{Space: "urn:p", Local: "a"}},
		{`<t:qs` + tns + `>p:a</t:qs>`, SString("p:a")},
		{dtdQs + `<t:qs` + tns + `>p:a</t:qs>`, SString("p:a")},
	} {
		if got, err := DecodeQs([]byte(tc.doc)); err != nil || got != tc.want {
			t.Errorf("%q: DecodeQs = %#v, %v, want %#v", tc.doc, got, err, tc.want)
		}
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows; an entry leaves a document of another root undecided, which check
// accepts.
func FuzzDecode(f *testing.F) {
	for _, e := range entries {
		for _, row := range slices.Concat(e.rows, e.held) {
			f.Add([]byte(row.doc))
		}
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, e := range entries {
			e.check(t, schema, doc)
		}
	})
}
