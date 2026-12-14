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

// runNativeTree compiles and runs mainSource with a tree of additional files.
// Slash-separated names in files create package directories.
func runNativeTree(t *testing.T, mainSource string, files map[string]string) nativeRun {
	t.Helper()
	dir := t.TempDir()
	for name, source := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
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

func TestNativePackages(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	tests := []struct {
		name  string
		main  string
		files map[string]string
		want  string
	}{
		{
			name: "package_init_and_submodule_run_once",
			main: "import pkg\nimport pkg.mod\nfrom pkg import mod\nfrom pkg.mod import VALUE\nprint(pkg.VALUE, mod.VALUE, VALUE)\n",
			files: map[string]string{
				"pkg/__init__.py": "print('pkg init')\nVALUE = 10\n",
				"pkg/mod.py":      "print('mod init')\nVALUE = 20\n",
			},
			want: "pkg init\nmod init\n10 20 20\n",
		},
		{
			name: "from_package_import_submodule",
			main: "from pkg import mod\nprint(mod.VALUE)\n",
			files: map[string]string{
				"pkg/__init__.py": "print('pkg init')\n",
				"pkg/mod.py":      "print('mod init')\nVALUE = 4\n",
			},
			want: "pkg init\nmod init\n4\n",
		},
		{
			name: "relative_imports_read_package_values",
			main: "import pkg\nprint(pkg.sub.TOTAL)\nprint(pkg.sub.helper.twice(3))\n",
			files: map[string]string{
				"pkg/__init__.py":     "VALUE = 1\nfrom . import sub\n",
				"pkg/sub/__init__.py": "from .. import VALUE\nfrom . import helper\nTOTAL = VALUE + helper.OFFSET\n",
				"pkg/sub/helper.py":   "OFFSET = 2\n\ndef twice(x):\n    return x * 2\n",
			},
			want: "3\n6\n",
		},
		{
			name: "package_imports_own_submodule",
			main: "import pkg\nprint(pkg.mod.VALUE)\nprint(pkg.VALUE)\n",
			files: map[string]string{
				"pkg/__init__.py": "import pkg.mod\nVALUE = 1\n",
				"pkg/mod.py":      "VALUE = 2\nprint('mod init')\n",
			},
			want: "mod init\n2\n1\n",
		},
		{
			name: "import_submodule_as_alias",
			main: "import pkg.mod as m\nimport pkg.mod\nprint(m.VALUE)\nprint(pkg.mod.VALUE)\nprint(pkg.__name__, m.__name__)\n",
			files: map[string]string{
				"pkg/__init__.py": "",
				"pkg/mod.py":      "VALUE = 6\n",
			},
			want: "6\n6\npkg pkg.mod\n",
		},
		{
			name: "star_import_from_package",
			main: "from pkg import *\nprint(A)\nprint(sub.VALUE)\n",
			files: map[string]string{
				"pkg/__init__.py": "A = 1\n_hidden = 2\nfrom . import sub\n",
				"pkg/sub.py":      "VALUE = 3\n",
			},
			want: "1\n3\n",
		},
		{
			name: "package_path_holds_the_package_directory",
			main: "import pkg\nprint(len(pkg.__path__))\nprint(pkg.__path__[0].endswith('pkg'))\n",
			files: map[string]string{
				"pkg/__init__.py": "",
			},
			want: "1\nTrue\n",
		},
		{
			name: "namespace_package",
			main: "import namespace.mod\nfrom namespace import other\nprint(namespace.mod.VALUE)\nprint(other.VALUE)\n",
			files: map[string]string{
				"namespace/mod.py":   "VALUE = 3\n",
				"namespace/other.py": "VALUE = 4\n",
			},
			want: "3\n4\n",
		},
		{
			name: "local_module_shadows_builtin_module",
			main: "import math\nfrom math import twice\nprint(math.VALUE)\nprint(twice(2))\n",
			files: map[string]string{
				"math.py": "VALUE = 5\n\ndef twice(x):\n    return x * 2\n",
			},
			want: "5\n4\n",
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := runNativeTree(t, tt.main, tt.files)
			if got.status != 0 {
				t.Fatalf("exit = %d, stderr = %s", got.status, got.stderr)
			}
			if got.stdout != tt.want {
				t.Errorf("stdout = %q, want %q", got.stdout, tt.want)
			}
		})
	}
}
