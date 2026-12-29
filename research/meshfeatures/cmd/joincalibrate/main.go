// Synthetic study: calibrated model ambiguity after geometric simplification.
// This is NOT a universal probability model; synthetic priors and noise
// levels must be stated with any predicted probability.
package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"sort"
)

type V [2]float64

func add(a, b V) V         { return V{a[0] + b[0], a[1] + b[1]} }
func sub(a, b V) V         { return V{a[0] - b[0], a[1] - b[1]} }
func mul(a V, x float64) V { return V{x * a[0], x * a[1]} }
func dot(a, b V) float64   { return a[0]*b[0] + a[1]*b[1] }
func norm(a V) float64     { return math.Sqrt(dot(a, a)) }
func lineD(p, a, b V) float64 {
	v := sub(b, a)
	d := dot(v, v)
	if d == 0 {
		return norm(sub(p, a))
	}
	return norm(sub(p, add(a, mul(v, max(0, min(1, dot(sub(p, a), v)/d))))))
}
func pathD(p V, q []V) float64 {
	d := math.Inf(1)
	for i := 1; i < len(q); i++ {
		d = min(d, lineD(p, q[i-1], q[i]))
	}
	return d
}
func profile(kind int, angle, a, b, k0, k1 float64, n int) []V {
	u, v := V{1, 0}, V{math.Cos(angle), math.Sin(angle)}
	A, B := mul(u, a), mul(v, b)
	q := []V{u, A}
	switch kind {
	case 0:
		return []V{u, {0, 0}, v}
	case 1:
		q = append(q, B)
	case 2:
		// Equal setback along two supports gives a unique tangent circle.
		c := mul(add(u, v), a/(1+math.Cos(angle)))
		r := norm(sub(A, c))
		aa := math.Atan2(A[1]-c[1], A[0]-c[0])
		bb := math.Atan2(B[1]-c[1], B[0]-c[0])
		delta := math.Atan2(math.Sin(bb-aa), math.Cos(bb-aa))
		for i := 1; i < n; i++ {
			t := aa + delta*float64(i)/float64(n)
			q = append(q, add(c, V{r * math.Cos(t), r * math.Sin(t)}))
		}
		q = append(q, B)
	case 3:
		P, Q := mul(A, 1-k0), mul(B, 1-k1)
		for i := 1; i < n; i++ {
			t := float64(i) / float64(n)
			z := 1 - t
			q = append(q, add(add(mul(A, z*z*z), mul(P, 3*z*z*t)), add(mul(Q, 3*z*t*t), mul(B, t*t*t))))
		}
		q = append(q, B)
	}
	return append(q, v)
}
func simplify(p []V, e float64) []V {
	if len(p) <= 2 {
		return p
	}
	i := 0
	d := 0.
	for j := 1; j < len(p)-1; j++ {
		a := lineD(p[j], p[0], p[len(p)-1])
		if a > d {
			d = a
			i = j
		}
	}
	if d <= e {
		return []V{p[0], p[len(p)-1]}
	}
	a, b := simplify(p[:i+1], e), simplify(p[i:], e)
	return append(a[:len(a)-1], b...)
}

type datum struct {
	Kind     int
	Epsilon  float64
	Scores   [4]float64
	Vertices int
}

func observed(r *rand.Rand, kind int, eps float64) ([]V, float64) {
	angle := (50 + r.Float64()*90) * math.Pi / 180
	a := .025 + r.Float64()*.28
	b := a
	if kind == 1 || kind == 3 {
		b = a * (.65 + r.Float64()*.7)
	}
	k0, k1 := .2+r.Float64()*.7, .2+r.Float64()*.7
	// Known noncircular blend, but with deliberately overlapping possibilities.
	p := profile(kind, angle, a, b, k0, k1, 96)
	p = simplify(p, eps)
	for i := 1; i < len(p)-1; i++ {
		p[i][0] += (r.Float64() - .5) * eps * .12
		p[i][1] += (r.Float64() - .5) * eps * .12
	}
	return p, angle
}
func score(obs, model []V, eps float64, params int) float64 {
	// Retained vertices should lie on original surface. Along deleted spans,
	// original model may deviate from the chord by the decimation tolerance.
	sigma := max(eps*.45, 1e-5)
	z := 0.
	for _, p := range obs {
		d := pathD(p, model) / sigma
		z += d * d
	}
	z /= float64(len(obs))
	// Include every model vertex (e.g. the missing sharp apex) as well
	// as segment midpoints. A forward-only score cannot distinguish two
	// retained bevel endpoints from a sharp corner.
	reverse, worst := 0., 0.
	n := 0
	for i := range model {
		for _, p := range []V{model[i]} {
			d := max(0, pathD(p, obs)-eps) / max(eps, 1e-5)
			reverse += d * d
			worst = max(worst, d*d)
			n++
		}
		if i > 0 {
			p := mul(add(model[i-1], model[i]), .5)
			d := max(0, pathD(p, obs)-eps) / max(eps, 1e-5)
			reverse += d * d
			worst = max(worst, d*d)
			n++
		}
	}
	reverse /= float64(n)
	return math.Log1p(z+reverse*3+worst) + .12*float64(params)

}
func infer(obs []V, angle, eps float64) [4]float64 {
	u, v := V{1, 0}, V{math.Cos(angle), math.Sin(angle)}
	// Estimate retained tangent endpoints along both ideal support rays.
	aa, bb := 1., 1.
	for _, p := range obs {
		if dot(p, u) >= 0 && lineD(p, V{}, u) < eps*.12 {
			aa = min(aa, dot(p, u))
		}
		if dot(p, v) >= 0 && lineD(p, V{}, v) < eps*.12 {
			bb = min(bb, dot(p, v))
		}
	}
	rangeAt := func(x float64) []float64 {
		if x > .8 {
			x = .12
		}
		a := []float64{}
		for i := -2; i <= 2; i++ {
			a = append(a, max(.002, min(.65, x+float64(i)*max(eps*.65, .003))))
		}
		return a
	}
	A, B := rangeAt(aa), rangeAt(bb)
	var s [4]float64
	for i := range s {
		s[i] = math.Inf(1)
	}
	s[0] = score(obs, profile(0, angle, 0, 0, 0, 0, 12), eps, 0)
	for _, a := range A {
		for _, b := range B {
			s[1] = min(s[1], score(obs, profile(1, angle, a, b, 0, 0, 12), eps, 2))
			for _, k := range []float64{.2, .35, .5, .65, .8, .95} {
				for _, l := range []float64{.2, .35, .5, .65, .8, .95} {
					s[3] = min(s[3], score(obs, profile(3, angle, a, b, k, l, 16), eps, 4))
				}
			}
		}
	}
	for _, a := range append(append(A, B...), rangeAt((aa+bb)*.5)...) {
		s[2] = min(s[2], score(obs, profile(2, angle, a, a, 0, 0, 24), eps, 1))
	}
	return s
}
func prob(s [4]float64, T float64) [4]float64 {
	m := min(s[0], s[1], s[2], s[3])
	sum := 0.
	for i := range s {
		s[i] = math.Exp(-(s[i] - m) / T)
		sum += s[i]
	}
	for i := range s {
		s[i] /= sum
	}
	return s
}
func generate(seed int64, n int) []datum {
	r := rand.New(rand.NewSource(seed))
	a := make([]datum, 0, n*4*3)
	for _, eps := range []float64{.001, .01, .035} {
		for k := 0; k < 4; k++ {
			for i := 0; i < n; i++ {
				p, theta := observed(r, k, eps)
				s := infer(p, theta, eps)
				a = append(a, datum{k, eps, s, len(p)})
			}
		}
	}
	return a
}

type stats struct {
	N                                                              int
	Accuracy, Brier, LogLoss, HighConfidenceAccuracy, MeanVertices float64
	HighConfidenceN                                                int
	MeanConfidence                                                 float64
	Confusion                                                      [4][4]int
}

func report(a []datum, temp float64) stats {
	var s stats
	for _, d := range a {
		p := prob(d.Scores, temp)
		k := 0
		for i := 1; i < 4; i++ {
			if p[i] > p[k] {
				k = i
			}
		}
		s.N++
		s.MeanVertices += float64(d.Vertices)
		s.MeanConfidence += p[k]
		if k == d.Kind {
			s.Accuracy++
		}
		s.Confusion[d.Kind][k]++
		if p[k] >= .8 {
			s.HighConfidenceN++
			if k == d.Kind {
				s.HighConfidenceAccuracy++
			}
		}
		s.LogLoss -= math.Log(max(p[d.Kind], 1e-12))
		for i, x := range p {
			y := 0.
			if i == d.Kind {
				y = 1
			}
			s.Brier += (x - y) * (x - y)
		}
	}
	n := float64(s.N)
	s.Accuracy /= n
	s.Brier /= n
	s.LogLoss /= n
	s.MeanVertices /= n
	s.MeanConfidence /= n
	if s.HighConfidenceN > 0 {
		s.HighConfidenceAccuracy /= float64(s.HighConfidenceN)
	}
	return s
}
func main() {
	if len(os.Args) != 2 {
		panic("joincalibrate output.json")
	}
	dev := generate(7741, 40)
	test := generate(91871, 100)
	temps := []float64{.25, .5, 1, 1.5, 2, 3, 4, 6, 8, 12, 16, 24, 32, 64}
	sort.SliceStable(temps, func(i, j int) bool { return report(dev, temps[i]).LogLoss < report(dev, temps[j]).LogLoss })
	T := temps[0]
	results := map[string]stats{}
	for _, eps := range []float64{.001, .01, .035} {
		sub := []datum{}
		for _, d := range test {
			if d.Epsilon == eps {
				sub = append(sub, d)
			}
		}
		s := report(sub, T)
		results[fmt.Sprint(eps)] = s
		fmt.Printf("epsilon %.3f vertices %.1f accuracy %.1f%% confidence %.1f%% high confidence %d %.1f%%\n", eps, s.MeanVertices, 100*s.Accuracy, 100*s.MeanConfidence, s.HighConfidenceN, 100*s.HighConfidenceAccuracy)
	}
	out := map[string]any{"classes": []string{"sharp", "bevel", "fillet", "noncircular_blend"}, "prior": "equal class; known ideal support angle, normalized span 1", "temperature": T, "development_seed": 7741, "test_seed": 91871, "test_cases_per_class_per_level": 100, "development": report(dev, T), "test": report(test, T), "degradationLevels": results}
	fmt.Printf("best temperature %.3f, heldout %+v\n", T, report(test, T))
	b, _ := json.MarshalIndent(out, "", "  ")
	if e := os.WriteFile(os.Args[1], b, 0644); e != nil {
		panic(e)
	}
}
