package main

import (
	"deshimator/internal/lab"
	p "deshimator/policy"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
)

func main() {
	split := flag.Int("split", 0, "0 training, 1 validation, 2 final")
	n := flag.Int("n", 4, "parents per family")
	original := flag.Bool("stock", false, "also replay the stock attempts=3")
	flag.Parse()
	enc := json.NewEncoder(os.Stdout)
	lab.Cases(*split, *n, func(c lab.Case) {
		ctx, e := p.Prepare(c.Scan, c.Target, c.Goal)
		if e != nil {
			log.Fatal(e)
		}
		row := p.Row{ID: c.ID, Group: c.Group, Split: c.Split, Context: ctx}
		fmt.Fprint(os.Stderr, c.ID)
		for a := 0; a < p.Count; a++ {
			_, y := p.Try(c.Scan, ctx, a)
			row.Outcomes = append(row.Outcomes, y)
			status := "."
			if y.Geometry {
				status = "G"
			}
			if y.Safe && y.Accepted {
				status = "A"
			}
			if !y.Exact {
				status = "E"
			}
			fmt.Fprint(os.Stderr, " ", p.Names[a], status)
		}
		if *original {
			_, stock := p.Try(c.Scan, ctx, -1)
			row.Outcomes = append(row.Outcomes, stock)
			_, field := p.Try(c.Scan, ctx, -2)
			row.Outcomes = append(row.Outcomes, field)
		}
		if e = enc.Encode(row); e != nil {
			log.Fatal(e)
		}
		fmt.Fprintln(os.Stderr)
	})
}
