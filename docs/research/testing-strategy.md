# Testing strategy

> Status: specification for the foundation commit. The repo has a CLI/source/diagnostics
> skeleton and a few smoke tests; this document defines the full strategy and claims no
> coverage. Module path: `github.com/ddosian/scute`.

The suite must show, with counts, how much of Python 3.12+ works and fail for the right reason
when it stops. Two rules: **CPython is the oracle for behavior, not implementation** (compare
stdout, exit status, exception type/message, never traceback art or repr details), and **every
failure is attributable** (skips state why; expected failures name an issue, owner, and review
date; no silent `t.Skip`, no unreviewed snapshots).

## 1. Test layers and ownership

| Layer | Location | Owns | Does not own |
|---|---|---|---|
| Unit | `internal/<pkg>/*_test.go` + `testdata/` | Tokens/spans, AST invariants, resolver/type rules, folding, bytecode encoding | Whole-program behavior |
| Golden | package `testdata/*.golden` | Stable IR/diagnostic/traceback text for review | Semantic correctness |
| Integration | `internal/compiler/` | source → AST → IR → bytecode wiring, pass order, error propagation | CLI/OS behavior |
| End-to-end | `tests/integration/` | Args, exit codes, streams, cwd, file handling | Semantics covered lower |
| Regression | layer that broke | One bug per test; issue link in metadata | Broad coverage |
| Conformance | `tests/conformance/`, `tests/fixtures/` | Python behavior vs. oracle; compatibility counts | Internal representation |
| Fuzz | `internal/.../fuzz_test.go` | Panics, hangs, span bounds, decoder invariants | Semantic correctness |
| Benchmark | `internal/.../bench_test.go` | Compile/execute throughput and allocations | Pass/fail |
| Mutation/coverage | CI, periodic audit | Suite strength, untested semantic branches | Proof of correctness |

- Reproduce behavior bugs at the **lowest** layer that can express them; conformance is the
  source of truth for Python behavior. A parser bug shown by an AST test gets no CLI test.
- Golden files own formatting/stability, never correctness; every diff is reviewed.
- E2E owns process contracts only; anything assertable in-process stays in-process.

## 2. CPython as behavioral oracle

### 2.1 Discovery

`SCUTE_PYTHON` overrides the path/name; default `python3`. Require CPython >= 3.12, else skip
with a reason. Skips are counted, so CI without Python cannot look green.

```go
// internal/pyoracle/oracle.go
func Find(t testing.TB) Interpreter {
	name := cmp.Or(os.Getenv("SCUTE_PYTHON"), "python3")
	path, err := exec.LookPath(name)
	if err != nil {
		t.Skipf("oracle unavailable: %v (set SCUTE_PYTHON)", err)
	}
	out, err := exec.Command(path, "-c",
		`import sys; print(sys.implementation.name, *sys.version_info[:2])`).Output()
	impl, major, minor := "", 0, 0
	if _, err := fmt.Sscan(string(out), &impl, &major, &minor); err != nil ||
		impl != "cpython" || major != 3 || minor < 12 {
		t.Skipf("oracle %s is not CPython >= 3.12 (%q)", path, strings.TrimSpace(string(out)))
	}
	return Interpreter{Path: path, Major: major, Minor: minor}
}
```

### 2.2 Execution

Each fixture runs in its own `t.TempDir()` as `main.py`; no repo visibility, no shared state.

```go
func Run(t testing.TB, py Interpreter, dir string, timeout time.Duration) (string, string, int) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, py.Path, "main.py")
	cmd.Dir, cmd.Env = dir, oracleEnv()
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("oracle timed out after %s", timeout)
	}
	if err != nil && cmd.ProcessState == nil {
		t.Fatalf("starting oracle: %v", err)
	}
	return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
}

func oracleEnv() []string {
	return []string{"PYTHONHASHSEED=0", "PYTHONIOENCODING=utf-8", "PYTHONUTF8=1",
		"PYTHONDONTWRITEBYTECODE=1", "PYTHONNOUSERSITE=1", "TZ=UTC",
		"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"),
		"TMPDIR=" + os.TempDir(), "SYSTEMROOT=" + os.Getenv("SYSTEMROOT")}
}
```

### 2.3 What is compared

stdout exactly (after normalization); exit code exactly (0 success, 1 failure, 2 usage, 3
not-implemented only if added); exceptions as canonical `Type: message` plus exit code; stderr
empty on success (warnings declared); traceback text only as a Scute-internal golden; timing,
memory, addresses not compared. Extract only the final `^([A-Za-z_][\w.]*): (.*)$` line and
compare that envelope; CPython's caret art is not a target.

### 2.4 Normalization

Opt-in per fixture and limited to declared patterns, so it cannot mask a real bug. Never
normalize digits, identifiers, or exception messages.

```go
var addrRe = regexp.MustCompile(`0x[0-9a-fA-F]{6,}`)
var pathRe = regexp.MustCompile(`(?m)^  File ".*", line `)

type Normalize struct{ Addresses, TempDirs, FilePaths, CRLF bool }

func (n Normalize) Apply(s, dir string) string {
	if n.TempDirs && dir != "" {
		s = strings.ReplaceAll(s, dir, "<TMP>")
	}
	if n.CRLF {
		s = strings.ReplaceAll(s, "\r\n", "\n")
	}
	if n.Addresses {
		s = addrRe.ReplaceAllString(s, "0xADDR")
	}
	if n.FilePaths {
		s = pathRe.ReplaceAllString(s, `  File "main.py", line `)
	}
	return s
}
```

- **Addresses/reprs**: assert `is`/`==`; avoid printing objects; normalize to `0xADDR` if forced.
- **Hash randomization**: `PYTHONHASHSEED=0` for both; still sort set/dict output (the seed is
  not a cross-version ordering guarantee).
- **Paths**: run as `main.py`; set `FilePaths`/`TempDirs`; never print cwd or absolute `__file__`.
- **Timing**: fixtures never print elapsed time; tests never assert durations.
- **Version/platform**: exclude `sys.version`, `sys.executable`, `sys.platform`; guard with
  `min-python` if unavoidable.
- **Locale/encoding**: force UTF-8; on Windows `PYTHONUTF8=1` replaces a missing `C.UTF-8`.
  Encoding fixtures use explicit `encoding=`.
- **CRLF/tempdirs**: normalize CRLF on Windows plus one Windows-only newline test; any printed
  path sets `TempDirs`.

### 2.5 Fixture metadata

Default for `tests/fixtures/**/*.py`: differential. Fixtures that must run without Python carry
declarative expectations. Two syntaxes, never both. Header comments (only the first comment
block is parsed; unknown keys are errors so typos cannot disable a check):

```python
# expect-exit: 1
# expect-stderr-contains: ZeroDivisionError: division by zero
# expect-no-stdout
x = 1 / 0
```

Keys: `expect-exit`, `expect-stdout-line` (repeatable, ordered), `expect-stdout` (whole
stream), `expect-stderr-contains` (repeatable), `expect-no-stdout`, `expect-no-stderr`,
`timeout-ms`, `platforms`, `min-python`, `max-python`. Sidecar TOML wins and cannot be combined
with headers:

```toml
# tests/fixtures/runtime/exception_divide_by_zero.toml
oracle = "expected"       # "expected" | "cpython"
timeout_ms = 5000
[expect]
exit_code = 1
stdout = ""
stderr_contains = ["ZeroDivisionError: division by zero"]
# optional: addresses = true, temp_dirs = true, file_paths = true
[xfail]                    # omit unless knowingly wrong
reason = "traceback omits the source line for chained exceptions"
issue = "https://github.com/ddosian/scute/issues/42"
owner = "@ddosian"
review_after = "2027-03-01"
```

`[xfail]` requires all four fields; an xfail that starts passing is an **XPASS failure**
("remove the xfail"), never a stale green. `t.Skip` is only for missing oracle, unsupported
platform, or excluded Python version; each is counted and printed. Fixtures with declarative
expectations (headers or `oracle = "expected"`) run without Python. Timeout 5s/fixture, 120s/pkg.

## 3. Repository layout and naming

```
tests/
  fixtures/
    syntax/          # accepted/rejected grammar, parse-only
      walrus_in_comprehension.py
      walrus_in_comprehension.toml
    semantics/       # binding, scoping, classes, descriptors
    runtime/         # exceptions, generators, closures, iteration
    stdlib-fail/     # unimplemented stdlib: must fail cleanly, never panic
  conformance/
    builtins/ exceptions/ classes/ generators/   # one dir per report category
    report_test.go   # walks fixtures, emits compat.json
  integration/       # built binary, exit codes, streams
internal/
  source/testdata/  lex/testdata/  parse/testdata/  ir/testdata/*.ir
  diag/testdata/*.diag  vm/testdata/*.trace
```

- Filenames describe behavior (`dict_missing_key_error.py`), never bugs; issue links live in metadata and git history.
- `stdlib-fail` entries still run and must produce a clean diagnostic, not a panic; report categories come from directories.
- Every expected failure has a concrete reason: "generator close() skips finally when suspended at yield", not "fails for now".
- New syntax needs a syntax fixture, a runtime/semantics fixture, and a diagnostic fixture.

## 4. Go test implementation notes

Use `t.Parallel()` in outer and inner table tests; fixtures are independent (own temp dir,
read-only binary). Do not parallelize benchmarks or share mutable compiler state.

### 4.1 Golden files and `-update`

```go
var update = flag.Bool("update", false, "rewrite golden files")

func TestIRGolden(t *testing.T) {
	for _, tc := range irCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join("testdata", tc.name+".ir")
			got := ir.Dump(compileForTest(t, tc.src)) // sorted maps, pre-order IDs
			if *update {
				if os.Getenv("CI") != "" {
					t.Fatal("-update is forbidden in CI")
				}
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden (run: go test ./... -update): %v", err)
			}
			if diff := cmp.Diff(string(want), got); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
```

`-update` is local-only; the diff is reviewed like code. Dumps sort keys, assign node IDs by
traversal, and never print pointers.

### 4.2 End-to-end: build once

```go
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "scute-integration-*")
	if err != nil {
		log.Fatal(err)
	}
	bin := filepath.Join(dir, "scute")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/scute")
	cmd.Dir = repoRoot() // walk up to go.mod
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		log.Fatalf("building scute: %v", err)
	}
	scuteBin = bin
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
```

The binary path is stored in a package variable; `runCLI` returns stdout, stderr, and exit code
with a deadline, and tests assert all three.

### 4.3 Table-driven compilation without disk

Parser/AST/IR tests compile source strings in memory: no temp files, no CLI, milliseconds.
Use the table shape from 4.1 with `ir.Dump(compileForTest(t, tc.src))` and compare strings; add
`t.Parallel()` and keep each case independent. Disk I/O is reserved for fixtures and E2E.

### 4.4 Fuzzing

Targets: `FuzzLexer`, `FuzzParser`, `FuzzBytecodeDecode`, `FuzzVM` (compile + run with a step
budget). Invariants: no panic, no hang, spans in bounds, termination. Seed with valid and
near-valid programs, cap inputs at 64 KiB, and use `f.Add` for regression seeds. Fuzz smoke
runs nightly (`-fuzztime=30s`), not per PR; crashers are committed under
`testdata/fuzz/FuzzParser/` as regression seeds.

### 4.5 Benchmarks, race, coverage

```go
func BenchmarkCompile(b *testing.B) {
	src := benchSource(b, "testdata/bench/medium.py")
	b.ReportAllocs()
	for b.Loop() {
		_, _ = compile.Bytes("bench.py", src)
	}
}
```

- `go test -bench=. -benchmem`; compare with `benchstat` nightly. No PR timing gate (shared
  runners are noisy); >20% regressions are investigated from the artifact.
- CI runs `go test -race -count=1` (Linux only) and `-count=1` everywhere to defeat caching;
  `-shuffle=on` in the race run catches order-dependent shared state.
- Coverage is collected and published without a global gate initially. Once stable, changed
  packages may not decrease coverage. Parser line coverage is not semantic coverage.
- Mutation testing is phase 2; until a maintained tool is chosen, do targeted manual mutations
  in review (flip an operator, shift a span, drop `finally`) and confirm failure.

## 5. CI design (GitHub Actions)

The existing workflow covers OS matrix, gofmt, vet, test, build, and non-blocking conformance.
Add minimum/latest Go, Linux race, optional staticcheck, Python 3.12/3.13, and a report
artifact; keep it under ~4 minutes.

```yaml
name: ci
on: { push: { branches: [main] }, pull_request: {} }
concurrency: { group: 'ci-${{ github.ref }}', cancel-in-progress: true }
jobs:
  test:
    strategy:
      fail-fast: false
      matrix:
        os: [ubuntu-latest, macos-latest, windows-latest]
        go: ['1.27.x']
        include:
          - { os: ubuntu-latest, go: '1.24.x' }   # go.mod minimum
    runs-on: ${{ matrix.os }}
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version: '${{ matrix.go }}', cache: true }
      - name: gofmt
        if: runner.os == 'Linux'
        shell: bash
        run: |
          out="$(gofmt -l .)"
          if [ -n "$out" ]; then echo "$out"; exit 1; fi
      - run: go vet ./...
      - run: go test ./... -count=1
      - if: runner.os == 'Linux' && matrix.go == '1.27.x'
        run: go test -race -count=1 -shuffle=on ./...
      - run: go build ./...
      - if: runner.os == 'Linux' && matrix.go == '1.27.x'
        continue-on-error: true   # TODO: blocking once clean
        run: go install honnef.co/go/tools/cmd/staticcheck@latest && staticcheck ./...
  conformance:
    strategy:
      matrix:
        python: ['3.12', '3.13']
    runs-on: ubuntu-latest
    continue-on-error: true   # TODO: blocking once pass rate stabilizes
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with: { go-version: '1.27.x', cache: true }
      - uses: actions/setup-python@v5
        with: { python-version: '${{ matrix.python }}' }
      - run: go build -o bin/scute ./cmd/scute
      - run: go test ./tests/conformance/... -count=1 -v
        env: { SCUTE_PYTHON: python, SCUTE_BIN: '${{ github.workspace }}/bin/scute', SCUTE_COMPAT_OUT: compat.json }
      - uses: actions/upload-artifact@v4
        if: always()
        with: { name: 'compat-${{ matrix.python }}', path: compat.json, if-no-files-found: ignore }
```

`setup-go` caches modules and build output. macOS moves to nightly if runner time hurts; Linux
+ Windows cover path/exec differences. A nightly workflow adds fuzzing and a `-race`
conformance run; it does not run on PRs.

## 6. Diagnostics testing

```go
func TestDiagnostics(t *testing.T) {
	tests := []struct {
		name string
		src  string
		want []diagnostics.Diagnostic // Code + Span; Message is golden-owned
	}{
		{"unclosed_paren", "x = (1\n", []diagnostics.Diagnostic{
			{Code: "PAR001", Span: spanOf(t, "x = (1\n", "(1\n")},
		}},
	}
	// cmp.Diff(..., cmpopts.IgnoreFields(diagnostics.Diagnostic{}, "Message"))
}
```

- **Spans**: assert byte offsets structurally; `spanOf` fails on non-unique needles; rendering covers tabs, UTF-8, columns.
- **Message stability**: rendered output is golden; codes (`SRC001`) are stable; rewording needs review, changing a code is breaking.
- **Multi-error**: cap at 20, sort by offset then code, dedupe; two independent errors give two diagnostics.
- **Recovery**: one injected error yields at most 2 diagnostics; track `diagnostics/error` on the corpus.
- **No panics**: internal panics map to exit 1 today (a distinct internal-error code is a later change).

## 7. Quantifying progress

- `tests/conformance/report_test.go` walks fixtures, runs differential or expected-output
  cases, and writes `compat.json`: `{commit, date, python, categories: [{name, pass, fail, xfail, skip, total}]}`.
- `cmd/compatreport` renders `docs/compatibility.md`: `pass/total (%)` per category, totals,
  and known gaps. Every number is reproducible from a commit + interpreter version.
- README table and optional badge embed counts: `CPython 3.12 fixtures: 412/900 (46%)`.
- Never claim "supports Python 3.12" or "99% compatible" without N/M, commit, date, and CPython
  version. XPASS or new skips change the denominator and must show in the report diff.
- Early: upload `compat.json` as an artifact. Later: a scheduled job regenerates the markdown
  and opens a PR; never auto-commit to `main`.

## 8. Anti-patterns

- **"Parsing succeeds" as the assertion.** `if err != nil { fail }` proves little.
- **Unreviewed snapshots.** Bulk `-update` commits and snapshots of addresses, map order, or
  timestamps train reviewers to ignore diffs.
- **Timing assertions and sleeps.** No `time.Sleep`, no `elapsed < 10ms`; benchmarks measure
  time, tests do not.
- **Unnormalized traceback comparison.** CPython's caret art is not a Scute requirement.
- **Map iteration order.** Dumps, diagnostics, and codegen sort keys.
- **Directory-wide xfail.** One fixture, one reason, one issue; whole-area xfail hides regressions and stale passes.
- **Oracle-free green.** All differential fixtures skipping for lack of Python is not a pass;
  count skips and fail the report when the oracle is required.
- **Testing the implementation twice.** A test that reimplements the algorithm tests itself.
- **Host assumptions.** Use `filepath`, avoid symlink/exec-bit/CRLF assumptions, no network.

## 9. Initial suite for the foundation commit

The CLI contract in `internal/cli/cli.go` is `ExitOK=0`, `ExitFailure=1`, `ExitUsage=2`; tests
assert these constants deliberately. Internal error and unimplemented stage both exit 1 today,
with distinct messages.

`tests/integration/cli_test.go` should be table-driven against the once-built binary:

| Test | Invocation | Assertion |
|---|---|---|
| `TestBinaryVersion` | `scute version` | exit 0; first line `scute <version>`; details on stdout; stderr empty |
| `TestBinaryHelp` | `scute`, `scute help`, `scute --help` | exit 0; stdout has tagline and every command; stderr empty |
| `TestBinaryUnknownCommand` | `scute frobnicate` | exit 2; stderr names it; stdout empty |
| `TestBinaryHelpUnknown` | `scute help frobnicate` | exit 2; stderr says no help exists |
| `TestBinaryMissingArg` | `scute check` | exit 2; stderr usage; stdout empty |
| `TestBinaryMissingFile` | `scute check absent.py` | exit 1; stderr names the path; no panic |
| `TestBinaryUnimplemented` | `scute check examples/hello.py` | exit 1; stderr names the missing stage; no stack trace |

`internal/cli/cli_test.go` checks the same in-process and goldens usage/help text;
`pkg/diagnostics` tests cover rendering, sort stability, and span formatting; `internal/source`
tests cover encoding validation. Do not add a Go test that shells out to `go vet`.

Makefile (already present; `test` stays fast, `check` is the CI gate):

| Target | Contract |
|---|---|
| `make test` | `go test ./...`; no binary build, no network |
| `make check` | `fmt-check vet test build`; exactly what CI must run |
| `make test-race` | `-race -count=1`; Linux/CI |
| `make test-integration` | `-count=1 -v ./tests/integration/...` |
| `make coverage` | atomic profile + summary; published, not gated yet |
| `make conformance` (add) | differential suite; requires `SCUTE_PYTHON` |
| `make update-golden` (add) | local `-update`; must refuse under `CI` |

Definition of done: `make check` passes clean; `make test` includes the CLI table, diagnostics
golden/span tests, and one in-process lexer/parser test; CI runs the same on Linux/macOS/Windows;
the conformance job is visibly non-blocking and reports zero executed fixtures, not a fake pass.
