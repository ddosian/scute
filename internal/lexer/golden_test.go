package lexer_test

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

var updateLexerGoldens = flag.Bool("update", false, "regenerate lexer golden files")

func TestGoldenTokens(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join("testdata", "tokens", "*.py"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no token fixtures: %v", err)
	}
	for _, path := range files {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			file := source.FromBytes(filepath.Base(path), data)
			res := lexer.Lex(file)
			if res.HasErrors() {
				t.Fatalf("fixture has lexical errors: %+v", res.Diagnostics)
			}
			got := lexer.Dump(file, res.Tokens)
			golden := strings.TrimSuffix(path, ".py") + ".tokens"
			if *updateLexerGoldens {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("missing golden %s; run go test ./internal/lexer -run TestGolden -update", golden)
			}
			if got != string(want) {
				t.Errorf("token dump differs from %s\n--- got ---\n%s\n--- want ---\n%s", golden, got, want)
			}
		})
	}
}

func TestGoldenDiagnostics(t *testing.T) {
	t.Parallel()
	files, err := filepath.Glob(filepath.Join("testdata", "errors", "*.py"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no diagnostic fixtures: %v", err)
	}
	for _, path := range files {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			name := filepath.Base(path)
			file := source.FromBytes(name, data)
			res := lexer.Lex(file)
			if len(res.Diagnostics) == 0 {
				t.Fatalf("fixture produced no diagnostics")
			}
			var buf bytes.Buffer
			if err := diagnostics.Render(&buf, file.Text(), res.Diagnostics, diagnostics.RenderOptions{Filename: name}); err != nil {
				t.Fatal(err)
			}
			golden := strings.TrimSuffix(path, ".py") + ".stderr"
			if *updateLexerGoldens {
				if err := os.WriteFile(golden, buf.Bytes(), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("missing golden %s; run go test ./internal/lexer -run TestGolden -update", golden)
			}
			if buf.String() != string(want) {
				t.Errorf("rendered diagnostics differ from %s\n--- got ---\n%s\n--- want ---\n%s", golden, buf.String(), want)
			}
		})
	}
}
