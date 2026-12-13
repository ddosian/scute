package native_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/ddosian/scute/internal/compiler"
	"github.com/ddosian/scute/internal/native"
)

// TestNativeMethodCallRejections checks the compile-time diagnostics for
// method forms the backend refuses: escaped method values, unknown attributes,
// keyword and star arguments, and argument counts outside the recognised
// signature.
func TestNativeMethodCallRejections(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		source  string
		message string
	}{
		{
			name:    "method value passed to print",
			source:  "print([].append)\n",
			message: "as a value is not supported",
		},
		{
			name:    "method value stored before call",
			source:  "method = [].append\nmethod(1)\n",
			message: "as a value is not supported",
		},
		{
			name:    "unknown attribute",
			source:  "xs = []\nxs.foo()\n",
			message: "attribute \"foo\" is not supported yet",
		},
		{
			name:    "keyword argument to method",
			source:  "print(\"abc\".startswith(prefix=\"a\"))\n",
			message: "non-positional arguments is not supported yet",
		},
		{
			name:    "star argument to method",
			source:  "xs = [1]\nxs.append(*[2])\n",
			message: "non-positional arguments is not supported yet",
		},
		{
			name:    "append without argument",
			source:  "xs = []\nxs.append()\n",
			message: "append() with 0 arguments is not supported yet",
		},
		{
			name:    "strip with chars argument",
			source:  "print(\"abc\".strip(\"a\"))\n",
			message: "strip() with 1 arguments is not supported yet",
		},
		{
			name:    "find with extra argument",
			source:  "print(\"abc\".find(\"a\", \"b\"))\n",
			message: "find() with 2 arguments is not supported yet",
		},
	}

	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			res, err := compiler.New().Compile(context.Background(), compiler.Options{
				Filename: "method_reject.py",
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
				t.Fatalf("native backend accepted the rejected method form")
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
