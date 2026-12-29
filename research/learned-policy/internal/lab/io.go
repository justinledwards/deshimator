package lab

import (
	"encoding/json"
	"io"
	"os"

	p "deshimator/policy"
)

func Read(file string) ([]p.Row, error) {
	f, e := os.Open(file)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	d := json.NewDecoder(f)
	var rows []p.Row
	for {
		var r p.Row
		if e = d.Decode(&r); e == io.EOF {
			return rows, nil
		}
		if e != nil {
			return nil, e
		}
		rows = append(rows, r)
	}
}
