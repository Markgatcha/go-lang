//go:build unix

package main

import (
	"os"
	"syscall"
)

func preserveReplayPermissions(f *os.File, previous os.FileInfo) error {
	// A 0640 recording may belong to a different group than the staging
	// file. Restore ownership before granting group access, or fail the
	// export and keep the original.
	current, err := f.Stat()
	if err != nil {
		return err
	}
	old := previous.Sys().(*syscall.Stat_t)
	staged := current.Sys().(*syscall.Stat_t)
	if old.Uid != staged.Uid || old.Gid != staged.Gid {
		if err := f.Chown(int(old.Uid), int(old.Gid)); err != nil {
			return err
		}
	}
	return f.Chmod(previous.Mode().Perm())
}
