package main

import (
	"errors"
	"fmt"
	"strings"
)

type Celsius float64

func (c Celsius) String() string { return fmt.Sprintf("%.1f°C", float64(c)) }

type Weekday int

const (
	Sunday Weekday = iota
	Monday
	Tuesday
)

func (d Weekday) String() string { return [...]string{"Sun", "Mon", "Tue"}[d] }

type Severity int

const (
	Low Severity = iota + 1
	Medium
	High
)

const (
	KB = 1 << (10 * (iota + 1))
	MB
	GB
)

type Handler func(string) string

type Logger interface{ Log(string) }
type LogCloser interface {
	Logger
	Close() error
}
type fileLog struct{ lines []string }

func (f *fileLog) Log(s string)  { f.lines = append(f.lines, s) }
func (f *fileLog) Close() error { return nil }

type Result struct {
	Name string
	Err  error
	Temp Celsius
	Tags []string
	Meta map[string]int
	Next *Result
}

func safeDiv(a, b int) (res int, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("recovered: %v", r)
		}
	}()
	res = a / b
	return
}

func tripled() (n int) {
	defer func() { n *= 3 }()
	n = 2
	return n
}

func main() {
	var t Celsius = 21.5
	fmt.Println(t, Monday, Tuesday+0, High, KB, MB, GB)
	fmt.Printf("%v %d %s %T\n", Monday, Monday, Monday, Monday)
	var h Handler = strings.ToUpper
	fmt.Println(h("ok"))
	var lc LogCloser = &fileLog{}
	lc.Log("a")
	lc.Log("b")
	fmt.Println(lc.(*fileLog).lines, lc.Close())
	r := Result{Name: "x", Err: errors.New("boom"), Temp: 3, Tags: nil, Meta: nil}
	fmt.Println(r)
	fmt.Printf("%+v\n", r)
	r2 := Result{Name: "y", Next: &r}
	fmt.Println(r2.Next.Name, r2.Next.Err)
	var err error
	fmt.Println(err, err == nil)
	fmt.Printf("[%v] [%s] [%d]\n", err, "s", 3)
	fmt.Println(safeDiv(10, 2))
	fmt.Println(safeDiv(1, 0))
	fmt.Println(tripled())
	f := lc.Log
	f("c")
	fmt.Println(len(lc.(*fileLog).lines))
	x := 1
	{
		x := 2
		x++
	}
	fmt.Println(x)
	s := "héllo"
	fmt.Println(s[1], s[0:1], len([]rune(s)), []rune(s)[1], string([]rune(s)[1]))
	fmt.Println(fmt.Sprint("a", 1, 2, "b"), fmt.Sprintln("x", 1))
	fmt.Printf("%6.2f|%-6v|%06.2f|%+d\n", 3.14159, "ab", 3.14159, 5)
	type pair struct {
		k string
		v int
	}
	ps := []pair{{"a", 1}}
	fmt.Printf("%v %+v\n", ps, ps)
	var ip *int
	var e2 error = (*fileErr)(nil)
	fmt.Println(ip, e2 == nil)
	fmt.Println(errors.Join(errors.New("a"), errors.New("b")))
}

type fileErr struct{}

func (*fileErr) Error() string { return "fe" }
