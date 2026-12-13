package semantic_test

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/lexer"
	"github.com/ddosian/scute/internal/parser"
	"github.com/ddosian/scute/internal/semantic"
	"github.com/ddosian/scute/internal/source"
	"github.com/ddosian/scute/pkg/diagnostics"
)

var updateSemanticGoldens = flag.Bool("update", false, "regenerate semantic golden dumps")

func TestGoldenScopes(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join("testdata", "*.py"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no semantic fixtures: %v", err)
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
			lexed := lexer.Lex(file)
			if lexed.HasErrors() {
				t.Fatalf("lexical errors:\n%s", render(lexed.Diagnostics))
			}
			parsed := parser.Parse(file, lexed.Tokens)
			if parsed.HasErrors() {
				t.Fatalf("parse errors:\n%s", render(parsed.Diagnostics))
			}
			res := semantic.Analyze(file, parsed.Module)
			if res.HasErrors() {
				var b strings.Builder
				_ = diagnostics.Render(&b, file.Text(), res.Diagnostics, diagnostics.RenderOptions{Filename: file.Name()})
				t.Fatalf("semantic errors:\n%s", b.String())
			}
			got := semantic.Dump(res.Info)
			if again := semantic.Dump(res.Info); again != got {
				t.Fatal("semantic dump is not deterministic")
			}
			golden := strings.TrimSuffix(path, ".py") + ".sym"
			if *updateSemanticGoldens {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("missing golden %s; run go test ./internal/semantic -run TestGoldenScopes -update", golden)
			}
			if got != string(want) {
				t.Errorf("symbol table differs from %s\n--- got ---\n%s\n--- want ---\n%s", golden, got, want)
			}
		})
	}
}
