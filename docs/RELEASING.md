# Releasing Clip

Before tagging v5.0, confirm the main-branch CI and File Conversion checks passed on the commit you intend to release. The Release workflow builds the official binaries, runs OCR and conversion against each release binary, then publishes the assets with checksums and provenance.

Once the release appears as Latest, run **Published release smoke test** with the previous published tag and the new tag. It checks a fresh install and an upgrade on Linux, macOS, and Windows, then converts a PDF using the upgraded binary. Record the workflow URL with the release verification.

## Package distribution

Release builds freeze the converter before the Go build. Verify the resulting
binary on a machine without a Clip Python installation. The workflow produces
a formula, three WinGet manifests, and amd64 and arm64 Debian packages from
the same binaries before creating the signed checksum list.

1. Run the published-release smoke workflow with the preceding and new tag.
2. Test `clip.rb` in the Homebrew tap as `Formula/clip.rb` and run
   `brew test upendra7470/tap/clip` before publishing the tap change.
3. Place the three YAML files together, run `winget validate --manifest .`
   on Windows and submit the version directory to the WinGet community index.
4. Verify the Debian package checksum and install the matching local file
   with `sudo apt install ./clip-ocr_VERSION_amd64.deb`. A short package
   name requires an independently hosted and signed APT repository.

The workflow publishes release assets only. Keep package-manager installations
on their manager's upgrade path. Do not run the self-updater with sudo.
