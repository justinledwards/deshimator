# meshfeatures

A pure Go library for finding geometric features on indexed triangle meshes. It returns one region ID and a local curvature estimate per source triangle, plus fitted dimensions, feature labels, forest votes, creases and sharp vertices. It keeps the input arrays intact.

Go 1.24 or later is sufficient. Training, fitting and inference use the standard library. The [compact trained model](forest/model.mfc) is embedded in the executable; JSON remains the portable training/export format. There is no network request, model directory, GPU, Python runtime or C library to install.

The full workspace includes an [offline 3DBenchy viewer](results/benchy.html), a [report with descriptors](results/benchy.json.gz) and [measurements with a region index](results/README.md). The smaller distribution archive omits these generated results.

## Use it in a Go project

From the consuming module, point Go at the local copy. Substitute the actual directory containing this module's `go.mod`.

```sh
go mod edit -require=meshfeatures@v0.0.0 -replace=meshfeatures=/absolute/path/to/meshfeatures
```

The function accepts flat XYZ coordinates and zero-based triples of vertex indices. The same call works with `solver.Scan` and `solver.Mesh` in Deshimator.

```go
import "meshfeatures"

func findFeatures(position []float64, index []int) (*meshfeatures.Report, error) {
    return meshfeatures.Analyze(position, index, meshfeatures.Options{})
}
```

For an input triangle numbered `i`, read `r.Curvature[i]` and `id := r.FaceRegion[i]`. When `id >= 0`, `r.Regions[id]` contains its surface and role. An ID of `-1` marks a degenerate or duplicate face. IDs are local to a particular mesh and run. Reanalyze after a simplifier changes connectivity or coordinates.

### Deshimator

The [example](examples/deshimator.go) runs Deshimator's own `solver.LoadScan` and classifies its arrays. It counts one possible set of preservation candidates and prints bore dimensions and votes to stderr. It leaves simplification, error heatmaps and both modules unchanged. The shell launcher uses a temporary Go workspace.

```sh
./examples/check-deshimator.sh /path/to/deshimator -in part.stl
./examples/check-deshimator.sh /path/to/deshimator -in part.obj -json -descriptors > part.features.json
```

For simplification, `Edges` identifies creases by their source triangle and side. `Corners` gives source vertex indices. `Region.Supports` identifies the surfaces joined by a fillet or chamfer. A downstream solver can use these to preserve sharp intersections, or compare radius, axis and plane residuals before and after a collapse. Keep a separate weight for fine relief. Lettering often has tiny area despite its visual importance.

### Classify an existing patch

If your application already segments a mesh, supply the original face numbers of a patch. Pass the whole host mesh so the boundary angles and neighboring faces are available.

```go
prediction, err := meshfeatures.PredictPatch(position, index, faces, meshfeatures.Options{})
```

This skips automatic segmentation and contextual labeling. `DescribePatch` returns the same 28 numerical inputs in `FeatureNames()` order. These convenience calls build topology for each call. For many automatically detected regions, use a single `Analyze` call with `Options{KeepDescriptors: true}`.

## Command line

Run from this directory. Input can be a binary or ASCII STL or an indexed JSON object with flat `position` and `index` arrays.

```sh
go run ./cmd/meshfeatures -in part.stl -units mm -out part.json.gz -view part.html
go run ./cmd/meshfeatures -in scan.json -tol 0.02 -sharp 35 -relief 0.3 -out -
go run ./cmd/meshfeatures -in part.stl -model forest/model.json -descriptors -out part.features.json
```

The summary goes to stderr. `-out -` writes machine-readable JSON to stdout. A `.gz` suffix selects gzip. `-units` changes display text only. The standalone viewer contains the mesh and report and needs a browser with WebGL 2 and gzip decompression streams. No server is needed.

| Option | Default | Meaning |
| --- | --- | --- |
| `Tolerance` / `-tol` | 0.00003 × diagonal | Maximum accepted distance from a patch vertex to an analytic fit, in source units |
| `SharpAngle` / `-sharp` | 32° | Dihedral angle that blocks smooth growth |
| `ReliefDepth` / `-relief` | 0.006 × diagonal | Maximum step depth considered for fine relief |
| `KeepDescriptors` / `-descriptors` | false | Save `descriptorNames` and each predicted region's `descriptor` |

A zero numeric option selects its default. The fit residual measures vertex distance to a primitive. A triangle chord between two exact cylinder vertices can still lie inside the cylinder. Keep using a separate surface error metric for decimation.

## Reading a report

| Field | Interpretation |
| --- | --- |
| `Region.Surface` | Connected `plane`, `cylinder`, `cone`, `sphere`, `torus`, `freeform` or `unresolved` patch |
| `Region.Model` | Optional analytic parameters, vertex RMS and maximum error, normal RMS in degrees and inward orientation |
| `Region.Prediction` | Raw learned class and fraction of trees voting for it. Skipped for unresolved patches |
| `Region.Feature` | Supported `bore`, `chamfer`, `fillet` or estimated `blend`. Empty when evidence is insufficient |
| `Region.Detail` | Fine relief such as a shallow wall, rim, or lettering. May overlap any surface |
| `Region.Neighbors` | Adjacent region IDs ordered by shared edge length |
| `Region.Width` | Bevel width along the face, fillet arc length, estimated blend width or relief step depth where available |
| `Edges` | Crease, boundary, inconsistent winding and nonmanifold edges. Side `k` joins corners `k` and `(k+1)%3` |
| `Curvature` | Sorted principal values `Min` and `Max` in inverse input units, with a shape per original face |
| `Corners` | Sharp vertex kinds `convex_apex`, `concave_pit` and `saddle`, with angle deficit in degrees |

For planes, `Model.Origin` is a point and `Axis` is the normal. For cylinders and cones the origin is on the axis at midspan. The radius at axial offset `z` is `Radius + Slope*z`. `Span` measures axial extent, including any oblique trims. `Sweep` is in degrees. A sphere uses its center and radius. A torus has a center, axis, major radius and tube radius. `LocalRadius` is an estimate for a freeform blend.

The segmenter welds exactly identical coordinates, skips repeated faces and near-zero area triangles, and computes normals from winding. Thin triangles can borrow a normal from two agreeing neighbors. Smooth connected components are fitted first, then split using plane growth, curved surface fits and curvature. Each analytic fit is checked against vertices and face normals. Angular coverage distinguishes a slot from a full bore. Context checks use measured turns, shared lengths, opposing supports and tangency. Strong learned fillet evidence relaxes the tangent limit from 13° to 18° while retaining support and fit checks.

With consistent outward winding, convex bending is positive. A cylinder usually gives a `ridge` outside and a `trough` inside. Two nonzero principal values with opposite signs give a `saddle`. Matching signs give `convex_cap` or `concave_bowl`. The remaining labels are `flat` and `unresolved`. Values come from the fitted primitive or a symmetric normal derivative over up to three rings of neighboring face centers. Sharp vertices use an angle deficit exceeding 12° in magnitude and signed dihedral turns on a single closed fan. These local shape estimates are geometric. The learned classes apply to patches.

## Train and reuse the model

```sh
go run ./cmd/train -out /tmp/meshfeatures-model.json -metrics /tmp/meshfeatures-metrics.json
go test ./...
go vet ./...
```

Running `go run ./cmd/train` with no arguments replaces the JSON model, its compact binary companion and metrics in `forest/`. Rebuild consumers to pick up new embedded weights. To test a replacement at runtime, use `forest.Load(data)` and `meshfeatures.AnalyzeWithForest(position, index, opts, model)`, or use `-model` in the CLI (accepts JSON or .mfc). A replacement must use the ordered descriptor schema. The independent `meshfeatures/forest` package also exposes `Default().Predict(x)` and `Default().Votes(x)`. Treat loaded forests as read-only.

The [generator](cmd/train/shapes.go) defines target faces and labels at construction time. The [trainer](cmd/train/main.go) fits 48 bootstrap-sampled CART trees with Gini splits, six candidate columns per split and a depth limit of 14. Inputs include normal and position covariance, competing primitive residuals, signed boundary turns, tangency, angular coverage and scale-normalized proportions. They exclude region IDs, filenames, world positions and labels from the segmenter.

| Training and evaluation | Value |
| --- | --- |
| Training set | 8,550 patches, 950 per class, seed 37291 |
| Evaluation set | 2,700 new patches, 300 per class, seed 80473 |
| Accuracy | 2,671 / 2,700, or 98.93% |
| Macro F1 | 0.9893 |
| JSON weights | 290,718 bytes |

The nine classes are plane, chamfer, fillet, cylinder, bore, cone, sphere, torus and freeform. The [confusion matrix](forest/metrics.json) has true classes in rows. The most frequent errors were cylinders called fillets and chamfers called cones. Votes measure agreement among trees. They are uncalibrated.

These scores measure **patch classification with known boundaries** on fresh generated examples from the same shape families. Held-out samples use skewed trims, wider noise and changed deformations. Benchy and the local real parts were used for development checks. No triangles from them were included in the training set. The scores do not measure automatic segmentation quality on new CAD parts or scans.

### Use the weights outside Go

The JSON file stores the input schema, class order and node arrays. Start each tree at node zero. For `[column, threshold, left, right]` go left when the input is at most the threshold. A leaf `[-1, 0, classIndex, 0]` casts one vote. The earliest class in a tie wins. No additional feature normalization is needed after `DescribePatch`.

The [standard-library Python example](examples/predict.py) evaluates the exported model directly. Supply the compressed Benchy report from the full checkout or any report generated with `-descriptors`.

```sh
python3 examples/predict.py forest/model.json results/benchy.json.gz
```

## Limits

Inconsistent winding changes signed curvature and inside/outside labels. Exact welding leaves small gaps open. Very coarse arcs, closely spaced steps, highly nonuniform triangle sizes and noisy scans may split regions or give ambiguous labels. Set a distance tolerance appropriate to the input error. A full inward cylindrical wall can be a recess or a blind or through opening. A local apex can belong to a letter. Mesh labels do not reconstruct a CAD feature tree or identify every design operation.


## Compact runtime forest (2026-12-29)

Exact lossless conversion from the training JSON to a binary preorder forest; no threshold quantization. Each leaf is 1 byte (class tag), each branch 11 bytes (feature tag, uint16 relative right-child offset, float64 threshold); implicit left child. Runtime uses a contiguous typed node array and a stack vote counter. Compression is 290,718 → 81,890 bytes (71.83% smaller). The default analyzer and PredictPatch now load only this compact representation. The legacy JSON model/API remains for custom models and reproducible training.

```sh
go generate ./forest
# or
go run ./cmd/packforest forest/model.json forest/model.mfc
BENCHY_REPORT="$PWD/results/benchy.json.gz" go test ./forest -bench 'BenchmarkActualForest|BenchmarkModelLoad' -benchtime=500ms -count=3 -benchmem
```

M3 three-run medians on 987 actual Benchy descriptors: JSON 975 ns/patch vs compact 653 ns/patch (1.49× faster), 1 allocation/80B vs zero. Cold load 3.04 ms vs 39.6 µs (76.8×); cumulative load allocations 1,314,979 B vs 223,732 B. Note total mesh analysis is dominated by segmentation and geometric fitting, not inference. All nine class vote vectors match exactly for the 987 real patches, 10,000 random inputs, and all 6,764 split thresholds at their exact and adjacent representable float64 values. Full original Benchy report matches byte-for-byte; explicit .mfc CLI also identical. Tests enforce bundled binary freshness.
