package main

import (
	"fmt"
	"go/ast"
	"go/types"
	"math"
	"strings"
)

// Runtime values. Integers are int64 (signed) or uint64 (unsigned), floats float64,
// strings string, bools bool. Composite values use the types below.
// A nil pointer, slice, map, chan, func or interface is the Go nil (any(nil)).

type Cell struct{ v any }

type StructVal struct{ f []any }

type ArrayVal struct{ e []any }

type SliceVal struct {
	arr      *[]any
	off, len int
	cap      int
}

type mapEntry struct{ k, v any }

type MapVal struct {
	m    map[any]*mapEntry
	keyT types.Type
}

// Ptr: exactly one of cell / sv / arr is set.
type Ptr struct {
	cell *Cell
	sv   *StructVal
	arr  *[]any
	idx  int
}

type Iface struct {
	T types.Type
	V any
}

type Closure struct {
	decl   *ast.FuncDecl
	lit    *ast.FuncLit
	env    *Scope
	recv   any
	hasRcv bool
	tmap   map[*types.TypeParam]types.Type
	native func(g *G, args []any) []any
	name   string
	id     int
}

type ChanVal struct {
	ch   chan any
	elem types.Type
}

func (p Ptr) load() any {
	switch {
	case p.cell != nil:
		return p.cell.v
	case p.sv != nil:
		return p.sv.f[p.idx]
	case p.arr != nil:
		return (*p.arr)[p.idx]
	}
	return nil
}

func (p Ptr) store(v any) {
	switch {
	case p.cell != nil:
		p.cell.v = v
	case p.sv != nil:
		p.sv.f[p.idx] = v
	case p.arr != nil:
		(*p.arr)[p.idx] = v
	}
}

// ---------- type helpers ----------

func under(t types.Type) types.Type { return t.Underlying() }

func basicInfo(t types.Type) (types.BasicKind, bool) {
	if b, ok := under(t).(*types.Basic); ok {
		return b.Kind(), true
	}
	return 0, false
}

func isUnsigned(t types.Type) bool {
	b, ok := under(t).(*types.Basic)
	return ok && b.Info()&types.IsUnsigned != 0
}
func isInteger(t types.Type) bool {
	b, ok := under(t).(*types.Basic)
	return ok && b.Info()&types.IsInteger != 0
}
func isFloat(t types.Type) bool {
	b, ok := under(t).(*types.Basic)
	return ok && b.Info()&types.IsFloat != 0
}
func isString(t types.Type) bool {
	b, ok := under(t).(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}
func isInterface(t types.Type) bool {
	if t == nil {
		return false
	}
	_, ok := under(t).(*types.Interface)
	return ok
}

// defaultType maps untyped kinds to their default typed counterpart.
func defaultType(t types.Type) types.Type {
	if b, ok := t.(*types.Basic); ok && b.Info()&types.IsUntyped != 0 {
		switch b.Kind() {
		case types.UntypedBool:
			return types.Typ[types.Bool]
		case types.UntypedInt:
			return types.Typ[types.Int]
		case types.UntypedRune:
			return types.Universe.Lookup("rune").Type()
		case types.UntypedFloat:
			return types.Typ[types.Float64]
		case types.UntypedString:
			return types.Typ[types.String]
		case types.UntypedNil:
			return t
		}
	}
	return t
}

// wrapInt truncates an integer to the size of t (two's complement).
func wrapInt(v any, t types.Type) any {
	b, ok := under(t).(*types.Basic)
	if !ok {
		return v
	}
	switch x := v.(type) {
	case int64:
		switch b.Kind() {
		case types.Int8:
			return int64(int8(x))
		case types.Int16:
			return int64(int16(x))
		case types.Int32:
			return int64(int32(x))
		case types.Uint8:
			return uint64(uint8(x))
		case types.Uint16:
			return uint64(uint16(x))
		case types.Uint32:
			return uint64(uint32(x))
		case types.Uint, types.Uint64, types.Uintptr:
			return uint64(x)
		case types.Float32:
			return float64(float32(x))
		case types.Float64:
			return float64(x)
		}
		return x
	case uint64:
		switch b.Kind() {
		case types.Uint8:
			return uint64(uint8(x))
		case types.Uint16:
			return uint64(uint16(x))
		case types.Uint32:
			return uint64(uint32(x))
		case types.Int8:
			return int64(int8(x))
		case types.Int16:
			return int64(int16(x))
		case types.Int32:
			return int64(int32(x))
		case types.Int, types.Int64:
			return int64(x)
		case types.Float32:
			return float64(float32(x))
		case types.Float64:
			return float64(x)
		}
		return x
	case float64:
		switch b.Kind() {
		case types.Float32:
			return float64(float32(x))
		case types.Float64:
			return x
		}
		if b.Info()&types.IsUnsigned != 0 {
			return wrapInt(uint64(x), t)
		}
		if b.Info()&types.IsInteger != 0 {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return int64(math.MinInt64)
			}
			return wrapInt(int64(x), t)
		}
	}
	return v
}

// sizeOf approximates the runtime size of a type (for slice growth).
func sizeOf(t types.Type) int {
	switch u := under(t).(type) {
	case *types.Basic:
		switch u.Kind() {
		case types.Bool, types.Int8, types.Uint8:
			return 1
		case types.Int16, types.Uint16:
			return 2
		case types.Int32, types.Uint32, types.Float32:
			return 4
		case types.String:
			return 16
		case types.Complex128:
			return 16
		}
		return 8
	case *types.Struct:
		s, maxA := 0, 1
		for i := 0; i < u.NumFields(); i++ {
			fs := sizeOf(u.Field(i).Type())
			a := alignOf(u.Field(i).Type())
			if a > maxA {
				maxA = a
			}
			s = (s + a - 1) / a * a
			s += fs
		}
		s = (s + maxA - 1) / maxA * maxA
		return s
	case *types.Array:
		return int(u.Len()) * sizeOf(u.Elem())
	case *types.Slice:
		return 24
	case *types.Interface:
		return 16
	}
	return 8
}

func alignOf(t types.Type) int {
	switch u := under(t).(type) {
	case *types.Basic:
		s := sizeOf(t)
		if u.Kind() == types.String || u.Kind() == types.Complex128 {
			return 8
		}
		return s
	case *types.Struct:
		m := 1
		for i := 0; i < u.NumFields(); i++ {
			if a := alignOf(u.Field(i).Type()); a > m {
				m = a
			}
		}
		return m
	case *types.Array:
		return alignOf(u.Elem())
	}
	return 8
}

var sizeClasses = []int{0, 8, 16, 24, 32, 48, 64, 80, 96, 112, 128, 144, 160, 176, 192, 208, 224, 240, 256, 288, 320, 352, 384, 416, 448, 480, 512, 576, 640, 704, 768, 896, 1024, 1152, 1280, 1408, 1536, 1792, 2048, 2304, 2688, 3072, 3200, 3456, 4096, 4864, 5376, 6144, 6528, 6784, 6912, 8192, 9472, 9728, 10240, 10880, 12288, 13568, 14336, 16384, 18432, 19072, 20480, 21760, 24576, 27264, 28672, 32768}

func roundupsize(n int) int {
	for _, c := range sizeClasses {
		if c >= n {
			return c
		}
	}
	const page = 8192
	return (n + page - 1) / page * page
}

// growCap mirrors runtime.growslice (Go 1.20+).
func growCap(oldCap, newLen int, elem types.Type) int {
	newcap := oldCap
	doublecap := newcap + newcap
	if newLen > doublecap {
		newcap = newLen
	} else {
		const threshold = 256
		if oldCap < threshold {
			newcap = doublecap
		} else {
			for 0 < newcap && newcap < newLen {
				newcap += (newcap + 3*threshold) >> 2
			}
			if newcap <= 0 {
				newcap = newLen
			}
		}
	}
	es := sizeOf(elem)
	if es == 0 {
		return newcap
	}
	mem := roundupsize(newcap * es)
	return mem / es
}

// ---------- zero values & copying ----------

func zero(t types.Type) any {
	switch u := under(t).(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsBoolean != 0:
			return false
		case u.Info()&types.IsString != 0:
			return ""
		case u.Info()&types.IsUnsigned != 0:
			return uint64(0)
		case u.Info()&types.IsInteger != 0:
			return int64(0)
		case u.Info()&types.IsFloat != 0:
			return float64(0)
		}
		return nil
	case *types.Struct:
		sv := &StructVal{f: make([]any, u.NumFields())}
		for i := range sv.f {
			sv.f[i] = zero(u.Field(i).Type())
		}
		return sv
	case *types.Array:
		av := &ArrayVal{e: make([]any, u.Len())}
		for i := range av.e {
			av.e[i] = zero(u.Elem())
		}
		return av
	}
	return nil
}

// copyVal gives value semantics to structs and arrays.
func copyVal(v any) any {
	switch x := v.(type) {
	case *StructVal:
		n := &StructVal{f: make([]any, len(x.f))}
		for i, f := range x.f {
			n.f[i] = copyVal(f)
		}
		return n
	case *ArrayVal:
		n := &ArrayVal{e: make([]any, len(x.e))}
		for i, e := range x.e {
			n.e[i] = copyVal(e)
		}
		return n
	}
	return v
}

func typeKey(t types.Type) string { return types.TypeString(t, nil) }

// keyOf turns a value into a comparable Go key for maps.
func keyOf(v any) any {
	switch x := v.(type) {
	case *StructVal:
		parts := make([]string, len(x.f))
		for i, f := range x.f {
			parts[i] = fmt.Sprintf("%T:%v", keyOf(f), keyOf(f))
		}
		return "S{" + strings.Join(parts, ",") + "}"
	case *ArrayVal:
		parts := make([]string, len(x.e))
		for i, f := range x.e {
			parts[i] = fmt.Sprintf("%T:%v", keyOf(f), keyOf(f))
		}
		return "A[" + strings.Join(parts, ",") + "]"
	case Iface:
		return [2]any{typeKey(x.T), keyOf(x.V)}
	}
	return v
}

func valEqual(a, b any) bool {
	switch x := a.(type) {
	case *StructVal:
		y, ok := b.(*StructVal)
		if !ok || len(x.f) != len(y.f) {
			return false
		}
		for i := range x.f {
			if !valEqual(x.f[i], y.f[i]) {
				return false
			}
		}
		return true
	case *ArrayVal:
		y, ok := b.(*ArrayVal)
		if !ok || len(x.e) != len(y.e) {
			return false
		}
		for i := range x.e {
			if !valEqual(x.e[i], y.e[i]) {
				return false
			}
		}
		return true
	case Iface:
		y, ok := b.(Iface)
		if !ok {
			return false
		}
		if !types.Identical(x.T, y.T) {
			return false
		}
		if !types.Comparable(x.T) {
			panic(rtErr("runtime error: comparing uncomparable type " + types.TypeString(x.T, qual)))
		}
		return valEqual(x.V, y.V)
	case *ChanVal:
		y, ok := b.(*ChanVal)
		return ok && x == y
	case *Closure:
		return false
	}
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a == b
}

func qual(p *types.Package) string { return p.Name() }
