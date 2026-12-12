package console

import (
	"io"
	"os"
	"syscall"
)

var setConsoleMode = syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")

// EnableOutput allows the Windows console to interpret ANSI colors and
// cursor controls. Pipes and terminals with VT processing already on need
// no change. Call the returned function after the last terminal write.
func EnableOutput(out io.Writer) func() {
	const (
		processedOutput           = 0x0001
		virtualTerminalProcessing = 0x0004
	)
	f, ok := out.(*os.File)
	if !ok {
		return func() {}
	}
	h := f.Fd()
	var mode uint32
	if syscall.GetConsoleMode(syscall.Handle(h), &mode) != nil {
		return func() {}
	}
	enabled := mode | processedOutput | virtualTerminalProcessing
	if mode == enabled {
		return func() {}
	}
	if success, _, _ := setConsoleMode.Call(h, uintptr(enabled)); success == 0 {
		return func() {}
	}
	return func() { setConsoleMode.Call(h, uintptr(mode)) }
}
