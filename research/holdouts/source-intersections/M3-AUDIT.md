# Independent M3 verification
Fresh import of isolated DSH commit 8ea0acc onto research d1a083c.
Targeted source intersection/union Go/CLI tests passed. Reran the
worker's independently generated Python ground-truth validation with
the identical frozen CC0 files from the local QA corpus. All 7/7
diagnostic fixtures, 17/17 union fixtures (10 exact, 7 refusal),
7/7 residual CC0 diagnostic checks and 7/7 real-model unsupported union
refusals passed. Wall 46.88 s. See m3-validation.json; no new source
meshes other than synthetic fixtures. The method is exact only for the
supported orthogonal oriented case, is source-derived and explicit
opt-in. It is not a general boolean/repair implementation.
Benchy proper crossings are 147/155, clustered predominantly into
connected paths (140/147 on original); contact is separate. The
remaining source intersection issues are classified, not fixed.
This is a reliable narrow tool for processing orthogonal input and
diagnosing other cases, not grounds for promoting general release.
