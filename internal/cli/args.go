package cli

// args.go — a tiny flag parser.
//
// The stdlib flag package cannot express `kie gen create "<prompt>" --input
// k=v --input k2=v2` without a custom Value type per command, so this handles
// repeated flags, short aliases and positional arguments directly.

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

type Args struct {
	Positional []string
	Flags      map[string]string
	Repeated   map[string][]string
	Bools      map[string]bool
}

// repeatable flags collect every occurrence instead of overwriting.
var repeatable = map[string]bool{"input": true, "i": true}

// globalBools are accepted by every command.
var globalBools = map[string]bool{"json": true, "no-color": true, "help": true, "h": true}

func Parse(argv []string, boolFlags map[string]bool) *Args {
	a := &Args{
		Flags:    map[string]string{},
		Repeated: map[string][]string{},
		Bools:    map[string]bool{},
	}
	isBool := func(name string) bool { return boolFlags[name] || globalBools[name] }

	for i := 0; i < len(argv); i++ {
		tok := argv[i]
		var name string
		switch {
		case strings.HasPrefix(tok, "--"):
			name = tok[2:]
		case strings.HasPrefix(tok, "-") && len(tok) > 1 && !isNumber(tok):
			name = tok[1:]
		default:
			a.Positional = append(a.Positional, tok)
			continue
		}

		if eq := strings.IndexByte(name, '='); eq >= 0 {
			a.set(name[:eq], name[eq+1:])
			continue
		}
		if isBool(name) {
			a.Bools[name] = true
			continue
		}
		if i+1 < len(argv) {
			i++
			a.set(name, argv[i])
		}
	}
	return a
}

func (a *Args) set(name, value string) {
	if repeatable[name] {
		a.Repeated[name] = append(a.Repeated[name], value)
		return
	}
	a.Flags[name] = value
}

func (a *Args) Get(names ...string) (string, bool) {
	for _, n := range names {
		if v, ok := a.Flags[n]; ok {
			return v, true
		}
	}
	return "", false
}

func (a *Args) String(def string, names ...string) string {
	if v, ok := a.Get(names...); ok {
		return v
	}
	return def
}

func (a *Args) Bool(names ...string) bool {
	for _, n := range names {
		if a.Bools[n] {
			return true
		}
	}
	return false
}

func (a *Args) List(names ...string) []string {
	var out []string
	for _, n := range names {
		out = append(out, a.Repeated[n]...)
	}
	return out
}

func (a *Args) Int(def int, names ...string) (int, error) {
	v, ok := a.Get(names...)
	if !ok {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("invalid --%s value %q, expected a number", names[0], v)
	}
	return n, nil
}

// IntPtr distinguishes "not given" from "given as 0" - seed 0 is a real value.
func (a *Args) IntPtr(names ...string) (*int, error) {
	if _, ok := a.Get(names...); !ok {
		return nil, nil
	}
	n, err := a.Int(0, names...)
	if err != nil {
		return nil, err
	}
	return &n, nil
}

func (a *Args) StringPtr(names ...string) *string {
	v, ok := a.Get(names...)
	if !ok {
		return nil
	}
	return &v
}

// Duration accepts both a Go duration ("90s") and a bare number of seconds.
func (a *Args) Duration(def time.Duration, names ...string) (time.Duration, error) {
	v, ok := a.Get(names...)
	if !ok {
		return def, nil
	}
	if d, err := time.ParseDuration(v); err == nil {
		return d, nil
	}
	if n, err := strconv.Atoi(v); err == nil {
		return time.Duration(n) * time.Second, nil
	}
	return 0, fmt.Errorf("invalid --%s value %q, expected a duration like 30s or 5m", names[0], v)
}

func isNumber(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

// ParseKV splits key=value and coerces the value to bool, number or string.
func ParseKV(pair string) (string, interface{}, error) {
	i := strings.IndexByte(pair, '=')
	if i < 0 {
		return "", nil, fmt.Errorf("invalid --input %q, expected key=value", pair)
	}
	return pair[:i], coerce(pair[i+1:]), nil
}

func coerce(value string) interface{} {
	switch value {
	case "true":
		return true
	case "false":
		return false
	}
	if n, err := strconv.ParseFloat(value, 64); err == nil {
		return n
	}
	return value
}

// InputMap builds the extra-parameter map from repeated --input flags.
func (a *Args) InputMap() (map[string]interface{}, error) {
	extra := map[string]interface{}{}
	for _, pair := range a.List("input", "i") {
		k, v, err := ParseKV(pair)
		if err != nil {
			return nil, err
		}
		extra[k] = v
	}
	return extra, nil
}
