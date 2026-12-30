# 0.3.4 — safety and explicit source fallback (research preview)

- Add deterministic source topology diagnosis and conservative source repair, with completely separate STL-only provenance. Supported exact seam/face/winding operations preserve coordinates and bounds and are checked again against the source. Partial/ambiguous results are explicitly provisional (CLI exit 2), not a geometry or reduction pass.
- Browser safe fallback (default checked; can be disabled) and opt-in CLI safe fallback tries the established source-detail simplifier with the same goal and stronger sampling if curve reconstruction errors or fails validation; if that also fails, retains source geometry. No DSH recipe is emitted on fallback, and target-only misses do not trigger a fallback. It does not move source vertices or invent missing surfaces.
- Distinguish supported open sheets, nested cavities and ambiguous outward nesting. Refuse unbounded many-shell diagnostics. Unresolved intersections are still unsupported.
- No change to defaults of the existing organic curve solver. Retain 0.3.3 scoped opt-in validation features below; none of the newer experimental sign-witness, Hilbert, graph-routing or general Boolean experiments are promoted.

## Included 0.3.3 — conservative reconstruction update

- Independent geometry and topology validation now reports dimension/span, material volume (valid closed references only), component/Euler, vertex fan and winding checks. `GeometryPassed`, `TargetMet`, `Reduced`, `SourceFree`, and `Accepted` are distinct; the legacy `Passed` field still means geometry only. Occupancy is a sampled diagnostic, not a Boolean guarantee.
- Optional `-auto-structural`: discover verified straight extrusions, including mixed multiple through-holes and concave outer profiles; rejected analytic candidates fall back to the curve-field path explicitly. Do not force an unsafe triangle reduction.
- Optional `-boundary-trim`: reconstruct bounded curves at intentional open scan edges, trim the field using fitted co-normals, keep boundary loop count/Euler, and simplify within chord and normal guards. Closed or unsupported inputs skip trim with an explicit warning; `BoundaryTrimApplied` says whether it ran. This is not arbitrary hole repair.
- Relative goal is an explicit fraction of rotation-invariant intrinsic extent, while absolute goals retain precedence. Default behavior stays conservative; research guide generation, thin-wall tuning, stepped solids, classifier, and native CAD operation reconstruction were not ported.
- Normal legacy DSHM1/DSHM2 replay retained; new trim containers are DSHM3 so older decoders cannot silently discard the trim settings; this version also understands development DSHM2 trim files and verified DSHX1 extrusion files. No original mesh needed for replay. Older applications cannot read new formats.

Known limitations: broad unknown-mesh generalization remains unproven. Reviewed opt-in features are scoped, not a general guarantee. Provisional results remain available for inspection rather than presented as validated. No Python, Node or external inference is required to run the native application.
