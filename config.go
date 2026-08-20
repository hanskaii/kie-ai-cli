package main

// config.go — credential resolution.
//
// Order, most explicit first:
//   --api-key flag  >  KIE_API_KEY env  >  .env (cwd)  >  .env (next to binary)
//   >  ~/.config/kie/config.json (written by `kie login`)
//
// The config file is what makes a globally installed binary usable: a curl
// install has no project .env to read.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	APIKey string `json:"api_key,omitempty"`
}

func configPath() (string, error) {
	if v := os.Getenv("KIE_CONFIG"); v != "" {
		return v, nil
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

// loadConfig returns an empty config when the file is missing or unreadable.
// A broken config must not block a run that has a key in the environment.
func loadConfig() Config {
	path, err := configPath()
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

func saveConfig(c Config) (string, error) {
	path, err := configPath()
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

// resolveApiKey reports the key and where it came from.
func resolveApiKey(flagValue string) (key, source string) {
	if flagValue != "" {
		return flagValue, "--api-key"
	}
	if v := os.Getenv("KIE_API_KEY"); v != "" {
		return v, "KIE_API_KEY"
	}
	for _, file := range envCandidates() {
		if v, ok := readEnvKey(file, "KIE_API_KEY"); ok {
			return v, file
		}
	}
	if c := loadConfig(); c.APIKey != "" {
		path, _ := configPath()
		return c.APIKey, path
	}
	return "", ""
}

func loadApiKey(flagValue string) (string, error) {
	key, _ := resolveApiKey(flagValue)
	if key == "" {
		return "", fmt.Errorf(`no kie.ai API key found. Run "kie login", set KIE_API_KEY, or pass --api-key`)
	}
	return key, nil
}

func envCandidates() []string {
	var c []string
	if wd, err := os.Getwd(); err == nil {
		c = append(c, filepath.Join(wd, ".env"))
	}
	if exe, err := os.Executable(); err == nil {
		c = append(c, filepath.Join(filepath.Dir(exe), ".env"))
	}
	return c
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

func maskKey(key string) string {
	if len(key) <= 8 {
		return "****"
	}
	return key[:4] + strings.Repeat("*", 6) + key[len(key)-4:]
}
