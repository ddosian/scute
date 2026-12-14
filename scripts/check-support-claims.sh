#!/bin/sh
# Audit that every supported row in docs/LANGUAGE_SUPPORT.md cites evidence
# that exists in the repository.
#
# Usage:
#   scripts/check-support-claims.sh [-root DIR] [-doc FILE]
#
# Supported statuses ("Tested...", "Fully supported...") require at least one
# comma-separated, backticked evidence reference in the Native backend status
# table. See the "Support-claim audit" section of docs/LANGUAGE_SUPPORT.md.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

exec go run ./scripts/support-audit "$@"
