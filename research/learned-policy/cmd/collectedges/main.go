package main

import (
	"bufio"
	"deshimator/internal/lab"
	"encoding/binary"
	"fmt"
	"log"
	"os"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: collectedges scratch.bin edge.bin")
	}

	out, e := os.Create(os.Args[1])
	if e != nil {
		log.Fatal(e)
	}
	b := bufio.NewWriter(out)
	if e = lab.Collect(b, os.Stdout, 4); e != nil {
		log.Fatal(e)
	}
	if e = b.Flush(); e != nil {
		log.Fatal(e)
	}
	if e = out.Close(); e != nil {
		log.Fatal(e)
	}

	f, e := os.Open(os.Args[1])
	if e != nil {
		log.Fatal(e)
	}
	defer f.Close()
	w, e := lab.FitEdge(f)
	if e != nil {
		log.Fatal(e)
	}
	fmt.Fprintln(os.Stderr, w)
	g, e := os.Create(os.Args[2])
	if e != nil {
		log.Fatal(e)
	}
	for _, v := range w {
		if e = binary.Write(g, binary.LittleEndian, float32(v)); e != nil {
			log.Fatal(e)
		}
	}
	if e = g.Close(); e != nil {
		log.Fatal(e)
	}
}
