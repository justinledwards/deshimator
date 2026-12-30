# 0.3.9 — independent components, explicit solid union and curve facets (research preview)

- Component-first routing with independently verified closed parts, original coordinates, measured clearance, and honest partial/budget-miss reports. Explicit browser assembly choice; no implicit union.
- Separate-part 3MF assembly plus individual STLs; joint STL only with verified topology and clearance. Optional preview/accept Boolean union using the bundled native companion; source untouched.
- Bounded crossed circular-profile repair and raw-defective-reference fallback require exact output topology and independently measured raw fit. In the frozen 34-model suite, 30 complete part sets and 23 joint STLs pass; all 30 complete sets are smaller. Only three met the aggressive target; four deliberate negative controls remain refused/partial. No previous part-set pass regressed.
- Optional compatible angular lattice for circular strips, preserving fixed trims and using per-ring chord bounds. Real Benchy 30k retains independent validity and comparable error. General cubic and B-spline facet planning and strip tessellation are library experiments, not a general automatic feature-reconstruction route.
- Exactly 68/68 previous default/guard CLI outputs and return codes match v0.3.8.
- Native Boolean merge verified on five of six real overlapping models, same output bytes on Apple silicon and Linux x64; invalid bananas source refused. Windows helper cross-built for x64, execution untested. No private scans or raw benchmark meshes included.
- The teapot's independently solved welded lid is a measured research proof of concept, not automatically detected or exposed as a release feature.

**Limits:** Alpha research release; source-derived component and merge outputs are STL/3MF, not source-free DSH recipes or editable CAD history. The accuracy tests are sampled; original defective reference geometry may be ambiguous. No printer-specific clearance guarantee. Keep the original mesh, and inspect the report before fabrication.

# 0.3.8 — per-feature circular selection and primitive routing (research preview)

- Three independent optional source-detail experiments: circular-strip selection with verified per-feature chord caps and corrected residual comparison; isolated plane/cylinder/cone replay; fixed-trim mixed planar and cylindrical/conic interiors with shared boundaries preserved.
- Final circular selection audits both applied and previously verified unselected features. Advanced web controls expose the fit/chord settings, selected routes and fallback reasons. Conflicting mixed/other routing options are rejected by the CLI/API.
- Independent Linux qualification: 34 models × 8 modes = 272 runs, all matching the previous DSH candidate byte-for-byte; 136/136 prior-release mode outputs and metrics unchanged. All 18 positive mixed fixtures met geometry and triangle targets (15 closed, 3 intentional open); three negative fixtures and a partial open seam retained guarded output.
- Classic and rotated/scaled Benchy: all three detected circular features selected and verified. The final written-STL independent audit agreed on all 16 applicable final measurements; no false reported cap passes or selected improvements. There is no real cohort example of a proper subset hybrid yet.
- Mixed routing selected two of 34 real cases: simple gear at 920 triangles, with equivalent whole-model metrics, and 3DTrenchy at 30,000 triangles, with corrected topology but worse sampled error and volume drift. This is a geometry-versus-fidelity tradeoff, not a universal improvement.
- Existing defaults and source-free format are unchanged. No raw benchmark meshes or private scans are bundled.

**Limits:** Opt-in research preview. The 34-model cohort still misses many target budgets; candidate selection is conservative, not a claim of universally better remeshing or fully editable CAD reconstruction. Unsupported/ambiguous trims fall back. Per-feature user-defined override limits and general spline boundary/feature-aware tessellation remain research. See [release verification](RELEASE-VALIDATION.md).

# 0.3.7 — structured circular strips and feature-aware candidates (research preview)

- Optional deterministic circular/toric strip retessellation with exact measured shared boundaries, separately chosen angular and meridional stations, conforming zipper triangulation, per-strip chord and chord-corrected profile checks, and validated fallback.
- Optional feature-graph mode combines planar patch routing, circular strips, and generic QEM; reports a triangle-budget estimate and local witness coverage. The estimate is not a minimum proof or a guarantee of achieving the requested count.
- When an actual feature candidate differs, compare the guarded source-detail output and retain the better verified result using actual topology, target, chord and source/reverse/high/local error gates. UI reports chosen route and fallback reason. No default or existing circle-mode behavior changed.
- In the frozen 34-model cohort all 34 default and all 34 existing circle outputs are byte-identical to v0.3.6. Both new modes retain all 21 prior independently valid circle outputs; graph mode achieves one additional independently valid 3DTrenchy output at target, with its requested flat constraint still unverified. Ordinary Benchy: 30,000 triangles, three structured strips, independent P95 0.001810 → 0.001777mm. LowPolyTrenchy automatically falls back to better guarded QEM.
- Actual rotated Benchy retains valid topology and improves forward/reverse P95. Its highest sampled raw-error bin shifts to the capped chimney; the maximum sampled non-circular bin stays unchanged. Independent signed chord-corrected profile P95 on the three features improves .01563→.00736, .01494→.00925, .01377→.00603 in transformed source units. Raw and corrected residuals are not interchangeable.
- Existing source-free recipe path unchanged. No model-specific hull fits or raw meshes are included in the release.

**Limits:** Optional research preview. The local chord/profile checks are sampled, not a proof that all surface deviations are bounded. The whole-model candidate comparison uses internal measured errors, not a claim of universally improved independent metrics. Budget overshoots, unsupported repairs and missed flat targets remain explicitly provisional. Feature graph is not a fully editable reconstruction; use source-detail output as STL plus validation report. Per-feature override UI and broader CAD parent fitting remain separate research.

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
