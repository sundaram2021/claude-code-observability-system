#!/usr/bin/env bash
set -eu
cd "$(dirname "$0")/.."
mkdir -p bin
for target in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64 windows-amd64; do
  export GOOS="${target%-*}" GOARCH="${target#*-}" CGO_ENABLED=0
  file=bin/server-$target
  if [ "$GOOS" = windows ]; then file="$file.exe"; fi
  go build -trimpath -buildvcs=false -ldflags="-s -w" -o "$file" ./cmd/server
  if [ "$GOOS" = windows ]; then cp "$file" bin/server.exe; fi
done
