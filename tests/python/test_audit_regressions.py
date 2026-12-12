import tempfile
import threading
import unittest
from pathlib import Path
from unittest.mock import Mock, patch

from clipocr import documents, remote
from clipocr.convert import convert


class AuditRegressionTests(unittest.TestCase):
    def test_pdf_text_budget_stops_before_reading_next_page(self):
        first = Mock()
        first.extract_text.return_value = "éé"
        second = Mock()
        pdf = Mock(is_encrypted=False, pages=[first, second])
        with tempfile.TemporaryDirectory() as folder:
            source = Path(folder) / "input.pdf"
            source.touch()
            with patch("pypdf.PdfReader", return_value=pdf):
                with self.assertRaisesRegex(ValueError, "text exceeds"):
                    documents.extract(source, max_text=3)
        second.extract_text.assert_not_called()

    def test_structured_conversions_fail_without_publishing(self):
        for suffix, content, target, error in (
            ("json", '{"a":1,"a":2}', "output.yaml", "Duplicate structured key"),
            ("yaml", "a: 1\na: 2\n", "output.json", "Duplicate structured key"),
            ("yaml", "date: 2026-12-11\n", "output.json", "type date"),
            ("yaml", "1: value\n", "output.json", "keys must be strings"),
        ):
            with self.subTest(content=content), tempfile.TemporaryDirectory() as folder:
                source = Path(folder) / f"input.{suffix}"
                source.write_text(content, encoding="utf-8")
                output = Path(folder) / target
                with self.assertRaisesRegex(ValueError, error):
                    convert(source, output)
                self.assertFalse(output.exists())

    def test_dns_obeys_total_deadline(self):
        release = threading.Event()

        def slow_lookup(*args, **kwargs):
            release.wait(2)
            return []

        try:
            with patch.object(remote, "TOTAL_TIMEOUT", 0.05):
                with patch.object(
                    remote.socket, "getaddrinfo", side_effect=slow_lookup
                ):
                    with self.assertRaisesRegex(TimeoutError, "DNS lookup"):
                        remote.fetch("https://example.com")
        finally:
            release.set()
