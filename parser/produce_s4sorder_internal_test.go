package parser

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/xsd"
)

// s4sModels is every content model checkS4SChildOrder is charged with, named as
// the tests below report them.
var s4sModels = []struct {
	name  string
	model s4sModel
}{
	{"complexTypeWrapped", s4sComplexTypeWrapped},
	{"complexTypeImplicit", s4sComplexTypeImplicit},
	{"simpleContentWrapper", s4sSimpleContentWrapper},
	{"complexContentWrapper", s4sComplexContentWrapper},
	{"simpleRestriction", s4sSimpleRestriction},
	{"simpleExtension", s4sSimpleExtension},
	{"complexRestriction", s4sComplexRestriction},
	{"complexExtension", s4sComplexExtension},
	{"element", s4sElement},
	{"attribute", s4sAttribute},
	{"simpleType", s4sSimpleType},
	{"alternative", s4sAlternative},
	{"keybase", s4sKeybase},
	{"selector", s4sSelector},
	{"field", s4sField},
	{"namedGroup", s4sNamedGroup},
	{"namedAttributeGroup", s4sNamedAttributeGroup},
	{"list", s4sList},
	{"simpleTypeRestriction", s4sSimpleTypeRestriction},
	{"openContent", s4sOpenContent},
	{"defaultOpenContent", s4sDefaultOpenContent},
}

// s4sProbe is the vocabulary the models above draw on: every element name they
// position, and every facet name the xs:facet substitution group carries. It is
// test data rather than a table the package ships — a name missing from it can
// only weaken the check below, never make it pass wrongly.
var s4sProbe = []string{
	"annotation", "simpleContent", "complexContent", "restriction", "extension",
	"openContent", "group", "all", "choice", "sequence",
	"simpleType", "complexType", "element", "list", "union",
	"alternative", "unique", "key", "keyref",
	"attribute", "attributeGroup", "anyAttribute", "assert",
	"length", "minLength", "maxLength", "pattern", "enumeration", "whiteSpace",
	"maxInclusive", "maxExclusive", "minInclusive", "minExclusive",
	"totalDigits", "fractionDigits", "assertion", "assertions", "explicitTimezone",
	"maxScale", "minScale", "selector", "field", "any",
}

// TestS4SModelSectionsNameTheQuotedSource pins the section each model's
// diagnostic names to the text the model is quoted from: s4sNamedGroup's is read
// off Appendix A, and every other model is quoted from an XML Representation
// Summary, whose own section it names, so no summary-sourced model is labelled
// Appendix A. Every section, a roster's included, is a title with no `§`, no `[`
// and no repository file (STYLE E5, #4348).
func TestS4SModelSectionsNameTheQuotedSource(t *testing.T) {
	appendixA := []string{s4sStructuresAppendixA, s4sDatatypesAppendixA}
	for _, m := range s4sModels {
		t.Run(m.name, func(t *testing.T) {
			if m.name == "namedGroup" {
				if m.model.section != s4sStructuresAppendixA {
					t.Errorf("%s names section %q, want %q", m.name, m.model.section, s4sStructuresAppendixA)
				}
				return
			}
			if m.model.section == "" || slices.Contains(appendixA, m.model.section) {
				t.Errorf("%s names section %q, want the section of the XML Representation Summary it is quoted from", m.name, m.model.section)
			}
		})
	}
	sections := []string{}
	for _, m := range s4sModels {
		sections = append(sections, m.model.section)
	}
	for _, local := range rosterNames() {
		sections = append(sections, s4sAttrRosters[local].section)
	}
	for _, s := range sections {
		if strings.ContainsAny(s, "§[") || strings.Contains(s, ".md") {
			t.Errorf("section %q carries a `§`, a `[` or a repository file, want the spec section by title", s)
		}
	}
}

// s4sSections is every section constant a table row may name, by identifier, so
// TestS4SSectionsMatchTheirSpecLine can resolve a row's source text to its value.
var s4sSections = map[string]string{
	"s4sStructuresAppendixA":       s4sStructuresAppendixA,
	"s4sDatatypesAppendixA":        s4sDatatypesAppendixA,
	"s4sAttributeSection":          s4sAttributeSection,
	"s4sElementSection":            s4sElementSection,
	"s4sComplexTypeSection":        s4sComplexTypeSection,
	"s4sSimpleContentSection":      s4sSimpleContentSection,
	"s4sComplexContentSection":     s4sComplexContentSection,
	"s4sAttributeGroupSection":     s4sAttributeGroupSection,
	"s4sIdentityConstraintSection": s4sIdentityConstraintSection,
	"s4sTypeAlternativeSection":    s4sTypeAlternativeSection,
	"s4sSchemaSection":             s4sSchemaSection,
	"s4sSimpleTypeSection":         s4sSimpleTypeSection,
}

// TestS4SSectionsMatchTheirSpecLine pins every s4sModel and s4sAttrRosters row's
// section to the spec heading over the line the row's comment cites: the
// numbered heading's own number and title, or the Appendix A of the document
// the line is in. A row naming the wrong section — a Datatypes roster labelled
// Structures, a summary labelled Appendix A, a model given its neighbour's
// section — fails here, and so does a row whose comment no longer cites a line.
func TestS4SSectionsMatchTheirSpecLine(t *testing.T) {
	docs := map[string]string{"1": "Structures", "2": "Datatypes"}
	appendixA := map[string]string{"1": s4sStructuresAppendixA, "2": s4sDatatypesAppendixA}
	specs := map[string][]string{}
	for f := range docs {
		src, err := os.ReadFile("../docs/specs/md/xmlschema11-" + f + ".md")
		if err != nil {
			t.Fatal(err)
		}
		specs[f] = strings.Split(string(src), "\n")
	}
	anchor := regexp.MustCompile(`^#+ (?:<a id="[^"]*"></a>)?`)
	// want is the section the heading over line ln of document f names.
	want := func(f string, ln int) string {
		for i := ln - 1; i >= 0; i-- {
			if !strings.HasPrefix(specs[f][i], "#") {
				continue
			}
			heading := anchor.ReplaceAllString(specs[f][i], "")
			if strings.HasPrefix(heading, "A Schema for Schema Documents") {
				return appendixA[f]
			}
			num, title, _ := strings.Cut(heading, " ")
			return "XSD 1.1 " + docs[f] + ", section " + num + " (" + title + ")"
		}
		return ""
	}
	for _, tc := range []struct {
		file string
		row  *regexp.Regexp // submatches: the section, the document, the line
		rows int
	}{
		{"produce_s4sorder.go", regexp.MustCompile(`section: (\w+), // xmlschema11-([12])\.md:(\d+)\n`), len(s4sModels)},
		{"produce_s4sattrs.go", regexp.MustCompile(`// Transcribed from xmlschema11-([12])\.md:(\d+)\.\n\t"\w+": +\{"[^"]+", (\w+),`), len(s4sAttrRosters)},
	} {
		src, err := os.ReadFile(tc.file)
		if err != nil {
			t.Fatal(err)
		}
		matches := tc.row.FindAllStringSubmatch(string(src), -1)
		if len(matches) != tc.rows {
			t.Errorf("%s: %d rows cite a spec line beside their section, want all %d", tc.file, len(matches), tc.rows)
		}
		for _, m := range matches {
			name, f, line := m[1], m[2], m[3]
			if tc.file == "produce_s4sattrs.go" {
				f, line, name = m[1], m[2], m[3]
			}
			ln, err := strconv.Atoi(line)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := s4sSections[name]
			if !ok {
				t.Errorf("%s: row citing xmlschema11-%s.md:%s names %s, which is no section constant", tc.file, f, line, name)
				continue
			}
			if w := want(f, ln); got != w {
				t.Errorf("%s: row citing xmlschema11-%s.md:%s names %q, want %q", tc.file, f, line, got, w)
			}
		}
	}
}

// TestS4SModelPositionsAreDisjoint pins the invariant checkS4SChildOrder's fault
// classification rests on: within one model, no element name is admitted by two
// positions, so the FIRST position admitting a name is the only one and a name
// that no longer matches from the walk's position is unambiguously either a
// repeat of the position it already filled or a return to one behind it. A model
// edit that puts a name in two positions turns that reasoning false silently, and
// fails here instead. The same holds for a child outside the XSD namespace, which
// at most one position — a ##other arm — may hold.
func TestS4SModelPositionsAreDisjoint(t *testing.T) {
	for _, m := range s4sModels {
		t.Run(m.name, func(t *testing.T) {
			for _, local := range s4sProbe {
				var at []int
				for i, slot := range m.model.slots {
					if slot.holds(xsd.XMLSchemaNS, local) {
						at = append(at, i)
					}
				}
				if len(at) > 1 {
					t.Errorf("%s admits <%s> at positions %v, want at most one", m.name, local, at)
				}
			}
			var foreign []int
			for i, slot := range m.model.slots {
				if slot.holds("urn:other", "hint") {
					foreign = append(foreign, i)
				}
			}
			if len(foreign) > 1 {
				t.Errorf("%s admits a child outside the XSD namespace at positions %v, want at most one", m.name, foreign)
			}
		})
	}
}

// TestS4SFacetElementSeparatesAssertionFromAssert pins the one name pair the
// facet position could swallow: <assertion> is a facet of xs:simpleRestrictionModel
// and <assert> is the {assertions} position that closes the model. Admitting
// <assert> among the facets would put the last position of the model inside a
// repeated one two slots earlier, and every "nothing follows assert*" rejection
// would quietly stop firing.
func TestS4SFacetElementSeparatesAssertionFromAssert(t *testing.T) {
	if !s4sFacetElement("assertion") {
		t.Error("s4sFacetElement rejects <assertion>, which xs:facet's substitution group carries")
	}
	if s4sFacetElement("assert") {
		t.Error("s4sFacetElement admits <assert>, which is the {assertions} position and not a facet")
	}
}

// s4sModelName is one element name as a model's quoted content model spells it;
// s4sModelWildcard is the "{any with namespace: ##other}" wildcard term, whose
// words name no element.
var (
	s4sModelName     = regexp.MustCompile(`[A-Za-z]+`)
	s4sModelWildcard = regexp.MustCompile(`\{[^}]*\}`)
)

// s4sVocabulary is every element name any model positions: each name its quoted
// content model spells, and each s4sProbe name one of its slots admits — the
// second reaches the facet names a model's quotation can omit (<explicitTimezone>
// under s4sSimpleRestriction) or never spell (<assertions>).
func s4sVocabulary() []string {
	var names []string
	for _, m := range s4sModels {
		names = append(names, s4sModelName.FindAllString(s4sModelWildcard.ReplaceAllString(m.model.model, ""), -1)...)
		for _, local := range s4sProbe {
			if s4sSlotAt(m.model.slots, 0, xsd.XMLSchemaNS, local) >= 0 {
				names = append(names, local)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// TestS4SVowelNamesHaveArticles pins #1098 over the whole model vocabulary: every
// name a model positions that opens with a vowel LETTER has its article decided
// by s4sVowelArticles, since the letter alone does not decide it (<union>,
// <unique>). A model added later with a new vowel-letter name fails here until the
// table decides it, rather than printing "a <…>" by default. The table carries no
// row for a name no model positions.
func TestS4SVowelNamesHaveArticles(t *testing.T) {
	vocabulary := s4sVocabulary()
	for _, local := range vocabulary {
		if !strings.ContainsRune("aeiouAEIOU", rune(local[0])) {
			continue
		}
		if !slices.ContainsFunc(s4sVowelArticles, func(e struct{ local, article string }) bool { return e.local == local }) {
			t.Errorf("<%s> is positioned by a model and opens with a vowel letter, but s4sVowelArticles does not decide its article", local)
		}
	}
	for _, e := range s4sVowelArticles {
		if !slices.Contains(vocabulary, e.local) {
			t.Errorf("s4sVowelArticles decides <%s>, which no model positions", e.local)
		}
		if got := s4sArticle(e.local); got != e.article {
			t.Errorf("s4sArticle(%q) = %q, want the table's %q", e.local, got, e.article)
		}
	}
}
