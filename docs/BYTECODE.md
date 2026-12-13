# Bytecode and the `.scbc` artifact

> **Historical document — superseded.** Scute removed bytecode from the
> compiler and the product (ADR-0007). The `.scbc` format, the bytecode backend,
> `internal/bytecode`, `internal/vm` and `internal/irvm` no longer exist. This
> page records the retired design for history only and is not a description of
> current behaviour. See [NATIVE.md](NATIVE.md) for the native backend.

`internal/bytecode` defines Scute's versioned artifact format. `internal/codegen`
lowers verified IR into it, and `internal/vm` executes it. Bytecode is a backend
artifact, never the compiler's IR (ADR-0001). The frontend never sees opcodes,
and the VM never imports the parser, AST, semantic analysis or lowering code.

```
verified IR -> internal/codegen -> bytecode.Module -> Marshal -> .scbc
                                                        |
                                                        v
                                              internal/vm executes
```

`internal/irvm` remains as the Phase 5 IR reference executor. The Phase 6
equivalence test runs every fixture through both executors and compares stdout,
stderr and exit status.

---

## 1. Artifact layout

All integers are little-endian.

```text
magic         4 bytes   "SCBC"
format        uint16    currently 1
runtime ABI   uint16    currently 1

module
  name        string
  file        string    base name recorded for diagnostics
  entry       int32     entry function index
  constants   count + literal pool
  line table  count + (byte offset, line)
  functions   count + code objects
  imports     sorted module-name manifest
  exports     sorted public-name manifest
  dependencies count + embedded modules
```

Strings and byte slices are `uint32 length` followed by raw bytes. Lists are a
`uint32 count` followed by their elements.

A code object contains:

- name, qualified name and kind (`module`, `function`, `lambda`,
  `comprehension`, `class-body`, `type-alias`);
- flags (async, generator, coroutine, async generator) and PEP 695 type-parameter
  names;
- parameters with their slot index and binding kind;
- slots (name, kind, type, parameter kind);
- the temporary-value area size;
- exception regions (handler block index);
- blocks with a name, an instruction stream and the regions protecting them.

Each instruction records its opcode, small integer operands, a constant-pool
index, a line number, an optional name or names, display/map/call/import
metadata, a referenced code object, closure cells, a pattern,
default/annotation value IDs, source byte offsets and an async flag. The
encoding is explicit rather than reflection-based so the format is stable and
deterministic.

Decoding rejects a bad magic, an unsupported format version or ABI, implausible
counts, truncation and out-of-range entry blocks. A corrupted artifact is a
diagnostic, never a panic.

## 2. Stack contract

The VM is a stack machine. An instruction consumes operands from the frame
stack and pushes its results. Every IR instruction is selected as:

```text
push operand values (PUSH_VALUE / LOAD_LOCAL / CONST / ...)
OP                      consumes them and pushes results
STORE_VALUE vN ...      spills results to the frame's temporary area
```

Temporary values live in a frame value area indexed by the IR value ID, so
control-flow joins never depend on stack depth. The compiler emits the stack
discipline; the verifier already guarantees IR use-def and dominance.

Examples:

| IR | Bytecode |
|----|----------|
| `v2 = CONST 1` | `CONST #c; STORE_VALUE v2` |
| `v4 = BINARY add [v2,v3]` | `PUSH_VALUE v2; PUSH_VALUE v3; BINARY add; STORE_VALUE v4` |
| `STORE_LOCAL s1 [v2]` | `PUSH_VALUE v2; STORE_LOCAL s1` |
| `v5 = CALL callee=v2 args=[v3]` | `PUSH_VALUE v2; PUSH_VALUE v3; CALL ...; STORE_VALUE v5` |
| `JUMP b3` | `JUMP -> b3` |

Blocks start and end with an empty operand stack. When an exception unwinds to a
handler, the VM discards any partially pushed operands before entering the
handler block.

The backend applies conservative stack value forwarding: when a value is stored
and immediately reloaded, and that is its only load, both instructions are
dropped and the value stays on the stack. Pattern values read directly from the
frame area are excluded.

## 3. Slots, cells and values

- Slots are frame storage: locals, cells and free variables. The bytecode uses
  dense slot indices assigned from the IR slot order.
- Cell slots hold a `*runtime.Cell`; free slots are seeded from the function's
  closure cells.
- Values are dense-ish temporary indices (`NumValues` bounds the area). The VM
  allocates `NumValues` entries per frame and reports an internal error if an
  instruction references an out-of-range value.
- Module globals and class namespaces stay in `*runtime.Dict`, exactly as in the
  runtime object model.

## 4. Exceptions and control flow

`JUMP`, `BRANCH`, `RETURN`, `RAISE`, `RERAISE`, `MATCH_EXCEPTION`,
`MATCH_PATTERN` and `UNREACHABLE` are terminators. A block's `Regions` list is
innermost last; on a Python exception the VM picks the last region, records the
exception as the frame's current exception, clears the stack and enters the
handler block. `CATCH` pushes the current exception.

The lowering of `try`/`except`/`else`/`finally`, `with`, `for`/`while` `else` and
`match` is unchanged from IR; the bytecode only encodes the resulting CFG.

## 5. Calls, classes and generators

- `CALL` pushes the callee followed by its argument values. Metadata records
  positional, starred, keyword and double-star forms; the VM expands them in
  order and rejects duplicate keywords.
- `MAKE_FUNCTION` and `BUILD_CLASS` carry a code-object index and closure slots.
  Defaults, keyword defaults and annotations are pushed as values. An `Unbound`
  literal marks a missing default (for example an unfilled keyword-only slot).
- `BUILD_CLASS` executes the class-body code object, then creates the class,
  binds `__class__`, sets owner classes on methods and calls `__set_name__`.
- Generators use the Phase 5 suspension protocol (a goroutine rendezvous). The
  bytecode VM keeps that implementation; replacing it with an explicit frame
  state machine is a later optimisation, not a semantic requirement.

## 6. Determinism and debug information

`Marshal` is deterministic: identical modules produce identical bytes. Map
iteration is not used. Artifacts record the module's base filename, a constant
pool, a source-offset line table, per-instruction line numbers and byte ranges.
Tracebacks use the line table.

`bytecode.Sprint` is a stable disassembly used by tests and debugging. It prints
module/function/slot/region/block structure and every instruction with its
operands.

## 7. Loading and the CLI

- `scute compile FILE` writes `FILE.scbc` (or the `-o` path) atomically.
- `scute run FILE` compiles source in process and executes the resulting module.
- `scute run FILE.scbc` decodes the artifact and executes it. A non-`.scbc` file
  whose contents start with the magic is treated as an artifact too.
- Local source imports resolved by the CLI are compiled recursively and
  embedded as dependencies. `scute run` executes the bundled modules; `sys` and
  `math` remain built-in. Circular imports are not linked.
- Each module records sorted import and export manifests.

## 8. Known limitations

- No optimizer beyond conservative stack value forwarding; slots use IR
  numbering and there is no separate register allocator.
- No standalone executable packaging.
- Tracebacks have line numbers but no source excerpts.
- Circular imports and relative imports are not linked.
- The IR reference executor is still shipped for conformance tests; it is not
  used by the CLI.
- The format is versioned but not yet frozen for third-party tooling. Breaking
  changes require a version bump and an ADR.
