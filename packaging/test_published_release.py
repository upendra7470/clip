"""Smoke test the actual published release and its predecessor on a CI runner."""

import os
import platform
from pathlib import Path
import re
import subprocess
from tempfile import TemporaryDirectory

from docx import Document
from reportlab.pdfgen.canvas import Canvas


def run(*args, **kwargs):
    return subprocess.run(args, check=True, timeout=180, **kwargs)


def verify_version(binary, tag):
    result = run(binary, "--version", capture_output=True, text=True)
    if result.stdout.strip() != f"clip {tag}":
        raise RuntimeError(f"Expected clip {tag}, got {result.stdout.strip()}")


def main():
    previous, expected = (os.environ[key] for key in ("PREVIOUS_TAG", "EXPECTED_TAG"))
    if previous == expected or any(
        not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", tag)
        for tag in (previous, expected)
    ):
        raise ValueError("Supply two different stable release tags.")
    windows = os.name == "nt"
    os_name = {"Windows": "windows", "Darwin": "darwin", "Linux": "linux"}[
        platform.system()
    ]
    arch = {"amd64": "amd64", "x86_64": "amd64", "arm64": "arm64", "aarch64": "arm64"}[
        platform.machine().lower()
    ]
    asset = f"clip_{os_name}_{arch}" + (".exe" if windows else "")
    repo = os.environ["GITHUB_REPOSITORY"]
    with TemporaryDirectory() as directory:
        root = Path(directory)
        fresh = root / "fresh"
        old = root / "previous"
        old.mkdir()
        env = dict(os.environ, CLIP_INSTALL_DIR=str(fresh))
        env.pop("CLIP_PYTHON", None)
        if windows:
            run(
                "powershell",
                "-NoProfile",
                "-ExecutionPolicy",
                "Bypass",
                "-File",
                "install.ps1",
                env=env,
            )
        else:
            run("sh", "install.sh", env=env)
        verify_version(fresh / ("clip-ocr.exe" if windows else "clip"), expected)
        run(
            "gh",
            "release",
            "download",
            previous,
            "--repo",
            repo,
            "--pattern",
            asset,
            "--dir",
            old,
        )
        binary = old / asset
        run(
            "gh",
            "attestation",
            "verify",
            binary,
            "--repo",
            repo,
            "--signer-workflow",
            f"{repo}/.github/workflows/release.yml",
        )
        binary.chmod(0o755)
        verify_version(binary, previous)
        run(binary, "update", env=env)
        verify_version(binary, expected)
        check = run(binary, "doctor", "--fix", env=env, capture_output=True, text=True)
        if "(bundled," not in check.stdout:
            raise RuntimeError("Expected a bundled conversion engine after upgrade.")
        source, target = root / "sample.pdf", root / "sample.docx"
        canvas = Canvas(str(source))
        canvas.drawString(40, 760, "Clip upgrade conversion works")
        canvas.save()
        run(binary, "--convert", source, "to", target, env=env)
        if not any(
            "Clip upgrade conversion works" in p.text
            for p in Document(target).paragraphs
        ):
            raise RuntimeError(
                "The upgraded binary failed to convert the smoke-test document."
            )


if __name__ == "__main__":
    main()
