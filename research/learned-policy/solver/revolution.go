package solver

import (
	"fmt"
	"math"
)

// RevolutionRecipe is a source-free closed solid of revolution. The axis
// frame and origin define the rotation line in normalized coordinates; the
// meridional model is one of the analytic primitives (sphere, torus,
// cylinder/cone/frustum) or a compact piecewise cubic Hermite spline in the
// (z,r) half-plane. The recipe never stores or references source triangles.
//
// An open meridian profile has both endpoints on the axis (r=0), producing a
// closed genus-0 shell (sphere, caps, or a cup/vase with an inner wall). A
// closed meridian loop stays at r>0, producing a genus-1 shell (torus or an
// axisymmetric pipe). Replay deterministically tessellates the profile and
// revolves it about the stored axis.
type RevolutionRecipe struct {
	Axis, U, V Vec
	Origin     Vec
	Model      string // sphere, torus, cylinder, cone, frustum, spline

	// Analytic primitives. All axial values are relative to Origin along Axis.
	CenterZ                  float64 // sphere/torus axial center
	Radius                   float64 // sphere radius
	MajorRadius, MinorRadius float64
	ZLo, ZHi                 float64
	RadiusLo, RadiusHi       float64

	// Spline profile: C0 chain of cubic Hermite segments in (z,r). M0/M1 are
	// derivatives with respect to the segment parameter u in [0,1].
	Closed   bool
	Segments []RevolutionSegment `json:",omitempty"`

	// Deterministic tessellation controls.
	AngularSegments  int
	LatitudeSegments int     `json:",omitempty"` // sphere latitude bands
	TubeSegments     int     `json:",omitempty"` // torus meridian samples
	ProfileTolerance float64 `json:",omitempty"` // spline flattening tolerance
}

type RevolutionSegment struct {
	P0, P1, M0, M1 [2]float64
}

type revolutionProfilePoint [2]float64 // (z, r)

const maxRevolutionTriangles = 4_000_000

func validateRevolutionRecipe(r RevolutionRecipe) error {
	for _, q := range []Vec{r.Axis, r.U, r.V, r.Origin} {
		if !finite(q[0]) || !finite(q[1]) || !finite(q[2]) {
			return fmt.Errorf("invalid revolution frame or origin")
		}
	}
	for _, q := range []Vec{r.Axis, r.U, r.V} {
		if math.Abs(norm(q)-1) > 1e-6 {
			return fmt.Errorf("invalid revolution frame")
		}
	}
	if math.Abs(dot(r.Axis, r.U)) > 1e-6 || math.Abs(dot(r.Axis, r.V)) > 1e-6 || math.Abs(dot(r.U, r.V)) > 1e-6 {
		return fmt.Errorf("invalid revolution frame")
	}
	if r.AngularSegments < 3 || r.AngularSegments > 8192 {
		return fmt.Errorf("invalid revolution angular segment count")
	}
	if r.AngularSegments > maxRevolutionTriangles/2 {
		return fmt.Errorf("revolution triangle budget exceeded")
	}
	switch r.Model {
	case "sphere":
		if !finite(r.CenterZ) || !finite(r.Radius) || r.Radius <= 0 || r.LatitudeSegments < 2 || r.LatitudeSegments > 8192 {
			return fmt.Errorf("invalid revolution sphere")
		}
		if int64(2)*int64(r.AngularSegments)*int64(r.LatitudeSegments-1) > maxRevolutionTriangles {
			return fmt.Errorf("revolution triangle budget exceeded")
		}
	case "torus":
		if !finite(r.CenterZ) || !finite(r.MajorRadius) || !finite(r.MinorRadius) || r.MinorRadius <= 0 || r.MajorRadius <= r.MinorRadius || r.TubeSegments < 3 || r.TubeSegments > 8192 {
			return fmt.Errorf("invalid revolution torus")
		}
		if int64(2)*int64(r.AngularSegments)*int64(r.TubeSegments) > maxRevolutionTriangles {
			return fmt.Errorf("revolution triangle budget exceeded")
		}
	case "cylinder", "cone", "frustum":
		if !finite(r.ZLo) || !finite(r.ZHi) || r.ZHi <= r.ZLo || !finite(r.RadiusLo) || !finite(r.RadiusHi) || r.RadiusLo < 0 || r.RadiusHi < 0 {
			return fmt.Errorf("invalid revolution frustum bounds")
		}
		if r.RadiusLo == 0 && r.RadiusHi == 0 {
			return fmt.Errorf("invalid revolution zero-radius frustum")
		}
		if r.RadiusLo > 1e9 || r.RadiusHi > 1e9 || r.ZHi-r.ZLo > 1e9 {
			return fmt.Errorf("invalid revolution frustum scale")
		}
		scale := max(1., max(r.RadiusLo, r.RadiusHi))
		switch r.Model {
		case "cylinder":
			if r.RadiusLo <= 0 || r.RadiusHi <= 0 || math.Abs(r.RadiusLo-r.RadiusHi) > 1e-9*scale {
				return fmt.Errorf("invalid revolution cylinder radii")
			}
		case "cone":
			loZero, hiZero := r.RadiusLo <= 1e-9*scale, r.RadiusHi <= 1e-9*scale
			if loZero == hiZero {
				return fmt.Errorf("invalid revolution cone apex")
			}
		case "frustum":
			if r.RadiusLo <= 1e-9*scale || r.RadiusHi <= 1e-9*scale || math.Abs(r.RadiusLo-r.RadiusHi) <= 1e-9*scale {
				return fmt.Errorf("invalid revolution frustum radii")
			}
		}
		rings := 2
		if r.RadiusLo <= 1e-9*scale || r.RadiusHi <= 1e-9*scale {
			rings = 1
		}
		if int64(2)*int64(r.AngularSegments)*int64(rings) > maxRevolutionTriangles {
			return fmt.Errorf("revolution triangle budget exceeded")
		}
	case "spline":
		if !finite(r.ProfileTolerance) || r.ProfileTolerance <= 0 || r.ProfileTolerance > 1e6 {
			return fmt.Errorf("invalid revolution profile tolerance")
		}
		if len(r.Segments) < 1 || len(r.Segments) > 100000 {
			return fmt.Errorf("invalid revolution spline segment count")
		}
		for i, s := range r.Segments {
			for _, q := range [][2]float64{s.P0, s.P1, s.M0, s.M1} {
				if !finite(q[0]) || !finite(q[1]) {
					return fmt.Errorf("invalid revolution spline numbers")
				}
			}
			if s.P0[1] < -1e-9 || s.P1[1] < -1e-9 {
				return fmt.Errorf("revolution spline crosses rotation axis")
			}
			if math.Abs(s.M0[0]) > 1e9 || math.Abs(s.M0[1]) > 1e9 || math.Abs(s.M1[0]) > 1e9 || math.Abs(s.M1[1]) > 1e9 {
				return fmt.Errorf("invalid revolution spline tangents")
			}
			if i > 0 {
				q := r.Segments[i-1].P1
				if math.Abs(q[0]-s.P0[0]) > 1e-8 || math.Abs(q[1]-s.P0[1]) > 1e-8 {
					return fmt.Errorf("discontinuous revolution spline")
				}
			}
		}
		first, last := r.Segments[0].P0, r.Segments[len(r.Segments)-1].P1
		if r.Closed {
			if math.Abs(first[0]-last[0]) > 1e-8 || math.Abs(first[1]-last[1]) > 1e-8 {
				return fmt.Errorf("unclosed revolution spline loop")
			}
			for _, s := range r.Segments {
				if s.P0[1] <= 1e-9 || s.P1[1] <= 1e-9 {
					return fmt.Errorf("closed revolution profile touches axis")
				}
			}
		} else {
			if math.Abs(first[1]) > 1e-8 || math.Abs(last[1]) > 1e-8 {
				return fmt.Errorf("open revolution profile endpoints must lie on axis")
			}
			for i, s := range r.Segments {
				if i == 0 && math.Abs(s.P0[1]) <= 1e-8 {
					// Endpoint on axis is allowed.
				} else if s.P0[1] <= 1e-9 {
					return fmt.Errorf("open revolution profile touches axis internally")
				}
				if i == len(r.Segments)-1 && math.Abs(s.P1[1]) <= 1e-8 {
					// Endpoint on axis is allowed.
				} else if s.P1[1] <= 1e-9 {
					return fmt.Errorf("open revolution profile touches axis internally")
				}
			}
		}
	default:
		return fmt.Errorf("unknown revolution model")
	}
	if r.Model == "spline" {
		pts, closed, e := revolutionProfile(r)
		if e != nil {
			return e
		}
		if e := validateRevolutionProfile(pts, closed); e != nil {
			return e
		}
	}
	return nil
}

func revBezierFromHermite(s RevolutionSegment) [4][2]float64 {
	return [4][2]float64{
		s.P0,
		{s.P0[0] + s.M0[0]/3, s.P0[1] + s.M0[1]/3},
		{s.P1[0] - s.M1[0]/3, s.P1[1] - s.M1[1]/3},
		s.P1,
	}
}

func flattenRevolutionSegment(s RevolutionSegment, tolerance float64) [][2]float64 {
	b := revBezierFromHermite(s)
	var out [][2]float64
	out = append(out, b[0])
	var recurse func([4][2]float64, int)
	recurse = func(q [4][2]float64, depth int) {
		// Flatness: both interior Bezier controls must be within tolerance of
		// the chord. This bounds the curve deviation conservatively.
		dx, dy := q[3][0]-q[0][0], q[3][1]-q[0][1]
		len2 := dx*dx + dy*dy
		flat := true
		for _, c := range [2][2]float64{q[1], q[2]} {
			var d float64
			if len2 <= 1e-24 {
				d = math.Hypot(c[0]-q[0][0], c[1]-q[0][1])
			} else {
				d = math.Abs((c[0]-q[0][0])*dy-(c[1]-q[0][1])*dx) / math.Sqrt(len2)
			}
			if d > tolerance {
				flat = false
			}
		}
		if flat || depth >= 16 {
			if math.Hypot(q[3][0]-q[0][0], q[3][1]-q[0][1]) > 1e-12 || depth >= 16 {
				out = append(out, q[3])
			}
			return
		}
		// de Casteljau split at t=0.5.
		m01 := [2]float64{(q[0][0] + q[1][0]) / 2, (q[0][1] + q[1][1]) / 2}
		m12 := [2]float64{(q[1][0] + q[2][0]) / 2, (q[1][1] + q[2][1]) / 2}
		m23 := [2]float64{(q[2][0] + q[3][0]) / 2, (q[2][1] + q[3][1]) / 2}
		m012 := [2]float64{(m01[0] + m12[0]) / 2, (m01[1] + m12[1]) / 2}
		m123 := [2]float64{(m12[0] + m23[0]) / 2, (m12[1] + m23[1]) / 2}
		mid := [2]float64{(m012[0] + m123[0]) / 2, (m012[1] + m123[1]) / 2}
		recurse([4][2]float64{q[0], m01, m012, mid}, depth+1)
		recurse([4][2]float64{mid, m123, m23, q[3]}, depth+1)
	}
	recurse(b, 0)
	return out
}

func revolutionProfile(r RevolutionRecipe) (pts [][2]float64, closed bool, err error) {
	switch r.Model {
	case "sphere":
		L := r.LatitudeSegments
		pts = make([][2]float64, 0, L+1)
		for k := 0; k <= L; k++ {
			a := math.Pi * float64(k) / float64(L)
			z := r.CenterZ - r.Radius*math.Cos(a)
			rad := r.Radius * math.Sin(a)
			if k == 0 || k == L {
				rad = 0
			}
			pts = append(pts, [2]float64{z, rad})
		}
		return pts, false, nil
	case "torus":
		M := r.TubeSegments
		pts = make([][2]float64, 0, M)
		for j := 0; j < M; j++ {
			a := 2 * math.Pi * float64(j) / float64(M)
			pts = append(pts, [2]float64{r.CenterZ + r.MinorRadius*math.Sin(a), r.MajorRadius + r.MinorRadius*math.Cos(a)})
		}
		return pts, true, nil
	case "cylinder", "cone", "frustum":
		pts = append(pts, [2]float64{r.ZLo, 0})
		if r.RadiusLo > 1e-12 {
			pts = append(pts, [2]float64{r.ZLo, r.RadiusLo})
		}
		if r.RadiusHi > 1e-12 {
			pts = append(pts, [2]float64{r.ZHi, r.RadiusHi})
			pts = append(pts, [2]float64{r.ZHi, 0})
		} else {
			pts = append(pts, [2]float64{r.ZHi, 0})
		}
		return pts, false, nil
	case "spline":
		for _, s := range r.Segments {
			q := flattenRevolutionSegment(s, r.ProfileTolerance)
			if len(q) == 0 {
				continue
			}
			if len(pts) == 0 {
				pts = append(pts, q[0])
			}
			for _, p := range q[1:] {
				if len(pts) > 0 {
					last := pts[len(pts)-1]
					if math.Abs(last[0]-p[0]) <= 1e-13 && math.Abs(last[1]-p[1]) <= 1e-13 {
						continue
					}
				}
				pts = append(pts, p)
			}
		}
		if r.Closed {
			if len(pts) > 1 {
				first, last := pts[0], pts[len(pts)-1]
				if math.Abs(first[0]-last[0]) <= 1e-8 && math.Abs(first[1]-last[1]) <= 1e-8 {
					pts = pts[:len(pts)-1]
				}
			}
			if len(pts) < 3 {
				return nil, true, fmt.Errorf("degenerate closed revolution profile")
			}
		} else {
			if len(pts) < 2 {
				return nil, false, fmt.Errorf("degenerate open revolution profile")
			}
			// Open profile endpoints are on the axis.
			if math.Abs(pts[0][1]) < 1e-8 {
				pts[0][1] = 0
			}
			if math.Abs(pts[len(pts)-1][1]) < 1e-8 {
				pts[len(pts)-1][1] = 0
			}
		}
		return pts, r.Closed, nil
	default:
		return nil, false, fmt.Errorf("unknown revolution model")
	}
}

// Check that the meridian profile is valid for revolution and does not
// self-intersect. The profile is in the (z,r) half-plane with r>=0.
func validateRevolutionProfile(pts [][2]float64, closed bool) error {
	rtol := 1e-8
	zmin, zmax := math.Inf(1), math.Inf(-1)
	rmax := 0.
	for i, p := range pts {
		if !finite(p[0]) || !finite(p[1]) || p[1] < -rtol {
			return fmt.Errorf("revolution profile outside half-plane")
		}
		zmin, zmax = min(zmin, p[0]), max(zmax, p[0])
		rmax = max(rmax, p[1])
		if closed {
			if p[1] <= rtol {
				return fmt.Errorf("closed revolution profile touches axis")
			}
		} else if i != 0 && i != len(pts)-1 && p[1] <= rtol {
			return fmt.Errorf("open revolution profile touches axis internally")
		}
	}
	if !closed {
		if len(pts) < 3 || math.Abs(pts[0][1]) > rtol || math.Abs(pts[len(pts)-1][1]) > rtol {
			return fmt.Errorf("open revolution profile endpoints must lie on axis")
		}
	}
	if rmax <= rtol || zmax-zmin <= rtol && closed {
		return fmt.Errorf("degenerate revolution profile")
	}
	if closed {
		area := 0.
		for i, a := range pts {
			b := pts[(i+1)%len(pts)]
			area += a[0]*b[1] - b[0]*a[1]
		}
		if math.Abs(area) <= 1e-12*max(1, rmax*max(1, zmax-zmin)) {
			return fmt.Errorf("zero-area closed revolution profile")
		}
	}
	// Check proper self-intersections of non-adjacent meridian segments.
	n := len(pts)
	segCount := n
	if closed {
		segCount = n
	} else {
		segCount = n - 1
	}
	for i := 0; i < segCount; i++ {
		a, b := pts[i], pts[(i+1)%n]
		for j := i + 2; j < segCount; j++ {
			if closed && i == 0 && j == segCount-1 {
				continue
			}
			c, d := pts[j], pts[(j+1)%n]
			if properSegmentIntersect2(a, b, c, d) {
				return fmt.Errorf("revolution profile self-intersects")
			}
		}
	}
	return nil
}

func properSegmentIntersect2(a, b, c, d [2]float64) bool {
	o := func(p, q, r [2]float64) float64 {
		return (q[0]-p[0])*(r[1]-p[1]) - (q[1]-p[1])*(r[0]-p[0])
	}
	d1, d2 := o(a, b, c), o(a, b, d)
	d3, d4 := o(c, d, a), o(c, d, b)
	return ((d1 > 1e-12 && d2 < -1e-12) || (d1 < -1e-12 && d2 > 1e-12)) &&
		((d3 > 1e-12 && d4 < -1e-12) || (d3 < -1e-12 && d4 > 1e-12))
}

// GenerateSurfaceOfRevolution deterministically reconstructs the indexed
// mesh from a validated recipe. No source data is accepted or consulted.
func GenerateSurfaceOfRevolution(r RevolutionRecipe) (Mesh, error) {
	var m Mesh
	if e := validateRevolutionRecipe(r); e != nil {
		return m, e
	}
	pts, closed, e := revolutionProfile(r)
	if e != nil {
		return m, e
	}
	if e := validateRevolutionProfile(pts, closed); e != nil {
		return m, e
	}
	N := r.AngularSegments
	origin, axis, u, v := r.Origin, r.Axis, r.U, r.V
	addVertex := func(p Vec) int {
		i := len(m.Position) / 3
		m.Position = append(m.Position, p[0], p[1], p[2])
		return i
	}
	ringVertex := func(z, rad float64, j int) int {
		a := 2 * math.Pi * float64(j) / float64(N)
		p := add(add(add(origin, mul(axis, z)), mul(u, rad*math.Cos(a))), mul(v, rad*math.Sin(a)))
		return addVertex(p)
	}
	addTri := func(a, b, c int) {
		m.Index = append(m.Index, a, b, c)
	}
	if !closed {
		// Open profile from axis endpoint to axis endpoint. Endpoints become
		// single pole vertices; every interior meridian point becomes a ring.
		start := addVertex(add(origin, mul(axis, pts[0][0])))
		var rings [][]int
		for _, p := range pts[1 : len(pts)-1] {
			ring := make([]int, N)
			for j := 0; j < N; j++ {
				ring[j] = ringVertex(p[0], p[1], j)
			}
			rings = append(rings, ring)
		}
		end := addVertex(add(origin, mul(axis, pts[len(pts)-1][0])))
		// Start pole fan to the first ring.
		if len(rings) == 0 {
			return Mesh{}, fmt.Errorf("degenerate revolution profile has no rings")
		}
		for j := 0; j < N; j++ {
			k := (j + 1) % N
			addTri(start, rings[0][k], rings[0][j])
		}
		for i := 0; i+1 < len(rings); i++ {
			for j := 0; j < N; j++ {
				k := (j + 1) % N
				a, b := rings[i][j], rings[i][k]
				c, d := rings[i+1][j], rings[i+1][k]
				addTri(a, b, c)
				addTri(b, d, c)
			}
		}
		last := rings[len(rings)-1]
		for j := 0; j < N; j++ {
			k := (j + 1) % N
			addTri(last[j], last[k], end)
		}
	} else {
		M := len(pts)
		rings := make([][]int, M)
		for i, p := range pts {
			rings[i] = make([]int, N)
			for j := 0; j < N; j++ {
				rings[i][j] = ringVertex(p[0], p[1], j)
			}
		}
		for i := 0; i < M; i++ {
			ni := (i + 1) % M
			for j := 0; j < N; j++ {
				k := (j + 1) % N
				a, b := rings[i][j], rings[i][k]
				c, d := rings[ni][j], rings[ni][k]
				addTri(a, b, c)
				addTri(b, d, c)
			}
		}
	}
	if len(m.Index) == 0 || len(m.Index)/3 > maxRevolutionTriangles {
		return Mesh{}, fmt.Errorf("revolution mesh budget exceeded")
	}
	// Consistent orientation: choose outward winding by signed volume.
	vol := 0.
	for i := 0; i < len(m.Index); i += 3 {
		a := Vec{m.Position[3*m.Index[i]], m.Position[3*m.Index[i]+1], m.Position[3*m.Index[i]+2]}
		b := Vec{m.Position[3*m.Index[i+1]], m.Position[3*m.Index[i+1]+1], m.Position[3*m.Index[i+1]+2]}
		c := Vec{m.Position[3*m.Index[i+2]], m.Position[3*m.Index[i+2]+1], m.Position[3*m.Index[i+2]+2]}
		vol += dot(a, cross(b, c)) / 6
	}
	if math.Abs(vol) <= 1e-18 {
		return Mesh{}, fmt.Errorf("degenerate zero-volume revolution mesh")
	}
	if vol < 0 {
		for i := 0; i < len(m.Index); i += 3 {
			m.Index[i+1], m.Index[i+2] = m.Index[i+2], m.Index[i+1]
		}
	}
	// Degenerate triangle guard (zero-area triangles make invalid topology).
	for i := 0; i < len(m.Index); i += 3 {
		a := Vec{m.Position[3*m.Index[i]], m.Position[3*m.Index[i]+1], m.Position[3*m.Index[i]+2]}
		b := Vec{m.Position[3*m.Index[i+1]], m.Position[3*m.Index[i+1]+1], m.Position[3*m.Index[i+1]+2]}
		c := Vec{m.Position[3*m.Index[i+2]], m.Position[3*m.Index[i+2]+1], m.Position[3*m.Index[i+2]+2]}
		if norm(cross(sub(b, a), sub(c, a))) < 1e-12 {
			return Mesh{}, fmt.Errorf("degenerate revolution triangle")
		}
	}
	m.Vertices = len(m.Position) / 3
	m.Triangles = len(m.Index) / 3
	return m, nil
}
