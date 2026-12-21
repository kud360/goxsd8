package value

import (
	"encoding/binary"
	"regexp/syntax"
	"strings"

	"github.com/kud360/goxsd8/regex"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// This file holds checkBoundInBaseFacets' pattern stage. A pattern restricts
// the value space only through the lexical space: a value stays in it while SOME
// lexical form of it survives (Datatypes §2.2, "that value is dropped from the
// value space" only when it "has no denotation"), and a form survives when it
// matches every pattern step (§4.3.4.2: ORed within a step, ANDed across steps).
// So the question is whether the regular language of the value's forms meets
// every step's language, decided by a search over the product of their RE2
// programs. patternFacet (facets.go) holds a compiled *regexp.Regexp per member
// to match ONE literal; this needs each step's *syntax.Prog, which a
// *regexp.Regexp does not expose, so the step is built here from the same
// regex.Translate output.

// decimalName is xs:decimal's QName, the {primitive type definition} whose
// bound {value}s patternForms decides; package value carries no reusable
// builtin-name constants (see qnameName).
var decimalName = xsd.QName{Space: xsd.XMLSchemaNS, Local: "decimal"}

// maxFormStates caps the program-counter tuples searchForms generates, a tuple
// already visited counted again each time a step regenerates it. At the cap the
// search answers formsUndecided, so pattern steps whose product needs more
// exclude nothing. It counts tuples, never time.
const maxFormStates = 1 << 16

// formsAlphabet holds every rune decimal's lexical space spells a form with
// (Datatypes §3.3.3.1, `(\+|-)?([0-9]+(\.[0-9]*)?|\.[0-9]+)`), so a search over
// it reaches every form the forms program admits.
const formsAlphabet = "0123456789+-."

// patternForms decides a base's pattern steps against one decimal-family
// {value}, one step at a time in EffectiveFacets order. progs[0] is the
// program of the value's lexical forms and every later entry one pattern step's
// program; nil progs means the base's patterns are not decided for this {value}.
type patternForms struct {
	normalized string
	progs      []*syntax.Prog
}

// newPatternForms prepares the decision for normalized, an own bound {value}
// after the base's whiteSpace, against base's pattern steps. It decides only
// when base has atomic {variety} and xs:decimal as its {primitive type
// definition}, the case where decimal's lexical space (Datatypes §3.3.3.1) is
// the base's lexical space before its pattern facets, and only for a
// normalized that grammar admits. Otherwise, or when base's {variety} or
// {primitive type definition} cannot be read, the result decides nothing. The
// caller has parsed normalized through the base's governing Mapping, whose
// Parse rejects a lexical outside the lexical space it maps, and a type with
// xs:decimal as its primitive has a lexical space inside decimal's, so the
// grammar refuses normalized only for a Backend that breaks that contract.
func newPatternForms(r xsd.TypeResolver, base *xsd.SimpleType, normalized string) patternForms {
	variety, err := base.Variety(r)
	if err != nil {
		return patternForms{}
	}
	if _, ok := variety.(xsd.Atomic); !ok {
		return patternForms{}
	}
	primitive, err := base.Primitive(r)
	if err != nil || primitive == nil || primitive.Name() != decimalName {
		return patternForms{}
	}
	forms, ok := decimalFormsRE(normalized)
	if !ok {
		return patternForms{}
	}
	prog, ok := compileProg(forms)
	if !ok {
		return patternForms{}
	}
	return patternForms{normalized: normalized, progs: []*syntax.Prog{prog}}
}

// excludes adds f, one pattern step of the base whose origin o renders, to the
// steps already added, and returns a cvc-pattern-valid error when no form of
// the value matches them all. It returns nil, adding nothing, when the forms
// are not decided or a member of f does not translate (regex.Translate's
// refusals, #1474): dropping a whole step only widens the conjunction. It
// returns nil too when searchForms answers formsUndecided.
func (pf *patternForms) excludes(f xsd.Facet, o facetOrigin) error {
	if pf.progs == nil {
		return nil
	}
	step, ok := patternStepProg(f.Values())
	if !ok {
		return nil
	}
	pf.progs = append(pf.progs, step)
	if verdict, _ := searchForms(pf.progs, maxFormStates); verdict != formsEmpty {
		return nil
	}
	if len(pf.progs) == 2 {
		return xsderr.New(ruleCvcPatternValid, xsderr.Loc{},
			"the value %q denotes has no lexical form that matches a member of the pattern facet %s, whose {value} holds %s, but cvc-pattern-valid requires one form to match",
			pf.normalized, o.relation(), quoteMembers(f.Values()))
	}
	return xsderr.New(ruleCvcPatternValid, xsderr.Loc{},
		"the value %q denotes has no lexical form that matches every earlier pattern facet and a member of the pattern facet %s, whose {value} holds %s, but cvc-pattern-valid requires one form to match every pattern facet",
		pf.normalized, o.relation(), quoteMembers(f.Values()))
}

// decimalFormsRE returns an RE2 expression matching exactly the strings of
// decimal's lexical space (Datatypes §3.3.3.1) that denote the value normalized
// denotes, and false when normalized is not in that lexical space. A form
// varies only by sign, leading zeros of the integral part, and the decimal
// point and trailing zeros of the fractional part; zero alone takes either
// sign.
func decimalFormsRE(normalized string) (string, bool) {
	rest := normalized
	negative := false
	if rest != "" && (rest[0] == '+' || rest[0] == '-') {
		negative = rest[0] == '-'
		rest = rest[1:]
	}
	intPart, fracPart, _ := strings.Cut(rest, ".")
	if strings.Trim(intPart+fracPart, "0123456789") != "" || intPart+fracPart == "" {
		return "", false
	}
	i := strings.TrimLeft(intPart, "0")
	f := strings.TrimRight(fracPart, "0")
	if i == "" && f == "" {
		return `\A(?:[+-]?(?:0+(?:\.0*)?|\.0+))\z`, true
	}
	sign := `\+?`
	if negative {
		sign = `-`
	}
	if f == "" {
		return `\A(?:` + sign + `0*` + i + `(?:\.0*)?)\z`, true
	}
	return `\A(?:` + sign + `0*` + i + `\.` + f + `0*)\z`, true
}

// patternStepProg builds the program of one pattern step, the alternation of
// its members (§4.3.4.2), each translated as newPatternFacet translates it. It
// answers false when a member does not translate or parse, or the step does not
// compile.
func patternStepProg(members []string) (*syntax.Prog, bool) {
	if len(members) == 0 {
		return nil, false
	}
	alt := &syntax.Regexp{Op: syntax.OpAlternate}
	for _, p := range members {
		goRE, err := regex.Translate(p, regex.FlavorXSD, "")
		if err != nil {
			return nil, false
		}
		re, err := syntax.Parse(goRE, syntax.Perl)
		if err != nil {
			return nil, false
		}
		alt.Sub = append(alt.Sub, re)
	}
	return compileRegexp(alt)
}

// compileProg parses and compiles expr as regexp.Compile does.
func compileProg(expr string) (*syntax.Prog, bool) {
	re, err := syntax.Parse(expr, syntax.Perl)
	if err != nil {
		return nil, false
	}
	return compileRegexp(re)
}

// compileRegexp simplifies and compiles re as regexp.Compile does.
func compileRegexp(re *syntax.Regexp) (*syntax.Prog, bool) {
	prog, err := syntax.Compile(re.Simplify())
	if err != nil {
		return nil, false
	}
	return prog, true
}

// formsVerdict is searchForms' answer.
type formsVerdict int

const (
	// formsUndecided: the search met an instruction it does not model, or
	// generated maxFormStates tuples, before it finished.
	formsUndecided formsVerdict = iota
	// formsEmpty: no string over formsAlphabet matches every program.
	formsEmpty
	// formsFound: the witness string matches every program.
	formsFound
)

// productNode is one tuple of searchForms' breadth-first search: one program
// counter per program, before its epsilon closure; whether no rune has been
// read yet, where \A holds; and the node and rune it was reached from, which
// spell the witness.
type productNode struct {
	pcs    []uint32
	start  bool
	parent int
	r      rune
}

// searchForms decides whether some string over formsAlphabet matches every
// program in progs, breadth-first over tuples of their program counters, and
// returns the shortest such string when one does. It generates at most budget
// tuples, the first one and every successor tuple included, whether or not that
// tuple was already visited, so both its time and its memory are bounded by
// budget whatever the programs' product holds: a successor tuple is generated
// one at a time by an odometer over the per-program successors, and its
// program counters are allocated only when it is new.
func searchForms(progs []*syntax.Prog, budget int) (formsVerdict, string) {
	first := productNode{pcs: make([]uint32, len(progs)), start: true, parent: -1}
	for k, p := range progs {
		first.pcs[k] = uint32(p.Start)
	}
	nodes := []productNode{first}
	key := appendNodeKey(nil, first.start, first.pcs)
	seen := map[string]bool{string(key): true}
	generated := 1
	pcs := make([]uint32, len(progs))
	for i := 0; i < len(nodes); i++ {
		n := nodes[i]
		accepts, ok := productAccepts(progs, n)
		if !ok {
			return formsUndecided, ""
		}
		if accepts {
			return formsFound, witness(nodes, i)
		}
		closures, ok := productClosures(progs, n)
		if !ok {
			return formsUndecided, ""
		}
		for _, c := range formsAlphabet {
			nexts := productSteps(progs, closures, c)
			idx := make([]int, len(nexts))
			for ok := tupleAt(nexts, idx, pcs); ok; ok = nextTuple(nexts, idx, pcs) {
				if generated >= budget {
					return formsUndecided, ""
				}
				generated++
				key = appendNodeKey(key[:0], false, pcs)
				if seen[string(key)] {
					continue
				}
				seen[string(key)] = true
				nodes = append(nodes, productNode{pcs: append([]uint32(nil), pcs...), parent: i, r: c})
			}
		}
	}
	return formsEmpty, ""
}

// productAccepts reports whether every program reaches InstMatch from n at the
// end of input; ok is false when a closure meets an unmodelled instruction.
func productAccepts(progs []*syntax.Prog, n productNode) (accepts, ok bool) {
	for k, p := range progs {
		cl, ok := closure(p, n.pcs[k], n.start, true)
		if !ok {
			return false, false
		}
		if !slicesContainsMatch(p, cl) {
			return false, true
		}
	}
	return true, true
}

// slicesContainsMatch reports whether cl holds an InstMatch of p.
func slicesContainsMatch(p *syntax.Prog, cl []uint32) bool {
	for _, pc := range cl {
		if p.Inst[pc].Op == syntax.InstMatch {
			return true
		}
	}
	return false
}

// productClosures returns, per program, the closure of n's program counter
// where a rune follows; ok is false when a closure meets an unmodelled
// instruction.
func productClosures(progs []*syntax.Prog, n productNode) ([][]uint32, bool) {
	closures := make([][]uint32, len(progs))
	for k, p := range progs {
		cl, ok := closure(p, n.pcs[k], n.start, false)
		if !ok {
			return nil, false
		}
		closures[k] = cl
	}
	return closures, true
}

// productSteps returns, per program, the program counters reading c moves its
// closure in closures to, in instruction order without repeats; a program with
// none leaves an empty entry.
func productSteps(progs []*syntax.Prog, closures [][]uint32, c rune) [][]uint32 {
	nexts := make([][]uint32, len(progs))
	for k, p := range progs {
		for _, pc := range closures[k] {
			inst := &p.Inst[pc]
			if !consumes(inst, c) || containsPC(nexts[k], inst.Out) {
				continue
			}
			nexts[k] = append(nexts[k], inst.Out)
		}
	}
	return nexts
}

// consumes reports whether the rune-reading instruction inst reads c.
func consumes(inst *syntax.Inst, c rune) bool {
	switch inst.Op {
	case syntax.InstRune, syntax.InstRune1:
		return inst.MatchRune(c)
	case syntax.InstRuneAny:
		return true
	case syntax.InstRuneAnyNotNL:
		return c != '\n'
	default:
		return false
	}
}

// containsPC reports whether pcs holds pc.
func containsPC(pcs []uint32, pc uint32) bool {
	for _, q := range pcs {
		if q == pc {
			return true
		}
	}
	return false
}

// closure returns, in the order a depth-first walk reaches them, the
// rune-reading and InstMatch instructions of p reachable from pc without
// reading a rune, where atStart says whether \A holds and atEnd whether \z
// does. ok is false when the walk meets a word-boundary test, which the search
// does not model and regex.Translate's FlavorXSD output never holds: XSD has
// no word-boundary escape, and its ^ and $ are literal characters.
func closure(p *syntax.Prog, pc uint32, atStart, atEnd bool) ([]uint32, bool) {
	var out []uint32
	visited := make([]bool, len(p.Inst))
	stack := []uint32{pc}
	for len(stack) > 0 {
		pc := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if visited[pc] {
			continue
		}
		visited[pc] = true
		inst := &p.Inst[pc]
		switch inst.Op {
		case syntax.InstAlt, syntax.InstAltMatch:
			stack = append(stack, inst.Arg, inst.Out)
		case syntax.InstCapture, syntax.InstNop:
			stack = append(stack, inst.Out)
		case syntax.InstEmptyWidth:
			holds, ok := emptyWidthHolds(syntax.EmptyOp(inst.Arg), atStart, atEnd)
			if !ok {
				return nil, false
			}
			if holds {
				stack = append(stack, inst.Out)
			}
		case syntax.InstMatch, syntax.InstRune, syntax.InstRune1, syntax.InstRuneAny, syntax.InstRuneAnyNotNL:
			out = append(out, pc)
		case syntax.InstFail:
			// A dead end: nothing to add.
		default:
			return nil, false
		}
	}
	return out, true
}

// emptyWidthHolds reports whether the zero-width assertions op holds at a
// position where atStart says whether no rune precedes and atEnd whether none
// follows. formsAlphabet holds no line break, so a line assertion holds exactly
// where its text assertion does. ok is false for a word-boundary test.
func emptyWidthHolds(op syntax.EmptyOp, atStart, atEnd bool) (holds, ok bool) {
	if op&(syntax.EmptyWordBoundary|syntax.EmptyNoWordBoundary) != 0 {
		return false, false
	}
	if op&(syntax.EmptyBeginLine|syntax.EmptyBeginText) != 0 && !atStart {
		return false, true
	}
	if op&(syntax.EmptyEndLine|syntax.EmptyEndText) != 0 && !atEnd {
		return false, true
	}
	return true, true
}

// tupleAt writes into pcs the tuple of sets that idx indexes, one entry of
// each set, and reports false, writing nothing, when a set is empty and the
// sets hold no tuple.
func tupleAt(sets [][]uint32, idx []int, pcs []uint32) bool {
	for _, set := range sets {
		if len(set) == 0 {
			return false
		}
	}
	for k, set := range sets {
		pcs[k] = set[idx[k]]
	}
	return true
}

// nextTuple advances the odometer idx over sets to the next tuple in
// lexicographic order of the entries' indices, the last set's index turning
// fastest, writes that tuple into pcs, and reports false once every tuple has
// been written.
func nextTuple(sets [][]uint32, idx []int, pcs []uint32) bool {
	for k := len(sets) - 1; k >= 0; k-- {
		idx[k]++
		if idx[k] < len(sets[k]) {
			return tupleAt(sets, idx, pcs)
		}
		idx[k] = 0
	}
	return false
}

// appendNodeKey appends to b a tuple's identity in searchForms' visited set:
// its start flag, then each program counter as four little-endian bytes.
func appendNodeKey(b []byte, start bool, pcs []uint32) []byte {
	flag := byte(0)
	if start {
		flag = 1
	}
	b = append(b, flag)
	for _, pc := range pcs {
		b = binary.LittleEndian.AppendUint32(b, pc)
	}
	return b
}

// witness spells the runes leading from the first node to nodes[i].
func witness(nodes []productNode, i int) string {
	var rs []rune
	for ; nodes[i].parent >= 0; i = nodes[i].parent {
		rs = append(rs, nodes[i].r)
	}
	for l, r := 0, len(rs)-1; l < r; l, r = l+1, r-1 {
		rs[l], rs[r] = rs[r], rs[l]
	}
	return string(rs)
}
