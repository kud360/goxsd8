package strict

import (
	"fmt"
	"math/big"
	"reflect"
	"strings"
)

// temporal is one of the eight date and time datatypes whose Mapping carries
// it as its [value.Emitter]: xs:dateTime, xs:time, xs:date, xs:gYearMonth,
// xs:gYear, xs:gMonthDay, xs:gDay and xs:gMonth (Datatypes §3.3.7–§3.3.14).
// xs:dateTimeStamp's Mapping, dateTime's aliased, carries
// temporalDateTime. The zero value is invalid (STYLE T1).
type temporal uint8

// The temporals.
const (
	temporalDateTime temporal = iota + 1
	temporalTime
	temporalDate
	temporalGYearMonth
	temporalGYear
	temporalGMonthDay
	temporalGDay
	temporalGMonth
)

// temporalShape is a temporal's datatype and the seven-property model's
// properties its lexical shows (§D.2.1): year, month and day, the clock's
// hour, minute and second, and, for every temporal, an optional
// timezoneOffset. Its lexical's fragments, its target's fields and the
// day-of-month check are each read from these four flags.
type temporalShape struct {
	local                  string
	year, month, day, time bool
}

// temporalShapes holds, indexed by temporal, its shape; index 0, the invalid
// temporal, holds none.
var temporalShapes = [...]temporalShape{
	temporalDateTime:   {local: "dateTime", year: true, month: true, day: true, time: true}, // §3.3.7
	temporalTime:       {local: "time", time: true},                                         // §3.3.8
	temporalDate:       {local: "date", year: true, month: true, day: true},                 // §3.3.9
	temporalGYearMonth: {local: "gYearMonth", year: true, month: true},                      // §3.3.10
	temporalGYear:      {local: "gYear", year: true},                                        // §3.3.11
	temporalGMonthDay:  {local: "gMonthDay", month: true, day: true},                        // §3.3.12
	temporalGDay:       {local: "gDay", day: true},                                          // §3.3.13
	temporalGMonth:     {local: "gMonth", month: true},                                      // §3.3.14
}

// shape returns d's temporalShape. An invalid d is an internal bug, which
// panics.
func (d temporal) shape() temporalShape {
	if d == 0 || int(d) >= len(temporalShapes) {
		panic(fmt.Sprintf("strict: invalid temporal %d", d))
	}
	return temporalShapes[d]
}

// target returns the one type d's Emit answers for: the unnamed struct whose
// fields are the properties d's shape shows, in §D.2.1's order, each of the
// Go type package codec's conversion gives it, Year a big.Int, Month, Day,
// Hour and Minute each a uint8, Second a big.Rat, and TimezoneOffset an
// *int16, nil for an absent one.
func (d temporal) target() reflect.Type {
	s := d.shape()
	var fields []reflect.StructField
	field := func(present bool, name string, t reflect.Type) {
		if present {
			fields = append(fields, reflect.StructField{Name: name, Type: t})
		}
	}
	field(s.year, "Year", reflect.TypeFor[big.Int]())
	field(s.month, "Month", reflect.TypeFor[uint8]())
	field(s.day, "Day", reflect.TypeFor[uint8]())
	field(s.time, "Hour", reflect.TypeFor[uint8]())
	field(s.time, "Minute", reflect.TypeFor[uint8]())
	field(s.time, "Second", reflect.TypeFor[big.Rat]())
	field(true, "TimezoneOffset", reflect.TypeFor[*int16]())
	return reflect.StructOf(fields)
}

// Emit answers ok only for target, the unnamed struct of d's properties, and
// false for every other target, a named struct of those fields and
// dateTimeStamp's struct, whose TimezoneOffset is an int16, among them. The
// function it emits reads the lexical by d's grammar, which d's Parse reads
// by its regular expression (§3.3.7.2–§3.3.14.2), byte by byte, and rejects
// every lexical Parse rejects, a day beyond its month's last among them
// (con-dateTime-dayValue, con-date-dayValue, con-gMonthDay-dayValue), with
// Parse's Rule and its grammar's message. It returns each property's local
// value, never converted to UTC (§D.2.1): a year of any length, read by
// math/big, its leap year decided from its last four digits, since 400
// divides 10000; an endOfDayFrag's 24:00:00 as midnight, carried into the
// next day for a dateTime (§E.3.1); a second's big.Rat read from its digits
// without trailing fractional zeros, which is the secondFrag Canonical
// renders; and a timezoneFrag's offset in minutes, -00:00 as 0. Each big.Int
// and big.Rat it holds is read by SetString into a zero value from the form
// Canonical renders that property in, so that reflect.DeepEqual holds it
// equal to the one codec reads from Canonical's form.
func (d temporal) Emit(target reflect.Type) (fn string, imports []string, ok bool) {
	if target != d.target() {
		return "", nil, false
	}
	s := d.shape()
	imports = []string{"github.com/kud360/goxsd8/xsderr"}
	if s.year || s.time {
		imports = append(imports, "math/big")
	}
	var b strings.Builder
	fmt.Fprintf(&b, `func(lexical []byte) (%[1]s, error) {
	// ruleDatatypeValid is Datatype Valid (Datatypes §4.1.4).
	const ruleDatatypeValid xsderr.Rule = %[2]q
	var v, zero %[1]s
	// reject is the rejection of a lexical outside xs:%[3]s's lexical space.
	reject := func() error {
		return xsderr.New(ruleDatatypeValid, xsderr.Loc{}, %[4]q, lexical)
	}
	i := 0
	// lit consumes c where it is the next byte, and reports whether it was.
	lit := func(c byte) bool {
		if i < len(lexical) && lexical[i] == c {
			i++
			return true
		}
		return false
	}
	// two consumes two digits and returns their value, ok false where the
	// next two bytes are not both digits.
	two := func() (uint8, bool) {
		if len(lexical)-i < 2 || lexical[i] < '0' || lexical[i] > '9' || lexical[i+1] < '0' || lexical[i+1] > '9' {
			return 0, false
		}
		i += 2
		return (lexical[i-2]-'0')*10 + lexical[i-1] - '0', true
	}
`, target, ruleDatatypeValid, s.local, fmt.Sprintf(temporalRejection, s.local))
	if s.year {
		b.WriteString(yearSource(s.month && s.day))
	}
	if !s.year && s.month {
		b.WriteString("\tif !lit('-') || !lit('-') {\n\t\treturn zero, reject()\n\t}\n")
	}
	if s.month {
		if s.year {
			b.WriteString("\tif !lit('-') {\n\t\treturn zero, reject()\n\t}\n")
		}
		b.WriteString("\tmonth, ok := two()\n\tif !ok || month < 1 || month > 12 {\n\t\treturn zero, reject()\n\t}\n\tv.Month = month\n")
	}
	if s.day {
		b.WriteString(daySource(s))
	}
	if s.time {
		if s.year {
			b.WriteString("\tif !lit('T') {\n\t\treturn zero, reject()\n\t}\n")
		}
		b.WriteString(clockSource(s.day))
	}
	b.WriteString(timezoneSource)
	return b.String(), imports, true
}

// EmitAppend answers false for every target: a datatype struct also holds
// struct values no value maps to (codegen/doc.go), so no function to it can
// keep [value.Emitter]'s promise for ok true that it cannot fail.
func (temporal) EmitAppend(reflect.Type) (fn string, imports []string, ok bool) {
	return "", nil, false
}

// temporalRejection is the message, formatted with a temporal's datatype's
// local name, of the rejection a temporal's function gives, formatted in
// turn with the lexical: Parse's for a lexical its regular expression does
// not match.
const temporalRejection = "%%q is not in the lexical space of xs:%s, which cvc-datatype-valid clause 2.1 requires it to be in"

// yearSource is the source of a yearFrag's step (§D.2.2, -?([1-9][0-9]{3,} |
// 0[0-9]{3})): an optional '-' and a run of four or more digits, exactly four
// where the first is 0, read into v.Year; and, where leap, the leap of its
// year, which the day-of-month step reads.
func yearSource(leap bool) string {
	src := `	year := i
	lit('-')
	digits := i
	for i < len(lexical) && '0' <= lexical[i] && lexical[i] <= '9' {
		i++
	}
	if n := i - digits; n < 4 || n > 4 && lexical[digits] == '0' {
		return zero, reject()
	}
	// SetString reads every run of digits, so its ok is not read; -0000 reads
	// as 0000 does.
	v.Year.SetString(string(lexical[year:i]), 10)
`
	if !leap {
		return src
	}
	return src + `	// leap is whether the year is a leap year (con-dateTime-dayValue): 400
	// divides 10000, so its last four digits decide it, whatever its length
	// and sign.
	last := int(lexical[i-4]-'0')*1000 + int(lexical[i-3]-'0')*100 + int(lexical[i-2]-'0')*10 + int(lexical[i-1]-'0')
	leap := last%4 == 0 && (last%100 != 0 || last%400 == 0)
`
}

// daySource is the source of the day step of a temporal of shape s: the
// '-' or '---' ahead of a dayFrag, then its two digits, 01 to 31, at most
// the month's last day where s has a month: daysIn's answer, by the year's
// leap where s has a year (con-dateTime-dayValue, con-date-dayValue), and by
// a leap year where it has none, February's 29 (con-gMonthDay-dayValue).
func daySource(s temporalShape) string {
	prefix := "\tif !lit('-') {\n\t\treturn zero, reject()\n\t}\n"
	if !s.month {
		prefix = "\tif !lit('-') || !lit('-') || !lit('-') {\n\t\treturn zero, reject()\n\t}\n"
	}
	src := prefix + "\tday, ok := two()\n\tif !ok || day < 1 || day > 31 {\n\t\treturn zero, reject()\n\t}\n"
	if !s.month {
		return src + "\tv.Day = day\n"
	}
	february := "return 29"
	if s.year {
		february = "if leap {\n\t\t\t\treturn 29\n\t\t\t}\n\t\t\treturn 28"
	}
	return src + fmt.Sprintf(`	// daysIn returns the last day of month.
	daysIn := func(month uint8) uint8 {
		switch month {
		case 4, 6, 9, 11:
			return 30
		case 2:
			%s
		}
		return 31
	}
	if day > daysIn(v.Month) {
		return zero, reject()
	}
	v.Day = day
`, february)
}

// clockSource is the source of the clock step (§D.2.2): hourFrag ':'
// minuteFrag ':' secondFrag, 00:00:00 to 23:59:59 and an optional '.' with
// one or more digits, or endOfDayFrag, 24:00:00 and an optional '.' with one
// or more zeros. The second is read from its digits up to its last nonzero
// fractional one, its '.' left out where none is, which is the secondFrag
// Canonical renders (f-seCanFragMap): 00 for an endOfDayFrag. An
// endOfDayFrag's hour is 0, and where carry, a dateTime's, its day is the
// next calendar day, rolling the month and the year forward (§E.3.1).
func clockSource(carry bool) string {
	src := `	hour, ok := two()
	if !ok || hour > 24 || !lit(':') {
		return zero, reject()
	}
	minute, ok := two()
	if !ok || minute > 59 || !lit(':') {
		return zero, reject()
	}
	second := i
	if s, ok := two(); !ok || s > 59 {
		return zero, reject()
	}
	end := i
	if lit('.') {
		fraction := i
		for i < len(lexical) && '0' <= lexical[i] && lexical[i] <= '9' {
			i++
		}
		if i == fraction {
			return zero, reject()
		}
		end = i
		for lexical[end-1] == '0' {
			end--
		}
		if lexical[end-1] == '.' {
			end--
		}
	}
	// An endOfDayFrag is 24:00:00 with no nonzero fractional digit.
	if hour == 24 && (minute != 0 || end != second+2 || lexical[second] != '0' || lexical[second+1] != '0') {
		return zero, reject()
	}
	// SetString reads every secondFrag, so its ok is not read.
	v.Second.SetString(string(lexical[second:end]))
	v.Minute = minute
	if hour < 24 {
		v.Hour = hour
	}
`
	if !carry {
		return src
	}
	return src + `	if hour == 24 {
		switch {
		case v.Day < daysIn(v.Month):
			v.Day++
		case v.Month < 12:
			v.Month, v.Day = v.Month+1, 1
		default:
			// The next year is read by SetString into a zero big.Int from the
			// form Canonical renders it in, as the year itself is.
			var next big.Int
			next.Add(&v.Year, big.NewInt(1))
			v.Year = big.Int{}
			v.Year.SetString(next.String(), 10)
			v.Month, v.Day = 1, 1
		}
	}
`
}

// timezoneSource is the source of the last step every temporal's function
// shares: an optional timezoneFrag (§D.2.2, Z | (+|-)((0[0-9]|1[0-3]):
// minuteFrag | 14:00)), its offset in minutes, Z and -00:00 being 0, then the
// end of the lexical.
const timezoneSource = `	if i < len(lexical) {
		var offset int16
		switch {
		case lit('Z'):
		case lit('+'), lit('-'):
			negative := lexical[i-1] == '-'
			hours, ok := two()
			if !ok || hours > 14 || !lit(':') {
				return zero, reject()
			}
			minutes, ok := two()
			if !ok || minutes > 59 || hours == 14 && minutes != 0 {
				return zero, reject()
			}
			offset = int16(hours)*60 + int16(minutes)
			if negative {
				offset = -offset
			}
		default:
			return zero, reject()
		}
		v.TimezoneOffset = &offset
	}
	if i != len(lexical) {
		return zero, reject()
	}
	return v, nil
}`
