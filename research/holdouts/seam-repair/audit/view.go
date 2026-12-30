package main

// Optional orthographic inspection. The camera is supplied by the caller.
// Rasterize the triangles of each written STL at the same sample points.
// Depth differences and pixel coverage are diagnostics, never gates.
import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strconv"
)

const pixels = 640

func depth(fs []Face, axis, roll int, u, v, span, aspect float64) ([]float64, int) {
	height := int(math.Round(pixels * aspect))
	z := make([]float64, height*pixels)
	for k := range z {
		z[k] = math.Inf(-1)
	}
	scale := pixels / span
	hi := math.Copysign(1, float64(axis))
	k := int(math.Abs(float64(axis))) - 1
	for _, f := range fs {
		for i, p := range f {
			x, y := hi*p[(k+1)%3], p[(k+2)%3]
			for range roll {
				x, y = -y, x
			}
			f[i] = V{(x-u)*scale + pixels*.5 - .5, (v-y)*scale + float64(height)*.5 - .5, hi * p[k]}
		}
		n := normal(f)
		if n[2] == 0 {
			continue
		}
		b := bound(f)
		a := f[0]
		q, r := minus(f[1], a), minus(f[2], a)
		for y := max(0, int(math.Ceil(b.lo[1]))); y <= min(height-1, int(b.hi[1])); y++ {
			for x := max(0, int(math.Ceil(b.lo[0]))); x <= min(pixels-1, int(b.hi[0])); x++ {
				dx, dy := float64(x)-a[0], float64(y)-a[1]
				s, t := (dx*r[1]-dy*r[0])/n[2], (dy*q[0]-dx*q[1])/n[2]
				if s >= 0 && t >= 0 && s+t <= 1 {
					id := y*pixels + x
					z[id] = max(z[id], a[2]+s*q[2]+t*r[2])
				}
			}
		}
	}
	return z, height
}

func views(args []string) {
	if len(args) < 8 {
		panic("view path.png signedAxis quarterTurns horizontalCenter verticalCenter span aspect stl...")
	}
	number := func(i int) float64 {
		x, err := strconv.ParseFloat(args[i], 64)
		if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
			panic("invalid camera")
		}
		return x
	}
	axis, roll, u, v, span, aspect := int(number(1)), int(number(2)), number(3), number(4), number(5), number(6)
	if roll < 0 || roll > 3 || axis == 0 || axis < -3 || axis > 3 || span <= 0 || aspect < .05 || aspect > 3 || len(args) > 14 {
		panic("invalid dimensions")
	}
	var img *image.RGBA
	var reference []float64
	for j, file := range args[7:] {
		f, err := read(file)
		if err != nil {
			panic(err)
		}
		d, h := depth(f, axis, roll, u, v, span, aspect)
		if j == 0 {
			reference = d
			img = image.NewRGBA(image.Rect(0, 0, (pixels+4)*(len(args)-7)-4, h))
		}
		changed, visible, maxError := 0, 0, 0.
		for i, p := range d {
			x, y := i%pixels, i/pixels
			if math.IsInf(p, -1) != math.IsInf(reference[i], -1) {
				changed++
			}
			col := color.RGBA{21, 30, 41, 255}
			if !math.IsInf(p, -1) {
				visible++
				if !math.IsInf(reference[i], -1) {
					maxError = max(maxError, math.Abs(p-reference[i]))
				}
				dz := func(dx, dy int) float64 {
					if x+dx < 0 || x+dx >= pixels || y+dy < 0 || y+dy >= h {
						return p
					}
					return max(p-6*span/pixels, min(p+6*span/pixels, d[i+dy*pixels+dx]))
				}
				nx := (dz(-1, 0) - dz(1, 0)) * pixels / (2 * span)
				ny := (dz(0, -1) - dz(0, 1)) * pixels / (2 * span)
				light := max(0., (.75-.42*nx-.51*ny)/math.Sqrt(1+nx*nx+ny*ny))
				occ := max(0., (dz(-3, 0)+dz(3, 0)+dz(0, 3)+dz(0, -3)-4*p)*pixels/span)
				l := (.22 + .77*light) * math.Exp(-.07*occ)
				col = color.RGBA{uint8(186 * l), uint8(222 * l), uint8(239 * l), 255}
			}
			img.SetRGBA(j*(pixels+4)+x, y, col)
		}
		fmt.Printf("view %d visible %d changed coverage %d max common ray depth delta %.9g\n", j, visible, changed, maxError)
	}
	f, err := os.Create(args[0])
	if err != nil {
		panic(err)
	}
	if err = png.Encode(f, img); err != nil {
		panic(err)
	}
	if err = f.Close(); err != nil {
		panic(err)
	}
}
