package solver

import "time"

type Result struct {
	Mesh       Mesh         `json:"mesh"`
	FieldMS    float64      `json:"fieldMs"`
	CollapseMS float64      `json:"collapseMs"`
	TotalMS    float64      `json:"totalMs"`
	Stream     *StreamStats `json:"stream,omitempty"`
}

func Solve(r Recipe, c Config) Result {
	start := time.Now()
	m := Field(r, c)
	mid := time.Now()
	m = RemoveIsolatedDoubleFaces(SimplifyBudget(m, c.Simplify))
	m = BoundedRepair(m, c.Repair)
	end := time.Now()
	return Result{Mesh: m, FieldMS: float64(mid.Sub(start)) / 1e6, CollapseMS: float64(end.Sub(mid)) / 1e6, TotalMS: float64(end.Sub(start)) / 1e6}
}
