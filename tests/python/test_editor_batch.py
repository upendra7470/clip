import tempfile
import unittest
from pathlib import Path
from clipocr.editor.batch import collect, process


class BatchTests(unittest.TestCase):
    def test_batch_continues_after_failure_and_never_overwrites(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            a, b = root / 'a.txt', root / 'b.txt'
            a.write_text('alpha')
            b.write_text('beta')
            out = root / 'out'
            out.mkdir()
            progress = []

            def extract(path):
                if path == b.resolve():
                    raise ValueError('bad document')
                return [path.read_text()]

            result = process([a, b], out, lambda *item: progress.append(item), extract)
            self.assertEqual(result[0][1].read_text(), 'alpha')
            self.assertIn('bad document', result[1][2])
            self.assertEqual(len(progress), 2)
            original = result[0][1]
            original.write_text('keep')
            second = process([a], out, extractor=extract)
            self.assertIsNone(second[0][1])
            self.assertEqual(original.read_text(), 'keep')

    def test_recursive_collection_deduplicates(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            (root / 'a.txt').write_text('x')
            self.assertEqual(
                collect([root, root / 'a.txt']), [(root / 'a.txt').resolve()]
            )
