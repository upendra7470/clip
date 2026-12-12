"""Local output, quality, redaction, and cited document reports."""

import csv
import difflib
import hashlib
import io
import ipaddress
import json
import os
import re
import tempfile
from collections import Counter
from pathlib import Path

from .documents import read_bounded


def write_output(path, content):
    path = Path(path)
    descriptor, scratch = tempfile.mkstemp(prefix=".clip-", dir=path.parent)
    try:
        with os.fdopen(descriptor, "wb") as stream:
            stream.write(
                content.encode("utf-8") if isinstance(content, str) else content
            )
        os.replace(scratch, path)
    finally:
        Path(scratch).unlink(missing_ok=True)


def spreadsheet_cell(text):
    text = str(text)
    if text.lstrip(" \t\r\n\ufeff").startswith(("=", "+", "-", "@")):
        return "'" + text
    return text


def csv_output(header, rows):
    buffer = io.StringIO(newline="")
    writer = csv.writer(buffer, lineterminator="\r\n")
    writer.writerow(header)
    writer.writerows([spreadsheet_cell(cell) for cell in row] for row in rows)
    return buffer.getvalue()


def json_output(value):
    return json.dumps(value, ensure_ascii=False, indent=2) + "\n"


def _chunks(text, size):
    if size <= 0:
        return [text]
    parts = []
    while len(text) > size:
        index = text.rfind(" ", 0, size + 1)
        cut = index if index > size // 2 else size
        parts.append(text[:cut])
        text = text[cut:].lstrip()
    if text:
        parts.append(text)
    return parts


def format_documents(documents, output_format, size=0):
    records = [{"source": source, "text": text} for source, text in documents]
    if size:
        records = [
            {"source": doc["source"], "index": number, "text": part}
            for doc in records
            for number, part in enumerate(_chunks(doc["text"], size), 1)
        ]
    if output_format == "json":
        return json_output({"chunks" if size else "documents": records})
    if output_format == "jsonl":
        return "".join(json.dumps(item, ensure_ascii=False) + "\n" for item in records)
    if output_format == "csv":
        return csv_output(
            ["source", "text"], ((doc["source"], doc["text"]) for doc in records)
        )
    if output_format == "markdown" and len(records) > 1:
        return "\n\n".join(
            "## " + doc["source"] + "\n\n" + doc["text"] for doc in records
        )
    return "\n\n".join(doc["text"] for doc in records)


def quality(documents):
    rows = []
    for source, text in documents:
        words = text.split()
        letters = sum(char.isalnum() for char in text)
        ratio = letters / max(1, len(text))
        replaced = text.count("\ufffd")
        stray = sum(ord(char) < 32 and char not in "\r\n\t" for char in text)
        short = sum(len(word.strip(".,:;!?\"'()")) == 1 for word in words) / max(
            1, len(words)
        )
        score = max(
            0,
            100
            - min(30, max(0, 0.55 - ratio) * 80)
            - min(25, replaced * 8 + stray * 8)
            - min(20, max(0, short - 0.25) * 45)
            - (20 if len(words) < 3 else 0),
        )
        rows.append(
            {
                "source": source,
                "score": round(score if words else 0, 1),
                "words": len(words),
                "characters": len(text),
            }
        )
    weight = sum(max(1, row["characters"]) for row in rows)
    overall = sum(row["score"] * max(1, row["characters"]) for row in rows) / max(
        1, weight
    )
    return {"overall_score": round(overall, 1), "documents": rows}


def render_quality(report, output_format):
    if output_format == "json":
        return json_output(report)
    if output_format == "jsonl":
        return "".join(
            json.dumps(row, ensure_ascii=False) + "\n" for row in report["documents"]
        )
    if output_format == "csv":
        return csv_output(
            ["source", "score", "words", "characters"],
            (
                (row["source"], row["score"], row["words"], row["characters"])
                for row in report["documents"]
            ),
        )
    lines = [f'Overall extraction quality: {report["overall_score"]:.1f}/100']
    lines.extend(
        f'{row["source"]}  score={row["score"]:.1f} words={row["words"]}'
        for row in report["documents"]
    )
    return "\n".join(lines)


_PATTERNS = {
    "email": re.compile(r"[\w.+-]+@[\w.-]+\.[a-zA-Z]{2,}"),
    "ip": re.compile(r"(?<!\w)\d{1,3}(?:\.\d{1,3}){3}(?!\w)"),
    "card": re.compile(r"(?<![\d-])(?:\d[ -]?){12,18}\d(?![\d-])"),
    "phone": re.compile(
        r"(?<![\w.])(?:\+\d{1,3}[ .-]?)?(?:\(\d{3}\)|\d{3})[ .-]\d{3}[ .-]\d{4}(?!\d)"
    ),
}


def _sensitive_spans(text, kinds):
    spans = []
    for kind in kinds:
        for match in _PATTERNS[kind].finditer(text):
            value = match[0]
            if kind == "ip":
                try:
                    ipaddress.IPv4Address(value)
                except ValueError:
                    continue
            if kind == "card":
                digits = [int(char) for char in value if char.isdecimal()]
                checksum = sum(
                    number if index % 2 == 0 else number * 2 - (9 if number >= 5 else 0)
                    for index, number in enumerate(reversed(digits))
                )
                if checksum % 10 or len(set(digits)) == 1:
                    continue
            spans.append((match.start(), match.end(), kind))
    return sorted(spans)


def sensitive(documents, kinds, redact=False):
    kinds = sorted(_PATTERNS) if kinds == "all" else kinds.split(",")
    if not kinds or any(kind not in _PATTERNS for kind in kinds):
        raise ValueError(
            "sensitive types must be all or a comma-separated list of card,email,ip,phone"
        )
    results = []
    for source, text in documents:
        spans = _sensitive_spans(text, kinds)
        if redact:
            parts, end = [], 0
            for start, stop, kind in spans:
                if start >= end:
                    parts.append(text[end:start] + f"[REDACTED:{kind}]")
                    end = stop
                else:
                    end = max(end, stop)
            results.append((source, "".join(parts) + text[end:]))
        else:
            counts = Counter(kind for _, _, kind in spans)
            results.append(
                (
                    source,
                    "\n".join(
                        f"{kind}: {count}" for kind, count in sorted(counts.items())
                    )
                    or "No sensitive values detected.",
                )
            )
    return results


def intelligence(documents, question, limit):
    citations = [
        (source, number, sentence.strip())
        for source, text in documents
        for number, line in enumerate(text.splitlines(), 1)
        for sentence in re.split(r"(?<=[.!?])\s+", line)
        if sentence.strip()
    ]
    if question:
        common = {
            "a",
            "an",
            "the",
            "what",
            "where",
            "when",
            "who",
            "is",
            "to",
            "of",
            "can",
            "does",
            "which",
        }
        terms = set(re.findall(r"\w+", question.casefold())) - common
        scored = [
            (len(terms & set(re.findall(r"\w+", item[2].casefold()))), item)
            for item in citations
        ]
        citations = [
            item for score, item in sorted(scored, key=lambda pair: -pair[0]) if score
        ]
    if not citations:
        return "No matching evidence found."
    return "\n".join(
        f"{line} [{source}:{number}]" for source, number, line in citations[:limit]
    )


def compare(left, right):
    return (
        "".join(
            difflib.unified_diff(
                left[1].splitlines(keepends=True),
                right[1].splitlines(keepends=True),
                fromfile=left[0],
                tofile=right[0],
            )
        )
        or "No differences."
    )


def _hash(path):
    with Path(path).open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def manifest(path, inputs, output=None):
    files = [
        {"path": str(Path(item).resolve()), "sha256": _hash(item)} for item in inputs
    ]
    if output:
        files.append({"path": str(Path(output).resolve()), "sha256": _hash(output)})
    write_output(
        path, json_output({"format": "clip-python-manifest-v1", "files": files})
    )


def verify_manifest(path):
    with Path(path).open("rb") as stream:
        data = json.loads(read_bounded(stream, 2 << 20))
    if (
        not isinstance(data, dict)
        or data.get("format") != "clip-python-manifest-v1"
        or not isinstance(data.get("files"), list)
    ):
        raise ValueError("unsupported Python manifest format")
    if not data["files"]:
        raise ValueError("manifest has no files")
    failures = []
    for file in data["files"]:
        if (
            not isinstance(file, dict)
            or not isinstance(file.get("path"), str)
            or not isinstance(file.get("sha256"), str)
        ):
            raise ValueError("manifest contains an invalid file entry")
        source = Path(file["path"])
        if not source.is_file() or _hash(source) != file["sha256"]:
            failures.append(str(source))
    return failures
