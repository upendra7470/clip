"""Measure the bundled OCR engine against labeled image samples."""

import argparse
import json
from pathlib import Path
from time import perf_counter
import unicodedata

from PIL import Image

from clipocr.scan import recognize


def edit_distance(expected, actual):
    previous = list(range(len(actual) + 1))
    for index, left in enumerate(expected, 1):
        row = [index]
        for column, right in enumerate(actual, 1):
            row.append(min(row[-1] + 1, previous[column] + 1,
                           previous[column - 1] + (left != right)))
        previous = row
    return previous[-1]


def normalize(text):
    return " ".join(unicodedata.normalize("NFC", text).split())


def evaluate(manifest, engine=recognize):
    samples = json.loads(manifest.read_text(encoding="utf-8"))
    if not isinstance(samples, list) or not samples:
        raise ValueError("The manifest must contain a nonempty list of samples.")
    rows = []
    for sample in samples:
        reference = normalize(sample["text"])
        if not 1 <= len(reference) <= 4000:
            raise ValueError("Each reference must contain 1 to 4,000 characters.")
        with Image.open(manifest.parent / sample["image"]) as image:
            start = perf_counter()
            result = normalize(engine(image))
            elapsed = perf_counter() - start
        if len(result) > 8000:
            raise ValueError(f"OCR result is too long to score: {sample['image']}")
        edits = edit_distance(reference, result)
        rows.append({"image": sample["image"], "group": sample["group"], "characters": len(reference),
                     "edits": edits, "cer": edits / len(reference), "seconds": round(elapsed, 3)})

    groups = {}
    for group in sorted({row["group"] for row in rows}):
        matching = [row for row in rows if row["group"] == group]
        groups[group] = {"samples": len(matching),
                         "cer": sum(row["edits"] for row in matching) / sum(row["characters"] for row in matching)}
    return {"samples": rows, "groups": groups}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("manifest", type=Path)
    args = parser.parse_args()
    print(json.dumps(evaluate(args.manifest), ensure_ascii=False, indent=2))


if __name__ == "__main__":
    main()
