# External challenge and independent local holdouts
Justin supplied an independent tester's report for research fac8ba2: 11/11 failed on ten reported CC0 models (one model had two files), automatic thin-aware, no hand-adjusted grid/support/spacing. See issue #4. Raw external input hashes/results pending; do not treat this summary as independently reproduced.

Reported failure patterns: bananas and 3DTrenchy activated auto thin-wall handling but had major topology faults. Benchy input itself invalid; gear, elephant, teapot, apple and low-poly Trenchy also failed topology. Ceramic pot, croissant and rubber duck retained topology but exceeded local accuracy and/or face target. Worst-region P95 failed all eleven; four results larger than the input, seven missed target. Preserve these failures rather than optimizing solely for the turbine.

## Local independent test
The local Printables manifest includes verified CC0 Square Gears and two snap-fit hinge STLs unavailable to external tester. Run the same relative goal (.00277 longest extent) and 30% faces (cap 30k), compare baseline, automatic thin-aware, experimental normalized precision selection, and source-detail mesh optimization separately. The turbine target was actually .1 mm / 276.6624 mm longest extent = .0003615 (about 7.66x tighter), so repeat that stricter case too.

```
go run ./cmd/holdoutbench -in path/to/input-only-STLs -relative .00277 -fraction .3 -cap 30000 -attempts 2 -out holdout.json
go run ./cmd/holdoutbench -in path/to/input-only-STLs -relative .0003615 -fraction .3 -cap 30000 -attempts 2 -out strict-holdout.json
go run ./cmd/componentbench -in 'path/to/Square Gears.stl' -relative .00277 -out components
```

- Default and thin-aware: 0/3 accepted at both tolerances. Thin-aware did not activate for any of these three.
- Precision search: both hinge topologies recover at looser tolerance, but worst-region P95 .5708/.4532 exceeds .2659 goal. Square gears preserves neither topology nor accuracy; whole unrestricted field joins/splits distinct components.
- Separate source-detail mesh-only mode: geometry passes 3/3 local at looser goal, but only square gears meets requested 30% triangle count. At stricter goal 0/3 geometry passes. Source-detail is not a source-free recipe or editable CAD.
- Partition square gears' three vertex-connected components and solve independently: 27,134 -> 14,566 generated triangles, area P95 .9364 mm vs .9993 target, worst 1.59 mm, 4 components (source 3), Euler -32 vs -34, 517 crossing pairs, no boundary or nonmanifold edges. **Rejected**: component separation helps closed edges but does not establish clearance, per-component topology or feature accuracy. ZIP of independently generated child DSH files is experimental; not a validated global reconstruction.
- GeometryPass, TargetPass, SizeReduction and Accepted are distinct. Accepted requires all three; also label whether source-free recipe exists. Preserve results even if failure is due to a target budget or input invalidity.

Next: external adversarial review, feature/operation selection with independent validation (especially planar extrusions and multiple components), local error/tessellation budget search, normalized reproducibility and strict topology guard. Do not claim a universal fix on any one holdout.
