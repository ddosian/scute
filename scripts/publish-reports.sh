#!/bin/sh
# Generate local, deterministic conformance and corpus reports.
#
# Usage:
#   scripts/publish-reports.sh [-out DIR] [-python PATH]
#
# Writes conformance-report.md and corpus-report.md into DIR (default:
# reports/). Neither report is committed: regenerate them on demand from the
# commit you are inspecting. Requires Go 1.24+, CPython 3.12+ (SCUTE_PYTHON,
# default python3) and clang. See docs/CONFORMANCE.md.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

out=reports
python=${SCUTE_PYTHON:-}

usage() {
	cat <<'EOF'
usage: scripts/publish-reports.sh [-out DIR] [-python PATH]

  -out DIR      directory for conformance-report.md and corpus-report.md
                (default: reports)
  -python PATH  CPython >= 3.12 interpreter (default: $SCUTE_PYTHON or python3)
EOF
}

while [ $# -gt 0 ]; do
	case "$1" in
	-out)
		[ $# -ge 2 ] || { usage >&2; exit 2; }
		out=$2
		shift 2
		;;
	-python)
		[ $# -ge 2 ] || { usage >&2; exit 2; }
		python=$2
		shift 2
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		echo "publish-reports: unknown argument: $1" >&2
		usage >&2
		exit 2
		;;
	esac
done

case "$out" in
"" | /)
	echo "publish-reports: refusing to use unsafe output directory: $out" >&2
	exit 2
	;;
esac

mkdir -p "$out"
conformance="$out/conformance-report.md"
corpus="$out/corpus-report.md"

if [ -n "$python" ]; then
	scripts/conformance-report.sh -python "$python" -out "$conformance"
	scripts/corpus-report.sh -python "$python" -out "$corpus"
else
	scripts/conformance-report.sh -out "$conformance"
	scripts/corpus-report.sh -out "$corpus"
fi

printf 'publish-reports: wrote %s and %s\n' "$conformance" "$corpus" >&2
