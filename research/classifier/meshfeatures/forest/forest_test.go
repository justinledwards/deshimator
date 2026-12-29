package forest

import (
	"math"
	"testing"
)

func TestVotes(t *testing.T) {
	f, e := Load([]byte(`{"version":1,"classes":["a","b"],"features":["x"],"trees":[[[0,0.25,1,2],[-1,0,1,0],[-1,0,0,0]],[[-1,0,1,0]] ]}`))
	if e != nil {
		t.Fatal(e)
	}
	for _, q := range []struct {
		x     float64
		label string
		vote  float64
	}{{.25, "b", 1}, {.26, "a", .5}} {
		p, err := f.Predict([]float64{q.x})
		if err != nil || p.Label != q.label || p.Vote != q.vote {
			t.Fatal(p, err)
		}
	}
	for _, v := range [][]float64{nil, {math.NaN()}, {0, 0}} {
		if _, err := f.Predict(v); err == nil {
			t.Fatal("accepted invalid descriptor")
		}
	}
	if _, err := Load([]byte(`{"version":1,"classes":["x","y"],"features":["col"],"trees":[[[0,1,0,0]]]}`)); err == nil {
		t.Fatal("accepted cyclic tree")
	}
}
