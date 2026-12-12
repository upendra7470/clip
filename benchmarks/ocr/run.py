#!/usr/bin/env python3
"""Measure the accuracy and speed of one or more Clip builds."""

import argparse
import json
from pathlib import Path
import re
import statistics
import subprocess
import time

CORPUS = Path(__file__).resolve().parent


def normalize(text):
    return " ".join(text.casefold().split())


def error_rate(expected, actual):
    previous = list(range(len(actual) + 1))
    for index, target in enumerate(expected, 1):
        row = [index]
        for column, observed in enumerate(actual, 1):
            row.append(
                min(
                    row[-1] + 1,
                    previous[column] + 1,
                    previous[column - 1] + (target != observed),
                )
            )
        previous = row
    return round(previous[-1] / len(expected), 4)


def reading_order(cells, actual):
    position = 0
    found = 0
    for cell in cells:
        value = normalize(cell)
        match = actual.find(value, position)
        if match != -1:
            found += 1
            position = match + len(value)
    return round(found / len(cells), 4)


def table_alignment(rows, actual):
    if not rows:
        return None
    observed = [
        list(map(normalize, re.split(r"\t+| {2,}", line.strip())))
        for line in actual.splitlines()
    ]
    return round(
        sum(list(map(normalize, row)) in observed for row in rows) / len(rows), 4
    )


def measure(binary, case, samples):
    filename = CORPUS / "fixtures" / case["file"]
    command = [str(binary), "--layout", "exact", "--stdout", str(filename)]
    durations, runs = [], []
    for _ in range(samples):
        start = time.perf_counter()
        result = subprocess.run(
            command,
            capture_output=True,
            text=True,
            encoding="utf-8",
            timeout=120,
            check=False,
        )
        durations.append((time.perf_counter() - start) * 1000)
        runs.append((result.returncode, result.stdout))
    exit_code, text = runs[0]
    cells = [cell for row in case["lines"] for cell in row]
    expected, actual = normalize(" ".join(cells)), normalize(text)
    return {
        "fixture": case["file"],
        "character_error_rate": error_rate(expected, actual),
        "word_error_rate": error_rate(expected.split(), actual.split()),
        "reading_order": reading_order(cells, actual),
        "table_alignment": table_alignment(
            [row for row in case["lines"] if len(row) > 1], text
        ),
        "median_ms": round(statistics.median(durations), 1),
        "exit_code": exit_code,
        "repeatable": all(run == runs[0] for run in runs),
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "binaries", type=Path, nargs="+", help="Clip executables to compare"
    )
    parser.add_argument("--samples", type=int, default=3)
    args = parser.parse_args()
    if args.samples < 1:
        parser.error("--samples must be positive")
    cases = json.loads((CORPUS / "cases.json").read_text(encoding="utf-8"))
    data = []
    for path in args.binaries:
        binary = path.resolve(strict=True)
        version = subprocess.check_output(
            [str(binary), "--version"], text=True, timeout=10
        ).strip()
        subprocess.run(
            [str(binary), "--ocr-status"],
            stdout=subprocess.DEVNULL,
            timeout=30,
            check=True,
        )
        data.append(
            {
                "binary": str(binary),
                "version": version,
                "cases": [measure(binary, case, args.samples) for case in cases],
            }
        )
    print(json.dumps(data, indent=2))


if __name__ == "__main__":
    main()
