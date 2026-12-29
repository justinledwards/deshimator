# Classic 3DBenchy measurements

Open [the offline viewer](benchy.html) and type a number in **Region**. Press Enter and choose **Frame region**. Use **Isolate** to see internal geometry. **Features** prioritizes fine relief and contextual roles, **Surfaces** shows fitted primitives, **Forest** shows learned predictions and **Curvature** shows local bending. Click a triangle for its source ID, fit and model vote. **Corners** overlays red apex, blue pit and purple saddle vertices.

![Classified 3DBenchy](benchy.png)

[Download the gzip JSON report](benchy.json.gz) for the source-face map, numerical fits, signed curvature, descriptors, votes and topology.

## Landmarks

Measurements use the [CreativeTools single-part STL](https://github.com/CreativeTools/3DBenchy/blob/master/Single-part/3DBenchy.stl) in millimeters. The [published calibration dimensions](https://www.3dbenchy.com/3dbenchy/) provide reference values for the holes, window, roof and box. The names in this table are inspection notes. The classifier uses mesh geometry alone.

| What to inspect | Region IDs | Measured result |
| --- | --- | --- |
| Hull and gunwale | 576, 321, 322 | Main freeform hull and two long estimated blends |
| Bottom, deck and foredeck | 104, 20, 19 | Base at Z 0, deck at Z 8.5 and sloped foredeck at 16.69° |
| Bridge ceiling and roof | 10, 60 | Horizontal ceiling, roof pitch 5.50° |
| Roof rounds | 245, 248, 250, 251 | Radii about 0.40 and 1.40 mm |
| Chimney bore and outside rim | 73, 261 | Ø 2.99997 and 6.99982 mm, bore span 11.00 mm |
| Tapered stack and rolled lip | 260, 314, 341, 342 | Cone slope 0.03493 and three toroidal rounds with tube radii 0.299–0.301 mm |
| Hawsepipes | 51, 52 | Ø 3.99993 and 3.99989 mm |
| Rear window and flange | 83, 81 | Ø 8.99984 and 12.00004 mm |
| Front window opening | 100–103, 268–271 | 10.50 × 9.50 mm with four 0.50 mm corner rounds |
| Side arches | 227, 228 | Approximately 186° arcs at radius 4.50 mm |
| Wheel, recess and knob | 5, 3, 1 | Ø 10.00005, 6.99995 and 2.50001 mm |
| Rod holder and low shaft opening | 58, 92 | Ø 2.00001 and 1.99992 mm, holder tilted 16.29° from vertical |
| Cargo box | 84–89 | Inside 7.996 × 7.003 mm, floor Z 6.5, rim Z 15.5 |
| Cargo box exterior rounds | 262, 263, 315, 316 | Radii 1.284–1.285 mm |
| Stern lettering and plate | 1047, 988, 989 | Choose **From −X** and frame 1047. The step measures about 0.10 mm |
| Bottom lettering | 106–114, 1004 | Choose **Bottom** and inspect the 0.30 mm recesses |

The extra decimal places show what the fit returned on the STL. They do not establish manufacturing precision. IDs are specific to this input, its triangle order, and these settings.

## Coverage and limits

The input contains 225,706 triangles and 112,569 distinct positions. The analyzer excluded 563 degenerate triangles, found no duplicates and conditioned 2,190 very thin face normals. The report preserves all original slots. The 225,143 valid triangles span about 9,431.09 mm². The fitted distance limit was 0.002486 mm.

| Geometric surface | Regions | Valid triangles | Fraction of area |
| --- | ---: | ---: | ---: |
| Plane | 375 | 14,958 | 55.508% |
| Cylinder | 112 | 9,244 | 8.396% |
| Cone | 2 | 443 | 1.190% |
| Torus | 3 | 14,676 | 0.282% |
| Freeform | 495 | 185,426 | 34.614% |
| Unresolved | 368 | 396 | 0.011% |

Of the 1,355 regions, 35 were tagged as analytic fillets, seven as full inward cylindrical walls, nine as estimated blends and 453 as fine detail. The surface table already includes them. The crease threshold of 32° gave 20,303 crease segments. There were also 29 boundary edges after excluding degenerate triangles.

The forest scored 987 regions. It agreed on the 35 accepted fillets and seven bores, and also suggested other candidates. Its lone chamfer proposal, region 856, received 15 of 48 votes on only 0.00032 mm². That patch failed the support and fit checks. **No chamfer was confirmed on this STL.** The [tests](../model_test.go) separately check a 0.30 mm high entry chamfer on a bearing coupon, three bores on a hinge leaf and four on a button.

Curvature is local. For example, 46,439 triangles have a trough estimate and 16,589 have saddle curvature. The separate sharp vertex pass flags 595 convex apices, 931 concave pits and 1,562 saddles. These counts include lettering, small rims and tessellation artifacts. They count individual triangles or vertices, and many belong to the same physical feature. Curvature remained unresolved in 1,766 slots including skipped triangles.

The [regression test](../benchy_test.go) checks selected landmarks and fit tolerances. It does not establish recall for every geometric feature. The original STL has no complete per-triangle feature annotations. Freeform means an analytic fit was not accepted, and the unclassified area fraction is not a measure of classification error.

## Reproduce

The classic boat is available under [CC0](https://www.3dbenchy.com/license/). Use an existing copy or get the [11.3 MB file](https://raw.githubusercontent.com/CreativeTools/3DBenchy/master/Single-part/3DBenchy.stl). Its SHA-256 is `6ab57f1c3f8e86bc3cbd302c6fa6270acf06277c6335454e922419c25d42e97e`.

Run from the module directory. The viewer and report already contain their data. The STL is only needed to rerun the analysis.

```sh
export BENCHY_STL=/path/to/3DBenchy.stl
go test -count=1 -bench BenchmarkBenchy -benchtime=1x -benchmem ./...
go run ./cmd/meshfeatures -in "$BENCHY_STL" -units mm -descriptors \
  -out results/benchy.json.gz -view results/benchy.html
python3 examples/predict.py forest/model.json results/benchy.json.gz
```

One analysis of the indexed original took 1.46 seconds on an Apple M3 with Go 1.27.4, excluding STL load and export. The benchmark reported 194 MB of cumulative allocations. Timing varies by machine.

For the Deshimator check, both loaders produced byte-identical JSON on the original STL. On a 25,000-triangle Deshimator export, using `-tol 0.035`, both the fitted and learned labels recovered all seven reference bore regions. Their fitted diameters differed from nominal by less than 0.02 mm. This tolerance was chosen for that simplified mesh.

```sh
./examples/check-deshimator.sh /path/to/deshimator -in "$BENCHY_STL" -json -descriptors > /tmp/deshimator-report.json
gzip -dc results/benchy.json.gz | cmp - /tmp/deshimator-report.json
./examples/check-deshimator.sh /path/to/deshimator -in /path/to/Deshimator-Benchy-detail-25000.stl -tol 0.035
```

## Compact forest and swept features (2026-12-29)
The standalone Go module contains the exact compact 81,890-byte forest vs
290,718-byte JSON, 48 trees, 13,576 nodes and 28 descriptors. Exact float64
thresholds survive packing; tested against 987 feature predictions on the
classic Benchy and threshold-adjacent synthetic inputs. Warm prediction
975 → 653 ns with zero allocations; cold decode 3.04 ms → 39.6 µs on M3.
This is only an inference optimization, not a proxy for segmentation speed.

The tangent-normal-plane sweep detector measured 66 chains on Benchy, with
21 accepted constant-radius candidates in 272 ms; the 0.001× and 1000×
scaled benchmarks produced identical IDs and acceptances, relative-radius
difference <3e-10. 25k triangle decimation retained 20/47 candidates.
Source data and classifier report must match face order.

The synthetic join-calibration trials include known sharp, bevel, circular
fillet and noncircular blend cases, noisy/decimated variants, independent
development and final test seeds. Final untouched 1,200 cases: accuracy
68.25%; 206 high-confidence cases (>=.8), 90.29% correct. Heavy decimation
reduces accuracy to 54.2%; no high confidence there. Not a calibrated
probability of real CAD intent. Preserve uncertainty and learn from
independent original surface rather than force a guessed radius.
See sweeps/ for actual results including failed calibration version.

The direct curvature tracer (cmd/flowguides) in 169 ms extracted 20 candidate
guide paths on the hull, 18 reaching boundaries and two loop traps. These
are real 3D paths transported across triangles, not fixed planes. Candidate
selection and global shared surface regeneration remain separate research.
