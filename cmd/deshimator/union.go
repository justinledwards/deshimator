package main

import (
	"bytes"
	"context"
	"deshimator/solver"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

func defaultUnionHelper() string {
	exe, e := os.Executable()
	if e != nil {
		return ""
	}
	name := "deshimator-union"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(filepath.Dir(exe), name)
	if f, e := os.Stat(path); e == nil && !f.IsDir() {
		return path
	}
	return ""
}
func unionBackend(ctx context.Context, helper string) solver.SolidUnionKernel {
	return func(parts []solver.Scan) (solver.Mesh, error) {
		var out solver.Mesh
		absolute, e := filepath.Abs(helper)
		if e != nil {
			return out, e
		}
		dir, e := os.MkdirTemp("", "deshimator-union-")
		if e != nil {
			return out, e
		}
		defer os.RemoveAll(dir)
		dst := filepath.Join(dir, "result.stl")
		args := []string{dst}
		for i, p := range parts {
			path := filepath.Join(dir, fmt.Sprintf("part-%03d.stl", i))
			f, e := os.Create(path)
			if e != nil {
				return out, e
			}
			e = solver.WriteSTL(f, solver.Mesh{Position: p.Position, Index: p.Index, Vertices: len(p.Position) / 3, Triangles: len(p.Index) / 3})
			closeErr := f.Close()
			if e != nil {
				return out, e
			}
			if closeErr != nil {
				return out, closeErr
			}
			args = append(args, path)
		}
		cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(cctx, absolute, args...)
		if e = cmd.Run(); e != nil {
			return out, fmt.Errorf("Boolean backend failed: %w", e)
		}
		s, e := solver.LoadScan(dst, 1)
		if e != nil {
			return out, e
		}
		return solver.Mesh{Position: s.Position, Index: s.Index, Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}, nil
	}
}

type webUnionResult struct {
	Mesh   solver.Mesh             `json:"mesh"`
	Source *solver.Mesh            `json:"source,omitempty"`
	Union  solver.SolidUnionReport `json:"union"`
	STL    []byte                  `json:"stl"`
}

func webUnion(ctx context.Context, s solver.Scan, helper string) (webUnionResult, error) {
	var out webUnionResult
	if helper == "" {
		return out, fmt.Errorf("no portable union backend configured")
	}
	r, e := solver.MergeOverlappingSolids(s, unionBackend(ctx, helper))
	if e != nil {
		return out, e
	}
	var b bytes.Buffer
	if e = solver.WriteSTL(&b, r.Mesh); e != nil {
		return out, e
	}
	out.Mesh, out.Union, out.STL = r.Mesh, r.Report, b.Bytes()
	if len(s.Index)/3 <= 350000 {
		out.Source = &solver.Mesh{Position: s.Position, Index: s.Index, Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}
	}
	return out, nil
}
func mergeCommand(args []string) int {
	f := flag.NewFlagSet("merge", flag.ContinueOnError)
	in := f.String("in", "", "source mesh")
	out := f.String("out", "", "new STL path (must not exist)")
	helper := f.String("helper", defaultUnionHelper(), "explicit native Boolean backend executable")
	if e := f.Parse(args); e != nil {
		return 1
	}
	if *in == "" || *out == "" || *helper == "" {
		fmt.Fprintln(os.Stderr, "merge requires -in -out and a configured native backend (never automatic)")
		return 1
	}
	s, e := solver.LoadScan(*in, 1)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 1
	}
	r, e := webUnion(context.Background(), s, *helper)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 2
	}
	file, e := os.OpenFile(*out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		return 1
	}
	_, e = file.Write(r.STL)
	ce := file.Close()
	if e != nil || ce != nil {
		fmt.Fprintln(os.Stderr, "STL write failed")
		return 1
	}
	json.NewEncoder(os.Stdout).Encode(r.Union)
	return 0
}
