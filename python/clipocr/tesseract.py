"""Optional offline OCR for scripts outside the bundled model."""

from io import BytesIO
import os
from pathlib import Path
import shutil
import subprocess
import sys

LANGUAGES = {
    "te": "tel", "tel": "tel", "eng+tel": "eng+tel", "en+te": "eng+tel",
    "tel+eng": "eng+tel", "hi": "hin", "hin": "hin", "ta": "tam",
    "tam": "tam", "kn": "kan", "kan": "kan",
}


def words(image, language):
    from .scan import Word

    executable = shutil.which("tesseract")
    if not executable or not Path(executable).is_absolute():
        raise ValueError(f"Install Tesseract with {language} language data before scanning.")
    data = BytesIO()
    image.save(data, format="PNG")
    env = os.environ.copy()
    if getattr(sys, "frozen", False) and sys.platform.startswith("linux"):
        # Use system libraries for the external binary.
        env["LD_LIBRARY_PATH"] = env.get("LD_LIBRARY_PATH_ORIG", "")
    result = subprocess.run(
        [executable, "stdin", "stdout", "-l", language, "--psm", "6", "tsv"],
        input=data.getvalue(), capture_output=True, timeout=60, env=env,
    )
    diagnostics = result.stderr.decode("utf-8", errors="replace")
    if result.returncode or "Failed loading language" in diagnostics:
        raise ValueError(f"Check {language} data with tesseract --list-langs.")
    found = []
    for row in result.stdout.decode("utf-8").splitlines():
        fields = row.split("\t", 11)
        if len(fields) != 12 or fields[0] != "5" or not fields[11].strip():
            continue
        x, y, width, height = map(int, fields[6:10])
        found.append(Word(fields[11], (x, y, x + width, y + height), float(fields[10]) / 100))
    return found
