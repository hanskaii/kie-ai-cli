//go:build !windows

package cli

// Every terminal this runs on already speaks ANSI.
func enableANSI() bool { return true }
