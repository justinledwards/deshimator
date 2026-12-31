# Prototype: radial pattern recovery from tessellated geometry

This is a measured reconstruction route on top of DSH checkpoint 6686732.
The normal CAD CLI now dispatches to it automatically when coaxial evidence
and repeated recess confidence pass the independent gates. Trenchy as a whole and its four
connected components fail the original shell/deck family gate. Both 39,840-face
axles can nevertheless be reconstructed as independently editable native solids.

1. Use the existing meshfeatures region detector on each exact-edge connected component.
2. Run `polar_detect.py` inside Blender: arguments after `--` are binary STL,
   the corresponding regions.json.gz, and an output directory. It recovers a
   common axis from area-weighted full-sweep cone/cylinder candidates and
   axial depth/radial-envelope evidence in that frame.
3. Run `recipe.py` inside Blender with the output directory after `--`.
   The scripts compare repeat counts 2–16 and fold the winning sector, recover
   the revolved meridian and derive repeated pocket cross-section sketches.
   The default uses a near-floor contour cap; pass `--point-floor` before the output directory for the earlier comparison candidate.
4. Replay independently of the source, with pinned BRepJS 20.33.18/OCCT 5.31.0:
   `BREPJS_QUICK=/path/to/brepjs/dist/quick.js node replay.mjs OUT/recipe.json OUT`.
   The recipe is explicit axis/meridian, section curves and repeated offsets.
   Replay creates native revolve + periodic loft Boolean cuts and STEP exports.
5. Serialize native tessellations with existing `../serialize.mjs` and the
   Manifold native-mesh boundary checker; independently QA the actual STL bytes
   with the existing source-detail QA executable and check STEP readback.

## Evidence

Five-fold (72 degrees) repetition was selected independently on both axles.
Pocket floor depth about 1.494 mm. Initial point-end prototype passes geometry
at 0.1103 mm. Flat-floor candidate wins measured error: axle 1 forward/reverse
P95 0.01856/0.01851 mm, sampled maxima 0.04644/0.04616 mm; axle 2 P95
0.01811/0.01804 mm, sampled maxima 0.04643/0.04588 mm. Both independently
pass a 0.0500 mm relative-derived absolute goal, zero topological defects,
one valid STEP solid each. These are sampled distances, not a Hausdorff proof.

The initial high-resolution meshes are larger than the source (98,676 and
98,464 triangles for the better candidate). This is CAD reconstruction, not
an optimized decimation output. See trenchy-results.json.

## Limitations and follow-up

The two axles are geometrically near-identical; this does not demonstrate
broad generalization. The integrated version uses radius-normalized thresholds and supports
interpolated folding of non-dividing repeat counts, but those wider cases have
not been qualified. It assumes a dominant full-circle axis and shallow star-shaped
recesses. Before release, test nondominant axis clusters, robustly verify pattern
confidence (including negatives), distinguish through-cuts and arbitrary blind
recesses, and check transformed/rotated/unrelated fixtures. Replace polyline
meridian with confidently fitted line/arc/Bézier segments and use native cylinder/
cone parameters where supported. Add candidate comparison and build-result
uncertainty ledger before integrating with the versioned Go CAD IR. Do not
treat the observed repeated footprint as proof of author's historical operation.
