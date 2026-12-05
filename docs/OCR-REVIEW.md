# Review OCR results

Run Clip on one local image or scanned PDF. The report opens in your default browser.

```sh
clip --review receipt.png
clip --review scan.pdf
```

The report opens at the first page Clip flagged. Use **Next flagged** to move to the next one, or select any page from the page menu. The scan is on the left and the editable text is on the right. Use **Zoom scan** to check small print. Edits stay in the open report tab until you export them.

- **Export text** downloads the corrected text for all pages.
- **Markdown** adds page headings and preserves the text spacing.
- **CSV** writes the page, source line, and editable columns on each row. Use **Insert column break** to add a tab between cells. OCR gaps of two or more spaces also split columns. Formula-like values are exported as spreadsheet text.

To save a report for later, give Clip an unused HTML path. Add `--no-open` on machines without a desktop browser.

```sh
clip --review --no-open --output receipt-review.html receipt.png
```

Preview images and OCR text are embedded in the report. The page loads no external resources and requires no server. If you omit `--output`, Clip writes the report in a private temporary directory and prints its path. The HTML contains your document content. Delete it when you no longer need it.

PDF previews display embedded scan images and may omit PDF overlays or annotations. Text-only PDFs can be processed with the normal `clip --pdf` command. Review mode supports up to 50 PDF pages, 100 embedded scans, and 25 megapixels per preview image.
