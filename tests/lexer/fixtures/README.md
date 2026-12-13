# Lexer corpus

These files are the corpus for the CPython differential tokenizer test in
`tests/conformance/lexer_differential_test.go`.

Rules for adding a file:

- It must be valid Python 3.12 and execute cleanly under CPython (exit 0, no
  stderr, no output). These files deliberately live outside `tests/fixtures`
  so the execution harness, which requires a golden `.out` beside every `.py`,
  never walks them.
- It must be interesting to tokenize: literals, layout, continuations,
  keywords, operators or Unicode. It should not print anything or depend on
  the current working directory, clock, randomness or network.
- CRLF sources are not committed; the differential test builds them in a
  temporary directory so Git's newline handling cannot rewrite them.

The corpus is compared token by token against `tokenize.generate_tokens` from
CPython 3.12, including kind, text and start/end positions.
