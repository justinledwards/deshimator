package solver

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"
)

func ReadPLY(r io.Reader) (Scan, error) {
	var s Scan
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 4096), 8<<20)
	nv, nf := 0, 0
	ascii := false
	ended := false
	for sc.Scan() {
		w := strings.Fields(sc.Text())
		if len(w) == 0 {
			continue
		}
		if w[0] == "format" && len(w) > 1 {
			ascii = w[1] == "ascii"
		}
		if w[0] == "element" && len(w) > 2 {
			n, e := strconv.Atoi(w[2])
			if e != nil {
				return s, e
			}
			if w[1] == "vertex" {
				nv = n
			}
			if w[1] == "face" {
				nf = n
			}
		}
		if w[0] == "end_header" {
			ended = true
			break
		}
	}
	if !ascii || !ended || nv < 1 || nf < 1 {
		return s, fmt.Errorf("expected ASCII PLY with vertices and faces")
	}
	s.Position = make([]float64, 0, 3*nv)
	for i := 0; i < nv; i++ {
		if !sc.Scan() {
			return s, io.ErrUnexpectedEOF
		}
		w := strings.Fields(sc.Text())
		if len(w) < 3 {
			return s, fmt.Errorf("PLY vertex %d", i)
		}
		for k := 0; k < 3; k++ {
			v, e := strconv.ParseFloat(w[k], 64)
			if e != nil || !finite(v) {
				return s, fmt.Errorf("invalid PLY vertex")
			}
			s.Position = append(s.Position, v)
		}
	}
	for i := 0; i < nf; i++ {
		if !sc.Scan() {
			return s, io.ErrUnexpectedEOF
		}
		w := strings.Fields(sc.Text())
		if len(w) < 4 {
			return s, fmt.Errorf("PLY face %d", i)
		}
		n, e := strconv.Atoi(w[0])
		if e != nil || len(w) < n+1 || n < 3 {
			return s, fmt.Errorf("invalid PLY face")
		}
		p := make([]int, n)
		for j := range p {
			p[j], e = strconv.Atoi(w[j+1])
			if e != nil || p[j] < 0 || p[j] >= nv {
				return s, fmt.Errorf("invalid PLY index")
			}
		}
		for j := 1; j+1 < n; j++ {
			s.Index = append(s.Index, p[0], p[j], p[j+1])
		}
	}
	return s, sc.Err()
}
