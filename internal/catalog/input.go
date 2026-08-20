package catalog

// input.go — turning flags into a model's `input` payload.
//
// Parameter names differ per vendor (aspect_ratio vs image_size, prompt vs
// text), so the mapping is resolved against the catalog entry for the model in
// use, not against a hand-written table.

import (
	"fmt"
	"io"
	"sort"
	"strings"
)

// Flag-to-parameter candidates, tried in order. A flag the model has no
// parameter for is an error, not a silently dropped argument.
var (
	PromptParams   = []string{"prompt", "text", "input_text", "description"}
	aspectParams   = []string{"aspect_ratio", "image_size", "aspect", "ratio"}
	formatParams   = []string{"output_format", "image_format", "format"}
	seedParams     = []string{"seed"}
	negativeParams = []string{"negative_prompt", "negative"}
)

type BuildOpts struct {
	Prompt   string
	Aspect   string
	Format   string
	Seed     *int
	Negative *string
	Extra    map[string]interface{}
	Warn     io.Writer // where soft warnings go; nil silences them
}

// PromptParam reports which parameter carries the text prompt, or "" when the
// model takes none.
func (m *Model) PromptParam() string {
	name, _ := m.FirstParam(PromptParams...)
	return name
}

func BuildInput(m *Model, opts BuildOpts) (map[string]interface{}, error) {
	input := map[string]interface{}{}

	set := func(value interface{}, flag string, candidates []string) error {
		name, ok := m.FirstParam(candidates...)
		if !ok {
			return fmt.Errorf("%s does not accept %s. Run \"kie model show %s\" to see its parameters",
				m.Id, flag, m.Id)
		}
		input[name] = value
		return nil
	}

	if opts.Prompt != "" {
		if err := set(opts.Prompt, "a prompt", PromptParams); err != nil {
			return nil, err
		}
	}
	if opts.Aspect != "" {
		if err := set(opts.Aspect, "--aspect", aspectParams); err != nil {
			return nil, err
		}
	}
	if opts.Format != "" {
		if err := set(opts.Format, "--format", formatParams); err != nil {
			return nil, err
		}
	}
	if opts.Seed != nil {
		if err := set(*opts.Seed, "--seed", seedParams); err != nil {
			return nil, err
		}
	}
	if opts.Negative != nil {
		if err := set(*opts.Negative, "--negative", negativeParams); err != nil {
			return nil, err
		}
	}

	// --input wins over everything: the docs can lag the API, and this is the
	// escape hatch that keeps the CLI usable when they do.
	for k, v := range opts.Extra {
		input[k] = v
	}

	warn(m, input, opts.Warn)
	if err := checkRequired(m, input); err != nil {
		return nil, err
	}
	return input, nil
}

// checkRequired fails before the request is sent. A rejected task costs no
// credits, but it costs a round trip and an unhelpful vendor error message.
func checkRequired(m *Model, input map[string]interface{}) error {
	var missing []string
	for _, name := range m.Required {
		if _, ok := input[name]; !ok {
			missing = append(missing, describe(m, name))
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("%s needs %s. Pass them with --input key=value (see \"kie model show %s\")",
		m.Id, strings.Join(missing, ", "), m.Id)
}

// warn reports undocumented parameters and off-enum values, but never blocks:
// a parameter the docs do not list may still be valid, and refusing to send it
// would make the CLI stricter than the API it wraps.
func warn(m *Model, input map[string]interface{}, w io.Writer) {
	if w == nil {
		return
	}
	var unknown []string
	for k, v := range input {
		p, ok := m.Param(k)
		if !ok {
			unknown = append(unknown, k)
			continue
		}
		warnEnum(m, p, v, w)
	}
	if len(unknown) == 0 {
		return
	}
	sort.Strings(unknown)
	fmt.Fprintf(w, "warning: %s is not documented to accept %s - sending anyway\n",
		m.Id, strings.Join(unknown, ", "))
}

func warnEnum(m *Model, p Param, value interface{}, w io.Writer) {
	if len(p.Enum) == 0 {
		return
	}
	got := fmt.Sprintf("%v", value)
	for _, allowed := range p.Enum {
		if fmt.Sprintf("%v", allowed) == got {
			return
		}
	}
	fmt.Fprintf(w, "warning: %s=%s is not a documented value for %s (expected %s)\n",
		p.Name, got, m.Id, strings.Join(EnumStrings(p.Enum), ", "))
}

func EnumStrings(values []interface{}) []string {
	out := make([]string, 0, len(values))
	for _, v := range values {
		out = append(out, fmt.Sprintf("%v", v))
	}
	return out
}

func describe(m *Model, name string) string {
	p, ok := m.Param(name)
	if !ok {
		return name
	}
	t := p.Type
	if t == "array" && p.Items != "" {
		t = "array of " + p.Items
	}
	return fmt.Sprintf("%s (%s)", name, t)
}
