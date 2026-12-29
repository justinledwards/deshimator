package main

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"meshfeatures"
	"os"
	"strconv"
	"time"
)

func main() {
	if len(os.Args) != 6 {
		panic("flowguides source.stl report.json.gz region support output.json")
	}
	f, e := os.Open(os.Args[1])
	if e != nil {
		panic(e)
	}
	p, idx, e := meshfeatures.ReadSTL(f)
	if e != nil {
		panic(e)
	}
	f.Close()
	f, e = os.Open(os.Args[2])
	if e != nil {
		panic(e)
	}
	g, e := gzip.NewReader(f)
	if e != nil {
		panic(e)
	}
	r := &meshfeatures.Report{}
	if e = json.NewDecoder(g).Decode(r); e != nil {
		panic(e)
	}
	g.Close()
	f.Close()
	a, e := strconv.Atoi(os.Args[3])
	if e != nil {
		panic(e)
	}
	b, e := strconv.Atoi(os.Args[4])
	if e != nil {
		panic(e)
	}
	t := time.Now()
	paths, e := meshfeatures.TraceFeatureFlow(p, idx, r, a, b)
	if e != nil {
		panic(e)
	}
	fmt.Println(len(paths), "curves", time.Since(t))
	stats := map[string]int{}
	for _, p := range paths {
		stats[p.Termination]++
	}
	fmt.Println(stats)
	q, e := json.Marshal(paths)
	if e != nil {
		panic(e)
	}
	if e = os.WriteFile(os.Args[5], q, 0644); e != nil {
		panic(e)
	}
}
