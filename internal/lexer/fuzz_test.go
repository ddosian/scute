package lexer_test

import (
	"strings"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/source"
)

// FuzzLex asserts that the lexer never panics, always terminates, keeps
// ranges inside the input, and always ends with ENDMARKER. It deliberately
// feeds invalid UTF-8 and malformed Python as well as valid fixtures.
func FuzzLex(f *testing.F) {
	seeds := []string{
		"",
		"x = 1\n",
		"if x:\n\tpass\n",
		"f\"{x!r:>{w}}\"",
		"f\"a{{b}}c\"",
		"'''unterminated",
		"x = 0x\n",
		"x = (1\n",
		"x = \"\\x\"\n",
		"match case type _ async await\n",
		"α = '☃'  # unicode\n",
		"x = 1 + \\\n 2\n",
		"\xff\xfe\x00",
		strings.Repeat("(", 300),
		strings.Repeat("f\"{", 50),
	}
	for _, seed := range seeds {
		f.Add([]byte(seed))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		file := source.FromBytes("fuzz.py", data)
		done := make(chan struct{})
		var res lexer.Result
		go func() {
			defer close(done)
			res = lexer.Lex(file)
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("Lex did not terminate on %d bytes", len(data))
		}

		if len(res.Tokens) == 0 {
			t.Fatal("no tokens")
		}
		if last := res.Tokens[len(res.Tokens)-1]; last.Kind != lexer.KindEndMarker {
			t.Fatalf("last token = %s, want ENDMARKER", last.Kind)
		}
		prevEnd := 0
		for i, tok := range res.Tokens {
			if tok.Range.Start < 0 || tok.Range.End < tok.Range.Start || tok.Range.End > len(data) {
				t.Fatalf("token %d range %v outside [0,%d]", i, tok.Range, len(data))
			}
			if tok.Range.Start < prevEnd {
				t.Fatalf("token %d starts at %d, previous ended at %d", i, tok.Range.Start, prevEnd)
			}
			prevEnd = tok.Range.End
			switch tok.Kind {
			case lexer.KindName, lexer.KindNumber, lexer.KindString, lexer.KindFStringStart,
				lexer.KindFStringMiddle, lexer.KindFStringEnd, lexer.KindOp,
				lexer.KindNewline, lexer.KindNL, lexer.KindIndent, lexer.KindDedent,
				lexer.KindComment, lexer.KindEndMarker:
			default:
				t.Fatalf("token %d has invalid kind %d", i, tok.Kind)
			}
			// Rendering every token position must be safe even for junk input.
			_ = file.Position(tok.Range.Start)
			_ = file.Position(tok.Range.End)
		}
	})
}

func BenchmarkLex(b *testing.B) {
	var src strings.Builder
	for i := 0; i < 200; i++ {
		src.WriteString("def f(x):\n    return (x + 1) * 2  # comment\n")
	}
	data := []byte(src.String())
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		file := source.FromBytes("bench.py", data)
		res := lexer.Lex(file)
		if res.HasErrors() {
			b.Fatalf("unexpected diagnostics: %v", res.Diagnostics)
		}
	}
}
