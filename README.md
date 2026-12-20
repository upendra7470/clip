# Clip

Clip is a command-line tool for extracting text, reading scans with offline OCR, and converting files on macOS, Linux, and Windows. Copy text to your clipboard, print it for use in scripts, or save it to a file. Official binaries include the OCR engine and models.

[![Latest release](https://img.shields.io/github/v/release/upendra7470/clip)](https://github.com/upendra7470/clip/releases/latest)
[![Build and test](https://github.com/upendra7470/clip/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/upendra7470/clip/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

## Install

The installers download the latest published release and verify its SHA-256 checksum and GitHub build provenance. Install a current [GitHub CLI](https://cli.github.com/) and run `gh auth login` before using the install scripts.

**Already installed?** Run the update command for your platform below. Clip checks published releases, so a change merged into `main` becomes available to `clip update` when a new release is published.
Run `clip doctor` (or `clip-ocr doctor` on Windows) to check which executable your shell finds and whether OCR and conversion are ready.

**macOS or Linux** · Intel/AMD x64 and ARM64

```sh
installer=$(mktemp) &&
curl -fsSL -o "$installer" https://raw.githubusercontent.com/upendra7470/clip/main/install.sh &&
sh "$installer"
status=$?
rm -f "${installer:-}"
(exit "$status")
```

Run `clip --version` to verify the installation. If your shell cannot find the command, use `"$HOME/.local/bin/clip" --version`.

**Windows** · x64 · Command Prompt or PowerShell

```bat
powershell.exe -NoProfile -NonInteractive -Command "(Invoke-WebRequest -UseBasicParsing -ErrorAction Stop 'https://raw.githubusercontent.com/upendra7470/clip/main/install.ps1').Content | Invoke-Expression"
```

The installer prints the installed version. Open a new terminal window and run `clip-ocr --ocr-status`. On Windows, use `clip-ocr` in the examples below because Windows reserves `clip.exe` for its clipboard command.

## Update Clip

| Platform | Update | Verify |
| --- | --- | --- |
| macOS or Linux | `clip update` | `clip --version` |
| Windows | `clip-ocr update` | `clip-ocr --version` |

Add `--enable` to the update command to opt into background updates.
After an upgrade made by a rollback-aware updater, use `clip update --disable`
then `clip rollback` to download and verify the previous release. See the
[installation guide](INSTALLATION.md) for limitations.

For manual downloads, a custom install directory, or removal instructions, see the [installation guide](INSTALLATION.md).

## File conversion

In builds that include the converter, run these commands from the folder
containing your PDF. Use `clip-ocr` on Windows.

```sh
clip doctor --fix
clip convert jntuh.pdf to docx --report
```

Clip creates `jntuh.docx` and `jntuh.docx.report.json` beside the PDF.
The default mode creates editable text. For a visual copy of each page,
use `clip convert jntuh.pdf to pages.docx --mode layout`. Existing files
are protected. The original `clip --convert INPUT to OUTPUT` syntax still works.

Release builds prepare their own converter locally. A first run can take
longer while Clip extracts the engine. Earlier releases and plain Go builds
can use a separate [Python installation](docs/CONVERSION.md).
Check `clip --help` for the features in your version.

## Everyday commands

| Task | Command |
|---|---|
| Inspect a PDF | `clip inspect report.pdf` |
| Scan without network requests | `clip --offline scan notes.png --stdout` |
| Read English and Telugu with [local language data](docs/OCR-BENCHMARK.md) | `clip scan notes.png --lang eng+tel --stdout` |
| Create a masked text copy | `clip redact notes.pdf` |
| Watch an inbox and save results in a sibling folder | `clip watch ./inbox` |
| Index documents | `clip index ./reports` |
| Find an exact phrase with line numbers | `clip search '"payment terms"'` |
| Extract labeled exam details | `clip --schema exam --format json --stdout exam.pdf` |
| Stream a local text file without loading it into memory | `clip --stream --stdout notes.txt` |
| Stream a directory in sorted order | `clip --stream --jobs 4 --format jsonl --stdout ./reports` |

`clip redact` creates a text file. Check the result before sharing.
The original PDF and its images are unchanged. For visible PDF redactions
use the [editor](docs/EDITOR.md).

### Privacy and performance

Put `--offline` first or set `CLIP_OFFLINE=1` to block Clip's URL downloads,
network update checks and Python AI requests, including local HTTP providers.
The index stores searchable document text on this computer.

`--cache` opts into a separate on-disk cache of extracted text. Clip reuses
entries for up to 24 hours. Content, path, extraction settings, model packs
and release version affect reuse. Old entries remain until overwritten or
removed. Leave caching off for sensitive documents. Streaming keeps one
worker group in memory and can emit partial results before a later file fails.

## Desktop editor

[Clip Editor](docs/EDITOR.md) opens scans beside editable OCR text and saves corrected PDFs, Word exports, and copies of supported Office documents.

## Quick start

Put options before the filename and the optional range after it.

```sh
clip report.pdf 5-10                         # Copy pages 5 through 10
clip --stdout receipt.png                    # Read an image in the terminal
clip --format markdown --output rows.md sales.xlsx
```

Ranges follow the input format. For a presentation, `clip "Q4 review.pptx" 3-5` copies slides 3 through 5. Use `5` for one unit, `5-` for the fifth through the end, or `-5` for the first five. Use `clip --list report.pdf` to inspect a document and `clip --ocr-status` to check the bundled engine.

### Supported formats

| Input | Formats | Selection |
|---|---|---|
| Documents | PDF, DOCX, ODT, RTF | Pages, sections, or paragraphs |
| Presentations | PPT, PPTX | Slides |
| Spreadsheets | CSV, XLSX, ODS | Rows |
| Text and markup | TXT, Markdown, HTML | Lines or sections |
| Structured data | JSON, XML, YAML | JSON lines, XML/YAML entries or values |
| Images | PNG, JPEG, GIF, BMP, TIFF, WebP | Whole image |

The bundled OCR model reads printed Latin-script text. When the first OCR pass on an image or scanned page scores poorly, Clip tries extra preprocessing and keeps a result that improves the score without discarding most of the recognized text. Review warnings go to standard error. For scanned PDFs, recognition quality depends on the resolution and legibility of the original scan.

## Features

See the [latest release](https://github.com/upendra7470/clip/releases/latest) for installers and release notes. Run `clip --help` to see the options in your copy.

| Task | Example | Guide |
|---|---|---|
| Capture and copy text from the screen | `clip --screen` | [Screen OCR](docs/V2.2.md) |
| Recover text from a difficult scan | `clip --enhance --stdout receipt.png` | [Multi-pass OCR](docs/V2.7.md) |
| Check and correct OCR beside the scan | `clip --review receipt.png` | [Review mode](docs/OCR-REVIEW.md) |
| Review a folder or reuse an invoice template | `clip --review --batch ./receipts` | [Batch review](docs/OCR-REVIEW.md#review-a-folder) |
| Apply a saved template from the terminal | `clip --review --batch --template supplier.json --output results ./invoices` | [Template automation](docs/OCR-REVIEW.md#automate-a-template) |
| Search a folder of documents | `clip --index ./reports`, then `clip --search "payment terms"` | [Local search](docs/V2.8.md) |
| Extract fields from an invoice | `clip --schema invoice --format json --stdout invoice.pdf` | [Structured extraction](docs/V2.9.md) |
| Process new files as they arrive | `clip --watch-folder ./inbox --output-dir ./processed` | [Folder automation](docs/V2.11.md) |
| Find passages that answer a question | `clip --ask "When is payment due?" --stdout contract.pdf` | [Citations and comparison](docs/V3.0.md) |
| Mask email addresses in extracted text | `clip --redact --sensitive-types email --output share.txt notes.pdf` | [Redaction](docs/V3.1.md) |
| Record and check file integrity | `clip --output report.txt --manifest receipt.json report.pdf` | [Extraction manifests](docs/V3.2.md) |
| Check extraction quality in a script | `clip --quality --min-quality 80 --stdout scan.pdf` | [Quality reports](docs/V3.3.md) |

### v4.0 pipelines

Read a PDF from another process, extract a public HTTPS document, or process a folder with several workers. Parallel batches keep their results in sorted path order.

```sh
clip --stdin --stdout < report.pdf
clip --stdout "https://raw.githubusercontent.com/upendra7470/clip/main/CHANGELOG.md"
clip --recursive --jobs 4 --format jsonl --stdout ./reports
```

The URL example reads Clip's changelog from GitHub. Extraction and OCR run on your computer. Use `clip --help-all` for the complete option reference or see the [pipeline guide](docs/V4.0.md) for input limits and Windows examples.

## Ask documents with AI (Python preview)

With an installed, running local Ollama model, ask a question using `clip-python --ai-ask "When is payment due?" --ai-model YOUR_MODEL --stdout report.pdf`. Clip shows the answer alongside selected source excerpts. In Clip Editor, **Text tools → Ask AI** searches all retained document pages and supports follow-up questions. A cloud provider can also be configured explicitly through the Python CLI. Check AI answers against the excerpts: Clip flags absent or unknown source IDs. A valid ID alone cannot confirm a claim. See the [AI guide](docs/PYTHON.md#ask-documents-with-ai) for setup, privacy, and limitations.

## Development

Build from the repository root with the Go version specified in [go.mod](go.mod).

```sh
go build -o clip ./cmd/clip
go test ./...
```

The release workflow embeds the native OCR engine and models. A plain source build uses a placeholder OCR bundle and looks for a Python converter. Use an official binary to try bundled OCR.

The [Python preview](docs/PYTHON.md) installs as `clip-python` and runs its own local extraction and OCR pipeline.

[Changelog](CHANGELOG.md) · [File-manager integrations](integrations/README.md) · [Contributing](CONTRIBUTING.md) · [Security policy](SECURITY.md) · [MIT license](LICENSE)

Compare OCR accuracy, reading order, table alignment, and runtime with the [OCR benchmark](benchmarks/ocr/README.md).
