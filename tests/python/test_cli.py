import csv
import json
from pathlib import Path
import shutil
import subprocess
import sys
from tempfile import TemporaryDirectory
import unittest
from unittest.mock import patch

from pypdf import PdfReader

from clipocr.remote import fetch
from clipocr.templates import fields_for
from clipocr.scan import Word


ROOT = Path(__file__).resolve().parents[2]
IMAGE = ROOT / ".github/fixtures/ocr-smoke.png"
SCAN = ROOT / "benchmarks/ocr/fixtures/two-column.pdf"


class ClipPythonTests(unittest.TestCase):
    def setUp(self):
        folder = TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.folder = Path(folder.name)

    def cli(self, *args, data=None, expected=0):
        result = subprocess.run(
            [sys.executable, "-m", "clipocr", *map(str, args)],
            input=data,
            text=True,
            encoding="utf-8",
            capture_output=True,
            cwd=self.folder,
            timeout=90,
        )
        self.assertEqual(result.returncode, expected, result.stderr)
        return result.stdout

    def document(self, name, text):
        path = self.folder / name
        path.write_text(text, encoding="utf-8")
        return path

    def test_range_and_stdin(self):
        source = self.document("lines.txt", "one\ntwo\nthree\n")
        self.assertEqual(self.cli("--stdout", source, "2-3"), "two\nthree\n")
        self.assertEqual(self.cli("--inspect", source), "Line 1\nLine 2\nLine 3\n")
        result = json.loads(
            self.cli("--stdin", "--stdout", "--format", "json", data="Café from input")
        )
        self.assertEqual(result["documents"][0]["text"], "Café from input")

    def test_powershell_completion_matches_available_flags(self):
        script = self.cli("--completion", "powershell")
        self.assertIn("-CommandName clip-python", script)
        self.assertIn("'--schema'", script)

    def test_image_ocr(self):
        self.assertEqual(
            self.cli("--image", "--stdout", IMAGE).strip(), "CLIP OCR WORKS"
        )

    def test_scanned_pdf_layout_and_text_layer(self):
        text = self.cli("--pdf", "--layout", "exact", "--stdout", SCAN)
        self.assertIn("light rain", text.casefold())
        self.assertRegex(text, r"\S {3,}\S")
        target = self.folder / "searchable.pdf"
        self.cli("--make-searchable", "--output", target, SCAN)
        with target.open("rb") as stream:
            self.assertIn(
                "light rain", PdfReader(stream).pages[0].extract_text().casefold()
            )

    def test_parallel_scanned_pdfs_keep_source_order(self):
        for name in ("b.pdf", "a.pdf"):
            shutil.copyfile(SCAN, self.folder / name)
        payload = self.cli("--jobs", "2", "--stdout", "--format", "jsonl", self.folder)
        docs = [json.loads(line) for line in payload.splitlines()]
        self.assertEqual([Path(doc["source"]).name for doc in docs], ["a.pdf", "b.pdf"])
        self.assertTrue(all("light rain" in doc["text"].casefold() for doc in docs))

    def test_structured_fields_and_tables(self):
        invoice = self.document(
            "invoice.txt",
            "Evergreen\nInvoice number: INV-48\nSubtotal: $3\nGrand total: $4\n",
        )
        data = json.loads(
            self.cli("--schema", "invoice", "--format", "json", "--stdout", invoice)
        )
        fields = {
            item["name"]: item["value"] for item in data["documents"][0]["fields"]
        }
        self.assertEqual(fields["invoice_number"], "INV-48")
        self.assertEqual(fields["total"], "$4")
        table = self.document("table.txt", "Name\tCount\nPear\t2\n")
        output = self.cli("--tables", "--format", "csv", "--stdout", table)
        self.assertEqual(list(csv.DictReader(output.splitlines()))[-1]["value"], "2")

    def test_redaction_and_manifest(self):
        source = self.document("source.txt", "Send the report to person@example.com.")
        output, manifest = self.folder / "result.txt", self.folder / "manifest.json"
        self.cli("--redact", "--output", output, "--manifest", manifest, source)
        self.assertNotIn("person@example.com", output.read_text(encoding="utf-8"))
        self.assertIn("verified", self.cli("--verify-manifest", manifest))
        output.write_text("modified", encoding="utf-8")
        self.cli("--verify-manifest", manifest, expected=1)

    def test_comparison_protects_both_inputs(self):
        primary = self.document("primary.txt", "primary")
        reference = self.document("reference.txt", "reference")
        self.cli("--compare", reference, "--output", reference, primary, expected=1)
        self.cli(
            "--compare",
            reference,
            "--manifest",
            reference,
            "--stdout",
            primary,
            expected=1,
        )
        self.assertEqual(reference.read_text(encoding="utf-8"), "reference")

    def test_local_search_and_incremental_index(self):
        source = self.document("library.txt", "a unique periwinkle label")
        database = self.folder / "library.sqlite3"
        self.assertIn("Updated 1", self.cli("--index", "--library", database, source))
        self.assertIn("Updated 0", self.cli("--index", "--library", database, source))
        self.assertIn(
            "periwinkle label",
            self.cli("--search", "periwinkle", "--library", database),
        )

    def test_remote_rejects_nonpublic_destinations(self):
        for address in ("127.0.0.1", "224.0.0.1", "::1"):
            with (
                self.subTest(address=address),
                patch(
                    "clipocr.remote.socket.getaddrinfo",
                    return_value=[(None, None, None, None, (address, 443))],
                ),
            ):
                with self.assertRaisesRegex(ValueError, "public addresses"):
                    fetch("https://example.test/file.pdf")

    def test_template_extracts_fields_and_boxes(self):
        samples = [
            Word("Invoice Number:", (0, 0, 120, 15), 0.98),
            Word("INV-48", (140, 0, 200, 15), 0.99),
        ]
        result = fields_for(
            samples, [{"name": "number", "label": "Invoice Number", "words": 1}]
        )
        self.assertEqual(result, [("INV-48", [(140, 0, 200, 15)], "")])


if __name__ == "__main__":
    unittest.main()
