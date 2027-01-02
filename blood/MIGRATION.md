# Clip → Blood migration (experimental)

**Status: incomplete, Linux compiler-checked and built in GitHub Actions, not feature-parity verified.** This directory is not part of Clip's production build, and the `clip` / `clip-ocr` commands remain provided by Go/Python. Do not ship `clip-blood` in releases or replace install scripts based on this work.

## Baseline architecture (main branch, January 2027)

The production CLI entry is `cmd/clip/main.go`. `cmd/clip/root.go` routes subcommands/flags into extraction, review, automation, search, converter and update paths. `internal/parser` parses positional ranges; `parsers/` handles multiple file types; `internal/clipboard` writes plain/rich text and reads/watches images using `golang.design/x/clipboard`. The primary application and tests are in Go, not Python. Python lives under `python/clipocr/`, editor modules and `packaging/` for OCR, conversion, preview/AI and release tools.

The current main branch includes more than 300 tracked files: PDF, Office, spreadsheet, presentation, image/OCR, plaintext and structured-format extraction; screen capture, background clipboard OCR, batch/stream/stdin/URL input; local search/index, redaction, templates and structured extraction; conversion to Word, a desktop editor, updates and rollback, integrity manifests, language models and platform installers. All of these need separate parity checks.

## Verified upstream Blood capabilities

Source: https://github.com/anomalyco/blood/tree/dev (README, skill and `pkg/pdf/README.md`).
Blood is native compiled but **pre-alpha** with no pre-1.0 compatibility promise. `pdf` is an official pure-Blood package and supports parsing, page enumeration, raw text extraction and page splitting/merging. Its extractor is **not** equivalent to Clip's Go PDF/OCR pipeline: no OCR, ToUnicode/CJK, form XObject text, general embedded-font decoding, encrypted PDFs, render/rasterization or streamed PDF processing. The API used in `main.blood` is documented in `pkg/pdf/{parse,pages,text}.blood`. Clipboard integration has **not** been implemented: native OS clipboard bindings must be separately researched, implemented and tested per platform, including rich HTML, Wayland and sensitive content.

Blood compiler support per upstream README: macOS 15+ Apple Silicon; Linux x86-64 and arm64; experimental Windows 10/11 x86-64. Unsupported older macOS versions and Intel macOS must not be advertised as native targets without cross-compile/testing evidence.

## Scope of this spike

`clip-blood --stdout file.pdf 5-15` exercises Blood's PDF reader and text extraction, including 1-based page selection. It is deliberately separate from the production `clip file.pdf 5-15` command. The open-ended `-5` range is transformed into Blood PDF's `1-5`; other formats use the upstream PDF parser. Error output and text formatting are *not* claimed to match Go.

**Validation:** GitHub Actions installed Blood 0.0.30 on Linux and completed `blood check`, one unit test, `blood lint`, `blood build`, and a `--help` smoke run on commit `0b06adc`. A second range test, native PDF smoke fixture and artifact upload were added afterwards and must be checked on their new CI run. The local execution environment has no Blood compiler or direct network access to release artifacts; baseline Go/Python parity tests have not been run. The job is experimental and non-blocking, so inspect the individual job conclusion and logs, not only the overall workflow result.

## Local validation (requires Blood 0.0.30)

```sh
cd blood
blood pkg search pdf
blood pkg info pdf
blood pkg lock
blood check
blood test
blood lint
blood build clip_blood.main -o clip-blood
./clip-blood --help
./clip-blood --stdout ../sample.pdf 5-15
```

Run each published Go command and the experimental Blood command against the same non-scanned PDF fixture; compare stdout, stderr and exit status. Also test invalid ranges, missing files, Unicode and encrypted/scanned PDFs. Do not assume their output is identical.

## Migration gates before shipping

1. Get the pinned Blood toolchain, compile, lint and run Blood tests on all advertised platforms.
2. Port full CLI parsing and reproduce the production help/exit codes and filename/range handling.
3. Implement native clipboard write/read/watch with macOS, X11/Wayland and Windows tests; preserve sensitive-content safeguards.
4. Close the PDF gap (complex fonts, OCR and layout), using real native libraries/verified FFI only.
5. Port remaining parsers, Office conversion, editor, OCR engines/models, search/index, update/rollback, remote URLs, stream/batch and security policies.
6. Build hermetic differential tests using existing Go and Python fixtures and explicit snapshots for stdout/stderr, files and clipboard.
7. Measure latency, peak memory and binary size versus released Clip builds; retain MIT license and provenance checks.
8. Only after passing all gates, change installer/release configuration and consider retiring the old implementation.

The `main` branch and all Go/Python files on this branch remain intact.
