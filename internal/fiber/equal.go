package fiber

import (
	"bytes"
	"reflect"
	"sync"
	"unsafe"
)

// Equal compares a and b by value, except pointers, channels, and functions,
// which are compared by identity. NaN equals NaN, nil slices and maps do not
// equal empty ones, and values implementing [Equaler] use their EqualTo method.
func Equal(a, b any) bool {
	return equalAt(a, b, 0)
}

// Equaler is implemented by types that define custom equality semantics for [Equal].
type Equaler interface {
	EqualTo(other any) bool
}

// maxEqualDepth bounds recursion for cyclic data structures.
const maxEqualDepth = 64

func equalAt(a, b any, depth int) bool {
	switch x := a.(type) {
	case nil:
		return b == nil
	case string:
		y, ok := b.(string)
		return ok && x == y
	case int:
		y, ok := b.(int)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	}
	t := reflect.TypeOf(a)
	if t != reflect.TypeOf(b) {
		return false
	}
	return comparerOf(t).equal(inside(&a, t), inside(&b, t), depth)
}

// inside returns a pointer to the payload of type t stored in interface v.
func inside(v *any, t reflect.Type) unsafe.Pointer {
	word := &(*[2]unsafe.Pointer)(unsafe.Pointer(v))[1]
	switch t.Kind() {
	case reflect.Pointer, reflect.Chan, reflect.Func, reflect.Map, reflect.UnsafePointer:
		return unsafe.Pointer(word) // Interface data word holds the pointer directly.
	case reflect.Struct, reflect.Array:
		if t.Size() == unsafe.Sizeof(uintptr(0)) {
			// Pointer-shaped single-word structs and arrays may be stored directly in the interface data word.
			own := reflect.New(t)
			own.Elem().Set(reflect.ValueOf(*v))
			return own.UnsafePointer()
		}
	}
	return *word
}

// comparer compares two values of the same type given their memory addresses.
type comparer struct {
	equal  func(a, b unsafe.Pointer, depth int) bool
	memory bool // True when byte-for-byte comparison is exact.
}

var comparers sync.Map // map[reflect.Type]*comparer

func comparerOf(t reflect.Type) *comparer {
	if known, ok := comparers.Load(t); ok {
		return known.(*comparer)
	}
	c := newComparer(t)
	known, _ := comparers.LoadOrStore(t, c)
	return known.(*comparer)
}

func newComparer(t reflect.Type) *comparer {
	if t.Kind() != reflect.Interface && t.Implements(reflect.TypeFor[Equaler]()) {
		load := loader(t)
		return &comparer{equal: func(a, b unsafe.Pointer, _ int) bool { return load(a).(Equaler).EqualTo(load(b)) }}
	}
	switch t.Kind() {
	case reflect.String:
		return &comparer{equal: func(a, b unsafe.Pointer, _ int) bool { return *(*string)(a) == *(*string)(b) }}
	case reflect.Float32:
		return &comparer{equal: equalFloats[float32]}
	case reflect.Float64:
		return &comparer{equal: equalFloats[float64]}
	case reflect.Complex64:
		return compareElements(reflect.TypeFor[float32](), 2)
	case reflect.Complex128:
		return compareElements(reflect.TypeFor[float64](), 2)
	case reflect.Array:
		return compareElements(t.Elem(), t.Len())
	case reflect.Struct:
		return compareFields(t)
	case reflect.Slice:
		return compareSlices(t.Elem())
	case reflect.Map:
		return compareMaps(t)
	case reflect.Interface:
		return compareInterfaces(t)
	}
	return compareMemory(t.Size())
}

func compareMemory(size uintptr) *comparer {
	return &comparer{memory: true, equal: func(a, b unsafe.Pointer, _ int) bool { return equalMemory(a, b, size) }}
}

func equalMemory(a, b unsafe.Pointer, size uintptr) bool {
	return a == b || size == 0 || bytes.Equal(unsafe.Slice((*byte)(a), size), unsafe.Slice((*byte)(b), size))
}

func equalFloats[F float32 | float64](a, b unsafe.Pointer, _ int) bool {
	x, y := *(*F)(a), *(*F)(b)
	return equalMemory(a, b, unsafe.Sizeof(x)) || (x != x && y != y)
}

func compareElements(elem reflect.Type, n int) *comparer {
	c, size := comparerOf(elem), elem.Size()
	if c.memory {
		return compareMemory(size * uintptr(n))
	}
	return &comparer{equal: func(a, b unsafe.Pointer, depth int) bool { return equalElements(c, a, b, size, n, depth) }}
}

func equalElements(c *comparer, a, b unsafe.Pointer, size uintptr, n, depth int) bool {
	for i := range uintptr(n) {
		if !c.equal(unsafe.Add(a, i*size), unsafe.Add(b, i*size), depth) {
			return false
		}
	}
	return true
}

func compareFields(t reflect.Type) *comparer {
	type field struct {
		*comparer
		offset uintptr
	}
	fields := make([]field, 0, t.NumField())
	memory, size := true, uintptr(0)
	for f := range t.Fields() {
		c := comparerOf(f.Type)
		fields = append(fields, field{c, f.Offset})
		memory = memory && c.memory
		size += f.Type.Size()
	}
	if memory && size == t.Size() { // No padding bytes that could hold arbitrary memory.
		return compareMemory(size)
	}
	return &comparer{equal: func(a, b unsafe.Pointer, depth int) bool {
		for i := range fields {
			f := &fields[i]
			if !f.equal(unsafe.Add(a, f.offset), unsafe.Add(b, f.offset), depth) {
				return false
			}
		}
		return true
	}}
}

// Slices, maps, and interfaces can form recursive types, so their element
// comparers are resolved lazily during comparison.

func compareSlices(elem reflect.Type) *comparer {
	return &comparer{equal: func(a, b unsafe.Pointer, depth int) bool {
		// All slice headers share the same memory layout regardless of element type.
		x, y := *(*[]struct{})(a), *(*[]struct{})(b)
		if len(x) != len(y) || (x == nil) != (y == nil) {
			return false
		}
		p, q := unsafe.Pointer(unsafe.SliceData(x)), unsafe.Pointer(unsafe.SliceData(y))
		if p == q {
			return true
		}
		if depth >= maxEqualDepth {
			return false
		}
		c := comparerOf(elem)
		if c.memory {
			return equalMemory(p, q, elem.Size()*uintptr(len(x)))
		}
		return equalElements(c, p, q, elem.Size(), len(x), depth+1)
	}}
}

func compareMaps(t reflect.Type) *comparer {
	return &comparer{equal: func(a, b unsafe.Pointer, depth int) bool {
		x, y := reflect.NewAt(t, a).Elem(), reflect.NewAt(t, b).Elem()
		if x.Len() != y.Len() || x.IsNil() != y.IsNil() {
			return false
		}
		if x.UnsafePointer() == y.UnsafePointer() {
			return true
		}
		if depth >= maxEqualDepth {
			return false
		}
		c := comparerOf(t.Elem())
		mine, other := reflect.New(t.Elem()), reflect.New(t.Elem())
		for i := x.MapRange(); i.Next(); {
			v := y.MapIndex(i.Key())
			if !v.IsValid() {
				return false
			}
			mine.Elem().SetIterValue(i)
			other.Elem().Set(v)
			if !c.equal(mine.UnsafePointer(), other.UnsafePointer(), depth+1) {
				return false
			}
		}
		return true
	}}
}

func compareInterfaces(t reflect.Type) *comparer {
	load := loader(t)
	return &comparer{equal: func(a, b unsafe.Pointer, depth int) bool {
		return depth < maxEqualDepth && equalAt(load(a), load(b), depth+1)
	}}
}

// loader returns a function that boxes the value of type t at address p as an any.
func loader(t reflect.Type) func(p unsafe.Pointer) any {
	if t == reflect.TypeFor[any]() {
		return func(p unsafe.Pointer) any { return *(*any)(p) }
	}
	return func(p unsafe.Pointer) any { return reflect.NewAt(t, p).Elem().Interface() }
}
