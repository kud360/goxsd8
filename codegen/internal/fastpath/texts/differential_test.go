package texts

import (
	"bytes"
	"encoding/xml"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// typeRule is cvc-type (Structures §3.3.4.4), the rule codec.Decode charges a
// rejected lexical of a simple-type document element to, its cause the rule
// the lexical failed (clause 3.1.3).
const typeRule xsderr.Rule = "cvc-type"

// parseSchema parses this package's texts.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("texts.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// escaped is lexical with each character escaped, #x9, #xA and #xD among
// them, so that it is the character content, or the attribute value, of the
// element holding it.
func escaped(t testing.TB, lexical string) string {
	t.Helper()
	var b bytes.Buffer
	if err := xml.EscapeText(&b, []byte(lexical)); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// document is the one-element document holding lexical, escaped, as the
// content of the element local.
func document(t testing.TB, local, lexical string) []byte {
	t.Helper()
	return []byte(`<` + local + ` xmlns="urn:texts">` + escaped(t, lexical) + `</` + local + `>`)
}

// codecOutcome names err, codec.Decode's error: "" for none, "decline" for a
// *codec.DeclineError, the Rule of its first violation for a charged
// instance, followed by ": " and the Rule of that violation's cause where it
// is cvc-type and its cause an *xsderr.Error, the Rule of an *xsderr.Error for
// a source fault, and the text of any other error.
func codecOutcome(err error) string {
	var decline *codec.DeclineError
	var source *xsderr.Error
	switch violations := codec.ViolationsOf(err); {
	case err == nil:
		return ""
	case errors.As(err, &decline):
		return "decline"
	case len(violations) > 0:
		var inner *xsderr.Error
		if violations[0].Rule == typeRule && errors.As(violations[0].Err, &inner) {
			return string(typeRule) + ": " + string(inner.Rule)
		}
		return string(violations[0].Rule)
	case errors.As(err, &source):
		return string(source.Rule)
	}
	return err.Error()
}

// fastOutcome names err, a decodeN's error, as codecOutcome names
// codec.Decode's for the lexical's document: "" for none, cvc-type followed
// by ": " and the Rule of an *xsderr.Error, and the text of any other error.
func fastOutcome(err error) string {
	var xe *xsderr.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &xe):
		return string(typeRule) + ": " + string(xe.Rule)
	}
	return err.Error()
}

// element is one top-level element of texts.xsd.
type element struct {
	local string
	// valid is a lexical codec.Decode[N] decodes, the content of the
	// element's structuralRows; empty for record, notes, tagged, sized,
	// linked, entity and entities, which have none.
	valid string
	// check is checkEntry of DecodeN on doc.
	check func(t testing.TB, schema *xsd.Schema, doc []byte) bool
	// outcome is codecOutcome of codec.Decode[N]'s error on doc.
	outcome func(schema *xsd.Schema, doc []byte) string
	// decode is decodeN's value, nil where it returns an error, and
	// fastOutcome of its error on lexical; nil for record, notes, tagged,
	// sized, linked, entity and entities.
	decode func(lexical string) (any, string)
	// decoded is codec.Decode[N]'s value on doc, nil where it returns none,
	// and codecOutcome of its error.
	decoded func(schema *xsd.Schema, doc []byte) (any, string)
}

// entryOf is the element local, whose type is N and whose DecodeN is entry.
func entryOf[N any](local string, entry func([]byte) (N, error)) element {
	return element{
		local: local,
		check: func(t testing.TB, schema *xsd.Schema, doc []byte) bool {
			t.Helper()
			return checkEntry(t, schema, local, entry, doc)
		},
		outcome: func(schema *xsd.Schema, doc []byte) string {
			_, err := codec.Decode[N](schema, strict.New(), doc)
			return codecOutcome(err)
		},
		decoded: func(schema *xsd.Schema, doc []byte) (any, string) {
			v, err := codec.Decode[N](schema, strict.New(), doc)
			if err != nil {
				return nil, codecOutcome(err)
			}
			return *v, ""
		},
	}
}

// elementOf is the simple-type element local, whose type is N, whose decodeN
// and DecodeN are decode and entry, and whose structuralRows hold valid.
func elementOf[N any](local, valid string, decode, entry func([]byte) (N, error)) element {
	el := entryOf(local, entry)
	el.valid = valid
	el.decode = func(lexical string) (any, string) {
		v, err := decode([]byte(lexical))
		if err != nil {
			return nil, fastOutcome(err)
		}
		return v, ""
	}
	return el
}

// elements are texts.xsd's simple-type top-level elements but entity and
// entities, in document order: its atomic roots and then its lists.
var elements = []element{
	elementOf("string", "abc", decodeString, DecodeString),
	elementOf("normalized", "abc", decodeNormalized, DecodeNormalized),
	elementOf("token", "abc", decodeToken, DecodeToken),
	elementOf("exact", "abc", decodeExact, DecodeExact),
	elementOf("atLeast", "abc", decodeAtLeast, DecodeAtLeast),
	elementOf("atMost", "abc", decodeAtMost, DecodeAtMost),
	elementOf("between", "abc", decodeBetween, DecodeBetween),
	elementOf("preserved", "abc", decodePreserved, DecodePreserved),
	elementOf("replaced", "abc", decodeReplaced, DecodeReplaced),
	elementOf("collapsed", "abc", decodeCollapsed, DecodeCollapsed),
	elementOf("stepped", "ab", decodeStepped, DecodeStepped),
	elementOf("either", "a", decodeEither, DecodeEither),
	elementOf("trimmed", "a b", decodeTrimmed, DecodeTrimmed),
	elementOf("colonFree", "a", decodeColonFree, DecodeColonFree),
	elementOf("capped", "aa", decodeCapped, DecodeCapped),
	elementOf("named", "a:b", decodeNamed, DecodeNamed),
	elementOf("ncname", "ab", decodeNcname, DecodeNcname),
	elementOf("nmtoken", "a1", decodeNmtoken, DecodeNmtoken),
	elementOf("lang", "ab-c", decodeLang, DecodeLang),
	elementOf("spaced", "a b", decodeSpaced, DecodeSpaced),
	elementOf("unreplaced", "a b", decodeUnreplaced, DecodeUnreplaced),
	elementOf("declared", "ab", decodeDeclared, DecodeDeclared),
	elementOf("retrimmed", "ab", decodeRetrimmed, DecodeRetrimmed),
	elementOf("enumFirst", "a", decodeEnumFirst, DecodeEnumFirst),
	elementOf("lengthFirst", "a", decodeLengthFirst, DecodeLengthFirst),
	elementOf("lettered", "a", decodeLettered, DecodeLettered),
	elementOf("narrowed", "ab", decodeNarrowed, DecodeNarrowed),
	elementOf("tokens", "abc", decodeTokens, DecodeTokens),
	elementOf("pair", "abc", decodePair, DecodePair),
	elementOf("shorts", "ab", decodeShorts, DecodeShorts),
	elementOf("names", "a b:c", decodeNames, DecodeNames),
	elementOf("nmtokens", "a 1", decodeNmtokens, DecodeNmtokens),
	elementOf("codes", "ab ca", decodeCodes, DecodeCodes),
	elementOf("sizes", "ab a", decodeSizes, DecodeSizes),
}

// elementNamed is the element of elements whose local name is local.
func elementNamed(t testing.TB, local string) element {
	t.Helper()
	i := slices.IndexFunc(elements, func(el element) bool { return el.local == local })
	if i < 0 {
		t.Fatalf("no element %s", local)
	}
	return elements[i]
}

// contentRow is one lexical TestDecode compares the element local's decodeN,
// DecodeN and codec.Decode on, the lexical as its document's content, and
// codec.Decode[N]'s outcome on that document, as codecOutcome names it.
type contentRow struct {
	local, lexical, codec string
}

// The outcomes contentRows hold for a rejected lexical.
const (
	lengthValid      = "cvc-type: cvc-length-valid"
	minLengthValid   = "cvc-type: cvc-minLength-valid"
	maxLengthValid   = "cvc-type: cvc-maxLength-valid"
	patternValid     = "cvc-type: cvc-pattern-valid"
	enumerationValid = "cvc-type: cvc-enumeration-valid"
)

// contentRows are the seed table, its rows the guards issue #4563's
// Acceptance names first, each decided and each failing under the misreading
// it names: a multi-byte character at a maxLength, which a byte count
// charges; an xs:token lexical longer than its maxLength whose collapsed
// form is not, which a length measured ahead of the whiteSpace stage
// charges; an xs:normalizedString holding a run of two spaces, which a
// collapse makes one; an xs:normalizedString holding #x9, #xA and #xD, which
// a preserve keeps; and an xs:string root's leading and trailing spaces,
// which a collapse drops. Issue #4582's guards follow, each failing under the
// misreading it names: stepped's "aa" and "bb", each matching one step's
// pattern alone, decided rejected, which steps joined by | accept; trimmed's
// " a b" and "a b ", whose collapsed form matches, decided, which a pattern
// matched ahead of the whiteSpace stage rejects; trimmed's "xa by", holding a
// match of its pattern, decided rejected, which an unanchored regexp accepts;
// and colonFree's "a:b", which its own pattern admits and xs:NCName's does
// not, decided rejected, which testing the most derived step alone accepts.
// capped's "bbb", failing both its pattern and its maxLength, is charged
// cvc-pattern-valid, which a length stage run first would not charge. Issue
// #4583's guards follow, each failing under the misreading it names: spaced's
// "  a  b ", decided as its member "a b", which comparing the lexical before
// the whiteSpace stage rejects; unreplaced's "a  b", an xs:normalizedString
// decided rejected against its member "a b", which a collapse accepts;
// declared's "a", decided rejected against its member " a ", written against
// xs:string's preserve, which normalizing the member under declared's own
// collapse accepts, and retrimmed's "a" alike, its member " a " declared by
// padded, of xs:string's preserve, and its own whiteSpace collapse;
// enumFirst's "zzzz", charged cvc-enumeration-valid, which a length stage
// always run first charges cvc-length-valid, and lengthFirst's "zzzz", charged
// cvc-length-valid, which an enumeration stage always run first charges
// cvc-enumeration-valid; lettered's "Z", failing both its pattern and its
// enumeration, charged cvc-pattern-valid, which an enumeration stage run ahead
// of the pattern stages charges cvc-enumeration-valid; and narrowed's "b",
// which its base letters lists and its own enumeration does not, decided
// rejected, which testing the base's enumeration accepts. Then each element's
// lexicals around its whiteSpace stage, each length facet's limit and the
// limit ±1, in characters of one to four bytes, each pattern's matches and
// near misses, each enumeration's members and near misses, and the empty
// lexical.
func contentRows() []contentRow {
	return []contentRow{
		{"spaced", "  a  b ", ""},
		{"unreplaced", "a  b", enumerationValid},
		{"declared", "a", enumerationValid},
		{"retrimmed", "a", enumerationValid},
		{"enumFirst", "zzzz", enumerationValid},
		{"lengthFirst", "zzzz", lengthValid},
		{"lettered", "Z", patternValid},
		{"narrowed", "b", enumerationValid},
		{"spaced", "ab", ""},
		{"spaced", "a\tb", ""},
		{"spaced", "ba", enumerationValid},
		{"spaced", "", enumerationValid},
		{"unreplaced", "a\tb", ""},
		{"unreplaced", " a b", enumerationValid},
		{"declared", " a ", enumerationValid},
		{"declared", " ab ", ""},
		{"retrimmed", " a ", enumerationValid},
		{"retrimmed", "\tab\n", ""},
		{"enumFirst", "a", ""},
		{"enumFirst", "", enumerationValid},
		{"lengthFirst", "b", enumerationValid},
		{"lengthFirst", "", lengthValid},
		{"lettered", "z", enumerationValid},
		{"lettered", "A", patternValid},
		{"narrowed", "a", ""},
		{"narrowed", "abc", enumerationValid},
		{"sizes", " a  ab ", ""},
		{"sizes", "", ""},
		{"sizes", "a b", enumerationValid},
		{"stepped", "aa", patternValid},
		{"stepped", "bb", patternValid},
		{"trimmed", " a b", ""},
		{"trimmed", "a b ", ""},
		{"trimmed", "xa by", patternValid},
		{"colonFree", "a:b", patternValid},
		{"capped", "bbb", patternValid},
		{"capped", "aaa", maxLengthValid},
		{"stepped", "ab", ""},
		{"stepped", "", patternValid},
		{"stepped", "abb", patternValid},
		{"either", "a", ""},
		{"either", "bbb", ""},
		{"either", "ab", patternValid},
		{"either", "", patternValid},
		{"trimmed", "\ta\n\nb\r", ""},
		{"trimmed", "ab", patternValid},
		{"colonFree", "a", ""},
		{"colonFree", " a ", ""},
		{"colonFree", "b", patternValid},
		{"capped", "a", ""},
		{"capped", "", patternValid},
		{"named", "a:b", ""},
		{"named", ":a", ""},
		{"named", "é.-1", ""},
		{"named", "1a", patternValid},
		{"named", "a b", patternValid},
		{"named", "", patternValid},
		{"ncname", "_a.b-c", ""},
		{"ncname", "a:b", patternValid},
		{"ncname", ":a", patternValid},
		{"nmtoken", "1a", ""},
		{"nmtoken", " -.: ", ""},
		{"nmtoken", "a b", patternValid},
		{"nmtoken", "", patternValid},
		{"lang", "en-US", ""},
		{"lang", "x-1", ""},
		{"lang", "toolongtag", patternValid},
		{"lang", "en-", patternValid},
		{"lang", "e1", patternValid},
		{"names", " a  b:c ", ""},
		{"names", "", ""},
		{"names", "a 1b", patternValid},
		{"nmtokens", "1 -", ""},
		{"nmtokens", "a é", ""},
		{"codes", "abc a", ""},
		{"codes", "ab d", patternValid},
		{"nmtokens", "", minLengthValid},
		{"atMost", "ééé", ""},
		{"atMost", "€😀é", ""},
		{"atMost", "  a  b  ", ""},
		{"normalized", "a  b", ""},
		{"normalized", "a\tb\nc\rd", ""},
		{"string", " a ", ""},
		{"string", "", ""},
		{"string", "\t a  b\n", ""},
		{"string", "<&>\"'", ""},
		{"normalized", " \t ", ""},
		{"normalized", "", ""},
		{"token", "  a  b\t\tc\n", ""},
		{"token", "", ""},
		{"token", " \t\n ", ""},
		{"exact", "abc", ""},
		{"exact", "é€😀", ""},
		{"exact", " a ", ""},
		{"exact", "ab", lengthValid},
		{"exact", "abcd", lengthValid},
		{"exact", "éé", lengthValid},
		{"exact", "", lengthValid},
		{"atLeast", "ab", ""},
		{"atLeast", "\t\n", ""},
		{"atLeast", "😀😀", ""},
		{"atLeast", "a", minLengthValid},
		{"atLeast", "é", minLengthValid},
		{"atLeast", "", minLengthValid},
		{"atMost", "abc", ""},
		{"atMost", "", ""},
		{"atMost", "abcd", maxLengthValid},
		{"atMost", "a b c", maxLengthValid},
		{"atMost", "éééé", maxLengthValid},
		{"between", "a", ""},
		{"between", " ", ""},
		{"between", "😀😀😀😀", ""},
		{"between", "", minLengthValid},
		{"between", "abcde", maxLengthValid},
		{"between", " abcd", maxLengthValid},
		{"preserved", " a\tb ", ""},
		{"preserved", "", ""},
		{"replaced", "a\tb\n", ""},
		{"replaced", "  a  ", ""},
		{"collapsed", " a  b ", ""},
		{"collapsed", "\té\t", ""},
		{"collapsed", "a  bc", maxLengthValid},
		{"tokens", " a  b\tc ", ""},
		{"tokens", "", ""},
		{"tokens", "é 😀", ""},
		{"pair", "a b", ""},
		{"pair", " a ", ""},
		{"pair", "", ""},
		{"pair", "a b c", maxLengthValid},
		{"shorts", "ab cd", ""},
		{"shorts", "éé ü", ""},
		{"shorts", "", ""},
		{"shorts", "ab abc", maxLengthValid},
	}
}

// xsiTag opens a start tag of the element local binding the prefix xsi to the
// XML Schema Instance namespace and xs to the XML Schema namespace.
func xsiTag(local string) string {
	return `<` + local + ` xmlns="urn:texts" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xmlns:xs="http://www.w3.org/2001/XMLSchema"`
}

// documentRow is one document TestDecode compares an element's DecodeN and
// codec.Decode on, and codec.Decode[N]'s outcome on it, as codecOutcome
// names it.
type documentRow struct {
	doc, codec string
}

// structuralRows are TestDecode's documents of el beyond its contentRows:
// the valid ones vary the document around el's valid content, splitting it
// across a comment, a processing instruction, a CDATA section and character
// references, and the invalid ones reach the structural outcomes
// codec.Decode gives el: a wrong root, an element child, an undeclared
// attribute, xsi:nil, xsi:type naming a type not derived from el's, and an
// ill-formed document.
func structuralRows(el element) []documentRow {
	open, end := `<`+el.local+` xmlns="urn:texts">`, `</`+el.local+`>`
	x := xsiTag(el.local)
	return []documentRow{
		{x + ` xsi:schemaLocation="urn:texts texts.xsd">` + el.valid + end, ""},
		{open + `<!-- c -->` + el.valid[:1] + `<?pi?>` + el.valid[1:] + end, ""},
		{open + `<![CDATA[` + el.valid + `]]>` + end, ""},
		{open + `&#x61;` + el.valid[1:] + end, ""},
		{`<` + el.local + `X xmlns="urn:texts">` + el.valid + `</` + el.local + `X>`, "cvc-assess-elt"},
		{`<` + el.local + `>` + el.valid + end, "cvc-assess-elt"},
		{open + el.valid + `<string/>` + end, "cvc-type"},
		{`<` + el.local + ` xmlns="urn:texts" foo="1">` + el.valid + end, "cvc-type"},
		{x + ` xsi:nil="true"/>`, "cvc-elt"},
		{x + ` xsi:type="xs:boolean">true` + end, "cvc-elt"},
		{open + el.valid, "xml-wf"},
	}
}

// checkEntry fails unless entry, the DecodeN of the element local, keeps on
// doc both arms of the entry contract package codegen's doc states under "The
// Emitter seam", a decided document's value compared with codec.Decode's by
// reflect.DeepEqual, and reports whether entry decided doc.
func checkEntry[N any](t testing.TB, schema *xsd.Schema, local string, entry func([]byte) (N, error), doc []byte) bool {
	t.Helper()
	got, err := entry(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, *new(N)) {
			t.Errorf("%s %q: Decode = (%#v, %v), want the zero value and an error wrapping errors.ErrUnsupported", local, doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[N](schema, strict.New(), doc)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%s %q: Decode decides %#v, codec.Decode gives (%#v, %v)", local, doc, got, want, cerr)
	}
	return true
}

// record, notes, tagged and sized are texts.xsd's complex-type elements but
// linked: record's leaves are an xs:token, an xs:normalizedString and a
// maxLength-restricted xs:string child, a length-restricted xs:token
// attribute and an xs:normalizedString one; notes', in order.xsd's AppendN
// shape, a restriction of xs:string by no facet, a bare leaf, and an
// xs:string attribute; tagged's, a restriction of xs:string by the pattern
// [a-z]+, an xs:language and an xs:NMTOKEN child, a restriction of xs:string
// by the pattern [0-9]+, whose chain differs from the first child's in its
// pattern alone, and an xs:NCName attribute; and sized's, in order.xsd's
// AppendN shape, a restriction of xs:token by an enumeration child and a
// restriction of xs:normalizedString by an enumeration and then a maxLength
// attribute.
var (
	record = entryOf("record", DecodeRecord)
	notes  = entryOf("notes", DecodeNotes)
	tagged = entryOf("tagged", DecodeTagged)
	sized  = entryOf("sized", DecodeSized)
)

// recordOpen, notesOpen, taggedOpen and sizedOpen open record's, notes',
// tagged's and sized's document elements in no prefix.
const (
	recordOpen = `<record xmlns="urn:texts"`
	notesOpen  = `<notes xmlns="urn:texts"`
	taggedOpen = `<tagged xmlns="urn:texts"`
	sizedOpen  = `<sized xmlns="urn:texts"`
)

// complexRows are record's, notes', tagged's and sized's documents: the
// guards' leaves, a token's collapse, a normalizedString's replace keeping a
// run of spaces, a maxLength in characters, each of tagged's patterns matched
// and each of sized's enumerations met after its whiteSpace stage, decided;
// and a leaf lexical a length, pattern or enumeration facet rejects, an absent
// or misplaced child and the structural outcomes, undecided. Where tag's and
// num's leaves share one staged function, as they do when its rendered body
// leaves out their patterns, num's, rendered first, maps both: <tag>12</tag>,
// which matches num's pattern alone, is decided, and tagged's first two
// documents are not.
var complexRows = []struct {
	el element
	documentRow
}{
	{record, documentRow{recordOpen + `><name>a</name><code>abc</code></record>`, ""}},
	{record, documentRow{recordOpen + ` id="&#9;ab&#10; " label="x&#9;&#9;y"><name>  a  b&#10;</name><note>p  q&#9;r&#13;</note><code>é€😀</code><code/></record>`, ""}},
	{record, documentRow{recordOpen + ` id="éé"><name/><code> a </code></record>`, ""}},
	{record, documentRow{recordOpen + ` id="ab "><name>a</name><code>abcd</code></record>`, "cvc-type: cvc-maxLength-valid"}},
	{record, documentRow{recordOpen + ` id="abc"><name>a</name><code>a</code></record>`, "cvc-attribute"}},
	{record, documentRow{recordOpen + ` id="a"><name>a</name><code>a</code></record>`, "cvc-attribute"}},
	{record, documentRow{recordOpen + `><name>a</name></record>`, "cvc-complex-content"}},
	{record, documentRow{recordOpen + `><code>a</code></record>`, "cvc-complex-content"}},
	{record, documentRow{recordOpen + `><name>a</name><code>a</code><note>b</note></record>`, "cvc-complex-content"}},
	{record, documentRow{recordOpen + ` foo="1"><name>a</name><code>a</code></record>`, "cvc-complex-type"}},
	{record, documentRow{recordOpen + `>t<name>a</name><code>a</code></record>`, "cvc-complex-type"}},
	{record, documentRow{xsiTag("record") + ` xsi:nil="true"/>`, "cvc-elt"}},
	{notes, documentRow{notesOpen + `><note> a  b </note><note/></notes>`, ""}},
	{notes, documentRow{notesOpen + ` by=" x&#9;y "><note>&#9;é&#10;</note></notes>`, ""}},
	{notes, documentRow{notesOpen + `/>`, "cvc-complex-content"}},
	{notes, documentRow{notesOpen + `><note><b/></note></notes>`, "cvc-type"}},
	{tagged, documentRow{taggedOpen + ` num="12" ref=" r1 "><tag>ab</tag><tag>c</tag><lang> en-US </lang><token> 1a </token></tagged>`, ""}},
	{tagged, documentRow{taggedOpen + `><tag>z</tag></tagged>`, ""}},
	{tagged, documentRow{taggedOpen + ` num="ab"><tag>ab</tag></tagged>`, "cvc-attribute"}},
	{tagged, documentRow{taggedOpen + `><tag>12</tag></tagged>`, "cvc-type: cvc-pattern-valid"}},
	{tagged, documentRow{taggedOpen + ` num=" 1"><tag>a</tag></tagged>`, "cvc-attribute"}},
	{tagged, documentRow{taggedOpen + ` ref="a:b"><tag>a</tag></tagged>`, "cvc-attribute"}},
	{tagged, documentRow{taggedOpen + `><tag>a</tag><lang>toolongtag</lang></tagged>`, "cvc-type: cvc-pattern-valid"}},
	{tagged, documentRow{taggedOpen + `><tag>a</tag><token>a b</token></tagged>`, "cvc-type: cvc-pattern-valid"}},
	{sized, documentRow{sizedOpen + ` tone="a&#9;b"><size>  a  b </size><size>a</size></sized>`, ""}},
	{sized, documentRow{sizedOpen + `><size>&#10;a&#10;</size></sized>`, ""}},
	{sized, documentRow{sizedOpen + ` tone="a  b"><size>a</size></sized>`, "cvc-attribute"}},
	{sized, documentRow{sizedOpen + ` tone="abcd"><size>a</size></sized>`, "cvc-attribute"}},
	{sized, documentRow{sizedOpen + `><size>b</size></sized>`, "cvc-type: cvc-enumeration-valid"}},
	{sized, documentRow{sizedOpen + `><size>a</size><size>ab</size></sized>`, "cvc-type: cvc-enumeration-valid"}},
	{sized, documentRow{sizedOpen + `/>`, "cvc-complex-content"}},
}

// linked, entity and entities are texts.xsd's elements of xs:ID, xs:IDREF and
// xs:ENTITY leaves: linked's children an xs:ID one occurring any number of
// times, then an optional xs:IDREF and an optional xs:ENTITY, its attributes
// an xs:ID and an xs:ENTITY; entity an xs:ENTITY root and entities an
// xs:ENTITIES one. No decodeN of theirs is held to codec.Decode alone, since
// their xs:ID, xs:IDREF and xs:ENTITY values are decided against the
// document by DecodeN.
var (
	linked   = entryOf("linked", DecodeLinked)
	entity   = entryOf("entity", DecodeEntity)
	entities = entryOf("entities", DecodeEntities)
)

// linkedOpen opens linked's document element in no prefix.
const linkedOpen = `<linked xmlns="urn:texts"`

// doctype is the DOCTYPE declaration of a document whose document element is
// local, declaring the NOTATION n and, through its internal subset, the
// unparsed entity of each of names, of that notation, then whatever more
// holds; external, where not empty, is the system identifier of the external
// subset it names, which neither path reads.
func doctype(local, external, more string, names ...string) string {
	d := `<!DOCTYPE ` + local
	if external != "" {
		d += ` SYSTEM "` + external + `"`
	}
	d += ` [<!NOTATION n SYSTEM "n">`
	for _, name := range names {
		d += `<!ENTITY ` + name + ` SYSTEM "` + name + `.bin" NDATA n>`
	}
	return d + more + `]>`
}

// declaring is the document holding lexical, escaped, as the content of the
// element local, after a doctype declaring the unparsed entity a.
func declaring(t testing.TB, local, lexical string) []byte {
	t.Helper()
	return append([]byte(doctype(local, "", "", "a")), document(t, local, lexical)...)
}

// The outcomes identityRows hold for a document breaking cvc-id or
// cvc-simple-type clause 3 at a leaf.
const (
	idValid     = "cvc-id"
	entityValid = "cvc-type: cvc-simple-type"
)

// identityRows are linked's, entity's and entities' documents, the guards
// issue #4600's Acceptance names, each failing under the misreading it names:
// an xs:IDREF child no xs:ID value matches, undecided, which a DecodeLinked
// testing no IDREF decides; one an xs:ID child or the xs:ID attribute
// matches, decided, which one charging every IDREF leaves undecided; two
// xs:ID children of equal value, the first's before its whiteSpace collapse
// among them, and an xs:ID attribute equal to an xs:ID child, decided, since
// each binds the one document element (cvc-id clause 2), which one testing ID
// values for duplicates leaves undecided; an xs:ENTITY child, attribute or
// root with no DOCTYPE, undecided, which a DecodeN skipping cvc-simple-type
// clause 3 decides; each of them naming the unparsed entity the internal
// subset declares, decided, the external subset named beside it among them,
// which one reading no DOCTYPE, or punting a DTD not fully read, leaves
// undecided; each naming an entity other than the one declared, and the child
// and the root naming a parsed entity, undecided, which one taking any entity
// declaration as declaring the value decides; and entities' "a b" with only a
// declared, undecided, which one testing only the first item decides.
var identityRows = []struct {
	el element
	documentRow
}{
	{linked, documentRow{linkedOpen + `><ref>x</ref></linked>`, idValid}},
	{linked, documentRow{linkedOpen + `><id>b</id><ref>a</ref></linked>`, idValid}},
	{linked, documentRow{linkedOpen + ` key="b"><id>c</id><ref>a</ref></linked>`, idValid}},
	{linked, documentRow{linkedOpen + `><id>a</id><ref>a</ref></linked>`, ""}},
	{linked, documentRow{linkedOpen + `><id>b</id><id>a</id><ref> a </ref></linked>`, ""}},
	{linked, documentRow{linkedOpen + ` key="a"><ref>a</ref></linked>`, ""}},
	{linked, documentRow{linkedOpen + `><id>a</id><id>a</id></linked>`, ""}},
	{linked, documentRow{linkedOpen + `><id> a </id><id>a</id></linked>`, ""}},
	{linked, documentRow{linkedOpen + ` key="a"><id>a</id></linked>`, ""}},
	{linked, documentRow{linkedOpen + `/>`, ""}},
	{linked, documentRow{linkedOpen + `><id>1a</id></linked>`, "cvc-type: cvc-pattern-valid"}},
	{linked, documentRow{linkedOpen + `><ent>a</ent></linked>`, entityValid}},
	{linked, documentRow{linkedOpen + ` file="a"/>`, "cvc-attribute"}},
	{linked, documentRow{doctype("linked", "", "", "a") + linkedOpen + `><ent> a </ent></linked>`, ""}},
	{linked, documentRow{doctype("linked", "", "", "a") + linkedOpen + ` file="a"><id>a</id><ref>a</ref><ent>a</ent></linked>`, ""}},
	{linked, documentRow{doctype("linked", "ext.dtd", "", "a") + linkedOpen + ` file="a"/>`, ""}},
	{linked, documentRow{doctype("linked", "", "", "a") + linkedOpen + `><ent>b</ent></linked>`, entityValid}},
	{linked, documentRow{doctype("linked", "", "", "a") + linkedOpen + ` file="b"/>`, "cvc-attribute"}},
	{linked, documentRow{doctype("linked", "", `<!ENTITY c "x">`) + linkedOpen + `><ent>c</ent></linked>`, entityValid}},
	{linked, documentRow{doctype("linked", "", "", "a") + linkedOpen + `><ref>x</ref><ent>a</ent></linked>`, idValid}},
	{entity, documentRow{`<entity xmlns="urn:texts">a</entity>`, entityValid}},
	{entity, documentRow{doctype("entity", "", "", "a") + `<entity xmlns="urn:texts"> a </entity>`, ""}},
	{entity, documentRow{doctype("entity", "ext.dtd", "", "a") + `<entity xmlns="urn:texts">a</entity>`, ""}},
	{entity, documentRow{doctype("entity", "", "", "a") + `<entity xmlns="urn:texts">b</entity>`, entityValid}},
	{entity, documentRow{doctype("entity", "", `<!ENTITY c "x">`) + `<entity xmlns="urn:texts">c</entity>`, entityValid}},
	{entity, documentRow{doctype("entity", "", "", "a") + `<entity xmlns="urn:texts">1a</entity>`, patternValid}},
	{entities, documentRow{`<entities xmlns="urn:texts">a</entities>`, entityValid}},
	{entities, documentRow{doctype("entities", "", "", "a") + `<entities xmlns="urn:texts">a b</entities>`, entityValid}},
	{entities, documentRow{doctype("entities", "", "", "a") + `<entities xmlns="urn:texts">a  a</entities>`, ""}},
	{entities, documentRow{doctype("entities", "", "", "a", "b") + `<entities xmlns="urn:texts"> b a </entities>`, ""}},
	{entities, documentRow{doctype("entities", "", "", "a") + `<entities xmlns="urn:texts"/>`, minLengthValid}},
}

// elementRow is one document of an element's rows, and its outcome.
type elementRow struct {
	el element
	documentRow
}

// allRows are contentRows' documents, then each element's structuralRows,
// then complexRows, then identityRows.
func allRows(t testing.TB) []elementRow {
	var rows []elementRow
	for _, row := range contentRows() {
		el := elementNamed(t, row.local)
		rows = append(rows, elementRow{el, documentRow{string(document(t, row.local, row.lexical)), row.codec}})
	}
	for _, el := range elements {
		for _, row := range structuralRows(el) {
			rows = append(rows, elementRow{el, row})
		}
	}
	for _, row := range complexRows {
		rows = append(rows, elementRow{row.el, row.documentRow})
	}
	for _, row := range identityRows {
		rows = append(rows, elementRow{row.el, row.documentRow})
	}
	return rows
}

// validRows and invalidRows are allRows' documents codec.Decode decodes and
// does not, the figures TestDecode quotes.
const validRows, invalidRows = 231, 338

// TestDecode holds each element's DecodeN, record's, notes', tagged's, sized's, linked's, entity's
// and entities' among them, to codec.Decode[N] on strict's backend over allRows, distinct
// documents: each valid row is decided, validRows of them in all, and each invalid one undecided,
// invalidRows of them in all, codec.Decode[N]'s outcome on each being the row's. It also holds
// each contentRow's decodeN to codec.Decode[N] on the row's document: a value reflect.DeepEqual to
// codec's where codec decodes it, and, where codec rejects it, an error of the rule codec's
// cvc-type violation is caused by.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	rows := allRows(t)
	docs := make([]string, len(rows))
	for i, row := range rows {
		docs[i] = row.doc
	}
	if distinct := len(slices.Compact(slices.Sorted(slices.Values(docs)))); distinct != len(rows) {
		t.Fatalf("%d distinct documents among %d rows", distinct, len(rows))
	}
	var valid, invalid, decided, undecided int
	for _, row := range rows {
		if got := row.el.outcome(schema, []byte(row.doc)); got != row.codec {
			t.Errorf("%s %q: codec.Decode's outcome is %q, the row says %q", row.el.local, row.doc, got, row.codec)
		}
		isDecided := row.el.check(t, schema, []byte(row.doc))
		switch {
		case row.codec == "" && isDecided:
			valid++
			decided++
		case row.codec == "":
			valid++
			t.Errorf("%s %q: Decode does not decide a document codec.Decode decodes", row.el.local, row.doc)
		case !isDecided:
			invalid++
			undecided++
		default:
			invalid++
		}
	}
	for _, row := range contentRows() {
		disagreements(t, schema, elementNamed(t, row.local), row.lexical)
	}
	if valid != validRows || invalid != invalidRows {
		t.Errorf("%d valid and %d invalid rows, want %d and %d", valid, invalid, validRows, invalidRows)
	}
	t.Logf("%d elements, record, notes, tagged, sized, linked, entity and entities: %d valid rows, %d decided; %d invalid rows, %d undecided", len(elements), valid, decided, invalid, undecided)
}

// FuzzDecode runs each element's checkEntry, record's, notes', tagged's, sized's,
// linked's, entity's and entities' among them, on fuzzed documents from allRows'.
func FuzzDecode(f *testing.F) {
	for _, row := range allRows(f) {
		f.Add([]byte(row.doc))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, el := range append(slices.Clone(elements), record, notes, tagged, sized, linked, entity, entities) {
			el.check(t, schema, doc)
		}
	})
}

// disagreements fails, and counts one, where el's decodeN and codec.Decode
// on lexical's document disagree: a value disagreement where one accepts it
// and the other does not or both do with values reflect.DeepEqual tells
// apart, and a rule disagreement where both reject it under different rules.
func disagreements(t testing.TB, schema *xsd.Schema, el element, lexical string) int {
	t.Helper()
	got, outcome := el.decode(lexical)
	want, wantOutcome := el.decoded(schema, document(t, el.local, lexical))
	if outcome != wantOutcome || !reflect.DeepEqual(got, want) {
		t.Errorf("%s %q: decode answers (%#v, %q), codec.Decode (%#v, %q)", el.local, lexical, got, outcome, want, wantOutcome)
		return 1
	}
	return 0
}

// seeds are the lexicals TestDifferential holds every element's decodeN to
// codec.Decode on: each length facet's limit and its neighbours in
// characters of one to four bytes, white space of each kind leading,
// trailing and in runs, the characters escaping touches, each pattern's
// matches and near misses, a colon, a leading digit and a language tag among
// them, each enumeration's members and near misses, a member's white space
// changed and letters of either case among them, and the empty lexical.
var seeds = []string{
	"", "a", "ab", "abc", "abcd", "abcde", "é", "éé", "ééé", "éééé", "😀", "😀😀😀", "😀😀😀😀😀",
	"a b", "a  b", "a b c", " a", "a ", "  ", "\t", "\n", "\r", "a\tb", "a\nb", "a\rb", " \t\n\r ",
	"\ta\t", "a\t\tb", "  ab  ", "ab cd", "ab  cd", "ab abc", "\u00a0a\u00a0", "<&>", "a\"b'c",
	"aa", "bb", "ba", "abb", "aaa", "bbb", "xa by", " a b", "a:b", ":a", "a:", "1a", "a1", "-", "_a.b-c",
	"en-US", "en-", "toolongtag", "x-1", "12", "1 2", "a 1b", "ab d", "A", "Z", "z", "zzzz", " a ", "  a  b ",
	" ab ", "a ab", "a b b",
}

// entityDisagreements fails, and counts one, where el's DecodeN and
// codec.Decode[N] disagree on lexical's document declaring the unparsed
// entity a: where DecodeN decides a document codec.Decode does not decode or
// leaves undecided one it decodes, checkEntry failing where they decode it to
// values reflect.DeepEqual tells apart. Of an xs:ENTITY or xs:ENTITIES root
// DecodeN decides exactly the documents codec.Decode decodes.
func entityDisagreements(t testing.TB, schema *xsd.Schema, el element, lexical string) int {
	t.Helper()
	doc := declaring(t, el.local, lexical)
	decided := el.check(t, schema, doc)
	if decodes := el.outcome(schema, doc) == ""; decided != decodes {
		t.Errorf("%s %q: Decode decides it %v, codec.Decode decodes it %v", el.local, doc, decided, decodes)
		return 1
	}
	return 0
}

// TestDifferential holds each element's decodeN to codec.Decode[N] on
// strict's backend over seeds, and entity's and entities' DecodeN to it over
// each seed's document declaring a, as entityDisagreements does: 0
// disagreements.
func TestDifferential(t *testing.T) {
	schema := parseSchema(t)
	n := 0
	for _, el := range elements {
		for _, lexical := range seeds {
			n += disagreements(t, schema, el, lexical)
		}
	}
	for _, el := range []element{entity, entities} {
		for _, lexical := range seeds {
			n += entityDisagreements(t, schema, el, lexical)
		}
	}
	t.Logf("%d seeds on %d elements and entity and entities: %d disagreements", len(seeds), len(elements), n)
}

// FuzzDifferential runs TestDifferential's comparisons on fuzzed lexicals from
// seeds, skipping one that is not UTF-8 or holds a character outside XML
// 1.0's [2] Char, which escaped writes as U+FFFD, so that its document holds
// another lexical.
func FuzzDifferential(f *testing.F) {
	for _, lexical := range seeds {
		f.Add(lexical)
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, lexical string) {
		if !utf8.ValidString(lexical) || strings.ContainsFunc(lexical, func(r rune) bool {
			return r < 0x20 && r != 0x9 && r != 0xA && r != 0xD || r > 0xD7FF && r < 0xE000 || r == 0xFFFE || r == 0xFFFF
		}) {
			t.Skip("the document holds another lexical")
		}
		for _, el := range elements {
			disagreements(t, schema, el, lexical)
		}
		for _, el := range []element{entity, entities} {
			entityDisagreements(t, schema, el, lexical)
		}
	})
}

// outcome is one path's answer for a lexical: accepted with its value, or
// rejected under rule, which is empty for an error that is no rejection.
type outcome struct {
	accepted bool
	value    string
	rule     xsderr.Rule
}

// outcomeOf is the outcome of a value v and error err: its rejection's rule
// is the *xsderr.Error's Rule.
func outcomeOf(v string, err error) outcome {
	if err == nil {
		return outcome{accepted: true, value: v}
	}
	var xe *xsderr.Error
	if !errors.As(err, &xe) {
		return outcome{}
	}
	return outcome{rule: xe.Rule}
}

// runtimeOutcome is codec.Decode[N]'s outcome on doc: its rejection's rule is
// the inner rule of its one violation's chain, whose own rule is wrapper,
// read from the value field holds.
func runtimeOutcome[N any](t testing.TB, schema *xsd.Schema, doc string, wrapper xsderr.Rule, field func(N) string) outcome {
	t.Helper()
	v, err := codec.Decode[N](schema, strict.New(), []byte(doc))
	if err == nil {
		return outcome{accepted: true, value: field(*v)}
	}
	violations := codec.ViolationsOf(err)
	var inner *xsderr.Error
	if len(violations) != 1 || violations[0].Rule != wrapper || !errors.As(violations[0].Err, &inner) {
		return outcome{}
	}
	return outcome{rule: inner.Rule}
}

// leaf is one staged function of the fast file record's DecodeRecord,
// tagged's DecodeTagged or sized's DecodeSized calls and the position codec
// reads its lexicals in.
type leaf struct {
	name string
	// fast is the staged function's outcome for lexical.
	fast func(lexical string) outcome
	// runtime is codec.Decode[Record]'s, codec.Decode[Tagged]'s or
	// codec.Decode[Sized]'s outcome on the document holding lexical in the
	// leaf's position.
	runtime func(t testing.TB, schema *xsd.Schema, lexical string) outcome
}

// leaves are record's staged functions: decodeRecordName, which maps name's
// content, decodeRecordLabel, which maps note's content and label's value,
// decodeRecordCode, which maps code's content, and decodeRecordId, which maps
// id's value; tagged's: decodeTaggedTag, decodeTaggedLang and
// decodeTaggedToken, which map tag's, lang's and token's content, and
// decodeTaggedNum and decodeTaggedRef, which map num's and ref's value; and
// sized's: decodeSizedSize, which maps size's content, and decodeSizedTone,
// which maps tone's value.
var leaves = []leaf{
	{
		name: "decodeSizedSize",
		fast: func(lexical string) outcome { return outcomeOf(decodeSizedSize([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, sizedOpen+`><size>`+escaped(t, lexical)+`</size></sized>`, "cvc-type", func(v Sized) string { return v.Size[0] })
		},
	},
	{
		name: "decodeSizedTone",
		fast: func(lexical string) outcome { return outcomeOf(decodeSizedTone([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, sizedOpen+` tone="`+escaped(t, lexical)+`"><size>a</size></sized>`, "cvc-attribute", func(v Sized) string { return *v.Tone })
		},
	},
	{
		name: "decodeRecordName",
		fast: func(lexical string) outcome { return outcomeOf(decodeRecordName([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, recordOpen+`><name>`+escaped(t, lexical)+`</name><code>a</code></record>`, "cvc-type", func(v Record) string { return v.Name })
		},
	},
	{
		name: "decodeRecordLabel",
		fast: func(lexical string) outcome { return outcomeOf(decodeRecordLabel([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, recordOpen+` label="`+escaped(t, lexical)+`"><name>a</name><code>a</code></record>`, "cvc-attribute", func(v Record) string { return *v.Label })
		},
	},
	{
		name: "decodeRecordCode",
		fast: func(lexical string) outcome { return outcomeOf(decodeRecordCode([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, recordOpen+`><name>a</name><code>`+escaped(t, lexical)+`</code></record>`, "cvc-type", func(v Record) string { return v.Code[0] })
		},
	},
	{
		name: "decodeRecordId",
		fast: func(lexical string) outcome { return outcomeOf(decodeRecordId([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, recordOpen+` id="`+escaped(t, lexical)+`"><name>a</name><code>a</code></record>`, "cvc-attribute", func(v Record) string { return *v.Id })
		},
	},
	{
		name: "decodeTaggedTag",
		fast: func(lexical string) outcome { return outcomeOf(decodeTaggedTag([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, taggedOpen+`><tag>`+escaped(t, lexical)+`</tag></tagged>`, "cvc-type", func(v Tagged) string { return v.Tag[0] })
		},
	},
	{
		name: "decodeTaggedLang",
		fast: func(lexical string) outcome { return outcomeOf(decodeTaggedLang([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, taggedOpen+`><tag>a</tag><lang>`+escaped(t, lexical)+`</lang></tagged>`, "cvc-type", func(v Tagged) string { return *v.Lang })
		},
	},
	{
		name: "decodeTaggedToken",
		fast: func(lexical string) outcome { return outcomeOf(decodeTaggedToken([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, taggedOpen+`><tag>a</tag><token>`+escaped(t, lexical)+`</token></tagged>`, "cvc-type", func(v Tagged) string { return *v.Token })
		},
	},
	{
		name: "decodeTaggedNum",
		fast: func(lexical string) outcome { return outcomeOf(decodeTaggedNum([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, taggedOpen+` num="`+escaped(t, lexical)+`"><tag>a</tag></tagged>`, "cvc-attribute", func(v Tagged) string { return *v.Num })
		},
	},
	{
		name: "decodeTaggedRef",
		fast: func(lexical string) outcome { return outcomeOf(decodeTaggedRef([]byte(lexical))) },
		runtime: func(t testing.TB, schema *xsd.Schema, lexical string) outcome {
			return runtimeOutcome(t, schema, taggedOpen+` ref="`+escaped(t, lexical)+`"><tag>a</tag></tagged>`, "cvc-attribute", func(v Tagged) string { return *v.Ref })
		},
	},
}

// TestLeafParity holds each of record's, tagged's and sized's staged functions
// to codec.Decode[Record], codec.Decode[Tagged] or codec.Decode[Sized] on
// strict's backend over seeds: each lexical one accepts the other accepts,
// mapped to the same value, and each one rejects the other rejects under the
// same rule, the staged function's own and the inner rule of codec's one
// violation.
func TestLeafParity(t *testing.T) {
	schema := parseSchema(t)
	for _, l := range leaves {
		var accepted, rejected int
		for _, lexical := range seeds {
			f, r := l.fast(lexical), l.runtime(t, schema, lexical)
			if f != r || !f.accepted && f.rule == "" {
				t.Errorf("%s %q: the staged function answers %+v, codec.Decode %+v", l.name, lexical, f, r)
			}
			if f.accepted {
				accepted++
				continue
			}
			rejected++
		}
		t.Logf("%s: %d seeds, %d accepted and %d rejected, each alike", l.name, len(seeds), accepted, rejected)
	}
}

// notesName is the expanded name of texts.xsd's element notes, the name
// codec.Append writes a Notes under.
var notesName = xsd.QName{Space: "urn:texts", Local: "notes"}

// prefix is what each dst checkAppend passes holds, with spare capacity
// after it.
const prefix = "PRE"

// byOf returns a pointer to s, a Notes' By.
func byOf(s string) *string { return &s }

// valueRow is one Notes TestAppendNotes compares AppendNotes and codec.Append
// on, and whether codec.Append writes it.
type valueRow struct {
	v       Notes
	written bool
}

// valueRows are Notes whose strings hold white space a whiteSpace stage
// would have normalized, which their bare leaves keep and AppendNotes writes,
// the characters escaping touches and the empty string, each written; then
// a note or by holding a character outside XML 1.0's Char or a byte that is
// no UTF-8, a nil Note and an empty one, each unwritten.
var valueRows = []valueRow{
	{Notes{Note: []string{"a"}}, true},
	{Notes{Note: []string{" a  b ", "", "\t\n\r"}, By: byOf(" x\ty\n")}, true},
	{Notes{Note: []string{`<&>"'`}, By: byOf(`<&>"'`)}, true},
	{Notes{Note: []string{"é€😀"}, By: byOf("")}, true},
	{Notes{Note: []string{"a\x00b"}}, false},
	{Notes{Note: []string{"a"}, By: byOf("\xff")}, false},
	{Notes{Note: []string{"a", "￾"}}, false},
	{Notes{}, false},
	{Notes{Note: []string{}, By: byOf("x")}, false},
}

// valueWritten and valueUnwritten are valueRows' written and unwritten
// values, the figures TestAppendNotes quotes.
const valueWritten, valueUnwritten = 4, 5

// checkAppend fails unless AppendNotes keeps on v both arms of the entry
// contract package codegen's doc states under "The Emitter seam", a dst
// holding prefix passed, and reports whether AppendNotes wrote v.
func checkAppend(t testing.TB, schema *xsd.Schema, v Notes) bool {
	t.Helper()
	dst := append(make([]byte, 0, 64), prefix...)
	got, err := AppendNotes(dst, v)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || string(got) != prefix {
			t.Errorf("%+v: AppendNotes = (%q, %v), want dst unextended and an error wrapping errors.ErrUnsupported", v, got, err)
		}
		return false
	}
	want, cerr := codec.Append(nil, schema, strict.New(), notesName, v)
	if cerr != nil || string(got) != prefix+string(want) {
		t.Errorf("%+v: AppendNotes gives %q, a dst holding %q passed; codec.Append gives (%q, %v)", v, got, prefix, want, cerr)
	}
	return true
}

// TestAppendNotes holds AppendNotes to codec.Append on strict's backend over
// valueRows: each row's written is codec.Append's verdict, and its
// valueWritten written values are each written and its valueUnwritten others
// each unwritten.
func TestAppendNotes(t *testing.T) {
	schema := parseSchema(t)
	var written, unwritten int
	for _, row := range valueRows {
		if _, err := codec.Append(nil, schema, strict.New(), notesName, row.v); (err == nil) != row.written {
			t.Errorf("%+v: codec.Append's error is %v, the row says written %v", row.v, err, row.written)
		}
		isWritten := checkAppend(t, schema, row.v)
		switch {
		case row.written && isWritten:
			written++
		case row.written:
			t.Errorf("%+v: AppendNotes does not write a value codec.Append writes", row.v)
		case !isWritten:
			unwritten++
		}
	}
	if written != valueWritten || unwritten != valueUnwritten || len(valueRows) != valueWritten+valueUnwritten {
		t.Errorf("%d rows, %d written values written and %d unwritten ones unwritten, want %d and %d", len(valueRows), written, unwritten, valueWritten, valueUnwritten)
	}
	t.Logf("%d written values written of %d; %d unwritten values unwritten of %d", written, valueWritten, unwritten, valueUnwritten)
}

// FuzzAppendNotes runs checkAppend on fuzzed Notes: Note holds the first n of
// a and b, n modulo 3, nil for 0, and By is c where hasBy holds and nil
// otherwise.
func FuzzAppendNotes(f *testing.F) {
	f.Add(uint8(1), "a", "", false, "")
	f.Add(uint8(2), " a  b ", "\t", true, "x\ty")
	f.Add(uint8(1), "a\x00", "", true, "\xff")
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, n uint8, a, b string, hasBy bool, c string) {
		var v Notes
		if n%3 > 0 {
			v.Note = []string{a, b}[:n%3]
		}
		if hasBy {
			v.By = &c
		}
		checkAppend(t, schema, v)
	})
}

// TestReplaceWhiteSpace pins replaceWhiteSpace's doc: a lexical holding no
// #x9, #xA or #xD, a run of #x20 among them, is returned itself, with no
// allocation, and one holding each is returned as a new slice with each made
// #x20, the lexical itself left as it was.
func TestReplaceWhiteSpace(t *testing.T) {
	plain := []byte("a  b ")
	if got := replaceWhiteSpace(plain); &got[0] != &plain[0] || len(got) != len(plain) {
		t.Errorf("replaceWhiteSpace(%q) = %q, want the lexical itself", plain, got)
	}
	if allocs := testing.AllocsPerRun(100, func() { _ = replaceWhiteSpace(plain) }); allocs != 0 {
		t.Errorf("replaceWhiteSpace(%q): %v allocs/run, want 0", plain, allocs)
	}
	lexical := []byte("a\tb\nc\rd ")
	if got := replaceWhiteSpace(lexical); string(got) != "a b c d " || string(lexical) != "a\tb\nc\rd " {
		t.Errorf("replaceWhiteSpace = %q, the lexical now %q, want \"a b c d \" and the lexical unwritten", got, lexical)
	}
}

// The testing.AllocsPerRun figures of DecodeAtMost on atMostDocument, of
// DecodeRecord on recordDocument, of DecodeColonFree on colonFreeDocument, of
// DecodeSpaced on spacedDocument, of DecodeLinked on linkedDocument, of
// DecodeEntity on entityDocument and of AppendNotes on allocsNotes. Three of
// DecodeLinked's are its idTable's: two of its map and one of its refs.
const (
	atMostAllocs    = 38
	recordAllocs    = 102
	colonFreeAllocs = 36
	spacedAllocs    = 38
	linkedAllocs    = 93
	entityAllocs    = 57
	appendAllocs    = 5
)

// atMostDocument, recordDocument, colonFreeDocument and spacedDocument are the
// documents TestDecodeAllocs measures DecodeAtMost, DecodeRecord,
// DecodeColonFree and DecodeSpaced, and codec.Decode, on: an xs:token
// maxLength 3 whose content collapses, a record whose leaves each run their
// whiteSpace stage, a colonFree whose content collapses and then runs its
// three pattern stages, and a spaced whose content collapses to its member
// "a b"; and linkedDocument and entityDocument, documents declaring the
// unparsed entity a: a linked whose xs:IDREF child matches the second of its
// xs:ID children and whose xs:ENTITY attribute names a, and an entity naming
// a.
const (
	linkedDocument = `<!DOCTYPE linked [<!NOTATION n SYSTEM "n"><!ENTITY a SYSTEM "a.bin" NDATA n>]>` + linkedOpen + ` file="a"><id>b</id><id>a</id><ref>a</ref></linked>`
	entityDocument = `<!DOCTYPE entity [<!NOTATION n SYSTEM "n"><!ENTITY a SYSTEM "a.bin" NDATA n>]><entity xmlns="urn:texts"> a </entity>`

	atMostDocument    = `<atMost xmlns="urn:texts"> a  b </atMost>`
	recordDocument    = recordOpen + ` id=" ab " label="x&#9;y"><name> a  b </name><note>p&#9;q</note><code>abc</code><code>é</code></record>`
	colonFreeDocument = `<colonFree xmlns="urn:texts"> a </colonFree>`
	spacedDocument    = `<spaced xmlns="urn:texts"> a  b </spaced>`
)

// allocsNotes is the Notes TestAppendAllocs measures AppendNotes and
// codec.Append on.
var allocsNotes = Notes{Note: []string{"a  b", "é"}, By: byOf("x")}

// TestDecodeAllocs pins DecodeAtMost's allocations on atMostDocument at
// atMostAllocs, DecodeRecord's on recordDocument at recordAllocs,
// DecodeColonFree's on colonFreeDocument at colonFreeAllocs, which a pattern
// compiled per call would raise, and DecodeSpaced's on spacedDocument at
// spacedAllocs, DecodeLinked's on linkedDocument at linkedAllocs and
// DecodeEntity's on entityDocument at entityAllocs, each below
// codec.Decode's on the same document, the schema and backend built outside
// the measurement.
func TestDecodeAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	atMost, rec := []byte(atMostDocument), []byte(recordDocument)
	fast := testing.AllocsPerRun(1000, func() { _, _ = DecodeAtMost(atMost) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[AtMost](schema, backend, atMost) })
	if fast != atMostAllocs || fast >= runtime {
		t.Errorf("DecodeAtMost: %v allocs/run, want %d, below codec.Decode[AtMost]'s %v", fast, atMostAllocs, runtime)
	}
	t.Logf("%s: DecodeAtMost %v allocs/run, codec.Decode[AtMost] %v", atMostDocument, fast, runtime)
	fast = testing.AllocsPerRun(1000, func() { _, _ = DecodeRecord(rec) })
	runtime = testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Record](schema, backend, rec) })
	if fast != recordAllocs || fast >= runtime {
		t.Errorf("DecodeRecord: %v allocs/run, want %d, below codec.Decode[Record]'s %v", fast, recordAllocs, runtime)
	}
	t.Logf("%s: DecodeRecord %v allocs/run, codec.Decode[Record] %v", recordDocument, fast, runtime)
	colon := []byte(colonFreeDocument)
	fast = testing.AllocsPerRun(1000, func() { _, _ = DecodeColonFree(colon) })
	runtime = testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[ColonFree](schema, backend, colon) })
	if fast != colonFreeAllocs || fast >= runtime {
		t.Errorf("DecodeColonFree: %v allocs/run, want %d, below codec.Decode[ColonFree]'s %v", fast, colonFreeAllocs, runtime)
	}
	t.Logf("%s: DecodeColonFree %v allocs/run, codec.Decode[ColonFree] %v", colonFreeDocument, fast, runtime)
	spaced := []byte(spacedDocument)
	fast = testing.AllocsPerRun(1000, func() { _, _ = DecodeSpaced(spaced) })
	runtime = testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Spaced](schema, backend, spaced) })
	if fast != spacedAllocs || fast >= runtime {
		t.Errorf("DecodeSpaced: %v allocs/run, want %d, below codec.Decode[Spaced]'s %v", fast, spacedAllocs, runtime)
	}
	t.Logf("%s: DecodeSpaced %v allocs/run, codec.Decode[Spaced] %v", spacedDocument, fast, runtime)
	link := []byte(linkedDocument)
	fast = testing.AllocsPerRun(1000, func() { _, _ = DecodeLinked(link) })
	runtime = testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Linked](schema, backend, link) })
	if fast != linkedAllocs || fast >= runtime {
		t.Errorf("DecodeLinked: %v allocs/run, want %d, below codec.Decode[Linked]'s %v", fast, linkedAllocs, runtime)
	}
	t.Logf("%s: DecodeLinked %v allocs/run, codec.Decode[Linked] %v", linkedDocument, fast, runtime)
	ent := []byte(entityDocument)
	fast = testing.AllocsPerRun(1000, func() { _, _ = DecodeEntity(ent) })
	runtime = testing.AllocsPerRun(1000, func() { _, _ = codec.Decode[Entity](schema, backend, ent) })
	if fast != entityAllocs || fast >= runtime {
		t.Errorf("DecodeEntity: %v allocs/run, want %d, below codec.Decode[Entity]'s %v", fast, entityAllocs, runtime)
	}
	t.Logf("%s: DecodeEntity %v allocs/run, codec.Decode[Entity] %v", entityDocument, fast, runtime)
}

// TestAppendAllocs pins AppendNotes' allocations on allocsNotes, into a dst
// of capacity 4096, at appendAllocs, below codec.Append's on the same value
// and dst, the value and dst made and the schema and backend built outside
// the measurement.
func TestAppendAllocs(t *testing.T) {
	schema := parseSchema(t)
	backend := strict.New()
	dst := make([]byte, 0, 4096)
	fast := testing.AllocsPerRun(1000, func() { _, _ = AppendNotes(dst, allocsNotes) })
	runtime := testing.AllocsPerRun(1000, func() { _, _ = codec.Append(dst, schema, backend, notesName, allocsNotes) })
	if fast != appendAllocs || fast >= runtime {
		t.Errorf("AppendNotes: %v allocs/run, want %d, below codec.Append's %v", fast, appendAllocs, runtime)
	}
	t.Logf("notes %q by %q: AppendNotes %v allocs/run, codec.Append %v", allocsNotes.Note, *allocsNotes.By, fast, runtime)
}
