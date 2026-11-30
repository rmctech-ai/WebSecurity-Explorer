package main

import (
	"errors"
	"fmt"
	"strconv"
)

var ErrNotFound = errors.New("not found")

type PermissionError struct {
	User   string
	Action string
}

func (e *PermissionError) Error() string {
	return fmt.Sprintf("user %s may not %s", e.User, e.Action)
}

func getBucket(name string) error {
	if name == "secret" {
		return &PermissionError{"raul", "s3:GetObject"}
	}
	if name == "" {
		return fmt.Errorf("getBucket: %w", ErrNotFound)
	}
	return nil
}

func main() {
	err := getBucket("")
	fmt.Println(err)
	fmt.Println(errors.Is(err, ErrNotFound), errors.Unwrap(err) == ErrNotFound)
	err = getBucket("secret")
	var pe *PermissionError
	if errors.As(err, &pe) {
		fmt.Println("denied:", pe.Action)
	}
	fmt.Println(getBucket("ok") == nil)
	n, err := strconv.Atoi("42")
	fmt.Println(n+1, err)
	_, err = strconv.Atoi("abc")
	fmt.Println(err)
	f, _ := strconv.ParseFloat("3.25", 64)
	fmt.Println(f*2, strconv.Itoa(99)+"!")
	b, err := strconv.ParseBool("maybe")
	fmt.Println(b, err)
	wrapped := fmt.Errorf("layer2: %w", fmt.Errorf("layer1: %w", ErrNotFound))
	fmt.Println(wrapped, errors.Is(wrapped, ErrNotFound))
	plain := fmt.Errorf("code %d", 500)
	fmt.Printf("%v | %T\n", plain, plain)
	fmt.Printf("%T\n", wrapped)
	defer func() {
		if r := recover(); r != nil {
			fmt.Println("recovered:", r)
		}
	}()
	var arr []int
	_ = arr[3]
}
