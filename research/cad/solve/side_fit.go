package solve

import (
	"math"

	"deshimator/research/holdouts/source-detail-bench/qa/audit"
)

// Simple knots across the side allow curvature changes without seams.
const sideControls = 6
const freeControls = sideControls - 2
const sideBand = 4 * freeControls

// Evaluate the cubic blossom at consecutive knots. This embeds the
// measured parent in the refined basis without changing its geometry.
func refineSide(c []V) []V {
	out := make([]V, sideControls-1, len(c)+sideControls-4)
	out[0] = c[0]
	for i := 1; i < sideControls-1; i++ {
		q := [4]V(c[:4])
		for j := range 3 {
			t := knot(i+j+1, sideControls)
			for k := range 3 - j {
				q[k] = add(mul(q[k], 1-t), mul(q[k+1], t))
			}
		}
		out[i] = q[0]
	}
	return append(out, c[3:]...)
}

// Match smoothBasis exactly, including its non-uniform end spans.
type influence struct {
	first int
	w     [4]float64
}

func knot(i, n int) float64 {
	return max(0, min(1, float64(i-3)/float64(n-3)))
}
func greville(i, n int) float64 {
	return (knot(i+1, n) + knot(i+2, n) + knot(i+3, n)) / 3
}
func cubicBasis(u float64, n int) influence {
	u = max(0, min(1, u))
	b := influence{first: min(n-4, int(u*float64(n-3))), w: [4]float64{1}}
	i := b.first + 3
	for d := 1; d <= 3; d++ {
		carry := 0.
		for j := 0; j < d; j++ {
			lo, hi := knot(i+j+1-d, n), knot(i+j+1, n)
			f := b.w[j] / (hi - lo)
			b.w[j] = carry + (hi-u)*f
			carry = (u - lo) * f
		}
		b.w[d] = carry
	}
	return b
}

type sideNet [][]V

func (g sideNet) sample(u, v float64) V {
	a, b := cubicBasis(u, len(g)), cubicBasis(v, sideControls)
	var p V
	for i, x := range a.w {
		for j, y := range b.w {
			p = add(p, mul(g[a.first+i][b.first+j], x*y))
		}
	}
	return p
}
func (g sideNet) normal(u, v float64) V {
	const h = 1e-5
	return unit(cross(sub(g.sample(u+h, v), g.sample(u-h, v)), sub(g.sample(u, v+h), g.sample(u, v-h))))
}

type sideEvidence struct {
	Side, Training, HeldOut                          int
	BeforeP95, AfterP95, BeforePeak, AfterPeak, Gain float64
}

// Each correspondence touches at most four travel rows of free
// ordinates. Store just the lower band of the normal equations.
type sideSystem [][sideBand]float64

func (a sideSystem) solve(rhs []float64) {
	for i := range a {
		for j := max(0, i-sideBand+1); j <= i; j++ {
			x := a[i][i-j]
			for k := max(0, i-sideBand+1); k < j; k++ {
				x -= a[i][i-k] * a[j][j-k]
			}
			if i == j {
				a[i][0] = math.Sqrt(x)
			} else {
				a[i][i-j] = x / a[j][0]
				rhs[i] -= a[i][i-j] * rhs[j]
			}
		}
		rhs[i] /= a[i][0]
	}
	for i := len(rhs) - 1; i >= 0; i-- {
		for j := i + 1; j < min(len(rhs), i+sideBand); j++ {
			rhs[i] -= a[j][j-i] * rhs[j]
		}
		rhs[i] /= a[i][0]
	}
}

// Fit a tensor-product surface in 3D. A longitudinal control is shared by
// neighboring stations. Solve for normal offsets at the Greville points,
// holding the full perimeter fixed so no adjacent trim is detached.
func (p *part) fitSide(h hull, tree *audit.BVH, rows []station, k int) sideEvidence {
	n := len(rows)
	g := make(sideNet, n)
	for i := range g {
		g[i] = refineSide(rows[i][k])
		rows[i][k] = g[i]
	}
	r := sideEvidence{Side: k}
	count := freeControls * (n - 2)
	dirs := make([]V, count)
	mat := make(sideSystem, count)
	rhs := make([]float64, count)
	for i := range count {
		dirs[i] = g.normal(greville(i/freeControls+1, n), greville(i%freeControls+1, sideControls))
		// Ridge for unsupported controls and a first difference along
		// travel. Include zero movement on both end sections.
		const smoothing = .08
		mat[i][0] = .008 + 2*smoothing
		if i >= freeControls {
			mat[i][freeControls] = -smoothing
		}
	}
	type probe struct{ u, v float64 }
	var test []probe
	var initial []float64
	for i := range 3 * (n - 3) {
		for j := range 24 {
			for pass := range 2 {
				offset := .25 + .5*float64(pass)
				u, v := (float64(i)+offset)/float64(3*(n-3)), (float64(j)+offset)/24
				q := g.sample(u, v)
				d, t, near := tree.Nearest(audit.V(q))
				if t < 0 || p.report.FaceRegion[t] != h.Outer || d > .006*p.scale {
					continue
				}
				normal := V(p.m.Normals[t])
				if math.Abs(dot(normal, g.normal(u, v))) < .85 {
					continue
				}
				if pass == 1 {
					test = append(test, probe{u, v})
					initial = append(initial, d)
					continue
				}
				r.Training++
				residual := dot(normal, sub(V(near), q))
				a, b := cubicBasis(u, n), cubicBasis(v, sideControls)
				var ids [16]int
				var coeff [16]float64
				m := 0
				for l, x := range a.w {
					s := a.first + l
					if s == 0 || s == n-1 {
						continue
					}
					for z, y := range b.w {
						j := b.first + z
						if j == 0 || j == sideControls-1 {
							continue
						}
						idx := (s-1)*freeControls + j - 1
						w := x * y * dot(normal, dirs[idx])
						rhs[idx] += w * residual
						ids[m], coeff[m] = idx, w
						m++
						for q := range m {
							mat[idx][idx-ids[q]] += w * coeff[q]
						}
					}
				}
			}
		}
	}
	r.HeldOut = len(test)
	r.BeforeP95, r.BeforePeak = quantile(initial, .95), quantile(initial, 1)
	r.AfterP95, r.AfterPeak = r.BeforeP95, r.BeforePeak
	if r.Training < count || len(test) < count {
		return r
	}
	mat.solve(rhs)
	original := make([]V, count)
	for i := range rhs {
		original[i] = g[i/freeControls+1][i%freeControls+1]
	}
	for _, gain := range []float64{1, .5, .25} {
		for i, v := range rhs {
			d := max(-.004*p.scale, min(.004*p.scale, v))
			g[i/freeControls+1][i%freeControls+1] = add(original[i], mul(dirs[i], gain*d))
		}
		// Evaluate the same held-out locations regardless of new labels.
		errors := make([]float64, len(test))
		for i, q := range test {
			errors[i], _, _ = tree.Nearest(audit.V(g.sample(q.u, q.v)))
		}
		p95, peak := quantile(errors, .95), quantile(errors, 1)
		if p95 < r.BeforeP95 && peak <= r.BeforePeak {
			r.AfterP95, r.AfterPeak, r.Gain = p95, peak, gain
			return r
		}
	}
	for i, v := range original {
		g[i/freeControls+1][i%freeControls+1] = v
	}
	return r
}
