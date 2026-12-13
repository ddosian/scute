package compiler

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

var updateIRGoldens = flag.Bool("update", false, "regenerate IR golden dumps")

func TestEvaluationOrder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		src   string
		order []string
		count []string
	}{
		{
			"binary", "x = f() + g() * h()\n",
			[]string{`LOAD_GLOBAL "f"`, `LOAD_GLOBAL "g"`, `LOAD_GLOBAL "h"`, "BINARY mult", "BINARY add"}, nil,
		},
		{
			"boolean_short_circuit", "x = a and b\n",
			[]string{`LOAD_GLOBAL "a"`, "TRUTH", "BRANCH", `LOAD_GLOBAL "b"`}, nil,
		},
		{
			"chained_comparison", "x = a < b < c\n",
			[]string{`LOAD_GLOBAL "a"`, `LOAD_GLOBAL "b"`, "COMPARE lt", "BRANCH", `LOAD_GLOBAL "c"`},
			[]string{`LOAD_GLOBAL "b"`},
		},
		{
			"conditional", "x = body() if condition() else other()\n",
			[]string{`LOAD_GLOBAL "condition"`, "BRANCH", `LOAD_GLOBAL "body"`, `LOAD_GLOBAL "other"`}, nil,
		},
		{
			"call_arguments", "call = target(a(), *b(), key=c(), **d())\n",
			[]string{`LOAD_GLOBAL "target"`, `LOAD_GLOBAL "a"`, `LOAD_GLOBAL "b"`, `LOAD_GLOBAL "c"`, `LOAD_GLOBAL "d"`}, nil,
		},
		{
			"dict_key_before_value", "mapping = {key(): value()}\n",
			[]string{`LOAD_GLOBAL "key"`, `LOAD_GLOBAL "value"`, "BUILD_MAP"}, nil,
		},
		{
			"annotated_assignment", "x: ann() = value()\n",
			[]string{`LOAD_GLOBAL "value"`, `STORE_GLOBAL "x"`, `LOAD_GLOBAL "ann"`, "STORE_ANNOTATION"}, nil,
		},
		{
			"augassign_target_once", "obj()[idx()] += rhs()\n",
			[]string{`LOAD_GLOBAL "obj"`, `LOAD_GLOBAL "idx"`, `LOAD_ITEM`, `LOAD_GLOBAL "rhs"`, "STORE_ITEM"},
			[]string{`LOAD_GLOBAL "obj"`, `LOAD_GLOBAL "idx"`, `LOAD_GLOBAL "rhs"`},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dump := ir.Sprint(lowerTestSource(t, tt.src))
			last := -1
			for _, marker := range tt.order {
				index := strings.Index(dump, marker)
				if index < 0 {
					t.Fatalf("dump does not contain %q:\n%s", marker, dump)
				}
				if index <= last {
					t.Fatalf("%q appears before an earlier evaluation step in:\n%s", marker, dump)
				}
				last = index
			}
			for _, marker := range tt.count {
				if got := strings.Count(dump, marker); got != 1 {
					t.Fatalf("%q appears %d times, want once:\n%s", marker, got, dump)
				}
			}
		})
	}
}

func TestCleanupOnNonLocalTransfer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		src  string
		last string
	}{
		{
			"return_through_finally",
			"def f():\n    try:\n        return g()\n    finally:\n        cleanup()\n",
			`RETURN`,
		},
		{
			"return_through_with",
			"def f():\n    with cm() as value:\n        return value\n",
			`RETURN`,
		},
		{
			"break_through_with",
			"def f():\n    while flag:\n        with cm():\n            break\n",
			"JUMP",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dump := ir.Sprint(lowerTestSource(t, tt.src))
			cleanup := strings.Index(dump, `LOAD_GLOBAL "cleanup"`)
			withExit := strings.Index(dump, "WITH_EXIT")
			last := strings.LastIndex(dump, tt.last)
			if last < 0 {
				t.Fatalf("dump missing %q:\n%s", tt.last, dump)
			}
			switch tt.name {
			case "return_through_finally":
				if cleanup < 0 || cleanup > last {
					t.Fatalf("finally cleanup does not run before return:\n%s", dump)
				}
			default:
				if withExit < 0 || withExit > last {
					t.Fatalf("with exit does not run before transfer:\n%s", dump)
				}
			}
		})
	}
}

func TestGoldenIR(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join("testdata", "ir", "*.py"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no IR fixtures: %v", err)
	}
	for _, path := range files {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			program := lowerFixture(t, path)
			got := ir.Sprint(program)
			if again := ir.Sprint(program); again != got {
				t.Fatal("IR dump is not deterministic")
			}
			golden := strings.TrimSuffix(path, ".py") + ".ir"
			if *updateIRGoldens {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("missing IR golden %s; run go test ./internal/compiler -run TestGoldenIR -update", golden)
			}
			if got != string(want) {
				t.Errorf("IR differs from %s\n--- got ---\n%s\n--- want ---\n%s", golden, got, want)
			}
		})
	}
}
