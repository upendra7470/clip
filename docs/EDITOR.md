# Clip Editor

Clip Editor opens and saves documents in a desktop window. Scan recognition and editing run locally. The original file stays intact when you save an edited copy.

## Open the desktop app

Download and extract the bundle for your computer from the [Clip Editor preview release](https://github.com/upendra7470/clip/releases/tag/editor-v0.2.0). Open **Clip Editor.exe** on Windows, **Clip Editor.app** on macOS, or **Clip Editor** on Linux. Keep the extracted files together. The bundle includes Python and the OCR engine. Builds are unsigned previews.

If you installed [Clip with Python](PYTHON.md), the same desktop app is available through the `clip-editor` launcher. On Linux, that installation needs Python with Tk; the standalone desktop bundle includes the Tk runtime.

## Edit and save a document

1. Choose **Open file**, or drop a file onto the welcome screen.
2. Select a page, slide, sheet, or text block in the sidebar. For scans, the original image sits beside the editable text. The uncertainty menu highlights low-confidence OCR results on the page.
3. Make your changes. Clip keeps a local draft associated with that version of the source file. If you reopen the file, Clip offers to restore the draft.
4. Use **Save copy** to save an edited native-format file, or **Export** to choose an export format.

Use **Text tools → Find** to locate text in the selected block. **Text tools → Replace** changes all case-sensitive, literal matches in that block; leave the replacement empty to delete them. Use Undo to reverse a replacement. On Windows and Linux, Ctrl+Shift+H opens Replace; on macOS, use Command+Shift+H.

Press F3 to find the next match in the current block; the search wraps back to the beginning. Use **A+** and **A−** to change the editor text size, or use Ctrl (Command on macOS) with +, −, or 0 to enlarge, reduce, or reset it. Text size affects the editor view, not the exported document.

| File | Editing and output |
|---|---|
| PDF and images | Correct text page by page. Reorder or exclude PDF pages. Save a searchable PDF, or export editable Word or plain text. |
| DOCX | Edit supported body paragraphs and text inside tables. Save a DOCX copy. |
| XLSX | Edit scalar cells and formulas. Use **Go to cell** to edit a blank cell. Save an XLSX copy. |
| PPTX | Edit existing text boxes and table text by slide. Save a PPTX copy. |
| UTF-8 TXT, Markdown, CSV | Edit the source text and save it in the same format. |
| Other Clip extraction formats | Edit the extracted text and export it to Word or plain text. |

A searchable PDF export renders every selected page as an image and adds an invisible layer with your corrected text. The searchable text positions are approximate. The visible content stays visible, including any text you remove from the searchable layer. PDF forms, annotations as interactive objects, links, and underlying vectors are outside this export format.

Office editing is limited to the supported text and cell operations. Layout editing, spreadsheet formula recalculation, and fidelity for advanced Office features are outside this version. Save an edited copy and review it in your Office app before using it as your primary document.

## Preview masked text

Choose **Mask text** to review the selected block with detected email addresses, supported phone numbers, IPv4 addresses, and valid card numbers replaced by labels. Edit the preview and save a separate TXT file. Detection is pattern-based and can miss private information; inspect the entire exported file before sharing. This does not redact visible text in a scan or PDF, and it does not change the original file.
## Review extracted tables

Use **Text tools → Table** to detect separate tables in the current block and open an editable cell grid. Select a table, double-click a cell to correct it, and export selected CSV or all tables with row references to JSON/Excel. Source lines refer to the extracted block. Detection is heuristic: inspect the rows before use. Spreadsheet formula-like cells are escaped.

## Local document library

Choose **Library → Index folder** to index supported files recursively on your computer. Choose **Library → Search library** to find matching text and double-click a result to open its source document. The index stores extracted text locally and can contain sensitive information. Indexing a folder again updates changed files; use **Browse library → Refresh** to remove entries for deleted files and update changed documents. Search currently returns up to 100 matching lines.

## Batch extraction

Select **Batch**, choose multiple files or drop files/folders, then choose the output directory and format (text, Markdown, JSON, Word). Start the job, cancel between extraction and writing, retry failures, or save a JSON report. Existing outputs are never overwritten. Cancellation waits for any in-progress extraction to finish.

## Ask a document

Choose **Text tools → Ask AI** to ask across all retained document pages and current corrections. Provider settings choose local Ollama or a compatible HTTPS cloud endpoint, model, and a sample-only connection test. Cloud keys come from CLIP_AI_KEY; document requests require confirmation. Responses stream, can be cancelled, and retain four conversation turns in memory. Source links navigate to the corresponding original page or block. Retrieval is limited to eight excerpts per request; verify AI answers against the sources.

## Permanent PDF redaction

Choose **Export → Redact PDF regions**. Draw rectangles over visible content, review every affected page, and export a separate PDF. The result contains freshly rendered page images with selected pixels overwritten and no original PDF text layer, attachments, forms, links, or source metadata. It loses searchability and vector quality. Unselected visible text remains: review the result before sharing. This is separate from **Text tools → Mask text**, which only masks extracted text.

See [version details and limitations](V5-ROADMAP.md).

### Preview an export

Drop a supported document into Clip Editor and open **Export → Preview and choose format**. The preview shows the current text block, including edits. Select an edited native copy, searchable PDF when viewing a scan, Word, or plain text. The exported copy includes all retained sections.

### Scan workflow

Use **Scan workflow** to open a scan, review the OCR text, redact PDF regions if needed, and export a searchable PDF or Word document. After saving redactions, open the redacted copy when prompted. Clip reads that copy from its new page images. Review the recognized text and visible pages before sharing a searchable export.

### Batch conversion

Open **Batch** or drop several files. Choose a **Convert to** format and an output folder. The editor updates each file's result as it finishes. Retry failed files in the same folder and format, or save a JSON report listing every output, including numbered pages. Cancellation stops before the next conversion. Saved files remain in place.
