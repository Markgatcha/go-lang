//go:build linux || darwin

package golang

import (
	"io"
	"os"
	"syscall"
	"unsafe"
)

// setupRaw delivers keys (including Ctrl-C) directly to the event loop.
// Leave output processing alone, since stdin and stdout can share a TTY.
func setupRaw(in io.Reader) (func(), bool) {
	file, ok := in.(*os.File)
	if !ok {
		return func() {}, false
	}
	ioctl := func(request uintptr, mode *syscall.Termios) error {
		for {
			_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, file.Fd(), request, uintptr(unsafe.Pointer(mode)))
			if errno == 0 {
				return nil
			}
			if errno != syscall.EINTR {
				return errno
			}
		}
	}
	var original syscall.Termios
	if ioctl(getTermios, &original) != nil {
		return func() {}, false
	}
	raw := original
	raw.Iflag &^= syscall.ICRNL | syscall.IXON | syscall.INLCR | syscall.IGNCR
	raw.Lflag &^= syscall.ECHO | syscall.ICANON | syscall.ISIG | syscall.IEXTEN | syscall.ECHONL
	raw.Cc[syscall.VMIN] = 1
	raw.Cc[syscall.VTIME] = 0
	if ioctl(setTermios, &raw) != nil {
		return func() {}, false
	}
	return func() { _ = ioctl(setTermios, &original) }, true
}
