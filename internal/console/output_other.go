//go:build !windows

package console

import "io"

// EnableOutput is a no-op on platforms with native ANSI support.
func EnableOutput(io.Writer) func() { return func() {} }
