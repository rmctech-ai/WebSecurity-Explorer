package main

import (
	"fmt"
	"time"
)

func main() {
	go func() {
		var m map[string]int
		m["x"] = 1
	}()
	time.Sleep(100 * time.Millisecond)
	fmt.Println("unreachable")
}
