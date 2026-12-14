# Releases

**Status: no Scute release has been published yet.** The versioning policy,
reproducible build script, checksum generation and tag-driven workflow exist, but
they are scaffolding until the first reviewed tag is published. Building from
source is the supported installation method today.

---

## 1. Versioning policy

Scute uses [Semantic Versioning](https://semver.org/) with the pre-1.0 caveat:

- Tags are annotated, `vMAJOR.MINOR.PATCH`, created on `main` after review.
- Versions before `1.0.0` may change the CLI, diagnostics, internals and
  supported language surface in any release. The `0.MINOR` component carries
  incompatible changes; `0.MINOR.PATCH` is for fixes.
- No release promises a stable Python compatibility level. Compatibility is
  measured per commit by the conformance report, not promised per version.
- The native runtime ABI and internal Go packages are not public API and may
  change between releases.
- Tags are never moved or force-updated. A bad release is superseded by a new
  patch release and the old one is marked as such.
- The embedded metadata is `Version`, `Commit` and `BuildDate`, printed by
  `scute version`.

---

## 2. Supported platform matrix

The compiler is pure Go and cross-compiles. Producing a native executable from
Python source additionally requires `clang` on the machine running Scute; that
requirement does not apply to `scute check`.

| GOOS / GOARCH | Artifact | Validation status |
|---------------|----------|-------------------|
| `darwin/arm64` | `scute_<version>_darwin_arm64` | Validated target: linked and executed locally and on the macOS CI runner |
| `darwin/amd64` | `scute_<version>_darwin_amd64` | Linked and executed under Rosetta locally; exercised by the `macos-15-intel` CI runner |
| `linux/amd64` | `scute_<version>_linux_amd64` | Runtime executed in a Linux container; exercised by the `ubuntu-latest` CI test job |
| `linux/arm64` | `scute_<version>_linux_arm64` | Runtime executed in a Linux container; no CI runner |
| `windows/amd64` | `scute_<version>_windows_amd64.exe` | Windows CI test job links and executes PE; release artifacts not yet smoke-tested |
| `windows/arm64` | not published | Runtime exists but no artifact is shipped until PE execution is validated |

Only macOS/arm64 is the locally validated development target. Linux/arm64 is
not exercised by a CI runner; Windows arm64 is not executed in CI, and the
release workflow has not yet smoke-tested a Windows release artifact.

The Windows rows are deliberately cautious. Windows/amd64 PE linking and
execution pass the Windows CI test job, but the release workflow does not yet
run that smoke test and Windows/arm64 execution is unvalidated. Until release
artifacts are verified, Windows builds are published for evaluation only and no
release note may claim that Windows releases are validated.

The matrix is implemented in `scripts/release-build.sh`. Keep this table and the
script's `targets` list in sync.

The compiled `scute` binary can also cross-compile Python programs for all six
native targets from any supported host with `scute build --target OS/ARCH` or
`scute compile --target OS/ARCH`. Cross-target builds need clang and the LLVM
lld linkers (`ld.lld`, `ld64.lld`, `lld-link`) on `PATH`, but no target SDK.
That capability is independent of the release-artifact validation table above;
it does not upgrade unvalidated target claims.

---

## 3. Artifacts and checksums

A release contains:

- one binary per published platform, named
  `scute_<version>_<goos>_<goarch>[.exe]`;
- `SHA256SUMS`, covering every binary;
- `RELEASE.txt`, recording the version, commit, build date, Go toolchain and
  platform list.

Verify a download before running it:

```sh
sha256sum -c SHA256SUMS          # Linux
shasum -a 256 -c SHA256SUMS      # macOS
```

Checksums are not yet signed (no GPG or Sigstore signature). This is a known
gap recorded in the roadmap; do not describe the artifacts as signed.

---

## 4. Reproducible builds

Every input that affects the binary is pinned:

| Input | Source |
|-------|--------|
| Version | the release tag, without the leading `v` |
| Commit | `git rev-parse --short=12 HEAD` |
| Build date | the commit timestamp (`git log -1 --format=%cI`), never the wall clock |
| Go toolchain | the toolchain running the script, recorded in `RELEASE.txt` and `scute version` |
| Paths | `-trimpath` |
| VCS stamping | `-buildvcs=false` |
| cgo | `CGO_ENABLED=0` |
| Linker flags | fixed `-s -w` plus the three `-X` metadata assignments |

Build locally:

```sh
scripts/release-build.sh 0.1.0 dist
(cd dist && sha256sum -c SHA256SUMS)
```

Run it twice into different directories and compare `SHA256SUMS` to confirm the
build is reproducible with your toolchain. CI does exactly this and refuses to
publish if the two builds differ. Reproducibility is relative to a Go toolchain
version; `RELEASE.txt` records which one was used.

---

## 5. Release procedure

The workflow in [`.github/workflows/release.yml`](../.github/workflows/release.yml)
runs on a `v*` tag and performs the steps below. A human release manager is
responsible for the review that precedes the tag.

### Pre-release

1. Confirm the work is merged on `main` and CI is green, including the
   conformance report artifact.
2. Run the local gate:
   ```sh
   make check
   make test-race
   SCUTE_PYTHON=python3.12 go test ./tests/conformance/...
   ```
3. Update `CHANGELOG.md`: move items from `Unreleased` into the new version,
   with the date and the user-visible changes. Do not list unmerged work.
4. Check `docs/LANGUAGE_SUPPORT.md` and `ROADMAP.md`: no feature may be claimed
   without tests, and phase acceptance criteria are not ticked early.
5. Confirm the platform table above still matches the script and CI evidence.
6. Build and smoke test the host artifact:
   ```sh
   scripts/release-build.sh <version> dist
   (cd dist && sha256sum -c SHA256SUMS)
   ```
   On a validated host, also check:
   ```sh
   dist/scute_<version>_<goos>_<goarch> version
   dist/scute_<version>_<goos>_<goarch> check examples/hello.py
   dist/scute_<version>_<goos>_<goarch> run examples/hello.py
   ```
   `run` needs `clang`; do not run the smoke test for an unvalidated platform.
7. Commit the changelog and documentation updates.
8. Create an annotated tag on the reviewed commit:
   ```sh
   git tag -a v<version> -m "Scute v<version>"
   git push origin v<version>
   ```

### Publishing (automated)

The tag triggers:

1. `verify`: `make check`, the race detector and the differential tests.
2. `build`: artifacts, checksums, checksum verification, and a second build
   whose checksums must match.
3. `publish`: `gh release create` with the artifacts, `SHA256SUMS`,
   `RELEASE.txt` and notes that state the platform caveats.

If any step fails, no release is published. Fix the problem on `main` and tag a
new patch version; do not retag or force-push.

### Post-release

1. Verify the release page lists every matrix artifact, `SHA256SUMS` and
   `RELEASE.txt`.
2. Download one artifact and check its checksum and `scute version` metadata.
3. Link the release from `README.md` if it is the first release or a notable
   milestone.
4. Announce only the supported surface. A release does not upgrade a feature's
   status in `docs/LANGUAGE_SUPPORT.md`.

### Withdrawing a release

If a published binary is wrong or unsafe, edit the release notes to say so,
publish a fixed patch release, and mark the affected release as withdrawn. Never
delete a tag that has been fetched by others and never replace its assets
silently.

---

## 6. `go install`

Once a release is tagged, the compiler can be installed with:

```sh
go install github.com/ddosian/scute/cmd/scute@v<version>
```

This installs the compiler only; it does not install `clang` or a C toolchain.
`go install` binaries do not carry the linker-set version metadata, so
`scute version` reports the development defaults. Use the release artifacts when
the exact build metadata matters.

---

## 7. Known gaps

- No release has been produced or verified end to end.
- Windows/arm64 PE execution and Windows release artifacts are unvalidated, so
  no broad Windows release support claim is made.
- Checksums are not signed.
- `go install` does not reproduce the release metadata.
- There is no automatic update or package-manager distribution (Homebrew,
  Scoop, apt, OCI image).
