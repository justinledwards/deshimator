package solver

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
)

// CurvedSweepRecipe represents a capped constant solid section transported along
// a planar circular arc. It does not store original source triangles.
// Radius is the cap centroid radius; Profile uses radial and negative binormal coordinates.
type CurvedSweepRecipe struct {
	Center, Axis, Radial Vec
	Radius, Angle        float64
	Stations             int
	Profile              ExtrusionProfile
}

type CurvedSweepReport struct {
	Candidates, ProfileParameters int
	Detail                        DetailReport
	Dimensions                    DimensionReport
	Volume                        VolumeReport
	Topology                      Topology
	Crossings                     int
}

type sweepCap struct {
	norm, center Vec
	area         float64
	boundary     []Vec
}

func sweepCaps(s Scan) []sweepCap {
	type group struct {
		n, c  Vec
		area  float64
		faces []int
	}
	pt := func(i int) Vec { return Vec(s.Position[3*i : 3*i+3]) }
	type face struct {
		n, c     Vec
		area     float64
		neighbor []int
	}
	fs := make([]face, len(s.Index)/3)
	edges := map[edgeKey]int{}
	for i := 0; i < len(fs); i++ {
		k := 3 * i
		a, b, c := pt(s.Index[k]), pt(s.Index[k+1]), pt(s.Index[k+2])
		v := cross(sub(b, a), sub(c, a))
		fs[i].area = norm(v) * .5
		fs[i].n = unit(v)
		fs[i].c = mul(add(add(a, b), c), 1./3)
		for j := 0; j < 3; j++ {
			e := edge(s.Index[k+j], s.Index[k+(j+1)%3])
			if j, ok := edges[e]; ok {
				fs[i].neighbor = append(fs[i].neighbor, j)
				fs[j].neighbor = append(fs[j].neighbor, i)
			} else {
				edges[e] = i
			}
		}
	}
	// Connected, seed-relative planar groups: unlike normal quantization,
	// float32 perturbations cannot arbitrarily split coincident cap triangles.
	// The fixed seed-plane test also prevents drift across a long curved strip.
	const planeEps = 0.001
	const normalEps = 0.002
	seen := make([]bool, len(fs))
	var ranked []*group
	for i, f := range fs {
		if seen[i] || f.area < 1e-10 {
			continue
		}
		seen[i] = true
		queue := []int{i}
		g := &group{}
		for h := 0; h < len(queue); h++ {
			j := queue[h]
			q := fs[j]
			g.n = add(g.n, mul(q.n, q.area))
			g.c = add(g.c, mul(q.c, q.area))
			g.area += q.area
			g.faces = append(g.faces, 3*j)
			for _, k := range q.neighbor {
				if seen[k] || fs[k].area < 1e-10 || dot(f.n, fs[k].n) < 1-normalEps*normalEps/2 {
					continue
				}
				ok := true
				for z := 0; z < 3; z++ {
					if math.Abs(dot(f.n, sub(pt(s.Index[3*k+z]), f.c))) > planeEps {
						ok = false
					}
				}
				if ok {
					seen[k] = true
					queue = append(queue, k)
				}
			}
		}
		if len(g.faces) >= 2 {
			ranked = append(ranked, g)
		}
	}
	sort.Slice(ranked, func(i, j int) bool {
		if ranked[i].area != ranked[j].area {
			return ranked[i].area > ranked[j].area
		}
		return ranked[i].faces[0] < ranked[j].faces[0]
	})
	var out []sweepCap
	for _, g := range ranked[:min(48, len(ranked))] {
		// A cap must be one disk. Planar faces with holes, multiple loops, or
		// disconnected islands are not this model family.
		edges := map[edgeKey]int{}
		for _, i := range g.faces {
			for k := 0; k < 3; k++ {
				edges[edge(s.Index[i+k], s.Index[i+(k+1)%3])]++
			}
		}
		adj := map[int][]int{}
		for _, i := range g.faces {
			for k := 0; k < 3; k++ {
				a, b := s.Index[i+k], s.Index[i+(k+1)%3]
				if edges[edge(a, b)] == 1 {
					adj[a] = append(adj[a], b)
					adj[b] = append(adj[b], a)
				}
			}
		}
		start := -1
		good := len(adj) >= 3
		for a, ns := range adj {
			if len(ns) != 2 {
				good = false
			}
			if start < 0 || a < start {
				start = a
			}
		}
		if !good {
			continue
		}
		prev, cur := -1, start
		var boundary []Vec
		for len(boundary) < len(adj) {
			boundary = append(boundary, pt(cur))
			ns := adj[cur]
			next := ns[0]
			if next == prev {
				next = ns[1]
			}
			prev, cur = cur, next
			if cur == start {
				break
			}
		}
		if cur != start || len(boundary) != len(adj) {
			continue
		}
		out = append(out, sweepCap{unit(g.n), mul(g.c, 1/g.area), g.area, boundary})
	}
	return out
}
func sweepSection(c sweepCap, r, v Vec) [][2]float64 {
	p := make([][2]float64, len(c.boundary))
	for i, q := range c.boundary {
		d := sub(q, c.center)
		p[i] = [2]float64{dot(d, r), dot(d, v)}
	}
	p = simplifyCollinear2(p, 1e-6)
	if polygonArea2(p) < 0 {
		reverse2(p)
	}
	return p
}
func sweepBoundaryDist(p, q [][2]float64) float64 {
	mx := 0.
	for _, v := range p {
		d := math.Inf(1)
		for i, a := range q {
			b := q[(i+1)%len(q)]
			x, y := b[0]-a[0], b[1]-a[1]
			z := x*x + y*y
			if z <= 0 {
				continue
			}
			t := max(0., min(1., ((v[0]-a[0])*x+(v[1]-a[1])*y)/z))
			d = min(d, math.Hypot(v[0]-a[0]-t*x, v[1]-a[1]-t*y))
		}
		mx = max(mx, d)
	}
	return mx
}

func GenerateCurvedSweep(r CurvedSweepRecipe) (Mesh, error) {
	var m Mesh
	if r.Profile.Parent != -1 || (r.Profile.Circle && (r.Profile.Segments < 3 || r.Profile.Segments > 1000 || !finite(r.Profile.Radius) || r.Profile.Radius <= 0)) || len(r.Profile.Polygon) > 1000 {
		return m, fmt.Errorf("invalid sweep profile")
	}
	for _, v := range append(append(r.Center[:], r.Axis[:]...), r.Radial[:]...) {
		if !finite(v) {
			return m, fmt.Errorf("invalid sweep frame")
		}
	}
	p := extrusionProfilePoints(r.Profile)
	n := len(p)
	if n < 3 || n > 1000 || r.Stations < 1 || r.Stations > 5000 || n*(r.Stations+1) > 1000000 || r.Radius <= 0 || r.Angle <= 0 || r.Angle >= math.Pi || math.Abs(norm(r.Axis)-1) > 1e-8 || math.Abs(norm(r.Radial)-1) > 1e-8 || math.Abs(dot(r.Axis, r.Radial)) > 1e-8 || !finite(r.Radius) || !finite(r.Angle) {
		return m, fmt.Errorf("invalid sweep recipe")
	}
	for _, q := range p {
		if !finite(q[0]) || !finite(q[1]) || r.Radius+q[0] <= 0 {
			return m, fmt.Errorf("sweep intersects bend axis")
		}
	}
	caps, e := triangulateCap2(p, nil)
	if e != nil {
		return m, e
	}
	tangent := cross(r.Axis, r.Radial)
	for i := 0; i <= r.Stations; i++ {
		a := r.Angle * float64(i) / float64(r.Stations)
		radial := add(mul(r.Radial, math.Cos(a)), mul(tangent, math.Sin(a)))
		for _, q := range p {
			point := add(r.Center, add(mul(radial, r.Radius+q[0]), mul(r.Axis, -q[1])))
			m.Position = append(m.Position, point[:]...)
		}
		if i < r.Stations {
			for j := 0; j < n; j++ {
				k := (j + 1) % n
				a, b := i*n+j, i*n+k
				m.Index = append(m.Index, a, b, a+n, b, b+n, a+n)
			}
		}
	}
	for _, t := range caps {
		m.Index = append(m.Index, t[2], t[1], t[0], r.Stations*n+t[0], r.Stations*n+t[1], r.Stations*n+t[2])
	}
	m.Vertices = len(m.Position) / 3
	m.Triangles = len(m.Index) / 3
	return m, nil
}

// DiscoverCurvedSweep accepts only a strict whole-solid validation against
// independently sampled source and reconstructed surface, not cap evidence alone.
// Input must be a normalized, consistently wound, closed connected scan.
func DiscoverCurvedSweep(s Scan, tol float64) (CurvedSweepRecipe, CurvedSweepReport, error) {
	return DiscoverCurvedSweepBudget(s, tol, len(s.Index)/3-1)
}

// DiscoverCurvedSweepBudget refuses candidates exceeding the requested triangle budget.
func DiscoverCurvedSweepBudget(s Scan, tol float64, target int) (CurvedSweepRecipe, CurvedSweepReport, error) {
	var report CurvedSweepReport
	if !finite(tol) || tol <= 0 || target < 4 {
		return CurvedSweepRecipe{}, report, fmt.Errorf("invalid tolerance")
	}
	top := TopologyOf(s.Position, s.Index)
	fans, wind := ManifoldFans(s.Index, len(s.Position)/3)
	if !closedForVolume(top) || top.Components != 1 || top.Euler != 2 || fans+wind != 0 {
		return CurvedSweepRecipe{}, report, fmt.Errorf("input not one closed manifold disk sweep solid")
	}
	caps := sweepCaps(s)
	for i, a := range caps {
		for _, b := range caps[i+1:] {
			// The cap normals point away from the swept solid. Recover bend angle and
			// radius in the actual, unrestricted 3D frame from them and the centroid chord.
			t0, t1 := mul(a.norm, -1), b.norm
			ax := cross(t0, t1)
			sin := norm(ax)
			angle := math.Atan2(sin, dot(t0, t1))
			if angle < .12 || angle > math.Pi-.08 || math.Abs(a.area-b.area) > max(a.area, b.area)*.01 {
				continue
			}
			ax = unit(ax)
			r0, r1 := cross(t0, ax), cross(t1, ax)
			chord, dr := sub(b.center, a.center), sub(r1, r0)
			rad := dot(chord, dr) / dot(dr, dr)
			if rad <= 0 || norm(sub(chord, mul(dr, rad))) > max(1e-5, tol*.1) {
				continue
			}
			p, q := sweepSection(a, r0, mul(ax, -1)), sweepSection(b, r1, mul(ax, -1))
			if max(sweepBoundaryDist(p, q), sweepBoundaryDist(q, p)) > tol*.15 || !loopSimple2(p) {
				continue
			}
			maxrad := rad
			valid := true
			for _, v := range p {
				if rad+v[0] <= tol {
					valid = false
				}
				maxrad = max(maxrad, rad+v[0])
			}
			if !valid {
				continue
			}
			recipe := CurvedSweepRecipe{Center: sub(a.center, mul(r0, rad)), Axis: ax, Radial: r0, Radius: rad, Angle: angle, Stations: max(3, int(math.Ceil(angle/math.Sqrt(2*tol/maxrad)))), Profile: ExtrusionProfile{Polygon: p, Parent: -1}}
			if center, r, err, ok := fitCircle2(p); ok && err < tol*.14 {
				seg := max(12, int(math.Ceil(math.Pi/math.Sqrt(tol*.2/r))))
				recipe.Profile = ExtrusionProfile{Circle: true, Center: center, Radius: r, Segments: seg, Parent: -1}
			}
			report.Candidates++
			m, e := GenerateCurvedSweep(recipe)
			if e != nil || m.Triangles >= top.Triangles || m.Triangles > target {
				continue
			}
			detail := ValidateDetail(s, m, 12000)
			worst := 0.
			for _, bin := range detail.WorstBins {
				worst = max(worst, bin.Stats.P95)
			}
			if max(detail.Area.P95, detail.ReverseArea.P95, detail.HighCurvature.P95, worst) > tol {
				continue
			}
			d := CompareDimensions(s, m, CoordinateTransform{Scale: 1}, tol)
			if !d.Passed {
				continue
			}
			out := TopologyOf(m.Position, m.Index)
			of, ow := ManifoldFans(m.Index, m.Vertices)
			if !closedForVolume(out) || out.Components != 1 || out.Euler != 2 || of+ow != 0 {
				continue
			}
			crossings := makeTree(m.Position, m.Index).crossings()
			volume := CompareVolume(s, m, top, out, fans, wind, of, ow, crossings, CoordinateTransform{Scale: 1}, tol)
			if crossings != 0 || !volume.Passed {
				continue
			}
			if makeTree(s.Position, s.Index).crossings() != 0 {
				return CurvedSweepRecipe{}, report, fmt.Errorf("input surface has intersections")
			}
			report.Detail = detail
			report.Dimensions = d
			report.Volume = volume
			report.Topology = out
			report.Crossings = crossings
			report.ProfileParameters = 2 * len(p)
			if recipe.Profile.Circle {
				report.ProfileParameters = 3
			}
			return recipe, report, nil
		}
	}
	return CurvedSweepRecipe{}, report, fmt.Errorf("no validated constant-section planar arc sweep")
}

// CurvedSweepPacket is a versioned, source-free standalone research recipe.
// The physical coordinate transform is stored explicitly; there is no mesh payload.
type CurvedSweepPacket struct {
	Magic     string
	Transform CoordinateTransform
	Recipe    CurvedSweepRecipe
}

func EncodeCurvedSweepPacket(r CurvedSweepRecipe, tr CoordinateTransform) ([]byte, error) {
	if !finite(tr.Scale) || tr.Scale <= 0 {
		return nil, fmt.Errorf("invalid transform")
	}
	for _, v := range tr.Center {
		if !finite(v) {
			return nil, fmt.Errorf("invalid transform")
		}
	}
	if _, e := GenerateCurvedSweep(r); e != nil {
		return nil, e
	}
	return json.Marshal(CurvedSweepPacket{"DSHS1", tr, r})
}
func DecodeCurvedSweepPacket(b []byte) (CurvedSweepPacket, error) {
	var p CurvedSweepPacket
	if len(b) > 1<<20 {
		return p, fmt.Errorf("oversized sweep packet")
	}
	if e := json.Unmarshal(b, &p); e != nil {
		return p, e
	}
	if p.Magic != "DSHS1" {
		return p, fmt.Errorf("unsupported sweep packet")
	}
	if !finite(p.Transform.Scale) || p.Transform.Scale <= 0 {
		return p, fmt.Errorf("invalid transform")
	}
	for _, v := range p.Transform.Center {
		if !finite(v) {
			return p, fmt.Errorf("invalid transform")
		}
	}
	if _, e := GenerateCurvedSweep(p.Recipe); e != nil {
		return p, e
	}
	return p, nil
}
func ReplayCurvedSweepPacket(p CurvedSweepPacket) (Mesh, error) {
	m, e := GenerateCurvedSweep(p.Recipe)
	if e != nil {
		return m, e
	}
	for i, v := range m.Position {
		m.Position[i] = v*p.Transform.Scale + p.Transform.Center[i%3]
	}
	return m, nil
}
func EncodeCurvedSweep(r CurvedSweepRecipe) ([]byte, error) {
	return EncodeCurvedSweepPacket(r, CoordinateTransform{Scale: 1})
}
func DecodeCurvedSweep(b []byte) (CurvedSweepRecipe, error) {
	p, e := DecodeCurvedSweepPacket(b)
	return p.Recipe, e
}
