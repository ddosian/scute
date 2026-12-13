# CPython 3.12 tokenizer: line structure, indentation and lexical edge cases

**Status:** research note for the Scute lexer. It records observed CPython
behaviour; it is not a language specification and not an architectural
decision. Where this note and a future ADR disagree, the ADR wins.

**Reference interpreter:** CPython 3.12.16 at
`/Users/ddos/.local/bin/python3.12` (the version Scute targets).
**Comparison interpreters:** CPython 3.13.18, 3.14.9 and 3.15.2.
**Method:** every claim below was produced by running small scripts with
`tokenize.generate_tokens`, `tokenize.tokenize` (bytes), `tokenize.open`,
`compile()`, `ast.parse` and `unicodedata.normalize`, on the exact source
strings shown. Sources are printed as Python `repr()` strings. Only the
`tokenize`/`compile` behaviour is claimed; I did not read
`Parser/tokenizer.c`.

**How `tokenize` is built in 3.12 (relevant to the error messages):**
`tokenize.generate_tokens` and `tokenize.tokenize` delegate to the C tokenizer
through `_tokenize.TokenizerIter` (`Lib/tokenize.py`, 3.12.16). The wrapper
`_transform_msg()` rewrites `unterminated triple-quoted string literal ...`
into `EOF in multi-line string`, which is why `tokenize` and `compile()`
report different text for the same input. `tokenize`'s position semantics also
inherit two different conventions (see Notation).

## Notation and position conventions

Token tuples are written exactly as `tokenize` reports them:

```text
(TYPE, 'text', (srow, scol), (erow, ecol))
```

* `srow`/`erow` are **1-based** line numbers; `scol`/`ecol` are **0-based**
  columns **in Unicode code points from the start of the physical line**.
  Tabs are **not** expanded in reported columns; a tab occupies one column.
  Example: `x\t= 1\n` gives `(OP, '=', (1, 2), (1, 3))`.
* Exception positions (`SyntaxError.lineno`/`.offset`,
  `TokenError.args[1]`, `IndentationError.args[1]`) are **1-based**.
  `SyntaxError.offset` is a 1-based code-point column, not a byte offset.
* AST `col_offset`/`end_col_offset` are **UTF-8 byte offsets** into the source
  text, computed on the raw (un-normalised) identifier spelling. For
  `ﬁ = 1`, `Name(id='fi')` has `col_offset=0, end_col_offset=3` (3 UTF-8
  bytes) even though the normalised name is two characters long.
* `TokenError` args are a 2-tuple `(message, (lineno, offset))`. For
  `'x = (1,\n'` the position is `(1, 0)`; a `0` cannot be a valid 1-based
  column, so treat it as "no useful column".
* `IndentationError`/`TabError` args follow `SyntaxError`:
  `(message, (filename, lineno, offset, text, end_lineno, end_offset))`;
  in 3.12 the last two elements are `None`.

`compile()` messages in this note use filename `<s>`; `tokenize` uses
`<string>`. `e.text` from `compile()` usually includes the trailing newline;
`tokenize`'s error `text` element does not.

## 0. Model summary

The tokenizer is a *line-structure* lexer. It does not validate the grammar
and does not match brackets; the parser does. For line purposes it behaves as
if it keeps:

* whether it is at the beginning of a physical line (`atbol`);
* the current bracket depth (for choosing NL inside brackets; a stray closing
  bracket does not make the line end with NL);
* a stack of indentation levels, plus a second "alternate" indentation stack
  (see §3);
* whether a logical line has already started (needed to choose NEWLINE vs NL);
* whether the previous physical line ended in a backslash (explicit
  continuation).

Observed consequences:

| Situation | Emitted |
|---|---|
| code, then a newline at depth 0 with a logical line in progress | `NEWLINE` |
| blank line at depth 0, no logical line in progress | `NL` |
| comment-only line at depth 0 | `COMMENT`, then `NL` |
| inline comment | `COMMENT`, then `NEWLINE`/`NL` decided by the line |
| any physical newline at depth > 0 | `NL` |
| newline while an explicit continuation is pending, even on a blank line | `NEWLINE` |
| comment-only line while an explicit continuation is pending | `COMMENT`, then `NEWLINE` |
| indentation increase at depth 0 | one `INDENT` |
| indentation decrease at depth 0 | one `DEDENT` per popped level |
| end of file with a logical line in progress | `NEWLINE` with empty text |
| end of file on a blank/comment line | `NL` with empty text |
| end of file | `ENDMARKER` |

`NEWLINE` and `NL` are the only two newline token types. A backslash-newline
produces **no** token at all (§4). `INDENT`/`DEDENT` text is always `''` for
DEDENT and the exact whitespace prefix for INDENT.

## 1. NEWLINE, NL and COMMENT

### 1.1 Statements with and without a trailing newline

Source `x = 1\n`:

```text
(NAME, 'x', (1, 0), (1, 1))
(OP, '=', (1, 2), (1, 3))
(NUMBER, '1', (1, 4), (1, 5))
(NEWLINE, '\n', (1, 5), (1, 6))
(ENDMARKER, '', (2, 0), (2, 0))
```

Source `x = 1` (no final newline) — the NEWLINE is **synthetic**: empty text,
start at end of line, end one column later:

```text
(NAME, 'x', (1, 0), (1, 1))
(OP, '=', (1, 2), (1, 3))
(NUMBER, '1', (1, 4), (1, 5))
(NEWLINE, '', (1, 5), (1, 6))
(ENDMARKER, '', (2, 0), (2, 0))
```

The NEWLINE token starts at the position of the line terminator, not at the
end of the last token:

* `x = 1   \n` → `(NEWLINE, '\n', (1, 8), (1, 9))` (three trailing spaces).
* `x = 1\t\t` (EOF) → `(NEWLINE, '', (1, 7), (1, 8))`.
* `x = 1  # c\n` → `(COMMENT, '# c', (1, 7), (1, 10))` then
  `(NEWLINE, '\n', (1, 10), (1, 11))`.

### 1.2 Blank and whitespace-only lines

* `\n` → `(NL, '\n', (1, 0), (1, 1))`, `ENDMARKER` at `(2, 0)`.
* `\n\n` → two NL tokens at `(1, 0)` and `(2, 0)`.
* `   \n` → `(NL, '\n', (1, 3), (1, 4))` — the NL starts at the newline, after
  the whitespace.
* `   ` (EOF) → `(NL, '', (1, 3), (1, 4))`.
* `\t\n` → `(NL, '\n', (1, 1), (1, 2))`.
* `\f\n` → `(NL, '\n', (1, 1), (1, 2))`. A line of form feeds is a blank line.
* `\f   \n` → `(NL, '\n', (1, 4), (1, 5))`.

Whitespace-only lines never affect indentation (§2.6).

### 1.3 Comment-only lines, inline comments, comments at EOF

* `# c\n`:

  ```text
  (COMMENT, '# c', (1, 0), (1, 3))
  (NL, '\n', (1, 3), (1, 4))
  ```

* `# c` (EOF):

  ```text
  (COMMENT, '# c', (1, 0), (1, 3))
  (NL, '', (1, 3), (1, 4))
  ```

* `x = 1  # c\n`: `COMMENT` at `(1, 7)`, then `NEWLINE` at `(1, 10)`.
* `x = 1  # c` (EOF): `COMMENT` at `(1, 7)-(1, 10)`, then
  `(NEWLINE, '', (1, 10), (1, 11))`.
* `x = 1\n# c\n`: statement NEWLINE at `(1, 5)`, then
  `(COMMENT, '# c', (2, 0), (2, 3))`, `(NL, '\n', (2, 3), (2, 4))`.

A COMMENT token runs from `#` to the line terminator (exclusive), and
includes trailing spaces and form feeds:

* `x = 1  # c   \n` → `(COMMENT, '# c   ', (1, 7), (1, 13))`.
* `x = 1  # c\fx = 2\n` → `(COMMENT, '# c\fx = 2', (1, 7), (1, 16))`; the form
  feed and following text stay inside the comment.
* `x = 1  # c\r\n` → `(COMMENT, '# c', (1, 7), (1, 10))` then
  `(NEWLINE, '\r\n', (1, 10), (1, 12))`; `\r` is not part of the comment.
* `#` alone is a valid one-character COMMENT.

### 1.4 Form feed outside comments

Form feed is whitespace between tokens, but it is a character for column
purposes (columns are not tab-expanded):

* `x = 1\f\n` → `(NEWLINE, '\n', (1, 6), (1, 7))` (the `\f` is at column 5,
  the newline at 6).
* `x\f= 1\n` → `(OP, '=', (1, 2), (1, 3))`.
* `x = 1\f# c\n` → `(COMMENT, '# c', (1, 6), (1, 9))`.

## 2. INDENT and DEDENT

### 2.1 The simple case

Source `if x:\n    pass\n`:

```text
(NAME, 'if', (1, 0), (1, 2))
(NAME, 'x', (1, 3), (1, 4))
(OP, ':', (1, 4), (1, 5))
(NEWLINE, '\n', (1, 5), (1, 6))
(INDENT, '    ', (2, 0), (2, 4))
(NAME, 'pass', (2, 4), (2, 8))
(NEWLINE, '\n', (2, 8), (2, 9))
(DEDENT, '', (3, 0), (3, 0))
(ENDMARKER, '', (3, 0), (3, 0))
```

* `INDENT` starts at column 0 and ends after the whitespace prefix; its text
  is the exact prefix (spaces, tabs, form feeds; no normalisation).
* `DEDENT` text is always `''`; its start equals its end, always at column 0.
* The DEDENT is emitted before the first token of the dedented line, and at
  EOF after the last NEWLINE/NL.

### 2.2 Multiple DEDENTs

`if x:\n    if y:\n        pass\nz = 1\n` ends the body with:

```text
(NAME, 'pass', (3, 8), (3, 12))
(NEWLINE, '\n', (3, 12), (3, 13))
(DEDENT, '', (4, 0), (4, 0))
(DEDENT, '', (4, 0), (4, 0))
(NAME, 'z', (4, 0), (4, 1))
```

One DEDENT per popped level, all at the same `(row, 0)` position and adjacent.

### 2.3 Dedent to a non-matching level

Source `if x:\n    pass\n  pass\n`: `tokenize` emits the tokens through
`(NEWLINE, '\n', (2, 8), (2, 9))`, then raises **before emitting any DEDENT**:

```text
IndentationError('unindent does not match any outer indentation level',
                 ('<string>', 3, 7, '  pass', None, None))
lineno=3, offset=7, text='  pass'
```

`compile()` reports:

```text
IndentationError(msg='unindent does not match any outer indentation level',
                 lineno=3, offset=7, end_lineno=3, end_offset=-1,
                 text='  pass\n')
```

`offset` is `len(line) + 1` (1-based, i.e. one past the last character) for
this error in both `tokenize` and `compile()`. Verified with shorter and
longer lines (`'  else:'` → offset 8).

### 2.4 Unexpected indent

`  x = 1\n` is accepted by the tokenizer and rejected by the parser:

```text
(INDENT, '  ', (1, 0), (1, 2))
(NAME, 'x', (1, 2), (1, 3))
(OP, '=', (1, 4), (1, 5))
(NUMBER, '1', (1, 6), (1, 7))
(NEWLINE, '\n', (1, 7), (1, 8))
(DEDENT, '', (2, 0), (2, 0))
(ENDMARKER, '', (2, 0), (2, 0))
```

```text
IndentationError(msg='unexpected indent', lineno=1, offset=2,
                 end_lineno=1, end_offset=-1, text='  x = 1\n')
```

`compile()`'s `offset` for `unexpected indent` is the number of characters in
the indentation prefix (1-based column of its last character): 2 spaces →
2, 4 spaces → 4, `'\f    '` → 5. The tokenizer itself does not complain; a
second block level without a preceding colon produces a second INDENT and is
rejected by the parser with `unexpected indent` too.

### 2.5 EOF dedenting

`if x:\n    pass` (no final newline):

```text
(NEWLINE, '', (2, 8), (2, 9))
(DEDENT, '', (3, 0), (3, 0))
(ENDMARKER, '', (3, 0), (3, 0))
```

`if x:\n    if y:\n        pass`:

```text
(NEWLINE, '', (3, 12), (3, 13))
(DEDENT, '', (4, 0), (4, 0))
(DEDENT, '', (4, 0), (4, 0))
(ENDMARKER, '', (4, 0), (4, 0))
```

The row of an EOF DEDENT is one past the last physical line because the
synthetic NEWLINE advances the line counter. `if x:\n    pass\n` (with final
newline) also gets DEDENT at `(3, 0)`.

### 2.6 Blank and comment lines do not affect indentation

`if x:\n    pass\n\n# comment\n    pass\n`:

```text
(NEWLINE, '\n', (2, 8), (2, 9))
(NL, '\n', (3, 0), (3, 1))
(COMMENT, '# comment', (4, 0), (4, 9))
(NL, '\n', (4, 9), (4, 10))
(NAME, 'pass', (5, 4), (5, 8))
```

No INDENT/DEDENT is emitted for the blank or comment line, even though the
comment is at column 0 and the block level is 4. A whitespace-only line with
any amount of indentation is also ignored:

* `if x:\n    pass\n        \n` → `(NL, '\n', (3, 8), (3, 9))`, then DEDENT at
  `(4, 0)`.
* `if x:\n    pass\n   \n` → `(NL, '\n', (3, 3), (3, 4))`, then DEDENT at
  `(4, 0)`.

Comment-only line at EOF after a block: `COMMENT` + `NL` + DEDENT.

### 2.7 One-line suites

`if x: pass\n` produces no INDENT or DEDENT:

```text
(NAME, 'if', (1, 0), (1, 2))
(NAME, 'x', (1, 3), (1, 4))
(OP, ':', (1, 4), (1, 5))
(NAME, 'pass', (1, 6), (1, 10))
(NEWLINE, '\n', (1, 10), (1, 11))
(ENDMARKER, '', (2, 0), (2, 0))
```

`if x: pass\nelse: pass\n` likewise has no INDENT/DEDENT at all.

### 2.8 Limits and indentation inside brackets

* At most **99** nested `INDENT`s are accepted. Attempting a 100th (100-deep
  input) raises `IndentationError('too many levels of indentation', ...)` at
  line 101; `compile()` reports `lineno=101, offset=1, end_offset=0`.
* No INDENT/DEDENT is emitted while bracket depth > 0. For
  `if x:\n    y = (1,\n2)\n` the line starting at column 0 is inside brackets:
  it produces `NL`, and the single DEDENT appears after the closing line's
  NEWLINE, at `(4, 0)`.

### 2.9 Inferred algorithm

```text
stack    = [0]   # indentation columns, tabstop 8
altstack = [0]   # indentation columns, tabstop 1 (FF resets both to 0)

col, altcol = measure(indent_prefix)   # FF resets col and altcol to 0
if col == stack[-1]:
    if altcol != altstack[-1]: TabError
elif col > stack[-1]:
    if altcol <= altstack[-1]: TabError     # strictly greater is required
    push(col, altcol); emit INDENT(prefix)
else:
    while col < stack[-1]: pop, remember a DEDENT
    if col != stack[-1]: IndentationError("unindent does not match ...")
    if altcol != altstack[-1]: TabError
    emit the remembered DEDENTs
```

This is inferred from behaviour (it matches every observed case); I did not
read the C implementation.

## 3. Tabs, spaces and form feed

### 3.1 Two measurements

Indentation is measured twice:

* `col`: tab stops every **8** columns;
* `altcol`: one column per character (a tab advances one), with form feed
  resetting both counters to 0.

Token *positions* use neither: columns are raw code-point counts. A tab
before a token adds exactly one to the reported column:

* `x\t= 1\n` → `(OP, '=', (1, 2), (1, 3))`.
* `xx\t\t= 1\n` → `(OP, '=', (1, 4), (1, 5))`.
* `if x:\n\tpass\n` → `(INDENT, '\t', (2, 0), (2, 1))`,
  `(NAME, 'pass', (2, 1), (2, 5))`.

### 3.2 TabError conditions (3.12 is strict)

Python 3.12's porting notes say: "Mixing tabs and spaces as indentation in
the same file is not supported anymore and will raise a `TabError`." The
observed rule is the pseudo-code in §2.9. Examples:

* Tab then 8 spaces (same `col`, different `altcol`):

  ```text
  if x:\n\tpass\n        pass\n
  IndentationError/TabError at line 3:
  TabError('inconsistent use of tabs and spaces in indentation',
           ('<string>', 3, 13, '        pass', None, None))
  ```

* 2 spaces, then a tab (`col` 2→8, `altcol` 2→1): TabError (line 3).
* 2 spaces, then space+tab (`col` 2→8, `altcol` 2→2): TabError.
* 4 spaces, then 8 spaces (`col` 4→8, `altcol` 4→8): accepted, second INDENT.
* one tab, then two tabs (`col` 8→16, `altcol` 1→2): accepted, second INDENT.
* `' \t'` (col 8, alt 2) then `'\t '` (col 9, alt 2): TabError because the
  increase requires `altcol >` the previous altcol.
* `' \t'` (col 8, alt 2) then `' \t '` (col 9, alt 3): accepted by the
  tokenizer (parser then says `unexpected indent`).
* dedent to a level whose `col` matches but `altcol` does not: TabError
  (e.g. stack levels `(8,1)` and `(16,2)`, then a line with `col=8, alt=2`).

### 3.3 Positions and messages for TabError

`tokenize` raises `TabError` (a subclass of `IndentationError`, itself a
subclass of `SyntaxError`) with offset `len(line) + 1`:

```text
TabError('inconsistent use of tabs and spaces in indentation',
         ('<string>', 3, 13, '        pass', None, None))
lineno=3, offset=13, text='        pass'
```

`compile()` reports the same message but with `offset=1, end_offset=0`:

```text
TabError(msg='inconsistent use of tabs and spaces in indentation',
         lineno=3, offset=1, end_lineno=3, end_offset=0)
```

The type of the exception from `compile()` is `TabError`, not plain
`SyntaxError`. `IndentationError` is raised for unindent mismatch and
"too many levels of indentation"; `TabError` only for tab/space mixing.

### 3.4 Form feed resets indentation

Form feed inside the indentation prefix resets both counters to 0:

* `if x:\n    pass\n\f    pass\n` — the second line is measured as
  `col=4, altcol=4`, equal to the block's 4, so **no INDENT** is emitted and
  `pass` starts at raw column 5:

  ```text
  (INDENT, '    ', (2, 0), (2, 4))
  ...
  (NAME, 'pass', (3, 5), (3, 9))
  ```

* `if x:\n\x0c    pass\n` — `(INDENT, '\f    ', (2, 0), (2, 5))`, `pass` at
  column 5.
* `if x:\n\tpass\n\x0c        pass\n` — TabError: the `\f` reset makes the
  second line `col=8, altcol=8`, while the block level is `(8, 1)`.
* `if x:\n\x0c\tpass\n        pass\n` — first level `(8, 1)` (FF+tab),
  second `(8, 8)`: TabError.
* `if x:\n\f\f    pass\n` — INDENT text `'\f\f    '` (six raw characters)
  measures as indentation level 4 because each form feed resets the columns.

## 4. Explicit backslash continuation

A backslash immediately followed by a newline (LF or CRLF) is removed from
the token stream. No token is emitted for it, and no INDENT/DEDENT is
computed for the continued physical line. The logical line's NEWLINE is
emitted at the end of the **last** physical line.

### 4.1 Valid forms

`x = 1 + \\\n    2\n`:

```text
(NAME, 'x', (1, 0), (1, 1))
(OP, '=', (1, 2), (1, 3))
(NUMBER, '1', (1, 4), (1, 5))
(OP, '+', (1, 6), (1, 7))
(NUMBER, '2', (2, 4), (2, 5))
(NEWLINE, '\n', (2, 5), (2, 6))
```

With no final newline, the last NEWLINE is synthetic `''` at `(2, 5)-(2, 6)`.
Chained continuations work and the NEWLINE is at the final line.
`x = 1 \\\r\n+ 2\r\n` works and reports `(NEWLINE, '\r\n', (2, 3), (2, 5))`.
A continuation before a block's colon is fine:
`if x \\\n:\n    pass\n` puts `:` at `(2, 0)` and the NEWLINE at `(2, 1)`.

A physical line that consists only of a backslash (and its newline) is skipped
entirely, including its whitespace prefix. If such a line is the first line of
a block, the indentation is taken from the next physical line that contains a
token:

```text
if x:\n        \\\n    pass\n
  ...
  (INDENT, '    ', (3, 0), (3, 4))     # four spaces from line 3, not eight from line 2
  (NAME, 'pass', (3, 4), (3, 8))
```

A backslash-only line between statements does not produce a DEDENT or INDENT
either, regardless of its own column:
`if x:\n    pass\n\\\n    y = 1\n` keeps `y` inside the block (no DEDENT at
line 3).

### 4.2 What is rejected

A backslash must be the last character of the physical line (apart from the
newline). Anything else raises:

```text
x = 1 + \\ \n     -> TokenError('unexpected character after line continuation character', (1, 11))
x = 1 + \\\t\n    -> TokenError('unexpected character after line continuation character', (1, 11))
x = 1 + \\# c\n   -> TokenError('unexpected character after line continuation character', (1, 13))
x = 1 + \\\\\n    -> TokenError('unexpected character after line continuation character', (1, 11))
```

In each case the tokenizer has consumed the whole physical line before
raising, so the `TokenError` position is the **1-based column of the line
terminator** (`len(line)+1`). `compile()` reports the same message but points
at the offending character itself (1-based column of the character after the
backslash): `offset=10` for all four sources above:

```text
SyntaxError(msg='unexpected character after line continuation character',
            lineno=1, offset=10, end_lineno=1, end_offset=0)
```

Backslash at EOF (`x = 1 + \\`), and backslash-newline followed immediately
by EOF (`x = 1 + \\\n`), raise:

```text
TokenError('unexpected EOF in multi-line statement', (1, 10))
SyntaxError(msg='unexpected EOF while parsing', lineno=1, offset=10,
            end_lineno=1, end_offset=-1, text='x = 1 + \\\n')
```

The position is the line of the backslash, one past its end.

### 4.3 "Comment after backslash"

The premise that a comment after a backslash is an error is **not** what
CPython does:

* `x = 1 \\\n# comment\n` is **valid**. The backslash-newline is removed and
  the logical line becomes `x = 1 # comment`; tokens are
  `NAME OP NUMBER COMMENT NEWLINE` with the COMMENT at `(2, 0)` and NEWLINE
  at `(2, 9)`. `compile()` accepts it.
* `x = 1 + \\\n# c\n` is a syntax error, but for the ordinary reason
  (`x = 1 +` has no right operand), not because of the comment.
* A comment on the *same* physical line after a backslash
  (`x = 1 + \\# c`) is the "unexpected character after line continuation"
  error above.
* A backslash inside a comment (`# c \\\nprint(1)`) is just comment text:
  `(COMMENT, '# c \\', (1, 0), (1, 5))`, then NL, then the next statement.

### 4.4 A blank or whitespace-only line ends a continued logical line

When a continuation is pending, the next physical line terminates the
logical line if it is blank, whitespace-only, or comment-only, and the
terminating token is **NEWLINE**, not NL:

* `x = 1 \\\n\n` →

  ```text
  (NUMBER, '1', (1, 4), (1, 5))
  (NEWLINE, '\n', (2, 0), (2, 1))
  ```

* `x = 1 \\\n   \n` → `(NEWLINE, '\n', (2, 3), (2, 4))`.
* `x = 1 \\\n   ` (EOF) → `(NEWLINE, '', (2, 3), (2, 4))`; `compile()` accepts.
* `x = 1 \\\n\t` (EOF) → `(NEWLINE, '', (2, 1), (2, 2))`.
* `x = 1 \\\n# c` (EOF) → `(COMMENT, '# c', (2, 0), (2, 3))` then
  `(NEWLINE, '', (2, 3), (2, 4))`.
* `x = 1 \\\n# c\n# d\n` → first comment gets NEWLINE, second gets NL.
* `x = 1 \\\n\\\n\n` → the blank line at row 3 gets NEWLINE at `(3, 0)`.

`x = 1 \\\n` with nothing at all after the backslash-newline is the EOF error
of §4.2.

### 4.5 Backslash and lone CR

`x = 1 + \\\r2\r`:

* `tokenize.generate_tokens` with a `\n`-splitting readline raises
  `TokenError('unexpected character after line continuation character', (1, 13))`
  because a lone `\r` is not accepted after the backslash.
* `compile()` **accepts** it (`x == 3`), because it normalises `\r` to `\n`
  before tokenising.
* If the readline is a universal-newline reader that splits at `\r` too, the
  same tokenizer accepts it and reports `(NEWLINE, '\r', (2, 1), (2, 3))`.

This is a `tokenize`-API artefact, not a compiler rule (§6).

## 5. Implicit continuation inside `()`, `[]`, `{}`

### 5.1 NL inside brackets

`x = (1,\n     2)\n`:

```text
(NAME, 'x', (1, 0), (1, 1))
(OP, '=', (1, 2), (1, 3))
(OP, '(', (1, 4), (1, 5))
(NUMBER, '1', (1, 5), (1, 6))
(OP, ',', (1, 6), (1, 7))
(NL, '\n', (1, 7), (1, 8))
(NUMBER, '2', (2, 5), (2, 6))
(OP, ')', (2, 6), (2, 7))
(NEWLINE, '\n', (2, 7), (2, 8))
(ENDMARKER, '', (3, 0), (3, 0))
```

* Every physical newline inside the brackets is `NL`, including blank lines:
  `x = (\n\n  1\n)\n` has `(NL, '\n', (1, 5), (1, 6))`,
  `(NL, '\n', (2, 0), (2, 1))`, `(NL, '\n', (3, 3), (3, 4))` then the
  closing line's `NEWLINE` at `(4, 1)`.
* Comments inside brackets are followed by `NL`
  (`x = (1,  # c\n     2)\n` → COMMENT at `(1, 9)` then NL at `(1, 12)`).
* A comment-only line inside brackets emits COMMENT + NL.
* The bracket type does not matter: `[]` and `{}` behave identically.
* Nested brackets just increase the depth; NL is emitted at every depth > 0.
* After the closing bracket returns the depth to 0, the newline at the end of
  that physical line is `NEWLINE`. If the closing bracket is followed by a
  blank or comment-only line, that next line is NL/COMMENT+NL as usual.
* A closing bracket does not itself end the logical line. If an outer bracket
  is still open, the newline after the closer is `NL`:
  `x = ([1,\n2],\n3)\n` emits `(NL, '\n', (2, 3), (2, 4))` after `]`, then
  `(NEWLINE, '\n', (3, 2), (3, 3))` after the final `)`.
* Indentation inside brackets is ignored for INDENT/DEDENT (§2.8).

### 5.2 The tokenizer does not match brackets

Mismatched and stray closing brackets are emitted as ordinary OP tokens; a
stray closer does not stop the line from ending with `NEWLINE`:

```text
x = (1]\n  -> OP '(' ... OP ']' ... NEWLINE '\n'
x = 1)\n   -> OP ')' ... NEWLINE '\n'
x = ]\n    -> OP ']' ... NEWLINE '\n'
```

`compile()` reports these (positions are 1-based columns):

```text
x = (1]  -> SyntaxError("closing parenthesis ']' does not match opening parenthesis '('",
                        lineno=1, offset=7, end_offset=7)
x = 1)   -> SyntaxError("unmatched ')'", lineno=1, offset=6, end_offset=6)
x = ]    -> SyntaxError("unmatched ']'", lineno=1, offset=5, end_offset=5)
```

An **unclosed** bracket is a tokenizer-level EOF error:

```text
x = (1,\n
  TokenError('unexpected EOF in multi-line statement', (1, 0))
  SyntaxError(msg="'(' was never closed", lineno=1, offset=5,
              end_lineno=1, end_offset=0, text='x = (1,\n')

x = (1,\n2\n
  TokenError('unexpected EOF in multi-line statement', (2, 0))
  SyntaxError(msg="'(' was never closed", lineno=1, offset=5,
              end_lineno=1, end_offset=0, text='x = (1,')

x = (1,\n2,\n3\n
  TokenError('unexpected EOF in multi-line statement', (3, 0))
```

For the unclosed-bracket case the `TokenError` row is the last physical line
that produced a token or newline, column 0. `compile()` points at the opening
bracket. Note that `compile()`'s `end_offset=0` here, not `-1`.

## 6. CRLF and lone CR

### 6.1 CRLF

`tokenize` treats `\r\n` as one terminator and includes both characters in
the newline token's text and span:

```text
x = 1\r\n
(NAME, 'x', (1, 0), (1, 1))
(OP, '=', (1, 2), (1, 3))
(NUMBER, '1', (1, 4), (1, 5))
(NEWLINE, '\r\n', (1, 5), (1, 7))
(ENDMARKER, '', (2, 0), (2, 0))
```

* Blank CRLF line: `(NL, '\r\n', (1, 0), (1, 2))`.
* Spaces then CRLF: `   \r\n` → `(NL, '\r\n', (1, 3), (1, 5))`.
* Mixed endings are fine: `x = 1\r\ny = 2\n` gives a `'\r\n'` NEWLINE then a
  `'\n'` NEWLINE.
* Comment before CRLF: the `\r` is not part of the COMMENT (§1.3).

### 6.2 Lone CR: `tokenize` only understands it at a chunk boundary

`tokenize` does not normalise newlines itself; it tokenizes the strings
returned by `readline` as physical lines. A lone `\r` is therefore handled
only when it is the last character of the chunk:

```text
x = 1\r
(NEWLINE, '\r', (1, 5), (1, 7))     # note: span is 2 columns wide
(ENDMARKER, '', (2, 0), (2, 0))

   \r
(NL, '', (1, 3), (1, 5))            # empty text, span 2 columns
```

Inside a chunk, a lone `\r` is not a line break and is not even a recognised
character. `x = 1\ry = 2\r` (a single `io.StringIO` "line") tokenizes as:

```text
(NAME, 'x', (1, 0), (1, 1))
(OP, '=', (1, 2), (1, 3))
(NUMBER, '1', (1, 4), (1, 5))
(OP, '\ry', (1, 5), (1, 7))          # CR + following character, type OP
(OP, '=', (1, 8), (1, 9))
(NUMBER, '2', (1, 10), (1, 11))
(NEWLINE, '\r', (1, 11), (1, 13))
(ENDMARKER, '', (2, 0), (2, 0))
```

`\r\r` in the middle raises
`TokenError('invalid non-printable character U+000D', (1, 7))`.
`tokenize.tokenize(bytes)` behaves the same way for this input: it does not
normalise lone CR either.

If the readline splits on `\r` as well (as a text-mode file with universal
newlines does), the same sources tokenize correctly, with
`(NEWLINE, '\r', ...)` spanning two columns.

### 6.3 `compile()` and `tokenize.open()` do normalise

`compile()` accepts CRLF and lone CR as line endings and behaves as if it
normalised them to LF: line numbers, error text and triple-quoted literal
values all see `\n`:

* `compile("x = 1\ry = 2\r")` succeeds.
* `compile("x = 1\r y = 2\n")` reports `unexpected indent` at line 2
  (`e.text == ' y = 2\n'`), i.e. the CR split the lines.
* Error text and line numbers after a lone CR use the normalised text
  (`'x = 1\ry = $\r'` → `lineno=2, offset=5, text='y = $\n'`).
* Triple-quoted literal values are normalised: `exec("x = '''a\rb'''")`
  gives `x == 'a\nb'`; `b'''a\r\nb'''` gives `b'a\nb'`.
* A raw CR inside a single-quoted literal is a line break and therefore
  produces `unterminated string literal`.
* A backslash followed by a lone CR acts as a line continuation under
  `compile()` (`'a\\\rb'` evaluates to `'ab'`).

`tokenize.open(path)` opens with universal newlines and the detected
encoding, so a file containing CRLF or lone CR is normalised before
`generate_tokens` sees it:

```text
file bytes b'x = 1\r\ny = 2\r\n'
tokenize.open(...).read() == 'x = 1\ny = 2\n'
tokens: NEWLINE '\n' (1,5)-(1,6), NEWLINE '\n' (2,5)-(2,6)
```

**Consequence for Scute:** at the time of writing, `internal/source` strips a
UTF-8 BOM, indexes lines with universal newlines (LF, CRLF and lone CR), and
leaves the text bytes themselves unmodified (its `Validate` line counter still
advances only on LF). A lexer that reads `File.Text()` therefore still sees
`\r` bytes in a CRLF/CR file, so CRLF and CR must be treated as line
terminators while lexing; `internal/lexer` does this directly rather than
normalising the buffer. Normalising at load time (losing direct byte-for-byte
offsets into the original file) versus keeping offsets and handling CRLF/CR in
the lexer is a design decision this note does not settle by itself.

## 7. EOF behaviour

### 7.1 Empty file and blank files

* `''` → only `(ENDMARKER, '', (1, 0), (1, 0))`.
* `'\n\n\n'` → NL at `(1,0)`, `(2,0)`, `(3,0)`, then
  `(ENDMARKER, '', (4, 0), (4, 0))`.
* `'    \n\t\n'` → `(NL, '\n', (1, 4), (1, 5))`,
  `(NL, '\n', (2, 1), (2, 2))`, ENDMARKER at `(3, 0)`.

### 7.2 Synthetic newline at EOF

When tokenization reaches EOF normally and the file does not end with a
newline, the tokenizer emits one synthetic NEWLINE or NL:

* text is `''`;
* start is `(last_line, number_of_code_points_on_the_line)`;
* end is `(last_line, start_column + 1)`;
* the line counter advances, so ENDMARKER is at `(last_line + 1, 0)`.

Examples:

| Source | Last token | Synthetic token |
|---|---|---|
| `x = 1` | NUMBER at col 5 | `(NEWLINE, '', (1, 5), (1, 6))` |
| `x = 1   ` | NUMBER at col 5 | `(NEWLINE, '', (1, 8), (1, 9))` |
| `x = 1\t\t` | NUMBER at col 5 | `(NEWLINE, '', (1, 7), (1, 8))` |
| `x = 1  # c` | COMMENT ends col 10 | `(NEWLINE, '', (1, 10), (1, 11))` |
| `# c` | COMMENT ends col 3 | `(NL, '', (1, 3), (1, 4))` |
| `''` (empty) | — | no newline token, ENDMARKER `(1,0)` |
| `'   '` | — | `(NL, '', (1, 3), (1, 4))` |
| `'\t'` | — | `(NL, '', (1, 1), (1, 2))` |

The one-extra-column end position is a CPython artifact; nothing about the
grammar depends on it.

### 7.3 ENDMARKER

`ENDMARKER` always has `text == ''` and `start == end`. Its position is the
beginning of the line after the last line that was processed:

* `x = 1\n` → `(2, 0)`;
* `x = 1` (synthetic NEWLINE) → `(2, 0)`;
* `\n\n\n` → `(4, 0)`;
* `# c` (synthetic NL) → `(2, 0)`;
* `''` → `(1, 0)`.

After the final NEWLINE/NL (including a synthetic one), DEDENT tokens come
first (one per open block), then ENDMARKER, all at the same position. A file
whose last line is inside a block, e.g.
`def f():\n    return 1\n\n\n`, emits two NLs and then
`(DEDENT, '', (5, 0), (5, 0))`, `(ENDMARKER, '', (5, 0), (5, 0))`.

## 8. Error behaviour: `tokenize` vs `compile()`

`tokenize.generate_tokens` raises `TokenError` for lexer-level problems that
are not indentation errors; `IndentationError`/`TabError` for indentation;
`SyntaxError` only from the bytes API for encoding problems. `compile()`
raises `SyntaxError` (or its subclasses `IndentationError`/`TabError`) for all
syntax problems.

| Input / condition | `generate_tokens` | `compile()` |
|---|---|---|
| `  x = 1\n` | INDENT emitted, no error | `IndentationError('unexpected indent', 1, offset=2, end_offset=-1)` |
| `if x:\n    pass\n  pass\n` | `IndentationError('unindent does not match any outer indentation level', (…, 3, 7, '  pass', …))` | `IndentationError`, same msg, `offset=7, end_offset=-1` |
| tab/space mix | `TabError('inconsistent use of tabs and spaces in indentation', (…, 3, len+1, line, …))` | same msg, `offset=1, end_offset=0`, type `TabError` |
| attempting a 100th nested INDENT (100-deep input) | `IndentationError('too many levels of indentation', line 101)` | `IndentationError`, same msg, `lineno=101, offset=1, end_offset=0` |
| `x = (1,\n` | `TokenError('unexpected EOF in multi-line statement', (1, 0))` | `SyntaxError("'(' was never closed", 1, offset=5, end_offset=0)` |
| `x = 1 + \\\n` | `TokenError('unexpected EOF in multi-line statement', (1, 10))` | `SyntaxError('unexpected EOF while parsing', 1, offset=10, end_offset=-1, text='x = 1 + \\\n')` |
| `x = 1 + \\ \n` | `TokenError('unexpected character after line continuation character', (1, 11))` | same msg, `offset=10, end_offset=0` |
| `x = 'abc\n` | `TokenError('unterminated string literal (detected at line 1)', (1, 5))` | same msg, `offset=5, end_offset=5, text="x = 'abc"` |
| `x = '''abc\n` | `TokenError('EOF in multi-line string', (1, 5))` | `SyntaxError('unterminated triple-quoted string literal (detected at line 1)', 1, offset=5, end_offset=5)` |
| `x = $\n` | OP token `'$'`, no error | `SyntaxError('invalid syntax', 1, offset=5, end_offset=6)` |
| `x = ☃\n` | NAME token `'☃'`, no error | `SyntaxError("invalid character '☃' (U+2603)", 1, offset=5, end_offset=5)` |
| `x = 1\x0b\n` | `TokenError('invalid non-printable character U+000B', (1, 6))` | same msg, `offset=6, end_offset=6` |
| `x = 1\x00\n` | `TokenError('source code cannot contain null bytes', (1, 0))` | `SyntaxError('source code string cannot contain null bytes')`, no lineno/offset |
| `x = (1]\n` | no error; OP `']'` | `SyntaxError("closing parenthesis ']' does not match opening parenthesis '('", 1, offset=7, end_offset=7)` |
| `x = 1)\n` | no error; OP `')'` | `SyntaxError("unmatched ')'", 1, offset=6, end_offset=6)` |
| grammar error, e.g. `x =\n` | no tokenizer error | `SyntaxError('invalid syntax', …)` |

Notes:

* CPython's own `tokenize` documentation warns that the module is only
  designed for syntactically valid code and that its behaviour on invalid code
  is undefined and may change (`Doc/library/tokenize.rst`, 3.12). Everything in
  this section is a measurement of the reference interpreter, not a contract.
  Scute should define its own diagnostics and match CPython where that is
  cheap and useful.
* `compile()`'s `end_offset` is `-1` for several "position is the whole line"
  errors, and `0` for TabError/continuation/bracket errors. These are CPython
  quirks; a Scute diagnostic model need not copy them, but the tests should
  record what is expected.
* `TokenError` positions use the 1-based `(lineno, offset)` convention;
  positions can be one past the end of the line or `0` for "no column".
* `tokenize` never emitted `ERRORTOKEN` in any test, including every printable
  ASCII character and the control characters tried. Unknown characters become
  `OP` tokens (exact type `OP`) or, for non-ASCII, are folded into `NAME`.
  This matches the 3.12 porting note that invalid characters now produce `OP`
  instead of `ERRORTOKEN`.
* NUL bytes are rejected by the tokenizer before anything else; a NUL
  anywhere in the source is an error even inside what would be a comment or
  string.

## 9. Unicode identifiers

### 9.1 `tokenize` is permissive; the parser validates and normalises

`tokenize` reports a `NAME` token for anything that starts with an ASCII
letter/underscore or **any** non-ASCII code point, and continues with ASCII
alphanumerics/underscore or any non-ASCII code point. It performs no Unicode
identifier validation and no normalisation:

```text
café = 1\n   -> NAME 'café' (1, 0)-(1, 4)      # 4 code points, 5 UTF-8 bytes
K = 1\n      -> NAME 'K' (1, 0)-(1, 1)
ﬁ = 1\n      -> NAME 'ﬁ' (1, 0)-(1, 1)
x１ = 1\n    -> NAME 'x１' (1, 0)-(1, 2)
☃ = 1\n      -> NAME '☃' (1, 0)-(1, 1)
· = 1\n      -> NAME '·' (1, 0)-(1, 1)
١ = 1\n      -> NAME '١' (1, 0)-(1, 1)
x\u200d = 1\n -> NAME 'x\u200d' (1, 0)-(1, 2)
```

`compile()` validates the raw spelling (consistent with
`str.isidentifier()`), then applies **NFKC** normalisation to the identifier
*value*. The AST and code objects contain the normalised name; positions still
refer to the raw source:

| Source | Token text | AST `Name.id` / `co_names` |
|---|---|---|
| `café = 1` | `café` | `café` |
| `K = 1` (U+212A KELVIN SIGN) | `K` | `K` |
| `ﬁ = 1` (U+FB01 LIGATURE FI) | `ﬁ` | `fi` |
| `ａ = 1` (fullwidth a) | `ａ` | `a` |
| `x１ = 1` (fullwidth digit 1) | `x１` | `x1` |
| `Ⅰ = 1` (U+2160 ROMAN NUMERAL ONE) | `Ⅰ` | `I` |
| `µ = 1` (U+00B5 MICRO SIGN) | `µ` | `μ` (U+03BC) |
| `ª = 1` (U+00AA FEMININE ORDINAL) | `ª` | `a` |
| `℘ = 1` (U+2118 SCRIPT CAPITAL P) | `℘` | `℘` (NFKC is itself) |
| `a·b = 1` (U+00B7 MIDDLE DOT) | `a·b` | `a·b` |
| `x́ = 1` (combining acute after x) | `x́` | `x́` |

Invalid identifier spellings produce `SyntaxError`, with the position of the
offending character (1-based code-point column):

```text
℀ = 1        -> SyntaxError("invalid character '℀' (U+2100)")
· = 1        -> SyntaxError("invalid character '·' (U+00B7)")
゛ = 1        -> SyntaxError("invalid character '゛' (U+309B)")
́x = 1        -> SyntaxError("invalid character '́' (U+0301)")
١ = 1        -> SyntaxError("invalid character '١' (U+0661)")
x\u200d = 1  -> SyntaxError('invalid non-printable character U+200D')
x = 1\u00a0  -> SyntaxError('invalid non-printable character U+00A0')
x = 1\u3000  -> SyntaxError('invalid non-printable character U+3000')
x = 1\u2028  -> SyntaxError('invalid non-printable character U+2028')
x = 1\u3002  -> SyntaxError("invalid character '。' (U+3002)")
```

Two error spellings exist:

* `invalid character 'c' (U+XXXX)` for printable non-identifier characters;
* `invalid non-printable character U+XXXX` for non-printable code points
  (controls, Unicode spaces, line/paragraph separators, zero-width
  joiners, BOM, ...).

Only ASCII space, tab and form feed are horizontal whitespace outside
literals. NBSP, EM SPACE, IDEOGRAPHIC SPACE, U+2028 and U+2029 are **not**
whitespace: the tokenizer folds them into a `NAME` and `compile()` rejects
them. A BOM in a
`str` (as opposed to the UTF-8 BOM bytes at the start of a file) is likewise
an invalid non-printable character; `tokenize` folds it into a NAME
(`'\ufeffx'`).

### 9.2 Keywords are matched before normalisation

Keyword recognition uses the raw token text; NFKC happens when the identifier
node is created. Consequences:

* `Ｔｒｕｅ = 1` is **not** the keyword `True`; it is an identifier whose
  normalised name is `True`. In 3.12 `compile()` accepts it and creates
  `Name(id='True', ctx=Store())`; 3.13+ raises
  `ValueError("identifier field can't represent 'True' constant")` (same for
  `False`/`None`).
* `ｉｆ = 1` is accepted as `Name(id='if')` in 3.12–3.15 (the normalised name
  happens to be a keyword; only True/False/None are rejected).
* `ｉｆ True:` is a syntax error: `ｉｆ` is a NAME, not the `if` keyword.
* `if True: pass` is of course parsed as the keyword.

### 9.3 Positions

Token columns are code points; AST columns are UTF-8 bytes; `compile()`
`SyntaxError.offset` is a 1-based code-point column. For `x = é$`, the `$` is
at `offset=6`. For an identifier `ﬁ` (3 UTF-8 bytes), the AST
`end_col_offset` is 3 even though the normalised `id` is `'fi'` (2
characters). A Go implementation that stores byte offsets is compatible with
the AST convention; producing CPython-compatible *token* columns requires
converting byte offsets to rune counts per line, and **not** expanding tabs.

## 10. Type comments and encoding cookies

### 10.1 Type comments

`tokenize` has no type-comment token. `# type: ...` and `# type: ignore` are
plain COMMENT tokens and the following newline is NEWLINE/NL as usual:

```text
x = 1  # type: int\n
(NAME, 'x', (1, 0), (1, 1))
(OP, '=', (1, 2), (1, 3))
(NUMBER, '1', (1, 4), (1, 5))
(COMMENT, '# type: int', (1, 7), (1, 18))
(NEWLINE, '\n', (1, 18), (1, 19))
```

`def f(x):  # type: (int) -> int\n    pass\n` emits the comment at
`(1, 11)-(1, 31)` between the NEWLINE that ends the header and the INDENT of
the body. A comment-only `# type: (int) -> int` line before a `def` is
`COMMENT` + `NL`.

`token.TYPE_COMMENT` exists as a constant (59 in 3.12, 57 in 3.13+) but is not
produced by `tokenize`; it is produced by the parser when type comments are
requested.
`ast.parse(src, type_comments=True)` attaches `type_comment` to
`Assign`/`For`/`With`/`FunctionDef` and records `# type: ignore` in
`Module.type_ignores`:

```text
ast.parse("x = 1  # type: int\ny = 2  # type: ignore\n", type_comments=True)
  Assign(..., type_comment='int')
  Module.type_ignores = [TypeIgnore(lineno=2, tag='')]
```

So a lexer should emit COMMENT and let a later pass implement type comments;
there is no lexer-level type-comment state.

### 10.2 Encoding cookies: bytes API vs str API

`tokenize.tokenize(bytes_readline)` (bytes) emits an `ENCODING` token first,
always at `(0, 0)-(0, 0)`:

```text
tokenize.tokenize(io.BytesIO(b'x = 1\n').readline)
(ENCODING, 'utf-8', (0, 0), (0, 0))
(NAME, 'x', (1, 0), (1, 1))
...
```

`generate_tokens(str_readline)` **does not** emit ENCODING and ignores coding
cookies entirely: on `"# coding: latin-1\nx = 'é'\n"` it emits the COMMENT,
NL, NAME, etc., with the already-decoded characters. `compile()` on a `str`
likewise treats the cookie as an ordinary comment (`# coding: bogus` is not an
error for `str` input); cookies only affect decoding of `bytes`.

Cookie detection (`tokenize.detect_encoding`, PEP 263):

* `cookie_re = re.compile(r'^[ \t\f]*#.*?coding[:=][ \t]*([-\w.]+)', re.ASCII)`
  — matching is on the *substring* `coding:`, so `# encoding: utf-8` also
  matches.
* Only line 1 is inspected, or line 2 if line 1 is blank (`blank_re =
  rb'^[ \t\f]*(?:[#\r\n]|$)'`, i.e. whitespace-only or comment-only).
* The name is normalised with `_get_normal_name`: first 12 characters,
  lowercased, `_` → `-`; `utf-8`/`utf-8-*` → `utf-8`; `latin-1`/`iso-8859-1`/
  `iso-latin-1` (and `-*` variants) → `iso-8859-1`; otherwise unchanged.
  Thus `# coding: latin-1` yields ENCODING `'iso-8859-1'` and
  `# coding: UTF-8` yields `'utf-8'`.
* A `# coding: utf-8-sig` cookie without a BOM is normalised to `'utf-8'`.
* A UTF-8 BOM makes `detect_encoding` return `'utf-8-sig'`, while the
  ENCODING token string is `'utf-8'`; the BOM itself is not part of any token.
* BOM plus a non-UTF-8 cookie raises `SyntaxError('encoding problem: utf-8')`
  from `detect_encoding`; `compile()` on the same bytes raises a
  `SyntaxError` whose `msg` is `'encoding problem: iso-8859-1 with BOM'`
  (`str(e)` appends the filename and `line 0`).
* Unknown codec: `SyntaxError('unknown encoding: bogus-enc')` (both).
* Invalid UTF-8 on line 1 without a cookie:
  `detect_encoding` raises
  `SyntaxError('invalid or missing encoding declaration')`; `compile()` on
  bytes raises a `SyntaxError` with a `UnicodeDecodeError` message in 3.12 and
  3.13, and the PEP 263 wording (`Non-UTF-8 code starting with '\xff' on line
  1 …`) in 3.14+.
* `tokenize.open(path)` uses `detect_encoding` and `TextIOWrapper` with
  universal newlines: the file is decoded with the cookie's encoding and
  newlines are translated to `\n`.

At the time of writing, Scute's `internal/source` strips a UTF-8 BOM, rejects
invalid UTF-8 and NUL bytes, detects a PEP 263 cookie in the first two lines
and refuses any non-UTF-8 encoding with an explicit diagnostic
(`CodeUnsupportedEncoding`) instead of decoding it. Matching `compile(bytes)`
(or CPython's file loading) would require actually decoding the declared
encoding; until then, the refusal is honest but is a compatibility gap.

## 11. Differences between 3.12, 3.13, 3.14 and 3.15

I ran the same battery on 3.12.16, 3.13.18, 3.14.9 and 3.15.2. For everything
in §1–§8 and §10 (NEWLINE/NL/COMMENT, INDENT/DEDENT, tab rules, backslash,
brackets, CRLF/lone CR, EOF, indentation errors, type comments, encoding
cookies) the token streams, positions, messages and exception types were
**identical**, with the single exception of the `compile(bytes)` invalid-UTF-8
message noted below. The differences I did find:

* **3.12 vs earlier** (documented in the 3.12 porting notes, confirmed by the
  cases here): `tokenize` is now backed by the C tokenizer; invalid characters
  produce `OP` instead of `ERRORTOKEN`; incomplete single-line strings raise
  `TokenError`; mixing tabs and spaces raises `TabError`; f-strings produce
  `FSTRING_START`/`FSTRING_MIDDLE`/`FSTRING_END` instead of a single STRING.
* **3.13:** `<>` is no longer a single OP token: 3.12 emits
  `(OP, '<>', (1, 5), (1, 7))`; 3.13+ emits `(OP, '<', (1, 5), (1, 6))` and
  `(OP, '>', (1, 6), (1, 7))`. `compile()` changes from `invalid syntax` to
  `invalid syntax.  Maybe you meant '!=' instead of '<>'?`.
* **3.13:** an identifier whose NFKC form is `True`, `False` or `None`
  (`Ｔｒｕｅ`, `Ｎｏｎｅ`, ...) is rejected with
  `ValueError("identifier field can't represent 'True' constant")`; 3.12
  accepts it as `Name(id='True')`.
* **3.14:** `compile(bytes)` with invalid UTF-8 and no cookie reports the
  PEP 263 message `Non-UTF-8 code starting with '\xff' on line 1, …, but no
  encoding declared`; 3.12 and 3.13 report a `UnicodeDecodeError`-wrapped
  message.
* **3.14:** t-strings (PEP 750) are tokenized as
  `TSTRING_START`/`TSTRING_MIDDLE`/`TSTRING_END`; 3.12/3.13 tokenize
  `t"hi {name}"` as `NAME 't'` + `STRING '"hi {name}"'` and `compile()`
  rejects it. Everything about line structure is unchanged.
* **3.15:** no line-structure changes found. Only the numeric token constants
  changed (they are not stable: `NL` is 65 in 3.12, 63 in 3.13 and 66 in
  3.14/3.15; `TYPE_COMMENT` is 59 in 3.12 and 57 in 3.13+), and the `tokenize`
  CLI output is coloured. Use token *names*, never numbers.
* **3.14/3.15** `ast.dump` formatting and AST node details differ, but not
  tokenization.

## 12. Not verified / open points

* The exact C implementation of indentation and continuation was not read;
  §2.9 and the NEWLINE/NL rule are inferred from behaviour and are consistent
  with every case tested, but not proven from source.
* I did not exhaustively fuzz malformed input. In particular: lone surrogates
  in `str` input, extremely long lines, every Unicode code point, and
  interactions between NUL bytes and encoding cookies were not tested.
* 3.13.0–3.13.17 and 3.12.0–3.12.15 were not tested; the comparisons used
  3.13.18 and 3.12.16. Bugfix releases could differ in error-message text.
* The `\r`/`OP '\ry'` behaviour is a `tokenize` wrapper artefact and may be
  considered a CPython bug; it is reported here because it is observable in
  the reference version, not because it should be imitated.
* Whether `tokenize` can ever emit `ERRORTOKEN` in 3.12 for inputs outside the
  tested set is not proven; none was observed, and the 3.12 porting notes say
  invalid characters now produce `OP`.

## 13. Implementation checklist for Scute

Rules a Go lexer must follow if it is to reproduce the observed CPython
behaviour. Items marked **decide** are design choices that need an ADR or the
lead's approval, not facts.

1. **Line endings.** Treat `\n`, `\r\n` and bare `\r` as physical line
   terminators, matching `compile()` and universal-newline file reading. A
   bare `\r` must not end up inside a token or a line. **Decide** whether to
   normalise the source buffer at load time (simplest, matches CPython's
   string values, loses direct byte offsets into the original file) or to
   recognise CR/CRLF in the lexer and preserve original offsets (needs a
   byte-offset-to-line/column map for diagnostics). `internal/source` already
   indexes universal newlines, but `File.Text()` still contains the `\r`
   bytes, so the lexer must not assume it only sees `\n`.
2. **Positions.** Store byte-offset ranges in tokens (ADR-0002). When
   rendering diagnostics, use 1-based lines and 1-based code-point columns;
   do not expand tabs. `source.Position` already computes rune columns, which
   matches `compile()`'s offset convention (code points, a tab counting as
   one).
3. **State.** Track at least: at-beginning-of-line, bracket depth, indentation
   stack `(col, altcol)`, a "logical line has started" flag, and a
   "continuation pending" flag.
4. **NEWLINE vs NL.** Emit NEWLINE when a newline at depth 0 ends a logical
   line that has started; emit NL for blank/comment-only lines at depth 0 when
   no logical line is in progress, and for every newline at depth > 0. A blank
   or comment-only line while a continuation is pending ends the logical line
   with **NEWLINE**. EOF with a logical line in progress gets a NEWLINE with
   empty text.
5. **COMMENT.** Consume from `#` to the next `\r` or `\n`. Include trailing
   spaces and form feeds in the comment text; exclude the terminator. Emit
   COMMENT, then NL or NEWLINE by rule 4. There is no separate type-comment
   token at lexer level.
6. **INDENT/DEDENT.** Only at depth 0 and only at the start of a logical
   line. Measure the whitespace prefix (spaces, tabs, form feeds); emit one
   INDENT whose text is the exact prefix when the level increases; emit one
   DEDENT (empty text, zero width, at column 0) per popped level when it
   decreases. Never emit them for blank/comment-only lines or inside brackets.
   One-line suites produce neither.
7. **Indentation comparison.** `col` with tab stops of 8; `altcol` with one
   column per character. Form feed resets both to 0 inside the prefix.
   Implement the strict 3.12 checks: equal `col` requires equal `altcol`;
   an increase requires `altcol >` the previous altcol; a dedent must land on
   an exact `col` (otherwise `unindent does not match ...`) and, once it does,
   on an exact `altcol` (otherwise TabError). The 3.12 porting note says this
   is stricter than pre-3.12 CPython; I did not run 3.11 to compare.
8. **Limits and errors.** Cap indentation at 99 nested `INDENT` levels;
   attempting a 100th raises `too many levels of indentation`. Emit the exact
   messages `unexpected indent` (parser-level in CPython; a lexer may leave
   this to the parser), `unindent does not match any outer indentation level`,
   `inconsistent use of tabs and spaces in indentation`. Do not report
   `unexpected indent` from the lexer: CPython emits INDENT and the parser
   rejects it, which matters for which error wins.
9. **Explicit continuation.** A `\` followed immediately by `\n`, `\r\n` (or,
   after normalisation, the line terminator) is removed: no token, and no
   INDENT/DEDENT for the physical lines consumed by the continuation. A
   backslash-only line contributes no indentation; the logical line's
   indentation comes from the first physical line that contains a token. A `\`
   followed by anything else (space, tab, form feed, `#`, another backslash)
   is an error with
   `unexpected character after line continuation character`. Backslash at EOF
   or at the end of a continued line with nothing after it is
   `unexpected EOF in multi-line statement` / `unexpected EOF while parsing`.
10. **Brackets.** Maintain a depth counter; emit NL at depth > 0 and do not
    emit INDENT/DEDENT. The tokenizer itself should not reject mismatched or
    stray closers (CPython's does not); bracket matching belongs to the
    parser (or a post-pass) and must report the compile-time messages
    (`closing parenthesis … does not match`, `unmatched ')'`, `'(' was never
    closed`) at the bracket positions. EOF with depth > 0 is a
    `unexpected EOF in multi-line statement`-equivalent lexer error at
    `(last_line, 0)`.
11. **EOF.** After the last physical line: if it had no terminator, emit the
    synthetic NEWLINE/NL (empty text; CPython uses a one-column span, a
    zero-width span is an acceptable documented divergence). Then emit all
    pending DEDENTs, then ENDMARKER at `(last_line + 1, 0)`. Empty file:
    just ENDMARKER at `(1, 0)`.
12. **Comments and form feeds in indentation.** A form feed is whitespace
    between tokens, part of the text inside comments and strings, and part of
    the INDENT text when in the prefix. It resets indentation measurement but
    still counts as one column for token positions.
13. **Identifiers.** `tokenize`'s permissiveness is not the language rule.
    Implement CPython's rule: a NAME is valid iff the raw spelling is a
    Python identifier (XID_Start/XID_Continue plus the `Other_ID_Start`/
    `Other_ID_Continue` characters and `_`), and its **value** is the NFKC
    normalisation of the raw text. Keywords are matched on the raw text before
    normalisation. Store the normalised name for binding and the raw source
    range for diagnostics. Note that Go's `unicode.Properties` has
    `Other_ID_Start`/`Other_ID_Continue` but not `XID_Start`/`XID_Continue`,
    and the standard library has no NFKC implementation:
    `golang.org/x/text/unicode/norm` is the obvious NFKC candidate, but adding
    it is a dependency decision for the lead. Also note the 3.13 divergence for
    normalised `True`/`False`/`None`.
14. **Non-identifier characters.** Only ASCII space, tab and form feed are
    whitespace between tokens (line terminators aside). Non-ASCII spaces,
    U+2028/U+2029, controls, zero-width characters and a BOM in decoded text
    are invalid; CPython reports `invalid non-printable character U+XXXX` for
    them, and `invalid character 'c' (U+XXXX)` for printable non-identifier
    code points. ASCII characters that are not operators become OP tokens in
    `tokenize` and a generic `invalid syntax` from `compile()` (e.g. `$`);
    choose one diagnostic model and document it. A UTF-8 BOM at the start of
    the *bytes* is stripped before decoding; a BOM character in an in-memory
    string is an error.
15. **Encoding.** For byte input, implement PEP 263: BOM detection, cookie
    regex, line-1/line-2 rule, `_get_normal_name` normalisation, and the
    corresponding errors. Emit an ENCODING-equivalent (or record the encoding)
    only in the bytes path. `internal/source` already detects non-UTF-8
    cookies and refuses them explicitly; it does not decode them, which is a
    compatibility gap relative to `compile(bytes)`.
16. **Strings.** The lexer must accept single-line strings only up to the line
    terminator; an unterminated single-line string is an error even at EOF.
    Triple-quoted strings span physical lines and their token text is the raw
    source (including `\r\n`); CPython normalises newlines in the *value* at
    compile time, so Scute must normalise escape-decoded string contents if
    it wants to match `compile()` for CRLF/CR sources.
17. **Tests.** Add fixtures for every table row in §1–§10, including exact
    positions and messages. The cheapest oracle is a golden dump of `tokenize`
    output plus a differential test against CPython for the same source. Do
    not silently skip the cases where CPython's own `tokenize` and `compile()`
    disagree (lone CR, `TokenError` vs `SyntaxError` wording, version-specific
    `<>`); record the intended behaviour explicitly.


