"""Run the exported tree model on descriptors produced by the Go CLI.

Usage: python3 examples/predict.py forest/model.json results/benchy.json.gz
Standard library only. Use trusted model files from cmd/train.
"""

import gzip
import json
import sys


def predict(model, descriptor):
    """Return the majority class and fraction of trees voting for it."""
    if len(descriptor) != len(model["features"]):
        raise ValueError("wrong descriptor length")
    votes = [0] * len(model["classes"])
    for tree in model["trees"]:
        node = 0
        while True:
            column, threshold, left, right = tree[node]
            if column == -1:
                votes[left] += 1
                break
            node = left if descriptor[column] <= threshold else right
    best = votes.index(max(votes))
    return {"label": model["classes"][best], "vote": votes[best] / len(model["trees"])}


def check(model_path, report_path):
    with open(model_path, encoding="utf-8") as f:
        model = json.load(f)
    reader = gzip.open if report_path.endswith(".gz") else open
    with reader(report_path, "rt", encoding="utf-8") as f:
        report = json.load(f)
    if model["version"] != 1 or report.get("descriptorNames") != model["features"]:
        raise ValueError("expected a matching model and a report generated with -descriptors")
    n = 0
    for region in report["regions"]:
        if region["surface"] == "unresolved":
            continue
        got = predict(model, region["descriptor"])
        if got != region["prediction"]:
            raise ValueError(f"prediction mismatch at region {region['id']}")
        n += 1
    print(f"All {n} predictions and vote fractions match Go.")


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    check(*sys.argv[1:])
