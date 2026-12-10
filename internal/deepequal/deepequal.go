package deepequal

import (
	"math"
	"reflect"
	"unsafe"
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
	return equal(a, b, map[visit]bool{})
}

// visit is a pair of a pointer, map or slice's addresses and its type,
// which equal has begun comparing: met again, as a cyclic value meets it,
// the pair is taken as equal, as reflect.DeepEqual takes it.
type visit struct {
	a, b unsafe.Pointer
	typ  reflect.Type
}

// equal is Equal on a and b, two values of one type, walked kind by kind in
// reflect.DeepEqual's order; visited holds the visits begun.
func equal(a, b reflect.Value, visited map[visit]bool) bool {
	if !a.IsValid() || !b.IsValid() {
		return a.IsValid() == b.IsValid()
	}
	if a.Type() != b.Type() {
		return false
	}
	if hard := a.Kind() == reflect.Pointer || a.Kind() == reflect.Map || a.Kind() == reflect.Slice; hard && !a.IsNil() && !b.IsNil() {
		pa, pb := a.UnsafePointer(), b.UnsafePointer()
		if uintptr(pa) > uintptr(pb) {
			pa, pb = pb, pa
		}
		v := visit{pa, pb, a.Type()}
		if visited[v] {
			return true
		}
		visited[v] = true
	}
	switch a.Kind() {
	case reflect.Float32, reflect.Float64:
		return Floats(a.Float(), b.Float())
	case reflect.Array:
		return elements(a, b, visited)
	case reflect.Slice:
		if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
			return false
		}
		if a.UnsafePointer() == b.UnsafePointer() {
			return true
		}
		return elements(a, b, visited)
	case reflect.Interface:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return equal(a.Elem(), b.Elem(), visited)
	case reflect.Pointer:
		if a.UnsafePointer() == b.UnsafePointer() {
			return true
		}
		return equal(a.Elem(), b.Elem(), visited)
	case reflect.Struct:
		for i := range a.NumField() {
			if !equal(a.Field(i), b.Field(i), visited) {
				return false
			}
		}
		return true
	case reflect.Map:
		return entries(a, b, visited)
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
func elements(a, b reflect.Value, visited map[visit]bool) bool {
	for i := range a.Len() {
		if !equal(a.Index(i), b.Index(i), visited) {
			return false
		}
	}
	return true
}

// entries reports whether a and b, two maps of one type, are both nil or
// neither, hold as many entries, and hold under each key of a a value equal
// to a's. It renders nothing, so the order its range meets the keys in
// reaches no output (STYLE D2).
func entries(a, b reflect.Value, visited map[visit]bool) bool {
	if a.IsNil() != b.IsNil() || a.Len() != b.Len() {
		return false
	}
	if a.UnsafePointer() == b.UnsafePointer() {
		return true
	}
	for iter := a.MapRange(); iter.Next(); {
		va, vb := iter.Value(), b.MapIndex(iter.Key())
		if !vb.IsValid() || !equal(va, vb, visited) {
			return false
		}
	}
	return true
}
