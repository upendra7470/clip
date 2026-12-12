"""Geometry-backed extraction using Clip's saved label templates."""

from decimal import Decimal, InvalidOperation
import re
import unicodedata
from pathlib import Path

from PIL import Image

from . import documents
from .library import input_files, read_json
from .reports import csv_output, write_output
from .scan import check_image, positioned


def normalized(text):
    return re.findall(
        r"[^\W_]+(?:[./-][^\W_]+)*", unicodedata.normalize("NFKC", text).casefold()
    )


def load_template(path):
    template = read_json(path, 64 * 1024)
    if not isinstance(template, dict) or template.get("version") != 1:
        raise ValueError("choose a version 1 Clip template")
    name = template.get("name")
    marker = template.get("marker", "")
    fields = template.get("fields")
    if (
        not isinstance(name, str)
        or not name.strip()
        or len(name) > 100
        or not isinstance(marker, str)
        or len(marker) > 160
        or not isinstance(fields, list)
        or not 1 <= len(fields) <= 20
    ):
        raise ValueError("invalid Clip template")
    names = set()
    for field in fields:
        if not isinstance(field, dict):
            raise ValueError("invalid template field")
        name, label, count = field.get("name"), field.get("label"), field.get("words")
        if (
            not isinstance(name, str)
            or not name.strip()
            or len(name) > 100
            or not isinstance(label, str)
            or not normalized(label)
            or len(label) > 120
            or type(count) is not int
            or not 1 <= count <= 12
        ):
            raise ValueError("invalid template field")
        if name.strip().casefold() in names:
            raise ValueError("template field names must be unique")
        names.add(name.strip().casefold())
    return marker, fields


def image_pages(path):
    documents.validate_file(path)
    if path.suffix.lower() in documents.IMAGES:
        with Image.open(path) as image:
            check_image(image)
            yield image.copy()
        return
    if path.suffix.lower() != ".pdf":
        raise ValueError("template processing supports images and scanned PDFs")
    from pypdfium2 import PdfDocument

    pdf = PdfDocument(str(path))
    try:
        if len(pdf) > 100:
            raise ValueError("review supports PDFs with up to 100 pages")
        for index in range(len(pdf)):
            page = pdf[index]
            try:
                width, height = page.get_size()
                if min(width, height) <= 0:
                    raise ValueError("invalid PDF page dimensions")
                bitmap = page.render(scale=min(2, 2200 / max(width, height)))
                try:
                    yield bitmap.to_pil().copy()
                finally:
                    bitmap.close()
            finally:
                page.close()
    finally:
        pdf.close()


def _lines(words):
    rows = []
    for word in sorted(
        words, key=lambda item: (item.box[1] + item.box[3], item.box[0])
    ):
        center = (word.box[1] + word.box[3]) / 2
        height = word.box[3] - word.box[1]
        if rows and abs(center - rows[-1][0]) <= height * 0.45:
            rows[-1][1].append(word)
        else:
            rows.append((center, [word]))
    return [sorted(items, key=lambda word: word.box[0]) for _, items in rows]


def fields_for(words, fields):
    rows = _lines(words)
    results = []
    for field in fields:
        label = normalized(field["label"])
        matches = []
        for row in rows:
            tokens = [
                (match[0], word.box)
                for word in row
                for match in re.finditer(r"[^\s:：]+", word.text)
            ]
            for index in range(len(tokens)):
                anchor = [
                    part
                    for text, _ in tokens[index : index + len(label)]
                    for part in normalized(text)
                ]
                if anchor != label:
                    continue
                values = tokens[
                    index + len(label) : index + len(label) + field["words"]
                ]
                if len(values) == field["words"]:
                    matches.append(values)
        if len(matches) != 1:
            results.append(
                ("", [], "ambiguous label" if matches else "field not found")
            )
        else:
            results.append(
                (
                    " ".join(value for value, _ in matches[0]),
                    [box for _, box in matches[0]],
                    "",
                )
            )
    return results


def total_issue(fields, matches):
    values = {
        field["name"].strip().casefold(): result[0]
        for field, result in zip(fields, matches)
    }
    if not {"subtotal", "tax", "total"} <= values.keys():
        return ""
    try:
        amounts = [
            Decimal(values[key].strip().lstrip("$€£₹").replace(",", ""))
            for key in ("subtotal", "tax", "total")
        ]
        if not all(amount.is_finite() for amount in amounts):
            raise InvalidOperation
        return (
            ""
            if amounts[0] + amounts[1] == amounts[2]
            else "subtotal plus tax differs from total"
        )
    except InvalidOperation:
        return "could not verify subtotal, tax, and total"


def apply_folder(source, target, template_path):
    target = Path(target)
    if not Path(source).is_dir():
        raise ValueError("template automation requires a folder")
    marker, fields = load_template(template_path)
    paths = [
        path
        for path in input_files(source)
        if path.suffix.lower() in documents.IMAGES | {".pdf"}
    ]
    if not paths:
        raise ValueError("folder does not contain any supported scans")
    target.mkdir(mode=0o700, exist_ok=False)
    marker_terms = normalized(marker)
    marker_pattern = (
        re.compile(r"(?<!\w)" + r"\s*".join(map(re.escape, marker_terms)) + r"(?!\w)")
        if marker_terms
        else None
    )
    records, evidence, exceptions = [], [], []
    for path in paths:
        marker_found = marker_pattern is None
        results = []
        try:
            for index, image in enumerate(image_pages(path), 1):
                words = positioned(image)
                if marker_pattern and not marker_found:
                    marker_found = any(
                        marker_pattern.search(
                            " ".join(normalized(" ".join(word.text for word in row)))
                        )
                        for row in _lines(words)
                    )
                results.append((index, fields_for(words, fields), image.size))
        except (ValueError, OSError, RuntimeError) as error:
            exceptions.append((path.name, "", str(error)))
            continue
        for page, matches, (width, height) in results:
            issues = [
                f'{field["name"]}: {row[2]}'
                for field, row in zip(fields, matches)
                if row[2]
            ]
            if issue := total_issue(fields, matches):
                issues.append(issue)
            if not marker_found:
                issues.insert(0, "document marker not found")
            if issues:
                exceptions.append((path.name, page, "; ".join(issues)))
                continue
            records.append((path.name, page, *(row[0] for row in matches)))
            for field, match in zip(fields, matches):
                for box in match[1]:
                    evidence.append(
                        (
                            path.name,
                            page,
                            field["name"],
                            box[0] / width,
                            box[1] / height,
                            box[2] / width,
                            box[3] / height,
                        )
                    )
    write_output(
        target / "records.csv",
        csv_output(
            ["source", "page", *(f'field:{field["name"]}' for field in fields)], records
        ),
    )
    write_output(
        target / "evidence.csv",
        csv_output(
            ["source", "page", "field", "left", "top", "right", "bottom"], evidence
        ),
    )
    write_output(
        target / "exceptions.csv", csv_output(["source", "page", "reason"], exceptions)
    )
    return len(records), len(exceptions)
