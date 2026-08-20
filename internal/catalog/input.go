package catalog

// input.go — turning flags into a model's `input` payload.
//
// Parameter names differ per vendor (aspect_ratio vs image_size, prompt vs
// text), so the mapping is resolved against the catalog entry for the model in
// use, not against a hand-written table.

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Flag-to-parameter candidates, tried in order. A flag the model has no
// parameter for is an error, not a silently dropped argument.
var (
	PromptParams = []string{"prompt", "text", "input_text", "description"}
	// image_size before aspect_ratio: only the nano-banana models document
	// both, and there the documented aspect_ratio returns HTTP 500 while the
	// "deprecated" image_size works (verified against the live API, 21 Aug
	// 2026). Every other model has exactly one of the two, so the order only
	// decides that case.
	aspectParams   = []string{"image_size", "aspect_ratio", "aspect", "ratio"}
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
	Extra    map[string]string // raw --input values, typed against the schema
	Warn     io.Writer         // where soft warnings go; nil silences them
}

// Coerce turns a raw --input value into the JSON type the parameter declares.
//
// Guessing from the text alone is not enough: several models type a numeric
// option as a string ("duration": "5"), and sending 5 instead of "5" is
// rejected by the vendor with an error that names something else entirely.
func Coerce(p Param, known bool, raw string) interface{} {
	if known {
		switch p.Type {
		case "string":
			return raw
		case "boolean":
			if b, err := strconv.ParseBool(raw); err == nil {
				return b
			}
		case "integer", "number":
			if n, err := strconv.ParseFloat(raw, 64); err == nil {
				return n
			}
		case "array", "object":
			if v, ok := parseJSON(raw); ok {
				return v
			}
		}
	}
	return guess(raw)
}

// guess is the fallback for parameters the catalog does not describe.
func guess(raw string) interface{} {
	switch raw {
	case "true":
		return true
	case "false":
		return false
	}
	if n, err := strconv.ParseFloat(raw, 64); err == nil {
		return n
	}
	if v, ok := parseJSON(raw); ok {
		return v
	}
	return raw
}

func parseJSON(raw string) (interface{}, bool) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "{") {
		return nil, false
	}
	var parsed interface{}
	if json.Unmarshal([]byte(trimmed), &parsed) != nil {
		return nil, false
	}
	return parsed, true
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
	for k, raw := range opts.Extra {
		p, known := m.Param(k)
		input[k] = Coerce(p, known, raw)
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
