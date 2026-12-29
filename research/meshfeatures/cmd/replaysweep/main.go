package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"meshfeatures"
	"os"
)

func main() {
	tol := flag.Float64("sagitta", .02, "max chord discrepancy relative to radius")
	flag.Parse()
	if flag.NArg() != 2 {
		panic("replaysweep [flags] recipe.json output.json")
	}
	b, e := os.ReadFile(flag.Arg(0))
	if e != nil {
		panic(e)
	}
	var rr []meshfeatures.SweepRecipe
	if e = json.Unmarshal(b, &rr); e != nil {
		panic(e)
	}
	type rec struct {
		Recipe meshfeatures.SweepRecipe
		Mesh   meshfeatures.SweepMesh
	}
	var mm []rec
	n := 0
	for _, r := range rr {
		m, e := meshfeatures.GenerateSweep(r, *tol)
		if e != nil {
			panic(e)
		}
		mm = append(mm, rec{r, m})
		n += len(m.Faces)
	}
	b, e = json.Marshal(mm)
	if e != nil {
		panic(e)
	}
	if e = os.WriteFile(flag.Arg(1), b, 0644); e != nil {
		panic(e)
	}
	fmt.Printf("%d recipes, %d triangles\n", len(mm), n)
}
