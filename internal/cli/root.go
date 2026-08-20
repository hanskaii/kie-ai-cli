// Package cli wires the command surface: parse, dispatch, render.
package cli

import (
	"fmt"
	"io"
	"os"
)

// Version is stamped at build time with -ldflags "-X ...cli.Version=1.2.3".
var Version = "dev"

// Run dispatches one invocation and returns the process exit code.
func Run(argv []string) int {
	setJSONMode(hasFlag(argv, "--json"))
	setColor(hasFlag(argv, "--no-color"))

	if len(argv) == 0 {
		printRootHelp()
		return 0
	}

	name, rest := argv[0], argv[1:]
	if name == "help" || name == "--help" || name == "-h" {
		printHelp(rest)
		return 0
	}
	if hasFlag(rest, "--help") || hasFlag(rest, "-h") {
		printHelp(append([]string{name}, rest...))
		return 0
	}

	run, ok := commands()[canonical(name)]
	if !ok {
		Fail(fmt.Errorf("unknown command %q. Run \"kie help\" for usage", name))
		return 1
	}
	if err := run(rest); err != nil {
		// A task that the API reports as failed has already been rendered in
		// full; it needs the exit code, not a second error line.
		if _, quiet := err.(*ExitError); !quiet {
			Fail(err)
		}
		return 1
	}
	return 0
}

// ExitError marks a failure whose detail was already printed.
type ExitError struct{ Reason string }

func (e *ExitError) Error() string { return e.Reason }

func commands() map[string]func([]string) error {
	return map[string]func([]string) error{
		"auth":    authCmd,
		"model":   modelCmd,
		"gen":     genCmd,
		"job":     jobCmd,
		"account": accountCmd,
		"version": versionCmd,
	}
}

// aliases keep the shorter, verb-first spellings working: `kie generate ...`
// is `kie gen create ...`, `kie models` is `kie model list`.
var aliases = map[string]string{
	"models": "model", "generate": "gen", "batch": "gen", "credits": "account",
	"status": "job", "watch": "job", "download": "job", "config": "auth",
}

// subAliases map an aliased top-level verb onto its subcommand.
var subAliases = map[string]string{
	"generate": "create", "batch": "batch", "models": "list", "credits": "credits",
	"status": "status", "watch": "wait", "download": "download",
}

func canonical(name string) string {
	if target, ok := aliases[name]; ok {
		return target
	}
	return name
}

// expand rewrites an aliased invocation into its canonical form.
func expand(argv []string) []string {
	if len(argv) == 0 {
		return argv
	}
	sub, ok := subAliases[argv[0]]
	if !ok {
		return argv
	}
	return append([]string{canonical(argv[0]), sub}, argv[1:]...)
}

func hasFlag(argv []string, flag string) bool {
	for _, a := range argv {
		if a == flag {
			return true
		}
	}
	return false
}

// Main is the process entry point.
func Main() {
	os.Exit(Run(expand(os.Args[1:])))
}

func versionCmd(args []string) error {
	Render(map[string]interface{}{"version": Version}, func(w io.Writer) {
		fmt.Fprintf(w, "kie %s\n", Version)
	})
	return nil
}
