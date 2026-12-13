package native_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// TestNativeDictAndSetRejections checks that display and builtin forms the
// native backend cannot represent fail as explicit unsupported diagnostics at
// compile time instead of being silently accepted or miscompiled.
func TestNativeDictAndSetRejections(t *testing.T) {
	requireNativeRuntime(t)
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "dict keyword argument",
			source:  "print(dict(a=1))\n",
			message: "non-positional",
		},
		{
			name:    "dict positional argument",
			source:  "print(dict([(1, 2)]))\n",
			message: "dict() with arguments",
		},
		{
			name:    "set keyword argument",
			source:  "print(set(sep=1))\n",
			message: "non-positional",
		},
		{
			name:    "set too many arguments",
			source:  "print(set([1], [2]))\n",
			message: "set() with 2 arguments",
		},
		{
			name:    "dict unpacking display",
			source:  "d = {\"a\": 1}\nprint({**d})\n",
			message: "dictionary unpacking",
		},
		{
			name:    "starred set display",
			source:  "print({*[1, 2]})\n",
			message: "starred displays",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			driver := compiler.New()
			res, err := driver.Compile(context.Background(), compiler.Options{
				Filename: "rejected.py",
				Source:   []byte(test.source),
			})
			if err != nil {
				t.Fatalf("Compile: %v", err)
			}
			artifact, buildErr := native.Compile(context.Background(), res.IR, native.Options{})
			if artifact.TempDir != "" {
				t.Cleanup(func() { os.RemoveAll(artifact.TempDir) })
			}
			if buildErr == nil {
				t.Fatalf("native backend accepted %q", test.source)
			}
			if !compiler.IsUnsupported(buildErr) {
				t.Errorf("error = %v, want an explicit unsupported diagnostic", buildErr)
			}
			if !strings.Contains(buildErr.Error(), test.message) {
				t.Errorf("error = %v, want it to contain %q", buildErr, test.message)
			}
		})
	}
}
