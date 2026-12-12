"""OCR retry selection protects baseline text while allowing recovery."""

import unittest
from unittest.mock import patch

from PIL import Image
from clipocr.scan import Word, recognize, select_candidate


def words(text, confidence):
    return [Word(text, (0, 0, 10, 10), confidence)] if text else []


class CandidateSelectionTests(unittest.TestCase):
    def test_rejects_confident_retry_that_loses_most_text(self):
        baseline = words("abcdefghij", 0.5)
        truncated = words("abcd", 1.0)
        self.assertIs(select_candidate([baseline, truncated]), baseline)

    def test_keeps_better_retry_with_sufficient_coverage(self):
        baseline = words("abcdefghij", 0.5)
        retry = words("abcdef", 1.0)
        self.assertIs(select_candidate([baseline, retry]), retry)

    def test_empty_baseline_allows_rotated_recovery(self):
        retry = words("recovered", 0.8)
        self.assertIs(select_candidate([[], retry]), retry)

    def test_recognize_uses_selection_across_retries(self):
        baseline = words("abcdefghij", 0.5)
        truncated = words("abcd", 1.0)
        with patch(
            "clipocr.scan.positioned", side_effect=[baseline, truncated, [], [], []]
        ):
            self.assertEqual(recognize(Image.new("RGB", (20, 20))), "abcdefghij")


if __name__ == "__main__":
    unittest.main()
