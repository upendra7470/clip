import tempfile
import unittest
from pathlib import Path
from openpyxl import load_workbook
from clipocr.editor import tables


class TableTests(unittest.TestCase):
    def test_detect_and_review_csv(self):
        rows = tables.detect('Item\tPrice\nTea\t20')
        self.assertEqual(rows, [['Item', 'Price'], ['Tea', '20']])
        self.assertEqual(tables.parse_csv(tables.to_csv(rows)), rows)

    def test_exports_protect_spreadsheet_formulas(self):
        with tempfile.TemporaryDirectory() as tmp:
            for ext in ('csv', 'xlsx'):
                target = Path(tmp) / ('table.' + ext)
                tables.save([['=1+1', 'safe']], target)
                if ext == 'csv':
                    self.assertIn("'=1+1", target.read_text())
                else:
                    book = load_workbook(target)
                    self.assertEqual(book.active['A1'].value, "'=1+1")
                    book.close()

    def test_invalid_csv_is_rejected(self):
        with self.assertRaises(ValueError):
            tables.parse_csv('')
