package native_test

import (
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/native"
)

func TestParseTarget(t *testing.T) {
	t.Parallel()

	targets := native.SupportedTargets()
	if len(targets) != 6 {
		t.Fatalf("SupportedTargets returned %d targets, want 6", len(targets))
	}
	for _, target := range targets {
		target := target
		t.Run(target.String(), func(t *testing.T) {
			t.Parallel()
			got, err := native.ParseTarget(target.String())
			if err != nil {
				t.Fatalf("ParseTarget(%q): %v", target.String(), err)
			}
			if got != target {
				t.Errorf("ParseTarget(%q) = %v, want %v", target.String(), got, target)
			}
			if got.IsHost() != (target == native.HostTarget()) {
				t.Errorf("%s IsHost() = %v", target, got.IsHost())
			}
		})
	}
}

func TestParseTargetDefaultsToHost(t *testing.T) {
	t.Parallel()

	got, err := native.ParseTarget("")
	if err != nil {
		t.Fatalf("ParseTarget(\"\"): %v", err)
	}
	if host := native.HostTarget(); got != host {
		t.Errorf("ParseTarget(\"\") = %v, want host %v", got, host)
	}
}

func TestParseTargetRejectsUnknown(t *testing.T) {
	t.Parallel()

	for _, spec := range []string{"plan9/amd64", "linux/386", "macos/arm64", "linux/arm64/extra"} {
		_, err := native.ParseTarget(spec)
		if err == nil {
			t.Errorf("ParseTarget(%q) succeeded", spec)
			continue
		}
		if !strings.Contains(err.Error(), "unsupported target") {
			t.Errorf("ParseTarget(%q) error = %q, want unsupported target", spec, err)
		}
	}
}

func TestSupportedTargetsReturnsCopy(t *testing.T) {
	t.Parallel()

	targets := native.SupportedTargets()
	targets[0] = native.Target{GOOS: "plan9", GOARCH: "amd64"}
	if native.SupportedTargets()[0].GOOS == "plan9" {
		t.Fatal("SupportedTargets exposed its backing slice")
	}
}
