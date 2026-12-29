// Experimental symbolic recipe search; every proposal is reconstructed as a
// single field, never a stitched mesh. No learned classifier is required.
package solver

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"math"
	"sort"
	"sync"
	"time"
)

type SymbolicOptions struct {
	GoalMM, Spacing, Grid, Cell, CurveTolerance float64
	Workers, Rounds, Beam, Samples, Triangles   int
	Repair                                      bool
}
type SymbolicMetrics struct {
	ForwardP95, ReverseP95, WorstCellP95, HighCurvatureP95, Coverage, Score float64
	Crossings                                                               int
	Bytes, Curves, Controls, Triangles                                      int
	Topology                                                                Topology
	WithinGoal                                                              bool
}
type SymbolicCandidate struct {
	ID, Parent, Specialist string
	Round                  int
	Metrics                SymbolicMetrics
	SolveMS                float64
	ResidualCells          int
	Error                  string `json:",omitempty"`
	DuplicateOf            string `json:",omitempty"`
}
type SymbolicSearchResult struct {
	Candidates                     []SymbolicCandidate
	Frontier                       []string
	Winner                         string
	GoalPassed                     bool
	TestCrossings                  int
	Test, BaselineTest             DetailReport
	TestCoverage, BaselineCoverage float64
	FrontierRecipes                map[string]Recipe `json:"-"`
	TestGoalMM, ElapsedMS          float64
	MirrorEvidence                 MirrorFeatureReport
	Recipe                         Recipe `json:"-"`
	Mesh                           Mesh   `json:"-"`
	Config                         Config
}
type symbolicTrial struct {
	record SymbolicCandidate
	recipe Recipe
	mesh   Mesh
	cells  map[[3]int]DistStats
}

func candidateBytes(r Recipe, c Config) int {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if EncodeDeshimator(z, r, c) != nil {
		return math.MaxInt
	}
	if z.Close() != nil {
		return math.MaxInt
	}
	return b.Len()
}
func symbolsCell(p Vec, cell float64) [3]int {
	return [3]int{int(math.Floor(p[0] / cell)), int(math.Floor(p[1] / cell)), int(math.Floor(p[2] / cell))}
}
func curveCells(c Curve, scale, cell float64) map[[3]int]bool {
	if scale == 0 {
		scale = 1
	}
	out := map[[3]int]bool{}
	n := max(4, int(math.Ceil(c.Length/cell*4)))
	for i := 0; i <= n; i++ {
		p := mul(spline(c.Controls, float64(i)/float64(n)), 1/scale)
		out[symbolsCell(p, cell)] = true
	}
	return out
}

// All proposals operate on immutable snapshots. Spatial residuals come from
// the executed candidate, not the fitting input or a hand-picked feature label.
func symbolicMutation(base, donor symbolicTrial, o SymbolicOptions, scale float64, mode string) Recipe {
	r := base.recipe
	r.Curves = nil
	cell := o.Cell
	bad := map[[3]int]bool{}
	for k, v := range base.cells {
		if v.P95*scale > o.GoalMM && v.N >= 12 {
			bad[k] = true
		}
	}
	switch mode {
	case "residual-migration":
		// Keep parent intact; import donor constraints only where that donor
		// independently improved error. Limit recipe growth to 20%.
		r.Curves = append(r.Curves, base.recipe.Curves...)
		limit := max(1, len(base.recipe.Curves)/5)
		for _, c := range donor.recipe.Curves {
			votes := 0
			for k := range curveCells(c, donor.recipe.Scale, cell) {
				if bad[k] && donor.cells[k].N >= 12 && donor.cells[k].P95 < base.cells[k].P95*.9 {
					votes++
				}
			}
			if votes > 0 && limit > 0 {
				r.Curves = append(r.Curves, c)
				limit--
			}
		}
	case "regional-crossover":
		// Share full curves between populations; the global solver resolves their
		// overlapping constraints. No triangle patch transfer.
		prefers := map[[3]int]bool{}
		for k, v := range base.cells {
			if w := donor.cells[k]; w.N >= 12 && bad[k] && w.P95 < v.P95*.9 {
				prefers[k] = true
			}
		}
		for _, c := range base.recipe.Curves {
			cc := curveCells(c, base.recipe.Scale, cell)
			all := len(cc) > 0
			for k := range cc {
				if !prefers[k] {
					all = false
					break
				}
			}
			if !all {
				r.Curves = append(r.Curves, c)
			}
		}
		for _, c := range donor.recipe.Curves {
			for k := range curveCells(c, donor.recipe.Scale, cell) {
				if prefers[k] {
					r.Curves = append(r.Curves, c)
					break
				}
			}
		}
	case "compression":
		// Trial removal, never assumed safe: only easy spatial cells, every fourth
		// eligible curve, followed by complete independent re-evaluation.
		count := 0
		for _, c := range base.recipe.Curves {
			safe := true
			for k := range curveCells(c, base.recipe.Scale, cell) {
				v := base.cells[k]
				if v.N < 12 || v.P95*scale > o.GoalMM*.6 {
					safe = false
					break
				}
			}
			if safe {
				count++
				if count%4 == 0 {
					continue
				}
			}
			r.Curves = append(r.Curves, c)
		}
	}
	return r
}

// New measurement proposal: choose the worst spatial residual cells and
// take fresh connected cuts at their centers. The solver does not simply
// increase global resolution. Existing constraints remain intact.
func symbolicNewSections(base symbolicTrial, source triMesh, o SymbolicOptions) Recipe {
	r := base.recipe
	r.Curves = append([]Curve(nil), base.recipe.Curves...)
	type residual struct {
		k   [3]int
		err float64
	}
	var targets []residual
	for k, v := range base.cells {
		if v.N >= 12 {
			targets = append(targets, residual{k, v.P95})
		}
	}
	sort.Slice(targets, func(i, j int) bool {
		if targets[i].err != targets[j].err {
			return targets[i].err > targets[j].err
		}
		a, b := targets[i].k, targets[j].k
		for t := 0; t < 3; t++ {
			if a[t] != b[t] {
				return a[t] < b[t]
			}
		}
		return false
	})
	faces := make([]int, len(source.f))
	for i := range faces {
		faces[i] = i
	}
	seen := map[[2]int]bool{}
	fresh := Recipe{}
	for _, t := range targets[:min(4, len(targets))] {
		for axis := 0; axis < 3; axis++ {
			key := [2]int{axis, t.k[axis]}
			if seen[key] {
				continue
			}
			seen[key] = true
			offset := (float64(t.k[axis]) + .5) * o.Cell
			for _, path := range cut(source, axis, offset, faces) {
				// Examine the full connected path; only admit candidates meeting
				// the target cell, so unrelated geometry is not imported.
				touches := false
				for _, p := range path {
					if symbolsCell(p.p, o.Cell) == t.k {
						touches = true
						break
					}
				}
				if !touches {
					continue
				}
				path = densifySection(path, min(.4, o.Spacing*.35))
				var segment []sectionPoint
				arc := 0.
				for j, p := range path {
					if j > 0 {
						arc += norm(sub(p.p, path[j-1].p))
					}
					segment = append(segment, p)
					if arc > 15 && len(segment) >= 7 {
						if c, ok := fitSection(segment, axis, offset, o.CurveTolerance); ok {
							fresh.Curves = append(fresh.Curves, c)
						}
						segment = []sectionPoint{p}
						arc = 0
					}
				}
				if c, ok := fitSection(segment, axis, offset, o.CurveTolerance); ok {
					fresh.Curves = append(fresh.Curves, c)
				}
			}
		}
	}
	fresh = QuantizeRecipe(fresh, r.Scale, r.NormalScale)
	r.Curves = append(r.Curves, fresh.Curves...)
	return r
}

// Existing independent straight-crease and planar-border detectors suggest
// fresh cuts near the feature rather than injecting ambiguous normals on a crease.
func symbolicFeatureSections(base symbolicTrial, m triMesh, paths []FeatureStraightPath, o SymbolicOptions, scale float64) Recipe {
	r := base.recipe
	r.Curves = append([]Curve(nil), r.Curves...)
	type proposal struct {
		axis  int
		p     Vec
		score float64
	}
	var ps []proposal
	for _, path := range paths {
		if len(path.Points) < 2 {
			continue
		}
		for _, t := range []float64{.25, .5, .75} {
			p := mirrorPathPoint(path, t)
			k := symbolsCell(p, o.Cell)
			err := base.cells[k]
			if err.N < 12 || err.P95*scale <= o.GoalMM {
				continue
			}
			a := sub(path.Points[len(path.Points)-1], path.Points[0])
			axis := 0
			for i := 1; i < 3; i++ {
				if math.Abs(a[i]) > math.Abs(a[axis]) {
					axis = i
				}
			}
			ps = append(ps, proposal{axis, p, err.P95 * math.Sqrt(path.Length)})
		}
	}
	sort.SliceStable(ps, func(i, j int) bool {
		a, b := ps[i], ps[j]
		if a.score != b.score {
			return a.score > b.score
		}
		if a.axis != b.axis {
			return a.axis < b.axis
		}
		for k := 0; k < 3; k++ {
			if a.p[k] != b.p[k] {
				return a.p[k] < b.p[k]
			}
		}
		return false
	})
	faces := make([]int, len(m.f))
	for i := range faces {
		faces[i] = i
	}
	used := map[[2]int]bool{}
	fresh := Recipe{}
	for _, p := range ps {
		if len(used) >= 8 {
			break
		}
		// Offset the cut slightly from exact source vertices.
		offset := p.p[p.axis] + .137*o.Spacing
		key := [2]int{p.axis, int(math.Round(offset / (o.Spacing * .5)))}
		if used[key] {
			continue
		}
		used[key] = true
		for _, path := range cut(m, p.axis, offset, faces) {
			touches := false
			for _, q := range path {
				if norm(sub(q.p, p.p)) < o.Cell*.35 {
					touches = true
					break
				}
			}
			if !touches {
				continue
			}
			path = densifySection(path, min(.4, o.Spacing*.35))
			var segment []sectionPoint
			arc := 0.
			for j, q := range path {
				if j > 0 {
					arc += norm(sub(q.p, path[j-1].p))
				}
				segment = append(segment, q)
				if arc > 15 && len(segment) >= 7 {
					if c, ok := fitSection(segment, p.axis, offset, o.CurveTolerance); ok {
						fresh.Curves = append(fresh.Curves, c)
					}
					segment = []sectionPoint{q}
					arc = 0
				}
			}
			if c, ok := fitSection(segment, p.axis, offset, o.CurveTolerance); ok {
				fresh.Curves = append(fresh.Curves, c)
			}
		}
	}
	fresh = QuantizeRecipe(fresh, r.Scale, r.NormalScale)
	r.Curves = append(r.Curves, fresh.Curves...)
	return r
}

// The mirror specialist predicts a missing constraint from its opposite-side
// curve, but samples the reflected curve against the actual source. It does
// not impose symmetry globally and never replaces the original constraints.
func symbolicMirror(base symbolicTrial, ref *tree, plane MirrorPlane, o SymbolicOptions, scale float64) Recipe {
	r := base.recipe
	r.Curves = append([]Curve(nil), r.Curves...)
	if norm(plane.Normal) < .9 {
		return r
	}
	tol := o.GoalMM * .5 / scale
	maxAdds := max(1, len(r.Curves)/15)
	for _, c := range base.recipe.Curves {
		if maxAdds <= 0 {
			break
		}
		n := max(8, int(math.Ceil(c.Length/.35)))
		useful, good := false, true
		for j := 0; j <= n; j++ {
			t := float64(j) / float64(n)
			p := mul(spline(c.Controls, t), 1/r.Scale)
			q := reflectFeature(p, plane)
			a, b := base.cells[symbolsCell(p, o.Cell)], base.cells[symbolsCell(q, o.Cell)]
			if a.N >= 12 && b.N >= 12 && a.P95 < b.P95*.7 && b.P95*scale > o.GoalMM {
				useful = true
			}
			d, normal := treeNearestNormal(ref, q)
			srcNormal := unit(spline(c.Normals, t))
			reflectedNormal := sub(srcNormal, mul(plane.Normal, 2*dot(srcNormal, plane.Normal)))
			if d > tol || dot(reflectedNormal, normal) < .85 {
				good = false
				break
			}
		}
		if !good || !useful {
			continue
		}
		q := c
		q.Controls = make([]Vec, len(c.Controls))
		q.Normals = make([]Vec, len(c.Normals))
		for j, p := range c.Controls {
			q.Controls[j] = reflectFeature(mul(p, 1/r.Scale), plane)
			for k := 0; k < 3; k++ {
				q.Controls[j][k] = math.Round(q.Controls[j][k] * r.Scale)
			}
			n := c.Normals[j]
			n = sub(n, mul(plane.Normal, 2*dot(n, plane.Normal)))
			for k := 0; k < 3; k++ {
				q.Normals[j][k] = math.Round(n[k])
			}
		}
		r.Curves = append(r.Curves, q)
		maxAdds--
	}
	return r
}
func treeNearestNormal(t *tree, p Vec) (float64, Vec) {
	best := math.Inf(1)
	var normal Vec
	var walk func(*node)
	walk = func(n *node) {
		if n == nil || boxDistance(p, n.box) >= best {
			return
		}
		if n.left == nil {
			for _, i := range n.triangles {
				tri := t.t[i]
				d := triDistance(p, tri)
				if d < best {
					best = d
					normal = unit(cross(sub(tri.b, tri.a), sub(tri.c, tri.a)))
				}
			}
			return
		}
		if boxDistance(p, n.left.box) <= boxDistance(p, n.right.box) {
			walk(n.left)
			walk(n.right)
		} else {
			walk(n.right)
			walk(n.left)
		}
	}
	walk(t.root)
	return math.Sqrt(best), normal
}

func symbolicFrontier(ts []symbolicTrial) []symbolicTrial {
	var result []symbolicTrial
	for _, a := range ts {
		if a.record.Error != "" || a.record.DuplicateOf != "" {
			continue
		}
		dominated := false
		for _, b := range ts {
			if b.record.Error != "" || b.record.DuplicateOf != "" || a.record.ID == b.record.ID {
				continue
			}
			x, y := a.record.Metrics, b.record.Metrics
			defect := func(m SymbolicMetrics) int {
				return m.Topology.Boundary + m.Topology.NonManifold*10 + m.Topology.Degenerate*10 + m.Topology.DuplicateFaces*10 + m.Crossings*10
			}
			if defect(y) <= defect(x) && y.ForwardP95 <= x.ForwardP95 && y.ReverseP95 <= x.ReverseP95 && y.WorstCellP95 <= x.WorstCellP95 && y.HighCurvatureP95 <= x.HighCurvatureP95 && y.Bytes <= x.Bytes &&
				(defect(y) < defect(x) || y.ForwardP95 < x.ForwardP95 || y.ReverseP95 < x.ReverseP95 || y.WorstCellP95 < x.WorstCellP95 || y.HighCurvatureP95 < x.HighCurvatureP95 || y.Bytes < x.Bytes) {
				dominated = true
				break
			}
		}
		if !dominated {
			result = append(result, a)
		}
	}
	sort.SliceStable(result, func(i, j int) bool {
		a, b := result[i].record.Metrics, result[j].record.Metrics
		if a.WithinGoal != b.WithinGoal {
			return a.WithinGoal
		}
		if a.WithinGoal && a.Bytes != b.Bytes {
			return a.Bytes < b.Bytes
		}
		if a.Score != b.Score {
			return a.Score < b.Score
		}
		return result[i].record.ID < result[j].record.ID
	})
	return result
}
func SymbolicSearch(input Scan, o SymbolicOptions) (SymbolicSearchResult, error) {
	start := time.Now()
	if o.GoalMM <= 0 || o.Spacing <= 0 || o.Grid <= 0 || o.Cell <= 0 || o.Samples < 1000 || o.Workers < 1 || o.Beam < 2 || o.Triangles < 100 || o.Rounds < 0 || o.CurveTolerance <= 0 {
		return SymbolicSearchResult{}, fmt.Errorf("invalid search settings")
	}
	src, tr, e := Normalize(input)
	if e != nil {
		return SymbolicSearchResult{}, e
	}
	measured := RefineForMeasurement(src, 2.5)
	sourceMesh := meshFromScan(measured)
	originalMesh := meshFromScan(src)
	var creasePaths, planePaths []FeatureStraightPath
	var detectors sync.WaitGroup
	detectors.Add(2)
	go func() { defer detectors.Done(); creasePaths = straightFeaturePaths(originalMesh) }()
	go func() { defer detectors.Done(); planePaths = planarBorderPaths(originalMesh) }()
	detectors.Wait()
	symmetry := FindFeatureReflection(creasePaths, planePaths, .06)
	cfg := Config{Step: o.Grid, Support: max(o.Spacing*1.5, o.Grid*2.5), SampleStep: o.Grid * .45, Offset: Vec{.6, .2, .4}, Workers: 1, Repair: RepairConfig{Enabled: o.Repair, MaxPerimeter: 6}, OutputScale: tr.Scale, OutputCenter: tr.Center, Simplify: SimplifyConfig{Rounds: 32, MaxTriangles: o.Triangles, MaxError: .11, MaxEdge: 4.52, MinDot: .65}}
	sourceTree := makeTree(src.Position, src.Index)
	train := areaPoints(sourceTree.t, o.Samples, 88001)
	rank := make([]int, len(train))
	curvature := make([]float64, len(sourceTree.t))
	for i, tri := range sourceTree.t {
		a, b, c := originalMesh.n[tri.ids[0]], originalMesh.n[tri.ids[1]], originalMesh.n[tri.ids[2]]
		curvature[i] = 1 - min(dot(a, b), dot(b, c), dot(c, a))
	}
	for i := range rank {
		rank[i] = i
	}
	sort.SliceStable(rank, func(i, j int) bool { return curvature[train[rank[i]].triangle] > curvature[train[rank[j]].triangle] })
	hard := make([]bool, len(train))
	for _, i := range rank[:max(1, len(rank)/20)] {
		hard[i] = true
	}

	// Fixed training sample set shared by every worker, separate from final
	// ValidateDetail's deterministic sample shifts.
	var pool []symbolicTrial
	eval := func(t symbolicTrial) symbolicTrial {
		if t.record.Error != "" {
			return t
		}
		if len(t.recipe.Curves) == 0 {
			t.record.Error = "empty recipe"
			return t
		}
		at := time.Now()
		m := Solve(t.recipe, cfg).Mesh
		t.record.SolveMS = float64(time.Since(at)) / 1e6
		if len(m.Index) == 0 {
			t.record.Error = "empty reconstruction"
			return t
		}
		t.mesh = m
		dst := makeTree(m.Position, m.Index)
		byCell := map[[3]int][]float64{}
		fwd := make([]float64, 0, len(train))
		rev := make([]float64, 0, len(train)/2)
		within := 0
		hardErr := []float64{}
		for i, q := range train {
			d := dst.distance(q.p) * tr.Scale
			fwd = append(fwd, d)
			if hard[i] {
				hardErr = append(hardErr, d)
			}
			k := symbolsCell(q.p, o.Cell)
			byCell[k] = append(byCell[k], d/tr.Scale)
			if d <= o.GoalMM {
				within++
			}
		}
		for _, q := range areaPoints(dst.t, o.Samples/2, 99131) {
			rev = append(rev, sourceTree.distance(q.p)*tr.Scale)
		}
		f, b := stats(fwd), stats(rev)
		high := stats(hardErr).P95
		crossings := dst.crossings()
		top := TopologyOf(m.Position, m.Index)
		t.cells = map[[3]int]DistStats{}
		worst := 0.
		for k, ds := range byCell {
			if len(ds) >= 12 {
				v := stats(ds)
				t.cells[k] = v
				worst = max(worst, v.P95*tr.Scale)
				if v.P95*tr.Scale > o.GoalMM {
					t.record.ResidualCells++
				}
			}
		}
		n := 0
		for _, c := range t.recipe.Curves {
			n += len(c.Controls)
		}
		size := candidateBytes(t.recipe, cfg)
		goal := f.P95 <= o.GoalMM && b.P95 <= o.GoalMM && worst <= o.GoalMM && high <= o.GoalMM && crossings == 0 && top.Boundary == 0 && top.NonManifold == 0 && top.Degenerate == 0 && top.DuplicateFaces == 0
		score := (f.P95+b.P95+worst+high*.7)/o.GoalMM + .01*float64(top.Boundary) + 1.*float64(top.NonManifold+top.Degenerate+top.DuplicateFaces+crossings) + .05*math.Log1p(float64(size)/1024)
		t.record.Metrics = SymbolicMetrics{ForwardP95: f.P95, ReverseP95: b.P95, WorstCellP95: worst, HighCurvatureP95: high, Crossings: crossings, Coverage: float64(within) / float64(len(train)), Score: score, Bytes: size, Curves: len(t.recipe.Curves), Controls: n, Triangles: m.Triangles, Topology: top, WithinGoal: goal}
		return t
	}
	run := func(batch []symbolicTrial, prepare func(symbolicTrial) symbolicTrial) []symbolicTrial {
		results := make([]symbolicTrial, len(batch))
		queue := make(chan int)
		var wg sync.WaitGroup
		for i := 0; i < min(o.Workers, len(batch)); i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := range queue {
					results[j] = eval(prepare(batch[j]))
				}
			}()
		}
		for j := range batch {
			queue <- j
		}
		close(queue)
		wg.Wait()
		return results
	}
	// Stage 1: distinct plane families and oblique frames. They produce complete
	// candidate recipes and send results to a common deterministic ledger.
	angles := []Vec{{0, 0, 0}, {15, 0, 0}, {30, 30, 30}, {0, 30, 0}}
	seed := make([]symbolicTrial, len(angles)+2)
	for i := range seed {
		seed[i].record = SymbolicCandidate{ID: fmt.Sprintf("seed-%02d", i), Specialist: "oriented-sections"}
	}
	seed[4].record.Specialist = "cross-section-families-xy"
	seed[5].record.Specialist = "cross-section-families-xz"
	var base Recipe
	base, _, e = MeasureSurfacePrecision(measured, o.Spacing, 110, o.CurveTolerance)
	if e != nil {
		return SymbolicSearchResult{}, e
	}
	pool = run(seed, func(t symbolicTrial) symbolicTrial {
		var i int
		fmt.Sscanf(t.record.ID, "seed-%d", &i)
		r := base
		if i > 0 && i < 4 {
			var err error
			r, _, err = MeasureOriented(measured, o.Spacing, o.CurveTolerance, angles[i])
			if err != nil {
				t.record.Error = err.Error()
				return t
			}
		}
		if i >= 4 {
			r.Curves = nil
			for _, c := range base.Curves {
				if (i == 4 && c.Axis != 2) || (i == 5 && c.Axis != 1) {
					r.Curves = append(r.Curves, c)
				}
			}
		}
		t.recipe = QuantizeRecipe(r, 256, 1024)
		return t
	})
	// Stages 2-4: retain a population; share residual evidence and mutate.
	// Every candidate is preserved in the ledger, including failed hypotheses.
	for round := 1; round <= o.Rounds; round++ {
		front := symbolicFrontier(pool)
		if len(front) == 0 {
			break
		}
		// Retain alternative hypotheses even if dominated, for different local
		// strengths; ensure a distinct donor remains available.
		ranked := append([]symbolicTrial{}, pool...)
		sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].record.Metrics.Score < ranked[j].record.Metrics.Score })
		for _, v := range ranked {
			if len(front) >= o.Beam {
				break
			}
			if v.record.Error != "" || v.record.DuplicateOf != "" {
				continue
			}
			found := false
			for _, f := range front {
				if f.record.ID == v.record.ID {
					found = true
				}
			}
			if !found {
				front = append(front, v)
			}
		}
		if len(front) < 2 {
			break
		}
		front = front[:min(len(front), o.Beam)]
		var batch []symbolicTrial
		for i, a := range front {
			b := front[(i+1)%len(front)]
			for _, mode := range []string{"residual-migration", "regional-crossover", "compression", "residual-new-sections", "crease-guided", "plane-guided", "mirror-prediction"} {
				r := symbolicMutation(a, b, o, tr.Scale, mode)
				if mode == "residual-new-sections" {
					r = symbolicNewSections(a, sourceMesh, o)
				}
				if mode == "crease-guided" {
					r = symbolicFeatureSections(a, sourceMesh, creasePaths, o, tr.Scale)
				}
				if mode == "plane-guided" {
					r = symbolicFeatureSections(a, sourceMesh, planePaths, o, tr.Scale)
				}
				if mode == "mirror-prediction" && len(symmetry.StrictPairs) > 0 {
					r = symbolicMirror(a, sourceTree, symmetry.Plane, o, tr.Scale)
				}
				if mode == "mirror-prediction" && len(symmetry.StrictPairs) == 0 {
					continue
				}
				if len(r.Curves) == 0 || (len(r.Curves) == len(a.recipe.Curves) && mode != "regional-crossover") {
					continue
				}
				batch = append(batch, symbolicTrial{record: SymbolicCandidate{ID: fmt.Sprintf("r%02d-%s-%s", round, a.record.ID, mode), Parent: a.record.ID + " + " + b.record.ID, Specialist: mode, Round: round}, recipe: r})
			}
		}
		if len(batch) == 0 {
			break
		}
		fingerprint := func(r Recipe) string {
			h := sha256.New()
			_ = EncodeDeshimator(h, r, cfg)
			return fmt.Sprintf("%x", h.Sum(nil))
		}
		known := map[string]symbolicTrial{}
		for _, v := range pool {
			if v.record.Error == "" && v.record.DuplicateOf == "" {
				known[fingerprint(v.recipe)] = v
			}
		}
		pending := map[string]string{}
		var unique, duplicates []symbolicTrial
		for _, v := range batch {
			k := fingerprint(v.recipe)
			if old, ok := known[k]; ok {
				v.record.DuplicateOf = old.record.ID
				v.record.Metrics = old.record.Metrics
				duplicates = append(duplicates, v)
				continue
			}
			if id, ok := pending[k]; ok {
				v.record.DuplicateOf = id
				duplicates = append(duplicates, v)
				continue
			}
			pending[k] = v.record.ID
			unique = append(unique, v)
		}
		evaluated := run(unique, func(t symbolicTrial) symbolicTrial { return t })
		winnersByID := map[string]SymbolicCandidate{}
		for _, v := range evaluated {
			winnersByID[v.record.ID] = v.record
		}
		for i, v := range duplicates {
			if old, ok := winnersByID[v.record.DuplicateOf]; ok {
				duplicates[i].record.Metrics = old.Metrics
				duplicates[i].record.Error = old.Error
			}
		}
		pool = append(pool, evaluated...)
		pool = append(pool, duplicates...)
	}
	front := symbolicFrontier(pool)
	if len(front) == 0 {
		return SymbolicSearchResult{}, fmt.Errorf("no viable candidates")
	}
	winner := front[0]
	out := SymbolicSearchResult{Winner: winner.record.ID, Recipe: winner.recipe, Mesh: winner.mesh, Config: cfg, TestGoalMM: o.GoalMM, MirrorEvidence: symmetry}
	for _, x := range pool {
		out.Candidates = append(out.Candidates, x.record)
	}
	for _, x := range front {
		out.Frontier = append(out.Frontier, x.record.ID)
	}
	// Preserve a bounded subset of nondominated recipes, not just their IDs.
	out.FrontierRecipes = map[string]Recipe{}
	for _, x := range front[:min(len(front), o.Beam)] {
		out.FrontierRecipes[x.record.ID] = x.recipe
	}
	// Evaluate in native units, including WithinHalf statistic, and on wholly
	// separate area samples. No final-test data feed back into the search.
	nativeSrc := src
	nativeSrc.Position = append([]float64(nil), src.Position...)
	for i, x := range nativeSrc.Position {
		nativeSrc.Position[i] = x*tr.Scale + tr.Center[i%3]
	}
	independent := func(m Mesh) (DetailReport, float64) {
		q := m
		q.Position = append([]float64(nil), m.Position...)
		RestoreCoordinates(&q, cfg)
		report := ValidateDetail(nativeSrc, q, o.Samples*2)
		dst := makeTree(q.Position, q.Index)
		n := 0
		points := areaPoints(sourceTree.t, o.Samples*2, 1777)
		for _, p := range points {
			if dst.distance(add(mul(p.p, tr.Scale), tr.Center)) <= o.GoalMM {
				n++
			}
		}
		return report, float64(n) / float64(len(points))
	}
	out.Test, out.TestCoverage = independent(winner.mesh)
	if pool[0].record.Error == "" {
		out.BaselineTest, out.BaselineCoverage = independent(pool[0].mesh)
	}
	worst := 0.
	for _, b := range out.Test.WorstBins {
		worst = max(worst, b.Stats.P95)
	}
	out.TestCrossings = Validate(src, nil, winner.mesh).Crossings
	out.GoalPassed = out.TestCrossings == 0 && winner.record.Metrics.WithinGoal && out.Test.Area.P95 <= o.GoalMM && out.Test.ReverseArea.P95 <= o.GoalMM && out.Test.HighCurvature.P95 <= o.GoalMM && worst <= o.GoalMM
	out.ElapsedMS = float64(time.Since(start)) / 1e6
	return out, nil
}
