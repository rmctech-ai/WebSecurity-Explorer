//go:build !js

package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	src, _ := io.ReadAll(os.Stdin)
	if len(os.Args) > 1 && os.Args[1] == "fmt" {
		out, err := Format(string(src))
		fmt.Print(out, err)
		return
	}
	r := Run(string(src))
	fmt.Print(r.Out)
	fmt.Fprint(os.Stderr, r.Err)
	os.Exit(r.Exit)
}
