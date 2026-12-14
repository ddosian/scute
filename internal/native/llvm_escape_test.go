package native

import (
	"strings"
	"testing"
)

// TestLLVMStringEscapesEveryUnsafeByte checks that llvmString never emits a
// raw quote, backslash, control byte or non-ASCII byte into an LLVM string
// constant. A failure here would let a Python string literal inject LLVM IR.
func TestLLVMStringEscapesEveryUnsafeByte(t *testing.T) {
	t.Parallel()
	data := make([]byte, 256)
	for i := range data {
		data[i] = byte(i)
	}
	escaped := llvmString(data)
	if strings.ContainsAny(escaped, "\n\r\x00") {
		t.Fatalf("escaped string contains a raw control character: %q", escaped)
	}
	for i := 0; i < len(escaped); i++ {
		c := escaped[i]
		if c == '\\' {
			if i+2 >= len(escaped) {
				t.Fatalf("truncated escape at offset %d in %q", i, escaped)
			}
			for _, hex := range []byte{escaped[i+1], escaped[i+2]} {
				if !(hex >= '0' && hex <= '9' || hex >= 'A' && hex <= 'F') {
					t.Fatalf("non-hex escape %q at offset %d", escaped[i:i+3], i)
				}
			}
			i += 2
			continue
		}
		if c == '"' || c < 0x20 || c >= 0x7f {
			t.Fatalf("raw unsafe byte 0x%02X at offset %d in %q", c, i, escaped)
		}
	}
}
