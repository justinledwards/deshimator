package main

import (
	"bytes"
	"deshimator/solver"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

func parseLODBudgets(raw string) ([]int, error) {
	var a []int
	if strings.TrimSpace(raw) == "" {
		return a, nil
	}
	for _, s := range strings.Split(raw, ",") {
		n, e := strconv.Atoi(strings.TrimSpace(s))
		if e != nil {
			return nil, fmt.Errorf("invalid triangle budget %q", s)
		}
		a = append(a, n)
	}
	return a, nil
}
func buildWebLOD(scan solver.Scan, q url.Values, progress func(solver.LODLevel)) (any, error) {
	budgets, e := parseLODBudgets(q.Get("lod-targets"))
	if e != nil {
		return nil, e
	}
	if len(budgets) == 0 || len(budgets) > 16 {
		return nil, fmt.Errorf("enter descending LOD budgets")
	}
	total := 0
	for _, b := range budgets {
		if b < 4 || b > 2000000 {
			return nil, fmt.Errorf("invalid LOD budget")
		}
		total += min(b, len(scan.Index)/3)
	}
	if total > 350000 {
		return nil, fmt.Errorf("Web export limited to 350,000 total requested output triangles; use native CLI for larger sets")
	}
	set, e := solver.BuildLODSet(scan, solver.LODOptions{Targets: budgets, Strategy: q.Get("lod-strategy"), DetailSamples: 12000, OnLevel: progress})
	if e != nil {
		return nil, e
	}
	var z bytes.Buffer
	if e = solver.WriteLODZip(&z, set); e != nil {
		return nil, e
	}
	mesh := make([]any, 0, len(set.Levels))
	for _, l := range set.Levels {
		if l.File != "" {
			mesh = append(mesh, map[string]any{"level": l, "mesh": l.Mesh})
		}
	}
	return map[string]any{"lod": set, "levels": mesh, "zip": z.Bytes()}, nil
}
