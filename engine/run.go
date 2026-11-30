package main

import (
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

type Result struct {
	Out      string `json:"out"`
	Err      string `json:"err"`
	Exit     int    `json:"exit"`
	Compile  bool   `json:"compile"`
	Elapsed  int64  `json:"ms"`
}

var unsupportedPkgs = map[string]string{
	"net/http": "net/http needs a real network",
	"net":      "net needs a real network",
	"os/exec":  "os/exec runs programs on your computer",
	"io/ioutil": "file access needs your computer",
	"bufio":    "reading input/files needs your computer",
	"io":       "file and stream I/O needs your computer",
	"context":  "context is shown in lessons but not in this playground",
	"log":      "use fmt.Println instead of log here",
	"flag":     "command-line flags need a terminal",
	"path/filepath": "file paths need your computer",
}

type Interp2 = Interp

func (it *Interp) importer() importerFunc {
	return func(path string) (*types.Package, error) {
		if p, ok := it.pkgs[path]; ok {
			return p, nil
		}
		src, ok := stubSrc[path]
		if !ok {
			return nil, fmt.Errorf("not available")
		}
		f, err := parser.ParseFile(it.fset, "$GOROOT/"+path+".go", src, 0)
		if err != nil {
			return nil, fmt.Errorf("stub %s: %v", path, err)
		}
		conf := types.Config{Importer: it.importer(), Error: func(error) {}}
		pkg, err := conf.Check(path, it.fset, []*ast.File{f}, it.info)
		if err != nil {
			return nil, fmt.Errorf("stub %s: %v", path, err)
		}
		it.pkgs[path] = pkg
		it.collectDecls(f)
		it.initOrder = append(it.initOrder, pkgInit{pkg, append([]*types.Initializer{}, it.info.InitOrder...), nil})
		return pkg, nil
	}
}

type pkgInit struct {
	pkg   *types.Package
	inits []*types.Initializer
	file  *ast.File
}

func (it *Interp) collectDecls(f *ast.File) {
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok {
			if o, ok := it.info.Defs[fd.Name].(*types.Func); ok {
				it.decls[o] = fd
			}
		}
	}
}

func compileError(lines []string) Result {
	if len(lines) > 10 {
		lines = append(lines[:10], "too many errors")
	}
	return Result{Err: "# command-line-arguments\n" + strings.Join(lines, "\n") + "\n", Exit: 1, Compile: true}
}

func posStr(fset *token.FileSet, p token.Pos) string {
	ps := fset.Position(p)
	return fmt.Sprintf("./prog.go:%d:%d", ps.Line, ps.Column)
}

// Run compiles (type-checks) and interprets a Go program.
func Run(src string) Result {
	start := time.Now()
	it := &Interp{
		fset:  token.NewFileSet(),
		decls: map[*types.Func]*ast.FuncDecl{},
		info: &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Implicits:  map[ast.Node]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
			Instances:  map[*ast.Ident]types.Instance{},
			Scopes:     map[ast.Node]*types.Scope{},
		},
		pkgs: map[string]*types.Package{},
		done: make(chan struct{}),
	}
	it.buildNatives()
	f, err := parser.ParseFile(it.fset, "prog.go", src, parser.AllErrors)
	if err != nil {
		var lines []string
		if el, ok := err.(scanner.ErrorList); ok {
			for _, e := range el {
				lines = append(lines, fmt.Sprintf("./prog.go:%d:%d: %s", e.Pos.Line, e.Pos.Column, e.Msg))
			}
		} else {
			lines = append(lines, err.Error())
		}
		return compileError(lines)
	}
	if f.Name.Name != "main" {
		return Result{Err: "package command-line-arguments is not a main package\n", Exit: 1, Compile: true}
	}
	var lines []string
	for _, im := range f.Imports {
		p := strings.Trim(im.Path.Value, `"`)
		if why, bad := unsupportedPkgs[p]; bad {
			lines = append(lines, fmt.Sprintf("%s: package %s is not available in this browser playground (%s). Run this program on your computer with: go run .", posStr(it.fset, im.Pos()), p, why))
		} else if _, ok := stubSrc[p]; !ok {
			lines = append(lines, fmt.Sprintf("%s: package %s is not in the playground. Available: fmt, strings, strconv, errors, math, sort, slices, time, sync, os, unicode, encoding/json, encoding/hex, encoding/base64, crypto/sha256, crypto/md5, regexp, math/rand", posStr(it.fset, im.Pos()), p))
		}
	}
	if len(lines) > 0 {
		return compileError(lines)
	}
	// load runtime stub always (for recovered runtime errors)
	if _, err := it.importer()("runtime"); err != nil {
		return Result{Err: err.Error(), Exit: 1}
	}
	runtimeErrT = it.pkgs["runtime"].Scope().Lookup("rtError").Type()
	var terrs []types.Error
	conf := types.Config{Importer: it.importer(), Error: func(e error) {
		if te, ok := e.(types.Error); ok && !te.Soft || ok {
			terrs = append(terrs, e.(types.Error))
		}
	}}
	pkg, _ := conf.Check("main", it.fset, []*ast.File{f}, it.info)
	if len(terrs) > 0 {
		sort.SliceStable(terrs, func(i, j int) bool { return terrs[i].Pos < terrs[j].Pos })
		for _, e := range terrs {
			if strings.HasPrefix(e.Msg, "could not import") {
				continue
			}
			lines = append(lines, posStr(it.fset, e.Pos)+": "+e.Msg)
		}
		if len(lines) > 0 {
			return compileError(lines)
		}
	}
	it.collectDecls(f)
	it.initOrder = append(it.initOrder, pkgInit{pkg, append([]*types.Initializer{}, it.info.InitOrder...), f})
	mainObj, _ := pkg.Scope().Lookup("main").(*types.Func)
	if mainObj == nil {
		return compileError([]string{"runtime.main_main·f: function main is undeclared in the main package"})
	}

	// run
	it.globals = newScope(nil)
	atomic.StoreInt32(&it.live, 1)
	res := make(chan struct{})
	g := &G{it: it, id: 1}
	atomic.StoreInt32(&it.nextG, 1)
	go func() {
		defer close(res)
		defer func() {
			if r := recover(); r != nil {
				it.handlePanic(r, g)
			}
		}()
		for _, pi := range it.initOrder {
			for _, name := range pi.pkg.Scope().Names() {
				if v, ok := pi.pkg.Scope().Lookup(name).(*types.Var); ok {
					it.globals.vars[v] = &Cell{v: zero(v.Type())}
				}
			}
			for _, in := range pi.inits {
				fr := &frame{}
				if len(in.Lhs) == 1 {
					it.globals.vars[in.Lhs[0]].v = g.evalTo(in.Rhs, in.Lhs[0].Type(), it.globals, fr)
				} else {
					vals := g.evalMulti(in.Rhs, it.globals, fr)
					for i, l := range in.Lhs {
						if l != nil {
							it.globals.vars[l].v = vals[i]
						}
					}
				}
			}
			if pi.file != nil {
				for _, d := range pi.file.Decls {
					if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == "init" && fd.Recv == nil {
						g.call(&Closure{decl: fd, env: it.globals}, nil)
					}
				}
			}
		}
		g.call(&Closure{decl: it.decls[mainObj], env: it.globals}, nil)
	}()
	// watchdog: deadlock + timeout
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	suspicious := 0
	var lastSteps int64 = -1
	timeout := time.After(10 * time.Second)
loop:
	for {
		select {
		case <-res:
			break loop
		case <-timeout:
			it.fatal("timeout running program (10 s limit in the playground)")
			it.exitCode = 2
			<-res
			break loop
		case <-tick.C:
			live, blocked, sleeping := atomic.LoadInt32(&it.live), atomic.LoadInt32(&it.blocked), atomic.LoadInt32(&it.sleeping)
			steps := atomic.LoadInt64(&it.steps)
			if live > 0 && blocked >= live && sleeping == 0 && steps == lastSteps {
				suspicious++
				if suspicious >= 3 {
					w := it.mainWait
					if w == "" {
						w = "semacquire"
					}
					it.fatal("fatal error: all goroutines are asleep - deadlock!\n\ngoroutine 1 [" + w + "]:\nmain.main()\n\tprog.go\nexit status 2")
					it.exitCode = 2
				}
			} else {
				suspicious = 0
			}
			lastSteps = steps
		}
	}
	// main returned: stop other goroutines
	if atomic.CompareAndSwapInt32(&it.halted, 0, 1) {
		close(it.done)
	}
	it.mu.Lock()
	out := it.out.String()
	fail := it.failure
	it.mu.Unlock()
	r := Result{Out: out, Exit: it.exitCode, Elapsed: time.Since(start).Milliseconds()}
	if fail != "" {
		r.Err = fail + "\n"
		if r.Exit == 0 {
			r.Exit = 2
		}
	} else if it.exitCode != 0 {
		r.Err = fmt.Sprintf("exit status %d\n", it.exitCode)
	}
	return r
}

func (it *Interp) handlePanic(r any, g *G) {
	if _, ok := r.(haltSignal); ok {
		return
	}
	p := toGoPanic(r)
	var msg string
	if p.val != nil {
		gg := &G{it: it}
		iv, _ := p.val.(Iface)
		switch {
		case isErrorT(iv.T):
			m := gg.dynMethod(iv, "Error")
			msg = gg.call(m, nil)[0].(string)
		case iv.T != nil && isStringType(under(iv.T)) && types.Identical(iv.T, types.Typ[types.String]):
			msg = iv.V.(string)
		case iv.T != nil && hasMethod(iv.T, "String") && false:
		default:
			msg = gg.formatArg(unbox(p.val), fmtSpec{verb: 'v'}, 0)
			if iv.T != nil {
				if _, named := iv.T.(*types.Named); named {
					msg = types.TypeString(iv.T, qual) + "(" + msg + ")"
				}
			}
		}
		if iv.T != nil && isErrorT(iv.T) {
			// fmt.Errorf etc: Go prints the Error() text
		}
	} else {
		msg = p.msg
		if strings.HasPrefix(msg, "playground:") {
			it.fatal(msg)
			it.exitCode = 2
			return
		}
	}
	gname := "main.main()"
	if g != nil && g.id != 1 {
		gname = "created by main.main"
	}
	gid := int32(1)
	if g != nil {
		gid = g.id
	}
	extra := ""
	if p.msg != "" && p.val == nil && !strings.HasPrefix(p.msg, "runtime error") && !strings.HasPrefix(p.msg, "send on") && !strings.HasPrefix(p.msg, "close of") && !strings.HasPrefix(p.msg, "assignment to") && !strings.HasPrefix(p.msg, "interface conversion") {
		extra = ""
	}
	if strings.HasPrefix(msg, "runtime error") || strings.HasPrefix(msg, "assignment to entry") || strings.HasPrefix(msg, "interface conversion") {
		if p.val == nil {
			if strings.HasPrefix(msg, "assignment to entry") {
				msg = msg
			}
		}
	}
	if p.val == nil && strings.Contains(msg, "nil pointer dereference") {
		msg += "\n[signal SIGSEGV: segmentation violation]"
	}
	it.fatal(fmt.Sprintf("panic: %s%s\n\ngoroutine %d [running]:\n%s\n\tprog.go\nexit status 2", msg, extra, gid, gname))
	it.exitCode = 2
}

func isErrorT(t types.Type) bool {
	if t == nil {
		return false
	}
	errT := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	return types.Implements(t, errT)
}

// Format runs gofmt.
func Format(src string) (string, string) {
	b, err := format.Source([]byte(src))
	if err != nil {
		return src, strings.ReplaceAll(err.Error(), "<standard input>", "prog.go")
	}
	return string(b), ""
}

type importerFunc func(path string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }
