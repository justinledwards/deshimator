// Package proposallab contains the synthetic structural-proposal experiment.
// It is not linked into the runtime proposer.
package proposallab

import (
	"crypto/sha256"
	"encoding/binary"
	"math"
	"math/rand/v2"
	"slices"

	"meshfeatures/proposal"
)

type Split int

const (
	Training Split = iota
	Development
	Holdout
	Expansion
	Challenge
)

var seeds = [...]uint64{2074183, 3067229, 4187761, 5413963, 6502481}
var views = [...]string{"primary", "rotated_small", "rotated_large", "mirror"}
var scales = [...]float64{1, .001, 1000, 1}

const Parents = 1100
const DevParents = 120
const TestParents = 160

// Each adjacent pair of laws belongs to one split. Primitive equations
// persist across splits, while the trim laws, poses and instances change.
// For nonprimitives both the generating curves and trims change.
var lawNames = [proposal.Families][10]string{
	{"skew-sheet", "wavy-sheet", "scooped-sheet", "cubic-sheet", "scalloped-sheet", "notched-sheet", "edge-notch-plane", "ramp-plane", "two-lobe-plane", "parabolic-plane"},
	{"skew-cylinder", "wave-cylinder", "scooped-cylinder", "cubic-cylinder", "scalloped-cylinder", "notched-cylinder", "edge-notch-cylinder", "ramp-cylinder", "two-lobe-cylinder", "parabolic-cylinder"},
	{"skew-cone", "wave-cone", "scooped-cone", "cubic-cone", "scalloped-cone", "notched-cone", "edge-notch-cone", "ramp-cone", "two-lobe-cone", "parabolic-cone"},
	{"skew-sphere", "wave-sphere", "scooped-sphere", "cubic-sphere", "scalloped-sphere", "notched-sphere", "edge-notch-sphere", "ramp-sphere", "two-lobe-sphere", "parabolic-sphere"},
	{"skew-torus", "wave-torus", "scooped-torus", "cubic-torus", "scalloped-torus", "notched-torus", "edge-notch-torus", "ramp-torus", "two-lobe-torus", "parabolic-torus"},
	{"rail-skew", "rail-wave", "quartic-rail", "s-rail", "catenary-rail", "spiral-rail", "bowed-rail", "winding-rail", "zigzag-rail", "bent-orbit-rail"},
	{"wave-extrusion", "twisted-pair", "cubic-extrusion", "fan-ruling", "elliptic-extrusion", "helicoid-ruling", "arc-extrusion", "rotating-ruling", "power-extrusion", "skew-rail-ruling"},
	{"parabolic-hull", "oval-stations", "cosine-hull", "barrel-stations", "flared-hull", "tapered-stations", "displaced-hull", "bulged-stations", "rocker-hull", "eccentric-stations"},
	{"waves-and-peaks", "varying-tube", "ripples", "cubic-tube", "gaussian-field", "modulated-tube", "bent-graph", "variable-rail", "ripple-field", "narrowing-tube"},
	{"v-join", "shallow-arc", "kinked-join", "shallow-bowl", "double-join", "shallow-draft", "folded-join", "shallow-warp", "split-join", "shallow-saddle"},
}

type point [3]float64

func (p point) add(q point) point     { return point{p[0] + q[0], p[1] + q[1], p[2] + q[2]} }
func (p point) sub(q point) point     { return point{p[0] - q[0], p[1] - q[1], p[2] - q[2]} }
func (p point) scale(s float64) point { return point{s * p[0], s * p[1], s * p[2]} }
func (p point) dot(q point) float64   { return p[0]*q[0] + p[1]*q[1] + p[2]*q[2] }
func (p point) unit() point           { return p.scale(1 / math.Sqrt(p.dot(p))) }
func (p point) cross(q point) point {
	return point{p[1]*q[2] - p[2]*q[1], p[2]*q[0] - p[0]*q[2], p[0]*q[1] - p[1]*q[0]}
}

type source struct {
	points       []point
	idx, faces   []int
	key          [32]byte
	law          string
	kind, parent int
	split        Split
}

func sourceID(kind, parent int) uint64 { return uint64(parent)*proposal.Families + uint64(kind) }
func create(split Split, kind, parent int) source {
	id := sourceID(kind, parent)
	law := int(split)*2 + parent%2
	rng := rand.New(rand.NewPCG(seeds[split], id))
	uniform := func(a, b float64) float64 { return a + (b-a)*rng.Float64() }
	n, m := 10+rng.IntN(15), 5+rng.IntN(10)
	if rng.IntN(5) == 0 {
		n, m = 6+rng.IntN(6), 3+rng.IntN(5)
	}
	height := uniform(.16, 1.8)
	periodic := kind >= 1 && kind <= 4 && parent%8 < 2
	a, b, c := uniform(.26, .75), uniform(.15, .55), uniform(.08, .30)
	offset := uniform(-.3, .3)
	extent := uniform(.19, 2.95)
	width := uniform(.45, 1.35)
	major := uniform(1.5, 6)
	rad := uniform(.08, .28)
	draft := math.Pow(10, uniform(-1.82, -.23))
	if rng.IntN(2) == 0 {
		draft = -draft
	}
	turn := uniform(-.7, .7)
	// CAD exports often give straight generators only two sample rings.
	// The same thin-wall stress condition is crossed with each split's
	// own trim laws, noise, tessellations and independently sampled parts.
	thin := kind <= 2 && (parent/2)%5 == 0
	if thin {
		n, m = 4+rng.IntN(45), 1
		if kind == 0 && parent%3 == 0 {
			n = 1
		}
		height = math.Pow(10, uniform(-1.6, .65))
		if !periodic {
			extent = uniform(.14, 1.3)
		}
	}
	// Uniformly vary domain skew and corner treatment, including for
	// negative examples. IDs and sample counts never enter the forest.
	skew := uniform(.045, .20)
	trim := func(t float64) float64 {
		switch law {
		case 0:
			return t
		case 1:
			return math.Sin(2.9*t + .3)
		case 2:
			return .8 - t*t
		case 3:
			return t*t*t - .4*t
		case 4:
			return .64*math.Cos(4.7*t) + .26*math.Sin(2.1*t)
		case 5:
			return math.Abs(t-.15) - .6
		case 6:
			return .7*math.Abs(t+.38) - .5
		case 7:
			return .5*t - .3*math.Sin(4*t)
		case 8:
			return .55*math.Sin(5.5*t) + .26*math.Cos(3*t)
		default:
			return .5*t*t - .47*t
		}
	}
	// Mix nonuniform section radii on the same training rails as the
	// positive samples. Otherwise the rail itself reveals the label.
	trainMode := (parent / 2) % 6
	rail := func(t float64) point {
		if split == Training && (kind == 8 || kind == 5) {
			switch trainMode {
			case 0, 1:
				return point{t, a * t * t, offset * t}
			case 2, 3:
				return point{t, .65 * a * math.Sin(1.9*t), c * t * t}
			default:
				return point{math.Sin(1.5 * t), (.65 + a) * math.Cos(1.5*t), c*t*t + b*t}
			}
		}
		switch law {
		case 2:
			return point{t, b*t*t + .24*t*t*t*t, offset * t * t}
		case 3:
			return point{t, a * t * t * t * .6, c * t}
		case 4:
			return point{t, a * math.Cosh(1.3*t), c * t * t * t}
		case 5:
			u := 1.85 * t
			return point{math.Cos(u), math.Sin(u), (.34 + c) * u}
		case 6:
			return point{t, .32 * math.Cos((1.5+a)*t), b * t * t}
		case 7:
			u := (1.8 + b) * t
			return point{math.Sin(u), math.Cos(u), .5*t + .23*math.Sin(1.8*t)}
		case 8:
			return point{t, .22 * math.Sin(2.4*t), b * math.Cos(1.75*t+offset)}
		default:
			u := (1.4 + c) * t
			return point{math.Sin(u), (.8 + a) * math.Cos(u), b*t*t*t + .19*t}
		}
	}
	tube := func(u, v float64, variable bool) point {
		r := rad
		if variable {
			switch split {
			case Training:
				switch (parent / 12) % 4 {
				case 0:
					r *= 1 + .42*math.Sin(2.6*u+.2)
				case 1:
					r *= 1 + .28*u + .16*u*u
				case 2:
					r *= 1 + .48*u*u*u*u
				case 3:
					r *= 1 + .30*math.Sin(u*(2+2*a)+2*turn)
				}
			case Development:
				r *= 1 + .42*u*u*u
			case Holdout:
				r *= 1 + .38*math.Cos(3.6*u+offset)
			case Expansion:
				r *= 1 + .33*math.Sin(2.5*u+turn) + .14*u
			case Challenge:
				r *= 1 - .43*math.Tanh(2*u+offset)
			}
		}
		t := rail(u + 1e-5).sub(rail(u - 1e-5)).unit()
		e := t.cross(point{0, 0, 1}).unit()
		f := t.cross(e)
		sn, cs := math.Sincos(v*width + turn)
		return rail(u).add(e.scale(r * cs)).add(f.scale(r * sn))
	}
	surface := func(u, v float64) point {
		sweep := extent
		if periodic {
			sweep = math.Pi
		}
		sn, cs := math.Sincos(u * sweep)
		switch kind {
		case 0:
			return point{u, height * v, 0}
		case 1:
			return point{cs, sn, v * height}
		case 2:
			r := 1 + draft*v
			return point{r * cs, r * sn, v * height}
		case 3:
			z := .82*v*width + offset
			return point{math.Cos(z) * cs, math.Cos(z) * sn, math.Sin(z)}
		case 4:
			z := width*v + turn
			return point{(major + math.Cos(z)) * cs, (major + math.Cos(z)) * sn, math.Sin(z)}
		case 5:
			return tube(u, v, false)
		case 6:
			switch law {
			case 0:
				if trainMode < 2 {
					return point{math.Sin(1.1 * u), height * v, a*math.Cos(1.1*u) + .05*u*u*u}
				}
				return point{u, height * v, a*math.Sin(2.8*u) + c*u*u}
			case 1:
				if trainMode < 3 {
					return point{height * v * (1 + b*u), c*u + a*v*math.Sin(2*u), u + .12*v*u}
				}
				return point{u + .15*b*v*u, height * v, a*u*u + b*u*v + c*v*math.Cos(2.3*u)}
			case 2:
				return point{u, height * v, a*u*u + b*u*u*u}
			case 3:
				return point{u * (1 + .4*v), height * v, b*math.Cos(2*u) + c*v*math.Sin(3*u)}
			case 4:
				return point{math.Sin(u * 1.75), height * v, (1.45 + a) * math.Cos(u*1.75)}
			case 5:
				return point{v * height * math.Cos(u*1.7), v * height * math.Sin(u*1.7), u * a}
			case 6:
				// Generalized extrusions with wide, noncircular profiles.
				t := u * (1.3 + width*.85)
				return point{math.Sin(t) + offset*math.Cos(t), height * v, (.9+2*a)*math.Cos(t) + c*math.Sin(2*t)}
			case 7:
				// Two rails with independently changing ruling direction.
				t := (1.1 + width) * u
				return point{v*math.Cos(t)*height + b*u*u, v*math.Sin(t)*height + c*math.Cos(2*u), u*a + .1*v}
			case 8:
				// Superposed polynomial and nonpolynomial extruded graph.
				return point{u, v * height, a*math.Exp(1.3*u) + b*u*u*u*u}
			default:
				return point{u + .18*v*math.Sin(u*2), v * (height + .18*math.Cos(2.8*u)), a*math.Sin(2.1*u) + v*b*math.Sin(1.3*u+offset)}
			}
		case 7:
			if law%2 == 0 {
				// Stations along the keel. Reflection is a pose of this
				// same parent, never an independent training example.
				t := (v + 1.13) / 2.26
				var beam, rocker, flare float64
				switch split {
				case Training:
					beam = 1 - .64*u*u
					rocker = b * u * u
					flare = .18 + 1.2*t - .38*t*t
				case Development:
					beam = .68 + .29*math.Cos(2.4*u)
					rocker = a * math.Pow(u, 4)
					flare = .13 + math.Sin(1.32*t)
				case Holdout:
					beam = .91 - .35*u*u - .15*u*u*u - .16*math.Pow(u, 4)
					rocker = c*u*u + .27*math.Pow(u, 4)
					flare = .19 + 1.26*t - .63*t*t + .29*t*t*t
				case Expansion:
					beam = .78 + .13*math.Cos(3.1*u) - .11*u
					rocker = .13 * (u - offset) * (u - offset)
					flare = .13 + 1.4*t - .48*t*t
				case Challenge:
					beam = .43 + .53*(1-u*u)*(1+.18*u)
					rocker = .34 * math.Pow(math.Abs(u-offset), 2.7)
					flare = .09 + math.Sqrt(.06+t) - .08*t*t
				}
				return point{u * (2.2 + height), a*beam*flare + .04*t*t*math.Sin(2*u), rocker + t*(.6+b) + .13*t*u}
			}
			theta := v*width + turn*u
			w, h := 1+a*u*u, 1+b*math.Sin(2*u)
			if split == Training {
				switch trainMode {
				case 0, 1:
					w, h = 1-a*.63*u*u, 1-c*u*u+.17*u
				case 2, 3:
					w, h = 1+b*math.Sin(1.7*u), 1-.3*u*u+b*.25*u
				}
			}
			if split == Development {
				w, h = 1-.4*a*u*u, 1-.28*u*u
			}
			if split == Holdout {
				w, h = 1+a*.55*u, 1+b*math.Cos(2.5*u)+.12*u
			}
			if split == Expansion {
				w, h = 1-.35*u*u+c*u, 1+.14*math.Cos(3*u)-b*u
			}
			if split == Challenge {
				w, h = 1+c*math.Sin(2.3*u)+.13*u, 1-a*.45*u+.12*math.Cos(2*u)
			}
			return point{u * (1 + height), w*math.Cos(theta) + c*u*u, h * math.Sin(theta) * .65}
		case 8:
			if law%2 == 1 {
				return tube(u, v, true)
			}
			z := a*math.Sin(3*u+.2)*math.Cos(3.5*v) + b*math.Sin(2*u+v)
			if split == Training && trainMode < 3 {
				z = a/(1+10*((u+c)*(u+c)+(v+offset)*(v+offset))) + b*u*v*v + c*u*u*v
			}
			if split == Training && trainMode == 5 {
				z = a*math.Sin(5*u+v) + b*math.Sin(5*v-u) + .1*u*u
			}
			if split == Development {
				z = a*math.Cos(5*(u*u+v*v)) + b*u*v
			}
			if split == Holdout {
				z = a*math.Exp(-5*((u-offset)*(u-offset)+v*v)) - b*math.Exp(-10*((u+.45)*(u+.45)+(v-.39)*(v-.39))) + .2*u*v
			}
			if split == Expansion {
				z = a*math.Sin(3*u+.7*v)*math.Sin(3*v) + b*math.Cos(4*u-2*v)
			}
			if split == Challenge {
				z = b*math.Cos(4*u+3*v) + a*math.Sin(4*v-1.2*u) + c*u*v*v
			}
			return point{u, v * height, z}
		case 9:
			// No single clear solver: a crease crossing a proposed patch,
			// or a shallow curved signal of comparable size to its noise.
			z := a*math.Abs(u-offset+b*v) + turn*.15*u*u
			switch law {
			case 1:
				z = .0015 * a * u * u
			case 2:
				z = b*math.Abs(u+.3*v) + .09*v*v
			case 3:
				z = .001 * c * (u*u + v*v)
			case 4:
				z = .55*a*math.Abs(u+.4) + b*math.Abs(u-.4)
			case 5:
				z = .001 * a * u * u * (1 + v*.28)
			case 6:
				z = .45*math.Abs(v-u*.3) + a*.15*u*u
			case 7:
				z = .0006 * a * math.Cos(u*2.7) * v
			case 8:
				z = .65*math.Abs(v+.4*u-offset) + c*u*u
			case 9:
				z = .00055 * a * (v*v - u*u)
			}
			return point{u, v * height, z}
		}
		panic("invalid family")
	}
	s := source{kind: kind, parent: parent, law: lawNames[kind][law], split: split}
	jitter := uniform(.02, .28)
	var mean point
	stride := n + 1
	if periodic {
		stride = n
	}
	for j := 0; j <= m; j++ {
		for i := range stride {
			x, y := float64(i), float64(j)
			if i > 0 && i < n {
				x += uniform(-jitter, jitter)
			}
			if j > 0 && j < m {
				y += uniform(-jitter, jitter)
			}
			u, v := 2*x/float64(n)-1, 2*y/float64(m)-1
			if periodic {
				v = v*(1-skew) + skew*trim(math.Cos(math.Pi*u))
			} else {
				u, v = u*(1-skew*.6)+.5*skew*trim(v), v*(1-skew)+skew*trim(u)
			}
			p := surface(u, v)
			s.points = append(s.points, p)
			mean = mean.add(p)
		}
	}
	for j := range m {
		for i := range n {
			x0, x1 := j*stride+i, j*stride+(i+1)%stride
			x2, x3 := x1+stride, x0+stride
			if rng.IntN(2) == 0 {
				x0, x1, x2, x3 = x1, x2, x3, x0
			}
			s.idx = append(s.idx, x0, x1, x2, x0, x2, x3)
		}
	}
	mean = mean.scale(1 / float64(len(s.points)))
	var spread float64
	var dists []float64
	for _, p := range s.points {
		q := p.sub(mean)
		r2 := q.dot(q)
		spread += r2
		dists = append(dists, r2)
	}
	spread = math.Sqrt(spread / float64(len(s.points)))
	// Identify clean parents *before* noise, scale, pose or reflection.
	// Sorting normalized squared centroid distances ignores winding and
	// vertex order. The experiment fails on any repeated fingerprint.
	slices.Sort(dists)
	var buf []byte
	for _, d := range dists {
		buf = binary.LittleEndian.AppendUint64(buf, uint64(math.Round(1e9*d/(spread*spread))))
	}
	// Rectangles of any aspect have four equal centroid radii. Add
	// tr(C^2) of the normalized position covariance for that degeneracy.
	var cov [3][3]float64
	for _, v := range s.points {
		d := v.sub(mean).scale(1 / spread)
		for i := range 3 {
			for j := range 3 {
				cov[i][j] += d[i] * d[j] / float64(len(s.points))
			}
		}
	}
	var square float64
	for _, row := range cov {
		for _, x := range row {
			square += x * x
		}
	}
	buf = binary.LittleEndian.AppendUint64(buf, uint64(math.Round(1e9*square)))
	s.key = sha256.Sum256(buf)
	sigma := math.Pow(10, uniform(-5.8, -2.8))
	if rng.IntN(4) == 0 {
		sigma = 0
	}
	if thin && kind > 0 && rng.IntN(4) == 0 {
		sigma = uniform(.001, .006)
	}
	if kind == 9 && law%2 == 1 {
		sigma = uniform(.0003, .0016)
	}
	for j, p := range s.points {
		q := p.sub(mean).scale(1 / spread)
		for d := range 3 {
			q[d] += rng.NormFloat64() * sigma
		}
		s.points[j] = q
	}
	s.faces = make([]int, len(s.idx)/3)
	for j := range s.faces {
		s.faces[j] = j
	}
	return s
}

func (s source) pose(view int) ([]float64, []int) {
	rng := rand.New(rand.NewPCG(seeds[s.split]+uint64(100+view), sourceID(s.kind, s.parent)))
	side := 1.
	if view == 3 || ((s.split == Training || s.split == Expansion) && rng.IntN(2) == 0) {
		side = -1
	}
	vec := func() point { return point{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()} }
	x := vec().unit()
	y := x.cross(vec()).unit()
	z := x.cross(y)
	if view == 3 {
		// Apply a reflection in the same rigid frame as view zero.
		rng = rand.New(rand.NewPCG(seeds[s.split]+100, sourceID(s.kind, s.parent)))
		x = vec().unit()
		y = x.cross(vec()).unit()
		z = x.cross(y)
	}
	origin := vec().scale(6)
	scale := scales[view]
	if s.split == Training || s.split == Expansion {
		scale = math.Pow(10, 4*rng.Float64()-2)
	}
	p := make([]float64, 0, len(s.points)*3)
	for _, q := range s.points {
		v := origin.add(x.scale(q[0])).add(y.scale(q[1] * side)).add(z.scale(q[2])).scale(scale)
		p = append(p, v[:]...)
	}
	index := s.idx
	if side < 0 {
		index = slices.Clone(index)
		for i := 0; i < len(index); i += 3 {
			index[i+1], index[i+2] = index[i+2], index[i+1]
		}
	}
	return p, index
}
