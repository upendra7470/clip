"""Convert several files independently and report which ones failed."""

import argparse
from pathlib import Path
import sys

from .convert import TARGETS, convert


def main(args):
    parser = argparse.ArgumentParser(prog="clip --convert-batch")
    parser.add_argument(
        "--format", required=True, choices=sorted(ext[1:] for ext in TARGETS)
    )
    parser.add_argument("--output-dir", required=True, type=Path)
    parser.add_argument("--mode", choices=["fast", "balanced", "layout"], default="balanced")
    parser.add_argument("--report", action="store_true")
    parser.add_argument("--lang", default="auto")
    parser.add_argument("inputs", nargs="+", type=Path)
    options = parser.parse_args(args)
    directory = options.output_dir.expanduser()
    if not directory.is_dir():
        parser.error("The output directory must already exist.")

    failed = []
    completed = 0
    for index, source in enumerate(options.inputs, 1):
        print(f"[{index}/{len(options.inputs)}] {source}", file=sys.stderr, flush=True)
        try:
            paths = convert(
                source, directory / f"{source.stem}.{options.format}",
                mode=options.mode, report=options.report, language=options.lang,
            )
        except KeyboardInterrupt:
            print(
                f"Cancelled. {completed} succeeded, {len(failed)} failed.",
                file=sys.stderr,
            )
            return 130
        except Exception as error:
            failed.append((source, str(error)))
        else:
            completed += 1
            for path in paths:
                print(f"Saved: {path}", flush=True)

    print(f"{completed} succeeded, {len(failed)} failed.", file=sys.stderr)
    for source, error in failed:
        print(f"Failed: {source}: {error}", file=sys.stderr)
    return 1 if failed else 0
