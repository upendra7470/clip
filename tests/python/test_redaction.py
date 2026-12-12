import io
import tempfile
import unittest
from pathlib import Path
from PIL import Image
from pypdf import PdfReader, PdfWriter
from reportlab.pdfgen.canvas import Canvas
from clipocr.editor.session import Session
from clipocr.editor import redaction


class RedactionTests(unittest.TestCase):
    def test_export_removes_original_objects_and_overwrites_pixels(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            raw = root / 'raw.pdf'
            source = root / 'source.pdf'
            output = root / 'redacted.pdf'
            canvas = Canvas(str(raw), pagesize=(200, 200))
            canvas.setFillColorRGB(1, 0, 0)
            canvas.rect(50, 50, 100, 100, fill=1, stroke=0)
            canvas.setFillColorRGB(0, 0, 0)
            canvas.drawString(60, 100, 'PRIVATE_TOKEN')
            canvas.showPage()
            canvas.save()
            writer = PdfWriter(clone_from=raw)
            writer.add_metadata({'/Title': 'PRIVATE_METADATA'})
            writer.add_attachment('private.txt', b'PRIVATE_ATTACHMENT')
            with source.open('wb') as stream:
                writer.write(stream)
            writer.close()
            session = Session(source)
            try:
                redaction.save(session, {0: [(0.2, 0.2, 0.8, 0.8)]}, output)
            finally:
                session.close()
            reader = PdfReader(output)
            self.assertEqual(reader.pages[0].extract_text(), '')
            self.assertEqual(list(reader.attachments), [])
            self.assertNotIn('PRIVATE_METADATA', str(reader.metadata))
            self.assertNotIn('/Annots', reader.pages[0])
            image = reader.pages[0].images[0].image.convert('RGB')
            self.assertEqual(
                image.getpixel((image.width // 2, image.height // 2)), (0, 0, 0)
            )
            self.assertEqual(image.getpixel((5, 5)), (255, 255, 255))
            self.assertIn('PRIVATE_TOKEN', PdfReader(source).pages[0].extract_text())

    def test_invalid_regions_and_source_overwrite_rejected(self):
        for rect in [(-0.1, 0, 1, 1), (0, 0, float('nan'), 1), (1, 1, 0, 0)]:
            with self.assertRaises(ValueError):
                redaction.paint(Image.new('RGB', (10, 10)), [rect])
        with tempfile.TemporaryDirectory() as tmp:
            source = Path(tmp) / 'x.pdf'
            writer = PdfWriter()
            writer.add_blank_page(100, 100)
            with source.open('wb') as stream:
                writer.write(stream)
            session = Session(source)
            try:
                with self.assertRaises(ValueError):
                    redaction.save(session, {0: [(0, 0, 1, 1)]}, source)
                with self.assertRaises(ValueError):
                    redaction.save(session, {1: [(0, 0, 1, 1)]}, Path(tmp) / 'copy.pdf')
            finally:
                session.close()
