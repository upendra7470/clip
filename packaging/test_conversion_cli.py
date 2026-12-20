"""Cross-platform smoke test of Go CLI -> Python engines -> saved DOCX."""

import argparse
import os
from pathlib import Path
import subprocess
import sys
import tempfile
from docx import Document
from reportlab.pdfgen.canvas import Canvas

ROOT = Path(__file__).resolve().parents[1]

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("--binary", type=Path, help="test an existing release candidate")
parser.add_argument("--bundled", action="store_true")
args = parser.parse_args()

with tempfile.TemporaryDirectory() as folder:
    folder = Path(folder)
    executable = folder / ('clip-convert.exe' if os.name == 'nt' else 'clip-convert')
    if args.binary:
        executable = args.binary.resolve(strict=True)
    else:
        subprocess.run(
            ['go', 'build', '-o', str(executable), './cmd/clip'], cwd=ROOT, check=True
        )
    source, target = folder / 'jntuh exam.pdf', folder / 'jntuh exam.docx'
    canvas = Canvas(str(source))
    canvas.drawString(50, 750, 'JNTUH conversion works')
    canvas.save()
    environment = dict(os.environ, CLIP_PYTHON=sys.executable)
    if args.bundled:
        environment.pop("CLIP_PYTHON", None)
        environment.pop("PYTHONPATH", None)
        environment["PATH"] = str(folder)
        environment["CLIP_OFFLINE"] = "1"
    doctor = subprocess.run(
        [str(executable), "doctor", "--fix"],
        env=environment,
        check=True,
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
    )
    if "Conversion: ready" not in doctor.stdout or (args.bundled and "(bundled," not in doctor.stdout):
        raise RuntimeError(doctor.stdout)
    subprocess.run(
        [str(executable), '--convert', str(source), 'to', str(target)],
        env=environment,
        check=True,
    )
    assert 'JNTUH conversion works' in '\n'.join(
        p.text for p in Document(target).paragraphs
    )
    previous = target.read_bytes()
    repeat = subprocess.run(
        [str(executable), '--convert', str(source), 'to', str(target)], env=environment
    )
    assert repeat.returncode != 0 and target.read_bytes() == previous
    subprocess.run([str(executable), '--conversions'], env=environment, check=True)
