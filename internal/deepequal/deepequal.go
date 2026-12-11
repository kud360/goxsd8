package deepequal

import (
	"math"
	"reflect"
)

// Floats is the float identity the package doc's Contract states.
func Floats(x, y float64) bool {
	return math.Float64bits(x) == math.Float64bits(y) || math.IsNaN(x) && math.IsNaN(y)
}

// Equal is the equality the package doc's Contract states.
func Equal(x, y any) bool {
	if x == nil || y == nil {
		return x == y
	}
	a, b := reflect.ValueOf(x), reflect.ValueOf(y)
	if a.Type() != b.Type() {
		return false
	}
	return equal(a, b)
}

// equal is Equal on a and b, two values of one type, walked kind by kind in
// reflect.DeepEqual's order.
func equal(a, b reflect.Value) bool {
	if !a.IsValid() || !b.IsValid() {
		return a.IsValid() == b.IsValid()
	}
	if a.Type() != b.Type() {
		return false
	}
	switch a.Kind() {
	case reflect.Float32, reflect.Float64:
		return Floats(a.Float(), b.Float())
	case reflect.Array:
		return elements(a, b)
	case reflect.Slice:
		if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return false
		}
		if a.Pointer() == b.Pointer() {
			return true
		}
		return elements(a, b)
	case reflect.Interface:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return equal(a.Elem(), b.Elem())
	case reflect.Pointer:
		if a.Pointer() == b.Pointer() {
			return true
		}
		return equal(a.Elem(), b.Elem())
	case reflect.Struct:
		for i := range a.NumField() {
			if !equal(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Map:
		return entries(a, b)
	case reflect.Func:
		return a.IsNil() && b.IsNil()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return a.Int() == b.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return a.Uint() == b.Uint()
	case reflect.String:
		return a.String() == b.String()
	case reflect.Bool:
		return a.Bool() == b.Bool()
	case reflect.Complex64, reflect.Complex128:
		return a.Complex() == b.Complex()
	case reflect.Chan, reflect.UnsafePointer:
		return a.Pointer() == b.Pointer()
	default:
		// reflect.Invalid, which the validity test above has answered.
		return false
	}
}

// elements reports whether a and b, two arrays or two slices of one length,
// are equal element by element.
func elements(a, b reflect.Value) bool {
	for i := range a.Len() {
		if !equal(a.Index(i), b.Index(i)) {
			return false
		}
	}
	return true
}

// entries reports whether a and b, two maps of one type, are both nil or
// neither, hold as many entries, and hold under each key of a a value equal
// to a's. It renders nothing, so the order its range meets the keys in
// reaches no output (STYLE D2).
func entries(a, b reflect.Value) bool {
	if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
		return false
	}
	if a.Pointer() == b.Pointer() {
		return true
	}
	for iter := a.MapRange(); iter.Next(); {
		va, vb := iter.Value(), b.MapIndex(iter.Key())
		if !vb.IsValid() || !equal(va, vb) {
			return false
		}
	}
	return true
}
