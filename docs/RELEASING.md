# Releasing Clip

Before tagging v5.0, confirm the main-branch CI and File Conversion checks passed on the commit you intend to release. The Release workflow builds the official binaries, runs OCR and conversion against each release binary, then publishes the assets with checksums and provenance.

Once the release appears as Latest, run **Published release smoke test** with the previous published tag and the new tag. It checks a fresh install and an upgrade on Linux, macOS, and Windows, then converts a PDF using the upgraded binary. Record the workflow URL with the release verification.
