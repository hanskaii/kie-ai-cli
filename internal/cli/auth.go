package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/hanskaii/kie-ai-cli/internal/config"
	"github.com/hanskaii/kie-ai-cli/internal/kie"
)

func authCmd(args []string) error {
	sub, rest := subcommand(args, "show")
	switch sub {
	case "set":
		return authSet(rest)
	case "show", "status":
		return authShow(rest)
	case "clear", "unset", "logout":
		return authClear()
	default:
		return fmt.Errorf("unknown subcommand %q. Usage: kie auth set|show|clear", sub)
	}
}

func authSet(args []string) error {
	a := Parse(args, nil)

	key := a.String("", "api-key")
	if key == "" && len(a.Positional) > 0 {
		key = a.Positional[0]
	}
	if key == "" || key == "-" {
		key = readSecret("kie.ai API key: ")
	}
	if key = strings.TrimSpace(key); key == "" {
		return fmt.Errorf(`no API key given. Usage: kie auth set <key>, or pipe it: kie auth set - < key.txt`)
	}

	path, err := config.Save(config.Config{APIKey: key})
	if err != nil {
		return err
	}

	// Verify before reporting success: a saved but invalid key turns every
	// later failure into a different-looking problem.
	client, err := kie.New(key)
	if err != nil {
		return err
	}
	if _, err := client.Credits(); err != nil {
		return fmt.Errorf("saved to %s, but the key was rejected: %w", path, err)
	}

	Render(map[string]interface{}{"saved": path, "apiKey": config.Mask(key), "verified": true},
		func(w io.Writer) {
			fmt.Fprintf(w, "%s key %s saved to %s\n", paint(green, "✓"), config.Mask(key), path)
		})
	return nil
}

func authShow(args []string) error {
	a := Parse(args, nil)
	path, err := config.Path()
	if err != nil {
		return err
	}
	key, source := config.Resolve(a.String("", "api-key"))

	data := map[string]interface{}{
		"configFile": path, "baseUrl": kie.BaseURL(), "apiKeyFound": key != "",
	}
	if key != "" {
		data["apiKey"] = config.Mask(key)
		data["apiKeySource"] = source
	}
	Render(data, func(w io.Writer) {
		rows := [][]string{{"config file", path}, {"base url", kie.BaseURL()}}
		if key == "" {
			rows = append(rows, []string{"api key", paint(red, "not set")})
		} else {
			rows = append(rows, []string{"api key", config.Mask(key)}, []string{"source", source})
		}
		table(w, rows)
		if key == "" {
			fmt.Fprintln(w, "\nSet one with: kie auth set <key>")
		}
	})
	return nil
}

func authClear() error {
	path, err := config.Clear()
	if err != nil {
		return err
	}
	Render(map[string]interface{}{"removed": path}, func(w io.Writer) {
		fmt.Fprintf(w, "removed %s\n", path)
	})
	return nil
}

// readSecret reads from the terminal, or from stdin when piped, so the key
// need not appear in shell history.
func readSecret(label string) string {
	if isTTY(os.Stdin) {
		fmt.Fprint(os.Stderr, label)
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return ""
	}
	return strings.TrimSpace(line)
}

// subcommand splits the first positional word off, falling back to a default
// when the user typed only the group name.
func subcommand(args []string, def string) (string, []string) {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return def, args
	}
	return args[0], args[1:]
}
