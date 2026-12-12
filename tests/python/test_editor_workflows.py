"""Interactive-widget smoke checks, enabled by desktop bundle CI."""

import os
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch


@unittest.skipUnless(os.environ.get('CLIP_EDITOR_GUI_TEST') == '1', 'requires display')
class WorkflowWindowsTests(unittest.TestCase):
    def test_dialogs_create_and_close(self):
        import tkinter as tk
        from pypdf import PdfWriter
        from clipocr.editor.window import Editor
        from clipocr.editor.session import Session
        from clipocr.editor.chat import ChatWindow
        from clipocr.editor.batch_window import BatchWindow
        from clipocr.editor.table_grid import TableWindow
        from clipocr.editor.library_browser import LibraryWindow
        from clipocr.editor.redaction_window import RedactionWindow

        with tempfile.TemporaryDirectory() as tmp:
            folder = Path(tmp)
            text = folder / 'text.txt'
            text.write_text('A\tB\none\ttwo', encoding='utf-8')
            root = tk.Tk()
            editor = Editor(root)
            session = Session(text)
            editor.session = session
            editor.section = editor.block = 0
            editor.active = True
            editor.editor.insert('1.0', text.read_text())

            def job(work, done, *_):
                done(work())

            try:
                with (
                    patch.object(editor, 'run_job', side_effect=job),
                    patch('clipocr.library.config_dir', return_value=folder),
                ):
                    for factory in [
                        lambda: ChatWindow(editor),
                        lambda: BatchWindow(editor, [text]),
                        lambda: TableWindow(editor),
                        lambda: LibraryWindow(editor),
                    ]:
                        window = factory()
                        root.update()
                        window.window.destroy()
                    pdf = folder / 'scan.pdf'
                    writer = PdfWriter()
                    writer.add_blank_page(100, 100)
                    with pdf.open('wb') as stream:
                        writer.write(stream)
                    scan = Session(pdf)
                    editor.session = scan
                    try:
                        window = RedactionWindow(editor)
                        root.update()
                        self.assertIsNotNone(window.preview)
                        window.window.destroy()
                    finally:
                        scan.close()
            finally:
                session.close()
                editor.worker.shutdown(wait=False)
                root.destroy()
