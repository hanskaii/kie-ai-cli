package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/hanskaii/kie-ai-cli/internal/catalog"
)

func modelCmd(args []string) error {
	sub, rest := subcommand(args, "list")
	switch sub {
	case "list", "ls":
		return modelList(rest)
	case "show", "info":
		return modelShow(rest)
	default:
		// "kie model seedream" is a search, not an error.
		return modelList(args)
	}
}

func modelList(args []string) error {
	a := Parse(args, map[string]bool{"ids": true})

	kind := strings.ToLower(a.String("", "kind", "k"))
	if kind != "" && !contains(catalog.Kinds(), kind) {
		return fmt.Errorf("unknown kind %q. Known kinds: %s", kind, strings.Join(catalog.Kinds(), ", "))
	}
	query := a.String(strings.Join(a.Positional, " "), "search", "s")
	found := catalog.Search(query, kind, a.String("", "vendor"))

	if a.Bool("ids") {
		ids := make([]string, 0, len(found))
		for _, m := range found {
			ids = append(ids, m.Id)
		}
		Render(map[string]interface{}{"count": len(ids), "ids": ids}, func(w io.Writer) {
			for _, id := range ids {
				fmt.Fprintln(w, id)
			}
		})
		return nil
	}

	type row struct {
		Id     string `json:"id"`
		Kind   string `json:"kind"`
		Vendor string `json:"vendor"`
		Label  string `json:"label"`
	}
	rows := make([]row, 0, len(found))
	for _, m := range found {
		rows = append(rows, row{m.Id, m.Kind, m.Vendor, m.Label})
	}

	Render(map[string]interface{}{
		"default": catalog.Default, "kinds": catalog.Kinds(),
		"count": len(rows), "models": rows,
	}, func(w io.Writer) {
		if len(rows) == 0 {
			fmt.Fprintln(w, "no models match that filter")
			return
		}
		cells := [][]string{{paint(bold, "MODEL"), paint(bold, "KIND"), paint(bold, "NAME")}}
		for _, r := range rows {
			cells = append(cells, []string{r.Id, r.Kind, truncate(r.Label, 46)})
		}
		table(w, cells)
		fmt.Fprintf(w, "\n%d models. Details: kie model show <id>\n", len(rows))
	})
	return nil
}

func modelShow(args []string) error {
	a := Parse(args, nil)
	if len(a.Positional) == 0 {
		return fmt.Errorf("usage: kie model show <modelId>")
	}
	m, err := catalog.Find(a.Positional[0])
	if err != nil {
		return err
	}

	Render(m, func(w io.Writer) {
		fmt.Fprintf(w, "%s  %s\n", paint(bold, m.Id), paint(dim, m.Kind))
		if m.Desc != "" {
			fmt.Fprintf(w, "%s\n", m.Desc)
		}
		fmt.Fprintf(w, "%s\n\n", paint(dim, m.Doc))

		cells := [][]string{{paint(bold, "PARAM"), paint(bold, "TYPE"), paint(bold, "REQ"), paint(bold, "VALUES")}}
		for _, p := range m.Params {
			req := ""
			if m.IsRequired(p.Name) {
				req = paint(yellow, "yes")
			}
			cells = append(cells, []string{p.Name, paramType(p), req, truncate(paramValues(p), 52)})
		}
		table(w, cells)
		fmt.Fprintf(w, "\nPass any of these with --input %s=value\n", paint(cyan, "name"))
	})
	return nil
}

func paramType(p catalog.Param) string {
	if p.Type == "array" && p.Items != "" {
		return "[]" + p.Items
	}
	return p.Type
}

func paramValues(p catalog.Param) string {
	if len(p.Enum) > 0 {
		return strings.Join(catalog.EnumStrings(p.Enum), " | ")
	}
	if p.Default != nil {
		return fmt.Sprintf("default %v", p.Default)
	}
	return p.Desc
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
