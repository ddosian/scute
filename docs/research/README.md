# Research notes

Background research that informed Scute's architecture. These documents are
inputs to decisions, not specifications: where they disagree with an accepted
ADR or with the code, the ADR and code win. They are kept for provenance and as
reading material for implementers.

| Document | Question it answers |
|----------|---------------------|
| [python-language-requirements.md](python-language-requirements.md) | What must Python 3.12 support mean, and which features are hardest? |
| [go-frontend-strategies.md](go-frontend-strategies.md) | How should the lexer, parser and AST be built in Go? |
| [backend-evaluation.md](backend-evaluation.md) | Which compilation target should Scute start with, and why? |
| [runtime-design.md](runtime-design.md) | How should the object model, memory and execution machinery work in Go? |
| [testing-strategy.md](testing-strategy.md) | How do we test a compiler against CPython without lying to ourselves? |
| [cpython-lexer-line-structure.md](cpython-lexer-line-structure.md) | How does CPython 3.12 tokenize lines, indentation, continuations and EOF? |
| [cpython-lexer-literals.md](cpython-lexer-literals.md) | How does CPython 3.12 tokenize numbers, strings, escapes, f-strings and comments? |
| [pygame-compat.md](pygame-compat.md) | What does `import pygame` require from Scute, and what staged subset is realistic over SDL2 FFI? |

Useful sources named in the reports:

- CPython's grammar (`Grammar/python.gram`), tokenizer and `Lib/test` suite —
  behaviour reference, not vendored.
- The Python Language Reference and PEPs 695 (type parameters), 701 (f-strings),
  634–654 (pattern matching, exception groups), 659 (except*), 3102
  (keyword-only arguments), 570 (positional-only parameters).
- Go's `go/ast` and `go/parser` as prior art for frontend shape (design
  inspiration only; no code reuse).

Research is not exempt from review: a claim that later turns out to be wrong
should be corrected in a new note or an ADR, not silently edited into history
when it is cited by a decision.
