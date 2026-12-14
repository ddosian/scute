package corpus_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateCorpus(t *testing.T) {
	t.Parallel()

	base := func() *manifestConfig {
		return &manifestConfig{
			Schema:      1,
			Description: "test corpus",
			Programs: []program{
				{Name: "alpha", Category: "text processing"},
				{Name: "bundle", Category: "imports", MultiFile: true},
				{
					Name:     "boundary_thing",
					Category: "boundary: thing",
					ExpectedFailure: &expectedFailure{
						Kind:          "boundary",
						Reason:        "thing is unsupported",
						ScuteExit:     intPointer(1),
						ErrorContains: []string{"not supported"},
					},
				},
			},
		}
	}

	tests := []struct {
		name  string
		setup func(t *testing.T, root string) *manifestConfig
		want  []string
	}{
		{
			name: "valid",
			setup: func(t *testing.T, root string) *manifestConfig {
				writeCorpusFile(t, root, "programs/alpha/main.py", "print(1)\n")
				writeCorpusFile(t, root, "programs/bundle/main.py", "print(2)\n")
				writeCorpusFile(t, root, "programs/bundle/helper.py", "value = 2\n")
				writeCorpusFile(t, root, "programs/boundary_thing/main.py", "print(3)\n")
				return base()
			},
		},
		{
			name: "missing program directory",
			setup: func(t *testing.T, root string) *manifestConfig {
				writeCorpusFile(t, root, "programs/alpha/main.py", "print(1)\n")
				writeCorpusFile(t, root, "programs/bundle/main.py", "print(2)\n")
				writeCorpusFile(t, root, "programs/bundle/helper.py", "value = 2\n")
				writeCorpusFile(t, root, "programs/boundary_thing/main.py", "print(3)\n")
				config := base()
				config.Programs = append(config.Programs, program{Name: "ghost", Category: "text"})
				return config
			},
			want: []string{"manifest lists program ghost"},
		},
		{
			name: "unlisted directory",
			setup: func(t *testing.T, root string) *manifestConfig {
				writeCorpusFile(t, root, "programs/alpha/main.py", "print(1)\n")
				writeCorpusFile(t, root, "programs/bundle/main.py", "print(2)\n")
				writeCorpusFile(t, root, "programs/bundle/helper.py", "value = 2\n")
				writeCorpusFile(t, root, "programs/boundary_thing/main.py", "print(3)\n")
				writeCorpusFile(t, root, "programs/stray/main.py", "print(4)\n")
				return base()
			},
			want: []string{"programs/stray is not listed"},
		},
		{
			name: "stray file",
			setup: func(t *testing.T, root string) *manifestConfig {
				writeCorpusFile(t, root, "programs/alpha/main.py", "print(1)\n")
				writeCorpusFile(t, root, "programs/bundle/main.py", "print(2)\n")
				writeCorpusFile(t, root, "programs/bundle/helper.py", "value = 2\n")
				writeCorpusFile(t, root, "programs/boundary_thing/main.py", "print(3)\n")
				writeCorpusFile(t, root, "programs/README.txt", "not a program\n")
				return base()
			},
			want: []string{"programs/README.txt is not a program directory"},
		},
		{
			name: "duplicate program",
			setup: func(t *testing.T, root string) *manifestConfig {
				writeCorpusFile(t, root, "programs/alpha/main.py", "print(1)\n")
				writeCorpusFile(t, root, "programs/bundle/main.py", "print(2)\n")
				writeCorpusFile(t, root, "programs/bundle/helper.py", "value = 2\n")
				writeCorpusFile(t, root, "programs/boundary_thing/main.py", "print(3)\n")
				config := base()
				config.Programs = append(config.Programs, program{Name: "alpha", Category: "text"})
				return config
			},
			want: []string{`duplicate program "alpha"`},
		},
		{
			name: "single-file program has another module",
			setup: func(t *testing.T, root string) *manifestConfig {
				writeCorpusFile(t, root, "programs/alpha/main.py", "print(1)\n")
				writeCorpusFile(t, root, "programs/alpha/extra.py", "value = 1\n")
				writeCorpusFile(t, root, "programs/bundle/main.py", "print(2)\n")
				writeCorpusFile(t, root, "programs/bundle/helper.py", "value = 2\n")
				writeCorpusFile(t, root, "programs/boundary_thing/main.py", "print(3)\n")
				return base()
			},
			want: []string{"program alpha is marked single-file"},
		},
		{
			name: "multi-file program has no module",
			setup: func(t *testing.T, root string) *manifestConfig {
				writeCorpusFile(t, root, "programs/alpha/main.py", "print(1)\n")
				writeCorpusFile(t, root, "programs/bundle/main.py", "print(2)\n")
				writeCorpusFile(t, root, "programs/boundary_thing/main.py", "print(3)\n")
				return base()
			},
			want: []string{"program bundle is marked multi_file"},
		},
		{
			name: "expected failure pins nothing",
			setup: func(t *testing.T, root string) *manifestConfig {
				writeCorpusFile(t, root, "programs/alpha/main.py", "print(1)\n")
				writeCorpusFile(t, root, "programs/bundle/main.py", "print(2)\n")
				writeCorpusFile(t, root, "programs/bundle/helper.py", "value = 2\n")
				writeCorpusFile(t, root, "programs/boundary_thing/main.py", "print(3)\n")
				config := base()
				config.Programs[2].ExpectedFailure = &expectedFailure{Kind: "boundary", ScuteExit: intPointer(1)}
				return config
			},
			want: []string{"expected failure with no reason", "expected failure with no pinned diagnostic"},
		},
		{
			name: "boundary expects success",
			setup: func(t *testing.T, root string) *manifestConfig {
				writeCorpusFile(t, root, "programs/alpha/main.py", "print(1)\n")
				writeCorpusFile(t, root, "programs/bundle/main.py", "print(2)\n")
				writeCorpusFile(t, root, "programs/bundle/helper.py", "value = 2\n")
				writeCorpusFile(t, root, "programs/boundary_thing/main.py", "print(3)\n")
				config := base()
				config.Programs[2].ExpectedFailure.ScuteExit = intPointer(0)
				return config
			},
			want: []string{"boundary failure but expects exit 0"},
		},
		{
			name: "boundary category mismatch",
			setup: func(t *testing.T, root string) *manifestConfig {
				writeCorpusFile(t, root, "programs/alpha/main.py", "print(1)\n")
				writeCorpusFile(t, root, "programs/bundle/main.py", "print(2)\n")
				writeCorpusFile(t, root, "programs/bundle/helper.py", "value = 2\n")
				writeCorpusFile(t, root, "programs/boundary_thing/main.py", "print(3)\n")
				config := base()
				config.Programs[2].Category = "defect: thing"
				return config
			},
			want: []string{"category does not start with \"boundary:\""},
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			config := tc.setup(t, root)
			got := validateCorpus(root, config)
			if len(tc.want) == 0 {
				if len(got) != 0 {
					t.Fatalf("validateCorpus returned problems:\n  %s", strings.Join(got, "\n  "))
				}
				return
			}
			for _, fragment := range tc.want {
				found := false
				for _, problem := range got {
					if strings.Contains(problem, fragment) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("problems %q do not contain %q", got, fragment)
				}
			}
		})
	}
}

func TestLoadManifestIsStrict(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name:    "valid",
			content: `{"schema":1,"description":"x","programs":[{"name":"a","category":"c"}]}`,
		},
		{
			name:    "unknown field",
			content: `{"schema":1,"description":"x","programs":[],"surprise":true}`,
			wantErr: "unknown field",
		},
		{
			name:    "trailing data",
			content: `{"schema":1,"description":"x","programs":[]} {"schema":1}`,
			wantErr: "trailing data",
		},
		{
			name:    "invalid json",
			content: `{"schema":`,
			wantErr: "decoding manifest",
		},
	}
	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "manifest.json")
			if err := os.WriteFile(path, []byte(tc.content), 0o644); err != nil {
				t.Fatalf("writing manifest: %v", err)
			}
			_, err := loadManifest(path)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("loadManifest: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("loadManifest error = %v, want containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestExpectedFailureProblems(t *testing.T) {
	t.Parallel()
	exit := 1
	ef := &expectedFailure{
		Kind:          "boundary",
		Reason:        "unsupported",
		ScuteExit:     &exit,
		ErrorContains: []string{"not supported"},
	}
	got := runResult{exit: 1, stderr: "scute: run: native: thing is not supported yet\n"}
	if problems := expectedFailureProblems(ef, got); len(problems) != 0 {
		t.Fatalf("expected failure problems: %v", problems)
	}
	got = runResult{exit: 0, stderr: "all good"}
	problems := expectedFailureProblems(ef, got)
	if len(problems) != 2 {
		t.Fatalf("problems = %v, want exit and stderr problems", problems)
	}
}

func writeCorpusFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating %s: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

func intPointer(value int) *int {
	return &value
}
