# Language Support

This matrix records, feature by feature, what Scute actually does. It is
deliberately conservative: a row moves forward only when tests prove the
behaviour, and parsing support is never presented as execution support.

**Current state:** Scute can load, validate and lex Python source, and the
Python 3.12 AST data model exists, but no parser builds it yet. `scute check`
reports the missing parser stage after a clean tokenization. Lexical behaviour
is tested against CPython 3.12's `tokenize` module and by golden tests. The
first executable subset is planned for Phases 5–6 (see
[ROADMAP.md](../ROADMAP.md)).

Target language level: **Python 3.12**. Later versions are out of scope until
the 3.12 feature set is measured.

---

## How to read this file

Status vocabulary:

- **Not started** — no implementation.
- **In progress** — implementation exists but is incomplete or unintegrated.
- **Frontend only** — parses (and possibly resolves names) but cannot execute.
- **Tested** — for executable features, behaviour agrees with CPython on the
  differential fixtures for the listed scope. For pre-execution layers (source
  loading, encoding validation), behaviour is covered by unit and integration
  tests that assert CPython-consistent diagnostics.
- **Fully supported** — tested across the documented edge cases and the
  supported standard-library surface; no known semantic gaps.
- **Unsupported** — deliberately not implemented; an explicit error is
  required, never silent wrong behaviour.

Layer columns:

- **Frontend** — lexing, parsing and (where applicable) semantic resolution.
  `Yes` means implemented *and* unit-tested at this layer.
- **Runtime** — execution semantics. `Yes` means tested against CPython.
- **Tests** — `Yes` only if there are automated tests covering the row.
- `—` means not applicable to that layer.

A row with Frontend `Yes` and Runtime blank is a parser-only feature. This is
normal during Phase 2 and must not be read as working Python.

---

## Source and lexical structure

| Feature | Frontend | Runtime | Tests | Status | Notes |
|---------|----------|---------|-------|--------|-------|
| UTF-8 source text | Yes | — | Yes | Tested | `internal/source`; invalid bytes are `SRC001`, unit/integration tested |
| UTF-8 BOM handling | Yes | — | Yes | Tested | Stripped before scanning |
| NUL byte rejection | Yes | — | Yes | Tested | `SRC002`, matching CPython's refusal |
| PEP 263 encoding declarations | Yes | — | Yes | Tested (UTF-8 only) | UTF-8 spellings are accepted; any other declared encoding is `SRC003` in `internal/source` |
| Logical lines and NEWLINE | Yes | — | Yes | Tested | NEWLINE/NL split, synthetic NEWLINE at EOF, CRLF and lone CR |
| Blank lines, comments, trivia | Yes | — | Yes | Tested | COMMENT tokens retained with exact text and ranges |
| Explicit `\` line continuation | Yes | — | Yes | Tested | Including continuation before blank/comment lines and EOF errors |
| Implicit continuation in `() [] {}` | Yes | — | Yes | Tested | NL tokens inside brackets; indentation ignored |
| Indentation / INDENT / DEDENT | Yes | — | Yes | Tested | Tabsize 8, `TabError`, unmatched dedents, 99-level limit, EOF dedenting |
| Identifiers and keywords | Yes | — | Yes | Tested | Unicode identifier categories, hard-keyword table; NFKC normalisation is deferred to the parser and token text stays raw |
| Soft keywords (`match`, `case`, `_`, `type`) | Yes | — | Yes | Tested | Emitted as NAME; the parser decides their role |
| Numeric literals | Yes | — | Yes | Tested | Bases, underscores, floats, exponents, imaginary; leading-zero/value checks are later-stage |
| String/bytes literals and escapes | Yes | — | Yes | Tested | Prefixes, triple quotes, raw strings, bytes; token text stays raw, malformed escapes diagnosed |
| f-strings (PEP 701) | Yes | — | Yes | Tested | Nested same quotes, nested fields, format specs, `=` fields, `\N{...}`; CPython position quirk documented in ADR-0005 |
| Operators and delimiters | Yes | — | Yes | Tested | Maximal munch; includes `:=`, `->`, `@=`, `**=`, `//=`, `...` |
| Lexical diagnostics (`LEX` codes) | Yes | — | Yes | Tested | Stable codes, source spans, golden rendering; invalid input never panics |

---

## Statements

| Feature | Frontend | Runtime | Tests | Status | Notes |
|---------|----------|---------|-------|--------|-------|
| Expression statements | No | No | No | Not started | |
| Simple assignment and chained assignment | No | No | No | Not started | |
| Augmented assignment | No | No | No | Not started | Target evaluated once |
| Annotated assignment | No | No | No | Not started | Annotations stored, not enforced |
| `del` | No | No | No | Not started | |
| `pass` | No | No | No | Not started | |
| `if` / `elif` / `else` | No | No | No | Not started | |
| `while` / `else` | No | No | No | Not started | |
| `for` / `else` | No | No | No | Not started | |
| `break` / `continue` | No | No | No | Not started | |
| `return` | No | No | No | Not started | |
| `yield` / `yield from` | No | No | No | Not started | |
| `raise` and `raise ... from` | No | No | No | Not started | |
| `try` / `except` / `else` / `finally` | No | No | No | Not started | |
| `except*` and exception groups | No | No | No | Not started | |
| `with` and multiple context managers | No | No | No | Not started | |
| `match` statement | No | No | No | Not started | Patterns, guards, class/mapping patterns |
| `import` / `from ... import` | No | No | No | Not started | |
| `global` / `nonlocal` | No | No | No | Not started | |
| `assert` | No | No | No | Not started | Disabled under `-O` in CPython; flag policy TBD |
| `async def` / `async for` / `async with` | No | No | No | Not started | |
| Decorators | No | No | No | Not started | Function and class decorators |
| `type` alias statement (PEP 695) | No | No | No | Not started | |
| Type parameter lists (PEP 695) | No | No | No | Not started | |

---

## Expressions and operators

| Feature | Frontend | Runtime | Tests | Status | Notes |
|---------|----------|---------|-------|--------|-------|
| Literals and constants | No | No | No | Not started | `True` vs `1` distinguished |
| Names and attribute access | No | No | No | Not started | Dynamic lookup semantics |
| Subscription and slicing | No | No | No | Not started | Negative indices, steps, `slice` |
| Calls with positional/keyword arguments | No | No | No | Not started | Includes `*args`/`**kwargs` unpacking |
| Positional-only (`/`) and keyword-only (`*`) parameters | No | No | No | Not started | |
| Unary and binary arithmetic | No | No | No | Not started | Exact integer semantics |
| Division, floor division, modulo | No | No | No | Not started | Floor rules with negative operands |
| Power and matrix multiplication | No | No | No | Not started | `@` operator via protocol |
| Bitwise and shift operators | No | No | No | Not started | Arbitrary precision |
| Comparisons and chaining | No | No | No | Not started | |
| Boolean operators and short-circuiting | No | No | No | Not started | |
| Conditional expression | No | No | No | Not started | |
| Walrus `:=` | No | No | No | Not started | Binding-scope rules |
| Lambda | No | No | No | Not started | |
| Starred expressions | No | No | No | Not started | |
| List/set/dict displays | No | No | No | Not started | |
| Comprehensions (list/set/dict) | No | No | No | Not started | Own scope; walrus rule |
| Generator expressions | No | No | No | Not started | |
| `await` | No | No | No | Not started | |
| f-string evaluation | No | No | No | Not started | Conversions and format specs |
| Identity (`is`, `is not`) | No | No | No | Not started | Interning rules documented per type |
| Membership (`in`, `not in`) | No | No | No | Not started | |

---

## Functions, scopes and classes

| Feature | Frontend | Runtime | Tests | Status | Notes |
|---------|----------|---------|-------|--------|-------|
| Function definition and calls | No | No | No | Not started | |
| Default arguments (evaluated once) | No | No | No | Not started | |
| Keyword arguments and `**kwargs` | No | No | No | Not started | |
| Closures, cells and late binding | No | No | No | Not started | |
| Recursion and recursion limit | No | No | No | Not started | `RecursionError`, no Go stack overflow |
| Function annotations | No | No | No | Not started | Stored in `__annotations__` |
| `class` definitions | No | No | No | Not started | |
| Inheritance and C3 MRO | No | No | No | Not started | |
| `super()` | No | No | No | Not started | |
| Descriptors (`__get__`, `__set__`, `__delete__`) | No | No | No | Not started | |
| `property` | No | No | No | Not started | |
| `__slots__` | No | No | No | Not started | |
| Metaclasses | No | No | No | Not started | Minimum viable scope TBD |
| `__init_subclass__` | No | No | No | Not started | |
| Operator overloading | No | No | No | Not started | Reflected and in-place variants |
| `__getattr__` / `__getattribute__` | No | No | No | Not started | |
| Monkey patching | No | No | No | Not started | Required, not optional |
| `__class__` cell in methods | No | No | No | Not started | Zero-argument `super()` support |

---

## Exceptions

| Feature | Frontend | Runtime | Tests | Status | Notes |
|---------|----------|---------|-------|--------|-------|
| Built-in exception hierarchy | No | No | No | Not started | |
| `try`/`except` matching by MRO | No | No | No | Not started | |
| Implicit chaining (`__context__`) | No | No | No | Not started | |
| Explicit chaining (`raise ... from`) | No | No | No | Not started | `__cause__`, `__suppress_context__` |
| `finally` and return interaction | No | No | No | Not started | |
| Custom exception classes | No | No | No | Not started | |
| Exception groups and `except*` | No | No | No | Not started | |
| Tracebacks and uncaught reporting | No | No | No | Not started | Structure fidelity first |
| Exit status on uncaught exception | No | No | No | Not started | Planned: 1 |

---

## Iteration, generators and async

| Feature | Frontend | Runtime | Tests | Status | Notes |
|---------|----------|---------|-------|--------|-------|
| Iterator protocol (`iter`/`next`) | No | No | No | Not started | |
| `for` over built-in containers | No | No | No | Not started | |
| `range`, `enumerate`, `zip`, `map`, `filter` | No | No | No | Not started | Builtins and/or compiled modules |
| Generators | No | No | No | Not started | State-machine frames |
| `send`, `throw`, `close` | No | No | No | Not started | |
| `yield from` delegation | No | No | No | Not started | |
| Generator expressions | No | No | No | Not started | |
| Async functions and `await` | No | No | No | Not started | |
| Async generators and `async for` | No | No | No | Not started | |
| Event loop / `asyncio` | No | No | No | Not started | Scope to be decided and documented |

---

## Object model and built-in types

| Feature | Frontend | Runtime | Tests | Status | Notes |
|---------|----------|---------|-------|--------|-------|
| Dynamic typing and runtime type dispatch | — | No | No | Not started | |
| Reference semantics and identity | — | No | No | Not started | |
| Truthiness | — | No | No | Not started | |
| Equality and hashing contract | — | No | No | Not started | `__eq__`/`__hash__` interplay |
| Arbitrary-precision `int` | — | No | No | Not started | No overflow, no silent wrapping |
| `float` and `complex` | — | No | No | Not started | Shortest round-trip repr |
| `bool` as `int` subclass | — | No | No | Not started | |
| `str` Unicode semantics | — | No | No | Not started | Codepoint indexing, not bytes |
| `bytes` and `bytearray` | — | No | No | Not started | |
| `list` | — | No | No | Not started | In-place mutation identity |
| `tuple` | — | No | No | Not started | |
| `dict` (insertion ordered) | — | No | No | Not started | Python hash/equality, not Go maps |
| `set` and `frozenset` | — | No | No | Not started | |
| `range` and `slice` | — | No | No | Not started | |
| `None`, `NotImplemented`, `Ellipsis` singletons | — | No | No | Not started | |
| Attribute protocol and `__dict__` | — | No | No | Not started | |
| Garbage collection semantics | — | No | No | Not started | Go GC; divergences documented |
| `__del__` / finalizers | — | No | No | Not started | Safepoint finalizer queue planned |
| Weak references | — | No | No | Not started | Likely unsupported in v1 |
| `id()` | — | No | No | Not started | Will not match CPython addresses |

---

## Modules, imports and standard library

| Feature | Frontend | Runtime | Tests | Status | Notes |
|---------|----------|---------|-------|--------|-------|
| Module execution and globals | No | No | No | Not started | |
| `import` machinery and `sys.modules` | No | No | No | Not started | |
| Packages and `__path__` | No | No | No | Not started | |
| Relative imports | No | No | No | Not started | |
| Circular imports | No | No | No | Not started | |
| `__main__` semantics | No | No | No | Not started | |
| `builtins` module | No | No | No | Not started | |
| `print` | No | No | No | Not started | Including `sep`, `end`, `file`, `flush` |
| Pure-Python stdlib compilation | No | No | No | Not started | Subset strategy to be documented |
| `sys`, `os`, `math` | No | No | No | Not started | Go-native modules vs compiled modules TBD |
| `collections`, `itertools`, `functools` | No | No | No | Not started | |
| `json`, `re`, `pathlib`, `dataclasses` | No | No | No | Not started | |
| `typing` | No | No | No | Not started | Runtime typing behaviour only |
| Native C extensions | — | No | No | Unsupported | Out of scope until proven otherwise |

---

## Tooling and observable behaviour

| Feature | Frontend | Runtime | Tests | Status | Notes |
|---------|----------|---------|-------|--------|-------|
| `scute check` | — | — | Yes | Tested (CLI) | Source, encoding and lexical diagnostics; parsing is not implemented yet |
| `scute compile` | — | — | Yes | In progress | CLI contract exists; parser, backend and runtime missing |
| `scute run` | — | — | Yes | In progress | CLI contract exists; parser, backend and runtime missing |
| Token dump for fixtures/debugging | — | — | Yes | Tested | Deterministic `lexer.Dump` format used by golden tests and differential failures |
| Standalone executable output | — | No | No | Not started | Strategy documented in ADR-0001 |
| Bytecode artifact format | — | No | No | Not started | `.scbc` v1 in Phase 6 |
| Traceback rendering | — | No | No | Not started | |
| Exit status propagation | — | No | No | Not started | CLI statuses exist; program status pending |
| REPL | — | — | No | Unsupported | Not a project goal |
| CPython C API compatibility | — | — | No | Unsupported | Not a goal |

---

## Deliberate divergences (planned)

These are known consequences of the architecture. They will be documented in
`docs/COMPATIBILITY.md` when the affected feature lands, with examples and
observable impact.

| Divergence | Effect | Rationale |
|------------|--------|-----------|
| Go tracing GC instead of reference counting | `__del__` timing and `sys.getrefcount` differ; cycles are collected later | Memory safety and simplicity (ADR-0003) |
| `id()` returns a Go pointer value | Object addresses differ from CPython | No stable address space to expose |
| No GIL | Thread scheduling and atomicity differ; threads initially unsupported | Go runtime owns concurrency |
| No C-extension ABI | Packages with native extensions cannot run | Out of scope; no CPython ABI |
| Compiled stdlib subset | Some standard modules are unavailable | Explicit failures, documented list |
| Traceback text | Structure matches; exact wording may differ until verified | Avoid claiming byte-identical output prematurely |

No divergence is active yet because no language feature executes yet. This table
is a design commitment, not a description of shipped behaviour.

---

## Updating this file

1. Change the row's cells only with the matching code and tests in the same
   change.
2. Parsing support must not upgrade the Runtime column.
3. A `Tested`/`Fully supported` claim requires differential fixtures against
   CPython 3.12 and a passing CI run.
4. New unsupported features need an explicit diagnostic path and a row here.
5. Keep the summary at the top accurate; it is the first thing readers see.
