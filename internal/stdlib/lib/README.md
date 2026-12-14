# Embedded pure-Python standard-library sources

These files are pinned, hand-written implementations of the pure-Python
standard-library subset exposed by the compiler. `//go:embed` in
`internal/stdlib/stdlib.go` ships them inside the `scute` binary, and the
module loader compiles them through the normal frontend and import graph when a
program imports one of the module names. A local file or package with the same
name still wins, matching the search path.

The sources are written against Scute's supported Python subset, not copied
from CPython, because CPython's own modules delegate their core objects to C
accelerators (`_functools`, `_collections`, `itertools`, `_json`, `_sre`) or
rely on features that are still explicit gaps (three-argument `type()`, tuple
subclass construction, executable class annotations). Copying them would not
compile; reimplementing them in the native emitter would violate the "pure
Python first" policy. Each file therefore documents the exact surface it
provides and every deliberate divergence. Unsupported names are absent, so
imports and attribute reads fail explicitly; there is no host standard-library
fallback, network access or libc dependency.

Batch 1 (P7.31) is `collections.py`, `itertools.py` and `functools.py`. Batch 2
(P7.32) is `json.py`, `re.py`, `pathlib.py` and `dataclasses.py`. The dataclasses
module requires an explicit `__annotations__` mapping in the class body because
Scute does not execute annotated assignments yet; the same program is valid
CPython and produces the same fields.
