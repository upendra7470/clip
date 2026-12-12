"""Batch extraction to new text files, with per-file results."""

from pathlib import Path
import hashlib
import os
import io
import json
from ..reports import format_documents

from ..documents import SUPPORTED, extract
from ..convert import INPUTS, TARGETS, convert
from ..library import MAX_FILES, input_files


def collect(paths, supported=SUPPORTED):
    files = []
    seen = set()
    for path in paths:
        for item in input_files(path, recursive=True, supported=supported):
            item = Path(item)
            if (
                item.is_symlink()
                or item.suffix.lower() not in supported
                or not item.is_file()
            ):
                raise ValueError(f"Unsupported or missing file: {item}")
            resolved = item.resolve()
            if resolved not in seen:
                seen.add(resolved)
                files.append(resolved)
                if len(files) > MAX_FILES:
                    raise ValueError(f"batch exceeds the {MAX_FILES}-file limit")
    if not files:
        raise ValueError("Select at least one supported file.")
    return sorted(files)


def process(
    paths,
    output,
    progress=lambda *_: None,
    extractor=extract,
    *,
    format="text",
    cancel=None,
):
    """Create separate UTF-8 files; never replace an existing file."""
    if format not in {"text", "markdown", "json", "docx"}:
        raise ValueError("Choose text, markdown, json, or docx.")
    files = collect(paths)
    directory = Path(output).resolve()
    if not directory.is_dir():
        raise ValueError("Choose an existing output folder.")
    extension = {"text": ".txt", "markdown": ".md", "json": ".json", "docx": ".docx"}[
        format
    ]
    results = []
    for number, path in enumerate(files, 1):
        name = (
            hashlib.sha256(os.fsencode(path)).hexdigest()[:12]
            + "-"
            + path.stem[:80]
            + extension
        )
        target = directory / name
        try:
            if cancel is not None and cancel.is_set():
                raise ValueError('Cancelled')
            text = "\n".join(extractor(path))
            if format == 'docx':
                from docx import Document

                document = Document()
                for line in text.splitlines():
                    document.add_paragraph(line)
                buffer = io.BytesIO()
                document.save(buffer)
                content = buffer.getvalue()
            else:
                content = format_documents([(str(path), text)], format).encode('utf-8')
            if cancel is not None and cancel.is_set():
                raise ValueError('Cancelled')
            # Reserve destination exclusively, then remove a partial file on failure.
            try:
                with target.open('xb') as stream:
                    try:
                        stream.write(content)
                    except Exception:
                        stream.close()
                        target.unlink(missing_ok=True)
                        raise
            except FileExistsError:
                raise ValueError('Output already exists') from None
            result = (path, target, None)
        except Exception as error:
            result = (path, None, str(error))
        results.append(result)
        progress(number, len(files), result)
    return results


def convert_files(paths, output, extension, progress=lambda *_: None, *, cancel=None):
    """Convert source files with the same engine and no-overwrite behavior as the CLI."""
    if extension not in TARGETS:
        raise ValueError("Choose a supported conversion format.")
    files = collect(paths, INPUTS)
    directory = Path(output).resolve()
    if not directory.is_dir():
        raise ValueError("Choose an existing output folder.")
    results = []
    for number, source in enumerate(files, 1):
        if cancel is not None and cancel.is_set():
            result = (source, None, "Cancelled")
        else:
            fingerprint = hashlib.sha256(os.fsencode(source)).hexdigest()[:12]
            target = directory / f"{fingerprint}-{source.stem[:80]}{extension}"
            try:
                outputs = tuple(convert(source, target))
                result = (source, outputs, None)
            except Exception as error:
                result = (source, None, str(error))
        results.append(result)
        progress(number, len(files), result)
    return results


def output_paths(output):
    if output is None:
        return ()
    return output if isinstance(output, tuple) else (output,)


def report(results, format):
    return {
        'format': format,
        'files': [
            {
                'source': str(source),
                'output': str(output_paths(output)[0]) if output else None,
                'outputs': [str(path) for path in output_paths(output)],
                'status': 'cancelled'
                if error == 'Cancelled'
                else 'failed'
                if error
                else 'saved',
                'error': error,
            }
            for source, output, error in results
        ],
    }
