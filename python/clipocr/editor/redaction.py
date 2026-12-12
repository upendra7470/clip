"""Flatten selected regions into fresh page images; copy no original PDF objects."""

import math
import os
from pathlib import Path
import tempfile
from PIL import ImageDraw


def validate(rectangles):
    if len(rectangles) > 1000:
        raise ValueError('Select at most 1,000 regions per page.')
    result = []
    for rect in rectangles:
        if len(rect) != 4 or any(
            not isinstance(v, (int, float)) or not math.isfinite(v) for v in rect
        ):
            raise ValueError('Invalid redaction rectangle.')
        x0, y0, x1, y1 = rect
        if not (0 <= x0 < x1 <= 1 and 0 <= y0 < y1 <= 1):
            raise ValueError('Redaction rectangles must be within the page.')
        result.append(tuple(rect))
    return result


def paint(image, rectangles):
    """Overwrite pixels, including a two-pixel margin for antialiased edges."""
    image = image.convert('RGB').copy()
    draw = ImageDraw.Draw(image)
    for x0, y0, x1, y1 in validate(rectangles):
        draw.rectangle(
            (
                max(0, math.floor(x0 * image.width) - 2),
                max(0, math.floor(y0 * image.height) - 2),
                min(image.width, math.ceil(x1 * image.width) + 2),
                min(image.height, math.ceil(y1 * image.height) + 2),
            ),
            fill='black',
        )
    return image


def save(session, regions, destination):
    if session.suffix != '.pdf':
        raise ValueError('Permanent region redaction currently requires a PDF.')
    target = session.checked_destination(destination)
    if target.suffix.lower() != '.pdf':
        raise ValueError('Choose a PDF output file.')
    if not regions or not any(regions.values()):
        raise ValueError('Select at least one redaction region.')
    if any(type(index) is not int or index not in session.order for index in regions):
        raise ValueError('A selected region refers to an excluded page.')
    regions = {index: validate(items) for index, items in regions.items()}
    session.assert_original(content=True)
    from reportlab.pdfgen.canvas import Canvas
    from reportlab.lib.utils import ImageReader

    descriptor, temporary = tempfile.mkstemp(
        prefix='.clip-redacted-', suffix='.pdf', dir=target.parent
    )
    os.close(descriptor)
    try:
        canvas = Canvas(temporary, pageCompression=1)
        canvas.setTitle('Redacted document')
        canvas.setAuthor('')
        canvas.setSubject('')
        for index in session.order:
            image, (width, height) = session.scan_image(index, edge=2800)
            image = paint(image, regions.get(index, []))
            canvas.setPageSize((width, height))
            canvas.drawImage(ImageReader(image), 0, 0, width=width, height=height)
            canvas.showPage()
        canvas.save()
        session.assert_original(content=True)
        # New file only: no incremental PDF update or original objects survive.
        os.replace(temporary, target)
    finally:
        Path(temporary).unlink(missing_ok=True)
