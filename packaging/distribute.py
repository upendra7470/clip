"""Build distribution files from the exact release assets, without publishing."""

import argparse
import hashlib
import json
from pathlib import Path
import re
import shutil
import subprocess
import tempfile

REPO = "https://github.com/upendra7470/clip"
DESCRIPTION = "Extract, recognize and convert documents locally"


def digest(asset):
    with asset.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def formula(dist, version, url):
    lines = ["class Clip < Formula", f'  desc "{DESCRIPTION}"',
             f'  homepage "{REPO}"', f'  version "{version}"', '  license "MIT"', ""]
    for system, condition in [("darwin", "macos"), ("linux", "linux")]:
        lines.append(f"  on_{condition} do")
        for arch, processor in [("arm64", "arm"), ("amd64", "intel")]:
            asset = dist / f"clip_{system}_{arch}"
            lines.extend([f"    on_{processor} do",
                          f'      url "{url}/{asset.name}", using: :nounzip',
                          f'      sha256 "{digest(asset)}"', "    end"])
        lines.append("  end")
    lines.extend(["", "  def install", '    bin.install Dir["clip_*"].fetch(0) => "clip"',
                  "  end", "", "  test do", '    assert_match version.to_s, shell_output("#{bin}/clip --version")',
                  "  end", "end", ""])
    (dist / "clip.rb").write_text("\n".join(lines), encoding="utf-8")


def winget(dist, version, url):
    asset = dist / "clip_windows_amd64.exe"
    common = {"PackageIdentifier": "Upendra.Clip", "PackageVersion": version,
              "ManifestVersion": "1.6.0"}
    manifests = {
        "": {"ManifestType": "version", "DefaultLocale": "en-US"},
        ".installer": {"ManifestType": "installer", "InstallerType": "portable",
                       "Commands": ["clip-ocr"],
                       "Installers": [{"Architecture": "x64", "InstallerUrl": f"{url}/{asset.name}",
                                       "InstallerSha256": digest(asset).upper()}]},
        ".locale.en-US": {"ManifestType": "defaultLocale", "PackageLocale": "en-US",
                          "Publisher": "Upendra", "PackageName": "Clip", "License": "MIT",
                          "PackageUrl": REPO, "ShortDescription": DESCRIPTION},
    }
    for suffix, fields in manifests.items():
        # JSON double-quoted scalars are also valid YAML and keep versions as strings.
        lines = []
        for key, value in (common | fields).items():
            if key == "Installers":
                lines.append("Installers:")
                for index, (name, item) in enumerate(value[0].items()):
                    indent = "  - " if index == 0 else "    "
                    lines.append(f"{indent}{name}: {json.dumps(item)}")
            else:
                lines.append(f"{key}: {json.dumps(value)}")
        (dist / f"Upendra.Clip{suffix}.yaml").write_text("\n".join(lines) + "\n", encoding="utf-8")


def debian(dist, version, arch):
    with tempfile.TemporaryDirectory() as folder:
        root = Path(folder)
        binary = root / "usr/bin/clip"
        binary.parent.mkdir(parents=True)
        shutil.copyfile(dist / f"clip_linux_{arch}", binary)
        binary.chmod(0o755)
        control = root / "DEBIAN/control"
        control.parent.mkdir()
        control.write_text(
            f"Package: clip-ocr\nVersion: {version}\nArchitecture: {arch}\n"
            "Maintainer: Upendra <upendra7470@users.noreply.github.com>\n"
            f"Homepage: {REPO}\nDescription: {DESCRIPTION}\n", encoding="utf-8")
        copyright_file = root / "usr/share/doc/clip-ocr/copyright"
        copyright_file.parent.mkdir(parents=True)
        shutil.copyfile(Path(__file__).resolve().parents[1] / "LICENSE", copyright_file)
        package = dist / f"clip-ocr_{version}_{arch}.deb"
        subprocess.run(["dpkg-deb", "--root-owner-group", "--build", "-Zgzip", "-z1", root, package], check=True)
        subprocess.run(["dpkg-deb", "--info", package], check=True)


def prepare(dist, tag):
    if not re.fullmatch(r"v[0-9]+\.[0-9]+\.[0-9]+", tag):
        raise ValueError("Expected a stable vMAJOR.MINOR.PATCH release.")
    version = tag[1:]
    url = f"{REPO}/releases/download/{tag}"
    formula(dist, version, url)
    winget(dist, version, url)
    for arch in ("amd64", "arm64"):
        debian(dist, version, arch)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("dist", type=Path)
    parser.add_argument("tag")
    args = parser.parse_args()
    prepare(args.dist, args.tag)
