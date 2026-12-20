import os
import unittest
from unittest.mock import patch

from clipocr import ai, remote


class OfflineTests(unittest.TestCase):
    @patch.dict(os.environ, {"CLIP_OFFLINE": "1"})
    def test_block_before_resolving(self):
        with patch("socket.getaddrinfo") as lookup:
            with self.assertRaisesRegex(ValueError, "Offline"):
                remote.fetch("https://example.org/a.txt")
            with self.assertRaisesRegex(ValueError, "Offline"):
                ai.ask([], "hello", provider="ollama", model="local", url="")
            lookup.assert_not_called()
