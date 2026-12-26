#!/bin/sh
# Installs the gomint binary from a GitHub release.
#
#   curl -fsSL https://raw.githubusercontent.com/taninvova/gomint/main/install.sh | sh
#
# Environment:
#   GOMINT_VERSION   release tag to install (default: latest)
#   GOMINT_BIN_DIR   where to put the binary (default: ~/.local/bin)
set -eu

repo="${GOMINT_REPO:-https://github.com/taninvova/gomint}"
version="${GOMINT_VERSION:-latest}"
dest="${GOMINT_BIN_DIR:-$HOME/.local/bin}"

fail() { echo "gomint install: $*" >&2; exit 1; }

command -v curl >/dev/null 2>&1 || fail "curl is required"

case "$(uname -s)" in
  Linux)  os=linux ;;
  Darwin) os=darwin ;;
  *) fail "unsupported system $(uname -s); on Windows download gomint-windows-amd64.exe from $repo/releases" ;;
esac
case "$(uname -m)" in
  x86_64|amd64)  arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) fail "unsupported CPU $(uname -m)" ;;
esac

if [ "$version" = latest ]; then
  base="$repo/releases/latest/download"
else
  base="$repo/releases/download/$version"
fi
file="gomint-$os-$arch"

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

echo "Downloading gomint $version ($os/$arch)..."
curl -fsSL -o "$tmp/$file" "$base/$file" \
  || fail "download failed: $base/$file"

# Verify the download against the release's checksums when a SHA-256 tool exists.
if command -v sha256sum >/dev/null 2>&1; then
  sum="$(sha256sum "$tmp/$file" | cut -d ' ' -f 1)"
elif command -v shasum >/dev/null 2>&1; then
  sum="$(shasum -a 256 "$tmp/$file" | cut -d ' ' -f 1)"
else
  sum=""
fi
if [ -n "$sum" ]; then
  curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt" \
    || fail "could not download checksums.txt"
  want="$(sed -n "s/^\([0-9a-f]*\)  $file\$/\1/p" "$tmp/checksums.txt")"
  [ -n "$want" ] || fail "no checksum listed for $file"
  [ "$sum" = "$want" ] || fail "checksum mismatch for $file"
else
  echo "Warning: no sha256sum or shasum found; skipping the checksum check" >&2
fi

mkdir -p "$dest"
chmod +x "$tmp/$file"
mv "$tmp/$file" "$dest/gomint"
echo "Installed $dest/gomint ($("$dest/gomint" version 2>/dev/null || echo "$version"))"

case ":$PATH:" in
  *":$dest:"*) ;;
  *) echo "Add it to your PATH:  export PATH=\"\$PATH:$dest\"" ;;
esac
