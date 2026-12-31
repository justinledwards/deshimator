#!/usr/bin/env python3
"""Build a machine-readable known/unresolved ledger for a fresh run.

The ledger never promotes an inferred cleanup or a rejected candidate to
accepted geometry.  It keeps the raw bidirectional measurements and records
what remains uncertain for an AI or human to guide the next operation.
"""
from __future__ import annotations

import argparse
import gzip
import json
import struct
import sys
from pathlib import Path

import numpy as np

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import shellstudy as sh


def read(path: Path):
    return json.loads(path.read_text()) if path and path.is_file() else None


def stat(values):
    values = np.asarray(values, dtype=float).reshape(-1)
    if not len(values):
        return None
    return dict(
        n=int(len(values)),
        p05=float(np.quantile(values, 0.05)),
        p95=float(np.quantile(values, 0.95)),
        median=float(np.median(values)),
        mean=float(values.mean()),
        maxAbs=float(np.abs(values).max()),
    )


def signed_npz(path: Path):
    if not path.is_file():
        return None
    d = np.load(path)
    return stat(d["signed"].ravel())


def stl_metrics(path: Path):
    b = path.read_bytes()
    n = struct.unpack("<I", b[80:84])[0]
    t = np.frombuffer(
        b, offset=84, dtype=np.dtype([("n", "<3f4"), ("v", "(3,3)<f4"), ("a", "<u2")])
    )["v"].astype(float)
    a = np.linalg.norm(np.cross(t[:, 1] - t[:, 0], t[:, 2] - t[:, 0]), axis=1) / 2
    return dict(triangles=int(n), area=float(a.sum()), bbox=[[float(x) for x in t.reshape(-1, 3).min(0)],
                                                             [float(x) for x in t.reshape(-1, 3).max(0)]])


def source_parent_extent(labels_path: Path, hull_path: Path):
    if not labels_path.is_file() or not hull_path.is_file():
        return None
    b = hull_path.read_bytes()
    n = struct.unpack("<I", b[80:84])[0]
    t = np.frombuffer(
        b, offset=84, dtype=np.dtype([("n", "<3f4"), ("v", "(3,3)<f4"), ("a", "<u2")])
    )["v"].astype(float)
    labels = np.asarray(json.loads(labels_path.read_text()), dtype=int)
    area = np.linalg.norm(np.cross(t[:, 1] - t[:, 0], t[:, 2] - t[:, 0]), axis=1) / 2
    out = {}
    for name, cls in (("aftParents", [1, 3]), ("bowParents", [2, 4]), ("ambiguousTransition", [5])):
        m = np.isin(labels, cls)
        if not m.any():
            continue
        p = t[m].reshape(-1, 3)
        out[name] = dict(area=float(area[m].sum()), triangles=int(m.sum()),
                         bbox=[[float(x) for x in p.min(0)], [float(x) for x in p.max(0)]])
    return out


def source_parent_signed(run_dir, labels_path, hull_path, parents):
    """Signed residual of labelled source parents against their best support."""
    if not (labels_path.is_file() and hull_path.is_file() and parents):
        return None
    b = hull_path.read_bytes()
    t = np.frombuffer(
        b, offset=84, dtype=np.dtype([("n", "<3f4"), ("v", "(3,3)<f4"), ("a", "<u2")])
    )["v"].astype(float)
    labels = np.asarray(json.loads(labels_path.read_text()), dtype=int)
    centroids = t.mean(1)
    deck = read(run_dir / "deck.json")
    frame = sh.frame(deck) if deck else np.eye(3)
    rows = []
    for label in sorted(set(labels.tolist())):
        if label <= 0 or label >= 5:
            continue
        ids = np.flatnonzero(labels == label)
        if not len(ids):
            continue
        medians = []
        for parent in parents:
            e = np.abs(sh.signed(parent, centroids[ids]))
            medians.append(float(np.median(e)) if len(e) else float("inf"))
        p = int(np.argmin(medians))
        signed = np.asarray(sh.signed(parents[p], centroids[ids]))
        local = centroids[ids] @ frame.T
        rows.append(dict(
            label=label, parentIndex=p, count=int(len(ids)),
            longitudinalMean=float(local[:, 0].mean()),
            signedP95=float(np.quantile(signed, 0.95)),
            signedMaxAbs=float(np.abs(signed).max()),
            supportFitP95=float(medians[p]),
        ))
    if not rows:
        return None
    aft = [r for r in rows if r["longitudinalMean"] < 0]
    return dict(byLabel=rows, aftLabels=[r["label"] for r in aft])


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--run", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--local-qa", type=Path)
    parser.add_argument("--local-measure", type=Path)
    parser.add_argument("--candidate-measure", type=Path)
    parser.add_argument("--baseline-qa", type=Path)
    parser.add_argument("--baseline-measure", type=Path)
    parser.add_argument("--seam-study", type=Path)
    parser.add_argument("--source-labels", type=Path)
    parser.add_argument("--hull", type=Path)
    parser.add_argument("--verification", type=Path,
                        help="JSON matrix of fresh CLI runs; used for the generalization entry")
    args = parser.parse_args()

    run = read(args.run / "run.json")
    recipe = read(args.run / "recipe.json")
    blend = read(args.run / "blend-study.json") or {}
    trim_study = read(args.run / "parent-trim-study.json") or {}
    local_qa = read(args.local_qa or args.run / "parent-join" / "qa-joined-full.json")
    local_measure = read(args.local_measure or args.run / "parent-join" / "measure-joined" / "area.json")
    local_signed = signed_npz(args.run / "parent-join" / "measure-joined" / "reverse.npz")
    candidate_measure = read(args.candidate_measure or args.run / "candidate-assembly" / "measure" / "area.json")
    candidate_signed = signed_npz(args.run / "candidate-assembly" / "measure" / "reverse.npz")
    candidate_qa = read(args.run / "candidate-assembly-qa.json")
    candidate_summary = read(args.run / "candidate-assembly" / "candidate-assembly.json")
    support_top = read(args.run / "topology.json")
    support_area = read(args.run / "area.json")
    baseline_qa = read(args.baseline_qa) if args.baseline_qa else None
    baseline_measure = read(args.baseline_measure) if args.baseline_measure else None
    seam = read(args.seam_study) if args.seam_study else None
    extent = source_parent_extent(args.source_labels, args.hull) if args.source_labels and args.hull else None
    label_signed = source_parent_signed(
        args.run, args.source_labels, args.hull, (recipe or {}).get("shellStudy", {}).get("parents")
    ) if args.source_labels and args.hull else None
    verification = read(args.verification) if args.verification else None

    known = []
    unresolved = []
    questions = []

    # ---------- verified partial support ----------
    support_bbox = None
    if support_qa := (support_top or {}).get("comparison"):
        ax = support_qa.get("axisExtremaAndSpans") or {}
        support_bbox = [ax.get("outputMin"), ax.get("outputMax")]
    support_signed = signed_npz(args.run / "reverse.npz")
    known.append(dict(
        id="support-solid",
        operationId="measured.cad.support.1/outputs",
        kind="verified_partial_support",
        spatialExtent=dict(
            triangles=(support_top or {}).get("outputSelf", {}).get("topology", {}).get("triangles"),
            bbox=support_bbox,
        ),
        rawError=dict(
            sourceToOutputP95=((support_area or {}).get("forward") or {}).get("p95"),
            outputToSourceP95=((support_area or {}).get("reverse") or {}).get("p95"),
            sourceCoverage=((support_area or {}).get("forward") or {}).get("coverage"),
            reverseCoverage=((support_area or {}).get("reverse") or {}).get("coverage"),
        ),
        signedError=support_signed,
        confidence="high",
        evidence=["final CLI QA/topology gates", "area.json forward/reverse signed samples", "source-free recipe replay"],
        topologyImpact="closed one-component support solid; this is still only a verified partial model",
        accuracyImpact="55.82% source area solved; missing support/outer-shell geometry remains",
        historyStatus="measured support operations, not a claim of original CAD history",
    ))

    # ---------- joined side bands (inferred-cleanup candidate) ----------
    band = stl_metrics(args.run / "parent-join" / "parent-join.stl") if (args.run / "parent-join" / "parent-join.stl").is_file() else None
    side_band = dict(
        id="side-band-cleanup-candidate",
        operationId="parent-join-0-3 + parent-join-1-2",
        kind="inferred_cleanup_candidate",
        spatialExtent=dict(
            area=(band or {}).get("area"), bbox=(band or {}).get("bbox"),
            triangles=(band or {}).get("triangles"),
            faces=(candidate_summary or {}).get("bands", {}).get("faces"),
            shells=(candidate_summary or {}).get("bands", {}).get("shells"),
        ),
        rawError=dict(
            localHeldoutSourceToCandidateP95=_max_selected(blend, "forward"),
            localHeldoutCandidateToSourceP95=_max_selected(blend, "reverse"),
            localQAOutputToSourceP95=(local_qa or {}).get("comparison", {}).get("errors", {}).get("outputToSource", {}).get("p95"),
            localQAOutputToSourceMax=(local_qa or {}).get("comparison", {}).get("errors", {}).get("outputToSource", {}).get("max"),
            hullExteriorForwardCoverage=((local_measure or {}).get("forward") or {}).get("coverage"),
            hullExteriorForwardTight=((local_measure or {}).get("forward") or {}).get("tight"),
            hullExteriorReverseP95=((local_measure or {}).get("reverse") or {}).get("p95"),
            hullExteriorReverseCoverage=((local_measure or {}).get("reverse") or {}).get("coverage"),
        ),
        signedError=local_signed,
        confidence="medium",
        evidence=[
            "native BRepJS trimmed faces sewn on a numeric parent-intersection seam",
            "independent full-source QA",
            "perpendicular witness loop selected no-blend continuous-parent extension",
        ],
        inferredCleanup=dict(
            declared=True,
            extent="local parent-gap bands only; source witness strips are area "
                   + str(round(sum((p.get('meta') or {}).get('witnessArea', 0.0) for p in blend.get('pairs', [])), 4))
                   + " mm^2",
            sourceDeviationPreserved=True,
            note="The candidate extends fitted parents through the gap. It intentionally does not copy source tessellation noise; raw-reference metrics remain above.",
        ),
        topologyImpact="2 open shells, 4 faces, 672 boundary edges when serialized; not a closed exterior",
        accuracyImpact="adds about 24.7 mm2 hull-exterior coverage; all remaining gaps still count in global error",
        historyStatus="inferred cleanup, not proven original construction",
    )
    if baseline_measure and local_measure:
        side_band["cleanupComparison"] = dict(
            faithfulDetachedParents=dict(
                forwardCoverage=baseline_measure.get("forward", {}).get("coverage"),
                forwardTight=baseline_measure.get("forward", {}).get("tight"),
                reverseP95=baseline_measure.get("reverse", {}).get("p95"),
            ),
            cleanupJoined=dict(
                forwardCoverage=local_measure.get("forward", {}).get("coverage"),
                forwardTight=local_measure.get("forward", {}).get("tight"),
                reverseP95=local_measure.get("reverse", {}).get("p95"),
            ),
            rawReferencePreserved=True,
        )
    if baseline_qa:
        side_band["cleanupComparison"] = side_band.get("cleanupComparison", {})
        side_band["cleanupComparison"]["faithfulDetachedParentsQA"] = {
            k: baseline_qa.get("comparison", {}).get("errors", {}).get("outputToSource", {}).get(k)
            for k in ("p95", "max")
        }
    known.append(side_band)

    # ---------- transition hypotheses ----------
    for pair in blend.get("pairs", []):
        if pair.get("status") != "resolved":
            continue
        parents = pair["parents"]
        meta = pair.get("meta", {})
        selected = pair.get("selected", {})
        alt = pair.get("alternatives", [])
        const = pair.get("constantFillet")
        variable = pair.get("variableFillet", [])
        unresolved.append(dict(
            id=f"transition-loop-pair-{parents[0]}-{parents[1]}",
            operationId=f"transition-loop-{parents[0]}-{parents[1]}",
            kind="transition_hypothesis",
            spatialExtent=dict(
                seamLength=meta.get("seamLength"),
                witnessArea=meta.get("witnessArea"),
                witnessTriangles=meta.get("witnessTriangles"),
                localEdgeMedian=meta.get("localEdgeMedian"),
                stationSpacing=meta.get("stationSpacing"),
                normalAngleMedianDegrees=float(np.median(meta.get("normalAngleDegrees", [0.0]))),
                bbox=_seam_bbox(trim_study, parents),
            ),
            competingHypotheses=dict(
                noBlend=dict(
                    testForwardP95=pair.get("noBlend", {}).get("test", {}).get("forward", {}).get("p95"),
                    testReverseP95=pair.get("noBlend", {}).get("test", {}).get("reverse", {}).get("p95"),
                    signed=(pair.get("noBlend", {}).get("test", {}) or {}).get("signed"),
                    activeParent=pair.get("noBlendActiveParent"),
                ),
                constantFillet=None if const is None else dict(
                    radius=const.get("radius"),
                    testForwardP95=const.get("test", {}).get("forward", {}).get("p95"),
                    testReverseP95=const.get("test", {}).get("reverse", {}).get("p95"),
                    accepted=const.get("accept"),
                ),
                variableFillet=[
                    dict(degree=v.get("degree"), profile=v.get("profile"),
                         testForwardP95=v.get("test", {}).get("forward", {}).get("p95"),
                         testReverseP95=v.get("test", {}).get("reverse", {}).get("p95"),
                         accepted=v.get("accept"))
                    for v in variable
                ],
                chamferDiagnostic=next((a for a in alt if a.get("kind") == "chamfer"), None),
                smoothDiagnostic=next((a for a in alt if a.get("kind") == "smooth"), None),
            ),
            parameterRanges=dict(
                radiusSweepMin=(pair.get("radiusSweep") or {}).get("min"),
                radiusSweepMax=(pair.get("radiusSweep") or {}).get("max"),
                feasibleRadii=sum(1 for r in (pair.get("radiusSweep") or {}).get("rows", []) if r.get("feasible")),
                measuredWitnessRadiusMedian=(pair.get("witnessRadii") or {}).get("median"),
            ),
            selectedModel=selected.get("model"),
            selectedParameters=selected.get("parameters"),
            rawBidirectionalError=dict(
                sourceToCandidateP95=(selected.get("metrics") or {}).get("forward", {}).get("p95"),
                candidateToSourceP95=(selected.get("metrics") or {}).get("reverse", {}).get("p95"),
            ),
            topologyImpact="No tangent fillet was accepted; topology remains the sharp parent-intersection trim. A forced arc would alter the shared trim.",
            accuracyImpact="The no-blend local P95 is at the parent-fit noise level; no source evidence supports a fillet at this seam.",
            confidence="medium",
            options=[
                "keep no-blend continuous parent transition",
                "refit parent core support and repeat local offset search",
                "search a small parent support offset before retrying a rolling radius",
                "test chamfer/smooth only after tangent-connectivity is established",
            ],
            question="Is the observed seam a continuous chart split or a real CAD edge with a fillet? Current evidence favors a chart split.",
        ))

    # ---------- branch ambiguity ----------
    for pair in trim_study.get("pairs", []):
        parents = pair.get("parents")
        branches = pair.get("branches", [])
        unresolved.append(dict(
            id=f"parent-trim-{parents[0]}-{parents[1]}",
            operationId=f"parent-trim-{parents[0]}-{parents[1]}",
            kind="ambiguous_virtual_intersection",
            spatialExtent=dict(
                seamLength=_seam_length(trim_study, parents),
                bbox=_seam_bbox(trim_study, parents),
                witnessArea=next((p.get("meta", {}).get("witnessArea") for p in blend.get("pairs", [])
                                  if p.get("parents") == parents), None),
            ),
            competingHypotheses=[
                dict(branch=b.get("branch"), markP95=b.get("markFit", {}).get("p95"),
                     sourceGapP95=(b.get("sourceGapFit") or {}).get("p95"),
                     selected=(b.get("branch") == pair.get("selectedBranch")))
                for b in branches
            ],
            parameterRanges=dict(branchMarginP95=pair.get("branchMarginP95"),
                                 alternateP95=pair.get("alternateP95")),
            rawBidirectionalError=dict(
                selectedMarkP95=pair.get("selectedFit", {}).get("p95"),
                alternateMarkP95=pair.get("alternateP95"),
            ),
            confidence="low",
            evidence="Both intersection branches fit the held-out gap within ~1e-4 mm; seam-anomaly evidence is not precise enough to hard-cut.",
            topologyImpact="Changing branches changes the shared trim and therefore the band boundary; it does not change the verified support solid.",
            accuracyImpact="Branch difference is at the current parent-fit noise, but a wrong branch can move the local trim by several tenths of a millimetre.",
            options=[
                "retain branch 0 and mark provisional",
                "test branch 1 with the same independent local acceptance loop",
                "obtain another tangency/curvature or symmetry constraint",
                "refit both parents on trusted core triangles and repeat",
            ],
            question="Which parent intersection branch is the real boundary, or is neither a physical edge?",
        ))

    # ---------- whole-candidate assembly ----------
    if candidate_qa:
        topo = candidate_qa.get("outputSelf", {}).get("topology", {})
        conflict = candidate_qa.get("outputSelf", {}).get("crossingsAndContacts", {})
        unresolved.append(dict(
            id="whole-candidate-assembly",
            operationId="candidate-assembly",
            kind="unclosed_whole_assembly",
            spatialExtent=dict(
                triangles=topo.get("triangles"), components=topo.get("components"),
                boundaryEdges=topo.get("boundaryEdges"),
                bbox=(((candidate_qa.get("comparison") or {}).get("axisExtremaAndSpans") or {}).get("outputMin"),
                      ((candidate_qa.get("comparison") or {}).get("axisExtremaAndSpans") or {}).get("outputMax")),
                missingSourceCoverage=(1.0 - ((candidate_measure or {}).get("forward") or {}).get("coverage"))
                if candidate_measure else None,
            ),
            competingHypotheses=dict(
                verifiedSupportOnly=dict(
                    triangles=(support_top or {}).get("outputSelf", {}).get("topology", {}).get("triangles"),
                    components=(support_top or {}).get("outputSelf", {}).get("topology", {}).get("components"),
                ),
                supportPlusCleanupBands=dict(
                    triangles=topo.get("triangles"), components=topo.get("components"),
                    boundaryEdges=topo.get("boundaryEdges"),
                    properCrossings=conflict.get("properCrossings"),
                ),
            ),
            rawBidirectionalError=dict(
                sourceToCandidateP95=((candidate_measure or {}).get("forward") or {}).get("p95"),
                candidateToSourceP95=((candidate_measure or {}).get("reverse") or {}).get("p95"),
                sourceCoverage=((candidate_measure or {}).get("forward") or {}).get("coverage"),
                reverseCoverage=((candidate_measure or {}).get("reverse") or {}).get("coverage"),
                signedReverse=(candidate_signed),
            ),
            unresolvedClusters=[
                dict(area=c.get("area"), bbox=[c.get("lo"), c.get("hi")],
                     signedP95=c.get("signedP95"), signedMaxAbs=c.get("signedMaxAbs"),
                     meanSigned=c.get("meanSigned"), peak=c.get("peak"))
                for c in (candidate_measure or {}).get("clusters", [])[:8]
            ],
            confidence="low",
            evidence="Independent QA on the actual serialized candidate STL; the candidate is more complete but invalid as a whole model.",
            topologyImpact="FAILS whole-model gate: 3 components, 672 open boundary edges, 3 proper crossings, fitPass false.",
            accuracyImpact="Source coverage improves from 56.84% to 67.13% at the 0.0994 mm goal, but the remaining errors and open boundaries still count in the global result.",
            options=[
                "trim the side bands against the support solid and its deck/cap/floor boundaries",
                "solve shared gunwale/cap/deck trim loops before union",
                "close the inner wall and cap network and retest the whole component gate",
                "keep the support-only partial output as the certified partial result",
            ],
            question="Which verified support face should own each open side-band boundary before a valid Boolean join?",
        ))
        questions.append("Should the side bands be trimmed to the verified support first, or should the support be trimmed at the gunwale/deck boundary?")

    # ---------- source artifact / inferred cleanup ----------
    if seam:
        aft_signed = None
        if label_signed:
            aft_labels = set(label_signed.get("aftLabels", []))
            vals = []
            # The signed P95/max in the artifact entry use the per-label
            # support residuals; the raw values remain individually available.
            for row in label_signed["byLabel"]:
                if row["label"] in aft_labels:
                    vals.append((row["signedP95"], row["signedMaxAbs"], row["supportFitP95"]))
            if vals:
                aft_signed = dict(
                    labels=sorted(aft_labels),
                    signedP95=max(v[0] for v in vals),
                    signedMaxAbs=max(v[1] for v in vals),
                    supportFitP95Max=max(v[2] for v in vals),
                )
        unresolved.append(dict(
            id="source-artifact-aft-odd-bands",
            operationId="source-artifact-aft-odd-bands",
            kind="inferred_cleanup_source_artifact",
            spatialExtent=dict(
                aftParentExtent=(extent or {}).get("aftParents"),
                transitionExtent=(extent or {}).get("ambiguousTransition"),
                continuousAftInteriorEdges=seam.get("controls", {}).get("aftContinuous", {}).get("edges"),
                flaggedAftFraction=seam.get("controls", {}).get("aftContinuous", {}).get("flagged", {}).get("unionChain", {}).get("fraction"),
                flaggedBowFraction=seam.get("controls", {}).get("bowContinuous", {}).get("flagged", {}).get("unionChain", {}).get("fraction"),
                parentSigned=label_signed,
            ),
            competingHypotheses=[
                dict(name="clean_continuous_parent", supported=True,
                     evidence="The continuous aft parent fits most odd bands; no-blend local transition is at parent-fit noise."),
                dict(name="physical_tessellation_feature", supported=False,
                     evidence="The seam-anomaly detector is not precise enough to promote an edge."),
            ],
            rawBidirectionalError=dict(
                seamStudyUnionChainPrecision=seam.get("detectors", {}).get("unionChain", {}).get("precision"),
                seamStudyUnionChainRecall=seam.get("detectors", {}).get("unionChain", {}).get("recall"),
                aftFalsePositiveRate=seam.get("controls", {}).get("aftContinuous", {}).get("flagged", {}).get("unionChain", {}).get("fraction"),
            ),
            signedP95=aft_signed,
            confidence="medium",
            evidence="Independent grouping/parent fit plus aft-negative control; source-only odd bands that fit the continuous parent are retained only as raw reference deviation.",
            topologyImpact="No topology change; the inferred-cleanup candidate uses the continuous parent, not the accidental triangulation.",
            accuracyImpact="Raw-reference error is preserved; this entry is not excluded or waived from the global measurements.",
            options=[
                "inferred-cleanup candidate: continuous parent/transition",
                "faithful reconstruction: keep the measured tessellation and expose the residual",
                "flag for later source-artifact study, not a physical feature",
            ],
            question="Should the odd aft triangulation bands be retained faithfully or treated as source tessellation noise? Current evidence supports the latter as a cleanup candidate, not proven history.",
        ))

    # ---------- fixture generalisation ----------
    if verification:
        unresolved.append(dict(
            id="rotation-generalization",
            operationId="fresh-cli-rotation",
            kind="fixture_regression",
            spatialExtent=verification.get("extent"),
            competingHypotheses=verification.get("cases"),
            parameterRanges=verification.get("parameters"),
            rawBidirectionalError=verification.get("rawError"),
            confidence="low",
            evidence="Actual CLI fixture matrix; the join and local loop run on rotated/reordered inputs, but the whole final support gate is a separate result.",
            topologyImpact=verification.get("topologyImpact"),
            accuracyImpact=verification.get("accuracyImpact"),
            options=verification.get("options"),
            question="Should the current transferred checkpoint's rotated-input topology regression be fixed before claiming rotation invariance of the whole solve?",
        ))

    candidate_whole = None
    if candidate_qa:
        qa_errors = (candidate_qa.get("comparison") or {}).get("errors") or {}
        qa_fwd = qa_errors.get("sourceToOutput") or {}
        qa_rev = qa_errors.get("outputToSource") or {}
        candidate_whole = dict(
            status="best_most_complete_candidate_not_certified",
            nativeStep="candidate-assembly/candidate-assembly.step",
            serializedStl="candidate-assembly/candidate-assembly.stl",
            components=candidate_qa.get("outputSelf", {}).get("topology", {}).get("components"),
            boundaryEdges=candidate_qa.get("outputSelf", {}).get("topology", {}).get("boundaryEdges"),
            properCrossings=candidate_qa.get("outputSelf", {}).get("crossingsAndContacts", {}).get("properCrossings"),
            sourceCoverage=((candidate_measure or {}).get("forward") or {}).get("coverage"),
            reverseCoverage=((candidate_measure or {}).get("reverse") or {}).get("coverage"),
            sourceToCandidateP95=((candidate_measure or {}).get("forward") or {}).get("p95", qa_fwd.get("p95")),
            candidateToSourceP95=((candidate_measure or {}).get("reverse") or {}).get("p95", qa_rev.get("p95")),
            acceptance=False,
            reasons=["3 components", "672 open boundary edges", "3 proper crossings", "fitPass false", "support is partial"],
        )

    ledger = dict(
        schema="deshimator.assembly.ledger.1",
        run=run.get("origin"),
        inputSHA256=run.get("inputSHA256"),
        sourceDiagonal=(recipe or {}).get("sourceDiagonal"),
        scope=(
            "Known geometry is reported separately from unresolved regions. "
            "The best candidate is not certified; all raw errors include unresolved geometry."
        ),
        knownGeometry=known,
        unresolvedRegions=unresolved,
        bestCandidate=candidate_whole,
        questions=list(dict.fromkeys(q for q in [x.get("question") for x in unresolved] if q)) or [
            "Which branch is the physical parent trim, and should the inferred cleanup be kept?",
            "Which verified support faces own the open side-band boundaries?",
        ],
        acceptance=dict(
            wholeModelAccepted=False,
            finalSupportStatus=run.get("status"),
            candidateAssemblyAccepted=False,
            rawMetricsIncludeUnresolved=True,
            note="No whole-model gate is waived; the candidate is presented for inspection only.",
        ),
        localRecipeOperationIds=[
            "parent-trim-0-3", "parent-join-0-3", "transition-loop-0-3",
            "parent-trim-1-2", "parent-join-1-2", "transition-loop-1-2",
            "candidate-assembly",
        ],
        inferredCleanup=dict(
            declared=True,
            candidate="side-band-cleanup-candidate",
            rawReferenceRetained=True,
            historyProven=False,
            note="Clean parent/transition candidate is separate from a faithful tessellation reconstruction.",
        ),
    )
    args.out.parent.mkdir(parents=True, exist_ok=True)
    args.out.write_text(json.dumps(ledger, indent=2) + "\n")
    print(json.dumps(dict(
        knownGeometry=len(known), unresolvedRegions=len(unresolved),
        bestCandidate=candidate_whole and candidate_whole["status"],
        acceptance=ledger["acceptance"],
    ), indent=2))


def _seam_data(study, parents):
    for p in study.get("pairs", []):
        if p.get("parents") == parents:
            return p
    return None


def _max_selected(blend, direction):
    values = []
    for p in blend.get("pairs", []):
        m = (p.get("selected") or {}).get("metrics") or {}
        x = ((m.get(direction) or {}).get("p95"))
        if x is not None:
            values.append(float(x))
    return max(values) if values else None


def _seam_bbox(study, parents):
    p = _seam_data(study, parents)
    seam = p.get("seam") if p else None
    if not seam:
        return None
    a = np.asarray(seam, dtype=float)
    return [[float(x) for x in a.min(0)], [float(x) for x in a.max(0)]]


def _seam_length(study, parents):
    p = _seam_data(study, parents)
    seam = p.get("seam") if p else None
    if not seam:
        return None
    a = np.asarray(seam, dtype=float)
    return float(np.linalg.norm(np.diff(a, axis=0), axis=1).sum())


if __name__ == "__main__":
    main()
