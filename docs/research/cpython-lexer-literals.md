# CPython 3.12 tokenization of literals, f-strings and comments

Status: measurement note for the lexer work in `internal/lexer` (Phase 1 of
`ROADMAP.md`). It answers one question: **what exactly does CPython 3.12 emit,
and where does the real parser disagree with `tokenize.generate_tokens`?**
Everything below was measured; nothing here is copied from a tutorial.

Oracle: `Python 3.12.16 (main, Nov 11 2026) [Clang 23.1.3]` at
`/Users/ddos/.local/bin/python3.12`. Cross-checked against
`Python 3.15.2` (`/opt/homebrew/bin/python3`) only to answer "did this change
later?". 3.13 and 3.14 were **not available locally**; any claim about them is
marked unverified. Measurements were taken with `tokenize.generate_tokens`,
`compile()` and `ast.parse`, plus a reading of CPython's
`Parser/tokenizer.c` at tag `v3.12.16` for the parts where token dumps alone
were ambiguous.

Token dumps use the form

```text
TYPE            'text'          (row,col)-(row,col)     # rows 1-based, cols 0-based
```

where `'text'` is the token's `.string` in Python `repr` form (so `'\\n'` is two
characters, backslash + n, while `'\n'` is a real newline). The trailing
`NEWLINE`/`ENDMARKER` pair is omitted unless it is the point of the example.

Contents: [0](#0-ground-rules-that-the-rest-of-this-note-depends-on) ground rules ·
[1](#1-numbers) numbers · [2](#2-strings) strings ·
[3](#3-escape-processing) escapes · [4](#4-f-strings-pep-701-312-tokenizer)
f-strings · [5](#5-positions-of-tokens-inside-f-strings) f-string positions ·
[6](#6-comments) comments · [7](#7-soft-keywords) soft keywords ·
[8](#8-appendices-worth-keeping-next-to-the-scanner) appendices ·
[9](#9-implementation-checklist-for-scute) implementation checklist ·
[10](#10-what-is-not-verified-here) unverified list.

---

## 0. Ground rules that the rest of this note depends on

### 0.1 In 3.12, `tokenize` *is* the C tokenizer

`Lib/tokenize.py` in 3.12 contains a pure-Python tokenizer, but the public
entry points no longer use it:

```python
def generate_tokens(readline):
    return _generate_tokens_from_c_tokenizer(readline, extra_tokens=True)
```

`_generate_tokens_from_c_tokenizer` wraps `_tokenize.TokenizerIter`. So on 3.12,
`tokenize` output is not "a Python reimplementation that might drift" — it is
the compiler's own tokenizer called with `extra_tokens=True`. That flag matters
(§1.4): it makes the tokenizer *more permissive* about numbers and *silent*
about invalid escapes.

Consequences for Scute: `tokenize` is a good oracle for token boundaries and
positions, and a bad oracle for "is this program valid".

### 0.2 Positions

- Rows are 1-based, columns are 0-based. Columns count **Unicode code points**,
  and a tab counts as **one** column (verified: `"\tf'{a}'"` gives `FSTRING_START`
  at `(1,1)`; docs in `Doc/library/tokenize.rst` state this explicitly).
- Verified with non-ASCII: `s = 'ééé'; f'{x}'` → `STRING "'ééé'" (1,4)-(1,9)`,
  `FSTRING_START` at `(1,11)`. Byte offsets would be 3 columns further right.
- `STRING` tokens span lines: `'''\nxyz\n'''` → `STRING (1,0)-(3,3)`.

### 0.3 `TokenError` carries a 1-based *SyntaxError* offset, not a `(row, col)`

`tokenize.py` does:

```python
raise TokenError(msg, (e.lineno, e.offset)) from None
```

`e.offset` is SyntaxError's 1-based column. So `TokenError.args[1]` looks like a
position tuple but is **not** in the same convention as `TokenInfo.start`. For
`1__0`: `TokenError('invalid decimal literal', (1, 2))` — the error is at
column index 1. Do not feed a `TokenError` position into the same type as a
token start.

### 0.4 `tokenize` on invalid input is officially undefined

`Doc/library/tokenize.rst` (3.12) says, in a warning box:

> Note that the functions in this module are only designed to parse
> syntactically valid Python code (code that does not raise when parsed using
> `ast.parse`). The behavior of the functions in this module is **undefined**
> when providing invalid Python code and it can change at any point.

So the invalid-input observations in this note are *measurements of 3.12.16*,
not a contract. Scute should define its own diagnostics and only match CPython
where matching is cheap and useful.

### 0.5 Token type numbers seen on 3.12.16

| name | value | | name | value |
|---|---|---|---|---|
| `ENDMARKER` | 0 | | `OP` | 55 |
| `NAME` | 1 | | `FSTRING_START` | 61 |
| `NUMBER` | 2 | | `FSTRING_MIDDLE` | 62 |
| `STRING` | 3 | | `FSTRING_END` | 63 |
| `NEWLINE` | 4 | | `COMMENT` | 64 |
| `INDENT` | 5 | | `NL` | 65 |
| `DEDENT` | 6 | | `ENCODING` | 67 |

Names are the contract; numbers are incidental. `generate_tokens` (str input)
never emits `ENCODING`; `tokenize.tokenize` (bytes input) does.

---

## 1. Numbers

### 1.1 Rules, as implemented by `Parser/tokenizer.c` (3.12.16)

The token text is always the **verbatim source slice** (prefix letters, digits,
underscores, sign in the exponent, `j`/`J`). No normalisation, no value.

- If the first char is `0` and the next is `x/X`, `o/O`, `b/B`, the rest is a
  hex/octal/binary body. For each body the scanner accepts a `_` *only*
  immediately followed by a valid digit of that base; the leading `_` right
  after the prefix is legal (`0x_FF`).
- Otherwise it is a decimal. With `digitpart := digit ("_" digit)*`, the shape
  is `digitpart ( "." digitpart? )? ( ("e"|"E") ("+"|"-")? digitpart )?`
  optionally followed by `j|J`; or the same starting with `.` `digitpart`.
  So `1_000`, `1.5`, `5.`, `.5`, `1.e5`, `1e5`, `1.5e-10` and their `j` forms
  are all one token.
- An underscore must sit *between* two digits. This is enforced by
  `tok_decimal_tail`, which on a violation emits `invalid decimal literal`.
- After the literal, `verify_end_of_number` runs (only when *not* in
  `extra_tokens` mode). If the next character is an identifier character it
  raises `invalid <kind> literal` — **except** when the literal is immediately
  followed by one of the keywords `and else for if in is or` (and `not`), where
  it emits `SyntaxWarning: invalid decimal literal` and continues, keeping the
  program valid (`1if 1else 0` is legal, deprecated code).

### 1.2 Valid literals (exact tokens)

```text
123             NUMBER '123'            (1,0)-(1,3)
0               NUMBER '0'              (1,0)-(1,1)
00              NUMBER '00'             (1,0)-(1,2)      # value 0, valid
0_0             NUMBER '0_0'            (1,0)-(1,3)      # value 0, valid
000_0           NUMBER '000_0'          (1,0)-(1,5)      # value 0, valid
1_0             NUMBER '1_0'            (1,0)-(1,3)
1_000           NUMBER '1_000'          (1,0)-(1,5)
0x1F            NUMBER '0x1F'           (1,0)-(1,4)
0X1f            NUMBER '0X1f'           (1,0)-(1,4)
0x_FF           NUMBER '0x_FF'          (1,0)-(1,5)
0x_DD           NUMBER '0x_DD'          (1,0)-(1,5)
0b1010          NUMBER '0b1010'         (1,0)-(1,6)
0B_1010         NUMBER '0B_1010'        (1,0)-(1,7)
0b_1_1          NUMBER '0b_1_1'         (1,0)-(1,6)
0o777           NUMBER '0o777'          (1,0)-(1,5)
0o_7            NUMBER '0o_7'           (1,0)-(1,4)
1.5             NUMBER '1.5'            (1,0)-(1,3)
.5              NUMBER '.5'             (1,0)-(1,2)
5.              NUMBER '5.'             (1,0)-(1,2)
1.e5            NUMBER '1.e5'           (1,0)-(1,4)
0.e5            NUMBER '0.e5'           (1,0)-(1,4)
00.5            NUMBER '00.5'           (1,0)-(1,4)      # valid float
1.5e10          NUMBER '1.5e10'         (1,0)-(1,6)
1.5E-10         NUMBER '1.5E-10'        (1,0)-(1,7)
.5e-3           NUMBER '.5e-3'          (1,0)-(1,5)
1e5             NUMBER '1e5'            (1,0)-(1,3)
0e0             NUMBER '0e0'            (1,0)-(1,3)
1_0.5_5         NUMBER '1_0.5_5'        (1,0)-(1,7)
1.5_0           NUMBER '1.5_0'          (1,0)-(1,5)
1_0_0.0_1e1_0   NUMBER '1_0_0.0_1e1_0'  (1,0)-(1,13)
1j              NUMBER '1j'             (1,0)-(1,2)
1J              NUMBER '1J'             (1,0)-(1,2)
1.5j            NUMBER '1.5j'           (1,0)-(1,4)
.5j             NUMBER '.5j'            (1,0)-(1,3)
1_0j            NUMBER '1_0j'           (1,0)-(1,4)
1_0.5_5e1_0j    NUMBER '1_0.5_5e1_0j'   (1,0)-(1,12)
```

`1 + 2j` is three tokens: `NUMBER '1'`, `OP '+'`, `NUMBER '2j'` — the imaginary
sign is never part of the literal. `-0` is `OP '-'` + `NUMBER '0'`.

Value semantics (from `ast.literal_eval`, for completeness): underscores are
stripped; `1_0_0.0_1e1_0` → `1000100000000.0`; `1e400` → `inf`;
`1e-400` → `0.0`; `0x_FF` → 255; `10_0j` → `100j`; `00` → `0`.

### 1.3 Invalid literals: `tokenize` vs `compile`

`tokenize` runs with `extra_tokens=True`, and `verify_end_of_number` returns
immediately in that mode. So the "number glued to a name" family is **silently
split** by `tokenize` and rejected by `compile`. The underscore and base-digit
checks are inside the scanner and are *not* suppressed.

| source | `tokenize` (3.12.16) | `compile()` |
|---|---|---|
| `1__0` | `TokenError('invalid decimal literal', (1, 2))` | `SyntaxError: invalid decimal literal`, offset 2, end_offset 2 |
| `1_` | `TokenError('invalid decimal literal', (1, 2))` | same, offset 2 |
| `1_.5` | `TokenError('invalid decimal literal', (1, 2))` | same, offset 2 |
| `1._5` | `NUMBER '1.' (1,0)-(1,2)`, `NAME '_5' (1,2)-(1,4)` | `SyntaxError: invalid decimal literal`, offset 2 |
| `1.5_` | `TokenError('invalid decimal literal', (1, 4))` | same, offset 4 |
| `1.5__0` | `TokenError('invalid decimal literal', (1, 4))` | offset 4 |
| `.5_` | `TokenError('invalid decimal literal', (1, 3))` | offset 3 |
| `1e_5` | `NUMBER '1' (1,0)-(1,1)`, `NAME 'e_5' (1,1)-(1,4)` | `SyntaxError: invalid decimal literal`, offset 1 |
| `1_e5` | `TokenError('invalid decimal literal', (1, 2))` | offset 2 |
| `1e5_` | `TokenError('invalid decimal literal', (1, 4))` | offset 4 |
| `1.5e_5` | `NUMBER '1.5'`, `NAME 'e_5'` | offset 3 |
| `1e` | `NUMBER '1' (1,0)-(1,1)`, `NAME 'e' (1,1)-(1,2)` | `SyntaxError: invalid decimal literal`, offset 1 |
| `1e+` | `TokenError('invalid decimal literal', (1, 3))` | offset 3 |
| `1.5e` | `NUMBER '1.5'`, `NAME 'e'` | offset 3 |
| `1a` | `NUMBER '1'`, `NAME 'a'` | offset 1 |
| `1j_` | `NUMBER '1j' (1,0)-(1,2)`, `NAME '_' (1,2)-(1,3)` | `SyntaxError: invalid imaginary literal`, offset 2 |
| `1_j` | `TokenError('invalid decimal literal', (1, 2))` | offset 2 |
| `0x` | `TokenError('invalid hexadecimal literal', (1, 2))` | `SyntaxError: invalid hexadecimal literal`, offset 2 |
| `0xG` | `TokenError('invalid hexadecimal literal', (1, 2))` | offset 2 |
| `0x_` | `TokenError('invalid hexadecimal literal', (1, 3))` | offset 3 |
| `0x__FF` | `TokenError('invalid hexadecimal literal', (1, 3))` | offset 3 |
| `0x1_` | `TokenError('invalid hexadecimal literal', (1, 4))` | offset 4 |
| `0b` | `TokenError('invalid binary literal', (1, 2))` | `SyntaxError: invalid binary literal`, offset 2 |
| `0b2` | `TokenError("invalid digit '2' in binary literal", (1, 3))` | same message, offset 3 |
| `0o8` | `TokenError("invalid digit '8' in octal literal", (1, 3))` | same message, offset 3 |
| `0o_7` | `NUMBER '0o_7'` — valid | OK |
| `0x1p3` | `NUMBER '0x1' (1,0)-(1,3)`, `NAME 'p3' (1,3)-(1,5)` | `SyntaxError: invalid hexadecimal literal`, offset 3 |
| `0x1.8p3` | `NUMBER '0x1'`, `NUMBER '.8'`, `NAME 'p3'` | `SyntaxError: invalid decimal literal`, offset 5 |
| `007` | `NUMBER '007' (1,0)-(1,3)` | `SyntaxError: leading zeros in decimal integer literals are not permitted; use an 0o prefix for octal integers`, offset 1, end_offset 3 |
| `09` | `NUMBER '09' (1,0)-(1,2)` | same message, offset 1, end_offset 2 |
| `0or 1` | `TokenError('invalid octal literal', (1, 2))` | `SyntaxError: invalid octal literal`, offset 2 |
| `1if 2` | `NUMBER '1'`, `NAME 'if'`, `NUMBER '2'` | OK + `SyntaxWarning: invalid decimal literal` |

Notes that matter:

- **Leading zeros are a `compile`-time check, not a tokenizer check.** `00`,
  `0_0`, `000_0`, `00.5` are all valid; any `0` followed by a non-zero digit in
  a decimal integer is rejected by the *parser/compiler* stage with the long
  "leading zeros" message, and the span covers the whole literal.
  `compile('00')` succeeds, `compile('007')` does not.
- `0or 1` is an octal-prefix collision (`0o`), not the "number followed by
  keyword" path. `verify_end_of_number` runs *after* the base prefix is
  consumed, so `0o` wins over `0 or`.
- `1j` is **valid** (`NUMBER '1j'`); the invalid imaginary case is `1j_`.
- Warning-only case: `compile("1if 2 else 3")` succeeds and emits
  `SyntaxWarning: invalid decimal literal` (category `SyntaxWarning`,
  `lineno=1`; the warning object carries no `offset`). `1not in []`, `3is 1`,
  `1and 2`, `0if 1else 2` behave the same. `1else` / `1for` tokenize fine but
  are `SyntaxError: invalid syntax` from the parser, not from the tokenizer.

### 1.4 Where the diagnostic is produced

For Scute this means the number checks split into two families:

1. **Scanner errors** (must come from `internal/lexer`):
   `invalid decimal/hexadecimal/octal/binary literal`,
   `invalid digit '%c' in octal/binary literal`.
2. **Post-scan errors** (belong in the parser or a literal validator):
   leading zeros; `invalid <kind> literal` for a literal glued to a name.

`verify_end_of_number`'s keyword carve-out exists only to keep `1if x else y`
working; reproducing it is cheap and it keeps a real corpus compiling.

---

## 2. Strings

### 2.1 Prefix recognition (`tokenizer.c`, `tok_get_normal_mode`)

The prefix loop accepts, in order, with these guards:

```c
if (!(saw_b || saw_u || saw_f) && (c == 'b' || c == 'B')) saw_b = 1;
else if (!(saw_b || saw_u || saw_r || saw_f) && (c == 'u' || c == 'U')) saw_u = 1;
else if (!(saw_r || saw_u) && (c == 'r' || c == 'R')) saw_r = 1;
else if (!(saw_f || saw_b || saw_u) && (c == 'f' || c == 'F')) saw_f = 1;
else break;
```

Measured matrix (source `prefix + "'x'"`):

| prefix | tokens | `compile` |
|---|---|---|
| `` (none), `r R b B u U` | one `STRING` | OK |
| `rb rB Rb RB br bR Br BR` | one `STRING` | OK |
| `f F fr fR Fr FR rf rF Rf RF` | `FSTRING_START`, `FSTRING_MIDDLE`, `FSTRING_END` | OK |
| `ur uR Ur UR ru rU Ru RU` | `NAME 'ur'` + `STRING "'x'"` | `SyntaxError: invalid syntax` |
| `bf fb bu ub fu uf bb rr ff uu` | `NAME` + `STRING` | `SyntaxError: invalid syntax` |
| `rbf fbr bfr` | `NAME` + `STRING` | `SyntaxError: invalid syntax` |

`u` may not follow anything, `b` may not follow anything, `r` may follow `b`,
`f` may follow `r`. Invalid combinations are **not a tokenizer error**: the
prefix decays into a `NAME` and the quote starts a normal string. The
`syntax error` is the parser's (`ur` is a name followed by a string literal,
which is not an expression).

`f{"a"}` is `NAME 'f'`, `OP '{'`, `STRING '"a"'`, `OP '}'`: a prefix only
counts when the quote follows *immediately*.

### 2.2 `STRING` token text

The token runs from the first prefix character through the closing quote, and is
the **verbatim source slice**: prefix, quotes, body, escapes and all. It is not
decoded, not normalised, and may contain newlines.

```text
'a'             STRING "'a'"                    (1,0)-(1,3)
"a"             STRING '"a"'                    (1,0)-(1,3)
''              STRING "''"                     (1,0)-(1,2)
'''a'''         STRING "'''a'''"                (1,0)-(1,7)
""""""          STRING '""""""'                 (1,0)-(1,6)
''''''          STRING "''''''"                 (1,0)-(1,6)
r'a'            STRING "r'a'"                   (1,0)-(1,4)
R'a'            STRING "R'a'"                   (1,0)-(1,4)
b'a'            STRING "b'a'"                   (1,0)-(1,4)
u'a'            STRING "u'a'"                   (1,0)-(1,4)
rb'a'           STRING "rb'a'"                  (1,0)-(1,5)
BR'a'           STRING "BR'a'"                  (1,0)-(1,5)
b'''a'''        STRING "b'''a'''"               (1,0)-(1,8)
b'\xff'         STRING "b'\\xff'"               (1,0)-(1,7)
'\N{BULLET}'    STRING "'\\N{BULLET}'"          (1,0)-(1,12)
```

Docs (current `Doc/library/tokenize.rst`; the described behaviour matches the
3.12 measurement above): "For `STRING` tokens, this includes the quotes, any
prefix, and escape sequences, without evaluating them."

### 2.3 Adjacent concatenation

Each literal is a separate `STRING` token. There is no merge in the token
stream; the parser folds adjacent literals.

```text
'a' 'b'         STRING "'a'" (1,0)-(1,3)   STRING "'b'" (1,4)-(1,7)
'a'  'b' 'c'    STRING "'a'" (1,0)-(1,3)   STRING "'b'" (1,5)-(1,8)   STRING "'c'" (1,9)-(1,12)
('a'
 'b')           OP '(' (1,0)-(1,1)  STRING "'a'" (1,1)-(1,4)
                NL '\n' (1,4)-(1,5) STRING "'b'" (2,1)-(2,4)  OP ')' (2,4)-(2,5)
```

`.string` does not include the whitespace between literals; positions do.

### 2.4 Multi-line and escaped-newline bodies

```text
'''\nxyz\n'''   STRING "'''\nxyz\n'''"          (1,0)-(3,3)
'''\n'''        STRING "'''\n'''"               (1,0)-(2,3)
'a\<newline>b'  STRING "'a\\\nb'"               (1,0)-(2,2)
'a\<newline>\<newline>b'
                STRING "'a\\\n\\\nb'"           (1,0)-(3,2)
```

The escaped newline is kept verbatim in the token text and the literal's end is
on the following line. There is no `NL`/`NEWLINE` token for a newline that is
inside a string continuation.

Raw strings end where the quote is not preceded by a backslash **counted
naively left to right** — `tokenizer.c` skips exactly one character after each
`\` (and one more if that character is `\r`), regardless of "raw" meaning:

```text
r'a\\'          STRING "r'a\\\\'"               (1,0)-(1,6)     # source r'a\\'
r'a\\\'         TokenError('unterminated string literal (detected at line 1)', (1, 1))
r'''a\'''       TokenError('EOF in multi-line string', (1, 1))
```

So a raw string may not end in an odd number of backslashes; the trailing quote
is "escaped" even though raw strings do not process escapes. This is a scanner
rule, not an escape rule.

### 2.5 Bytes with non-ASCII

`tokenize` does not care; `compile` rejects literal non-ASCII bytes:

```text
b'é'            STRING "b'é'"                   (1,0)-(1,4)     tokenize OK
compile: SyntaxError: bytes can only contain ASCII literal characters
         lineno=1 offset=1 end_lineno=1 end_offset=5   (span covers the literal)
b'\xff'         STRING "b'\\xff'"               (1,0)-(1,7)     compile OK, value b'\xff'
b'\x80'         STRING "b'\\x80'"               (1,0)-(1,7)     compile OK, value b'\x80'
```

The check is on raw non-ASCII characters, not on escapes.

### 2.6 Unterminated strings

`tokenize` maps CPython's "unterminated triple-quoted string literal" to
`EOF in multi-line string` (`_transform_msg` in `tokenize.py`); `compile` keeps
the original wording. Both report the position of the **opening quote**.

| source | `tokenize` | `compile` |
|---|---|---|
| `'a` | `TokenError('unterminated string literal (detected at line 1)', (1, 1))` | same text, but `SyntaxError`, offset 1, end_offset 1 |
| `"abc` | same as above | same |
| `'` | `TokenError('unterminated string literal (detected at line 1)', (1, 1))` | same |
| `'\n'` (real newline inside quotes) | `TokenError('unterminated string literal (detected at line 1)', (1, 1))` | same |
| `'a\'` | `TokenError('unterminated string literal (detected at line 1)', (1, 1))` | same |
| `'''abc` | `TokenError('EOF in multi-line string', (1, 1))` | `SyntaxError: unterminated triple-quoted string literal (detected at line 1)`, offset 1 |
| `'''a''` | `TokenError('EOF in multi-line string', (1, 1))` | same triple-quoted message |
| `'''a''''` | `TokenError('unterminated string literal (detected at line 1)', (1, 8))` **after** emitting `STRING "'''a'''" (1,0)-(1,7)` | `SyntaxError: unterminated string literal (detected at line 1)`, offset 8, end_offset 8 |
| `rb'abc` | `TokenError('unterminated string literal (detected at line 1)', (1, 1))` | — |
| `'''''` | `TokenError('EOF in multi-line string', (1, 1))` | — |

`'''a''''` is the interesting one: the tokenizer succeeds on the first seven
characters, then fails on the leftover `'`. Error recovery in Scute must not
assume the failure is at the start of the literal.

---

## 3. Escape processing

Division of labour in 3.12:

- The **tokenizer** does not decode or validate escapes in `STRING` bodies, and
  only uses backslashes to find the closing quote.
- The **compiler** (string decoding during AST construction) decodes escapes,
  emits `SyntaxWarning` for invalid ones (`Doc/whatsnew/3.12.rst`, gh-98401:
  3.12 changed these from `DeprecationWarning` to `SyntaxWarning`), and raises
  `SyntaxError` for malformed numeric/name escapes.
- One exception, in f-string literal parts only: the tokenizer itself emits a
  `SyntaxWarning` for `\{` and `\}` (§4.4).

### 3.1 Valid escapes in 3.12 (measured with `ast.literal_eval`)

| escape | result | warning |
|---|---|---|
| `\\` | `\` | — |
| `\'` `\"` | `'` `"` | — |
| `\a \b \f \n \r \t \v` | `\x07 \x08 \x0c \n \r \t \x0b` | — |
| `\<newline>` | nothing (line continuation) | — |
| `\ooo` (1–3 octal digits) | the code point | warning if value > 0o377 |
| `\xhh` | the code point | — |
| `\uxxxx` | the code point | — |
| `\Uxxxxxxxx` | the code point | — |
| `\N{NAME}` | the code point | — |

Measured extras: `'\0'` and `'\00'` and `'\000'` → `'\x00'`; `'\0000'` →
`'\x000'`; `'\7'` → `'\x07'`; `'\101'` → `'A'`; `'\777'` → `'ǿ'` **with**
`SyntaxWarning: invalid octal escape sequence '\777'`; `'\400'` → `'Ā'` with the
same warning. So octal values up to 0o777 are accepted with a warning above
0o377, not rejected.

### 3.2 Invalid escapes: warning, not error (text strings)

| source | value | diagnostic |
|---|---|---|
| `'\q'` `'\z'` `'\8'` `'\9'` `'\o123'` | `'\\q'` etc. (backslash kept) | `SyntaxWarning: invalid escape sequence '\q'` |
| `'\ '` (backslash space) | `'\\ '` | `SyntaxWarning: invalid escape sequence '\ '` |
| `'\<tab>'` | `'\\\t'` | `SyntaxWarning: invalid escape sequence '\<tab>'` |
| `'\400'`, `'\777'` | `'Ā'`, `'ǿ'` | `SyntaxWarning: invalid octal escape sequence '\400'` |

The warning is emitted **twice** internally per `compile()` call (observed with
`warnings.simplefilter("always")`; the default `default` filter deduplicates by
location, so a user sees one). Do not treat the duplicate as a per-literal
count.

In 3.15.2 the wording was reworded into a longer sentence (measured on
`f'\{x}'`): it still contains `is an invalid escape sequence`, then adds that
such sequences will not work in the future and suggests a raw string or a
doubled backslash. 3.12's form is the short `invalid escape sequence '\{'`.
Scute should pick one canonical wording and document it; matching CPython's
evolving prose is not worth it.

### 3.3 Malformed escapes: `SyntaxError`

```text
'\x'        (unicode error) 'unicodeescape' codec can't decode bytes in position 0-1: truncated \xXX escape
'\x1'       ... position 0-2: truncated \xXX escape
'\xzz'      ... position 0-1: truncated \xXX escape
'\u12'      ... position 0-3: truncated \uXXXX escape
'\u12zz'    ... position 0-3: truncated \uXXXX escape
'\U00110000'... position 0-9: illegal Unicode character
'\N'        ... malformed \N character escape
'\N{}'      ... malformed \N character escape
'\N{NO SUCH}' ... unknown Unicode character name
```

Offsets: `'\x'` → `lineno=1 offset=1 end_offset=5` (the whole literal), unlike
the tokenizer's narrow positions. The message is a `unicode error` string, not
a parser message.

### 3.4 Bytes context

Bytes accept `\\ \' \" \a \b \f \n \r \t \v \ooo \xhh` only. `\u`, `\U`, `\N`
are *invalid escapes*: the backslash is kept, and you get
`SyntaxWarning: invalid escape sequence '\u'` / `'\N'`. Octal above 0o377 wraps
mod 256: `b'\400'` → `b'\x00'`, `b'\777'` → `b'\xff'`, both with
`invalid octal escape sequence`. `b'\x'` is
`(value error) invalid \x escape at position 0`.

### 3.5 Raw context

`r'\q'`, `rb'\x'`, `rf'\q'` produce no warning, no error; the backslash is a
literal character. A raw string still cannot end in an odd number of
backslashes (§2.4).

### 3.6 f-string literal parts

`tokenize` leaves escapes undecoded in `FSTRING_MIDDLE` (§4.3) and does not warn
except for `\{`/`\}`. The parser decodes them, so
`f'a\tb'` → `Constant('a\tb')`, `f'\x41'` → `'A'`, `f'\u00e9'` → `'é'`,
`f'\N{BULLET}'` → `'•'`, and `f'\x'` is
`SyntaxError: (unicode error) … truncated \xXX escape` at offset 5.

---

## 4. F-strings (PEP 701, 3.12 tokenizer)

### 4.1 Token-stream shape

An f-string is four kinds of token:

- `FSTRING_START` — prefix letters + opening quote(s): `"f'"`, `"F'''"`,
  `"rf'"`, `"Rf'''"`.
- `FSTRING_MIDDLE` — literal text between fields, one token per contiguous
  chunk (chunks can be empty; §4.3).
- normal tokens (`OP`, `NAME`, `NUMBER`, `STRING`, `COMMENT`, `NL`, nested
  `FSTRING_*`) for the replacement-field expression.
- `FSTRING_END` — the closing quote(s): `"'"`, `"'''"`.

```text
f'abc'
  FSTRING_START  "f'"      (1,0)-(1,2)
  FSTRING_MIDDLE 'abc'     (1,2)-(1,5)
  FSTRING_END    "'"       (1,5)-(1,6)

f'{x}'
  FSTRING_START  "f'"      (1,0)-(1,2)
  OP             '{'       (1,2)-(1,3)
  NAME           'x'       (1,3)-(1,4)
  OP             '}'       (1,4)-(1,5)
  FSTRING_END    "'"       (1,5)-(1,6)

f''
  FSTRING_START  "f'"      (1,0)-(1,2)
  FSTRING_END    "'"       (1,2)-(1,3)
```

`FSTRING_START` ends *after* the opening quote; `FSTRING_END` starts at the
closing quote.

Conversions, format specs, debug `=`:

```text
f'{x!r}'
  FSTRING_START "f'" (1,0)-(1,2)
  OP '{' (1,2)-(1,3)  NAME 'x' (1,3)-(1,4)
  OP '!' (1,4)-(1,5)  NAME 'r' (1,5)-(1,6)
  OP '}' (1,6)-(1,7)  FSTRING_END "'" (1,7)-(1,8)

f'{x:>10}'
  OP '{' (1,2)-(1,3)  NAME 'x' (1,3)-(1,4)  OP ':' (1,4)-(1,5)
  FSTRING_MIDDLE '>10' (1,5)-(1,8)  OP '}' (1,8)-(1,9)

f'{x:{w}}'                       # nested format-spec field
  OP '{' (1,2)-(1,3)  NAME 'x' (1,3)-(1,4)  OP ':' (1,4)-(1,5)
  OP '{' (1,5)-(1,6)  NAME 'w' (1,6)-(1,7)  OP '}' (1,7)-(1,8)
  FSTRING_MIDDLE '' (1,8)-(1,8)            # note: empty middle
  OP '}' (1,8)-(1,9)

f'{x=}'
  OP '{' (1,2)-(1,3)  NAME 'x' (1,3)-(1,4)  OP '=' (1,4)-(1,5)  OP '}' (1,5)-(1,6)
```

Converting `!` and spec `:` are **not** separate token types; they are `OP`
tokens whose *position in the field* the parser interprets. `!` inside a format
spec is plain text: `f'{x:!r}'` → `FSTRING_MIDDLE '!r' (1,5)-(1,7)`.

### 4.2 Where `FSTRING_MIDDLE` text comes from

The C tokenizer scans the literal part directly from the source buffer. The
token text is:

> **raw source characters, with `{{` collapsed to `{` and `}}` collapsed to
> `}`; escape sequences are not decoded.**

Verified:

```text
f'a\tb'          FSTRING_MIDDLE 'a\\tb'   (1,2)-(1,6)   # text is a, \, t, b
f'a\nb{x}c'      FSTRING_MIDDLE 'a\\nb'   (1,2)-(1,6)
f'\N{BULLET}'    FSTRING_MIDDLE '\\N{BULLET}' (1,2)-(1,12)
f'{x:\n}'        FSTRING_MIDDLE '\\n'     (1,5)-(1,7)   # format spec too
f'{1}\q'         FSTRING_MIDDLE '\\q'     (1,5)-(1,7)
```

The current (3.15/main) docs state the brace part explicitly: "In
`FSTRING_MIDDLE` … tokens, doubled braces are replaced by single braces." The
3.12 docs do not describe the `string` field in that detail; the observation
above is the measurement.

Decoding happens later: `ast.parse("f'\\N{BULLET}'")` → `Constant('•')`.
Scute's lexer should do the same (keep raw text, let the AST builder/evaluator
decode) or it will lose the byte-for-byte source mapping that the rest of the
pipeline needs.

### 4.3 Chunking rule: a `FSTRING_MIDDLE` is flushed after every doubled brace

Observed, and explained by `tok_get_fstring_mode` returning a token as soon as a
`{{` or `}}` pair is consumed (the second brace is not part of the token):

```text
f'{{}}'       FSTRING_MIDDLE '{' (1,2)-(1,3)   FSTRING_MIDDLE '}' (1,4)-(1,5)
f'{{x}}'      FSTRING_MIDDLE '{' (1,2)-(1,3)   FSTRING_MIDDLE 'x}' (1,4)-(1,6)
f'a{{b}}c'    FSTRING_MIDDLE 'a{' (1,2)-(1,4)  FSTRING_MIDDLE 'b}' (1,5)-(1,7)
              FSTRING_MIDDLE 'c' (1,8)-(1,9)
f'{{{{'       FSTRING_MIDDLE '{' (1,2)-(1,3)   FSTRING_MIDDLE '{' (1,4)-(1,5)
f'\q{{}}'     FSTRING_MIDDLE '\\q{' (1,2)-(1,5) FSTRING_MIDDLE '}' (1,6)-(1,7)
f'{{{x}}}'    FSTRING_MIDDLE '{' (1,2)-(1,3)  OP '{' (1,4)-(1,5)  NAME 'x' (1,5)-(1,6)
              OP '}' (1,6)-(1,7)  FSTRING_MIDDLE '}' (1,7)-(1,8)
f'}}{{a}}'    FSTRING_MIDDLE '}' (1,2)-(1,3)  FSTRING_MIDDLE '{' (1,4)-(1,5)
              FSTRING_MIDDLE 'a}' (1,6)-(1,8)
```

**Position quirk.** `FSTRING_MIDDLE.end` is computed by advancing from `start`
by the length of the *emitted text*, so the end is one column short for every
collapsed pair in that chunk (the drift accumulates when a chunk spans lines).
The chunk `'a{'` in `f'a{{b}}c'` is reported as `(1,2)-(1,4)`, although the
source it stands for (`a{{`) occupies columns 2–4 and ends at column 5.
`untokenize` compensates by counting `{{`/`}}` in the escaped text on the last
line only (`tokenize.py`, `Untokenizer.compat`). Scute has a choice: replicate
the quirk (safe for diffing against `tokenize`) or emit true source spans
(safer for diagnostics). Decide once, document it in `docs/COMPATIBILITY.md`
when the first divergence lands.

Empty middles also occur, and are observable:

```text
f'{x:}'        … OP ':' (1,4)-(1,5)  FSTRING_MIDDLE '' (1,5)-(1,5)  OP '}' (1,5)-(1,6)
f'{x:{w}}'     … OP '}' (1,7)-(1,8)  FSTRING_MIDDLE '' (1,8)-(1,8)  OP '}' (1,8)-(1,9)
f'{x:{y}{z}}'  … OP '}' (1,10)-(1,11) FSTRING_MIDDLE '' (1,11)-(1,11) OP '}' (1,11)-(1,12)
```

Rule of thumb: after `FSTRING_START`, after a field's closing `}`, and after a
`:` that opens a format spec, the scanner collects literal text and emits one
`FSTRING_MIDDLE` — possibly empty — when it hits `{`, `}`, `}}`/`{{`, or the
end of the f-string; but it emits **no** trailing empty middle when the next
thing is the closing quote. That is why `f'{x}'` has no empty middle but
`f'{x:}'` does.

### 4.4 `\N{...}` and `\{` / `\}` in literal parts

The tokenizer knows two things about backslashes in f-string literal parts
(`tok_get_fstring_mode`, `case '\\'`):

1. If the character after `\` is `{` or `}`, and the f-string is not raw, it
   emits `SyntaxWarning: invalid escape sequence '\{'` (or `'\}'`) **at
   tokenize time** — the only escape diagnostics `tokenize` ever produces. It
   then backs up and lets the next iteration treat the brace normally. So
   `\{` does **not** escape the brace:

   ```text
   f'\{x}'    FSTRING_MIDDLE '\\' (1,2)-(1,3)   OP '{' (1,3)-(1,4)  NAME 'x' (1,4)-(1,5)  OP '}' (1,5)-(1,6)
   f'\{{'     FSTRING_MIDDLE '\\{' (1,2)-(1,4)  FSTRING_END "'" (1,5)-(1,6)
   f'\{'      TokenError("f-string: expecting '}'", (1, 5))
   f'\}'      TokenError("f-string: single '}' is not allowed", (1, 4))
              (compile: SyntaxError "f-string: single '}' is not allowed", offset 4)
   ```

   Note the last two: **`f'\}'` is a syntax error in 3.12**, with an
   `invalid escape sequence '\}'` warning first. Whether it was accepted before
   3.12 is unverified here; it is a PEP 701-era behaviour change to record in
   `docs/COMPATIBILITY.md` if Scute ever needs the old form.

2. If the character after `\` is `N` and the next is `{`, a flag is set and the
   continuing scan swallows the next `}` *inside the same middle token*. That
   is the whole `\N{...}` support: the name is not validated by the tokenizer,
   braces are preserved verbatim, and the special case only holds while the
   scan stays in literal mode.

   ```text
   f'\N{BULLET}'      FSTRING_MIDDLE '\\N{BULLET}' (1,2)-(1,12)
   f'\N{}'            FSTRING_MIDDLE '\\N{}'       (1,2)-(1,6)
   f'\N{'             FSTRING_MIDDLE '\\N{'        (1,2)-(1,5)
                      # tokenize OK; compile: (unicode error) … malformed \N character escape, offset 6
   f'\N{a{b}c}'       FSTRING_MIDDLE '\\N{a' (1,2)-(1,6)  OP '{' (1,6)-(1,7)
                      NAME 'b' (1,7)-(1,8)  OP '}' (1,8)-(1,9)  FSTRING_MIDDLE 'c' (1,9)-(1,10)
                      then TokenError("f-string: single '}' is not allowed", (1, 11))
   f'\n{A}'           FSTRING_MIDDLE '\\n' (1,2)-(1,4)  OP '{' (1,4)-(1,5)  … field A …
   f'\q{A}'           FSTRING_MIDDLE '\\q' (1,2)-(1,4)  OP '{' (1,4)-(1,5)  … field A …
   ```

   `f'\N{a{b}c}'` is the interesting one: the `{` inside the would-be name ends
   literal mode and starts a field, and after the field the leftover `}` is a
   single `}` error. So `\N{` is *not* a bracket-matching construct; it is a
   10-line special case. Scute can implement it exactly: on `\N{`, set a flag
   for the current literal chunk; the next `}` in that chunk is text, not a
   field terminator.

   `f'\N{BULLET}'` tokenizes to a single middle token
   `FSTRING_MIDDLE '\N{BULLET}' (1,2)-(1,12)`; name validation happens later
   (the value is `'•'` after the parser decodes it).

Raw f-strings: no warning for `\{`/`\}`, and the `\N` special case is skipped
(`current_tok->f_string_raw`), so `rf'\N{A}'` treats `{A}` as a field. Verified
only for the raw-no-warning part; the raw-`\N`-field interaction is derived
from `tokenizer.c`, marked unverified by direct dump.

### 4.5 Nested quotes and nested f-strings (PEP 701)

Same quote character inside the field is fine, because the field's expression is
scanned in normal mode with the f-string mode stacked:

```text
f'{"a"}'
  FSTRING_START "f'" (1,0)-(1,2)   OP '{' (1,2)-(1,3)   STRING '"a"' (1,3)-(1,6)
  OP '}' (1,6)-(1,7)   FSTRING_END "'" (1,7)-(1,8)

f'{'a'}'
  FSTRING_START "f'" (1,0)-(1,2)   OP '{' (1,2)-(1,3)   STRING "'a'" (1,3)-(1,6)
  OP '}' (1,6)-(1,7)   FSTRING_END "'" (1,7)-(1,8)

f'{'a' if x else 'b'}'
  STRING "'a'" (1,3)-(1,6)  NAME 'if' (1,7)-(1,9)  NAME 'x' (1,10)-(1,11)
  NAME 'else' (1,12)-(1,16)  STRING "'b'" (1,17)-(1,20)

f'{f'{y}'}'
  FSTRING_START "f'" (1,0)-(1,2)  OP '{' (1,2)-(1,3)
  FSTRING_START "f'" (1,3)-(1,5)  OP '{' (1,5)-(1,6)  NAME 'y' (1,6)-(1,7)
  OP '}' (1,7)-(1,8)  FSTRING_END "'" (1,8)-(1,9)
  OP '}' (1,9)-(1,10) FSTRING_END "'" (1,10)-(1,11)
```

Nested f-strings nest up to a fixed depth (`MAXFSTRINGLEVEL`); beyond it 3.12
raises `too many nested f-strings`. The numeric limit was not measured.

### 4.6 Multi-line f-strings and multi-line expressions

```text
f'''line1\n{x}\nline3'''
  FSTRING_START "f'''" (1,0)-(1,4)
  FSTRING_MIDDLE 'line1\n' (1,4)-(2,0)
  OP '{' (2,0)-(2,1)  NAME 'x' (2,1)-(2,2)  OP '}' (2,2)-(2,3)
  FSTRING_MIDDLE '\nline3' (2,3)-(3,5)
  FSTRING_END "'''" (3,5)-(3,8)

f'''\n  {x}\n'''
  FSTRING_MIDDLE '\n  ' (1,4)-(2,2)   OP '{' (2,2)-(2,3)  NAME 'x' (2,3)-(2,4)
  OP '}' (2,4)-(2,5)   FSTRING_MIDDLE '\n' (2,5)-(3,0)   FSTRING_END "'''" (3,0)-(3,3)

f'''{x\n\n}y'''
  OP '{' (1,4)-(1,5)  NAME 'x' (1,5)-(1,6)
  NL '\n' (1,6)-(1,7)  NL '\n' (2,0)-(2,1)
  OP '}' (3,0)-(3,1)  FSTRING_MIDDLE 'y' (3,1)-(3,2)
```

Newlines inside a single-quoted f-string are an error
(`unterminated f-string literal (detected at line 1)`), same as a single-quoted
string. Inside triple quotes they are literal text and end up in
`FSTRING_MIDDLE`.

A line continuation inside the *expression* part works and produces no token:

```text
f'{x + \<newline> 1}'
  OP '{' (1,2)-(1,3)  NAME 'x' (1,3)-(1,4)  OP '+' (1,5)-(1,6)
  NUMBER '1' (2,1)-(2,2)  OP '}' (2,2)-(2,3)
```

A multi-line string literal inside the expression keeps its own `STRING` token
spanning lines:

```text
f'''{"""a\nb"""}"""'''
  STRING '"""a\nb"""' (1,5)-(2,4)  OP '}' (2,4)-(2,5)  FSTRING_MIDDLE '"""' (2,5)-(2,8)
  FSTRING_END "'''" (2,8)-(2,11)
```

### 4.7 Comments inside fields (allowed in 3.12)

`#` inside an expression part is a real `COMMENT` token, running to end of line.
It is only usable if the expression is multi-line (i.e. inside a triple-quoted
f-string), because otherwise it swallows the closing brace and the quotes.

```text
f'{x # comment\n}'
  FSTRING_START "f'" (1,0)-(1,2)  OP '{' (1,2)-(1,3)  NAME 'x' (1,3)-(1,4)
  COMMENT '# comment' (1,5)-(1,14)  NL '\n' (1,14)-(1,15)
  OP '}' (2,0)-(2,1)  FSTRING_END "'" (2,1)-(2,2)          # compile OK

f'''{\n # c\n x\n}'''
  OP '{' (1,4)-(1,5)  NL '\n' (1,5)-(1,6)
  COMMENT '# c' (2,1)-(2,4)  NL '\n' (2,4)-(2,5)
  NAME 'x' (3,1)-(3,2)  NL '\n' (3,2)-(3,3)
  OP '}' (4,0)-(4,1)  FSTRING_END "'''" (4,1)-(4,4)

f'''{x # c}'''
  NAME 'x' (1,5)-(1,6)  COMMENT '# c}''' (1,7)-(1,14)  NL '' (1,14)-(1,15)
  then TokenError('unexpected EOF in multi-line statement', (1, 15))
```

A `#` in a **format spec** is text, not a comment: `f'{x:#x}'` →
`FSTRING_MIDDLE '#x' (1,5)-(1,7)`.

### 4.8 `=` debug fields

The token stream contains just `OP '='` at the `=` position. The debug text
("x = ") is **not** a token: CPython's C tokenizer records the raw expression
buffer as token metadata on the token that ends the expression (`}`/`:`/`!`),
and `tokenize` discards it (`TokenInfo` has no metadata field). The parser
reconstructs the constant prefix from that buffer, stripping `#` comments:

```text
f'{x=}'         → Constant 'x='                       (prefix = source between { and =, inclusive)
f'{x = }'       → Constant 'x = '
f'{x  =  }'     → Constant 'x  =  '
f'{x + y = }'   → Constant 'x + y = '
f'''{x # c\n=}''' → Constant 'x \n='                   # "# c" removed, newline kept
```

Tokens for the spaced forms keep the exact `=` position:

```text
f'{x = }'    OP '{' (1,2)-(1,3)  NAME 'x' (1,3)-(1,4)  OP '=' (1,5)-(1,6)  OP '}' (1,7)-(1,8)
```

So Scute can recover the debug prefix as `source[after '{' .. through '=']`
with comments removed; no token-level information is lost by not having the
metadata. The conversion defaults to `!r` for a debug field:
`f'{x=}'` → `FormattedValue(conversion=114)`, i.e. `repr`.

### 4.9 Format-spec mode is a distinct scanning mode

After the `:` that opens a format spec (at field-nesting depth 0), the tokenizer
switches back to literal scanning but with different rules:

- `{` **always** starts a nested replacement field, even `{{`
  (`if (peek != '{' || in_format_spec)`). There is **no brace-doubling escape
  inside a spec**, and this is observable in the AST, not just the token dump:
  `f'{5:{{}}}'` parses to
  `format_spec=JoinedStr([FormattedValue(Dict(keys=[], values=[]))])` — the
  spec is one nested field whose expression is the empty dict `{}`, which at
  runtime gives `ValueError: Invalid format specifier '{}'`.
- `}` always closes the field (the `}}` collapse is skipped when
  `in_format_spec`).
- `#`, `!`, `=`, `%`, `.` are plain text.

```text
f'{x:{{}}}'   OP ':' (1,4)-(1,5)  FSTRING_MIDDLE '' (1,5)-(1,5)
              OP '{' (1,5)-(1,6)  OP '{' (1,6)-(1,7)  OP '}' (1,7)-(1,8)
              OP '}' (1,8)-(1,9)  FSTRING_MIDDLE '' (1,9)-(1,9)  OP '}' (1,9)-(1,10)
              # nested field (5..9) with expression "{}", then the outer field close

f'{x:}}}'     OP ':' (1,4)-(1,5)  FSTRING_MIDDLE '' (1,5)-(1,5)  OP '}' (1,5)-(1,6)
              FSTRING_MIDDLE '}' (1,6)-(1,7)  FSTRING_END "'" (1,8)-(1,9)
              # valid: close field, then literal "}}"

f'{x:}}'      … OP '}' (1,5)-(1,6)  FSTRING_MIDDLE '' (1,6)-(1,6)
              TokenError("f-string: single '}' is not allowed", (1, 7))
```

Nested spec fields and their empty middles:

```text
f'{x:{y}}'
  OP '{' (1,2)-(1,3)  NAME 'x' (1,3)-(1,4)  OP ':' (1,4)-(1,5)
  OP '{' (1,5)-(1,6)  NAME 'y' (1,6)-(1,7)  OP '}' (1,7)-(1,8)
  FSTRING_MIDDLE '' (1,8)-(1,8)  OP '}' (1,8)-(1,9)

f'{x: {y} }'
  OP ':' (1,4)-(1,5)  FSTRING_MIDDLE ' ' (1,5)-(1,6)
  OP '{' (1,6)-(1,7)  NAME 'y' (1,7)-(1,8)  OP '}' (1,8)-(1,9)
  FSTRING_MIDDLE ' ' (1,9)-(1,10)  OP '}' (1,10)-(1,11)

f'{x:{y:{z}}}'      # spec nesting; two empty middles at the end
  … OP '}' (1,10)-(1,11)  FSTRING_MIDDLE '' (1,11)-(1,11)  OP '}' (1,11)-(1,12)
  FSTRING_MIDDLE '' (1,12)-(1,12)  OP '}' (1,12)-(1,13)
  FSTRING_END "'" (1,13)-(1,14)
```

### 4.10 `{` in the expression part is just a bracket

Inside the field expression, `{`/`}` are ordinary bracket tokens and must be
balanced: `f'{ {x, y} }'` → `OP '{'` (field) at 2, `OP '{'` (set/dict) at 4,
… `OP '}'` at 9 closes the dict, `OP '}'` at 11 closes the field. Columns 3 and
10 (the spaces) produce no token, and no `FSTRING_MIDDLE` is emitted inside an
expression.

`f'{}'` → `OP '{' (1,2)-(1,3)` + `OP '}' (1,3)-(1,4)`; compile:
`SyntaxError: f-string: valid expression required before '}'`, offset 4.

### 4.11 Invalid f-strings

`tokenize` and `compile` produce different messages for the same broken input,
because the parser re-reports some tokenizer failures.

| source | `tokenize` | `compile` |
|---|---|---|
| `f'{}'` | tokens OK (`OP '{'`, `OP '}'`) | `f-string: valid expression required before '}'`, offset 4 |
| `f'{x!}'` | tokens OK | `f-string: missing conversion character`, offset 6 |
| `f'{x!q}'` | tokens OK | `f-string: invalid conversion character 'q': expected 's', 'r', or 'a'`, offset 6 |
| `f'{x!rr}'` | tokens OK | same, quoting `'rr'`, offset 6, end_offset 8 |
| `f'{x!r!s}'` | tokens OK | `f-string: expecting ':' or '}'`, offset 7 |
| `f'{x=!=}'` | tokens OK | `f-string: expecting '!', or ':', or '}'`, offset 6, end_offset 8 |
| `f'{x:{}}'` | tokens OK | `f-string: valid expression required before '}'`, offset 7 |
| `f'{lambda x: x}'` | `NAME lambda`; `:` switches to spec; `FSTRING_MIDDLE ' x'` | `f-string: lambda expressions are not allowed without parentheses`, offset 4, end_offset 13 |
| `f'{(lambda x: x)(1)}'` | normal tokens | OK |
| `f'}'` | `FSTRING_MIDDLE '' (1,2)-(1,2)` then `TokenError("f-string: single '}' is not allowed", (1, 3))` | same message as `SyntaxError`, offset 3 |
| `f'{'` | `TokenError("f-string: expecting '}'", (1, 4))` | `f-string: expecting '}'`, offset 4 |
| `f'{x'` | `TokenError("f-string: expecting '}'", (1, 5))` after `FSTRING_START`, `OP '{'`, `NAME 'x'` | `'{' was never closed`, offset 3, end_offset 0 |
| `f'{x!r'` | `TokenError("f-string: expecting '}'", (1, 6))` | `'{' was never closed`, offset 3 |
| `f'{x:` | `TokenError('unexpected EOF in multi-line statement', (1, 6))` | `'{' was never closed`, offset 3 |
| `f'{x # comment}'` | comment eats braces; `TokenError('unexpected EOF in multi-line statement', (1, 17))` | `'{' was never closed`, offset 3 |
| `f'{x:{{}}'` | tokens, then `TokenError('unexpected EOF in multi-line statement', (1, 0))` | `f-string: expecting '}', or format specs`, offset 10 |
| `f'{x}` (missing closing quote) | `TokenError('unterminated f-string literal (detected at line 1)', (1, 1))` | same, offset 1 |
| `f'{x}` + newline + `'` (raw newline inside a single-quoted f-string) | tokens up to `OP '}'`, then `TokenError('unterminated f-string literal (detected at line 1)', (1, 1))` | same, offset 1 |
| `f'''abc` | `TokenError('unterminated triple-quoted f-string literal (detected at line 1)', (1, 1))` after `FSTRING_START` | same, offset 1 |
| `f'abc` | `TokenError('unterminated f-string literal (detected at line 1)', (1, 1))` | same, offset 1 |
| `f'\x'` | tokens OK (`FSTRING_MIDDLE '\\x'`) | `(unicode error) … truncated \xXX escape`, offset 5 |
| `f'\N{NO SUCH}'` | tokens OK | `(unicode error) … unknown Unicode character name`, offset 14 |
| `f'\N{}'` | tokens OK | `(unicode error) … malformed \N character escape`, offset 7 |
| `f'\}'` | warning, then `TokenError("f-string: single '}' is not allowed", (1, 4))` | same message, offset 4 |

A raw newline inside a single-quoted f-string is reported at the **opening
quote**, not at the newline, and after the tokens that were already produced.
The same is true of an ordinary single-quoted string (§2.6): the error position
is always the start of the literal, but the token list may already be
non-empty.

---

## 5. Positions of tokens inside f-strings

**Answer for 3.12.16: absolute source positions, not offsets relative to the
f-string.** Verified in these shapes, all correct absolute:

| source | token | start |
|---|---|---|
| `f'{x}'` | `NAME 'x'` | (1,3) |
| `x = f'{y}'` | `NAME 'y'` | (1,7) |
| `x = (\n    f'{a}'\n)` | `OP '{'` | (2,6) |
| `def g():\n    return f'{a}'` | `OP '{'` | (2,13) |
| `q = f'''\n    {a}\n'''` | `OP '{'` | (2,4) |
| `r = [\n f'''\n  {a}\n ''']` | `NAME 'a'` | (3,3) |
| `f'''a\nb{x}c\nd'''` | `OP '{'` | (2,1) |
| `\tf'{a}'` | `OP '{'` | (1,3) |

The same corpus (the f-string and position cases in this note) run under
3.15.2 produced byte-identical output (`diff` on the full dumps was empty), so
no 3.12→3.15 change was observed. **3.13 and 3.14 were not installed locally;
treat "no change in 3.13/3.14" as unverified.**

Position quirks that *are* real and do not go away:

1. `FSTRING_MIDDLE.end` is text-length-derived, so it drifts left by one per
   collapsed `{{`/`}}` (§4.3).
2. Empty `FSTRING_MIDDLE` tokens have `start == end` and appear in the stream.
3. `TokenError` positions are 1-based SyntaxError offsets (§0.3).
4. The implicit end-of-input `NEWLINE` has an empty string and an end column one
   past the source: `"123"` → `NEWLINE '' (1,3)-(1,4)`. The 3.15 docs state this
   explicitly ("can have an end column one beyond the source text"); 3.12.16
   behaves the same.
5. Historical: 3.12.0/3.12.1 computed wrong end offsets for multi-line tokens
   following non-ASCII text (gh-112943, fixed in 3.12.2 and 3.13; verified by
   the issue and the 3.12.2 change, not reproducible on 3.12.16). Pin the oracle
   version in the conformance harness.
6. `untokenize` has a separate bug with `f'\N{...}'` (gh-115154): it bumps the
   end column for the braces it thinks it must double. That is an `untokenize`
   defect, not a `tokenize` one; do not copy that logic.

---

## 6. Comments

- A comment token's text is the source slice starting at `#`, including the
  `#`, excluding the newline. `COMMENT` is only produced with
  `extra_tokens=True` (i.e. by `tokenize`), never by `compile`'s internal stream.
- The newline after a comment-only line is `NL`; after code it is `NEWLINE`.
  A comment on a line by itself, inside brackets, or inside an f-string field
  never terminates a logical line.

```text
# hello\nx=1\n
  COMMENT '# hello' (1,0)-(1,7)   NL '\n' (1,7)-(1,8)
  NAME 'x' (2,0)-(2,1) … NEWLINE '\n' (2,3)-(2,4)

x=1 # trailing\n
  … NUMBER '1' (1,2)-(1,3)  COMMENT '# trailing' (1,4)-(1,14)  NEWLINE '\n' (1,14)-(1,15)

#\n
  COMMENT '#' (1,0)-(1,1)   NL '\n' (1,1)-(1,2)

x=1\n\n# c\ny=2\n
  … NEWLINE '\n' (1,3)-(1,4)   NL '\n' (2,0)-(2,1)
  COMMENT '# c' (3,0)-(3,3)    NL '\n' (3,3)-(3,4)

x = 1  # héllo\n
  COMMENT '# héllo' (1,7)-(1,14)        # columns count code points
```

- No comment token for `#` inside a string body, or inside a format spec
  (§4.7).
- Type comments are plain `COMMENT` tokens:
  `x = 1  # type: int` → `COMMENT '# type: int' (1,7)-(1,18)`;
  `def f(a):  # type: (int) -> int` → `COMMENT '# type: (int) -> int' (1,11)-(1,31)`.
  `tokenize` never emits `TYPE_COMMENT`.

---

## 7. Soft keywords

`tokenize` has no soft-keyword concept. `match`, `case`, `type` and `_` are
plain `NAME` tokens, exactly like `matchcase`, and the tokenizer gives no hint
about whether they are in keyword position:

```text
match x:\n    case 1:\n        pass\n
  NAME 'match' (1,0)-(1,5)  NAME 'x' (1,6)-(1,7)  OP ':' (1,7)-(1,8)
  INDENT '    ' (2,0)-(2,4)  NAME 'case' (2,4)-(2,8)  NUMBER '1' (2,9)-(2,10) …

type X = int
  NAME 'type' (1,0)-(1,4)  NAME 'X' (1,5)-(1,6)  OP '=' (1,7)-(1,8)  NAME 'int' (1,9)-(1,12)

match, case, type, _ = 1, 2, 3, 4
  NAME 'match' (1,0)-(1,5)  OP ',' (1,5)-(1,6)  NAME 'case' (1,7)-(1,11) …
  NAME '_' (1,19)-(1,20)   # '_' is just a NAME; dunder names likewise

matchcase = 1
  NAME 'matchcase' (1,0)-(1,9)      # one identifier

match(x)
  NAME 'match' (1,0)-(1,5)  OP '(' (1,5)-(1,6) …    # indistinguishable from a call
```

Consequence: the `match`/`case`/`type` decision is purely syntactic and belongs
in `internal/parser`; `internal/lexer` must not tag them. The lexer can only
hand the parser a `NAME` whose text is `match`, and the parser decides whether
it is a keyword in that position.

Hard keywords are no different at token level: Python has **no** keyword token
type, so `if` is `NAME 'if'`. What makes `if` a keyword is that a fixed table
says so, while `match` is not in that table. `1if 1else 0` shows the tokenizer
deliberately splitting the number so the keyword arrives as a separate `NAME`.

---

## 8. Appendices worth keeping next to the scanner

### 8.1 Indentation and line structure (measured incidentally)

```text
if x:\n\tpass\n     INDENT '\t' (2,0)-(2,1)   NAME 'pass' (2,1)-(2,5)   DEDENT '' (3,0)-(3,0)
if 1:\n\x0c    pass\n  INDENT '\x0c    ' (2,0)-(2,5)   # formfeed kept in INDENT text
x = (1,\n  2)\n     OP ',' (1,6)-(1,7)  NL '\n' (1,7)-(1,8)  NUMBER '2' (2,2)-(2,3)
x=1\r\n             NEWLINE '\r\n' (1,3)-(1,5)                      # with generate_tokens, maxsplit=0
```

Neither `generate_tokens` (str) nor `tokenize` (bytes) rewrites `\r\n` in the
`NEWLINE` token: both emit `NEWLINE '\r\n'` spanning two columns. (The bytes
entry point passes the raw readline to the C tokenizer; only the CLI's `open()`
helper wraps it in a `TextIOWrapper`.) `compile("x=1\r\ny=2")` succeeds, so the
compiler handles CRLF internally.

Scute's `internal/source` already normalises to `\n`; keep it that way so the
lexer never sees `\r`, and note in the lexer that a lone `\r` handed directly to
a scanner is out of contract (`x=1\ry=2` without translation tokenizes as
`OP '\ry'`, a garbage token, not two lines).

`\f` at the start of a line counts as part of the indentation text; `\f` alone
on a line is skipped and produces `NL` at `(2,1)-(2,2)`.

### 8.2 `=` debug reconstruction, exact rule

```text
debug_prefix = source[position just after '{' .. position of '=']
```

with each `#`-to-end-of-line comment removed but its terminating newline kept.
This is what `set_fstring_expr` does to the token metadata and what the AST
constant shows (§4.8).

---

## 9. Implementation checklist for Scute

### 9.1 Scanner (numbers)

1. Emit `NUMBER` with the **verbatim** source slice. Never normalise text; store
   the decoded value separately (or lazily) in the AST.
2. Implement exactly: `0x/0X` hex body, `0o/0O` octal, `0b/0B` binary, each
   accepting `_` only before a valid digit of the base; decimal `digitpart`,
   optional fraction, optional exponent, optional `j/J`.
3. Accept a leading `.`+digit and a trailing `.`; accept `1.e5`.
4. Octal/binary digit violation → specific error
   (`invalid digit '2' in binary literal`). Missing digits after a prefix →
   `invalid hexadecimal/binary/octal literal`. Underscore misuse →
   `invalid decimal literal`, at the offending column.
5. Do **not** implement the "literal glued to identifier" rejection in the
   lexer (CPython tokenize does not). Put it in the parser or a literal
   validation pass, with the `and/else/for/if/in/is/or/not` carve-out as a
   warning rather than an error.
6. Leading zeros are not a lexer error; the whole literal is one `NUMBER`, and
   the "leading zeros in decimal integer literals" diagnostic is a later-stage
   check whose span covers the literal (`007` → offset 1..3).
7. Keep `1j` valid and `1j_` invalid (`invalid imaginary literal`).

### 9.2 Scanner (strings)

1. Recognise prefixes with the four guards in §2.1: `b` first-only, `u`
   first-only, `r` after `b`, `f` after `r`; otherwise stop and emit what has
   been scanned as a `NAME`.
2. `f`-prefixed + quote starts f-string mode; everything else with a quote
   starts a `STRING`.
3. `STRING` text = prefix + quotes + body, raw. No escape decoding, no
   normalisation, newlines included.
4. Quote scanning: `'`/`"`; three in a row → triple; `end_quote_size` counter
   allows `''''''` and rejects `'''''`; inside a body, a backslash skips exactly
   one following character (`\r` counts as the skipped one and the next is also
   skipped), for raw and non-raw alike.
5. Unterminated: report at the opening quote. Use distinct messages for
   single-quote vs triple-quote, mirroring CPython's
   `unterminated string literal (detected at line N)` /
   `unterminated triple-quoted string literal (detected at line N)`.
   Decide once whether to adopt `tokenize`'s `EOF in multi-line string`
   rewording for a "tokenize compatibility" mode.
6. Adjacent literals are separate tokens; concatenation is the parser's job.
7. Non-ASCII bytes in a `b` literal is a compile-stage error
   (`bytes can only contain ASCII literal characters`), not a lexer error.

### 9.3 Escape decoding (post-lexing, string-value construction)

1. Decode `\\ \' \" \a \b \f \n \r \t \v \ooo \xhh \uxxxx \Uxxxxxxxx \N{NAME}`
   and `\<newline>`.
2. Invalid but tolerated: unknown single-character escapes (`\q`, `\z`,
   `\8`, `\9`, backslash-space, `\o`, …), warning
   `invalid escape sequence '\q'`; an octal escape above 0o377, warning
   `invalid octal escape sequence '\777'`. For `str`, the unknown escape keeps
   both characters (backslash included) and an out-of-range octal still
   contributes its code point (0o777 → U+01FF, not wrapped).
3. Malformed: truncated `\x`, `\u`, `\U`; `\U` above 0x10FFFF; malformed or
   unknown `\N{...}` → hard error with a `unicode error`-shaped message.
4. Bytes: only the ASCII escape set; `\u \U \N` degrade to
   invalid-escape warnings; octal wraps mod 256.
5. Raw: no decoding, no warnings (but the raw closing-quote rule still applies).
6. f-strings: decode in the AST builder, not in the lexer (§4.2). `\N{...}` in
   a literal part keeps its braces in the token text.
7. Emit the invalid-escape warning **once per literal** in Scute; CPython emits
   it twice internally and once visibly.

### 9.4 Scanner (f-strings) — state machine

States: `normal`, `fstring_literal(quote, raw, spec_depth)`,
`fstring_field(depth)`, `fstring_spec(depth)`.

1. `f'`/`f"` (and `rf`, `fr`, …) → `FSTRING_START` covering prefix + opening
   quote(s). Push f-string state.
2. In `fstring_literal`:
   - accumulate raw characters;
   - `\` + `{`/`}` → warning `invalid escape sequence`, keep the backslash,
     and let the brace be processed normally (do not consume it as text-only);
   - `\N{` → mark the chunk so the next `}` is text;
   - `{{` → append `{`, emit `FSTRING_MIDDLE` immediately, and resume the literal
     *after* the pair;
   - `}}` → same with `}`;
   - `{` (single) → flush the middle, switch to field mode, emit `OP '{'`;
   - `}` (single) → `f-string: single '}' is not allowed`;
   - closing quote(s) → flush any non-empty middle (no empty trailing middle),
     emit `FSTRING_END`, pop state;
   - EOF / newline in a single-quoted f-string → unterminated f-string at the
     opening quote.
3. In `fstring_field`: scan ordinary tokens (with the enclosing f-string mode
   stacked so inner quotes and nested f-strings work). At expression depth 0,
   `!` (conversion), `:` (format spec), `=` (debug) and `}` (field close) are
   special; `{`/`}` otherwise are ordinary brackets.
4. In `fstring_spec`: literal scanning with no brace doubling; `{` starts a
   nested field at any time; `}` closes the field; `#`/`!`/`=` are text.
5. Emit `FSTRING_MIDDLE` for every flush point, including empty ones, except
   where the next token is the closing quote.
6. `=` debug prefix: record the source span from after `{` to the `=`
   inclusive; strip `#` comments for the value, keep the newline.

### 9.5 Positions

- Absolute `(row, col)`, 0-based columns in code points, 1 column per tab.
- Keep byte ranges in the AST (ADR-0002) and convert to row/col when emitting
  diagnostics; the CPython column convention is what the conformance harness
  will compare, so the conversion must be code points, not bytes.
- Either replicate CPython's `FSTRING_MIDDLE.end` drift or document the
  divergence; do not do it accidentally.
- `TokenError`-style positions are 1-based offsets; keep them out of the same
  type as token starts.
- Implicit end-of-input `NEWLINE`: empty text, end column = start + 1.
- Warn on invalid escapes per literal, with a stable message Scute owns.

### 9.6 Diagnostics table for invalid literals

"Stage" says where Scute should produce the diagnostic; "position" says what it
should point at. CPython's exact offsets for these cases are in §1.3–§4.11.

| input | stage | message | position |
|---|---|---|---|
| `1__0`, `1_`, `1_.5`, `.5_`, `1_e5`, `1.5_`, `1.5__0`, `1e5_` | lexer | `invalid decimal literal` | at the offending `_` / end of digits |
| `1._5`, `1e_5`, `1.5e_5`, `1e`, `1.5e`, `1a`, `1_j` | lexer (number ends, then name) | none at lex; parser: `invalid decimal literal` (except the keyword carve-out → warning) | first char after the literal |
| `1j_` | lexer | `invalid imaginary literal` | after `j` |
| `0x`, `0xG`, `0x_`, `0x__FF`, `0x1_`, `0x1__2` | lexer | `invalid hexadecimal literal` | after the prefix / at the bad `_` |
| `0b`, `0b_`, `0b__1` | lexer | `invalid binary literal` | after the prefix |
| `0b2` | lexer | `invalid digit '2' in binary literal` | at the digit |
| `0o8` | lexer | `invalid digit '8' in octal literal` | at the digit |
| `0o__7`, `0o_` | lexer | `invalid octal literal` | after the prefix |
| `0or 1` | lexer | `invalid octal literal` | after `0o` |
| `007`, `09`, `0_0`(ok), `00`(ok) | parser | leading zeros message (see §1.3) | whole literal |
| `0x1p3`, `0x1.8p3` | lexer/parser | `invalid hexadecimal literal` / `invalid decimal literal` | first char after the numeric part |
| `1e+` | lexer | `invalid decimal literal` | after the sign |
| `1e400` | none | value `inf` | — |
| `'a` | lexer | `unterminated string literal (detected at line N)` | opening quote |
| `'''abc` | lexer | `unterminated triple-quoted string literal (detected at line N)` | opening quote |
| `'''a''''` | lexer | tokenizes `'''a'''`, then `unterminated string literal` | at the stray quote |
| `r'a\'`, `r'''a\'''` | lexer | unterminated string / multi-line | opening quote |
| `b'é'` | parser | `bytes can only contain ASCII literal characters` | whole literal |
| `'\x'`, `'\u12'`, `'\U00110000'`, `'\N'`, `'\N{}'`, `'\N{NO SUCH}'` | value builder | `unicode error` variants (§3.3) | whole literal |
| `'\q'`, `'\8'`, `'\400'` | value builder | `SyntaxWarning: invalid escape sequence '\q'` / `invalid octal escape sequence '\400'` | literal |
| `ur'a'`, `bf'a'`, `rbf'a'` | parser | `invalid syntax` (prefix decays to `NAME` + `STRING`) | — |
| `f'{}'` | parser | `f-string: valid expression required before '}'` | at `}` |
| `f'{x!}'` | parser | `f-string: missing conversion character` | at `}` |
| `f'{x!q}'` | parser | `f-string: invalid conversion character 'q': expected 's', 'r', or 'a'` | at `q` |
| `f'{x!r!s}'` | parser | `f-string: expecting ':' or '}'` | second `!` |
| `f'{x=!=}'` | parser | `f-string: expecting '!', or ':', or '}'` | after `!=` |
| `f'{lambda x: x}'` | parser | `f-string: lambda expressions are not allowed without parentheses` | `lambda` .. `:`? (offset 4..13) |
| `f'}'`, `f'\}'`, `f'{x:}}'` | lexer | `f-string: single '}' is not allowed` | at the `}` |
| `f'{'`, `f'{x'`, `f'{x!r'` | lexer | `f-string: expecting '}'` | at EOF |
| `f'{x` , `f'{x:` | parser | `'{' was never closed` | at `{` |
| `f'abc`, `f'{x}` + newline | lexer | `unterminated f-string literal (detected at line N)` | opening quote |
| `f'''abc` | lexer | `unterminated triple-quoted f-string literal (detected at line N)` | opening quote |
| `f'\{x}'`, `f'\{{'` | lexer | warning `invalid escape sequence '\{'` (field still starts at `{`) | brace |
| `f'\x'`, `f'\N{}'`, `f'\N{NO SUCH}'` | value builder | as in the string rows above | inside the middle |

---

## 10. What is *not* verified here

- **3.13 / 3.14 f-string token positions.** Only 3.12.16 and 3.15.2 were
  available; they agree, but the intermediate releases were not measured. The
  3.15 docs describe absolute source positions; treat any 3.13/3.14 claim as
  unverified until the conformance harness has those interpreters.
- **Pre-3.12 acceptance of `f'\}'`.** 3.12 rejects it; whether 3.11 accepted it
  was not tested here.
- **`MAXFSTRINGLEVEL` / `MAX_EXPR_NESTING` values.** The error strings
  (`too many nested f-strings`, `f-string: expressions nested too deeply`) come
  from `tokenizer.c`, but the numeric limits were not measured.
- **Raw f-strings and `\N{`.** The "raw skips the `\N` special case" rule is
  read from `tokenizer.c`; `rf'\N{A}'` was not dumped. Scute must test it.
- **`untokenize` behaviour** beyond the two known defects (gh-115154,
  brace-doubling). It is not on Scute's critical path.
- **The integer-string digit limit** (CPython's 4300-digit conversion limit) was
  not tested; it is a value-layer concern, not a tokenizer one, but it will
  affect the conformance harness on pathological inputs.
- **PEP 750 t-strings** (`t'...'`, `TSTRING_MIDDLE`) are a 3.15 feature, not
  3.12; the 3.15 docs mention `TSTRING_MIDDLE`. Out of scope, noted only because
  3.15 token streams can differ.
- **Encoding cookies / BOM:** already covered by `internal/source` and ADR-0002;
  not re-measured here.

If any of these become load-bearing for a decision, measure them on the pinned
oracle before citing this note.
