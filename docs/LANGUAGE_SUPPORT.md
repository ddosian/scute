# Language Support

This matrix records, feature by feature, what Scute actually does. It is
deliberately conservative: a row moves forward only when tests prove the
behaviour, and parsing support is never presented as execution support.

**Current state:** Scute loads, validates, lexes, parses and semantically
analyses Python 3.12 source. The frontend builds scope trees and symbol tables,
resolves names, computes cells/free variables and function/class metadata,
checks static C3 hierarchies and reports `SEM` diagnostics. `scute check`
succeeds on valid programs without invoking `clang`.

Execution is handled by the native backend (`internal/native`) and a
hand-written assembly runtime. The backend emits textual LLVM IR and links a
native executable with `clang`. The implemented bootstrap supports: module-level
code, integers, floats, booleans, `None`, strings, lists, tuples, dictionaries,
sets, `range`, `for` loops, unpacking, slicing, slice assignment, sequences
ordering, dict union, comprehensions, f-strings, string operations, conversion
builtins, `len`, membership, multiple-argument `print`, arithmetic/comparisons,
assignment, `if`/`while`, keyword/default argument binding, and positional
functions with `return` and recursion. Class bodies, class and instance
namespaces, `__init__`, attribute get/set/delete, one-argument `type()`,
function/class decorator application, first-class bound methods, the descriptor
protocol (`property`, `__set_name__`, `__getattr__`/`__setattr__`/`__delattr__`
and `__slots__`) and operator overloading with reflected/in-place dunders work.
Exception values with `raise`, `raise ... from` and uncaught reporting work;
lookup/call, arithmetic/comparison, unpack and iteration errors are catchable
through the cooperative channel, minimal `try`/`except` and `finally` are
implemented, and `exceptions/finally.py` matches CPython. Basic generators
(`yield`, `next`, `for`, single-pass exhaustion) work. Local absolute modules,
packages and relative imports execute once and cache; a pinned standard-library
subset exposes `sys`, `math`, `os`, `time` and an importable `builtins`, plus
pinned pure-Python `collections`, `itertools` and `functools` subsets;
f-strings support simple `.Nf` fixed-point specs. Container storage uses a
general allocator that maps fresh chunks on demand. Inheritance/C3 MRO/`super`,
introspection (`isinstance`, `issubclass`, `getattr`/`setattr`/`delattr`,
`vars`, `dir`, `__dict__`, `__getattribute__`), `with` context managers,
descriptor-correct class decorators, metaclasses and class hooks, structural
`match`, user exception classes with full `try`/`except`/`else`, CPython-shaped
tracebacks and exact mixed numeric semantics work. Implicit exception context,
explicit-cause suppression, `ExceptionGroup`/`BaseExceptionGroup`, `except*`
splitting/merging and `add_note` work. Single-shot coroutines and `await`
chaining work under a documented driver. Generator delegation (`yield from`),
`send`/`throw`/`close`, `StopIteration.value` and pinned pure-Python
`json`/`re`/`pathlib`/`dataclasses` subsets work, as do lazy generator
expressions. Async generators, `async for`/`async with` and async
comprehensions work under a synchronous driver; `%` formatting and unlisted
standard-library modules are unsupported and produce explicit errors.

The target matrix is macOS/arm64, macOS/amd64, Linux/arm64, Linux/amd64 and
Windows/amd64/arm64. macOS/arm64, macOS/amd64 (Rosetta), Linux arm64/amd64 and
Windows/amd64/arm64 (PE, in CI) are executed targets in the six-runner CI test
matrix. Any of the six targets can be built from any supported host with
`build`/`compile --target OS/ARCH` when clang and LLVM lld are available.

The former bytecode VM, `.scbc` artifacts, IR reference executor, Go runtime and
C prototype are not part of the design. The bytecode packages and Go runtime
were deleted, and the interim C prototype files were removed. The
detailed tables below retain historical VM coverage for reference; see
[Native backend status](#native-backend-status) for current execution support.
Deliberate divergences are recorded in [COMPATIBILITY.md](COMPATIBILITY.md).

Target language level: **Python 3.12**. Later versions are out of scope until
the 3.12 feature set is measured.

---

## Native backend status

This is the current execution matrix. It describes the implemented native
backend, not the retired VM. All 77 differential fixtures pass against CPython
3.12 on macOS/arm64 with no skips; the 50-program real-world corpus matches
CPython exactly on 46 programs with 4 documented boundary failures and no
defects. See [PHASE9_REPORT.md](PHASE9_REPORT.md) for the measured corpus and
the current limitations. macOS/arm64, macOS/amd64, Linux arm64/amd64 and
Windows/amd64/arm64 are executed natively by the CI test matrix.

| Feature | Status | Notes | Evidence |
|---------|--------|-------|----------|
| macOS/arm64 target | Tested | `darwin_arm64.s`, `-lSystem` only for dyld | `tests/conformance/harness_test.go::TestScuteMatchesCPython`, `tests/corpus/corpus_test.go::TestRealWorldCorpus`, `internal/native/runtime_matrix_test.go::TestRuntimeMatrixFiles` |
| macOS/amd64, Linux/arm64, Linux/amd64 | Tested | Executed in CI/containers; macOS/amd64 runs under Rosetta | `tests/conformance/harness_test.go::TestScuteMatchesCPython`, `tests/corpus/corpus_test.go::TestRealWorldCorpus`, `internal/native/runtime_matrix_test.go::TestRuntimeMatrixFiles`, `internal/native/cross_compile_test.go::TestCrossCompileAllTargets` |
| Windows/amd64, Windows/arm64 | Tested | Runtime files implemented; PE linkage and execution are exercised natively by the `windows-latest` and `windows-11-arm` CI test jobs, and release artifacts are smoke-tested on the matching runners | `internal/native/cross_compile_test.go::TestCrossCompileAllTargets`, `internal/native/runtime_matrix_test.go::TestRuntimeMatrixFiles`, `.github/workflows/ci.yml`, `.github/workflows/release.yml` |
| Cross-compilation | Tested (macOS, Linux hosts) | `build`/`compile --target OS/ARCH` emits all six targets with clang + LLVM lld; header/architecture and native host execution tested; Windows-host confirmation runs in CI | `internal/native/cross_compile_test.go::TestCrossCompileAllTargets`, `internal/native/backend_test.go::TestClangArgsCrossTarget`, `internal/native/backend_test.go::TestRuntimeAssetsCoverCrossLinkSupport` |
| Module-level code | Tested | Generated as the native module entry | `tests/fixtures/semantics/native_basics.py`, `tests/conformance/harness_test.go::TestScuteMatchesCPython` |
| `int` | Tested (limited) | 61-bit tagged fast path with promotion to boxed big integers; add/sub/mul, bitwise/`~`, shifts, power, floor-div/mod and comparisons are wired through the exact integer layer | `tests/fixtures/semantics/arithmetic.py`, `tests/fixtures/semantics/native_bigints.py`, `internal/native/bigint_runtime_test.go::TestNativeBigInts`, `internal/native/exact_numeric_runtime_test.go::TestNativeExactMixedArithmetic` |
| Big integers | Tested (limited) | Exact decimal/hex/octal/binary literals, sign+magnitude base-2^32 limbs, add/sub/mul, all comparisons, bitwise/`~`, shifts, positive/negative integer power, floor-div/mod with Python sign rules, promotion/demotion, canonical zero, truthiness, `abs`, `sum`/`min`/`max`/`sorted`, exact printing, `int(str)` base 10, `int(bigint)`, correctly rounded `float(bigint)`, range-argument checks, list elements and dict/set keys. `int(s, base)`, `hex`/`oct`/`bin`, format specs and some one-ulp float-power/repr edges remain open | `tests/fixtures/semantics/native_bigints.py`, `internal/native/bigint_runtime_test.go::TestNativeBigInts`, `internal/native/bigint_integration_runtime_test.go::TestNativeBigIntBitwise`, `internal/native/bigint_integration_runtime_test.go::TestNativeBigIntFloorDivMod`, `internal/native/bigint_integration_runtime_test.go::TestNativeBigIntConversions`, `internal/native/exact_numeric_runtime_test.go::TestNativeExactTrueDivision` |
| `float` | Tested (limited) | Arithmetic, mixed int/float, comparisons, special values and repr; fixed 65,536-cell runtime pool | `tests/fixtures/semantics/native_floats.py`, `tests/fixtures/semantics/exact_numerics.py`, `internal/native/exact_numeric_runtime_test.go::TestNativeExactFloatReprTies`, `internal/native/nan_runtime_test.go::TestNativeNaNEqualityMatchesCPython` |
| `bool`, `None` | Tested | Tagged singleton values | `tests/fixtures/semantics/native_basics.py`, `tests/fixtures/semantics/arithmetic.py`, `internal/native/container_runtime_test.go::TestNativeContainers` |
| `str` | Tested (limited) | UTF-8 strings; code-point `len`, indexing, slicing and iteration; `+` concatenation and `*` repetition; comparison and substring membership; `upper`/`lower` (ASCII), `strip`, `split`, `join`, `startswith`, `endswith`, `replace`, `find`, `count`; no `%` formatting | `tests/fixtures/semantics/strings.py`, `tests/fixtures/semantics/native_string_indexing.py`, `tests/fixtures/semantics/native_string_literals.py`, `tests/fixtures/semantics/native_string_ops.py`, `tests/fixtures/semantics/native_str_methods.py`, `internal/native/string_runtime_test.go::TestNativeStrings`, `internal/native/string_runtime_test.go::TestNativeStringLiteralForms`, `internal/native/method_str_runtime_test.go::TestNativeStringMethods` |
| f-strings | Tested (limited) | Interpolation, expressions, PEP 701 nested quotes, `!s`/`!r`/`!a`; `.[0-9]f` fixed-point specs; other format specs are refused explicitly. See [STDLIB.md](STDLIB.md) for the last-digit rounding divergence | `tests/fixtures/semantics/native_fstrings.py`, `tests/fixtures/semantics/native_fstring_literals.py`, `tests/fixtures/semantics/native_format_specs.py`, `internal/native/string_runtime_test.go::TestNativeFStrings`, `internal/native/time_format_runtime_test.go::TestNativeFixedFormat` |
| `print` | Tested (limited) | One or more positional arguments separated by single spaces; no `sep`/`end`/`file`/`flush` or keyword arguments | `tests/fixtures/semantics/native_basics.py`, `internal/native/container_runtime_test.go::TestNativePrintRejectsKeywordArguments` |
| Assignment | Tested | Name assignment, chained and unpacking assignment, list item assignment, dict item assignment and deletion | `tests/fixtures/semantics/control_flow.py`, `tests/fixtures/semantics/native_unpacking.py`, `tests/fixtures/semantics/native_lists.py`, `tests/fixtures/semantics/native_dicts.py`, `internal/native/container_unpack_slice_test.go::TestNativeUnpacking` |
| `if` / `while` | Tested | Branching and loop control | `tests/fixtures/semantics/control_flow.py` |
| `for` / `break` / `continue` | Tested (limited) | Over list, tuple, dict, set, `range` and `str`, with loop `else`; the general iterator protocol is not exposed | `tests/fixtures/semantics/control_flow.py`, `tests/fixtures/semantics/native_iteration.py`, `tests/fixtures/semantics/native_builtin_iteration.py` |
| `list` | Tested (limited) | Literals, repr, truthiness, indexing and negative indexing, item assignment, slicing, slice assignment, `len`, `in`, `==`, `<`/`<=`/`>`/`>=`, `+`, `*`; `append`, `extend`, `insert`, `pop`, `remove`, `index`, `count`, `reverse`, `sort`, `clear`, `copy`; list iteration is index-based and is not size-checked (matches CPython) | `tests/fixtures/semantics/native_lists.py`, `tests/fixtures/semantics/native_list_methods.py`, `tests/fixtures/semantics/native_slicing.py`, `tests/fixtures/semantics/native_sorted.py`, `internal/native/method_runtime_test.go::TestNativeListMethods`, `internal/native/mutation_runtime_test.go::TestNativeListMutationDuringIteration`, `internal/native/sort_method_runtime_test.go::TestNativeListSortMethod` |
| `tuple` | Tested (limited) | Literals, repr, truthiness, indexing, slicing, `len`, `in`, `==`, lexicographic ordering; immutable; no methods | `tests/fixtures/semantics/native_tuples.py`, `tests/fixtures/semantics/native_ordering_union_slices.py`, `internal/native/container_runtime_test.go::TestNativeContainers` |
| `dict` | Tested (limited) | Literals, insertion-order repr, get/set/delete, `len`, truthiness, key membership, iteration over keys, equality, union (`\|`, `\|=`), size changes during iteration raise `RuntimeError`; `get`, `keys`, `values`, `items`, `pop`, `update`, `clear`, `copy` (views are lists); `\|=` rebinds rather than mutating, so aliases are unaffected (documented divergence); no ordering | `tests/fixtures/semantics/native_dicts.py`, `tests/fixtures/semantics/native_dict_methods.py`, `tests/fixtures/semantics/native_ordering_union_slices.py`, `internal/native/container_map_set_test.go::TestNativeDicts`, `internal/native/union_runtime_test.go::TestNativeDictUnion`, `internal/native/mutation_runtime_test.go::TestNativeMutationDuringIteration` |
| `set` | Tested (limited) | Literals, `set()`, `len`, truthiness, membership, equality, `\|`/`&`/`-`/`^`, iteration and repr, size changes during iteration raise `RuntimeError`; `add`, `discard`, `remove`, `clear`, `copy`; iteration/repr use insertion order (deliberate divergence); no ordering | `tests/fixtures/semantics/native_sets.py`, `tests/fixtures/semantics/native_set_methods.py`, `tests/fixtures/semantics/native_ordering_union_slices.py`, `internal/native/container_map_set_test.go::TestNativeSets`, `internal/native/mutation_runtime_test.go::TestNativeMutationDuringIteration` |
| Methods | Tested (limited) | Built-in list/dict/set/str methods are bound at a direct `obj.method(...)` call; method values that escape a call are an explicit error. User-defined functions in a class dictionary bind to instances as first-class bound methods, including stored/passed/returned methods; class access returns the raw function. Built-in method names that a class also defines dispatch by receiver type | `tests/fixtures/semantics/native_methods.py`, `tests/fixtures/semantics/native_list_methods.py`, `tests/fixtures/semantics/native_dict_methods.py`, `tests/fixtures/semantics/native_set_methods.py`, `tests/fixtures/semantics/native_str_methods.py`, `internal/native/method_runtime_test.go::TestNativeBoundMethods`, `internal/native/method_map_runtime_test.go::TestNativeDictAndSetMethods`, `internal/native/method_str_runtime_test.go::TestNativeStringMethods`, `internal/native/method_runtime_test.go::TestNativeListMethods` |
| Classes and instances | Tested (limited) | Class bodies with namespace isolation and global/builtin fallback, class and instance attributes, `__init__` with full argument binding, attribute get/set/delete, `type()`, `__name__`/`__qualname__`, user `__repr__`/`__str__` dispatch into repr/str/print/f-strings/containers, bound methods, descriptors/properties/slots, inheritance/C3 MRO/`super`, `__mro__`, metaclasses/`__prepare__`/`__new__`/`__init__`, `__init_subclass__`, dynamic three-argument `type()` and `__class_getitem__`; metaclass `__call__` and class-header `**kwargs` remain explicit errors | `tests/fixtures/semantics/native_classes_core.py`, `tests/fixtures/semantics/native_methods.py`, `tests/fixtures/semantics/native_decorators.py`, `tests/fixtures/semantics/native_inheritance.py`, `tests/fixtures/semantics/native_metaclasses.py`, `tests/fixtures/semantics/classes.py`, `internal/native/class_runtime_test.go::TestNativeClassCore`, `internal/native/metaclass_runtime_test.go::TestNativeMetaclassSelection` |
| Inheritance, MRO and `super` | Tested (limited) | Multiple/diamond inheritance, runtime C3 MRO, `__mro__`, inherited attribute/method/descriptor/property/slot/`__init__` lookup, slot layout across bases, zero-argument and explicit `super()`, `object` root. `semantics/classes.py` matches CPython. Built-in exception classes are MRO type objects, so `class MyError(Exception)` and multiple exception bases work | `tests/fixtures/semantics/native_inheritance.py`, `tests/fixtures/semantics/classes.py`, `internal/native/inheritance_runtime_test.go::TestNativeInheritance`, `internal/native/inheritance_runtime_test.go::TestNativeMultipleInheritance`, `internal/native/inheritance_runtime_test.go::TestNativeInheritedDescriptors` |
| Introspection and dynamic attributes | Tested (limited) | Built-in type objects, `type()` identity, `isinstance`/`issubclass` over the MRO, `getattr`/`setattr`/`delattr`, `vars`, sorted `dir`, instance/class/module `__dict__`, monkey patching and `__getattribute__`; `property`/`member_descriptor` type objects. `inspect`, bound-method/generator/module type() and class `__dict__` assignment remain explicit gaps | `tests/fixtures/semantics/native_introspection.py`, `tests/fixtures/semantics/native_container_identity.py`, `internal/native/introspection_runtime_test.go::TestNativeTypeObjects`, `internal/native/introspection_runtime_test.go::TestNativeIsInstance`, `internal/native/introspection_runtime_test.go::TestNativeDynamicAttributes`, `internal/native/introspection_runtime_test.go::TestNativeNamespaces`, `internal/native/introspection_runtime_test.go::TestNativeGetAttributeHook`, `internal/native/inline_cache_runtime_test.go::TestNativeInlineCacheAttributeInvalidation` |
| Descriptors, properties and slots | Tested (limited) | Data/non-data precedence over the MRO, user `__get__`/`__set__`/`__delete__`, write-only descriptors, property getters/setters/deleters (including decorator forms), descriptor/property AttributeError falling through to `__getattr__`, `__set_name__`, `__getattr__`/`__setattr__`/`__delattr__` with a recursion guard, `__slots__` with slot descriptors and no instance dict. Descriptor `repr` is limited | `tests/fixtures/semantics/native_descriptors.py`, `tests/fixtures/semantics/native_decorator_descriptors.py`, `internal/native/descriptor_runtime_test.go::TestNativeDescriptorPrecedence`, `internal/native/descriptor_runtime_test.go::TestNativeProperty`, `internal/native/descriptor_runtime_test.go::TestNativeSetName`, `internal/native/descriptor_runtime_test.go::TestNativeAttributeHooks`, `internal/native/descriptor_runtime_test.go::TestNativeSlots` |
| Operator overloading | Tested (limited) | Rich comparisons, all binary operators with reflected forms, `NotImplemented`, in-place dunders through `OpInPlaceBinary`, `__int__`/`__float__`/`__bool__`/`__len__`/`__hash__`/`__contains__`/`__eq__`; subclass priority now applies through the MRO. Unary dunders and nested ordering/`sorted` of instances remain explicit errors; comparison hooks are coerced to bool | `tests/fixtures/semantics/native_operators.py`, `internal/native/operator_runtime_test.go::TestNativeRichComparisons`, `internal/native/operator_runtime_test.go::TestNativeReflectedComparisons`, `internal/native/operator_runtime_test.go::TestNativeBinaryOperators`, `internal/native/operator_runtime_test.go::TestNativeInPlaceOperators`, `internal/native/operator_runtime_test.go::TestNativeConversionHooks`, `internal/native/operator_runtime_test.go::TestNativeNotImplementedPropagation` |
| `with` / context managers | Tested | `WITH_ENTER`/`WITH_EXIT`, multiple/nested managers, suppression, cleanup on return/break/continue and failed-entry cleanup; `context_managers.py` matches CPython. `async with` is tested through the synchronous driver in P7.24 | `tests/fixtures/semantics/native_with.py`, `tests/fixtures/semantics/context_managers.py`, `tests/fixtures/async/async_with.py`, `internal/native/with_runtime_test.go::TestNativeWithStatement`, `internal/native/async_iteration_runtime_test.go::TestNativeAsyncWith` |
| Decorators | Tested (limited) | Function decorators (single, stacked, parameterised, stateful, closure-returning), class decorators that mutate or replace the class value, and descriptor-correct class decorators that add/rewrite methods, properties or slots. Proxy classes work via `__getattr__`; proxies needing `object.__getattribute__` and callable proxy instances remain explicit gaps | `tests/fixtures/semantics/native_decorators.py`, `tests/fixtures/semantics/native_decorator_descriptors.py`, `internal/native/decorators_runtime_test.go::TestNativeDecoratorApplication`, `internal/native/decorator_descriptor_runtime_test.go::TestNativeClassDecoratorDescriptorBinding`, `internal/native/decorator_descriptor_runtime_test.go::TestNativeClassDecoratorStatefulWrapping` |
| Exceptions | Tested (limited) | Built-in exception classes are type objects in the MRO model, so user subclasses, multiple exception bases, `__init__` overrides, `super().__init__`, `args`, `raise`, bare re-raise, `raise ... from`, `from None`/`__suppress_context__`, `str`/`repr`, `except` with MRO/tuple matching and `else` work; lookup/call, arithmetic/comparison, unpack and iteration errors are catchable. Implicit `__context__`, `ExceptionGroup`/`BaseExceptionGroup`, `except*` splitting/merging and `add_note` work; `exceptions/groups.py` passes. Uncaught exceptions print CPython-shaped file/line/function frames and exit 1. `exceptions/custom.py` and `exceptions/finally.py` match CPython. Gaps: an uncaught group prints one summary line rather than CPython's nested tree; `__traceback__` objects and source-line echo are not implemented; `__str__`/`__repr__` and `__slots__` overrides on exception subclasses are ignored | `tests/fixtures/semantics/native_exception_values.py`, `tests/fixtures/semantics/native_try_except.py`, `tests/fixtures/semantics/native_error_families.py`, `tests/fixtures/exceptions/chaining.py`, `tests/fixtures/exceptions/custom.py`, `tests/fixtures/exceptions/finally.py`, `tests/fixtures/exceptions/groups.py`, `tests/fixtures/exceptions/groups_more.py`, `internal/native/exception_runtime_test.go::TestNativeExceptionRaiseBuiltins`, `internal/native/try_except_runtime_test.go::TestNativeUserExceptionClasses`, `internal/native/exception_groups_runtime_test.go::TestNativeExceptStar`, `internal/native/error_channel_runtime_test.go::TestNativeErrorChannelCaughtLookups`, `internal/native/traceback_runtime_test.go::TestNativeTracebackNestedCalls` |
| Generators | Tested (limited) | Lazy single-pass generators with `yield`, `next`, `for` iteration, multiple yields in loops/conditionals, preserved locals/parameters/closures, `yield from` delegation (forwarding `send`/`throw`, closing on `GeneratorExit`), `send`, `throw`, `close`, `StopIteration.value`, lazy generator expressions, `gi_suspended`/`gi_running` and generator frames in uncaught tracebacks. `gi_frame`/`gi_code`/`gi_yieldfrom` and traceback objects remain gaps | `tests/fixtures/semantics/native_generators.py`, `tests/fixtures/iterators/generators.py`, `tests/fixtures/iterators/throw.py`, `tests/fixtures/iterators/generator_delegation.py`, `tests/fixtures/iterators/generator_expressions.py`, `internal/native/generator_runtime_test.go::TestNativeGenerators`, `internal/native/generator_delegation_runtime_test.go::TestNativeGeneratorYieldFrom`, `internal/native/generator_delegation_runtime_test.go::TestNativeGeneratorSend`, `internal/native/generator_delegation_runtime_test.go::TestNativeGeneratorThrow`, `internal/native/generator_delegation_runtime_test.go::TestNativeGeneratorClose`, `internal/native/generator_expression_runtime_test.go::TestNativeGeneratorExpressions` |
| Imports | Tested (limited) | Local absolute modules compile into the artifact, execute once, cache, and support `import m`, `from m import x` and star imports; explicit missing-module/circular-import diagnostics. `-I`/`--import-path` and `PYTHONPATH` add search roots; extension-only modules report `IMP006`. No `sys.path`/`sys.modules` objects. The full standard library, dynamic imports and native extension/FFI execution (including `pygame`) are Phase 11 in `ROADMAP.md` | `internal/native/import_runtime_test.go::TestNativeLocalImports`, `tests/integration/cli_test.go::TestBinaryRunsLocalModuleImports`, `tests/integration/cli_test.go::TestBinaryImportSearchPaths`, `internal/compiler/import_compat_test.go::TestNativeExtensionModuleIsDiagnosed`, `internal/compiler/import_compat_test.go::TestDottedNativeExtensionIsDiagnosed` |
| Packages and relative imports | Tested (limited) | `__init__.py` packages, submodules/subpackages, `from . import`, relative imports, `__path__` and namespace packages; `IMP005` reports no-parent/beyond-top-level errors. Multi-portion PEP 420 namespace packages resolve across search roots with regular package/module precedence; runtime `__path__` still exposes only the primary first portion. A mid-initialization missing name reports AttributeError rather than CPython’s ImportError | `internal/native/package_runtime_test.go::TestNativePackages`, `tests/integration/cli_test.go::TestBinaryRunsPackageImports`, `tests/integration/cli_test.go::TestBinaryReportsPackageDiagnosticsAgainstTheRightFile`, `internal/compiler/import_compat_test.go::TestMultiPortionNamespaceImportsAcrossSearchRoots`, `internal/compiler/import_compat_test.go::TestRegularPackageInLaterRootWinsOverNamespacePortion`, `tests/corpus/programs/task_board/main.py` |
| `sys`/`math`/`os` modules | Tested (limited) | `sys` exposes version/version_info/platform/maxsize/byteorder/float_repr_style; `math` exposes pi/e/tau/inf/nan and sqrt/fabs/floor/ceil/trunc/isnan/isinf/copysign as first-class functions; `os` exposes name/sep/linesep/pathsep/curdir/pardir. The subset and policy are in [STDLIB.md](STDLIB.md) | `tests/fixtures/semantics/native_stdlib.py`, `internal/native/stdlib_runtime_test.go::TestNativeStdlibModules`, `internal/native/stdlib_runtime_test.go::TestNativeStdlibFunctionsAsValues`, `internal/native/stdlib_runtime_test.go::TestNativeStdlibErrors` |
| `time` module | Tested (limited) | `time`, `perf_counter` and `monotonic` return wall-clock seconds through the platform clock primitive; they are first-class functions. `perf_counter`/`monotonic` alias the wall clock and are not guaranteed monotonic. No `sleep`, `time_ns`, formatting/timezone helpers | `tests/fixtures/semantics/native_time.py`, `internal/native/time_format_runtime_test.go::TestNativeTime` |
| `builtins` module | Tested (limited) | `import builtins` and direct calls such as `builtins.len(...)`; `from builtins import len` is an explicit error until builtins are first-class values | `tests/fixtures/semantics/native_stdlib.py`, `internal/native/stdlib_runtime_test.go::TestNativeStdlibModules` |
| Unpacking | Tested | Exact and starred unpacking of list, tuple, `range` and `str`, nested targets and `for a, b in ...` | `tests/fixtures/semantics/native_unpacking.py`, `internal/native/container_unpack_slice_test.go::TestNativeUnpacking`, `internal/native/container_unpack_slice_test.go::TestNativeUnpackingAndSlicingErrors` |
| `range` | Tested | 1–3 positional arguments, negative steps, `len`, membership, iteration, repr and slicing; slicing returns a `range` | `tests/fixtures/semantics/native_ranges.py`, `tests/fixtures/semantics/native_builtin_iteration.py`, `internal/native/container_runtime_test.go::TestNativeContainers` |
| Comprehensions | Tested | List, dict and set comprehensions, filtered, multiple `for`/`if` clauses and nested forms; lazy generator expressions with nested `for`, filters, tuple targets and closure capture | `tests/fixtures/semantics/native_comprehensions.py`, `tests/fixtures/semantics/native_dict_comprehensions.py`, `tests/fixtures/iterators/generator_expressions.py`, `internal/native/generator_expression_runtime_test.go::TestNativeGeneratorExpressions` |
| `len()` | Tested | `str`, `list`, `tuple`, `dict`, `set` and `range` | `tests/fixtures/semantics/native_builtins.py`, `internal/native/container_runtime_test.go::TestNativeContainers` |
| Builtins | Tested (limited) | `list`, `tuple`, `sorted`, `sum`, `min`, `max`, `enumerate`, `zip`, `reversed`, `abs`, `all`, `any`; `sorted` has no `key`/`reverse`; `enumerate`/`zip`/`reversed` return eager lists | `tests/fixtures/semantics/native_builtins.py`, `tests/fixtures/semantics/native_builtin_iteration.py`, `tests/fixtures/semantics/native_sorted.py`, `internal/native/builtins_runtime_test.go::TestNativeIterableBuiltins` |
| Conversions | Tested (limited) | `str`, `repr`, `bool`, `int` and `float` for supported scalar/container values; `int(str)` decimal and `float(str)` for at most 15 significant digits/exponents in [-22, 22] | `tests/fixtures/semantics/native_conversions.py`, `internal/native/string_runtime_test.go::TestNativeConversionBuiltins`, `internal/native/string_runtime_test.go::TestNativeConversionsRejectArgumentForms`, `internal/native/bigint_integration_runtime_test.go::TestNativeBigIntConversions` |
| Functions | Tested | Direct and indirect calls with positional, keyword, default, keyword-only, `*args` and `**kwargs` parameters; function values stored, passed, returned and called through a per-function binder; closures, cells, `nonlocal` and late binding; `return` and recursion | `tests/fixtures/semantics/native_function_values.py`, `tests/fixtures/semantics/native_closures.py`, `tests/fixtures/semantics/scoping.py`, `internal/native/function_value_runtime_test.go::TestNativeFunctionValues`, `internal/native/function_value_runtime_test.go::TestNativeClosures`, `internal/native/call_runtime_test.go::TestNativeCallBinding` |
| Keyword/default arguments | Tested | Keyword calls, positional and keyword-only defaults, `*args` tuples and `**kwargs` dicts; defaults are evaluated once at definition time and keep identity | `tests/fixtures/semantics/native_defaults.py`, `tests/fixtures/semantics/native_kwargs.py`, `tests/fixtures/semantics/native_varargs.py`, `internal/native/function_value_runtime_test.go::TestNativeIndirectDefaults`, `internal/native/function_value_runtime_test.go::TestNativeIndirectKeywords`, `internal/native/function_value_runtime_test.go::TestNativeIndirectStarArgs`, `internal/native/call_runtime_test.go::TestNativeCallBinding` |
| Arithmetic and comparisons | Tested (limited) | Integer/float arithmetic and comparisons; tagged ints around a boxed bigint layer for exact +,-,*, bitwise, shifts, power, floor-div/mod and comparisons; exact bigint/float comparisons, correctly rounded true division, mixed bigint/float arithmetic and power edges; string concatenation/repetition; container equality and membership; set operators; user-class dunder dispatch for the supported binary/compare/conversion hooks. Unary dunders, subnormal floor/mod and a few float-power/repr ulp edges remain open | `tests/fixtures/semantics/arithmetic.py`, `tests/fixtures/semantics/exact_numerics.py`, `tests/fixtures/semantics/numeric_matrix.py`, `tests/fixtures/semantics/native_ordering_union_slices.py`, `internal/native/exact_numeric_runtime_test.go::TestNativeExactMixedArithmetic`, `internal/native/exact_numeric_runtime_test.go::TestNativeExactMixedComparisons`, `internal/native/exact_numeric_runtime_test.go::TestNativeExactTrueDivision`, `internal/native/exact_numeric_runtime_test.go::TestNativeExactPowerEdges`, `internal/native/order_runtime_test.go::TestNativeSequenceOrdering` |
| `match` | Tested (limited) | Literal, singleton, wildcard, capture, value, sequence/star, mapping/rest, class (positional/keyword/inherited `__match_args__`), OR and AS patterns with guards and CPython-compatible failure cleanup. `control_flow.py` and `native_match.py` match CPython. Custom Sequence/Mapping protocols and descriptor-provided `__match_args__` are explicit limits | `tests/fixtures/semantics/native_match.py`, `tests/fixtures/semantics/control_flow.py`, `internal/native/match_runtime_test.go::TestNativeMatchLiterals`, `internal/native/match_runtime_test.go::TestNativeMatchSequences`, `internal/native/match_runtime_test.go::TestNativeMatchMappings`, `internal/native/match_runtime_test.go::TestNativeMatchClasses`, `internal/native/match_runtime_test.go::TestNativeMatchOrAndCells` |
| Standard-library batch 1 | Tested (limited) | Pinned pure-Python `functools` (`reduce`, `partial`, `wraps`), `itertools` (`count`, `repeat`, `chain`, `islice`, `zip_longest`) and `collections` (`Counter`, `defaultdict`, `deque`) embedded in the artifact and compiled through the import graph; local modules shadow them. `namedtuple`, `wraps` metadata copying, `partial` introspection and container `repr`/dict-subclass identity remain explicit gaps | `tests/fixtures/semantics/native_stdlib_batch1.py`, `tests/fixtures/semantics/native_instance_protocol.py`, `internal/native/stdlib_pure_runtime_test.go::TestNativePureStdlibModules`, `internal/native/stdlib_pure_runtime_test.go::TestNativePureStdlibShadowing`, `internal/native/stdlib_pure_runtime_test.go::TestNativePureStdlibFromImportsAreCompiled`, `internal/native/stdlib_pure_runtime_test.go::TestNativePureStdlibCompileDiagnostics` |
| Standard-library batch 3 | Tested (limited) | Pinned pure-Python `bisect`, `heapq`, `string`, `textwrap` and `statistics` embedded and compiled through the import graph; shell shims, full Unicode/word classification and unsupported helpers remain explicit gaps as documented in `docs/STDLIB.md` | `internal/native/stdlib_batch3_runtime_test.go::TestNativePureStdlibBatch3Modules`, `internal/native/stdlib_batch3_runtime_test.go::TestNativePureStdlibBatch3TextwrapOptions`, `internal/native/stdlib_batch3_runtime_test.go::TestNativePureStdlibBatch3Statistics`, `internal/native/stdlib_batch3_runtime_test.go::TestNativePureStdlibBatch3CompileDiagnostics`, `internal/stdlib/stdlib_test.go` |
| Unsupported constructs | Explicit error | `native: ... not supported yet`; no fallback | — |

Unsupported in the native backend (extension-only imports report `IMP006`; see ADR-0015 for the planned FFI boundary): `__traceback__` objects and source-line
echo, class/instance/bound-method/module `repr` and `str` beyond the supported
user `__repr__`/`__str__` hooks, `%` string formatting, metaclass
`__call__`/`__getattribute__`, class-header
`**kwargs`, callable proxy instances, standard-library modules and attributes
outside the documented subset, `sys.path`/`sys.modules` objects, `os.path`,
built-in method values that escape a call, unsupported built-in methods and
argument forms, tuple/string item deletion, f-string format specs other than
`.[0-9]f`, unary operator dunders,
some float-power/repr ulp edges, subnormal floor/mod, `int(s, base)`/`hex`/
`oct`/`bin` and threads.
Floats use a fixed runtime pool and containers use a general bump allocator that
maps fresh chunks as needed; neither frees storage, and exhaustion is an explicit
`MemoryError`.
Growing a list leaves a negative-length superseded header so aliases follow the
replacement; ADR-0009 documents the mechanism. Dict lookup is linear, not
hash-based.

Sets iterate and print in insertion order rather than CPython's hash order; this
is a deliberate divergence recorded in
[COMPATIBILITY.md](COMPATIBILITY.md).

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
- **Runtime** — execution semantics. In the detailed tables below this column
  is historical: it describes the retired bytecode VM, not the native backend.
- **Tests** — historical alongside the retired runtime column.
- `—` means not applicable to that layer.

A row with Frontend `Yes` and Runtime blank is a parser-only feature. This is
normal during Phase 2 and must not be read as working Python.

**Historical tables.** The feature tables below were written for the retired
bytecode VM. Their Frontend columns remain current. Their Runtime/Tests/Status
columns record coverage that has not been ported to the native backend and are
not current claims. The native matrix above is authoritative for execution.

---

## Source and lexical structure

| Feature | Frontend | Retired VM runtime | Retired tests | Historical status | Notes |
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
| Identifiers and keywords | Yes | — | Yes | Tested | Unicode identifier categories, hard-keyword table; NFKC normalisation and identifier decoding remain later-stage work, so token and AST names keep the raw spelling |
| Soft keywords (`match`, `case`, `_`, `type`) | Yes | — | Yes | Tested | Emitted as NAME; the parser decides their role |
| Numeric literals | Yes | — | Yes | Tested | Bases, underscores, floats, exponents, imaginary; leading-zero/value checks are later-stage |
| String/bytes literals and escapes | Yes | — | Yes | Tested | Prefixes, triple quotes, raw strings, bytes; token text stays raw, malformed escapes diagnosed |
| f-strings (PEP 701) | Yes | — | Yes | Tested | Nested same quotes, nested fields, format specs, `=` fields, `\N{...}`; CPython position quirk documented in ADR-0005 |
| Operators and delimiters | Yes | — | Yes | Tested | Maximal munch; includes `:=`, `->`, `@=`, `**=`, `//=`, `...` |
| Lexical diagnostics (`LEX` codes) | Yes | — | Yes | Tested | Stable codes, source spans, golden rendering; invalid input never panics |

---

## Statements

| Feature | Frontend | Retired VM runtime | Retired tests | Historical status | Notes |
|---------|----------|---------|-------|--------|-------|
| Expression statements | Yes | Yes | Yes | Tested | Evaluated for effect; covered by the differential fixtures. |
| Simple assignment and chained assignment | Yes | Yes | Yes | Tested | Locals, globals, attributes and items; chained targets evaluated left to right. |
| Augmented assignment | Yes | Yes | Yes | Tested | Target evaluated once; arithmetic operators covered by the arithmetic fixture. |
| Annotated assignment | Yes | Yes | No | In progress | Values are assigned and annotations stored in `__annotations__`; annotations are not enforced and have no differential fixture. |
| `del` | Yes | Yes | Yes | In progress | Names, attributes, items and local slots work in unit tests; deleting a missing name raises `NameError`. No differential fixture yet. |
| `pass` | Yes | Yes | No | In progress | No-op; exercised indirectly but not by a dedicated fixture. |
| `if` / `elif` / `else` | Yes | Yes | Yes | Tested | Covered by the control-flow fixture. |
| `while` / `else` | Yes | Yes | Yes | Tested | Including loop `else`; covered by the control-flow fixture. |
| `for` / `else` | Yes | Yes | Yes | Tested | Iterates built-in containers, ranges and generators; loop `else` covered. |
| `break` / `continue` | Yes | Yes | Yes | Tested | Cleanup blocks run on transfer. |
| `return` | Yes | Yes | Yes | Tested | `finally`/`with` cleanup runs before the function returns. |
| `yield` / `yield from` | Yes | Yes | Yes | Tested | Generator suspension, delegation and `StopIteration.value` covered by the generator fixture. |
| `raise` and `raise ... from` | Yes | Yes | Yes | Tested | Explicit `__cause__` chaining; re-raise in handlers; covered by the exception fixture. |
| `try` / `except` / `else` / `finally` | Yes | Yes | Yes | Tested | Matching by MRO, handler binding, `else`, `finally` and return interaction. |
| `except*` and exception groups | Yes | Yes | Yes | Tested (limited) | `ExceptionGroup`/`BaseExceptionGroup`, splitting/merging, nested `except*`, subclass promotion and residual re-raise; uncaught groups print one summary line rather than CPython's nested tree. |
| `with` and multiple context managers | Yes | Yes | Yes | Tested | `__enter__`/`__exit__`, nesting, suppression and return interaction covered by the context-manager fixture. |
| `match` statement | Yes | Yes | Yes | Tested | Literal, singleton, wildcard, capture, OR, AS, sequence, mapping and class patterns; guards. |
| `import` / `from ... import` | Yes | Yes | Yes | Tested (subset) | Local source modules resolved by the CLI are bundled; `sys`/`math` are built in. Missing modules raise `ModuleNotFoundError`; relative and circular imports are rejected. |
| `global` / `nonlocal` | Yes | Yes | Yes | In progress | `nonlocal` is covered by the scoping fixture; `global` has unit-level lowering coverage only. |
| `assert` | Yes | Yes | Yes | In progress | Raises `AssertionError` with the message in executor tests; the optimization flag is not implemented. |
| `async def` / `await` | Yes | Yes | Yes | Tested (limited) | Calling an `async def` returns a coroutine object; `await` drives nested coroutines, propagates results/exceptions and works through methods/loops/try-finally. Single-shot without external suspension; custom `__await__` is an explicit error. |
| `async for` / `async with` | Yes | Yes | Yes | Tested (limited) | `async for` over async generators (including `else`/`break`/`continue`), `async with` ordering/nesting/suppression/cleanup, async comprehensions and awaited `__aenter__`/`__aexit__` work under the synchronous `send(None)` driver. No scheduler/event loop. |
| Decorators | Yes | Yes | Yes | Tested | Function and class decorators, including descriptor-correct class decorators; covered by the decorator fixtures. |
| `type` alias statement (PEP 695) | Yes | No | Yes | Frontend only | Parsed; runtime and evaluation pending. |
| Type parameter lists (PEP 695) | Yes | No | Yes | Frontend only | Parsed; runtime and evaluation pending. |

---

## Expressions and operators

| Feature | Frontend | Retired VM runtime | Retired tests | Historical status | Notes |
|---------|----------|---------|-------|--------|-------|
| Literals and constants | Yes | Yes | Yes | Tested | `None`, booleans, ints (arbitrary precision), floats, complex, strings, bytes and `Ellipsis`; `True` vs `1` distinguished. |
| Names and attribute access | Yes | Yes | Yes | Tested | Module/class/instance lookup, methods, properties; missing names raise `NameError`/`AttributeError`. |
| Subscription and slicing | Yes | Yes | Yes | Tested | Negative indices, steps, slice assignment/deletion for lists, dict item access. |
| Calls with positional/keyword arguments | Yes | Yes | Yes | Tested | `*args`/`**kwargs` unpacking and duplicate-keyword errors. |
| Positional-only (`/`) and keyword-only (`*`) parameters | Yes | Yes | Yes | Tested | Binding errors carry Python-compatible messages. |
| Unary and binary arithmetic | Yes | Yes | Yes | Tested | Mixed int/float, big integers; covered by the arithmetic fixture. |
| Division, floor division, modulo | Yes | Yes | Yes | Tested | Exact floor/modulo sign rules and `ZeroDivisionError`. |
| Power and matrix multiplication | Yes | Yes | Yes | In progress | `**` (including big integers and negative exponents) is tested; `@`/`@=` are not implemented. |
| Bitwise and shift operators | Yes | Yes | Yes | Tested | Arbitrary precision; negative operands follow Python semantics. |
| Comparisons and chaining | Yes | Yes | Yes | In progress | Comparisons are exercised by fixtures; full chaining and tuple/list ordering are unit-tested only. |
| Boolean operators and short-circuiting | Yes | Yes | Yes | Tested | `and`/`or` return operands, not booleans. |
| Conditional expression | Yes | Yes | No | In progress | Lazy branches are implemented; no differential fixture yet. |
| Walrus `:=` | Yes | Yes | Yes | Tested | Binds in the enclosing scope; covered by the scoping fixture. |
| Lambda | Yes | Yes | Yes | Tested | Late binding covered by the scoping fixture. |
| Starred expressions | Yes | Yes | Yes | In progress | Call and display unpacking are unit-tested; no differential fixture yet. |
| List/set/dict displays | Yes | Yes | Yes | In progress | List displays are covered by fixtures; set/dict displays and unpacking are unit-tested only. |
| Comprehensions (list/set/dict) | Yes | Yes | Yes | Tested | Eager list/dict/set comprehensions; `iter()` on the outermost iterable runs at creation time, matching CPython. |
| Generator expressions | Yes | Yes | Yes | Tested | Lazy iteration through the generator machinery. |
| `await` | Yes | Yes | Yes | Tested (limited) | Coroutine-to-coroutine await with result/exception propagation; custom `__await__` is an explicit error. |
| f-string evaluation | Yes | Yes | Yes | Tested | Conversions, format specs and `=` fields; covered by the string fixture. |
| Identity (`is`, `is not`) | Yes | Yes | Yes | In progress | Singletons and small ints behave as documented; executor-level tests only. Divergences in `docs/COMPATIBILITY.md`. |
| Membership (`in`, `not in`) | Yes | Yes | Yes | In progress | Strings, sequences, dicts, sets, ranges and bytes are unit-tested; no differential fixture yet. |

---

## Functions, scopes and classes

| Feature | Frontend | Retired VM runtime | Retired tests | Historical status | Notes |
|---------|----------|---------|-------|--------|-------|
| Function definition and calls | Yes | Yes | Yes | Tested | Frames, cells, defaults and bound methods. |
| Default arguments (evaluated once) | Yes | Yes | Yes | Tested | Covered by the scoping fixture. |
| Keyword arguments and `**kwargs` | Yes | Yes | Yes | Tested | Keyword-only parameters and `**kwargs` binding. |
| Closures, cells and late binding | Yes | Yes | Yes | Tested | Covered by the scoping fixture, including late-bound lambdas. |
| Recursion and recursion limit | Yes | Yes | Yes | In progress | Frames are capped at 1000 with `RecursionError`; no differential recursion fixture yet. |
| Function annotations | Yes | No | Yes | Frontend only | Parsed and attached to the function object in IR, but not yet exposed through `__annotations__`. |
| `class` definitions | Yes | Yes | Yes | Tested | Namespaces, `__qualname__`, methods, properties and `__set_name__`. |
| Inheritance and C3 MRO | Yes | Yes | Yes | Tested | Runtime C3, `__mro__`, `isinstance`/`issubclass` covered by the class fixture. Static checks remain compile-time diagnostics. |
| `super()` | Yes | Yes | Yes | Tested | Zero-argument form covered by the class fixture; explicit `super(C, obj)` is unsupported. |
| Descriptors (`__get__`, `__set__`, `__delete__`) | Yes | Yes | Yes | Tested | Data/non-data descriptor precedence, property setters/deleters and slot descriptors. |
| `property` | Yes | Yes | Yes | Tested | Getter, setter and deleter forms, including decorator syntax. |
| `__slots__` | Yes | Yes | Yes | Tested | Slot descriptors, slot storage and missing-attribute errors. |
| Metaclasses | Yes | Yes | Yes | Tested (limited) | Explicit/inherited metaclass selection, `__prepare__`, `__new__`/`__init__`, `__init_subclass__`, `__class_getitem__` and three-argument `type()`; metaclass `__call__`/`__getattribute__` remain limited. |
| `__init_subclass__` | Yes | Yes | Yes | Tested | Runs on the first parent in the new MRO with class-header keyword forwarding. |
| Operator overloading | Yes | Yes | Yes | Tested | Binary, reflected, unary and comparison dunders; in-place variants fall back to binary. |
| `__getattr__` / `__getattribute__` | Yes | Yes | Yes | In progress | `__getattr__` fallback works; full `__getattribute__` interception is not implemented. |
| Monkey patching | No | Yes | No | In progress | Class and instance dictionaries are mutable, but the full attribute protocol is incomplete. |
| `__class__` cell in methods | Yes | Yes | Yes | Tested | Zero-argument `super()` uses it. |

---

## Exceptions

| Feature | Frontend | Retired VM runtime | Retired tests | Historical status | Notes |
|---------|----------|---------|-------|--------|-------|
| Built-in exception hierarchy | Yes | Yes | Yes | Tested | `BaseException`/`Exception` tree with common subclasses; unit and fixture coverage. |
| `try`/`except` matching by MRO | Yes | Yes | Yes | Tested | Tuple targets and subclass matching; covered by the exception fixture. |
| Implicit chaining (`__context__`) | Yes | Yes | Yes | Tested | Handled exceptions become the context of a new escape; same-object and no-current rules match CPython. |
| Explicit chaining (`raise ... from`) | Yes | Yes | Yes | Tested | `__cause__` is set only by an explicit `from`; `from None` sets `__suppress_context__`; bare re-raise preserves both. |
| `add_note` / `__notes__` | Yes | Yes | Yes | Tested | Notes render in uncaught output and reject non-string arguments. |
| `finally` and return interaction | Yes | Yes | Yes | Tested | Cleanup runs on return, break, continue and exception paths. |
| Custom exception classes | Yes | Yes | Yes | Tested | Built-in exception classes are MRO type objects; subclasses, multiple exception bases, `super().__init__`, matching and ordering are covered by `native_try_except.py` and `exceptions/custom.py`. |
| Exception groups and `except*` | Yes | Yes | Yes | Tested (limited) | Construction/validation, `message`/`exceptions`, split/derive, `except*` clause merging and residual re-raise; uncaught group text is a single summary line. |
| Tracebacks and uncaught reporting | Yes | Yes | Yes | Tested (limited) | Uncaught exceptions print `File "...", line N, in name` frames and the final `Type: message`; `__traceback__` objects, source-line echo and generator frames remain open. |
| Exit status on uncaught exception | Yes | Yes | Yes | Tested | `scute run` exits 1; covered by CLI and executor tests. |

---

## Iteration, generators and async

| Feature | Frontend | Retired VM runtime | Retired tests | Historical status | Notes |
|---------|----------|---------|-------|--------|-------|
| Iterator protocol (`iter`/`next`) | Yes | Yes | Yes | Tested | Sequences, dicts, sets, ranges, bytes, generators. |
| `for` over built-in containers | Yes | Yes | Yes | Tested | Covered by the control-flow fixture. |
| `range`, `enumerate`, `zip`, `map`, `filter` | Yes | Yes | Yes | In progress | `range` and `enumerate` are tested; `zip`, `map` and `filter` are not implemented. |
| Generators | Yes | Yes | Yes | Tested | Suspension/resumption, `yield from` and final return value; covered by the generator fixture. |
| `send`, `throw`, `close` | Yes | Yes | Yes | Tested | `send`, `throw` and `close`; generator state attributes are exposed. |
| `yield from` delegation | Yes | Yes | Yes | Tested | Including the delegated generator's return value. |
| Generator expressions | Yes | Yes | Yes | Tested | Lazy iteration through the generator machinery. |
| Async functions and `await` | Yes | Yes | Yes | Tested (limited) | Kind-29 coroutine objects, lazy body start, nested awaits and exception propagation; single-shot driver, custom `__await__` unsupported. |
| Async generators and `async for` | Yes | Yes | Yes | Tested (limited) | Kind-30 async generators share the generator resume machine; `__aiter__`/`__anext__`/`asend(None)`/`aclose`/limited `athrow`, `async for`, async comprehensions and awaited async context managers work. No scheduler; async generator expressions and exception handling inside async generators remain explicit limits. |
| Event loop / `asyncio` | No | No | No | Not started | Documented synchronous driver only; a scheduler needs an external suspension source |

---

## Object model and built-in types

| Feature | Frontend | Retired VM runtime | Retired tests | Historical status | Notes |
|---------|----------|---------|-------|--------|-------|
| Dynamic typing and runtime type dispatch | — | Yes | Yes | Tested | Values carry concrete runtime types; `type()` and `isinstance()` work for the subset. |
| Reference semantics and identity | — | Yes | Yes | Tested | Pointer identity with documented interning divergences. |
| Truthiness | — | Yes | Yes | Tested | Unit-tested across all value kinds. |
| Equality and hashing contract | — | Yes | Yes | Tested | `hash()`, `__eq__`, `__hash__`, `__bool__` and `__len__` dispatch; dicts are hash-indexed, sets remain linear. |
| Arbitrary-precision `int` | — | Yes | Yes | Tested | No overflow or wrapping; covered by the arithmetic fixture. |
| `float` and `complex` | — | Yes | Yes | Tested | Arithmetic, repr and special values are unit-tested. |
| `bool` as `int` subclass | — | Yes | Yes | Tested | `isinstance(True, int)` and `issubclass(bool, int)` follow CPython; bool arithmetic is covered by the arithmetic fixture. |
| `str` Unicode semantics | — | Yes | Yes | Tested | Codepoint indexing/length/slicing, methods, f-strings; covered by the string fixture. |
| `bytes` and `bytearray` | — | Yes | Yes | Tested | Indexing, slicing, iteration, mutation methods and UTF-8/ASCII/Latin-1/UTF-16/UTF-32 codecs. |
| `list` | — | Yes | Yes | Tested | Mutation, identity, slicing and methods. |
| `tuple` | — | Yes | Yes | In progress | Indexing, slicing, comparison and use as values are unit-tested; no differential fixture yet. |
| `dict` (insertion ordered) | — | Yes | Yes | Tested | Insertion order, hash-indexed lookup, equality and methods. |
| `set` and `frozenset` | — | Yes | Yes | Tested | Mutable and immutable sets, membership, equality and hashing; deterministic order. |
| `range` and `slice` | — | Yes | Yes | Tested | Iteration, indexing, slicing and negative steps. |
| `None`, `NotImplemented`, `Ellipsis` singletons | — | Yes | Yes | Tested | All three singletons exist and are exposed through builtins. |
| Attribute protocol and `__dict__` | — | Yes | Yes | In progress | Instance/class lookup and methods work; instance `__dict__` exposure is incomplete. |
| Garbage collection semantics | — | Yes | Yes | Historical | Retired VM used Go GC. The native runtime has no reclamation yet; see `docs/COMPATIBILITY.md`. |
| `__del__` / finalizers | — | No | No | Not started | Safepoint finalizer queue planned |
| Weak references | — | No | No | Not started | Likely unsupported in v1 |
| `id()` | — | No | No | Not started | Will not match CPython addresses |

---

## Modules, imports and standard library

| Feature | Frontend | Retired VM runtime | Retired tests | Historical status | Notes |
|---------|----------|---------|-------|--------|-------|
| Module execution and globals | Yes | Yes | Yes | Tested | Module code runs with `__name__`/`__builtins__` globals. |
| `import` machinery and `sys.modules` | Yes | Yes | Yes | In progress | Local modules are compiled into the artifact and cached at runtime; `sys.modules` itself is not exposed. |
| Packages and `__path__` | No | No | No | Not started | |
| Relative imports | No | No | No | Not started | |
| Circular imports | No | No | No | Not started | |
| `__main__` semantics | Yes | Yes | Yes | In progress | Executed modules see `__name__ == '__main__'`; no fixture asserts it yet. |
| `builtins` module | No | No | No | Not started | Builtins are available through lookup but not as an importable module. |
| `print` | Yes | Yes | Yes | Tested | `sep`, `end` and multiple arguments; `flush` is a no-op and `file=` is rejected explicitly. |
| Pure-Python stdlib compilation | Yes | Yes | Yes | Tested (limited) | Pinned sources under `internal/stdlib/lib/` are embedded and compiled through the import graph |
| `sys`, `os`, `math` | Yes | Yes | Yes | Tested (limited) | Pinned subsets of `sys`, `math`, `os` and `time`; see [STDLIB.md](STDLIB.md). |
| `collections`, `itertools`, `functools` | Yes | Yes | Yes | Tested (limited) | Pinned pure-Python subsets embedded in the artifact; see the module rows in [STDLIB.md](STDLIB.md). |
| `json`, `re`, `pathlib`, `dataclasses` | Yes | Yes | Yes | Tested (limited) | Pinned pure-Python subsets embedded in the artifact; see [STDLIB.md](STDLIB.md). File I/O, regex flags/lookaround, filesystem pathlib methods and frozen/slots dataclasses are explicit gaps. |
| `typing` | No | No | No | Not started | Runtime typing behaviour only |
| Native C extensions | — | No | No | Unsupported | Out of scope until proven otherwise |

---

## Tooling and observable behaviour

| Feature | Status | Notes |
|---------|--------|-------|
| `scute check` | Tested (CLI) | Source, encoding, lexical, parse and semantic diagnostics; no toolchain |
| `scute build` | Tested (subset) | Emits textual LLVM IR and links a native executable; `--target OS/ARCH` selects any of the six targets |
| `scute compile` | Tested (subset) | Alias for `build`; native executable output, not bytecode |
| `scute run` | Tested (subset) | Builds a temporary executable and runs it; streams and exit status pass through |
| Native LLVM IR emission | Tested | Deterministic text generation for supported IR |
| Toolchain link step | Tested (macOS/arm64) | `clang -O2 -nostdlib -Wl,-e,_start ... -lSystem`; freestanding memory helpers keep optimised output libc-free; `SCUTE_CLANG` and captured diagnostics |
| Linux/Windows runtimes | Tested (all six targets) | `linux_arm64.s`, `linux_amd64.s`, `windows_amd64.s` and `windows_arm64.s` are executed natively by the CI test matrix |
| Token dump for fixtures/debugging | Tested | Deterministic `lexer.Dump` format used by golden tests and differential failures |
| AST dump for fixtures/debugging | Tested | Deterministic `ast.Sprintf` output with optional byte ranges, used by parser goldens |
| Symbol-table dump for fixtures/debugging | Tested | Deterministic `semantic.Dump` output for scope/binding review and goldens |
| IR dump for fixtures/debugging | Tested | Deterministic `ir.Sprint` output used by golden IR tests |
| Standalone executable output | Tested (subset) | `scute build` produces a native executable; no interpreter or artifact is required |
| Traceback rendering | Tested (limited) | Uncaught exceptions print CPython-shaped file/line/function frames and implicit/explicit cause chains with notes; source lines, column markers, `__traceback__` objects and the nested group tree are not emitted |
| Exit status propagation | Tested (subset) | The program entry exits through the `exit` syscall; compiler failures use status 1 |
| Bytecode artifact format | Removed | `.scbc` and the bytecode backend were deleted |
| Bytecode disassembly | Removed | No bytecode disassembler remains |
| REPL | Unsupported | Not a project goal |
| CPython C API compatibility | Unsupported | Not a goal |

---

## Deliberate divergences

These are known consequences of the architecture. The authoritative list, with
observable impact, is [COMPATIBILITY.md](COMPATIBILITY.md).

| Divergence | Effect | Rationale |
|------------|--------|-----------|
| UTF-8 byte strings | `len`, indexing and slicing use code points; comparison is byte-oriented | Runtime stores bytes; full Unicode collation is not implemented |
| No memory reclamation | The assembly runtime allocates and does not free; long-running programs grow | `mmap`-based allocation without a collector |
| Traceback text scope | Uncaught reports carry file/line/function frames, chains and notes; no source-line echo, column markers, `__traceback__` objects or nested group tree | P7.16/P7.17 scope |
| No C runtime or libc | Program output uses raw `write` syscalls; `printf`, `malloc` and `errno` are unavailable | Keep the produced program minimal and under project control |
| Platform coverage | macOS/arm64, macOS/amd64, Linux/arm64/amd64 and Windows/amd64/arm64 are executed natively by the CI test matrix | Platform runtimes are hand-written assembly; cross-compilation can emit all six targets |
| No GIL or threads | Concurrency is unsupported | No concurrency model designed |
| No C-extension ABI | Packages with native extensions cannot run | Out of scope; no CPython ABI |
| No bytecode artifact | There is no `.scbc` format or VM | Native-only product direction |

---

## Support-claim audit

`scripts/check-support-claims.sh` verifies that every row in the
[Native backend status](#native-backend-status) table whose Status starts with
`Tested` or `Fully supported` carries auditable test evidence. Rows with
`In progress`, `Unsupported`, `Explicit error`, `Not started`, `Removed` or
`Frontend only` are not support claims and use `—` in the Evidence column.

The Evidence cell is a comma-separated list of backticked references resolved
against the repository root:

- `path/to/file` — a repository-relative regular file, such as a fixture under
  `tests/fixtures/` or a corpus program under `tests/corpus/programs/`.
- `path/to/file_test.go::TestName` — a top-level `Test...` or `Fuzz...`
  function that must exist in the named `*_test.go` file.
- `path/to/glob_*.ext` — a glob pattern that must match at least one regular
  file; concrete paths are preferred.

Every supported row needs at least one reference. Malformed syntax, missing
evidence, unknown statuses, and paths or test functions that do not exist fail
the command with line-specific diagnostics and a nonzero exit status. CI runs
`scripts/check-support-claims.sh`; run it locally before changing a row's
status or evidence.

---

## Updating this file

1. Change the row's cells only with the matching code and tests in the same
   change.
2. Parsing support must not upgrade the Runtime column.
3. A `Tested`/`Fully supported` claim requires differential fixtures against
   CPython 3.12 and a passing CI run.
4. New unsupported features need an explicit diagnostic path and a row here.
5. Keep the summary at the top accurate; it is the first thing readers see.
