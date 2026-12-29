# Structural surface proposals for Go

Use the model to **order fitting attempts on original mesh patches**. Keep every existing geometric test, competing fit, replay check and fallback. A high vote can suggest what to try first. It cannot establish that a surface fits, identify a construction history or certify a solid.

The trained [24-tree model](../../proposal/structural.mfc) ranks ten families. [Portable JSON weights](../../proposal/structural.json) and [Go inference](../../proposal/rank.go) use the same thresholds. The previous nine-label model remains available for contextual roles such as chamfer, bore and fillet. A chamfer can be a plane or cone, and a circular fillet can be a cylinder or torus. Surface type and role can both be useful.

## Call from another project

Go 1.24+ and the standard library suffice. In the consuming module, set a local replacement pointing at the directory containing go.mod.

```sh
go mod edit -require=meshfeatures@v0.0.0 -replace=meshfeatures=/absolute/path/to/meshfeatures
```

```go
package example

import (
    "meshfeatures"
    "meshfeatures/proposal"
)

func Propose(position []float64, index []int, patches [][]int) ([]proposal.Evidence, error) {
    probe, err := meshfeatures.NewPatchProbe(position, index, meshfeatures.Options{})
    if err != nil {
        return nil, err
    }
    model, err := proposal.Default()
    if err != nil {
        return nil, err
    }
    out := make([]proposal.Evidence, len(patches))
    for i, ids := range patches {
        out[i], err = model.Inspect(probe, ids)
        if err != nil {
            return nil, err
        }
    }
    return out, nil
}
```

Use flat XYZ positions, zero-based vertex triples and source triangle IDs. Each patch must be nonempty with distinct valid faces. Patches can overlap between calls. The probe caches topology and uses scratch space, so use one per worker. The default ranker is shared and read-only. Rebuild topology after mesh edits.

- Read up to three entries of `Ranked` with positive `Votes`. `Share` is votes divided by 24. It is **uncalibrated**. A tie favors ambiguous, freeform, plausible analytic fits, other specialists and finally poorly fitting primitives, in that order.
- `Prioritize` suggests trying the leader early at 20 or more votes, at least six triangles and a specialized first choice. Analytic leaders also require normalized RMS ≤ 0.02. This is a scheduling hint. Retain other candidates even when the flag is true.
- If it is false, keep the usual fit order. Check plausible alternatives especially for a freeform leader with a rolling or ruled runner-up. Preserve measured residuals for planes and poorly sampled patches.
- `RMS` contains plane, cylinder, cone, sphere and torus residuals. These are area-weighted vertex RMS values divided by the patch RMS radius. A failed fit or residual at least as large as that radius is encoded as 1. Measure absolute distances and normals separately for acceptance.
- For repeated ranking, cache `probe.Measure(ids)` and call `model.RankPatch(raw, len(ids))`. For the deterministic comparison, `probe.MeasureFits(ids)` skips local curvature and height estimation. Both compute the same five residuals.

### Command line

Run these commands from the Go module root.

```sh
go run ./cmd/propose -in part.stl > candidates.json
go run ./cmd/propose -in supplied.json > candidates.json
go run ./cmd/propose -in one-clean-patch.stl -whole > candidates.json
```

An indexed JSON object can supply patches directly.

```json
{"position":[0,0,0,1,0,0,1,1,0,0,1,0],"index":[0,1,2,0,2,3],"patches":[[0,1]]}
```

With patches supplied, output IDs index that array. Otherwise the CLI runs the existing segmentation and preserves the region IDs and `fittedSurface` for reference. `-tol` sets segmentation tolerance in source units. `-whole` uses every triangle, so input must be free of duplicate or degenerate triangles. The tiny JSON example demonstrates indexing and intentionally receives no priority.

## Held-out results

The final [challenge report](holdout.json) has **1,600 independent source patches**, 160 per class across 20 reserved generator or trim variants. It got **1,427 first choices correct** (89.1875%), **1,592 top two** (99.50%) and **1,596 top three** (99.75%). The ten-class macro F1 was 0.894411. Top-k counts exclude zero-vote entries.

Rows below show source families. The ten prediction columns are first-choice counts. The last three columns count top-two hits, top-three hits and priority calls. All 932 priority calls on this particular primary set matched their source family, covering 58.25% of all patches and 72.8125% of 1,280 structured patches. There were priority errors on development and on tessellation changes.

| Source | Plane | Cyl | Cone | Sphere | Torus | Rolling | Ruled | Loft | Free | Ambig | Top 2 | Top 3 | Priority |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| Plane | 136 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 24 | 157 | 157 | 120 |
| Cylinder | 0 | 158 | 1 | 0 | 1 | 0 | 0 | 0 | 0 | 0 | 159 | 160 | 152 |
| Cone | 0 | 1 | 159 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 160 | 160 | 147 |
| Sphere | 0 | 0 | 0 | 160 | 0 | 0 | 0 | 0 | 0 | 0 | 160 | 160 | 159 |
| Torus | 0 | 0 | 0 | 0 | 160 | 0 | 0 | 0 | 0 | 0 | 160 | 160 | 125 |
| Rolling fillet | 0 | 0 | 0 | 0 | 0 | 88 | 0 | 0 | 72 | 0 | 160 | 160 | 59 |
| Ruled | 0 | 0 | 0 | 0 | 0 | 0 | 101 | 3 | 56 | 0 | 156 | 159 | 41 |
| Loft | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 147 | 13 | 0 | 160 | 160 | 129 |
| Freeform | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 160 | 0 | 160 | 160 | 0 |
| Ambiguous | 2 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 0 | 158 | 160 | 160 | 0 |

Six structured patches led with the wrong specialist, two ambiguous patches led with plane and 165 structured patches led with a generic answer. The largest losses were 72 rolling fillets and 56 ruled surfaces called freeform. Of the two ruled subfamilies, 78/80 power extrusions and only 23/80 skew-rail rulings ranked first. Three planes and one ruled patch were missing from the top three.

All 80 rocker-hull side patches led with loft in both original and reflected poses. Eccentric station lofts were 67/80. The mirror test reflects a single side in the parent frame and corrects winding. It does not detect symmetry, pair opposite sides or reconstruct a whole hull.

### Where the learned ranking helps

The [evaluation code](../../internal/proposallab/evaluate.go) compares every method on identical source patches. For a fair shared task, collapse rolling fillet, ruled, loft, freeform and ambiguous into **other**. The five analytic classes each have 160 examples, and other has 800. The ten-class metrics for methods lacking those five labels are included in the JSON only as diagnostics.

| First choice on the six shared classes | Plane | Cylinder | Cone | Sphere | Torus | Other | Total / 1,600 | Macro F1 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|
| Existing role forest, mapped | 159 | 148 | 149 | 42 | 37 | 724 | 1,259 | 0.713310 |
| Shared RMS cutoff 0.002 | 152 | 152 | 149 | 160 | 133 | 720 | 1,466 | 0.915925 |
| Development-tuned RMS cutoffs | 140 | 149 | 153 | 160 | 133 | 779 | 1,514 | 0.938053 |
| Priority when flagged, tuned RMS otherwise | 140 | 155 | 156 | 160 | 133 | 779 | 1,523 | 0.945835 |
| First structural model on fresh challenge | 149 | 157 | 158 | 160 | 160 | 781 | 1,565 | 0.976820 |
| Final structural ranking | 136 | 158 | 159 | 160 | 160 | 798 | 1,571 | 0.979659 |

The final ranker recovered **71** cases missed by tuned RMS and lost **14** that RMS got right. Its net gain of 57 includes 27 additional tori, 19 additional patches in the other group, nine cylinders and six cones, offset by four fewer planes. It proposed all 160 tori, including the 27 rejected by the tuned residual rule. An actual fit still has to succeed. The conservative priority-plus-RMS ordering gave only nine additional six-way hits. It is a simulated order, with no change to a solver.

The old compact classifier gets the original 28 measurements. Map bore to cylinder, chamfer to the lower of plane and cone, and fillet to the lower of cylinder and torus if within 0.002, otherwise rolling. Its earlier nine-class validation result uses a different task. Both RMS comparisons see the refined torus fit. Near ties within 12% of the best plus 1e-8 favor plane, sphere, cylinder, cone, torus in that order. The tuned version picks the best family first, then applies cutoffs of 0.0007, 0.0015, 0.005, 0.002 and 0.002 in **plane, cylinder, cone, sphere, torus** order. Each cutoff maximizes one-vs-rest F1 on development over 18 possible values. These baselines measure this implementation's residuals. A different fitter, alternative seeds or additional geometric checks could change the comparison.

### Pose and tessellation checks

Each row reuses the same 1,600 parents. Changes count paired decisions relative to primary. The priority change column counts flag changes. The scores below come from [pose trials](holdout.json) and a separate [tessellation stress test](stress.json).

| Input | Top 1 | Top 2 | Top 3 | Correct / prioritized | First changed | Priority changed |
|---|---:|---:|---:|---:|---:|---:|
| Primary, randomly oriented | 1,427 | 1,592 | 1,596 | 932 / 932 | 0 | 0 |
| Rotated, scaled by 0.001 | 1,427 | 1,592 | 1,596 | 932 / 932 | 0 | 0 |
| Rotated, scaled by 1,000 | 1,427 | 1,592 | 1,596 | 932 / 932 | 0 | 0 |
| Mirrored, winding corrected | 1,427 | 1,592 | 1,596 | 932 / 932 | 0 | 0 |
| Source triangles shuffled | 1,428 | 1,590 | 1,597 | 924 / 924 | 33 | 28 |
| Opposite diagonals on the same samples | 1,424 | 1,592 | 1,598 | 940 / 941 | 23 | 39 |
| Linear four-way triangle subdivision | 1,135 | 1,432 | 1,520 | 406 / 407 | 329 | 553 |

The subdivided mesh has the same piecewise planar surface. Added midpoints change the vertex samples and local curvature neighborhoods. On that input 45 cylinders led with ruled and 48 spheres led with torus. The incorrect priority was ambiguous to plane. Changing diagonals produced one priority error from cylinder to cone. Source face permutation changes the 64 area-based samples. Reordering an existing list of face IDs alone is harmless because the probe sorts a copy. The pose checks establish empirical stability on these inputs, with no guarantee for arbitrary triangulations.

## Training and separation

The [Go generator](../../internal/proposallab/shapes.go) produces indexed meshes with jittered sampling, random diagonals, partial and full wraps, thin two-ring examples, varied trims, and optional coordinate noise. Analytic primitive equations necessarily recur across folds. The held-out primitive families differ by trim law and sampled shapes. For other classes, the generating curves also vary. Rolling examples are constant-radius tubes along curved rails. Variable-radius tubes and undulating patches are freeform negatives. Creases spanning a patch and weak curvature near the noise floor are ambiguous by design. These labels are procedural assumptions, especially where multiple constructions could explain the same surface.

| Partition | Unique source patches | Purpose |
|---|---:|---|
| Original training | 11,000 | First and final forests |
| Development | 1,200 | Model choices, ordering and residual thresholds |
| First holdout | 1,600 | Diagnosed first forest and motivated new training examples |
| Additional training | 6,000 | Broader trims, rails, varying rulings, lofts and hard negatives |
| Final challenge | 1,600 | Fresh comparison after the final model was fixed |

Each partition uses separate deterministic random streams and two named variants per class. Training reads only the two training partitions. It uses one pose per parent, with random rotations, translations, roughly half reflected, and log-uniform scale from 0.01 to 100. Each evaluation regenerates the earlier clean parents solely for overlap checks. The generator rejects reused variant names and repeated fingerprints. Fingerprints hash sorted normalized squared distances from the centroid plus the trace of the squared normalized covariance, rounded to 1e-9 before noise or pose changes. This checks for repeated point sets across splits, including mirrors and scaled copies. It cannot establish that different samples of similar shapes are independent real products. No Benchy patches, external holdouts or transformed evaluation views entered fitting. Benchy was available for development inspections.

The structural forest was trained from scratch using the existing measurement engine and compact forest format. The [training manifest](training.json) fixes 17,000 parents, 24 bootstrap CART trees, maximum depth 12, at least six rows per leaf, nine varying columns per split and seed 791339. Weighted Gini and leaf votes give structured, freeform and ambiguous training rows weights of 2, 3 and 4 respectively. The final ensemble gives every tree one vote. [Development](dev.json) gave 1,117/1,200 first and 678/679 correct priority calls.

The [first frozen experiment](round1/holdout.json) achieved 1,348/1,600 first and 1,590/1,600 top three. It ranked only 24/160 ruled patches first on that first set. Those results motivated a revision, making that set diagnostic. On the [same fresh challenge as the final model](round1/on-challenge.json), the first forest scored 1,399 first, 1,586 top two, 1,591 top three and 903/905 correct priority calls. The revision reduced specialist suggestions on generic patches from 47 to 2. Wrong specialists on structured inputs rose from 5 to 6. First-choice ruled hits fell from 109 to 101 and loft hits from 152 to 147 on the matched comparison.

The [probe](../../proposal_probe.go) extends the 28 existing measurements with 26 measures of rotational symmetry, axial torus fit, dihedral distribution, local curvature, curvature variation and quadratic height residual. For other runtimes the JSON node format is `[column,threshold,left,right]` with zero-based indices. Follow the left branch for values ≤ threshold. A leaf is `[-1,0,class,0]`. Match both feature ordering and `proposal.Inputs` preprocessing before evaluation. The portable weights alone do not compute descriptors from triangles. The [compact encoder](../../forest/compact.go) retains float64 thresholds.

## Inference and storage

[Raw Go benchmarks](benchmark.txt) ran on Apple M3, darwin/arm64, Go 1.27.4. Medians of five runs use the same 987 original Benchy patches for which the role model was called. Single-query numbers exclude geometric measurement. Prepared compact inference selects a single class with the forest's native tie rule. Full ranking includes normalization, safe tie ordering, all ten vote counts and the priority decision.

| Model and operation | Model bytes | Median ns per patch | Heap per query |
|---|---:|---:|---:|
| Previous 48-tree JSON model, decoded | 290,718 | 987.2 | 80 B, 1 allocation |
| Previous compact model | 81,890 | 848.4 | 0 |
| New 24-tree compact model, prepared vector | 60,035 | 450.7 | 0 |
| New compact model, full ranking | 60,035 | 618.0 | 0 |

The new weights are 26.69% smaller than the previous compact forest and 71.68% smaller than their own 211,970-byte JSON export. Each compact model is a separate file. Shipping both requires 141,925 bytes of compact weights. Median decoding of compact buffers took 40.525 µs for the previous model and 30.117 µs for the new model. Measurements vary with system load. The earlier compact baseline was 653 ns and [a separate rerun of the original benchmark](benchmark-legacy.txt) gave 832.8 ns. Use the matched run above for a direct comparison.

Across all 987 patches, `MeasureFits` plus deterministic selection took **531.361 ms** and `Inspect` including ranking took **606.269 ms**. The measured increase was 74.908 ms, or 14.10%. Both batches reuse topology and preselected patch lists and exclude segmentation, file I/O and serialization. The fit comparison includes the shared descriptor and rotational fit code. A solver already computing other diagnostics will have different costs. The learned ranking cannot save these upstream fits.

## Benchy smoke test and scope

[Saved CLI output](benchy.json.gz) uses the classic single-part CreativeTools 3DBenchy STL, SHA-256 `6ab57f1c3f8e86bc3cbd302c6fa6270acf06277c6335454e922419c25d42e97e`. The proposer produced 1,355 rankings covering 225,143 valid triangles. The existing analyzer excluded 563 degenerate triangles. The previous full analysis reproduced byte for byte after decompression. The two reports join by region ID on this exact input and settings.

- Of 492 previously fitted analytic patches, 411 matched the first suggestion and 481 appeared in the first three with positive votes. Among 109 priority calls, 105 matched existing analytic fits. Three additional calls suggested rolling on existing blend regions and one suggested plane on region 602, previously freeform. This measures agreement only. Both methods use related fit evidence.
- The two side patches 404 and 441 led with loft at 12/24 and 9/24. Neither received priority. The large hull region 576 led with freeform at 7/24. Regions 321 and 322 led with rolling fillet at 22/24 and 14/24. The tapered stack 260 led with cone at 23/24. Toroidal rounds 314, 341 and 342 led with torus at 14, 11 and 13 votes.
- Region 261 illustrates a specific conflict. A torus fit achieved normalized vertex RMS near 1.21e-8 on the sampled stack rim. Cylinder ranked first with 19/24 votes, just below priority. The existing analyzer fitted a cylinder. Vertex residuals alone can underconstrain a sparsely sampled patch.

The original STL has no independent complete surface-family labels here. These tests do not measure solver success, downstream geometry error, replay validity or changes to the reported external 0/40 result. The standalone study makes no changes to Deshimator, through-hole logic, trimming, or its choice of accepted geometry.

## Reproduce

From the module root run the commands below. The replay script uses temporary output paths, standard shell utilities and Go. It compares both sets of weights and all synthetic reports byte for byte. A temporary Go build overlay restores the first run's generator expression layout using [a small patch](round1/generator.patch). Adding new generator alternatives changed floating-point rounding in that earlier fit by up to 3.16e-12. The overlay restores the archived weights on the tested toolchain. Alternate Go versions or CPUs can differ in floating-point details.

```sh
go test ./...
go vet ./...
go test -race ./...
PROPOSAL_STUDY=1 go test -count=1 ./internal/proposallab
./results/proposals/reproduce.sh
```

For a single run with the shipped model or a new fit in a scratch directory, use the following.

```sh
work=$(mktemp -d)
go run ./cmd/proposalstudy -mode train -model "$work/model.mfc" -json "$work/model.json" > "$work/train.json"
go run ./cmd/proposalstudy -mode dev -model "$work/model.mfc" > "$work/dev.json"
go run ./cmd/proposalstudy -mode holdout -model proposal/structural.mfc > "$work/holdout.json"
go run ./cmd/proposalstudy -mode stress -model proposal/structural.mfc > "$work/stress.json"
```

The mesh is optional. To repeat the real-input checks, set `BENCHY_STL` to an absolute path to the original STL.

```sh
export BENCHY_STL=/absolute/path/to/3DBenchy.stl
work=$(mktemp -d)
go test -count=1 ./...
go test ./proposal -run '^$' -bench '^(BenchmarkProposal|BenchmarkCompactLoad)$' -benchtime=400ms -count=5 -benchmem
go run ./cmd/propose -in "$BENCHY_STL" > "$work/benchy.json"
gzip -dc results/proposals/benchy.json.gz | cmp - "$work/benchy.json"
```
