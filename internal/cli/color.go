package cli

// color.go — ANSI styling that gets out of the way.
//
// Colour is off whenever it would be noise: --no-color, NO_COLOR, a non-TTY
// stdout, or JSON output.

import "os"

type style string

const (
	reset  style = "\033[0m"
	bold   style = "\033[1m"
	dim    style = "\033[2m"
	yellow style = "\033[33m"
	cyan   style = "\033[36m"
	green  style = "\033[32m"
	red    style = "\033[31m"
)

var colorEnabled bool

func setColor(disabled bool) {
	colorEnabled = !disabled && os.Getenv("NO_COLOR") == "" && isTTY(os.Stdout) && enableANSI()
}

func paint(s style, text string) string {
	if !colorEnabled {
		return text
	}
	return string(s) + text + string(reset)
}
