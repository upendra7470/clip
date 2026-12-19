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

Language groups only label the reference corpus. The default benchmark uses the bundled Latin-script model. Real English and Telugu accuracy figures require a labeled scan corpus.

## Compare an offline engine

Generate a synthetic sanity-check set using installed Latin and Telugu fonts:

```sh
python packaging/make_ocr_corpus.py samples --latin-font /path/to/Latin.ttf --telugu-font /path/to/Telugu.ttf
python packaging/benchmark_ocr.py samples/samples.json --compare-tesseract eng+tel
```

The comparison requires an installed Tesseract executable and both language data files. It runs locally and reports both engines against the same reference text. Use real labeled scans for release decisions. The generated images only exercise script shaping, mixed-script pages, and contrast.

### Language selection

Use `clip scan notes.png --lang eng+tel --stdout` to read a mixed page or
`clip convert exam.pdf to docx --lang tel` for scanned Telugu pages.
The Go CLI prefers installed Clip packs. Without a matching pack, the
optional local Tesseract executable and its language data are required.
Python uses Tesseract directly for these languages.

| Option | Tesseract data |
|---|---|
| te, tel | tel |
| en+te, eng+tel | eng and tel |
| hi, hin | hin |
| ta, tam | tam |
| kn, kan | kan |

Run `tesseract --list-langs` to check the installed data. On Ubuntu, install
`tesseract-ocr-eng` and `tesseract-ocr-tel` for mixed English and Telugu.
The default OCR remains local. Source installations without RapidOCR or
ONNX Runtime can fall back to local English Tesseract. No models are
downloaded when opening a scan.
