"""Build and check a standalone Clip Editor bundle for the current platform."""

import os
import platform
from pathlib import Path
import shutil
import subprocess
import sys


ROOT = Path(__file__).resolve().parents[1]


def build():
    system = platform.system().lower()
    architecture = {"amd64": "x64", "x86_64": "x64", "aarch64": "arm64"}.get(
        platform.machine().lower(), platform.machine().lower()
    )
    build_env = os.environ.copy()
    if system == "linux":
        libraries = [str(Path(sys.base_prefix) / "lib")]
        if build_env.get("LD_LIBRARY_PATH"):
            libraries.append(build_env["LD_LIBRARY_PATH"])
        build_env["LD_LIBRARY_PATH"] = os.pathsep.join(libraries)
    subprocess.run(
        [
            sys.executable,
            "-m",
            "PyInstaller",
            "--noconfirm",
            "--windowed",
            "--name",
            "Clip Editor",
            "--specpath",
            str(ROOT / "build"),
            "--workpath",
            str(ROOT / "build" / "editor"),
            "--distpath",
            str(ROOT / "dist" / "editor"),
            "--osx-bundle-identifier",
            "io.github.upendra7470.clip-editor",
            "--collect-all",
            "rapidocr_onnxruntime",
            "--collect-data",
            "reportlab",
            str(ROOT / "packaging" / "clip_editor.py"),
        ],
        cwd=ROOT,
        env=build_env,
        check=True,
    )
    destination = ROOT / "dist" / "editor"
    if system == "darwin":
        name = "Clip Editor.app"
        executable = destination / name / "Contents" / "MacOS" / "Clip Editor"
    else:
        name = "Clip Editor"
        binary = "Clip Editor.exe" if system == "windows" else "Clip Editor"
        executable = destination / name / binary
    subprocess.run([str(executable), "--check-install"], check=True, timeout=90)
    if system == "linux" and os.environ.get("DISPLAY"):
        subprocess.run([str(executable), "--check-window"], check=True, timeout=30)
    archive = "zip" if system == "windows" else "gztar"
    shutil.make_archive(
        str(ROOT / "dist" / f"clip-editor-{system}-{architecture}"),
        archive,
        root_dir=destination,
        base_dir=name,
    )


if __name__ == "__main__":
    build()
