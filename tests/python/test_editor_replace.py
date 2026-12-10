"""Tests for the editor's current-block replacement workflow without a display."""
import unittest
from unittest.mock import Mock, call, patch

from clipocr.editor.window import Editor


class ReplaceTests(unittest.TestCase):
    def setUp(self):
        self.editor = Mock()
        self.editor.active = True
        self.editor.busy = False
        self.editor.editor.get.return_value = "Total: 100\ntotal: 100"

    def replace(self, answers):
        with patch("clipocr.editor.window.simpledialog.askstring", side_effect=answers):
            return Editor.replace_all(self.editor)

    def test_replace_all_is_literal_and_case_sensitive_and_undoable(self):
        self.assertEqual(self.replace(["Total", "Amount"]), "break")
        self.editor.editor.insert.assert_called_once_with("1.0", "Amount: 100\ntotal: 100")
        self.assertEqual(self.editor.editor.edit_separator.call_count, 2)
        self.editor.queue_draft.assert_called_once()

    def test_empty_replacement_deletes_all_matches(self):
        self.replace(["100", ""])
        self.editor.editor.insert.assert_called_once_with("1.0", "Total: \ntotal: ")
        self.editor.status_message.assert_called_with("Replaced 2 matches in current text")

    def test_cancel_or_no_matches_leaves_text_alone(self):
        for answers in (["100", None], ["missing", "x"], ["",]):
            with self.subTest(answers=answers):
                self.editor.reset_mock()
                self.replace(answers)
                self.editor.editor.delete.assert_not_called()
                self.editor.queue_draft.assert_not_called()

    def test_unavailable_editor_does_not_prompt(self):
        self.editor.busy = True
        with patch("clipocr.editor.window.simpledialog.askstring") as prompt:
            Editor.replace_all(self.editor)
            prompt.assert_not_called()


if __name__ == "__main__":
    unittest.main()
