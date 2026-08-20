package main

import (
	"strconv"
	"strings"
)

type Args struct {
	Positional []string
	Flags      map[string]string
	Bools      map[string]bool
}

func parseArgs(argv []string, boolFlags map[string]bool) *Args {
	a := &Args{Flags: map[string]string{}, Bools: map[string]bool{}}
	for i := 0; i < len(argv); i++ {
		tok := argv[i]
		switch {
		case strings.HasPrefix(tok, "--"):
			body := tok[2:]
			if eq := strings.IndexByte(body, '='); eq >= 0 {
				a.Flags[body[:eq]] = body[eq+1:]
				continue
			}
			if boolFlags[body] {
				a.Bools[body] = true
				continue
			}
			if i+1 < len(argv) {
				i++
				a.Flags[body] = argv[i]
			}
		case strings.HasPrefix(tok, "-") && len(tok) > 1 && !isNumber(tok):
			body := tok[1:]
			if boolFlags[body] {
				a.Bools[body] = true
				continue
			}
			if i+1 < len(argv) {
				i++
				a.Flags[body] = argv[i]
			}
		default:
			a.Positional = append(a.Positional, tok)
		}
	}
	return a
}

func isNumber(s string) bool {
	_, err := strconv.ParseFloat(s, 64)
	return err == nil
}

func (a *Args) Get(names ...string) (string, bool) {
	for _, n := range names {
		if v, ok := a.Flags[n]; ok {
			return v, true
		}
	}
	return "", false
}

func (a *Args) GetDefault(def string, names ...string) string {
	if v, ok := a.Get(names...); ok {
		return v
	}
	return def
}

func (a *Args) GetBool(names ...string) bool {
	for _, n := range names {
		if a.Bools[n] {
			return true
		}
	}
	return false
}

func extractRepeated(argv []string, name string) ([]string, []string) {
	marker := "--" + name
	var values, rest []string
	for i := 0; i < len(argv); i++ {
		if argv[i] == marker {
			if i+1 < len(argv) {
				i++
				values = append(values, argv[i])
			}
			continue
		}
		rest = append(rest, argv[i])
	}
	return values, rest
}
