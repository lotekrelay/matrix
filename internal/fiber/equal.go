package fiber

import (
	"bytes"
	"reflect"
	"sync"
	"unsafe"
)

// Equal compares two values by their content, except for pointers, channels and functions, which are compared by
// identity. NaN is equal to itself, and a nil slice or map is not equal to an empty one. An [Equaler] compares itself.
func Equal(a, b any) bool {
	return equalAt(a, b, 0)
}

// Equaler is a value that knows better than [Equal] whether another one of its type is equal to it.
type Equaler interface {
	EqualTo(other any) bool
}

// maxEqualDepth ends the comparison of values that contain themselves.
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

// inside returns the address of the value of type t in v.
func inside(v *any, t reflect.Type) unsafe.Pointer {
	word := &(*[2]unsafe.Pointer)(unsafe.Pointer(v))[1]
	switch t.Kind() {
	case reflect.Pointer, reflect.Chan, reflect.Func, reflect.Map, reflect.UnsafePointer:
		return unsafe.Pointer(word) // The interface has the value itself.
	case reflect.Struct, reflect.Array:
		if t.Size() == unsafe.Sizeof(uintptr(0)) {
			// The interface has the value itself if that is a pointer in a wrapper, which is up to the compiler.
			own := reflect.New(t)
			own.Elem().Set(reflect.ValueOf(*v))
			return own.UnsafePointer()
		}
	}
	return *word
}

// comparer compares two values of one type by their addresses.
type comparer struct {
	equal  func(a, b unsafe.Pointer, depth int) bool
	memory bool // Values are equal if and only if their memory is.
}

var comparers sync.Map // Has a *comparer for every reflect.Type that was compared.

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
	if memory && size == t.Size() { // Without padding, which can have anything in it.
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

// A type can contain itself by way of a slice, a map or an interface, so these look up what is in them only when they
// are compared.

func compareSlices(elem reflect.Type) *comparer {
	return &comparer{equal: func(a, b unsafe.Pointer, depth int) bool {
		// The header of a slice is the same whatever is in it.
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

// loader returns a function that returns the value of type t at an address.
func loader(t reflect.Type) func(p unsafe.Pointer) any {
	if t == reflect.TypeFor[any]() {
		return func(p unsafe.Pointer) any { return *(*any)(p) }
	}
	return func(p unsafe.Pointer) any { return reflect.NewAt(t, p).Elem().Interface() }
}
