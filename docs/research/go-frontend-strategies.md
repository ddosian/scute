# Frontend strategies: lexing and parsing Python 3.12 in Go

Status: design brief for Phase 1–2 of `github.com/ddosian/scute` (Go 1.24, CPython 3.12 grammar:
PEP 701 f-strings, PEP 695 type parameters, `except*`). No results are claimed; CPython behaviour
below was spot-checked with `tokenize`/`compile` and must be re-pinned to a 3.12 oracle (§7).
Non-goals: bytecode, scopes, constant folding, AST unparsing, non-UTF-8 transcoding.

Decisions argued for here: **pre-tokenize into a `[]Token`** with an index cursor;
**AST = interface hierarchy over pointer nodes with an embedded `Base`** (`go/ast` style);
**recursive descent + Pratt/precedence climbing**, with checkpoint/rollback for the few ambiguous
spots (`match`, `type`, comprehensions). The frontend lives under `internal/{lexer,ast,parser}`,
like `internal/source`; only `pkg/diagnostics` is public today.

## 1. Lexing

### 1.1 Loading: BOM, newlines, PEP 263

Normalize once in `source` so no scanner sees `\r`. `source.FromBytes` already strips a BOM and
builds a line index; **add** universal-newline translation (`\r\n`/lone `\r` → `\n`) and keep the
original bytes in `Raw` — CPython translates before tokenizing (`x=1\ry=2` is two lines).
`File.Validate` stays the driver's gate for NUL/invalid UTF-8, but the lexer must also be total on
bad bytes (fuzz calls it directly): treat `RuneError`/size 1 as one opaque byte and continue.

PEP 263: add `source/encoding.go` scanning line 1 (or line 2 when line 1 is blank/commentary) for
`^[ \t\f]*#.*?coding[:=][ \t]*([-_.a-zA-Z0-9]+)`. **Phase 1 accepts UTF-8 only**: another cookie
yields `SRC003 unsupported source encoding "latin-1"` and no tokens; BOM plus a non-UTF-8 cookie is
`SRC004`. Offsets refer to the normalized buffer, so a transcoder belongs in `source`.

### 1.2 Scanner core

Byte-oriented; decode UTF-8 only for identifiers, string contents and comments. Offsets are the
currency, so a token is two `int`s and slicing is free; `col := l.pos - l.lineStart` is a raw byte
column, and tabs are expanded only for indentation.

```go
// internal/source/range.go
type Range struct{ Start, End int } // half-open into File.Text() (ADR-0002)

// internal/lexer/lexer.go
type Lexer struct {
    src        []byte
    pos, lineStart, depth int // depth = () [] {} nesting
    brackets   []bracket      // kind + open range, for mismatch messages
    indents    []int          // CPython indstack
    altIndents []int          // CPython altindstack (a tab counts 1)
    modes      []lexMode      // normal | fstringLiteral | fstringSpec
    toks       []Token
    trivia     []Trivia
    errs       *diagnostics.Bag
}
```

### 1.3 INDENT / DEDENT — mirror `tokenizer.c`

At a logical line start (`depth == 0`, not after a continuation) scan spaces/tabs/form feeds. A tab
advances `col` to the next multiple of 8; form feed (`\f`) resets `col` and `altcol` to 0. Track a
parallel `altcol` where a tab counts 1. Then:

- Rest of line blank or `#`-comment → emit `NL`/trivia only; never touch the stack or emit
  `NEWLINE`.
- `col == top` → require `altcol == altIndents[top]`, else TabError ("inconsistent use of tabs and
  spaces in indentation").
- `col > top` → push both, emit `INDENT`, cap at `MAXINDENT = 100` (CPython's limit).
- `col < top` → pop while `col < top`, one `DEDENT` each; require exact equality with the new top
  ("unindent does not match any outer indentation level") and matching `altcol` (TabError).
- EOF → a final `NEWLINE` if the last line lacked one, then one `DEDENT` per level, then
  `ENDMARKER`; a file of only blank lines has no indents.

```go
func (l *Lexer) indent(col, alt int, at source.Range) {
    top := l.indents[len(l.indents)-1]
    switch {
    case col == top:
        if alt != l.altIndents[len(l.altIndents)-1] { l.tabError(at) }
    case col > top:
        l.indents = append(l.indents, col)
        l.altIndents = append(l.altIndents, alt)
        l.emit(INDENT, at)
    default:
        for len(l.indents) > 1 && col < l.indents[len(l.indents)-1] {
            l.indents = l.indents[:len(l.indents)-1]
            l.altIndents = l.altIndents[:len(l.altIndents)-1]
            l.emit(DEDENT, at)
        }
        if col != l.indents[len(l.indents)-1] { l.errorf(at, "LEX010", "unindent does not match any outer indentation level") }
        if alt != l.altIndents[len(l.altIndents)-1] { l.tabError(at) }
    }
}
```

Pin as tests: `"\tx=1\n        y=2\n"` → TabError; `"if 1:\n    x=1\n  y=2\n"` → unindent
mismatch; `"if 1:\n\f    x=1\n"` compiles (form-feed reset); a comment-only block emits no INDENT.

### 1.4 Continuation and brackets

Explicit: `\` + `\n` suppresses `NEWLINE` and emits `LineContinuation` trivia; `\` plus anything else
is "unexpected character after line continuation character"; `\` at EOF is "unexpected EOF".
Implicit: `depth > 0` makes physical newlines `NL` trivia and ignores indentation. Keep a bracket
*stack*, not a counter, so a mismatched closer can point at its opener; a stray closer at depth 0 is
"unmatched ')'".

### 1.5 Strings, prefixes, escapes

Prefixes are case-insensitive combos of `r b u f` (`r rb br f fr rf`, any case); `ur`/`bf` are
invalid. Raw strings may not end in an odd number of backslashes (the escape still guards the
quote). Bytes literals may not contain non-ASCII source characters. Triple quotes span lines;
unterminated at EOF is "unterminated triple-quoted string literal (detected at line N)".

Escapes are **not** lexing: tokens carry raw ranges and `lexer.Unquote(f, tok)` decodes for the
parser. Invalid escapes (`"\q"`) are warnings. `\N{NAME}` needs Unicode name tables Go does not
ship — defer it with `LEX020 unsupported \N escape`. NFKC identifier normalization is deferred too
(§9.1).

**PEP 701 f-strings: state in the main lexer, not a sub-lexer.** Expressions contain arbitrary
tokens, comments and nested f-strings, and format specs re-enter literal mode. A `lexMode` stack
(`normal`, `fstringLiteral`, `fstringSpec`) suffices: `{` in literal/spec mode pushes `normal` and
emits OP `{`; `}` pops; `!` emits OP `!` then a NAME conversion; `:` pushes the spec mode;
`FSTRING_START/MIDDLE/END` carry the raw prefix/quote text.

Pin these (spot-checked against CPython's tokenizer; re-pin on 3.12): `f"a{{b}}c"` → `MIDDLE 'a{'`, `MIDDLE 'b}'`,
`MIDDLE 'c'`; `f"{x=}"` → `OP {`, `NAME x`, `OP =`, `OP }` (debug `=` is a plain OP; the parser
special-cases it only before `!`, `:` or `}`); `f"{x!s}"` → `OP !` + `NAME s`; CPython emits an
**empty** `FSTRING_MIDDLE` before the closing `}` of a format spec, so tolerate zero-length tokens;
nesting is legal (`f"{f"{1}"}"`). Cap nesting at 100 (`LEX021`).

### 1.6 Numbers

A state machine (`scanNumber() (source.Range, bool)`: consume maximally, then validate) plus a
validation pass; no `strconv`. Golden table: valid `0x_FF 0b_1 00 .5_0 1_0.0_1j 1.`, invalid
`007 1__2 1_ 0_x1 1_.0 1e_1 0x`.

Underscores only between digits, except one is allowed directly after a base prefix (`0x_FF` is
legal, `0_x1` is not); never doubled, never adjacent to `.`/`e`/`j` or at the end. Leading zeros are
invalid for decimal integers except all-zero literals (`00` is `0`, `007` errors with "leading zeros
in decimal integer literals are not permitted..."). Trailing `j`/`J` makes it imaginary; no hex
floats. Emit `LEX030`/`LEX031` with the whole consumed range.

### 1.7 Operators, keywords, soft keywords

Maximal munch, longest first:

```
**= //= >>= <<= ... := -> @= ** // >> << <= >= == != += -= *= /= %= &= |= ^= @
( ) [ ] { } , : . ; = + - * / % & | ^ ~ < > @
```

`<>` is invalid ("invalid syntax"), as are `$`, `?`, `` ` `` and a bare `!` outside an f-string
conversion. Lex `...` as `ELLIPSIS`; `tokenize` reports OP `'...'`, normalized by the harness.

Keywords are 35 names (`False None True and as assert async await break class continue def del elif
else except finally for from global if import in is lambda nonlocal not or pass raise return try
while with yield`) in one `map[string]Kind` in `lexer/keywords.go`. **Soft keywords — `match`,
`case`, `_`, `type` — are always `NAME`**, resolved by the parser from the token text; `match = 1`
and `type = 2` must keep compiling.

## 2. Token design

Struct, not interface: tokens are the hottest data in the frontend and a pointer per token buys
nothing. 24 bytes on 64-bit, pointer-free, sliceable. Token types live in `internal/lexer`
(`token.go`, `kinds.go`) because AGENTS.md's DAG has no `internal/token`; promote them only if the
architect approves a second consumer.

```go
// internal/lexer/token.go
type Kind uint8
type Token struct{ Kind Kind; Span source.Range } // Text(src) = src[Start:End]
```

Value is derived on demand (`tok.Text(f.Text())`); only string literals are materialized, by
`Unquote`. Do not intern names or copy text into tokens — it doubles memory and allocates in the
inner loop; operators are distinct kinds (`PLUS` vs `PLUSEQUAL`), so no string comparison.

Retain trivia from day one, out of band: `[]Trivia{Kind (Space|Comment|NL|LineContinuation), Span,
BeforeToken int}`. Parser-invisible, but a future formatter needs it and retrofitting means
re-lexing. Positions stay out of tokens: `File.Position(offset)` binary-searches the line index
only when a diagnostic is reported.

## 3. Parser

### 3.1 Shape

Recursive descent, one function per production, plus precedence climbing. No left recursion (binary
levels loop), and layering mirrors the grammar, loosest first:

```
expression  := lambda | conditional
conditional := orTest ['if' orTest 'else' expression]
orTest      := andTest ('or' andTest)*
...
comparison  := bitOr (compOp bitOr)*        // chained, flat
factor      := ('+'|'-'|'~') factor | power
power       := awaitPrimary ['**' factor]   // right-assoc, tighter than unary on its left
primary     := atom trailer*                // call, subscript, attribute
```

```go
var binOps = map[lexer.Kind]struct{ prec int; op ast.BinOpKind }{
    lexer.OR: {1, ast.Or}, lexer.AND: {2, ast.And}, lexer.BITOR: {4, ast.BitOr},
    lexer.BITXOR: {5, ast.BitXor}, lexer.BITAND: {6, ast.BitAnd}, lexer.SHL: {7, ast.LShift},
    lexer.SHR: {7, ast.RShift}, lexer.PLUS: {8, ast.Add}, lexer.MINUS: {8, ast.Sub},
    lexer.STAR: {9, ast.Mult}, lexer.AT: {9, ast.MatMult}, lexer.SLASH: {9, ast.Div},
    lexer.DOUBLESLASH: {9, ast.FloorDiv}, lexer.PERCENT: {9, ast.Mod},
}
```

`**` is special-cased, not in the table: right-associative, `-2**2 == -(2**2)`, `2**-1` legal.
Comparisons are flat chained lists building nested `Compare` nodes from `ops[]`/`comparators[]`.
`not in` and `is not` are two tokens — peek before consuming. `not` sits between `and` and
comparison and becomes `UnaryOp(Not)`; `and`/`or` runs collapse into `BoolOp`.

### 3.2 Statements

`parseModule` loops to `ENDMARKER`. Simple statements are `;`-separated, ending in `NEWLINE`;
compound ones are `if/elif/else`, `while`, `for`, `try` (`except`, `except*`, `else`, `finally`),
`with`, `def`, `async def`, `class`, `match`, optionally decorated. `async` may only precede
`def`/`for`/`with`; decorators are `@` + expression + `NEWLINE`, repeated, kept in source order.
`except` and `except*` may not mix (`PAR030`); `except*` builds `ast.TryStar`.

### 3.3 Expression corners

- **Lambda**: `lambda [params] ':' expression`; params allow names/defaults/`*`/`**`/`/`, no
  annotations; the body is a full `expression`, so a conditional binds inside the lambda.
- **Comprehensions**: parse the first element; if `for`/`async for` follows, loop
  `for targets in orTest [if orTest]*` and wrap. `{` is a dict if `:` follows the first element,
  else a set. `f(x for x in y)` is legal only as the *sole* argument (`PAR031` otherwise).
- **Starred**: `*x` legal in targets, call args, displays and subscripts (`x[*a]`); illegal as a
  comprehension element or iterable. `**` legal in dict displays, calls and params, but **not**
  targets. Subscript trailers build `Subscript` with `Slice`/`Tuple` (`a[1:2, ::3]`).
- **Calls**: enforce order while parsing — `f(a=1, 2)` → "positional argument follows keyword
  argument"; duplicates → "keyword argument repeated: a"; after `**d` only keywords/`**d2` are legal
  (not `*args`). `f(x=1, *args)` is legal.
- **f-strings**: rebuild `JoinedStr` from MIDDLE/expression tokens; `{x!r:spec}` becomes
  `FormattedValue{Conversion, FormatSpec}` and `=` debug keeps the literal `x=` text; cap nesting.
- **Parameters**: `def f(a, b=1, /, c=2, *args, d, e=3, **kw)`; bare `*` starts keyword-only, `/`
  ends positional-only. One `validateParams` checks default ordering and single `/`/`*`/`**`, with
  spans on the offending parameter.
- **Targets**: parse `starExpressions`, then inspect the next token for `=`, `:` or aug-assign.
  Only then call `toTarget`, validating Name/Attribute/Subscript/Starred/Tuple/List ("cannot assign
  to literal" / "... function call"). Annotated assignment allows one simple target, never a tuple;
  walrus targets must be `Name`, and `:=` is accepted only where `namedexpr_test` is legal — never as
  a bare statement. Separate conversion keeps `x == y` from becoming a target.
- **PEP 695**: after the name of `def`/`class`, or `type` in an alias, parse `[T, *Ts, **P]` with
  optional `T: bound`; `[` there is not a subscript. `type X[T] = v` is a statement, `type = 1` an
  assignment: look ahead for `NAME("type") NAME ('=' | '[')`.
- **`match`**: `NAME("match")` starts a match statement only when a depth-0 `:` precedes `NEWLINE`.
  Patterns: `orPattern ('as' capture)?`; closed patterns are literal, capture, wildcard `_`, value
  `a.b.c`, group, sequence (optional trailing comma), mapping (`{k: p, **rest}`, one `**rest`),
  class (`Cls(p, k=p)`, positional before keyword). Guards are `if namedExprTest`; the body is an
  INDENT/DEDENT block.

### 3.4 Speculative parsing

Only possible because tokens are a slice. Checkpoints save the cursor and diagnostics, and roll
back both:

```go
type checkpoint struct{ tok, diags int }

func (p *Parser) try(fn func() bool) bool {
    cp := checkpoint{p.i, len(p.diags)}
    if fn() { return true }
    p.i, p.diags = cp.tok, p.diags[:cp.diags]
    return false
}
```

Use it for `match`, `type` aliases, and generator-vs-parenthesized ambiguity. Speculation gets its
own recursion budget, and a failed try must consume nothing.

## 4. AST representation

### 4.1 Choice

| | interface + embedded `Base` | enum-tagged struct | one union struct |
|---|---|---|---|
| node size | 48–128 B | 250–400 B (all fields) | worse |
| allocation | one small alloc per node | same count, larger | one huge alloc |
| traversal | `switch n := n.(type)` | `switch n.Kind` | `switch n.Kind` |
| invalid states | unrepresentable | easy (`If` with nil cond) | very easy |
| adding a node | new type + Walk case | enum + fields + Walk case | edit one struct |

**Use interface + embedded `Base`.** The indirection is noise next to the parser's allocations; type
switches are idiomatic; illegal shapes cannot be built; and the style is familiar from `go/ast`.

### 4.2 Base and representative nodes

```go
// internal/ast/node.go
type Node interface {
    Span() source.Range // byte offsets, never display positions (ADR-0002)
    node() // marker, implemented by *Base
}
type Base struct{ R source.Range }

func (b *Base) Span() source.Range { return b.R }
func (b *Base) node()             {}

type Expr interface{ Node; expr() }
type Stmt interface{ Node; stmt() }

type Name struct {
    Base
    Id  string // NFKC-normalized (deferred, §9)
    Ctx Ctx    // Load | Store | Del
}
type BinOp struct {
    Base
    Left  Expr
    Op    BinOpKind
    Right Expr
}
type FunctionDef struct {
    Base
    Name       string
    TypeParams []TypeParam // nil when absent
    Params     *Arguments
    Returns    Expr   // nil when absent
    Body       []Stmt
    Decorators []Expr
    IsAsync    bool   // folds CPython's AsyncFunctionDef
}
```

Embed `Base` by value; pointer-receiver methods mean `*Name` satisfies `Node` while `Name` does
not — right, since nodes travel as `ast.Expr`/`ast.Node` holding pointers. Per AGENTS.md/ADR-0002,
tokens and nodes carry `source.Range` byte offsets; display positions are computed from
`source.File` only when a diagnostic is emitted. Fold `async` into a bool on `FunctionDef`, `For`,
`With`: CPython's separate node types would duplicate every downstream switch (document it in
`ast/doc.go`). `Constant.Value` is `any` plus a `ConstKind` discriminator, because `any` cannot
distinguish `True` from `1`; integers are `*big.Int`, not strings. `Ctx` stays on
Name/Attribute/Subscript/Starred/Tuple/List so later passes consume targets; `toTarget` sets it.

### 4.3 Walking and printing

```go
// internal/ast/walk.go
func Walk(n Node, pre func(Node) bool) {
    if n == nil || !pre(n) { return }
    switch x := n.(type) {
    case *Module:
        for _, s := range x.Body { Walk(s, pre) }
    case *FunctionDef:
        for _, d := range x.Decorators { Walk(d, pre) }
        Walk(x.Params, pre)
        for _, s := range x.Body { Walk(s, pre) }
    case *BinOp:
        Walk(x.Left, pre); Walk(x.Right, pre)
    // one case per node
    }
}
```

Pre-order, `false` prunes, no allocation, child order = source order (needed for deterministic
goldens). No `Accept` methods: keep the type switch in one file and enforce exhaustiveness with a
test over zero values for every concrete type; a stateful visitor is a closure (`ast.Walk(n, v.visit)`).

`ast.Print(w, node)` emits a stable indented dump, field names, no addresses, positions behind a
flag. It is the golden format and the debugging tool:

```
Module(body=[FunctionDef(name='f',
  args=arguments(args=[arg(arg='a')], ...),
  body=[Return(value=BinOp(left=Name(id='a'), op=Add(), right=Name(id='b')))])])
```

Do not build an unparser on the AST; parentheses and comments are gone. A formatter consumes
tokens + trivia.

## 5. Errors and recovery

Use `pkg/diagnostics` as-is: `Diagnostic{Filename, Severity, Code, Message, Span, Notes}`, `Bag`,
`Position`, `Span`. Codes are `PREFIXnnn` (`SRC001` today), so the lexer owns `LEX###` and the
parser `PAR###`.

- **API**: `Parse(f *source.File) (*ast.Module, []diagnostics.Diagnostic)`; a local slice (not a
  `Bag`) lets checkpoints truncate, and the driver merges into a `Bag` with `SetLimit(20)`.
- **No panics for user input.** Panics mean broken invariants (`&bugError{}`) and are recovered only
  at the process boundary (`internal/cli`), per AGENTS.md, yielding `PAR900 internal compiler
  error`. The parser has no `recover`, so fuzzing surfaces every panic as a real bug.
- **Sync at statement boundaries**: skip to `NEWLINE`, `DEDENT`, `ENDMARKER` or a statement keyword
  (`def class if elif else for while try except finally with return import from global nonlocal pass
  break continue raise assert del yield async @ match type`) at depth 0, plus `case` in a match;
  always consume a token when no progress was made.
- **Suppress cascades**: after a failed statement, do not report errors while skipping; count them
  internally. One bad statement yields one diagnostic.
- **Caps**: stop at 20 errors, then `PAR901 too many syntax errors` and abandon the rest. Depth caps
  of 200 for expressions (`PAR902`) and 100 for f-strings are load-bearing for fuzz safety and
  pathological-input latency. Hints only where cheap: keyword edit distance ≤ 2 in statement position.

## 6. Package layout and dependency direction

```
internal/source     File, Range, line index, BOM/newline/cookie    (exists; extend)
pkg/diagnostics     Diagnostic, Bag, Position, Span, Render        (exists)
internal/lexer      Kind, Token, keywords, Trivia, Unquote, f-strings
internal/ast        Node/Base/Expr/Stmt, ops, Walk, Print
internal/parser     Parser, checkpoints, toTarget, recovery
internal/compiler   driver; calls lexer+parser                     (exists)
```

Direction (AGENTS.md §3, ADR-0002): `source → diagnostics`; `lexer → source, diagnostics`;
`ast → source` (byte ranges only, never display positions); `parser → ast, lexer, source,
diagnostics`; `compiler → all`. Never `ast → parser/lexer`; never `source → anything`; `pkg/*`
never imports `internal/*`. The AST owns its operator enums (`ast.BinOpKind`) and the parser maps
`lexer.Kind → ast.BinOpKind` in one table, keeping `ast.Print` free of token metadata.

`source.File` owns the text and is passed explicitly (no globals). `ast.Base` stores only a `Range`,
so trees do not pin the file; `Unquote` lives in `lexer`, and the AST never parses Python syntax.

## 7. Testing

Follow `docs/research/testing-strategy.md` for layers and the oracle harness; frontend specifics:

- **Lexer goldens**: `internal/lexer/testdata/*.py` → `*.tokens.golden`, one line per token
  (`KIND start:end text`), trivia in a second section, regenerated by the shared `-update` flag.
  Diagnostic-focused unit tables: tab/space mixes, dedent mismatch, form feed, CRLF/lone CR, BOM,
  backslash-EOF, every number shape and prefix, nested f-strings, `{{`/`}}`, debug `=`, empty
  MIDDLE, comment at EOF with no newline.
- **Parser goldens**: `internal/parser/testdata/*.py` → `*.ast.golden` with `ast.Print` output;
  positions excluded (focused tests assert `source.Range`). Keep the dump field-compatible with
  `ast.dump(..., include_attributes=False)`:
  `FunctionDef(name='f', args=arguments(posonlyargs=[], args=[arg(arg='a')], ...), body=[...])`;
  field and list order follow the struct and source, so dumps are deterministic.
- **Differential**: `tests/conformance/` owns CPython comparison and `SCUTE_PYTHON` (≥ 3.12). Add
  `scripts/difftokens.py` emitting JSONL `{kind,start,end,text}` from `tokenize.generate_tokens`.
  Normalize: drop `ENCODING`, coalesce adjacent `FSTRING_MIDDLE`, drop zero-length tokens, map our
  kinds to `token.tok_name`, and convert byte offsets ↔ character columns (`tokenize` counts
  characters; our `Position.Column` counts runes; `ast.col_offset` counts bytes). Our strict numbers
  reject some inputs `tokenize` accepts; compare only inputs both accept, recording expected
  divergences. For ASTs, diff our `Print` against `ast.dump` over `Lib/test/*.py`, modulo documented
  divergences (folded `async`, `Constant` kinds, strict numbers, no `\N`).
- **Round-trip**: `concat(token texts + trivia spans) == File.Text()` on the corpus. Catches dropped
  whitespace, off-by-one spans and lost comments, with no unparser. AST round-trip waits for one.
- **Fuzz**: `FuzzLexer` — never panic, spans ordered/in-bounds, token count bounded. `FuzzParser` —
  never panic, error count ≤ 21, progress on every recovery step, returns within a token budget, and
  `ast.Print(io.Discard, mod)` must not panic when a module is returned. Seed from every `testdata`
  file; 30 s smoke nightly; crashers committed under `testdata/fuzz/`.

Coverage targets by exit (targets, not results): `source` ≥ 95% after Phase 0, lexer ≥ 90% after
Phase 1, parser ≥ 85% and `ast` ≥ 80% after Phase 2. Every new syntax gets a golden file in its PR.

## 8. Build order (Phase 1–2)

Each step ends green before the next; estimates for one implementer.

**Phase 0 — prerequisites (~1.5 days)**

1. `internal/source/range.go` — `Range`, `File.DiagnosticSpan(Range)`; newline translation + `Raw`
   in `source.go`; tests for CRLF/lone CR/BOM and the adjusted line index.
2. `internal/source/encoding.go` — PEP 263 cookie, `SRC003`/`SRC004`, line-1 vs line-2 tests.

**Phase 1 — lexer (~4 days)**

3. `internal/lexer/{kinds,token,keywords}.go` — kinds, `Text`, the 35-keyword map; table test.
4. `lexer.go` — driver, modes, trivia, `All()`, error helpers, EOF/newline rules.
5. `indent.go` (§1.3 cases); `ident.go` (UTF-8 identifiers, soft-keyword passthrough);
   `operator.go` — maximal munch, bracket stack, mismatch ranges.
6. `number.go` — §1.6 scanner/validator; `string.go` — prefixes, quote runs, `Unquote`, warnings;
   `fstring.go` — modes, format specs, nesting cap.
7. `lexer_test.go` + `testdata/*.tokens.golden` + `fuzz_test.go` (`FuzzLexer`).
8. `scripts/difftokens.py` + `tests/conformance/token_diff_test.go` (skips without `SCUTE_PYTHON`).

Exit: `FuzzLexer` clean for 10 minutes; token round-trip green on the corpus; diffs only where
documented.

**Phase 2 — AST + parser (~7 days)**

9. `internal/ast/{doc,node,ops}.go` — interfaces, `Base`, `source.Range`, `Ctx`, operator enums.
10. `internal/ast/{expr,stmt,aux}.go` — ~20 expressions, ~25 statements, `Arguments`, `Arg`,
    `Keyword`, `Alias`, `WithItem`, `ExceptHandler`, patterns, `TypeParam`, `Comprehension`.
11. `walk.go` + exhaustive-type test; `print.go` + dump goldens.
12. `parser/parser.go` — cursor, checkpoint, expect/error, `ParseModule`, `fuzz_test.go`.
13. `stmt.go` — simple and compound statements, decorators, `try`/`except*`; `expr.go` —
    precedence tower, comparison chains, conditional, lambda, walrus.
14. `args.go` — parameters and calls; `comprehension.go` — displays/generators, sole-arg rule.
15. `target.go` — `toTarget`, annotated/augmented/chained assignment.
16. `pattern.go` — match/case, guards, lookahead; `typeparams.go` — PEP 695, aliases.
17. `recover.go` — sync sets, suppression, caps, depth limits; `parser_test.go` +
    `testdata/*.ast.golden` + AST differential; wire `PhaseLex`/`PhaseParse` into `compiler` in
    place of `frontendMissing`.

Exit: corpus parses without panics; goldens stable; differential AST matches CPython except
documented divergences; recovery tests assert exactly one diagnostic per broken statement and
progress on every iteration.

## 9. Most error-prone details

1. **Identifiers.** XID_Start/XID_Continue plus `_`, NFKC-normalized (PEP 3131). `unicode.IsLetter`
   is close but not identical; normalization needs `golang.org/x/text/unicode/norm` (justify per
   AGENTS.md §4). Generate XID tables from `DerivedCoreProperties.txt` and diff against `Lib/`.
2. **Tabs vs spaces.** `tabsize = 8` for columns, a parallel tab-as-1 column for `TabError`, form
   feed resets both, and blank/comment lines never move the indent stack.
3. **f-strings are lexer state.** Comments, newlines, nested f-strings, `{{`/`}}`, debug `=` and
   format specs share one token stream; empty/split `FSTRING_MIDDLE` tokens break span comparisons.
4. **Soft keywords.** `match`/`case`/`type`/`_` must stay `NAME`; resolve with lookahead or a
   checkpoint and keep `match = 1` / `type = 2` compiling.
5. **Precedence corners.** `**` vs unary vs `not` vs chained comparisons, and `not in`/`is not` as
   two-token operators, are where a plain table stops being sufficient.
6. **Targets are validated, not merely parsed.** `f() = 1`, `a = b = 1`, `x: int = 1` vs
   `x, y: int = 1`, `[a, *b] = ...`, and `:=` only on a bare `Name`.
