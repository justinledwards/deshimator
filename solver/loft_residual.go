package solver

import (
	"fmt"
	"math"
)

// LoftParent is a registered angular and longitudinal parameterization.
type LoftParent func(angle, station float64) (point, direction Vec)
type loftFitter struct {
	parent LoftParent
	scale  float64
}

// Count selects a single guide or up to three including detected shoulders.
// Track interpolates angular centers around the periodic seam. Refine fits
// center, width and amplitude jointly with reprojected residuals.
type LoftGuideOptions struct {
	Count         int
	Track, Refine bool
}

// LoftResidualGuides holds a bounded correction to an existing loft.
// It is neither a stand-alone surface nor a GF1 recipe.
type LoftResidualGuides struct {
	Rows              [19][]LoftLobe
	Scale             float64
	Track             bool
	SupportedStations int
}

// LoftLobe uses radians for center and width, and a signed fraction of
// the parent scale for amplitude.
type LoftLobe struct{ Center, Width, Weight float64 }

func (g LoftLobe) value(a float64) float64 {
	x := math.Remainder(a-g.Center, 2*math.Pi) / g.Width
	return math.Exp(-.5 * x * x)
}

// FitLoftResidualGuides proposes signed normal corrections for an already
// registered periodic loft. The parent returns a point and outward unit
// displacement direction at angle [0,2*pi) and station [0,1]. Scale is a
// representative radius in input units. A caller must independently check
// the whole corrected mesh, including the untouched end trims.
func FitLoftResidualGuides(observed Scan, parent LoftParent, scale float64, opt LoftGuideOptions) (LoftResidualGuides, error) {
	if err := sourceValidateScan(observed); err != nil {
		return LoftResidualGuides{}, err
	}
	if scale <= 0 || !finite(scale) || parent == nil || (opt.Count != 1 && opt.Count != 3) {
		return LoftResidualGuides{}, fmt.Errorf("need a periodic parent, positive scale and 1 or 3 guides")
	}
	l := loftFitter{parent, scale}
	count, track, refine := opt.Count, opt.Track, opt.Refine
	src := makeTree(observed.Position, observed.Index)
	const n, h = 144, 18
	const da = 2 * math.Pi / n
	var rows [h + 1][]LoftLobe
	supported := 0
	for j := 1; j < h; j++ {
		z := float64(j) / h
		var residual, sensitivity [n]float64
		peak := 0
		for i := range n {
			x, d := l.parent(float64(i)*da, z)
			if !finite(norm(x)) || !finite(norm(d)) || math.Abs(norm(d)-1) > 1e-6 {
				return LoftResidualGuides{}, fmt.Errorf("invalid parent point or direction")
			}
			_, id := src.nearestFace(x)
			if id < 0 {
				return LoftResidualGuides{}, fmt.Errorf("no finite surface correspondence")
			}
			q := src.t[id]
			normal := unit(cross(sub(q.b, q.a), sub(q.c, q.a)))
			s := dot(d, normal)
			if s < .55 {
				continue
			}
			sensitivity[i] = s
			residual[i] = dot(sub(q.a, x), normal) / l.scale
			if math.Abs(residual[i]) > math.Abs(residual[peak]) {
				peak = i
			}
		}
		if math.Abs(residual[peak]) < .002 {
			continue
		}
		centers := []int{peak}
		if count == 3 {
			for _, sign := range []int{-1, 1} {
				at := peak
				for step := 1; step < n/4; step++ {
					i := (peak + step*sign + n) % n
					if residual[i]*residual[peak] < residual[at]*residual[peak] {
						at = i
					}
				}
				if residual[at]*residual[peak] < -.12*residual[peak]*residual[peak] {
					centers = append(centers, at)
				}
			}
			if len(centers) == 3 {
				supported++
			} else {
				centers = centers[:1]
			}
		}
		for _, i := range centers {
			width := 1
			for _, sign := range []int{-1, 1} {
				for k := 1; k < n/4; k++ {
					if residual[(i+k*sign+n)%n]/residual[i] < .5 {
						break
					}
					width++
				}
			}
			rows[j] = append(rows[j], LoftLobe{float64(i) * da, max(da, float64(width)*da/2.355), 0})
		}
		// Joint projected Jacobian, one unknown displacement per detected
		// lobe. The same normal residual contributes to every overlapping guide.
		m := len(centers)
		matrix := make([][]float64, m)
		rhs := make([]float64, m)
		for k := range m {
			matrix[k] = make([]float64, m)
			matrix[k][k] = .002
		}
		for i := range n {
			a := float64(i) * da
			for k, f := range rows[j] {
				u := sensitivity[i] * f.value(a)
				rhs[k] += u * residual[i]
				for q, g := range rows[j] {
					matrix[k][q] += u * sensitivity[i] * g.value(a)
				}
			}
		}
		if x, ok := solveLinear(matrix, rhs); ok {
			for k, v := range x {
				rows[j][k].Weight = max(-.08, min(.08, v))
			}
		}
		if refine && len(rows[j]) > 0 {
			for range 3 {
				l.updateGuideRow(src, z, rows[j])
			}
		}
	}
	return LoftResidualGuides{Scale: scale, Track: track, Rows: rows, SupportedStations: supported}, nil
}

// Fraction returns the dimensionless displacement along the parent's
// supplied direction. Multiply by Scale for an offset in source units.
func (r *LoftResidualGuides) Fraction(a, z float64) float64 {
	if !finite(a) || !finite(z) || z < 0 || z > 1 {
		return 0
	}
	const h = 18
	track, rows := r.Track, &r.Rows
	v := z * h
	k := min(h-1, int(v))
	f := v - float64(k)
	eval := func(j int) float64 {
		x := 0.
		for _, g := range rows[j] {
			x += g.Weight * g.value(a)
		}
		return x
	}
	// Interpolate the geometry of a moving guide around the periodic
	// seam. Interpolating displacements at fixed angles blurs a narrow
	// feature when its center travels more than its width between rows.
	if track && len(rows[k]) == len(rows[k+1]) {
		x := 0.
		for j, u := range rows[k] {
			v := rows[k+1][j]
			q := LoftLobe{u.Center + f*math.Remainder(v.Center-u.Center, 2*math.Pi), u.Width + f*(v.Width-u.Width), u.Weight + f*(v.Weight-u.Weight)}
			x += q.Weight * q.value(a)
		}
		return x
	}
	return (1-f)*eval(k) + f*eval(k+1)
}

// Reproject all columns after each step. Fit amplitude, angular
// location and log width together without adding extra stations.
func (l loftFitter) updateGuideRow(src *tree, z float64, row []LoftLobe) {
	const n = 144
	m := 3 * len(row)
	a := make([][]float64, m)
	b := make([]float64, m)
	for k := range m {
		a[k] = make([]float64, m)
		a[k][k] = .0001
	}
	for i := range n {
		angle := 2 * math.Pi * float64(i) / n
		p, d := l.parent(angle, z)
		var jac [9]float64
		displacement := 0.
		for k, g := range row {
			v := g.value(angle)
			t := math.Remainder(angle-g.Center, 2*math.Pi) / g.Width
			displacement += v * g.Weight
			jac[3*k] = v
			jac[3*k+1] = v * g.Weight * t / g.Width
			jac[3*k+2] = v * g.Weight * t * t
		}
		p = add(p, mul(d, displacement*l.scale))
		_, id := src.nearestFace(p)
		if id < 0 {
			return
		}
		f := src.t[id]
		normal := unit(cross(sub(f.b, f.a), sub(f.c, f.a)))
		proj := dot(d, normal)
		if proj < .55 {
			continue
		}
		e := dot(sub(f.a, p), normal) / l.scale
		for j := range m {
			b[j] += e * proj * jac[j]
			for k := range m {
				a[j][k] += proj * proj * jac[j] * jac[k]
			}
		}
	}
	if x, ok := solveLinear(a, b); ok {
		for j, g := range row {
			g.Weight = max(-.08, min(.08, g.Weight+x[3*j]))
			g.Center += max(-.25*g.Width, min(.25*g.Width, x[3*j+1]))
			g.Width *= math.Exp(max(-.2, min(.2, x[3*j+2])))
			row[j] = g
		}
	}
}
