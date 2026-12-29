package main

import (
	"bufio"
	"fmt"
	"math"
	"meshfeatures"
	"os"
	"sort"
)

func main() {
	f, e := os.Open(os.Args[1])
	if e != nil {
		panic(e)
	}
	p, idx, e := meshfeatures.ReadSTL(f)
	if e != nil {
		panic(e)
	}
	f.Close()
	g, e := os.Create(os.Args[2])
	if e != nil {
		panic(e)
	}
	w := bufio.NewWriter(g)
	for i := 0; i < len(p); i += 3 {
		fmt.Fprintf(w, "v %.9g %.9g %.9g\n", p[i+1], -p[i], p[i+2])
	}
	seen := map[[3]int]bool{}
	n := 0
	for i := 0; i < len(idx); i += 3 {
		a, b, c := idx[i], idx[i+1], idx[i+2]
		if a == b || b == c || a == c {
			continue
		}
		ax, ay, az := p[b*3]-p[a*3], p[b*3+1]-p[a*3+1], p[b*3+2]-p[a*3+2]
		bx, by, bz := p[c*3]-p[a*3], p[c*3+1]-p[a*3+1], p[c*3+2]-p[a*3+2]
		if math.Hypot(math.Hypot(ay*bz-az*by, az*bx-ax*bz), ax*by-ay*bx) < 1e-10 {
			continue
		}
		k := [3]int{a, b, c}
		sort.Ints(k[:])
		if seen[k] {
			continue
		}
		seen[k] = true
		fmt.Fprintf(w, "f %d %d %d\n", a+1, b+1, c+1)
		n++
	}
	w.Flush()
	g.Close()
	fmt.Println(len(p)/3, n)
}
