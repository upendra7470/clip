import tempfile
import unittest
from pathlib import Path
from unittest.mock import Mock
from clipocr.editor.chat import snapshot
from clipocr.editor.session import Session
from clipocr.ai import passages


class ChatTests(unittest.TestCase):
    def test_snapshot_uses_edits_and_page_locations(self):
        session = Mock(spec=Session)
        session.order = [2, 0]
        session.scan = True
        session.scan_cache = {0: True, 2: True}
        session.suffix = '.pdf'
        session.path = Mock()
        session.path.name = 'report.pdf'
        session.sections = [
            Mock(title=f'Page {i + 1}', blocks=[None]) for i in range(3)
        ]
        session.text.side_effect = ['corrected payment Friday', 'cover']
        result = snapshot(session)
        self.assertEqual([item[0]['page'] for item in result], [3, 1])
        picked = passages(result, 'payment')
        self.assertEqual(picked[0]['section'], 2)
        self.assertEqual(picked[0]['page'], 3)
        self.assertIn('corrected', picked[0]['text'])

    def test_late_matching_page_is_retrieved(self):
        docs = [
            ({'source': 'x', 'page': i}, 'irrelevant' if i < 99 else 'deadline Friday')
            for i in range(100)
        ]
        self.assertEqual(passages(docs, 'deadline')[0]['page'], 99)
