package main

import "fmt"

const appName = "cloud-cli"

func main() {
	var region string = "ap-southeast-1"
	count := 3
	price := 0.0116
	ok := true
	var zi int
	var zs string
	var zb bool
	var zf float64
	fmt.Println("Hello, Cloud!", appName)
	fmt.Println(region, count, price, ok)
	fmt.Println(zi, zs, zb, zf, "|"+zs+"|")
	fmt.Printf("%T %T %T %T\n", region, count, price, ok)
	fmt.Printf("%d instances cost $%.2f/hr in %s\n", count, float64(count)*price, region)
	fmt.Printf("%v|%5d|%-5d|%05d|%x|%X|%o|%b|%c|%q|%U\n", 42, 42, 42, 42, 255, 255, 8, 5, 'G', "hi", 'G')
	fmt.Printf("%8.3f|%-8.2f|%e|%g|%s|%10s|%-10s|\n", 3.14159, 2.5, 123456.789, 0.000012, "go", "right", "left")
	fmt.Printf("%t %v %%\n", true, nil)
	x, y := 7, 2
	fmt.Println(x/y, x%y, float64(x)/float64(y), x<<2, x>>1, x&y, x|y, x^y)
	s := fmt.Sprintf("%s-%d", "web", 1)
	fmt.Println(s, len(s))
	fmt.Print("a", "b", 1, 2, "c", 3.5, true, "\n")
	fmt.Println(1e21, 1e20, 123456789.0, 0.1+0.2, float32(0.1), 100.0)
	var u8 uint8 = 250
	u8 += 10
	var i8 int8 = 127
	i8++
	fmt.Println(u8, i8, -7/2, -7%2)
	r := 'A'
	b := byte('a')
	fmt.Println(r, b, string(r), string(rune(b)))
	fmt.Printf("%v %d %c %T %T\n", r, r, r, r, b)
}
