package cli

import (
	"os"
	"slices"
	"testing"
)

func TestResolveLibraryPaths(t *testing.T) {
	t.Parallel()
	sep := string(os.PathListSeparator)
	lookup := func(value string, found bool) func(string) (string, bool) {
		return func(name string) (string, bool) {
			if name != "SCUTE_LIBRARY_PATH" {
				return "", false
			}
			return value, found
		}
	}
	cases := []struct {
		name     string
		explicit []string
		env      string
		found    bool
		want     []string
	}{
		{"no env", []string{"/explicit"}, "", false, []string{"/explicit"}},
		{"empty env", nil, "", true, nil},
		{"one env root", nil, "/one", true, []string{"/one"}},
		{"split and ignore empty", nil, sep + "/one" + sep + sep + "/two" + sep, true, []string{"/one", "/two"}},
		{"explicit before env", []string{"/first", "/second"}, "/one" + sep + "/two", true, []string{"/first", "/second", "/one", "/two"}},
		{"duplicates cleaned and dropped", []string{"/one", "/one/.", "/first"}, "/one" + sep + "/first" + sep + "/two/" + sep, true, []string{"/one", "/first", "/two"}},
		{"missing roots preserved", []string{"/does/not/exist"}, "/also/missing", true, []string{"/does/not/exist", "/also/missing"}},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := resolveLibraryPaths(tc.explicit, lookup(tc.env, tc.found))
			if !slices.Equal(got, tc.want) {
				t.Errorf("resolveLibraryPaths = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveLibraryPathsDoesNotMutateExplicit(t *testing.T) {
	t.Parallel()
	explicit := make([]string, 1, 4)
	explicit[0] = "/explicit"
	got := resolveLibraryPaths(explicit, func(string) (string, bool) { return "/env", true })
	if len(explicit) != 1 || explicit[0] != "/explicit" {
		t.Fatalf("explicit = %q, want unchanged", explicit)
	}
	if explicit[:cap(explicit)][1] != "" {
		t.Error("resolveLibraryPaths wrote into the caller's slice backing array")
	}
	if want := []string{"/explicit", "/env"}; !slices.Equal(got, want) {
		t.Errorf("resolveLibraryPaths = %q, want %q", got, want)
	}
	got[0] = "/changed"
	if explicit[0] != "/explicit" {
		t.Error("result aliases the caller's explicit slice")
	}
}

func TestResolveLibraryPathsNilLookupUsesProcessEnvironment(t *testing.T) {
	t.Setenv("SCUTE_LIBRARY_PATH", "/from-env")
	got := resolveLibraryPaths(nil, nil)
	if want := []string{"/from-env"}; !slices.Equal(got, want) {
		t.Errorf("resolveLibraryPaths = %q, want %q", got, want)
	}
}
