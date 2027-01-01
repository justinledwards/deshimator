package solve

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"deshimator/research/holdouts/source-detail-bench/qa/audit"
)

// Comparison is downstream of discovery. Neither the section coordinates
// nor a baseline graph are ever supplied to the detector or its optimizer.
type SectionCheck struct {
	Travel        float64
	Side          int
	Before, After [2]sectionStats
}
type sectionStats struct{ Length, P95, P99, Max, Coverage float64 }

func written(dir string) (*mesh, *ShellEvidence, error) {
	var r Report
	d, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		return nil, nil, err
	}
	if err = json.Unmarshal(d, &r); err != nil {
		return nil, nil, err
	}
	if len(r.Parts) != 1 {
		return nil, nil, fmt.Errorf("whole-STL comparison requires a single shell part")
	}
	for _, c := range r.Parts {
		if c.Output == nil || c.Shell == nil {
			continue
		}
		info := c.Output.Mesh
		path := filepath.Join(dir, "exports", filepath.Base(info.Path))
		data, e := os.ReadFile(path)
		if e != nil {
			return nil, nil, e
		}
		if fmt.Sprintf("%x", sha256.Sum256(data)) != info.SHA256 {
			return nil, nil, fmt.Errorf("changed export %s", path)
		}
		m, e := audit.Load(path)
		return m, c.Shell, e
	}
	return nil, nil, fmt.Errorf("expected a shell discovery in %s", dir)
}

type window struct{ left, right, bottom, top float64 }
type cutLines [][2]V

// Uniform length weights on exact triangle/plane intersections. Only
// restrict the query points to the window, never their nearest neighbors.
func sectionError(a, b cutLines, w window, goal float64) (sectionStats, error) {
	var probes []sample
	for _, seg := range a {
		d := sub(seg[1], seg[0])
		length := norm(d)
		if length == 0 {
			continue
		}
		n := 1 + int(length/goal)
		for j := range n {
			p := add(seg[0], mul(d, (float64(j)+.5)/float64(n)))
			if p[1] < w.left || p[1] > w.right || p[2] < w.bottom || p[2] > w.top {
				continue
			}
			best := math.Inf(1)
			for _, other := range b {
				v := sub(other[1], other[0])
				x := sub(p, other[0])
				t := max(0, min(1, dot(x, v)/max(1e-30, dot(v, v))))
				dist := sub(x, mul(v, t))
				best = min(best, dot(dist, dist))
			}
			probes = append(probes, sample{dist: math.Sqrt(best), weight: length / float64(n)})
		}
	}
	if len(probes) == 0 || len(b) == 0 {
		return sectionStats{}, fmt.Errorf("no section evidence inside measurement window")
	}
	s := statistics(probes, goal)
	return sectionStats{s.Area, s.P95, s.P99, s.Max, s.Coverage}, nil
}

// Clip in the same physical window used for sampling, so the SVG also
// works in renderers that ignore clipPath. Keep the original for QA.
func (w window) clip(a, b V) (V, V, bool) {
	lo, hi := 0., 1.
	d := sub(b, a)
	for i, ends := range [][2]float64{{w.left, w.right}, {w.bottom, w.top}} {
		v := a[i+1]
		if d[i+1] == 0 {
			if v < ends[0] || v > ends[1] {
				return V{}, V{}, false
			}
			continue
		}
		x, y := (ends[0]-v)/d[i+1], (ends[1]-v)/d[i+1]
		lo, hi = max(lo, min(x, y)), min(hi, max(x, y))
	}
	return add(a, mul(d, lo)), add(a, mul(d, hi)), lo < hi
}

func CompareWritten(path, before, after, out string, stations []float64) error {
	if len(stations) == 0 || len(stations) > 10 || out == "" {
		return fmt.Errorf("supply 1 to 10 projected travel positions and an output directory")
	}
	for _, s := range stations {
		if math.IsNaN(s) || math.IsInf(s, 0) {
			return fmt.Errorf("expected finite travel positions")
		}
	}
	stock, err := audit.Load(path)
	if err != nil {
		return err
	}
	if stock.Triangles == 0 || stock.ExtentDiameter() <= 0 {
		return fmt.Errorf("expected a nonempty three-dimensional reference")
	}
	a, h, err := written(before)
	if err != nil {
		return err
	}
	b, _, err := written(after)
	if err != nil {
		return err
	}
	if len(h.Sections) == 0 {
		return fmt.Errorf("no measured stations")
	}
	if err = os.Mkdir(out, 0755); err != nil {
		return err
	}
	f := frame{h.Origin, h.Basis[0], h.Basis[1], h.Basis[2]}
	var geometry [3][]facet
	for k, m := range []*mesh{stock, a, b} {
		geometry[k] = make([]facet, m.Triangles)
		for i := range m.Triangles {
			for j, v := range m.Idx[3*i : 3*i+3] {
				geometry[k][i][j] = f.local(point(m, v))
			}
		}
	}
	var svg strings.Builder
	width := 500 * len(stations)
	fmt.Fprintf(&svg, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="875"><rect width="100%%" height="100%%" fill="#0c1929"/><g font-family="Arial" fill="#c9dbee" font-size="17"><text x="24" y="36" font-size="23">Written STL sections</text><text x="24" y="68" fill="#f4f6ff">Stock</text><text x="116" y="68" fill="#ff756d">Baseline</text><text x="238" y="68" fill="#43dfbd">New fit</text>`, width)
	goal := stock.ExtentDiameter() * .00015334
	var checks []SectionCheck
	for col, at := range stations {
		x := at - dot(h.Origin, f.u)
		seed := h.Sections[0]
		for _, s := range h.Sections {
			if math.Abs(x-s.X) < math.Abs(seed.X-x) {
				seed = s
			}
		}
		for k := range 2 {
			r := seed.Sides[k]
			height := r.Lip[2] - r.Shoulder[2]
			right := math.Abs(r.OuterLip[1])
			w := window{max(0, right-1.4*height), right + .3*height, r.Lip[2] - 1.22*height, r.Lip[2] + .23*height}
			if height <= 0 {
				return fmt.Errorf("no rail support at %g", at)
			}
			scale := min(440/(w.right-w.left), 300/(w.top-w.bottom))
			var lines [3]cutLines
			xx, yy := float64(500*col+30), float64(128+(1-k)*392)
			fmt.Fprintf(&svg, `<text x="%g" y="%g">Travel %.3g mm  ·  side %+d</text><rect x="%g" y="%g" width="440" height="300" fill="#16283c"/>`, xx, yy-13, at, 2*k-1, xx, yy)
			svg.WriteString(`<g fill="none" stroke-linecap="round">`)
			for j, g := range geometry {
				lines[j] = railSegments(g, x, k)
				fmt.Fprintf(&svg, `<path stroke="%s" stroke-width="%g" d="`, []string{"#f4f6ff", "#ff756d", "#43dfbd"}[j], []float64{4, 2.1, 1.8}[j])
				for i := range lines[j] {
					for q := range 2 {
						p := &lines[j][i][q]
						p[1] = math.Abs(p[1])
					}
					from, to, ok := w.clip(lines[j][i][0], lines[j][i][1])
					if !ok {
						continue
					}
					for q, p := range []V{from, to} {
						fmt.Fprintf(&svg, "%s%.3f %.3f ", []string{"M", "L"}[q], xx+scale*(p[1]-w.left), yy+scale*(w.top-p[2]))
					}
				}
				svg.WriteString(`"/>`)
			}
			c := SectionCheck{Travel: at, Side: 2*k - 1}
			for j, d := range []*[2]sectionStats{&c.Before, &c.After} {
				d[0], err = sectionError(lines[0], lines[j+1], w, goal)
				if err != nil {
					return err
				}
				d[1], err = sectionError(lines[j+1], lines[0], w, goal)
				if err != nil {
					return err
				}
			}
			checks = append(checks, c)
			fmt.Fprintf(&svg, `</g><text x="%g" y="%g" font-size="15">P95  %.4f / %.4f  to  %.4f / %.4f mm</text>`, xx, yy+25, c.Before[0].P95, c.Before[1].P95, c.After[0].P95, c.After[1].P95)
		}
	}
	svg.WriteString("</g></svg>")
	if err = write(filepath.Join(out, "sections.json"), checks); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(out, "sections.svg"), []byte(svg.String()), 0644); err != nil {
		return err
	}
	areas := struct {
		Tolerance     float64
		Before, After [2]Direction
	}{Tolerance: stock.Diag * .0012}
	for j, d := range []*[2]Direction{&areas.Before, &areas.After} {
		m := []*mesh{a, b}[j]
		d[0], _, err = measureSide(stock, m, "", areas.Tolerance, nil)
		if err != nil {
			return err
		}
		d[1], _, err = measureSide(m, stock, "", areas.Tolerance, nil)
		if err != nil {
			return err
		}
	}
	if err = write(filepath.Join(out, "stock.json"), areas); err != nil {
		return err
	}
	return signedViews(out, stock, a, b, f, goal)
}
