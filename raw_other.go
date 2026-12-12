//go:build !windows && !linux && !darwin

package golang

import "io"

func setupRaw(io.Reader) (func(), bool) {
	return func() {}, false
}
