package native_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/compiler"
)

func runNativeModules(t *testing.T, mainSource string, modules map[string]string) nativeRun {
	t.Helper()
	dir := t.TempDir()
	for name, source := range modules {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	main := filepath.Join(dir, "main.py")
	if err := os.WriteFile(main, []byte(mainSource), 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var stdout, stderr bytes.Buffer
	res, err := compiler.New().Run(ctx, compiler.Options{
		Filename: main,
		Source:   []byte(mainSource),
	}, nil, &stdout, &stderr)
	if err != nil {
		t.Fatalf("Run: %v (stderr: %s)", err, stderr.String())
	}
	return nativeRun{stdout: stdout.String(), stderr: stderr.String(), status: res.ExitStatus}
}

func TestNativeLocalImports(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	tests := []struct {
		name    string
		main    string
		modules map[string]string
		want    string
	}{
		{
			name: "import_module_and_from_import",
			main: "import helper\nfrom helper import add, VALUE\nprint(helper.VALUE)\nprint(helper.add(2, 3))\nprint(add(VALUE, 8))\n",
			modules: map[string]string{
				"helper.py": "VALUE = 42\n\ndef add(a, b):\n    return a + b\n",
			},
			want: "42\n5\n50\n",
		},
		{
			name: "module_top_level_runs_once",
			main: "import once\nimport once\nfrom once import VALUE\nprint(VALUE)\nprint(once.VALUE)\n",
			modules: map[string]string{
				"once.py": "print('init once')\nVALUE = 7\n",
			},
			want: "init once\n7\n7\n",
		},
		{
			name: "module_functions_use_builtins",
			main: "import lib\nprint(lib.count('abcd'))\nprint(lib.make())\n",
			modules: map[string]string{
				"lib.py": "def count(value):\n    return len(value)\n\ndef make():\n    return sorted([3, 1, 2])\n",
			},
			want: "4\n[1, 2, 3]\n",
		},
		{
			name: "star_import",
			main: "from lib import *\nprint(PUBLIC)\nprint(twice(4))\n",
			modules: map[string]string{
				"lib.py": "PUBLIC = 11\n_hidden = 99\n\ndef twice(x):\n    return x * 2\n",
			},
			want: "11\n8\n",
		},
		{
			name: "transitive_import",
			main: "import outer\nprint(outer.total())\n",
			modules: map[string]string{
				"outer.py": "import inner\n\ndef total():\n    return inner.VALUE + 1\n",
				"inner.py": "VALUE = 41\n",
			},
			want: "42\n",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := runNativeModules(t, tt.main, tt.modules)
			if got.status != 0 {
				t.Fatalf("exit = %d, stderr = %s", got.status, got.stderr)
			}
			if got.stdout != tt.want {
				t.Errorf("stdout = %q, want %q", got.stdout, tt.want)
			}
		})
	}
}
