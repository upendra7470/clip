# Review OCR results

Run Clip on one local image or scanned PDF. The report opens in your default browser.

```sh
clip --review receipt.png
clip --review scan.pdf
```

The report opens at the first page Clip flagged. Use **Next flagged** to move to the next one, or select any page from the page menu. The scan is on the left and the editable text is on the right. Use **Zoom scan** to check small print. Keep the report open while editing, or save a session to resume later.

- **Export text** downloads the corrected text for all pages.
- **Markdown** adds page headings and preserves the text spacing.
- **CSV** writes the page, source line, and editable columns on each row. Use **Insert column break** to add a tab between cells. OCR gaps of two or more spaces also split columns. Formula-like values are exported as spreadsheet text.

To save a report for later, give Clip an unused HTML path. Add `--no-open` on machines without a desktop browser.

```sh
clip --review --no-open --output receipt-review.html receipt.png
```

Preview images and OCR text are embedded in the report. The page loads no external resources and requires no server. If you omit `--output`, Clip writes the report in a private temporary directory and prints its path. The HTML contains your document content. Delete it when you no longer need it.

PDF previews display embedded scan images and may omit PDF overlays or annotations. Text-only PDFs can be processed with the normal `clip --pdf` command. Review mode supports up to 50 PDF pages, 100 embedded scans, and 25 megapixels per preview image.

## Review a folder

```sh
clip --review --batch --output receipts-review.html ./receipts
```

Clip loads up to 30 supported files from the top level of the folder in filename order, with at most 100 pages per report. If Clip skips a document, the report lists it. Use **Mark reviewed** to remove a page from the flagged queue. **CSV** includes the source filename, page, and row. **Text files (ZIP)** saves one corrected text file per document.

Use **Save session** before closing the report. To continue, open the same HTML report and use **Resume session** to select its saved JSON file. The file includes corrected text, template field values, and review progress. Keep it with the local report. Both files may contain private document contents.

## Reuse an extraction template

Open **Extraction template** and add the fields you want, such as `Invoice number`, `Date`, and `Total`. Enter each field’s printed label, or select the label in the OCR editor and click **Use selected text**. Set **Value words** to the number of words the label is followed by on the same line. An optional **Match printed text** value, such as the supplier name, limits matches to documents containing that phrase.

Click **Apply template**. Clip flags missing or repeated labels and shows where each extracted value came from when you click **Show on scan**. Review flagged pages and correct the values before downloading **Export fields CSV**. Fields named `Subtotal`, `Tax`, and `Total` trigger a subtotal-plus-tax check for amounts such as `1,234.56`. Each exported row identifies its source and page.

Use **Save template** to keep the labels and field definitions. **Load template** opens that JSON file in another report. Templates use positioned OCR from the original scan, require the value to appear after its label on the same line, and work best on documents with a consistent layout.
