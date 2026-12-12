import csv
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch
from PIL import Image
from docx import Document
from openpyxl import Workbook, load_workbook
from pypdf import PdfReader
from pptx import Presentation
from reportlab.pdfgen.canvas import Canvas
from clipocr.convert import convert, TARGETS


class ConversionTests(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name)

    def source(self, name, text):
        path = self.root / name
        path.write_text(text, encoding='utf-8')
        return path

    def pdf(self, name='exam.pdf', pages=1):
        path = self.root / name
        canvas = Canvas(str(path))
        for i in range(pages):
            canvas.drawString(50, 750, f'JNTUH question {i + 1}')
            canvas.showPage()
        canvas.save()
        return path

    def test_pdf_to_word_and_word_to_pdf(self):
        source = self.pdf(pages=2)
        word = self.root / 'exam.docx'
        self.assertEqual(convert(source, word), [word])
        self.assertIn(
            'JNTUH question 2', '\n'.join(p.text for p in Document(word).paragraphs)
        )
        target = self.root / 'reflow.pdf'
        convert(word, target)
        self.assertIn(
            'JNTUH question 1',
            ''.join(p.extract_text() for p in PdfReader(target).pages),
        )

    def test_text_to_every_target(self):
        source = self.source('original.txt', 'Hello Clip\nSecond line')
        for ext in sorted(TARGETS):
            with self.subTest(ext=ext):
                target = self.root / ('converted' + ext)
                result = convert(source, target)
                self.assertTrue(result[0].stat().st_size > 0)
                if ext == '.docx':
                    self.assertEqual(Document(target).paragraphs[0].text, 'Hello Clip')
                if ext == '.xlsx':
                    book = load_workbook(target)
                    self.assertEqual(book.active['A1'].value, 'Hello Clip')
                    book.close()
                if ext == '.pptx':
                    self.assertGreater(len(Presentation(target).slides), 0)
                if ext in {
                    '.png',
                    '.jpg',
                    '.jpeg',
                    '.webp',
                    '.gif',
                    '.bmp',
                    '.tif',
                    '.tiff',
                }:
                    with Image.open(target) as image:
                        image.verify()

    def test_csv_workbook_round_trip_and_formula_strings(self):
        source = self.root / 'rows.csv'
        source.write_bytes(b'name,value\n"line, one","hello\r\nworld"\nformula,=1+1\n')
        workbook = self.root / 'rows.xlsx'
        convert(source, workbook)
        book = load_workbook(workbook)
        self.assertEqual(book.active['B2'].value, 'hello\r\nworld')
        self.assertEqual(book.active['B3'].data_type, 's')
        book.close()
        target = self.root / 'back.csv'
        convert(workbook, target)
        with target.open(newline='') as stream:
            rows = list(csv.reader(stream))
        self.assertEqual(rows[1], ['line, one', 'hello\r\nworld'])
        self.assertEqual(rows[2][1], "'=1+1")

    def test_multiple_sheets_and_pdf_pages_numbered(self):
        source = self.pdf(pages=2)
        result = convert(source, self.root / 'pages.png')
        self.assertEqual([p.name for p in result], ['pages-001.png', 'pages-002.png'])
        book = Workbook()
        book.active.append(['a'])
        book.create_sheet('Second').append(['b'])
        source = self.root / 'sheets.xlsx'
        book.save(source)
        book.close()
        result = convert(source, self.root / 'sheets.csv')
        self.assertEqual([p.name for p in result], ['sheets-001.csv', 'sheets-002.csv'])

    def test_json_yaml_preserves_structure(self):
        source = self.source('data.json', '{"name":"Sai","values":[1,true,null]}')
        yaml = self.root / 'data.yaml'
        convert(source, yaml)
        target = self.root / 'back.json'
        convert(yaml, target)
        self.assertEqual(json.loads(source.read_text()), json.loads(target.read_text()))

    def test_image_to_pdf_no_ocr_and_pdf_to_image(self):
        source = self.root / 'photo.png'
        Image.new('RGBA', (40, 60), (255, 0, 0, 255)).save(source)
        with patch(
            'clipocr.documents.extract', side_effect=AssertionError('should not OCR')
        ):
            target = self.root / 'photo.pdf'
            convert(source, target)
        self.assertEqual(len(PdfReader(target).pages[0].images), 1)
        self.assertEqual(
            convert(target, self.root / 'rendered.jpg'), [self.root / 'rendered.jpg']
        )

    def test_source_and_existing_outputs_protected(self):
        source = self.source('input.txt', 'keep me')
        with self.assertRaises(ValueError):
            convert(source, source)
        target = self.source('out.docx', 'existing')
        with self.assertRaises(ValueError):
            convert(source, target)
        self.assertEqual(target.read_text(), 'existing')
        with self.assertRaises(ValueError):
            convert(source, self.root / 'out.exe')
        self.assertEqual(source.read_text(), 'keep me')

    def test_multi_output_collision_leaves_no_partial_results(self):
        source = self.pdf(pages=2)
        self.source('out-002.png', 'keep')
        with self.assertRaises(ValueError):
            convert(source, self.root / 'out.png')
        self.assertFalse((self.root / 'out-001.png').exists())
        self.assertEqual((self.root / 'out-002.png').read_text(), 'keep')

    def test_cli_exact_syntax_with_spaces(self):
        source = self.source('my notes.txt', 'hello')
        target = self.root / 'my notes.docx'
        result = subprocess.run(
            [
                sys.executable,
                '-m',
                'clipocr',
                '--convert',
                str(source),
                'to',
                str(target),
            ],
            capture_output=True,
            text=True,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn('Saved:', result.stdout)
        self.assertEqual(Document(target).paragraphs[0].text, 'hello')

    def test_unrepresentable_pdf_text_fails_without_output(self):
        source = self.source('telugu.txt', 'తెలుగు')
        with self.assertRaises(ValueError):
            convert(source, self.root / 'bad.pdf')
        self.assertFalse((self.root / 'bad.pdf').exists())
        convert(source, self.root / 'good.docx')

    def test_ocr_image_to_word(self):
        source = Path(__file__).resolve().parents[2] / '.github/fixtures/ocr-smoke.png'
        target = self.root / 'ocr.docx'
        convert(source, target)
        self.assertIn(
            'CLIP OCR WORKS', '\n'.join(p.text for p in Document(target).paragraphs)
        )
