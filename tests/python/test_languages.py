import unittest
from unittest.mock import patch

from PIL import Image
from clipocr.scan import Word, recognize


class LanguageTests(unittest.TestCase):
    @patch("clipocr.tesseract.words")
    def test_mixed_telugu(self, engine):
        engine.return_value = [Word("తెలుగు", (0, 0, 75, 12), .97),
                               Word("notes", (80, 0, 140, 12), .91)]
        image = Image.new("RGB", (145, 20))
        self.assertEqual(recognize(image, language="en+te"), "తెలుగు notes")
        self.assertEqual(engine.call_args.args[1], "eng+tel")
        with self.assertRaises(ValueError):
            recognize(image, language="../../custom")
