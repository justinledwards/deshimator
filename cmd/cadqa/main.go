// Command cadqa is a repeatable visual and numeric QA pass for one source
// component and one emitted candidate. It is deliberately separate from the
// deterministic solver: it never feeds geometry back into discovery.
//
// It renders matched orthographic source/candidate views, source-surface signed
// nearest distance (red proud, blue recessed), directional normal deviation,
// measured patch/crease boundary overlays, and writes numeric residual clusters
// keyed by measured regions and spatial cells. The authoritative native audit
// remains report.json; these numbers are centroid diagnostics for directing
// local feature work.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"deshimator/research/holdouts/source-detail-bench/qa/audit"
	mf "meshfeatures"
)

type v3 = audit.V

func add(a, b v3) v3         { return v3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b v3) v3         { return v3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func mul(a v3, s float64) v3 { return v3{a[0] * s, a[1] * s, a[2] * s} }
func dot(a, b v3) float64    { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b v3) v3 {
	return v3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a v3) float64 { return math.Sqrt(dot(a, a)) }
func unit(a v3) v3 {
	if l := length(a); l > 0 {
		return mul(a, 1/l)
	}
	return v3{}
}
func maxf(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
func minf(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
func clamp01(v float64) float64       { return minf(1, maxf(0, v)) }
func clamp(v, lo, hi float64) float64 { return minf(hi, maxf(lo, v)) }

// ---- component selection -------------------------------------------------

func components(m *audit.Mesh) []*audit.Mesh {
	n := len(m.Pos) / 3
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			parent[rb] = ra
		}
	}
	for i := 0; i < m.Triangles; i++ {
		a, b, c := m.Idx[3*i], m.Idx[3*i+1], m.Idx[3*i+2]
		union(a, b)
		union(b, c)
	}
	type group struct {
		tris []int
		area float64
	}
	groups := map[int]*group{}
	for i := 0; i < m.Triangles; i++ {
		r := find(m.Idx[3*i])
		g := groups[r]
		if g == nil {
			g = &group{}
			groups[r] = g
		}
		g.tris = append(g.tris, i)
		g.area += m.Areas[i]
	}
	list := make([]*group, 0, len(groups))
	for _, g := range groups {
		list = append(list, g)
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].area != list[j].area {
			return list[i].area > list[j].area
		}
		return list[i].tris[0] < list[j].tris[0]
	})
	out := make([]*audit.Mesh, 0, len(list))
	for _, g := range list {
		remap := map[int]int{}
		pos := make([]float64, 0, len(g.tris)*9)
		idx := make([]int, 0, len(g.tris)*3)
		for _, t := range g.tris {
			for k := 0; k < 3; k++ {
				v := m.Idx[3*t+k]
				if _, ok := remap[v]; !ok {
					remap[v] = len(pos) / 3
					pos = append(pos, m.Pos[3*v], m.Pos[3*v+1], m.Pos[3*v+2])
				}
				idx = append(idx, remap[v])
			}
		}
		out = append(out, audit.Indexed(pos, idx))
	}
	return out
}

// ---- views and rasterization --------------------------------------------

type viewSpec struct {
	Name string
	Cam  v3 // direction from the scene center toward the camera
}

type frame struct {
	towardCam, right, up, center v3
	scale, x0, y0                float64
	iw, ih                       int
	diag                         float64
}

func makeFrame(spec viewSpec, center v3, lo, hi v3, iw, ih int, margin float64) frame {
	forward := unit(mul(spec.Cam, -1))
	upHint := v3{0, 0, 1}
	if math.Abs(dot(forward, upHint)) > .95 {
		upHint = v3{0, 1, 0}
	}
	right := unit(cross(forward, upHint))
	up := unit(cross(right, forward))
	fr := frame{towardCam: unit(spec.Cam), right: right, up: up, center: center, iw: iw, ih: ih}
	diag := length(sub(hi, lo))
	fr.diag = diag
	xlo, xhi := math.Inf(1), math.Inf(-1)
	ylo, yhi := math.Inf(1), math.Inf(-1)
	for i := 0; i < 8; i++ {
		p := v3{}
		for k := 0; k < 3; k++ {
			if i&(1<<k) != 0 {
				p[k] = hi[k]
			} else {
				p[k] = lo[k]
			}
		}
		q := sub(p, center)
		x, y := dot(q, right), dot(q, up)
		xlo, xhi = minf(xlo, x), maxf(xhi, x)
		ylo, yhi = minf(ylo, y), maxf(yhi, y)
	}
	dx, dy := maxf(xhi-xlo, 1e-9), maxf(yhi-ylo, 1e-9)
	availW, availH := float64(iw)-2*margin, float64(ih)-2*margin
	fr.scale = math.Min(availW/dx, availH/dy)
	fr.x0 = float64(iw) / 2
	fr.y0 = float64(ih) / 2
	return fr
}

func (f frame) project(p v3) (x, y, depth float64) {
	q := sub(p, f.center)
	x = f.x0 + dot(q, f.right)*f.scale
	y = f.y0 - dot(q, f.up)*f.scale
	depth = dot(q, f.towardCam)
	return
}

type edgeKind uint8

const (
	edgeRegion edgeKind = iota + 1
	edgeCrease
)

type edge struct {
	a, b v3
	kind edgeKind
}

func edgeColor(k edgeKind) color.RGBA {
	if k == edgeCrease {
		return color.RGBA{255, 150, 25, 255}
	}
	return color.RGBA{40, 220, 255, 255}
}

var background = color.RGBA{17, 22, 28, 255}

type colorFn func(tri int, shade float64) color.RGBA

func render(m *audit.Mesh, fr frame, col colorFn, edges []edge, drawEdges bool) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, fr.iw, fr.ih))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = background.R, background.G, background.B, 255
	}
	zbuf := make([]float64, fr.iw*fr.ih)
	for i := range zbuf {
		zbuf[i] = math.Inf(-1)
	}
	l1 := unit(add(add(mul(fr.towardCam, .70), mul(fr.right, .45)), mul(fr.up, .55)))
	l2 := unit(add(add(mul(fr.towardCam, .45), mul(fr.right, -.55)), mul(fr.up, -.25)))
	w, h := fr.iw, fr.ih
	for i := 0; i < m.Triangles; i++ {
		if !(m.Areas[i] > 0) {
			continue
		}
		n := m.Normals[i]
		a, b, c := m.Triangle(i)
		ax, ay, ad := fr.project(a)
		bx, by, bd := fr.project(b)
		cx, cy, cd := fr.project(c)
		area2 := (bx-ax)*(cy-ay) - (cx-ax)*(by-ay)
		if math.Abs(area2) < 1e-9 {
			continue
		}
		minx := int(math.Floor(minf(ax, minf(bx, cx))))
		maxx := int(math.Ceil(maxf(ax, maxf(bx, cx))))
		miny := int(math.Floor(minf(ay, minf(by, cy))))
		maxy := int(math.Ceil(maxf(ay, maxf(by, cy))))
		if maxx < 0 || minx >= w || maxy < 0 || miny >= h {
			continue
		}
		minx, maxx = max(0, minx), min(w-1, maxx)
		miny, maxy = max(0, miny), min(h-1, maxy)
		shade := .30 + .52*maxf(0, dot(n, l1)) + .20*maxf(0, dot(n, l2))
		if shade > 1.08 {
			shade = 1.08
		}
		colr := col(i, shade)
		for py := miny; py <= maxy; py++ {
			fy := float64(py) + .5
			for px := minx; px <= maxx; px++ {
				fx := float64(px) + .5
				w0 := ((bx-fx)*(cy-fy) - (cx-fx)*(by-fy)) / area2
				w1 := ((cx-fx)*(ay-fy) - (ax-fx)*(cy-fy)) / area2
				w2 := 1 - w0 - w1
				if w0 < -1e-6 || w1 < -1e-6 || w2 < -1e-6 {
					continue
				}
				depth := w0*ad + w1*bd + w2*cd
				off := py*w + px
				if depth > zbuf[off] {
					zbuf[off] = depth
					o := off * 4
					img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = colr.R, colr.G, colr.B, 255
				}
			}
		}
	}
	if drawEdges {
		overlayEdges(img, zbuf, fr, edges)
	}
	return img
}

func overlayEdges(img *image.RGBA, zbuf []float64, fr frame, edges []edge) {
	tol := .0008 * fr.diag
	w, h := fr.iw, fr.ih
	blend := func(px, py int, depth float64, c color.RGBA, a float64) {
		if px < 0 || py < 0 || px >= w || py >= h {
			return
		}
		off := py*w + px
		if depth < zbuf[off]-tol {
			return
		}
		o := off * 4
		omega := a
		img.Pix[o] = uint8(float64(img.Pix[o])*(1-omega) + float64(c.R)*omega)
		img.Pix[o+1] = uint8(float64(img.Pix[o+1])*(1-omega) + float64(c.G)*omega)
		img.Pix[o+2] = uint8(float64(img.Pix[o+2])*(1-omega) + float64(c.B)*omega)
	}
	for _, e := range edges {
		ax, ay, ad := fr.project(e.a)
		bx, by, bd := fr.project(e.b)
		dx, dy := bx-ax, by-ay
		steps := int(math.Ceil(math.Hypot(dx, dy)*2)) + 1
		c := edgeColor(e.kind)
		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			x := ax + dx*t
			y := ay + dy*t
			d := ad + (bd-ad)*t
			px := int(math.Floor(x))
			py := int(math.Floor(y))
			for oy := 0; oy <= 1; oy++ {
				for ox := 0; ox <= 1; ox++ {
					blend(px+ox, py+oy, d, c, .82)
				}
			}
		}
	}
}

func downsample(src *image.RGBA, ss int) *image.RGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := sw/ss, sh/ss
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var r, g, b float64
			for oy := 0; oy < ss; oy++ {
				for ox := 0; ox < ss; ox++ {
					o := ((y*ss+oy)*sw + x*ss + ox) * 4
					r += float64(src.Pix[o])
					g += float64(src.Pix[o+1])
					b += float64(src.Pix[o+2])
				}
			}
			n := float64(ss * ss)
			o := (y*dw + x) * 4
			dst.Pix[o] = uint8(r / n)
			dst.Pix[o+1] = uint8(g / n)
			dst.Pix[o+2] = uint8(b / n)
			dst.Pix[o+3] = 255
		}
	}
	return dst
}

func sheet(path string, rows, cols, pw, ph int, panels []*image.RGBA) error {
	const gap = 4
	w := cols*pw + (cols-1)*gap
	h := rows*ph + (rows-1)*gap
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 8, 10, 13, 255
	}
	for i, p := range panels {
		x0 := (i % cols) * (pw + gap)
		y0 := (i / cols) * (ph + gap)
		for y := 0; y < ph && y < p.Bounds().Dy(); y++ {
			for x := 0; x < pw && x < p.Bounds().Dx(); x++ {
				o := (y*p.Bounds().Dx() + x) * 4
				d := ((y0+y)*w + x0 + x) * 4
				copy(img.Pix[d:d+3], p.Pix[o:o+3])
			}
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}

// ---- color maps ----------------------------------------------------------

func lerpColor(a, b color.RGBA, t float64) color.RGBA {
	t = clamp01(t)
	return color.RGBA{
		uint8(float64(a.R)*(1-t) + float64(b.R)*t),
		uint8(float64(a.G)*(1-t) + float64(b.G)*t),
		uint8(float64(a.B)*(1-t) + float64(b.B)*t),
		255,
	}
}

func signedColor(e, scale float64) color.RGBA {
	if scale <= 0 {
		return color.RGBA{220, 220, 220, 255}
	}
	white := color.RGBA{232, 232, 232, 255}
	if e >= 0 {
		return lerpColor(white, color.RGBA{240, 35, 20, 255}, e/scale)
	}
	return lerpColor(white, color.RGBA{25, 65, 240, 255}, -e/scale)
}

func deviationColor(deg, scale float64) color.RGBA {
	if scale <= 0 {
		return color.RGBA{40, 190, 90, 255}
	}
	t := clamp01(deg / scale)
	if t < .5 {
		return lerpColor(color.RGBA{35, 190, 85, 255}, color.RGBA{250, 215, 35, 255}, t*2)
	}
	return lerpColor(color.RGBA{250, 215, 35, 255}, color.RGBA{235, 35, 30, 255}, (t-.5)*2)
}

func shaded(base color.RGBA) colorFn {
	return func(_ int, shade float64) color.RGBA {
		return color.RGBA{
			uint8(clamp(float64(base.R)*shade, 0, 255)),
			uint8(clamp(float64(base.G)*shade, 0, 255)),
			uint8(clamp(float64(base.B)*shade, 0, 255)),
			255,
		}
	}
}

// ---- residual evidence ---------------------------------------------------

type weighted struct {
	v, w float64
}

func wquantile(s []weighted, q float64) float64 {
	if len(s) == 0 {
		return 0
	}
	cp := append([]weighted(nil), s...)
	sort.SliceStable(cp, func(i, j int) bool { return cp[i].v < cp[j].v })
	total := 0.
	for _, p := range cp {
		total += p.w
	}
	if total <= 0 {
		return cp[len(cp)-1].v
	}
	cum := 0.
	for _, p := range cp {
		cum += p.w
		if cum >= q*total {
			return p.v
		}
	}
	return cp[len(cp)-1].v
}

type regionStat struct {
	ID            int        `json:"id"`
	Surface       string     `json:"surface"`
	Feature       string     `json:"feature,omitempty"`
	Area          float64    `json:"area"`
	Triangles     int        `json:"triangles"`
	Lo            [3]float64 `json:"min"`
	Hi            [3]float64 `json:"max"`
	MeanSigned    float64    `json:"meanSignedDistance"`
	MeanAbs       float64    `json:"meanAbsDistance"`
	P95Abs        float64    `json:"p95AbsDistance"`
	MaxAbs        float64    `json:"maxAbsDistance"`
	P95NormalDeg  float64    `json:"p95NormalDeviationDeg"`
	ErrorIntegral float64    `json:"errorIntegral"`
	ErrorShare    float64    `json:"errorShare"`
}

type cellStat struct {
	Grid          [3]int     `json:"gridCell"`
	Lo            [3]float64 `json:"min"`
	Hi            [3]float64 `json:"max"`
	Area          float64    `json:"area"`
	MeanSigned    float64    `json:"meanSignedDistance"`
	MeanAbs       float64    `json:"meanAbsDistance"`
	P95Abs        float64    `json:"p95AbsDistance"`
	MaxAbs        float64    `json:"maxAbsDistance"`
	MeanNormalDeg float64    `json:"meanNormalDeviationDeg"`
	P95NormalDeg  float64    `json:"p95NormalDeviationDeg"`
	ErrorIntegral float64    `json:"errorIntegral"`
	ErrorShare    float64    `json:"errorShare"`
	TopRegions    []string   `json:"topRegions"`
}

type surfaceStat struct {
	Surface       string  `json:"surface"`
	Regions       int     `json:"regions"`
	Area          float64 `json:"area"`
	ErrorIntegral float64 `json:"errorIntegral"`
	ErrorShare    float64 `json:"errorShare"`
	MeanAbs       float64 `json:"meanAbsDistance"`
	MeanSigned    float64 `json:"meanSignedDistance"`
}

type qaReport struct {
	Source             string             `json:"source"`
	Candidate          string             `json:"candidate"`
	SourceComponents   int                `json:"sourceComponents"`
	SelectedComponent  int                `json:"selectedComponent"`
	SourceTriangles    int                `json:"sourceTriangles"`
	CandidateTriangles int                `json:"candidateTriangles"`
	SourceArea         float64            `json:"sourceArea"`
	CandidateArea      float64            `json:"candidateArea"`
	BBoxMin            [3]float64         `json:"bboxMin"`
	BBoxMax            [3]float64         `json:"bboxMax"`
	SourceToCandidate  map[string]any     `json:"sourceToCandidate"`
	ColorScales        map[string]float64 `json:"colorScales"`
	Surfaces           []surfaceStat      `json:"surfaces"`
	Regions            []regionStat       `json:"topRegions"`
	SpatialClusters    []cellStat         `json:"topSpatialClusters"`
	Images             map[string]string  `json:"images"`
	Notes              []string           `json:"notes"`
}

func main() {
	source := flag.String("source", "", "source STL (may contain multiple connected components)")
	candidate := flag.String("candidate", "", "candidate STL for one component")
	outDir := flag.String("out", "", "directory for images and clusters.json")
	component := flag.Int("component", 0, "source connected component by descending area, 0-based")
	views := flag.String("views", "three-quarter:1,-1,0.8;side:1,0,0;top:0,0,1", "semicolon-separated name:dx,dy,dz camera directions")
	panelW := flag.Int("width", 420, "panel width in pixels")
	panelH := flag.Int("height", 320, "panel height in pixels")
	topRegions := flag.Int("top-regions", 60, "measured regions to report")
	topCells := flag.Int("top-cells", 20, "spatial grid clusters to report")
	gridN := flag.Int("grid", 8, "spatial grid resolution")
	flag.Parse()
	if *source == "" || *candidate == "" || *outDir == "" {
		fmt.Fprintln(os.Stderr, "usage: cadqa -source src.stl -candidate cand.stl -out dir")
		os.Exit(2)
	}
	if err := run(*source, *candidate, *outDir, *component, *views, *panelW, *panelH, *topRegions, *topCells, *gridN); err != nil {
		fmt.Fprintln(os.Stderr, "cadqa:", err)
		os.Exit(1)
	}
}

func run(source, candidate, outDir string, component int, viewsFlag string, panelW, panelH, topRegions, topCells, gridN int) error {
	srcAll, err := audit.Load(source)
	if err != nil {
		return err
	}
	cand, err := audit.Load(candidate)
	if err != nil {
		return err
	}
	comps := components(srcAll)
	if len(comps) == 0 {
		return fmt.Errorf("source has no components")
	}
	if component < 0 || component >= len(comps) {
		return fmt.Errorf("component %d out of range (source has %d)", component, len(comps))
	}
	src := comps[component]
	srcRegions, regErr := mf.Analyze(src.Pos, src.Idx, mf.Options{})
	if regErr != nil {
		fmt.Fprintf(os.Stderr, "cadqa: region segmentation unavailable: %v\n", regErr)
		srcRegions = nil
	}
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return err
	}

	// Source-surface signed nearest distance and normal deviation.
	errAt := make([]float64, src.Triangles)
	devAt := make([]float64, src.Triangles)
	srcNorm := make([]v3, src.Triangles)
	srcCent := make([]v3, src.Triangles)
	candTree := cand.Tree()
	var allAbs, allDev, allSigned []weighted
	maxAbs := 0.
	for i := 0; i < src.Triangles; i++ {
		a, b, c := src.Triangle(i)
		cent := mul(add(add(a, b), c), 1.0/3)
		n := src.Normals[i]
		srcNorm[i], srcCent[i] = n, cent
		d, j, p := candTree.Nearest(cent)
		s := d
		if dot(sub(p, cent), n) < 0 {
			s = -d
		}
		errAt[i] = s
		cn := cand.Normals[j]
		ang := math.Acos(clamp(dot(n, cn), -1, 1)) * 180 / math.Pi
		devAt[i] = ang
		if src.Areas[i] > 0 {
			allAbs = append(allAbs, weighted{math.Abs(s), src.Areas[i]})
			allSigned = append(allSigned, weighted{s, src.Areas[i]})
			allDev = append(allDev, weighted{ang, src.Areas[i]})
		}
		maxAbs = maxf(maxAbs, math.Abs(s))
	}
	absP95 := wquantile(allAbs, .95)
	absP99 := wquantile(allAbs, .99)
	signedDec := wquantile(allSigned, .95)
	devP95 := wquantile(allDev, .95)
	devP99 := wquantile(allDev, .99)
	errScale := maxf(absP99, 1e-9)
	devScale := maxf(devP99, 1e-9)
	totalArea, totalErr := 0., 0.
	for i := 0; i < src.Triangles; i++ {
		if src.Areas[i] > 0 {
			totalArea += src.Areas[i]
			totalErr += src.Areas[i] * math.Abs(errAt[i])
		}
	}

	// Region-level clusters from the measured source patches.
	var regions []regionStat
	surf := map[string]*surfaceStat{}
	if srcRegions != nil {
		type agg struct {
			area, sAbs, sSigned, sNorm, sSq, maxAbs float64
			n                                       int
			samples                                 []weighted
		}
		aggs := map[int]*agg{}
		for i := 0; i < src.Triangles; i++ {
			r := -1
			if i < len(srcRegions.FaceRegion) {
				r = srcRegions.FaceRegion[i]
			}
			if r < 0 || i >= src.Triangles {
				continue
			}
			a := aggs[r]
			if a == nil {
				a = &agg{}
				aggs[r] = a
			}
			w := src.Areas[i]
			a.area += w
			a.sAbs += w * math.Abs(errAt[i])
			a.sSigned += w * errAt[i]
			a.sNorm += w * devAt[i]
			a.sSq += w * errAt[i] * errAt[i]
			a.maxAbs = maxf(a.maxAbs, math.Abs(errAt[i]))
			a.n++
			a.samples = append(a.samples, weighted{math.Abs(errAt[i]), w})
		}
		for id, r := range srcRegions.Regions {
			a := aggs[id]
			if a == nil || a.area <= 0 {
				continue
			}
			rs := regionStat{
				ID: id, Surface: r.Surface, Feature: r.Feature, Area: a.area,
				Triangles: a.n, Lo: [3]float64{r.Min[0], r.Min[1], r.Min[2]},
				Hi:         [3]float64{r.Max[0], r.Max[1], r.Max[2]},
				MeanSigned: a.sSigned / a.area, MeanAbs: a.sAbs / a.area,
				P95Abs: wquantile(a.samples, .95), MaxAbs: a.maxAbs,
				P95NormalDeg:  a.sNorm / a.area,
				ErrorIntegral: a.sAbs, ErrorShare: 0,
			}
			if totalErr > 0 {
				rs.ErrorShare = a.sAbs / totalErr
			}
			regions = append(regions, rs)
			ss := surf[r.Surface]
			if ss == nil {
				ss = &surfaceStat{Surface: r.Surface}
				surf[r.Surface] = ss
			}
			ss.Regions++
			ss.Area += a.area
			ss.ErrorIntegral += a.sAbs
		}
	}
	sort.SliceStable(regions, func(i, j int) bool {
		if regions[i].ErrorIntegral != regions[j].ErrorIntegral {
			return regions[i].ErrorIntegral > regions[j].ErrorIntegral
		}
		return regions[i].ID < regions[j].ID
	})
	surfaces := make([]surfaceStat, 0, len(surf))
	for _, s := range surf {
		if s.Area > 0 {
			s.MeanAbs = s.ErrorIntegral / s.Area
			if totalErr > 0 {
				s.ErrorShare = s.ErrorIntegral / totalErr
			}
		}
		surfaces = append(surfaces, *s)
	}
	sort.SliceStable(surfaces, func(i, j int) bool {
		if surfaces[i].ErrorIntegral != surfaces[j].ErrorIntegral {
			return surfaces[i].ErrorIntegral > surfaces[j].ErrorIntegral
		}
		return surfaces[i].Surface < surfaces[j].Surface
	})

	// Spatial cluster grid.
	n := max(1, gridN)
	lo, hi := src.Lo, src.Hi
	cellArea := [3]float64{}
	for k := 0; k < 3; k++ {
		cellArea[k] = (hi[k] - lo[k]) / float64(n)
		if cellArea[k] <= 0 {
			cellArea[k] = 1
		}
	}
	type cellAgg struct {
		area, sAbs, sSigned, sNorm float64
		maxAbs                     float64
		samples, devSamples        []weighted
		regions                    map[int]float64
	}
	cells := map[[3]int]*cellAgg{}
	for i := 0; i < src.Triangles; i++ {
		w := src.Areas[i]
		if !(w > 0) {
			continue
		}
		var key [3]int
		for k := 0; k < 3; k++ {
			key[k] = int(math.Floor((srcCent[i][k] - lo[k]) / cellArea[k]))
			key[k] = max(0, min(n-1, key[k]))
		}
		a := cells[key]
		if a == nil {
			a = &cellAgg{regions: map[int]float64{}}
			cells[key] = a
		}
		a.area += w
		a.sAbs += w * math.Abs(errAt[i])
		a.sSigned += w * errAt[i]
		a.sNorm += w * devAt[i]
		a.maxAbs = maxf(a.maxAbs, math.Abs(errAt[i]))
		a.samples = append(a.samples, weighted{math.Abs(errAt[i]), w})
		a.devSamples = append(a.devSamples, weighted{devAt[i], w})
		if srcRegions != nil && i < len(srcRegions.FaceRegion) && srcRegions.FaceRegion[i] >= 0 {
			a.regions[srcRegions.FaceRegion[i]] += w
		}
	}
	clusters := make([]cellStat, 0, len(cells))
	for key, a := range cells {
		if a.area <= 0 {
			continue
		}
		cs := cellStat{
			Grid: key,
			Area: a.area, MeanSigned: a.sSigned / a.area, MeanAbs: a.sAbs / a.area,
			MaxAbs: a.maxAbs, ErrorIntegral: a.sAbs,
			P95Abs: wquantile(a.samples, .95), MeanNormalDeg: a.sNorm / a.area,
			P95NormalDeg: wquantile(a.devSamples, .95),
		}
		if totalErr > 0 {
			cs.ErrorShare = a.sAbs / totalErr
		}
		for k := 0; k < 3; k++ {
			cs.Lo[k] = lo[k] + cellArea[k]*float64(key[k])
			cs.Hi[k] = lo[k] + cellArea[k]*float64(key[k]+1)
		}
		type rp struct {
			id   int
			area float64
		}
		var rps []rp
		for id, ar := range a.regions {
			rps = append(rps, rp{id, ar})
		}
		sort.SliceStable(rps, func(i, j int) bool {
			if rps[i].area != rps[j].area {
				return rps[i].area > rps[j].area
			}
			return rps[i].id < rps[j].id
		})
		for i := 0; i < len(rps) && i < 4; i++ {
			cs.TopRegions = append(cs.TopRegions, fmt.Sprintf("%d:%.0f%%", rps[i].id, 100*rps[i].area/a.area))
		}
		clusters = append(clusters, cs)
	}
	sort.SliceStable(clusters, func(i, j int) bool {
		if clusters[i].ErrorIntegral != clusters[j].ErrorIntegral {
			return clusters[i].ErrorIntegral > clusters[j].ErrorIntegral
		}
		for k := 0; k < 3; k++ {
			if clusters[i].Grid[k] != clusters[j].Grid[k] {
				return clusters[i].Grid[k] < clusters[j].Grid[k]
			}
		}
		return false
	})

	// Feature boundary edges: measured region boundaries and sharp creases.
	edges := boundaryEdges(src, srcRegions)
	// Camera views.
	var specs []viewSpec
	for _, part := range strings.Split(viewsFlag, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, dir, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		var x, y, z float64
		if _, err := fmt.Sscanf(dir, "%g,%g,%g", &x, &y, &z); err != nil {
			return fmt.Errorf("invalid view %q: %w", part, err)
		}
		if length(v3{x, y, z}) == 0 {
			return fmt.Errorf("zero camera direction in %q", part)
		}
		specs = append(specs, viewSpec{Name: name, Cam: v3{x, y, z}})
	}
	if len(specs) == 0 {
		return fmt.Errorf("no views")
	}
	center := v3{}
	for k := 0; k < 3; k++ {
		l, h := lo[k], hi[k]
		if cand.Lo[k] < l {
			l = cand.Lo[k]
		}
		if cand.Hi[k] > h {
			h = cand.Hi[k]
		}
		center[k] = (l + h) / 2
	}
	uLo := v3{minf(lo[0], cand.Lo[0]), minf(lo[1], cand.Lo[1]), minf(lo[2], cand.Lo[2])}
	uHi := v3{maxf(hi[0], cand.Hi[0]), maxf(hi[1], cand.Hi[1]), maxf(hi[2], cand.Hi[2])}
	const ss = 2
	iw, ih := panelW*ss, panelH*ss
	frames := make([]frame, len(specs))
	for i, s := range specs {
		frames[i] = makeFrame(s, center, uLo, uHi, iw, ih, 10*ss)
	}
	srcBase := shaded(color.RGBA{190, 196, 204, 255})
	candBase := shaded(color.RGBA{150, 184, 220, 255})
	srcSigned := func(i int, shade float64) color.RGBA {
		return dim(signedColor(errAt[i], errScale), .40+.60*shade)
	}
	srcDev := func(i int, shade float64) color.RGBA {
		return dim(deviationColor(devAt[i], devScale), .40+.60*shade)
	}
	// views.png: source then candidate, one column per view.
	var viewPanels []*image.RGBA
	for _, sp := range specs {
		_ = sp
	}
	for r := 0; r < 2; r++ {
		for i := range specs {
			var m *audit.Mesh
			var cf colorFn
			if r == 0 {
				m, cf = src, srcBase
			} else {
				m, cf = cand, candBase
			}
			viewPanels = append(viewPanels, downsample(render(m, frames[i], cf, nil, false), ss))
		}
	}
	if err := sheet(filepath.Join(outDir, "views.png"), 2, len(specs), panelW, panelH, viewPanels); err != nil {
		return err
	}
	// residuals.png: signed distance then normal deviation, on the source surface.
	var resPanels []*image.RGBA
	for r := 0; r < 2; r++ {
		for i := range specs {
			cf := srcSigned
			if r == 1 {
				cf = srcDev
			}
			resPanels = append(resPanels, downsample(render(src, frames[i], cf, nil, false), ss))
		}
	}
	if err := sheet(filepath.Join(outDir, "residuals.png"), 2, len(specs), panelW, panelH, resPanels); err != nil {
		return err
	}
	// boundaries.png: source and candidate with source-derived boundaries projected.
	var bndPanels []*image.RGBA
	for r := 0; r < 2; r++ {
		for i := range specs {
			m, cf := src, srcBase
			if r == 1 {
				m, cf = cand, candBase
			}
			bndPanels = append(bndPanels, downsample(render(m, frames[i], cf, edges, true), ss))
		}
	}
	if err := sheet(filepath.Join(outDir, "boundaries.png"), 2, len(specs), panelW, panelH, bndPanels); err != nil {
		return err
	}

	rep := qaReport{
		Source: source, Candidate: candidate, SourceComponents: len(comps), SelectedComponent: component,
		SourceTriangles: src.Triangles, CandidateTriangles: cand.Triangles,
		SourceArea: src.Topology().SurfaceArea, CandidateArea: cand.Topology().SurfaceArea,
		BBoxMin: [3]float64{src.Lo[0], src.Lo[1], src.Lo[2]}, BBoxMax: [3]float64{hi[0], hi[1], hi[2]},
		ColorScales: map[string]float64{"signedP99Abs": errScale, "normalP99Deg": devScale},
		Surfaces:    surfaces,
		Images: map[string]string{
			"views.png":      "rows: source,candidate; columns: " + viewNames(specs),
			"residuals.png":  "rows: signed distance (red proud, blue recessed), normal deviation; columns: " + viewNames(specs),
			"boundaries.png": "rows: source+measured patch/crease overlay, candidate+source-derived overlay; columns: " + viewNames(specs),
		},
		Notes: []string{
			"Diagnostic centroid samples, not the authoritative native audit. Native validity and P95 remain in report.json.",
			"Signed distance is measured at source triangle centroids along the source normal. Normal deviation is unsigned.",
			"Patch boundaries and regions come from generic meshfeatures analysis of the selected source component.",
		},
	}
	rep.SourceToCandidate = map[string]any{
		"p50Abs": wquantile(allAbs, .50), "p90Abs": wquantile(allAbs, .90), "p95Abs": absP95, "p99Abs": absP99,
		"maxAbs": maxAbs, "meanSigned": wmean(allSigned), "p95NormalDeg": devP95, "p95AbsSignedDirection": signedDec,
	}
	if len(regions) > topRegions {
		regions = regions[:topRegions]
	}
	rep.Regions = regions
	if len(clusters) > topCells {
		clusters = clusters[:topCells]
	}
	rep.SpatialClusters = clusters
	if srcRegions != nil {
		rep.Notes = append(rep.Notes, fmt.Sprintf("Regions: %d; regions above use measured surface/feature labels and area-keyed region IDs.", len(srcRegions.Regions)))
	}
	b, _ := json.MarshalIndent(rep, "", "  ")
	if err := os.WriteFile(filepath.Join(outDir, "clusters.json"), append(b, '\n'), 0644); err != nil {
		return err
	}
	fmt.Printf("cadqa: source %d tris (component %d of %d), candidate %d tris\n", src.Triangles, component, len(comps), cand.Triangles)
	fmt.Printf("cadqa: P95 |source->candidate| %.4g, P99 %.4g, max %.4g; normal P95 %.3g deg\n", absP95, absP99, maxAbs, devP95)
	fmt.Printf("cadqa: wrote %s\n", outDir)
	return nil
}

func viewNames(specs []viewSpec) string {
	names := make([]string, len(specs))
	for i, s := range specs {
		names[i] = s.Name
	}
	return strings.Join(names, ", ")
}

func dim(c color.RGBA, f float64) color.RGBA {
	return color.RGBA{
		uint8(clamp(float64(c.R)*f, 0, 255)),
		uint8(clamp(float64(c.G)*f, 0, 255)),
		uint8(clamp(float64(c.B)*f, 0, 255)),
		255,
	}
}

func wmean(s []weighted) float64 {
	total, sum := 0., 0.
	for _, p := range s {
		total += p.w
		sum += p.w * p.v
	}
	if total <= 0 {
		return 0
	}
	return sum / total
}

func boundaryEdges(m *audit.Mesh, report *mf.Report) []edge {
	if report == nil {
		return nil
	}
	type ek struct{ a, b int }
	type info struct {
		faces   [2]int
		regions [2]int
		n       int
	}
	emap := map[ek]*info{}
	for i := 0; i < m.Triangles; i++ {
		if i >= len(report.FaceRegion) {
			break
		}
		r := report.FaceRegion[i]
		var ids [3]int
		for k := 0; k < 3; k++ {
			ids[k] = m.Idx[3*i+k]
		}
		for k := 0; k < 3; k++ {
			a, b := ids[k], ids[(k+1)%3]
			if a > b {
				a, b = b, a
			}
			key := ek{a, b}
			in := emap[key]
			if in == nil {
				in = &info{}
				emap[key] = in
			}
			if in.n < 2 {
				in.faces[in.n] = i
				in.regions[in.n] = r
			}
			in.n++
		}
	}
	set := map[ek]edgeKind{}
	for k, in := range emap {
		if in.n != 2 {
			continue
		}
		if in.regions[0] != in.regions[1] {
			set[k] = edgeRegion
		}
	}
	for _, e := range report.Edges {
		if e.Kind != "crease" {
			continue
		}
		if e.Face < 0 || e.Face >= m.Triangles {
			continue
		}
		k := e.Side % 3
		a := m.Idx[3*e.Face+k]
		b := m.Idx[3*e.Face+(k+1)%3]
		if a > b {
			a, b = b, a
		}
		set[ek{a, b}] = edgeCrease
	}
	out := make([]edge, 0, len(set))
	for k, kind := range set {
		out = append(out, edge{a: point(m, k.a), b: point(m, k.b), kind: kind})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].kind != out[j].kind {
			return out[i].kind > out[j].kind
		}
		if out[i].a != out[j].a {
			return out[i].a[0] < out[j].a[0] || out[i].a[0] == out[j].a[0] && out[i].a[1] < out[j].a[1]
		}
		return out[i].b[2] < out[j].b[2]
	})
	return out
}

func point(m *audit.Mesh, i int) v3 {
	return v3{m.Pos[3*i], m.Pos[3*i+1], m.Pos[3*i+2]}
}
