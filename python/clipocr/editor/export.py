"""Write editor exports atomically while keeping the source file intact."""

import io
from importlib.resources import files
from pathlib import Path

from ..reports import write_output


def _text_rows(session, index):
    if session.scan and index not in session.scan_cache:
        session.scan_page(index)
    section = session.sections[index]
    for number, block in enumerate(section.blocks):
        text = session.text(index, number)
        yield f"{block.title}\t{text}" if session.suffix == ".xlsx" else text


def _word(session, target):
    from docx import Document

    document = Document()
    for number, index in enumerate(session.order):
        if session.scan and number:
            document.add_page_break()
        elif len(session.order) > 1 and not session.scan:
            document.add_heading(session.sections[index].title, 1)
        for text in _text_rows(session, index):
            for line in text.split("\n"):
                document.add_paragraph(line)
    stream = io.BytesIO()
    document.save(stream)
    write_output(target, stream.getbuffer())


def _searchable_pdf(session, target):
    from reportlab.lib.utils import ImageReader
    from reportlab.pdfbase import pdfmetrics
    from reportlab.pdfbase.ttfonts import TTFont
    from reportlab.pdfgen.canvas import Canvas

    stream = io.BytesIO()
    canvas = Canvas(stream, pageCompression=1)
    font = TTFont("ClipEditor", str(files("reportlab").joinpath("fonts", "Vera.ttf")))
    pdfmetrics.registerFont(font)
    for index in session.order:
        image, (width, height) = session.scan_image(index, edge=2800)
        canvas.setPageSize((width, height))
        canvas.drawImage(ImageReader(image), 0, 0, width=width, height=height)
        lines = list(_text_rows(session, index))[0].splitlines()
        # Use evenly spaced anchors for corrected lines. The visible scan stays intact.
        line_height = height / (len(lines) + 1)
        size = min(12, line_height * 0.75)
        for line_index, line in enumerate(lines, 1):
            line = line.expandtabs(4)
            if not line.strip():
                continue
            if any(ord(char) not in font.face.charWidths for char in line):
                raise ValueError(
                    "The searchable PDF font cannot represent part of this text. Export to Word to keep those characters."
                )
            text = canvas.beginText(width * 0.04, height - line_index * line_height)
            text.setFont(font.fontName, size)
            text.setTextRenderMode(3)
            line_width = pdfmetrics.stringWidth(line, font.fontName, size)
            text.setHorizScale(min(100, width * 92 / max(line_width, 0.01)))
            text.textLine(line)
            canvas.drawText(text)
        canvas.showPage()
    canvas.save()
    session.assert_original(content=True)
    write_output(target, stream.getbuffer())


def formats_for(session):
    formats = [
        ("word", "Editable Word document (.docx)"),
        ("text", "Plain text (.txt)"),
    ]
    if session.scan:
        formats.insert(0, ("pdf", "Searchable PDF (.pdf)"))
    if session.native:
        formats.insert(0, ("native", f"Edited copy ({session.suffix})"))
    return formats


def save(session, target, kind):
    target = session.checked_destination(target)
    if kind == "native":
        session.save_native(target)
    elif kind == "word" and target.suffix.lower() == ".docx":
        session.assert_original(content=True)
        _word(session, target)
    elif kind == "text" and target.suffix.lower() == ".txt":
        session.assert_original(content=True)
        sections = ["\n".join(_text_rows(session, index)) for index in session.order]
        write_output(target, "\n\n".join(sections))
    elif kind == "pdf" and target.suffix.lower() == ".pdf" and session.scan:
        session.assert_original(content=True)
        _searchable_pdf(session, target)
    else:
        raise ValueError("Choose a file extension that matches the export format.")
