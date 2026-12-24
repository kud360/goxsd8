package simplecontents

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

// parseSchema parses this package's simplecontents.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("simplecontents.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// documentRow is one document TestDecode compares an entry and codec.Decode
// on, by the attributes its document element carries and the content it
// holds, and codec.Decode's outcome on it, as codecOutcome names it: "" for a
// valid one, and otherwise the rule of codec's first violation. Each guard
// row's comment names the mutation it fails under, of a Decode function of the
// committed xsd_fast_gen.go, or of a function of codegen's fast.go, the golden
// then regenerated.
type documentRow struct {
	attributes, content, codec string
}

// document is the document whose element, local in urn:simplecontents, carries
// row's attributes and holds its content, the prefix o bound to urn:o and s to
// urn:simplecontents, under a DTD declaring the unparsed entity pic.
func document(local string, row documentRow) []byte {
	return []byte(`<!DOCTYPE ` + local + ` [<!NOTATION n SYSTEM "n"><!ENTITY pic SYSTEM "pic" NDATA n>]><` + local + ` xmlns="urn:simplecontents" xmlns:o="urn:o" xmlns:s="urn:simplecontents"` + row.attributes + `>` + row.content + `</` + local + `>`)
}

// sizeRows are size's documents, xs:int with a required cur and an optional
// unit of xs:int.
var sizeRows = []documentRow{
	{` cur="e"`, `7`, ""},
	{` cur="e" unit="2"`, ` 7 `, ""},
	// The ·initial value· (key-iv) joins the character data across a comment
	// and a processing instruction: this row fails under a decoder that maps
	// each run alone, simpleContentEntry's append made an assignment of the
	// run.
	{` cur="e"`, `1<!-- c -->2<?p?>3`, ""},
	{` cur="e"`, `x`, "cvc-complex-type"},
	{` cur="e"`, ``, "cvc-complex-type"},
	{` cur="e"`, `99999999999`, "cvc-complex-type"},
	{` cur="e" unit="x"`, `7`, "cvc-attribute"},
	{` unit="2"`, `7`, "cvc-complex-type"},
	{` cur="e" z="1"`, `7`, "cvc-complex-type"},
	{` cur="e"`, `7<x/>`, "cvc-complex-type"},
}

// cappedRows are capped's documents, sizeT restricted to 10 or less.
var cappedRows = []documentRow{
	{` cur="e" unit="99"`, `10`, ""},
	{` cur="e"`, `11`, "cvc-complex-type"},
}

// bothRows are both's documents, whose required attribute value sits beside
// the value field: the first fails under DecodeBoth storing both in v.Value.
var bothRows = []documentRow{
	{` value="7"`, ` 5 `, ""},
	{``, `5`, "cvc-complex-type"},
	{` value="7"`, `x`, "cvc-complex-type"},
}

// strRows are str's documents. The second fails under a decoder that drops
// character data of white space alone, as element-only content's is dropped;
// the last under one that skips children, simpleContentEntry's default case on
// a start tag made empty.
var strRows = []documentRow{
	{``, `a  b`, ""},
	{``, "  &#9;\n", ""},
	{``, ``, ""},
	{``, `<![CDATA[ <]]>`, ""},
	{``, `a<b/>`, "cvc-complex-type"},
}

// tokRows are tok's documents, whose value is collapsed.
var tokRows = []documentRow{
	{``, "  a \t b ", ""},
	{``, `  `, ""},
}

// anyRows are any's documents: xs:anySimpleType keeps every character.
var anyRows = []documentRow{
	{``, "  a \t b ", ""},
	{``, ``, ""},
	{``, `<b/>`, "cvc-complex-type"},
}

// nameRows are name's documents, each prefix read under the document element's
// own bindings: DecodeName panics on the first under simpleContentEntry leaving
// root nil.
var nameRows = []documentRow{
	{``, ` o:x `, ""},
	{``, `x`, ""},
	{` xmlns:own="urn:own"`, `own:x`, ""},
	{``, `own:x`, "cvc-complex-type"},
}

// exactRows are exact's documents, xs:precisionDecimal keeping its scale.
var exactRows = []documentRow{
	{``, ` 1.50 `, ""},
	{``, `-INF`, ""},
	{``, `x`, "cvc-complex-type"},
}

// entRows are ent's documents: the second, naming no unparsed entity
// (cvc-simple-type clause 3), fails under simpleContent.store's identityTest
// deleted.
var entRows = []documentRow{
	{``, `pic`, ""},
	{``, `nope`, "cvc-complex-type"},
}

// idsRows are ids' documents, an xs:ID id and an xs:IDREF to, each optional,
// beside an xs:int value: the unequal and the unmatched to (cvc-id clause 1)
// fail under fastFunc.finish rendering no test of the idTable.
var idsRows = []documentRow{
	{` id="a" to="a"`, `1`, ""},
	{` id="a"`, `1`, ""},
	{` id="a" to="b"`, `1`, "cvc-id"},
	{` to="b"`, `1`, "cvc-id"},
}

// openRows are open's documents, whose skip wildcard admits names in urn:o
// alone.
var openRows = []documentRow{
	{` o:a="1" k="2" o:b=" x "`, `5`, ""},
	{``, `5`, ""},
	{` z="1"`, `5`, "cvc-complex-type"},
	{` o:a="1"`, `x`, "cvc-complex-type"},
}

// refsRows are refs' documents, idsRows' two attributes beside a lax wildcard
// whose declared matches are wid of xs:ID, wref of xs:IDREF, went of xs:ENTITY
// and wfix of a fixed 5.
var refsRows = []documentRow{
	// These four fail under fastFunction passing simpleContentOf nestedElement,
	// which refuses wid and wref.
	{` s:wid="a"`, `1`, ""},
	{` s:wid=" a " s:wref="a"`, `1`, ""},
	{` id="a" s:wref=" a"`, `1`, ""},
	{` to="a" s:wid="a"`, `1`, ""},
	// Fails under wildcardCases recording no xs:IDREF match.
	{` id="a" s:wref="b"`, `1`, "cvc-id"},
	// Fails under useStore recording no xs:IDREF.
	{` to="b" s:wid="a"`, `1`, "cvc-id"},
	{` s:went="pic" s:wfix=" 05" z="1"`, `1`, ""},
	{` s:went="nope"`, `1`, "cvc-attribute"},
	{` s:wfix="6"`, `1`, "cvc-attribute"},
	{` s:wid="a"`, `x`, "cvc-complex-type"},
}

// nestRows are nest's documents, one or more m of simple content under a
// strict wildcard of refsRows' matches.
var nestRows = []documentRow{
	{``, `<m s:went="pic" s:wfix=" 05">1</m><m>2</m>`, ""},
	{``, `<m s:went="nope">1</m>`, "cvc-attribute"},
	{``, `<m s:wfix="6">1</m>`, "cvc-attribute"},
	// Two elements bound by one ID (cvc-id clause 2), and an IDREF of none.
	{``, `<m s:wid="a">1</m><m s:wid="a">2</m>`, "cvc-id"},
	{``, `<m s:wref="a">1</m>`, "cvc-id"},
}

// nestHeld are nest's documents codec.Decode decodes and DecodeNest leaves
// undecided: a nested type's match of role xs:ID or xs:IDREF, whose name
// attributeMatchOf refuses at nestedElement.
var nestHeld = []documentRow{
	{``, `<m s:wid="a">1</m>`, ""},
	{``, `<m s:wid="a">1</m><m s:wref="a">2</m>`, ""},
}

// a7 is outer's and deep's required first child.
const a7 = `<a cur="e">7</a>`

// outerRows are outer's documents, sequence(a, b?, c*, d*, q?, t?, p?, e?, w?)
// of children of simple content.
var outerRows = []documentRow{
	{``, a7, ""},
	{``, `<a cur="e" unit="3"> 7 </a><b value="7">5</b><c>1</c><c> 02 </c><d k="x">a</d><d/>`, ""},
	{``, a7 + `<c>1<!-- c -->2</c>`, ""},
	{``, `<a cur="e">x</a>`, "cvc-complex-type"},
	{``, `<a>7</a>`, "cvc-complex-type"},
	{``, `<a cur="e"/>`, "cvc-complex-type"},
	{``, a7 + `<b>x</b>`, "cvc-complex-type"},
	{``, a7 + `<b z="1">5</b>`, "cvc-complex-type"},
	{``, a7 + `<b>5</b><b>5</b>`, "cvc-complex-content"},
	{``, a7 + `<c>1</c><c>x</c>`, "cvc-complex-type"},
	// The first fails under a decoder that drops character data of white
	// space alone; the next two under one that skips children,
	// nestedSimple.source counting their depth.
	{``, a7 + `<d>  </d>`, ""},
	{``, a7 + `<d>a<b/></d>`, "cvc-complex-type"},
	{``, a7 + `<d><d/></d>`, "cvc-complex-type"},
	// A prefix bound on q alone: the first fails under nestedSimple.source
	// passing the LookupPrefix of a start tag other than q's.
	{``, a7 + `<q xmlns:own="urn:own">own:x</q>`, ""},
	{``, a7 + `<q>own:x</q>`, "cvc-complex-type"},
	{``, a7 + `<t> 2026-12-23Z </t>`, ""},
	{``, a7 + `<t>2026-13-23</t>`, "cvc-complex-type"},
	{``, a7 + `<p>1.50</p>`, ""},
	{``, a7 + `<e>pic</e>`, ""},
	// Fails under simpleContent.store's identityTest deleted.
	{``, a7 + `<e>nope</e>`, "cvc-complex-type"},
	{``, a7 + `<w o:a="1">5</w>`, ""},
	{``, a7 + `<w z="1">5</w>`, "cvc-complex-type"},
}

// deepRows are deep's documents, sequence(n), n of sequence(a, d?), so a and d
// sit at the second level.
var deepRows = []documentRow{
	{``, `<n>` + a7 + `<d>  x</d></n>`, ""},
	{``, `<n><a cur="e">x</a></n>`, "cvc-complex-type"},
}

// pickRows are pick's documents, choice(a, c{1,2}).
var pickRows = []documentRow{
	{``, a7, ""},
	{``, `<c>1</c><c>2</c>`, ""},
	{``, `<c>x</c>`, "cvc-complex-type"},
}

// wideRows are wide's documents, choice(any, a, n)+, n of choice(any, v), a and
// v of simple content each behind a wildcard, wide's lax and of ##other and
// n's skip: every row fails under wildcardChild.admits testing no name.
var wideRows = []documentRow{
	{``, a7 + `<o:z o:k="1">x<o:y/></o:z><n><v> 1 </v></n><n><h k="2">x</h></n><n><o:v>x</o:v></n>`, ""},
	{``, `<a cur="e">x</a>`, "cvc-complex-type"},
	{``, `<n><v>x</v></n>`, "cvc-complex-type"},
	{``, `<n><v>1<v/></v></n>`, "cvc-complex-type"},
	{``, `<v>1</v>`, "cvc-complex-content"},
}

// eachRows are each's documents, all(a, v?, d{0,2}), its children of simple
// content.
var eachRows = []documentRow{
	{``, a7 + `<v>1</v><d>x</d>`, ""},
	// The next two fail under elementOnlyOf giving an all a splicedSequence,
	// read by its positional index.
	{``, `<d>  </d><v> 2 </v><a cur="e" unit="3">7</a><d/>`, ""},
	{``, `<v>2</v>` + a7, ""},
	{``, a7, ""},
	// The next three fail under simpleContent.store ignoring the error of the
	// function it calls, the one after them under nestedSimple.source reading
	// past a start tag.
	{``, `<v>x</v>` + a7, "cvc-complex-type"},
	{``, `<v/>` + a7, "cvc-complex-type"},
	{``, `<v>1</v><a cur="e">x</a>`, "cvc-complex-type"},
	{``, `<v>1<v/></v>` + a7, "cvc-complex-type"},
	// The next two fail under allSource testing no {max occurs}, of an
	// unrepeated particle and of a repeated one, and the last under it testing
	// no particle's presence.
	{``, `<v>1</v>` + a7 + `<v>2</v>`, "cvc-complex-content"},
	{``, `<d/>` + a7 + `<d/><d/>`, "cvc-complex-content"},
	{``, `<v>1</v>`, "cvc-complex-content"},
}

// rootRows are h's and self's documents, xs:int alone.
var rootRows = []documentRow{
	{``, `1`, ""},
	{``, `x`, "cvc-complex-type"},
}

// mRows are m's documents, xs:int with an optional k.
var mRows = []documentRow{
	{` k="2"`, `1`, ""},
	{``, `x`, "cvc-complex-type"},
}

// groupRows are group's documents, one or more of h and its member m.
var groupRows = []documentRow{
	{``, `<h>1</h><m k="2">3</m><h>4</h>`, ""},
	{``, `<m>x</m>`, "cvc-complex-type"},
	{``, `<h k="2">1</h>`, "cvc-complex-type"},
}

// valsRows are vals' documents, a unique over each v's value: the duplicates
// fail under the stage deleted.
var valsRows = []documentRow{
	{``, `<v>1</v><v>2</v>`, ""},
	{``, ``, ""},
	{``, `<v>1</v><v>1</v>`, "cvc-identity-constraint"},
	{``, `<v>1</v><v> 01 </v>`, "cvc-identity-constraint"},
}

// optRows are opt's documents, a key over p's optional v: the absent v
// (clause 4.2.1) fails under the presence guard skipping it, and DecodeOpt
// panics on it under that guard deleted.
var optRows = []documentRow{
	{``, `<p><v>1</v></p><p><v>2</v></p>`, ""},
	{``, `<p><v>1</v></p><p/>`, "cvc-identity-constraint"},
	{``, `<p><v>1</v></p><p><v>+1</v></p>`, "cvc-identity-constraint"},
}

// linkRows are link's documents, a key over i's values and a keyref to it over
// r's: the miss (clause 4.3) fails under the keyref's loop deleted.
var linkRows = []documentRow{
	{``, `<i>1</i><i>2</i><r k="9">02</r><r>2</r>`, ""},
	{``, `<i>1</i><r k="1">3</r>`, "cvc-identity-constraint"},
}

// twinRows are twin's documents, a unique over p's a or b: two in one p
// (clause 3) fail under the test of found0 deleted.
var twinRows = []documentRow{
	{``, `<p><a>1</a></p><p><b>2</b></p><p/><p/>`, ""},
	{``, `<p><a>1</a></p><p><b>1</b></p>`, "cvc-identity-constraint"},
	{``, `<p><a>1</a><b>2</b></p>`, "cvc-identity-constraint"},
}

// repRows are rep's documents, a unique over p's repeated c, as twinRows.
var repRows = []documentRow{
	{``, `<p><c>1</c></p><p><c>2</c></p><p/>`, ""},
	{``, `<p><c>1</c></p><p><c>1</c></p>`, "cvc-identity-constraint"},
	{``, `<p><c>1</c><c>2</c></p>`, "cvc-identity-constraint"},
}

// heldRows are held's documents, sequence(v, w)+, a unique over v's values:
// the duplicate, across two occurrences, fails under the stage ranging over the
// first occurrence alone.
var heldRows = []documentRow{
	{``, `<v>1</v><w/><v>2</v><w/>`, ""},
	{``, `<v>1</v><w/><v>1</v><w/>`, "cvc-identity-constraint"},
}

// shortRows are short's documents, each p's content sequence(v, w)?, a unique
// over the v of each p that holds one.
var shortRows = []documentRow{
	{``, `<p/><p><v>1</v><w/></p><p/><p><v>2</v><w/></p>`, ""},
	{``, `<p><v>1</v><w/></p><p><v>1</v><w/></p>`, "cvc-identity-constraint"},
}

// tagsRows are tags' documents, a unique over the attribute id of each t: both
// fail under fieldNode giving the node of t's value for that of its attribute.
var tagsRows = []documentRow{
	{``, `<t id="1">5</t><t id="2">5</t><t>5</t>`, ""},
	{``, `<t id="1">5</t><t id="01">6</t>`, "cvc-identity-constraint"},
}

// someRows are some's documents, a unique over a, of xs:int, and b, of simple
// content extending it, whose one leaf type is xs:int.
var someRows = []documentRow{
	{``, `<a>1</a><b>2</b>`, ""},
	{``, `<a>1</a><b>01</b>`, "cvc-identity-constraint"},
}

// onceRows are once's documents, all{0,1}(v{1,unbounded}, w), a unique over
// v's values: the duplicate fails under the stage's equality test deleted.
var onceRows = []documentRow{
	{``, ``, ""},
	{``, `<v>1</v><w/><v>2</v>`, ""},
	{``, `<v>1</v><w/><v>01</v>`, "cvc-identity-constraint"},
	{``, `<w/><v>x</v>`, "cvc-complex-type"},
	{``, `<v>1</v>`, "cvc-complex-content"},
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
// document element; its rows; held, the documents codec.Decode decodes and the
// entry leaves undecided; and check, which runs checkEntry on doc and names
// codec.Decode's outcome on it.
type entry struct {
	local string
	rows  []documentRow
	held  []documentRow
	check func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, whose sealed
// interfaces' branches the options give.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []documentRow, options ...codec.Option) entry {
	return entry{local, rows, nil, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, options...)
		return checkEntry(t, schema, decode, options, doc), codecOutcome(err)
	}}
}

// holding is e with held.
func (e entry) holding(held []documentRow) entry {
	e.held = held
	return e
}

// arms are the arms of PrecisionDecimal, and groupBranches the branches of
// group's substitution group.
var (
	arms          = codec.WithPrecisionDecimalArms[PrecisionDecimalValue](PrecisionDecimalValueNumerical{}, PrecisionDecimalValuePositiveInfinity{}, PrecisionDecimalValueNegativeInfinity{}, PrecisionDecimalValueNotANumber{})
	groupBranches = codec.WithBranches[HSubstitutionGroup](HSubstitutionGroupH{}, HSubstitutionGroupM{})
)

// entries are the entries, in simplecontents.xsd's order.
var entries = []entry{
	entryOf("size", DecodeSize, sizeRows),
	entryOf("capped", DecodeCapped, cappedRows),
	entryOf("both", DecodeBoth, bothRows),
	entryOf("str", DecodeStr, strRows),
	entryOf("tok", DecodeTok, tokRows),
	entryOf("any", DecodeAny, anyRows),
	entryOf("name", DecodeName, nameRows),
	entryOf("exact", DecodeExact, exactRows, arms),
	entryOf("ent", DecodeEnt, entRows),
	entryOf("ids", DecodeIds, idsRows),
	entryOf("open", DecodeOpen, openRows),
	entryOf("refs", DecodeRefs, refsRows),
	entryOf("nest", DecodeNest, nestRows).holding(nestHeld),
	entryOf("outer", DecodeOuter, outerRows, arms),
	entryOf("deep", DecodeDeep, deepRows),
	entryOf("pick", DecodePick, pickRows, codec.WithBranches[Pick](PickA{}, PickC{})),
	entryOf("wide", DecodeWide, wideRows, codec.WithBranches[WideChoice](WideChoiceAny{}, WideChoiceA{}, WideChoiceN{}), codec.WithBranches[WideN](WideNAny{}, WideNV{})),
	entryOf("each", DecodeEach, eachRows),
	entryOf("h", DecodeH, rootRows),
	entryOf("m", DecodeM, mRows),
	entryOf("group", DecodeGroup, groupRows, groupBranches),
	entryOf("vals", DecodeVals, valsRows),
	entryOf("opt", DecodeOpt, optRows),
	entryOf("link", DecodeLink, linkRows),
	entryOf("twin", DecodeTwin, twinRows),
	entryOf("rep", DecodeRep, repRows),
	entryOf("held", DecodeHeld, heldRows),
	entryOf("short", DecodeShort, shortRows),
	entryOf("self", DecodeSelf, rootRows),
	entryOf("tags", DecodeTags, tagsRows),
	entryOf("some", DecodeSome, someRows),
	entryOf("once", DecodeOnce, onceRows),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows and held documents, no document repeated among them: each row's
// codec outcome is codec.Decode's, each valid document is decided to
// codec.Decode's value, unless held, and each invalid one undecided.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	for _, e := range entries {
		var docs []string
		for i, row := range slices.Concat(e.rows, e.held) {
			doc := document(e.local, row)
			docs = append(docs, string(doc))
			decided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			if want := row.codec == "" && i < len(e.rows); decided != want {
				t.Errorf("%q: %s's entry decides it %t, want %t, codec.Decode's outcome being %q", doc, e.local, decided, want, outcome)
			}
		}
		if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(docs) {
			t.Errorf("%s: %d distinct documents among %d rows and held", e.local, distinct, len(docs))
		}
	}
}

// FuzzDecode runs every entry's check on fuzzed documents from every entry's
// rows and held documents; an entry leaves a document of another root undecided, which
// checkEntry accepts.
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
