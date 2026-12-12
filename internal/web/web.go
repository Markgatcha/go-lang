// Package web shares the ANSI terminal view between browser exports.
package web

import _ "embed"

//go:embed terminal.js
var TerminalJS string
