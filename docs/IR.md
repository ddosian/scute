# Intermediate Representation (IR)

`internal/ir` defines Scute's typed, target-independent intermediate
representation. It is the contract between the frontend and every code
generator. Textual LLVM IR is a backend artifact, never the compiler's IR
(ADR-0007).

The IR package imports `internal/source` for spans only. It does not import the
AST, parser or semantic analysis. Lowering lives in `internal/compiler` and
consumes the AST plus semantic metadata.

---

## 1. Shape

```text
Program
  Module  *Function          the module unit
  Functions []*Function      module and every nested unit, in creation order

Function
  Kind        module | function | lambda | comprehension | class-body | type-alias
  Slots       frame storage (locals, cells, free variables)
  Params      ordered parameter slots (including hidden comprehension args)
  Blocks      CFG blocks; entry is explicit
  Regions     exception regions
  flags       async, generator, coroutine, async-generator
  TypeParams  PEP 695 names
```

A **block** is a straight-line instruction sequence ending in exactly one
terminator. A block is never empty. Exception handlers are ordinary blocks
that can be reached through an `ExceptionRegion`.

A **value** is an SSA temporary with a type and one defining instruction. A
**slot** is mutable frame storage: function locals, cells and free variables.
There are intentionally no SSA phis; values that cross control-flow joins use a
temporary slot, because Python locals and stack temporaries are mutable and
observable.

## 2. Types

| Type | Meaning |
|------|---------|
| `Dyn` | any Python object; the default |
| `None` | the `None` singleton |
| `Bool` | `True`/`False` |
| `Int` | arbitrary-precision integer |
| `Float` | binary float |
| `Complex` | complex number |
| `Str` | Unicode string |
| `Bytes` | bytes object |
| `Tuple` | tuple value |
| `Cell` | cell object reference when a backend models cells as values |
| `Unbound` | an unbound local/cell marker |
| `Ellipsis` | the `Ellipsis` singleton |

`Dyn` accepts every type. The verifier only enforces types where lowering
proves them; otherwise values stay `Dyn`. No backend may assume an unboxed
representation for `Dyn`.

## 3. Frame storage

`SlotKind` is `local`, `cell` or `free`.

- **local**: ordinary function/local-variable storage.
- **cell**: a local captured by a nested scope.
- **free**: a cell owned by an enclosing scope and captured here.

`ParamKind` is `positional-only`, `positional`, `vararg`, `keyword-only` or
`kwarg`. Non-parameter slots use `none`. Comprehension units have one hidden
first positional parameter (`.__iter0`) carrying the already-evaluated first
iterable; `Hidden` marks it.

Module globals and class namespaces are not slots:

- module and function global access uses `LOAD_GLOBAL`/`STORE_GLOBAL`;
- class-body names use `LOAD_NAME`/`STORE_NAME`/`DELETE_NAME`, modelling the
  class namespace that falls back to globals.

## 4. Instructions

Instruction fields are intentionally general; the opcode determines which are
meaningful. `Args` are SSA operands, `Results` are SSA results, `Blocks` are CFG
successors, `Slot`/`Slots` are frame slots, `Name`/`Names` are identifiers,
`Int`/`Ints` are operator codes or small counts, `Literal` is a constant
payload, and the remaining slices carry structured operands.

### Constants and storage

| Op | Fields | Result |
|----|--------|--------|
| `CONST` | `Literal{Type, Raw, ...}` | constant of `Literal.Type` |
| `LOAD_LOCAL` / `STORE_LOCAL` / `DELETE_LOCAL` | `Slot` (local) | load result |
| `LOAD_CELL` / `STORE_CELL` / `DELETE_CELL` | `Slot` (cell) | load result |
| `LOAD_FREE` / `STORE_FREE` / `DELETE_FREE` | `Slot` (free) | load result |
| `LOAD_GLOBAL` / `STORE_GLOBAL` / `DELETE_GLOBAL` | `Name` | load result |
| `LOAD_NAME` / `STORE_NAME` / `DELETE_NAME` | `Name` | load result |

`Literal.Raw` keeps the source spelling until literal decoding lands. Typed
payload fields are filled for compiler-created control constants.

### Objects and displays

| Op | Operands |
|----|----------|
| `LOAD_ATTR` | object; `Name` |
| `STORE_ATTR` | object, value; `Name` |
| `DELETE_ATTR` | object; `Name` |
| `LOAD_ITEM` | object, key |
| `STORE_ITEM` | object, key, value |
| `DELETE_ITEM` | object, key |
| `BUILD_SLICE` | lower, upper, step (nil operands allowed) |
| `BUILD_LIST` / `BUILD_TUPLE` / `BUILD_SET` | `Items` (`Starred` expands) |
| `BUILD_MAP` | `Map` (`Unpack` has nil key) |
| `LIST_APPEND` / `SET_ADD` | accumulator, value |
| `MAP_SET` | accumulator, key, value |
| `BUILD_STRING` | parts; result `Str` |
| `FORMATTED_VALUE` | value, optional format spec; `Int` conversion; result `Str` |

### Operators

`UNARY` (`Int` = `UnaryOp`), `BINARY` (`Int` = `BinaryOp`),
`INPLACE_BINARY` (`Int` = `BinaryOp`, augmented assignment) and `COMPARE`
(`Int` = `CompareOp`). Comparisons and `TRUTH` produce `Bool`. `TRUTH` is the
explicit Python truthiness operation; `BRANCH` accepts `Bool` or `Dyn`.

### Calls, closures and classes

| Op | Fields |
|----|--------|
| `CALL` | `Args[0]` callee; `Call` arguments in evaluation order |
| `MAKE_FUNCTION` | `Func`, `Cells`, `Defaults`, `KwDefaults`, `Annotations` |
| `BUILD_CLASS` | `Func` (class body), `Cells`, `Name`, `Args` bases, `Call` keywords |
| `MAKE_TYPE_ALIAS` | `Func` (alias annotation body), `Cells`, `Name` |
| `STORE_ANNOTATION` | `Name`, value |

`CallArgKind` is positional, `*`, keyword or `**`. Positional arguments precede
keywords in the `Call` slice, matching CPython's AST/compiler evaluation order.
Defaults and keyword defaults are values evaluated in the defining scope before
`MAKE_FUNCTION`; decorators are applied afterwards in reverse order.
`Annotations` is parallel to `Params` plus one trailing return slot, with nil
entries for missing annotations. `KwDefaults` is parallel to keyword-only
parameters with nil entries for required parameters. Class decorators are
evaluated before bases and keywords, matching CPython.

`ClosureCell{Name, Slot}` supplies a cell or free slot from the creating frame.
The verifier requires the slot to be a cell/free slot of the parent unit.

### Iteration, suspension and exceptions

| Op | Fields |
|----|--------|
| `GET_ITER` | iterable; `Async` |
| `ITER_NEXT` | iterator; results `[value, done:Bool]`; `Async` |
| `UNPACK` | sequence; `Ints=[before, after, star]`; results |
| `YIELD` | optional value; result (sent value) |
| `YIELD_FROM` | iterable; result |
| `AWAIT` | awaitable; result |
| `IMPORT` | one `ImportSpec`; result |
| `IMPORT_STAR` | `Name` module, `Int` level |
| `RAISE` | exception, optional cause |
| `RERAISE` | optional caught exception (empty for the active-exception slot) |
| `CATCH` | result: caught exception |
| `PUSH_EXCEPT` | exception; records the handled exception |
| `POP_EXCEPT` | restores the previous handled exception |
| `MATCH_EXCEPTION` | exception, type value; blocks `[match, no-match]` |
| `SPLIT_EXCEPTION_GROUP` | exception, type value, `Int` wrap flag; results `[matched, rest]` |
| `MERGE_EXCEPTION_GROUP` | list of groups; result: merged group or `None` |
| `MATCH_PATTERN` | subject, `Pattern`; blocks `[success, failure]` |
| `WITH_ENTER` | context manager; results `[manager, exit, entered]`; `Async` |
| `WITH_EXIT` | manager, exit, exception-or-None; result `Bool`; `Async` |

`YIELD`/`YIELD_FROM` are legal only in generator units. `AWAIT` is legal only
in async units. Async iteration/with operations are legal only in async units.
Generator suspension is an IR-level protocol. P7.20 lowers basic `YIELD` to an
explicit resume-state machine; `YIELD_FROM`/`send`/`throw`/`close` remain
P7.21. `MATCH_PATTERN`, `WITH_ENTER`/`WITH_EXIT` and the exception ops are all
lowered by the native backend.

### Terminators

| Op | Successors |
|----|------------|
| `JUMP` | one block |
| `BRANCH` | condition; two blocks |
| `RETURN` | zero or one value |
| `RAISE` | exception, optional cause |
| `RERAISE` | optional caught exception |
| `MATCH_EXCEPTION` | match/no-match blocks |
| `MATCH_PATTERN` | success/failure blocks |
| `UNREACHABLE` | none |

A terminator must be the last instruction of its block.

## 5. Exception regions

`Function.Regions` owns `ExceptionRegion{ID, Handler}`. Every protected block
lists its active regions in `Block.ExceptionRegions`, innermost last. The
handler is reachable from every protected block. The verifier checks that the
handler and regions belong to the same function.

Try lowering emits:

1. protected body blocks with the region;
2. a handler block beginning with `CATCH`;
3. `PUSH_EXCEPT` for the handled-exception state;
4. one `MATCH_EXCEPTION` per typed `except` clause;
5. `RERAISE` for unmatched exceptions;
6. `POP_EXCEPT` on every handler exit path;
7. a shared `finally` block selected by a reason slot and an exception slot.

`except*` lowering catches the incoming group, emits one
`SPLIT_EXCEPTION_GROUP` per clause with its match type, runs each clause body on
its matched subgroup (pushing that subgroup), records clause exceptions, and
then `MERGE_EXCEPTION_GROUP`s the matched subgroups and the final rest before
re-raising the residual without adding a new implicit chain link. `return`,
`break` and `continue` directly inside an `except*` clause are rejected by
semantic analysis (`SEM039`), matching CPython's `SyntaxError`.

Normal and exceptional completions both route through the shared `finally`
block. `return`, `break` and `continue` execute active `finally` bodies and
`with` exits before transferring control; those cleanups are emitted at the
transfer site.

The native backend implements these regions with the cooperative channel from
[ADR-0012](decisions/0012-cooperative-error-channel.md): converted helpers set
a pending-exception slot, and the emitter branches to the innermost handler.
Index/key/attribute/call helpers are converted in P7.13a; arithmetic, unpack and
iteration remain P7.13b.

`with` lowering uses `WITH_ENTER` before the body, `WITH_EXIT` on normal and
exceptional paths, and an exception region for the body. Nested context-manager
suppression is represented by a suppression flag and all active exits are
invoked in reverse order; exact nested suppression ordering is refined by the
runtime/backend (see known limitations).

## 6. Patterns

`Pattern` is data, not an AST node. Lowering resolves value patterns, mapping
keys and class expressions to IR values and capture names to frame locations.
`MatchPattern` captures on success before a case guard runs.

- `value`: equality against a value.
- `singleton`: `None`, `True` or `False`.
- `sequence`/`or`: nested patterns.
- `mapping`: parallel keys/patterns plus optional rest capture.
- `class`: class value, positional patterns, keyword patterns.
- `star`: optional capture.
- `as`: optional subpattern plus optional capture.

## 7. Verifier invariants

`ir.Verify` rejects:

- nil program/module/function/block/slot/instruction/value pointers;
- duplicate function/block/slot/value identifiers;
- blocks belonging to another function;
- empty blocks, missing terminators, non-final terminators;
- operands without definitions, use before definition in a block, and
  definitions that do not dominate the use;
- CFG targets outside the function and malformed successor counts;
- opcode/field mismatches, invalid operators, wrong result counts/types;
- invalid literals, duplicate call/closure fields and undefined call/display
  operands;
- slot kind mismatches and non-assignable store types;
- closure cells that do not refer to a parent cell/free slot;
- function references outside the program or not parented correctly;
- generator/async opcodes in the wrong unit kind;
- malformed exception regions, handlers or pattern captures.

The verifier applies dominance to reachable blocks and includes exception
handler edges in the CFG. Unreachable blocks (for example code after a
terminator) are structurally validated but not dominance-checked.

The driver verifies every program produced by lowering. The optimizer must
re-verify after every pass (Phase 8).

## 8. Dumps

`ir.Sprint(program)` is the stable golden/debug format. It prints functions in
program order, slots, params, regions, then blocks and instructions using
stable IDs (`@f1`, `b2`, `s3`, `v4`). Map iteration is never used. The dump is
deterministic across runs and platforms.

## 9. Lowering

Lowering lives in `internal/compiler` and consumes the AST plus semantic info.

Ordering guarantees:

- expressions are lowered left to right;
- call positional/`*` arguments precede keyword/`**` arguments, matching
  CPython;
- boolean operators and chained comparisons branch and evaluate each operand
  once;
- conditional expressions evaluate only the selected branch;
- augmented-assignment targets are evaluated once (object/key before the RHS);
- annotated assignment evaluates the value and performs the store before the
  annotation expression, matching CPython;
- `for` evaluates the iterable once; `else` runs only on normal exhaustion;
- display keys precede values;
- decorators evaluate before defaults/annotations and apply in reverse.

The first iterable of a comprehension is evaluated in the enclosing scope and
`iter()` is called on it there, matching CPython's hidden `.0` argument: a
non-iterable therefore raises at creation time. The resulting iterator is passed
as the hidden parameter. Subsequent clauses run in the comprehension
unit. Assignment expressions inside comprehensions bind in the nearest
non-comprehension scope and are represented as free-cell stores.

## 10. Known limitations

- Literal values keep their source spelling in `Literal.Raw`; code generation
  decodes the raw spelling when no typed value is present. A dedicated IR
  constant-decoding pass remains future work.
- PEP 695 type parameter objects are not created by lowering; `Function.TypeParams`
  records names and the runtime support is deferred to Phase 7. Name references
  to type parameters lower as dynamic global lookups until then.
- `except*` uses `SPLIT_EXCEPTION_GROUP`/`MERGE_EXCEPTION_GROUP` with the
  runtime's group split/merge helpers; the residual re-raise uses the `try`
  statement span rather than a synthetic clause span.
- Nested context-manager suppression is approximated by invoking all active
  exits and OR-ing suppression; exact CPython ordering for partially
  suppressing nested managers is a runtime/backend follow-up.
- Literal constant folding and optimisation are Phase 8 concerns.

These limitations are explicit; lowering never silently drops an AST construct.
