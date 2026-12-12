"""Add an invisible OCR layer to scans while retaining original PDF pages."""

import io
import os
import tempfile
from pathlib import Path

from pypdf import PdfReader, PdfWriter
from pypdfium2 import PdfDocument
from reportlab.pdfgen.canvas import Canvas

from .documents import validate_file
from .scan import positioned


def make_searchable(source, destination):
    source, destination = Path(source), Path(destination)
    if source.resolve() == destination.resolve():
        raise ValueError("choose a PDF output different from the input")
    validate_file(source)
    if destination.suffix.lower() != ".pdf":
        raise ValueError("searchable output must use the .pdf extension")
    descriptor, scratch = tempfile.mkstemp(prefix=".clip-", dir=destination.parent)
    try:
        with os.fdopen(descriptor, "wb") as stream, source.open("rb") as original:
            reader = PdfReader(original)
            if reader.is_encrypted and not reader.decrypt(""):
                raise ValueError("encrypted PDF requires a password")
            writer = PdfWriter(clone_from=reader)
            raster = PdfDocument(str(source))
            try:
                for index, target in enumerate(writer.pages):
                    if target.extract_text().strip():
                        continue
                    if target.rotation:
                        raise ValueError(
                            f"scan page {index + 1} is rotated in PDF metadata"
                        )
                    page = raster[index]
                    try:
                        width, height = page.get_size()
                        if width <= 0 or height <= 0:
                            raise ValueError("invalid PDF page dimensions")
                        bitmap = page.render(scale=min(2, 2400 / max(width, height)))
                        try:
                            image = bitmap.to_pil()
                            words = positioned(image)
                            pixels = image.size
                        finally:
                            bitmap.close()
                    finally:
                        page.close()
                    if not words:
                        continue
                    overlay = io.BytesIO()
                    canvas = Canvas(overlay, pagesize=(width, height))
                    for word in words:
                        left, top, _, bottom = word.box
                        font_size = max(1, (bottom - top) * height / pixels[1])
                        text = canvas.beginText(
                            left * width / pixels[0],
                            height - bottom * height / pixels[1],
                        )
                        text.setTextRenderMode(3)
                        text.setFont("Helvetica", font_size)
                        text.textOut(word.text)
                        canvas.drawText(text)
                    canvas.save()
                    overlay.seek(0)
                    target.merge_page(PdfReader(overlay).pages[0])
                writer.write(stream)
            finally:
                raster.close()
        os.replace(scratch, destination)
    finally:
        Path(scratch).unlink(missing_ok=True)
