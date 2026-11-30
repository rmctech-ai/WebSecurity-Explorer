package main

import "fmt"

type Instance struct {
	ID     string
	Type   string
	Region string
	Tags   map[string]string
	Port   int
}

func (i Instance) Describe() string {
	return fmt.Sprintf("%s (%s) in %s", i.ID, i.Type, i.Region)
}

func (i *Instance) Resize(t string) { i.Type = t }

type Base struct{ Name string }

func (b Base) Hello() string { return "hi " + b.Name }

type Admin struct {
	Base
	Level int
}

type Point struct{ X, Y int }

func main() {
	web := Instance{ID: "i-123", Type: "t3.micro", Region: "ap-southeast-1"}
	fmt.Println(web.Describe())
	web.Resize("t3.large")
	fmt.Println(web.Type)
	copy1 := web
	copy1.ID = "i-999"
	fmt.Println(web.ID, copy1.ID)
	p := &web
	p.Port = 443
	fmt.Println(web.Port, (*p).Port)
	fmt.Println(web)
	fmt.Printf("%+v\n", Point{1, 2})
	fmt.Printf("%v %+v\n", &Point{3, 4}, &Point{5, 6})
	a := Admin{Base{"raul"}, 9}
	fmt.Println(a.Hello(), a.Name, a.Base.Name, a)
	anon := struct {
		Name string
		OK   bool
	}{"x", true}
	fmt.Println(anon)
	pts := []Point{{1, 2}, {3, 4}}
	for _, pt := range pts {
		pt.X = 100
	}
	fmt.Println(pts)
	for i := range pts {
		pts[i].X = 100
	}
	fmt.Println(pts, Point{1, 2} == Point{1, 2})
	var np *Point
	fmt.Println(np == nil, np)
	pp := new(Point)
	pp.Y = 7
	fmt.Println(*pp)
	fmt.Printf("%T %T\n", web, pp)
}
