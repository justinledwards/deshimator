package main

// Training labels come from the construction below. The segmenter,
// contextual rules and trained model are never called to create a label.

import (
	"math"
	"math/rand/v2"
	"meshfeatures"
)

var classes = []string{"plane", "chamfer", "fillet", "cylinder", "bore", "cone", "sphere", "torus", "freeform"}

type sample struct {
	p          []float64
	idx, faces []int
	rng        *rand.Rand
	held       bool
}
type point = meshfeatures.Vec
type pair = [2]float64

func (s *sample) uniform(a, b float64) float64 { return a + s.rng.Float64()*(b-a) }
func (s *sample) choose(n int) int             { return s.rng.IntN(n) }
func (s *sample) sign() float64 {
	if s.choose(2) == 0 {
		return -1
	}
	return 1
}

// grid triangulates a periodic or open parametric chart with random
// diagonals. first:last identifies the target bands; the rest are context.
func (s *sample) grid(cols, rows int, wrapU, wrapV bool, first, last int, fn func(int, int) point) {
	stride := cols + 1
	if wrapU {
		stride--
	}
	count := rows + 1
	if wrapV {
		count--
	}
	for j := range count {
		for i := range stride {
			p := fn(i, j)
			s.p = append(s.p, p[:]...)
		}
	}
	for j := range rows {
		for i := range cols {
			u := (i + 1) % stride
			v := (j + 1) % count
			a, b, c, d := i+j*stride, u+j*stride, u+v*stride, i+v*stride
			if s.choose(2) > 0 {
				a, b, c, d = b, c, d, a
			}
			if j >= first && j < last {
				n := len(s.idx) / 3
				s.faces = append(s.faces, n, n+1)
			}
			s.idx = append(s.idx, a, b, c, a, c, d)
		}
	}
}

func (s *sample) extrude(q []pair, start, end int, length float64) {
	n := 1 + s.choose(4)
	skew := 0.
	if s.held {
		skew = s.uniform(-.32, .32)
	}
	s.grid(n, len(q)-1, false, false, start, end, func(i, j int) point {
		p := q[j]
		return point{p[0], p[1], float64(i)/float64(n)*length + skew*p[0]}
	})
	// grid is ordered extrusion first. Choose both senses for blends.
	if s.sign() < 0 {
		s.reverse()
	}
}
func (s *sample) reverse() {
	for i := 0; i < len(s.idx); i += 3 {
		s.idx[i+1], s.idx[i+2] = s.idx[i+2], s.idx[i+1]
	}
}
func (s *sample) lathe(q []pair, start, end int) {
	n := 18 + s.choose(30)
	s.grid(n, len(q)-1, true, false, start, end, func(i, j int) point {
		a := 2 * math.Pi * float64(i) / float64(n)
		r, z := q[j][0], q[j][1]
		return point{r * math.Cos(a), r * math.Sin(a), z}
	})
}

func (s *sample) generate(kind string) {
	degree := math.Pi / 180
	height := s.uniform(1, 10)
	switch kind {
	case "chamfer", "plane":
		if kind == "chamfer" && s.choose(3) == 0 {
			// A conical entry chamfer bounded by a coaxial wall and end face.
			r := s.uniform(2, 6)
			w := r * s.uniform(.03, .22)
			d := w * s.uniform(.5, 1.6)
			s.lathe([]pair{{r, -height}, {r, 0}, {r - w, d}, {r * .3, d}}, 1, 2)
			if s.sign() < 0 {
				s.reverse()
			}
			break
		}
		w := s.uniform(.06, .48) * height
		a, b := s.uniform(23, 68)*degree, s.uniform(23, 68)*degree
		if kind == "plane" {
			switch s.choose(5) {
			case 0:
				s.extrude([]pair{{0, 0}, {s.uniform(.1, 8), 0}}, 0, 1, height)
				break
			case 1:
				a, b = math.Pi/2, math.Pi/2
			case 2:
				b = -b // Z profile, not a corner cut
			case 3:
				w = s.uniform(.9, 1.8) * height // broad sloped wall
			case 4:
				a, b = s.uniform(2, 10)*degree, s.uniform(80, 100)*degree
			}
			if len(s.faces) > 0 {
				break
			}
		}
		l, r := s.uniform(2, 7)*w, s.uniform(2, 7)*w
		s.extrude([]pair{{-l * math.Cos(a), l * math.Sin(a)}, {0, 0}, {w, 0}, {w + r*math.Cos(b), r * math.Sin(b)}}, 1, 2, height)
	case "fillet":
		n := 4 + s.choose(18)
		if s.choose(3) == 0 {
			// Rounded rim of a turned part, tangent to a plane and cylinder.
			r := s.uniform(2, 8)
			q := []pair{{r + 1, -height}}
			for i := 0; i <= n; i++ {
				a := math.Pi * .5 * float64(i) / float64(n)
				q = append(q, pair{r + math.Cos(a), math.Sin(a)})
			}
			q = append(q, pair{r * .5, 1})
			s.lathe(q, 1, n+1)
			if s.sign() < 0 {
				s.reverse()
			}
		} else {
			a := s.uniform(20, 143) * degree
			q := []pair{{1, -s.uniform(.8, 10)}}
			for i := 0; i <= n; i++ {
				u := a * float64(i) / float64(n)
				q = append(q, pair{math.Cos(u), math.Sin(u)})
			}
			k := s.uniform(.8, 10)
			q = append(q, pair{math.Cos(a) - k*math.Sin(a), math.Sin(a) + k*math.Cos(a)})
			s.extrude(q, 1, n+1, math.Pow(10, s.uniform(-.4, 2)))
		}
	case "cylinder", "bore", "cone":
		if s.choose(5) < 2 {
			s.coarseWall(kind)
			break
		}
		r := s.uniform(.4, 3)
		top := r
		if kind == "cone" {
			top += s.uniform(.05, 2.5) * r
		}
		full := kind == "bore" || s.choose(2) == 0
		arc := s.uniform(35, 310) * degree
		n := 12 + s.choose(33)
		h := 1 + s.choose(5)
		capped := s.choose(2) == 0
		begin := 0
		if capped {
			begin = 1
		}
		slant := 0.
		if s.held || s.choose(2) == 0 {
			slant = s.uniform(-.23, .23)
		}
		s.grid(n, h+2*begin, full, false, begin, h+begin, func(i, j int) point {
			a := arc * float64(i) / float64(n)
			if full {
				a = 2 * math.Pi * float64(i) / float64(n)
			}
			u := float64(min(h, max(0, j-begin))) / float64(h)
			z := (u + slant*math.Cos(a)*(1-.9*u)) * height
			radius := r + (top-r)*z/height
			if j < begin || j > begin+h {
				if kind == "bore" {
					radius *= 1.6
				} else {
					radius *= .6
				}
			}
			return point{radius * math.Cos(a), radius * math.Sin(a), z}
		})
		if kind == "bore" || !full && s.sign() < 0 || kind == "cone" && s.sign() < 0 {
			s.reverse()
		}
	case "sphere", "torus":
		n := 18 + s.choose(14)
		m := 10 + s.choose(12)
		arc := s.uniform(55, 175) * degree
		major := s.uniform(1.6, 6)
		periodic := kind == "torus" && s.choose(2) == 0
		s.grid(n, m, true, periodic, 0, m, func(i, j int) point {
			a := 2 * math.Pi * float64(i) / float64(n)
			u := (float64(j)/float64(m) - .5) * arc
			if periodic {
				u = 2 * math.Pi * float64(j) / float64(m)
			}
			r := math.Cos(u)
			if kind == "torus" {
				r += major
			}
			return point{r * math.Cos(a), r * math.Sin(a), math.Sin(u)}
		})
		if s.sign() < 0 {
			s.reverse()
		}
	case "freeform":
		if s.choose(3) == 0 {
			s.loft()
			break
		}
		n, m := 5+s.choose(13), 4+s.choose(10)
		w, amp := s.uniform(.5, 2), s.uniform(.08, .9)
		k := s.choose(7)
		s.grid(n, m, false, false, 0, m, func(i, j int) point {
			x, y := 2*float64(i)/float64(n)-1, 2*float64(j)/float64(m)-1
			z := x*x - y*y
			switch k {
			case 1:
				z = math.Cos(x*2.8) * math.Sin(y*2.4)
			case 2:
				z = math.Sin(3*x) + .4*y*y
			case 3:
				z = x*y + .2*x*x*x
			case 4:
				z = .7*x*x + y*y
			case 5:
				z = math.Sin(2*x) + .05*x*y
				y *= .24
			case 6:
				z = x*x + .08*y*y
				y *= .35
			}
			if s.held {
				z += .3 * math.Sin(3*x+y)
			}
			return point{w * x, y, amp * z}
		})
		if s.sign() < 0 {
			s.reverse()
		}
	}
	if s.choose(4) != 0 {
		s.neighbors(kind)
	}
	// Random pose, source scale and coordinate noise. Held-out
	// shapes use a separate seed, skew trims and a wider noise range.
	a, b, c := s.uniform(-3, 3), s.uniform(-3, 3), s.uniform(-3, 3)
	scale := math.Pow(10, s.uniform(-2, 2))
	noise := math.Pow(10, s.uniform(-6, -3.5))
	if s.held {
		noise *= 6
	}
	if s.choose(4) == 0 {
		noise = 0
	}
	rotate := func(x, y, t float64) (float64, float64) { sn, cs := math.Sincos(t); return cs*x - sn*y, sn*x + cs*y }
	for i := 0; i < len(s.p); i += 3 {
		p := s.p[i : i+3]
		p[0], p[1] = rotate(p[0], p[1], a)
		p[1], p[2] = rotate(p[1], p[2], b)
		p[2], p[0] = rotate(p[2], p[0], c)
		for j := range p {
			p[j] = scale * (p[j] + noise*s.rng.NormFloat64())
		}
	}
}

// A strip swept around an asymmetric arc can have nearly constant draft
// even when the axis and radius of curvature vary along the strip.
func (s *sample) loft() {
	n, m := 12+s.choose(24), 1+s.choose(6)
	arc, aspect := s.uniform(.55, 4.8), s.uniform(.38, .9)
	draft, twist := s.uniform(-1.4, 1.4), s.uniform(-.6, .6)
	w := arc * math.Pow(10, s.uniform(-1.65, -.35))
	sag, bend := s.uniform(-.5, .5), s.uniform(-.25, .25)
	if s.held {
		bend *= 1.5
	}
	s.grid(n, m, false, false, 0, m, func(i, j int) point {
		u, v := float64(i)/float64(n)-.5, float64(j)/float64(m)-.5
		a := arc * u
		r := 1 + w*v*(draft+twist*u)
		return point{r * math.Sin(a), aspect*r*math.Cos(a) + bend*u*u*u, arc*sag*u*u + w*v}
	})
	if s.sign() < 0 {
		s.reverse()
	}
}

// Simplified parts often retain only two uneven rings, with slightly
// different vertex angles and radii. Vary aspect, taper, wall error,
// trim, through vs blind ends and winding independently of pose.
func (s *sample) coarseWall(kind string) {
	n := 14 + s.choose(46)
	h := math.Pow(10, s.uniform(-1.1, 1.18))
	wobble := math.Pow(10, s.uniform(-4, -1.9))
	if s.held {
		wobble *= 1.4
	}
	slant := s.uniform(-.20, .20)
	if s.choose(2) == 0 {
		slant = 0
	}
	taper := 0.
	if kind == "cone" {
		taper = s.uniform(.05, .9)
	}
	inward := kind == "bore" || kind == "cone" && s.sign() < 0
	full := kind == "bore" || s.choose(4) != 0
	arc := 2 * math.Pi
	if !full {
		arc *= s.uniform(.18, .98)
	}
	end := [2]float64{.55, .55}
	if inward {
		end = [2]float64{1.6, 1.6}
		if s.choose(2) == 0 {
			end[0] = .45
		}
	}
	// Precompute rim coordinates so the cap shares the exact rim.
	c := n
	if !full {
		c++
	}
	q := make([][2]point, c)
	for i := range q {
		base := float64(i)
		if full || (i != 0 && i != n) {
			base += s.uniform(-.26, .26)
		}
		for j := range 2 {
			a := arc * (base + s.uniform(-.12, .12)) / float64(n)
			v := float64(j) + (1-float64(j))*slant*math.Cos(a)
			z := h*v + wobble*min(1., h)*s.rng.NormFloat64()
			r := 1 + v*taper + wobble*s.rng.NormFloat64()
			q[i][j] = point{r * math.Cos(a), r * math.Sin(a), z}
		}
	}
	s.grid(n, 3, full, false, 1, 2, func(i, j int) point {
		k := max(0, min(1, j-1))
		p := q[i][k]
		if j == 0 || j == 3 {
			p[0] *= end[k]
			p[1] *= end[k]
		}
		return p
	})
	if inward {
		s.reverse()
	}
}

// Attach neighboring triangles to exposed boundaries. The outside faces
// vary in contact angle and continuity. This avoids training the forest to
// associate open mesh boundaries with an entire surface category.
func (s *sample) neighbors(kind string) {
	type edge struct{ a, b, c int }
	uses := map[[2]int]int{}
	var edges []edge
	for i := 0; i < len(s.idx); i += 3 {
		for k := range 3 {
			a, b, c := s.idx[i+k], s.idx[i+(k+1)%3], s.idx[i+(k+2)%3]
			key := [2]int{min(a, b), max(a, b)}
			uses[key]++
			edges = append(edges, edge{a, b, c})
		}
	}
	pos := func(i int) point { return point(s.p[i*3 : i*3+3]) }
	sub := func(a, b point) point { return point{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
	cross := func(a, b point) point {
		return point{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	}
	unit := func(a point) point {
		l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
		return point{a[0] / l, a[1] / l, a[2] / l}
	}
	mode := s.choose(4)
	if kind == "fillet" && s.choose(2) == 0 {
		mode = 1
	} else if kind == "chamfer" || kind == "fillet" {
		mode = 0
	}
	for _, e := range edges {
		if uses[[2]int{min(e.a, e.b), max(e.a, e.b)}] != 1 {
			continue
		}
		a, b, c := pos(e.a), pos(e.b), pos(e.c)
		d := sub(b, a)
		n := unit(cross(d, sub(c, a)))
		t := unit(cross(d, n))
		turn := s.uniform(68, 112)
		if mode == 1 || mode == 2 && e.a%3 != 0 {
			turn = s.uniform(0, 10)
		}
		if mode == 3 {
			turn = s.uniform(0, 150)
		}
		sn, cs := math.Sincos(s.sign() * turn * math.Pi / 180)
		j := len(s.p) / 3
		for k := range 3 {
			s.p = append(s.p, (a[k]+b[k])*.5+cs*t[k]+sn*n[k])
		}
		s.idx = append(s.idx, e.b, e.a, j)
	}
}
