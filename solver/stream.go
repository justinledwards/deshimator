package solver

import (
	"fmt"
	"math"
)

// StreamStats describes actual records consumed. The encoded control stream and all
// decoded control arrays need not coexist in memory with the sampled field.
type StreamStats struct {
	Curves   int     `json:"curves"`
	Controls int     `json:"controls"`
	Closed   int     `json:"closed"`
	ReadMS   float64 `json:"readMs"`
}

// Validate resource bounds before allocating the lattice and spatial index.
// Large models must be solved in spatial domains, not a giant uniform grid.
func validateGrid(r Recipe, c Config) error {
	step := c.Step
	if step == 0 {
		step = 1.1
	}
	support := c.Support
	if support == 0 {
		support = 2.8
	}
	if step <= 0 || support <= 0 || !finite(step) || !finite(support) || c.SampleStep < 0 || !finite(c.SampleStep) || c.Padding < 0 || c.Padding > 20 || !finite(c.Padding) {
		return fmt.Errorf("invalid solver spacing")
	}
	if !finite(c.Repair.MaxPerimeter) || c.Repair.MaxPerimeter < 0 || c.Repair.MaxPerimeter > 20 || !finite(c.Repair.TinyComponent) || c.Repair.TinyComponent < 0 || c.Repair.TinyComponent > 2 {
		return fmt.Errorf("invalid bounded repair limits")
	}
	if !finite(c.Simplify.BoundaryError) || c.Simplify.BoundaryError < 0 || c.Simplify.BoundaryError > .25 {
		return fmt.Errorf("invalid boundary collapse tolerance")
	}
	if len(c.Simplify.Planes) > 12 || !finite(c.Simplify.PlanarMaxEdge) || c.Simplify.PlanarMaxEdge < 0 || c.Simplify.PlanarMaxEdge > 100 || !finite(c.Simplify.PlanarMaxError) || c.Simplify.PlanarMaxError < 0 || c.Simplify.PlanarMaxError > 1 || c.Simplify.PlanarReserve < 0 || c.Simplify.PlanarReserve > 500000 {
		return fmt.Errorf("invalid planar constraints")
	}
	for _, p := range c.Simplify.Planes {
		if !finite(p.Offset) || !finite(p.Band) || p.Band <= 0 || p.Band > 3 || !finite(p.MinDot) || p.MinDot < .5 || p.MinDot > 1 || !finite(p.AreaFraction) || p.AreaFraction < 0 || p.AreaFraction > 1 || math.Abs(norm(p.Normal)-1) > .01 {
			return fmt.Errorf("invalid planar region")
		}
	}

	if b := c.BoundaryTrim; b != nil {
		if support < .2 || support > 20 {
			return fmt.Errorf("invalid boundary support")
		}
		if !finite(b.Scale) || !finite(b.NormalScale) || b.Scale <= 0 || b.NormalScale <= 0 || len(b.Curves) == 0 || len(b.Curves) > 256 {
			return fmt.Errorf("invalid measured boundary")
		}
		n, length := 0, 0.
		for _, g := range b.Curves {
			if !finite(g.Length) || g.Length <= 0 || len(g.Controls) < 4 || len(g.Controls) != len(g.Normals) {
				return fmt.Errorf("invalid measured boundary curve")
			}
			n += len(g.Controls)
			length += g.Length
			for _, v := range g.Controls {
				for k, x := range v {
					if !finite(x) || x != math.Round(x) || x/b.Scale < r.Lo[k]-20 || x/b.Scale > r.Hi[k]+20 {
						return fmt.Errorf("boundary control outside supported domain")
					}
				}
			}
			for _, v := range g.Normals {
				for _, x := range v {
					if !finite(x) || x != math.Round(x) || math.Abs(x/b.NormalScale) > 10 {
						return fmt.Errorf("invalid boundary conormal")
					}
				}
			}
		}
		if n > 1200 || length/.18 > 20000 {
			return fmt.Errorf("boundary sample budget exceeded")
		}
	}
	volume := 1.
	for i := 0; i < 3; i++ {
		if !finite(r.Lo[i]) || !finite(r.Hi[i]) || r.Hi[i] < r.Lo[i] || !finite(c.Offset[i]) {
			return fmt.Errorf("invalid bounds")
		}
		d := math.Ceil((r.Hi[i]-r.Lo[i]+2*max(step*.9, c.Padding)+step*c.Offset[i])/step) + 1
		if !finite(d) || d < 2 {
			return fmt.Errorf("invalid grid dimension")
		}
		volume *= d
	}
	limit := 8_000_000.
	if c.Slab && !c.Dense {
		limit = 32_000_000
	}
	if volume > limit {
		return fmt.Errorf("grid has %.0f points; split into bounded spatial domains or increase spacing", volume)
	}
	return nil
}
