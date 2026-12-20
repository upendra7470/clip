"""Private local search, saved presets, and repeatable folder processing."""

from contextlib import closing
import hashlib
import json
import os
import re
import unicodedata
import sqlite3
import stat
import time
from pathlib import Path

from .documents import MAX_FILE, SUPPORTED, read_bounded
from .reports import write_output

MAX_FILES = 1000


def config_dir():
    if os.name == "nt":
        path = (
            Path(os.environ.get("LOCALAPPDATA", Path.home() / "AppData" / "Local"))
            / "ClipPython"
        )
    else:
        path = (
            Path(os.environ.get("XDG_CONFIG_HOME", Path.home() / ".config"))
            / "clip-python"
        )
    path.mkdir(mode=0o700, parents=True, exist_ok=True)
    return path


def input_files(path, recursive=False, *, supported=SUPPORTED):
    path = Path(path)
    if not path.is_dir():
        return [path]
    items = path.rglob("*") if recursive else path.iterdir()
    files = []
    for file in items:
        if (
            not file.is_symlink()
            and file.suffix.lower() in supported
            and file.is_file()
        ):
            files.append(file)
            if len(files) > MAX_FILES:
                raise ValueError(f"batch exceeds the {MAX_FILES}-file limit")
    if not files:
        raise ValueError("folder does not contain any supported files")
    return sorted(files)


def _db(path):
    path = Path(path) if path else config_dir() / "library.sqlite3"
    if not path.exists():
        try:
            descriptor = os.open(path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        except FileExistsError:
            pass
        else:
            os.close(descriptor)
    db = sqlite3.connect(path)
    db.execute(
        "CREATE TABLE IF NOT EXISTS documents (source TEXT PRIMARY KEY, stamp TEXT, content TEXT)"
    )
    return db


def index_files(paths, extract, library):
    changed = 0
    with closing(_db(library)) as db, db:
        for path in paths:
            source = str(path.resolve())
            info = path.stat()
            stamp = f"{info.st_mtime_ns}:{info.st_size}"
            record = db.execute(
                "SELECT stamp FROM documents WHERE source = ?", (source,)
            ).fetchone()
            if record and record[0] == stamp:
                continue
            text = extract(path)
            db.execute(
                "INSERT INTO documents VALUES (?, ?, ?) ON CONFLICT(source) DO UPDATE SET stamp=excluded.stamp, content=excluded.content",
                (source, stamp, text),
            )
            changed += 1
    return changed


def keywords(text):
    """Keep combining marks with the preceding letter in Indic scripts."""
    words = set()
    token = []
    for char in unicodedata.normalize("NFC", text.casefold()):
        if char.isalnum() or (token and unicodedata.category(char).startswith("M")):
            token.append(char)
        elif token:
            words.add("".join(token))
            token.clear()
    if token:
        words.add("".join(token))
    return words


def search(query, library, limit):
    import heapq

    query = query.strip().casefold()
    exact = len(query) > 1 and query.startswith('"') and query.endswith('"')
    if exact:
        query = query[1:-1].strip()
    terms = keywords(query)
    if not terms:
        raise ValueError("search requires words")

    def matches(db):
        for source, text in db.execute("SELECT source, content FROM documents"):
            for number, line in enumerate(text.splitlines(), 1):
                phrase = query in line.casefold()
                if exact and not phrase:
                    continue
                score = len(terms & keywords(line))
                if score or phrase:
                    yield (-score - int(phrase), source, number, line)

    with closing(_db(library)) as db:
        ordered = heapq.nsmallest(limit, matches(db))
    return [(f"{source}:{number}", line) for _, source, number, line in ordered]


def preset_path(name):
    if not re.fullmatch(r"[a-zA-Z0-9_-]{1,64}", name):
        raise ValueError(
            "preset names use up to 64 letters, numbers, hyphens, or underscores"
        )
    directory = config_dir() / "presets"
    directory.mkdir(mode=0o700, exist_ok=True)
    return directory / (name + ".json")


def read_json(path, limit=2 << 20):
    with Path(path).open("rb") as stream:
        return json.loads(read_bounded(stream, limit))


def watch_folder(source, output, extract, *, recursive, once, interval):
    source, output = Path(source).resolve(), Path(output).resolve()
    if not source.is_dir():
        raise ValueError("watch source must be a folder")
    if output == source or source in output.parents:
        raise ValueError("choose an output directory outside the watched folder")
    output.mkdir(mode=0o700, parents=True, exist_ok=True)
    journal = output / ".clip-python-watch.json"
    state = read_json(journal) if journal.exists() else {}
    if not isinstance(state, dict):
        raise ValueError("invalid folder journal")
    while True:
        paths = [
            p
            for p in (source.rglob("*") if recursive else source.iterdir())
            if not p.is_symlink() and p.suffix.lower() in SUPPORTED and p.is_file()
        ]
        if len(paths) > MAX_FILES:
            raise ValueError(f"folder exceeds the {MAX_FILES}-file limit")
        for path in sorted(paths):
            info = path.stat()
            if not stat.S_ISREG(info.st_mode) or info.st_size > MAX_FILE:
                continue
            relative = path.relative_to(source).as_posix()
            stamp = f"{info.st_mtime_ns}:{info.st_size}"
            if state.get(relative) == stamp:
                continue
            name = hashlib.sha256(relative.encode("utf-8")).hexdigest()[:16]
            text = extract(path)
            write_output(output / (name + "-" + path.stem[:80] + ".txt"), text)
            state[relative] = stamp
            write_output(journal, json.dumps(state, ensure_ascii=False))
        if once:
            return
        time.sleep(interval)


def list_documents(library=None, suffix='', query=''):
    """List metadata without returning the index's full document contents."""
    with closing(_db(library)) as db, db:
        rows = db.execute(
            'SELECT source, length(content) FROM documents ORDER BY source'
        ).fetchall()
    return [
        {'source': source, 'characters': count, 'missing': not Path(source).is_file()}
        for source, count in rows
        if (not suffix or Path(source).suffix.lower() == suffix.lower())
        and query.casefold() in source.casefold()
    ]


def remove_documents(sources, library=None):
    """Delete index entries only, never source files."""
    with closing(_db(library)) as db, db:
        db.executemany(
            'DELETE FROM documents WHERE source = ?',
            [(str(Path(source).resolve()),) for source in sources],
        )


def refresh_documents(extract, library=None):
    """Refresh independently; a failed extraction keeps its previous entry."""
    report = {'updated': 0, 'removed': 0, 'errors': []}
    for item in list_documents(library):
        path = Path(item['source'])
        try:
            if not path.exists():
                remove_documents([str(path)], library)
                report['removed'] += 1
            elif not path.is_file():
                raise ValueError('Source is no longer a regular file')
            else:
                report['updated'] += index_files([path], extract, library)
        except (OSError, ValueError) as error:
            report['errors'].append({'source': str(path), 'error': str(error)})
    return report
