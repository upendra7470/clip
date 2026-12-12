import os
from pathlib import Path
import tempfile
import time
import unittest
from unittest.mock import patch

from docx import Document
from openpyxl import Workbook, load_workbook
from pypdf import PdfReader, PdfWriter
from pptx import Presentation
from pptx.util import Inches

from clipocr.editor import export
from clipocr.editor.session import Session

ROOT = Path(__file__).resolve().parents[2]
SCAN = ROOT / ".github" / "fixtures" / "ocr-smoke.png"


class EditorTests(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.folder = Path(folder.name)
        config = self.folder / "config"
        config.mkdir()
        configure = patch("clipocr.editor.session.config_dir", return_value=config)
        configure.start()
        self.addCleanup(configure.stop)

    def session(self, input_file):
        session = Session(input_file)
        self.addCleanup(session.close)
        return session

    def test_scan_exports_the_edited_text_without_original_ocr(self):
        session = self.session(SCAN)
        self.assertIn("CLIP OCR WORKS", session.scan_page(0)[1][0])
        session.update(0, 0, "Corrected café")

        corrected, word = self.folder / "corrected.pdf", self.folder / "corrected.docx"
        export.save(session, corrected, "pdf")
        export.save(session, word, "word")
        page = PdfReader(corrected).pages[0]
        self.assertEqual(page.extract_text().strip(), "Corrected café")
        self.assertEqual(len(page.images), 1)
        self.assertEqual(Document(word).paragraphs[0].text, "Corrected café")

    def test_pdf_order_is_restored_from_draft_and_applied_to_export(self):
        source = self.folder / "pages.pdf"
        writer = PdfWriter()
        for _ in range(3):
            writer.add_blank_page(100, 150)
        writer.write(source)
        session = self.session(source)
        session.order = [2, 0]
        session.update(2, 0, "Third page edited")
        session.update(0, 0, "First page edited")
        session.save_draft()

        reopened = self.session(source)
        self.assertTrue(reopened.recover())
        self.assertEqual(reopened.order, [2, 0])
        target = self.folder / "edited.pdf"
        export.save(reopened, target, "pdf")
        self.assertEqual(
            [page.extract_text().strip() for page in PdfReader(target).pages],
            ["Third page edited", "First page edited"],
        )

    def test_word_preserves_unchanged_formatting_and_images(self):
        source = self.folder / "styled.docx"
        document = Document()
        paragraph = document.add_paragraph()
        paragraph.add_run("Amount: ").bold = True
        paragraph.add_run("5").italic = True
        document.add_picture(str(SCAN), width=Inches(1))
        document.save(source)

        session = self.session(source)
        session.update(0, 0, "Amount: 10")
        copy = self.folder / "styled-copy.docx"
        export.save(session, copy, "native")
        saved = Document(copy)
        self.assertEqual(saved.paragraphs[0].text, "Amount: 10")
        self.assertTrue(saved.paragraphs[0].runs[0].bold)
        self.assertTrue(saved.paragraphs[0].runs[1].italic)
        self.assertEqual(len(saved.inline_shapes), 1)
        self.assertEqual(Document(source).paragraphs[0].text, "Amount: 5")

    def test_workbook_preserves_formula_and_recovers_new_cell(self):
        source = self.folder / "book.xlsx"
        workbook = Workbook()
        sheet = workbook.active
        sheet["A1"], sheet["A2"] = 2, "=A1*2"
        workbook.save(source)
        workbook.close()
        session = self.session(source)
        session.update(0, 0, "10")
        new = session.add_cell(0, "b3")
        session.update(0, new, "7")
        session.save_draft()

        reopened = self.session(source)
        self.assertTrue(reopened.recover())
        copy = self.folder / "book-copy.xlsx"
        export.save(reopened, copy, "native")
        report = load_workbook(copy)
        self.addCleanup(report.close)
        self.assertEqual(report.active["A1"].value, 10)
        self.assertEqual(report.active["A2"].value, "=A1*2")
        self.assertEqual(report.active["B3"].value, 7)

    def test_powerpoint_preserves_text_shape_and_bold_run(self):
        source = self.folder / "slide.pptx"
        presentation = Presentation()
        slide = presentation.slides.add_slide(presentation.slide_layouts[6])
        shape = slide.shapes.add_textbox(Inches(1), Inches(1), Inches(3), Inches(1))
        run = shape.text_frame.paragraphs[0].add_run()
        run.text = "Original"
        run.font.bold = True
        presentation.save(source)

        session = self.session(source)
        session.update(0, 0, "Corrected")
        copy = self.folder / "slide-copy.pptx"
        export.save(session, copy, "native")
        revised = Presentation(copy).slides[0].shapes[0]
        self.assertEqual(revised.text, "Corrected")
        self.assertTrue(revised.text_frame.paragraphs[0].runs[0].font.bold)
        self.assertEqual(revised.left, Inches(1))

    def test_saves_cannot_overwrite_or_use_a_changed_original(self):
        source = self.folder / "original.txt"
        source.write_bytes(b"Original\r\n")
        session = self.session(source)
        session.update(0, 0, "Revised\n")
        with self.assertRaisesRegex(ValueError, "different name"):
            export.save(session, source, "native")
        copies = self.folder / "copy.txt"
        export.save(session, copies, "native")
        self.assertEqual(copies.read_bytes(), b"Revised\r\n")
        source.write_bytes(b"Original was changed")
        with self.assertRaisesRegex(ValueError, "changed on disk"):
            export.save(session, copies, "native")
        self.assertEqual(copies.read_bytes(), b"Revised\r\n")

    @unittest.skipUnless(
        os.environ.get("CLIP_EDITOR_GUI_TEST"), "requires a graphical session"
    )
    def test_window_opens_scan_and_exports_via_save_dialog(self):
        from tkinterdnd2 import TkinterDnD

        from clipocr.editor.window import Editor

        root = TkinterDnD.Tk()
        editor = Editor(root)
        self.addCleanup(lambda: (editor.worker.shutdown(), root.destroy()))

        def wait():
            deadline = time.monotonic() + 30
            while editor.busy and time.monotonic() < deadline:
                root.update()
                time.sleep(0.015)
            root.update()
            self.assertFalse(editor.busy)

        editor.open_path(SCAN)
        wait()
        self.assertIn("CLIP OCR WORKS", editor.editor.get("1.0", "end-1c"))
        self.assertIsNotNone(editor.preview)
        editor.editor.delete("1.0", "end")
        editor.editor.insert("1.0", "Edited through the desktop")
        output = self.folder / "saved.pdf"
        with patch(
            "clipocr.editor.window.filedialog.asksaveasfilename",
            return_value=str(output),
        ):
            editor.save_primary()
            wait()
        self.assertIn(
            "Edited through the desktop", PdfReader(output).pages[0].extract_text()
        )
