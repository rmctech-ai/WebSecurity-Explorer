package main

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"math/rand"
	"sync/atomic"
	"unicode/utf8"
)

// ---------------- statements ----------------

func (g *G) execBlock(b *ast.BlockStmt, sc *Scope, fr *frame) (ctrl, string) {
	if b == nil {
		return cNone, ""
	}
	return g.execList(b.List, sc, fr)
}

func (g *G) execList(list []ast.Stmt, sc *Scope, fr *frame) (ctrl, string) {
	for _, s := range list {
		if c, l := g.exec(s, sc, fr); c != cNone {
			return c, l
		}
	}
	return cNone, ""
}

func (g *G) define(id *ast.Ident, v any, sc *Scope) {
	if id.Name == "_" {
		return
	}
	o := g.it.info.Defs[id]
	if o == nil { // redeclared in := with existing var
		o = g.it.info.Uses[id]
		if c := sc.lookup(o); c != nil {
			c.v = v
			return
		}
	}
	sc.vars[o] = &Cell{v: v}
}

func (g *G) assign(lhs ast.Expr, v any, sc *Scope, fr *frame) {
	switch x := unparen(lhs).(type) {
	case *ast.Ident:
		if x.Name == "_" {
			return
		}
		o := g.it.info.ObjectOf(x)
		c := sc.lookup(o)
		if c == nil {
			c = g.it.globals.lookup(o)
		}
		c.v = v
		return
	case *ast.IndexExpr:
		t := g.typeOf(x.X, fr)
		if p, ok := under(t).(*types.Pointer); ok {
			t = p.Elem()
		}
		if mt, ok := under(t).(*types.Map); ok {
			m := g.eval(x.X, sc, fr)
			if _, isP := m.(Ptr); isP {
				m = deref(m)
			}
			k := g.evalTo(x.Index, mt.Key(), sc, fr)
			if m == nil {
				panic(rtErr("assignment to entry in nil map"))
			}
			m.(*MapVal).m[keyOf(k)] = &mapEntry{k, v}
			return
		}
	}
	g.addrOf(lhs, sc, fr).store(v)
}

func (g *G) lhsType(e ast.Expr, fr *frame) types.Type {
	if id, ok := e.(*ast.Ident); ok && id.Name == "_" {
		return nil
	}
	return g.typeOf(e, fr)
}

func (g *G) exec(s ast.Stmt, sc *Scope, fr *frame) (ctrl, string) {
	g.tick()
	switch x := s.(type) {
	case *ast.ExprStmt:
		g.evalMulti(x.X, sc, fr)
	case *ast.DeclStmt:
		g.declStmt(x.Decl.(*ast.GenDecl), sc, fr)
	case *ast.AssignStmt:
		g.assignStmt(x, sc, fr)
	case *ast.IncDecStmt:
		t := g.typeOf(x.X, fr)
		p := g.lvalue(x.X, sc, fr)
		one := wrapInt(int64(1), t)
		if x.Tok == token.INC {
			p.set(binop(token.ADD, p.get(), one, t))
		} else {
			p.set(binop(token.SUB, p.get(), one, t))
		}
	case *ast.BlockStmt:
		return g.execBlock(x, newScope(sc), fr)
	case *ast.IfStmt:
		inner := newScope(sc)
		if x.Init != nil {
			g.exec(x.Init, inner, fr)
		}
		if g.eval(x.Cond, inner, fr).(bool) {
			return g.execBlock(x.Body, newScope(inner), fr)
		} else if x.Else != nil {
			return g.exec(x.Else, inner, fr)
		}
	case *ast.ForStmt:
		return g.forStmt(x, sc, fr, "")
	case *ast.RangeStmt:
		return g.rangeStmt(x, sc, fr, "")
	case *ast.LabeledStmt:
		switch st := x.Stmt.(type) {
		case *ast.ForStmt:
			return g.forStmt(st, sc, fr, x.Label.Name)
		case *ast.RangeStmt:
			return g.rangeStmt(st, sc, fr, x.Label.Name)
		case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			c, l := g.exec(st, sc, fr)
			if c == cBreak && l == x.Label.Name {
				return cNone, ""
			}
			return c, l
		}
		return g.exec(x.Stmt, sc, fr)
	case *ast.BranchStmt:
		lbl := ""
		if x.Label != nil {
			lbl = x.Label.Name
		}
		switch x.Tok {
		case token.BREAK:
			return cBreak, lbl
		case token.CONTINUE:
			return cContinue, lbl
		case token.FALLTHROUGH:
			return cFall, ""
		}
		panic(rtErr("playground: goto is not supported"))
	case *ast.ReturnStmt:
		g.returnStmt(x, sc, fr)
		return cReturn, ""
	case *ast.SwitchStmt:
		return g.switchStmt(x, sc, fr)
	case *ast.TypeSwitchStmt:
		return g.typeSwitch(x, sc, fr)
	case *ast.SelectStmt:
		c, l := g.selectStmt(x, sc, fr)
		if c == cBreak && l == "" {
			return cNone, ""
		}
		return c, l
	case *ast.GoStmt:
		g.goStmt(x, sc, fr)
	case *ast.DeferStmt:
		fn, args := g.prepareCall(x.Call, sc, fr)
		fr.defers = append(fr.defers, func() { g.callValue(fn, args, x.Call) })
	case *ast.SendStmt:
		ct := under(g.typeOf(x.Chan, fr)).(*types.Chan)
		ch := g.eval(x.Chan, sc, fr)
		v := g.evalTo(x.Value, ct.Elem(), sc, fr)
		g.send(ch, v)
	case *ast.EmptyStmt:
	default:
		panic(rtErr(fmt.Sprintf("playground: unsupported statement %T", s)))
	}
	return cNone, ""
}

type lval struct {
	get func() any
	set func(any)
}

func (g *G) lvalue(e ast.Expr, sc *Scope, fr *frame) lval {
	if ix, ok := unparen(e).(*ast.IndexExpr); ok {
		t := g.typeOf(ix.X, fr)
		if mt, ok := under(t).(*types.Map); ok {
			m := g.eval(ix.X, sc, fr)
			k := g.evalTo(ix.Index, mt.Key(), sc, fr)
			return lval{
				get: func() any {
					if m == nil {
						return zero(mt.Elem())
					}
					if en, ok := m.(*MapVal).m[keyOf(k)]; ok {
						return en.v
					}
					return zero(g.subst(mt.Elem(), fr))
				},
				set: func(v any) {
					if m == nil {
						panic(rtErr("assignment to entry in nil map"))
					}
					m.(*MapVal).m[keyOf(k)] = &mapEntry{k, v}
				},
			}
		}
	}
	p := g.addrOf(e, sc, fr)
	return lval{get: p.load, set: p.store}
}

func (g *G) declStmt(d *ast.GenDecl, sc *Scope, fr *frame) {
	if d.Tok != token.VAR {
		return // const/type handled by type checker
	}
	for _, sp := range d.Specs {
		vs := sp.(*ast.ValueSpec)
		if len(vs.Values) == 0 {
			for _, n := range vs.Names {
				g.define(n, zero(g.subst(g.it.info.Defs[n].Type(), fr)), sc)
			}
			continue
		}
		if len(vs.Values) == 1 && len(vs.Names) > 1 {
			vals := g.evalMulti(vs.Values[0], sc, fr)
			for i, n := range vs.Names {
				if n.Name != "_" {
					g.define(n, g.convertTo(vals[i], nil, g.it.info.Defs[n].Type()), sc)
				}
			}
			continue
		}
		vals := make([]any, len(vs.Names))
		for i, n := range vs.Names {
			var to types.Type
			if o := g.it.info.Defs[n]; o != nil {
				to = g.subst(o.Type(), fr)
			}
			vals[i] = g.evalTo(vs.Values[i], to, sc, fr)
		}
		for i, n := range vs.Names {
			g.define(n, vals[i], sc)
		}
	}
}

func (g *G) assignStmt(x *ast.AssignStmt, sc *Scope, fr *frame) {
	if x.Tok != token.ASSIGN && x.Tok != token.DEFINE {
		// op-assign: x += y
		op := map[token.Token]token.Token{token.ADD_ASSIGN: token.ADD, token.SUB_ASSIGN: token.SUB, token.MUL_ASSIGN: token.MUL, token.QUO_ASSIGN: token.QUO, token.REM_ASSIGN: token.REM, token.AND_ASSIGN: token.AND, token.OR_ASSIGN: token.OR, token.XOR_ASSIGN: token.XOR, token.SHL_ASSIGN: token.SHL, token.SHR_ASSIGN: token.SHR, token.AND_NOT_ASSIGN: token.AND_NOT}[x.Tok]
		t := g.typeOf(x.Lhs[0], fr)
		lv := g.lvalue(x.Lhs[0], sc, fr)
		r := g.eval(x.Rhs[0], sc, fr)
		lv.set(binop(op, lv.get(), r, t))
		return
	}
	var vals []any
	if len(x.Rhs) == 1 && len(x.Lhs) > 1 {
		vals = g.evalMulti(x.Rhs[0], sc, fr)
		for i := range vals {
			vals[i] = g.convertTo(vals[i], nil, g.lhsType(x.Lhs[i], fr))
		}
	} else {
		vals = make([]any, len(x.Rhs))
		for i, r := range x.Rhs {
			vals[i] = g.evalTo(r, g.lhsType(x.Lhs[i], fr), sc, fr)
		}
	}
	if x.Tok == token.DEFINE {
		for i, l := range x.Lhs {
			g.define(l.(*ast.Ident), vals[i], sc)
		}
		return
	}
	if len(x.Lhs) == 1 {
		g.assign(x.Lhs[0], vals[0], sc, fr)
		return
	}
	// parallel assignment: resolve targets first
	lvs := make([]lval, len(x.Lhs))
	for i, l := range x.Lhs {
		if id, ok := l.(*ast.Ident); ok && id.Name == "_" {
			continue
		}
		lvs[i] = g.lvalue(l, sc, fr)
	}
	for i := range x.Lhs {
		if lvs[i].set != nil {
			lvs[i].set(vals[i])
		}
	}
}

// evalMulti evaluates an expression that may produce several values (calls, comma-ok forms).
func (g *G) evalMulti(e ast.Expr, sc *Scope, fr *frame) []any {
	switch x := unparen(e).(type) {
	case *ast.CallExpr:
		return g.callExpr(x, sc, fr)
	case *ast.IndexExpr:
		return g.index(x, sc, fr, true)
	case *ast.TypeAssertExpr:
		return g.typeAssert(x, sc, fr, true)
	case *ast.UnaryExpr:
		if x.Op == token.ARROW {
			return g.recv(g.eval(x.X, sc, fr), true)
		}
	}
	return []any{g.eval(e, sc, fr)}
}

func (g *G) returnStmt(x *ast.ReturnStmt, sc *Scope, fr *frame) {
	res := fr.sig.Results()
	if len(x.Results) == 0 {
		if fr.named != nil {
			fr.ret = nil
		}
		return
	}
	var vals []any
	if len(x.Results) == 1 && res.Len() > 1 {
		vals = g.evalMulti(x.Results[0], sc, fr)
		for i := range vals {
			vals[i] = g.convertTo(vals[i], nil, g.subst(res.At(i).Type(), fr))
		}
	} else {
		vals = make([]any, len(x.Results))
		for i, r := range x.Results {
			vals[i] = g.evalTo(r, g.subst(res.At(i).Type(), fr), sc, fr)
		}
	}
	if fr.named != nil {
		for i, c := range fr.named {
			c.v = vals[i]
		}
		fr.ret = nil
		return
	}
	fr.ret = vals
}

func (g *G) forStmt(x *ast.ForStmt, sc *Scope, fr *frame, label string) (ctrl, string) {
	loop := newScope(sc)
	if x.Init != nil {
		g.exec(x.Init, loop, fr)
	}
	for {
		if x.Cond != nil && !g.eval(x.Cond, loop, fr).(bool) {
			break
		}
		c, l := g.execBlock(x.Body, newScope(loop), fr)
		if c == cBreak && (l == "" || l == label) {
			break
		}
		if c == cContinue && (l == "" || l == label) {
			c = cNone
		}
		if c != cNone {
			return c, l
		}
		// Go 1.22: each iteration gets fresh copies of the loop variables
		next := newScope(sc)
		for o, cell := range loop.vars {
			next.vars[o] = &Cell{v: cell.v}
		}
		loop = next
		if x.Post != nil {
			g.exec(x.Post, loop, fr)
		}
	}
	return cNone, ""
}

func (g *G) rangeStmt(x *ast.RangeStmt, sc *Scope, fr *frame, label string) (ctrl, string) {
	t := g.typeOf(x.X, fr)
	coll := g.eval(x.X, sc, fr)
	if p, ok := under(t).(*types.Pointer); ok {
		t = p.Elem()
		coll = deref(coll)
	}
	body := func(k, v any) (bool, ctrl, string) {
		inner := newScope(sc)
		if x.Tok == token.DEFINE {
			if x.Key != nil {
				g.define(x.Key.(*ast.Ident), k, inner)
			}
			if x.Value != nil {
				g.define(x.Value.(*ast.Ident), copyVal(v), inner)
			}
		} else if x.Tok == token.ASSIGN {
			if x.Key != nil {
				g.assign(x.Key, k, sc, fr)
			}
			if x.Value != nil {
				g.assign(x.Value, copyVal(v), sc, fr)
			}
		}
		c, l := g.execBlock(x.Body, newScope(inner), fr)
		if c == cBreak && (l == "" || l == label) {
			return true, cNone, ""
		}
		if c == cContinue && (l == "" || l == label) {
			return false, cNone, ""
		}
		if c != cNone {
			return true, c, l
		}
		return false, cNone, ""
	}
	switch u := under(t).(type) {
	case *types.Basic:
		if u.Info()&types.IsInteger != 0 { // range over int
			n := toInt(coll)
			for i := int64(0); i < n; i++ {
				if stop, c, l := body(wrapInt(i, t), nil); stop {
					return c, l
				}
			}
			return cNone, ""
		}
		s := coll.(string)
		for i, r := range s {
			if stop, c, l := body(int64(i), int64(r)); stop {
				return c, l
			}
		}
	case *types.Slice:
		if coll == nil {
			return cNone, ""
		}
		sv := coll.(*SliceVal)
		n := sv.len
		for i := 0; i < n; i++ {
			if stop, c, l := body(int64(i), (*sv.arr)[sv.off+i]); stop {
				return c, l
			}
		}
	case *types.Array:
		av := coll.(*ArrayVal)
		cp := copyVal(av).(*ArrayVal)
		for i := range cp.e {
			if stop, c, l := body(int64(i), cp.e[i]); stop {
				return c, l
			}
		}
	case *types.Map:
		if coll == nil {
			return cNone, ""
		}
		mv := coll.(*MapVal)
		es := sortedEntries(mv)
		rand.Shuffle(len(es), func(i, j int) { es[i], es[j] = es[j], es[i] }) // Go map order is random
		for _, e := range es {
			if _, still := mv.m[keyOf(e.k)]; !still {
				continue
			}
			if stop, c, l := body(e.k, e.v); stop {
				return c, l
			}
		}
	case *types.Chan:
		for {
			r := g.recv(coll, true)
			if !r[1].(bool) {
				break
			}
			if stop, c, l := body(r[0], nil); stop {
				return c, l
			}
		}
	case *types.Signature:
		panic(rtErr("playground: range over functions (iterators) is not supported here"))
	}
	return cNone, ""
}

func (g *G) switchStmt(x *ast.SwitchStmt, sc *Scope, fr *frame) (ctrl, string) {
	inner := newScope(sc)
	if x.Init != nil {
		g.exec(x.Init, inner, fr)
	}
	var tag any = true
	var tagT types.Type
	if x.Tag != nil {
		tag = g.eval(x.Tag, inner, fr)
		tagT = g.typeOf(x.Tag, fr)
	}
	clauses := x.Body.List
	matched := -1
	for i, st := range clauses {
		cc := st.(*ast.CaseClause)
		if cc.List == nil {
			continue
		}
		for _, e := range cc.List {
			var v any
			if tagT != nil {
				v = g.evalTo(e, tagT, inner, fr)
				if isInterface(tagT) == false {
					v = g.eval(e, inner, fr)
				}
			} else {
				v = g.eval(e, inner, fr)
			}
			if valEqual(tag, v) {
				matched = i
				break
			}
		}
		if matched >= 0 {
			break
		}
	}
	if matched < 0 {
		for i, st := range clauses {
			if st.(*ast.CaseClause).List == nil {
				matched = i
			}
		}
	}
	if matched < 0 {
		return cNone, ""
	}
	for i := matched; i < len(clauses); i++ {
		c, l := g.execList(clauses[i].(*ast.CaseClause).Body, newScope(inner), fr)
		if c == cFall {
			continue
		}
		if c == cBreak && l == "" {
			return cNone, ""
		}
		return c, l
	}
	return cNone, ""
}

func (g *G) typeSwitch(x *ast.TypeSwitchStmt, sc *Scope, fr *frame) (ctrl, string) {
	inner := newScope(sc)
	if x.Init != nil {
		g.exec(x.Init, inner, fr)
	}
	var subj ast.Expr
	var bind *ast.Ident
	switch a := x.Assign.(type) {
	case *ast.AssignStmt:
		bind = a.Lhs[0].(*ast.Ident)
		subj = a.Rhs[0].(*ast.TypeAssertExpr).X
	case *ast.ExprStmt:
		subj = a.X.(*ast.TypeAssertExpr).X
	}
	v := g.eval(subj, inner, fr)
	var chosen *ast.CaseClause
	var bound any = v
	var deflt *ast.CaseClause
	for _, st := range x.Body.List {
		cc := st.(*ast.CaseClause)
		if cc.List == nil {
			deflt = cc
			continue
		}
		for _, te := range cc.List {
			if id, ok := te.(*ast.Ident); ok && id.Name == "nil" {
				if v == nil {
					chosen = cc
				}
			} else {
				T := g.typeOf(te, fr)
				if ok, r := g.assert(v, T); ok {
					chosen = cc
					if len(cc.List) == 1 {
						bound = r
					}
				}
			}
			if chosen != nil {
				break
			}
		}
		if chosen != nil {
			break
		}
	}
	if chosen == nil {
		chosen = deflt
	}
	if chosen == nil {
		return cNone, ""
	}
	cs := newScope(inner)
	if bind != nil {
		if o := g.it.info.Implicits[chosen]; o != nil {
			cs.vars[o] = &Cell{v: bound}
		}
	}
	c, l := g.execList(chosen.Body, cs, fr)
	if c == cBreak && l == "" {
		return cNone, ""
	}
	return c, l
}

func (g *G) goStmt(x *ast.GoStmt, sc *Scope, fr *frame) {
	fn, args := g.prepareCall(x.Call, sc, fr)
	ng := &G{it: g.it, id: atomic.AddInt32(&g.it.nextG, 1)}
	atomic.AddInt32(&g.it.live, 1)
	go func() {
		defer atomic.AddInt32(&g.it.live, -1)
		defer func() {
			if r := recover(); r != nil {
				ng.it.handlePanic(r, ng)
			}
		}()
		ng.callValue(fn, args, x.Call)
	}()
}

// ---------------- calls ----------------

type preparedFn struct {
	closure *Closure
	builtin string
}

// prepareCall evaluates function and arguments now (for go/defer).
func (g *G) prepareCall(call *ast.CallExpr, sc *Scope, fr *frame) (any, []any) {
	if id, ok := unparen(call.Fun).(*ast.Ident); ok {
		if _, isB := g.it.info.Uses[id].(*types.Builtin); isB {
			// evaluate args now, run builtin later
			args := make([]any, len(call.Args))
			for i, a := range call.Args {
				args[i] = g.eval(a, sc, fr)
			}
			name := id.Name
			return &Closure{name: "deferred-builtin", native: func(g2 *G, _ []any) []any {
				switch name {
				case "close":
					close(args[0].(*ChanVal).ch)
				case "panic":
					panic(&goPanic{val: g2.convertTo(args[0], g2.typeOf(call.Args[0], fr), types.NewInterfaceType(nil, nil))})
				case "recover":
					g2.doRecover()
				case "println", "print":
					g2.builtinPrint(args, name == "println")
				}
				return nil
			}}, nil
		}
	}
	fn := g.eval(call.Fun, sc, fr)
	args := g.evalArgs(call, sc, fr)
	return fn, args
}

func (g *G) evalArgs(call *ast.CallExpr, sc *Scope, fr *frame) []any {
	ft := g.typeOf(call.Fun, fr)
	sig, _ := under(ft).(*types.Signature)
	if sig == nil {
		return nil
	}
	params := sig.Params()
	// f(g()) where g returns multiple values
	if len(call.Args) == 1 && params.Len() > 1 {
		if _, ok := g.typeOf(call.Args[0], fr).(*types.Tuple); ok || isTupleCall(g, call.Args[0]) {
			vals := g.evalMulti(call.Args[0], sc, fr)
			return g.packArgs(vals, nil, sig, fr, call)
		}
	}
	if len(call.Args) == 1 && params.Len() == 1 && sig.Variadic() && isTupleCall(g, call.Args[0]) {
		vals := g.evalMulti(call.Args[0], sc, fr)
		return g.packArgs(vals, nil, sig, fr, call)
	}
	vals := make([]any, len(call.Args))
	types_ := make([]types.Type, len(call.Args))
	for i, a := range call.Args {
		var to types.Type
		if sig.Variadic() && i >= params.Len()-1 {
			if call.Ellipsis.IsValid() {
				to = params.At(params.Len() - 1).Type()
			} else {
				to = params.At(params.Len() - 1).Type().(*types.Slice).Elem()
			}
		} else if i < params.Len() {
			to = params.At(i).Type()
		}
		to = g.subst(to, fr)
		if tp, ok := to.(*types.TypeParam); ok { // generic param: use argument type
			_ = tp
			to = nil
		}
		vals[i] = g.evalTo(a, to, sc, fr)
		types_[i] = g.typeOf(a, fr)
	}
	if sig.Variadic() && !call.Ellipsis.IsValid() {
		n := params.Len() - 1
		rest := append([]any{}, vals[n:]...)
		var sv any
		if len(rest) > 0 {
			sv = &SliceVal{arr: &rest, len: len(rest), cap: len(rest)}
		}
		return append(vals[:n:n], sv)
	}
	return vals
}

func isTupleCall(g *G, e ast.Expr) bool {
	tv, ok := g.it.info.Types[e]
	if !ok {
		return false
	}
	t, ok := tv.Type.(*types.Tuple)
	return ok && t.Len() > 1
}

func (g *G) packArgs(vals []any, _ []types.Type, sig *types.Signature, fr *frame, call *ast.CallExpr) []any {
	params := sig.Params()
	tt := g.it.info.Types[call.Args[0]].Type.(*types.Tuple)
	out := []any{}
	for i, v := range vals {
		var to types.Type
		if sig.Variadic() && i >= params.Len()-1 {
			to = params.At(params.Len() - 1).Type().(*types.Slice).Elem()
		} else {
			to = params.At(i).Type()
		}
		out = append(out, g.convertTo(v, tt.At(i).Type(), g.subst(to, fr)))
	}
	if sig.Variadic() {
		n := params.Len() - 1
		rest := append([]any{}, out[n:]...)
		return append(out[:n:n], &SliceVal{arr: &rest, len: len(rest), cap: len(rest)})
	}
	return out
}

func (g *G) callExpr(call *ast.CallExpr, sc *Scope, fr *frame) []any {
	// conversion T(x)
	if tv, ok := g.it.info.Types[call.Fun]; ok && tv.IsType() {
		T := g.subst(tv.Type, fr)
		return []any{g.conversion(call.Args[0], T, sc, fr)}
	}
	// builtins
	if id, ok := unparen(call.Fun).(*ast.Ident); ok {
		if b, isB := g.it.info.Uses[id].(*types.Builtin); isB {
			return g.builtin(b.Name(), call, sc, fr)
		}
	}
	fnT := g.typeOf(call.Fun, fr)
	fn := g.eval(call.Fun, sc, fr)
	args := g.evalArgs(call, sc, fr)
	// generic instantiation: compute type-param mapping
	if c, ok := fn.(*Closure); ok && c.decl != nil {
		if inst := g.instanceOf(call.Fun); inst != nil {
			if sig := g.declSig(c.decl); sig != nil && sig.TypeParams() != nil {
				m := map[*types.TypeParam]types.Type{}
				for k, v := range c.tmap {
					m[k] = v
				}
				for i := 0; i < sig.TypeParams().Len() && i < inst.TypeArgs.Len(); i++ {
					m[sig.TypeParams().At(i)] = g.subst(inst.TypeArgs.At(i), fr)
				}
				c2 := *c
				c2.tmap = m
				fn = &c2
			}
		}
	}
	_ = fnT
	return g.callValue(fn, args, call)
}

func (g *G) instanceOf(fun ast.Expr) *types.Instance {
	fun = unparen(fun)
	switch x := fun.(type) {
	case *ast.Ident:
		if in, ok := g.it.info.Instances[x]; ok {
			return &in
		}
	case *ast.SelectorExpr:
		if in, ok := g.it.info.Instances[x.Sel]; ok {
			return &in
		}
	case *ast.IndexExpr:
		return g.instanceOf(x.X)
	case *ast.IndexListExpr:
		return g.instanceOf(x.X)
	}
	return nil
}

func (g *G) declSig(d *ast.FuncDecl) *types.Signature {
	if o, ok := g.it.info.Defs[d.Name].(*types.Func); ok {
		return o.Type().(*types.Signature)
	}
	return nil
}

func (g *G) callValue(fn any, args []any, at ast.Node) []any {
	if fn == nil {
		panic(rtErr("runtime error: invalid memory address or nil pointer dereference"))
	}
	c := fn.(*Closure)
	if c.native != nil {
		if c.hasRcv {
			return c.native(g, append([]any{c.recv}, args...))
		}
		return c.native(g, args)
	}
	return g.call(c, args)
}

func (g *G) call(c *Closure, args []any) []any {
	if c.native != nil {
		if c.hasRcv {
			return c.native(g, append([]any{c.recv}, args...))
		}
		return c.native(g, args)
	}
	var ftype *ast.FuncType
	var body *ast.BlockStmt
	var recvList *ast.FieldList
	var sig *types.Signature
	if c.decl != nil {
		ftype, body, recvList = c.decl.Type, c.decl.Body, c.decl.Recv
		sig = g.declSig(c.decl)
	} else {
		ftype, body = c.lit.Type, c.lit.Body
		sig = g.it.info.Types[c.lit].Type.(*types.Signature)
	}
	sc := newScope(c.env)
	fr := &frame{tmap: c.tmap, sig: sig}
	if recvList != nil && len(recvList.List) > 0 && len(recvList.List[0].Names) > 0 {
		g.define(recvList.List[0].Names[0], c.recv, sc)
	}
	i := 0
	for _, f := range ftype.Params.List {
		if len(f.Names) == 0 {
			i++
			continue
		}
		for _, n := range f.Names {
			if i < len(args) {
				v := args[i]
				if v == nil {
					if o := g.it.info.Defs[n]; o != nil {
						v = zeroIfValue(g.subst(o.Type(), fr))
					}
				}
				g.define(n, v, sc)
			}
			i++
		}
	}
	if ftype.Results != nil {
		for _, f := range ftype.Results.List {
			for _, n := range f.Names {
				cell := &Cell{v: zero(g.subst(g.it.info.Defs[n].Type(), fr))}
				if n.Name != "_" {
					sc.vars[g.it.info.Defs[n]] = cell
				}
				fr.named = append(fr.named, cell)
			}
		}
	}
	return g.runBody(body, sc, fr)
}

func zeroIfValue(t types.Type) any {
	switch under(t).(type) {
	case *types.Basic, *types.Struct, *types.Array:
		return zero(t)
	}
	return nil
}

func (g *G) runBody(body *ast.BlockStmt, sc *Scope, fr *frame) (result []any) {
	defer func() {
		r := recover()
		if r != nil {
			if _, ok := r.(haltSignal); ok {
				panic(r)
			}
		}
		if len(fr.defers) == 0 {
			if r != nil {
				panic(r)
			}
			return
		}
		var p *goPanic
		if r != nil {
			p = toGoPanic(r)
		}
		for i := len(fr.defers) - 1; i >= 0; i-- {
			prev := g.panicV
			g.panicV = p
			func() {
				defer func() {
					if r2 := recover(); r2 != nil {
						if _, ok := r2.(haltSignal); ok {
							panic(r2)
						}
						p = toGoPanic(r2) // a new panic replaces the old one
						g.panicV = p
					}
				}()
				fr.defers[i]()
			}()
			p = g.panicV
			g.panicV = prev
		}
		if p != nil {
			panic(p)
		}
		result = g.results(fr)
	}()
	g.execBlock(body, sc, fr)
	return g.results(fr)
}

func (g *G) results(fr *frame) []any {
	if fr.named != nil {
		out := make([]any, len(fr.named))
		for i, c := range fr.named {
			out[i] = c.v
		}
		return out
	}
	return fr.ret
}

func toGoPanic(r any) *goPanic {
	switch p := r.(type) {
	case *goPanic:
		return p
	case error:
		return rtErr("runtime error: " + p.Error())
	}
	return rtErr(fmt.Sprint(r))
}

func (g *G) doRecover() any {
	if g.panicV == nil {
		return nil
	}
	p := g.panicV
	g.panicV = nil
	if p.val != nil {
		return p.val
	}
	// runtime errors become an error value
	return Iface{T: runtimeErrT, V: p.msg}
}

// ---------------- builtins ----------------

func (g *G) builtin(name string, call *ast.CallExpr, sc *Scope, fr *frame) []any {
	arg := func(i int) any { return g.eval(call.Args[i], sc, fr) }
	switch name {
	case "len", "cap":
		t := g.typeOf(call.Args[0], fr)
		v := arg(0)
		if p, ok := under(t).(*types.Pointer); ok {
			t = p.Elem()
			v = deref(v)
		}
		switch x := v.(type) {
		case nil:
			return []any{int64(0)}
		case string:
			return []any{int64(len(x))}
		case *SliceVal:
			if name == "cap" {
				return []any{int64(x.cap)}
			}
			return []any{int64(x.len)}
		case *ArrayVal:
			return []any{int64(len(x.e))}
		case *MapVal:
			return []any{int64(len(x.m))}
		case *ChanVal:
			if name == "cap" {
				return []any{int64(cap(x.ch))}
			}
			return []any{int64(len(x.ch))}
		}
	case "append":
		st := g.typeOf(call, fr)
		elem := under(st).(*types.Slice).Elem()
		base := arg(0)
		var add []any
		if call.Ellipsis.IsValid() {
			src := arg(1)
			switch s := src.(type) {
			case *SliceVal:
				add = append(add, (*s.arr)[s.off:s.off+s.len]...)
			case string:
				for i := 0; i < len(s); i++ {
					add = append(add, uint64(s[i]))
				}
			}
		} else {
			for _, a := range call.Args[1:] {
				add = append(add, g.evalTo(a, elem, sc, fr))
			}
		}
		return []any{appendVals(base, add, elem)}
	case "make":
		t := g.typeOf(call.Args[0], fr)
		switch u := under(t).(type) {
		case *types.Slice:
			n := int(toInt(arg(1)))
			c := n
			if len(call.Args) > 2 {
				c = int(toInt(arg(2)))
			}
			if n < 0 || c < n {
				panic(rtErr("runtime error: makeslice: len out of range"))
			}
			arr := make([]any, c)
			for i := range arr {
				arr[i] = zero(u.Elem())
			}
			return []any{&SliceVal{arr: &arr, len: n, cap: c}}
		case *types.Map:
			return []any{&MapVal{m: map[any]*mapEntry{}, keyT: u.Key()}}
		case *types.Chan:
			n := 0
			if len(call.Args) > 1 {
				n = int(toInt(arg(1)))
			}
			return []any{&ChanVal{ch: make(chan any, n), elem: u.Elem()}}
		}
	case "new":
		t := g.typeOf(call.Args[0], fr)
		return []any{Ptr{cell: &Cell{v: zero(t)}}}
	case "delete":
		m := arg(0)
		mt := under(g.typeOf(call.Args[0], fr)).(*types.Map)
		k := g.evalTo(call.Args[1], mt.Key(), sc, fr)
		if m != nil {
			delete(m.(*MapVal).m, keyOf(k))
		}
		return nil
	case "copy":
		dst := arg(0).(*SliceVal)
		n := 0
		switch src := arg(1).(type) {
		case *SliceVal:
			tmp := append([]any{}, (*src.arr)[src.off:src.off+src.len]...)
			for n < dst.len && n < len(tmp) {
				(*dst.arr)[dst.off+n] = tmp[n]
				n++
			}
		case string:
			for n < dst.len && n < len(src) {
				(*dst.arr)[dst.off+n] = uint64(src[n])
				n++
			}
		}
		return []any{int64(n)}
	case "panic":
		v := g.evalTo(call.Args[0], types.NewInterfaceType(nil, nil), sc, fr)
		panic(&goPanic{val: v, pos: g.it.pos(call)})
	case "recover":
		return []any{g.doRecover()}
	case "close":
		c := arg(0)
		if c == nil {
			panic(rtErr("close of nil channel"))
		}
		func() {
			defer func() {
				if recover() != nil {
					panic(rtErr("close of closed channel"))
				}
			}()
			close(c.(*ChanVal).ch)
		}()
		return nil
	case "min", "max":
		t := g.typeOf(call, fr)
		best := arg(0)
		for i := 1; i < len(call.Args); i++ {
			v := arg(i)
			less := binop(token.LSS, v, best, t).(bool)
			if (name == "min" && less) || (name == "max" && binop(token.GTR, v, best, t).(bool)) {
				best = v
			}
		}
		return []any{wrapInt(best, t)}
	case "clear":
		switch x := arg(0).(type) {
		case *MapVal:
			for k := range x.m {
				delete(x.m, k)
			}
		case *SliceVal:
			el := under(g.typeOf(call.Args[0], fr)).(*types.Slice).Elem()
			for i := 0; i < x.len; i++ {
				(*x.arr)[x.off+i] = zero(el)
			}
		}
		return nil
	case "print", "println":
		vals := make([]any, len(call.Args))
		for i := range call.Args {
			vals[i] = arg(i)
		}
		g.builtinPrint(vals, name == "println")
		return nil
	}
	panic(rtErr("playground: builtin " + name + " is not supported"))
}

func (g *G) builtinPrint(vals []any, ln bool) {
	s := ""
	for i, v := range vals {
		if ln && i > 0 {
			s += " "
		}
		s += fmt.Sprint(v)
	}
	if ln {
		s += "\n"
	}
	g.it.write(s) // real Go prints to stderr; we show it in the same output
}

func appendVals(base any, add []any, elem types.Type) any {
	var s SliceVal
	if base != nil {
		s = *base.(*SliceVal)
	}
	if len(add) == 0 {
		return base
	}
	newLen := s.len + len(add)
	if newLen <= s.cap {
		for i, v := range add {
			(*s.arr)[s.off+s.len+i] = v
		}
		return &SliceVal{arr: s.arr, off: s.off, len: newLen, cap: s.cap}
	}
	nc := growCap(s.cap, newLen, elem)
	arr := make([]any, nc)
	if s.arr != nil {
		copy(arr, (*s.arr)[s.off:s.off+s.len])
	}
	copy(arr[s.len:], add)
	for i := newLen; i < nc; i++ {
		arr[i] = zero(elem)
	}
	return &SliceVal{arr: &arr, len: newLen, cap: nc}
}

// ---------------- conversions ----------------

func (g *G) conversion(e ast.Expr, T types.Type, sc *Scope, fr *frame) any {
	from := g.typeOf(e, fr)
	v := g.eval(e, sc, fr)
	if isInterface(T) {
		return g.convertTo(v, from, T)
	}
	switch u := under(T).(type) {
	case *types.Basic:
		if u.Info()&types.IsString != 0 {
			switch x := v.(type) {
			case int64:
				return string(rune(x))
			case uint64:
				return string(rune(x))
			case *SliceVal:
				if isByteSlice(from) {
					b := make([]byte, x.len)
					for i := range b {
						b[i] = byte((*x.arr)[x.off+i].(uint64))
					}
					return string(b)
				}
				rs := make([]rune, x.len)
				for i := range rs {
					rs[i] = rune(toInt((*x.arr)[x.off+i]))
				}
				return string(rs)
			case nil:
				return ""
			}
			return v
		}
		return wrapInt(v, T)
	case *types.Slice:
		if s, ok := v.(string); ok {
			var arr []any
			if isByteSlice(T) {
				for i := 0; i < len(s); i++ {
					arr = append(arr, uint64(s[i]))
				}
			} else {
				for _, r := range s {
					arr = append(arr, int64(r))
				}
			}
			if arr == nil {
				arr = []any{}
			}
			c := len(arr)
			if isByteSlice(T) && c > 0 && c < 32 {
				c = 32
				for len(arr) < c {
					arr = append(arr, uint64(0))
				}
				arr = arr[:c]
				return &SliceVal{arr: &arr, len: len(s), cap: c}
			}
			return &SliceVal{arr: &arr, len: len(arr), cap: len(arr)}
		}
	}
	return copyVal(v)
}

func isByteSlice(t types.Type) bool {
	s, ok := under(t).(*types.Slice)
	if !ok {
		return false
	}
	b, ok := under(s.Elem()).(*types.Basic)
	return ok && b.Kind() == types.Uint8
}

var _ = utf8.RuneLen
