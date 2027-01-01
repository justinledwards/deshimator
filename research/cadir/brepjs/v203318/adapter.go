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

// The zero value remains the original contract for existing designs.
type Adapter struct{ Recovery bool }

var _ cadir.AdapterV1 = Adapter{}

func (a Adapter) Target() cadir.Target {
	version := "1"
	if a.Recovery {
		version = "2"
	}
	return cadir.Target{Adapter: "brepjs", AdapterVersion: version, EngineVersion: "20.33.18", KernelVersion: "occt-wasm@5.31.0"}
}
func (a Adapter) Supports(k cadir.Kind) bool {
	switch k {
	case cadir.CommonOp, cadir.PatternCutOp, cadir.SkinOp:
		return a.Recovery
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
	if g.Target != a.Target() || a.Recovery != (g.Schema == cadir.RecoverySchema) {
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
	if a.Recovery {
		add("runtime.mjs", "import {curvePointAt} from 'brepjs/quick';\n"+edgeStart+splineWitness+edgeEnd)
		add("run.mjs", runnerPreamble+recoveryRunner)
	} else {
		add("runtime.mjs", runtimeSource)
		add("run.mjs", runnerSource)
	}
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
		if a.Recovery {
			fmt.Fprintf(&main, "  if (globalThis.process?.env?.CADIR_TRACE) console.log(%s);\n", js(n.ID))
		}
		fmt.Fprintf(&main, "  // %s\n  %s = %s(features, values);\n", comment(n.Name), ref(n.ID), name(n.ID))
		if a.Recovery && (n.Boolean != nil || n.Skin != nil) {
			fmt.Fprintf(&main, "  if (globalThis.process?.env?.CADIR_VALIDATE_STAGES) requireSolid(%s, %s);\n", ref(n.ID), js(n.ID))
		}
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
	case cadir.SkinOp:
		imports = "nurbsSurface, sewShells, solidFromShell, edgesOfFace, wireLoop, wire, extrude, getFaces, subFace, line, curveStartPoint, curveEndPoint, unwrap"
	case cadir.SketchOp:
		imports = "line, threePointArc, bezier, circle, wireLoop, face, unwrap"
		for _, l := range append([]cadir.Loop{n.Sketch.Outer}, n.Sketch.Holes...) {
			for _, c := range l.Curves {
				if c.Kind == cadir.SplineCurve && !strings.Contains(imports, "interpolateCurve") {
					imports += ", interpolateCurve"
				}
			}
		}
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
	case cadir.PatternCutOp:
		imports = "rotate, cut, unwrap"
	case cadir.CommonOp:
		imports = "intersect, unwrap"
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
	case cadir.SkinOp:
		fmt.Fprintf(&s, "  const {travel, section, sides} = %s;\n", js(n.Skin))
		s.WriteString(skinSource)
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
				case cadir.SplineCurve:
					e = "unwrap(interpolateCurve([" + strings.Join(p, ", ") + "], { periodic: " + js(c.Periodic) + ", tolerance: " + js(c.Tolerance) + " }))"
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
		option := ""
		if x.Tolerance > 0 {
			option = ", tolerance: " + js(x.Tolerance)
		}
		fmt.Fprintf(&s, "  return unwrap(loft([%s], { ruled: %t%s }));\n", strings.Join(refs, ", "), x.Ruled, option)
	case cadir.FilletOp, cadir.ChamferOp:
		x := n.Round
		op := string(n.Kind)
		if x.AllEdges {
			fmt.Fprintf(&s, "  return unwrap(%s(%s, %s));\n", op, ref(x.Body), scalar(x.Radius))
		} else {
			fmt.Fprintf(&s, "  const body = %s;\n  const edges = selectEdges(body, %s);\n  return unwrap(%s(body, edges, %s));\n", ref(x.Body), js(x.Edges), op, scalar(x.Radius))
		}
	case cadir.PatternCutOp:
		x := n.Pattern
		fmt.Fprintf(&s, "  let body = %s;\n  const tool = %s;\n  const count = %d;\n", ref(x.Body), ref(x.Tool), x.Count)
		fmt.Fprintf(&s, "  for (let i = 0; i < count; ++i) {\n    const cutter = i ? rotate(tool, i*360/count, {at: %s, axis: %s}) : tool;\n    body = unwrap(cut(body, cutter, {simplify:true, fuzzyValue:%s}));\n  }\n  return body;\n", js(x.Origin), js(norm(x.Axis)), js(x.Tolerance))
	case cadir.CommonOp:
		fmt.Fprintf(&s, "  return unwrap(intersect(%s, %s));\n", ref(n.Boolean.Base), ref(n.Boolean.Tools[0]))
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

const runtimeSource = edgeStart + "if (getCurveType(e) !== 'LINE') return false;" + edgeEnd
const edgeStart = `import { edgeFinder, curveStartPoint, curveEndPoint, getCurveType, isValid, getSolids } from 'brepjs/quick';

const dist = (p, q) => Math.hypot(...p.map((v, i) => v - q[i]));
export function selectEdges(body, witnesses) {
  const edges = edgeFinder().findAll(body);
  const selected = new Set();
  for (const w of witnesses) {
    const matches = edges.filter(e => {
      `
const edgeEnd = `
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
const runnerPreamble = `// Headless execution and geometry smoke check for the generated modules.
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
`
const runnerSource = runnerPreamble + `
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

const recoveryRunner = `
import { importSTEP } from 'brepjs/quick';
import { requireSolid } from './runtime.mjs';
const {assembly} = JSON.parse(await readFile(new URL('./graph.json', import.meta.url)));
for (const part of assembly.parts) {
  if (!part.output) continue;
  const id = part.output, shape = outputs[id];
  console.log('STEP', id);
  const step = unwrap(exportSTEP(shape));
  const path = join(out, id + '.step');
  await writeFile(path, new Uint8Array(await step.arrayBuffer()));
  const saved = unwrap(await importSTEP(new Blob([await readFile(path)])));
  requireSolid(saved, id + ' STEP readback');
  const volumes = {};
  if (process.argv.includes('--check-deflections')) {
    requireSolid(shape, id);
    volumes.nativeVolume = unwrap(measureVolume(shape));
    volumes.stepVolume = unwrap(measureVolume(saved));
    if (![volumes.nativeVolume, volumes.stepVolume].every(v => Number.isFinite(v) && v > 0)) {
      throw new Error('Invalid native or STEP volume for ' + id);
    }
  }
  console.log('STL', id);
  const stl = unwrap(exportSTL(shape, { binary:true, tolerance:part.chord, angularTolerance:part.angle }));
  await writeFile(join(out, id + '.stl'), new Uint8Array(await stl.arrayBuffer()));
  const check = unwrap(exportSTL(saved, { binary:true, tolerance:part.chord, angularTolerance:part.angle }));
  await writeFile(join(out, id + '.readback.stl'), new Uint8Array(await check.arrayBuffer()));
  // Read fresh STEP instances so a previously cached triangulation
  // cannot quietly satisfy a different deflection request.
  if (process.argv.includes('--check-deflections')) {
    for (const [tag, linear, angular] of [['coarse',2,1.75],['fine',.5,.5]]) {
      const solid = unwrap(await importSTEP(new Blob([await readFile(path)])));
      requireSolid(solid, id + ' ' + tag);
      const mesh = unwrap(exportSTL(solid, {binary:true, tolerance:part.chord*linear,
          angularTolerance:part.angle*angular}));
      await writeFile(join(out,id+'.'+tag+'.stl'),new Uint8Array(await mesh.arrayBuffer()));
    }
  }
  results.push({id, stepReadback:true, bounds:getBounds(shape), ...volumes});
}
await writeFile(join(out,'native-report.json'), JSON.stringify({engine:lock,results},null,2)+'\n');
`

// Ruled lofts can represent a straight generator as a spline. Check the
// full witness interval before accepting a unique endpoint match.
const splineWitness = `if (getCurveType(e) !== 'LINE') {
        const p = curveStartPoint(e), q = curveEndPoint(e);
        if (![.25,.5,.75].every(t => dist(curvePointAt(e, t),
            p.map((v,i) => v*(1-t)+q[i]*t)) <= w.tolerance)) return false;
      }
      if (w.subspan) {
        const x = curveStartPoint(e), y = curveEndPoint(e);
        const d = y.map((v,i) => v-x[i]), len = dist(x,y);
        if (len < dist(w.start,w.end)) return false;
        return [w.start,w.end].every(p => {
          const t = d.reduce((s,v,i)=>s+v*(p[i]-x[i]),0)/(len*len);
          return t>0 && t<1 && dist(p,x.map((v,i)=>v+t*d[i]))<=w.tolerance;
        });
      }`

// Closure edges share the side control curves. Parallel ruled closure strips
// use an extruded constant-width carrier trimmed by those exact side edges.
// This avoids concave variable-width UV seams in the native mesher.
// The research branch retains independent tessellation and fit checks.
const skinSource = `
  const add = (a,b) => [a[0]+b[0], a[1]+b[1], a[2]+b[2]];
  const sub = (a,b) => [a[0]-b[0], a[1]-b[1], a[2]-b[2]];
  const mul = (a,k) => [a[0]*k, a[1]*k, a[2]*k];
  const dot = (a,b) => a[0]*b[0]+a[1]*b[1]+a[2]*b[2];
  const norm = a => Math.hypot(a[0], a[1], a[2]);
  const dist = (a,b) => norm(sub(a,b));
  const [left,right] = sides.map(net => net.map(row => row.map(h => h.position)));
  const lineB = {degree:1,knots:[0,1],multiplicities:[2,2]};
  const patch = (u,v,poles) => unwrap(nurbsSurface({
    degreeU:u.degree, degreeV:v.degree, knotsU:u.knots, knotsV:v.knots,
    multiplicitiesU:u.multiplicities, multiplicitiesV:v.multiplicities, poles
  }));
  const strip = (p,a,b) => patch(p,lineB,a.map((x,i)=>[x,b[i]]));
  const edgeOf = (f,p,q) => {
    let best=null, bestErr=Infinity;
    for (const e of edgesOfFace(f)) {
      const a=curveStartPoint(e), b=curveEndPoint(e);
      const err=Math.min(dist(a,p)+dist(b,q), dist(a,q)+dist(b,p));
      if (err<bestErr) { bestErr=err; best=e; }
    }
    return best;
  };
  const trimmedStrip = (p,A,B,faceA,faceB) => {
    let sum=[0,0,0], maxW=0;
    for (let i=0;i<A.length;i++) { const d=sub(B[i],A[i]); sum=add(sum,d); maxW=Math.max(maxW,norm(d)); }
    const len = norm(sum);
    if (len <= 0) return strip(p, A, B);
    const e=mul(sum, 1/len);
    let maxRes = 0, sMin = Infinity, sMax = -Infinity;
    for (let i=0;i<A.length;i++) {
      const d = sub(B[i], A[i]);
      const res = norm(sub(d, mul(e, dot(d, e)))) * 0.5;
      maxRes = Math.max(maxRes, res);
      sMin = Math.min(sMin, dot(A[i], e), dot(B[i], e));
      sMax = Math.max(sMax, dot(A[i], e), dot(B[i], e));
    }
    if (maxRes > maxW * 0.005) return strip(p, A, B);
    const pad = (sMax - sMin) * 0.15;
    const lo = sMin - pad, hi = sMax + pad;
    const extA=[], extB=[];
    for (let i=0;i<A.length;i++) {
      const m = mul(add(A[i],B[i]),0.5);
      const mp = sub(m, mul(e, dot(m, e)));
      extA.push(add(mp, mul(e, lo)));
      extB.push(add(mp, mul(e, hi)));
    }
    const tmp = strip(p, extA, extB);
    const eCurve = edgeOf(tmp, extA[0], extA.at(-1));
    const extruded = unwrap(extrude(unwrap(wire([eCurve])), mul(e, hi - lo)));
    const carrier = getFaces(extruded)[0];
    const w = unwrap(wireLoop([edgeOf(faceA, A[0], A.at(-1)), line(A.at(-1), B.at(-1)), edgeOf(faceB, B[0], B.at(-1)), line(B[0], A[0])]));
    return subFace(carrier, w);
  };
  const {degree,knots,multiplicities} = section;
  let start = 0, first = 0;
  const faces = [];
  let botL, botR, topL, topR;
  for (let end=1; end<knots.length; end++) {
    if (multiplicities[end] < degree) continue;
    const span = {degree,knots:knots.slice(start,end+1),
        multiplicities:[degree+1,...multiplicities.slice(start+1,end),degree+1]};
    const count = span.multiplicities.reduce((a,b)=>a+b,0)-degree-1;
    const rev = {degree,knots:span.knots.map(x=>knots[start]+knots[end]-x).reverse(),
        multiplicities:span.multiplicities.slice().reverse()};
    const [a,b] = [left,right].map(net=>net.map(r=>r.slice(first,first+count)));
    const lf = patch(travel,span,a), rf = patch(travel,rev,b.map(r=>r.slice().reverse()));
    if (start===0) { botL=lf; botR=rf; }
    topL=lf; topR=rf;
    faces.push(lf, rf, strip(span,a[0],b[0]), strip(span,b.at(-1),a.at(-1)));
    first += count-1;
    start = end;
  }
  faces.push(
    trimmedStrip(travel, right.map(r=>r[0]), left.map(r=>r[0]), botR, botL),
    trimmedStrip(travel, left.map(r=>r.at(-1)), right.map(r=>r.at(-1)), topL, topR)
  );
  return unwrap(solidFromShell(unwrap(sewShells(faces))));
`
