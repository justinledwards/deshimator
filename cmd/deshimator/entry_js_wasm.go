package main

import (
	"bytes"
	"deshimator/solver"
	"encoding/json"
	"fmt"
	"net/url"
	"runtime/debug"
	"syscall/js"
)

const wasmMaxBytes = 32 << 20
const wasmMaxTriangles = 250000

type wasmResponse struct {
	Body  any    `json:"body,omitempty"`
	Error string `json:"error,omitempty"`
}

func wasmWrite(v wasmResponse) string {
	b, e := json.Marshal(v)
	if e != nil {
		return `{"error":"cannot serialize response"}`
	}
	return string(b)
}
func wasmRequest(this js.Value, args []js.Value) (ret any) {
	defer func() {
		if e := recover(); e != nil {
			ret = wasmWrite(wasmResponse{Error: fmt.Sprint("WASM solve refused: ", e)})
		}
	}()
	fail := func(e error) string { return wasmWrite(wasmResponse{Error: e.Error()}) }
	ok := func(v any) string { return wasmWrite(wasmResponse{Body: v}) }
	if len(args) != 2 {
		return fail(fmt.Errorf("expected URL and Uint8Array"))
	}
	u, e := url.Parse(args[0].String())
	if e != nil {
		return fail(e)
	}
	n := args[1].Get("byteLength").Int()
	if n < 0 || n > wasmMaxBytes {
		return fail(fmt.Errorf("WASM input exceeds 32 MiB preview limit"))
	}
	raw := make([]byte, n)
	if js.CopyBytesToGo(raw, args[1]) != n {
		return fail(fmt.Errorf("incomplete input"))
	}
	q := u.Query()
	o, e := queryOptions(q)
	if e != nil {
		return fail(e)
	}
	// The worker receives only the first candidate for this request, to keep
	// preview memory bounded during retries. This has no effect on validation.
	if u.Path == "/api/demo" || (u.Path == "/api/reconstruct" && q.Get("mesh-preview") != "true" && q.Get("assembly-inspect") != "true" && q.Get("assembly-choice") == "") {
		if cb := js.Global().Get("deshimatorWasmProgress"); cb.Type() == js.TypeFunction {
			sent := false
			o.OnCandidate = func(m solver.Mesh) {
				if sent {
					return
				}
				sent = true
				if b, err := json.Marshal(m); err == nil {
					cb.Invoke(string(b))
				}
			}
		}
	}
	switch u.Path {
	case "/api/import":
		r, c, e := readDSH(bytes.NewReader(raw))
		if e != nil {
			return fail(e)
		}
		var stl bytes.Buffer
		if e = solver.WriteSTL(&stl, r.Mesh); e != nil {
			return fail(e)
		}
		return ok(map[string]any{"mesh": r.Mesh, "stl": stl.Bytes(), "config": c, "imported": true, "solveMs": r.TotalMS, "stream": r.Stream})
	case "/api/demo":
		s, e := solver.Demo(q.Get("kind"))
		if e != nil {
			return fail(e)
		}
		r, e := webBuild(s, o, q)
		if e != nil {
			return fail(e)
		}
		return ok(r)
	case "/api/reconstruct":
		name := q.Get("name")
		if !supported(name) {
			return fail(fmt.Errorf("unsupported source mesh"))
		}
		s, e := solver.LoadScanReader(name, bytes.NewReader(raw), 1)
		if e != nil {
			return fail(e)
		}
		if len(s.Index)/3 > wasmMaxTriangles {
			return fail(fmt.Errorf("WASM preview limited to 250,000 input triangles"))
		}
		if q.Get("lod") == "true" {
			var progress func(solver.LODLevel)
			if cb := js.Global().Get("deshimatorWasmProgress"); cb.Type() == js.TypeFunction {
				progress = func(l solver.LODLevel) {
					if b, err := json.Marshal(map[string]any{"lodLevel": l, "mesh": l.Mesh}); err == nil {
						cb.Invoke(string(b))
					}
				}
			}
			result, err := buildWebLOD(s, q, progress)
			if err != nil {
				return fail(err)
			}
			return ok(result)
		}
		if q.Get("mesh-preview") == "true" {
			return ok(map[string]any{"mesh": solver.Mesh{Position: s.Position, Index: s.Index, Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}})
		}
		if q.Get("assembly-inspect") == "true" {
			p, e := solver.InspectAssembly(s)
			if e != nil {
				return fail(e)
			}
			out := map[string]any{"preview": p, "mergeAvailable": false}
			if p.Components > 1 {
				out["mesh"] = solver.Mesh{Position: s.Position, Index: s.Index, Vertices: len(s.Position) / 3, Triangles: len(s.Index) / 3}
			}
			return ok(out)
		}
		if q.Get("assembly-choice") == "merge" {
			return fail(fmt.Errorf("native Boolean union unavailable in browser preview"))
		}
		if q.Get("assembly-choice") != "" {
			r, e := webComponentAssembly(s, o, q)
			if e != nil {
				return fail(e)
			}
			return ok(r)
		}
		r, e := webBuild(s, o, q)
		if e != nil {
			return fail(e)
		}
		return ok(r)
	default:
		return fail(fmt.Errorf("unknown browser solver endpoint"))
	}
}
func main() {
	// Linear memory cannot shrink. Collect temporary adjacency and BVH
	// allocations promptly across repeated requests in a mobile worker.
	debug.SetMemoryLimit(256 << 20)
	debug.SetGCPercent(40)
	js.Global().Set("deshimatorWebRequest", js.FuncOf(wasmRequest))
	js.Global().Set("deshimatorWasmReady", true)
	select {}
}
