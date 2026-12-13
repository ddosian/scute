# Contributing to Scute

Scute is a long-term compiler project. Contributions are welcome when they move
a roadmap milestone forward with tests and honest documentation.

Read [AGENTS.md](AGENTS.md) first — it contains the engineering rules. This file
covers the human workflow.

---

## Before you start

- Check [ROADMAP.md](ROADMAP.md) for the current phase. Work that belongs to a
  later phase is usually premature.
- Read [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) and
  [docs/COMPILER_PIPELINE.md](docs/COMPILER_PIPELINE.md) for the component you
  want to touch.
- For anything non-trivial, open an issue describing the change and its
  acceptance criteria before writing code. Use the issue forms under
  [`.github/ISSUE_TEMPLATE/`](.github/ISSUE_TEMPLATE/) so the report includes
  the version, platform and reproduction details reviewers need.
- Check [docs/LANGUAGE_SUPPORT.md](docs/LANGUAGE_SUPPORT.md) so you do not
  duplicate or contradict an existing status.
- Releases are tag-driven and documented in
  [docs/RELEASES.md](docs/RELEASES.md); do not publish artifacts by hand.

---

## Development workflow

1. Fork and branch from `main`:
   `git switch -c feat/lexer-indentation`.
2. Make small commits that each build and pass tests.
3. Add or update tests in the same commit as the behaviour.
4. Update the documentation the change affects: roadmap checkboxes, language
   support rows, pipeline/architecture docs, and an ADR for architectural
   decisions.
5. Run the gate:

   ```sh
   make check
   make test-race
   SCUTE_PYTHON=python3.12 go test ./tests/conformance/...
   ```

   To inspect execution coverage per fixture, generate the same report CI
   produces:

   ```sh
   SCUTE_PYTHON=python3.12 scripts/conformance-report.sh -out conformance-report.md
   ```

6. Open a pull request explaining what changed, why, how it was verified, and
   what remains unsupported. The
   [pull request template](.github/pull_request_template.md) contains the author
   and reviewer checklists.

---

## Standards

- Go code must be `gofmt`-clean and pass `go vet`.
- Exported identifiers need documentation comments.
- Errors are returned, wrapped and inspected with `errors.Is`/`errors.As`;
  panics are only for invariant violations.
- No silent feature gaps. Unsupported input produces a diagnostic and an entry
  in `docs/LANGUAGE_SUPPORT.md`.
- No fake implementations, placeholder successes, or tests that assert nothing.
- Keep files focused; avoid monolithic packages and circular dependencies.
- Follow the existing naming and package structure. Inspect before modifying.
- Do not introduce dependencies or cgo without justification and review.

---

## Tests are mandatory

A pull request without tests is incomplete. Specifically:

- new behaviour needs unit tests, including failure paths;
- rendered diagnostics need exact-output tests;
- parser/lexer changes need golden fixtures and fuzz-safety consideration;
- runtime changes need differential fixtures against CPython;
- bug fixes need a regression test that fails before the fix.

CI runs formatting, vet, tests and build on Linux, macOS and Windows. The
conformance job pins CPython 3.12, publishes a per-fixture report artifact and
is informational while the native backend still skips most fixtures; it becomes
a blocking compatibility gate when coverage makes pass/fail meaningful.

Performance work has an additional rule: no measurement may be quoted unless it
comes from a recorded benchmark run. `scripts/bench-report.sh` only renders data
that already exists; Phase 8 owns the suite and baseline. See
[docs/PERFORMANCE_TRACKING.md](docs/PERFORMANCE_TRACKING.md).

---

## Pull request expectations

A good pull request:

- is focused on one concern and references its roadmap task;
- includes tests and documentation in the same change;
- states explicitly what is **not** supported;
- keeps public behaviour deterministic;
- does not mix refactoring with behaviour changes;
- passes `make check` locally.

Reviewers check:

1. Does the change match the architecture and the roadmap phase?
2. Are the tests meaningful, deterministic and covering error paths?
3. Is the compatibility claim accurate, and backed by a conformance report?
4. Are diagnostics precise, coded and spanned?
5. Are dependencies justified and licence-compatible?
6. Is the documentation updated, including `ROADMAP.md` and
   `docs/LANGUAGE_SUPPORT.md`?
7. Does the diff avoid mixing refactoring with behaviour changes?

The same list appears in the pull request template so it is visible on every
review.

---

## Commit conventions

Conventional Commits, with a package or area scope:

```
feat(lexer): implement indentation stack and DEDENT emission
fix(runtime): floor division for negative divisors
test(parser): add match-statement recovery fixtures
docs(adr): record bytecode module format v1
chore(ci): cache Go modules
```

Rules:

- The subject is imperative, lower case after the colon, at most ~72 characters.
- The body explains *why* when the change is not obvious.
- One logical change per commit; keep the tree buildable.
- Do not rewrite published history.
- Do not add AI co-author or "generated by" trailers.

---

## Agent contributions

Scute is developed with specialised agents coordinated by a lead architect.
Agents follow `AGENTS.md` §7–§8:

- one owner per area at a time;
- no competing edits to the same files;
- report file lists, verification steps, blockers and remaining work;
- agents do not commit; the lead reviews and integrates.

Human contributors follow the same rules. If you are an agent, your report must
be accurate about what is tested and what is not.

---

## Licence

By contributing, you agree that your contribution is licensed under the MIT
licence in [LICENSE](LICENSE).
