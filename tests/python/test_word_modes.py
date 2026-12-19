import json
from pathlib import Path
import tempfile
import unittest

from docx import Document
from PIL import Image
from reportlab.pdfgen.canvas import Canvas

from clipocr.convert import convert, main


class WordModes(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)
        self.pdf = self.root / "lesson.pdf"
        image = self.root / "figure.png"
        Image.new("RGB", (80, 40), "green").save(image)
        canvas = Canvas(str(self.pdf))
        for page in range(3):
            canvas.drawString(36, 785, "School")
            canvas.setFont("Helvetica-Bold", 18)
            canvas.drawString(36, 720, f"Lesson {page}")
            canvas.setFont("Helvetica", 11)
            canvas.drawString(36, 690, "x + 4 = 7")
            canvas.drawString(36, 660, "Find the value of x.")
            canvas.drawImage(str(image), 36, 560)
            canvas.drawString(36, 25, "Exercises")
            canvas.showPage()
        canvas.save()

    def test_balanced(self):
        main([str(self.pdf), "to", "docx", "--report"])
        doc = Document(self.pdf.with_suffix(".docx"))
        self.assertEqual(doc.sections[0].header.paragraphs[0].text, "School")
        self.assertEqual(doc.sections[0].footer.paragraphs[0].text, "Exercises")
        self.assertEqual(len(doc.inline_shapes), 3)
        self.assertIn("m:oMath", doc._element.xml)
        stats = json.loads((self.root / "lesson.docx.report.json").read_text())
        self.assertEqual(stats["headings"], 3)
        self.assertEqual(stats["equations"], 3)
        self.assertEqual(stats["pages"], 3)

    def test_visual_and_fast(self):
        for mode, figures in [("fast", 0), ("layout", 3)]:
            target = self.root / f"{mode}.docx"
            convert(self.pdf, target, mode=mode)
            self.assertEqual(len(Document(target).inline_shapes), figures)

    def test_existing_report_blocks_both_outputs(self):
        target = self.root / "lesson.docx"
        report = self.root / "lesson.docx.report.json"
        report.write_text("original")
        with self.assertRaises(ValueError):
            convert(self.pdf, target, report=True)
        self.assertFalse(target.exists())
        self.assertEqual(report.read_text(), "original")
