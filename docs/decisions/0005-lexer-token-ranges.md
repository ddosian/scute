# ADR-0005: Lexer token ranges and CPython tokenize fidelity

- Status: Accepted
- Date: 2026-12-13
- Decision owners: Architect, Lexer/Parser Engineer, Testing/Quality Engineer
- Supersedes: —
- Superseded by: —

## Context

Phase 1 needs a tokenizer whose output can be compared honestly with CPython
3.12's `tokenize` module. Two requirements pull in different directions:

1. ADR-0002 makes `source.Range` byte offsets the single source of truth for
   token and AST positions. Ranges must describe real source text so parser,
   semantic analysis and diagnostics can slice the file without a second
   position table.
2. CPython's tokenizer reports a few virtual positions and has quirks that are
   not derivable from source offsets:
   - synthetic `NEWLINE`/`NL` at EOF have empty text but a one-column span;
   - `DEDENT`/`ENDMARKER` at EOF move to the next line when the file has no
     trailing newline;
   - `FSTRING_MIDDLE` collapses `{{`/`}}` to one brace in its text, then
     computes the end column from the shortened text, so the end drifts one
     column per collapsed pair;
   - the C tokenizer does not match brackets and does not validate literal
     values such as leading zeros.

Replicating virtual positions or shortened f-string ranges inside `source.Range`
would make ranges lie about the bytes they cover. Making the tokenizer permissive
exactly like `tokenize` would move clear lexical errors into later stages for no
semantic benefit.

## Decision

**Tokens carry true source ranges. CPython comparison normalises its documented
virtual-position quirks; Scute does not reproduce them in `source.Range`.**

- `FSTRING_MIDDLE.Range` covers the raw source bytes, including both braces of a
  collapsed pair. `Token.Text` is CPython-compatible: doubled braces collapse to
  one brace, escapes remain undecoded.
- Synthetic `NEWLINE`, `NL`, `DEDENT` and `ENDMARKER` tokens use zero-width
  ranges at the real EOF or line-start offset.
- The differential harness applies a documented mapping in
  `tests/conformance/lexer_differential_test.go`:
  - empty `NEWLINE`/`NL` end one column after their start;
  - EOF `DEDENT`/`ENDMARKER` without a trailing newline move to
    `(row+1, column 0)`;
  - `FSTRING_MIDDLE` end is derived from the collapsed text.
- The lexer is stricter than `tokenize` where Python's compiler is stricter:
  unmatched/mismatched brackets are reported once as `LEX008` and suppress
  cascaded bracket errors, and malformed numeric/escape sequences produce
  lexical diagnostics. Literal value checks that CPython performs after
  tokenizing (leading zeros, a number glued to a name) stay out of the lexer.
- NFKC normalisation of identifiers and decoding of string values are later
  stages. Tokens keep the raw spelling plus `StringInfo`; the parser/literal
  validator owns normalised names and values.

## Consequences

### Positive

- Every range can slice the source and feed diagnostics, IR debug info and
  future tooling without exceptions.
- The parser receives one token stream shape for ordinary and f-string code and
  does not need to know CPython quirks.
- Differential failures are meaningful: a mismatch is either a real bug or one
  of the three documented normalisations.
- Lexical errors surface early with stable codes and accurate spans.

### Negative

- A naive byte-for-byte comparison with `tokenize` output would fail on
  collapsed f-string braces and synthetic EOF tokens; the harness must carry
  the mapping. This is explicit and tested rather than hidden.
- Consumers that want CPython's virtual positions must compute them from token
  kind and text, not from `Range`.
- Being stricter than `tokenize` means Scute may stop on input CPython's
  tokenizer merely tokenizes; CPython's compiler rejects such input, so
  correctness is preserved.

### Follow-ups

- When string decoding lands, normalise CRLF/CR inside literal values to `\n`
  to match CPython's compiler, while token text stays raw.
- When identifier normalisation lands, store both raw spelling and NFKC value;
  keyword classification remains on the raw text.
- Re-run the differential corpus against CPython 3.13+ and add a per-version
  note if tokenizer behaviour changes.

## Alternatives considered

**Replicate CPython's virtual/shortened ranges in `source.Range`.** Makes the
token stream byte-identical to `tokenize`, but ranges stop covering the bytes
they claim, violates ADR-0002, and breaks every consumer that slices source or
maps diagnostics to bytes. Rejected.

**Normalise source before lexing (CRLF to LF, braces expanded/collapsed).**
Solves some position issues but destroys the direct offset mapping to the
original file and changes `Token.Text` for valid CRLF source. Rejected; the
lexer handles universal newlines directly.

**Mirror `tokenize` permissiveness exactly.** Rejected: it turns obviously
invalid literals and brackets into delayed parser errors, weakens diagnostics
and provides no benefit to the pipeline.

## Revisit triggers

1. A downstream consumer (LSP, formatter, traceback renderer) needs CPython's
   virtual token positions rather than source ranges.
2. CPython 3.13+ changes f-string token positions or synthetic token positions
   so that the documented mapping no longer describes the reference.
3. The parser demonstrably needs token text that preserves doubled braces or
   decoded escapes, making the current split between `Text` and `StringInfo`
   insufficient.

## References

- [ADR-0002](0002-source-spans-and-ast.md)
- [CPython 3.12 literal/f-string tokenization research](../research/cpython-lexer-literals.md)
- [CPython 3.12 line-structure research](../research/cpython-lexer-line-structure.md)
- [Compiler pipeline, lexer stage](../COMPILER_PIPELINE.md#3-stage-lexer)
