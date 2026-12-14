#!/bin/sh
# Generate Scute's deterministic real-world corpus report.
#
# Usage:
#   scripts/corpus-report.sh [-python PATH] [-out FILE] [-root DIR]
#
# Requires Go 1.24+, CPython 3.12+ (SCUTE_PYTHON, default python3) and clang.
# See docs/CONFORMANCE.md and docs/PHASE7_REPORT.md.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

exec go run ./scripts/corpus-report "$@"
