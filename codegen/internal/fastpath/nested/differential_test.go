package nested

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

// parseSchema parses this package's nested.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("nested.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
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

// document is the document whose element, local in urn:nested, holds
// content, binding the prefix xsi.
func document(local, content string) []byte {
	return []byte(`<` + local + ` xmlns="urn:nested" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">` + content + `</` + local + `>`)
}

// rootRows are root's contents, complexTest simpleTest, both <element ref>
// particles, complexTest's comp_foo an xs:unsignedShort of maxInclusive 100.
// Each guard row's comment names the mutation of the committed
// xsd_fast_gen.go it fails under.
var rootRows = []contentRow{
	// Skipping the nested decode, the complexTest case admitting the child as
	// a leaf's and reading on, leaves it undecided.
	{`<complexTest><comp_foo>7</comp_foo></complexTest><simpleTest>9</simpleTest>`, ""},
	{"\n <complexTest>\n  <comp_foo> 100 </comp_foo>\n </complexTest>\n <simpleTest>0</simpleTest>\n", ""},
	// xsi:schemaLocation on the nested child, which admitted admits at every
	// depth.
	{`<complexTest xsi:schemaLocation="urn:nested nested.xsd"><comp_foo>7</comp_foo></complexTest><simpleTest>9</simpleTest>`, ""},
	// The nested leaf breaking its facet, cvc-maxInclusive-valid, which codec
	// charges under cvc-type clause 3.1.3 first: mapping comp_foo in
	// decodeComplexTest by parseComplexTest, the Emitter's function alone, in
	// place of its staged decodeComplexTestCompFoo, decides it.
	{`<complexTest><comp_foo>101</comp_foo></complexTest><simpleTest>9</simpleTest>`, "cvc-type"},
	// The nested child missing (cvc-complex-content in complexfooType's
	// sequence): dropping decodeComplexTest's completeness test decides it.
	{`<complexTest/><simpleTest>9</simpleTest>`, "cvc-complex-content"},
	// The two refs swapped: reading root's sequence as an all group, each
	// particle index test true and the completeness test dropped, decides
	// it.
	{`<simpleTest>9</simpleTest><complexTest><comp_foo>7</comp_foo></complexTest>`, "cvc-complex-content"},
	// Character data in the nested child (cvc-complex-type clause 1.3):
	// dropping decodeComplexTest's whiteSpaceOnly test decides it.
	{`<complexTest>x<comp_foo>7</comp_foo></complexTest><simpleTest>9</simpleTest>`, "cvc-complex-type"},
	{`<complexTest><comp_foo>7</comp_foo><comp_foo>8</comp_foo></complexTest><simpleTest>9</simpleTest>`, "cvc-complex-content"},
	{`<complexTest><comp_foo><x/></comp_foo></complexTest><simpleTest>9</simpleTest>`, "cvc-type"},
	{`<complexTest k="1"><comp_foo>7</comp_foo></complexTest><simpleTest>9</simpleTest>`, "cvc-complex-type"},
	{`<complexTest xsi:nil="true"/><simpleTest>9</simpleTest>`, "cvc-elt"},
	{`<complexTest><comp_foo>7</comp_foo></complexTest><simpleTest>70000</simpleTest>`, "cvc-type"},
	{`<complexTest><comp_foo>7</comp_foo></complexTest>`, "cvc-complex-content"},
	{`<complexTest><comp_foo>7</comp_foo></complexTest><simpleTest>9</simpleTest><complexTest/>`, "cvc-complex-content"},
}

// rootValid and rootInvalid are rootRows' valid and invalid contents.
const rootValid, rootInvalid = 3, 11

// pairsRows are pairs' contents, first? rest+ simpleTest?, first and rest of
// the named type pair, a{1,1} b?, with the required attribute use k of
// xs:boolean.
var pairsRows = []contentRow{
	{`<rest k="true"><a>1</a></rest>`, ""},
	{`<first k="0"><a>1</a><b>x</b></first><rest k="1"><a>2</a></rest><rest k=" false "><a>3</a><b/></rest><simpleTest>5</simpleTest>`, ""},
	{`<rest k="true"><a>-1</a></rest><simpleTest>5</simpleTest>`, ""},
	{`<first k="true"><a>1</a></first>`, "cvc-complex-content"},
	// k absent on a nested child (cvc-complex-type clause 3): reading k in
	// decodePair as optional, with no presence test, decides it.
	{`<rest><a>1</a></rest>`, "cvc-complex-type"},
	{`<rest k="yes"><a>1</a></rest>`, "cvc-attribute"},
	{`<rest k="true"><b/><a>1</a></rest>`, "cvc-complex-content"},
	{`<rest k="true"><a>x</a></rest>`, "cvc-type"},
	{`<simpleTest>5</simpleTest><rest k="true"><a>1</a></rest>`, "cvc-complex-content"},
	{`<rest k="true" xsi:type="n:pair" xmlns:n="urn:nested"><a>1</a></rest>`, "decline"},
}

// pairsValid and pairsInvalid are pairsRows' valid and invalid contents.
const pairsValid, pairsInvalid = 3, 7

// headsRows are heads' contents, head+, each a ref to head, of xs:int, whose
// {disallowed substitutions} holds substitution, so its group's member m
// substitutes for it nowhere (cos-equiv-derived-ok-rec clause 2.1).
var headsRows = []contentRow{
	{`<head>1</head>`, ""},
	{`<head>1</head><head> -2 </head>`, ""},
	// m in head's place: admitting the names of head's whole substitution
	// group, the block unread, decides it.
	{`<m>1</m>`, "cvc-complex-content"},
	{`<head>1</head><m>2</m>`, "cvc-complex-content"},
	{`<head>x</head>`, "cvc-type"},
	{``, "cvc-complex-content"},
}

// headsValid and headsInvalid are headsRows' valid and invalid contents.
const headsValid, headsInvalid = 2, 4

// regexesRows are regexes' contents, elem+ req? mark? flag?, each a child of
// empty content (cvc-complex-type clause 1.1, reached through cvc-elt clause
// 5.2.1 and cvc-type clause 3.2): elem of msData/regex/p11.xsd's Regex, its
// optional use att an xs:string enumeration {1, 2, 3} restricted by the
// pattern [13]; req of Req, its use k required; mark, an <element ref> to a
// top-level declaration, its optional use n of xs:int; and flag of Flag, with
// no attribute use, the struct{} type. Each guard row's comment names the
// mutation of the committed xsd_fast_gen.go it fails under.
var regexesRows = []contentRow{
	// att present: dropping decodeRegex's v.Att assignment decides this row
	// and the third to values codec.Decode's differ from.
	{`<elem att="1"/>`, ""},
	// att absent: reading att in decodeRegex as required, with a presence
	// test, leaves this row undecided, and the third to sixth.
	{`<elem/>`, ""},
	{`<elem att="3"></elem><elem/><req k="x"/><mark n=" 5 "/><flag/>`, ""},
	// A regression row, not a guard: the Reader reports a comment and a
	// processing instruction as no token, so no mutation of decodeRegex's
	// tests of what elem holds fails it.
	{`<elem><!-- c --><?pi x?></elem>`, ""},
	// An empty CDATA section, which the Reader reports as character data of
	// length zero and which is no character information item: undeciding
	// every character data in decodeRegex leaves it undecided.
	{`<elem><![CDATA[]]></elem>`, ""},
	{`<elem/><mark/><flag></flag>`, ""},
	// att breaking its pattern facet, which codec charges under cvc-attribute
	// (via cvc-pattern-valid): mapping att in decodeRegex by parsePair2, the
	// Emitter's function alone, in place of its staged decodeRegexAtt,
	// decides it.
	{`<elem att="2"/>`, "cvc-attribute"},
	{`<elem/><mark n="x"/>`, "cvc-attribute"},
	// k absent (cvc-complex-type clause 3): dropping decodeReq's presence
	// test decides it.
	{`<elem/><req/>`, "cvc-complex-type"},
	// An undeclared attribute (clause 2.2.1): admitting elem with a use of
	// x's name in DecodeRegexes decides it.
	{`<elem x="1"/>`, "cvc-complex-type"},
	// An element in the child (clause 1.1): ignoring a start tag in
	// decodeRegex, in place of returning ok false, decides it.
	{`<elem><a/></elem>`, "cvc-complex-type"},
	// White space alone, which clause 1.1 rejects as any character data and
	// an element-only child's clause 1.3 admits: testing it in decodeRegex
	// by whiteSpaceOnly decides the first two, and rendering every
	// nestedEmpty's decode function as a nestedContent's of no particle,
	// through childSwitch, decides all three.
	{`<elem> </elem>`, "cvc-complex-type"},
	{"<elem>\n</elem>", "cvc-complex-type"},
	{`<elem/><flag> </flag>`, "cvc-complex-type"},
	// Character data (clause 1.1): dropping decodeRegex's character data
	// test decides it and the first two white-space rows above.
	{`<elem>x</elem>`, "cvc-complex-type"},
	{`<elem xsi:nil="true"/>`, "cvc-elt"},
	{`<elem xsi:type="n:Regex" xmlns:n="urn:nested"/>`, "decline"},
	{`<req k="x"/>`, "cvc-complex-content"},
}

// regexesValid and regexesInvalid are regexesRows' valid and invalid
// contents.
const regexesValid, regexesInvalid = 6, 12

// opensRows are opens' contents, open+ seq? held?, each a child of a nested
// type with a skip {attribute wildcard} (cvc-complex-type clause 2.2, cvc-wildcard):
// open of Open, of empty content, its optional use k of xs:int, its wildcard
// of ##local and urn:other; seq of OpenSeq, a{1,1}, its wildcard of ##other;
// and held of OpenHeld, (a)+, held in its Sequence field, its wildcard of
// ##any. Each guard row's comment names the mutation of the committed
// xsd_fast_gen.go it fails under.
var opensRows = []contentRow{
	// Attributes the wildcard admits, held in document order: dropping the
	// wildcard cases of decodeOpen, decodeOpenSeq and decodeOpenHeld, whose
	// attribute switches then pass over every attribute no use claims, decides
	// these four rows to values codec.Decode's differ from, and the sixth to
	// eighth; admitting open, seq and held in DecodeOpens by admitted with
	// their uses' names, in place of their expanded names alone, leaves these
	// four undecided.
	{`<open o:x="1" xmlns:o="urn:other"/>`, ""},
	{`<open x="1" o:y="2" xmlns:o="urn:other"/>`, ""},
	// k, which the wildcard admits too, is its use's (cvc-complex-type clause
	// 2.1; the attribute use takes precedence): dropping decodeOpen's case of
	// k decides this row to a value codec.Decode's differs from, and the fifth.
	{`<open k="5" x="1"/>`, ""},
	{`<open/><seq o:z="1" xmlns:o="urn:other"><a>1</a></seq><held x="2" o:z="3" xmlns:o="urn:other"><a>1</a><a>2</a></held>`, ""},
	{`<open k="x"/>`, "cvc-attribute"},
	// An attribute outside the {namespace constraint} (clause 2.2.2,
	// cvc-wildcard-namespace): dropping the namespace tests of decodeOpen's
	// and decodeOpenSeq's wildcard cases decides these two.
	{`<open n:x="1" xmlns:n="urn:nested"/>`, "cvc-complex-type"},
	{`<open/><seq x="1"><a>1</a></seq>`, "cvc-complex-type"},
	{`<open xsi:type="n:Open" xmlns:n="urn:nested"/>`, "decline"},
	{`<open/><held><a>x</a></held>`, "cvc-type"},
}

// opensValid and opensInvalid are opensRows' valid and invalid contents.
const opensValid, opensInvalid = 4, 5

// picksRows are picks' contents, pick? maybe? tagged? reps? raw? many*, each
// a child of a nested type whose content particle's term is a choice
// (cvc-accept case 3, §3.8.4.1.2 Choices): pick and many of Pick, a choice of
// a, an xs:int, and b, an xs:string, held bare as Pick's sealed interface;
// maybe of Maybe, the same choice at {min occurs} 0, of a and b, an
// xs:boolean; tagged of Tagged, Pick's choice with a required use k of
// xs:boolean; reps of Reps, Maybe's choice at {max occurs} unbounded; and raw
// of Raw, a choice of r, of xs:anyType itself, and a. Each guard row's
// comment names the mutation of the committed xsd_fast_gen.go it fails under.
var picksRows = []contentRow{
	{``, ""},
	// pick's sealed interface, held bare: storing the address &s in
	// DecodePicks' pick case, as a pointer field's, stops the package
	// compiling.
	{`<pick><a>1</a></pick>`, ""},
	{`<pick><b>x</b></pick>`, ""},
	// maybe present and holding no alternative, its choice emptiable
	// (cos-choice-range): testing particle == -1 after decodeMaybe's loop, as
	// a choice that is not emptiable is tested, leaves it undecided.
	{`<maybe/>`, ""},
	{`<maybe><b>true</b></maybe>`, ""},
	{`<tagged k="1"><a>2</a></tagged>`, ""},
	{`<tagged k="false"><b>y</b></tagged>`, ""},
	{`<reps/>`, ""},
	// One occurrence per child (cvc-accept clause 3): dropping the store of
	// the previous occurrence's branch value from decodeReps' a case decides
	// it to a value codec.Decode's differs from.
	{`<reps><a>1</a><b>0</b><a>3</a></reps>`, ""},
	{`<raw><r x="1"><q/></r></raw>`, ""},
	{`<raw><a>4</a></raw>`, ""},
	{`<many><a>1</a></many><many><b>z</b></many>`, ""},
	{`<pick><a>1</a></pick><maybe><a>2</a></maybe><tagged k="0"><b/></tagged><reps><b>1</b></reps><raw><a>5</a></raw><many><a>6</a></many>`, ""},
	// No alternative of a choice none of whose alternatives is emptiable:
	// dropping decodePick's particle == -1 test after the loop decides it.
	{`<pick/>`, "cvc-complex-content"},
	// Two alternatives' children (cvc-accept clause 3, n 1): testing b's
	// start case in decodePick true in place of particle == -1 decides it.
	{`<pick><a>1</a><b>x</b></pick>`, "cvc-complex-content"},
	{`<pick><a>1</a><a>2</a></pick>`, "cvc-complex-content"},
	{`<pick><c/></pick>`, "cvc-complex-content"},
	// Character data in the nested child (cvc-complex-type clause 1.3):
	// dropping decodePick's whiteSpaceOnly test decides it.
	{`<pick>x<a>1</a></pick>`, "cvc-complex-type"},
	{`<pick><a>x</a></pick>`, "cvc-type"},
	{`<pick><a>1</a></pick><pick><a>1</a></pick>`, "cvc-complex-content"},
	{`<maybe><a>1</a><b>true</b></maybe>`, "cvc-complex-content"},
	// k absent (cvc-complex-type clause 3): dropping decodeTagged's presence
	// test decides it.
	{`<tagged><a>1</a></tagged>`, "cvc-complex-type"},
	{`<tagged k="1"/>`, "cvc-complex-content"},
	{`<reps><b>maybe</b></reps>`, "cvc-type"},
	{`<raw/>`, "cvc-complex-content"},
	{`<pick k="1"><a>1</a></pick>`, "cvc-complex-type"},
}

// picksValid and picksInvalid are picksRows' valid and invalid contents.
const picksValid, picksInvalid = 13, 13

// altsRows are alts' contents, pick | maybe, a choice whose alternatives are
// of the nested types Pick and Maybe, picksRows' choice types, each held in
// its branch struct.
var altsRows = []contentRow{
	{`<pick><a>1</a></pick>`, ""},
	{`<maybe/>`, ""},
	{`<maybe><b>1</b></maybe>`, ""},
	{``, "cvc-complex-content"},
	{`<pick/>`, "cvc-complex-content"},
	{`<pick><a>1</a></pick><maybe/>`, "cvc-complex-content"},
}

// altsValid and altsInvalid are altsRows' valid and invalid contents.
const altsValid, altsInvalid = 3, 3

// slotsRows are slots' contents, c (pick | maybe), c an xs:int and the
// choice altsRows' choice, occurring once.
var slotsRows = []contentRow{
	{`<c>1</c><pick><b>x</b></pick>`, ""},
	{`<c>1</c><maybe/>`, ""},
	{`<c>1</c>`, "cvc-complex-content"},
	{`<c>1</c><pick/>`, "cvc-complex-content"},
	{`<pick><a>1</a></pick>`, "cvc-complex-content"},
}

// slotsValid and slotsInvalid are slotsRows' valid and invalid contents.
const slotsValid, slotsInvalid = 2, 3

// deepsRows are deeps' contents, host? opt? reps? alt?, each a child of a
// nested type whose own particles are of nested types, whose errors
// cvc-assess-elt clause 3.1 finds as it finds a child's. host is of Host: one
// {1,1} and more {0,1} of pair, open* of Open, mark? by <element ref>, held?
// of OpenHeld and pick? of Pick; opt of HostOpt and reps of HostReps, (n
// in?) with in {0,1} of pair, the first {0,1} and held as *S, the second +
// and held as []S; and alt of HostAlt, a choice of in of pair, open of Open,
// maybe of Maybe and raw of Raw. Each guard row's comment names the mutation of the
// committed xsd_fast_gen.go it fails under. The entry itself is what the rows
// pin first: with nesting one level deep there is no DecodeDeeps.
var deepsRows = []contentRow{
	{``, ""},
	// more absent, its {min occurs} 0 (cvc-accept clause 2.1): reading more in
	// decodeHost as pair{1,1} leaves it undecided.
	{`<host><one k="1"><a>1</a></one></host>`, ""},
	// Each particle of Host present: dropping v.More's store from decodeHost
	// decides it to a value codec.Decode's differs from.
	{`<host><one k="1"><a>1</a><b>x</b></one><more k="0"><a>2</a></more><open x="1"/><open k="5"/><mark n="3"/><held z="1"><a>1</a><a>2</a></held><pick><b>y</b></pick></host>`, ""},
	{"<host>\n <one k=\"1\">\n  <a>1</a>\n </one>\n</host>", ""},
	// The held sequence absent, and present with in absent, its {min occurs} 0.
	{`<opt/>`, ""},
	{`<opt><n>1</n></opt>`, ""},
	{`<opt><n>1</n><in k="1"><a>2</a></in></opt>`, ""},
	// in in the first and the last of three occurrences: dropping the reset
	// of occurrence from decodeHostReps decides it to a value codec.Decode's
	// differs from.
	{`<reps><n>1</n><in k="1"><a>2</a></in><n>3</n><n>4</n><in k="0"><a>5</a><b/></in></reps>`, ""},
	{`<reps><n>1</n></reps>`, ""},
	{`<alt><in k="1"><a>2</a></in></alt>`, ""},
	// The empty alternative's {attribute wildcard}: admitting open in
	// decodeHostAlt by admitted with its use's name, in place of its expanded
	// name alone, leaves it undecided.
	{`<alt><open x="1"/></alt>`, ""},
	{`<alt><maybe/></alt>`, ""},
	{`<alt><raw><r x="1">t<q/></r></raw></alt>`, ""},
	{`<host><one k="1"><a>1</a></one></host><opt/><reps><n>1</n></reps><alt><open/></alt>`, ""},
	// one absent, its {min occurs} 1 (cvc-accept clause 2.1): dropping
	// decodeHost's completeness test decides it.
	{`<host/>`, "cvc-complex-content"},
	{`<host><more k="1"><a>1</a></more></host>`, "cvc-complex-content"},
	{`<host><one k="1"><a>x</a></one></host>`, "cvc-type"},
	{`<host><one><a>1</a></one></host>`, "cvc-complex-type"},
	{`<host><one k="1"/></host>`, "cvc-complex-content"},
	{`<host><one k="1">x<a>1</a></one></host>`, "cvc-complex-type"},
	{`<host><one k="1" x="1"><a>1</a></one></host>`, "cvc-complex-type"},
	{`<host><one k="1" xsi:nil="true"/></host>`, "cvc-elt"},
	{`<host><one k="1" xsi:type="n:pair" xmlns:n="urn:nested"><a>1</a></one></host>`, "decline"},
	{`<host><one k="1"><a>1</a></one><open> </open></host>`, "cvc-complex-type"},
	{`<host><one k="1"><a>1</a></one><open n:x="1" xmlns:n="urn:nested"/></host>`, "cvc-complex-type"},
	{`<host><one k="1"><a>1</a></one><pick/></host>`, "cvc-complex-content"},
	{`<opt><n>1</n><in k="1"><b/></in></opt>`, "cvc-complex-content"},
	{`<opt><n>1</n><n>2</n></opt>`, "cvc-complex-content"},
	{`<reps><n>1</n><in k="1"><a>2</a></in><n>3</n><in k="1"/></reps>`, "cvc-complex-content"},
	{`<alt><in k="1"><a>x</a></in></alt>`, "cvc-type"},
	{`<alt><open n:x="1" xmlns:n="urn:nested"/></alt>`, "cvc-complex-type"},
	{`<alt><in k="1"><a>1</a></in><open/></alt>`, "cvc-complex-content"},
}

// deepsValid and deepsInvalid are deepsRows' valid and invalid contents.
const deepsValid, deepsInvalid = 14, 18

// anonsRows are anons' contents, seq? bare? either? few? outer* alt?, each an
// inline declaration of an anonymous complex type, in an anonymous one, whose
// local validity cvc-complex-type decides as it decides a named type's: seq of
// a{1,1} b?; bare of empty content with the required attribute use k; either
// of the choice a | b, held bare as its sealed interface; few of a b?
// occurring {2,3}, held as []FewSequence; outer of inner{1,1}, of a{1,1}, and
// alt of in | b, in of a{1,1}, inner and in each of an anonymous type at the
// second level.
var anonsRows = []contentRow{
	{``, ""},
	{`<seq><a>1</a></seq>`, ""},
	{`<seq><a>1</a><b>x</b></seq>`, ""},
	{`<bare k="1"/>`, ""},
	{`<either><a>1</a></either>`, ""},
	{`<either><b>x</b></either>`, ""},
	{`<few><a>1</a><b>x</b><a>2</a></few>`, ""},
	{`<few><a>1</a><a>2</a><a>3</a></few>`, ""},
	{`<outer><inner><a>1</a></inner></outer><outer><inner><a>2</a></inner></outer>`, ""},
	{`<alt><in><a>1</a></in></alt>`, ""},
	{`<alt><b>x</b></alt>`, ""},
	{`<seq><b>x</b></seq>`, "cvc-complex-content"},
	{`<seq><a>x</a></seq>`, "cvc-type"},
	{`<seq>x<a>1</a></seq>`, "cvc-complex-type"},
	// k absent (cvc-complex-type clause 3), and character data in empty
	// content (clause 1.1).
	{`<bare/>`, "cvc-complex-type"},
	{`<bare k="1">x</bare>`, "cvc-complex-type"},
	{`<either><a>1</a><b>x</b></either>`, "cvc-complex-content"},
	{`<either/>`, "cvc-complex-content"},
	// One occurrence of few's sequence, below its {min occurs}, and four,
	// above its {max occurs}.
	{`<few><a>1</a></few>`, "cvc-complex-content"},
	{`<few><a>1</a><a>2</a><a>3</a><a>4</a></few>`, "cvc-complex-content"},
	{`<outer/>`, "cvc-complex-content"},
	{`<outer><inner/></outer>`, "cvc-complex-content"},
	{`<alt><in><a>x</a></in></alt>`, "cvc-type"},
	{`<alt><in/></alt>`, "cvc-complex-content"},
}

// anonsValid and anonsInvalid are anonsRows' valid and invalid contents.
const anonsValid, anonsInvalid = 11, 13

// ownedRows are owned's contents, own{1,1}, of the anonymous type, a{1,1}, of
// a local declaration of the named type Owner.
var ownedRows = []contentRow{
	{`<own><a>1</a></own>`, ""},
	{`<own/>`, "cvc-complex-content"},
	{`<own><a>x</a></own>`, "cvc-type"},
}

// ownedValid and ownedInvalid are ownedRows' valid and invalid contents.
const ownedValid, ownedInvalid = 1, 2

// ownerRows are owner's contents, h{1,1} of Owner, whose own is so a second
// level.
var ownerRows = []contentRow{
	{`<h><own><a>1</a></own></h>`, ""},
	{`<h><own/></h>`, "cvc-complex-content"},
}

// ownerValid and ownerInvalid are ownerRows' valid and invalid contents.
const ownerValid, ownerInvalid = 1, 1

// grownRows are grown's contents, own add: own inherited from Owner, whose
// struct every type extending Owner shares, and add grown's own, of an
// anonymous type of z{1,1}, an xs:boolean.
var grownRows = []contentRow{
	{`<own><a>1</a></own><add><z>true</z></add>`, ""},
	{`<own><a>true</a></own><add><z>true</z></add>`, "cvc-type"},
	{`<own><a>1</a></own><add><z>x</z></add>`, "cvc-type"},
	{`<own><a>1</a></own><add/>`, "cvc-complex-content"},
}

// grownValid and grownInvalid are grownRows' valid and invalid contents.
const grownValid, grownInvalid = 1, 3

// forksRows are forks' contents, (fork | b)+, fork of an anonymous type of
// a{1,1}.
var forksRows = []contentRow{
	{`<fork><a>1</a></fork><b>x</b><fork><a>2</a></fork>`, ""},
	{`<fork/>`, "cvc-complex-content"},
	{`<b>x</b><fork><a>x</a></fork>`, "cvc-type"},
}

// forksValid and forksInvalid are forksRows' valid and invalid contents.
const forksValid, forksInvalid = 1, 2

// prongsRows are prongs' contents, c (prong | b), prong of an anonymous type
// of a{1,1}.
var prongsRows = []contentRow{
	{`<c>1</c><prong><a>2</a></prong>`, ""},
	{`<c>1</c><b>x</b>`, ""},
	{`<c>1</c><prong/>`, "cvc-complex-content"},
}

// prongsValid and prongsInvalid are prongsRows' valid and invalid contents.
const prongsValid, prongsInvalid = 2, 1

// triosRows are trios' contents, trio occurring {2,3} as the one particle of
// its content sequence, of an anonymous type of a{1,1}.
var triosRows = []contentRow{
	{`<trio><a>1</a></trio><trio><a>2</a></trio>`, ""},
	{`<trio><a>1</a></trio>`, "cvc-complex-content"},
	{`<trio><a>1</a></trio><trio/>`, "cvc-complex-content"},
}

// triosValid and triosInvalid are triosRows' valid and invalid contents.
const triosValid, triosInvalid = 1, 2

// trioedRows are trioed's contents, trios{1,1} by <element ref>, its trio a
// second level.
var trioedRows = []contentRow{
	{`<trios><trio><a>1</a></trio><trio><a>2</a></trio></trios>`, ""},
	{`<trios><trio><a>1</a></trio></trios>`, "cvc-complex-content"},
	{`<trios><trio><a>1</a></trio><trio/></trios>`, "cvc-complex-content"},
}

// trioedValid and trioedInvalid are trioedRows' valid and invalid contents.
const trioedValid, trioedInvalid = 1, 2

// twinARows and twinBRows are twinA's and twinB's contents, each x{1,1}, of
// one expanded name and an anonymous type of its own, v{1,1} an xs:int in
// twinA's and an xs:boolean in twinB's. They fail, Generate returning an
// error, where nestedChildOf reads a nested type's struct by its
// declaration's name without its path from the top-level element.
var twinARows = []contentRow{
	{`<x><v>7</v></x>`, ""},
	{`<x><v>true</v></x>`, "cvc-type"},
}

// twinAValid and twinAInvalid are twinARows' valid and invalid contents.
const twinAValid, twinAInvalid = 1, 1

// twinBRows are twinB's contents, as twinARows' comment states.
var twinBRows = []contentRow{
	{`<x><v>true</v></x>`, ""},
	{`<x><v>7</v></x>`, "cvc-type"},
}

// twinBValid and twinBInvalid are twinBRows' valid and invalid contents.
const twinBValid, twinBInvalid = 1, 1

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
// seam", codec.Decode called with opts, the WithBranches option of each
// sealed interface T holds, and reports whether decode decided doc.
func checkEntry[T any](t testing.TB, schema *xsd.Schema, decode func([]byte) (T, error), doc []byte, opts ...codec.Option) bool {
	t.Helper()
	got, err := decode(doc)
	if err != nil {
		var zero T
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, zero) {
			t.Errorf("%q: the entry of %T answers (%+v, %v), want the zero value and an error wrapping errors.ErrUnsupported", doc, got, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[T](schema, strict.New(), doc, opts...)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%q: the entry of %T decides %+v, codec.Decode gives (%+v, %v)", doc, got, got, want, cerr)
	}
	return true
}

// entry is one declaration's entry under test: the local name of its
// document element, its rows, the counts of their valid and invalid
// contents, and check, which runs checkEntry on doc and names codec.Decode's
// outcome on it.
type entry struct {
	local          string
	rows           []contentRow
	valid, invalid int
	check          func(t testing.TB, schema *xsd.Schema, doc []byte) (decided bool, outcome string)
}

// entryOf is the entry of decode, the Decode function of T, the branches of
// each sealed interface T holds given by opts.
func entryOf[T any](local string, decode func([]byte) (T, error), rows []contentRow, valid, invalid int, opts ...codec.Option) entry {
	return entry{local, rows, valid, invalid, func(t testing.TB, schema *xsd.Schema, doc []byte) (bool, string) {
		_, err := codec.Decode[T](schema, strict.New(), doc, opts...)
		return checkEntry(t, schema, decode, doc, opts...), codecOutcome(err)
	}}
}

// entries are the entries of element-only content, in nested.xsd's order.
var entries = []entry{
	entryOf("root", DecodeRoot, rootRows, rootValid, rootInvalid),
	entryOf("pairs", DecodePairs, pairsRows, pairsValid, pairsInvalid),
	entryOf("heads", DecodeHeads, headsRows, headsValid, headsInvalid),
	entryOf("regexes", DecodeRegexes, regexesRows, regexesValid, regexesInvalid),
	entryOf("opens", DecodeOpens, opensRows, opensValid, opensInvalid),
	entryOf("picks", DecodePicks, picksRows, picksValid, picksInvalid, codec.WithBranches[Pick](PickA{}, PickB{}), codec.WithBranches[MaybeChoice](MaybeChoiceA{}, MaybeChoiceB{}), codec.WithBranches[TaggedChoice](TaggedChoiceA{}, TaggedChoiceB{}), codec.WithBranches[RepsChoice](RepsChoiceA{}, RepsChoiceB{}), codec.WithBranches[Raw](RawR{}, RawA{})),
	entryOf("alts", DecodeAlts, altsRows, altsValid, altsInvalid, codec.WithBranches[Alts](AltsPick{}, AltsMaybe{}), codec.WithBranches[Pick](PickA{}, PickB{}), codec.WithBranches[MaybeChoice](MaybeChoiceA{}, MaybeChoiceB{})),
	entryOf("slots", DecodeSlots, slotsRows, slotsValid, slotsInvalid, codec.WithBranches[SlotsChoice](SlotsChoicePick{}, SlotsChoiceMaybe{}), codec.WithBranches[Pick](PickA{}, PickB{}), codec.WithBranches[MaybeChoice](MaybeChoiceA{}, MaybeChoiceB{})),
	entryOf("deeps", DecodeDeeps, deepsRows, deepsValid, deepsInvalid, codec.WithBranches[HostAlt](HostAltIn{}, HostAltOpen{}, HostAltMaybe{}, HostAltRaw{}), codec.WithBranches[Pick](PickA{}, PickB{}), codec.WithBranches[MaybeChoice](MaybeChoiceA{}, MaybeChoiceB{}), codec.WithBranches[Raw](RawR{}, RawA{})),
	entryOf("anons", DecodeAnons, anonsRows, anonsValid, anonsInvalid, codec.WithBranches[Either](EitherA{}, EitherB{}), codec.WithBranches[Alt](AltIn{}, AltB{})),
	entryOf("owned", DecodeOwned, ownedRows, ownedValid, ownedInvalid),
	entryOf("owner", DecodeOwner, ownerRows, ownerValid, ownerInvalid),
	entryOf("grown", DecodeGrown, grownRows, grownValid, grownInvalid),
	entryOf("forks", DecodeForks, forksRows, forksValid, forksInvalid, codec.WithBranches[ForksChoice](ForksChoiceFork{}, ForksChoiceB{})),
	entryOf("prongs", DecodeProngs, prongsRows, prongsValid, prongsInvalid, codec.WithBranches[ProngsChoice](ProngsChoiceProng{}, ProngsChoiceB{})),
	entryOf("trios", DecodeTrios, triosRows, triosValid, triosInvalid),
	entryOf("trioed", DecodeTrioed, trioedRows, trioedValid, trioedInvalid),
	entryOf("twinA", DecodeTwinA, twinARows, twinAValid, twinAInvalid),
	entryOf("twinB", DecodeTwinB, twinBRows, twinBValid, twinBInvalid),
}

// TestDecode holds each entry to codec.Decode on strict's backend over its
// own rows, no content repeated among them: each row's codec outcome is
// codec.Decode's, each valid document is decided to codec.Decode's value and
// each invalid one undecided.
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
		var decided, undecided int
		for _, row := range e.rows {
			doc := document(e.local, row.content)
			isDecided, outcome := e.check(t, schema, doc)
			if outcome != row.codec {
				t.Errorf("%q: codec.Decode's outcome is %q, the row says %q", doc, outcome, row.codec)
			}
			switch {
			case row.codec == "" && isDecided:
				decided++
			case row.codec == "":
				t.Errorf("%q: %s's entry does not decide a document codec.Decode decodes", doc, e.local)
			case !isDecided:
				undecided++
			}
		}
		if decided != e.valid || undecided != e.invalid || len(e.rows) != e.valid+e.invalid {
			t.Errorf("%s: %d rows, %d valid decided and %d invalid undecided, want %d and %d", e.local, len(e.rows), decided, undecided, e.valid, e.invalid)
		}
		t.Logf("%s: %d valid rows decided of %d; %d invalid rows undecided of %d", e.local, decided, e.valid, undecided, e.invalid)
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
