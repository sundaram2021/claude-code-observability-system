#!/usr/bin/env bash
# End each command with a comment so Git Bash can also read CRLF checkouts.
type -P claude-observe >/dev/null && exec claude-observe hook  # Forward stdin unchanged.
printf '%s\n' '{"systemMessage":"Observability is inactive. Install the claude-observe collector and restart Claude Code with it on PATH. See the plugin README."}'  # Collector missing.
