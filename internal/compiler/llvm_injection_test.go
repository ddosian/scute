package compiler_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// TestLLVMIRCannotBeInjectedThroughStringsOrFilename checks that decoded
// string literals and the display filename cannot introduce new LLVM IR
// directives when the backend emits textual LLVM IR.
func TestLLVMIRCannotBeInjectedThroughStringsOrFilename(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	source := "s = \"\\x22\\n@evil = global i64 0\\ndefine i32 @main() { ret i32 1 }\\n\"\nprint(s)\n"
	filename := filepath.Join(dir, "evil\n@injected = global i64 0\n.py")
	res, err := compiler.New().Compile(context.Background(), compiler.Options{
		Filename: filename,
		Source:   []byte(source),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if res.HasErrors() {
		t.Fatalf("diagnostics: %v", res.Diagnostics)
	}
	text, err := native.EmitLLVM(res.IR)
	if err != nil {
		t.Fatalf("EmitLLVM: %v", err)
	}
	mainDefines := 0
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		for _, injected := range []string{
			"@evil = global i64 0",
			"@injected = global i64 0",
			"define i32 @main() { ret i32 1 }",
		} {
			if trimmed == injected {
				t.Fatalf("source injected top-level LLVM IR %q:\n%s", injected, text)
			}
		}
		if strings.HasPrefix(trimmed, "define i32 @main()") {
			mainDefines++
		}
	}
	if mainDefines != 1 {
		t.Fatalf("emitted IR has %d @main definitions, want 1:\n%s", mainDefines, text)
	}
}
