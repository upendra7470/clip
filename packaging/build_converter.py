"""Freeze Clip's converter for the host and stage it for go:embed."""

import os
from pathlib import Path
import shutil
import subprocess
import sys


def build():
    root = Path(__file__).resolve().parents[1]
    work = root / "build" / "converter"
    work.mkdir(parents=True, exist_ok=True)
    environment = os.environ.copy()
    if sys.platform.startswith("linux"):
        environment["LD_LIBRARY_PATH"] = os.pathsep.join(
            filter(None, [str(Path(sys.base_prefix) / "lib"), environment.get("LD_LIBRARY_PATH")])
        )
    subprocess.run(
        [
            sys.executable, "-m", "PyInstaller", "--onefile", "--noconfirm",
            "--specpath", str(work), "--distpath", str(work / "dist"),
            "--workpath", str(work / "work"), "--collect-all", "rapidocr_onnxruntime",
            "--collect-all", "pypdfium2_raw", "--collect-data", "reportlab",
            str(root / "packaging" / "converter.py"),
        ],
        cwd=root, env=environment, check=True,
    )
    binary = work / "dist" / ("converter.exe" if os.name == "nt" else "converter")
    subprocess.run([binary, "--conversions"], check=True, timeout=120)
    shutil.copyfile(binary, root / "internal" / "converter" / "engine.bin")


if __name__ == "__main__":
    build()
