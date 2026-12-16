package cli

import (
	"os"
	"slices"
	"testing"
)

func TestResolveImportPaths(t *testing.T) {
	t.Parallel()
	sep := string(os.PathListSeparator)
	lookup := func(value string, found bool) func(string) (string, bool) {
		return func(name string) (string, bool) {
			if name != "PYTHONPATH" {
				return "", false
			}
			return value, found
		}
	}
	cases := []struct {
		name       string
		explicit   []string
		pythonPath string
		found      bool
		want       []string
	}{
		{"no pythonpath", []string{"/explicit"}, "", false, []string{"/explicit"}},
		{"empty pythonpath", nil, "", true, nil},
		{"one root", nil, "/one", true, []string{"/one"}},
		{"split and ignore empty", nil, sep + "/one" + sep + sep + "/two" + sep, true, []string{"/one", "/two"}},
		{"explicit before pythonpath", []string{"/first", "/second"}, "/one" + sep + "/two", true, []string{"/first", "/second", "/one", "/two"}},
		{"duplicates are cleaned and dropped", []string{"/one", "/one/.", "/first"}, "/one" + sep + "/first" + sep + "/two/" + sep, true, []string{"/one", "/first", "/two"}},
		{"missing roots are preserved", []string{"/does/not/exist"}, "/also/missing", true, []string{"/does/not/exist", "/also/missing"}},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := resolveImportPaths(tc.explicit, lookup(tc.pythonPath, tc.found))
			if !slices.Equal(got, tc.want) {
				t.Errorf("resolveImportPaths = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveImportPathsDoesNotMutateExplicit(t *testing.T) {
	t.Parallel()
	explicit := make([]string, 1, 4)
	explicit[0] = "/explicit"
	got := resolveImportPaths(explicit, func(string) (string, bool) { return "/env", true })
	if len(explicit) != 1 || explicit[0] != "/explicit" {
		t.Fatalf("explicit = %q, want unchanged", explicit)
	}
	if explicit[:cap(explicit)][1] != "" {
		t.Error("resolveImportPaths wrote into the caller's slice backing array")
	}
	if want := []string{"/explicit", "/env"}; !slices.Equal(got, want) {
		t.Errorf("resolveImportPaths = %q, want %q", got, want)
	}
	got[0] = "/changed"
	if explicit[0] != "/explicit" {
		t.Error("result aliases the caller's explicit slice")
	}
}

func TestResolveImportPathsNilLookupUsesProcessEnvironment(t *testing.T) {
	t.Setenv("PYTHONPATH", "/from-env")
	got := resolveImportPaths(nil, nil)
	if want := []string{"/from-env"}; !slices.Equal(got, want) {
		t.Errorf("resolveImportPaths = %q, want %q", got, want)
	}
}
