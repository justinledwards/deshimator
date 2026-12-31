package cadir

import "math"

// Example is a model-agnostic smoke fixture: a drilled and filleted block,
// independent revolved ring and two-section loft. Nothing is Benchy-specific.
func Example(target Target) Graph {
	layer := func(id ID, name string) Layer { return Layer{id, name} }
	node := func(id ID, label string, layer ID, order int, k Kind) Node {
		return Node{ID: id, Name: label, Layer: layer, Order: order, Kind: k}
	}
	box := func(id ID, label string, layer ID, order int, pts ...Vec3) Node {
		n := node(id, label, layer, order, SketchOp)
		s := &Sketch{Outer: Loop{ID: "outline"}}
		for i, p := range pts {
			from := ID(string(rune('a' + i)))
			to := ID(string(rune('a' + (i+1)%len(pts))))
			s.Handles = append(s.Handles, Handle{ID: from, Position: p})
			s.Outer.Curves = append(s.Outer.Curves, Curve{ID: "edge-" + from, Kind: LineCurve, Handles: []ID{from, to}})
		}
		n.Sketch = s
		return n
	}
	minRadius, maxRadius := 0.1, 1.5
	base := box("base-profile", "Sketch rectangular base", "block", 0, Vec3{0, 0, 0}, Vec3{30, 0, 0}, Vec3{30, 20, 0}, Vec3{0, 20, 0})
	body := node("base-solid", "Extrude the base", "block", 1, ExtrudeOp)
	body.Extrude = &Extrude{Profile: base.ID, Direction: Vec3{0, 0, 1}, Distance: Lit(8)}
	radius := Lit(3.0)
	normal := Vec3{0, 0, 1}
	hole := node("bore-profile", "Locate the bore", "block", 2, SketchOp)
	hole.Sketch = &Sketch{Handles: []Handle{{ID: "center", Position: Vec3{15, 10, -1}}}, Outer: Loop{ID: "outline", Curves: []Curve{{ID: "circle", Kind: CircleCurve, Handles: []ID{"center"}, Radius: &radius, Normal: &normal}}}}
	tool := node("bore-tool", "Extrude bore cutter through the base", "block", 3, ExtrudeOp)
	tool.Extrude = &Extrude{Profile: hole.ID, Direction: Vec3{0, 0, 1}, Distance: Lit(10)}
	cut := node("drilled-block", "Subtract the bore", "block", 4, CutOp)
	cut.Boolean = &Boolean{Base: body.ID, Tools: []ID{tool.ID}}
	fil := node("finished-block", "Round the measured vertical edge", "block", 5, FilletOp)
	fil.Round = &Round{Body: cut.ID, Radius: Param("edge-radius"), Edges: []EdgeWitness{{Start: Vec3{0, 0, 0}, End: Vec3{0, 0, 8}, Tolerance: .0001}}}
	ring := box("ring-profile", "Sketch an annular cross-section", "turned", 0, Vec3{4, 0, 0}, Vec3{6, 0, 0}, Vec3{6, 0, 4}, Vec3{4, 0, 4})
	rev := node("ring", "Revolve profile around Z", "turned", 1, RevolveOp)
	rev.Revolve = &Revolve{Profile: ring.ID, Axis: Vec3{0, 0, 1}, Origin: Vec3{}, Angle: Lit(2 * math.Pi)}
	ringPlaced := node("placed-ring", "Position the independent ring", "turned", 2, TranslateOp)
	ringPlaced.Translate = &Translate{Body: rev.ID, Vector: Vec3{45, 0, 0}}
	low := box("loft-low", "Sketch lower section", "loft", 0, Vec3{0, 35, 0}, Vec3{12, 35, 0}, Vec3{12, 47, 0}, Vec3{0, 47, 0})
	high := box("loft-high", "Sketch upper section", "loft", 1, Vec3{2, 37, 10}, Vec3{10, 37, 10}, Vec3{10, 45, 10}, Vec3{2, 45, 10})
	loft := node("tapered-solid", "Loft between sections", "loft", 2, LoftOp)
	loft.Loft = &Loft{Profiles: []ID{low.ID, high.ID}, Ruled: true}
	return Graph{Schema: SchemaVersion, Name: "Editable fixture", Units: "mm", Target: target,
		Layers:     []Layer{layer("block", "01 / Block and bore"), layer("turned", "02 / Independent turned ring"), layer("loft", "03 / Tapered loft")},
		Parameters: []Parameter{{ID: "edge-radius", Name: "Visible edge fillet radius (mm)", Value: 1, Min: &minRadius, Max: &maxRadius}},
		Nodes:      []Node{base, body, hole, tool, cut, fil, ring, rev, ringPlaced, low, high, loft}, Outputs: []ID{fil.ID, ringPlaced.ID, loft.ID},
		Questions: []Question{{ID: "review-radius", Feature: fil.ID, Status: "candidate", Summary: "Example review item: choose the intended edge radius", Alternatives: []Alternative{{Label: "1 mm nominal"}, {Label: "Adjust radius in editor"}}}}}
}
