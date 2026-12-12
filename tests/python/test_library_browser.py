import os
from pathlib import Path
import tempfile
import unittest
from clipocr import library


class LibraryBrowserTests(unittest.TestCase):
    def test_refresh_filters_and_removal_preserve_sources(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            a, b, db = root / 'a.txt', root / 'b.md', root / 'index.sqlite3'
            a.write_text('before')
            b.write_text('gone')
            extract = lambda p: p.read_text()
            library.index_files([a, b], extract, db)
            self.assertEqual(len(library.list_documents(db, suffix='.txt')), 1)
            a.write_text('after changed')
            b.unlink()
            report = library.refresh_documents(extract, db)
            self.assertEqual((report['updated'], report['removed']), (1, 1))
            self.assertIn('after', library.search('after', db, 10)[0][1])
            library.remove_documents([str(a.resolve())], db)
            self.assertTrue(a.exists())
            self.assertEqual(library.list_documents(db), [])

    def test_failed_refresh_keeps_old_content(self):
        with tempfile.TemporaryDirectory() as tmp:
            path, db = Path(tmp) / 'x.txt', Path(tmp) / 'i.db'
            path.write_text('original')
            library.index_files([path], lambda p: p.read_text(), db)
            path.write_text('different content')

            def fail(_):
                raise ValueError('cannot parse')

            report = library.refresh_documents(fail, db)
            self.assertEqual(len(report['errors']), 1)
            self.assertIn('original', library.search('original', db, 10)[0][1])

    def test_remove_accepts_relative_path(self):
        with tempfile.TemporaryDirectory(dir=Path.cwd()) as tmp:
            path, db = Path(tmp) / 'relative.txt', Path(tmp) / 'index.db'
            path.write_text('indexed')
            library.index_files([path], Path.read_text, db)
            library.remove_documents([os.path.relpath(path)], db)
            self.assertEqual(library.list_documents(db), [])
            self.assertTrue(path.exists())
