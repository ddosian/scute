package compiler_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
)

func TestNativeBackendRejectsImportsExplicitly(t *testing.T) {
	t.Parallel()
	d := compiler.New()
	res, err := d.Build(context.Background(), compiler.Options{
		Filename: "main.py",
		Source:   []byte("import math\nprint(math.pi)\n"),
	}, filepath.Join(t.TempDir(), "main"))
	if err == nil {
		t.Fatal("Build accepted an import the native backend does not support")
	}
	if !strings.Contains(err.Error(), "not supported") {
		t.Errorf("error = %v, want an explicit backend diagnostic", err)
	}
	if res.IR == nil {
		t.Error("Build did not retain the verified IR")
	}
}
