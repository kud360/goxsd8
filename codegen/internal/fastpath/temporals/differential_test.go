package temporals

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/kud360/goxsd8/builtin/strict"
	"github.com/kud360/goxsd8/codec"
	"github.com/kud360/goxsd8/loader"
	"github.com/kud360/goxsd8/parser"
	"github.com/kud360/goxsd8/xsd"
	"github.com/kud360/goxsd8/xsderr"
)

// typeRule is cvc-type (Structures §3.3.4.4), the rule codec.Decode charges a
// rejected lexical to, its cause the rule the lexical failed (clause 3.1.3).
const typeRule xsderr.Rule = "cvc-type"

// datatypeValid is the outcome contentRows hold for a lexical outside its
// type's lexical space.
const datatypeValid = "cvc-type: cvc-datatype-valid"

// parseSchema parses this package's temporals.xsd on strict's backend.
func parseSchema(t testing.TB) *xsd.Schema {
	t.Helper()
	schema, err := parser.Parse("temporals.xsd", parser.WithResolver(loader.Dir(".")), parser.WithBackend(strict.New()))
	if err != nil {
		t.Fatal(err)
	}
	return schema
}

// document is the one-element document holding lexical as the content of the
// element local, each character escaped, so that the element's character
// content is lexical itself.
func document(t testing.TB, local, lexical string) []byte {
	t.Helper()
	var b bytes.Buffer
	fmt.Fprintf(&b, `<%s xmlns="urn:temporals">`, local)
	if err := xml.EscapeText(&b, []byte(lexical)); err != nil {
		t.Fatal(err)
	}
	fmt.Fprintf(&b, `</%s>`, local)
	return b.Bytes()
}

// codecOutcome names err, codec.Decode's error: "" for none, "decline" for a
// *codec.DeclineError, the Rule of its first violation for a charged
// instance, followed by ": " and the Rule of that violation's cause where it
// is cvc-type and its cause an *xsderr.Error, the Rule of an *xsderr.Error for
// a source fault, and the text of any other error.
func codecOutcome(err error) string {
	var decline *codec.DeclineError
	var source *xsderr.Error
	switch violations := codec.ViolationsOf(err); {
	case err == nil:
		return ""
	case errors.As(err, &decline):
		return "decline"
	case len(violations) > 0:
		var inner *xsderr.Error
		if violations[0].Rule == typeRule && errors.As(violations[0].Err, &inner) {
			return string(typeRule) + ": " + string(inner.Rule)
		}
		return string(violations[0].Rule)
	case errors.As(err, &source):
		return string(source.Rule)
	}
	return err.Error()
}

// fastOutcome names err, a decodeN's error, as codecOutcome names
// codec.Decode's for the lexical's document: "" for none, cvc-type followed
// by ": " and the Rule of an *xsderr.Error, and the text of any other error.
func fastOutcome(err error) string {
	var xe *xsderr.Error
	switch {
	case err == nil:
		return ""
	case errors.As(err, &xe):
		return string(typeRule) + ": " + string(xe.Rule)
	}
	return err.Error()
}

// element is one simple-type top-level element of temporals.xsd, or window,
// schedule, agenda, stamped, rota or appointment, whose decode is nil.
type element struct {
	local string
	// check is checkEntry of DecodeN on doc.
	check func(t testing.TB, schema *xsd.Schema, doc []byte) bool
	// outcome is codecOutcome of codec.Decode[N]'s error on doc.
	outcome func(schema *xsd.Schema, doc []byte) string
	// decode is decodeN's value, nil where it returns an error, and
	// fastOutcome of its error on lexical.
	decode func(lexical string) (any, string)
	// decoded is codec.Decode[N]'s value on doc, nil where it returns none,
	// and codecOutcome of its error.
	decoded func(schema *xsd.Schema, doc []byte) (any, string)
}

// elementOf is the element local, whose type is N, whose DecodeN is entry and
// whose decodeN is decode, nil for window, schedule, agenda, stamped, rota
// and appointment.
func elementOf[N any](local string, decode, entry func([]byte) (N, error)) element {
	el := element{
		local: local,
		check: func(t testing.TB, schema *xsd.Schema, doc []byte) bool {
			t.Helper()
			return checkEntry(t, schema, local, entry, doc)
		},
		outcome: func(schema *xsd.Schema, doc []byte) string {
			_, err := codec.Decode[N](schema, strict.New(), doc)
			return codecOutcome(err)
		},
		decoded: func(schema *xsd.Schema, doc []byte) (any, string) {
			v, err := codec.Decode[N](schema, strict.New(), doc)
			if err != nil {
				return nil, codecOutcome(err)
			}
			return *v, ""
		},
	}
	if decode != nil {
		el.decode = func(lexical string) (any, string) {
			v, err := decode([]byte(lexical))
			if err != nil {
				return nil, fastOutcome(err)
			}
			return v, ""
		}
	}
	return el
}

// elements are temporals.xsd's simple-type top-level elements of a date or
// time type, in document order, those of a bound or an enumeration, those
// of xs:dateTimeStamp, of a pattern, a bound or an enumeration or of none,
// and those of an explicitTimezone required or prohibited, alone or beside
// a bound or an enumeration, and a list of each, among them: time, of
// xs:string, is the schema's only to claim the name Time ahead of xs:time's
// datatype struct, which the walk names Time2.
var elements = []element{
	elementOf("date", decodeDate2, DecodeDate2),
	elementOf("instant", decodeInstant, DecodeInstant),
	elementOf("clock", decodeClock, DecodeClock),
	elementOf("yearMonth", decodeYearMonth, DecodeYearMonth),
	elementOf("year", decodeYear, DecodeYear),
	elementOf("monthDay", decodeMonthDay, DecodeMonthDay),
	elementOf("day", decodeDay, DecodeDay),
	elementOf("month", decodeMonth, DecodeMonth),
	elementOf("zoned", decodeZoned, DecodeZoned),
	elementOf("dates", decodeDates, DecodeDates),
	elementOf("years", decodeYears, DecodeYears),
	elementOf("noonMinInclusive", decodeNoonMinInclusive, DecodeNoonMinInclusive),
	elementOf("noonMinExclusive", decodeNoonMinExclusive, DecodeNoonMinExclusive),
	elementOf("noonMaxInclusive", decodeNoonMaxInclusive, DecodeNoonMaxInclusive),
	elementOf("noonMaxExclusive", decodeNoonMaxExclusive, DecodeNoonMaxExclusive),
	elementOf("localMinInclusive", decodeLocalMinInclusive, DecodeLocalMinInclusive),
	elementOf("localMinExclusive", decodeLocalMinExclusive, DecodeLocalMinExclusive),
	elementOf("localMaxInclusive", decodeLocalMaxInclusive, DecodeLocalMaxInclusive),
	elementOf("localMaxExclusive", decodeLocalMaxExclusive, DecodeLocalMaxExclusive),
	elementOf("farPast", decodeFarPast, DecodeFarPast),
	elementOf("sinceMillennium", decodeSinceMillennium, DecodeSinceMillennium),
	elementOf("sinceYearZero", decodeSinceYearZero, DecodeSinceYearZero),
	elementOf("untilMillennium", decodeUntilMillennium, DecodeUntilMillennium),
	elementOf("office", decodeOffice, DecodeOffice),
	elementOf("quarter", decodeQuarter, DecodeQuarter),
	elementOf("century", decodeCentury, DecodeCentury),
	elementOf("spring", decodeSpring, DecodeSpring),
	elementOf("payday", decodePayday, DecodePayday),
	elementOf("winter", decodeWinter, DecodeWinter),
	elementOf("deadlines", decodeDeadlines, DecodeDeadlines),
	elementOf("noonEnumeration", decodeNoonEnumeration, DecodeNoonEnumeration),
	elementOf("zuluNoon", decodeZuluNoon, DecodeZuluNoon),
	elementOf("holiday", decodeHoliday, DecodeHoliday),
	elementOf("bell", decodeBell, DecodeBell),
	elementOf("term", decodeTerm, DecodeTerm),
	elementOf("era", decodeEra, DecodeEra),
	elementOf("birthday", decodeBirthday, DecodeBirthday),
	elementOf("ides", decodeIdes, DecodeIdes),
	elementOf("harvest", decodeHarvest, DecodeHarvest),
	elementOf("localNewYear", decodeLocalNewYear, DecodeLocalNewYear),
	elementOf("meetings", decodeMeetings, DecodeMeetings),
	elementOf("eras", decodeEras, DecodeEras),
	elementOf("plainDays", decodePlainDays, DecodePlainDays),
	elementOf("stamp", decodeStamp, DecodeStamp),
	elementOf("stamps", decodeStamps, DecodeStamps),
	elementOf("shift", decodeShift, DecodeShift),
	elementOf("shifts", decodeShifts, DecodeShifts),
	elementOf("stampFrom", decodeStampFrom, DecodeStampFrom),
	elementOf("stampAfter", decodeStampAfter, DecodeStampAfter),
	elementOf("stampUntil", decodeStampUntil, DecodeStampUntil),
	elementOf("stampNewYear", decodeStampNewYear, DecodeStampNewYear),
	elementOf("stampZulu", decodeStampZulu, DecodeStampZulu),
	elementOf("stampOnes", decodeStampOnes, DecodeStampOnes),
	elementOf("zoneRequiredDateTime", decodeZoneRequiredDateTime, DecodeZoneRequiredDateTime),
	elementOf("zoneProhibitedDateTime", decodeZoneProhibitedDateTime, DecodeZoneProhibitedDateTime),
	elementOf("zoneRequiredDateTimes", decodeZoneRequiredDateTimes, DecodeZoneRequiredDateTimes),
	elementOf("zoneProhibitedDateTimes", decodeZoneProhibitedDateTimes, DecodeZoneProhibitedDateTimes),
	elementOf("zoneRequiredTime", decodeZoneRequiredTime, DecodeZoneRequiredTime),
	elementOf("zoneProhibitedTime", decodeZoneProhibitedTime, DecodeZoneProhibitedTime),
	elementOf("zoneRequiredDate", decodeZoneRequiredDate, DecodeZoneRequiredDate),
	elementOf("zoneProhibitedDate", decodeZoneProhibitedDate, DecodeZoneProhibitedDate),
	elementOf("zoneRequiredGYearMonth", decodeZoneRequiredGYearMonth, DecodeZoneRequiredGYearMonth),
	elementOf("zoneProhibitedGYearMonth", decodeZoneProhibitedGYearMonth, DecodeZoneProhibitedGYearMonth),
	elementOf("zoneRequiredGYear", decodeZoneRequiredGYear, DecodeZoneRequiredGYear),
	elementOf("zoneProhibitedGYear", decodeZoneProhibitedGYear, DecodeZoneProhibitedGYear),
	elementOf("zoneRequiredGMonthDay", decodeZoneRequiredGMonthDay, DecodeZoneRequiredGMonthDay),
	elementOf("zoneProhibitedGMonthDay", decodeZoneProhibitedGMonthDay, DecodeZoneProhibitedGMonthDay),
	elementOf("zoneRequiredGDay", decodeZoneRequiredGDay, DecodeZoneRequiredGDay),
	elementOf("zoneProhibitedGDay", decodeZoneProhibitedGDay, DecodeZoneProhibitedGDay),
	elementOf("zoneRequiredGMonth", decodeZoneRequiredGMonth, DecodeZoneRequiredGMonth),
	elementOf("zoneProhibitedGMonth", decodeZoneProhibitedGMonth, DecodeZoneProhibitedGMonth),
	elementOf("zoneEnumeration", decodeZoneEnumeration, DecodeZoneEnumeration),
	elementOf("zoneThenBound", decodeZoneThenBound, DecodeZoneThenBound),
	elementOf("boundThenZone", decodeBoundThenZone, DecodeBoundThenZone),
	elementOf("zoneBetween", decodeZoneBetween, DecodeZoneBetween),
}

// window is the element window, of a complex type whose leaves are of the
// datatype structs DateTime, Time2, GYearMonth, Date and GDay.
var window = elementOf[Window]("window", nil, DecodeWindow)

// schedule is the element schedule, of a complex type whose child leaf is of
// modernDate and whose attribute leaf is of afterNoon, each a type of a bound.
var schedule = elementOf[Schedule]("schedule", nil, DecodeSchedule)

// agenda is the element agenda, of a complex type whose child leaf restricts
// xs:time and whose attribute leaf restricts xs:gDay, each by an enumeration
// alone.
var agenda = elementOf[Agenda]("agenda", nil, DecodeAgenda)

// stamped is the element stamped, of a complex type whose child leaf and
// optional attribute leaf are of xs:dateTimeStamp.
var stamped = elementOf[Stamped]("stamped", nil, DecodeStamped)

// appointment is the element appointment, of a complex type whose child
// leaves and optional attribute leaves are of zoneRequired and
// zoneProhibited, restrictions of xs:dateTime by an explicitTimezone
// required and prohibited.
var appointment = elementOf[Appointment]("appointment", nil, DecodeAppointment)

// rota is the element rota, of a complex type whose child leaf and optional
// attribute leaf are of stampShift, a restriction of xs:dateTimeStamp by a
// pattern, a bound and an enumeration.
var rota = elementOf[Rota]("rota", nil, DecodeRota)

// elementNamed is the element of elements whose local name is local.
func elementNamed(t testing.TB, local string) element {
	t.Helper()
	i := slices.IndexFunc(elements, func(el element) bool { return el.local == local })
	if i < 0 {
		t.Fatalf("no element %s", local)
	}
	return elements[i]
}

// checkEntry fails unless entry, the DecodeN of the element local, keeps on
// doc both arms of the entry contract package codegen's doc states under "The
// Emitter seam", a decided document's value compared with codec.Decode's by
// reflect.DeepEqual, and reports whether entry decided doc.
func checkEntry[N any](t testing.TB, schema *xsd.Schema, local string, entry func([]byte) (N, error), doc []byte) bool {
	t.Helper()
	got, err := entry(doc)
	if err != nil {
		if !errors.Is(err, errors.ErrUnsupported) || !reflect.DeepEqual(got, *new(N)) {
			t.Errorf("%s %q: Decode = (%#v, %v), want the zero value and an error wrapping errors.ErrUnsupported", local, doc, got, err)
		}
		return false
	}
	want, cerr := codec.Decode[N](schema, strict.New(), doc)
	if cerr != nil || !reflect.DeepEqual(got, *want) {
		t.Errorf("%s %q: Decode decides %#v, codec.Decode gives (%#v, %v)", local, doc, got, want, cerr)
	}
	return true
}

// contentRow is one lexical TestDecode compares the element local's decodeN,
// DecodeN and codec.Decode on, the lexical as its document's content, and
// codec.Decode[N]'s outcome on that document, as codecOutcome names it.
type contentRow struct {
	local, lexical, codec string
}

// contentRows are the rows issue #4595's pre-flight owes and their
// neighbours: dates whose year lies past int64's range, which a year read by
// strconv.ParseInt does not decode, the leap day of a year past int64's
// range and of year 0000, the year -0000, a dateTime's and a time's
// endOfDayFrag, carried into the next day for a dateTime, under the offset
// -00:00, a second's trailing fractional zeros, and the day after the last of
// its month, its year's leap decided apart; each decided equal or charged
// cvc-datatype-valid as codec.Decode charges it.
var contentRows = []contentRow{
	{"date", "-99999999999999999999-01-01", ""},
	{"date", "-99999999999999999996-02-29", ""},
	{"date", "99999999999999999999-12-31Z", ""},
	{"date", "-99999999999999999999-02-29", datatypeValid},
	{"date", "0000-02-29", ""},
	{"date", "-0000-01-01", ""},
	{"date", "2001-02-29", datatypeValid},
	{"date", "1900-02-29", datatypeValid},
	{"date", "2000-02-29", ""},
	{"date", "2000-04-31", datatypeValid},
	{"date", " 2000-01-01-00:00 ", ""},
	{"date", "02000-01-01", datatypeValid},
	{"instant", "2000-01-01T24:00:00-00:00", ""},
	{"instant", "2000-01-01T00:00:05.500", ""},
	{"instant", "1999-12-31T24:00:00.000+14:00", ""},
	{"instant", "-0001-12-31T24:00:00", ""},
	{"instant", "2000-02-28T24:00:00", ""},
	{"instant", "2001-02-28T24:00:00", ""},
	{"instant", "2000-01-01T24:00:01", datatypeValid},
	{"instant", "2000-01-01T24:00:00.001", datatypeValid},
	{"instant", "2000-01-01T00:00:00+14:01", datatypeValid},
	{"instant", "2000-01-01T00:00:00.", datatypeValid},
	{"clock", "24:00:00", ""},
	{"clock", "23:59:59.9990-13:59", ""},
	{"clock", "24:00:00Z", ""},
	{"clock", "24:00", datatypeValid},
	{"yearMonth", "-0001-12", ""},
	{"yearMonth", "2000-13", datatypeValid},
	{"year", "12345+05:30", ""},
	{"year", "0", datatypeValid},
	{"monthDay", "--02-29", ""},
	{"monthDay", "--04-31", datatypeValid},
	{"day", "---31Z", ""},
	{"day", "---00", datatypeValid},
	{"month", "--12-14:00", ""},
	{"month", "--12--", datatypeValid},
	{"zoned", "2000-01-01Z", ""},
	{"zoned", "2000-01-01", ""},
	{"dates", "", ""},
	{"dates", " 0000-02-29  2001-01-01Z ", ""},
	{"dates", "2001-02-29", datatypeValid},
	{"years", "2000 -99999999999999999999 0000", ""},
	{"years", "2000 2001 2002 2003", "cvc-type: cvc-maxLength-valid"},
}

// windowOpen opens window's document element in no prefix, its required
// attribute every carried.
const windowOpen = `<window xmlns="urn:temporals" every="---01"`

// windowRows are window's documents, as codecOutcome names codec.Decode's
// outcome on each: an optional, a repeated and an attribute leaf of each
// datatype struct decided, past int64's range among them, and one leaf
// codec rejects, an absent required attribute and an absent required child,
// undecided.
var windowRows = []struct{ doc, codec string }{
	{windowOpen + `><opens>2000-01-01T00:00:00Z</opens><months>2000-01</months></window>`, ""},
	{windowOpen + ` since=" -99999999999999999999-01-01 "><opens>2000-12-31T24:00:00</opens><at>24:00:00-00:00</at><months>2000-01</months><months>-0001-12Z</months><days>0000-02-29</days><days>2000-01-01+14:00</days></window>`, ""},
	{windowOpen + `><opens>2000-01-01T00:00:00</opens><at>12:00:00.50</at><months>2000-01</months></window>`, ""},
	{windowOpen + ` since="2001-02-29"><opens>2000-01-01T00:00:00</opens><months>2000-01</months></window>`, "cvc-attribute"},
	{windowOpen + `><opens>2000-01-01T00:00:00</opens><at>25:00:00</at><months>2000-01</months></window>`, datatypeValid},
	{`<window xmlns="urn:temporals"><opens>2000-01-01T00:00:00</opens><months>2000-01</months></window>`, "cvc-complex-type"},
	{windowOpen + `><opens>2000-01-01T00:00:00</opens></window>`, "cvc-complex-content"},
}

// boundRow is a contentRow of an element whose type has a bound, an
// enumeration or an explicitTimezone required or prohibited, and a misreading of
// Datatypes' order, equality or explicitTimezone whose mutation of the fast
// file its outcome fails under, regression where it fails under none of the
// misreadings below.
type boundRow struct {
	contentRow
	guard string
}

// The misreadings boundRows, enumerationRows, stampRows, stampFacetRows and
// zoneRows guard against.
const (
	// absentAsZone reads an absent timezoneOffset as Z, or as the local time
	// the other value shows, ordering every pair by its timelines.
	absentAsZone = "absent offset read as Z or as local time"
	// openWindow takes the values incomparable with a bound to lie strictly
	// inside the 28-hour window, so a value 14 hours from it is ordered.
	openWindow = "incomparable strictly inside the window"
	// mismatchIncomparable takes every pair of which exactly one carries a
	// timezoneOffset to be incomparable.
	mismatchIncomparable = "any timezone mismatch incomparable"
	// truncatedYear reads a year through int64, truncating one past its
	// range.
	truncatedYear = "year truncated to int64"
	// int64Timeline computes timeOnTimeline in int64 seconds, which wrap.
	int64Timeline = "timeOnTimeline in int64"
	// localFields compares two timezoned values' local fields, not their
	// timelines.
	localFields = "compare local fields"
	// lexicalForms compares a value's normalized lexical with each member's
	// canonical form.
	lexicalForms = "compare lexical forms"
	// equalWithoutOk takes compareInstant's order 0 for equality whatever
	// its ok, so a value incomparable with a member equals it.
	equalWithoutOk = "order 0 without ok"
	// anyMemberItem holds a list equal to an enumeration where each of its
	// items equals some item of some member, not each member's item at its
	// position.
	anyMemberItem = "each item against any member's items"
	// noZoneStage drops the stage charging cvc-explicitTimezone-valid, so a
	// timezone-less dateTimeStamp reaches the narrowing's dereference of its
	// absent timezoneOffset, and a value of a date or time type its
	// explicitTimezone required or prohibited fails decodes.
	noZoneStage = "explicitTimezone stage dropped"
	// zeroAsAbsent reads a timezoneOffset of 0, Z, +00:00 or -00:00, as
	// absent, so explicitTimezone prohibited admits it.
	zeroAsAbsent = "offset 0 read as absent"
	// zoneHoisted runs a date or time type's explicitTimezone stage ahead of
	// every bound, charging a timezone-less value that fails a bound written
	// ahead of explicitTimezone in {facets} cvc-explicitTimezone-valid.
	zoneHoisted = "explicitTimezone stage ahead of every bound"
	// zoneSunk runs a date or time type's explicitTimezone stage after its
	// bound and enumeration stages, charging a timezone-less value the
	// bound's or the enumeration's rule where explicitTimezone required is
	// written ahead of them in {facets}.
	zoneSunk = "explicitTimezone stage after the bound and enumeration stages"
	// zoneFirst tests the lexical for a timezone ahead of the Emitter's
	// function, charging cvc-explicitTimezone-valid to a lexical outside
	// xs:dateTime's lexical space, under required one with no timezone and
	// under prohibited one with a timezone.
	zoneFirst = "explicitTimezone stage ahead of the function"
	// fieldMiscopied narrows xs:dateTime's value to xs:dateTimeStamp's
	// struct with one field dropped or taken from another.
	fieldMiscopied = "a field mis-copied in the narrowing"
	// zoneAfterFacets runs a dateTimeStamp's bound and enumeration stages
	// ahead of its explicitTimezone stage, charging a timezone-less value
	// the bound's or the enumeration's rule.
	zoneAfterFacets = "bound and enumeration stages ahead of the explicitTimezone stage"
	// patternAfterFunction runs a dateTimeStamp's pattern stages after the
	// Emitter's function, charging cvc-datatype-valid to a lexical outside
	// xs:dateTime's lexical space that its pattern rejects.
	patternAfterFunction = "pattern stages after the Emitter's function"
	// patternAfterZone runs a dateTimeStamp's pattern stages after its
	// explicitTimezone stage, charging cvc-explicitTimezone-valid to a
	// timezone-less lexical its pattern rejects.
	patternAfterZone = "pattern stages after the explicitTimezone stage"
	// regression guards against no misreading.
	regression = "regression"
)

// boundRows are issue #4604's guard rows and their neighbours,
// the bound of each noon element 2000-01-01T12:00:00Z and of each local one
// 2000-01-01T12:00:00, each with codec.Decode's outcome: a value incomparable
// with its bound, within 14 hours of it, the edge included, under each bound
// and in both polarities, rejected; a timezone-less value more than 14 hours
// from a timezoned bound that its order satisfies, accepted; dates whose
// years lie past int64's range, or whose timeline does, decided as codec
// decides them; and a value equal to its bound across the timezone divide,
// rejected by the exclusive bounds and accepted by the inclusive ones.
var boundRows = []boundRow{
	{contentRow{"noonMaxInclusive", "2000-01-01T11:00:00", "cvc-type: cvc-maxInclusive-valid"}, absentAsZone},
	{contentRow{"noonMaxExclusive", "2000-01-01T11:00:00", "cvc-type: cvc-maxExclusive-valid"}, absentAsZone},
	{contentRow{"noonMinInclusive", "2000-01-01T13:00:00", "cvc-type: cvc-minInclusive-valid"}, absentAsZone},
	{contentRow{"noonMinExclusive", "2000-01-01T13:00:00", "cvc-type: cvc-minExclusive-valid"}, absentAsZone},
	{contentRow{"localMaxInclusive", "2000-01-01T11:00:00Z", "cvc-type: cvc-maxInclusive-valid"}, absentAsZone},
	{contentRow{"localMaxExclusive", "2000-01-01T11:00:00Z", "cvc-type: cvc-maxExclusive-valid"}, absentAsZone},
	{contentRow{"localMinInclusive", "2000-01-01T13:00:00Z", "cvc-type: cvc-minInclusive-valid"}, absentAsZone},
	{contentRow{"localMinExclusive", "2000-01-01T13:00:00Z", "cvc-type: cvc-minExclusive-valid"}, absentAsZone},
	{contentRow{"noonMaxInclusive", "1999-12-31T22:00:00", "cvc-type: cvc-maxInclusive-valid"}, openWindow},
	{contentRow{"noonMaxExclusive", "1999-12-31T22:00:00", "cvc-type: cvc-maxExclusive-valid"}, openWindow},
	{contentRow{"noonMinInclusive", "2000-01-02T02:00:00", "cvc-type: cvc-minInclusive-valid"}, openWindow},
	{contentRow{"noonMinExclusive", "2000-01-02T02:00:00", "cvc-type: cvc-minExclusive-valid"}, openWindow},
	{contentRow{"noonMaxInclusive", "1999-12-31T21:59:59", ""}, mismatchIncomparable},
	{contentRow{"noonMinInclusive", "2000-01-02T02:00:01", ""}, mismatchIncomparable},
	{contentRow{"noonMaxInclusive", "1999-12-31T12:00:00", ""}, mismatchIncomparable},
	{contentRow{"noonMaxExclusive", "1999-12-31T12:00:00", ""}, mismatchIncomparable},
	{contentRow{"noonMinInclusive", "2000-01-02T12:00:00", ""}, mismatchIncomparable},
	{contentRow{"noonMinExclusive", "2000-01-02T12:00:00", ""}, mismatchIncomparable},
	{contentRow{"noonMaxInclusive", "2000-01-02T12:00:00", "cvc-type: cvc-maxInclusive-valid"}, regression},
	{contentRow{"noonMinInclusive", "1999-12-31T12:00:00", "cvc-type: cvc-minInclusive-valid"}, regression},
	{contentRow{"farPast", "-99999999999999999999-01-01", ""}, truncatedYear},
	{contentRow{"sinceMillennium", "18446744073709551617-01-01", ""}, truncatedYear},
	{contentRow{"sinceYearZero", "-18446744073709551615-01-01", "cvc-type: cvc-minInclusive-valid"}, truncatedYear},
	{contentRow{"untilMillennium", "1000000000000-01-01", "cvc-type: cvc-maxInclusive-valid"}, int64Timeline},
	{contentRow{"noonMinExclusive", "2000-01-01T07:00:00-05:00", "cvc-type: cvc-minExclusive-valid"}, regression},
	{contentRow{"noonMaxExclusive", "2000-01-01T07:00:00-05:00", "cvc-type: cvc-maxExclusive-valid"}, localFields},
	{contentRow{"noonMinInclusive", "2000-01-01T07:00:00-05:00", ""}, localFields},
	{contentRow{"noonMaxInclusive", "2000-01-01T07:00:00-05:00", ""}, regression},
	{contentRow{"office", "09:00:00", ""}, regression},
	{contentRow{"office", "08:59:59", "cvc-type: cvc-minInclusive-valid"}, regression},
	{contentRow{"office", "16:59:59", ""}, regression},
	{contentRow{"office", "17:00:00", "cvc-type: cvc-maxExclusive-valid"}, regression},
	{contentRow{"office", "15:59:59Z", "cvc-type: cvc-minInclusive-valid"}, absentAsZone},
	{contentRow{"office", "24:00:00", "cvc-type: cvc-minInclusive-valid"}, regression},
	{contentRow{"quarter", "2000-01", ""}, regression},
	{contentRow{"quarter", "1999-12", "cvc-type: cvc-minExclusive-valid"}, regression},
	{contentRow{"quarter", "2000-02", ""}, regression},
	{contentRow{"quarter", "2000-03", "cvc-type: cvc-maxInclusive-valid"}, regression},
	{contentRow{"century", "1901", ""}, regression},
	{contentRow{"century", "1900", "cvc-type: cvc-minInclusive-valid"}, regression},
	{contentRow{"century", "2001", "cvc-type: cvc-maxInclusive-valid"}, regression},
	{contentRow{"spring", "--03-20", ""}, mismatchIncomparable},
	{contentRow{"spring", "--06-21", "cvc-type: cvc-maxExclusive-valid"}, regression},
	{contentRow{"spring", "--06-20Z", ""}, mismatchIncomparable},
	{contentRow{"payday", "---28", ""}, regression},
	{contentRow{"payday", "---29", "cvc-type: cvc-maxInclusive-valid"}, regression},
	{contentRow{"winter", "--02", ""}, regression},
	{contentRow{"winter", "--03", "cvc-type: cvc-maxInclusive-valid"}, regression},
	{contentRow{"winter", "--02Z", "cvc-type: cvc-maxInclusive-valid"}, absentAsZone},
	{contentRow{"deadlines", "1900-01-01Z 2000-01-01", ""}, mismatchIncomparable},
	{contentRow{"deadlines", "2000-01-01 1899-12-31Z", "cvc-type: cvc-minInclusive-valid"}, regression},
	{contentRow{"deadlines", "1900-01-01", "cvc-type: cvc-minInclusive-valid"}, absentAsZone},
}

// enumerationRows are issue #4633's guard rows and their neighbours, each
// with codec.Decode's outcome: a value equal to a member it is not identical
// to, its offset differing, accepted; a timezone-less value against a
// timezoned member whose timeline it shares with the absent offset read as
// Z, and a timezoned value against such a timezone-less member, rejected, as
// is a value 14 hours from a member of the other zoning, which
// compareInstant answers order 0 with ok false; a list equal to a member
// only where each item equals the member's item at its position, so a
// member's items reordered, or repeated, are rejected; endOfDayFrag members
// and values, years past int64's range in a member and in a value, an
// enumeration beside a bound and beside a pattern, and a list whose item's
// pattern rejects the canonical form of a member's item, which the
// enumeration variable maps by the item's Emitter function, never by its
// pattern stage. A year truncated to int64 maps both sides of a comparison
// alike, so only a value whose year differs from a member's by 2^64,
// -81553255926290448383 against -99999999999999999999, guards against it.
var enumerationRows = []boundRow{
	{contentRow{"noonEnumeration", "2000-01-01T12:00:00Z", ""}, lexicalForms},
	{contentRow{"noonEnumeration", "2000-01-01T07:00:00-05:00", ""}, localFields},
	{contentRow{"noonEnumeration", "2000-01-01T13:00:00+01:00", ""}, regression},
	{contentRow{"noonEnumeration", "2000-01-02T00:00:00", ""}, regression},
	{contentRow{"noonEnumeration", "2000-01-01T24:00:00", ""}, lexicalForms},
	{contentRow{"noonEnumeration", "2000-01-02T00:00:00Z", "cvc-type: cvc-enumeration-valid"}, absentAsZone},
	{contentRow{"noonEnumeration", "2000-01-01T00:00:00Z", ""}, regression},
	{contentRow{"noonEnumeration", "2000-01-01T00:00:00+00:00", ""}, lexicalForms},
	{contentRow{"noonEnumeration", "-99999999999999999999-01-01T00:00:00", ""}, regression},
	{contentRow{"noonEnumeration", "-99999999999999999999-01-01T00:00:00Z", "cvc-type: cvc-enumeration-valid"}, absentAsZone},
	{contentRow{"noonEnumeration", "2000-01-01T12:00:01Z", "cvc-type: cvc-enumeration-valid"}, equalWithoutOk},
	{contentRow{"zuluNoon", "2000-01-01T12:00:00", "cvc-type: cvc-enumeration-valid"}, absentAsZone},
	{contentRow{"zuluNoon", "1999-12-31T22:00:00", "cvc-type: cvc-enumeration-valid"}, equalWithoutOk},
	{contentRow{"zuluNoon", "2000-01-02T02:00:00", "cvc-type: cvc-enumeration-valid"}, equalWithoutOk},
	{contentRow{"zuluNoon", "1999-12-31T21:59:59", "cvc-type: cvc-enumeration-valid"}, regression},
	{contentRow{"zuluNoon", "2000-01-01T15:00:00", "cvc-type: cvc-enumeration-valid"}, equalWithoutOk},
	{contentRow{"zuluNoon", "2000-01-01T11:00:00-01:00", ""}, localFields},
	{contentRow{"holiday", "2000-12-25", ""}, regression},
	{contentRow{"holiday", "2000-12-25Z", "cvc-type: cvc-enumeration-valid"}, absentAsZone},
	{contentRow{"holiday", "2001-01-01+14:00", ""}, regression},
	{contentRow{"holiday", "2000-12-31-10:00", ""}, localFields},
	{contentRow{"bell", "00:00:00", ""}, regression},
	{contentRow{"bell", "24:00:00", ""}, lexicalForms},
	{contentRow{"bell", "17:30:00Z", ""}, localFields},
	{contentRow{"bell", "12:30:00", "cvc-type: cvc-enumeration-valid"}, equalWithoutOk},
	{contentRow{"term", "2000-09", ""}, regression},
	{contentRow{"term", "2000-09Z", "cvc-type: cvc-enumeration-valid"}, absentAsZone},
	{contentRow{"term", "2000-10", "cvc-type: cvc-enumeration-valid"}, regression},
	{contentRow{"era", "-99999999999999999999", ""}, regression},
	{contentRow{"era", "18446744073709551617Z", ""}, int64Timeline},
	{contentRow{"era", "0001", "cvc-type: cvc-enumeration-valid"}, int64Timeline},
	{contentRow{"era", "-81553255926290448383", "cvc-type: cvc-enumeration-valid"}, truncatedYear},
	{contentRow{"era", "18446744073709551617", "cvc-type: cvc-enumeration-valid"}, absentAsZone},
	{contentRow{"era", "-100000000000000000000", "cvc-type: cvc-minInclusive-valid"}, regression},
	{contentRow{"birthday", "--02-29", ""}, regression},
	{contentRow{"birthday", "--03-01", "cvc-type: cvc-enumeration-valid"}, regression},
	{contentRow{"ides", "---15Z", ""}, regression},
	{contentRow{"ides", "---15+00:00", ""}, lexicalForms},
	{contentRow{"ides", "---15", "cvc-type: cvc-enumeration-valid"}, absentAsZone},
	{contentRow{"ides", "---15-00:00", ""}, lexicalForms},
	{contentRow{"harvest", " --10 ", ""}, regression},
	{contentRow{"harvest", "--11", "cvc-type: cvc-enumeration-valid"}, regression},
	{contentRow{"harvest", "--09Z", "cvc-type: cvc-pattern-valid"}, regression},
	{contentRow{"localNewYear", "2000-01-01", ""}, regression},
	{contentRow{"localNewYear", "2000-01-01Z", "cvc-type: cvc-enumeration-valid"}, absentAsZone},
	{contentRow{"meetings", "2000-01-01T12:00:00Z 2000-01-01T19:00:00-05:00", ""}, localFields},
	{contentRow{"meetings", "2000-01-01T12:00:00Z 2000-01-02T00:00:00", "cvc-type: cvc-enumeration-valid"}, absentAsZone},
	{contentRow{"meetings", "2000-01-02T00:00:00Z 2000-01-01T12:00:00Z", "cvc-type: cvc-enumeration-valid"}, anyMemberItem},
	{contentRow{"meetings", "2000-01-01T12:00:00Z 2000-01-01T12:00:00Z", "cvc-type: cvc-enumeration-valid"}, anyMemberItem},
	{contentRow{"meetings", "2000-01-01T12:00:00", "cvc-type: cvc-enumeration-valid"}, absentAsZone},
	{contentRow{"meetings", "1999-12-31T22:00:00", "cvc-type: cvc-enumeration-valid"}, equalWithoutOk},
	{contentRow{"meetings", "2000-01-01T13:00:00+01:00", ""}, localFields},
	{contentRow{"meetings", "", ""}, regression},
	{contentRow{"eras", "-99999999999999999999 2000", ""}, regression},
	{contentRow{"eras", "-81553255926290448383 2000", "cvc-type: cvc-enumeration-valid"}, truncatedYear},
	{contentRow{"eras", "-99999999999999999999 2000Z", "cvc-type: cvc-enumeration-valid"}, absentAsZone},
	{contentRow{"eras", "2000 -99999999999999999999", "cvc-type: cvc-enumeration-valid"}, anyMemberItem},
	{contentRow{"plainDays", "2000-01-01-00:00 2000-01-02", ""}, lexicalForms},
	{contentRow{"plainDays", "2000-01-01+00:00 2000-01-02", "cvc-type: cvc-pattern-valid"}, regression},
	{contentRow{"plainDays", "2000-01-02 2000-01-01-00:00", "cvc-type: cvc-enumeration-valid"}, anyMemberItem},
}

// stampRows are issue #4652's guard rows and their neighbours, each with
// codec.Decode's outcome, at stamp, of xs:dateTimeStamp, and at stamps, a
// list of it: a timezone-less value charged cvc-explicitTimezone-valid,
// endOfDayFrag among them, a value outside xs:dateTime's lexical space
// charged cvc-datatype-valid ahead of its missing timezone, and values of
// the offset -00:00, of white space to collapse, of endOfDayFrag carried
// into the next day and of seven distinct fields decided equal.
var stampRows = []boundRow{
	{contentRow{"stamp", "2000-01-01T00:00:00", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"stamp", "2000-13-01T00:00:00", datatypeValid}, zoneFirst},
	{contentRow{"stamp", "2000-01-01T24:00:00", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"stamp", "2000-01-01T00:00:00-00:00", ""}, fieldMiscopied},
	{contentRow{"stamp", " 2000-01-01T00:00:00+01:00 ", ""}, fieldMiscopied},
	{contentRow{"stamp", "1999-12-31T24:00:00Z", ""}, fieldMiscopied},
	{contentRow{"stamp", "2001-02-03T04:05:06.7-08:00", ""}, fieldMiscopied},
	{contentRow{"stamps", "2000-01-01T00:00:00Z 2000-01-01T00:00:00", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"stamps", "2000-13-01T00:00:00", datatypeValid}, zoneFirst},
	{contentRow{"stamps", "2000-01-01T24:00:00", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"stamps", " 1999-12-31T24:00:00Z  2000-01-01T00:00:00-00:00 ", ""}, fieldMiscopied},
}

// stampFacetRows are issue #4721's guard rows and their neighbours, each
// with codec.Decode's outcome, at elements of xs:dateTimeStamp restricted by
// a minInclusive, a minExclusive or a maxInclusive of 2000-01-01T00:00:00Z,
// by an enumeration of it, by the pattern .*Z or 1.*, and at shift, of
// stampShift, which carries a pattern, a minInclusive and an enumeration,
// and at shifts, a list of it: a timezone-less value charged
// cvc-explicitTimezone-valid ahead of a bound and an enumeration, this
// package's order, not the spec's; a value its pattern rejects charged
// cvc-pattern-valid ahead of the Emitter's function and of the timezone
// stage; a value on a bound's or a member's timeline at another offset
// compared on the timeline; and a member its bound rejects, a value equal
// to no member and one outside xs:dateTime's lexical space charged.
var stampFacetRows = []boundRow{
	{contentRow{"stampFrom", "2000-01-01T00:00:00", "cvc-type: cvc-explicitTimezone-valid"}, zoneAfterFacets},
	{contentRow{"stampNewYear", "2000-01-01T00:00:00", "cvc-type: cvc-explicitTimezone-valid"}, zoneAfterFacets},
	{contentRow{"stampOnes", "2000-13-01T00:00:00Z", "cvc-type: cvc-pattern-valid"}, patternAfterFunction},
	{contentRow{"stampZulu", "2000-01-01T00:00:00", "cvc-type: cvc-pattern-valid"}, patternAfterZone},
	{contentRow{"stampZulu", "2000-13-01T00:00:00Z", datatypeValid}, regression},
	{contentRow{"stampFrom", "2000-01-01T00:30:00+01:00", "cvc-type: cvc-minInclusive-valid"}, localFields},
	{contentRow{"stampAfter", "2000-01-01T01:00:00+01:00", "cvc-type: cvc-minExclusive-valid"}, localFields},
	{contentRow{"stampNewYear", "2000-01-01T01:00:00+01:00", ""}, localFields},
	{contentRow{"stampUntil", "1999-12-31T23:30:00-01:00", "cvc-type: cvc-maxInclusive-valid"}, localFields},
	{contentRow{"shift", "2000-01-01T00:00:00Z", ""}, regression},
	{contentRow{"shift", " 2000-06-01T10:00:00Z ", ""}, localFields},
	{contentRow{"shift", "1999-01-01T00:00:00Z", "cvc-type: cvc-minInclusive-valid"}, regression},
	{contentRow{"shift", "2000-01-02T00:00:00Z", "cvc-type: cvc-enumeration-valid"}, regression},
	{contentRow{"shift", "2000-01-01T00:00:00", "cvc-type: cvc-explicitTimezone-valid"}, zoneAfterFacets},
	{contentRow{"shift", "-2000-01-01T00:00:00Z", "cvc-type: cvc-pattern-valid"}, regression},
	{contentRow{"shift", "-2000-13-01T00:00:00Z", "cvc-type: cvc-pattern-valid"}, patternAfterFunction},
	{contentRow{"shift", "-2000-01-01T00:00:00", "cvc-type: cvc-pattern-valid"}, patternAfterZone},
	{contentRow{"shift", "2000-13-01T00:00:00Z", datatypeValid}, regression},
	{contentRow{"shifts", "2000-01-01T00:00:00Z 2000-06-01T12:00:00+02:00", ""}, regression},
	{contentRow{"shifts", "2000-01-01T00:00:00Z 1999-01-01T00:00:00Z", "cvc-type: cvc-minInclusive-valid"}, regression},
	{contentRow{"shifts", "2000-01-01T01:00:00+01:00 2000-01-01T00:00:00", "cvc-type: cvc-explicitTimezone-valid"}, zoneAfterFacets},
	{contentRow{"shifts", "-2000-01-01T00:00:00Z", "cvc-type: cvc-pattern-valid"}, regression},
	{contentRow{"shifts", "2000-01-01T00:00:00Z -2000-13-01T00:00:00Z", "cvc-type: cvc-pattern-valid"}, patternAfterFunction},
	{contentRow{"shifts", "-2000-01-01T00:00:00", "cvc-type: cvc-pattern-valid"}, patternAfterZone},
}

// zoneRows are issue #4722's guard rows and their neighbours, each with
// codec.Decode's outcome: at the elements of an explicitTimezone required
// and prohibited over xs:dateTime, as a root and a list, and over each other
// date or time datatype, a zoned and a timezone-less value, a zoned one under
// prohibited at the offset 0 in each spelling among them, decided or charged
// cvc-explicitTimezone-valid, and a value outside xs:dateTime's lexical
// space charged cvc-datatype-valid; at zoneEnumeration, zone401's type, and
// zoneThenBound, whose explicitTimezone required precedes an enumeration and
// a bound in {facets}, a timezone-less value charged
// cvc-explicitTimezone-valid; at boundThenZone, whose bound precedes it, one
// charged the bound's rule; and at zoneBetween, whose explicitTimezone
// prohibited lies between a bound and an enumeration, a value charged each
// stage's rule in {facets} order.
var zoneRows = []boundRow{
	{contentRow{"zoneRequiredDateTime", "2000-01-01T00:00:00", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"zoneRequiredDateTime", "2000-01-01T00:00:00Z", ""}, regression},
	{contentRow{"zoneRequiredDateTime", " 2000-01-01T00:00:00+14:00 ", ""}, regression},
	{contentRow{"zoneRequiredDateTime", "2000-13-01T00:00:00", datatypeValid}, zoneFirst},
	{contentRow{"zoneProhibitedDateTime", "2000-01-01T00:00:00Z", "cvc-type: cvc-explicitTimezone-valid"}, zeroAsAbsent},
	{contentRow{"zoneProhibitedDateTime", "2000-01-01T00:00:00+00:00", "cvc-type: cvc-explicitTimezone-valid"}, zeroAsAbsent},
	{contentRow{"zoneProhibitedDateTime", "2000-01-01T00:00:00-00:00", "cvc-type: cvc-explicitTimezone-valid"}, zeroAsAbsent},
	{contentRow{"zoneProhibitedDateTime", "2000-01-01T00:00:00+01:00", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"zoneProhibitedDateTime", "2000-01-01T00:00:00", ""}, regression},
	{contentRow{"zoneProhibitedDateTime", "2000-13-01T00:00:00Z", datatypeValid}, zoneFirst},
	{contentRow{"zoneRequiredDateTimes", "2000-01-01T00:00:00Z 2000-01-01T00:00:00", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"zoneRequiredDateTimes", "2000-01-01T00:00:00Z 2000-01-01T00:00:00-05:00", ""}, regression},
	{contentRow{"zoneProhibitedDateTimes", "2000-01-01T00:00:00 2000-01-01T00:00:00Z", "cvc-type: cvc-explicitTimezone-valid"}, zeroAsAbsent},
	{contentRow{"zoneProhibitedDateTimes", "2000-01-01T00:00:00 2000-01-02T00:00:00", ""}, regression},
	{contentRow{"zoneRequiredTime", "12:00:00", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"zoneRequiredTime", "12:00:00Z", ""}, regression},
	{contentRow{"zoneProhibitedTime", "12:00:00Z", "cvc-type: cvc-explicitTimezone-valid"}, zeroAsAbsent},
	{contentRow{"zoneProhibitedTime", "12:00:00", ""}, regression},
	{contentRow{"zoneRequiredDate", "2000-01-01", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"zoneRequiredDate", "2000-01-01-05:00", ""}, regression},
	{contentRow{"zoneProhibitedDate", "2000-01-01Z", "cvc-type: cvc-explicitTimezone-valid"}, zeroAsAbsent},
	{contentRow{"zoneProhibitedDate", "2000-01-01", ""}, regression},
	{contentRow{"zoneRequiredGYearMonth", "2000-01", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"zoneRequiredGYearMonth", "2000-01+01:00", ""}, regression},
	{contentRow{"zoneProhibitedGYearMonth", "2000-01+01:00", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"zoneProhibitedGYearMonth", "2000-01", ""}, regression},
	{contentRow{"zoneRequiredGYear", "2000", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"zoneRequiredGYear", "2000Z", ""}, regression},
	{contentRow{"zoneProhibitedGYear", "2000+00:00", "cvc-type: cvc-explicitTimezone-valid"}, zeroAsAbsent},
	{contentRow{"zoneProhibitedGYear", "2000", ""}, regression},
	{contentRow{"zoneRequiredGMonthDay", "--01-01", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"zoneRequiredGMonthDay", "--01-01-05:00", ""}, regression},
	{contentRow{"zoneProhibitedGMonthDay", "--01-01-05:00", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"zoneProhibitedGMonthDay", "--01-01", ""}, regression},
	{contentRow{"zoneRequiredGDay", "---01", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"zoneRequiredGDay", "---01Z", ""}, regression},
	{contentRow{"zoneProhibitedGDay", "---01Z", "cvc-type: cvc-explicitTimezone-valid"}, zeroAsAbsent},
	{contentRow{"zoneProhibitedGDay", "---01", ""}, regression},
	{contentRow{"zoneRequiredGMonth", "--01", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"zoneRequiredGMonth", "--01Z", ""}, regression},
	{contentRow{"zoneProhibitedGMonth", "--01-00:00", "cvc-type: cvc-explicitTimezone-valid"}, zeroAsAbsent},
	{contentRow{"zoneProhibitedGMonth", "--01", ""}, regression},
	{contentRow{"zoneEnumeration", "0000-09-21T00:00:00", "cvc-type: cvc-explicitTimezone-valid"}, zoneSunk},
	{contentRow{"zoneEnumeration", "0000-09-20T00:00:00", "cvc-type: cvc-explicitTimezone-valid"}, regression},
	{contentRow{"zoneEnumeration", "0000-09-21T00:00:00Z", "cvc-type: cvc-enumeration-valid"}, regression},
	{contentRow{"zoneEnumeration", "0000-09-20T14:00:00+02:00", ""}, regression},
	{contentRow{"zoneThenBound", "1999-01-01T00:00:00", "cvc-type: cvc-explicitTimezone-valid"}, zoneSunk},
	{contentRow{"zoneThenBound", "1999-01-01T00:00:00Z", "cvc-type: cvc-minInclusive-valid"}, regression},
	{contentRow{"boundThenZone", "1999-01-01T00:00:00", "cvc-type: cvc-minInclusive-valid"}, zoneHoisted},
	{contentRow{"boundThenZone", "2000-01-02T00:00:00", "cvc-type: cvc-minInclusive-valid"}, zoneHoisted},
	{contentRow{"boundThenZone", "2000-01-03T00:00:00", "cvc-type: cvc-explicitTimezone-valid"}, noZoneStage},
	{contentRow{"boundThenZone", "2000-01-02T00:00:00Z", ""}, regression},
	{contentRow{"zoneBetween", "1999-01-01T00:00:00Z", "cvc-type: cvc-minInclusive-valid"}, zoneHoisted},
	{contentRow{"zoneBetween", "2001-01-01T00:00:00Z", "cvc-type: cvc-explicitTimezone-valid"}, zoneSunk},
	{contentRow{"zoneBetween", "2000-03-01T00:00:00", "cvc-type: cvc-enumeration-valid"}, regression},
	{contentRow{"zoneBetween", "2000-06-01T00:00:00", ""}, regression},
}

// appointmentOpen opens appointment's document element in no prefix.
const appointmentOpen = `<appointment xmlns="urn:temporals"`

// appointmentRows are appointment's documents, as codecOutcome names
// codec.Decode's outcome on each: its child and attribute leaves, a zoned
// one under required and a timezone-less one under prohibited, decided, and
// each leaf its explicitTimezone fails, at the offset 0 under prohibited,
// charged.
var appointmentRows = []struct{ doc, codec string }{
	{appointmentOpen + ` opens="2000-01-01T00:00:00Z" closes=" 2000-01-01T12:00:00 "><from>2000-01-01T00:00:00-00:00</from><until>2000-01-02T00:00:00</until></appointment>`, ""},
	{appointmentOpen + `><from>2000-01-01T00:00:00+01:00</from><until>2000-01-02T00:00:00</until></appointment>`, ""},
	{appointmentOpen + `><from>2000-01-01T00:00:00</from><until>2000-01-02T00:00:00</until></appointment>`, "cvc-type: cvc-explicitTimezone-valid"},
	{appointmentOpen + `><from>2000-01-01T00:00:00Z</from><until>2000-01-02T00:00:00Z</until></appointment>`, "cvc-type: cvc-explicitTimezone-valid"},
	{appointmentOpen + ` opens="2000-01-01T00:00:00"><from>2000-01-01T00:00:00Z</from><until>2000-01-02T00:00:00</until></appointment>`, "cvc-attribute"},
	{appointmentOpen + ` closes="2000-01-01T00:00:00+00:00"><from>2000-01-01T00:00:00Z</from><until>2000-01-02T00:00:00</until></appointment>`, "cvc-attribute"},
}

// stampedOpen opens stamped's document element in no prefix.
const stampedOpen = `<stamped xmlns="urn:temporals"`

// stampedRows are stamped's documents, as codecOutcome names codec.Decode's
// outcome on each: its child and attribute leaves zoned, endOfDayFrag
// carried among them, decided, and a timezone-less leaf, endOfDayFrag among
// them, and one outside xs:dateTime's lexical space, charged.
var stampedRows = []struct{ doc, codec string }{
	{stampedOpen + ` since="1999-12-31T24:00:00Z"><at>2000-01-01T00:00:00-00:00</at></stamped>`, ""},
	{stampedOpen + `><at> 2000-01-01T00:00:00+01:00 </at></stamped>`, ""},
	{stampedOpen + `><at>2000-01-01T00:00:00</at></stamped>`, "cvc-type: cvc-explicitTimezone-valid"},
	{stampedOpen + `><at>2000-01-01T24:00:00</at></stamped>`, "cvc-type: cvc-explicitTimezone-valid"},
	{stampedOpen + `><at>2000-13-01T00:00:00</at></stamped>`, datatypeValid},
	{stampedOpen + ` since="2000-01-01T00:00:00"><at>2000-01-01T00:00:00Z</at></stamped>`, "cvc-attribute"},
	{stampedOpen + ` since="2000-01-01T24:00:00"><at>2000-01-01T00:00:00Z</at></stamped>`, "cvc-attribute"},
	{stampedOpen + ` since="2000-13-01T00:00:00Z"><at>2000-01-01T00:00:00Z</at></stamped>`, "cvc-attribute"},
}

// rotaOpen opens rota's document element in no prefix.
const rotaOpen = `<rota xmlns="urn:temporals"`

// rotaRows are rota's documents, as codecOutcome names codec.Decode's outcome
// on each: its child and attribute leaves equal to members, at another
// offset among them, decided, and a child leaf its pattern, its bound, its
// enumeration or its explicitTimezone rejects, and an attribute leaf its
// enumeration rejects, charged.
var rotaRows = []struct{ doc, codec string }{
	{rotaOpen + ` end="2000-06-01T10:00:00Z"><start>2000-01-01T01:00:00+01:00</start></rota>`, ""},
	{rotaOpen + `><start> 2000-01-01T00:00:00Z </start></rota>`, ""},
	{rotaOpen + `><start>2000-01-02T00:00:00Z</start></rota>`, "cvc-type: cvc-enumeration-valid"},
	{rotaOpen + `><start>1999-01-01T00:00:00Z</start></rota>`, "cvc-type: cvc-minInclusive-valid"},
	{rotaOpen + `><start>2000-01-01T00:00:00</start></rota>`, "cvc-type: cvc-explicitTimezone-valid"},
	{rotaOpen + `><start>-2000-01-01T00:00:00Z</start></rota>`, "cvc-type: cvc-pattern-valid"},
	{rotaOpen + ` end="2000-01-02T00:00:00Z"><start>2000-01-01T00:00:00Z</start></rota>`, "cvc-attribute"},
}

// agendaOpen opens agenda's document element in no prefix.
const agendaOpen = `<agenda xmlns="urn:temporals"`

// agendaRows are agenda's documents, as codecOutcome names codec.Decode's
// outcome on each: its child and attribute leaves equal to their members, by
// a different offset among them, decided, and each leaf equal to no member,
// a timezone-less value against a timezoned member and a timezoned one
// against a timezone-less member among them, charged.
var agendaRows = []struct{ doc, codec string }{
	{agendaOpen + ` day="---01"><when>09:00:00Z</when></agenda>`, ""},
	{agendaOpen + `><when>10:00:00+01:00</when></agenda>`, ""},
	{agendaOpen + `><when>09:00:00</when></agenda>`, "cvc-type: cvc-enumeration-valid"},
	{agendaOpen + ` day="---01Z"><when>09:00:00Z</when></agenda>`, "cvc-attribute"},
	{agendaOpen + ` day="---02"><when>09:00:00Z</when></agenda>`, "cvc-attribute"},
}

// scheduleOpen opens schedule's document element in no prefix.
const scheduleOpen = `<schedule xmlns="urn:temporals"`

// scheduleRows are schedule's documents, as codecOutcome names codec.Decode's
// outcome on each: its attribute and child leaves within their bounds
// decided, and an attribute or a child that fails its bound, or is
// incomparable with it, charged.
var scheduleRows = []struct{ doc, codec string }{
	{scheduleOpen + ` opens="2000-01-01T13:00:00Z"><due>1950-01-01</due><due>1900-01-01Z</due></schedule>`, ""},
	{scheduleOpen + `><due> 2000-01-01Z </due></schedule>`, ""},
	{scheduleOpen + ` opens="2000-01-01T12:00:00Z"><due>1950-01-01</due></schedule>`, "cvc-attribute"},
	{scheduleOpen + ` opens="2000-01-01T13:00:00"><due>1950-01-01</due></schedule>`, "cvc-attribute"},
	{scheduleOpen + `><due>1899-12-31Z</due></schedule>`, "cvc-type: cvc-minInclusive-valid"},
	{scheduleOpen + `><due>1900-01-01</due></schedule>`, "cvc-type: cvc-minInclusive-valid"},
}

// TestDecode holds each contentRow's, boundRow's, enumerationRow's,
// stampRow's, stampFacetRow's and zoneRow's element's DecodeN and decodeN, and
// window's DecodeWindow on windowRows, schedule's DecodeSchedule on
// scheduleRows, agenda's DecodeAgenda on agendaRows, stamped's DecodeStamped
// on stampedRows, rota's DecodeRota on rotaRows and appointment's
// DecodeAppointment on appointmentRows, to codec.Decode[N] on strict's backend:
// codec.Decode's outcome on each document is the row's, a document codec
// decodes is decided and one it does not is undecided, and decodeN answers
// each lexical as codec.Decode answers its document, a value
// reflect.DeepEqual to codec's or an error of the rule codec's cvc-type
// violation is caused by.
func TestDecode(t *testing.T) {
	schema := parseSchema(t)
	check := func(el element, doc []byte, want string) {
		t.Helper()
		if got := el.outcome(schema, doc); got != want {
			t.Errorf("%s %q: codec.Decode's outcome is %q, the row says %q", el.local, doc, got, want)
		}
		if decided := el.check(t, schema, doc); decided != (want == "") {
			t.Errorf("%s %q: Decode decides it %v, codec's outcome is %q", el.local, doc, decided, want)
		}
	}
	for _, row := range contentRows {
		el := elementNamed(t, row.local)
		check(el, document(t, row.local, row.lexical), row.codec)
		disagreements(t, schema, el, row.lexical)
	}
	for _, row := range slices.Concat(boundRows, enumerationRows, stampRows, stampFacetRows, zoneRows) {
		el := elementNamed(t, row.local)
		check(el, document(t, row.local, row.lexical), row.codec)
		disagreements(t, schema, el, row.lexical)
	}
	for _, row := range windowRows {
		check(window, []byte(row.doc), row.codec)
	}
	for _, row := range scheduleRows {
		check(schedule, []byte(row.doc), row.codec)
	}
	for _, row := range agendaRows {
		check(agenda, []byte(row.doc), row.codec)
	}
	for _, row := range stampedRows {
		check(stamped, []byte(row.doc), row.codec)
	}
	for _, row := range rotaRows {
		check(rota, []byte(row.doc), row.codec)
	}
	for _, row := range appointmentRows {
		check(appointment, []byte(row.doc), row.codec)
	}
}

// TestInstant holds the fast file's instant, timeOnTimeline (Datatypes
// §E.3.4), to package time's Unix seconds, both in the proleptic Gregorian
// calendar with a year 0: for every day from -0801-01-01 through 0801-12-31,
// and of each year from 1599 through 2401, at 00:00:00 and at
// 23:59:59.5+14:00; and with each property absent in turn, filled from
// 1972-12-31T00:00:00, an absent day the last of its (year, month), of each
// month of each year from -0401 through 0401, of each year of these ranges, of
// each month of 1972 and of each of its days of December.
func TestInstant(t *testing.T) {
	half := big.NewRat(1, 2)
	want := func(at time.Time) *big.Rat {
		return new(big.Rat).SetInt64(at.Unix())
	}
	check := func(got, want *big.Rat, what string) {
		t.Helper()
		if got.Cmp(want) != 0 {
			t.Fatalf("instant(%s) = %s, want %s", what, got.RatString(), want.RatString())
		}
	}
	days := func(from, through int, each func(time.Time)) {
		for at := time.Date(from, 1, 1, 0, 0, 0, 0, time.UTC); at.Year() <= through; at = at.AddDate(0, 0, 1) {
			each(at)
		}
	}
	whole := func(at time.Time) {
		y := big.NewInt(int64(at.Year()))
		m, d := uint8(at.Month()), uint8(at.Day())
		check(instant(y, &m, &d, nil, nil, nil, nil), want(at), at.Format("2006-01-02"))
		h, mi := uint8(23), uint8(59)
		offset := int16(14 * 60)
		got := instant(y, &m, &d, &h, &mi, new(big.Rat).Add(big.NewRat(59, 1), half), &offset)
		check(got, new(big.Rat).Add(want(at.Add(23*time.Hour+59*time.Minute+59*time.Second-14*time.Hour)), half), at.Format("2006-01-02")+"T23:59:59.5+14:00")
	}
	days(-801, 801, whole)
	days(1599, 2401, whole)
	for year := -401; year <= 401; year++ {
		y := big.NewInt(int64(year))
		for month := uint8(1); month <= 12; month++ {
			last := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC)
			check(instant(y, &month, nil, nil, nil, nil, nil), want(last), fmt.Sprintf("%d-%02d", year, month))
		}
		check(instant(y, nil, nil, nil, nil, nil, nil), want(time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)), fmt.Sprint(year))
	}
	for month := uint8(1); month <= 12; month++ {
		check(instant(nil, &month, nil, nil, nil, nil, nil), want(time.Date(1972, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC)), fmt.Sprintf("--%02d", month))
	}
	for day := uint8(1); day <= 31; day++ {
		check(instant(nil, nil, &day, nil, nil, nil, nil), want(time.Date(1972, 12, int(day), 0, 0, 0, 0, time.UTC)), fmt.Sprintf("---%02d", day))
	}
	check(instant(nil, nil, nil, nil, nil, nil, nil), want(time.Date(1972, 12, 31, 0, 0, 0, 0, time.UTC)), "no property")
}

// TestParseDateLeapDay is the leaf row of xs:date's Emitter function alone:
// parseDate2, the function strict's Emitter wrote for xs:date's unnamed
// struct, rejects 2001-02-29, whose year is no leap year
// (con-date-dayValue), with cvc-datatype-valid, and decodes 2000-02-29.
func TestParseDateLeapDay(t *testing.T) {
	_, err := parseDate2([]byte("2001-02-29"))
	if rule, ok := xsderr.RuleOf(err); !ok || rule != "cvc-datatype-valid" {
		t.Errorf("parseDate2(2001-02-29) = %v, want a rejection of cvc-datatype-valid", err)
	}
	v, err := parseDate2([]byte("2000-02-29"))
	if err != nil || v.Year.Int64() != 2000 || v.Month != 2 || v.Day != 29 || v.TimezoneOffset != nil {
		t.Errorf("parseDate2(2000-02-29) = (%+v, %v), want 2000, 2, 29 and no offset", v, err)
	}
}

// TestZoneStageMessage pins the message of each polarity of the
// explicitTimezone stage, which TestDecode's rows, comparing rules, leave
// unread: zoneRequiredDateTime's decodeN on a timezone-less value names
// clause 1, and zoneProhibitedDateTime's on a zoned one clause 2, each an
// *xsderr.Error of cvc-explicitTimezone-valid whose Msg quotes the
// normalized lexical first.
func TestZoneStageMessage(t *testing.T) {
	for _, tc := range []struct {
		decode  func([]byte) (any, error)
		lexical string
		want    string
	}{
		{func(b []byte) (any, error) { return decodeZoneRequiredDateTime(b) }, " 2000-01-01T00:00:00 ", `"2000-01-01T00:00:00" has no timezoneOffset, but cvc-explicitTimezone-valid clause 1 requires one, its type's explicitTimezone being required`},
		{func(b []byte) (any, error) { return decodeZoneProhibitedDateTime(b) }, "2000-01-01T00:00:00Z", `"2000-01-01T00:00:00Z" has a timezoneOffset, but cvc-explicitTimezone-valid clause 2 requires none, its type's explicitTimezone being prohibited`},
	} {
		_, err := tc.decode([]byte(tc.lexical))
		var xe *xsderr.Error
		if !errors.As(err, &xe) || xe.Rule != "cvc-explicitTimezone-valid" || xe.Msg != tc.want {
			t.Errorf("decode(%q) = %v, want an *xsderr.Error of cvc-explicitTimezone-valid whose Msg is %s", tc.lexical, err, tc.want)
		}
	}
}

// disagreements fails, and counts one, where el's decodeN and codec.Decode
// on lexical's document disagree: a value disagreement where one accepts it
// and the other does not or both do with values reflect.DeepEqual tells
// apart, and a rule disagreement where both reject it under different rules.
func disagreements(t testing.TB, schema *xsd.Schema, el element, lexical string) int {
	t.Helper()
	got, outcome := el.decode(lexical)
	want, wantOutcome := el.decoded(schema, document(t, el.local, lexical))
	if outcome != wantOutcome || !reflect.DeepEqual(got, want) {
		t.Errorf("%s %q: decode answers (%#v, %q), codec.Decode (%#v, %q)", el.local, lexical, got, outcome, want, wantOutcome)
		return 1
	}
	return 0
}

// seeds are the lexicals TestDifferential holds every element's decodeN to
// codec.Decode on: each grammar's fragments at and past their bounds, years of
// four, five and more digits, signed and zero, a leading zero past four, each
// month's last day and the day after in leap and common years, endOfDayFrag
// in every spelling, seconds with and without fractional digits, each
// timezoneFrag bound, white space and stray bytes, and values at, beside and
// 14 hours from the bounded elements' bounds, with and without a
// timezoneOffset, dates past int64's range, and the enumerated elements'
// members, each zoned and not, and lists of them in and out of order.
var seeds = []string{
	"", " ", "Z", "-", "--", "---", "T", ":", ".", "+",
	"2000", "-2000", "0000", "-0000", "0999", "12345", "-12345", "01234", "200", "99999999999999999999", "-99999999999999999999",
	"2000-01", "2000-1", "2000-00", "2000-12", "2000-13", "-0001-12Z", "2000-01+14:00",
	"2000-01-01", "2000-01-31", "2000-02-29", "2001-02-29", "1900-02-29", "2400-02-29", "-0004-02-29", "-0100-02-29",
	"2000-04-30", "2000-04-31", "2000-12-31", "2000-12-32", "2000-01-00", "2000-01-1", "20000-01-01", "-99999999999999999996-02-29",
	"2000-01-01Z", "2000-01-01+00:00", "2000-01-01-00:00", "2000-01-01+14:00", "2000-01-01-14:00", "2000-01-01+14:01", "2000-01-01+13:59",
	"2000-01-01+15:00", "2000-01-01+1:00", "2000-01-01+01:60", "2000-01-01z", "2000-01-01ZZ", "2000-01-01 Z",
	"00:00:00", "23:59:59", "24:00:00", "24:00:00.0", "24:00:00.000Z", "24:00:00.1", "24:00:01", "24:01:00", "25:00:00",
	"12:60:00", "12:00:60", "12:00:00.", "12:00:00.0", "12:00:00.5", "12:00:00.50", "12:00:00.000000000000000000001", "1:00:00",
	"12:00:00-05:00", "12:00", "120000",
	"2000-01-01T00:00:00", "2000-01-01T24:00:00", "2000-12-31T24:00:00", "1999-12-31T24:00:00Z", "-0001-12-31T24:00:00",
	"2000-02-28T24:00:00", "2000-02-29T24:00:00", "2001-02-28T24:00:00", "2000-04-30T24:00:00-00:00", "2000-01-01T00:00:05.500",
	"2000-01-01T23:59:59.999+14:00", "2000-01-01t00:00:00", "2000-01-01T00:00", "2000-01-01T00:00:00.Z",
	"--01", "--12", "--13", "--00", "--1", "--01Z", "--01-01", "--02-29", "--02-30", "--04-31", "--12-31-14:00", "--12--",
	"---01", "---31", "---32", "---00", "---1", "---15+05:30",
	"\u00a02000", "2000\u00a0", "２０００",
	"2000-01-01T12:00:00", "2000-01-01T12:00:00Z", "2000-01-01T12:00:00+14:00", "2000-01-01T12:00:00-14:00", "2000-01-01T02:00:00+00:00",
	"1999-12-31T22:00:00", "1999-12-31T21:59:59.999", "2000-01-02T02:00:00", "2000-01-02T02:00:00.001", "2000-01-01T07:00:00-05:00",
	"09:00:00", "08:59:59.9", "16:00:00Z", "17:00:00+01:00", "1999-12", "2000-02", "2000-02-29Z", "1901", "1900Z", "2001",
	"--03-20", "--06-21Z", "--06-20+14:00", "---28", "---29", "--02Z", "1900-01-01Z", "1899-12-31+14:00",
	"-9000000000000000000-01-01", "-9000000000000000001-12-31Z", "18446744073709551617-01-01", "-18446744073709551615-01-01", "1000000000000-01-01",
	"2000-01-01T13:00:00+01:00", "2000-01-02T00:00:00", "2000-01-02T00:00:00Z", "2000-01-01T00:00:00Z", "1999-12-31T24:00:00Z",
	"2000-12-25", "2000-12-25Z", "2001-01-01+14:00", "12:30:00-05:00", "17:30:00Z", "2000-09", "2000-09Z", "18446744073709551617Z",
	"---15Z", "---15", "--09", "--10", "--10Z", "2000-01-01T12:00:00Z 2000-01-02T00:00:00Z", "2000-01-02T00:00:00Z 2000-01-01T12:00:00Z",
	"-99999999999999999999 2000", "2000-01-01-00:00 2000-01-02", "2000-01-01Z 2000-01-02",
	"2000-01-01T00:30:00+01:00", "2000-01-01T01:00:00+01:00", "1999-12-31T23:30:00-01:00", "2000-06-01T12:00:00+02:00", "2000-06-01T10:00:00Z",
	"1999-01-01T00:00:00Z", "-2000-01-01T00:00:00Z", "2000-13-01T00:00:00Z",
}

// TestDifferential holds each element's decodeN to codec.Decode[N] on
// strict's backend over seeds: 0 disagreements.
func TestDifferential(t *testing.T) {
	schema := parseSchema(t)
	n := 0
	for _, el := range elements {
		for _, lexical := range seeds {
			n += disagreements(t, schema, el, lexical)
		}
	}
	t.Logf("%d seeds on %d elements: %d disagreements", len(seeds), len(elements), n)
}

// FuzzDifferential runs TestDifferential's comparison on fuzzed lexicals from
// seeds, contentRows', boundRows', enumerationRows', stampRows', stampFacetRows' and
// zoneRows', skipping one whose document codec.Decode does not assess (no XML character,
// or not UTF-8).
func FuzzDifferential(f *testing.F) {
	for _, lexical := range seeds {
		f.Add(lexical)
	}
	for _, row := range contentRows {
		f.Add(row.lexical)
	}
	for _, row := range slices.Concat(boundRows, enumerationRows, stampRows, stampFacetRows, zoneRows) {
		f.Add(row.lexical)
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, lexical string) {
		if _, err := codec.Decode[Date2](schema, strict.New(), document(t, "date", lexical)); err != nil && codec.ViolationsOf(err) == nil {
			t.Skip("codec.Decode does not assess the document")
		}
		for _, el := range elements {
			disagreements(t, schema, el, lexical)
		}
	})
}

// FuzzDecode runs window's, schedule's, agenda's, stamped's, rota's and
// appointment's checkEntry, and each element's, on fuzzed documents from
// windowRows', scheduleRows', agendaRows', stampedRows', rotaRows',
// appointmentRows', contentRows', boundRows', enumerationRows', stampRows',
// stampFacetRows' and zoneRows'.
func FuzzDecode(f *testing.F) {
	for _, row := range windowRows {
		f.Add([]byte(row.doc))
	}
	for _, row := range slices.Concat(scheduleRows, agendaRows, stampedRows, rotaRows, appointmentRows) {
		f.Add([]byte(row.doc))
	}
	for _, row := range contentRows {
		f.Add(document(f, row.local, row.lexical))
	}
	for _, row := range slices.Concat(boundRows, enumerationRows, stampRows, stampFacetRows, zoneRows) {
		f.Add(document(f, row.local, row.lexical))
	}
	schema := parseSchema(f)
	f.Fuzz(func(t *testing.T, doc []byte) {
		for _, el := range append(slices.Clone(elements), window, schedule, agenda, stamped, rota, appointment) {
			el.check(t, schema, doc)
		}
	})
}
