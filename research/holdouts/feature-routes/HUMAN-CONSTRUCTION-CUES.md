# Human construction cues → deterministic solver hypotheses (2026-12-29)

Justin's observations from inspecting Benchy and the signed-error views. These are **hypotheses to test**, not proof of the original CAD operation history or known generalization. Record failures and alternate explanations.

## 1. Coherent signed residuals indicate deformation, not necessarily missing detail

On the hull, concentrated red/blue patterns at apparent "stress points" and transitions looked like deformation of a loft rather than independent residual bumps. A squeezed surface line may require three guides (center + two shoulders), not one. The second and third guides can control how the transition spreads and changes tangent/curvature on either side of the center guide.

- Register the candidate and reference in a fixed frame; measure signed normal residuals on independently sampled connected regions, preserving both unsigned distances and the sign convention.
- Cluster residual lobes along and across fitted guide curves; test adjacent opposite-sign bands and spatial correlation with curvature extrema, joins, and anchor influence. Distinguish bad correspondence, tessellation, a displaced anchor, an omitted guide, wrong parent surface, and an omitted blend.
- Estimate the sensitivity of the **whole** affected region to moving guide knots/anchors and changing local tangent/derivative constraints; compare one-guide vs three-guide alternatives with the shoulder locations/orientations inferred from the data, not fixed offsets on parallel planes.
- Apply coupled bounded updates, then re-tessellate and verify both directions, patch-balanced local error, normals, dimensions, volume, topology and crossings across the entire model. Retain the simpler hypothesis unless the added guides improve held-out error or recover a distinct feature past uncertainty. Never optimize signed error by allowing positive and negative lobes to cancel.

## 2. Recesses constrain hidden parent geometry and partially visible blends

Justin's interpretation of the cylindrical holder near the transom gunwale: if the cylinder did not fully intersect the gunwale, the recess may constrain the underlying relation. Two nearby surfaces may be joined by a blend that only fills part of the gap; the surviving strip is not necessarily a full constant-radius fillet. Different CAD kernels may produce different trim/transition behavior.

- Fit intact parent surfaces independently (e.g. cylindrical side and neighboring loft/plane) using support outside the suspected blend; retain uncertainties.
- Extrapolate only where supported and measure signed separation along the candidate seam, using the actual recess/trim boundaries as observations. Distinguish full/partial intersection, tangency, and finite gap before hypothesizing a transition.
- Compare direct join, chamfer, constant-radius rolling-ball fillet, variable-radius fillet, curvature-continuous or gap-bridging blend, and independently trimmed swept surface. Fit radius, contact curves and trim limits jointly; use relative tolerances and dense enough evaluation at high curvature.
- Score residuals to held-out samples including sides of the recess, tangent/curvature continuation, coverage of the visible parent and blend patches, and whether the predicted unrounded intersection is consistent with the measured boundaries. Reject candidates that create overlap, fill intended holes, or invent unseen geometry as fact.
- Where several constructions are indistinguishable within measurement/decimation uncertainty, export a reproducible geometry candidate with ambiguity stated. Do not claim exact original CAD history.

## Suggested independent regressions

Procedurally generate known lofts with shifted/missing center or shoulder guides, and near-contact/partial-contact tube-to-curved-surface joins with constant/variable blends and deliberately cropped strips. Blind the solver to construction controls, rotate/scale/re-tessellate, vary guide density, include negative controls with no fillet or a genuine discontinuity, and validate recovered geometry and complexity against the independent ground truth. Start from general shape families; do not hardcode Benchy. Then use unfamiliar externally sourced labeled examples. Report actual runtime including rejected alternatives, not just one successful fitting pass.
