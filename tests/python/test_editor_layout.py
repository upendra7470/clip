"""Opt-in desktop geometry check used by the bundle workflow."""

import os
import unittest


@unittest.skipUnless(os.environ.get('CLIP_EDITOR_GUI_TEST') == '1', 'requires display')
class LayoutTests(unittest.TestCase):
    def test_narrow_window_keeps_text_editor_visible(self):
        import tkinter as tk
        from clipocr.editor.window import Editor

        root = tk.Tk()
        editor = Editor(root)
        try:
            root.geometry('1000x650')
            editor.welcome.pack_forget()
            editor.workspace.pack(fill='both', expand=True)
            editor.panes.add(editor.edit_pane)
            root.update()
            self.assertGreater(editor.editor.winfo_width(), 200)
            self.assertLessEqual(
                editor.editor.winfo_rootx() + editor.editor.winfo_width(),
                root.winfo_rootx() + root.winfo_width(),
            )
        finally:
            editor.worker.shutdown(wait=False)
            root.destroy()
