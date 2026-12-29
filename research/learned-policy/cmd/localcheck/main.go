// Measure priority on counterfactuals from the same legal prefilter.
// Both rankings see the same sampled edges on the original QEM trajectory.
package main

import (
	"cmp"
	"crypto/sha256"
	"deshimator/internal/lab"
	p "deshimator/policy"
	s "deshimator/solver"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"slices"
)

type stats struct {
	Requested, Illegal, Legal                                                                          int
	BeforeF, AfterF, BeforeR, AfterR, BeforeSigned, AfterSigned, AbsSignedChange, Increase, NormalTurn float64
}
type audit struct {
	ID, STLHash           string
	Seen, Sampled, Rounds int
	QEM, Learned          stats
}

func (r *stats) add(x s.EdgeObservation) {
	r.Requested++
	if x.Illegal {
		r.Illegal++
		return
	}
	r.Legal++
	r.BeforeF += x.BeforeF
	r.AfterF += x.AfterF
	r.BeforeR += x.BeforeR
	r.AfterR += x.AfterR
	r.BeforeSigned += x.BeforeSigned
	r.AfterSigned += x.AfterSigned
	r.AbsSignedChange += math.Abs(x.AfterSigned - x.BeforeSigned)
	r.NormalTurn += x.Turn
	r.Increase += max(0., x.AfterF-x.BeforeF, x.AfterR-x.BeforeR)
}
func main() {
	w := p.EdgeWeights()
	rows, e := lab.Read("results/test.jsonl")
	if e != nil {
		log.Fatal(e)
	}
	baseline := map[string]string{}
	for _, r := range rows {
		for _, y := range r.Outcomes {
			if y.Action == -2 {
				baseline[r.ID] = y.STLHash
			}
		}
	}
	lab.Cases(2, 4, func(c lab.Case) {
		out := audit{ID: c.ID}
		ctx, e := p.Prepare(c.Scan, c.Target, c.Goal)
		if e != nil {
			log.Fatal(e)
		}
		opt := p.Options(ctx, -2)
		var buf []s.EdgeObservation
		flush := func() {
			if len(buf) == 0 {
				return
			}
			out.Sampled += len(buf)
			out.Rounds++
			k := len(buf) / 4
			for _, learn := range []bool{false, true} {
				score := func(x s.EdgeObservation) float64 {
					if learn {
						return w.Rank(x.X)
					}
					return x.X[0]
				}
				samples := slices.Clone(buf)
				slices.SortStableFunc(samples, func(x, y s.EdgeObservation) int { return cmp.Compare(score(x), score(y)) })
				for _, v := range samples[:k] {
					if learn {
						out.Learned.add(v)
					} else {
						out.QEM.add(v)
					}
				}
			}
			buf = buf[:0]
		}
		id := -1
		opt.Study, e = s.NewEdgeStudy(c.Scan, func(x s.EdgeObservation) {
			if id != opt.Study.Seen {
				flush()
				id = opt.Study.Seen
			}
			buf = append(buf, x)
		})
		if e != nil {
			log.Fatal(e)
		}
		a, e := s.Build(c.Scan, opt)
		if e != nil {
			log.Fatal(e)
		}
		flush()
		out.Seen = opt.Study.Seen
		out.STLHash = fmt.Sprintf("%x", sha256.Sum256(a.STL))
		if out.STLHash != baseline[c.ID] {
			log.Fatal("instrumented QEM differs ", c.ID)
		}
		if e = json.NewEncoder(os.Stdout).Encode(out); e != nil {
			log.Fatal(e)
		}
	})
}
