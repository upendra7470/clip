"""Command-line front end for the Python implementation of Clip."""

import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack
import io
import json
import os
from pathlib import Path
import re
import sys
import tempfile

from . import __version__
from . import documents, library, reports
from .tesseract import LANGUAGES

FORMATS = ("text", "markdown", "json", "jsonl", "csv")


def parser():
    cli = argparse.ArgumentParser(
        prog="clip-python",
        description="Extract text from documents and images locally.",
    )
    cli.add_argument(
        "--conversions", action="store_true", help="list conversion formats"
    )
    cli.add_argument(
        "--convert",
        nargs=3,
        metavar=("INPUT", "to", "OUTPUT"),
        help="convert and save a file",
    )
    cli.add_argument(
        "--version", action="version", version=f"Clip Python {__version__}"
    )
    cli.add_argument("--help-all", action="help")
    cli.add_argument("--completion", choices=("bash", "zsh", "fish", "powershell"))
    cli.add_argument(
        "--list",
        "--inspect",
        dest="inspect",
        action="store_true",
        help="list document units",
    )
    cli.add_argument(
        "--ocr-status",
        action="store_true",
        help="load the bundled OCR models and report availability",
    )
    cli.add_argument(
        "--stdin", action="store_true", help="read a document from standard input"
    )
    cli.add_argument("--stdin-name", help="filename hint for stdin")
    cli.add_argument("--format", choices=FORMATS, default="text")
    cli.add_argument(
        "--chunks", type=int, default=0, help="approximate chunk size in characters"
    )
    cli.add_argument(
        "--jobs", type=int, default=1, help="parallel input workers (1–16)"
    )
    cli.add_argument("--stdout", action="store_true")
    cli.add_argument("--output", type=Path)
    cli.add_argument("--recursive", action="store_true")
    cli.add_argument(
        "--review", action="store_true", help="review a scan in a local desktop window"
    )
    cli.add_argument("--batch", action="store_true", help="review a folder")
    cli.add_argument(
        "--template", type=Path, help="apply a saved version 1 OCR template to a folder"
    )
    cli.add_argument("--smart", action="store_true", help="default to Markdown output")
    cli.add_argument(
        "--enhance",
        action="store_true",
        help="compare contrast and orientation OCR passes",
    )
    cli.add_argument("--layout", choices=("auto", "plain", "exact"), default="auto")
    cli.add_argument(
        "--lang",
        choices=("auto", "en", "eng", *LANGUAGES),
        default="auto",
        help="use bundled English or local Tesseract language data",
    )
    cli.add_argument("--image", action="store_true", help="require an image input")
    cli.add_argument("--pdf", action="store_true", help="require a PDF input")
    cli.add_argument(
        "--quality", action="store_true", help="report extraction-quality heuristics"
    )
    cli.add_argument("--min-quality", type=float, default=0)
    cli.add_argument("--manifest", type=Path)
    modes = cli.add_mutually_exclusive_group()
    modes.add_argument("--verify-manifest", type=Path)
    modes.add_argument("--make-searchable", action="store_true")
    modes.add_argument(
        "--edit",
        action="store_true",
        help="open a local document in the desktop editor",
    )
    modes.add_argument("--schema", choices=("invoice", "receipt", "form", "table", "exam"))
    modes.add_argument("--tables", action="store_const", const="table", dest="schema")
    modes.add_argument("--summarize", action="store_true")
    modes.add_argument("--ask")
    modes.add_argument("--ai-ask", help="ask an optional local or cloud model")
    modes.add_argument("--compare", type=Path)
    modes.add_argument("--sensitive", action="store_true")
    modes.add_argument("--redact", action="store_true")
    modes.add_argument("--screen", action="store_true")
    modes.add_argument("--clipboard", action="store_true")
    modes.add_argument("--auto", action="store_true")
    modes.add_argument("--watch", action="store_true")
    modes.add_argument("--index", action="store_true")
    modes.add_argument("--search")
    modes.add_argument("--watch-folder", type=Path)
    modes.add_argument("--presets", action="store_true")
    modes.add_argument("--preset-save")
    modes.add_argument("--preset-run")
    modes.add_argument("--preset-delete")
    cli.add_argument(
        "--ai-provider", choices=("ollama", "compatible"), default="ollama"
    )
    cli.add_argument("--ai-model", help="model name for --ai-ask")
    cli.add_argument("--ai-url", help="provider base URL; cloud URLs require HTTPS")
    cli.add_argument("--sensitive-types", default="all")
    cli.add_argument("--sentences", type=int, default=5)
    cli.add_argument("--library", type=Path)
    cli.add_argument("--limit", type=int, default=20)
    cli.add_argument("--output-dir", type=Path)
    cli.add_argument("--once", action="store_true")
    cli.add_argument("--interval", type=float, default=2.0)
    cli.add_argument("source", nargs="?", help="file, folder, or public HTTPS URL")
    cli.add_argument("range", nargs="?", help="1, 2-5, 5-, or -5")
    return cli


def _input_suffix(data, name):
    suffix = Path(name).suffix.lower() if name else ""
    if suffix in documents.SUPPORTED:
        return suffix
    if data.startswith(b"%PDF-"):
        return ".pdf"
    if data.startswith(b"PK\x03\x04"):
        raise ValueError(
            "ZIP documents require --stdin-name or a supported URL extension"
        )
    if data.lstrip().startswith(b"{\\rtf"):
        return ".rtf"
    from PIL import Image, UnidentifiedImageError

    try:
        with Image.open(io.BytesIO(data)) as image:
            format_name = str(image.format).lower()
            if "." + format_name in documents.IMAGES:
                return "." + format_name
    except UnidentifiedImageError:
        pass
    if b"\0" in data[:4096]:
        raise ValueError("unrecognized binary input")
    return ".txt"


def _stage(stack, data, name):
    folder = Path(
        stack.enter_context(tempfile.TemporaryDirectory(prefix="clip-python-"))
    )
    path = folder / ("input" + _input_suffix(data, name))
    path.write_bytes(data)
    return path


def _from_options(args, file):
    suffix = file.suffix.lower()
    if args.image and suffix not in documents.IMAGES:
        raise ValueError("--image requires a supported image")
    if args.pdf and suffix != ".pdf":
        raise ValueError("--pdf requires a PDF")
    return "\n".join(
        documents.extract(
            file,
            args.range,
            layout=args.layout,
            enhance=args.enhance,
            inspect=args.inspect,
            language=args.lang,
        )
    )


def _deliver(args, output, inputs):
    if args.output:
        if args.output.resolve() in {path.resolve() for path in inputs}:
            raise ValueError("choose an output path different from the input")
        reports.write_output(args.output, output)
    elif args.stdout or args.inspect:
        sys.stdout.write(output)
        if output and not output.endswith("\n"):
            sys.stdout.write("\n")
    else:
        from .desktop import copy_text

        copy_text(output)
        print("Copied to clipboard.", file=sys.stderr)


_PRESET_OPTIONS = (
    "format",
    "chunks",
    "jobs",
    "stdout",
    "recursive",
    "smart",
    "enhance",
    "layout",
    "lang",
    "image",
    "pdf",
)


def _apply_preset(args):
    if args.presets:
        directory = library.preset_path("list").parent
        for path in sorted(directory.glob("*.json")):
            print(path.stem)
        return True
    if args.preset_delete:
        library.preset_path(args.preset_delete).unlink()
        return True
    if args.preset_save:
        path = library.preset_path(args.preset_save)
        reports.write_output(
            path,
            reports.json_output({key: getattr(args, key) for key in _PRESET_OPTIONS}),
        )
        print(f"Saved preset {args.preset_save}.")
        return True
    if args.preset_run:
        saved = library.read_json(library.preset_path(args.preset_run), 64 * 1024)
        if not isinstance(saved, dict) or saved.keys() != set(_PRESET_OPTIONS):
            raise ValueError("invalid preset")
        defaults = parser().parse_args([])
        for key, value in saved.items():
            if type(value) is not type(getattr(defaults, key)):
                raise ValueError("invalid preset value")
            setattr(args, key, value)
    return False


def run(args):
    if args.ai_ask is not None and (
        args.screen or args.clipboard or args.auto or args.manifest
    ):
        raise ValueError(
            "--ai-ask requires file, folder, URL, or stdin input without a manifest"
        )
    if args.edit:
        from .editor.window import main as editor_main

        return editor_main([args.source] if args.source else [])
    if _apply_preset(args):
        return 0
    if (
        not 1 <= args.jobs <= 16
        or not 0 <= args.min_quality <= 100
        or args.chunks < 0
        or not 0.1 <= args.interval <= 3600
        or not 1 <= args.sentences <= 1000
        or not 1 <= args.limit <= 1000
        or args.format not in FORMATS
        or args.layout not in {"auto", "plain", "exact"}
        or args.lang not in {"auto", "en", "eng"}
    ):
        raise ValueError("invalid processing limits or settings")
    if args.template:
        if not args.review or not args.batch or not args.output or not args.source:
            raise ValueError(
                "--template requires --review --batch, a folder, and --output <new-directory>"
            )
        from .templates import apply_folder

        accepted, exceptions = apply_folder(args.source, args.output, args.template)
        print(f"{accepted} records accepted, {exceptions} exceptions.")
        return 0
    if args.review:
        if not args.source or args.stdout or args.output:
            raise ValueError(
                "interactive review requires one local input and saves using its own export buttons"
            )
        from .review import review

        review(args.source, args.batch, args.layout, args.enhance)
        return 0
    if args.ocr_status:
        from .scan import _engine

        _engine()
        print("OCR ready · RapidOCR with bundled ONNX models")
        return 0
    if args.verify_manifest:
        failures = reports.verify_manifest(args.verify_manifest)
        if failures:
            print("\n".join("Failed: " + path for path in failures), file=sys.stderr)
            return 1
        print("Manifest verified.")
        return 0
    if args.search is not None:
        results = library.search(args.search, args.library, args.limit)
        if results:
            sys.stdout.write(
                reports.format_documents(results, args.format).rstrip() + "\n"
            )
        return 0
    if args.watch_folder:
        if not args.output_dir:
            raise ValueError("--watch-folder requires --output-dir")
        library.watch_folder(
            args.watch_folder,
            args.output_dir,
            lambda file: _from_options(args, file),
            recursive=args.recursive,
            once=args.once,
            interval=args.interval,
        )
        return 0
    if args.watch:
        from .desktop import watch_clipboard

        watch_clipboard(
            interval=args.interval,
            layout=args.layout,
            enhance=args.enhance,
            stdout=args.stdout,
        )
        return 0
    if args.source is None and not (
        args.stdin or args.screen or args.clipboard or args.auto
    ):
        raise ValueError(
            "provide a file or folder, or choose --stdin, --screen, --clipboard, or --auto"
        )
    if args.source is not None and (
        args.stdin or args.screen or args.clipboard or args.auto
    ):
        raise ValueError("choose either a source path or a capture mode")
    if args.manifest and (args.stdin or args.screen or args.clipboard or args.auto):
        raise ValueError("manifests require a persistent input file")
    if (
        args.output
        and args.manifest
        and args.output.resolve() == args.manifest.resolve()
    ):
        raise ValueError("use different paths for output and the manifest")
    if args.make_searchable:
        from .searchable import make_searchable

        if (
            not args.source
            or not args.output
            or Path(args.source).suffix.lower() != ".pdf"
        ):
            raise ValueError("--make-searchable requires a local PDF and --output")
        if args.range:
            raise ValueError("--make-searchable processes the complete PDF")
        source = Path(args.source)
        if args.manifest and args.manifest.resolve() == source.resolve():
            raise ValueError("choose a manifest path different from the input")
        make_searchable(source, args.output)
        if args.manifest:
            reports.manifest(args.manifest, [source], args.output)
        return 0

    with ExitStack() as stack:
        if args.stdin:
            files = [
                _stage(stack, documents.read_bounded(sys.stdin.buffer), args.stdin_name)
            ]
            names = [args.stdin_name or "stdin"]
        elif args.screen or args.clipboard or args.auto:
            from .desktop import clipboard_content, screen_region
            from .scan import recognize

            kind, value = (
                ("image", screen_region()) if args.screen else clipboard_content()
            )
            if args.clipboard and kind != "image":
                raise ValueError("--clipboard requires a clipboard image")
            if kind == "path" or (
                kind == "text"
                and args.auto
                and "\n" not in value
                and len(value) < 4096
                and Path(value).is_file()
            ):
                files = [Path(value)]
                names = [str(files[0])]
            else:
                text = (
                    recognize(
                        value,
                        layout=args.layout,
                        enhance=args.enhance,
                        language=args.lang,
                    )
                    if kind == "image"
                    else value
                )
                _deliver(
                    args,
                    reports.format_documents(
                        [("screen" if args.screen else "clipboard", text)],
                        args.format,
                        args.chunks,
                    ),
                    [],
                )
                return 0
        elif args.source.startswith("https://"):
            from .remote import fetch

            if args.manifest or args.index:
                raise ValueError(
                    "persistent manifests and indexing require local files"
                )
            data, name = fetch(args.source)
            files, names = [_stage(stack, data, name)], [args.source]
        else:
            files = library.input_files(Path(args.source).expanduser(), args.recursive)
            names = [str(file) for file in files]

        if args.index:
            changed = library.index_files(
                files, lambda file: _from_options(args, file), args.library
            )
            print(f"Updated {changed} documents.")
            return 0
        if args.compare and len(files) != 1:
            raise ValueError("--compare requires one primary input")
        inputs = files + ([args.compare] if args.compare else [])
        if args.manifest and args.manifest.resolve() in {
            path.resolve() for path in inputs
        }:
            raise ValueError("choose a manifest path different from the input")
        if args.jobs == 1 or len(files) == 1:
            extracted = [_from_options(args, file) for file in files]
        else:
            with ThreadPoolExecutor(max_workers=args.jobs) as pool:
                extracted = list(
                    pool.map(lambda file: _from_options(args, file), files)
                )
        result = list(zip(names, extracted))
        if (
            not args.inspect
            and not args.quality
            and not args.min_quality
            and not any(text.strip() for _, text in result)
        ):
            raise ValueError("no readable text found")
        if args.ai_ask is not None:
            if not args.ai_model:
                raise ValueError("--ai-ask requires --ai-model")
            if args.quality or args.min_quality or args.chunks or args.inspect:
                raise ValueError(
                    "--ai-ask cannot be combined with quality, chunks, or inspect"
                )
            if args.format not in {"text", "json"}:
                raise ValueError("--ai-ask supports text or json format")
            if args.ai_provider == "compatible" and not args.ai_url:
                raise ValueError("--ai-url is required for a cloud provider")
            from . import ai

            answer = ai.ask(
                result,
                args.ai_ask,
                provider=args.ai_provider,
                model=args.ai_model,
                url=args.ai_url or "http://127.0.0.1:11434",
                api_key=os.environ.get("CLIP_AI_KEY"),
            )
            output = (
                reports.json_output(answer)
                if args.format == "json"
                else ai.render(answer)
            )
            _deliver(args, output, inputs)
            return 0
        if args.sensitive or args.redact:
            result = reports.sensitive(result, args.sensitive_types, args.redact)
        elif args.summarize or args.ask is not None:
            result = [
                ("evidence", reports.intelligence(result, args.ask, args.sentences))
            ]
        elif args.compare:
            other = reports.compare(
                result[0], (str(args.compare), _from_options(args, args.compare))
            )
            result = [("comparison", other)]
        output_format = (
            "markdown"
            if args.smart and args.format == "text" and not args.quality
            else args.format
        )
        report = reports.quality(result) if args.quality or args.min_quality else None
        if args.quality:
            output = reports.render_quality(report, output_format)
        elif args.schema:
            from .structured import render

            output = render(args.schema, result, output_format)
        else:
            output = reports.format_documents(result, output_format, args.chunks)
        _deliver(args, output, inputs)
        if args.manifest:
            reports.manifest(args.manifest, inputs, args.output)
        if report and report["overall_score"] < args.min_quality:
            print(
                f'Quality {report["overall_score"]:.1f} is below {args.min_quality:.1f}.',
                file=sys.stderr,
            )
            return 3
        return 0


def main(argv=None):
    args = list(sys.argv[1:] if argv is None else argv)
    if args[:1] != ["--offline"]:
        return _main(args)
    previous = os.environ.get("CLIP_OFFLINE")
    os.environ["CLIP_OFFLINE"] = "1"
    try:
        return _main(args[1:])
    finally:
        if previous is None:
            os.environ.pop("CLIP_OFFLINE", None)
        else:
            os.environ["CLIP_OFFLINE"] = previous


def _main(argv):
    if os.name == "nt" and not os.environ.get("PYTHONIOENCODING"):
        for stream in (sys.stdout, sys.stderr):
            if hasattr(stream, "reconfigure"):
                stream.reconfigure(encoding="utf-8")
    cli = parser()
    if not argv:
        cli.print_help()
        return 0
    try:
        if argv[0] == "--convert-batch":
            from .batch_convert import main as batch_convert

            return batch_convert(argv[1:])
        if argv[0] in {"--convert", "convert"}:
            from .convert import main as convert_main

            return convert_main(argv[1:])
        if argv == ["--conversions"]:
            from .convert import formats

            print(formats())
            return 0
        args = cli.parse_args(argv)
        if args.convert or args.conversions:
            raise ValueError(
                "Use --convert INPUT to OUTPUT or --conversions as a standalone command"
            )
        if args.completion:
            from .completion import script

            flags = sorted(set(re.findall(r"(?<!\w)--[a-z][a-z-]*", cli.format_help())))
            print(script(args.completion, flags), end="")
            return 0
        return run(args)
    except KeyboardInterrupt:
        return 130
    except Exception as error:
        print(f"Clip Python: {error}", file=sys.stderr)
        return 1
