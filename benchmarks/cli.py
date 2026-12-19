"""Measure full process latency, including interpreter or CLI startup."""

import json
from pathlib import Path
from statistics import median
import subprocess
import sys
import tempfile
import time


def measure(binary, args):
    samples = []
    for _ in range(7):
        start = time.perf_counter()
        subprocess.run([binary, *args], check=True, stdout=subprocess.DEVNULL,
                       stderr=subprocess.PIPE, timeout=30)
        samples.append((time.perf_counter() - start) * 1000)
    return round(median(samples), 2)


with tempfile.TemporaryDirectory() as folder:
    root = Path(folder)
    text = root / "short.txt"
    text.write_text("Clip benchmark\n" * 50)
    from reportlab.pdfgen.canvas import Canvas

    pdf = root / "ten.pdf"
    canvas = Canvas(str(pdf))
    for n in range(10):
        canvas.drawString(50, 710, f"Clip page {n}")
        canvas.showPage()
    canvas.save()
    targets = {"startup": 50, "text": 100, "ten_pages": 1000, "cached": 100}
    cases = {"startup": ["--version"], "text": ["--stdout", text],
             "ten_pages": ["--stdout", pdf], "cached": ["--cache", "--stdout", pdf]}
    results = {name: measure(sys.argv[1], args) for name, args in cases.items()}
    print(json.dumps({"median_ms": results, "target_ms": targets}))
    for name, target in targets.items():
        if results[name] > target:
            print(f"::warning::{name} exceeded {target} ms")
        if results[name] > 5 * target:
            raise SystemExit(f"Regression budget exceeded for {name}")
