package solver

import (
	"fmt"
	"math"
	"math/big"
)

// Exact interval and shell nesting helpers ported solely for bounded unfolding.
type seamTriangle struct{ a, b, c Vec }

func seamHasPosNeg(s [3]int) bool {
	pos, neg := false, false
	for _, x := range s {
		if x > 0 {
			pos = true
		}
		if x < 0 {
			neg = true
		}
	}
	return pos && neg
}

func seamEdgePlaneCoordRat(plane seamTriangle, p, q Vec, sp, sq int, axis int) *big.Rat {
	if sp == 0 {
		return ratFloat(p[axis])
	}
	if sq == 0 {
		return ratFloat(q[axis])
	}
	vp := orient3dRatValue(plane.a, plane.b, plane.c, p)
	vq := orient3dRatValue(plane.a, plane.b, plane.c, q)
	den := ratSub(vp, vq)
	if den.Sign() == 0 {
		return ratFloat(p[axis])
	}
	t := new(big.Rat).Quo(vp, den)
	d := ratDiff(q[axis], p[axis])
	return ratAdd(ratFloat(p[axis]), ratMul(t, d))
}

func seamTriPlaneCoordRatEndpoints(T, plane seamTriangle, s [3]int, axis int) (lo, hi *big.Rat, ok bool) {
	v := [3]Vec{T.a, T.b, T.c}
	var cs []*big.Rat
	add := func(c *big.Rat) {
		for _, x := range cs {
			if x.Cmp(c) == 0 {
				return
			}
		}
		cs = append(cs, c)
	}
	for i := 0; i < 3; i++ {
		if s[i] == 0 {
			add(ratFloat(v[i][axis]))
		}
	}
	for i := 0; i < 3; i++ {
		j := (i + 1) % 3
		if s[i]*s[j] < 0 {
			c := seamEdgePlaneCoordRat(plane, v[i], v[j], s[i], s[j], axis)
			add(c)
		}
	}
	if len(cs) < 2 {
		return nil, nil, false
	}
	lo, hi = cs[0], cs[0]
	for _, c := range cs[1:] {
		if c.Cmp(lo) < 0 {
			lo = c
		}
		if c.Cmp(hi) > 0 {
			hi = c
		}
	}
	return lo, hi, true
}

func validateUnfoldShellNesting(d SourceDiagnosis) error {
	n := len(d.Shells)
	if n > 256 {
		return fmt.Errorf("too many shells for unfold nesting validation")
	}
	parent := make([]int, n)
	for i := range parent {
		parent[i] = -1
	}
	for _, p := range d.ShellPairs {
		switch p.Relation {
		case "touching", "intersecting":
			return fmt.Errorf("ambiguous touching or intersecting shells")
		case "nested_cavity":
			a, b := p.A, p.B
			va, vb := math.Abs(d.Shells[a].SignedVolume), math.Abs(d.Shells[b].SignedVolume)
			if math.Abs(va-vb) <= 1e-12*max(1, va, vb) {
				return fmt.Errorf("ambiguous nested shell containment")
			}
			outer, inner := a, b
			if vb > va {
				outer, inner = b, a
			}
			if parent[inner] < 0 || math.Abs(d.Shells[outer].SignedVolume) < math.Abs(d.Shells[parent[inner]].SignedVolume) {
				parent[inner] = outer
			}
		}
	}
	for i, sh := range d.Shells {
		depth := 0
		for j := parent[i]; j >= 0; j = parent[j] {
			depth++
			if depth > n {
				return fmt.Errorf("ambiguous shell nesting cycle")
			}
		}
		if sh.SignedVolume == 0 || (sh.SignedVolume > 0) != (depth%2 == 0) {
			return fmt.Errorf("ambiguous shell orientation at nesting depth %d (shell %d)", depth, i)
		}
	}
	return nil
}

func seamPoint(p []float64, i int) Vec { return Vec(p[3*i : 3*i+3]) }
