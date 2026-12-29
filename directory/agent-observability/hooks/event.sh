#!/usr/bin/env bash
# End each command with a comment so Git Bash can also read CRLF checkouts.
type -P claude-observe >/dev/null && exec claude-observe hook  # Forward stdin unchanged.
printf '%s\n' '{}'  # Collector missing.
