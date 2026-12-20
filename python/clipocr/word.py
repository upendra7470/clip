"""PDF to Word presentation choices. Always crop from the visible rendered page."""

import ctypes
from io import BytesIO
import re

from docx.shared import Inches, Pt

from .documents import PDFIUM_LOCK


def _picture(doc, image, width, height, stats):
    stream = BytesIO()
    image.save(stream, format="PNG")
    stats["image_bytes"] += stream.tell()
    if stats["image_bytes"] > 128 << 20:
        raise ValueError("Word images exceed 128 MiB. Split this PDF into smaller parts.")
    doc.add_picture(stream, width=Inches(min(width, height * image.width / image.height)))
    stats["pictures"] += 1


def facsimile(doc, frames, stats):
    """Fit one visible page per Word page, including diagrams and scan marks."""
    for index, (image, _) in enumerate(frames):
        if index:
            doc.add_page_break()
        _picture(doc, image, 6, 8, stats)
        stats["pages"] += 1


def pages(source):
    from pypdfium2 import PdfDocument

    with PDFIUM_LOCK, PdfDocument(str(source)) as pdf:
        for index in range(len(pdf)):
            page = pdf[index]
            try:
                yield page
            finally:
                page.close()


def add_figures(doc, page, stats):
    from pypdfium2 import raw

    width, height = page.get_size()
    if min(width, height) <= 0 or page.get_rotation():
        return
    boxes = []
    for obj in page.get_objects(filter=[raw.FPDF_PAGEOBJ_IMAGE]):
        left, bottom, right, top = obj.get_bounds()
        box = max(0, left), max(0, height - top), min(width, right), min(height, height - bottom)
        if box[2] - box[0] >= 12 and box[3] - box[1] >= 12 and box not in boxes:
            boxes.append(box)
        if len(boxes) == 16:
            break
    if not boxes:
        return
    scale = min(2, 2400 / max(width, height))
    bitmap = page.render(scale=scale)
    try:
        image = bitmap.to_pil()
        for box in boxes:
            crop = image.crop(tuple(round(x * scale) for x in box))
            if min(crop.size) > 0:
                _picture(doc, crop, min(6, (box[2] - box[0]) / 72), 7, stats)
    finally:
        bitmap.close()


def margins(doc, units):
    """Move identical running titles into Word's repeating header or footer."""
    pages = [unit.splitlines() for unit in units]
    if len(pages) < 3 or any(len(page) < 4 for page in pages):
        return units
    section = doc.sections[0]
    for index, area in [(0, section.header), (-1, section.footer)]:
        values = {page[index].strip() for page in pages}
        if len(values) == 1 and 0 < len(next(iter(values))) <= 120:
            area.paragraphs[0].text = next(iter(values))
            for page in pages:
                page.pop(index)
    return ["\n".join(page) for page in pages]


def paragraph(doc, line, fonts, stats):
    from docx.oxml import OxmlElement

    text = line.strip()
    face, size = fonts.get(text, ("", 0))
    if len(text) < 100 and (size >= 16 or (text.isupper() and len(text.split()) >= 2)):
        item = doc.add_heading(level=1)
        stats["headings"] += 1
    else:
        item = doc.add_paragraph()
    if re.fullmatch(r"[\w\s+*/^().−√π-]{1,70}=[\w\s+*/^().−√π-]{1,70}", text) and re.search(
        r"[+*/^−√π]|\b[a-zA-Z]\s*=\s*[0-9]", text
    ):
        equation = OxmlElement("m:oMath")
        run = OxmlElement("m:r")
        content = OxmlElement("m:t")
        content.text = text
        run.append(content)
        equation.append(run)
        item._p.append(equation)
        stats["equations"] += 1
        return
    run = item.add_run(line)
    if face:
        run.font.name = face.split("+")[-1].lstrip("/").split("-")[0]
        run.bold = "bold" in face.lower()
    if 6 <= size <= 48:
        run.font.size = Pt(size)
    if re.search(r"\S {2,}\S", line):
        run.font.name = "Courier New"
        run.font.size = Pt(9)


def font_map(page):
    """PDFium reports font sizes in points for each character."""
    fonts = {}
    text = page.get_textpage()
    try:
        from pypdfium2 import raw
        content = text.get_text_range(0, text.count_chars()) if text.count_chars() else ""
        offset = 0
        for line in content.splitlines(keepends=True):
            key = line.strip()
            if key and len(key) < 512 and offset < text.count_chars():
                name = ctypes.create_string_buffer(256)
                flags = ctypes.c_int()
                size = raw.FPDFText_GetFontSize(text, offset)
                length = raw.FPDFText_GetFontInfo(text, offset, name, len(name), ctypes.byref(flags))
                face = name.value.decode("utf-8", "replace") if 0 < length <= len(name) else ""
                fonts[key] = (face, size)
            offset += len(line)
    finally:
        text.close()
    return fonts
