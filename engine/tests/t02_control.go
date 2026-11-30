package main

import "fmt"

func grade(score int) string {
	switch {
	case score >= 90:
		return "A"
	case score >= 80:
		return "B"
	default:
		return "C"
	}
}

func main() {
	for i := 0; i < 3; i++ {
		fmt.Println("i =", i)
	}
	n := 0
	for n < 5 {
		n += 2
	}
	fmt.Println("n", n)
	for {
		n--
		if n == 3 {
			continue
		}
		if n < 1 {
			break
		}
		fmt.Print(n, " ")
	}
	fmt.Println()
	for i := range 3 {
		fmt.Print(i)
	}
	fmt.Println()
	if v := 10; v > 5 {
		fmt.Println("big", v)
	} else if v > 2 {
		fmt.Println("medium")
	} else {
		fmt.Println("small")
	}
	fmt.Println(grade(95), grade(85), grade(10))
	day := "sat"
	switch day {
	case "sat", "sun":
		fmt.Println("weekend")
		fallthrough
	case "mon":
		fmt.Println("fell through")
	default:
		fmt.Println("weekday")
	}
outer:
	for i := 0; i < 3; i++ {
		for j := 0; j < 3; j++ {
			if j == 2 {
				continue outer
			}
			if i == 2 {
				break outer
			}
			fmt.Print(i, j, ";")
		}
	}
	fmt.Println()
	var funcs []func()
	for i := 0; i < 3; i++ {
		funcs = append(funcs, func() { fmt.Print(i) })
	}
	for _, f := range funcs {
		f()
	}
	fmt.Println()
	for i, c := range "héllo" {
		fmt.Print(i, ":", string(c), " ")
	}
	fmt.Println(len("héllo"))
}
