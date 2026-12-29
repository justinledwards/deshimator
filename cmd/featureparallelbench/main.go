package main

import (
	"crypto/sha256"
	"deshimator/solver"
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"
)

type Sample struct {
	Workers      int
	Round        int
	Milliseconds float64
	AllocBytes   uint64
	Hash         string
}

func main() {
	if len(os.Args) != 5 {
		panic("scan step rounds output")
	}
	s, e := solver.LoadScan(os.Args[1], 1)
	if e != nil {
		panic(e)
	}
	step, e := strconv.ParseFloat(os.Args[2], 64)
	if e != nil {
		panic(e)
	}
	rounds, e := strconv.Atoi(os.Args[3])
	if e != nil {
		panic(e)
	}
	// Interleave order across rounds to avoid giving one variant a warmup advantage.
	// All modes share GOMAXPROCS and run against the exact same scan.
	fmt.Println("Go logical processors:", runtime.GOMAXPROCS(0))
	var samples []Sample
	var hash [32]byte
	for j := 0; j < rounds; j++ {
		for i := 0; i < 3; i++ {
			w := (i+j)%3 + 1
			runtime.GC()
			var before, after runtime.MemStats
			runtime.ReadMemStats(&before)
			start := time.Now()
			r := solver.FeatureSearchParallelStudy(s, 96, step, 1024, 0, w)
			elapsed := float64(time.Since(start).Microseconds()) / 1000
			runtime.ReadMemStats(&after)
			r.Milliseconds = 0
			b, e := json.Marshal(r)
			if e != nil {
				panic(e)
			}
			h := sha256.Sum256(b)
			if j == 0 && i == 0 {
				hash = h
			} else if h != hash {
				panic(fmt.Sprintf("different output at round %d workers %d %x != %x", j, w, h, hash))
			}
			sample := Sample{w, j, elapsed, after.TotalAlloc - before.TotalAlloc, fmt.Sprintf("%x", h)}
			fmt.Printf("%d workers: %.1f ms, %.1f MiB allocated, %s\n", w, elapsed, float64(sample.AllocBytes)/(1<<20), sample.Hash[:10])
			samples = append(samples, sample)
		}
	}
	f, e := os.Create(os.Args[4])
	if e != nil {
		panic(e)
	}
	defer f.Close()
	json.NewEncoder(f).Encode(samples)
}
