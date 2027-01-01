// Package deepequal is the one equality the fast census and the
// fast-path goldens' differentials over a NaN compare a generated
// Decode<N>'s value with codec.Decode's by, and the float identity the
// encode census's round trip compares by.
//
// # Contract
//
//	func Equal(x, y any) bool
//	func Floats(x, y float64) bool
//
// Floats reports whether x and y are the same float: the same bits, or both
// NaN, which is xs:float's and xs:double's identity (Datatypes §3.3.4.1,
// §3.3.5.1) and neither Go's == nor reflect.DeepEqual. A float32 widens to a
// float64 exactly, so Floats decides a pair of float32 values as well.
//
// Equal answers as reflect.DeepEqual does on x and y holding no cycle, as no
// value codec.Decode or a Decode<N> returns does; a cyclic value is outside
// its contract. Within it, x and y of one type and every pointer, interface,
// struct field, slice and array element, and map value are walked as
// DeepEqual walks them, so that a nil slice and an empty one differ (#4319),
// except that a value of kind float32 or float64, wherever it sits, compares
// by Floats.
//
// It imports the standard library only.
package deepequal
