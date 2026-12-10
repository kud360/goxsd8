package deepequal_test

import (
	"math"
	"math/big"
	"reflect"
	"testing"
	"unsafe"

	"github.com/kud360/goxsd8/internal/deepequal"
)

// TestFloats pins Floats' contract: NaNs of different payloads and signs are
// one, 0 and -0 are two, and every other pair is one where its bits are,
// float32 values widened included.
func TestFloats(t *testing.T) {
	negZero := math.Copysign(0, -1)
	quiet, payload := math.NaN(), math.Float64frombits(0x7ff0000000000001)
	for _, tc := range []struct {
		x, y float64
		want bool
	}{
		{quiet, payload, true},
		{quiet, -quiet, true},
		{float64(float32(quiet)), quiet, true},
		{0, negZero, false},
		{negZero, negZero, true},
		{1, 1, true},
		{1, math.Nextafter(1, 2), false},
		{math.Inf(1), math.Inf(1), true},
		{math.Inf(1), math.Inf(-1), false},
		{quiet, 0, false},
		{float64(float32(1.1)), 1.1, false},
	} {
		if got := deepequal.Floats(tc.x, tc.y); got != tc.want {
			t.Errorf("Floats(%v [%#x], %v [%#x]) = %v, want %v", tc.x, math.Float64bits(tc.x), tc.y, math.Float64bits(tc.y), got, tc.want)
		}
	}
}

// record is a struct holding a float field beside fields of other kinds.
type record struct {
	Name  string
	Ratio float32
	Next  *record
	Any   any
}

// TestEqualFloats pins Equal's float arm wherever a float sits: NaN equals
// NaN whatever its payload, and 0 and -0 differ, as a bare float32 and
// float64, in a slice, an array, a struct field, behind a pointer and in an
// interface, where reflect.DeepEqual answers the other way each time.
func TestEqualFloats(t *testing.T) {
	nan32 := float32(math.NaN())
	nan32b := math.Float32frombits(0x7f800001)
	zero32, negZero32 := float32(0), float32(math.Copysign(0, -1))
	nan64, negZero64 := math.NaN(), math.Copysign(0, -1)
	for _, tc := range []struct {
		name string
		x, y any
		want bool
	}{
		{"float32 NaN", nan32, nan32b, true},
		{"float64 NaN", nan64, math.Float64frombits(0xfff8000000000000), true},
		{"float32 -0", zero32, negZero32, false},
		{"float64 -0", 0.0, negZero64, false},
		{"slice NaN", []float32{1, nan32}, []float32{1, nan32b}, true},
		{"slice -0", []float64{0}, []float64{negZero64}, false},
		{"array NaN", [2]float64{nan64, 1}, [2]float64{nan64, 1}, true},
		{"field NaN", record{Ratio: nan32}, record{Ratio: nan32b}, true},
		{"field -0", record{Ratio: zero32}, record{Ratio: negZero32}, false},
		{"pointer NaN", &record{Next: &record{Ratio: nan32}}, &record{Next: &record{Ratio: nan32b}}, true},
		{"pointer -0", &record{Next: &record{Ratio: zero32}}, &record{Next: &record{Ratio: negZero32}}, false},
		{"interface NaN", record{Any: nan64}, record{Any: nan64}, true},
		{"interface -0", record{Any: 0.0}, record{Any: negZero64}, false},
		{"map value NaN", map[string]float64{"a": nan64}, map[string]float64{"a": nan64}, true},
	} {
		if got := deepequal.Equal(tc.x, tc.y); got != tc.want {
			t.Errorf("%s: Equal(%#v, %#v) = %v, want %v", tc.name, tc.x, tc.y, got, tc.want)
		}
		if reflect.DeepEqual(tc.x, tc.y) == tc.want {
			t.Errorf("%s: reflect.DeepEqual(%#v, %#v) = %v, which the row means to differ from", tc.name, tc.x, tc.y, tc.want)
		}
	}
}

// TestEqualAgreesWithDeepEqual pins Equal's contract on pairs holding no
// float: over a table of equal and unequal pairs of every kind reflect.Value
// names but float32 and float64, a nil slice against an empty one and a
// nested struct holding a nil pointer among them, Equal answers as
// reflect.DeepEqual does, and the table holds both answers for each kind.
func TestEqualAgreesWithDeepEqual(t *testing.T) {
	type node struct {
		Value int
		Next  *node
	}
	type nested struct {
		Name  string
		Inner node
		Ptr   *node
		Items []string
	}
	cyclic := func() *node {
		n := &node{Value: 1}
		n.Next = n
		return n
	}
	ch := make(chan int)
	fn := func() {}
	x, y := 1, 1
	pairs := []struct{ x, y any }{
		{nil, nil}, {nil, 1}, {1, nil},
		{true, true}, {true, false},
		{1, 1}, {1, 2}, {int8(1), int8(1)}, {int8(1), int8(2)}, {int16(1), int16(1)}, {int16(-1), int16(1)},
		{int32(1), int32(1)}, {int32(1), int32(2)}, {int64(1), int64(1)}, {int64(1), int64(2)},
		{uint(1), uint(1)}, {uint(1), uint(2)}, {uint8(1), uint8(1)}, {uint8(1), uint8(2)}, {uint16(1), uint16(1)}, {uint16(1), uint16(2)},
		{uint32(1), uint32(1)}, {uint32(1), uint32(2)}, {uint64(1), uint64(1)}, {uint64(1), uint64(2)}, {uintptr(1), uintptr(1)}, {uintptr(1), uintptr(2)},
		{1, int64(1)},
		{"a", "a"}, {"a", "b"},
		{*big.NewInt(7), *big.NewInt(7)}, {*big.NewInt(7), *big.NewInt(-7)},
		{*big.NewRat(1, 3), *big.NewRat(1, 3)}, {*big.NewRat(1, 3), *big.NewRat(2, 3)},
		{big.NewInt(7), big.NewInt(7)},
		{[]byte(nil), []byte{}}, {[]byte{}, []byte{}}, {[]byte{1}, []byte{1}}, {[]byte{1}, []byte{2}},
		{[]string(nil), []string{}}, {[]string{"a"}, []string{"a"}}, {[]string{"a"}, []string{"a", "b"}},
		{[2]int{1, 2}, [2]int{1, 2}}, {[2]int{1, 2}, [2]int{2, 1}},
		{nested{Name: "n"}, nested{Name: "n"}}, {nested{Name: "n"}, nested{Name: "n", Ptr: &node{}}},
		{nested{Inner: node{Next: &node{Value: 2}}}, nested{Inner: node{Next: &node{Value: 2}}}},
		{nested{Items: nil}, nested{Items: []string{}}},
		{&x, &y}, {&x, &x}, {(*int)(nil), (*int)(nil)}, {(*int)(nil), &x},
		{[]any{1, "a"}, []any{1, "a"}}, {[]any{1}, []any{int64(1)}}, {[]any{nil}, []any{nil}}, {[]any{nil}, []any{1}},
		{map[string]int(nil), map[string]int{}}, {map[string]int{"a": 1}, map[string]int{"a": 1}},
		{map[string]int{"a": 1}, map[string]int{"a": 2}}, {map[string]int{"a": 1}, map[string]int{"b": 1}},
		{(func())(nil), (func())(nil)}, {fn, fn},
		{ch, ch}, {ch, make(chan int)},
		{complex(1, 2), complex(1, 2)}, {complex(1, 2), complex(2, 1)}, {complex64(1), complex64(1)}, {complex64(1), complex64(2)},
		{unsafe.Pointer(&x), unsafe.Pointer(&x)}, {unsafe.Pointer(&x), unsafe.Pointer(&y)},
		{cyclic(), cyclic()},
	}
	answers := map[reflect.Kind][2]bool{}
	for _, p := range pairs {
		want := reflect.DeepEqual(p.x, p.y)
		if got := deepequal.Equal(p.x, p.y); got != want {
			t.Errorf("Equal(%#v, %#v) = %v, reflect.DeepEqual %v", p.x, p.y, got, want)
		}
		if p.x == nil {
			continue
		}
		k := reflect.TypeOf(p.x).Kind()
		seen := answers[k]
		if want {
			seen[0] = true
		} else {
			seen[1] = true
		}
		answers[k] = seen
	}
	for k := reflect.Bool; k <= reflect.UnsafePointer; k++ {
		if k == reflect.Float32 || k == reflect.Float64 || k == reflect.Interface {
			continue
		}
		if answers[k] != [2]bool{true, true} {
			t.Errorf("kind %v: the table holds an equal pair %v and an unequal pair %v, want both", k, answers[k][0], answers[k][1])
		}
	}
}
