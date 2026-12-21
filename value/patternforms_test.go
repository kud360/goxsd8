package value

import (
	"math/big"
	"math/rand/v2"
	"regexp"
	"regexp/syntax"
	"strings"
	"testing"

	"github.com/kud360/goxsd8/regex"
	"github.com/kud360/goxsd8/xsd"
)

// decimalLexical is decimal's lexical space (Datatypes §3.3.3.1), the test's
// independent oracle for which strings are forms of a value.
var decimalLexical = regexp.MustCompile(`^(\+|-)?([0-9]+(\.[0-9]*)?|\.[0-9]+)$`)

// formsKey returns the value s denotes, as a big.Rat's text, and false when s
// is not in decimal's lexical space.
func formsKey(s string) (string, bool) {
	if !decimalLexical.MatchString(s) {
		return "", false
	}
	v, ok := new(big.Rat).SetString(s)
	if !ok {
		return "", false
	}
	return v.RatString(), true
}

// stringsUpTo returns every string over alphabet of at most n runes, shortest
// first.
func stringsUpTo(alphabet string, n int) []string {
	all := []string{""}
	level := []string{""}
	for range n {
		var next []string
		for _, s := range level {
			for _, c := range alphabet {
				next = append(next, s+string(c))
			}
		}
		all = append(all, next...)
		level = next
	}
	return all
}

// TestDecimalFormsRE checks decimalFormsRE against decimal's lexical space
// over every string of at most 5 runes over `0129+-.`: it answers ok exactly
// for a string in that space, and the expression it returns for a value's
// spelling matches exactly the strings of that space denoting the same value.
func TestDecimalFormsRE(t *testing.T) {
	strs := stringsUpTo("0129+-.", 5)
	values := []string{"0", "-0", "+0.0", ".00", "1", "-1", "+001", "1.", "10", "100", "0.5", "-.5", "1.50", "-12.0", "20.01", "9", "0.09"}
	for _, s := range strs {
		_, want := formsKey(s)
		if _, ok := decimalFormsRE(s); ok != want {
			t.Errorf("decimalFormsRE(%q) ok = %v, want %v", s, ok, want)
		}
	}
	for _, v := range values {
		expr, ok := decimalFormsRE(v)
		if !ok {
			t.Fatalf("decimalFormsRE(%q) not ok", v)
		}
		re := regexp.MustCompile(expr)
		vKey, _ := formsKey(v)
		for _, s := range strs {
			sKey, lexical := formsKey(s)
			want := lexical && sKey == vKey
			if re.MatchString(s) != want {
				t.Errorf("forms of %q (%s) match %q = %v, want %v", v, expr, s, !want, want)
			}
		}
	}
}

// randomPattern returns an XSD pattern of one to three concatenated pieces,
// each an atom from a small grammar over the forms alphabet with an optional
// quantifier, or an alternation of two such pieces.
func randomPattern(rng *rand.Rand, depth int) string {
	atoms := []string{`[0-9]`, `[0-1]`, `0`, `1`, `2`, `\.`, `\+`, `-`, `[+\-]`, `\d`, `[^1]`}
	quants := []string{"", "", "?", "*", "+", "{1,2}", "{0,3}", "{2}"}
	var b strings.Builder
	for range 1 + rng.IntN(3) {
		if depth > 0 && rng.IntN(4) == 0 {
			b.WriteString("(" + randomPattern(rng, depth-1) + "|" + randomPattern(rng, depth-1) + ")")
		} else {
			b.WriteString(atoms[rng.IntN(len(atoms))])
		}
		b.WriteString(quants[rng.IntN(len(quants))])
	}
	return b.String()
}

// randomSpelling returns a decimal spelling over the digits 0, 1 and 2, with
// an optional sign, leading zeros and trailing fraction zeros.
func randomSpelling(rng *rand.Rand) string {
	digits := func(n int) string {
		var b strings.Builder
		for range n {
			b.WriteByte("012"[rng.IntN(3)])
		}
		return b.String()
	}
	s := []string{"", "+", "-"}[rng.IntN(3)] + digits(rng.IntN(3))
	if rng.IntN(2) == 0 {
		s += "." + digits(rng.IntN(3))
	}
	if strings.Trim(s, "+-.") == "" {
		s += "1"
	}
	return s
}

// TestSearchFormsDifferential runs searchForms on 2000 random inputs — a
// decimal spelling and one to three pattern steps of one or two members —
// against an independent checker: every string of at most 7 runes over
// `012+-.` that decimal's lexical space admits and that denotes the spelled
// value, each matched by regexp.MatchString against every translated step. A
// formsEmpty answer must leave no such string matching every step; a
// formsFound witness must be a form of the value matching every step, and be
// longer than 7 runes when the checker found none.
func TestSearchFormsDifferential(t *testing.T) {
	const maxLen = 7
	byValue := map[string][]string{}
	for _, s := range stringsUpTo("012+-.", maxLen) {
		if k, ok := formsKey(s); ok {
			byValue[k] = append(byValue[k], s)
		}
	}
	rng := rand.New(rand.NewPCG(4783, 1))
	counts := map[formsVerdict]int{}
	for range 2000 {
		spelling := randomSpelling(rng)
		var steps [][]*regexp.Regexp
		expr, ok := decimalFormsRE(spelling)
		if !ok {
			t.Fatalf("decimalFormsRE(%q) not ok", spelling)
		}
		prog, _ := compileProg(expr)
		progs := []*syntax.Prog{prog}
		var desc []string
		for range 1 + rng.IntN(3) {
			members := []string{randomPattern(rng, 1)}
			if rng.IntN(3) == 0 {
				members = append(members, randomPattern(rng, 1))
			}
			var res []*regexp.Regexp
			for _, m := range members {
				goRE, err := regex.Translate(m, regex.FlavorXSD, "")
				if err != nil {
					t.Fatalf("Translate(%q): %v", m, err)
				}
				res = append(res, regexp.MustCompile(goRE))
			}
			p, ok := patternStepProg(members)
			if !ok {
				t.Fatalf("patternStepProg(%q) not ok", members)
			}
			steps = append(steps, res)
			progs = append(progs, p)
			desc = append(desc, strings.Join(members, " | "))
		}
		matchesAll := func(s string) bool {
			for _, res := range steps {
				if !matchesAny(res, s) {
					return false
				}
			}
			return true
		}
		key, _ := formsKey(spelling)
		checker := false
		for _, s := range byValue[key] {
			if matchesAll(s) {
				checker = true
				break
			}
		}
		verdict, w := searchForms(progs, maxFormStates)
		counts[verdict]++
		switch verdict {
		case formsEmpty:
			if checker {
				t.Errorf("%q under %q: searchForms answered empty, the checker found a form", spelling, desc)
			}
		case formsFound:
			wKey, lexical := formsKey(w)
			if !lexical || wKey != key || !matchesAll(w) {
				t.Errorf("%q under %q: witness %q is not a form of the value matching every step", spelling, desc, w)
			}
			if !checker && len(w) <= maxLen {
				t.Errorf("%q under %q: witness %q within %d runes, the checker found none", spelling, desc, w, maxLen)
			}
		default:
			t.Errorf("%q under %q: searchForms undecided", spelling, desc)
		}
	}
	if counts[formsEmpty] < 100 || counts[formsFound] < 100 {
		t.Fatalf("verdicts %v: want at least 100 of each of empty and found", counts)
	}
	t.Logf("verdicts: empty %d, found %d", counts[formsEmpty], counts[formsFound])
}

// matchesAny reports whether s matches one of res.
func matchesAny(res []*regexp.Regexp, s string) bool {
	for _, re := range res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// TestSearchFormsEmptyWidth pins searchForms' zero-width modelling on
// programs regex.Translate never emits but syntax.Compile admits: `\z` where a
// rune follows, `\A` after a rune, and a word boundary. The first two rows'
// programs admit `1` and `01` only through an assertion that cannot hold
// there, so their conjunction with that string is empty; the word boundary is
// undecided.
func TestSearchFormsEmptyWidth(t *testing.T) {
	cases := []struct {
		name  string
		exprs []string
		want  formsVerdict
	}{
		{"end of text before a rune", []string{`\A(?:\z1|0)\z`, `\A1\z`}, formsEmpty},
		{"start of text after a rune", []string{`\A(?:0\A1|2)\z`, `\A01\z`}, formsEmpty},
		{"start and end of text where they hold", []string{`\A(?:\A0\z)\z`, `\A0\z`}, formsFound},
		{"word boundary", []string{`\A(?:\b0)\z`}, formsUndecided},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var progs []*syntax.Prog
			for _, e := range c.exprs {
				p, ok := compileProg(e)
				if !ok {
					t.Fatalf("compileProg(%q) not ok", e)
				}
				progs = append(progs, p)
			}
			if got, w := searchForms(progs, maxFormStates); got != c.want {
				t.Fatalf("searchForms(%q) = %d (witness %q), want %d", c.exprs, got, w, c.want)
			}
		})
	}
}

// TestPatternFormsDropsRefusedStep pins that a pattern step one of whose
// members regex.Translate refuses is dropped whole, never narrowed to the
// members it translates: the step `[0-9]{1,2}` or `0{1001}` (past Translate's
// repeat ceiling, #1474) would exclude every form of 100 if it were narrowed
// to its first member.
func TestPatternFormsDropsRefusedStep(t *testing.T) {
	forms, _ := decimalFormsRE("100")
	prog, ok := compileProg(forms)
	if !ok {
		t.Fatalf("compileProg(%q) not ok", forms)
	}
	if _, err := regex.Translate("0{1001}", regex.FlavorXSD, ""); err == nil {
		t.Fatal("Translate accepted 0{1001}; the row needs a member it refuses")
	}
	pf := patternForms{normalized: "100", progs: []*syntax.Prog{prog}}
	f := xsd.NewFacet(xsd.FacetPattern, []string{"[0-9]{1,2}", "0{1001}"}, false)
	if err := pf.excludes(f, facetOrigin{}); err != nil {
		t.Fatalf("excludes = %v, want nil: the step holds a refused member", err)
	}
	if len(pf.progs) != 1 {
		t.Fatalf("%d programs after a refused step, want the forms program alone", len(pf.progs))
	}
}

// digitSumStep is a pattern step whose program holds ten program counters
// after one digit: one per member, each a pair of digits summing to at most 9.
const digitSumStep = `[0-9]0|[0-8]1|[0-7]2|[0-6]3|[0-5]4|[0-4]5|[0-3]6|[0-2]7|[0-1]8|09`

// TestSearchFormsBudgetBoundsProduct pins that the budget bounds one
// expansion's successor tuples, duplicates included: the forms of 0 and eight
// digitSumStep steps reach 10^8 tuples on their first digit, so the search
// answers formsUndecided within maxFormStates generated tuples instead of
// building them all, though `00` matches every step.
func TestSearchFormsBudgetBoundsProduct(t *testing.T) {
	forms, _ := decimalFormsRE("0")
	prog, ok := compileProg(forms)
	if !ok {
		t.Fatalf("compileProg(%q) not ok", forms)
	}
	progs := []*syntax.Prog{prog}
	for range 8 {
		step, ok := patternStepProg([]string{digitSumStep})
		if !ok {
			t.Fatalf("patternStepProg(%q) not ok", digitSumStep)
		}
		progs = append(progs, step)
	}
	if got, w := searchForms(progs, maxFormStates); got != formsUndecided {
		t.Fatalf("searchForms(forms of 0, 8 × %q) = %d (witness %q), want formsUndecided", digitSumStep, got, w)
	}
}

// TestSearchFormsBudgetCountsDuplicates pins that a tuple counts against the
// budget each time it is generated, not only when it is new: the forms of 0
// and the step `0*0*0*1` reach 4 distinct tuples, the first included, but
// generate 10, so the search answers formsUndecided at a budget of 9 and
// formsEmpty at 10.
func TestSearchFormsBudgetCountsDuplicates(t *testing.T) {
	forms, _ := decimalFormsRE("0")
	prog, ok := compileProg(forms)
	if !ok {
		t.Fatalf("compileProg(%q) not ok", forms)
	}
	step, ok := patternStepProg([]string{"0*0*0*1"})
	if !ok {
		t.Fatal("patternStepProg(0*0*0*1) not ok")
	}
	progs := []*syntax.Prog{prog, step}
	for _, c := range []struct {
		budget int
		want   formsVerdict
	}{{9, formsUndecided}, {10, formsEmpty}} {
		if got, w := searchForms(progs, c.budget); got != c.want {
			t.Errorf("searchForms at budget %d = %d (witness %q), want %d", c.budget, got, w, c.want)
		}
	}
}

// TestSearchFormsKeysStartApart pins that the tuple before the first rune is
// keyed apart from the same program counters after one: `0*1` re-enters its
// start counter after `0`, where \A no longer holds, so that tuple is new and
// the search generates 5 tuples before it accepts `1`, answering
// formsUndecided at a budget of 4 and formsFound at 5.
func TestSearchFormsKeysStartApart(t *testing.T) {
	prog, ok := compileProg(`0*1`)
	if !ok {
		t.Fatal("compileProg(0*1) not ok")
	}
	for _, c := range []struct {
		budget int
		want   formsVerdict
	}{{4, formsUndecided}, {5, formsFound}} {
		if got, w := searchForms([]*syntax.Prog{prog}, c.budget); got != c.want {
			t.Errorf("searchForms at budget %d = %d (witness %q), want %d", c.budget, got, w, c.want)
		}
	}
}
