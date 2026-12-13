# Test fixtures

Each `.py` file here is a valid Python program. Its sibling `.out` file is the
exact stdout CPython 3.12 produces for it, with newlines normalized to LF, ending
with a trailing newline when the program's last print does.

Rules:

- Fixtures must exit 0 and write nothing to stderr. Exception tracebacks are
  covered by a future fixture format that normalises file paths, not here.
- Output must be deterministic. Set `PYTHONHASHSEED=0` when probing manually;
  the harness does this for you.
- Do not normalise anything in the golden: it is the reference output, byte for
  byte. This is what makes the fixtures useful for the differential gate.
- Goldens are canonical for the CPython version CI pins (3.12). Running the
  harness with a newer interpreter is allowed, but a mismatch must be reviewed
  as a possible behaviour change — never regenerated automatically.
- Regenerate goldens deliberately with:

  ```sh
  SCUTE_PYTHON=python3.12 go test ./tests/conformance -run TestFixturesMatchCPythonGoldens -update
  ```

  Then review the diff before committing. A golden change means Python's
  behaviour changed or the fixture did.
