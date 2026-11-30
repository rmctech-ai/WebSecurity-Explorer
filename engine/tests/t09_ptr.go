package main

import "fmt"

type Counter struct{ hits int }

func (c *Counter) Inc() { c.hits++ }

func double(x *int) { *x = *x * 2 }

func noChange(x int) { x = 100 }

func main() {
	n := 5
	p := &n
	*p = 10
	fmt.Println(n, *p, p == &n)
	double(&n)
	noChange(n)
	fmt.Println(n)
	c := Counter{}
	c.Inc()
	c.Inc()
	fmt.Println(c.hits)
	cp := &c
	cp.Inc()
	fmt.Println(c.hits)
	arr := []int{1, 2, 3}
	q := &arr[1]
	*q = 20
	fmt.Println(arr)
	var nilp *int
	fmt.Println(nilp == nil)
	defer func() {
		fmt.Println("recovered:", recover())
	}()
	fmt.Println(*nilp)
}
