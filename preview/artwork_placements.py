"""Read the audited texture placements used by the release exporters."""

from collections import defaultdict
from csv import DictReader


def read_placements(path):
    result = defaultdict(set)
    with path.open(encoding="utf-8-sig", newline="") as source:
        for row in DictReader(source, delimiter="\t"):
            result[row["PNG"]].add((row["Source"], row["Rectangle"]))
    return result
