package native_test

import (
	"context"
	"io"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// BenchmarkNativeInlineCacheLookup runs a warm native executable whose loop
// performs repeated instance attribute reads, method calls and string-key dict
// subscripts. It measures the end-to-end execution cost of the inline cache hit
// paths rather than compile time.
func BenchmarkNativeInlineCacheLookup(b *testing.B) {
	source := []byte(`class C:
    def __init__(self):
        self.x = 7
    def value(self):
        return self.x

c = C()
table = {"a": 1, "b": 2}
total = 0
i = 0
while i < 200000:
    total = total + c.x + c.value() + table["a"]
    i = i + 1
print(total)
`)
	ctx := context.Background()
	driver := compiler.New()
	res, err := driver.Compile(ctx, compiler.Options{
		Filename: "inline_cache_bench.py",
		Source:   source,
	})
	if err != nil {
		b.Fatalf("Compile: %v", err)
	}
	output := filepath.Join(b.TempDir(), "program")
	artifact, err := native.Compile(ctx, res.IR, native.Options{Output: output})
	if err != nil {
		b.Skipf("native toolchain unavailable: %v", err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cmd := exec.Command(artifact.Path)
		cmd.Stdout = io.Discard
		cmd.Stderr = io.Discard
		if err := cmd.Run(); err != nil {
			b.Fatalf("running executable: %v", err)
		}
	}
}
