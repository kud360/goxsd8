package fixedlists

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/internal/deepequal"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// parseSchema parses this package's fixedlists.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("fixedlists.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:fixedlists, holds r,
// its start tag binding the prefixes f, to urn:fixedlists, and xsi, behind a DTD
// that declares one unparsed entity, q.
func document(local string, r row) []byte {
	return []byte(`<!DOCTYPE ` + local + ` [<!NOTATION n SYSTEM "n"><!ENTITY q SYSTEM "q" NDATA n>]><` + local + ` xmlns="urn:fixedlists" xmlns:f="urn:fixedlists" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" ` + r.attrs + `>` + r.content + `</` + local + `>`)
}

// The roots of a list of a leaf type.
var (
	// lnRows are ln's, a list of xs:int fixed 1 2.
	lnRows = []row{
		{``, ``, ""},
		{``, `<!--c-->`, ""},
		{``, `1 2`, ""},
		// Undecided where the lists are compared as lexicals.
		{``, "01\n 2 ", ""},
		// Decided where the lengths are not compared.
		{``, `1`, "cvc-elt"},
		{``, `1 2 3`, "cvc-elt"},
		{``, `2 1`, "cvc-elt"},
		{``, `x`, "cvc-type"},
		// Decided where an element of white space alone is supplied the constraint.
		{``, ` `, "cvc-elt"},
	}
	// lzRows are lz's, the same list fixed the empty string, and dzRows and tzRows
	// those of a list of xs:double and of xs:date so fixed.
	lzRows = []row{
		{``, ``, ""},
		{``, ` `, ""},
		{``, `1`, "cvc-elt"},
	}
	dzRows = []row{
		{``, ``, ""},
		{``, ` `, ""},
		{``, `NaN`, "cvc-elt"},
	}
	tzRows = []row{
		{``, ``, ""},
		{``, ` `, ""},
		{``, `2020-01-01`, "cvc-elt"},
	}
	// nanRows are nan's, a list of xs:double fixed NaN 0.
	nanRows = []row{
		{``, ``, ""},
		{``, `NaN 0`, ""},
		// Decided where each item is tested by equality or identity on its own.
		{``, `NaN -0`, "cvc-elt"},
		{``, `0 NaN`, "cvc-elt"},
	}
	// lbRows are lb's, a list of xs:boolean fixed 1 false.
	lbRows = []row{
		{``, ``, ""},
		{``, `true 0`, ""},
		{``, `1 1`, "cvc-elt"},
	}
	// dayRows are day's and items', a list of xs:date fixed 2020-01-01Z.
	dayRows = []row{
		{``, ``, ""},
		{``, `2020-01-01+00:00`, ""},
		{``, `2020-01-01`, "cvc-elt"},
		{``, `2020-01-02Z`, "cvc-elt"},
	}
	// dayEnumRows are dayEnum's, day's with an enumeration of 2020-01-01Z and
	// 2021-01-01Z ahead of the constraint. TestCause holds the first charged one to
	// the enumeration.
	dayEnumRows = []row{
		{``, ``, ""},
		{``, `2020-01-01-00:00`, ""},
		{``, `2022-01-01Z`, "cvc-type"},
		{``, `2021-01-01Z`, "cvc-elt"},
	}
	// dtdRows are dtd's, a list of xs:dayTimeDuration fixed P1D PT1S, and ymdRows
	// ymd's, of xs:yearMonthDuration fixed P1Y P1M.
	dtdRows = []row{
		{``, ``, ""},
		{``, `PT24H  PT1.0S`, ""},
		{``, `PT1S P1D`, "cvc-elt"},
		{``, `P1D`, "cvc-elt"},
	}
	ymdRows = []row{
		{``, ``, ""},
		{``, `P12M P1M`, ""},
		{``, `P1M P1Y`, "cvc-elt"},
	}
	// bigRows are big's, a list of xs:integer fixed 1 20000000000000000000, decRows
	// dec's, of xs:decimal fixed 1.50 2, hexRows hex's, of xs:hexBinary fixed 0a ff,
	// and toksRows toks', xs:NMTOKENS fixed " a  b ".
	bigRows = []row{
		{``, ``, ""},
		{``, `+1 020000000000000000000`, ""},
		{``, `1 20000000000000000001`, "cvc-elt"},
	}
	decRows = []row{
		{``, ``, ""},
		{``, `1.5 2.0`, ""},
		{``, `1.5 2.01`, "cvc-elt"},
	}
	hexRows = []row{
		{``, ``, ""},
		{``, `0A fF`, ""},
		{``, `0A FE`, "cvc-elt"},
	}
	toksRows = []row{
		{``, ``, ""},
		{``, `a b`, ""},
		{``, `b a`, "cvc-elt"},
		{``, ` `, "cvc-type"},
	}
	// facetedRows are faceted's, a list of xs:int of maxLength 2 and the pattern
	// [0-9 ]* fixed 1 2.
	facetedRows = []row{
		{``, ``, ""},
		{``, `01 02`, ""},
		{``, `+1 2`, "cvc-type"},
		{``, `1 2 3`, "cvc-type"},
		{``, `1`, "cvc-elt"},
	}
	// nilRows are nil's, ln's nillable.
	nilRows = []row{
		{``, ``, ""},
		{``, `01 2`, ""},
		{``, `1`, "cvc-elt"},
		{`xsi:nil="true"`, ``, "cvc-elt"},
	}
)

// The roots of a list of a union, each item of which selects its own member.
var (
	// luRows are lu's, a list of xs:int | xs:boolean fixed 1 true.
	luRows = []row{
		{``, ``, ""},
		{``, `01 true`, ""},
		// Decided where the lists are compared under one member, xs:boolean.
		{``, `1 1`, "cvc-elt"},
		// Decided where an item pair is compared under any member that reads both.
		{``, `01 1`, "cvc-elt"},
		// Decided where the lengths are not compared.
		{``, `1`, "cvc-elt"},
		{``, `1 true 1`, "cvc-elt"},
		{``, ` `, "cvc-elt"},
		{``, `true true`, "cvc-elt"},
		{``, `1 x`, "cvc-type"},
	}
	// uzRows are uz's, the same list fixed the empty string.
	uzRows = []row{
		{``, ``, ""},
		{``, ` `, ""},
		{``, `1`, "cvc-elt"},
	}
	// unanRows are unan's, a list of xs:double | xs:string fixed NaN 0.
	unanRows = []row{
		{``, ``, ""},
		{``, `NaN 0.0`, ""},
		// Decided where each item is tested by equality or identity on its own.
		{``, `NaN -0`, "cvc-elt"},
		{``, `NaN a`, "cvc-elt"},
	}
	// nanAtRows are nanAt's, a list of xs:double | xs:dateTime fixed NaN
	// 2020-01-01T12:00:00Z, whose NaN only an identical list has.
	nanAtRows = []row{
		{``, ``, ""},
		{``, `NaN 2020-01-01T12:00:00Z`, ""},
		{``, `NaN 2020-01-01T12:00:00+00:00`, ""},
		// Decided where an equal xs:dateTime is taken for an identical one.
		{``, `NaN 2020-01-01T13:00:00+01:00`, "cvc-elt"},
		{``, `NaN 2020-01-01T12:00:00`, "cvc-elt"},
	}
	// oneAtRows are oneAt's, the same list fixed 1 2020-01-01T12:00:00Z.
	oneAtRows = []row{
		{``, ``, ""},
		// Undecided where an equal xs:dateTime must be identical.
		{``, `1.0 2020-01-01T13:00:00+01:00`, ""},
		{``, `1.0 2020-01-01T13:00:00Z`, "cvc-elt"},
		{``, `1 2020-01-01T12:00:00`, "cvc-elt"},
	}
	// localRows are local's, the same list fixed NaN 2020-01-01T12:00:00, of no
	// timezoneOffset.
	localRows = []row{
		{``, ``, ""},
		{``, `NaN 2020-01-01T12:00:00.0`, ""},
		{``, `NaN 2020-01-01T12:00:00Z`, "cvc-elt"},
	}
	// midnightRows are midnight's, the same list fixed NaN 2020-01-02T00:00:00Z,
	// and timeRows time's, of xs:float | xs:time fixed NaN 00:00:00Z: two lexicals
	// of one instant and one timezoneOffset are of one value.
	midnightRows = []row{
		{``, ``, ""},
		{``, `NaN 2020-01-01T24:00:00Z`, ""},
		{``, `NaN 2020-01-01T23:00:00-01:00`, "cvc-elt"},
	}
	timeRows = []row{
		{``, ``, ""},
		{``, `NaN 24:00:00Z`, ""},
		{``, `NaN 01:00:00+01:00`, "cvc-elt"},
	}
	// besideRows are beside's, a list of xs:integer | xs:double fixed 0 NaN, whose 0
	// is identical to an xs:integer's 0 beside the NaN no list is equal to.
	besideRows = []row{
		{``, ``, ""},
		{``, `-0 NaN`, ""},
		{``, `0 0`, "cvc-elt"},
		{``, `0.0 NaN`, "cvc-elt"},
	}
	// sameRows are same's, a list of xs:int | xs:decimal fixed 1 2, two members of
	// one primitive.
	sameRows = []row{
		{``, ``, ""},
		// Undecided where an item's member must be the constraint's.
		{``, `1.0 2`, ""},
		{``, `1.5 2`, "cvc-elt"},
	}
	// wideRows are wide's, a list of xs:byte | xs:int fixed 300 1, whose 300 no
	// xs:byte is.
	wideRows = []row{
		{``, ``, ""},
		{``, `0300 01`, ""},
		{``, `1 300`, "cvc-elt"},
		{``, `44 1`, "cvc-elt"},
	}
	// everyRows are every's, whose items are each of another member.
	everyRows = []row{
		{``, ``, ""},
		{``, `+7 PT24H 0a x`, ""},
		{``, `7.0 P1D 0A x`, "cvc-elt"},
		{``, `8 P1D 0A x`, "cvc-elt"},
		{``, `7 P2D 0A x`, "cvc-elt"},
		{``, `7 P1D 0B x`, "cvc-elt"},
		{``, `7 P1D 0A y`, "cvc-elt"},
	}
	// eaRows are ea's, a list of xs:int | xs:string enumerating 1 a. TestCause
	// holds each charged row of an enumeration to cvc-enumeration-valid.
	eaRows = []row{
		// Undecided where the lists are compared as lexicals.
		{``, `01 a`, ""},
		{``, `1 1`, "cvc-type"},
		{``, `a 1`, "cvc-type"},
		// Decided where the lengths are not compared.
		{``, `1`, "cvc-type"},
		{``, ``, "cvc-type"},
	}
	// enRows are en's, unan's list enumerating NaN 0.
	enRows = []row{
		{``, `NaN 0`, ""},
		{``, `NaN -0`, "cvc-type"},
	}
	// euRows are eu's, lu's list enumerating 1 true, emRows em's, enumerating 1
	// true, the empty list and false, and efRows ef's, enumerating 0 and 1 true and
	// fixed 1 true.
	euRows = []row{
		{``, `01 true`, ""},
		{``, `1 1`, "cvc-type"},
		{``, `1 true 0`, "cvc-type"},
	}
	emRows = []row{
		{``, `1 true`, ""},
		{``, ``, ""},
		{``, `false`, ""},
		{``, `0`, "cvc-type"},
		{``, `1 false`, "cvc-type"},
	}
	efRows = []row{
		{``, ``, ""},
		{``, `01 true`, ""},
		{``, `1`, "cvc-type"},
		{``, `0`, "cvc-elt"},
	}
)

// The rows of the types with simple content.
var (
	snRows = []row{
		{``, ``, ""},
		{`k="x"`, `01 2`, ""},
		{``, `1`, "cvc-elt"},
		{``, ` `, "cvc-elt"},
		{``, `x`, "cvc-complex-type"},
	}
	// spRows are sp's, whose content has the pattern [0-9] [0-9] and enumerates 1
	// 2 and 3 4.
	spRows = []row{
		{``, ``, ""},
		{``, ` 1  2 `, ""},
		{``, `3 4`, "cvc-elt"},
		{``, `01 2`, "cvc-complex-type"},
		{``, `2 1`, "cvc-complex-type"},
	}
	suRows = []row{
		{``, ``, ""},
		{``, `01 true`, ""},
		{``, `1 1`, "cvc-elt"},
	}
	// tabRows are tab's, whose {type table} selects sp's type for k b and sn's for
	// any other.
	tabRows = []row{
		{``, ``, ""},
		{`k="b"`, ``, ""},
		{``, `01 2`, ""},
		{`k="b"`, `01 2`, "cvc-complex-type"},
		{`k="b"`, `3 4`, "cvc-elt"},
		{``, `1`, "cvc-elt"},
	}
)

// The rows of the types with a child of a fixed list.
var (
	rRows = []row{
		{``, ``, ""},
		{``, `<c/><c>01 2</c>`, ""},
		{``, `<u/><u>01 true</u>`, ""},
		{``, `<n/>`, ""},
		{``, `<n>01 2</n>`, ""},
		{``, `<ln/>`, ""},
		{``, `<c/><c>1</c>`, "cvc-elt"},
		{``, `<c> </c>`, "cvc-elt"},
		{``, `<u>1 1</u>`, "cvc-elt"},
		{``, `<n>1</n>`, "cvc-elt"},
		{``, `<n xsi:nil="true"/>`, "cvc-elt"},
		{``, `<ln>1</ln>`, "cvc-elt"},
	}
	// mRows are m's: c and a fixed 1 2, d fixed 3 and e under no constraint, of one
	// type. The charged ones are decided where one function maps the type's values
	// whatever their constraint.
	mRows = []row{
		{``, `<c/><d/><e/>`, ""},
		{`a="01 2"`, `<c>1 2</c><d>03</d><e>7</e>`, ""},
		{``, `<c>3</c>`, "cvc-elt"},
		{``, `<c/><d>1 2</d>`, "cvc-elt"},
		{`a="3"`, `<c/>`, "cvc-au"},
	}
	membersRows = []row{
		{``, `<km/><km>01 2</km>`, ""},
		{``, `<km>1</km>`, "cvc-elt"},
	}
	allRows = []row{
		{``, `<u>01 true</u><c/>`, ""},
		{``, `<c>01 2</c><u/>`, ""},
		{``, `<c>1</c>`, "cvc-elt"},
		{``, `<c/><u>1 1</u>`, "cvc-elt"},
	}
	altRows = []row{
		{``, `<c>01 2</c>`, ""},
		{``, `<s/><u/>`, ""},
		{``, `<c>2</c>`, "cvc-elt"},
		{``, `<s/><u>1</u>`, "cvc-elt"},
	}
	nestRows = []row{
		{``, `<n/><n a="01 true"><c/><s/></n>`, ""},
		{``, `<n><c>1</c></n>`, "cvc-elt"},
		{``, `<n><s>1</s></n>`, "cvc-elt"},
		{``, `<n a="1 1"/>`, "cvc-au"},
	}
)

// The uses. An attribute of no character holds the empty list, unlike an absent
// one, which is supplied the constraint's {lexical form}.
var (
	// uaRows are ua's, a list of xs:int fixed 1 2.
	uaRows = []row{
		{``, ``, ""},
		{`a="01  2"`, ``, ""},
		{`a="1"`, ``, "cvc-au"},
		{`a="2 1"`, ``, "cvc-au"},
		{`a="1 2 3"`, ``, "cvc-au"},
		{`a=""`, ``, "cvc-au"},
		{`a="x"`, ``, "cvc-attribute"},
	}
	// ueRows are ue's, the list fixed the empty string. The first is a nil field
	// where an empty {lexical form} is read as no constraint.
	ueRows = []row{
		{``, ``, ""},
		{`a=" "`, ``, ""},
		{`a="1"`, ``, "cvc-au"},
	}
	// uuRows are uu's, a list of xs:int | xs:boolean fixed 1 true.
	uuRows = []row{
		{``, ``, ""},
		{`a="01 true"`, ``, ""},
		{`a="1 1"`, ``, "cvc-au"},
		{`a="1"`, ``, "cvc-au"},
	}
	// ugRows are ug's, a ref to the declaration g, whose constraint is its own.
	ugRows = []row{
		{``, ``, ""},
		{`f:g="01 2"`, ``, ""},
		{`f:g="2 1"`, ``, "cvc-attribute"},
	}
)

// The rows of the identity roles.
var (
	// refsRows are refs', whose f is of xs:IDREFS fixed a b. The first charged one
	// is decided where a supplied list is not tabled.
	refsRows = []row{
		{`j="b"`, `<i>a</i><f/>`, ""},
		{`j="b"`, `<i>a</i><f>a b</f>`, ""},
		{`j="b"`, `<f/>`, "cvc-id"},
		{`j="b"`, `<i>a</i><f>b a</f>`, "cvc-elt"},
	}
	// idsRows are ids', whose p holds c of a list of xs:ID fixed a b, each binding
	// p, and whose q has a use of one fixed c d, binding q.
	idsRows = []row{
		{``, `<p><c/></p><q/>`, ""},
		{``, `<p><c/><c/></p>`, ""},
		{``, `<p><c/></p><p><c/></p>`, "cvc-id"},
		{``, `<q/><q/>`, "cvc-id"},
	}
	// rolesRows are roles', whose lists are of a union's items, an a of xs:int or
	// xs:ID in c, fixed 1 a, and e, of the members 1 a and 2, or of xs:int or
	// xs:IDREF in f, fixed 1 a, and r.
	rolesRows = []row{
		{``, `<p><c/><f/></p><q/>`, ""},
		{``, `<p><c>01 a</c><c/><e>1 a</e></p><p a="b" r="1 a"/>`, ""},
		{``, `<p><e>2</e></p><p><e>2</e></p>`, ""},
		{``, `<p a="a"><f>01 a</f></p>`, ""},
		{``, `<p><c>1 b</c></p>`, "cvc-elt"},
		{``, `<p><e>1 b</e></p>`, "cvc-type"},
		{``, `<q i="1 a"/>`, "cvc-au"},
		// Each decided where the items of a fixed or an enumerated list of a union
		// are read as of no role.
		{``, `<p><c/></p><p><c/></p>`, "cvc-id"},
		{``, `<p><e>1 a</e></p><p a="a"/>`, "cvc-id"},
		{``, `<p><f/></p>`, "cvc-id"},
		{``, `<q/><q/>`, "cvc-id"},
	}
	// entRows are ent's, a list of xs:int | xs:ENTITY fixed 1 q, and enpRows
	// enp's, fixed 1 p, which names no entity. The second of enpRows is decided
	// where a supplied list's items are not tested.
	entRows = []row{
		{``, ``, ""},
		{``, `01 q`, ""},
		{``, `1 1`, "cvc-elt"},
	}
	enpRows = []row{
		{``, `1 1`, "cvc-elt"},
		{``, ``, "cvc-type"},
		{``, `1 p`, "cvc-type"},
	}
	// eenRows are een's, of the members 1 q and 1 p. The last is decided where an
	// enumerated list's items are not tested.
	eenRows = []row{
		{``, `01 q`, ""},
		{``, `1 p`, "cvc-type"},
	}
)

// The rows of the wildcards.
var (
	// wRows are w's, whose {attribute wildcard} has the matches g, gu, gi and
	// gr, the last two fixed 1 a, a an xs:ID value of gi, binding w, and an
	// xs:IDREF value of gr.
	wRows = []row{
		{`f:g="01 2"`, ``, ""},
		{`f:gu="01 true"`, ``, ""},
		{`f:g="2 1"`, ``, "cvc-attribute"},
		{`f:gu="1 1"`, ``, "cvc-attribute"},
		{`f:gu="1"`, ``, "cvc-attribute"},
		{`f:gi="1 a" f:gr="01 a"`, ``, ""},
		{`f:gi="1 a" f:gr="2 a"`, ``, "cvc-attribute"},
		{`f:gr="1 a"`, ``, "cvc-id"},
	}
	// anyRows are any's, whose strict wildcard's match is an element of a list of
	// no {value constraint}, and anyHeld those codec.Decode decodes of df, a list
	// with a default, and fx, one fixed 1 2.
	anyRows = []row{
		{``, `<match>1 2</match>`, ""},
		{``, `<fx>3</fx>`, "cvc-elt"},
	}
	anyHeld = []row{
		{``, `<df/>`, ""},
		{``, `<df>3</df>`, ""},
		{``, `<fx>01 2</fx>`, ""},
	}
	// rawRows are raw's, an element of xs:anyType itself, in which g, gu, gi and gr
	// govern an attribute at any depth, and rawHeld one codec.Decode decodes of fx, no
	// wildcard's match.
	rawRows = []row{
		{`f:g="01 2"`, `<x f:gu="01 true"/>`, ""},
		{``, `<x f:g="2 1"/>`, "cvc-attribute"},
		{``, `<x><x f:gu="1 1"/></x>`, "cvc-attribute"},
		{``, `<x f:gi="1 a"/><x f:gr="1 a"/>`, ""},
		{``, `<x f:gi="1 a"/><x f:gi="1 a"/>`, "cvc-id"},
	}
	rawHeld = []row{
		{``, `<fx>01 2</fx>`, ""},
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
// reach, one value of each variant in basic-member order.
var options = []codec.Option{
	codec.WithBranches[U](UInt(0), UBoolean(false)),
	codec.WithBranches[DS](DSDouble(0), DSString("")),
	codec.WithBranches[DT](DTDouble(0), DTDateTime{}),
	codec.WithBranches[FT](FTFloat(0), FTTime{}),
	codec.WithBranches[ID](IDInt(0), IDDecimal{}),
	codec.WithBranches[BI](BIByte(0), BIInt(0)),
	codec.WithBranches[IS](ISInt(0), ISString("")),
	codec.WithBranches[RI](RIInt(0), RIID("")),
	codec.WithBranches[RR](RRInt(0), RRIDREF("")),
	codec.WithBranches[RE](REInt(0), REENTITY("")),
	codec.WithBranches[MX](MXInteger{}, MXDuration{}, MXDayTimeDuration{}, MXHexBinary(nil), MXString("")),
	codec.WithBranches[BesideUnion](BesideUnionInteger{}, BesideUnionDouble(0)),
	codec.WithBranches[Tab](TabCP{}, TabCN{}),
	codec.WithBranches[KSubstitutionGroup](KSubstitutionGroupKm{}),
	codec.WithBranches[Alt](AltC{}, AltSequence{}),
}

// entry is one declaration's entry under test: the local name of its document
// element; its rows; held, the documents codec.Decode decodes and the entry
// leaves undecided; and check, which holds the entry's answer on doc to
// codec.Decode's, both arms of the entry contract package codegen's doc states
// under "The Emitter seam", its values compared by deepequal.Equal, a NaN equal to
// a NaN and a -0 not to a 0, and returns whether it decides doc and codec.Decode's
// outcome.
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
		if cerr != nil || !deepequal.Equal(got, *want) {
			t.Errorf("%q: the entry of %T decides %+v, codec.Decode gives (%+v, %v)", doc, got, got, want, cerr)
		}
		return true, codecOutcome(cerr)
	}}
}

// entries are the entries of fixedlists.xsd's declarations but km's, df's, fx's and
// match's, the roots with no wildcard and no attribute first.
var entries = []entry{
	entryOf("ln", DecodeLn, lnRows),
	entryOf("lz", DecodeLz, lzRows),
	entryOf("nan", DecodeNan, nanRows),
	entryOf("dz", DecodeDz, dzRows),
	entryOf("lb", DecodeLb, lbRows),
	entryOf("day", DecodeDay, dayRows),
	entryOf("items", DecodeItems, dayRows),
	entryOf("tz", DecodeTz, tzRows),
	entryOf("dayEnum", DecodeDayEnum, dayEnumRows),
	entryOf("dtd", DecodeDtd, dtdRows),
	entryOf("ymd", DecodeYmd, ymdRows),
	entryOf("big", DecodeBig, bigRows),
	entryOf("dec", DecodeDec, decRows),
	entryOf("hex", DecodeHex, hexRows),
	entryOf("toks", DecodeToks, toksRows),
	entryOf("faceted", DecodeFaceted, facetedRows),
	entryOf("lu", DecodeLu, luRows),
	entryOf("uz", DecodeUz, uzRows),
	entryOf("unan", DecodeUnan, unanRows),
	entryOf("nanAt", DecodeNanAt, nanAtRows),
	entryOf("oneAt", DecodeOneAt, oneAtRows),
	entryOf("local", DecodeLocal, localRows),
	entryOf("midnight", DecodeMidnight, midnightRows),
	entryOf("time", DecodeTime2, timeRows),
	entryOf("beside", DecodeBeside, besideRows),
	entryOf("same", DecodeSame, sameRows),
	entryOf("wide", DecodeWide, wideRows),
	entryOf("every", DecodeEvery, everyRows),
	entryOf("ea", DecodeEa, eaRows),
	entryOf("en", DecodeEn, enRows),
	entryOf("eu", DecodeEu, euRows),
	entryOf("em", DecodeEm, emRows),
	entryOf("ef", DecodeEf, efRows),
	entryOf("ent", DecodeEnt, entRows),
	entryOf("enp", DecodeEnp, enpRows),
	entryOf("een", DecodeEen, eenRows),
	entryOf("nil", DecodeNil, nilRows),
	entryOf("sn", DecodeSn, snRows),
	entryOf("sp", DecodeSp, spRows),
	entryOf("su", DecodeSu, suRows),
	entryOf("tab", DecodeTab, tabRows),
	entryOf("r", DecodeR, rRows),
	entryOf("m", DecodeM, mRows),
	entryOf("members", DecodeMembers, membersRows),
	entryOf("all", DecodeAll, allRows),
	entryOf("alt", DecodeAlt, altRows),
	entryOf("nest", DecodeNest, nestRows),
	entryOf("ua", DecodeUa, uaRows),
	entryOf("ue", DecodeUe, ueRows),
	entryOf("uu", DecodeUu, uuRows),
	entryOf("ug", DecodeUg, ugRows),
	entryOf("refs", DecodeRefs, refsRows),
	entryOf("ids", DecodeIds, idsRows),
	entryOf("roles", DecodeRoles, rolesRows),
	entryOf("w", DecodeW, wRows),
	entryOf("any", DecodeAny, anyRows, anyHeld...),
	entryOf("raw", DecodeRaw, rawRows, rawHeld...),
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

// TestDecodeLexicals holds each entry of a list root ahead of nil's to
// codec.Decode over the character content of every such entry's rows and of a few
// lexicals more: none decides a document codec.Decode charges, or to another
// value, or leaves undecided one codec.Decode decodes.
func TestDecodeLexicals(t *testing.T) {
	schema := parseSchema(t)
	simple := entries[:slices.IndexFunc(entries, func(e entry) bool { return e.local == "nil" })]
	lexicals := []string{`-0 NaN`, `NaN NaN`, `0 0`, `1 +2`, `1.0 2.0`, `1 2.5`, `300 1`, `true`, `2020-01-01T00:00:00Z`, `7 P1M 0A x`, `1&#160;2`, `1&#13;2`}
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

// causeOf is the decode of T alone, as TestCause reads codec.Decode's error.
func causeOf[T any](schema *xsd.Schema, doc []byte) error {
	_, err := codec.Decode[T](schema, strict.New(), doc, options...)
	return err
}

// TestCause pins the rule each cvc-type row of dayEnum and of ea to ef fails: the
// list's own enumeration, whose violation codec.Decode's cvc-type one wraps, and
// which no other row does.
func TestCause(t *testing.T) {
	schema := parseSchema(t)
	for _, tc := range []struct {
		local  string
		rows   []row
		decode func(schema *xsd.Schema, doc []byte) error
	}{
		{"dayEnum", dayEnumRows, causeOf[DayEnum]},
		{"ea", eaRows, causeOf[Ea]},
		{"en", enRows, causeOf[En]},
		{"eu", euRows, causeOf[Eu]},
		{"em", emRows, causeOf[Em]},
		{"ef", efRows, causeOf[Ef]},
	} {
		for _, row := range tc.rows {
			doc := document(tc.local, row)
			err := tc.decode(schema, doc)
			if charged := err != nil && strings.Contains(err.Error(), "[cvc-enumeration-valid]"); charged != (row.codec == "cvc-type") {
				t.Errorf("%q: codec.Decode errs %v, want [cvc-enumeration-valid] where its outcome is cvc-type", doc, err)
			}
		}
	}
}

// TestRules pins the rule each decode function of a list charges its row under,
// which no DecodeN returns: the one codec.Decode's outcome is of, the constraint's
// owner's, and the enumeration ahead of the constraint.
func TestRules(t *testing.T) {
	for _, tc := range []struct {
		name, lexical string
		decode        func(lexical []byte) error
		want          xsderr.Rule
	}{
		{"decodeLn", "1", errOf(decodeLn), "cvc-elt"},
		{"decodeLu", "1 1", errOf(decodeLu), "cvc-elt"},
		{"decodeMA", "1", errOf(decodeMA), "cvc-au"},
		{"decodeUgG", "1", errOf(decodeUgG), "cvc-attribute"},
		{"decodeDayEnum", "2022-01-01Z", errOf(decodeDayEnum), "cvc-enumeration-valid"},
		{"decodeDayEnum", "2021-01-01Z", errOf(decodeDayEnum), "cvc-elt"},
		{"decodeEf", "1", errOf(decodeEf), "cvc-enumeration-valid"},
		{"decodeEf", "0", errOf(decodeEf), "cvc-elt"},
	} {
		if got, _ := xsderr.RuleOf(tc.decode([]byte(tc.lexical))); got != tc.want {
			t.Errorf("%s(%q) charges %q, want %q", tc.name, tc.lexical, got, tc.want)
		}
	}
}

// errOf is decode without its value.
func errOf[T any](decode func([]byte) (T, error)) func([]byte) error {
	return func(lexical []byte) error {
		_, err := decode(lexical)
		return err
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
