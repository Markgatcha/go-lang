//go:build !windows

package golang

import "io"

// setupRaw is a no-op off Windows: the interactive loop still runs,
// but the terminal stays line-buffered (keys arrive on Enter).
func setupRaw(in io.Reader) (func(), bool) {
	return func() {}, false
}
