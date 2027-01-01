package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/tools/internal/codeccensus"
	"github.com/kud360/goxsd8/tools/internal/codeccensus/assess"
)

// writeTree writes files, slash paths relative to a fresh directory, and
// returns that directory.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatalf("creating %s: %v", filepath.Dir(path), err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatalf("writing %s: %v", path, err)
		}
	}
	return root
}

// instanceTest is one instanceTest of the fixture catalog over the document
// doc, under d/.
func instanceTest(name, doc string) string {
	return `<instanceTest name="` + name + `"><instanceDocument xlink:href="../d/` + doc + `"/><expected validity="valid"/></instanceTest>`
}

// censusSuite is the fixture suite, one group whose schema generates. Its
// cases fast-decode equal through the Decode<N> codegen writes for b, an
// xs:boolean root (b.xml, and ns.xml, ent.xml, cd.xml and pi.xml, which
// spell that root through a namespace declaration, an entity reference, a
// CDATA section and processing instructions), for a, a sequence of one
// particle occurring at most twice (a.xml), for n, a nillable xs:boolean
// root (n.xml), and for content, a nillable root with an attribute, nilled,
// whose own type takes a suffix beside Nillable's arm Content (co.xml);
// find no Decode<N> (f.xml, a root of P, a restriction of
// xs:precisionDecimal by an assertion, which codegen admits on none of them,
// ql.xml, a list of P, qc.xml, a sequence of two P children, bq.xml, a
// sequence of an xs:boolean child and a P one, and nv.xml, a nillable
// xs:QName root with a {value constraint}, which codegen declines on
// that); and lie outside the population: bad.xml, which does not decode,
// and u.xml, whose document element no declaration names, which decodes
// into the placeholder.
var censusSuite = map[string]string{
	"suite.xml": `<testSuite xmlns:xlink="http://www.w3.org/1999/xlink"><testSetRef xlink:href="sets/s.testSet"/></testSuite>`,
	"sets/s.testSet": `<testSet name="S" xmlns:xlink="http://www.w3.org/1999/xlink">
  <testGroup name="g"><schemaTest name="s"><schemaDocument xlink:href="../d/s.xsd"/><expected validity="valid"/></schemaTest>` +
		instanceTest("equal", "b.xml") + instanceTest("xmlns", "ns.xml") + instanceTest("entity", "ent.xml") + instanceTest("cdata", "cd.xml") +
		instanceTest("pi", "pi.xml") + instanceTest("seq", "a.xml") + instanceTest("pdecimal", "f.xml") + instanceTest("nil", "n.xml") +
		instanceTest("plist", "ql.xml") + instanceTest("pcomplex", "qc.xml") + instanceTest("twoleaves", "bq.xml") + instanceTest("nildefault", "nv.xml") + instanceTest("nilled", "co.xml") +
		instanceTest("invalid", "bad.xml") + instanceTest("undeclared", "u.xml") + `</testGroup>
</testSet>`,
	"d/s.xsd": `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">
  <xs:simpleType name="P"><xs:restriction base="xs:precisionDecimal"><xs:assertion test="true()"/></xs:restriction></xs:simpleType>
  <xs:element name="b" type="xs:boolean"/>
  <xs:element name="a"><xs:complexType><xs:sequence><xs:element name="c" type="xs:string" maxOccurs="2"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="f" type="P"/>
  <xs:element name="n" type="xs:boolean" nillable="true"/>
  <xs:element name="content" nillable="true"><xs:complexType><xs:attribute name="k" type="xs:string"/></xs:complexType></xs:element>
  <xs:element name="ql"><xs:simpleType><xs:list itemType="P"/></xs:simpleType></xs:element>
  <xs:element name="qc"><xs:complexType><xs:sequence><xs:element name="q" type="P"/><xs:element name="r" type="P"/></xs:sequence></xs:complexType></xs:element>
  <xs:element name="nv" type="xs:QName" nillable="true" default="xs:int"/>
  <xs:element name="bq"><xs:complexType><xs:sequence><xs:element name="b" type="xs:boolean"/><xs:element name="q" type="P"/></xs:sequence></xs:complexType></xs:element>
</xs:schema>`,
	"d/b.xml":   `<b>true</b>`,
	"d/ns.xml":  `<b xmlns:p="urn:p">true</b>`,
	"d/ent.xml": "<!DOCTYPE b [<!ENTITY t \"true\">]>\n<b>&t;</b>",
	"d/cd.xml":  `<b><![CDATA[true]]></b>`,
	"d/pi.xml":  `<?p x?><b>1<?q y?></b>`,
	"d/a.xml":   `<a><c>x</c></a>`,
	"d/f.xml":   `<f>1.0</f>`,
	"d/n.xml":   `<n>true</n>`,
	"d/ql.xml":  `<ql>1 2</ql>`,
	"d/qc.xml":  `<qc><q>1</q><r>2</r></qc>`,
	"d/bq.xml":  `<bq><b>true</b><q>1</q></bq>`,
	"d/nv.xml":  `<nv>nv</nv>`,
	"d/co.xml":  `<content k="v" xsi:nil="true" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"/>`,
	"d/bad.xml": `<b>maybe</b>`,
	"d/u.xml":   `<u/>`,
}

// wantCounts is the report's head over censusSuite: every count, and its
// table's rows.
const wantCounts = `fastcensus: 15 instance case(s) under %ROOT%
  schema generates: 15
  decoded: 13
  fast-decoded equal: 8
  punted: 0
  no Decode<N>: 5
  fast-decoded unequal: 0
  fast error, codec decodes: 0

=== First punt, by declaration shape: 4 row(s) ===
       2  complex type, element-only content, sequence of 2 or more particles, no attribute use
       1  simple type, atomic, from xs:QName; nillable; a value constraint
       1  simple type, atomic, from xs:precisionDecimal
       1  simple type, list

=== No Decode<N>, by leaf datatype: 3 row(s) ===
       4  xs:precisionDecimal
       1  xs:QName
       1  xs:boolean

=== No Decode<N>, by declining condition: 2 row(s) ===
       4  precisionDecimalStagesOf: a facet of another kind
       1  whenEmptyOf: a {value constraint} over xs:QName or xs:NOTATION, or a list of either or of a union with such a member

=== Caveats ===
`

// wantPaths is the -paths sections over censusSuite.
const wantPaths = `
=== Cases, by declaration shape ===
complex type, element-only content, sequence of 2 or more particles, no attribute use (2):
  S/g/instance/pcomplex
  S/g/instance/twoleaves
simple type, atomic, from xs:QName; nillable; a value constraint (1):
  S/g/instance/nildefault
simple type, atomic, from xs:precisionDecimal (1):
  S/g/instance/pdecimal
simple type, list (1):
  S/g/instance/plist

=== Cases, by leaf datatype ===
xs:precisionDecimal (4):
  S/g/instance/pcomplex
  S/g/instance/pdecimal
  S/g/instance/plist
  S/g/instance/twoleaves
xs:QName (1):
  S/g/instance/nildefault
xs:boolean (1):
  S/g/instance/twoleaves

=== Cases, by declining condition ===
precisionDecimalStagesOf: a facet of another kind (4):
  S/g/instance/pcomplex
  S/g/instance/pdecimal
  S/g/instance/plist
  S/g/instance/twoleaves
whenEmptyOf: a {value constraint} over xs:QName or xs:NOTATION, or a list of either or of a union with such a member (1):
  S/g/instance/nildefault

=== Cases, by defect count ===
fast-decoded unequal (0):
fast error, codec decodes (0):
`

// withCaveats returns head followed by the caveats' lines and the caveat
// placeholderCaveat renders for rep, as printReport closes its report
// before any -paths section.
func withCaveats(head string, rep report) string {
	var b strings.Builder
	b.WriteString(head)
	for _, c := range caveats {
		b.WriteString("  - " + c + "\n")
	}
	b.WriteString("  - " + placeholderCaveat(rep) + "\n")
	return b.String()
}

// TestCensusCounts runs the whole command over censusSuite, a driver built
// and run included, without and with -paths, compares each whole report, and
// finds the leaf datatype caveat's overlapCaveat in it. The xs:precisionDecimal
// row holds an atomic, a list and a complex declaration's cases, and pcomplex,
// of two xs:precisionDecimal leaves, once: each run fails with merge's leaf
// table dropped, with a case tallied under its first leaf alone (twoleaves
// leaves the xs:precisionDecimal row), and with a key added once per leaf
// (pcomplex twice). The caveat's check fails with its overlap clause reworded.
// The equal and no-entry rows run codegen's Decode<N> and codec end to end. The
// condition table counts each no-entry case under its own declaration's first
// decline: pcomplex and twoleaves, of complex types, under
// precisionDecimalStagesOf's facet test with pdecimal and plist; and nildefault
// under whenEmptyOf's {value constraint}. nil and nilled are equal through the
// entries of nillable declarations, whose Nillable each returns: both runs fail
// to build a driver spelling an entry by its type. Each run fails with
// conditionOf reading the first Decline of a schema in place of the case's
// declaration's, with precisionDecimalStagesOf's facet decline naming its
// whiteSpace constant, PrecisionDecimalWhiteSpace. The punted row and the two
// defect rows, which no fixture of a correct fast path fills, are package
// assess's TestDriveFastCountsEachRow and TestReportPrintsEachMergedCount's.
func TestCensusCounts(t *testing.T) {
	root := writeTree(t, censusSuite)
	plain := withCaveats(strings.ReplaceAll(wantCounts, "%ROOT%", root), report{Population: codeccensus.Population{Placeholder: 1}})
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"without -paths", []string{root}, plain},
		{"with -paths", []string{"-paths", root}, plain + wantPaths},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := run(&out, tc.args); err != nil {
				t.Fatalf("run: %v", err)
			}
			if out.String() != tc.want {
				t.Errorf("report\n%s\nwant\n%s", out.String(), tc.want)
			}
			if !strings.Contains(out.String(), overlapCaveat) {
				t.Errorf("report\n%s\nsays nowhere %q", out.String(), overlapCaveat)
			}
		})
	}
}

// overlapCaveat is what the report's caveat on the leaf datatype table says
// of how its rows sum.
const overlapCaveat = `so its rows overlap and do not sum to "no Decode<N>"`

// TestReportPrintsEachMergedCount merges two drivers' summaries, every row
// of each non-empty, one shape in both tables and in both summaries, and
// each defect count's cases split across both, one leaf datatype in
// both summaries' leaf tables, and one declining condition in both summaries'
// condition tables, and compares the whole report printReport renders with -paths:
// each count is the sum of the two, decoded the sum of every shape row and no leaf
// row, a punted row set apart from the no-entry row of its shape, and each case ID
// printed under its own heading, in byte order where the merge met them in reverse, so
// a count or list merge or printReport drops, or prints under another label or
// unsorted, fails here.
func TestReportPrintsEachMergedCount(t *testing.T) {
	rep := report{Population: codeccensus.Population{Root: "r", Considered: 40, Generates: 30, Placeholder: 9}}
	rep.merge(assess.FastSummary{Equal: 1,
		NoEntry:           []assess.Tally{{Construct: "x", Cases: []string{"S/x/instance/1"}}, {Construct: "y", Cases: []string{"S/y/instance/3"}}},
		NoEntryConditions: []assess.Tally{{Construct: "c:p", Cases: []string{"S/x/instance/1", "S/y/instance/3"}}},
		NoEntryLeaves: []assess.Tally{{Construct: "xs:a", Cases: []string{"S/y/instance/3", "S/x/instance/1"}},
			{Construct: "xs:b", Cases: []string{"S/y/instance/3"}}},
		Punted:  []assess.Tally{{Construct: "x", Cases: []string{"S/p/instance/2"}}},
		Unequal: []string{"S/u/instance/2"},
		Failed:  []string{"S/f/instance/3", "S/f/instance/2"}})
	rep.merge(assess.FastSummary{Equal: 10,
		NoEntry:           []assess.Tally{{Construct: "y", Cases: []string{"S/y/instance/2", "S/y/instance/1"}}},
		NoEntryConditions: []assess.Tally{{Construct: "c:q", Cases: []string{"S/y/instance/2"}}, {Construct: "c:p", Cases: []string{"S/y/instance/1"}}},
		NoEntryLeaves:     []assess.Tally{{Construct: "xs:b", Cases: []string{"S/y/instance/2", "S/y/instance/1"}}},
		Punted:            []assess.Tally{{Construct: "x", Cases: []string{"S/p/instance/1"}}},
		Unequal:           []string{"S/u/instance/1"},
		Failed:            []string{"S/f/instance/1"}})
	var out bytes.Buffer
	if err := printReport(&out, rep, true); err != nil {
		t.Fatalf("printReport: %v", err)
	}
	want := withCaveats(`fastcensus: 40 instance case(s) under r
  schema generates: 30
  decoded: 22
  fast-decoded equal: 11
  punted: 2
  no Decode<N>: 4
  fast-decoded unequal: 2
  fast error, codec decodes: 3

=== First punt, by declaration shape: 3 row(s) ===
       3  y
       2  Decode<N> punts, x
       1  x

=== No Decode<N>, by leaf datatype: 2 row(s) ===
       3  xs:b
       2  xs:a

=== No Decode<N>, by declining condition: 2 row(s) ===
       3  c:p
       1  c:q

=== Caveats ===
`, rep) + `
=== Cases, by declaration shape ===
y (3):
  S/y/instance/1
  S/y/instance/2
  S/y/instance/3
Decode<N> punts, x (2):
  S/p/instance/1
  S/p/instance/2
x (1):
  S/x/instance/1

=== Cases, by leaf datatype ===
xs:b (3):
  S/y/instance/1
  S/y/instance/2
  S/y/instance/3
xs:a (2):
  S/x/instance/1
  S/y/instance/3

=== Cases, by declining condition ===
c:p (3):
  S/x/instance/1
  S/y/instance/1
  S/y/instance/3
c:q (1):
  S/y/instance/2

=== Cases, by defect count ===
fast-decoded unequal (2):
  S/u/instance/1
  S/u/instance/2
fast error, codec decodes (3):
  S/f/instance/1
  S/f/instance/2
  S/f/instance/3
`
	if out.String() != want {
		t.Errorf("report\n%s\nwant\n%s", out.String(), want)
	}
}

// TestCensusAbsentSuiteIsAMode holds an absent tree to the supported mode: a
// report saying so, and no error.
func TestCensusAbsentSuiteIsAMode(t *testing.T) {
	root := filepath.Join(t.TempDir(), "absent")
	var out bytes.Buffer
	if err := run(&out, []string{root}); err != nil {
		t.Fatalf("run: %v", err)
	}
	want := "fastcensus: no suite index at " + filepath.Join(root, "suite.xml") + " — corpus-absent mode, nothing to census."
	if !strings.HasPrefix(out.String(), want) {
		t.Errorf("report = %q, want it to open %q", out.String(), want)
	}
}
