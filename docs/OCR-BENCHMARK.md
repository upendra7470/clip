# OCR benchmark

Run this from a Clip source checkout after installing the Python package:

```sh
python packaging/benchmark_ocr.py path/to/samples.json
```

The manifest lists image paths relative to itself, transcription text, and a group. Use images you can share or keep the manifest and images local.

```json
[
  {"image": "english-notes.png", "group": "english-notes", "text": "Computer Networks"},
  {"image": "english-receipt.png", "group": "english-receipt", "text": "Total 250"},
  {"image": "telugu-notes.png", "group": "telugu-notes", "text": "తెలుగు"},
  {"image": "mixed-notes.png", "group": "telugu-english", "text": "తెలుగు notes"}
]
```

Use scans from more than one source per group and include readable, skewed, and low-contrast examples. Keep the same manifest when comparing engines. The report measures character error rate after Unicode normalization and whitespace folding. Lower is better. First-sample timing can include model loading.

Language groups label the reference corpus. They do not enable a language model. Telugu results are exploratory because Clip currently ships a Latin-script OCR model. Real English and Telugu accuracy figures require a labeled scan corpus.
