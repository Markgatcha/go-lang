//go:build !windows

package golang

import (
	"os"
	"strconv"
)

// terminalSize derives size from COLUMNS/LINES (no ioctl here).
func terminalSize() (int, int, bool) {
	w, ht := 0, 0
	if v := os.Getenv("COLUMNS"); v != "" {
		w, _ = strconv.Atoi(v)
	}
	if v := os.Getenv("LINES"); v != "" {
		ht, _ = strconv.Atoi(v)
	}
	if w <= 0 && ht <= 0 {
		return 0, 0, false
	}
	if w <= 0 {
		w = 72
	}
	if ht <= 0 {
		ht = 24
	}
	return w, ht, true
}
