"""Check package metadata and that Debian ships the exact input binary."""

from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory

import yaml
from distribute import digest, prepare


with TemporaryDirectory() as folder:
    dist = Path(folder)
    for name in ["darwin_amd64", "darwin_arm64", "linux_amd64", "linux_arm64", "windows_amd64.exe"]:
        (dist / f"clip_{name}").write_bytes(name.encode())
    prepare(dist, "v6.0.0")
    for arch in ["amd64", "arm64"]:
        extract = dist / arch
        subprocess.run(["dpkg-deb", "-x", dist / f"clip-ocr_6.0.0_{arch}.deb", extract], check=True)
        assert digest(extract / "usr/bin/clip") == digest(dist / f"clip_linux_{arch}")
    formula = (dist / "clip.rb").read_text()
    assert all(digest(path) in formula for path in dist.glob("clip_*") if path.suffix != ".exe")
    data = yaml.safe_load((dist / "Upendra.Clip.installer.yaml").read_text())
    assert data["Installers"][0]["InstallerSha256"] == digest(dist / "clip_windows_amd64.exe").upper()
    assert data["Commands"] == ["clip-ocr"]
    assert len(list(dist.glob("*.yaml"))) == 3
