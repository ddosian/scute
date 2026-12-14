package version_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/version"
)

func TestDefaults(t *testing.T) {
	t.Parallel()
	if version.Version == "" {
		t.Error("Version is empty")
	}
	if version.Commit == "" || version.BuildDate == "" {
		t.Error("link-time metadata defaults must be non-empty")
	}
	if got, want := version.Short(), "scute "+version.Version; got != want {
		t.Errorf("Short() = %q, want %q", got, want)
	}
}

func TestGoToolchain(t *testing.T) {
	t.Parallel()
	got := version.GoToolchain()
	if !strings.HasPrefix(got, runtime.Version()) {
		t.Errorf("GoToolchain() = %q, want prefix %q", got, runtime.Version())
	}
	if !strings.Contains(got, runtime.GOOS+"/"+runtime.GOARCH) {
		t.Errorf("GoToolchain() = %q, want platform %s/%s", got, runtime.GOOS, runtime.GOARCH)
	}
}

func TestStringIncludesAllFields(t *testing.T) {
	t.Parallel()
	got := version.String()
	for _, want := range []string{version.Version, version.Commit, version.BuildDate, runtime.Version()} {
		if !strings.Contains(got, want) {
			t.Errorf("String() missing %q:\n%s", want, got)
		}
	}
}

func TestStringAndShortFormatting(t *testing.T) {
	t.Parallel()
	if got, want := version.Short(), "scute "+version.Version; got != want {
		t.Errorf("Short() = %q, want %q", got, want)
	}
	want := "scute " + version.Version + "\n" +
		"commit:  " + version.Commit + "\n" +
		"built:   " + version.BuildDate + "\n" +
		"go:      " + version.GoToolchain() + "\n"
	if got := version.String(); got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}
