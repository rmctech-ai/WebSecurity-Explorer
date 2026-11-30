package main

import (
	"errors"
	"fmt"
	"strings"
)

func add(a, b int) int { return a + b }

func divide(a, b float64) (float64, error) {
	if b == 0 {
		return 0, errors.New("cannot divide by zero")
	}
	return a / b, nil
}

func split(sum int) (x, y int) {
	x = sum * 4 / 9
	y = sum - x
	return
}

func sum(nums ...int) int {
	t := 0
	for _, n := range nums {
		t += n
	}
	return t
}

func apply(f func(int) int, v int) int { return f(v) }

func counter() func() int {
	c := 0
	return func() int {
		c++
		return c
	}
}

func fact(n int) int {
	if n <= 1 {
		return 1
	}
	return n * fact(n-1)
}

func main() {
	fmt.Println(add(2, 3))
	r, err := divide(10, 4)
	fmt.Println(r, err)
	_, err = divide(1, 0)
	if err != nil {
		fmt.Println("error:", err)
	}
	fmt.Println(split(17))
	fmt.Println(sum(), sum(1, 2, 3))
	nums := []int{4, 5}
	fmt.Println(sum(nums...))
	double := func(x int) int { return x * 2 }
	fmt.Println(apply(double, 21))
	next := counter()
	next()
	next()
	fmt.Println(next())
	fmt.Println(fact(10))
	defer fmt.Println("deferred 1")
	defer fmt.Println("deferred 2")
	upper := strings.ToUpper
	fmt.Println(upper("go"))
	fmt.Printf("%T\n", add)
}
