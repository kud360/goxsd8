package strict_test

import (
	"math/big"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// The Go types of the date and time properties package codec's conversion
// gives (codec/temporal.go).
var (
	yearType   = reflect.TypeFor[big.Int]()
	byteType   = reflect.TypeFor[uint8]()
	secondType = reflect.TypeFor[big.Rat]()
	offsetType = reflect.TypeFor[*int16]()
)

// structOf is the unnamed struct of the fields named names, of types types,
// in order.
func structOf(names []string, types ...reflect.Type) reflect.Type {
	fields := make([]reflect.StructField, len(names))
	for i, name := range names {
		fields[i] = reflect.StructField{Name: name, Type: types[i]}
	}
	return reflect.StructOf(fields)
}

// temporalTargets are the eight date and time datatypes whose Mappings carry
// strict's temporal Emitter, each with the one target it answers for: the
// unnamed struct of the properties its lexical shows (§D.2.1), each of the Go
// type codec's conversion gives.
var temporalTargets = []struct {
	local  string
	target reflect.Type
}{
	{"dateTime", structOf([]string{"Year", "Month", "Day", "Hour", "Minute", "Second", "TimezoneOffset"}, yearType, byteType, byteType, byteType, byteType, secondType, offsetType)},
	{"time", structOf([]string{"Hour", "Minute", "Second", "TimezoneOffset"}, byteType, byteType, secondType, offsetType)},
	{"date", structOf([]string{"Year", "Month", "Day", "TimezoneOffset"}, yearType, byteType, byteType, offsetType)},
	{"gYearMonth", structOf([]string{"Year", "Month", "TimezoneOffset"}, yearType, byteType, offsetType)},
	{"gYear", structOf([]string{"Year", "TimezoneOffset"}, yearType, offsetType)},
	{"gMonthDay", structOf([]string{"Month", "Day", "TimezoneOffset"}, byteType, byteType, offsetType)},
	{"gDay", structOf([]string{"Day", "TimezoneOffset"}, byteType, offsetType)},
	{"gMonth", structOf([]string{"Month", "TimezoneOffset"}, byteType, offsetType)},
}

// TestTemporalEmitTargets pins the temporal Emitter's doc: each of the eight
// Mappings' Emit answers ok for its own target alone, a function to it
// importing xsderr, and math/big where the struct holds a big.Int or a
// big.Rat; and false, without panicking, for every other one's target, a
// named struct of its own fields, xs:dateTimeStamp's struct, whose
// TimezoneOffset is an int16, durationTarget and nil. xs:dateTimeStamp's
// Mapping, dateTime's aliased, answers as dateTime's does. EmitAppend answers
// false for every target.
func TestTemporalEmitTargets(t *testing.T) {
	type namedDate struct {
		Year           big.Int
		Month          uint8
		Day            uint8
		TimezoneOffset *int16
	}
	stamp := structOf([]string{"Year", "Month", "Day", "Hour", "Minute", "Second", "TimezoneOffset"}, yearType, byteType, byteType, byteType, byteType, secondType, reflect.TypeFor[int16]())
	others := []reflect.Type{reflect.TypeFor[namedDate](), stamp, durationTarget, reflect.TypeFor[string](), nil}
	for _, tc := range temporalTargets {
		locals := []string{tc.local}
		if tc.local == "dateTime" {
			locals = append(locals, "dateTimeStamp")
		}
		for _, local := range locals {
			e := mappingFor(t, local).Emitter
			fn, imports, ok := e.Emit(tc.target)
			wantImports := []string{"github.com/kud360/goxsd8/xsderr"}
			if strings.Contains(tc.target.String(), "big.") {
				wantImports = append(wantImports, "math/big")
			}
			if !ok || !strings.HasPrefix(fn, "func(lexical []byte) ("+tc.target.String()+", error) {") || !slices.Equal(imports, wantImports) {
				t.Errorf("xs:%s Emit(%v) = (%q, %q, %v), want a function to it, %q, true", local, tc.target, fn, imports, ok, wantImports)
			}
			targets := slices.Clone(others)
			for _, other := range temporalTargets {
				if other.local != tc.local {
					targets = append(targets, other.target)
				}
			}
			for _, target := range append(targets, tc.target) {
				if fn, imports, ok := e.EmitAppend(target); ok || fn != "" || imports != nil {
					t.Errorf("xs:%s EmitAppend(%v) = (%q, %q, %v), want (\"\", nil, false)", local, target, fn, imports, ok)
				}
				if target == tc.target {
					continue
				}
				if fn, imports, ok := e.Emit(target); ok || fn != "" || imports != nil {
					t.Errorf("xs:%s Emit(%v) = (%q, %q, %v), want (\"\", nil, false)", local, target, fn, imports, ok)
				}
			}
		}
	}
}

// durationTarget is the one target xs:duration's Emitter answers for: the
// unnamed struct of its ·months· and ·seconds· (§3.3.6.1), each of the Go type
// codec's conversion gives.
var durationTarget = structOf([]string{"Months", "Seconds"}, yearType, secondType)

// TestDurationEmitTargets pins the xs:duration Emitter's doc: Emit answers ok
// for durationTarget alone, a function to it importing xsderr and math/big,
// and false, without panicking, for a named struct of its fields, a struct of
// its field names whose Months is an int64, xs:dayTimeDuration's and
// xs:yearMonthDuration's structs, each temporal's target and nil; and
// EmitAppend answers false for every target.
func TestDurationEmitTargets(t *testing.T) {
	type namedDuration struct {
		Months  big.Int
		Seconds big.Rat
	}
	e := mappingFor(t, "duration").Emitter
	if e == nil {
		t.Fatal("xs:duration's Mapping carries no Emitter")
	}
	wantImports := []string{"github.com/kud360/goxsd8/xsderr", "math/big"}
	if fn, imports, ok := e.Emit(durationTarget); !ok || !strings.HasPrefix(fn, "func(lexical []byte) ("+durationTarget.String()+", error) {") || !slices.Equal(imports, wantImports) {
		t.Errorf("xs:duration Emit(%v) = (%q, %q, %v), want a function to it, %q, true", durationTarget, fn, imports, ok, wantImports)
	}
	others := []reflect.Type{
		reflect.TypeFor[namedDuration](),
		structOf([]string{"Months", "Seconds"}, reflect.TypeFor[int64](), secondType),
		structOf([]string{"Seconds"}, secondType),
		structOf([]string{"Months"}, yearType),
		nil,
	}
	for _, tc := range temporalTargets {
		others = append(others, tc.target)
	}
	for _, target := range others {
		if fn, imports, ok := e.Emit(target); ok || fn != "" || imports != nil {
			t.Errorf("xs:duration Emit(%v) = (%q, %q, %v), want (\"\", nil, false)", target, fn, imports, ok)
		}
	}
	for _, target := range append(others, durationTarget) {
		if fn, imports, ok := e.EmitAppend(target); ok || fn != "" || imports != nil {
			t.Errorf("xs:duration EmitAppend(%v) = (%q, %q, %v), want (\"\", nil, false)", target, fn, imports, ok)
		}
	}
}

// halfTargets are xs:dayTimeDuration and xs:yearMonthDuration, whose
// Mappings carry Emitters of their own, each with the one target it answers
// for: the unnamed struct of the one of ·months· and ·seconds· its values
// hold (§3.4.26, §3.4.27), of the Go type codec's conversion gives.
var halfTargets = []struct {
	local  string
	target reflect.Type
}{
	{"dayTimeDuration", structOf([]string{"Seconds"}, secondType)},
	{"yearMonthDuration", structOf([]string{"Months"}, yearType)},
}

// TestDurationHalfEmitTargets pins New's doc for xs:dayTimeDuration's and
// xs:yearMonthDuration's Emitters: each one's Emit answers ok for its own
// target alone, a function to it importing xsderr and math/big, and false,
// without panicking, for a named struct of its field, durationTarget, the
// other one's target, each temporal's target and nil; and EmitAppend answers
// false for every target.
func TestDurationHalfEmitTargets(t *testing.T) {
	type namedSeconds struct{ Seconds big.Rat }
	type namedMonths struct{ Months big.Int }
	wantImports := []string{"github.com/kud360/goxsd8/xsderr", "math/big"}
	for _, tc := range halfTargets {
		e := mappingFor(t, tc.local).Emitter
		if e == nil {
			t.Fatalf("xs:%s's Mapping carries no Emitter", tc.local)
		}
		if fn, imports, ok := e.Emit(tc.target); !ok || !strings.HasPrefix(fn, "func(lexical []byte) ("+tc.target.String()+", error) {") || !slices.Equal(imports, wantImports) {
			t.Errorf("xs:%s Emit(%v) = (%q, %q, %v), want a function to it, %q, true", tc.local, tc.target, fn, imports, ok, wantImports)
		}
		others := []reflect.Type{reflect.TypeFor[namedSeconds](), reflect.TypeFor[namedMonths](), durationTarget, nil}
		for _, other := range halfTargets {
			if other.local != tc.local {
				others = append(others, other.target)
			}
		}
		for _, other := range temporalTargets {
			others = append(others, other.target)
		}
		for _, target := range others {
			if fn, imports, ok := e.Emit(target); ok || fn != "" || imports != nil {
				t.Errorf("xs:%s Emit(%v) = (%q, %q, %v), want (\"\", nil, false)", tc.local, target, fn, imports, ok)
			}
		}
		for _, target := range append(others, tc.target) {
			if fn, imports, ok := e.EmitAppend(target); ok || fn != "" || imports != nil {
				t.Errorf("xs:%s EmitAppend(%v) = (%q, %q, %v), want (\"\", nil, false)", tc.local, target, fn, imports, ok)
			}
		}
	}
}
