// Package lab makes closed synthetic solids for solver outcome experiments.
package lab

import (
	s "deshimator/solver"
	"fmt"
	"math"
	"math/rand/v2"
)

type Case struct {
	ID, Group, Split string
	Goal             float64
	Target           int
	Scan             s.Scan `json:"-"`
}

var Groups = [][]string{
	{"ellipsoid", "pear", "ripples", "rib", "fin", "elbow", "bent-ring", "capped", "squashed", "fluted"},
	{"dimple", "wave-sheet", "bump-ring", "bead"},
	{"asymmetric-hull", "petals", "saddle-lens", "collar", "ruffled-ring", "faceted-shoulder", "double-blister", "hook"},
}
var Names = []string{"train", "validation", "test"}

func Cases(split, n int, fn func(Case)) {
	for k, g := range Groups[split] {
		for j := 0; j < n; j++ {
			fn(Generate(split, k, g, j))
		}
	}
}
func Generate(split, k int, g string, j int) Case {
	seed := uint64(8131 + split*709)
	rng := rand.New(rand.NewPCG(seed, uint64(k*1000+j)))
	randf := func(a, b float64) float64 { return a + (b-a)*rng.Float64() }
	const pi = math.Pi
	sin, cos := math.Sin, math.Cos
	a, b, c := randf(.6, 1.1), randf(.36, .9), randf(.3, .78)
	h := randf(.6, 1.25)
	scale := math.Pow(10, randf(-2.5, 2.5))
	turn, pitch, roll := randf(-pi, pi), math.Asin(randf(-1, 1)), randf(-pi, pi)
	ox, oy, oz := randf(-5, 5), randf(-5, 5), randf(-5, 5)
	n := []int{46, 68, 90, 112}[(j+k)%4] + rng.IntN(9)
	m := int(float64(n) * randf(.39, .62))
	ring := g == "bent-ring" || g == "bump-ring" || g == "ruffled-ring"
	// Sphere-like solids have single pole vertices. Opposite sides of
	// periodic seams use the same index. No post-build welding is required.
	var mesh s.Scan
	add := func(x, y, z float64) int {
		y, z = cos(roll)*y-sin(roll)*z, sin(roll)*y+cos(roll)*z
		x, z = cos(pitch)*x+sin(pitch)*z, -sin(pitch)*x+cos(pitch)*z
		x, y = cos(turn)*x-sin(turn)*y, sin(turn)*x+cos(turn)*y
		i := len(mesh.Position) / 3
		mesh.Position = append(mesh.Position, (x+ox)*scale, (y+oy)*scale, (z+oz)*scale)
		return i
	}
	power := func(x, p float64) float64 { return math.Copysign(math.Pow(math.Abs(x), p), x) }
	surface := func(u, v float64) int {
		if ring {
			r := .23 + .05*h
			z := .13 * a * sin(2*u)
			switch g {
			case "bent-ring":
				r *= 1 + .22*b*cos(3*u)
			case "bump-ring":
				r *= 1 + .29*sin(2*u+.35)*cos(v)
				z += .1 * cos(3*u)
			case "ruffled-ring":
				r *= 1 + .14*sin(5*u+.5*v)
				z = .17 * cos(3*u)
			}
			return add((.97+r*cos(v))*cos(u), (.75+r*cos(v))*sin(u), z+r*sin(v))
		}
		w, t := cos(v), sin(v)
		x, y, z := w*cos(u), w*sin(u), t
		switch g {
		case "ellipsoid":
			x *= 1.3
			y *= b
			z *= c
		case "pear":
			x *= 1.1 - .35*t
			y *= b * (1 - .3*t)
			z *= h
		case "ripples":
			r := 1 + .14*a*sin(4*u)*w*w*cos(v*3)
			x *= r
			y *= b * r
			z *= h
		case "rib":
			r := .97 + .12*a*math.Max(0, 1-10*math.Abs(t-.08))
			x *= r
			y *= .74 * r
			z *= h
		case "fin":
			z *= .055 + .055*c
			y *= .52
			x += .33 * y * y
		case "elbow":
			z *= .23
			y *= .24
			x *= 1.8
			z += .22 * x * x
		case "capped":
			z = math.Min(z, .64) * b
			y *= .82
			x += .12 * y * y
		case "squashed":
			x = power(x, .73)
			y = b * power(y, .71)
			z = c * power(z, .8)
		case "fluted":
			r := 1 + .06*sin(7*u)*w*w
			x *= r
			y *= r * .89
			z *= c * 1.6
		case "dimple":
			z -= .34 * h * math.Exp(-12*((x-.2)*(x-.2)+y*y)) * (1 + t) * .5
			y *= .8
		case "wave-sheet":
			z = .12*c*z + .12*sin(x*3.5)
			y *= .54
		case "bead":
			r := 1 + .22*math.Exp(-50*(t-.18)*(t-.18))
			x *= r
			y *= b * r
			z *= 1.1
		case "asymmetric-hull":
			x *= 1.82
			y *= .47 * (1 + .19*x) * (1 + .26*t)
			z = .39*z + .12*x*x + .08*x
		case "petals":
			r := 1 + .19*b*cos(3*u-.8*t)*w*w
			x *= r
			y *= r * .96
			z *= c
		case "saddle-lens":
			z = .085*h*z + .21*(x*x-y*y)
			y *= .66
		case "collar":
			r := 1 - .18*math.Max(0, 1-4*math.Abs(t+.1))
			x *= r
			y *= r * .75
			z *= a * 1.4
		case "faceted-shoulder":
			x = power(x, .58)
			y = power(y, .63) * .75
			z = math.Max(-.68, z)*b + .09*x
		case "double-blister":
			z = .65*z + .24*(1+t)*(math.Exp(-14*((x-.39)*(x-.39)+y*y))+math.Exp(-16*((x+.44)*(x+.44)+y*y)))
			y *= .82
		case "hook":
			z = .21*z + .26*sin(2.4*x)
			y = .18*y + .36*x*x
			x *= 1.67
		default:
			panic("unknown generator")
		}
		return add(x, y, z)
	}
	var rows [][]int
	jit := randf(.025, .23)
	for b := 0; b <= m; b++ {
		var row []int
		if !ring && (b == 0 || b == m) {
			v := surface(0, pi*(float64(b)/float64(m)-.5))
			for range n {
				row = append(row, v)
			}
		} else if b == m {
			row = rows[0]
		} else {
			for i := range n {
				u := 2 * pi * (float64(i) + randf(-jit, jit)) / float64(n)
				v := (float64(b) + randf(-jit, jit)) / float64(m)
				if ring {
					v *= 2 * pi
				} else {
					v = (v - .5) * pi
				}
				row = append(row, surface(u, v))
			}
		}
		rows = append(rows, row)
	}
	face := func(a, b, c int) {
		if a != b && b != c && a != c {
			mesh.Index = append(mesh.Index, a, b, c)
		}
	}
	for b := 0; b < m; b++ {
		for i := range n {
			l := (i + 1) % n
			a, d, e, f := rows[b][i], rows[b][l], rows[b+1][l], rows[b+1][i]
			if rng.IntN(2) == 0 {
				a, d, e, f = d, e, f, a
			}
			face(a, d, e)
			face(a, e, f)
		}
	}
	goal := .00277
	if (k+2*j)%7 == 3 {
		goal = .0003615
	}
	return Case{fmt.Sprintf("%s-%02d", g, j), g, Names[split], goal, int(math.RoundToEven(.30 * float64(len(mesh.Index)/3))), mesh}
}
