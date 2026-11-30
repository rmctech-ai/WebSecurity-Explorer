package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"unicode"
)

type Config struct {
	Region   string   `json:"region"`
	Buckets  []string `json:"buckets"`
	Debug    bool     `json:"debug,omitempty"`
	Port     int      `json:"port"`
	password string
}

func main() {
	sum := sha256.Sum256([]byte("hello"))
	fmt.Println(hex.EncodeToString(sum[:]))
	fmt.Printf("%x\n", sum)
	c := Config{Region: "ap-southeast-1", Buckets: []string{"logs", "backups"}, Port: 8080, password: "x"}
	b, err := json.Marshal(c)
	fmt.Println(string(b), err)
	bi, _ := json.MarshalIndent(map[string]int{"b": 2, "a": 1}, "", "  ")
	fmt.Println(string(bi))
	var c2 Config
	err = json.Unmarshal([]byte(`{"region":"us-east-1","buckets":["a"],"debug":true,"port":443}`), &c2)
	fmt.Printf("%+v %v\n", c2, err)
	var anyv map[string]any
	json.Unmarshal([]byte(`{"n":1,"s":"x","l":[true,null]}`), &anyv)
	fmt.Println(anyv)
	err = json.Unmarshal([]byte(`{bad`), &c2)
	fmt.Println(err != nil)
	fmt.Println(os.Getenv("NOPE") == "")
	fmt.Println(strings.Contains("arn:aws:s3:::logs", "s3"), strings.HasPrefix("AKIA123", "AKIA"), strings.Split("a,b,c", ","), strings.Repeat("=", 10))
	fmt.Println(strings.TrimSpace("  x  "), strings.ReplaceAll("a-b-c", "-", "_"), strings.Index("hello", "l"), strings.Count("cheese", "e"))
	before, after, found := strings.Cut("key=value", "=")
	fmt.Println(before, after, found)
	var sb strings.Builder
	for i := 0; i < 3; i++ {
		sb.WriteString("ab")
	}
	fmt.Println(sb.String(), sb.Len())
	pw := "Passw0rd!"
	var up, dig, sym bool
	for _, r := range pw {
		switch {
		case unicode.IsUpper(r):
			up = true
		case unicode.IsDigit(r):
			dig = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			sym = true
		}
	}
	fmt.Println(up, dig, sym)
}
