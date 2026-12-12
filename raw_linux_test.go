package golang

import (
	"os"
	"syscall"
	"testing"
	"unsafe"
)

func TestRawTerminalRestoresMode(t *testing.T) {
	// A private pseudoterminal keeps the developer's terminal untouched.
	tty, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		t.Skip(err)
	}
	defer tty.Close()
	mode := func() syscall.Termios {
		t.Helper()
		var m syscall.Termios
		if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, tty.Fd(), syscall.TCGETS, uintptr(unsafe.Pointer(&m))); errno != 0 {
			t.Fatal(errno)
		}
		return m
	}
	before := mode()
	restore, ok := setupRaw(tty)
	if !ok {
		t.Fatal("could not configure pseudoterminal")
	}
	raw := mode()
	restore()
	if raw.Lflag&(syscall.ECHO|syscall.ICANON|syscall.ISIG) != 0 || raw.Cc[syscall.VMIN] != 1 {
		t.Errorf("expected unbuffered keyboard input, got %+v", raw)
	}
	if mode() != before {
		t.Error("terminal settings changed after restore")
	}
}
