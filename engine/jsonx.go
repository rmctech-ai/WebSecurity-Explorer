package main

import (
	"bytes"
	"encoding/json"
	"go/types"
	"reflect"
	"strconv"
	"strings"
	"unicode"
)

type jsonTag struct {
	name      string
	omitEmpty bool
	skip      bool
	asString  bool
}

func parseTag(f *types.Var, tag string) jsonTag {
	t := reflect.StructTag(tag).Get("json")
	if t == "-" {
		return jsonTag{skip: true}
	}
	parts := strings.Split(t, ",")
	jt := jsonTag{name: parts[0]}
	if jt.name == "" {
		jt.name = f.Name()
	}
	for _, p := range parts[1:] {
		if p == "omitempty" {
			jt.omitEmpty = true
		}
		if p == "string" {
			jt.asString = true
		}
	}
	return jt
}

// toPlain converts an interpreted value into plain Go data for encoding/json.
func (g *G) toPlain(v any, t types.Type) (any, string) {
	if iv, ok := v.(Iface); ok {
		v, t = iv.V, iv.T
	}
	if t == nil || v == nil {
		if t != nil {
			switch under(t).(type) {
			case *types.Slice, *types.Map, *types.Pointer, *types.Interface:
				return nil, ""
			}
		} else {
			return nil, ""
		}
	}
	switch u := under(t).(type) {
	case *types.Basic:
		switch x := v.(type) {
		case int64:
			return json.Number(strconv.FormatInt(x, 10)), ""
		case uint64:
			return json.Number(strconv.FormatUint(x, 10)), ""
		case float64:
			b, _ := json.Marshal(x)
			return json.Number(string(b)), ""
		}
		return v, ""
	case *types.Pointer:
		return g.toPlain(v.(Ptr).load(), u.Elem())
	case *types.Struct:
		sv := v.(*StructVal)
		obj := orderedObj{}
		for i := 0; i < u.NumFields(); i++ {
			f := u.Field(i)
			if !f.Exported() {
				continue
			}
			tag := parseTag(f, u.Tag(i))
			if tag.skip {
				continue
			}
			if tag.omitEmpty && isEmptyJSON(sv.f[i], f.Type()) {
				continue
			}
			pv, err := g.toPlain(sv.f[i], f.Type())
			if err != "" {
				return nil, err
			}
			obj = append(obj, kv{tag.name, pv})
		}
		return obj, ""
	case *types.Slice:
		if isByteSlice(t) {
			return byteSlice(v), ""
		}
		vals := sliceVals(v)
		out := make([]any, len(vals))
		for i, e := range vals {
			pv, err := g.toPlain(e, u.Elem())
			if err != "" {
				return nil, err
			}
			out[i] = pv
		}
		return out, ""
	case *types.Array:
		vals := v.(*ArrayVal).e
		out := make([]any, len(vals))
		for i, e := range vals {
			out[i], _ = g.toPlain(e, u.Elem())
		}
		return out, ""
	case *types.Map:
		obj := orderedObj{}
		for _, e := range sortedEntries(v.(*MapVal)) {
			pv, err := g.toPlain(e.v, u.Elem())
			if err != "" {
				return nil, err
			}
			k := e.k
			if iv, ok := k.(Iface); ok {
				k = iv.V
			}
			ks := ""
			switch kk := k.(type) {
			case string:
				ks = kk
			case int64:
				ks = strconv.FormatInt(kk, 10)
			case uint64:
				ks = strconv.FormatUint(kk, 10)
			default:
				return nil, "json: unsupported type: " + types.TypeString(t, qual)
			}
			obj = append(obj, kv{ks, pv})
		}
		sortObj(obj)
		return obj, ""
	case *types.Interface:
		return g.toPlain(v, nil)
	case *types.Chan, *types.Signature:
		return nil, "json: unsupported type: " + types.TypeString(t, qual)
	}
	return v, ""
}

func isEmptyJSON(v any, t types.Type) bool {
	if v == nil {
		return true
	}
	switch x := v.(type) {
	case int64:
		return x == 0
	case uint64:
		return x == 0
	case float64:
		return x == 0
	case string:
		return x == ""
	case bool:
		return !x
	case *SliceVal:
		return x.len == 0
	case *MapVal:
		return len(x.m) == 0
	case *ArrayVal:
		return len(x.e) == 0
	}
	return false
}

type kv struct {
	k string
	v any
}
type orderedObj []kv

func sortObj(o orderedObj) {
	for i := 1; i < len(o); i++ {
		for j := i; j > 0 && o[j].k < o[j-1].k; j-- {
			o[j], o[j-1] = o[j-1], o[j]
		}
	}
}

func (o orderedObj) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, e := range o {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(e.k)
		b.Write(kb)
		b.WriteByte(':')
		vb, err := json.Marshal(e.v)
		if err != nil {
			return nil, err
		}
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func (g *G) jsonMarshal(v any, prefix, indent string) ([]byte, string) {
	pv, e := g.toPlain(v, nil)
	if e != "" {
		return nil, e
	}
	b, err := json.Marshal(pv)
	if err != nil {
		return nil, err.Error()
	}
	if indent != "" || prefix != "" {
		var out bytes.Buffer
		json.Indent(&out, b, prefix, indent)
		return out.Bytes(), ""
	}
	return b, ""
}

// jsonUnmarshal decodes into the interpreted value behind pointer target.
func (g *G) jsonUnmarshal(data []byte, target any) string {
	iv, ok := target.(Iface)
	if !ok || iv.V == nil {
		return "json: Unmarshal(nil)"
	}
	pt, ok := iv.T.(*types.Pointer)
	if !ok {
		return "json: Unmarshal(non-pointer " + types.TypeString(iv.T, qual) + ")"
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw any
	if err := dec.Decode(&raw); err != nil {
		return err.Error()
	}
	p := iv.V.(Ptr)
	nv, err := g.fromPlain(raw, pt.Elem(), p.load())
	if err != "" {
		return err
	}
	p.store(nv)
	return ""
}

func (g *G) fromPlain(raw any, t types.Type, cur any) (any, string) {
	if raw == nil {
		switch under(t).(type) {
		case *types.Slice, *types.Map, *types.Pointer, *types.Interface:
			return nil, ""
		}
		return cur, ""
	}
	switch u := under(t).(type) {
	case *types.Basic:
		switch x := raw.(type) {
		case json.Number:
			if u.Info()&types.IsFloat != 0 {
				f, _ := x.Float64()
				return f, ""
			}
			if u.Info()&types.IsUnsigned != 0 {
				n, err := strconv.ParseUint(string(x), 10, 64)
				if err != nil {
					return nil, "json: cannot unmarshal number " + string(x) + " into Go value of type " + types.TypeString(t, qual)
				}
				return wrapInt(n, t), ""
			}
			if u.Info()&types.IsInteger != 0 {
				n, err := strconv.ParseInt(string(x), 10, 64)
				if err != nil {
					return nil, "json: cannot unmarshal number " + string(x) + " into Go value of type " + types.TypeString(t, qual)
				}
				return wrapInt(n, t), ""
			}
			return nil, "json: cannot unmarshal number into Go value of type " + types.TypeString(t, qual)
		case string:
			if u.Info()&types.IsString != 0 {
				return x, ""
			}
			return nil, "json: cannot unmarshal string into Go value of type " + types.TypeString(t, qual)
		case bool:
			if u.Info()&types.IsBoolean != 0 {
				return x, ""
			}
			return nil, "json: cannot unmarshal bool into Go value of type " + types.TypeString(t, qual)
		}
		return nil, "json: cannot unmarshal into Go value of type " + types.TypeString(t, qual)
	case *types.Struct:
		obj, ok := raw.(map[string]any)
		if !ok {
			return nil, "json: cannot unmarshal into Go value of type " + types.TypeString(t, qual)
		}
		sv, _ := cur.(*StructVal)
		if sv == nil {
			sv = zero(t).(*StructVal)
		}
		for i := 0; i < u.NumFields(); i++ {
			f := u.Field(i)
			if !f.Exported() {
				continue
			}
			tag := parseTag(f, u.Tag(i))
			if tag.skip {
				continue
			}
			var val any
			found := false
			for k, v := range obj {
				if k == tag.name {
					val, found = v, true
					break
				}
			}
			if !found {
				for k, v := range obj {
					if strings.EqualFold(k, tag.name) {
						val, found = v, true
						break
					}
				}
			}
			if !found {
				continue
			}
			nv, err := g.fromPlain(val, f.Type(), sv.f[i])
			if err != "" {
				return nil, err
			}
			sv.f[i] = nv
		}
		return sv, ""
	case *types.Slice:
		arr, ok := raw.([]any)
		if !ok {
			return nil, "json: cannot unmarshal into Go value of type " + types.TypeString(t, qual)
		}
		out := make([]any, len(arr))
		for i, e := range arr {
			v, err := g.fromPlain(e, u.Elem(), zero(u.Elem()))
			if err != "" {
				return nil, err
			}
			out[i] = v
		}
		return &SliceVal{arr: &out, len: len(out), cap: len(out)}, ""
	case *types.Map:
		obj, ok := raw.(map[string]any)
		if !ok {
			return nil, "json: cannot unmarshal into Go value of type " + types.TypeString(t, qual)
		}
		mv, _ := cur.(*MapVal)
		if mv == nil {
			mv = &MapVal{m: map[any]*mapEntry{}, keyT: u.Key()}
		}
		for k, e := range obj {
			v, err := g.fromPlain(e, u.Elem(), zero(u.Elem()))
			if err != "" {
				return nil, err
			}
			var key any = k
			if isInterface(u.Key()) {
				key = Iface{T: types.Typ[types.String], V: k}
			}
			mv.m[keyOf(key)] = &mapEntry{key, v}
		}
		return mv, ""
	case *types.Pointer:
		var inner any
		if p, ok := cur.(Ptr); ok {
			inner = p.load()
		}
		v, err := g.fromPlain(raw, u.Elem(), inner)
		if err != "" {
			return nil, err
		}
		return Ptr{cell: &Cell{v: v}}, ""
	case *types.Interface:
		return g.plainToIface(raw), ""
	}
	return nil, "json: unsupported type " + types.TypeString(t, qual)
}

var anyT = types.NewInterfaceType(nil, nil)

func (g *G) plainToIface(raw any) any {
	switch x := raw.(type) {
	case nil:
		return nil
	case string:
		return Iface{T: types.Typ[types.String], V: x}
	case bool:
		return Iface{T: types.Typ[types.Bool], V: x}
	case json.Number:
		f, _ := x.Float64()
		return Iface{T: types.Typ[types.Float64], V: f}
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = g.plainToIface(e)
		}
		return Iface{T: types.NewSlice(anyT), V: &SliceVal{arr: &out, len: len(out), cap: len(out)}}
	case map[string]any:
		mv := &MapVal{m: map[any]*mapEntry{}, keyT: types.Typ[types.String]}
		for k, e := range x {
			mv.m[k] = &mapEntry{k, g.plainToIface(e)}
		}
		return Iface{T: types.NewMap(types.Typ[types.String], anyT), V: mv}
	}
	return nil
}

var _ = unicode.IsUpper
