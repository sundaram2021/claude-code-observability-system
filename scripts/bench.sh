#!/usr/bin/env bash
# Linux. Use a fresh collector and disposable config for each measurement.
set -eu
server=$1
shift
dir=$(mktemp -d)
export HOME=$dir CLAUDE_CONFIG_DIR="$dir/.claude" HOST=127.0.0.1 PORT=38640
"$server" >"$dir/server.log" 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; wait "$pid" || true; rm -rf "$dir"' EXIT
for i in {1..100}; do
  if ! kill -0 "$pid" 2>/dev/null; then cat "$dir/server.log" >&2; exit 1; fi
  if curl -fsS "http://127.0.0.1:$PORT/api/v1/metrics" >/dev/null 2>&1; then break; fi
  sleep .02
done
if ! kill -0 "$pid" 2>/dev/null || ! curl -fsS "http://127.0.0.1:$PORT/api/v1/metrics" >/dev/null; then
  cat "$dir/server.log" >&2
  exit 1
fi
echo "CPU ticks/second: $(getconf CLK_TCK)"
"$@" -pid="$pid"
