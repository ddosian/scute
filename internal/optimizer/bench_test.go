package optimizer_test

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

var benchmarkFixtures = []struct {
	name string
	path string
}{
	{"hello", filepath.Join("..", "..", "examples", "hello.py")},
	{"native_basics", filepath.Join("..", "..", "tests", "fixtures", "semantics", "native_basics.py")},
	{"native_fold", filepath.Join("testdata", "native_fold.py")},
}

// BenchmarkCompile measures frontend, lowering and (when enabled) optimisation
// to IR. It does not invoke clang.
func BenchmarkCompile(b *testing.B) {
	for _, fixture := range benchmarkFixtures {
		source, err := os.ReadFile(fixture.path)
		if err != nil {
			b.Fatalf("reading %s: %v", fixture.path, err)
		}
		for _, optimized := range []bool{true, false} {
			name := "optimized"
			if !optimized {
				name = "unoptimized"
			}
			b.Run(fixture.name+"/"+name, func(b *testing.B) {
				driver := compiler.New()
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					_, err := driver.Compile(context.Background(), compiler.Options{
						Filename:            fixture.name + ".py",
						Source:              source,
						DisableOptimization: !optimized,
					})
					if err != nil {
						b.Fatalf("Compile: %v", err)
					}
				}
			})
		}
	}
}

// BenchmarkNativeBuild measures a full native build including clang.
func BenchmarkNativeBuild(b *testing.B) {
	source, err := os.ReadFile(filepath.Join("..", "..", "examples", "hello.py"))
	if err != nil {
		b.Fatalf("reading hello.py: %v", err)
	}
	dir := b.TempDir()
	driver := compiler.New()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		output := filepath.Join(dir, "hello")
		if _, err := driver.Build(context.Background(), compiler.Options{
			Filename: "hello.py",
			Source:   source,
		}, output); err != nil {
			b.Skipf("native toolchain unavailable: %v", err)
		}
	}
}

// BenchmarkNativeRun measures process startup plus execution of a prebuilt
// executable. The build happens before the timer starts.
func BenchmarkNativeRun(b *testing.B) {
	fixtures := []struct {
		name string
		path string
	}{
		{"hello", filepath.Join("..", "..", "examples", "hello.py")},
		{"native_basics", filepath.Join("..", "..", "tests", "fixtures", "semantics", "native_basics.py")},
	}
	for _, fixture := range fixtures {
		source, err := os.ReadFile(fixture.path)
		if err != nil {
			b.Fatalf("reading %s: %v", fixture.path, err)
		}
		b.Run(fixture.name, func(b *testing.B) {
			benchmarkRunProgram(b, fixture.name, source, false)
		})
	}
}

// BenchmarkNativeRunFoldLoop shows the execution difference of folding a
// constant expression inside a loop.
func BenchmarkNativeRunFoldLoop(b *testing.B) {
	source, err := os.ReadFile(filepath.Join("testdata", "native_bench.py"))
	if err != nil {
		b.Fatalf("reading benchmark fixture: %v", err)
	}
	b.Run("optimized", func(b *testing.B) {
		benchmarkRunProgram(b, "native_bench.py", source, false)
	})
	b.Run("unoptimized", func(b *testing.B) {
		benchmarkRunProgram(b, "native_bench.py", source, true)
	})
}

func benchmarkRunProgram(b *testing.B, name string, source []byte, disableOptimization bool) {
	b.Helper()
	driver := compiler.New()
	res, err := driver.Compile(context.Background(), compiler.Options{
		Filename:            name,
		Source:              source,
		DisableOptimization: disableOptimization,
	})
	if err != nil {
		b.Fatalf("Compile: %v", err)
	}
	artifact, err := native.Compile(context.Background(), res.IR, native.Options{})
	if err != nil {
		b.Skipf("native toolchain unavailable: %v", err)
	}
	if artifact.TempDir != "" {
		b.Cleanup(func() { os.RemoveAll(artifact.TempDir) })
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
