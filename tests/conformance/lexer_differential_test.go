// Package conformance_test contains Scute's differential test harness.
//
// This file is the tokenizer half: it compares internal/lexer against CPython
// 3.12's tokenize.generate_tokens for a checked-in corpus and for small
// in-memory sources. The execution harness lives in harness_test.go; the two
// use separate helper names because they share a package.
package conformance_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/source"
)

// lexerOracleToken mirrors one record emitted by testdata/lexer_oracle.py.
type lexerOracleToken struct {
	Type   string `json:"type"`
	String string `json:"string"`
	Start  []int  `json:"start"`
	End    []int  `json:"end"`
}

// lexerOracleRecord is one file in either oracle mode. Tokens is populated in
// token mode; OK/SyntaxError/Type/Message are populated in compile mode.
type lexerOracleRecord struct {
	Path        string             `json:"path"`
	Tokens      []lexerOracleToken `json:"tokens"`
	Error       string             `json:"error"`
	OK          bool               `json:"ok"`
	SyntaxError bool               `json:"syntax_error"`
	Type        string             `json:"type"`
	Message     string             `json:"message"`
}

// lexerPos is a CPython position: one-based row, zero-based column.
type lexerPos struct {
	row int
	col int
}

// TestLexerMatchesCPythonCorpus is the token-level differential gate for the
// checked-in corpus. Every file is tokenized by CPython in one interpreter
// invocation, then compared token by token with the Scute lexer.
func TestLexerMatchesCPythonCorpus(t *testing.T) {
	python := lexerRequirePython(t)
	files := lexerCorpusFiles(t)

	records := lexerRunOracle(t, python, "tokens", files)
	byPath := make(map[string]lexerOracleRecord, len(records))
	for _, record := range records {
		byPath[record.Path] = record
	}

	for _, path := range files {
		path := path
		name, err := filepath.Rel(filepath.Dir(filepath.Dir(path)), path)
		if err != nil {
			name = path
		}
		t.Run(filepath.ToSlash(name), func(t *testing.T) {
			t.Parallel()

			record, ok := byPath[path]
			if !ok {
				t.Fatalf("oracle returned no record for %s", path)
			}
			if record.Error != "" {
				t.Fatalf("CPython could not tokenize the fixture: %s", record.Error)
			}

			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("reading fixture: %v", err)
			}
			file := source.FromBytes(path, src)
			result := lexer.Lex(file)
			if result.HasErrors() {
				t.Fatalf("valid fixture produced lexer diagnostics:\n%s", lexerRenderDiagnostics(result))
			}
			lexerCompareTokenStream(t, file, result.Tokens, record.Tokens)
		})
	}
}

// TestLexerMatchesCPythonSources covers small layout-sensitive cases that are
// awkward or unsafe to commit as files: empty input, whitespace-only input,
// files without a trailing newline and CRLF text. All sources are written to
// one temporary directory and tokenized in a single oracle invocation.
func TestLexerMatchesCPythonSources(t *testing.T) {
	python := lexerRequirePython(t)

	cases := []struct {
		name string
		src  string
	}{
		{"empty", ""},
		{"newlines_only", "\n\n\n"},
		{"whitespace_only", "  \t\n\n   "},
		{"comment_only_lf", "# comment only\n"},
		{"comment_only_no_newline", "# comment only"},
		{"no_trailing_newline", "x = 1"},
		{"no_trailing_newline_block", "if True:\n    pass"},
		{"explicit_continuation", "x = 1 + \\\n    2\n"},
		{"crlf", "x = 1\r\nif x:\r\n    pass\r\n"},
		{"crlf_no_trailing_newline", "x = 1\r\nif x:\r\n    pass"},
		{"unicode", "café = '日本語'\n"},
		{"fstring_midline", "w = 4\nx = f\"a{{b}}c{w!r:>{w}}d\"\n"},
		{"fstring_multiline", "w = 4\nx = f\"\"\"a\n{w}\nb\"\"\"\n"},
	}

	dir := t.TempDir()
	paths := make([]string, len(cases))
	for i, tc := range cases {
		paths[i] = filepath.Join(dir, fmt.Sprintf("case_%02d.py", i))
		if err := os.WriteFile(paths[i], []byte(tc.src), 0o644); err != nil {
			t.Fatalf("writing %s: %v", tc.name, err)
		}
	}

	records := lexerRunOracle(t, python, "tokens", paths)
	byPath := make(map[string]lexerOracleRecord, len(records))
	for _, record := range records {
		byPath[record.Path] = record
	}

	for i, tc := range cases {
		tc := tc
		path := paths[i]
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			record, ok := byPath[path]
			if !ok {
				t.Fatalf("oracle returned no record for %s", path)
			}
			if record.Error != "" {
				t.Fatalf("CPython could not tokenize the source: %s", record.Error)
			}

			file := source.FromBytes(tc.name+".py", []byte(tc.src))
			result := lexer.Lex(file)
			if result.HasErrors() {
				t.Fatalf("valid source produced lexer diagnostics:\n%s", lexerRenderDiagnostics(result))
			}
			lexerCompareTokenStream(t, file, result.Tokens, record.Tokens)
		})
	}
}

// TestLexerRejectsMalformedInputLikeCPython checks the negative side: every
// source must produce at least one Scute error diagnostic and must be rejected
// by CPython's compiler. tokenize alone is too permissive for this check
// because it reports some malformed input as token sequences instead of
// failing, so the oracle uses compile(..., "exec").
func TestLexerRejectsMalformedInputLikeCPython(t *testing.T) {
	python := lexerRequirePython(t)

	cases := []struct {
		name string
		src  string
	}{
		{"unterminated_single_string", "x = \"abc\n"},
		{"unterminated_triple_string", "x = \"\"\"abc\n"},
		{"unterminated_fstring_field", "x = f\"{x\n"},
		{"single_close_brace_in_fstring", "x = f\"}\"\n"},
		{"number_empty_hex", "x = 0x\n"},
		{"number_bad_exponent", "x = 1e+\n"},
		{"number_invalid_binary_digit", "x = 0b2\n"},
		{"tab_error", "if True:\n\tpass\n        pass\n"},
		{"unindent_mismatch", "if True:\n    pass\n  pass\n"},
		{"unclosed_bracket", "x = (1\n"},
		{"invalid_character", "x = ?\n"},
	}

	dir := t.TempDir()
	paths := make([]string, len(cases))
	for i, tc := range cases {
		paths[i] = filepath.Join(dir, fmt.Sprintf("bad_%02d.py", i))
		if err := os.WriteFile(paths[i], []byte(tc.src), 0o644); err != nil {
			t.Fatalf("writing %s: %v", tc.name, err)
		}
	}

	records := lexerRunOracle(t, python, "compile", paths)
	byPath := make(map[string]lexerOracleRecord, len(records))
	for _, record := range records {
		byPath[record.Path] = record
	}

	for i, tc := range cases {
		tc := tc
		path := paths[i]
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			record, ok := byPath[path]
			if !ok {
				t.Fatalf("oracle returned no record for %s", path)
			}
			if record.Error != "" {
				t.Fatalf("oracle failed: %s", record.Error)
			}
			if record.OK {
				t.Fatalf("negative case is valid Python; fix the test table")
			}
			if !record.SyntaxError {
				t.Fatalf("CPython rejected the source with %s, not SyntaxError: %s", record.Type, record.Message)
			}

			file := source.FromBytes(tc.name+".py", []byte(tc.src))
			result := lexer.Lex(file)
			if !result.HasErrors() {
				t.Fatalf("lexer accepted malformed input that CPython rejects with SyntaxError; tokens:\n%s",
					lexer.Dump(file, result.Tokens))
			}
		})
	}
}

// lexerCompareTokenStream asserts ordering, the ENDMARKER terminus, and exact
// agreement with CPython on kind, text and positions.
func lexerCompareTokenStream(t *testing.T, file *source.File, got []lexer.Token, want []lexerOracleToken) {
	t.Helper()

	if len(got) == 0 || got[len(got)-1].Kind != lexer.KindEndMarker {
		t.Fatalf("token stream does not end with ENDMARKER; last token: %s", lexerDescribeToken(got))
	}

	// Token ranges must be ordered and must not overlap in the source bytes.
	// Equality is allowed: INDENT/DEDENT/NEWLINE can all be zero-width at the
	// same offset, and a synthetic NEWLINE at EOF sits at the same offset as
	// the DEDENT that follows it.
	previousEnd := 0
	for i, tok := range got {
		if tok.Range.Start > tok.Range.End {
			t.Fatalf("token %d has a reversed range: %s", i, tok.Range)
		}
		if tok.Range.Start < previousEnd {
			t.Fatalf("token %d (%s %q at %s) starts before the previous token ends at %d",
				i, tok.Kind, tok.Text, tok.Range, previousEnd)
		}
		if tok.Range.End > previousEnd {
			previousEnd = tok.Range.End
		}
	}

	if len(got) != len(want) {
		t.Fatalf("token count = %d, CPython = %d; first divergence:\n%s\n%s",
			len(got), len(want), lexerFirstScuteToken(got, want), lexerFirstCPythonToken(got, want))
	}

	endsWithNewline := lexerEndsWithNewline(file.Text())
	for i := range got {
		scute := got[i]
		cpython := want[i]

		if kind := lexerOracleKind(scute); kind != cpython.Type {
			t.Fatalf("token %d kind = %s, CPython = %s (text %q, range %s)",
				i, kind, cpython.Type, scute.Text, scute.Range)
		}
		if scute.Text != cpython.String {
			t.Fatalf("token %d (%s) text = %q, CPython = %q (range %s)",
				i, scute.Kind, scute.Text, cpython.String, scute.Range)
		}
		if len(cpython.Start) != 2 || len(cpython.End) != 2 {
			t.Fatalf("token %d: malformed oracle position %v -> %v", i, cpython.Start, cpython.End)
		}

		wantStart := lexerPos{row: cpython.Start[0], col: cpython.Start[1]}
		wantEnd := lexerPos{row: cpython.End[0], col: cpython.End[1]}
		gotStart, gotEnd := lexerExpectedPositions(file, scute, endsWithNewline)
		if gotStart != wantStart || gotEnd != wantEnd {
			t.Fatalf("token %d (%s %q) positions = %d:%d-%d:%d, CPython = %d:%d-%d:%d (range %s)",
				i, scute.Kind, scute.Text,
				gotStart.row, gotStart.col, gotEnd.row, gotEnd.col,
				wantStart.row, wantStart.col, wantEnd.row, wantEnd.col,
				scute.Range)
		}
	}
}

// lexerOracleKind maps a Scute token to the name CPython's tokenizer uses.
//
// Kind.String() already returns CPython 3.12 token names, so the only mapping
// is hard keywords: Scute folds them into KindName plus Token.Keyword, while
// CPython reports NAME. Soft keywords are plain KindName here too and need no
// special case. No other kind differs.
func lexerOracleKind(tok lexer.Token) string {
	if tok.Kind == lexer.KindName {
		return "NAME"
	}
	return tok.Kind.String()
}

// lexerExpectedPositions converts Scute's byte range into the position pair
// CPython would report, accounting for three documented tokenize quirks.
func lexerExpectedPositions(file *source.File, tok lexer.Token, endsWithNewline bool) (start, end lexerPos) {
	start = lexerPositionAt(file, tok.Range.Start)
	end = lexerPositionAt(file, tok.Range.End)

	switch tok.Kind {
	case lexer.KindNewline, lexer.KindNL:
		// Quirk (a): NEWLINE/NL tokens cover the physical line terminator.
		// CPython reports their end on the same row, with the column advanced
		// by the text's width (two for CRLF). A synthetic empty NEWLINE/NL at
		// EOF still gets a one-column span, so a zero-width Scute range is
		// widened to one column here rather than compared literally.
		width := utf8.RuneCountInString(tok.Text)
		if width == 0 && tok.Range.Start == file.Len() {
			width = 1
		}
		end = lexerPos{row: start.row, col: start.col + width}

	case lexer.KindFStringMiddle:
		// Quirk (c): CPython collapses doubled braces in the token text but
		// computes the end position as start plus the rune count of that
		// collapsed text. Scute's Range covers the raw source instead, so the
		// end cannot be derived from Range.End. Escape sequences keep their
		// source spelling in Text, so advancing by Text also handles chunks
		// containing newlines (multiline triple-quoted f-strings).
		end = lexerAdvance(start, tok.Text)

	case lexer.KindDedent, lexer.KindEndMarker:
		// Quirk (b): when a file has no trailing newline, CPython synthesises
		// the NEWLINE for the last logical line and then reports EOF DEDENT and
		// ENDMARKER on the following line at column 0. Scute anchors them at
		// len(source), which Position maps to the last physical line. Empty
		// input is the exception: CPython reports ENDMARKER at (1, 0), so the
		// adjustment only applies when the file has content.
		if len(file.Text()) > 0 && !endsWithNewline && tok.Range.Start == file.Len() {
			start = lexerPos{row: start.row + 1, col: 0}
			end = start
		}
	}
	return start, end
}

// lexerPositionAt converts a byte offset to a CPython-style position.
// file.Position is one-based for both line and column; CPython columns are
// zero-based.
func lexerPositionAt(file *source.File, offset int) lexerPos {
	pos := file.Position(offset)
	return lexerPos{row: pos.Line, col: pos.Column - 1}
}

// lexerAdvance moves pos forward by the runes of text, resetting the column at
// each newline. This is how CPython derives the end of an FSTRING_MIDDLE token.
func lexerAdvance(pos lexerPos, text string) lexerPos {
	for _, r := range text {
		if r == '\n' {
			pos.row++
			pos.col = 0
			continue
		}
		pos.col++
	}
	return pos
}

func lexerEndsWithNewline(src []byte) bool {
	if len(src) == 0 {
		return false
	}
	last := src[len(src)-1]
	return last == '\n' || last == '\r'
}

// lexerRequirePython finds a CPython >= 3.12 interpreter. SCUTE_PYTHON is
// honoured exactly; when it is set and unusable the test fails instead of
// skipping, so a broken environment cannot silently disable verification.
func lexerRequirePython(t *testing.T) string {
	t.Helper()

	explicit := os.Getenv("SCUTE_PYTHON")
	candidates := []string{"python3.12", "python3"}
	if explicit != "" {
		candidates = []string{explicit}
	}

	var problems []string
	for _, candidate := range candidates {
		path, err := exec.LookPath(candidate)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: not found", candidate))
			continue
		}
		out, err := exec.Command(path, "-c", "import sys; print('%d.%d' % sys.version_info[:2])").Output()
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: cannot run (%v)", path, err))
			continue
		}
		version := strings.TrimSpace(string(out))
		major, minor, ok := lexerParseMajorMinor(version)
		if !ok {
			problems = append(problems, fmt.Sprintf("%s: unreadable version %q", path, version))
			continue
		}
		if major == 3 && minor >= 12 {
			return path
		}
		problems = append(problems, fmt.Sprintf("%s: Python %s is older than 3.12", path, version))
	}

	detail := strings.Join(problems, "; ")
	if explicit != "" {
		t.Fatalf("SCUTE_PYTHON=%q is not usable: %s", explicit, detail)
	}
	t.Skipf("no CPython >= 3.12 available (%s); set SCUTE_PYTHON to enable lexer differential tests", detail)
	return ""
}

func lexerParseMajorMinor(version string) (major, minor int, ok bool) {
	parts := strings.Split(version, ".")
	if len(parts) != 2 {
		return 0, 0, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return major, minor, true
}

// lexerRunOracle invokes testdata/lexer_oracle.py once with all paths.
func lexerRunOracle(t *testing.T, python, mode string, paths []string) []lexerOracleRecord {
	t.Helper()

	script, err := filepath.Abs(filepath.Join("testdata", "lexer_oracle.py"))
	if err != nil {
		t.Fatalf("resolving oracle script: %v", err)
	}
	args := append([]string{script, mode}, paths...)
	cmd := exec.Command(python, args...)
	cmd.Env = append(os.Environ(),
		"PYTHONHASHSEED=0",
		"PYTHONDONTWRITEBYTECODE=1",
		"PYTHONIOENCODING=utf-8",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("running CPython oracle (%s): %v\nstderr:\n%s", mode, err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("CPython oracle wrote to stderr:\n%s", stderr.String())
	}

	var records []lexerOracleRecord
	if err := json.Unmarshal(stdout.Bytes(), &records); err != nil {
		t.Fatalf("decoding oracle JSON: %v\noutput:\n%s", err, stdout.String())
	}
	return records
}

// lexerCorpusFiles returns the checked-in .py corpus in deterministic order.
// It lives outside tests/fixtures so the execution harness, which requires a
// golden .out beside every .py, does not walk it.
func lexerCorpusFiles(t *testing.T) []string {
	t.Helper()

	root, err := filepath.Abs("../lexer/fixtures")
	if err != nil {
		t.Fatalf("resolving lexer corpus: %v", err)
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		t.Fatalf("lexer corpus directory %s is unavailable: %v", root, err)
	}

	var files []string
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		if strings.HasSuffix(path, ".py") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking lexer corpus: %v", err)
	}
	if len(files) == 0 {
		t.Fatalf("no .py files found in %s", root)
	}
	sort.Strings(files)
	return files
}

func lexerRenderDiagnostics(result lexer.Result) string {
	var b strings.Builder
	for _, diag := range result.Diagnostics {
		fmt.Fprintf(&b, "%s: %s\n", diag.Code, diag.Message)
	}
	return b.String()
}

func lexerDescribeToken(tokens []lexer.Token) string {
	if len(tokens) == 0 {
		return "<no tokens>"
	}
	tok := tokens[len(tokens)-1]
	return fmt.Sprintf("%s %q %s", tok.Kind, tok.Text, tok.Range)
}

func lexerFirstScuteToken(got []lexer.Token, want []lexerOracleToken) string {
	for i := range got {
		if i >= len(want) {
			return fmt.Sprintf("  scute[%d]: %s (CPython has no such token)", i, lexerTokenLine(got[i]))
		}
		if !lexerTokenMatchesOracle(got[i], want[i]) {
			return fmt.Sprintf("  scute[%d]: %s", i, lexerTokenLine(got[i]))
		}
	}
	return "  scute: <streams agree up to the shorter length>"
}

func lexerFirstCPythonToken(got []lexer.Token, want []lexerOracleToken) string {
	for i := range want {
		if i >= len(got) {
			return fmt.Sprintf("  CPython[%d]: %s %q %v-%v (scute has no such token)",
				i, want[i].Type, want[i].String, want[i].Start, want[i].End)
		}
		if !lexerTokenMatchesOracle(got[i], want[i]) {
			return fmt.Sprintf("  CPython[%d]: %s %q %v-%v",
				i, want[i].Type, want[i].String, want[i].Start, want[i].End)
		}
	}
	return "  CPython: <streams agree up to the shorter length>"
}

func lexerTokenMatchesOracle(got lexer.Token, want lexerOracleToken) bool {
	return lexerOracleKind(got) == want.Type && got.Text == want.String
}

func lexerTokenLine(tok lexer.Token) string {
	return fmt.Sprintf("%s %q %s", tok.Kind, tok.Text, tok.Range)
}
