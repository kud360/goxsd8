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
// TimezoneOffset is an int16, and nil. xs:dateTimeStamp's Mapping, dateTime's
// aliased, answers as dateTime's does. EmitAppend answers false for every
// target.
func TestTemporalEmitTargets(t *testing.T) {
	type namedDate struct {
		Year           big.Int
		Month          uint8
		Day            uint8
		TimezoneOffset *int16
	}
	stamp := structOf([]string{"Year", "Month", "Day", "Hour", "Minute", "Second", "TimezoneOffset"}, yearType, byteType, byteType, byteType, byteType, secondType, reflect.TypeFor[int16]())
	others := []reflect.Type{reflect.TypeFor[namedDate](), stamp, reflect.TypeFor[string](), nil}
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
