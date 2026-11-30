package main

import (
	"errors"
	"fmt"
)

func main() {
	defer fmt.Println("deferred runs before crash")
	panic(errors.New("disk full"))
}
