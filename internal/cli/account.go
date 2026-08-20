package cli

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/hanskaii/kie-ai-cli/internal/config"
	"github.com/hanskaii/kie-ai-cli/internal/kie"
)

func accountCmd(args []string) error {
	sub, rest := subcommand(args, "credits")
	if sub != "credits" && sub != "balance" {
		return fmt.Errorf("unknown subcommand %q. Usage: kie account credits", sub)
	}

	client, err := newClient(rest)
	if err != nil {
		return err
	}
	raw, err := client.Credits()
	if err != nil {
		return err
	}
	var credits interface{}
	_ = json.Unmarshal(raw, &credits)

	Render(map[string]interface{}{"credits": credits}, func(w io.Writer) {
		fmt.Fprintf(w, "credits: %v\n", credits)
	})
	return nil
}

// newClient resolves the key from the shared flags and returns a client.
func newClient(args []string) (*kie.Client, error) {
	a := Parse(args, nil)
	key, err := config.APIKey(a.String("", "api-key"))
	if err != nil {
		return nil, err
	}
	return kie.New(key)
}
