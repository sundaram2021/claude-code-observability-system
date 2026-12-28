#!/usr/bin/env bash
# Rebuild the plugin's embedded server and static UI without a C toolchain.
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p bin
for target in linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64; do
  export GOOS="${target%/*}" GOARCH="${target#*/}" CGO_ENABLED=0
  output="bin/server-$GOOS-$GOARCH"
  if [[ $GOOS == windows ]]; then output+=.exe; fi
  go build -buildvcs=false -trimpath -ldflags="-s -w" -o "$output" ./cmd/server
done
cp bin/server-windows-amd64.exe bin/server.exe
