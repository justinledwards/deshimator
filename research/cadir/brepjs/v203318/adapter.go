// Package v203318 emits readable ECMAScript modules for BRepJS 20.33.18.
// This package is deliberately versioned; no automatic latest-kernel fallback.
package v203318

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"deshimator/research/cadir"
)

type Adapter struct{}

var _ cadir.AdapterV1 = Adapter{}

func (Adapter) Target() cadir.Target {
	return cadir.Target{Adapter: "brepjs", AdapterVersion: "1", EngineVersion: "20.33.18", KernelVersion: "occt-wasm@5.31.0"}
}
func (Adapter) Supports(k cadir.Kind) bool {
	switch k {
	case cadir.SketchOp, cadir.ExtrudeOp, cadir.RevolveOp, cadir.LoftOp, cadir.FilletOp, cadir.ChamferOp, cadir.UnionOp, cadir.CutOp, cadir.TranslateOp:
		return true
	}
	return false
}
func js(x any) string {
	s, e := json.Marshal(x)
	if e != nil {
		panic(e)
	}
	return string(s)
}
func name(id cadir.ID) string { return "build_" + strings.ReplaceAll(string(id), "-", "_") }
func scalar(s cadir.Scalar) string {
	if s.Literal != nil {
		return strconv.FormatFloat(*s.Literal, 'g', -1, 64)
	}
	return "parameters[" + js(s.Parameter) + "]"
}
func ref(id cadir.ID) string { return "features[" + js(id) + "]" }
func norm(v cadir.Vec3) cadir.Vec3 {
	m := math.Max(math.Abs(v[0]), math.Max(math.Abs(v[1]), math.Abs(v[2])))
	v = cadir.Vec3{v[0] / m, v[1] / m, v[2] / m}
	l := math.Hypot(math.Hypot(v[0], v[1]), v[2])
	return cadir.Vec3{v[0] / l, v[1] / l, v[2] / l}
}
func comment(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ", "\u2028", " ", "\u2029", " ").Replace(s)
}

// Compile emits a narrative main file, small per-feature modules and pinned
// dependencies. The JSON graph remains the editor source of truth.
func (a Adapter) Compile(g cadir.Graph) (cadir.Bundle, error) {
	if err := g.Validate(); err != nil {
		return cadir.Bundle{}, err
	}
	if g.Target != a.Target() {
		return cadir.Bundle{}, fmt.Errorf("graph target is not this adapter")
	}
	ordered, err := g.Ordered()
	if err != nil {
		return cadir.Bundle{}, err
	}
	b := cadir.Bundle{Target: a.Target(), Entry: "main.mjs"}
	add := func(path, content string) { b.Files = append(b.Files, cadir.File{Path: path, Data: []byte(content)}) }
	data, err := g.Marshal()
	if err != nil {
		return b, err
	}
	add("graph.json", string(data)+"\n")
	add("package.json", `{
  "name": "deshimator-editor-rebuild",
  "private": true,
  "type": "module",
  "dependencies": { "brepjs": "20.33.18", "occt-wasm": "5.31.0" }
}
`)
	add("runtime.mjs", runtimeSource)
	add("run.mjs", runnerSource)
	var main strings.Builder
	main.WriteString("// " + comment(g.Name) + " — generated from the CAD operation graph.\n")
	main.WriteString("// Edit parameters/handles in graph.json and regenerate, or use the editor.\n")
	main.WriteString("import { requireSolid } from './runtime.mjs';\n")
	for _, n := range ordered {
		m, e := featureModule(n)
		if e != nil {
			return b, e
		}
		add("features/"+string(n.ID)+".mjs", m)
		fmt.Fprintf(&main, "import { %s } from './features/%s.mjs';\n", name(n.ID), n.ID)
	}
	main.WriteString("\nexport const parameters = Object.freeze({\n")
	params := append([]cadir.Parameter(nil), g.Parameters...)
	sort.Slice(params, func(i, j int) bool { return params[i].ID < params[j].ID })
	for _, p := range params {
		fmt.Fprintf(&main, "  %s: %s, // %s\n", js(p.ID), js(p.Value), comment(p.Name))
	}
	main.WriteString("});\nconst parameterLimits = Object.freeze({\n")
	for _, p := range params {
		fmt.Fprintf(&main, "  %s: { min: %s, max: %s },\n", js(p.ID), js(p.Min), js(p.Max))
	}
	main.WriteString("});\n\nexport function rebuild(overrides = {}) {\n  for (const [key, value] of Object.entries(overrides)) {\n    if (!Object.hasOwn(parameterLimits, key) || !Number.isFinite(value)) throw new Error('Unknown or invalid parameter: ' + key);\n    const { min, max } = parameterLimits[key];\n    if ((min !== null && value < min) || (max !== null && value > max)) throw new Error('Parameter outside limits: ' + key);\n  }\n  const values = { ...parameters, ...overrides };\n  const features = Object.create(null);\n")
	layerNames := map[cadir.ID]string{}
	for _, l := range g.Layers {
		layerNames[l.ID] = l.Name
	}
	var last cadir.ID
	for _, n := range ordered {
		if n.Layer != last {
			fmt.Fprintf(&main, "\n  // %s\n", comment(layerNames[n.Layer]))
			last = n.Layer
		}
		fmt.Fprintf(&main, "  // %s\n  %s = %s(features, values);\n", comment(n.Name), ref(n.ID), name(n.ID))
	}
	main.WriteString("\n  const outputs = {\n")
	for _, id := range g.Outputs {
		fmt.Fprintf(&main, "    %s: requireSolid(%s, %s),\n", js(id), ref(id), js(id))
	}
	main.WriteString("  };\n  return { features, outputs };\n}\n")
	add("main.mjs", main.String())
	return b, nil
}
func featureModule(n cadir.Node) (string, error) {
	var s strings.Builder
	fmt.Fprintf(&s, "// %s [%s]\n", comment(n.Name), n.ID)
	var imports string
	switch n.Kind {
	case cadir.SketchOp:
		imports = "line, threePointArc, bezier, circle, wireLoop, face, unwrap"
	case cadir.ExtrudeOp:
		imports = "extrude, unwrap"
	case cadir.RevolveOp:
		imports = "revolve, unwrap"
	case cadir.LoftOp:
		imports = "loft, unwrap"
	case cadir.FilletOp:
		imports = "fillet, unwrap"
	case cadir.ChamferOp:
		imports = "chamfer, unwrap"
	case cadir.UnionOp:
		imports = "fuseAll, unwrap"
	case cadir.CutOp:
		imports = "cutAll, unwrap"
	case cadir.TranslateOp:
		imports = "translate"
	default:
		return "", fmt.Errorf("unsupported %s", n.Kind)
	}
	fmt.Fprintf(&s, "import { %s } from 'brepjs/quick';\n", imports)
	if n.Round != nil && !n.Round.AllEdges {
		s.WriteString("import { selectEdges } from '../runtime.mjs';\n")
	}
	fmt.Fprintf(&s, "\nexport function %s(features, parameters) {\n", name(n.ID))
	switch n.Kind {
	case cadir.SketchOp:
		x := n.Sketch
		s.WriteString("  const handles = {\n")
		for _, h := range x.Handles {
			fmt.Fprintf(&s, "    %s: %s,\n", js(h.ID), js(h.Position))
		}
		s.WriteString("  };\n")
		loops := append([]cadir.Loop{x.Outer}, x.Holes...)
		for i, l := range loops {
			fmt.Fprintf(&s, "  // Closed profile: %s\n  const loop%d = unwrap(wireLoop([\n", l.ID, i)
			for _, c := range l.Curves {
				p := []string{}
				for _, id := range c.Handles {
					p = append(p, "handles["+js(id)+"]")
				}
				var e string
				switch c.Kind {
				case cadir.LineCurve:
					e = "line(" + strings.Join(p, ", ") + ")"
				case cadir.ArcCurve:
					e = "threePointArc(" + strings.Join(p, ", ") + ")"
				case cadir.BezierCurve:
					e = "unwrap(bezier([" + strings.Join(p, ", ") + "]))"
				case cadir.CircleCurve:
					e = "circle(" + scalar(*c.Radius) + ", { at: " + p[0] + ", axis: " + js(norm(*c.Normal)) + " })"
				}
				fmt.Fprintf(&s, "    %s, // %s\n", e, c.ID)
			}
			s.WriteString("  ]));\n")
		}
		holes := []string{}
		for i := 1; i < len(loops); i++ {
			holes = append(holes, fmt.Sprintf("loop%d", i))
		}
		fmt.Fprintf(&s, "  return { wire: loop0, face: unwrap(face(loop0, [%s])) };\n", strings.Join(holes, ", "))
	case cadir.ExtrudeOp:
		x := n.Extrude
		fmt.Fprintf(&s, "  const distance = %s;\n  const direction = %s;\n  return unwrap(extrude(%s.face, direction.map(component => component * distance)));\n", scalar(x.Distance), js(norm(x.Direction)), ref(x.Profile))
	case cadir.RevolveOp:
		x := n.Revolve
		fmt.Fprintf(&s, "  return unwrap(revolve(%s.face, { axis: %s, at: %s, angle: %s }));\n", ref(x.Profile), js(norm(x.Axis)), js(x.Origin), scalar(x.Angle))
	case cadir.LoftOp:
		x := n.Loft
		refs := []string{}
		for _, p := range x.Profiles {
			refs = append(refs, ref(p)+".wire")
		}
		fmt.Fprintf(&s, "  return unwrap(loft([%s], { ruled: %t }));\n", strings.Join(refs, ", "), x.Ruled)
	case cadir.FilletOp, cadir.ChamferOp:
		x := n.Round
		op := string(n.Kind)
		if x.AllEdges {
			fmt.Fprintf(&s, "  return unwrap(%s(%s, %s));\n", op, ref(x.Body), scalar(x.Radius))
		} else {
			fmt.Fprintf(&s, "  const body = %s;\n  const edges = selectEdges(body, %s);\n  return unwrap(%s(body, edges, %s));\n", ref(x.Body), js(x.Edges), op, scalar(x.Radius))
		}
	case cadir.UnionOp, cadir.CutOp:
		x := n.Boolean
		refs := []string{}
		for _, p := range x.Tools {
			refs = append(refs, ref(p))
		}
		if n.Kind == cadir.UnionOp {
			fmt.Fprintf(&s, "  return unwrap(fuseAll([%s, %s]));\n", ref(x.Base), strings.Join(refs, ", "))
		} else {
			fmt.Fprintf(&s, "  return unwrap(cutAll(%s, [%s]));\n", ref(x.Base), strings.Join(refs, ", "))
		}
	case cadir.TranslateOp:
		x := n.Translate
		fmt.Fprintf(&s, "  return translate(%s, %s);\n", ref(x.Body), js(x.Vector))
	}
	s.WriteString("}\n")
	return s.String(), nil
}

const runtimeSource = `import { edgeFinder, curveStartPoint, curveEndPoint, getCurveType, isValid, getSolids } from 'brepjs/quick';

const dist = (p, q) => Math.hypot(...p.map((v, i) => v - q[i]));
export function selectEdges(body, witnesses) {
  const edges = edgeFinder().findAll(body);
  const selected = new Set();
  for (const w of witnesses) {
    const matches = edges.filter(e => {
      if (getCurveType(e) !== 'LINE') return false;
      const a = curveStartPoint(e), b = curveEndPoint(e);
      return (dist(a, w.start) <= w.tolerance && dist(b, w.end) <= w.tolerance)
          || (dist(a, w.end) <= w.tolerance && dist(b, w.start) <= w.tolerance);
    });
    if (matches.length !== 1) throw new Error('Ambiguous or missing semantic edge: ' + JSON.stringify(w));
    const index = edges.indexOf(matches[0]);
    if (selected.has(index)) throw new Error('Repeated edge witness');
    selected.add(index);
  }
  return [...selected].map(i => edges[i]);
}
export function requireSolid(shape, id) {
  if (!isValid(shape) || getSolids(shape).length !== 1) throw new Error('Invalid native solid: ' + id);
  return shape;
}
`
const runnerSource = `// Headless execution and geometry smoke check for the generated modules.
import { readFile, writeFile, mkdir } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { dirname, join } from 'node:path';
import { rebuild } from './main.mjs';
import { exportSTEP, exportSTL, measureVolume, getBounds, unwrap } from 'brepjs/quick';

const lock = { brepjs: '20.33.18', 'occt-wasm': '5.31.0' };
for (const [pkg, expected] of Object.entries(lock)) {
  let dir = dirname(fileURLToPath(import.meta.resolve(pkg === 'brepjs' ? 'brepjs/quick' : pkg)));
  for (;;) {
    const parent = dirname(dir);
    let info;
    try { info = JSON.parse(await readFile(join(dir, 'package.json'), 'utf8')); } catch {}
    if (info?.name === pkg) {
      if (info.version !== expected) throw new Error(pkg + ' version mismatch: ' + info.version);
      break;
    }
    if (dir === parent) throw new Error('Cannot verify version of ' + pkg);
    dir = parent;
  }
}
const out = process.argv[2] ?? 'exports';
await mkdir(out, { recursive: true });
const { outputs } = rebuild();
const results = [];
for (const [id, shape] of Object.entries(outputs)) {
  const step = unwrap(exportSTEP(shape));
  const stl = unwrap(exportSTL(shape, { binary: true, tolerance: 0.01, angularTolerance: 0.1 }));
  await writeFile(join(out, id + '.step'), new Uint8Array(await step.arrayBuffer()));
  await writeFile(join(out, id + '.stl'), new Uint8Array(await stl.arrayBuffer()));
  results.push({ id, volume: unwrap(measureVolume(shape)), bounds: getBounds(shape) });
}
await writeFile(join(out, 'native-report.json'), JSON.stringify({ engine: lock, results }, null, 2) + '\n');
console.log(JSON.stringify(results));
`
