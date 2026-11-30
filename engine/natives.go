package main

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"go/types"
	"math"
	"math/rand"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
)

var runtimeErrT types.Type // runtime.rtError, set after loading

func strSlice(v any) []string {
	if v == nil {
		return nil
	}
	s := v.(*SliceVal)
	out := make([]string, s.len)
	for i := range out {
		out[i] = (*s.arr)[s.off+i].(string)
	}
	return out
}

func mkStrSlice(ss []string) any {
	if ss == nil {
		return nil
	}
	arr := make([]any, len(ss))
	for i, s := range ss {
		arr[i] = s
	}
	return &SliceVal{arr: &arr, len: len(arr), cap: len(arr)}
}

func byteSlice(v any) []byte {
	if v == nil {
		return nil
	}
	s := v.(*SliceVal)
	out := make([]byte, s.len)
	for i := range out {
		out[i] = byte((*s.arr)[s.off+i].(uint64))
	}
	return out
}

func mkByteSlice(b []byte) any {
	arr := make([]any, len(b))
	for i, c := range b {
		arr[i] = uint64(c)
	}
	return &SliceVal{arr: &arr, len: len(arr), cap: len(arr)}
}

func one(v any) []any { return []any{v} }

type nmutex struct{ ch chan struct{} }
type nwg struct {
	mu sync.Mutex
	n  int
	ch chan struct{}
}

var handleMu sync.Mutex

func handle(recv any, mk func() any) any {
	sv := recv.(Ptr).load().(*StructVal)
	handleMu.Lock()
	defer handleMu.Unlock()
	if sv.f[0] == nil {
		sv.f[0] = mk()
	}
	return sv.f[0]
}

func (it *Interp) pkgFunc(g *G, pkg, name string) *Closure {
	p := it.pkgs[pkg]
	f := p.Scope().Lookup(name).(*types.Func)
	return g.funcValue(f, nil).(*Closure)
}

func (it *Interp) buildNatives() {
	n := map[string]func(g *G, a []any) []any{}
	S := func(v any) string { return v.(string) }
	I := func(v any) int { return int(toInt(v)) }
	F := func(v any) float64 { return v.(float64) }
	sliceArg := func(v any) *SliceVal {
		if iv, ok := v.(Iface); ok {
			v = iv.V
		}
		if v == nil {
			return &SliceVal{arr: &[]any{}}
		}
		return v.(*SliceVal)
	}

	// runtime
	n["runtime.rtError.Error"] = func(g *G, a []any) []any { return one(a[0].(string)) }
	n["runtime.NumGoroutine"] = func(g *G, a []any) []any { return one(int64(atomic.LoadInt32(&g.it.live))) }
	n["runtime.NumCPU"] = func(g *G, a []any) []any { return one(int64(8)) }

	// fmt
	n["fmt.Println"] = func(g *G, a []any) []any {
		s := g.sprint(sliceVals(a[0]), true)
		g.it.write(s)
		return []any{int64(len(s)), nil}
	}
	n["fmt.Print"] = func(g *G, a []any) []any {
		s := g.sprint(sliceVals(a[0]), false)
		g.it.write(s)
		return []any{int64(len(s)), nil}
	}
	n["fmt.Printf"] = func(g *G, a []any) []any {
		s := g.sprintf(S(a[0]), sliceVals(a[1]))
		g.it.write(s)
		return []any{int64(len(s)), nil}
	}
	n["fmt.Sprintf"] = func(g *G, a []any) []any { return one(g.sprintf(S(a[0]), sliceVals(a[1]))) }
	n["fmt.Sprint"] = func(g *G, a []any) []any { return one(g.sprint(sliceVals(a[0]), false)) }
	n["fmt.Sprintln"] = func(g *G, a []any) []any { return one(g.sprint(sliceVals(a[0]), true)) }
	n["fmt.Errorf"] = func(g *G, a []any) []any {
		args := sliceVals(a[1])
		msg := g.sprintf(S(a[0]), args)
		// find %w argument
		f := S(a[0])
		ai := 0
		var wrapped any
		for i := 0; i < len(f); i++ {
			if f[i] != '%' {
				continue
			}
			i++
			for i < len(f) && strings.ContainsRune("+-# 0123456789.", rune(f[i])) {
				i++
			}
			if i >= len(f) {
				break
			}
			if f[i] == '%' {
				continue
			}
			if f[i] == 'w' && ai < len(args) && wrapped == nil {
				wrapped = args[ai]
			}
			ai++
		}
		if wrapped != nil {
			return g.call(g.it.pkgFunc(g, "fmt", "newWrap"), []any{msg, wrapped})
		}
		return g.call(g.it.pkgFunc(g, "fmt", "newPlain"), []any{msg})
	}

	// errors.As
	n["errors.As"] = func(g *G, a []any) []any {
		err := a[0]
		tgt := a[1].(Iface)
		pt := tgt.T.(*types.Pointer)
		want := pt.Elem()
		unwrap := g.it.pkgFunc(g, "errors", "Unwrap")
		for err != nil {
			iv := err.(Iface)
			if isInterface(want) {
				if types.Implements(iv.T, under(want).(*types.Interface)) {
					tgt.V.(Ptr).store(iv)
					return one(true)
				}
			} else if types.Identical(iv.T, want) {
				tgt.V.(Ptr).store(copyVal(iv.V))
				return one(true)
			}
			err = g.call(unwrap, []any{err})[0]
		}
		return one(false)
	}

	// strings
	n["strings.ToUpper"] = func(g *G, a []any) []any { return one(strings.ToUpper(S(a[0]))) }
	n["strings.ToLower"] = func(g *G, a []any) []any { return one(strings.ToLower(S(a[0]))) }
	n["strings.Title"] = func(g *G, a []any) []any { return one(strings.Title(S(a[0]))) } //nolint
	n["strings.Contains"] = func(g *G, a []any) []any { return one(strings.Contains(S(a[0]), S(a[1]))) }
	n["strings.ContainsAny"] = func(g *G, a []any) []any { return one(strings.ContainsAny(S(a[0]), S(a[1]))) }
	n["strings.ContainsRune"] = func(g *G, a []any) []any { return one(strings.ContainsRune(S(a[0]), rune(toInt(a[1])))) }
	n["strings.HasPrefix"] = func(g *G, a []any) []any { return one(strings.HasPrefix(S(a[0]), S(a[1]))) }
	n["strings.HasSuffix"] = func(g *G, a []any) []any { return one(strings.HasSuffix(S(a[0]), S(a[1]))) }
	n["strings.Index"] = func(g *G, a []any) []any { return one(int64(strings.Index(S(a[0]), S(a[1])))) }
	n["strings.LastIndex"] = func(g *G, a []any) []any { return one(int64(strings.LastIndex(S(a[0]), S(a[1])))) }
	n["strings.Split"] = func(g *G, a []any) []any { return one(mkStrSlice(strings.Split(S(a[0]), S(a[1])))) }
	n["strings.SplitN"] = func(g *G, a []any) []any { return one(mkStrSlice(strings.SplitN(S(a[0]), S(a[1]), I(a[2])))) }
	n["strings.Join"] = func(g *G, a []any) []any { return one(strings.Join(strSlice(a[0]), S(a[1]))) }
	n["strings.Fields"] = func(g *G, a []any) []any { return one(mkStrSlice(strings.Fields(S(a[0])))) }
	n["strings.TrimSpace"] = func(g *G, a []any) []any { return one(strings.TrimSpace(S(a[0]))) }
	n["strings.Trim"] = func(g *G, a []any) []any { return one(strings.Trim(S(a[0]), S(a[1]))) }
	n["strings.TrimLeft"] = func(g *G, a []any) []any { return one(strings.TrimLeft(S(a[0]), S(a[1]))) }
	n["strings.TrimRight"] = func(g *G, a []any) []any { return one(strings.TrimRight(S(a[0]), S(a[1]))) }
	n["strings.TrimPrefix"] = func(g *G, a []any) []any { return one(strings.TrimPrefix(S(a[0]), S(a[1]))) }
	n["strings.TrimSuffix"] = func(g *G, a []any) []any { return one(strings.TrimSuffix(S(a[0]), S(a[1]))) }
	n["strings.Replace"] = func(g *G, a []any) []any { return one(strings.Replace(S(a[0]), S(a[1]), S(a[2]), I(a[3]))) }
	n["strings.ReplaceAll"] = func(g *G, a []any) []any { return one(strings.ReplaceAll(S(a[0]), S(a[1]), S(a[2]))) }
	n["strings.Repeat"] = func(g *G, a []any) []any {
		if I(a[1]) < 0 {
			panic(&goPanic{val: Iface{T: types.Typ[types.String], V: "strings: negative Repeat count"}})
		}
		return one(strings.Repeat(S(a[0]), I(a[1])))
	}
	n["strings.Count"] = func(g *G, a []any) []any { return one(int64(strings.Count(S(a[0]), S(a[1])))) }
	n["strings.EqualFold"] = func(g *G, a []any) []any { return one(strings.EqualFold(S(a[0]), S(a[1]))) }
	n["strings.Cut"] = func(g *G, a []any) []any {
		b, af, ok := strings.Cut(S(a[0]), S(a[1]))
		return []any{b, af, ok}
	}

	// strconv
	numErr := func(g *G, fn, num string, err error) any {
		rng := strings.Contains(err.Error(), "out of range")
		return g.call(g.it.pkgFunc(g, "strconv", "numErr"), []any{fn, num, rng})[0]
	}
	n["strconv.Itoa"] = func(g *G, a []any) []any { return one(strconv.Itoa(I(a[0]))) }
	n["strconv.Atoi"] = func(g *G, a []any) []any {
		v, err := strconv.Atoi(S(a[0]))
		if err != nil {
			return []any{int64(v), numErr(g, "Atoi", S(a[0]), err)}
		}
		return []any{int64(v), nil}
	}
	n["strconv.ParseInt"] = func(g *G, a []any) []any {
		v, err := strconv.ParseInt(S(a[0]), I(a[1]), I(a[2]))
		if err != nil {
			return []any{v, numErr(g, "ParseInt", S(a[0]), err)}
		}
		return []any{v, nil}
	}
	n["strconv.ParseFloat"] = func(g *G, a []any) []any {
		v, err := strconv.ParseFloat(S(a[0]), I(a[1]))
		if err != nil {
			return []any{v, numErr(g, "ParseFloat", S(a[0]), err)}
		}
		return []any{v, nil}
	}
	n["strconv.ParseBool"] = func(g *G, a []any) []any {
		v, err := strconv.ParseBool(S(a[0]))
		if err != nil {
			return []any{v, numErr(g, "ParseBool", S(a[0]), err)}
		}
		return []any{v, nil}
	}
	n["strconv.FormatInt"] = func(g *G, a []any) []any { return one(strconv.FormatInt(toInt(a[0]), I(a[1]))) }
	n["strconv.FormatFloat"] = func(g *G, a []any) []any {
		return one(strconv.FormatFloat(F(a[0]), byte(a[1].(uint64)), I(a[2]), I(a[3])))
	}
	n["strconv.FormatBool"] = func(g *G, a []any) []any { return one(strconv.FormatBool(a[0].(bool))) }
	n["strconv.Quote"] = func(g *G, a []any) []any { return one(strconv.Quote(S(a[0]))) }

	// math
	m1 := func(f func(float64) float64) func(g *G, a []any) []any {
		return func(g *G, a []any) []any { return one(f(F(a[0]))) }
	}
	m2 := func(f func(float64, float64) float64) func(g *G, a []any) []any {
		return func(g *G, a []any) []any { return one(f(F(a[0]), F(a[1]))) }
	}
	n["math.Sqrt"], n["math.Abs"], n["math.Floor"], n["math.Ceil"] = m1(math.Sqrt), m1(math.Abs), m1(math.Floor), m1(math.Ceil)
	n["math.Round"], n["math.Trunc"], n["math.Log"], n["math.Log2"] = m1(math.Round), m1(math.Trunc), m1(math.Log), m1(math.Log2)
	n["math.Log10"], n["math.Exp"], n["math.Cbrt"] = m1(math.Log10), m1(math.Exp), m1(math.Cbrt)
	n["math.Pow"], n["math.Max"], n["math.Min"], n["math.Mod"], n["math.Hypot"] = m2(math.Pow), m2(math.Max), m2(math.Min), m2(math.Mod), m2(math.Hypot)
	n["math.Inf"] = func(g *G, a []any) []any { return one(math.Inf(I(a[0]))) }
	n["math.NaN"] = func(g *G, a []any) []any { return one(math.NaN()) }
	n["math.IsNaN"] = func(g *G, a []any) []any { return one(math.IsNaN(F(a[0]))) }
	n["math.IsInf"] = func(g *G, a []any) []any { return one(math.IsInf(F(a[0]), I(a[1]))) }

	// sort
	n["sort.Ints"] = func(g *G, a []any) []any {
		s := sliceArg(a[0])
		vals := (*s.arr)[s.off : s.off+s.len]
		sort.SliceStable(vals, func(i, j int) bool { return toInt(vals[i]) < toInt(vals[j]) })
		return nil
	}
	n["sort.Float64s"] = func(g *G, a []any) []any {
		s := sliceArg(a[0])
		vals := (*s.arr)[s.off : s.off+s.len]
		sort.SliceStable(vals, func(i, j int) bool { return vals[i].(float64) < vals[j].(float64) })
		return nil
	}
	n["sort.Strings"] = func(g *G, a []any) []any {
		s := sliceArg(a[0])
		vals := (*s.arr)[s.off : s.off+s.len]
		sort.SliceStable(vals, func(i, j int) bool { return vals[i].(string) < vals[j].(string) })
		return nil
	}
	sortSlice := func(stable bool) func(g *G, a []any) []any {
		return func(g *G, a []any) []any {
			s := sliceArg(a[0])
			less := a[1].(*Closure)
			si := &interpSorter{g: g, s: s, less: less}
			if stable {
				sort.Stable(si)
			} else {
				sort.Sort(si)
			}
			return nil
		}
	}
	n["sort.Slice"], n["sort.SliceStable"] = sortSlice(false), sortSlice(true)
	n["sort.SearchInts"] = func(g *G, a []any) []any {
		s := sliceArg(a[0])
		x := toInt(a[1])
		return one(int64(sort.Search(s.len, func(i int) bool { return toInt((*s.arr)[s.off+i]) >= x })))
	}

	// time
	n["time.Duration.String"] = func(g *G, a []any) []any { return one(time.Duration(toInt(a[0])).String()) }
	n["time.Now"] = func(g *G, a []any) []any { return one(&StructVal{f: []any{time.Now().UnixNano()}}) }
	n["time.Time.Format"] = func(g *G, a []any) []any {
		ns := a[0].(*StructVal).f[0].(int64)
		return one(time.Unix(0, ns).UTC().Format(S(a[1])))
	}
	n["time.Time.Year"] = func(g *G, a []any) []any {
		return one(int64(time.Unix(0, a[0].(*StructVal).f[0].(int64)).UTC().Year()))
	}
	n["time.Sleep"] = func(g *G, a []any) []any {
		d := time.Duration(toInt(a[0]))
		atomic.AddInt32(&g.it.sleeping, 1)
		defer atomic.AddInt32(&g.it.sleeping, -1)
		select {
		case <-time.After(d):
		case <-g.it.done:
			panic(haltSignal{})
		}
		return nil
	}
	n["time.After"] = func(g *G, a []any) []any {
		d := time.Duration(toInt(a[0]))
		ch := &ChanVal{ch: make(chan any, 1), elem: g.it.pkgs["time"].Scope().Lookup("Time").Type()}
		atomic.AddInt32(&g.it.sleeping, 1)
		go func() {
			defer atomic.AddInt32(&g.it.sleeping, -1)
			select {
			case <-time.After(d):
				ch.ch <- &StructVal{f: []any{time.Now().UnixNano()}}
			case <-g.it.done:
			}
		}()
		return one(ch)
	}

	// sync
	mutexLock := func(g *G, a []any) []any {
		m := handle(a[0], func() any { return &nmutex{ch: make(chan struct{}, 1)} }).(*nmutex)
		select {
		case m.ch <- struct{}{}:
			return nil
		default:
		}
		g.blockAs("sync.Mutex.Lock", func() {
			select {
			case m.ch <- struct{}{}:
			case <-g.it.done:
				panic(haltSignal{})
			}
		})
		return nil
	}
	mutexUnlock := func(g *G, a []any) []any {
		m := handle(a[0], func() any { return &nmutex{ch: make(chan struct{}, 1)} }).(*nmutex)
		select {
		case <-m.ch:
		default:
			g.it.fatal("fatal error: sync: unlock of unlocked mutex")
			panic(haltSignal{})
		}
		return nil
	}
	n["sync.Mutex.Lock"], n["sync.Mutex.Unlock"] = mutexLock, mutexUnlock
	n["sync.RWMutex.Lock"], n["sync.RWMutex.Unlock"] = mutexLock, mutexUnlock
	n["sync.RWMutex.RLock"], n["sync.RWMutex.RUnlock"] = mutexLock, mutexUnlock
	wgOf := func(v any) *nwg { return handle(v, func() any { return &nwg{ch: make(chan struct{})} }).(*nwg) }
	wgAdd := func(g *G, w *nwg, d int) {
		w.mu.Lock()
		defer w.mu.Unlock()
		w.n += d
		if w.n < 0 {
			w.mu.Unlock()
			panic(&goPanic{val: Iface{T: types.Typ[types.String], V: "sync: negative WaitGroup counter"}})
		}
		if w.n == 0 {
			close(w.ch)
			w.ch = make(chan struct{})
		}
	}
	n["sync.WaitGroup.Add"] = func(g *G, a []any) []any { wgAdd(g, wgOf(a[0]), I(a[1])); return nil }
	n["sync.WaitGroup.Done"] = func(g *G, a []any) []any { wgAdd(g, wgOf(a[0]), -1); return nil }
	n["sync.WaitGroup.Wait"] = func(g *G, a []any) []any {
		w := wgOf(a[0])
		w.mu.Lock()
		if w.n == 0 {
			w.mu.Unlock()
			return nil
		}
		ch := w.ch
		w.mu.Unlock()
		g.blockAs("sync.WaitGroup.Wait", func() {
			select {
			case <-ch:
			case <-g.it.done:
				panic(haltSignal{})
			}
		})
		return nil
	}
	n["sync.WaitGroup.Go"] = func(g *G, a []any) []any {
		w := wgOf(a[0])
		wgAdd(g, w, 1)
		f := a[1].(*Closure)
		ng := &G{it: g.it, id: atomic.AddInt32(&g.it.nextG, 1)}
		atomic.AddInt32(&g.it.live, 1)
		go func() {
			defer atomic.AddInt32(&g.it.live, -1)
			defer func() {
				if r := recover(); r != nil {
					ng.it.handlePanic(r, ng)
				}
			}()
			defer wgAdd(ng, w, -1)
			ng.call(f, nil)
		}()
		return nil
	}

	// os
	env := map[string]string{"AWS_REGION": "ap-southeast-1", "HOME": "/home/raul", "USER": "raul", "APP_ENV": "dev"}
	n["os.Getenv"] = func(g *G, a []any) []any { return one(env[S(a[0])]) }
	n["os.LookupEnv"] = func(g *G, a []any) []any { v, ok := env[S(a[0])]; return []any{v, ok} }
	n["os.Exit"] = func(g *G, a []any) []any {
		g.it.exitCode = I(a[0])
		g.it.fatal("")
		panic(haltSignal{})
	}

	// unicode
	u1 := func(f func(rune) bool) func(g *G, a []any) []any {
		return func(g *G, a []any) []any { return one(f(rune(toInt(a[0])))) }
	}
	n["unicode.IsUpper"], n["unicode.IsLower"], n["unicode.IsDigit"] = u1(unicode.IsUpper), u1(unicode.IsLower), u1(unicode.IsDigit)
	n["unicode.IsLetter"], n["unicode.IsSpace"], n["unicode.IsPunct"], n["unicode.IsSymbol"] = u1(unicode.IsLetter), u1(unicode.IsSpace), u1(unicode.IsPunct), u1(unicode.IsSymbol)
	n["unicode.ToUpper"] = func(g *G, a []any) []any { return one(int64(unicode.ToUpper(rune(toInt(a[0]))))) }
	n["unicode.ToLower"] = func(g *G, a []any) []any { return one(int64(unicode.ToLower(rune(toInt(a[0]))))) }
	n["unicode/utf8.RuneCountInString"] = func(g *G, a []any) []any { return one(int64(utf8.RuneCountInString(S(a[0])))) }
	n["unicode/utf8.ValidString"] = func(g *G, a []any) []any { return one(utf8.ValidString(S(a[0]))) }

	// crypto & encoding
	toArr := func(b []byte) any {
		av := &ArrayVal{e: make([]any, len(b))}
		for i, c := range b {
			av.e[i] = uint64(c)
		}
		return av
	}
	n["crypto/sha256.Sum256"] = func(g *G, a []any) []any { s := sha256.Sum256(byteSlice(a[0])); return one(toArr(s[:])) }
	n["crypto/md5.Sum"] = func(g *G, a []any) []any { s := md5.Sum(byteSlice(a[0])); return one(toArr(s[:])) }
	n["encoding/hex.EncodeToString"] = func(g *G, a []any) []any { return one(hex.EncodeToString(byteSlice(a[0]))) }
	n["encoding/hex.DecodeString"] = func(g *G, a []any) []any {
		b, err := hex.DecodeString(S(a[0]))
		if err != nil {
			return []any{mkByteSlice(b), g.call(g.it.pkgFunc(g, "fmt", "newPlain"), []any{err.Error()})[0]}
		}
		return []any{mkByteSlice(b), nil}
	}
	enc := func(v any) *base64.Encoding {
		f := v.(Ptr).load().(*StructVal).f
		raw := len(f) > 1 && f[1].(bool)
		if f[0].(bool) {
			if raw {
				return base64.RawURLEncoding
			}
			return base64.URLEncoding
		}
		if raw {
			return base64.RawStdEncoding
		}
		return base64.StdEncoding
	}
	n["encoding/base64.Encoding.EncodeToString"] = func(g *G, a []any) []any { return one(enc(a[0]).EncodeToString(byteSlice(a[1]))) }
	n["encoding/base64.Encoding.DecodeString"] = func(g *G, a []any) []any {
		b, err := enc(a[0]).DecodeString(S(a[1]))
		if err != nil {
			return []any{mkByteSlice(b), g.call(g.it.pkgFunc(g, "fmt", "newPlain"), []any{err.Error()})[0]}
		}
		return []any{mkByteSlice(b), nil}
	}
	n["encoding/json.Marshal"] = func(g *G, a []any) []any {
		b, err := g.jsonMarshal(a[0], "", "")
		if err != "" {
			return []any{nil, g.call(g.it.pkgFunc(g, "fmt", "newPlain"), []any{err})[0]}
		}
		return []any{mkByteSlice(b), nil}
	}
	n["encoding/json.MarshalIndent"] = func(g *G, a []any) []any {
		b, err := g.jsonMarshal(a[0], S(a[1]), S(a[2]))
		if err != "" {
			return []any{nil, g.call(g.it.pkgFunc(g, "fmt", "newPlain"), []any{err})[0]}
		}
		return []any{mkByteSlice(b), nil}
	}
	n["encoding/json.Unmarshal"] = func(g *G, a []any) []any {
		if err := g.jsonUnmarshal(byteSlice(a[0]), a[1]); err != "" {
			return one(g.call(g.it.pkgFunc(g, "fmt", "newPlain"), []any{err})[0])
		}
		return []any{nil}
	}
	n["encoding/json.Valid"] = func(g *G, a []any) []any { return one(json.Valid(byteSlice(a[0]))) }

	// regexp
	mkRe := func(re *regexp.Regexp) any { return Ptr{cell: &Cell{v: &StructVal{f: []any{re}}}} }
	reOf := func(v any) *regexp.Regexp {
		if v == nil {
			panic(rtErr("runtime error: invalid memory address or nil pointer dereference"))
		}
		return v.(Ptr).load().(*StructVal).f[0].(*regexp.Regexp)
	}
	n["regexp.MustCompile"] = func(g *G, a []any) []any {
		re, err := regexp.Compile(S(a[0]))
		if err != nil {
			panic(&goPanic{val: Iface{T: types.Typ[types.String], V: "regexp: Compile(" + strconv.Quote(S(a[0])) + "): " + err.Error()}})
		}
		return one(mkRe(re))
	}
	n["regexp.Compile"] = func(g *G, a []any) []any {
		re, err := regexp.Compile(S(a[0]))
		if err != nil {
			return []any{nil, g.call(g.it.pkgFunc(g, "fmt", "newPlain"), []any{err.Error()})[0]}
		}
		return []any{mkRe(re), nil}
	}
	n["regexp.MatchString"] = func(g *G, a []any) []any {
		ok, err := regexp.MatchString(S(a[0]), S(a[1]))
		if err != nil {
			return []any{false, g.call(g.it.pkgFunc(g, "fmt", "newPlain"), []any{err.Error()})[0]}
		}
		return []any{ok, nil}
	}
	n["regexp.Regexp.MatchString"] = func(g *G, a []any) []any { return one(reOf(a[0]).MatchString(S(a[1]))) }
	n["regexp.Regexp.FindString"] = func(g *G, a []any) []any { return one(reOf(a[0]).FindString(S(a[1]))) }
	n["regexp.Regexp.FindAllString"] = func(g *G, a []any) []any { return one(mkStrSlice(reOf(a[0]).FindAllString(S(a[1]), I(a[2])))) }
	n["regexp.Regexp.FindStringSubmatch"] = func(g *G, a []any) []any { return one(mkStrSlice(reOf(a[0]).FindStringSubmatch(S(a[1])))) }
	n["regexp.Regexp.ReplaceAllString"] = func(g *G, a []any) []any { return one(reOf(a[0]).ReplaceAllString(S(a[1]), S(a[2]))) }
	n["regexp.Regexp.String"] = func(g *G, a []any) []any { return one(reOf(a[0]).String()) }

	// math/rand
	n["math/rand.Intn"] = func(g *G, a []any) []any { return one(int64(rand.Intn(I(a[0])))) }
	n["math/rand.Float64"] = func(g *G, a []any) []any { return one(rand.Float64()) }
	n["math/rand.Seed"] = func(g *G, a []any) []any { return nil }
	n["math/rand/v2.IntN"] = func(g *G, a []any) []any { return one(int64(rand.Intn(I(a[0])))) }
	n["math/rand/v2.Float64"] = func(g *G, a []any) []any { return one(rand.Float64()) }

	addCryptoNatives(n)
	it.natives = n
}

func sliceVals(v any) []any {
	if v == nil {
		return nil
	}
	s := v.(*SliceVal)
	return (*s.arr)[s.off : s.off+s.len]
}

type interpSorter struct {
	g    *G
	s    *SliceVal
	less *Closure
}

func (x *interpSorter) Len() int { return x.s.len }
func (x *interpSorter) Less(i, j int) bool {
	return x.g.call(x.less, []any{int64(i), int64(j)})[0].(bool)
}
func (x *interpSorter) Swap(i, j int) {
	a := *x.s.arr
	a[x.s.off+i], a[x.s.off+j] = a[x.s.off+j], a[x.s.off+i]
}
