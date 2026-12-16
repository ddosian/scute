# Embedded pure-Python standard-library sources

These files are pinned, hand-written implementations of the pure-Python
standard-library subset exposed by the compiler. `//go:embed` in
`internal/stdlib/stdlib.go` ships them inside the `scute` binary, and the
module loader compiles them through the normal frontend and import graph when a
program imports one of the module names. A local file or package with the same
name still wins, matching the search path. Once a local package shadows an
embedded package, missing local children do not fall back to embedded siblings.
The native `_sdl2` FFI binding is not in this directory; its compiler-owned
declaration lives in `internal/native/ffi_bindings.go` and `sdl_ir.go`.

The sources are written against Scute's supported Python subset, not copied
from CPython, because CPython's own modules delegate their core objects to C
accelerators (`_functools`, `_collections`, `itertools`, `_json`, `_sre`) or
rely on features that are still explicit gaps (three-argument `type()`, tuple
subclass construction, executable class annotations, first-class `iter()`/
`str.encode()` helpers). Copying them would not compile; reimplementing them in
the native emitter would violate the "pure Python first" policy. Each file
therefore documents the exact surface it provides and every deliberate
divergence. Unsupported names are absent, so imports and attribute reads fail
explicitly; there is no host standard-library fallback, network access or libc
dependency.

## Contents

| Module / import name | Embedded source | Notes |
|----------------------|-----------------|-------|
| `collections` (package) | `collections/__init__.py` | `Counter`, `defaultdict`, `deque`, `OrderedDict`. The package layout mirrors CPython and imports `collections.abc` through a relative import. |
| `collections.abc` | `collections/abc.py` | Abstract base classes and mixins (`Mapping`, `Sequence`, `Set`, `MutableMapping`, view classes, async/iterator ABCs, etc.); ordinary compiled module, not a package itself. |
| `itertools` | `itertools.py` | Batch 1 original plus expanded P11 combinator surface (`product`, `permutations`, `combinations*`, `accumulate`, `starmap`, `groupby`, `tee`, `cycle`, `compress`, `pairwise`, `batched`). Materialisation/groupby-list/tee-buffer divergences are documented in the file. |
| `functools` | `functools.py` | Batch 1 original (`reduce`, `partial`, `wraps`) plus expanded P11 `lru_cache`, `cache`, `cmp_to_key`, `total_ordering`; no writable function attributes, so cache introspection and `update_wrapper` remain absent. |
| `json` | `json.py` | Batch 2 original plus P11 `dump`/`load`; UTF-8 non-ASCII output, U+00FF `\u` limit, no hooks, 200-level circular cap. |
| `re` | `re.py` | Batch 2 backtracking engine extended with flags (`I`/`M`/`S`/`X`/`A`/`U`), numbered/named backreferences, lookahead and `Pattern.flags`/`groups`/`groupindex`; lookbehind/conditionals/inline flags/possessive quantifiers remain explicit errors. |
| `pathlib` | `pathlib.py` | Batch 2 pure POSIX path type extended with filesystem methods using `os`/native `open`; no symlink resolution or `lstat`, POSIX-only, `Path` is an alias of `PurePosixPath`. |
| `dataclasses` | `dataclasses.py` | Batch 2 decorator subset; requires an explicit `__annotations__` mapping because executable annotations are unavailable. |
| `bisect` | `bisect.py` | Batch 3 (`P11.03`) CPython 3.12-pinned bisection algorithms with `key=`/bounds support. |
| `heapq` | `heapq.py` | Batch 3 heap operations, `nsmallest`/`nlargest` and lazy `merge` (materialises inputs on first use). |
| `string` | `string.py` | Batch 3 constants and ASCII-only `capwords`; `Formatter`/`Template` absent. |
| `textwrap` | `textwrap.py` | Batch 3 `TextWrapper`, `wrap`/`fill`, `shorten`, `dedent`, `indent`; ASCII word/whitespace classification. |
| `statistics` | `statistics.py` | Batch 3 exact-ratio `mean`/`fmean`, medians, mode/multimode and variance/stdev helpers; no `Decimal`/`Fraction`/`NormalDist`. |
| `abc` | `abc.py` | P11.03 `ABC`/`ABCMeta`, abstract decorators, `update_abstractmethods`; virtual registration and subclass hooks are unsupported, and `ABC.__init__` enforces abstractness because metaclass `__call__` is unavailable. |
| `enum` | `enum.py` | P11.03 `Enum`, `IntEnum`, `StrEnum`, `Flag`, `IntFlag`, `auto`, `unique`, `member`, `EnumMeta`; no class iteration/`len` or `Cls(value)` lookup, and `IntEnum`/`StrEnum` are standalone classes. |
| `types` | `types.py` | P11.03 `SimpleNamespace`, `ModuleType`, `NoneType`, `FunctionType`, `LambdaType`; generator/coroutine/method/traceback type aliases are absent rather than faked. |
| `typing` | `typing.py` | P11.03 alias/special-form/TypeVar surface; `NamedTuple`/`TypedDict` absent and `Generic`/`Protocol` subscription is nominal. |
| `datetime` | `datetime.py` | P11.03 `date`, `time`, `datetime`, `timedelta`, `timezone`, `tzinfo`; local time/zone data absent (naive `now`/`today` use UTC), deterministic non-CPython hashes, no `strftime`/`strptime`/`astimezone`/`isocalendar`. |
| `io` | `io.py` | P11.04 `open` alias (only `buffering=-1`) plus `StringIO`/`BytesIO`; iteration returns a generator so `next(stream)` is unsupported, and there is no `newline`/memoryview support. |
| `csv` | `csv.py` | P11.04 `reader`/`writer`/`DictReader`/`DictWriter`, dialects, `QUOTE_*` constants; reader is a generator (no `line_num`), `next(DictReader)` is unsupported, conversions inherit `float()` limits. |
| `posixpath` | `posixpath.py` | P11.04 pure POSIX path helpers registered also as `os.path` (alias shares the same compiled source); string paths only, no symlink/lstat support, `islink` always `False`, `realpath` does not resolve links. |
| `importlib` | `importlib.py` | P11.05 `import_module` (relative names resolve through `__import__` dispatcher), no-op `invalidate_caches`, explicit `NotImplementedError` `reload`. |
| `pygame` (package) | `pygame/__init__.py`, `version.py`, `_error.py`, `_state.py`, `rect.py`, `color.py`, `surface.py`, `display.py`, `event.py`, `time.py`, `draw.py`, `image.py`, `key.py`, `mouse.py`, `font.py`, `mixer/__init__.py`, `mixer/music.py` | P11.06 Scute-native pygame compatibility package over the native `_sdl2` FFI binding (32-bit SDL2 software surfaces, dummy display default, events/time/draw/BMP image). Not upstream pygame and cannot load upstream CPython extensions. `pygame.font` and `pygame.mixer` exist only to raise an explicit import-time `ImportError` naming missing SDL2_ttf/SDL2_mixer; modules such as `sprite`/`transform`/`mask` are not registered and fail with `IMP001`. See `docs/STDLIB.md` for the full surface and divergences. |

The test groups named batch 4, batch 5 and batch 6 in `internal/native/`
correspond to the P11 modules above; the compiler and runtime tests are listed
in `docs/STDLIB.md` §14 (Testing). Embedded source display names in compiler
diagnostics are `<stdlib>/<path>` (for example `<stdlib>/collections/abc.py`),
and embedded packages expose deterministic pseudo `__path__` values such as
`<stdlib>/collections` rather than a host filesystem path.

`os` itself is a native built-in package; its `path` attribute and
`import os.path` alias to the embedded `posixpath` module so `os.path` and
`posixpath` share one compiled module. The `pygame` sources import the native
`_sdl2` binding, which requires an SDL2 shared library at run time; they never
fall back to a host Python pygame installation. Local modules/packages shadow
these embedded modules under the documented search-path and shadowing rules,
and `IMP006` is reported for installed CPython extension files rather than
loading them.
