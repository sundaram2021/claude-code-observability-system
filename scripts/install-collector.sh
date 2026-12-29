#!/usr/bin/env bash
# Optional, manual companion install for the directory bundle. No network access.
set -eu
cd "$(dirname "$0")/.."
case "$OSTYPE" in
  linux*) os=linux ;;
  darwin*) os=darwin ;;
  msys*|cygwin*) os=windows ;;
  *) echo "Unsupported OS: $OSTYPE" >&2; exit 1 ;;
esac
case "$HOSTTYPE" in
  aarch64|arm64) arch=arm64 ;;
  x86_64|amd64) arch=amd64 ;;
  *) echo "Unsupported CPU: $HOSTTYPE" >&2; exit 1 ;;
esac
suffix=''
if [[ $os == windows ]]; then suffix=.exe; fi
src="bin/server-$os-$arch$suffix"
dest="${HOME:?}/.local/bin"
exe="$dest/claude-observe$suffix"
if [[ ! -f $src ]]; then echo "No bundled collector for $os/$arch" >&2; exit 1; fi
case "${1:-install}" in
  install|remove) action=${1:-install} ;;
  *) echo "Usage: bash scripts/install-collector.sh [install|remove]" >&2; exit 2 ;;
esac
if (( $# > 1 )); then echo "Unexpected arguments" >&2; exit 2; fi
checksum() {
  if command -v sha256sum >/dev/null; then
    sha256sum < "$1"
  else
    shasum -a 256 < "$1"
  fi
}
expected=$(awk -v f="$src" '{sub(/\r$/,"")} $2==f {print $1}' docs/checksums.sha256)
if [[ ! $expected =~ ^[0-9a-f]{64}$ ]]; then echo "Missing or invalid checksum for $src" >&2; exit 1; fi
if [[ -L $exe || ( -e $exe && ! -f $exe ) ]]; then
  echo "Refusing to change a link or special file at $exe" >&2; exit 1
fi
if [[ -f $exe ]]; then
  installed=$(checksum "$exe")
  if [[ ${installed%% *} != "$expected" ]]; then
    echo "Different file at $exe. Review it and move it aside manually before updating." >&2; exit 1
  fi
  if [[ $action == remove ]]; then
    rm -- "$exe"
    echo "Removed $exe. Settings and session history are unchanged."
    exit 0
  fi
elif [[ $action == remove ]]; then
  echo "No collector at $exe"
  exit 0
else
  mkdir -p "$dest"
  tmp=$(mktemp "$dest/.claude-observe.XXXXXXXX")
  trap 'rm -f -- "$tmp"' EXIT
  cp "$src" "$tmp"
  actual=$(checksum "$tmp")
  if [[ ${actual%% *} != "$expected" ]]; then echo "Checksum mismatch for $src" >&2; exit 1; fi
  chmod 0755 "$tmp"
  mv -n "$tmp" "$exe"
  if [[ -f $tmp ]]; then echo "Destination appeared during install. No replacement made." >&2; exit 1; fi
fi
echo "Verified $exe"
echo 'In the shell that launches Claude Code, run: export PATH="$HOME/.local/bin:$PATH"'
echo 'The first session configures local telemetry. To manage settings yourself, set OBS_CONFIGURE=0 before launch.'
