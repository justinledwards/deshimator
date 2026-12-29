// Export one deterministic synthetic input for standalone CLI checks.
package main

import (
	"deshimator/internal/lab"
	"encoding/json"
	"fmt"
	"log"
	"os"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: fixture ID")
	}
	found := false
	for split, n := range []int{4, 3, 4} {
		lab.Cases(split, n, func(c lab.Case) {
			if c.ID != os.Args[1] {
				return
			}
			if e := json.NewEncoder(os.Stdout).Encode(c.Scan); e != nil {
				log.Fatal(e)
			}
			fmt.Fprintf(os.Stderr, "-target %d -relative-goal %g\n", c.Target, c.Goal)
			found = true
		})
	}
	if !found {
		log.Fatal("no such synthetic ID")
	}
}
