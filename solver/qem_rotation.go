// Copyright 2009, 2011 The Go Authors. All rights reserved.
// Derived from Go math/atan.go, math/atan2.go and math/sin.go (Go 1.27.4).
// See GO-MATH-LICENSE in this directory.
// Cephes Math Library Release 2.8:  June, 2000
// Copyright 1984, 1987, 1989, 1992, 2000 by Stephen L. Moshier
//
// The readme file at http://netlib.sandia.gov/cephes/ says:
//    Some software in this archive may be from the book _Methods and
// Programs for Mathematical Functions_ (Prentice-Hall or Simon & Schuster
// International, 1989) or from the Cephes Mathematical Library, a
// commercial product. In either event, it is copyrighted by the author.
// What you see here may be used freely but it comes with no support or
// guarantee.
//
//   The two known misprints in the book are repaired here in the
// source listings for the gamma function and the incomplete beta
// integral.
//
//   Stephen L. Moshier
//   moshier@na-net.ornl.gov

package solver

import "math"

// qemRotation evaluates cos and sin of half atan2(y,x) for a Jacobi
// rotation. Even one bit in a null-space eigenvector can change a QEM
// tie and every subsequent heap operation. Match the unfused Go math
// evaluation on WASM and amd64. Only finite angles in [-Pi/2,Pi/2]
// are needed, so there is no large-argument reduction.
func qemRotation(y, x float64) (float64, float64) {
	if x == 0 || y == 0 || !finite(x) || !finite(y) {
		t := .5 * math.Atan2(y, x)
		return math.Cos(t), math.Sin(t)
	}
	r := y / x
	a := math.Copysign(qemAtan(math.Abs(r)), r)
	if x < 0 {
		if a <= 0 {
			a += math.Pi
		} else {
			a -= math.Pi
		}
	}
	t := math.Abs(a) * .5
	swap := uint64(t*(4/math.Pi)) != 0
	if swap {
		t = ((t - 2*7.85398125648498535156e-1) - 2*3.77489470793079817668e-8) - 2*2.69515142907905952645e-15
	}
	z := t * t
	cs := 1.0 - 0.5*z + float64(z*z*qemPoly(z, qemCos[:]))
	sn := t + float64(t*z*qemPoly(z, qemSin[:]))
	if swap {
		cs, sn = -sn, cs
	}
	if math.Signbit(a) {
		sn = -sn
	}
	return cs, sn
}

func qemPoly(x float64, c []float64) float64 {
	v := c[0]
	for _, b := range c[1:] {
		v = float64(v*x) + b
	}
	return v
}
func qemAtan(x float64) float64 {
	const extra = 6.123233995736765886130e-17
	if x <= .66 {
		return qemSmallAtan(x)
	}
	if x > 2.41421356237309504880 {
		return math.Pi/2 - qemSmallAtan(1/x) + extra
	}
	return math.Pi/4 + qemSmallAtan((x-1)/(x+1)) + .5*extra
}

func qemSmallAtan(x float64) float64 {
	const (
		P0 = -8.750608600031904122785e-01
		P1 = -1.615753718733365076637e+01
		P2 = -7.500855792314704667340e+01
		P3 = -1.228866684490136173410e+02
		P4 = -6.485021904942025371773e+01
		Q0 = +2.485846490142306297962e+01
		Q1 = +1.650270098316988542046e+02
		Q2 = +4.328810604912902668951e+02
		Q3 = +4.853903996359136964868e+02
		Q4 = +1.945506571482613964425e+02
	)

	z := x * x
	p := qemPoly(z, []float64{P0, P1, P2, P3, P4})
	q := qemPoly(z, []float64{1, Q0, Q1, Q2, Q3, Q4})
	return float64(x*(z*p/q)) + x
}

// sin coefficients
var qemSin = [...]float64{
	1.58962301576546568060e-10, // 0x3de5d8fd1fd19ccd
	-2.50507477628578072866e-8, // 0xbe5ae5e5a9291f5d
	2.75573136213857245213e-6,  // 0x3ec71de3567d48a1
	-1.98412698295895385996e-4, // 0xbf2a01a019bfdf03
	8.33333333332211858878e-3,  // 0x3f8111111110f7d0
	-1.66666666666666307295e-1, // 0xbfc5555555555548
}

// cos coefficients
var qemCos = [...]float64{
	-1.13585365213876817300e-11, // 0xbda8fa49a0861a9b
	2.08757008419747316778e-9,   // 0x3e21ee9d7b4e3f05
	-2.75573141792967388112e-7,  // 0xbe927e4f7eac4bc6
	2.48015872888517045348e-5,   // 0x3efa01a019c844f5
	-1.38888888888730564116e-3,  // 0xbf56c16c16c14f91
	4.16666666666665929218e-2,   // 0x3fa555555555554b
}
