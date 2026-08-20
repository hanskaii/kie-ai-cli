package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		printHelp()
		return
	}
	cmd := args[0]
	rest := args[1:]

	var err error
	switch cmd {
	case "generate":
		err = cmdGenerate(rest)
	case "status":
		err = cmdStatus(rest)
	case "download":
		err = cmdDownload(rest)
	case "watch":
		err = cmdWatch(rest)
	case "batch":
		err = cmdBatch(rest)
	case "credits":
		err = cmdCredits(rest)
	case "models":
		cmdModels()
	case "login":
		err = cmdLogin(rest)
	case "logout":
		err = cmdLogout()
	case "config":
		err = cmdConfig(rest)
	case "version", "--version", "-v":
		cmdVersion()
	case "help", "--help", "-h":
		printHelp()
	default:
		err = fmt.Errorf("unknown command %q. Run \"kie help\" for usage", cmd)
	}

	if err != nil {
		outputError(err)
		os.Exit(1)
	}
}

func pollTask(client *KieClient, taskId string, interval, timeout time.Duration) (*TaskInfo, error) {
	start := time.Now()
	for {
		info, err := client.GetTask(taskId)
		if err != nil {
			return nil, err
		}
		if info.State == "success" || info.State == "fail" {
			return info, nil
		}
		if time.Since(start) > timeout {
			if info.State == "" {
				info.State = "timeout"
			}
			return info, nil
		}
		time.Sleep(interval)
	}
}

func downloadResult(info *TaskInfo, outDir string) ([]string, error) {
	var files []string
	safeModel := sanitizeName(info.Model)
	for i, u := range info.ResultUrls {
		ext := extFromURL(u, "png")
		filename := fmt.Sprintf("%s_%s_%d.%s", safeModel, info.TaskId, i+1, ext)
		dest := filepath.Join(outDir, filename)
		if err := downloadFile(u, dest); err != nil {
			return files, err
		}
		files = append(files, dest)
	}
	return files, nil
}

func sanitizeName(s string) string {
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

func cmdGenerate(args []string) error {
	inputPairs, rest := extractRepeated(args, "input")
	a := parseArgs(rest, map[string]bool{"wait": true, "w": true})

	prompt := strings.TrimSpace(strings.Join(a.Positional, " "))
	if prompt == "" {
		return fmt.Errorf(`prompt is required. Usage: kie generate "<prompt>" [--model id] [--wait]`)
	}

	model := a.GetDefault(DefaultModel, "model", "m")
	aspect, _ := a.Get("aspect", "a")
	format, _ := a.Get("format", "f")

	var seed *int
	if v, ok := a.Get("seed"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid --seed value %q", v)
		}
		seed = &n
	}
	var negative *string
	if v, ok := a.Get("negative"); ok {
		negative = &v
	}

	count := 1
	if v, ok := a.Get("count", "n"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid --count value %q", v)
		}
		count = n
	}

	outDir := a.GetDefault(".", "out", "o")
	wait := a.GetBool("wait", "w")

	extra := map[string]interface{}{}
	for _, p := range inputPairs {
		k, v, err := parseKV(p)
		if err != nil {
			return err
		}
		extra[k] = v
	}

	apiKey, err := loadApiKey(a.GetDefault("", "api-key"))
	if err != nil {
		return err
	}
	client, err := NewKieClient(apiKey)
	if err != nil {
		return err
	}

	type submission struct {
		TaskId string                 `json:"taskId"`
		Model  string                 `json:"model"`
		Input  map[string]interface{} `json:"input"`
	}
	var submitted []submission
	for i := 0; i < count; i++ {
		input, err := BuildInput(model, BuildOpts{Prompt: prompt, Aspect: aspect, Format: format, Seed: seed, Negative: negative, Extra: extra})
		if err != nil {
			return err
		}
		taskId, err := client.CreateTask(model, input, "")
		if err != nil {
			return err
		}
		submitted = append(submitted, submission{taskId, model, input})
		if i < count-1 {
			sleepMs(700) // stay under the 20 req/10s rate limit
		}
	}

	if wait {
		if err := ensureDir(outDir); err != nil {
			return err
		}
		var finished []map[string]interface{}
		for _, s := range submitted {
			info, err := pollTask(client, s.TaskId, 3*time.Second, 600*time.Second)
			if err != nil {
				return err
			}
			var files []string
			if info.State == "success" {
				files, err = downloadResult(info, outDir)
				if err != nil {
					return err
				}
			}
			finished = append(finished, map[string]interface{}{
				"taskId": s.TaskId, "model": s.Model, "input": s.Input, "state": info.State, "files": files,
			})
		}
		outputJSON(map[string]interface{}{"submitted": len(finished), "results": finished}, true)
	} else {
		outputJSON(map[string]interface{}{"submitted": len(submitted), "results": submitted}, true)
	}
	return nil
}

func cmdStatus(args []string) error {
	a := parseArgs(args, map[string]bool{})
	if len(a.Positional) == 0 {
		return fmt.Errorf("usage: kie status <taskId>")
	}
	apiKey, err := loadApiKey(a.GetDefault("", "api-key"))
	if err != nil {
		return err
	}
	client, err := NewKieClient(apiKey)
	if err != nil {
		return err
	}
	info, err := client.GetTask(a.Positional[0])
	if err != nil {
		return err
	}
	outputJSON(info, true)
	return nil
}

func cmdDownload(args []string) error {
	a := parseArgs(args, map[string]bool{})
	if len(a.Positional) == 0 {
		return fmt.Errorf("usage: kie download <taskId> [--out dir]")
	}
	taskId := a.Positional[0]
	outDir := a.GetDefault(".", "out", "o")

	apiKey, err := loadApiKey(a.GetDefault("", "api-key"))
	if err != nil {
		return err
	}
	client, err := NewKieClient(apiKey)
	if err != nil {
		return err
	}
	info, err := client.GetTask(taskId)
	if err != nil {
		return err
	}
	if info.State != "success" {
		return fmt.Errorf("task %s is not finished yet (state: %s)", taskId, info.State)
	}
	if err := ensureDir(outDir); err != nil {
		return err
	}
	files, err := downloadResult(info, outDir)
	if err != nil {
		return err
	}
	outputJSON(map[string]interface{}{"taskId": taskId, "files": files}, true)
	return nil
}

func cmdWatch(args []string) error {
	a := parseArgs(args, map[string]bool{"download": true, "d": true})
	if len(a.Positional) == 0 {
		return fmt.Errorf("usage: kie watch <taskId...> [--interval 3] [--timeout 600] [--download] [--out dir]")
	}

	intervalSec := 3
	if v, ok := a.Get("interval"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid --interval value %q", v)
		}
		intervalSec = n
	}
	timeoutSec := 600
	if v, ok := a.Get("timeout"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("invalid --timeout value %q", v)
		}
		timeoutSec = n
	}
	outDir := a.GetDefault(".", "out", "o")
	doDownload := a.GetBool("download", "d")

	apiKey, err := loadApiKey(a.GetDefault("", "api-key"))
	if err != nil {
		return err
	}
	client, err := NewKieClient(apiKey)
	if err != nil {
		return err
	}

	var results []map[string]interface{}
	for _, taskId := range a.Positional {
		info, err := pollTask(client, taskId, time.Duration(intervalSec)*time.Second, time.Duration(timeoutSec)*time.Second)
		if err != nil {
			return err
		}
		var files []string
		if doDownload && info.State == "success" {
			if err := ensureDir(outDir); err != nil {
				return err
			}
			files, err = downloadResult(info, outDir)
			if err != nil {
				return err
			}
		}
		results = append(results, map[string]interface{}{"taskId": taskId, "state": info.State, "files": files})
	}
	outputJSON(map[string]interface{}{"watched": len(results), "results": results}, true)
	return nil
}

func cmdCredits(args []string) error {
	a := parseArgs(args, map[string]bool{})
	apiKey, err := loadApiKey(a.GetDefault("", "api-key"))
	if err != nil {
		return err
	}
	client, err := NewKieClient(apiKey)
	if err != nil {
		return err
	}
	raw, err := client.GetCredits()
	if err != nil {
		return err
	}
	var creditsVal interface{}
	_ = json.Unmarshal(raw, &creditsVal)
	outputJSON(map[string]interface{}{"credits": creditsVal}, true)
	return nil
}

func cmdLogin(args []string) error {
	a := parseArgs(args, map[string]bool{})

	key := a.GetDefault("", "api-key")
	if key == "" && len(a.Positional) > 0 {
		key = a.Positional[0]
	}
	if key == "" {
		key = promptSecret("kie.ai API key: ")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return fmt.Errorf("no API key given. Usage: kie login [--api-key <key>], or pipe the key on stdin")
	}

	cfg := loadConfig()
	cfg.APIKey = key
	path, err := saveConfig(cfg)
	if err != nil {
		return err
	}

	// Verify before claiming success — a saved but invalid key is worse than
	// no key, because every later failure looks like a different problem.
	client, err := NewKieClient(key)
	if err != nil {
		return err
	}
	if _, err := client.GetCredits(); err != nil {
		return fmt.Errorf("saved to %s, but the key was rejected: %w", path, err)
	}
	outputJSON(map[string]interface{}{"saved": path, "key": maskKey(key), "verified": true}, true)
	return nil
}

func cmdLogout() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	outputJSON(map[string]interface{}{"removed": path}, true)
	return nil
}

func cmdConfig(args []string) error {
	a := parseArgs(args, map[string]bool{})
	path, err := configPath()
	if err != nil {
		return err
	}
	key, source := resolveApiKey(a.GetDefault("", "api-key"))
	data := map[string]interface{}{
		"configFile":  path,
		"baseUrl":     baseURL(),
		"apiKeyFound": key != "",
	}
	if key != "" {
		data["apiKey"] = maskKey(key)
		data["apiKeySource"] = source
	}
	outputJSON(data, true)
	return nil
}

func cmdVersion() {
	outputJSON(map[string]interface{}{"version": version}, true)
}

func cmdModels() {
	type row struct {
		Id    string `json:"id"`
		Label string `json:"label"`
	}
	var rows []row
	for id, spec := range Models {
		rows = append(rows, row{id, spec.Label})
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].Id < rows[j].Id })
	outputJSON(map[string]interface{}{"default": DefaultModel, "models": rows}, true)
}

func printHelp() {
	fmt.Println(`kie ` + version + ` - dependency-free CLI for the kie.ai unified API

Usage:
  kie login [--api-key <key>]        save & verify your kie.ai API key
  kie logout                         delete the saved key
  kie config                         show config file, base URL, key source
  kie credits                        kie.ai balance
  kie models                         registered models

  kie generate "<prompt>" [--model id] [--aspect 1:1] [--format png] [--seed N]
                          [--negative "..."] [--count 1] [--out dir] [--wait]
                          [--input key=value ...]
  kie status   <taskId>
  kie download <taskId> [--out dir]
  kie watch    <taskId...> [--interval 3] [--timeout 600] [--download] [--out dir]
  kie batch    <prompts.txt> [--model id] [--out dir] [--wait] [--concurrency 4]
                             [--wait-interval 3s] [--wait-timeout 15m]
                             [--journal path] [--dry-run] [--retry-failed]
                             [--delay-ms 700] [--input key=value ...]
  kie version
  kie help

Auth:
  --api-key > KIE_API_KEY > .env (cwd, then next to the binary) > ~/.config/kie/config.json

Output:
  One JSON envelope per command: {"ok", "schema_version", "data"}.
  Non-zero exit on failure, so it chains safely in scripts.

Notes:
  --input key=value is repeatable and reaches the model payload untouched. It is
  the escape hatch for any parameter the CLI does not model explicitly.
  Slow models (GPT Image 2 at 4K takes ~90s) are best submitted WITHOUT --wait,
  then collected with "kie watch". Rate limit: 20 new tasks per 10 seconds.

Examples:
  kie login
  kie generate "flat icon set, solid fill" -m bytedance/seedream-v4-text-to-image --input image_resolution=4K --wait -o ./out
  kie batch prompts.txt -m gpt-image-2-text-to-image -o ./out --dry-run
  kie watch task_abc task_def --download -o ./out`)
}
