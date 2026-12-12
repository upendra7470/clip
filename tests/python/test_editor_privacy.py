import unittest
from unittest.mock import Mock, patch
from clipocr.editor.window import Editor
from clipocr.reports import sensitive


class PrivacyTests(unittest.TestCase):
    def test_masking_retains_other_text(self):
        text = 'Email alice@example.com and call later.'
        result = sensitive([('doc', text)], 'all', redact=True)[0][1]
        self.assertEqual(result, 'Email [REDACTED:email] and call later.')

    def test_no_preview_when_editor_inactive_or_busy(self):
        editor = Mock()
        editor.active = False
        editor.busy = False
        with patch('clipocr.editor.window.tk.Toplevel') as dialog:
            Editor.mask_preview(editor)
            dialog.assert_not_called()
        editor.active = True
        editor.busy = True
        with patch('clipocr.editor.window.tk.Toplevel') as dialog:
            Editor.mask_preview(editor)
            dialog.assert_not_called()
