package main

import (
	"fmt"
	"sort"
	"strings"
)

func main() {
	var s []int
	fmt.Println(s, len(s), cap(s), s == nil)
	for i := 0; i < 10; i++ {
		s = append(s, i)
		fmt.Print(len(s), "/", cap(s), " ")
	}
	fmt.Println()
	names := []string{"ec2", "s3", "iam"}
	names = append(names, "vpc", "rds")
	fmt.Println(names, len(names), cap(names))
	part := names[1:3]
	part[0] = "S3!"
	fmt.Println(part, names, len(part), cap(part))
	arr := [5]int{1, 2, 3}
	b := arr
	b[0] = 99
	fmt.Println(arr, b, len(arr))
	m := make([]string, 2, 5)
	fmt.Println(m, len(m), cap(m), fmt.Sprintf("%q", m))
	grid := [][]int{{1, 2}, {3, 4}}
	grid[1][0] = 30
	fmt.Println(grid)
	c := make([]int, 2)
	n := copy(c, []int{7, 8, 9})
	fmt.Println(c, n)
	words := strings.Fields("  zeta alpha  mid ")
	sort.Strings(words)
	fmt.Println(words, strings.Join(words, ","))
	ports := []int{443, 22, 80, 8080}
	sort.Ints(ports)
	fmt.Println(ports)
	people := []struct {
		Name string
		Age  int
	}{{"Ana", 30}, {"Ben", 25}, {"Cid", 35}}
	sort.Slice(people, func(i, j int) bool { return people[i].Age < people[j].Age })
	fmt.Println(people)
	fmt.Printf("%v %+v\n", people[0], people[0])
	var bs = []byte("hi")
	fmt.Println(bs, string(bs))
	fmt.Printf("%s %x %v\n", bs, bs, bs)
	x := []int{1, 2, 3, 4, 5}
	x = append(x[:1], x[2:]...)
	fmt.Println(x)
	y := append([]string(nil), "a")
	fmt.Println(y, len(y), cap(y))
	big := make([]int, 0)
	for i := 0; i < 600; i++ {
		big = append(big, i)
	}
	fmt.Println(len(big), cap(big))
	str := []string{}
	for i := 0; i < 5; i++ {
		str = append(str, "x")
	}
	fmt.Println(cap(str))
}
