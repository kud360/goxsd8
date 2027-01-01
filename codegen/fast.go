package codegen

import (
	"cmp"
	"errors"
	"fmt"
	"go/format"
	"math/big"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/kud360/goxsd8/icpath"
	"github.com/kud360/goxsd8/internal/fastdecline"
	"github.com/kud360/goxsd8/internal/goshape"
	"github.com/kud360/goxsd8/internal/xmlqname"
	"github.com/kud360/goxsd8/regex"
	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xpath"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// fastFileName is the file of fast functions Generate writes beside xsd_gen.go
// in the target's package, as its doc states.
const fastFileName = "xsd_fast_gen.go"

// xmltreePath is the package each Decode function's source reads its document
// through: the Reader codec decodes through, so a document it decides is one
// codec reads alike. No Emitter's function may import it (foreignImport).
const xmltreePath = "github.com/kud360/goxsd8/parser/xmltree"

// xsderrPath is the one module package a fast function's source may import.
const xsderrPath = "github.com/kud360/goxsd8/xsderr"

// collapseSource is the fast file's whiteSpace stage: rf-whiteSpace's collapse
// (Datatypes §4.3.6) over a []byte, which writes no byte of its argument and
// allocates only for an interior run to collapse.
const collapseSource = `
// collapseWhiteSpace is the whiteSpace facet's collapse (rf-whiteSpace,
// Datatypes §4.3.6): each #x9, #xA and #xD is #x20, each run of #x20 is one,
// and none leads or trails. It returns a subslice of lexical when no interior
// run needs collapsing, and otherwise a new slice; it never writes lexical.
func collapseWhiteSpace(lexical []byte) []byte {
	start, end := 0, len(lexical)
	for start < end && isWhiteSpace(lexical[start]) {
		start++
	}
	for end > start && isWhiteSpace(lexical[end-1]) {
		end--
	}
	trimmed := lexical[start:end]
	for i, c := range trimmed {
		if isWhiteSpace(c) && (c != ' ' || isWhiteSpace(trimmed[i+1])) {
			return collapseRuns(trimmed)
		}
	}
	return trimmed
}

// collapseRuns returns trimmed, which neither starts nor ends with white
// space, with each run of #x20, #x9, #xA and #xD replaced by one #x20.
func collapseRuns(trimmed []byte) []byte {
	out := make([]byte, 0, len(trimmed))
	for i, c := range trimmed {
		if !isWhiteSpace(c) {
			out = append(out, c)
			continue
		}
		if !isWhiteSpace(trimmed[i-1]) {
			out = append(out, ' ')
		}
	}
	return out
}

`

// replaceSource is the fast file's whiteSpace stage replace: rf-whiteSpace's
// replace (Datatypes §4.3.6) over a []byte, which writes no byte of its
// argument and allocates only where it holds a #x9, #xA or #xD.
const replaceSource = `
// replaceWhiteSpace is the whiteSpace facet's replace (rf-whiteSpace,
// Datatypes §4.3.6): each #x9, #xA and #xD is #x20. It returns lexical itself
// when it holds none of them, and otherwise a new slice; it never writes
// lexical.
func replaceWhiteSpace(lexical []byte) []byte {
	var out []byte
	for i, c := range lexical {
		if c == ' ' || !isWhiteSpace(c) {
			continue
		}
		if out == nil {
			out = append([]byte(nil), lexical...)
		}
		out[i] = ' '
	}
	if out == nil {
		return lexical
	}
	return out
}
`

// whiteSpaceSource is the fast file's test of one byte against XML 1.0's [3]
// S, which collapseSource, replaceSource, elementOnlySource and listSource
// call. It spells S's four characters itself, in every fast file generated
// from it, rather than reading internal/xmlchar.IsS: a generated file lives
// in its caller's module, where Go's internal rule forbids that import, and
// foreignImport admits no module package but xsderr to a fast function. The
// generated copies carry no reason of their own; this one is theirs.
const whiteSpaceSource = `
// isWhiteSpace reports whether c is #x20, #x9, #xA or #xD.
func isWhiteSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}
`

// patternRuleSource is the rule of the fast file's pattern stages, a chain's
// and a list's alike.
const patternRuleSource = `
// rulePatternValid is pattern Valid (Datatypes §4.3.4.4).
const rulePatternValid xsderr.Rule = "cvc-pattern-valid"
`

// integerPatternSource is an integer chain's pattern stage, formatted with the
// RE2 source regex.Translate gives for xs:integer's pattern: the one pattern
// an integerStages holds, every other pattern of its chain being one of its
// leafStages' patterns.
const integerPatternSource = `
// integerPattern is xs:integer's pattern facet, translated to RE2 at code
// generation time.
var integerPattern = regexp.MustCompile(%q)
`

// boundRulesSource is the rules of the fast file's minInclusive, minExclusive,
// maxInclusive and maxExclusive stages, whichever chain's.
const boundRulesSource = `
// ruleMinInclusiveValid is minInclusive Valid (Datatypes §4.3.10.3).
const ruleMinInclusiveValid xsderr.Rule = "cvc-minInclusive-valid"

// ruleMinExclusiveValid is minExclusive Valid (Datatypes §4.3.9.3).
const ruleMinExclusiveValid xsderr.Rule = "cvc-minExclusive-valid"

// ruleMaxInclusiveValid is maxInclusive Valid (Datatypes §4.3.7.3).
const ruleMaxInclusiveValid xsderr.Rule = "cvc-maxInclusive-valid"

// ruleMaxExclusiveValid is maxExclusive Valid (Datatypes §4.3.8.3).
const ruleMaxExclusiveValid xsderr.Rule = "cvc-maxExclusive-valid"
`

// assertionsRuleSource is the rule of the fast file's assertion stages, a
// string chain's, an integer chain's and a date chain's alike: one function
// may hold a stage per {test}, so the rule is no constant of a stage's own.
const assertionsRuleSource = `
// ruleAssertionsValid is Assertions Valid (Datatypes §4.3.13.3).
const ruleAssertionsValid xsderr.Rule = "cvc-assertions-valid"
`

// integerOfSource is the reading an integer condition, an assertion stage's, a
// type's assertion's or a {test}'s, makes of a constant and, in an integer chain,
// of the lexical, and a scaleLimit's stage of its limit.
const integerOfSource = `
// integerOf returns the integer lexical spells, however many digits it has:
// lexical is an optional sign and decimal digits, as each caller holds, so
// SetString always reads it.
func integerOf(lexical string) *big.Int {
	n, _ := new(big.Int).SetString(lexical, 10)
	return n
}
`

// compareIntegerSource is the comparison an integer chain's value stages
// make of a lexical with a bound's or a member's canonical integer.
const compareIntegerSource = `
// compareInteger answers -1, 0 or +1 as the value of lexical, which matches
// integerPattern, is less than, equal to or greater than bound, a canonical
// integer. It reads sign and digits and converts neither, so no magnitude
// overflows: a longer magnitude, leading zeros stripped, is the greater one,
// and zero has no sign.
func compareInteger(lexical []byte, bound string) int {
	negative := lexical[0] == '-'
	if negative || lexical[0] == '+' {
		lexical = lexical[1:]
	}
	for len(lexical) > 1 && lexical[0] == '0' {
		lexical = lexical[1:]
	}
	if len(lexical) == 1 && lexical[0] == '0' {
		negative = false
	}
	boundNegative := bound[0] == '-'
	if boundNegative {
		bound = bound[1:]
	}
	sign := 1
	if negative {
		sign = -1
	}
	if negative != boundNegative {
		return sign
	}
	if len(lexical) != len(bound) {
		return sign * cmp.Compare(len(lexical), len(bound))
	}
	for i := range len(lexical) {
		if lexical[i] != bound[i] {
			return sign * cmp.Compare(lexical[i], bound[i])
		}
	}
	return 0
}
`

// compareDecimalSource is the comparison a decimal chain's value stages make,
// in xs:decimal's value space, of a lexical the Emitter's function accepted
// with a bound's or a member's canonical decimal.
const compareDecimalSource = `
// compareDecimal answers -1, 0 or +1 as the value of lexical, which is in
// xs:decimal's lexical space, is less than, equal to or greater than bound, a
// canonical decimal. It reads sign, integer digits and fractional digits and
// converts none, so no magnitude overflows: leading integer zeros and trailing
// fractional zeros stripped, a longer integer part is the greater magnitude,
// equal ones compare digit by digit and then their fractions likewise, a
// fraction extending another being the greater, and zero has no sign.
func compareDecimal(lexical []byte, bound string) int {
	negative := lexical[0] == '-'
	if negative || lexical[0] == '+' {
		lexical = lexical[1:]
	}
	whole, fraction := lexical, lexical[len(lexical):]
	for i, c := range lexical {
		if c == '.' {
			whole, fraction = lexical[:i], lexical[i+1:]
		}
	}
	for len(whole) > 0 && whole[0] == '0' {
		whole = whole[1:]
	}
	for len(fraction) > 0 && fraction[len(fraction)-1] == '0' {
		fraction = fraction[:len(fraction)-1]
	}
	if len(whole) == 0 && len(fraction) == 0 {
		negative = false
	}
	boundNegative := bound[0] == '-'
	if boundNegative {
		bound = bound[1:]
	}
	boundWhole, boundFraction := bound, ""
	for i := range len(bound) {
		if bound[i] == '.' {
			boundWhole, boundFraction = bound[:i], bound[i+1:]
		}
	}
	if boundWhole == "0" {
		boundWhole = ""
	}
	sign := 1
	if negative {
		sign = -1
	}
	if negative != boundNegative {
		return sign
	}
	if len(whole) != len(boundWhole) {
		return sign * cmp.Compare(len(whole), len(boundWhole))
	}
	for i := range len(whole) {
		if whole[i] != boundWhole[i] {
			return sign * cmp.Compare(whole[i], boundWhole[i])
		}
	}
	for i := range min(len(fraction), len(boundFraction)) {
		if fraction[i] != boundFraction[i] {
			return sign * cmp.Compare(fraction[i], boundFraction[i])
		}
	}
	return sign * cmp.Compare(len(fraction), len(boundFraction))
}
`

// instantSource is the timeline a date or time chain's bound, enumeration and
// assertion stages, a list's timed check (listCheck) over such an item,
// compareDuration and a timelineKey place a value on (Datatypes §E.3.4), which
// compareInstantSource's compareInstant and compareDurationSource's
// compareDuration order, an assertion stage by big.Rat's Cmp, and a timelineKey
// holds as its RatString.
const instantSource = `
// instant answers timeOnTimeline (vp-dt-timeOnTimeline, Datatypes §E.3.4) of
// the value whose properties are given, a nil pointer being an absent one, as
// seconds from 1970-01-01T00:00:00Z: each absent property filled from
// 1972-12-31T00:00:00, an absent day being the last of the (year, month) it
// fills, and the timezoneOffset, in minutes, subtracted where present. The
// year and the seconds are exact, so no year overflows.
func instant(year *big.Int, month, day, hour, minute *uint8, second *big.Rat, offset *int16) *big.Rat {
	y := big.NewInt(1972)
	if year != nil {
		y = year
	}
	m := int64(12)
	if month != nil {
		m = int64(*month)
	}
	divides := func(n int64) bool { return new(big.Int).Rem(y, big.NewInt(n)).Sign() == 0 }
	d := int64(31)
	switch {
	case day != nil:
		d = int64(*day)
	case m == 4 || m == 6 || m == 9 || m == 11:
		d = 30
	case m == 2 && divides(4) && (!divides(100) || divides(400)):
		d = 29
	case m == 2:
		d = 28
	}
	// The day count runs from 1970-01-01 in the proleptic Gregorian
	// calendar, its years taken from March so that a leap day ends one, each
	// era of 400 years holding 146097 days.
	shifted := new(big.Int).Set(y)
	march := m - 3
	if m <= 2 {
		shifted.Sub(shifted, big.NewInt(1))
		march = m + 9
	}
	era, rem := new(big.Int).DivMod(shifted, big.NewInt(400), new(big.Int))
	yoe := rem.Int64()
	doe := yoe*365 + yoe/4 - yoe/100 + (153*march+2)/5 + d - 1
	days := new(big.Int).Mul(era, big.NewInt(146097))
	days.Add(days, big.NewInt(doe-719468))
	at := new(big.Rat).SetInt(days.Mul(days, big.NewInt(86400)))
	if hour != nil {
		at.Add(at, big.NewRat(int64(*hour)*3600, 1))
	}
	if minute != nil {
		at.Add(at, big.NewRat(int64(*minute)*60, 1))
	}
	if second != nil {
		at.Add(at, second)
	}
	if offset != nil {
		at.Sub(at, big.NewRat(int64(*offset)*60, 1))
	}
	return at
}
`

// instantKeySource is the Go type a timelineKey holds a value in.
const instantKeySource = `
// instantKey is a value of a date or time type as a key-sequence holds it: at,
// the RatString of its timeOnTimeline, as instant answers it, and zoned,
// whether it carries a timezoneOffset.
type instantKey struct {
	at    string
	zoned bool
}
`

// compareInstantSource is the order a date or time chain's bound and
// enumeration stages, and a list's timed check (listCheck) over such an item,
// compare a value and a bound's {value} or a member in, on the timeline
// instantSource's instant answers (Datatypes §D.2.1), deciding as strict's
// cmpInstants does.
const compareInstantSource = `
// temporalValue is a value of a date or time type as compareInstant compares
// it: its timeOnTimeline, as instant answers it, and whether it carries a
// timezoneOffset.
type temporalValue struct {
	at    *big.Rat
	zoned bool
}

// compareInstant answers -1, 0 or +1, ok true, as the value whose
// timeOnTimeline is v is less than, equal to or greater than the bound or
// member whose timeOnTimeline is bound, in the order of Datatypes §D.2.1, vZoned and
// boundZoned stating which of the two carries a timezoneOffset. Where both or
// neither do, it is their timelines' order. Where one does, the other is
// imputed +14:00 and -14:00, each of which moves v 14 hours against bound one
// way or the other, and the order is the one both imputations give; ok is
// false, the two incomparable, where they give different ones, one of them
// equal among them.
func compareInstant(v, bound *big.Rat, vZoned, boundZoned bool) (order int, ok bool) {
	if vZoned == boundZoned {
		return v.Cmp(bound), true
	}
	window := big.NewRat(14*60*60, 1)
	early := new(big.Rat).Sub(v, window).Cmp(bound)
	late := new(big.Rat).Add(v, window).Cmp(bound)
	if early != late {
		return 0, false
	}
	return early, true
}
`

// compareDurationSource is the order the bound stages of a chain over
// xs:duration's datatype struct compare a value and a bound's {value} in,
// the one the package doc's "# The Emitter seam" states, deciding as
// strict's durationVal.Cmp does, on the timeline instantSource's instant
// answers.
const compareDurationSource = `
// compareDuration answers -1, 0 or +1, ok true, as the duration of months
// and seconds is less than, equal to or greater than the bound of boundMonths
// and boundSeconds in the order of Datatypes §3.3.6.1: each added to
// 1696-09-01, 1697-02-01, 1903-03-01 and 1903-07-01, its months to the year
// and month, which day 1 of every month keeps, and its seconds to the
// timeline instant answers for that day, the order being the one all four
// give; ok is false, the two incomparable, where two of them give different
// ones, or where all four give 0 and the two are not identical, their Months
// or their Seconds differing, as §3.3.6.1 makes two durations equal only
// where they are identical. The years and the seconds are exact, so no field
// overflows.
func compareDuration(months *big.Int, seconds *big.Rat, boundMonths *big.Int, boundSeconds *big.Rat) (order int, ok bool) {
	// at is the timeline of the reference year, month added months and
	// seconds, its month counted from 0 for January.
	at := func(year, month int64, months *big.Int, seconds *big.Rat) *big.Rat {
		index := new(big.Int).Add(big.NewInt(year*12+month), months)
		y, m := new(big.Int).DivMod(index, big.NewInt(12), new(big.Int))
		month1, day := uint8(m.Int64()+1), uint8(1)
		return new(big.Rat).Add(instant(y, &month1, &day, nil, nil, nil, nil), seconds)
	}
	for i, ref := range [...][2]int64{{1696, 8}, {1697, 1}, {1903, 2}, {1903, 6}} {
		got := at(ref[0], ref[1], months, seconds).Cmp(at(ref[0], ref[1], boundMonths, boundSeconds))
		if i > 0 && got != order {
			return 0, false
		}
		order = got
	}
	if order == 0 && (months.Cmp(boundMonths) != 0 || seconds.Cmp(boundSeconds) != 0) {
		return 0, false
	}
	return order, true
}
`

// comparePrecisionDecimalSource is the order a precisionDecimal chain's bound
// and enumeration stages compare a value with a bound's {value} or a member in,
// deciding as strict's precisionDecimalVal.Cmp does, formatted with goSource's
// spelling of goshape.PrecisionDecimalTarget's struct.
const comparePrecisionDecimalSource = `
// comparePrecisionDecimal answers -1, 0 or +1, ok true, as v is less than,
// equal to or greater than bound in the order of xsd-precisionDecimal §3.1:
// negativeInfinity, then every numerical value by its ·numericalValue·, the two
// zeros equal and ·scale· not read, then positiveInfinity; ok is false, the two
// incomparable, where either is notANumber. Two finite values of one sign order
// by the power of ten of their leading digit, held in a big.Int, and, where
// that is one power, by their digits from that one on, trailing zeros aside, so
// no power of ten is built and no exponent overflows.
func comparePrecisionDecimal(v, bound %[1]s) (order int, ok bool) {
	if v.Signed == nil || bound.Signed == nil {
		return 0, false
	}
	// rank is -2, -1, 0, +1 or +2 for negativeInfinity, a negative value, a
	// zero, a positive value and positiveInfinity.
	rank := func(x %[1]s) int {
		r := 2
		if x.Signed.Finite != nil {
			r = x.Signed.Finite.Coefficient.Sign()
		}
		if x.Signed.Negative {
			return -r
		}
		return r
	}
	r := rank(v)
	if other := rank(bound); r != other {
		return cmp.Compare(r, other), true
	}
	if r != 1 && r != -1 {
		return 0, true
	}
	digits, boundDigits := v.Signed.Finite.Coefficient.String(), bound.Signed.Finite.Coefficient.String()
	power := new(big.Int).Sub(big.NewInt(int64(len(digits))), &v.Signed.Finite.Scale)
	boundPower := new(big.Int).Sub(big.NewInt(int64(len(boundDigits))), &bound.Signed.Finite.Scale)
	if c := power.Cmp(boundPower); c != 0 {
		return r * c, true
	}
	return r * strings.Compare(strings.TrimRight(digits, "0"), strings.TrimRight(boundDigits, "0")), true
}
`

// countDigitsSource is the count an integer chain's and a decimal chain's
// digits stages make of a lexical, and the rules they charge.
const countDigitsSource = `
// ruleTotalDigitsValid is totalDigits Valid (Datatypes §4.3.11.3).
const ruleTotalDigitsValid xsderr.Rule = "cvc-totalDigits-valid"

// ruleFractionDigitsValid is fractionDigits Valid (Datatypes §4.3.12.3).
const ruleFractionDigitsValid xsderr.Rule = "cvc-fractionDigits-valid"

// countDigits answers the total and fraction digits codec's runtime path
// counts for the value of lexical, which is in xs:decimal's lexical space. It
// reads sign, integer digits and fractional digits and converts none: leading
// integer zeros and trailing fractional zeros stripped, total is the digits
// left, and 1 for zero, and fraction the fractional digits left.
func countDigits(lexical []byte) (total, fraction int) {
	if lexical[0] == '-' || lexical[0] == '+' {
		lexical = lexical[1:]
	}
	whole, frac := lexical, lexical[len(lexical):]
	for i, c := range lexical {
		if c == '.' {
			whole, frac = lexical[:i], lexical[i+1:]
		}
	}
	for len(frac) > 0 && frac[len(frac)-1] == '0' {
		frac = frac[:len(frac)-1]
	}
	for len(whole) > 0 && whole[0] == '0' {
		whole = whole[1:]
	}
	total = len(whole) + len(frac)
	if total == 0 {
		total = 1
	}
	return total, len(frac)
}
`

// entrySource is the document stage every Decode function shares, formatted
// with the XML Schema Instance namespace name. Each test a Decode function
// makes is a gate of the package doc's "# The Emitter seam": a document
// failing one is undecided, never charged.
//
// GAP(xml): admitted, an elementOnly's, a choiceContent's, a
// flattenedContent's, an emptyContent's or a simpleContentRoot's DecodeN after
// it, the decode function of each nestedVariety one of the first three's
// DecodeN calls, that of a nillableChild and the isNilled it and a nillable
// document element's DecodeN call, the rawElement a wildcardContent's DecodeN,
// or a wildcardChild's decode function, holds a child by, the laxAttributeTest
// the first makes of one in its raw case and the admitted leafContent calls for
// the second, and rawContent and rawSkipped, which hold an anyTypeRoot's
// document element, an anyTypeChild's or a wildcardChild's element and each
// element in it by rawElement, rawContent after its own laxAttributeTest, read
// the attributes the Reader reports, which hold no attribute default (package
// github.com/kud360/goxsd8/parser/xmltree's doc), so a Decode function decides
// a document whose DOCTYPE defaults an attribute as codec.Decode decodes it, as
// if the attribute were absent (#2073).
const entrySource = `
// errUndecided is the error of each Decode function on a document it does
// not decide. It wraps errors.ErrUnsupported alone and is no verdict on the
// document: codec.Decode gives that.
var errUndecided = fmt.Errorf("the generated fast path does not decide this document, codec.Decode does: %%w", errors.ErrUnsupported)

// xsiNamespace is the XML Schema Instance namespace name.
const xsiNamespace = %q

// admitted reports whether the start tag e has the expanded name {space}local
// and carries no attribute but xsi:schemaLocation,
// xsi:noNamespaceSchemaLocation and those whose expanded names uses holds,
// each a namespace name and a local name.
func admitted(e *xmltree.StartElement, space, local string, uses ...[2]string) bool {
	if e.Name().Space() != space || e.Name().Local() != local {
		return false
	}
	for _, a := range e.Attributes() {
		name := a.Name()
		if name.Space() == xsiNamespace && (name.Local() == "schemaLocation" || name.Local() == "noNamespaceSchemaLocation") {
			continue
		}
		if !slices.Contains(uses, [2]string{name.Space(), name.Local()}) {
			return false
		}
	}
	return true
}
`

// rootContentSource is the document stage of each Decode function of a
// simpleRoot, a listRoot or a unionRoot, which runs ahead of its decodeN.
const rootContentSource = `
// rootContent returns the character content of data's document element, its
// start tag and the Reader that read data to its end, ok true, when data is a
// well-formed document whose document element has the expanded name
// {space}local (cvc-elt clause 1), carries no attribute but those admitted
// passes over given uses (cvc-elt clauses 3 and 4, cvc-type clause 3.1.1), and
// holds no element (cvc-type clause 3.1.2); ok is false for any other data.
func rootContent(data []byte, space, local string, uses ...[2]string) (content []byte, root *xmltree.StartElement, r *xmltree.Reader, ok bool) {
	r = xmltree.NewReader("", bytes.NewReader(data))
	inRoot := false
	for {
		n, err := r.Token()
		if errors.Is(err, io.EOF) {
			return content, root, r, true
		}
		if err != nil {
			return nil, nil, nil, false
		}
		switch n := n.(type) {
		case *xmltree.StartElement:
			if inRoot || !admitted(n, space, local, uses...) {
				return nil, nil, nil, false
			}
			root, inRoot = n, true
		case *xmltree.CharData:
			if inRoot {
				content = append(content, n.Data()...)
			}
		case *xmltree.EndElement:
			inRoot = false
		}
	}
}
`

// elementOnlySource is the test the Decode function of an elementOnly, a
// choiceContent, a flattenedContent or a wildcardContent, and the decode
// function of each nestedContent, nestedChoice or nestedFlattened one of
// the first three calls, makes of each character data run between its
// element's children, where that content is not mixed.
const elementOnlySource = `
// whiteSpaceOnly reports whether every character of data is #x20, #x9, #xA
// or #xD: XML 1.0's [3] S.
func whiteSpaceOnly(data string) bool {
	for i := range len(data) {
		if !isWhiteSpace(data[i]) {
			return false
		}
	}
	return true
}
`

// nodeReaderSource is the reader each rendered function but an entry DecodeN
// and rootContent reads an element from, held once for them all.
const nodeReaderSource = `
// nodeReader is what a decode function reads an element's content from: the
// document's Reader, or a replay of nodes read from it.
type nodeReader interface {
	// Token returns the next node, and an error where there is none.
	Token() (xmltree.Node, error)
	// HasUnparsedEntity reports whether the document read declares an unparsed
	// entity of name.
	HasUnparsedEntity(name string) bool
}
`

// runReaderSource is the read each decode function of mixed content makes of its
// element's content, held once for them all.
const runReaderSource = `
// runReader reads the content of one element of mixed content from r, each run
// of character data whole: next is the start or end tag behind the run last
// read, nil once token has returned it.
type runReader struct {
	r    nodeReader
	next xmltree.Node
}

// token returns the tag the last run ended at, where no call has returned it
// yet, and otherwise the next node of the Reader.
func (t *runReader) token() (xmltree.Node, error) {
	if n := t.next; n != nil {
		t.next = nil
		return n, nil
	}
	return t.r.Token()
}

// run returns the character data the Reader reads before its next start or end
// tag, "" for none, joined across every comment, processing instruction and
// CDATA section boundary, and leaves that tag for token. ok is false where the
// Reader faults, the caller then reading no further.
func (t *runReader) run() (text string, ok bool) {
	var data []byte
	for {
		n, err := t.r.Token()
		if err != nil {
			return "", false
		}
		switch n := n.(type) {
		case *xmltree.CharData:
			data = append(data, n.Data()...)
		case *xmltree.StartElement, *xmltree.EndElement:
			t.next = n
			return string(data), true
		}
	}
}
`

// rawElementSource is the start of the raw hold the DecodeN of each
// wildcardContent makes of its child, a wildcardChild's decode function of a
// leafMatch's, and rawContent and rawSkipped of each element they hold, formatted
// with the names the walk claimed for AnyElement, AnyAttribute and
// AnyNamespace, in that order: the fields codec.Decode fills from the start
// tag of a wildcard's child, read as codec's rawShape.readContent and
// rawNamespaces read them.
const rawElementSource = `
// rawElement returns the %[1]s holding the start tag n raw, as codec.Decode
// holds a wildcard's child and package github.com/kud360/goxsd8/codegen's doc
// states under "xs:anyType": its expanded name, attributes and in-scope
// namespace bindings, its Text and Children left empty.
func rawElement(n *xmltree.StartElement) %[1]s {
	e := %[1]s{Space: n.Name().Space(), Local: n.Name().Local()}
	for _, a := range n.Attributes() {
		e.Content.Attributes = append(e.Content.Attributes, %[2]s{Space: a.Name().Space(), Local: a.Name().Local(), Value: a.Value()})
	}
	if space, _ := n.LookupPrefix(""); space != "" {
		e.Content.Namespaces = append(e.Content.Namespaces, %[3]s{Space: space})
	}
	for _, b := range n.InScopePrefixes() {
		if b.Prefix() == "xml" {
			continue
		}
		e.Content.Namespaces = append(e.Content.Namespaces, %[3]s{Prefix: b.Prefix(), Space: b.URI()})
	}
	return e
}
`

// rawContentSource is the raw hold of an element whose content the fast file
// holds at any depth, rendered as rawContent, for an anyTypeRoot's document
// element, each anyTypeChild's element and each a wildcardChild's laxWildcard
// or namedWildcard holds, by rawContentOf, and as rawSkipped, for each a
// wildcardChild's skipWildcard holds, by rawSkippedOf: formatted with the
// names the walk claimed for AnyType and AnyChild, in that order, then with
// the statements run on the start tag n and those run on a start tag t in n
// ahead of what is held of it, each leaving undecided what they refuse, ""
// for none, the call that reads t's element through its end tag, returning the
// variable c, and c as an expression of AnyElement, and the function's
// parameters behind n, its name and the end of its doc comment, which states
// what those statements test.
const rawContentSource = `
// %[8]s returns, from the start tag n the reader r has just read through
// its end tag, the %[1]s holding n's content raw, as codec.Decode holds the
// content of an element of type xs:anyType and package
// github.com/kud360/goxsd8/codegen's doc states under "xs:anyType": the
// Attributes and Namespaces rawElement holds, Text, the character data
// before the first child, and one %[2]s per child, its Element holding the
// child's expanded name and its content raw too, and its Tail the character
// data after it, before the next child or n's end tag, each adjacent run of
// character data joined. It answers ok false, and the zero
// %[1]s, %[9]s
func %[8]s(r nodeReader, n *xmltree.StartElement%[7]s) (%[1]s, bool) {
	var zero %[1]s
%[3]s	v := rawElement(n).Content
	// text gathers the character data due at tail: v's Text, then the last
	// child's Tail.
	var text []byte
	tail := &v.Text
	for {
		t, err := r.Token()
		if err != nil {
			return zero, false
		}
		switch t := t.(type) {
		case *xmltree.CharData:
			text = append(text, t.Data()...)
		case *xmltree.StartElement:
%[4]s			*tail = string(text)
			text = text[:0]
			c, ok := %[5]s
			if !ok {
				return zero, false
			}
			v.Children = append(v.Children, %[2]s{Element: %[6]s})
			tail = &v.Children[len(v.Children)-1].Tail
		case *xmltree.EndElement:
			*tail = string(text)
			return v, true
		}
	}
}
`

// rawContentRefusals ends rawContent's doc comment.
const rawContentRefusals = `where n or an element in it, as package
// github.com/kud360/goxsd8/codegen's doc states under "The Emitter seam",
// carries an attribute in the XML Schema Instance namespace but
// xsi:schemaLocation and xsi:noNamespaceSchemaLocation, or one that is not
// decided valid against the top-level attribute declaration that names it,
// its governing one (key-governing-ad clause 3), where an element in n is not
// decided valid against the top-level element declaration that names it, its
// governing one (key-governing-ed clause 3), and where r faults, its caller
// then reading r no further. parent is the element holding n. Where r is a
// replay, whose caller discards what this returns, the Element of a child
// holdMatch decides is the zero one.`

// rawSkippedRefusals ends rawSkipped's doc comment.
const rawSkippedRefusals = `where r faults, its caller then reading r no further. It tests no
// attribute and no expanded name: a skip wildcard's child and each element in
// it are not assessed (cvc-assess-elt clause 2).`

// rawContentOf returns rawContentSource formatted as rawContent, with raw's
// names, of a hold of the attributes attributes, the leaf of the i-th of whose
// matches fns[i] maps: self is n's element; laxAttributeTest tests the names
// attributes refuses, and each match's value is checked by its function
// (cvc-attribute clauses 3 and 4) and what that maps it to tested or recorded
// on self by its roleTests; and child names the decode function of each child
// and then, where it has one, its name test, as renderFast's wildcardFunction
// returns them.
func rawContentOf(raw rawNames, attributes declaredAttributes, fns, child []string) string {
	tests := selfSource(true) + laxAttributeTest(attributes.refused, nestedUndecided)
	if len(attributes.matches) > 0 {
		var cases strings.Builder
		for i, m := range attributes.matches {
			fmt.Fprintf(&cases, "\t\tcase [2]string{%q, %q}:\n%s", m.name.Space, m.name.Local, attributeMatchCheck(m, fns[i], selfName, nestedUndecided, 3))
		}
		tests += fmt.Sprintf("\tfor _, a := range n.Attributes() {\n\t\tswitch [2]string{a.Name().Space(), a.Name().Local()} {\n%s\t\t}\n\t}\n", cases.String())
	}
	refuses := ""
	if len(child) > 1 {
		refuses = fmt.Sprintf("\t\t\tif !%s(t) {\n\t\t\t\treturn %s\n\t\t\t}\n", child[1], nestedUndecided)
	}
	return fmt.Sprintf(rawContentSource, raw.anyType, raw.child, tests, refuses, child[0]+"(r, t, "+selfName+")", "c", contextParameters(true, false), rawContentName, rawContentRefusals)
}

// rawContentName is the name of the function rawContentOf renders.
const rawContentName = "rawContent"

// rawSkippedOf returns rawContentSource formatted as rawSkipped, with raw's
// names and no test.
func rawSkippedOf(raw rawNames) string {
	element := raw.element + "{Space: t.Name().Space(), Local: t.Name().Local(), Content: c}"
	return fmt.Sprintf(rawContentSource, raw.anyType, raw.child, "", "", "rawSkipped(r, t)", element, "", "rawSkipped", rawSkippedRefusals)
}

// characterContentSource is the read leafContent, and the decode function of a
// nillableChild or of a tabledChild, makes of the character content of a child
// of a simple type.
const characterContentSource = `
// characterContent returns the character content of the element whose start tag
// the reader r has just read, reading r through its end tag, ok true, where that
// element holds no element (cvc-type clause 3.1.2); ok is false for any other
// and where r faults, its caller then reading r no further.
func characterContent(r nodeReader) (content []byte, ok bool) {
	for {
		t, err := r.Token()
		if err != nil {
			return nil, false
		}
		switch t := t.(type) {
		case *xmltree.StartElement:
			return nil, false
		case *xmltree.CharData:
			content = append(content, t.Data()...)
		case *xmltree.EndElement:
			return content, true
		}
	}
}
`

// isNilledSource is the test the decode function of a nillableChild, and the
// DecodeN of a nillable document element, makes of its element's start tag,
// formatted with the name of the function mapping an xs:boolean lexical, as
// nillableWrap's xsiNil gives it.
const isNilledSource = `
// isNilled reports whether an element of a declaration with {nillable} true
// whose start tag is e is nilled (key-nilled, Structures §3.3.4.3): whether e
// carries xsi:nil whose value, mapped as an xs:boolean's, is true. ok is false
// where that mapping rejects the value.
func isNilled(e *xmltree.StartElement) (nilled, ok bool) {
	for _, a := range e.Attributes() {
		if a.Name().Space() == xsiNamespace && a.Name().Local() == "nil" {
			v, err := %s([]byte(a.Value()))
			return v, err == nil
		}
	}
	return false, true
}
`

// noContentSource is the read a nestedEmpty's decode function makes of its
// element's content, and a nillableChild's, and the DecodeN of a nillable
// document element of complex type, of a nilled one's.
const noContentSource = `
// noContent reports whether the element whose start tag the reader r has just
// read holds no element and no character, white space included, reading r
// through its end tag: a comment, a processing instruction and an empty CDATA
// section are none. It is false for any other and where r faults, its caller
// then reading r no further.
func noContent(r nodeReader) bool {
	for {
		t, err := r.Token()
		if err != nil {
			return false
		}
		switch t := t.(type) {
		case *xmltree.StartElement:
			return false
		case *xmltree.CharData:
			if t.Data() != "" {
				return false
			}
		case *xmltree.EndElement:
			return true
		}
	}
}
`

// idTableSource is the table a DecodeN decides cvc-id by, its nested,
// nillableChild's, tabledChild's and wildcardChild's decode functions and
// rawContent recording in it, where a document may hold an xs:IDREF value or an
// xs:ID value off its document element (fastFunc.tabled).
const idTableSource = `
// idTable is the ID/IDREF table of one document (Structures §3.17.5.2 sic-id),
// each value recorded as it is read.
type idTable struct {
	// elements is the ordinal of the last idElement child returned, 0 before
	// the first.
	elements int
	// bound holds, by xs:ID value, the ordinal of the one element it binds.
	bound map[string]int
	// refs holds each xs:IDREF value.
	refs []string
}

// idElement is one element of the document table is of: ordinal tells it from
// each other, 0 being the document element's.
type idElement struct {
	table   *idTable
	ordinal int
}

// child returns another element of e's document, one e holds.
func (e idElement) child() idElement {
	e.table.elements++
	return idElement{table: e.table, ordinal: e.table.elements}
}

// bind records that the xs:ID value id binds e, false where it binds another
// element already, which no value read later mends (cvc-id clause 2).
func (e idElement) bind(id string) bool {
	if bound, ok := e.table.bound[id]; ok {
		return bound == e.ordinal
	}
	if e.table.bound == nil {
		e.table.bound = make(map[string]int)
	}
	e.table.bound[id] = e.ordinal
	return true
}

// refer records the xs:IDREF value idref, whichever element holds it.
func (e idElement) refer(idref string) {
	e.table.refs = append(e.table.refs, idref)
}

// resolved reports, once the document is read, whether each xs:IDREF value of
// it is one an element is bound by (cvc-id clause 1).
func (t *idTable) resolved() bool {
	for _, ref := range t.refs {
		if _, ok := t.bound[ref]; !ok {
			return false
		}
	}
	return true
}
`

// attributeOfSource is the read a tabledChild's decode function makes of an
// attribute a {test} names, by which each helper below reads one.
const attributeOfSource = `
// namedAttribute is a member of an element's [inherited attributes] (Structures
// §3.3.5.6): its expanded name, a namespace name, "" for none, and a local
// name; and its value, as the Reader normalized it or the {lexical form} of
// the {value constraint} that supplied it.
type namedAttribute struct {
	name  [2]string
	value string
}

// attributeOf returns the value of the attribute of the expanded name space and
// local, no whiteSpace of its type applied: of the one the start tag n carries,
// whatever n's type makes of it, or, where it carries none, of the first of that
// name in inherited, the [inherited attributes] of n's element
// (key-cta-ta-select clause 1.1). ok is false where there is neither.
func attributeOf(n *xmltree.StartElement, inherited []namedAttribute, space, local string) (text string, ok bool) {
	for _, a := range n.Attributes() {
		if a.Name().Space() == space && a.Name().Local() == local {
			return a.Value(), true
		}
	}
	for _, a := range inherited {
		if a.name == [2]string{space, local} {
			return a.value, true
		}
	}
	return "", false
}
`

// hasAttributeSource is the test of a presenceTest.
const hasAttributeSource = `
// hasAttribute reports whether attributeOf returns an attribute, whatever its
// value.
func hasAttribute(n *xmltree.StartElement, inherited []namedAttribute, space, local string) bool {
	_, ok := attributeOf(n, inherited, space, local)
	return ok
}
`

// attributeIsSource is the test of a textTest.
const attributeIsSource = `
// attributeIs reports whether the attribute attributeOf returns has the value
// text, false where it returns none.
func attributeIs(n *xmltree.StartElement, inherited []namedAttribute, space, local, text string) bool {
	value, ok := attributeOf(n, inherited, space, local)
	return ok && value == text
}
`

// castSource is the cast each of a numberTest, a booleanTest, an intTest and an
// intPairTest makes of an attribute.
const castSource = `
// attributeCast is a cast of an attribute in a {test}: the attribute's expanded
// name, a namespace name, "" for none, and a local name; and empty, whether the
// cast of an absent one is the empty sequence, and no error (XPath 2.0 §3.10.2).
type attributeCast struct {
	name  [2]string
	empty bool
}

// castOf returns the value parse, the lexical mapping of a cast's target, gives
// the attribute attributeOf returns for c, present false where it returns none.
// It answers ok false where the cast has no value: where it raises an error,
// parse refusing the attribute, or there being none and c.empty false; and where
// parse meets a conversion fault, which castFaults tells from a refusal.
func castOf[T any](n *xmltree.StartElement, inherited []namedAttribute, c attributeCast, parse func([]byte) (T, error)) (v T, present, ok bool) {
	text, present := attributeOf(n, inherited, c.name[0], c.name[1])
	if !present {
		return v, false, c.empty
	}
	v, err := parse([]byte(text))
	return v, true, err == nil
}
`

// castFaultsSource is the test of a cast's conversion fault, which castOf leaves
// one with an error it raises.
const castFaultsSource = `
// castFaults reports whether parse returns a conversion fault on the attribute
// attributeOf returns for c: an error of no Rule, where a lexical outside the
// lexical space of the cast's target has one. An absent attribute meets none,
// whatever c.empty is.
func castFaults[T any](n *xmltree.StartElement, inherited []namedAttribute, c attributeCast, parse func([]byte) (T, error)) bool {
	text, present := attributeOf(n, inherited, c.name[0], c.name[1])
	if !present {
		return false
	}
	_, err := parse([]byte(text))
	if err == nil {
		return false
	}
	_, rejected := xsderr.RuleOf(err)
	return !rejected
}
`

// castIsSource is the test of a numberTest, a booleanTest and an intTest.
const castIsSource = `
// castIs reports whether a condition on c's value is want, one of true and
// false: true where holds answers it of the value, and false where it does not
// or where the cast is the empty sequence. Where castOf answers ok false the
// condition is neither, so that castIs is false of both.
func castIs[T any](n *xmltree.StartElement, inherited []namedAttribute, c attributeCast, parse func([]byte) (T, error), holds func(v T) bool, want bool) bool {
	v, present, ok := castOf(n, inherited, c, parse)
	return ok && (present && holds(v)) == want
}
`

// castPairIsSource is the test of an intPairTest.
const castPairIsSource = `
// castPairIs is castIs of a condition on the values of two casts, left and
// right, false where either is the empty sequence, and neither true nor false
// where castOf answers ok false of either.
func castPairIs[T any](n *xmltree.StartElement, inherited []namedAttribute, left, right attributeCast, parse func([]byte) (T, error), holds func(l, r T) bool, want bool) bool {
	l, hasLeft, leftOK := castOf(n, inherited, left, parse)
	r, hasRight, rightOK := castOf(n, inherited, right, parse)
	return leftOK && rightOK && (hasLeft && hasRight && holds(l, r)) == want
}
`

// handDownSource is the composition a decode function makes of the [inherited
// attributes] of its element's children (handedSource).
const handDownSource = `
// handDown returns the [inherited attributes] of the children of the element of
// the start tag n, whose own are inherited (Structures §3.3.5.6
// e-inherited_attributes): each attribute n carries that inheritable names, then
// each of supplied, the attributes {value constraint}s give the element, that n
// carries none of the name of, then inherited, so that the first of a name is
// the one its nearest owner has (clause 2).
func handDown(n *xmltree.StartElement, inheritable [][2]string, supplied, inherited []namedAttribute) []namedAttribute {
	var handed []namedAttribute
	for _, a := range n.Attributes() {
		if name := [2]string{a.Name().Space(), a.Name().Local()}; slices.Contains(inheritable, name) {
			handed = append(handed, namedAttribute{name: name, value: a.Value()})
		}
	}
	for _, s := range supplied {
		if !slices.ContainsFunc(handed, func(h namedAttribute) bool { return h.name == s.name }) {
			handed = append(handed, s)
		}
	}
	return append(handed, inherited...)
}
`

// leafContentSource is the read a wildcardChild's decode function makes of a
// child naming one of its leafMatches.
const leafContentSource = `
// leafContent returns, from the start tag n the reader r has just read through
// its end tag, the character content of n's element, ok true, where that
// element carries no attribute but xsi:schemaLocation and
// xsi:noNamespaceSchemaLocation (cvc-type clause 3.1.1) and holds no element
// (cvc-type clause 3.1.2); ok is false for any other and where r faults, its
// caller then reading r no further.
func leafContent(r nodeReader, n *xmltree.StartElement) (content []byte, ok bool) {
	if !admitted(n, n.Name().Space(), n.Name().Local()) {
		return nil, false
	}
	return characterContent(r)
}
`

// holdMatchSource is the raw hold of a wildcard's child naming a complexMatch,
// decided by that match's function, formatted with the name the walk claimed for
// AnyElement. The child's nodes are read from the document once and replayed
// twice, for the match and for rawSkipped; a child inside another so held is
// decided on that one's replay and held by it, so each node is recorded once
// however deep it stands.
const holdMatchSource = `
// replay is a nodeReader of the nodes of one element's content, its end tag the
// last, read before from read.
type replay struct {
	read  nodeReader
	nodes []xmltree.Node
	// next is the index in nodes of the node Token returns next.
	next int
}

func (p *replay) Token() (xmltree.Node, error) {
	if p.next == len(p.nodes) {
		return nil, io.EOF
	}
	p.next++
	return p.nodes[p.next-1], nil
}

func (p *replay) HasUnparsedEntity(name string) bool { return p.read.HasUnparsedEntity(name) }

// holdMatch returns, from the start tag n the reader r has just read through
// its end tag, n's element held raw, ok true, where match, called on n and
// parent, the element holding it, decides it; ok is false for any other and
// where r faults, its caller then reading r no further. Where r is a replay,
// whose caller holds the element n stands in and discards what this returns, it
// returns the zero %[1]s beside match's answer.
func holdMatch(r nodeReader, n *xmltree.StartElement, parent idElement, match func(nodeReader, *xmltree.StartElement, idElement) bool) (%[1]s, bool) {
	var zero %[1]s
	if _, replayed := r.(*replay); replayed {
		return zero, match(r, n, parent)
	}
	p := &replay{read: r}
	for depth := 1; depth > 0; {
		t, err := r.Token()
		if err != nil {
			return zero, false
		}
		switch t.(type) {
		case *xmltree.StartElement:
			depth++
		case *xmltree.EndElement:
			depth--
		}
		p.nodes = append(p.nodes, t)
	}
	if !match(p, n, parent) {
		return zero, false
	}
	p.next = 0
	content, ok := rawSkipped(p, n)
	return %[1]s{Space: n.Name().Space(), Local: n.Name().Local(), Content: content}, ok
}
`

// listSource is the split the function of each list makes of its lexical.
const listSource = `
// nextItem returns the first item of lexical, a list's lexical, and the bytes
// after it: the run of bytes up to the first of XML 1.0's [3] S after any S
// leading lexical, empty where nothing but S remains. A list's items are
// separated at white space (Datatypes §2.4.1.2) after the list's whiteSpace
// collapse (rf-whiteSpace, Datatypes §4.3.6), so the items nextItem finds are
// those the collapsed lexical holds between its #x20s.
func nextItem(lexical []byte) (item, rest []byte) {
	start := 0
	for start < len(lexical) && isWhiteSpace(lexical[start]) {
		start++
	}
	end := start
	for end < len(lexical) && !isWhiteSpace(lexical[end]) {
		end++
	}
	return lexical[start:end], lexical[end:]
}

// countItems returns the number of items nextItem finds in lexical.
func countItems(lexical []byte) int {
	n := 0
	for item, rest := nextItem(lexical); len(item) > 0; item, rest = nextItem(rest) {
		n++
	}
	return n
}
`

// appendSource is the error every Append function shares. Each test an Append
// function makes is a gate of the package doc's "# The Emitter seam": a value
// failing one is unwritten, never charged.
const appendSource = `
// errUnwritten is the error of each Append function on a value it does not
// write. It wraps errors.ErrUnsupported alone and is no verdict on the value:
// codec.Append gives that.
var errUnwritten = fmt.Errorf("the generated fast path does not write this value, codec.Append does: %w", errors.ErrUnsupported)
`

// pointToSource is the store of a datatype struct's value at an optional,
// non-repeated field, which a decode function makes where leafChild.pointed or
// attributeUse.pointed holds.
const pointToSource = `
// pointTo sets *p to the address of s, taking T from p, the field the
// pointer goes to, whichever package declares T. What s is, the value a
// staged function returns, is as package github.com/kud360/goxsd8/codegen's
// doc states under "The Emitter seam".
func pointTo[T any](p **T, s T) {
	*p = &s
}
`

// listLikeSource is the list copySource's statements copy a decode function's
// into.
const listLikeSource = `
// listLike returns an empty list, not nil, of the type of the list a pointer to
// which is given, with room for n items, taking S from that pointer, which may
// be nil, whichever package declares S. What the items it is for are, the
// values a list's function returns, is as package
// github.com/kud360/goxsd8/codegen's doc states under "The Emitter seam".
func listLike[S ~[]E, E any](_ *S, n int) S {
	return make(S, 0, n)
}
`

// nonCharSource is the check codec.Append makes of each string it writes,
// which an Append function writing a leaf of target string makes.
const nonCharSource = `
// indexNonChar returns the byte offset in s of the first byte that is no
// UTF-8 or starts a character outside XML 1.0's [2] Char, and -1 where s has
// none: the XML 1.0 Char xs:string's lexical space is read with, which
// Datatypes §3.3.1.1 leaves implementation-defined, and which codec.Append
// checks each string it writes against whatever the backend is.
func indexNonChar(s string) int {
	for i, r := range s {
		if r == utf8.RuneError {
			if _, size := utf8.DecodeRuneInString(s[i:]); size <= 1 {
				return i
			}
		}
		if !(r == 0x9 || r == 0xA || r == 0xD || r >= 0x20 && r <= 0xD7FF || r >= 0xE000 && r <= 0xFFFD || r >= 0x10000 && r <= 0x10FFFF) {
			return i
		}
	}
	return -1
}
`

// escapeSource is the escaping every Append function writes its document
// element's namespace name with, and a leaf of target string, a copy of codec's
// appendEscaped.
const escapeSource = `
// appendEscaped appends s to dst escaped for an attribute value delimited by
// '"' (attr) or for element content: '<', '&' and '>' always, so that "]]>"
// is never written; '"' and TAB and LF in an attribute value, which XML 1.0
// §3.3.3 attribute-value normalization would otherwise rewrite to a space;
// and CR everywhere, which XML 1.0 §2.11 end-of-line handling would otherwise
// rewrite to LF or remove. Every other character is written as itself, the
// apostrophe among them.
func appendEscaped(dst []byte, s string, attr bool) []byte {
	for i := range len(s) {
		c := s[i]
		switch {
		case c == '<':
			dst = append(dst, "&lt;"...)
		case c == '&':
			dst = append(dst, "&amp;"...)
		case c == '>':
			dst = append(dst, "&gt;"...)
		case c == '\r':
			dst = append(dst, "&#xD;"...)
		case attr && c == '"':
			dst = append(dst, "&quot;"...)
		case attr && c == '\t':
			dst = append(dst, "&#x9;"...)
		case attr && c == '\n':
			dst = append(dst, "&#xA;"...)
		default:
			dst = append(dst, c)
		}
	}
	return dst
}
`

// fastFunc is the fast function fastFunction gives one declaration: the
// pieces renderFast renders DecodeN and AppendN from once it has named each
// Emitter's function.
type fastFunc struct {
	// name is N, the type the walk named for the declaration.
	name string
	// element is the declaration's expanded name, which DecodeN's document
	// element must have and AppendN's has.
	element xsd.QName
	// loc is the declaration's Loc, rendered against the target's directory.
	loc string
	// content is the content the declaration's governing type admits.
	content entryContent
	// below are the children content holds, at every depth, as childrenBelow
	// lists them.
	below []childBelow
	// matched are the complexMatches content reaches, as closeMatches lists
	// them.
	matched []matchedDecl
	// hold is how rawContent decides, nil where neither content nor one of
	// matched calls it (callsRawContent).
	hold *rawHold
	// nillable is the wrap of the declaration, whose DecodeN returns
	// Nillable[N, A], nil where the walk gives it none (nillableDeclaration) and
	// DecodeN returns N, and nil of a tableRoot, whose child holds the wrap.
	nillable *nillableWrap
	// uniques are the stages uniqueStageOf gives the declaration's uniques
	// and keys, each holding those of the keyrefs referring to it, nil where
	// it gives none.
	uniques []uniqueStage
}

// entryHeader renders the doc comment of the entry prefix+N, which does what
// verb, "decodes" or "appends", says to a document of f's declaration, and
// names codec's function of the same prefix as the one whose verdict a
// non-nil error leaves to.
func (f fastFunc) entryHeader(prefix, verb string) string {
	return fmt.Sprintf("// %s%s is generated from element %s declared at %s.\n// It %s a document whose document element that declaration governs,\n// as package github.com/kud360/goxsd8/codegen's doc states under \"The\n// Emitter seam\". A non-nil error is no verdict: package\n// github.com/kud360/goxsd8/codec's %s gives one.\n", prefix, f.name, f.element.String(), f.loc, verb, prefix)
}

// result returns the Go type f's DecodeN returns beside its error.
func (f fastFunc) result() string {
	if root, isTable := f.content.(tableRoot); isTable {
		return root.child.value.goType().name
	}
	if f.nillable != nil {
		return f.nillable.sum()
	}
	return f.name
}

// reached returns the functions f's content reaches, as its doc states, behind
// the one isNilled calls where f is nillable, then those each of f's matched
// does, as childFunctions lists them, and then f's hold's: in that order, so
// that where two of them clash (admit) the one withheld is never a leaf of f's
// own content for the sake of a match's, nor either for the sake of the hold's.
func (f fastFunc) reached() []function {
	fns := f.content.reached(f)
	if f.nillable != nil {
		fns = append([]function{f.nillable.xsiNil.leaf.function}, fns...)
	}
	for _, d := range f.matched {
		fns = childFunctions(fns, d.below)
	}
	return append(fns, f.hold.functions()...)
}

// leafMatches returns the matches whose decodeN a DecodeN of f calls: the
// leafMatches among calledMatches' of its content, among childMatches' of what
// each of f's matched but a withheld one holds, and among its hold's.
func (f fastFunc) leafMatches() []wildcardMatch {
	matches := leaves(calledMatches(f.content, f.below))
	for _, d := range f.matched {
		if !d.withheld {
			matches = append(matches, leaves(childMatches(d.below))...)
		}
	}
	if f.hold != nil {
		matches = append(matches, f.hold.decision.matches.leaves...)
	}
	return matches
}

// leaves returns the leafMatches of sets, in order.
func leaves(sets []matchSet) []wildcardMatch {
	var matches []wildcardMatch
	for _, s := range sets {
		matches = append(matches, s.leaves...)
	}
	return matches
}

// holders returns the names of the types the package must declare itself, and
// not alias, for f's DecodeN to fill them, as the package doc's wildcard
// wrapper paragraph states: childHolders' of what f holds, f's content's own
// and, where f is nillable, N, whose package alone declares the Nillable over
// it.
func (f fastFunc) holders() []string {
	holders := append(childHolders(f.below), f.content.holders(f.name)...)
	if f.nillable != nil {
		holders = append(holders, f.name)
	}
	return holders
}

// locals renders the declarations of the variables the DecodeN of f, whose N
// is of complex type, fills: v, N's, zero, the result's zero value, and, where
// f is nillable, w, the Nillable, nil until its document element's nilled arm
// or, once that element's end tag is read, its content's is set.
func (f fastFunc) locals() string {
	if f.nillable == nil {
		return "\tvar zero, v " + f.name + "\n"
	}
	return fmt.Sprintf("\t// w is the document element's value: its Nilled arm once a nilled one is read,\n\t// and its Content arm, holding v, once any other passes the tests below.\n\tvar zero, w %s\n\tvar v %s\n", f.nillable.sum(), f.name)
}

// finish renders the end of the DecodeN of f, whose N is of complex type, once
// the document is read: tests, those of its document element's children, which
// read v; then, where f is tabled, the test that its idTable is resolved
// (cvc-id clause 1); then f's uniques, by uniqueTests; and the return of v.
// Where f is nillable, tests run on a document element that is not nilled alone
// (cvc-complex-type clause 1), the Content arm holding v is then set into w,
// and what follows them runs on either: the table's test, and f's uniques,
// which read w, which is returned.
func (f fastFunc) finish(tests string) string {
	if f.nillable == nil {
		return tests + f.resolved() + uniqueTests(f.uniques, "v", entryUndecided) + "\treturn v, nil\n"
	}
	if tests != "" {
		tests = indented(tests)
	}
	return fmt.Sprintf("\tif w == nil {\n%s\t\tw = %s{%s: v}\n\t}\n%s\treturn w, nil\n", tests, f.nillable.contentArm(), contentField, f.resolved()+uniqueTests(f.uniques, "w", entryUndecided))
}

// resolved renders the test, once the document is read, that f's idTable is
// resolved (cvc-id clause 1), "" where f is not tabled.
func (f fastFunc) resolved() string {
	if !f.tabled() {
		return ""
	}
	return "\tif !self.table.resolved() {\n\t\treturn zero, errUndecided\n\t}\n"
}

// nilledStart renders the statements the DecodeN of f, whose N is of complex
// type, runs on the document element's start tag n ahead of startSource's, ""
// where f is not nillable: where isNilled answers that n is nilled, a value of
// A is read from n's attributes by startSource of uses, their functions fns and
// wildcard, startTest's cases, for A's fields are N's attribute fields, so
// their ID and IDREF values join f's idTable, which finish tests, noContent
// reads through n's end tag (cvc-elt clause 3.2.3.1), and the Nilled arm
// holding it is set into w, the loop then reading what follows the document
// element.
func (f fastFunc) nilledStart(uses attributeSet, fns []string, wildcard string) string {
	if f.nillable == nil {
		return ""
	}
	return fmt.Sprintf(`				nilled, ok := isNilled(n)
				if !ok {
					return %[1]s
				}
				if nilled {
					var v %[2]s
%[3]s					if !noContent(r) {
						return %[1]s
					}
					w = %[4]s{%[5]s: v}
					continue
				}
`, entryUndecided, f.nillable.attributes, startSource(uses, fns, wildcard, true, f.self(), entryUndecided), f.nillable.nilledArm(), attributesField)
}

// nillableWrap is the Nillable[T, A] "# Element declarations" gives a nillable
// element declaration, as the walk recorded it: names, the package's Nillable,
// Nilled and Content; of, T, the Go type of an element not nilled, and
// attributes, A, its attributes struct or struct{}, whose fields are T's
// attribute fields and then its {attribute wildcard} field, of the same names
// and types; and xsiNil, the leaf and stages the value of xsi:nil is mapped by,
// those of xs:boolean, the {type definition} of its built-in declaration
// (Structures §3.2.7.2). Only nillableWrapOf constructs one.
type nillableWrap struct {
	names          nillableNames
	of, attributes string
	xsiNil         leafStages
}

// contentField and attributesField are the one field of the Content and of the
// Nilled arm, which nillableTypes declares under no suffix.
const (
	contentField    = "Content"
	attributesField = "Attributes"
)

// instance returns the instantiation over T and A of generic, one of w's
// names.
func (w nillableWrap) instance(generic string) string {
	return generic + "[" + w.of + ", " + w.attributes + "]"
}

func (w nillableWrap) sum() string        { return w.instance(w.names.sum) }
func (w nillableWrap) nilledArm() string  { return w.instance(w.names.nilled) }
func (w nillableWrap) contentArm() string { return w.instance(w.names.content) }

// entryContent is the content of a fast function's document element by its
// governing type's {variety} (§3.4.1, ct-content_type, and Datatypes §2.4.1):
// a simpleRoot, a listRoot, a unionRoot, an emptyContent, a simpleContentRoot, an
// elementOnly, a choiceContent, a flattenedContent, a wildcardContent or, of
// xs:anyType itself, an anyTypeRoot; or, of a declaration with a {type table},
// whose governing type the document element's attributes select, a tableRoot;
// sealed by isEntryContent, the sealed sum STYLE T2 allows a schema-closed set.
type entryContent interface {
	// reached returns the Emitter functions renderFast renders for f, whose
	// content it is, in the order its decode functions call them but for those
	// a complexMatch's calls, which fastFunc.reached adds, counting DecodeN and
	// the matches of each wildcard it decides a child of as rendered and
	// AppendN as rendered wherever the package doc's "# The Emitter seam"
	// gives f one but for the names xsd_gen.go declares, which fastFunctions
	// does not know.
	reached(f fastFunc) []function
	// holders returns n where the DecodeN of a document element of
	// this content, n its type, fills n itself, and not a child
	// childrenBelow lists, with a value of a raw-content struct the walk
	// named, nil where it does not, which renderFast reads, with
	// childHolders' names, to withhold the DecodeN the package
	// doc's wildcard wrapper paragraph withholds for an aliased one.
	holders(n string) []string
	// site returns the elementSite of the document element of this content,
	// named name, and the zero Condition, which uniqueStageOf reads; or, of an
	// elementOnly, a choiceContent and a flattenedContent, the first Condition
	// childSites declines their children on, of a wildcardContent what
	// wildcardSite answers of its decision, and of a tableRoot
	// UniqueTypeTable. An anyTypeRoot's elementSite is raw, for uniqueStageOf
	// to decline.
	site(name xsd.QName) (elementSite, fastdecline.Condition)
	isEntryContent()
}

// usesFunctions returns the Emit functions of each of uses' mappings, in
// order, but a refused use's, which no decode function calls.
func usesFunctions(uses []attributeUse) []function {
	var fns []function
	for _, u := range uses {
		if u.refused() {
			continue
		}
		fns = append(fns, u.mapping.functions()...)
	}
	return fns
}

// simpleRoot is the content of a document element whose governing type is a simple
// type of {variety} other than list and union, or of a wildcard's child matching a
// declaration of that type: character content, which decodeN, whose doc comment is
// header, maps through the leaf and stages constrainedLeaf gives the type, N the type
// the walk named for the declaration.
type simpleRoot struct {
	header string
	leafStages
	// whenEmpty is what constrainedLeaf gives the declaration, "" of a
	// wildcard's match, whose declaration has no {value constraint}.
	whenEmpty string
}

func (simpleRoot) isEntryContent() {}

// holders returns nil: a simpleRoot's DecodeN holds nothing raw.
func (simpleRoot) holders(string) []string { return nil }

// site answers a document element of a simple type and no child.
func (simpleRoot) site(name xsd.QName) (elementSite, fastdecline.Condition) {
	return elementSite{name: name}, 0
}

// reached returns c's leaf's function, then its EmitAppend function where
// rootAppends gives f an AppendN.
func (c simpleRoot) reached(f fastFunc) []function {
	if _, ok := f.rootAppends(c); ok {
		return []function{c.leaf.function, *c.leaf.appends}
	}
	return []function{c.leaf.function}
}

// rootAppends returns the value stages appendable gives c's leaf, ok true,
// where the package doc's "# The Emitter seam" gives f, whose content is c,
// an AppendN but for the name xsd_gen.go may declare: appendable admits the
// leaf, it carries an append function, which a leaf of target string, written
// as itself, never does, and f's declaration has a namespace name, is not
// nillable and has a whenEmpty of "".
func (f fastFunc) rootAppends(c simpleRoot) ([]appendTest, bool) {
	stages, ok := appendable(c.leafStages)
	return stages, ok && c.whenEmpty == "" && f.nillable == nil && c.leaf.appends != nil && f.element.Space != ""
}

// listRoot is the content of a document element whose governing type is a
// simple type of {variety} list (Datatypes §2.4.1.2), or of a wildcard's child
// matching a declaration of that type: character content, which decodeN, whose
// doc comment is header, maps as its listLeaf states. Only listRootOf
// constructs one.
type listRoot struct {
	header string
	listLeaf
	// whenEmpty is what constrainedList gives the declaration, "" of a wildcard's
	// match, whose declaration has no {value constraint}.
	whenEmpty string
}

// listLeaf is how a decode function maps a lexical whose governing type is a
// simple type of {variety} list (Datatypes §2.4.1.2): it matches the lexical,
// its whiteSpace collapsed, against each of patterns, splits it into items at
// each run of XML 1.0's S, maps each through item, and tests the list against
// each of checks in turn. Only listLeafOf constructs one, and only fixedList
// adds a check to one.
type listLeaf struct {
	// simple is the list type.
	simple *xsd.SimpleType
	item   listItem
	// checks are the stages of the type's length, minLength, maxLength and
	// enumeration facets, one each, in the order the package doc's "# The
	// Emitter seam" states, and then fixedList's one of a fixed {value
	// constraint}, where it gives one; nil where there is none.
	checks []listCheck
	// patterns are the type's pattern facets, one regular expression per
	// derivation step in {facets} order, each compiled from its step's values,
	// translated by regex.Translate, as the branches of one; nil where the
	// type has none.
	patterns []*regexp.Regexp
}

func (listRoot) isEntryContent() {}

// holders returns nil: a listRoot's DecodeN holds nothing raw.
func (listRoot) holders(string) []string { return nil }

// site answers a document element of a simple type and no child.
func (listRoot) site(name xsd.QName) (elementSite, fastdecline.Condition) {
	return elementSite{name: name}, 0
}

// reached returns c's item's functions.
func (c listRoot) reached(fastFunc) []function {
	return c.item.functions()
}

// steps returns the steps a decode function of l takes, as a clause its doc
// comment states after its subject: those decodeSource renders, of subject,
// which names the lexical, to a list result names, the facet kinds of l's
// checks in their first order, and then facetsAlone's fixed one.
func (l listLeaf) steps(subject, result string) string {
	steps := []string{"splits " + subject + " into its items at each run of white space"}
	if len(l.patterns) > 0 {
		steps = []string{"collapses the whiteSpace of " + subject, "matches it against its pattern facets", "splits it into its items"}
	}
	steps = append(steps, "maps each to an element of "+result)
	facets, fixed := facetsAlone(facetKinds(l.checks))
	if len(facets) > 0 {
		against := "tests the list against its " + strings.Join(facets, " and ") + " facet"
		if len(facets) > 1 {
			against += "s in {facets} order"
		}
		steps = append(steps, against)
	}
	if fixed != "" {
		steps = append(steps, "tests the list against "+fixed)
	}
	steps[len(steps)-1] = "then " + steps[len(steps)-1]
	return strings.Join(steps, ", ")
}

// unionRoot is the content of a document element whose governing type is a
// simple type of {variety} union (Datatypes §2.4.1.3): character content,
// which decodeN, whose doc comment is header, maps as its unionLeaf states.
// Only unionRootOf constructs one.
type unionRoot struct {
	header string
	unionLeaf
	// whenEmpty is what constrainedUnion gives the declaration.
	whenEmpty string
}

// unionLeaf is how a decode function maps the character content of an element,
// the normalized value of an attribute, or an item of a list, whose type is a
// simple type of {variety} union (Datatypes §2.4.1.3), typ as typeName names
// it: through the chain of the first of variants, in basic-member order, that
// accepts it, the ·active basic member·'s, then matching it, normalized by that
// chain's whiteSpace stage, against each of patterns, then testing it against
// that variant's enumeration stage, and then against fixed, as the package
// doc's "# The Emitter seam" states; iface is the sealed interface unionType
// claimed for the type, each variant implementing it. Only unionLeafOf
// constructs one, so variants is never empty, and only unionConstrainedBy gives
// one a fixed.
type unionLeaf struct {
	typ, iface string
	variants   []unionVariant
	// patterns are the type's pattern facets, one regular expression per
	// derivation step in {facets} order, each compiled by patternOf from its
	// step's values; nil where the type has none.
	patterns []*regexp.Regexp
	// fixed is the fixed {value constraint} of the element or the attribute,
	// not of the type; nil where it has none.
	fixed *unionFixed
}

// foldedUnionValue is a literal foldUnionValue reads over a union, a member of its
// enumeration facet, the {lexical form} of a fixed {value constraint} or an item of
// either of a list's: form, the canonical form a value is compared with; and holds,
// which says of each of the union's variants, in order, whether it holds that
// form, some variant's true, the literal's ·active basic member·'s.
type foldedUnionValue struct {
	form  string
	holds []bool
}

// unionFixed is a fixed {value constraint} over a union: value, its {value},
// folded by foldUnionValue, and holds, which says of each of the unionLeaf's
// variants, in order, whether its ·primitive· is the {value}'s. A value of such
// a variant is compared with value, and one of any other fails, differing from
// it (Datatypes §2.2.1). Some variant's is true, the ·active basic member·'s of
// the {value}. Only unionConstrainedBy constructs one.
type unionFixed struct {
	value fixedValue
	holds []bool
}

// unionVariant is one variant of a unionLeaf: name, the Go name unionType
// claimed for it, the leaf and stages atomicLeaf gives its basic member, and
// members, the canonical forms of the members of the union's enumeration
// facet whose ·primitive· is its basic member's, as foldUnionValue folds
// them, in {value} order. Every member's own ·active basic member· is a
// variant, so some variant's members are not empty exactly where the union
// has an enumeration facet, and there a variant whose members are empty is
// one every value of which fails it, as codec's runtime path fails it.
type unionVariant struct {
	name string
	leafStages
	members []string
}

func (unionRoot) isEntryContent() {}

// holders returns nil: a unionRoot's DecodeN holds nothing raw.
func (unionRoot) holders(string) []string { return nil }

// site answers a document element of a simple type and no child.
func (unionRoot) site(name xsd.QName) (elementSite, fastdecline.Condition) {
	return elementSite{name: name}, 0
}

// reached returns c's unionLeaf's functions.
func (c unionRoot) reached(fastFunc) []function {
	return c.functions()
}

// functions returns each of u's variants' Emit functions, in basic-member
// order.
func (u unionLeaf) functions() []function {
	fns := make([]function, len(u.variants))
	for i, v := range u.variants {
		fns[i] = v.leaf.function
	}
	return fns
}

// scoped reports whether a decode function of u reads the namespace bindings in
// scope where its lexical occurs: whether some variant's leaf is scoped.
func (u unionLeaf) scoped() bool {
	return slices.ContainsFunc(u.variants, func(v unionVariant) bool { return v.leaf.scoped() })
}

// parameters renders the parameters of a decode function of u, as
// lexicalParameters does.
func (u unionLeaf) parameters() string { return lexicalParameters(u.scoped()) }

// call renders the call of fn, a decode function of u, as lexicalCall does.
func (u unionLeaf) call(fn, lexical, lookup string) string {
	return lexicalCall(u.scoped(), fn, lexical, lookup)
}

// enumerated reports whether u's type has an enumeration facet: whether some
// variant's members hold a form.
func (u unionLeaf) enumerated() bool {
	return slices.ContainsFunc(u.variants, func(v unionVariant) bool { return len(v.members) > 0 })
}

// plays reports whether some variant of u plays role: a value of u may be of it,
// and is where its ·active basic member·'s variant plays it.
func (u unionLeaf) plays(role identity) bool {
	return slices.ContainsFunc(u.variants, func(v unionVariant) bool { return v.plays(role) })
}

// roleTests renders, for each variant of u of an identity role, the test of that
// role on x, run where x, what u's decode function returned, holds that variant,
// its ·active basic member·'s (Structures §3.16.4 key-vtype). A variant of a role
// is a defined type over string, only a stringStages carrying one.
func (u unionLeaf) roleTests(x, on, undecided string, indent int) string {
	tabs := strings.Repeat("\t", indent)
	var b strings.Builder
	for _, v := range u.variants {
		if test := v.roleTests("string(u)", on, undecided, indent+1); test != "" {
			fmt.Fprintf(&b, "%sif u, is := %s.(%s); is {\n%s%[1]s}\n", tabs, x, v.name, test)
		}
	}
	return b.String()
}

// steps returns the steps a decode function of u returning result takes, as a
// clause its doc comment states after "It": the mapping by the first chain
// that accepts a lexical, then the pattern match where u has patterns, then
// the enumeration test where u's type has an enumeration facet, then the test
// against u's fixed where it has one.
func (u unionLeaf) steps(result string) string {
	steps := []string{"maps a lexical of " + u.typ + " to a " + result + " by the first of its basic members' chains, in basic-member order, that accepts it"}
	if len(u.patterns) > 0 {
		steps = append(steps, "matches it, normalized by that chain's whiteSpace stage, against its type's pattern facets")
	}
	if u.enumerated() {
		steps = append(steps, "tests that value against its type's enumeration facet")
	}
	if u.fixed != nil {
		steps = append(steps, testsAgainst([]string{u.fixed.value.facet()})...)
	}
	if len(steps) > 1 {
		steps[len(steps)-1] = "then " + steps[len(steps)-1]
	}
	return strings.Join(steps, ", ")
}

// listCheck is one of a listLeaf's stages after its items: a stage testing
// the list its items mapped to against one facet or against a fixed {value
// constraint}, which renders its own source. It is a capability, not a sum: a
// list's function runs every one alike.
type listCheck interface {
	// facet names the kind of facet the stage tests, or its listCharge's facet,
	// as decodeN's header names it.
	facet() string
	// timed reports whether the stage's source calls instant and compareInstant
	// or names temporalValue, as one comparing items over a date or time datatype
	// struct does.
	timed() bool
	// source renders the stage in decodeN, n its N, a function of a list of the
	// Go type list, an element of which is of the Go type its item's function
	// returns, or, of a list of type N, the one fieldType gives it: decl, the
	// package-level declaration its statements read, "" where they read none;
	// test, the statements decodeN runs to test v, the list of its items, which
	// return nil and an error charging the stage's rule where v fails it; and
	// imports, the paths they use. parse returns the name of the Emitter's
	// function of a leaf the stage holds, which the stage's source calls.
	source(n, list string, parse func(leaf) string) (decl, test string, imports []string)
}

// lengthLimit is one length, minLength or maxLength facet, as lengthLimitOf
// reads it: the rule constant its stage charges, that rule's title, Datatypes
// section and ID, the comparison of a length with limit, the facet's {value},
// that fails it, and the requirement its stage's message states. The unit the
// length is measured in is the structure holding it: a countStage's is the
// list item, a characterLimit's the character, and an octetLimit's the octet.
type lengthLimit struct {
	constant, title, section, rule, fails, requirement string
	limit                                              int
}

// lengthLimitOf returns the lengthLimit of f, the zero Condition, where f is a
// length, minLength or maxLength facet whose {value} is one lexical
// strconv.ParseInt reads into an int that is not negative; any other f is
// declined on the Condition of its first failing test, which declines the fast
// function: the runtime path still decides the type.
func lengthLimitOf(f xsd.Facet) (lengthLimit, fastdecline.Condition) {
	var limit lengthLimit
	switch f.Kind() {
	case xsd.FacetLength:
		limit = lengthLimit{constant: "ruleLengthValid", title: "Length Valid", section: "4.3.1.3", rule: "cvc-length-valid", fails: "!=", requirement: "exactly"}
	case xsd.FacetMinLength:
		limit = lengthLimit{constant: "ruleMinLengthValid", title: "minLength Valid", section: "4.3.2.3", rule: "cvc-minLength-valid", fails: "<", requirement: "at least"}
	case xsd.FacetMaxLength:
		limit = lengthLimit{constant: "ruleMaxLengthValid", title: "maxLength Valid", section: "4.3.3.3", rule: "cvc-maxLength-valid", fails: ">", requirement: "at most"}
	default:
		return lengthLimit{}, fastdecline.LengthKind
	}
	values := f.Values()
	if len(values) != 1 {
		return lengthLimit{}, fastdecline.LengthValues
	}
	n, err := strconv.ParseInt(values[0], 10, 0)
	if err != nil {
		return lengthLimit{}, fastdecline.LengthUnparsed
	}
	if n < 0 {
		return lengthLimit{}, fastdecline.LengthNegative
	}
	limit.limit = int(n)
	return limit, 0
}

// countStage is the stage of a list type's length, minLength or maxLength
// facet, which measures the list in items (cvc-length-valid,
// cvc-minLength-valid and cvc-maxLength-valid, clause 2 each).
type countStage struct {
	lengthLimit
}

// facet names l's facet kind, as a header names it; countStage's is its
// listCheck facet.
func (l lengthLimit) facet() string {
	return strings.TrimSuffix(strings.TrimPrefix(l.rule, "cvc-"), "-valid")
}

func (countStage) timed() bool { return false }

func (s countStage) source(string, string, func(leaf) string) (decl, test string, imports []string) {
	message := fmt.Sprintf("the list %%q holds %%d items, but %s clause 2 requires %s %d", s.rule, s.requirement, s.limit)
	test = fmt.Sprintf("\t// %s is %s (Datatypes §%s).\n\tconst %[1]s xsderr.Rule = %[4]q\n\tif len(v) %[5]s %[6]d {\n\t\treturn nil, xsderr.New(%[1]s, xsderr.Loc{}, %[7]q, lexical, len(v))\n\t}\n", s.constant, s.title, s.section, s.rule, s.fails, s.limit, message)
	return "", test, []string{xsderrPath}
}

// listCharge is what an enumStage or a unionEnumStage holds a list to one of and
// which rule it charges where the list is none: the enumeration facet of the
// list's type, an enumerationCharge, or the one {value} of a fixed {value
// constraint}, its constraintOwner, sealed by isListCharge, the sealed sum STYLE T2
// allows a schema-closed set. cvc-enumeration-valid and the three rules
// constraintOwner names make the one comparison, "equal or identical".
type listCharge interface {
	// facet names what the stage tests, as listCheck's facet does.
	facet() string
	// variables returns the stem of the package-level variable holding the
	// members, ahead of the N of its function decodeN, and the name of the local
	// variable holding what a test computes of a list's items: neither the same
	// for an enumerationCharge as for a constraintOwner, so that one function may
	// hold a stage of each, and the local's beginning with neither stem, so that
	// no N makes it shadow such a package-level variable.
	variables() (members, items string)
	// comment renders the doc comment of that package-level variable, mapped
	// stating what its members' items are.
	comment(n, mapped string) string
	// charge renders the declaration of the constant of the rule the stage
	// charges and the statement returning result and an error charging it that
	// quotes subject.
	charge(result, subject string) (declared, returned string)
	isListCharge()
}

// enumerationCharge is the listCharge of a list type's enumeration facet
// (cvc-enumeration-valid).
type enumerationCharge struct{}

func (enumerationCharge) isListCharge() {}
func (constraintOwner) isListCharge()   {}

func (enumerationCharge) facet() string { return "enumeration" }

func (enumerationCharge) variables() (members, items string) { return "enumeration", "items" }
func (constraintOwner) variables() (members, items string)   { return "fixed", "heldItems" }

func (enumerationCharge) comment(n, mapped string) string {
	return fmt.Sprintf("// enumeration%s holds the members of the enumeration facet of decode%[1]s's\n// list type, each %s.\n", n, mapped)
}

func (o constraintOwner) comment(n, mapped string) string {
	return commentLines(fmt.Sprintf("fixed%s holds, as its one member, the {value} of an %s, which decode%[1]s holds a list to, %[3]s.", n, o.facet(), mapped))
}

func (enumerationCharge) charge(result, subject string) (declared, returned string) {
	declared = "\t// ruleEnumerationValid is enumeration Valid (Datatypes §4.3.5.4).\n\tconst ruleEnumerationValid xsderr.Rule = \"cvc-enumeration-valid\"\n"
	return declared, fmt.Sprintf("\treturn %s, xsderr.New(ruleEnumerationValid, xsderr.Loc{}, %q, %s)\n", result, "the list %q is not equal to any member of its type's enumeration facet, but cvc-enumeration-valid requires it to be equal or identical to one", subject)
}

// enumStage is the stage that holds a list whose items are of one leaf to its
// charge: members are the members of its type's enumeration facet in document
// order, or the one {value} of a fixed {value constraint}, each the canonical
// forms of its items in order, as enumStageOf folds them. It tests a list's
// equality with a member as the package doc's "# The Emitter seam" states,
// comparing items in the item's Go type: by == for a sized integer, bool or
// string, whose equality and identity coincide, by Cmp for big.Int and big.Rat,
// by bytes.Equal for []byte, octets compared as octets, and for float32 and
// float64, whose equality and identity part at NaN and -0, every item by == or
// every item by identity, its bits with every NaN one, never a mix, for
// xs:duration's, xs:dayTimeDuration's and xs:yearMonthDuration's datatype
// structs, whose equality is their identity (Datatypes §3.3.6.1), by Cmp on each
// of durationFields', and for a date or time datatype struct, whose identity
// implies its equality, by compareInstant's order 0 with ok true, position by
// position against one member. It is the stage however many members it holds,
// none among them, under which every list fails it, as codec's runtime path fails
// it. item is the leaf of the list's items, an atomicValue's: a unionEnumStage
// compares a unionMapping's.
type enumStage struct {
	members [][]string
	item    leaf
	charge  listCharge
}

func (s enumStage) facet() string { return s.charge.facet() }

func (s enumStage) timed() bool { return temporal(s.item.target) }

// source renders the variable s's charge names, which holds the members as values
// of list, or, of a date or time datatype struct's item, as lists of the
// temporalValue each item maps to, and the test that v equals one of them,
// which, of such an item, first computes the temporalValue of each of v's
// items once, ahead of every member. Of a big.Int or big.Rat item,
// whose value no literal spells, the variable's initializer builds each item
// once by SetString from its canonical form; its imports leave out math/big,
// which the item's function, returning that type, imports already. Of a
// []byte, float32, float64, duration datatype struct or date or time
// datatype struct item, the initializer maps each item's canonical form to
// its value, or to that value's temporalValue, by the item's Emitter
// function, never by its staged function, whose pattern stages read the
// lexical and may reject a canonical form; where no member has an item, it maps
// none and calls no function. The type's {facets} holds at most one enumeration
// facet (xsd.SimpleType.EffectiveFacets supersedes a base's, and st-props-correct
// admits one per step) and fixedList adds one stage of a fixed {value constraint},
// so neither charge's name is declared twice.
func (s enumStage) source(n, list string, parse func(leaf) string) (decl, test string, imports []string) {
	var b strings.Builder
	target := s.item.target
	mapped := target == reflect.TypeFor[[]byte]() || target == reflect.TypeFor[float32]() || target == reflect.TypeFor[float64]() || durationStruct(target)
	// member is the Go type of one member of the variable, and items the
	// statements ahead of the test that compute what it compares with them.
	member, items := list, ""
	if temporal(target) {
		member = "[]temporalValue"
	}
	// mappedTo names member in the variable's doc comment, which the source of
	// an unnamed struct would break.
	mappedTo := member
	if member != n && !temporal(target) {
		mappedTo = "list of the type that function returns"
	}
	when := "code generation time"
	if mapped || temporal(target) {
		when = "package initialization"
	}
	stem, local := s.charge.variables()
	variable := stem + n
	b.WriteString("\n" + s.charge.comment(n, fmt.Sprintf("mapped to a %s at %s", mappedTo, when)))
	empty := !slices.ContainsFunc(s.members, func(m []string) bool { return len(m) > 0 })
	equal := "slices.Equal(v, m)"
	imports = []string{xsderrPath, "slices"}
	switch {
	case temporal(target):
		// The panic is reached only by a backend that breaks the
		// value.Mapping or value.Emitter contract, as the mapped branch's
		// comment states of its own.
		fmt.Fprintf(&b, "var %s = func() [][]temporalValue {\n", variable)
		if !empty {
			fmt.Fprintf(&b, "\titem := func(form string) temporalValue {\n\t\tv, err := %s([]byte(form))\n\t\tif err != nil {\n\t\t\tpanic(err)\n\t\t}\n\t\treturn temporalValue{%s, v.TimezoneOffset != nil}\n\t}\n", parse(s.item), instantCall(target, "v"))
		}
		b.WriteString("\treturn [][]temporalValue{\n")
		for _, list := range s.members {
			forms := make([]string, len(list))
			for j, form := range list {
				forms[j] = fmt.Sprintf("item(%q)", form)
			}
			fmt.Fprintf(&b, "\t\t{%s},\n", strings.Join(forms, ", "))
		}
		b.WriteString("\t}\n}()\n")
		items = fmt.Sprintf("\t%s := make([]temporalValue, len(v))\n\tfor i := range v {\n\t\t%[1]s[i] = temporalValue{%s, v[i].TimezoneOffset != nil}\n\t}\n", local, instantCall(target, "v[i]"))
		equal = "slices.EqualFunc(" + local + ", m, func(a, b temporalValue) bool { order, ok := compareInstant(a.at, b.at, a.zoned, b.zoned); return ok && order == 0 })"
	case mapped:
		// The panic is reached only by a backend that breaks the value.Mapping
		// or value.Emitter contract: memberForm admits each form only where
		// the item's governing mapping, the one its function was written for, accepts
		// it, and value.Emitter's doc makes that function reject only a lexical that
		// Parse rejects.
		fmt.Fprintf(&b, "var %s = func() []%s {\n", variable, list)
		if !empty {
			fmt.Fprintf(&b, "\titem := func(form string) %s {\n\t\tv, err := %s([]byte(form))\n\t\tif err != nil {\n\t\t\tpanic(err)\n\t\t}\n\t\treturn v\n\t}\n", goSource(target), parse(s.item))
		}
		fmt.Fprintf(&b, "\treturn []%s{\n", list)
		for _, member := range s.members {
			items := make([]string, len(member))
			for j, form := range member {
				items[j] = fmt.Sprintf("item(%q)", form)
			}
			fmt.Fprintf(&b, "\t\t{%s},\n", strings.Join(items, ", "))
		}
		b.WriteString("\t}\n}()\n")
		if target == reflect.TypeFor[[]byte]() {
			equal = "slices.EqualFunc(v, m, bytes.Equal)"
			imports = append(imports, "bytes")
			break
		}
		if durationStruct(target) {
			// An index loop, not slices.EqualFunc, whose comparison would
			// name the item's declared type, which an aliased list's package
			// need not declare.
			equal = "func() bool {\nif len(v) != len(m) {\nreturn false\n}\nfor i := range v {\nif " + strings.Join(durationCmps(target, "v[i]", "m[i]", "!= 0"), " || ") + " {\nreturn false\n}\n}\nreturn true\n}()"
			break
		}
		bits := "math.Float64bits"
		if target == reflect.TypeFor[float32]() {
			bits = "math.Float32bits"
		}
		equal = fmt.Sprintf("slices.Equal(v, m) || slices.EqualFunc(v, m, func(a, b %s) bool { return %s(a) == %[2]s(b) || a != a && b != b })", target, bits)
		imports = append(imports, "math")
	case target == reflect.TypeFor[big.Int](), target == reflect.TypeFor[big.Rat]():
		fmt.Fprintf(&b, "var %s = func() []%s {\n\tmembers := []%[2]s{", variable, list)
		for i, member := range s.members {
			if i > 0 {
				b.WriteString(", ")
			}
			fmt.Fprintf(&b, "make(%s, %d)", list, len(member))
		}
		b.WriteString("}\n")
		base := ", 10"
		if target == reflect.TypeFor[big.Rat]() {
			base = ""
		}
		for i, member := range s.members {
			for j, form := range member {
				fmt.Fprintf(&b, "\tmembers[%d][%d].SetString(%q%s)\n", i, j, form, base)
			}
		}
		b.WriteString("\treturn members\n}()\n")
		equal = fmt.Sprintf("slices.EqualFunc(v, m, func(a, b %s) bool { return a.Cmp(&b) == 0 })", target)
	default:
		fmt.Fprintf(&b, "var %s = []%s{\n", variable, list)
		for _, member := range s.members {
			items := make([]string, len(member))
			for j, form := range member {
				items[j] = form
				if target == reflect.TypeFor[string]() {
					items[j] = strconv.Quote(form)
				}
			}
			fmt.Fprintf(&b, "\t{%s},\n", strings.Join(items, ", "))
		}
		b.WriteString("}\n")
	}
	return b.String(), listTest(s.charge, n, items, member, "return "+equal), imports
}

// listTest renders the statements a comparison stage of the list v, in decodeN, N
// n, runs: items, the statements ahead of the test, "" where there are none, then
// the test returning nil and an error of charge where matches, the body of a
// function of a member m of the Go type member, reports true of no member of the
// variable charge names. It is the one text an enumStage's, a unionEnumStage's and
// a nameListEnumeration's source share.
func listTest(charge listCharge, n, items, member, matches string) string {
	declared, returned := charge.charge("nil", "lexical")
	stem, _ := charge.variables()
	return fmt.Sprintf("%s%s\tif !slices.ContainsFunc(%s%s, func(m %s) bool { %s }) {\n\t%s\t}\n", declared, items, stem, n, member, matches, returned)
}

// unionEnumStage is enumStage over a list whose items are of a union type, iface
// its sealed interface and variants its unionLeaf's: each member its items in order,
// as unionEnumStageOf folds them, holds true of a variant whose Go type holds the
// item's form alone. An item is compared with a member's at its position by its own
// variant, its ·active basic member·'s, in that variant's Go type, and differs from
// one of another ·primitive· (Datatypes §2.2.1), so the 1 of an xs:boolean is no 1
// of an xs:int and the 1 of an xs:int is the 1.0 of an xs:decimal. A list matches a
// member of as many items where every one is equal or every one is identical, never
// a mix (Datatypes §2.2.2): the two part for float32 and float64, as enumStage's do,
// and for a date or time datatype struct, whose equal values of two timezoneOffsets
// are not identical (Datatypes §2.2.1), which one leaf's enumStage need not tell
// apart and a list of an xs:double's NaN beside one must.
type unionEnumStage struct {
	members  [][]foldedUnionValue
	iface    string
	variants []unionVariant
	charge   listCharge
}

func (s unionEnumStage) facet() string { return s.charge.facet() }

func (s unionEnumStage) timed() bool {
	for i, v := range s.variants {
		if s.compares(i) && temporal(v.leaf.target) {
			return true
		}
	}
	return false
}

// compares reports whether some item of s's members can be a value of the i-th
// variant.
func (s unionEnumStage) compares(i int) bool {
	return slices.ContainsFunc(s.members, func(m []foldedUnionValue) bool {
		return slices.ContainsFunc(m, func(item foldedUnionValue) bool { return item.holds[i] })
	})
}

// source renders the variable s's charge names, which holds each member as a list
// of its items, each the values of s's union one of which a value equal to it is:
// one per variant that holds its form, a sized integer's, bool's or string's
// written as a literal and any other's mapped from the form at package
// initialization, a big.Int's and a big.Rat's by SetString and the rest by the
// variant's Emitter's function, as enumStage's source does and on its terms; and
// the test that v matches one of them, whose switch has a case for each variant
// s compares, a value of any other differing from every item.
func (s unionEnumStage) source(n, _ string, parse func(leaf) string) (decl, test string, imports []string) {
	stem, _ := s.charge.variables()
	imports = []string{xsderrPath, "slices"}
	var mappers, cases strings.Builder
	for i, v := range s.variants {
		if !s.compares(i) {
			continue
		}
		target := v.leaf.target
		switch {
		case target == reflect.TypeFor[big.Int](), target == reflect.TypeFor[big.Rat]():
			base := ""
			if target == reflect.TypeFor[big.Int]() {
				base = ", 10"
			}
			fmt.Fprintf(&mappers, "\titem%d := func(form string) %s {\n\t\tvar v %s\n\t\tv.SetString(form%s)\n\t\treturn %s(v)\n\t}\n", i, s.iface, target, base, v.name)
			imports = append(imports, "math/big")
		case !literal(target):
			fmt.Fprintf(&mappers, "\titem%d := func(form string) %s {\n\t\tv, err := %s([]byte(form))\n\t\tif err != nil {\n\t\t\tpanic(err)\n\t\t}\n\t\treturn %s(v)\n\t}\n", i, s.iface, parse(v.leaf), v.name)
		}
		equal, identical, paths := itemComparison(target)
		imports = append(imports, paths...)
		fmt.Fprintf(&cases, "\t\t\t\tcase %s:\n\t\t\t\t\tif b, same := item.(%[1]s); same {\n\t\t\t\t\t\tequal = %s\n\t\t\t\t\t\tidentical = %s\n\t\t\t\t\t}\n", v.name, equal, identical)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n%svar %s%s = func() [][][]%s {\n%s\treturn [][][]%[4]s{\n", s.charge.comment(n, "a list of its items, each of them one value per variant of "+s.iface+" that holds it"), stem, n, s.iface, mappers.String())
	for _, member := range s.members {
		items := make([]string, len(member))
		for j, item := range member {
			var values []string
			for i, held := range item.holds {
				if held {
					values = append(values, s.item(i, item.form))
				}
			}
			items[j] = "{" + strings.Join(values, ", ") + "}"
		}
		fmt.Fprintf(&b, "\t\t{%s},\n", strings.Join(items, ", "))
	}
	b.WriteString("\t}\n}()\n")
	matches := "\nif len(v) != len(m) {\nreturn false\n}\n" +
		"// allEqual is whether every item is equal to the member's at its position, and\n// allIdentical whether every one is identical to it.\nallEqual, allIdentical := true, true\n" +
		"for i, items := range m {\nvar equal, identical bool\nfor _, item := range items {\nswitch a := v[i].(type) {\n" + cases.String() + "}\n}\n" +
		"allEqual, allIdentical = allEqual && equal, allIdentical && identical\n}\nreturn allEqual || allIdentical\n"
	if cases.Len() == 0 {
		// No member has an item, so none is compared.
		matches = "return len(v) == len(m)"
	}
	return b.String(), listTest(s.charge, n, "", "[][]"+s.iface, matches), imports
}

// item renders the value of the i-th of s's variants whose canonical form is form,
// by the function itemI source declares where no literal spells it.
func (s unionEnumStage) item(i int, form string) string {
	v := s.variants[i]
	switch target := v.leaf.target; {
	case target == reflect.TypeFor[string]():
		return fmt.Sprintf("%s(%q)", v.name, form)
	case literal(target):
		return fmt.Sprintf("%s(%s)", v.name, form)
	}
	return fmt.Sprintf("item%d(%q)", i, form)
}

// literal reports whether a Go literal spells each canonical form of a value of
// target: a string's, a bool's and a sized integer's.
func literal(target reflect.Type) bool {
	return target == reflect.TypeFor[string]() || sizedOrBool(target)
}

// itemComparison renders the tests that a and b, variables of one variant over
// target, are equal and are identical, the second read where equal, a variable,
// holds the first, and the import paths they use.
func itemComparison(target reflect.Type) (equal, identical string, imports []string) {
	identical = "equal"
	switch {
	case target == reflect.TypeFor[big.Int](), target == reflect.TypeFor[big.Rat]():
		return fmt.Sprintf("(*%s)(&a).Cmp((*%[1]s)(&b)) == 0", target), identical, []string{"math/big"}
	case target == reflect.TypeFor[[]byte]():
		return "bytes.Equal(a, b)", identical, []string{"bytes"}
	case durationStruct(target):
		return strings.Join(durationCmps(target, "a", "b", "== 0"), " && "), identical, nil
	case target == reflect.TypeFor[float32]():
		return "a == b", "math.Float32bits(float32(a)) == math.Float32bits(float32(b)) || a != a && b != b", []string{"math"}
	case target == reflect.TypeFor[float64]():
		return "a == b", "math.Float64bits(float64(a)) == math.Float64bits(float64(b)) || a != a && b != b", []string{"math"}
	case temporal(target):
		// Two equal values each have a timezoneOffset or neither does.
		return fmt.Sprintf("func() bool { order, ok := compareInstant(%s, %s, a.TimezoneOffset != nil, b.TimezoneOffset != nil); return ok && order == 0 }()", instantCall(target, "a"), instantCall(target, "b")),
			"equal && (a.TimezoneOffset == nil || *a.TimezoneOffset == *b.TimezoneOffset)", nil
	}
	return "a == b", identical, nil
}

// nameListEnumeration is the stage of the enumeration facet of a list type
// whose item's leaf is scoped, over xs:QName or xs:NOTATION
// (cvc-enumeration-valid): members are its {value}'s members in document
// order, each the expanded names of its items in order, each resolved at
// generation time under the member's value.MemberContext, as
// nameListEnumerationOf resolves them. It tests a list's equality with a
// member as an enumStage over a string item does, every item by == and
// position by position, and is the stage however many members it holds,
// none among them, under which every list fails it, as codec's runtime path
// fails it.
type nameListEnumeration struct {
	members [][]xsd.QName
}

func (nameListEnumeration) facet() string { return enumerationCharge{}.facet() }

func (nameListEnumeration) timed() bool { return false }

// source renders the variable enumerationN, which holds the members as values
// of list, each item a composite literal of its Space and Local, and the test
// that v equals one of them by slices.Equal. The one name is never declared
// twice, as enumStage's source states.
func (s nameListEnumeration) source(n, list string, _ func(leaf) string) (decl, test string, imports []string) {
	var b strings.Builder
	fmt.Fprintf(&b, "\n// enumeration%s holds the members of the enumeration facet of decode%[1]s's\n// list type, each item resolved to its expanded name at code generation time.\nvar enumeration%[1]s = []%s{\n", n, list)
	for _, member := range s.members {
		items := make([]string, len(member))
		for j, name := range member {
			items[j] = fmt.Sprintf("{Space: %q, Local: %q}", name.Space, name.Local)
		}
		fmt.Fprintf(&b, "\t{%s},\n", strings.Join(items, ", "))
	}
	b.WriteString("}\n")
	return b.String(), listTest(enumerationCharge{}, n, "", list, "return slices.Equal(v, m)"), []string{xsderrPath, "slices"}
}

// elementOnly is the content of a document element whose governing type is a
// complex type of element-only or mixed content in the shape the package doc's
// "# The Emitter seam" admits: mixed, whether it is mixed; content, its
// content sequence or all and how N holds it; open, its {open content}, nil
// where it has none and wherever content has a holder, since sequenceOf
// declines one beside a content not spliced; uses, its attributeSet; and
// wildcard, its {attribute wildcard}, nil where it has none. Only
// elementOnlyOf constructs one.
type elementOnly struct {
	mixed    bool
	content  sequenceContent
	open     *openContent
	uses     attributeSet
	wildcard *attributeWildcard
}

// takers returns whatever takes a child of c's document element: its content's
// particles, then its open's takers. A walk over what a child's type reaches
// reads these; the matching of children to particles reads particles alone.
func (c elementOnly) takers() []contentParticle {
	return slices.Concat(c.content.particles(), c.open.takers())
}

// sequenceContent is an elementOnly's or a nestedContent's content by its
// content particle's term and how the type's struct, N below, holds it: a
// splicedSequence, a sequence "# Particles" splices, a heldSequence, one it
// neither splices nor flattens, or an allContent, an all, spliced or not,
// sealed by isSequenceContent, the sealed sum STYLE T2 allows a schema-closed
// set. Each arm's particles, any number of them in {particles} order, a spliced
// nested group's in its place, are what particles returns.
type sequenceContent interface {
	particles() []contentParticle
	// holder returns how N holds the content's occurrences where "# Particles"
	// does not splice it, the particles' fields then S's, and nil where it does,
	// the particles' fields then N's own.
	holder() *heldOccurrence
	// index renders the declarations of the variables that hold what the last
	// child, or every child, read matched, which source's cases and complete
	// read, "" where they read none.
	index() string
	// source renders how DecodeN, or a nested type's decode function, matches
	// its element's children to the particles, mapped by fns, an
	// elementChild's by one of them, as particleFunctions gives them, each
	// undecided element returning undecided, as particleSource states it of a
	// sequence and allSource of an all: locals, the declarations its caller
	// renders before the loop; starts, ends and complete, as particleSource's,
	// and refuses as it states it.
	source(fns [][]string, refuses bool, self, undecided string, types childTypes) (locals, starts, ends, complete string)
	isSequenceContent()
}

// splicedSequence is an elementOnly's or a nestedContent's content sequence
// "# Particles" splices, the type's struct holding each particle's field itself:
// children, its particles, each an elementChild or a groupSlot. Only splicedOf
// constructs one.
type splicedSequence struct {
	children []contentParticle
}

func (splicedSequence) isSequenceContent() {}

// particles returns s's children.
func (s splicedSequence) particles() []contentParticle { return s.children }

func (splicedSequence) holder() *heldOccurrence { return nil }

func (s splicedSequence) index() string { return indexSource(s.children) }

// source renders particleSource's cases for s's children, each particle's
// field of v.
func (s splicedSequence) source(fns [][]string, refuses bool, self, undecided string, types childTypes) (locals, starts, ends, complete string) {
	locals, cases, ends, complete := particleSource(s.children, fns, "v", refuses, self, undecided, types)
	return locals, cases.source(), ends, complete
}

// heldSequence is an elementOnly's or a nestedContent's content sequence
// "# Particles" neither splices nor flattens: children, its particles, each an
// elementChild, so a groupSlot, which heldSequenceOf declines in a
// held sequence, is none of them; and the heldOccurrence of the
// field of the type's struct holding its occurrences.
type heldSequence struct {
	children []elementChild
	heldOccurrence
}

// heldOccurrence is how a struct holds the occurrences of a content sequence or
// all "# Particles" neither splices nor flattens: slot, a particle of no
// expanded name, the struct's first field, which holds them, and the group's
// own occurrence; and name, S, the struct the walk emitted for one occurrence,
// whose fields hold the group's particles'. The slot is optional and not
// repeated, *S, or repeated, []S. Only heldOf constructs one.
type heldOccurrence struct {
	slot particle
	name string
}

func (heldSequence) isSequenceContent() {}

// particles returns h's children as contentParticle values, in order.
func (h heldSequence) particles() []contentParticle { return asParticles(h.children) }

func (h heldSequence) holder() *heldOccurrence { return &h.heldOccurrence }

func (h heldSequence) index() string { return indexSource(h.particles()) }

// allContent is an elementOnly's or a nestedContent's content whose term is an
// all: children, its particles, each an elementChild, since cos-all-limited
// clause 2 admits no choice in an all; and held, how the type's struct holds
// the all where "# Particles" does not splice it, nil where it does. An all
// occurs at most once (cos-all-limited clause 1.2), so held's slot is optional
// and never repeated, *S. Only allOf constructs one.
type allContent struct {
	children []elementChild
	held     *heldOccurrence
}

func (allContent) isSequenceContent() {}

// particles returns a's children as contentParticle values, in order.
func (a allContent) particles() []contentParticle { return asParticles(a.children) }

func (a allContent) holder() *heldOccurrence { return a.held }

func (a allContent) index() string { return seenSource(a.children) }

// source renders allSource's locals, starts, ends and complete for a's children.
func (a allContent) source(fns [][]string, refuses bool, self, undecided string, types childTypes) (locals, starts, ends, complete string) {
	return allSource(a.children, a.held, fns, refuses, self, undecided, types)
}

// asParticles returns children, a heldSequence's or an allContent's, as
// contentParticle values, in order.
func asParticles(children []elementChild) []contentParticle {
	particles := make([]contentParticle, len(children))
	for i, c := range children {
		particles[i] = c
	}
	return particles
}

// elementChild is one of an elementOnly's particles, or of a choiceBranch's
// children, other than a groupSlot: a sumChild, of a substitution group's
// interface, a wildcardChild, of a wildcard, an openContent's child being one
// too, though no particle, or, by the governing type of its one element
// declaration, a leafChild, of a leaf type or a simple type of {variety} list,
// a unionChild, of a simple type of {variety} union, an anyTypeChild, of
// xs:anyType itself, or a nestedChild, of any other complex type, or, where
// that declaration is nillable, a nillableChild over any of these but an
// anyTypeChild, or, where it has a {type table}, a tabledChild, sealed by
// isElementChild, the sealed sum STYLE T2 allows a schema-closed set. A
// nestedContent's particles but its groupSlots, a flattenedReach's branches'
// children, a nillableChild's content and a tabledValue's children are
// elementChild values too, held by value. A nestedChild alone refers to
// its content, by its nestedType's identity, and that content may hold a
// child of the same nestedType, so what a nestedChild holds is no tree: a
// walk through one enters each type once, as childrenBelow does, or
// stops at a level, as site does. In mixed content a child's field holds what
// its arm's doc states as the Element of a MixedChild or an AnyChild
// (childTypes.store), so an optional one is a pointer whatever its type.
type elementChild interface {
	contentParticle
	isElementChild()
}

// soloChild is an elementChild of one element declaration, whose field holds
// that declaration's values themselves, a nillable one's as a Nillable: any
// arm but a sumChild and a wildcardChild, sealed by isSoloChild.
type soloChild interface {
	elementChild
	// site returns the elementSite of the child, a level below its parent,
	// whose elementSite.steps childSites gives as steps, a nestedChild's
	// content described for levels nested types, its own the first, and the
	// zero Condition, or, for a nestedChild, a nillableChild and a
	// tabledChild, the Condition its own doc states.
	site(steps []nodeStep, levels int) (elementSite, fastdecline.Condition)
	// stages returns the stages elementCases runs over each value of the
	// child, those uniqueStageOf gives its declaration: identityTests' of an
	// arm holding one, and none of an anyTypeChild and a tabledChild, a
	// constrained one of which uniqueStageOf declines.
	stages() []uniqueStage
	isSoloChild()
}

// identityTests is what a soloChild holds of the {identity-constraint
// definitions} of its declaration, the zero value where that has none: keys,
// the name of each unique and key among them, in their order, whose node table
// an element of the declaration hands to its ancestors (§3.11.5 sic-key), a
// name with no stage in uniques among them; and uniques, the stages
// uniqueStageOf gives. Only identified sets one, so the content of a
// nillableChild and the child of each type of a tabledChild hold none.
type identityTests struct {
	keys    []xsd.QName
	uniques []uniqueStage
}

func (t identityTests) stages() []uniqueStage { return t.uniques }

func (anyTypeChild) stages() []uniqueStage { return nil }
func (tabledChild) stages() []uniqueStage  { return nil }

// identified returns child, of the element declaration d, holding the
// identityTests of d, and the zero Condition, where uniqueStageOf admits d over
// child's site; and otherwise the Condition it declines d on. That site is
// described for siteLevels nested types below child's own, as a document
// element's of its type is. An anyTypeChild's site is raw and a tabledChild has
// none, so uniqueStageOf declines a constrained one, and the arm that returns
// child as it stands loses no stage. soloChild is a sealed sum, so the switch is
// STYLE T2's exception.
func identified(d xsd.ElementDeclaration, child soloChild) (soloChild, fastdecline.Condition) {
	uniques, declined := uniqueStageOf(d, func() (elementSite, fastdecline.Condition) { return child.site(nil, siteLevels+1) })
	if declined != 0 {
		return nil, declined
	}
	held := identityTests{uniques: uniques}
	for _, ic := range d.IdentityConstraints() {
		if ic.Category() != xsd.IdentityConstraintKeyref {
			held.keys = append(held.keys, ic.Name())
		}
	}
	switch c := child.(type) {
	case leafChild:
		c.identityTests = held
		return c, 0
	case unionChild:
		c.identityTests = held
		return c, 0
	case nestedChild:
		c.identityTests = held
		return c, 0
	case nillableChild:
		c.identityTests = held
		return c, 0
	}
	return child, 0
}

// typedChild is a soloChild whose elements one governing type governs, so whose
// decode is fixed at generation time: any arm but a tabledChild, which holds one
// per type its table selects, sealed by isTypedChild.
type typedChild interface {
	soloChild
	isTypedChild()
}

func (leafChild) isTypedChild()     {}
func (unionChild) isTypedChild()    {}
func (anyTypeChild) isTypedChild()  {}
func (nestedChild) isTypedChild()   {}
func (nillableChild) isTypedChild() {}

// memberChild is the elementChild of a sumBranch: a leafChild, a unionChild, an
// anyTypeChild, a nestedChild or a tabledChild, sealed by isMemberChild, so never
// a sumChild, a group's members being its declarations themselves, nor a
// nillableChild, whose declaration particleTerms declines on SumMemberNillable.
type memberChild interface {
	soloChild
	// gathered reports whether elementCases renders an end case for the
	// child, mapping the character content childSwitch gathers: that case is
	// one of those sumChild.cases tells apart by the variable member, which
	// the child's start case then sets.
	gathered() bool
	isMemberChild()
}

// contentParticle is one of an elementOnly's or a nestedContent's particles, or
// its openContent's child, which is none (takers), or one of a choiceBranch's
// children: an elementChild, or a groupSlot, which only a splicedSequence's
// and a choiceBranch's children hold, sealed by isContentParticle, the sealed
// sum STYLE T2 allows a schema-closed set. Every elementChild is one, so a
// heldSequence's, an allContent's and a flattenedBranch's child, being
// elementChild values, are never a groupSlot.
type contentParticle interface {
	occurrence() particle
	isContentParticle()
}

// groupSlot is a contentParticle whose term is a model group its struct holds
// in a field of its own: a particle of a splicedSequence, an elementOnly's or a
// nestedContent's, or of a choiceBranch's children, sealed by isGroupSlot, the
// sealed sum STYLE T2 allows a schema-closed set. Its occurrence is of no
// expanded name, which each particle of its alternatives has instead. One that
// repeats is a splicedSequence's alone, never a choiceBranch's child
// (sequenceTerms).
type groupSlot interface {
	contentParticle
	// alternatives returns the choiceBranch of each alternative one
	// occurrence of the group matches, in {particles} order.
	alternatives() []choiceBranch
	// set renders the statement holding value, the name of a variable of an
	// alternative's struct, as an occurrence in the slot's field of the
	// variable recv.
	set(recv, value string) string
	isGroupSlot()
}

// choiceSlot is the groupSlot of a choice "# Particles" does not flatten: its
// particle's field, the field of the type's struct or of the branch struct
// holding the choice's sealed interface, bare and nil where no alternative is
// chosen, or a slice of it where the choice repeats, and its occurrence, as
// emptiableOccurs lowers it where the choice is emptiable (§3.8.6.6
// cos-choice-range, §3.9.6.3 cos-group-emptiable), so optional exactly there;
// and branches, one per alternative in {particles} order, as a
// choiceContent's.
type choiceSlot struct {
	particle
	branches []choiceBranch
}

func (choiceSlot) isContentParticle() {}
func (choiceSlot) isGroupSlot()       {}

func (c choiceSlot) alternatives() []choiceBranch { return c.branches }

func (c choiceSlot) set(recv, value string) string { return c.assignSealed(recv, value) }

// sequenceSlot is the groupSlot of a sequence "# Particles" holds by its
// occurrence: its particle's field, of a pointer to or a slice of the struct S
// the walk claimed for one occurrence; and item, S and the particles it holds,
// the one alternative an occurrence matches.
type sequenceSlot struct {
	particle
	item choiceBranch
}

func (sequenceSlot) isContentParticle() {}
func (sequenceSlot) isGroupSlot()       {}

func (s sequenceSlot) alternatives() []choiceBranch { return []choiceBranch{s.item} }

func (s sequenceSlot) set(recv, value string) string { return s.assign(recv, value) }

// emptiableOccurs returns the occurrence occurs of an emptiable choice with
// {min occurs} 0, {max occurs} kept: that of an emptiable choiceSlot and of an
// emptiable heldChoice, any number of whose occurrences may be missing, since
// each matches empty (§3.9.6.3 cos-group-emptiable). xsd.NewOccurs and
// xsd.NewUnboundedOccurs cannot reject a {min occurs} of 0, so emptiableOccurs
// panics if they do.
func emptiableOccurs(occurs xsd.Occurs) xsd.Occurs {
	lowered, err := xsd.NewUnboundedOccurs(xsderr.Loc{}, 0)
	if upper, bounded := occurs.Max(); bounded {
		lowered, err = xsd.NewOccurs(xsderr.Loc{}, 0, upper)
	}
	if err != nil {
		panic(err)
	}
	return lowered
}

// branchChildren returns the children of each of branches, in order, a
// choiceContent's, a groupSlot's, a nestedChoice's or a flattenedReach's
// choices'.
func branchChildren(branches []choiceBranch) []contentParticle {
	var children []contentParticle
	for _, b := range branches {
		children = append(children, b.children...)
	}
	return children
}

// particle is what each of an elementOnly's or a nestedContent's particles,
// each of a choiceBranch's children, each of a flattenedReach's branches'
// children, each of a sumChild's members and an openContent's child holds, and
// what the slot of a heldOccurrence and of a heldChoice is, a slot, a
// groupSlot's own, a sumChild's and a wildcardChild's of no expanded name: the
// expanded name of its element declaration, the field of the struct that holds
// its values, as the walk that wrote xsd_gen.go named it, and occurs, the {min
// occurs} and {max occurs} its field holds it at, an alternative's as
// goshape.BranchOccurs raises it, an emptiable choice's as emptiableOccurs
// lowers it and a document element's, a sumChild's member's, a tabledValue's
// child's and a flattenedReach's branch's child's exactly once. occurs is
// never 0..0, so the zero value is invalid (STYLE T1).
type particle struct {
	name   xsd.QName
	field  string
	occurs xsd.Occurs
}

// occurrence returns p itself, which each elementChild arm embeds.
func (p particle) occurrence() particle { return p }

// optional reports whether p's {min occurs} is 0.
func (p particle) optional() bool { return p.occurs.Min() == 0 }

// repeated reports whether p's field is a slice, the Shape
// goshape.ParticleShape gives its occurrence.
func (p particle) repeated() bool { return p.step().shape == goshape.Slice }

// step returns the fieldStep from the struct holding p's field to each value
// the field holds, a heldOccurrence's slot's to each occurrence.
func (p particle) step() fieldStep {
	shape, _ := goshape.ParticleShape(p.occurs, false)
	return fieldStep{field: p.field, shape: shape}
}

// sealedStep returns the fieldStep from the struct holding p's field, which
// holds a sealed interface, to each value the field holds, the nil interface
// among them where p is optional and not repeated: the armStep that follows it
// reaches nothing from that one, so no test of the field's is owed.
func (p particle) sealedStep() fieldStep {
	shape, _ := goshape.ParticleShape(p.occurs, true)
	return fieldStep{field: p.field, shape: shape}
}

// room renders the conjunct, led by " && ", that p's field of the variable
// recv holds fewer values than p's {max occurs}, "" where that is unbounded:
// the count test admitting another child of p to the run the field holds
// (cvc-accept clause 2.2).
func (p particle) room(recv string) string {
	if bound := p.bound(recv); bound != "" {
		return " && " + bound
	}
	return ""
}

// bound renders the test that p's field of the variable recv, p repeated, holds
// fewer values than p's {max occurs}, "" where that is unbounded (cvc-accept
// clause 2.2): room's conjunct, and the whole test admitting another child of p
// where p is an allContent's particle, whose children need not be consecutive.
func (p particle) bound(recv string) string {
	upper, bounded := p.occurs.Max()
	if !bounded {
		return ""
	}
	return fmt.Sprintf("len(%s.%s) < %d", recv, p.field, upper)
}

// opens renders the test that p's field of the variable recv, p the slot of a
// heldOccurrence or a heldChoice, or a groupSlot's particle, admits another
// occurrence beside those it holds and the one in hand, not in it yet: that
// their number is below p's {max occurs} (cvc-accept clause 3.2), "" where
// that is unbounded. Unlike room, whose field already holds the whole run, it
// counts the one in hand.
func (p particle) opens(recv string) string {
	upper, bounded := p.occurs.Max()
	if !bounded {
		return ""
	}
	return fmt.Sprintf("len(%s.%s)+1 < %d", recv, p.field, upper)
}

// short renders, each line led by indent, the statement returning undecided
// where p's field of the variable recv holds fewer values than p's {min occurs}
// (cvc-accept clause 2.1, and clause 3.1 of a heldOccurrence's or a
// heldChoice's slot and of a groupSlot), read once the field holds every value,
// and "" where that is 0 or 1, which the index particle decides, or, of an
// allContent's particle, its element of the variable seen.
func (p particle) short(recv, indent, undecided string) string {
	if p.occurs.Min() <= 1 {
		return ""
	}
	return fmt.Sprintf("%[1]sif len(%[2]s.%[3]s) < %[4]d {\n%[1]s\treturn %[5]s\n%[1]s}\n", indent, recv, p.field, p.occurs.Min(), undecided)
}

// assign renders the statement setting p's field of the variable recv to
// value, the name of a variable or, where p is not optional or is repeated,
// any expression of the field's element type: appended where p is repeated,
// its address where it is optional and not repeated, and itself otherwise.
func (p particle) assign(recv, value string) string {
	switch {
	case p.repeated():
		return fmt.Sprintf("%s.%s = append(%[1]s.%[2]s, %s)", recv, p.field, value)
	case p.optional():
		return fmt.Sprintf("%s.%s = &%s", recv, p.field, value)
	}
	return fmt.Sprintf("%s.%s = %s", recv, p.field, value)
}

// assignSealed renders the statement setting p's field of the variable recv,
// which holds a sealed interface, to value, the name of a variable: appended
// where p is repeated, and itself otherwise, never its address, since the field
// holds the interface itself where p is optional, nil then meaning absent.
func (p particle) assignSealed(recv, value string) string {
	if p.repeated() {
		return p.assign(recv, value)
	}
	return fmt.Sprintf("%s.%s = %s", recv, p.field, value)
}

// leafChild is a particle whose element declaration's governing type is a
// simple type and no union: value, that type's leafValue, which maps its
// character content, whenEmpty, constrainedValue's for that declaration as
// value is, and goType, the Go type each value its field holds is of:
// the one its type's values have in a field, for an inline declaration,
// and the type the walk emitted for the top-level declaration an <element ref>
// particle names (§3.3.2.4 ref.elt.global) or a sumChild's member is. Only
// leafChildOf constructs one.
type leafChild struct {
	particle
	identityTests
	value     leafValue
	whenEmpty string
	goType    string
	// converted reports whether goType is another type than that one, one
	// a decode function converts each mapped value to.
	converted bool
}

func (leafChild) isContentParticle() {}
func (leafChild) isElementChild()    {}
func (leafChild) isSoloChild()       {}
func (leafChild) isMemberChild()     {}
func (leafChild) gathered() bool     { return true }

// site answers c's element, of its value's leaf (atomicOf).
func (c leafChild) site(steps []nodeStep, _ int) (elementSite, fastdecline.Condition) {
	return elementSite{name: c.name, keys: c.keys, steps: steps, leaf: atomicOf(c.value)}, 0
}

// pointed reports whether c's field, in element-only content, holds a
// pointer to the struct xsd_gen.go declares for its leaf's datatype struct:
// c optional, not repeated and not converted, and its leaf's target a
// datatype struct.
func (c leafChild) pointed() bool {
	ls := atomicOf(c.value)
	return c.optional() && !c.repeated() && !c.converted && ls != nil && ls.leaf.datatypeStruct()
}

// assign renders the statement setting c's field of the variable recv to s,
// what its value's function mapped, by copySource where that is copied, through
// pointTo where c is pointed, and converted to goType where c is converted.
func (c leafChild) assign(recv string) string {
	switch {
	case copied(c.value):
		return copySource(recv+"."+c.field, c.step().shape)
	case c.pointed():
		return fmt.Sprintf("pointTo(&%s.%s, s)", recv, c.field)
	case !c.converted:
		return c.particle.assign(recv, "s")
	}
	return c.convert(recv, c.goType)
}

// convert renders the statement setting p's field of the variable recv to s
// converted to goType: through a variable of its own where p is optional and
// not repeated, whose address the field takes, and by particle.assign
// otherwise.
func (p particle) convert(recv, goType string) string {
	if p.optional() && !p.repeated() {
		return fmt.Sprintf("x := %s(s)\n\t\t\t\t%s.%s = &x", goType, recv, p.field)
	}
	return p.assign(recv, goType+"(s)")
}

// anyTypeChild is a particle whose element declaration's governing type is
// xs:anyType itself (§3.4.7 any-type-itself), whose content rawContent holds
// raw, and goType, the Go type each value its field holds is of: the
// raw-content struct AnyType for an inline declaration, and the type the walk
// emitted over it for the top-level declaration an <element ref> particle
// names or a sumChild's member is, which rawContent's value converts to. Only
// anyTypeChildOf constructs one.
type anyTypeChild struct {
	particle
	goType string
}

func (anyTypeChild) isContentParticle() {}
func (anyTypeChild) isElementChild()    {}
func (anyTypeChild) isSoloChild()       {}
func (anyTypeChild) isMemberChild()     {}
func (anyTypeChild) gathered() bool     { return false }

// site answers anyTypeSite's site of c's element.
func (c anyTypeChild) site(steps []nodeStep, _ int) (elementSite, fastdecline.Condition) {
	return anyTypeSite(c.name, steps)
}

// anyTypeSite answers the site of the element of xs:anyType itself named name
// that steps reach, an anyTypeChild's or an anyTypeRoot's: a complex element,
// of xs:anyType's {attribute wildcard}, its content held raw.
func anyTypeSite(name xsd.QName, steps []nodeStep) (elementSite, fastdecline.Condition) {
	return elementSite{name: name, steps: steps, complex: true, wildcard: true, raw: true}, 0
}

// assign renders the statement setting c's field of the variable recv to s,
// the value rawContent returned, of the raw-content struct anyType, converted
// to goType where c's goType is another.
func (c anyTypeChild) assign(recv, anyType string) string {
	if c.goType == anyType {
		return c.particle.assign(recv, "s")
	}
	return c.convert(recv, c.goType)
}

// unionChild is a particle whose element declaration has a governing type of
// {variety} union (Datatypes §2.4.1.3): the unionLeaf that maps its character
// content, whenEmpty, constrainedUnion's for that declaration, and goType, the Go
// type each value its field holds is of: the union's sealed interface, iface, for
// an inline declaration, and the type the walk emitted over that interface for the
// top-level declaration an <element ref> particle names (§3.3.2.4
// ref.elt.global) or a sumChild's member is, which each value of iface is
// assigned to as it stands. Either is a sealed interface, held bare where the
// particle is optional and not repeated, as goshape.ParticleShape gives its
// field, nil then meaning absent. Only unionChildOf constructs one.
type unionChild struct {
	particle
	identityTests
	unionLeaf
	whenEmpty string
	goType    string
}

func (unionChild) isContentParticle() {}
func (unionChild) isElementChild()    {}
func (unionChild) isSoloChild()       {}
func (unionChild) isMemberChild()     {}
func (unionChild) gathered() bool     { return true }

// site answers c's element, of no one leaf: its value is of whichever
// variant's leaf maps it, so it carries no leaf for uniqueStageOf to compare.
func (c unionChild) site(steps []nodeStep, _ int) (elementSite, fastdecline.Condition) {
	return elementSite{name: c.name, keys: c.keys, steps: steps}, 0
}

// assign renders, as assignSealed does, the statement setting c's field of the
// variable recv to s, the value c's decode function mapped.
func (c unionChild) assign(recv string) string { return c.assignSealed(recv, "s") }

// wildcardChild is a particle of a content sequence or all, an alternative of a
// content choice or of a choice in a content sequence, or a particle of a model
// group alternative of a choice, whose term is a wildcard, or an openContent's
// {wildcard}: its particle, of no expanded name, which each child the wildcard
// admits has instead, its field holding each such child raw, as a value of the
// raw-content struct the walk named for an element; and decision, how its
// decode function, which reads the child through its end tag, decides one. It
// is no soloChild, being of no element declaration. Only wildcardChildOf and
// openContentOf construct one a content holds, and wildcardContent.match and
// rawHold.child one whose decode function alone is read.
type wildcardChild struct {
	particle
	decision wildcardDecision
}

func (wildcardChild) isContentParticle() {}
func (wildcardChild) isElementChild()    {}

// admits renders the test a start case for c makes of a start tag n: that n's
// expanded name is one of the decision's matches', or, for a namedWildcard, one
// it holds raw, or, for a laxWildcard or a skipWildcard, one its rawChild does
// not refuse, "" where the decision takes every name. Of a content choice's
// alternative, none holds a name a new Matcher attributes to another one, so no
// two alternatives' start cases admit one first child, whichever comes first,
// and each may hold a name a later particle of a model group alternative has;
// of a content sequence's or an all's particle or a model group alternative's,
// a name may be an element particle's too: startCases.source renders each
// element particle's cases ahead; and of an openContent's child, each may hold
// a name a particle takes at another place, which openContent.cases tells
// apart. wildcardDecision is a sealed sum, so the switch is STYLE T2's
// sealed-sum exception.
func (c wildcardChild) admits() string {
	names := c.decision.matchList().names()
	var raw rawChild
	switch d := c.decision.(type) {
	case namedWildcard:
		return namedIn(slices.Concat(names, d.held), "n")
	case laxWildcard:
		raw = d.raw
	case skipWildcard:
		raw = d.raw
	}
	refuses := raw.behind(names).refuses()
	if refuses == "" {
		return ""
	}
	return "!(" + refuses + ")"
}

// cases renders the start case of childCases for c, whose match mark records,
// whose child the first of fns, wildcardFunction's of c, reads through its end
// tag, as wholeCase does, whose name test the second makes, and which
// types.store holds in its field of recv's variable; it has no end case.
func (c wildcardChild) cases(mark, test, opens string, fns []string, recv receiver, undecided string, types childTypes) string {
	admits := ""
	if len(fns) > 1 {
		admits = fns[1] + "(n)"
	}
	return wholeCase(test, admits, opens, mark, fns[0], types.readingMatch(c.decision, undecided)+types.store(c, "s", c.assign(recv.name, "s"), recv, undecided), undecided, childArguments(c, heldElement))
}

// claimCase renders the case of the switch on a start tag n read at depth 1
// returning undecided for a child whose namespace name c's wildcard allows,
// where test, the test of c's start case, holds. Behind that start case, it
// keeps a child of c's particle that admits does not admit, whose name
// wildcardDecisionOf leaves undecided, from an openContent's case, as the
// package doc's "# The Emitter seam" states among what an {open content}
// leaves undecided, its {disallowed names} unread.
func (c wildcardChild) claimCase(test, undecided string) string {
	admits := ""
	if refuses := c.decision.namespaceNames().refuses("n.Name().Space()"); refuses != "" {
		admits = "!(" + refuses + ")"
	}
	return startCase(test, admits, "", "return "+undecided)
}

// source renders the parameters, results and body of c's decode function,
// whose raw-content structs raw names. Called with the reader r, the start
// tag n r has just read, which admits admits, and, where takesParent answers
// it, n's parent, it returns ok true with n's element held raw where the
// element names a leafMatch, leafContent gives its character content and the
// match's decodeN accepts that, its value bound to the parent by bindSource
// or discarded, or names a complexMatch and holdMatch holds it, and, for any
// other, where rawContent of a laxWildcard or of a namedWildcard that holds a
// name raw, or rawSkipped of a skipWildcard, returns its content; and the zero
// value and ok false for every other element. wildcardDecision and matchContent
// are sealed sums, so the switches are STYLE T2's sealed-sum exception.
func (c wildcardChild) source(raw rawNames) string {
	var matches strings.Builder
	for _, m := range c.decision.matchList().ordered() {
		fmt.Fprintf(&matches, "\tcase [2]string{%q, %q}:\n", m.name.Space, m.name.Local)
		switch mc := m.content.(type) {
		case leafMatch:
			fmt.Fprintf(&matches, "\t\tcontent, ok := leafContent(r, n)\n\t\tif !ok {\n\t\t\treturn zero, false\n\t\t}\n%s\t\tv := rawElement(n)\n\t\tv.Content.Text = string(content)\n\t\treturn v, true\n", checkSource("decode"+m.typ+"(content)", bindSource(mc), nestedUndecided, 2))
		case complexMatch:
			fmt.Fprintf(&matches, "\t\treturn holdMatch(r, n, %s, %s)\n", parentName, m.function())
		}
	}
	matched := ""
	if matches.Len() > 0 {
		matched = fmt.Sprintf("\tswitch [2]string{n.Name().Space(), n.Name().Local()} {\n%s\t}\n", matches.String())
	}
	held := func(call string) string {
		return fmt.Sprintf("\tcontent, ok := %s\n\tif !ok {\n\t\treturn zero, false\n\t}\n\treturn %s{Space: n.Name().Space(), Local: n.Name().Local(), Content: content}, true\n", call, raw.element)
	}
	rawContent := held(rawContentName + "(" + childArguments(c, sameElement) + ")")
	rest := "\treturn zero, false\n"
	switch d := c.decision.(type) {
	case laxWildcard:
		rest = rawContent
	case skipWildcard:
		rest = held("rawSkipped(r, n)")
	case namedWildcard:
		if len(d.held) > 0 {
			rest = rawContent
		}
	}
	return fmt.Sprintf("(r nodeReader, n *xmltree.StartElement%[4]s) (%[1]s, bool) {\n\tvar zero %[1]s\n%[2]s%[3]s}\n", raw.element, matched, rest, contextParameters(takesParent(c), takesInherited(c)))
}

// openContent is the {open content} (§3.4.1) of an elementOnly's or a
// nestedContent's type: mode, its {mode}; and child, its {wildcard}, a
// wildcardChild of any number of children, its field the type's open-content
// field (the package doc's "# Open content"). It is no particle (§3.4.4.4
// key-att-to), so no content lists it among its own. A nil *openContent stands
// for a type with none. Only openContentOf constructs one.
type openContent struct {
	mode  xsd.OpenContentMode
	child wildcardChild
}

// takers returns o's child, none where o is nil.
func (o *openContent) takers() []contentParticle {
	if o == nil {
		return nil
	}
	return []contentParticle{o.child}
}

// cases returns starts, the cases of a decode function's switch on a start tag
// n read at depth 1 that admit a child for a particle, with o's around them,
// its child held as types gives it, starts itself where o is nil: behind them,
// one taking a child no particle takes at its place (cvc-complex-content
// clauses 2.3 and 3.3), starts holding refusalCases' and, of an all's
// wildcardChild, claimCase's, where o's child admits its name (clauses 2.4 and
// 3.4), by the decode function the last of fns names; and, of {mode} suffix,
// ahead of them, the same for each child once o's field holds one, the suffix
// begun (clause 2.1), a name o's child does not admit then undecided, never a
// particle's. Neither records anything but the child, so the tests of each
// particle's {min occurs} read the others alone (clauses 2.2 and 3.2).
func (o *openContent) cases(starts string, fns [][]string, undecided string, types childTypes) string {
	if o == nil {
		return starts
	}
	taken := func(test string) string {
		return o.child.cases("", test, "", fns[len(fns)-1], receiver{name: "v"}, undecided, types)
	}
	if o.mode != xsd.OpenContentSuffix {
		return starts + taken("")
	}
	begun := fmt.Sprintf("len(v.%s) > 0", o.child.field)
	ahead := taken(begun)
	if len(fns[len(fns)-1]) > 1 {
		ahead += startCase(begun, "", "", "return "+undecided)
	}
	return ahead + starts + taken("")
}

// sumChild is an <element ref> particle whose field holds the sealed interface
// the walk emitted over the substitution group of the head it names
// (goshape.SubstitutionSum): iface, that interface; its particle, of no
// expanded name, which each of its members has instead, the field and the
// particle's own occurrence, which counts the children of every member
// together (cvc-accept clause 2); and branches, one per declaration of the
// group with {abstract} false, in group order, the members a child may name
// (cvc-accept clause 2.3). It has none where an abstract head's group holds no
// such declaration, no child then matching it, and a child naming an abstract
// declaration of the group matches none (cvc-elt clause 2). A repeated field
// holds one branch value per child, where a repeated heldChoice's holds one
// per run. Only sumChildOf constructs one.
type sumChild struct {
	particle
	iface    string
	branches []sumBranch
}

// sumBranch is one member of a sumChild: name, the branch struct the walk
// claimed for it, and child, the member at an occurrence of exactly once, its
// field the branch struct's one field, whose governing type decides a child
// naming the member (cvc-elt clause 5.2.1).
type sumBranch struct {
	name  string
	child memberChild
}

func (sumChild) isContentParticle() {}
func (sumChild) isElementChild()    {}

// members returns each of c's branches' member, in group order.
func (c sumChild) members() []contentParticle {
	children := make([]contentParticle, len(c.branches))
	for k, b := range c.branches {
		children[k] = b.child
	}
	return children
}

// choices returns the choiceBranch of each of c's branches, in group order,
// which holds its one member.
func (c sumChild) choices() []choiceBranch {
	choices := make([]choiceBranch, len(c.branches))
	for k, b := range c.branches {
		choices[k] = choiceBranch{name: b.name, children: []contentParticle{b.child}}
	}
	return choices
}

// nestedChild is a particle whose element declaration's governing type is a
// complex type other than xs:anyType itself: typ, that type, whose content
// the type's own decode function decodes.
type nestedChild struct {
	particle
	identityTests
	typ *nestedType
}

// nestedType is the governing type of a nestedChild or of a matchedDecl, one
// value, compared by identity, however many particles are of it (nestedTable),
// but for a type of simple content, whose content reads the {value constraint}
// of its particle's declaration, so that each particle has its own: content,
// its content, whose particles may be of the type itself, nil while
// nestedTypeOf walks it and where it is declined; and the three facts
// nestedTable.close fixes of any other content once every type
// it names is walked, each true of a type by way of the types
// it names, which may name it: takesParent, whether its decode
// function takes the idElement of its parent, as records answers of its
// content; takesInherited, whether it takes its element's [inherited
// attributes], as holdsTable answers of what it holds; and recursive, whether
// it reaches itself, so that its decode function calls itself through those of
// its children.
type nestedType struct {
	content        nestedVariety
	takesParent    bool
	takesInherited bool
	recursive      bool
}

// siteLevels is the number of nested types, one below the other, whose
// elements a unique's, key's or keyref's paths are followed through, the type of
// the element their declaration governs not counted: the package doc's "# The
// Emitter seam" admits a unique or a key over none that a third stands below,
// since an elementSite lists each path down to an element, and a type that
// reaches itself has no end of those.
const siteLevels = 2

func (nestedChild) isContentParticle() {}
func (nestedChild) isElementChild()    {}
func (nestedChild) isSoloChild()       {}
func (nestedChild) isMemberChild()     {}
func (nestedChild) gathered() bool     { return false }

// site answers c's complex element, of its nestedVariety's uses and
// attributeWildcard: what simpleContent's elementSite gives where that variety
// is a nestedSimple, no child where it is a nestedEmpty, and otherwise the sites
// childSites gives its children, each described for levels less c's own type, or
// the first Condition it declines one on; or, where levels is 0, whatever the
// variety, or where the type's content is nil, UniqueNestedDeep. That test comes
// first: no other ends the walk of a type that reaches itself. identified asks for
// the site of a child while the types its parent stands in are being walked, so a
// nil content is that of one of those, which holds the child asked for at some
// depth, whose own type then reaches itself, or of a type declined since the last
// nestedTable.close, which declines each type naming it in turn. nestedVariety is a
// closed sum, so the switch is STYLE T2's sealed-sum exception.
func (c nestedChild) site(steps []nodeStep, levels int) (elementSite, fastdecline.Condition) {
	if levels == 0 || c.typ.content == nil {
		return elementSite{}, fastdecline.UniqueNestedDeep
	}
	s := elementSite{name: c.name, keys: c.keys, steps: steps, complex: true, uses: c.typ.content.attributeUses().uses, wildcard: c.typ.content.attributeWildcard() != nil}
	var declined fastdecline.Condition
	switch n := c.typ.content.(type) {
	case nestedSimple:
		s = n.elementSite(c.name, steps)
		s.keys = c.keys
	case nestedChoice:
		s.children, declined = branchSites(n.branches, n.held.steps(), n.isMixed(), levels-1)
	case nestedFlattened:
		s.children, declined = n.reach.sites(levels - 1)
	case nestedContent:
		s.children, declined = childSites(n.takers(), holderSteps(n.content), n.mixed, levels-1)
	}
	return s, declined
}

// sealed reports whether each value c's field holds is a sealed interface, c's
// variety a sealed nestedChoice. nestedVariety is a closed sum, so the
// assertion is STYLE T2's sealed-sum exception.
func (c nestedChild) sealed() bool {
	n, isChoice := c.typ.content.(nestedChoice)
	return isChoice && n.sealed()
}

// assign renders the statement setting c's field of the variable recv to s,
// the value its nestedVariety's decode function returned, as assignSealed
// renders it where that variety is a sealed nestedChoice, and as
// particle.assign does otherwise.
func (c nestedChild) assign(recv string) string {
	if c.sealed() {
		return c.assignSealed(recv, "s")
	}
	return c.particle.assign(recv, "s")
}

// nillableChild is a particle whose element declaration is nillable
// (nillableDeclaration), whose field holds the Nillable[T, A] of its wrap, held
// bare where the particle is optional and not repeated, as
// goshape.ParticleShape gives a sealed interface's field, nil then meaning
// absent: content, how its decode function, which reads the child through its
// end tag, decodes one not nilled, a particle occurring exactly once whose
// field is the Content arm's. It is no memberChild: codec declines a nillable
// member of a substitution group, and particleTerms with it. Only
// nillableChildOf constructs one.
type nillableChild struct {
	particle
	identityTests
	wrap    nillableWrap
	content nillableContent
}

func (nillableChild) isContentParticle() {}
func (nillableChild) isElementChild()    {}
func (nillableChild) isSoloChild()       {}

// nillableContent is what a nillableChild's Content arm holds, by its
// declaration's governing type: a leafChild, a unionChild or a nestedChild,
// sealed by isNillableContent, so never an anyTypeChild, whose field no
// Nillable wraps, nor a nillableChild.
type nillableContent interface {
	typedChild
	isNillableContent()
}

func (leafChild) isNillableContent()   {}
func (unionChild) isNillableContent()  {}
func (nestedChild) isNillableContent() {}

// site answers c's content's site, which has c's own name, nillable by c's wrap
// and of c's keys, or the Condition its content's declines on.
func (c nillableChild) site(steps []nodeStep, levels int) (elementSite, fastdecline.Condition) {
	s, declined := c.content.site(steps, levels)
	s.nillable, s.keys = &c.wrap, c.keys
	return s, declined
}

// startUses returns the attributeSet and {attribute wildcard} of c's governing type,
// none of a simple type's. nillableContent is a closed sum, so the assertion is STYLE
// T2's sealed-sum exception.
func (c nillableChild) startUses() (attributeSet, *attributeWildcard) {
	n, isNested := c.content.(nestedChild)
	if !isNested {
		return attributeSet{}, nil
	}
	return n.typ.content.attributeUses(), n.typ.content.attributeWildcard()
}

// source renders the parameters, results and body of c's decode function, whose
// content is mapped by the function fn, as particleSource's fns map it, whose
// attribute uses by uses and whose attributeWildcard's matches by matches, as
// its nestedVariety's decode function maps them, each value of the raw-content
// struct attribute. Called with the reader r and the start tag n r has just
// read, which its caller's startAdmits admits with xsi:nil, and, where
// takesParent answers it, n's parent, it returns ok true with the Nilled arm
// where isNilled answers that n is nilled, its Attributes read from n as c's
// type's own attribute fields are, so that a required use missing leaves it
// undecided (cvc-complex-type clauses 2 and 3), their ID and IDREF values
// recorded on n, a self of that arm's own, and noContent finds the element
// empty (cvc-elt clause 3.2.3.1), no test of its content model run
// (cvc-complex-type clause 1); with the Content arm where n is not nilled and
// fn, reading the same n and so called on n's parent, decodes its content, a
// leaf's ID or IDREF value recorded on that parent; and the zero value and ok
// false for every other element, its caller then reading r no further. Its
// source names no declaration and no caller, but renders the whenEmpty of c's
// content and calls fn, so it is the same from every caller whose declaration
// has the same {value constraint}, and no other.
func (c nillableChild) source(fn string, uses, matches []string, attribute string) string {
	attributeUses, wildcard := c.startUses()
	return fmt.Sprintf(`(r nodeReader, n *xmltree.StartElement%[9]s) (%[1]s, bool) {
	var zero %[1]s
	nilled, ok := isNilled(n)
	if !ok {
		return zero, false
	}
	if nilled {
		var v %[2]s
%[10]s%[3]s		if !noContent(r) {
			return zero, false
		}
		return %[4]s{%[5]s: v}, true
	}
%[6]s	var c %[7]s
	%[8]s
	return c, true
}
`, c.wrap.sum(), c.wrap.attributes, startSource(attributeUses, uses, wildcardCases(wildcard, matches, attribute, selfName, nestedUndecided, true), true, selfName, nestedUndecided), c.wrap.nilledArm(), attributesField, contentRead(c.content, fn), c.wrap.contentArm(), childAssign(c.content, "c", ""), contextParameters(takesParent(c), takesInherited(c)), selfSource(records(nil, attributeUses.uses, wildcard)))
}

// contentRead renders the statements, nested one tab deep, that read into the
// variable s, from the start tag n the reader r has just read through its end
// tag, the value of an element c governs, for a decode function called on that
// very element: what fn maps its character content to, empty first whenEmpty, of
// a leafChild or a unionChild, its ID and IDREF values recorded on parent, and
// what fn, reading the element itself, returns of any other. What fn does not
// decide returns nestedUndecided. typedChild is a sealed sum, so the switch is
// STYLE T2's exception.
func contentRead(c typedChild, fn string) string {
	const characters = "\tcontent, ok := characterContent(r)\n\tif !ok {\n\t\treturn zero, false\n\t}\n"
	switch c := c.(type) {
	case leafChild:
		return characters + whenEmptySource(c.whenEmpty, "content", 1) + "\ts, err := " + c.value.call(fn, "content", "n.LookupPrefix") + "\n\tif err != nil {\n\t\treturn zero, false\n\t}\n" + c.value.roleTests("s", parentName, nestedUndecided, 1)
	case unionChild:
		return characters + whenEmptySource(c.whenEmpty, "content", 1) + "\ts, err := " + c.call(fn, "content", "n.LookupPrefix") + "\n\tif err != nil {\n\t\treturn zero, false\n\t}\n" + c.roleTests("s", parentName, nestedUndecided, 1)
	}
	return "\ts, ok := " + fn + "(" + childArguments(c, sameElement) + ")\n\tif !ok {\n\t\treturn zero, false\n\t}\n"
}

// tabledChild is a particle whose element declaration has a {type table}
// (§3.3.4.1 key-cta-select): selection, which of the declaration's governing
// types governs an element, and value, the Go value holding an element of each.
// Its own decode function, which reads the child through its end tag, runs the
// {test}s on the child's start tag and [inherited attributes] and then decodes
// the child as the one type selected does, so a start case for it reads the
// child's name alone. Only tabledChildOf constructs one. "Tabled" of a fastFunc
// is another matter, its idTable's.
type tabledChild struct {
	particle
	selection
	value tabledValue
}

func (tabledChild) isContentParticle() {}
func (tabledChild) isElementChild()    {}
func (tabledChild) isSoloChild()       {}
func (tabledChild) isMemberChild()     {}
func (tabledChild) gathered() bool     { return false }

// site answers UniqueTypeTable: which attributes and children an element of c
// has, and where its value sits, its {type table} decides at run time.
func (tabledChild) site([]nodeStep, int) (elementSite, fastdecline.Condition) {
	return elementSite{}, fastdecline.UniqueTypeTable
}

// assign renders the statement setting c's field of the variable recv to s, the
// value c's decode function returned.
func (c tabledChild) assign(recv string) string {
	if c.value.goType().sealed {
		return c.assignSealed(recv, "s")
	}
	return c.particle.assign(recv, "s")
}

// children returns the child of each governing type c's selection selects, in
// c.types' order: those c's decode function decodes.
func (c tabledChild) children() []contentParticle {
	var children []contentParticle
	for i, child := range c.value.children() {
		if c.selects(i) {
			children = append(children, child)
		}
	}
	return children
}

// tabledValue is the Go value of a tabledChild by the number of its
// declaration's governing types ("An element declaration's governing types"): a
// soleType of one, or a typeSum of two or more, sealed by isTabledValue, the
// sealed sum STYLE T2 allows a schema-closed set.
type tabledValue interface {
	// goType returns the type of the value, sealed where it is an interface.
	goType() emittedType
	// children returns the child of each governing type, in slot order, each
	// occurring exactly once.
	children() []typedChild
	// decoded renders the statements returning, as a value of goType, the
	// variable s contentRead gives of children's i-th, rawContent's value being of
	// the raw-content struct anyType.
	decoded(i int, anyType string) string
	// holder returns the struct whose field holds the value of children's
	// i-th, holder the one holding a field of goType.
	holder(i int, holder string) string
	isTabledValue()
}

// soleType is the tabledValue of a declaration of one governing type, every
// other slot of whose table holds that type again, xs:error or a complex type
// with {abstract} true: typ, the type the declaration has with no table, and
// child, that type's child.
type soleType struct {
	typ   emittedType
	child typedChild
}

func (soleType) isTabledValue() {}

func (v soleType) goType() emittedType    { return v.typ }
func (v soleType) children() []typedChild { return []typedChild{v.child} }

func (v soleType) decoded(_ int, anyType string) string {
	if leaf, isLeaf := v.child.(leafChild); isLeaf && copied(leaf.value) {
		return fmt.Sprintf("\tvar v %s\n\t%s\n\treturn v, true\n", v.typ.name, copySource("v", goshape.ValueShape))
	}
	return "\treturn " + childValue(v.child, anyType) + ", true\n"
}

func (soleType) holder(_ int, holder string) string { return holder }

// typeSum is the tabledValue of a declaration of two or more governing types:
// iface, the sealed interface the walk emitted over them, and branches, one per
// type, in slot order.
type typeSum struct {
	iface    string
	branches []typeBranch
}

// typeBranch is one governing type of a typeSum: name, the branch struct the walk
// claimed for it, and child, the type's child, its field that struct's one field.
type typeBranch struct {
	name  string
	child typedChild
}

func (typeSum) isTabledValue() {}

func (v typeSum) goType() emittedType { return emittedType{name: v.iface, sealed: true} }

func (v typeSum) children() []typedChild {
	children := make([]typedChild, len(v.branches))
	for i, b := range v.branches {
		children[i] = b.child
	}
	return children
}

func (v typeSum) decoded(i int, anyType string) string {
	b := v.branches[i]
	return fmt.Sprintf("\tvar v %s\n\t%s\n\treturn v, true\n", b.name, childAssign(b.child, "v", anyType))
}

func (v typeSum) holder(i int, _ string) string { return v.branches[i].name }

// source renders the parameters, results and body of c's decode function, the
// i-th of whose governing types is mapped by the function fns[i], "" of one no
// slot selects, rawContent's value of the raw-content struct anyType. Called
// with the reader r, the start tag n r has just read, of c's name, n's parent
// where takesParent answers it, and n's [inherited attributes], it returns ok
// true with the value the type c's selection selects gives n's element: the
// first alternative whose {test} is true, else the default (key-cta-select),
// each {test} read off n and the [inherited attributes] and never off a decoded
// field. Behind each alternative's case, whose {test} is then not true, one more
// leaves the element undecided where a cast of that {test} meets a conversion
// fault: behind it, since a {test} that is true is true whatever value the fault
// withholds, and ahead of the next alternative's, which is selected only where
// this {test} is false. That type's own start test then admits n's attributes, so
// an xsi:type, which would override the selection (cvc-elt clause 4), leaves the
// element undecided. A slot of no governing type, that fault, and whatever that
// type does not decide, return the zero value and ok false, the caller then
// reading r no further.
//
// names is what each {test}'s source calls it by.
func (c tabledChild) source(fns []string, names testNames, anyType string) string {
	arm := func(o outcome) string {
		i, governs := o.(typeOutcome)
		if !governs {
			return "\treturn zero, false\n"
		}
		child := c.value.children()[i]
		admits := ""
		if uses, open, nillable := startRead(child); !open {
			admits = fmt.Sprintf("\tif !%s {\n\t\treturn zero, false\n\t}\n", startAdmits(c.name, uses, false, nillable))
		}
		return admits + contentRead(child, fns[i]) + c.value.decoded(int(i), anyType)
	}
	var arms strings.Builder
	for _, a := range c.alternatives {
		fmt.Fprintf(&arms, "\tcase %s:\n\t// The {test} is %q (key-cta-ta-select).\n%s", a.condition.is(true, names), a.test.Expression(), arm(a.outcome))
		if faults := faultTests(a.condition, names); len(faults) > 0 {
			fmt.Fprintf(&arms, "\tcase %s:\n\t// A cast of that {test}, which is not true, meets a conversion fault.\n\treturn zero, false\n", strings.Join(faults, " || "))
		}
	}
	return fmt.Sprintf("(r nodeReader, n *xmltree.StartElement%[1]s) (%[2]s, bool) {\n\tvar zero %[2]s\n\tswitch {\n%[3]s\tdefault:\n\t// The {default type definition}'s type is selected (key-cta-select clause 2).\n%[4]s\t}\n}\n", contextParameters(takesParent(c), takesInherited(c)), c.value.goType().name, arms.String(), arm(c.otherwise))
}

// testCondition is an xpath.CTACondition as a decode function renders it: an
// attributeTest, a notTest, an allTest or an anyTest, sealed by isTestCondition,
// the sealed sum STYLE T2 allows a schema-closed set. Only testConditionOf
// constructs one from a {test}.
type testCondition interface {
	// is renders the condition's being want, true or false, as a Go boolean
	// expression over the start tag n and the variable inherited of a
	// tabledChild's decode function. Where the condition raises an error, or has
	// no value for a conversion fault of a cast, it is neither, and both
	// expressions are false, so a caller asks for the one it wants and never
	// negates the other; the root is asked for true alone, an error making the
	// {test} false (key-cta-ta-select clause 2), and faultTests then for a fault.
	is(want bool, names testNames) string
	// tests returns the attributeTests the condition is of, in written order,
	// itself where it is one.
	tests() []attributeTest
	isTestCondition()
}

// attributeTest is a testCondition on the attributes themselves: a textTest, a
// presenceTest, a numberTest, a booleanTest, an intTest or an intPairTest.
type attributeTest interface {
	testCondition
	// parse is the leaf and stages the test maps an attribute's value by, nil
	// where it maps none.
	parse() *leafStages
	// casts returns each cast the test makes, as attributeCastSource renders it,
	// its attribute mapped by parse's leaf and stages, none where parse is nil:
	// the one list both is and faultTests read a cast from.
	casts() []string
	// helpers returns the sources of the helpers what is renders calls, and
	// faultTests of the test's casts, beside attributeOfSource and
	// integerOfSource.
	helpers() []string
	// integral reports whether what is renders calls integerOf.
	integral() bool
}

// testNames names what a testCondition's source calls: parse, the function
// mapping a lexical by an attributeTest's leaf and stages; and number, the
// variable holding what the leaf of a numberTest maps its numeral to. Its
// initializer's panic is reached only by a backend that breaks the value.Mapping
// or value.Emitter contract, numberTestOf declining a numeral any other refuses.
type testNames struct {
	parse  func(leafStages) string
	number func(ls leafStages, numeral string) string
}

// testConditionOf returns c as a testCondition, each cast's leaf the one
// builtinLeaf gives its target under b, and the zero Condition; or the first
// Condition, in written order, builtinLeaf declines a target or numberTestOf a
// comparison on. It is the one place codegen reads which condition an
// xpath.CTACondition is: one with no case is an error, as in typeConditionOf,
// never a condition rendered as no test.
func (e *emitter) testConditionOf(c xpath.CTACondition, b value.Backend) (testCondition, fastdecline.Condition, error) {
	members := func(of []xpath.CTACondition) ([]testCondition, fastdecline.Condition, error) {
		conditions := make([]testCondition, len(of))
		for i, m := range of {
			condition, c, err := e.testConditionOf(m, b)
			if err != nil || c != 0 {
				return nil, c, err
			}
			conditions[i] = condition
		}
		return conditions, 0, nil
	}
	switch c := c.(type) {
	case xpath.AttributeText:
		return textTest{c}, 0, nil
	case xpath.AttributePresence:
		return presenceTest{c}, 0, nil
	case xpath.AttributeNumber:
		return e.numberTestOf(c, b)
	case xpath.BooleanCast:
		ls, declined, err := e.builtinLeaf("boolean", b)
		return booleanTest{c, ls}, declined, err
	case xpath.IntCast:
		ls, declined, err := e.builtinLeaf("int", b)
		return intTest{c, ls}, declined, err
	case xpath.IntCastPair:
		ls, declined, err := e.builtinLeaf("int", b)
		return intPairTest{c, ls}, declined, err
	case xpath.CTANegation:
		of, declined, err := e.testConditionOf(c.Of(), b)
		return notTest{of}, declined, err
	case xpath.CTAConjunction:
		of, declined, err := members(c.Members())
		return allTest{of}, declined, err
	case xpath.CTADisjunction:
		of, declined, err := members(c.Members())
		return anyTest{of}, declined, err
	default:
		return nil, 0, fmt.Errorf("a condition of the form %T, which codegen renders no test of", c)
	}
}

// decided renders the test call, a Go boolean expression of a condition that
// raises no error, being want.
func decided(call string, want bool) string {
	if want {
		return call
	}
	return "!" + call
}

// attributeCastSource renders the attributeCast of the attribute name, empty as
// its field empty is.
func attributeCastSource(name xsd.QName, empty bool) string {
	return fmt.Sprintf("attributeCast{name: [2]string{%q, %q}, empty: %t}", name.Space, name.Local, empty)
}

// castIsCall renders the call of castIs over the attributeCast cast, its
// attribute mapped by ls, where holds is the Go boolean expression of the
// condition over that value, v.
func castIsCall(cast string, ls leafStages, holds string, want bool, names testNames) string {
	return fmt.Sprintf("castIs(n, %s, %s, %s, func(v %s) bool { return %s }, %t)", inheritedName, cast, names.parse(ls), goSource(ls.result()), holds, want)
}

// faultTests renders, for each distinct cast of c, in written order, the call of
// castFaults on it, a Go boolean expression over what testCondition.is's are.
func faultTests(c testCondition, names testNames) []string {
	var calls []string
	for _, t := range c.tests() {
		for _, cast := range t.casts() {
			call := fmt.Sprintf("castFaults(n, %s, %s, %s)", inheritedName, cast, names.parse(*t.parse()))
			if !slices.Contains(calls, call) {
				calls = append(calls, call)
			}
		}
	}
	return calls
}

// textTest is the testCondition of an xpath.AttributeText.
type textTest struct{ xpath.AttributeText }

func (t textTest) is(want bool, _ testNames) string {
	return decided(fmt.Sprintf("attributeIs(n, %s, %q, %q, %q)", inheritedName, t.Name().Space, t.Name().Local, t.Operand()), want)
}
func (t textTest) tests() []attributeTest { return []attributeTest{t} }
func (textTest) parse() *leafStages       { return nil }
func (textTest) casts() []string          { return nil }
func (textTest) helpers() []string        { return []string{attributeIsSource} }
func (textTest) integral() bool           { return false }
func (textTest) isTestCondition()         {}

// presenceTest is the testCondition of an xpath.AttributePresence.
type presenceTest struct{ xpath.AttributePresence }

func (t presenceTest) is(want bool, _ testNames) string {
	return decided(fmt.Sprintf("hasAttribute(n, %s, %q, %q)", inheritedName, t.Name().Space, t.Name().Local), want)
}
func (t presenceTest) tests() []attributeTest { return []attributeTest{t} }
func (presenceTest) parse() *leafStages       { return nil }
func (presenceTest) casts() []string          { return nil }
func (presenceTest) helpers() []string        { return []string{hasAttributeSource} }
func (presenceTest) integral() bool           { return false }
func (presenceTest) isTestCondition()         {}

// numberTest is the testCondition of an xpath.AttributeNumber, double the leaf
// and stages of xs:double, whose float64s Go's operators compare as
// xpath20.md §3.5.2 does two xs:doubles, NaN among them. Only numberTestOf
// constructs one.
type numberTest struct {
	xpath.AttributeNumber
	double leafStages
}

// numberTestOf returns the numberTest of c and the zero Condition; or, where
// builtinLeaf declines xs:double under b, its Condition, and where parsedBy's
// test of xs:double's governing mapping fails c's numeral, TypeTableNumeral:
// the function the mapping's Emitter writes may refuse that numeral, and the
// generated package would panic at its initialization. Its error is
// builtinLeaf's, or a fault resolving that mapping.
func (e *emitter) numberTestOf(c xpath.AttributeNumber, b value.Backend) (testCondition, fastdecline.Condition, error) {
	ls, declined, err := e.builtinLeaf("double", b)
	if err != nil || declined != 0 {
		return nil, declined, err
	}
	governing, _, err := value.GoverningMapping(b, e.schema, ls.simple)
	if err != nil {
		return nil, 0, err
	}
	if parsedBy(governing)(c.Operand()) != 0 {
		return nil, fastdecline.TypeTableNumeral, nil
	}
	return numberTest{c, ls}, 0, nil
}

func (t numberTest) is(want bool, names testNames) string {
	holds := fmt.Sprintf("v %s %s", t.Comparator(), names.number(t.double, t.Operand()))
	return castIsCall(t.casts()[0], t.double, holds, want, names)
}
func (t numberTest) tests() []attributeTest { return []attributeTest{t} }
func (t numberTest) parse() *leafStages     { return &t.double }
func (t numberTest) casts() []string        { return []string{attributeCastSource(t.Name(), true)} }
func (numberTest) helpers() []string        { return []string{castSource, castFaultsSource, castIsSource} }
func (numberTest) integral() bool           { return false }
func (numberTest) isTestCondition()         {}

// booleanTest is the testCondition of an xpath.BooleanCast, boolean the leaf and
// stages of xs:boolean.
type booleanTest struct {
	xpath.BooleanCast
	boolean leafStages
}

func (t booleanTest) is(want bool, names testNames) string {
	return castIsCall(t.casts()[0], t.boolean, "v", want, names)
}
func (t booleanTest) tests() []attributeTest { return []attributeTest{t} }
func (t booleanTest) parse() *leafStages     { return &t.boolean }
func (t booleanTest) casts() []string {
	return []string{attributeCastSource(t.Cast().Name(), t.Cast().AllowsEmpty())}
}
func (booleanTest) helpers() []string { return []string{castSource, castFaultsSource, castIsSource} }
func (booleanTest) integral() bool    { return false }
func (booleanTest) isTestCondition()  {}

// intTest is the testCondition of an xpath.IntCast, int the leaf and stages of
// xs:int, which map to an int32. Its operand may be one no int32 holds.
type intTest struct {
	xpath.IntCast
	int leafStages
}

func (t intTest) is(want bool, names testNames) string {
	return castIsCall(t.casts()[0], t.int, integerCondition(t.Of(), "big.NewInt(int64(v))"), want, names)
}
func (t intTest) tests() []attributeTest { return []attributeTest{t} }
func (t intTest) parse() *leafStages     { return &t.int }
func (t intTest) casts() []string {
	return []string{attributeCastSource(t.Cast().Name(), t.Cast().AllowsEmpty())}
}
func (intTest) helpers() []string { return []string{castSource, castFaultsSource, castIsSource} }
func (intTest) integral() bool    { return true }
func (intTest) isTestCondition()  {}

// intPairTest is the testCondition of an xpath.IntCastPair, int as an intTest's.
type intPairTest struct {
	xpath.IntCastPair
	int leafStages
}

func (t intPairTest) is(want bool, names testNames) string {
	casts := t.casts()
	return fmt.Sprintf("castPairIs(n, %s, %s, %s, %s, func(l, r %s) bool { return l %s r }, %t)", inheritedName, casts[0], casts[1], names.parse(t.int), goSource(t.int.result()), t.Comparator(), want)
}
func (t intPairTest) tests() []attributeTest { return []attributeTest{t} }
func (t intPairTest) parse() *leafStages     { return &t.int }
func (t intPairTest) casts() []string {
	left, right := t.Left(), t.Right()
	return []string{attributeCastSource(left.Name(), left.AllowsEmpty()), attributeCastSource(right.Name(), right.AllowsEmpty())}
}
func (intPairTest) helpers() []string {
	return []string{castSource, castFaultsSource, castPairIsSource}
}
func (intPairTest) integral() bool   { return false }
func (intPairTest) isTestCondition() {}

// notTest is the testCondition of an xpath.CTANegation: of, the one negated.
type notTest struct{ of testCondition }

func (t notTest) is(want bool, names testNames) string { return t.of.is(!want, names) }
func (t notTest) tests() []attributeTest               { return t.of.tests() }
func (notTest) isTestCondition()                       {}

// allTest is the testCondition of an xpath.CTAConjunction: false where one of
// its members is, and true where each is.
type allTest struct{ members []testCondition }

func (t allTest) is(want bool, names testNames) string {
	if want {
		return joinedTests(t.members, want, names, " && ")
	}
	return joinedTests(t.members, want, names, " || ")
}
func (t allTest) tests() []attributeTest { return testsOf(t.members) }
func (allTest) isTestCondition()         {}

// anyTest is the testCondition of an xpath.CTADisjunction: true where one of its
// members is, and false where each is.
type anyTest struct{ members []testCondition }

func (t anyTest) is(want bool, names testNames) string {
	if want {
		return joinedTests(t.members, want, names, " || ")
	}
	return joinedTests(t.members, want, names, " && ")
}
func (t anyTest) tests() []attributeTest { return testsOf(t.members) }
func (anyTest) isTestCondition()         {}

// joinedTests renders each of members' being want, joined by op.
func joinedTests(members []testCondition, want bool, names testNames, op string) string {
	sources := make([]string, len(members))
	for i, m := range members {
		sources[i] = m.is(want, names)
	}
	return "(" + strings.Join(sources, op) + ")"
}

// testsOf returns the attributeTests of each of members, in order.
func testsOf(members []testCondition) []attributeTest {
	var tests []attributeTest
	for _, m := range members {
		tests = append(tests, m.tests()...)
	}
	return tests
}

// nestedVariety is the content of a nestedChild's governing type by its
// {content type}'s {variety} (§3.4.1) and its content particle's term: a
// nestedContent, element-only or mixed of a sequence or an all, a nestedChoice,
// of a choice, a nestedFlattened, of either term where "# Particles" flattens
// it, a nestedEmpty, empty, or a nestedSimple, simple, sealed by
// isNestedVariety, the sealed sum STYLE T2 allows a schema-closed set.
// structName is the Go type the walk emitted for the type, a sealed
// nestedChoice's its interface, attributeUses its attributeSet, and
// attributeWildcard its {attribute wildcard}, nil where it has none, its
// field the last field of structName's struct.
type nestedVariety interface {
	structName() string
	// takers returns whatever takes a child of an element of the type: a
	// nestedContent's particles then its open's child, a nestedChoice's
	// alternatives or a nestedFlattened's branches' children, nil for the
	// other two.
	takers() []contentParticle
	attributeUses() attributeSet
	attributeWildcard() *attributeWildcard
	isNestedVariety()
}

// nestedContent is the content of a nestedChild's governing type, a complex
// type of element-only or mixed content in the shape the package doc's "# The
// Emitter seam" admits for a nested child: mixed, as an elementOnly's, name,
// the Go type the walk emitted for it, content, its content sequence or all
// and how its struct holds it, open, its {open content}, as an elementOnly's,
// nil wherever content has a holder, uses, its attributeSet, and wildcard, its
// {attribute wildcard}, nil where it has none, its field the last of name's
// struct, never of S's. Only nestedVarietyOf constructs one.
type nestedContent struct {
	mixed    bool
	name     string
	content  sequenceContent
	open     *openContent
	uses     attributeSet
	wildcard *attributeWildcard
}

func (c nestedContent) isMixed() bool                         { return c.mixed }
func (c nestedContent) structName() string                    { return c.name }
func (c nestedContent) attributeUses() attributeSet           { return c.uses }
func (c nestedContent) attributeWildcard() *attributeWildcard { return c.wildcard }
func (nestedContent) isNestedVariety()                        {}

// takers returns whatever takes a child of an element of c's type, as
// elementOnly.takers.
func (c nestedContent) takers() []contentParticle {
	return slices.Concat(c.content.particles(), c.open.takers())
}

// holder returns the name of the struct whose fields hold c's particles': S
// where c's content has a holder, and c's own name otherwise.
func (c nestedContent) holder() string {
	if h := c.content.holder(); h != nil {
		return h.name
	}
	return c.name
}

// nestedEmpty is the content of a nestedChild's governing type, a complex
// type of empty content ({variety} empty, §3.4.1) in the shape the package
// doc's "# The Emitter seam" admits for a nested child: name, the Go type the
// walk emitted for it, uses, its attributeSet, and wildcard, its {attribute
// wildcard}, nil where it has none. Only nestedVarietyOf constructs one. It
// holds its uses and wildcard as fields and embeds no emptyContent, whose
// isEntryContent would make it a document element's content.
type nestedEmpty struct {
	name     string
	uses     attributeSet
	wildcard *attributeWildcard
}

func (c nestedEmpty) structName() string                    { return c.name }
func (nestedEmpty) takers() []contentParticle               { return nil }
func (c nestedEmpty) attributeUses() attributeSet           { return c.uses }
func (c nestedEmpty) attributeWildcard() *attributeWildcard { return c.wildcard }
func (nestedEmpty) isNestedVariety()                        {}

// simpleContent is what a simpleContentRoot and a nestedSimple share, the
// content of an element whose governing type is a complex type of simple
// content ({variety} simple, §3.4.1, §3.4.2.2 dcl.ctd.ctsc) in the shape the
// package doc's "# The Emitter seam" admits: value, the valueMapping
// contentMappingOf gives its {simple type definition}, which maps the
// element's character content (cvc-complex-type clause 1.2), and whenEmpty,
// each by the element's declaration; field, the value field, the first of the
// struct the walk emitted for the type, as the walk named it; uses, the type's
// attributeSet; and wildcard, its {attribute wildcard}, nil where it has none.
// It is no entryContent and no nestedVariety, so that neither embedding it is
// the other's. Only simpleContentOf constructs one.
type simpleContent struct {
	value     valueMapping
	whenEmpty string
	field     string
	uses      attributeSet
	wildcard  *attributeWildcard
}

// elementSite returns the elementSite of an element of c's type named name that
// steps reach: of the leaf leafOf gives c's value, c's uses and
// attributeWildcard and no child, its value in the value field.
func (c simpleContent) elementSite(name xsd.QName, steps []nodeStep) elementSite {
	return elementSite{name: name, steps: steps, leaf: leafOf(c.value), value: []nodeStep{fieldStep{field: c.field, shape: goshape.ValueShape}}, uses: c.uses.uses, wildcard: c.wildcard != nil}
}

// store renders, each line led by indent tabs, the statements that set the
// value field of the variable v to what fn, the function mapping c's value,
// maps the variable content to, content holding the element's character
// content, whole, lookup being the bindings in scope at that element: a
// content fn rejects, or one the value's roleTests refuse, returns undecided,
// its ID and IDREF values recorded on the idElement parent names, the element
// holding this one, "" for a document element. An empty content is first c's
// whenEmpty, by whenEmptySource. No white space of content is tested or dropped
// ahead of fn, whose whiteSpace stage is the {simple type definition}'s
// (cvc-simple-type clause 1).
func (c simpleContent) store(fn, lookup, parent, undecided string, indent int) string {
	tabs := strings.Repeat("\t", indent)
	set := fmt.Sprintf("v.%s = s", c.field)
	// valueMapping is a closed sum, so the assertion is STYLE T2's sealed-sum
	// exception.
	if m, isLeaf := c.value.(leafMapping); isLeaf {
		if copied(m.value) {
			set = copySource("v."+c.field, goshape.ValueShape)
		}
	}
	return whenEmptySource(c.whenEmpty, "content", indent) + fmt.Sprintf("%[1]ss, err := %[2]s\n%[1]sif err != nil {\n%[1]s\treturn %[3]s\n%[1]s}\n%[4]s%[1]s%[5]s\n", tabs, c.value.call(fn, "content", lookup), undecided, c.value.roleTests("s", parent, undecided, indent), set)
}

// simpleContentRoot is the content of a document element whose governing type
// is a complex type of simple content. Only fastFunction constructs one, from
// the simpleContent simpleContentOf gives.
type simpleContentRoot struct {
	simpleContent
}

func (simpleContentRoot) isEntryContent() {}

// holders returns n where c has an attributeWildcard, whose field holds
// values of the raw-content struct the walk named for an attribute, and nil
// otherwise.
func (c simpleContentRoot) holders(n string) []string {
	if c.wildcard == nil {
		return nil
	}
	return []string{n}
}

// site answers simpleContent's elementSite of the document element.
func (c simpleContentRoot) site(name xsd.QName) (elementSite, fastdecline.Condition) {
	return c.elementSite(name, nil), 0
}

// reached returns, as DecodeN calls them, the functions of c's uses, as
// usesFunctions lists them, then those of its attributeWildcard's matches, then
// its value's; a simpleContentRoot gets no AppendN.
func (c simpleContentRoot) reached(fastFunc) []function {
	return append(append(usesFunctions(c.uses.uses), c.wildcard.functions()...), c.value.functions()...)
}

// nestedSimple is the content of a nestedChild's governing type, a complex
// type of simple content: name, the Go type the walk emitted for it, and its
// simpleContent. Only nestedChildOf constructs one.
type nestedSimple struct {
	name string
	simpleContent
}

func (c nestedSimple) structName() string                    { return c.name }
func (nestedSimple) takers() []contentParticle               { return nil }
func (c nestedSimple) attributeUses() attributeSet           { return c.uses }
func (c nestedSimple) attributeWildcard() *attributeWildcard { return c.wildcard }
func (nestedSimple) isNestedVariety()                        {}

// takesParent reports whether c's decode function takes the idElement of its
// parent: where its value may be of role xs:ID or xs:IDREF, recorded there, or
// records answers of its uses and attributeWildcard.
func (c nestedSimple) takesParent() bool {
	return c.value.plays(idIdentity) || c.value.plays(idrefIdentity) || records(nil, c.uses.uses, c.wildcard)
}

// nestedChoice is the content of a nestedChild's governing type, a complex type
// of element-only or mixed content whose term is a choice, in the shape the
// package doc's "# The Emitter seam" admits for a nested child: name, the Go
// type the walk emitted for it, the choice's sealed interface where held is nil
// (goshape.ChoiceRoot) and otherwise the struct N holding it; branches, one per
// alternative in {particles} order, never empty, no two particles of which take
// one child at one place; held, how N holds the interface, as a
// choiceContent's; and uses, its attributeSet, held or sealed. Only
// nestedVarietyOf constructs one. It holds its members as fields and embeds no
// choiceContent, whose isEntryContent would make it a document element's
// content.
type nestedChoice struct {
	name     string
	branches []choiceBranch
	held     *heldChoice
	uses     attributeSet
}

func (c nestedChoice) isMixed() bool                         { return c.held.isMixed() }
func (c nestedChoice) structName() string                    { return c.name }
func (c nestedChoice) takers() []contentParticle             { return branchChildren(c.branches) }
func (c nestedChoice) attributeUses() attributeSet           { return c.uses }
func (c nestedChoice) attributeWildcard() *attributeWildcard { return c.held.attributeWildcard() }
func (nestedChoice) isNestedVariety()                        {}

// sealed reports whether the walk emitted c's type as the choice's sealed
// interface itself, its held nil.
func (c nestedChoice) sealed() bool { return c.held == nil }

// nestedFlattened is the content of a nestedChild's governing type, a complex
// type of element-only or mixed content whose content particle "# Particles"
// flattens, in the shape the package doc's "# The Emitter seam" admits for a
// nested child: name, the struct the walk emitted for it; reach, how that
// struct holds its children and matches them; and uses and wildcard, as a
// nestedContent's. Only nestedVarietyOf constructs one. It holds its members
// as fields and embeds no flattenedContent, whose isEntryContent would make
// it a document element's content.
type nestedFlattened struct {
	name     string
	reach    flattenedReach
	uses     attributeSet
	wildcard *attributeWildcard
}

func (c nestedFlattened) isMixed() bool                         { return c.reach.mixed }
func (c nestedFlattened) structName() string                    { return c.name }
func (c nestedFlattened) takers() []contentParticle             { return branchChildren(c.reach.choices()) }
func (c nestedFlattened) attributeUses() attributeSet           { return c.uses }
func (c nestedFlattened) attributeWildcard() *attributeWildcard { return c.wildcard }
func (nestedFlattened) isNestedVariety()                        {}

func (elementOnly) isEntryContent() {}

// holders returns n where c has an attributeWildcard, whose field holds
// values of the raw-content struct the walk named for an attribute, and nil
// otherwise.
func (c elementOnly) holders(n string) []string {
	if c.wildcard == nil {
		return nil
	}
	return []string{n}
}

// childBelow is one child childrenBelow lists: child; holder, the struct whose
// field holds it; and mixed, whether that struct's content is, so that the
// field holds a value of the MixedChild, or AnyChild, its package declares.
type childBelow struct {
	child  elementChild
	holder string
	mixed  bool
}

// childrenBelow returns the elementChild values that children, the particles
// of a struct holder, of mixed content where mixed holds, are and hold at
// every depth, each beside the struct holding it: a sumChild's members and a
// nillableChild's content after it, held by their branch structs and by holder,
// neither in a MixedChild; a tabledChild's child of each type its table selects
// after it, held as tabledValue.holder answers, in no MixedChild either; a
// groupSlot's alternatives' children in its place, held by their branch
// structs; and what a nestedChild's type takes ahead of it, held by that type's
// own structs, at the first nestedChild of the type alone, so that the list
// ends where a type reaches itself.
func childrenBelow(children []contentParticle, holder string, mixed bool) []childBelow {
	w := childWalk{entered: map[*nestedType]bool{}}
	w.children(children, holder, mixed)
	return w.below
}

// contentBelow returns childrenBelow's list for whatever takes a child of c, a
// document element's content of type n: an elementOnly's takers, held by n, or
// by S where its content has a holder, a choiceContent's or a
// flattenedContent's branches' children, held by their branch structs, and a
// tableRoot's child, held by n, none of every other arm. entryContent is a
// closed sum, so the switch is STYLE T2's sealed-sum exception.
func contentBelow(c entryContent, n string) []childBelow {
	w := childWalk{entered: map[*nestedType]bool{}}
	switch c := c.(type) {
	case elementOnly:
		holder := n
		if h := c.content.holder(); h != nil {
			holder = h.name
		}
		w.children(c.takers(), holder, c.mixed)
	case choiceContent:
		w.branches(c.branches, c.held.isMixed())
	case flattenedContent:
		w.branches(c.reach.choices(), c.reach.mixed)
	case tableRoot:
		w.children([]contentParticle{c.child}, n, false)
	}
	return w.below
}

// childWalk is one walk of childrenBelow's: entered, the types whose content
// it has listed, a lookup index only and never iterated (STYLE D2);
// unselected, whether it lists a tabledChild's child of a governing type its
// table does not select too, as nestedTable.without alone asks; and below, what
// it has listed.
type childWalk struct {
	entered    map[*nestedType]bool
	unselected bool
	below      []childBelow
}

// children lists children, held by holder, as childrenBelow states it, and
// what w's unselected adds. contentParticle and nestedVariety are closed sums,
// so the switches are STYLE T2's sealed-sum exception.
func (w *childWalk) children(children []contentParticle, holder string, mixed bool) {
	for _, p := range children {
		switch p := p.(type) {
		case groupSlot:
			w.branches(p.alternatives(), mixed)
		case nestedChild:
			if !w.entered[p.typ] {
				w.entered[p.typ] = true
				w.content(p.typ.content)
			}
			w.below = append(w.below, childBelow{child: p, holder: holder, mixed: mixed})
		case nillableChild:
			w.below = append(w.below, childBelow{child: p, holder: holder, mixed: mixed})
			w.children([]contentParticle{p.content}, holder, false)
		case tabledChild:
			w.below = append(w.below, childBelow{child: p, holder: holder, mixed: mixed})
			for i, child := range p.value.children() {
				if w.unselected || p.selects(i) {
					w.children([]contentParticle{child}, p.value.holder(i, holder), false)
				}
			}
		case sumChild:
			w.below = append(w.below, childBelow{child: p, holder: holder, mixed: mixed})
			for _, b := range p.branches {
				w.children([]contentParticle{b.child}, b.name, false)
			}
		case elementChild:
			w.below = append(w.below, childBelow{child: p, holder: holder, mixed: mixed})
		}
	}
}

// branches lists the children of each of branches, held by its branch struct.
func (w *childWalk) branches(branches []choiceBranch, mixed bool) {
	for _, b := range branches {
		w.children(b.children, b.name, mixed)
	}
}

// content lists what c takes; a nestedEmpty and a nestedSimple take no child.
func (w *childWalk) content(c nestedVariety) {
	switch c := c.(type) {
	case nestedContent:
		w.children(c.takers(), c.holder(), c.mixed)
	case nestedChoice:
		w.branches(c.branches, c.isMixed())
	case nestedFlattened:
		w.branches(c.reach.choices(), c.reach.mixed)
	}
}

// holdsTable reports whether one of below is a tabledChild, whose {test}s read
// the [inherited attributes] handed down to it.
func holdsTable(below []childBelow) bool {
	return slices.ContainsFunc(below, func(h childBelow) bool {
		_, isTabled := h.child.(tabledChild)
		return isTabled
	})
}

// holdsMatch reports whether one of below is a wildcardChild that has the
// declaration at one of positions as a complexMatch.
func holdsMatch(below []childBelow, positions []int) bool {
	return slices.ContainsFunc(childMatches(below), func(s matchSet) bool {
		return slices.ContainsFunc(positions, s.hasComplex)
	})
}

// childHolders returns, for each of below, in order: its holder where its
// mixed holds, whose field holds a value of the MixedChild, or AnyChild, its
// package declares; its holder and its goType for an anyTypeChild, whose
// field holds values of the raw-content struct AnyType, converted to goType;
// its holder for a wildcardChild, whose field holds values of the raw-content
// struct AnyElement; for a nestedChild, its type's structName where that
// type has an attributeWildcard, whose field holds values of the raw-content
// struct the walk named for an attribute; and its holder for a nillableChild,
// whose field holds values of the Nillable its package declares. elementChild
// is a closed sum, so the switch is STYLE T2's sealed-sum exception.
func childHolders(below []childBelow) []string {
	var holders []string
	for _, h := range below {
		if h.mixed {
			holders = append(holders, h.holder)
		}
		switch c := h.child.(type) {
		case anyTypeChild:
			holders = append(holders, h.holder, c.goType)
		case wildcardChild, nillableChild:
			holders = append(holders, h.holder)
		case nestedChild:
			if c.typ.content.attributeWildcard() != nil {
				holders = append(holders, c.typ.content.structName())
			}
		}
	}
	return holders
}

// site answers a complex document element of c's uses and attributeWildcard,
// its children the sites childSites gives c's takers, or the first Condition it
// declines one on.
func (c elementOnly) site(name xsd.QName) (elementSite, fastdecline.Condition) {
	children, declined := childSites(c.takers(), holderSteps(c.content), c.mixed, siteLevels)
	return elementSite{name: name, complex: true, uses: c.uses.uses, wildcard: c.wildcard != nil, children: children}, declined
}

// holderSteps returns the path from the struct of a type of content c to the
// struct holding the fields of c's particles: the step to each occurrence of c
// where c has a holder, and none where the type's struct holds them itself.
func holderSteps(c sequenceContent) []nodeStep {
	h := c.holder()
	if h == nil {
		return nil
	}
	return []nodeStep{h.slot.step()}
}

// reached returns, as DecodeN calls them, the functions of c's uses, as
// usesFunctions lists them, then those of its attributeWildcard's matches,
// then of each of f's below, as childFunctions lists them, and
// then, where appends gives f an AppendN, the EmitAppend function of its
// attribute use's leaf and then of its particle's, each where it carries one:
// a leaf of target string carries none, and AppendN calls its Emit function,
// reached already.
func (c elementOnly) reached(f fastFunc) []function {
	fns := childFunctions(append(usesFunctions(c.uses.uses), c.wildcard.functions()...), f.below)
	child, attr, ok := f.appends(c)
	if !ok {
		return fns
	}
	for _, m := range []member{attr, child} {
		if m.leaf.appends != nil {
			fns = append(fns, *m.leaf.appends)
		}
	}
	return fns
}

// childFunctions returns fns followed by the functions of each of below, as
// a decode function calls them: a leafChild's value's, a unionChild's
// variants' in basic-member order, a wildcardChild's matches', as
// matchFunctions lists them, a nestedChild's nestedSimple's value's, its
// type's uses' and then its attributeWildcard's matches', a nillableChild's
// xsiNil's, and a tabledChild's selection's attributeTests' leaves'; an
// anyTypeChild and a sumChild call none of their own. elementChild and
// nestedVariety are closed sums, so the switch and the assertion are STYLE
// T2's sealed-sum exception.
func childFunctions(fns []function, below []childBelow) []function {
	for _, h := range below {
		switch c := h.child.(type) {
		case leafChild:
			fns = append(fns, c.value.functions()...)
		case unionChild:
			fns = append(fns, c.functions()...)
		case nestedChild:
			if n, isSimple := c.typ.content.(nestedSimple); isSimple {
				fns = append(fns, n.value.functions()...)
			}
			fns = append(fns, usesFunctions(c.typ.content.attributeUses().uses)...)
			fns = append(fns, c.typ.content.attributeWildcard().functions()...)
		case nillableChild:
			fns = append(fns, c.wrap.xsiNil.leaf.function)
		case wildcardChild:
			fns = append(fns, matchFunctions(c.decision)...)
		case tabledChild:
			for _, t := range c.tests() {
				if ls := t.parse(); ls != nil {
					fns = append(fns, ls.leaf.function)
				}
			}
		}
	}
	return fns
}

// choiceContent is the content of a document element whose governing type is a
// complex type of element-only or mixed content whose term is a choice, in the
// shape the package doc's "# The Emitter seam" admits: branches, one per
// alternative in {particles} order; held, how N holds the choice's sealed
// interface, nil where the walk emitted N as that interface itself
// (goshape.ChoiceRoot), so that a bare N has no use goshape.FieldAttributeUses
// gives and no {attribute wildcard} and is never emptiable, repeated or mixed;
// and uses, the type's attributeSet, held or sealed. Only fastFunction
// constructs one, from what choiceContentOf gives, so branches is never empty
// and no two particles of its take one child at one place.
type choiceContent struct {
	branches []choiceBranch
	held     *heldChoice
	uses     attributeSet
}

// choiceBranch is one alternative of a choiceContent, a groupSlot or a
// nestedChoice, or one of a flattenedReach's choices, a sequenceSlot's one
// alternative the sequence itself: name, the branch struct, or the
// sequenceSlot's S, the walk claimed for it, and children, never empty, the
// particles that struct holds at goshape.BranchOccurs' occurrence of the
// alternative, one per field, in order: an element or a wildcard alternative
// itself, never optional; the particles of a sequence "# Particles" splices,
// each an elementChild at its own occurrence or a groupSlot; or one choiceSlot
// of a choice occurring exactly once.
type choiceBranch struct {
	name     string
	children []contentParticle
}

// heldChoice is how the struct N holds a choiceContent's or a nestedChoice's
// sealed interface: mixed, whether N's content is; slot, a particle of no
// expanded name, N's first field but Text, which holds the interface, or a
// slice of it where slot is repeated, and the content particle's occurrence,
// as emptiableOccurs lowers it where that particle is emptiable (§3.8.6.6
// cos-choice-range, §3.9.6.3 cos-group-emptiable), so that slot is optional
// exactly where it is, the nil interface or nil slice then the empty match's
// value; and wildcard, N's {attribute wildcard}, nil where it has none. Where
// slot is repeated, each occurrence is the children of one alternative, whose
// branch value the field appends in document order ("# Particles").
type heldChoice struct {
	mixed    bool
	slot     particle
	wildcard *attributeWildcard
}

// attributeWildcard returns the {attribute wildcard} of the type whose choice
// h holds, nil where it has none and where h is nil, the type a sealed N.
func (h *heldChoice) attributeWildcard() *attributeWildcard {
	if h == nil {
		return nil
	}
	return h.wildcard
}

// isMixed reports whether the type whose choice h holds is of mixed content,
// false where h is nil: goshape.ChoiceRoot gives a mixed type a struct.
func (h *heldChoice) isMixed() bool { return h != nil && h.mixed }

// steps returns the path from the value of the type whose choice h holds to
// each value of the choice's sealed interface: h's slot's, and none where h is
// nil, that interface being the type itself.
func (h *heldChoice) steps() []nodeStep {
	if h == nil {
		return nil
	}
	return []nodeStep{h.slot.sealedStep()}
}

func (choiceContent) isEntryContent() {}

// holders returns n where c's type has an attributeWildcard, whose field
// holds values of the raw-content struct the walk named for an attribute,
// and nil otherwise.
func (c choiceContent) holders(n string) []string {
	if c.held.attributeWildcard() == nil {
		return nil
	}
	return []string{n}
}

// site answers a complex document element of c's uses and its type's {attribute
// wildcard}, its children the sites branchSites gives c's branches, or the first
// Condition it declines one on.
func (c choiceContent) site(name xsd.QName) (elementSite, fastdecline.Condition) {
	children, declined := branchSites(c.branches, c.held.steps(), c.held.isMixed(), siteLevels)
	return elementSite{name: name, complex: true, uses: c.uses.uses, wildcard: c.held.attributeWildcard() != nil, children: children}, declined
}

// reached returns, as DecodeN calls them, the functions of c's uses, as
// usesFunctions lists them, then the function of each of its
// attributeWildcard's matches' leaves, then of each of f's below, as
// childFunctions lists them; a choiceContent gets no AppendN.
func (c choiceContent) reached(f fastFunc) []function {
	return childFunctions(append(usesFunctions(c.uses.uses), c.held.attributeWildcard().functions()...), f.below)
}

// flattenedContent is the content of a document element whose governing type
// is a complex type of element-only or mixed content whose content particle
// "# Particles" flattens, in the shape the package doc's "# The Emitter
// seam" admits: reach, how N holds its children and matches them; uses, its
// attributeSet; and wildcard, its {attribute wildcard}, nil where it has
// none. Only elementOnlyOf and fastFunction construct one, from what
// flattenedReachOf gives.
type flattenedContent struct {
	reach    flattenedReach
	uses     attributeSet
	wildcard *attributeWildcard
}

func (flattenedContent) isEntryContent() {}

// holders returns n where c has an attributeWildcard, whose field holds
// values of the raw-content struct the walk named for an attribute, and nil
// otherwise.
func (c flattenedContent) holders(n string) []string {
	if c.wildcard == nil {
		return nil
	}
	return []string{n}
}

// site answers a complex document element of c's uses and attributeWildcard,
// its children c's reach's sites, or the Condition those are declined on.
func (c flattenedContent) site(name xsd.QName) (elementSite, fastdecline.Condition) {
	children, declined := c.reach.sites(siteLevels)
	return elementSite{name: name, complex: true, uses: c.uses.uses, wildcard: c.wildcard != nil, children: children}, declined
}

// reached returns, as DecodeN calls them, the functions of c's uses, as
// usesFunctions lists them, then the function of each of its
// attributeWildcard's matches' leaves, then of each of f's below, as
// childFunctions lists them; a flattenedContent gets no AppendN.
func (c flattenedContent) reached(f fastFunc) []function {
	return childFunctions(append(usesFunctions(c.uses.uses), c.wildcard.functions()...), f.below)
}

// flattenedReach is how the struct N of a flattenedContent or a
// nestedFlattened holds the children of its content particle, a sequence or a
// choice "# Particles" flattens whose {particles} are its whole reach, each a
// basic particle: mixed, whether N's content is; field, N's first field but
// Text, a slice of the sealed interface, one branch value per child in
// document order; occurs, the content particle's occurrence; sequence, whether
// its term is a sequence and not a choice; and branches, one per particle in
// {particles} order, no two of whose start cases admit one expanded name, since
// two particles of one name in a group "# Particles" flattens would compete
// (cos-nonambig §3.8.6.4). Only flattenedReachOf constructs one.
type flattenedReach struct {
	mixed    bool
	field    string
	occurs   xsd.Occurs
	sequence bool
	branches []flattenedBranch
}

// flattenedBranch is one basic particle of a flattenedReach: name, the branch
// struct the walk claimed for it; child, which that struct's one field holds,
// occurring exactly once, a branch value holding one child; and occurs, the
// particle's own {min occurs} and {max occurs}, which count its children in
// one occurrence of the reach's group.
type flattenedBranch struct {
	name   string
	child  elementChild
	occurs xsd.Occurs
}

// choices returns the choiceBranch of each of r's branches, in order, which
// holds its one child.
func (r flattenedReach) choices() []choiceBranch {
	choices := make([]choiceBranch, len(r.branches))
	for k, b := range r.branches {
		choices[k] = choiceBranch{name: b.name, children: []contentParticle{b.child}}
	}
	return choices
}

// sites returns what branchSites gives r's choices, each held as a branch value
// of the slice r's field is, though N holds one per child whichever particle
// takes it, levels as childSites takes it.
func (r flattenedReach) sites(levels int) ([]elementSite, fastdecline.Condition) {
	return branchSites(r.choices(), []nodeStep{fieldStep{field: r.field, shape: goshape.Slice}}, r.mixed, levels)
}

// emptiable reports whether the empty sequence is valid against r's group, so
// that an occurrence may hold no child (cvc-accept clause 3.3, Structures
// §3.8.4.1.1, §3.8.4.1.2): a sequence's where every particle's {min occurs} is
// 0, and a choice's where some particle's is.
func (r flattenedReach) emptiable() bool {
	optional := func(b flattenedBranch) bool { return b.occurs.Min() == 0 }
	if !r.sequence {
		return slices.ContainsFunc(r.branches, optional)
	}
	return !slices.ContainsFunc(r.branches, func(b flattenedBranch) bool { return !optional(b) })
}

// emptyContent is the content of a document element whose governing type is a
// complex type of empty content ({variety} empty, §3.4.1) in the shape the
// package doc's "# The Emitter seam" admits: uses, its attributeSet; and
// wildcard, its {attribute wildcard}, nil where it has none. Only
// emptyContentOf constructs one.
type emptyContent struct {
	uses     attributeSet
	wildcard *attributeWildcard
}

func (emptyContent) isEntryContent() {}

// holders returns n where c has an attributeWildcard, whose field holds
// values of the raw-content struct the walk named for an attribute, and nil
// otherwise.
func (c emptyContent) holders(n string) []string {
	if c.wildcard == nil {
		return nil
	}
	return []string{n}
}

// site answers a complex document element of c's uses and attributeWildcard.
func (c emptyContent) site(name xsd.QName) (elementSite, fastdecline.Condition) {
	return elementSite{name: name, complex: true, uses: c.uses.uses, wildcard: c.wildcard != nil}, 0
}

// reached returns the functions of c's uses, as usesFunctions lists them, then
// that of each of its attributeWildcard's matches' leaves.
func (c emptyContent) reached(fastFunc) []function {
	return append(usesFunctions(c.uses.uses), c.wildcard.functions()...)
}

// attributeWildcard is an emptyContent's, a simpleContent's, an
// elementOnly's, a choiceContent's, a flattenedContent's or a
// nestedVariety's {attribute wildcard} (§3.4.1) as its decode function
// decides an attribute no attribute use claims: field, the last field of the
// struct the walk emitted for the type, a slice of the raw-content struct
// the walk named for an attribute; its declaredAttributes; and namespaces, the
// test of every name they do not list. Only attributeWildcardOf constructs one.
type attributeWildcard struct {
	field string
	declaredAttributes
	namespaces namespaceTest
}

// declaredAttributes are the expanded names an {attribute wildcard} decides by
// more than their namespace: refused, those left undecided, and matches, those
// whose value is checked before it is held, each in the order
// declaredAttributesOf lists them, so no name is in both. Only
// declaredAttributesOf constructs one.
type declaredAttributes struct {
	refused []xsd.QName
	matches []attributeMatch
}

// functions returns the Emit functions of each of a's matches' values, in
// order.
func (a declaredAttributes) functions() []function {
	var fns []function
	for _, m := range a.matches {
		fns = append(fns, m.value.functions()...)
	}
	return fns
}

// attributeMatch is one of declaredAttributes' matches: name, the expanded
// name of the top-level attribute declaration that governs an attribute of
// that name (key-governing-ad clause 3); and value, the leafValue of that
// declaration's {type definition}, which checks the attribute's value
// (cvc-attribute clause 3), its last stage a fixedValue's or a fixedLiteral's
// where that declaration's {value constraint} is fixed (clause 4), the decode
// function holding the value raw in the wildcard's field and never what they
// map it to; and inheritable, that declaration's {inheritable}, whether such an
// attribute is handed down (key-p-inherited clause 3.2).
type attributeMatch struct {
	name        xsd.QName
	value       leafValue
	inheritable bool
}

// functions returns those of w's declaredAttributes, none where w is nil.
func (w *attributeWildcard) functions() []function {
	if w == nil {
		return nil
	}
	return w.declaredAttributes.functions()
}

// hasRole reports whether a match of w plays identity role role, false where w
// is nil.
func (w *attributeWildcard) hasRole(role identity) bool {
	return w != nil && slices.ContainsFunc(w.matches, func(m attributeMatch) bool { return m.value.plays(role) })
}

// namespaceTest is the test a DecodeN makes, at generation time's answer, of
// the namespace name of a name a wildcard's {namespace constraint} decides by
// AllowsNamespace alone: it admits a namespace name, "" for an unqualified
// name, that is in except where others is false and not in except where
// others is true. Only namespaceTestOf constructs one.
type namespaceTest struct {
	others bool
	except []string
}

// wildcardContent is the content of a document element whose governing type
// is a complex type of element-only content in the shape the package doc's "#
// The Emitter seam" admits for a wildcard wrapper: field, the one field of the
// struct the walk emitted for the type, which holds the wrapper's one child
// raw as a value of the raw-content struct the walk named for an element;
// decision, how its DecodeN decides that child; attributes, the name of each
// top-level attribute declaration (topAttributeNames), which laxAttributeTest
// refuses on that child where no match takes it, whether or not rawContent
// checks one's value, and which no test reads of a skipWildcard; and uses, the
// type's attributeSet, its uses none. Only wildcardContentOf constructs one.
type wildcardContent struct {
	field      string
	decision   wildcardDecision
	attributes []xsd.QName
	uses       attributeSet
}

func (wildcardContent) isEntryContent() {}

// match returns the wildcardChild by whose decode function c's DecodeN decides a
// child naming one of the matches of c's decision, that of any wildcard of the
// same matches holding no name raw: such a function answers false for every
// other name, and c's DecodeN holds a raw child by a case of its own.
func (c wildcardContent) match() wildcardChild {
	return wildcardChild{particle: particle{field: c.field, occurs: goshape.ExactlyOnce()}, decision: namedWildcard{matches: c.decision.matchList(), namespaces: c.decision.namespaceNames()}}
}

// holders returns n, whose field holds the child raw.
func (wildcardContent) holders(n string) []string { return []string{n} }

// site answers a complex document element whose attributeSet holds no use and
// which has no attributeWildcard, wildcardContentOf admitting neither, and no
// child element, and what wildcardSite answers of c's decision.
func (c wildcardContent) site(name xsd.QName) (elementSite, fastdecline.Condition) {
	return elementSite{name: name, complex: true}, wildcardSite(c.decision)
}

// reached returns matchFunctions' functions of c's decision.
func (c wildcardContent) reached(fastFunc) []function { return matchFunctions(c.decision) }

// anyTypeRoot is the content of a document element whose governing type is
// xs:anyType itself (§3.4.7 any-type-itself), which its DecodeN holds raw by
// rawContent as an anyTypeChild's decode function holds that child. It has no
// field: the type N the walk emits for the declaration is always over the
// raw-content struct AnyType, which rawContent's value converts to. Only
// fastFunction constructs one.
type anyTypeRoot struct{}

func (anyTypeRoot) isEntryContent() {}

// holders returns n, over the raw-content struct AnyType.
func (anyTypeRoot) holders(n string) []string { return []string{n} }

// site answers anyTypeSite's site of a document element.
func (anyTypeRoot) site(name xsd.QName) (elementSite, fastdecline.Condition) {
	return anyTypeSite(name, nil)
}

// reached returns nil: an anyTypeRoot's DecodeN calls no Emitter's function but
// those of its fastFunc's hold and matched.
func (anyTypeRoot) reached(fastFunc) []function { return nil }

// tableRoot is the content of a document element whose declaration has a {type
// table}: child, which decodes it as a particle's element of that declaration
// is, a type's own content read as a nested type's. Only tableFunction
// constructs one.
type tableRoot struct{ child tabledChild }

func (tableRoot) isEntryContent() {}

// holders returns nil: childHolders answers for c's child.
func (tableRoot) holders(string) []string { return nil }

// site answers c's child's.
func (c tableRoot) site(xsd.QName) (elementSite, fastdecline.Condition) {
	return c.child.site(nil, siteLevels)
}

// reached returns childFunctions' of f's below, c's child's; a tableRoot gets
// no AppendN.
func (tableRoot) reached(f fastFunc) []function { return childFunctions(nil, f.below) }

// wildcardDecision is how a decode function decides a child a wildcard
// admits: a namedWildcard, a laxWildcard or a skipWildcard, sealed by
// isWildcardDecision, the sealed sum STYLE T2 allows a schema-closed set.
// matchList is the top-level element declarations whose child it decides by
// their decodeN or, of a complexMatch, by its matchN, empty for a skipWildcard;
// and namespaceNames the test of the namespace names its wildcard's {namespace
// constraint} allows. Only wildcardDecisionOf constructs one, but for
// wildcardContent.match's.
type wildcardDecision interface {
	matchList() matchSet
	namespaceNames() namespaceTest
	isWildcardDecision()
}

// namedWildcard is the wildcardDecision by the names of top-level element
// declarations alone, as the package doc's "# The Emitter seam" states of a
// strict wildcard and of a lax one, a particle's {term}, on a type
// anyTypeBased does not report: matches; held, the expanded names of the
// declarations whose child it holds raw, tested by laxAttributeTest as a
// laxWildcard's is, in the schema's declaration order; and namespaces,
// namespaceNames' test, which decides no child. The first two share no name
// and are not both empty, and a child of any other name is undecided.
type namedWildcard struct {
	matches    matchSet
	held       []xsd.QName
	namespaces namespaceTest
}

func (c namedWildcard) matchList() matchSet           { return c.matches }
func (c namedWildcard) namespaceNames() namespaceTest { return c.namespaces }
func (namedWildcard) isWildcardDecision()             {}

// laxWildcard is the wildcardDecision of a lax wildcard on a type anyTypeBased
// reports, and of an {open content}'s on any type, which holds a child no
// match takes raw as the package doc's "# The Emitter seam" states: matches,
// empty or not; and raw, that child's name test.
type laxWildcard struct {
	matches matchSet
	raw     rawChild
}

func (c laxWildcard) matchList() matchSet           { return c.matches }
func (c laxWildcard) namespaceNames() namespaceTest { return c.raw.namespaces }
func (laxWildcard) isWildcardDecision()             {}

// rawHold is how rawContent decides, one value per admission, since the fast
// file holds rawContent once: decision, how it decides a child of an element of
// xs:anyType, that of the lax wildcard that is xs:anyType's own content
// (§3.4.7 any-type-itself); and attributes, how it decides such an element's
// attributes, those of xs:anyType's {attribute wildcard}, lax too. Only
// rawHoldOf constructs one, and without another of it.
type rawHold struct {
	decision   laxWildcard
	attributes declaredAttributes
}

// child returns the wildcardChild by whose decode function rawContent decides
// and holds a child, its particle's field naming that function alone, since
// rawContent holds the child in no struct xsd_gen.go declares for a type.
func (h *rawHold) child() wildcardChild {
	return wildcardChild{particle: particle{field: "RawChild"}, decision: h.decision}
}

// functions returns the functions of h's leafMatches, as matchFunctions lists
// them, and then those of its attributes, none where h is nil.
func (h *rawHold) functions() []function {
	if h == nil {
		return nil
	}
	return append(matchFunctions(h.decision), h.attributes.functions()...)
}

// without returns h with none of the leafMatches drops reports a match. The
// child of one is then refused by name, as rawChild.behind states.
func (h rawHold) without(drops func(wildcardMatch) bool) *rawHold {
	h.decision.matches.leaves = slices.DeleteFunc(slices.Clone(h.decision.matches.leaves), drops)
	return &h
}

// callsRawContent reports whether a DecodeN of content c calls rawContent,
// itself or through another decode function: c is an anyTypeRoot, or below, what
// c holds, or the content of one of matched, the complexMatches c reaches, but a
// withheld one, holds a child holdsRaw answers for. entryContent is a closed
// sum, so the assertion is STYLE T2's sealed-sum exception.
func callsRawContent(c entryContent, below []childBelow, matched []matchedDecl) bool {
	calls := func(below []childBelow) bool {
		return slices.ContainsFunc(below, func(h childBelow) bool { return holdsRaw(h.child) })
	}
	_, isRoot := c.(anyTypeRoot)
	return isRoot || calls(below) || slices.ContainsFunc(matched, func(d matchedDecl) bool { return !d.withheld && calls(d.below) })
}

// holdsRaw reports whether the decode function of p calls rawContent of
// itself: an anyTypeChild's, which is rawContent, and that of a wildcardChild
// of a laxWildcard or of a namedWildcard that holds a name raw. contentParticle
// and wildcardDecision are closed sums, so the switches are STYLE T2's
// sealed-sum exception.
func holdsRaw(p contentParticle) bool {
	switch p := p.(type) {
	case anyTypeChild:
		return true
	case wildcardChild:
		switch d := p.decision.(type) {
		case laxWildcard:
			return true
		case namedWildcard:
			return len(d.held) > 0
		}
	}
	return false
}

// closeMatches returns the complexMatches of all whose function a DecodeN of
// content c calls, below what c holds, and whether it calls rawContent
// (callsRawContent), whose hold's complexMatches are then among them: hold is
// nil of a caller that does not know it yet, which asks again with it where raw
// is true. No third ask adds to either answer, since every caller of rawContent
// calls the one function.
func closeMatches(c entryContent, below []childBelow, all []matchedDecl, hold *rawHold) (matched []matchedDecl, raw bool) {
	called := calledMatches(c, below)
	matched = reachedMatches(called, all)
	raw = callsRawContent(c, below, matched)
	if !raw || hold == nil {
		return matched, raw
	}
	return reachedMatches(append(called, hold.decision.matches), all), true
}

// skipWildcard is the wildcardDecision of a skip wildcard, which holds each
// child raw as the package doc's "# The Emitter seam" states: raw, the child's
// name test.
type skipWildcard struct {
	raw rawChild
}

func (skipWildcard) matchList() matchSet             { return matchSet{} }
func (c skipWildcard) namespaceNames() namespaceTest { return c.raw.namespaces }
func (skipWildcard) isWildcardDecision()             {}

// wildcardSite returns the zero Condition of a skipWildcard, whose child gives
// a unique, a key or a keyref no elementSite, as the package doc's "# The
// Emitter seam" states, and UniqueWildcard of any other wildcardDecision, a
// closed sum, so that the assertion is STYLE T2's sealed-sum exception.
func wildcardSite(d wildcardDecision) fastdecline.Condition {
	if _, isSkip := d.(skipWildcard); isSkip {
		return 0
	}
	return fastdecline.UniqueWildcard
}

// rawChild is the name test a laxWildcard or a skipWildcard makes of a child it
// holds raw: refused, the expanded names it leaves undecided whatever their
// namespace, in the order wildcardDecisionOf lists them; and namespaces, the
// test of every other name.
type rawChild struct {
	refused    []xsd.QName
	namespaces namespaceTest
}

// refuses renders the Go boolean expression true of a start tag n whose
// expanded name r does not admit, "" where r admits every one.
func (r rawChild) refuses() string {
	named, unnamed := namedIn(r.refused, "n"), r.namespaces.refuses("n.Name().Space()")
	if named != "" && unnamed != "" {
		return named + " || " + unnamed
	}
	return named + unnamed
}

// behind returns r of a child whose expanded name is none of matches, the names
// of the matches of r's wildcard, one of which another test takes ahead of r's.
// The wildcard admits each of them, so r refuses one by refused alone, which
// lists, of a lax wildcard, every one.
func (r rawChild) behind(matches []xsd.QName) rawChild {
	r.refused = slices.DeleteFunc(slices.Clone(r.refused), func(n xsd.QName) bool { return slices.Contains(matches, n) })
	return r
}

// matchFunctions returns the Emit function of each leafMatch of c's matchList,
// a list's item's, in match order: the matches renderFast renders a decodeN
// for, none for a skipWildcard. fastFunc.reached adds the functions of a
// complexMatch's content.
func matchFunctions(c wildcardDecision) []function {
	var fns []function
	for _, m := range c.matchList().leaves {
		if mc, isLeaf := m.content.(leafMatch); isLeaf {
			fns = append(fns, mc.mapped().functions()...)
		}
	}
	return fns
}

// calledMatches returns the sets of the matches whose decodeN or matchN a
// DecodeN of content c calls, itself or through a decode function but
// another match's: a wildcardContent's own, or childMatches' of below, what c
// holds (contentBelow). entryContent is a closed sum, so the assertion is STYLE
// T2's sealed-sum exception; no other arm holds a child a match decides.
func calledMatches(c entryContent, below []childBelow) []matchSet {
	if w, isWildcard := c.(wildcardContent); isWildcard {
		return []matchSet{w.decision.matchList()}
	}
	return childMatches(below)
}

// childMatches returns the matchSet of each wildcardChild among below, in
// order. elementChild is a closed sum, so the assertion is STYLE T2's
// sealed-sum exception.
func childMatches(below []childBelow) []matchSet {
	var sets []matchSet
	for _, h := range below {
		if w, isWildcard := h.child.(wildcardChild); isWildcard {
			sets = append(sets, w.decision.matchList())
		}
	}
	return sets
}

// matchSet is the matches of a wildcardDecision, apart by what the walks over a
// schema's matches read of them: leaves, each leafMatch, and complex, each
// complexMatch, both in the schema's declaration order. complex is
// emitter.shared's, so that two sets of the same complexMatches hold one slice.
type matchSet struct {
	leaves, complex []wildcardMatch
}

// empty reports whether s holds no match.
func (s matchSet) empty() bool { return len(s.leaves) == 0 && len(s.complex) == 0 }

// ordered returns s's matches, leaves and complex together, in the schema's
// declaration order.
func (s matchSet) ordered() []wildcardMatch {
	matches := slices.Concat(s.leaves, s.complex)
	slices.SortFunc(matches, func(a, b wildcardMatch) int { return cmp.Compare(a.position, b.position) })
	return matches
}

// hasComplex reports whether the declaration at position is a complexMatch of s.
func (s matchSet) hasComplex(position int) bool {
	_, found := slices.BinarySearchFunc(s.complex, position, func(m wildcardMatch, position int) int { return cmp.Compare(m.position, position) })
	return found
}

// names returns the expanded names of s's matches, as ordered lists them.
func (s matchSet) names() []xsd.QName {
	matches := s.ordered()
	names := make([]xsd.QName, len(matches))
	for i, m := range matches {
		names[i] = m.name
	}
	return names
}

// wildcardMatch is one of a wildcardDecision's matches: position, the top-level
// element declaration's index among xsd.Schema.Elements'; name, its
// expanded name, which the child must have; typ, the type the walk named for
// that declaration, which names the decodeN its content's function is, or the
// matchN of a complexMatch; and content, that declaration's governing type's
// content.
type wildcardMatch struct {
	position int
	name     xsd.QName
	typ      string
	content  matchContent
}

// function returns the name of the function deciding a child naming m, a
// complexMatch. It is made of m's typ and never of the function's source, which
// may call itself through a wildcard, and no function renderFast's allocator
// names begins so.
func (m wildcardMatch) function() string { return "match" + m.typ }

// matchContent is the content of a wildcardMatch by its governing type: a
// leafMatch or a complexMatch, sealed by isMatchContent, the sealed sum STYLE T2
// allows a schema-closed set.
type matchContent interface {
	isMatchContent()
}

// leafMatch is the matchContent of a simple type by its {variety} (Datatypes
// §2.4.1), whose decodeN maps the child's character content: an atomicMatch or
// a listMatch.
type leafMatch interface {
	matchContent
	// mapped returns the leafValue mapping the content's value.
	mapped() leafValue
}

// complexMatch is the content of a wildcardMatch whose governing type is a
// complex type. It holds no content: the declaration may be reached from its own
// content, through the wildcard of that or of another's, so the matchedDecl of
// the match's name holds that.
type complexMatch struct{}

func (complexMatch) isMatchContent() {}

// matchedDecl is a top-level element declaration that is a complexMatch of a
// wildcard: position, its index among xsd.Schema.Elements'; decl; t, its
// governing type; typ, the type the walk named for it; loc, its Loc, rendered
// against the target's directory; nested, t as a nested type, whose content
// decides a child naming it as a nested child of a document element is decided;
// below, the nestedChild of that type and what it holds, as childrenBelow lists
// them; and withheld, whether the package cannot fill that content's types
// (unit.unwithheld), its function then deciding no child. Only admissionOf
// constructs one.
type matchedDecl struct {
	position int
	decl     xsd.ElementDeclaration
	t        xsd.ComplexType
	typ, loc string
	nested   *nestedType
	below    []childBelow
	withheld bool
}

// source renders the parameters, results and body of d's function, whose
// element's content nested, the name of the decode function of d's content,
// decodes, "" of a withheld d: it reports, reading the reader r from the
// start tag n it has just read through n's end tag, whether nested decides n's
// element, parent the element that holds it, whose start tag startAdmits admits
// for no nillable declaration, so one carrying xsi:nil is undecided, or, of a
// type with an attributeWildcard, nested tests itself.
func (d matchedDecl) source(nested string) string {
	const parameters = "(r nodeReader, n *xmltree.StartElement, parent idElement) bool {\n"
	if d.withheld {
		return parameters + "\treturn false\n}\n"
	}
	admits := ""
	if d.nested.content.attributeWildcard() == nil {
		admits = fmt.Sprintf("\tif !%s {\n\t\treturn false\n\t}\n", startAdmits(d.decl.Name(), d.nested.content.attributeUses().uses, false, false))
	}
	return fmt.Sprintf("%s%s\t_, ok := %s(%s)\n\treturn ok\n}\n", parameters, admits, nested, childArguments(nestedChild{typ: d.nested}, sameElement))
}

// header renders the doc comment of name, d's function, which source renders.
func (d matchedDecl) header(name string) string {
	decides := "reports whether it decides, from the start tag n the reader r has just read through its end tag, a wildcard's child naming element " + d.decl.Name().String() + " declared at " + d.loc + ", parent the element holding it, as package github.com/kud360/goxsd8/codegen's doc states under \"The Emitter seam\", its caller reading r no further where it does not"
	if d.withheld {
		decides = "decides no child naming element " + d.decl.Name().String() + " declared at " + d.loc + ", whose content fills a type another package declares, as package github.com/kud360/goxsd8/codegen's doc states under \"The Emitter seam\""
	}
	return commentLines(name + " " + decides + ".")
}

// matchedAt returns the index in all, in position order, of the matchedDecl at
// position, found false where all holds none.
func matchedAt(all []matchedDecl, position int) (i int, found bool) {
	return slices.BinarySearchFunc(all, position, func(d matchedDecl, position int) int { return cmp.Compare(d.position, position) })
}

// reachedMatches returns those of all, every complexMatch of a schema, whose
// function a DecodeN calls, itself or through another's, in all's order, which
// is that of their positions, called its content's calledMatches: that of each
// complexMatch among called, and among childMatches' of what one so reached,
// but a withheld one, holds. all holds each complexMatch called and all's own
// contents name. Each of n wildcards may match each of n declarations, for each
// of n DecodeNs, so no set is walked name by name for each: one emitter.shared
// gave an earlier wildcard is not read again, and any other is read by
// whichever is the shorter, its own names or the declarations not reached yet,
// and none once all are reached.
func reachedMatches(called []matchSet, all []matchedDecl) []matchedDecl {
	reached := make([]bool, len(all))
	left := len(all)
	sets := slices.Clone(called)
	reach := func(i int) {
		reached[i] = true
		left--
		if !all[i].withheld {
			sets = append(sets, childMatches(all[i].below)...)
		}
	}
	// unreached holds, ascending, the index of each of all not reached when it
	// was last read through, left being how many of them are not yet.
	unreached := make([]int, len(all))
	for i := range unreached {
		unreached[i] = i
	}
	// read is a lookup table only and never iterated (STYLE D2), a set's key
	// its first match, one slice's alone.
	read := map[*wildcardMatch]bool{}
	for left > 0 && len(sets) > 0 {
		set := sets[0]
		sets = sets[1:]
		if len(set.complex) == 0 || read[&set.complex[0]] {
			continue
		}
		read[&set.complex[0]] = true
		if len(set.complex) < left {
			for _, m := range set.complex {
				if i, found := matchedAt(all, m.position); found && !reached[i] {
					reach(i)
				}
			}
			continue
		}
		var rest []int
		for _, i := range unreached {
			switch {
			case reached[i]:
			case set.hasComplex(all[i].position):
				reach(i)
			default:
				rest = append(rest, i)
			}
		}
		unreached = rest
	}
	var matched []matchedDecl
	for i, d := range all {
		if reached[i] {
			matched = append(matched, d)
		}
	}
	return matched
}

// atomicMatch is the content of a wildcardMatch whose governing type is a
// simple type of {variety} other than list: atomic, the decodeN that maps it,
// as it maps a document element's of the same declaration.
type atomicMatch struct {
	atomic simpleRoot
}

func (c atomicMatch) mapped() leafValue { return atomicValue{c.atomic.leafStages} }
func (atomicMatch) isMatchContent()     {}

// listMatch is the content of a wildcardMatch whose governing type is a
// simple type of {variety} list: list, the decodeN that maps it, as it maps a
// document element's of the same declaration.
type listMatch struct {
	list listRoot
}

func (c listMatch) mapped() leafValue { return listValue{c.list.listLeaf} }
func (listMatch) isMatchContent()     {}

// bindSource renders the statements a wildcardChild's decode function runs on
// s, the value the decodeN of a match of content m returned, m's roleTests on
// the parent, a defined type over string converted to it. leafMatch is a closed
// sum, so the assertion is STYLE T2's sealed-sum exception.
func bindSource(m leafMatch) string {
	s := "string(s)"
	if _, isList := m.(listMatch); isList {
		s = "s"
	}
	return m.mapped().roleTests(s, parentName, nestedUndecided, 2)
}

// member is the attribute declaration of the attribute use, or the element declaration of
// the leafChild, that appends reads: its expanded name, the field of the struct that holds
// its values, as the walk that wrote xsd_gen.go named it, and the leaf and stages that map
// its normalized value or character content.
type member struct {
	name  xsd.QName
	field string
	leafStages
}

// leafStages is what atomicLeaf gives a simple type, simple: the leaf mapping a
// lexical of it, the pattern stages ahead of that leaf, and stages, the other
// stages chained around it, nil for a chain that is its whiteSpace stage collapse
// and its pattern stages alone: bool's but where withFixed gives it boolStages,
// xs:duration's, xs:dayTimeDuration's and xs:yearMonthDuration's datatype structs'
// where their type has no bound and no enumeration facet, a date or time datatype
// struct's where temporalFacets admits it no stage, big.Rat's where its type has
// no bound, no enumeration and no digits facet, []byte's where its type has no
// length, minLength, maxLength or enumeration facet, float32's or float64's where
// its type has no bound and no enumeration facet, and xs:QName's datatype struct's
// where its type has no enumeration facet.
type leafStages struct {
	// simple is the simple type atomicLeaf was given, which uniqueStageOf
	// compares by identity and whose mapping enumerationForms and fixedChain
	// read, nil for the chain aloneStages builds.
	simple *xsd.SimpleType
	leaf   leaf
	// patterns are the type's pattern facets, one regular expression per
	// derivation step in {facets} order, each compiled by patternOf from its
	// step's values, each matched against the whole normalized value ahead of
	// the Emitter's function; nil where the type has none but xs:integer's,
	// which an integerStages renders as integerPattern. Only the
	// stringStagesOf, integerStagesOf, decimalStagesOf, binaryStagesOf,
	// boundedStagesOf, patternsAlone, qnameFacets, precisionDecimalStagesOf
	// and temporalFacets facetStages calls give it any.
	patterns []*regexp.Regexp
	stages   chainStages
}

// whiteSpace is ls's whiteSpace stage: a stringStages' own, and collapse for
// every other chain. chainStages is a closed sum, so its type assertion is
// STYLE T2's sealed-sum exception.
func (ls leafStages) whiteSpace() whiteSpace {
	if s, isString := ls.stages.(stringStages); isString {
		return s.whiteSpace
	}
	return collapseWS
}

// lexicalMapping is what a leafValue, a valueMapping and a listItem each say of
// the function mapping a lexical to a value.
type lexicalMapping interface {
	// plays reports whether some value of the mapping, or, of a list, some
	// item of one, may be of role: of a union, which may be of several, where
	// some basic member is.
	plays(role identity) bool
	// roleTests renders the statements, indented by indent tabs, a decode
	// function runs on x, what the function mapping a lexical of the type
	// returned, a string, a list or a union's sealed interface, for each value
	// in it of an identity role, that of a union its ·active basic member·'s:
	// of entityIdentity, the test that it names an unparsed entity the reader
	// r read (cvc-simple-type clause 3); of idIdentity, the idElement on
	// binding it, and, of idrefIdentity, referring to it; "" where plays
	// answers none of the three, and for the last two where on is "", that of
	// a DecodeN with no idTable (fastFunc.tabled). A test or a binding that
	// fails returns undecided, the results of the decode function they are in.
	// Which element on is, the package doc's cvc-id sentences under "# The
	// Emitter seam" say; each caller names it.
	roleTests(x, on, undecided string, indent int) string
	// functions returns the Emit functions the mapping calls, in the order it
	// calls them.
	functions() []function
	// scoped reports whether the mapping reads the namespace bindings in
	// scope, as leaf.scoped does.
	scoped() bool
	// call renders the call of fn, the function mapping a lexical of the
	// type, as leaf.call does.
	call(fn, lexical, lookup string) string
}

// leafValue is how a decode function maps the lexical of a leafChild, a
// leafMapping or an attributeMatch, by the {variety} of its type (Datatypes
// §2.4.1): an atomicValue or a listValue, sealed by isLeafValue, the sealed sum
// STYLE T2 allows a schema-closed set. Only leafValueOf constructs one from a
// type.
type leafValue interface {
	lexicalMapping
	isLeafValue()
}

// listItem is how a list's function maps each of its items, by the {variety} of
// its {item type definition}, which is no list (Datatypes §2.4.1.2): an
// atomicValue or a unionMapping, sealed by isListItem, the sealed sum STYLE T2
// allows a schema-closed set. Only listLeafOf constructs one.
type listItem interface {
	lexicalMapping
	// parameters renders the parameters of a function mapping an item, or a
	// list of them, as leaf.parameters does.
	parameters() string
	isListItem()
}

// atomicValue is the leafValue and the listItem of a leaf type: its leaf and
// stages. It is a type of its own because leafStages is embedded in other
// structs, which would take the markers from it.
type atomicValue struct {
	leafStages
}

func (atomicValue) isLeafValue() {}
func (atomicValue) isListItem()  {}

func (v atomicValue) parameters() string { return v.leaf.parameters() }

func (v atomicValue) functions() []function { return []function{v.leaf.function} }

func (v atomicValue) scoped() bool { return v.leaf.scoped() }

func (v atomicValue) call(fn, lexical, lookup string) string { return v.leaf.call(fn, lexical, lookup) }

// listValue is the leafValue of a simple type of {variety} list: its listLeaf,
// each of the methods its item's, roleTests' over each item, whose function
// maps each of the list's items under the bindings and in the roles they state.
type listValue struct {
	listLeaf
}

func (listValue) isLeafValue() {}

func (v listValue) plays(role identity) bool { return v.item.plays(role) }

func (v listValue) roleTests(x, on, undecided string, indent int) string {
	test := v.item.roleTests("item", on, undecided, indent+1)
	if test == "" {
		return ""
	}
	return fmt.Sprintf("%sfor _, item := range %s {\n%s%[1]s}\n", strings.Repeat("\t", indent), x, test)
}

func (v listValue) functions() []function { return v.item.functions() }

func (v listValue) scoped() bool { return v.item.scoped() }

func (v listValue) call(fn, lexical, lookup string) string {
	return v.item.call(fn, lexical, lookup)
}

// copied reports whether a decode function stores v's value, the variable s,
// by copySource: where v is a listValue whose item is an atomicValue with a
// datatype struct for its leaf's target, since its item's function returns that
// struct unnamed, a slice of which converts to no slice of the struct
// xsd_gen.go declares for it, or, of xs:precisionDecimal, PrecisionDecimal
// itself, copied alike. A unionMapping's function returns the interface
// xsd_gen.go declares, so a slice of it is stored as it stands. leafValue and
// listItem are closed sums, so the assertions are STYLE T2's sealed-sum
// exception.
func copied(v leafValue) bool {
	l, isList := v.(listValue)
	if !isList {
		return false
	}
	item, isAtomic := l.item.(atomicValue)
	return isAtomic && item.leaf.datatypeStruct()
}

// copySource renders the statements storing the list s at field, a Go
// expression of a struct's field of shape over the type of the list, which
// they spell nowhere, each item by assignment, so that the field takes a list
// of whichever type, of whichever package, xsd_gen.go declares it as: the list
// itself, its address, or appended, by shape, empty and not nil where s is.
// They declare element, and x or last by shape, none the name of a receiver.
func copySource(field string, shape goshape.Shape) string {
	const items = "for _, element := range s {\n%[1]s = append(%[1]s, element)\n}"
	switch shape {
	case goshape.Pointer:
		return fmt.Sprintf("x := listLike(%s, len(s))\n", field) + fmt.Sprintf(items, "x") + fmt.Sprintf("\n%s = &x", field)
	case goshape.Slice:
		return fmt.Sprintf("%[1]s = append(%[1]s, nil)\nlast := &%[1]s[len(%[1]s)-1]\n*last = listLike(last, len(s))\n", field) + fmt.Sprintf(items, "*last")
	default:
		return fmt.Sprintf("%[1]s = listLike(&%[1]s, len(s))\n"+items, field)
	}
}

// atomicOf returns the leaf and stages of v where it is an atomicValue, and nil
// for any other. leafValue is a closed sum, so the assertion is STYLE T2's
// sealed-sum exception.
func atomicOf(v leafValue) *leafStages {
	a, isAtomic := v.(atomicValue)
	if !isAtomic {
		return nil
	}
	return &a.leafStages
}

// identity is ls's identity role: a stringStages' own, and noIdentity for
// every other chain. chainStages is a closed sum, so its type assertion is
// STYLE T2's sealed-sum exception.
func (ls leafStages) identity() identity {
	s, _ := ls.stages.(stringStages)
	return s.identity
}

// plays reports whether role is ls's identity role.
func (ls leafStages) plays(role identity) bool { return ls.identity() == role }

// roleTests renders roleTest of ls's identity role on x, a string.
func (ls leafStages) roleTests(x, on, undecided string, indent int) string {
	return roleTest(ls.identity(), x, on, undecided, indent)
}

// bare reports whether ls maps a lexical through its leaf's function alone, as
// a special type's does: a stringStages whose whiteSpace is preserve and which
// has no pattern stage, no length stage, no enumeration stage and no assertion
// stage.
func (ls leafStages) bare() bool {
	s, isString := ls.stages.(stringStages)
	return isString && s.whiteSpace == preserveWS && len(ls.patterns) == 0 && len(s.stages) == 0
}

// result is the Go type of the value ls's chain returns: xs:dateTimeStamp's
// unnamed struct for a stampStages, whose chain narrows its leaf's target,
// xs:dateTime's unnamed struct, to it, and the leaf's target for every other
// chain, a precisionDecimalStages' among them, whose value, where converted, is
// of a type the package declares and no reflect.Type is: fieldType and
// renderFast name it. chainStages is a closed sum, so its type assertion is
// STYLE T2's sealed-sum exception.
func (ls leafStages) result() reflect.Type {
	if _, stamp := ls.stages.(stampStages); stamp {
		s, _ := goshape.AtomicDateTimeStamp.Struct()
		return s
	}
	return ls.leaf.target
}

// whiteSpace is the {value} of a whiteSpace facet (rf-whiteSpace, Datatypes
// §4.3.6), the stage a chain runs ahead of its Emitter's function. It copies
// the shape of package value's unexported enum rather than sharing it, which
// would export it without a consumer outside this package.
type whiteSpace uint8

const (
	// preserveWS is preserve: the chain has no whiteSpace stage.
	preserveWS whiteSpace = iota + 1
	// replaceWS is replace: each #x9, #xA and #xD is #x20.
	replaceWS
	// collapseWS is collapse: replace, then each run of #x20 is one, and none
	// leads or trails.
	collapseWS
)

// attributeSet is what a decode function of an element E of a complex type
// tests E's attributes, how many element children of a name E has and their
// typed values, against but for the type's {attribute wildcard}: uses, the
// uses goshape.FieldAttributeUses gives of the type, in that order, nil where
// it gives none, so no use of xsi:nil, which has no field and is isNilled's to
// read; and assertions, the type's {assertions}, inherited ones included, in
// that order, nil where it has none, every attribute whose conditions name
// being one of uses. Only attributeUsesOf constructs one that is not empty.
type attributeSet struct {
	uses       []attributeUse
	assertions []typeAssertion
}

// typeAssertion is one member of a complex type's {assertions}: test, its
// {test}, and conditions, never empty, what xpath.AssertionTest.Conditions reads
// it as, each by typeConditionOf.
type typeAssertion struct {
	test       xsd.XPathExpression
	conditions typeConditions
}

// typeCondition is one condition of a typeAssertion: form, what it tests, and
// negated, xpath.AssertionCondition.Negated's. Only typeConditionOf constructs one.
type typeCondition struct {
	negated bool
	form    conditionForm
}

// is renders c's being want, over s and children as a conditionForm's is takes
// them.
func (c typeCondition) is(want bool, s attributeSet, children childSource) goTest {
	return c.form.is(want != c.negated, s, children)
}

// conditionForm is an xpath.AssertionForm as a decode function renders it: a
// presenceForm, an integerForm, a textForm, a pairForm, a countForm, a
// pairedCountForm, a childIntegerForm, a childTextForm, a childPairForm, a
// truthForm, a disjunctionForm or a conditionalForm, sealed by isConditionForm,
// the sealed sum STYLE T2 allows a schema-closed set.
type conditionForm interface {
	// is renders the form's being want, true or false, over children and the
	// fields of the variable v s's uses are set in. Where the form raises an error
	// it is neither, and both tests are false, so a caller asks for the one it
	// wants and never negates the other. An optional use is tested to be present
	// ahead of the comparison reading it.
	is(want bool, s attributeSet, children childSource) goTest
	// counted returns the expanded name of each child the form counts, and valued
	// the childRead of each whose value it reads, each in written order and any of
	// them repeated.
	counted() []xsd.QName
	valued() []childRead
	// integral reports whether what is renders calls integerOf, and converts
	// whether it makes a big.Int of another integer: a form that names big.Int
	// only to read a value childSwitch holds answers false, useFunctions asking
	// valued for those.
	integral() bool
	converts(s attributeSet) bool
	isConditionForm()
}

// childRead is the children of an element E whose typed values a condition
// reads: name, their expanded name; and text, whether each value is a string,
// one of a type whose primitive is xs:string or xs:anyURI, and otherwise an
// integer.
type childRead struct {
	name xsd.QName
	text bool
}

// childSource renders what a test reads of E's element children, by their
// expanded name: number, how many of them E has, a Go expression of type
// *big.Int; and values, the variable holding the value of each that has one, in
// document order, a []string of a childRead that is text and a []*big.Int of any
// other, "" where E has no child at all.
type childSource struct {
	number, values func(xsd.QName) string
}

// goTest is a Go boolean expression: operands, joined by op, "&&" or "||", which
// joins nothing in a goTest of one operand. One of no operand is true. go vet reports
// a repeated operand of either, one below another of the same op among them, so
// joinTests alone joins two.
type goTest struct {
	op       string
	operands []string
}

// goTestOf is the goTest every one of tests must hold in.
func goTestOf(tests ...string) goTest {
	each := make([]goTest, len(tests))
	for i, t := range tests {
		each[i] = goTest{operands: []string{t}}
	}
	return joinTests("&&", each)
}

// joinTests joins tests by op, each operand once, one of the same op by its own
// operands.
func joinTests(op string, tests []goTest) goTest {
	joined := goTest{op: op}
	for _, t := range tests {
		operands := t.operands
		switch {
		case len(operands) == 0 && op == "||":
			operands = []string{t.source()}
		case len(operands) > 1 && t.op != op:
			operands = []string{"(" + t.source() + ")"}
		}
		for _, o := range operands {
			if !slices.Contains(joined.operands, o) {
				joined.operands = append(joined.operands, o)
			}
		}
	}
	return joined
}

// source renders t.
func (t goTest) source() string {
	if len(t.operands) == 0 {
		return "true"
	}
	return strings.Join(t.operands, " "+t.op+" ")
}

// decidedTest is t, a test of a form that raises no error, where want, and its
// Go negation otherwise.
func decidedTest(t goTest, want bool) goTest {
	if want {
		return t
	}
	return goTestOf("!(" + t.source() + ")")
}

// typeConditionsOf returns each of cs by typeConditionOf, in order.
func typeConditionsOf(cs ...xpath.AssertionCondition) (typeConditions, error) {
	read := make(typeConditions, len(cs))
	for i, c := range cs {
		condition, err := typeConditionOf(c)
		if err != nil {
			return nil, err
		}
		read[i] = condition
	}
	return read, nil
}

// typeConditionOf returns c as a typeCondition. It is the one place codegen
// reads which form an xpath.AssertionForm is: a form with no case is an error,
// never a condition rendered as no test, and no schema reaches it while the
// cases are the sum's arms.
func typeConditionOf(c xpath.AssertionCondition) (typeCondition, error) {
	switch form := c.Form().(type) {
	case xpath.AttributePresence:
		return typeCondition{negated: c.Negated(), form: presenceForm{form}}, nil
	case xpath.AttributeInteger:
		return typeCondition{negated: c.Negated(), form: integerForm{form}}, nil
	case xpath.AttributeText:
		return typeCondition{negated: c.Negated(), form: textForm{form}}, nil
	case xpath.AttributePair:
		return typeCondition{negated: c.Negated(), form: pairForm{form}}, nil
	case xpath.ChildCount:
		return typeCondition{negated: c.Negated(), form: countForm{form}}, nil
	case xpath.AttributeChildCount:
		return typeCondition{negated: c.Negated(), form: pairedCountForm{form}}, nil
	case xpath.ChildInteger:
		return typeCondition{negated: c.Negated(), form: childIntegerForm{form}}, nil
	case xpath.ChildText:
		return typeCondition{negated: c.Negated(), form: childTextForm{form}}, nil
	case xpath.ChildPair:
		return typeCondition{negated: c.Negated(), form: childPairForm{form}}, nil
	case xpath.AssertionTruth:
		return typeCondition{negated: c.Negated(), form: truthForm{}}, nil
	case xpath.AssertionDisjunction:
		members, err := typeConditionsOf(form.Members()...)
		if err != nil {
			return typeCondition{}, err
		}
		return typeCondition{negated: c.Negated(), form: disjunctionForm{members}}, nil
	case xpath.AssertionConditional:
		operands, err := typeConditionsOf(form.Test(), form.Then(), form.Else())
		if err != nil {
			return typeCondition{}, err
		}
		return typeCondition{negated: c.Negated(), form: conditionalForm{test: operands[0], then: operands[1], otherwise: operands[2]}}, nil
	default:
		return typeCondition{}, fmt.Errorf("a condition of the form %T, which codegen renders no test of", form)
	}
}

// presenceForm is the conditionForm of an xpath.AttributePresence.
type presenceForm struct{ xpath.AttributePresence }

func (f presenceForm) is(want bool, s attributeSet, _ childSource) goTest {
	return decidedTest(goTestOf(s.use(f.Name()).presence()...), want)
}
func (presenceForm) counted() []xsd.QName       { return nil }
func (presenceForm) valued() []childRead        { return nil }
func (presenceForm) integral() bool             { return false }
func (presenceForm) converts(attributeSet) bool { return false }
func (presenceForm) isConditionForm()           {}

// integerForm is the conditionForm of an xpath.AttributeInteger.
type integerForm struct{ xpath.AttributeInteger }

func (f integerForm) is(want bool, s attributeSet, _ childSource) goTest {
	u := s.use(f.Name())
	return decidedTest(goTestOf(append(u.presence(), integerCondition(f.Of(), u.integer()))...), want)
}
func (integerForm) counted() []xsd.QName           { return nil }
func (integerForm) valued() []childRead            { return nil }
func (integerForm) integral() bool                 { return true }
func (f integerForm) converts(s attributeSet) bool { return s.use(f.Name()).sized() }
func (integerForm) isConditionForm()               {}

// textForm is the conditionForm of an xpath.AttributeText.
type textForm struct{ xpath.AttributeText }

func (f textForm) is(want bool, s attributeSet, _ childSource) goTest {
	u := s.use(f.Name())
	value := "v." + u.field
	if u.optional() {
		value = "*" + value
	}
	return decidedTest(goTestOf(append(u.presence(), fmt.Sprintf("%s == %q", value, f.Operand()))...), want)
}
func (textForm) counted() []xsd.QName       { return nil }
func (textForm) valued() []childRead        { return nil }
func (textForm) integral() bool             { return false }
func (textForm) converts(attributeSet) bool { return false }
func (textForm) isConditionForm()           {}

// pairForm is the conditionForm of an xpath.AttributePair.
type pairForm struct{ xpath.AttributePair }

func (f pairForm) is(want bool, s attributeSet, _ childSource) goTest {
	left, right := s.use(f.Left()), s.use(f.Right())
	tests := append(left.presence(), right.presence()...)
	return decidedTest(goTestOf(append(tests, fmt.Sprintf("%s.Cmp(%s) %s 0", left.integer(), right.integer(), f.Comparator()))...), want)
}
func (pairForm) counted() []xsd.QName { return nil }
func (pairForm) valued() []childRead  { return nil }
func (pairForm) integral() bool       { return false }
func (f pairForm) converts(s attributeSet) bool {
	return s.use(f.Left()).sized() || s.use(f.Right()).sized()
}
func (pairForm) isConditionForm() {}

// countForm is the conditionForm of an xpath.ChildCount.
type countForm struct{ xpath.ChildCount }

func (f countForm) is(want bool, _ attributeSet, children childSource) goTest {
	return decidedTest(goTestOf(integerCondition(f.Of(), children.number(f.Name()))), want)
}
func (f countForm) counted() []xsd.QName     { return []xsd.QName{f.Name()} }
func (countForm) valued() []childRead        { return nil }
func (countForm) integral() bool             { return true }
func (countForm) converts(attributeSet) bool { return true }
func (countForm) isConditionForm()           {}

// pairedCountForm is the conditionForm of an xpath.AttributeChildCount.
type pairedCountForm struct{ xpath.AttributeChildCount }

func (f pairedCountForm) is(want bool, s attributeSet, children childSource) goTest {
	u := s.use(f.Attribute())
	return decidedTest(goTestOf(append(u.presence(), fmt.Sprintf("%s.Cmp(%s) %s 0", u.integer(), children.number(f.Child()), f.Comparator()))...), want)
}
func (f pairedCountForm) counted() []xsd.QName     { return []xsd.QName{f.Child()} }
func (pairedCountForm) valued() []childRead        { return nil }
func (pairedCountForm) integral() bool             { return false }
func (pairedCountForm) converts(attributeSet) bool { return true }
func (pairedCountForm) isConditionForm()           {}

// childIntegerForm is the conditionForm of an xpath.ChildInteger.
type childIntegerForm struct{ xpath.ChildInteger }

func (f childIntegerForm) is(want bool, _ attributeSet, children childSource) goTest {
	values := children.values(f.Name())
	some := fmt.Sprintf("slices.ContainsFunc(%s, func(x *big.Int) bool { return %s })", values, integerCondition(f.Of(), "x"))
	return valuesTest(values, f.Single(), some, integerCondition(f.Of(), values+"[0]"), want)
}
func (childIntegerForm) counted() []xsd.QName       { return nil }
func (f childIntegerForm) valued() []childRead      { return []childRead{{name: f.Name()}} }
func (childIntegerForm) integral() bool             { return true }
func (childIntegerForm) converts(attributeSet) bool { return true }
func (childIntegerForm) isConditionForm()           {}

// childTextForm is the conditionForm of an xpath.ChildText.
type childTextForm struct{ xpath.ChildText }

func (f childTextForm) is(want bool, _ attributeSet, children childSource) goTest {
	values := children.values(f.Name())
	some := fmt.Sprintf("slices.Contains(%s, %q)", values, f.Operand())
	return valuesTest(values, f.Single(), some, fmt.Sprintf("%s[0] == %q", values, f.Operand()), want)
}
func (childTextForm) counted() []xsd.QName       { return nil }
func (f childTextForm) valued() []childRead      { return []childRead{{name: f.Name(), text: true}} }
func (childTextForm) integral() bool             { return false }
func (childTextForm) converts(attributeSet) bool { return false }
func (childTextForm) isConditionForm()           {}

// childPairForm is the conditionForm of an xpath.ChildPair.
type childPairForm struct{ xpath.ChildPair }

func (f childPairForm) is(want bool, _ attributeSet, children childSource) goTest {
	left, right := children.values(f.Left()), children.values(f.Right())
	some := fmt.Sprintf("slices.ContainsFunc(%s, func(x *big.Int) bool { return slices.ContainsFunc(%s, func(y *big.Int) bool { return x.Cmp(y) == 0 }) })", left, right)
	return valuesTest(left, false, some, "", want)
}
func (childPairForm) counted() []xsd.QName { return nil }
func (f childPairForm) valued() []childRead {
	return []childRead{{name: f.Left()}, {name: f.Right()}}
}
func (childPairForm) integral() bool             { return false }
func (childPairForm) converts(attributeSet) bool { return false }
func (childPairForm) isConditionForm()           {}

// valuesTest renders the being want of a comparison over values, a childSource's:
// some, that one of them satisfies it (xpath20.md §3.5.2); or, where single, that
// the one value does, first, two or more raising an error and so satisfying
// neither want (§3.5.1), first being read there alone. Of no value it is false.
func valuesTest(values string, single bool, some, first string, want bool) goTest {
	switch {
	case values == "" && want:
		return goTestOf("false")
	case values == "":
		return goTestOf()
	case !single:
		return decidedTest(goTestOf(some), want)
	}
	one := fmt.Sprintf("len(%s) == 1", values)
	if want {
		return goTestOf(one, first)
	}
	return joinTests("||", []goTest{goTestOf(fmt.Sprintf("len(%s) == 0", values)), goTestOf(one, "!("+first+")")})
}

// truthForm is the conditionForm of an xpath.AssertionTruth.
type truthForm struct{}

func (truthForm) is(want bool, _ attributeSet, _ childSource) goTest {
	if want {
		return goTestOf()
	}
	return goTestOf("false")
}
func (truthForm) counted() []xsd.QName       { return nil }
func (truthForm) valued() []childRead        { return nil }
func (truthForm) integral() bool             { return false }
func (truthForm) converts(attributeSet) bool { return false }
func (truthForm) isConditionForm()           {}

// typeConditions is conditions in written order, a typeAssertion's or the operands
// of a form of others: each of its methods, a conditionForm's too, answers the
// union of what that one answers of the form of each.
type typeConditions []typeCondition

// disjunctionForm is the conditionForm of an xpath.AssertionDisjunction, its
// operands the members.
type disjunctionForm struct{ typeConditions }

func (f disjunctionForm) is(want bool, s attributeSet, children childSource) goTest {
	tests := make([]goTest, len(f.typeConditions))
	for i, m := range f.typeConditions {
		tests[i] = m.is(want, s, children)
	}
	if want {
		return joinTests("||", tests)
	}
	return joinTests("&&", tests)
}
func (disjunctionForm) isConditionForm() {}

func (cs typeConditions) counted() []xsd.QName {
	var names []xsd.QName
	for _, c := range cs {
		names = append(names, c.form.counted()...)
	}
	return names
}
func (cs typeConditions) valued() []childRead {
	var reads []childRead
	for _, c := range cs {
		reads = append(reads, c.form.valued()...)
	}
	return reads
}
func (cs typeConditions) integral() bool {
	return slices.ContainsFunc(cs, func(c typeCondition) bool { return c.form.integral() })
}
func (cs typeConditions) converts(s attributeSet) bool {
	return slices.ContainsFunc(cs, func(c typeCondition) bool { return c.form.converts(s) })
}

// conditionalForm is the conditionForm of an xpath.AssertionConditional.
type conditionalForm struct{ test, then, otherwise typeCondition }

// is asks test for each of its two answers, which a raise in it is neither of, so
// that one selects no branch.
func (f conditionalForm) is(want bool, s attributeSet, children childSource) goTest {
	return joinTests("||", []goTest{
		joinTests("&&", []goTest{f.test.is(true, s, children), f.then.is(want, s, children)}),
		joinTests("&&", []goTest{f.test.is(false, s, children), f.otherwise.is(want, s, children)}),
	})
}
func (f conditionalForm) operands() typeConditions {
	return typeConditions{f.test, f.then, f.otherwise}
}
func (f conditionalForm) counted() []xsd.QName         { return f.operands().counted() }
func (f conditionalForm) valued() []childRead          { return f.operands().valued() }
func (f conditionalForm) integral() bool               { return f.operands().integral() }
func (f conditionalForm) converts(s attributeSet) bool { return f.operands().converts(s) }
func (conditionalForm) isConditionForm()               {}

// use returns the attributeUse of s of the expanded name name, which a condition
// of s.assertions names: CompileAssertionTest compiles no {test} naming an
// attribute assertionTest's lookup answers no use for.
func (s attributeSet) use(name xsd.QName) attributeUse {
	i := slices.IndexFunc(s.uses, func(u attributeUse) bool { return u.name == name })
	return s.uses[i]
}

// integral reports whether assertionSource of s calls integerOf.
func (s attributeSet) integral() bool { return s.tests(conditionForm.integral) }

// converts reports whether assertionSource of s makes a big.Int of another
// integer.
func (s attributeSet) converts() bool {
	return s.tests(func(form conditionForm) bool { return form.converts(s) })
}

// tests reports whether is holds of the form of a condition of s's assertions.
func (s attributeSet) tests(is func(conditionForm) bool) bool {
	return slices.ContainsFunc(s.assertions, func(a typeAssertion) bool {
		return slices.ContainsFunc(a.conditions, func(c typeCondition) bool { return is(c.form) })
	})
}

// counted returns the expanded name of each child a condition of s's assertions
// counts, each once, in the order first named: the index of each is that of its
// counter, which childSwitch declares and advances.
func (s attributeSet) counted() []xsd.QName { return namedOnce(s, conditionForm.counted) }

// valued returns the childRead of each child whose value a condition of s's
// assertions reads, as counted does those it counts: the index of each is that of
// its two variables, which childSwitch declares. A name has one, each {test}
// typing it by the one type its element declarations have (cos-element-consistent).
func (s attributeSet) valued() []childRead { return namedOnce(s, conditionForm.valued) }

// namedOnce returns what of gives the forms of the conditions of s's assertions,
// each once, in order.
func namedOnce[T comparable](s attributeSet, of func(conditionForm) []T) []T {
	var once []T
	for _, a := range s.assertions {
		for _, c := range a.conditions {
			for _, name := range of(c.form) {
				if !slices.Contains(once, name) {
					once = append(once, name)
				}
			}
		}
	}
	return once
}

// startAssertions renders assertionSource of the assertions of s a start tag
// decides: every one of an element that is childless, which has no child of any
// name and so no value of one, and otherwise those that read no child, the others
// being contentAssertions'.
func (s attributeSet) startAssertions(childless bool, undecided string) string {
	none := childSource{number: func(xsd.QName) string { return "new(big.Int)" }, values: func(xsd.QName) string { return "" }}
	return s.assertionSource(func(a typeAssertion) bool { return childless || !a.readsChildren() }, none, undecided)
}

// contentAssertions renders, over the variables childSwitch declares, once the
// element's end tag is read, the statements that return undecided where a child
// of a name valued lists has given no value and is not nilled, and then
// assertionSource of the assertions of s that read a child.
func (s attributeSet) contentAssertions(undecided string) string {
	counted, valued := s.counted(), s.valued()
	var b strings.Builder
	for i := range valued {
		fmt.Fprintf(&b, "\t\t\t\tif %s != 0 {\n\t\t\t\t\treturn %s\n\t\t\t\t}\n", unreadName(i), undecided)
	}
	return b.String() + s.assertionSource(typeAssertion.readsChildren, childSource{
		number: func(name xsd.QName) string {
			return fmt.Sprintf("big.NewInt(int64(%s))", counterName(slices.Index(counted, name)))
		},
		values: func(name xsd.QName) string {
			return valuesName(slices.IndexFunc(valued, func(r childRead) bool { return r.name == name }))
		},
	}, undecided)
}

// counterName is the variable counting the children of the i-th name counted
// returns; valuesName the one holding the values of the children of the i-th
// childRead valued returns; and unreadName the one counting those of them whose
// value it does not hold, no nilled one, which has none, among them.
func counterName(i int) string { return fmt.Sprintf("counted%d", i) }
func valuesName(i int) string  { return fmt.Sprintf("values%d", i) }
func unreadName(i int) string  { return fmt.Sprintf("unread%d", i) }

// readsChildren reports whether a condition of a, at any depth of a disjunction
// or a conditional, counts a child or reads the value of one.
func (a typeAssertion) readsChildren() bool {
	return len(a.conditions.counted()) > 0 || len(a.conditions.valued()) > 0
}

// assertionSource renders, for each of s's assertions that of answers, in order,
// the statement that returns undecided where its {test} is not true, one that
// raises an error among them (cvc-complex-type clause 6, cvc-assertion), over the
// fields of the variable v s's uses are set in and children, as a conditionForm's
// is takes it: "" for one whose conditions, each a truth, testing the presence of
// a use that is not optional or reading no value under fn:not, hold of every such v.
func (s attributeSet) assertionSource(of func(typeAssertion) bool, children childSource, undecided string) string {
	var b strings.Builder
	for _, a := range s.assertions {
		if !of(a) {
			continue
		}
		tests := make([]goTest, len(a.conditions))
		for i, c := range a.conditions {
			tests[i] = c.is(true, s, children)
		}
		if holds := joinTests("&&", tests); len(holds.operands) > 0 {
			fmt.Fprintf(&b, "\t\t\t\t// The {test} is %q (cvc-assertion).\n\t\t\t\tif !(%s) {\n\t\t\t\t\treturn %s\n\t\t\t\t}\n", a.test.Expression(), holds.source(), undecided)
		}
	}
	return b.String()
}

// attributeUse is one of an elementOnly's, a choiceContent's, a
// flattenedContent's, a nestedVariety's, a simpleContent's
// or an emptyContent's attribute uses: its attribute declaration's expanded
// name, the field of the struct that holds its value, as the walk that wrote
// xsd_gen.go named it, absent, what an element with no attribute of that name
// means, mapping, how a decode function maps its normalized value, and
// inheritable, its {inheritable}, whether such an attribute is handed down
// (key-p-inherited clause 3.1).
type attributeUse struct {
	name        xsd.QName
	field       string
	absent      absence
	mapping     valueMapping
	inheritable bool
}

// absence is what a decode function makes of an element with no attribute an
// attributeUse claims, by the use's {required} and its effective value
// constraint (Structures §3.5.4 key-evc): an absentUndecided, an absentNil or
// an absentSupplied, sealed by isAbsence, the sealed sum STYLE T2 allows a
// schema-closed set.
type absence interface{ isAbsence() }

// absentUndecided is the absence of a use whose {required} is true, whatever
// its effective value constraint, since key-dflt-att (§3.4.4.2) supplies no
// attribute for one: the document is undecided (cvc-complex-type clause 3).
type absentUndecided struct{}

func (absentUndecided) isAbsence() {}

// absentNil is the absence of a use whose {required} is false and for which
// goshape.SuppliedValueConstraint answers none: the use's field is nil.
type absentNil struct{}

func (absentNil) isAbsence() {}

// absentSupplied is the absence of a use whose {required} is false and for
// which goshape.SuppliedValueConstraint answers a constraint, default or fixed:
// lexical, that constraint's {lexical form}, is the attribute's normalized value
// (sic-attrDefault, §3.4.5.1), which the use's field holds the value of.
type absentSupplied struct {
	lexical string
}

func (absentSupplied) isAbsence() {}

// optional reports whether u's field can hold no value: whether its absence is
// absentNil. absence is a closed sum, so the assertion is STYLE T2's
// sealed-sum exception.
func (u attributeUse) optional() bool {
	_, isNil := u.absent.(absentNil)
	return isNil
}

// refused reports whether u is a use of xsi:type, which a decode function maps
// no value of: an element carrying one is undecided, since the type it names may
// override the declaration's (cvc-elt clause 4), while u's field and absence are
// those of any use.
func (u attributeUse) refused() bool { return u.name == xsiTypeAttribute }

// presence renders the tests that u is present in the variable v: of its field
// where u is optional, and none where every v holds it.
func (u attributeUse) presence() []string {
	if !u.optional() {
		return nil
	}
	return []string{"v." + u.field + " != nil"}
}

// valueMapping is how a decode function maps the normalized value of an
// attributeUse or the character content of a simpleContent, by the {variety} of
// its type (Datatypes §2.4.1): a leafMapping or a unionMapping, sealed by
// isValueMapping, the sealed sum STYLE T2 allows a schema-closed set.
type valueMapping interface {
	lexicalMapping
	isValueMapping()
}

// leafMapping is the valueMapping of a type that is no union: value, that type's
// leafValue.
type leafMapping struct {
	value leafValue
}

func (leafMapping) isValueMapping() {}

func (m leafMapping) plays(role identity) bool { return m.value.plays(role) }

func (m leafMapping) roleTests(x, on, undecided string, indent int) string {
	return m.value.roleTests(x, on, undecided, indent)
}

func (m leafMapping) functions() []function { return m.value.functions() }

func (m leafMapping) scoped() bool { return m.value.scoped() }

func (m leafMapping) call(fn, lexical, lookup string) string {
	return m.value.call(fn, lexical, lookup)
}

// unionMapping is the valueMapping and the listItem of a simple type of
// {variety} union: its unionLeaf, whose iface is the Go type of the value, in
// the Shape goshape.AttributeShape gives a sealed interface in a use's field. It
// is a type of its own for atomicValue's reason. Its lexicalMapping and
// parameters are its unionLeaf's.
type unionMapping struct {
	unionLeaf
}

func (unionMapping) isValueMapping() {}
func (unionMapping) isListItem()     {}

// leafOf returns atomicOf's answer for m's value where m is a leafMapping, and
// nil for a unionMapping, whose value is of no one leaf. valueMapping is a closed
// sum, so the assertion is STYLE T2's sealed-sum exception.
func leafOf(m valueMapping) *leafStages {
	l, isLeaf := m.(leafMapping)
	if !isLeaf {
		return nil
	}
	return atomicOf(l.value)
}

// leaf returns leafOf's answer for u's mapping.
func (u attributeUse) leaf() *leafStages { return leafOf(u.mapping) }

// pointed reports whether u's field holds a pointer to the struct xsd_gen.go
// declares for its leaf's datatype struct: u optional, its mapping a leafMapping,
// and that leaf's target a datatype struct.
func (u attributeUse) pointed() bool {
	ls := u.leaf()
	return u.optional() && ls != nil && ls.leaf.datatypeStruct()
}

// sized reports whether u, whose type is or derives from xs:integer, is of a
// sized Go integer and not of big.Int, the one other Go type goshape.AtomicType
// gives such a type.
func (u attributeUse) sized() bool { return u.leaf().leaf.target != reflect.TypeFor[big.Int]() }

// integer renders the value of u, as sized reads it, in its field of the
// variable v, a non-nil one where u is optional, as a Go expression of type
// *big.Int.
func (u attributeUse) integer() string {
	field := "v." + u.field
	switch {
	case !u.sized() && u.optional():
		return field
	case !u.sized():
		return "(&" + field + ")"
	case u.optional():
		field = "*" + field
	}
	return sizedInteger(u.leaf().leaf.target, field)
}

// sizedInteger renders x, a Go expression of a type over target, a sized Go
// integer, as one of type *big.Int.
func sizedInteger(target reflect.Type, x string) string {
	switch target.Kind() {
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return "new(big.Int).SetUint64(uint64(" + x + "))"
	default:
		return "big.NewInt(int64(" + x + "))"
	}
}

// hasRole reports whether u's value may be of identity role role.
func (u attributeUse) hasRole(role identity) bool { return u.mapping.plays(role) }

// function is the source of a function literal, and the import paths it uses:
// one an Emitter writes, or specialFunction. A comment of this file that
// speaks of a leaf's Emitter's function, or of its Emit function, and does not
// name specialFunction, speaks of both.
type function struct {
	literal string
	imports []string
}

// specialFunction is the function of the leaf atomicLeaf gives a special type,
// as the package doc's "# The Emitter seam" states it, which no Emitter writes
// one for, no mapping of a backend governing it. It normalizes no white space
// of the lexical: key-nv (Structures §3.1.4) preserves an xs:anySimpleType
// item's, and codec decodes an xs:anyAtomicType one alike.
var specialFunction = function{literal: "func(lexical []byte) (string, error) {\n\treturn string(lexical), nil\n}"}

// leaf is one Emitter's functions for one target, or specialFunction for
// string.
type leaf struct {
	// function is the Emitter's Emit function, or, where scoped, its
	// EmitScoped function, or, of a special type, specialFunction.
	function
	// target is the Go type that function returns.
	target reflect.Type
	// appends is the Emitter's EmitAppend function for target, nil where
	// emittedLeaf asked for none or the Emitter emits none it admits.
	appends *function
}

// scoped reports whether l's function is the Emitter's EmitScoped function,
// which takes, after the lexical, the lookup of the namespace bindings in
// scope where the lexical occurs (value.ScopedEmitter, Datatypes §3.3.18,
// §3.3.19): whether target is xs:QName's datatype struct, which xs:NOTATION
// shares and no other Atomic's is.
func (l leaf) scoped() bool {
	t, _ := goshape.AtomicQName.Struct()
	return l.target == t
}

// datatypeStruct reports whether l's target is a datatype struct, whether or
// not the walk claimed a name for it.
func (l leaf) datatypeStruct() bool {
	_, ok := datatypeOf(l.target)
	return ok
}

// lookupParameter is the parameter after the lexical of each function mapping
// a scoped leaf's lexical: the signature value.ScopedEmitter's EmitScoped
// function takes it in.
const lookupParameter = "lookup func(prefix string) (space string, ok bool)"

// parameters renders the parameters of a function mapping a lexical through
// l, the Emitter's function or a chain or list of it, as lexicalParameters
// does.
func (l leaf) parameters() string { return lexicalParameters(l.scoped()) }

// lexicalParameters renders the parameters of a function mapping a lexical: the
// lexical, and, where scoped, whether the mapping reads the namespace bindings
// in scope, holds, lookupParameter.
func lexicalParameters(scoped bool) string {
	if !scoped {
		return "lexical []byte"
	}
	return "lexical []byte, " + lookupParameter
}

// call renders the call of fn, a function whose parameters l's parameters
// renders, as lexicalCall does.
func (l leaf) call(fn, lexical, lookup string) string {
	return lexicalCall(l.scoped(), fn, lexical, lookup)
}

// lexicalCall renders the call of fn, a function whose parameters
// lexicalParameters renders for scoped, on lexical, passing lookup, the bindings
// in scope at the element holding the lexical (Datatypes §3.3.18), where scoped
// holds.
//
// GAP(xml): each lookup a call passes is an element's LookupPrefix, or the
// lookup of a function called with one, the namespace bindings the Reader
// reports, which hold no namespace declaration an attribute default of the
// DOCTYPE supplies (package github.com/kud360/goxsd8/parser/xmltree's doc), so
// a scoped leaf's function rejects a lexical whose prefix such a default alone
// binds. The document is then left undecided, where codec.Decode, reading the
// same Reader, charges it cvc-datatype-valid, except that a scoped variant of a
// union rejecting it moves on to a later basic member, whose value the document
// is then decided to hold, the string p:a over a union of xs:QName and
// xs:string, as codec.Decode decides it too (#2073).
func lexicalCall(scoped bool, fn, lexical, lookup string) string {
	if !scoped {
		return fn + "(" + lexical + ")"
	}
	return fn + "(" + lexical + ", " + lookup + ")"
}

// chainStages is the stages a leafStages chains around its leaf: an
// integerStages, a decimalStages, a stringStages, a temporalStages, a
// stampStages, a durationStages, a binaryStages, a floatStages, a boolStages, a
// qnameStages or a precisionDecimalStages, which hold different stages in
// different places, sealed by isChainStages, the sum STYLE T1 makes of
// mutually exclusive fields. Only a stringStages carries a whiteSpace stage
// other than collapse, so no other chain can be written with one.
type chainStages interface{ isChainStages() }

// stringStages is the whiteSpace stage and the length, enumeration and assertion
// stages a string chain runs around its leafStages' pattern stages and the Emitter's
// function, and the identity role of the chain's type.
type stringStages struct {
	// whiteSpace is the stage ahead of the pattern stages.
	whiteSpace whiteSpace
	// stages are the stages of the length, minLength, maxLength and
	// enumeration facets, in {facets} order, then those of the assertions
	// facet, in {value} order, then withEnumeration's one, where it gives
	// one, each testing the string the Emitter's function returned.
	stages []stringStage
	// identity is the builtin identityRole finds on the type's {base type
	// definition} chain, which no stage tests: the package doc's "# The
	// Emitter seam" states what a fast function does with each.
	identity identity
}

// identity is the role a value of a string chain plays in cvc-id or
// cvc-simple-type clause 3, by the one of xs:ID, xs:IDREF and xs:ENTITY its
// type is or derives from, the zero value being none of them.
type identity uint8

const (
	// noIdentity is a type deriving from none of the three.
	noIdentity identity = iota
	// idIdentity is xs:ID's.
	idIdentity
	// idrefIdentity is xs:IDREF's.
	idrefIdentity
	// entityIdentity is xs:ENTITY's.
	entityIdentity
)

func (stringStages) isChainStages() {}

// stringStage is one stage a string chain runs on v, the string the Emitter's
// function returned, at its {facets} position among the others, a
// stringAssertion after them all and a fixedValue's or a fixedLiteral's last: a
// characterLimit, a stringEnumeration or a stringAssertion.
type stringStage interface {
	// stringStage renders the stage, test, which returns the zero value and an
	// error charging the rule of what it tests, errUndecided of a
	// fixedLiteral, where v fails it, and the import paths test uses.
	stringStage() (test string, imports []string)
	// facet names the kind of facet the stage tests, or its comparands'
	// facet, as a doc comment names it.
	facet() string
}

// characterLimit is the stage of a string type's length, minLength or
// maxLength facet, which measures v in characters as the package doc's "# The
// Emitter seam" states.
type characterLimit struct {
	lengthLimit
}

// stringStage renders l's stage, which returns the zero value and an error
// charging l's rule where the count of v's characters fails it.
func (l characterLimit) stringStage() (test string, imports []string) {
	message := fmt.Sprintf("the string %%q holds %%d characters, but %s clause 1.1 requires %s %d", l.rule, l.requirement, l.limit)
	test = fmt.Sprintf("\t// %s is %s (Datatypes §%s).\n\tconst %[1]s xsderr.Rule = %[4]q\n\tif n := utf8.RuneCountInString(v); n %[5]s %[6]d {\n\t\treturn zero, xsderr.New(%[1]s, xsderr.Loc{}, %[7]q, v, n)\n\t}\n", l.constant, l.title, l.section, l.rule, l.fails, l.limit, message)
	return test, []string{"unicode/utf8", xsderrPath}
}

// comparands is the forms an enumeration stage, an enumeration, a
// stringEnumeration, a mappedEnumeration or an instantEnumeration, compares a
// value with, and what they are, which that stage's error and doc comments
// state: facetMembers, a fixedValue or, of a stringEnumeration alone, a
// fixedLiteral. cvc-enumeration-valid, cvc-attribute clause 4, cvc-au and
// cvc-elt clause 5.2.2.2.2 make the one comparison, "equal or identical".
type comparands interface {
	// forms returns the forms, in order, canonical but for a fixedLiteral's.
	forms() []string
	// stage renders the stage that, where fails, the test that subject equals
	// none of the forms, holds, returns the zero value and an error charging
	// the rule the forms are of, quoting subject, or errUndecided of a
	// fixedLiteral.
	stage(fails, subject string) string
	// imports returns the import paths stage uses.
	imports() []string
	// facet names what the stage tests, as a doc comment names it.
	facet() string
	// holds says what a variable of the forms' values holds, of being what
	// follows the name of the forms' source, naming the type they are of.
	holds(of string) string
}

// facetMembers is the members of an enumeration facet (cvc-enumeration-valid),
// in the order of its {value}, as foldMembers folds them or, in an
// enumerationChain's, as foldUnionValue does. A stage holds them however
// many they are, none among them, under which every value fails it, as codec's
// runtime path fails it.
type facetMembers []string

func (m facetMembers) forms() []string { return m }

func (facetMembers) stage(fails, subject string) string { return enumerationStage(fails, subject) }

func (facetMembers) imports() []string { return []string{xsderrPath} }

func (facetMembers) facet() string { return "enumeration" }

func (facetMembers) holds(of string) string {
	return "the {value} of an enumeration facet" + of + ", each member's canonical form"
}

// constraintOwner is the component whose fixed {value constraint} a stage holds
// a value to, by the rule that reads it.
type constraintOwner uint8

const (
	// declarationOwner is an attribute declaration (cvc-attribute clause 4).
	declarationOwner constraintOwner = iota + 1
	// useOwner is an attribute use (cvc-au).
	useOwner
	// elementOwner is an element declaration (cvc-elt clause 5.2.2.2.2).
	elementOwner
)

// component names o's component, as an error and a doc comment name it.
func (o constraintOwner) component() string {
	switch o {
	case declarationOwner:
		return "attribute declaration"
	case useOwner:
		return "attribute use"
	case elementOwner:
		return "element declaration"
	}
	return ""
}

// facet names o's fixed {value constraint}, as a header names what a stage tests.
func (o constraintOwner) facet() string { return o.component() + fixedKind }

// charge renders the declaration of the constant of the rule that reads o's fixed
// {value constraint}, and the statement that returns result, a Go expression, and
// an error charging that rule, quoting subject.
func (o constraintOwner) charge(result, subject string) (declared, returned string) {
	var constant, title, section, rule, cited string
	switch o {
	case declarationOwner:
		constant, title, section, rule, cited = "ruleAttribute", "Attribute Locally Valid", "3.2.4.1", "cvc-attribute", "cvc-attribute clause 4"
	case useOwner:
		constant, title, section, rule, cited = "ruleAttributeUse", "Attribute Locally Valid (Use)", "3.5.4", "cvc-au", "cvc-au"
	case elementOwner:
		constant, title, section, rule, cited = "ruleElement", "Element Locally Valid (Element)", "3.3.4.3", "cvc-elt", "cvc-elt clause 5.2.2.2.2"
	}
	message := fmt.Sprintf("%%q is not equal to the {value} of its %s's fixed {value constraint}, but %s requires it to be equal or identical to that value", o.component(), cited)
	declared = fmt.Sprintf("\t// %s is %s (Structures §%s).\n\tconst %[1]s xsderr.Rule = %[4]q\n", constant, title, section, rule)
	return declared, fmt.Sprintf("\treturn %s, xsderr.New(%s, xsderr.Loc{}, %q, %s)\n", result, constant, message, subject)
}

// fixedValue is the {value} of the fixed {value constraint} of owner, folded to
// canonical as fixedChain folds it, or, over a union, foldUnionValue. A stage
// of it follows every other stage of its chain and names nothing of the type's
// own, so a chain can hold it after an enumeration of its type's and no
// function rendered for one is another's.
type fixedValue struct {
	canonical string
	owner     constraintOwner
}

func (v fixedValue) forms() []string { return []string{v.canonical} }

// stage declares its own rule constant, as enumerationStage's stage does,
// under another name, so one function may hold both.
func (v fixedValue) stage(fails, subject string) string {
	declared, returned := v.owner.charge("zero", subject)
	return fmt.Sprintf("%s\tif %s {\n\t%s\t}\n", declared, fails, returned)
}

func (fixedValue) imports() []string { return []string{xsderrPath} }

// fixedKind ends the facet a constraintOwner's, a fixedValue's or a fixedLiteral's
// stage answers, no kind of facet: facetsAlone sets it apart from the facets of a
// type.
const fixedKind = "'s fixed {value constraint}"

func (v fixedValue) facet() string { return v.owner.facet() }

func (v fixedValue) holds(of string) string {
	return "the {value} of an " + v.facet() + of + ", its canonical form"
}

// fixedLiteral is the {lexical form} of the fixed {value constraint} of owner
// over a special type, whose lexical mapping is no function (Datatypes
// §3.2.1.2, §3.2.2.2): a value byte-identical to it is identical to the {value},
// and any other, which value.ConstraintMatches may find the same value, as "01"
// of "1", its stage leaves undecided and charges no rule.
type fixedLiteral struct {
	lexical string
	owner   constraintOwner
}

func (l fixedLiteral) forms() []string { return []string{l.lexical} }

func (l fixedLiteral) stage(fails, _ string) string {
	return fmt.Sprintf("%s\tif %s {\n\t\treturn zero, errUndecided\n\t}\n", indented(commentLines(fmt.Sprintf("A value other than the {lexical form} of the %s%s may be the same value of a special type (Datatypes §3.2.1.2, §3.2.2.2), which codec.Decode decides.", l.owner.component(), fixedKind))), fails)
}

func (fixedLiteral) imports() []string { return nil }

func (l fixedLiteral) facet() string { return l.owner.facet() }

func (l fixedLiteral) holds(of string) string {
	return "the {lexical form} of an " + l.facet() + of
}

// stringEnumeration is the enumeration stage of a string chain, which compares
// v with each of members by == as the package doc's "# The Emitter seam"
// states.
type stringEnumeration struct {
	members comparands
}

// stringStage renders e's stage, members' own, which v fails where it equals
// none of them, each written as a Go string literal, and members' imports.
func (e stringEnumeration) stringStage() (test string, imports []string) {
	forms := e.members.forms()
	tests := make([]string, len(forms))
	for i, m := range forms {
		tests[i] = fmt.Sprintf("v != %q", m)
	}
	return e.members.stage(conjunction(tests), "v"), e.members.imports()
}

func (e stringEnumeration) facet() string { return e.members.facet() }

// boolStages is the one stage a bool chain can have after the Emitter's
// function, the test of the bool it returned against fixed, whose canonical
// form is true or false. No facet of a type over bool is one (patternsAlone).
// Only withFixed constructs one.
type boolStages struct {
	fixed fixedValue
}

func (boolStages) isChainStages() {}

// stage renders s's stage, fixed's own, on v, the bool.
func (s boolStages) stage() string {
	fails := "!v"
	if s.fixed.canonical == "false" {
		fails = "v"
	}
	return s.fixed.stage(fails, "normalized")
}

// integerStages is xs:integer's pattern stage and the value stages
// integerStagesOf admits, then the one withEnumeration gives, in the order
// stagesSource renders them around its leafStages' other pattern stages and
// the Emitter's function.
type integerStages struct {
	// pattern is the RE2 source of xs:integer's pattern.
	pattern string
	// stages are the value stages integerStagesOf admits, in {facets} order
	// but for its integerAssertions, which follow the others in {value}
	// order, then withEnumeration's one, where it gives one.
	stages []valueStage
}

func (integerStages) isChainStages() {}

// decimalStages is the value stages decimalStagesOf admits, which follow the
// Emitter's function. Only facetStages and withEnumeration construct one, so
// stages is never empty.
type decimalStages struct {
	// stages are the value stages decimalStagesOf admits, in {facets} order,
	// then withEnumeration's one, where it gives one.
	stages []valueStage
}

func (decimalStages) isChainStages() {}

// temporalStages is the bound, enumeration, explicitTimezone and assertion
// stages temporalFacets admits for a date or time datatype struct, which follow
// the Emitter's function, each comparing the value it returned with one bound's
// {value} or with an enumeration's members in the order of Datatypes §D.2.1,
// testing its timezoneOffset, or evaluating a {test} over it, as the package
// doc's "# The Emitter seam" states. Only facetStages and withEnumeration
// construct one, so stages is never empty.
type temporalStages struct {
	// stages are the stages temporalFacets admits, in {facets} order but
	// for its dateAssertions, which follow the others in {value} order, then
	// withEnumeration's one, where it gives one.
	stages []temporalStage
}

func (temporalStages) isChainStages() {}

// stampStages is the chain of a type over xs:dateTimeStamp's datatype struct,
// whose leaf's target is xs:dateTime's unnamed struct, fastTarget's for
// AtomicDateTimeStamp: after the Emitter's function, a stage charging
// cvc-explicitTimezone-valid to a value with no timezoneOffset, then its bound
// and enumeration stages, and then that value's fields as xs:dateTimeStamp's
// unnamed struct, result's, as the package doc's "# The Emitter seam" states.
// Its timezone stage is in no field: the type's explicitTimezone is required,
// the {value} timezone-valid-restriction fixes for every type over
// xs:dateTimeStamp. Only facetStages, for every type over xs:dateTimeStamp it
// admits, aloneStages and withEnumeration construct one, so stages may be
// empty.
type stampStages struct {
	// stages are the stages temporalFacets admits, in {facets} order, then
	// withEnumeration's one, where it gives one, each comparing the value the
	// Emitter's function returned as a temporalStages' stage does, none of
	// them a timezoneStage or a dateAssertion, which temporalFacets appends
	// for no type over xs:dateTimeStamp.
	stages []temporalStage
}

func (stampStages) isChainStages() {}

// durationStages is the bound and enumeration stages boundedStagesOf admits
// for xs:duration's, xs:dayTimeDuration's or xs:yearMonthDuration's datatype
// struct, which follow the Emitter's function, each comparing the value it
// returned with one bound's {value} in the order of Datatypes §3.3.6.1 or
// with an enumeration's members by identity, as the package doc's "# The
// Emitter seam" states. Only facetStages and withEnumeration construct one,
// so stages is never empty.
type durationStages struct {
	// stages are the stages boundedStagesOf admits, in {facets} order, then
	// withEnumeration's one, where it gives one.
	stages []durationStage
}

func (durationStages) isChainStages() {}

// binaryStages is the length and enumeration stages binaryStagesOf admits for
// a type over []byte, xs:hexBinary's or xs:base64Binary's, which follow the
// Emitter's function, each testing the octets it returned. Only facetStages
// and withEnumeration construct one, so stages is never empty.
type binaryStages struct {
	// stages are the stages binaryStagesOf admits, in {facets} order, then
	// withEnumeration's one, where it gives one.
	stages []binaryStage
}

func (binaryStages) isChainStages() {}

// floatStages is the bound and enumeration stages boundedStagesOf admits for a
// type over float32 or float64, xs:float's or xs:double's, which follow the
// Emitter's function, each testing the value it returned in the float value
// space, as the package doc's "# The Emitter seam" states. Only facetStages
// and withEnumeration construct one, so stages is never empty.
type floatStages struct {
	// stages are the stages boundedStagesOf admits, in {facets} order, then
	// withEnumeration's one, where it gives one.
	stages []floatStage
}

func (floatStages) isChainStages() {}

// qnameStages is the enumeration stage qnameFacets admits for a type over
// xs:QName's datatype struct, which xs:NOTATION shares, which follows the
// Emitter's function: members are the expanded names its {value}'s members
// resolve to, in order, as foldMembers folds them with nameMember, each under
// its value.MemberContext, which its stage compares the value that function
// returned with by == as the package doc's "# The Emitter seam" states. Only qnameFacets
// constructs one, for a type with an enumeration facet; it is the stage
// however many members it holds, none among them, under which every value
// fails it, as codec's runtime path fails it.
type qnameStages struct {
	members []xsd.QName
}

func (qnameStages) isChainStages() {}

// precisionDecimalStages is the chain of every type over xs:precisionDecimal,
// whose leaf's target is goshape.PrecisionDecimalTarget's struct, which no type
// xsd_gen.go declares converts from: after the Emitter's function, the stages
// precisionDecimalStagesOf admits, each testing the value it returned, that
// struct, and then that value as the package's PrecisionDecimal, by the
// precisionDecimalOf precisionDecimalNames.source renders, or, where the
// function the chain is the body of returns the struct, itself, as the package
// doc's "# The Emitter seam" states. Only facetStages, for every type over
// xs:precisionDecimal it admits, aloneStages and withEnumeration construct one,
// so stages may be empty.
type precisionDecimalStages struct {
	// stages are the stages precisionDecimalStagesOf admits, in {facets}
	// order, then withEnumeration's one, where it gives one.
	stages []precisionDecimalStage
}

func (precisionDecimalStages) isChainStages() {}

// precisionDecimalTargetName names goshape.PrecisionDecimalTarget's struct in
// a rendered doc comment, as the package doc's "# The Emitter seam" names it.
const precisionDecimalTargetName = "xs:precisionDecimal's unnamed struct"

// source renders precisionDecimalOf, the one helper by which each chain of
// precisionDecimalStages converts the Emitter's value, of
// goshape.PrecisionDecimalTarget's struct, to the arm of n's PrecisionDecimal
// the package doc's "# The Emitter seam" gives each of its four cases.
func (n precisionDecimalNames) source() string {
	doc := commentLines("precisionDecimalOf returns v, a value an Emitter's function maps a lexical of xs:precisionDecimal to, as a " + n.wrapper + ", its arm the one package github.com/kud360/goxsd8/codegen's doc states under \"The Emitter seam\".")
	return "\n" + doc + fmt.Sprintf(`func precisionDecimalOf(v %[1]s) %[2]s {
	switch {
	case v.Signed == nil:
		return %[2]s{Value: %[3]s{}}
	case v.Signed.Finite != nil:
		return %[2]s{Value: %[4]s{Coefficient: v.Signed.Finite.Coefficient, Scale: v.Signed.Finite.Scale, Negative: v.Signed.Negative}}
	case v.Signed.Negative:
		return %[2]s{Value: %[5]s{}}
	default:
		return %[2]s{Value: %[6]s{}}
	}
}
`, goSource(goshape.PrecisionDecimalTarget()), n.wrapper, n.notANumber, n.numerical, n.negativeInfinity, n.positiveInfinity)
}

// stage renders s's stage: v, the expanded name the Emitter's function
// returned, fails it unless its Space and Local are those of some member,
// each written as a Go string literal, and the error it returns quotes the
// normalized lexical.
func (s qnameStages) stage() string {
	tests := make([]string, len(s.members))
	for i, m := range s.members {
		tests[i] = fmt.Sprintf("(v.Space != %q || v.Local != %q)", m.Space, m.Local)
	}
	return enumerationStage(conjunction(tests), "normalized")
}

// binaryStage is one stage of a binaryStages: an octetLimit or a
// mappedEnumeration.
type binaryStage interface {
	mappedStage
	isBinaryStage()
}

func (octetLimit) isBinaryStage()        {}
func (mappedEnumeration) isBinaryStage() {}

// floatStage is one stage of a floatStages: a floatBound or a
// mappedEnumeration.
type floatStage interface {
	mappedStage
	isFloatStage()
}

func (floatBound) isFloatStage()        {}
func (mappedEnumeration) isFloatStage() {}

// temporalStage is one stage of a temporalStages or a stampStages: an
// instantBound, an instantEnumeration or, of a temporalStages only, a
// timezoneStage or, over xs:date's datatype struct, a dateAssertion.
type temporalStage interface {
	mappedStage
	isTemporalStage()
	// timed reports whether the stage reads at, the timeline of v, which
	// the chain then computes ahead of its stages.
	timed() bool
}

func (instantBound) isTemporalStage()       {}
func (instantEnumeration) isTemporalStage() {}
func (timezoneStage) isTemporalStage()      {}
func (dateAssertion) isTemporalStage()      {}

func (instantBound) timed() bool       { return true }
func (instantEnumeration) timed() bool { return true }
func (timezoneStage) timed() bool      { return false }
func (a dateAssertion) timed() bool    { return len(a.days) > 0 }

// durationStage is one stage of a durationStages: a durationBound or a
// mappedEnumeration.
type durationStage interface {
	mappedStage
	isDurationStage()
}

func (durationBound) isDurationStage()     {}
func (mappedEnumeration) isDurationStage() {}

// precisionDecimalStage is one stage of a precisionDecimalStages: a
// precisionDecimalBound, a mappedEnumeration, a coefficientLimit or a
// scaleLimit.
type precisionDecimalStage interface {
	mappedStage
	isPrecisionDecimalStage()
}

func (precisionDecimalBound) isPrecisionDecimalStage() {}
func (mappedEnumeration) isPrecisionDecimalStage()     {}
func (coefficientLimit) isPrecisionDecimalStage()      {}
func (scaleLimit) isPrecisionDecimalStage()            {}

// stagesOf returns stages, a binary, float, temporal, stamp, duration or precisionDecimal chain's, as the mappedStages
// renderFast's mapped renders the variables of.
func stagesOf[S mappedStage](stages []S) []mappedStage {
	out := make([]mappedStage, len(stages))
	for i, ms := range stages {
		out[i] = ms
	}
	return out
}

// mappedStage is one stage a binary, float, temporal, stamp, duration or
// precisionDecimal chain runs on v, the value the Emitter's function returned, at its
// {facets} position among the others, a dateAssertion after them all and a
// fixedValue's last: an octetLimit, a floatBound, a mappedEnumeration, an
// instantBound, an instantEnumeration, a timezoneStage, a dateAssertion, a
// durationBound, a precisionDecimalBound, a coefficientLimit or a scaleLimit. It is a
// capability, not a sum: chain renders every one alike.
type mappedStage interface {
	// variable renders the initializer of the package-level variable the
	// stage reads, which maps canonical forms by parse, the chain's Emitter
	// function returning target, at package initialization, "" where the
	// stage reads none; candidate, the name chain allocates the variable
	// from; and holds, what its doc comment says it holds.
	variable(parse string, target reflect.Type) (initializer, candidate, holds string)
	// mappedStage renders the stage, test, which returns the zero value and
	// an error charging the rule of what it tests, quoting the normalized lexical,
	// where v, of target, fails it, name being the variable chain named for
	// variable's initializer, and the import paths test uses.
	mappedStage(name string, target reflect.Type) (test string, imports []string)
	// facet names the kind of facet the stage tests, or its comparands'
	// facet, as a doc comment names it.
	facet() string
}

// octetLimit is the stage of a binary type's length, minLength or maxLength
// facet, which measures v in octets (cvc-length-valid, cvc-minLength-valid
// and cvc-maxLength-valid, clause 1.2 each).
type octetLimit struct {
	lengthLimit
}

// variable is "": l's stage reads no variable.
func (octetLimit) variable(string, reflect.Type) (initializer, candidate, holds string) {
	return "", "", ""
}

// mappedStage renders l's stage, which returns the zero value and an error
// charging l's rule where the count of v's octets fails it.
func (l octetLimit) mappedStage(string, reflect.Type) (test string, imports []string) {
	message := fmt.Sprintf("%%q holds %%d octets, but %s clause 1.2 requires %s %d", l.rule, l.requirement, l.limit)
	test = fmt.Sprintf("\t// %s is %s (Datatypes §%s).\n\tconst %[1]s xsderr.Rule = %[4]q\n\tif n := len(v); n %[5]s %[6]d {\n\t\treturn zero, xsderr.New(%[1]s, xsderr.Loc{}, %[7]q, normalized, n)\n\t}\n", l.constant, l.title, l.section, l.rule, l.fails, l.limit, message)
	return test, []string{xsderrPath}
}

// floatBound is the stage of a float type's minInclusive, minExclusive,
// maxInclusive or maxExclusive facet, its {value} folded to a canonical form
// the governing mapping's Parse accepts, which chain maps by the Emitter's
// function at package initialization and its stage compares v with in the
// float value space, as the package doc's "# The Emitter seam" states.
type floatBound struct {
	bound
}

// variable renders the initializer of bd's {value}, its canonical form
// mapped by parse. Its panic is reached only by a backend that breaks the
// value.Mapping or value.Emitter contract: boundedStagesOf admits the form
// only where the governing mapping parse was written for accepts it and its
// Canonical renders the value with a nil error, and value.Emitter's doc
// makes the function reject only a lexical that Parse rejects.
func (bd floatBound) variable(parse string, target reflect.Type) (initializer, candidate, holds string) {
	return bd.mapped(parse, target), "bound", "the {value} of a bound facet, its canonical form"
}

// mappedStage renders bd's stage: where v does not stand in bd's relation to
// the variable name, Go's order operator passing gives, it returns the zero
// value and an error charging the rule codec charges. Go's comparison is
// false where either side is a NaN, so a NaN value, and every value against
// a NaN {value}, fails the bound, and -0 compares equal to 0.
func (bd floatBound) mappedStage(name string, _ reflect.Type) (test string, imports []string) {
	rule, violated, _ := bd.rule("")
	return fmt.Sprintf("\tif !(v %s %s) {\n\t\treturn zero, xsderr.New(%s, xsderr.Loc{}, %q, normalized)\n\t}\n", bd.passing(), name, rule, violated), []string{xsderrPath}
}

// instantBound is the stage of a date or time type's minInclusive,
// minExclusive, maxInclusive or maxExclusive facet, its {value} folded to a
// canonical form the governing mapping's Parse accepts, which chain maps by
// the Emitter's function at package initialization to the temporalValue its
// stage compares at, the timeline of v, with, in the order of Datatypes
// §D.2.1, as the package doc's "# The Emitter seam" states.
type instantBound struct {
	bound
}

// variable renders the initializer of bd's {value}, its canonical form
// mapped by parse to a temporalValue. Its panic is reached only by a backend
// that breaks the value.Mapping or value.Emitter contract: temporalFacets
// admits the form only where the governing mapping parse was written for
// accepts it and its Canonical renders the value with a nil error, and
// value.Emitter's doc binds the function to codec's conversion of that value,
// which reads the canonical form Canonical rendered, a form of the type's
// lexical grammar denoting a value of its value space, which codec's
// convertTemporal rejects only outside that grammar or that space.
func (bd instantBound) variable(parse string, target reflect.Type) (initializer, candidate, holds string) {
	initializer = fmt.Sprintf("func() temporalValue {\n\tv, err := %s([]byte(%q))\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\treturn temporalValue{%s, v.TimezoneOffset != nil}\n}()", parse, bd.canonical, instantCall(target, "v"))
	return initializer, "bound", "the {value} of a bound facet of a date or time type, its canonical form"
}

// mappedStage renders bd's stage: the fast file's compareInstant of at, the
// timeline of v, with that of the temporalValue variable name, which returns
// the zero value and an error charging the rule codec charges where v is
// incomparable with bd's {value} or where its order fails bd, each with a
// message of its own, as codec's runtime path gives them.
func (bd instantBound) mappedStage(name string, _ reflect.Type) (test string, imports []string) {
	rule, violated, incomparable := bd.rule("one of the two carrying a timezoneOffset and the other none")
	return fmt.Sprintf("\tswitch order, ok := compareInstant(at, %[1]s.at, v.TimezoneOffset != nil, %[1]s.zoned); {\n\tcase !ok:\n\t\treturn zero, xsderr.New(%[2]s, xsderr.Loc{}, %[3]q, normalized)\n\tcase order %[4]s 0:\n\t\treturn zero, xsderr.New(%[2]s, xsderr.Loc{}, %[5]q, normalized)\n\t}\n", name, rule, incomparable, bd.failing(), violated), []string{xsderrPath}
}

// durationBound is the stage of a minInclusive, minExclusive, maxInclusive or
// maxExclusive facet of a type over xs:duration's, xs:dayTimeDuration's or
// xs:yearMonthDuration's datatype struct, its {value} folded to a canonical
// form the governing mapping's Parse accepts, which chain maps by the
// Emitter's function at package initialization and its stage compares v with
// in the order of Datatypes §3.3.6.1, as the package doc's "# The Emitter
// seam" states.
type durationBound struct {
	bound
}

// variable renders the initializer of bd's {value}, its canonical form
// mapped by parse to a value of target. Its panic is reached only by a
// backend that breaks the value.Mapping or value.Emitter contract, as
// floatBound's variable states of its own.
func (bd durationBound) variable(parse string, target reflect.Type) (initializer, candidate, holds string) {
	return bd.mapped(parse, target), "bound", "the {value} of a bound facet of a duration type, its canonical form"
}

// mappedStage renders bd's stage, which returns the zero value and an error
// charging the rule codec charges, as the package doc's "# The Emitter seam"
// states of a duration's bound: where partlyOrdered holds of target, where the
// fast file's compareDuration finds v incomparable with the variable name or
// their order fails bd, failing's operator against 0, each with a message of
// its own; and otherwise where the Cmp of target's one field fails bd so, no
// two values of target being incomparable.
func (bd durationBound) mappedStage(name string, target reflect.Type) (test string, imports []string) {
	if !partlyOrdered(target) {
		rule, violated, _ := bd.rule("")
		fails := strings.Join(durationCmps(target, "v", name, bd.failing()+" 0"), "")
		return fmt.Sprintf("\tif %s {\n\t\treturn zero, xsderr.New(%s, xsderr.Loc{}, %q, normalized)\n\t}\n", fails, rule, violated), []string{xsderrPath}
	}
	rule, violated, incomparable := bd.rule("adding each to the four reference dateTimes of xs:duration's order not ordering the two alike, or ordering them equal where they are not identical")
	return fmt.Sprintf("\tswitch order, ok := compareDuration(&v.Months, &v.Seconds, &%[1]s.Months, &%[1]s.Seconds); {\n\tcase !ok:\n\t\treturn zero, xsderr.New(%[2]s, xsderr.Loc{}, %[3]q, normalized)\n\tcase order %[4]s 0:\n\t\treturn zero, xsderr.New(%[2]s, xsderr.Loc{}, %[5]q, normalized)\n\t}\n", name, rule, incomparable, bd.failing(), violated), []string{xsderrPath}
}

// precisionDecimalBound is the stage of a minInclusive, minExclusive,
// maxInclusive or maxExclusive facet of a type over xs:precisionDecimal, its
// {value} folded to a canonical form the governing mapping's Parse accepts,
// which chain maps by the Emitter's function at package initialization and its
// stage compares v with in the order of xsd-precisionDecimal §3.1, as the
// package doc's "# The Emitter seam" states.
type precisionDecimalBound struct {
	bound
}

// variable renders the initializer of bd's {value}, its canonical form
// mapped by parse to a value of target. Its panic is reached only by a
// backend that breaks the value.Mapping or value.Emitter contract, as
// floatBound's variable states of its own.
func (bd precisionDecimalBound) variable(parse string, target reflect.Type) (initializer, candidate, holds string) {
	return bd.mapped(parse, target), "bound", "the {value} of a bound facet of a precisionDecimal type, its canonical form"
}

// mappedStage renders bd's stage: the fast file's comparePrecisionDecimal of v
// with the variable name, which returns the zero value and an error charging
// the rule codec charges where v is incomparable with bd's {value} or where its
// order fails bd, failing's operator against 0, each with a message of its own.
func (bd precisionDecimalBound) mappedStage(name string, _ reflect.Type) (test string, imports []string) {
	rule, violated, incomparable := bd.rule("one of the two being NaN, which has no order with any value, itself included")
	return fmt.Sprintf("\tswitch order, ok := comparePrecisionDecimal(v, %[1]s); {\n\tcase !ok:\n\t\treturn zero, xsderr.New(%[2]s, xsderr.Loc{}, %[3]q, normalized)\n\tcase order %[4]s 0:\n\t\treturn zero, xsderr.New(%[2]s, xsderr.Loc{}, %[5]q, normalized)\n\t}\n", name, rule, incomparable, bd.failing(), violated), []string{xsderrPath}
}

// instantEnumeration is the enumeration stage of a date or time type's chain:
// members are canonical forms the governing mapping's Parse accepts, which
// chain maps by the Emitter's function at package initialization to the
// temporalValue its stage compares at, the timeline of v, with, as the
// package doc's "# The Emitter seam" states.
type instantEnumeration struct {
	members comparands
}

// variable renders the initializer of e's members, each member's canonical
// form mapped by parse to a temporalValue. Its panic is reached only by a
// backend that breaks the value.Mapping or value.Emitter contract, as
// instantBound's variable states of a bound's.
func (e instantEnumeration) variable(parse string, target reflect.Type) (initializer, candidate, holds string) {
	mapped := fmt.Sprintf("temporalValue{%s, v.TimezoneOffset != nil}", instantCall(target, "v"))
	return mappedForms("temporalValue", parse, mapped, e.members.forms()), "members", e.members.holds(" of a date or time type")
}

// mappedStage renders e's stage, members' own, which v fails where it equals
// none of the members the variable name holds: where compareInstant of at
// with no member's timeline answers order 0 with ok true, so a value
// incomparable with a member, one of the two carrying a timezoneOffset and
// the other none, is not equal to it (Datatypes §D.2.1).
func (e instantEnumeration) mappedStage(name string, _ reflect.Type) (test string, imports []string) {
	fails := fmt.Sprintf("!slices.ContainsFunc(%s, func(m temporalValue) bool { order, ok := compareInstant(at, m.at, v.TimezoneOffset != nil, m.zoned); return ok && order == 0 })", name)
	return e.members.stage(fails, "normalized"), append(e.members.imports(), "slices")
}

func (e instantEnumeration) facet() string { return e.members.facet() }

// timezoneStage is the stage of a date or time type's explicitTimezone facet
// whose {value} is required or prohibited, which tests whether v has a
// timezoneOffset at all, a present 0 counting as one (Datatypes §D.2.1), at
// its {facets} position, as the package doc's "# The Emitter seam" states:
// prohibited is true for prohibited and false for required. No explicitTimezone
// optional has one, since it fails no value.
type timezoneStage struct {
	prohibited bool
}

// variable is "": z's stage reads no variable.
func (timezoneStage) variable(string, reflect.Type) (initializer, candidate, holds string) {
	return "", "", ""
}

// mappedStage renders z's stage, which returns the zero value and an error
// charging cvc-explicitTimezone-valid where v has no timezoneOffset under
// required (clause 1) or has one under prohibited (clause 2).
func (z timezoneStage) mappedStage(string, reflect.Type) (test string, imports []string) {
	fails, message := "==", "%q has no timezoneOffset, but cvc-explicitTimezone-valid clause 1 requires one, its type's explicitTimezone being required"
	if z.prohibited {
		fails, message = "!=", "%q has a timezoneOffset, but cvc-explicitTimezone-valid clause 2 requires none, its type's explicitTimezone being prohibited"
	}
	test = fmt.Sprintf("\t// ruleExplicitTimezoneValid is explicitTimezone Valid (Datatypes §4.3.14.3).\n\tconst ruleExplicitTimezoneValid xsderr.Rule = \"cvc-explicitTimezone-valid\"\n\tif v.TimezoneOffset %s nil {\n\t\treturn zero, xsderr.New(ruleExplicitTimezoneValid, xsderr.Loc{}, %q, normalized)\n\t}\n", fails, message)
	return test, []string{xsderrPath}
}

func (timezoneStage) facet() string { return "explicitTimezone" }

// mappedEnumeration is the enumeration stage of a binary, float, duration or
// precisionDecimal type's chain: members are canonical forms the governing
// mapping's Parse accepts, which chain maps by the Emitter's function at package
// initialization and its stage compares v with as the package doc's "# The
// Emitter seam" states.
type mappedEnumeration struct {
	members comparands
}

// variable renders the initializer of e's members as values of target, each
// member's canonical form mapped by parse. Its panic is reached only by a
// backend that breaks the value.Mapping or value.Emitter contract:
// binaryStagesOf, boundedStagesOf and precisionDecimalStagesOf admit each form
// only where the governing mapping parse was written for accepts it and its
// Canonical renders the value with a nil error, and value.Emitter's doc makes
// the function reject only a lexical that Parse rejects.
func (e mappedEnumeration) variable(parse string, target reflect.Type) (initializer, candidate, holds string) {
	return mappedForms(goSource(target), parse, "v", e.members.forms()), "members", e.members.holds("")
}

// mappedForms renders the initializer of a slice of element, a Go type, one per
// form of forms: the expression mapped of v, the value parse maps the form to,
// panicking where parse refuses it.
func mappedForms(element, parse, mapped string, forms []string) string {
	members := make([]string, len(forms))
	for i, form := range forms {
		members[i] = fmt.Sprintf("member(%q)", form)
	}
	return fmt.Sprintf("func() []%s {\n\tmember := func(form string) %[1]s {\n\t\tv, err := %s([]byte(form))\n\t\tif err != nil {\n\t\t\tpanic(err)\n\t\t}\n\t\treturn %s\n\t}\n\treturn []%[1]s{%[4]s}\n}()", element, parse, mapped, strings.Join(members, ", "))
}

// mappedStage renders e's stage, members' own, which v fails where it matches
// none of the values the variable name holds: for target []byte, none whose
// octets bytes.Equal reports equal to v's, for a duration datatype struct,
// none each of whose durationFields Cmps 0 against v's, a duration matching
// only a member it is identical to, for goshape.PrecisionDecimalTarget's, none
// comparePrecisionDecimal orders equal to v or, v being NaN, none that is NaN,
// and for a float target, none v equals by == or, v being a NaN, none that is a
// NaN, a precisionDecimal and a float each matching a member it is equal or
// identical to.
func (e mappedEnumeration) mappedStage(name string, target reflect.Type) (test string, imports []string) {
	if target == reflect.TypeFor[[]byte]() {
		fails := fmt.Sprintf("!slices.ContainsFunc(%s, func(m []byte) bool { return bytes.Equal(v, m) })", name)
		return e.members.stage(fails, "normalized"), append(e.members.imports(), "bytes", "slices")
	}
	if durationStruct(target) {
		fails := fmt.Sprintf("!slices.ContainsFunc(%s, func(m %s) bool { return %s })", name, goSource(target), strings.Join(durationCmps(target, "v", "m", "== 0"), " && "))
		return e.members.stage(fails, "normalized"), append(e.members.imports(), "slices")
	}
	if target == goshape.PrecisionDecimalTarget() {
		fails := fmt.Sprintf("!slices.ContainsFunc(%s, func(m %s) bool {\n\t\torder, ok := comparePrecisionDecimal(v, m)\n\t\treturn ok && order == 0 || v.Signed == nil && m.Signed == nil\n\t})", name, goSource(target))
		return e.members.stage(fails, "normalized"), append(e.members.imports(), "slices")
	}
	fails := fmt.Sprintf("!slices.ContainsFunc(%s, func(m %s) bool { return v == m || v != v && m != m })", name, target)
	return e.members.stage(fails, "normalized"), append(e.members.imports(), "slices")
}

func (e mappedEnumeration) facet() string { return e.members.facet() }

// coefficientLimit is the stage of a totalDigits facet of a type over
// xs:precisionDecimal (cvc-totalDigits-valid, xsd-precisionDecimal §4.1.1),
// limit the one digitsOf reads. It is no digits, whose countDigits strips the
// trailing fractional zeros this count includes and whose stage reads the
// normalized lexical.
type coefficientLimit struct {
	limit int
}

// variable is "": l's stage reads no variable.
func (coefficientLimit) variable(string, reflect.Type) (initializer, candidate, holds string) {
	return "", "", ""
}

// mappedStage renders l's stage, which passes NaN, an infinity and a zero
// (clause 1) and returns the zero value and an error charging
// cvc-totalDigits-valid where v's coefficient has more digits than l's limit:
// clause 2's aP + 1 + log10(|nV|) div 1 is that count, whatever ·scale· is,
// since log10(|nV|) div 1 is it less aP + 1.
func (l coefficientLimit) mappedStage(string, reflect.Type) (test string, imports []string) {
	message := fmt.Sprintf("%%q has %%d total digits, more than the totalDigits facet's {value} %d, but cvc-totalDigits-valid clause 2 requires at most that many", l.limit)
	return fmt.Sprintf("\t// ruleTotalDigitsValid is totalDigits Valid (xsd-precisionDecimal §4.1.1).\n\tconst ruleTotalDigitsValid xsderr.Rule = \"cvc-totalDigits-valid\"\n\tif v.Signed != nil && v.Signed.Finite != nil && v.Signed.Finite.Coefficient.Sign() != 0 {\n\t\tif n := len(v.Signed.Finite.Coefficient.String()); n > %d {\n\t\t\treturn zero, xsderr.New(ruleTotalDigitsValid, xsderr.Loc{}, %q, normalized, n)\n\t\t}\n\t}\n", l.limit, message), []string{xsderrPath}
}

func (coefficientLimit) facet() string { return "totalDigits" }

// scaleLimit is the stage of a minScale or, where upper is true, a maxScale
// facet of a type over xs:precisionDecimal (cvc-minScale-valid,
// cvc-maxScale-valid), limit its {value}, an xs:integer of either sign and any
// magnitude, as big.Int's String spells it. Only scaleLimitOf constructs one.
type scaleLimit struct {
	upper bool
	limit string
}

// scaleLimitOf is the scaleLimit of f, a minScale or maxScale facet, and the
// zero Condition, or the Condition of the first failing test where its {value}
// is not one decimal integer: that declines the fast function, never fails
// Generate, since codec.Decode, not Generate, answers for the type.
func scaleLimitOf(f xsd.Facet) (scaleLimit, fastdecline.Condition) {
	values := f.Values()
	if len(values) != 1 {
		return scaleLimit{}, fastdecline.ScaleValues
	}
	limit, ok := new(big.Int).SetString(values[0], 10)
	if !ok {
		return scaleLimit{}, fastdecline.ScaleUnparsed
	}
	return scaleLimit{upper: f.Kind() == xsd.FacetMaxScale, limit: limit.String()}, 0
}

// variable is "": l's stage reads no variable.
func (scaleLimit) variable(string, reflect.Type) (initializer, candidate, holds string) {
	return "", "", ""
}

// mappedStage renders l's stage, which passes NaN and an infinity, whose
// ·scale· is absent (clause 2), and returns the zero value and an error
// charging l's rule where v's ·scale·, a zero's too, is beyond l's limit
// (clause 1), the two compared whole as integerOf's big.Int.
func (l scaleLimit) mappedStage(string, reflect.Type) (test string, imports []string) {
	constant, title, section, rule, fails, requirement := "ruleMinScaleValid", "minScale Valid", "4.3.3", "cvc-minScale-valid", "<", "at least"
	if l.upper {
		constant, title, section, rule, fails, requirement = "ruleMaxScaleValid", "maxScale Valid", "4.2.3", "cvc-maxScale-valid", ">", "at most"
	}
	message := fmt.Sprintf("%%q has scale %%s, but %s clause 1 requires %s %s, the {value} of its type's %s facet", rule, requirement, l.limit, l.facet())
	return fmt.Sprintf("\t// %[1]s is %[2]s (xsd-precisionDecimal §%[3]s).\n\tconst %[1]s xsderr.Rule = %[4]q\n\tif v.Signed != nil && v.Signed.Finite != nil && v.Signed.Finite.Scale.Cmp(integerOf(%[5]q)) %[6]s 0 {\n\t\treturn zero, xsderr.New(%[1]s, xsderr.Loc{}, %[7]q, normalized, v.Signed.Finite.Scale.String())\n\t}\n", constant, title, section, rule, l.limit, fails, message), []string{xsderrPath}
}

func (l scaleLimit) facet() string {
	if l.upper {
		return "maxScale"
	}
	return "minScale"
}

// valueStage is one stage an integer or decimal chain runs on the lexical the
// Emitter's function accepted, at the position the package doc's "# The
// Emitter seam" orders it at: a bound, an enumeration, a digits stage or, of an
// integer chain only, an integerAssertion.
type valueStage interface {
	// stage renders the stage, which tests the normalized lexical with the
	// helper of the fast file that helper names, compare being its chain's
	// comparison, compareInteger or compareDecimal, and returns the zero
	// value and an error charging the rule of what it tests where it fails.
	stage(compare string) string
	// helper names the helper the stage calls.
	helper() stageHelper
	// facet names what a doc comment says the stage tests a value against:
	// "bounds" for a bound, its members' facet for an enumeration,
	// "totalDigits" or "fractionDigits" for a digits stage, and
	// assertionsKind for an integerAssertion.
	facet() string
}

// stageHelper is which of the two helpers only value stages share a
// valueStage's stage calls.
type stageHelper uint8

const (
	// comparesHelper is its chain's comparison, compareInteger or
	// compareDecimal: a bound's and an enumeration's.
	comparesHelper stageHelper = iota + 1
	// countsHelper is countDigits: a digits stage's.
	countsHelper
	// neitherHelper is neither: an integerAssertion's, which computes over
	// big.Int.
	neitherHelper
)

// appendTest is the capability of a valueStage an Append function tests a
// value of a sized Go integer against before it writes a byte: a bound's and
// an enumeration's. A digits stage and an integerAssertion have none, so
// appendable declines a leaf that has either.
type appendTest interface {
	// fails renders the test that expr, a value of a sized Go integer, fails
	// the facet.
	fails(expr string) string
	// holds reports whether each canonical form of the facet is a value of
	// target, a sized Go integer, as fails needs of its literals.
	holds(target reflect.Type) bool
}

// digits is the stage of a totalDigits facet (cvc-totalDigits-valid) or, where
// fraction is true, of a fractionDigits facet (cvc-fractionDigits-valid) of an
// integer or decimal chain: the fast file's countDigits counts the normalized
// lexical, and the stage fails it where the count exceeds limit, the facet's
// {value}. Only digitsOf constructs one.
type digits struct {
	fraction bool
	limit    int
}

// digitsOf is the digits stage of f, a totalDigits or fractionDigits facet,
// and the zero Condition, or the Condition of the first failing test where its
// {value} is not one decimal integer from 0 to math.MaxInt32, which a rendered
// int constant holds on every GOARCH: that declines the fast function, never
// fails Generate, since codec.Decode, not Generate, answers for the type. Every
// totalDigits limit a finalized schema hands it is 1 or more, since
// xsd.SchemaBuilder.Finalize refuses a totalDigits {value} outside
// xs:positiveInteger (Datatypes §4.3.11.1), and under such a limit countDigits'
// count of 1 for zero and a count of 0 decide alike.
func digitsOf(f xsd.Facet) (digits, fastdecline.Condition) {
	values := f.Values()
	if len(values) != 1 {
		return digits{}, fastdecline.DigitsValues
	}
	fraction := f.Kind() == xsd.FacetFractionDigits
	limit, err := strconv.ParseInt(values[0], 10, 32)
	if err != nil {
		return digits{}, fastdecline.DigitsUnparsed
	}
	if limit < 0 {
		return digits{}, fastdecline.DigitsNegative
	}
	return digits{fraction: fraction, limit: int(limit)}, 0
}

// stage renders d's stage: countDigits of the normalized lexical, its total
// for a totalDigits facet and its fraction for a fractionDigits one, returning
// the zero value and an error charging cvc-totalDigits-valid or
// cvc-fractionDigits-valid where that count exceeds d's limit.
func (d digits) stage(string) string {
	count, rule, id, kind, noun := "n, _", "ruleTotalDigitsValid", "cvc-totalDigits-valid", xsd.FacetTotalDigits, "total"
	if d.fraction {
		count, rule, id, kind, noun = "_, n", "ruleFractionDigitsValid", "cvc-fractionDigits-valid", xsd.FacetFractionDigits, "fraction"
	}
	message := fmt.Sprintf("%%q has %%d %s digits, more than the %s facet's {value} %d, but %s requires at most that many", noun, kind, d.limit, id)
	return fmt.Sprintf("\tif %s := countDigits(normalized); n > %d {\n\t\treturn zero, xsderr.New(%s, xsderr.Loc{}, %q, normalized, n)\n\t}\n", count, d.limit, rule, message)
}

func (digits) helper() stageHelper { return countsHelper }

func (d digits) facet() string {
	if d.fraction {
		return "fractionDigits"
	}
	return "totalDigits"
}

// enumeration is the enumeration stage of an integer or decimal chain:
// members are canonical integers or canonical decimals.
type enumeration struct {
	members comparands
}

// stage renders e's stage, members' own: the normalized lexical fails it
// unless compare answers 0 for it and some member (Datatypes §2.2.2).
func (e enumeration) stage(compare string) string {
	forms := e.members.forms()
	tests := make([]string, len(forms))
	for i, m := range forms {
		tests[i] = fmt.Sprintf("%s(normalized, %q) != 0", compare, m)
	}
	return e.members.stage(conjunction(tests), "normalized")
}

// enumerationStage renders the stage of an enumeration facet of a chain, a
// facetMembers' or a qnameStages': where fails, the test that subject
// equals no member, holds, it returns the zero value and an error charging
// cvc-enumeration-valid that quotes subject. Its rule constant is declared in
// the stage, as an enumStage's test declares its own, so the one function that
// holds it declares it once.
func enumerationStage(fails, subject string) string {
	message := "%q is not equal to any member of its type's enumeration facet, but cvc-enumeration-valid requires it to be equal or identical to one"
	return fmt.Sprintf("\t// ruleEnumerationValid is enumeration Valid (Datatypes §4.3.5.4).\n\tconst ruleEnumerationValid xsderr.Rule = \"cvc-enumeration-valid\"\n\tif %s {\n\t\treturn zero, xsderr.New(ruleEnumerationValid, xsderr.Loc{}, %q, %s)\n\t}\n", fails, message, subject)
}

// fails renders the test that expr differs from every member, each written as
// its canonical integer, which no leading zero makes an octal literal.
func (e enumeration) fails(expr string) string {
	forms := e.members.forms()
	tests := make([]string, len(forms))
	for i, m := range forms {
		tests[i] = expr + " != " + m
	}
	return "(" + conjunction(tests) + ")"
}

// holds reports whether each member is a value of target.
func (e enumeration) holds(target reflect.Type) bool {
	return !slices.ContainsFunc(e.members.forms(), func(m string) bool { return !holds(target, m) })
}

func (enumeration) helper() stageHelper { return comparesHelper }

func (e enumeration) facet() string { return e.members.facet() }

// assertionsKind is the facet of an assertion stage, which testsAgainst states
// in a step of its own: the stages of an assertions facet follow every other
// facet's.
const assertionsKind = "assertions"

// assertionStage renders the stage of one Assertion of an assertions facet, its
// {test} test read as the conditions holds renders, each a Go expression, in
// order: where not all of them hold it returns the zero value and an error
// charging cvc-assertions-valid that quotes subject and test. Both are
// arguments of the error and no part of its format, which a '%' in test would
// break.
func assertionStage(test xsd.XPathExpression, holds []string, subject string) string {
	return fmt.Sprintf("\tif !(%s) {\n\t\treturn zero, xsderr.New(ruleAssertionsValid, xsderr.Loc{}, \"%%q fails the assertion whose {test} is %%q, but cvc-assertions-valid requires every {test} to evaluate to true\", %s, %q)\n\t}\n", conjunction(holds), subject, test.Expression())
}

// integerCondition renders c of the integer that x, a Go expression of type
// *big.Int, holds: xpath20.md's `mod`, whose result takes the dividend's sign,
// is big.Int's Rem.
func integerCondition(c xpath.IntegerCondition, x string) string {
	if m, ok := c.Modulus(); ok {
		x = fmt.Sprintf("new(big.Int).Rem(%s, integerOf(%q))", x, m.String())
	}
	return fmt.Sprintf("%s.Cmp(integerOf(%q)) %s 0", x, c.Operand().String(), c.Comparator())
}

// integerAssertion is the stage of one Assertion of an integer type's
// assertions facet, which decides its {test} over the integer the normalized
// lexical spells, never over v, which a value outside its Go type has not
// reached.
type integerAssertion struct {
	test       xsd.XPathExpression
	conditions []xpath.IntegerCondition
}

func (a integerAssertion) stage(string) string {
	holds := make([]string, len(a.conditions))
	for i, c := range a.conditions {
		holds[i] = integerCondition(c, "integerOf(string(normalized))")
	}
	return assertionStage(a.test, holds, "normalized")
}

func (integerAssertion) helper() stageHelper { return neitherHelper }

func (integerAssertion) facet() string { return assertionsKind }

// stringAssertion is the stage of one Assertion of a string type's assertions
// facet, which decides its {test} over v. xpath.StringCondition is a sealed sum,
// so the switches over it are STYLE T2's exception.
type stringAssertion struct {
	test       xsd.XPathExpression
	conditions []xpath.StringCondition
}

func (a stringAssertion) stringStage() (test string, imports []string) {
	holds := make([]string, len(a.conditions))
	imports = []string{xsderrPath}
	for i, c := range a.conditions {
		switch c := c.(type) {
		case xpath.LengthCondition:
			holds[i] = integerCondition(c.Of(), "big.NewInt(int64(utf8.RuneCountInString(v)))")
			imports = append(imports, "math/big", "unicode/utf8")
		case xpath.MatchCondition:
			holds[i] = fmt.Sprintf("strings.%s(v, %q)", c.Function(), c.Operand())
			if c.Negated() {
				holds[i] = "!" + holds[i]
			}
			imports = append(imports, "strings")
		case xpath.TextCondition:
			subject, operator := "v", "=="
			if c.Normalized() {
				subject = "string(collapseWhiteSpace([]byte(v)))"
			}
			if c.Negated() {
				operator = "!="
			}
			holds[i] = fmt.Sprintf("%s %s %q", subject, operator, c.Operand())
		}
	}
	return assertionStage(a.test, holds, "v"), imports
}

func (stringAssertion) facet() string { return assertionsKind }

// integral reports whether a's stage calls integerOf.
func (a stringAssertion) integral() bool {
	return slices.ContainsFunc(a.conditions, func(c xpath.StringCondition) bool {
		_, ok := c.(xpath.LengthCondition)
		return ok
	})
}

// collapses reports whether a's stage calls collapseWhiteSpace, whose collapse
// is fn:normalize-space's.
func (a stringAssertion) collapses() bool {
	return slices.ContainsFunc(a.conditions, func(c xpath.StringCondition) bool {
		text, ok := c.(xpath.TextCondition)
		return ok && text.Normalized()
	})
}

// dateAssertion is the stage of one Assertion of an xs:date type's assertions
// facet, which decides its {test} over v and, where it compares days, over at,
// the timeline of v, each by the order of the two timelines alone, an absent
// timezoneOffset being Z on both (package xpath's doc, "# Dynamic context"),
// and never by compareInstant, whose order leaves dates incomparable. Only
// dateAssertionOf constructs one. xpath.DateCondition is a sealed sum, so the
// switches over it are STYLE T2's exception.
type dateAssertion struct {
	test       xsd.XPathExpression
	conditions []xpath.DateCondition
	// days are the canonical forms of the constants of conditions'
	// xpath.DayConditions, in order, as dayForm folds them.
	days []string
}

// variable renders the initializer of the timelines of a.days, each form mapped
// by parse, "" where a has none. Its panic is reached only by a backend that
// breaks the value.Mapping or value.Emitter contract, as instantBound's
// variable states of a bound's.
func (a dateAssertion) variable(parse string, target reflect.Type) (initializer, candidate, holds string) {
	if len(a.days) == 0 {
		return "", "", ""
	}
	return mappedForms("*big.Rat", parse, instantCall(target, "v"), a.days), "days", "the timeline of each xs:date constant of an assertion's {test}, its canonical form"
}

func (a dateAssertion) mappedStage(name string, _ reflect.Type) (test string, imports []string) {
	holds := make([]string, len(a.conditions))
	day := 0
	for i, c := range a.conditions {
		switch c := c.(type) {
		case xpath.YearCondition:
			holds[i] = integerCondition(c.Of(), "(&v.Year)")
		case xpath.DayCondition:
			holds[i] = fmt.Sprintf("at.Cmp(%s[%d]) %s 0", name, day, c.Comparator())
			day++
		}
	}
	return assertionStage(a.test, holds, "normalized"), []string{xsderrPath}
}

func (dateAssertion) facet() string { return assertionsKind }

// integral reports whether a's stage calls integerOf: whether it has a
// condition that is no xpath.DayCondition.
func (a dateAssertion) integral() bool { return len(a.days) < len(a.conditions) }

// conjunction joins tests by &&, true where there is none.
func conjunction(tests []string) string {
	if len(tests) == 0 {
		return "true"
	}
	return strings.Join(tests, " && ")
}

// bound is one minInclusive, minExclusive, maxInclusive or maxExclusive
// facet, its {value} folded to the canonical form its stage compares with: an
// integer chain's or a decimal chain's stage compares a lexical with it, an
// instantBound's stage a value with the temporalValue it maps to, a
// floatBound's stage a value with the float it maps to, a durationBound's stage
// a value with the duration it maps to, and a precisionDecimalBound's stage a
// value with the precisionDecimal it maps to.
type bound struct {
	// upper is true for a maxInclusive or maxExclusive facet and false for a
	// minInclusive or minExclusive one.
	upper bool
	// strict is true for a minExclusive or maxExclusive facet, whose stage
	// rejects a value equal to canonical, and false for an inclusive one.
	strict    bool
	canonical string
}

// boundOf is the bound of a facet of kind, one of the four bound kinds, whose
// {value} folds to canonical.
func boundOf(kind xsd.FacetKind, canonical string) bound {
	return bound{
		upper:     kind == xsd.FacetMaxInclusive || kind == xsd.FacetMaxExclusive,
		strict:    kind == xsd.FacetMinExclusive || kind == xsd.FacetMaxExclusive,
		canonical: canonical,
	}
}

// failing is the Go order operator under which a value, or compareInteger's
// or compareDecimal's answer for its lexical, or compareInstant's order for
// its timeline, or compareDuration's or comparePrecisionDecimal's for a value,
// fails bd when it stands left of bd's canonical form, or of 0: < for
// minInclusive, <= for minExclusive, > for maxInclusive and >= for
// maxExclusive.
func (bd bound) failing() string {
	switch {
	case bd.upper && bd.strict:
		return ">="
	case bd.upper:
		return ">"
	case bd.strict:
		return "<="
	}
	return "<"
}

// passing is the Go order operator under which a value passes bd when it
// stands left of bd's {value}, failing's negation: failing's direction
// reversed and its '=' toggled, >= for minInclusive, > for minExclusive, <=
// for maxInclusive and < for maxExclusive. A floatBound's stage tests it,
// and not failing, which a NaN on either side would pass.
func (bd bound) passing() string {
	failing := bd.failing()
	reversed := ">"
	if failing[0] == '>' {
		reversed = "<"
	}
	if len(failing) == 1 {
		return reversed + "="
	}
	return reversed
}

// fails renders the test that expr fails bd: expr under the operator failing
// gives bd, so an exclusive bound's test fails its canonical form itself.
func (bd bound) fails(expr string) string {
	return expr + " " + bd.failing() + " " + bd.canonical
}

// holds reports whether bd's canonical form is a value of target.
func (bd bound) holds(target reflect.Type) bool {
	return holds(target, bd.canonical)
}

// mapped renders the expression mapping bd's canonical form by parse, the
// chain's Emitter function returning target, which panics where parse refuses
// it: a floatBound's, a durationBound's and a precisionDecimalBound's
// initializer.
func (bd bound) mapped(parse string, target reflect.Type) string {
	return mappedAtInit(bd.canonical, parse, target)
}

// mappedAtInit renders the expression mapping lexical by parse, an Emitter's
// function returning target, which panics where parse refuses it: the
// initializer of a package variable.
func mappedAtInit(lexical, parse string, target reflect.Type) string {
	return fmt.Sprintf("func() %s {\n\tv, err := %s([]byte(%q))\n\tif err != nil {\n\t\tpanic(err)\n\t}\n\treturn v\n}()", goSource(target), parse, lexical)
}

// mappedVariable is the doc comment, unwrapped, of the package variable name,
// which holds what holds says, mapped by parse.
func mappedVariable(name, holds, parse string) string {
	return fmt.Sprintf("%s is %s mapped by %s at package initialization.", name, holds, parse)
}

func (bound) helper() stageHelper { return comparesHelper }

func (bound) facet() string { return "bounds" }

// fastFunctions returns the fast function admitted gives each top-level
// element declaration of schema, in document order, the backend b supplying
// the governing mappings and base the directory each header renders its Loc
// against; raw, the names the walk claimed for the raw-content structs;
// mixedChild, the one it claimed for MixedChild, "" for none; precision, those
// it claimed for PrecisionDecimal's group; and declined, each declaration
// admitted declines, in the same order, with the Condition it declined on,
// which Generate discards and the hook init assigns returns. Its error is
// named's first decline or failure.
func fastFunctions(schema *xsd.Schema, b value.Backend, base string) (funcs []fastFunc, raw rawNames, mixedChild string, precision precisionDecimalNames, declined []fastdecline.Decline, err error) {
	e, declines, err := named(schema)
	if err != nil {
		return nil, rawNames{}, "", precisionDecimalNames{}, nil, err
	}
	if len(declines) > 0 {
		return nil, rawNames{}, "", precisionDecimalNames{}, nil, declines[0]
	}
	e.base = base
	e.admission, err = e.admissionOf(nil, b)
	if err != nil {
		return nil, rawNames{}, "", precisionDecimalNames{}, nil, err
	}
	// reached holds the Emitter functions the fast functions admitted so far
	// reach (entryContent.reached), one per literal.
	var reached []function
	for _, decl := range schema.Elements() {
		f, c, err := e.admitted(decl, b, &reached)
		if err != nil {
			return nil, rawNames{}, "", precisionDecimalNames{}, nil, err
		}
		if c != 0 {
			declined = append(declined, fastdecline.Decline{Element: decl.Name(), Condition: c})
			continue
		}
		funcs = append(funcs, f)
	}
	return funcs, e.raw, e.mixedChild, e.precisionDecimal, declined, nil
}

// init assigns fastdecline.Declines the declines fastFunctions returns for
// schema under b. base renders only the headers and Locs of the fast
// functions it admits, never a Condition, so the hook passes none.
func init() {
	fastdecline.Declines = func(schema *xsd.Schema, b value.Backend) ([]fastdecline.Decline, error) {
		_, _, _, _, declined, err := fastFunctions(schema, b, "")
		return declined, err
	}
}

// admitted returns the fast function fastFunction gives decl under b, the zero
// Condition, once each Emitter function that imports a path of a package name
// another path holds counts as one its Emitter does not emit, as the package
// doc's "# The Emitter seam" states; *reached holds the functions the fast
// functions admitted before decl reach, and admitted extends it by decl's. It
// asks fastFunction again, under admissionOf's admission withholding one
// more such function, what its Emitter emitting none leaves, until
// the fast function it gives reaches none, it gives none or the seam's bound
// on asking again is met, so each consequence is the one that function's
// Emitter answering ok false for it has (emittedLeaf): an Emit or EmitScoped
// function declines its leaf, and with it its declaration, its complex type,
// its wildcard match or its {attribute wildcard}'s declared match, whose name
// the DecodeN then leaves undecided, and an EmitAppend function withholds the
// AppendN that calls it. An Emitter returning the same literal on every call
// never meets that bound, since each answer reaches only functions the first
// reached less those withheld, but one returning a new literal on each call
// would otherwise be asked forever (TestEmitFastEmitterImportNamesBound). A
// decline is the Condition of the ask that returns: that ask's fastFunction
// decline, or AskBound where the bound is met.
func (e *emitter) admitted(decl xsd.ElementDeclaration, b value.Backend, reached *[]function) (fastFunc, fastdecline.Condition, error) {
	all := e.admission
	defer func() { e.admission = all }()
	first := -1
	for {
		f, c, err := e.fastFunction(decl, b)
		if first < 0 {
			// The first ask is under all, whose rawHold it may have built.
			all = e.admission
		}
		if err != nil {
			return fastFunc{}, 0, err
		}
		if c != 0 {
			return fastFunc{}, c, nil
		}
		fns := f.reached()
		if first < 0 {
			first = len(fns)
		}
		grown, clash, collides := admit(*reached, fns)
		if !collides {
			*reached = grown
			return f, 0, nil
		}
		if len(e.admission.withheld) > first {
			return fastFunc{}, fastdecline.AskBound, nil
		}
		e.admission, err = e.admissionOf(append(slices.Clone(e.admission.withheld), clash), b)
		if err != nil {
			return fastFunc{}, 0, err
		}
	}
}

// admit returns reached extended by each of fns whose literal no function
// before it holds, renderFast rendering a literal once, and collides false,
// where none of them imports a path that shares its package name
// (importName) with a different path it or a function before it, of reached
// or of fns, imports; and otherwise reached and the literal of the first
// that does, collides true.
func admit(reached, fns []function) (grown []function, clash string, collides bool) {
	grown = reached
	for _, fn := range fns {
		if slices.ContainsFunc(grown, func(r function) bool { return r.literal == fn.literal }) {
			continue
		}
		for j, path := range fn.imports {
			other := func(q string) bool { return q != path && importName(q) == importName(path) }
			if slices.ContainsFunc(fn.imports[:j], other) || slices.ContainsFunc(grown, func(r function) bool { return slices.ContainsFunc(r.imports, other) }) {
				return reached, fn.literal, true
			}
		}
		grown = append(grown, fn)
	}
	return grown, "", false
}

// importName returns the package name the package doc's "# The Emitter seam"
// reads from path, one foreignImport admits: its last element or, where that
// is v followed by digits, the element before it, as the package clauses of
// xsderr and of each standard-library package outside an internal or a vendor
// tree, which no other package may import, name it (TestImportName).
func importName(path string) string {
	elements := strings.Split(path, "/")
	last := elements[len(elements)-1]
	digits, versioned := strings.CutPrefix(last, "v")
	if versioned && digits != "" && strings.Trim(digits, "0123456789") == "" && len(elements) > 1 {
		return elements[len(elements)-2]
	}
	return last
}

// renderFast returns the source of the fast file of the package pkg holding funcs, or nil when it renders no function: for each, in order, the exported entry DecodeN, unless declared, the names of the package's declarations in xsd_gen.go, holds DecodeN or aliases,
// the names of those declarations it aliases from an earlier target's package, holds a name fastFunc.holders returns, a wildcardContent's and an anyTypeRoot's N and a nillable declaration's among them, since the raw-content structs, the Nillable or the MixedChild its
// DecodeN fills them with are that package's, then, for a simpleRoot, a listRoot or a unionRoot, the unexported decodeN, rendered either way, for a wildcardContent, or for an elementOnly, a choiceContent or a flattenedContent holding a wildcardChild at any depth,
// whose DecodeN is rendered, the decodeN of each of fastFunc.leafMatches', N the type the walk named for the match's declaration, each decodeN rendered once however many entries reach it, a root's own included, and, for a simpleRoot whose leaf appendable admits and
// carries an append function and whose declaration has a namespace name, or an elementOnly that appends admits, the exported entry AppendN, unless declared holds AppendN; each distinct function an Emitter writes for a leaf they call, its Emit, EmitScoped or
// EmitAppend function, once, as its own function; for each distinct nestedVariety of an elementOnly's, a choiceContent's or a flattenedContent's nestedChild whose DecodeN is rendered, its decode function, once, as its own function; for each distinct wildcardChild, a
// wildcardContent's match among them, each distinct nillableChild and each distinct tabledChild a rendered decode function holds, or a rendered DecodeN is of, its decode function, once, as its own function, and the test a wildcardChild's admits renders, each distinct
// one once, as its own function too; for each matchedDecl of a fast function whose DecodeN is rendered, its matchN, N the type the walk named for it, once, and, but for a withheld one, the decode function of its content as a nestedVariety's is; for each distinct
// unionLeaf of a unionChild or a unionMapping a rendered decode function holds, its decode function, once, as its own function; and, for each distinct leaf of an elementOnly's, a choiceContent's, a flattenedContent's, a nestedVariety's, a simpleContentRoot's or an
// emptyContent's member, a simpleContent's own among them, of a list's item or of a unionLeaf's variant that is not bare, and of each enumerationChain and each withFixed chain of such a variant, that a rendered decode function calls, its stages and that function,
// once, as its own staged function; for each distinct listLeaf of such a member, its function, once, as its own; each distinct pattern of a rendered chain or unionLeaf, once, as a variable of its own; and each distinct bound of a rendered chain's temporal, stamp,
// float, duration or precisionDecimal stages, and each distinct member list of its binary, float, temporal, stamp, duration or precisionDecimal stages, once, as a variable of its own, as each distinct numeral of a numberTest is. One allocator names the last nine
// kinds: it first reserves each simpleRoot's, listRoot's and unionRoot's decodeN, and each decodeN of fastFunc.leafMatches' of one whose DecodeN is rendered, then names a nestedVariety's decode function decodeT, T its type, a unionChild's or a unionMapping's decode
// function decodeI, I its sealed interface, an Emit or EmitScoped function parseN, an EmitAppend function canonicalN, a wildcardChild's name test admitsNF, its decode function, a staged function and a listLeaf's function decodeNF, the last's variables patternsS and
// enumerationS, decodeS its name, a nillableChild's decode function decodeNFNillable, a tabledChild's decodeNFSelected, the staged functions its {test}s call decodeNFTest and the variables of their numerals numberNFTest, a pattern variable patternN, a bound variable
// boundN and a member list variable membersN, of a simpleRoot's chain, or patternNF, boundNF and membersNF, of a staged function's, N the type of the first fast function or nestedVariety, or the sealed interface of the first unionLeaf's decode function, that calls
// it, XsiNil where isNilled calls it first, and F the field of the wildcardChild, of the nillableChild, whose own content's leaf's it is too, or of the tabledChild, none for a tableRoot's, whose soleType's child's it is too, a typeSum's each being named from its
// branch struct and that struct's field, or of the first member whose leaf it maps, a simpleContent's value field among them, none for isNilled's, or that field and Item where that is a list's item, Item alone of a listRoot's, but a unionLeaf's variant's staged
// function decodeV and its enumerationChain's and withFixed chain's decodeVEnumeration and decodeVFixed, V the variant's name, with patternV and membersVFixed, and so on, of their chains, and a unionRoot's own pattern variable patternN, and a unionChild's or a
// unionMapping's patternI, unless a function or variable of other source, or, for the decode function of a recursive nestedType, any at all, holds that name, in which case it appends the least integer from 2 that frees it. The helpers the rendered functions call
// follow: entrySource's where a DecodeN is rendered, appendSource's and escapeSource's where an AppendN is, nonCharSource's where an AppendN writes a leaf of target string, rootContent where a simpleRoot's, a listRoot's or a unionRoot's DecodeN is, whiteSpaceOnly
// where a wildcardContent's is or a rendered decode function reads the element-only content of an elementOnly, a choiceContent, a flattenedContent, a nestedContent, a nestedChoice or a nestedFlattened, nodeReader where a rendered function other than an entry DecodeN
// or rootContent reads an element's content, runReader where one reads the mixed content of one of these, its children held by mixedChild, the name the walk claimed for MixedChild, and raw's AnyChild, pointTo where a rendered decode function stores a pointed
// leafChild's value, but in mixed content, or a pointed attributeUse's, listLike where one stores a copied value, rawElement, formatted with raw, the names the walk claimed for the raw-content structs, where a wildcardContent's is, or the decode function of a
// wildcardChild with a leafMatch, rawContent or rawSkipped is rendered, rawContent, formatted by rawContentOf with raw and the hold of the first fast function that has one and whose DecodeN is rendered, its child's decode function decodeRawChild and its attributes'
// staged ones decodeRawAttribute, where a rendered decode function holds an anyTypeRoot, an anyTypeChild, a tabledChild's child among them, or a wildcardChild's laxWildcard or the names a wildcardChild's namedWildcard holds raw, rawSkipped, formatted by rawSkippedOf
// with raw, where one holds a wildcardChild's skipWildcard or calls holdMatch, holdMatch where one decides a wildcard's complexMatch, leafContent where one holds a wildcardChild with a leafMatch, characterContent where one does or holds a nillableChild whose content
// is a leafChild or a unionChild, or a tabledChild one of whose children is, attributeOf where one holds a tabledChild, each of hasAttribute, attributeIs, castOf, castFaults, castIs and castPairIs where a {test} of one calls it, handDown where handsDown answers for
// one's element, isNilled, calling nilTest, where one holds a nillableChild or the DecodeN of a nillable declaration is rendered, noContent where a nestedEmpty's or a nillableChild's decode function is, or the DecodeN of a nillable declaration of complex type,
// idTableSource's where a DecodeN fastFunc.tabled answers for is, precisionDecimalOf, rendered with precision, the names the walk claimed for PrecisionDecimal's group, where a rendered chain of precisionDecimal stages converts by it, which none does where declared
// holds no PrecisionDecimal, nextItem and countItems where a list's function is, the pattern rule where a rendered chain has integer stages or a rendered list's function, unionRoot or chain, or a rendered unionChild's or unionMapping's decode function, has patterns,
// integerPattern where a rendered chain has integer stages, the bound rules where an integer or decimal chain has a bound or an enumeration stage, or a float, temporal, stamp, duration or precisionDecimal chain a bound, compareInteger where an integer chain has one
// and compareDecimal where a decimal chain does, instant where a temporal or stamp chain has a stage that reads the timeline, a list a timed check (listCheck), a duration chain over xs:duration's datatype struct a bound, or a rendered stage of a unique, a key or a
// keyref a timelineKey, instantKey where such a stage has one, temporalValue and compareInstant where such a list or such a stage but a dateAssertion is, compareDuration where such a duration chain is, comparePrecisionDecimal where a precisionDecimal chain has a
// bound or an enumeration stage, countDigits and the digits rules where a rendered chain has a digits stage, the assertions rule where one has an assertion stage, integerOf where such a stage holds an xpath.IntegerCondition, a rendered decode function's {assertions}
// a conditionForm or its {test}s an attributeTest that is integral, or a precisionDecimal chain has a scaleLimit, collapseWhiteSpace where a rendered chain's whiteSpace is collapse, a stringAssertion collapses or the function of a list that has patterns, or the
// decodeN of a unionRoot or the decode function of a unionChild or a unionMapping that has patterns and a variant whose whiteSpace stage is collapse, is rendered, replaceWhiteSpace where a rendered chain's whiteSpace is replace or the decodeN of a unionRoot or the
// decode function of a unionChild or a unionMapping that has patterns and a variant whose whiteSpace stage is replace is, and isWhiteSpace where whiteSpaceOnly, a list's function, collapseWhiteSpace or replaceWhiteSpace is. Its error is a Go source fault.
func renderFast(pkg string, funcs []fastFunc, declared, aliases []string, raw rawNames, mixedChild string, precision precisionDecimalNames) ([]byte, error) {
	var decodes, parses, entries strings.Builder
	// rendered reports whether f's DecodeN is rendered, the one test the
	// reservation of a wildcardContent's matches and every arm's entry
	// read.
	rendered := func(f fastFunc) bool {
		if slices.Contains(declared, "Decode"+f.name) {
			return false
		}
		return !slices.ContainsFunc(f.holders(), func(h string) bool { return slices.Contains(aliases, h) })
	}
	var imports []string
	// named holds each function and pattern variable the allocator named, in
	// the order it named them: the source it renders, which is the literal
	// of an Emitter's function or of specialFunction, the stages of a staged
	// function, the regexp.MustCompile expression of a pattern variable or,
	// for a variable a stage reads, what its doc comment says it holds and its
	// initializer, and its name. The decode function of a recursive nestedType
	// holds no source, being named ahead of its body, nor do the reserved
	// decodeNs: a simpleRoot's, a listRoot's or a unionRoot's, and each of
	// fastFunc.leafMatches' of one whose DecodeN is rendered, once however many
	// reach it.
	var named [][2]string
	// reserved is a lookup table only and never iterated (STYLE D2).
	reserved := map[string]bool{}
	reserve := func(n string) {
		if !reserved[n] {
			named = append(named, [2]string{"", "decode" + n})
		}
		reserved[n] = true
	}
	for _, f := range funcs {
		switch f.content.(type) {
		case simpleRoot, listRoot, unionRoot:
			reserve(f.name)
		}
		if !rendered(f) {
			continue
		}
		for _, m := range f.leafMatches() {
			reserve(m.typ)
		}
	}
	// claim names the function or variable rendering source, "" of one named
	// ahead of its source, candidate, or the first of candidate2, candidate3
	// and so on where a name before it is candidate, and returns that name.
	claim := func(source, candidate string) string {
		name := candidate
		for i := 2; slices.ContainsFunc(named, func(n [2]string) bool { return n[1] == name }); i++ {
			name = candidate + strconv.Itoa(i)
		}
		named = append(named, [2]string{source, name})
		return name
	}
	// allocate returns the name of the function or variable rendering
	// source, the allocator's name for it, fresh true where it named it now.
	allocate := func(source, candidate string) (name string, fresh bool) {
		if i := slices.IndexFunc(named, func(n [2]string) bool { return n[0] == source }); i >= 0 {
			return named[i][1], false
		}
		return claim(source, candidate), true
	}
	// emit renders fn, an Emitter's function or specialFunction, as its own
	// function, named by allocate from candidate, the first time a fast
	// function calls it, its doc comment stating that the Emitter's method
	// writes it for target, or, of a fn of specialFunction's literal, which
	// allocate names once whether or not an Emitter writes it too, what it
	// returns; and returns that function's name.
	emit := func(fn function, candidate, method string, target reflect.Type) string {
		name, fresh := allocate(fn.literal, candidate)
		if !fresh {
			return name
		}
		body, _ := strings.CutPrefix(fn.literal, "func")
		does := fmt.Sprintf("is the function an Emitter%s writes for %s", method, target)
		if fn.literal == specialFunction.literal {
			does = "returns lexical as a string, unchanged"
		}
		fmt.Fprintf(&parses, "\n// %s %s.\nfunc %[1]s%[3]s\n", name, does, body)
		imports = append(imports, fn.imports...)
		return name
	}
	// parse renders l's literal as its own function the first time a fast
	// function whose type is n calls it, and returns that function's name.
	parse := func(l leaf, n string) string {
		return emit(l.function, "parse"+n, "", l.target)
	}
	// canonical renders l's append function as its own function the first
	// time an Append function whose type is n calls it, and returns that
	// function's name.
	canonical := func(l leaf, n string) string {
		return emit(*l.appends, "canonical"+n, "'s EmitAppend", l.target)
	}
	// collapsed is true once a rendered function calls collapseWhiteSpace,
	// and replaced once one calls replaceWhiteSpace; pattern is the RE2
	// source of xs:integer's pattern once a rendered chain has integer
	// stages, every integer chain's stages holding that one pattern;
	// patterned is true once a rendered list's function, unionLeaf's decode function
	// or chain has patterns; integerCompared is true once a rendered integer
	// chain has a value stage that calls compareInteger, and decimalCompared
	// once a rendered decimal chain has one that calls compareDecimal; and
	// counted is true once a rendered chain has a value stage that calls
	// countDigits; timed is true once a rendered chain has a temporal or
	// stamp stage that calls compareInstant, or a rendered list a timed check
	// (listCheck); durationCompared once a rendered duration chain has a bound stage
	// that calls compareDuration; precisionCompared once a rendered precisionDecimal
	// chain has a bound or an enumeration stage; and bounded once a rendered float,
	// temporal, stamp, duration or precisionDecimal chain has a bound stage.
	collapsed, replaced, pattern, patterned := false, false, "", false
	// declares is whether xsd_gen.go declares PrecisionDecimal, which the
	// names in precision do not tell: a package can claim them and import
	// every declaration that needs it. armed is true once a rendered chain
	// calls precisionDecimalOf.
	declares, armed := slices.Contains(declared, precision.wrapper), false
	integerCompared, decimalCompared, counted, timed, durationCompared, precisionCompared, bounded := false, false, false, false, false, false, false
	// asserted is true once a rendered chain has an assertion stage, placed
	// once one of those reads the timeline, and integral once one, a
	// scaleLimit's, a type's assertion or a {test} calls integerOf.
	asserted, integral, placed := false, false, false
	// keyed is true once a rendered stage of a unique, a key or a keyref holds
	// a member in a timelineKey; keys notes that, and imports what the members'
	// keys name, of uniques, the stages of one element declaration.
	var keyed bool
	keys := func(uniques []uniqueStage) {
		for _, u := range uniques {
			for _, m := range u.members {
				imports = append(imports, m.imports()...)
				keyed = keyed || m.timeline()
			}
		}
	}
	// calls reports whether one of stages calls helper.
	calls := func(stages []valueStage, helper stageHelper) bool {
		return slices.ContainsFunc(stages, func(vs valueStage) bool { return vs.helper() == helper })
	}
	// mapped renders the variable each of stages, a binary, float, temporal,
	// stamp, duration or precisionDecimal chain's, reads, as chain states, the
	// chain's Emitter function parse returning target, and returns their names,
	// "" at the position of a stage that reads none; it imports the paths each
	// stage's test uses.
	mapped := func(stages []mappedStage, parse string, target reflect.Type, suffix string) []string {
		names := make([]string, len(stages))
		for i, ms := range stages {
			initializer, candidate, holds := ms.variable(parse, target)
			if initializer != "" {
				name, fresh := allocate(holds+"\n"+initializer, candidate+suffix)
				if fresh {
					fmt.Fprintf(&parses, "\n%svar %s = %s\n", commentLines(mappedVariable(name, holds, parse)), name, initializer)
				}
				names[i] = name
			}
			_, paths := ms.mappedStage(names[i], target)
			imports = append(imports, paths...)
		}
		return names
	}
	// instants renders, by mapped, the variables stages, a temporal or stamp
	// chain's, read, and returns their names, setting timed where one of
	// them calls compareInstant, bounded where one is an instantBound, and
	// asserted, integral and placed as a dateAssertion needs. temporalStage
	// is a sealed sum, so the switch is STYLE T2's exception.
	instants := func(stages []temporalStage, parse string, target reflect.Type, suffix string) []string {
		for _, ts := range stages {
			switch ts := ts.(type) {
			case instantBound:
				timed, bounded = true, true
			case instantEnumeration:
				timed = true
			case timezoneStage:
			case dateAssertion:
				asserted, integral, placed = true, integral || ts.integral(), placed || ts.timed()
			}
		}
		return mapped(stagesOf(stages), parse, target, suffix)
	}
	// chain renders ls's stages around the Emitter's function parse, as the
	// body of a function returning result. Each of ls's patterns is a
	// variable of its own, named by allocate from "pattern"+suffix and keyed
	// by its regexp.MustCompile expression, and each variable a stage of its
	// binary, float, temporal, stamp, duration or precisionDecimal stages reads one
	// named from the candidate its variable gives, "bound" or "members", +suffix and
	// keyed by what it holds and its initializer, which maps the bound's or the members'
	// canonical forms through parse; chain renders each the first time a rendered chain
	// reads it, so chains whose patterns, bounds or members differ never render the same
	// body. chainStages is a closed sum, so its switch is STYLE T2's sealed-sum
	// exception. patternVariables returns the names of the variables holding patterns,
	// in order, each named by allocate from "pattern"+suffix and keyed by its
	// regexp.MustCompile expression, rendering each the first time a rendered function
	// reads it.
	patternVariables := func(patterns []*regexp.Regexp, suffix string) []string {
		var names []string
		for _, re := range patterns {
			compiled := fmt.Sprintf("regexp.MustCompile(%q)", re.String())
			name, fresh := allocate(compiled, "pattern"+suffix)
			if fresh {
				fmt.Fprintf(&parses, "\n// %s is the pattern facet of one derivation step of a simple type, its\n// values translated to RE2 at code generation time as the branches of one.\nvar %[1]s = %s\n", name, compiled)
			}
			names = append(names, name)
			patterned = true
		}
		return names
	}
	chain := func(ls leafStages, parse, result, suffix string) string {
		collapsed = collapsed || ls.whiteSpace() == collapseWS
		replaced = replaced || ls.whiteSpace() == replaceWS
		var variables []string
		names := patternVariables(ls.patterns, suffix)
		switch s := ls.stages.(type) {
		case temporalStages:
			variables = instants(s.stages, parse, ls.leaf.target, suffix)
		case durationStages:
			variables = mapped(stagesOf(s.stages), parse, ls.leaf.target, suffix)
			if slices.ContainsFunc(s.stages, func(ds durationStage) bool {
				_, ok := ds.(durationBound)
				return ok
			}) {
				bounded, durationCompared = true, durationCompared || partlyOrdered(ls.leaf.target)
			}
		case binaryStages:
			variables = mapped(stagesOf(s.stages), parse, ls.leaf.target, suffix)
		case floatStages:
			variables = mapped(stagesOf(s.stages), parse, ls.leaf.target, suffix)
			bounded = bounded || slices.ContainsFunc(s.stages, func(fs floatStage) bool {
				_, ok := fs.(floatBound)
				return ok
			})
		case integerStages:
			pattern = s.pattern
			integerCompared = integerCompared || calls(s.stages, comparesHelper)
			counted = counted || calls(s.stages, countsHelper)
			if calls(s.stages, neitherHelper) {
				asserted, integral = true, true
			}
		case decimalStages:
			decimalCompared = decimalCompared || calls(s.stages, comparesHelper)
			counted = counted || calls(s.stages, countsHelper)
		case stampStages:
			imports = append(imports, xsderrPath)
			variables = instants(s.stages, parse, ls.leaf.target, suffix)
		case stringStages:
			for _, ss := range s.stages {
				_, paths := ss.stringStage()
				imports = append(imports, paths...)
				if a, asserts := ss.(stringAssertion); asserts {
					asserted, integral, collapsed = true, integral || a.integral(), collapsed || a.collapses()
				}
			}
		case boolStages:
			imports = append(imports, s.fixed.imports()...)
		case qnameStages:
			imports = append(imports, xsderrPath)
		case precisionDecimalStages:
			for _, ps := range s.stages {
				switch ps.(type) {
				case precisionDecimalBound:
					precisionCompared, bounded = true, true
				case mappedEnumeration:
					precisionCompared = true
				case scaleLimit:
					integral = true
				case coefficientLimit:
				}
			}
			variables = mapped(stagesOf(s.stages), parse, ls.leaf.target, suffix)
			armed = armed || converts(ls, result)
		}
		return stagesSource(ls, parse, result, names, variables)
	}
	// resultOf returns the Go source of the type the function leafFunction names
	// for ls returns: PrecisionDecimal for precisionDecimalStages where
	// xsd_gen.go declares one, and ls's result otherwise.
	resultOf := func(ls leafStages) string {
		if _, precise := ls.stages.(precisionDecimalStages); precise && declares {
			return precision.wrapper
		}
		return goSource(ls.result())
	}
	// leafFunction returns the name of the function mapping ls's leaf in a
	// decode function of the fast function whose type is n: the Emitter's
	// function for a bare leaf, and otherwise the staged function, which it
	// renders the first time a decode function calls it, and which returns
	// PrecisionDecimal, by its name, for precisionDecimalStages, but the
	// Emitter's own value, each stage having tested it, where xsd_gen.go
	// declares none. The one caller left there is a match of an {attribute
	// wildcard}, which discards the value: a simpleRoot's own N, a member's
	// field, a simple content's value field, a union's variant and the item of
	// any list but such a match's each reach the struct, so xsd_gen.go declares
	// it or the unit withholds the function (unit.unwithheld).
	leafFunction := func(ls leafStages, n, staged string) string {
		p := parse(ls.leaf, n)
		if ls.bare() {
			return p
		}
		result := resultOf(ls)
		body := chain(ls, p, result, strings.TrimPrefix(staged, "decode"))
		name, fresh := allocate(body, staged)
		if fresh {
			fmt.Fprintf(&parses, "\n%sfunc %s(%s) (%s, error) {\n%s", stagedHeader(name, result, ls), name, ls.leaf.parameters(), result, body)
		}
		return name
	}
	// unionBody renders, as unionLeaf.unionBody does, the parameters, results and
	// body of a decode function of c returning result, in a decode function of
	// the fast function whose type is n: each variant's chain mapped by its
	// leafFunction, a staged one named from the variant's name, and, where its
	// members hold a form, the variant's enumerationChain by its own, named from
	// that name and Enumeration, and, where c's fixed holds the variant, its
	// aloneStages withFixed gives that value by its own, named from that name and
	// Fixed, and c's patterns held by patternVariables' variables, named from n.
	unionBody := func(c unionLeaf, n, result string) string {
		variants := make([]string, len(c.variants))
		enumerations := make([]string, len(c.variants))
		fixed := make([]string, len(c.variants))
		for i, v := range c.variants {
			variants[i] = leafFunction(v.leafStages, n, "decode"+v.name)
			if len(v.members) > 0 {
				enumerated, _ := enumerationChain(v.leafStages, v.members)
				enumerations[i] = leafFunction(enumerated, n, "decode"+v.name+"Enumeration")
			}
			if c.fixed != nil && c.fixed.holds[i] {
				held, _ := withFixed(aloneStages(v.leafStages), c.fixed.value)
				fixed[i] = leafFunction(held, n, "decode"+v.name+"Fixed")
			}
			if len(c.patterns) > 0 {
				collapsed = collapsed || v.whiteSpace() == collapseWS
				replaced = replaced || v.whiteSpace() == replaceWS
			}
		}
		imports = append(imports, xsderrPath)
		return c.unionBody(result, variants, enumerations, fixed, patternVariables(c.patterns, n))
	}
	// unionFunction returns the name of the decode function of c, a
	// unionChild's or a unionMapping's unionLeaf, its parameters, results and body
	// unionBody's for a result of c's iface, which it renders the first time a
	// decode function calls it, named decodeI, I that iface, its doc comment
	// naming c's type and no declaration, so it is the same from every caller.
	unionFunction := func(c unionLeaf) string {
		body := unionBody(c, c.iface, c.iface)
		name, fresh := allocate(body, "decode"+c.iface)
		if fresh {
			fmt.Fprintf(&parses, "\n%sfunc %s%s", commentLines(name+" is generated from simple type "+c.typ+". It "+c.steps(c.iface)+"."), name, body)
		}
		return name
	}
	// listed is true once a list's function is rendered.
	var listed bool
	// renderList renders, by decodeSource, decodeS, S suffix, the function of l
	// whose doc comment is header, returning the Go type list, its item's
	// function item, in a decode function of the fast function whose type is n.
	renderList := func(l listLeaf, header, suffix, list, item, n string) string {
		timed = timed || slices.ContainsFunc(l.checks, listCheck.timed)
		if len(l.patterns) > 0 {
			collapsed, patterned = true, true
		}
		listed = true
		src, paths := l.decodeSource(header, suffix, list, item, func(l leaf) string { return parse(l, n) })
		imports = append(imports, paths...)
		return src
	}
	// itemFunction returns the name of the function mapping each item of a list
	// in a decode function of the fast function whose type is n, and the Go
	// source of the type that function returns: an atomicValue's leafFunction,
	// named from staged, and a unionMapping's unionFunction. listItem is a sealed
	// sum, so the switch is STYLE T2's exception.
	itemFunction := func(item listItem, n, staged string) (fn, goType string) {
		switch item := item.(type) {
		case atomicValue:
			fn, goType = leafFunction(item.leafStages, n, staged), resultOf(item.leafStages)
		case unionMapping:
			fn, goType = unionFunction(item.unionLeaf), item.iface
		}
		return fn, goType
	}
	// valueFunction returns the name of the function mapping v in a decode
	// function of the fast function whose type is n: an atomicValue's
	// leafFunction, named from staged, or a listValue's own, which it renders
	// the first time a decode function calls it, keyed by its source under no
	// name, named from staged, its item's itemFunction from that and Item, and
	// returning a slice of what that returns, never a type xsd_gen.go declares
	// for it. The variables that source declares take the function's own suffix,
	// so allocate's one name keeps all of them apart. leafValue is a sealed sum,
	// so the switch is STYLE T2's exception.
	valueFunction := func(v leafValue, n, staged string) string {
		var fn string
		switch v := v.(type) {
		case atomicValue:
			fn = leafFunction(v.leafStages, n, staged)
		case listValue:
			item, goType := itemFunction(v.item, n, staged+"Item")
			list := "[]" + goType
			unnamed, _ := v.decodeSource("", "", list, item, func(l leaf) string { return parse(l, n) })
			name, fresh := allocate(unnamed, staged)
			if fresh {
				header := commentLines(name + " " + v.steps("a lexical", "the list it returns") + ".")
				parses.WriteString(renderList(v.listLeaf, header, strings.TrimPrefix(name, "decode"), list, item, n))
			}
			fn = name
		}
		return fn
	}
	// copying is true once a rendered decode function stores a copied value.
	var copying bool
	// storedFunction is valueFunction for a v whose value a decode function
	// stores in a field, noting whether it is copied.
	storedFunction := func(v leafValue, n, staged string) string {
		copying = copying || copied(v)
		return valueFunction(v, n, staged)
	}
	// pointers is true once a rendered decode function stores a pointed
	// leafChild's or attributeUse's value through pointTo.
	var pointers bool
	// mappingFunction returns the name of the function mapping the value of m, a
	// use's or a simple content's, in the field field of the type n, in a decode
	// function of the fast function or nestedVariety whose type is n: a
	// leafMapping's storedFunction, named from n and field, and a unionMapping's
	// unionFunction. valueMapping is a sealed sum, so the switch is STYLE T2's
	// exception.
	mappingFunction := func(m valueMapping, n, field string) string {
		var fn string
		switch m := m.(type) {
		case leafMapping:
			fn = storedFunction(m.value, n, "decode"+n+field)
		case unionMapping:
			fn = unionFunction(m.unionLeaf)
		}
		return fn
	}
	// useFunctions returns mappingFunction's name for each of uses in a decode
	// function of the fast function or nestedVariety whose type is n, in order, ""
	// for a refused use, whose function nothing calls, and imports math/big where
	// uses converts an integer or childSwitch declares a []*big.Int of a child's
	// values. childless is startSource's of that function: where it holds, the
	// function has no childSwitch.
	useFunctions := func(uses attributeSet, n string, childless bool) []string {
		fns := make([]string, len(uses.uses))
		for j, u := range uses.uses {
			if u.refused() {
				continue
			}
			fns[j] = mappingFunction(u.mapping, n, u.field)
			pointers = pointers || u.pointed()
		}
		integral = integral || uses.integral()
		holds := !childless && slices.ContainsFunc(uses.valued(), func(r childRead) bool { return !r.text })
		if uses.converts() || holds {
			imports = append(imports, "math/big")
		}
		return fns
	}
	// attributeFunctions returns the name of the function mapping each of a's
	// matches' values in a decode function named from n, in order, a staged one
	// named from n and field, never from the attribute's local name, which may
	// hold '-' or '.'.
	attributeFunctions := func(a declaredAttributes, n, field string) []string {
		fns := make([]string, len(a.matches))
		for i, m := range a.matches {
			fns[i] = valueFunction(m.value, n, "decode"+n+field)
		}
		return fns
	}
	// wildcardFunctions returns attributeFunctions' names for w in the DecodeN of
	// the fast function whose type is n, w's field the one they are named from,
	// none where w is nil.
	wildcardFunctions := func(w *attributeWildcard, n string) []string {
		if w == nil {
			return nil
		}
		return attributeFunctions(w.declaredAttributes, n, w.field)
	}
	// decoded holds the type N of each decodeN rendered so far, in the order
	// they were; decodeAtomic and decodeList render c's decodeN, N n, the
	// first time a simpleRoot or a listRoot, or a wildcard's atomicMatch or
	// listMatch, reaches it, so that a declaration that is both a document
	// element's and a match's has one.
	var decoded []string
	decodeAtomic := func(c simpleRoot, n string) {
		if slices.Contains(decoded, n) {
			return
		}
		decoded = append(decoded, n)
		fmt.Fprintf(&decodes, "\n%sfunc decode%s(%s) (%[2]s, error) {\n%[4]s", c.header, n, c.leaf.parameters(), chain(c.leafStages, parse(c.leaf, n), n, n))
	}
	decodeList := func(c listRoot, n string) {
		if slices.Contains(decoded, n) {
			return
		}
		decoded = append(decoded, n)
		item, _ := itemFunction(c.item, n, "decode"+n+"Item")
		decodes.WriteString(renderList(c.listLeaf, c.header, n, n, item, n))
	}
	// hold is how rawContent decides, nil where no rendered decode function
	// calls it: that of the first of funcs that has one and is rendered. Two
	// have different ones only where admitted withheld an Emitter's function
	// from one of them, and this one's functions are among those admit let in
	// ahead of the other's.
	var hold *rawHold
	if i := slices.IndexFunc(funcs, func(f fastFunc) bool { return rendered(f) && f.hold != nil }); i >= 0 {
		hold = funcs[i].hold
	}
	// skipped is true once a rendered decode function holds an element raw
	// through rawSkipped, a wildcardChild's skipWildcard's; wildcards once one
	// calls rawElement of itself, a wildcardContent's DecodeN or that of a
	// wildcardChild with a leafMatch; matched once that wildcardChild's calls
	// leafContent; and replayed once a rendered decode function calls holdMatch,
	// which calls rawSkipped.
	var skipped, wildcards, matched, replayed bool
	// decodeMatches renders, by decodeAtomic or decodeList, the decodeN of each
	// of matches' leaves, and notes the functions of the raw holds a decode
	// function of matches calls: leafContent and rawElement for a leafMatch, and
	// holdMatch for a complexMatch, whose function the loop behind the entries'
	// renders. leafMatch is a sealed sum, so the switch is STYLE T2's exception.
	decodeMatches := func(matches matchSet) {
		for _, m := range matches.leaves {
			switch mc := m.content.(type) {
			case atomicMatch:
				decodeAtomic(mc.atomic, m.typ)
			case listMatch:
				decodeList(mc.list, m.typ)
			}
		}
		if len(matches.leaves) > 0 {
			wildcards, matched = true, true
		}
		if len(matches.complex) > 0 {
			skipped, replayed = true, true
		}
	}
	// emptied is true once a rendered decode function calls noContent, a
	// nestedEmpty's, a nillableChild's or that of a nillable document element of
	// complex type; characters once one calls characterContent, a
	// nillableChild's or a tabledChild's of a simple type; and nilTest is the
	// name of the function isNilled calls, "" until one calls isNilled, every
	// nillableWrap's xsiNil being the one leaf of xs:boolean.
	var emptied, characters bool
	var nilTest string
	// selects is true once a tabledChild's decode function is rendered, tested
	// holds the sources of the helpers its {test}s call, any of them repeated,
	// and handing is true once a rendered decode function calls handDown.
	var selects, handing bool
	var tested []string
	// children is true once a rendered decode function calls whiteSpaceOnly, that
	// of an element-only content or of a wildcardContent, and mixed once one
	// reads its content through a runReader, that of a mixed content.
	var children, mixed bool
	// typesOf returns the childTypes of a decode function it is asked by for
	// the content that function reads, mixed or element-only, and notes which, uses
	// being the attributeSet of the element's type.
	typesOf := func(isMixed bool, uses attributeSet) childTypes {
		if isMixed {
			mixed = true
			return childTypes{anyType: raw.anyType, mixed: &mixedTypes{child: mixedChild, raw: raw.child}, valued: uses.valued()}
		}
		children = true
		return childTypes{anyType: raw.anyType, valued: uses.valued()}
	}
	// nested is true once a nestedChild's decode function is rendered.
	var nested bool
	// readsNil renders w's xsiNil's leafFunction, in a decode function calling
	// isNilled.
	readsNil := func(w nillableWrap) {
		nilTest = leafFunction(w.xsiNil, "XsiNil", "decodeXsiNil")
	}
	// wildcardFunction returns the name of the decode function of c, a
	// wildcardChild, or a wildcardContent's match, followed, where c.admits
	// renders a test, by that of the function making it, each rendered, with
	// its leafMatches' decodeNs, the first time a decode function of the fast
	// function or nestedVariety whose type is n calls it. wildcardDecision is
	// a sealed sum, so the assertion is STYLE T2's exception.
	wildcardFunction := func(c wildcardChild, n string) []string {
		decodeMatches(c.decision.matchList())
		_, skips := c.decision.(skipWildcard)
		skipped = skipped || skips
		body := c.source(raw)
		name, fresh := allocate(body, "decode"+n+c.field)
		if fresh {
			fmt.Fprintf(&parses, "\n%sfunc %s%s", wildcardHeader(name, raw.element), name, body)
		}
		test := c.admits()
		if test == "" {
			return []string{name}
		}
		body = fmt.Sprintf("(n *xmltree.StartElement) bool {\n\treturn %s\n}\n", test)
		admits, fresh := allocate(body, "admits"+n+c.field)
		if fresh {
			fmt.Fprintf(&parses, "\n%sfunc %s%s", admitsHeader(admits), admits, body)
		}
		return []string{name, admits}
	}
	// particleFunctions returns the names of the functions mapping each of
	// children in a decode function of the fast function or nestedVariety
	// whose type is n, one element per elementChild, in order, those of a
	// groupSlot's alternatives' children in its place: one name for each arm but a
	// wildcardChild, whose element is wildcardFunction's, and a sumChild, whose
	// element holds one per member, in group order, each named as
	// that member's own would be: a leafChild's storedFunction, named from n and
	// its field, a unionChild's unionFunction, an anyTypeChild's rawContent,
	// and a nestedChild's nestedFunction, which calls particleFunctions on a
	// nestedContent's takers, a nestedChoice's alternatives or a nestedFlattened's
	// branches, so that their leaves' functions are named from that content's type
	// as a DecodeN's are from N and its source is the same from every caller; a
	// nillableChild's nillableFunction, whose content's is named as its own would
	// be; and a tabledChild's tabledFunction. contentParticle is a sealed sum, so
	// the switch is STYLE T2's exception.
	var particleFunctions func(children []contentParticle, n string, mixed bool) [][]string
	// nestedFunctions holds the name nestedFunction gave each decode function,
	// by its type and nillable; it is a lookup index only and never iterated
	// (STYLE D2).
	type nestedCall struct {
		typ      *nestedType
		nillable bool
	}
	nestedFunctions := map[nestedCall]string{}
	// nestedFunction returns the name of the decode function of t, a
	// nestedChild's type, passing over xsi:nil where nillable holds, that of a
	// nillableChild's, which it renders the first time a decode function calls
	// it. nestedVariety is a sealed sum, so the switch is STYLE T2's
	// exception.
	nestedFunction := func(t *nestedType, nillable bool) string {
		call := nestedCall{typ: t, nillable: nillable}
		if name, isNamed := nestedFunctions[call]; isNamed {
			return name
		}
		nested = true
		candidate := "decode" + t.content.structName()
		if t.recursive {
			// Its body calls it, through its children's functions, so it is
			// named ahead of that body.
			//
			// GAP(codegen): a call of it per level of the document is bounded
			// by the goroutine stack alone, so a document nested past the
			// bound codec's package doc states in "# What decodes", which
			// codec.Decode declines, is decoded, and one nested deeper than
			// that stack holds ends the process (#5032).
			nestedFunctions[call] = claim("", candidate)
		}
		var body string
		switch c := t.content.(type) {
		case nestedContent:
			particles := particleFunctions(c.takers(), c.name, c.mixed)
			body = c.source(useFunctions(c.uses, c.name, false), wildcardFunctions(c.wildcard, c.name), particles, raw.attribute, typesOf(c.isMixed(), c.attributeUses()), nillable)
		case nestedEmpty:
			emptied = true
			body = c.source(useFunctions(c.uses, c.name, true), wildcardFunctions(c.wildcard, c.name), raw.attribute, nillable)
		case nestedSimple:
			content := mappingFunction(c.value, c.name, c.field)
			body = c.source(useFunctions(c.uses, c.name, true), wildcardFunctions(c.wildcard, c.name), content, raw.attribute, nillable)
		case nestedChoice:
			particles := particleFunctions(branchChildren(c.branches), c.name, c.isMixed())
			body = c.source(useFunctions(c.attributeUses(), c.name, false), wildcardFunctions(c.attributeWildcard(), c.name), particles, raw.attribute, typesOf(c.isMixed(), c.attributeUses()), nillable)
		case nestedFlattened:
			particles := particleFunctions(branchChildren(c.reach.choices()), c.name, c.reach.mixed)
			body = c.source(useFunctions(c.uses, c.name, false), wildcardFunctions(c.wildcard, c.name), particles, raw.attribute, typesOf(c.isMixed(), c.attributeUses()), nillable)
		}
		handing = handing || handsDown(t.content.takers(), t.content.attributeUses().uses, t.content.attributeWildcard())
		fresh := t.recursive
		if !t.recursive {
			nestedFunctions[call], fresh = allocate(body, candidate)
		}
		name := nestedFunctions[call]
		if fresh {
			fmt.Fprintf(&parses, "\n%sfunc %s%s", nestedHeader(name, t.content.structName()), name, body)
		}
		return name
	}
	// contentFunction returns the name of the function contentRead calls for c, in
	// a decode function reading c's own element, a nillableChild's or a
	// tabledChild's, which the fast function, nestedVariety or branch struct whose
	// type is n holds in the field field: a leafChild's storedFunction, named from
	// n and field, a unionChild's unionFunction, an anyTypeChild's rawContent, a
	// nestedChild's nestedFunction, passing over xsi:nil where nillable holds, and
	// a nillableChild's nillableFunction. typedChild is a sealed sum, so the switch
	// is STYLE T2's exception.
	var contentFunction func(c typedChild, n, field string, nillable bool) string
	// nillableFunction returns the name of the decode function of c, a
	// nillableChild, which it renders the first time a decode function of the
	// fast function or nestedVariety whose type is n calls it, its content's own
	// contentFunction rendered with it. A nestedChild's type names the functions
	// of its attributes. nillableContent is a sealed sum, so the assertion is STYLE
	// T2's exception.
	nillableFunction := func(c nillableChild, n string) string {
		readsNil(c.wrap)
		emptied = true
		fn, typ := contentFunction(c.content, n, c.field, true), ""
		if content, isNested := c.content.(nestedChild); isNested {
			typ = content.typ.content.structName()
		}
		uses, wildcard := c.startUses()
		body := c.source(fn, useFunctions(uses, typ, true), wildcardFunctions(wildcard, typ), raw.attribute)
		name, fresh := allocate(body, "decode"+n+c.field+"Nillable")
		if fresh {
			fmt.Fprintf(&parses, "\n%sfunc %s%s", nillableHeader(name, c.wrap.sum()), name, body)
		}
		return name
	}
	contentFunction = func(c typedChild, n, field string, nillable bool) string {
		switch c := c.(type) {
		case leafChild:
			characters = true
			return storedFunction(c.value, n, "decode"+n+field)
		case unionChild:
			characters = true
			return unionFunction(c.unionLeaf)
		case nestedChild:
			return nestedFunction(c.typ, nillable)
		case nillableChild:
			c.field = field
			return nillableFunction(c, n)
		}
		return rawContentName
	}
	// tabledFunction returns the name of the decode function of c, a tabledChild,
	// which it renders the first time a decode function of the fast function or
	// nestedVariety whose type is n calls it, the contentFunction of each type a
	// slot selects rendered with it: a soleType's named from n and c's field, and a
	// typeSum's from its branch struct and that struct's field; and behind them
	// what its {test}s call, each leaf's leafFunction and the variable of each
	// numberTest's numeral, named from n, c's field and Test. tabledValue is a sealed
	// sum, so the switch is STYLE T2's exception.
	tabledFunction := func(c tabledChild, n string) string {
		selects = true
		children := c.value.children()
		fns := make([]string, len(children))
		for i, child := range children {
			if !c.selects(i) {
				continue
			}
			switch v := c.value.(type) {
			case soleType:
				fns[i] = contentFunction(child, n, c.field, false)
			case typeSum:
				fns[i] = contentFunction(child, v.branches[i].name, child.occurrence().field, false)
			}
		}
		for _, t := range c.tests() {
			tested = append(tested, t.helpers()...)
			integral = integral || t.integral()
		}
		names := testNames{
			parse: func(ls leafStages) string { return leafFunction(ls, n, "decode"+n+c.field+"Test") },
			number: func(ls leafStages, numeral string) string {
				parse := parse(ls.leaf, n)
				initializer := mappedAtInit(numeral, parse, ls.leaf.target)
				holds := "the numeral " + numeral + " of a {test}"
				name, fresh := allocate(holds+"\n"+initializer, "number"+n+c.field+"Test")
				if fresh {
					fmt.Fprintf(&parses, "\n%svar %s = %s\n", commentLines(mappedVariable(name, holds, parse)), name, initializer)
				}
				return name
			},
		}
		body := c.source(fns, names, raw.anyType)
		name, fresh := allocate(body, "decode"+n+c.field+"Selected")
		if fresh {
			fmt.Fprintf(&parses, "\n%sfunc %s%s", tabledHeader(name, c.name, c.value.goType().name), name, body)
		}
		return name
	}
	particleFunctions = func(children []contentParticle, n string, mixed bool) [][]string {
		var fns [][]string
		for _, p := range children {
			if c, isSolo := p.(soloChild); isSolo {
				keys(c.stages())
			}
			switch p := p.(type) {
			case leafChild:
				fns = append(fns, []string{storedFunction(p.value, n, "decode"+n+p.field)})
				pointers = pointers || !mixed && p.pointed()
			case unionChild:
				fns = append(fns, []string{unionFunction(p.unionLeaf)})
			case anyTypeChild:
				fns = append(fns, []string{rawContentName})
			case wildcardChild:
				fns = append(fns, wildcardFunction(p, n))
			case nestedChild:
				fns = append(fns, []string{nestedFunction(p.typ, false)})
			case nillableChild:
				fns = append(fns, []string{nillableFunction(p, n)})
			case tabledChild:
				fns = append(fns, []string{tabledFunction(p, n)})
			case sumChild:
				fns = append(fns, slices.Concat(particleFunctions(p.members(), n, false)...))
			case groupSlot:
				fns = append(fns, particleFunctions(branchChildren(p.alternatives()), n, mixed)...)
			}
		}
		return fns
	}
	// tabled is true once a rendered DecodeN declares an idTable.
	var tabled bool
	var roots, appended, nonChar bool
	// decodeUnion renders c's decodeN, N n, whose doc comment is c's header,
	// its parameters, results and body unionBody's.
	decodeUnion := func(c unionRoot, n string) {
		decodes.WriteString("\n" + c.header + "func decode" + n + unionBody(c.unionLeaf, n, n))
	}
	// startAppend notes that an AppendN is rendered, importing what every
	// one's helpers use the first time.
	startAppend := func() {
		if !appended {
			imports = append(imports, "errors", "fmt")
		}
		appended = true
	}
	// called returns the name of the function an AppendN of the fast function
	// whose type is n calls on m's value: for a leaf of target string, the
	// Emitter's function, whose acceptance stands for codec.Append's check, or
	// specialFunction, which accepts every string, as codec.Append does
	// one of a special type, and for any other, its append function.
	called := func(m member, n string) string {
		if m.leaf.target == reflect.TypeFor[string]() {
			nonChar = true
			return parse(m.leaf, n)
		}
		return canonical(m.leaf, n)
	}
	for _, f := range funcs {
		entry := rendered(f)
		if entry && entries.Len() == 0 {
			imports = append(imports, "bytes", "errors", "fmt", "io", "slices", xmltreePath)
			fmt.Fprintf(&entries, entrySource, xsd.XMLSchemaInstanceNS)
		}
		tabled = tabled || entry && f.tabled()
		if entry {
			keys(f.uniques)
		}
		if entry && f.nillable != nil {
			readsNil(*f.nillable)
			switch f.content.(type) {
			case simpleRoot, listRoot, unionRoot:
			default:
				emptied = true
			}
		}
		switch c := f.content.(type) {
		case simpleRoot:
			if entry {
				decodes.WriteString(f.rootEntry(c.whenEmpty, c.leaf.scoped(), c.leaf.call("decode"+f.name, "lexical", "root.LookupPrefix"), c.roleTests("string(v)", "", entryUndecided, 1)))
				roots = true
			}
			decodeAtomic(c, f.name)
			stages, ok := f.rootAppends(c)
			if !ok || slices.Contains(declared, "Append"+f.name) {
				continue
			}
			startAppend()
			decodes.WriteString(f.rootAppend(stages, canonical(c.leaf, f.name), c.leaf.target))
		case listRoot:
			if entry {
				v := listValue{c.listLeaf}
				decodes.WriteString(f.rootEntry(c.whenEmpty, v.scoped(), v.call("decode"+f.name, "lexical", "root.LookupPrefix"), v.roleTests("v", "", entryUndecided, 1)))
				roots = true
			}
			decodeList(c, f.name)
		case unionRoot:
			if entry {
				decodes.WriteString(f.rootEntry(c.whenEmpty, c.scoped(), c.call("decode"+f.name, "lexical", "root.LookupPrefix"), ""))
				roots = true
			}
			decodeUnion(c, f.name)
		case emptyContent:
			if entry {
				uses := useFunctions(c.uses, f.name, true)
				decodes.WriteString(f.emptyContentEntry(c, uses, wildcardFunctions(c.wildcard, f.name), raw.attribute))
			}
		case simpleContentRoot:
			if entry {
				uses := useFunctions(c.uses, f.name, true)
				matches := wildcardFunctions(c.wildcard, f.name)
				decodes.WriteString(f.simpleContentEntry(c, uses, matches, mappingFunction(c.value, f.name, c.field), raw.attribute))
			}
		case wildcardContent:
			if !entry {
				continue
			}
			// It maps no use, but its {test}s may call integerOf or read math/big.
			useFunctions(c.uses, f.name, false)
			var fns []string
			if match := c.match(); !match.decision.matchList().empty() {
				fns = wildcardFunction(match, f.name)
			}
			decodes.WriteString(f.wildcardEntry(c, fns))
			children, wildcards = true, true
		case anyTypeRoot:
			if entry {
				decodes.WriteString(f.anyTypeEntry())
			}
		case tableRoot:
			if entry {
				decodes.WriteString(f.tableEntry(c, tabledFunction(c.child, f.name)))
			}
		case choiceContent:
			if entry {
				uses := useFunctions(c.uses, f.name, false)
				matches := wildcardFunctions(c.held.attributeWildcard(), f.name)
				handing = handing || handsDown(branchChildren(c.branches), c.uses.uses, c.held.attributeWildcard())
				decodes.WriteString(f.choiceEntry(c, uses, matches, particleFunctions(branchChildren(c.branches), f.name, c.held.isMixed()), raw.attribute, typesOf(c.held.isMixed(), c.uses)))
			}
		case flattenedContent:
			if entry {
				uses := useFunctions(c.uses, f.name, false)
				matches := wildcardFunctions(c.wildcard, f.name)
				handing = handing || handsDown(branchChildren(c.reach.choices()), c.uses.uses, c.wildcard)
				decodes.WriteString(f.flattenedEntry(c, uses, matches, particleFunctions(branchChildren(c.reach.choices()), f.name, c.reach.mixed), raw.attribute, typesOf(c.reach.mixed, c.uses)))
			}
		case elementOnly:
			if entry {
				uses := useFunctions(c.uses, f.name, false)
				matches := wildcardFunctions(c.wildcard, f.name)
				handing = handing || handsDown(c.takers(), c.uses.uses, c.wildcard)
				decodes.WriteString(f.elementOnlyEntry(c, uses, matches, particleFunctions(c.takers(), f.name, c.mixed), raw.attribute, typesOf(c.mixed, c.uses)))
			}
			child, attr, ok := f.appends(c)
			if !ok || slices.Contains(declared, "Append"+f.name) {
				continue
			}
			startAppend()
			decodes.WriteString(f.appendEntry(child, attr, called(attr, f.name), called(child, f.name)))
		}
	}
	// functions holds the name of each complexMatch's function rendered so far,
	// so that one several fast functions reach is rendered once.
	functions := map[string]bool{}
	for _, f := range funcs {
		if !rendered(f) {
			continue
		}
		for _, d := range f.matched {
			name := wildcardMatch{typ: d.typ}.function()
			if functions[name] {
				continue
			}
			functions[name] = true
			decode := ""
			if !d.withheld {
				decode = nestedFunction(d.nested, false)
			}
			fmt.Fprintf(&parses, "\n%sfunc %s%s", d.header(name), name, d.source(decode))
		}
	}
	var held string
	if hold != nil {
		child := wildcardFunction(hold.child(), "")
		held = rawContentOf(raw, hold.attributes, attributeFunctions(hold.attributes, "Raw", "Attribute"), child)
	}
	if nonChar {
		imports = append(imports, "unicode/utf8")
	}
	if decodes.Len() == 0 {
		return nil, nil
	}
	// stages is the source of the helpers the rendered chains, lists' functions and unionLeaves' decode functions
	// call: the pattern rule where an integer chain, or a list's function, unionLeaf's decode function or chain
	// with patterns, is rendered, integerPattern where an integer chain is, the bound rules where a chain's value
	// stage calls a comparison or a float, temporal, stamp, duration or precisionDecimal chain has a bound stage,
	// each comparison where one does, instant where timed, placed, durationCompared or keyed holds, instantKey where
	// keyed does, temporalValue and compareInstant where timed does, compareDuration where durationCompared does,
	// comparePrecisionDecimal where precisionCompared does, countDigits and its rules where one calls it, the
	// assertions rule where asserted holds, and integerOf where integral does.
	var stages string
	if pattern != "" || patterned {
		imports = append(imports, "regexp", xsderrPath)
		stages = patternRuleSource
	}
	if pattern != "" {
		stages += fmt.Sprintf(integerPatternSource, pattern)
	}
	if integerCompared || decimalCompared {
		imports = append(imports, "cmp")
	}
	if integerCompared || decimalCompared || bounded {
		imports = append(imports, xsderrPath)
		stages += boundRulesSource
	}
	if timed || placed || durationCompared || keyed {
		imports = append(imports, "math/big")
		stages += instantSource
	}
	if keyed {
		stages += instantKeySource
	}
	if timed {
		stages += compareInstantSource
	}
	if durationCompared {
		stages += compareDurationSource
	}
	if integerCompared {
		stages += compareIntegerSource
	}
	if decimalCompared {
		stages += compareDecimalSource
	}
	if precisionCompared {
		imports = append(imports, "cmp", "math/big", "strings")
		stages += fmt.Sprintf(comparePrecisionDecimalSource, goSource(goshape.PrecisionDecimalTarget()))
	}
	if counted {
		imports = append(imports, xsderrPath)
		stages += countDigitsSource
	}
	if asserted {
		imports = append(imports, xsderrPath)
		stages += assertionsRuleSource
	}
	if integral {
		imports = append(imports, "math/big")
		stages += integerOfSource
	}
	if slices.Contains(tested, castFaultsSource) {
		imports = append(imports, xsderrPath)
	}
	var src strings.Builder
	fmt.Fprintf(&src, "%s\n\npackage %s\n\nimport (\n", generatedHeader, pkg)
	// format.Source sorts the block and drops each repeated path
	// (ast.SortImports).
	for _, path := range imports {
		fmt.Fprintf(&src, "\t%q\n", path)
	}
	src.WriteString(")\n")
	src.WriteString(decodes.String())
	src.WriteString(parses.String())
	src.WriteString(entries.String())
	for _, s := range []struct {
		emit   bool
		source string
	}{{appended, appendSource}, {nonChar, nonCharSource}, {appended, escapeSource}, {roots, rootContentSource}, {children, elementOnlySource}, {nested || mixed || hold != nil || skipped || matched || characters || emptied || selects, nodeReaderSource}, {mixed, runReaderSource}, {pointers, pointToSource}, {copying, listLikeSource}, {wildcards || hold != nil || skipped, fmt.Sprintf(rawElementSource, raw.element, raw.attribute, raw.namespace)}, {hold != nil, held}, {skipped, rawSkippedOf(raw)}, {replayed, fmt.Sprintf(holdMatchSource, raw.element)}, {matched, leafContentSource}, {matched || characters, characterContentSource}, {nilTest != "", fmt.Sprintf(isNilledSource, nilTest)}, {emptied, noContentSource}, {tabled, idTableSource}, {selects, attributeOfSource}, {slices.Contains(tested, hasAttributeSource), hasAttributeSource}, {slices.Contains(tested, attributeIsSource), attributeIsSource}, {slices.Contains(tested, castSource), castSource}, {slices.Contains(tested, castFaultsSource), castFaultsSource}, {slices.Contains(tested, castIsSource), castIsSource}, {slices.Contains(tested, castPairIsSource), castPairIsSource}, {handing, handDownSource}, {armed, precision.source()}, {listed, listSource}, {stages != "", stages}, {collapsed, collapseSource}, {replaced, replaceSource}, {collapsed || replaced || children || listed, whiteSpaceSource}} {
		if s.emit {
			src.WriteString(s.source)
		}
	}
	out, err := format.Source([]byte(src.String()))
	if err != nil {
		return nil, fmt.Errorf("formatting %s: %w", fastFileName, err)
	}
	return out, nil
}

// rootEntry renders the DecodeN of a simpleRoot, a listRoot or a unionRoot:
// rootContent's document stage, binding root, the document element's start
// tag, where scoped holds or f is nillable, then whenEmptySource's statement
// of whenEmpty on lexical, the root's, then call, decodeN's call on lexical,
// which passes root.LookupPrefix where scoped holds, then, where entity is not
// empty, entity, the statements testing v, decodeN's value, against r,
// rootContent's Reader, as roleTests renders them; any of them failing
// being errUndecided with the result's zero value. Where f is nillable,
// rootContent passes over xsi:nil, a document element isNilled answers is
// nilled is the Nilled arm, and undecided where it holds a character (cvc-elt
// clause 3.2.3.1), whenEmpty not reaching it (clause 5.1), and v is returned
// in the Content arm.
func (f fastFunc) rootEntry(whenEmpty string, scoped bool, call, entity string) string {
	reader, root := "_", "_"
	if entity != "" {
		reader = "r"
	}
	if scoped || f.nillable != nil {
		root = "root"
	}
	var xsiNil, nilled string
	value := "v"
	if f.nillable != nil {
		xsiNil = ", " + xsiNilName
		nilled = fmt.Sprintf("\tnilled, ok := isNilled(root)\n\tif !ok || nilled && len(lexical) > 0 {\n\t\treturn zero, errUndecided\n\t}\n\tif nilled {\n\t\treturn %s{}, nil\n\t}\n", f.nillable.nilledArm())
		value = f.nillable.contentArm() + "{" + contentField + ": v}"
	}
	return fmt.Sprintf(`
%sfunc Decode%[2]s(data []byte) (%[9]s, error) {
	var zero %[9]s
	lexical, %[6]s, %[5]s, ok := rootContent(data, %[3]q, %[4]q%[10]s)
	if !ok {
		return zero, errUndecided
	}
%[11]s	v, err := %[7]s
	if err != nil {
		return zero, errUndecided
	}
%[8]s	return %[12]s, nil
}
`, f.entryHeader("Decode", "decodes"), f.name, f.element.Space, f.element.Local, reader, root, call, entity, f.result(), xsiNil, nilled+whenEmptySource(whenEmpty, "lexical", 1), value)
}

// xsiNilName is the argument admitted takes for xsi:nil on the start tag of an
// element of a nillable declaration.
const xsiNilName = `[2]string{xsiNamespace, "nil"}`

// entryUndecided and nestedUndecided are the results a decode function returns
// for what it does not decide: an entry DecodeN its result's zero value and
// errUndecided, and a nestedVariety's, a wildcardChild's, a nillableChild's or
// a tabledChild's decode function its type's zero value and ok false.
const (
	entryUndecided  = "zero, errUndecided"
	nestedUndecided = "zero, false"
)

// roleTest renders lexicalMapping.roleTests' statements for x, one value of
// identity role role, a string.
func roleTest(role identity, x, on, undecided string, indent int) string {
	tabs := strings.Repeat("\t", indent)
	switch {
	case role == entityIdentity:
		return fmt.Sprintf("%sif !r.HasUnparsedEntity(%s) {\n%[1]s\treturn %[3]s\n%[1]s}\n", tabs, x, undecided)
	case role == idIdentity && on != "":
		return fmt.Sprintf("%sif !%s.bind(%s) {\n%[1]s\treturn %[4]s\n%[1]s}\n", tabs, on, x, undecided)
	case role == idrefIdentity && on != "":
		return fmt.Sprintf("%s%s.refer(%s)\n", tabs, on, x)
	}
	return ""
}

// selfName and parentName are the idElement variables of a decode function:
// self, the element n it reads, which each decode function it calls for a
// child takes as its parent, and parent, a parameter, the element holding n.
const (
	selfName   = "self"
	parentName = "parent"
)

// self returns selfName, the idElement f's DecodeN records the document
// element's values on, where f is tabled, and "" otherwise.
func (f fastFunc) self() string {
	if f.tabled() {
		return selfName
	}
	return ""
}

// table renders the declaration of self, the document element of an idTable of
// its own, or, of a tableRoot or an anyTypeRoot, whose child's decode function
// or rawContent takes the document element's parent, an element holding that
// one, ahead of the token loop of f's DecodeN, "" where f is not tabled.
// entryContent is a closed sum, so the switch is STYLE T2's sealed-sum
// exception.
func (f fastFunc) table() string {
	if !f.tabled() {
		return ""
	}
	switch f.content.(type) {
	case tableRoot, anyTypeRoot:
		return "\t// self stands for the parent of the document element, outside the validation\n\t// root, on which nothing is recorded, of the document's ID/IDREF table.\n\tself := idElement{table: &idTable{}}\n"
	}
	return "\t// self is the document element, of the document's ID/IDREF table.\n\tself := idElement{table: &idTable{}}\n"
}

// tabled reports whether f's DecodeN decides cvc-id by an idTable: whether
// refers does of the document element's children, uses and attributeWildcard.
// Where refers does not, a document holds no reference and no ID value but the
// document element's own, so no table is needed. entryContent is a closed sum,
// so the switch is STYLE T2's sealed-sum exception; no other arm holds a use or
// a child of a role, fastFunction declining a simple type's (rootRole). An
// anyTypeRoot, whose rawContent takes the document element's parent, always
// needs one, and a tableRoot's child, which holds the document element's own
// values too, wherever its decode function takes its parent. A
// wildcardContent's needs one wherever the decode function of its match does.
func (f fastFunc) tabled() bool {
	switch c := f.content.(type) {
	case elementOnly:
		return refers(c.takers(), c.uses.uses, c.wildcard)
	case choiceContent:
		return refers(branchChildren(c.branches), c.uses.uses, c.held.attributeWildcard())
	case flattenedContent:
		return refers(branchChildren(c.reach.choices()), c.uses.uses, c.wildcard)
	case emptyContent:
		return refers(nil, c.uses.uses, c.wildcard)
	case simpleContentRoot:
		return refers(nil, c.uses.uses, c.wildcard)
	case anyTypeRoot:
		return true
	case wildcardContent:
		return takesParent(c.match())
	case tableRoot:
		return takesParent(c.child)
	}
	return false
}

// refers reports whether an element whose children are taken by children,
// whose attribute uses are uses and whose attributeWildcard is w, nil where it
// has none, may hold an xs:IDREF value, or holds a child whose decode function
// takes its parent.
func refers(children []contentParticle, uses []attributeUse, w *attributeWildcard) bool {
	return holdsRole(children, uses, w, idrefIdentity) || slices.ContainsFunc(children, takesParent)
}

// records reports whether a decode function of such an element as refers reads
// declares self: whether refers does, or the element may hold an xs:ID value.
func records(children []contentParticle, uses []attributeUse, w *attributeWildcard) bool {
	return refers(children, uses, w) || holdsRole(children, uses, w, idIdentity)
}

// holdsRole reports whether an element refers reads may hold a value of identity
// role role that its own decode function maps: a use's, a match's of w, or that
// of a leafChild or a unionChild among children, a sumChild's members and, at any depth,
// the children of a groupSlot's branches among them. contentParticle is a
// closed sum, so the switch is STYLE T2's sealed-sum exception.
func holdsRole(children []contentParticle, uses []attributeUse, w *attributeWildcard, role identity) bool {
	if w.hasRole(role) || slices.ContainsFunc(uses, func(u attributeUse) bool { return u.hasRole(role) }) {
		return true
	}
	return slices.ContainsFunc(children, func(p contentParticle) bool {
		switch p := p.(type) {
		case leafChild:
			return p.value.plays(role)
		case unionChild:
			return p.plays(role)
		case sumChild:
			return holdsRole(p.members(), nil, nil, role)
		case groupSlot:
			return holdsRole(branchChildren(p.alternatives()), nil, nil, role)
		}
		return false
	})
}

// takesParent reports whether the decode function of a child of p, or of one of
// a sumChild's members or, at any depth, of the children of a groupSlot's branches, takes the
// idElement of its parent: where it records a value on it, a nillableChild's or a tabledChild's,
// a wildcardChild's leafMatch's or a nestedSimple's, or has its own children or attributes
// record one, which of a nestedChild's type of any other content is the fact nestedTable.close
// fixed, as it answers of every wildcardChild with a complexMatch, whose content may hold that
// very wildcardChild, and of each child holdsRaw answers for, rawContent taking it whatever its
// rawHold records, which names every match, those nestedTable.close is asked in the midst of
// finding among them. Each decode function and every call of it ask this, so its source is the
// same from every caller. contentParticle and nestedVariety are closed sums, so the switch and
// the assertion are STYLE T2's sealed-sum exception.
func takesParent(p contentParticle) bool {
	if holdsRaw(p) {
		return true
	}
	switch p := p.(type) {
	case wildcardChild:
		matches := p.decision.matchList()
		return len(matches.complex) > 0 || slices.ContainsFunc(matches.leaves, func(m wildcardMatch) bool {
			mc, isLeaf := m.content.(leafMatch)
			return isLeaf && mc.mapped().plays(idIdentity)
		})
	case nestedChild:
		if n, isSimple := p.typ.content.(nestedSimple); isSimple {
			return n.takesParent()
		}
		return p.typ.takesParent
	case nillableChild:
		return readOnParent([]contentParticle{p.content})
	case tabledChild:
		return readOnParent(p.children())
	case sumChild:
		return slices.ContainsFunc(p.members(), takesParent)
	case groupSlot:
		return slices.ContainsFunc(branchChildren(p.alternatives()), takesParent)
	}
	return false
}

// readOnParent reports whether a decode function that reads an element of one
// of children itself, by contentRead, takes the idElement of its parent: where
// it records a leaf's or a union's value on it or that child's own decode
// function takes it.
func readOnParent(children []contentParticle) bool {
	return slices.ContainsFunc(children, takesParent) || holdsRole(children, nil, nil, idIdentity) || holdsRole(children, nil, nil, idrefIdentity)
}

// takesInherited reports whether the decode function of a child of p, or of one
// of a sumChild's members or, at any depth, of the children of a groupSlot's
// branches, takes that child's [inherited attributes] (§3.3.5.6): a tabledChild's,
// whose {test}s read them, and that of any element holding one such at any
// depth, which hands them down, the fact nestedTable.close fixed of a
// nestedChild's type. A wildcardChild's never does: admissionOf
// gives no match whose content takes them. As takesParent's, its answer is of the
// child alone, so a decode function is the same from every caller, whether or
// not that caller has any attribute to hand down. contentParticle is a closed
// sum, so the switch is STYLE T2's sealed-sum exception.
func takesInherited(p contentParticle) bool {
	switch p := p.(type) {
	case tabledChild:
		return true
	case nestedChild:
		return p.typ.takesInherited
	case nillableChild:
		return takesInherited(p.content)
	case sumChild:
		return slices.ContainsFunc(p.members(), takesInherited)
	case groupSlot:
		return slices.ContainsFunc(branchChildren(p.alternatives()), takesInherited)
	}
	return false
}

// handedName and inheritedName are the []namedAttribute variables of a decode
// function: handed, the [inherited attributes] of the children of the element n
// it reads, and inherited, a parameter, n's own.
const (
	handedName    = "handed"
	inheritedName = "inherited"
)

// calledOn is which element a decode function calls another on, and so which of
// its variables it passes on: its own idElement and the attributes it hands
// down, or those it was given. The zero value is invalid (STYLE T1).
type calledOn uint8

const (
	// heldElement is a child of the element the caller reads.
	heldElement calledOn = iota + 1
	// sameElement is the very element the caller reads.
	sameElement
)

// contextParameters renders the parameters behind r and n of a decode function:
// its element's parent, where parent, what takesParent answers of the function's
// particle, holds, and its [inherited attributes], where inherited, what
// takesInherited does, holds.
func contextParameters(parent, inherited bool) string {
	var b strings.Builder
	if parent {
		b.WriteString(", " + parentName + " idElement")
	}
	if inherited {
		b.WriteString(", " + inheritedName + " []namedAttribute")
	}
	return b.String()
}

// childArguments renders the arguments, contextParameters', of a call of p's
// decode function on the reader r and the start tag n, of the element on.
func childArguments(p contentParticle, on calledOn) string {
	parent, inherited := selfName, handedName
	if on == sameElement {
		parent, inherited = parentName, inheritedName
	}
	arguments := "r, n"
	if takesParent(p) {
		arguments += ", " + parent
	}
	if takesInherited(p) {
		arguments += ", " + inherited
	}
	return arguments
}

// handsDown reports whether handedSource, of an element whose children are taken
// by children, calls handDown: whether one of them takes its [inherited
// attributes] and the element's type gives it an attribute to hand down.
func handsDown(children []contentParticle, uses []attributeUse, w *attributeWildcard) bool {
	names, _ := handedAttributes(uses, w)
	return len(names) > 0 && slices.ContainsFunc(children, takesInherited)
}

// handedAttributes returns the attributes an element of a type whose attribute
// uses are uses and whose attributeWildcard is w, nil where it has none, hands
// down (key-p-inherited), as elements of the two literals handedSource renders:
// names, the expanded name of each inheritable use and of each match of w whose
// declaration is inheritable, w refusing or passing raw any other attribute a
// top-level declaration names; and supplied, each inheritable absentSupplied use
// with its {lexical form} (§3.4.5.1), in the order of uses. absence is a closed
// sum, so the assertion is STYLE T2's sealed-sum exception.
func handedAttributes(uses []attributeUse, w *attributeWildcard) (names, supplied []string) {
	name := func(n xsd.QName) string { return fmt.Sprintf("{%q, %q}", n.Space, n.Local) }
	for _, u := range uses {
		if !u.inheritable {
			continue
		}
		names = append(names, name(u.name))
		if a, isSupplied := u.absent.(absentSupplied); isSupplied {
			supplied = append(supplied, fmt.Sprintf("{name: [2]string%s, value: %q}", name(u.name), a.lexical))
		}
	}
	if w == nil {
		return names, supplied
	}
	for _, m := range w.matches {
		if m.inheritable {
			names = append(names, name(m.name))
		}
	}
	return names, supplied
}

// handedSource renders the statement a decode function runs, once its element's
// start tag n is read, to set the variable handed, by op, := or =, for an element
// whose children are taken by children and whose type is as handsDown's, "" where
// no child takes it: handDown's composition of the attributes the element hands
// down with received, its own [inherited attributes], or received itself where it
// hands down none. It is the one renderer of that composition.
func handedSource(children []contentParticle, uses []attributeUse, w *attributeWildcard, op, received string) string {
	if !slices.ContainsFunc(children, takesInherited) {
		return ""
	}
	names, supplied := handedAttributes(uses, w)
	if len(names) == 0 {
		return fmt.Sprintf("\t%s %s %s\n", handedName, op, received)
	}
	defaults := "nil"
	if len(supplied) > 0 {
		defaults = "[]namedAttribute{" + strings.Join(supplied, ", ") + "}"
	}
	return fmt.Sprintf("\t%s %s handDown(n, [][2]string{%s}, %s, %s)\n", handedName, op, strings.Join(names, ", "), defaults, received)
}

// handedDeclaration renders the declaration of handed ahead of the token loop of
// a DecodeN whose document element's children are taken by children, "" where
// none takes it; handedSource then sets it from the document element's start tag.
func handedDeclaration(children []contentParticle) string {
	if !slices.ContainsFunc(children, takesInherited) {
		return ""
	}
	return "\t// handed is the [inherited attributes] of the document element's children.\n\tvar " + handedName + " []namedAttribute\n"
}

// selfSource renders the declaration of self in a decode function whose
// element's own values, or whose children's decode functions, read it, which
// records answers, "" otherwise: a new element, whose parent the function's
// caller passes.
func selfSource(records bool) string {
	if !records {
		return ""
	}
	return "\t" + selfName + " := " + parentName + ".child()\n"
}

// decodeSource renders decodeN, N n, whose doc comment is header, a function
// mapping a lexical as l states and returning list, the Go source of a slice of
// what item returns: item is the function mapping each of the list's items, and
// parse names the Emitter's function a check's declaration may read, as
// listCheck.source states it. It precedes it, where l has patterns, by the
// variable patternsN holding them, compiled by regexp.MustCompile from each
// one's source. The function first, where l has patterns, collapses the
// lexical's whiteSpace and matches the result against each of them in order,
// returning nil and an error charging cvc-pattern-valid for the first it fails;
// it then makes a non-nil list with room for each item countItems counts,
// appends the value item maps each item nextItem finds to, in order, returning
// nil and the first error item returns, and then runs each of l's checks in
// order, returning nil and an error charging that check's rule for the first it
// fails, each check's declaration following patternsN. It also returns the
// import paths the checks use.
func (l listLeaf) decodeSource(header, n, list, item string, parse func(leaf) string) (string, []string) {
	var patterns, match strings.Builder
	if len(l.patterns) > 0 {
		fmt.Fprintf(&patterns, "\n// patterns%s holds the pattern facets of decode%[1]s's list type, one per\n// derivation step, each translated to RE2 at code generation time.\nvar patterns%[1]s = []*regexp.Regexp{\n", n)
		for _, re := range l.patterns {
			fmt.Fprintf(&patterns, "\tregexp.MustCompile(%q),\n", re.String())
		}
		patterns.WriteString("}\n")
		fmt.Fprintf(&match, "\tnormalized := collapseWhiteSpace(lexical)\n\tfor _, pattern := range patterns%s {\n\t\tif !pattern.Match(normalized) {\n\t\t\treturn nil, xsderr.New(rulePatternValid, xsderr.Loc{}, %q, normalized)\n\t\t}\n\t}\n", n, "the list %q matches no member of one of its type's pattern facets, but cvc-pattern-valid requires one to match")
	}
	var checks strings.Builder
	var imports []string
	for _, s := range l.checks {
		decl, test, paths := s.source(n, list, parse)
		patterns.WriteString(decl)
		checks.WriteString(test)
		imports = append(imports, paths...)
	}
	return patterns.String() + fmt.Sprintf(`
%[1]sfunc decode%[2]s(%[6]s) (%[7]s, error) {
%[5]s	v := make(%[7]s, 0, countItems(lexical))
	for item, rest := nextItem(lexical); len(item) > 0; item, rest = nextItem(rest) {
		s, err := %[3]s
		if err != nil {
			return nil, err
		}
		v = append(v, s)
	}
%[4]s	return v, nil
}
`, header, n, l.item.call(item, "item", "lookup"), checks.String(), match.String(), l.item.parameters(), list), imports
}

// unionBody renders the parameters, results and body of a decode function of c
// returning result, the chain of c's i-th variant mapped by the function
// variants[i] and, where its members hold a form, its enumerationChain by
// enumerations[i], "" where they hold none, and, where c's fixed holds it, its
// chain ending in that value's stage by fixed[i], "" where it does not, and c's
// patterns held by the variables patterns names, in order. Its parameters are
// c's, and it passes the lookup among them to the scoped variants' functions
// alone, a stage of an enumerations or a fixed function never being a scoped
// variant's (unionEnumerationOf, unionConstrainedBy). The function runs
// them in the order, and on the errors, the package doc's "# The Emitter seam"
// states for a union's fast function: a variant whose function returns a nil
// error is chosen, a pattern matches the lexical as its whiteSpace stage
// normalizes it, and a variant of no enumeration function, where c's type has
// an enumeration facet, fails it, charging cvc-enumeration-valid; a variant of
// no fixed function, where c has a fixed, fails that, by its owner's charge; a
// value every variant's function rejects is charged cvc-datatype-valid clause
// 2.3; and a failure returns result's zero value. It names no function of its
// own, so the body is the same from every caller.
func (c unionLeaf) unionBody(result string, variants, enumerations, fixed, patterns []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "(%s) (%s, error) {\n\tvar zero %[2]s\n", c.parameters(), result)
	for i, v := range c.variants {
		call := v.leaf.call(variants[i], "lexical", "lookup")
		// failed is true where the enumeration facet fails every value of v,
		// which the function then never returns, so it holds none.
		failed := enumerations[i] == "" && c.enumerated()
		// mismatched is true where c's fixed does.
		mismatched := fixed[i] == "" && c.fixed != nil
		switch {
		case !failed && !mismatched:
			fmt.Fprintf(&b, "\tv%d, err := %s\n\tif err == nil {\n", i, call)
		case i == 0:
			fmt.Fprintf(&b, "\t_, err := %s\n\tif err == nil {\n", call)
		default:
			fmt.Fprintf(&b, "\t_, err = %s\n\tif err == nil {\n", call)
		}
		if len(patterns) > 0 {
			switch v.whiteSpace() {
			case collapseWS:
				b.WriteString("\t\tnormalized := collapseWhiteSpace(lexical)\n")
			case replaceWS:
				b.WriteString("\t\tnormalized := replaceWhiteSpace(lexical)\n")
			default:
				b.WriteString("\t\tnormalized := lexical\n")
			}
		}
		for _, p := range patterns {
			fmt.Fprintf(&b, "\t\tif !%s.Match(normalized) {\n\t\t\treturn zero, xsderr.New(rulePatternValid, xsderr.Loc{}, %q, normalized)\n\t\t}\n", p, "%q matches no member of one of its union type's pattern facets, but cvc-pattern-valid requires one to match")
		}
		// checked renders the test of v's value by function, where there is one.
		checked := func(function string) {
			if function != "" {
				fmt.Fprintf(&b, "\t\tif _, err := %s(lexical); err != nil {\n\t\t\treturn zero, err\n\t\t}\n", function)
			}
		}
		checked(enumerations[i])
		switch {
		case failed:
			fmt.Fprintf(&b, "\t\t// ruleEnumerationValid is enumeration Valid (Datatypes §4.3.5.4).\n\t\tconst ruleEnumerationValid xsderr.Rule = \"cvc-enumeration-valid\"\n\t\treturn zero, xsderr.New(ruleEnumerationValid, xsderr.Loc{}, %q, lexical)\n", "%q is not equal to any member of its union type's enumeration facet, none of which is of its basic member's primitive, but cvc-enumeration-valid requires it to be equal or identical to one")
		case mismatched:
			declared, returned := c.fixed.value.owner.charge("zero", "lexical")
			b.WriteString(declared + returned)
		default:
			checked(fixed[i])
			fmt.Fprintf(&b, "\t\treturn %s(v%d), nil\n", v.name, i)
		}
		b.WriteString("\t}\n\tif _, rejected := xsderr.RuleOf(err); !rejected {\n\t\treturn zero, err\n\t}\n")
	}
	fmt.Fprintf(&b, "\t// ruleDatatypeValid is Datatype Valid (Datatypes §4.1.4).\n\tconst ruleDatatypeValid xsderr.Rule = \"cvc-datatype-valid\"\n\treturn zero, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, %q, lexical)\n}\n", "%q is Datatype Valid with respect to no basic member of its union type, but cvc-datatype-valid clause 2.3 requires one")
	return b.String()
}

// elementOnlyEntry renders the DecodeN of c, an elementOnly whose j-th attribute use's value is
// mapped by the function uses[j], the leaf of the k-th of its attributeWildcard's matches by
// matches[k], and whose takers, each elementChild in order, those of a groupSlot's alternatives'
// children in its place, by particles in that order: a leafChild's leaf by its staged function
// where it is not bare and the Emitter's function otherwise, a list by its own, a unionChild by
// its union's decode function, an anyTypeChild by rawContent, a nestedChild by its nestedVariety's
// decode function, a nillableChild and a tabledChild by its own, a sumChild's k-th member, by its
// own arm, by the k-th name of the sumChild's element, and its open's child by its own decode
// function, in the last element. By admitted and, in element-only content, whiteSpaceOnly it
// decides the documents the package doc's "# The Emitter seam" states for a complex type, and
// every other document errUndecided with the zero value of f's result; its locals and its end are
// f's locals' and finish's. The document element's start tag is admitted by startTest, and its
// attributes read as startSource renders them, after nilledStart's statements, with startTest's
// cases for c's attributeWildcard, where it has one, each value of the raw-content struct
// attribute, and its children matched to its particles as c's sequenceContent's source renders it,
// its open's cases around that source's, each held by types. A decided document's value holds, in
// each use's field, what startSource sets it to, and, in each particle's field, what that source
// does, the variables it reads declared before the loop as its locals, ahead of f's table.
func (f fastFunc) elementOnlyEntry(c elementOnly, uses, matches []string, particles [][]string, attribute string, types childTypes) string {
	children := c.content.particles()
	locals, starts, ends, complete := c.content.source(particles, c.open != nil, f.self(), entryUndecided, types)
	m := childMatching{mixed: types.mixed != nil, children: children, locals: locals, index: c.content.index(), starts: c.open.cases(starts, particles, entryUndecided, types), ends: ends, complete: complete}
	return f.matchingEntry(m, c.uses, c.wildcard, uses, matches, attribute)
}

// childMatching is how a decode function matches its element's children:
// mixed, whether they stand in mixed content, whose character data the
// function holds and does not test; the particles they match, each choice's
// branches' children in its place, and the source that matches them,
// rendered around childSwitch's loop: locals, declarations read after the
// loop's own variables' or by the loop, starts and ends, the cases
// childSwitch takes; index, the declarations of the variables that place a
// child among the particles or record which of them the children matched;
// and complete, the tests and statements once the element's end tag is read.
type childMatching struct {
	mixed                                 bool
	children                              []contentParticle
	locals, index, starts, ends, complete string
}

// matchingEntry renders the DecodeN of a complex type of element-only or
// mixed content whose children m matches, whose {attribute uses} attributes,
// mapped by the functions uses, and {attribute wildcard} wildcard, nil for
// none, whose matches' leaves the functions matches map, each held as a value
// of the raw-content struct attribute, are read as startSource renders them
// from the document element's start tag, which startTest admits, after
// nilledStart's statements, textSource's following where m is mixed. m's
// index variable is particle, and m's complete the tests finish takes; what m
// does not decide is errUndecided with the zero value of f's result.
func (f fastFunc) matchingEntry(m childMatching, attributes attributeSet, wildcard *attributeWildcard, uses, matches []string, attribute string) string {
	start, cases := f.startTest(attributes.uses, wildcard, matches, attribute)
	buffer, loop, assertions := childSwitch("particle", fmt.Sprintf("\t\t\tcase depth == 0 && %s:\n%s", start, f.nilledStart(attributes, uses, cases)+startSource(attributes, uses, cases, false, f.self(), entryUndecided)+handedSource(m.children, attributes.uses, wildcard, "=", "nil")+textSource(m.mixed, entryUndecided))+m.starts, m.ends, entryUndecided, attributes, m.children, m.mixed, true)
	return fmt.Sprintf(`
%[1]sfunc Decode%[2]s(data []byte) (%[4]s, error) {
%[9]s%[7]s	r := xmltree.NewReader("", bytes.NewReader(data))
%[10]s	// depth is 0 outside the document element, 1 in it and 2 in a child.
	depth := 0
%[8]s%[6]s	for {
		n, err := %[11]s
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return zero, errUndecided
		}
%[3]s	}
%[5]s}
`, f.entryHeader("Decode", "decodes"), f.name, loop, f.result(), f.finish(m.complete+assertions), buffer, m.locals+f.table()+handedDeclaration(m.children), m.index, f.locals(), runsSource(m.mixed), nextToken(m.mixed))
}

// indexSource renders the declaration of the index particle a decode function
// matching its element's children to children, a sequence's particles, by
// particleSource or heldSource reads, "" where nothing reads it: no child can
// match any of them (matchable), so no start case tests it, and every one is
// optional, so no test of the last one does.
func indexSource(children []contentParticle) string {
	if !matchable(children) && !slices.ContainsFunc(children, func(c contentParticle) bool { return !c.occurrence().optional() }) {
		return ""
	}
	return indexDeclaration
}

// indexDeclaration is the declaration of the index particle, of a sequence's
// decode function, of an all's and of a flattenedReach's.
const indexDeclaration = "\t// particle is the index, in {particles} order, of the particle the last\n\t// child matched, -1 before the first child.\n\tparticle := -1\n"

// seenSource renders the declarations of the variables a decode function
// matching its element's children to children, an all's particles, by allSource
// reads: the index particle, where a child can match one of them (matchable),
// so that a start case sets it and reads it back; and the presence set seen,
// where one can or one of them is not optional, whose absence complete tests,
// "" for each otherwise.
func seenSource(children []elementChild) string {
	var index string
	if matchable(asParticles(children)) {
		index = indexDeclaration
	}
	if index == "" && heldWhole(children) == -1 {
		return ""
	}
	return index + fmt.Sprintf("\t// seen holds, at the index of each particle, whether a child matched it.\n\tvar seen [%d]bool\n", len(children))
}

// matchable reports whether a child can match one of children, whatever
// precedes it: false of a sumChild of no branch and of a groupSlot whose
// branches hold none but such ones. contentParticle is a sealed sum, so the switch is
// STYLE T2's sealed-sum exception.
func matchable(children []contentParticle) bool {
	return slices.ContainsFunc(children, func(c contentParticle) bool {
		switch c := c.(type) {
		case sumChild:
			return len(c.branches) > 0
		case groupSlot:
			return matchable(branchChildren(c.alternatives()))
		}
		return true
	})
}

// uniqueTests renders each of uniques, a unique's or a key's stage, its keyrefs'
// among it, in order, as uniqueStage.source renders it over the value of the
// element its declaration governs, the variable root, an element that fails one
// returning undecided.
func uniqueTests(uniques []uniqueStage, root, undecided string) string {
	var b strings.Builder
	for i, u := range uniques {
		b.WriteString(u.source(i, root, undecided))
	}
	return b.String()
}

// particleSource renders how a decode function of an element whose type's
// particles, of element-only or mixed content, are children, each
// elementChild's values, those of a groupSlot's alternatives' children in its
// place, mapped by the next of fns as elementOnlyEntry's particles are, matches
// that element's children, each particle's field that of the variable recv,
// each undecided element returning undecided: locals, the declarations of the
// variables a groupSlot reads, which its caller renders before the loop, ""
// where children hold no groupSlot; starts, the startCases of its switch on a
// start tag n read at depth 1, the element's own, each admitting a child for
// one particle, or, where children hold a wildcardChild (holdsWildcard),
// refusing one, by refusalCases; ends, the cases of its switch on particle once
// the end tag of a leafChild's, a unionChild's or a sumChild's gathered
// member's child is read; and complete, the tests, once the element's end tag
// is read, that every particle after the last child's is optional, "" where
// every particle is, and that each particle's field holds its {min occurs}
// (particle.short), which heldSource renders in its own place. It tracks the
// particle the last child matched by its index in {particles} order, -1 before
// the first child: a child matches, by the start test childCases renders for
// that particle, the particle at that index again where it is repeated and its
// field holds fewer values than its {max occurs} (particle.room), or a particle
// after that index where every particle between the two is optional, or the
// element is undecided. The index skips only optional particles and counts no
// child, a repeated particle's field counting its own: of each particle a
// decided element holds at least {min occurs} children and, where its {max
// occurs} is a number, at most {max occurs} (cvc-accept clauses 2.1 and 2.2).
// Two element particles may admit one expanded name, a sumChild its members',
// and the match, here and wherever start cases are rendered for particles, is
// sound over them for two reasons. No child has two element particles that may
// take it on a path that is valid so far (cos-nonambig §3.8.6.4). And where the
// start cases of two of one name both hold, the particle that holds the child
// ahead has fewer children than its {min occurs}, or the group occurrence in
// hand lacks children another particle of it requires, as after b in ((b, a)?,
// a), or the two would compete. The case of that particle, or of one of that
// occurrence, comes first, startCases keeping element cases in {particles}
// order, a groupSlot's at its place, and one that continues an occurrence ahead
// of one that opens the next. A child it refuses, which the later particle may
// admit, one being nillable and the other not, leaves the particle short or the
// occurrence not whole, and so the element undecided (particle.short,
// heldShort, choiceMatch.store). A repeated particle's children are
// consecutive, each appended to its field, so the field's length is the run's,
// whole once the end tag is read, since the index returns to no particle it
// left; so, of element particles alone, the rule is sound and decides every
// valid element. A wildcardChild shares names with other particles: a child an
// element particle admits by name at the index is that one's, by
// startCases.source's order and refusalCases, whatever its attributes, and no
// two wildcard particles are live for one name (cos-nonambig §3.8.6.4), so the
// rule stays sound; but a child that fills a wildcardChild short of its {min
// occurs} while an element particle behind it takes the name leaves the element
// undecided. Of element-only content, and of mixed content as the Element
// types.store pairs with a Tail, a leafChild's field holds what its value's
// function maps the character content of each child it matched to, stored as
// leafChild.assign renders it, its roleTests' statements run on it as soon as
// it is mapped, recording an ID or IDREF value on the idElement self names, ""
// for none, as each child's decode function that takesParent answers takes it;
// a unionChild's field holds what its union's decode function maps that content
// to, so tested, appended in document order where the particle repeats and itself
// otherwise, nil, its sealed interface's zero value, standing for an absent
// optional child; an anyTypeChild's, a nestedChild's, a nillableChild's and a
// tabledChild's hold what rawContent, of the raw-content struct types.anyType,
// converted to the anyTypeChild's goType where that is another, or the
// nestedVariety's, the nillableChild's or the tabledChild's decode function
// returns, called on the reader r and n as soon as n is admitted, that function
// reading through the child's end tag, so the switch on particle never meets
// its index: each appended in document order where the particle is repeated, a
// pointer to it where it is optional and not repeated, but a sealed
// interface's, a Nillable's among them, itself, and itself otherwise; and a
// sumChild's holds the branch struct of the member the child names, holding
// what that member's own arm does, as sumChild.cases renders it. A groupSlot at
// index i, which no heldSequence holds, is one particle, optional where its
// {min occurs}, as emptiableOccurs lowers it, is 0, so the index skips it
// exactly where its group may match no child (cvc-accept clause 3.1,
// cos-choice-range); the leaf k of its choiceMatch, a particle of an
// alternative of it, is a particle at i too, its field that of the variable
// cIbJ of alternative J's struct, J 0 of a sequenceSlot, or of the variable of
// a slot's below it (choiceMatch.place), its cases choiceMatch.slotCases',
// which record k in the variable choiceI, or sequenceI of a sequenceSlot, -1
// before the first child: a child matching leaf k is admitted where the index
// rule admits one for the slot and the group may begin with k, or where
// particle is i and choiceI is a leaf k may follow within an occurrence, or k
// itself, k repeated and its field holding fewer values than its {max occurs},
// so the children of one occurrence are those of one alternative alone, in its
// order (cvc-accept clause 3.3, §3.8.4.1.1, §3.8.4.1.2), or, the slot repeated,
// where particle is i, no such case holds and the group may begin with k, the
// child then opening the next occurrence, the last one whole and stored and its
// {max occurs} admitting one more (slotCases); a child that may both continue
// an occurrence and open the next is one "# Particles" flattens the group for
// or, of a run of a fixed length, continues below that length and opens only at
// it, so an element decided has the one partition this finds, and the match is
// sound over particles of one name as above; once complete passes, the switch
// on choiceI, choiceMatch.store's, tests that the last occurrence may end with
// that leaf and that each field of cIbJ holds its {min occurs} (particle.short)
// and stores cIbJ into the slot's field by groupSlot.set, which a slot no child
// entered leaves nil, the empty match's value, and that field is then held to
// the slot's {min occurs} (particle.short; cvc-accept clause 3.1). A choice of
// no particle, which sequenceTerms admits only where it may be absent, has no
// leaf, no case and no variable. The index may pass a slot whose occurrence is
// not whole, and that switch then finds it so, since no later child returns to
// it. Where refuses is true, children being those of a type with an
// openContent, or children hold a wildcardChild, refusalCases' follow each
// start case, under its test.
func particleSource(children []contentParticle, fns [][]string, recv string, refuses bool, self, undecided string, types childTypes) (locals string, starts startCases, ends, complete string) {
	refuses = refuses || holdsWildcard(children)
	var l, e, short, store strings.Builder
	// required is the index of the last particle before i that is not
	// optional, -1 where there is none: the least index a child matching the
	// particle at i may follow.
	required := -1
	// next is the index into fns of the functions of the next elementChild,
	// each of a groupSlot's choiceLeaves taking one.
	next := 0
	for i, c := range children {
		p := c.occurrence()
		follows := indexWithin(required, i-1)
		switch c := c.(type) {
		case groupSlot:
			term := "choice"
			if _, isSequence := c.(sequenceSlot); isSequence {
				term = "sequence"
			}
			m := matchedChoice(c.alternatives(), term+strconv.Itoa(i), fmt.Sprintf("c%db", i))
			if len(m.leaves) == 0 {
				// No child matches a choice of no particle, whose field
				// stays nil.
				break
			}
			cases, end := m.slotCases(c, i, follows, fns[next:next+len(m.leaves)], recv, refuses, self, undecided, types)
			fmt.Fprintf(&l, "\t// %[2]s%[1]d is the index, in {particles} order depth-first, of the element\n\t// particle of the %[2]s at %[1]d its last child matched, -1 before the first.\n\t%[2]s%[1]d := -1\n%[3]s", i, term, m.locals())
			store.WriteString(m.store(func(value string) string { return c.set(recv, value) }, false, "\t", undecided))
			store.WriteString(p.short(recv, "\t", undecided))
			next += len(m.leaves)
			starts.join(cases)
			e.WriteString(end)
		case elementChild:
			room := p.room(recv)
			switch {
			case p.repeated() && room == "":
				follows = indexWithin(required, i)
			case p.repeated():
				follows = fmt.Sprintf("(%s || particle == %d%s)", follows, i, room)
			}
			start, end := childCases(c, indexMark(i), i, follows, "", fns[next], receiver{name: recv}, self, undecided, types)
			next++
			starts.file(c, start, follows, refuses, undecided)
			e.WriteString(end)
			short.WriteString(p.short(recv, "\t", undecided))
		}
		if !p.optional() {
			required = i
		}
	}
	// complete tests no index where no particle is required, or there is
	// none, and is written != where the last particle that is not optional is
	// the last, which no index exceeds.
	switch {
	case required == -1:
	case required == len(children)-1:
		complete = fmt.Sprintf("\tif particle != %d {\n\t\treturn %s\n\t}\n", required, undecided)
	default:
		complete = fmt.Sprintf("\tif particle < %d {\n\t\treturn %s\n\t}\n", required, undecided)
	}
	return l.String(), starts, e.String(), complete + short.String() + store.String()
}

// choiceMatch is how a decode function matches its element's children to the
// alternatives of a choice, a choiceContent's, a nestedChoice's or a
// groupSlot's, a sequenceSlot's one alternative standing for a choice of it:
// branches, the alternatives; leaves, the choiceLeaf of each element and
// wildcard particle of theirs, at any depth, in {particles} order depth-first,
// so in the order particleFunctions names their functions; state, the variable
// holding the index in leaves the last child of the group matched, -1 before the
// first; prefix, which names the variable holding the struct of alternative k,
// prefix followed by k; and slots, the variables holding that of an alternative
// of a groupSlot below branches. Only matchedChoice constructs one.
type choiceMatch struct {
	branches      []choiceBranch
	state, prefix string
	leaves        []choiceLeaf
	slots         []slotBranch
}

// choiceLeaf is one element or wildcard particle of a choiceMatch, child, of the
// alternative at index branch, whose field is that of recv's variable; first and
// last, whether an occurrence of the choice may begin and may end with a child of
// it, every other particle's {min occurs} counted but its own not
// (particle.short); and after, the indices of the leaves whose child one of its
// own may follow within an occurrence, but itself, ascending. The leaves and
// their after are the ·paths· through the choice (§3.8.4.1 key-path), since each
// group below branches occurs at most once, a groupSlot that repeats being no
// choiceBranch's child (groupPlace), and only a leaf repeats, or the group
// itself, whose next occurrence begins at a first leaf again (slotCases,
// choiceSource).
type choiceLeaf struct {
	child       elementChild
	branch      int
	recv        receiver
	first, last bool
	after       []int
}

// slotBranch is an alternative of a groupSlot below a choiceMatch's branches: the
// variable name, of its struct, held; and branch, the index of the choiceMatch's
// alternative it lies in.
type slotBranch struct {
	name   string
	held   choiceBranch
	branch int
}

// matchedChoice returns the choiceMatch of branches, a choice's alternatives,
// over the variables state and prefix name.
func matchedChoice(branches []choiceBranch, state, prefix string) choiceMatch {
	m := choiceMatch{branches: branches, state: state, prefix: prefix}
	for k, b := range branches {
		first, last := m.place(b, k, receiver{name: prefix + strconv.Itoa(k)})
		for _, i := range first {
			m.leaves[i].first = true
		}
		for _, i := range last {
			m.leaves[i].last = true
		}
	}
	return m
}

// place appends to m's leaves those of b, an alternative held by recv's variable,
// itself m's k-th or below it, and to its slots those below b, and returns the
// indices of the leaves an occurrence of b may begin and may end with: a leaf
// follows those the particles ahead of its own may end with, back to the last one
// that is not optional (§3.8.4.1.1 sec-sequences), and each of a groupSlot's
// alternatives stands in the slot's place (§3.8.4.1.2 sec-choices), an optional
// slot leaving the ones ahead of it to be followed too. A slot's alternative's
// child is stored, as soon as it is in its own variable's field, into the slot's
// field by groupSlot.set, a sequenceSlot's as its variable's address, and so
// outward to m's k-th variable, whose value so holds the slot's last alternative
// matched. A slot's alternative no child can match (matchable) gets no variable,
// which no statement would read. contentParticle is a sealed sum, so the switch
// is STYLE T2's sealed-sum exception.
func (m *choiceMatch) place(b choiceBranch, k int, recv receiver) (first, last []int) {
	leading := true
	for j, c := range b.children {
		var begins, ends []int
		switch c := c.(type) {
		case elementChild:
			begins, ends = []int{len(m.leaves)}, []int{len(m.leaves)}
			m.leaves = append(m.leaves, choiceLeaf{child: c, branch: k, recv: recv})
		case groupSlot:
			for n, inner := range c.alternatives() {
				held := receiver{name: fmt.Sprintf("%sc%db%d", recv.name, j, n)}
				held.outward = fmt.Sprintf("\n\t\t\t\t%s%s", c.set(recv.name, held.name), recv.outward)
				if matchable(inner.children) {
					m.slots = append(m.slots, slotBranch{name: held.name, held: inner, branch: k})
				}
				f, l := m.place(inner, k, held)
				begins, ends = append(begins, f...), append(ends, l...)
			}
		}
		for _, i := range begins {
			m.leaves[i].after = append(m.leaves[i].after, last...)
		}
		if leading {
			first = append(first, begins...)
		}
		if !c.occurrence().optional() {
			leading, last = false, nil
		}
		last = append(last, ends...)
	}
	return first, last
}

// locals renders the declarations of the variables holding m's branch structs,
// those of slots after the branches', under a comment stating their names.
func (m choiceMatch) locals() string {
	var b strings.Builder
	for k, branch := range m.branches {
		fmt.Fprintf(&b, "\tvar %s%d %s\n", m.prefix, k, branch.name)
	}
	if len(m.slots) > 0 {
		b.WriteString("\t// PcJbK, P a variable above or here, holds the struct of the alternative at\n\t// index K, 0 of a sequence, of the model group P's field at index J holds.\n")
	}
	for _, s := range m.slots {
		fmt.Fprintf(&b, "\tvar %s %s\n", s.name, s.held.name)
	}
	return b.String()
}

// continues renders the test, over m's state, that a child of m's leaf i may
// follow the last one within its occurrence of the choice: that one's leaf is one
// of i's after, or i itself where i is repeated and its field holds fewer values
// than its {max occurs} (particle.room; cvc-accept clause 2.2), each led by lead;
// nil where none is.
func (m choiceMatch) continues(i int, lead string) []string {
	l := m.leaves[i]
	tests := numbered(m.state, l.after)
	if lead != "" && len(tests) > 0 {
		tests = []string{lead + anyOf(tests)}
	}
	if p := l.child.occurrence(); p.repeated() {
		tests = append(tests, fmt.Sprintf("%s%s == %d%s", lead, m.state, i, p.room(l.recv.name)))
	}
	return tests
}

// numbered renders the tests that the variable name holds one of numbers,
// ascending, one for each run of three or more of them, by its bounds, and for
// each other number.
func numbered(name string, numbers []int) []string {
	var tests []string
	for i := 0; i < len(numbers); {
		j := i
		for j+1 < len(numbers) && numbers[j+1] == numbers[j]+1 {
			j++
		}
		if j-i >= 2 {
			tests = append(tests, fmt.Sprintf("%[1]s >= %[2]d && %[1]s <= %[3]d", name, numbers[i], numbers[j]))
			i = j + 1
			continue
		}
		tests = append(tests, fmt.Sprintf("%s == %d", name, numbers[i]))
		i++
	}
	return tests
}

// anyOf renders the disjunction of tests, in parentheses where there are more
// than one.
func anyOf(tests []string) string {
	if len(tests) == 1 {
		return tests[0]
	}
	return "(" + strings.Join(tests, " || ") + ")"
}

// store renders, each line led by indent, the switch on m's state that holds what
// an occurrence of the group matched: for a state one of m's leaves of the
// alternative k that an occurrence may end with, the tests that each field of k's
// branch struct holds its {min occurs} (particle.short; cvc-accept clause 2.1),
// and, of a slot's alternative below k, whose variable's field holds no value
// unless a child matched it, that it holds none or that many; then set, the
// statement storing k's variable; and, where again holds, the group repeating,
// each of those variables a field of which is optional or repeated set to its zero
// value, for the next occurrence, every other field being set again before it is
// next read. A state of any other leaf returns undecided, a particle no child
// matched being required behind it (§3.8.4.1.1), and -1, no occurrence, does
// nothing.
func (m choiceMatch) store(set func(value string) string, again bool, indent, undecided string) string {
	var s strings.Builder
	fmt.Fprintf(&s, "%sswitch %s {\n", indent, m.state)
	for k, b := range m.branches {
		value := m.prefix + strconv.Itoa(k)
		fmt.Fprintf(&s, "%scase %s:\n", indent, m.labels(func(l choiceLeaf) bool { return l.branch == k && l.last }))
		for _, c := range b.children {
			s.WriteString(c.occurrence().short(value, indent+"\t", undecided))
		}
		reset := ""
		if again {
			reset = zeroed(value, b, indent)
		}
		for _, slot := range m.slots {
			if slot.branch != k {
				continue
			}
			for _, c := range slot.held.children {
				if p := c.occurrence(); p.occurs.Min() > 1 {
					fmt.Fprintf(&s, "%[1]s\tif held := len(%[2]s.%[3]s); held > 0 && held < %[4]d {\n%[1]s\t\treturn %[5]s\n%[1]s\t}\n", indent, slot.name, p.field, p.occurs.Min(), undecided)
				}
			}
			if again {
				reset += zeroed(slot.name, slot.held, indent)
			}
		}
		fmt.Fprintf(&s, "%s\t%s\n%s", indent, set(value), reset)
	}
	if partial := m.labels(func(l choiceLeaf) bool { return !l.last }); partial != "" {
		fmt.Fprintf(&s, "%[1]scase %[2]s:\n%[1]s\treturn %[3]s\n", indent, partial, undecided)
	}
	fmt.Fprintf(&s, "%s}\n", indent)
	return s.String()
}

// labels renders the list of a case of the indices of the leaves of m of which
// is holds, "" for none.
func (m choiceMatch) labels(is func(choiceLeaf) bool) string {
	var labels []string
	for i, l := range m.leaves {
		if is(l) {
			labels = append(labels, strconv.Itoa(i))
		}
	}
	return strings.Join(labels, ", ")
}

// zeroed renders, led by indent, the statement setting the variable name, of b's
// branch struct, to its zero value where one of b's children is optional or
// repeated, "" where none is.
func zeroed(name string, b choiceBranch, indent string) string {
	if !slices.ContainsFunc(b.children, func(c contentParticle) bool { return c.occurrence().optional() || c.occurrence().repeated() }) {
		return ""
	}
	return fmt.Sprintf("%s\t%s = %s{}\n", indent, name, b.name)
}

// slotCases renders the cases a decode function's switches take for m, the
// choiceMatch of slot, the groupSlot at index i of an element's children, whose
// field is that of the variable recv, whose leaves' values fns map, in order,
// as particleSource states it: starts, for each leaf, the case childCases
// renders for its child, filed with refuses (startCases.file), whose field is
// that of the leaf's own variable, admitted where follows, a Go boolean over
// the index variable particle, holds, for a leaf the group may begin with, or
// where particle is i and continues holds, setting m's state to the leaf's
// index as its opens and then particle to i; then, where slot repeats, and so
// behind every case that continues an occurrence, for each leaf it may begin
// with, a case opening the next one, admitted where particle is i and slot's
// field admits one more (particle.opens; cvc-accept clause 3.2), which first
// runs choiceMatch.store, so that the last occurrence is whole (clause 3.3), is
// appended to that field, and leaves its variables empty; and end, where
// childCases gives some leaf one, the case of the switch on particle at i,
// switching on m's state to the case childCases renders for each such leaf,
// labelled by its index, "" otherwise; and self as particleSource's.
func (m choiceMatch) slotCases(slot groupSlot, i int, follows string, fns [][]string, recv string, refuses bool, self, undecided string, types childTypes) (starts startCases, end string) {
	var e strings.Builder
	// cases files the start case of leaf k, admitted where test holds and
	// running opens ahead of the rest, and returns its end case.
	cases := func(k int, test, opens string) string {
		l := m.leaves[k]
		start, end := childCases(l.child, indexMark(i), k, test, fmt.Sprintf("%s\t\t\t\t%s = %d\n", opens, m.state, k), fns[k], l.recv, self, undecided, types)
		starts.file(l.child, start, test, refuses, undecided)
		return end
	}
	for k, l := range m.leaves {
		tests := m.continues(k, fmt.Sprintf("particle == %d && ", i))
		if l.first {
			tests = append([]string{follows}, tests...)
		}
		e.WriteString(cases(k, anyOf(tests), ""))
	}
	if p := slot.occurrence(); p.repeated() {
		test := fmt.Sprintf("particle == %d", i)
		if more := p.opens(recv); more != "" {
			test += " && " + more
		}
		next := m.store(func(value string) string { return slot.set(recv, value) }, true, "\t\t\t\t", undecided)
		for k, l := range m.leaves {
			if l.first {
				cases(k, test, next)
			}
		}
	}
	if e.Len() == 0 {
		return starts, ""
	}
	return starts, fmt.Sprintf("\t\t\tcase %d:\n\t\t\t\tswitch %s {\n%s\t\t\t\t}\n", i, m.state, e.String())
}

// receiver is the variable whose field a start or an end case sets to a
// child's value: name, the variable; item, the branch struct and the slice
// field of a variable the case declares itself, a flattenedReach's, nil for a
// variable the whole decode function declares; and outward, the statements
// storing a groupSlot's alternative's variable, once set, into the slot's
// field (choiceMatch.place), each on a line of its own, "" for any other.
type receiver struct {
	name    string
	item    *branchItem
	outward string
}

// branchItem is a flattenedReach's receiver: branch, the branch struct its
// variable is of, and field, the field of v it is appended to.
type branchItem struct {
	branch, field string
}

// set renders assign, the statement setting a field of r's variable, followed
// by r's outward or, where r has an item, between the variable's declaration
// and the statement appending it to the item's field.
func (r receiver) set(assign string) string {
	if r.item == nil {
		return assign + r.outward
	}
	return fmt.Sprintf("var %[1]s %[2]s\n\t\t\t\t%[3]s\n\t\t\t\tv.%[4]s = append(v.%[4]s, %[1]s)", r.name, r.item.branch, assign, r.item.field)
}

// childCases renders the cases a decode function's switches take for c, a
// particle of an element's children, whose match the statements mark record,
// indexMark's but for an allContent's, "" for none, whose field is that of the
// variable of recv and whose values fns, its element of particleSource's, maps,
// each undecided element returning undecided: sumChild.cases' for a sumChild,
// wildcardChild.cases' start for a wildcardChild, which has no end, and for a
// soloChild elementCases', by its one function, setting the field by
// childAssign, each stored by types.store, self as particleSource's.
// elementChild is a sealed sum, so the switch is STYLE T2's sealed-sum
// exception.
func childCases(c elementChild, mark string, label int, test, opens string, fns []string, recv receiver, self, undecided string, types childTypes) (start, end string) {
	switch c := c.(type) {
	case sumChild:
		start, end = c.cases(mark, label, test, opens, fns, recv, self, undecided, types)
	case wildcardChild:
		start = c.cases(mark, test, opens, fns, recv, undecided, types)
	case soloChild:
		start, end = elementCases(c, mark, label, test, opens, fns[0], types.reading(c, "s")+types.store(c, childValue(c, types.anyType), childAssign(c, recv.name, types.anyType), recv, undecided), self, undecided)
	}
	return start, end
}

// childTypes is the names a decode function stores its element's children by:
// anyType, the raw-content struct AnyType, which rawContent returns; mixed, the
// types that hold a child beside its Tail, nil of element-only content; and
// valued, that of the element's attributeSet, whose values it stores too.
type childTypes struct {
	anyType string
	mixed   *mixedTypes
	valued  []childRead
}

// reading returns the statements that give x, a Go expression of the value of a
// child c governs, addressable where it is no interface, to the variables
// childSwitch declares for c's name, "" where valued has no childRead of it.
func (t childTypes) reading(c soloChild, x string) string {
	name := c.occurrence().name
	i := slices.IndexFunc(t.valued, func(r childRead) bool { return r.name == name })
	if i < 0 {
		return ""
	}
	return t.valued[i].source(i, c, x)
}

// readingMatch returns, of the start tag n and s, the raw value of the child of
// n that a wildcardChild of decision d takes, the statements that give the value
// of a child naming a leafMatch of d to the variables childSwitch declares for its
// name, by the match's decodeN, which has accepted that Text already. A child of
// any other name valued lists gives them none, so contentAssertions leaves it
// undecided.
func (t childTypes) readingMatch(d wildcardDecision, undecided string) string {
	var b strings.Builder
	for _, m := range d.matchList().leaves {
		i := slices.IndexFunc(t.valued, func(r childRead) bool { return r.name == m.name })
		if i < 0 {
			continue
		}
		// matchContent is a closed sum, and matchSet.leaves holds leafMatches alone,
		// so the assertion is STYLE T2's sealed-sum exception.
		leaf, isLeaf := m.content.(leafMatch)
		if !isLeaf {
			continue
		}
		fmt.Fprintf(&b, "if n.Name().Space() == %q && n.Name().Local() == %q {\nx, err := decode%s([]byte(s.Content.Text))\nif err != nil {\nreturn %s\n}\n%s}\n", m.name.Space, m.name.Local, m.typ, undecided, t.valued[i].store(i, atomicOf(leaf.mapped()), "x"))
	}
	return b.String()
}

// source renders the statements storing x, a value c governs, as r's i-th of
// childTypes.valued: a leafChild's own, the value field's of a nestedChild of
// simple content, the Content arm's of a nillableChild, the Nilled arm having
// none, and, of a tabledChild, that of whichever governing type its table
// selected. No {test} reads the value of any other (xpath.CompileAssertionTest).
// soloChild is a sealed sum, as nestedVariety and tabledValue are, so each switch
// and assertion is STYLE T2's exception.
func (r childRead) source(i int, c soloChild, x string) string {
	switch c := c.(type) {
	case leafChild:
		return r.store(i, atomicOf(c.value), x)
	case nestedChild:
		if n, isSimple := c.typ.content.(nestedSimple); isSimple {
			return r.store(i, leafOf(n.value), x+"."+n.field)
		}
	case nillableChild:
		content := r.source(i, c.content, "e."+contentField)
		return fmt.Sprintf("switch e := %s.(type) {\ncase %s:\n%scase %s:\n%s--\n}\n", x, c.wrap.contentArm(), content, c.wrap.nilledArm(), unreadName(i))
	case tabledChild:
		sum, isSum := c.value.(typeSum)
		if !isSum {
			return r.source(i, c.value.children()[0], x)
		}
		var arms strings.Builder
		for _, b := range sum.branches {
			fmt.Fprintf(&arms, "case %s:\n%s", b.name, r.source(i, b.child, "e."+b.child.occurrence().field))
		}
		return fmt.Sprintf("switch e := %s.(type) {\n%s}\n", x, arms.String())
	}
	return ""
}

// store renders the statements storing x, a value ls maps, as source does.
func (r childRead) store(i int, ls *leafStages, x string) string {
	value := "string(" + x + ")"
	switch {
	case r.text:
	case ls.leaf.target == reflect.TypeFor[big.Int]():
		value = "(*big.Int)(&" + x + ")"
	default:
		value = sizedInteger(ls.leaf.target, x)
	}
	return fmt.Sprintf("%[1]s = append(%[1]s, %[2]s)\n%[3]s--\n", valuesName(i), value, unreadName(i))
}

// mixedTypes is the names the walk claimed for what a field of mixed content
// holds a child in: child, MixedChild, and raw, AnyChild, a wildcard's.
type mixedTypes struct {
	child, raw string
}

// elementField is the field of MixedChild and of AnyChild holding the child,
// which the walk declares under no suffix, as it does Tail beside it.
const elementField = "Element"

// store renders the statements storing value, an expression of the Go type c's
// elementChild is held as, in c's field of recv's variable within recv's set:
// assign, c's own statement for it, in element-only content; and, in mixed
// content, those reading the character data behind the child, which runs has not
// read yet, ahead of the one setting the field to value and that data together,
// in the struct MixedChild over c's type or, for a wildcardChild, AnyChild,
// which particle.assign renders, no such field being a sealed interface's, and a
// leafChild's value that is copied by copySource into that struct first. The
// data is read first because recv's set may copy the value on, so that a Tail
// written into the field later would be lost. This is the one place a child is
// wrapped, so a sumChild's member in its branch, a nillableChild's content in
// its arm and a typeSum's type in its branch, none stored by it, are not. A
// fault of the Reader returns undecided. elementChild is a sealed sum, so each
// assertion is STYLE T2's sealed-sum exception.
func (t childTypes) store(c elementChild, value, assign string, recv receiver, undecided string) string {
	if t.mixed == nil {
		return recv.set(assign)
	}
	wrap := t.mixed.child + "[" + childType(c) + "]"
	if _, isWildcard := c.(wildcardChild); isWildcard {
		wrap = t.mixed.raw
	}
	held := fmt.Sprintf("m := %s{%s: %s, Tail: tail}", wrap, elementField, value)
	if leaf, isLeaf := c.(leafChild); isLeaf && copied(leaf.value) {
		held = fmt.Sprintf("m := %s{Tail: tail}\n%s", wrap, copySource("m."+elementField, goshape.ValueShape))
	}
	return fmt.Sprintf("tail, ok := runs.run()\n\t\t\t\tif !ok {\n\t\t\t\t\treturn %s\n\t\t\t\t}\n\t\t\t\t%s\n\t\t\t\t%s", undecided, held, recv.set(c.occurrence().assign(recv.name, "m")))
}

// childType returns the Go type each value of c is held as, by the name the walk
// gave it: the T of its MixedChild[T], "" of a wildcardChild, which no
// MixedChild wraps. elementChild is a sealed sum, so the switch is STYLE T2's
// sealed-sum exception.
func childType(c elementChild) string {
	switch c := c.(type) {
	case leafChild:
		return c.goType
	case unionChild:
		return c.goType
	case anyTypeChild:
		return c.goType
	case nestedChild:
		return c.typ.content.structName()
	case nillableChild:
		return c.wrap.sum()
	case tabledChild:
		return c.value.goType().name
	case sumChild:
		return c.iface
	case wildcardChild:
	}
	return ""
}

// childValue renders s, the variable holding a value of c, as an expression of
// c's own Go type: converted to a converted leafChild's goType, and to an
// anyTypeChild's where that is not the raw-content struct anyType, and itself of
// any other. soloChild is a sealed sum, so the switch is STYLE T2's sealed-sum
// exception.
func childValue(c soloChild, anyType string) string {
	switch c := c.(type) {
	case leafChild:
		if c.converted {
			return c.goType + "(s)"
		}
	case anyTypeChild:
		if c.goType != anyType {
			return c.goType + "(s)"
		}
	}
	return "s"
}

// runsSource renders the declaration of runs, the runReader of an element of
// mixed content, over the reader r, "" of any other.
func runsSource(mixed bool) string {
	if !mixed {
		return ""
	}
	return "\t// runs reads the element's content, each run of character data whole.\n\truns := &runReader{r: r}\n"
}

// nextToken renders the read of the next token of an element's content by the
// loop of its decode function: through runs, which may hold the tag behind the
// last run, where the content is mixed, and of the reader r otherwise.
func nextToken(mixed bool) string {
	if mixed {
		return "runs.token()"
	}
	return "r.Token()"
}

// textSource renders the statements setting the Text field of the variable v,
// which no other field can take the name of, to the character data ahead of its
// element's first child, once that element's start tag is read, "" where its
// content is not mixed; a fault of the Reader returns undecided.
func textSource(mixed bool, undecided string) string {
	if !mixed {
		return ""
	}
	return fmt.Sprintf("\ttext, ok := runs.run()\n\tif !ok {\n\t\treturn %s\n\t}\n\tv.Text = text\n", undecided)
}

// childAssign renders the statement setting the field of c of the variable
// recv to s, as c's own assign does, or, of a nillableChild, whose field
// is a sealed interface, as assignSealed does, rawContent's value being of
// the raw-content struct anyType. soloChild is a sealed sum, so the switch
// is STYLE T2's sealed-sum exception.
func childAssign(c soloChild, recv, anyType string) string {
	switch c := c.(type) {
	case leafChild:
		return c.assign(recv)
	case unionChild:
		return c.assign(recv)
	case anyTypeChild:
		return c.assign(recv, anyType)
	case nestedChild:
		return c.assign(recv)
	case nillableChild:
		return c.assignSealed(recv, "s")
	case tabledChild:
		return c.assign(recv)
	}
	return ""
}

// elementCases renders the cases of childCases for c, a particle, or a
// sumChild's member, whose match, that sumChild's, the statements mark record,
// whose values fn maps as particleSource's fns do and set, a statement or more,
// stores from the variable s, run behind childTests of c, so that every place a
// child is stored tests its declaration's {identity-constraint definitions}:
// start, the case of the switch on a start tag n read at depth 1 admitting a
// child for c where test, a Go boolean over the variables that hold what the
// children before it matched, holds, whatever those hold where test is "", by
// startAdmits with c's expanded name and what startRead gives c, running opens,
// statements rendered ahead of the rest, "" for none, then mark and, for any arm
// but a leafChild and a unionChild, running set on what fn, called on the Reader
// r and n, returns, that function reading through the child's end tag, so the
// switch on particle never meets c's index; and end, for a leafChild or a
// unionChild, the case labelled label, c's index but for a groupSlot's
// choiceLeaf and a sumChild's member, of the switch on particle, or on choiceI
// for that leaf or member for that member, running set on what fn maps the
// child's character content to, its whenEmpty by whenEmptySource where that is
// empty, tested, or recorded on self, by its roleTests, "" for the other arms.
// soloChild is a sealed sum, so the switch is STYLE T2's sealed-sum exception.
func elementCases(c soloChild, mark string, label int, test, opens, fn, set, self, undecided string) (start, end string) {
	set = childTests(c, undecided) + set
	p := c.occurrence()
	// admits tests a child's start tag; every arm but a leafChild and a
	// unionChild, whose character content an end case maps, is read by fn through
	// its end tag.
	uses, open, nillable := startRead(c)
	admits := startAdmits(p.name, uses, open, nillable)
	switch c := c.(type) {
	case leafChild:
		start = startCase(test, admits, opens, mark)
		end = fmt.Sprintf("\t\t\tcase %d:\n%s\t\t\t\ts, err := %s\n\t\t\t\tif err != nil {\n\t\t\t\t\treturn %s\n\t\t\t\t}\n%s\t\t\t\t%s\n", label, whenEmptySource(c.whenEmpty, "content", 4), c.value.call(fn, "content", "child.LookupPrefix"), undecided, c.value.roleTests("s", self, undecided, 4), set)
	case unionChild:
		start = startCase(test, admits, opens, mark)
		end = fmt.Sprintf("\t\t\tcase %d:\n%s\t\t\t\ts, err := %s\n\t\t\t\tif err != nil {\n\t\t\t\t\treturn %s\n\t\t\t\t}\n%s\t\t\t\t%s\n", label, whenEmptySource(c.whenEmpty, "content", 4), c.call(fn, "content", "child.LookupPrefix"), undecided, c.roleTests("s", self, undecided, 4), set)
	case anyTypeChild, nestedChild, nillableChild, tabledChild:
		start = wholeCase(test, admits, opens, mark, fn, set, undecided, childArguments(c, heldElement))
	}
	return start, end
}

// childTests renders uniqueTests of c's stages over the variable s, the value of
// one element c governs, in a block of its own, since a decode function may hold
// more than one child's, "" where c has none. The function runs it once per such
// element, so that each has key-sequences of its own (cvc-identity-constraint
// clause 1, whose context node is that element).
func childTests(c soloChild, undecided string) string {
	if len(c.stages()) == 0 {
		return ""
	}
	return "{\n" + uniqueTests(c.stages(), "s", undecided) + "}\n"
}

// startRead returns what startAdmits takes, beside its expanded name, to admit
// an element c governs: its type's attribute uses; open, whether its decode
// function tests its attributes itself, that of a type with an {attribute
// wildcard}, of xs:anyType itself or of a tabledChild, which selects the type
// first; and nillable, whether that function reads its xsi:nil, a nillableChild's.
// soloChild is a sealed sum, so the switch is STYLE T2's exception.
func startRead(c soloChild) (uses []attributeUse, open, nillable bool) {
	switch c := c.(type) {
	case nestedChild:
		return c.typ.content.attributeUses().uses, c.typ.content.attributeWildcard() != nil, false
	case nillableChild:
		attributes, wildcard := c.startUses()
		return attributes.uses, wildcard != nil, true
	case anyTypeChild, tabledChild:
		return nil, true, false
	}
	return nil, false, false
}

// whenEmptySource renders, each line led by indent tabs, the statement that
// replaces the variable content, the character content of an element that holds
// no element and is not nilled, by whenEmpty where it is of no character
// (cvc-elt clause 5.1), and "" of a whenEmpty of "", which replaces nothing. It
// reads content's length ahead of every whiteSpace stage: white space alone is
// a character child, so the element holding it is mapped as it stands (clause
// 5.2.1).
func whenEmptySource(whenEmpty, content string, indent int) string {
	if whenEmpty == "" {
		return ""
	}
	return fmt.Sprintf("%[1]sif len(%[2]s) == 0 {\n%[1]s\t%[2]s = []byte(%[3]q)\n%[1]s}\n", strings.Repeat("\t", indent), content, whenEmpty)
}

// startCases are the cases of a decode function's switch on a start tag n read
// at depth 1 that particleSource, allSource, choiceMatch.slotCases,
// choiceSource and heldOpens render for the particles of a content sequence,
// all or choice, by what admits the child: elements, those of the element
// particles and refusalCases', and wildcards, those of the wildcardChilds.
// Where an element particle and a wildcard particle each admit a child at one
// point, the child is the element particle's whatever their order in
// {particles} (key-vpath §3.8.4.2, cos-nonambig §3.8.6.4), so only source
// orders the two, elements ahead, and only file and join add to them, behind
// the cases there, which orders two element particles' of one name as
// particleSource states.
type startCases struct {
	elements, wildcards string
}

// file adds start, the start cases childCases renders for c under test, to the
// cases of c's kind, followed, where refuses is true, by refusalCases' for c.
// elementChild is a closed sum, so the assertion is STYLE T2's sealed-sum
// exception.
func (s *startCases) file(c elementChild, start, test string, refuses bool, undecided string) {
	cases := &s.elements
	if _, isWildcard := c.(wildcardChild); isWildcard {
		cases = &s.wildcards
	}
	*cases += start
	if refuses {
		*cases += refusalCases(c, test, undecided)
	}
}

// join adds o's cases, each to its kind's, behind s's.
func (s *startCases) join(o startCases) {
	s.elements += o.elements
	s.wildcards += o.wildcards
}

// source renders the cases, elements ahead of wildcards.
func (s startCases) source() string { return s.elements + s.wildcards }

// refusalCases renders, for c or for each member of a sumChild c, a case of the
// switch on a start tag n read at depth 1 returning undecided for a child of
// its name where test, the test of its start case, holds, "" for one whose
// start case tests no more than those: a child that start case, ahead of it,
// refuses for its attributes is still the particle's, by its name alone
// (cvc-accept clause 2.3, cvc-complex-content clauses 2.3 and 3.3), so it
// reaches no wildcardChild's case and no openContent's; and "" for a
// wildcardChild, which has no name. contentParticle and soloChild are sealed
// sums, so the switch is STYLE T2's sealed-sum exception.
func refusalCases(c contentParticle, test, undecided string) string {
	switch c := c.(type) {
	case wildcardChild:
		return ""
	case sumChild:
		var b strings.Builder
		for _, m := range c.members() {
			b.WriteString(refusalCases(m, test, undecided))
		}
		return b.String()
	case nestedChild:
		if c.typ.content.attributeWildcard() != nil {
			return ""
		}
	case nillableChild:
		if _, wildcard := c.startUses(); wildcard != nil {
			return ""
		}
	case anyTypeChild, tabledChild:
		return ""
	}
	return startCase(test, startAdmits(c.occurrence().name, nil, true, false), "", "return "+undecided)
}

// holdsWildcard reports whether one of children, or of a groupSlot's
// alternatives among them, is a wildcardChild. contentParticle is a sealed sum,
// so the switch is STYLE T2's sealed-sum exception.
func holdsWildcard(children []contentParticle) bool {
	return slices.ContainsFunc(children, func(c contentParticle) bool {
		switch c := c.(type) {
		case wildcardChild:
			return true
		case groupSlot:
			return holdsWildcard(branchChildren(c.alternatives()))
		}
		return false
	})
}

// startCase renders the head of a case of the switch on a start tag n read at
// depth 1, admitting a child for a particle where test and admits, each a Go
// boolean or "" for none, hold: opens and then mark, the statements recording
// that the child matched that particle, "" for none, of a decode function no
// test, statement or end case of which reads the index variable particle, which
// it then does not declare, and of an openContent's child, which matches none;
// or, refusing a child, the statement that returns.
func startCase(test, admits, opens, mark string) string {
	guard := "depth == 1"
	for _, conjunct := range []string{test, admits} {
		if conjunct != "" {
			guard += " && " + conjunct
		}
	}
	head := fmt.Sprintf("\t\t\tcase %s:\n%s", guard, opens)
	if mark == "" {
		return head
	}
	return head + fmt.Sprintf("\t\t\t\t%s\n", mark)
}

// indexMark renders the statement recording that a child matched the particle at
// index i, or a choiceLeaf of a choice's at it, which particleSource's,
// heldSource's, choiceSource's and flattenedReach.matching's index variable
// particle holds.
func indexMark(i int) string { return fmt.Sprintf("particle = %d", i) }

// wholeCase renders startCase's case and its rest for a child that fn, called
// on arguments, which childArguments renders for a decode function, reads through
// its end tag: set, run on the variable s fn returns, ok true, the case returning
// undecided where ok is false and otherwise continuing the loop.
func wholeCase(test, admits, opens, mark, fn, set, undecided, arguments string) string {
	return startCase(test, admits, opens, mark) + fmt.Sprintf("\t\t\t\ts, ok := %s(%s)\n\t\t\t\tif !ok {\n\t\t\t\t\treturn %s\n\t\t\t\t}\n\t\t\t\t%s\n\t\t\t\tcontinue\n", fn, arguments, undecided, set)
}

// cases renders the cases of childCases for c, a sumChild whose k-th member's
// values fns[k] maps: start, for each member k, the case elementCases renders
// for it, each under the one test and recorded by the one mark, so that the
// children of every member count together, and end, where some member is
// gathered, the case labelled label switching on the variable member,
// childSwitch's, to the case elementCases renders for each such member,
// labelled k, "" otherwise: at most one child is open at once, so member, which
// a gathered member's start case sets to k after opens, is the open child's. An
// {abstract} declaration of the group, its head or another, has no branch and
// so no case. A child naming one matches only another particle of that name, an
// element's, since namesAbstract keeps the name from a wildcard's case, and
// cos-nonambig (§3.8.6.4) lets no child go to both, so a document giving c's
// particle such a child, which codec.Decode charges (cvc-elt clause 2), is
// undecided: no start case admits the child, a required particle ahead of the
// other being unmet or the other's own place past or full, or the other takes
// it and c's particle ends short or the group occurrence it stands in not
// whole, as particleSource states. Each stores into c's field of recv's
// variable, by assignSealed under types.store, the branch struct of the member,
// its field set by childAssign, unwrapped in mixed content too.
func (c sumChild) cases(mark string, label int, test, opens string, fns []string, recv receiver, self, undecided string, types childTypes) (start, end string) {
	var s, e strings.Builder
	for k, b := range c.branches {
		set := fmt.Sprintf("var b %s\n\t\t\t\t%s\n\t\t\t\t%s", b.name, childAssign(b.child, "b", types.anyType), types.store(c, "b", c.assignSealed(recv.name, "b"), recv, undecided))
		chosen := opens
		if b.child.gathered() {
			chosen += fmt.Sprintf("\t\t\t\tmember = %d\n", k)
		}
		start, end := elementCases(b.child, mark, k, test, chosen, fns[k], types.reading(b.child, "s")+set, self, undecided)
		s.WriteString(start)
		e.WriteString(end)
	}
	if e.Len() == 0 {
		return s.String(), ""
	}
	return s.String(), fmt.Sprintf("\t\t\tcase %d:\n\t\t\t\tswitch member {\n%s\t\t\t\t}\n", label, e.String())
}

// source renders heldSource's locals, starts, ends and complete for h's
// children. It reads no refuses, neither an elementOnly nor a nestedContent of
// an openContent holding a heldSequence.
func (h heldSequence) source(fns [][]string, _ bool, self, undecided string, types childTypes) (locals, starts, ends, complete string) {
	return heldSource(h.heldOccurrence, h.children, fns, self, undecided, types)
}

// heldSource renders particleSource's starts, as startCases.source renders them,
// and ends for children, the particles of a content sequence whose occurrences h
// holds in the field of the variable v, the index counting within the occurrence
// the children fill, the variable occurrence of type S, which locals declares and
// which holds each particle's field in place of v, joined in starts by heldOpens'
// cases; and complete, h's own, in place of particleSource's. A child no case of
// that occurrence admits opens the next where h's slot is repeated and its {max
// occurs} admits one more (particle.opens), the occurrence complete, every
// particle after the index optional and each particle's field holding its {min
// occurs} (heldShort), and the child's particle preceded by optional particles
// alone, the occurrence then set into v as particle.assign renders it, and the
// next one, from S's zero value, holding the child, the index then the child's
// particle's; once the element's end tag is read, complete tests the last
// occurrence likewise and sets it into v, and holds none where there is none and
// h's {min occurs} is 0, v's field then nil, and tests that v's field holds h's
// {min occurs} (particle.short), so that an element of too many occurrences or
// too few is undecided (cvc-accept clauses 3.1 and 3.2), its children counted
// within one occurrence alone. An element particle's child that may both
// continue an occurrence and open the next, as a child of that one particle,
// would need every particle but its own emptiable and its own of a {max occurs}
// above its {min occurs}, or every particle emptiable, the repeating edge and
// the emptiable repeat "# Particles" flattens, which a flattenedReach matches;
// one whose particle's {min occurs} and {max occurs} are one number above 1
// continues below it (particle.room) and opens only at it. Where the two are of
// two particles of one name, the one that continues comes first, as
// particleSource states. So two such cases never compete for a child; one of a
// wildcardChild that continues the occurrence comes behind each element case
// that opens the next, whose child is the element's (key-vpath §3.8.4.2), and
// no wildcard case that opens the next meets it (cos-nonambig §3.8.6.4). So an
// element decided has the one partition the rule finds (cvc-accept clause 3).
// children are elementChild values, never a groupSlot, so particleSource
// declares no locals for them.
func heldSource(h heldOccurrence, children []elementChild, fns [][]string, self, undecided string, types childTypes) (locals, starts, ends, complete string) {
	_, cases, ends, _ := particleSource(asParticles(children), fns, "occurrence", false, self, undecided, types)
	whole := heldWhole(children)
	locals = fmt.Sprintf("\t// occurrence is the occurrence of the content sequence the children fill.\n\tvar occurrence %s\n", h.name)
	cases.join(heldOpens(h, children, whole, fns, self, undecided, types))
	return locals, cases.source(), ends, h.complete(whole, heldShort(children, "\t\t", undecided), undecided)
}

// allSource renders particleSource's locals, starts, ends and complete for
// children, the particles of an all, whose fields are those of the variable v,
// or, where held is not nil, of the variable occurrence of type S, which locals
// then declares. An all's language is the interleave of its particles'
// (§3.8.4.1.3 All-groups), so a child's place decides nothing: the case
// childCases renders for each particle admits a child, whatever children came
// before, where the particle is not repeated and seen, seenSource's, holds none
// of its, or is repeated and its field holds fewer values than its {max occurs}
// (particle.bound), with no test where that is unbounded (cvc-accept clause
// 2.2), a sumChild's members sharing their one particle's, and records it in
// particle, which selects the end case of the child being read, and in seen.
// Since two element particles of one name would compete in an all, as would two
// wildcard particles that admit one (cos-nonambig §3.8.6.4), a child can match
// at most one of each kind, and where it can match one of each, it is the
// element particle's (key-vpath §3.8.4.2), whose case startCases files ahead,
// so the partition cvc-accept clause 3 asks for is the one the names give.
// complete tests, once the element's end tag is read, that seen holds a child
// of every particle that is not optional, and that each particle's field holds
// its {min occurs} (particle.short; cvc-accept clause 2.1). Where held is not
// nil, those tests run, and occurrence is set into v as particle.assign renders
// it, only where seen holds some child, v's field being nil otherwise, the
// value of the all that occurs not at all (cvc-accept clause 3.1 with {min
// occurs} 0): "# Particles" splices an optional all that is emptiable, so one
// held matches no children only by occurring not at all. Where refuses is true,
// children being those of a type with an openContent, or children hold a
// wildcardChild, refusalCases' follow each start case, under its test; and
// where refuses is, a wildcardChild's claimCase follows its own.
func allSource(children []elementChild, held *heldOccurrence, fns [][]string, refuses bool, self, undecided string, types childTypes) (locals, starts, ends, complete string) {
	recv, indent := "v", "\t"
	if held != nil {
		recv, indent = "occurrence", "\t\t"
		locals = fmt.Sprintf("\t// occurrence is the occurrence of the content all the children fill.\n\tvar occurrence %s\n", held.name)
	}
	refusing := refuses || holdsWildcard(asParticles(children))
	var cases startCases
	var e, short strings.Builder
	var missing []string
	for i, c := range children {
		p := c.occurrence()
		unseen := fmt.Sprintf("!seen[%d]", i)
		test := unseen
		if p.repeated() {
			test = p.bound(recv)
		}
		start, end := childCases(c, indexMark(i)+"\n\t\t\t\tseen[particle] = true", i, test, "", fns[i], receiver{name: recv}, self, undecided, types)
		cases.file(c, start, test, refusing, undecided)
		if w, isWildcard := c.(wildcardChild); refuses && isWildcard {
			cases.join(startCases{wildcards: w.claimCase(test, undecided)})
		}
		e.WriteString(end)
		short.WriteString(p.short(recv, indent, undecided))
		if !p.optional() {
			missing = append(missing, unseen)
		}
	}
	if len(missing) > 0 {
		complete = fmt.Sprintf("%[1]sif %[2]s {\n%[1]s\treturn %[3]s\n%[1]s}\n", indent, strings.Join(missing, " || "), undecided)
	}
	complete += short.String()
	if held != nil {
		complete = fmt.Sprintf("\tif seen != [%d]bool{} {\n%s\t\t%s\n\t}\n", len(children), complete, held.slot.assign("v", "occurrence"))
	}
	return locals, cases.source(), e.String(), complete
}

// heldWhole returns the index of the last of children that is not optional,
// -1 where every one is.
func heldWhole(children []elementChild) int {
	for i := len(children) - 1; i >= 0; i-- {
		if !children[i].occurrence().optional() {
			return i
		}
	}
	return -1
}

// heldShort renders, each line led by indent, particle.short's statement for
// each of children, whose fields the variable occurrence holds.
func heldShort(children []elementChild, indent, undecided string) string {
	var b strings.Builder
	for _, c := range children {
		b.WriteString(c.occurrence().short("occurrence", indent, undecided))
	}
	return b.String()
}

// heldOpens returns the startCases of a decode function's switch on a start tag
// n read at depth 1 admitting a child that opens the next of h's occurrences of
// children, as heldSource states it, none where h's slot is not repeated: for
// each of children preceded by optional particles alone, the case childCases
// renders for it, filed as particleSource files one (startCases.file), testing
// that the index particle is at least whole, the index of the last particle
// that is not optional, and particle.opens' test of h's slot, and, before it
// sets particle, running heldShort's tests, setting the variable occurrence
// into v as particle.assign renders it and then to S's zero value. "#
// Particles" flattens a repeated emptiable sequence, so whole is an index and
// an occurrence is always in hand there. The values of children's fields are
// mapped by fns, as particleSource's are.
func heldOpens(h heldOccurrence, children []elementChild, whole int, fns [][]string, self, undecided string, types childTypes) (starts startCases) {
	if !h.slot.repeated() {
		return starts
	}
	refuses := holdsWildcard(asParticles(children))
	test := fmt.Sprintf("particle >= %d", whole)
	if more := h.slot.opens("v"); more != "" {
		test += " && " + more
	}
	next := fmt.Sprintf("%s\t\t\t\t%s\n\t\t\t\toccurrence = %s{}\n", heldShort(children, "\t\t\t\t", undecided), h.slot.assign("v", "occurrence"), h.name)
	for i, c := range children {
		start, _ := childCases(c, indexMark(i), i, test, next, fns[i], receiver{name: "occurrence"}, self, undecided, types)
		starts.file(c, start, test, refuses, undecided)
		if !c.occurrence().optional() {
			break
		}
	}
	return starts
}

// complete renders the test, once a decode function has read its element's
// end tag, of the last of h's occurrences, as heldSource states it, whole
// being the index of the last particle that is not optional and short
// heldShort's tests: undecided where the index particle is below whole or short
// is, and the variable occurrence then set into v as particle.assign renders
// it, v's field, which then holds every occurrence, tested by particle.short;
// where h's {min occurs} is 0, an index of -1, no occurrence, is decided too,
// v's field left nil.
func (h heldOccurrence) complete(whole int, short, undecided string) string {
	set := h.slot.assign("v", "occurrence")
	if !h.slot.optional() {
		return fmt.Sprintf("\tif particle < %d {\n\t\treturn %s\n\t}\n%s\t%s\n%s", whole, undecided, short, set, h.slot.short("v", "\t", undecided))
	}
	partial := ""
	if whole > 0 {
		partial = fmt.Sprintf("\tif particle >= 0 && particle < %d {\n\t\treturn %s\n\t}\n", whole, undecided)
	}
	return fmt.Sprintf("%s\tif particle >= %d {\n%s\t\t%s\n\t}\n", partial, whole, short, set)
}

// choiceEntry renders the DecodeN of c, a choiceContent whose j-th attribute
// use's value is mapped by the function uses[j], the k-th of its
// attributeWildcard's matches' leaf by matches[k], and whose choiceMatch's i-th
// leaf by particles[i], as elementOnlyEntry's are, a wildcardChild by its own
// decode function. It decides the documents the package doc's "# The Emitter
// seam" states for a choice, and every other document errUndecided with the zero
// value of f's result, as elementOnlyEntry does. The document element's start
// tag is admitted by startTest and its attributes read as startSource renders
// them, after nilledStart's statements, with startTest's cases for c's
// attributeWildcard, where it has one, each value of the raw-content struct
// attribute, and its children are matched as choiceSource renders it, each held
// by types. The variables the loop reads, and f's table, are declared before it.
func (f fastFunc) choiceEntry(c choiceContent, uses, matches []string, particles [][]string, attribute string, types childTypes) string {
	attributes, mixed := c.uses, types.mixed != nil
	locals, starts, ends, complete := choiceSource(c.branches, c.held, particles, f.self(), entryUndecided, types)
	start, wildcard := f.startTest(attributes.uses, c.held.attributeWildcard(), matches, attribute)
	buffer, loop, assertions := childSwitch("particle", fmt.Sprintf("\t\t\tcase depth == 0 && %s:\n%s", start, f.nilledStart(attributes, uses, wildcard)+startSource(attributes, uses, wildcard, false, f.self(), entryUndecided)+handedSource(branchChildren(c.branches), attributes.uses, c.held.attributeWildcard(), "=", "nil")+textSource(mixed, entryUndecided))+starts, ends, entryUndecided, attributes, branchChildren(c.branches), mixed, true)
	return fmt.Sprintf(`
%[1]sfunc Decode%[2]s(data []byte) (%[5]s, error) {
%[8]s	// bI holds the branch struct of the alternative at index I.
%[3]s	r := xmltree.NewReader("", bytes.NewReader(data))
%[9]s	// depth is 0 outside the document element, 1 in it and 2 in a child.
	depth := 0
	// particle is the index, in {particles} order depth-first, of the element
	// or wildcard particle the last child matched, -1 before the first child.
	particle := -1
%[7]s	for {
		n, err := %[10]s
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return zero, errUndecided
		}
%[4]s	}
%[6]s}
`, f.entryHeader("Decode", "decodes"), f.name, locals+f.table()+handedDeclaration(branchChildren(c.branches)), loop, f.result(), f.finish(complete+assertions), buffer, f.locals(), runsSource(mixed), nextToken(mixed))
}

// choiceSource renders how a decode function of an element whose content is a
// choice of branches, held in the variable v as held gives, nil for a v of the
// bare sealed interface, its choiceMatch's i-th leaf's values mapped by
// particles[i], matches that element's children, each undecided element
// returning undecided: locals, the declaration of the variable bI of each
// alternative's branch struct, which its caller renders before the loop;
// starts, the cases childCases renders for each of the choiceMatch's leaves, an
// element or a wildcard particle of an alternative, as startCases.source orders
// them, its field that of bI or of the variable of a groupSlot's alternative
// below it, held by types; ends, the cases of the switch on particle childCases
// renders for a leaf that has one; and complete, the test once the element's
// end tag is read, followed by choiceMatch.store's switch. The index particle
// is that of the leaf the last child matched, -1 before the first child; where
// held's slot is not repeated, a child matching leaf i is admitted where
// particle is -1 and the choice may begin with i, or where
// choiceMatch.continues holds, particle being a leaf i may follow, or i, i
// repeated and its field holding fewer values than its {max occurs}
// (particle.room; cvc-accept clause 3 with n 1, §3.8.4.1.2 Choices, and clause
// 2.2), and any other child is undecided, which is sound over element particles
// of one name as particleSource states. Where held's slot is repeated, a child
// matching leaf i continues the occurrence where choiceMatch.continues holds,
// and any other child matching a leaf the choice may begin with opens the next
// where the slot's {max occurs} admits one more (particle.opens, which admits
// the first occurrence too, since a repeated slot's {max occurs} is above 1),
// its start case first testing that the previous occurrence may end and storing
// its branch value (choiceMatch.store), before the index becomes the child's.
// Every element leaf's case, one that opens the next occurrence among them,
// comes ahead of every wildcard leaf's, since a child an element particle may
// take is that particle's (key-vpath §3.8.4.2, cos-nonambig §3.8.6.4); and,
// where a wildcard leaf may take a child of an element leaf's name, that leaf's
// case is followed by refusalCases', a child of its name whose start tag its
// start case refuses being that particle's still. A wildcard leaf that follows
// another in its alternative may (attributesTo asks behind those ahead of it);
// one that begins its alternative is asked at the start, so has no name of a
// leaf the choice may begin with, but may have that of one that continues: of
// its own alternative, behind it, which it stands beside while its field holds
// fewer values than its {max occurs}, or, in a repeated choice, of any. A child
// of a leaf the choice may begin with opens the next occurrence whether the one
// in hand is whole or not, so an element whose wildcard alone could take it
// there is undecided. Of two cases of element leaves or two of wildcard leaves,
// one that continues comes ahead of one that opens, which orders two leaves of
// one name as particleSource states: a child of one leaf that may otherwise
// both continue an occurrence and open the next would be of a leaf that
// repeats, its {min occurs} not its {max occurs}, at both edges of the choice,
// or of two particles of an emptiable group, each of which "# Particles"
// flattens (choiceOf), or of one whose {min occurs} and {max occurs} are one
// number above 1, which continues below it and opens only at it; so an element
// decided has the one partition this finds (cvc-accept clause 3). Once the
// element's end tag is read, particle -1 is undecided unless held's slot is
// optional, the interface, or the slice, then nil, and otherwise
// choiceMatch.store tests the last occurrence and stores its branch value, and
// the slot's field, which then holds every occurrence, is tested for its {min
// occurs} (particle.short; cvc-accept clause 3.1), 0 of an emptiable choice,
// whose missing occurrences match empty.
func choiceSource(branches []choiceBranch, held *heldChoice, particles [][]string, self, undecided string, types childTypes) (locals, starts, ends, complete string) {
	m := matchedChoice(branches, "particle", "b")
	set := func(value string) string {
		switch {
		case held == nil:
			return "v = " + value
		case held.slot.repeated():
			return fmt.Sprintf("v.%s = append(v.%[1]s, %s)", held.slot.field, value)
		}
		return fmt.Sprintf("v.%s = %s", held.slot.field, value)
	}
	repeated := held != nil && held.slot.repeated()
	isWildcard := func(l choiceLeaf) bool {
		_, is := l.child.(wildcardChild)
		return is
	}
	// behind is whether an alternative holds a wildcard leaf and another leaf,
	// one after the other, so that the wildcard, where either may take the next
	// child, may take one of that leaf's name, whichever comes first; and
	// beside whether, in a repeated choice, a wildcard leaf may take the child a
	// leaf that continues would.
	behind := slices.ContainsFunc(m.leaves, func(l choiceLeaf) bool {
		return isWildcard(l) && len(l.after) > 0 || slices.ContainsFunc(l.after, func(i int) bool { return isWildcard(m.leaves[i]) })
	})
	beside := repeated && holdsWildcard(branchChildren(branches))
	var continued, opened startCases
	var e strings.Builder
	for i, l := range m.leaves {
		refuses := behind || beside && !l.first
		tests := m.continues(i, "")
		var start, end string
		if !repeated && l.first {
			tests = append([]string{"particle == -1"}, tests...)
		}
		if len(tests) > 0 {
			start, end = childCases(l.child, indexMark(i), i, anyOf(tests), "", particles[i], l.recv, self, undecided, types)
			continued.file(l.child, start, anyOf(tests), refuses, undecided)
		}
		if repeated && l.first {
			opens := held.slot.opens("v")
			start, end = childCases(l.child, indexMark(i), i, opens, m.store(set, true, "\t\t\t\t", undecided), particles[i], l.recv, self, undecided, types)
			opened.file(l.child, start, opens, refuses, undecided)
		}
		e.WriteString(end)
	}
	continued.join(opened)
	if held == nil || !held.slot.optional() {
		complete = fmt.Sprintf("\tif particle == -1 {\n\t\treturn %s\n\t}\n", undecided)
	}
	complete += m.store(set, repeated, "\t", undecided)
	if held != nil {
		complete += held.slot.short("v", "\t", undecided)
	}
	return m.locals(), continued.source(), e.String(), complete
}

// flattenedEntry renders the DecodeN of c, a flattenedContent whose j-th
// attribute use's value is mapped by the function uses[j], the k-th of its
// attributeWildcard's matches' leaf by matches[k], and whose i-th branch's
// child by particles[i], as elementOnlyEntry's are, a wildcardChild by its own
// decode function. It decides the documents the package doc's "# The Emitter
// seam" states for a flattened sequence or choice, and every other document
// errUndecided with the zero value of f's result: its children are matched as
// flattenedReach.matching renders it.
func (f fastFunc) flattenedEntry(c flattenedContent, uses, matches []string, particles [][]string, attribute string, types childTypes) string {
	m := c.reach.matching(particles, f.self(), entryUndecided, types)
	return f.matchingEntry(m, c.uses, c.wildcard, uses, matches, attribute)
}

// matching renders how a decode function of an element whose content r holds
// in the variable v, r's i-th branch's child mapped by fns[i], matches that
// element's children, each undecided element returning undecided, each child
// held by types. A child is matched to the branch whose start case admits it,
// no two of which admit one expanded name, and appended to r's field as that
// branch's value. A document is decided where a partition of its children
// into occurrences of r's group exists (cvc-accept clause 3), which counts
// alone decide, no occurrence of any one partition being fixed (its Note):
//
//   - A run, the consecutive children of one particle of {min occurs} i and
//     {max occurs} j, of length n, fills whole occurrences where n is a sum of
//     numbers from i to j: of ceil(n/j) of them at the least and of floor(n/i)
//     at the most, and of every number between, none where the first exceeds
//     the second; an unbounded j sets the least at one, and an i of 0 sets no
//     greatest. Of a choice, an occurrence holds children of one alternative,
//     so each run is split so apart from the others.
//   - Of a sequence that is not emptiable, one particle alone, that of index
//     closing, is not optional, since "# Particles" flattens such a sequence
//     for a repeating particle all others beside which are emptiable: each
//     occurrence holds one share of a run of that particle's, which is split as
//     a choice's is, after children of the particles ahead of it and before
//     children of those behind it, which besideStep admits.
//   - Of a sequence that is emptiable, the least number of occurrences is that
//     of opening one only where the last cannot take the child (descentStep).
//
// The variables least and most hold the least and the most occurrences the
// children so far fill, and whole whether the last child's run fills whole
// ones, tested before a child of another particle and once the element's end
// tag is read, when complete tests that some number from least to most is one
// r's {min occurs} and {max occurs} admit, or, of an emptiable group, whose
// missing occurrences match empty (cvc-accept clause 3.3), that least is at
// most that {max occurs}. index declares those of these variables, and of
// particle and run, that a test or a statement reads; where none reads particle,
// no start case sets it.
func (r flattenedReach) matching(fns [][]string, self, undecided string, types childTypes) childMatching {
	children := branchChildren(r.choices())
	complete := r.complete(undecided)
	// read is every test and statement rendered here, none of which holds a
	// name of the schema's.
	read := complete
	tests, opens := make([]string, len(r.branches)), make([]string, len(r.branches))
	for k := range r.branches {
		tests[k], opens[k] = r.step(k, undecided)
		if matchable(children[k : k+1]) {
			read += tests[k] + opens[k]
		}
	}
	cases := func(placed bool) (starts, ends string) {
		for k, b := range r.branches {
			mark := indexMark(k)
			if !placed {
				mark = ""
			}
			item := receiver{name: "item", item: &branchItem{branch: b.name, field: r.field}}
			start, end := childCases(b.child, mark, k, tests[k], opens[k], fns[k], item, self, undecided, types)
			starts += start
			ends += end
		}
		return starts, ends
	}
	starts, ends := cases(true)
	index := indexDeclaration
	if ends == "" && !strings.Contains(read, "particle") {
		starts, _ = cases(false)
		index = ""
	}
	for _, v := range []struct{ name, declaration string }{
		{"run", "\t// run counts the consecutive children of the last child's particle.\n\tvar run int\n"},
		{"least", "\t// least is the least number of occurrences the children fill.\n\tvar least int\n"},
		{"most", "\t// most is the greatest number of occurrences the children fill.\n\tvar most int\n"},
		{"whole", "\t// whole is whether run's children fill whole occurrences.\n\twhole := true\n"},
	} {
		if strings.Contains(read, v.name) {
			index += v.declaration
		}
	}
	return childMatching{mixed: types.mixed != nil, children: children, index: index, starts: starts, ends: ends, complete: complete}
}

// closing returns the least index an occurrence's last child may match in a
// group of r's that is not emptiable: 0 of a choice, and of a sequence that of
// its one particle that is not optional.
func (r flattenedReach) closing() int {
	if !r.sequence {
		return 0
	}
	return slices.IndexFunc(r.branches, func(b flattenedBranch) bool { return b.occurs.Min() > 0 })
}

// divides reports whether a run of r's k-th particle fills whole occurrences
// only at some lengths, so that its step sets the variable whole: one split
// into shares, a choice's or closing's, of {min occurs} above 1.
func (r flattenedReach) divides(k int) bool {
	return r.branches[k].occurs.Min() > 1 && (!r.sequence || k == r.closing())
}

// counted reports whether r's {min occurs} is tested against the variable
// most: not of an emptiable group, nor where it is 0 or 1, which the index
// particle decides.
func (r flattenedReach) counted() bool { return r.occurs.Min() > 1 && !r.emptiable() }

// complete renders the statement returning undecided, once the element's end
// tag is read, where no number of occurrences r's {min occurs} and {max
// occurs} admit holds the children, as matching states it, "" where every
// document matching admits the children of has one.
func (r flattenedReach) complete(undecided string) string {
	var fails []string
	for k := range r.branches {
		if r.divides(k) {
			fails = append(fails, "!whole")
			break
		}
	}
	if !r.emptiable() {
		last := r.closing()
		switch {
		case r.occurs.Min() == 0 && last > 0:
			fails = append(fails, fmt.Sprintf("particle >= 0 && particle < %d", last))
		case r.occurs.Min() == 1, last > 0:
			fails = append(fails, fmt.Sprintf("particle < %d", last))
		}
	}
	if upper, bounded := r.occurs.Max(); bounded {
		fails = append(fails, fmt.Sprintf("least > %d", upper))
	}
	if r.counted() {
		fails = append(fails, fmt.Sprintf("most < %d", r.occurs.Min()))
	}
	if len(fails) == 0 {
		return ""
	}
	return fmt.Sprintf("\tif %s {\n\t\treturn %s\n\t}\n", strings.Join(fails, " || "), undecided)
}

// step renders how a start case of matching places a child of r's k-th
// particle: test, what startCase tests of the children before it, "" where any
// may precede it; and opens, the statements it runs before the index becomes k.
func (r flattenedReach) step(k int, undecided string) (test, opens string) {
	switch {
	case r.sequence && r.emptiable():
		return "", r.descentStep(k)
	case r.sequence && k != r.closing():
		return r.besideStep(k, undecided)
	}
	return "", r.runStep(k, undecided)
}

// wholeTest renders the statement returning undecided where the last child's
// run fills no whole occurrences, which a child of another particle ends.
func wholeTest(undecided string) string {
	return fmt.Sprintf("\t\t\t\tif !whole {\n\t\t\t\t\treturn %s\n\t\t\t\t}\n", undecided)
}

// runStep renders step's opens for a particle whose runs are split into whole
// occurrences, a choice's alternative or a sequence's closing: the run before
// it, where it is another particle's, tested by wholeTest; least counting an
// occurrence each time the run passes a multiple of the particle's {max
// occurs}, and most each time it reaches one of its {min occurs}; and whole
// set for one that divides. least is counted only where r's {max occurs} is a
// number, and most only where r is counted.
func (r flattenedReach) runStep(k int, undecided string) string {
	lower := r.branches[k].occurs.Min()
	upper, bounded := r.branches[k].occurs.Max()
	_, capped := r.occurs.Max()
	measured := r.divides(k) || capped && bounded && upper > 1
	// first is what the first child of a run does.
	var first, s strings.Builder
	for j := range r.branches {
		if j != k && r.divides(j) {
			first.WriteString(wholeTest(undecided))
			break
		}
	}
	if capped && !bounded {
		first.WriteString("\t\t\t\tleast++\n")
	}
	if measured {
		first.WriteString("\t\t\t\trun = 0\n")
	}
	if first.Len() > 0 {
		fmt.Fprintf(&s, "\t\t\t\tif particle != %d {\n%s\t\t\t\t}\n", k, first.String())
	}
	switch {
	case capped && bounded && upper == 1:
		s.WriteString("\t\t\t\tleast++\n")
	case capped && bounded:
		fmt.Fprintf(&s, "\t\t\t\tif run%%%d == 0 {\n\t\t\t\t\tleast++\n\t\t\t\t}\n", upper)
	}
	if measured {
		s.WriteString("\t\t\t\trun++\n")
	}
	switch {
	case r.counted() && lower == 1:
		s.WriteString("\t\t\t\tmost++\n")
	case r.counted():
		fmt.Fprintf(&s, "\t\t\t\tif run%%%d == 0 {\n\t\t\t\t\tmost++\n\t\t\t\t}\n", lower)
	}
	switch {
	case r.divides(k) && bounded:
		fmt.Fprintf(&s, "\t\t\t\twhole = run >= %d && (run-1)/%d < run/%[1]d\n", lower, upper)
	case r.divides(k):
		fmt.Fprintf(&s, "\t\t\t\twhole = run >= %d\n", lower)
	}
	return s.String()
}

// besideStep renders step's test and opens for an optional particle of a
// sequence that is not emptiable, of index k other than closing: its first
// child follows, in one occurrence, a particle ahead of it, on closing's own
// side of it, or, k being ahead of closing, opens the next occurrence behind a
// child of closing or of a particle behind it; and any other child of it
// follows its own, fewer than its {max occurs}.
func (r flattenedReach) besideStep(k int, undecided string) (test, opens string) {
	upper, bounded := r.branches[k].occurs.Max()
	last, closing := k-1, r.closing()
	if !bounded {
		last = k
	}
	tests := []string{indexWithin(closing, last)}
	if k < closing {
		tests = []string{indexWithin(-1, last), fmt.Sprintf("particle >= %d", closing)}
	}
	if r.divides(closing) {
		opens = wholeTest(undecided)
	}
	if bounded && upper > 1 {
		tests = append(tests, fmt.Sprintf("particle == %d && run < %d", k, upper))
		opens += fmt.Sprintf("\t\t\t\tif particle != %d {\n\t\t\t\t\trun = 0\n\t\t\t\t}\n\t\t\t\trun++\n", k)
	}
	if len(tests) == 1 {
		return tests[0], opens
	}
	return "(" + strings.Join(tests, " || ") + ")", opens
}

// descentStep renders step's opens for the k-th particle of a sequence that
// is emptiable, "" where r's {max occurs} is unbounded, any children then
// filling some number of occurrences: least counts an occurrence at the first
// child, at one whose particle precedes the last child's, and at one that
// passes a multiple of its particle's {max occurs}.
func (r flattenedReach) descentStep(k int) string {
	if _, capped := r.occurs.Max(); !capped {
		return ""
	}
	upper, bounded := r.branches[k].occurs.Max()
	switch {
	case bounded && upper == 1 && k == 0:
		return "\t\t\t\tleast++\n"
	case bounded && upper == 1:
		return fmt.Sprintf("\t\t\t\tif particle < 0 || particle >= %d {\n\t\t\t\t\tleast++\n\t\t\t\t}\n", k)
	case bounded:
		return fmt.Sprintf("\t\t\t\tif particle != %[1]d {\n\t\t\t\t\trun = 0\n\t\t\t\t}\n\t\t\t\tif particle < 0 || particle > %[1]d || particle == %[1]d && run%%%[2]d == 0 {\n\t\t\t\t\tleast++\n\t\t\t\t}\n\t\t\t\trun++\n", k, upper)
	}
	return fmt.Sprintf("\t\t\t\tif particle < 0 || particle > %d {\n\t\t\t\t\tleast++\n\t\t\t\t}\n", k)
}

// scopedChild reports whether one of children, or of a sumChild's members or a
// groupSlot's alternatives, is a leafChild whose value is scoped or a unionChild
// that is, over xs:QName or xs:NOTATION, a union with such a basic member, or a
// list of any of these; a nillableChild's and a tabledChild's own decode
// function reads its bindings itself. contentParticle is a sealed sum, so the
// switch is STYLE T2's sealed-sum exception.
func scopedChild(children []contentParticle) bool {
	return slices.ContainsFunc(children, func(c contentParticle) bool {
		switch c := c.(type) {
		case leafChild:
			return c.value.scoped()
		case unionChild:
			return c.scoped()
		case sumChild:
			return scopedChild(c.members())
		case groupSlot:
			return scopedChild(branchChildren(c.alternatives()))
		}
		return false
	})
}

// gatheredMember reports whether one of children, or of a groupSlot's
// alternatives, is a sumChild one of whose members is gathered, so that
// sumChild.cases reads the variable member. contentParticle is a sealed sum, so
// the switch is STYLE T2's sealed-sum exception.
func gatheredMember(children []contentParticle) bool {
	return slices.ContainsFunc(children, func(c contentParticle) bool {
		switch c := c.(type) {
		case sumChild:
			return slices.ContainsFunc(c.branches, func(b sumBranch) bool { return b.child.gathered() })
		case groupSlot:
			return gatheredMember(branchChildren(c.alternatives()))
		}
		return false
	})
}

// childSwitch renders, as loop, the switch on the token n that the loop of a
// decode function reading an element's content runs, each undecided token
// returning undecided: starts, the cases of its switch on a start tag, as a
// childMatching or wildcardEntry renders them and preceded, in a DecodeN, by
// the document element's own; where mixed is false, character data at depth 1
// that whiteSpaceOnly rejects undecided (cvc-complex-type clause 1.3), and
// where it is true, no test of any, since the runReader the loop then reads by
// takes each run at depth 1 ahead of it; the character data of a child at
// depth 2 gathered into content; and ends, the cases of its switch on the
// variable index, particle or match, once a child's end tag returns depth to
// 1. It renders, as buffer, the declaration of content, which its caller
// writes before the loop. Only the cases in ends read content, so where ends
// is "" buffer is "" and loop neither gathers content nor switches on index.
// children are the particles starts and ends are rendered for, nil for
// wildcardEntry's. Where scopedChild reports them, a case in ends calls a
// function that takes a lookup, which elementCases passes child's bindings: buffer
// then also declares child, and loop sets it to each start tag the switch
// admits, so that, at a child's end tag, it is that child's (Datatypes
// §3.3.18). Where gatheredMember reports them, buffer also declares member, which
// the cases of a sumChild set and read. Where descends is false, every case of
// starts continues, reading its child through its end tag, so loop renders no
// depth++ after the switch on a start tag, which no case would reach. attributes
// is the element's type's attributeSet: loop counts, ahead of starts, each start
// tag at depth 1 whose expanded name attributes.counted lists, whichever
// particle, wildcard or {open content} then takes the child, nilled or not, in
// the counter buffer declares for that name, and, likewise, one of a name
// attributes.valued lists in the unread variable buffer declares for it beside
// the values, which childTypes.reading's statements append to; and assertions is
// contentAssertions of attributes, which its caller runs once the element's end
// tag is read. A mixed content no child can match has neither a start case nor a
// test of character data, so its switch binds no n where it counts no child,
// nothing then reading it.
func childSwitch(index, starts, ends, undecided string, attributes attributeSet, children []contentParticle, mixed, descends bool) (buffer, loop, assertions string) {
	var reset, gather, end string
	advance := ""
	if descends {
		advance = "\t\t\tdepth++\n"
	}
	if ends != "" {
		buffer = "\tvar content []byte\n"
		reset = "\t\t\tcontent = content[:0]\n"
		if gatheredMember(children) {
			buffer += "\t// member is the index, in group order, of the substitution group member the\n\t// child whose content is gathered matched, where its particle is a head's.\n\tvar member int\n"
		}
		if scopedChild(children) {
			buffer += "\t// child is the start tag of the child whose content is gathered.\n\tvar child *xmltree.StartElement\n"
			reset += "\t\t\tchild = n\n"
		}
		gather = "\t\t\tif depth == 2 {\n\t\t\t\tcontent = append(content, n.Data()...)\n\t\t\t}\n"
		end = fmt.Sprintf("\t\t\tif depth != 1 {\n\t\t\t\tcontinue\n\t\t\t}\n\t\t\tswitch %s {\n%s\t\t\t}\n", index, ends)
	}
	characters := ""
	if !mixed {
		gather = fmt.Sprintf("\t\t\tif depth == 1 && !whiteSpaceOnly(n.Data()) {\n\t\t\t\treturn %s\n\t\t\t}\n", undecided) + gather
	}
	if gather != "" {
		characters = "\t\tcase *xmltree.CharData:\n" + gather
	}
	var counts strings.Builder
	for i, name := range attributes.counted() {
		counter := counterName(i)
		buffer += fmt.Sprintf("\t// %s is how many children of the expanded name %q the element has.\n\tvar %[1]s int\n", counter, name.String())
		fmt.Fprintf(&counts, "\t\t\tif depth == 1 && n.Name().Space() == %q && n.Name().Local() == %q {\n\t\t\t\t%s++\n\t\t\t}\n", name.Space, name.Local, counter)
	}
	for i, r := range attributes.valued() {
		values, unread, held := valuesName(i), unreadName(i), "[]*big.Int"
		if r.text {
			held = "[]string"
		}
		buffer += fmt.Sprintf("\t// %[1]s holds the value of each child of the expanded name %[3]q, a\n\t// nilled one having none, and %[2]s how many of them no case has read.\n\tvar %[1]s %[4]s\n\tvar %[2]s int\n", values, unread, r.name.String(), held)
		fmt.Fprintf(&counts, "\t\t\tif depth == 1 && n.Name().Space() == %q && n.Name().Local() == %q {\n\t\t\t\t%s++\n\t\t\t}\n", r.name.Space, r.name.Local, unread)
	}
	bound := "n := "
	if starts == "" && gather == "" && counts.Len() == 0 {
		bound = ""
	}
	return buffer, fmt.Sprintf(`		switch %[7]sn.(type) {
		case *xmltree.StartElement:
%[8]s			switch {
%[1]s			default:
				return %[2]s
			}
%[3]s%[6]s%[4]s		case *xmltree.EndElement:
			depth--
%[5]s		}
`, starts, undecided, reset, characters, end, advance, bound, counts.String()), attributes.contentAssertions(undecided)
}

// source renders the parameters, results and body of the decode function of
// c, a nestedChild's content, whose j-th attribute use's value is mapped by
// uses[j], whose attributeWildcard's i-th match's leaf by matches[i], each
// value of the raw-content struct attribute, and whose i-th taker's by
// particles[i], as elementOnlyEntry's are. Called with the reader r, the
// start tag n r has just read and nestedHead's parameter, which its caller's
// startAdmits admits with c's attribute uses, it reads n's attributes as
// startSource renders them, with the cases wildcardCases renders for c's
// attributeWildcard, nillable as it is, then r through n's end tag, matching
// n's children as c's sequenceContent's source renders it, its open's cases
// around that source's, the variables it reads declared before the loop as
// its locals, each child held by types, and returns ok true with the value
// those set where it decides the element as the package doc's "# The Emitter
// seam" states for a nested child, and c's zero value and ok false for every
// other element, a fault of r's among them; its caller then reads r no
// further. Its source names no declaration and no caller, so it is the same
// from every caller.
func (c nestedContent) source(uses, matches []string, particles [][]string, attribute string, types childTypes, nillable bool) string {
	locals, starts, ends, complete := c.content.source(particles, c.open != nil, selfName, nestedUndecided, types)
	m := childMatching{mixed: types.mixed != nil, children: c.content.particles(), locals: locals, index: c.content.index(), starts: c.open.cases(starts, particles, nestedUndecided, types), ends: ends, complete: complete}
	return m.nestedSource(c, uses, matches, attribute, nillable)
}

// source renders the parameters, results and body of the decode function of
// c, a nestedChild's content, its arguments as nestedContent.source's and its
// i-th branch's child mapped by particles[i], matching its element's children
// as flattenedReach.matching renders it, as nestedSource states it.
func (c nestedFlattened) source(uses, matches []string, particles [][]string, attribute string, types childTypes, nillable bool) string {
	return c.reach.matching(particles, selfName, nestedUndecided, types).nestedSource(c, uses, matches, attribute, nillable)
}

// nestedSource renders the parameters, results and body of the decode
// function of c, a nestedChild's element-only or mixed content whose
// children m matches, each undecided one returning nestedUndecided,
// nestedHead's parameter and self rendered for c, its attributes read from
// the start tag n as nestedContent.source states it.
func (m childMatching) nestedSource(c nestedVariety, uses, matches []string, attribute string, nillable bool) string {
	// Only a leafChild's, a unionChild's or a sumChild's gathered member's start
	// case falls through to depth++, and each renders an end case.
	buffer, loop, assertions := childSwitch("particle", m.starts, m.ends, nestedUndecided, c.attributeUses(), m.children, m.mixed, m.ends != "")
	parameter, self := nestedHead(c)
	return fmt.Sprintf(`(r nodeReader, n *xmltree.StartElement%[8]s) (%[1]s, bool) {
	var zero, v %[1]s
%[9]s%[2]s%[10]s	// depth is 0 once n's end tag is read, 1 in n and 2 in a child.
	depth := 1
%[7]s%[6]s%[5]s	for depth > 0 {
		n, err := %[11]s
		if err != nil {
			return zero, false
		}
%[3]s	}
%[4]s	return v, true
}
`, c.structName(), startSource(c.attributeUses(), uses, wildcardCases(c.attributeWildcard(), matches, attribute, selfName, nestedUndecided, nillable), false, selfName, nestedUndecided)+handedSource(m.children, c.attributeUses().uses, c.attributeWildcard(), ":=", inheritedName), loop, m.complete+assertions, buffer, m.locals, m.index, parameter, self, runsSource(m.mixed)+textSource(m.mixed, nestedUndecided), nextToken(m.mixed))
}

// source renders the parameters, results and body of the decode function of c,
// a nestedChild's content, whose j-th attribute use's value is mapped by
// uses[j], whose attributeWildcard's i-th match's leaf by matches[i], each
// value of the raw-content struct attribute, and whose choiceMatch's i-th
// leaf's by particles[i], as choiceEntry's are. Called with the reader r, the
// start tag n r has just read and nestedHead's parameter, which its caller's
// startAdmits admits with c's attribute uses, it reads n's attributes as
// startSource renders them, with the cases wildcardCases renders for c's
// attributeWildcard, nillable as it is, then r through n's end tag, matching
// n's children as choiceSource renders it, each held by types, and returns ok
// true with the value those set, the bare sealed interface where c is sealed,
// where it decides the element as the package doc's "# The Emitter seam"
// states for a nested child, and c's zero value and ok false for every other
// element, a fault of r's among them; its caller then reads r no further. Its
// source names no declaration and no caller, so it is the same from every
// caller.
func (c nestedChoice) source(uses, matches []string, particles [][]string, attribute string, types childTypes, nillable bool) string {
	mixed := types.mixed != nil
	locals, starts, ends, complete := choiceSource(c.branches, c.held, particles, selfName, nestedUndecided, types)
	// Only a leafChild's, a unionChild's or a sumChild's gathered member's start
	// case falls through to depth++, and each renders an end case.
	buffer, loop, assertions := childSwitch("particle", starts, ends, nestedUndecided, c.uses, branchChildren(c.branches), mixed, ends != "")
	parameter, self := nestedHead(c)
	return fmt.Sprintf(`(r nodeReader, n *xmltree.StartElement%[7]s) (%[1]s, bool) {
	var zero, v %[1]s
%[8]s%[2]s%[9]s	// bI holds the branch struct of the alternative at index I.
%[3]s	// depth is 0 once n's end tag is read, 1 in n and 2 in a child.
	depth := 1
	// particle is the index, in {particles} order depth-first, of the element
	// or wildcard particle the last child matched, -1 before the first child.
	particle := -1
%[6]s	for depth > 0 {
		n, err := %[10]s
		if err != nil {
			return zero, false
		}
%[4]s	}
%[5]s	return v, true
}
`, c.name, startSource(c.attributeUses(), uses, wildcardCases(c.attributeWildcard(), matches, attribute, selfName, nestedUndecided, nillable), false, selfName, nestedUndecided)+handedSource(branchChildren(c.branches), c.attributeUses().uses, c.attributeWildcard(), ":=", inheritedName), locals, loop, complete+assertions, buffer, parameter, self, runsSource(mixed)+textSource(mixed, nestedUndecided), nextToken(mixed))
}

// source renders the parameters, results and body of the decode function of c,
// a nestedChild's content, whose j-th attribute use's value is mapped by
// uses[j] and whose attributeWildcard's i-th match's leaf by matches[i], each
// value of the raw-content struct attribute, as emptyContentEntry's are.
// Called with the reader r, the start tag n r has just read and nestedHead's
// parameter, which its caller's startAdmits admits with c's attribute uses, it
// reads n's attributes as startSource renders them, with the cases
// wildcardCases renders for c's attributeWildcard, nillable as it is, then r
// through n's end tag, testing what n holds by noContent, as emptyContentEntry
// tests what its document element holds, and returns ok true with the value
// startSource sets where it decides the element as the package doc's "# The
// Emitter seam" states for a nested child, and c's zero value and ok false for
// every other element, a fault of r's among them; its caller then reads r no
// further. Its source names no declaration and no caller, so it is the same
// from every caller.
func (c nestedEmpty) source(uses, matches []string, attribute string, nillable bool) string {
	parameter, self := nestedHead(c)
	return fmt.Sprintf(`(r nodeReader, n *xmltree.StartElement%[3]s) (%[1]s, bool) {
	var zero, v %[1]s
%[4]s%[2]s	if !noContent(r) {
		return zero, false
	}
	return v, true
}
`, c.name, startSource(c.uses, uses, wildcardCases(c.wildcard, matches, attribute, selfName, nestedUndecided, nillable), true, selfName, nestedUndecided), parameter, self)
}

// source renders the parameters, results and body of the decode function of
// c, a nestedChild's content, whose j-th attribute use's value is mapped by
// uses[j], whose attributeWildcard's i-th match's leaf by matches[i], each
// value of the raw-content struct attribute, and whose character content by
// content, as simpleContentEntry's are. Called with the reader r, the start
// tag n r has just read and nestedHead's parameter, which its caller's
// startAdmits admits with c's attribute uses, it reads n's attributes as
// startSource renders them, with the cases wildcardCases renders for c's
// attributeWildcard, nillable as it is, then r through n's end tag, gathering
// n's character data into the variable content, which simpleContent.store maps
// once that end tag is read, under n's own bindings, and returns ok true with
// the value those set where it decides the element as the package doc's "# The
// Emitter seam" states for a nested child, and c's zero value and ok false for
// every other element, a fault of r's among them; its caller then reads r no
// further. No start tag is admitted inside n, so the first end tag r reads is
// n's own. Its source names no declaration and no caller, but renders c's
// whenEmpty and calls content, so it is the same from every caller whose
// element's declaration has the same {value constraint}, and no other.
func (c nestedSimple) source(uses, matches []string, content, attribute string, nillable bool) string {
	parameter, self := nestedHead(c)
	return fmt.Sprintf(`(r nodeReader, n *xmltree.StartElement%[4]s) (%[1]s, bool) {
	var zero, v %[1]s
%[5]s%[2]s	var content []byte
	for {
		t, err := r.Token()
		if err != nil {
			return zero, false
		}
		switch t := t.(type) {
		case *xmltree.StartElement:
			return zero, false
		case *xmltree.CharData:
			content = append(content, t.Data()...)
		case *xmltree.EndElement:
%[3]s			return v, true
		}
	}
}
`, c.name, startSource(c.uses, uses, wildcardCases(c.wildcard, matches, attribute, selfName, nestedUndecided, nillable), true, selfName, nestedUndecided), c.store(content, "n.LookupPrefix", parentName, nestedUndecided, 3), parameter, self)
}

// nestedHead renders, for a decode function of c, a nestedChild's content, its
// contextParameters, by what takesParent and takesInherited answer of a
// nestedChild of that content, and its selfSource, which it runs ahead of the
// statements reading its element's attributes. nestedVariety is a closed sum, so
// the assertion is STYLE T2's sealed-sum exception.
func nestedHead(c nestedVariety) (parameter, self string) {
	own := records(c.takers(), c.attributeUses().uses, c.attributeWildcard())
	simple, isSimple := c.(nestedSimple)
	return contextParameters(own || isSimple && simple.takesParent(), slices.ContainsFunc(c.takers(), takesInherited)), selfSource(own)
}

// nestedHeader renders the doc comment of name, the decode function of a
// nestedChild's content whose type the walk named typ, which its source
// method renders.
func nestedHeader(name, typ string) string {
	return commentLines(name + " decodes, from the start tag n the reader r has just read through its end tag, an element of type " + typ + " nested in a document element, as package github.com/kud360/goxsd8/codegen's doc states under \"The Emitter seam\". It answers ok false, and the zero " + typ + ", for an element it does not decide, its caller then reading r no further.")
}

// nillableHeader renders the doc comment of name, the decode function of a
// nillableChild whose value is of the type typ, which its source method
// renders.
func nillableHeader(name, typ string) string {
	return commentLines(name + " decodes, from the start tag n the reader r has just read through its end tag, a child of a nillable element declaration, nilled or not, as package github.com/kud360/goxsd8/codegen's doc states under \"The Emitter seam\". It answers ok false, and the nil " + typ + ", for a child it does not decide, its caller then reading r no further.")
}

// tabledHeader renders the doc comment of name, the decode function of a
// tabledChild of the expanded name element whose value is of the type typ, which
// its source method renders.
func tabledHeader(name string, element xsd.QName, typ string) string {
	return commentLines(name + " decodes, from the start tag n the reader r has just read through its end tag, an element " + element.String() + " by the type its declaration's {type table} selects, as package github.com/kud360/goxsd8/codegen's doc states under \"The Emitter seam\". It answers ok false, and the zero " + typ + ", for an element it does not decide, its caller then reading r no further.")
}

// wildcardHeader renders the doc comment of name, the decode function of a
// wildcardChild, which its source method renders, whose value is of the
// raw-content struct element.
func wildcardHeader(name, element string) string {
	return commentLines(name + " decodes, from the start tag n the reader r has just read through its end tag, a child a wildcard admits, held raw as package github.com/kud360/goxsd8/codegen's doc states under \"The Emitter seam\". It answers ok false, and the zero " + element + ", for a child it does not decide, its caller then reading r no further.")
}

// emptyContentEntry renders the DecodeN of c, an emptyContent whose j-th
// attribute use's value is mapped by the function uses[j], as renderFast's
// useFunctions names it, and the leaf of the k-th of its attributeWildcard's
// matches by matches[k], its staged function where it is not bare and the
// Emitter's function otherwise. It decides the documents the package doc's "#
// The Emitter seam" states for a complex type of empty content, and every
// other document errUndecided with the zero value of f's result, as
// elementOnlyEntry does: its document element's start tag is admitted by
// startTest, and its attributes read as startSource renders them, after
// nilledStart's statements, with startTest's cases for c's attributeWildcard,
// where it has one, each value of the raw-content struct attribute, and a
// start tag inside the document element, or character data of any length but
// zero in it, is undecided. The Reader reports an empty CDATA section as
// character data of length zero, and a comment or a processing instruction as
// none. A decided document's value holds, in each use's field, what
// startSource sets it to, f's table declared before the loop, and finish's
// tests run once the document is read.
func (f fastFunc) emptyContentEntry(c emptyContent, uses, matches []string, attribute string) string {
	start, wildcard := f.startTest(c.uses.uses, c.wildcard, matches, attribute)
	return fmt.Sprintf(`
%[1]sfunc Decode%[2]s(data []byte) (%[7]s, error) {
%[8]s%[6]s	r := xmltree.NewReader("", bytes.NewReader(data))
	// depth is 0 outside the document element and 1 in it.
	depth := 0
	for {
		n, err := r.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return zero, errUndecided
		}
		switch n := n.(type) {
		case *xmltree.StartElement:
			switch {
			case depth == 0 && %[3]s:
%[4]s			default:
				return zero, errUndecided
			}
			depth++
		case *xmltree.CharData:
			if depth == 1 && n.Data() != "" {
				return zero, errUndecided
			}
		case *xmltree.EndElement:
			depth--
		}
	}
%[5]s}
`, f.entryHeader("Decode", "decodes"), f.name, start, f.nilledStart(c.uses, uses, wildcard)+startSource(c.uses, uses, wildcard, true, f.self(), entryUndecided), f.finish(""), f.table(), f.result(), f.locals())
}

// simpleContentEntry renders the DecodeN of c, a simpleContentRoot whose j-th
// attribute use's value is mapped by the function uses[j], the leaf of the k-th
// of its attributeWildcard's matches by matches[k], and its character content
// by content, each its staged function where it is not bare and the Emitter's
// function otherwise. It decides the documents the package doc's "# The Emitter
// seam" states for a complex type of simple content, and every other document
// errUndecided with the zero value of f's result, as elementOnlyEntry does: its
// document element's start tag is admitted by startTest, and its attributes
// read as startSource renders them, after nilledStart's statements, which read
// a nilled one to its end tag and map no content of it, with startTest's cases
// for c's attributeWildcard, where it has one, each value of the raw-content
// struct attribute, and a start tag inside the document element is undecided
// (cvc-complex-type clause 1.2). The document element's character data is
// gathered into the variable content, across comments and processing
// instructions, which the Reader reports apart, as its ·initial value· is
// (key-iv), and mapped whole, once the document is read, by
// simpleContent.store. A decided document's value holds, in each use's field,
// what startSource sets it to, f's table declared before the loop, where the
// content joins none, fastFunction declining one of role idIdentity or
// idrefIdentity, and finish's tests then run.
func (f fastFunc) simpleContentEntry(c simpleContentRoot, uses, matches []string, content, attribute string) string {
	start, wildcard := f.startTest(c.uses.uses, c.wildcard, matches, attribute)
	var root, bind string
	if c.value.scoped() {
		root = "\t// root is the document element's start tag.\n\tvar root *xmltree.StartElement\n"
		bind = "\t\t\troot = n\n"
	}
	return fmt.Sprintf(`
%[1]sfunc Decode%[2]s(data []byte) (%[8]s, error) {
%[9]s	r := xmltree.NewReader("", bytes.NewReader(data))
%[6]s	var content []byte
	// depth is 0 outside the document element and 1 in it.
	depth := 0
	for {
		n, err := r.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return zero, errUndecided
		}
		switch n := n.(type) {
		case *xmltree.StartElement:
			switch {
			case depth == 0 && %[3]s:
%[4]s			default:
				return zero, errUndecided
			}
%[7]s			depth++
		case *xmltree.CharData:
			if depth == 1 {
				content = append(content, n.Data()...)
			}
		case *xmltree.EndElement:
			depth--
		}
	}
%[5]s}
`, f.entryHeader("Decode", "decodes"), f.name, start, f.nilledStart(c.uses, uses, wildcard)+startSource(c.uses, uses, wildcard, true, f.self(), entryUndecided), f.finish(c.store(content, "root.LookupPrefix", "", entryUndecided, 1)), f.table()+root, bind, f.result(), f.locals())
}

// admitsHeader renders the doc comment of name, the function making the test
// wildcardChild.admits renders of a start tag, once for every wildcard of one
// test: a wildcard whose test names each of n declarations may stand in the
// content of each of n types.
func admitsHeader(name string) string {
	return commentLines(name + " reports whether a wildcard takes a child of the start tag n by its expanded name, as package github.com/kud360/goxsd8/codegen's doc states under \"The Emitter seam\".")
}

// wildcardEntry renders the DecodeN of c, a wildcardContent, whose match's
// decode function and name test fns names, as wildcardFunction returns them,
// none where c's decision has no match. It decides the documents the package
// doc's "# The Emitter seam" states for a wildcard wrapper, and every other
// document errUndecided with the zero value of f's result, as elementOnlyEntry
// does: its document element's start tag is admitted with no attribute use,
// nilledStart's statements and startSource's run on it, and its child, where the
// name test admits it, is read through its end tag by the decode function, whose
// value the field holds, and, failing that, taken by rawCase, of a laxWildcard
// or a skipWildcard, or of a namedWildcard that holds a name raw; a second
// child, a child neither takes, an element in a child held raw, character data
// outside the child but XML 1.0's S, or no child at all is undecided (cvc-accept
// clauses 1.2 and 1.1 for the count). As soon as a raw child is taken, the field
// holds what rawElement makes of its start tag, and once its end tag is read,
// the field's Text holds its character content as read. A laxWildcard's raw case
// and a namedWildcard's test the child by laxAttributeTest of c's attributes.
// wildcardDecision is a sealed sum, so the switch is STYLE T2's sealed-sum
// exception.
func (f fastFunc) wildcardEntry(c wildcardContent, fns []string) string {
	var starts, ends string
	if len(fns) > 0 {
		starts = c.match().cases("match = 1", "match == -1", "", fns, receiver{name: "v"}, entryUndecided, childTypes{})
	}
	holds, refuses, attributeTest := true, "", ""
	switch d := c.decision.(type) {
	case laxWildcard:
		refuses, attributeTest = d.raw.behind(d.matches.names()).refuses(), laxAttributeTest(c.attributes, entryUndecided)
	case skipWildcard:
		refuses = d.raw.refuses()
	case namedWildcard:
		holds, refuses, attributeTest = len(d.held) > 0, "!"+namedIn(d.held, "n"), laxAttributeTest(c.attributes, entryUndecided)
	}
	if holds {
		starts += rawCase(refuses, attributeTest, c.field)
		ends = fmt.Sprintf("\t\t\tcase 0:\n\t\t\t\tv.%s.Content.Text = string(content)\n", c.field)
	}
	buffer, loop, assertions := childSwitch("match", fmt.Sprintf("\t\t\tcase depth == 0 && %s:\n%s", startAdmits(f.element, nil, false, f.nillable != nil), f.nilledStart(c.uses, nil, "")+startSource(c.uses, nil, "", false, f.self(), entryUndecided))+starts, ends, entryUndecided, c.uses, nil, false, true)
	return fmt.Sprintf(`
%[1]sfunc Decode%[2]s(data []byte) (%[5]s, error) {
%[6]s	r := xmltree.NewReader("", bytes.NewReader(data))
	// depth is 0 outside the document element, 1 in it and 2 in its child.
	depth := 0
	// match is -1 before the child, 1 once one naming a match of the wildcard is
	// read and 0 for any other, held raw.
	match := -1
%[8]s%[4]s	for {
		n, err := r.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return zero, errUndecided
		}
%[3]s	}
%[7]s}
`, f.entryHeader("Decode", "decodes"), f.name, loop, buffer, f.result(), f.locals(), f.finish("\tif match == -1 {\n\t\treturn zero, errUndecided\n\t}\n"+assertions), f.table())
}

// anyTypeEntry renders the DecodeN of an anyTypeRoot. It decides the documents
// the package doc's "# The Emitter seam" states for a document element of
// xs:anyType itself, and every other document errUndecided with N's zero
// value: the document element must have f's expanded name, rawContent must hold
// it, which tests its attributes and each element in it, and the Reader must
// then reach the end of the document without a fault, so that the document is
// well-formed. N holds what rawContent makes of the document element, white
// space included. An xsi:nil on it is rawContent's to refuse, whatever the
// {nillable} of f's declaration, so startAdmits has none to admit.
func (f fastFunc) anyTypeEntry() string {
	return f.wholeEntry(f.table(), rawContentName+"(r, n, "+selfName+")", f.name+"(c)")
}

// tableEntry renders the DecodeN of c, a tableRoot whose child's decode function
// is fn. It decides the documents the package doc's "# The Emitter seam" states
// for a declaration with a {type table}, and every other document errUndecided
// with the zero value of f's result, as anyTypeEntry does: the document element
// must have f's expanded name, fn must decode it, given no [inherited
// attributes], which a validation root has none of, and f's table, where it has
// one, must then be resolved.
func (f fastFunc) tableEntry(c tableRoot, fn string) string {
	return f.wholeEntry(f.table()+handedDeclaration([]contentParticle{c.child}), fn+"("+childArguments(c.child, heldElement)+")", "c")
}

// wholeEntry renders the DecodeN of a document element that call, on the reader
// r and its start tag n, reads through its end tag, returning the variable c and
// whether it decides it: locals, declarations ahead of the token loop, and
// value, c as an expression of f's result. The Reader must then reach the end of
// the document without a fault, so that the document is well-formed, and f's
// resolved test hold.
func (f fastFunc) wholeEntry(locals, call, value string) string {
	return fmt.Sprintf(`
%[1]sfunc Decode%[2]s(data []byte) (%[4]s, error) {
	var zero, v %[4]s
%[5]s	r := xmltree.NewReader("", bytes.NewReader(data))
	for {
		n, err := r.Token()
		if errors.Is(err, io.EOF) {
%[8]s			return v, nil
		}
		if err != nil {
			return zero, errUndecided
		}
		switch n := n.(type) {
		case *xmltree.StartElement:
			if !(%[3]s) {
				return zero, errUndecided
			}
			c, ok := %[6]s
			if !ok {
				return zero, errUndecided
			}
			v = %[7]s
		}
	}
}
`, f.entryHeader("Decode", "decodes"), f.name, startAdmits(f.element, nil, true, false), f.result(), locals, call, value, f.resolved())
}

// rawCase renders the case a wildcardContent's DecodeN takes for the child no
// match's case took, the variable match then set to 0 and the field holding
// what rawElement makes of its start tag: a child for whose start tag n
// refuses, the Go boolean expression a rawChild's refuses renders or one true
// of each name a namedWildcard does not hold raw, "" for none, is true returns
// undecided, and then attributeTest, the statements laxAttributeTest renders
// or none, runs.
func rawCase(refuses, attributeTest, field string) string {
	var s strings.Builder
	s.WriteString("\t\t\tcase depth == 1 && match == -1:\n")
	if refuses != "" {
		fmt.Fprintf(&s, "\t\t\t\tif %s {\n\t\t\t\t\treturn zero, errUndecided\n\t\t\t\t}\n", refuses)
	}
	s.WriteString(attributeTest)
	fmt.Fprintf(&s, "\t\t\t\tmatch = 0\n\t\t\t\tv.%s = rawElement(n)\n", field)
	return s.String()
}

// laxAttributeTest renders the statements a laxWildcard's or a namedWildcard's
// raw case, and rawContent, runs on the start tag n of an element it holds raw:
// one carrying an attribute in the XML Schema Instance namespace but
// xsi:schemaLocation and xsi:noNamespaceSchemaLocation, or one whose expanded
// name attributes lists, returns undecided.
func laxAttributeTest(attributes []xsd.QName, undecided string) string {
	listed := ""
	if len(attributes) > 0 {
		listed = " || slices.Contains([][2]string{" + quotedNames(attributes) + "}, name)"
	}
	return fmt.Sprintf("\t\t\t\tfor _, a := range n.Attributes() {\n\t\t\t\t\tname := [2]string{a.Name().Space(), a.Name().Local()}\n\t\t\t\t\tif name[0] == xsiNamespace && name[1] != \"schemaLocation\" && name[1] != \"noNamespaceSchemaLocation\"%s {\n\t\t\t\t\t\treturn %s\n\t\t\t\t\t}\n\t\t\t\t}\n", listed, undecided)
}

// namedIn renders the test that the expanded name of the start tag the
// variable v holds is one names lists, "" where names is empty.
func namedIn(names []xsd.QName, v string) string {
	if len(names) == 0 {
		return ""
	}
	return fmt.Sprintf("slices.Contains([][2]string{%s}, [2]string{%s.Name().Space(), %[2]s.Name().Local()})", quotedNames(names), v)
}

// quotedNames renders names as the elements of a [][2]string literal, each
// a namespace name and a local name, in order.
func quotedNames(names []xsd.QName) string {
	quoted := make([]string, len(names))
	for i, n := range names {
		quoted[i] = fmt.Sprintf("{%q, %q}", n.Space, n.Local)
	}
	return strings.Join(quoted, ", ")
}

// useNames renders the arguments after the expanded name that admitted is
// called with on the start tag of an element of a complex type whose
// attribute uses are uses: one per use's expanded name, in order, but a refused
// use's, so that admitted refuses the element carrying it.
func useNames(uses []attributeUse) string {
	var args strings.Builder
	for _, u := range uses {
		if u.refused() {
			continue
		}
		fmt.Fprintf(&args, ", [2]string{%q, %q}", u.name.Space, u.name.Local)
	}
	return args.String()
}

// startTest renders the test a DecodeN makes of a start tag n read at depth
// 0, of f's document element, whose type's attribute uses are uses and whose
// {attribute wildcard} is w, nil where it has none, and the cases its
// attribute switch takes for w: startAdmits' test of f's expanded name and
// uses, open where w is not nil and nillable where f is, and wildcardCases'
// cases for w, nillable alike, the i-th of its matches' leaves mapped by the
// function matches[i], each value of the raw-content struct attribute, the
// case of each undecided attribute returning entryUndecided.
func (f fastFunc) startTest(uses []attributeUse, w *attributeWildcard, matches []string, attribute string) (start, wildcard string) {
	return startAdmits(f.element, uses, w != nil, f.nillable != nil), wildcardCases(w, matches, attribute, f.self(), entryUndecided, f.nillable != nil)
}

// startAdmits renders the test a decode function makes of a start tag n it
// admits for an element of the expanded name name, of a type whose attribute
// uses are uses: where open is false, admitted with name and uses' names,
// which tests n's attributes too; and, where it is true, the element's type
// having an {attribute wildcard} or being xs:anyType itself, the test that n
// has name, leaving each attribute to the statements that read n's
// attributes. nillable is whether that element's declaration is, xsi:nil
// then admitted beside uses' names, for isNilled to read.
func startAdmits(name xsd.QName, uses []attributeUse, open, nillable bool) string {
	if !open {
		names := useNames(uses)
		if nillable {
			names += ", " + xsiNilName
		}
		return fmt.Sprintf("admitted(n, %q, %q%s)", name.Space, name.Local, names)
	}
	return fmt.Sprintf("n.Name().Space() == %q && n.Name().Local() == %q", name.Space, name.Local)
}

// startSource renders the statements a decode function of an element of a
// complex type whose attributeSet is uses, the j-th's value mapped by the
// function fns[j], runs once startAdmits admits the element's start tag n, open
// where the type has an attributeWildcard, none but the last below where there
// is no use and wildcard is "": they match each attribute to a use by expanded
// name and set that use's field as useStore does from the attribute's
// normalized value, self the idElement its ID or IDREF value is recorded on,
// and, where the use's absence is not absentNil, a bool of its own. A refused
// use has no case, so its attribute, where admitted has not refused the element,
// meets the one wildcardCases renders for it, and its bool is never set. Once
// n's attributes are read, one of an absentUndecided use not set returns
// undecided (cvc-complex-type clause 3), and then each absentSupplied use whose
// bool is not set has its field set as useStore does from the {lexical form} it
// carries, by the same function and under the same tests as a present
// attribute's: after the loop, so that a {lexical form} those tests reject
// leaves no document holding the attribute undecided. Last, startAssertions'
// statements test, over the fields so set, the type's {assertions} the start
// tag decides (cvc-complex-type clause 6): each of a childless element, one
// that is nilled or whose type's content is empty or simple, whichever
// attributes it has, and otherwise those that read no child. wildcard, the
// cases wildcardCases renders, follows the uses' cases, so a use takes an
// attribute ahead of the {attribute wildcard} (cvc-complex-type clause 2.1).
// absence is a sealed sum, so the switch is STYLE T2's exception.
func startSource(uses attributeSet, fns []string, wildcard string, childless bool, self, undecided string) string {
	var attributes, supplied strings.Builder
	var present, constrained []string
	for j, u := range uses.uses {
		has := "has" + u.field
		set := fmt.Sprintf("\t\t\t\t\t\t%s = true\n", has)
		switch a := u.absent.(type) {
		case absentNil:
			set = ""
		case absentUndecided:
			present = append(present, has)
		case absentSupplied:
			constrained = append(constrained, has)
			fmt.Fprintf(&supplied, "\t\t\t\tif !%s {\n%s\t\t\t\t}\n", has, useStore(u, fns[j], strconv.Quote(a.lexical), self, undecided, 5))
		}
		if u.refused() {
			continue
		}
		fmt.Fprintf(&attributes, "\t\t\t\t\tcase [2]string{%q, %q}:\n%s%s", u.name.Space, u.name.Local, useStore(u, fns[j], "a.Value()", self, undecided, 6), set)
	}
	var declare, loop, test string
	if len(present) > 0 {
		declare = fmt.Sprintf("\t\t\t\t// hasF is true once an attribute matched the required use of the\n\t\t\t\t// field F (cvc-complex-type clause 3).\n\t\t\t\tvar %s bool\n", strings.Join(present, ", "))
		test = fmt.Sprintf("\t\t\t\tif !%s {\n\t\t\t\t\treturn %s\n\t\t\t\t}\n", strings.Join(present, " || !"), undecided)
	}
	if len(constrained) > 0 {
		declare += fmt.Sprintf("\t\t\t\t// hasF is true once an attribute matched the use of the field F,\n\t\t\t\t// whose {value constraint} supplies the value of an absent one\n\t\t\t\t// (sic-attrDefault).\n\t\t\t\tvar %s bool\n", strings.Join(constrained, ", "))
	}
	if cases := attributes.String() + wildcard; cases != "" {
		loop = fmt.Sprintf("\t\t\t\tfor _, a := range n.Attributes() {\n\t\t\t\t\tswitch [2]string{a.Name().Space(), a.Name().Local()} {\n%s\t\t\t\t\t}\n\t\t\t\t}\n", cases)
	}
	return declare + loop + test + supplied.String() + uses.startAssertions(childless, undecided)
}

// useStore renders the statements, indented by indent tabs, that set u's field
// to the value the function fn maps lexical to, a Go expression of a string:
// itself where the field is no pointer, u not optional or its mapping a
// unionMapping, and a pointer to it otherwise, by pointTo where u is pointed, and
// by copySource where a leafMapping's value is copied; and test the value, or
// record it on self, by the mapping's roleTests. A lexical fn rejects returns
// undecided. valueMapping is a sealed sum, so the switch is STYLE T2's exception.
func useStore(u attributeUse, fn, lexical, self, undecided string, indent int) string {
	var call string
	var copies bool
	store := fmt.Sprintf("v.%s = &s", u.field)
	// The bindings are the element's, which a constant's lexical does not read:
	// constrainedMapping admits no constrained use of a scoped leafMapping, and
	// one of a scoped unionMapping only where a basic member ahead of every
	// scoped one accepts the constant.
	switch m := u.mapping.(type) {
	case leafMapping:
		call = m.value.call(fn, "[]byte("+lexical+")", "n.LookupPrefix")
		copies = copied(m.value)
	case unionMapping:
		call = m.call(fn, "[]byte("+lexical+")", "n.LookupPrefix")
		store = fmt.Sprintf("v.%s = s", u.field)
	}
	switch {
	case copies && u.optional():
		store = copySource("v."+u.field, goshape.Pointer)
	case copies:
		store = copySource("v."+u.field, goshape.ValueShape)
	case !u.optional():
		store = fmt.Sprintf("v.%s = s", u.field)
	case u.pointed():
		store = fmt.Sprintf("pointTo(&v.%s, s)", u.field)
	}
	tabs := strings.Repeat("\t", indent)
	return fmt.Sprintf("%ss, err := %s\n%[1]sif err != nil {\n%[1]s\treturn %[3]s\n%[1]s}\n%[4]s%[1]s%[5]s\n", tabs, call, undecided, u.mapping.roleTests("s", self, undecided, indent), store)
}

// wildcardCases renders the cases startSource's attribute switch takes, after
// the uses', for w, an emptyContent's, a simpleContent's, an elementOnly's, a
// choiceContent's, a flattenedContent's or a nestedVariety's attributeWildcard
// whose field holds values of the raw-content struct attribute, none where w is
// nil: xsi:schemaLocation and xsi:noNamespaceSchemaLocation are passed over and
// xsi:type, xsi:nil and each of w's refused names return undecided
// (cvc-complex-type clause 2 sets the four apart), but that xsi:nil is passed
// over where nillable holds, the element's declaration being nillable, so that
// a type of a nillable and of another declaration has a decode function for
// each, each of w's matches, its value checked by the function the i-th's is
// mapped by, fns[i], is appended to the field where that function accepts the
// value (cvc-attribute clause 3, and 4 of a fixedValue's or a fixedLiteral's
// stage) and returns undecided where it rejects it, what it maps the value to,
// of a list each of its items, being tested, or recorded on self, by
// its roleTests, or discarded, and any other attribute w's namespace test admits
// is appended to the field, and one it does not admit returns undecided: each
// attribute appended is its expanded name and value as the Reader reports them,
// as codec.Decode holds it, and never what a match's function maps the value
// to.
func wildcardCases(w *attributeWildcard, fns []string, attribute, self, undecided string, nillable bool) string {
	if w == nil {
		return ""
	}
	passed, xsiNil := "", ", "+xsiNilName
	if nillable {
		passed, xsiNil = xsiNil, ""
	}
	var refused strings.Builder
	for _, n := range w.refused {
		fmt.Fprintf(&refused, ", [2]string{%q, %q}", n.Space, n.Local)
	}
	held := fmt.Sprintf("\t\t\t\t\t\tv.%s = append(v.%[1]s, %s{Space: a.Name().Space(), Local: a.Name().Local(), Value: a.Value()})\n", w.field, attribute)
	var matches strings.Builder
	for i, m := range w.matches {
		fmt.Fprintf(&matches, "\t\t\t\t\tcase [2]string{%q, %q}:\n", m.name.Space, m.name.Local)
		matches.WriteString(attributeMatchCheck(m, fns[i], self, undecided, 6) + held)
	}
	var test string
	if refuses := w.namespaces.refuses("a.Name().Space()"); refuses != "" {
		test = fmt.Sprintf("\t\t\t\t\t\tif %s {\n\t\t\t\t\t\t\treturn %s\n\t\t\t\t\t\t}\n", refuses, undecided)
	}
	return fmt.Sprintf("\t\t\t\t\tcase [2]string{xsiNamespace, \"schemaLocation\"}, [2]string{xsiNamespace, \"noNamespaceSchemaLocation\"}%s:\n\t\t\t\t\tcase [2]string{xsiNamespace, \"type\"}%s%s:\n\t\t\t\t\t\treturn %s\n%s\t\t\t\t\tdefault:\n%s%s", passed, xsiNil, refused.String(), undecided, matches.String(), test, held)
}

// attributeMatchCheck renders the statements, indented by indent tabs, checking
// the value of the attribute a, one naming m, by fn, the function m's value is
// mapped by, what it maps it to tested, or recorded on self, by its roleTests.
func attributeMatchCheck(m attributeMatch, fn, self, undecided string, indent int) string {
	return checkSource(fn+"([]byte(a.Value()))", m.value.roleTests("s", self, undecided, indent), undecided, indent)
}

// checkSource renders the statements, indented by indent tabs, that run call, a
// match's function on the value of an attribute or a child held raw, returning
// undecided where it answers an error, and then test, "" for none, on the
// variable s holding what it maps the value to, which no test discards.
func checkSource(call, test, undecided string, indent int) string {
	tabs := strings.Repeat("\t", indent)
	if test == "" {
		return fmt.Sprintf("%[1]sif _, err := %[2]s; err != nil {\n%[1]s\treturn %[3]s\n%[1]s}\n", tabs, call, undecided)
	}
	return fmt.Sprintf("%[1]ss, err := %[2]s\n%[1]sif err != nil {\n%[1]s\treturn %[3]s\n%[1]s}\n%[4]s", tabs, call, undecided, test)
}

// indexWithin renders the test that the index particle is at least first and
// at most last, first never below -1 or above last: one comparison where they
// are equal, two equalities where last follows first, and the bound -1 left
// out.
func indexWithin(first, last int) string {
	switch {
	case first == last:
		return fmt.Sprintf("particle == %d", first)
	case first+1 == last:
		return fmt.Sprintf("(particle == %d || particle == %d)", first, last)
	case first == -1:
		return fmt.Sprintf("particle <= %d", last)
	}
	return fmt.Sprintf("(particle >= %d && particle <= %d)", first, last)
}

// appends returns c's one particle's and its attributeSet's one use's members, which a use of xsi:nil of its type is none
// of, ok true, where the package doc's "# The Emitter seam" gives f, whose content is c, an AppendN, read from the
// expanded names, leaves, stages, occurrences and absence fastFunction stored, appendable admitting each member's leaf;
// and ok false for every other c, a c whose attribute use is not optional, since appendEntry reads its field as a pointer,
// among them, a c whose type has {assertions}, which codec.Append assesses on what it writes and appendEntry tests nothing
// of, among them, a c whose attribute use is a unionMapping, whose field holds no leaf's value, among them, a c whose
// particle is a nestedChild, a nillableChild, a tabledChild, a sumChild, a groupSlot or a converted leafChild among them,
// since appendEntry passes each value of its field to a function of its leaf's result, a c whose particle's whenEmpty is
// not "" among them, whatever its leaf, since appendEntry writes an empty element for the empty string, which would then
// hold whenEmpty (cvc-elt clause 5.1), though it writes no value of a leaf over bool or a sized integer empty, a c whose
// particle's {min occurs} is other than 1 or whose {max occurs} is a number among them, since appendEntry writes every
// value of its field with no test of their count but that there is one, a c with an attributeWildcard or an openContent
// among them, since appendEntry writes neither's field, a c of mixed content, since appendEntry writes neither Text nor a
// Tail, a c whose content is a heldSequence, since appendEntry writes N's own fields, or an allContent, since no caller
// asks for an all's, every c of a nillable f, whose value is a Nillable, and every c of an f with uniques, or whose
// particle has any, since appendEntry tests no cvc-identity-constraint clause 3, 4.1, 4.2.1, 4.2.2 or 4.3, which
// codec.Append does of the document element and of each child. sequenceContent and contentParticle are closed sums, so the
// assertions are STYLE T2's sealed-sum exception.
func (f fastFunc) appends(c elementOnly) (child, attr member, ok bool) {
	spliced, isSpliced := c.content.(splicedSequence)
	if !isSpliced || c.mixed || f.nillable != nil || len(f.uniques) > 0 || c.open != nil || c.wildcard != nil || len(spliced.children) != 1 || len(c.uses.uses) != 1 || len(c.uses.assertions) > 0 || !c.uses.uses[0].optional() {
		return member{}, member{}, false
	}
	p, isLeaf := spliced.children[0].(leafChild)
	if !isLeaf || !p.occurs.IsUnbounded() || p.occurs.Min() != 1 || len(p.uniques) > 0 || p.converted || p.whenEmpty != "" {
		return member{}, member{}, false
	}
	u := c.uses.uses[0]
	childLeaf, attrLeaf := atomicOf(p.value), u.leaf()
	if childLeaf == nil || attrLeaf == nil {
		return member{}, member{}, false
	}
	child, attr = member{name: p.name, field: p.field, leafStages: *childLeaf}, member{name: u.name, field: u.field, leafStages: *attrLeaf}
	_, childOK := appendable(child.leafStages)
	_, attrOK := appendable(attr.leafStages)
	ok = childOK && attrOK &&
		f.element.Space != "" && child.name.Space == f.element.Space && attr.name.Space == ""
	return child, attr, ok
}

// appendEntry renders the AppendN of f whose content's one particle is child
// and whose attribute use is attr, as appends returns them, where callAttr is
// the function called on attr's value and callChild on child's, as renderFast
// names them, writing the values and bytes the package doc's "# The Emitter
// seam" states, and answering dst and errUnwritten for every other value: one
// whose field of child is empty, one holding a string indexNonChar or that
// leaf's Emitter's function rejects, specialFunction rejecting none, or one
// holding an integer that fails a value stage appendable gives its leaf, a
// bound or an enumeration. The value stage tests precede the first byte
// written; a string's tests precede that string's bytes.
func (f fastFunc) appendEntry(child, attr member, callAttr, callChild string) string {
	str := reflect.TypeFor[string]()
	var bounded, attrBody, childBody string
	attrStages, _ := appendable(attr.leafStages)
	if len(attrStages) > 0 {
		bounded = fmt.Sprintf("\tif s := v.%s; s != nil && (%s) {\n\t\treturn dst, errUnwritten\n\t}\n", attr.field, stageTest("*s", attrStages))
	}
	childStages, _ := appendable(child.leafStages)
	if len(childStages) > 0 {
		bounded += fmt.Sprintf("\tfor _, s := range v.%s {\n\t\tif %s {\n\t\t\treturn dst, errUnwritten\n\t\t}\n\t}\n", child.field, stageTest("s", childStages))
	}
	attrBody = fmt.Sprintf("\t\tout = append(out, %q...)\n\t\tout = %s(out, *s)\n\t\tout = append(out, '\"')\n", " "+attr.name.Local+`="`, callAttr)
	if attr.leaf.target == str {
		attrBody = fmt.Sprintf(`		if indexNonChar(*s) >= 0 {
			return dst, errUnwritten
		}
		if _, err := %[1]s([]byte(*s)); err != nil {
			return dst, errUnwritten
		}
		out = append(out, %[2]q...)
		out = appendEscaped(out, *s, true)
		out = append(out, '"')
`, callAttr, " "+attr.name.Local+`="`)
	}
	childBody = fmt.Sprintf("\t\tout = append(out, %q...)\n\t\tout = %s(out, s)\n\t\tout = append(out, %q...)\n", "<"+child.name.Local+">", callChild, "</"+child.name.Local+">")
	if child.leaf.target == str {
		childBody = fmt.Sprintf(`		if indexNonChar(s) >= 0 {
			return dst, errUnwritten
		}
		if _, err := %[1]s([]byte(s)); err != nil {
			return dst, errUnwritten
		}
		if s == "" {
			out = append(out, %[2]q...)
			continue
		}
		out = append(out, %[3]q...)
		out = appendEscaped(out, s, false)
		out = append(out, %[4]q...)
`, callChild, "<"+child.name.Local+"/>", "<"+child.name.Local+">", "</"+child.name.Local+">")
	}
	return fmt.Sprintf(`
%[1]sfunc Append%[2]s(dst []byte, v %[2]s) ([]byte, error) {
	if len(v.%[3]s) == 0 {
		return dst, errUnwritten
	}
%[4]s	out := append(dst, %[5]q...)
	out = appendEscaped(out, %[6]q, true)
	out = append(out, '"')
	if s := v.%[7]s; s != nil {
%[8]s	}
	out = append(out, '>')
	for _, s := range v.%[3]s {
%[9]s	}
	return append(out, %[10]q...), nil
}
`, f.entryHeader("Append", "appends"), f.name, child.field, bounded,
		"<"+f.element.Local+` xmlns="`, f.element.Space, attr.field, attrBody, childBody, "</"+f.element.Local+">")
}

// rootAppend renders the AppendN of f, a simpleRoot whose leaf's target is
// target and whose append function is call, writing the bytes the package
// doc's "# The Emitter seam" states, and answering dst and errUnwritten for a
// value failing one of stages, as appendable gives them, before it writes a
// byte.
func (f fastFunc) rootAppend(stages []appendTest, call string, target reflect.Type) string {
	var bounded string
	if len(stages) > 0 {
		bounded = fmt.Sprintf("\tif %s {\n\t\treturn dst, errUnwritten\n\t}\n", stageTest("v", stages))
	}
	return fmt.Sprintf(`
%[1]sfunc Append%[2]s(dst []byte, v %[2]s) ([]byte, error) {
%[3]s	out := append(dst, %[4]q...)
	out = appendEscaped(out, %[5]q, true)
	out = append(out, %[6]q...)
	out = %[7]s(out, %[8]s(v))
	return append(out, %[9]q...), nil
}
`, f.entryHeader("Append", "appends"), f.name, bounded, "<"+f.element.Local+` xmlns="`, f.element.Space, `">`, call, target, "</"+f.element.Local+">")
}

// stagesSource renders the body, from its first statement to its closing brace, of a function
// of a lexical that returns result: a simpleRoot's decodeN and a staged function alike, its
// stages in the order the package doc's "# The Emitter seam" states. The body chains ls's
// whiteSpace stage, collapseWhiteSpace, replaceWhiteSpace or none for preserve; then, for
// integer stages, the pattern stage of xs:integer's pattern; then a pattern stage per variable
// of patterns, the names chain gave ls's patterns, in order, each matching the whole normalized
// value. For integer stages it then calls parse, the function the Emitter wrote, returning at
// once an *xsderr.Error it gives, then each value stage, and then returns parse's value
// converted to result, or its other error. For decimal stages, and for string stages that have
// a length, enumeration or assertion stage, it then calls parse, returning its error, and then
// each value, length, enumeration or assertion stage on what parse accepted. For qname stages
// it calls parse, returning its error, and then the enumeration stage on the expanded name
// parse returned, and for bool stages the fixed one on the bool it returned. For binary, float,
// temporal, stamp, duration and precisionDecimal stages it then calls parse, returning its
// error, and runs each length, bound, enumeration, explicitTimezone, digits, scale or assertion
// stage on the value parse returned, as mappedBody does, against the variable variables names
// at its position, the names chain gave them, the temporal and stamp stages after the timeline
// of that value, computed once by instant, where one of them reads it; for stamp stages it
// first returns an error charging cvc-explicitTimezone-valid where that value has no
// timezoneOffset, ahead of every bound and enumeration stage, the {facets} order temporalFacets
// admits a stamp type in, and returns a composite literal of result built from that value's
// fields, as narrowed renders them, in place of the value converted to result, and for
// precisionDecimal stages, where converts holds of result, precisionDecimalOf of that value,
// converted to result. For any other ls it calls parse and returns its value converted to
// result, or its error. The package doc's "# The Emitter seam" states why an integer chain's
// other error waits for its value stages. Each stage failing returns result's zero value.
// chainStages is a closed sum, so its switches are STYLE T2's sealed-sum exception.
func stagesSource(ls leafStages, parse, result string, patterns, variables []string) string {
	var b strings.Builder
	normalized := "normalized"
	switch ls.whiteSpace() {
	case collapseWS:
		b.WriteString("\tnormalized := collapseWhiteSpace(lexical)\n")
	case replaceWS:
		b.WriteString("\tnormalized := replaceWhiteSpace(lexical)\n")
	default:
		normalized = "lexical"
	}
	zero := len(patterns) > 0
	switch s := ls.stages.(type) {
	case integerStages, decimalStages, temporalStages, stampStages, durationStages, binaryStages, floatStages, boolStages, qnameStages, precisionDecimalStages:
		zero = true
	case stringStages:
		zero = zero || len(s.stages) > 0
	}
	if zero {
		fmt.Fprintf(&b, "\tvar zero %s\n", result)
	}
	if _, isInteger := ls.stages.(integerStages); isInteger {
		b.WriteString("\tif !integerPattern.Match(normalized) {\n\t\treturn zero, xsderr.New(rulePatternValid, xsderr.Loc{}, \"%q does not match xs:integer's pattern, but cvc-pattern-valid requires it to\", normalized)\n\t}\n")
	}
	for _, p := range patterns {
		fmt.Fprintf(&b, "\tif !%s.Match(%s) {\n\t\treturn zero, xsderr.New(rulePatternValid, xsderr.Loc{}, %q, %[2]s)\n\t}\n", p, normalized, "%q matches no member of one of its type's pattern facets, but cvc-pattern-valid requires one to match")
	}
	call := "\tv, err := " + ls.leaf.call(parse, normalized, "lookup") + "\n"
	switch s := ls.stages.(type) {
	case integerStages:
		if len(s.stages) > 0 {
			fmt.Fprintf(&b, "%s\tif err != nil {\n\t\tif _, rejected := xsderr.RuleOf(err); rejected {\n\t\t\treturn zero, err\n\t\t}\n\t}\n", call)
			for _, vs := range s.stages {
				b.WriteString(vs.stage("compareInteger"))
			}
			fmt.Fprintf(&b, "\treturn %s(v), err\n}\n", result)
			return b.String()
		}
	case decimalStages:
		fmt.Fprintf(&b, "%s\tif err != nil {\n\t\treturn zero, err\n\t}\n", call)
		for _, vs := range s.stages {
			b.WriteString(vs.stage("compareDecimal"))
		}
		fmt.Fprintf(&b, "\treturn %s(v), nil\n}\n", result)
		return b.String()
	case temporalStages:
		var prelude string
		if slices.ContainsFunc(s.stages, temporalStage.timed) {
			prelude = "\tat := " + instantCall(ls.leaf.target, "v") + "\n"
		}
		mappedBody(&b, call, prelude, result+"(v)", s.stages, variables, ls.leaf.target)
		return b.String()
	case stampStages:
		prelude := "\t// ruleExplicitTimezoneValid is explicitTimezone Valid (Datatypes §4.3.14.3).\n\tconst ruleExplicitTimezoneValid xsderr.Rule = \"cvc-explicitTimezone-valid\"\n" +
			fmt.Sprintf("\tif v.TimezoneOffset == nil {\n\t\treturn zero, xsderr.New(ruleExplicitTimezoneValid, xsderr.Loc{}, %q, normalized)\n\t}\n", "the dateTime %q has no timezoneOffset, but cvc-explicitTimezone-valid clause 1 requires one, its type's explicitTimezone being required")
		if len(s.stages) > 0 {
			prelude += "\tat := " + instantCall(ls.leaf.target, "v") + "\n"
		}
		mappedBody(&b, call, prelude, result+"{"+narrowed(ls.leaf.target, ls.result(), "v")+"}", s.stages, variables, ls.leaf.target)
		return b.String()
	case durationStages:
		mappedBody(&b, call, "", result+"(v)", s.stages, variables, ls.leaf.target)
		return b.String()
	case binaryStages:
		mappedBody(&b, call, "", result+"(v)", s.stages, variables, ls.leaf.target)
		return b.String()
	case floatStages:
		mappedBody(&b, call, "", result+"(v)", s.stages, variables, ls.leaf.target)
		return b.String()
	case boolStages:
		fmt.Fprintf(&b, "%s\tif err != nil {\n\t\treturn zero, err\n\t}\n%s\treturn %s(v), nil\n}\n", call, s.stage(), result)
		return b.String()
	case qnameStages:
		fmt.Fprintf(&b, "%s\tif err != nil {\n\t\treturn zero, err\n\t}\n%s\treturn %s(v), nil\n}\n", call, s.stage(), result)
		return b.String()
	case precisionDecimalStages:
		returned := result + "(v)"
		if converts(ls, result) {
			returned = result + "(precisionDecimalOf(v))"
		}
		mappedBody(&b, call, "", returned, s.stages, variables, ls.leaf.target)
		return b.String()
	case stringStages:
		if len(s.stages) > 0 {
			fmt.Fprintf(&b, "%s\tif err != nil {\n\t\treturn zero, err\n\t}\n", call)
			for _, ss := range s.stages {
				test, _ := ss.stringStage()
				b.WriteString(test)
			}
			fmt.Fprintf(&b, "\treturn %s(v), nil\n}\n", result)
			return b.String()
		}
	}
	fmt.Fprintf(&b, "%s\treturn %s(v), err\n}\n", call, result)
	return b.String()
}

// converts reports whether a function of result, the Go source of the type it
// returns, whose body is ls's chain, a precisionDecimalStages, returns the
// Emitter's value as the package's PrecisionDecimal, by precisionDecimalOf: any
// result but the Emitter's own struct is that type or one over it.
func converts(ls leafStages, result string) bool { return result != goSource(ls.result()) }

// mappedBody writes to b the rest of stagesSource's body for a binary, float,
// temporal, stamp, duration or precisionDecimal chain: call, the call of the Emitter's function,
// returning its error, then prelude, the statements that run ahead of every stage, a stamp
// chain's timezone stage among them, "" where there are none, then each of stages on the value
// of target it returned, a stage reading a variable against the one variables names at its
// position, the names chain gave them, and then returned, the expression of the chain's result,
// that value converted to it, by precisionDecimalOf where a precisionDecimal chain converts, or,
// for a stamp chain, narrowed to it.
func mappedBody[S mappedStage](b *strings.Builder, call, prelude, returned string, stages []S, variables []string, target reflect.Type) {
	fmt.Fprintf(b, "%s\tif err != nil {\n\t\treturn zero, err\n\t}\n%s", call, prelude)
	for i, ms := range stages {
		test, _ := ms.mappedStage(variables[i], target)
		b.WriteString(test)
	}
	fmt.Fprintf(b, "\treturn %s, nil\n}\n", returned)
}

// chainSteps states the stages of ls as a doc comment's clause after its
// function's name: its whiteSpace stage, where it has one, of subject; then
// a match, of subject where ls has no whiteSpace stage, against xs:integer's
// pattern for integer stages and against its type's other pattern facets
// where ls has patterns; then the mapping to target, of subject where ls has
// neither stage before it, returning the mapping's rejection for integer
// stages that have value stages; then a comparison with the facet kinds of
// its integer or decimal value stages, in their first order, and a test
// against the assertions facet of its integerAssertions, or of its float
// stages in the float value space, or with the bounds of each run of its
// temporal stages that read the timeline in the order of Datatypes §D.2.1 and
// a test against the explicitTimezone facet at the position of each of its
// timezoneStages, and one against the assertions facet of its dateAssertions, or with
// the bounds of its duration stages in the order of Datatypes §3.3.6.1 and the
// members of their enumeration by identity, comparedWith stating those of an integer,
// decimal, float or temporal chain and testsAgainst those of a string or binary one,
// or, where its string stages have length, enumeration or assertion stages, and for
// its binary stages, a test of that value against each of their facet kinds, and for
// its qname stages a test of that value against its type's enumeration facet; for
// stamp stages, the mapping is to xs:dateTime's unnamed struct, and a test against
// the explicitTimezone facet, the comparison of its stages as of temporal stages
// where it has any, and a copy of that value's fields to target follow it; and for
// precisionDecimal stages, the mapping is to precisionDecimalTargetName's struct, a
// comparison of that value with the facet kinds of its stages, where it has any, and,
// but where target is that struct, a conversion to target follow it; the last step
// led by "then". chainStages is a closed sum, so its switches are STYLE T2's
// sealed-sum exception.
func chainSteps(ls leafStages, subject, target string) string {
	var steps []string
	switch ls.whiteSpace() {
	case collapseWS:
		steps = append(steps, "collapses the whiteSpace of "+subject)
	case replaceWS:
		steps = append(steps, "replaces each #x9, #xA and #xD of "+subject+" with #x20")
	case preserveWS:
	}
	it := subject
	if len(steps) > 0 {
		it = "it"
	}
	var patterns string
	_, isInteger := ls.stages.(integerStages)
	switch {
	case isInteger && len(ls.patterns) > 0:
		patterns = "xs:integer's pattern and its type's other pattern facets"
	case isInteger:
		patterns = "xs:integer's pattern"
	case len(ls.patterns) > 0:
		patterns = "its type's pattern facets"
	}
	if patterns != "" {
		steps = append(steps, "matches "+it+" against "+patterns)
		it = "it"
	}
	steps = append(steps, "maps "+it+" to "+target)
	switch s := ls.stages.(type) {
	case integerStages:
		if len(s.stages) > 0 {
			steps[len(steps)-1] += ", returning the mapping's rejection"
			kinds := facetKinds(s.stages)
			compared := slices.DeleteFunc(slices.Clone(kinds), isAssertions)
			if len(compared) > 0 {
				steps = append(steps, "compares it with "+comparedWith(compared))
			}
			if len(compared) < len(kinds) {
				steps = append(steps, testsAgainst([]string{assertionsKind})...)
			}
		}
	case decimalStages:
		steps = append(steps, "compares that value with "+comparedWith(facetKinds(s.stages)))
	case floatStages:
		steps = append(steps, "compares that value with "+comparedWith(facetKinds(s.stages))+" in the float value space")
	case temporalStages:
		var run []temporalStage
		for _, ts := range s.stages {
			if ts.timed() && ts.facet() != assertionsKind {
				run = append(run, ts)
				continue
			}
			if len(run) > 0 {
				steps = append(steps, instantSteps(run))
				run = nil
			}
			// A stage per {test} of the one assertions facet is one step.
			step := testsAgainst([]string{ts.facet()})
			if !slices.Contains(steps, step[0]) {
				steps = append(steps, step...)
			}
		}
		if len(run) > 0 {
			steps = append(steps, instantSteps(run))
		}
	case stampStages:
		steps[len(steps)-1] = "maps " + it + " to the unnamed struct of xs:dateTime's fields"
		steps = append(steps, "tests that value against its type's explicitTimezone facet")
		if len(s.stages) > 0 {
			steps = append(steps, instantSteps(s.stages))
		}
		steps = append(steps, "copies its fields to "+target)
	case durationStages:
		var clauses []string
		for _, ds := range s.stages {
			var clause string
			switch ds.(type) {
			case durationBound:
				clause = "the bounds of its type's {facets} in the order of Datatypes §3.3.6.1"
			case mappedEnumeration:
				clause = "the members of its type's enumeration facet by identity"
				if _, fixed := facetsAlone([]string{ds.facet()}); fixed != "" {
					clause = fixed + " by identity"
				}
			}
			if !slices.Contains(clauses, clause) {
				clauses = append(clauses, clause)
			}
		}
		steps = append(steps, "compares that value with "+strings.Join(clauses, " and "))
	case stringStages:
		steps = append(steps, testsAgainst(facetKinds(s.stages))...)
	case binaryStages:
		steps = append(steps, testsAgainst(facetKinds(s.stages))...)
	case boolStages:
		steps = append(steps, testsAgainst([]string{s.fixed.facet()})...)
	case qnameStages:
		steps = append(steps, testsAgainst([]string{"enumeration"})...)
	case precisionDecimalStages:
		steps[len(steps)-1] = "maps " + it + " to " + precisionDecimalTargetName
		if len(s.stages) > 0 {
			steps = append(steps, "compares that value with "+comparedWith(facetKinds(s.stages)))
		}
		if target != precisionDecimalTargetName {
			steps = append(steps, "converts that value to "+target)
		}
	}
	if len(steps) > 1 {
		steps[len(steps)-1] = "then " + steps[len(steps)-1]
	}
	return strings.Join(steps, ", ")
}

// facetsAlone returns kinds, the facet kinds of a chain's stages or of a
// listLeaf's checks, less the one fixedKind ends, and what a chainSteps' step, or
// one of listLeaf.steps', says a stage of that one compares a value with, "" where
// there is none.
func facetsAlone(kinds []string) (facets []string, fixed string) {
	for _, k := range kinds {
		if strings.HasSuffix(k, fixedKind) {
			fixed = "its " + k
			continue
		}
		facets = append(facets, k)
	}
	return facets, fixed
}

// comparedWith states, in a chainSteps' step, what the stages of kinds, their
// facet kinds in their first order, at least one, compare a value with: those
// facets of the type, where there are any, and facetsAlone's fixed one, where
// there is one.
func comparedWith(kinds []string) string {
	facets, fixed := facetsAlone(kinds)
	var with []string
	if len(facets) > 0 {
		with = append(with, "the "+strings.Join(facets, " and ")+" of its type's {facets}")
	}
	if fixed != "" {
		with = append(with, fixed)
	}
	return strings.Join(with, " and ")
}

// testsAgainst states, as chainSteps' steps, a test of a string or binary
// chain's value against each of kinds, the facet kinds of its stages in
// their first order, or of a temporal chain's against the facet of one
// timezoneStage or of its dateAssertions, assertionsKind and then
// facetsAlone's fixed one each a step of its own after the other facets', and
// states none where kinds is empty.
func testsAgainst(kinds []string) []string {
	facets, fixed := facetsAlone(kinds)
	asserted := slices.ContainsFunc(facets, isAssertions)
	facets = slices.DeleteFunc(facets, isAssertions)
	var steps []string
	switch len(facets) {
	case 0:
	case 1:
		steps = append(steps, "tests that value against its type's "+facets[0]+" facet")
	default:
		steps = append(steps, "tests that value against its type's "+strings.Join(facets, " and ")+" facets in {facets} order")
	}
	if asserted {
		steps = append(steps, "tests that value against its type's "+assertionsKind+" facet")
	}
	if fixed != "" {
		steps = append(steps, "tests that value against "+fixed)
	}
	return steps
}

// isAssertions reports whether kind is assertionsKind.
func isAssertions(kind string) bool { return kind == assertionsKind }

// instantSteps states, as chainSteps' step, the comparison of a temporal or
// stamp chain's value with the facet kinds of stages, a run of its stages
// that read the timeline, in their first order, in the order of Datatypes
// §D.2.1.
func instantSteps(stages []temporalStage) string {
	return "compares that value with " + comparedWith(facetKinds(stages)) + " in the order of Datatypes §D.2.1"
}

// stage renders bd's bound stage: compare, the fast file's compareInteger or
// compareDecimal, of the normalized lexical with bd's canonical form, which
// returns the zero value and an error where it fails, charging the rule codec
// charges, cvc-minInclusive-valid, cvc-minExclusive-valid,
// cvc-maxInclusive-valid or cvc-maxExclusive-valid, its message naming that
// rule's relation.
func (bd bound) stage(compare string) string {
	rule, violated, _ := bd.rule("")
	return fmt.Sprintf("\tif %s(normalized, %q) %s 0 {\n\t\treturn zero, xsderr.New(%s, xsderr.Loc{}, %q, normalized)\n\t}\n", compare, bd.canonical, bd.failing(), rule, violated)
}

// rule returns the constant of the rule bd's stage charges, as codec charges
// it, cvc-minInclusive-valid, cvc-minExclusive-valid, cvc-maxInclusive-valid
// or cvc-maxExclusive-valid, and the messages of its stage, each naming that
// rule's relation and quoting the value: violated, where the value's order
// fails bd, and incomparable, where the value is incomparable with bd's
// {value}, cause stating why, which only an instantBound, a durationBound of a
// target partlyOrdered holds of and a precisionDecimalBound render.
func (bd bound) rule(cause string) (constant, violated, incomparable string) {
	kind, constant, id, relation := xsd.FacetMinInclusive, "ruleMinInclusiveValid", "cvc-minInclusive-valid", "greater than or equal to"
	switch {
	case bd.upper && bd.strict:
		kind, constant, id, relation = xsd.FacetMaxExclusive, "ruleMaxExclusiveValid", "cvc-maxExclusive-valid", "less than"
	case bd.upper:
		kind, constant, id, relation = xsd.FacetMaxInclusive, "ruleMaxInclusiveValid", "cvc-maxInclusive-valid", "less than or equal to"
	case bd.strict:
		kind, constant, id, relation = xsd.FacetMinExclusive, "ruleMinExclusiveValid", "cvc-minExclusive-valid", "greater than"
	}
	violated = fmt.Sprintf("%%q violates the %s facet, whose {value} is %s, but %s requires a value %s it", kind, bd.canonical, id, relation)
	incomparable = fmt.Sprintf("%%q is incomparable with %s, the {value} of the %s facet, %s, but %s requires a value %s it", bd.canonical, kind, cause, id, relation)
	return constant, violated, incomparable
}

// instantCall renders the call of the fast file's instant on x, a value of
// target, the unnamed struct of a date or time datatype struct: each property
// instant takes x's field of that name, addressed where the field is no
// pointer, and nil where target has no such field.
func instantCall(target reflect.Type, x string) string {
	args := make([]string, 0, 7)
	for _, name := range []string{"Year", "Month", "Day", "Hour", "Minute", "Second", "TimezoneOffset"} {
		f, ok := target.FieldByName(name)
		switch {
		case !ok:
			args = append(args, "nil")
		case f.Type.Kind() == reflect.Pointer:
			args = append(args, x+"."+name)
		default:
			args = append(args, "&"+x+"."+name)
		}
	}
	return "instant(" + strings.Join(args, ", ") + ")"
}

// narrowed renders the keyed elements of a composite literal of to, an
// unnamed struct, from x, a value of from: for each of to's fields, in order,
// x's field of that name, dereferenced where it is a pointer and to's is not,
// as xs:dateTime's *int16 TimezoneOffset is against xs:dateTimeStamp's int16,
// which a stampStages' chain reaches only once its stage has found it non-nil.
func narrowed(from, to reflect.Type, x string) string {
	elements := make([]string, 0, to.NumField())
	for f := range to.Fields() {
		value := x + "." + f.Name
		if g, _ := from.FieldByName(f.Name); g.Type.Kind() == reflect.Pointer && f.Type.Kind() != reflect.Pointer {
			value = "*" + value
		}
		elements = append(elements, f.Name+": "+value)
	}
	return strings.Join(elements, ", ")
}

// stagedHeader renders the doc comment of the staged function name, which
// maps the leaf of a member or of a list's item to a value of result, the
// Go source of the type it returns, through ls's stages, the steps chainSteps
// states. It names no declaration, the struct xsd_gen.go declares for a
// datatype struct among them, which it names by the datatype: the members,
// matches and items of more than one declaration share it, and its package
// may declare no such struct. PrecisionDecimal, which only a package
// declaring it converts to, it names by result.
func stagedHeader(name, result string, ls leafStages) string {
	target := "a value of type " + goSource(ls.result())
	if datatype, isStruct := datatypeOf(ls.result()); isStruct {
		target = "the unnamed struct of xs:" + datatype.Local + "'s fields"
	}
	if ls.leaf.target == goshape.PrecisionDecimalTarget() {
		target = precisionDecimalTargetName
	}
	if _, precise := ls.stages.(precisionDecimalStages); precise && converts(ls, result) {
		target = result
	}
	return commentLines(name + " " + chainSteps(ls, "a lexical", target) + ".")
}

// fastFunction returns the fast function of the top-level element declaration
// decl, whose type N the walk named, and the zero Condition; where it emits
// none, the Condition of the first test that declines decl. It emits one where
// the package doc's "# The Emitter seam" says the fast file holds one:
// admissible gives a tableGoverned, and tableFunction admits decl, or a
// declaredGoverned, and, under b, listRootOf admits its type as a simple type
// of {variety} list, simpleRootOf as any other simple type but one of {variety}
// union, each playing neither idIdentity nor idrefIdentity, which that section
// declines at a document element, unionRootOf as one of {variety} union whose
// variants play no role, or, where it is complex, goshape.AnyTypeItself, asked
// first, as xs:anyType itself, an anyTypeRoot where anyTypeConstraint admits
// decl, and, as any other, which mixedConstraint admits decl of, emptyContentOf
// as one of {variety} empty, simpleContentOf as one of {variety} simple, its
// {simple type definition}'s mapping playing neither idIdentity nor
// idrefIdentity, wildcardContentOf as one of soleWildcard's shape, a sequence
// of one wildcard particle, choiceOf as one whose content is a choice,
// choiceGroup's shape, with flattenedReachOf, where that is Flattened, its
// answer the flattenedContent's, and otherwise choiceContentOf, its branches,
// heldChoice and attributeSet the choiceContent's, and elementOnlyOf as any
// other, each declining, through attributeUsesOf, one with a member of
// {assertions} it does not admit, and wildcardContentOf one with an {attribute
// wildcard}; the nested types those walked are closed (nestedTable.close),
// whatever they answer; nillableWrapOf admits a nillable decl
// (nillableDeclaration), its nillable the wrap it gives; and uniqueStageOf
// admits each unique, key and keyref of decl over that content and wrap, its
// uniques the stages it gives them. Its loc is decl's Loc, rendered against
// e.base. {variety} is a closed sum, so each switch on it is STYLE T2's
// sealed-sum exception.
func (e *emitter) fastFunction(decl xsd.ElementDeclaration, b value.Backend) (f fastFunc, c fastdecline.Condition, err error) {
	g, c, err := e.admissible(decl, b)
	if err != nil || c != 0 {
		return fastFunc{}, c, err
	}
	if table, isTable := g.(tableGoverned); isTable {
		return e.tableFunction(decl, table, b)
	}
	declared, _ := g.(declaredGoverned)
	td := declared.td
	name := e.elements[decl.Name()].name
	var content entryContent
	switch t := td.(type) {
	case *xsd.SimpleType:
		var variety xsd.Variety
		variety, err = t.Variety(e.schema)
		if err != nil {
			return fastFunc{}, 0, err
		}
		switch variety.(type) {
		case xsd.List:
			var root listRoot
			root, c, err = e.listRootOf(decl, t, b, name)
			// A declined listRoot has no item.
			if err == nil && c == 0 {
				c = rootRole(0, root.item, fastdecline.RootListItemID, fastdecline.RootListItemIDREF)
			}
			content = root
		case xsd.Union:
			var root unionRoot
			root, c, err = e.unionRootOf(decl, t, b, name)
			c = unionRole(c, root.unionLeaf)
			content = root
		default:
			var root simpleRoot
			root, c, err = e.simpleRootOf(decl, t, b, name)
			c = rootRole(c, root, fastdecline.RootID, fastdecline.RootIDREF)
			content = root
		}
	case xsd.ComplexType:
		if goshape.AnyTypeItself(t) {
			content, c = anyTypeRoot{}, anyTypeConstraint(decl)
			break
		}
		if c := mixedConstraint(decl, t); c != 0 {
			return fastFunc{}, c, nil
		}
		nested := structScope(scope{}, decl, t)
		_, empty := t.ContentType().(xsd.EmptyContent)
		simple, isSimple := t.ContentType().(xsd.SimpleContent)
		var wildcard, choice bool
		_, wildcard, err = e.soleWildcard(t)
		if err != nil {
			return fastFunc{}, 0, err
		}
		_, choice, err = e.choiceGroup(t)
		if err != nil {
			return fastFunc{}, 0, err
		}
		switch {
		case empty:
			content, c, err = e.emptyContentOf(t, b, name)
		case isSimple:
			var root simpleContentRoot
			root.simpleContent, c, err = e.simpleContentOf(decl, t, simple, b, name)
			if err == nil && c == 0 {
				c = rootRole(0, root.value, fastdecline.RootValueID, fastdecline.RootValueIDREF)
			}
			content = root
		case wildcard:
			content, c, err = e.wildcardContentOf(t, b, name)
		case choice:
			var terms []alternativeTerm
			var hold goshape.Hold
			terms, hold, c, err = e.choiceOf(t, b)
			switch {
			case err != nil, c != 0:
			case hold == goshape.Flattened:
				var flat flattenedContent
				flat.reach, flat.uses, flat.wildcard, c, err = e.flattenedReachOf(nested, t, b, name)
				content = flat
			default:
				var one choiceContent
				one.branches, one.held, one.uses, c, err = choiceContentOf(e, nested, t, terms, b, name, e.elements[decl.Name()].sealed)
				content = one
			}
		default:
			content, c, err = e.elementOnlyOf(nested, t, b, name)
		}
	}
	if err != nil {
		return fastFunc{}, 0, err
	}
	e.admission.nested.close()
	if c != 0 {
		return fastFunc{}, c, nil
	}
	below := contentBelow(content, name)
	var wrap *nillableWrap
	if nillableDeclaration(decl, td) {
		w, c, err := e.nillableWrapOf(e.elements[decl.Name()], td, b)
		if err != nil || c != 0 {
			return fastFunc{}, c, err
		}
		wrap = &w
	}
	uniques, c := uniqueStageOf(decl, func() (elementSite, fastdecline.Condition) {
		site, c := content.site(decl.Name())
		site.nillable = wrap
		return site, c
	})
	if c != 0 {
		return fastFunc{}, c, nil
	}
	return e.closed(fastFunc{name: name, element: decl.Name(), loc: headerLoc(e.base, decl.Loc()), content: content, below: below, nillable: wrap, uniques: uniques}, b)
}

// tableFunction returns the fast function of the top-level element declaration
// decl, which table governs, and the zero Condition: its content the tableRoot of
// the tabledChild tabledChildOf gives decl, as an <element ref> particle's
// occurring once, where tableRole and, of a decl with {identity-constraint
// definitions}, uniqueStageOf decline none; and otherwise the Condition of the
// first of the three that declines it. The nested types tabledChildOf walked are
// closed (nestedTable.close), whatever it answers.
func (e *emitter) tableFunction(decl xsd.ElementDeclaration, table tableGoverned, b value.Backend) (fastFunc, fastdecline.Condition, error) {
	child, _, c, err := e.tabledChildOf(scope{}, sequenceTerm{decl: decl, ref: true, governed: table, occurs: goshape.ExactlyOnce()}, table.selection, b)
	if err != nil {
		return fastFunc{}, 0, err
	}
	e.admission.nested.close()
	if c != 0 {
		return fastFunc{}, c, nil
	}
	for _, p := range child.children() {
		if c := tableRole(p); c != 0 {
			return fastFunc{}, c, nil
		}
	}
	content := tableRoot{child: child}
	uniques, c := uniqueStageOf(decl, func() (elementSite, fastdecline.Condition) { return content.site(decl.Name()) })
	if c != 0 {
		return fastFunc{}, c, nil
	}
	name := e.elements[decl.Name()].name
	return e.closed(fastFunc{name: name, element: decl.Name(), loc: headerLoc(e.base, decl.Loc()), content: content, below: contentBelow(content, name), uniques: uniques}, b)
}

// closed returns f with matched, those of e.admission's matches closeMatches
// gives its content, and hold, rawHoldOf's under b where that content calls
// rawContent, and the zero Condition. Its error is rawHoldOf's.
func (e *emitter) closed(f fastFunc, b value.Backend) (fastFunc, fastdecline.Condition, error) {
	var raw bool
	f.matched, raw = closeMatches(f.content, f.below, e.admission.matches, nil)
	if !raw {
		return f, 0, nil
	}
	var err error
	f.hold, err = e.rawHoldOf(b)
	if err != nil {
		return fastFunc{}, 0, err
	}
	f.matched, _ = closeMatches(f.content, f.below, e.admission.matches, f.hold)
	return f, 0, nil
}

// rawHoldOf returns the rawHold of e's schema under e.admission and b, which it
// builds the first time a fast function asks: a schema none of whose types
// rawContent holds may lack the component of xs:anyType. decision is what
// wildcardDecisionOf gives the one wildcard of xs:anyType's own content, which
// admits every name, and attributes declaredAttributesOf's of its {attribute
// wildcard}, no attribute use claiming one. Its error is either's, or an
// xs:anyType that is not the one §3.4.7 any-type-itself states.
func (e *emitter) rawHoldOf(b value.Backend) (*rawHold, error) {
	if e.admission.hold != nil {
		return e.admission.hold, nil
	}
	td, _ := e.schema.ResolvedType(xsd.TypeDefinitionRef{Name: anyTypeName})
	t, isComplex := td.(xsd.ComplexType)
	if !isComplex {
		return nil, fmt.Errorf("the raw hold of %s: the schema holds no complex type of that name", anyTypeName.Display())
	}
	w, sole, err := e.soleWildcard(t)
	if err != nil {
		return nil, err
	}
	aw, hasAttributes := t.AttributeWildcard()
	if !sole || !hasAttributes {
		return nil, fmt.Errorf("the raw hold of %s: its content is not the one wildcard particle, or it has not the {attribute wildcard}, that any-type-itself gives it", anyTypeName.Display())
	}
	admitsAll := func(xsd.QName) (bool, fastdecline.Condition) { return true, 0 }
	decision, _, err := e.wildcardDecisionOf(t, w, particlePlace, admitsAll, b)
	if err != nil {
		return nil, err
	}
	lax, isLax := decision.(laxWildcard)
	if !isLax {
		return nil, fmt.Errorf("the raw hold of %s: the wildcard of its content is not lax, as any-type-itself makes it", anyTypeName.Display())
	}
	attributes, err := e.declaredAttributesOf(aw, nil, b)
	if err != nil {
		return nil, err
	}
	e.admission.hold = &rawHold{decision: lax, attributes: attributes}
	return e.admission.hold, nil
}

// tableRole returns rootRole's Condition of p, the child of a type a document
// element's {type table} selects, whose own value, a leafChild's or a
// nestedSimple's, nilled or not, could bind an ID or refer to one outside the
// validation root, unionRole's of a unionChild, and the zero Condition of any
// other p. contentParticle is a sealed sum, so the switch is STYLE T2's
// exception.
func tableRole(p contentParticle) fastdecline.Condition {
	switch p := p.(type) {
	case nillableChild:
		return tableRole(p.content)
	case nestedChild:
		if n, isSimple := p.typ.content.(nestedSimple); isSimple {
			return rootRole(0, n.value, fastdecline.RootValueID, fastdecline.RootValueIDREF)
		}
	case unionChild:
		return unionRole(0, p.unionLeaf)
	case leafChild:
		if atomicOf(p.value) == nil {
			return rootRole(0, p.value, fastdecline.RootListItemID, fastdecline.RootListItemIDREF)
		}
		return rootRole(0, p.value, fastdecline.RootID, fastdecline.RootIDREF)
	}
	return 0
}

// rootRole returns c where it declines, and otherwise the Condition of the value
// m maps of a document element's root that the package doc's "# The Emitter
// seam" declines: id where m plays idIdentity, else idref where it plays
// idrefIdentity, and the zero Condition where it plays neither.
func rootRole(c fastdecline.Condition, m interface{ plays(identity) bool }, id, idref fastdecline.Condition) fastdecline.Condition {
	if c != 0 {
		return c
	}
	if m.plays(idIdentity) {
		return id
	}
	if m.plays(idrefIdentity) {
		return idref
	}
	return 0
}

// unionRole returns c where it declines, and otherwise the Condition of u, the
// union governing a document element, by the roles its variants play:
// UnionMemberENTITY where one plays entityIdentity, else rootRole's of
// UnionMemberID and UnionMemberIDREF, and the zero Condition where none plays any.
func unionRole(c fastdecline.Condition, u unionLeaf) fastdecline.Condition {
	if c == 0 && u.plays(entityIdentity) {
		return fastdecline.UnionMemberENTITY
	}
	return rootRole(c, u, fastdecline.UnionMemberID, fastdecline.UnionMemberIDREF)
}

// governed is what governs an element of a declaration admissible admits: a
// declaredGoverned or a tableGoverned, sealed by isGoverned, the sealed sum
// STYLE T2 allows a schema-closed set. A declaration's own {type definition} is
// read off a declaredGoverned alone, so that no caller of admissible takes it
// for the type of an element a {type table} selects another one for
// (key-selected-type).
type governed interface{ isGoverned() }

// declaredGoverned is a declaration with no {type table}: td, its resolved
// {type definition}, its one governing type.
type declaredGoverned struct{ td xsd.TypeDefinition }

func (declaredGoverned) isGoverned() {}

// tableGoverned is a declaration with a {type table}: selection, which of its
// governing types governs an element of it.
type tableGoverned struct{ selection }

func (tableGoverned) isGoverned() {}

// selection is a {type table} (§3.3.1 tt) as a decode function runs it: types,
// the governing types goshape.GoverningTypes gives its declaration; alternatives,
// one per {alternatives} member, in order, the first whose {test} holds selecting
// its outcome (key-cta-select clause 1); and otherwise, the {default type
// definition}'s outcome (clause 2). Only selectionOf constructs one.
type selection struct {
	types        []goshape.GoverningType
	alternatives []typeAlternative
	otherwise    outcome
}

// typeAlternative is one of a selection's alternatives: test, its {test};
// condition, what xpath.CTATest.Condition reads that as, by testConditionOf; and
// outcome, what it selects.
type typeAlternative struct {
	test      xsd.XPathExpression
	condition testCondition
	outcome   outcome
}

// outcome is what a {type table}'s slot selects: a typeOutcome or a noOutcome,
// sealed by isOutcome, the sealed sum STYLE T2 allows a schema-closed set.
type outcome interface{ isOutcome() }

// typeOutcome is the governing type at that index of a selection's types.
type typeOutcome int

// noOutcome is a slot of no governing type: one of xs:error, or of a complex
// type with {abstract} true, against neither of which an instance is valid
// (§2.2.1.1 key-error, cvc-type clause 2). The types that stand for the latter
// are an xsi:type's to name, which no decode function admits.
type noOutcome struct{}

func (typeOutcome) isOutcome() {}
func (noOutcome) isOutcome()   {}

// selects reports whether a slot of s selects its i-th type: false of one an
// xsi:type alone can name.
func (s selection) selects(i int) bool {
	return s.otherwise == typeOutcome(i) || slices.ContainsFunc(s.alternatives, func(a typeAlternative) bool { return a.outcome == typeOutcome(i) })
}

// tests returns the attributeTests of the {test}s of s, in order.
func (s selection) tests() []attributeTest {
	var tests []attributeTest
	for _, a := range s.alternatives {
		tests = append(tests, a.condition.tests()...)
	}
	return tests
}

// governs reports whether is holds of one of the types that can govern an
// element of g's declaration.
func governs(g governed, is func(xsd.TypeDefinition) bool) bool {
	switch g := g.(type) {
	case declaredGoverned:
		return is(g.td)
	case tableGoverned:
		return slices.ContainsFunc(g.types, func(t goshape.GoverningType) bool { return is(t.Type()) })
	}
	return false
}

// admissible returns what governs an element of decl and the zero Condition,
// where decl meets the conditions the package doc's "# The Emitter seam" sets
// a declaration, the top-level one and each particle's of a complex type
// alike, and the Condition of the first it fails for any other decl, b
// mapping what a {test} of its {type table} casts to or compares with. It
// tests no {value constraint}, whose stages (cvc-elt clause 5) each caller
// gives its elements or refuses decl for.
func (e *emitter) admissible(decl xsd.ElementDeclaration, b value.Backend) (governed, fastdecline.Condition, error) {
	if decl.Abstract() {
		return nil, fastdecline.AbstractDeclaration, nil
	}
	if table, hasTable := decl.TypeTable(); hasTable {
		s, c, err := e.selectionOf(decl, table, b)
		if err != nil || c != 0 {
			return nil, c, err
		}
		return tableGoverned{s}, 0, nil
	}
	td, ok := e.schema.ResolvedType(decl.TypeDefinition())
	if !ok {
		return nil, 0, fmt.Errorf("element %s at %s: its {type definition} does not resolve", decl.Name().Display(), decl.Loc())
	}
	if ct, isComplex := td.(xsd.ComplexType); isComplex && ct.Abstract() {
		// No instance is valid against it (cvc-type clause 2).
		return nil, fastdecline.AbstractType, nil
	}
	return declaredGoverned{td}, 0, nil
}

// selectionOf returns the selection of table, decl's {type table}, and the zero
// Condition, where decl is not nillable (goshape.Nillable), or has one governing
// type and no slot of xs:error, xpath.CTATest.Condition reads each {test} of its
// {alternatives} and some slot selects a governing type. Any other table is
// declined, whole whatever its other {test}s are, on the first of those it fails:
// on TypeTableNillable, since codec.Decode decodes no document of such a nillable
// declaration; on TypeTableUnevaluated for a {test} xpath.CompileCTATest declines,
// on the Condition naming its form for one not read, or, under b, on
// builtinLeaf's for a datatype one read casts to or on TypeTableNumeral for a
// numeral one read compares with, each the first in order; and on
// TypeTableNoType. Its error is goshape.GoverningTypes', testConditionOf's, or a
// slot that does not resolve, which Finalize rules out (src-resolve).
func (e *emitter) selectionOf(decl xsd.ElementDeclaration, table xsd.TypeTable, b value.Backend) (selection, fastdecline.Condition, error) {
	types, errorSlot, err := goshape.GoverningTypes(e.schema, decl)
	if err != nil {
		return selection{}, 0, err
	}
	if goshape.Nillable(decl) && (len(types) != 1 || errorSlot) {
		return selection{}, fastdecline.TypeTableNillable, nil
	}
	s := selection{types: types}
	// selected returns the outcome of the slot at index i of table.
	selected := func(i int) (outcome, error) {
		slot, ref, _ := goshape.TableSlot(table, i)
		td, ok := e.schema.ResolvedType(ref)
		if !ok {
			return nil, fmt.Errorf("element %s at %s: the type at its %s does not resolve", decl.Name().Display(), decl.Loc(), slot.Name())
		}
		if t, governs := goshape.MatchedType(types, slot, td); governs {
			return typeOutcome(t), nil
		}
		return noOutcome{}, nil
	}
	alternatives := table.Alternatives()
	for i, a := range alternatives {
		test, _ := a.Test()
		compiled, declined := xpath.CompileCTATest(test, e.schema)
		if declined != nil {
			return selection{}, fastdecline.TypeTableUnevaluated, nil
		}
		condition, unread := compiled.Condition()
		switch unread {
		case 0:
		case xpath.CTACast:
			return selection{}, fastdecline.TypeTableCast, nil
		default:
			return selection{}, fastdecline.TypeTableForm, nil
		}
		rendered, c, err := e.testConditionOf(condition, b)
		if err != nil {
			return selection{}, 0, fmt.Errorf("element %s at %s: the {test} %q: %w", decl.Name().Display(), decl.Loc(), test.Expression(), err)
		}
		if c != 0 {
			return selection{}, c, nil
		}
		o, err := selected(i)
		if err != nil {
			return selection{}, 0, err
		}
		s.alternatives = append(s.alternatives, typeAlternative{test: test, condition: rendered, outcome: o})
	}
	s.otherwise, err = selected(len(alternatives))
	if err != nil {
		return selection{}, 0, err
	}
	for i := range types {
		if s.selects(i) {
			return s, 0, nil
		}
	}
	return selection{}, fastdecline.TypeTableNoType, nil
}

// nillableDeclaration reports whether the walk holds an element of decl, whose
// one governing type is td, in Nillable, as "# Element declarations" states:
// goshape.Nillable reports decl, and td is not xs:anyType itself, whose own
// Attributes hold its xsi:nil. The value of a document element of decl, and
// that of a field over it but a substitution group's, is then a Nillable, and a
// member of a substitution group's branch struct holds one too. A declaration,
// an element or a child this file's comments call nillable is one it reports
// true of.
func nillableDeclaration(decl xsd.ElementDeclaration, td xsd.TypeDefinition) bool {
	return goshape.Nillable(decl) && !goshape.AnyTypeItself(td)
}

// nillableWrapOf returns the nillableWrap over typ, the Go type of an element
// of the type td that is not nilled, each name read from the walk's record,
// e.nillable and, of a complex td with attribute fields
// (goshape.HasAttributeFields), e.nilled, and none claimed here; and the zero
// Condition, where memberLeaf admits xs:boolean under b, or its Condition. Its
// error is a name the walk did not claim, which the walk that wrapped the
// declaration rules out, or memberLeaf's.
func (e *emitter) nillableWrapOf(typ emittedType, td xsd.TypeDefinition, b value.Backend) (nillableWrap, fastdecline.Condition, error) {
	w := nillableWrap{names: e.nillable, of: typ.name, attributes: "struct{}"}
	if w.names.sum == "" {
		return nillableWrap{}, 0, fmt.Errorf("type %s: the walk claimed no name for the Nillable over it", typ.name)
	}
	if ct, isComplex := td.(xsd.ComplexType); isComplex && goshape.HasAttributeFields(ct) {
		i := slices.IndexFunc(e.nilled, func(n nilledAttributes) bool { return n.of == typ.name })
		if i < 0 {
			return nillableWrap{}, 0, fmt.Errorf("type %s: the walk claimed no attributes struct for a nilled element of it", typ.name)
		}
		w.attributes = e.nilled[i].name
	}
	ls, c, err := e.builtinLeaf("boolean", b)
	if err != nil {
		return nillableWrap{}, 0, fmt.Errorf("type %s: the {type definition} of xsi:nil (§3.2.7.2): %w", typ.name, err)
	}
	if c != 0 {
		return nillableWrap{}, c, nil
	}
	w.xsiNil = ls
	return w, 0, nil
}

// builtinLeaf returns what memberLeaf gives the builtin datatype of the local
// name local under b. Its error is memberLeaf's, or that of a schema with no such
// type, which holds each builtin.
func (e *emitter) builtinLeaf(local string, b value.Backend) (leafStages, fastdecline.Condition, error) {
	td, ok := e.schema.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: local})
	if !ok {
		return leafStages{}, 0, fmt.Errorf("the schema holds no xs:%s", local)
	}
	return e.memberLeaf(td, b)
}

// elementSite is one element a document a fast function decides may hold, as its entryContent's
// or its soloChild's site answers it: name, its expanded name, a member's own where a
// substitution group's <element ref> admits it; keys, its declaration's identityTests.keys, none
// of the element the site was asked for to test its own {identity-constraint definitions};
// steps, the path to its own value from its parent's, or, of a nillable parent, from what the
// Content arm of its Nillable holds, none for the element uniqueStageOf asked the site for,
// whose value its stages start from; leaf, a leafChild's or a simpleContent's leaf and stages,
// nil for a complex element, for a unionChild's or simple content of a union, whose value is of
// no one leaf type, or a list's, whose value is of no leaf type, and for a document element of a
// simple type, which has no child, so is the one element a {selector} can select and no
// key-sequence's member is compared with its own; value, the steps from the struct holding its
// type's fields to its own value, a simpleContent's one to its value field, none for an element
// whose field holds that value itself; complex, whether its type is a complex type of content
// other than simple, so that it has no value a {fields} member can select
// (cvc-identity-constraint clause 3); uses, those of its type's attributeSet; wildcard, whether
// its type has an {attribute wildcard}; raw, whether its content is held raw, an anyTypeChild's
// or an anyTypeRoot's, whose elements, at any depth, no site lists; nillable, the wrap of its
// declaration, whose Nillable its field, or the DecodeN's result, holds, nil where that is not
// nillable; and children, the elements its content admits, a skipWildcard's child not among
// them, as childSites orders them, each a level below it.
type elementSite struct {
	name     xsd.QName
	keys     []xsd.QName
	steps    []nodeStep
	leaf     *leafStages
	value    []nodeStep
	complex  bool
	uses     []attributeUse
	wildcard bool
	raw      bool
	nillable *nillableWrap
	children []elementSite
}

// childSites returns the elementSite of each element children admit but a
// skipWildcard's child, in {particles} order, a group's at its place and a
// substitution group's members in group order, and the zero Condition; or nil
// and the first Condition other than it that a child declines a unique or a key
// on. children are the particles of one struct, or an openContent's child,
// within the path from the parent's content value to that struct, mixed whether
// the content is mixed, each field then holding a MixedChild, and levels as
// soloChild.site takes it, which no group, alternative or member lowers, none
// being a nested type. By its arm: a soloChild gives its one element, at its
// field; a sumChild one per member, under the member's own expanded name and
// never the head's for being its member (XPath 2.0 §3.2.1.2: a name test is not
// satisfied by an element of another name, whatever substitution group it is
// in), each in its branch struct; a choiceSlot those of its alternatives, each
// in its branch struct; a sequenceSlot those of the struct S its field holds,
// which is no arm of an interface; and a wildcardChild none, on what
// wildcardSite answers of its decision. contentParticle is a closed sum, so the
// switch is STYLE T2's sealed-sum exception.
func childSites(children []contentParticle, within []nodeStep, mixed bool, levels int) ([]elementSite, fastdecline.Condition) {
	var sites []elementSite
	for _, p := range children {
		var below []elementSite
		var declined fastdecline.Condition
		switch c := p.(type) {
		case soloChild:
			own := c.occurrence().step()
			own.sealed = !mixed && sealedValue(c)
			below = make([]elementSite, 1)
			below[0], declined = c.site(elementSteps(within, own, mixed), levels)
		case sumChild:
			own := c.sealedStep()
			if mixed {
				own = c.step()
			}
			// A branch struct holds the member itself, in mixed content too.
			below, declined = branchSites(c.choices(), elementSteps(within, own, mixed), false, levels)
		case choiceSlot:
			below, declined = branchSites(c.branches, slices.Concat(within, []nodeStep{c.sealedStep()}), mixed, levels)
		case sequenceSlot:
			below, declined = childSites(c.item.children, slices.Concat(within, []nodeStep{c.step()}), mixed, levels)
		case wildcardChild:
			declined = wildcardSite(c.decision)
		}
		if declined != 0 {
			return nil, declined
		}
		sites = append(sites, below...)
	}
	return sites, 0
}

// branchSites returns what childSites does of the children of each of branches,
// in order, within the path from the parent's content value to a value of the
// sealed interface whose arms the branch structs are, mixed and levels as
// childSites takes them.
func branchSites(branches []choiceBranch, within []nodeStep, mixed bool, levels int) ([]elementSite, fastdecline.Condition) {
	var sites []elementSite
	for _, b := range branches {
		below, declined := childSites(b.children, slices.Concat(within, []nodeStep{armStep{arm: b.name}}), mixed, levels)
		if declined != 0 {
			return nil, declined
		}
		sites = append(sites, below...)
	}
	return sites, 0
}

// elementSteps returns the path within, then own, the step of an elementChild's
// field, then, in mixed content, the step to the Element of the MixedChild that
// field holds.
func elementSteps(within []nodeStep, own fieldStep, mixed bool) []nodeStep {
	steps := slices.Concat(within, []nodeStep{own})
	if mixed {
		steps = append(steps, fieldStep{field: elementField, shape: goshape.Bare})
	}
	return steps
}

// sealedValue reports whether each value c's field holds in element-only content
// is a sealed interface: a unionChild's, a nillableChild's Nillable, and a
// nestedChild's whose type is a sealed nestedChoice. A tabledChild's site, which
// UniqueTypeTable declines, has no path. soloChild is a sealed sum, so the
// switch is STYLE T2's sealed-sum exception.
func sealedValue(c soloChild) bool {
	switch c := c.(type) {
	case unionChild, nillableChild:
		return true
	case nestedChild:
		return c.sealed()
	}
	return false
}

// holdsKey reports whether an element below s, at any depth, has a unique or a
// key named name among its keys: whether the node table s's element has of it may
// hold an entry of that element's, which no stage reads (§3.11.5 sic-key). s's
// own keys count for nothing, their entries being those of the stage.
func (s elementSite) holdsKey(name xsd.QName) bool {
	return slices.ContainsFunc(s.children, func(c elementSite) bool { return slices.Contains(c.keys, name) || c.holdsKey(name) })
}

// holdsRaw reports whether s, or an element below it, is raw.
func (s elementSite) holdsRaw() bool {
	return s.raw || slices.ContainsFunc(s.children, elementSite.holdsRaw)
}

// nodeStep is one step of the path from the value of an element, a document
// element or a child, as xsd_gen.go lays it out, to the value of an element
// below it: a fieldStep or an armStep, sealed by isNodeStep, the sealed sum
// STYLE T2 allows a schema-closed set.
type nodeStep interface {
	// opens reports whether the step can reach no value, or more than one, so
	// that walkSource opens a block for it.
	opens() bool
	isNodeStep()
}

// fieldStep is the nodeStep from a struct to the values of a particle, to the
// occurrences of a held content sequence or all, to those of a groupSlot, a
// heldChoice, a flattenedReach or a sumChild, to the Element of a MixedChild, to
// the Content of a Nillable's arm or to the value of an element of simple
// content: field, the field holding what the step reaches; shape, the Shape of
// that field, but Pointer for every optional soloChild not repeated, one whose
// field is a sealed interface, nil where none is, among them; and sealed, whether
// it is such a field, whose value is then that interface itself and never a
// dereference.
type fieldStep struct {
	field  string
	shape  goshape.Shape
	sealed bool
}

// armStep is the nodeStep from a value of a sealed interface to one of its arms,
// a Nillable's Content arm or the branch struct of an alternative, of a
// flattened content's particle or of a substitution group's member: arm, that
// arm's Go type. It reaches no value where the interface holds another arm or
// none, so what only one branch holds is optional below it.
type armStep struct {
	arm string
}

func (fieldStep) isNodeStep() {}
func (armStep) isNodeStep()   {}

func (s fieldStep) opens() bool { return s.shape != goshape.Bare }
func (armStep) opens() bool     { return true }

// opening returns the index in steps of the last step that opens a block in
// walkSource's source, and -1 where none does, so that every document holding
// the value the steps start at holds the one they reach.
func opening(steps []nodeStep) int {
	for d := len(steps) - 1; d >= 0; d-- {
		if steps[d].opens() {
			return d
		}
	}
	return -1
}

// repeats reports whether steps can reach more than one value from one.
// nodeStep is a closed sum, so the assertion is STYLE T2's sealed-sum
// exception.
func repeats(steps []nodeStep) bool {
	return slices.ContainsFunc(steps, func(s nodeStep) bool {
		f, isField := s.(fieldStep)
		return isField && f.shape == goshape.Slice
	})
}

// walkSource renders steps, taken from the variable or expression cur, as the
// opening and the closing of the blocks whose body runs once per value they
// reach, and that value as an expression, at: a for over each slice's values,
// an if on each pointer's or optional sealed field's being present and an if on
// each sealed interface's holding the arm of an armStep. The value the step of
// index d reaches through any of them is bound to a variable, prefix followed by
// d+1, where a later step or the body reads it; read is whether
// the body reads at, and where it does not, no step after the last block is
// taken. nodeStep is a sealed sum, so the switch is STYLE T2's sealed-sum
// exception.
func walkSource(cur string, steps []nodeStep, prefix string, read bool) (at, open, shut string) {
	if !read {
		steps = steps[:opening(steps)+1]
	}
	for d, step := range steps {
		bind := read || d < len(steps)-1
		name := fmt.Sprintf("%s%d", prefix, d+1)
		switch s := step.(type) {
		case armStep:
			bound := name
			if !bind {
				bound = "_"
			}
			open += fmt.Sprintf("\tif %s, ok := %s.(%s); ok {\n", bound, cur, s.arm)
			cur = name
		case fieldStep:
			field := cur + "." + s.field
			value := "*" + field
			if s.sealed {
				value = field
			}
			switch {
			case s.shape == goshape.Bare:
				cur = field
				continue
			case s.shape == goshape.Slice && bind:
				open += fmt.Sprintf("\tfor _, %s := range %s {\n", name, field)
			case s.shape == goshape.Slice:
				open += fmt.Sprintf("\tfor range %s {\n", field)
			case bind:
				open += fmt.Sprintf("\tif %s != nil {\n\t\t%s := %s\n", field, name, value)
			default:
				open += fmt.Sprintf("\tif %s != nil {\n", field)
			}
			cur = name
		}
		shut += "\t}\n"
	}
	return cur, open, shut
}

// selected is one element a descent from an elementSite reaches, the site the
// descent opened at among them, as selections finds it: steps, the path from
// the site opened at down to it, none for that site itself; site, the element;
// and sel, what the path the descent carries selects there.
type selected struct {
	steps []nodeStep
	site  elementSite
	sel   icpath.Selection
}

// selections returns what x, a compiled {selector} or {fields} member, selects
// at s, as its context node, and at each element below it, s first and then
// each child before its own children, in {particles} order: the walk package
// icpath's doc "# The matcher" states, which codec's runtime path makes over a
// document, made over the expanded names the content admits rather than a
// document's.
func selections(x icpath.Expr, s elementSite) []selected {
	return descend(x.Start(), s, nil, []selected{{site: s, sel: x.Self()}})
}

// descend appends to out what live selects at each child of s and below, each
// reached by steps, the path from the site opened at to s, then, where s is
// nillable, the steps to its Content, and then the child's own, as selections
// orders them.
func descend(live icpath.Live, s elementSite, steps []nodeStep, out []selected) []selected {
	if s.nillable != nil {
		steps = slices.Concat(steps, []nodeStep{armStep{arm: s.nillable.contentArm()}, fieldStep{field: contentField, shape: goshape.Bare}})
	}
	for _, c := range s.children {
		next, sel := live.Advance(c.name)
		path := slices.Concat(steps, c.steps)
		out = append(out, selected{steps: path, site: c, sel: sel})
		out = descend(next, c, path, out)
	}
	return out
}

// xsiAttributes are the attributes in the XML Schema Instance namespace that
// every element a fast function decides may carry, the ones admitted passes
// over whatever its uses are.
var xsiAttributes = []xsd.QName{
	{Space: xsd.XMLSchemaInstanceNS, Local: "schemaLocation"},
	{Space: xsd.XMLSchemaInstanceNS, Local: "noNamespaceSchemaLocation"},
}

// uniqueStage is the stage a DecodeN runs once the document is read for one
// unique or key (§3.11.1) of its declaration, and a decode function runs once each
// child is read for one of the declaration its particle or a member names, as the
// package doc's "# The Emitter seam" states: ic, the unique or key; targets, the
// element sites the {selector} selects, in selections' order, of a key each one,
// and of a unique each at which every {fields} member selects a node or one can
// select two; members, the key of each {fields} member's values, in {fields}
// order, nil where the stage tests no two members' key-sequences
// (cvc-identity-constraint clause 4.1 or 4.2.2) and no target of keyrefs is full;
// and keyrefs, the stage of each keyref whose {referenced key} is ic, in
// {identity-constraint definitions} order. Only uniqueStageOf constructs one.
type uniqueStage struct {
	ic      xsd.IdentityConstraint
	targets []uniqueTarget
	members []memberKey
	keyrefs []keyrefStage
}

// memberKey is the form a stage holds the values one {fields} member selects in,
// as a map key or a field of one: a Go type whose == holds of two of them exactly
// where the package doc's "# The Emitter seam" calls the values equal. It is a
// valueKey, an integerKey, a decimalKey, a floatKey, a timelineKey or a
// durationKey, sealed by isMemberKey, the sealed sum STYLE T2 allows a
// schema-closed set. Only memberKeyOf constructs one.
type memberKey interface {
	isMemberKey()
	// goType returns that Go type's source.
	goType() string
	// of renders value, an addressable expression or the dereference of a
	// pointer, of the leaf's Go type or a type declared over it, as that type.
	of(value string) string
	// imports returns the paths of the packages goType's and of's source names.
	imports() []string
	// timeline reports whether goType's and of's source names instantKey and
	// instant.
	timeline() bool
}

// valueKey is a value held as itself, of the comparable Go type target.
type valueKey struct{ target reflect.Type }

// integerKey is a big.Int held as its base-10 string, which two values share
// exactly where Cmp gives 0.
type integerKey struct{}

// decimalKey is a big.Rat held as its RatString, which two values share exactly
// where Cmp gives 0, a big.Rat being held in lowest terms.
type decimalKey struct{}

// floatKey is a value of target, float32 or float64, held as its shortest
// decimal that parses to it, which every NaN shares, and which -0, 0 once added,
// shares with 0.
type floatKey struct{ target reflect.Type }

// timelineKey is a value of target, a date or time datatype struct,
// xs:dateTimeStamp's among them, held as an instantKey.
type timelineKey struct{ target reflect.Type }

// durationKey is a value of target, a duration datatype struct, held as the
// array of its durationFields, each as an integerKey or a decimalKey holds
// it.
type durationKey struct{ target reflect.Type }

func (valueKey) isMemberKey()    {}
func (integerKey) isMemberKey()  {}
func (decimalKey) isMemberKey()  {}
func (floatKey) isMemberKey()    {}
func (timelineKey) isMemberKey() {}
func (durationKey) isMemberKey() {}

func (k valueKey) goType() string  { return goSource(k.target) }
func (integerKey) goType() string  { return "string" }
func (decimalKey) goType() string  { return "string" }
func (floatKey) goType() string    { return "string" }
func (timelineKey) goType() string { return "instantKey" }
func (k durationKey) goType() string {
	return fmt.Sprintf("[%d]string", len(durationFields(k.target)))
}

func (k valueKey) of(value string) string { return fmt.Sprintf("%s(%s)", k.goType(), value) }
func (integerKey) of(value string) string {
	return fmt.Sprintf("(*big.Int)(%s).String()", addressOf(value))
}
func (decimalKey) of(value string) string {
	return fmt.Sprintf("(*big.Rat)(%s).RatString()", addressOf(value))
}
func (k floatKey) of(value string) string {
	return fmt.Sprintf("strconv.FormatFloat(float64(%s)+0, 'g', -1, %d)", value, k.target.Bits())
}
func (k timelineKey) of(value string) string {
	x, zoned := selectable(value), "true"
	if offset, _ := k.target.FieldByName("TimezoneOffset"); offset.Type.Kind() == reflect.Pointer {
		zoned = x + ".TimezoneOffset != nil"
	}
	return fmt.Sprintf("%s{%s.RatString(), %s}", k.goType(), instantCall(k.target, x), zoned)
}
func (k durationKey) of(value string) string {
	var held []string
	for _, name := range durationFields(k.target) {
		field := memberKey(integerKey{})
		if f, _ := k.target.FieldByName(name); f.Type == reflect.TypeFor[big.Rat]() {
			field = decimalKey{}
		}
		held = append(held, field.of(selectable(value)+"."+name))
	}
	return k.goType() + "{" + strings.Join(held, ", ") + "}"
}

func (valueKey) imports() []string    { return nil }
func (integerKey) imports() []string  { return []string{"math/big"} }
func (decimalKey) imports() []string  { return []string{"math/big"} }
func (floatKey) imports() []string    { return []string{"strconv"} }
func (timelineKey) imports() []string { return nil }
func (durationKey) imports() []string { return []string{"math/big"} }

func (valueKey) timeline() bool    { return false }
func (integerKey) timeline() bool  { return false }
func (decimalKey) timeline() bool  { return false }
func (floatKey) timeline() bool    { return false }
func (timelineKey) timeline() bool { return true }
func (durationKey) timeline() bool { return false }

// addressOf renders the address of value, an addressable expression or the
// dereference of a pointer, whose address is that pointer.
func addressOf(value string) string {
	if pointer, isDeref := strings.CutPrefix(value, "*"); isDeref {
		return pointer
	}
	return "&" + value
}

// selectable renders value, an addressable expression or the dereference of a
// pointer, as the operand of a field selector, which binds tighter than a
// dereference and reaches through a pointer itself.
func selectable(value string) string { return strings.TrimPrefix(value, "*") }

// memberKeyOf returns the memberKey of a leaf whose chain returns target,
// leafStages.result's type, so xs:dateTimeStamp's own datatype struct and not
// that leaf's target, and true, for each Go type the package doc's "# The
// Emitter seam" admits of a compared {fields} member; and false for any other.
func memberKeyOf(target reflect.Type) (memberKey, bool) {
	qname, isStruct := goshape.AtomicQName.Struct()
	stamp, hasStamp := goshape.AtomicDateTimeStamp.Struct()
	switch {
	case sizedOrBool(target), target == reflect.TypeFor[string](), isStruct && target == qname:
		return valueKey{target}, true
	case target == reflect.TypeFor[big.Int]():
		return integerKey{}, true
	case target == reflect.TypeFor[big.Rat]():
		return decimalKey{}, true
	case target == reflect.TypeFor[float32](), target == reflect.TypeFor[float64]():
		return floatKey{target}, true
	case temporal(target), hasStamp && target == stamp:
		return timelineKey{target}, true
	case durationStruct(target):
		return durationKey{target}, true
	}
	return nil, false
}

// keyrefStage is the stage the same function runs, once every target of the
// uniqueStage holding it is tested, for one keyref (§3.11.1) whose {referenced
// key} is that stage's ic: ic, the keyref; and targets, one or more, chosen as
// a unique's are, so that a keyrefStage none of whose targets is full tests
// cvc-identity-constraint clause 3 alone and never clause 4.3. Only
// uniqueStageOf constructs one.
type keyrefStage struct {
	ic      xsd.IdentityConstraint
	targets []uniqueTarget
}

// uniqueTarget is one element site a unique's, a key's or a keyref's
// {selector} selects: steps, the path from the element its declaration governs down
// to it, none for that element itself; and fields, per {fields} member, in {fields}
// order, each node the member can select there, in selections' order, none
// where it can select none.
type uniqueTarget struct {
	steps  []nodeStep
	fields [][]uniqueField
}

// xsiNilAttribute is the attribute in the XML Schema Instance namespace that,
// beside xsiAttributes, every element of a nillable declaration a fast function
// decides may carry.
var xsiNilAttribute = xsd.QName{Space: xsd.XMLSchemaInstanceNS, Local: "nil"}

// xsiTypeAttribute is the attribute in the XML Schema Instance namespace a use
// of which attributeUse.refused answers true of.
var xsiTypeAttribute = xsd.QName{Space: xsd.XMLSchemaInstanceNS, Local: "type"}

// uniqueField is one node a {fields} member can select at a uniqueTarget:
// steps, the path from the target down to the element it selects or whose
// attribute it selects, none for the target itself, a plainNode's ending with
// that element's elementSite.value; and node, which of the two it selects
// there.
type uniqueField struct {
	steps []nodeStep
	node  uniqueNode
}

// uniqueNode is what a uniqueField selects at the element its steps reach: a
// plainNode, a nillableNode or a useNode, sealed by isUniqueNode, the sealed
// sum STYLE T2 allows a schema-closed set.
type uniqueNode interface{ isUniqueNode() }

// plainNode is that element, of a declaration that is not nillable.
type plainNode struct{}

// nillableNode is that element, of the nillable declaration wrap is of: a node
// of the field whether nilled or not (cvc-identity-constraint clause 3), which
// joins the key-sequence only where it is not nilled, by what value, that
// element's elementSite.value, reaches from its Content arm's field.
type nillableNode struct {
	wrap  nillableWrap
	value []nodeStep
}

// useNode is the attribute of that element use declares; wrap is the wrap of
// that element's nillable declaration, whose Content arm holds the use's field
// in T and whose Nilled arm in A, nil where it is not nillable.
type useNode struct {
	use  *attributeUse
	wrap *nillableWrap
}

func (plainNode) isUniqueNode()    {}
func (nillableNode) isUniqueNode() {}
func (useNode) isUniqueNode()      {}

// uniqueStageOf returns the uniqueStage of each unique and key among decl's
// {identity-constraint definitions}, in their order, that the decode function
// reading an element of decl tests, each holding the keyrefStage of each keyref
// among them that refers to it and has a target, as the package doc's paragraph
// on uniques, keys and keyrefs states; and the zero Condition, where the
// package doc's "# The Emitter seam" admits each: the {referenced key} of each
// keyref, resolved before any member is walked, so that a keyref may precede
// its key, is a unique or a key among them (fastdecline.KeyrefElsewhere); site,
// which it asks after that alone, answers the elementSite of an element of
// decl, a document element or a child, its steps none and its nillable decl's
// wrap, which a wildcardContent of a strict or a lax wildcard, a tableRoot, a
// tabledChild and content such a wildcard or a tabled declaration's particle
// stands in, at any depth, do not (fastdecline.UniqueWildcard,
// fastdecline.UniqueTypeTable), of which holdsRaw reports false
// (fastdecline.UniqueRawContent) and holdsKey does of the {referenced key} of
// each keyref (fastdecline.KeyrefBelow), whose node table would otherwise hold
// entries of its descendants' (§3.11.5 sic-key); icpath compiles its {selector}
// and each of its {fields}; fieldNode admits each {fields} member at each
// element the selector selects; of a key, no {fields} member can select an
// element of a nillable declaration (fastdecline.UniqueKeyNillable), and at
// each uniqueTarget that uniqueTarget.full reports false of, opening finds a
// step (fastdecline.UniqueKeyHeldShort); where a unique's or a key's selector
// selects two sites, or one its steps repeat to, every node a {fields} member
// can select is of one leaf, that leaf's simple type one by identity
// (fastdecline.UniqueMemberTypes); where a keyref with a full target refers to
// a unique or a key, every node the i-th {fields} member of either can select
// is of one leaf, that leaf's simple type one by identity
// (fastdecline.KeyrefMemberTypes); in either case, memberKeyOf gives that
// leaf's Go type a memberKey (fastdecline.UniqueMemberGoType); and, where the
// stage compares key-sequences, its members not nil, no such leaf is of a
// special type (fastdecline.UniqueMemberSpecial), whose lexical mapping is no
// function (Datatypes §3.2.1.2, §3.2.2.2), so that no Go == of its string
// decides whether two values are equal: codec's runtime path leaves two whose
// lexicals differ undecided. Any other member declines decl on the Condition of
// the first test it fails, in that order, the last four tested of a unique or a
// key once it and every keyref referring to it are walked. It gives a unique or
// a key a stage only where a keyref with a target refers to it, or
// uniqueTarget.tests reports true of one of its targets; a unique or a keyref
// has a target only at an element at which each {fields} member can select a
// node, since any other is no member of the qualified node set, or one can
// select two, which cvc-identity-constraint clause 3 bars at every member of
// the target node set.
func uniqueStageOf(decl xsd.ElementDeclaration, site func() (elementSite, fastdecline.Condition)) ([]uniqueStage, fastdecline.Condition) {
	ics := decl.IdentityConstraints()
	if len(ics) == 0 {
		return nil, 0
	}
	// refers holds, per member, the index among ics of a keyref's {referenced
	// key}, -1 of a unique or a key; last, of a unique or a key, the index of
	// the last of it and the keyrefs referring to it, after whose walk its
	// members are tested.
	refers, last := make([]int, len(ics)), make([]int, len(ics))
	for i, ic := range ics {
		refers[i], last[i] = -1, i
		ref, keyref := ic.ReferencedKeyName()
		if !keyref {
			continue
		}
		refers[i] = slices.IndexFunc(ics, func(k xsd.IdentityConstraint) bool {
			return k.Category() != xsd.IdentityConstraintKeyref && k.Name() == ref
		})
		if refers[i] < 0 {
			return nil, fastdecline.KeyrefElsewhere
		}
	}
	for i, j := range refers {
		if j >= 0 {
			last[j] = max(last[j], i)
		}
	}
	root, c := site()
	if c != 0 {
		return nil, c
	}
	// A path can select an element held raw, or descend into one, where
	// codec's runtime path reads nodes no site lists.
	if root.holdsRaw() {
		return nil, fastdecline.UniqueRawContent
	}
	for _, ic := range ics {
		if ref, isKeyref := ic.ReferencedKeyName(); isKeyref && root.holdsKey(ref) {
			return nil, fastdecline.KeyrefBelow
		}
	}
	// targets holds each member's targets; stages, each unique's and key's
	// stage, nil of a keyref, which has none of its own; leaves, per member
	// and per {fields} member, the leaf of each node it selects at some
	// target; and many, per member, whether it selects two sites, or one its
	// steps repeat to, a member of the qualified node set or not.
	targets := make([][]uniqueTarget, len(ics))
	stages := make([]*uniqueStage, len(ics))
	leaves := make([][][]*leafStages, len(ics))
	many := make([]bool, len(ics))
	for i, ic := range ics {
		sel, ok := icpath.CompileSelector(ic.Selector())
		if !ok {
			return nil, fastdecline.UniqueSelectorUncompiled
		}
		fields := make([]icpath.Expr, 0, len(ic.Fields()))
		for _, x := range ic.Fields() {
			fx, ok := icpath.CompileField(x)
			if !ok {
				return nil, fastdecline.UniqueFieldUncompiled
			}
			fields = append(fields, fx)
		}
		// sites counts the targets' element sites read so far, and held is
		// whether a key's target that is not full is one every document
		// holds, declined once every target has passed fieldNode.
		leaves[i] = make([][]*leafStages, len(fields))
		sites, held := 0, false
		for _, t := range selections(sel, root) {
			if !t.sel.SelectsElement() {
				continue
			}
			many[i] = many[i] || sites > 0 || repeats(t.steps)
			sites++
			target := uniqueTarget{steps: t.steps, fields: make([][]uniqueField, len(fields))}
			for f, fx := range fields {
				nodes, nodeLeaves, c := fieldNode(fx, t.site)
				if c != 0 {
					return nil, c
				}
				// A key's member that is an element of a nillable declaration,
				// nilled or not, leaves no document holding one valid (clause
				// 4.2.3).
				if isKey(ic) && slices.ContainsFunc(nodes, uniqueField.nillable) {
					return nil, fastdecline.UniqueKeyNillable
				}
				target.fields[f] = nodes
				leaves[i][f] = append(leaves[i][f], nodeLeaves...)
			}
			if !isKey(ic) && !target.full() && !target.counts() {
				continue
			}
			// A key's element every document holds, at which a member selects
			// no node, leaves no document valid (clause 4.2.1), and its punt
			// would leave every statement after it unreachable.
			held = held || isKey(ic) && !target.full() && opening(target.steps) < 0
			targets[i] = append(targets[i], target)
		}
		if held {
			return nil, fastdecline.UniqueKeyHeldShort
		}
		for j := range i + 1 {
			if refers[j] >= 0 || last[j] != i {
				continue
			}
			// population holds, per {fields} member, the leaves of j's nodes
			// and then those of each keyref with a full target referring to
			// j; compared is whether there is one, whose members' key-sequences
			// j's node table is looked up by.
			u := &uniqueStage{ic: ics[j], targets: targets[j]}
			stages[j] = u
			population, compared := slices.Clone(leaves[j]), false
			for r, k := range refers {
				if k != j || len(targets[r]) == 0 {
					continue
				}
				u.keyrefs = append(u.keyrefs, keyrefStage{ic: ics[r], targets: targets[r]})
				if !slices.ContainsFunc(targets[r], uniqueTarget.full) {
					continue
				}
				compared = true
				for f := range population {
					population[f] = append(slices.Clone(population[f]), leaves[r][f]...)
				}
			}
			if many[j] {
				for f := range leaves[j] {
					if slices.ContainsFunc(leaves[j][f], func(l *leafStages) bool { return l == nil || l.simple != leaves[j][f][0].simple }) {
						return nil, fastdecline.UniqueMemberTypes
					}
				}
			}
			if compared {
				for f := range population {
					if slices.ContainsFunc(population[f], func(l *leafStages) bool { return l == nil || l.simple != population[f][0].simple }) {
						return nil, fastdecline.KeyrefMemberTypes
					}
				}
			}
			if !many[j] && !compared {
				continue
			}
			var members []memberKey
			for f := range population {
				if len(population[f]) == 0 {
					continue
				}
				key, ok := memberKeyOf(population[f][0].result())
				if !ok {
					return nil, fastdecline.UniqueMemberGoType
				}
				members = append(members, key)
			}
			if compared || slices.ContainsFunc(u.targets, uniqueTarget.full) {
				if slices.ContainsFunc(population, func(ls []*leafStages) bool { return len(ls) > 0 && ls[0].simple.IsSpecial() }) {
					return nil, fastdecline.UniqueMemberSpecial
				}
				u.members = members
			}
		}
	}
	var out []uniqueStage
	for _, u := range stages {
		if u == nil {
			continue
		}
		if len(u.keyrefs) > 0 || slices.ContainsFunc(u.targets, func(t uniqueTarget) bool { return t.tests(*u) }) {
			out = append(out, *u)
		}
	}
	return out, 0
}

// isKey reports whether ic is a key, whose stage tests cvc-identity-constraint
// clauses 4.2.1 and 4.2.2, and not a unique, whose stage tests clause 4.1, or a
// keyref, whose stage tests clause 4.3.
func isKey(ic xsd.IdentityConstraint) bool {
	return ic.Category() == xsd.IdentityConstraintKey
}

// full reports whether each {fields} member can select a node at t, so that t
// is a member of the qualified node set wherever each does.
func (t uniqueTarget) full() bool {
	return !slices.ContainsFunc(t.fields, func(nodes []uniqueField) bool { return len(nodes) == 0 })
}

// counts reports whether a {fields} member can select two nodes at t, which
// t's source tests (cvc-identity-constraint clause 3).
func (t uniqueTarget) counts() bool {
	return slices.ContainsFunc(t.fields, counted)
}

// counted reports whether a {fields} member can select two nodes of nodes, the
// ones it can select at a uniqueTarget: there are two, or one the steps to
// which repeat.
func counted(nodes []uniqueField) bool {
	return len(nodes) > 1 || len(nodes) == 1 && repeats(nodes[0].steps)
}

// optional reports whether a pointer, a slice or an arm of a sealed interface
// on f's steps, or f's attribute use being optional, lets an element of f's
// uniqueTarget hold no node of f's as xsd_gen.go lays it out, a slice of a
// {min occurs} of 1 among them, so that the source reaching the node reads
// that element's value. uniqueNode is a closed sum, so the assertion is STYLE
// T2's sealed-sum exception.
func (f uniqueField) optional() bool {
	u, isUse := f.node.(useNode)
	return opening(f.steps) >= 0 || isUse && u.use.optional()
}

// nillable reports whether f selects an element of a nillable declaration.
// uniqueNode is a closed sum, so the assertion is STYLE T2's sealed-sum
// exception.
func (f uniqueField) nillable() bool {
	_, isNillable := f.node.(nillableNode)
	return isNillable
}

// wrapped reports whether the value of f's node is reached through an arm of a
// sealed interface, which no expression alone reads: that of its element's
// Nillable, or one f's steps pass. uniqueNode and nodeStep are closed sums, so
// the assertions are STYLE T2's sealed-sum exception.
func (f uniqueField) wrapped() bool {
	u, isUse := f.node.(useNode)
	return f.nillable() || isUse && u.wrap != nil || slices.ContainsFunc(f.steps, func(s nodeStep) bool {
		_, isArm := s.(armStep)
		return isArm
	})
}

// tests reports whether u's stage tests something at t, one of u's targets, so
// that t's source renders a statement: a {fields} member can select two nodes
// there; t is not full, which leaves a key's document undecided; u tests two
// members' key-sequences or holds their set for a keyref; or u is a key and a
// node of t's fields can be absent.
func (t uniqueTarget) tests(u uniqueStage) bool {
	return t.counts() || !t.full() || u.members != nil || isKey(u.ic) && slices.ContainsFunc(slices.Concat(t.fields...), uniqueField.optional)
}

// fieldNode returns each node fx, a compiled {fields} member, can select at t, an element site
// the {selector} selects, in selections' order, each once, with its leaf, nil where it is an
// element of no one leaf type, one of simple content of a union among them, or an attribute whose
// use's mapping is a unionMapping, whose value is of whichever variant's leaf maps it, or a
// list's, whose value is of no leaf type, a node that is an element of simple content being the
// value its value field holds; and the zero Condition, where none is an element site that is
// complex, none an attribute xsiAttributes holds, or xsi:nil at a nillable site, and none an
// attribute of an element site with an {attribute wildcard}. Any other fx is declined on the
// Condition of the first of those it fails, in that order, and codec's runtime path charges each
// as cvc-identity-constraint clause 3 does wherever the document holds it.
func fieldNode(fx icpath.Expr, t elementSite) ([]uniqueField, []*leafStages, fastdecline.Condition) {
	var nodes []uniqueField
	var leaves []*leafStages
	complex, xsi, wildcard := false, false, false
	for _, n := range selections(fx, t) {
		if n.sel.SelectsElement() {
			steps, node := slices.Concat(n.steps, n.site.value), uniqueNode(plainNode{})
			if n.site.nillable != nil {
				steps, node = n.steps, nillableNode{wrap: *n.site.nillable, value: n.site.value}
			}
			nodes = append(nodes, uniqueField{steps: steps, node: node})
			leaves = append(leaves, n.site.leaf)
			complex = complex || n.site.complex
		}
		for j := range n.site.uses {
			if n.sel.SelectsAttribute(n.site.uses[j].name) {
				nodes = append(nodes, uniqueField{steps: n.steps, node: useNode{use: &n.site.uses[j], wrap: n.site.nillable}})
				leaves = append(leaves, n.site.uses[j].leaf())
			}
		}
		xsi = xsi || slices.ContainsFunc(xsiAttributes, n.sel.SelectsAttribute) || n.site.nillable != nil && n.sel.SelectsAttribute(xsiNilAttribute)
		wildcard = wildcard || n.site.wildcard && n.sel.SelectsAttributes()
	}
	switch {
	case complex:
		return nil, nil, fastdecline.UniqueFieldComplex
	case xsi:
		return nil, nil, fastdecline.UniqueFieldXSI
	case wildcard:
		return nil, nil, fastdecline.UniqueFieldWildcard
	}
	return nodes, leaves, 0
}

// source renders u, the i-th of its declaration's stages, as the statements
// uniqueTests' caller runs on root, the variable holding the value of the element
// that declaration governs, once it is read, an element that fails one returning
// undecided: where u's members are not nil, the set uniqueI, a map from the
// key-sequence of each member of the qualified node set found so far, of the Go type
// of u's one memberKey or, of two or more, a struct uniqueIKey of a field per
// {fields} member in order, to true, used for membership alone and never ranged over
// (STYLE D2); then the statements of each target uniqueTarget.tests reports true of,
// in order, as uniqueTarget.source renders them; then those of each of u's keyrefs,
// in order, as keyrefStage.source renders them, once set holds every member's.
func (u uniqueStage) source(i int, root, undecided string) string {
	var b strings.Builder
	set, key := fmt.Sprintf("unique%d", i), ""
	if u.members != nil {
		key = u.members[0].goType()
		clause := "4.1"
		if isKey(u.ic) {
			clause = "4.2.2"
		}
		if len(u.members) > 1 {
			key = set + "Key"
			b.WriteString(indented(commentLines(fmt.Sprintf("%s is a key-sequence of the %s %s, a field per {fields} member.", key, u.ic.Category(), u.ic.Name().String()))))
			fmt.Fprintf(&b, "\ttype %s struct {\n", key)
			for j, m := range u.members {
				fmt.Fprintf(&b, "\t\tm%d %s\n", j, m.goType())
			}
			b.WriteString("\t}\n")
		}
		b.WriteString(indented(commentLines(fmt.Sprintf("%s holds the key-sequence of each member of the qualified node set of the %s %s read so far: a second member of one leaves the document undecided (cvc-identity-constraint clause %s).", set, u.ic.Category(), u.ic.Name().String(), clause))))
		fmt.Fprintf(&b, "\t%s := map[%s]bool{}\n", set, key)
	}
	for _, t := range u.targets {
		if t.tests(u) {
			b.WriteString(t.source(u.ic, u.members, root, set, key, undecided))
		}
	}
	for _, r := range u.keyrefs {
		b.WriteString(r.source(u.members, root, set, key, undecided))
	}
	return b.String()
}

// source renders r, a keyref of the uniqueStage whose set is set, keyed by
// key, of members, as the statements testing each of its targets, reached from
// the variable root, in order, as uniqueTarget.source renders them, an element
// that fails one returning undecided, led by the comment naming set where one of
// them is full, and so reads it.
func (r keyrefStage) source(members []memberKey, root, set, key, undecided string) string {
	var b strings.Builder
	if slices.ContainsFunc(r.targets, uniqueTarget.full) {
		b.WriteString(indented(commentLines(fmt.Sprintf("Each member of the qualified node set of the keyref %s must have a key-sequence %s holds: one of no member of the node table of its {referenced key} leaves the document undecided (cvc-identity-constraint clause 4.3).", r.ic.Name().String(), set))))
	}
	for _, t := range r.targets {
		b.WriteString(t.source(r.ic, members, root, set, key, undecided))
	}
	return b.String()
}

// indented returns lines, each ending in a newline, each indented by a tab.
func indented(lines string) string {
	return "\t" + strings.ReplaceAll(strings.TrimSuffix(lines, "\n"), "\n", "\n\t") + "\n"
}

// source renders the statements testing each element t reaches, a target of
// ic, reached from the variable root, whose set is set, keyed by key, of
// members, as the package doc's paragraph on uniques, keys and
// keyrefs states, t.tests reporting true of it where ic is a unique or a key,
// and t full or t.counts true where it is a keyref. walkSource renders t's
// steps, so a t whose test reads no value of the element binds none. Of a key,
// where t is not full, each element leaves the document undecided, returning
// undecided (cvc-identity-constraint clause 4.2.1). Otherwise, first,
// each {fields} member counted reports true of has its nodes counted, as
// countSource renders it, whether or not another member has one (clause 3),
// and each one wrapped reports true of a node of is read by countSource too;
// that is all of a t not full. Then a node of each member is present where
// countSource's variable for it is true or, read by neither, where an optional
// particle on its steps, or an optional attribute use, holds one: of a key, an
// element with one absent leaves the document undecided (clause 4.2.1), and of
// a unique or a keyref, it is skipped. Where members are not nil, each present
// node's value is rendered as its member's memberKey, the key-sequence it then
// looks up in set: of a unique or a key, an element holding one already
// returning undecided, any other adding it; of a keyref, an element holding
// one set lacks returning them (clause 4.3).
func (t uniqueTarget) source(ic xsd.IdentityConstraint, members []memberKey, root, set, key, undecided string) string {
	punt := indented(commentLines(fmt.Sprintf("An element the key %s selects at which a {fields} member selects no node leaves the document undecided (cvc-identity-constraint clause 4.2.1).", ic.Name().String()))) + "\treturn " + undecided + "\n"
	if !t.full() {
		if isKey(ic) {
			_, open, shut := walkSource(root, t.steps, "t", false)
			return open + punt + shut
		}
		members = nil
	}
	// read is whether a statement below reads the element's value: one keying
	// a member, or one testing for or ranging over a node held by a pointer or
	// a slice.
	read := members != nil || slices.ContainsFunc(t.fields, func(nodes []uniqueField) bool {
		return (counted(nodes) || isKey(ic)) && slices.ContainsFunc(nodes, uniqueField.optional)
	})
	cur, open, shut := walkSource(root, t.steps, "t", read)
	var present, values []string
	counts := ""
	for j, nodes := range t.fields {
		var member memberKey
		if members != nil {
			member = members[j]
		}
		if counted(nodes) || slices.ContainsFunc(nodes, uniqueField.wrapped) {
			count, found := countSource(j, nodes, cur, member, undecided, isKey(ic))
			counts += count
			present = append(present, found)
			values = append(values, fmt.Sprintf("m%d", j))
			continue
		}
		for _, f := range nodes {
			at := cur
			pointed := false
			for _, step := range f.steps {
				s, _ := step.(fieldStep)
				at += "." + s.field
				pointed = s.shape == goshape.Pointer
				if pointed {
					present = append(present, at+" != nil")
				}
			}
			if u, isUse := f.node.(useNode); isUse {
				at += "." + u.use.field
				pointed = u.use.optional()
				if pointed {
					present = append(present, at+" != nil")
				}
			}
			value := at
			if pointed {
				value = "*" + at
			}
			if member != nil {
				values = append(values, member.of(value))
			}
		}
	}
	if t.counts() {
		counts = indented(commentLines(fmt.Sprintf("A second node a {fields} member of the %s %s selects at one element leaves the document undecided (cvc-identity-constraint clause 3).", ic.Category(), ic.Name().String()))) + counts
	}
	test := ""
	if members != nil {
		k := values[0]
		if len(values) > 1 {
			k = key + "{" + strings.Join(values, ", ") + "}"
		}
		test = fmt.Sprintf("\tk := %s\n\tif %s[k] {\n\t\treturn %s\n\t}\n\t%[2]s[k] = true\n", k, set, undecided)
		if ic.Category() == xsd.IdentityConstraintKeyref {
			test = fmt.Sprintf("\tk := %s\n\tif !%s[k] {\n\t\treturn %s\n\t}\n", k, set, undecided)
		}
	}
	switch {
	case len(present) > 0 && isKey(ic):
		guard := fmt.Sprintf("\tif !(%s) {\n%s\t}\n", strings.Join(present, " && "), punt)
		if test != "" && open == "" && counts == "" {
			// A block of its own, so that k is declared once per scope.
			test = "\t{\n" + test + "\t}\n"
		}
		test = guard + test
	case len(present) > 0 && test != "":
		test = fmt.Sprintf("\tif %s {\n%s\t}\n", strings.Join(present, " && "), test)
	case test != "" && open == "" && counts == "":
		// A block of its own, so that k is declared once per scope.
		test = "\t{\n" + test + "\t}\n"
	}
	test = counts + test
	if open == "" && counts != "" {
		// A block of its own, so that each variable counts declares is
		// declared once per scope.
		test = "\t{\n" + test + "\t}\n"
	}
	return open + test + shut
}

// countSource renders the read of nodes, the ones the {fields} member of index
// j can select at the element whose value is cur, and present, the variable
// true where the member's value is read, "" where none is declared: where
// counted reports true of nodes, foundJ, whether one is found so far, a second
// returning undecided (cvc-identity-constraint clause 3); where member is not
// nil, mJ, the value of the one found, rendered as member, which means nothing
// while present is false. present is foundJ, or, where one of nodes is a
// nillableNode and member is not nil, valuedJ, since a nilled one is found and
// has no value. Where member is nil, no node's value is read, so a node of any
// leaf, or of none, is counted; and where moreover nodes are not counted,
// foundJ is declared only where key holds, the identity constraint being a key,
// whose guard reads it. uniqueNode is a sealed sum, so the switch is STYLE T2's
// sealed-sum exception.
func countSource(j int, nodes []uniqueField, cur string, member memberKey, undecided string, key bool) (source, present string) {
	count := counted(nodes)
	if !count && member == nil && !key {
		return "", ""
	}
	found, valued := fmt.Sprintf("found%d", j), fmt.Sprintf("valued%d", j)
	present = found
	if member != nil && slices.ContainsFunc(nodes, uniqueField.nillable) {
		present = valued
	}
	var b strings.Builder
	if count || present == found {
		fmt.Fprintf(&b, "\t%s := false\n", found)
	}
	if present == valued {
		fmt.Fprintf(&b, "\t%s := false\n", valued)
	}
	if member != nil {
		fmt.Fprintf(&b, "\tvar m%d %s\n", j, member.goType())
	}
	// finds is the statements of a node found, and reads those reading its
	// value, an expression.
	var finds string
	if count {
		finds = fmt.Sprintf("\tif %s {\n\t\treturn %s\n\t}\n", found, undecided)
	}
	if count || present == found {
		finds += fmt.Sprintf("\t%s = true\n", found)
	}
	reads := func(value string) string {
		if member == nil {
			return ""
		}
		read := fmt.Sprintf("\tm%d = %s\n", j, member.of(value))
		if present == valued {
			read += fmt.Sprintf("\t%s = true\n", valued)
		}
		return read
	}
	for _, f := range nodes {
		u, isUse := f.node.(useNode)
		value, open, shut := walkSource(cur, f.steps, "f", member != nil || isUse && u.use.optional())
		b.WriteString(open)
		switch node := f.node.(type) {
		case plainNode:
			b.WriteString(finds + reads(value))
		case nillableNode:
			b.WriteString(finds)
			if member != nil {
				at, _, _ := walkSource("c."+contentField, node.value, "", true)
				fmt.Fprintf(&b, "\tif c, ok := %s.(%s); ok {\n%s\t}\n", value, node.wrap.contentArm(), reads(at))
			}
		case useNode:
			b.WriteString(node.source(value, finds, reads, member != nil))
		}
		b.WriteString(shut)
	}
	return b.String(), present
}

// source renders the statements reading u's attribute off the value of its
// element: finds and then reads of the attribute's value, where the element
// carries it, read whether reads reads it. Of an element of a nillable
// declaration they run on whichever arm holds, each arm's field being of u's
// name, once where u is not optional and read is false, no arm then being read.
func (u useNode) source(value, finds string, reads func(string) string, read bool) string {
	at := func(field string) string {
		if !u.use.optional() {
			return finds + reads(field)
		}
		return fmt.Sprintf("\tif %s != nil {\n%s\t}\n", field, finds+reads("*"+field))
	}
	if u.wrap == nil || !u.use.optional() && !read {
		return at(value + "." + u.use.field)
	}
	return fmt.Sprintf("\tswitch e := %s.(type) {\n\tcase %s:\n%s\tcase %s:\n%s\t}\n", value, u.wrap.contentArm(), at("e."+contentField+"."+u.use.field), u.wrap.nilledArm(), at("e."+attributesField+"."+u.use.field))
}

// isFixed reports whether decl has a {value constraint} of {variety} fixed.
func isFixed(decl xsd.ElementDeclaration) bool {
	vc, constrained := decl.ValueConstraint()
	return constrained && vc.Kind() == xsd.ValueFixed
}

// whenEmptyOf returns the whenEmpty of decl, whose governing type, its {simple
// type definition} or its {item type definition} m maps: the character
// content an element of decl that is not nilled and holds no element and no
// character is mapped as, the {lexical form} of decl's {value constraint},
// default or fixed (cvc-elt clause 5.1), and "" where it has none, the content
// itself; and the zero Condition. A constrained decl of a scoped m, a leaf over
// xs:QName or xs:NOTATION or a union item with such a basic member, is declined
// on ConstraintScoped, since that form resolves under the schema document's
// bindings (Datatypes §3.3.18) and a decode function reads the element's.
func whenEmptyOf(decl xsd.ElementDeclaration, m lexicalMapping) (string, fastdecline.Condition) {
	vc, constrained := decl.ValueConstraint()
	if constrained && m.scoped() {
		return "", fastdecline.ConstraintScoped
	}
	return vc.LexicalForm(), 0
}

// constrainedLeaf returns constrainedValue's answer of ls, what atomicLeaf gives
// the governing type of decl.
func (e *emitter) constrainedLeaf(decl xsd.ElementDeclaration, ls leafStages, b value.Backend) (leafStages, string, fastdecline.Condition, error) {
	v, when, c, err := e.constrainedValue(decl, atomicValue{ls}, b)
	if err != nil || c != 0 {
		return leafStages{}, "", c, err
	}
	return *atomicOf(v), when, 0, nil
}

// constrainedList is constrainedLeaf of l, what listLeafOf gives the governing
// type of decl. leafValue is a closed sum, so the assertion is STYLE T2's
// sealed-sum exception.
func (e *emitter) constrainedList(decl xsd.ElementDeclaration, l listLeaf, b value.Backend) (listLeaf, string, fastdecline.Condition, error) {
	v, when, c, err := e.constrainedValue(decl, listValue{l}, b)
	held, _ := v.(listValue)
	return held.listLeaf, when, c, err
}

// constrainedValue returns v, what leafValueOf gives the governing type of decl
// or its {simple type definition}, as the content of an element of decl is
// mapped, with fixedLeaf's stage under b where decl's {value constraint} is
// fixed (cvc-elt clause 5.2.2.2.2), decl's whenEmpty, which that stage holds to
// the {value} as it does any other content, and the zero Condition; and
// whenEmptyOf's Condition or fixedLeaf's where either declines decl. Its error
// is fixedLeaf's.
func (e *emitter) constrainedValue(decl xsd.ElementDeclaration, v leafValue, b value.Backend) (leafValue, string, fastdecline.Condition, error) {
	when, c := whenEmptyOf(decl, v)
	if c != 0 || !isFixed(decl) {
		return v, when, c, nil
	}
	vc, _ := decl.ValueConstraint()
	v, c, err := e.fixedLeaf(v, vc, elementOwner, b)
	return v, when, c, err
}

// constrainedUnion returns u, what unionLeafOf gives the governing type of decl
// or its {simple type definition}, as the content of an element of decl is
// mapped, by unionConstrainedBy under b where decl has a {value constraint}
// (cvc-elt clause 5.2.2.2.2), decl's whenEmpty, that constraint's {lexical
// form}, default or fixed (clause 5.1), or "" where it has none, and the zero
// Condition; and unionConstrainedBy's Condition where it declines decl. Its
// error is unionConstrainedBy's.
func (e *emitter) constrainedUnion(decl xsd.ElementDeclaration, u unionLeaf, b value.Backend) (unionLeaf, string, fastdecline.Condition, error) {
	vc, constrained := decl.ValueConstraint()
	if !constrained {
		return u, "", 0, nil
	}
	u, c, err := e.unionConstrainedBy(u, vc, elementOwner, b)
	return u, vc.LexicalForm(), c, err
}

// anyTypeConstraint returns the zero Condition for a decl of xs:anyType itself
// whose elements rawContent holds as codec.Decode does: one of no {value
// constraint} or of a default, which supplies its raw content nothing. It
// declines a fixed one on ConstraintFixedAnyType, since rawContent tests no
// ·initial value· (cvc-elt clause 5.2.2.2.1).
func anyTypeConstraint(decl xsd.ElementDeclaration) fastdecline.Condition {
	if isFixed(decl) {
		return fastdecline.ConstraintFixedAnyType
	}
	return 0
}

// mixedConstraint returns the zero Condition for a decl whose governing type is
// t, but one of mixed content decl gives a fixed {value constraint}, which it
// declines on ConstraintFixedMixed, since no decode function of mixed content
// compares its element's ·initial value· with the {lexical form} or refuses its
// children (cvc-elt clauses 5.2.2.1 and 5.2.2.2.1). A default supplies an empty
// element's Text nothing (sic-eltType), so it declines none.
func mixedConstraint(decl xsd.ElementDeclaration, t xsd.ComplexType) fastdecline.Condition {
	if isFixed(decl) && goshape.Mixed(t) {
		return fastdecline.ConstraintFixedMixed
	}
	return 0
}

// simpleRootOf returns the simpleRoot of st, the governing type of the
// top-level element declaration decl, whose type the walk named name, where
// atomicLeaf admits st and constrainedLeaf decl under b, whatever st's identity
// role: fastFunction declines a role the package doc's "# The Emitter seam"
// declines at a document element, and matchContentOf one it declines for a
// wildcard's match. Its header names decl and its Loc, rendered against e.base,
// and st, and states the stages of st's chain as chainSteps does.
func (e *emitter) simpleRootOf(decl xsd.ElementDeclaration, st *xsd.SimpleType, b value.Backend, name string) (simpleRoot, fastdecline.Condition, error) {
	ls, c, err := e.atomicLeaf(st, b)
	if err != nil || c != 0 {
		return simpleRoot{}, c, err
	}
	ls, when, c, err := e.constrainedLeaf(decl, ls, b)
	if err != nil || c != 0 {
		return simpleRoot{}, c, err
	}
	header := fmt.Sprintf("// decode%s is generated from element %s declared at %s.\n%s", name, decl.Name().String(), headerLoc(e.base, decl.Loc()), commentLines("It "+chainSteps(ls, "a lexical of "+typeName(st), "a "+name)+"."))
	return simpleRoot{header: header, leafStages: ls, whenEmpty: when}, 0, nil
}

// atomicLeaf returns the leaf of the simple type st and the stages chained
// around it, where the package doc's "# The Emitter seam" admits st. A special
// type, known by identity (xsd.SimpleType.IsSpecial) ahead of its {variety},
// it admits whatever b maps: its leaf is specialFunction, for string, and its
// chain, a stringStages of whiteSpace preserve, has no stage, so it maps a
// lexical to itself, as codec does. Any other st it admits where its governing
// mapping under b carries an Emitter, its Go type passes fastTarget, its
// facets pass facetStages, and the Emitter passes emittedLeaf. It reads st's
// {variety} (Structures §3.16.1) before value.GoverningMapping, and both
// before goshape.AtomicType, which errs on an ungoverned st: a union
// declines on AtomicUnion, a list is an internal error, since each caller
// gives one to listLeafOf, and an atomic st whose chain GoverningMapping
// answers ok false for declines on AtomicUnmappedChain. {variety} is a
// closed sum, so the switch on it is STYLE T2's sealed-sum exception. It
// admits a type of a datatype struct the walk claimed no name for as any
// other, since the walk need not reach a top-level attribute declaration's
// type: fieldType, which only a field's caller asks, fails on it.
func (e *emitter) atomicLeaf(st *xsd.SimpleType, b value.Backend) (leafStages, fastdecline.Condition, error) {
	if st.IsSpecial() {
		return leafStages{simple: st, leaf: leaf{function: specialFunction, target: reflect.TypeFor[string]()}, stages: stringStages{whiteSpace: preserveWS}}, 0, nil
	}
	variety, err := st.Variety(e.schema)
	if err != nil {
		return leafStages{}, 0, err
	}
	switch variety.(type) {
	case xsd.Union:
		return leafStages{}, fastdecline.AtomicUnion, nil
	case xsd.List:
		return leafStages{}, 0, fmt.Errorf("simple type %s at %s: a list, which each caller of atomicLeaf gives to listLeafOf", typeName(st), st.Loc())
	}
	m, governed, err := value.GoverningMapping(b, e.schema, st)
	if err != nil {
		return leafStages{}, 0, err
	}
	if !governed {
		return leafStages{}, fastdecline.AtomicUnmappedChain, nil
	}
	if m.Emitter == nil {
		return leafStages{}, fastdecline.AtomicNoEmitter, nil
	}
	a, atomic, err := goshape.AtomicType(e.schema, st)
	if err != nil {
		return leafStages{}, 0, err
	}
	if !atomic {
		return leafStages{}, fastdecline.AtomicNotAtomic, nil
	}
	target, c := fastTarget(a)
	if c != 0 {
		return leafStages{}, c, nil
	}
	stages, patterns, c, err := facetStages(e.schema, b, st, a)
	if err != nil || c != 0 {
		return leafStages{}, c, err
	}
	l, c := emittedLeaf(m.Emitter, target, e.admission.withheld)
	if c != 0 {
		return leafStages{}, c, nil
	}
	return leafStages{simple: st, leaf: l, patterns: patterns, stages: stages}, 0, nil
}

// fieldType returns the Go source of the type a field of a struct of
// xsd_gen.go holds a value of ls's simple type as: the name the walk claimed
// for the datatype struct ls's result is, PrecisionDecimal's for
// goshape.PrecisionDecimalTarget's, and goSource's spelling of any other
// result. It is an internal error where the walk claimed no name for that
// struct, since the walk claims one for every datatype struct a field holds.
// ls is one atomicLeaf gives.
func (e *emitter) fieldType(ls leafStages) (string, error) {
	result := ls.result()
	datatype, isStruct := datatypeOf(result)
	if !isStruct {
		return goSource(result), nil
	}
	name, claimed := e.datatypes[datatype]
	if result == goshape.PrecisionDecimalTarget() {
		name, claimed = e.precisionDecimal.wrapper, e.precisionDecimal.wrapper != ""
	}
	if !claimed {
		return "", fmt.Errorf("simple type %s at %s: the walk claimed no name for the datatype struct of %s", typeName(ls.simple), ls.simple.Loc(), datatype.Display())
	}
	return name, nil
}

// valueType returns the Go source of the type a field of a struct of
// xsd_gen.go holds a value of v's type as: fieldType's of an atomicValue, and,
// of a listValue, a slice of fieldType's of an atomicValue item or of a
// unionMapping item's iface, as "# Simple types" states of a list. leafValue and
// listItem are closed sums, so the assertions are STYLE T2's sealed-sum
// exception.
func (e *emitter) valueType(v leafValue) (string, error) {
	l, isList := v.(listValue)
	if !isList {
		return e.fieldType(*atomicOf(v))
	}
	var item string
	var err error
	switch i := l.item.(type) {
	case atomicValue:
		item, err = e.fieldType(i.leafStages)
	case unionMapping:
		item = i.iface
	}
	return "[]" + item, err
}

// listRootOf returns the listRoot of st, a simple type of {variety} list
// governing the top-level element declaration decl, whose type the walk named
// name, where listLeafOf admits st under b, whatever the identity role of its
// item, which fastFunction and matchContentOf test, and constrainedList decl;
// any other is declined on the Condition of the first that declines it. Its
// header names decl and its Loc, rendered against e.base, and st, and states
// the steps listLeaf.steps gives.
func (e *emitter) listRootOf(decl xsd.ElementDeclaration, st *xsd.SimpleType, b value.Backend, name string) (listRoot, fastdecline.Condition, error) {
	l, c, err := e.listLeafOf(st, b)
	if err != nil || c != 0 {
		return listRoot{}, c, err
	}
	l, when, c, err := e.constrainedList(decl, l, b)
	if err != nil || c != 0 {
		return listRoot{}, c, err
	}
	header := fmt.Sprintf("// decode%s is generated from element %s declared at %s.\n%s", name, decl.Name().String(), headerLoc(e.base, decl.Loc()), commentLines("It "+l.steps("a lexical of "+typeName(st), "a "+name)+"."))
	return listRoot{header: header, listLeaf: l, whenEmpty: when}, 0, nil
}

// listLeafOf returns the listLeaf of st, a simple type of {variety} list, and
// the zero Condition, where the package doc's "# The Emitter seam" admits st:
// its {item type definition} is a union unionLeafOf admits under b or any other
// type memberLeaf does, whatever the identity roles of either; patternOf compiles
// each of its pattern facets, lengthLimitOf reads each of its length, minLength
// and maxLength facets, and listStageOf folds each member of its enumeration
// facet, or, of an atomicValue that is scoped, over xs:QName or xs:NOTATION,
// nameListEnumerationOf resolves each; a whiteSpace facet must be collapse, and
// any other facet kind declines st. {variety} and listItem are closed sums, so
// the assertions are STYLE T2's sealed-sum exception. Its error is unionLeafOf's
// among those of the functions it calls.
func (e *emitter) listLeafOf(st *xsd.SimpleType, b value.Backend) (listLeaf, fastdecline.Condition, error) {
	item, err := st.Item(e.schema)
	if err != nil {
		return listLeaf{}, 0, err
	}
	variety, err := item.Variety(e.schema)
	if err != nil {
		return listLeaf{}, 0, err
	}
	var mapped listItem
	if _, isUnion := variety.(xsd.Union); isUnion {
		u, c, err := e.unionLeafOf(item, b)
		if err != nil || c != 0 {
			return listLeaf{}, c, err
		}
		mapped = unionMapping{u}
	}
	if mapped == nil {
		ls, c, err := e.memberLeaf(item, b)
		if err != nil || c != 0 {
			return listLeaf{}, c, err
		}
		mapped = atomicValue{ls}
	}
	eff, err := st.EffectiveFacets(e.schema)
	if err != nil {
		return listLeaf{}, 0, err
	}
	var checks []listCheck
	var patterns []*regexp.Regexp
	for _, ef := range eff {
		values := ef.Facet().Values()
		switch ef.Facet().Kind() {
		case xsd.FacetWhiteSpace:
			if !slices.Equal(values, []string{"collapse"}) {
				return listLeaf{}, fastdecline.ListWhiteSpace, nil
			}
		case xsd.FacetPattern:
			re, c := patternOf(values)
			if c != 0 {
				return listLeaf{}, c, nil
			}
			patterns = append(patterns, re)
		case xsd.FacetLength, xsd.FacetMinLength, xsd.FacetMaxLength:
			limit, c := lengthLimitOf(ef.Facet())
			if c != 0 {
				return listLeaf{}, c, nil
			}
			checks = append(checks, countStage{limit})
		case xsd.FacetEnumeration:
			// A scoped atomic item's members are expanded names, which no
			// canonical form listStageOf folds spells.
			if atomic, isAtomic := mapped.(atomicValue); isAtomic && atomic.scoped() {
				names, c, err := e.nameListEnumerationOf(st, item, ef.Facet(), b)
				if err != nil || c != 0 {
					return listLeaf{}, c, err
				}
				checks = append(checks, names)
				continue
			}
			members, _ := ef.Facet().EnumerationMembers()
			lexicals := make([]string, len(members))
			for i, m := range members {
				lexicals[i] = m.Lexical()
			}
			enum, c, err := e.listStageOf(st, mapped, lexicals, enumerationCharge{}, b)
			if err != nil || c != 0 {
				return listLeaf{}, c, err
			}
			checks = append(checks, enum)
		default:
			return listLeaf{}, fastdecline.ListFacet, nil
		}
	}
	return listLeaf{simple: st, item: mapped, checks: checks, patterns: patterns}, 0, nil
}

// unionRootOf returns the unionRoot of st, a simple type of {variety} union
// governing the top-level element declaration decl, whose type the walk named
// name, where unionLeafOf admits st under b, whatever the identity role of its
// variants, which fastFunction tests, and constrainedUnion decl; any other is
// declined on the Condition of the first that declines it. Its header names
// decl and its Loc, rendered against e.base, and states the steps
// unionLeaf.steps gives for name.
func (e *emitter) unionRootOf(decl xsd.ElementDeclaration, st *xsd.SimpleType, b value.Backend, name string) (unionRoot, fastdecline.Condition, error) {
	u, c, err := e.unionLeafOf(st, b)
	if err != nil || c != 0 {
		return unionRoot{}, c, err
	}
	u, when, c, err := e.constrainedUnion(decl, u, b)
	if err != nil || c != 0 {
		return unionRoot{}, c, err
	}
	header := fmt.Sprintf("// decode%s is generated from element %s declared at %s.\n%s", name, decl.Name().String(), headerLoc(e.base, decl.Loc()), commentLines("It "+u.steps(name)+"."))
	return unionRoot{header: header, unionLeaf: u, whenEmpty: when}, 0, nil
}

// errUnionUnclaimed is what unionLeafOf's error wraps for a union e.unions holds
// no names for. It is a fault of the walk's wherever the union is the type of a
// declaration the walk reaches, and attributeMatchOf alone, whose top-level
// attribute declaration the walk need not reach, reads it, as no match.
var errUnionUnclaimed = errors.New("the walk claimed no variant names for the union")

// unionLeafOf returns the unionLeaf of st, a simple type of {variety} union,
// where the package doc's "# The Emitter seam" admits st: it has a basic
// member, by goshape.BasicMembers' walk, the one unionType names the variants
// by; facetedMember finds no facet on a union among its {member type
// definitions}, whose stages that walk does not keep; no basic member is a
// list, and atomicLeaf admits each under b, whatever its identity role, a
// scoped one, over xs:QName or xs:NOTATION, among them, a member atomicLeaf
// declines declining st on atomicLeaf's Condition; patternOf compiles each of
// its pattern facets; unionEnumerationOf folds its enumeration facet; and any
// other facet kind, an assertion among them, declines st. Its iface and each
// variant's name are the ones unionType stored in e.unions, whose miss is an
// error wrapping errUnionUnclaimed, since the walk names every union type a
// declaration it reaches has.
func (e *emitter) unionLeafOf(st *xsd.SimpleType, b value.Backend) (unionLeaf, fastdecline.Condition, error) {
	members, err := goshape.BasicMembers(e.schema, st)
	if err != nil {
		return unionLeaf{}, 0, err
	}
	if len(members) == 0 {
		return unionLeaf{}, fastdecline.UnionNoMember, nil
	}
	faceted, err := facetedMember(e.schema, st)
	if err != nil {
		return unionLeaf{}, 0, err
	}
	if faceted {
		return unionLeaf{}, fastdecline.UnionMemberFacets, nil
	}
	names, claimed := e.unions[st]
	if !claimed {
		return unionLeaf{}, 0, fmt.Errorf("simple type %s at %s: %w", typeName(st), st.Loc(), errUnionUnclaimed)
	}
	u := unionLeaf{typ: typeName(st), iface: names.iface}
	for i, m := range members {
		variety, err := m.Variety(e.schema)
		if err != nil {
			return unionLeaf{}, 0, err
		}
		// {variety} is a closed sum, so the assertion is STYLE T2's sealed-sum
		// exception.
		if _, isList := variety.(xsd.List); isList {
			return unionLeaf{}, fastdecline.UnionListMember, nil
		}
		ls, c, err := e.atomicLeaf(m, b)
		if err != nil || c != 0 {
			return unionLeaf{}, c, err
		}
		u.variants = append(u.variants, unionVariant{name: names.variants[i], leafStages: ls})
	}
	eff, err := st.EffectiveFacets(e.schema)
	if err != nil {
		return unionLeaf{}, 0, err
	}
	for _, ef := range eff {
		switch ef.Facet().Kind() {
		case xsd.FacetPattern:
			re, c := patternOf(ef.Facet().Values())
			if c != 0 {
				return unionLeaf{}, c, nil
			}
			u.patterns = append(u.patterns, re)
		case xsd.FacetEnumeration:
			forms, c, err := e.unionEnumerationOf(u.variants, ef.Facet(), b)
			if err != nil || c != 0 {
				return unionLeaf{}, c, err
			}
			for i := range u.variants {
				u.variants[i].members = forms[i]
			}
		default:
			return unionLeaf{}, fastdecline.UnionFacet, nil
		}
	}
	return u, 0, nil
}

// facetedMember reports whether a union among the {member type definitions}
// of st, a union type, or among theirs at any depth, has a facet in its
// {facets}, a pattern or an enumeration a restriction of a union declares
// (cos-applicable-facets), which that member's own dispatch tests (Datatypes
// §4.1.4 clause 2.3) and goshape.BasicMembers' walk, replacing the member by
// its basic members, does not keep. The walk carries no cycle guard (STYLE
// D4): no union reaches itself through its members (cos-st-restricts clause
// 3.3). {variety} is a closed sum, so the assertion is STYLE T2's sealed-sum
// exception.
func facetedMember(schema *xsd.Schema, st *xsd.SimpleType) (bool, error) {
	members, err := st.Members(schema)
	if err != nil {
		return false, err
	}
	for _, m := range members {
		variety, err := m.Variety(schema)
		if err != nil {
			return false, err
		}
		if _, isUnion := variety.(xsd.Union); !isUnion {
			continue
		}
		eff, err := m.EffectiveFacets(schema)
		if err != nil {
			return false, err
		}
		if len(eff) > 0 {
			return true, nil
		}
		faceted, err := facetedMember(schema, m)
		if err != nil || faceted {
			return faceted, err
		}
	}
	return false, nil
}

// unionEnumerationOf returns the members of f, the enumeration facet in the
// {facets} of a union type whose variants are variants, as each variant's
// enumeration stage compares with them: forms[i] the canonical forms, in
// {value} order, foldUnionValue folds the members to that variant i holds, so
// that a value of variant i matches a member read in its own ·primitive· value
// space as codec's runtime path reads both (Datatypes §2.2.1, §2.2.2,
// §4.3.5.4). Its Condition, the zero one where it folds every member, is the
// first failing test's where f has no member, which no schema document yields,
// where a variant's chain has no enumeration stage, as over bool, xs:QName or
// xs:NOTATION, or where foldUnionValue declines a member: that declines the
// fast function, never fails Generate, since codec.Decode, not Generate,
// answers for the type. Its error is enumerationForms' or foldUnionValue's.
func (e *emitter) unionEnumerationOf(variants []unionVariant, f xsd.Facet, b value.Backend) ([][]string, fastdecline.Condition, error) {
	enumerated, _ := f.EnumerationMembers()
	if len(enumerated) == 0 {
		return nil, fastdecline.UnionEnumEmpty, nil
	}
	admits := make([]func(form string) fastdecline.Condition, len(variants))
	for i, v := range variants {
		var ok bool
		var err error
		admits[i], ok, err = e.enumerationForms(v.leafStages, b)
		if err != nil {
			return nil, 0, err
		}
		if !ok {
			return nil, fastdecline.UnionEnumVariant, nil
		}
	}
	admitted := func(i int, form string) (fastdecline.Condition, error) { return admits[i](form), nil }
	forms := make([][]string, len(variants))
	for _, em := range enumerated {
		folded, c, err := e.foldUnionValue(variants, admitted, em.Lexical(), b)
		if err != nil || c != 0 {
			return nil, c, err
		}
		for i, held := range folded.holds {
			if held {
				forms[i] = append(forms[i], folded.form)
			}
		}
	}
	return forms, 0, nil
}

// activeVariant returns the index in variants, a union's or its first ones, in
// order, of the first that accepts lexical, the ·active basic member·'s
// (Datatypes §2.4.1.3), as value.NewValueSpace(b)'s ValidDefault decides each,
// and -1 where none does. decided is false, and the index -1, where a variant
// ahead of any that accepts it leaves it undecided: ValidDefault is given no
// namespace bindings, so a scoped variant leaves every lexical so.
func (e *emitter) activeVariant(variants []unionVariant, lexical string, b value.Backend) (active int, decided bool) {
	space := value.NewValueSpace(b)
	for i, v := range variants {
		cause, decided := space.ValidDefault(e.schema, v.simple, xsd.NewValueConstraint(xsd.ValueFixed, lexical, nil, nil))
		if !decided {
			return -1, false
		}
		if cause == nil {
			return i, true
		}
	}
	return -1, true
}

// foldUnionValue folds lexical, a member of the enumeration facet of a union
// type whose variants are variants or the {lexical form} of a fixed {value
// constraint} over one, or an item of either of a list's, a variant holding its
// form where the variant's ·primitive· is that of the ·active basic member· of
// lexical. lexical is read as the package doc's "# The Emitter seam" states,
// its active basic member activeVariant's, its whiteSpace normalized by
// value.ApplyWhiteSpace and that member's {primitive type definition}'s mapping
// taken from b; and admits, enumerationForms' or fixedForms' test of the variant
// i, admits the form for each variant i that holds it, and is asked of no other.
// Its Condition, the zero one where it folds lexical, is the first failing
// test's where lexical's validity is undecided or no member accepts it, where
// its primitive has no mapping or that mapping no Canonical, where that mapping
// refuses it or its Canonical refuses its value, or where a variant that holds
// the form does not admit it. Its error is a fault reading a member, or admits'.
func (e *emitter) foldUnionValue(variants []unionVariant, admits func(i int, form string) (fastdecline.Condition, error), lexical string, b value.Backend) (foldedUnionValue, fastdecline.Condition, error) {
	active, decided := e.activeVariant(variants, lexical, b)
	if !decided {
		return foldedUnionValue{}, fastdecline.UnionValueUndecided, nil
	}
	if active < 0 {
		return foldedUnionValue{}, fastdecline.UnionValueInvalid, nil
	}
	normalized, err := value.ApplyWhiteSpace(e.schema, variants[active].simple, lexical)
	if err != nil {
		return foldedUnionValue{}, 0, err
	}
	primitive, err := variants[active].simple.Primitive(e.schema)
	if err != nil {
		return foldedUnionValue{}, 0, err
	}
	m, ok := b.Mapping(primitive.Name())
	if !ok {
		return foldedUnionValue{}, fastdecline.UnionValueNoMapping, nil
	}
	if m.Canonical == nil {
		return foldedUnionValue{}, fastdecline.UnionValueNoCanonical, nil
	}
	v, err := m.Parse(normalized, nil)
	if err != nil {
		//nolint:nilerr // a value its primitive's mapping refuses declines the fast function: the runtime path still decides the type.
		return foldedUnionValue{}, fastdecline.UnionValueUnparsed, nil
	}
	form, err := m.Canonical(v)
	if err != nil {
		//nolint:nilerr // a value of no canonical form a stage compares with declines the fast function: the runtime path still decides the type.
		return foldedUnionValue{}, fastdecline.UnionValueCanonicalRefused, nil
	}
	holds := make([]bool, len(variants))
	for i, v := range variants {
		p, err := v.simple.Primitive(e.schema)
		if err != nil {
			return foldedUnionValue{}, 0, err
		}
		holds[i] = p == primitive
		if !holds[i] {
			continue
		}
		c, err := admits(i, form)
		if err != nil {
			return foldedUnionValue{}, 0, err
		}
		if c != 0 {
			return foldedUnionValue{}, fastdecline.UnionValueForm, nil
		}
	}
	return foldedUnionValue{form: form, holds: holds}, 0, nil
}

// unionConstrainedBy returns u, unionLeafOf's, as it maps a value under vc, the
// {value constraint} of owner, and the zero Condition: u itself under a default,
// and, under a fixed one, u with the fixed that holds a value to it, folded by
// foldUnionValue. It declines on UnionValueScoped, ahead of either, where u is
// scoped and activeVariant, given the variants ahead of the first scoped one,
// answers -1 for vc's {lexical form}, whether each rejects that form or one is
// undecided ahead of any that accepts it. A scoped variant reads the form under
// the schema document's bindings, and a decode function, mapping it for an empty
// element or an absent attribute, under the element's (Datatypes §3.3.18). Past
// that test neither the form nor a fixed {value} is a scoped variant's. It
// declines a fixed vc on foldUnionValue's Condition too. Its error is
// fixedForms' or foldUnionValue's.
func (e *emitter) unionConstrainedBy(u unionLeaf, vc xsd.ValueConstraint, owner constraintOwner, b value.Backend) (unionLeaf, fastdecline.Condition, error) {
	if first := slices.IndexFunc(u.variants, func(v unionVariant) bool { return v.leaf.scoped() }); first >= 0 {
		if active, _ := e.activeVariant(u.variants[:first], vc.LexicalForm(), b); active < 0 {
			return unionLeaf{}, fastdecline.UnionValueScoped, nil
		}
	}
	if vc.Kind() != xsd.ValueFixed {
		return u, 0, nil
	}
	folded, c, err := e.foldUnionValue(u.variants, e.fixedFormsOf(u.variants, b), vc.LexicalForm(), b)
	if err != nil || c != 0 {
		return unionLeaf{}, c, err
	}
	u.fixed = &unionFixed{value: fixedValue{canonical: folded.form, owner: owner}, holds: folded.holds}
	return u, 0, nil
}

// fixedFormsOf returns the test foldUnionValue asks of a value a stage of
// fixedForms compares: fixedForms' of the i-th of variants under b, whose error is
// its own. fixedForms has no test for a scoped variant, which foldUnionValue never
// asks of one, no lexical folded having one's ·primitive· (unionConstrainedBy,
// listStageOf).
func (e *emitter) fixedFormsOf(variants []unionVariant, b value.Backend) func(i int, form string) (fastdecline.Condition, error) {
	return func(i int, form string) (fastdecline.Condition, error) {
		admits, err := e.fixedForms(variants[i].leafStages, b)
		if err != nil {
			return 0, err
		}
		return admits(form), nil
	}
}

// fixedForms returns the test that the stage withFixed gives ls, an
// atomicLeaf's neither scoped nor of a special type, can hold a canonical form:
// memberForm's over bool, and enumerationForms' otherwise. Its error is
// enumerationForms', or a contradiction naming ls's simple type:
// enumerationForms giving no test for a target other than bool.
func (e *emitter) fixedForms(ls leafStages, b value.Backend) (admits func(form string) fastdecline.Condition, err error) {
	if target := ls.leaf.target; target == reflect.TypeFor[bool]() {
		return func(form string) fastdecline.Condition { return memberForm(target, form, nil) }, nil
	}
	admits, ok, err := e.enumerationForms(ls, b)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("simple type %s at %s: enumerationForms gives no test for a fixed {value constraint} over a target other than bool", typeName(ls.simple), ls.simple.Loc())
	}
	return admits, nil
}

// enumerationForms returns the test that an enumeration stage of the type
// withEnumeration gives ls, an atomicLeaf's, can hold a canonical
// form, ok true: canonicalIntegerForm for integer stages, canonicalDecimalForm
// for decimal stages, anyForm for string stages, and, for a stage that maps
// its forms through the Emitter's function, parsedBy's test of the
// governing mapping of ls's simple type under b; and ok false where it gives
// ls none. Its error is a fault resolving that mapping. chainStages is a
// closed sum, so the switch is STYLE T2's sealed-sum exception.
func (e *emitter) enumerationForms(ls leafStages, b value.Backend) (admits func(form string) fastdecline.Condition, ok bool, err error) {
	chain, ok := enumerationChain(ls, nil)
	if !ok {
		return nil, false, nil
	}
	switch chain.stages.(type) {
	case integerStages:
		return canonicalIntegerForm, true, nil
	case decimalStages:
		return canonicalDecimalForm, true, nil
	case stringStages:
		return anyForm, true, nil
	}
	governing, _, err := value.GoverningMapping(b, e.schema, ls.simple)
	if err != nil {
		return nil, false, err
	}
	return parsedBy(governing), true, nil
}

// fixedLeaf returns v, what leafValueOf gives the {type definition} of an
// attribute or an element declaration, or the {simple type definition} of an
// element declaration's simple content, with a last stage holding a value to vc,
// the fixed {value constraint} of owner, that declaration or a use of it:
// fixedChain's of an atomicValue and fixedList's of a listValue, whose Condition
// and error are its own. A scoped v never reaches it: each caller refuses one
// first. leafValue is a closed sum, so the assertion is STYLE T2's sealed-sum
// exception.
func (e *emitter) fixedLeaf(v leafValue, vc xsd.ValueConstraint, owner constraintOwner, b value.Backend) (leafValue, fastdecline.Condition, error) {
	if l, isList := v.(listValue); isList {
		held, c, err := e.fixedList(l.listLeaf, vc, owner, b)
		return listValue{held}, c, err
	}
	ls, c, err := e.fixedChain(*atomicOf(v), vc, owner, b)
	return atomicValue{ls}, c, err
}

// fixedList returns l with one check after every check it has, listStageOf's of
// vc, the fixed {value constraint} of owner, over l's type, which fixedValid finds
// vc's {value} valid against, and the zero Condition. It declines on fixedValid's
// Condition or listStageOf's, whose error is its own.
func (e *emitter) fixedList(l listLeaf, vc xsd.ValueConstraint, owner constraintOwner, b value.Backend) (listLeaf, fastdecline.Condition, error) {
	if c := e.fixedValid(l.simple, vc, b); c != 0 {
		return listLeaf{}, c, nil
	}
	check, c, err := e.listStageOf(l.simple, l.item, []string{vc.LexicalForm()}, owner, b)
	if err != nil || c != 0 {
		return listLeaf{}, c, err
	}
	l.checks = append(slices.Clip(l.checks), check)
	return l, 0, nil
}

// fixedValid returns the zero Condition where value.NewValueSpace(b)'s
// ValidDefault decides vc's {value} valid against st, its type, and FixedUndecided
// or FixedInvalid where it does not: the runtime path still decides the value.
func (e *emitter) fixedValid(st *xsd.SimpleType, vc xsd.ValueConstraint, b value.Backend) fastdecline.Condition {
	cause, decided := value.NewValueSpace(b).ValidDefault(e.schema, st, vc)
	if !decided {
		return fastdecline.FixedUndecided
	}
	return unless(cause == nil, fastdecline.FixedInvalid)
}

// fixedChain returns ls, what atomicLeaf gives the {type definition} of an
// attribute or an element declaration, or the {simple type definition} of an
// element declaration's simple content, st below, with a last stage holding a
// value to vc, the fixed {value constraint} of owner, that declaration or a use
// of it, and the zero Condition. A special st, known by identity ahead of the
// rest, gets a fixedLiteral of vc's {lexical form}: ValidDefault leaves every
// {value} of one undecided. Any other st gets a fixedValue, withFixed's: vc's
// lexical decided valid against st by fixedValid, normalized by
// value.ApplyWhiteSpace for st, mapped by st's governing mapping under b, as
// codec's runtime path maps both sides of the comparison
// (value.ConstraintMatches), and folded by its Canonical to a form fixedForms
// admits. Its Condition is that of the first of those that fails. A scoped ls
// never reaches it: each caller refuses one first. Its error is a fault
// resolving st, or a contradiction naming it: fixedForms', withEnumeration
// giving no stage to a special st's string chain, or withFixed to a chain
// fixedForms gave a test for.
func (e *emitter) fixedChain(ls leafStages, vc xsd.ValueConstraint, owner constraintOwner, b value.Backend) (leafStages, fastdecline.Condition, error) {
	if ls.simple.IsSpecial() {
		chain, ok := withEnumeration(ls, fixedLiteral{lexical: vc.LexicalForm(), owner: owner})
		if !ok {
			return leafStages{}, 0, fmt.Errorf("simple type %s at %s: withEnumeration gives the string chain of a special type no stage", typeName(ls.simple), ls.simple.Loc())
		}
		return chain, 0, nil
	}
	admits, err := e.fixedForms(ls, b)
	if err != nil {
		return leafStages{}, 0, err
	}
	if c := e.fixedValid(ls.simple, vc, b); c != 0 {
		return leafStages{}, c, nil
	}
	normalized, err := value.ApplyWhiteSpace(e.schema, ls.simple, vc.LexicalForm())
	if err != nil {
		return leafStages{}, 0, err
	}
	m, governed, err := value.GoverningMapping(b, e.schema, ls.simple)
	if err != nil {
		return leafStages{}, 0, err
	}
	if !governed {
		return leafStages{}, fastdecline.FixedNoMapping, nil
	}
	v, err := m.Parse(normalized, nil)
	if err != nil {
		//nolint:nilerr // a {value} its type's mapping rejects declines the stage: the runtime path still decides the value.
		return leafStages{}, fastdecline.FixedUnparsed, nil
	}
	form, c := canonicalMember(admits)(m, v, ls.simple, normalized, nil)
	if c != 0 {
		return leafStages{}, c, nil
	}
	chain, ok := withFixed(ls, fixedValue{canonical: form, owner: owner})
	if !ok {
		return leafStages{}, 0, fmt.Errorf("simple type %s at %s: withFixed gives no stage to a chain fixedForms admits one for", typeName(ls.simple), ls.simple.Loc())
	}
	return chain, 0, nil
}

// enumerationChain returns the chain renderFast runs on the lexical a
// unionVariant's chain ls accepted to test its value against members, the
// canonical forms of the variant's members of its union's enumeration facet,
// ok true: ls's aloneStages with withEnumeration's stage of members. renderFast
// asks it for no stage of no member, whose mapped or instant initializer would
// declare a function that no member calls: unionBody fails such a variant's
// value itself, and enumerationForms asks with no member for the type of the
// stage alone. ok is withEnumeration's.
func enumerationChain(ls leafStages, members []string) (leafStages, bool) {
	return withEnumeration(aloneStages(ls), facetMembers(members))
}

// aloneStages returns what of ls, a unionVariant's chain, a stage of the
// union's own needs ahead of it to read again a lexical ls accepted: ls's leaf
// and whiteSpace stage, xs:integer's pattern, the timezone stage of
// xs:dateTimeStamp or a precisionDecimalStages' conversion where ls's stages
// are of any of these, and no other stage and no identity role. chainStages is
// a closed sum, so its switch is STYLE T2's sealed-sum exception.
func aloneStages(ls leafStages) leafStages {
	alone := leafStages{leaf: ls.leaf}
	switch s := ls.stages.(type) {
	case integerStages:
		alone.stages = integerStages{pattern: s.pattern}
	case stringStages:
		alone.stages = stringStages{whiteSpace: s.whiteSpace}
	case stampStages:
		alone.stages = stampStages{}
	case precisionDecimalStages:
		alone.stages = precisionDecimalStages{}
	}
	return alone
}

// withFixed returns ls with one stage of fixed after every stage it has, ok
// true: boolStages over bool, whose chain has no other, and withEnumeration's
// answer otherwise, ok false where that is.
func withFixed(ls leafStages, fixed fixedValue) (leafStages, bool) {
	if ls.leaf.target == reflect.TypeFor[bool]() {
		ls.stages = boolStages{fixed: fixed}
		return ls, true
	}
	return withEnumeration(ls, fixed)
}

// withEnumeration returns ls with one enumeration stage of members after every
// stage it has, each of those, its patterns and its identity role kept, ok
// true: a stage of the type a chain of ls tests an enumeration facet with, by
// its chainStages where ls's integer, string, stamp and precisionDecimal chains
// carry one whatever their facets, and by its leaf's target otherwise: an
// enumeration of decimal stages over big.Rat, an instantEnumeration of temporal
// stages over a date or time datatype struct, and a mappedEnumeration of
// duration stages over xs:duration's, xs:dayTimeDuration's and
// xs:yearMonthDuration's datatype structs, of binary stages over []byte and of
// float stages over float32 and float64. ok is false for any other ls, bool's,
// which has no enumeration stage, and a qnameStages, whose members are expanded
// names. chainStages is a closed sum, so its switch is STYLE T2's
// sealed-sum exception.
func withEnumeration(ls leafStages, members comparands) (leafStages, bool) {
	target := ls.leaf.target
	switch s := ls.stages.(type) {
	case integerStages:
		s.stages = append(slices.Clip(s.stages), enumeration{members: members})
		ls.stages = s
		return ls, true
	case stringStages:
		s.stages = append(slices.Clip(s.stages), stringEnumeration{members: members})
		ls.stages = s
		return ls, true
	case stampStages:
		s.stages = append(slices.Clip(s.stages), instantEnumeration{members: members})
		ls.stages = s
		return ls, true
	case precisionDecimalStages:
		s.stages = append(slices.Clip(s.stages), mappedEnumeration{members: members})
		ls.stages = s
		return ls, true
	}
	switch {
	case target == reflect.TypeFor[big.Rat]():
		s, _ := ls.stages.(decimalStages)
		s.stages = append(slices.Clip(s.stages), enumeration{members: members})
		ls.stages = s
	case temporal(target):
		s, _ := ls.stages.(temporalStages)
		s.stages = append(slices.Clip(s.stages), instantEnumeration{members: members})
		ls.stages = s
	case durationStruct(target):
		s, _ := ls.stages.(durationStages)
		s.stages = append(slices.Clip(s.stages), mappedEnumeration{members: members})
		ls.stages = s
	case target == reflect.TypeFor[[]byte]():
		s, _ := ls.stages.(binaryStages)
		s.stages = append(slices.Clip(s.stages), mappedEnumeration{members: members})
		ls.stages = s
	case target == reflect.TypeFor[float32](), target == reflect.TypeFor[float64]():
		s, _ := ls.stages.(floatStages)
		s.stages = append(slices.Clip(s.stages), mappedEnumeration{members: members})
		ls.stages = s
	default:
		return leafStages{}, false
	}
	return ls, true
}

// facetKinds returns the facet of each of stages, a listLeaf's checks or a
// chain's stages, once, in the order of its first stage: what a header says
// the stages test.
func facetKinds[S interface{ facet() string }](stages []S) []string {
	var kinds []string
	for _, s := range stages {
		if !slices.Contains(kinds, s.facet()) {
			kinds = append(kinds, s.facet())
		}
	}
	return kinds
}

// commentLines renders text as the lines of a // comment, each but a lone
// word's at most 80 columns, broken at spaces.
func commentLines(text string) string {
	var b strings.Builder
	line := "//"
	for _, word := range strings.Fields(text) {
		if len(line)+1+len(word) > 80 && line != "//" {
			b.WriteString(line + "\n")
			line = "//"
		}
		line += " " + word
	}
	b.WriteString(line + "\n")
	return b.String()
}

// listStageOf returns the stage holding a list of st, a list type whose {item type
// definition} listLeafOf admitted as item, no scoped atomicValue, to charge: to
// lexicals, the members of its enumeration facet in document order, or the one
// {lexical form} of a fixed {value constraint}: an enumStage of an atomicValue, as
// enumStageOf folds them, and a unionEnumStage of a unionMapping, as
// unionEnumStageOf does. It declines a scoped union item on ListUnionScoped, ahead
// of either, since both read a literal under no namespace bindings and an item of
// one may be a scoped variant's. Its charge is then an enumerationCharge, each
// caller of fixedLeaf refusing a scoped list first. It declines an item, or a
// union item any of whose variants, is over xs:dateTimeStamp, on ListStamp, its
// chain narrowing its values to another type than the leaf's target a stage would
// compare in, and over xs:precisionDecimal, on ListPrecisionDecimal, whose equality
// and identity part at NaN and at ·scale·, which neither stage tells apart. listItem
// and chainStages are closed sums, so the switches are STYLE T2's sealed-sum
// exception. Its other Conditions, and its error, are those of the function it
// calls.
func (e *emitter) listStageOf(st *xsd.SimpleType, item listItem, lexicals []string, charge listCharge, b value.Backend) (listCheck, fastdecline.Condition, error) {
	if item.scoped() {
		return nil, fastdecline.ListUnionScoped, nil
	}
	var chains []chainStages
	switch item := item.(type) {
	case atomicValue:
		chains = append(chains, item.stages)
	case unionMapping:
		for _, v := range item.variants {
			chains = append(chains, v.stages)
		}
	}
	for _, c := range chains {
		switch c.(type) {
		case stampStages:
			return nil, fastdecline.ListStamp, nil
		case precisionDecimalStages:
			return nil, fastdecline.ListPrecisionDecimal, nil
		}
	}
	itemType, err := st.Item(e.schema)
	if err != nil {
		return nil, 0, err
	}
	if union, isUnion := item.(unionMapping); isUnion {
		return e.unionEnumStageOf(st, itemType, lexicals, charge, b, union.unionLeaf)
	}
	atomic, _ := item.(atomicValue)
	return e.enumStageOf(st, itemType, lexicals, charge, b, atomic.leaf)
}

// enumStageOf returns the enumStage of charge whose members are lexicals, each a
// lexical of st, a list type whose {item type definition} memberLeaf admitted as
// item with the leaf l, folded as the package doc's "# The Emitter seam" states,
// through these calls: foldItems' split and validity test of its items, each then
// mapped by item's governing mapping under b, and that value folded by its
// Canonical. Its Condition, the zero one where it folds each, is the first failing
// test's: foldItems', where that mapping refuses an item or has no Canonical, where
// Canonical refuses its value, or where memberForm does not admit its canonical
// form for l's target: that declines the fast function, never fails Generate,
// since codec.Decode, not Generate, answers for the type. Its error is a fault
// reading st or item.
func (e *emitter) enumStageOf(st, item *xsd.SimpleType, lexicals []string, charge listCharge, b value.Backend, l leaf) (listCheck, fastdecline.Condition, error) {
	m, ok, err := value.GoverningMapping(b, e.schema, item)
	if err != nil {
		return nil, 0, err
	}
	if !ok {
		return nil, fastdecline.ListValueNoMapping, nil
	}
	if m.Canonical == nil {
		return nil, fastdecline.ListValueNoCanonical, nil
	}
	members, c, err := foldItems(e.schema, b, st, item, lexicals, func(token string) (string, fastdecline.Condition, error) {
		v, err := m.Parse(token, nil)
		if err != nil {
			//nolint:nilerr // an item its type's mapping refuses declines the fast function: the runtime path still decides the type.
			return "", fastdecline.ListValueUnparsed, nil
		}
		form, err := m.Canonical(v)
		if err != nil {
			//nolint:nilerr // an item of no canonical form a literal spells declines the fast function: the runtime path still decides the type.
			return "", fastdecline.ListValueCanonicalRefused, nil
		}
		return form, memberForm(l.target, form, parsedBy(m)), nil
	})
	if err != nil || c != 0 {
		return nil, c, err
	}
	return enumStage{members: members, item: l, charge: charge}, 0, nil
}

// unionEnumStageOf returns the unionEnumStage of charge whose members are lexicals,
// each a lexical of st, a list type whose {item type definition}, item, is a union
// unionLeafOf admitted as u: foldItems' split and validity test of its items, each
// then folded by foldUnionValue to the form fixedForms admits for each variant of
// its ·primitive·. A variant of a sized integer the form is out of the range of
// holds no value equal to the item, so the item's holds is false of it. Its
// Condition, the zero one where it folds each, is foldItems' or foldUnionValue's.
// Its error is a fault reading st, or fixedForms' or foldUnionValue's.
func (e *emitter) unionEnumStageOf(st, item *xsd.SimpleType, lexicals []string, charge listCharge, b value.Backend, u unionLeaf) (listCheck, fastdecline.Condition, error) {
	admits := e.fixedFormsOf(u.variants, b)
	members, c, err := foldItems(e.schema, b, st, item, lexicals, func(token string) (foldedUnionValue, fastdecline.Condition, error) {
		folded, c, err := e.foldUnionValue(u.variants, admits, token, b)
		if err != nil || c != 0 {
			return foldedUnionValue{}, c, err
		}
		for i, v := range u.variants {
			target := v.leaf.target
			if folded.holds[i] && target != reflect.TypeFor[bool]() && sizedOrBool(target) {
				folded.holds[i] = holds(target, folded.form)
			}
		}
		return folded, 0, nil
	})
	if err != nil || c != 0 {
		return nil, c, err
	}
	return unionEnumStage{members: members, iface: u.iface, variants: u.variants, charge: charge}, 0, nil
}

// foldItems folds each of lexicals, a lexical of st, a list type, to the list of
// what fold gives its items, in order: split by listItems, each item Datatype Valid
// against item, st's {item type definition}, its facets included, as the
// ValidDefault of value.NewValueSpace(b) decides it. Its Condition, the zero one
// where it folds each, is ListValueUndecided or ListValueInvalid where an item is
// not decided valid, or fold's, which it asks of a valid one alone. Its error is a
// fault reading st, or fold's.
func foldItems[T any](schema *xsd.Schema, b value.Backend, st, item *xsd.SimpleType, lexicals []string, fold func(token string) (T, fastdecline.Condition, error)) ([][]T, fastdecline.Condition, error) {
	space := value.NewValueSpace(b)
	folded := make([][]T, len(lexicals))
	for i, lexical := range lexicals {
		tokens, err := listItems(schema, st, lexical)
		if err != nil {
			return nil, 0, err
		}
		for _, token := range tokens {
			cause, decided := space.ValidDefault(schema, item, xsd.NewValueConstraint(xsd.ValueFixed, token, nil, nil))
			if !decided {
				return nil, fastdecline.ListValueUndecided, nil
			}
			if cause != nil {
				//nolint:nilerr // an item not Datatype Valid declines the fast function: the runtime path still decides the type.
				return nil, fastdecline.ListValueInvalid, nil
			}
			f, c, err := fold(token)
			if err != nil || c != 0 {
				return nil, c, err
			}
			folded[i] = append(folded[i], f)
		}
	}
	return folded, 0, nil
}

// listItems returns the items of lexical, a lexical of st, a list type: lexical
// collapsed by value.ApplyWhiteSpace on st and split at each #x20, as value's list
// mapping splits a list. Its error is a fault reading st.
func listItems(schema *xsd.Schema, st *xsd.SimpleType, lexical string) ([]string, error) {
	collapsed, err := value.ApplyWhiteSpace(schema, st, lexical)
	if err != nil {
		return nil, err
	}
	return strings.FieldsFunc(collapsed, func(r rune) bool { return r == ' ' }), nil
}

// nameListEnumerationOf returns the nameListEnumeration of f, the enumeration
// facet in the {facets} of st, a list type whose {item type definition}
// memberLeaf admitted as item with a scoped leaf, over xs:QName or
// xs:NOTATION, resolving each member of f's {value} as the package doc's "#
// The Emitter seam" states, under ctx, the member's value.MemberContext,
// through these calls: the member split into its items by listItems, each
// item value.ValidateLexical holds valid against item under ctx, as codec's
// runtime path validates it, and then resolved by memberName under ctx. Its
// Condition, the zero one where it admits f, is NameListItemInvalid where
// ValidateLexical returns any error for an item, or memberName's where
// memberName declines one: that declines the fast function, never fails
// Generate. Its error is a fault reading st.
func (e *emitter) nameListEnumerationOf(st, item *xsd.SimpleType, f xsd.Facet, b value.Backend) (nameListEnumeration, fastdecline.Condition, error) {
	members, _ := f.EnumerationMembers()
	stage := nameListEnumeration{members: make([][]xsd.QName, len(members))}
	for i, member := range members {
		tokens, err := listItems(e.schema, st, member.Lexical())
		if err != nil {
			return nameListEnumeration{}, 0, err
		}
		ctx := value.MemberContext(member)
		for _, token := range tokens {
			if _, err := value.ValidateLexical(b, e.schema, item, token, ctx, assertionsDeclined{}); err != nil {
				//nolint:nilerr // an enumeration member holding an item not decided valid declines the fast function: the runtime path still decides the type.
				return nameListEnumeration{}, fastdecline.NameListItemInvalid, nil
			}
			name, c := memberName(token, ctx)
			if c != 0 {
				return nameListEnumeration{}, c, nil
			}
			stage.members[i] = append(stage.members[i], name)
		}
	}
	return stage, 0, nil
}

// memberForm returns the zero Condition where canonical, the canonical form of
// an item of an enumeration member or of a fixed {value constraint}, or of a
// fixed {value constraint} over bool, is one the package doc's "# The Emitter
// seam" admits for an item of the Go type target, which fastTarget gives, and
// so one enumStage's source can spell as a value of target, and otherwise the
// Condition of the test it fails: for []byte, float32, float64, a duration
// datatype struct, durationStruct's, and a date or time datatype struct,
// temporal's, one parses, parsedBy's test of the item's governing mapping,
// accepts, which enumStage's source maps to a value of target, or to its
// temporalValue, by that mapping's Emitter's function, a duration item then
// compared by identity. holds, which reads a sized integer's width, is asked
// about a sized integer's target alone, since a datatype struct's canonical
// form can match canonicalInteger, as xs:gYear's 2000 does.
func memberForm(target reflect.Type, canonical string, parses func(form string) fastdecline.Condition) fastdecline.Condition {
	switch {
	case target == reflect.TypeFor[string]():
		return 0
	case target == reflect.TypeFor[[]byte](), target == reflect.TypeFor[float32](), target == reflect.TypeFor[float64](), temporal(target), durationStruct(target):
		return parses(canonical)
	case target == reflect.TypeFor[bool]():
		return unless(canonical == "true" || canonical == "false", fastdecline.MemberFormNotBoolean)
	case target == reflect.TypeFor[big.Rat]():
		return unless(canonicalDecimal.MatchString(canonical), fastdecline.MemberFormNotDecimal)
	case !canonicalInteger.MatchString(canonical):
		return fastdecline.MemberFormNotInteger
	case target == reflect.TypeFor[big.Int]():
		return 0
	}
	return unless(holds(target, canonical), fastdecline.MemberFormOutOfRange)
}

// unless returns the zero Condition where admits holds, and c otherwise: the
// one test whose false has the one cause c names.
func unless(admits bool, c fastdecline.Condition) fastdecline.Condition {
	if admits {
		return 0
	}
	return c
}

// patternOf returns the regular expression of the pattern facet whose {value}
// is values, ORed as xsd.Facet.Values' doc states: each value translated by
// regex.Translate, wrapped in (?:…) and joined by |, the join compiled by
// regexp.Compile, and the zero Condition. Its Condition is PatternUntranslated
// where regex.Translate refuses a value and PatternUncompiled where the joined
// source does not compile: that declines the fast function, never fails
// Generate, since codec.Decode, not Generate, answers for the type.
func patternOf(values []string) (*regexp.Regexp, fastdecline.Condition) {
	branches := make([]string, len(values))
	for i, v := range values {
		translated, err := regex.Translate(v, regex.FlavorXSD, "")
		if err != nil {
			return nil, fastdecline.PatternUntranslated
		}
		branches[i] = "(?:" + translated + ")"
	}
	// The emitted regexp.MustCompile, of this source, cannot panic once this
	// compiles.
	re, err := regexp.Compile(strings.Join(branches, "|"))
	if err != nil {
		return nil, fastdecline.PatternUncompiled
	}
	return re, 0
}

// memberLeaf returns the leafStages of td, the type of an atomicValue, where the
// package doc's "# The Emitter seam" admits it: atomicLeaf's leaf and stages for
// a simple type. An element's td reaches it through leafChildOf alone, which
// simpleChildOf calls for no complex type, so no element's type meets
// MemberComplex. A union reaches it from attributeMatchOf alone, which reads its
// AtomicUnion as no match: simpleChildOf, useMappingOf, contentMappingOf and
// listLeafOf each give an element's type, a use's, a {simple type definition} or
// an {item type definition} that is one to unionLeafOf. The one other union
// atomicLeaf meets is a wildcard's child's, through matchContentOf's
// simpleRootOf, which wildcardDecisionOf reads as no match too, so AtomicUnion
// is the Condition of no declaration.
func (e *emitter) memberLeaf(td xsd.TypeDefinition, b value.Backend) (leafStages, fastdecline.Condition, error) {
	st, isSimple := td.(*xsd.SimpleType)
	if !isSimple {
		return leafStages{}, fastdecline.MemberComplex, nil
	}
	return e.atomicLeaf(st, b)
}

// leafValueOf returns the leafValue of td, the type of a leafChild, of a
// leafMapping or of an attributeWildcard's match, and the zero Condition: a
// listValue where td is a simple type of {variety} list that listLeafOf
// admits under b, and otherwise an atomicValue where memberLeaf does,
// whatever its identity roles. Any other td is declined on the Condition
// of the one it calls, a union among them (memberLeaf). {variety}
// is a closed sum, so the assertion is STYLE T2's sealed-sum exception.
func (e *emitter) leafValueOf(td xsd.TypeDefinition, b value.Backend) (leafValue, fastdecline.Condition, error) {
	if st, isSimple := td.(*xsd.SimpleType); isSimple {
		variety, err := st.Variety(e.schema)
		if err != nil {
			return nil, 0, err
		}
		if _, isList := variety.(xsd.List); isList {
			l, c, err := e.listLeafOf(st, b)
			if err != nil || c != 0 {
				return nil, c, err
			}
			return listValue{l}, 0, nil
		}
	}
	ls, c, err := e.memberLeaf(td, b)
	if err != nil || c != 0 {
		return nil, c, err
	}
	return atomicValue{ls}, 0, nil
}

// emptyContentOf returns the emptyContent of t, a complex type of empty
// content governing the top-level element declaration whose type the walk
// named name, where claimedUses admits its {attribute uses} under b, with the
// attributeWildcard claimedUses gives its {attribute wildcard}.
func (e *emitter) emptyContentOf(t xsd.ComplexType, b value.Backend, name string) (emptyContent, fastdecline.Condition, error) {
	uses, wildcard, _, c, err := e.claimedUses(t, b, "empty-content", name, nil)
	if err != nil || c != 0 {
		return emptyContent{}, c, err
	}
	return emptyContent{uses: uses, wildcard: wildcard}, 0, nil
}

// contentMappingOf returns the valueMapping of st, the {simple type definition}
// of the simple content of an element of decl, as that content is mapped, the Go
// type of its value, decl's whenEmpty, and the zero Condition: a unionMapping
// where st is a union unionLeafOf admits under b and constrainedUnion admits
// decl, its Go type the unionLeaf's iface; and otherwise a leafMapping where
// leafValueOf admits st, either whatever its identity roles, which fastFunction
// tests, and constrainedValue decl, its Go type valueType's. Any other is
// declined on the Condition of the first that declines it. {variety} is a
// closed sum, so the assertion is STYLE T2's sealed-sum exception. Its error is
// that of a function it calls.
func (e *emitter) contentMappingOf(decl xsd.ElementDeclaration, st *xsd.SimpleType, b value.Backend) (m valueMapping, goType, whenEmpty string, c fastdecline.Condition, err error) {
	variety, err := st.Variety(e.schema)
	if err != nil {
		return nil, "", "", 0, err
	}
	if _, isUnion := variety.(xsd.Union); isUnion {
		u, c, err := e.unionLeafOf(st, b)
		if err != nil || c != 0 {
			return nil, "", "", c, err
		}
		u, whenEmpty, c, err = e.constrainedUnion(decl, u, b)
		return unionMapping{u}, u.iface, whenEmpty, c, err
	}
	v, c, err := e.leafValueOf(st, b)
	if err != nil || c != 0 {
		return nil, "", "", c, err
	}
	v, whenEmpty, c, err = e.constrainedValue(decl, v, b)
	if err != nil || c != 0 {
		return nil, "", "", c, err
	}
	goType, err = e.valueType(v)
	return leafMapping{v}, goType, whenEmpty, 0, err
}

// simpleContentOf returns the simpleContent of an element of decl, whose
// governing type is t, a complex type of simple content whose {content type}
// is sc and whose struct the walk named name, and the zero Condition, where
// contentMappingOf admits sc's {simple type definition} and decl, whose {value
// constraint} is no part of t, under b, and claimedUses t's {attribute uses},
// with the attributeWildcard claimedUses gives its {attribute wildcard}: its
// value field the struct's first, of the Go type contentMappingOf gives, as body
// emits it. Its error is contentMappingOf's or claimedUses'.
func (e *emitter) simpleContentOf(decl xsd.ElementDeclaration, t xsd.ComplexType, sc xsd.SimpleContent, b value.Backend, name string) (simpleContent, fastdecline.Condition, error) {
	m, goType, when, c, err := e.contentMappingOf(decl, sc.SimpleType, b)
	if err != nil || c != 0 {
		return simpleContent{}, c, err
	}
	uses, wildcard, fields, c, err := e.claimedUses(t, b, "simple-content", name, []string{shapedGoType(goshape.ValueShape, goType)})
	if err != nil || c != 0 {
		return simpleContent{}, c, err
	}
	return simpleContent{value: m, whenEmpty: when, field: fields[0].name, uses: uses, wildcard: wildcard}, 0, nil
}

// soleWildcard returns the {term} of the one particle of t's content, a
// wildcard, ok true, where t is of element-only or mixed content whose content
// particle's term (contentGroup) is a sequence of exactly one particle and that
// particle's term is a wildcard, each of the two occurring exactly once unless
// t is mixed or has an {open content}, which wildcardContentOf declines, and ok
// false for any other t: the shape fastFunction sends to wildcardContentOf but
// of xs:anyType itself, which has it too and which fastFunction gives an
// anyTypeRoot. One of any other occurrence is a content sequence of a
// wildcardChild, which elementOnlyOf reads. Where the one particle is a <group
// ref>, its group is not read, so one to a sequence of one wildcard gives ok
// false, and elementOnlyOf reads it so too. Its error is contentGroup's. The
// term is a closed sum, so the assertions are STYLE T2's sealed-sum exception.
func (e *emitter) soleWildcard(t xsd.ComplexType) (xsd.Wildcard, bool, error) {
	content, err := e.contentGroup("complex type "+typeName(t), t)
	if err != nil || content == nil {
		return xsd.Wildcard{}, false, err
	}
	if content.group.Compositor() != xsd.CompositorSequence || len(content.group.Particles()) != 1 {
		return xsd.Wildcard{}, false, nil
	}
	p := content.group.Particles()[0]
	resolved, _ := p.Term().(xsd.ResolvedTerm)
	w, isWildcard := resolved.Term.(xsd.Wildcard)
	declared, _ := t.ContentType().(xsd.ElementContent)
	once := content.occurs == goshape.ExactlyOnce() && p.Occurs() == goshape.ExactlyOnce()
	return w, isWildcard && (once || declared.Mixed || declared.OpenContent != nil), nil
}

// wildcardContentOf returns the wildcardContent of t, the governing type of
// the top-level element declaration whose type the walk named name, where the
// package doc's "# The Emitter seam" admits it as a wildcard wrapper: t, of
// soleWildcard's shape, is not mixed and has no {open content}, so its content
// particle and its one particle each occur exactly once, claimedUses admits its
// {attribute uses} and {assertions} under b and gives an attributeSet holding
// no use and a nil attributeWildcard, and wildcardDecisionOf, asked of that
// particle, the first of t's content sequence, by attributesTo, decides its
// wildcard's child, WildcardNoMatch declining one it reports has neither a
// match nor a name it holds raw.
func (e *emitter) wildcardContentOf(t xsd.ComplexType, b value.Backend, name string) (wildcardContent, fastdecline.Condition, error) {
	w, sole, err := e.soleWildcard(t)
	if err != nil {
		return wildcardContent{}, 0, err
	}
	content, _ := t.ContentType().(xsd.ElementContent)
	switch {
	case !sole:
		return wildcardContent{}, fastdecline.WildcardNotSole, nil
	case content.Mixed:
		return wildcardContent{}, fastdecline.WildcardMixed, nil
	case content.OpenContent != nil:
		return wildcardContent{}, fastdecline.WildcardOpenContent, nil
	}
	uses, wildcard, fields, c, err := e.claimedUses(t, b, "element-only", name, []string{e.raw.element})
	switch {
	case err != nil, c != 0:
		return wildcardContent{}, c, err
	case len(uses.uses) > 0:
		return wildcardContent{}, fastdecline.WildcardAttributeUses, nil
	case wildcard != nil:
		return wildcardContent{}, fastdecline.WildcardAttributeWildcard, nil
	}
	decision, c, err := e.wildcardDecisionOf(t, w, particlePlace, e.attributesTo(wildcardSeat{within: t, order: inOrder{}, path: []int{0}}), b)
	switch {
	case err != nil, c != 0:
		return wildcardContent{}, c, err
	case decision == nil:
		return wildcardContent{}, fastdecline.WildcardNoMatch, nil
	}
	return wildcardContent{field: fields[0].name, decision: decision, attributes: e.topAttributeNames(), uses: uses}, 0, nil
}

// wildcardPlace is where a wildcard wildcardDecisionOf reads stands in its
// complex type, which decides whether a lax one is a laxWildcard on any type and
// whether that one's raw child's locally declared type is read.
type wildcardPlace uint8

const (
	// particlePlace is that of a wildcard particle's {term}, a wildcardContent's
	// or a wildcardChild's.
	particlePlace wildcardPlace = iota + 1
	// openContentPlace is that of an {open content}'s.
	openContentPlace
)

// wildcardDecisionOf returns the wildcardDecision of w, the {term} of a wildcard particle
// of t's content model or t's {open content}'s {wildcard}, at place, by w's {process
// contents}: a skipWildcard where skip, a laxWildcard where lax and place is
// openContentPlace or anyTypeBased reports t, and otherwise a namedWildcard, which needs a
// match or a name it holds raw, a nil decision, the zero Condition and a nil error
// reporting that it has neither. attributed answers whether an element's expanded name is
// attributed to w. A declaration is a match of a strict or a lax w where attributed reports
// its expanded name, admissible gives a declaredGoverned, it has no {value constraint}, as
// the package doc requires of a match, and no {identity-constraint definitions}, whose
// stages elementCases renders for a child of a particle or a member alone, matchContentOf
// admits its governing type, a simple type, under b, or e.admission.matches holds it, of a
// complex one, and locallyAdmits reports that type for a child of its name in an element of
// type t. A namedWildcard holds raw a child naming a declaration both attributed and
// rawFollowed report whose governing type, xs:anyType itself, locallyAdmits
// reports so: the child is strictly assessed (cvc-assess-elt clause 1) against
// that declaration, its governing one (key-governing-ed clause 3, or, of an
// {open content}, clause 4), or, of an {open content}, against the ·locally
// declared type· it has, xs:anyType too (clause 4.3). A raw child's refused
// names are listed from e.schema.Elements(), each declaration's name where w is
// lax, but one attributed reports that rawFollowed does too, and, where skip,
// each attributed does not report, then each of w's DisallowedNames, then the
// name of each of t's ContainedElementDeclarations attributed does not report,
// a local declaration's, which no top-level list holds, among them, or, of a
// lax w at particlePlace, locallyContradicted reports, and then, of a lax w at
// openContentPlace, locallyDeclaredNames' names, whatever rawFollowed reports,
// since the ·locally declared type· of a child of one governs it (key-governing-ed clause
// 4.3), first occurrence kept; namespaceTestOf tests any other name. Matches and names
// follow the schema's declaration order (STYLE D2). Its Condition is attributed's, and its
// error admissible's, locallyAdmits', matchContentOf's or rawFollowed's. {process contents}
// is a closed sum, so the switch is STYLE T2's sealed-sum exception.
func (e *emitter) wildcardDecisionOf(t xsd.ComplexType, w xsd.Wildcard, place wildcardPlace, attributed func(name xsd.QName) (bool, fastdecline.Condition), b value.Backend) (wildcardDecision, fastdecline.Condition, error) {
	process := w.ProcessContents()
	var matches matchSet
	var refused, held []xsd.QName
	for position, d := range e.schema.Elements() {
		admits, c := attributed(d.Name())
		if c != 0 {
			return nil, c, nil
		}
		followed := false
		if admits && process != xsd.ProcessSkip {
			var err error
			followed, err = e.rawFollowed(d, b)
			if err != nil {
				return nil, 0, err
			}
		}
		if !admits || (process == xsd.ProcessLax && !followed) {
			refused = append(refused, d.Name())
		}
		if !admits || process == xsd.ProcessSkip {
			continue
		}
		g, c, err := e.admissible(d, b)
		if err != nil {
			return nil, 0, err
		}
		declared, isDeclared := g.(declaredGoverned)
		if c != 0 || !isDeclared {
			continue
		}
		if followed {
			admitted, err := e.locallyAdmits(t, d.Name(), declared.td)
			if err != nil {
				return nil, 0, err
			}
			if admitted {
				held = append(held, d.Name())
			}
		}
		_, constrained := d.ValueConstraint()
		if constrained || len(d.IdentityConstraints()) > 0 {
			continue
		}
		st, isSimple := declared.td.(*xsd.SimpleType)
		if _, isMatched := matchedAt(e.admission.matches, position); !isSimple && !isMatched {
			continue
		}
		admitted, err := e.locallyAdmits(t, d.Name(), declared.td)
		if err != nil {
			return nil, 0, err
		}
		if !admitted {
			continue
		}
		m := wildcardMatch{position: position, name: d.Name(), typ: e.elements[d.Name()].name, content: complexMatch{}}
		if !isSimple {
			matches.complex = append(matches.complex, m)
			continue
		}
		m.content, c, err = e.matchContentOf(d, st, b)
		if err != nil {
			return nil, 0, err
		}
		if c == 0 {
			matches.leaves = append(matches.leaves, m)
		}
	}
	matches.complex = e.shared(matches.complex)
	others := w.NamespaceConstraint().DisallowedNames()
	for _, d := range e.schema.ContainedElementDeclarations(t) {
		admits, c := attributed(d.Name())
		if c != 0 {
			return nil, c, nil
		}
		contradicted := process == xsd.ProcessLax && place == particlePlace && e.locallyContradicted(t, d.Name())
		if !admits || contradicted {
			others = append(others, d.Name())
		}
	}
	if process == xsd.ProcessLax && place == openContentPlace {
		others = append(others, e.locallyDeclaredNames(t)...)
	}
	for _, n := range others {
		if !slices.Contains(refused, n) {
			refused = append(refused, n)
		}
	}
	namespaces := namespaceTestOf(w.NamespaceConstraint())
	raw := rawChild{refused: refused, namespaces: namespaces}
	switch {
	case process == xsd.ProcessSkip:
		return skipWildcard{raw: raw}, 0, nil
	case process == xsd.ProcessLax && (place == openContentPlace || anyTypeBased(t)):
		return laxWildcard{matches: matches, raw: raw}, 0, nil
	case matches.empty() && len(held) == 0:
		return nil, 0, nil
	}
	return namedWildcard{matches: matches, held: held, namespaces: namespaces}, 0, nil
}

// shared returns the one slice e holds of the complexMatches complex holds, the
// first it was given of the same positions, whatever complexMatches are left of
// the schema's: a complexMatch says nothing but which declaration it is, and
// reachedMatches reads by the slice that two wildcards match the same.
func (e *emitter) shared(complex []wildcardMatch) []wildcardMatch {
	var key strings.Builder
	for _, m := range complex {
		fmt.Fprintf(&key, "%d ", m.position)
	}
	first, isHeld := e.complexSets[key.String()]
	if isHeld {
		return first
	}
	if e.complexSets == nil {
		e.complexSets = make(map[string][]wildcardMatch)
	}
	e.complexSets[key.String()] = complex
	return complex
}

// admission is what a nested type's admission reads and records, one value on
// the emitter, replaced whole by admissionOf's and, but for hold, which
// rawHoldOf alone fills in, never one field apart from the others, so that
// neither a nested type nor a rawHold outlives an answer it was admitted by:
// withheld, the literals of the Emitter functions admitted withholds from the
// declaration it is admitting, which emittedLeaf treats as functions their
// Emitter does not emit; matches, the complexMatches under withheld, or, while
// admissionOf runs, the declarations it has not dropped, of which
// wildcardDecisionOf reads the positions alone; and nested, the nested types
// walked under both, a match's among them, or that nestedTable.without keeps
// from a round of admissionOf's before; and hold, the rawHold under both, nil
// until rawHoldOf is first asked for it, held since n fast functions may each
// ask and it reads every top-level declaration.
type admission struct {
	withheld []string
	matches  []matchedDecl
	nested   *nestedTable
	hold     *rawHold
}

// nestedTable holds each complex type but one of simple content walked as a
// nested type under one admission, by the Go type name the walk gave its
// struct, so that nestedTypeOf walks each once however many particles are of
// it, and one that reaches itself at all: types, by that name, and declined,
// the Condition of each that declined, which so has no content, lookup indexes
// only and never iterated (STYLE D2); stored, the name of every one, in the
// order nestedTypeOf stored them; and closed, how many of stored close has
// closed. Only newNestedTable constructs one, and without another of what
// stands of it.
type nestedTable struct {
	types    map[string]*nestedType
	declined map[*nestedType]fastdecline.Condition
	stored   []string
	closed   int
}

func newNestedTable() *nestedTable {
	return &nestedTable{types: map[string]*nestedType{}, declined: map[*nestedType]fastdecline.Condition{}}
}

// decline records that t is declined on c, dropping its content.
func (n *nestedTable) decline(t *nestedType, c fastdecline.Condition) {
	n.declined[t] = c
	t.content = nil
}

// declines returns the Condition of the first type declined among those of
// children, in {particles} order, the zero Condition where none is.
func (n *nestedTable) declines(children []contentParticle) fastdecline.Condition {
	for _, t := range namedTypes(children) {
		if c := n.declined[t]; c != 0 {
			return c
		}
	}
	return 0
}

// without returns the table of the types of n, closed, that stand where the
// declarations at dropped, positions among xsd.Schema.Elements', are matches no
// longer: none that declined, and none whose content holds a wildcard matching
// one, at any depth, below a tabledChild in the content of each governing type,
// one its table does not select among them, since tabledChildOf declines on
// either. Each type of n that one left names (namedTypes) is so left too, since
// close has declined each type naming a declined one.
func (n *nestedTable) without(dropped []int) *nestedTable {
	left := newNestedTable()
	for _, name := range n.stored {
		t := n.types[name]
		if n.declined[t] != 0 {
			continue
		}
		w := childWalk{entered: map[*nestedType]bool{}, unselected: true}
		w.children(t.content.takers(), "", false)
		if holdsMatch(w.below, dropped) {
			continue
		}
		left.types[name] = t
		left.stored = append(left.stored, name)
	}
	left.closed = len(left.stored)
	return left
}

// close ends the walk of a document element's content, or of a round of
// admissionOf's, admitted or not, once each type stored since the last close is
// walked, those it names among them. A type walked while one it names still was
// took that one as admitted, and stands so where that one, and with it whatever
// is being walked above it, then declines, so close declines each type naming a
// declined one, on declines' Condition, until a round declines none, ahead of
// the next walk, which may name it: a decline only takes admissions away, so
// what is left is the largest set of the types each of whose members is
// admitted where the set is. It then fixes takesParent of each left, the least
// answers that agree with one another, by the same rounds, and then
// takesInherited and recursive.
func (n *nestedTable) close() {
	var left []*nestedType
	for _, name := range n.stored[n.closed:] {
		if t := n.types[name]; n.declined[t] == 0 {
			left = append(left, t)
		}
	}
	n.closed = len(n.stored)
	for before := -1; before != len(left); {
		before = len(left)
		left = slices.DeleteFunc(left, func(t *nestedType) bool {
			c := n.declines(t.content.takers())
			if c != 0 {
				n.decline(t, c)
			}
			return c != 0
		})
	}
	for changed := true; changed; {
		changed = false
		for _, t := range left {
			if !t.takesParent && records(t.content.takers(), t.content.attributeUses().uses, t.content.attributeWildcard()) {
				t.takesParent, changed = true, true
			}
		}
	}
	for _, t := range left {
		below := childrenBelow(t.content.takers(), "", false)
		t.takesInherited = holdsTable(below)
		t.recursive = slices.ContainsFunc(below, func(h childBelow) bool {
			c, isNested := h.child.(nestedChild)
			return isNested && c.typ == t
		})
	}
}

// namedTypes returns the type of each nestedChild among children, a groupSlot's
// alternatives', a sumChild's members, a nillableChild's content and a
// tabledChild's child of every governing type, one its table selects or not,
// since tabledChildOf declines on either, among them, in {particles} order, and
// none of those types' own. contentParticle is a closed sum, so the switch is
// STYLE T2's sealed-sum exception.
func namedTypes(children []contentParticle) []*nestedType {
	var types []*nestedType
	for _, p := range children {
		switch p := p.(type) {
		case nestedChild:
			types = append(types, p.typ)
		case nillableChild:
			types = append(types, namedTypes([]contentParticle{p.content})...)
		case tabledChild:
			for _, child := range p.value.children() {
				types = append(types, namedTypes([]contentParticle{child})...)
			}
		case sumChild:
			types = append(types, namedTypes(p.members())...)
		case groupSlot:
			types = append(types, namedTypes(branchChildren(p.alternatives()))...)
		}
	}
	return types
}

// admissionOf returns the admission under b that withholds withheld, its
// matches, in the schema's declaration order (STYLE D2), each top-level element
// declaration that a wildcard admitting its name decides a child by as a
// complexMatch, before locallyAdmits is asked: admissible gives a
// declaredGoverned, it has no {value constraint}, as the package doc requires
// of a match, and no {identity-constraint definitions}, whose stages elementCases
// renders for a child of a particle or a member alone, its type is a complex type
// other than xs:anyType itself, and nestedChildOf admits that type as an
// <element ref> particle's occurring once, no element of it at any depth having
// a {type table} (holdsTable), since a match's function is given no [inherited
// attributes]. A content's wildcard may need another of these declarations, or
// its own, as a match, so the set is the largest each of whose members meets
// those last two conditions where wildcardDecisionOf reads e.admission.matches
// as the set itself: it starts from every declaration that meets the others,
// and each round asks those two, against all those left, of every one, in the
// first round, and of each whose content's wildcards match one the round before
// dropped, at any depth, in any other, since that content, and each nested type
// of it (nestedTable.without), is as it was for the rest: no declaration left
// after the first round holds a {type table}, whose unselected governing types'
// wildcards that test does not read; it then closes the round's table and drops
// those the two fail for, a type closing declines among them, until a round
// drops none, whose table is the admission's: a type declines within the walk
// of a declaration alone, which so fails, so none of that table's did. Dropping
// one never admits a content that declined, since a wildcard only loses a match
// by it, so the order the declarations are asked in decides nothing. The set
// decides soundly though its members may name each other: a child is decided
// only once each element in it is, and a document ends. It leaves e.admission
// as it found it. Its error is admissible's or nestedChildOf's.
func (e *emitter) admissionOf(withheld []string, b value.Backend) (admission, error) {
	found := e.admission
	defer func() { e.admission = found }()
	var left []matchedDecl
	for position, d := range e.schema.Elements() {
		g, c, err := e.admissible(d, b)
		if err != nil {
			return admission{}, err
		}
		_, constrained := d.ValueConstraint()
		declared, _ := g.(declaredGoverned)
		t, isComplex := declared.td.(xsd.ComplexType)
		if c != 0 || !isComplex || goshape.AnyTypeItself(t) || constrained || len(d.IdentityConstraints()) > 0 {
			continue
		}
		left = append(left, matchedDecl{position: position, decl: d, t: t, typ: e.elements[d.Name()].name, loc: headerLoc(e.base, d.Loc())})
	}
	// dropped holds the position of each declaration the last round dropped.
	var dropped []int
	nested := newNestedTable()
	for first := true; first || len(dropped) > 0; first = false {
		nested = nested.without(dropped)
		e.admission = admission{withheld: withheld, matches: left, nested: nested}
		var kept []matchedDecl
		var failed []int
		for _, d := range left {
			if first || holdsMatch(d.below, dropped) {
				child, _, c, err := e.nestedChildOf(scope{}, typedTerm{decl: d.decl, td: d.t, at: atElement{}, occurs: goshape.ExactlyOnce()}, d.t, b)
				if err != nil {
					return admission{}, err
				}
				if c != 0 {
					failed = append(failed, d.position)
					continue
				}
				d.nested, d.below = child.typ, childrenBelow([]contentParticle{child}, d.typ, false)
			}
			kept = append(kept, d)
		}
		nested.close()
		left = slices.DeleteFunc(kept, func(d matchedDecl) bool {
			fails := nested.declined[d.nested] != 0 || holdsTable(d.below)
			if fails {
				failed = append(failed, d.position)
			}
			return fails
		})
		dropped = failed
	}
	return admission{withheld: withheld, matches: left, nested: nested}, nil
}

// locallyDeclaredNames returns the expanded name of each element declaration
// t's content model or that of a type on its {base type definition} chain below
// xs:anyType contains, t's first: every name
// xsd.Schema.LocallyDeclaredElementType answers true for within t (key-ldt-elem
// cases 1 to 3). The chain has no cycle but xs:anyType's own, where it stops.
func (e *emitter) locallyDeclaredNames(t xsd.ComplexType) []xsd.QName {
	var names []xsd.QName
	for isComplex := true; isComplex && t.Name() != anyTypeName; {
		for _, d := range e.schema.ContainedElementDeclarations(t) {
			names = append(names, d.Name())
		}
		base, _ := e.schema.ResolvedType(t.Base())
		t, isComplex = base.(xsd.ComplexType)
	}
	return names
}

// attributesTo returns the function wildcardDecisionOf asks of the wildcard
// particle at seat. It reports whether a new Matcher of seat's type attributes
// to that particle an element named name, reading the position beside the
// answer, since another particle's wildcard answers alike: of an inOrder seat,
// the first one, behind the particles ahead of the wildcard's (feedAhead); and
// of an interleaved seat, the first of matcherRun+1 consecutive ones that any
// wildcard takes, those before it filling the one element particle that takes
// the name first. A type with no Matcher is declined on WildcardNoMatcher. A
// name it reports is the particle's wherever that is live and no element
// particle takes the name first (key-vpath §3.8.4.2, cos-nonambig §3.8.6.4),
// whose cases startCases.source renders ahead, since cvc-wildcard (§3.10.4.1)
// reads no position. A name it does not report may still be the wildcard's at
// another point, or, where feedAhead stops, at each, or, of an interleaved
// seat, behind more than matcherRun children of a particle, so its caller
// leaves such a child undecided. A name namesAbstract reports of the type's
// contained declarations is never reported. Attribution and seatOrder are
// closed sums, so the assertions are STYLE T2's sealed-sum exception.
func (e *emitter) attributesTo(seat wildcardSeat) func(name xsd.QName) (bool, fastdecline.Condition) {
	contained := e.schema.ContainedElementDeclarations(seat.within)
	return func(name xsd.QName) (bool, fastdecline.Condition) {
		m, ok := e.schema.ContentMatcher(seat.within)
		if !ok {
			return false, fastdecline.WildcardNoMatcher
		}
		if namesAbstract(contained, name) {
			return false, 0
		}
		asked := matcherRun + 1
		if o, ordered := seat.order.(inOrder); ordered {
			if !feedAhead(m, o.ahead) {
				return false, 0
			}
			asked = 1
		}
		for range asked {
			a, position, ok := m.NextParticle(name)
			if !ok {
				return false, 0
			}
			if _, isWildcard := a.(xsd.Wildcard); isWildcard {
				return slices.Equal(position, seat.path), 0
			}
		}
		return false, 0
	}
}

// namesAbstract reports whether name is that of an {abstract} declaration among
// contained, those a type contains: a substitution group's head or member an
// element particle refers to. attributesTo and openAttributes report no such
// name the wildcard's, whether or not another particle's declaration has it too:
// where the head's particle takes a child of that name, which cvc-elt clause 2
// then charges, no start case admits it, so its case would be the wildcard's.
func namesAbstract(contained []xsd.ElementDeclaration, name xsd.QName) bool {
	return slices.ContainsFunc(contained, func(d xsd.ElementDeclaration) bool { return d.Name() == name && d.Abstract() })
}

// matcherRun is how many children of one name feedAhead and openAttributes give
// a Matcher in one run, and how many attributesTo gives one ahead of the child
// it asks an interleaved seat's of, the number the package doc's "# The Emitter
// seam" states: a bound, so that a {min occurs} or {max occurs} of any size is
// not counted out.
const matcherRun = 16

// feedAhead gives m, new, the children feedRun gives each of ahead, the
// particles ahead of a wildcard's, in order, and reports whether m then stands
// where that wildcard is live: false where feedRun finds none for one of them
// or m rejects a child.
func feedAhead(m *xsd.Matcher, ahead []contentTerm) bool {
	names, ok := feedRun(ahead)
	return ok && !slices.ContainsFunc(names, func(n xsd.QName) bool {
		_, taken := m.Next(n)
		return !taken
	})
}

// feedRun returns the names of children that fill terms' particles, in order,
// ok true: of a sequenceTerm, its declaration's, and of a sumTerm its first
// member's, {max occurs} times where that is a number at most matcherRun, so
// that the particle takes no more, and otherwise {min occurs} times; of a
// choiceTerm what it returns of the particles of its first alternative it finds
// some for, and of a heldTerm what it returns of its terms, {min occurs} times
// and once where that is 0, never {max occurs} times, behind which the name of
// a particle that opens the group's next occurrence would be the wildcard's. ok
// is false where a sequenceTerm's or a sumTerm's count is above matcherRun, and
// where a term has no such children to give, a wildcardTerm, a sumTerm of no
// member, a choiceTerm of no such alternative, a heldTerm of terms it finds
// none for and either of a {min occurs} above matcherRun, unless it matches
// empty. contentTerm is a sealed sum, so the switch is STYLE T2's sealed-sum
// exception.
func feedRun(terms []contentTerm) (names []xsd.QName, ok bool) {
	named := func(s sequenceTerm, occurs xsd.Occurs) bool {
		n, bounded := occurs.Max()
		if !bounded || n > matcherRun {
			n = occurs.Min()
		}
		if n > matcherRun {
			return false
		}
		names = append(names, slices.Repeat([]xsd.QName{s.decl.Name()}, n)...)
		return true
	}
	repeats := func(group []contentTerm, occurs xsd.Occurs) bool {
		run, ok := feedRun(group)
		if !ok || occurs.Min() > matcherRun {
			return false
		}
		names = append(names, slices.Repeat(run, max(1, occurs.Min()))...)
		return true
	}
	for _, t := range terms {
		filled := false
		switch t := t.(type) {
		case sequenceTerm:
			filled = named(t, t.occurs)
		case sumTerm:
			filled = t.occurs.Min() == 0
			if len(t.members) > 0 {
				filled = named(t.members[0], t.occurs)
			}
		case choiceTerm:
			filled = t.occurs.Min() == 0
			for _, a := range t.alternatives {
				if repeats(a.particles(), t.occurs) {
					filled = true
					break
				}
			}
		case heldTerm:
			filled = repeats(t.terms, t.occurs) || t.occurs.Min() == 0
		case wildcardTerm:
			filled = t.occurs.Min() == 0
		}
		if !filled {
			return nil, false
		}
	}
	return names, true
}

// locallyAdmits reports whether td, the governing type of a child named name
// of an element of type t, meets cvc-complex-type clause 5 there, as codec's
// runtime path tests it: the child has no ·locally declared type·
// (xsd.Schema.LocallyDeclaredElementType), or td is ·validly substitutable·
// for it without limitation, which a type is for itself (cos-st-derived-ok
// clause 1, cos-ct-derived-ok clause 2.1). Its error is
// ValidlySubstitutable's, which is no answer.
func (e *emitter) locallyAdmits(t xsd.ComplexType, name xsd.QName, td xsd.TypeDefinition) (bool, error) {
	declared, isDeclared := e.schema.LocallyDeclaredElementType(t, name)
	if !isDeclared {
		return true, nil
	}
	return e.schema.ValidlySubstitutable(td, declared, nil)
}

// locallyContradicted reports whether a child named name of an element of type
// t, attributed to a lax wildcard of t's content model, is undecided as a
// raw child for its ·locally declared type·
// (xsd.Schema.LocallyDeclaredElementType): it has one, and either no top-level
// declaration has the name, so that type governs the child
// (key-governing-type-elem clause 7), which codec.Decode does not assess it by
// (#2081), or that type is not xs:anyType itself, which the type of the one
// that has it, xs:anyType itself where rawFollowed reports it, is not known to
// be ·validly substitutable· for (cvc-complex-type clause 5). A name whose
// top-level declaration rawFollowed does not report wildcardDecisionOf refuses
// already, and a match locallyAdmits tests instead.
func (e *emitter) locallyContradicted(t xsd.ComplexType, name xsd.QName) bool {
	declared, isDeclared := e.schema.LocallyDeclaredElementType(t, name)
	_, isTop := e.schema.Element(name)
	return isDeclared && (!isTop || !goshape.AnyTypeItself(declared))
}

// topAttributeNames returns the name of each top-level attribute declaration
// outside the XML Schema Instance namespace, which governs an attribute of that
// name (key-governing-ad clause 3), in the schema's declaration order (STYLE
// D2).
func (e *emitter) topAttributeNames() []xsd.QName {
	var names []xsd.QName
	for _, d := range e.schema.Attributes() {
		if d.Name().Space != xsd.XMLSchemaInstanceNS {
			names = append(names, d.Name())
		}
	}
	return names
}

// rawFollowed reports whether d, a top-level element declaration, governs an
// element of its name that a raw hold, of a laxWildcard's child, a
// namedWildcard's or rawContent's element, holds as rawContent holds one no
// declaration names, as the package doc's "# The Emitter seam" states:
// admissible gives a declaredGoverned of xs:anyType itself, and d has no {value
// constraint} and no {identity-constraint definitions}. A tableGoverned d never
// does, whatever its types: a table can select xs:error, and a raw hold runs no
// {test}. Its error is admissible's.
func (e *emitter) rawFollowed(d xsd.ElementDeclaration, b value.Backend) (bool, error) {
	g, c, err := e.admissible(d, b)
	if err != nil || c != 0 {
		return false, err
	}
	declared, isDeclared := g.(declaredGoverned)
	_, constrained := d.ValueConstraint()
	return isDeclared && goshape.AnyTypeItself(declared.td) && !constrained && len(d.IdentityConstraints()) == 0, nil
}

// anyTypeBased reports whether t's {base type definition} is xs:anyType, the
// condition the package doc's "# The Emitter seam" sets a lax wildcard, a
// particle's {term}, whose DecodeN holds raw a child no top-level declaration
// names; it sets none on an {open content}'s.
func anyTypeBased(t xsd.ComplexType) bool {
	ref, isRef := t.Base().(xsd.TypeDefinitionRef)
	return isRef && ref.Name == anyTypeName
}

// matchContentOf returns the leafMatch of st, the governing type of d, a
// top-level element declaration a wildcard admits, and the zero Condition,
// where d is a match, and otherwise the Condition of the first test it fails:
// listRootOf admits st as a simple type of {variety} list, or simpleRootOf as
// any other but a union, under b, its header rendered against e.base, the
// mapping of the type playing neither idrefIdentity nor entityIdentity, and its
// value not scoped, over xs:QName or xs:NOTATION or a list of either or of a
// union with such a basic member, since no decode function passes a match's
// decodeN a lookup. {variety} is a closed sum, so the switch
// on it is STYLE T2's sealed-sum exception.
func (e *emitter) matchContentOf(d xsd.ElementDeclaration, st *xsd.SimpleType, b value.Backend) (leafMatch, fastdecline.Condition, error) {
	variety, err := st.Variety(e.schema)
	if err != nil {
		return nil, 0, err
	}
	typ := e.elements[d.Name()].name
	var mc leafMatch
	var c fastdecline.Condition
	switch variety.(type) {
	case xsd.List:
		var root listRoot
		root, c, err = e.listRootOf(d, st, b, typ)
		mc = listMatch{list: root}
	default:
		var root simpleRoot
		root, c, err = e.simpleRootOf(d, st, b, typ)
		mc = atomicMatch{atomic: root}
	}
	// A declined listRoot has no item for mapped's value to answer by.
	if err != nil || c != 0 {
		return nil, c, err
	}
	v := mc.mapped()
	switch {
	case v.plays(idrefIdentity):
		return nil, fastdecline.MatchIDREF, nil
	case v.plays(entityIdentity):
		return nil, fastdecline.MatchENTITY, nil
	case v.scoped():
		return nil, fastdecline.MatchScoped, nil
	}
	return mc, 0, nil
}

// elementOnlyOf returns the content of t, the governing type of the top-level
// element declaration whose type the walk named name and whose struct's scope is
// parent (structScope), where sequenceOf admits t's content: where it answers
// Flattened, the flattenedContent flattenedReachOf gives; of an all, an
// elementOnly of what allOf gives; of a sequence for which it answers Spliced,
// one of what splicedOf gives; and of any other, one of what heldSequenceOf
// gives, with no open. Its Condition and its error are those of the function it
// calls.
func (e *emitter) elementOnlyOf(parent scope, t xsd.ComplexType, b value.Backend, name string) (entryContent, fastdecline.Condition, error) {
	terms, compositor, hold, c, err := e.sequenceOf(t, b)
	if err != nil || c != 0 {
		return nil, c, err
	}
	if hold == goshape.Flattened {
		reach, uses, wildcard, c, err := e.flattenedReachOf(parent, t, b, name)
		if err != nil || c != 0 {
			return nil, c, err
		}
		return flattenedContent{reach: reach, uses: uses, wildcard: wildcard}, 0, nil
	}
	if compositor == xsd.CompositorAll {
		content, open, uses, wildcard, c, err := e.allOf(parent, t, terms, hold, b, name)
		if err != nil || c != 0 {
			return elementOnly{}, c, err
		}
		return elementOnly{mixed: goshape.Mixed(t), content: content, open: open, uses: uses, wildcard: wildcard}, 0, nil
	}
	if hold == goshape.Spliced {
		content, open, uses, wildcard, c, err := e.splicedOf(parent, t, terms, b, name)
		if err != nil || c != 0 {
			return elementOnly{}, c, err
		}
		return elementOnly{mixed: goshape.Mixed(t), content: content, open: open, uses: uses, wildcard: wildcard}, 0, nil
	}
	content, uses, wildcard, c, err := e.heldSequenceOf(parent, t, terms, b, name)
	if err != nil || c != 0 {
		return elementOnly{}, c, err
	}
	return elementOnly{mixed: goshape.Mixed(t), content: content, uses: uses, wildcard: wildcard}, 0, nil
}

// allOf returns the allContent of terms, the contentTerms sequenceOf gives for
// t, a complex type whose content particle's term is an all, with hold its
// answer for that particle, the walk having named t's struct name, of scope
// parent; t's openContent, openContentOf's; the attributeSet and
// attributeWildcard claimedFields gives t under b; and the zero Condition: its
// children what elementChildrenOf gives terms, each one's field, and
// the openContent's child's, the one claimedFields gives, and its held
// claimedFields' heldOccurrence, nil where hold is Spliced. It tests nothing
// itself, so its Condition is that of the first of those three to decline t.
// Its error is the first one's to fail, or a choiceTerm or heldTerm among
// terms, which cos-all-limited clause 2 rules out.
func (e *emitter) allOf(parent scope, t xsd.ComplexType, terms []contentTerm, hold goshape.Hold, b value.Backend, name string) (allContent, *openContent, attributeSet, *attributeWildcard, fastdecline.Condition, error) {
	children, want, grouped, c, err := e.elementChildrenOf(parent, t, terms, b)
	if err != nil || c != 0 {
		return allContent{}, nil, attributeSet{}, nil, c, err
	}
	if grouped {
		return allContent{}, nil, attributeSet{}, nil, 0, fmt.Errorf("element-only or mixed type %s: its content is an all holding a choice, which cos-all-limited clause 2 rules out", name)
	}
	open, c, err := e.openContentOf(t, asParticles(children), b)
	if err != nil || c != 0 {
		return allContent{}, nil, attributeSet{}, nil, c, err
	}
	h, uses, wildcard, fields, c, err := e.claimedFields(t, b, name, hold, e.openWant(t, want, open))
	if err != nil || c != 0 {
		return allContent{}, nil, attributeSet{}, nil, c, err
	}
	for j, child := range children {
		children[j] = fielded(child, fields[j].name)
	}
	return allContent{children: children, held: h}, open.fielded(fields), uses, wildcard, 0, nil
}

// splicedOf returns the splicedSequence of terms, the contentTerms sequenceOf
// gives for t, a complex type whose content sequence it answers Spliced for,
// the walk having named t's struct name, of scope parent; t's openContent,
// openContentOf's; the attributeSet and attributeWildcard claimedUses gives t
// under b; and the zero Condition: its children what particlesOf gives
// terms, each one's field, and the openContent's child's, the one
// claimedUses gives. It tests nothing itself, so its Condition is that of the
// first of those three to decline t, and its error the first one's to fail.
func (e *emitter) splicedOf(parent scope, t xsd.ComplexType, terms []contentTerm, b value.Backend, name string) (splicedSequence, *openContent, attributeSet, *attributeWildcard, fastdecline.Condition, error) {
	children, want, c, err := particlesOf(e, parent, name, e.fieldsBehindText(t, name), terms, goshape.Mixed(t), b)
	if err != nil || c != 0 {
		return splicedSequence{}, nil, attributeSet{}, nil, c, err
	}
	open, c, err := e.openContentOf(t, children, b)
	if err != nil || c != 0 {
		return splicedSequence{}, nil, attributeSet{}, nil, c, err
	}
	uses, wildcard, fields, c, err := e.claimedUses(t, b, "element-only or mixed", name, e.openWant(t, want, open))
	if err != nil || c != 0 {
		return splicedSequence{}, nil, attributeSet{}, nil, c, err
	}
	for j, child := range children {
		children[j] = fielded(child, fields[j].name)
	}
	return splicedSequence{children: children}, open.fielded(fields), uses, wildcard, 0, nil
}

// heldSequenceOf returns the heldSequence of terms, the contentTerms
// sequenceOf gives for t, a complex type whose content sequence it answers
// Occurrence for, the walk having named t's struct name, of scope parent;
// the attributeSet and attributeWildcard heldOf gives t under b; and the
// zero Condition: its children what elementChildrenOf gives terms, each
// one's field the one of S heldOf gives, whose heldOccurrence it holds. A
// choiceTerm among terms declines t on HeldSequenceChoice, since a
// heldSequence's children are elementChild values, its source argued over no
// groupSlot. It gives no openContent, since sequenceOf declines an {open
// content} beside such a sequence. Its other Conditions, and its error, are
// those two's.
func (e *emitter) heldSequenceOf(parent scope, t xsd.ComplexType, terms []contentTerm, b value.Backend, name string) (heldSequence, attributeSet, *attributeWildcard, fastdecline.Condition, error) {
	children, want, grouped, c, err := e.elementChildrenOf(parent, t, terms, b)
	if err != nil || c != 0 {
		return heldSequence{}, attributeSet{}, nil, c, err
	}
	if grouped {
		return heldSequence{}, attributeSet{}, nil, fastdecline.HeldSequenceChoice, nil
	}
	h, uses, wildcard, fields, c, err := e.heldOf(t, b, name, want)
	if err != nil || c != 0 {
		return heldSequence{}, attributeSet{}, nil, c, err
	}
	for j, child := range children {
		children[j] = fielded(child, fields[j].name)
	}
	return heldSequence{children: children, heldOccurrence: h}, uses, wildcard, 0, nil
}

// elementChildrenOf returns, for terms, the contentTerms sequenceOf gives for
// t, a complex type whose struct is of scope parent, the elementChild
// termChildOf gives each under b, its field unset; the Go type of each one's
// field, as childTerm.shaped spells it over what heldType answers; and the
// zero Condition: or no child and grouped true at the first of terms that is a
// choiceTerm or a heldTerm, no elementChild, which its caller answers for,
// where termChildOf admits each one before it. A term termChildOf declines
// declines them all on its Condition, and its error is termChildOf's.
// contentTerm is a closed sum, so the assertion is STYLE T2's sealed-sum
// exception.
func (e *emitter) elementChildrenOf(parent scope, t xsd.ComplexType, terms []contentTerm, b value.Backend) (children []elementChild, want []string, grouped bool, c fastdecline.Condition, err error) {
	for _, term := range terms {
		s, isElement := term.(childTerm)
		if !isElement {
			return nil, nil, true, 0, nil
		}
		child, goType, c, err := e.termChildOf(parent, s, b)
		if err != nil || c != 0 {
			return nil, nil, false, c, err
		}
		children = append(children, child)
		want = append(want, s.shaped(e.heldType(goshape.Mixed(t), child, goType)))
	}
	return children, want, false, 0, nil
}

// heldOf returns the heldOccurrence of the content sequence or all of t, the complex type the walk
// named name, which goshape.ParticleHold answers Occurrence for, occurring as t's content particle
// does, whose particles' fields, and then its open-content field, are of the Go types want
// (openWant), each heldType's in a mixed t; the attributeSet and attributeWildcard claimedUses
// gives t under b; S's fields, which hold the particles'; and the zero Condition: its field is the
// first field of name's struct but Text (fieldsBehindText) and its name S, the Go type that field
// holds by the Shape of that occurrence (particle.step), both read from the walk's record of name
// in e.decls, as choiceContentOf reads a held choice's interface, and S's fields are those
// declFields reads. claimedUses' Condition declines t. Its error is a struct whose walk record has
// no first field, or one not of that shape, which the walk's own shape rules out, or declFields'.
func (e *emitter) heldOf(t xsd.ComplexType, b value.Backend, name string, want []string) (heldOccurrence, attributeSet, *attributeWildcard, []goField, fastdecline.Condition, error) {
	own := e.fieldsBehindText(t, name)
	if len(own) == 0 {
		return heldOccurrence{}, attributeSet{}, nil, nil, 0, fmt.Errorf("element-only or mixed type %s: the walk emitted no struct holding its content group", name)
	}
	content, _ := t.ContentType().(xsd.ElementContent)
	h := heldOccurrence{slot: particle{occurs: content.Particle.Occurs()}}
	prefix := shapedGoType(h.slot.step().shape, "")
	h.name = strings.TrimPrefix(own[0].goType, prefix)
	uses, wildcard, fields, c, err := e.claimedUses(t, b, "element-only or mixed", name, []string{prefix + h.name})
	if err != nil || c != 0 {
		return heldOccurrence{}, attributeSet{}, nil, nil, c, err
	}
	h.slot.field = fields[0].name
	sequence, err := e.declFields("held content group", h.name, want)
	if err != nil {
		return heldOccurrence{}, attributeSet{}, nil, nil, 0, err
	}
	return h, uses, wildcard, sequence, 0, nil
}

// typedTerm is an element declaration read under td, one of its governing types:
// decl; at, where the walk emitted td's Go type for it; and occurs, the
// occurrence its field holds it at.
type typedTerm struct {
	decl   xsd.ElementDeclaration
	td     xsd.TypeDefinition
	at     typePlace
	occurs xsd.Occurs
}

// placed returns s's particle, its field unset.
func (s typedTerm) placed() particle { return particle{name: s.decl.Name(), occurs: s.occurs} }

// element returns the name of the type the walk emitted for s's declaration
// itself, ok true, where s is at an atElement, and ok false for any other, whose
// Go type is s.td's own.
func (e *emitter) element(s typedTerm) (name string, ok bool) {
	if _, isElement := s.at.(atElement); !isElement {
		return "", false
	}
	return e.elements[s.decl.Name()].name, true
}

// scope returns the scope of the struct the walk emitted for t, s's complex type,
// parent as childWithin's: branchScope's for an anonymous one at an atBranch, and
// structScope's for any other, a named type's own among them.
func (s typedTerm) scope(parent scope, t xsd.ComplexType) scope {
	if b, isBranch := s.at.(atBranch); isBranch && t.Name() == (xsd.QName{}) {
		return branchScope(parent, b.governing)
	}
	return structScope(parent, s.decl, t)
}

// typePlace is where the walk emitted the Go type of a typedTerm's type: an
// atParticle, an atElement or an atBranch, sealed by isTypePlace, the sealed sum
// STYLE T2 allows a schema-closed set.
type typePlace interface{ isTypePlace() }

// atParticle is the field of an inline declaration of one governing type.
type atParticle struct{}

// atElement is a top-level declaration of one governing type, whose own type the
// walk names from it (elementType).
type atElement struct{}

// atBranch is the branch struct of governing, one of the two or more governing
// types of a declaration, top-level or not (branchType), whose sealed interface's
// scope is then the parent childWithin is given.
type atBranch struct{ governing goshape.GoverningType }

func (atParticle) isTypePlace() {}
func (atElement) isTypePlace()  {}
func (atBranch) isTypePlace()   {}

// childWithin returns the elementChild of s, a particle in the struct whose
// scope is parent, its field unset, and the Go type each value its field holds
// is of, and the zero Condition: an anyTypeChild where s's governing type is
// xs:anyType itself, inline or by <element ref>, and anyTypeChildOf admits it,
// its goType; a nestedChild where that type is any other complex type and
// nestedChildOf admits it, with the emittedType nestedChildOf gives; and
// otherwise what simpleChildOf gives s; for any other s, the Condition the
// one it calls declines s on.
func (e *emitter) childWithin(parent scope, s typedTerm, b value.Backend) (typedChild, emittedType, fastdecline.Condition, error) {
	if goshape.AnyTypeItself(s.td) {
		raw, c := e.anyTypeChildOf(s)
		if c != 0 {
			return nil, emittedType{}, c, nil
		}
		return raw, emittedType{name: raw.goType}, 0, nil
	}
	if nt, isComplex := s.td.(xsd.ComplexType); isComplex {
		nested, typ, c, err := e.nestedChildOf(parent, s, nt, b)
		if err != nil || c != 0 {
			return nil, emittedType{}, c, err
		}
		return nested, typ, 0, nil
	}
	return e.simpleChildOf(s, b)
}

// termChildOf returns, for t, a particle in the struct whose scope is parent,
// under b, what governedChildOf gives a sequenceTerm, what sumChildOf
// gives a sumTerm and what wildcardChildOf gives a wildcardTerm.
// childTerm is a sealed sum, so the switch is STYLE T2's sealed-sum
// exception; its error is theirs, or that of a t of no arm of it, which the
// sum rules out.
func (e *emitter) termChildOf(parent scope, t childTerm, b value.Backend) (elementChild, emittedType, fastdecline.Condition, error) {
	switch t := t.(type) {
	case sequenceTerm:
		return e.governedChildOf(parent, t, b)
	case sumTerm:
		return e.sumChildOf(parent, t, b)
	case wildcardTerm:
		return e.wildcardChildOf(t, b)
	}
	return nil, emittedType{}, 0, fmt.Errorf("a particle's term is a %T, which no elementChild holds", t)
}

// governedChildOf returns, for s, a particle in the struct whose scope is parent
// or a member of a sumTerm, under b, what tabledChildOf gives one a tableGoverned
// governs and what typedChildOf gives any other, holding what identified gives s's
// declaration, or the Condition of the first of the two that declines s: the one
// place a term's governing type or its {type table} is told apart, and the one that
// asks for the {identity-constraint definitions} of a declaration a particle or a
// member names. governed is a sealed sum, so the switch is STYLE T2's exception.
func (e *emitter) governedChildOf(parent scope, s sequenceTerm, b value.Backend) (soloChild, emittedType, fastdecline.Condition, error) {
	var child soloChild
	var typ emittedType
	var c fastdecline.Condition
	var err error
	switch g := s.governed.(type) {
	case tableGoverned:
		child, typ, c, err = e.tabledChildOf(parent, s, g.selection, b)
	case declaredGoverned:
		child, typ, c, err = e.typedChildOf(parent, s.typed(g.td, s.occurs), b)
	default:
		err = fmt.Errorf("element %s at %s: no governing type was read", s.decl.Name().Display(), s.decl.Loc())
	}
	if err != nil || c != 0 {
		return nil, emittedType{}, c, err
	}
	child, c = identified(s.decl, child)
	if c != 0 {
		return nil, emittedType{}, c, nil
	}
	return child, typ, 0, nil
}

// typedChildOf returns what childWithin gives s, or nillableChildOf where s's
// declaration is nillable (nillableDeclaration).
func (e *emitter) typedChildOf(parent scope, s typedTerm, b value.Backend) (typedChild, emittedType, fastdecline.Condition, error) {
	if nillableDeclaration(s.decl, s.td) {
		return e.nillableChildOf(parent, s, b)
	}
	return e.childWithin(parent, s, b)
}

// nillableChildOf returns the nillableChild of s, a particle in the
// struct whose scope is parent whose declaration is nillable
// (nillableDeclaration), its field unset, the Nillable its field holds
// values of, and the zero Condition, where childWithin gives s, occurring
// exactly once, a content, and nillableWrapOf the wrap over its Go type. Any
// other s is declined on the Condition of the first of those it fails. Its error
// is theirs, or that of a content no Nillable wraps, which nillableDeclaration
// rules out. elementChild is a closed sum, so the assertion is STYLE T2's
// sealed-sum exception.
func (e *emitter) nillableChildOf(parent scope, s typedTerm, b value.Backend) (typedChild, emittedType, fastdecline.Condition, error) {
	once := s
	once.occurs = goshape.ExactlyOnce()
	child, typ, c, err := e.childWithin(parent, once, b)
	if err != nil || c != 0 {
		return nil, emittedType{}, c, err
	}
	content, isContent := child.(nillableContent)
	if !isContent {
		return nil, emittedType{}, 0, fmt.Errorf("element %s at %s: a %T, which no Nillable holds", s.decl.Name().Display(), s.decl.Loc(), child)
	}
	wrap, c, err := e.nillableWrapOf(typ, s.td, b)
	if err != nil || c != 0 {
		return nil, emittedType{}, c, err
	}
	return nillableChild{particle: s.placed(), wrap: wrap, content: fielded(content, contentField)}, emittedType{name: wrap.sum(), sealed: true}, 0, nil
}

// tabledChildOf returns the tabledChild of s, a particle in the struct whose scope
// is parent whose declaration has a {type table} read as table, its field unset,
// the Go type each value its field holds is of, and the zero Condition, where
// childWithin gives s, occurring exactly once, a child under each of its governing
// types, or typedChildOf under its one. Each type is asked, one an xsi:type
// alone can name among them, since codec.Decode decodes no document of a
// declaration it can bind no such type's branch for. Of one governing type, its
// value is a soleType, the type the walk emitted the declaration as with no table;
// of two or more, a typeSum of the sealed interface the walk emitted over them,
// each branch struct the one the interface's record names at the type's position
// and its field the one declFields reads from it, since no nillable declaration
// has two (selectionOf). A type either declines declines s on its Condition, the
// first in slot order, and two branch structs whose fields have one name, on
// TypeTableSharedBranch: codec.Decode declines a pair of them that may hold one Go
// type, and structs whose fields' names differ never are such a pair. Its error is
// theirs or declFields', or a record the walk's own shape rules out, an interface
// of no branch per type.
func (e *emitter) tabledChildOf(parent scope, s sequenceTerm, table selection, b value.Backend) (tabledChild, emittedType, fastdecline.Condition, error) {
	child := tabledChild{particle: s.placed(), selection: table}
	if len(table.types) == 1 {
		sole, typ, c, err := e.typedChildOf(parent, s.typed(table.types[0].Type(), goshape.ExactlyOnce()), b)
		if err != nil || c != 0 {
			return tabledChild{}, emittedType{}, c, err
		}
		child.value = soleType{typ: typ, child: sole}
		return child, typ, 0, nil
	}
	ifc := localScope(parent, s.decl)
	sum := e.emitted[ifc.key()]
	if s.ref {
		ifc, sum = scope{root: elementRoot, path: elementPath(s.decl.Name())}, e.elements[s.decl.Name()]
	}
	names, err := e.declBranches(sum.name, len(table.types))
	if err != nil {
		return tabledChild{}, emittedType{}, 0, fmt.Errorf("element %s at %s: its governing types: %w", s.decl.Name().Display(), s.decl.Loc(), err)
	}
	branches := make([]typeBranch, len(table.types))
	var taken []string
	for i, g := range table.types {
		typed, typ, c, err := e.childWithin(ifc, typedTerm{decl: s.decl, td: g.Type(), at: atBranch{g}, occurs: goshape.ExactlyOnce()}, b)
		if err != nil || c != 0 {
			return tabledChild{}, emittedType{}, c, err
		}
		fields, err := e.declFields("governing type branch", names[i], []string{typ.name})
		if err != nil {
			return tabledChild{}, emittedType{}, 0, err
		}
		if slices.Contains(taken, fields[0].name) {
			return tabledChild{}, emittedType{}, fastdecline.TypeTableSharedBranch, nil
		}
		taken = append(taken, fields[0].name)
		branches[i] = typeBranch{name: names[i], child: fielded(typed, fields[0].name)}
	}
	child.value = typeSum{iface: sum.name, branches: branches}
	return child, sum, 0, nil
}

// sumChildOf returns the sumChild of t, a particle in the struct whose scope is
// parent, its field unset, the sealed interface the walk emitted for t's head,
// e.substitutions', and the zero Condition: per member, in group order, the
// branch struct the interface's record names at its position and the
// memberChild governedChildOf gives the member, its field the one declFields
// reads from that struct. A member governedChildOf declines declines t on its
// Condition, the first in group order. Its error is a record the walk's own
// shape rules out, an interface of no branch per member or a nillableChild,
// whose declaration particleTerms declined on SumMemberNillable, or
// governedChildOf's or declFields'.
func (e *emitter) sumChildOf(parent scope, t sumTerm, b value.Backend) (elementChild, emittedType, fastdecline.Condition, error) {
	ifc := e.substitutions[t.head.Name()]
	names, err := e.declBranches(ifc, len(t.members))
	if err != nil {
		return nil, emittedType{}, 0, fmt.Errorf("element %s at %s: its substitution group: %w", t.head.Name().Display(), t.head.Loc(), err)
	}
	sum := sumChild{particle: particle{occurs: t.occurs}, iface: ifc, branches: make([]sumBranch, len(t.members))}
	for k, s := range t.members {
		child, typ, c, err := e.governedChildOf(parent, s, b)
		if err != nil || c != 0 {
			return nil, emittedType{}, c, err
		}
		member, isMember := child.(memberChild)
		if !isMember {
			return nil, emittedType{}, 0, fmt.Errorf("element %s at %s: %T is no member's child in the substitution group of %s", s.decl.Name().Display(), s.decl.Loc(), child, t.head.Name().Display())
		}
		fields, err := e.declFields("substitution branch", names[k], []string{s.shaped(typ)})
		if err != nil {
			return nil, emittedType{}, 0, err
		}
		sum.branches[k] = sumBranch{name: names[k], child: fielded(member, fields[0].name)}
	}
	return sum, emittedType{name: ifc, sealed: true}, 0, nil
}

// wildcardChildOf returns the wildcardChild of t, its field unset, the
// raw-content struct the walk named for an element, which its field holds
// values of, and the zero Condition, where wildcardDecisionOf, under b,
// decides a child t's wildcard admits; one it reports has neither a match nor
// a name it holds raw is declined on AlternativeNoMatch, and any other on
// wildcardDecisionOf's Condition.
func (e *emitter) wildcardChildOf(t wildcardTerm, b value.Backend) (elementChild, emittedType, fastdecline.Condition, error) {
	decision, c, err := e.wildcardDecisionOf(t.seat.within, t.wildcard, particlePlace, e.attributesTo(t.seat), b)
	switch {
	case err != nil, c != 0:
		return nil, emittedType{}, c, err
	case decision == nil:
		return nil, emittedType{}, fastdecline.AlternativeNoMatch, nil
	}
	return wildcardChild{particle: particle{occurs: t.occurs}, decision: decision}, emittedType{name: e.raw.element}, 0, nil
}

// openAttributes returns the function wildcardDecisionOf asks of the {open
// content} of t, started being the names the start cases of t's particles admit
// (startNames). It reports whether a Matcher of t attributes to the {open
// content} one of matcherRun children of name, in either of two runs, those
// children alone and behind one child of each of started: a name so taken once
// is admitted wherever no particle takes it, since cvc-wildcard (§3.10.4.1)
// reads no position. One a particle takes each time is reported false, which
// leaves undecided a child codec.Decode may decode; so is one namesAbstract
// reports of the declarations t contains, whether or not started holds it; and
// so is every name of a t of no Matcher, which sequenceOf declines on
// ContentNoMatcher. Attribution is a closed sum, so the assertion is STYLE T2's
// sealed-sum exception.
func (e *emitter) openAttributes(t xsd.ComplexType, started []xsd.QName) func(name xsd.QName) (bool, fastdecline.Condition) {
	contained := e.schema.ContainedElementDeclarations(t)
	return func(name xsd.QName) (bool, fastdecline.Condition) {
		if namesAbstract(contained, name) {
			return false, 0
		}
		for _, ahead := range [][]xsd.QName{nil, started} {
			m, ok := e.schema.ContentMatcher(t)
			if !ok {
				return false, 0
			}
			for _, n := range ahead {
				m.Next(n)
			}
			for range matcherRun {
				a, _ := m.Next(name)
				if _, isOpen := a.(*xsd.OpenContent); isOpen {
					return true, 0
				}
			}
		}
		return false, 0
	}
}

// openContentOf returns the openContent of t's {open content}, its child's
// field unset, and the zero Condition, nil where t has none, t a type
// sequenceOf admits whose particles are children: its child decided by
// wildcardDecisionOf, under b, asked by openAttributes. A strict {wildcard}
// with neither a match nor a name it holds raw is declined on
// OpenContentNoMatch. Its error is wildcardDecisionOf's.
func (e *emitter) openContentOf(t xsd.ComplexType, children []contentParticle, b value.Backend) (*openContent, fastdecline.Condition, error) {
	content, _ := t.ContentType().(xsd.ElementContent)
	if content.OpenContent == nil {
		return nil, 0, nil
	}
	decision, c, err := e.wildcardDecisionOf(t, content.OpenContent.Wildcard(), openContentPlace, e.openAttributes(t, startNames(children)), b)
	switch {
	case err != nil, c != 0:
		return nil, c, err
	case decision == nil:
		return nil, fastdecline.OpenContentNoMatch, nil
	}
	occurs, err := xsd.NewUnboundedOccurs(xsderr.Loc{}, 0)
	if err != nil {
		return nil, 0, err
	}
	return &openContent{mode: content.OpenContent.Mode(), child: wildcardChild{particle: particle{occurs: occurs}, decision: decision}}, 0, nil
}

// openWant returns want, the Go types of the fields of a type's particles,
// those of the type t, followed, where open is not nil, by that of its
// open-content field, a slice of what heldType gives its child.
func (e *emitter) openWant(t xsd.ComplexType, want []string, open *openContent) []string {
	if open == nil {
		return want
	}
	return append(want, shapedGoType(open.child.step().shape, e.heldType(goshape.Mixed(t), open.child, emittedType{name: e.raw.element}).name))
}

// fielded returns o, its child's field set to that of the last of fields, those
// openWant's Go types are of, nil where o is nil.
func (o *openContent) fielded(fields []goField) *openContent {
	if o == nil {
		return nil
	}
	return &openContent{mode: o.mode, child: fielded(o.child, fields[len(fields)-1].name)}
}

// startNames returns the expanded name each start case childCases renders for
// children admits, in order: a soloChild's own, each of a sumChild's members'
// and each of a groupSlot's alternatives'; a wildcardChild, an all's, which
// has no name, adds none. contentParticle is a sealed sum, so the switch is
// STYLE T2's sealed-sum exception.
func startNames(children []contentParticle) []xsd.QName {
	var names []xsd.QName
	for _, c := range children {
		switch c := c.(type) {
		case soloChild:
			names = append(names, c.occurrence().name)
		case sumChild:
			names = append(names, startNames(c.members())...)
		case groupSlot:
			names = append(names, startNames(branchChildren(c.alternatives()))...)
		}
	}
	return names
}

// fielded returns c with its field set to field, its arm, and so the
// interface C it is held as, unchanged. contentParticle is a sealed sum, so
// the switch is STYLE T2's sealed-sum exception, and each arm's value is a C,
// since c's arm is, so the assertion holds.
func fielded[C contentParticle](c C, field string) C {
	var set any
	switch p := any(c).(type) {
	case leafChild:
		p.field = field
		set = p
	case unionChild:
		p.field = field
		set = p
	case anyTypeChild:
		p.field = field
		set = p
	case wildcardChild:
		p.field = field
		set = p
	case nestedChild:
		p.field = field
		set = p
	case nillableChild:
		p.field = field
		set = p
	case tabledChild:
		p.field = field
		set = p
	case sumChild:
		p.field = field
		set = p
	case choiceSlot:
		p.field = field
		set = p
	case sequenceSlot:
		p.field = field
		set = p
	}
	s, _ := set.(C)
	return s
}

// anyTypeChildOf returns the anyTypeChild of s, whose governing type is
// xs:anyType itself, its field unset, and the zero Condition, or
// anyTypeConstraint's where that declines s's declaration: its goType the
// raw-content struct AnyType for an inline declaration and, for an s whose ref
// is true, the type the walk emitted over it for that top-level declaration,
// which e.elements holds.
func (e *emitter) anyTypeChildOf(s typedTerm) (anyTypeChild, fastdecline.Condition) {
	if c := anyTypeConstraint(s.decl); c != 0 {
		return anyTypeChild{}, c
	}
	child := anyTypeChild{particle: s.placed(), goType: e.raw.anyType}
	if name, isElement := e.element(s); isElement {
		child.goType = name
	}
	return child, 0
}

// nestedChildOf returns the nestedChild of s, a particle in the struct whose scope is parent, whose
// governing type is t, a complex type, named or anonymous, its field unset, the emittedType the walk
// recorded for t, which carries whether it is a choice's sealed interface (goshape.ChoiceRoot), and the
// zero Condition, where the package doc's "# The Emitter seam" admits t for a nested child: its type's
// name read from the walk's own record, e.elements for the top-level declaration of an s whose ref is
// true, and, for an inline declaration, e.emitted at the key of structScope's scope for t
// under parent, the path the walk named t's struct by; a nestedType of s's own holding a
// nestedSimple where t's content is simple and simpleContentOf admits t, whose answer reads s's
// declaration; and otherwise nestedTypeOf's, which every particle of that struct shares, one
// closing may still decline (nestedTable.close). mixedConstraint is asked of s's declaration
// first, as fastFunction asks it of a document element's, and declines a fixed one of a mixed
// t on ConstraintFixedMixed. The content type is a closed sum, so the assertion is STYLE
// T2's sealed-sum exception. Any other s is declined on the Condition of the first test it
// fails. t is never xs:anyType itself, which childWithin gives an anyTypeChild before it calls
// nestedChildOf. Its error is a t the walk's record holds no struct for, never a decline, since the walk
// that emitted the particle's field rules it out, or that of a function it calls. Every lookup is by key,
// never a range (STYLE D2).
func (e *emitter) nestedChildOf(parent scope, s typedTerm, t xsd.ComplexType, b value.Backend) (nestedChild, emittedType, fastdecline.Condition, error) {
	if c := mixedConstraint(s.decl, t); c != 0 {
		return nestedChild{}, emittedType{}, c, nil
	}
	nestedScope := s.scope(parent, t)
	typ, stored := e.emitted[nestedScope.key()]
	if _, isElement := s.at.(atElement); isElement {
		typ, stored = e.elements[s.decl.Name()]
	}
	if !stored {
		return nestedChild{}, emittedType{}, 0, fmt.Errorf("element %s at %s: the walk stored no struct for its complex type %s", s.decl.Name().Display(), s.decl.Loc(), typeName(t))
	}
	if simple, isSimple := t.ContentType().(xsd.SimpleContent); isSimple {
		held, c, err := e.simpleContentOf(s.decl, t, simple, b, typ.name)
		if err != nil || c != 0 {
			return nestedChild{}, emittedType{}, c, err
		}
		return nestedChild{particle: s.placed(), typ: &nestedType{content: nestedSimple{name: typ.name, simpleContent: held}}}, typ, 0, nil
	}
	nested, c, err := e.nestedTypeOf(nestedScope, t, b, typ)
	if err != nil || c != 0 {
		return nestedChild{}, emittedType{}, c, err
	}
	return nestedChild{particle: s.placed(), typ: nested}, typ, 0, nil
}

// nestedTypeOf returns the nestedType, in e.admission.nested, of the struct the
// walk recorded as typ, of scope own, emitted for t, a complex type of content
// other than simple, and the zero Condition where nestedVarietyOf admits it,
// or nil and the Condition it declines on. It walks each struct once: it stores
// the type ahead of that walk, so that a particle of t met below gets the same
// nestedType, its content still nil, and takes t as admitted, as scopedType
// stores a type before its body is walked. Its error is nestedVarietyOf's.
func (e *emitter) nestedTypeOf(own scope, t xsd.ComplexType, b value.Backend, typ emittedType) (*nestedType, fastdecline.Condition, error) {
	table := e.admission.nested
	if nested, stored := table.types[typ.name]; stored {
		if c := table.declined[nested]; c != 0 {
			return nil, c, nil
		}
		return nested, 0, nil
	}
	nested := &nestedType{}
	table.types[typ.name] = nested
	table.stored = append(table.stored, typ.name)
	content, c, err := e.nestedVarietyOf(own, t, b, typ)
	if err != nil {
		return nil, 0, err
	}
	if c != 0 {
		table.decline(nested, c)
		return nil, c, nil
	}
	nested.content = content
	return nested, 0, nil
}

// nestedVarietyOf returns the content of t, a complex type of content other than simple whose
// struct, of scope parent, the walk recorded as typ, as a nested child's type holds it, and the
// zero Condition: a nestedEmpty where t's content is empty ({variety} empty) and claimedUses
// admits its {attribute uses} under b, its wildcard the attributeWildcard claimedUses gives; a
// nestedChoice where t's content particle's term is a choice (contentGroup) and choiceOf and
// choiceContentOf admit t, sealed where the walk's record is, its branches, heldChoice and uses
// choiceContentOf's; a nestedFlattened, its reach, uses and wildcard flattenedReachOf's,
// where choiceOf, or sequenceOf for any other term, answers Flattened; and otherwise a nestedContent
// where sequenceOf admits t's content: of an all, of what allOf gives; of a sequence, where it answers
// Spliced, of what splicedOf gives, and where it answers Occurrence, of what heldSequenceOf
// gives, with no open. The content type is a closed sum, so the assertion is STYLE T2's
// sealed-sum exception. Any other t is declined on the Condition of the first test it fails. Its error
// is that of a function it calls.
func (e *emitter) nestedVarietyOf(parent scope, t xsd.ComplexType, b value.Backend, typ emittedType) (nestedVariety, fastdecline.Condition, error) {
	var nested nestedVariety
	_, empty := t.ContentType().(xsd.EmptyContent)
	content, err := e.contentGroup("complex type "+typeName(t), t)
	if err != nil {
		return nil, 0, err
	}
	switch {
	case empty:
		uses, wildcard, _, c, err := e.claimedUses(t, b, "empty-content", typ.name, nil)
		if err != nil || c != 0 {
			return nil, c, err
		}
		nested = nestedEmpty{name: typ.name, uses: uses, wildcard: wildcard}
	case content != nil && content.group.Compositor() == xsd.CompositorChoice:
		terms, hold, c, err := e.choiceOf(t, b)
		if err != nil || c != 0 {
			return nil, c, err
		}
		if hold == goshape.Flattened {
			nested, c, err = e.nestedFlattenedOf(parent, t, b, typ.name)
			if err != nil || c != 0 {
				return nil, c, err
			}
			break
		}
		branches, held, uses, c, err := choiceContentOf(e, parent, t, terms, b, typ.name, typ.sealed)
		if err != nil || c != 0 {
			return nil, c, err
		}
		nested = nestedChoice{name: typ.name, branches: branches, held: held, uses: uses}
	default:
		terms, compositor, hold, c, err := e.sequenceOf(t, b)
		if err != nil || c != 0 {
			return nil, c, err
		}
		if hold == goshape.Flattened {
			nested, c, err = e.nestedFlattenedOf(parent, t, b, typ.name)
			if err != nil || c != 0 {
				return nil, c, err
			}
			break
		}
		if compositor == xsd.CompositorAll {
			all, open, uses, wildcard, c, err := e.allOf(parent, t, terms, hold, b, typ.name)
			if err != nil || c != 0 {
				return nil, c, err
			}
			nested = nestedContent{mixed: goshape.Mixed(t), name: typ.name, content: all, open: open, uses: uses, wildcard: wildcard}
			break
		}
		if hold == goshape.Spliced {
			sequence, open, uses, wildcard, c, err := e.splicedOf(parent, t, terms, b, typ.name)
			if err != nil || c != 0 {
				return nil, c, err
			}
			nested = nestedContent{mixed: goshape.Mixed(t), name: typ.name, content: sequence, open: open, uses: uses, wildcard: wildcard}
			break
		}
		sequence, uses, wildcard, c, err := e.heldSequenceOf(parent, t, terms, b, typ.name)
		if err != nil || c != 0 {
			return nil, c, err
		}
		nested = nestedContent{mixed: goshape.Mixed(t), name: typ.name, content: sequence, uses: uses, wildcard: wildcard}
	}
	return nested, 0, nil
}

// nestedFlattenedOf returns the nestedFlattened of t, a nested type the walk
// named name, whose struct's scope is parent and whose content particle
// goshape.ParticleHold answers Flattened for: what flattenedReachOf gives t
// under b.
func (e *emitter) nestedFlattenedOf(parent scope, t xsd.ComplexType, b value.Backend, name string) (nestedFlattened, fastdecline.Condition, error) {
	reach, uses, wildcard, c, err := e.flattenedReachOf(parent, t, b, name)
	return nestedFlattened{name: name, reach: reach, uses: uses, wildcard: wildcard}, c, err
}

// claimedFields returns, for t, a type of element-only or mixed content the
// walk named name, whose particles' fields are of the Go types want, what
// claimedUses gives where hold, sequenceOf's answer for its content particle,
// is Spliced, the heldOccurrence nil, and otherwise the heldOccurrence and what
// else heldOf gives, the fields then S's.
func (e *emitter) claimedFields(t xsd.ComplexType, b value.Backend, name string, hold goshape.Hold, want []string) (*heldOccurrence, attributeSet, *attributeWildcard, []goField, fastdecline.Condition, error) {
	if hold == goshape.Spliced {
		uses, wildcard, fields, c, err := e.claimedUses(t, b, "element-only or mixed", name, want)
		return nil, uses, wildcard, fields, c, err
	}
	h, uses, wildcard, fields, c, err := e.heldOf(t, b, name, want)
	if err != nil || c != 0 {
		return nil, attributeSet{}, nil, nil, c, err
	}
	return &h, uses, wildcard, fields, 0, nil
}

// simpleChildOf returns the elementChild of s, a particle whose governing
// type is no complex type, its field unset, the Go type each value its field
// holds is of, and the zero Condition: a unionChild where that type is a
// simple type of {variety} union and unionChildOf admits s, its goType,
// sealed; and otherwise a leafChild where leafChildOf admits s, its
// goType; any other s is declined on the Condition of the one
// it calls. It is the one {variety} test childWithin makes, so
// neither sends a union to leafChildOf. {variety} is a closed sum, so the
// assertion is STYLE T2's sealed-sum exception.
func (e *emitter) simpleChildOf(s typedTerm, b value.Backend) (typedChild, emittedType, fastdecline.Condition, error) {
	if st, isSimple := s.td.(*xsd.SimpleType); isSimple {
		variety, err := st.Variety(e.schema)
		if err != nil {
			return nil, emittedType{}, 0, err
		}
		if _, isUnion := variety.(xsd.Union); isUnion {
			u, c, err := e.unionChildOf(s, st, b)
			if err != nil || c != 0 {
				return nil, emittedType{}, c, err
			}
			return u, emittedType{name: u.goType, sealed: true}, 0, nil
		}
	}
	leaf, c, err := e.leafChildOf(s, b)
	if err != nil || c != 0 {
		return nil, emittedType{}, c, err
	}
	return leaf, emittedType{name: leaf.goType}, 0, nil
}

// leafChildOf returns the leafChild of s, its field unset, and the zero
// Condition, where leafValueOf admits s's governing type and constrainedValue
// its declaration under b: its goType valueType's for an inline declaration
// and, for an s whose ref is true, the type the walk emitted for that
// top-level declaration, which e.elements holds, converted where that is
// another type; valueType's error is its own. Any other s is declined on the
// Condition of the first that declines it, and a converted one whose value
// plays idIdentity or idrefIdentity on LeafChildID or LeafChildIDREF.
func (e *emitter) leafChildOf(s typedTerm, b value.Backend) (leafChild, fastdecline.Condition, error) {
	v, c, err := e.leafValueOf(s.td, b)
	if err != nil || c != 0 {
		return leafChild{}, c, err
	}
	v, when, c, err := e.constrainedValue(s.decl, v, b)
	if err != nil || c != 0 {
		return leafChild{}, c, err
	}
	declared, err := e.valueType(v)
	if err != nil {
		return leafChild{}, 0, err
	}
	child := leafChild{particle: s.placed(), value: v, whenEmpty: when, goType: declared}
	if name, isElement := e.element(s); isElement {
		child.goType, child.converted = name, name != declared
	}
	if child.converted && v.plays(idIdentity) {
		return leafChild{}, fastdecline.LeafChildID, nil
	}
	if child.converted && v.plays(idrefIdentity) {
		return leafChild{}, fastdecline.LeafChildIDREF, nil
	}
	return child, 0, nil
}

// unionChildOf returns the unionChild of s, a particle whose governing type
// st is a simple type of {variety} union, its field unset, and the zero
// Condition, where unionLeafOf admits st under b, whatever its identity roles,
// and constrainedUnion its declaration. Any other s is declined on
// unionLeafOf's Condition, or on constrainedUnion's. Its goType is the union's
// iface for an inline declaration and, for an s whose ref is true, the type the
// walk emitted for that top-level declaration, which e.elements holds.
func (e *emitter) unionChildOf(s typedTerm, st *xsd.SimpleType, b value.Backend) (unionChild, fastdecline.Condition, error) {
	u, c, err := e.unionLeafOf(st, b)
	if err != nil || c != 0 {
		return unionChild{}, c, err
	}
	u, when, c, err := e.constrainedUnion(s.decl, u, b)
	if err != nil || c != 0 {
		return unionChild{}, c, err
	}
	child := unionChild{particle: s.placed(), unionLeaf: u, whenEmpty: when, goType: u.iface}
	if name, isElement := e.element(s); isElement {
		child.goType = name
	}
	return child, 0, nil
}

// contentTerm is one particle of a content sequence or all sequenceOf admits, a
// spliced nested group's in its place: a childTerm, an element or a wildcard
// particle, a choiceTerm, a nested choice, or a heldTerm, a nested sequence
// held by its occurrence, sealed by isContentTerm, the sealed sum STYLE T2
// allows a schema-closed set.
type contentTerm interface {
	isContentTerm()
}

// alternativeTerm is one alternative of a choice choiceOf admits or of a
// choiceTerm: a childTerm, or a groupTerm, of a model group, sealed by
// isAlternativeTerm, the sealed sum STYLE T2 allows a schema-closed set. Which of
// the two it is cannot be read from its particles: a sequence of one element
// particle and that particle itself give the same.
type alternativeTerm interface {
	// particles returns the contentTerm of each particle the alternative's
	// branch struct holds, in order: a childTerm itself alone.
	particles() []contentTerm
	isAlternativeTerm()
}

// groupTerm is an alternativeTerm whose {term} is a model group, inline or named
// by a <group ref>: terms, never empty, those sequenceTerms gives its particle at
// the occurrence goshape.BranchOccurs gives it, a sequence's own particles, or
// one choiceTerm. Only alternativeTerms constructs one.
type groupTerm struct {
	terms []contentTerm
}

func (groupTerm) isAlternativeTerm() {}

func (t groupTerm) particles() []contentTerm { return t.terms }

// childTerm is one element or wildcard particle of a sequence or all sequenceOf
// admits, or one alternative of a choice choiceOf admits or of a choiceTerm: a
// sequenceTerm, of one element declaration, a sumTerm, of a substitution group,
// or a wildcardTerm, of a wildcard, sealed by isChildTerm, the sealed sum STYLE
// T2 allows a schema-closed set. Only particleDeclaration constructs one.
type childTerm interface {
	contentTerm
	alternativeTerm
	// shaped returns the Go type of the field of the term whose values are of
	// typ, a sealed interface where typ is sealed: the one occursGoType, the
	// walk's own spelling, gives typ at the term's occurrence, so a sealed typ
	// is held bare, not by a pointer, at an occurrence of {min occurs} 0 and
	// {max occurs} 1.
	shaped(typ emittedType) string
	isChildTerm()
}

// choiceTerm is a particle of a content sequence, or of a groupTerm, whose term
// is a choice "# Particles" does not flatten (goshape.ParticleHold answers
// OnceChoice or Occurrence): alternatives, what alternativeTerms gives its
// {particles}; and occurs, its occurrence, as emptiableOccurs lowers it where
// the choice is emptiable (xsd.Schema.ParticleEmptiable).
type choiceTerm struct {
	alternatives []alternativeTerm
	occurs       xsd.Occurs
}

func (choiceTerm) isContentTerm() {}

// heldTerm is a particle of a content sequence, or of a groupTerm, whose term is
// a sequence "# Particles" holds by its occurrence (goshape.ParticleHold answers
// Occurrence): terms, those sequenceTerms gives its {particles}, and occurs, its
// occurrence, whose {min occurs} no emptiable one lowers, "# Particles" splicing
// or flattening each.
type heldTerm struct {
	terms  []contentTerm
	occurs xsd.Occurs
}

func (heldTerm) isContentTerm() {}

// sequenceTerm is a childTerm of one element declaration, or one member of a
// sumTerm: the element declaration particleDeclaration gives for its {term} or
// for the member, ref true where that is a top-level one an <element ref> names
// or names the head of, governed, what admissible gives that declaration, and the
// occurrence its field holds it at, a sequence particle's own, an
// alternative's as goshape.BranchOccurs raises it, and that of a particle of a
// flattened content and of a member, whose field is its branch struct's,
// exactly once.
type sequenceTerm struct {
	decl     xsd.ElementDeclaration
	ref      bool
	governed governed
	occurs   xsd.Occurs
}

func (sequenceTerm) isContentTerm()     {}
func (sequenceTerm) isAlternativeTerm() {}
func (sequenceTerm) isChildTerm()       {}

func (s sequenceTerm) particles() []contentTerm { return []contentTerm{s} }

// placed returns s's particle, its field unset.
func (s sequenceTerm) placed() particle {
	return particle{name: s.decl.Name(), occurs: s.occurs}
}

// typed returns s under td, its declaration's one governing type, occurring as
// occurs.
func (s sequenceTerm) typed(td xsd.TypeDefinition, occurs xsd.Occurs) typedTerm {
	if s.ref {
		return typedTerm{decl: s.decl, td: td, at: atElement{}, occurs: occurs}
	}
	return typedTerm{decl: s.decl, td: td, at: atParticle{}, occurs: occurs}
}

func (s sequenceTerm) shaped(typ emittedType) string {
	goType, _ := occursGoType(typ, s.occurs)
	return goType
}

// sumTerm is a childTerm whose {term} is an <element ref> to the head of a
// substitution group whose field holds a sealed interface
// (goshape.SubstitutionSum): head, the declaration the ref names, {abstract}
// true or not, none of whose own properties but its name is read where it is
// abstract; members, the sequenceTerm of each declaration SubstitutionSum
// returns, in group order, none where it returns none; and the occurrence of
// the particle, as a sequenceTerm's, which counts every member's children
// together (cvc-accept clause 2).
type sumTerm struct {
	head    xsd.ElementDeclaration
	members []sequenceTerm
	occurs  xsd.Occurs
}

func (sumTerm) isContentTerm()     {}
func (sumTerm) isAlternativeTerm() {}
func (sumTerm) isChildTerm()       {}

func (t sumTerm) particles() []contentTerm { return []contentTerm{t} }

func (t sumTerm) shaped(typ emittedType) string {
	goType, _ := occursGoType(typ, t.occurs)
	return goType
}

// wildcardTerm is a childTerm whose {term} is a wildcard: wildcard; seat, where
// its particle stands, by which attributesTo asks what names are the
// particle's; and the occurrence its field holds it at, as a sequenceTerm's.
type wildcardTerm struct {
	wildcard xsd.Wildcard
	seat     wildcardSeat
	occurs   xsd.Occurs
}

// wildcardSeat is where a wildcard particle, or a group on the way to it,
// stands in the content model of a complex type, by which attributesTo asks a
// Matcher of the particle: within, that type; order, what of the content model
// precedes the particle's children; and path, its position as
// xsd.Matcher.NextParticle reports one, the index in each group's {particles}
// from the content particle's own group down, a group named by a <group ref>
// like one inline, and none of that own group. A nil order is invalid, so each
// literal names an arm.
type wildcardSeat struct {
	within xsd.ComplexType
	order  seatOrder
	path   []int
}

// seatOrder is how the particles around a wildcardSeat bear on what a Matcher
// is asked of the wildcard: an inOrder or an interleaved, sealed by
// isSeatOrder, the sealed sum STYLE T2 allows a schema-closed set.
type seatOrder interface{ isSeatOrder() }

// inOrder is the seatOrder of a wildcard no all holds: ahead, the contentTerms
// of the particles ahead of it in a content sequence or in a model group
// alternative of a choice, a spliced group's in its place, none in a content
// choice's own {particles}, where an alternative follows no other.
type inOrder struct{ ahead []contentTerm }

func (inOrder) isSeatOrder() {}

// interleaved is the seatOrder of an all's wildcard, whose children stand
// anywhere among the other particles' (§3.8.4.1.3), so that none is ahead.
type interleaved struct{}

func (interleaved) isSeatOrder() {}

// at returns the seat of the particle at index i of the group s is the seat of,
// order the same, and nil where s is nil, which admits no wildcard.
func (s *wildcardSeat) at(i int) *wildcardSeat {
	if s == nil {
		return nil
	}
	inner := *s
	inner.path = append(slices.Clone(s.path), i)
	return &inner
}

// behind returns s behind the particles terms too, after its own ahead, s
// itself where it is interleaved, and nil where s is nil. seatOrder is a sealed
// sum, so the assertion is STYLE T2's sealed-sum exception.
func (s *wildcardSeat) behind(terms []contentTerm) *wildcardSeat {
	if s == nil {
		return nil
	}
	o, ordered := s.order.(inOrder)
	if !ordered {
		return s
	}
	moved := *s
	moved.order = inOrder{ahead: slices.Concat(o.ahead, terms)}
	return &moved
}

func (wildcardTerm) isContentTerm()     {}
func (wildcardTerm) isAlternativeTerm() {}
func (wildcardTerm) isChildTerm()       {}

func (t wildcardTerm) particles() []contentTerm { return []contentTerm{t} }

func (t wildcardTerm) shaped(typ emittedType) string {
	goType, _ := occursGoType(typ, t.occurs)
	return goType
}

// contentTracked returns the zero Condition where t, a complex type of
// element-only or mixed content, has an xsd.Matcher
// (xsd.Schema.ContentMatcher), and ContentNoMatcher where it has none:
// codec.Decode decodes no document whose element such a t governs, its content
// model being too wide for a Matcher to track, so no decode function decides
// one. sequenceOf and choiceOf ask it of every t they admit, a spliced content
// sequence's among them, whose nested model group may repeat too many times.
func (e *emitter) contentTracked(t xsd.ComplexType) fastdecline.Condition {
	if _, ok := e.schema.ContentMatcher(t); !ok {
		return fastdecline.ContentNoMatcher
	}
	return 0
}

// sequenceOf returns the contentTerm of each particle of t's content, in
// {particles} order, a spliced nested group's in its place, the {compositor} of
// its content particle's term, sequence or all, how the walk holds that particle
// (goshape.ParticleHold), and the zero Condition, where t, read from its
// finalized component, is of element-only or mixed content in the shape the
// package doc's "# The Emitter seam" admits: its content particle's term a
// sequence or an all, of any number of particles, none included, and, where
// that is not Spliced, no {open content}, which openContentOf reads of a
// Spliced one; either not Flattened, its particles ones sequenceTerms admits,
// at heldPlace where it answers Occurrence and at sequencePlace otherwise, a
// wildcard among them only of an all, or of a sequence with no {open content},
// or Flattened, a sequence, since an all occurs at most once (cos-all-limited
// clause 1.2) and "# Particles" flattens no such group but a choice, none of its
// particles' terms a model group (holdsGroup), inline or by <group ref>, no
// contentTerm returned then, since flattenedReachOf reads its particles; and
// contentTracked. The Hold is Spliced for a particle occurring exactly once, and
// Occurrence for any other neither Spliced nor Flattened; any other t is
// declined on the Condition of the first test it fails, the hold tested after
// the term, whose model group ParticleHold reads, and contentTracked last, so
// that a <group ref> naming no definition is an error first. It never meets a t
// whose term is a choice, which fastFunction and nestedVarietyOf send to
// choiceOf. Its error is a t of empty or simple content, which fastFunction and
// nestedVarietyOf give functions of their own, contentGroup's, ParticleHold's,
// naming t, or sequenceTerms', which is given t's name and Loc, or a particle
// ParticleHold neither splices nor flattens whose field ParticleShape gives
// neither a pointer nor a slice, which {max occurs} 0, declined by the walk,
// and "# Particles", splicing every sequence occurring exactly once, rule out.
func (e *emitter) sequenceOf(t xsd.ComplexType, b value.Backend) ([]contentTerm, xsd.Compositor, goshape.Hold, fastdecline.Condition, error) {
	subject := "complex type " + typeName(t)
	content, isElement := t.ContentType().(xsd.ElementContent)
	if !isElement {
		return nil, 0, 0, 0, fmt.Errorf("%s at %s: its {content type} of {variety} %s reached sequenceOf", subject, t.Loc(), t.ContentType().Variety())
	}
	p, err := e.contentGroup(subject, t)
	if err != nil {
		return nil, 0, 0, 0, err
	}
	hold, err := goshape.ParticleHold(e.schema, p.group, p.occurs)
	if err != nil {
		return nil, 0, 0, 0, fmt.Errorf("%s at %s: %w", subject, t.Loc(), err)
	}
	if hold != goshape.Spliced && content.OpenContent != nil {
		return nil, 0, 0, fastdecline.SequenceUnsplicedOpenContent, nil
	}
	if hold == goshape.Flattened {
		holds, err := e.holdsGroup(subject, t.Loc(), p.group)
		if err != nil {
			return nil, 0, 0, 0, err
		}
		if holds {
			return nil, 0, 0, fastdecline.SequenceFlattenedGroup, nil
		}
		return nil, p.group.Compositor(), hold, e.contentTracked(t), nil
	}
	// Beside an {open content}, a child a sequence's wildcard particle takes but
	// whose name wildcardDecisionOf refuses it would reach the {open content}'s
	// case, so no wildcard there has a seat; allSource's claimCase bars such a
	// child of an all's.
	var seat *wildcardSeat
	switch {
	case p.group.Compositor() == xsd.CompositorAll:
		seat = &wildcardSeat{within: t, order: interleaved{}}
	case content.OpenContent == nil:
		seat = &wildcardSeat{within: t, order: inOrder{}}
	}
	place := sequencePlace
	if hold == goshape.Occurrence {
		place = heldPlace
	}
	terms, c, err := e.sequenceTerms(subject, t.Loc(), p.group.Particles(), 0, seat, place, b)
	if err != nil || c != 0 {
		return nil, 0, 0, c, err
	}
	if shape, _ := goshape.ParticleShape(p.occurs, false); hold == goshape.Occurrence && shape != goshape.Pointer && shape != goshape.Slice {
		return nil, 0, 0, 0, fmt.Errorf("%s at %s: goshape.ParticleHold holds a content sequence whose occurrences goshape.ParticleShape gives neither a pointer nor a slice", subject, t.Loc())
	}
	return terms, p.group.Compositor(), hold, e.contentTracked(t), nil
}

// holdsGroup reports whether the {term} of one of group's particles is a model
// group (modelGroupTerm), inline or by <group ref>: the test sequenceOf and
// choiceOf make of a content particle "# Particles" flattens. Its error is
// modelGroupTerm's, naming subject and loc, those of the complex type whose
// content group is.
func (e *emitter) holdsGroup(subject string, loc xsderr.Loc, group xsd.ModelGroup) (bool, error) {
	for _, p := range group.Particles() {
		_, isGroup, err := e.modelGroupTerm(subject, loc, p.Term())
		if err != nil || isGroup {
			return isGroup, err
		}
	}
	return false, nil
}

// groupPlace is where a nested model group sits among the groups of one
// complex type, which decides the occurrences sequenceTerms admits it held by.
// The zero value is invalid (STYLE T1).
type groupPlace uint8

const (
	// sequencePlace is a place in a content sequence or all, no choice and
	// no group held by its occurrence around it.
	sequencePlace groupPlace = iota + 1
	// branchPlace is a place in an alternative of a choice, no group held by
	// its occurrence around it.
	branchPlace
	// heldPlace is a place inside a group held by its occurrence
	// (goshape.ParticleHold answers Occurrence), the content particle or a
	// nested one, at any depth but no element's own type entered.
	heldPlace
)

// alternative returns the place of an alternative of a choice at p.
func (p groupPlace) alternative() groupPlace {
	if p == heldPlace {
		return heldPlace
	}
	return branchPlace
}

// sequenceTerms returns the contentTerm of each of particles, a sequence's or
// an all's {particles}, or the one particle alternativeTerms gives of a model
// group alternative, in order, and the zero Condition, where the package doc's
// "# The Emitter seam" admits each: a particle whose term is no model group
// (modelGroupTerm) is one particleTerms admits, at its own occurrence; and a
// particle whose term is a model group is either a sequence, or, in an all, an
// all, "# Particles" splices (goshape.ParticleHold answers Spliced), whose own
// particles, none included, sequenceTerms admits in its place, so that they
// join the enclosing terms in {particles} order, or a choice ParticleHold does
// not flatten (OnceChoice, or Occurrence where place admits it), one choiceTerm
// of the alternatives alternativeTerms admits, or a sequence it answers
// Occurrence for, where place admits it, one heldTerm of the terms
// sequenceTerms admits at heldPlace. place, where particles sit, admits a group
// held by its occurrence at sequencePlace, and at branchPlace where its {max
// occurs} is 1, since choiceLeaf's after models no group that repeats below a
// choice, and never at heldPlace, where codec.Decode refuses the type (codec's
// "# What decodes"). seat is the wildcardSeat of the group whose {particles}
// particles are from the index first on, nil where no wildcard among them is
// admitted, those of a sequence in a type with an {open content}; a wildcard's
// is behind each term ahead of it in the enclosing sequences
// (wildcardSeat.behind), and inside a nested group held by its occurrence, at
// any depth, none is admitted. A spliced sequence's language is its particles'
// in order (§3.8.4.1.1, cvc-accept clause 3 with n 1, or, for one with {min
// occurs} 0, emptiable, its absence and its empty match one sequence), a
// spliced all's, which occurs exactly once (cos-all-limited clause 1.3), the
// interleave of its particles', as the enclosing all's is of its own
// (§3.8.4.1.3), one occurrence of a choiceTerm's its alternatives' union
// (§3.8.4.1.2), and a term of an occurrence other than exactly once that many
// of them in a row (§3.9.4.1.1). Any other particles are declined on the
// Condition of the first test a particle fails, in order: a choice of no
// particle whose {min occurs} is above 0, on SequenceNestedEmpty, tested ahead
// of ParticleHold, which answers OnceChoice for one occurring exactly once,
// though its language is empty (§3.8.4.3 cvc-model-group) and
// xsd.Schema.ParticleEmptiable answers true for it (§3.9.6.3
// cos-group-emptiable), so that its choiceTerm would admit its absence, while
// one of {min occurs} 0 matches its absence alone and is admitted, with no
// alternative; one "# Particles" flattens on SequenceNestedFlattened; one held
// by its occurrence at heldPlace, on SequenceHeldInHeld; and one so held of
// {max occurs} above 1 at branchPlace, on SequenceRepeatedInBranch. Its error
// is modelGroupTerm's, ParticleHold's, alternativeTerms' or particleTerms', the
// first two naming subject and loc, those of the complex type holding
// particles. ParticleHold is asked of no particle inside a Flattened one, which
// its doc requires.
func (e *emitter) sequenceTerms(subject string, loc xsderr.Loc, particles []xsd.Particle, first int, seat *wildcardSeat, place groupPlace, b value.Backend) ([]contentTerm, fastdecline.Condition, error) {
	own := func(occurs xsd.Occurs) xsd.Occurs { return occurs }
	var terms []contentTerm
	for k, p := range particles {
		before := seat.behind(terms)
		group, isGroup, err := e.modelGroupTerm(subject, loc, p.Term())
		if err != nil {
			return nil, 0, err
		}
		if !isGroup {
			one, c, err := e.particleTerms([]xsd.Particle{p}, first+k, own, before, b)
			if err != nil || c != 0 {
				return nil, c, err
			}
			terms = append(terms, one[0])
			continue
		}
		isChoice := group.Compositor() == xsd.CompositorChoice
		if isChoice && len(group.Particles()) == 0 && p.Occurs().Min() > 0 {
			return nil, fastdecline.SequenceNestedEmpty, nil
		}
		hold, err := goshape.ParticleHold(e.schema, group, p.Occurs())
		if err != nil {
			return nil, 0, fmt.Errorf("%s at %s: %w", subject, loc, err)
		}
		inner := place
		switch {
		case hold == goshape.Flattened:
			return nil, fastdecline.SequenceNestedFlattened, nil
		case hold == goshape.Occurrence && place == heldPlace:
			return nil, fastdecline.SequenceHeldInHeld, nil
		case hold == goshape.Occurrence && place == branchPlace && particle{occurs: p.Occurs()}.repeated():
			return nil, fastdecline.SequenceRepeatedInBranch, nil
		case hold == goshape.Occurrence:
			inner, before = heldPlace, nil
		}
		if isChoice {
			alternatives, c, err := e.alternativeTerms(subject, loc, group.Particles(), before.at(first+k), inner.alternative(), b)
			if err != nil || c != 0 {
				return nil, c, err
			}
			occurs := p.Occurs()
			if e.schema.ParticleEmptiable(p) {
				occurs = emptiableOccurs(occurs)
			}
			terms = append(terms, choiceTerm{alternatives: alternatives, occurs: occurs})
			continue
		}
		nested, c, err := e.sequenceTerms(subject, loc, group.Particles(), 0, before.at(first+k), inner, b)
		if err != nil || c != 0 {
			return nil, c, err
		}
		if hold == goshape.Occurrence {
			terms = append(terms, heldTerm{terms: nested, occurs: p.Occurs()})
			continue
		}
		terms = append(terms, nested...)
	}
	return terms, 0, nil
}

// alternativeTerms returns the alternativeTerm of each of particles, a choice's
// {particles}, in order, and the zero Condition: of one whose term is no model
// group (modelGroupTerm), what particleTerms gives it at the occurrence
// goshape.BranchOccurs gives its own, the one the walk's branch struct holds it
// at; and, of a model group's, a groupTerm of the terms sequenceTerms gives the
// one particle branchParticle gives the walk for it, whose branch struct holds
// the fields of those terms, so that a group nested in it is admitted as one in
// a content sequence is but for its occurrence, which at, the place of the
// alternatives, decides (groupPlace). seat is the choice's wildcardSeat, as
// sequenceTerms' is: no alternative is behind another in it. An alternative one
// declines declines them all on its Condition, the first in order. Its error is
// modelGroupTerm's or branchParticle's, naming subject and loc, those of the
// complex type holding the choice, particleTerms' or sequenceTerms'.
func (e *emitter) alternativeTerms(subject string, loc xsderr.Loc, particles []xsd.Particle, seat *wildcardSeat, at groupPlace, b value.Backend) ([]alternativeTerm, fastdecline.Condition, error) {
	terms := make([]alternativeTerm, 0, len(particles))
	for k, p := range particles {
		_, isGroup, err := e.modelGroupTerm(subject, loc, p.Term())
		if err != nil {
			return nil, 0, err
		}
		if isGroup {
			raised, err := branchParticle(subject, loc, p)
			if err != nil {
				return nil, 0, err
			}
			group, c, err := e.sequenceTerms(subject, loc, []xsd.Particle{raised}, k, seat, at, b)
			if err != nil || c != 0 {
				return nil, c, err
			}
			terms = append(terms, groupTerm{terms: group})
			continue
		}
		one, c, err := e.particleTerms([]xsd.Particle{p}, k, goshape.BranchOccurs, seat, b)
		if err != nil || c != 0 {
			return nil, c, err
		}
		terms = append(terms, one[0])
	}
	return terms, 0, nil
}

// choiceGroup returns the group contentGroup gives t's content particle, ok
// true, where that is a choice, whatever its occurrence and its particles, and
// ok false for any other t: the shape fastFunction sends to choiceContentOf.
// Its error is contentGroup's.
func (e *emitter) choiceGroup(t xsd.ComplexType) (xsd.ModelGroup, bool, error) {
	content, err := e.contentGroup("complex type "+typeName(t), t)
	if err != nil || content == nil {
		return xsd.ModelGroup{}, false, err
	}
	return content.group, content.group.Compositor() == xsd.CompositorChoice, nil
}

// choiceOf returns the alternativeTerm of each alternative of t's content, in
// {particles} order, how the walk holds t's content particle
// (goshape.ParticleHold), never Spliced, and the zero Condition, where t, read
// from its finalized component, is of element-only or mixed content in the shape
// the package doc's "# The Emitter seam" admits for a choice: no {open content},
// its term a choice (choiceGroup) of one or more particles, contentTracked; and
// either Flattened, none of its particles' terms a model group (holdsGroup), no
// alternativeTerm returned then, since flattenedReachOf reads its particles, or
// its particles ones alternativeTerms admits, at heldPlace where ParticleHold
// answers Occurrence and at branchPlace otherwise; any other t is declined on
// the Condition of the first test it fails, the {particles} tested before the
// hold, since ParticleHold flattens no choice of none, which alternativeTerms
// would admit with no alternative. Its error is choiceGroup's, ParticleHold's,
// naming t, holdsGroup's or alternativeTerms'.
func (e *emitter) choiceOf(t xsd.ComplexType, b value.Backend) ([]alternativeTerm, goshape.Hold, fastdecline.Condition, error) {
	group, isChoice, err := e.choiceGroup(t)
	if err != nil {
		return nil, 0, 0, err
	}
	content, _ := t.ContentType().(xsd.ElementContent)
	switch {
	case !isChoice:
		return nil, 0, fastdecline.ChoiceNotChoice, nil
	case content.OpenContent != nil:
		return nil, 0, fastdecline.ChoiceOpenContent, nil
	case len(group.Particles()) == 0:
		return nil, 0, fastdecline.ChoiceEmpty, nil
	}
	subject := "complex type " + typeName(t)
	hold, err := goshape.ParticleHold(e.schema, group, content.Particle.Occurs())
	if err != nil {
		return nil, 0, 0, fmt.Errorf("%s at %s: %w", subject, t.Loc(), err)
	}
	if c := e.contentTracked(t); c != 0 {
		return nil, 0, c, nil
	}
	if hold == goshape.Flattened {
		holds, err := e.holdsGroup(subject, t.Loc(), group)
		if err != nil {
			return nil, 0, 0, err
		}
		if holds {
			return nil, 0, fastdecline.ChoiceFlattenedGroup, nil
		}
		return nil, hold, 0, nil
	}
	place := branchPlace
	if hold == goshape.Occurrence {
		place = heldPlace
	}
	terms, c, err := e.alternativeTerms(subject, t.Loc(), group.Particles(), &wildcardSeat{within: t, order: inOrder{}}, place, b)
	return terms, hold, c, err
}

// particleTerms returns the childTerm of each of particles, in order, its
// occurrence the one held maps the particle's own to, whatever that is, and the
// zero Condition, where particleDeclaration gives the term of each particle a
// childTerm, each of whose element declarations, a sumTerm's its members',
// passes admissible, and of which no sumTerm's member is nillable
// (nillableDeclaration); none's term is a model group, which each caller reads
// first (modelGroupTerm, holdsGroup); seat is the wildcardSeat of the group
// whose {particles} particles are from the index first on, nil where no
// wildcard among them is admitted, which particleDeclaration reads at each
// one's position; and otherwise the Condition of the first test a particle
// fails, in order, a sumTerm's members tested in group order. childTerm is a
// sealed sum, so the switch is STYLE T2's sealed-sum exception.
func (e *emitter) particleTerms(particles []xsd.Particle, first int, held func(xsd.Occurs) xsd.Occurs, seat *wildcardSeat, b value.Backend) ([]childTerm, fastdecline.Condition, error) {
	// typed returns s with what governs it, where admissible passes its
	// declaration.
	typed := func(s sequenceTerm) (sequenceTerm, fastdecline.Condition, error) {
		g, c, err := e.admissible(s.decl, b)
		if err != nil || c != 0 {
			return sequenceTerm{}, c, err
		}
		s.governed = g
		return s, 0, nil
	}
	terms := make([]childTerm, 0, len(particles))
	for k, p := range particles {
		term, c, err := e.particleDeclaration(p, seat.at(first+k))
		if err != nil || c != 0 {
			return nil, c, err
		}
		occurs := held(p.Occurs())
		switch t := term.(type) {
		case sequenceTerm:
			t, c, err := typed(t)
			if err != nil || c != 0 {
				return nil, c, err
			}
			t.occurs = occurs
			terms = append(terms, t)
		case sumTerm:
			for k, m := range t.members {
				t.members[k], c, err = typed(m)
				if err != nil || c != 0 {
					return nil, c, err
				}
				// codec.Decode declines it too.
				if governs(t.members[k].governed, func(td xsd.TypeDefinition) bool { return nillableDeclaration(m.decl, td) }) {
					return nil, fastdecline.SumMemberNillable, nil
				}
			}
			t.occurs = occurs
			terms = append(terms, t)
		case wildcardTerm:
			t.occurs = occurs
			terms = append(terms, t)
		}
	}
	return terms, 0, nil
}

// choiceContentOf returns, for t, the governing type of the element
// declaration whose type the walk named name and whose struct's scope is
// parent (structScope), sealed where the walk emitted it as a choice's sealed
// interface, whose content choiceOf admits, not Flattened, giving terms, the
// choiceBranch of each of terms, the heldChoice of N, nil for a sealed N, and
// t's attributeSet, held or sealed, where attributeUsesOf, or claimedUses for a
// held N, admits its {attribute uses} and {assertions} under b, and branchesOf
// its alternatives. A held N's heldChoice keeps the attributeWildcard
// claimedUses gives; a sealed N's type has none, since goshape.ChoiceRoot gives
// a type with one a struct. Every name is read from the walk's records, never
// built: the interface is N for a sealed N and the type of a held N's first
// field but Text (fieldsBehindText) otherwise, read through the Go type
// goshape.ParticleShape gives the content particle's occurrence over a sealed
// interface, a slice where its {max occurs} is above 1 or unbounded, a first
// field of any other Go type then claimedUses' error, and branchesOf reads its
// branches. One alternative or attribute use declined means no branches. Its
// error is a record the walk's own shape rules out: a held N with no first
// field, or a sealed N whose attributeSet holds a use or whose content particle
// is emptiable, which goshape.ChoiceRoot gives a struct; or branchesOf's. Each
// declaration it reads is the first of its name in e.decls, as declFields reads
// one.
func choiceContentOf(e *emitter, parent scope, t xsd.ComplexType, terms []alternativeTerm, b value.Backend, name string, sealed bool) ([]choiceBranch, *heldChoice, attributeSet, fastdecline.Condition, error) {
	content, _ := t.ContentType().(xsd.ElementContent)
	emptiable, occurs := e.schema.ParticleEmptiable(content.Particle), content.Particle.Occurs()
	ifc := name
	var held *heldChoice
	var set attributeSet
	switch {
	case sealed:
		uses, _, c, err := e.attributeUsesOf(t, b)
		if err != nil || c != 0 {
			return nil, nil, attributeSet{}, c, err
		}
		if len(uses.uses) > 0 || emptiable {
			return nil, nil, attributeSet{}, 0, fmt.Errorf("choice type %s: the walk emitted a sealed interface for a type with an attribute field or an emptiable content particle", name)
		}
		set = uses
	default:
		own := e.fieldsBehindText(t, name)
		if len(own) == 0 {
			return nil, nil, attributeSet{}, 0, fmt.Errorf("choice type %s: the walk emitted no struct holding its choice", name)
		}
		shape, _ := goshape.ParticleShape(occurs, true)
		prefix := shapedGoType(shape, "")
		ifc = strings.TrimPrefix(own[0].goType, prefix)
		uses, wildcard, fields, c, err := e.claimedUses(t, b, "element-only or mixed", name, []string{prefix + ifc})
		if err != nil || c != 0 {
			return nil, nil, attributeSet{}, c, err
		}
		if emptiable {
			occurs = emptiableOccurs(occurs)
		}
		set = uses
		held = &heldChoice{mixed: goshape.Mixed(t), slot: particle{field: fields[0].name, occurs: occurs}, wildcard: wildcard}
	}
	branches, c, err := branchesOf(e, parent, name, ifc, terms, goshape.Mixed(t), b)
	if err != nil || c != 0 {
		return nil, nil, attributeSet{}, c, err
	}
	return branches, held, set, 0, nil
}

// branchesOf returns the choiceBranch of each of terms, the alternatives of a
// choice whose sealed interface the walk named ifc, in a type it named name, of
// mixed content where mixed holds, whose struct's scope is parent, in order, and
// the zero Condition: its name the branch struct the walk's record of ifc names
// at its position and its children those branchOf gives the alternative's
// particles. The scope of the branch struct's particles is parent
// itself, as the walk names them (sealedType). One alternative declined means no
// branches, on the Condition of the first test it fails. Where one of terms is a
// groupTerm, two branches that may be of one shape (branchesShare) are declined
// on ChoiceSharedBranch: codec.Decode declines a choice of two such unless both
// are elements or wildcards whose words ("Naming") are one, and no group among
// the choice's alternatives has that word, so each pair is tested, one of two
// elements among them. A choice of no groupTerm is not: two of its branches of
// one field name are of one word. Its error is a record the walk's own shape
// rules out, declBranches', or branchOf's. alternativeTerm is a closed sum, so
// the assertion is STYLE T2's sealed-sum exception.
func branchesOf(e *emitter, parent scope, name, ifc string, terms []alternativeTerm, mixed bool, b value.Backend) ([]choiceBranch, fastdecline.Condition, error) {
	names, err := e.declBranches(ifc, len(terms))
	if err != nil {
		return nil, 0, fmt.Errorf("choice type %s: %w", name, err)
	}
	branches := make([]choiceBranch, len(terms))
	for i, t := range terms {
		branch, c, err := branchOf(e, parent, names[i], t.particles(), mixed, b)
		if err != nil || c != 0 {
			return nil, c, err
		}
		branches[i] = branch
	}
	grouped := slices.ContainsFunc(terms, func(t alternativeTerm) bool {
		_, isGroup := t.(groupTerm)
		return isGroup
	})
	for i, x := range branches {
		if grouped && slices.ContainsFunc(branches[:i], func(y choiceBranch) bool { return branchesShare(x, y) }) {
			return nil, fastdecline.ChoiceSharedBranch, nil
		}
	}
	return branches, 0, nil
}

// branchOf returns the choiceBranch of terms, the particles of one alternative of
// a choice or of a sequence held by its occurrence, whose struct the walk named
// name, in a type of mixed content where mixed holds, whose struct's scope is
// parent, and the zero Condition: its children those particlesOf gives terms,
// each field the one declFields reads from that struct. Its Condition is
// particlesOf's, and its error particlesOf's or declFields'.
func branchOf(e *emitter, parent scope, name string, terms []contentTerm, mixed bool, b value.Backend) (choiceBranch, fastdecline.Condition, error) {
	children, want, c, err := particlesOf(e, parent, name, e.declared(name).fields, terms, mixed, b)
	if err != nil || c != 0 {
		return choiceBranch{}, c, err
	}
	fields, err := e.declFields("model group", name, want)
	if err != nil {
		return choiceBranch{}, 0, err
	}
	for j, child := range children {
		children[j] = fielded(child, fields[j].name)
	}
	return choiceBranch{name: name, children: children}, 0, nil
}

// branchesShare reports whether a and b, two branches of one choice, or of two
// choices branchesShare compares, may be of one shape, as codec.Decode may
// decline two that are: whether they hold as many fields, of one name at each
// position, and, where two choices' interfaces are at one position, as many
// branches in each, each of either sharing with one of the other, a nested
// sequence's struct at one position never compared. It compares no other two
// fields' Go types, so it holds of every pair codec.Decode declines and of some
// it does not. contentParticle is a sealed sum, so the assertions are STYLE T2's
// sealed-sum exception.
func branchesShare(a, b choiceBranch) bool {
	return slices.EqualFunc(a.children, b.children, func(x, y contentParticle) bool {
		if x.occurrence().field != y.occurrence().field {
			return false
		}
		xs, isSlot := x.(choiceSlot)
		ys, areSlots := y.(choiceSlot)
		if !isSlot || !areSlots {
			return true
		}
		covers := func(over, of []choiceBranch) bool {
			return !slices.ContainsFunc(of, func(f choiceBranch) bool {
				return !slices.ContainsFunc(over, func(g choiceBranch) bool { return branchesShare(f, g) })
			})
		}
		return len(xs.branches) == len(ys.branches) && covers(xs.branches, ys.branches) && covers(ys.branches, xs.branches)
	})
}

// particlesOf returns the contentParticle of each of terms, the particles of a
// spliced content sequence's struct, of a choice's branch struct or of the
// struct of one occurrence of a nested sequence, which the walk named holder,
// whose fields, behind a mixed type's Text, are fields, in order, its field
// unset; the Go type of each one's field; and the zero Condition: a childTerm's
// what termChildOf gives it in the scope parent, its field's Go
// type as childTerm.shaped spells it over what heldType, given mixed, whether
// the type's content is, answers; a choiceTerm's a choiceSlot and a heldTerm's
// a sequenceSlot, each at its occurrence, its field's Go type read from fields
// at its position and holding, in the Shape goshape.ParticleShape gives that
// occurrence, the choice's sealed interface, whose branches are those
// branchesOf gives its alternatives, or the sequence's struct S, whose
// particles are those branchOf gives its terms in the scope parent. A term
// either declines declines them all on its Condition, the first in order. Its
// error is a record with no field at such a term's position, which the walk's
// own shape rules out, termChildOf's, branchesOf's or branchOf's. contentTerm
// is a closed sum, so the switch is STYLE T2's sealed-sum exception.
func particlesOf(e *emitter, parent scope, holder string, fields []goField, terms []contentTerm, mixed bool, b value.Backend) ([]contentParticle, []string, fastdecline.Condition, error) {
	children := make([]contentParticle, 0, len(terms))
	want := make([]string, 0, len(terms))
	// held returns the Go type of the field at the position of the next term,
	// a nested model group occurring as occurs, and the interface, where sealed
	// holds, or the struct it holds in the Shape of that occurrence.
	held := func(occurs xsd.Occurs, sealed bool) (goType, name string, err error) {
		if len(fields) <= len(want) {
			return "", "", fmt.Errorf("type %s: the walk emitted no field holding its nested model group", holder)
		}
		shape, _ := goshape.ParticleShape(occurs, sealed)
		goType = fields[len(want)].goType
		return goType, strings.TrimPrefix(goType, shapedGoType(shape, "")), nil
	}
	for _, term := range terms {
		switch t := term.(type) {
		case choiceTerm:
			goType, ifc, err := held(t.occurs, true)
			if err != nil {
				return nil, nil, 0, err
			}
			branches, c, err := branchesOf(e, parent, holder, ifc, t.alternatives, mixed, b)
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			children = append(children, choiceSlot{particle: particle{occurs: t.occurs}, branches: branches})
			want = append(want, goType)
		case heldTerm:
			goType, name, err := held(t.occurs, false)
			if err != nil {
				return nil, nil, 0, err
			}
			item, c, err := branchOf(e, parent, name, t.terms, mixed, b)
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			children = append(children, sequenceSlot{particle: particle{occurs: t.occurs}, item: item})
			want = append(want, goType)
		case childTerm:
			child, goType, c, err := e.termChildOf(parent, t, b)
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			children = append(children, child)
			want = append(want, t.shaped(e.heldType(mixed, child, goType)))
		}
	}
	return children, want, 0, nil
}

// flattenedReachOf returns the flattenedReach of the content of t, the
// governing type of the element declaration whose type the walk named name and
// whose struct's scope is parent (structScope), whose content sequence or
// choice sequenceOf or choiceOf answers Flattened for; the attributeSet and
// attributeWildcard claimedUses gives t under b; and the zero Condition.
// particleTerms gives its particles, each occurring exactly once in its
// branch, which its one item per child holds, a choice's wildcard among them
// and a sequence's declined; its field is the first of name's struct but Text
// (fieldsBehindText), whose slice's interface is read from the walk's record
// of name in e.decls, as choiceContentOf reads a held choice's; and its
// branches hold each the child termChildOf gives its particle,
// its name and field read as branchesOf reads them, beside that particle's own
// occurrence. Two branches whose structs' fields have one name are declined on
// FlattenedSharedBranch: codec.Decode declines a flattened reach of two
// element declarations of different expanded names whose branch structs are of
// one shape, as those of a qualified and an unqualified element of one local
// name and one type are, and structs whose fields' names differ never are. Its
// other Conditions are particleTerms', claimedUses' and termChildOf's. Its
// error is theirs, contentGroup's, or a struct whose walk record has no first
// field, which the walk's own shape rules out.
func (e *emitter) flattenedReachOf(parent scope, t xsd.ComplexType, b value.Backend, name string) (flattenedReach, attributeSet, *attributeWildcard, fastdecline.Condition, error) {
	none := func(c fastdecline.Condition, err error) (flattenedReach, attributeSet, *attributeWildcard, fastdecline.Condition, error) {
		return flattenedReach{}, attributeSet{}, nil, c, err
	}
	content, err := e.contentGroup("complex type "+typeName(t), t)
	if err != nil {
		return none(0, err)
	}
	reach := flattenedReach{mixed: goshape.Mixed(t), occurs: content.occurs, sequence: content.group.Compositor() == xsd.CompositorSequence}
	var seat *wildcardSeat
	if !reach.sequence {
		seat = &wildcardSeat{within: t, order: inOrder{}}
	}
	particles := content.group.Particles()
	terms, c, err := e.particleTerms(particles, 0, func(xsd.Occurs) xsd.Occurs { return goshape.ExactlyOnce() }, seat, b)
	if err != nil || c != 0 {
		return none(c, err)
	}
	own := e.fieldsBehindText(t, name)
	if len(own) == 0 {
		return none(0, fmt.Errorf("flattened type %s: the walk emitted no struct holding its children", name))
	}
	slice := own[0].goType
	uses, wildcard, fields, c, err := e.claimedUses(t, b, "element-only or mixed", name, []string{slice})
	if err != nil || c != 0 {
		return none(c, err)
	}
	reach.field = fields[0].name
	names, err := e.declBranches(strings.TrimPrefix(slice, "[]"), len(terms))
	if err != nil {
		return none(0, fmt.Errorf("flattened type %s: %w", name, err))
	}
	var taken []string
	for k, term := range terms {
		child, goType, c, err := e.termChildOf(parent, term, b)
		if err != nil || c != 0 {
			return none(c, err)
		}
		held, err := e.declFields("flattened branch", names[k], []string{term.shaped(e.heldType(reach.mixed, child, goType))})
		if err != nil {
			return none(0, err)
		}
		if slices.Contains(taken, held[0].name) {
			return none(fastdecline.FlattenedSharedBranch, nil)
		}
		taken = append(taken, held[0].name)
		reach.branches = append(reach.branches, flattenedBranch{name: names[k], child: fielded(child, held[0].name), occurs: particles[k].Occurs()})
	}
	return reach, uses, wildcard, 0, nil
}

// claimedUses returns the attributeSet of t, which attributeUsesOf admits under
// b, each of its uses its field; the attributeWildcard attributeWildcardOf
// gives t's {attribute wildcard}, its field the struct's last, nil where t has
// none; and the fields ahead of them but a mixed t's Text (fieldsBehindText),
// the particles' and then t's open-content field, whose Go types are want
// (openWant): the fields body claimed for the struct the walk emitted for t
// under the name name, a complex type whose content kind names, which
// typedFields checks; its Condition is attributeUsesOf's, which declines t
// where it is not the zero Condition. Every complex type the fast file admits
// reaches it but a choice the walk emits as its sealed interface, which holds
// no field and which choiceContentOf reads through attributeUsesOf, and every
// caller keeps the attributeWildcard, or, heldOf, claimedFields, splicedOf and
// flattenedReachOf, passes it on to one that does, but wildcardContentOf, which
// declines a non-nil one.
func (e *emitter) claimedUses(t xsd.ComplexType, b value.Backend, kind, name string, want []string) (attributeSet, *attributeWildcard, []goField, fastdecline.Condition, error) {
	set, useTypes, c, err := e.attributeUsesOf(t, b)
	if err != nil || c != 0 {
		return attributeSet{}, nil, nil, c, err
	}
	types := append(append([]string(nil), want...), useTypes...)
	w, hasWildcard := t.AttributeWildcard()
	if hasWildcard {
		types = append(types, "[]"+e.raw.attribute)
	}
	fields, err := typedFields(kind, name, e.fieldsBehindText(t, name), types)
	if err != nil {
		return attributeSet{}, nil, nil, 0, err
	}
	for j := range set.uses {
		set.uses[j].field = fields[len(want)+j].name
	}
	var wildcard *attributeWildcard
	if hasWildcard {
		wildcard, err = e.attributeWildcardOf(w, set.uses, fields[len(fields)-1].name, b)
		if err != nil {
			return attributeSet{}, nil, nil, 0, err
		}
	}
	return set, wildcard, fields[:len(want)], 0, nil
}

// attributeWildcardOf returns the attributeWildcard of w, the {attribute wildcard}
// of a complex type whose attribute uses are uses, its field the struct field
// named field, so that the decode function of an element of that type decides an
// attribute no use claims as the package doc's "# The Emitter seam" states for an
// {attribute wildcard}: a name declaredAttributesOf lists as that does, and any
// other as AllowsNamespace answers for its namespace name, namespaceTestOf's
// test. Its error is declaredAttributesOf's.
func (e *emitter) attributeWildcardOf(w xsd.Wildcard, uses []attributeUse, field string, b value.Backend) (*attributeWildcard, error) {
	declared, err := e.declaredAttributesOf(w, uses, b)
	if err != nil {
		return nil, err
	}
	return &attributeWildcard{field: field, declaredAttributes: declared, namespaces: namespaceTestOf(w.NamespaceConstraint())}, nil
}

// declaredAttributesOf returns the declaredAttributes of w, the {attribute
// wildcard} of a complex type whose attribute uses are uses: an attribute of a
// name they list is decided as e.schema.AllowsAttributeWildcardName answers for w
// and that name, a match's value checked, or undecided. They are listed from the
// names whose answer is not the namespace test's alone: each of w's
// DisallowedNames, then each of e.schema.Attributes(), whose names cvc-wildcard
// clause 2.2's defined reads, first occurrence kept (STYLE D2), less each use's
// name and the four xsi: names cvc-complex-type clause 2 sets apart, which each
// decode function tests ahead of them. Where w's {process contents} is lax or
// strict, a listed name attributeMatchOf admits under b is a match, and any other
// is refused; where w is skip, a listed name is refused where
// AllowsAttributeWildcardName answers false. Its error is attributeMatchOf's.
func (e *emitter) declaredAttributesOf(w xsd.Wildcard, uses []attributeUse, b value.Backend) (declaredAttributes, error) {
	listed := w.NamespaceConstraint().DisallowedNames()
	for _, d := range e.schema.Attributes() {
		if !slices.Contains(listed, d.Name()) {
			listed = append(listed, d.Name())
		}
	}
	var a declaredAttributes
	skip := w.ProcessContents() == xsd.ProcessSkip
	for _, n := range listed {
		builtin := n.Space == xsd.XMLSchemaInstanceNS && slices.Contains([]string{"type", "nil", "schemaLocation", "noNamespaceSchemaLocation"}, n.Local)
		if builtin || slices.ContainsFunc(uses, func(u attributeUse) bool { return u.name == n }) {
			continue
		}
		if skip && e.schema.AllowsAttributeWildcardName(w, n) {
			continue
		}
		if !skip {
			m, matched, err := e.attributeMatchOf(w, n, b)
			if err != nil {
				return declaredAttributes{}, err
			}
			if matched {
				a.matches = append(a.matches, m)
				continue
			}
		}
		a.refused = append(a.refused, n)
	}
	return a, nil
}

// attributeMatchOf returns the attributeMatch of n, a name listed for w, a lax
// or strict {attribute wildcard}, matched true, where n is a declared match the
// package doc's "# The Emitter seam" admits for an {attribute wildcard}, its
// conditions tested in this order: e.schema.Attribute for n,
// AllowsAttributeWildcardName for w and n, ResolvedType of its {type
// definition}, leafValueOf under b, whose Condition must be zero, whose value is
// not scoped, over xs:QName or xs:NOTATION or a list of either or of a union
// with such a basic member, since wildcardCases passes no lookup to a match's
// function, and, of a declaration of a fixed {value constraint}, fixedLeaf,
// whose Condition must be zero and whose value is then the match's;
// matched is false for any other n, so a name it refuses never declines the
// type. It asks no valueType, a match's value being held raw, so a match whose
// type is of a datatype struct the walk claimed no name for is admitted as any
// other. A list of a union the walk claimed no names for, whose items' function
// returns the interface it would name, is no match (errUnionUnclaimed), nor is
// one armsUnion reports, nor a union itself (memberLeaf). Its error is a
// declaration whose {type definition} does not resolve, leafValueOf's but for
// errUnionUnclaimed, or fixedLeaf's.
func (e *emitter) attributeMatchOf(w xsd.Wildcard, n xsd.QName, b value.Backend) (m attributeMatch, matched bool, err error) {
	d, declared := e.schema.Attribute(n)
	if !declared || !e.schema.AllowsAttributeWildcardName(w, n) {
		return attributeMatch{}, false, nil
	}
	atd, ok := e.schema.ResolvedType(d.TypeDefinition())
	if !ok {
		return attributeMatch{}, false, fmt.Errorf("attribute %s at %s: its {type definition} does not resolve", d.Name().Display(), d.Loc())
	}
	v, c, err := e.leafValueOf(atd, b)
	if errors.Is(err, errUnionUnclaimed) {
		return attributeMatch{}, false, nil
	}
	if err != nil {
		return attributeMatch{}, false, err
	}
	if c != 0 || v.scoped() || armsUnion(v) {
		return attributeMatch{}, false, nil
	}
	if vc, constrained := d.ValueConstraint(); constrained && vc.Kind() == xsd.ValueFixed {
		v, c, err = e.fixedLeaf(v, vc, declarationOwner, b)
		if err != nil || c != 0 {
			return attributeMatch{}, false, err
		}
	}
	return attributeMatch{name: n, value: v, inheritable: d.Inheritable()}, true, nil
}

// armsUnion reports whether v is a list whose item is a union with a variant
// over xs:precisionDecimal's datatype struct: its items' function converts that
// variant's PrecisionDecimal, this package's own, to the variant's type, which
// does not compile where xsd_gen.go aliases the union from an earlier target,
// and unit.unwithheld reads no {attribute wildcard}'s match. leafValue and
// listItem are closed sums, so the assertions are STYLE T2's sealed-sum
// exception.
func armsUnion(v leafValue) bool {
	l, isList := v.(listValue)
	if !isList {
		return false
	}
	union, isUnion := l.item.(unionMapping)
	return isUnion && slices.ContainsFunc(union.variants, func(u unionVariant) bool { return u.leaf.target == goshape.PrecisionDecimalTarget() })
}

// namespaceTestOf returns the namespaceTest of c, AllowsNamespace's answer for
// every namespace name. AllowsNamespace answers by membership in Namespaces()
// alone, so others is its answer for a namespace name neither ·absent· nor a
// member and except the members, ·absent· first as "", whose answer differs;
// the record's {variety} is never read.
func namespaceTestOf(c xsd.NamespaceConstraint) namespaceTest {
	members := append([]xsd.Namespace{xsd.NamespaceName("")}, c.Namespaces()...)
	other := "urn:goxsd8:other"
	for slices.Contains(members, xsd.NamespaceName(other)) {
		other += "x"
	}
	t := namespaceTest{others: c.AllowsNamespace(xsd.NamespaceName(other))}
	for _, m := range members {
		uri, _ := m.URI()
		if c.AllowsNamespace(m) != t.others && !slices.Contains(t.except, uri) {
			t.except = append(t.except, uri)
		}
	}
	return t
}

// refuses renders the Go boolean expression, over space, a namespace name, ""
// for an unqualified name, true where t does not admit space, "" where t
// admits every namespace name.
func (t namespaceTest) refuses(space string) string {
	if t.others && len(t.except) == 0 {
		return ""
	}
	quoted := make([]string, len(t.except))
	for i, u := range t.except {
		quoted[i] = strconv.Quote(u)
	}
	not := "!"
	if t.others {
		not = ""
	}
	return fmt.Sprintf("%sslices.Contains([]string{%s}, %s)", not, strings.Join(quoted, ", "), space)
}

// attributeUsesOf returns the attributeSet of t, the field of each of its uses
// unset, and want, the Go type goshape.AttributeShape gives each use's field,
// and the zero Condition, where each use goshape.FieldAttributeUses gives passes
// the tests the package doc's "# The Emitter seam" sets a complex type's
// {attribute uses}, its type's by useMappingOf under b and its supplied value
// constraint's by constrainedMapping; one use failing one means the Condition of
// the test it fails, and one of t's {assertions} (cvc-complex-type clause 6)
// whose {test} assertionTest does not compile, or xpath.AssertionTest.Conditions
// does not read, the TypeAssertion Condition of the reason: every complex type
// the fast file admits, a document element's and a nested child's alike, reaches
// this one site. goshape.SuppliedValueConstraint answers none for a use of a
// built-in xsi: declaration, so constrainedMapping is not asked of one, which
// that section calls no constrained use. A use of xsi:nil is in neither result,
// since isNilled alone reads that attribute: a {required} one declines t on
// UseNilRequired, its absence being charged (clause 3), and an {inheritable} one
// on UseNilInheritable, the attribute being handed down (key-p-inherited), which
// no decode function that leaves the use out does.
func (e *emitter) attributeUsesOf(t xsd.ComplexType, b value.Backend) (attributeSet, []string, fastdecline.Condition, error) {
	for _, u := range t.AttributeUses() {
		switch {
		case u.DeclarationName() != xsiNilAttribute:
			continue
		case u.Required():
			return attributeSet{}, nil, fastdecline.UseNilRequired, nil
		case e.schema.ResolvedInheritable(u):
			return attributeSet{}, nil, fastdecline.UseNilInheritable, nil
		}
	}
	var set attributeSet
	for _, a := range t.Assertions() {
		test, declined := e.assertionTest(t, a)
		if declined != nil {
			return attributeSet{}, nil, fastdecline.TypeAssertionUnevaluated, nil
		}
		conditions, unread := test.Conditions(e.schema)
		switch unread {
		case 0:
			read, err := typeConditionsOf(conditions...)
			if err != nil {
				return attributeSet{}, nil, 0, fmt.Errorf("complex type %s at %s: the {test} %q: %w", typeName(t), t.Loc(), a.Test().Expression(), err)
			}
			set.assertions = append(set.assertions, typeAssertion{test: a.Test(), conditions: read})
		case xpath.AssertionCurrentDate:
			return attributeSet{}, nil, fastdecline.TypeAssertionCurrentDate, nil
		case xpath.AssertionSubtree:
			return attributeSet{}, nil, fastdecline.TypeAssertionSubtree, nil
		case xpath.AssertionValue:
			return attributeSet{}, nil, fastdecline.TypeAssertionValue, nil
		default:
			return attributeSet{}, nil, fastdecline.TypeAssertionForm, nil
		}
	}
	var want []string
	for _, u := range goshape.FieldAttributeUses(t) {
		attr, ok := e.schema.ResolvedAttributeDeclaration(u)
		if !ok {
			return attributeSet{}, nil, 0, fmt.Errorf("attribute %s at %s: its {attribute declaration} does not resolve", u.DeclarationName().Display(), t.Loc())
		}
		atd, ok := e.schema.ResolvedType(attr.TypeDefinition())
		if !ok {
			return attributeSet{}, nil, 0, fmt.Errorf("attribute %s at %s: its {type definition} does not resolve", attr.Name().Display(), attr.Loc())
		}
		mapping, goType, c, err := e.useMappingOf(atd, b)
		if err != nil || c != 0 {
			return attributeSet{}, nil, c, err
		}
		vc, supplied := goshape.SuppliedValueConstraint(e.schema, u)
		if supplied {
			mapping, c, err = e.constrainedMapping(u, attr, mapping, vc, b)
			if err != nil || c != 0 {
				return attributeSet{}, nil, c, err
			}
		}
		var absent absence = absentNil{}
		switch {
		case u.Required():
			absent = absentUndecided{}
		case supplied:
			absent = absentSupplied{lexical: vc.LexicalForm()}
		}
		want = append(want, shapedGoType(goshape.AttributeShape(e.schema, u, goType.sealed), goType.name))
		set.uses = append(set.uses, attributeUse{name: attr.Name(), absent: absent, mapping: mapping, inheritable: e.schema.ResolvedInheritable(u)})
	}
	return set, want, 0, nil
}

// assertionTest compiles the {test} of a, one of t's {assertions}, as validate
// does for an element of t whose attributes are each valid, but for a {test}
// reading the attribute of an element below it, the typed value of one below its
// children, or the xsi:nil of a use of t, which is none of its attributeSet's uses
// (attributeSet.use), each of which it declines whether or not validate does.
func (e *emitter) assertionTest(t xsd.ComplexType, a xsd.Assertion) (xpath.AssertionTest, *xpath.Decline) {
	attrs := func(path []xsd.QName, name xsd.QName) (*xsd.SimpleType, bool) {
		if len(path) != 0 {
			return nil, false
		}
		for _, u := range goshape.FieldAttributeUses(t) {
			if u.DeclarationName() != name {
				continue
			}
			attr, ok := e.schema.ResolvedAttributeDeclaration(u)
			if !ok {
				return nil, false
			}
			return e.schema.ResolvedSimpleType(attr.TypeDefinition())
		}
		return nil, false
	}
	elems := func(path []xsd.QName) (xsd.TypeDefinition, bool) {
		if len(path) != 1 {
			return nil, false
		}
		return e.schema.LocallyDeclaredElementType(t, path[0])
	}
	return xpath.CompileAssertionTest(a.Test(), e.schema, t.ContentType(), attrs, elems)
}

// constrainedMapping returns mapping, useMappingOf's for the {type definition}
// of attr, the declaration of u, whose effective value constraint is vc, as a
// decode function maps a value of u by it, and the zero Condition: a
// unionMapping as unionConstrainedBy gives its unionLeaf under vc, and a
// leafMapping itself of a default vc, which checks nothing of a present
// attribute, and with fixedLeaf's last stage of a fixed one; the stage that
// holds a value to a fixed one, of either, is owned by u where u has a {value
// constraint} of its own (cvc-au) and by attr otherwise (cvc-attribute clause
// 4). It declines a leafMapping whose value is scoped, a list of a union with a
// basic member over xs:QName or xs:NOTATION among them, on UseConstraintScoped,
// since a {lexical form} resolves under the schema document's bindings
// (Datatypes §3.3.18) and a decode function reads an element's; a fixed u of a
// fixed attr, no fixed attr having a u of a default (au-props-correct clause 3),
// whose {lexical form}s differ on UseFixedTwice, since each rule reads its own
// component's and one stage tests one, the two {value}s being identical only
// where that clause decided so; and any other vc on the Condition of
// unionConstrainedBy or fixedLeaf, whichever it asks. valueMapping is a closed
// sum, so the assertions are STYLE T2's sealed-sum exception.
func (e *emitter) constrainedMapping(u xsd.AttributeUse, attr xsd.AttributeDeclaration, mapping valueMapping, vc xsd.ValueConstraint, b value.Backend) (valueMapping, fastdecline.Condition, error) {
	m, isLeaf := mapping.(leafMapping)
	if isLeaf && m.value.scoped() {
		return nil, fastdecline.UseConstraintScoped, nil
	}
	if isLeaf && vc.Kind() != xsd.ValueFixed {
		return mapping, 0, nil
	}
	owner := declarationOwner
	if _, own := u.ValueConstraint(); own {
		owner = useOwner
	}
	if dvc, has := attr.ValueConstraint(); has && dvc.Kind() == xsd.ValueFixed && dvc.LexicalForm() != vc.LexicalForm() {
		return nil, fastdecline.UseFixedTwice, nil
	}
	if union, isUnion := mapping.(unionMapping); isUnion {
		u, c, err := e.unionConstrainedBy(union.unionLeaf, vc, owner, b)
		if err != nil || c != 0 {
			return nil, c, err
		}
		return unionMapping{u}, 0, nil
	}
	v, c, err := e.fixedLeaf(m.value, vc, owner, b)
	if err != nil || c != 0 {
		return nil, c, err
	}
	return leafMapping{v}, 0, nil
}

// useMappingOf returns the valueMapping of an attribute use whose attribute
// declaration's {type definition} is td, the Go type of the use's value, and
// the zero Condition: a unionMapping where td is a simple type of {variety} union
// that unionLeafOf admits under b, whatever its identity roles, the Go type
// that unionLeaf's iface, sealed; and otherwise a leafMapping where leafValueOf
// admits td under b, the Go type valueType's, whose error is its own. Any other
// td is declined on unionLeafOf's or leafValueOf's Condition. {variety} is a
// closed sum, so the assertion is STYLE T2's sealed-sum exception.
func (e *emitter) useMappingOf(td xsd.TypeDefinition, b value.Backend) (valueMapping, emittedType, fastdecline.Condition, error) {
	if st, isSimple := td.(*xsd.SimpleType); isSimple {
		variety, err := st.Variety(e.schema)
		if err != nil {
			return nil, emittedType{}, 0, err
		}
		if _, isUnion := variety.(xsd.Union); isUnion {
			u, c, err := e.unionLeafOf(st, b)
			if err != nil || c != 0 {
				return nil, emittedType{}, c, err
			}
			return unionMapping{u}, emittedType{name: u.iface, sealed: true}, 0, nil
		}
	}
	v, c, err := e.leafValueOf(td, b)
	if err != nil || c != 0 {
		return nil, emittedType{}, c, err
	}
	name, err := e.valueType(v)
	if err != nil {
		return nil, emittedType{}, 0, err
	}
	return leafMapping{v}, emittedType{name: name}, 0, nil
}

// declFields returns the fields of the struct the walk emitted for the type
// it named name, a complex type whose content kind names, where their Go
// types are want in order; any other fields are an internal error.
func (e *emitter) declFields(kind, name string, want []string) ([]goField, error) {
	return typedFields(kind, name, e.declared(name).fields, want)
}

// typedFields returns fields, those a reader of the walk's record took from the
// struct of the type named name, whose content kind names, where their Go types
// are want in order; any others are an internal error.
func typedFields(kind, name string, fields []goField, want []string) ([]goField, error) {
	if !slices.Equal(goTypes(fields), want) {
		return nil, fmt.Errorf("%s type %s: the walk emitted no struct of fields %s", kind, name, strings.Join(want, ", "))
	}
	return fields, nil
}

// declared returns the walk's record of the type it named name, the first of
// that name in e.decls, and the zero declaration, of no field, where it has
// none.
func (e *emitter) declared(name string) declaration {
	i := slices.IndexFunc(e.decls, func(d declaration) bool { return d.name == name })
	if i < 0 {
		return declaration{}
	}
	return e.decls[i]
}

// fieldsBehindText returns the fields of the struct the walk emitted for t, a
// complex type it named name, but the Text field body puts ahead of them where t
// is of mixed content ("# Complex types"), none where it emitted no struct: the
// one place that field is told from the rest, for every reader of a field of t
// by its position or its Go type.
func (e *emitter) fieldsBehindText(t xsd.ComplexType, name string) []goField {
	fields := e.declared(name).fields
	if goshape.Mixed(t) && len(fields) > 0 {
		return fields[1:]
	}
	return fields
}

// heldType returns the Go type a field over c holds each value in, whose
// elementChild's values are of typ, in the struct of a type, or of a branch of
// its choices, whose content is mixed or not: typ of content not mixed, and, of
// mixed content, as field states it, AnyChild of a wildcardChild and MixedChild
// over typ of any other, neither sealed, by the names the walk claimed.
// elementChild is a sealed sum, so the assertion is STYLE T2's sealed-sum
// exception.
func (e *emitter) heldType(mixed bool, c elementChild, typ emittedType) emittedType {
	if !mixed {
		return typ
	}
	if _, isWildcard := c.(wildcardChild); isWildcard {
		return emittedType{name: e.raw.child}
	}
	return emittedType{name: e.mixedChild + "[" + typ.name + "]"}
}

// declBranches returns the names of the branch structs of the sealed interface
// the walk named ifc, a choice's, a flattened particle's or a substitution
// group's, in the order its declaration records them, where there are n of
// them; any other record, or none, is an internal error. The declaration is
// the first of its name in e.decls, as declFields reads one.
func (e *emitter) declBranches(ifc string, n int) ([]string, error) {
	i := slices.IndexFunc(e.decls, func(d declaration) bool { return d.name == ifc })
	if i < 0 || len(e.decls[i].branches) != n {
		return nil, fmt.Errorf("the walk emitted no sealed interface %s of %d branches", ifc, n)
	}
	return e.decls[i].branches, nil
}

// goTypes returns the Go type of each of fields, in order.
func goTypes(fields []goField) []string {
	types := make([]string, len(fields))
	for i, f := range fields {
		types[i] = f.goType
	}
	return types
}

// particleDeclaration returns the childTerm of p, a particle of a sequence, an
// all or a choice particleTerms reads, seat its wildcardSeat, nil where it
// admits no wildcard, its governing types and occurrence unset, which
// particleTerms sets, and the zero Condition, where the package doc's "# The
// Emitter seam" admits its {term}: a sequenceTerm of an inline element
// declaration, ref false, or of the top-level one an <element ref> particle
// names (§3.3.2.4 ref.elt.global), ref true, where goshape.SubstitutionSum, the
// walk's one decider of a ref field's type (refType), answers no sum for it,
// and otherwise a sumTerm of the members it answers, each ref true and
// occurring exactly once; or a wildcardTerm of an inline wildcard, where seat
// is not nil. Any other is declined on the Condition of the test it fails: a
// wildcard elsewhere, a flattened content sequence's, one inside a nested group
// held by its occurrence or one of a sequence in a type with an {open content},
// on TermSequenceWildcard. No property of an abstract head is read but its
// group. Its error is a ref that names no top-level declaration, or one the
// walk emitted no type for, which the walk that emitted the particle's field
// rules out, or a model group, inline or named by a <group ref>, which
// particleTerms' callers read before it. The term and the inline {term} are
// closed sums, so the switches are STYLE T2's sealed-sum exception, as
// elementTerm's is; NewParticle rejects a nil inline {term} (p-props-correct
// clause 1).
func (e *emitter) particleDeclaration(p xsd.Particle, seat *wildcardSeat) (childTerm, fastdecline.Condition, error) {
	switch term := p.Term().(type) {
	case xsd.ResolvedTerm:
		switch inline := term.Term.(type) {
		case xsd.Wildcard:
			if seat == nil {
				return nil, fastdecline.TermSequenceWildcard, nil
			}
			return wildcardTerm{wildcard: inline, seat: *seat}, 0, nil
		case xsd.ElementDeclaration:
			return sequenceTerm{decl: inline}, 0, nil
		}
	case xsd.ElementDeclarationRef:
		decl, ok := e.schema.Element(term.Name)
		if !ok {
			return nil, 0, fmt.Errorf("<element ref> particle at %s: %s names no top-level element declaration", term.Loc, term.Name.Display())
		}
		decls, sum := goshape.SubstitutionSum(e.schema, decl)
		if !sum {
			decls = []xsd.ElementDeclaration{decl}
		}
		refs := make([]sequenceTerm, len(decls))
		for k, d := range decls {
			if _, emitted := e.elements[d.Name()]; !emitted {
				return nil, 0, fmt.Errorf("<element ref> particle at %s: the walk emitted no type for %s", term.Loc, d.Name().Display())
			}
			refs[k] = sequenceTerm{decl: d, ref: true, occurs: goshape.ExactlyOnce()}
		}
		if sum {
			return sumTerm{head: decl, members: refs}, 0, nil
		}
		return refs[0], 0, nil
	}
	return nil, 0, fmt.Errorf("a particle's term is a %T, a model group modelGroupTerm reads ahead of particleDeclaration", p.Term())
}

// emittedLeaf returns the leaf of em's function for target, and the zero
// Condition, where em emits one emitted admits and withheld does not hold;
// and otherwise emitted's Condition, or EmitWithheld. The function is em's
// Emit one, or, for a target a leaf's scoped answers true for, its
// EmitScoped one, an em that is no value.ScopedEmitter declining on
// EmitUnscoped. For a target sizedOrBool admits, it also asks em for its
// append function, which the leaf carries where emitted admits that one
// and withheld does not hold it; it asks for none for any other target.
func emittedLeaf(em value.Emitter, target reflect.Type, withheld []string) (leaf, fastdecline.Condition) {
	emit := em.Emit
	if (leaf{target: target}).scoped() {
		se, isScoped := em.(value.ScopedEmitter)
		if !isScoped {
			return leaf{}, fastdecline.EmitUnscoped
		}
		emit = se.EmitScoped
	}
	literal, imports, ok := emit(target)
	if c := emitted(literal, imports, ok); c != 0 {
		return leaf{}, c
	}
	if slices.Contains(withheld, literal) {
		return leaf{}, fastdecline.EmitWithheld
	}
	l := leaf{function: function{literal: literal, imports: imports}, target: target}
	if !sizedOrBool(target) {
		return l, 0
	}
	literal, imports, ok = em.EmitAppend(target)
	if emitted(literal, imports, ok) == 0 && !slices.Contains(withheld, literal) {
		l.appends = &function{literal: literal, imports: imports}
	}
	return l, 0
}

// emitted returns the zero Condition where an Emitter's answer of literal,
// imports and ok is a function the package doc's "# The Emitter seam" admits:
// ok true, a function literal, and imports passing foreignImport; and
// otherwise the Condition of the first of those it fails.
func emitted(literal string, imports []string, ok bool) fastdecline.Condition {
	switch {
	case !ok:
		return fastdecline.EmitRefused
	case !strings.HasPrefix(literal, "func("):
		return fastdecline.EmitNotFunction
	case slices.ContainsFunc(imports, foreignImport):
		return fastdecline.EmitForeignImport
	}
	return 0
}

// appendable returns the value stages of ls's leaf that an Append function tests a value of it
// against before writing it, ok true, where the package doc's "# The Emitter seam" gives ls an
// append: none for a bare ls of target string, which is written as itself, and, for a leaf of
// any other target, the value stages of its integer stages, its bounds and its enumeration,
// none for bool, where the leaf carries an append function, ls has no patterns and each stage
// has the appendTest capability and holds its target, each bound's canonical form and each
// member's a value of it. ok is false for every other ls, a string chain with a whiteSpace,
// pattern, length, enumeration or assertion stage among them, a chain with a pattern but
// xs:integer's, integer stages with a digits stage or an integerAssertion, and decimal,
// temporal, duration, binary and float stages, whose stages an Append function does not test,
// bool stages, and stamp, qname and precisionDecimal stages, whose leaf carries no append
// function. chainStages is a closed sum, so its switch is STYLE T2's sealed-sum exception.
func appendable(ls leafStages) ([]appendTest, bool) {
	l := ls.leaf
	if l.target == reflect.TypeFor[string]() {
		return nil, ls.bare()
	}
	if l.appends == nil || len(ls.patterns) > 0 {
		return nil, false
	}
	switch s := ls.stages.(type) {
	case integerStages:
		tests := make([]appendTest, len(s.stages))
		for i, vs := range s.stages {
			test, ok := vs.(appendTest)
			if !ok || !test.holds(l.target) {
				return nil, false
			}
			tests[i] = test
		}
		return tests, true
	case decimalStages, temporalStages, stampStages, durationStages, binaryStages, floatStages, boolStages, qnameStages, precisionDecimalStages:
		return nil, false
	}
	return nil, true
}

// holds reports whether the canonical integer canonical is a value of target,
// a sized Go integer: whether strconv's ParseInt, or ParseUint for an
// unsigned target, reads it at target's width.
func holds(target reflect.Type, canonical string) bool {
	if target.Kind() >= reflect.Uint8 {
		_, err := strconv.ParseUint(canonical, 10, target.Bits())
		return err == nil
	}
	_, err := strconv.ParseInt(canonical, 10, target.Bits())
	return err == nil
}

// stageTest renders the test that the value expr, of a sized Go integer, fails
// one of stages: each stage's fails, in stages' order, joined by ||.
func stageTest(expr string, stages []appendTest) string {
	tests := make([]string, len(stages))
	for i, vs := range stages {
		tests[i] = vs.fails(expr)
	}
	return strings.Join(tests, " || ")
}

// facetStages dispatches the facet test on a, the atomic st is declared over,
// and returns the stages it admits and the patterns of leafStages:
// patternsAlone for AtomicBool, nil, the collapse and its patterns alone;
// precisionDecimalStagesOf for AtomicPrecisionDecimal, its patterns and its
// precisionDecimal stages, whatever stages it admits, none among them;
// qnameFacets for AtomicQName, its patterns and, where st has an enumeration,
// its qname stages, nil, the collapse and those patterns alone, where it has
// none; boundedStagesOf for durationDatatypes, its patterns and, where st has a
// bound or an enumeration, its duration stages, nil, the collapse and those
// patterns alone, where it has none; temporalFacets for AtomicDateTimeStamp,
// its patterns and its stamp stages, whatever stages it admits, none among
// them; temporalFacets for an a of any other datatype struct, fastTarget's of
// fastDatatypes, its patterns and, where it admits any, its temporal stages,
// nil, the collapse and those patterns alone, where it has none; stringStagesOf
// for AtomicString, its string stages and patterns; decimalStagesOf for
// AtomicBigRat, its patterns and, where st has a value stage, its decimal
// stages, nil, the collapse and those patterns alone, where it has none;
// binaryStagesOf for AtomicHexBinary and AtomicBase64Binary, its patterns and,
// where st has a length or enumeration stage, its binary stages, nil, the
// collapse and those patterns alone, where it has none; boundedStagesOf for
// AtomicFloat32 and AtomicFloat64, its patterns and, where st has a bound or an
// enumeration stage, its float stages, nil, the collapse and those patterns
// alone, where it has none; and integerStagesOf for every other a fastTarget
// admits, an integer, sized or AtomicBigInt, its integer stages and patterns.
func facetStages(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType, a goshape.Atomic) (chainStages, []*regexp.Regexp, fastdecline.Condition, error) {
	if a == goshape.AtomicBool {
		patterns, c, err := patternsAlone(schema, st)
		return nil, patterns, c, err
	}
	if a == goshape.AtomicPrecisionDecimal {
		stages, patterns, c, err := precisionDecimalStagesOf(schema, b, st)
		if err != nil || c != 0 {
			return nil, nil, c, err
		}
		return precisionDecimalStages{stages: stages}, patterns, 0, nil
	}
	if slices.Contains(durationDatatypes, a) {
		stages, patterns, c, err := boundedStagesOf(schema, b, st, func(bd bound) durationStage { return durationBound{bd} }, func(e mappedEnumeration) durationStage { return e })
		if err != nil || c != 0 || len(stages) == 0 {
			return nil, patterns, c, err
		}
		return durationStages{stages: stages}, patterns, 0, nil
	}
	if a == goshape.AtomicQName {
		return qnameFacets(schema, b, st)
	}
	if _, isStruct := a.Datatype(); isStruct {
		stages, patterns, c, err := temporalFacets(schema, b, st, a)
		if err != nil || c != 0 {
			return nil, nil, c, err
		}
		if a == goshape.AtomicDateTimeStamp {
			return stampStages{stages: stages}, patterns, 0, nil
		}
		if len(stages) == 0 {
			return nil, patterns, 0, nil
		}
		return temporalStages{stages: stages}, patterns, 0, nil
	}
	if a == goshape.AtomicString {
		stages, patterns, c, err := stringStagesOf(schema, b, st)
		if err != nil || c != 0 {
			return nil, nil, c, err
		}
		return stages, patterns, 0, nil
	}
	if a == goshape.AtomicBigRat {
		stages, patterns, c, err := decimalStagesOf(schema, b, st)
		if err != nil || c != 0 || len(stages) == 0 {
			return nil, patterns, c, err
		}
		return decimalStages{stages: stages}, patterns, 0, nil
	}
	if a == goshape.AtomicHexBinary || a == goshape.AtomicBase64Binary {
		stages, patterns, c, err := binaryStagesOf(schema, b, st)
		if err != nil || c != 0 || len(stages) == 0 {
			return nil, patterns, c, err
		}
		return binaryStages{stages: stages}, patterns, 0, nil
	}
	if a == goshape.AtomicFloat32 || a == goshape.AtomicFloat64 {
		stages, patterns, c, err := boundedStagesOf(schema, b, st, func(bd bound) floatStage { return floatBound{bd} }, func(e mappedEnumeration) floatStage { return e })
		if err != nil || c != 0 || len(stages) == 0 {
			return nil, patterns, c, err
		}
		return floatStages{stages: stages}, patterns, 0, nil
	}
	stages, patterns, c, err := integerStagesOf(schema, b, st, a)
	if err != nil || c != 0 {
		return nil, nil, c, err
	}
	return stages, patterns, 0, nil
}

// precisionDecimalStagesOf classifies the effective facets of st, a type over
// xs:precisionDecimal, by kind, answering the stages the fast file runs after
// an Emitter's function, in {facets} order, none where st has no facet that
// gives one, and the patterns it runs ahead of that function, or, where the
// package doc's "# The Emitter seam" says st gets no fast function, the
// Condition of the first test it fails. A whiteSpace facet whose {value} is
// collapse, the {value} xs:precisionDecimal fixes, emits no stage but the
// collapse; each pattern facet, one per derivation step, is one of patterns,
// the regular expression patternOf compiles from its values, any patternOf
// refuses declining st; each minInclusive, minExclusive, maxInclusive and
// maxExclusive facet is a precisionDecimalBound of the {value} foldBound
// folds, and its enumeration facet a mappedEnumeration of the members
// foldMembers folds, each admitted only where parsedBy, of st's governing
// mapping, the one whose Emitter writes the chain's function, accepts each
// form; its totalDigits facet is a coefficientLimit of the limit digitsOf
// reads, and each minScale and maxScale facet the scaleLimit scaleLimitOf
// reads; and any other facet, an assertion among them, declines st. It differs
// from boundedStagesOf, whose loop it shares, in the last three facets, which
// apply to no float and no duration (cos-applicable-facets).
func precisionDecimalStagesOf(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType) ([]precisionDecimalStage, []*regexp.Regexp, fastdecline.Condition, error) {
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		return nil, nil, 0, err
	}
	m, ok, err := value.GoverningMapping(b, schema, st)
	if err != nil {
		return nil, nil, 0, err
	}
	if !ok {
		return nil, nil, fastdecline.PrecisionDecimalNoMapping, nil
	}
	var stages []precisionDecimalStage
	var patterns []*regexp.Regexp
	for _, ef := range eff {
		switch kind := ef.Facet().Kind(); kind {
		case xsd.FacetWhiteSpace:
			if !slices.Equal(ef.Facet().Values(), []string{"collapse"}) {
				return nil, nil, fastdecline.PrecisionDecimalWhiteSpace, nil
			}
		case xsd.FacetPattern:
			re, c := patternOf(ef.Facet().Values())
			if c != 0 {
				return nil, nil, c, nil
			}
			patterns = append(patterns, re)
		case xsd.FacetMinInclusive, xsd.FacetMinExclusive, xsd.FacetMaxInclusive, xsd.FacetMaxExclusive:
			canonical, c, err := foldBound(schema, b, st, ef, parsedBy(m))
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			stages = append(stages, precisionDecimalBound{boundOf(kind, canonical)})
		case xsd.FacetEnumeration:
			members, c, err := foldMembers(schema, b, st, ef, canonicalMember(parsedBy(m)))
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			stages = append(stages, mappedEnumeration{members: facetMembers(members)})
		case xsd.FacetTotalDigits:
			d, c := digitsOf(ef.Facet())
			if c != 0 {
				return nil, nil, c, nil
			}
			stages = append(stages, coefficientLimit{limit: d.limit})
		case xsd.FacetMinScale, xsd.FacetMaxScale:
			l, c := scaleLimitOf(ef.Facet())
			if c != 0 {
				return nil, nil, c, nil
			}
			stages = append(stages, l)
		default:
			return nil, nil, fastdecline.PrecisionDecimalFacet, nil
		}
	}
	return stages, patterns, 0, nil
}

// patternsAlone classifies the effective facets of st, whose Go type is bool,
// by kind, answering the patterns the fast file runs ahead of an Emitter's
// function, or, where the package doc's "# The Emitter seam" says st gets no
// fast function, the Condition of the first test it fails. A whiteSpace facet
// whose {value} is collapse, the {value} xs:boolean fixes, emits no stage but
// the collapse; each pattern facet, one per derivation step, is one of
// patterns, the regular expression patternOf compiles from its values, any
// patternOf refuses declining st; and any other facet, an assertion among
// them, declines st. It differs from binaryStagesOf, whose loop it shares, in
// answering no stage after the Emitter's function, so it reads no governing
// mapping.
func patternsAlone(schema *xsd.Schema, st *xsd.SimpleType) ([]*regexp.Regexp, fastdecline.Condition, error) {
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		return nil, 0, err
	}
	var patterns []*regexp.Regexp
	for _, ef := range eff {
		switch ef.Facet().Kind() {
		case xsd.FacetWhiteSpace:
			if !slices.Equal(ef.Facet().Values(), []string{"collapse"}) {
				return nil, fastdecline.PatternsAloneWhiteSpace, nil
			}
		case xsd.FacetPattern:
			re, c := patternOf(ef.Facet().Values())
			if c != 0 {
				return nil, c, nil
			}
			patterns = append(patterns, re)
		default:
			return nil, fastdecline.PatternsAloneFacet, nil
		}
	}
	return patterns, 0, nil
}

// qnameFacets classifies the effective facets of st, whose Go type is
// xs:QName's datatype struct, by kind, answering the qname stages the fast
// file runs after the Emitter's function, nil where st has no enumeration
// facet, and the patterns it runs ahead of that function, or the Condition of
// the first test the package doc's "# The Emitter seam" sets one over that
// struct that st fails, in this order: each whiteSpace facet, collapse or
// QNameWhiteSpace; each pattern facet, one of patterns as patternOf compiles
// it, or its Condition; each length, minLength and maxLength facet, no stage;
// an enumeration facet, the qnameStages whose members foldMembers folds under
// b with nameMember, or its Condition; any other facet, QNameFacet; and then,
// where st has no enumeration facet, a {primitive type definition} of
// xs:NOTATION, QNameNOTATION.
func qnameFacets(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType) (chainStages, []*regexp.Regexp, fastdecline.Condition, error) {
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		return nil, nil, 0, err
	}
	var stages chainStages
	var patterns []*regexp.Regexp
	for _, ef := range eff {
		switch ef.Facet().Kind() {
		case xsd.FacetWhiteSpace:
			if !slices.Equal(ef.Facet().Values(), []string{"collapse"}) {
				return nil, nil, fastdecline.QNameWhiteSpace, nil
			}
		case xsd.FacetPattern:
			re, c := patternOf(ef.Facet().Values())
			if c != 0 {
				return nil, nil, c, nil
			}
			patterns = append(patterns, re)
		case xsd.FacetLength, xsd.FacetMinLength, xsd.FacetMaxLength:
		case xsd.FacetEnumeration:
			members, c, err := foldMembers(schema, b, st, ef, nameMember(schema, b))
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			stages = qnameStages{members: members}
		default:
			return nil, nil, fastdecline.QNameFacet, nil
		}
	}
	if stages != nil {
		return stages, patterns, 0, nil
	}
	primitive, err := st.Primitive(schema)
	if err != nil {
		return nil, nil, 0, err
	}
	if primitive != nil && primitive.Name() == (xsd.QName{Space: xsd.XMLSchemaNS, Local: "NOTATION"}) {
		return nil, nil, fastdecline.QNameNOTATION, nil
	}
	return nil, patterns, 0, nil
}

// temporalFacets classifies the effective facets of st, whose Go type is a
// date or time datatype struct or, a being AtomicDateTimeStamp,
// xs:dateTimeStamp's, by kind, answering the bound, enumeration, explicitTimezone
// and assertion stages the fast file runs after an Emitter's function, in the
// order the package doc's "# The Emitter seam" states, none where st has none, and
// the patterns it runs ahead of that function, or, where that section says st gets
// no fast function, the Condition of the first test it fails. A whiteSpace facet
// whose {value} is collapse, the {value} its primitive fixes, and, for a date or
// time datatype struct, an explicitTimezone facet whose {value} is optional fail
// no value (Datatypes §4.3.6, §4.3.14.3 clause 3), so the fast file emits no stage
// but the collapse for them; for a date or time datatype struct, an
// explicitTimezone facet whose {value} is required or prohibited is a
// timezoneStage at its position; for xs:dateTimeStamp's, an explicitTimezone facet
// whose {value} is required, which Datatypes §3.4.28.2 fixes and
// timezone-valid-restriction keeps, must be present, ahead of every bound and
// enumeration facet as the package doc's "# The Emitter seam" states, and a
// stampStages' stage tests it ahead of their stages; each pattern facet, one per
// derivation step, is one of patterns, the regular expression patternOf compiles
// from its values, any patternOf refuses declining st; each minInclusive,
// minExclusive, maxInclusive and maxExclusive facet is an instantBound whose
// {value} foldBound folds to its canonical form, and its enumeration facet an
// instantEnumeration whose members foldMembers folds, each admitted only where
// parsedBy, of st's governing mapping, the one whose Emitter writes the chain's
// function, accepts each form, the test the package doc's "# The Emitter seam"
// states, which then maps the forms at package initialization; its assertions
// facet is a dateAssertion per {test}, as dateAssertionOf reads it, after every
// other stage whatever the facet's position, as codec's runtime path runs them;
// and any other facet, and any other explicitTimezone {value}, which no parsed
// schema holds, declines st.
func temporalFacets(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType, a goshape.Atomic) ([]temporalStage, []*regexp.Regexp, fastdecline.Condition, error) {
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		return nil, nil, 0, err
	}
	m, ok, err := value.GoverningMapping(b, schema, st)
	if err != nil {
		return nil, nil, 0, err
	}
	if !ok {
		return nil, nil, fastdecline.TemporalNoMapping, nil
	}
	stamp, explicit := a == goshape.AtomicDateTimeStamp, false
	var stages, assertions []temporalStage
	var patterns []*regexp.Regexp
	for _, ef := range eff {
		values := ef.Facet().Values()
		switch kind := ef.Facet().Kind(); kind {
		case xsd.FacetWhiteSpace:
			if !slices.Equal(values, []string{"collapse"}) {
				return nil, nil, fastdecline.TemporalWhiteSpace, nil
			}
		case xsd.FacetExplicitTimezone:
			if stamp && !slices.Equal(values, []string{"required"}) {
				return nil, nil, fastdecline.StampTimezone, nil
			}
			if stamp && len(stages) > 0 {
				return nil, nil, fastdecline.StampTimezoneAfterStage, nil
			}
			explicit = true
			if stamp {
				continue
			}
			switch {
			case slices.Equal(values, []string{"required"}):
				stages = append(stages, timezoneStage{prohibited: false})
			case slices.Equal(values, []string{"prohibited"}):
				stages = append(stages, timezoneStage{prohibited: true})
			case !slices.Equal(values, []string{"optional"}):
				return nil, nil, fastdecline.TemporalTimezone, nil
			}
		case xsd.FacetPattern:
			re, c := patternOf(values)
			if c != 0 {
				return nil, nil, c, nil
			}
			patterns = append(patterns, re)
		case xsd.FacetMinInclusive, xsd.FacetMinExclusive, xsd.FacetMaxInclusive, xsd.FacetMaxExclusive:
			canonical, c, err := foldBound(schema, b, st, ef, parsedBy(m))
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			stages = append(stages, instantBound{boundOf(kind, canonical)})
		case xsd.FacetEnumeration:
			members, c, err := foldMembers(schema, b, st, ef, canonicalMember(parsedBy(m)))
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			stages = append(stages, instantEnumeration{members: facetMembers(members)})
		case xsd.FacetAssertions:
			tests, _ := ef.Facet().Assertions()
			for _, as := range tests {
				a, c, err := dateAssertionOf(schema, b, st, as.Test(), parsedBy(m))
				if err != nil || c != 0 {
					return nil, nil, c, err
				}
				assertions = append(assertions, a)
			}
		default:
			return nil, nil, fastdecline.TemporalFacet, nil
		}
	}
	if stamp && !explicit {
		return nil, nil, fastdecline.StampNoTimezone, nil
	}
	return append(stages, assertions...), patterns, 0, nil
}

// dateAssertionOf returns the dateAssertion of test, a {test} of an assertions
// facet of st, a type over a date or time datatype struct, whose constants
// dayForm folds to forms admits accepts, and the zero Condition; or
// unreadCondition's of one xpath.DateFacetConditions does not read, as it reads
// none of a type over any datatype but xs:date's, or dayForm's of the first
// constant it declines. Its error is a fault resolving st's chain.
func dateAssertionOf(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType, test xsd.XPathExpression, admits func(form string) fastdecline.Condition) (dateAssertion, fastdecline.Condition, error) {
	conditions, unread := xpath.DateFacetConditions(test, schema, st)
	if unread != 0 {
		return dateAssertion{}, unreadCondition(unread), nil
	}
	a := dateAssertion{test: test, conditions: conditions}
	for _, dc := range conditions {
		day, isDay := dc.(xpath.DayCondition)
		if !isDay {
			continue
		}
		form, c, err := dayForm(schema, b, st, day.Operand(), admits)
		if err != nil || c != 0 {
			return dateAssertion{}, c, err
		}
		a.days = append(a.days, form)
	}
	return a, 0, nil
}

// dayForm folds lexical, the StringLiteral of an xs:date constant of a {test}
// over st, whose {primitive type definition} is xs:date, to a canonical form
// admits accepts, as the cast xs:date($lexical) maps it: normalized by
// xs:date's whiteSpace, parsed by xs:date's own governing mapping under b,
// never st's, and folded by its Canonical. Its Condition is DayNoMapping where
// b maps xs:date by none, DayUnparsed where that mapping refuses lexical, whose
// cast raises over every value, and canonicalMember's. Its error is a fault
// resolving st's chain.
func dayForm(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType, lexical string, admits func(form string) fastdecline.Condition) (string, fastdecline.Condition, error) {
	date, err := st.Primitive(schema)
	if err != nil {
		return "", 0, err
	}
	m, governed, err := value.GoverningMapping(b, schema, date)
	if err != nil {
		return "", 0, err
	}
	if !governed {
		return "", fastdecline.DayNoMapping, nil
	}
	normalized, err := value.ApplyWhiteSpace(schema, date, lexical)
	if err != nil {
		return "", 0, err
	}
	v, err := m.Parse(normalized, nil)
	if err != nil {
		//nolint:nilerr // a constant xs:date's mapping refuses declines the fast function: the runtime path still decides the type.
		return "", fastdecline.DayUnparsed, nil
	}
	form, c := canonicalMember(admits)(m, v, date, normalized, nil)
	return form, c, nil
}

// unreadCondition is the Condition each classifier of an assertions facet
// declines on for a {test} of it left unread, naming the {test}'s form, and the
// zero one for a {test} that was read.
func unreadCondition(unread xpath.FacetUnread) fastdecline.Condition {
	switch unread {
	case xpath.FacetUnevaluated:
		return fastdecline.AssertionUnevaluated
	case xpath.FacetContextItem:
		return fastdecline.AssertionContextItem
	case xpath.FacetCurrentDate:
		return fastdecline.AssertionCurrentDate
	case xpath.FacetCastable:
		return fastdecline.AssertionCastable
	case xpath.FacetCast:
		return fastdecline.AssertionCast
	case xpath.FacetOther:
		return fastdecline.AssertionForm
	}
	return 0
}

// parsedBy returns the test that m's Parse accepts form, a facet's canonical
// form or the numeral of a numberTest, and m's Canonical renders the value
// it gives with a nil error, so that the function m's Emitter writes maps it
// to codec's conversion of a form m renders: the zero Condition where it
// does, and otherwise the Condition of the first of those it fails. A nil
// Canonical declines: m renders no form for codec to convert.
func parsedBy(m value.Mapping) func(form string) fastdecline.Condition {
	return func(form string) fastdecline.Condition {
		v, err := m.Parse(form, nil)
		if err != nil {
			return fastdecline.ParsedUnparsed
		}
		if m.Canonical == nil {
			return fastdecline.ParsedNoCanonical
		}
		_, err = m.Canonical(v)
		return unless(err == nil, fastdecline.ParsedCanonicalRefused)
	}
}

// binaryStagesOf classifies the effective facets of st, whose Go type is
// []byte, by kind, answering the stages the fast file runs after an
// Emitter's function, in {facets} order, none where st has no length,
// minLength, maxLength or enumeration facet, and the patterns it runs ahead
// of that function, or, where the package doc's "# The Emitter seam" says st
// gets no fast function, the Condition of the first test it fails. A
// whiteSpace facet whose {value} is collapse, the {value} xs:hexBinary and
// xs:base64Binary fix, emits no stage but the collapse; each pattern facet,
// one per derivation step, is one of patterns, the regular expression
// patternOf compiles from its values, any patternOf refuses declining st;
// each length, minLength and maxLength facet is an octetLimit, as
// lengthLimitOf reads it; its enumeration facet is a mappedEnumeration whose
// members foldMembers folds, admitted only where parsedBy, of st's governing
// mapping, the one whose Emitter writes the chain's function, accepts each
// form; and any other facet, an assertion among them, declines st.
func binaryStagesOf(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType) ([]binaryStage, []*regexp.Regexp, fastdecline.Condition, error) {
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		return nil, nil, 0, err
	}
	m, ok, err := value.GoverningMapping(b, schema, st)
	if err != nil {
		return nil, nil, 0, err
	}
	if !ok {
		return nil, nil, fastdecline.BinaryNoMapping, nil
	}
	var stages []binaryStage
	var patterns []*regexp.Regexp
	for _, ef := range eff {
		switch ef.Facet().Kind() {
		case xsd.FacetWhiteSpace:
			if !slices.Equal(ef.Facet().Values(), []string{"collapse"}) {
				return nil, nil, fastdecline.BinaryWhiteSpace, nil
			}
		case xsd.FacetPattern:
			re, c := patternOf(ef.Facet().Values())
			if c != 0 {
				return nil, nil, c, nil
			}
			patterns = append(patterns, re)
		case xsd.FacetLength, xsd.FacetMinLength, xsd.FacetMaxLength:
			limit, c := lengthLimitOf(ef.Facet())
			if c != 0 {
				return nil, nil, c, nil
			}
			stages = append(stages, octetLimit{limit})
		case xsd.FacetEnumeration:
			members, c, err := foldMembers(schema, b, st, ef, canonicalMember(parsedBy(m)))
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			stages = append(stages, mappedEnumeration{members: facetMembers(members)})
		default:
			return nil, nil, fastdecline.BinaryFacet, nil
		}
	}
	return stages, patterns, 0, nil
}

// boundedStagesOf classifies the effective facets of st, whose Go type is
// float32, float64 or xs:duration's, xs:dayTimeDuration's or
// xs:yearMonthDuration's datatype struct, by kind, answering the stages of
// the sum S the fast file runs after an Emitter's function, in {facets}
// order, none where st has no bound and no enumeration facet, and the
// patterns it runs ahead of that function, or, where the package doc's "# The
// Emitter seam" says st gets no fast function, the Condition of the first
// test it fails. A whiteSpace facet whose {value} is collapse, the {value}
// xs:float, xs:double and xs:duration fix, emits no stage but the collapse;
// each pattern facet, one per derivation step, is one of patterns, the
// regular expression patternOf compiles from its values, any patternOf
// refuses declining st; each minInclusive, minExclusive, maxInclusive and
// maxExclusive facet is the stage bounded makes of the bound whose {value}
// foldBound folds, a floatBound or a durationBound, and its enumeration facet
// the stage enumerated makes of the mappedEnumeration whose members
// foldMembers folds, each admitted only where parsedBy, of st's governing
// mapping, the one whose Emitter writes the chain's function, accepts each
// form; and any other facet, an assertion among them, declines st. It differs
// from binaryStagesOf, whose loop it shares, in the facets it admits: the
// bounds, which xs:hexBinary and xs:base64Binary are not ordered for, where
// that one admits the length facets, which do not apply to a float or a
// duration (cos-applicable-facets); and from temporalFacets in admitting no
// explicitTimezone, which applies to neither (Datatypes §3.3.4.3, §3.3.5.3,
// §3.3.6.3).
func boundedStagesOf[S mappedStage](schema *xsd.Schema, b value.Backend, st *xsd.SimpleType, bounded func(bound) S, enumerated func(mappedEnumeration) S) ([]S, []*regexp.Regexp, fastdecline.Condition, error) {
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		return nil, nil, 0, err
	}
	m, ok, err := value.GoverningMapping(b, schema, st)
	if err != nil {
		return nil, nil, 0, err
	}
	if !ok {
		return nil, nil, fastdecline.BoundedNoMapping, nil
	}
	var stages []S
	var patterns []*regexp.Regexp
	for _, ef := range eff {
		switch kind := ef.Facet().Kind(); kind {
		case xsd.FacetWhiteSpace:
			if !slices.Equal(ef.Facet().Values(), []string{"collapse"}) {
				return nil, nil, fastdecline.BoundedWhiteSpace, nil
			}
		case xsd.FacetPattern:
			re, c := patternOf(ef.Facet().Values())
			if c != 0 {
				return nil, nil, c, nil
			}
			patterns = append(patterns, re)
		case xsd.FacetMinInclusive, xsd.FacetMinExclusive, xsd.FacetMaxInclusive, xsd.FacetMaxExclusive:
			canonical, c, err := foldBound(schema, b, st, ef, parsedBy(m))
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			stages = append(stages, bounded(boundOf(kind, canonical)))
		case xsd.FacetEnumeration:
			members, c, err := foldMembers(schema, b, st, ef, canonicalMember(parsedBy(m)))
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			stages = append(stages, enumerated(mappedEnumeration{members: facetMembers(members)}))
		default:
			return nil, nil, fastdecline.BoundedFacet, nil
		}
	}
	return stages, patterns, 0, nil
}

// stringStagesOf classifies the effective facets of st, whose Go type is
// string, by kind, answering the stages the fast file emits around an
// Emitter's function, or, where the package doc's "# The Emitter seam" says
// st gets no fast function, the Condition of the first test it fails. It
// first declines st unless its {primitive type definition} is, by identity,
// the schema's builtin xs:string or its builtin xs:anyURI, the two primitives
// whose length cvc-length-valid, cvc-minLength-valid and cvc-maxLength-valid
// clause 1.1 measure in characters: goshape.AtomicType gives the special
// types AtomicString too. It records the role identityRole finds on st's
// {base type definition} chain and declines nothing for it; the package doc's
// "# The Emitter seam" states what a fast function does with the role. Its
// one whiteSpace facet, which it requires, is its whiteSpace stage, preserve,
// replace or collapse; each pattern facet, one per derivation step, one of
// patterns, the regular expression patternOf compiles from its values, the
// builtin ones of xs:Name, xs:NCName, xs:NMTOKEN and xs:language among them,
// any patternOf refuses declining st; each length, minLength and maxLength
// facet a characterLimit, as lengthLimitOf reads it; its enumeration facet a
// stringEnumeration whose members foldMembers folds under b, admitting every
// form; each length and enumeration stage at its {facets} position; its
// assertions facet a stringAssertion per {test} xpath.StringFacetConditions
// reads, after every other stage whatever the facet's position, as codec's
// runtime path runs them, one it leaves unread declining st on
// unreadCondition's; and any other facet declines st.
func stringStagesOf(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType) (stringStages, []*regexp.Regexp, fastdecline.Condition, error) {
	str, _ := schema.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: "string"})
	uri, _ := schema.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: "anyURI"})
	primitive, err := st.Primitive(schema)
	switch {
	case err != nil:
		return stringStages{}, nil, 0, err
	case primitive == nil:
		return stringStages{}, nil, fastdecline.StringNoPrimitive, nil
	case xsd.TypeDefinition(primitive) != str && xsd.TypeDefinition(primitive) != uri:
		return stringStages{}, nil, fastdecline.StringPrimitive, nil
	}
	role, err := identityRole(schema, st)
	if err != nil {
		return stringStages{}, nil, 0, err
	}
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		return stringStages{}, nil, 0, err
	}
	stages := stringStages{identity: role}
	var assertions []stringStage
	var patterns []*regexp.Regexp
	for _, ef := range eff {
		switch ef.Facet().Kind() {
		case xsd.FacetPattern:
			re, c := patternOf(ef.Facet().Values())
			if c != 0 {
				return stringStages{}, nil, c, nil
			}
			patterns = append(patterns, re)
		case xsd.FacetWhiteSpace:
			switch values := ef.Facet().Values(); {
			case slices.Equal(values, []string{"preserve"}):
				stages.whiteSpace = preserveWS
			case slices.Equal(values, []string{"replace"}):
				stages.whiteSpace = replaceWS
			case slices.Equal(values, []string{"collapse"}):
				stages.whiteSpace = collapseWS
			default:
				return stringStages{}, nil, fastdecline.StringWhiteSpace, nil
			}
		case xsd.FacetLength, xsd.FacetMinLength, xsd.FacetMaxLength:
			limit, c := lengthLimitOf(ef.Facet())
			if c != 0 {
				return stringStages{}, nil, c, nil
			}
			stages.stages = append(stages.stages, characterLimit{limit})
		case xsd.FacetEnumeration:
			members, c, err := foldMembers(schema, b, st, ef, canonicalMember(anyForm))
			if err != nil || c != 0 {
				return stringStages{}, nil, c, err
			}
			stages.stages = append(stages.stages, stringEnumeration{members: facetMembers(members)})
		case xsd.FacetAssertions:
			tests, _ := ef.Facet().Assertions()
			for _, as := range tests {
				conditions, unread := xpath.StringFacetConditions(as.Test(), schema, st)
				if unread != 0 {
					return stringStages{}, nil, unreadCondition(unread), nil
				}
				assertions = append(assertions, stringAssertion{test: as.Test(), conditions: conditions})
			}
		default:
			return stringStages{}, nil, fastdecline.StringFacet, nil
		}
	}
	if stages.whiteSpace == 0 {
		return stringStages{}, nil, fastdecline.StringNoWhiteSpace, nil
	}
	stages.stages = append(stages.stages, assertions...)
	return stages, patterns, 0, nil
}

// identityRole returns the identity of the first of the schema's builtin
// xs:ID, xs:IDREF and xs:ENTITY, compared by identity, on the {base type
// definition} chain of st, st itself included, and noIdentity where none lies
// on it: each restricts xs:NCName directly, so a chain holds at most one. The
// package doc's "# The Emitter seam" states what a fast function does with the
// role. The walk carries no cycle guard (STYLE D4): Phase B rejects every
// circular chain, and xs:anySimpleType, the one type with no base, ends it.
func identityRole(schema *xsd.Schema, st *xsd.SimpleType) (identity, error) {
	// roles holds each builtin the schema has, in the order of identity's
	// values, so roles[i] plays identity i+1.
	var roles [3]xsd.TypeDefinition
	for i, local := range []string{"ID", "IDREF", "ENTITY"} {
		roles[i], _ = schema.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: local})
	}
	for t := st; t != nil; {
		if i := slices.Index(roles[:], xsd.TypeDefinition(t)); i >= 0 {
			return identity(i + 1), nil
		}
		base, err := t.Base(schema)
		if err != nil {
			return noIdentity, err
		}
		t = base
	}
	return noIdentity, nil
}

// integerStagesOf classifies the effective facets of st, whose Go type is the
// integer of a, by kind, answering the stages the fast file emits around an
// Emitter's function, or, where the package doc's "# The Emitter seam" says
// st gets no fast function, the Condition of the first test it fails. Its
// whiteSpace facet is collapseWhiteSpace; each pattern facet whose {value} is
// xs:integer's, read from the schema's builtin, is the one integerPattern,
// however many steps repeat it, since pattern facets of different steps are
// ANDed (xr-pattern), and each other pattern facet, one per derivation step,
// is one of patterns, the regular expression patternOf compiles from its
// values, any patternOf refuses declining st; its fractionDigits facet emits
// nothing, since no lexical integerPattern matches has a fractional digit;
// each minInclusive, minExclusive, maxInclusive and maxExclusive facet is a
// bound stage whose {value} foldBound folds to a canonical integer, an
// exclusive one compared strictly with that {value} itself; its enumeration
// facet is an enumeration stage whose members foldMembers folds to canonical
// integers; and its totalDigits facet is the digits stage digitsOf reads;
// each of those value stages at its {facets} position, which that section
// orders; and its assertions facet is an integerAssertion per {test}
// xpath.IntegerFacetConditions reads, after every other stage whatever the
// facet's position, as codec's runtime path runs them, one it leaves unread
// declining st on unreadCondition's. Which bounds it needs, a sized a's or
// AtomicBigInt's, is that section's; only a minInclusive or a maxInclusive
// counts toward a sized a's.
func integerStagesOf(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType, a goshape.Atomic) (integerStages, []*regexp.Regexp, fastdecline.Condition, error) {
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		return integerStages{}, nil, 0, err
	}
	integer, err := integerPatternValues(schema)
	if err != nil {
		return integerStages{}, nil, 0, err
	}
	if integer == nil {
		return integerStages{}, nil, fastdecline.IntegerNoPattern, nil
	}
	integers, mins, maxes := 0, 0, 0
	var stages, assertions []valueStage
	var patterns []*regexp.Regexp
	for _, ef := range eff {
		values := ef.Facet().Values()
		switch kind := ef.Facet().Kind(); kind {
		case xsd.FacetWhiteSpace:
			if !slices.Equal(values, []string{"collapse"}) {
				return integerStages{}, nil, fastdecline.IntegerWhiteSpace, nil
			}
		case xsd.FacetPattern:
			if slices.Equal(values, integer) {
				integers++
				continue
			}
			re, c := patternOf(values)
			if c != 0 {
				return integerStages{}, nil, c, nil
			}
			patterns = append(patterns, re)
		case xsd.FacetFractionDigits:
			if !slices.Equal(values, []string{"0"}) {
				return integerStages{}, nil, fastdecline.IntegerFractionDigits, nil
			}
		case xsd.FacetMinInclusive, xsd.FacetMinExclusive, xsd.FacetMaxInclusive, xsd.FacetMaxExclusive:
			canonical, c, err := foldBound(schema, b, st, ef, canonicalIntegerForm)
			if err != nil || c != 0 {
				return integerStages{}, nil, c, err
			}
			stages = append(stages, boundOf(kind, canonical))
			if kind == xsd.FacetMinInclusive {
				mins++
			}
			if kind == xsd.FacetMaxInclusive {
				maxes++
			}
		case xsd.FacetEnumeration:
			members, c, err := foldMembers(schema, b, st, ef, canonicalMember(canonicalIntegerForm))
			if err != nil || c != 0 {
				return integerStages{}, nil, c, err
			}
			stages = append(stages, enumeration{members: facetMembers(members)})
		case xsd.FacetTotalDigits:
			d, c := digitsOf(ef.Facet())
			if c != 0 {
				return integerStages{}, nil, c, nil
			}
			stages = append(stages, d)
		case xsd.FacetAssertions:
			tests, _ := ef.Facet().Assertions()
			for _, as := range tests {
				conditions, unread := xpath.IntegerFacetConditions(as.Test(), schema, st)
				if unread != 0 {
					return integerStages{}, nil, unreadCondition(unread), nil
				}
				assertions = append(assertions, integerAssertion{test: as.Test(), conditions: conditions})
			}
		default:
			return integerStages{}, nil, fastdecline.IntegerFacet, nil
		}
	}
	switch {
	case integers == 0:
		return integerStages{}, nil, fastdecline.IntegerPatternAbsent, nil
	case a != goshape.AtomicBigInt && mins == 0:
		return integerStages{}, nil, fastdecline.IntegerNoMinInclusive, nil
	case a != goshape.AtomicBigInt && maxes == 0:
		return integerStages{}, nil, fastdecline.IntegerNoMaxInclusive, nil
	case len(integer) != 1:
		return integerStages{}, nil, fastdecline.IntegerPatternValues, nil
	}
	pattern, err := regex.Translate(integer[0], regex.FlavorXSD, "")
	if err != nil {
		return integerStages{}, nil, 0, err
	}
	// The emitted regexp.MustCompile cannot panic once this compiles.
	if _, err := regexp.Compile(pattern); err != nil {
		//nolint:nilerr // a pattern RE2 does not compile declines the fast function: the runtime path still decides the type.
		return integerStages{}, nil, fastdecline.IntegerPatternUncompiled, nil
	}
	return integerStages{pattern: pattern, stages: append(stages, assertions...)}, patterns, 0, nil
}

// decimalStagesOf classifies the effective facets of st, whose Go type is
// big.Rat, by kind, answering the value stages the fast file runs after an
// Emitter's function, empty where st has no bound, no enumeration and no
// digits facet, and the patterns it runs ahead of that function, or, where
// the package doc's "# The Emitter seam" says st gets no fast function, the
// Condition of the first test it fails. Its whiteSpace facet is
// collapseWhiteSpace; each pattern facet, one per derivation step, one of
// patterns, the regular expression patternOf compiles from its values, any
// patternOf refuses declining st; each minInclusive, minExclusive,
// maxInclusive and maxExclusive facet a bound whose {value} foldBound folds
// to a canonical decimal, an exclusive one compared strictly; its enumeration
// facet an enumeration stage whose members foldMembers folds to canonical
// decimals; its totalDigits and fractionDigits facets the digits stages
// digitsOf reads; each value stage at its {facets} position, which that
// section orders; and any other facet declines st.
func decimalStagesOf(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType) ([]valueStage, []*regexp.Regexp, fastdecline.Condition, error) {
	eff, err := st.EffectiveFacets(schema)
	if err != nil {
		return nil, nil, 0, err
	}
	var stages []valueStage
	var patterns []*regexp.Regexp
	for _, ef := range eff {
		switch kind := ef.Facet().Kind(); kind {
		case xsd.FacetWhiteSpace:
			if !slices.Equal(ef.Facet().Values(), []string{"collapse"}) {
				return nil, nil, fastdecline.DecimalWhiteSpace, nil
			}
		case xsd.FacetPattern:
			re, c := patternOf(ef.Facet().Values())
			if c != 0 {
				return nil, nil, c, nil
			}
			patterns = append(patterns, re)
		case xsd.FacetMinInclusive, xsd.FacetMinExclusive, xsd.FacetMaxInclusive, xsd.FacetMaxExclusive:
			canonical, c, err := foldBound(schema, b, st, ef, canonicalDecimalForm)
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			stages = append(stages, boundOf(kind, canonical))
		case xsd.FacetEnumeration:
			members, c, err := foldMembers(schema, b, st, ef, canonicalMember(canonicalDecimalForm))
			if err != nil || c != 0 {
				return nil, nil, c, err
			}
			stages = append(stages, enumeration{members: facetMembers(members)})
		case xsd.FacetTotalDigits, xsd.FacetFractionDigits:
			d, c := digitsOf(ef.Facet())
			if c != 0 {
				return nil, nil, c, nil
			}
			stages = append(stages, d)
		default:
			return nil, nil, fastdecline.DecimalFacet, nil
		}
	}
	return stages, patterns, 0, nil
}

// integerPatternValues returns the {value} of the pattern facet the schema's
// builtin xs:integer declares, nil where it declares none.
func integerPatternValues(schema *xsd.Schema) ([]string, error) {
	td, ok := schema.Type(xsd.QName{Space: xsd.XMLSchemaNS, Local: "integer"})
	integer, isSimple := td.(*xsd.SimpleType)
	if !ok || !isSimple {
		return nil, nil
	}
	for _, f := range integer.OwnFacets() {
		if f.Kind() == xsd.FacetPattern {
			return f.Values(), nil
		}
	}
	return nil, nil
}

// canonicalInteger matches a canonical integer lexical (Datatypes §3.4.13.2):
// no leading zero and no sign but a minus, zero alone being "0".
var canonicalInteger = regexp.MustCompile(`^(0|-?[1-9][0-9]*)$`)

// canonicalDecimal matches a canonical decimal lexical (Datatypes §3.3.3.2,
// f-decimalCanmap): a canonical integer, or no sign but a minus, then an
// integer part of no leading zero but a lone one, a point and a fractional
// part ending in a nonzero digit.
var canonicalDecimal = regexp.MustCompile(`^(0|-?[1-9][0-9]*|-?(0|[1-9][0-9]*)\.[0-9]*[1-9])$`)

// canonicalIntegerForm is foldBound's and canonicalMember's canonical for an
// integer chain, and enumerationForms' for one: canonicalInteger's
// MatchString, NotCanonicalInteger where it does not match.
func canonicalIntegerForm(form string) fastdecline.Condition {
	return unless(canonicalInteger.MatchString(form), fastdecline.NotCanonicalInteger)
}

// canonicalDecimalForm is foldBound's and canonicalMember's canonical for a
// decimal chain, and enumerationForms' for one: canonicalDecimal's
// MatchString, NotCanonicalDecimal where it does not match.
func canonicalDecimalForm(form string) fastdecline.Condition {
	return unless(canonicalDecimal.MatchString(form), fastdecline.NotCanonicalDecimal)
}

// anyForm is canonicalMember's canonical and enumerationForms' for a
// stringEnumeration, whose stage writes each member as a Go string
// literal, which spells every string: it admits every form.
func anyForm(string) fastdecline.Condition { return 0 }

// foldBound folds the {value} of ef, a bound facet in st's {facets}, to the
// canonical form, an integer's or a decimal's, compareInteger or
// compareDecimal compares with, as value's bound stage parses it:
// [value.BoundFacetValue] states the space it is parsed in, or to the
// canonical form of a date or time type's value that a temporalValue maps,
// or of a float, duration or precisionDecimal type's value that a floatBound, a
// durationBound or a precisionDecimalBound maps. canonical is the forms the
// stage can compare with: canonicalIntegerForm or canonicalDecimalForm, or, for
// a date or time type, a float type, a duration type and a precisionDecimal
// type, parsedBy's test of its governing mapping, each answering the zero
// Condition for a form it admits. Its Condition is BoundNoValue where
// [value.BoundFacetValue] answers ok false, BoundNoCanonical where its Mapping
// has no Canonical, BoundCanonicalRefused where Canonical refuses the {value},
// and canonical's where canonical rejects the canonical form. Its error is
// [value.BoundFacetValue]'s.
func foldBound(schema *xsd.Schema, b value.Backend, st *xsd.SimpleType, ef xsd.EffectiveFacet, canonical func(form string) fastdecline.Condition) (string, fastdecline.Condition, error) {
	v, m, ok, err := value.BoundFacetValue(b, schema, st, ef)
	if err != nil {
		return "", 0, err
	}
	if !ok {
		return "", fastdecline.BoundNoValue, nil
	}
	if m.Canonical == nil {
		return "", fastdecline.BoundNoCanonical, nil
	}
	form, err := m.Canonical(v)
	if err != nil {
		//nolint:nilerr // a {value} of no canonical form a stage compares with declines the fast function: the runtime path still decides the type.
		return "", fastdecline.BoundCanonicalRefused, nil
	}
	return form, canonical(form), nil
}

// foldMembers folds each member of the {value} of ef, the enumeration facet in
// st's {facets}, in order, by fold to the member its chain's enumeration
// stage compares with, as codec's runtime path parses it: normalized by
// value.ApplyWhiteSpace under the whiteSpace in force on the {base type
// definition} of ef's declaring type, never under st's, since a declaring type
// that sets its own whiteSpace does not renormalize the members it writes
// against its base; then parsed, with no facet tested, by the governing
// mapping of that declaring type, found on st's chain as
// [value.BoundFacetValue]'s doc finds a bound's, under value.MemberContext of
// the member, as codec's runtime path parses every member; and folded by fold,
// which is given that mapping, the value it parsed, that base, the normalized
// lexical and that context, and answers the zero Condition for a member it
// folds: canonicalMember for a chain whose stage compares canonical forms, and
// nameMember for a qnameStages. Its Condition, the zero one where it folds
// every member, is the first failing test's where no type on st's chain is
// ef's declaring type, where its base has no whiteSpace in force, where its
// governing mapping is absent or refuses a member, or, fold's, where fold
// declines a member: that declines the fast function, never fails Generate,
// since codec.Decode, not Generate, answers for the type. Its error is a fault
// reading st's chain. The walk carries no cycle guard (STYLE D4): Phase B
// rejects every circular chain.
func foldMembers[T any](schema *xsd.Schema, b value.Backend, st *xsd.SimpleType, ef xsd.EffectiveFacet, fold func(m value.Mapping, v value.Value, base *xsd.SimpleType, normalized string, ctx value.Context) (T, fastdecline.Condition)) ([]T, fastdecline.Condition, error) {
	var base *xsd.SimpleType
	declaring := st
	for ; declaring != nil; declaring = base {
		var err error
		base, err = declaring.Base(schema)
		if err != nil {
			return nil, 0, err
		}
		if declaring.Name() == ef.Declaring() {
			break
		}
	}
	if declaring == nil {
		return nil, fastdecline.MembersNoDeclaring, nil
	}
	m, ok, err := value.GoverningMapping(b, schema, declaring)
	if err != nil {
		return nil, 0, err
	}
	if !ok {
		return nil, fastdecline.MembersNoMapping, nil
	}
	members, _ := ef.Facet().EnumerationMembers()
	folded := make([]T, len(members))
	for i, member := range members {
		normalized, err := value.ApplyWhiteSpace(schema, base, member.Lexical())
		if value.IsFacetPrecondition(err) {
			//nolint:nilerr // a base of no whiteSpace in force, which codec normalizes members under none, declines the fast function: the runtime path still decides the type.
			return nil, fastdecline.MembersNoWhiteSpace, nil
		}
		if err != nil {
			return nil, 0, err
		}
		ctx := value.MemberContext(member)
		v, err := m.Parse(normalized, ctx)
		if err != nil {
			//nolint:nilerr // an enumeration member the declaring type's mapping refuses declines the fast function: the runtime path still decides the type.
			return nil, fastdecline.MembersUnparsed, nil
		}
		f, c := fold(m, v, base, normalized, ctx)
		if c != 0 {
			return nil, c, nil
		}
		folded[i] = f
	}
	return folded, 0, nil
}

// canonicalMember is foldMembers' fold, and fixedChain's, for a chain whose
// enumeration stage compares canonical forms: it folds the value v of a member
// by m's Canonical, m being the governing mapping that parsed it, to the form
// canonical admits. canonical is the forms the stage can compare with, each
// answering the zero Condition for a form it admits: canonicalIntegerForm or
// canonicalDecimalForm for compareInteger or compareDecimal, anyForm for a
// stringEnumeration, and parsedBy's test of the type's governing mapping for a
// mappedEnumeration or an instantEnumeration. Its Condition is
// MembersNoCanonical where m has no Canonical, MembersCanonicalRefused where
// Canonical refuses v, and canonical's where canonical rejects the form.
func canonicalMember(canonical func(form string) fastdecline.Condition) func(value.Mapping, value.Value, *xsd.SimpleType, string, value.Context) (string, fastdecline.Condition) {
	return func(m value.Mapping, v value.Value, _ *xsd.SimpleType, _ string, _ value.Context) (string, fastdecline.Condition) {
		if m.Canonical == nil {
			return "", fastdecline.MembersNoCanonical
		}
		form, err := m.Canonical(v)
		if err != nil {
			return "", fastdecline.MembersCanonicalRefused
		}
		return form, canonical(form)
	}
}

// nameMember is foldMembers' fold for a qnameStages, under b over schema: it
// holds the normalized lexical of a member to value.ValidateLexical against
// base, the {base type definition} of the type declaring the facet, under ctx,
// the member's value.MemberContext, which holds an xs:NOTATION member to the
// schema's notation declarations as its doc states, and then resolves it by
// memberName. Its Condition is MembersNameInvalid where ValidateLexical
// returns any error, a member a schema xsd.SchemaBuilder.Finalize built with
// no restriction checker can hold, and memberName's where memberName declines
// it.
func nameMember(schema *xsd.Schema, b value.Backend) func(value.Mapping, value.Value, *xsd.SimpleType, string, value.Context) (xsd.QName, fastdecline.Condition) {
	return func(_ value.Mapping, _ value.Value, base *xsd.SimpleType, normalized string, ctx value.Context) (xsd.QName, fastdecline.Condition) {
		if _, err := value.ValidateLexical(b, schema, base, normalized, ctx, assertionsDeclined{}); err != nil {
			return xsd.QName{}, fastdecline.MembersNameInvalid
		}
		return memberName(normalized, ctx)
	}
}

// memberName returns the expanded name an enumeration member's lexical, or
// one item of a list member, resolves to under ctx, the member's
// value.MemberContext, by xmlqname.Resolve, the resolution codec gives an
// instance's xs:QName or xs:NOTATION value, and the zero Condition; its
// Condition is NameUnresolved where Resolve resolves it to none, which a
// backend whose Parse accepted the lexical under ctx reaches only by breaking
// value.Context's doc.
func memberName(lexical string, ctx value.Context) (xsd.QName, fastdecline.Condition) {
	space, local, ok := xmlqname.Resolve(lexical, ctx.LookupNamespace)
	if !ok {
		return xsd.QName{}, fastdecline.NameUnresolved
	}
	return xsd.QName{Space: space, Local: local}, 0
}

// assertionsDeclined is the value.AssertionEvaluator nameMember and
// nameListEnumerationOf hand value.ValidateLexical: codegen evaluates no
// {test} at generation time, so it declines each, and the member of a type
// with an assertions facet is not decided valid, which declines the fast
// function.
type assertionsDeclined struct{}

// Evaluate declines every {test}.
func (assertionsDeclined) Evaluate(value.Backend, xsd.TypeResolver, *xsd.SimpleType, xsd.XPathExpression, value.Value) value.AssertionAnswer {
	return value.AssertionDeclinedBecause("codegen evaluates no assertion at generation time")
}

// fastTarget returns the target fastFunction asks an Emitter for when a type is
// declared over a: the bare Go type codec decodes a's values into, as
// goshape.Atomic.Scalar gives it, or, for a datatype struct of fastDatatypes, as
// goshape.Atomic.Struct does, and, for AtomicDateTimeStamp, xs:dateTime's unnamed struct,
// which its stampStages narrows to its own, and, for AtomicQName, xs:QName's and
// xs:NOTATION's, as goshape.Atomic.Struct gives it, and, for AtomicPrecisionDecimal,
// goshape.PrecisionDecimalTarget's struct, which codec decodes no value into and its
// precisionDecimalStages converts, for the atomics the package doc's "# The Emitter seam"
// says the fast file covers. string, big.Int, big.Rat, []byte, float32 and float64 are
// admitted by identity, not by their Kind, which would admit any string, struct, slice or
// float Scalar. []byte is AtomicHexBinary's and AtomicBase64Binary's, float32
// AtomicFloat32's and float64 AtomicFloat64's. string is AtomicString's, which goshape
// also gives the special types, which atomicLeaf admits before it asks fastTarget.
func fastTarget(a goshape.Atomic) (reflect.Type, fastdecline.Condition) {
	if slices.Contains(fastDatatypes, a) {
		t, ok := a.Struct()
		return t, unless(ok, fastdecline.TargetNoStruct)
	}
	if a == goshape.AtomicDateTimeStamp {
		t, ok := goshape.AtomicDateTime.Struct()
		return t, unless(ok, fastdecline.TargetNoStampStruct)
	}
	if a == goshape.AtomicQName {
		t, ok := a.Struct()
		return t, unless(ok, fastdecline.TargetNoQNameStruct)
	}
	if a == goshape.AtomicPrecisionDecimal {
		return goshape.PrecisionDecimalTarget(), 0
	}
	t, ok := a.Scalar()
	if !ok {
		return nil, fastdecline.TargetNoScalar
	}
	if t == reflect.TypeFor[string]() || t == reflect.TypeFor[big.Int]() || t == reflect.TypeFor[big.Rat]() || t == reflect.TypeFor[[]byte]() || t == reflect.TypeFor[float32]() || t == reflect.TypeFor[float64]() || sizedOrBool(t) {
		return t, 0
	}
	return nil, fastdecline.TargetUncovered
}

// fastDatatypes are the Atomics of the datatype structs fastTarget admits as
// goshape.Atomic.Struct gives them, the eleven datatype structs of the package
// doc's "# The Emitter seam" other than xs:dateTimeStamp's, xs:QName's and
// PrecisionDecimal: durationDatatypes and temporalDatatypes.
var fastDatatypes = slices.Concat(durationDatatypes, temporalDatatypes)

// durationDatatypes are the Atomics of the three duration datatypes,
// xs:duration's, xs:dayTimeDuration's and xs:yearMonthDuration's (Datatypes
// §3.3.6, §3.4.27, §3.4.26).
var durationDatatypes = []goshape.Atomic{goshape.AtomicDuration, goshape.AtomicDayTimeDuration, goshape.AtomicYearMonthDuration}

// temporalDatatypes are the Atomics of the eight date and time datatypes,
// xs:dateTime's, xs:time's, xs:date's, xs:gYearMonth's, xs:gYear's,
// xs:gMonthDay's, xs:gDay's and xs:gMonth's (Datatypes §3.3.7–§3.3.14), whose
// values compareInstant orders.
var temporalDatatypes = []goshape.Atomic{
	goshape.AtomicDateTime, goshape.AtomicTime, goshape.AtomicDate, goshape.AtomicGYearMonth,
	goshape.AtomicGYear, goshape.AtomicGMonthDay, goshape.AtomicGDay, goshape.AtomicGMonth,
}

// temporal reports whether target is the datatype struct of one of
// temporalDatatypes, decided by identity with each one's goshape.Atomic.Struct,
// never by its Kind or its fields, which xs:duration's struct shares the Kind
// of.
func temporal(target reflect.Type) bool {
	return slices.ContainsFunc(temporalDatatypes, func(a goshape.Atomic) bool {
		t, ok := a.Struct()
		return ok && t == target
	})
}

// datatypeOf returns the datatype whose datatype struct t is, xs:QName for
// the one xs:NOTATION shares, and true, decided by identity with
// goshape.Atomic.Struct, as temporal decides its own, and xs:precisionDecimal,
// which no Struct answers for, for goshape.PrecisionDecimalTarget's struct; or
// false for any other t.
func datatypeOf(t reflect.Type) (xsd.QName, bool) {
	if t == goshape.PrecisionDecimalTarget() {
		return goshape.AtomicPrecisionDecimal.Datatype()
	}
	for _, a := range slices.Concat(fastDatatypes, []goshape.Atomic{goshape.AtomicDateTimeStamp, goshape.AtomicQName}) {
		if s, ok := a.Struct(); ok && s == t {
			return a.Datatype()
		}
	}
	return xsd.QName{}, false
}

// durationStruct reports whether target is the datatype struct of one of
// durationDatatypes, decided by identity with each one's goshape.Atomic.Struct,
// as temporal decides its own, never by its Kind or its fields.
func durationStruct(target reflect.Type) bool {
	return slices.ContainsFunc(durationDatatypes, func(a goshape.Atomic) bool {
		t, ok := a.Struct()
		return ok && t == target
	})
}

// durationFields returns the names of target's fields in struct order, where
// durationStruct holds of target, and none for any other: Months and Seconds
// for xs:duration's datatype struct, Seconds for xs:dayTimeDuration's and
// Months for xs:yearMonthDuration's, each the one property its values differ
// in (Datatypes §3.4.27, §3.4.26).
func durationFields(target reflect.Type) []string {
	if !durationStruct(target) {
		return nil
	}
	names := make([]string, target.NumField())
	for i := range names {
		names[i] = target.Field(i).Name
	}
	return names
}

// durationCmps renders, for each of target's durationFields, the test that a's
// Cmp with b's satisfies relation, an operator and the 0 it compares with, a
// and b being addressable expressions of target.
func durationCmps(target reflect.Type, a, b, relation string) []string {
	fields := durationFields(target)
	tests := make([]string, len(fields))
	for i, f := range fields {
		tests[i] = fmt.Sprintf("%s.%s.Cmp(&%s.%[2]s) %[4]s", a, f, b, relation)
	}
	return tests
}

// partlyOrdered reports whether two values of target, a duration datatype
// struct, can be incomparable, so that a bound's stage orders them by
// compareDuration: whether target has both of xs:duration's fields. The order
// of Datatypes §3.3.6.1 on a target of one is that field's own.
func partlyOrdered(target reflect.Type) bool { return len(durationFields(target)) > 1 }

// sizedOrBool reports whether t is of kind bool or a sized integer, int8 to
// uint64: of the targets fastTarget gives, those emittedLeaf asks an Emitter
// for an append function for.
func sizedOrBool(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Bool, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	default:
		return false
	}
}

// foreignImport reports whether a fast function may not import path: one
// outside the standard library, whose first element holds no dot, other than
// xsderr.
func foreignImport(path string) bool {
	first, _, _ := strings.Cut(path, "/")
	return strings.Contains(first, ".") && path != xsderrPath
}
