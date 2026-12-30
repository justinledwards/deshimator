// Independent qualification QA for a written output STL against a source STL.
//
// The program recomputes all checks from the two files passed on the command
// line. It shares the repository's general STL loader/topology/source
// diagnostic primitives with the archived evaluator, but recomputes triangle
// topology, crossings/contact, dimensions, signed volume and bidirectional
// sampled distances in this separate process. It never reads a pack report.
package main

import (
	"crypto/sha256"
	"deshimator/solver"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"sort"
)

type V [3]float64

func sub(a, b V) V            { return V{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func add(a, b V) V            { return V{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func mul(a V, s float64) V    { return V{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b V) float64      { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b V) V          { return V{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]} }
func vlen(a V) float64        { return math.Sqrt(dot(a, a)) }
func vmin(a, b V) V           { return V{math.Min(a[0], b[0]), math.Min(a[1], b[1]), math.Min(a[2], b[2])} }
func vmax(a, b V) V           { return V{math.Max(a[0], b[0]), math.Max(a[1], b[1]), math.Max(a[2], b[2])} }

type Stats struct {
	N          int     `json:"n"`
	Mean       float64 `json:"mean"`
	Median     float64 `json:"median"`
	P95        float64 `json:"p95"`
	P99        float64 `json:"p99"`
	Max        float64 `json:"max"`
	MeanNorm   float64 `json:"meanNormBBoxDiag"`
	MedianNorm float64 `json:"medianNormBBoxDiag"`
	P95Norm    float64 `json:"p95NormBBoxDiag"`
	P99Norm    float64 `json:"p99NormBBoxDiag"`
	MaxNorm    float64 `json:"maxNormBBoxDiag"`
	P95OverGoal float64 `json:"p95OverGoal,omitempty"`
}

func makeStats(a []float64, bboxDiag, goal float64) Stats {
	if len(a) == 0 {
		return Stats{}
	}
	b := append([]float64(nil), a...)
	sort.Float64s(b)
	at := func(q float64) float64 {
		i := int(q * float64(len(b)-1))
		if i < 0 {
			i = 0
		}
		if i >= len(b) {
			i = len(b) - 1
		}
		return b[i]
	}
	sum := 0.0
	for _, v := range b {
		sum += v
	}
	s := Stats{N: len(b), Mean: sum / float64(len(b)), Median: at(.5), P95: at(.95), P99: at(.99), Max: b[len(b)-1]}
	if bboxDiag > 0 {
		s.MeanNorm, s.MedianNorm, s.P95Norm, s.P99Norm, s.MaxNorm =
			s.Mean/bboxDiag, s.Median/bboxDiag, s.P95/bboxDiag, s.P99/bboxDiag, s.Max/bboxDiag
	}
	if goal > 0 {
		s.P95OverGoal = s.P95 / goal
	}
	return s
}

// --- independent BVH point-to-triangle distance ---

type qtri struct {
	a, b, c V
	lo, hi  V
	center  V
}

type qnode struct {
	lo, hi   V
	left     *qnode
	right    *qnode
	ids      []int
}

type qtree struct {
	t    []qtri
	root *qnode
}

func newQTree(pos []float64, idx []int) *qtree {
	t := &qtree{t: make([]qtri, len(idx)/3)}
	for i := range t.t {
		p0 := V{pos[3*idx[3*i]], pos[3*idx[3*i]+1], pos[3*idx[3*i]+2]}
		p1 := V{pos[3*idx[3*i+1]], pos[3*idx[3*i+1]+1], pos[3*idx[3*i+1]+2]}
		p2 := V{pos[3*idx[3*i+2]], pos[3*idx[3*i+2]+1], pos[3*idx[3*i+2]+2]}
		tr := qtri{a: p0, b: p1, c: p2}
		tr.lo = vmin(vmin(p0, p1), p2)
		tr.hi = vmax(vmax(p0, p1), p2)
		tr.center = mul(add(add(p0, p1), p2), 1.0/3.0)
		t.t[i] = tr
	}
	ids := make([]int, len(t.t))
	for i := range ids {
		ids[i] = i
	}
	var build func([]int) *qnode
	build = func(ids []int) *qnode {
		if len(ids) == 0 {
			return nil
		}
		n := &qnode{lo: t.t[ids[0]].lo, hi: t.t[ids[0]].hi}
		for _, i := range ids[1:] {
			n.lo = vmin(n.lo, t.t[i].lo)
			n.hi = vmax(n.hi, t.t[i].hi)
		}
		if len(ids) <= 8 {
			n.ids = append([]int(nil), ids...)
			return n
		}
		ext := sub(n.hi, n.lo)
		axis := 0
		if ext[1] > ext[axis] {
			axis = 1
		}
		if ext[2] > ext[axis] {
			axis = 2
		}
		sort.Slice(ids, func(i, j int) bool {
			a, b := t.t[ids[i]].center[axis], t.t[ids[j]].center[axis]
			if a == b {
				return ids[i] < ids[j]
			}
			return a < b
		})
		mid := len(ids) / 2
		n.left = build(ids[:mid])
		n.right = build(ids[mid:])
		return n
	}
	t.root = build(ids)
	return t
}

func boxDistSq(p V, lo, hi V) float64 {
	d := 0.0
	for k := 0; k < 3; k++ {
		if p[k] < lo[k] {
			x := lo[k] - p[k]
			d += x * x
		} else if p[k] > hi[k] {
			x := p[k] - hi[k]
			d += x * x
		}
	}
	return d
}

func segDistSq(p, a, b V) float64 {
	v := sub(b, a)
	den := dot(v, v)
	t := 0.0
	if den > 0 {
		t = dot(sub(p, a), v) / den
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
	}
	q := sub(p, add(a, mul(v, t)))
	return dot(q, q)
}

func pointTriDistSq(p V, tr qtri) float64 {
	a, b, c := tr.a, tr.b, tr.c
	ab, ac, ap := sub(b, a), sub(c, a), sub(p, a)
	d1, d2 := dot(ab, ap), dot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return dot(ap, ap)
	}
	bp := sub(p, b)
	d3, d4 := dot(ab, bp), dot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return dot(bp, bp)
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		v := d1 / (d1 - d3)
		q := sub(p, add(a, mul(ab, v)))
		return dot(q, q)
	}
	cp := sub(p, c)
	d5, d6 := dot(ab, cp), dot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return dot(cp, cp)
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		q := sub(p, add(a, mul(ac, w)))
		return dot(q, q)
	}
	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		q := sub(p, add(b, mul(sub(c, b), w)))
		return dot(q, q)
	}
	den := 1.0 / (va + vb + vc)
	v := vb * den
	w := vc * den
	q := add(a, add(mul(ab, v), mul(ac, w)))
	d := sub(p, q)
	return dot(d, d)
}

func (t *qtree) distance(p V) float64 {
	best := math.Inf(1)
	var visit func(n *qnode)
	visit = func(n *qnode) {
		if n == nil || boxDistSq(p, n.lo, n.hi) >= best {
			return
		}
		if n.left == nil {
			for _, i := range n.ids {
				if boxDistSq(p, t.t[i].lo, t.t[i].hi) < best {
					if d := pointTriDistSq(p, t.t[i]); d < best {
						best = d
					}
				}
			}
			return
		}
		if boxDistSq(p, n.left.lo, n.left.hi) <= boxDistSq(p, n.right.lo, n.right.hi) {
			visit(n.left)
			visit(n.right)
		} else {
			visit(n.right)
			visit(n.left)
		}
	}
	visit(t.root)
	return math.Sqrt(best)
}

func halton(i, b int) float64 {
	f, v := 1.0, 0.0
	for i > 0 {
		f /= float64(b)
		v += f * float64(i%b)
		i /= b
	}
	return v
}

type areaPoint struct {
	p        V
	triangle int
}

func areaPoints(pos []float64, idx []int, n, shift int) ([]areaPoint, []qtri, []float64) {
	trs := make([]qtri, len(idx)/3)
	cdf := make([]float64, len(trs))
	sum := 0.0
	for i := range trs {
		p0 := V{pos[3*idx[3*i]], pos[3*idx[3*i]+1], pos[3*idx[3*i]+2]}
		p1 := V{pos[3*idx[3*i+1]], pos[3*idx[3*i+1]+1], pos[3*idx[3*i+1]+2]}
		p2 := V{pos[3*idx[3*i+2]], pos[3*idx[3*i+2]+1], pos[3*idx[3*i+2]+2]}
		tr := qtri{a: p0, b: p1, c: p2}
		tr.lo = vmin(vmin(p0, p1), p2)
		tr.hi = vmax(vmax(p0, p1), p2)
		tr.center = mul(add(add(p0, p1), p2), 1.0/3.0)
		trs[i] = tr
		sum += vlen(cross(sub(p1, p0), sub(p2, p0))) / 2
		cdf[i] = sum
	}
	out := make([]areaPoint, 0, n)
	for j := 1; j <= n; j++ {
		i := j + shift
		v := halton(i, 2) * sum
		k := sort.SearchFloat64s(cdf, v)
		if k >= len(trs) {
			k = len(trs) - 1
		}
		a := trs[k]
		u, w := math.Sqrt(halton(i, 3)), halton(i, 5)
		p := add(mul(a.a, 1-u), add(mul(a.b, u*(1-w)), mul(a.c, u*w)))
		out = append(out, areaPoint{p, k})
	}
	return out, trs, cdf
}

// --- input helpers ---

func readScan(path string) (solver.Scan, []byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return solver.Scan{}, nil, err
	}
	s, err := solver.LoadScan(path, 1)
	return s, b, err
}

func shaBytes(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func weld(q solver.Scan, tr solver.CoordinateTransform) solver.Scan {
	var p solver.Scan
	rem := make([]int, len(q.Position)/3)
	v := map[solver.Vec]int{}
	for i := range rem {
		a := solver.Vec{q.Position[i*3], q.Position[i*3+1], q.Position[i*3+2]}
		j, ok := v[a]
		if !ok {
			j = len(p.Position) / 3
			v[a] = j
			for k := 0; k < 3; k++ {
				p.Position = append(p.Position, (a[k]-tr.Center[k])/tr.Scale)
			}
		}
		rem[i] = j
	}
	for _, i := range q.Index {
		p.Index = append(p.Index, rem[i])
	}
	return p
}

type AxisReport struct {
	InputMin    [3]float64 `json:"inputMin"`
	InputMax    [3]float64 `json:"inputMax"`
	InputSpan   [3]float64 `json:"inputSpan"`
	OutputMin   [3]float64 `json:"outputMin"`
	OutputMax   [3]float64 `json:"outputMax"`
	OutputSpan  [3]float64 `json:"outputSpan"`
	MinDelta    [3]float64 `json:"minDeltaAbs"`
	MaxDelta    [3]float64 `json:"maxDeltaAbs"`
	SpanDelta   [3]float64 `json:"spanDeltaAbs"`
	MinRel      [3]float64 `json:"minDeltaRel"`
	MaxRel      [3]float64 `json:"maxDeltaRel"`
	SpanRel     [3]float64 `json:"spanDeltaRel"`
	ExtremaAbs                        [6]float64 `json:"extremaAbsErrors"` // min x,y,z then max x,y,z
	ExtremaRel                        [6]float64 `json:"extremaRelErrors"`
	MaxAbsError                       float64    `json:"maxAbsError"`
	MaxRelError                       float64    `json:"maxRelError"`
	Goal                              float64    `json:"goal"`
	MaxErrorOverGoal                  float64    `json:"maxErrorOverGoal"`
	MaxErrorOverBBoxDiag              float64    `json:"maxErrorOverBBoxDiag"`
	Passed                            bool       `json:"passed"`
}

func vec3(v solver.Vec) [3]float64 { return [3]float64{v[0], v[1], v[2]} }

type LocalBin struct {
	Origin [3]float64 `json:"originNormalized"`
	Stats  Stats      `json:"stats"`
}

type ErrorReport struct {
	GoalSourceUnits      float64 `json:"goalSourceUnits"`
	BBoxDiagonalSource   float64 `json:"sourceBBoxDiagonalSourceUnits"`
	SourceToOutput       Stats   `json:"sourceToOutput"`
	OutputToSource       Stats   `json:"outputToSource"`
	HighCurvatureTop5    Stats   `json:"highCurvatureTop5SourceSamples"`
	LocalWorstP95        float64 `json:"localWorstP95"`
	LocalWorstP95Norm    float64 `json:"localWorstP95NormBBoxDiag"`
	LocalWorstBin        *LocalBin `json:"localWorstBin,omitempty"`
	LocalWorstBins       []LocalBin `json:"localWorstBins"`
	LocalEligibleBins    int     `json:"localEligibleBins"`
	LocalMinBinSamples   int     `json:"localMinBinSamples"`
	SamplingProtocol     string  `json:"samplingProtocol"`
}

type ComponentReport struct {
	Index           int     `json:"index"`
	Triangles       int     `json:"triangles"`
	Vertices        int     `json:"vertices"`
	Edges           int     `json:"edges"`
	Boundary        int     `json:"boundaryEdges"`
	NonManifold     int     `json:"nonManifoldEdges"`
	Degenerate      int     `json:"degenerateFaces"`
	DuplicateFaces  int     `json:"duplicateFaces"`
	Euler           int     `json:"euler"`
	Components      int     `json:"components"`
	Classification  string  `json:"classification"`
	ClosedManifold  bool    `json:"closedManifold"`
	PinchedVertices int     `json:"pinchedVertices"`
	WindingErrors   int     `json:"windingErrors"`
	SelfCrossings   int     `json:"selfCrossings"`
	BoundaryLoops   int     `json:"boundaryLoops"`
	SurfaceArea     float64 `json:"surfaceArea"`
	SignedVolume    float64 `json:"signedVolume"`
	BoundsLo        [3]float64 `json:"boundsLo"`
	BoundsHi        [3]float64 `json:"boundsHi"`
}

type ShellPairReport struct {
	A             int     `json:"a"`
	B             int     `json:"b"`
	Relation      string  `json:"relation"`
	Crossings     int     `json:"crossings"`
	MinSeparation float64 `json:"minSeparation"`
	BoundsOverlap bool    `json:"boundsOverlap"`
}

type ContactReport struct {
	Method                    string            `json:"method"`
	SelfCrossings             int               `json:"selfCrossings"`
	ShellPairCrossings        int               `json:"shellPairCrossings"`
	TotalCrossings            int               `json:"totalCrossings"`
	EvaluatorCrossings        int               `json:"evaluatorValidateCrossings"`
	ShellPairCount            int               `json:"shellPairCount"`
	RelationCounts            map[string]int    `json:"relationCounts"`
	TouchingPairs             []ShellPairReport `json:"touchingPairs"`
	IntersectingPairs         []ShellPairReport `json:"intersectingPairs"`
	NestedCavityPairs         []ShellPairReport `json:"nestedCavityPairs"`
	FindingCounts             map[string]int    `json:"findingCounts"`
	ShellCount                int               `json:"shellCount"`
	EulerSumAcrossShells      int               `json:"eulerSumAcrossShells"`
}

type VolumeReport struct {
	Applicable                 bool    `json:"applicable"`
	Passed                     bool    `json:"passed"`
	Reason                     string  `json:"reason"`
	InputVolume                float64 `json:"inputVolume"`
	OutputVolume               float64 `json:"outputVolume"`
	Delta                      float64 `json:"delta"`
	RelativeChangePercent      float64 `json:"relativeChangePercent"`
	InputSurfaceArea           float64 `json:"inputSurfaceArea"`
	VolumeDriftPerSourceArea   float64 `json:"volumeDriftPerSourceArea"`
	EquivalentDisplacement     float64 `json:"equivalentDisplacement"`
	Goal                       float64 `json:"goal"`
	AllowedVolumeError         float64 `json:"allowedVolumeError"`
}

type EvalCheck struct {
	AreaP95            float64 `json:"areaP95"`
	AreaMean           float64 `json:"areaMean"`
	AreaMax            float64 `json:"areaMax"`
	ReverseP95         float64 `json:"reverseP95"`
	ReverseMean        float64 `json:"reverseMean"`
	ReverseMax         float64 `json:"reverseMax"`
	HighP95            float64 `json:"highP95"`
	HighMean           float64 `json:"highMean"`
	HighMax            float64 `json:"highMax"`
	LocalWorstP95      float64 `json:"localWorstP95"`
	EvaluatorCrossings int     `json:"evaluatorCrossings"`
	EvaluatorPinched   int     `json:"evaluatorPinched"`
	EvaluatorWinding   int     `json:"evaluatorWinding"`
	DimensionsMaxError float64 `json:"dimensionsMaxError"`
	VolumeEquivalent   float64 `json:"volumeEquivalent"`
}

type QA struct {
	SourcePath         string `json:"sourcePath"`
	OutputPath         string `json:"outputPath"`
	SourceSHA256       string `json:"sourceSha256"`
	OutputSHA256       string `json:"outputSha256"`
	SourceBytes        int    `json:"sourceStlBytes"`
	OutputBytes        int    `json:"outputStlBytes"`
	SourceTriangles    int    `json:"sourceTriangles"`
	OutputTriangles    int    `json:"outputTriangles"`
	TrianglesDelta     int    `json:"triangleDelta"`
	ReductionPercent   float64 `json:"triangleReductionPercent"`
	TrianglesRatio     float64 `json:"outputOverInputTriangles"`
	SourceTopology     solver.Topology `json:"sourceTopology"`
	OutputTopology     solver.Topology `json:"outputTopology"`
	SourceFans         int `json:"sourcePinchedVertices"`
	SourceWinding      int `json:"sourceWindingErrors"`
	SourceCrossings    int `json:"sourceCrossings"`
	SourceValid        bool `json:"sourceValid"`
	OutputBoundary     int `json:"outputBoundaryEdges"`
	OutputNonManifold  int `json:"outputNonManifoldEdges"`
	OutputDegenerate   int `json:"outputDegenerateFaces"`
	OutputDuplicate    int `json:"outputDuplicateFaces"`
	OutputPinched      int `json:"outputPinchedVertices"`
	OutputWinding      int `json:"outputWindingErrors"`
	OutputSelfCrossings int `json:"outputSelfCrossings"`
	OutputCrossings    int `json:"outputCrossings"`
	OutputComponents   int `json:"outputComponents"`
	OutputEuler        int `json:"outputEuler"`
	OutputValid        bool `json:"outputValid"`
	Components         []ComponentReport `json:"componentReports"`
	Contact            ContactReport `json:"contactAndCrossings"`
	Axis               AxisReport `json:"axisExtremaAndSpans"`
	Volume             VolumeReport `json:"volume"`
	Errors             ErrorReport `json:"errors"`
	ComparableTopology bool `json:"comparableTopology"`
	ComponentPreserved bool `json:"componentCountPreserved"`
	EulerPreserved     bool `json:"eulerPreserved"`
	BoundaryKindPreserved bool `json:"boundaryKindPreserved"`
	FitPass            bool `json:"fitPass"`
	GeometryPass       bool `json:"geometryPass"`
	EvaluatorCheck     EvalCheck `json:"evaluatorCheck"`
	QAProtocol         string `json:"qaProtocol"`
}

func signedVolumeArea(pos []float64, idx []int) (float64, float64) {
	lo := V{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := V{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	used := false
	for _, j := range idx {
		p := V{pos[3*j], pos[3*j+1], pos[3*j+2]}
		lo, hi, used = vmin(lo, p), vmax(hi, p), true
	}
	if !used {
		return math.NaN(), math.NaN()
	}
	center := mul(add(lo, hi), .5)
	v, a := 0.0, 0.0
	for i := 0; i < len(idx); i += 3 {
		p0 := sub(V{pos[3*idx[i]], pos[3*idx[i]+1], pos[3*idx[i]+2]}, center)
		p1 := sub(V{pos[3*idx[i+1]], pos[3*idx[i+1]+1], pos[3*idx[i+1]+2]}, center)
		p2 := sub(V{pos[3*idx[i+2]], pos[3*idx[i+2]+1], pos[3*idx[i+2]+2]}, center)
		v += dot(p0, cross(p1, p2)) / 6
		a += vlen(cross(sub(p1, p0), sub(p2, p0))) * .5
	}
	return v, a
}

func main() {
	inPath := flag.String("in", "", "source STL/OBJ")
	outPath := flag.String("out", "", "written output STL/OBJ")
	relGoal := flag.Float64("relative-goal", .00277, "relative goal = fraction of intrinsic extent")
	samples := flag.Int("samples", 25000, "area samples for source->output")
	flag.Parse()
	if *inPath == "" || *outPath == "" {
		fmt.Fprintln(os.Stderr, "-in and -out are required")
		os.Exit(2)
	}
	rawSrc, srcBytes, err := readScan(*inPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "source:", err)
		os.Exit(1)
	}
	rawOut, outBytes, err := readScan(*outPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "output:", err)
		os.Exit(1)
	}
	src, tr, err := solver.Normalize(rawSrc)
	if err != nil {
		fmt.Fprintln(os.Stderr, "normalize source:", err)
		os.Exit(1)
	}
	dst := weld(rawOut, tr)
	outMesh := solver.Mesh{Position: dst.Position, Index: dst.Index}
	top := solver.TopologyOf(src.Position, src.Index)
	o := solver.TopologyOf(dst.Position, dst.Index)
	sf, sw := solver.ManifoldFans(src.Index, len(src.Position)/3)
	vf, vw := solver.ManifoldFans(dst.Index, len(dst.Position)/3)

	// Source validity and crossings follow the archived evaluator.
	srcCrosses := -1
	srcValid := top.NonManifold == 0 && top.Degenerate == 0 && top.DuplicateFaces == 0 && sf == 0 && sw == 0
	if srcValid {
		srcCrosses = len(solver.CrossingLocations(src.Position, src.Index))
		srcValid = srcCrosses == 0
	}

	// Recompute output topology/crossings/contact from written STL via the
	// evaluator's source-diagnosis primitive.
	diag, diagErr := solver.DiagnoseSourceTopology(rawOut)
	var contact ContactReport
	contact.Method = "solver.DiagnoseSourceTopology on the written output STL (same topology/contact/crossing primitive as the archived evaluator): shell split by vertex-compatible components; triangle-triangle proper segment crossing audit per shell and between shell pairs; shell-pair bounds overlap + containment + min surface separation <= 100*1e-9*extent for touching; relation intersecting/touching/nested_cavity/disjoint."
	contact.EvaluatorCrossings = 0
	if diagErr != nil {
		contact.Method += " ERROR: " + diagErr.Error()
	}
	contact.RelationCounts = map[string]int{}
	contact.FindingCounts = map[string]int{}
	comps := make([]ComponentReport, 0, len(diag.Shells))
	eulerSum := 0
	for _, sh := range diag.Shells {
		eulerSum += sh.Topology.Euler
		comps = append(comps, ComponentReport{
			Index: sh.Index, Triangles: sh.Triangles, Vertices: sh.Vertices, Edges: sh.Topology.Edges,
			Boundary: sh.Topology.Boundary, NonManifold: sh.Topology.NonManifold,
			Degenerate: sh.Topology.Degenerate, DuplicateFaces: sh.Topology.DuplicateFaces,
			Euler: sh.Topology.Euler, Components: sh.Topology.Components,
			Classification: sh.Classification, ClosedManifold: sh.ClosedManifold,
			PinchedVertices: sh.PinchedVertices, WindingErrors: sh.WindingErrors,
			SelfCrossings: sh.SelfCrossings, BoundaryLoops: sh.BoundaryLoops,
			SurfaceArea: sh.SurfaceArea, SignedVolume: sh.SignedVolume,
			BoundsLo: vec3(sh.Bounds.Lo), BoundsHi: vec3(sh.Bounds.Hi),
		})
	}
	for _, p := range diag.ShellPairs {
		contact.ShellPairCount++
		contact.RelationCounts[p.Relation]++
		r := ShellPairReport{A: p.A, B: p.B, Relation: p.Relation, Crossings: p.Crossings, MinSeparation: p.MinSeparation, BoundsOverlap: p.BoundsOverlap}
		switch p.Relation {
		case "touching":
			contact.TouchingPairs = append(contact.TouchingPairs, r)
		case "intersecting":
			contact.IntersectingPairs = append(contact.IntersectingPairs, r)
		case "nested_cavity":
			contact.NestedCavityPairs = append(contact.NestedCavityPairs, r)
		}
	}
	for _, f := range diag.Findings {
		contact.FindingCounts[f.Code] = f.Count
	}
	contact.SelfCrossings = diag.SelfCrossings
	contact.ShellPairCrossings = diag.ShellPairCrossings
	contact.TotalCrossings = diag.TotalCrossings
	contact.ShellCount = len(diag.Shells)
	contact.EulerSumAcrossShells = eulerSum

	// Evaluator check primitives (shared solver primitives, recomputed here).
	detail := solver.ValidateDetail(src, outMesh, *samples)
	val := solver.Validate(src, nil, outMesh)
	localEval := 0.0
	for _, b := range detail.WorstBins {
		if b.Stats.P95 > localEval {
			localEval = b.Stats.P95
		}
	}
	contact.EvaluatorCrossings = val.Crossings

	// Independent sampled metrics.
	goalNorm := *relGoal * solver.IntrinsicExtent(src)
	goalSource := goalNorm * tr.Scale
	dim := solver.CompareDimensions(src, outMesh, tr, goalNorm)
	bboxDiag := math.Sqrt(dim.InputSpan[0]*dim.InputSpan[0] + dim.InputSpan[1]*dim.InputSpan[1] + dim.InputSpan[2]*dim.InputSpan[2])

	outTree := newQTree(dst.Position, dst.Index)
	srcPts, srcTrs, _ := areaPoints(src.Position, src.Index, *samples, 1777)
	fwd := make([]float64, len(srcPts))
	fwdPoints := make([]V, len(srcPts))
	for i, q := range srcPts {
		fwd[i] = outTree.distance(q.p) * tr.Scale
		fwdPoints[i] = q.p
	}
	// high-curvature top 5% using the archived evaluator's curvature definition.
	meshSrc := solver.Scan{Position: src.Position, Index: src.Index}
	_ = meshSrc
	nVerts := len(src.Position) / 3
	vn := make([]V, nVerts)
	for i := 0; i < len(src.Index); i += 3 {
		a, b, c := src.Index[i], src.Index[i+1], src.Index[i+2]
		p0 := V{src.Position[3*a], src.Position[3*a+1], src.Position[3*a+2]}
		p1 := V{src.Position[3*b], src.Position[3*b+1], src.Position[3*b+2]}
		p2 := V{src.Position[3*c], src.Position[3*c+1], src.Position[3*c+2]}
		nrm := cross(sub(p1, p0), sub(p2, p0))
		vn[a] = add(vn[a], nrm)
		vn[b] = add(vn[b], nrm)
		vn[c] = add(vn[c], nrm)
	}
	for i := range vn {
		l := vlen(vn[i])
		if l > 0 {
			vn[i] = mul(vn[i], 1/l)
		}
	}
	curv := make([]float64, len(srcTrs))
	for i, t := range srcTrs {
		_ = t
		a, b, c := src.Index[3*i], src.Index[3*i+1], src.Index[3*i+2]
		curv[i] = 1 - math.Min(dot(vn[a], vn[b]), math.Min(dot(vn[b], vn[c]), dot(vn[c], vn[a])))
	}
	rank := make([]int, len(srcPts))
	for i := range rank {
		rank[i] = i
	}
	sort.SliceStable(rank, func(i, j int) bool {
		ci, cj := curv[srcPts[rank[i]].triangle], curv[srcPts[rank[j]].triangle]
		if ci == cj {
			return rank[i] < rank[j]
		}
		return ci > cj
	})
	hardN := len(rank) / 20
	if hardN < 1 {
		hardN = 1
	}
	high := make([]float64, hardN)
	for i := 0; i < hardN; i++ {
		high[i] = fwd[rank[i]]
	}
	// local 10-unit bins in normalized frame, >=20 samples, same as evaluator.
	bins := map[[3]int][]float64{}
	for i, p := range fwdPoints {
		k := [3]int{int(math.Floor(p[0] / 10)), int(math.Floor(p[1] / 10)), int(math.Floor(p[2] / 10))}
		bins[k] = append(bins[k], fwd[i])
	}
	type binEntry struct {
		key [3]int
		st  Stats
	}
	var eligible []binEntry
	for k, vals := range bins {
		if len(vals) < 20 {
			continue
		}
		eligible = append(eligible, binEntry{k, makeStats(vals, bboxDiag, goalSource)})
	}
	sort.Slice(eligible, func(i, j int) bool {
		if eligible[i].st.P95 != eligible[j].st.P95 {
			return eligible[i].st.P95 > eligible[j].st.P95
		}
		for k := 0; k < 3; k++ {
			a, b := float64(eligible[i].key[k])*10, float64(eligible[j].key[k])*10
			if a != b {
				return a < b
			}
		}
		return false
	})
	localWorstP95 := 0.0
	localBins := make([]LocalBin, 0, 10)
	for i, e := range eligible {
		if i == 0 {
			localWorstP95 = e.st.P95
		}
		if i < 10 {
			localBins = append(localBins, LocalBin{
				Origin: [3]float64{float64(e.key[0]) * 10, float64(e.key[1]) * 10, float64(e.key[2]) * 10},
				Stats:  e.st,
			})
		}
	}
	var worstBin *LocalBin
	if len(localBins) > 0 {
		b := localBins[0]
		worstBin = &b
	}
	// reverse: output -> source
	srcTree := newQTree(src.Position, src.Index)
	revN := *samples / 2
	revPts, _, _ := areaPoints(dst.Position, dst.Index, revN, 2813)
	rev := make([]float64, len(revPts))
	for i, q := range revPts {
		rev[i] = srcTree.distance(q.p) * tr.Scale
	}

	// conditional signed volume/surface area via evaluator CompareVolume and
	// independent raw signed-volume calculation for the drift-per-area metric.
	crossForVol := val.Crossings
	if srcValid {
		crossForVol = srcCrosses + val.Crossings
	}
	vol := solver.CompareVolume(src, outMesh, top, o, sf, sw, vf, vw, crossForVol, tr, goalNorm)
	rawInVol, rawInArea := signedVolumeArea(src.Position, src.Index)
	rawOutVol, _ := signedVolumeArea(dst.Position, dst.Index)
	_ = rawInVol
	_ = rawInArea
	_ = rawOutVol
	volume := VolumeReport{
		Applicable: vol.Applicable, Passed: vol.Passed, Reason: vol.Reason,
		InputVolume: vol.InputVolume, OutputVolume: vol.OutputVolume, Delta: vol.Delta,
		RelativeChangePercent: vol.RelativeChangePercent, InputSurfaceArea: vol.InputSurfaceArea,
		EquivalentDisplacement: vol.EquivalentDisplacement, Goal: vol.Goal,
		AllowedVolumeError: vol.AllowedVolumeError,
	}
	if vol.Applicable && vol.InputSurfaceArea > 0 {
		volume.VolumeDriftPerSourceArea = vol.Delta / vol.InputSurfaceArea
	}

	// Axis report with relative errors.
	axis := AxisReport{
		InputMin: vec3(dim.InputMin), InputMax: vec3(dim.InputMax), InputSpan: vec3(dim.InputSpan),
		OutputMin: vec3(dim.OutputMin), OutputMax: vec3(dim.OutputMax), OutputSpan: vec3(dim.OutputSpan),
		MinDelta: vec3(dim.MinDelta), MaxDelta: vec3(dim.MaxDelta), SpanDelta: vec3(dim.SpanDelta),
		MaxAbsError: dim.MaxError, Goal: dim.Goal, Passed: dim.Passed,
	}
	if dim.Goal > 0 {
		axis.MaxErrorOverGoal = dim.MaxError / dim.Goal
	}
	if bboxDiag > 0 {
		axis.MaxErrorOverBBoxDiag = dim.MaxError / bboxDiag
	}
	for k := 0; k < 3; k++ {
		span := dim.InputSpan[k]
		rel := func(x float64) float64 {
			if span == 0 {
				return 0
			}
			return math.Abs(x) / span
		}
		axis.MinRel[k] = rel(dim.MinDelta[k])
		axis.MaxRel[k] = rel(dim.MaxDelta[k])
		axis.SpanRel[k] = rel(dim.SpanDelta[k])
		axis.ExtremaAbs[k] = math.Abs(dim.MinDelta[k])
		axis.ExtremaAbs[3+k] = math.Abs(dim.MaxDelta[k])
		axis.ExtremaRel[k] = axis.MinRel[k]
		axis.ExtremaRel[3+k] = axis.MaxRel[k]
		axis.MaxRelError = math.Max(axis.MaxRelError, math.Max(axis.ExtremaRel[k], math.Max(axis.ExtremaRel[3+k], axis.SpanRel[k])))
	}

	fwdStats := makeStats(fwd, bboxDiag, goalSource)
	revStats := makeStats(rev, bboxDiag, goalSource)
	highStats := makeStats(high, bboxDiag, goalSource)
	errors := ErrorReport{
		GoalSourceUnits: goalSource, BBoxDiagonalSource: bboxDiag,
		SourceToOutput: fwdStats, OutputToSource: revStats,
		HighCurvatureTop5: highStats,
		LocalWorstP95: localWorstP95,
		LocalWorstBins: localBins, LocalWorstBin: worstBin,
		LocalEligibleBins: len(eligible), LocalMinBinSamples: 20,
		SamplingProtocol: "Deterministic Halton area-weighted samples, same bases/shifts/bins as archived evaluator: source->output 25,000 samples (shift 1777), output->source 12,500 reverse samples (shift 2813), high-curvature top 5% by 1-min(vertex-normal dot), local 10-unit normalized bins with >=20 probes; distances in source units and divided by source AABB diagonal.",
	}
	if bboxDiag > 0 {
		errors.LocalWorstP95Norm = localWorstP95 / bboxDiag
	}

	outValid := o.NonManifold == 0 && o.Degenerate == 0 && o.DuplicateFaces == 0 && vf == 0 && vw == 0 && val.Crossings == 0
	compPres := top.Components == o.Components
	eulerPres := top.Euler == o.Euler
	bkPres := (top.Boundary == 0) == (o.Boundary == 0)
	comparable := srcValid && outValid && compPres && eulerPres && bkPres
	fit := fwdStats.P95 <= goalSource && revStats.P95 <= goalSource && highStats.P95 <= goalSource && localWorstP95 <= goalSource && dim.Passed && (!vol.Applicable || vol.Passed)
	geometryPass := comparable && fit

	// evaluator cross-check (its own P95 etc.)
	evalCheck := EvalCheck{
		AreaP95: detail.Area.P95 * tr.Scale, AreaMean: detail.Area.Mean * tr.Scale, AreaMax: detail.Area.Max * tr.Scale,
		ReverseP95: detail.ReverseArea.P95 * tr.Scale, ReverseMean: detail.ReverseArea.Mean * tr.Scale, ReverseMax: detail.ReverseArea.Max * tr.Scale,
		HighP95: detail.HighCurvature.P95 * tr.Scale, HighMean: detail.HighCurvature.Mean * tr.Scale, HighMax: detail.HighCurvature.Max * tr.Scale,
		LocalWorstP95: localEval * tr.Scale,
		EvaluatorCrossings: val.Crossings, EvaluatorPinched: val.Pinched, EvaluatorWinding: val.Winding,
		DimensionsMaxError: dim.MaxError, VolumeEquivalent: vol.EquivalentDisplacement,
	}

	qa := QA{
		SourcePath: *inPath, OutputPath: *outPath,
		SourceSHA256: shaBytes(srcBytes), OutputSHA256: shaBytes(outBytes),
		SourceBytes: len(srcBytes), OutputBytes: len(outBytes),
		SourceTriangles: len(rawSrc.Index) / 3, OutputTriangles: len(rawOut.Index) / 3,
		TrianglesDelta: len(rawOut.Index)/3 - len(rawSrc.Index)/3,
		ReductionPercent: 100 * (1 - float64(len(rawOut.Index))/float64(len(rawSrc.Index))),
		TrianglesRatio:   float64(len(rawOut.Index)) / float64(len(rawSrc.Index)),
		SourceTopology: top, OutputTopology: o,
		SourceFans: sf, SourceWinding: sw, SourceCrossings: srcCrosses, SourceValid: srcValid,
		OutputBoundary: o.Boundary, OutputNonManifold: o.NonManifold, OutputDegenerate: o.Degenerate,
		OutputDuplicate: o.DuplicateFaces, OutputPinched: vf, OutputWinding: vw,
		OutputSelfCrossings: diag.SelfCrossings, OutputCrossings: val.Crossings,
		OutputComponents: o.Components, OutputEuler: o.Euler, OutputValid: outValid,
		Components: comps, Contact: contact, Axis: axis, Volume: volume, Errors: errors,
		ComparableTopology: comparable, ComponentPreserved: compPres, EulerPreserved: eulerPres,
		BoundaryKindPreserved: bkPres, FitPass: fit, GeometryPass: geometryPass,
		EvaluatorCheck: evalCheck,
		QAProtocol: "Separate QA process recomputes from written STL: shared solver STL loader/topology/source-diagnosis/CompareDimensions/CompareVolume/ValidateDetail as cross-checks plus independent BVH bidirectional sampling and local bins. Volume is conditional on closed, consistently wound, non-intersecting source and output.",
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", " ")
	if err := enc.Encode(qa); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
