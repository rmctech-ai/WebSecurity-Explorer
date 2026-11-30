package main

// Go source for the standard-library subset available in the playground.
// Functions without a body are implemented natively (see natives.go);
// functions with a body run in the interpreter like user code.

var stubSrc = map[string]string{
	"runtime": `package runtime
type rtError string
func (e rtError) Error() string
func (e rtError) RuntimeError() {}
func NumGoroutine() int
func NumCPU() int
const GOOS = "js"
const GOARCH = "wasm"
`,
	"errors": `package errors
type errorString struct{ s string }
func (e *errorString) Error() string { return e.s }
func New(text string) error { return &errorString{text} }
func Unwrap(err error) error {
	u, ok := err.(interface{ Unwrap() error })
	if !ok {
		return nil
	}
	return u.Unwrap()
}
func Is(err, target error) bool {
	if err == nil || target == nil {
		return err == target
	}
	for {
		if err == target {
			return true
		}
		if x, ok := err.(interface{ Is(error) bool }); ok && x.Is(target) {
			return true
		}
		if j, ok := err.(interface{ Unwrap() []error }); ok {
			for _, e := range j.Unwrap() {
				if Is(e, target) {
					return true
				}
			}
			return false
		}
		err = Unwrap(err)
		if err == nil {
			return false
		}
	}
}
func As(err error, target any) bool
type joinError struct{ errs []error }
func (e *joinError) Error() string {
	s := ""
	for i, err := range e.errs {
		if i > 0 {
			s += "\n"
		}
		s += err.Error()
	}
	return s
}
func (e *joinError) Unwrap() []error { return e.errs }
func Join(errs ...error) error {
	var out []error
	for _, e := range errs {
		if e != nil {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return &joinError{out}
}
`,
	"fmt": `package fmt
import "errors"
type Stringer interface{ String() string }
func Println(a ...any) (n int, err error)
func Printf(format string, a ...any) (n int, err error)
func Print(a ...any) (n int, err error)
func Sprintf(format string, a ...any) string
func Sprint(a ...any) string
func Sprintln(a ...any) string
func Errorf(format string, a ...any) error
func Sscan(str string, a ...any) (n int, err error)
type wrapError struct {
	msg string
	err error
}
func (e *wrapError) Error() string { return e.msg }
func (e *wrapError) Unwrap() error { return e.err }
func newWrap(msg string, err error) error { return &wrapError{msg, err} }
func newPlain(msg string) error { return errors.New(msg) }
`,
	"strings": `package strings
func ToUpper(s string) string
func ToLower(s string) string
func Title(s string) string
func Contains(s, substr string) bool
func ContainsAny(s, chars string) bool
func ContainsRune(s string, r rune) bool
func HasPrefix(s, prefix string) bool
func HasSuffix(s, suffix string) bool
func Index(s, substr string) int
func LastIndex(s, substr string) int
func Split(s, sep string) []string
func SplitN(s, sep string, n int) []string
func Join(elems []string, sep string) string
func Fields(s string) []string
func TrimSpace(s string) string
func Trim(s, cutset string) string
func TrimLeft(s, cutset string) string
func TrimRight(s, cutset string) string
func TrimPrefix(s, prefix string) string
func TrimSuffix(s, suffix string) string
func Replace(s, old, new string, n int) string
func ReplaceAll(s, old, new string) string
func Repeat(s string, count int) string
func Count(s, substr string) int
func EqualFold(s, t string) bool
func Cut(s, sep string) (before, after string, found bool)
type Builder struct{ buf []byte }
func (b *Builder) WriteString(s string) (int, error) { b.buf = append(b.buf, s...); return len(s), nil }
func (b *Builder) WriteByte(c byte) error { b.buf = append(b.buf, c); return nil }
func (b *Builder) WriteRune(r rune) (int, error) { s := string(r); b.buf = append(b.buf, s...); return len(s), nil }
func (b *Builder) String() string { return string(b.buf) }
func (b *Builder) Len() int { return len(b.buf) }
func (b *Builder) Reset() { b.buf = nil }
`,
	"strconv": `package strconv
import "errors"
var ErrSyntax = errors.New("invalid syntax")
var ErrRange = errors.New("value out of range")
type NumError struct {
	Func string
	Num  string
	Err  error
}
func (e *NumError) Error() string { return "strconv." + e.Func + ": " + "parsing " + Quote(e.Num) + ": " + e.Err.Error() }
func (e *NumError) Unwrap() error { return e.Err }
func numErr(fn, num string, rng bool) error {
	if rng {
		return &NumError{fn, num, ErrRange}
	}
	return &NumError{fn, num, ErrSyntax}
}
func Itoa(i int) string
func Atoi(s string) (int, error)
func ParseInt(s string, base int, bitSize int) (int64, error)
func ParseFloat(s string, bitSize int) (float64, error)
func ParseBool(str string) (bool, error)
func FormatInt(i int64, base int) string
func FormatFloat(f float64, fmt byte, prec, bitSize int) string
func FormatBool(b bool) string
func Quote(s string) string
`,
	"math": `package math
const (
	E   = 2.71828182845904523536028747135266249775724709369995957496696763
	Pi  = 3.14159265358979323846264338327950288419716939937510582097494459
	Sqrt2 = 1.41421356237309504880168872420969807856967187537694807317667974
	MaxInt    = 1<<63 - 1
	MinInt    = -1 << 63
	MaxInt8   = 1<<7 - 1
	MinInt8   = -1 << 7
	MaxInt16  = 1<<15 - 1
	MinInt16  = -1 << 15
	MaxInt32  = 1<<31 - 1
	MinInt32  = -1 << 31
	MaxInt64  = 1<<63 - 1
	MinInt64  = -1 << 63
	MaxUint8  = 1<<8 - 1
	MaxUint16 = 1<<16 - 1
	MaxUint32 = 1<<32 - 1
	MaxUint64 = 1<<64 - 1
	MaxFloat64 = 0x1p1023 * (1 + (1 - 0x1p-52))
	SmallestNonzeroFloat64 = 0x1p-1022 * 0x1p-52
)
func Sqrt(x float64) float64
func Pow(x, y float64) float64
func Abs(x float64) float64
func Floor(x float64) float64
func Ceil(x float64) float64
func Round(x float64) float64
func Trunc(x float64) float64
func Max(x, y float64) float64
func Min(x, y float64) float64
func Mod(x, y float64) float64
func Inf(sign int) float64
func NaN() float64
func IsNaN(f float64) bool
func IsInf(f float64, sign int) bool
func Log(x float64) float64
func Log2(x float64) float64
func Log10(x float64) float64
func Exp(x float64) float64
func Cbrt(x float64) float64
func Hypot(p, q float64) float64
`,
	"sort": `package sort
func Ints(x []int)
func Strings(x []string)
func Float64s(x []float64)
func Slice(x any, less func(i, j int) bool)
func SliceStable(x any, less func(i, j int) bool)
func SearchInts(a []int, x int) int
`,
	"slices": `package slices
type ordered interface {
	~int | ~int8 | ~int16 | ~int32 | ~int64 | ~uint | ~uint8 | ~uint16 | ~uint32 | ~uint64 | ~uintptr | ~float32 | ~float64 | ~string
}
func Contains[S ~[]E, E comparable](s S, v E) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}
func Index[S ~[]E, E comparable](s S, v E) int {
	for i, x := range s {
		if x == v {
			return i
		}
	}
	return -1
}
func Equal[S ~[]E, E comparable](s1, s2 S) bool {
	if len(s1) != len(s2) {
		return false
	}
	for i := range s1 {
		if s1[i] != s2[i] {
			return false
		}
	}
	return true
}
func Reverse[S ~[]E, E any](s S) {
	for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
		s[i], s[j] = s[j], s[i]
	}
}
func Sort[S ~[]E, E ordered](x S) {
	for i := 1; i < len(x); i++ {
		for j := i; j > 0 && x[j] < x[j-1]; j-- {
			x[j], x[j-1] = x[j-1], x[j]
		}
	}
}
func SortFunc[S ~[]E, E any](x S, cmp func(a, b E) int) {
	for i := 1; i < len(x); i++ {
		for j := i; j > 0 && cmp(x[j], x[j-1]) < 0; j-- {
			x[j], x[j-1] = x[j-1], x[j]
		}
	}
}
func Max[S ~[]E, E ordered](x S) E {
	if len(x) < 1 {
		panic("slices.Max: empty list")
	}
	m := x[0]
	for _, v := range x[1:] {
		if v > m {
			m = v
		}
	}
	return m
}
func Min[S ~[]E, E ordered](x S) E {
	if len(x) < 1 {
		panic("slices.Min: empty list")
	}
	m := x[0]
	for _, v := range x[1:] {
		if v < m {
			m = v
		}
	}
	return m
}
`,
	"time": `package time
type Duration int64
const (
	Nanosecond  Duration = 1
	Microsecond          = 1000 * Nanosecond
	Millisecond          = 1000 * Microsecond
	Second               = 1000 * Millisecond
	Minute               = 60 * Second
	Hour                 = 60 * Minute
)
func (d Duration) String() string
func (d Duration) Seconds() float64 { return float64(d) / 1e9 }
func (d Duration) Milliseconds() int64 { return int64(d) / 1e6 }
func (d Duration) Minutes() float64 { return float64(d) / 6e10 }
type Time struct{ ns int64 }
func Now() Time
func Since(t Time) Duration { return Now().Sub(t) }
func (t Time) Sub(u Time) Duration { return Duration(t.ns - u.ns) }
func (t Time) Unix() int64 { return t.ns / 1e9 }
func (t Time) Format(layout string) string
func (t Time) Year() int
func Sleep(d Duration)
func After(d Duration) <-chan Time
const RFC3339 = "2006-01-02T15:04:05Z07:00"
const Kitchen = "3:04PM"
const DateTime = "2006-01-02 15:04:05"
`,
	"sync": `package sync
type Mutex struct{ h any }
func (m *Mutex) Lock()
func (m *Mutex) Unlock()
type RWMutex struct{ h any }
func (m *RWMutex) Lock()
func (m *RWMutex) Unlock()
func (m *RWMutex) RLock()
func (m *RWMutex) RUnlock()
type WaitGroup struct{ h any }
func (wg *WaitGroup) Add(delta int)
func (wg *WaitGroup) Done()
func (wg *WaitGroup) Wait()
func (wg *WaitGroup) Go(f func())
type Once struct {
	done bool
	m    Mutex
}
func (o *Once) Do(f func()) {
	if o.done {
		return
	}
	o.m.Lock()
	defer o.m.Unlock()
	if !o.done {
		defer func() { o.done = true }()
		f()
	}
}
`,
	"os": `package os
func Getenv(key string) string
func LookupEnv(key string) (string, bool)
func Exit(code int)
var Args = []string{"/tmp/go-build/prog"}
`,
	"unicode": `package unicode
func IsUpper(r rune) bool
func IsLower(r rune) bool
func IsDigit(r rune) bool
func IsLetter(r rune) bool
func IsSpace(r rune) bool
func IsPunct(r rune) bool
func IsSymbol(r rune) bool
func ToUpper(r rune) rune
func ToLower(r rune) rune
`,
	"unicode/utf8": `package utf8
func RuneCountInString(s string) int
func ValidString(s string) bool
`,
	"crypto/sha256": `package sha256
const Size = 32
func Sum256(data []byte) [Size]byte
`,
	"crypto/md5": `package md5
const Size = 16
func Sum(data []byte) [Size]byte
`,
	"encoding/hex": `package hex
func EncodeToString(src []byte) string
func DecodeString(s string) ([]byte, error)
`,
	"encoding/base64": `package base64
type Encoding struct{ url bool }
var StdEncoding = &Encoding{false}
var URLEncoding = &Encoding{true}
func (e *Encoding) EncodeToString(src []byte) string
func (e *Encoding) DecodeString(s string) ([]byte, error)
`,
	"encoding/json": `package json
func Marshal(v any) ([]byte, error)
func MarshalIndent(v any, prefix, indent string) ([]byte, error)
func Unmarshal(data []byte, v any) error
func Valid(data []byte) bool
`,
	"regexp": `package regexp
type Regexp struct{ h any }
func MustCompile(str string) *Regexp
func Compile(expr string) (*Regexp, error)
func MatchString(pattern string, s string) (matched bool, err error)
func (re *Regexp) MatchString(s string) bool
func (re *Regexp) FindString(s string) string
func (re *Regexp) FindAllString(s string, n int) []string
func (re *Regexp) FindStringSubmatch(s string) []string
func (re *Regexp) ReplaceAllString(src, repl string) string
func (re *Regexp) String() string
`,
	"math/rand": `package rand
func Intn(n int) int
func Float64() float64
func Seed(seed int64)
`,
	"math/rand/v2": `package rand
func IntN(n int) int
func Float64() float64
`,
}
