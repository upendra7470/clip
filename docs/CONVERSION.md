# File conversion

```sh
clip --convert jntuh.pdf to jntuh.docx
clip --convert report.docx to report.pdf
clip --convert "my scan.png" to "my scan.docx"
clip --convert photo.png to photo.jpg
clip --convert report.pdf to page.png
clip --convert sales.csv to sales.xlsx
clip --convert data.json to data.yaml
clip --conversions
```

The destination extension chooses the output format. Files are saved automatically at that path, or in the current folder for a relative filename. Paths with spaces must be quoted. Existing files and the original source are never overwritten. The destination folder must already exist. If conversion fails, completed staged data is cleaned up rather than replacing your files.

## Engines and installation

Run `clip doctor` to identify the active executable and conversion engine.
New release builds include a private converter. `clip doctor --fix` prepares
and checks it from local bundled bytes. `CLIP_PYTHON` overrides this choice,
so unset a stale override before repairing. No AI service is used.

For a source checkout, install the matching Python package in a Python
3.11–3.13 environment. For example, on macOS or Linux use these commands
from the repository root.

```sh
python3 -m venv .venv
.venv/bin/python -m pip install .
.venv/bin/python -m clipocr --convert jntuh.pdf to jntuh.docx
```

On Windows use `py -3.12 -m venv .venv` and `.venv\Scripts\python.exe`.
The Python package has its own version. Installing it leaves the Go CLI version
unchanged. Use `clip update` for a published CLI release.

## Supported outputs

All supported Clip document inputs (including PDF, DOCX, PPT/PPTX, XLSX, ODT/ODS, RTF, text/markup/data, and images) can be exported to these targets:

| Output | Behavior |
|---|---|
| TXT, MD | Extracted text; Markdown output is plain text, not reconstructed formatting |
| HTML | Escaped extracted text, organized in preformatted sections |
| JSON, JSONL, YAML, XML | A documented content representation containing sections; JSON ↔ YAML preserves structured values |
| CSV, TSV | Extracted rows/cells; formula-like cells are escaped for spreadsheet safety |
| DOCX | Editable text; original PDF page boundaries become page breaks |
| XLSX | Cell rows, with strings stored as text rather than executable formulas |
| PPTX | Text split into new slides; does not recreate source slide design |
| PDF | Reflowed text for documents; image inputs retain their visible image |
| PNG, JPEG, WebP, TIFF, BMP, GIF | Raster images; PDF pages and multi-frame images become numbered output files |

This is **content conversion**, not an exact-layout Office/PDF converter. Text exports can lose styling, diagrams, forms, links and media. PDF-to-Word has additional reconstruction and visual modes below. Converting a document to an image first reflows its extracted text to a PDF. Same-extension copies preserve the original bytes. Legacy `.doc`, audio/video, SVG, and other unlisted formats are not supported. Run `--conversions` for the exact extension list.

For example, a three-page PDF converted to `page.png` produces `page-001.png`, `page-002.png`, and `page-003.png`. A single page produces `page.png`. Multi-sheet XLSX → CSV/TSV similarly creates one numbered file per sheet. Image outputs are static frames, so animation timing is not preserved. JSON/YAML unsupported value types fail rather than being silently changed.

Inputs are limited to 50 MiB, extracted text to 12 MiB, and output to 256 MiB. Raster export supports up to 150 pages/frames at a maximum rendered PDF edge of 2,400 pixels. Text PDF and presentation exports support up to 150 pages/slides. PDF font coverage is limited: characters the font cannot represent cause an error; DOCX/TXT retain Unicode text. OCR accuracy depends on the scan.

## Batch conversion

Create the output folder, then convert several inputs to a shared format:

```sh
clip --convert-batch --format docx --output-dir converted "notes 1.pdf" "notes 2.pdf"
```

Clip reports progress and failures to stderr. A failed file does not prevent the remaining inputs from running. Press Ctrl+C to stop. Files completed before cancellation remain available, and an existing destination is never overwritten. Use distinct input names when their stems would produce the same destination.

PDF-to-Word uses a layout heuristic for aligned numeric tables and preserves spacing for other aligned text. Check the Word output against the source when reading order or exact layout matters.

For PDF-to-Word, Clip reads sufficiently aligned two-column prose down the left column before the right. When layout may need review, the command reports the affected source page. Numeric tables still use editable Word cells. Compare the result against the original PDF before relying on reading order.

### PDF to Word modes

Use `clip --convert lesson.pdf to docx --mode balanced --report` to save
`lesson.docx` and a JSON review report beside the input. The report counts
extracted characters, detected document elements and outputs. It does not
estimate recognition accuracy. Existing files block the entire operation.

* `fast` uses plain text, including OCR when the page has no text layer.
* `balanced` (default) reconstructs editable paragraphs, likely headings,
  repeated margins, simple linear equations, numeric tables and column order.
  Word font substitutions depend on installed fonts. Up to 16 visible image
  regions per unrotated page are appended after its text.
* `layout` places a rendered image of each PDF page into Word. Use this for
  diagrams and complex scans when appearance matters more than editable text.

Check equations, page breaks and OCR against the original before sharing.
