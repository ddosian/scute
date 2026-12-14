#!/bin/sh
# Build reproducible Scute release artifacts for the supported platform matrix.
#
# Usage:
#   scripts/release-build.sh VERSION [OUTDIR]
#
# VERSION is a semantic version without the leading "v" (for example 0.1.0).
# OUTDIR defaults to dist.
#
# Determinism inputs are pinned deliberately:
#   - version: the argument;
#   - commit: Git HEAD (override with SCUTE_COMMIT);
#   - build date: the commit timestamp, not the wall clock
#     (override with SCUTE_BUILD_DATE in RFC 3339 form);
#   - Go: whatever toolchain runs this script (recorded in RELEASE.txt).
#
# See docs/RELEASES.md. The workflow re-runs the build and diffs the checksums
# before publishing anything.

set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$root"

usage() {
	cat <<'EOF'
usage: scripts/release-build.sh VERSION [OUTDIR]

  VERSION  semantic version without the leading v (e.g. 0.1.0)
  OUTDIR   output directory (default: dist)

Environment overrides:
  SCUTE_COMMIT      commit hash embedded in the binary
  SCUTE_BUILD_DATE  RFC 3339 build date embedded in the binary
EOF
}

if [ $# -lt 1 ] || [ $# -gt 2 ]; then
	usage >&2
	exit 2
fi

version=$1
out=${2:-dist}

case "$version" in
"" | v* | *[!0-9A-Za-z.+-]*)
	echo "release-build: VERSION must be a semantic version without the leading v: $version" >&2
	exit 2
	;;
esac

commit=${SCUTE_COMMIT:-$(git rev-parse --short=12 HEAD)}
if [ -z "${SCUTE_BUILD_DATE:-}" ]; then
	build_date=$(git log -1 --format=%cI HEAD)
else
	build_date=$SCUTE_BUILD_DATE
fi
go_version=$(go version | awk '{print $3}')

case "$out" in
"" | /)
	echo "release-build: refusing to use unsafe output directory: $out" >&2
	exit 2
	;;
esac

rm -rf "$out"
mkdir -p "$out"

# Platform matrix: all six supported native targets. The release workflow
# smoke-tests each artifact on a matching native runner before publishing.
# Keep this list in sync with the matrix table in docs/RELEASES.md.
targets="darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64"

ldflags="-s -w"
ldflags="$ldflags -X github.com/ddosian/scute/internal/version.Version=$version"
ldflags="$ldflags -X github.com/ddosian/scute/internal/version.Commit=$commit"
ldflags="$ldflags -X github.com/ddosian/scute/internal/version.BuildDate=$build_date"

echo "release-build: version=$version commit=$commit build_date=$build_date"
for target in $targets; do
	goos=${target%/*}
	goarch=${target#*/}
	ext=
	[ "$goos" = "windows" ] && ext=.exe
	name="scute_${version}_${goos}_${goarch}${ext}"
	echo "release-build: $goos/$goarch -> $out/$name"
	GOOS=$goos GOARCH=$goarch CGO_ENABLED=0 \
		go build -trimpath -buildvcs=false -ldflags "$ldflags" -o "$out/$name" ./cmd/scute
done

# Checksums cover the binaries only; SHA256SUMS and RELEASE.txt describe them.
if command -v sha256sum >/dev/null 2>&1; then
	(cd "$out" && LC_ALL=C sha256sum scute_* >SHA256SUMS)
elif command -v shasum >/dev/null 2>&1; then
	(cd "$out" && LC_ALL=C shasum -a 256 scute_* >SHA256SUMS)
else
	echo "release-build: need sha256sum or shasum to write checksums" >&2
	exit 1
fi

{
	printf 'name: scute\n'
	printf 'version: %s\n' "$version"
	printf 'commit: %s\n' "$commit"
	printf 'build_date: %s\n' "$build_date"
	printf 'go: %s\n' "$go_version"
	printf 'platforms:\n'
	for target in $targets; do
		goos=${target%/*}
		goarch=${target#*/}
		ext=
		[ "$goos" = "windows" ] && ext=.exe
		printf '  - %s/%s: scute_%s_%s_%s%s\n' "$goos" "$goarch" "$version" "$goos" "$goarch" "$ext"
	done
	printf 'notes: all six target artifacts are smoke-tested on matching native runners by the release workflow before publishing\n'
} >"$out/RELEASE.txt"

# Print the embedded metadata for the host artifact when one was produced, so a
# local release run proves the linker flags reached the binary.
host="$out/scute_${version}_$(go env GOOS)_$(go env GOARCH)"
[ -f "$host.exe" ] && host="$host.exe"
if [ -f "$host" ]; then
	echo "release-build: smoke test $host"
	"$host" version
fi

echo "release-build: artifacts in $out"
echo "release-build: verify with (cd $out && sha256sum -c SHA256SUMS)"
