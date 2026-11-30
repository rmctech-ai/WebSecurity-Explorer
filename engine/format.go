package main

import (
	"fmt"
	"go/types"
	"strconv"
	"strings"
	"unicode/utf8"
)

// fmtSpec is one parsed % directive.
type fmtSpec struct {
	plus, minus, sharp, space, zero bool
	wid, prec                       int
	hasWid, hasPrec                 bool
	verb                            rune
}

func (s fmtSpec) str() string {
	b := "%"
	if s.plus {
		b += "+"
	}
	if s.minus {
		b += "-"
	}
	if s.sharp {
		b += "#"
	}
	if s.space {
		b += " "
	}
	if s.zero {
		b += "0"
	}
	if s.hasWid {
		b += strconv.Itoa(s.wid)
	}
	if s.hasPrec {
		b += "." + strconv.Itoa(s.prec)
	}
	return b + string(s.verb)
}

// arg is a value plus its dynamic type.
type arg struct {
	v any
	t types.Type
}

func unbox(v any) arg {
	if iv, ok := v.(Iface); ok {
		return arg{iv.V, iv.T}
	}
	return arg{v, nil}
}

// sprint mimics fmt.Sprint / Sprintln.
func (g *G) sprint(vals []any, ln bool) string {
	var b strings.Builder
	prevString := false
	for i, v := range vals {
		a := unbox(v)
		isStr := a.t != nil && isStringType(a.t)
		if i > 0 && (ln || (!isStr && !prevString)) {
			b.WriteByte(' ')
		}
		b.WriteString(g.formatArg(a, fmtSpec{verb: 'v'}, 0))
		prevString = isStr
	}
	if ln {
		b.WriteByte('\n')
	}
	return b.String()
}

func isStringType(t types.Type) bool {
	b, ok := t.(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

func (g *G) sprintf(format string, vals []any) string {
	var b strings.Builder
	ai := 0
	for i := 0; i < len(format); {
		c := format[i]
		if c != '%' {
			b.WriteByte(c)
			i++
			continue
		}
		i++
		if i >= len(format) {
			b.WriteString("%!(NOVERB)")
			break
		}
		var sp fmtSpec
	flags:
		for i < len(format) {
			switch format[i] {
			case '+':
				sp.plus = true
			case '-':
				sp.minus = true
			case '#':
				sp.sharp = true
			case ' ':
				sp.space = true
			case '0':
				sp.zero = true
			default:
				break flags
			}
			i++
		}
		if i < len(format) && format[i] == '*' {
			if ai < len(vals) {
				sp.wid, sp.hasWid = int(toInt(unbox(vals[ai]).v)), true
				ai++
			}
			i++
		}
		for i < len(format) && format[i] >= '0' && format[i] <= '9' {
			sp.wid = sp.wid*10 + int(format[i]-'0')
			sp.hasWid = true
			i++
		}
		if i < len(format) && format[i] == '.' {
			i++
			sp.hasPrec = true
			if i < len(format) && format[i] == '*' {
				if ai < len(vals) {
					sp.prec = int(toInt(unbox(vals[ai]).v))
					ai++
				}
				i++
			}
			for i < len(format) && format[i] >= '0' && format[i] <= '9' {
				sp.prec = sp.prec*10 + int(format[i]-'0')
				i++
			}
		}
		if i >= len(format) {
			b.WriteString("%!(NOVERB)")
			break
		}
		r, size := utf8.DecodeRuneInString(format[i:])
		i += size
		sp.verb = r
		if r == '%' {
			b.WriteByte('%')
			continue
		}
		if ai >= len(vals) {
			b.WriteString("%!" + string(r) + "(MISSING)")
			continue
		}
		a := unbox(vals[ai])
		ai++
		if r == 'w' {
			sp.verb = 'v'
		}
		b.WriteString(g.formatArg(a, sp, 0))
	}
	if ai < len(vals) {
		b.WriteString("%!(EXTRA ")
		for k, v := range vals[ai:] {
			if k > 0 {
				b.WriteString(", ")
			}
			a := unbox(v)
			b.WriteString(g.typeName(a.t) + "=" + g.formatArg(a, fmtSpec{verb: 'v'}, 0))
		}
		b.WriteString(")")
	}
	return b.String()
}

func (g *G) typeName(t types.Type) string {
	if t == nil {
		return "<nil>"
	}
	return typeStr(t)
}

// typeStr prints a type the way the Go runtime does (%T).
func typeStr(t types.Type) string {
	switch x := t.(type) {
	case *types.Alias:
		return typeStr(types.Unalias(x))
	case *types.Basic:
		switch x.Kind() {
		case types.Byte:
			return "uint8"
		case types.Rune:
			return "int32"
		}
		if x.Kind() == types.UnsafePointer {
			return "unsafe.Pointer"
		}
		return x.Name()
	case *types.Named:
		s := x.Obj().Name()
		if x.Obj().Pkg() != nil {
			s = x.Obj().Pkg().Name() + "." + s
		}
		if ta := x.TypeArgs(); ta != nil && ta.Len() > 0 {
			parts := make([]string, ta.Len())
			for i := range parts {
				parts[i] = typeStr(ta.At(i))
			}
			s += "[" + strings.Join(parts, ",") + "]"
		}
		return s
	case *types.Pointer:
		return "*" + typeStr(x.Elem())
	case *types.Slice:
		return "[]" + typeStr(x.Elem())
	case *types.Array:
		return fmt.Sprintf("[%d]%s", x.Len(), typeStr(x.Elem()))
	case *types.Map:
		return "map[" + typeStr(x.Key()) + "]" + typeStr(x.Elem())
	case *types.Chan:
		switch x.Dir() {
		case types.SendOnly:
			return "chan<- " + typeStr(x.Elem())
		case types.RecvOnly:
			return "<-chan " + typeStr(x.Elem())
		}
		return "chan " + typeStr(x.Elem())
	case *types.Signature:
		ps := make([]string, x.Params().Len())
		for i := range ps {
			pt := x.Params().At(i).Type()
			if x.Variadic() && i == len(ps)-1 {
				ps[i] = "..." + typeStr(pt.(*types.Slice).Elem())
			} else {
				ps[i] = typeStr(pt)
			}
		}
		s := "func(" + strings.Join(ps, ", ") + ")"
		rs := make([]string, x.Results().Len())
		for i := range rs {
			rs[i] = typeStr(x.Results().At(i).Type())
		}
		if len(rs) == 1 {
			s += " " + rs[0]
		} else if len(rs) > 1 {
			s += " (" + strings.Join(rs, ", ") + ")"
		}
		return s
	case *types.Interface:
		if x.NumMethods() == 0 && x.NumEmbeddeds() == 0 {
			return "interface {}"
		}
		ms := make([]string, x.NumMethods())
		for i := range ms {
			ms[i] = x.Method(i).Name() + strings.TrimPrefix(typeStr(x.Method(i).Type()), "func")
		}
		return "interface { " + strings.Join(ms, "; ") + " }"
	case *types.Struct:
		fs := make([]string, x.NumFields())
		for i := range fs {
			fs[i] = x.Field(i).Name() + " " + typeStr(x.Field(i).Type())
		}
		return "struct { " + strings.Join(fs, "; ") + " }"
	}
	return types.TypeString(t, qual)
}

func pad(s string, sp fmtSpec) string {
	if !sp.hasWid {
		return s
	}
	n := utf8.RuneCountInString(s)
	if n >= sp.wid {
		return s
	}
	p := strings.Repeat(" ", sp.wid-n)
	if sp.minus {
		return s + p
	}
	return p + s
}

func (g *G) formatArg(a arg, sp fmtSpec, depth int) string {
	if sp.verb == 'T' {
		return pad(g.typeName(a.t), sp)
	}
	if a.t == nil {
		if sp.verb == 'v' || sp.verb == 's' {
			return pad("<nil>", sp)
		}
		return "%!" + string(sp.verb) + "(<nil>)"
	}
	if sp.verb == 'p' {
		return g.addr(a.v)
	}
	// Error() / String() methods (not for %T, %p, and not for %#v)
	if !sp.sharp && strings.ContainsRune("vsxXq", sp.verb) {
		if s, ok := g.callStringer(a); ok {
			return g.formatLeaf(s, types.Typ[types.String], sp)
		}
	}
	t := a.t
	switch u := under(t).(type) {
	case *types.Basic:
		return g.formatLeaf(a.v, t, sp)
	case *types.Pointer:
		if a.v == nil {
			if sp.verb == 'v' || sp.verb == 's' {
				return pad("<nil>", sp)
			}
			return pad("0x0", sp)
		}
		if depth == 0 && (sp.verb == 'v' || sp.verb == 's' || sp.verb == 'd') {
			switch under(u.Elem()).(type) {
			case *types.Struct, *types.Slice, *types.Array, *types.Map:
				return "&" + g.formatArg(arg{a.v.(Ptr).load(), u.Elem()}, sp, depth+1)
			}
		}
		return g.addr(a.v)
	case *types.Struct:
		sv := a.v.(*StructVal)
		var b strings.Builder
		if sp.sharp {
			b.WriteString(g.typeName(t))
		}
		b.WriteByte('{')
		for i, f := range sv.f {
			if i > 0 {
				if sp.sharp {
					b.WriteString(", ")
				} else {
					b.WriteByte(' ')
				}
			}
			if sp.plus || sp.sharp {
				b.WriteString(u.Field(i).Name() + ":")
			}
			b.WriteString(g.formatArg(g.fieldArg(f, u.Field(i).Type()), sp, depth+1))
		}
		b.WriteByte('}')
		return b.String()
	case *types.Slice, *types.Array:
		var elems []any
		var et types.Type
		if s, ok := u.(*types.Slice); ok {
			et = s.Elem()
			if a.v != nil {
				sv := a.v.(*SliceVal)
				elems = (*sv.arr)[sv.off : sv.off+sv.len]
			}
			if isByteT(et) && strings.ContainsRune("sxXq", sp.verb) {
				bs := make([]byte, len(elems))
				for i, e := range elems {
					bs[i] = byte(e.(uint64))
				}
				return fmt.Sprintf(sp.str(), bs)
			}
			if sp.sharp && a.v == nil {
				return g.typeName(t) + "(nil)"
			}
		} else {
			ar := u.(*types.Array)
			et = ar.Elem()
			elems = a.v.(*ArrayVal).e
			if isByteT(et) && strings.ContainsRune("xX", sp.verb) {
				bs := make([]byte, len(elems))
				for i, e := range elems {
					bs[i] = byte(e.(uint64))
				}
				return fmt.Sprintf(sp.str(), bs)
			}
		}
		var b strings.Builder
		if sp.sharp {
			b.WriteString(g.typeName(t) + "{")
		} else {
			b.WriteByte('[')
		}
		for i, e := range elems {
			if i > 0 {
				if sp.sharp {
					b.WriteString(", ")
				} else {
					b.WriteByte(' ')
				}
			}
			b.WriteString(g.formatArg(g.fieldArg(e, et), sp, depth+1))
		}
		if sp.sharp {
			b.WriteByte('}')
		} else {
			b.WriteByte(']')
		}
		return b.String()
	case *types.Map:
		var b strings.Builder
		if sp.sharp {
			if a.v == nil {
				return g.typeName(t) + "(nil)"
			}
			b.WriteString(g.typeName(t) + "{")
		} else {
			b.WriteString("map[")
		}
		if a.v != nil {
			for i, e := range sortedEntries(a.v.(*MapVal)) {
				if i > 0 {
					if sp.sharp {
						b.WriteString(", ")
					} else {
						b.WriteByte(' ')
					}
				}
				b.WriteString(g.formatArg(g.fieldArg(e.k, u.Key()), sp, depth+1))
				b.WriteByte(':')
				b.WriteString(g.formatArg(g.fieldArg(e.v, u.Elem()), sp, depth+1))
			}
		}
		if sp.sharp {
			b.WriteByte('}')
		} else {
			b.WriteByte(']')
		}
		return b.String()
	case *types.Interface:
		return g.formatArg(unbox(a.v), sp, depth)
	case *types.Chan, *types.Signature:
		if a.v == nil {
			return pad("<nil>", sp)
		}
		return g.addr(a.v)
	}
	return fmt.Sprint(a.v)
}

func isByteT(t types.Type) bool {
	b, ok := under(t).(*types.Basic)
	return ok && b.Kind() == types.Uint8
}

func (g *G) fieldArg(v any, t types.Type) arg {
	if isInterface(t) {
		if v == nil {
			return arg{nil, nil}
		}
		return unbox(v)
	}
	return arg{v, t}
}

func (g *G) addr(v any) string {
	g.it.mu.Lock()
	defer g.it.mu.Unlock()
	if g.it.ptrAddr == nil {
		g.it.ptrAddr = map[any]uintptr{}
	}
	k := keyForAddr(v)
	if a, ok := g.it.ptrAddr[k]; ok {
		return fmt.Sprintf("0x%x", a)
	}
	a := uintptr(0xc000010000 + 0x10*len(g.it.ptrAddr))
	g.it.ptrAddr[k] = a
	return fmt.Sprintf("0x%x", a)
}

func keyForAddr(v any) any {
	switch x := v.(type) {
	case Ptr:
		return x
	case *ChanVal:
		return x
	case *Closure:
		return x.id
	case *SliceVal:
		return x.arr
	case *MapVal:
		return x
	}
	return fmt.Sprint(v)
}

func (g *G) callStringer(a arg) (string, bool) {
	if a.t == nil {
		return "", false
	}
	for _, name := range []string{"Error", "String"} {
		ms := types.NewMethodSet(a.t)
		for i := 0; i < ms.Len(); i++ {
			f := ms.At(i).Obj().(*types.Func)
			if f.Name() != name {
				continue
			}
			sig := f.Type().(*types.Signature)
			if sig.Params().Len() != 0 || sig.Results().Len() != 1 || !isStringType(sig.Results().At(0).Type()) {
				continue
			}
			if p, ok := a.t.(*types.Pointer); ok && a.v == nil {
				_ = p
				// fmt catches nil-pointer panics in String methods
				return "<nil>", true
			}
			m := g.dynMethod(Iface{T: a.t, V: a.v}, name)
			r := g.call(m, nil)
			return r[0].(string), true
		}
	}
	return "", false
}

func (g *G) formatLeaf(v any, t types.Type, sp fmtSpec) string {
	b, _ := under(t).(*types.Basic)
	var gv any = v
	if b != nil {
		switch b.Kind() {
		case types.Int8:
			gv = int8(toInt(v))
		case types.Int16:
			gv = int16(toInt(v))
		case types.Int32:
			gv = int32(toInt(v))
		case types.Int, types.Int64:
			gv = int(toInt(v))
		case types.Uint8:
			gv = uint8(v.(uint64))
		case types.Uint16:
			gv = uint16(v.(uint64))
		case types.Uint32:
			gv = uint32(v.(uint64))
		case types.Uint, types.Uint64, types.Uintptr:
			gv = v.(uint64)
		case types.Float32:
			gv = float32(v.(float64))
		}
	}
	if sp.verb == 'v' && sp.sharp {
		if s, ok := gv.(string); ok {
			return strconv.Quote(s)
		}
	}
	s := fmt.Sprintf(sp.str(), gv)
	// fix type names in bad-verb messages: %!d(string=hi)
	return s
}
