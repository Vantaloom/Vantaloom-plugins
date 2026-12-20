// Package arena provides pointer-free flat memory tables, string/byte arenas, read-only mmap,
// zstd block compression, SIMD-accelerated newline normalization, and zero-decode image dimension sniffing.
//
// Why pointer-free matters (B-13 Mechanical Sympathy):
// Storing 300k file nodes, 200k git commits, or 500k event index entries as Go pointer structs (`*Node` or `string`)
// forces the Go garbage collector to scan millions of heap pointers every GC cycle. Packing fixed-size value records
// into `FlatTable[T]` alongside a contiguous `ByteArena` reduces GC pointer scan work to O(1) (< 0.5ms STW).
package arena

import (
	"fmt"
	"math"
	"reflect"
	"unsafe"
)

// StringRef is an 8-byte pointer-free handle into a ByteArena.
type StringRef struct {
	Offset uint32
	Len    uint32
}

func (r StringRef) IsEmpty() bool {
	return r.Len == 0
}

// ByteArena packs arbitrary strings and byte slices into a single contiguous byte buffer
// (zero per-item heap headers, zero GC pointer scanning).
type ByteArena struct {
	buf []byte
}

// NewByteArena allocates a ByteArena with initial byte capacity.
func NewByteArena(initialCapacity int) *ByteArena {
	if initialCapacity < 64 {
		initialCapacity = 64
	}
	return &ByteArena{
		buf: make([]byte, 0, initialCapacity),
	}
}

// Reset clears the arena while retaining underlying capacity for zero-alloc reuse.
func (a *ByteArena) Reset() {
	a.buf = a.buf[:0]
}

// Len returns total bytes currently packed in the arena.
func (a *ByteArena) Len() int {
	return len(a.buf)
}

// AppendString copies s into the arena and returns its pointer-free StringRef.
func (a *ByteArena) AppendString(s string) StringRef {
	if len(s) == 0 {
		return StringRef{}
	}
	if uint64(len(a.buf))+uint64(len(s)) > math.MaxUint32 {
		panic("arena: ByteArena exceeded 4GiB StringRef limit")
	}
	off := uint32(len(a.buf))
	a.buf = append(a.buf, s...)
	return StringRef{Offset: off, Len: uint32(len(s))}
}

// AppendBytes copies b into the arena and returns its pointer-free StringRef.
func (a *ByteArena) AppendBytes(b []byte) StringRef {
	if len(b) == 0 {
		return StringRef{}
	}
	if uint64(len(a.buf))+uint64(len(b)) > math.MaxUint32 {
		panic("arena: ByteArena exceeded 4GiB StringRef limit")
	}
	off := uint32(len(a.buf))
	a.buf = append(a.buf, b...)
	return StringRef{Offset: off, Len: uint32(len(b))}
}

// Bytes returns a subslice view of ref. Valid until Reset.
func (a *ByteArena) Bytes(ref StringRef) []byte {
	if ref.Len == 0 {
		return nil
	}
	end := ref.Offset + ref.Len
	return a.buf[ref.Offset:end:end]
}

// String returns a zero-allocation read-only string view backed by the arena buffer.
// Caller must treat the returned string as valid for the lifetime of the current arena epoch (before Reset).
func (a *ByteArena) String(ref StringRef) string {
	if ref.Len == 0 {
		return ""
	}
	b := a.buf[ref.Offset : ref.Offset+ref.Len]
	return unsafe.String(unsafe.SliceData(b), len(b))
}

// CloneString materializes an independent heap string copy of ref (for values escaping across arena resets).
func (a *ByteArena) CloneString(ref StringRef) string {
	if ref.Len == 0 {
		return ""
	}
	return string(a.buf[ref.Offset : ref.Offset+ref.Len])
}

// VerifyPointerFree panics if type T contains any Go heap pointer (including string, slice, map, interface, func, chan, *U).
func VerifyPointerFree[T any]() {
	t := reflect.TypeFor[T]()
	if containsGoPointers(t) {
		panic(fmt.Sprintf("arena: type %s contains Go pointers and violates FlatTable zero-GC-scan invariant", t.String()))
	}
}

func containsGoPointers(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.Complex64, reflect.Complex128:
		return false
	case reflect.Array:
		if t.Len() == 0 {
			return false
		}
		return containsGoPointers(t.Elem())
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			if containsGoPointers(t.Field(i).Type) {
				return true
			}
		}
		return false
	default:
		// Ptr, Slice, String, Map, Chan, Func, Interface, UnsafePointer all carry GC-scanned pointers
		return true
	}
}

// FlatTable stores value records T in a contiguous slice verified at creation time to contain ZERO Go pointers.
// Go's runtime marks the backing allocation `noscan`, completely skipping it during garbage collection.
type FlatTable[T any] struct {
	items []T
}

// NewFlatTable creates a pointer-free table with initial element capacity.
// Panics immediately if T contains any pointer field.
func NewFlatTable[T any](initialCapacity int) *FlatTable[T] {
	VerifyPointerFree[T]()
	if initialCapacity < 0 {
		initialCapacity = 0
	}
	return &FlatTable[T]{
		items: make([]T, 0, initialCapacity),
	}
}

func (ft *FlatTable[T]) Len() int {
	return len(ft.items)
}

func (ft *FlatTable[T]) Reset() {
	ft.items = ft.items[:0]
}

// Push appends v and returns its uint32 index.
func (ft *FlatTable[T]) Push(v T) uint32 {
	idx := uint32(len(ft.items))
	ft.items = append(ft.items, v)
	return idx
}

// Get returns a copy of item at idx.
func (ft *FlatTable[T]) Get(idx uint32) T {
	return ft.items[idx]
}

// Ptr returns a mutable pointer to item at idx (valid until next Push growth).
func (ft *FlatTable[T]) Ptr(idx uint32) *T {
	return &ft.items[idx]
}

// Slice returns the underlying contiguous value slice.
func (ft *FlatTable[T]) Slice() []T {
	return ft.items
}
