# Python Language Requirements for Scute

Status: language research note. Target: **Python 3.12**. This document defines the language surface, the CPython sources of truth, the semantics that are easy to get subtly wrong, and a staged compatibility plan. It deliberately does not prescribe compiler internals.

Behavioural spot-checks below were run against CPython **3.12.16** and, where a later-version change matters, **3.15.2**. Items whose exact behaviour is version-sensitive or not fully pinned down are marked **verify**.

## 1. Target language definition

The target is the Python **3.12 language**, not “Python 3” in general and not the 3.12 CPython implementation's private C API. The reference for disputed behaviour is CPython 3.12, with the Language Reference and the relevant PEPs as the written specification.

Python 3.12 is a useful baseline because it is the first release with both PEP 701 f-strings and PEP 695 type parameters. It also includes PEP 709 inlined comprehensions, which changes observable frame behaviour even though comprehension semantics are unchanged.

### 1.1 Features that define the 3.12 baseline

| Area | Feature | Specification |
|---|---|---|
| Lexing | Indentation-sensitive token stream with `INDENT`/`DEDENT` | Language Reference §2.1.8; `Parser/tokenizer.c` |
| Lexing | PEP 701 f-strings: full expression grammar, quote reuse, backslashes, comments, nesting | PEP 701 |
| Expressions | Assignment expressions (`:=`), positional-only parameters (`/`) | PEP 572, 570 |
| Statements | Structural pattern matching (`match`/`case`), `type` aliases and PEP 695 type parameters | PEP 634–636, 695 |
| Runtime | Inlined list/dict/set comprehensions, exception groups, `except*` | PEP 709, 654 |
| Runtime | Arbitrary-precision `int`, shortest-round-trip `float` repr, insertion-ordered `dict` | Language Reference; CPython |

### 1.2 Later-version changes relevant to a 3.12 compiler

| Version | Change | Relevance |
|---|---|---|
| 3.13 | PEP 667: `frame.f_locals` is a write-through proxy; `locals()` returns snapshots in optimized scopes | **High.** Introspection and debugger semantics differ from 3.12. A 3.12-compatible runtime must implement the 3.12 behaviour, not the 3.13 behaviour. |
| 3.13 | PEP 696: defaults for type parameters (`class C[T = int]`) | Grammar and annotation-scope extension; not part of 3.12. |
| 3.13 | `__static_attributes__`, `__firstlineno__` on classes | Introspection only; optional until targeting 3.13. |
| 3.13 | Free-threaded build (PEP 703), experimental JIT (PEP 744) | Implementation choices, not language semantics. Do not infer 3.12 semantics from them. |
| 3.14 | PEP 649/749: deferred annotation evaluation via `__annotate__`; `annotationlib` formats | **High.** 3.12 evaluates function/class annotations eagerly (unless `from __future__ import annotations`). |
| 3.14 | PEP 750: template string literals (`t"..."`) | New lexical form; not in 3.12. |
| 3.14 | PEP 758: unparenthesized `except A, B:` (no `as`) | Grammar extension; not in 3.12. |
| 3.14 | PEP 765: `return`/`break`/`continue` leaving `finally` emits `SyntaxWarning` | 3.12 accepts silently. 3.15 still warns by default (verified on 3.15.2); warning-as-error policies turn it into `SyntaxError`. Do not encode the 3.12 silence as a permanent rule. |
| 3.14 | Multiple interpreters in the stdlib (PEP 734), official free-threaded support | Runtime/platform surface, not core language syntax. |

**Decision required before implementation:** state explicitly whether Scute targets “3.12 syntax + 3.12 semantics” only, or also accepts selected 3.13/3.14 syntax. Accepting newer syntax without implementing its semantics is a compatibility trap.

## 2. Grammar sources of truth

CPython's grammar is executable, not just prose. For a compiler, the following artifacts are the authoritative references, in roughly descending order of precision.

| Artifact | Role | Notes |
|---|---|---|
| `Grammar/python.gram` | PEG grammar with semantic actions | The primary grammar source. 3.12 file is about 1,400 lines. |
| `Grammar/Tokens` | Token kinds and keyword tokens | Defines `NAME`, `NUMBER`, `STRING`, `FSTRING_START`, `INDENT`, `DEDENT`, operators, etc. |
| `Parser/parser.c` | Generated parser | Generated from `python.gram` by `Tools/peg_generator`; do not hand-edit. |
| `Parser/pegen.c`, `Parser/pegen.h` | PEG runtime helpers | Includes soft-keyword matching and token helpers. |
| `Parser/tokenizer.c` (3.12) | C tokenizer | In 3.13 this was split into `Parser/lexer/lexer.c` and related files. |
| `Parser/Python.asdl` | AST schema | The `ast` module and AST node shapes derive from it. |
| `Lib/tokenize.py` | Pure-Python tokenizer | Excellent oracle, but not guaranteed byte-for-byte identical to the C tokenizer on malformed input. |
| `Lib/ast.py`, `symtable`, `dis` | AST / scope / bytecode inspection | Useful for differential oracles, not for language definition. |
| Language Reference | Normative prose | Occasionally less precise than the parser; prefer CPython for edge cases. |
| PEPs | Feature specifications | PEP 701, 695, 634–636, 572, 570, 654, 479, 380, 667, 649. |

### 2.1 Tokenizer and the INDENT/DEDENT algorithm

The tokenizer is a separate stage from the PEG parser. Its rules matter:

- Source is decoded using PEP 263 encoding declarations in the first two lines, defaulting to UTF-8 (PEP 3120). A UTF-8 BOM is handled; undecodable source is a `SyntaxError`.
- Physical lines are joined into logical lines by explicit backslash continuation and by implicit continuation inside `()`, `[]`, and `{}`.
- A backslash continuation cannot be used to split indentation: the indentation of the first physical line determines the logical line's indentation.
- Blank lines and comment-only lines at module level do not produce `NEWLINE` and do not affect the indentation stack. Interactive mode has special blank-line handling.
- The indentation stack starts with `0`. At the start of each logical line, with parenthesis nesting level 0:
  - equal indentation: nothing;
  - greater indentation: push the new column and emit one `INDENT`;
  - smaller indentation: pop until a matching level, emitting one `DEDENT` per pop; a column not present on the stack is an indentation error.
- Tabs expand to the next multiple of 8 columns. CPython also tracks an alternate column (`ALTTABSIZE = 1`) and raises `TabError` when tab/space mix makes the meaning depend on tab width, even if the ordinary column comparison happens to agree.
- `MAXINDENT` is 100 and `MAXLEVEL` (parenthesis nesting) is 200 in 3.12. Exceeding them is an error, not an unlimited resource.
- At end of file, pending `NEWLINE`, all open `DEDENT`s, and `ENDMARKER` are emitted.

The grammar consumes `NEWLINE`, `INDENT`, and `DEDENT`; it does not itself compute indentation. A lexer that emits indentation tokens lazily or recomputes them in the parser will diverge on interactive input, comments, and error recovery.

### 2.2 Keywords and soft keywords

Reserved keywords in 3.12:

```
False None True and as assert async await break class continue def del
elif else except finally for from global if import in is lambda nonlocal
not or pass raise return try while with yield
```

Soft keywords in 3.12 (confirmed in `Parser/parser.c`):

```
_  case  match  type
```

Soft keywords are lexed as ordinary `NAME` tokens and recognised only in grammatical positions. Therefore `match = 1`, `case = 2`, `type = 3`, and `_ = 4` are legal identifiers; `match x:` at statement start starts a match statement; `type X = int` starts a type alias; `_` is a wildcard only inside a pattern. Hard keywords cannot be used as identifiers.

### 2.3 f-strings (PEP 701, 3.12)

3.12 replaces the old “string with holes” tokenization with dedicated `FSTRING_START`, `FSTRING_MIDDLE`, and `FSTRING_END` tokens, and parses replacement fields with the full expression grammar. Consequences:

- The same quote character can be reused inside a replacement field: `f"{"nested"}"`.
- Backslashes are allowed in expressions: `f"{'\n'.join(xs)}"`.
- Comments and newlines are allowed inside replacement fields (subject to the usual bracket rules).
- Arbitrary nesting of f-strings is allowed.
- Conversion is `!s`, `!r`, or `!a`; a format spec follows `:`; the debug form `=` preserves the source text of the expression and its surrounding whitespace, then applies conversion/format.
- Format specs can contain nested replacement fields, e.g. `f"{x:{width}.{precision}}"`.
- Adjacent string literals still concatenate, including f-strings and plain strings. Prefixes are case-insensitive; `f`/`F` may combine with `r`/`R`, but not with `b` or `u`.
- The AST is `JoinedStr` with `Constant` and `FormattedValue` nodes. The expression is evaluated at runtime in the enclosing scope, then `format(value, spec)` is applied after the conversion.

### 2.4 Match statement (PEP 634, 3.10+)

`match` and `case` are soft keywords. The subject is a `subject_expr`: a named expression, or a comma-separated tuple (so an unparenthesised tuple is allowed). The statement has one or more indented `case` blocks, each with an optional `if` guard. There is no fallthrough: the first matching case runs, then control leaves the `match`.

Pattern forms:

| Pattern | Notes |
|---|---|
| Literal | Numbers, strings, `None`, `True`, `False`; singleton literals are identity-sensitive (`case True` does not match `1`). |
| Capture | A bare name always succeeds and binds. |
| Wildcard | `_` always succeeds and binds nothing. |
| Value | Dotted name such as `Color.RED`; resolved at runtime and compared with `==`. |
| Group | `(p)` is grouping, not a sequence pattern. |
| Sequence | `[p, ...]`, `(p, ...)`, or open `p, ...`; at most one `*rest`; strings/bytes/bytearray never match. |
| Mapping | `{key: p, ...}` and optional `**rest`; keys use `==`; lookup uses the two-argument `get()`. |
| Class | `Cls(p, k=p)`; `isinstance` then attribute lookup; positional args use `__match_args__`. |
| OR | `p1` or `p2` separated by a vertical bar; alternatives must bind the same names. |
| AS | `p as name`. |

Sequence patterns succeed only for classes that are registered as `collections.abc.Sequence`, inherit from one, or have CPython's `Py_TPFLAGS_SEQUENCE` bit (list, tuple, range, array, deque, memoryview, and subclasses). Mapping patterns similarly require `collections.abc.Mapping` registration or `Py_TPFLAGS_MAPPING` (dict, mappingproxy). This is stricter than “has `__getitem__`” and is a common source of bugs. **verify** the exact flag-based behaviour if implementing without CPython's type flags.

### 2.5 Walrus, positional-only parameters, PEP 695, async

- **Walrus (`:=`, PEP 572):** only a bare `NAME` may be the target; attribute/subscript targets are syntax errors. It has low precedence and usually needs parentheses. In a comprehension it binds in the nearest enclosing non-comprehension scope, not in the comprehension's implicit scope. It is forbidden in a comprehension's iterable expression and in a comprehension in a class body.
- **Positional-only (`/`, PEP 570):** parameters before `/` cannot be passed by keyword. A positional-only name may still be collected by `**kwargs` under the same name. Ordering is: positional-only, positional-or-keyword, `*`/`*args` keyword-only, `**kwargs`.
- **PEP 695 type parameters:** `class C[T]`, `def f[T](...)`, `type Alias[T] = ...`, bounds `T: Bound`, constraints `T: (A, B)`, variadic `*Ts`, `**P`. They introduce a dedicated annotation scope; type parameters are visible in the class body and in annotations, but are not class attributes. Bounds, constraints, and alias values are evaluated lazily and cached. `__type_params__` exposes them. PEP 696 adds defaults in 3.13 (`T = int`), with ordering restrictions.
- **Async (PEP 492, 525, 530):** `async def` creates a coroutine function; `await` is valid only in an async function (except top-level-await compilation modes used by tools such as an asyncio REPL). `async for` uses `__aiter__`/`__anext__`; `async with` uses `__aenter__`/`__aexit__`; async comprehensions are allowed in async functions. Async generators combine `async def` and `yield`.

## 3. Feature inventory for a compatibility matrix

Legend for “Pipeline”: **L** lexing, **P** parsing, **S** semantic analysis/name binding, **R** runtime/object model, **C** code generation/IR. Most features touch several; the codes indicate where the non-trivial work lies. Difficulty is implementation risk in a Go compiler that must preserve CPython semantics, not source-code size.

### 3.1 Lexical

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| Source decoding, encoding cookies, BOM | L | Low | Well-specified; mostly a decoder plus line index. |
| Physical/logical lines, explicit and implicit joining | L | Medium | Backslash, bracket nesting, comments, and interactive edge cases interact. |
| Indentation, tabs, `INDENT`/`DEDENT`, alternate columns | L | Medium | Must match 8-column expansion, `TabError`, and the 100-level limit. |
| Unicode identifiers and NFKC normalisation | L, S | Medium | Python identifiers are NFKC-normalised (PEP 3131); Go identifiers are not. |
| Numeric literals (bases, underscores, imaginary, huge ints) | L, P | Medium | Lexing is simple; arbitrary precision and edge syntax are not. |
| String literals, escapes, raw/bytes prefixes, adjacent concatenation | L, P | Medium | Escape rules, `\N{...}`, bytes/str separation, concatenation type checks. |
| f-strings (PEP 701) | L, P, S | High | Tokenizer/parser feedback, nested quotes, format-spec grammar, debug `=`. |
| Comments, type comments, `# type: ignore` | L, P | Low | Ignored semantically, but positions and type-comment grammar matter. |
| Operators, delimiters, precedence | L, P | Low | Mostly a table, but `**`/unary and `not`/comparison precedence are easy to botch. |

### 3.2 Statements

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| Simple statements, semicolons, `pass` | P, C | Low | Straightforward sequencing. |
| Assignment: chained, unpacking, starred, annotated, augmented | P, S, C | Medium | Target order, evaluation order, `__iadd__`, annotation rules. |
| `del`, `global`, `nonlocal` | P, S | Medium | Compile-time binding rules and error cases. |
| `if`/`elif`/`else`, `while`/`else`, `for`/`else` | P, C | Low | `else` runs only on normal exhaustion; `break` skips it. |
| `try`/`except`/`else`/`finally`, `raise`, `assert` | P, S, C | Medium | Matching, chaining, cleanup, `__debug__`. |
| `with` | P, S, C | Medium | Multiple managers, suppression, exception replacement. |
| `def`, `class`, decorators | P, S, C | Medium | Decorator order and class-body execution are subtle. |
| `match` | P, S, C | High | Pattern grammar, binding rules, `__match_args__`, protocol checks. |
| `type` alias and PEP 695 type parameters | P, S, C | High | New scope kind, lazy evaluation, runtime type objects. |
| `import` / `from ... import ...` | P, S, C | Medium | Statement binding is easy; the import system is not. |
| `async def` / `async for` / `async with` | P, S, C | High | Requires coroutine and async-iterator runtime support. |

### 3.3 Expressions

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| Literals and collection displays | P, C | Low | Straightforward, except huge ints and exact float parsing. |
| Calls: positional, keyword, `*args`, `**kwargs` | P, S, C | Medium | Argument binding, duplicates, positional-only interaction. |
| Attribute, subscript, slicing | P, S, C | Medium | Descriptors, `__getitem__`, slice objects, negative indices. |
| Arithmetic, bitwise, shifts, precedence | P, S, R | Medium | Arbitrary-precision ints and floor-division sign rules. |
| Comparisons, chaining, `is`, `in` | P, S, R | Medium | Reflected comparisons, identity shortcuts, `__contains__` fallback. |
| Boolean ops, conditional expression, lambda | P, S, C | Low | Short-circuiting and operand-returning semantics. |
| Walrus (`:=`) | P, S, C | Medium | Scope rules and context restrictions. |
| Comprehensions (list/set/dict/generator, async) | P, S, C | High | Implicit scope, outermost iterable evaluation, walrus binding, PEP 709 frames. |
| Starred unpacking in displays and calls | P, S, C | Medium | Ordering, duplicate keyword detection, iterator consumption. |
| `await` / `yield` expressions | P, S, C | High | Suspension, delegation, frame state. |

### 3.4 Object-oriented programming

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| Class creation, bases, keywords, class body | P, S, R | High | `__prepare__`, metaclass call, namespace mapping, `__init_subclass__`. |
| `__slots__` | S, R | High | Slot descriptors, no `__dict__`, inheritance rules, weakrefs. |
| Operator overloading and reflected operators | S, R | High | Subclass priority, `NotImplemented`, in-place fallback. |
| Dynamic attributes (`__getattr__`, `__getattribute__`, `__setattr__`) | S, R | Medium | Every attribute access goes through the protocol. |

### 3.5 Functions and closures

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| Parameters, defaults, keyword-only, positional-only | P, S, C | Medium | Binding order, duplicate detection, defaults evaluated at def time. |
| Annotations | P, S, R | Medium | 3.12 eager evaluation; local annotations are not evaluated; PEP 649 differs. |
| Closures, cells, late binding | S, R | High | Shared cells, loop-variable capture, `nonlocal` writes. |
| Decorators (function and class) | P, S | Medium | Bottom-up application; descriptor interaction. |
| Recursion and call stack | R | Medium | Python recursion limits and `RecursionError` are observable. |
| `__class__` cell and zero-argument `super()` | S, R | Medium | Implicit closure created by the compiler. |
| Function metadata (`__name__`, `__qualname__`, `__defaults__`, `__code__`) | S, R | Medium | Required by decorators, `inspect`, and tracing. |

### 3.6 Exceptions

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| Built-in exception hierarchy | R | Low | A fixed tree; `BaseException` vs `Exception` matters. |
| `try`/`except` matching, tuples, bare `except` | P, S, C | Medium | `isinstance` matching and handler ordering. |
| `raise`, bare `raise`, `raise ... from ...` | P, S, C | Medium | Re-raise and cause semantics. |
| `__context__`, `__cause__`, `__suppress_context__`, tracebacks | S, R | High | Chaining and traceback construction are observable. |
| `finally` interaction with `return`/`break`/`continue` | S, C | High | Cleanup can discard pending control flow or exceptions. |
| Exception groups and `except*` (PEP 654) | P, S, R | High | Splitting, merging, and nested groups. |
| `assert`, `__debug__`, `-O` | P, S | Low | Compile-time elimination changes behaviour. |

### 3.7 Iteration and generators

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| Iterator protocol and `for` | S, R | Medium | `__iter__`/`__next__`, sequence fallback, `StopIteration`. |
| `iter`, `next`, default values, `StopIteration` | R | Medium | Built-in protocol edge cases. |
| Generators: `yield`, `send`, `throw`, `close` | S, R | High | Suspended frames and injected exceptions. |
| `yield from` delegation | S, R | High | Forwards send/throw/close and captures return value. |
| Generator expressions | P, S, R | Medium | Lazy evaluation; outermost iterable evaluated immediately. |
| PEP 479 (`StopIteration` → `RuntimeError`) | S, R | Medium | Must not let `StopIteration` escape a generator. |
| Async generators (`async def` + `yield`) | S, R | High | `__aiter__`, `__anext__`, `athrow`, `aclose`, finalisation. |

### 3.8 Async

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| `async def`, `await`, `async for`, `async with` | P, S, C | High | Suspension and protocol integration. |
| Coroutine object and `send`/`throw`/`close` | S, R | High | Mirrors generators with different result protocol. |
| Async comprehensions | P, S, R | High | Implicit async scope and `await` restrictions. |
| Event loop and `asyncio` | R | Very high | Large surface, cancellation, scheduling, I/O. |
| Cancellation, timeouts, task groups | R | High | `CancelledError` and cleanup semantics. |

### 3.9 Imports and modules

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| `import` statement binding | P, S | Medium | `import a.b` binds `a`; `from a import b` binds `b`. |
| Finders, loaders, specs (PEP 451) | R | Very high | Path hooks, meta-path hooks, namespace packages. |
| `sys.modules` caching and import lock | R | High | Exactly-once execution, circular imports, failed-import cleanup. |
| Packages, `__init__.py`, `__path__`, relative imports | R | High | `__package__` and `__name__` rules. |
| Module `__getattr__`, `__all__`, `__dir__` | R | Medium | PEP 562 and star-import rules. |
| `importlib.reload` | R | High | Re-executes in the existing module namespace. |
| Frozen modules, zipimport, `.pth` files | R | High | CPython-specific startup/path machinery. |

### 3.10 Decorators

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| Function decorator application order | P, S | Low | Applied bottom-up after the function object is created. |
| Class decorators | P, S | Medium | Applied after class creation, replacing the binding. |
| Decorator expressions and arguments | P, S | Medium | Evaluated at definition time, left-to-right/top-to-bottom. |
| Descriptor interaction (`staticmethod`, `classmethod`, `property`) | S, R | Medium | Built-in descriptors have specific binding rules. |
| `functools.wraps` metadata | R | Low | `__wrapped__`, `__name__`, `__qualname__`, `__doc__`, `__dict__`. |

### 3.11 Context managers

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| `with` protocol (`__enter__`/`__exit__`) | S, R | Medium | `as` binding, exception arguments, suppression. |
| Multiple managers and parenthesised managers | P, S | Low | Enter left-to-right, exit right-to-left. |
| Exception suppression and replacement | S, R | Medium | Truthy `__exit__` suppresses; raising inside `__exit__` replaces. |
| `async with` | S, R | High | Awaitable enter/exit. |
| `contextlib` helpers | R | Medium | `contextmanager`, `ExitStack`, `suppress`, `nullcontext`. |

### 3.12 Descriptors, metaclasses, and MRO

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| Data vs non-data descriptors | S, R | High | Precedence differs for instance and class access. |
| `__get__` on type vs instance | S, R | High | `C.d` passes `None, C`; `c.d` passes `c, type(c)`. |
| `__set_name__` | S, R | Medium | Called during class creation, once per descriptor, before `__init_subclass__`. |
| C3 linearisation | S, R | High | Must reject inconsistent hierarchies exactly. |
| Metaclass conflict rules | S, R | Very high | Derived metaclass must subclass every base metaclass. |
| `super` and `__class__` cell | S, R | High | Descriptor lookup starting after the defining class. |
| ABC registration and `__subclasshook__` | R | High | `isinstance`/`issubclass` can be virtual. |
| `__getattribute__` / `__getattr__` / `__setattr__` | R | High | Attribute access is fully programmable. |

### 3.13 Introspection

| Feature | Pipeline | Difficulty | Why |
|---|---|---|---|
| `type`, `isinstance`, `issubclass` | R | Low | Core object model, including virtual subclasses. |
| `__dict__`, `vars`, `dir`, `__slots__` | R | Medium | Mapping proxies, ordering, dynamic attributes. |
| `__name__`, `__qualname__`, `__module__`, `__doc__`, `__annotations__` | S, R | Medium | Exact values are visible to frameworks. |
| Frames, `sys._getframe`, `f_back`, `f_lineno` | R | High | Requires a real frame model, not just Go call stacks. |
| `locals()` / `f_locals` | R | High | 3.12 and 3.13 semantics differ (PEP 667). |
| Tracing/profiling (`sys.settrace`, `setprofile`, `sys.monitoring`) | R | Very high | Line/opcode events and frame lifecycle. |
| `compile`, `eval`, `exec`, `ast` | P, S, R | High | Dynamic compilation and namespace semantics. |
| `gc`, `weakref`, finalisers, `__del__` | R | Very high | Object lifetime is observable and implementation-dependent. |

### 3.14 Standard library surface

The stdlib is not a single feature. A compatibility matrix should track at least these tiers.

| Tier | Examples | Difficulty | Why |
|---|---|---|---|
| Builtins and core types | `print`, `len`, `range`, `int`, `str`, `list`, `dict`, `tuple`, `set`, `bytes` | High | Semantics are the language; not optional. |
| Numeric/math | `math`, `cmath`, `decimal`, `fractions`, `statistics` | High | Exact numeric behaviour and formatting. |
| Collections/iteration | `collections`, `itertools`, `functools`, `heapq`, `bisect` | Medium | Pure Python but performance- and protocol-sensitive. |
| Text/data | `re`, `json`, `csv`, `string`, `textwrap` | High | `re` is a large, subtle engine; JSON numbers/strings expose numeric semantics. |
| Time | `datetime`, `time`, `zoneinfo` | High | Calendar arithmetic, time zones, platform data. |
| I/O and OS | `io`, `os`, `pathlib`, `sys`, `subprocess`, `socket` | Very high | Platform integration; likely a staged, explicitly limited surface. |
| Typing/metaprogramming | `typing`, `dataclasses`, `enum`, `abc`, `inspect` | High | Depends on annotations, descriptors, metaclasses, `__mro_entries__`. |
| Async | `asyncio`, `contextlib`, `queue` | Very high | Event loop, cancellation, I/O. |
| C extensions / buffer protocol | `array`, `struct`, `memoryview`, third-party C modules | Very high | CPython C API and `Py_buffer`; not implied by language compatibility. |

## 4. Hardest semantic requirements and CPython edge cases

These are the places where a plausible implementation is usually wrong. Each item should become a conformance fixture.

### 4.1 Name binding and scopes

- **LEGB:** local, enclosing function scopes, global, builtins. Module and class namespaces are not function scopes. A name assigned anywhere in a function is local for the whole function, unless declared `global`/`nonlocal`; reading it before assignment, or after `del`, raises `UnboundLocalError`, not `NameError`.
- **Class scope is special.** A class body executes in a fresh namespace mapping. Names defined earlier in the class body are visible later in that body. A method does **not** close over the class namespace: a method in a class whose body binds `x = 1` and returns `x` resolves `x` globally, not to `C.x`. A class body nested in a function can see the function's locals, but methods still cannot see the class namespace.
- **`nonlocal`** binds to the nearest enclosing *function* scope that has the name. It cannot target module globals or class namespaces. If no binding exists, it is a `SyntaxError`. `global`/`nonlocal` declarations are compile-time and conflicting use/assignment order is a syntax error.
- **Comprehension scoping.** A comprehension has an implicit function scope; its iteration variable does not leak. The outermost iterable expression is evaluated in the enclosing scope. A walrus inside a comprehension binds in the nearest enclosing non-comprehension scope, skipping all comprehension scopes. A walrus is forbidden in the comprehension's iterable expression and in a comprehension in a class body. A comprehension in a class body cannot see class variables; it resolves names through the enclosing function/global scopes.
- **PEP 709 (3.12)** inlines list/dict/set comprehensions, so they no longer create a visible frame (except where the compiler still needs one). This is observable through `sys._getframe`, tracing, and `locals()`; generator expressions still create a frame. Semantics of the iteration variable are unchanged.
- **`__class__` cell.** When a method uses `__class__` or zero-argument `super()`, the compiler creates a `__class__` cell referring to the class being defined. The class body itself cannot read `__class__`; a nested function inside a method that calls bare `super()` raises `RuntimeError: super(): no arguments`, because it has no first argument. `super(C, self)` is explicit and works.
- **Late binding and defaults.** Closures capture variables (cells), not values; a lambda created in a loop sees the final value unless a default/factory captures it, and `nonlocal` writes are shared. Default arguments are evaluated once at `def` time, left to right, in the defining scope (not the parameter scope), so mutable defaults are shared; `__defaults__`/`__kwdefaults__` expose them.
- **Name mangling:** identifiers with two leading underscores (and at most one trailing underscore) in a class body and its methods are mangled to `_ClassName__name`; dunder names are not mangled. This is compile-time and applies to attribute names, not string contents.

### 4.2 Object model, descriptors, MRO, operators

- **Descriptor precedence for `obj.attr`:** (1) data descriptors found in `type(obj).__mro__` (types defining `__set__` or `__delete__`), (2) `obj.__dict__`, (3) non-data descriptors and other class attributes, (4) `__getattr__` if lookup raised `AttributeError`. `__getattribute__` runs for every access; `__getattr__` is only a fallback.
- **Descriptor `__get__` arguments:** class access `C.d` calls `d.__get__(None, C)`; instance access `c.d` calls `d.__get__(c, type(c))`. A descriptor can distinguish them. `super(C, c).d` starts lookup after `C` and passes the instance and its actual type.
- **Class attribute access** uses the metaclass's `__getattribute__`: data descriptors on the metaclass take precedence over the class's own namespace; the class MRO is consulted next; non-data metaclass attributes are a later fallback. `property` on a metaclass is a data descriptor, so it intercepts `C.attr`.
- **`__set_name__`** is called by `type.__new__` for each descriptor in the new class's namespace, with `(owner, name)`, after the namespace is complete and before the parent's `__init_subclass__`. It is not called for inherited descriptors. Errors propagate out of class creation.
- **C3 linearisation:** `L[C] = [C] + merge(L[B1], ..., L[Bn], [B1, ..., Bn])`, where `merge` repeatedly takes the head of the first list that does not appear in the tail of any other list; if none exists, `TypeError`. `object` is last. `__mro__` is the resulting tuple; `super` walks it after the defining class.
- **Metaclass conflict:** for `class Q(B1, ..., Bn, metaclass=M)`, `M` must be a (non-strict) subclass of `type(Bi)` for every base. Otherwise `TypeError: metaclass conflict`. `__prepare__` is looked up on the metaclass (or inherited); its returned mapping is the class namespace. `type.__new__` performs MRO construction, `__set_name__`, and `__init_subclass__`; the metaclass `__init__` runs after.
- **`__mro_entries__`:** non-type bases are converted before MRO construction by calling `base.__mro_entries__(bases)`, which must return a tuple of types. PEP 560; essential for `typing.Generic` aliases and many libraries.
- **`__slots__`:** creates slot descriptors (data descriptors) and suppresses `__dict__` unless `__dict__` is itself listed. Slots are per-class; a subclass without `__slots__` regains a `__dict__`. Slot names are mangled like other class-body identifiers. `__weakref__` is only available if requested or inherited.
- **Operator overloading:** for `a + b`, try `type(a).__add__(a, b)`; if it returns `NotImplemented`, try `type(b).__radd__(b, a)`; if both fail, `TypeError`. If `type(b)` is a proper subclass of `type(a)` and overrides the reflected method, `b.__radd__` is tried first. In-place `a += b` tries `__iadd__`, then falls back to `__add__`/`__radd__`, and rebinds the target.
- **Rich comparisons and chaining:** `a < b` tries `a.__lt__(b)`, then `b.__gt__(a)`; `a == b` tries `__eq__` both ways and falls back to identity (`a is b`) if both return `NotImplemented`; `!=` similarly tries `__ne__`. Ordering with no implementation raises `TypeError`. `a < b < c` evaluates `b` once and short-circuits. `is` is identity; `in` uses `__contains__`, falling back to iteration.
- **`__init_subclass__`** is called on the immediate parent with the new class and any class-header keyword arguments; it is an implicit classmethod. `__set_name__` ordering relative to it is observable and must be preserved.

### 4.3 Exceptions and cleanup

- **Hierarchy:** `BaseException` is the root; `Exception` is the normal application base. `KeyboardInterrupt`, `SystemExit`, and `GeneratorExit` are not `Exception`. A bare `except:` catches `BaseException`; `except Exception` does not.
- **Chaining:** raising `X` while handling `Y` sets `X.__context__ = Y`. `raise X from Y` sets `X.__cause__ = Y` and `X.__suppress_context__ = True`; `raise X from None` sets the cause to `None` and suppresses context. Bare `raise` re-raises the current exception with its traceback. `__traceback__` is mutable and can be extended with `with_traceback`.
- **`finally`:** normal completion of `finally` preserves a pending exception or return. A `return`, `break`, or `continue` executed inside `finally` discards the pending exception/control flow. 3.12 is silent; 3.14+ warns (PEP 765); 3.15 still warns by default, and warning-as-error makes it `SyntaxError`. An exception raised in `finally` replaces the pending one and normally chains it via `__context__`.
- **`with`:** `__enter__` is called first; if it raises, `__exit__` is not called. On normal exit, `__exit__(None, None, None)`. On exception, `__exit__(type, value, tb)`; a truthy return suppresses the exception. An exception raised by `__exit__` replaces the original and is chained. Multiple managers enter left-to-right and exit right-to-left.
- **Exception groups / `except*` (PEP 654):** `ExceptionGroup` and `BaseExceptionGroup` carry a sequence of exceptions. `except*` matches a subgroup and binds an exception group, not a single exception; multiple `except*` clauses may run. `except` (without `*`) sees the group object, not its members. Mixing `except` and `except*` in one `try` is a syntax error.

### 4.4 Generators, iteration, and async iteration

- **Iterator protocol:** `iter(obj)` calls `__iter__` and requires the result to have `__next__`; a sequence fallback via `__getitem__(0), __getitem__(1), ...` exists for older-style objects. `for` calls `iter()` once and `next()` until `StopIteration`; it does not swallow other exceptions. `next(it, default)` returns the default only for `StopIteration`.
- **Generator states:** created, running, suspended, closed. `send(None)` starts a generator; sending a non-`None` value before the first yield is a `TypeError`. `throw(exc)` raises at the suspension point; `close()` throws `GeneratorExit`. A generator that catches `GeneratorExit` and yields again raises `RuntimeError: generator ignored GeneratorExit`; `close()` is idempotent. Since PEP 479, an escaping `StopIteration` becomes `RuntimeError` with the original as `__cause__`.
- **`return` in a generator** raises `StopIteration(value)`. `yield from` forwards `send`, `throw`, and `close` to the subiterator, returns the subiterator's `StopIteration.value`, and propagates other exceptions. This is PEP 380 delegation, not a simple loop.
- **Generator expressions** evaluate the outermost iterable immediately, then are lazy. They create a frame, unlike 3.12's inlined list/dict/set comprehensions.
- **Async iteration:** `__aiter__` must return an object with `__anext__`; `__anext__` returns an awaitable and raises `StopAsyncIteration` to end. `async for`, `async with`, and async comprehensions integrate with the event loop. Async generators implement `__aiter__`/`__anext__`, plus `asend`, `athrow`, and `aclose`; finalisation is scheduled through the event loop's async-generator hooks. `anext()` is a builtin since 3.10.

### 4.5 Numbers, strings, hashing, containers

- **Integers** are arbitrary precision. `//` floors toward negative infinity; `%` has the sign of the divisor; `divmod` is consistent: `-7 // 2 == -4`, `-7 % 2 == 1`, `7 % -2 == -1`. `/` produces a `float` and can raise `OverflowError` for huge ints. `0 ** 0 == 1`; a negative exponent produces a float. Bitwise operations behave as infinite two's-complement. Shift counts must be non-negative.
- **Int/str conversion** is limited by `sys.set_int_max_str_digits` (default 4300 digits since 3.11); this is observable. `int()` accepts bases, underscores, and surrounding whitespace, and permits leading zeroes in base 10; integer *literals* do not (except zero). `int(float)` truncates toward zero; `round()` uses banker's rounding.
- **Floats** are IEEE-754 binary64. `repr`/`str` use the shortest decimal string that round-trips to the same float, with scientific notation when the exponent is < -4 or >= 16 (`1e+16`, `1e-05`, but `1e15` and `0.0001` in fixed form). `-0.0` is distinct from `0.0` for `repr`, `copysign`, and signed-zero arithmetic, but equal and equal-hash. `nan != nan`; `nan` hashing is not a stable value across runs. Huge int-to-float conversion raises `OverflowError`.
- **Strings** are sequences of Unicode code points, not bytes or grapheme clusters. `len("é")` is 1 for a composed character and 2 for `"e" + U+0301`; indexing and slicing count code points. CPython stores latin-1/UCS-2/UCS-4 internally (PEP 393), but that representation is not part of the language. Lone surrogates are representable in `str` (`"\ud800"`), but UTF-8 encoding rejects them unless `surrogatepass` is used. Source default encoding is UTF-8; identifiers are NFKC-normalised and restricted to XID_Start/XID_Continue. **Bytes** index to `int` and slice to `bytes`; `bytearray` is mutable; there is no implicit `str`/`bytes` conversion in Python 3.
- **Hash/equality contract:** `a == b` implies `hash(a) == hash(b)`. Mutable containers are unhashable. A class that defines `__eq__` without `__hash__` gets `__hash__ = None` (unhashable); defining `__hash__` explicitly restores it. `hash(-1) == -2` because `-1` is reserved as an error sentinel. String/bytes hashes are randomised per process unless `PYTHONHASHSEED` is fixed. Dict/set lookup uses hash then equality, with an identity fast path.
- **Dict order** is insertion order, guaranteed since 3.7. Updating an existing key keeps its position; deleting and reinserting moves it to the end. `popitem()` is LIFO. Views are live. `OrderedDict` equality is order-sensitive; plain `dict` equality is not. Changing a dict's size during iteration raises `RuntimeError` (replacing a value does not).
- **Sorting** is stable (Timsort) and uses only `<`. `key` is called once per element. `reverse=True` preserves stability among equal keys. Mutating the list during `sort` can raise `ValueError`. Do not implement sorting with a non-stable or comparison-inconsistent algorithm.
- **Truthiness:** `bool(x)` calls `__bool__`, then `__len__` (which must return a non-negative integer), else `True`. Empty containers, `0`, `0.0`, `""`, `None`, and `False` are false. `and`/`or` return operands, not coerced booleans, and short-circuit.
- **Augmented assignment** evaluates the target's primary and subscript/attribute **before** the right-hand side. For `a[i] += b`: evaluate `a`, evaluate `i`, get `a[i]`, evaluate `b`, apply in-place operator, then `a[i] = result`. For `a.x += b`: evaluate `a`, get `a.x`, evaluate `b`, apply, then set `a.x`. The subscript/index expression is evaluated once. `__iadd__` may mutate and return `self`; if absent, `__add__`/`__radd__` is used and the name is rebound.
- **Chained assignment** `a = b = expr` evaluates `expr` once and assigns left-to-right. Unpacking assigns targets left-to-right, including starred targets; a starred target always receives a list.

### 4.6 Imports, modules, frames, annotations

- **Import caching:** `sys.modules` is checked first; a module executes at most once per interpreter. `import a.b` binds `a` in the local namespace and loads `a.b`; `from a import b` binds `b`. A failed import is removed from `sys.modules`, and a partially initialised module is visible during circular imports. Setting `sys.modules[name] = None` blocks the import with `ImportError` (verify exact message across versions).
- **Packages and reload:** `__init__.py` executes; `__path__` controls submodule search; relative imports use `__package__`; namespace packages (PEP 420) have no `__init__.py` and a computed `__path__`; module-level `__getattr__` (PEP 562) is a fallback. `importlib.reload` re-executes in the existing namespace, so removed definitions can linger.
- **Frames:** `sys._getframe(n)` exposes `f_back`, `f_code`, `f_globals`, `f_builtins`, `f_locals`, `f_lineno` (writable, affecting the next executed line), and `f_trace`. Generators/coroutines keep suspended frames alive. This requires a runtime frame abstraction; a native Go stack is not sufficient.
- **`locals()` in 3.12:** in an optimized (function) scope it returns a dict populated from the current fast locals; the same dict object is returned for a given frame and refreshed on each call, and mutating it does **not** update fast locals. In 3.13 PEP 667 makes `f_locals` a write-through proxy and `locals()` an independent snapshot; class/module scopes remain direct namespace mappings. A 3.12 target must implement the 3.12 behaviour.
- **Annotations in 3.12:** function parameter/return annotations are evaluated eagerly at `def` time; class and module variable annotations are evaluated and stored in `__annotations__`; annotations on local variables inside functions are **not** evaluated and have no runtime effect. `from __future__ import annotations` stringises annotations (PEP 563). PEP 695 type-parameter bounds, constraints, and type-alias values are lazy in 3.12. PEP 649 (3.14) replaces eager annotation evaluation with `__annotate__` and `annotationlib`; do not mix the models.
- **`exec`/`eval`:** `exec(code, globals, locals)` uses the supplied mappings; comprehensions and nested functions inside `exec` have their own scoping rules. `eval` compiles in `eval` mode. `compile` mode (`exec`, `eval`, `single`, `func_type`) and future flags affect parsing and name binding.

## 5. What a Go implementation must not silently simplify

Each row is a temptation that produces plausible but wrong Python. “Required stance” is the documentation/implementation position that must be explicit before the feature is claimed.

| Tempting simplification | Why it is wrong | Required stance |
|---|---|---|
| `int` as `int64`/`int` with wraparound | Python ints are arbitrary precision; overflow changes results and hashes. | Implement arbitrary precision. If a temporary bound exists, reject overflow with an explicit diagnostic and mark the feature unsupported. |
| `float` as `float32` or decimal | Python is binary64; repr, rounding, and comparisons differ. | Implement binary64 and shortest-round-trip repr. Document any platform assumption. |
| `str` as UTF-8 bytes, indexing bytes | `len`/index/slice are code-point based; bytes semantics are a different type. | Implement code-point semantics (any internal encoding is fine). Add tests with astral and combining characters. |
| Dicts as unordered Go maps | Insertion order and view behaviour are observable. | Preserve insertion order; implement deletion/reinsert and mutation-during-iteration errors. |
| `is` implemented as value equality | Identity, interning, and `id()` semantics are observable. | Keep identity distinct; never promise interning beyond CPython's documented behaviour. |
| Exceptions as plain Go errors | Python exposes classes, `__context__`, `__cause__`, tracebacks, and `except*`. | Build a Python exception object model; preserve chaining and traceback frames. |
| Ignoring descriptors and using struct fields | Properties, methods, slots, `classmethod`, and `super` all depend on descriptors. | Implement the descriptor protocol before claiming OOP compatibility. |
| Single inheritance only | MRO, `super`, ABCs, and metaclass conflicts are part of the language. | Implement C3 and metaclass rules; otherwise reject multiple inheritance/metaclasses explicitly. |
| Closures capturing by value | Python captures variables in shared cells; late binding is observable. | Implement cells and `nonlocal` writes. Test loop-variable capture. |
| Re-evaluating default arguments per call | Defaults are evaluated once at `def` time; mutable defaults are shared. | Evaluate once and expose `__defaults__`/`__kwdefaults__`. |
| Comprehension loop variable leaking | Python isolates the iteration variable (walrus excepted). | Implement implicit comprehension scope and the walrus binding exception. |
| Eager generators / no `send`/`throw`/`close` | Generators are suspended frames with a full protocol. | Implement suspension, delegation, and PEP 479 before claiming generator support. |
| Async as OS threads or blocking `await` | Coroutine scheduling and cancellation semantics are observable. | Defer async explicitly until a real coroutine runtime exists; do not fake it. |
| Flattening imports to a bundled module table | `sys.modules`, finders, packages, and side effects are observable. | Implement the import protocol or document a deliberately restricted module environment. |
| Fake frames/`locals()` | Debuggers, `inspect`, tracing, and `exec` depend on real frames. | Implement frames before claiming introspection; otherwise mark those APIs unsupported. |
| Ignoring `__slots__` | Memory layout and attribute errors are observable. | Implement slot descriptors; at minimum reject `__slots__` rather than silently adding `__dict__`. |
| Dropping operator overloading/reflected ops | User classes and numeric tower behaviour change. | Implement the full binary-op fallback and subclass priority. |
| Double-evaluating augmented-assignment targets | Side effects and identity differ. | Evaluate target container/index once, before the RHS. |
| Unstable sort | Python guarantees stability. | Use a stable sort and call `key` once per element. |
| `__eq__` without disabling `__hash__` | Python makes such objects unhashable by default. | Set `__hash__ = None` when `__eq__` is defined without `__hash__`. |
| Flattening exception groups | `except*` split/merge semantics are observable. | Implement groups or reject `except*` explicitly. |
| Simplifying `match` to `if`/`elif` on `==` | Capture, class, sequence, mapping, and guard semantics differ. | Implement PEP 634 patterns or reject `match` explicitly. |
| Treating annotations as always strings or always eager | 3.12 eager, `__future__` stringised, PEP 695 lazy, PEP 649 deferred are different. | Pick the 3.12 model, document it, and test each scope. |

## 6. Ordered feature-slice plan

The plan separates “parses” from “executes”. A feature is not supported because its syntax parses; every executable slice needs differential tests against CPython 3.12.

### Slice 0 — Conformance harness and corpus

- Build a fixture runner that executes the same source under CPython 3.12 and Scute and compares stdout, stderr, and exit status; normalise only paths, addresses, and version banners.
- Acceptance: the harness can distinguish pass/fail/skip, records the reference version, and has at least one fixture per language area in this document.

### Slice 1 — Lexer

- Source decoding, line index, comments, operators, names, numbers, strings, indentation.
- Acceptance: token streams match `tokenize` on a corpus covering tabs, blank lines, continuations, Unicode identifiers, raw/bytes strings, and malformed indentation; `TabError`/`IndentationError` cases are classified correctly.

### Slice 2 — Parser and AST (parse-only)

- Full 3.12 grammar, including soft keywords, f-strings, `match`, walrus, positional-only parameters, PEP 695, and async syntax.
- Acceptance: for a valid corpus, the AST structure matches CPython's `ast.dump` after normalising locations; for `Lib/test/test_syntax.py`-style invalid inputs, accept/reject parity with CPython 3.12. Unsupported constructs must produce an explicit diagnostic at this stage, never a silent AST rewrite.

### Slice 3 — First executable milestone: core expressions and control flow

This is the first coherent end-to-end subset. It should run real programs, not just examples.

- Values: arbitrary-precision `int`, `bool`, `None`, `str` (full code-point semantics), basic `float`.
- Expressions: names, literals, arithmetic (`+ - * / // % **`), comparisons and chaining, `and`/`or`/`not`, conditional expressions, calls, `print`.
- Statements: assignment (including chained assignment), `if`/`elif`/`else`, `while`, `break`, `continue`, `pass`.
- Functions: `def` with positional parameters, defaults, `return`, recursion; no closures yet.
- Errors: `NameError`, `UnboundLocalError`, `TypeError`, `ZeroDivisionError`, `OverflowError` with Python exception classes.
- Acceptance:
  - `factorial(100)` prints the exact CPython digits.
  - `-7 // 2 == -4`, `-7 % 2 == 1`, `divmod(-7, 2) == (-4, 1)`.
  - `len("e\u0301") == 2`; astral characters index by code point, not UTF-8 byte.
  - A side-effecting default is evaluated once at `def` time, not once per call.
  - `while`/`break`/`continue` and `if` fixtures match CPython stdout and exit status.
  - Unsupported syntax (e.g. a class) fails with an explicit “not implemented” diagnostic, not a wrong answer.

### Slices 4–11 — Breadth and hardening

| Slice | Scope | Acceptance |
|---|---|---|
| 4. Functions/closures | Full parameter kinds, `*args`/`**kwargs`, cells, `nonlocal`, late binding, `__class__` cell, decorators, function metadata | Closure/loop, mutable-default, argument-binding, and decorator-order fixtures match CPython. |
| 5. Containers/iteration | `list`, `tuple`, `dict`, `set`, `bytes`, slicing, unpacking, comprehensions, `for`/`else`, generators, `yield from`, PEP 479 | Dict-order, stable-sort, slice-assignment, generator-delegation, and `StopIteration` cases match CPython. |
| 6. Classes/object model | Class creation, methods, inheritance, `super`, C3, descriptors, `property`, `staticmethod`, `classmethod`, `__slots__`, operators | Diamond-MRO, descriptor precedence, `__set_name__`/`__init_subclass__` order, slot errors, and reflected-operator fixtures match. |
| 7. Exceptions/context managers | Full hierarchy, `try`/`except`/`else`/`finally`, `raise`/`from`, chaining, tracebacks, `with`, `contextlib`, `except*` | Chaining, `finally`-return, `__exit__` suppression/replacement, and group-splitting fixtures match. |
| 8. Imports/modules | Import binding, packages, `sys.modules`, relative imports, module attributes, a documented stdlib subset | Import-once, failed-import, package/relative-import, and module-`__getattr__` fixtures match; unsupported modules are explicit. |
| 9. Syntax-complete runtime | `match`, full f-strings, PEP 695, annotations, metaclasses, `__mro_entries__`, ABCs | Pattern, f-string conversion/format/debug, type-parameter scope/laziness, annotation-scope, and metaclass-conflict fixtures match. |
| 10. Async | Coroutines, `await`, `async for`/`with`, async generators/comprehensions, a real event loop, then `asyncio` | Coroutine send/throw/close, async iteration, cancellation/cleanup, and `asyncio.run` fixtures match. |
| 11. Introspection | Frames, `locals()`, `sys._getframe`, `inspect`, tracing/profiling, `compile`/`eval`/`exec`, `gc`/`weakref` as scoped | Introspection matches 3.12 (including `locals()` snapshot semantics); unsupported tracing/GC is explicit. |

## 7. Conformance oracles and licensing

CPython's own test suite is the best oracle, but it is not vendored into Scute. The tests are PSF-licensed, depend on `test.support` and CPython internals, and often assert implementation details. Run them from a separate CPython 3.12 checkout and adapt only the cases that are language-level.

### 7.1 Exact test files worth adopting as oracle families

All paths are under `Lib/test/` in the CPython 3.12 tree.

| Area | CPython 3.12 files |
|---|---|
| Grammar/lexing | `Lib/test/test_grammar.py`, `test_syntax.py`, `test_tokenize.py`, `test_fstring.py`, `test_string_literals.py`, `test_source_encoding.py`, `test_utf8source.py`, `test_unicode_identifiers.py` |
| Scope/name binding | `test_scope.py`, `test_class.py`, `test_funcattrs.py`, `test_named_expressions.py`, `test_positional_only_arg.py` |
| Pattern matching | `test_patma.py` |
| Type parameters/annotations | `test_type_params.py`, `test_type_aliases.py`, `test_type_annotations.py`, `test_genericclass.py`, `test_pep646_syntax.py` |
| OOP/descriptors/MRO | `test_descr.py`, `test_metaclass.py`, `test_super.py`, `test_subclassinit.py`, `test_abc.py`, `test_types.py`, `test_dynamicclassattribute.py` |
| Functions/closures | `test_scope.py`, `test_funcattrs.py`, `test_generators.py` |
| Exceptions | `test_exceptions.py`, `test_exception_variations.py`, `test_exception_group.py`, `test_baseexception.py`, `test_traceback.py` |
| Context managers | `test_with.py`, `test_contextlib.py`, `test_contextlib_async.py`, `test_context.py` |
| Generators/iteration | `test_generators.py`, `test_generator_stop.py`, `test_iter.py`, `test_itertools.py`, `test_enumerate.py` |
| Async | `test_coroutines.py`, `test_asyncgen.py`, `test_asyncio/`, `test_contextlib_async.py` |
| Imports | `test_import/`, `test_importlib/`, `test_pkg.py`, `test_pkgutil.py`, `test_zipimport.py`, `test_modulefinder.py` |
| Numbers | `test_int.py`, `test_long.py`, `test_float.py`, `test_complex.py`, `test_bool.py`, `test_int_literal.py`, `test_numeric_tower.py` |
| Strings/bytes/Unicode | `test_unicode.py`, `test_string.py`, `test_string_literals.py`, `test_bytes.py`, `test_unicode_identifiers.py`, `test_unicodedata.py` |
| Containers/hash/sort | `test_list.py`, `test_tuple.py`, `test_dict.py`, `test_set.py`, `test_dict_version.py`, `test_ordered_dict.py`, `test_hash.py`, `test_sort.py`, `test_slice.py` |
| Comparisons/operators | `test_compare.py`, `test_richcmp.py`, `test_operator.py`, `test_augassign.py` |
| Comprehensions | `test_listcomps.py`, `test_dictcomps.py`, `test_setcomps.py` |
| Introspection/compilation | `test_frame.py`, `test_sys.py`, `test_sys_settrace.py`, `test_sys_setprofile.py`, `test_inspect.py`, `test_traceback.py`, `test_dis.py`, `test_compile.py`, `test_ast.py`, `test_symtable.py`, `test_builtin.py` |
| Stdlib semantics | `test_math.py`, `test_cmath.py`, `test_decimal.py`, `test_fractions.py`, `test_statistics.py`, `test_random.py`, `test_datetime.py`, `test_json/`, `test_re.py`, `test_dataclasses/`, `test_enum.py`, `test_functools.py`, `test_collections.py`, `test_typing.py` |

Start with `test_grammar.py`, `test_syntax.py`, `test_tokenize.py`, `test_scope.py`, `test_descr.py`, `test_generators.py`, `test_exceptions.py`, `test_int.py`, `test_float.py`, `test_unicode.py`, `test_dict_version.py`, and `test_sort.py`. They cover the highest-risk semantic seams.

### 7.2 Stdlib modules useful as executable oracles

`ast` (parse trees via `ast.dump`), `dis` (control flow), `tokenize` (tokens/indentation), `symtable` (scope classification), `inspect` (signatures, frames, descriptors), `types` (function/method/module objects), `typing` (PEP 695, generics, annotations), `collections`/`collections.abc` (container protocols), `contextlib` (with/async-with), `importlib` (finders, specs, reload), `asyncio` (coroutines once supported), and `dataclasses`/`enum` (class creation, descriptors, `__match_args__`).

### 7.3 Licensing note

CPython and its test suite are distributed under the **PSF License Agreement (PSF-2.0)**. Do not vendor `Lib/test` into Scute, do not relicense CPython code, and do not present CPython tests as Scute's own. If a test vector or snippet is copied, retain the PSF copyright/license notice and record the source file and commit. Some CPython test data files may carry third-party licenses; check per file. Prefer running tests from a separate checkout and keeping only small, attributed fixtures in Scute's conformance corpus.

## 8. Decisions to settle before implementation

Resolve and document: whether 3.13/3.14 syntax is accepted behind a flag; whether the annotation model is 3.12-eager or PEP 649-style; which introspection APIs (frames, tracing, `eval`/`exec`, `gc`) are required for a compatibility claim; the supported stdlib and platform surface; whether async is implemented with a real event loop or explicitly refused; and whether diagnostics must match CPython's text or only its exception classes and positions.
