package main

import (
	"fmt"
	"math"
)

type Shape interface {
	Area() float64
	Perimeter() float64
}

type Rect struct{ W, H float64 }
type Circle struct{ R float64 }

func (r Rect) Area() float64       { return r.W * r.H }
func (r Rect) Perimeter() float64  { return 2 * (r.W + r.H) }
func (c Circle) Area() float64     { return math.Pi * c.R * c.R }
func (c Circle) Perimeter() float64 { return 2 * math.Pi * c.R }

type Server struct{ Name string }

func (s Server) String() string { return "server<" + s.Name + ">" }

type Alert struct{ Level int }

func (a *Alert) String() string { return fmt.Sprintf("ALERT-%d", a.Level) }

func describe(i interface{}) {
	switch v := i.(type) {
	case int:
		fmt.Println("int", v*2)
	case string:
		fmt.Println("string", len(v))
	case Shape:
		fmt.Printf("shape %.2f\n", v.Area())
	case nil:
		fmt.Println("nil!")
	default:
		fmt.Printf("other %T\n", v)
	}
}

func main() {
	shapes := []Shape{Rect{3, 4}, Circle{1}}
	total := 0.0
	for _, s := range shapes {
		fmt.Printf("%T %.2f %.2f\n", s, s.Area(), s.Perimeter())
		total += s.Area()
	}
	fmt.Printf("total %.3f\n", total)
	describe(42)
	describe("hello")
	describe(Rect{1, 2})
	describe(nil)
	describe(3.5)
	var sh Shape = Circle{2}
	if c, ok := sh.(Circle); ok {
		fmt.Println("circle radius", c.R)
	}
	_, ok := sh.(Rect)
	fmt.Println(ok)
	fmt.Println(Server{"web"}, []Server{{"a"}, {"b"}})
	al := Alert{3}
	fmt.Println(al, &al)
	var st fmt.Stringer = Server{"x"}
	fmt.Println(st.String())
	var e interface{} = 5
	var f interface{} = 5
	fmt.Println(e == f, e != nil)
	var s2 Shape
	fmt.Println(s2 == nil)
	fmt.Println(math.Sqrt(16), math.Max(3, 7), math.Floor(2.7), math.MaxInt64)
}
