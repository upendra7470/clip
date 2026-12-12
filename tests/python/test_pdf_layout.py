import unittest

from docx import Document

from clipocr.convert import _write_pdf_page_to_word


class PDFWordLayoutTests(unittest.TestCase):
    def test_columns_are_emitted_in_reading_order(self):
        word = Document()
        page = "\n".join(
            left.ljust(35) + right
            for left, right in [
                ("The first column starts", "The second column starts"),
                ("Then it continues here", "And its next line follows"),
                ("The first column ends", "This second column ends"),
            ]
        )
        with self.assertWarnsRegex(UserWarning, "PDF page 4"):
            _write_pdf_page_to_word(word, page, 4)
        first, second = [p.text for p in word.paragraphs]
        self.assertIn("The first column ends", first)
        self.assertTrue(second.startswith("The second column starts"))

    def test_numeric_tables_stay_editable(self):
        word = Document()
        _write_pdf_page_to_word(word, "Item     Count\nPens     12\nBooks    5", 1)
        self.assertEqual(word.tables[0].cell(2, 1).text, "5")
