import json
from pathlib import Path
import tempfile
import unittest

from clipocr import ai, library, structured


class DocumentTools(unittest.TestCase):
    def test_script_marks_and_quoted_phrases(self):
        self.assertEqual(library.keywords("తెలుగు"), {"తెలుగు"})
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            notes = root / "notes.txt"
            notes.write_text("భాష తెలుగు\nతెలుగు భాష", encoding="utf-8")
            db = root / "index.db"
            library.index_files([notes], lambda path: path.read_text(encoding="utf-8"), db)
            result = library.search('"తెలుగు భాష"', db, 10)
            self.assertEqual(len(result), 1)
            self.assertTrue(result[0][0].endswith(":2"))

    def test_exam_labels(self):
        lines = "Subject Code: EC201\nSubject: Circuits\nMax. Marks: 70"
        result = json.loads(structured.render("exam", [("paper", lines)], "json"))
        fields = result["documents"][0]["fields"]
        self.assertEqual([f["value"] for f in fields], ["EC201", "Circuits", "70"])
        self.assertEqual(fields[2]["source_line"], 3)

    def test_citation_ids(self):
        sources = [{"id": "S1"}]
        self.assertFalse(ai.citation_warning("Valid [S1]", sources))
        self.assertIn("S9", ai.citation_warning("Check [S9]", sources))
        self.assertTrue(ai.citation_warning("Missing", sources))
