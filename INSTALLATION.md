# Installing Clip

The shell and PowerShell installers verify GitHub build provenance before installing. Install a current [GitHub CLI](https://cli.github.com/) and sign in with `gh auth login` before running either script.

Official Clip releases are self-contained. You do not need to install an OCR engine, PDF renderer, language runtime, package manager, or clipboard utility.

## One-command install

### macOS and Linux

```sh
installer=$(mktemp) &&
curl -fsSL -o "$installer" https://raw.githubusercontent.com/upendra7470/clip/main/install.sh &&
sh "$installer"
status=$?
rm -f "${installer:-}"
(exit "$status")
```

The installer detects the operating system and CPU, downloads the matching binary, and installs it as `~/.local/bin/clip`. Override the destination when needed:

```sh
installer=$(mktemp) &&
curl -fsSL -o "$installer" https://raw.githubusercontent.com/upendra7470/clip/main/install.sh &&
CLIP_INSTALL_DIR=/usr/local/bin sh "$installer"
status=$?
rm -f "${installer:-}"
(exit "$status")
```

If `~/.local/bin` is not already on `PATH`, add this line to `~/.zshrc` or `~/.bashrc`:

```sh
export PATH="$HOME/.local/bin:$PATH"
```

### Windows x64

Run this one command from Command Prompt or PowerShell. It uses the Windows PowerShell already included with Windows.

```bat
powershell.exe -NoProfile -NonInteractive -Command "(Invoke-WebRequest -UseBasicParsing -ErrorAction Stop 'https://raw.githubusercontent.com/upendra7470/clip/main/install.ps1').Content | Invoke-Expression"
```

The command uses built-in Windows PowerShell and runs non-interactively. It verifies the SHA-256 checksum, installs `clip-ocr.exe` in `%USERPROFILE%\.local\bin`, adds the directory to your user `PATH`, and prints the installed version. This uses the current user’s install directory and needs no administrator privileges.

Close and reopen your terminal application to pick up the PATH change. From either shell, run:

```bat
clip-ocr --version
clip-ocr --ocr-status
```

If the current terminal still has the old PATH, use the installed path. In Command Prompt, run `"%USERPROFILE%\.local\bin\clip-ocr.exe" --version`. In PowerShell, run `& "$HOME\.local\bin\clip-ocr.exe" --version`.

Existing Windows users can run the installer again to get the `clip-ocr` command. Windows supplies its own `clip.exe`, so use `clip-ocr` to select the OCR tool.

## Verify on macOS and Linux

```sh
clip --version
clip --ocr-status
```

The OCR status should report that image and scanned-PDF OCR are ready.

## Update Clip

After installing a release that includes the updater, use:

```sh
clip update
clip update --enable
clip update --status
clip update --disable
```

`clip update` checks GitHub immediately and applies a newer stable release when one is available. `clip update --status` shows the installed version, the last recorded check time, and its outcome. With automatic updates enabled, normal Clip commands can start a background check once every 24 hours. Starting with Clip v4.1.0, the updater verifies the Sigstore attestation for the SHA-256 checksums published by Clip’s release workflow. It then verifies the matching executable against its checksum before installing it. The install directory must be writable by your user.

On Windows, use `clip-ocr update` with the same options. Windows may retain a `.clip-previous` backup until the next update.

If your current Clip release predates the updater, run the installer above once after a release containing the updater is published.

## Diagnose or reverse an update

Use `clip doctor` to compare the running executable with the one on PATH.
A merged change, Git tag or Python package install does not upgrade the CLI.
Check the published release and `clip update --status` before reinstalling.

For official builds with the embedded converter, `clip doctor --fix` extracts
and verifies the engine under the user cache. The installer and updater
replace the CLI and its embedded converter as a single file. After an upgrade
with the new updater, `clip update --disable` followed by `clip rollback`
downloads and verifies the previous version recorded for that executable.
This needs network access and the original release assets. It cannot undo a
manual installation or a package-manager upgrade.

The cache lives under `~/Library/Caches/clip` on macOS,
`$XDG_CACHE_HOME/clip` (typically `~/.cache/clip`) on Linux and
`%LocalAppData%\clip` on Windows. With Clip closed, remove the
`extractions` subdirectory to clear cached text or `engines` to reclaim
disk space from old converters. The next conversion recreates its engine.

## Direct download

Download one file from [GitHub Releases](https://github.com/upendra7470/clip/releases/latest):

| System | File |
|---|---|
| Windows x64 | `clip_windows_amd64.exe` |
| macOS Apple Silicon | `clip_darwin_arm64` |
| macOS Intel | `clip_darwin_amd64` |
| Linux x64 | `clip_linux_amd64` |
| Linux ARM64 | `clip_linux_arm64` |

Rename it to `clip` (`clip-ocr.exe` on Windows), make it executable on macOS/Linux with `chmod +x clip`, and place it in a directory on `PATH`. Compare its SHA-256 hash with the release's `checksums.txt` before running it in security-sensitive environments.

## Build from source

Source builds require Go 1.26 or newer:

```sh
git clone https://github.com/upendra7470/clip.git
cd clip
go test ./...
go build -o clip ./cmd/clip
```

The GitHub release workflow additionally compiles the native OCR engine for each target and embeds the pinned models. For that reason, use an official release when you need the zero-dependency OCR package.

## Uninstall

macOS or Linux:

```sh
rm "$HOME/.local/bin/clip"
```

Windows PowerShell:

```powershell
Remove-Item "$HOME\.local\bin\clip-ocr.exe"
```
