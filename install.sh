#!/bin/sh
set -eu

repo="upendra7470/clip"
install_dir="${CLIP_INSTALL_DIR:-$HOME/.local/bin}"

case "$(uname -s)" in
  Linux) os=linux ;;
  Darwin) os=darwin ;;
  *) echo "Clip supports Windows, macOS, and Linux." >&2; exit 1 ;;
esac

case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "Unsupported processor: $(uname -m)" >&2; exit 1 ;;
esac

if ! mkdir -p "$install_dir" || [ ! -w "$install_dir" ]; then
  echo "Cannot write to $install_dir. Choose a directory you own with CLIP_INSTALL_DIR." >&2
  exit 1
fi
install_dir=$(cd -P "$install_dir" && pwd)
destination="$install_dir/clip"
if [ -d "$destination" ]; then
  echo "Cannot install Clip: $destination is a directory." >&2
  exit 1
fi
asset="clip_${os}_${arch}"
release_url="https://github.com/$repo/releases/latest/download"
tmp=$(mktemp "$install_dir/.clip-install.XXXXXX")
checksums=
trap 'rm -f "$tmp"; if [ -n "$checksums" ]; then rm -f "$checksums"; fi' EXIT
trap 'exit 1' HUP INT TERM
checksums=$(mktemp "$install_dir/.clip-checksums.XXXXXX")

curl --fail --location --retry 3 --progress-bar "$release_url/$asset" --output "$tmp"
curl --fail --location --retry 3 --silent --show-error "$release_url/checksums.txt" --output "$checksums"
expected=$(awk -v asset="$asset" '$2 == asset { print $1 }' "$checksums")
case "$expected" in
  [0-9a-fA-F][0-9a-fA-F]*) ;;
  *) echo "Release checksum for $asset is missing or invalid." >&2; exit 1 ;;
esac
if command -v sha256sum >/dev/null 2>&1; then
  actual=$(sha256sum "$tmp" | awk '{ print $1 }')
elif command -v shasum >/dev/null 2>&1; then
  actual=$(shasum -a 256 "$tmp" | awk '{ print $1 }')
else
  echo "A built-in SHA-256 tool (sha256sum or shasum) is required." >&2
  exit 1
fi
if [ "$(printf '%s' "$actual" | tr 'A-F' 'a-f')" != "$(printf '%s' "$expected" | tr 'A-F' 'a-f')" ]; then
  echo "Checksum verification failed for $asset; installation aborted." >&2
  exit 1
fi
if ! gh attestation verify "$tmp" --repo "$repo" --signer-workflow "$repo/.github/workflows/release.yml"; then
  echo "Clip provenance verification failed. Install a current GitHub CLI and run gh auth login before retrying." >&2
  exit 1
fi
chmod 755 "$tmp"
mv "$tmp" "$destination"
if [ ! -f "$destination" ] || [ ! -x "$destination" ]; then
  echo "Clip was not installed as an executable file at $destination." >&2
  exit 1
fi

echo "Clip installed at $install_dir/clip"
case ":$PATH:" in
  *":$install_dir:"*) ;;
  *) echo "Add $install_dir to PATH, then run: clip --version" ;;
esac
