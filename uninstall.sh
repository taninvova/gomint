#!/bin/sh
# Removes the gomint binary that install.sh installed.
#
#   curl -fsSL https://raw.githubusercontent.com/taninvova/gomint/main/uninstall.sh | sh
#
# Environment:
#   GOMINT_BIN_DIR   where the binary was installed (default: ~/.local/bin)
set -eu

dest="${GOMINT_BIN_DIR:-$HOME/.local/bin}"
bin="$dest/gomint"

fail() { echo "gomint uninstall: $*" >&2; exit 1; }

if [ -f "$bin" ] || [ -L "$bin" ]; then
  rm -f "$bin" || fail "could not remove $bin"
  echo "Removed $bin"
else
  echo "gomint is not installed in $dest"
fi

# Point out a copy this script does not manage, e.g. one from 'go install'.
other="$(command -v gomint 2>/dev/null || true)"
if [ -n "$other" ] && [ "$other" != "$bin" ]; then
  echo "Another gomint is still on your PATH: $other"
  echo "Remove it with:  rm \"$other\""
fi
