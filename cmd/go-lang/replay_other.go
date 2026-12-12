//go:build !unix

package main

import "os"

func preserveReplayPermissions(f *os.File, previous os.FileInfo) error {
	return f.Chmod(previous.Mode().Perm())
}
