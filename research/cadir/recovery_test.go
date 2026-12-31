package cadir_test

import (
	"bytes"
	"deshimator/research/cadir"
	v "deshimator/research/cadir/brepjs/v203318"
	"testing"
)

func TestRecoveryContract(t *testing.T) {
	a := v.Adapter{Recovery: true}
	basis := cadir.Basis{Degree: 1, Knots: []float64{0, 1}, Multiplicities: []int{2, 2}}
	skin := &cadir.Skin{Travel: basis, Section: basis}
	for i := range 2 {
		for j := range 2 {
			var row []cadir.Handle
			for k := range 2 {
				id := cadir.ID(string(rune('a' + 4*i + 2*j + k)))
				row = append(row, cadir.Handle{ID: id, Position: cadir.Vec3{float64(j), float64(i), float64(k)}})
			}
			skin.Sides[i] = append(skin.Sides[i], row)
		}
	}
	g := cadir.Graph{Name: "Test volume", Units: "mm", Target: a.Target(), Schema: cadir.RecoverySchema,
		Layers:    []cadir.Layer{{ID: "part", Name: "Part"}},
		Nodes:     []cadir.Node{{ID: "shell", Layer: "part", Name: "Shell", Kind: cadir.SkinOp, Skin: skin}},
		Outputs:   []cadir.ID{"shell"},
		Assembly:  &cadir.Assembly{Parts: []cadir.Part{{ID: "part", Output: "shell", SourceArea: 6, Family: "skin", Chord: .02, Angle: .2}}},
		Questions: []cadir.Question{{ID: "audit", Status: "solved", Feature: "shell", Summary: "Checked", Evidence: &cadir.Evidence{Area: 6}}},
	}
	data, err := g.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	restored, err := cadir.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Compile(restored); err != nil {
		t.Fatal(err)
	}
	edit, err := g.MoveHandle("shell", "c", cadir.Vec3{2, 0, 0})
	if err != nil {
		t.Fatal(err)
	}
	q := edit.Graph.Questions[0]
	if q.Status != "ambiguous" || q.Evidence != nil || g.Questions[0].Status != "solved" {
		t.Error("stale acceptance after edit")
	}
	if data2, _ := g.Marshal(); !bytes.Equal(data, data2) {
		t.Error("mutated original")
	}
	if _, err = cadir.Decode(append(data, []byte("{}")...)); err == nil {
		t.Error("accepted trailing bytes")
	}
	g.Assembly.Parts[0].Output = "absent"
	if g.Validate() == nil {
		t.Error("unbound component")
	}
	g.Assembly.Parts[0].Output = "shell"
	skin.Section.Multiplicities = []int{2, 3}
	if g.Validate() == nil {
		t.Error("invalid knot multiplicity")
	}
}
