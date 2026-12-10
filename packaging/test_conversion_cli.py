"""Cross-platform smoke test of Go CLI -> Python engines -> saved DOCX."""
import os
from pathlib import Path
import subprocess
import sys
import tempfile
from docx import Document
from reportlab.pdfgen.canvas import Canvas

ROOT = Path(__file__).resolve().parents[1]

with tempfile.TemporaryDirectory() as folder:
    folder = Path(folder)
    executable = folder / ('clip-convert.exe' if os.name == 'nt' else 'clip-convert')
    subprocess.run(['go', 'build', '-o', str(executable), './cmd/clip'], cwd=ROOT, check=True)
    source, target = folder / 'jntuh exam.pdf', folder / 'jntuh exam.docx'
    canvas = Canvas(str(source))
    canvas.drawString(50, 750, 'JNTUH conversion works')
    canvas.save()
    environment = dict(os.environ, CLIP_PYTHON=sys.executable)
    subprocess.run([str(executable), '--convert', str(source), 'to', str(target)], env=environment, check=True)
    assert 'JNTUH conversion works' in '\n'.join(p.text for p in Document(target).paragraphs)
    previous = target.read_bytes()
    repeat = subprocess.run([str(executable), '--convert', str(source), 'to', str(target)], env=environment)
    assert repeat.returncode != 0 and target.read_bytes() == previous
    subprocess.run([str(executable), '--conversions'], env=environment, check=True)
