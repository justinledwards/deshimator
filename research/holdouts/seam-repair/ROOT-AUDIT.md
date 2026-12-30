# Independent integrated repair audit, Dec 30

Codex worktree `67289d1` integrated after the GF1 holdout qualification. This is research-only and the default behavior remains unchanged.

A clean rebuild of the integrated CLI and standalone written-STL auditor reproduced both frozen Benchy variants: original input hash `6ab57f1c3f8e86bc3cbd302c6fa6270acf06277c6335454e922419c25d42e97e`, transformed input from the existing frozen matrix. Both repaired STLs, GF1 30,000-triangle STLs and compressed recipes were byte-identical to the worker's outputs. Both GF1 recipes unpacked exactly. Independent written-STL audit found zero boundary, winding, fan, nonmanifold, degenerate, duplicate or illegal intersection findings in all four files, preserving Euler -8 and one component.

| Case | Repair | Changed vertices | Max displacement (source units) | GF1 area P95 | Exact replay |
|---|---|---:|---:|---:|---|
| Classic | 225706→225154 tris | 103 | .000690281 | .062878 | yes |
| Transformed | 225706→225154 tris | 94 | .00255716 | .2139 | yes |

Classic output has exact original axis extrema; signed volume after the exact topology pass and unfolding is 15550.531015103 → 15550.531001078. The independent dense vertex/centroid nearest-distance check found maximum forward/reverse error .000549242/.000372849 against the actual raw source; the fixed-connectivity bound and more detailed site probes are in the worker report. Original raw GF1 still exits 1, without producing a mesh. The integrated source-derived 30k mode also matched the worker STL exactly, passed the standalone written-STL audit, and achieved area P95 .010175 (versus .062878 GF1), with legible lettering.

Negative controls independently reproduced: intersecting multi-shell bananas refuse unchanged (exit 2); teapot reports 24→18 conflicts but refuses and returns the diagnostic prepass (exit 2). Synthetic legacy organic recipe replayed exactly (1,000 tris); all Go tests and vet passed, including fold tests, independent SAT auditor tests and existing solver tests. No need to access private human scans for this opt-in-only path. The worker's full 25-case matrix is retained, not claimed to be an independent 25-case rerun. It found 13 verified-clean sources, four repairs (three new unfold), eight refusals; 3/4 repaired cases strict GF1, one failed per-shell fit. No general repair or RE claim.

The independent visual report is important: GF1 misses the stern inscription before reduction as well as after; do not confuse percentile accuracy with feature preservation. Next work should protect small relief/trim evidence at measurement time, validate each feature and use signed/local error as feedback, alongside broader independent repair testing on the new unseen cohort. Source-detail output is source-derived, not a compact editable recipe.
