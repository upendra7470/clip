# Desktop updates after v5.0

These branches are stacked in version order. They do not change the Go CLI's version or publish a release automatically.

## v5.0.1 — polish and release preparation

Separate text tools from the block title so controls no longer compete for the same row. Run desktop bundle checks on pull requests and all editor tests in the packaging workflow. Linux CI uses Xvfb for graphical tests; Windows and macOS run document/export tests and bundle smoke checks.

Release gate: test a real local model, inspect representative scans and the UI on supported platforms, and inspect generated bundles before publishing. No live cloud account or model is assumed available in CI.

## v5.1 — document chat

Ask AI now scans all retained pages/sections, including current corrections. The conversation remembers the last four turns in memory; Clear conversation forgets them. Source links navigate to the original page or text block. PDF sources include original page numbers. The model still receives up to eight retrieved excerpts, not the complete document; references are navigable locations, not proof of answer correctness. Removed pages are excluded.

## v5.2 — provider settings and streaming

Chat has saved non-secret provider settings, a connection test that sends only sample text, streamed responses, and Cancel request. Cloud document requests require a confirmation showing the destination. Set cloud credentials with CLIP_AI_KEY before launch; keys are not saved. Cancellation stops consuming the stream at its next read; an idle socket times out after 30 seconds. A provider may continue generating or charging after cancellation. Failed/partial answers are not added to conversation history.

## v5.3 — library browser

Library → Browse library lists indexed documents, character counts, and missing-source status. Filter by filename/path and format; double-click to open. Refresh re-extracts changed sources and removes missing entries. A failed refresh preserves the prior index entry and reports the failure. Remove selected deletes index data only; source files are untouched. The index still contains plaintext extracted content.

## v5.4 — batch jobs

Batch now offers text, Markdown, JSON, and Word outputs with per-file results, Cancel, Retry failed, and Save report. Cancel is cooperative: an in-progress OCR call finishes before cancellation is observed, and the cancelled file is not written. Retry keeps the selected format/destination and attempts only failed or cancelled items. Existing outputs are never replaced. Reports include source paths and errors and should be treated as local document metadata.

## v5.5 — visual table editor

Table opens a cell grid with a selector for separate contiguous tables in the current block. Double-click cells to correct values; source-line numbers remain fixed. Export selected CSV or all tables to a multi-sheet Excel workbook/JSON with source references. Corrections apply to exports, not the document text. Table detection remains based on separators and can require manual review.

## v5.6 — permanent PDF region redaction

Open a PDF, choose Export → Redact PDF regions, draw rectangles, and review each page. Export creates a new image-only PDF of retained pages. Region pixels (plus a two-pixel margin) are overwritten before embedding the images. No original PDF streams, text layer, attachments, forms, links, or source metadata are copied. This deliberately sacrifices searchability, vectors, and interactive features to avoid leaving hidden original content under black overlays. Raster resolution is capped at 2,800 pixels on the longest edge; small text may lose detail. Unselected visible content remains and must be reviewed. The original file is protected. Redaction selections are held in memory and are not drafts.
