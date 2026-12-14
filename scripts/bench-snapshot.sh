#!/bin/sh
# Record and compare versioned Scute benchmark snapshots.
#
# Usage:
#   scripts/bench-snapshot.sh record [-out FILE] [-from FILE] [-bench RE]
#                                    [-benchtime DURATION] [-count N]
#   scripts/bench-snapshot.sh compare [-base FILE] [-new FILE] [-threshold PCT]
#                                     [-fail-on-regression] [-out FILE]
#
# `record` runs the existing Go benchmarks with -benchmem unless -from parses
# already captured `go test -bench` output. `compare` renders a deterministic
# Markdown regression table and is informational unless -fail-on-regression.
# See docs/PERFORMANCE_TRACKING.md.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

exec go run ./scripts/bench-snapshot "$@"
