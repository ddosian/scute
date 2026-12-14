# ADR-0011: Per-function binders for indirect calls

- Status: Accepted
- Date: 2026-12-14
- Decision owners: Architect, Code Generation Engineer
- Supersedes: —
- Superseded by: —

## Context

Direct calls know the callee at compile time and use the argument plan in
`call_binding.go` to build the callee's argv layout (positional, varargs,
keyword-only, kwargs). Indirect calls go through a runtime function value, so
the callee's parameter names, defaults and signature are not known at the call
site. P7.03 needs indirect calls with positional arguments, defaults, keywords,
keyword-only parameters, `*args` and `**kwargs`, with Python diagnostics.

A generic runtime binder would need signature metadata on every function object
and a name-scanning interpreter loop in LLVM IR. That is large, slow, and dupli-
cates logic the emitter already generates per function.

## Decision

Generate one **binder** per IR function:

```
i64 @scute_bind_N(i32 argc, ptr argv, i64 kwdict, i64 closure)
```

The function object's `code pointer` points at the binder. `scute_call_value`
checks the boxed kind and calls the binder with the call's positional argv and a
keyword dictionary (tagged string keys). The binder is generated with the
callee's compile-time signature:

1. Bind each positional parameter with `scute_bind_pos`: keyword value, else
   positional argv, else default, else a missing sentinel.
2. Bind each keyword-only parameter with `scute_bind_kwonly`.
3. Collect extra positionals for `*args`.
4. Pass leftover keywords as `**kwargs` or raise an unexpected-keyword error.
5. Build the same fixed argv layout `bindParameters` already expects and call
   the raw body with the closure object.

At the call site, `*args` is materialised into a list and copied into a
runtime-sized argv; `**mapping` is merged into the keyword dict with duplicate,
non-string-key and non-mapping checks.

Direct calls keep the existing compile-time path and never invoke a binder. The
function object still stores arity, required count, defaults and cells for
closure bookkeeping.

## Alternatives considered

- **Generic runtime binder with signature metadata on the object.** One
  implementation, but every call pays for name scanning and the object grows
  substantially. Rejected.
- **Move all binding, including direct calls, into the callee.** Simpler
  uniformity but would regress direct-call diagnostics and generated code, and
  make defaults dependent on globals at call time. Rejected for now.
- **Reject indirect keywords.** Leaves a major Python idiom (decorators,
  callbacks) unusable. Rejected.

## Consequences

Positive:

- Indirect calls support the full Python argument grammar.
- Names and defaults are compile-time constants; no signature metadata on the
  function object.
- Direct calls are unchanged, so existing fixtures and diagnostics stay stable.

Negative:

- Generated IR grows by one binder per function, and stack arrays are sized at
  run time for starred arguments.
- The binder and `bindParameters` must stay in agreement about the argv layout;
  changing either requires updating both and the verifier-style tests.
- Keyword binding uses the linear dict lookup, so large keyword sets are O(n²);
  acceptable until hashing lands.

## Conditions that justify revisiting

1. Binder code size or compile time becomes a measured problem.
2. A shared runtime binder with metadata becomes cheaper than per-function code.
3. Direct and indirect binding diverge in observable behaviour.
