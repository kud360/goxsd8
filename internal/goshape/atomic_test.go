package goshape

import (
	"math"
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
