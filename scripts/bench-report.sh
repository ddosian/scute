#!/bin/sh
# Render a Markdown performance table from Go benchmark output.
#
# This script only consumes measurements that already exist. It never runs a
# benchmark, estimates a number or fills a gap. Phase 8 owns the benchmark
# suite; until it lands there is no historical performance data to report.
#
# Usage:
#   scripts/bench-report.sh [-in FILE] [-out FILE]
#
#   -in   Go benchmark output (default: benchmarks/latest.txt; - reads stdin)
#   -out  Markdown file (default: - for standard output)
#
# Input format is the output of: go test -bench . -benchmem ./...
# See docs/PERFORMANCE_TRACKING.md.

set -eu

input=benchmarks/latest.txt
out=-

usage() {
	cat <<'EOF'
usage: scripts/bench-report.sh [-in FILE] [-out FILE]

  -in FILE   Go benchmark output (default: benchmarks/latest.txt; - = stdin)
  -out FILE  Markdown output (default: - = stdout)
EOF
}

while [ $# -gt 0 ]; do
	case "$1" in
	-in)
		[ $# -ge 2 ] || { usage >&2; exit 2; }
		input=$2
		shift 2
		;;
	-out)
		[ $# -ge 2 ] || { usage >&2; exit 2; }
		out=$2
		shift 2
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		echo "bench-report: unknown argument: $1" >&2
		usage >&2
		exit 2
		;;
	esac
done

tmp=$(mktemp "${TMPDIR:-/tmp}/scute-bench.XXXXXX")
prog=$(mktemp "${TMPDIR:-/tmp}/scute-bench-awk.XXXXXX")
trap 'rm -f "$tmp" "$prog"' EXIT HUP INT TERM

cat >"$prog" <<'AWK'
function record(   i, ns, bytes, allocs, iters) {
	ns = "-"; bytes = "-"; allocs = "-"; iters = "-"
	for (i = 2; i <= NF; i++) {
		if ($i == "ns/op") ns = $(i - 1)
		if ($i == "B/op") bytes = $(i - 1)
		if ($i == "allocs/op") allocs = $(i - 1)
		if (i == 2) iters = $2
	}
	print $1 "|" iters "|" ns "|" bytes "|" allocs
}
/^Benchmark[^ ]*[ \t]+[0-9]+[ \t]+/ { record() }
AWK

have_input=1
if [ "$input" != "-" ] && [ ! -f "$input" ]; then
	have_input=0
fi

if [ "$have_input" -eq 1 ]; then
	if [ "$input" = "-" ]; then
		awk -f "$prog" >"$tmp"
	else
		awk -f "$prog" "$input" >"$tmp"
	fi
	LC_ALL=C sort -t'|' -k1,1 "$tmp" -o "$tmp"
fi

emit() {
	cat <<'EOF'
# Scute performance report

Measurements are copied verbatim from benchmark output. This file is generated
tooling output, not a compatibility or performance claim; see
`docs/PERFORMANCE_TRACKING.md` for the policy.

EOF
	if [ "$have_input" -eq 0 ]; then
		printf 'No benchmark input found at `%s`.\n\n' "$input"
		printf 'Nothing is reported: Phase 8 owns the benchmark suite, and this script never invents measurements.\n'
		return
	fi

	if [ ! -s "$tmp" ]; then
		printf 'No parseable Go benchmark records found in `%s`.\n' "$input"
		return
	fi

	printf 'Source: `%s`\n\n' "$input"
	printf '| Benchmark | Iterations | ns/op | B/op | allocs/op |\n'
	printf '|-----------|-----------:|------:|-----:|----------:|\n'
	while IFS='|' read -r name iters ns bytes allocs; do
		printf '| `%s` | %s | %s | %s | %s |\n' "$name" "$iters" "$ns" "$bytes" "$allocs"
	done <"$tmp"
}

if [ "$out" = "-" ]; then
	emit
else
	emit >"$out"
	echo "bench-report: wrote $out" >&2
fi
