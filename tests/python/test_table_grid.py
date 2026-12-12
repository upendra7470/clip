import json
import tempfile
import unittest
from pathlib import Path
from openpyxl import load_workbook
from clipocr.editor.tables import detect_all, save_tables


class TableGridTests(unittest.TestCase):
    def test_separate_tables_preserve_lines_and_corrections(self):
        found = detect_all('Name\tCount\nTea\t2\n\nNotes\nItem\tCost\nCoffee\t5')
        self.assertEqual(len(found), 2)
        self.assertEqual(found[1]['source_lines'], [5, 6])
        found[1]['rows'][1][1] = '6'
        with tempfile.TemporaryDirectory() as tmp:
            target = Path(tmp) / 'tables.json'
            save_tables(found, target, 'invoice page 3')
            data = json.loads(target.read_text())
            self.assertEqual(data['tables'][1]['rows'][1][1], '6')
            target = Path(tmp) / 'tables.xlsx'
            save_tables(found, target, 'invoice page 3')
            book = load_workbook(target)
            self.assertEqual(book['Table 2']['A3'].value, 6)
            self.assertEqual(book['Table 2']['C3'].value, '6')
            book.close()

    def test_markdown_separator_is_not_a_data_row(self):
        found = detect_all('| A | B |\n|---|---|\n|one|two|')
        self.assertEqual(found[0]['source_lines'], [1, 3])
