package solve

import (
	"fmt"
	"math"
	"strings"

	ir "deshimator/research/cadir"
)

func loopAreaVec(pts []V) V {
	var a V
	for i := range pts {
		a = add(a, cross(pts[i], pts[(i+1)%len(pts)]))
	}
	return mul(a, .5)
}

func reverseLoopInPlace(pts []V) {
	for i, j := 0, len(pts)-1; i < j; i, j = i+1, j-1 {
		pts[i], pts[j] = pts[j], pts[i]
	}
}

// loopSketch emits one planar outer loop with optional holes as a native
// sketch face. The caller has already oriented the loops for +N.
func (b *builder) loopSketch(key string, outer []V, holes [][]V) ID {
	s := &ir.Sketch{}
	add := func(points []V, prefix string) ir.Loop {
		var ids []ID
		for i, q := range points {
			id := ID(fmt.Sprintf("%s-h%d", prefix, i))
			s.Handles = append(s.Handles, ir.Handle{ID: id, Position: q})
			ids = append(ids, id)
		}
		curves := make([]ir.Curve, len(points))
		for i := range points {
			curves[i] = ir.Curve{
				ID: ID(fmt.Sprintf("%s-c%d", prefix, i)), Kind: ir.LineCurve,
				Handles: []ID{ids[i], ids[(i+1)%len(points)]},
			}
		}
		return ir.Loop{ID: ID(prefix), Curves: curves}
	}
	s.Outer = add(outer, "outer")
	for i, h := range holes {
		s.Holes = append(s.Holes, add(h, fmt.Sprintf("hole%d", i)))
	}
	return b.push(key, ir.Node{Kind: ir.SketchOp, Sketch: s})
}

// subtypePatchSolid builds one native local patch from a frozen accepted
// subtype winner: a fitted-surface slab offset along the fitted normal, trimmed
// by the measured parent boundary prism with a native intersection, then
// classified fill/cut against the coarse ruled hull.
func (p *part) subtypePatchSolid(b *builder, base coarseBase, c subtypeChart, index int) (ID, string, string, error) {
	if c.frame == nil || c.winner == nil {
		return "", "", "", fmt.Errorf("missing frozen frame or winner")
	}
	faces := c.faces
	if len(faces) == 0 {
		faces = regionFaces(p, c.region)
	}
	if len(faces) == 0 {
		return "", "", "", fmt.Errorf("region has no measured faces")
	}
	outside := 0
	marginSum := 0.
	for _, fi := range faces {
		a, bb, cc := p.m.Triangle(fi)
		cent := mul(add(add(V(a), V(bb)), V(cc)), 1.0/3)
		m := base.signedMargin(cent)
		marginSum += m
		if m > 0 {
			outside++
		}
	}
	frac := float64(outside) / float64(len(faces))
	margin := marginSum / float64(len(faces))
	mode := ""
	switch {
	case frac >= .65:
		mode = "fill"
	case frac <= .35:
		mode = "cut"
	default:
		return "", "", "", fmt.Errorf("mixed fill/cut sign (%.2f outside, margin %.3f)", frac, margin)
	}

	umin, umax := math.Inf(1), math.Inf(-1)
	vmin, vmax := math.Inf(1), math.Inf(-1)
	for _, fi := range faces {
		for k := 0; k < 3; k++ {
			u, v, _ := subtypeFrameCoordinates(c.frame, point(p.m, p.m.Idx[3*fi+k]))
			umin, umax = min(umin, u), max(umax, u)
			vmin, vmax = min(vmin, v), max(vmax, v)
		}
	}
	if !(umax > umin && vmax > vmin) {
		return "", "", "", fmt.Errorf("degenerate fitted chart extent")
	}
	mu, mv := .01*(umax-umin), .01*(vmax-vmin)
	umin, umax, vmin, vmax = umin-mu, umax+mu, vmin-mv, vmax+mv
	// Interpolate the fitted height field with degree-one skins at a finer
	// grid. The previous cubic B-spline control net only approximated the
	// samples and produced dense, sampling-sensitive booleans; degree-one
	// skins pass through every fitted sample.
	const nu, nv = 21, 21
	type sample struct {
		p, n V
		f    float64
	}
	grid := make([][]sample, nu)
	fmin, fmax := math.Inf(1), math.Inf(-1)
	for i := 0; i < nu; i++ {
		grid[i] = make([]sample, nv)
		u := umin + (umax-umin)*float64(i)/float64(nu-1)
		for j := 0; j < nv; j++ {
			v := vmin + (vmax-vmin)*float64(j)/float64(nv-1)
			pt, nn, f, ok := subtypeSurfacePoint(c.frame, c.kind, c.winner.Coefficients, u, v)
			if !ok {
				return "", "", "", fmt.Errorf("cannot evaluate subtype winner %s", c.kind)
			}
			grid[i][j] = sample{pt, nn, f}
			fmin, fmax = min(fmin, f), max(fmax, f)
		}
	}
	// Determine the outward normal sign from the measured faces, then follow
	// the fitted normal field.
	var meanMeasured V
	areaSum := 0.
	for _, fi := range faces {
		w := p.m.Areas[fi]
		meanMeasured = add(meanMeasured, mul(V(p.m.Normals[fi]), w))
		areaSum += w
	}
	if areaSum > 0 {
		meanMeasured = unit(meanMeasured)
	}
	var meanFitted V
	for i := range grid {
		for j := range grid[i] {
			meanFitted = add(meanFitted, grid[i][j].n)
		}
	}
	meanFitted = unit(meanFitted)
	sign := 1.
	if dot(meanFitted, meanMeasured) < 0 {
		sign = -1
	}
	thickness := p.scale * .08
	outer := make([][]V, nu)
	inner := make([][]V, nu)
	for i := 0; i < nu; i++ {
		outer[i] = make([]V, nv)
		inner[i] = make([]V, nv)
		for j := 0; j < nv; j++ {
			g := grid[i][j]
			nn := mul(g.n, sign)
			outer[i][j] = g.p
			if mode == "fill" {
				inner[i][j] = sub(g.p, mul(nn, thickness))
			} else {
				inner[i][j] = sub(g.p, mul(nn, p.scale*.001))
				outer[i][j] = add(g.p, mul(nn, thickness))
			}
		}
	}
	key := fmt.Sprintf("subtype-%d", index)
	slab := b.gridSkinLinear(key+"-slab", inner, outer)

	loops, err := faceSetBoundaryLoops(p, faces)
	if err != nil {
		return "", "", "", err
	}
	U, Vv, N := frameVec(c.frame.U), frameVec(c.frame.V), frameVec(c.frame.N)
	depth := make([]int, len(loops))
	for i := range loops {
		for j := range loops {
			if i != j && polygonContains2D(loops[i][0], loops[j], U, Vv) {
				depth[i]++
			}
		}
	}
	z0 := fmin - 2*thickness/c.frame.Scale - .05
	z1 := fmax + 2*thickness/c.frame.Scale + .05
	var outerLoop []V
	var holes [][]V
	for i, l := range loops {
		plane := make([]V, len(l))
		for k, q := range l {
			u, v, _ := subtypeFrameCoordinates(c.frame, q)
			plane[k] = add(frameVec(c.frame.Origin), mul(add(add(mul(U, u), mul(Vv, v)), mul(N, z0)), c.frame.Scale))
		}
		if depth[i] == 0 {
			if outerLoop != nil {
				return "", "", "", fmt.Errorf("multiple outer boundary loops")
			}
			if dot(loopAreaVec(plane), N) < 0 {
				reverseLoopInPlace(plane)
			}
			outerLoop = plane
		} else {
			if dot(loopAreaVec(plane), N) > 0 {
				reverseLoopInPlace(plane)
			}
			holes = append(holes, plane)
		}
	}
	if outerLoop == nil {
		return "", "", "", fmt.Errorf("no outer parent boundary loop")
	}
	face := b.loopSketch(key+"-boundary", outerLoop, holes)
	prism := b.extrude(key+"-prism", face, mul(N, (z1-z0)*c.frame.Scale))
	trimmed := b.boolean(key+"-trim", ir.CommonOp, slab, prism)
	idInfo := fmt.Sprintf("region%d", c.region)
	if c.subpatch > 0 {
		idInfo = fmt.Sprintf("region%d/sub%d", c.region, c.subpatch)
	}
	if c.split != "" {
		idInfo += "/" + c.split
	}
	secInfo := "sec-probe-unavailable"
	if probe, perr := subtypeChartSectionProbe(p, c); perr == nil {
		secInfo = probe.info()
	}
	info := fmt.Sprintf("%s/%s/area%.1f/cover%.2f/conf%.3f/heldP95%.4g/max%.4g/normal%.3f/%s/outside%.2f/margin%.3f/thick%.2f/loops%d/%s", idInfo, c.kind, c.area, c.coverage, c.confidence, c.heldOutP95, c.maxError, c.normalAgreement, mode, frac, margin, thickness, len(loops), secInfo)
	return trimmed, mode, info, nil
}

// subtypePatchHullLoft uses the frozen whole-region fitted subtype charts as
// the prioritized local native route. It never refits or invents a frame.
func (p *part) subtypePatchHullLoft() (ir.Graph, error) {
	if p.subtypePatches <= 0 {
		return ir.Graph{}, fmt.Errorf("subtype patch budget is zero")
	}
	if p.report == nil {
		return ir.Graph{}, fmt.Errorf("no measured regions")
	}
	base, err := p.coarseHullBase()
	if err != nil {
		return ir.Graph{}, err
	}
	charts := subtypeCharts(p)
	if len(charts) == 0 {
		return ir.Graph{}, fmt.Errorf("no single-chart frozen subtype winners")
	}
	if len(charts) > p.subtypePatches {
		charts = charts[:p.subtypePatches]
	}
	sourceCharts := len(charts)
	// Mixed charts are split at the measured coarse-hull sign boundary; each
	// pure-sign component keeps the frozen winner and is composed as fill/cut.
	var parts []subtypeChart
	for _, c := range charts {
		parts = append(parts, p.splitChartAtParentSign(base, c)...)
	}
	charts = parts
	body := base.solid
	detail := make([]string, 0, len(charts))
	for i, c := range charts {
		trimmed, mode, info, err := p.subtypePatchSolid(base.b, base, c, i)
		if err != nil {
			return ir.Graph{}, fmt.Errorf("subtype patch %d region %d: %w", i, c.region, err)
		}
		key := fmt.Sprintf("subtype-%d", i)
		if mode == "fill" {
			body = base.b.boolean(key+"-fill", ir.UnionOp, body, trimmed)
		} else {
			body = base.b.boolean(key+"-cut", ir.CutOp, body, trimmed)
		}
		detail = append(detail, info)
	}
	base.b.g.Assembly.Parts[0].Family = "subtype-patch-hull"
	if len(base.b.g.Layers) > 0 {
		base.b.g.Layers[0].Name = "subtype-patch-hull"
	}
	g := base.b.finish(body, p.scale*1e-5, .05)
	summary := fmt.Sprintf("coarse measured hull refined by %d frozen surface-subtype charts (whole-region and subpatch) selected from %d source charts, split into %d measured-sign components at the parent sign boundary. Each component evaluates Neon's accepted measured winner in its frame, trims the fitted-surface slab to its measured face-set boundary by native intersection, and composes by signed fill/cut. Charts: %s.", len(charts), sourceCharts, len(charts), strings.Join(detail, "; "))
	g.Questions = append(g.Questions,
		ir.Question{ID: p.id + "-coarse", Feature: base.solid, Status: "ambiguous", Summary: base.summary},
		ir.Question{ID: p.id + "-subtype-hull", Feature: body, Status: "ambiguous", Summary: summary},
		ir.Question{ID: p.id + "-subtype-evidence", Status: "ambiguous", Summary: base.evidence},
	)
	return g, nil
}
