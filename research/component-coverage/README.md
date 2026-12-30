# Component-aware coverage experiment (not part of v0.3.8)
The opt-in `components` CLI writes separate, independently verified closed
STLs in original coordinates. It may emit a joined STL only if all parts
pass, the input/output relationships are disjoint, the actual combined
written-coordinate mesh passes topology and exact contact tests, and measured
close-component clearances pass. Original overlapping assemblies remain
separate parts. Nested cavities are refused, not converted into independent
solids. Open parts receive explicit refusals; partial results do not count as
complete exports.

The goal is reliability, not maximum reduction. Requested budget misses,
non-reduced but repaired components, partial exports, and invalid joint
assemblies remain distinct in the manifest. Source defects are not treated
as valid original references. No DSH emitted. The old routes and defaults
are unchanged.

```sh
go run ./cmd/deshimator components -in model.stl -out new-directory \
  -relative-goal .00277 -target 30000
```

The directory must be new. It contains `component-NNN.stl`, `report.json`,
and optionally `assembly.stl`. A zero exit means *all individual closed parts*
verified, not necessarily a valid combined assembly or the target met. Exit
2 means an incomplete export; inspect the manifest and never discard the
original unprocessed parts. Exit 1 means input/settings/IO error or refusal
of a nested cavity. Each component uses a proportional target with a
four-triangle floor, a local intrinsic relative goal, and a bounded sequence
of guarded/mixed/relaxed/source-budget candidates.

If exact-welded vertex connectivity combines point/edge-touching shells, we
only split across manifold edge islands when every island is itself closed,
manifold and consistently wound. No synthetic cuts, hole fills or guessed
shell pairings occur. For a closed, consistently oriented source with
self-intersections, an otherwise-refused source-budget candidate can be
verified via identical face sequence and bijective vertex correspondence,
a conservatively outward-rounded L1 displacement bound, exact output contact
audit, and raw-reference sampled errors/bounds. The bound applies to the
repair base, not to a later reduced mesh. The latter reserves the displacement
budget, reruns reduction against the verified repair and measures errors
against both raw and repaired references. Raw intersecting volume has no
material meaning. A gentle 90%-budget trial can prioritize usable repair
over an unattainable triangle count.

For disjoint component pairs whose source or output boxes are within four
times the requested assembly goal (including overlapping boxes), closest
triangle-surface gaps are measured on both input/output. The allowable
difference is the tighter of the assembly goal and ten percent of the
original gap. This does not guarantee a particular printer's clearance.
`audit_stl.py` independently reads exported binary STL and checks topology,
consistent winding, signed volume and manifest counts. It does not certify
self-intersections; the Go route uses the existing exact seam/contact audit.

## Reproduce the public-asset sample

Download from the linked primary sources, then convert only geometry with
Blender 4.3.2. Use the independently recorded source hashes in the cohort
ledger to distinguish different conversions.

```sh
python3 research/component-coverage/fetch_inputs.py ./public-inputs
blender -b -t 4 --python research/component-coverage/convert_inputs.py -- ./public-inputs
# For each model, use floor(0.3 * source triangles) for both arms:
deshimator pack -source-detail -source-optimal-qem -source-heap-simplify \
  -in ./public-inputs/model.stl -out ./guarded -target 30000 -relative-goal .00277 -detail 10000
deshimator components -in ./public-inputs/model.stl -out ./components-result \
  -target 30000 -relative-goal .00277 -detail 10000
python3 research/component-coverage/audit_stl.py ./components-result
```

Replace the illustrative 30,000 face count with each model's actual requested
target. The original input asset licenses are in the accompanying report.
