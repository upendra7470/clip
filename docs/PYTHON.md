# Clip Python preview

Clip Python extracts text and runs OCR locally. It installs as `clip-python` so you can try it alongside your current Clip installation.

## Install

The preview requires Python 3.11 to 3.13 and an internet connection during installation. On Windows, paste this into Command Prompt or PowerShell:

```cmd
py -m pip install "https://github.com/upendra7470/clip/archive/refs/heads/main.zip"
```

On macOS and Linux, run this in your Python environment:

```sh
python3 -m pip install "https://github.com/upendra7470/clip/archive/refs/heads/main.zip"
```

From a local checkout, use `python -m pip install .` instead. If the executable is outside your PATH, use `py -m clipocr --version` on Windows or `python3 -m clipocr --version` on macOS and Linux.

## Desktop editor

Open the [desktop editor](EDITOR.md) with `clip-editor` or `clip-python --edit`.

## Try it

```sh
clip-python --version
clip-python --ocr-status
clip-python --image --stdout receipt.png
clip-python --pdf --layout exact --stdout scan.pdf
clip-python --make-searchable --output searchable.pdf scan.pdf
clip-python --schema invoice --format json --stdout invoice.pdf
clip-python --recursive --jobs 4 --format jsonl --stdout ./documents
```

Use `clip-python --help` for the options. The preview includes text and scan extraction, document ranges, structured fields and tables, local search, folder watching, redaction, manifests, and clipboard workflows. Interactive review opens a local Tk window. Existing version 1 label templates can be used with `--review --batch --template` to export records, evidence, and exceptions to a new directory.

## Compatibility

OCR uses RapidOCR with bundled Latin models after installation. ONNX Runtime and PDFium provide native components through Python wheels. Clipboard operations require an available OS clipboard backend, and screen selection and review require Tk and a graphical session.

The preview has its own manifests, presets, index, and review session files. The Go release still provides signed automatic updates, verified model packs, rich clipboard, portable release binaries, and the browser-based review workflow. Legacy PowerPoint extraction and scanned PDF layout can differ between editions.

## OCR retry selection

When Python OCR retries an image, it compares confidence and recognized text coverage. A retry that contains less than half as many recognized characters as the initial result is excluded, to reduce the risk of losing most of the text. If the initial result is empty, retries remain eligible. This is a heuristic, so review OCR results before relying on them.

## Ask documents with AI

AI answers are optional. For local use, start Ollama and install a model, then run:

```sh
clip-python --ai-ask "When is payment due?" --ai-model YOUR_MODEL --stdout contract.pdf
clip-python --ai-ask "Summarize the documents" --ai-model YOUR_MODEL --recursive --stdout ./documents
```

Clip selects up to eight short excerpts by keyword overlap (or the first excerpts if there is no match), sends them to the model, and displays the answer and extracted-text line references. This is not comprehensive search, and AI-generated citations and answers are not verified. For a machine-readable answer and excerpts, add `--format json`. PDF references refer to lines in extracted text, not original page numbers. The existing `--ask` remains an offline, non-AI evidence search.

For an OpenAI-compatible chat completion provider, explicitly choose `--ai-provider compatible --ai-url https://YOUR_PROVIDER/v1 --ai-model YOUR_MODEL` and set `CLIP_AI_KEY` in your environment. This sends your question and selected document excerpts to that provider, which may charge for requests. URLs must use HTTPS, and Clip does not follow redirects. API keys are read from the environment and are not saved by Clip. Check your provider's compatibility and privacy policies before use.
