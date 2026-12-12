import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock, patch
from clipocr.editor.window import Editor
from clipocr.library import index_files, input_files, search


class LibraryTests(unittest.TestCase):
    def test_index_and_search_recursively(self):
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            source = root / 'docs'
            source.mkdir()
            (source / 'one.txt').write_text('payment due tomorrow')
            index = root / 'index.db'
            paths = input_files(source, recursive=True)
            self.assertEqual(index_files(paths, lambda p: p.read_text(), index), 1)
            self.assertIn('payment due', search('payment', index, 10)[0][1])
            self.assertEqual(index_files(paths, lambda p: p.read_text(), index), 0)

    def test_search_runs_in_worker(self):
        editor = Mock()
        with patch(
            'clipocr.editor.window.simpledialog.askstring', return_value='invoice'
        ):
            Editor.library_search(editor)
        function, callback, _ = editor.run_job.call_args.args
        with patch(
            'clipocr.editor.window.search', return_value=[('x:1', 'invoice')]
        ) as search_mock:
            self.assertEqual(function(), [('x:1', 'invoice')])
            search_mock.assert_called_once_with('invoice', None, 100)
        self.assertEqual(callback, editor.library_results)
