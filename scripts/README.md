# Scripts

Maintenance scripts belong here when a shell command is not a one-liner. A
script must be safe to run repeatedly, must fail loudly, and must be documented
in this file before it is used by CI.

Current scripts: **none**. The build, test and validation entry points are
Makefile targets (`make build`, `make test`, `make check`), which keeps a single
source of truth for local development and CI.

Expected additions, as the project grows:

- `compat-report.sh` — run the conformance suite and emit a per-feature
  pass/fail table from fixture metadata (Phase 7).
- `bench-compare.sh` — compare benchmark runs against a stored baseline
  (Phase 8).
- `check-deps.sh` — assert the package dependency direction from ADR-0004 once
  automation is justified.

Do not add a script that duplicates a Makefile target or that hides failures.
