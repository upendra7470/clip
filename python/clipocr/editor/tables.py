"""Preview and export heuristic tables from the current text block."""

import csv
import io
import json
import re
from pathlib import Path
from ..reports import spreadsheet_cell, write_output
from ..structured import _tables


def detect_all(text):
    """Split contiguous tables and retain original extracted-text line numbers."""
    tables, rows, lines = [], [], []

    def flush():
        nonlocal rows, lines
        if len(rows) >= 2:
            tables.append({'rows': rows, 'source_lines': lines})
        rows, lines = [], []

    for number, text in enumerate(text.splitlines(), 1):
        value = text.strip()
        if value.count('|') >= 2:
            cells = [cell.strip() for cell in value.strip('|').split('|')]
        elif '\t' in text:
            cells = [cell.strip() for cell in text.split('\t')]
        else:
            cells = re.split(r' {2,}', value)
        if len(cells) > 1 and all(not cell.strip('-: ') for cell in cells):
            continue
        if len(cells) < 2:
            flush()
            continue
        if rows and len(cells) != len(rows[0]):
            flush()
        rows.append(cells)
        lines.append(number)
        if len(rows) > 10000 or len(cells) > 256:
            raise ValueError('The table exceeds 10,000 rows or 256 columns.')
    flush()
    return tables


def detect(text):
    found = detect_all(text)
    return found[0]['rows'] if found else []


def to_csv(rows):
    stream = io.StringIO(newline='')
    csv.writer(stream, lineterminator='\n').writerows(rows)
    return stream.getvalue()


def parse_csv(text):
    rows = list(csv.reader(io.StringIO(text, newline=''), strict=True))
    if not rows or not any(rows):
        raise ValueError('The table is empty.')
    if len(rows) > 10000 or any(len(row) > 256 for row in rows):
        raise ValueError('The table exceeds 10,000 rows or 256 columns.')
    return rows


def save(rows, path):
    target = Path(path)
    ext = target.suffix.lower()
    if ext == '.json':
        write_output(
            target, json.dumps({'rows': rows}, ensure_ascii=False, indent=2) + '\n'
        )
    elif ext == '.csv':
        write_output(
            target, to_csv([[spreadsheet_cell(value) for value in row] for row in rows])
        )
    elif ext == '.xlsx':
        from openpyxl import Workbook

        workbook = Workbook()
        sheet = workbook.active
        for row in rows:
            sheet.append([spreadsheet_cell(value) for value in row])
        stream = io.BytesIO()
        workbook.save(stream)
        workbook.close()
        write_output(target, stream.getvalue())
    else:
        raise ValueError('Choose .csv, .json, or .xlsx.')


def save_tables(tables, path, source):
    """Export all tables with provenance to JSON or a multi-sheet workbook."""
    target = Path(path)
    if target.suffix.lower() == '.json':
        write_output(
            target,
            json.dumps(
                {'source': source, 'tables': tables}, ensure_ascii=False, indent=2
            )
            + '\n',
        )
    elif target.suffix.lower() == '.xlsx':
        from openpyxl import Workbook

        book = Workbook()
        book.remove(book.active)
        for index, table in enumerate(tables, 1):
            sheet = book.create_sheet(f'Table {index}')
            sheet.append(
                ['Source line']
                + [f'Column {i + 1}' for i in range(len(table['rows'][0]))]
            )
            for line, row in zip(table['source_lines'], table['rows']):
                sheet.append([line] + [spreadsheet_cell(value) for value in row])
        provenance = book.create_sheet('Source')
        provenance.append(['Document / block', spreadsheet_cell(source)])
        stream = io.BytesIO()
        book.save(stream)
        book.close()
        write_output(target, stream.getvalue())
    else:
        raise ValueError('Choose JSON or Excel for all tables with source references.')
