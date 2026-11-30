package main

import (
	"fmt"
	"sort"
)

func main() {
	ports := map[string]int{"ssh": 22, "http": 80, "https": 443}
	ports["dns"] = 53
	fmt.Println(ports, len(ports))
	v, ok := ports["ftp"]
	fmt.Println(v, ok)
	if p, ok := ports["ssh"]; ok {
		fmt.Println("ssh on", p)
	}
	delete(ports, "dns")
	keys := make([]string, 0, len(ports))
	for k := range ports {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("%-6s %d\n", k, ports[k])
	}
	counts := map[string]int{}
	for _, w := range []string{"a", "b", "a", "c", "a"} {
		counts[w]++
	}
	fmt.Println(counts)
	var nilMap map[string]int
	fmt.Println(nilMap["x"], len(nilMap), nilMap == nil)
	nested := map[string][]string{"admins": {"raul"}}
	nested["devs"] = append(nested["devs"], "ana", "ben")
	fmt.Println(nested)
	type key struct{ x, y int }
	grid := map[key]string{{1, 2}: "a"}
	grid[key{3, 4}] = "b"
	fmt.Println(grid[key{1, 2}], len(grid))
	m2 := map[int]bool{3: true, 1: false}
	fmt.Println(m2)
	fmt.Printf("%v %d\n", m2, len(m2))
	defer func() {
		r := recover()
		fmt.Println("recovered:", r)
	}()
	nilMap["boom"] = 1
}
