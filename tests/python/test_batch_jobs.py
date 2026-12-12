import tempfile
import unittest
import json
from pathlib import Path
from threading import Event
from docx import Document
from clipocr.editor.batch import process, report


class BatchJobsTests(unittest.TestCase):
    def test_formats_and_cancel(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            source = root / 'x.txt'
            source.write_text('hello')
            out = root / 'out'
            out.mkdir()
            for kind in ('text', 'markdown', 'json', 'docx'):
                result = process([source], out, format=kind)
                self.assertIsNone(result[0][2])
                path = result[0][1]
                if kind == 'docx':
                    self.assertEqual(Document(path).paragraphs[0].text, 'hello')
                elif kind == 'json':
                    self.assertEqual(
                        json.loads(path.read_text())['documents'][0]['text'], 'hello'
                    )
            cancel = Event()
            cancel.set()
            results = process([source], out, cancel=cancel)
            self.assertEqual(report(results, 'text')['files'][0]['status'], 'cancelled')

    def test_cancel_after_extraction_does_not_write(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            p = root / 'x.txt'
            p.write_text('x')
            out = root / 'out'
            out.mkdir()
            cancel = Event()

            def extract(_):
                cancel.set()
                return ['x']

            self.assertEqual(
                process([p], out, extractor=extract, cancel=cancel)[0][2], 'Cancelled'
            )
            self.assertEqual(list(out.iterdir()), [])
