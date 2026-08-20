package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func sleepMs(ms int) { time.Sleep(time.Duration(ms) * time.Millisecond) }

func ensureDir(dir string) error { return os.MkdirAll(dir, 0o755) }

func extFromURL(rawURL, fallback string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fallback
	}
	base := filepath.Base(u.Path)
	if idx := strings.LastIndex(base, "."); idx >= 0 && idx < len(base)-1 {
		return base[idx+1:]
	}
	return fallback
}

func downloadFile(rawURL, dest string) error {
	res, err := http.Get(rawURL)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("failed to download %s: HTTP %d", rawURL, res.StatusCode)
	}
	if err := ensureDir(filepath.Dir(dest)); err != nil {
		return err
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, res.Body)
	return err
}

func coerce(value string) interface{} {
	if value == "true" {
		return true
	}
	if value == "false" {
		return false
	}
	if n, err := strconv.ParseFloat(value, 64); err == nil {
		return n
	}
	return value
}

func parseKV(pair string) (string, interface{}, error) {
	idx := strings.IndexByte(pair, '=')
	if idx < 0 {
		return "", nil, fmt.Errorf("invalid --input value %q, expected key=value", pair)
	}
	return pair[:idx], coerce(pair[idx+1:]), nil
}

func outputJSON(data interface{}, ok bool) {
	envelope := map[string]interface{}{"ok": ok, "schema_version": "1", "data": data}
	b, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		fmt.Println(`{"ok":false,"schema_version":"1","data":{"error":"failed to encode output"}}`)
		return
	}
	fmt.Println(string(b))
}

func outputError(err error) {
	body := map[string]interface{}{"error": err.Error()}
	if ke, ok := err.(*KieError); ok && ke.Body != "" {
		var parsedBody interface{}
		if json.Unmarshal([]byte(ke.Body), &parsedBody) == nil {
			body["body"] = parsedBody
		}
	}
	outputJSON(body, false)
}

// promptSecret reads a secret from the terminal, or from stdin when piped
// (`echo $KEY | kie login`). Echo suppression is left to the caller's shell —
// shelling out to stty for it would trade a stdlib-only build for cosmetics.
func promptSecret(label string) string {
	if isTTY(os.Stdin) {
		fmt.Fprint(os.Stderr, label)
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return ""
	}
	return strings.TrimSpace(line)
}

func isTTY(f *os.File) bool {
	info, err := f.Stat()
	if err != nil {
		return false
	}
	return info.Mode()&os.ModeCharDevice != 0
}
