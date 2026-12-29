// Command adaptive emits a recipe and STL only on a validated strict pass.
package main

import (
	"bytes"
	p "deshimator/policy"
	s "deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
)

func check(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func main() {
	in := flag.String("in", "", "input mesh")
	replay := flag.String("replay", "", "replay a compressed DSH instead of solving")
	out := flag.String("out", "", "output prefix, new files only")
	goal := flag.Float64("relative-goal", .00277, "intrinsic extent fraction")
	target := flag.Int("target", 0, "required triangle count")
	budget := flag.Int("budget", 2, "total candidate slots")
	flag.Parse()
	if *out == "" || (*in == "") == (*replay == "") {
		log.Fatal("specify -out prefix and exactly one of -in or -replay")
	}
	write := func(suffix string, b []byte) {
		f, e := os.OpenFile(*out+suffix, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
		check(e)
		_, e = f.Write(b)
		check(e)
		check(f.Close())
	}
	if *replay != "" {
		b, e := os.ReadFile(*replay)
		check(e)
		stl, e := p.Replay(b)
		check(e)
		write(".stl", stl)
		return
	}
	src, e := s.LoadScan(*in, 1)
	check(e)
	m, e := p.Default()
	check(e)
	b, d, err := m.Reconstruct(src, *target, *goal, *budget)
	check(json.NewEncoder(os.Stdout).Encode(d))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	data, e := p.Replay(b.DSH)
	check(e)
	if !bytes.Equal(data, b.STL) {
		log.Fatal("DSH replay mismatch")
	}
	report, e := json.MarshalIndent(b.Report, "", "  ")
	check(e)
	write("-report.json", report)
	write(".dsh.gz", b.DSH)
	write(".stl", b.STL)
}
