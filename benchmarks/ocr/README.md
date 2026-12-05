# OCR benchmark

This local benchmark uses synthetic receipts, a low-contrast skewed scan, screenshots, and a scanned two-column PDF. The reference text and expected layout are in `cases.json`.

Pass an installed release and a candidate executable to compare them. Both need access to the bundled OCR engine or the same development engine and models.

```sh
python3 benchmarks/ocr/run.py /path/to/clip-v4.0.0 /path/to/clip-candidate --samples 5
```

The JSON report includes character and word error rates (lower is better), reference cells found in reading order, aligned rows, median runtime, and command exit status. Reading order expects left-to-right cells within each row. Alignment requires both cells on one line with a column separator. Text metrics fold case and normalize whitespace. The runtime includes CLI startup, input preparation, OCR, and rendering. Use the same machine and OCR model for both builds.

## Initial comparison

On one Linux x64 machine with the same OCR engine and models, five runs per fixture produced these character error rates.

| Fixture | v4.0.0 | Adaptive OCR |
|---|---:|---:|
| Receipt | 0% | 0% |
| Low-contrast skewed scan | 51.85% | 3.70% |
| Screenshot | 0% | 0% |
| Rotated screenshot | 96.20% | 0% |
| Scanned two-column PDF | 0% | 0% |

The candidate recovered all reference cells in reading order on both difficult fixtures. Their median runtimes rose from 0.53 to 3.47 seconds and from 0.57 to 2.54 seconds respectively. The clean fixtures retained their accuracy and layout scores.
