// operationdiscover recovers virtual sharp intersections, rolling-edge
// hypotheses and planar cut profiles from an arbitrary STL + classifier
// report. It never keys off object names, region IDs, or world axes.
package operations

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type V [3]float64

func add(a, b V) V         { return V{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b V) V         { return V{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mul(a V, s float64) V { return V{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b V) float64   { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b V) V       { return V{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]} }
func norm(a V) float64     { return math.Sqrt(dot(a, a)) }
func unit(a V) V {
	n := norm(a)
	if n < 1e-20 {
		return V{}
	}
	return mul(a, 1/n)
}
func distLine(p, o, d V) float64 { return norm(cross(sub(p, o), d)) }
func sign(x float64) float64 {
	if x < 0 {
		return -1
	}
	return 1
}
func p95(a []float64) float64 {
	if len(a) == 0 {
		return math.Inf(1)
	}
	sort.Float64s(a)
	return a[int(.95*float64(len(a)-1))]
}
func median(a []float64) float64 { sort.Float64s(a); return a[len(a)/2] }

type Model struct {
	Origin, Axis                    V
	Radius, Span, RMS, SweepDegrees float64
	Slope, MajorRadius              float64
	Inward                          bool
}
type Region struct {
	ID                  int
	Surface, Feature    string
	Area                float64
	Model               *Model
	Neighbors, Supports []int
}
type Report struct {
	Regions    []Region
	FaceRegion []int
}
type Tri [3]int
type Edge [2]int

func edge(a, b int) Edge {
	if a > b {
		a, b = b, a
	}
	return Edge{a, b}
}

type Inc struct{ Face, Region int }
type Plane struct {
	N V
	D float64
}
type Fillet struct {
	ProjectedAcrossGap                                                             bool
	TangentGapA, TangentGapB                                                       float64
	Region                                                                         int
	Parents                                                                        [2]int
	Radius, MeasuredRadius, HoldoutP95, AxisAngleDegrees, CenterDisagreement, Area float64
	SharpPoint, SharpDirection, RollingCenter, TangentA, TangentB                  V
	Accepted                                                                       bool
}
type LoopEdge struct {
	A, B  int
	Other int
}
type Loop struct {
	Points []int
	Others []int
	Area   float64
}
type RoundProfile struct {
	CornerIndex              int
	SweepRadians             float64
	Region                   int
	Radius                   float64
	Axis, Center, Start, End V
}
type Cut struct {
	PlaneNormal                         V
	PlaneOffset                         float64
	Plane                               int
	Walls                               []int
	StopPlane                           *int
	Kind                                string
	Role                                string
	Corners, StopCorners                []V
	Rounds                              []RoundProfile
	CylinderRadius                      float64
	CylinderAxis, CylinderOrigin        V
	CylinderStart, CylinderEnd          V
	Depth, ProfileP95, ReverseP95, Area float64
	Accepted                            bool
	Reason                              string
}
type RaisedProfile struct {
	TopPlane, BasePlane                        int
	HoleStopPlane                              *int
	TopWalls, LowerWalls                       []int
	TopCorners, TransitionCorners, BaseCorners []V
	TopRounds, LowerRounds                     []Fillet
	TopHeight, TransitionHeight, BaseHeight    float64
	DraftDegrees                               []float64
	Valid                                      bool
	Reason                                     string
}
type Cavity struct {
	CeilingPlane, StepPlane, BasePlane                              int
	UpperWalls, LowerWalls                                          []int
	CeilingCorners, UpperStepCorners, LowerStepCorners, BaseCorners []V
	UpperDepth, LowerDepth                                          float64
	Valid                                                           bool
	Reason                                                          string
}
type Enclosure struct {
	CeilingPlane, BasePlane int
	InnerWalls              []int
	OuterPlaneGroups        [][]int
	Thicknesses             []float64
	BaseCorners, TopCorners []V
	Rounds                  []Fillet
	Valid                   bool
	Reason                  string
}
type OpenCut struct {
	Plane, BasePlane, OppositePlane                        int
	Legs                                                   [2]int
	Arch                                                   RoundProfile
	BaseStart, BaseEnd, OppositeBaseStart, OppositeBaseEnd V
	Depth, ArcP95, ArcReverseP95                           float64
	Valid                                                  bool
	Reason                                                 string
}
type RevolvedProfile struct {
	AttachmentRegions             []int
	CylinderRegions, PlaneRegions []int
	Axis, Origin                  V
	Profile                       [][2]float64 // axial distance, radius
	InferredAxisCaps              []int
	Valid                         bool
	Reason                        string
}
type Trim struct {
	MirroredFrom     *int
	MirrorNormal     V
	MirrorOffset     float64
	Plane, HostPlane int
	Offset           float64
	Extrusion        V
	OuterProfile     Cut
	Opening          *Cut
	Valid            bool
	Reason           string
}
type RoofPlate struct {
	CeilingPlane, TopPlane                    int
	SideWalls                                 []int
	TopCorners, BottomCorners, HostTopCorners []V
	TopNormal                                 V
	TopOffset, BottomOffset, Thickness        float64
	EdgeRadius, CornerRadius, JunctionRadius  float64
	JunctionRegions                           []int
	BottomRadiusEvidence, CornerEvidence      []int
	BottomSampleCount                         int
	Valid                                     bool
	Reason                                    string
}
type MeridianSegment struct {
	Region                  int
	Kind                    string
	Start, End, Mid, Center [2]float64
	Radius                  float64
}
type AxialStack struct {
	Regions                      []int
	Origin, Axis                 V
	Segments                     []MeridianSegment
	Base, Top                    float64
	BoreRegion                   int
	BoreRadius, BoreMin, BoreMax float64
	AttachmentPlane              *int
	MaxJoinGap                   float64
	Valid                        bool
	Reason                       string
}
type Result struct {
	Sockets            []Socket
	Reliefs            []Relief
	AxialStacks        []AxialStack
	RoofPlates         []RoofPlate
	Trims              []Trim
	Revolved           []RevolvedProfile
	OpenCuts           []OpenCut
	Enclosures         []Enclosure
	Cavities           []Cavity
	Triangles, Regions int
	Diagonal           float64
	Fillets            []Fillet
	Cuts               []Cut
	Raised             []RaisedProfile
	Summary            map[string]int
	ElapsedMS          float64
}

func readReport(path string) (Report, error) {
	f, e := os.Open(path)
	if e != nil {
		return Report{}, e
	}
	defer f.Close()
	var r io.Reader = f
	if len(path) >= 3 && path[len(path)-3:] == ".gz" {
		z, e := gzip.NewReader(f)
		if e != nil {
			return Report{}, e
		}
		defer z.Close()
		r = z
	}
	var a Report
	e = json.NewDecoder(r).Decode(&a)
	return a, e
}
func parseSTL(path string) ([]V, []Tri, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, nil, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil, nil, e
	}
	var head [84]byte
	_, headerErr := io.ReadFull(f, head[:])
	n := binary.LittleEndian.Uint32(head[80:])
	pts := []V{}
	tris := []Tri{}
	m := map[V]int{}
	var t Tri
	vertexCount := 0
	vertex := func(p V) error {
		for _, x := range p {
			if math.IsNaN(x) || math.IsInf(x, 0) {
				return fmt.Errorf("non-finite STL coordinate")
			}
		}
		ix, ok := m[p]
		if !ok {
			ix = len(pts)
			m[p] = ix
			pts = append(pts, p)
		}
		t[vertexCount%3] = ix
		vertexCount++
		if vertexCount%3 == 0 {
			tris = append(tris, t)
		}
		return nil
	}
	// Match file size exactly. An ASCII STL can start with arbitrary 80
	// bytes, and a bogus binary count must not control allocation.
	if headerErr == nil && 84+50*int64(n) == st.Size() {
		tris = make([]Tri, 0, int(n))
		var raw [50]byte
		r := bufio.NewReader(f)
		for i := uint32(0); i < n; i++ {
			if _, e = io.ReadFull(r, raw[:]); e != nil {
				return nil, nil, e
			}
			for j := 0; j < 3; j++ {
				var p V
				for k := 0; k < 3; k++ {
					p[k] = float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[12+j*12+k*4:])))
				}
				if e = vertex(p); e != nil {
					return nil, nil, e
				}
			}
		}
	} else {
		if _, e = f.Seek(0, io.SeekStart); e != nil {
			return nil, nil, e
		}
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			fields := strings.Fields(sc.Text())
			if len(fields) == 0 || fields[0] != "vertex" {
				continue
			}
			if len(fields) != 4 {
				return nil, nil, fmt.Errorf("invalid STL vertex")
			}
			var p V
			for j := 0; j < 3; j++ {
				p[j], e = strconv.ParseFloat(fields[j+1], 64)
				if e != nil {
					return nil, nil, e
				}
			}
			if e = vertex(p); e != nil {
				return nil, nil, e
			}
		}
		if e = sc.Err(); e != nil {
			return nil, nil, e
		}
	}
	if vertexCount == 0 || vertexCount%3 != 0 {
		return nil, nil, fmt.Errorf("empty or malformed STL")
	}
	return pts, tris, nil
}
func plane(r Region) Plane { n := unit(r.Model.Axis); return Plane{n, dot(n, r.Model.Origin)} }

// Solve two support planes at the point nearest the reference. The line
// direction is the cross product; the point is invariant to tangent shifts.
func intersect2(a, b Plane, ref V) (V, V, bool) {
	c := dot(a.N, b.N)
	det := 1 - c*c
	if det < 1e-8 {
		return V{}, V{}, false
	}
	x := a.D - dot(a.N, ref)
	y := b.D - dot(b.N, ref)
	p := add(ref, add(mul(a.N, (x-c*y)/det), mul(b.N, (y-c*x)/det)))
	return p, unit(cross(a.N, b.N)), true
}
func intersect3(a, b, c Plane) (V, bool) {
	d := dot(a.N, cross(b.N, c.N))
	if math.Abs(d) < 1e-8 {
		return V{}, false
	}
	return mul(add(add(mul(cross(b.N, c.N), a.D), mul(cross(c.N, a.N), b.D)), mul(cross(a.N, b.N), c.D)), 1/d), true
}
func selectFillets(reg map[int]Region, vs []V, fs []Tri, labels []int, diag float64) []Fillet {
	isCandidate := func(r Region) bool {
		return r.Surface == "cylinder" && r.Model != nil && r.Model.Radius > 0 && (r.Feature == "fillet" || (r.Model.SweepDegrees >= 10 && r.Model.SweepDegrees <= 190))
	}
	unique := map[int]map[int]bool{}
	for i, f := range fs {
		r, ok := reg[labels[i]]
		if !ok || !isCandidate(r) {
			continue
		}
		if unique[r.ID] == nil {
			unique[r.ID] = map[int]bool{}
		}
		for _, j := range f {
			unique[r.ID][j] = true
		}
	}
	samples := map[int][]V{}
	for id, q := range unique {
		ids := []int{}
		for j := range q {
			ids = append(ids, j)
		}
		sort.Ints(ids)
		for _, j := range ids {
			samples[id] = append(samples[id], vs[j])
		}
	}
	var out []Fillet
	for _, r := range reg {
		if !isCandidate(r) {
			continue
		}
		ps := map[int]bool{}
		direct := map[int]bool{}
		near := append(append([]int{}, r.Supports...), r.Neighbors...)
		for _, i := range near {
			direct[i] = true
		}
		// Project across a thin unlabeled/ambiguous strip by testing the
		// neighboring parent behind it. Filter by individual cylinder-
		// plane tangency before even considering pairs.
		expanded := append([]int{}, near...)
		for _, i := range near {
			expanded = append(expanded, reg[i].Neighbors...)
		}
		axis := unit(r.Model.Axis)
		for _, i := range expanded {
			v, ok := reg[i]
			if !ok || v.Surface != "plane" || v.Model == nil {
				continue
			}
			q := plane(v)
			distance := math.Abs(dot(q.N, r.Model.Origin) - q.D)
			if math.Abs(dot(q.N, axis)) > math.Sin(8*math.Pi/180) || math.Abs(distance-r.Model.Radius) > math.Max(diag*.0008, .25*r.Model.Radius) {
				continue
			}
			ps[i] = true
		}
		ids := []int{}
		for i := range ps {
			ids = append(ids, i)
		}
		sort.Ints(ids)
		if len(samples[r.ID]) < 4 {
			continue
		}
		data := samples[r.ID]
		bestScore := math.Inf(1)
		var best Fillet
		for j, ia := range ids {
			for _, ib := range ids[j+1:] {
				a, b := plane(reg[ia]), plane(reg[ib])
				sp, d, ok := intersect2(a, b, r.Model.Origin)
				if !ok {
					continue
				}
				angle := math.Acos(math.Min(1, math.Abs(dot(d, unit(r.Model.Axis))))) * 180 / math.Pi
				if angle > 8 {
					continue
				}
				sa := sign(dot(a.N, r.Model.Origin) - a.D)
				sb := sign(dot(b.N, r.Model.Origin) - b.D)
				predict := func(rad float64) (V, float64) {
					a0, b0 := a, b
					a0.D += sa * rad
					b0.D += sb * rad
					p, _, _ := intersect2(a0, b0, r.Model.Origin)
					sum := 0.
					n := 0
					for k := 0; k < len(data); k += 2 {
						e := distLine(data[k], p, d) - rad
						sum += e * e
						n++
					}
					return p, math.Sqrt(sum / float64(n))
				}
				l, h := r.Model.Radius*.75, r.Model.Radius*1.25
				for k := 0; k < 35; k++ {
					x, y := l+(h-l)/3, h-(h-l)/3
					_, e1 := predict(x)
					_, e2 := predict(y)
					if e1 < e2 {
						h = y
					} else {
						l = x
					}
				}
				rad := (l + h) / 2
				p, _ := predict(rad)
				var errors []float64
				for k := 1; k < len(data); k += 2 {
					errors = append(errors, math.Abs(distLine(data[k], p, d)-rad))
				}
				err := p95(errors)
				center := distLine(r.Model.Origin, p, d)
				score := err + .15*center + diag*angle*.00004
				if score < bestScore {
					bestScore = score
					ta, tb := sub(p, mul(a.N, sa*rad)), sub(p, mul(b.N, sb*rad))
					ga, gb := math.Inf(1), math.Inf(1)
					for _, x := range data {
						ga = math.Min(ga, distLine(x, ta, d))
						gb = math.Min(gb, distLine(x, tb, d))
					}
					across := !direct[ia] || !direct[ib]
					valid := err < math.Max(diag*.00006, .025*rad) && center < math.Max(diag*.0001, .05*rad) && angle < 3
					// Non-classified candidates require both contact lines
					// to be supported by actual surface samples.
					if r.Feature != "fillet" && (ga > math.Max(diag*.0005, .13*rad) || gb > math.Max(diag*.0005, .13*rad)) {
						valid = false
					}
					best = Fillet{Region: r.ID, Parents: [2]int{ia, ib}, Radius: rad, MeasuredRadius: r.Model.Radius, HoldoutP95: err, AxisAngleDegrees: angle, CenterDisagreement: center, Area: r.Area, SharpPoint: sp, SharpDirection: d, RollingCenter: p, TangentA: ta, TangentB: tb, Accepted: valid, ProjectedAcrossGap: across, TangentGapA: ga, TangentGapB: gb}
				}
			}
		}
		if !math.IsInf(bestScore, 1) {
			out = append(out, best)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Region < out[j].Region })
	return out
}
func basis(n V) (V, V) {
	a := V{1, 0, 0}
	if math.Abs(dot(n, a)) > .8 {
		a = V{0, 1, 0}
	}
	u := unit(cross(n, a))
	return u, cross(n, u)
}
func areaLoop(l []int, pts []V, u, v V) float64 {
	a := 0.
	for i, j := range l {
		p, q := pts[j], pts[l[(i+1)%len(l)]]
		a += dot(p, u)*dot(q, v) - dot(q, u)*dot(p, v)
	}
	return a / 2
}
func inside(p V, l []int, pts []V, u, v V) bool {
	x, y := dot(p, u), dot(p, v)
	hit := false
	for i, j := range l {
		a, b := pts[j], pts[l[(i+1)%len(l)]]
		x1, y1, x2, y2 := dot(a, u), dot(a, v), dot(b, u), dot(b, v)
		if (y1 > y) != (y2 > y) && x < (x2-x1)*(y-y1)/(y2-y1)+x1 {
			hit = !hit
		}
	}
	return hit
}
func traceLoops(edges []LoopEdge) []Loop {
	adj := map[int][]int{}
	for i, e := range edges {
		adj[e.A] = append(adj[e.A], i)
		adj[e.B] = append(adj[e.B], i)
	}
	used := make([]bool, len(edges))
	var out []Loop
	for _, es := range adj {
		sort.Ints(es)
	}
	for i, e := range edges {
		if used[i] {
			continue
		}
		start, cur := e.A, e.A
		id := i
		var p, other []int
		for {
			if used[id] {
				break
			}
			used[id] = true
			z := edges[id]
			p = append(p, cur)
			other = append(other, z.Other)
			if z.A == cur {
				cur = z.B
			} else {
				cur = z.A
			}
			if cur == start {
				if len(p) >= 3 {
					out = append(out, Loop{Points: p, Others: other})
				}
				break
			}
			if len(adj[cur]) != 2 {
				break
			}
			next := -1
			for _, k := range adj[cur] {
				if !used[k] {
					next = k
					break
				}
			}
			if next < 0 {
				break
			}
			id = next
		}
	}
	return out
}
func pointSeg(p, a, b V) float64 {
	d := sub(b, a)
	u := dot(sub(p, a), d) / math.Max(dot(d, d), 1e-20)
	u = math.Max(0, math.Min(1, u))
	return norm(sub(p, add(a, mul(d, u))))
}
func distPoly(p V, poly []V) float64 {
	d := math.Inf(1)
	for i, a := range poly {
		d = math.Min(d, pointSeg(p, a, poly[(i+1)%len(poly)]))
	}
	return d
}
func posN(reg int, ns map[int]V) V { return unit(ns[reg]) }
func cylinderOnPlane(q V, d V, p Plane) (V, bool) {
	k := dot(p.N, d)
	if math.Abs(k) < 1e-8 {
		return V{}, false
	}
	return add(q, mul(d, (p.D-dot(p.N, q))/k)), true
}
func scoreProfile(source, profile []V) (float64, float64) {
	var a, b []float64
	for _, q := range source {
		a = append(a, distPoly(q, profile))
	}
	for i, q := range profile {
		z := profile[(i+1)%len(profile)]
		for j := 0; j < 32; j++ {
			b = append(b, distPoly(add(q, mul(sub(z, q), float64(j)/32)), source))
		}
	}
	return p95(a), p95(b)
}

// Intersect the curved parent cylinder with the base face and its two
// neighboring planar supports. Endpoints are chosen using observed edge
// evidence, not copied; sweep direction is selected by intermediate samples.
func projectCylinderArc(p, a, b Plane, w Region, evidence []V) (RoundProfile, []V, bool) {
	if w.Surface != "cylinder" || w.Model == nil || w.Model.Radius <= 0 || len(evidence) < 2 {
		return RoundProfile{}, nil, false
	}
	d := unit(w.Model.Axis)
	if math.Abs(dot(d, p.N)) < .2 {
		return RoundProfile{}, nil, false
	}
	o := w.Model.Origin
	r := w.Model.Radius
	u, v := basis(d)
	center, _ := cylinderOnPlane(o, d, p)
	// Profile ellipse is c+A*cos(theta)+B*sin(theta).
	p0, _ := cylinderOnPlane(add(o, mul(u, r)), d, p)
	p1, _ := cylinderOnPlane(add(o, mul(v, r)), d, p)
	U := sub(p0, center)
	V0 := sub(p1, center)
	point := func(t float64) V { return add(center, add(mul(U, math.Cos(t)), mul(V0, math.Sin(t)))) }
	solve := func(q Plane, near V) (float64, bool) {
		A, B := dot(q.N, U), dot(q.N, V0)
		C := q.D - dot(q.N, center)
		h := math.Hypot(A, B)
		if h < 1e-12 || math.Abs(C) > h*1.02 {
			return 0, false
		}
		phi := math.Atan2(B, A)
		x := math.Acos(math.Max(-1, math.Min(1, C/h)))
		t1, t2 := phi+x, phi-x
		if norm(sub(point(t1), near)) < norm(sub(point(t2), near)) {
			return t1, true
		}
		return t2, true
	}
	// Run edges are oriented with the polygon. The evidence first/last
	// points identify the correct endpoints and sweep, even at tangencies.
	t0, ok0 := solve(a, evidence[0])
	t1, ok1 := solve(b, evidence[len(evidence)-1])
	if !ok0 || !ok1 {
		return RoundProfile{}, nil, false
	}
	h := math.Mod(t1-t0+4*math.Pi, 2*math.Pi)
	opts := []float64{h, h - 2*math.Pi}
	best := math.Inf(1)
	var arc []V
	bestSweep := 0.
	for _, delta := range opts {
		if math.Abs(delta) < 1e-6 {
			continue
		}
		q := make([]V, 97)
		for i := range q {
			q[i] = point(t0 + delta*float64(i)/96)
		}
		sum := 0.
		for _, p := range evidence {
			d0 := math.Inf(1)
			for i, j := range q[:len(q)-1] {
				d0 = math.Min(d0, pointSeg(p, j, q[i+1]))
			}
			sum += d0 * d0
		}
		if sum < best {
			best = sum
			arc = q
			bestSweep = delta
		}
	}
	if len(arc) < 2 {
		return RoundProfile{}, nil, false
	}
	return RoundProfile{SweepRadians: bestSweep, Region: w.ID, Radius: r, Axis: d, Center: center, Start: arc[0], End: arc[len(arc)-1]}, arc, true
}
func roundedProfile(p Plane, chain []int, reg map[int]Region, fm map[int]Fillet, evidence map[int][]V) ([]V, []V, []int, []RoundProfile, bool) {
	// Trace around the opening: each analytic planar run intersects the
	// next at a virtual sharp corner; the observed cylinder then implies
	// the two tangent lines, projected onto the opening support.
	var pl []int
	var pi []int
	for k, id := range chain {
		r := reg[id]
		if r.Surface == "plane" && r.Model != nil {
			pl = append(pl, id)
			pi = append(pi, k)
		}
	}
	if len(pl) < 3 || len(pl) > 32 {
		return nil, nil, nil, nil, false
	}
	var corners, profile []V
	var rounds []RoundProfile
	for k, a := range pl {
		b := pl[(k+1)%len(pl)]
		q, ok := intersect3(p, plane(reg[a]), plane(reg[b]))
		if !ok {
			return nil, nil, nil, nil, false
		}
		corners = append(corners, q)
		j := (pi[k] + 1) % len(chain)
		end := pi[(k+1)%len(pi)]
		if j == end {
			profile = append(profile, q)
			continue
		}
		if (j+1)%len(chain) != end {
			return nil, nil, nil, nil, false
		}
		f, ok := fm[chain[j]]
		if !ok || !f.Accepted || math.Abs(dot(f.SharpDirection, p.N)) < .9 || !((f.Parents[0] == a && f.Parents[1] == b) || (f.Parents[0] == b && f.Parents[1] == a)) {
			w := reg[chain[j]]
			rr, arc, valid := projectCylinderArc(p, plane(reg[a]), plane(reg[b]), w, evidence[chain[j]])
			if !valid {
				return nil, nil, nil, nil, false
			}
			rr.CornerIndex = k
			rounds = append(rounds, rr)
			profile = append(profile, arc...)
			continue
		}
		t0, t1 := f.TangentA, f.TangentB
		if f.Parents[0] != a {
			t0, t1 = t1, t0
		}
		d := f.SharpDirection
		o := f.RollingCenter
		u := unit(sub(t0, o))
		v := unit(sub(t1, o))
		h := math.Atan2(dot(d, cross(u, v)), dot(u, v))
		if math.Abs(h) < 1e-6 {
			return nil, nil, nil, nil, false
		}
		start, ok := cylinderOnPlane(t0, d, p)
		if !ok {
			return nil, nil, nil, nil, false
		}
		stop, _ := cylinderOnPlane(t1, d, p)
		center, _ := cylinderOnPlane(o, d, p)
		round := RoundProfile{SweepRadians: h, Region: f.Region, Radius: f.Radius, Axis: d, Center: center, Start: start, End: stop}
		arc := []V{}
		for i := 0; i <= 64; i++ {
			theta := h * float64(i) / 64
			P := add(o, mul(add(mul(u, math.Cos(theta)), mul(cross(d, u), math.Sin(theta))), f.Radius))
			z, _ := cylinderOnPlane(P, d, p)
			arc = append(arc, z)
		}
		score := func(q []V) float64 {
			e := 0.
			for _, p := range evidence[chain[j]] {
				best := math.Inf(1)
				for i, z := range q[:len(q)-1] {
					best = math.Min(best, pointSeg(p, z, q[i+1]))
				}
				e += best * best
			}
			return e
		}
		if rr, ar, valid := projectCylinderArc(p, plane(reg[a]), plane(reg[b]), reg[chain[j]], evidence[chain[j]]); valid && score(ar) < score(arc) {
			round = rr
			arc = ar
		}
		round.CornerIndex = k
		rounds = append(rounds, round)
		profile = append(profile, arc...)
	}
	return corners, profile, pl, rounds, true
}
func discoverCuts(reg map[int]Region, pts []V, fs []Tri, labels []int, diag float64, fillets []Fillet) []Cut {
	fm := map[int]Fillet{}
	for _, f := range fillets {
		fm[f.Region] = f
	}
	edges := map[Edge][]Inc{}
	norms := map[int]V{}
	for i, f := range fs {
		r := labels[i]
		if r < 0 {
			continue
		}
		n := cross(sub(pts[f[1]], pts[f[0]]), sub(pts[f[2]], pts[f[0]]))
		if norm(n) < 1e-18 {
			continue
		}
		norms[r] = add(norms[r], n)
		for k, a := range f {
			b := f[(k+1)%3]
			if a != b {
				q := edge(a, b)
				edges[q] = append(edges[q], Inc{i, r})
			}
		}
	}
	pe := map[int][]LoopEdge{}
	for e, inc := range edges {
		if len(inc) != 2 || inc[0].Region == inc[1].Region {
			continue
		}
		for i := 0; i < 2; i++ {
			a, b := inc[i].Region, inc[1-i].Region
			if r, ok := reg[a]; ok && r.Surface == "plane" && r.Model != nil {
				pe[a] = append(pe[a], LoopEdge{e[0], e[1], b})
			}
		}
	}
	var out []Cut
	for id, es := range pe {
		sort.Slice(es, func(i, j int) bool {
			if es[i].A != es[j].A {
				return es[i].A < es[j].A
			}
			if es[i].B != es[j].B {
				return es[i].B < es[j].B
			}
			return es[i].Other < es[j].Other
		})
		if len(es) < 3 {
			continue
		}
		r := reg[id]
		p := plane(r)
		u, v := basis(p.N)
		loops := traceLoops(es)
		for i := range loops {
			loops[i].Area = math.Abs(areaLoop(loops[i].Points, pts, u, v))
		}
		sort.Slice(loops, func(i, j int) bool { return loops[i].Area > loops[j].Area })
		for k, l := range loops {
			if l.Area < diag*diag*1e-7 {
				continue
			}
			depth := 0
			for j := 0; j < k; j++ {
				if inside(pts[l.Points[0]], loops[j].Points, pts, u, v) {
					depth++
				}
			}
			outer := depth%2 == 0
			role := "aperture"
			if outer {
				role = "outer"
			}
			cut := Cut{Plane: id, PlaneNormal: p.N, PlaneOffset: p.D, Role: role, Kind: "unresolved", Area: l.Area, Reason: "no supported simple cut profile"}
			// Contiguous support chain on the measured loop. Tiny fragmented
			// coplanar patches can be merged in a later general support pass.
			var walls []int
			for _, a := range l.Others {
				if len(walls) == 0 || walls[len(walls)-1] != a {
					walls = append(walls, a)
				}
			}
			if len(walls) > 1 && walls[0] == walls[len(walls)-1] {
				walls = walls[:len(walls)-1]
			}
			cut.Walls = walls
			evidence := map[int][]V{}
			start := 0
			for j := range l.Others {
				if l.Others[j] != l.Others[(j+len(l.Others)-1)%len(l.Others)] {
					start = j
					break
				}
			}
			for jj := 0; jj < len(l.Others); jj++ {
				j := (start + jj) % len(l.Others)
				q := l.Others[j]
				if len(evidence[q]) == 0 || l.Others[(j+len(l.Others)-1)%len(l.Others)] != q {
					evidence[q] = append(evidence[q], pts[l.Points[j]])
				}
				evidence[q] = append(evidence[q], pts[l.Points[(j+1)%len(l.Points)]])
			}
			source := []V{}
			for _, j := range l.Points {
				source = append(source, pts[j])
			}
			var profile []V
			var wallPlanes []int
			if len(walls) == 1 {
				w := reg[walls[0]]
				if w.Model != nil && w.Surface == "cylinder" && math.Abs(dot(unit(w.Model.Axis), p.N)) > .2 {
					axis := unit(w.Model.Axis)
					o := w.Model.Origin
					u, v := basis(axis)
					rad := w.Model.Radius
					for i := 0; i < 512; i++ {
						t := 2 * math.Pi * float64(i) / 512
						q := add(o, mul(add(mul(u, math.Cos(t)), mul(v, math.Sin(t))), rad))
						z, ok := cylinderOnPlane(q, axis, p)
						if ok {
							profile = append(profile, z)
						}
					}
					cut.CylinderRadius = rad
					cut.CylinderAxis = axis
					cut.CylinderOrigin = o
					cut.Kind = "cylindrical_aperture"
				}
			} else {
				var ok bool
				cut.Corners, profile, wallPlanes, cut.Rounds, ok = roundedProfile(p, walls, reg, fm, evidence)
				if ok {
					if len(cut.Rounds) > 0 {
						cut.Kind = "rounded_planar_aperture"
					} else {
						cut.Kind = "planar_aperture"
					}
				}
			}
			if len(profile) < 3 {
				if !outer {
					out = append(out, cut)
				}
				continue
			}
			cut.ProfileP95, cut.ReverseP95 = scoreProfile(source, profile)
			tol := math.Max(diag*.00006, math.Sqrt(l.Area)*.002)
			if cut.ProfileP95 > tol || cut.ReverseP95 > tol {
				cut.Reason = "projected intersections fail bidirectional aperture error"
				out = append(out, cut)
				continue
			}
			cut.Accepted = true
			cut.Reason = "projected parent intersections match observed aperture"
			if outer {
				cut.Kind = "projected_outer_profile"
				cut.Reason = "projected supporting intersections match the external contour"
				out = append(out, cut)
				continue
			}

			common := map[int]int{}
			for _, w := range walls {
				for _, j := range reg[w].Neighbors {
					common[j]++
				}
			}
			best := math.Inf(1)
			for j, count := range common {
				if j == id || count != len(walls) {
					continue
				}
				q, ok := reg[j]
				if !ok || q.Surface != "plane" || q.Model == nil {
					continue
				}
				dest := plane(q)
				if math.Abs(dot(p.N, dest.N)) < .998 {
					continue
				}
				// Plane normal may be unoriented in fit; use actual STL region orientation
				dep := math.Abs(dot(sub(q.Model.Origin, r.Model.Origin), p.N))
				if dep < diag*1e-5 || dep >= best {
					continue
				}
				end := []V{}
				for k, a := range wallPlanes {
					v, ok := intersect3(dest, plane(reg[a]), plane(reg[wallPlanes[(k+1)%len(wallPlanes)]]))
					if !ok {
						end = nil
						break
					}
					end = append(end, v)
				}
				if len(wallPlanes) > 0 && len(end) != len(wallPlanes) {
					continue
				}
				best = dep
				cut.Depth = dep
				stop := j
				cut.StopPlane = &stop
				cut.StopCorners = end
				if cut.CylinderRadius > 0 {
					cut.CylinderStart, _ = cylinderOnPlane(cut.CylinderOrigin, cut.CylinderAxis, p)
					cut.CylinderEnd, _ = cylinderOnPlane(cut.CylinderOrigin, cut.CylinderAxis, dest)
				}

				if dot(posN(id, norms), posN(j, norms)) > .9 {
					if len(cut.Rounds) > 0 {
						cut.Kind = "rounded_blind_cut_to_plane"
					} else if cut.CylinderRadius > 0 {
						cut.Kind = "cylindrical_blind_cut_to_plane"
					} else {
						cut.Kind = "blind_cut_to_plane"
					}
				} else {
					if len(cut.Rounds) > 0 {
						cut.Kind = "rounded_through_cut_to_plane"
					} else if cut.CylinderRadius > 0 {
						cut.Kind = "cylindrical_through_cut_to_plane"
					} else {
						cut.Kind = "through_cut_to_plane"
					}
				}
			}
			out = append(out, cut)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Plane == out[j].Plane {
			return out[i].Area > out[j].Area
		}
		return out[i].Plane < out[j].Plane
	})
	return out
}

// Follow the adjacent support planes below a raised planar profile. Where
// a wall changes draft, extend both supports to their virtual intersection
// and use the common transition plane. No predeclared heights or pocket IDs.
func discoverRaised(cuts []Cut, fillets []Fillet, reg map[int]Region, pts []V, fs []Tri, labels []int, diag float64) []RaisedProfile {
	var out []RaisedProfile
	byPlane := map[int][]Cut{}
	for _, c := range cuts {
		if c.Accepted {
			byPlane[c.Plane] = append(byPlane[c.Plane], c)
		}
	}
	regionsVertices := map[int][]int{}
	for i, f := range fs {
		r := labels[i]
		if r >= 0 {
			regionsVertices[r] = append(regionsVertices[r], f[:]...)
		}
	}
	for id, list := range byPlane {
		var outer *Cut
		var hole *Cut
		for i := range list {
			c := &list[i]
			if c.Role == "outer" && len(c.Corners) >= 3 {
				outer = c
			}
			if c.Role == "aperture" && c.StopPlane != nil && c.Kind == "blind_cut_to_plane" {
				hole = c
			}
		}
		if outer==nil && hole!=nil {
			outer=projectCap(reg,pts,regionsVertices,*hole)
		}
		if outer == nil || hole == nil {
			continue
		}
		cap := plane(reg[id])
		up := cap.N
		// Orient outward by comparing aperture and blind stop positions.
		if dot(sub(reg[id].Model.Origin, reg[*hole.StopPlane].Model.Origin), up) < 0 {
			up = mul(up, -1)
		}
		height := dot(reg[id].Model.Origin, up)
		eps := diag * .0001
		span := func(id int) (float64, float64) {
			l, h := math.Inf(1), math.Inf(-1)
			for _, i := range regionsVertices[id] {
				x := dot(pts[i], up)
				l = math.Min(l, x)
				h = math.Max(h, x)
			}
			return l, h
		}
		var walls []int
		for _, i := range outer.Walls {
			if reg[i].Surface == "plane" && reg[i].Model != nil {
				walls = append(walls, i)
			}
		}
		if len(walls) < 3 || len(walls) > 12 {
			continue
		}
		q := RaisedProfile{TopPlane: id, HoleStopPlane: hole.StopPlane, TopWalls: walls, TopCorners: outer.Corners, TopHeight: height, Reason: "unverified support continuation"}
		var lower []int
		var transitions []float64
		var draft []float64
		for _, w := range walls {
			r := reg[w]
			p := plane(r)
			lo, _ := span(w)
			best := w
			bestCost := math.Inf(1)
			vh := lo
			ang0 := 0.
			for _, i := range r.Neighbors {
				if i == id {
					continue
				}
				c, ok := reg[i]
				if !ok || c.Surface != "plane" || c.Model == nil {
					continue
				}
				cl, ch := span(i)
				if cl >= lo-eps || math.Abs(ch-lo) > diag*.01 {
					continue
				}
				n := plane(c)
				ang := math.Acos(math.Min(1, math.Abs(dot(p.N, n.N)))) * 180 / math.Pi
				if ang < .15 || ang > 30 {
					continue
				}
				z, d, ok := intersect2(p, n, r.Model.Origin)
				if !ok || math.Abs(dot(d, up)) > .03 {
					continue
				}
				h := dot(z, up)
				cost := math.Abs(h-lo) + math.Abs(ch-lo)
				if cost < bestCost {
					bestCost = cost
					best = i
					vh = h
					ang0 = ang
				}
			}
			lower = append(lower, best)
			draft = append(draft, ang0)
			if best != w {
				transitions = append(transitions, vh)
			}
		}
		q.LowerWalls = lower
		q.DraftDegrees = draft
		if len(transitions) < 2 {
			out = append(out, q)
			continue
		}
		th := median(transitions)
		valid := true
		for _, h := range transitions {
			if math.Abs(h-th) > diag*.001 {
				valid = false
			}
		}
		if !valid {
			q.Reason = "continuation intersections do not share a transition plane"
			out = append(out, q)
			continue
		}
		q.TransitionHeight = th
		common := map[int]int{}
		for _, w := range lower {
			for _, i := range reg[w].Neighbors {
				common[i]++
			}
		}
		base := -1
		best := math.Inf(1)
		for i, count := range common {
			r := reg[i]
			if count != len(lower) || r.Surface != "plane" || r.Model == nil || math.Abs(dot(unit(r.Model.Axis), up)) < .998 {
				continue
			}
			h := dot(r.Model.Origin, up)
			if h >= th-eps {
				continue
			}
			if th-h < best || th-h==best&&i<base {
				best = th - h
				base = i
			}
		}
		if base < 0 {
			q.Reason = "no common adjacent stop/base support"
			out = append(out, q)
			continue
		}
		q.BasePlane = base
		q.BaseHeight = dot(reg[base].Model.Origin, up)
		bp := Plane{up, q.BaseHeight}
		tp := Plane{up, th}
		for i, a := range lower {
			b := lower[(i+1)%len(lower)]
			c, ok := intersect3(bp, plane(reg[a]), plane(reg[b]))
			if !ok {
				valid = false
				break
			}
			q.BaseCorners = append(q.BaseCorners, c)
			z, ok := intersect3(tp, plane(reg[a]), plane(reg[b]))
			if !ok {
				valid = false
				break
			}
			q.TransitionCorners = append(q.TransitionCorners, z)
		}
		if !valid {
			q.Reason = "singular projected profile"
			out = append(out, q)
			continue
		}
		for _, f := range fillets {
			if !f.Accepted {
				continue
			}
			for i, a := range walls {
				b := walls[(i+1)%len(walls)]
				if (f.Parents[0] == a && f.Parents[1] == b) || (f.Parents[0] == b && f.Parents[1] == a) {
					q.TopRounds = append(q.TopRounds, f)
				}
			}
			for i, a := range lower {
				b := lower[(i+1)%len(lower)]
				if (f.Parents[0] == a && f.Parents[1] == b) || (f.Parents[0] == b && f.Parents[1] == a) {
					q.LowerRounds = append(q.LowerRounds, f)
				}
			}
		}
		q.Valid = true
		q.Reason = "adjacent plane supports project to common draft transition and base; native replay pending"
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].TopPlane < out[j].TopPlane })
	return out
}

// A planar ceiling bounded by inward-oriented walls is evidence for an
// enclosed cavity. A horizontal shelf can connect two offset parallel
// wall supports: project both wall sets to the shelf and base, building
// an ordered piecewise cut-volume hypothesis.
func discoverCavities(cuts []Cut, reg map[int]Region, pts []V, fs []Tri, labels []int, diag float64) []Cavity {
	normals := map[int]V{}
	rv := map[int][]int{}
	for i, f := range fs {
		r := labels[i]
		if r < 0 {
			continue
		}
		normals[r] = add(normals[r], cross(sub(pts[f[1]], pts[f[0]]), sub(pts[f[2]], pts[f[0]])))
		rv[r] = append(rv[r], f[:]...)
	}
	var out []Cavity
	for _, c := range cuts {
		if !c.Accepted || c.Role != "outer" || len(c.Corners) < 4 || len(c.Corners) > 8 || len(c.Rounds) > 0 {
			continue
		}
		ceil := reg[c.Plane]
		dir := unit(normals[c.Plane])
		if norm(dir) < .9 {
			continue
		}
		o := ceil.Model.Origin
		h0 := dot(o, dir)
		eps := diag * .0001
		center := V{}
		for _, q := range c.Corners {
			center = add(center, mul(q, 1/float64(len(c.Corners))))
		}
		var walls []int
		inward := true
		for _, i := range c.Walls {
			w := reg[i]
			if w.Surface != "plane" || w.Model == nil {
				inward = false
				break
			}
			if dot(unit(normals[i]), sub(center, w.Model.Origin)) < eps {
				inward = false
				break
			}
			walls = append(walls, i)
		}
		if !inward || len(walls) != len(c.Corners) {
			continue
		}
		span := func(i int) (float64, float64) {
			l, h := math.Inf(1), math.Inf(-1)
			for _, j := range rv[i] {
				x := dot(pts[j], dir)
				l = math.Min(l, x)
				h = math.Max(h, x)
			}
			return l, h
		}
		stepID := -1
		stepHeight := math.Inf(1)
		lower := append([]int{}, walls...)
		for k, w := range walls {
			a := reg[w]
			na := plane(a)
			_, wallEnd := span(w)
			best := math.Inf(1)
			chosen := -1
			chosenStep := -1
			chosenH := 0.
			for _, i := range a.Neighbors {
				s := reg[i]
				if i == c.Plane || s.Surface != "plane" || s.Model == nil || math.Abs(dot(unit(s.Model.Axis), dir)) < .998 {
					continue
				}
				h := dot(s.Model.Origin, dir)
				if h <= h0+eps || math.Abs(wallEnd-h) > diag*.005 {
					continue
				}
				for _, j := range s.Neighbors {
					b := reg[j]
					if j == w || b.Surface != "plane" || b.Model == nil {
						continue
					}
					nb := plane(b)
					if math.Abs(dot(na.N, nb.N)) < .998 || dot(unit(normals[w]), unit(normals[j])) < .98 {
						continue
					}
					separation := math.Abs(dot(na.N, sub(b.Model.Origin, a.Model.Origin)))
					if separation < diag*.001 {
						continue
					}
					l, end := span(j)
					if math.Abs(l-h) > diag*.006 || end < h+diag*.005 {
						continue
					}
					error := math.Abs(l-h) + math.Abs(wallEnd-h)
					if error < best {
						best = error
						chosen = j
						chosenStep = i
						chosenH = h
					}
				}
			}
			if chosen >= 0 {
				if stepID >= 0 && math.Abs(chosenH-stepHeight) > diag*.001 {
					continue
				}
				lower[k] = chosen
				stepID = chosenStep
				stepHeight = chosenH
			}
		}
		if stepID < 0 {
			continue
		}
		q := Cavity{CeilingPlane: c.Plane, StepPlane: stepID, UpperWalls: walls, LowerWalls: lower, CeilingCorners: c.Corners, UpperDepth: stepHeight - h0, Reason: "step projected; base support unverified"}
		common := map[int]int{}
		for _, w := range lower {
			for _, j := range reg[w].Neighbors {
				common[j]++
			}
		}
		base := -1
		bh := math.Inf(1)
		for i, count := range common {
			r := reg[i]
			if count != len(lower) || r.Surface != "plane" || r.Model == nil || math.Abs(dot(unit(r.Model.Axis), dir)) < .998 {
				continue
			}
			h := dot(r.Model.Origin, dir)
			if h > stepHeight+eps && h < bh {
				base = i
				bh = h
			}
		}
		if base < 0 {
			out = append(out, q)
			continue
		}
		q.BasePlane = base
		q.LowerDepth = bh - stepHeight
		step := plane(reg[stepID])
		bp := plane(reg[base])
		valid := true
		for j := range walls {
			k := (j + 1) % len(walls)
			a, ok := intersect3(step, plane(reg[walls[j]]), plane(reg[walls[k]]))
			b, ok2 := intersect3(step, plane(reg[lower[j]]), plane(reg[lower[k]]))
			z, ok3 := intersect3(bp, plane(reg[lower[j]]), plane(reg[lower[k]]))
			if !ok || !ok2 || !ok3 {
				valid = false
				break
			}
			q.UpperStepCorners = append(q.UpperStepCorners, a)
			q.LowerStepCorners = append(q.LowerStepCorners, b)
			q.BaseCorners = append(q.BaseCorners, z)
		}
		q.Valid = valid
		if valid {
			q.Reason = "inward walls project to an intermediate shelf and common base; replay/validation required"
		}
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CeilingPlane < out[j].CeilingPlane })
	return out
}

// A cavity's inward walls provide normal and projected extent priors
// for matching the host's opposite supports. Seek a common thickness
// across all sides rather than confusing localized trim extrusions with
// the host walls. The core top is the observed ceiling plane, not a
// guessed roof; roof reconstruction remains an independent operation.
func discoverEnclosures(cavities []Cavity, fillets []Fillet, reg map[int]Region, pts []V, fs []Tri, labels []int, diag float64) []Enclosure {
	normals := map[int]V{}
	faces := map[int][]int{}
	for i, f := range fs {
		r := labels[i]
		if r < 0 {
			continue
		}
		normals[r] = add(normals[r], cross(sub(pts[f[1]], pts[f[0]]), sub(pts[f[2]], pts[f[0]])))
		faces[r] = append(faces[r], i)
	}
	type cand struct {
		ids      []int
		d, score float64
	}
	var out []Enclosure
	for _, c := range cavities {
		if !c.Valid {
			continue
		}
		q := Enclosure{CeilingPlane: c.CeilingPlane, BasePlane: c.BasePlane, InnerWalls: c.UpperWalls, Reason: "insufficient opposed plane evidence"}
		all := make([][]cand, len(c.UpperWalls))
		k0 := len(c.UpperWalls)
		for k, i := range c.UpperWalls {
			inner := reg[i]
			n := unit(normals[i])
			p := plane(inner)
			u, v := basis(p.N)
			// Side face bounded by two successive projected corners on each tier.
			j := (k + k0 - 1) % k0
			poly := []V{c.CeilingCorners[j], c.CeilingCorners[k], c.UpperStepCorners[k], c.UpperStepCorners[j]}
			minU, maxU, minV, maxV := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
			for _, p := range poly {
				x, y := dot(p, u), dot(p, v)
				minU = math.Min(minU, x)
				maxU = math.Max(maxU, x)
				minV = math.Min(minV, y)
				maxV = math.Max(maxV, y)
			}
			for id, r := range reg {
				if id == i || r.Surface != "plane" || r.Model == nil || r.Area < diag*diag*.00005 {
					continue
				}
				if dot(n, unit(normals[id])) > -.98 || math.Abs(dot(p.N, unit(r.Model.Axis))) < .9998 {
					continue
				}
				d := -dot(n, sub(r.Model.Origin, inner.Model.Origin))
				if d < diag*.001 || d > diag*.08 {
					continue
				}
				score := 0.
				pad := diag * .005
				for _, j := range faces[id] {
					f := fs[j]
					a, b, c := pts[f[0]], pts[f[1]], pts[f[2]]
					m := mul(add(add(a, b), c), 1./3)
					x, y := dot(m, u), dot(m, v)
					if x >= minU-pad && x <= maxU+pad && y >= minV-pad && y <= maxV+pad {
						score += norm(cross(sub(b, a), sub(c, a))) / 2
					}
				}
				if score <= diag*diag*.0002 {
					continue
				}
				merge := -1
				for j, a := range all[k] {
					if math.Abs(a.d-d) < diag*.0001 {
						merge = j
						break
					}
				}
				if merge >= 0 {
					all[k][merge].ids = append(all[k][merge].ids, id)
					all[k][merge].score += score
				} else {
					all[k] = append(all[k], cand{[]int{id}, d, score})
				}
			}
		}
		// Optimize the shared-thickness hypothesis over every discovered mode.
		bestScore := -1.
		var selected []cand
		for _, l := range all {
			for _, seed := range l {
				var cur []cand
				score := 0.
				for _, l := range all {
					var pick cand
					for _, a := range l {
						if math.Abs(a.d-seed.d) > diag*.0015 {
							continue
						}
						if a.score > pick.score {
							pick = a
						}
					}
					if len(pick.ids) == 0 {
						break
					}
					cur = append(cur, pick)
					score += pick.score
				}
				if len(cur) == len(all) && score > bestScore {
					bestScore = score
					selected = cur
				}
			}
		}
		if len(selected) != len(all) {
			out = append(out, q)
			continue
		}
		pp := []Plane{}
		for _, a := range selected {
			sort.Ints(a.ids)
			q.OuterPlaneGroups = append(q.OuterPlaneGroups, a.ids)
			q.Thicknesses = append(q.Thicknesses, a.d)
			// Use the largest fitted fragment as the exact parent support.
			id := a.ids[0]
			for _, j := range a.ids {
				if reg[j].Area > reg[id].Area {
					id = j
				}
			}
			pp = append(pp, plane(reg[id]))
		}
		base, top := plane(reg[c.BasePlane]), plane(reg[c.CeilingPlane])
		valid := true
		for i, a := range pp {
			b := pp[(i+1)%len(pp)]
			x, ok := intersect3(base, a, b)
			y, ok2 := intersect3(top, a, b)
			if !ok || !ok2 {
				valid = false
				break
			}
			q.BaseCorners = append(q.BaseCorners, x)
			q.TopCorners = append(q.TopCorners, y)
		}
		for _, f := range fillets {
			if !f.Accepted {
				continue
			}
			for k, a := range q.OuterPlaneGroups {
				b := q.OuterPlaneGroups[(k+1)%len(q.OuterPlaneGroups)]
				in := func(g []int, i int) bool {
					for _, j := range g {
						if j == i {
							return true
						}
					}
					return false
				}
				if (in(a, f.Parents[0]) && in(b, f.Parents[1])) || (in(a, f.Parents[1]) && in(b, f.Parents[0])) {
					q.Rounds = append(q.Rounds, f)
				}
			}
		}
		q.Valid = valid
		if valid {
			q.Reason = "shared-thickness opposed supports and projected core corners; roof not yet reconstructed"
		}
		out = append(out, q)
	}
	return out
}

// Detect openings connected to a cap/base boundary (such as arched doors),
// not just nested loops. A repeated base support enclosing leg-cylinder-
// leg is evidence of a cut profile with a virtual closing base segment.
func discoverOpenCuts(cuts []Cut, reg map[int]Region, pts []V, fs []Tri, labels []int, diag float64) []OpenCut {
	inc := map[Edge][]int{}
	for i, f := range fs {
		r := labels[i]
		if r < 0 {
			continue
		}
		for k, a := range f {
			b := f[(k+1)%3]
			if a != b {
				e := edge(a, b)
				inc[e] = append(inc[e], r)
			}
		}
	}
	pair := map[[2]int]map[int]bool{}
	pairEdges := map[[2]int][]Edge{}
	for e, r := range inc {
		if len(r) != 2 || r[0] == r[1] {
			continue
		}
		a, b := r[0], r[1]
		if a > b {
			a, b = b, a
		}
		key := [2]int{a, b}
		pairEdges[key] = append(pairEdges[key], e)
		if pair[key] == nil {
			pair[key] = map[int]bool{}
		}
		pair[key][e[0]] = true
		pair[key][e[1]] = true
	}
	evidence := func(a, b int) []V {
		if a > b {
			a, b = b, a
		}
		var q []V
		for i := range pair[[2]int{a, b}] {
			q = append(q, pts[i])
		}
		return q
	}
	var out []OpenCut
	for _, c := range cuts {
		if !c.Accepted || c.Role != "outer" || len(c.Walls) < 5 {
			continue
		}
		chain := c.Walls
		p := plane(reg[c.Plane])
		n := len(chain)
		for j, base := range chain {
			if chain[(j+4)%n] != base || reg[base].Surface != "plane" || reg[base].Model == nil {
				continue
			}
			a, arc, b := chain[(j+1)%n], chain[(j+2)%n], chain[(j+3)%n]
			if reg[a].Surface != "plane" || reg[b].Surface != "plane" || reg[arc].Surface != "cylinder" || reg[a].Model == nil || reg[b].Model == nil || reg[arc].Model == nil {
				continue
			}
			PA, PB, B := plane(reg[a]), plane(reg[b]), plane(reg[base])
			s, ok := intersect3(p, PA, B)
			t, ok2 := intersect3(p, PB, B)
			if !ok || !ok2 {
				continue
			}
			ev := evidence(c.Plane, arc)
			if len(ev) < 3 {
				continue
			}
			first, last := ev[0], ev[0]
			for _, q := range ev {
				if math.Abs(dot(PA.N, q)-PA.D) < math.Abs(dot(PA.N, first)-PA.D) {
					first = q
				}
				if math.Abs(dot(PB.N, q)-PB.D) < math.Abs(dot(PB.N, last)-PB.D) {
					last = q
				}
			}
			ev = append([]V{first}, append(ev, last)...)
			ar, poly, valid := projectCylinderArc(p, PA, PB, reg[arc], ev)
			if !valid {
				continue
			}
			var errs []float64
			for _, q := range ev {
				best := math.Inf(1)
				for i, z := range poly[:len(poly)-1] {
					best = math.Min(best, pointSeg(q, z, poly[i+1]))
				}
				errs = append(errs, best)
			}
			// Source arc point set is not ordered: compare predicted samples
			// against its measured edge segments rather than a point-cloud proxy.
			key := [2]int{c.Plane, arc}
			if key[0] > key[1] {
				key[0], key[1] = key[1], key[0]
			}
			var rev []float64
			for _, q := range poly {
				best := math.Inf(1)
				for _, e := range pairEdges[key] {
					best = math.Min(best, pointSeg(q, pts[e[0]], pts[e[1]]))
				}

				rev = append(rev, best)
			}
			err, err2 := p95(errs), p95(rev)
			q := OpenCut{Plane: c.Plane, BasePlane: base, OppositePlane: -1, Legs: [2]int{a, b}, Arch: ar, BaseStart: s, BaseEnd: t, ArcP95: err, ArcReverseP95: err2, Reason: "projected opening; opposing face unverified"}
			if err > diag*.0001 || err2 > diag*.0001 {
				out = append(out, q)
				continue
			}
			common := map[int]int{}
			for _, w := range []int{a, b, arc} {
				for _, i := range reg[w].Neighbors {
					common[i]++
				}
			}
			best := math.Inf(1)
			for i, count := range common {
				r := reg[i]
				if i == c.Plane || i == base || count != 3 || r.Surface != "plane" || r.Model == nil || math.Abs(dot(p.N, plane(r).N)) < .998 {
					continue
				}
				dep := math.Abs(dot(p.N, sub(r.Model.Origin, reg[c.Plane].Model.Origin)))
				if dep < diag*.00001 || dep >= best {
					continue
				}
				dst := plane(r)
				x, ok := intersect3(dst, PA, B)
				y, ok2 := intersect3(dst, PB, B)
				if !ok || !ok2 {
					continue
				}
				best = dep
				q.OppositePlane = i
				q.Depth = dep
				q.OppositeBaseStart = x
				q.OppositeBaseEnd = y
				q.Valid = true
				q.Reason = "projected leg/cylinder/base intersections and opposing face validated"
			}
			out = append(out, q)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Plane < out[j].Plane })
	return out
}

// Recognize connected coaxial cylindrical steps and annular end planes.
// Recover a meridian profile by intersecting each cylinder with its
// neighboring planar supports. Missing full end caps at fused attachments
// are explicit hypotheses, not manufactured observed surfaces.
func discoverRevolutions(reg map[int]Region, pts []V, fs []Tri, labels []int, diag float64) []RevolvedProfile {
	type E2 struct{ a, b int }
	var ids []int
	for i, r := range reg {
		if r.Surface == "cylinder" && r.Model != nil && r.Model.Radius > 0 && r.Model.SweepDegrees > 350 {
			ids = append(ids, i)
		}
	}
	sort.Ints(ids)
	par := map[int]int{}
	for _, i := range ids {
		par[i] = i
	}
	var root func(int) int
	root = func(x int) int {
		if par[x] != x {
			par[x] = root(par[x])
		}
		return par[x]
	}
	for k, a := range ids {
		A := reg[a]
		u := unit(A.Model.Axis)
		for _, b := range ids[k+1:] {
			B := reg[b]
			if math.Abs(dot(u, unit(B.Model.Axis))) < .9998 || distLine(B.Model.Origin, A.Model.Origin, u) > math.Max(diag*.00006, .002*math.Max(A.Model.Radius, B.Model.Radius)) {
				continue
			}
			near := false
			for _, i := range A.Neighbors {
				if i == b {
					near = true
					break
				}
				r := reg[i]
				if r.Surface != "plane" || r.Model == nil {
					continue
				}
				for _, j := range B.Neighbors {
					if j == i {
						near = true
						break
					}
				}
			}
			if near {
				par[root(b)] = root(a)
			}
		}
	}
	groups := map[int][]int{}
	for _, i := range ids {
		groups[root(i)] = append(groups[root(i)], i)
	}
	rv := map[int][]int{}
	for i, f := range fs {
		rv[labels[i]] = append(rv[labels[i]], f[:]...)
	}
	var out []RevolvedProfile
	for _, g := range groups {
		if len(g) < 2 {
			continue
		}
		axis := unit(reg[g[0]].Model.Axis)
		origin := V{}
		for _, i := range g {
			origin = add(origin, mul(reg[i].Model.Origin, 1/float64(len(g))))
		}
		acc := V{}
		for _, i := range g {
			d := unit(reg[i].Model.Axis)
			acc = add(acc, mul(d, sign(dot(d, axis))))
		}
		axis = unit(acc)
		q := RevolvedProfile{CylinderRegions: g, Axis: axis, Origin: origin, Reason: "unclosed meridian support graph"}
		tol := diag * .0001
		var nodes [][2]float64
		var edges []E2
		vid := func(t, r float64) int {
			for i, p := range nodes {
				if math.Hypot(p[0]-t, p[1]-r) < tol {
					return i
				}
			}
			nodes = append(nodes, [2]float64{t, r})
			return len(nodes) - 1
		}
		caps := map[int][]int{}
		valid := true
		for _, i := range g {
			r := reg[i]
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, j := range rv[i] {
				t := dot(sub(pts[j], origin), axis)
				lo = math.Min(lo, t)
				hi = math.Max(hi, t)
			}
			endpoints := []float64{lo, hi}
			ns := []int{}
			for _, t := range endpoints {
				best := math.Inf(1)
				id := -1
				at := 0.
				for _, j := range r.Neighbors {
					p := reg[j]
					if p.Surface != "plane" || p.Model == nil {
						continue
					}
					a := plane(p)
					k := dot(a.N, axis)
					if math.Abs(k) < .995 {
						continue
					}
					u := (a.D - dot(a.N, origin)) / k
					err := math.Abs(u - t)
					if err < best && err < math.Max(diag*.0005, .03*(hi-lo)) {
						id = j
						best = err
						at = u
					}
				}
				if id < 0 {
					valid = false
					break
				}
				w := vid(at, r.Model.Radius)
				caps[id] = append(caps[id], w)
				ns = append(ns, w)
			}
			if len(ns) != 2 {
				valid = false
				break
			}
			edges = append(edges, E2{ns[0], ns[1]})
		}
		if !valid {
			out = append(out, q)
			continue
		}
		axisNodes := []int{}
		capids := []int{}
		for i := range caps {
			capids = append(capids, i)
		}
		sort.Ints(capids)
		q.PlaneRegions = capids
		usedRegions := map[int]bool{}
		for _, i := range g {
			usedRegions[i] = true
		}
		for _, i := range capids {
			usedRegions[i] = true
		}
		attaches := map[int]bool{}
		for i := range usedRegions {
			for _, j := range reg[i].Neighbors {
				if !usedRegions[j] {
					attaches[j] = true
				}
			}
		}
		for i := range attaches {
			q.AttachmentRegions = append(q.AttachmentRegions, i)
		}
		sort.Ints(q.AttachmentRegions)

		for _, i := range capids {
			e := caps[i]
			sort.Slice(e, func(a, b int) bool { return nodes[e[a]][1] < nodes[e[b]][1] })
			if len(e) == 1 {
				j := vid(nodes[e[0]][0], 0)
				edges = append(edges, E2{e[0], j})
				axisNodes = append(axisNodes, j)
				// A source end plane may be partly occluded by a fused attachment.
				// Preserve whether radial closure to axis is observed or inferred.
				minR := math.Inf(1)
				for _, k := range rv[i] {
					p := sub(pts[k], origin)
					minR = math.Min(minR, norm(sub(p, mul(axis, dot(p, axis)))))
				}
				if minR > tol*3 {
					q.InferredAxisCaps = append(q.InferredAxisCaps, i)
				}
			} else if len(e) == 2 {
				edges = append(edges, E2{e[0], e[1]})
			} else {
				valid = false
			}
		}
		if len(axisNodes) == 2 {
			edges = append(edges, E2{axisNodes[0], axisNodes[1]})
		} else if len(axisNodes) != 0 {
			valid = false
		}
		adj := map[int][]int{}
		for _, e := range edges {
			if e.a == e.b {
				continue
			}
			adj[e.a] = append(adj[e.a], e.b)
			adj[e.b] = append(adj[e.b], e.a)
		}
		for _, v := range adj {
			if len(v) != 2 {
				valid = false
			}
		}
		if !valid || len(adj) < 4 {
			out = append(out, q)
			continue
		}
		start := 0
		for i := range adj {
			if i < start {
				start = i
			}
		}
		last := -1
		cur := start
		seen := map[int]bool{}
		for !seen[cur] {
			seen[cur] = true
			q.Profile = append(q.Profile, nodes[cur])
			v := adj[cur]
			if len(v) != 2 {
				valid = false
				break
			}
			next := v[0]
			if next == last {
				next = v[1]
			}
			last, cur = cur, next
		}
		q.Valid = valid && cur == start && len(seen) == len(adj)
		if q.Valid {
			q.Reason = "closed meridian from coaxial cylinders and projected planar ends; attachment closure flagged separately"
		}
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CylinderRegions[0] < out[j].CylinderRegions[0] })
	return out
}

// A narrow proud planar contour adjacent to a host support is an
// extrusion hypothesis. Project its contour onto the host plane, choose
// sweep direction from recovered curved-parent axes, and retain its hole.
func discoverTrims(cuts []Cut, enclosures []Enclosure, reg map[int]Region, pts []V, fs []Tri, labels []int, diag float64) []Trim {
	normals := map[int]V{}
	for i, f := range fs {
		r := labels[i]
		if r < 0 {
			continue
		}
		normals[r] = add(normals[r], cross(sub(pts[f[1]], pts[f[0]]), sub(pts[f[2]], pts[f[0]])))
	}
	var out []Trim
	for _, e := range enclosures {
		if !e.Valid {
			continue
		}
		for _, p := range cuts {
			if !p.Accepted || p.Role != "outer" {
				continue
			}
			r := reg[p.Plane]
			n := unit(normals[p.Plane])
			best := math.Inf(1)
			var candidate Trim
			for k, g := range e.OuterPlaneGroups {
				for _, i := range g {
					if i == p.Plane {
						continue
					}
					h := reg[i]
					nh := unit(normals[i])
					if dot(n, nh) < .998 {
						continue
					}
					off := dot(nh, sub(r.Model.Origin, h.Model.Origin))
					if off < diag*.0002 || off > e.Thicknesses[k]*.55 || off >= best {
						continue
					}
					// The profile boundary or one adjacent side face must touch the
					// host (allow a thin classifier fragment between supports).
					connected := false
					for _, j := range r.Neighbors {
						if j == i {
							connected = true
						}
						for _, a := range reg[j].Neighbors {
							if a == i {
								connected = true
							}
						}
					}
					if !connected {
						continue
					}
					d := mul(nh, -1)
					if p.CylinderRadius > 0 {
						d = unit(p.CylinderAxis)
					} else if len(p.Rounds) > 0 {
						sum := V{}
						for _, r := range p.Rounds {
							a := unit(r.Axis)
							a = mul(a, sign(dot(a, d)))
							if math.Abs(dot(a, d)) > .9 {
								sum = add(sum, a)
							}
						}
						if norm(sum) > .5 {
							d = unit(sum)
						}
					}
					if dot(d, nh) > 0 {
						d = mul(d, -1)
					}
					vec := mul(d, off/math.Max(.1, -dot(d, nh)))
					best = off
					candidate = Trim{Plane: p.Plane, HostPlane: i, Offset: off, Extrusion: vec, OuterProfile: p, Valid: true, Reason: "proud profile projected to parallel host support"}
					for j, q := range cuts {
						if q.Plane == p.Plane && q.Role == "aperture" && q.Accepted {
							opening := cuts[j]
							candidate.Opening = &opening
							break
						}
					}
				}
			}
			if !math.IsInf(best, 1) {
				out = append(out, candidate)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Plane < out[j].Plane })
	return out
}

// Opposite open arches supply a correspondence hypothesis. A missing
// fragmented surround may be mirrored only if its support plane, area,
// opening radius and extrusion depth agree. Native source validation is
// still required; mirror provenance remains explicit.
func mirrorTrimCandidates(trims []Trim, opens []OpenCut, enclosures []Enclosure, reg map[int]Region, diag float64) []Trim {
	have := map[int]bool{}
	for _, t := range trims {
		have[t.Plane] = true
	}
	original := append([]Trim{}, trims...)
	for _, t := range original {
		for _, a := range opens {
			if !a.Valid || a.OppositePlane != t.Plane {
				continue
			}
			for _, b := range opens {
				if !b.Valid || b.OppositePlane == a.OppositePlane || have[b.OppositePlane] {
					continue
				}
				if math.Abs(a.Arch.Radius-b.Arch.Radius) > diag*.00015 || math.Abs(a.Depth-b.Depth) > diag*.00015 {
					continue
				}
				r, s := reg[t.Plane], reg[b.OppositePlane]
				n := unit(r.Model.Axis)
				m := unit(s.Model.Axis)
				if dot(n, m) > -.9 || math.Abs(r.Area-s.Area) > r.Area*.04 {
					continue
				}
				sym := unit(sub(n, m))
				den := 2 * dot(m, sym)
				if math.Abs(den) < 1e-8 {
					continue
				}
				offset := (dot(m, s.Model.Origin) - dot(m, r.Model.Origin) + 2*dot(sym, r.Model.Origin)*dot(m, sym)) / den
				reflect := func(p V) V { return sub(p, mul(sym, 2*(dot(p, sym)-offset))) }
				rv := func(p V) V { return sub(p, mul(sym, 2*dot(p, sym))) }
				if math.Abs(dot(m, sub(reflect(r.Model.Origin), s.Model.Origin))) > diag*.00008 {
					continue
				}
				host := -1
				best := math.Inf(1)
				for _, e := range enclosures {
					if !e.Valid {
						continue
					}
					for k, i := range e.InnerWalls {
						if i != b.Plane {
							continue
						}
						for _, j := range e.OuterPlaneGroups[k] {
							h := reg[j]
							d := math.Abs(dot(m, sub(s.Model.Origin, h.Model.Origin)))
							if math.Abs(d-t.Offset) < diag*.00015 && d < best {
								best = d
								host = j
							}
						}
					}
				}
				if host < 0 {
					continue
				}
				z := t
				id := t.Plane
				z.Plane = b.OppositePlane
				z.HostPlane = host
				z.MirroredFrom = &id
				z.MirrorNormal = sym
				z.MirrorOffset = offset
				z.Extrusion = rv(t.Extrusion)
				z.Offset = best
				z.Reason = "opposed arch/plane/area verified; mirrored profile requires native boundary validation"
				z.OuterProfile = t.OuterProfile
				z.OuterProfile.Plane = z.Plane
				z.OuterProfile.PlaneNormal = rv(t.OuterProfile.PlaneNormal)
				z.OuterProfile.PlaneOffset = dot(z.OuterProfile.PlaneNormal, s.Model.Origin)
				z.OuterProfile.Corners = append([]V{}, t.OuterProfile.Corners...)
				for i, q := range z.OuterProfile.Corners {
					z.OuterProfile.Corners[i] = reflect(q)
				}
				z.OuterProfile.Rounds = append([]RoundProfile{}, t.OuterProfile.Rounds...)
				for i, r := range z.OuterProfile.Rounds {
					r.Center = reflect(r.Center)
					r.Start = reflect(r.Start)
					r.End = reflect(r.End)
					r.Axis = rv(r.Axis)
					r.SweepRadians = -r.SweepRadians
					z.OuterProfile.Rounds[i] = r
				}
				have[z.Plane] = true
				trims = append(trims, z)
			}
		}
	}
	sort.Slice(trims, func(i, j int) bool { return trims[i].Plane < trims[j].Plane })
	return trims
}

// Recover a rounded overhanging plate by extending the large top face
// and its four rolled side supports. The lower plane can be missing from
// segmentation: forecast it from the lower parallel rolling centers,
// then independently refine from actual coplanar downward triangles.
func discoverRoofPlates(enclosures []Enclosure, fillets []Fillet, reg map[int]Region, pts []V, fs []Tri, labels []int, diag float64) []RoofPlate {
	normals := map[int]V{}
	for i, f := range fs {
		r := labels[i]
		if r >= 0 {
			normals[r] = add(normals[r], cross(sub(pts[f[1]], pts[f[0]]), sub(pts[f[2]], pts[f[0]])))
		}
	}
	var out []RoofPlate
	for _, e := range enclosures {
		if !e.Valid {
			continue
		}
		up := mul(unit(normals[e.CeilingPlane]), -1)
		c0 := reg[e.CeilingPlane].Model.Origin
		bestArea := 0.
		topId := -1
		var sideIDs []int
		var rr []float64
		for id, r := range reg {
			if r.Surface != "plane" || r.Model == nil || r.Area < reg[e.CeilingPlane].Area*.7 {
				continue
			}
			n := unit(normals[id])
			if dot(n, up) < .85 || dot(sub(r.Model.Origin, c0), up) < diag*.002 || dot(sub(r.Model.Origin, c0), up) > diag*.12 {
				continue
			}
			sides := map[int]float64{}
			for _, f := range fillets {
				if !f.Accepted {
					continue
				}
				j := -1
				if f.Parents[0] == id {
					j = f.Parents[1]
				}
				if f.Parents[1] == id {
					j = f.Parents[0]
				}
				if j >= 0 && math.Abs(dot(plane(reg[j]).N, n)) < .3 {
					sides[j] = f.Radius
				}
			}
			if len(sides) != 4 || r.Area <= bestArea {
				continue
			}
			bestArea = r.Area
			topId = id
			sideIDs = nil
			rr = nil
			for j, v := range sides {
				sideIDs = append(sideIDs, j)
				rr = append(rr, v)
			}
		}
		if topId < 0 {
			continue
		}
		top := reg[topId]
		n := unit(normals[topId])
		td := dot(n, top.Model.Origin)
		u, v := basis(n)
		sort.Slice(sideIDs, func(i, j int) bool {
			a, b := unit(normals[sideIDs[i]]), unit(normals[sideIDs[j]])
			return math.Atan2(dot(a, v), dot(a, u)) < math.Atan2(dot(b, v), dot(b, u))
		})
		q := RoofPlate{CeilingPlane: e.CeilingPlane, TopPlane: topId, SideWalls: sideIDs, TopNormal: n, TopOffset: td, EdgeRadius: median(rr), Reason: "underside support unresolved"}
		R := q.EdgeRadius
		var bottomVotes []float64
		// Lower edge rounds have a center below the upper surface by plate
		// thickness minus radius. Search by side support and geometric
		// tangency, not by the classifier's possibly fragmented neighbor IDs.
		for _, r := range reg {
			if r.Surface != "cylinder" || r.Model == nil || math.Abs(r.Model.Radius-R) > .12*R || math.Abs(dot(unit(r.Model.Axis), n)) > .05 || r.Model.Span < diag*.03 {
				continue
			}
			center := dot(n, r.Model.Origin)
			if td-center < R*2 || td-center > diag*.1 {
				continue
			}
			near := false
			for _, id := range sideIDs {
				p := plane(reg[id])
				if math.Abs(math.Abs(dot(p.N, r.Model.Origin)-p.D)-r.Model.Radius) < math.Max(diag*.0005, R*.1) {
					near = true
					break
				}
			}
			if near {
				bottomVotes = append(bottomVotes, center-r.Model.Radius)
				q.BottomRadiusEvidence = append(q.BottomRadiusEvidence, r.ID)
			}
		}
		if len(bottomVotes) < 2 {
			out = append(out, q)
			continue
		}
		bd := median(bottomVotes)
		var bottomSamples []float64
		// orthogonal plane extent from the recovered virtual top corners.
		sides := []Plane{}
		for _, i := range sideIDs {
			sides = append(sides, plane(reg[i]))
		}
		minU, maxU, minV, maxV := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
		valid := true
		for i, a := range sides {
			p, ok := intersect3(Plane{n, td}, a, sides[(i+1)%4])
			if !ok {
				valid = false
				break
			}
			q.TopCorners = append(q.TopCorners, p)
			x, y := dot(p, u), dot(p, v)
			minU = math.Min(minU, x)
			maxU = math.Max(maxU, x)
			minV = math.Min(minV, y)
			maxV = math.Max(maxV, y)
		}
		if !valid {
			out = append(out, q)
			continue
		}
		for i, f := range fs {
			if labels[i] < 0 {
				continue
			}
			a, b, c := pts[f[0]], pts[f[1]], pts[f[2]]
			N := unit(cross(sub(b, a), sub(c, a)))
			if dot(N, n) > -.999 {
				continue
			}
			p := mul(add(add(a, b), c), 1./3)
			x, y := dot(p, u), dot(p, v)
			if x < minU || x > maxU || y < minV || y > maxV || math.Abs(dot(p, n)-bd) > diag*.001 {
				continue
			}
			bottomSamples = append(bottomSamples, dot(a, n), dot(b, n), dot(c, n))
		}
		if len(bottomSamples) > 20 {
			bd = median(bottomSamples)
		}
		q.BottomOffset = bd
		q.Thickness = td - bd
		q.BottomSampleCount = len(bottomSamples)
		for i, a := range sides {
			z, ok := intersect3(Plane{n, bd}, a, sides[(i+1)%4])
			if !ok {
				valid = false
				break
			}
			q.BottomCorners = append(q.BottomCorners, z)
		}
		// Corner rounds run parallel to the plate normal. Their centers match
		// the two side-plane offsets when the intervening top/bottom blends
		// have fragmented their classification.
		var votes []float64
		for _, r := range reg {
			if r.Surface != "cylinder" || r.Model == nil || r.Model.Radius < R*1.5 || math.Abs(dot(unit(r.Model.Axis), n)) < .995 {
				continue
			}
			h := dot(r.Model.Origin, n)
			if h < bd-diag*.001 || h > td+diag*.001 {
				continue
			}
			for i, a := range sides {
				b := sides[(i+1)%4]
				x := math.Abs(dot(a.N, r.Model.Origin) - a.D)
				y := math.Abs(dot(b.N, r.Model.Origin) - b.D)
				if math.Max(math.Abs(x-r.Model.Radius), math.Abs(y-r.Model.Radius)) < diag*.0006 {
					votes = append(votes, r.Model.Radius)
					q.CornerEvidence = append(q.CornerEvidence, r.ID)
					break
				}
			}
		}
		if len(votes) < 2 {
			q.Reason = "side corner radius unresolved"
			out = append(out, q)
			continue
		}
		q.CornerRadius = median(votes)
		// Extend the cabin wall supports to the actual roof underside rather
		// than forcing them to end at the interior ceiling plane.
		hplanes := []Plane{}
		for _, g := range e.OuterPlaneGroups {
			id := g[0]
			for _, j := range g {
				if reg[j].Area > reg[id].Area {
					id = j
				}
			}
			hplanes = append(hplanes, plane(reg[id]))
		}
		for i, p := range hplanes {
			z, ok := intersect3(Plane{n, bd}, p, hplanes[(i+1)%len(hplanes)])
			if !ok {
				valid = false
				break
			}
			q.HostTopCorners = append(q.HostTopCorners, z)
		}
		q.Valid = valid
		if valid {
			q.Reason = "four projected side planes, recovered underside plane and independent rim/corner radii; native replay required"
		}
		out = append(out, q)
	}
	return out
}

type P2 [2]float64

func a2(a, b P2) P2                    { return P2{a[0] + b[0], a[1] + b[1]} }
func s2(a, b P2) P2                    { return P2{a[0] - b[0], a[1] - b[1]} }
func m2(a P2, k float64) P2            { return P2{a[0] * k, a[1] * k} }
func d2(a, b P2) float64               { return a[0]*b[0] + a[1]*b[1] }
func n2(a P2) float64                  { return math.Hypot(a[0], a[1]) }
func u2(a P2) P2                       { return m2(a, 1/math.Max(n2(a), 1e-18)) }
func c2(a, b P2) float64               { return a[0]*b[1] - a[1]*b[0] }
func nearLine(p, a, b P2) P2           { d := u2(s2(b, a)); return a2(a, m2(d, d2(s2(p, a), d))) }
func nearCircle(p, c P2, r float64) P2 { return a2(c, m2(u2(s2(p, c)), r)) }

// Solve geometric intersections of meridian line/circle supports. The
// observed segment endpoint only chooses the appropriate root.
func joinMeridian(a, b MeridianSegment) (P2, float64) {
	ref := m2(a2(a.End, b.Start), .5)
	var cand []P2
	if a.Kind == "line" && b.Kind == "line" {
		u, v := s2(a.End, a.Start), s2(b.End, b.Start)
		d := c2(u, v)
		if math.Abs(d) > 1e-12 {
			cand = append(cand, a2(a.Start, m2(u, c2(s2(b.Start, a.Start), v)/d)))
		}
	} else if a.Kind == "arc" && b.Kind == "arc" {
		d := n2(s2(b.Center, a.Center))
		u := u2(s2(b.Center, a.Center))
		x := (a.Radius*a.Radius - b.Radius*b.Radius + d*d) / (2 * math.Max(d, 1e-18))
		h2 := a.Radius*a.Radius - x*x
		if h2 >= 0 {
			c := a2(a.Center, m2(u, x))
			v := P2{-u[1], u[0]}
			h := math.Sqrt(h2)
			cand = append(cand, a2(c, m2(v, h)), a2(c, m2(v, -h)))
		}
	} else {
		line, circle := a, b
		if line.Kind != "line" {
			line, circle = b, a
		}
		u := u2(s2(line.End, line.Start))
		p := nearLine(circle.Center, line.Start, line.End)
		h2 := circle.Radius*circle.Radius - n2(s2(p, circle.Center))*n2(s2(p, circle.Center))
		if h2 >= 0 {
			h := math.Sqrt(h2)
			cand = append(cand, a2(p, m2(u, h)), a2(p, m2(u, -h)))
		}
	}
	// Quantized source fits may miss exact tangent equality by microns.
	// Choose minimum displacement compromise if no real intersection exists.
	if len(cand) == 0 {
		pa, pb := ref, ref
		if a.Kind == "line" {
			pa = nearLine(ref, a.Start, a.End)
		} else {
			pa = nearCircle(ref, a.Center, a.Radius)
		}
		if b.Kind == "line" {
			pb = nearLine(pa, b.Start, b.End)
		} else {
			pb = nearCircle(pa, b.Center, b.Radius)
		}
		cand = append(cand, m2(a2(pa, pb), .5))
	}
	best := cand[0]
	for _, q := range cand {
		if n2(s2(q, ref)) < n2(s2(best, ref)) {
			best = q
		}
	}
	return best, math.Max(n2(s2(best, a.End)), n2(s2(best, b.Start)))
}
func arcMid(s MeridianSegment) P2 {
	a, b := u2(s2(s.Start, s.Center)), u2(s2(s.End, s.Center))
	m := u2(a2(a, b))
	if d2(m, s2(s.Mid, s.Center)) < 0 {
		m = m2(m, -1)
	}
	return a2(s.Center, m2(m, s.Radius))
}
func fromAttachment(reg map[int]Region, group []int, center, axis V, diag float64) V {
	best, owner := 0.0, -1
	direction := axis
	for _, id := range group {
		r := reg[id]
		if r.Surface != "cone" {
			continue
		}
		for _, j := range r.Neighbors {
			a := reg[j]
			if a.Surface != "plane" || a.Model == nil {
				continue
			}
			p := plane(a)
			d := dot(p.N, axis)
			if math.Abs(d) < .85 {
				continue
			}
			t := (p.D - dot(p.N, center)) / d
			if math.Abs(t) < diag*1e-7 || a.Area <= 0 {
				continue
			}
			if a.Area > best || a.Area == best && j < owner {
				direction = mul(axis, -sign(t))
				best, owner = a.Area, j
			}
		}
	}
	return direction
}

func discoverAxialStacks(reg map[int]Region, pts []V, fs []Tri, labels []int, diag float64) []AxialStack {
	var ids []int
	for i, r := range reg {
		if r.Model != nil && r.Model.SweepDegrees > 350 && (r.Surface == "cylinder" || r.Surface == "cone" || r.Surface == "torus") {
			ids = append(ids, i)
		}
	}
	sort.Ints(ids)
	par := map[int]int{}
	for _, i := range ids {
		par[i] = i
	}
	var root func(int) int
	root = func(i int) int {
		if par[i] != i {
			par[i] = root(par[i])
		}
		return par[i]
	}
	for k, i := range ids {
		a := reg[i]
		u := unit(a.Model.Axis)
		for _, j := range ids[k+1:] {
			b := reg[j]
			if math.Abs(dot(u, unit(b.Model.Axis))) < .9998 || distLine(b.Model.Origin, a.Model.Origin, u) > diag*.00012 {
				continue
			}
			near := false
			for _, h := range a.Neighbors {
				if h == j {
					near = true
				}
				if reg[h].Surface == "plane" {
					for _, l := range b.Neighbors {
						if l == h {
							near = true
						}
					}
				}
			}
			if near {
				par[root(j)] = root(i)
			}
		}
	}
	groups := map[int][]int{}
	for _, i := range ids {
		groups[root(i)] = append(groups[root(i)], i)
	}
	rv := map[int][]int{}
	for i, f := range fs {
		rv[labels[i]] = append(rv[labels[i]], f[:]...)
	}
	var out []AxialStack
	for _, g := range groups {
		cone, torus := false, false
		for _, i := range g {
			cone = cone || reg[i].Surface == "cone"
			torus = torus || reg[i].Surface == "torus"
		}
		if !cone || !torus {
			continue
		}
		axis := unit(reg[g[0]].Model.Axis)
		origin := V{}
		for _, i := range g {
			origin = add(origin, mul(reg[i].Model.Origin, 1/float64(len(g))))
		}
		acc := V{}
		for _, i := range g {
			a := unit(reg[i].Model.Axis)
			acc = add(acc, mul(a, sign(dot(a, axis))))
		}
		axis = unit(acc)
		// A cylinder/torus/cone fit fixes an axis line, not its sign.
		// Orient the meridian away from the strongest incident support
		// plane. This also works when the fitted cone axis is reversed.
		axis = fromAttachment(reg, g, origin, axis, diag)
		q := AxialStack{Regions: g, Origin: origin, Axis: axis, BoreRegion: -1, Reason: "projected meridian unresolved"}
		var seg []MeridianSegment
		for _, i := range g {
			r := reg[i]
			m := r.Model
			t0 := dot(sub(m.Origin, origin), axis)
			lo, hi := math.Inf(1), math.Inf(-1)
			var points []P2
			for _, j := range rv[i] {
				p := sub(pts[j], origin)
				t := dot(p, axis)
				rad := norm(sub(p, mul(axis, t)))
				lo = math.Min(lo, t)
				hi = math.Max(hi, t)
				points = append(points, P2{t, rad})
			}
			if len(points) < 4 {
				continue
			}
			if r.Feature == "bore" && r.Surface == "cylinder" {
				q.BoreRegion = i
				q.BoreRadius = m.Radius
				q.BoreMin = lo
				q.BoreMax = hi
				// project axial cut to actual cap planes.
				for _, j := range r.Neighbors {
					p := reg[j]
					if p.Surface != "plane" || p.Model == nil {
						continue
					}
					a := plane(p)
					k := dot(a.N, axis)
					if math.Abs(k) < .99 {
						continue
					}
					t := (a.D - dot(a.N, origin)) / k
					if math.Abs(t-lo) < diag*.001 {
						q.BoreMin = t
					}
					if math.Abs(t-hi) < diag*.001 {
						q.BoreMax = t
					}
				}
				continue
			}
			if r.Surface == "torus" {
				C := P2{t0, m.MajorRadius}
				a, b := points[0], points[0]
				for _, p := range points {
					if p[0] < a[0] {
						a = p
					}
					if p[0] > b[0] {
						b = p
					}
				}
				A, B := nearCircle(a, C, m.Radius), nearCircle(b, C, m.Radius)
				mid := points[0]
				want := (lo + hi) / 2
				for _, p := range points {
					if math.Abs(p[0]-want) < math.Abs(mid[0]-want) {
						mid = p
					}
				}
				seg = append(seg, MeridianSegment{Region: i, Kind: "arc", Start: A, End: B, Center: C, Radius: m.Radius, Mid: nearCircle(mid, C, m.Radius)})
			} else {
				slope := 0.
				if r.Surface == "cone" {
					slope = m.Slope * sign(dot(unit(m.Axis), axis))
				}
				rad := func(t float64) float64 { return m.Radius + slope*(t-t0) }
				seg = append(seg, MeridianSegment{Region: i, Kind: "line", Start: P2{lo, rad(lo)}, End: P2{hi, rad(hi)}})
			}
		}
		sort.Slice(seg, func(i, j int) bool { return (seg[i].Start[0] + seg[i].End[0]) < (seg[j].Start[0] + seg[j].End[0]) })
		if len(seg) < 3 || seg[0].Kind != "line" || q.BoreRegion < 0 {
			out = append(out, q)
			continue
		}
		valid := true
		for i := 0; i < len(seg)-1; i++ {
			p, gap := joinMeridian(seg[i], seg[i+1])
			q.MaxJoinGap = math.Max(q.MaxJoinGap, gap)
			if gap > diag*.003 {
				valid = false
			}
			seg[i].End = p
			seg[i+1].Start = p
		}
		for i := range seg {
			if seg[i].Kind == "arc" {
				seg[i].Mid = arcMid(seg[i])
			}
		}
		// Cone base intersects an oblique host. The additive blank intentionally
		// extends below the lowest observed intersection; roof union trims it.
		first := &seg[0]
		for _, j := range reg[first.Region].Neighbors {
			r := reg[j]
			if r.Surface == "plane" && r.Model != nil && math.Abs(dot(plane(r).N, axis)) > .85 {
				id := j
				q.AttachmentPlane = &id
				break
			}
		}
		q.Base = math.Min(first.Start[0], q.BoreMin-diag*.001)
		direction := s2(first.End, first.Start)
		first.Start[1] += (q.Base - first.Start[0]) * direction[1] / direction[0]
		first.Start[0] = q.Base
		q.Top = seg[len(seg)-1].End[0]
		q.Segments = seg
		q.Valid = valid
		if valid {
			q.Reason = "coaxial meridian line/circle intersections; outer blank attachment extension and blind bore separate"
		}
		out = append(out, q)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Regions[0] < out[j].Regions[0] })
	return out
}
func RunCLI() {
	if len(os.Args) != 4 {
		panic("usage: operationdiscover input.stl classifier.json[.gz] output.json")
	}
	t := time.Now()
	pts, fs, e := parseSTL(os.Args[1])
	if e != nil {
		panic(e)
	}
	D, e := readReport(os.Args[2])
	if e != nil {
		panic(e)
	}
	if len(D.FaceRegion) != len(fs) {
		panic("classifier face index mismatch")
	}
	out := Discover(pts, fs, D)
	out.ElapsedMS = float64(time.Since(t).Microseconds()) / 1e3
	f, e := os.Create(os.Args[3])
	if e != nil {
		panic(e)
	}
	defer f.Close()
	en := json.NewEncoder(f)
	en.SetIndent("", "  ")
	if e = en.Encode(out); e != nil {
		panic(e)
	}
	fmt.Println(out.Summary, "elapsed ms", out.ElapsedMS)
}

// Discover recovers sharp parents and operation proposals without file handoffs.
func Discover(pts []V, fs []Tri, D Report) Result {
	reg := map[int]Region{}
	for _, r := range D.Regions {
		reg[r.ID] = r
	}
	lo, hi := pts[0], pts[0]
	for _, p := range pts {
		for j := 0; j < 3; j++ {
			lo[j] = math.Min(lo[j], p[j])
			hi[j] = math.Max(hi[j], p[j])
		}
	}
	diag := norm(sub(hi, lo))
	fillets := selectFillets(reg, pts, fs, D.FaceRegion, diag)
	out := Result{Triangles: len(fs), Regions: len(reg), Diagonal: diag, Fillets: fillets, Cuts: discoverCuts(reg, pts, fs, D.FaceRegion, diag, fillets), Summary: map[string]int{}}
	out.Sockets = discoverSockets(reg, pts, fs, D.FaceRegion, diag)
	for _, q := range out.Sockets {
		out.Summary["socket_candidates"]++
		if q.Valid {
			out.Summary["socket_projected"]++
		}
	}
	out.Reliefs = discoverReliefs(reg, pts, fs, D.FaceRegion, diag)
	for _, r := range out.Reliefs {
		out.Summary["shallow_"+r.Kind]++
	}
	out.Raised = discoverRaised(out.Cuts, fillets, reg, pts, fs, D.FaceRegion, diag)
	out.Cavities = discoverCavities(out.Cuts, reg, pts, fs, D.FaceRegion, diag)
	out.Enclosures = discoverEnclosures(out.Cavities, fillets, reg, pts, fs, D.FaceRegion, diag)
	out.OpenCuts = discoverOpenCuts(out.Cuts, reg, pts, fs, D.FaceRegion, diag)
	out.Revolved = discoverRevolutions(reg, pts, fs, D.FaceRegion, diag)
	out.AxialStacks = discoverAxialStacks(reg, pts, fs, D.FaceRegion, diag)
	for _, x := range out.AxialStacks {
		out.Summary["axial_stack_candidates"]++
		if x.Valid {
			out.Summary["axial_stack_projected"]++
		}
	}
	out.Trims = discoverTrims(out.Cuts, out.Enclosures, reg, pts, fs, D.FaceRegion, diag)
	out.Trims = mirrorTrimCandidates(out.Trims, out.OpenCuts, out.Enclosures, reg, diag)
	out.RoofPlates = discoverRoofPlates(out.Enclosures, fillets, reg, pts, fs, D.FaceRegion, diag)
	out.RoofPlates = discoverRoofJunctions(out.RoofPlates, out.Enclosures, reg, diag)
	for _, r := range out.RoofPlates {
		if r.JunctionRadius > 0 {
			out.Summary["roof_junction_projected"]++
		}
	}
	for _, x := range out.RoofPlates {
		out.Summary["roof_plate_candidates"]++
		if x.Valid {
			out.Summary["roof_plate_projected"]++
		}
	}
	for _, x := range out.Trims {
		if x.Valid {
			out.Summary["trim_projected"]++
		}
	}
	for _, r := range out.Revolved {
		out.Summary["revolution_candidates"]++
		if r.Valid {
			out.Summary["revolution_projected"]++
		}
	}
	for _, c := range out.OpenCuts {
		out.Summary["open_cut_candidates"]++
		if c.Valid {
			out.Summary["open_cut_projected"]++
		}
	}
	for _, e := range out.Enclosures {
		out.Summary["enclosure_candidates"]++
		if e.Valid {
			out.Summary["enclosure_projected"]++
		}
	}
	for _, c := range out.Cavities {
		out.Summary["cavity_candidates"]++
		if c.Valid {
			out.Summary["cavity_projected"]++
		}
	}
	for _, p := range out.Raised {
		out.Summary["raised_candidates"]++
		if p.Valid {
			out.Summary["raised_projected"]++
		}
	}
	for _, r := range out.Fillets {
		out.Summary["fillet_candidates"]++
		if r.Accepted {
			out.Summary["fillet_accepted"]++
			if r.ProjectedAcrossGap {
				out.Summary["fillet_projected_across_gap"]++
			}
		}
	}
	for _, r := range out.Cuts {
		if r.Role == "outer" {
			out.Summary["outer_profiles"]++
		} else {
			out.Summary["apertures"]++
		}
		if r.Accepted {
			out.Summary[r.Kind]++
		}
	}
	return out
}
