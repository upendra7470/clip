"""Preview and export heuristic tables from the current text block."""
import csv
import io
import json
from pathlib import Path
from ..reports import spreadsheet_cell, write_output
from ..structured import _tables


def detect(text):
    lines = [(i, line.strip()) for i, line in enumerate(text.splitlines(), 1) if line.strip()]
    tables = _tables(lines)
    return tables[0]['rows'] if tables else []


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
        write_output(target, json.dumps({'rows': rows}, ensure_ascii=False, indent=2) + '\n')
    elif ext == '.csv':
        write_output(target, to_csv([[spreadsheet_cell(value) for value in row] for row in rows]))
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
