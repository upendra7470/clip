from pathlib import Path
from tempfile import TemporaryDirectory
from threading import Event
import unittest

from reportlab.pdfgen.canvas import Canvas

from clipocr.editor.batch import convert_files, report


class EditorBatchConversionTests(unittest.TestCase):
    def test_report_contains_every_output_and_cancelled_files_can_be_retried(self):
        with TemporaryDirectory() as directory:
            source = Path(directory) / "pages.pdf"
            canvas = Canvas(str(source))
            for number in range(2):
                canvas.drawString(30, 700, f"Page {number + 1}")
                canvas.showPage()
            canvas.save()
            output = source.parent / "out"
            output.mkdir()
            cancel = Event()
            cancel.set()
            stopped = convert_files([source], output, ".png", cancel=cancel)
            self.assertEqual(report(stopped, ".png")["files"][0]["status"], "cancelled")
            cancel.clear()
            results = convert_files([source], output, ".png", cancel=cancel)
            paths = [
                Path(path) for path in report(results, ".png")["files"][0]["outputs"]
            ]
            self.assertEqual(len(paths), 2)
            self.assertTrue(all(path.is_file() for path in paths))
            collision = convert_files([source], output, ".png")
            self.assertEqual(report(collision, ".png")["files"][0]["status"], "failed")
