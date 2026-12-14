package ir_test

import (
	"testing"

	"github.com/ddosian/scute/internal/ir"
)

// TestModuleInfoLineFor pins the offset-to-line mapping the native backend uses
// for traceback frames. LineStarts holds each physical line's start offset, so
// a span that begins anywhere on line N reports N, offsets before the first
// line clamp to 1 and a module without a table reports line 1.
func TestModuleInfoLineFor(t *testing.T) {
	t.Parallel()

	info := ir.ModuleInfo{LineStarts: []int{0, 6, 11, 20}}
	cases := []struct {
		name   string
		offset int
		want   int
	}{
		{"first byte", 0, 1},
		{"middle of first line", 5, 1},
		{"exact second line start", 6, 2},
		{"inside second line", 8, 2},
		{"exact third line start", 11, 3},
		{"inside third line", 19, 3},
		{"past the end", 500, 4},
		{"negative clamps", -3, 1},
	}
	for _, test := range cases {
		test := test
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := info.LineFor(test.offset); got != test.want {
				t.Errorf("LineFor(%d) = %d, want %d", test.offset, got, test.want)
			}
		})
	}

	empty := ir.ModuleInfo{}
	if got := empty.LineFor(42); got != 1 {
		t.Errorf("LineFor without a line table = %d, want 1", got)
	}
}
