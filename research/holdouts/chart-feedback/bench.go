//go:build darwin || linux

// Command bench measures normal CLI processes and invokes the independent
// archived evaluator on the emitted STL. Run on macOS or Linux.
package main

import (
	"context"
	"crypto/sha256"
	"deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

type input struct{ ID, Path, File, SHA256 string }
type run struct {
	Exit     int
	Seconds  float64
	RSSBytes int64
}
type row struct {
	ID, InputSHA, RecipeSHA, STLSHA, Mode, Status, Reason, TrimRejection string
	Input, Target, Output, RecipeBytes                                   int
	Pack, Replay                                                         run
	ReplayExact, Geometry, Strict, Reduced, TargetMet                    bool
	Connectivity                                                         solver.SourceConnectivity
	Findings                                                             map[string]int
	Regions, Seams, Parents, Selected                                    int
	Unresolved                                                           float64
	Lattices                                                             []solver.SignAudit
	Trials                                                               []solver.GeometryTrial
	Comparison                                                           json.RawMessage
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func read(p string) []byte { b, e := os.ReadFile(p); check(e); return b }
func hash(p string) string { return fmt.Sprintf("%x", sha256.Sum256(read(p))) }
func command(bin string, args ...string) (run, []byte) {
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, bin, args...)
	start := time.Now()
	b, e := c.CombinedOutput()
	if c.ProcessState == nil {
		check(e)
	}
	r := run{Exit: c.ProcessState.ExitCode(), Seconds: time.Since(start).Seconds(), RSSBytes: c.ProcessState.SysUsage().(*syscall.Rusage).Maxrss}
	if runtime.GOOS != "darwin" {
		r.RSSBytes *= 1024
	}
	return r, b
}
func measure(bin, qa string, v input) row {
	d, e := os.MkdirTemp("", "gf1-")
	check(e)
	defer os.RemoveAll(d)
	p := filepath.Join(d, "built")
	re := filepath.Join(d, "replay.stl")
	s, e := solver.LoadScan(v.Path, 1)
	check(e)
	r := row{ID: v.ID, InputSHA: hash(v.Path), Input: len(s.Index) / 3}
	if !strings.EqualFold(r.InputSHA, v.SHA256) {
		panic(v.ID + " input hash changed")
	}
	r.Target = max(4, min(30000, int(float64(r.Input)*.30)))
	var log []byte
	r.Pack, log = command(bin, "pack", "-in", v.Path, "-out", p, "-geometry-first", "-target", fmt.Sprint(r.Target), "-relative-goal", ".00277", "-detail", "25000")
	var report solver.BuildReport
	path := p + "-report.json"
	if r.Pack.Exit == 1 {
		path = p + "-refused.json"
	}
	if _, e = os.Stat(path); e != nil {
		r.Status = "process failure"
		fmt.Fprintln(os.Stderr, string(log))
		return r
	}
	check(json.Unmarshal(read(path), &report))
	a := report.Geometry
	r.Output = report.Output.Triangles
	r.Mode = report.Mode
	r.Status = a.Status
	r.Reason = a.Reason
	r.TrimRejection = a.TrimRejection
	r.Selected = a.Selected
	r.Lattices = a.Lattices
	r.Trials = a.Trials
	r.Regions = a.Regions
	r.Seams = a.Seams
	r.Parents = a.EligibleParents
	r.Unresolved = a.AreaUnresolved
	r.Connectivity = a.Source.Connectivity
	r.Findings = map[string]int{}
	for _, k := range a.Source.Findings {
		r.Findings[k.Code] = k.Count
	}
	if r.Pack.Exit == 1 {
		return r
	}
	r.RecipeSHA = hash(p + ".dsh.gz")
	r.RecipeBytes = len(read(p + ".dsh.gz"))
	r.STLSHA = hash(p + ".stl")
	r.Replay, log = command(bin, "unpack", "-in", p+".dsh.gz", "-out", re)
	if r.Replay.Exit == 0 {
		r.ReplayExact = hash(re) == r.STLSHA
	} else {
		fmt.Fprintln(os.Stderr, string(log))
	}
	ev, b := command(qa, "compare", v.Path, p+".stl")
	if ev.Exit != 0 {
		panic(string(b))
	}
	var c map[string]any
	check(json.Unmarshal(b, &c))
	delete(c, "Name")
	delete(c, "EvalMS")
	r.Comparison, e = json.Marshal(c)
	check(e)
	r.Geometry = report.GeometryPassed && c["GeometryPass"] == true
	r.Reduced = r.Output < r.Input
	r.TargetMet = r.Output <= r.Target
	r.Strict = r.Geometry && r.TargetMet && r.Reduced && report.Accepted
	if report.GeometryPassed != (c["GeometryPass"] == true) {
		fmt.Fprintln(os.Stderr, v.ID, "internal vs external disagreement")
	}
	return r
}
func main() {
	root := flag.String("root", ".", "input root for archived file entries without an explicit path")
	matrix := flag.String("matrix", "", "frozen manifest")
	bin := flag.String("bin", "", "deshimator CLI")
	qa := flag.String("qa", "", "standalone evaluator")
	flag.Parse()
	var rows []input
	check(json.Unmarshal(read(*matrix), &rows))
	enc := json.NewEncoder(os.Stdout)
	for _, v := range rows {
		if v.Path == "" {
			v.Path = filepath.Join(*root, v.File)
		}
		r := measure(*bin, *qa, v)
		check(enc.Encode(r))
		fmt.Fprintf(os.Stderr, "%s %s %d -> %d/%d replay=%v %.2fs\n", v.ID, r.Status, r.Input, r.Output, r.Target, r.ReplayExact, r.Pack.Seconds)
	}
}
