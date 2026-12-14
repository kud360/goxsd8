package strict

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"

	"github.com/kud360/goxsd8/value"
	"github.com/kud360/goxsd8/xsderr"
)

// yearMonthDurationLexical is the yearMonthDuration lexical space
// (§3.4.26.1, yearMonthDurationLexicalRep, nt-42): duration's grammar with only
// the year-month half retained, transcribed verbatim from the two alternate
// regexes §3.4.26.1 gives. Anchored so the whole literal must match; a day/time
// character (D, T, H, S) is outside this space, which is the narrower gate Parse
// must apply independently of the generic pattern facet (value/backend.go).
var yearMonthDurationLexical = regexp.MustCompile(`^-?P(([0-9]+Y([0-9]+M)?)|([0-9]+M))$`)

// errNoYearMonthCanonical marks the one yearMonthDuration value (·months·=0) that
// has no canonical representation (§3.4.26.1 Note). It is unexported: no consumer
// distinguishes it yet (STYLE T5), but wrapping it keeps the case errors.Is-
// identifiable inside the package.
var errNoYearMonthCanonical = errors.New("yearMonthDuration: zero value has no canonical representation")

// parseYearMonthDuration maps a yearMonthDurationLexicalRep to its value
// (·yearMonthDurationMap·, f-yearMonthDurationMap, §3.4.26.1/§E.2): a restriction
// of ·durationMap· to the year-month half. It gates the narrower lexical space
// itself (the pattern facet may not have run — value/backend.go), then reuses
// duration's field extraction and ·duYearMonthFragmentMap· math verbatim.
//
// It reads the literal against the two clauses of cvc-datatype-valid in turn:
// first the lexical space of the primitive, duration (clause 2.1), then the
// builtin pattern facet [^DT]* (clause 1). A duration literal that misses
// yearMonthDurationLexical carries a D or T, so it is the pattern it fails.
func parseYearMonthDuration(lexical string, _ value.Context) (value.Value, error) {
	if !durationLexical.MatchString(lexical) {
		return nil, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, yearMonthDurationRejection, lexical)
	}
	if !yearMonthDurationLexical.MatchString(lexical) {
		return nil, xsderr.New(ruleDatatypeValid, xsderr.Loc{}, yearMonthDurationPatternRejection, lexical)
	}
	f := durationFields.FindStringSubmatch(lexical)
	// f[1]=sign, f[2]=years, f[3]=months; the day/time groups are always empty
	// here because the anchor above rejects any D/T character.
	negative := f[1] == "-"

	months := new(big.Int)
	addMonths(months, f[2], 12)
	addMonths(months, f[3], 1)

	// ·seconds· is definitionally absent from yearMonthDuration's value space
	// (§3.4.26), not coincidentally zero: state it as the zero value directly
	// rather than derive it from empty day/time fields (STYLE D3).
	seconds := new(big.Rat)

	if months.Sign() == 0 {
		negative = false
	}
	return durationVal{negative: negative, months: months, seconds: seconds}, nil
}

// yearMonthDurationRejection is the message parseYearMonthDuration and
// durationYearMonth's function give a lexical outside xs:duration's lexical
// space, formatted with that lexical.
const yearMonthDurationRejection = "%q is not in the lexical space of xs:duration, the primitive of xs:yearMonthDuration, which cvc-datatype-valid clause 2.1 requires it to be in"

// yearMonthDurationPatternRejection is the message parseYearMonthDuration and
// durationYearMonth's function give a duration lexical holding a day or time
// field, formatted with that lexical.
const yearMonthDurationPatternRejection = "%q has a day or time field, so it does not match yearMonthDuration's pattern facet [^DT]*, which cvc-datatype-valid clause 1 requires it to match"

// canonicalYearMonthDuration is the Mapping.Canonical wrapper
// (·yearMonthDurationCanonicalMap·, f-yearMonthDurationCanMap, §3.4.26.1/§E.2): a
// restriction of ·durationCanonicalMap· to the year-month half. It cannot reuse
// durationVal.Canonical, whose ·months·=0 branch emits "PT0S" — a 'T'-bearing
// string outside yearMonthDuration's [^DT]* lexical space (§3.4.26.2). A foreign
// value is a caller-contract violation (*xsderr.Error, like canonicalDuration);
// the zero value is a legally VALID value that simply has no canonical form
// (§3.4.26.1 Note, licensed by §2.3.1's "(where possible)"), so it violates no
// rule and is a plain error carrying none, NOT a validity verdict.
func canonicalYearMonthDuration(v value.Value) (string, error) {
	d, ok := v.(durationVal)
	if !ok {
		return "", xsderr.New(ruleDatatypeValid, xsderr.Loc{},
			"yearMonthDuration canonical: value of type %T is not a strict yearMonthDuration", v)
	}
	if d.months.Sign() == 0 {
		return "", fmt.Errorf("%w: its ·months· is 0, and duration's canonical \"PT0S\" is outside yearMonthDuration's [^DT]* lexical space", errNoYearMonthCanonical)
	}
	sgn := ""
	if d.negative {
		sgn = "-"
	}
	return sgn + "P" + yearMonthCanonicalFragment(d.months), nil
}
