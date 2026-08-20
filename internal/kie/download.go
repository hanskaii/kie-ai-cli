package kie

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Download writes every result of a finished task into outDir and returns the
// paths written. fallbackExt is used for URLs that carry no extension.
func (t *Task) Download(outDir, fallbackExt string) ([]string, error) {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, err
	}
	var files []string
	name := sanitize(t.Model)
	for i, u := range t.ResultUrls {
		dest := filepath.Join(outDir, fmt.Sprintf("%s_%s_%d.%s", name, t.TaskId, i+1, ext(u, fallbackExt)))
		if err := downloadFile(u, dest); err != nil {
			return files, err
		}
		files = append(files, dest)
	}
	return files, nil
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
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, res.Body)
	return err
}

func ext(rawURL, fallback string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return fallback
	}
	base := filepath.Base(u.Path)
	if i := strings.LastIndex(base, "."); i >= 0 && i < len(base)-1 {
		return base[i+1:]
	}
	return fallback
}

func sanitize(s string) string {
	if s == "" {
		s = "kie"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return b.String()
}
