# 0.3.6 — optional circular-fillets fidelity control (research preview)

- Detect complete circular cap tangent loops and connected coaxial rounded transitions. Protect measured loops and sample bands during source-detail reduction; optional angular-width constraints reject overly wide contractions.
- Set maximum sampled circumferential flat length in source units or as a percentage of stock per detected feature. Both constraints, if set, use the stricter bound. CLI and Advanced source-detail settings; measured stock/output chord lengths and X-ray markers. A requested limit that is missed or cannot be evaluated withholds strict acceptance.
- On stock Benchy at 30k triangles, all three chimney blends met the 0.25 mm setting: longest sampled output chords .2363, .2452, .2294 mm. All 16 independent radial check sections improved and independent written-STL geometry audit found zero topology or intersection defects. Whole-model raw area P95 changes from .001446 to .002036 mm: local fidelity uses some of the fixed triangle budget.
- Four rounded synthetic controls, including rotated and inward bore examples, met their 300%-of-stock sampled limits at 1,800 triangles; four sharp/chamfer/elliptic controls were correctly ignored. Broader performance is reported in release verification.
- Optional only. No change to source-free recipes or automatic default. The user-selectable per-feature overrides, structured retessellation and allocation experiments remain research; not in this release. Source-detail continues to export STL and report, not a source-free recipe.

**Limits:** Circle detection is conservative and does not imply complete feature recall. The audited chord lengths are seven sampled cross-sections per detected feature, not a global analytic maximum, and some limits/budgets will be missed. Existing topology and geometry gates remain. See [study](research/circular-fillets/REPORT.md).

# 0.3.5 — faster verified source processing and optional detail-preserving reduction (research preview)

- Automatic bounded source unfolding repair is included from main. It can repair supported folded slivers without filling holes, Boolean union or inventing missing geometry. Ambiguous defects remain explicitly provisional; strict original-reference acceptance is withheld.
- Faster repair-first source-detail flow, deterministic BVH partitioning, conservative near-contact screening, exact dyadic orientation and immutable BVH reuse. All 34 frozen default output STLs match the previous main commit byte-for-byte. On classic Benchy the separately measured source-detail runtime dropped from 24.58 to 14.46 seconds.
- Optional optimal 3D quadric vertex placement and persistent-heap simplification, exposed in Advanced source-detail settings and CLI flags. At the same 30,000 triangle count on Benchy, heap + optimal improves independent surface P95 from 0.009207 to 0.001446 mm (17.79 seconds), with no audited invalid intersections or topology defects.
- Optional exact planar and tolerance-bounded near-planar patch reduction retain holes and locked shared boundary edges. Exact mode reduced synthetic 128-triangle plate to 2 triangles and a 120-triangle holed plate to 8. Real-model results vary.
- Independent Benchy lettering audit at the same triangle count improves stern, keel and rear cabin region P95 to 0.0015, 0.0012 and 0.0027 mm. These are geometric relief measurements, not OCR or a guarantee of legibility.
- New quality/planar modes are opt-in. No changes to source-free recipe defaults or format. Source-derived processing emits STL and a validation report, not a source-free recipe. No external inference or runtime dependency.

**Limitations:** The 34-input qualification found only 5/34 geometry+target passes in the best single mode (2/34 strict raw-reference acceptances; three more from verified repairs). Target overshoot and unsupported repair cases are still common. All validation gates remain in force; no universal mesh repair or CAD reconstruction claim.

See [independent qualification](research/optimization-direct/QUALIFICATION.md) and [optimization study](research/optimization-direct/REPORT.md) for detailed measurements, including failures.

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
