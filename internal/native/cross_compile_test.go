package native_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

func requireCrossCompileToolchain(t *testing.T) {
	t.Helper()
	clang := os.Getenv("SCUTE_CLANG")
	if clang == "" {
		clang = "clang"
	}
	if _, err := exec.LookPath(clang); err != nil {
		t.Skipf("clang is required for cross-compilation tests: %v", err)
	}
	for _, linker := range []string{"ld.lld", "ld64.lld", "lld-link"} {
		if linkerAvailable(clang, linker) {
			continue
		}
		t.Skipf("cross-compilation tests require LLVM lld (%s not found)", linker)
	}
}

func linkerAvailable(clang, name string) bool {
	out, err := exec.Command(clang, "--print-prog-name="+name).Output()
	if err == nil {
		path := strings.TrimSpace(string(out))
		if path != "" && path != name {
			if _, statErr := os.Stat(path); statErr == nil {
				return true
			}
		}
	}
	for _, candidate := range []string{name, name + ".exe"} {
		if _, err := exec.LookPath(candidate); err == nil {
			return true
		}
	}
	return false
}

func TestCrossCompileAllTargets(t *testing.T) {
	requireCrossCompileToolchain(t)
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	res, err := compiler.New().Compile(ctx, compiler.Options{
		Filename: "cross.py",
		Source:   []byte("print('cross')\n"),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}

	for _, target := range native.SupportedTargets() {
		target := target
		t.Run(target.String(), func(t *testing.T) {
			dir := t.TempDir()
			requested := filepath.Join(dir, "program")
			artifact, err := native.Compile(ctx, res.IR, native.Options{
				Output: requested,
				Target: target.String(),
			})
			if err != nil {
				t.Fatalf("Compile(%s): %v", target, err)
			}
			wantPath := requested
			if target.GOOS == "windows" {
				wantPath += ".exe"
			}
			if artifact.Path != wantPath {
				t.Errorf("artifact path = %q, want %q", artifact.Path, wantPath)
			}
			data, err := os.ReadFile(artifact.Path)
			if err != nil {
				t.Fatalf("reading artifact: %v", err)
			}
			goos, goarch := executableFormat(t, data)
			if goos != target.GOOS || goarch != target.GOARCH {
				t.Errorf("artifact format = %s/%s, want %s", goos, goarch, target)
			}
			if !target.IsHost() {
				return
			}
			cmd := exec.CommandContext(ctx, artifact.Path)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("running host artifact: %v\n%s", err, out)
			}
			if string(out) != "cross\n" {
				t.Errorf("host artifact output = %q, want %q", out, "cross\n")
			}
		})
	}
}

func TestCompileRejectsUnsupportedTarget(t *testing.T) {
	t.Parallel()

	res, err := compiler.New().Compile(context.Background(), compiler.Options{
		Filename: "cross.py",
		Source:   []byte("print('cross')\n"),
	})
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	_, err = native.Compile(context.Background(), res.IR, native.Options{Target: "plan9/amd64"})
	if err == nil {
		t.Fatal("Compile accepted an unsupported target")
	}
	if !strings.Contains(err.Error(), "unsupported target") {
		t.Errorf("error = %v, want unsupported target", err)
	}
}

func executableFormat(t *testing.T, data []byte) (goos, goarch string) {
	t.Helper()
	if len(data) >= 20 && bytes.Equal(data[:4], []byte{0x7f, 'E', 'L', 'F'}) {
		if data[4] != 2 || data[5] != 1 {
			t.Fatalf("unsupported ELF class/endianness %d/%d", data[4], data[5])
		}
		switch binary.LittleEndian.Uint16(data[18:20]) {
		case 62:
			return "linux", "amd64"
		case 183:
			return "linux", "arm64"
		}
		t.Fatalf("unexpected ELF machine %d", binary.LittleEndian.Uint16(data[18:20]))
	}
	if len(data) >= 16 && bytes.Equal(data[:4], []byte{0xcf, 0xfa, 0xed, 0xfe}) {
		if fileType := binary.LittleEndian.Uint32(data[12:16]); fileType != 2 {
			t.Fatalf("unexpected Mach-O file type %d", fileType)
		}
		cpuType := binary.LittleEndian.Uint32(data[4:8])
		switch cpuType {
		case 0x01000007:
			return "darwin", "amd64"
		case 0x0100000c:
			return "darwin", "arm64"
		default:
			t.Fatalf("unexpected Mach-O cputype 0x%x", cpuType)
		}
	}
	if len(data) >= 0x40 && data[0] == 'M' && data[1] == 'Z' {
		peOffset := int(binary.LittleEndian.Uint32(data[0x3c:0x40]))
		if peOffset < 0 || peOffset+6 > len(data) ||
			!bytes.Equal(data[peOffset:peOffset+4], []byte{'P', 'E', 0, 0}) {
			t.Fatalf("invalid PE signature at offset %d", peOffset)
		}
		switch binary.LittleEndian.Uint16(data[peOffset+4 : peOffset+6]) {
		case 0x8664:
			return "windows", "amd64"
		case 0xaa64:
			return "windows", "arm64"
		default:
			t.Fatalf("unexpected PE machine 0x%x", binary.LittleEndian.Uint16(data[peOffset+4:peOffset+6]))
		}
	}
	t.Fatalf("unrecognized executable format (first bytes % x)", data[:min(len(data), 16)])
	return "", ""
}
