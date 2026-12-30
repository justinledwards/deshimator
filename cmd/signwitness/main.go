// signwitness is an isolated experiment. Measured modes store sampled
// closed-shell topology evidence; curve-signs infers occupancy on replay.
package main

import (
	"bytes"
	"compress/gzip"
	s "deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"time"
)

type artifact struct {
	Version string
	Recipe  s.Recipe
	Config  s.Config
}

func writeMesh(path string, a artifact) error {
	m := s.Solve(a.Recipe, a.Config).Mesh
	if m.Triangles == 0 {
		return fmt.Errorf("empty witness reconstruction")
	}
	s.RestoreCoordinates(&m, a.Config)
	f, e := os.Create(path)
	if e != nil {
		return e
	}
	defer f.Close()
	if a.Config.StableReplay {
		return s.WriteStableSTL(f, m)
	}
	return s.WriteSTL(f, m)
}
func main() {
	if len(os.Args) < 2 {
		log.Fatal("usage: signwitness pack/unpack")
	}
	f := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	in := f.String("in", "", "input STL/OBJ or witness recipe")
	out := f.String("out", "", "output prefix or STL path for unpack")
	mode := f.String("mode", "signs", "signs, distances, or curve-signs")
	step := f.Float64("step", .65, "grid step normalized units")
	target := f.Int("target", 1000000, "experimental target triangles; 1000000 means no reduction")
	maxEdge := f.Float64("max-edge", 1.7, "experimental maximum collapse edge, 1.7 or 5.0 (normalized)")
	preserveBounds := f.Bool("preserve-bounds", false, "experimental: pin AABB extrema of reconstructed surface")
	feature := f.Bool("feature", false, "experimental crease quadrics (requires preserve-bounds)")
	planar := f.Bool("planar", false, "experimental: measured planar reconstruction constraints")
	planarPost := f.Bool("planar-post", false, "experimental: reserve planar second-stage collapses")
	stable := f.Bool("stable-replay", false, "experimental quantized cross-machine diagonal/normal choices")
	hermite := f.Bool("hermite", false, "experimental QEF vertices")
	f.Parse(os.Args[2:])
	if *in == "" || *out == "" {
		log.Fatal("missing in/out")
	}
	switch os.Args[1] {
	case "pack":
		t := time.Now()
		scan, e := s.LoadScan(*in, 1)
		if e != nil {
			log.Fatal(e)
		}
		scan, tr, e := s.Normalize(scan)
		if e != nil {
			log.Fatal(e)
		}
		if *mode != "signs" && *mode != "distances" && *mode != "curve-signs" {
			log.Fatal("bad mode")
		}
		if math.IsNaN(*step) || *step < .35 || *step > 1.5 {
			log.Fatal("step out of range")
		}
		r, _, e := s.MeasureOriented(s.RefineForMeasurement(scan, 2.5), .9, .045, s.Vec{})
		if e != nil {
			log.Fatal(e)
		}
		r = s.QuantizeRecipe(r, 512, 2048)
		c := s.Config{Step: *step, Support: 1.5, SampleStep: min(.45, *step*.45), Offset: s.Vec{.2, .4, .6}, OutputScale: tr.Scale, OutputCenter: tr.Center, Slab: true, CompleteCells: true, HermiteQEF: *hermite, Simplify: s.SimplifyConfig{MaxTriangles: *target, MaxError: .11, MaxEdge: *maxEdge, MinDot: .65}}
		c.StableReplay = *stable
		c.Simplify.PreserveBounds = *preserveBounds
		if *feature {
			c.Simplify.FeatureAngle = 25
			c.Simplify.FeatureWeight = .2
		}
		if *planar && *planarPost {
			log.Fatal("select only one planar strategy")
		}
		if *planar || *planarPost {
			planes := s.DetectPlanarRegions(scan, .2, .005, .97)
			if len(planes) > 0 {
				c.Simplify.Planes = planes
				c.Simplify.PlanarMaxEdge = 27
				c.Simplify.PlanarMaxError = .04
				c.Simplify.PlanarPost = *planarPost
			}
		}
		var w *s.SignWitness
		version := "DSHW-experimental-1"
		if *mode == "curve-signs" {
			if e = s.ValidateWitnessReference(scan); e != nil {
				log.Fatal(e)
			}
			w, e = s.InferCurveWitness(r, c)
			version = "DSHC-experimental-curve-sign-1"
		} else {
			w, e = s.MeasureSignWitness(scan, r, c, *mode == "distances")
		}
		if e != nil {
			log.Fatal(e)
		}
		c.SignWitness = w
		if e = s.ValidateSignWitnessArtifact(r, c); e != nil {
			log.Fatal(e)
		}
		a := artifact{version, r, c}
		if *mode == "curve-signs" {
			a.Config.SignWitness = nil
		}

		var b bytes.Buffer
		g, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
		if e = json.NewEncoder(g).Encode(a); e != nil {
			log.Fatal(e)
		}
		if e = g.Close(); e != nil {
			log.Fatal(e)
		}
		if e = os.WriteFile(*out+".witness.gz", b.Bytes(), 0644); e != nil {
			log.Fatal(e)
		}
		a.Config.SignWitness = w
		if e = writeMesh(*out+".stl", a); e != nil {
			log.Fatal(e)
		}
		fmt.Printf("mode %s; witness grid %v, bit bytes %d, measured boundary magnitudes %d, ambiguous ray retries %d, compressed %dB, elapsed %s\n", *mode, w.Dims, len(w.Bits), len(w.Magnitudes), w.AmbiguousRays, b.Len(), time.Since(t))
	case "unpack":
		src, e := os.Open(*in)
		if e != nil {
			log.Fatal(e)
		}
		defer src.Close()
		g, e := gzip.NewReader(src)
		if e != nil {
			log.Fatal(e)
		}
		defer g.Close()
		var a artifact
		// Read to EOF to check gzip checksum, detect inflated-size overflow and
		// reject trailing JSON rather than accepting a truncated prefix.
		encoded, e := io.ReadAll(io.LimitReader(g, (64<<20)+1))
		if e != nil {
			log.Fatal(e)
		}
		if len(encoded) > 64<<20 {
			log.Fatal("witness artifact exceeds limit")
		}
		if e = json.Unmarshal(encoded, &a); e != nil {
			log.Fatal(e)
		}
		switch a.Version {
		case "DSHC-experimental-curve-sign-1":
			if a.Config.SignWitness != nil {
				log.Fatal("unexpected stored occupancy in curve-only artifact")
			}
			a.Config.SignWitness, e = s.InferCurveWitness(a.Recipe, a.Config)
			if e != nil {
				log.Fatal(e)
			}
		case "DSHW-experimental-1":
		default:
			log.Fatal("invalid witness version")
		}
		if e = s.ValidateSignWitnessArtifact(a.Recipe, a.Config); e != nil {
			log.Fatal(e)
		}
		if e = writeMesh(*out, a); e != nil {
			log.Fatal(e)
		}
	default:
		log.Fatal("unknown action")
	}
}
