package solver

import (
	"fmt"
	"math"
)

// Demo generates analytic test geometry. No stored or external mesh assets.
func Demo(kind string) (Scan, error) {
	var s Scan
	addP := func(x, y, z float64) int {
		i := len(s.Position) / 3
		s.Position = append(s.Position, x, y, z)
		return i
	}
	addF := func(a, b, c int) { s.Index = append(s.Index, a, b, c) }
	switch kind {
	case "sphere", "wavy":
		const uN, vN = 160, 80
		top := addP(0, 50, 0)
		for j := 1; j < vN; j++ {
			v := math.Pi * float64(j) / vN
			for i := 0; i < uN; i++ {
				u := 2 * math.Pi * float64(i) / uN
				r := 50.
				if kind == "wavy" {
					r *= 1 + .08*math.Sin(5*u)*math.Pow(math.Sin(v), 3) + .04*math.Cos(6*v)
				}
				addP(r*math.Sin(v)*math.Cos(u), r*math.Cos(v), r*math.Sin(v)*math.Sin(u))
			}
		}
		bottom := addP(0, -50, 0)
		for i := 0; i < uN; i++ {
			a, b := 1+i, 1+(i+1)%uN
			addF(top, b, a)
		}
		for j := 0; j < vN-2; j++ {
			for i := 0; i < uN; i++ {
				a, b := 1+j*uN+i, 1+j*uN+(i+1)%uN
				c, d := a+uN, b+uN
				addF(a, b, c)
				addF(b, d, c)
			}
		}
		for i := 0; i < uN; i++ {
			a, b := 1+(vN-2)*uN+i, 1+(vN-2)*uN+(i+1)%uN
			addF(a, b, bottom)
		}
	case "torus":
		const uN, vN = 180, 72
		for i := 0; i < uN; i++ {
			u := 2 * math.Pi * float64(i) / uN
			for j := 0; j < vN; j++ {
				v := 2 * math.Pi * float64(j) / vN
				r := 35 + 15*math.Cos(v)
				addP(r*math.Cos(u), 15*math.Sin(v), r*math.Sin(u))
			}
		}
		for i := 0; i < uN; i++ {
			for j := 0; j < vN; j++ {
				a, b := i*vN+j, ((i+1)%uN)*vN+j
				c, d := i*vN+(j+1)%vN, ((i+1)%uN)*vN+(j+1)%vN
				addF(a, b, c)
				addF(b, d, c)
			}
		}
	case "cube":
		for _, p := range []Vec{{-50, -50, -50}, {50, -50, -50}, {50, 50, -50}, {-50, 50, -50}, {-50, -50, 50}, {50, -50, 50}, {50, 50, 50}, {-50, 50, 50}} {
			addP(p[0], p[1], p[2])
		}
		for _, f := range [][3]int{{0, 2, 1}, {0, 3, 2}, {4, 5, 6}, {4, 6, 7}, {0, 1, 5}, {0, 5, 4}, {3, 7, 6}, {3, 6, 2}, {0, 4, 7}, {0, 7, 3}, {1, 2, 6}, {1, 6, 5}} {
			addF(f[0], f[1], f[2])
		}
	default:
		return s, fmt.Errorf("unknown demo shape")
	}
	return s, nil
}
