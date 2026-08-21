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
		Id      string           `json:"id"`
		Kind    string           `json:"kind"`
		Vendor  string           `json:"vendor"`
		Label   string           `json:"label"`
		Credit  string           `json:"credit,omitempty"`
		Pricing *catalog.Pricing `json:"pricing,omitempty"`
	}
	rows := make([]row, 0, len(found))
	priced := 0
	for _, m := range found {
		p := m.Price()
		if p != nil {
			priced++
		}
		rows = append(rows, row{m.Id, m.Kind, m.Vendor, m.Label, p.Short(), p})
	}

	Render(map[string]interface{}{
		"default": catalog.Default, "kinds": catalog.Kinds(),
		"credit_usd": catalog.CreditUSD(),
		"count":      len(rows), "models": rows,
	}, func(w io.Writer) {
		if len(rows) == 0 {
			fmt.Fprintln(w, "no models match that filter")
			return
		}
		cells := [][]string{{paint(bold, "MODEL"), paint(bold, "CREDIT"), paint(bold, "KIND"), paint(bold, "NAME")}}
		for _, r := range rows {
			credit := r.Credit
			if credit == "" {
				credit = paint(dim, "?")
			}
			cells = append(cells, []string{r.Id, credit, r.Kind, truncate(r.Label, 40)})
		}
		table(w, cells)
		fmt.Fprintf(w, "\n%d models, %d priced (%s = unpublished here). %s\n",
			len(rows), priced, paint(dim, "?"), creditLine())
		fmt.Fprintf(w, "Per-second rates read %s; the rest are per generation. Details: kie model show <id>\n",
			paint(cyan, "n/s"))
	})
	return nil
}

// creditLine states the conversion once, wherever credits are shown, so a
// number on screen can be turned into money without leaving the terminal.
func creditLine() string {
	src, updated := catalog.PricingSource()
	return paint(dim, fmt.Sprintf("1 credit = $%.3f (%s, %s)", catalog.CreditUSD(), src, updated))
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
	// The estimate columns answer "what does one run of this cost me?", so
	// they default to a plausible run rather than to zero.
	seconds, err := a.Int(5, "seconds", "duration")
	if err != nil {
		return err
	}
	count, err := a.Int(1, "count", "n")
	if err != nil {
		return err
	}
	if seconds < 1 || count < 1 {
		return fmt.Errorf("--seconds and --count must be at least 1")
	}

	Render(map[string]interface{}{
		"id": m.Id, "kind": m.Kind, "vendor": m.Vendor, "label": m.Label,
		"desc": m.Desc, "doc": m.Doc, "required": m.Required, "params": m.Params,
		"pricing": m.Price(), "credit_usd": catalog.CreditUSD(),
	}, func(w io.Writer) {
		fmt.Fprintf(w, "%s  %s\n", paint(bold, m.Id), paint(dim, m.Kind))
		if m.Desc != "" {
			fmt.Fprintf(w, "%s\n", m.Desc)
		}
		fmt.Fprintf(w, "%s\n\n", paint(dim, m.Doc))

		printPricing(w, m.Price(), seconds, count)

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

// printPricing shows the rate card with the money already worked out. An
// unpriced model says so: a blank space here reads as free, which it is not.
func printPricing(w io.Writer, p *catalog.Pricing, seconds, count int) {
	if p == nil {
		fmt.Fprintf(w, "%s\n\n", paint(dim, "pricing not published here - check https://kie.ai/pricing"))
		return
	}
	unit := "per " + p.Unit
	est := fmt.Sprintf("%d GEN", count)
	if p.Unit == "second" {
		est = fmt.Sprintf("%ds x %d", seconds, count)
	}
	fmt.Fprintf(w, "%s  %s\n", paint(bold, "PRICING "+unit), creditLine())

	cells := [][]string{{paint(bold, "VARIANT"), paint(bold, "CREDITS"), paint(bold, "USD"), paint(bold, est)}}
	for _, v := range p.Variants {
		total := v.Credits * float64(count)
		if p.Unit == "second" {
			total *= float64(seconds)
		}
		cells = append(cells, []string{
			v.Label,
			catalog.Credits(v.Credits),
			fmt.Sprintf("$%.4f", catalog.USD(v.Credits)),
			fmt.Sprintf("%s cr  $%.2f", catalog.Credits(total), catalog.USD(total)),
		})
	}
	table(w, cells)
	if p.Note != "" {
		fmt.Fprintf(w, "%s\n", paint(dim, p.Note))
	}
	fmt.Fprintln(w)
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
