//go:build unix

package mark

import (
	"os"

	"golang.org/x/sys/unix"
)

// Fits says whether a terminal is large enough to draw a download in.
func Fits(f *os.File) bool {
	s, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	return err == nil && s.Row >= 14 && s.Col >= 72
}
