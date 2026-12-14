package corpus_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/pkg/diagnostics"
)

// TestCorpusOptimizedAndUnoptimizedAgree runs every program in the real-world
// corpus twice — once with the default optimised pipeline and once with
// optimisation disabled — and compares stdout, stderr and exit status.
//
// Coverage: every program listed in manifest.json (20 at Phase 7 close:
// 12 passing programs, 4 regression programs originally recorded as defects but
// now fixed, and 4 pinned expected-boundary failures). Expected failures must
// keep showing their pinned exit/diagnostic contract under both builds, while
// the optimised and unoptimised results must be byte-identical; the test never
// requires a boundary program to exit 0.
func TestCorpusOptimizedAndUnoptimizedAgree(t *testing.T) {
	requireClang(t)

	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatalf("resolving corpus root: %v", err)
	}
	config, err := loadManifest(filepath.Join(root, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if problems := validateCorpus(root, config); len(problems) > 0 {
		t.Fatalf("corpus manifest is invalid:\n  %s", strings.Join(problems, "\n  "))
	}

	programs := append([]program(nil), config.Programs...)
	sort.Slice(programs, func(i, j int) bool { return programs[i].Name < programs[j].Name })

	for _, p := range programs {
		p := p
		t.Run(p.Name, func(t *testing.T) {
			t.Parallel()

			mainPath := filepath.Join(root, "programs", p.Name, "main.py")
			optimized := runCorpusBuild(t, mainPath, false)
			unoptimized := runCorpusBuild(t, mainPath, true)

			if optimized.stdout != unoptimized.stdout {
				t.Errorf("stdout differs\n--- optimised ---\n%s\n--- unoptimised ---\n%s",
					optimized.stdout, unoptimized.stdout)
			}
			if optimized.stderr != unoptimized.stderr {
				t.Errorf("stderr differs\n--- optimised ---\n%s\n--- unoptimised ---\n%s",
					optimized.stderr, unoptimized.stderr)
			}
			if optimized.exit != unoptimized.exit {
				t.Errorf("exit status differs: optimised %d, unoptimised %d",
					optimized.exit, unoptimized.exit)
			}

			if p.ExpectedFailure == nil {
				if optimized.exit != 0 || optimized.stderr != "" {
					t.Errorf("program %s is not clean under optimisation: exit=%d stderr=%q",
						p.Name, optimized.exit, optimized.stderr)
				}
				return
			}
			for _, build := range []struct {
				name string
				got  runResult
			}{
				{"optimised", optimized},
				{"unoptimised", unoptimized},
			} {
				if problems := expectedFailureProblems(p.ExpectedFailure, build.got); len(problems) > 0 {
					t.Errorf("%s build no longer shows the pinned expected failure for %s:\n  %s\nexit=%d\nstdout:\n%s\nstderr:\n%s",
						build.name, p.Name, strings.Join(problems, "\n  "),
						build.got.exit, build.got.stdout, build.got.stderr)
				}
			}
		})
	}
}

// runCorpusBuild compiles and runs one corpus program in-process with
// optimisation enabled or disabled. Compile-time and driver errors are mapped
// to the same stderr text and exit status as `scute run` so the manifest's
// pinned diagnostic contract is checked against the real CLI-shaped output.
func runCorpusBuild(t *testing.T, mainPath string, disableOptimization bool) runResult {
	t.Helper()

	source, err := os.ReadFile(mainPath)
	if err != nil {
		t.Fatalf("reading %s: %v", mainPath, err)
	}
	driver := compiler.New()
	var stdout, stderr bytes.Buffer
	res, err := driver.Run(context.Background(), compiler.Options{
		Filename:            mainPath,
		Source:              source,
		DisableOptimization: disableOptimization,
	}, strings.NewReader(""), &stdout, &stderr)
	result := runResult{
		stdout: normalizeNewlines(stdout.String()),
		stderr: normalizeNewlines(stderr.String()),
		exit:   res.ExitStatus,
	}

	if res.HasErrors() {
		result.exit = 1
		if res.File != nil {
			var rendered bytes.Buffer
			opts := diagnostics.RenderOptions{Filename: res.File.Name()}
			for i, d := range res.Diagnostics {
				if i > 0 {
					fmt.Fprintln(&rendered)
				}
				src := res.File.Text()
				if name := d.Filename; name != "" && name != res.File.Name() {
					if data, readErr := os.ReadFile(name); readErr == nil {
						src = data
					}
				}
				_ = diagnostics.Render(&rendered, src, []diagnostics.Diagnostic{d}, opts)
			}
			result.stderr = normalizeNewlines(rendered.String())
		}
		return result
	}

	if err != nil {
		result.exit = 1
		switch {
		case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			result.stderr += "scute: run: interrupted\n"
		case compiler.IsUnimplemented(err), compiler.IsUnsupported(err):
			result.stderr += fmt.Sprintf("scute: run: %v\n", err)
		default:
			result.stderr += fmt.Sprintf("scute: run: internal error: %v\n", err)
		}
	}
	return result
}
