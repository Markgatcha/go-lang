//go:build windows

package golang

import (
	"io"
	"os"
	"syscall"
	"unsafe"
)

var (
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	procGetConsoleMode = kernel32.NewProc("GetConsoleMode")
	procSetConsoleMode = kernel32.NewProc("SetConsoleMode")
)

// setupRaw switches a Windows console handle to a raw-ish mode
// (no line input/echo/processed input, VT input enabled so escape
// sequences arrive as bytes) and returns a restore function.
func setupRaw(in io.Reader) (func(), bool) {
	f, ok := in.(*os.File)
	if !ok {
		return func() {}, false
	}
	h := syscall.Handle(f.Fd())
	var mode uint32
	r1, _, _ := procGetConsoleMode.Call(uintptr(h), uintptr(unsafe.Pointer(&mode)))
	if r1 == 0 {
		return func() {}, false
	}
	orig := mode
	const (
		enableProcessedInput = 0x0001
		enableLineInput      = 0x0002
		enableEchoInput      = 0x0004
		enableWindowInput    = 0x0008
		enableVirtualTermIn  = 0x0200
	)
	newMode := (orig &^ (enableProcessedInput | enableLineInput | enableEchoInput | enableWindowInput)) | enableVirtualTermIn
	r1, _, _ = procSetConsoleMode.Call(uintptr(h), uintptr(newMode))
	if r1 == 0 {
		return func() {}, false
	}
	return func() { procSetConsoleMode.Call(uintptr(h), uintptr(orig)) }, true
}

type smallRect struct {
	Left, Top, Right, Bottom int16
}

type coord struct {
	X, Y int16
}

type consoleScreenBufferInfo struct {
	Size              coord
	CursorPosition    coord
	Attributes        uint16
	Window            smallRect
	MaximumWindowSize coord
}

var procGetConsoleScreenBufferInfo = kernel32.NewProc("GetConsoleScreenBufferInfo")

// terminalSize returns the current console window size in cells.
func terminalSize() (int, int, bool) {
	h := syscall.Handle(os.Stdout.Fd())
	var info consoleScreenBufferInfo
	r1, _, _ := procGetConsoleScreenBufferInfo.Call(uintptr(h), uintptr(unsafe.Pointer(&info)))
	if r1 == 0 {
		return 0, 0, false
	}
	w := int(info.Window.Right) - int(info.Window.Left) + 1
	ht := int(info.Window.Bottom) - int(info.Window.Top) + 1
	if w <= 0 || ht <= 0 {
		return 0, 0, false
	}
	return w, ht, true
}
