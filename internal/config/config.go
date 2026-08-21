// Package config resolves the kie.ai API key and stores it for reuse.
//
// Order, most explicit first:
//
//	--api-key flag > KIE_API_KEY env > .env (cwd) > .env (next to the binary)
//	> ~/.config/kie/config.json, written by `kie auth set`
//	  (on Windows: the "kie" folder under %APPDATA%)
//
// kie.ai authenticates with an API key on every request - there is no session
// to log into. The config file is what makes a globally installed binary
// usable: a curl install has no project .env to read.
package config

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const envKey = "KIE_API_KEY"

type Config struct {
	APIKey string `json:"api_key,omitempty"`
}

// Path is the config file location; KIE_CONFIG and XDG_CONFIG_HOME override it.
// On Windows the key lands in %APPDATA%\kie, which is where Windows programs
// are expected to keep per-user state.
func Path() (string, error) {
	if v := os.Getenv("KIE_CONFIG"); v != "" {
		return v, nil
	}
	if runtime.GOOS == "windows" && os.Getenv("XDG_CONFIG_HOME") == "" {
		if appData := os.Getenv("APPDATA"); appData != "" {
			return filepath.Join(appData, "kie", "config.json"), nil
		}
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("cannot locate home directory: %w", err)
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "kie", "config.json"), nil
}

// Load returns an empty config when the file is missing or unreadable: a
// broken config must not block a run that has a key in the environment.
func Load() Config {
	path, err := Path()
	if err != nil {
		return Config{}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}
	}
	var c Config
	if json.Unmarshal(data, &c) != nil {
		return Config{}
	}
	return c
}

func Save(c Config) (string, error) {
	path, err := Path()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return "", err
	}
	// 0600: this file holds a billable API key.
	if err := os.WriteFile(path, append(data, '\n'), 0o600); err != nil {
		return "", err
	}
	return path, nil
}

func Clear() (string, error) {
	path, err := Path()
	if err != nil {
		return "", err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return path, nil
}

// Resolve reports the key and where it came from.
func Resolve(flagValue string) (key, source string) {
	if flagValue != "" {
		return flagValue, "--api-key"
	}
	if v := os.Getenv(envKey); v != "" {
		return v, envKey
	}
	for _, file := range envFiles() {
		if v, ok := readEnvKey(file, envKey); ok {
			return v, file
		}
	}
	if c := Load(); c.APIKey != "" {
		path, _ := Path()
		return c.APIKey, path
	}
	return "", ""
}

// APIKey resolves the key or explains how to provide one.
func APIKey(flagValue string) (string, error) {
	key, _ := Resolve(flagValue)
	if key == "" {
		return "", fmt.Errorf(`no kie.ai API key found. Run "kie auth set <key>", set %s, or pass --api-key`, envKey)
	}
	return key, nil
}

func envFiles() []string {
	var files []string
	if wd, err := os.Getwd(); err == nil {
		files = append(files, filepath.Join(wd, ".env"))
	}
	if exe, err := os.Executable(); err == nil {
		files = append(files, filepath.Join(filepath.Dir(exe), ".env"))
	}
	return files
}

func readEnvKey(file, key string) (string, bool) {
	f, err := os.Open(file)
	if err != nil {
		return "", false
	}
	defer f.Close()

	prefix := key + "="
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		v := strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, prefix)), `"'`)
		if v != "" {
			return v, true
		}
	}
	return "", false
}

// Mask hides all but the ends of a key, for display.
func Mask(key string) string {
	if len(key) <= 8 {
		return "****"
	}
	return key[:4] + strings.Repeat("*", 6) + key[len(key)-4:]
}
