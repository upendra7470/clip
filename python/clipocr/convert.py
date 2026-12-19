"""Explicit format conversion with staged outputs and no silent overwrites."""

import csv
import html
import io
import json
import os
from pathlib import Path
import shutil
import re
import textwrap
import tempfile
import warnings
from xml.etree import ElementTree as ET

from . import documents
from .reports import spreadsheet_cell

TEXT_TARGETS = {
    '.txt',
    '.md',
    '.markdown',
    '.html',
    '.htm',
    '.json',
    '.jsonl',
    '.yaml',
    '.yml',
    '.xml',
    '.csv',
    '.tsv',
}
TARGETS = TEXT_TARGETS | documents.IMAGES | {'.pdf', '.docx', '.xlsx', '.pptx'}
INPUTS = documents.SUPPORTED | {'.tsv'}
MAX_PAGES = 150
MAX_TEXT = 12 << 20
MAX_OUTPUT = 256 << 20


def formats():
    return (
        'Inputs: '
        + ', '.join(sorted(INPUTS))
        + '\nOutputs: '
        + ', '.join(sorted(TARGETS))
        + '\nDocument outputs reflow extracted content; layout is not guaranteed.\n'
        'PDF/image pages become numbered image files. Image-to-PDF keeps the visible image.\n'
        'CSV/XLSX preserve cell rows; workbook-to-CSV/TSV exports one file per sheet.\n'
        'JSON/YAML interchange preserves structured values. Existing files are never overwritten.'
    )


def _unique_mapping(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f"Duplicate structured key: {key!r}")
        result[key] = value
    return result


def _structured(source):
    with source.open(encoding="utf-8-sig") as stream:
        if source.suffix.lower() == ".json":
            return json.load(stream, object_pairs_hook=_unique_mapping)

        import yaml

        class UniqueLoader(yaml.SafeLoader):
            def construct_mapping(self, node, deep=False):
                self.flatten_mapping(node)
                return _unique_mapping(self.construct_pairs(node, deep=deep))

        return yaml.load(stream, Loader=UniqueLoader)


def _validate_json_types(value, seen=None):
    if type(value) in (str, int, bool, float, type(None)):
        return
    if type(value) not in (list, dict):
        raise ValueError(
            f"JSON cannot represent a YAML value of type {type(value).__name__}."
        )
    if seen is None:
        seen = set()
    if id(value) in seen:
        return
    seen.add(id(value))
    if isinstance(value, dict):
        if any(not isinstance(key, str) for key in value):
            raise ValueError("JSON object keys must be strings.")
        value = value.values()
    for item in value:
        _validate_json_types(item, seen)


def _write_json(value, target):
    _validate_json_types(value)
    encoder = json.JSONEncoder(ensure_ascii=False, indent=2, allow_nan=False)
    size = 0
    with target.open("wb") as stream:
        for chunk in encoder.iterencode(value):
            data = chunk.encode("utf-8")
            size += len(data)
            if size >= MAX_OUTPUT:
                raise ValueError("Output exceeds 256 MiB.")
            stream.write(data)
        stream.write(b"\n")


def _sheets(source):
    if source.suffix.lower() in {'.csv', '.tsv'}:
        with source.open(encoding='utf-8-sig', newline='') as stream:
            rows, count = [], 0
            for row in csv.reader(
                stream, delimiter='\t' if source.suffix.lower() == '.tsv' else ','
            ):
                count += len(row)
                if count > 250000:
                    raise ValueError('Table exceeds 250,000 cells.')
                rows.append(row)
        return [(source.stem, rows)]
    from openpyxl import load_workbook

    book = load_workbook(source, read_only=True, data_only=False, keep_links=False)
    try:
        result = []
        count = 0
        for sheet in book:
            rows = []
            for row in sheet.iter_rows(values_only=True):
                count += len(row)
                if count > 250000:
                    raise ValueError('Workbook exceeds 250,000 cells.')
                rows.append(list(row))
            result.append((sheet.title, rows))
        return result
    finally:
        book.close()


def _units(source, mode="balanced", language="auto"):
    budget = documents.TextBudget(MAX_TEXT)
    if source.suffix.lower() in documents.IMAGES:
        from .scan import recognize

        return budget.collect(recognize(_rgb(image), language=language) for image, _ in _frames(source))
    if source.suffix.lower() in {".csv", ".tsv", ".xlsx"}:
        sections = []
        for _, rows in _sheets(source):
            start = len(budget.units)
            for row in rows:
                budget.append(
                    "\t".join("" if value is None else str(value) for value in row)
                    + "\n"
                )
            sections.append("".join(budget.units[start:]).removesuffix("\n"))
        return sections
    return documents.extract(source, max_text=MAX_TEXT, language=language, layout="plain" if mode == "fast" else "auto")


def _text_pdf(units, target):
    from importlib.resources import files
    from reportlab.pdfbase import pdfmetrics
    from reportlab.pdfbase.ttfonts import TTFont
    from reportlab.pdfgen.canvas import Canvas
    from reportlab.lib.utils import simpleSplit

    font = TTFont('ClipConvert', str(files('reportlab').joinpath('fonts', 'Vera.ttf')))
    pdfmetrics.registerFont(font)
    for unit in units:
        if any(ord(c) not in font.face.charWidths for c in unit if not c.isspace()):
            raise ValueError(
                'PDF font cannot represent some characters. Convert to DOCX/TXT instead.'
            )
    canvas = Canvas(str(target), pagesize=(595, 842), pageCompression=1)
    y, pages = 800, 1
    canvas.setFont(font.fontName, 10)
    for unit in units:
        for line in unit.splitlines() + ['']:
            for wrapped in [
                part
                for chunk in textwrap.wrap(
                    line.expandtabs(4), width=80, replace_whitespace=False
                )
                or ['']
                for part in simpleSplit(chunk, font.fontName, 10, 510) or ['']
            ]:
                if y < 42:
                    pages += 1
                    if pages > MAX_PAGES:
                        raise ValueError('Conversion exceeds 150 PDF pages.')
                    canvas.showPage()
                    canvas.setFont(font.fontName, 10)
                    y = 800
                canvas.drawString(42, y, wrapped)
                y -= 14
    canvas.save()


def _frames(source):
    from PIL import Image, ImageOps
    from .scan import check_image

    if source.suffix.lower() == '.pdf':
        from pypdfium2 import PdfDocument

        with documents.PDFIUM_LOCK, PdfDocument(str(source)) as pdf:
            if not 1 <= len(pdf) <= MAX_PAGES:
                raise ValueError('Conversion supports 1–150 pages.')
            for index in range(len(pdf)):
                page = pdf[index]
                try:
                    width, height = page.get_size()
                    if min(width, height) <= 0:
                        raise ValueError('Invalid page dimensions.')
                    bitmap = page.render(scale=min(2, 2400 / max(width, height)))
                    try:
                        yield bitmap.to_pil().convert('RGB'), (width, height)
                    finally:
                        bitmap.close()
                finally:
                    page.close()
    else:
        with Image.open(source) as image:
            count = getattr(image, 'n_frames', 1)
            if count > MAX_PAGES:
                raise ValueError('Conversion supports up to 150 image frames.')
            for index in range(count):
                image.seek(index)
                check_image(image)
                frame = ImageOps.exif_transpose(image).copy()
                yield frame, frame.size


def _rgb(image):
    from PIL import Image

    rgba = image.convert('RGBA')
    result = Image.new('RGB', rgba.size, 'white')
    result.paste(rgba, mask=rgba.getchannel('A'))
    return result


def _image_pdf(source, target):
    from reportlab.pdfgen.canvas import Canvas
    from reportlab.lib.utils import ImageReader

    canvas = Canvas(str(target), pageCompression=1)
    for image, (width, height) in _frames(source):
        canvas.setPageSize((width, height))
        canvas.drawImage(ImageReader(_rgb(image)), 0, 0, width=width, height=height)
        canvas.showPage()
    canvas.save()


def _write_pdf_page_to_word(document, unit, number_on_page, fonts=None, stats=None):
    from collections import Counter
    from .word import paragraph

    if stats is None:
        stats = Counter()
    from .editor.tables import detect_all
    from .pdf_layout import column_blocks

    # Require numeric data before promoting aligned text to an editable table.
    # Other aligned text keeps its spacing, including multi-column prose.
    try:
        tables = detect_all(unit)
    except ValueError:
        tables = []
    by_start = {
        table["source_lines"][0]: table
        for table in tables
        if len(table["rows"][0]) <= 8
        and table["source_lines"]
        == list(range(table["source_lines"][0], table["source_lines"][-1] + 1))
        and any(
            re.fullmatch(r"[+-]?\d[\d,.%]*", cell)
            for row in table["rows"][1:]
            for cell in row[1:]
        )
    }
    lines = unit.split("\n")
    table_lines = {
        line for table in by_start.values() for line in table["source_lines"]
    }
    columns = column_blocks(
        [
            line if index not in table_lines else ""
            for index, line in enumerate(lines, 1)
        ]
    )
    column_lines = {
        line for start, (end, _, _) in columns.items() for line in range(start, end + 1)
    }
    if columns or any(
        re.search(r"\S {4,}\S", line)
        for i, line in enumerate(lines, 1)
        if i not in table_lines and i not in column_lines
    ):
        warnings.warn(
            f"PDF page {number_on_page}: review the Word reading order and column layout.",
            UserWarning,
            stacklevel=2,
        )
    number = 1
    while number <= len(lines):
        candidate = by_start.get(number)
        if candidate:
            rows = candidate["rows"]
            table = document.add_table(rows=0, cols=len(rows[0]))
            table.style = "Table Grid"
            for row in rows:
                for cell, value in zip(table.add_row().cells, row):
                    cell.text = value
            number = candidate["source_lines"][-1] + 1
        elif number in columns:
            end, left, right = columns[number]
            document.add_paragraph(" ".join(left))
            document.add_paragraph(" ".join(right))
            number = end + 1
        else:
            line = lines[number - 1]
            # Merge wrapped prose without flattening lists, aligned rows or headings.
            while (
                len(line) >= 48 and line[-1:].isalnum() and number < len(lines)
                and number + 1 not in by_start and number + 1 not in columns
                and lines[number][:1].islower() and "  " not in line
                and "  " not in lines[number] and len(line) < 2048
            ):
                line += " " + lines[number]
                number += 1
            paragraph(document, line, fonts or {}, stats)
            number += 1


def _write_content(source, target, units, mode, stats):
    ext = target.suffix.lower()
    payload = {'source': source.name, 'sections': units}
    if ext in {'.json', '.yaml', '.yml'} and source.suffix.lower() in {
        '.json',
        '.yaml',
        '.yml',
    }:
        payload = _structured(source)
    if ext in {'.txt', '.md', '.markdown'}:
        target.write_text('\n\n'.join(units), encoding='utf-8')
    elif ext in {'.html', '.htm'}:
        target.write_text(
            '<!doctype html><meta charset="utf-8"><title>'
            + html.escape(source.name)
            + '</title>\n'
            + '\n'.join('<pre>' + html.escape(unit) + '</pre>' for unit in units),
            encoding='utf-8',
        )
    elif ext == '.json':
        _write_json(payload, target)
    elif ext == '.jsonl':
        target.write_text(
            ''.join(
                json.dumps({'unit': i, 'text': unit}, ensure_ascii=False) + '\n'
                for i, unit in enumerate(units, 1)
            ),
            encoding='utf-8',
        )
    elif ext in {'.yaml', '.yml'}:
        import yaml

        target.write_text(
            yaml.safe_dump(payload, allow_unicode=True, sort_keys=False),
            encoding='utf-8',
        )
    elif ext == '.xml':
        if any(
            ord(char) < 32 and char not in '\t\n\r' for unit in units for char in unit
        ):
            raise ValueError(
                'Input contains control characters that XML cannot represent.'
            )
        root = ET.Element('document', source=source.name)
        for i, unit in enumerate(units, 1):
            ET.SubElement(root, 'section', number=str(i)).text = unit
        ET.ElementTree(root).write(target, encoding='utf-8', xml_declaration=True)
    elif ext in {'.csv', '.tsv'}:
        rows = [line.split('\t') for unit in units for line in unit.splitlines()]
        _write_csv(rows, target)
    elif ext == '.docx':
        from docx import Document

        document = Document()
        if source.suffix.lower() == ".pdf" and mode != "fast":
            from . import word
            from contextlib import closing

            if mode == "layout":
                word.facsimile(document, _frames(source), stats)
            else:
                with closing(word.pages(source)) as pages:
                    for i, unit in enumerate(word.margins(document, units)):
                        page = next(pages)
                        if i:
                            document.add_page_break()
                        _write_pdf_page_to_word(document, unit, i + 1, word.font_map(page), stats)
                        word.add_figures(document, page, stats)
                        stats["pages"] += 1
            stats["tables"] = len(document.tables)
        else:
            for index, unit in enumerate(units):
                if index and source.suffix.lower() == ".pdf":
                    document.add_page_break()
                for line in unit.split("\n"):
                    document.add_paragraph(line)
        document.save(target)
    elif ext == '.xlsx':
        from openpyxl import Workbook

        book = Workbook()
        book.remove(book.active)
        sheets = (
            _sheets(source)
            if source.suffix.lower() in {'.csv', '.tsv', '.xlsx'}
            else [
                (
                    'Content',
                    [line.split('\t') for unit in units for line in unit.splitlines()],
                )
            ]
        )
        for title, rows in sheets:
            sheet = book.create_sheet(
                re.sub(r'[\\*?:/\[\]]', '_', title)[:31] or 'Sheet'
            )
            for row in rows:
                if len(row) > 16384:
                    raise ValueError('Too many spreadsheet columns.')
                if any(isinstance(value, str) and len(value) > 32767 for value in row):
                    raise ValueError('A cell exceeds Excel’s 32,767-character limit.')
                sheet.append(row)
                for cell in sheet[sheet.max_row]:
                    if isinstance(cell.value, str):
                        cell.data_type = 's'
        book.save(target)
        book.close()
    elif ext == '.pptx':
        from pptx import Presentation

        presentation = Presentation()
        text = '\n\n'.join(units)
        chunks = [text[i : i + 1200] for i in range(0, len(text), 1200)] or ['']
        if len(chunks) > MAX_PAGES:
            raise ValueError('Conversion exceeds 150 slides.')
        for index, chunk in enumerate(chunks, 1):
            slide = presentation.slides.add_slide(presentation.slide_layouts[1])
            slide.shapes.title.text = f'{source.stem} — {index}'
            slide.placeholders[1].text = chunk
        presentation.save(target)
    elif ext == '.pdf':
        _text_pdf(units, target)
    else:
        raise ValueError('Unsupported output format.')


def _write_csv(rows, target):
    with target.open('w', encoding='utf-8', newline='') as stream:
        writer = csv.writer(
            stream, delimiter='\t' if target.suffix.lower() == '.tsv' else ','
        )
        writer.writerows(
            [
                [spreadsheet_cell('' if value is None else value) for value in row]
                for row in rows
            ]
        )


def _stage_outputs(source, target, stage, mode, stats, language):
    staged_target = stage / target.name
    source_ext = source.suffix.lower()
    target_ext = target.suffix.lower()

    if source_ext == target_ext:
        shutil.copyfile(source, staged_target)
    elif target_ext in documents.IMAGES:
        raster_source = source
        if source_ext not in documents.IMAGES | {'.pdf'}:
            raster_source = stage / 'intermediate.pdf'
            _text_pdf(_units(source, mode, language), raster_source)
        outputs = []
        for page_number, (image, _) in enumerate(_frames(raster_source), 1):
            page_path = stage / f'{target.stem}-{page_number:03d}{target_ext}'
            if target_ext in {'.jpg', '.jpeg', '.bmp'}:
                image = _rgb(image)
            image.save(page_path)
            outputs.append(page_path)
            _check_output_size(outputs)
        if len(outputs) != 1:
            return outputs
        outputs[0].rename(staged_target)
    elif source_ext in documents.IMAGES and target_ext == '.pdf':
        _image_pdf(source, staged_target)
    elif source_ext in {'.csv', '.tsv', '.xlsx'} and target_ext in {'.csv', '.tsv'}:
        sheets = _sheets(source)
        outputs = []
        for sheet_number, (_, rows) in enumerate(sheets, 1):
            sheet_path = (
                staged_target
                if len(sheets) == 1
                else stage / f'{target.stem}-{sheet_number:03d}{target_ext}'
            )
            _write_csv(rows, sheet_path)
            outputs.append(sheet_path)
        return outputs
    else:
        structured_formats = {'.json', '.yaml', '.yml'}
        structured = (
            source_ext in structured_formats and target_ext in structured_formats
        )
        units = [] if structured or mode == "layout" else _units(source, mode, language)
        stats["characters"] = sum(map(len, units))
        _write_content(source, staged_target, units, mode, stats)
    return [staged_target]


def _check_output_size(paths):
    if sum(path.stat().st_size for path in paths) > MAX_OUTPUT:
        raise ValueError('Output exceeds 256 MiB.')


def _publish_outputs(staged_paths, directory):
    destinations = [directory / path.name for path in staged_paths]
    if any(path.exists() or path.is_symlink() for path in destinations):
        raise ValueError('One or more output files already exist.')
    published = []
    try:
        for staged_path, destination in zip(staged_paths, destinations):
            # A hard link publishes the complete file and fails if the destination exists.
            os.link(staged_path, destination)
            published.append(destination)
    except BaseException:
        for path in published:
            path.unlink(missing_ok=True)
        raise
    return destinations


def convert(source, destination, *, mode="balanced", report=False, language="auto"):
    from collections import Counter

    from .tesseract import LANGUAGES

    if language not in {"auto", "en", "eng", *LANGUAGES}:
        raise ValueError("Unsupported OCR language.")
    stats = Counter()
    source = Path(source).expanduser().resolve()
    target = Path(destination).expanduser().absolute()
    if mode not in {"balanced", "fast", "layout"}:
        raise ValueError("Choose fast, balanced or layout.")
    if mode == "layout" and (source.suffix.lower(), target.suffix.lower()) != (".pdf", ".docx"):
        raise ValueError("Layout mode requires PDF to DOCX.")
    documents.validate_file(source)
    if source.suffix.lower() not in INPUTS or target.suffix.lower() not in TARGETS:
        raise ValueError(
            'Unsupported conversion. Run --conversions to list supported formats.'
        )
    if target.resolve() == source:
        raise ValueError('Choose a destination different from the source.')
    if not target.parent.is_dir():
        raise ValueError('The destination folder does not exist.')
    if target.exists() or target.is_symlink():
        raise ValueError(f'Output already exists: {target}')

    before = (source.stat().st_size, source.stat().st_mtime_ns)
    with tempfile.TemporaryDirectory(
        prefix='.clip-convert-', dir=target.parent
    ) as folder:
        outputs = _stage_outputs(source, target, Path(folder), mode, stats, language)
        if report:
            path = Path(folder) / (target.name + ".report.json")
            details = {"mode": mode, "outputs": len(outputs), **stats,
                       "review": "Visual pages only" if mode == "layout" else "Check OCR, tables and reading order"}
            path.write_text(json.dumps(details, indent=2), encoding="utf-8")
            outputs.append(path)
        if not outputs:
            raise ValueError('Conversion produced no output.')
        _check_output_size(outputs)
        if (source.stat().st_size, source.stat().st_mtime_ns) != before:
            raise ValueError('Source changed during conversion.')
        return _publish_outputs(outputs, target.parent)


def main(args):
    import argparse

    parser = argparse.ArgumentParser(prog="clip convert")
    parser.add_argument("source", type=Path)
    parser.add_argument("to", choices=["to"])
    parser.add_argument("destination")
    parser.add_argument("--mode", choices=("fast", "balanced", "layout"), default="balanced")
    parser.add_argument("--report", action="store_true")
    parser.add_argument("--lang", default="auto")
    options = parser.parse_args(args)
    destination = options.destination
    if "." + destination.lower() in TARGETS:
        destination = options.source.with_suffix("." + destination.lower())
    result = convert(options.source, destination, mode=options.mode,
                     report=options.report, language=options.lang)
    for path in result:
        print(f"Saved: {path}")
    return 0
