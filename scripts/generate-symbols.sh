#!/bin/sh
# Runs the //go:generate lines of pkg/script/symbols/symbols.go, as
# `go generate ./pkg/script/...` does, but side by side.
set -eu
cd "$(dirname "$0")/../pkg/script/symbols"

# Each line is one job; a failure fails the whole.
sed -n 's|^//go:generate ||p' symbols.go | tr '\n' '\0' |
	xargs -0 -P "$(nproc 2>/dev/null || echo 4)" -I{} sh -c '{}'
