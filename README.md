<div align="center">

# Clip

### Any document. One command. Straight to your clipboard.

Clip is a fast, private, cross-platform CLI that extracts useful text from documents, spreadsheets, presentations, images, and scanned PDFs.

[![CI](https://github.com/upendra7470/clip/actions/workflows/ci.yml/badge.svg)](https://github.com/upendra7470/clip/actions/workflows/ci.yml)
[![Security](https://github.com/upendra7470/clip/actions/workflows/security.yml/badge.svg)](https://github.com/upendra7470/clip/actions/workflows/security.yml)
[![Latest release](https://img.shields.io/github/v/release/upendra7470/clip?display_name=tag&sort=semver)](https://github.com/upendra7470/clip/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-7c3aed.svg)](LICENSE)

**Windows · macOS · Linux** &nbsp;|&nbsp; **Offline OCR** &nbsp;|&nbsp; **No runtime dependencies**

[Install](#install) · [Quick start](#quick-start) · [Features](#why-clip) · [Command reference](#command-reference) · [Formats](#supported-formats) · [Roadmap](#roadmap)

</div>

---

```console
$ clip report.pdf 5-10
✓ Found: report.pdf
✓ Extracted pages 5-10 successfully
✓ Copied to clipboard
```

Clip detects the file type automatically, understands document-specific ranges, and performs OCR locally. Your files and extracted text never leave your computer.

> [!IMPORTANT]
> The latest published stable release is **v2.0.0**. Capabilities through **v3.3** are merged on `main`; v4.0 is being reviewed in the [release roadmap](#roadmap). Official installers always install the latest published release.

## Why Clip

- **One memorable command** for documents, spreadsheets, presentations, images, and scans.
- **Private by design**—extraction and OCR run locally, with no upload or cloud API.
- **Self-contained releases**—OCR models, PDF processing, and native clipboard support ship in one executable.
- **Precise extraction**—copy only the pages, slides, rows, lines, sections, or entries you need.
- **Scanned-PDF intelligence**—combine native text and OCR page by page.
- **Structured output**—produce plain text, Markdown, JSON, JSONL, or Unicode-safe AI chunks.
- **Private document intelligence**—summarize, find cited evidence, and compare documents without a cloud model.
- **Cross-platform**—native binaries for Windows, macOS, Linux x64, and Linux ARM64.
- **Defensive parsing**—bounded reads, archive limits, image limits, and OCR timeouts protect the host.

## Install

Official releases are single, self-contained executables. You do **not** need Tesseract, Poppler, Python, Java, Go, Homebrew, or a separate Linux clipboard utility.

### macOS and Linux

```sh
curl -fsSL https://raw.githubusercontent.com/upendra7470/clip/main/install.sh | sh
```

### Windows PowerShell

```powershell
irm https://raw.githubusercontent.com/upendra7470/clip/main/install.ps1 | iex
```

Open a new terminal if `clip` is not immediately found, then verify the installation:

```sh
clip --version
clip --ocr-status
```

Prefer a manual installation? Download the correct binary and its checksum from [GitHub Releases](https://github.com/upendra7470/clip/releases/latest). See the [complete installation guide](INSTALLATION.md) for custom locations, `PATH` setup, checksum verification, and uninstall instructions.

## Quick start

The basic form is:

```sh
clip <file> [range]
```

```sh
# Documents and ranges
clip contract.pdf
clip contract.pdf 4-9
clip "Q4 Review.pptx" 2-
clip customers.xlsx -20
clip notes.txt 30-50

# Images and scanned PDFs
clip receipt.png
clip scanned-contract.pdf

# Structured or file output
clip --smart scan.png
clip --format markdown --stdout spreadsheet.xlsx
clip --format jsonl --chunks 1200 --output handbook.jsonl handbook.pdf
clip --recursive --output knowledge.md ./documents

# Pipelines, URLs, and high-throughput batches
clip https://example.com/public-report.pdf --stdout
cat scan.png | clip --stdin --stdin-name scan.png --stdout
clip --recursive --jobs 4 --format jsonl --stdout ./documents

# Inspection and setup
clip --list workbook.xlsx
clip --ocr-status
clip --completion zsh
```

When only a filename is supplied, Clip searches the current directory and common locations such as Downloads, Desktop, and Documents.

### Range syntax

Ranges use the natural unit for each format:

| Syntax | Meaning | Example |
|---|---|---|
| `5` | One unit | Page 5 |
| `5-10` | Inclusive range | Pages 5 through 10 |
| `5-` | From a unit to the end | Slide 5 onward |
| `-10` | From the beginning to a unit | First 10 rows |

## Command reference

### Stable in v2.0.0

| Option | Purpose |
|---|---|
| `--smart` | Improve OCR input and produce structure-preserving Markdown |
| `--format text\|markdown\|json\|jsonl\|csv` | Select the output representation |
| `--chunks N` | Split output into Unicode-safe chunks of approximately `N` characters |
| `--output <file>` | Write extracted content to a file instead of the clipboard |
| `--stdout` | Write extracted content to standard output |
| `--recursive` | Process supported files in subdirectories |
| `--lang <hint>` | Select a language supported by the active built-in or optional OCR model packs |
| `--list`, `--inspect` | Show document units such as pages, slides, rows, or sections |
| `--ocr-status` | Verify that the bundled OCR engine is ready |
| `--completion <shell>` | Generate completion for Bash, Zsh, Fish, or PowerShell |
| `--version` | Print the installed Clip version |
| `--help` | Display CLI help |

### Available on main and in review

| Option | Purpose | Version |
|---|---|---|
| `--image <file>` | Run explicit layout-aware OCR on an image | v2.1 |
| `--pdf <file>` | Extract a PDF while preserving its logical layout | v2.1 |
| `--layout auto\|plain\|exact` | Choose paragraph-aware, simple, or spatial reconstruction | v2.1 |
| `--screen` | Select a screen region, OCR it offline, and copy the result | v2.2 |
| `--rich` | Copy safe formatted HTML and a plain-text fallback together | v2.3 |
| `--make-searchable <pdf>` | Preserve the PDF and add an invisible OCR text layer | v2.3 |
| `--watch` | Continuously OCR images copied to the clipboard | v2.4 |
| `--clipboard` | OCR the image currently on the clipboard once | v2.5 |
| `--auto` | Detect and process a clipboard image, local path, public HTTPS document, or text | v2.6 |
| `--enhance` | Run adaptive, multi-pass OCR for difficult, rotated, skewed, or low-contrast scans | v2.7 |
| `--index <directory>` | Build or incrementally update a private local document index | v2.8 |
| `--search <query>` | Search indexed documents with ranked snippets | v2.8 |
| `--schema invoice\|receipt\|form\|table` | Extract deterministic structured data with confidence metadata | v2.9 |
| `--tables` | Extract consistent tabular rows (alias for `--schema table`) | v2.9 |
| `--models` | List built-in and securely installed OCR model packs | v2.10 |
| `--model-install\|--model-use\|--model-remove` | Manage checksum-verified optional OCR packs | v2.10 |
| `--preset-save\|--preset-run\|--presets` | Save and apply reusable processing workflows | v2.11 |
| `--watch-folder <directory>` | Process new or changed documents into a private output directory | v2.11 |
| `--summarize` | Create an extractive offline summary with source-line citations | v3.0 |
| `--ask <question>` | Rank supporting passages and refuse answers without evidence | v3.0 |
| `--compare <file>` | Compare two documents locally and report similarity and distinct terms | v3.0 |
| `--sentences <count>` | Bound summary sentences or evidence results from 1 to 50 | v3.0 |
| `--sensitive` | Report sensitive values using masked previews and source lines | v3.1 |
| `--redact` | Replace selected sensitive values in extracted content | v3.1 |
| `--sensitive-types <list>` | Select card, email, IP, or phone detection | v3.1 |
| `--manifest <file>` | Write a private, verifiable SHA-256 extraction receipt | v3.2 |
| `--verify-manifest <file>` | Detect changed or missing manifest inputs and outputs | v3.2 |
| `--quality` | Score extraction health and explain likely OCR corruption | v3.3 |
| `--min-quality <score>` | Fail automation when quality is below a 0-100 threshold | v3.3 |
| Direct `https://…` input | Securely download and process a public document | v4.0 |
| `--stdin` | Read one bounded document or text stream from standard input | v4.0 |
| `--stdin-name <name>` | Supply the filename/type hint required by ZIP-based formats | v4.0 |
| `--jobs <count>` | Run 1-16 directory extraction workers while preserving output order | v4.0 |

Examples from merged capabilities and the open v4.0 release pull request:

```sh
clip --image receipt.png
clip --pdf --layout exact report.pdf
clip --screen
clip --screen --format markdown --stdout
clip --rich --pdf report.pdf
clip --make-searchable scanned.pdf
clip --make-searchable --output archive.pdf scanned.pdf
clip --watch
clip --watch --smart --rich
clip --clipboard
clip --clipboard --smart --stdout
clip --auto
clip --auto --smart --format jsonl --chunks 1200 --stdout
clip --enhance difficult-scan.png
clip --screen --enhance --layout exact
clip --index ./documents
clip --search "payment terms"
clip --search "quarterly revenue" --format json
clip --schema invoice --format json invoice.pdf
clip --tables --format csv statement.pdf
clip --models
clip --summarize --sentences 5 --stdout report.pdf
clip --ask "When is payment due?" --format json --stdout contract.pdf
clip --compare revised.pdf --format markdown --stdout original.pdf
clip --sensitive --format json --stdout customer-list.xlsx
clip --redact --sensitive-types email,phone --output safe.txt notes.pdf
clip --output report.md --manifest report.clip.json report.pdf
clip --verify-manifest report.clip.json
clip --quality --min-quality 80 --format json --stdout scan.pdf
clip --model-install ./trusted-devanagari-pack
clip --model-use devanagari
clip --lang hi --enhance scan.png
clip --preset-save research --smart --enhance --format markdown
clip --preset-run research report.pdf
clip --watch-folder ./inbox --output-dir ./processed
clip https://example.com/public-report.pdf --format markdown --stdout
cat scan.png | clip --stdin --stdin-name scan.png --enhance --stdout
clip --recursive --jobs 4 --quality --format json ./scans
```

`--make-searchable` defaults to `<name>.searchable.pdf`, skips pages that already contain native text, and never overwrites an existing output file.

## Output workflows

Clipboard output remains the default. Clip can also feed terminals, scripts, knowledge bases, and AI pipelines without intermediate tools.

```sh
# Human-readable Markdown
clip --format markdown --stdout report.pdf

# One JSON document envelope
clip --format json --output report.json report.pdf

# Stream-friendly AI/RAG chunks
clip --format jsonl --chunks 1200 --stdout handbook.pdf

# Deterministic directory corpus
clip --smart --recursive --output corpus.md ./documents
```

Tabular parser output is converted to Markdown tables automatically. Directory batches are sorted deterministically, ignore unsupported files, and stop at a 1,000-file safety limit.

## Supported formats

| Content | Extensions | Range unit |
|---|---|---|
| PDF | `.pdf` | Pages |
| Microsoft Word | `.docx` | Sections |
| Microsoft PowerPoint | `.ppt`, `.pptx` | Slides |
| Excel / OpenDocument Sheets | `.xlsx`, `.ods` | Rows |
| Text / Markdown | `.txt`, `.md` | Lines / blocks |
| CSV | `.csv` | Rows |
| OpenDocument Text / Rich Text | `.odt`, `.rtf` | Paragraphs |
| JSON | `.json` | Entries |
| XML / HTML | `.xml`, `.html`, `.htm` | Entries / blocks |
| YAML | `.yaml`, `.yml` | Values |
| Images | `.png`, `.jpg`, `.jpeg`, `.gif`, `.bmp`, `.tif`, `.tiff`, `.webp` | Offline OCR |

The bundled model recognizes printed Latin-script text. OCR quality varies with resolution, contrast, orientation, typography, and layout. Additional writing systems require future model packs and are not claimed by the current release.

## Platform support

| Platform | Release binary | Notes |
|---|---|---|
| Windows x64 | `clip_windows_amd64.exe` | Native clipboard; no helper utility |
| macOS Apple Silicon | `clip_darwin_arm64` | Native clipboard; Screen Recording permission for upcoming screen OCR |
| macOS Intel | `clip_darwin_amd64` | Native clipboard; Screen Recording permission for upcoming screen OCR |
| Linux x64 | `clip_linux_amd64` | Native X11 and Wayland clipboard support |
| Linux ARM64 | `clip_linux_arm64` | Native X11 and Wayland clipboard support |

For upcoming `clip --screen`, macOS may request Screen Recording permission, Wayland displays its standard desktop-portal dialog, and Windows/X11 show a temporary selection overlay. Clip stores the capture with private permissions and removes it immediately after OCR.

## Privacy and security

Clip is designed for local and potentially untrusted documents:

- No document content, screenshots, OCR text, or telemetry is uploaded.
- Installers and release artifacts use SHA-256 verification.
- Official binaries include GitHub build-provenance attestations.
- File size, decompressed archive size, XML depth, image dimensions, pixel count, and OCR duration are bounded.
- Searchable-PDF output uses private temporary files and refuses accidental overwrites.
- Rich clipboard rendering omits raw HTML from extracted documents.
- Dependency vulnerabilities are checked before release.

Verify an official release with the GitHub CLI:

```sh
gh attestation verify ./clip_linux_amd64 --repo upendra7470/clip
```

Please report vulnerabilities privately according to the [security policy](SECURITY.md).

## How the self-contained build works

The release workflow compiles the pinned [ocrs](https://github.com/robertknight/ocrs) engine for each platform and embeds it with checksum-verified recognition models. On first OCR use, Clip extracts those assets into a private user cache. PDF processing and clipboard communication are implemented in the application, so no external converter, OCR service, or clipboard program is needed.

## Shell and file-manager integration

Generate shell completion without installing another package:

```sh
clip --completion bash
clip --completion zsh
clip --completion fish
clip --completion powershell
```

Optional Windows Explorer, macOS Finder, and Linux file-manager templates are available in [`integrations/`](integrations/).

## Clipboard Watch OCR

Merged for v2.4, `clip --watch` turns the clipboard into an always-ready OCR inbox:

```sh
clip --watch
```

Copy a screenshot or image from any application. Clip recognizes it locally, replaces the image with usable text, and waits for the next image. Press `Ctrl+C` to stop.

- Repeated clipboard events are deduplicated.
- Password-manager content marked as sensitive is never OCRed.
- Each temporary image uses private permissions and is deleted immediately.
- Invalid images are reported without stopping the watcher.
- `--smart`, `--layout`, `--format`, `--rich`, and `--stdout` remain available.

For a one-shot workflow, upcoming v2.5 adds:

```sh
clip --clipboard
```

Copy an image first, run the command, and Clip recognizes the current clipboard image once before exiting. This is ideal for shell aliases, launchers, shortcuts, and automation that should not leave a watcher running. Sensitive content is refused before its bytes are read.

## Universal Clipboard Input

Merged for v2.6, one command chooses the pipeline for you:

```sh
clip --auto
```

Copy any supported input first:

- an image is recognized with the local OCR engine;
- a local file or directory path is sent through Clip's document pipeline;
- a public HTTPS document is downloaded privately, extracted locally, and deleted immediately;
- ordinary text can be converted to Markdown, JSON, JSONL, rich clipboard content, or AI-ready chunks.

All existing output controls compose with universal input:

```sh
clip --auto --smart --rich
clip --auto --format json --stdout
clip --auto --format jsonl --chunks 1200 --output context.jsonl
```

Sensitive clipboard items are rejected before their contents are read. Remote input is HTTPS-only, rejects credentials and non-public network addresses, validates every redirect, applies the global 50 MiB limit, and uses a private temporary directory.

## OCR Intelligence

Merged for v2.7, `--enhance` gives difficult scans an adaptive, multi-pass recognition pipeline:

```sh
clip --enhance faded-receipt.jpg
clip --pdf --enhance --layout exact archive.pdf
clip --screen --enhance --rich
clip --auto --enhance --format json --stdout
```

Clip produces contrast-normalized and automatically binarized candidates, handles light text on dark backgrounds, estimates and corrects small skew, tests all four orientations, and scores the OCR results for readable words rather than accepting the first pass. The strongest result continues through the selected layout and output renderer.

Enhancement works with image files, scanned PDFs, screen capture, one-shot clipboard OCR, clipboard watch, searchable-PDF creation, and universal input. Processing stays local and temporary candidates are deleted after each operation.

## Local Document Search

Merged for v2.8, Clip can turn a directory into a private, offline-searchable library:

```sh
clip --index ./documents
clip --search "payment terms"
```

Indexing recursively extracts every supported document and OCR image using the same hardened pipeline. Re-running the command reuses files whose size and modification time have not changed, extracts changed or new files, and removes deleted entries.

```sh
clip --index --smart --enhance ./research
clip --search "quarterly revenue" --limit 5
clip --search "invoice total" --format json
clip --search "risk assessment" --format jsonl --output results.jsonl
clip --search "contract" --library ./team-library.json
```

The default index lives in the operating system's user configuration directory with private permissions. Search requires every query term, boosts exact phrases, ranks repeated matches, and returns surrounding source text. Per-document and total-index limits prevent a document collection from exhausting memory or disk.

## Structured Data Extraction

Merged for v2.9, Clip turns common business documents into deterministic, machine-readable records:

```sh
clip --schema invoice --format json invoice.pdf
clip --schema receipt --format json receipt.jpg
clip --schema form --format jsonl application.pdf
clip --tables --format csv statement.pdf
```

Invoice extraction recognizes numbers, dates, purchase orders, subtotals, taxes, totals, and a vendor candidate. Receipt extraction identifies merchant, transaction metadata, totals, taxes, and payment method. Form extraction converts labeled lines into normalized fields without dropping duplicate labels. Table extraction keeps consistent rows and columns and rejects separator or malformed rows.

Each field includes its confidence and source line. JSON and JSONL preserve nested structure; CSV emits normalized field or cell records; text and Markdown remain human-readable. Structured extraction is deterministic and local—there is no generative model inventing missing values.

## OCR Model Packs

Merged for v2.10, Clip can add recognition assets without replacing the executable or weakening the bundled Latin model:

```sh
clip --models
clip --model-install ./trusted-devanagari-pack
clip --model-use devanagari
clip --lang hi --enhance scan.png
```

Each pack is a local directory containing a strict manifest, a detection model, and a recognition model. Installation rejects unknown manifest fields, unsafe names, path traversal, symlinks, empty or oversized assets, and SHA-256 mismatches. Validated files are copied into a private cache through an atomic staging directory.

`--lang <code>` selects a pack declaring that language. `--model-use <name>` chooses the pack used for automatic recognition, while `builtin-latin` always remains available and cannot be removed. Clip does not download community models silently; users explicitly obtain packs from a trusted publisher and install them locally.

## Workflow Automation

Merged for v2.11, frequently used pipelines can be named once and safely reused:

```sh
clip --preset-save research --smart --enhance --format markdown --stdout
clip --preset-run research report.pdf
clip --presets
clip --preset-delete research
```

Presets store only an allowlisted set of processing options. They cannot embed output paths, model-management commands, watchers, arbitrary flags, or shell commands.

Folder automation processes new and changed files into deterministic private outputs:

```sh
clip --watch-folder ./inbox --output-dir ./processed --format markdown
clip --watch-folder ./receipts --output-dir ./data --schema receipt --format json
clip --watch-folder ./incoming --output-dir ./processed --once
```

A private journal records source size and modification time after successful processing. Unchanged files are skipped across restarts; failed files remain eligible for retry; removed sources are cleared from the journal. The output directory must be outside the watched tree, preventing generated files from feeding back into the workflow.

## Private Document Intelligence

Merged for v3.0, Clip can turn one document or a local collection into cited, deterministic insight:

```sh
clip --summarize --sentences 5 --stdout report.pdf
clip --ask "When is payment due?" --format json --stdout contract.pdf
clip --compare revised.docx --format markdown --stdout original.docx
```

Summaries retain source and line citations. Questions return ranked supporting passages—not generated claims—and fail clearly when no evidence is present. Comparison reports shared and distinct terms plus a reproducible similarity score. Every mode runs locally without an API or model server and supports text, Markdown, JSON, JSONL, and CSV output.

## Roadmap

The next releases are intentionally kept as focused, independently reviewable pull requests:

| Version | Update | Pull request |
|---|---|---|
| v2.1 | Layout-aware image OCR and PDF extraction | [#17](https://github.com/upendra7470/clip/pull/17) |
| v2.2 | Instant offline screen-region OCR | [#18](https://github.com/upendra7470/clip/pull/18) |
| v2.3 | Rich clipboard copy and searchable-PDF export | [#19](https://github.com/upendra7470/clip/pull/19) |
| v2.4 | Continuous clipboard image OCR | [#20](https://github.com/upendra7470/clip/pull/20) |
| v2.5 | Instant one-shot clipboard OCR | [#21](https://github.com/upendra7470/clip/pull/21) |
| v2.6 | Universal, security-hardened clipboard input | [#22](https://github.com/upendra7470/clip/pull/22) |
| v2.7 | Adaptive multi-pass OCR intelligence | [#23](https://github.com/upendra7470/clip/pull/23) |
| v2.8 | Private local document indexing and search | [#24](https://github.com/upendra7470/clip/pull/24) |
| v2.9 | Deterministic invoices, receipts, forms, and tables | [#25](https://github.com/upendra7470/clip/pull/25) |
| v2.10 | Checksum-verified multilingual OCR model packs | [#26](https://github.com/upendra7470/clip/pull/26) |
| v2.11 | Safe presets and restartable folder automation | [#27](https://github.com/upendra7470/clip/pull/27) |
| v3.0 | Cited, private document intelligence | [#28](https://github.com/upendra7470/clip/pull/28) |
| v3.1 | Sensitive-data detection and local redaction | [#29](https://github.com/upendra7470/clip/pull/29) |
| v3.2 | Verifiable extraction manifests | [#30](https://github.com/upendra7470/clip/pull/30) |
| v3.3 | Explainable OCR quality reports and CI gates | [#31](https://github.com/upendra7470/clip/pull/31) |
| v4.0 | Universal stdin, HTTPS, and parallel pipelines | [#32](https://github.com/upendra7470/clip/pull/32) |

Versions through v3.3 are merged. See the versioned design documents in [`docs/`](docs/), including the [v4.0 universal-pipeline design](docs/V4.0.md), and the [changelog](CHANGELOG.md) for details.

## Build and contribute

Source builds require Go 1.26 or newer:

```sh
git clone https://github.com/upendra7470/clip.git
cd clip
go test ./...
go build -o clip ./cmd/clip
```

Source builds contain a placeholder OCR bundle. The release workflow compiles and embeds the native OCR engine and models, so use an official release when testing the zero-dependency OCR experience.

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) and the [Code of Conduct](CODE_OF_CONDUCT.md) before opening a pull request.

## License

Clip is available under the [MIT License](LICENSE). Bundled OCR components retain their upstream MIT and Apache-2.0 notices.
