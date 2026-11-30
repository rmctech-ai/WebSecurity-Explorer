package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"math"
	"reflect"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const maxSteps = 30_000_000
const maxOut = 200_000

type Scope struct {
	vars   map[types.Object]*Cell
	parent *Scope
}

func newScope(p *Scope) *Scope { return &Scope{vars: map[types.Object]*Cell{}, parent: p} }

func (s *Scope) lookup(o types.Object) *Cell {
	for x := s; x != nil; x = x.parent {
		if c, ok := x.vars[o]; ok {
			return c
		}
	}
	return nil
}

type Interp struct {
	fset    *token.FileSet
	info    *types.Info
	decls   map[*types.Func]*ast.FuncDecl
	globals *Scope
	natives map[string]func(g *G, args []any) []any
	pkgs    map[string]*types.Package
	initOrder []pkgInit
	exitCode int
	mainWait string

	mu      sync.Mutex
	out     strings.Builder
	steps   int64
	done    chan struct{}
	halted  int32
	failure string // set by first fatal panic

	live, blocked, sleeping int32
	nextG                   int32
	ptrAddr                 map[any]uintptr
	closureID               int32
}

type G struct {
	it      *Interp
	id      int32
	panicV  *goPanic // current panic while running defers
	recovered bool
}

type goPanic struct {
	val     any // Iface or error message
	msg     string
	runtime bool
	pos     string
}

type haltSignal struct{}

func rtErr(msg string) *goPanic { return &goPanic{msg: msg, runtime: true} }

type frame struct {
	named  []*Cell
	ret    []any
	defers []func()
	tmap   map[*types.TypeParam]types.Type
	sig    *types.Signature
}

type ctrl int

const (
	cNone ctrl = iota
	cBreak
	cContinue
	cReturn
	cFall
)

func (it *Interp) write(s string) {
	it.mu.Lock()
	if it.out.Len() < maxOut {
		it.out.WriteString(s)
		if it.out.Len() >= maxOut {
			it.out.WriteString("\n... output truncated ...\n")
		}
	}
	it.mu.Unlock()
}

func (g *G) tick() {
	if atomic.LoadInt32(&g.it.halted) != 0 {
		panic(haltSignal{})
	}
	if atomic.AddInt64(&g.it.steps, 1) > maxSteps {
		g.it.fatal("program ran too long (possible infinite loop). The playground stops after ~30 million steps.")
		panic(haltSignal{})
	}
}

func (it *Interp) fatal(msg string) {
	it.mu.Lock()
	if it.failure == "" {
		it.failure = msg
	}
	it.mu.Unlock()
	if atomic.CompareAndSwapInt32(&it.halted, 0, 1) {
		close(it.done)
	}
}

func (it *Interp) pos(n ast.Node) string {
	if n == nil {
		return ""
	}
	p := it.fset.Position(n.Pos())
	return fmt.Sprintf("prog.go:%d", p.Line)
}

// ---------------- types at runtime ----------------

func (g *G) subst(t types.Type, fr *frame) types.Type {
	if fr == nil || len(fr.tmap) == 0 || t == nil {
		return t
	}
	return substT(t, fr.tmap)
}

func substT(t types.Type, m map[*types.TypeParam]types.Type) types.Type {
	switch x := t.(type) {
	case *types.TypeParam:
		if r, ok := m[x]; ok {
			return r
		}
		return t
	case *types.Pointer:
		e := substT(x.Elem(), m)
		if e != x.Elem() {
			return types.NewPointer(e)
		}
	case *types.Slice:
		e := substT(x.Elem(), m)
		if e != x.Elem() {
			return types.NewSlice(e)
		}
	case *types.Array:
		e := substT(x.Elem(), m)
		if e != x.Elem() {
			return types.NewArray(e, x.Len())
		}
	case *types.Map:
		k, v := substT(x.Key(), m), substT(x.Elem(), m)
		if k != x.Key() || v != x.Elem() {
			return types.NewMap(k, v)
		}
	case *types.Chan:
		e := substT(x.Elem(), m)
		if e != x.Elem() {
			return types.NewChan(x.Dir(), e)
		}
	case *types.Named:
		ta := x.TypeArgs()
		if ta != nil && ta.Len() > 0 {
			args := make([]types.Type, ta.Len())
			changed := false
			for i := 0; i < ta.Len(); i++ {
				args[i] = substT(ta.At(i), m)
				if args[i] != ta.At(i) {
					changed = true
				}
			}
			if changed {
				if n, err := types.Instantiate(nil, x.Origin(), args, false); err == nil {
					return n
				}
			}
		}
	}
	return t
}

func (g *G) typeOf(e ast.Expr, fr *frame) types.Type {
	tv, ok := g.it.info.Types[e]
	if !ok {
		if id, ok2 := e.(*ast.Ident); ok2 {
			if o := g.it.info.ObjectOf(id); o != nil {
				return g.subst(o.Type(), fr)
			}
		}
		return nil
	}
	return g.subst(defaultType(tv.Type), fr)
}

// toIface converts v of static type from into a value suitable for a slot of type to.
func (g *G) convertTo(v any, from, to types.Type) any {
	if to == nil {
		return v
	}
	if isInterface(to) {
		if from == nil || isInterface(from) {
			return v
		}
		if b, ok := from.(*types.Basic); ok && b.Kind() == types.UntypedNil {
			return nil
		}
		return Iface{T: defaultType(from), V: copyVal(v)}
	}
	return copyVal(v)
}

func (g *G) evalTo(e ast.Expr, to types.Type, sc *Scope, fr *frame) any {
	v := g.eval(e, sc, fr)
	return g.convertTo(v, g.typeOf(e, fr), to)
}

// ---------------- constants ----------------

func constVal(cv constant.Value, t types.Type) any {
	t = defaultType(t)
	switch cv.Kind() {
	case constant.Bool:
		return constant.BoolVal(cv)
	case constant.String:
		return constant.StringVal(cv)
	}
	if isFloat(t) {
		f, _ := constant.Float64Val(constant.ToFloat(cv))
		return wrapInt(f, t)
	}
	if isUnsigned(t) {
		u, _ := constant.Uint64Val(constant.ToInt(cv))
		return u
	}
	if isInteger(t) {
		i, _ := constant.Int64Val(constant.ToInt(cv))
		return i
	}
	if isInterface(t) || t == nil {
		switch cv.Kind() {
		case constant.Int:
			i, _ := constant.Int64Val(cv)
			return i
		case constant.Float:
			f, _ := constant.Float64Val(cv)
			return f
		}
	}
	if f, ok := constant.Float64Val(constant.ToFloat(cv)); ok {
		return f
	}
	return nil
}

// ---------------- expressions ----------------

func (g *G) eval(e ast.Expr, sc *Scope, fr *frame) any {
	g.tick()
	if tv, ok := g.it.info.Types[e]; ok && tv.Value != nil {
		return constVal(tv.Value, g.subst(tv.Type, fr))
	}
	switch x := e.(type) {
	case *ast.ParenExpr:
		return g.eval(x.X, sc, fr)
	case *ast.Ident:
		return g.evalIdent(x, sc, fr)
	case *ast.BasicLit:
		return constVal(constant.MakeFromLiteral(x.Value, x.Kind, 0), g.typeOf(x, fr))
	case *ast.CompositeLit:
		return g.compositeLit(x, g.typeOf(x, fr), sc, fr)
	case *ast.FuncLit:
		return &Closure{lit: x, env: sc, tmap: fr.tmap, id: int(atomic.AddInt32(&g.it.closureID, 1))}
	case *ast.SelectorExpr:
		return g.selector(x, sc, fr)
	case *ast.IndexExpr:
		return g.index(x, sc, fr, false)[0]
	case *ast.IndexListExpr:
		return g.eval(x.X, sc, fr) // generic func instantiation f[int, string]
	case *ast.SliceExpr:
		return g.sliceExpr(x, sc, fr)
	case *ast.StarExpr:
		p := g.eval(x.X, sc, fr)
		if p == nil {
			panic(rtErr("runtime error: invalid memory address or nil pointer dereference"))
		}
		return p.(Ptr).load()
	case *ast.UnaryExpr:
		return g.unary(x, sc, fr)
	case *ast.BinaryExpr:
		return g.binary(x, sc, fr)
	case *ast.CallExpr:
		r := g.callExpr(x, sc, fr)
		if len(r) == 0 {
			return nil
		}
		return r[0]
	case *ast.TypeAssertExpr:
		return g.typeAssert(x, sc, fr, false)[0]
	case *ast.KeyValueExpr:
		return g.eval(x.Value, sc, fr)
	}
	panic(rtErr(fmt.Sprintf("playground: unsupported expression %T", e)))
}

func (g *G) evalIdent(x *ast.Ident, sc *Scope, fr *frame) any {
	o := g.it.info.Uses[x]
	if o == nil {
		o = g.it.info.Defs[x]
	}
	switch ob := o.(type) {
	case *types.Var:
		c := sc.lookup(ob)
		if c == nil {
			c = g.it.globals.lookup(ob)
		}
		if c == nil {
			panic(rtErr("playground: unknown variable " + x.Name))
		}
		return c.v
	case *types.Func:
		return g.funcValue(ob, fr)
	case *types.Nil:
		return nil
	case *types.Const:
		return constVal(ob.Val(), g.subst(ob.Type(), fr))
	case *types.Builtin:
		return &Closure{name: "builtin." + ob.Name()}
	}
	if x.Name == "true" {
		return true
	}
	if x.Name == "false" {
		return false
	}
	panic(rtErr("playground: cannot evaluate " + x.Name))
}

func (g *G) funcValue(f *types.Func, fr *frame) any {
	orig := f.Origin()
	pkg := ""
	if orig.Pkg() != nil {
		pkg = orig.Pkg().Path()
	}
	if d, ok := g.it.decls[orig]; ok && d.Body != nil {
		return &Closure{decl: d, env: g.it.globals, name: pkg + "." + f.Name()}
	}
	key := pkg + "." + f.Name()
	if sig, ok := f.Type().(*types.Signature); ok && sig.Recv() != nil {
		key = pkg + "." + recvName(sig.Recv().Type()) + "." + f.Name()
	}
	if n, ok := g.it.natives[key]; ok {
		return &Closure{native: n, name: key}
	}
	panic(rtErr("playground: " + key + " is not available in the browser playground"))
}

func recvName(t types.Type) string {
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	if n, ok := t.(*types.Named); ok {
		return n.Obj().Name()
	}
	return types.TypeString(t, nil)
}

func (g *G) compositeLit(x *ast.CompositeLit, t types.Type, sc *Scope, fr *frame) any {
	switch u := under(t).(type) {
	case *types.Struct:
		sv := zero(t).(*StructVal)
		for i, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				name := kv.Key.(*ast.Ident).Name
				for j := 0; j < u.NumFields(); j++ {
					if u.Field(j).Name() == name {
						sv.f[j] = g.evalTo(kv.Value, g.subst(u.Field(j).Type(), fr), sc, fr)
					}
				}
			} else {
				sv.f[i] = g.evalTo(el, g.subst(u.Field(i).Type(), fr), sc, fr)
			}
		}
		return sv
	case *types.Array:
		av := zero(t).(*ArrayVal)
		idx := 0
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				idx = int(toInt(g.eval(kv.Key, sc, fr)))
				av.e[idx] = g.evalElem(kv.Value, u.Elem(), sc, fr)
			} else {
				av.e[idx] = g.evalElem(el, u.Elem(), sc, fr)
			}
			idx++
		}
		return av
	case *types.Slice:
		vals := []any{}
		idx := 0
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				idx = int(toInt(g.eval(kv.Key, sc, fr)))
				for len(vals) <= idx {
					vals = append(vals, zero(u.Elem()))
				}
				vals[idx] = g.evalElem(kv.Value, u.Elem(), sc, fr)
			} else {
				for len(vals) <= idx {
					vals = append(vals, zero(u.Elem()))
				}
				vals[idx] = g.evalElem(el, u.Elem(), sc, fr)
			}
			idx++
		}
		return &SliceVal{arr: &vals, len: len(vals), cap: len(vals)}
	case *types.Map:
		mv := &MapVal{m: map[any]*mapEntry{}, keyT: u.Key()}
		for _, el := range x.Elts {
			kv := el.(*ast.KeyValueExpr)
			k := g.evalElem(kv.Key, u.Key(), sc, fr)
			v := g.evalElem(kv.Value, u.Elem(), sc, fr)
			mv.m[keyOf(k)] = &mapEntry{k, v}
		}
		return mv
	case *types.Pointer: // &T{} elided inside composite literals
		inner := g.compositeLit(x, u.Elem(), sc, fr)
		return Ptr{cell: &Cell{v: inner}}
	}
	panic(rtErr("playground: unsupported composite literal"))
}

// evalElem handles elided types in nested composite literals ({1,2} inside [][]int).
func (g *G) evalElem(e ast.Expr, t types.Type, sc *Scope, fr *frame) any {
	t = g.subst(t, fr)
	if cl, ok := e.(*ast.CompositeLit); ok && cl.Type == nil {
		return g.compositeLit(cl, t, sc, fr)
	}
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		if cl, ok := u.X.(*ast.CompositeLit); ok && cl.Type == nil {
			if p, ok := under(t).(*types.Pointer); ok {
				return Ptr{cell: &Cell{v: g.compositeLit(cl, p.Elem(), sc, fr)}}
			}
		}
	}
	return g.evalTo(e, t, sc, fr)
}

func toInt(v any) int64 {
	switch x := v.(type) {
	case int64:
		return x
	case uint64:
		return int64(x)
	case float64:
		return int64(x)
	}
	return 0
}

// ---------------- selectors, fields, methods ----------------

func (g *G) selector(x *ast.SelectorExpr, sc *Scope, fr *frame) any {
	sel, ok := g.it.info.Selections[x]
	if !ok { // qualified identifier pkg.Name
		o := g.it.info.Uses[x.Sel]
		switch ob := o.(type) {
		case *types.Func:
			return g.funcValue(ob, fr)
		case *types.Var:
			c := g.it.globals.lookup(ob)
			if c != nil {
				return c.v
			}
			if n, ok := g.it.natives[ob.Pkg().Path()+"."+ob.Name()]; ok {
				return n(g, nil)[0]
			}
		case *types.Const:
			return constVal(ob.Val(), ob.Type())
		}
		panic(rtErr("playground: cannot use " + x.Sel.Name))
	}
	switch sel.Kind() {
	case types.FieldVal:
		base := g.eval(x.X, sc, fr)
		return g.walkFields(base, sel.Index())
	case types.MethodVal:
		recv := g.methodRecv(x, sel, sc, fr)
		return g.boundMethod(recv, sel, fr)
	case types.MethodExpr:
		f := sel.Obj().(*types.Func)
		fv := g.funcValue(f, fr).(*Closure)
		return &Closure{name: fv.name, native: func(g2 *G, args []any) []any {
			c := *fv
			c.recv, c.hasRcv = args[0], true
			return g2.call(&c, args[1:])
		}}
	}
	return nil
}

func deref(v any) any {
	if p, ok := v.(Ptr); ok {
		return p.load()
	}
	if v == nil {
		panic(rtErr("runtime error: invalid memory address or nil pointer dereference"))
	}
	return v
}

func (g *G) walkFields(base any, idx []int) any {
	v := base
	for _, i := range idx {
		if _, ok := v.(Ptr); ok || v == nil {
			v = deref(v)
		}
		v = v.(*StructVal).f[i]
	}
	return v
}

// methodRecv computes the receiver value for x.Method, honouring pointer receivers.
func (g *G) methodRecv(x *ast.SelectorExpr, sel *types.Selection, sc *Scope, fr *frame) any {
	f := sel.Obj().(*types.Func)
	sig := f.Type().(*types.Signature)
	idx := sel.Index()
	path := idx[:len(idx)-1]
	recvT := g.typeOf(x.X, fr)
	if isInterface(recvT) && len(path) == 0 {
		return g.eval(x.X, sc, fr)
	}
	wantPtr := false
	if sig.Recv() != nil {
		_, wantPtr = sig.Recv().Type().(*types.Pointer)
	}
	if wantPtr {
		var p any
		if len(path) == 0 {
			if _, isPtr := under(recvT).(*types.Pointer); isPtr {
				p = g.eval(x.X, sc, fr)
			} else {
				p = g.addrOf(x.X, sc, fr)
			}
		} else {
			base := g.eval(x.X, sc, fr)
			// walk to the embedded field, take its address
			v := base
			for k, i := range path {
				if _, ok := v.(Ptr); ok || v == nil {
					v = deref(v)
				}
				sv := v.(*StructVal)
				if k == len(path)-1 {
					if pp, ok := sv.f[i].(Ptr); ok {
						p = pp
					} else {
						p = Ptr{sv: sv, idx: i}
					}
				} else {
					v = sv.f[i]
				}
			}
		}
		return p
	}
	v := g.walkFields(g.eval(x.X, sc, fr), path)
	if isInterface(g.typeOfField(recvT, path)) {
		return v
	}
	if _, ok := v.(Ptr); ok {
		v = v.(Ptr).load()
	} else if v == nil {
		if _, isPtr := under(g.typeOfField(recvT, path)).(*types.Pointer); isPtr {
			panic(rtErr("runtime error: invalid memory address or nil pointer dereference"))
		}
	}
	return copyVal(v)
}

func (g *G) typeOfField(t types.Type, path []int) types.Type {
	for _, i := range path {
		if p, ok := under(t).(*types.Pointer); ok {
			t = p.Elem()
		}
		t = under(t).(*types.Struct).Field(i).Type()
	}
	return t
}

func (g *G) boundMethod(recv any, sel *types.Selection, fr *frame) any {
	f := sel.Obj().(*types.Func)
	if iv, ok := recv.(Iface); ok && isInterface(f.Type().(*types.Signature).Recv().Type()) {
		return g.dynMethod(iv, f.Name())
	}
	if recv == nil && isInterface(f.Type().(*types.Signature).Recv().Type()) {
		panic(rtErr("runtime error: invalid memory address or nil pointer dereference"))
	}
	c := g.funcValue(f, fr).(*Closure)
	c2 := *c
	c2.recv, c2.hasRcv = recv, true
	c2.tmap = g.recvTmap(f, sel.Recv(), fr)
	return &c2
}

func (g *G) recvTmap(f *types.Func, recvT types.Type, fr *frame) map[*types.TypeParam]types.Type {
	sig := f.Origin().Type().(*types.Signature)
	rtp := sig.RecvTypeParams()
	if rtp == nil || rtp.Len() == 0 {
		return nil
	}
	t := g.subst(recvT, fr)
	if p, ok := t.(*types.Pointer); ok {
		t = p.Elem()
	}
	n, ok := t.(*types.Named)
	if !ok || n.TypeArgs() == nil {
		return nil
	}
	m := map[*types.TypeParam]types.Type{}
	for i := 0; i < rtp.Len() && i < n.TypeArgs().Len(); i++ {
		m[rtp.At(i)] = n.TypeArgs().At(i)
	}
	return m
}

// dynMethod finds a method on an interface's dynamic value.
func (g *G) dynMethod(iv Iface, name string) *Closure {
	ms := types.NewMethodSet(iv.T)
	var s *types.Selection
	for i := 0; i < ms.Len(); i++ {
		if ms.At(i).Obj().Name() == name {
			s = ms.At(i)
		}
	}
	if s == nil {
		panic(rtErr("playground: method " + name + " not found on " + types.TypeString(iv.T, qual)))
	}
	f := s.Obj().(*types.Func)
	idx := s.Index()
	v := iv.V
	// walk embedded fields
	for _, i := range idx[:len(idx)-1] {
		if _, ok := v.(Ptr); ok || v == nil {
			v = deref(v)
		}
		fv := v.(*StructVal).f[i]
		v = fv
	}
	sig := f.Type().(*types.Signature)
	_, wantPtr := sig.Recv().Type().(*types.Pointer)
	if isInterface(sig.Recv().Type()) {
		if inner, ok := v.(Iface); ok {
			return g.dynMethod(inner, name)
		}
	}
	if !wantPtr {
		if p, ok := v.(Ptr); ok {
			v = copyVal(p.load())
		} else if v == nil {
			if _, isPtr := iv.T.(*types.Pointer); isPtr {
				panic(rtErr("runtime error: invalid memory address or nil pointer dereference"))
			}
		}
	}
	c := g.funcValue(f, nil).(*Closure)
	c2 := *c
	c2.recv, c2.hasRcv = v, true
	c2.tmap = g.recvTmap(f, s.Recv(), nil)
	return &c2
}

func hasMethod(t types.Type, name string) bool {
	ms := types.NewMethodSet(t)
	for i := 0; i < ms.Len(); i++ {
		if ms.At(i).Obj().Name() == name {
			return true
		}
	}
	return false
}

// ---------------- addresses ----------------

func (g *G) addrOf(e ast.Expr, sc *Scope, fr *frame) Ptr {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return g.addrOf(x.X, sc, fr)
	case *ast.Ident:
		o := g.it.info.ObjectOf(x)
		c := sc.lookup(o)
		if c == nil {
			c = g.it.globals.lookup(o)
		}
		return Ptr{cell: c}
	case *ast.SelectorExpr:
		sel := g.it.info.Selections[x]
		if sel == nil {
			o := g.it.info.Uses[x.Sel]
			return Ptr{cell: g.it.globals.lookup(o)}
		}
		idx := sel.Index()
		v := g.eval(x.X, sc, fr)
		for k, i := range idx {
			if _, ok := v.(Ptr); ok || v == nil {
				v = deref(v)
			}
			sv := v.(*StructVal)
			if k == len(idx)-1 {
				return Ptr{sv: sv, idx: i}
			}
			v = sv.f[i]
		}
	case *ast.IndexExpr:
		t := g.typeOf(x.X, fr)
		if p, ok := under(t).(*types.Pointer); ok {
			t = p.Elem()
		}
		base := g.eval(x.X, sc, fr)
		i := int(toInt(g.eval(x.Index, sc, fr)))
		switch under(t).(type) {
		case *types.Slice:
			if base == nil {
				panic(rtErr(fmt.Sprintf("runtime error: index out of range [%d] with length 0", i)))
			}
			s := base.(*SliceVal)
			if i < 0 || i >= s.len {
				panic(rtErr(fmt.Sprintf("runtime error: index out of range [%d] with length %d", i, s.len)))
			}
			return Ptr{arr: s.arr, idx: s.off + i}
		case *types.Array:
			av := deref(base).(*ArrayVal)
			if i < 0 || i >= len(av.e) {
				panic(rtErr(fmt.Sprintf("runtime error: index out of range [%d] with length %d", i, len(av.e))))
			}
			return Ptr{arr: &av.e, idx: i}
		}
	case *ast.StarExpr:
		p := g.eval(x.X, sc, fr)
		if p == nil {
			panic(rtErr("runtime error: invalid memory address or nil pointer dereference"))
		}
		return p.(Ptr)
	case *ast.CompositeLit:
		return Ptr{cell: &Cell{v: g.eval(x, sc, fr)}}
	}
	// not addressable: copy into a fresh cell
	return Ptr{cell: &Cell{v: g.eval(e, sc, fr)}}
}

// ---------------- index & slice ----------------

func (g *G) index(x *ast.IndexExpr, sc *Scope, fr *frame, commaOk bool) []any {
	t := g.typeOf(x.X, fr)
	if _, ok := under(t).(*types.Signature); ok { // generic instantiation f[int]
		return []any{g.eval(x.X, sc, fr)}
	}
	base := g.eval(x.X, sc, fr)
	if p, ok := under(t).(*types.Pointer); ok {
		t = p.Elem()
		base = deref(base)
	}
	switch u := under(t).(type) {
	case *types.Map:
		k := g.evalTo(x.Index, u.Key(), sc, fr)
		if base == nil {
			return []any{zero(g.subst(u.Elem(), fr)), false}
		}
		if en, ok := base.(*MapVal).m[keyOf(k)]; ok {
			return []any{en.v, true}
		}
		return []any{zero(g.subst(u.Elem(), fr)), false}
	case *types.Slice:
		i := int(toInt(g.eval(x.Index, sc, fr)))
		if base == nil {
			panic(rtErr(fmt.Sprintf("runtime error: index out of range [%d] with length 0", i)))
		}
		s := base.(*SliceVal)
		if i < 0 || i >= s.len {
			panic(rtErr(fmt.Sprintf("runtime error: index out of range [%d] with length %d", i, s.len)))
		}
		return []any{(*s.arr)[s.off+i]}
	case *types.Array:
		i := int(toInt(g.eval(x.Index, sc, fr)))
		av := base.(*ArrayVal)
		if i < 0 || i >= len(av.e) {
			panic(rtErr(fmt.Sprintf("runtime error: index out of range [%d] with length %d", i, len(av.e))))
		}
		return []any{av.e[i]}
	case *types.Basic: // string
		i := int(toInt(g.eval(x.Index, sc, fr)))
		s := base.(string)
		if i < 0 || i >= len(s) {
			panic(rtErr(fmt.Sprintf("runtime error: index out of range [%d] with length %d", i, len(s))))
		}
		return []any{uint64(s[i])}
	}
	panic(rtErr("playground: unsupported index expression"))
}

func (g *G) sliceExpr(x *ast.SliceExpr, sc *Scope, fr *frame) any {
	t := g.typeOf(x.X, fr)
	base := g.eval(x.X, sc, fr)
	if p, ok := under(t).(*types.Pointer); ok {
		t = p.Elem()
		base = deref(base)
	}
	get := func(e ast.Expr, d int) int {
		if e == nil {
			return d
		}
		return int(toInt(g.eval(e, sc, fr)))
	}
	if s, ok := base.(string); ok {
		lo, hi := get(x.Low, 0), get(x.High, len(s))
		if lo < 0 || hi > len(s) || lo > hi {
			panic(rtErr(fmt.Sprintf("runtime error: slice bounds out of range [%d:%d] with length %d", lo, hi, len(s))))
		}
		return s[lo:hi]
	}
	var arr *[]any
	off, ln, cp := 0, 0, 0
	switch b := base.(type) {
	case *SliceVal:
		arr, off, ln, cp = b.arr, b.off, b.len, b.cap
	case *ArrayVal:
		arr, ln, cp = &b.e, len(b.e), len(b.e)
	case nil:
		empty := []any{}
		arr = &empty
	}
	lo, hi := get(x.Low, 0), get(x.High, ln)
	mx := get(x.Max, cp)
	if hi > cp || lo > hi || lo < 0 || mx > cp || hi > mx {
		panic(rtErr(fmt.Sprintf("runtime error: slice bounds out of range [:%d] with capacity %d", hi, cp)))
	}
	if base == nil && lo == 0 && hi == 0 {
		return nil
	}
	return &SliceVal{arr: arr, off: off + lo, len: hi - lo, cap: mx - lo}
}

// ---------------- operators ----------------

func (g *G) unary(x *ast.UnaryExpr, sc *Scope, fr *frame) any {
	switch x.Op {
	case token.AND:
		if cl, ok := x.X.(*ast.CompositeLit); ok {
			return Ptr{cell: &Cell{v: g.eval(cl, sc, fr)}}
		}
		return g.addrOf(x.X, sc, fr)
	case token.ARROW:
		return g.recv(g.eval(x.X, sc, fr), false)[0]
	}
	v := g.eval(x.X, sc, fr)
	t := g.typeOf(x, fr)
	switch x.Op {
	case token.SUB:
		switch n := v.(type) {
		case int64:
			return wrapInt(-n, t)
		case uint64:
			return wrapInt(-n, t)
		case float64:
			return -n
		}
	case token.ADD:
		return v
	case token.NOT:
		return !v.(bool)
	case token.XOR:
		switch n := v.(type) {
		case int64:
			return wrapInt(^n, t)
		case uint64:
			return wrapInt(^n, t)
		}
	}
	panic(rtErr("playground: unsupported unary operator " + x.Op.String()))
}

func (g *G) binary(x *ast.BinaryExpr, sc *Scope, fr *frame) any {
	if x.Op == token.LAND {
		return g.eval(x.X, sc, fr).(bool) && g.eval(x.Y, sc, fr).(bool)
	}
	if x.Op == token.LOR {
		return g.eval(x.X, sc, fr).(bool) || g.eval(x.Y, sc, fr).(bool)
	}
	lt, rt := g.typeOf(x.X, fr), g.typeOf(x.Y, fr)
	if x.Op == token.EQL || x.Op == token.NEQ {
		var a, b any
		if isInterface(lt) && !isInterface(rt) {
			a, b = g.eval(x.X, sc, fr), g.evalTo(x.Y, lt, sc, fr)
		} else if isInterface(rt) && !isInterface(lt) {
			a, b = g.evalTo(x.X, rt, sc, fr), g.eval(x.Y, sc, fr)
		} else {
			a, b = g.eval(x.X, sc, fr), g.eval(x.Y, sc, fr)
		}
		eq := valEqual(a, b)
		if x.Op == token.EQL {
			return eq
		}
		return !eq
	}
	a := g.eval(x.X, sc, fr)
	b := g.eval(x.Y, sc, fr)
	return binop(x.Op, a, b, g.typeOf(x, fr))
}

func binop(op token.Token, a, b any, t types.Type) any {
	switch x := a.(type) {
	case int64:
		y := toInt(b)
		switch op {
		case token.ADD:
			return wrapInt(x+y, t)
		case token.SUB:
			return wrapInt(x-y, t)
		case token.MUL:
			return wrapInt(x*y, t)
		case token.QUO:
			if y == 0 {
				panic(rtErr("runtime error: integer divide by zero"))
			}
			return wrapInt(x/y, t)
		case token.REM:
			if y == 0 {
				panic(rtErr("runtime error: integer divide by zero"))
			}
			return wrapInt(x%y, t)
		case token.AND:
			return x & y
		case token.OR:
			return x | y
		case token.XOR:
			return x ^ y
		case token.AND_NOT:
			return x &^ y
		case token.SHL:
			return wrapInt(x<<uint64(y), t)
		case token.SHR:
			return x >> uint64(y)
		case token.LSS:
			return x < y
		case token.LEQ:
			return x <= y
		case token.GTR:
			return x > y
		case token.GEQ:
			return x >= y
		}
	case uint64:
		var y uint64
		switch yy := b.(type) {
		case uint64:
			y = yy
		case int64:
			y = uint64(yy)
		}
		switch op {
		case token.ADD:
			return wrapInt(x+y, t)
		case token.SUB:
			return wrapInt(x-y, t)
		case token.MUL:
			return wrapInt(x*y, t)
		case token.QUO:
			if y == 0 {
				panic(rtErr("runtime error: integer divide by zero"))
			}
			return x / y
		case token.REM:
			if y == 0 {
				panic(rtErr("runtime error: integer divide by zero"))
			}
			return x % y
		case token.AND:
			return x & y
		case token.OR:
			return x | y
		case token.XOR:
			return x ^ y
		case token.AND_NOT:
			return x &^ y
		case token.SHL:
			return wrapInt(x<<y, t)
		case token.SHR:
			return x >> y
		case token.LSS:
			return x < y
		case token.LEQ:
			return x <= y
		case token.GTR:
			return x > y
		case token.GEQ:
			return x >= y
		}
	case float64:
		var y float64
		switch yy := b.(type) {
		case float64:
			y = yy
		case int64:
			y = float64(yy)
		case uint64:
			y = float64(yy)
		}
		switch op {
		case token.ADD:
			return wrapInt(x+y, t)
		case token.SUB:
			return wrapInt(x-y, t)
		case token.MUL:
			return wrapInt(x*y, t)
		case token.QUO:
			return wrapInt(x/y, t)
		case token.LSS:
			return x < y
		case token.LEQ:
			return x <= y
		case token.GTR:
			return x > y
		case token.GEQ:
			return x >= y
		}
	case string:
		y := b.(string)
		switch op {
		case token.ADD:
			return x + y
		case token.LSS:
			return x < y
		case token.LEQ:
			return x <= y
		case token.GTR:
			return x > y
		case token.GEQ:
			return x >= y
		}
	}
	panic(rtErr(fmt.Sprintf("playground: unsupported operator %s on %T", op, a)))
}

// ---------------- type assertions ----------------

func (g *G) typeAssert(x *ast.TypeAssertExpr, sc *Scope, fr *frame, commaOk bool) []any {
	v := g.eval(x.X, sc, fr)
	T := g.typeOf(x.Type, fr)
	ok, res := g.assert(v, T)
	if !ok && !commaOk {
		src := types.TypeString(g.typeOf(x.X, fr), qual)
		if src == "any" {
			src = "interface {}"
		}
		if v == nil {
			panic(rtErr(fmt.Sprintf("interface conversion: %s is nil, not %s", src, types.TypeString(T, qual))))
		}
		iv := v.(Iface)
		if isInterface(T) {
			panic(rtErr(fmt.Sprintf("interface conversion: %s is not %s: missing method", types.TypeString(iv.T, qual), types.TypeString(T, qual))))
		}
		panic(rtErr(fmt.Sprintf("interface conversion: %s is %s, not %s", src, types.TypeString(iv.T, qual), types.TypeString(T, qual))))
	}
	return []any{res, ok}
}

func (g *G) assert(v any, T types.Type) (bool, any) {
	if v == nil {
		return false, zero(T)
	}
	iv := v.(Iface)
	if isInterface(T) {
		if types.Implements(iv.T, under(T).(*types.Interface)) {
			return true, iv
		}
		return false, nil
	}
	if types.Identical(iv.T, T) {
		return true, copyVal(iv.V)
	}
	return false, zero(T)
}

// ---------------- channels ----------------

func (g *G) block(f func()) { g.blockAs("", f) }

func (g *G) blockAs(kind string, f func()) {
	if g.id == 1 && kind != "" {
		g.it.mainWait = kind
	}
	atomic.AddInt32(&g.it.blocked, 1)
	defer atomic.AddInt32(&g.it.blocked, -1)
	f()
}

func (g *G) send(cv any, v any) {
	if cv == nil {
		g.block(func() { <-g.it.done })
		panic(haltSignal{})
	}
	c := cv.(*ChanVal)
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(haltSignal); ok {
				panic(r)
			}
			panic(rtErr("send on closed channel"))
		}
	}()
	select {
	case c.ch <- v:
		return
	default:
	}
	g.blockAs("chan send", func() {
		select {
		case c.ch <- v:
		case <-g.it.done:
			panic(haltSignal{})
		}
	})
}

func (g *G) recv(cv any, _ bool) []any {
	if cv == nil {
		g.block(func() { <-g.it.done })
		panic(haltSignal{})
	}
	c := cv.(*ChanVal)
	var v any
	var ok bool
	select {
	case v, ok = <-c.ch:
	default:
		g.blockAs("chan receive", func() {
			select {
			case v, ok = <-c.ch:
			case <-g.it.done:
				panic(haltSignal{})
			}
		})
	}
	if !ok {
		return []any{zero(c.elem), false}
	}
	return []any{v, true}
}

func (g *G) selectStmt(s *ast.SelectStmt, sc *Scope, fr *frame) (ctrl, string) {
	type cs struct {
		cl  *ast.CommClause
		ch  *ChanVal
		val any
		dir reflect.SelectDir
	}
	var cases []reflect.SelectCase
	var meta []cs
	var deflt *ast.CommClause
	for _, st := range s.Body.List {
		cl := st.(*ast.CommClause)
		if cl.Comm == nil {
			deflt = cl
			continue
		}
		switch c := cl.Comm.(type) {
		case *ast.SendStmt:
			chv := g.eval(c.Chan, sc, fr)
			ct := under(g.typeOf(c.Chan, fr)).(*types.Chan)
			v := g.evalTo(c.Value, ct.Elem(), sc, fr)
			if chv == nil {
				continue
			}
			ch := chv.(*ChanVal)
			cases = append(cases, reflect.SelectCase{Dir: reflect.SelectSend, Chan: reflect.ValueOf(ch.ch), Send: reflect.ValueOf(&v).Elem()})
			meta = append(meta, cs{cl, ch, v, reflect.SelectSend})
		default:
			var rx ast.Expr
			switch cc := c.(type) {
			case *ast.ExprStmt:
				rx = cc.X
			case *ast.AssignStmt:
				rx = cc.Rhs[0]
			}
			ue := unparen(rx).(*ast.UnaryExpr)
			chv := g.eval(ue.X, sc, fr)
			if chv == nil {
				continue
			}
			ch := chv.(*ChanVal)
			cases = append(cases, reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(ch.ch)})
			meta = append(meta, cs{cl, ch, nil, reflect.SelectRecv})
		}
	}
	var chosen int
	var recv reflect.Value
	var recvOK bool
	if deflt != nil {
		cases = append(cases, reflect.SelectCase{Dir: reflect.SelectDefault})
		chosen, recv, recvOK = reflect.Select(cases)
		if chosen == len(cases)-1 {
			return g.execList(deflt.Body, newScope(sc), fr)
		}
	} else {
		cases = append(cases, reflect.SelectCase{Dir: reflect.SelectRecv, Chan: reflect.ValueOf(g.it.done)})
		g.blockAs("select", func() { chosen, recv, recvOK = reflect.Select(cases) })
		if chosen == len(cases)-1 {
			panic(haltSignal{})
		}
	}
	m := meta[chosen]
	inner := newScope(sc)
	if m.dir == reflect.SelectRecv {
		var v any
		if recvOK {
			v = recv.Interface()
		} else {
			v = zero(m.ch.elem)
		}
		if as, ok := m.cl.Comm.(*ast.AssignStmt); ok {
			vals := []any{v, recvOK}
			for i, l := range as.Lhs {
				if as.Tok == token.DEFINE {
					g.define(l.(*ast.Ident), vals[i], inner)
				} else {
					g.assign(l, vals[i], sc, fr)
				}
			}
		}
	}
	return g.execList(m.cl.Body, inner, fr)
}

func unparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

// ---------------- sorting helper for map keys ----------------

func sortedEntries(m *MapVal) []*mapEntry {
	es := make([]*mapEntry, 0, len(m.m))
	for _, e := range m.m {
		es = append(es, e)
	}
	sort.SliceStable(es, func(i, j int) bool { return lessKey(es[i].k, es[j].k) })
	return es
}

func lessKey(a, b any) bool {
	switch x := a.(type) {
	case int64:
		if y, ok := b.(int64); ok {
			return x < y
		}
	case uint64:
		if y, ok := b.(uint64); ok {
			return x < y
		}
	case float64:
		if y, ok := b.(float64); ok {
			return x < y
		}
	case string:
		if y, ok := b.(string); ok {
			return x < y
		}
	case bool:
		if y, ok := b.(bool); ok {
			return !x && y
		}
	case Iface:
		if y, ok := b.(Iface); ok {
			ta, tb := typeKey(x.T), typeKey(y.T)
			if ta != tb {
				return ta < tb
			}
			return lessKey(x.V, y.V)
		}
	case *StructVal:
		if y, ok := b.(*StructVal); ok {
			for i := range x.f {
				if lessKey(x.f[i], y.f[i]) {
					return true
				}
				if lessKey(y.f[i], x.f[i]) {
					return false
				}
			}
		}
	}
	return false
}

var _ = math.Inf
var _ = utf8.RuneError
var _ = time.Now
