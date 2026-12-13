# Scute Runtime Design (Research)

Status: **research / proposal only.** Nothing here is implemented; the repo has no commits.
Recommendations are hypotheses to be validated by the phases in §10.

Scope: object model and runtime substrate for a Python 3.12+ compiler/runtime in Go. Assumed
baseline: **Go 1.24+** (`runtime.AddCleanup`, `weak.Pointer`), no `unsafe` in the object model.

Constraints: Python-visible semantics are the product — where CPython cannot be matched cheaply we
take a *documented* divergence (§12) over a silent one; never depend on undefined Go behaviour
(moving GC, pointer arithmetic, finalizer ordering, goroutine destruction); design for a clean
interpreter first, adaptive specialisation later.

---

## 1. Object representation

**(a) Interface over concrete pointer types**

```go
type Object interface{ Type() *Type }

type Int struct { typ *Type; v int64; big *big.Int } // big == nil => machine int
func (o *Int) Type() *Type { return o.typ }
```

A Go interface is two words (itab + data). Storing `*Int` into `Object` **does not allocate**; the
pointer fits the data word. `o.Type()` is one itab indirect call; `o.(*Int)` compares the itab
pointer. All dynamic types are pointers, so `Object` values are always comparable and `a == b`
means (same type, same pointer) — i.e. Python `is`, for free.

**(b) Tagged struct** `struct{ Type *Type; Data any }`. Mutable objects are shared, so call sites
hold `*Object`: you pay a header allocation *and* a boxed `Data` allocation per object, then a type
switch through `any` per operation. Identity becomes "whichever pointer we canonicalise to" and a
value copy silently breaks aliasing — allocation paid for static typing we do not need.

**(c) `unsafe.Pointer`/manual header** `struct{ typ *Type; refcnt int32 }`. Buys a single
allocation and room for refcounts, but Go's GC cannot see through `uintptr`: either pointers stay
real Go pointers (the trick buys nothing) or objects live in a shadow registry / `runtime.Pinner`
with `KeepAlive` everywhere. Such schemes eventually produce use-after-free that only reproduces in
production, and violate the no-`unsafe` constraint.

| Criterion | (a) interface+ptr | (b) tagged struct | (c) unsafe header |
|---|---|---|---|
| Store a value into a slot | 0 alloc, 2 words | 0–1 alloc (boxes), 3 words | 0 alloc, 1 word |
| Alloc per new object | 1 | 2 typical | 1 |
| Dispatch | itab indirect call | type switch on `any` | direct |
| `is` / identity | free (`==`) | needs canonical pointer | free |
| Usable as map key | yes | no (uncomparable `any`) | yes |
| Go GC | ideal, fully traced | payload hidden in `any` | hostile |
| Path to refcount | invasive | invasive | designed in |

**Recommendation: (a).** Allocation, identity and GC behaviour become *defaults* rather than
invariants we hand-maintain, at the same cost class as a CPython `PyObject*`. Refinements:

- **Never dispatch operators through Go interfaces.** `Object` exposes only `Type()`; protocols
  (`tp_add`, `tp_getattro`, `tp_iter`, `mp_subscript`, …) live as slots on `*Type` so builtins can
  be subclassed and monkey-patched. Per-op Go interface methods (`Add(Object) Object`) would make
  builtin behaviour un-patchable and defeat the slot cache.
- **`nil` discipline.** A typed nil in an interface is non-nil and panics on use. Rule: no
  `Object` is ever a typed nil; `None` is a real `*NoneType` singleton; a Go `nil` `Object` means
  "uninitialised slot" and is an internal-error panic (asserted in debug builds).
- **Keep `any` out of `Object`** (avoids itab-by-hash assertions); reserve it for host handles.
- **Allocation.** Go's size classes are adequate; no arena in v1. Two cheap wins first: intern
  literals at compile time; cache small ints (§9). Add per-interpreter free lists only on profile
  evidence.
- **Refcount hook later, if ever:** optional `runtime.AddCleanup` on resource-owning types
  (`*File`, `*Socket`) — not a refcount field, so the object model stays untouched.

---

## 2. Reference counting vs tracing GC

### 2.1 What refcounting makes observable

`__del__` at last-reference death; prompt file close; `weakref` callbacks at dealloc;
`sys.getrefcount`; acyclic garbage freed without `gc.collect()`; cyclic garbage needs
`gc.collect()`; deterministic depth-first dealloc order; `gc.garbage`/`get_objects`/`get_referrers`.

### 2.2 Why CPython refcounts inside Go are wrong

1. **Zero cannot free.** Go owns the memory: at refcount 0 we can clear fields and mark dead, but
   bytes return whenever Go GC runs. Only `__del__` *timing* is bought — not RSS, not `getsizeof`.
2. **Borrowed refs are invisible.** CPython's owned/borrowed convention has no analogue: Go locals,
   interface words, slice elements, closure cells and map slots are all just traced pointers, so
   correct refcounting means instrumenting every store and temporary.
3. **Cycles still need a tracer.** Python makes cycles constantly (`__dict__`↔class, traceback↔
   frame, `__context__` chains), so we would ship refcount *and* a cycle collector *and* still rely
   on Go GC for memory.
4. **Double ownership corrupts.** A manual free while Go still holds the pointer yields a dangling
   pointer the GC will trace: corruption, not a crash.
5. **Cost with no benefit:** atomic incref/decref per assignment, zero memory returned.

### 2.3 Stance: Go GC owns memory, runtime owns semantics

- `__del__`: register `runtime.AddCleanup` on construction. The cleanup **does not run Python**; it
  pushes a job to a per-interpreter `finalizerQueue`; the VM drains it at backward branches and
  call/return safepoints, so finalisers run on the interpreter goroutine between bytecodes.
- Resource types get explicit `close()` plus a cleanup backstop; the idiom remains `with`.
- `gc.collect()` → `runtime.GC()` + queue drain; `disable`/`enable`/`freeze` accepted, ignored;
  `get_objects`/`get_referrers`/`get_referents`/`garbage` unsupported.
- `sys.getrefcount` raises `NotImplementedError` (a fake number would hide bugs).
- `weakref` on Go 1.24 `weak.Pointer`, callbacks from the finalizer queue.

### 2.4 Must-document CPython differences (see D1–D7)

`__del__` not at refcount 0, unspecified time, may be at shutdown or never; **no** finalisation
order, including parent/child; cycles finalised only when Go GC collects them; weakref targets
live longer and callbacks are delayed; `sys.getrefcount` unavailable; `gc` is a stub; RSS lags
liveness. Exceptions in `__del__` still go to `sys.unraisablehook` (we match that). Resurrection is
undefined.

---

## 3. Core types

Every struct begins with `typ *Type`; hashable types cache `hash uint64` + validity.

| Type | Representation | Exactness requirements |
|---|---|---|
| `int` | `{v int64; big *big.Int}` | promote on overflow of `+ - * <<` and `int(str)`; never truncate |
| `bool` | `{v bool}` singletons `True`/`False` | type `bool`, MRO `[bool,int,object]`, arithmetic as 0/1 |
| `float` | `float64` | IEEE-754 binary64 |
| `complex` | `complex128` | real/imag `float64` |
| `str` | `{b []byte; cpLen int32; hash}` | codepoint indices (§3.2), not bytes |
| `bytes` | `[]byte`, immutable by convention | constructor copies; never alias caller buffers |
| `bytearray` | `{b []byte}` | mutable, unhashable, identity stable across resize |
| `list` | `{items []Object}` | identity is the `*List`; `+=` mutates in place |
| `tuple` | `{items []Object}` | immutable, empty-tuple singleton, cached hash |
| `dict` | ordered hash table (§3.3) | insertion ordered |
| `set`/`frozenset` | same table, no values | order unspecified but stable per run |
| `range` | `{start,stop,step Object; length int64}` | `int64` fast path; `OverflowError` from `len()` |
| `slice` | `{start,stop,step Object}` | `None` parts; `.indices(n)` CPython clamping |
| singletons | `None`, `NotImplemented`, `Ellipsis` | package-level, immortal |

### 3.1 `int`: exactness, hashing, floor division

Machine path must be observationally identical to bignum:

```go
func (a *Int) add(b *Int) *Int {
    if a.big == nil && b.big == nil {
        s := a.v + b.v
        if (a.v^s)&(b.v^s) >= 0 { return newSmallInt(s) } // no overflow: signs agree
    }
    return newBigInt(new(big.Int).Add(a.bigOr(), b.bigOr()))
}
```

Hash CPython's formula exactly: `x mod (2**61-1)` with `-1 → -2`, so `hash(-1) == -2`,
`hash(True) == 1`. Ten lines, removes a class of test mismatches.

Floor division — Go truncates, Python floors:

```go
q, r := a/b, a%b
if r != 0 && (r < 0) != (b < 0) { q--; r += b }
```

For `big.Int`, `DivMod` is **Euclidean** (`0 <= m < |y|`) while Python's remainder takes the
divisor's sign; they agree for positive divisors and disagree for negative ones — adjust
(`if m != 0 && y < 0 { q++; m += y }`) or use `QuoRem` + correction. Silent wrong answers; property
test the full sign matrix from phase 1. `ZeroDivisionError` for `// % / divmod`; float `%` is
`math.Mod` + sign fixup; `-0.0 == 0.0` and hashes alike; NaN unequal to itself with an
identity-based hash, as in CPython.

### 3.2 `str`: UTF-8 storage, codepoint semantics

- Canonical UTF-8 `[]byte`; `len()` is the **codepoint** count, cached lazily (`cpLen = -1` until
  known; copied on construction from another `str`).
- `s[i]` is O(n) on first use: lazily build a `[]int32` prefix-offset table above a size threshold
  (e.g. 32 codepoints) so repeated indexing/slicing is O(1).
- **Surrogates:** CPython `str` may hold lone surrogates (`surrogateescape`, `fsdecode`), not
  encodable as UTF-8. Store those as WTF-8 with a `hasSurrogates` flag; encode to UTF-8 with
  `surrogatepass` rules or raise `UnicodeEncodeError` exactly as CPython does. Highest-risk area.
- Hash: SipHash-1-3, per-process seed from `crypto/rand` (honour `PYTHONHASHSEED`), cached;
  `hash("") == 0`; unstable across processes (as in CPython). Comparison/ordering is bytewise and
  valid because UTF-8 and WTF-8 byte order equal codepoint order — comment the reasoning.
- Interning: literals and identifier-like compiler strings go in a process-wide strong table, so
  `"abc" is "abc"` matches CPython for literals; `sys.intern` shares it.
- f-strings lower to format-value + concat. PEP 701 (3.12) nested quotes/backslashes/comments are a
  *parser* problem; runtime needs only `format(value, spec)` with nested replacement fields, `!r`
  `!s` `!a`. `%`-formatting and `format()` mini-language are a separate spec-driven formatter.

### 3.3 `dict`: insertion-ordered hash table

Go's `map` cannot be used: no order, Go `==` (wrong for `__eq__` and NaN), not our `__hash__`.

```go
type Dict struct {
    index   []int32      // open-addressed hash slot -> entry+1 (0 = empty)
    mask    uint64       // len(index)-1, power of two
    entries []dictEntry  // insertion order
    used, fill int       // live; live+tombstones
}
type dictEntry struct{ hash uint64; key, value Object; alive bool }
```

- Probe `hash & mask`; for each candidate compare `hash`, then `key is c.key || type(key).eq(key,
  c.key)`. **Only the hash is trusted**; equality is always Python `__eq__`.
- Existing key: update value in place, entry does not move (CPython). Delete marks a tombstone;
  reinsert appends.
- Grow at `fill*3 >= len(index)*2` (2/3), rebuilding from `entries` in order, preserving order.
- Iterate `entries` in order; a `version` counter raises `RuntimeError: dictionary changed size
  during iteration` only on size change (value replacement allowed), matching CPython.
- `tp_hash == nil` ⇒ `TypeError: unhashable type: 'list'`; `__hash__ = None` produces the same
  error with the user class name.

### 3.4 `list`, `set`, `frozenset`

`*List{items []Object}`: Go growth (1.25–2×) differs from CPython's ~1.125×, so `sys.getsizeof`
differs — documented, not imitated. Identity lives on `*List`, so reallocation is invisible. Never
hand out a Go sub-slice as a view (it would alias storage across a `del`); `extend`/`+=`/`*=` mutate
in place, `+` allocates. Iteration is index-based with a bounds check per step, so shrinking during
iteration terminates like CPython. `set`/`frozenset` reuse the table without values; `frozenset`
hash combines element hashes commutatively; empty frozenset is a singleton.

---

## 4. Function and call machinery

### 4.1 Code objects

Immutable, shared across executions: `Name`, `Qualname`, `Bytecode`, `Consts` (incl. nested `Code`),
interned `Names`, `VarNames`, `CellVars`/`FreeVars`, `ArgCount`, `PosOnlyCount`, `KwOnlyCount`,
flags (`VARARGS`, `VARKEYWORDS`, `GENERATOR`, `COROUTINE`), `StackSize`, `ExcTable` (§5),
`LineTable`, `BindPlan` (§4.3).

### 4.2 Frames are heap objects, not Go frames

```go
type Frame struct {
    code   *Code
    locals []Object // fast locals, by VarNames slot
    cells  []*Cell  // cellvars then freevars
    stack  []Object // preallocated to code.StackSize
    sp, lasti int
    owner  *Function
    prev   *Frame   // frame-stack link for tracebacks
}
```

Frames must outlive Go calls (generators, tracebacks, `_getframe`) and Go stacks move, so no
addresses of Go locals are retained.

**Python-to-Python calls do not recurse into Go.** The interpreter loop owns an explicit frame
stack: `CALL` pushes a `Frame` and continues the same loop. Go stack depth stays O(1) per
interpreter nesting and the recursion limit is our counter (`RecursionError` past
`sys.getrecursionlimit()`, default 1000). This is the main reason for a trampoline interpreter over
a recursive tree-walker.

Builtins that call back into Python (`sorted(key=)`, `list.sort`, dict `__eq__` probing) re-enter
via `vm.Call`, consuming Go stack: 1000 nested ones is ~1–2 MB, safe under Go's 1 GB limit. Never
let Go recursion be driven by *data* depth — `repr`, `__eq__` on nested containers and `deepcopy`
each need an explicit depth counter raising `RecursionError` (CPython's
`Py_EnterRecursiveCall`). Deep object graphs are fine; Go's collector is iterative.

### 4.3 Argument binding

Planned at compile time into `BindPlan{nPosOnly, nPosKw, kwSlot map[string]int32, varargsSlot,
varkwSlot}`; the hot path is a loop with no allocation.

1. Copy `min(len(pos), nPosKw)` positionals into locals.
2. Extra positionals → `*args` tuple, else `TypeError: f() takes N positional arguments but M
   were given`.
3. Each keyword → `kwSlot`; already filled from a positional ⇒ `got multiple values for argument
   'x'`; unknown ⇒ `**kwargs`, else `got an unexpected keyword argument 'x'`.
4. Missing positional ⇒ `missing 1 required positional argument: 'y'`; missing keyword-only ⇒
   `missing 1 required keyword-only argument: 'k'`.
5. Defaults fill from `__defaults__` (right-aligned) and `__kwdefaults__`, read at call time.

Error text is byte-compared against CPython in tests.

### 4.4 Closures, defaults, methods, `__call__`

Cells are `*Cell{v Object}` allocated by `MAKE_CELL` on frame entry, shared by all closures.
Defaults live on the function object (mutate via `__defaults__`), never copied into the code.
Attribute access finding a `*Function` goes through the normal descriptor protocol
(`tp_descr_get`) to produce `*BoundMethod{fn, self}` — not a special case in `LOAD_ATTR`, or
`MethodType`/`partial` semantics drift. `__call__` dispatches via `tp_call` and looks up
`__call__` **on the type**, never on the instance (which would recurse).

---

## 5. Exceptions

### 5.1 Representation

Ordinary `BaseException` instances with reserved slots for `args`, `__cause__`, `__context__`,
`__traceback__`, `__suppress_context__`, `__notes__`; user subclasses keep a normal `__dict__`.

### 5.2 Unwinding: sticky error, not panics

```go
for {
    if vm.err != nil { if !vm.unwind() { return vm.err }; continue }
    op := code.Bytecode[frame.lasti]; frame.lasti++
    vm.dispatch(op) // sets vm.err; never returns error
}
```

Recommended over `panic/recover` as control flow because: (i) happy-path cost is the same, but Go
`defer` cleanup in builtins stays predictable and `recover` cannot swallow a real Go panic
(deref/out-of-range) we want to see; (ii) a generator suspending at `YIELD_VALUE` needs a
*resumable* dispatch loop, and smuggling an exception out of a half-unwound Go stack is exactly
what breaks goroutine designs; (iii) `finally`/`with`/`except` are bytecode regions needing a
handler-pending state, which a sticky error models directly. Reserve `panic/recover` for a
debug-mode outermost safety net converting unexpected Go panics into `SystemError`.

### 5.3 Tracebacks, chaining, `finally`, matching

- **Traceback**: `{Frame, Lasti, Next}`; each unwinding frame prepends an entry. Frames retained by
  tracebacks keep locals alive (same leak CPython has — do not "fix" it); render lazily from
  `LineTable`. Line numbers come from `lasti`.
- **`raise X from Y`** sets `__cause__` and `__suppress_context__`. `from None` suppresses the
  context display. **Implicit chaining**: raising while `vm.handled != nil` sets `__context__`
  unless identical, without suppressing. Output order: cause chain ("direct cause"), then context
  ("During handling…").
- **`finally`** uses a zero-cost exception table (`ExcEntry{Start, End, Target, StackDepth,
  Lasti}`) like CPython 3.11+, not `SETUP_FINALLY` opcodes. Entered by fallthrough, exception
  dispatch, or `return`/`break`/`continue` routed through the region. A raising `finally` makes the
  original the new exception's `__context__`.
- **Matching**: `isinstance(exc, cls)` via a precomputed MRO slice; tuple clauses match any;
  source order; bare `except` matches all; a non-exception class raises `TypeError: catching
  classes that do not inherit from BaseException is not allowed`.
- **`except*`** (3.11+): `BaseExceptionGroup`/`ExceptionGroup` with `message`, `exceptions`,
  `derive()`, `split()`, `subgroup()`. Each clause gets `group.split(pred)`; matching leaves bind
  (nested groups preserved, message derived), the rest propagate and multiple clauses merge
  remainders into a new group. Cannot mix with bare `except` in one `try`. Large, self-contained;
  lands in phase 6, but the exception table must leave room from day one.
- **Uncaught**: `sys.excepthook` (fallback `sys.__excepthook__`), exit 1. `SystemExit` bypasses the
  hook (int → status, `None` → 0, other → stderr + 1). `KeyboardInterrupt` comes from a Go signal
  goroutine setting an atomic flag; the loop raises at the next instruction boundary.

---

## 6. Generators and coroutines

**State-machine frames.** `Frame` is already heap-allocated with explicit `lasti`, value stack and
cells; `resume()` runs the loop until `YIELD_VALUE` sets `yielded` and returns, leaving the frame
intact. Cost per yield: a call and a struct write. Deterministic, no leaks, compatible with the
sticky-error model.

**Goroutine per generator.** Channel handoff per yield (~150–300 ns), `throw` as an error on the
channel, `close` as poison. Simple for deep `yield from` and lets `yield` cross a Go builtin. But
goroutines cannot be killed, so an abandoned generator leaks a goroutine and its stack forever
(without refcounting we cannot detect abandonment); VM global state (current frame, handled
exception, finalizer queue) becomes per-goroutine, forcing a runtime-wide redesign; interleaving
becomes scheduler-dependent, hurting determinism and tracing; stack copying grows with generator
count.

**Recommendation: state-machine frames.** Accept the restriction: **a Python `yield` may not cross
a Go frame.** Builtins taking callables must be resumable state structs if they can yield; those
that consume fully (`sorted`, `list`, `sum`) are unaffected. Keep an explicit list of such builtins.

| Operation | Requirement |
|---|---|
| `next(g)` | resume; exhausted ⇒ `StopIteration` |
| `send(v)` | first non-`None` send ⇒ `TypeError`; else `v` becomes the `yield` result |
| `throw(t,v,tb)` | inject at the suspended yield; catchable inside the generator |
| `close()` | throw `GeneratorExit`; may not yield again (`RuntimeError`); may re-raise it or `StopIteration` |
| `return v` | `StopIteration(v)`, `.value == v` |
| `yield from it` | delegate `send`/`throw`/`close`; capture `StopIteration.value`; sub-`StopIteration` not propagated |
| PEP 479 | `StopIteration` escaping the body ⇒ `RuntimeError: generator raised StopIteration` |
| `gi_frame`/`gi_code`/`gi_running`/`gi_yieldfrom` | exposed for debuggers |
| async | `await x` ≡ `yield from x.__await__()`; no event loop shipped in v1 |

---

## 7. Classes and attributes

### 7.1 Type object

```go
type Type struct {
    typ *Type; name string; bases []*Type; mro []*Type
    dict *Dict; flags TypeFlags
    tpNew, tpInit, tpCall, tpGetAttro, tpSetAttro, tpHash, tpRepr, tpStr,
    tpRichCmp, tpIter, tpDescrGet, tpDescrSet Object
    asNumber  NumberSlots // add, sub, mul, truediv, floordiv, mod, pow, neg
    asSequence SeqSlots   // len, getitem, setitem, contains, concat, repeat
    asMapping MapSlots    // subscript, ass_subscript
    version   uint32
    subclasses []weak.Pointer[Type] // version propagation
}
```

Slots are the performance layer: `int + int` never looks up `"__add__"`. Slots are *derived from*
the dict and kept in sync by `type.__setattr__`, which is what makes monkey patching work.

### 7.2 Instances and `__slots__`

```go
type Instance struct {
    typ   *Type
    dict  *Dict    // nil when the hierarchy has no __dict__
    slots []Object // offsets assigned per (class, name)
}
```

`__slots__` assigns index ranges across the MRO at class creation; a read is `slots[off]` with
`off` from a per-type `slotOffsets` map. `__dict__` is suppressed when all bases are slotted and
neither `__dict__` nor `__weakref__` is requested; duplicate slot names across base/subclass raise
`TypeError` at class creation.

### 7.3 `__getattribute__` path

1. Walk `type(obj).mro` for `name`; if found and it is a **data descriptor** (has `__set__` or
   `__delete__`), call `__get__(obj, type(obj))`.
2. Else instance dict / slot.
3. Else if the type attribute is a **non-data descriptor**, call `__get__`; otherwise return it.
4. On failure, `type(obj).__getattr__` if defined; else `AttributeError` with CPython's message
   shape (`'T' object has no attribute 'z'`).

Two modes: `tpGetAttro` is a Go fast path while the class uses the default; if any MRO class
defines `__getattribute__`/`__getattr__`, the slot switches to a generic shim calling the Python
function. Note `__getattribute__` is looked up on the type, so an instance attribute of that name
is ignored.

### 7.4 `type.__call__`, metaclasses, MRO, caching

`type.tpCall` runs `cls.__new__(cls, *a, **kw)` (looked up on the type, hence implicitly static;
the default `object.__new__` rejects extra args when `__init__` is not overridden), skips
`__init__` if `not isinstance(result, cls)`, else calls `type(result).__init__(result, …)` and
rejects a non-`None` return (`TypeError: __init__() should return None, not 'X'`).

Metaclasses: a class's `type()` is its metatype while `__class__` goes through the attribute
protocol; class creation calls `__prepare__`, executes the body in that namespace, then
`metatype(name, bases, ns)`, which runs `__set_name__`, `__init_subclass__` and C3 linearisation
(`Cannot create a consistent method resolution order (MRO) for bases A, B`).

Caching: per-type `version` bumped on any dict mutation of the type or a base; cache entries store
`(value, typeVersion)` and are validated on hit; subclass propagation via `subclasses` weak
pointers (CPython's `_PyType_Modified`). **v1 ships only a per-type last-lookup cache** (type +
interned name → value + version): ~50 lines, trivially correct, captures monomorphic sites. A
global cache comes only after profiling. Because every protocol op goes through a slot, patching a
dunder invalidates the one true path.

---

## 8. Modules and imports

- **Module**: `{typ *Type; Name string; Dict *Dict; Spec, Loader, Package, File Object}`. Body
  execution is a frame whose locals *is* the module dict (module frames have no fast locals).
- **builtins**: a real module in `sys.modules` plus `__builtins__` in every module dict. CPython
  stores the module in `__main__` and the dict elsewhere; we always use the module (D16).
- **Algorithm** (Go `__import__` first): check `sys.modules`; else walk `sys.meta_path`
  (`BuiltinImporter`, `FrozenImporter`, `PathFinder`) for a spec; create the module; **insert into
  `sys.modules` before executing** (this is what makes circular imports work); execute; on failure
  delete and re-raise; set `__path__` for packages. `from pkg import name` tries the attribute,
  then the `pkg.name` submodule.
- **Circular imports**: partially initialised modules are visible; `from a import x` mid-cycle
  raises `ImportError: cannot import name 'x' from partially initialized module 'a'`. Matched
  exactly; not a bug to fix.
- **`from x import *`**: `__all__` (sequence of str) else non-underscore names; mutates the
  importing module dict, so module level only (compiler enforces `SyntaxError` in functions).
- **Stdlib stance**, two tiers: (1) **Go-native core** for boot-critical or C-only modules:
  `builtins`, `sys`, `_io`/`io` subset, `errno`, `math`, `time`, `_thread` stub, `itertools`,
  `_sre` (large; `re` sits on it), `marshal` later, `_imp` bootstrap bits. (2) **Compiled
  pure-Python stdlib** vendored from pinned CPython 3.12 sources: `json`, `re`, `typing`,
  `collections`, `dataclasses`, `enum`, `functools`, `textwrap`, `pathlib`, `argparse`, `logging`.
  C accelerators (`_json`, `_pickle`, `_csv`, `_socket`, `_datetime`) are disabled so pure-Python
  fallbacks run — a compatibility strategy *and* a compiler test corpus. `importlib` self-hosts in
  Python; that bootstrap is deferred, with Go `__import__` as the v1 path. Ship an explicit
  supported-module list; others raise `ModuleNotFoundError` mentioning Scute.

---

## 9. Memory management details

| Concern | Decision |
|---|---|
| Interning | compiler interns literals/names per process; `sys.intern` shares the strong table (no eviction in v1) |
| Immortals | `None`, `True`, `False`, `Ellipsis`, `NotImplemented`, empty tuple/bytes/str, ints −5…256 |
| `is` | pointer comparison; interning makes `1 is 1`, `"a" is "a"` hold; computed ints/strings implementation-defined, as in CPython |
| `id()` | Go address as `uintptr` → int; unique among live objects, reusable after collection (CPython too); no range/alignment promises (D6) |
| `hash()` | `tpHash` → `uint64` → `int64` with `-1 → -2`; str/bytes per-process seed |
| `weakref` | out of scope v1; layout reserves `__weakref__` so third-party layout checks pass; `weak.Pointer` enables it later |
| `__slots__` | implemented (§7.2); builtins have no `__dict__` |
| `sys.getsizeof` | approximate header + payload, no allocator padding (D7) |
| tracemalloc | out of scope |

---

## 10. Phased build plan

Gated on a **golden corpus**: identical `.py` files run under CPython 3.12 and Scute, comparing
stdout, stderr and exit status. A phase is done only when its corpus and unit tests pass.
**Milestone M1 — the first executable subset named in the brief (int/str/bool/None, `print`,
arithmetic, comparisons, variables, `if`/`while`, functions, `list`/`dict` basics, exceptions) — is
the end of phase 3**, with minimal `raise`/`try/except` pulled forward into phase 2 so error
handling exists before containers.

| Phase | Deliverables | Acceptance criteria |
|---|---|---|
| **0. Substrate** | `Object`, `Type` skeleton, ordered `Dict`, `Tuple`/`List`, hash plumbing, sticky-error loop, bytecode defs | dict keeps order through 10k insert/delete/resize cycles; hash/eq property tests; no `unsafe` |
| **1. Values and control flow** | `int` (small+big), `bool`, `None`, `str` basics, `+ - * / // % **`, comparisons, `and/or/not`, `print`, locals, `if`, `while`, `break/continue`, `pass` | FizzBuzz, iterative fib, string loops; `-7 // 2 == -4`, `-7 % 2 == 1`, `2**200` exact; `hash(-1) == -2` |
| **2. Functions and minimal exceptions** | `def`, calls, defaults, `*args`/`**kwargs`, `/` and `*` markers, closures/cells, `return`, recursion limit; `raise`, `try/except/else`, MRO matching, `ZeroDivisionError`/`TypeError` from builtins | binder errors byte-identical to CPython; `fact(20)`; mutual recursion to 900, `RecursionError` past limit; a raising-and-catching program exits 0 |
| **3. Collections (M1)** | `list`, `tuple`, `dict`, `set`, `range`, `for`, slicing, `len`, `in`, comprehensions, `enumerate`/`zip` | dict order matches CPython; mutation-during-iteration matches; slicing incl. negative steps; M1 corpus green |
| **4. Classes** | `class`, methods, `__new__`/`__init__`, inheritance, C3 MRO, descriptors, `property`, `super()` | MRO matches CPython on standard and randomly generated class graphs; descriptor precedence table; monkey-patched dunder takes effect next call |
| **5. Full exception semantics** | tracebacks with line numbers, `finally`, `with`, `raise … from`, implicit chaining, `sys.excepthook` | stderr byte-identical for nested calls and re-raises; `finally` runs on `return`/`break`/`raise` |
| **6. Modules, generators, formatting** | `import`, `sys.modules`, packages, generators/`yield from`/`send`/`throw`/`close`, f-strings, `%`/`format`, `except*`, `__del__` via finalizer queue, `gc` stub | import cycles behave like CPython; §6 protocol table passes; PEP 701 parses; `__del__` on the interpreter goroutine; divergence suite (§12) passes |

Ordering rationale: phase 1 is the smallest thing that runs real programs; functions before
classes (every class test calls); collections before classes (`__dict__` needs `dict`); minimal
exceptions ride with functions because builtins raise; full tracebacks wait for classes (frames
inspect `self`); modules last (builtins can be injected until the compiler exists).

---

## 11. Concurrency model

**No GIL, one interpreter goroutine, `threading` unsupported in v1.**

Without a GIL, two goroutines mutating one `list`/`dict` is a data race and can corrupt the hash
table; CPython's GIL guarantees Python code never observes torn container state. Dropping that
without per-object locking is a semantics regression, and a GIL that does not actually serialise is
worse than no threads.

- One interpreter = one goroutine running bytecode; `sys.setswitchinterval` accepted and ignored.
- `threading`, `_thread`, `concurrent.futures` raise `ImportError`/`NotImplementedError` with a
  clear message.
- `__del__`/weakref callbacks run on the interpreter goroutine at safepoints, so they see a
  consistent world.
- Signals: a Go goroutine sets an atomic pending-exception flag; the loop acts at an instruction
  boundary.
- Future: a single `sync.Mutex` "GIL" released around blocking syscalls would restore CPython-like
  semantics cheaply. True free-threading is **not** on the roadmap — incompatible with the
  tracing-GC stance and a complexity sink.

---

## 12. Divergence register (normative)

Each item must appear in user docs and have a test in the divergence suite.

| # | Area | CPython | Scute |
|---|---|---|---|
| D1 | `__del__` timing | at refcount 0 | after GC, on the interpreter goroutine, at a safepoint; maybe at shutdown or never |
| D2 | `__del__` in cycles | collected by `gc`, some order | called if collected; **no ordering guarantee** |
| D3 | `weakref` liveness | cleared at dealloc | cleared after GC; callbacks delayed |
| D4 | `sys.getrefcount` | real count | `NotImplementedError` |
| D5 | `gc` module | full | `collect`/`disable`/`enable` stubs; introspection unsupported |
| D6 | `id()` | address, reused after free | opaque address-like int; no range assumptions |
| D7 | `sys.getsizeof` | allocator-exact | approximate |
| D8 | threads | GIL; `threading` works | unsupported v1 |
| D9 | `asyncio` | stdlib | not shipped v1 |
| D10 | `settrace`/`setprofile` | full | deferred; frame introspection available for debuggers |
| D11 | C extension ABI | stable ABI | none; native modules are Go, build-time registered |
| D12 | `str` lone surrogates | allowed, UCS-1/2/4 kinds | allowed, WTF-8 internal; I/O errors match |
| D13 | str/bytes `hash()` | per-process seed | per-process seed (values differ by design) |
| D14 | C-stack recursion in `repr`/`eq`/`deepcopy` | `RecursionError` via C stack check | `RecursionError` via explicit depth counters |
| D15 | `gc.get_objects` | available | unavailable |
| D16 | `__builtins__` | module in `__main__`, dict elsewhere | always the module |
| D17 | `__del__` resurrection | supported | undefined |
| D18 | memory release | prompt (refcount) | delayed (Go GC); RSS lags |

---

## 13. Biggest risks

1. **`str` encoding**: UTF-8 + codepoint indexing + lone surrogates is the most bug-prone area
   (index cost, WTF-8 round-trips, `surrogateescape`, `len` caching). Mitigation: differential
   fuzzing against CPython over random strings including surrogates and astral characters, plus a
   documented internal encoding.
2. **Version-tag invalidation under monkey patching**: stale method caches are silent wrong
   answers, and CPython itself has had bugs here. Mitigation: ship only the trivial per-type
   last-lookup cache in v1; property tests that mutate class dicts between calls.
3. **Exception table × generators × `finally`**: resuming a frame inside a `try` with a pending
   exception, and `close()`/`throw()` at a `yield` inside `finally`, is the hardest VM state.
   Mitigation: hand-construct frames to unit-test unwinding without the compiler; fuzz teardown.
4. **Floor division / big-int exactness**: `big.Int.DivMod` is Euclidean while Python floors and Go
   `%` truncates; the bug produces plausible wrong numbers that non-negative tests miss.
   Mitigation: property-test every arithmetic op against a rational reference over the sign
   matrix from phase 1.
5. **GC divergence creep**: adding refcounts later "just for `__del__`" leads to double ownership
   and dangling pointers. The finalizer queue is the only supported mechanism, enforced by tests.
