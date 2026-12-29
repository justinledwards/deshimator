package meshfeatures

import (
	"fmt"
	"math"
	"meshfeatures/forest"
	"slices"
)

// FeatureNames is the ordered schema of DescribePatch. There are no
// region labels, face IDs, world coordinates or part names in this vector.
func FeatureNames() []string {
	return []string{
		"normal_std_min", "normal_std_mid", "normal_std_max", "normal_mean_length", "normal_axial_mean",
		"position_std_min", "position_std_mid", "position_std_max", "normal_radial_alignment",
		"cylinder_error", "cone_error", "sphere_error", "torus_error",
		"perimeter_over_sqrt_area", "contact_fraction", "turn_mean", "turn_std", "turn_signed_mean",
		"turn_p10", "turn_p90", "neighbor_normal_length", "tangent_fraction", "tangent_normal_length",
		"boundary_axial_fraction", "area_over_extent_squared", "axial_tangency", "normal_anisotropy", "azimuth_coverage",
	}
}

// DescribePatch computes inference inputs directly from any proposed patch
// and its host mesh. Use it to train on independently labeled triangles.
func DescribePatch(position []float64, index, faces []int, opts Options) ([]float64, error) {
	m, err := newMesh(position, index, opts)
	if err != nil {
		return nil, err
	}
	if len(faces) == 0 {
		return nil, fmt.Errorf("empty face set")
	}
	for _, i := range faces {
		if i < 0 || i >= len(m.f) || m.FaceRegion[i] != unassigned {
			return nil, fmt.Errorf("invalid, degenerate or repeated patch face %d", i)
		}
		m.FaceRegion[i] = 0
	}
	return m.patch(faces).descriptor(), nil
}

// PredictPatch works on a caller-selected set of triangles and bypasses
// automatic segmentation and all contextual feature rules.
func PredictPatch(position []float64, index, faces []int, opts Options) (forest.Prediction, error) {
	values, err := DescribePatch(position, index, faces, opts)
	if err != nil {
		return forest.Prediction{}, err
	}
	return forest.DefaultCompact().Predict(values)
}

func (p patch) descriptor() []float64 {
	axes, varN := p.axes()
	var cov matrix
	p.samples(func(q Vec, w float64) { cov.outer(q, w) })
	frames, varX := cov.eigen()
	// Trace normalizes the coordinate scale independently of vertex order.
	scale := math.Sqrt(varX[0] + varX[1] + varX[2])
	spread := p.scale * scale
	std := func(x float64) float64 { return math.Sqrt(max(0, x)) }
	// RMS of alternative fits is continuous evidence, including rejected
	// hypotheses. One denotes a singular fit or residual above patch scale.
	errorOf := func(m *Model) float64 {
		if m == nil || m.Radius <= 0 {
			return 1
		}
		var e float64
		for _, i := range p.ids {
			f := &p.f[i]
			for _, v := range f.v {
				d, _ := m.residual(p.p[v])
				ratio := d / spread
				e += ratio * ratio * (f.area / p.area) / 3
			}
		}
		if !finite(e) {
			return 1
		}
		return min(1, std(e))
	}
	z := axes[0]
	type bend struct{ angle, w float64 }
	var turns []bend
	var perimeter, contact, mean, square, signed, smooth, axial, alignment, axialSmooth float64
	var nsum, tsum Vec
	for _, i := range p.ids {
		f := &p.f[i]
		mid := p.p[f.v[0]].add(p.p[f.v[1]]).add(p.p[f.v[2]]).mul(1. / 3)
		alignment += f.normal.dot(mid.sub(p.center)) * f.area / p.area / spread
		for k, j := range f.adj {
			if j >= 0 && p.FaceRegion[i] == p.FaceRegion[j] {
				continue
			}
			a, b := p.edge(i, k)
			d := b.sub(a)
			l := d.length()
			perimeter += l
			axial += math.Abs(d.dot(z))
			if j < 0 {
				continue
			}
			n := p.f[j].normal
			theta := angle(f.normal.dot(n)) / 180
			contact += l
			mean += theta * l
			square += theta * theta * l
			signed += math.Copysign(theta*l, d.dot(f.normal.cross(n)))
			nsum = nsum.add(n.mul(l))
			turns = append(turns, bend{theta, l})
			if theta < 1./12 {
				smooth += l
				axialSmooth += math.Abs(d.dot(z))
				tsum = tsum.add(n.mul(l))
			}
		}
	}
	div := func(x, y float64) float64 {
		if y > 0 {
			return x / y
		}
		return 0
	}
	slices.SortFunc(turns, func(a, b bend) int {
		if a.angle < b.angle {
			return -1
		}
		if a.angle > b.angle {
			return 1
		}
		return 0
	})
	quantile := func(q float64) float64 {
		target := q * contact
		for _, v := range turns {
			target -= v.w
			if target <= 0 {
				return v.angle
			}
		}
		return 0
	}
	avg := div(mean, contact)
	cylinder := p.revolved(z, false)
	coverage := 0.
	if cylinder != nil {
		coverage = p.sweep(cylinder) / 360
	}
	return []float64{
		std(varN[0]), std(varN[1]), std(varN[2]), p.normal.length(), math.Abs(p.normal.dot(z)),
		std(varX[0]) / scale, std(varX[1]) / scale, std(varX[2]) / scale, alignment,
		errorOf(cylinder), errorOf(p.revolved(z, true)), errorOf(p.sphere()), errorOf(p.torus(p.center, frames[0])),
		perimeter / math.Sqrt(p.area), div(contact, perimeter), avg, std(div(square, contact) - avg*avg), div(signed, contact),
		quantile(.10), quantile(.90), div(nsum.length(), contact), div(smooth, perimeter), div(tsum.length(), smooth),
		div(axial, perimeter), p.area / (spread * spread), div(axialSmooth, perimeter), div(std(varN[1]), std(varN[2])), coverage,
	}
}

func (m *mesh) predict(predict func([]float64) (forest.Prediction, error)) error {
	if m.Options.KeepDescriptors {
		m.DescriptorNames = FeatureNames()
	}
	groups := make([][]int, len(m.Regions))
	for i, id := range m.FaceRegion {
		if id >= 0 {
			groups[id] = append(groups[id], i)
		}
	}
	for id, faces := range groups {
		r := &m.Regions[id]
		if r.Surface == "unresolved" {
			continue
		}
		x := m.patch(faces).descriptor()
		if m.Options.KeepDescriptors {
			r.Descriptor = x
		}
		pred, err := predict(x)
		if err != nil {
			return fmt.Errorf("region %d: %w", id, err)
		}
		r.Prediction = &pred
	}
	return nil
}
