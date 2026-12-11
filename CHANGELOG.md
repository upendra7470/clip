# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [4.3.1] - 2026-12-11

- Released local document, spreadsheet, and image conversion through `clip --convert`.
- Updated Go and the networking dependencies to pass the release security scan.

The v4.3.0 tag was created, but its release build was blocked by the security scan. The first published release in this series is [v4.3.1](https://github.com/upendra7470/clip/releases/tag/v4.3.1).

## [4.2.0] - 2026-12-06

### Added

- Apply saved OCR templates from the terminal. Export accepted records and source coordinates as CSV, and send exceptions to an offline review report.
- Review a folder of scans, save and restore local sessions, and export a batch CSV or a ZIP of corrected text files.
- Reuse local extraction templates with source highlights, missing-field warnings, and subtotal-plus-tax checks.

- Review OCR beside source scans, edit results, and export corrected text, Markdown, or CSV with `clip --review`.

## [4.1.0] - 2026-12-05

### Added

- Retry low-quality image and scanned-page OCR with enhanced preprocessing and report pages that still need review.
- Add a repeatable OCR benchmark for text accuracy, reading order, table alignment, and runtime.

### Security

- Verify signed release checksums from the Clip release workflow before installing an update.

## [4.0.0] - 2026-12-04

### Added

- Check for GitHub releases with `clip update` or opt into background updates with `clip update --enable`. Use `clip update --status` to see the installed version and the outcome of the last update check.

- Bounded stdin document ingestion with automatic text, PDF, RTF, and image detection plus explicit ZIP-format filename hints
- Direct public HTTPS document extraction through the existing redirect, DNS, network-range, size, and content-type protections
- Ordered parallel directory extraction with `--jobs 1-16`
- Deterministic extraction-quality reports with explainable text-health metrics and per-document warnings
- CI-friendly `--min-quality` gates with bounded 0-100 scores and non-zero failure behavior
- Private extraction manifests containing SHA-256 input/output hashes, normalized options, sizes, timestamps, and tool version
- Offline manifest verification that detects changed or missing inputs and file outputs
- Sensitive-data reports with masked previews, source lines, type filters, and no raw-value disclosure
- Local redaction for validated payment-card numbers, email addresses, IPv4 addresses, and phone numbers
- Private document intelligence with cited offline summaries, evidence-ranked questions, and document comparison
- Text, Markdown, JSON, JSONL, and CSV renderers for intelligence results, including source-line citations
- Bounded, deterministic analysis that refuses unsupported questions instead of generating an answer
- Allowlisted reusable workflow presets with save, list, run, and delete commands
- Restart-safe folder automation with private journals, changed-file detection, stale-entry cleanup, failure retry, and graceful shutdown
- Deterministic private automation outputs plus `--once` and bounded scan-interval controls
- Secure optional OCR model packs with strict manifests, SHA-256 asset verification, private atomic installation, activation, listing, and removal
- Runtime language-to-model routing for file, PDF, screen, clipboard, watch, searchable-PDF, and universal OCR workflows
- An immutable `builtin-latin` pack that remains available as the zero-install default and recovery path
- Deterministic invoice, receipt, form, and table extraction with `--schema` and `--tables`
- Field-level confidence and source-line metadata plus lossless duplicate form-key handling
- CSV output for structured fields, table cells, ordinary documents, and AI-ready chunks
- Private local document indexing with incremental reuse, stale-entry removal, and bounded extracted text
- Ranked offline search with phrase boosting, source snippets, result limits, and text, Markdown, JSON, or JSONL output
- Custom local search libraries through `--library`, alongside a private operating-system default index
- Adaptive multi-pass OCR with `--enhance` across files, PDFs, screen capture, clipboard workflows, and universal input
- Automatic contrast normalization, Otsu binarization, dark-background inversion, small-angle deskewing, and four-way orientation testing
- Readability-based OCR candidate scoring that chooses the strongest recognition pass within the existing OCR timeout
- Universal clipboard routing with `clip --auto` for images, local paths, public HTTPS documents, and text
- Secure remote-document extraction with redirect validation, public-network enforcement, bounded downloads, and private cleanup
- Full structured output, chunking, rich copy, stdout, and file-output support for universal clipboard input
- One-shot clipboard image OCR with `clip --clipboard`
- Instant clipboard OCR support for smart/layout processing, rich copy, structured formats, and stdout
- Continuous clipboard image OCR with `clip --watch`
- Clipboard watch support for smart/layout OCR, rich copy, structured formats, and stdout
- Sensitive-clipboard protection and duplicate image suppression in watch mode
- Rich clipboard output with `--rich`, including safe HTML, plain-text fallback, and Windows CF_HTML compatibility
- Searchable scanned-PDF export with `--make-searchable` and optional `--output`
- Page-aware OCR layering that skips PDF pages which already contain native searchable text
- Instant offline screen-region OCR with `clip --screen`
- Native selection through macOS Screen Capture, the Wayland desktop portal, Windows Forms, and a compiled-in X11 selector
- Screen OCR support for Markdown, JSON, JSONL, chunks, stdout, and file output
- Explicit `clip --image` and `clip --pdf` workflows with automatic type validation
- `--layout auto|plain|exact` output modes for spatial text reconstruction
- Coordinate-aware OCR using the bundled engine's word geometry
- Page-by-page native text and OCR extraction for mixed digital/scanned PDFs
- Clip 2.0 smart workflow with `--smart` OCR cleanup and Markdown output
- Structured `text`, `markdown`, `json`, and `jsonl` rendering
- Unicode-safe `--chunks` output for AI and RAG pipelines
- Deterministic directory processing with optional recursion and safety limits
- Bash, Zsh, Fish, and PowerShell completion generation
- Optional Windows Explorer, macOS Finder, and Linux file-manager integration templates
- Automatic Markdown table rendering for tabular parser output
- Latin-script OCR language hints and automatic recognition
- Self-contained offline OCR for PNG, JPEG, GIF, BMP, TIFF, and WebP images
- Automatic scanned-PDF OCR fallback with pure-Go image extraction
- `--ocr-status` option
- One-command installers for Windows, macOS, and Linux
- Native X11, Wayland, macOS, and Windows clipboard integration without helper programs
- Image dimension, pixel-count, and OCR timeout safety limits
- SHA-256-verifying installers and signed GitHub build-provenance attestations
- Dependabot configuration and a vulnerability gate for releases

### Improved

- Difficult scans can opt into multiple preprocessing strategies without external image tools or cloud services
- Clipboard watch isolates each image in a private temporary file, removes it immediately, and continues after malformed images
- PDF processing now uses a stateless embedded configuration and never needs to create external pdfcpu settings
- Searchable-PDF output uses private temporary files, atomic publication, and refuses accidental overwrites
- Private screen captures are stored with restricted permissions and deleted immediately after OCR
- PDF extraction now uses fragment coordinates, widths, and font sizes to preserve words, lines, paragraphs, and columns
- OCR output retains detected lines, paragraph spacing, and table-sized gaps instead of flattening text
- PPTX range extraction inflates only requested slides and uses numeric slide ordering
- TXT, CSV, and XLSX range extraction streams requested content
- PDF text assembly uses amortized linear string building
- Linux clipboard handling retries X11 when Wayland copying fails
- Release inputs and GitHub Actions are pinned to immutable revisions
- OCR cache files are verified by content hash and private permissions

### Fixed

- Explicit directory paths now reach the batch pipeline instead of being rejected by single-file resolution
- Markdown beginning with `[` is no longer misclassified as JSON
- HTML beginning with `<` is no longer misclassified as XML
- `--list` and `--inspect` return a failure status when inspection fails
- `--list` and `--inspect` enforce the global input-size limit before parsing
- XML depth and token limits are enforced by every hardened decoder
- ZIP archive size accounting rejects per-entry excess and integer overflow
- Vulnerable Go, Excelize, x/net, and x/crypto versions are upgraded

## [1.0] - 2026-08-22

### Added

- Text extraction and clipboard copying for 13 formats: PDF, DOCX, PPT, PPTX, ODT, RTF, TXT, Markdown, CSV, XLSX, ODS, JSON, XML, HTML, YAML
- Range extraction with per-format units (pages, slides, rows, sections, values) including open-ended ranges (`2-`, `-10`)
- Smart file resolution that searches common locations for bare filenames
- `--help`, `--version` flags
- Safety hardening: bounded reads, zip-bomb protection, XML token limits, RTF nesting-depth limits
- Cross-platform CI (Linux, macOS, Windows)

### Fixed

- Release binaries report their real version (`clip --version`) via build-time ldflags injection instead of a hardcoded constant
