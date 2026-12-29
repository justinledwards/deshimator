// Evaluate reserved matrix sources only after the experiment is frozen.
package main

import (
	"crypto/sha256"
	p "deshimator/policy"
	s "deshimator/solver"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
)

func check(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: external scratch/qa")
	}
	root := os.Args[1]
	var inputs []struct {
		ID, File, SHA256 string
		Triangles        int
	}
	b, e := os.ReadFile(filepath.Join(root, "matrix.json"))
	check(e)
	check(json.Unmarshal(b, &inputs))
	if len(inputs) != 20 {
		log.Fatal("expected 20 matrix entries")
	}
	model, e := p.Default()
	check(e)
	for _, in := range inputs {
		path := filepath.Join(root, in.File)
		raw, e := os.ReadFile(path)
		check(e)
		if fmt.Sprintf("%x", sha256.Sum256(raw)) != in.SHA256 {
			log.Fatal("source mismatch ", in.ID)
		}
		scan, e := s.LoadScan(path, 1)
		check(e)
		if len(scan.Index)/3 != in.Triangles {
			log.Fatal("source triangle count mismatch ", in.ID)
		}
		target := min(30000, int(math.RoundToEven(.3*float64(in.Triangles))))
		for _, goal := range []float64{.00277, .0003615} {
			id := fmt.Sprintf("%s/%g", in.ID, goal)
			c, e := p.Prepare(scan, target, goal)
			check(e)
			row := p.Row{ID: id, Split: "external", Group: in.ID, Context: c}
			_, probe := p.Try(scan, c, 0)
			ranking := model.Rank(c, probe)
			row.Outcomes = append(row.Outcomes, probe)
			if p.Eligible(c, probe) {
				for a := 1; a < p.Count; a++ {
					_, v := p.Try(scan, c, a)
					row.Outcomes = append(row.Outcomes, v)
				}
			}
			_, stock := p.Try(scan, c, -1)
			row.Outcomes = append(row.Outcomes, stock)
			check(json.NewEncoder(os.Stdout).Encode(row))
			fmt.Fprintln(os.Stderr, id, probe.Mode, probe.Geometry, probe.Accepted, ranking[0], len(row.Outcomes))
		}
	}
}
