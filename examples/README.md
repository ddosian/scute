# Scute examples

These are small, self-contained Python programs that demonstrate the language
subset the native backend supports today. Each program is deterministic: run it
with CPython 3.12 and with Scute, and the output is identical.

Run an example with the reference interpreter:

```sh
python3 examples/fizzbuzz.py
```

Run it natively with Scute (requires `clang` on the build machine):

```sh
go build -o scute ./cmd/scute
./scute run examples/fizzbuzz.py
```

Or build a standalone executable:

```sh
./scute build examples/fizzbuzz.py -o fizzbuzz
./fizzbuzz
```

## Programs

| File | Demonstrates |
|------|--------------|
| `hello.py` | The canonical first program: a single `print` |
| `fizzbuzz.py` | `for`/`range`, `if`/`elif`/`else`, `%` and string output |
| `big_numbers.py` | Arbitrary-precision integers, shifts, bitwise operators, floor division and modulo |
| `collections_tour.py` | Lists, tuples, dicts, sets, slicing, comprehensions, `sorted`/`sum`/`min`/`max`, `enumerate`/`zip` |
| `closures_and_decorators.py` | Closures, `nonlocal`, first-class functions and function decorators |
| `shapes.py` | Classes, inheritance, `super()`, properties, `isinstance` and operator dunders |
| `context_managers.py` | `with`, custom `__enter__`/`__exit__`, exception suppression and `finally` |
| `generators.py` | Lazy generators, `yield`, `next` and single-pass exhaustion |
| `introspection.py` | `type`, `isinstance`, `issubclass`, `getattr`/`setattr`, `vars` and `dir` |
| `stdlib_subset.py` | The pinned `sys`, `math` and `os` surface, including first-class functions |
| `word_frequency.py` | String methods, a dict counter and sorted, deterministic output |
| `import_demo.py` | Local module imports, run against the support module below |
| `greetings.py` | Support module for `import_demo.py`; not a standalone demo |

## Scope

These examples stay inside the measured native subset. Python features outside
it are rejected with an explicit `native: ... not supported yet` diagnostic
rather than being silently misinterpreted. See
[`docs/LANGUAGE_SUPPORT.md`](../docs/LANGUAGE_SUPPORT.md) for the per-feature
status and [`docs/STDLIB.md`](../docs/STDLIB.md) for the standard-library
subset.
