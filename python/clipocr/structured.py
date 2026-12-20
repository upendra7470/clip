"""Deterministic field and table extraction with source line references."""

import json
import re
from collections import Counter

from .reports import csv_output, json_output

SPACES = re.compile(r"\s{2,}")
TOTALS = (
    ("subtotal", 0.96, ("subtotal", "sub total")),
    ("tax", 0.95, ("tax", "vat", "gst")),
)
SCHEMAS = {
    "exam": (
        ("subject_code", 0.98, ("subject code", "course code", "paper code")),
        ("subject", 0.95, ("subject name", "course name", "subject:")),
        ("exam_date", 0.94, ("exam date", "date:")),
        ("duration", 0.94, ("duration", "time allowed", "time:")),
        ("max_marks", 0.98, ("maximum marks", "max marks", "max. marks")),
        ("regulation", 0.96, ("regulation",)),
    ),
    "invoice": (
        ("invoice_number", 0.98, ("invoice number", "invoice no", "invoice #")),
        ("invoice_date", 0.94, ("invoice date", "date")),
        ("due_date", 0.94, ("due date", "payment due")),
        ("purchase_order", 0.94, ("purchase order", "po number", "po #")),
        *TOTALS,
        ("total", 0.99, ("amount due", "balance due", "grand total", "total")),
    ),
    "receipt": (
        ("date", 0.92, ("transaction date", "date")),
        ("receipt_number", 0.94, ("receipt number", "receipt no", "transaction id")),
        *TOTALS,
        ("total", 0.99, ("amount paid", "grand total", "total")),
        ("payment_method", 0.90, ("payment method", "paid by", "card")),
    ),
}


def _field(name, value, confidence, line):
    return {"name": name, "value": value, "confidence": confidence, "source_line": line}


def _key_value(text):
    key, sep, value = text.partition(":")
    return (
        [part.strip() for part in (key, value)]
        if sep
        else SPACES.split(text, maxsplit=1)
    )


def _fields(schema, lines):
    if schema == "form":
        counts = Counter()
        fields = []
        for line, text in lines:
            pair = _key_value(text)
            if len(pair) != 2:
                continue
            name = re.sub(r"[\W_]+", "_", pair[0].lower()).strip("_")
            if name and pair[1]:
                counts[name] += 1
                label = name if counts[name] == 1 else f"{name}_{counts[name]}"
                fields.append(_field(label, pair[1], 0.90, line))
        return fields
    fields = []
    if lines:
        number, first = lines[0]
        if schema == "receipt":
            fields.append(_field("merchant", first, 0.80, number))
        elif schema == "invoice" and len(_key_value(first)) == 1:
            fields.append(_field("vendor", first, 0.70, number))
    for name, confidence, aliases in SCHEMAS[schema]:
        for alias in aliases:
            pattern = re.compile(
                r"^" + re.escape(alias) + r"(?=$|[\s:#–—-])[\s:#–—-]*(.+)$",
                re.IGNORECASE,
            )
            match = next(
                (
                    (line, item[1].strip())
                    for line, text in lines
                    if (item := pattern.match(text)) and item[1].strip()
                ),
                None,
            )
            if match:
                fields.append(_field(name, match[1], confidence, match[0]))
                break
    return fields


def _tables(lines):
    rows = []
    for _, text in lines:
        if text.count("|") >= 2:
            values = text.strip("| ").split("|")
        elif "\t" in text:
            values = text.split("\t")
        else:
            values = SPACES.split(text)
        cells = [value.strip() for value in values]
        if len(cells) < 2 or all(not cell.strip("-: ") for cell in cells):
            continue
        if not rows or len(cells) == len(rows[0]):
            rows.append(cells)
    return [{"rows": rows}] if len(rows) >= 2 else []


def render(schema, result, output_format):
    documents = []
    for source, text in result:
        lines = [
            (index, line.strip())
            for index, line in enumerate(text.splitlines(), 1)
            if line.strip()
        ]
        document = {"source": source, "schema": schema}
        key = "tables" if schema == "table" else "fields"
        records = _tables(lines) if schema == "table" else _fields(schema, lines)
        if records:
            document[key] = records
        documents.append(document)
    if output_format == "json":
        return json_output({"version": "1.0", "documents": documents})
    if output_format == "jsonl":
        return "".join(
            json.dumps(document, ensure_ascii=False) + "\n" for document in documents
        )
    if output_format == "csv":
        if schema == "table":
            return csv_output(
                ["source", "table", "row", "column", "value"],
                (
                    (doc["source"], 1, row_number, column, value)
                    for doc in documents
                    for table in doc.get("tables", [])
                    for row_number, row in enumerate(table["rows"], 1)
                    for column, value in enumerate(row, 1)
                ),
            )
        return csv_output(
            ["source", "schema", "field", "value", "confidence", "source_line"],
            (
                (
                    doc["source"],
                    schema,
                    field["name"],
                    field["value"],
                    field["confidence"],
                    field["source_line"],
                )
                for doc in documents
                for field in doc.get("fields", [])
            ),
        )
    sections = []
    for doc in documents:
        lines = [doc["source"]]
        lines.extend(
            f'{field["name"]}: {field["value"]}' for field in doc.get("fields", [])
        )
        lines.extend(
            " | ".join(row) for table in doc.get("tables", []) for row in table["rows"]
        )
        sections.append("\n".join(lines))
    return "\n\n".join(sections)
