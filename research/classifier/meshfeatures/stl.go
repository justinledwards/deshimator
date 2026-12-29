package meshfeatures

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// ReadSTL accepts binary and ASCII STL, retaining triangle order and
// welding only identical coordinates. Normals are recomputed in Analyze.
func ReadSTL(in io.ReadSeeker) (position []float64, index []int, err error) {
	size, err := in.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, nil, err
	}
	if _, err = in.Seek(0, io.SeekStart); err != nil {
		return nil, nil, err
	}
	ids := map[Vec]int{}
	vertex := func(p Vec) {
		i, ok := ids[p]
		if !ok {
			i = len(ids)
			ids[p] = i
			position = append(position, p[:]...)
		}
		index = append(index, i)
	}
	var header [84]byte
	_, err = io.ReadFull(in, header[:])
	n := binary.LittleEndian.Uint32(header[80:])
	if err == nil && 84+50*int64(n) == size {
		r := bufio.NewReader(in)
		var raw [50]byte
		for range n {
			if _, err = io.ReadFull(r, raw[:]); err != nil {
				return nil, nil, err
			}
			for i := range 3 {
				var p Vec
				for j := range 3 {
					p[j] = float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[12+12*i+4*j:])))
				}
				vertex(p)
			}
		}
	} else {
		if _, err = in.Seek(0, io.SeekStart); err != nil {
			return nil, nil, err
		}
		sc := bufio.NewScanner(in)
		for sc.Scan() {
			words := strings.Fields(sc.Text())
			if len(words) == 0 || words[0] != "vertex" {
				continue
			}
			if len(words) != 4 {
				return nil, nil, fmt.Errorf("invalid STL vertex")
			}
			var p Vec
			for j := range 3 {
				p[j], err = strconv.ParseFloat(words[j+1], 64)
				if err != nil {
					return nil, nil, err
				}
			}
			vertex(p)
		}
		if err = sc.Err(); err != nil {
			return nil, nil, err
		}
	}
	if len(index) == 0 || len(index)%3 != 0 {
		return nil, nil, fmt.Errorf("empty or malformed STL")
	}
	return position, index, nil
}
