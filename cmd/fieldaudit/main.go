package main

import (
	"compress/gzip"
	"deshimator/solver"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
)

func main() {
	in := flag.String("in", "", "compressed DSH recipe")
	flag.Parse()
	f, e := os.Open(*in)
	if e != nil {
		log.Fatal(e)
	}
	defer f.Close()
	gz, e := gzip.NewReader(f)
	if e != nil {
		log.Fatal(e)
	}
	defer gz.Close()
	var magic [8]byte
	if _, e = io.ReadFull(gz, magic[:]); e != nil {
		log.Fatal(e)
	}
	if string(magic[:5]) != "DSHM2" {
		log.Fatal("not DSHM2")
	}
	var n uint32
	if e = binary.Read(gz, binary.LittleEndian, &n); e != nil || n == 0 || n > 65536 {
		log.Fatal("invalid settings")
	}
	b := make([]byte, n)
	if _, e = io.ReadFull(gz, b); e != nil {
		log.Fatal(e)
	}
	var c solver.Config
	if e = json.Unmarshal(b, &c); e != nil {
		log.Fatal(e)
	}
	c.OutputScale = 0
	c.OutputCenter = solver.Vec{}
	r, e := solver.SolveBinaryStream(gz, solver.Config{Step: c.Step, Support: c.Support, SampleStep: c.SampleStep, Offset: c.Offset, Slab: c.Slab, HermiteQEF: c.HermiteQEF, CompleteCells: c.CompleteCells, Padding: c.Padding, Simplify: solver.SimplifyConfig{Rounds: 1, MaxTriangles: 2000000}})
	if e != nil {
		log.Fatal(e)
	}
	top := solver.TopologyOf(r.Mesh.Position, r.Mesh.Index)
	fans, winding := solver.ManifoldFans(r.Mesh.Index, r.Mesh.Vertices)
	fmt.Printf("raw topology (no target collapse, no topology repair): %+v; pinched=%d winding=%d\n", top, fans, winding)
}
