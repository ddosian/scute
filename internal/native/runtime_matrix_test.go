package native

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRuntimeMatrixFiles(t *testing.T) {
	t.Parallel()
	targets := []struct {
		file  string
		entry string
	}{
		{"darwin_arm64.s", "_start"},
		{"darwin_amd64.s", "_start"},
		{"linux_arm64.s", "_start"},
		{"linux_amd64.s", "_start"},
		{"windows_amd64.s", "scute_start"},
		{"windows_arm64.s", "scute_start"},
	}
	for _, target := range targets {
		target := target
		t.Run(target.file, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join("runtime", target.file)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing runtime %s: %v", path, err)
			}
			text := string(data)
			for _, symbol := range []string{
				target.entry,
				"scute_rt_print",
				"scute_rt_write_raw",
				"scute_rt_binary",
				"scute_rt_compare",
				"scute_rt_error",
				"scute_rt_uncaught",
				"scute_rt_map",
				"scute_rt_float_from_bits",
				"scute_float_binary",
				"scute_float_compare",
				"scute_float_repr",
				"float allocation pool exhausted",
				"65536",
			} {
				if !strings.Contains(text, symbol) {
					t.Errorf("%s does not define %s", path, symbol)
				}
			}
		})
	}
}
