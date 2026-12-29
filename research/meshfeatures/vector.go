package meshfeatures

import "math"

// Vec is a point or direction in XYZ order.
type Vec [3]float64

func (a Vec) add(b Vec) Vec     { return Vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a Vec) sub(b Vec) Vec     { return Vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func (a Vec) mul(s float64) Vec { return Vec{a[0] * s, a[1] * s, a[2] * s} }
func (a Vec) dot(b Vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func (a Vec) cross(b Vec) Vec {
	return Vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func (a Vec) length() float64 { return math.Sqrt(a.dot(a)) }
func (a Vec) unit() Vec {
	if l := a.length(); l > 0 {
		return a.mul(1 / l)
	}
	return Vec{}
}
func (a Vec) reject(n Vec) Vec { return a.sub(n.mul(a.dot(n))) }
func (a Vec) basis() (Vec, Vec) {
	v := Vec{1, 0, 0}
	if math.Abs(a[0]) > .8 {
		v = Vec{0, 1, 0}
	}
	u := a.cross(v).unit()
	return u, a.cross(u)
}

const deg = math.Pi / 180

func angle(d float64) float64 { return math.Acos(min(1, max(-1, d))) / deg }
func finite(v float64) bool   { return !math.IsNaN(v) && !math.IsInf(v, 0) }

type matrix [3]Vec

func (a *matrix) outer(v Vec, w float64) {
	for i := range 3 {
		for j := range 3 {
			a[i][j] += w * v[i] * v[j]
		}
	}
}

// Jacobi diagonalization. Eigenvectors are rows of v, sorted by
// increasing eigenvalue. Also used when the normal covariance has rank 2.
func (a matrix) eigen() (v matrix, values Vec) {
	v = matrix{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	for range 15 {
		i, j := 0, 1
		if math.Abs(a[0][2]) > math.Abs(a[i][j]) {
			i, j = 0, 2
		}
		if math.Abs(a[1][2]) > math.Abs(a[i][j]) {
			i, j = 1, 2
		}
		if math.Abs(a[i][j]) <= 1e-15*(math.Abs(a[i][i])+math.Abs(a[j][j])) {
			break
		}
		s, c := math.Sincos(.5 * math.Atan2(2*a[i][j], a[j][j]-a[i][i]))
		v[i], v[j] = v[i].mul(c).sub(v[j].mul(s)), v[i].mul(s).add(v[j].mul(c))
		a[i], a[j] = a[i].mul(c).sub(a[j].mul(s)), a[i].mul(s).add(a[j].mul(c))
		for k := range 3 {
			a[k][i], a[k][j] = c*a[k][i]-s*a[k][j], s*a[k][i]+c*a[k][j]
		}
	}
	values = Vec{a[0][0], a[1][1], a[2][2]}
	for i := range 3 {
		for j := i + 1; j < 3; j++ {
			if values[i] > values[j] {
				values[i], values[j] = values[j], values[i]
				v[i], v[j] = v[j], v[i]
			}
		}
	}
	return
}

// Small weighted least squares systems with a rank check. Coordinates in
// the fitters are centered and scaled before forming the normal equations.
type leastSquares [6][7]float64

func (m *leastSquares) add(row []float64, y, w float64) {
	for i, a := range row {
		for j, b := range row {
			m[i][j] += w * a * b
		}
		m[i][len(row)] += w * a * y
	}
}
func (m leastSquares) solve(n int) (x [6]float64, ok bool) {
	var scale float64
	for i := range n {
		scale = max(scale, math.Abs(m[i][i]))
	}
	for k := range n {
		p := k
		for i := k + 1; i < n; i++ {
			if math.Abs(m[i][k]) > math.Abs(m[p][k]) {
				p = i
			}
		}
		if math.Abs(m[p][k]) <= 1e-13*scale {
			return x, false
		}
		m[k], m[p] = m[p], m[k]
		for i := k + 1; i < n; i++ {
			q := m[i][k] / m[k][k]
			for j := k + 1; j <= n; j++ {
				m[i][j] -= q * m[k][j]
			}
		}
	}
	for i := n - 1; i >= 0; i-- {
		t := m[i][n]
		for j := i + 1; j < n; j++ {
			t -= x[j] * m[i][j]
		}
		x[i] = t / m[i][i]
		if !finite(x[i]) {
			return x, false
		}
	}
	return x, true
}
