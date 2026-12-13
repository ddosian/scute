#!/bin/sh
# Generate Scute's deterministic CPython conformance report.
#
# Usage:
#   scripts/conformance-report.sh [-python PATH] [-out FILE] [-root DIR]
#
# Requires Go 1.24+ and CPython 3.12+ (SCUTE_PYTHON, default python3). Producing
# native fixtures also requires clang. See docs/CONFORMANCE.md.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

exec go run ./scripts/conformance-report "$@"
