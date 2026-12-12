"""Bounded document parsers and one-based unit selection."""

import csv
import io
import json
import re
from html.parser import HTMLParser
from pathlib import Path
from threading import Lock
from xml.etree import ElementTree
from zipfile import ZipFile

PDFIUM_LOCK = Lock()
MAX_FILE = 50 * 1024 * 1024
MAX_ARCHIVE = 100 * 1024 * 1024
MAX_UNITS = 100_000
IMAGES = {".png", ".jpg", ".jpeg", ".gif", ".bmp", ".tif", ".tiff", ".webp"}
ZIP_FORMATS = {".docx", ".pptx", ".xlsx", ".odt", ".ods"}
SUPPORTED = (
    IMAGES
    | ZIP_FORMATS
    | {
        ".pdf",
        ".ppt",
        ".txt",
        ".md",
        ".markdown",
        ".html",
        ".htm",
        ".rtf",
        ".csv",
        ".json",
        ".xml",
        ".yaml",
        ".yml",
    }
)
UNITS = {
    ".pdf": "pages",
    ".ppt": "slides",
    ".pptx": "slides",
    ".txt": "lines",
    ".csv": "rows",
    ".xlsx": "rows",
    ".ods": "rows",
    ".docx": "sections",
    ".odt": "paragraphs",
    ".rtf": "paragraphs",
    ".md": "blocks",
    ".markdown": "blocks",
    ".html": "blocks",
    ".htm": "blocks",
    ".json": "entries",
    ".xml": "entries",
    ".yaml": "values",
    ".yml": "values",
}


def read_bounded(stream, limit=MAX_FILE):
    data = stream.read(limit + 1)
    if len(data) > limit:
        raise ValueError(f"input exceeds the {limit // (1024 * 1024)} MiB limit")
    return data


class TextBudget:
    """Collect extracted units while enforcing a cumulative UTF-8 size limit."""

    def __init__(self, limit=None):
        self.limit = limit
        self.used = 0
        self.units = []

    def append(self, text, repeat=1):
        if self.limit is not None:
            self.used += len(text.encode("utf-8")) * repeat
            if self.used > self.limit:
                raise ValueError("Extracted text exceeds the conversion limit.")
        self.units.extend([text] * repeat)

    def collect(self, units):
        for unit in units:
            self.append(unit)
        return self.units


def validate_file(path):
    if not path.is_file():
        raise ValueError(f"not a regular file: {path}")
    if path.stat().st_size > MAX_FILE:
        raise ValueError("input exceeds the 50 MiB limit")
    if path.suffix.lower() in ZIP_FORMATS:
        with ZipFile(path) as archive:
            entries = archive.infolist()
            if (
                len(entries) > 10_000
                or sum(entry.file_size for entry in entries) > MAX_ARCHIVE
            ):
                raise ValueError("document archive exceeds the size or entry limit")


def selected_indices(count, spec):
    if not spec:
        return range(count)
    match = re.fullmatch(r"(\d+)|(?:(\d+)?-(\d+)?)", spec)
    if not match or not any(match.groups()):
        raise ValueError("ranges use 5, 2-5, 5-, or -5")
    one, first, last = match.groups()
    start = int(one or first or 1)
    end = int(one or last or count)
    if not 1 <= start <= end <= count:
        raise ValueError(f"range {spec!r} is outside the available {count} units")
    return range(start - 1, end)


def _xml_member(path, name):
    from defusedxml.ElementTree import fromstring

    with ZipFile(path) as archive, archive.open(name) as stream:
        return fromstring(read_bounded(stream))


def _tag(element, local):
    return element.tag.rsplit("}", 1)[-1] == local


def _attr(element, local, default=""):
    return next(
        (
            value
            for key, value in element.attrib.items()
            if key.rsplit("}", 1)[-1] == local
        ),
        default,
    )


def _odf(path, tables, budget):
    root = _xml_member(path, "content.xml")
    if not tables:
        return budget.collect(
            "".join(element.itertext()) for element in root.iter() if _tag(element, "p")
        )
    rows = budget.units
    for row in root.iter():
        if not _tag(row, "table-row"):
            continue
        fields = []
        for cell in row:
            if not (_tag(cell, "table-cell") or _tag(cell, "covered-table-cell")):
                continue
            value = "".join(cell.itertext()).strip()
            repeat = int(_attr(cell, "number-columns-repeated", "1"))
            if repeat < 1 or (value and len(fields) + repeat > 16384):
                raise ValueError("spreadsheet exceeds the supported column count")
            fields.extend([value] * min(repeat, max(0, 16384 - len(fields))))
        while fields and not fields[-1]:
            fields.pop()
        if fields:
            repeat = int(_attr(row, "number-rows-repeated", "1"))
            if repeat < 1 or len(rows) + repeat > MAX_UNITS:
                raise ValueError("spreadsheet exceeds the supported row count")
            budget.append("\t".join(fields), repeat)
    return rows


class _HTMLText(HTMLParser):
    blocks = {
        "p",
        "br",
        "li",
        "tr",
        "section",
        "div",
        "article",
        "h1",
        "h2",
        "h3",
        "h4",
    }

    def __init__(self):
        super().__init__()
        self.parts = []
        self.skipped = 0

    def handle_starttag(self, tag, attrs):
        if tag in {"script", "style"}:
            self.skipped += 1
        if self.skipped == 0 and tag in self.blocks:
            self.parts.append("\n")

    def handle_endtag(self, tag):
        if tag in {"script", "style"} and self.skipped:
            self.skipped -= 1
        if self.skipped == 0 and tag in self.blocks:
            self.parts.append("\n")

    def handle_data(self, data):
        if not self.skipped:
            self.parts.append(data)


def _legacy_slides(path):
    import olefile
    import struct

    with (
        olefile.OleFileIO(path) as ole,
        ole.openstream("PowerPoint Document") as stream,
    ):
        raw = read_bounded(stream)
    # Read standard Slide, TextCharsAtom, and TextBytesAtom records.
    slides = []
    stack = [(0, len(raw), None)]
    while stack:
        offset, end, slide = stack.pop()
        while offset + 8 <= end:
            version, kind, length = struct.unpack_from("<HHI", raw, offset)
            start = offset + 8
            offset = start + length
            if offset > end:
                break
            if kind == 1006:
                slide_text = []
                slides.append(slide_text)
                stack.extend(((offset, end, slide), (start, offset, slide_text)))
                break
            if version & 0xF == 0xF and length:
                stack.extend(((offset, end, slide), (start, offset, slide)))
                if len(stack) > 256:
                    raise ValueError("PowerPoint record nesting exceeds the limit")
                break
            if slide is not None and kind in {4000, 4008}:
                encoding = "utf-16-le" if kind == 4000 else "cp1252"
                slide.append(raw[start:offset].decode(encoding, errors="replace"))
    if not slides:
        raise ValueError("no supported legacy PowerPoint slide records found")
    return ["\n".join(slide) for slide in slides]


def _text_units(path, suffix):
    with path.open("rb") as stream:
        data = read_bounded(stream)
    text = data.decode("utf-8-sig", errors="replace")
    if suffix == ".txt":
        return text.splitlines()
    if suffix in {".md", ".markdown"}:
        return re.split(r"\n\s*\n", text)
    if suffix == ".csv":
        return ["\t".join(row) for row in csv.reader(io.StringIO(text, newline=""))]
    if suffix in {".html", ".htm"}:
        parser = _HTMLText()
        parser.feed(text)
        parser.close()
        return [
            line.strip() for line in "".join(parser.parts).splitlines() if line.strip()
        ]
    if suffix == ".rtf":
        from striprtf.striprtf import rtf_to_text

        return rtf_to_text(data.decode("latin-1")).splitlines()
    if suffix == ".xml":
        from defusedxml.ElementTree import fromstring

        root = fromstring(data)
        return [
            ElementTree.tostring(entry, encoding="unicode")
            for entry in list(root) or [root]
        ]
    if suffix in {".yaml", ".yml"}:
        import yaml

        values = list(yaml.safe_load_all(text))
        return [
            yaml.safe_dump(value, allow_unicode=True, sort_keys=False).strip()
            for value in values
        ]
    value = json.loads(text)
    entries = (
        [{key: item} for key, item in value.items()]
        if isinstance(value, dict)
        else value
        if isinstance(value, list)
        else [value]
    )
    return [json.dumps(item, ensure_ascii=False, indent=2) for item in entries]


def _pdf_units(path, spec, layout, enhance, inspect, language, budget):
    from pypdf import PdfReader

    with path.open("rb") as stream:
        pdf = PdfReader(stream)
        if pdf.is_encrypted and not pdf.decrypt(""):
            raise ValueError("encrypted PDF requires a password")
        sections = selected_indices(len(pdf.pages), spec)
        if inspect:
            return [f"Page {index + 1}" for index in sections]
        mode = "plain" if layout == "plain" else "layout"
        for index in sections:
            text = pdf.pages[index].extract_text(extraction_mode=mode).strip()
            if not text:
                from pypdfium2 import PdfDocument
                from .scan import recognize

                # PDFium cannot handle simultaneous calls, even on different documents.
                with PDFIUM_LOCK, PdfDocument(str(path)) as raster:
                    page = raster[index]
                    try:
                        width, height = page.get_size()
                        if width <= 0 or height <= 0:
                            raise ValueError("invalid PDF page dimensions")
                        bitmap = page.render(scale=min(2.0, 2400 / max(width, height)))
                        try:
                            image = bitmap.to_pil().copy()
                        finally:
                            bitmap.close()
                    finally:
                        page.close()
                text = recognize(
                    image, layout=layout, enhance=enhance, language=language
                )
            budget.append(text)
        return budget.units


def extract(
    path,
    spec=None,
    *,
    layout="auto",
    enhance=False,
    inspect=False,
    language="auto",
    max_text=None,
):
    path = Path(path)
    validate_file(path)
    suffix = path.suffix.lower()
    if suffix not in SUPPORTED:
        raise ValueError(f"unsupported file type: {suffix or path.name}")
    budget = TextBudget(max_text)
    if suffix == ".pdf":
        return _pdf_units(path, spec, layout, enhance, inspect, language, budget)
    if suffix in IMAGES:
        if spec:
            selected_indices(1, spec)
        if inspect:
            return ["Image"]
        from PIL import Image
        from .scan import check_image, recognize

        with Image.open(path) as image:
            check_image(image)
            return budget.collect(
                [recognize(image, layout=layout, enhance=enhance, language=language)]
            )
    if suffix == ".docx":
        from docx import Document
        from docx.text.paragraph import Paragraph

        parts = Document(path).iter_inner_content()
        units = budget.collect(
            part.text
            if isinstance(part, Paragraph)
            else "\n".join(
                "\t".join(cell.text for cell in row.cells) for row in part.rows
            )
            for part in parts
        )
    elif suffix == ".pptx":
        from pptx import Presentation

        units = budget.collect(
            "\n".join(shape.text for shape in slide.shapes if shape.has_text_frame)
            for slide in Presentation(str(path)).slides
        )
    elif suffix == ".ppt":
        units = budget.collect(_legacy_slides(path))
    elif suffix == ".xlsx":
        from openpyxl import load_workbook

        book = load_workbook(path, read_only=True, data_only=True, keep_links=False)
        try:
            units = budget.units
            for sheet in book.worksheets:
                if sheet.max_column and sheet.max_column > 16384:
                    raise ValueError("spreadsheet exceeds the supported column count")
                for row in sheet.iter_rows(values_only=True):
                    if len(units) >= MAX_UNITS:
                        raise ValueError("spreadsheet exceeds the supported row count")
                    budget.append(
                        "\t".join(
                            "" if value is None else str(value) for value in row
                        ).rstrip("\t")
                    )
        finally:
            book.close()
    elif suffix in {".ods", ".odt"}:
        units = _odf(path, tables=suffix == ".ods", budget=budget)
    else:
        units = budget.collect(_text_units(path, suffix))
    if len(units) > MAX_UNITS:
        raise ValueError("document contains too many units")
    indices = selected_indices(len(units), spec)
    if inspect:
        label = UNITS.get(suffix, "unit").removesuffix("s").title()
        return [f"{label} {index + 1}" for index in indices]
    return [units[index] for index in indices]
