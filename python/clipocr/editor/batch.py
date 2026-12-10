"""Batch extraction to new text files, with per-file results."""
from pathlib import Path
import hashlib
import os

from ..documents import SUPPORTED, extract
from ..library import MAX_FILES, input_files


def collect(paths):
    files = []
    seen = set()
    for path in paths:
        for item in input_files(path, recursive=True):
            item = Path(item)
            if item.is_symlink() or item.suffix.lower() not in SUPPORTED or not item.is_file():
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


def process(paths, output, progress=lambda *_: None, extractor=extract):
    """Create separate UTF-8 files; never replace an existing file."""
    files = collect(paths)
    directory = Path(output).resolve()
    if not directory.is_dir():
        raise ValueError("Choose an existing output folder.")
    results = []
    for number, path in enumerate(files, 1):
        name = hashlib.sha256(os.fsencode(path)).hexdigest()[:12] + "-" + path.stem[:80] + ".txt"
        target = directory / name
        try:
            text = "\n".join(extractor(path))
            with target.open("x", encoding="utf-8", newline="") as stream:
                try:
                    stream.write(text)
                except Exception:
                    target.unlink(missing_ok=True)
                    raise
            result = (path, target, None)
        except Exception as error:
            result = (path, None, str(error))
        results.append(result)
        progress(number, len(files), result)
    return results
