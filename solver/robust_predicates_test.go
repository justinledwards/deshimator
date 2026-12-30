package solver

import (
	"math"
	"math/rand"
	"testing"
)

func TestOrient3dExactSignDyadicMatchesRat(t *testing.T) {
	cases := []struct{ a, b, c, d Vec }{
		{Vec{0, 0, 0}, Vec{1, 0, 0}, Vec{0, 1, 0}, Vec{0, 0, 1}},
		{Vec{0, 0, 0}, Vec{1, 0, 0}, Vec{0, 1, 0}, Vec{0, 0, -1}},
		{Vec{0, 0, 0}, Vec{1, 0, 0}, Vec{0, 1, 0}, Vec{1, 1, 0}},
		{Vec{0, 0, 0}, Vec{1e-300, 0, 0}, Vec{0, 1e-300, 0}, Vec{0, 0, 1e300}},
		{Vec{1, 2, 3}, Vec{4, 5, 6}, Vec{7, 8, 10}, Vec{1, 1, 1}},
		{Vec{0, 0, 0}, Vec{1, 0, 0}, Vec{0, 1, 0}, Vec{0.5, 0.5, 0}},
		{Vec{0, 0, 0}, Vec{0, 0, 0}, Vec{0, 0, 0}, Vec{0, 0, 0}},
	}
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 200; i++ {
		// Mix exact coplanar points with tiny perturbations.
		a := Vec{rng.Float64()*20 - 10, rng.Float64()*20 - 10, rng.Float64()*20 - 10}
		b := Vec{rng.Float64()*20 - 10, rng.Float64()*20 - 10, rng.Float64()*20 - 10}
		c := Vec{rng.Float64()*20 - 10, rng.Float64()*20 - 10, rng.Float64()*20 - 10}
		u, v := sub(b, a), sub(c, a)
		alpha, beta := rng.Float64(), rng.Float64()
		d := add(a, add(mul(u, alpha), mul(v, beta)))
		if rng.Intn(2) == 0 {
			d[2] = math.Nextafter(d[2], math.Inf(1)) - d[2] + d[2]
			d = add(d, Vec{rng.Float64() * 1e-12, 0, 0})
		}
		cases = append(cases, struct{ a, b, c, d Vec }{a, b, c, d})
	}
	for i, tc := range cases {
		got := orient3dExactSignDyadic(tc.a, tc.b, tc.c, tc.d)
		want := orient3dRatValue(tc.a, tc.b, tc.c, tc.d).Sign()
		if got != want {
			t.Fatalf("case %d: got %d want %d for %+v", i, got, want, tc)
		}
	}
}

func TestOrient2dExactSignDyadicMatchesRat(t *testing.T) {
	cases := [][6]float64{
		{0, 0, 1, 0, 0, 1},
		{0, 0, 1, 0, 2, 0},
		{0, 0, 1, 1, 2, 2},
		{1e-300, 0, 0, 1e-300, 2e-300, 2e-300},
	}
	rng := rand.New(rand.NewSource(11))
	for i := 0; i < 200; i++ {
		ax, ay := rng.Float64()*20-10, rng.Float64()*20-10
		bx, by := rng.Float64()*20-10, rng.Float64()*20-10
		t := rng.Float64()
		cx := ax + t*(bx-ax)
		cy := ay + t*(by-ay)
		if i%2 == 0 {
			cx += rng.Float64() * 1e-12
		}
		cases = append(cases, [6]float64{ax, ay, bx, by, cx, cy})
	}
	for i, c := range cases {
		got := orient2dExactSignDyadic(c[0], c[1], c[2], c[3], c[4], c[5])
		want := orient2dRatValue(c[0], c[1], c[2], c[3], c[4], c[5]).Sign()
		if got != want {
			t.Fatalf("case %d: got %d want %d %v", i, got, want, c)
		}
	}
}
