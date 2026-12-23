package goshape

import (
	"math"
	"reflect"
	"slices"
	"testing"
)

// TestDatatypeFields holds that every Atomic Datatype answers for has a
// datatype struct of at least one field, AtomicPrecisionDecimal aside, whose
// numerical arm NumericalFields gives instead, and that no other Atomic has
// any. Every value of Atomic's range is enumerated through Datatype itself, so
// a datatypeFields entry deleted or emptied fails here.
func TestDatatypeFields(t *testing.T) {
	for i := 1; i <= math.MaxUint8; i++ {
		a := Atomic(i)
		name, ok := a.Datatype()
		fields := a.Fields()
		if !ok || a == AtomicPrecisionDecimal {
			if fields != nil {
				t.Errorf("Atomic %d (datatype %v, %t) has fields %v, want none", a, name, ok, fields)
			}
			continue
		}
		if len(fields) == 0 {
			t.Errorf("the datatype struct of %v (Atomic %d) has no field", name, a)
		}
		for _, f := range fields {
			if f.Name == "" || f.Type == nil {
				t.Errorf("the datatype struct of %v has the field %+v", name, f)
			}
		}
	}
	if len(NumericalFields()) == 0 {
		t.Error("PrecisionDecimal's numerical arm has no field")
	}
}

// TestStruct holds Struct to Fields over every value of Atomic's range: for
// each Atomic Fields answers for, an unnamed struct of exactly its fields, in
// name, order and Go type, none embedded or tagged, the same type on every
// call; for every other, nil and false.
func TestStruct(t *testing.T) {
	answered := 0
	for i := 0; i <= math.MaxUint8; i++ {
		a := Atomic(i)
		fields := a.Fields()
		st, ok := a.Struct()
		if fields == nil {
			if ok || st != nil {
				t.Errorf("Atomic %d has no fields, but Struct gives (%v, %t)", a, st, ok)
			}
			continue
		}
		answered++
		if !ok || st.Kind() != reflect.Struct || st.Name() != "" || st.NumField() != len(fields) {
			t.Errorf("Atomic %d: Struct gives (%v, %t), want an unnamed struct of %v", a, st, ok, fields)
			continue
		}
		for j, f := range fields {
			sf := st.Field(j)
			if sf.Name != f.Name || sf.Type != f.Type || sf.Anonymous || sf.Tag != "" {
				t.Errorf("Atomic %d: field %d of Struct is %+v, want %+v", a, j, sf, f)
			}
		}
		if again, _ := a.Struct(); again != st {
			t.Errorf("Atomic %d: Struct gives %v, then %v", a, st, again)
		}
	}
	if answered == 0 {
		t.Error("Struct answers for no Atomic")
	}
}

// TestScalarDatatypePartition holds that exactly one of Scalar and Datatype
// answers for each Atomic the constants name, and neither for any other: a
// scalarTypes entry deleted, or one added for a datatype struct's Atomic,
// fails here, and so does a constant added with an entry in neither table,
// which go tool lint makes constant list.
func TestScalarDatatypePartition(t *testing.T) {
	for i := 0; i <= math.MaxUint8; i++ {
		a := Atomic(i)
		_, datatype := a.Datatype()
		typ, scalar := a.Scalar()
		named := constant(a)
		if named != (datatype != scalar) || !named && (datatype || scalar) {
			t.Errorf("Atomic %d: Datatype %t, Scalar %t (%v); want exactly one for a named Atomic, neither for another", a, datatype, scalar, typ)
		}
		if scalar && typ == nil {
			t.Errorf("Atomic %d: Scalar answers true with a nil type", a)
		}
	}
}

// constant reports whether a is one of the constants. Its switch has no default,
// so go tool lint's exhaustive check fails on a constant it does not list.
func constant(a Atomic) bool {
	switch a {
	case AtomicString, AtomicBool, AtomicFloat32, AtomicFloat64, AtomicBigRat, AtomicBigInt,
		AtomicInt8, AtomicInt16, AtomicInt32, AtomicInt64,
		AtomicUint8, AtomicUint16, AtomicUint32, AtomicUint64,
		AtomicDateTime, AtomicDateTimeStamp, AtomicTime, AtomicDate,
		AtomicGYearMonth, AtomicGYear, AtomicGMonthDay, AtomicGDay, AtomicGMonth,
		AtomicDuration, AtomicDayTimeDuration, AtomicYearMonthDuration,
		AtomicHexBinary, AtomicBase64Binary, AtomicQName, AtomicPrecisionDecimal:
		return true
	}
	return false
}

// TestPrecisionDecimalTarget holds PrecisionDecimalTarget to NumericalFields:
// the structs its Signed and its Finite point to have, but for the pointer
// Finite, exactly NumericalFields' fields, each once, by name and Go type, so
// that renaming or retyping one side's field alone, or adding one, fails it.
func TestPrecisionDecimalTarget(t *testing.T) {
	// pointee is the struct st's field name points to.
	pointee := func(st reflect.Type, name string) reflect.Type {
		f, ok := st.FieldByName(name)
		if !ok || f.Type.Kind() != reflect.Pointer || f.Type.Elem().Kind() != reflect.Struct {
			t.Fatalf("%v has no field %s that is a pointer to a struct", st, name)
		}
		return f.Type.Elem()
	}
	target := PrecisionDecimalTarget()
	if target.Name() != "" || target.NumField() != 1 {
		t.Errorf("PrecisionDecimalTarget gives %v, want an unnamed struct of one field", target)
	}
	signed := pointee(target, "Signed")
	finite := pointee(signed, "Finite")
	var got []DatatypeField
	for _, st := range []reflect.Type{finite, signed} {
		for f := range st.Fields() {
			if f.Name != "Finite" {
				got = append(got, DatatypeField{Name: f.Name, Type: f.Type})
			}
		}
	}
	if want := NumericalFields(); !slices.Equal(got, want) {
		t.Errorf("PrecisionDecimalTarget holds the fields %v, where NumericalFields gives %v", got, want)
	}
}
