package main

import (
	"os"
	"strconv"
	"strings"
)

// colorEnabled reports whether ANSI color should be used, honoring the
// NO_COLOR convention (any value, including empty, disables color) and
// TERM=dumb terminals, in addition to the -no-color flag.
func colorEnabled(noColorFlag bool) bool {
	if noColorFlag {
		return false
	}
	if _, ok := os.LookupEnv("NO_COLOR"); ok {
		return false
	}
	if strings.EqualFold(os.Getenv("TERM"), "dumb") {
		return false
	}
	return true
}

// resolveWidth picks the render width: an explicit -width flag wins,
// then the COLUMNS environment variable, then the 72-column default.
func resolveWidth(flagWidth int, explicit bool, columnsEnv string) int {
	if explicit && flagWidth > 0 {
		return flagWidth
	}
	if n, err := strconv.Atoi(strings.TrimSpace(columnsEnv)); err == nil && n >= 20 && n <= 400 {
		return n
	}
	if flagWidth > 0 {
		return flagWidth
	}
	return 72
}
