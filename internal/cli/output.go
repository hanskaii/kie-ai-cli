package cli

// output.go — one output contract.
//
// A terminal gets readable text; a pipe gets the JSON envelope, so scripts
// keep working without anyone remembering to pass --json. --json forces JSON
// even on a terminal.

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/hanskaii/kie-ai-cli/internal/kie"
)

const schemaVersion = "1"

var jsonMode bool

func setJSONMode(force bool) {
	jsonMode = force || !isTTY(os.Stdout)
}

func isTTY(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}

// Render prints data as JSON, or as text when a human is watching.
func Render(data interface{}, text func(w io.Writer)) {
	renderResults(data, true, text)
}

// renderResults is Render for payloads that carry their own failures: the data
// is printed either way, but the envelope reports ok=false.
func renderResults(data interface{}, ok bool, text func(w io.Writer)) {
	if jsonMode || text == nil {
		emitJSON(data, ok)
		return
	}
	text(os.Stdout)
}

func emitJSON(data interface{}, ok bool) {
	envelope := map[string]interface{}{"ok": ok, "schema_version": schemaVersion, "data": data}
	b, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		fmt.Println(`{"ok":false,"schema_version":"1","data":{"error":"failed to encode output"}}`)
		return
	}
	fmt.Println(string(b))
}

// Fail reports an error on the same contract and is what sets the exit code.
func Fail(err error) {
	body := map[string]interface{}{"error": err.Error()}
	var kerr *kie.Error
	if asKieError(err, &kerr) && kerr.Body != "" {
		var parsed interface{}
		if json.Unmarshal([]byte(kerr.Body), &parsed) == nil {
			body["body"] = parsed
		}
	}
	if jsonMode {
		emitJSON(body, false)
		return
	}
	fmt.Fprintln(os.Stderr, paint(red, "error: ")+err.Error())
	if kerr != nil && kerr.Status != 0 {
		fmt.Fprintf(os.Stderr, "  HTTP %d\n", kerr.Status)
	}
}

func asKieError(err error, target **kie.Error) bool {
	if e, ok := err.(*kie.Error); ok {
		*target = e
		return true
	}
	return false
}

// table prints aligned columns without pulling in a dependency. Widths are
// measured on visible characters, so colour codes do not skew the layout.
func table(w io.Writer, rows [][]string) {
	if len(rows) == 0 {
		return
	}
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			if i < len(widths) && visibleLen(cell) > widths[i] {
				widths[i] = visibleLen(cell)
			}
		}
	}
	for _, row := range rows {
		var b strings.Builder
		for i, cell := range row {
			b.WriteString(cell)
			if i < len(row)-1 && i < len(widths) {
				b.WriteString(strings.Repeat(" ", widths[i]-visibleLen(cell)+2))
			}
		}
		fmt.Fprintln(w, strings.TrimRight(b.String(), " "))
	}
}

var ansiRe = regexp.MustCompile("\\x1b\\[[0-9;]*m")

func visibleLen(s string) int {
	return len([]rune(ansiRe.ReplaceAllString(s, "")))
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[:n])
	}
	return string(r[:n-1]) + "…"
}
