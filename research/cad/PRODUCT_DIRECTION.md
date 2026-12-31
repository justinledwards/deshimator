# Deshimator CAD reverse engineering: product direction
**Decision record — 2026-12-31**

## Ship the whole solve, not a collection of isolated detectors

The goal for this product line is an automatic, deterministic mesh-to-editable-CAD solver, followed by an honest list of questions about features that remain ambiguous. A first useful release does not need to recover the exact original modeling history or eliminate every small geometric error. It does need to produce a coherent, modifiable whole-model reconstruction from a fresh mesh without model-specific handholding. Improve the automatic resolution of uncertain details incrementally after that workflow is useful.

The mesh-repair/decimation and LOD product can continue independently. Its methods provide evidence and fast components for the CAD solver, but a decimated source mesh alone is not an editable reconstruction.

## Deterministic recovery and assembly

1. Detect components and keep their positions and identity. Distinguish intended separate parts, contact, overlap and candidate repair/union. Do not silently weld or merge intentional assemblies.
2. Discover primitive and freeform parent surfaces, sketches, closed profiles, holes, revolves, extrudes, lofts, sweeps, fillets, chamfers, trims, relief details and their dependencies. Use source triangle distribution, adjacency, shape, curvature, oblique sections, symmetry and feature relationships to propose candidates. Treat symmetry as evidence, not a constraint that erases real asymmetry.
3. Extend the parents to recover the likely pre-trim or pre-fillet intersections. Trace local tangency limits and section planes normal to the inferred seam. Fit the radius and center path using measured source witnesses, not a hardcoded radius. Evaluate constant radius, variable radius, chamfer, tangent loft and no-fillet alternatives.
4. Repeat detection, projection, fit, reconstruction and validation in a bounded feedback loop. Use signed residual clusters to adjust parent/control handles, trim curves, tangency and radius. Compare both directions on held-out geometry and protect already-verified neighboring features. Do not mistake a lower error from omitted hard regions for success.
5. Assemble the dependency graph into the best supported whole editable model using BRepJS/native geometry. Do not stop the entire reconstruction indefinitely because one join has ambiguous construction history. Preserve verified parts, continue the remainder, and record alternatives with confidence and errors. Make an explicit distinction between a valid but imperfect full candidate, a partial candidate, and a rejected candidate.
6. Save the editable operation graph/parameters and code as the canonical artifact, independent of original triangles during replay. Export STEP/STL as optional representations, retaining component identity when applicable. Replaying the same recipe must be repeatable.

## Source artifacts and anomalies

Unusual triangle groups can be evidence of stitching between previously distinct tessellated regions, trim/fillet tangency, or repair following modeling operations. They are **not** automatically CAD feature edges. The preliminary Benchy study found excellent transition-band recall but poor overall precision; a continuous parent often predicts the supposedly anomalous triangles extremely accurately. The hypothesis that certain aft patches reflect a cabin extrusion/union cleanup is plausible but the measured finite pocket footprint did not line up; do not record a specific original construction history as proven.

Use the confidently detected features and projected parents to cluster unexplained discrepancies. Compare:
- continuation of existing clean parent geometry (including symmetry evidence where appropriate);
- independently justified blend/trim, small offset or local surface refinement;
- a genuinely separate modeled feature;
- an uncertain source artifact, e.g. original kernel behavior, tessellation or a modeling operation used to repair an accidental intersection.

If strong evidence suggests accidental distortion, flag the group and permit a separately identified inferred-cleanup candidate that improves the shape instead of faithfully copying a blemish. Preserve both the original-reference error and the extent of any proposed correction. An unexplained region must not invalidate an otherwise verified neighboring feature or force invention of a new one. It must not be silently omitted from whole-model accuracy or topology reporting.

## Uncertainty ledger: the human/AI handoff

A deterministic solve should produce machine-readable per-feature and spatial-region questions, not simply a pass/fail. Suggested record structure (schema to be versioned):

- Stable feature/operation ID, parent/dependency IDs, type and region extent/area.
- Classification: solved, candidate, ambiguous, suspected-source-artifact, missing or rejected.
- Competing hypotheses and measurable evidence, independent fit/hold-out errors, confidence, usable parameter ranges, and what would distinguish candidates.
- Affected geometry, spatial error clusters, signed directional magnitude and bidirectional P95/P99/max; surface-area coverage, dimensions, volume and topology impact.
- Chosen candidate, reason, prior alternatives, change history and whether users opted into an inferred cleanup.
- Suggested next operation or clarifying question, with a localized preview/diff. Preserve original inputs to the solve and generate a new recipe revision for every accepted adjustment.

AI should consume this compact ledger to prioritize candidate fixes or ask targeted questions of the end user. Geometry acceptance remains deterministic and measured; AI is a guide, not the authority for whether a surface or solid is valid. This avoids repeatedly paying for the model to rediscover already solved geometry.

## Interactive review and direct CAD editing

Expose uncertain features as selectable objects in the viewer. Users may want to close gaps or make curves cleaner than the original rather than reproduce every original imperfection. Let them:
- select and drag actual spline/Bezier control handles, not arbitrary STL vertices;
- edit sketch dimensions, anchors, tangents, radius and sweep/loft controls, and choose alternate detected parents/intersections or inferred repair;
- lock verified geometry or explicitly unlock it; preserve constraints and continuity where supported;
- preview only the affected operations and dependencies quickly, with source overlay, gap/continuity indicators, signed error maps and before/after direction and magnitude;
- accept/reject or undo a provisional edit, regenerate and revalidate the affected region and whole solid, save a new editable recipe and uncertainty ledger.

Initial implementation can be a deterministic reconstruction plus review report/recipe editing; direct dragging and AI-guided resolution are additive refinements, not prerequisites to justify beginning the product. Do not conflate proposed cleanup with exact reproduction. Provide a user choice between preserving original geometry where supported and improving suspected source artifacts.

## Qualification and release gates

- **Benchy**: complex bow/side parent surfaces, filleted transom, inner deck/gunwale joins, projected intersections, hawse holes, chimney and socket, small text under cabin roof, stern and bottom. Guided source-free replay already produced a one-component closed STL with 0 crossings/nonmanifold/open edges and ~0.0045 mm bidirectional P95. This is a useful reference, not proof of fresh automatic discovery. Fresh native hull trim is still partial. See [CAD checkpoint](README.md) and [hull grouping studies](../hull-spline-sweeps/REPORT.md).
- **Trenchy**: mechanical recovery from unknown input, including separate body/wheels/axles; sketches, revolve, extrusions, lofts, profiles, rounded boundaries and connections. Preserve separate assemblies rather than force a union. This is the next complementary target once Benchy whole automatic assembly works.
- Verify independent native shape validity and actual serialized mesh topology: expected components/holes, no illegal crossings, degenerates, duplicates, open edges or nonmanifold edges for outputs intended to be closed solids. Preserve dimensional bounds and material volume. Compare area-weighted surface errors in both directions including worst regions. Record intentionally open or separate components and incomplete outputs honestly.
- Keep precise errors and uncertainty visible even when the initial tolerances are generous. An accurate valid whole candidate can ship with clear, localized uncertainty; do not certify an incomplete/open assembly as a complete solid.
- Test repeated runs, transformed/reordered copies and unrelated holdout solids. Require general deterministic code; no hand-coded fixture coordinates or feature IDs in the fresh route. Keep failures, methodology, and measured improvements reproducible.
- Next improvement after shipping: resolve more flagged cases automatically via targeted experiments and a verified feedback loop, while preserving existing successful features and editable output.

## Versioned operation IR and adapters

Use a kernel-independent, typed operation graph as the editor's canonical intermediate representation. Stable operation, layer, geometry and parameter IDs make code/geometry highlighting, direct editing, incremental invalidation, versioning and uncertainty review possible. The main generated BRepJS module should read as a narrative construction history with separate named feature modules and parameters. Prefer readable direct BRepJS calls for the first backend. Do not require an arbitrary-JavaScript round-trip to move a spline handle; update typed graph records and regenerate the affected dependency chain.

Version the IR schema independently of each backend adapter interface and target CAD/kernel API. Preserve old exact adapter selections and only migrate a saved design explicitly with replay checks. Different kernels/adapters can implement supported operations without changing the detection or editing model. Borrow FluidCAD's linked code/feature navigation and SolidCraft's shared manual/script command approach, but prioritize a reverse-engineering review workbench before building a full general-purpose CAD application. The [Go IR scaffold](../cadir/README.md) is the initial implementation, not yet the integrated native CAD editor.

### Cumulative integration contract (2026-12-31)

A successful local fit or diagnostic is not a delivered solver capability until
the normal single-input discovery entry point can select the operation, assemble
or retain the accepted feature/component, record uncertainty, serialize an
editable replay recipe, and independently verify the emitted geometry. Every
integrated family needs a held-out or transformed positive case, negative case
where practical, and a regression floor for existing accepted geometry. Keep
partial candidates visible but never silently substitute unresolved source
triangles or temporary scaffolding for native accepted geometry. Prefer reusable
detectors and graph operations over one-off per-model scripts; exploratory work
can remain isolated only until it is qualified or explicitly rejected.
