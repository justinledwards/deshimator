package main

import (
	"fmt"
	"meshfeatures/forest"
	"os"
)

func main() {
	if len(os.Args) != 3 {
		panic("packforest model.json model.mfc")
	}
	b, e := os.ReadFile(os.Args[1])
	if e != nil {
		panic(e)
	}
	f, e := forest.Load(b)
	if e != nil {
		panic(e)
	}
	c, e := forest.CompileCompact(f)
	if e != nil {
		panic(e)
	}
	p, e := forest.EncodeCompact(c)
	if e != nil {
		panic(e)
	}
	if _, e = forest.LoadCompact(p); e != nil {
		panic(e)
	}
	if e = os.WriteFile(os.Args[2], p, 0644); e != nil {
		panic(e)
	}
	fmt.Printf("JSON %d bytes -> compact %d bytes (%.2f%% smaller)\n", len(b), len(p), 100*(1-float64(len(p))/float64(len(b))))
}
