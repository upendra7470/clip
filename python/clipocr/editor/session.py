"""Document sessions, text corrections, and same-format Office saves."""

from dataclasses import dataclass, field
from difflib import SequenceMatcher
from hashlib import file_digest, sha256
import io
import math
from pathlib import Path
import re

from PIL import Image, ImageOps

from .. import documents
from ..library import config_dir, read_json
from ..reports import json_output, write_output
from ..scan import check_image, positioned, render

NATIVE = {".docx", ".xlsx", ".pptx", ".txt", ".md", ".markdown", ".csv"}
SCANS = documents.IMAGES | {".pdf"}
EDITABLE_BLOCKS = 20_000
MAX_PAGES = 150
SOURCE_ENCODING = "utf-8"
DRAFT_LIMIT = 12 << 20


@dataclass
class Block:
    title: str
    text: str
    target: object = None


@dataclass
class Section:
    title: str
    blocks: list[Block] = field(default_factory=list)


def _digest(path):
    with path.open("rb") as stream:
        return file_digest(stream, "sha256").hexdigest()


def _file_stamp(path):
    stat = path.stat()
    return stat.st_size, stat.st_mtime_ns


def _paragraphs(items, prefix=""):
    from docx.text.paragraph import Paragraph

    for number, item in enumerate(items, 1):
        if isinstance(item, Paragraph):
            if item.text:
                yield Block(f"{prefix}Paragraph {number}", item.text, item)
        else:
            visited = set()
            for row_index, row in enumerate(item.rows, 1):
                for col_index, cell in enumerate(row.cells, 1):
                    if cell._tc in visited:
                        continue
                    visited.add(cell._tc)
                    name = f"{prefix}Table {number} · R{row_index} C{col_index} · "
                    yield from _paragraphs(cell.iter_inner_content(), name)


def _slide_blocks(shapes):
    for shape in shapes:
        if shape.has_text_frame:
            for number, paragraph in enumerate(shape.text_frame.paragraphs, 1):
                if paragraph.text:
                    yield Block(
                        f"{shape.name} · Paragraph {number}", paragraph.text, paragraph
                    )
        elif shape.has_table:
            for row_index, row in enumerate(shape.table.rows, 1):
                for col_index, cell in enumerate(row.cells, 1):
                    if cell.is_spanned:
                        continue
                    for number, paragraph in enumerate(cell.text_frame.paragraphs, 1):
                        if paragraph.text:
                            title = f"{shape.name} · R{row_index} C{col_index} · Paragraph {number}"
                            yield Block(title, paragraph.text, paragraph)
        elif hasattr(shape, "shapes"):
            yield from _slide_blocks(shape.shapes)


def _bounded(items):
    result = []
    for item in items:
        if len(result) >= EDITABLE_BLOCKS:
            raise ValueError(
                f"A section can contain up to {EDITABLE_BLOCKS:,} editable text blocks."
            )
        result.append(item)
    return result


def _cell_text(value):
    return "" if value is None else str(value)


def _cells(sheet):
    if sheet.max_row * sheet.max_column > 250_000:
        return []
    return _bounded(
        Block(cell.coordinate, _cell_text(cell.value), cell)
        for row in sheet.iter_rows()
        for cell in row
        if cell.value is not None and isinstance(cell.value, (str, int, float, bool))
    )


def _replace_paragraph(paragraph, changed):
    # Keep the package's paragraph and run properties. Distribute inserted text
    # onto the adjacent run and preserve untouched text in its original run.
    runs = list(paragraph.runs)
    from docx.text.run import Run

    for run in runs:
        if isinstance(run, Run) and any(
            item.tag.rsplit("}", 1)[-1] not in {"rPr", "t", "tab", "br", "cr"}
            for item in run._element
        ):
            raise ValueError(
                "This paragraph contains embedded content. Choose a plain text paragraph."
            )
    if runs and not isinstance(runs[0], Run) and "\n" in changed:
        raise ValueError(
            "Edit one slide paragraph at a time. Use the existing paragraphs for separate lines."
        )
    source = "".join(run.text for run in runs)
    if source != paragraph.text:
        raise ValueError(
            "This paragraph contains fields, hyperlinks, or embedded content. Choose a plain text paragraph."
        )
    if len(source) + len(changed) > 120_000:
        raise ValueError("This paragraph is too large to edit in an Office file.")
    if not runs:
        paragraph.add_run(changed)
        return
    owners = [index for index, run in enumerate(runs) for _ in run.text]
    output = [[] for _ in runs]
    matcher = SequenceMatcher(None, source, changed)
    for tag, start, stop, replacement_start, replacement_stop in matcher.get_opcodes():
        if tag == "equal":
            for index, char in enumerate(source[start:stop], start):
                output[owners[index]].append(char)
        elif tag in {"insert", "replace"}:
            owner = owners[min(start, len(owners) - 1)] if owners else 0
            output[owner].append(changed[replacement_start:replacement_stop])
    for run, fragments in zip(runs, output):
        text = "".join(fragments)
        if text != run.text:
            run.text = text


def _set_cell(cell, text):
    if len(text) > 32767:
        raise ValueError(
            f"Cell {cell.coordinate} exceeds Excel's 32,767-character limit."
        )
    if not text:
        cell.value = None
    elif text.startswith("=") and len(text) > 1:
        cell.value = text
    elif type(cell.value) is bool and text.casefold() in {"true", "false"}:
        cell.value = text.casefold() == "true"
    elif cell.value is None or type(cell.value) in {int, float}:
        if (
            re.fullmatch(r"[+-]?(?:0|[1-9][0-9]*)", text)
            and len(text.lstrip("+-")) <= 15
        ):
            cell.value = int(text)
        elif (
            re.fullmatch(r"[+-]?[0-9]*\.[0-9]+", text)
            and len(text) <= 30
            and math.isfinite(float(text))
        ):
            cell.value = float(text)
        else:
            cell.value = text
    else:
        cell.value = text


class Session:
    def __init__(self, path):
        self.path = Path(path).expanduser().resolve()
        documents.validate_file(self.path)
        self.suffix = self.path.suffix.lower()
        self.stamp = _file_stamp(self.path)
        self.identity = _digest(self.path)
        self.edits = {}
        self.scan_cache = {}
        self.office = None
        self.sections = self._load()
        self.order = list(range(len(self.sections)))
        self.assert_original()

    @property
    def scan(self):
        return self.suffix in SCANS

    @property
    def native(self):
        return self.suffix in NATIVE

    def _load(self):
        if self.suffix == ".pdf":
            from pypdf import PdfReader

            with self.path.open("rb") as handle:
                pdf = PdfReader(handle)
                if pdf.is_encrypted and not pdf.decrypt(""):
                    raise ValueError("This PDF requires a password.")
                count = len(pdf.pages)
                if not 1 <= count <= MAX_PAGES:
                    raise ValueError(
                        f"The editor supports PDFs from 1 to {MAX_PAGES} pages."
                    )
                return [
                    Section(f"Page {number}", [Block("Searchable text", "")])
                    for number in range(1, count + 1)
                ]
        if self.scan:
            return [Section(self.path.name, [Block("Searchable text", "")])]
        if self.suffix == ".docx":
            from docx import Document

            document = Document(str(self.path))
            return [
                Section(
                    "Document", _bounded(_paragraphs(document.iter_inner_content()))
                )
            ]
        if self.suffix == ".xlsx":
            from openpyxl import load_workbook

            self.office = load_workbook(self.path, keep_links=True)
            return [
                Section(sheet.title, _cells(sheet)) for sheet in self.office.worksheets
            ]
        if self.suffix == ".pptx":
            from pptx import Presentation

            return [
                Section(f"Slide {index}", _bounded(_slide_blocks(slide.shapes)))
                for index, slide in enumerate(Presentation(self.path).slides, 1)
            ]
        if self.native:
            data = self.path.read_bytes()
            self.encoding = (
                "utf-8-sig" if data.startswith(b"\xef\xbb\xbf") else SOURCE_ENCODING
            )
            self.newline = (
                b"\r\n"
                if b"\r\n" in data and b"\n" not in data.replace(b"\r\n", b"")
                else b"\n"
            )
            text = data.decode(self.encoding).replace("\r\n", "\n")
            return [Section(self.path.name, [Block("Document", text)])]
        if self.suffix in documents.SUPPORTED:
            return [
                Section(
                    self.path.name,
                    [Block("Extracted text", "\n".join(documents.extract(self.path)))],
                )
            ]
        raise ValueError(f"Clip cannot open {self.suffix or 'this file type'}.")

    def close(self):
        if self.office is not None:
            self.office.close()

    def assert_original(self, *, content=False):
        if _file_stamp(self.path) != self.stamp or (
            content and _digest(self.path) != self.identity
        ):
            raise ValueError(
                "The original file changed on disk. Reopen it before exporting."
            )

    def add_cell(self, section, address):
        from openpyxl.cell.cell import MergedCell
        from openpyxl.utils.cell import coordinate_from_string, column_index_from_string

        if self.suffix != ".xlsx":
            raise ValueError("Cell references are available for Excel workbooks.")
        column, row = coordinate_from_string(address.strip().upper())
        if row > 1048576 or column_index_from_string(column) > 16384:
            raise ValueError("Enter an Excel cell reference between A1 and XFD1048576.")
        coordinate = f"{column}{row}"
        blocks = self.sections[section].blocks
        for index, block in enumerate(blocks):
            if block.title == coordinate:
                return index
        if len(blocks) >= EDITABLE_BLOCKS:
            raise ValueError("This sheet has reached Clip's editable cell limit.")
        cell = self.office.worksheets[section][coordinate]
        if isinstance(cell, MergedCell) or (
            cell.value is not None
            and not isinstance(cell.value, (str, bool, int, float))
        ):
            raise ValueError("This cell is merged or has an unsupported value type.")
        blocks.append(Block(coordinate, _cell_text(cell.value), cell))
        return len(blocks) - 1

    def scan_image(self, index, edge=2000):
        if self.suffix != ".pdf":
            with Image.open(self.path) as source:
                check_image(source)
                source = ImageOps.exif_transpose(source)
                source.thumbnail((edge, edge))
                image = Image.new("RGB", source.size, "white")
                rgba = source.convert("RGBA")
                image.paste(rgba, mask=rgba.getchannel("A"))
                return image, image.size

        from pypdfium2 import PdfDocument

        with documents.PDFIUM_LOCK, PdfDocument(str(self.path)) as pdf:
            page = pdf[index]
            try:
                width, height = page.get_size()
                if min(width, height) <= 0:
                    raise ValueError("This PDF page has invalid dimensions.")
                bitmap = page.render(scale=min(2.5, edge / max(width, height)))
                try:
                    return bitmap.to_pil().convert("RGB"), (width, height)
                finally:
                    bitmap.close()
            finally:
                page.close()

    def scan_page(self, index):
        self.assert_original()
        image, _ = self.scan_image(index)
        if index not in self.scan_cache:
            text = ""
            if self.suffix == ".pdf":
                from pypdf import PdfReader

                with self.path.open("rb") as stream:
                    pdf = PdfReader(stream)
                    if pdf.is_encrypted:
                        pdf.decrypt("")
                    text = (
                        pdf.pages[index].extract_text(extraction_mode="layout").strip()
                    )
            words = [] if text else positioned(image)
            self.scan_cache[index] = text or render(words, "auto"), words, image.size
            self.sections[index].blocks[0].text = self.scan_cache[index][0]
        image.thumbnail((1080, 1080))
        return image, self.scan_cache[index]

    def text(self, section, block):
        return self.edits.get(
            (section, block), self.sections[section].blocks[block].text
        )

    def update(self, section, block, text):
        if (
            not (self.scan and section not in self.scan_cache)
            and text == self.sections[section].blocks[block].text
        ):
            self.edits.pop((section, block), None)
        else:
            self.edits[section, block] = text

    @property
    def changed(self):
        return bool(self.edits) or self.order != list(range(len(self.sections)))

    def _draft_path(self):
        directory = config_dir() / "editor-drafts"
        directory.mkdir(mode=0o700, exist_ok=True)
        key = sha256(str(self.path).encode("utf-8")).hexdigest()
        return directory / (key + ".json")

    def save_draft(self):
        path = self._draft_path()
        if not self.changed:
            path.unlink(missing_ok=True)
            return
        values = [
            [
                section,
                self.sections[section].blocks[block].title
                if self.suffix == ".xlsx"
                else block,
                text,
            ]
            for (section, block), text in self.edits.items()
        ]
        data = json_output(
            {
                "version": 1,
                "source": self.identity,
                "edits": values,
                "order": self.order,
            }
        ).encode("utf-8")
        if len(data) > DRAFT_LIMIT:
            raise ValueError("This draft exceeds the 12 MiB storage limit.")
        write_output(path, data)

    def recover(self):
        path = self._draft_path()
        if not path.exists():
            return False
        data = read_json(path, DRAFT_LIMIT)
        if (
            not isinstance(data, dict)
            or data.get("version") != 1
            or data.get("source") != self.identity
        ):
            return False
        order, edits = data.get("order"), data.get("edits")
        if (
            not isinstance(order, list)
            or not isinstance(edits, list)
            or not order
            or len(edits) > EDITABLE_BLOCKS
        ):
            raise ValueError("The local draft is damaged.")
        if any(
            type(index) is not int or not 0 <= index < len(self.sections)
            for index in order
        ) or len(set(order)) != len(order):
            raise ValueError("The local draft has an invalid page order.")
        if not self.scan and order != self.order:
            raise ValueError("The local draft has an incompatible section order.")
        recovered = {}
        for entry in edits:
            if not isinstance(entry, list) or len(entry) != 3:
                raise ValueError("The local draft has invalid edits.")
            section, block, value = entry
            if (
                type(section) is not int
                or not 0 <= section < len(self.sections)
                or not isinstance(value, str)
            ):
                raise ValueError("The local draft has invalid edits.")
            if self.suffix == ".xlsx":
                if not isinstance(block, str):
                    raise ValueError(
                        "The local workbook draft has an invalid cell reference."
                    )
                block = self.add_cell(section, block)
            if type(block) is not int or not 0 <= block < len(
                self.sections[section].blocks
            ):
                raise ValueError("The local draft has an invalid text block.")
            recovered[section, block] = value
        self.edits, self.order = recovered, order
        return self.changed

    def discard_draft(self):
        self._draft_path().unlink(missing_ok=True)

    def checked_destination(self, target):
        target = Path(target)
        if target.resolve() == self.path or (
            target.exists() and target.samefile(self.path)
        ):
            raise ValueError("Choose a different name for the edited copy.")
        return target

    def save_native(self, target):
        target = self.checked_destination(target)
        if not self.native or target.suffix.lower() != self.suffix:
            raise ValueError(f"Choose a {self.suffix} copy of this file.")
        self.assert_original(content=True)
        if self.suffix == ".docx":
            from docx import Document

            original = Document(str(self.path))
            sections = [
                Section(
                    "Document", _bounded(_paragraphs(original.iter_inner_content()))
                )
            ]
        elif self.suffix == ".pptx":
            from pptx import Presentation

            original = Presentation(self.path)
            sections = [
                Section("", _bounded(_slide_blocks(slide.shapes)))
                for slide in original.slides
            ]
        elif self.suffix == ".xlsx":
            original = None
            sections = []
        else:
            write_output(
                target,
                self.text(0, 0).encode(self.encoding).replace(b"\n", self.newline),
            )
            return

        if self.suffix == ".xlsx":
            from openpyxl import load_workbook

            original = load_workbook(self.path, keep_links=True)
            try:
                for (section, block), value in self.edits.items():
                    coordinate = self.sections[section].blocks[block].title
                    _set_cell(original.worksheets[section][coordinate], value)
                _save_package(original, target)
            finally:
                original.close()
        else:
            for (section, block), value in self.edits.items():
                _replace_paragraph(sections[section].blocks[block].target, value)
            _save_package(original, target)


def _save_package(document, target):
    output = io.BytesIO()
    document.save(output)
    write_output(target, output.getbuffer())
