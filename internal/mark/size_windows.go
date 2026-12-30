package mark

import (
	"os"

	"golang.org/x/sys/windows"
)

// Fits says whether a terminal is large enough to draw a download in.
func Fits(f *os.File) bool {
	var i windows.ConsoleScreenBufferInfo
	err := windows.GetConsoleScreenBufferInfo(windows.Handle(f.Fd()), &i)
	return err == nil && i.Window.Bottom-i.Window.Top >= 13 && i.Window.Right-i.Window.Left >= 71
}
