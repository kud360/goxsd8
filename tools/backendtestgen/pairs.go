package main

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"

	"github.com/kud360/goxsd8/value"
)

// pair is the generator's view of one order-and-identity row, the twin of
// value/backendtest's pair: two lexicals of one type, the order the spec gives
// A's value against B's (Datatypes §2.2.3, Incomparable included), and whether
// the two values are identical (§2.2.1). It stores no equality answer: §2.2.3
// defines incomparable as "neither equal, less-than, nor greater-than", so the
// values are equal exactly when Order is value.Equal.
type pair struct {
	A, B      string
	Order     value.Ordering
	Identical bool
}

// newPair builds a pair, refusing an identical pair ordered Less or Greater:
// identical values are one value (§2.2.1), which no order places before or
// after itself.
func newPair(a, b string, order value.Ordering, identical bool) (pair, error) {
	if identical && (order == value.Less || order == value.Greater) {
		return pair{}, fmt.Errorf("pair %q/%q: identical values cannot be ordered %s", a, b, orderingIdent(order))
	}
	return pair{A: a, B: b, Order: order, Identical: identical}, nil
}

// boundFacets are the constraining facets whose check compares values by
// order (§4.3.7–§4.3.10), so a type to which one applies owes value.Ordered.
var boundFacets = []string{"minInclusive", "maxInclusive", "minExclusive", "maxExclusive"}

// checkPairFacets refuses pairs on a type none of whose applicable facets is a
// bound facet: such a type's values owe no value.Ordered, so a pair row could
// charge a conforming backend for lacking Cmp.
func checkPairFacets(t typeVectors) error {
	if len(t.Pairs) == 0 || slices.ContainsFunc(t.ApplicableFacets, func(f string) bool { return slices.Contains(boundFacets, f) }) {
		return nil
	}
	return fmt.Errorf("%s: carries order-and-identity pairs but no bound facet applies to it", t.Local)
}

// floatingPairs answers each sample pair of float (bitSize 32) or double
// (bitSize 64) lexicals, each checked against the type's lexical regex re, by
// the order and identity §3.3.4.1 (float) and §3.3.5.1 (double) state:
// "Equality is identity, except that 0 = −0 (although they are not identical)
// and NaN ≠ NaN (although NaN is of course identical to itself)"; "NaN is
// incomparable with any value in the value space including itself"; otherwise
// the order of the rationals, INF above and −INF below every other non-NaN
// value. Each lexical maps at bitSize as floatingCanonicalOf maps it.
func floatingPairs(re *regexp.Regexp, bitSize int, sample [][2]string) ([]pair, error) {
	out := make([]pair, 0, len(sample))
	for _, s := range sample {
		var f [2]float64
		for i, lex := range s {
			if !re.MatchString(lex) {
				return nil, fmt.Errorf("pair lexical %q does not match its own production regex", lex)
			}
			v, err := strconv.ParseFloat(lex, bitSize)
			if err != nil && !errors.Is(err, strconv.ErrRange) {
				return nil, fmt.Errorf("pair lexical %q: %w", lex, err)
			}
			f[i] = v
		}
		p, err := newPair(s[0], s[1], floatingOrder(f[0], f[1]), floatingIdentical(f[0], f[1]))
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// floatingOrder is the float/double order: NaN is Incomparable with every
// value, and 0 and −0 are Equal.
func floatingOrder(x, y float64) value.Ordering {
	switch {
	case math.IsNaN(x) || math.IsNaN(y):
		return value.Incomparable
	case x < y:
		return value.Less
	case x > y:
		return value.Greater
	}
	return value.Equal
}

// floatingIdentical is float/double identity: NaN is identical to NaN, and 0
// is not identical to −0.
func floatingIdentical(x, y float64) bool {
	if math.IsNaN(x) || math.IsNaN(y) {
		return math.IsNaN(x) && math.IsNaN(y)
	}
	return x == y && math.Signbit(x) == math.Signbit(y)
}

// rationalPairs answers each sample pair of decimal-space lexicals, each first
// passed to admit, which returns an error for a lexical outside the type: the
// order is the order of the real numbers (§3.3.3), and identity is equality,
// since precision is not in the value space ("the number 2.0 is not distinct
// from the number 2.00", §3.3.3) and §2.2.2 makes equality the identity
// relation where no exception is stated.
func rationalPairs(admit func(string) error, sample [][2]string) ([]pair, error) {
	out := make([]pair, 0, len(sample))
	for _, s := range sample {
		var r [2]*big.Rat
		for i, lex := range s {
			if err := admit(lex); err != nil {
				return nil, fmt.Errorf("pair lexical %q: %w", lex, err)
			}
			v, ok := new(big.Rat).SetString(lex)
			if !ok {
				return nil, fmt.Errorf("pair lexical %q is not a decimal numeral", lex)
			}
			r[i] = v
		}
		order := ratOrder(r[0], r[1])
		p, err := newPair(s[0], s[1], order, order == value.Equal)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// ratOrder is the order of the rationals x and y.
func ratOrder(x, y *big.Rat) value.Ordering {
	switch x.Cmp(y) {
	case -1:
		return value.Less
	case 1:
		return value.Greater
	}
	return value.Equal
}

// tzLimitRE captures the minute count of the sentence bounding timezoneOffset
// (§D.2.1): "timezoneOffset values are limited to 14 hours, which is 840 (= 60
// × 14) minutes."
var tzLimitRE = regexp.MustCompile(`values are limited to [0-9]+ hours, which is ([0-9]+) `)

// timezoneLimit extracts the largest timezoneOffset magnitude, in minutes, the
// seven-property model admits (§D.2.1). It fails loud if the sentence moves.
func timezoneLimit(spec string) (int, error) {
	m := tzLimitRE.FindStringSubmatch(spec)
	if m == nil {
		return 0, fmt.Errorf("timezoneOffset limit sentence not found")
	}
	return strconv.Atoi(m[1])
}

// dateTimePairs answers each sample pair of dateTime lexicals, each checked
// against the type's lexical regex re and mapped by dateTimeValueOf. The order
// is timeOnTimeline's (vp-dt-timeOnTimeline, §D.2.1) when both values carry a
// timezoneOffset or neither does. When one lacks it, the order imputes limit
// and −limit minutes to that one, and "using maximum and minimum
// timezoneOffset values for the one whose timezoneOffset is actually absent
// changes the resulting (strict) inequality" makes the pair Incomparable; a
// pair either imputation places Equal is a boundary that wording leaves
// undecided, refused here. Two values are identical when all seven properties
// agree (§2.2.1): they order Equal and carry the same timezoneOffset, since
// "values representing the same instant but having different time zone offsets
// are equal but not identical" (§3.3.7).
func dateTimePairs(re *regexp.Regexp, limit int, sample [][2]string) ([]pair, error) {
	out := make([]pair, 0, len(sample))
	for _, s := range sample {
		var v [2]dtValue
		for i, lex := range s {
			if !re.MatchString(lex) {
				return nil, fmt.Errorf("pair lexical %q does not match its own production regex", lex)
			}
			dv, err := dateTimeValueOf(lex)
			if err != nil {
				return nil, fmt.Errorf("pair lexical %q: %w", lex, err)
			}
			v[i] = dv
		}
		order, err := dateTimeOrder(v[0], v[1], limit)
		if err != nil {
			return nil, fmt.Errorf("pair %q/%q: %w", s[0], s[1], err)
		}
		p, err := newPair(s[0], s[1], order, order == value.Equal && sameOffset(v[0].tz, v[1].tz))
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// dateTimeOrder orders a against b as dateTimePairs states.
func dateTimeOrder(a, b dtValue, limit int) (value.Ordering, error) {
	if (a.tz == nil) == (b.tz == nil) {
		return ratOrder(timeOnTimeline(a, a.tz), timeOnTimeline(b, b.tz)), nil
	}
	var orders []value.Ordering
	for _, imputed := range []int{limit, -limit} {
		at, bt := a.tz, b.tz
		if at == nil {
			at = &imputed
		}
		if bt == nil {
			bt = &imputed
		}
		o := ratOrder(timeOnTimeline(a, at), timeOnTimeline(b, bt))
		if o == value.Equal {
			return 0, fmt.Errorf("imputing timezoneOffset %d places the two values Equal, a boundary the order leaves undecided", imputed)
		}
		orders = append(orders, o)
	}
	if orders[0] != orders[1] {
		return value.Incomparable, nil
	}
	return orders[0], nil
}

// sameOffset reports whether two timezoneOffsets are both absent or both the
// same number of minutes.
func sameOffset(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// timeOnTimeline is vp-dt-timeOnTimeline (§D.2.1) over v's properties with
// timezoneOffset tz, nil where it is absent: v's position on the time line in
// seconds. Every property of a dateTime value is present, so none is filled in.
func timeOnTimeline(v dtValue, tz *int) *big.Rat {
	yr := new(big.Int).Sub(v.year, big.NewInt(1))
	mi := int64(v.minute)
	if tz != nil {
		mi -= int64(*tz)
	}
	days := new(big.Int).Div(yr, big.NewInt(400))
	days.Sub(days, new(big.Int).Div(yr, big.NewInt(100)))
	days.Add(days, new(big.Int).Div(yr, big.NewInt(4)))
	for m := 1; m < v.month; m++ {
		days.Add(days, big.NewInt(int64(dtDaysInMonth(v.year, m))))
	}
	days.Add(days, big.NewInt(int64(v.day-1)))

	secs := new(big.Int).Mul(yr, big.NewInt(31536000))
	secs.Add(secs, new(big.Int).Mul(days, big.NewInt(86400)))
	secs.Add(secs, big.NewInt(3600*int64(v.hour)+60*mi))
	return new(big.Rat).Add(new(big.Rat).SetInt(secs), v.second)
}

// orderingIdent is the Go identifier emit writes for o.
func orderingIdent(o value.Ordering) string {
	switch o {
	case value.Less:
		return "value.Less"
	case value.Equal:
		return "value.Equal"
	case value.Greater:
		return "value.Greater"
	case value.Incomparable:
		return "value.Incomparable"
	}
	return fmt.Sprintf("value.Ordering(%d)", int(o))
}
