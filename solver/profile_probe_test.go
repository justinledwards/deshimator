package solver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"testing"
	"time"
)

// TestStageProfileProbe is an opt-in profiling harness for local benchmark
// inputs. It is skipped unless DESHIMATOR_PROBE_INPUT is set and reads no
// committed meshes.
func TestStageProfileProbe(t *testing.T) {
	path := os.Getenv("DESHIMATOR_PROBE_INPUT")
	if path == "" {
		t.Skip("set DESHIMATOR_PROBE_INPUT and DESHIMATOR_PROBE_OUTDIR to profile a local mesh")
	}
	outdir := os.Getenv("DESHIMATOR_PROBE_OUTDIR")
	if outdir == "" {
		t.Fatal("DESHIMATOR_PROBE_OUTDIR is required")
	}
	if err := os.MkdirAll(outdir, 0755); err != nil {
		t.Fatal(err)
	}
	s, err := LoadScan(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	o := BuildOptions{
		SourceDetail:      true,
		Target:            30000,
		RelativeTolerance: .00277,
		DetailSamples:     25000,
		SourceRepairLimit: .05,
		SkipSourceUnfold:  os.Getenv("DESHIMATOR_PROBE_SKIP_UNFOLD") == "1",
	}
	if target := os.Getenv("DESHIMATOR_PROBE_TARGET"); target != "" {
		o.Target = atoiTest(target)
	}
	cpu, err := os.Create(filepath.Join(outdir, "cpu.pprof"))
	if err != nil {
		t.Fatal(err)
	}
	ResetStageProfile()
	if err := pprof.StartCPUProfile(cpu); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	r, err := Build(s, o)
	elapsed := time.Since(start)
	pprof.StopCPUProfile()
	cpu.Close()
	if err != nil {
		t.Fatal(err)
	}
	mem, err := os.Create(filepath.Join(outdir, "heap.pprof"))
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	_ = pprof.WriteHeapProfile(mem)
	mem.Close()
	stats := SnapshotStageProfile()
	if err := os.WriteFile(filepath.Join(outdir, "counters.txt"), []byte(stats), 0644); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.MarshalIndent(r.Report, "", "  ")
	_ = os.WriteFile(filepath.Join(outdir, "report.json"), raw, 0644)
	_ = os.WriteFile(filepath.Join(outdir, "out.stl"), r.STL, 0644)
	t.Logf("input=%d tris output=%d tris wall=%.3fs geom=%v target=%v accepted=%v stl=%d",
		r.Report.Input.Triangles, r.Report.Output.Triangles, elapsed.Seconds(), r.Report.GeometryPassed, r.Report.TargetMet, r.Report.Accepted, len(r.STL))
	t.Logf("counters:\n%s", stats)
}

func atoiTest(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			panic("invalid integer: " + s)
		}
		n = n*10 + int(c-'0')
	}
	return n
}
