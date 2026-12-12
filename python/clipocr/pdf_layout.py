"""Conservative reading-order hints for text from PDF layout extraction."""

import re
from itertools import groupby

_GUTTER = re.compile(r"(?<=\S) {4,}(?=\S)")


def column_blocks(lines):
    """Return aligned prose runs that can be read down the left, then right."""
    candidates = []
    for number, line in enumerate(lines, 1):
        gaps = list(_GUTTER.finditer(line.rstrip()))
        if len(gaps) != 1:
            continue
        gap = gaps[0]
        left, right = line[: gap.start()].strip(), line[gap.end() :].strip()
        if len(left.split()) < 3 or len(right.split()) < 3:
            continue
        candidates.append((number, gap.end(), left, right))
    blocks = {}
    for _, run in groupby(enumerate(candidates), key=lambda item: item[1][0] - item[0]):
        rows = [row for _, row in run]
        if (
            len(rows) < 3
            or max(row[1] for row in rows) - min(row[1] for row in rows) > 2
        ):
            continue
        blocks[rows[0][0]] = (
            rows[-1][0],
            [row[2] for row in rows],
            [row[3] for row in rows],
        )
    return blocks
