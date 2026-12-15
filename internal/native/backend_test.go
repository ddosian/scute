package native

import "testing"

func TestClangArgsPassesWindowsSystemLibraryToLinker(t *testing.T) {
	t.Parallel()

	target := Target{GOOS: "windows", GOARCH: "amd64"}
	args, err := clangArgs(target, target, "program.exe", "module.ll", "runtime.s", "/tmp/support")
	if err != nil {
		t.Fatalf("clangArgs: %v", err)
	}
	var found bool
	for _, arg := range args {
		if arg == "kernel32.lib" {
			t.Fatalf("kernel32.lib passed as a clang input file: %v", args)
		}
		if arg == "-Wl,kernel32.lib" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing -Wl,kernel32.lib in args: %v", args)
	}
	if !containsArg(args, "-O2") {
		t.Fatalf("missing -O2 in args: %v", args)
	}
}

func TestClangArgsCrossTarget(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		target    Target
		host      Target
		want      []string
		notWanted []string
	}{
		{
			name:   "macOS arm64 from Linux",
			target: Target{GOOS: "darwin", GOARCH: "arm64"},
			host:   Target{GOOS: "linux", GOARCH: "amd64"},
			want: []string{
				"-target", "arm64-apple-macos11", "-fuse-ld=lld",
				"-L/tmp/support", "-lSystem", "-Wl,-e,_start",
			},
		},
		{
			name:   "Windows arm64 from macOS",
			target: Target{GOOS: "windows", GOARCH: "arm64"},
			host:   Target{GOOS: "darwin", GOARCH: "arm64"},
			want: []string{
				"-target", "aarch64-pc-windows-msvc", "-fuse-ld=lld",
				"-Wl,-libpath:/tmp/support", "-Wl,kernel32.lib",
			},
		},
		{
			name:   "Linux amd64 from Windows",
			target: Target{GOOS: "linux", GOARCH: "amd64"},
			host:   Target{GOOS: "windows", GOARCH: "amd64"},
			want: []string{
				"-target", "x86_64-unknown-linux-gnu", "-fuse-ld=lld",
				"-Wl,-e,_start",
			},
			notWanted: []string{"-lSystem", "-Wl,-libpath:/tmp/support"},
		},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			args, err := clangArgs(tc.target, tc.host, "program", "module.ll", "runtime.s", "/tmp/support")
			if err != nil {
				t.Fatalf("clangArgs: %v", err)
			}
			for _, want := range tc.want {
				if !containsArg(args, want) {
					t.Errorf("args missing %q: %v", want, args)
				}
			}
			for _, unwanted := range tc.notWanted {
				if containsArg(args, unwanted) {
					t.Errorf("args unexpectedly contain %q: %v", unwanted, args)
				}
			}
		})
	}
}

func TestClangArgsRejectsUnsupportedPlatform(t *testing.T) {
	t.Parallel()

	target := Target{GOOS: "plan9", GOARCH: "amd64"}
	if _, err := clangArgs(target, HostTarget(), "program", "module.ll", "runtime.s", "/tmp/support"); err == nil {
		t.Fatal("clangArgs accepted unsupported platform")
	}
}

func TestRuntimeAssetsCoverCrossLinkSupport(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		"support/libSystem.tbd",
		"support/kernel32_amd64.lib",
		"support/kernel32_arm64.lib",
	} {
		if _, err := nativeAssets.ReadFile(name); err != nil {
			t.Errorf("missing embedded asset %s: %v", name, err)
		}
	}
}

func containsArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}
