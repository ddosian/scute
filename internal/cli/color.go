package cli

import (
	"io"
	"os"
)

// ColorSupported reports whether w is a terminal that should receive ANSI
// colors. It honours the conventional NO_COLOR and TERM=dumb opt-outs.
func ColorSupported(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
